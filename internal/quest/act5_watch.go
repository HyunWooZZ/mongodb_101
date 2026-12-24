package quest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func init() { runKinds["watch"] = func() RunSpec { return &watchRun{} } }

// watchRun plays L14: quest causes one problem after another, with quiet
// times in between, and asks the learner's check() what is wrong. SLIs:
//
//	missed_incidents  phases in which the right name never came up
//	false_alarms      phases in which a wrong name came up
type watchRun struct {
	Script string `yaml:"script"`
	// Phases are what happens, in order: quiet, spike, or an incident.
	Phases []string `yaml:"phases"`
}

// incidents are the phases that check() must name, and what they are.
var incidents = map[string]string{
	"missing_index":    "a new page of the shop asks for something that has no index",
	"long_transaction": "a program opened a transaction, changed a document, and hangs",
	"replication_lag":  "a backup has locked a secondary, and it falls behind",
}

var calm = map[string]string{
	"quiet": "an ordinary evening",
	"spike": "five times the traffic, and all of it is healthy",
}

func (w *watchRun) Files() []string { return []string{w.Script} }

func (w *watchRun) Facts() []string {
	return []string{fmt.Sprintf("%d phases, some of them quiet", len(w.Phases)), "check() is called two or three times in each"}
}

func (w *watchRun) Validate(*Quest) error {
	n := 0
	for _, p := range w.Phases {
		if incidents[p] != "" {
			n++
		} else if calm[p] == "" {
			return fmt.Errorf("unknown phase %q", p)
		}
	}
	if n == 0 || n == len(w.Phases) {
		return errors.New("a watch run needs incidents, and calm phases between them")
	}
	return needScript(w.Script)
}

func (w *watchRun) Play(ctx context.Context, r *Runner, _ *Quest, _ string) (map[string]float64, error) {
	source, err := os.ReadFile(filepath.Join(r.Root, w.Script))
	if err != nil {
		return nil, err
	}
	source = append(source, "\n;print(\"@alerts \" + JSON.stringify(check()));\n"...)
	client, err := r.Cluster.Client()
	if err != nil {
		return nil, err
	}
	catalog := client.Database("studio").Collection("catalog")
	r.printf("🧹 Filling studio.catalog\n")
	if err := catalog.Drop(ctx); err != nil {
		return nil, err
	}
	docs := make([]any, 20000)
	for i := range docs {
		docs[i] = bson.D{{Key: "_id", Value: int32(i)}, {Key: "color", Value: fmt.Sprintf("c%d", i%5000)}, {Key: "sold", Value: int32(0)}, {Key: "text", Value: strings.Repeat("x", 100)}}
	}
	if _, err := catalog.InsertMany(ctx, docs, options.InsertMany().SetOrdered(false)); err != nil {
		return nil, err
	}
	// The shop's ordinary traffic, all the time.
	stop := traffic(ctx, catalog, 200, 20)
	defer func() { stop() }()

	sli := map[string]float64{"completed": 1, "missed_incidents": 0, "false_alarms": 0}
	for n, phase := range w.Phases {
		end, err := w.begin(ctx, r, client, catalog, phase)
		if err != nil {
			return nil, err
		}
		// An incident needs a moment before anyone can see it.
		time.Sleep(5 * time.Second)
		var named []string
		for range 3 {
			alerts, ok, err := w.ask(ctx, r, source)
			if err != nil || !ok {
				end()
				return map[string]float64{"completed": 0}, err
			}
			named = append(named, alerts...)
			if incidents[phase] == "" && len(named) > 0 || slices.Contains(named, phase) {
				break
			}
		}
		end()
		slices.Sort(named)
		named = slices.Compact(named)
		verdict := "✅"
		if incidents[phase] != "" && !slices.Contains(named, phase) {
			sli["missed_incidents"]++
			verdict = "❌"
		}
		if slices.ContainsFunc(named, func(a string) bool { return a != phase }) {
			sli["false_alarms"]++
			verdict = "❌"
		}
		r.printf("   %d. %s %s%s\n      your check said: %v\n", n+1, verdict, incidents[phase], calm[phase], named)
		// The next phase starts from a healthy replica set.
		if err := r.Cluster.WaitHealthy(ctx, time.Minute); err != nil {
			return nil, err
		}
		time.Sleep(2 * time.Second)
	}
	return sli, nil
}

// begin starts a phase, and returns what ends it.
func (w *watchRun) begin(ctx context.Context, r *Runner, client *mongo.Client, catalog *mongo.Collection, phase string) (end func(), err error) {
	switch phase {
	case "spike":
		stop := traffic(ctx, catalog, 1000, 100)
		return func() { stop() }, nil
	case "missing_index":
		return every(ctx, 10, 2, func(ctx context.Context, i int) {
			var docs []bson.Raw
			if cur, err := catalog.Find(ctx, bson.D{{Key: "color", Value: fmt.Sprintf("c%d", i%5000)}}); err == nil {
				_ = cur.All(ctx, &docs)
			}
		}), nil
	case "long_transaction":
		s, err := client.StartSession()
		if err != nil {
			return nil, err
		}
		if err := s.StartTransaction(); err != nil {
			return nil, err
		}
		// A document that the traffic does not change, so that nobody waits.
		_, err = catalog.UpdateOne(mongo.NewSessionContext(ctx, s), bson.D{{Key: "_id", Value: int32(19999)}}, bson.D{{Key: "$inc", Value: bson.D{{Key: "sold", Value: 1}}}})
		return func() {
			_ = s.AbortTransaction(context.WithoutCancel(ctx))
			s.EndSession(context.WithoutCancel(ctx))
		}, err
	case "replication_lag":
		p, err := r.Cluster.Primary(ctx, -1)
		if err != nil {
			return nil, err
		}
		i := (p + 1) % members
		return func() { _ = r.Cluster.Unlock(context.WithoutCancel(ctx), i) }, r.Cluster.Lock(ctx, i)
	}
	return func() {}, nil
}

// ask runs the learner's check once.
func (w *watchRun) ask(ctx context.Context, r *Runner, source []byte) (alerts []string, ok bool, err error) {
	var out bytes.Buffer
	ok, err = r.mongosh(ctx, source, &out, 30*time.Second, r.Cluster.URI(), func(ctx context.Context, script string) *exec.Cmd {
		return r.Cluster.command(ctx, 0, true, script)
	})
	said := false
	for line := range strings.Lines(out.String()) {
		if rest, found := strings.CutPrefix(line, "@alerts "); found {
			if json.Unmarshal([]byte(rest), &alerts) != nil {
				r.printf("⚠️  check() must return a list of names, not %.80s\n", rest)
				return nil, false, err
			}
			said = true
		} else {
			r.printf("      %s", line)
		}
	}
	return alerts, ok && said, err
}

// traffic reads and writes single documents of the catalog by their _id.
func traffic(ctx context.Context, catalog *mongo.Collection, reads, writes float64) (stop func()) {
	a := every(ctx, reads, 8, func(ctx context.Context, i int) {
		_ = catalog.FindOne(ctx, bson.D{{Key: "_id", Value: int32(i * 7919 % 19000)}}).Err()
	})
	b := every(ctx, writes, 2, func(ctx context.Context, i int) {
		_, _ = catalog.UpdateOne(ctx, bson.D{{Key: "_id", Value: int32(i * 7919 % 19000)}}, bson.D{{Key: "$inc", Value: bson.D{{Key: "sold", Value: 1}}}})
	})
	return func() { a(); b() }
}

// every calls do at a rate per second from several goroutines until stop.
func every(ctx context.Context, rate float64, workers int, do func(context.Context, int)) (stop func()) {
	ctx, cancel := context.WithCancel(ctx)
	var wg sync.WaitGroup
	for w := range workers {
		wg.Go(func() {
			tick := time.NewTicker(time.Duration(float64(workers) / rate * float64(time.Second)))
			defer tick.Stop()
			for i := w; ; i += workers {
				select {
				case <-ctx.Done():
					return
				case <-tick.C:
					do(ctx, i)
				}
			}
		})
	}
	return func() { cancel(); wg.Wait() }
}
