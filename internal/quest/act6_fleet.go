package quest

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/writeconcern"
)

// machines is how many simulated servers Act 6's fleet has.
const machines = 5

// fleet is Act 6's machines (scripts/fleet.sh). Machines 0 to 2 are the
// replica set "fleet" when a quest starts, and 3 and 4 are spare.
type fleet struct {
	c    *Cluster
	port int
	// tls is how its clients connect, nil without TLS.
	tls    *tls.Config
	direct [machines]*mongo.Client
}

func (c *Cluster) Fleet() (*fleet, error) { return c.fleet(nil) }

func (c *Cluster) fleet(cfg *tls.Config) (*fleet, error) {
	f := &fleet{c: c, port: c.Port + 3000, tls: cfg}
	for i := range f.direct {
		var err error
		if f.direct[i], err = f.connect(fmt.Sprintf("mongodb://localhost:%d/?directConnection=true", f.port+i)); err != nil {
			return nil, err
		}
	}
	return f, nil
}

func (f *fleet) connect(uri string) (*mongo.Client, error) {
	opts := options.Client().ApplyURI(uri).SetAppName("quest").SetServerSelectionTimeout(2 * time.Second)
	if f.tls != nil {
		opts.SetTLSConfig(f.tls)
	}
	return mongo.Connect(opts)
}

func (f *fleet) Close(ctx context.Context) {
	for _, cl := range f.direct {
		_ = cl.Disconnect(ctx)
	}
}

// URI names every machine that may be a member, so that clients find the
// replica set again after its members have changed.
func (f *fleet) URI() string {
	hosts := make([]string, machines)
	for i := range hosts {
		hosts[i] = fmt.Sprintf("localhost:%d", f.port+i)
	}
	return "mongodb://" + strings.Join(hosts, ",") + "/?replicaSet=fleet"
}

// membersURI names the three members, as a program's configuration would.
func (f *fleet) membersURI() string {
	return fmt.Sprintf("mongodb://localhost:%d,localhost:%d,localhost:%d/?replicaSet=fleet", f.port, f.port+1, f.port+2)
}

// command runs a shell script, with standard input, on the machines.
func (f *fleet) command(ctx context.Context, script string) *exec.Cmd {
	if f.c.Dev != "" {
		return exec.CommandContext(ctx, "docker", "exec", "-i", strings.Replace(f.c.Dev, "dev", "fleet", 1), "bash", "-c", script)
	}
	return exec.CommandContext(ctx, "kubectl", "-n", "mongo", "exec", "-i", "deploy/fleet", "-c", "fleet", "--", "bash", "-c", script)
}

func (f *fleet) sh(ctx context.Context, script string) (string, error) {
	// Not mixed with the errors: kubectl has remarks of its own there.
	var errs bytes.Buffer
	cmd := f.command(ctx, script)
	cmd.Stderr = &errs
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("fleet: %w: %s%s", err, strings.TrimSpace(string(out)), strings.TrimSpace(errs.String()))
	}
	return strings.TrimSpace(string(out)), nil
}

// needShell is the check every kind with a shell script shares.
func needShell(path string) error {
	if !strings.HasPrefix(path, "levels/") || filepath.Ext(path) != ".sh" {
		return errors.New("script must be a .sh file under levels/")
	}
	return nil
}

// script runs a learner's shell script on the machines, where the commands
// machine and mongosh are. ok is false when it fails, which has been
// reported then.
func (f *fleet) script(ctx context.Context, r *Runner, path string, timeout time.Duration) (ok bool, err error) {
	source, err := os.ReadFile(filepath.Join(r.Root, path))
	if err != nil {
		return false, err
	}
	r.printf("📜 Running %s\n", path)
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	w := &prefixWriter{prefix: "   ", out: r.Out}
	defer w.flush()
	// The time limit has to end the script on the machines, too.
	cmd := f.command(ctx, fmt.Sprintf(`cat >/tmp/script.sh && URI="%s" PORT=%d TLS="%s" exec timeout %d bash /tmp/script.sh`,
		f.URI(), f.port, "--tls --tlsCAFile /machines/certs/ca.pem --tlsCertificateKeyFile /machines/certs/client.pem", int(timeout.Seconds())))
	cmd.Stdin, cmd.Stdout, cmd.Stderr = bytes.NewReader(source), w, w
	err = cmd.Run()
	var exit *exec.ExitError
	switch {
	case ctx.Err() != nil || errors.As(err, &exit) && exit.ExitCode() == 124:
		r.printf("⏰ The script did not finish within %s\n", timeout)
		return false, nil
	case errors.As(err, &exit):
		r.printf("⚠️  The script stopped with an error (exit code %d)\n", exit.ExitCode())
		return false, nil
	}
	return err == nil, err
}

// setStatus is what replSetGetStatus says about the replica set.
type setStatus struct {
	Term    int64 `bson:"term"`
	Members []struct {
		Name   string `bson:"name"`
		State  string `bson:"stateStr"`
		Optime struct {
			TS bson.Timestamp `bson:"ts"`
		} `bson:"optime"`
	} `bson:"members"`
}

// status asks the primary, or -1 if there is none.
func (f *fleet) status(ctx context.Context) (primary int, st setStatus, err error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	for i, cl := range f.direct {
		var hello struct {
			Primary bool `bson:"isWritablePrimary"`
		}
		hctx, stop := context.WithTimeout(ctx, 500*time.Millisecond)
		err := cl.Database("admin").RunCommand(hctx, bson.D{{Key: "hello", Value: 1}}).Decode(&hello)
		stop()
		if err != nil || !hello.Primary {
			continue
		}
		if err := cl.Database("admin").RunCommand(ctx, bson.D{{Key: "replSetGetStatus", Value: 1}}).Decode(&st); err == nil {
			return i, st, nil
		}
	}
	return -1, st, errors.New("the fleet has no primary")
}

// behind counts the members that are neither primary nor a secondary that
// has caught up, and names them.
func (st setStatus) behind() (n int, who []string) {
	var newest bson.Timestamp
	for _, m := range st.Members {
		if m.State == "PRIMARY" {
			newest = m.Optime.TS
		}
	}
	for _, m := range st.Members {
		if m.State == "PRIMARY" || m.State == "SECONDARY" && int64(newest.T)-int64(m.Optime.TS.T) <= 2 {
			continue
		}
		n++
		who = append(who, m.Name+" "+m.State)
	}
	return n, who
}

// settled waits until no member is behind, or the time is up, and returns
// the last status.
func (f *fleet) settled(ctx context.Context, timeout time.Duration) (primary int, st setStatus, err error) {
	deadline := time.Now().Add(timeout)
	for {
		primary, st, err = f.status(ctx)
		if err == nil {
			if n, _ := st.behind(); n == 0 {
				return primary, st, nil
			}
		}
		if time.Now().After(deadline) || ctx.Err() != nil {
			return primary, st, err
		}
		time.Sleep(250 * time.Millisecond)
	}
}

// till is a shop that sells all the time while a script works on the
// machines: it stores payments with a majority write concern and tries again
// until each one is confirmed, as a good client does.
type till struct {
	clients []*mongo.Client
	coll    *mongo.Collection // of the last client
	stop    func()

	mu    sync.Mutex
	next  int
	first time.Time // the first confirmed payment
	acked map[string]bool
	last  time.Time
	pause time.Duration
	began time.Time // when the longest pause did
}

// openTill starts the shop at rate payments per second. Their IDs begin with
// prefix.
func (f *fleet) openTill(ctx context.Context, prefix string, rate float64) (*till, error) {
	client, err := f.connect(f.URI())
	if err != nil {
		return nil, err
	}
	t := &till{acked: map[string]bool{}}
	t.use(client)
	t.stop = every(ctx, rate, 16, func(ctx context.Context, _ int) {
		t.mu.Lock()
		id := fmt.Sprintf("%s-%06d", prefix, t.next)
		t.next++
		t.mu.Unlock()
		for ctx.Err() == nil {
			_, err := t.payments().InsertOne(ctx, bson.D{{Key: "_id", Value: id}, {Key: "amount", Value: 1200}})
			// The same payment again: it was stored although we did not hear it.
			if err == nil || mongo.IsDuplicateKeyError(err) {
				t.confirmed(id)
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
	})
	return t, nil
}

// use makes the shop write through client from now on.
func (t *till) use(client *mongo.Client) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.clients = append(t.clients, client)
	t.coll = client.Database("studio").Collection("payments", options.Collection().SetWriteConcern(writeconcern.Majority()))
}

func (t *till) payments() *mongo.Collection {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.coll
}

func (t *till) confirmed(id string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.first.IsZero() {
		t.first = time.Now()
	} else {
		t.gap()
	}
	t.last = time.Now()
	t.acked[id] = true
}

// mark starts the measurement anew: what happened before does not count.
func (t *till) mark() time.Time {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.last, t.pause = time.Now(), 0
	return t.last
}

// gap notes the time since the last confirmed payment, if it is the longest.
func (t *till) gap() {
	if d := time.Since(t.last); d > t.pause {
		t.pause, t.began = d, t.last
	}
}

// close ends the traffic. After it, pause is the longest time without a
// confirmed payment, the time since the last one included.
func (t *till) close(ctx context.Context) {
	if t.stop == nil {
		return // closed before
	}
	t.mu.Lock()
	if !t.first.IsZero() {
		t.gap()
	}
	t.mu.Unlock()
	t.stop()
	t.stop = nil
	for _, cl := range t.clients {
		_ = cl.Disconnect(ctx)
	}
}

// lost counts the confirmed payments that a member does not have.
func (t *till) lost(ctx context.Context, member *mongo.Client) (int, error) {
	cur, err := member.Database("studio").Collection("payments").Find(ctx, bson.D{}, options.Find().SetProjection(bson.D{{Key: "_id", Value: 1}}))
	if err != nil {
		return 0, err
	}
	stored := map[string]bool{}
	for cur.Next(ctx) {
		id, _ := cur.Current.Lookup("_id").StringValueOK()
		stored[id] = true
	}
	n := 0
	for id := range t.acked {
		if !stored[id] {
			n++
		}
	}
	return n, cur.Err()
}
