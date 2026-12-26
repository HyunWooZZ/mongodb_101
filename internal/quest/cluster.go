package quest

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
	"go.mongodb.org/mongo-driver/v2/mongo/writeconcern"
)

// Components are the optional parts of the lab that scripts/cluster.sh can
// start, and that a level may list under needs.
var Components = []string{"sharded", "search", "fleet"}

// members is the size of the replica set.
const members = 3

// Cluster is the lab's replica set "studio". Its mongod processes run under
// scripts/member.sh, which is how quest freezes, crashes, and holds them.
type Cluster struct {
	// Dev is the Docker container of scripts/dev-lab.sh to use instead of
	// k3s, or "".
	Dev string
	// Port is the first member's; the others follow.
	Port int

	mu     sync.Mutex
	client *mongo.Client
	direct [members]*mongo.Client
}

// NewCluster is the k3s lab, or the local lab whose number is in
// QUEST_DEV_LAB (scripts/dev-lab.sh).
func NewCluster() *Cluster {
	c := &Cluster{Port: 27017}
	if n, err := strconv.Atoi(os.Getenv("QUEST_DEV_LAB")); err == nil && n > 0 {
		c.Dev, c.Port = fmt.Sprintf("mongoquest-dev-%d", n), c.Port+100*(n-1)
	}
	return c
}

// URI is the address of the replica set, for quest and for the programs it
// runs.
func (c *Cluster) URI() string {
	return fmt.Sprintf("mongodb://localhost:%d,localhost:%d,localhost:%d/?replicaSet=studio", c.Port, c.Port+1, c.Port+2)
}

// Client is connected to the replica set as a whole.
func (c *Cluster) Client() (*mongo.Client, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.client != nil {
		return c.client, nil
	}
	cl, err := mongo.Connect(options.Client().ApplyURI(c.URI()).SetAppName("quest"))
	c.client = cl
	return cl, err
}

// member is connected to member i alone, whatever its state.
func (c *Cluster) member(i int) (*mongo.Client, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.direct[i] != nil {
		return c.direct[i], nil
	}
	cl, err := mongo.Connect(options.Client().
		ApplyURI(fmt.Sprintf("mongodb://localhost:%d/?directConnection=true", c.Port+i)).
		SetAppName("quest").
		SetReadPreference(readpref.Nearest()).
		SetServerSelectionTimeout(time.Second))
	c.direct[i] = cl
	return cl, err
}

func (c *Cluster) Close(ctx context.Context) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, cl := range append(c.direct[:], c.client) {
		if cl != nil {
			_ = cl.Disconnect(ctx)
		}
	}
	c.client, c.direct = nil, [members]*mongo.Client{}
}

// command is a shell script where member i's mongod runs. With stdin, the
// caller sets the command's standard input.
func (c *Cluster) command(ctx context.Context, i int, stdin bool, script string) *exec.Cmd {
	args := []string{"kubectl", "-n", "mongo", "exec"}
	pod := []string{fmt.Sprintf("mongo-%d", i), "--"}
	if c.Dev != "" {
		args, pod = []string{"docker", "exec"}, []string{c.Dev}
	}
	if stdin {
		args = append(args, "-i")
	}
	args = append(append(args, pod...), "bash", "-c", script)
	return exec.CommandContext(ctx, args[0], args[1:]...)
}

func (c *Cluster) sh(ctx context.Context, i int, script string) (string, error) {
	out, err := c.command(ctx, i, false, script).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("member %d: %w: %s", i, err, strings.TrimSpace(string(out)))
	}
	return strings.TrimSpace(string(out)), nil
}

func (c *Cluster) signal(ctx context.Context, sig string, is ...int) error {
	for _, i := range is {
		if _, err := c.sh(ctx, i, fmt.Sprintf(`kill -%s "$(cat /tmp/member-%d.pid)"`, sig, i)); err != nil {
			return err
		}
	}
	return nil
}

// Freeze stops members without ending them: they keep their connections and
// answer nobody.
func (c *Cluster) Freeze(ctx context.Context, is ...int) error { return c.signal(ctx, "STOP", is...) }

// Crash kills member i with SIGKILL and keeps it down until Release.
//
// Without the hold, a crashed primary is back before the election, the
// others copy what only it had, and a wrong write concern loses nothing
// (docs/design.md, "Making failures fair").
func (c *Cluster) Crash(ctx context.Context, i int) error {
	_, err := c.sh(ctx, i, fmt.Sprintf(`touch /tmp/member-%[1]d.hold && kill -KILL "$(cat /tmp/member-%[1]d.pid)"`, i))
	return err
}

// Release lets a crashed member start again.
func (c *Cluster) Release(ctx context.Context, i int) error {
	_, err := c.sh(ctx, i, fmt.Sprintf(`rm -f /tmp/member-%d.hold`, i))
	return err
}

// Lock stops replication on member i, which goes on answering reads.
func (c *Cluster) Lock(ctx context.Context, i int) error {
	return c.admin(ctx, i, bson.D{{Key: "fsync", Value: 1}, {Key: "lock", Value: true}})
}

// Unlock takes back one Lock.
func (c *Cluster) Unlock(ctx context.Context, i int) error {
	return c.admin(ctx, i, bson.D{{Key: "fsyncUnlock", Value: 1}})
}

// HoldBack locks a secondary and returns it once it is certain that this one
// member is behind while the others go on. Unlock ends it.
//
// A secondary can copy from another secondary. If the locked one is where the
// other copies from, both stand still, no majority confirms a write, and
// nobody can be shown an old value: a wrong answer passes (docs/design.md,
// "Making failures fair").
func (c *Cluster) HoldBack(ctx context.Context) (int, error) {
	var last error
	for range 5 {
		i, err := c.holdBack(ctx)
		if err == nil {
			return i, nil
		}
		last = err
		select {
		case <-ctx.Done():
			return -1, ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
	return -1, fmt.Errorf("no secondary could be held back: %w", last)
}

func (c *Cluster) holdBack(ctx context.Context) (int, error) {
	p, err := c.Primary(ctx, -1)
	if err != nil {
		return -1, err
	}
	var sources [members]string
	for i := range members {
		if sources[i], err = c.syncSource(ctx, i); err != nil {
			return -1, err
		}
	}
	i := lastInChain(p, c.Port, sources)
	if err := c.Lock(ctx, i); err != nil {
		return -1, err
	}
	if err := c.behind(ctx, i); err != nil {
		_ = c.Unlock(context.WithoutCancel(ctx), i)
		return -1, err
	}
	return i, nil
}

// syncSource is the address of the member that member i copies from, "" for
// the primary.
func (c *Cluster) syncSource(ctx context.Context, i int) (string, error) {
	cl, err := c.member(i)
	if err != nil {
		return "", err
	}
	var st struct {
		Source string `bson:"syncSourceHost"`
	}
	err = cl.Database("admin").RunCommand(ctx, bson.D{{Key: "replSetGetStatus", Value: 1}}).Decode(&st)
	return st.Source, err
}

// lastInChain picks a secondary that no other member copies from. sources
// are the addresses the members copy from, and port is member 0's.
func lastInChain(primary, port int, sources [members]string) int {
	first := (primary + 1) % members
	for n := range members - 1 {
		i := (first + n) % members
		if !slices.ContainsFunc(sources[:], func(s string) bool { return strings.HasSuffix(s, fmt.Sprintf(":%d", port+i)) }) {
			return i
		}
	}
	return first
}

// behind makes sure that a majority confirms a write now, and that the locked
// member i does not have it.
func (c *Cluster) behind(ctx context.Context, i int) error {
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	client, err := c.Client()
	if err != nil {
		return err
	}
	id := bson.NewObjectID()
	probes := client.Database("quest").Collection("probes", options.Collection().SetWriteConcern(writeconcern.Majority()))
	if _, err := probes.InsertOne(ctx, bson.D{{Key: "_id", Value: id}}); err != nil {
		return fmt.Errorf("with member %d locked, no majority confirms a write: %w", i, err)
	}
	cl, err := c.member(i)
	if err != nil {
		return err
	}
	err = cl.Database("quest").Collection("probes").FindOne(ctx, bson.D{{Key: "_id", Value: id}}).Err()
	switch {
	case err == nil:
		return fmt.Errorf("member %d is locked and still copies", i)
	case errors.Is(err, mongo.ErrNoDocuments):
		return nil
	}
	return err
}

// SetParameter changes a server parameter on every member until it restarts.
func (c *Cluster) SetParameter(ctx context.Context, name string, value any) error {
	for i := range members {
		if err := c.admin(ctx, i, bson.D{{Key: "setParameter", Value: 1}, {Key: name, Value: value}}); err != nil {
			return fmt.Errorf("member %d: %w", i, err)
		}
	}
	return nil
}

func (c *Cluster) admin(ctx context.Context, i int, cmd bson.D) error {
	cl, err := c.member(i)
	if err != nil {
		return err
	}
	return cl.Database("admin").RunCommand(ctx, cmd).Err()
}

// Restore undoes whatever chaos left behind: frozen, held, and locked members.
func (c *Cluster) Restore(ctx context.Context) error {
	var errs []error
	for i := range members {
		_, err := c.sh(ctx, i, fmt.Sprintf(`rm -f /tmp/member-%[1]d.hold; [ ! -e /tmp/member-%[1]d.pid ] || kill -CONT "$(cat /tmp/member-%[1]d.pid)" 2>/dev/null || true`, i))
		errs = append(errs, err)
		// Fails when the member is not locked, or not up: both are fine.
		_ = c.Unlock(ctx, i)
	}
	return errors.Join(errs...)
}

// Reads returns how many find and aggregate operations each member has run
// on a collection ("studio.wallets") since it started.
func (c *Cluster) Reads(ctx context.Context, ns string) (map[int]int64, error) {
	reads := map[int]int64{}
	for i := range members {
		cl, err := c.member(i)
		if err != nil {
			return nil, err
		}
		var top struct {
			Totals bson.Raw `bson:"totals"`
		}
		if err := cl.Database("admin").RunCommand(ctx, bson.D{{Key: "top", Value: 1}}).Decode(&top); err != nil {
			return nil, err
		}
		reads[i], _ = top.Totals.Lookup(ns, "queries", "count").AsInt64OK()
	}
	return reads, nil
}

// Primary returns the member that is primary now, not counting except (-1
// for none): a member that is about to die can still call itself primary. It
// answers as soon as one is found, without waiting for members that are down.
func (c *Cluster) Primary(ctx context.Context, except int) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()
	found := make(chan int, members)
	for i := range members {
		go func() {
			if i == except || !c.isPrimary(ctx, i) {
				i = -1
			}
			found <- i
		}()
	}
	for range members {
		if i := <-found; i >= 0 {
			return i, nil
		}
	}
	return -1, errors.New("no primary")
}

func (c *Cluster) isPrimary(ctx context.Context, i int) bool {
	cl, err := c.member(i)
	if err != nil {
		return false
	}
	var hello struct {
		Primary bool `bson:"isWritablePrimary"`
	}
	err = cl.Database("admin").RunCommand(ctx, bson.D{{Key: "hello", Value: 1}}).Decode(&hello)
	return err == nil && hello.Primary
}

// WaitPrimary waits for a primary other than except.
func (c *Cluster) WaitPrimary(ctx context.Context, except int, timeout time.Duration) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	for {
		if i, err := c.Primary(ctx, except); err == nil {
			return i, nil
		}
		select {
		case <-ctx.Done():
			return -1, fmt.Errorf("no new primary within %s", timeout)
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// WaitHealthy waits until one member is primary, the others are secondaries,
// and every member has applied the newest write.
func (c *Cluster) WaitHealthy(ctx context.Context, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	state := "no answer"
	for {
		var ok bool
		if ok, state = c.healthy(ctx, state); ok {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("the replica set is not healthy after %s: %s (try `quest doctor`)", timeout, state)
		case <-time.After(250 * time.Millisecond):
		}
	}
}

func (c *Cluster) healthy(ctx context.Context, last string) (bool, string) {
	i, err := c.Primary(ctx, -1)
	if err != nil {
		return false, last
	}
	cl, err := c.member(i)
	if err != nil {
		return false, err.Error()
	}
	var st struct {
		Members []struct {
			Name   string `bson:"name"`
			State  string `bson:"stateStr"`
			Optime struct {
				TS bson.Timestamp `bson:"ts"`
			} `bson:"optime"`
		} `bson:"members"`
	}
	sctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if err := cl.Database("admin").RunCommand(sctx, bson.D{{Key: "replSetGetStatus", Value: 1}}).Decode(&st); err != nil {
		return false, err.Error()
	}
	var states []string
	var newest, oldest bson.Timestamp
	secondaries := 0
	for n, m := range st.Members {
		states = append(states, m.Name+" "+m.State)
		if m.State == "SECONDARY" {
			secondaries++
		}
		if n == 0 || m.Optime.TS.After(newest) {
			newest = m.Optime.TS
		}
		if n == 0 || m.Optime.TS.Before(oldest) {
			oldest = m.Optime.TS
		}
	}
	// The primary writes a no-op every 10 seconds, so allow a small gap.
	caughtUp := newest.T-oldest.T <= 1
	return secondaries == members-1 && caughtUp, strings.Join(states, ", ")
}
