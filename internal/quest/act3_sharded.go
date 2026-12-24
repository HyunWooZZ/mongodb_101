package quest

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// sharded is Act 3's cluster (scripts/sharded.sh): a mongos, and two shards
// on the two ports after it.
type sharded struct {
	c      *Cluster
	port   int
	mongos *mongo.Client
	shards [2]*mongo.Client
}

func (c *Cluster) Sharded() (*sharded, error) {
	s := &sharded{c: c, port: c.Port + 1000}
	var err error
	if s.mongos, err = mongo.Connect(options.Client().ApplyURI(s.URI()).SetAppName("quest")); err != nil {
		return nil, err
	}
	for i := range s.shards {
		if s.shards[i], err = mongo.Connect(options.Client().ApplyURI(fmt.Sprintf("mongodb://localhost:%d/?directConnection=true", s.port+1+i))); err != nil {
			return nil, err
		}
	}
	return s, nil
}

func (s *sharded) Close(ctx context.Context) {
	for _, cl := range []*mongo.Client{s.mongos, s.shards[0], s.shards[1]} {
		_ = cl.Disconnect(ctx)
	}
}

func (s *sharded) URI() string { return fmt.Sprintf("mongodb://localhost:%d/?appName=quest", s.port) }

// command runs a shell script, with standard input, next to the mongos.
func (s *sharded) command(ctx context.Context, script string) *exec.Cmd {
	if s.c.Dev != "" {
		return exec.CommandContext(ctx, "docker", "exec", "-i", strings.Replace(s.c.Dev, "dev", "sharded", 1), "bash", "-c", script)
	}
	return exec.CommandContext(ctx, "kubectl", "-n", "mongo", "exec", "-i", "deploy/sharded", "--", "bash", "-c", script)
}

// key returns the shard key of a collection, nil if it is not sharded.
func (s *sharded) key(ctx context.Context, ns string) (bson.D, error) {
	var out struct {
		Key bson.D `bson:"key"`
	}
	err := s.mongos.Database("config").Collection("collections").FindOne(ctx, bson.D{{Key: "_id", Value: ns}}).Decode(&out)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, nil
	}
	return out.Key, err
}

// waitBalanced waits until the balancer has nothing left to move for ns. It
// is no error if that takes longer than timeout: what is measured then says
// how the data lies.
func (s *sharded) waitBalanced(ctx context.Context, ns string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	calm := 0
	for time.Now().Before(deadline) {
		var out struct {
			Compliant bool `bson:"balancerCompliant"`
		}
		if err := s.mongos.Database("admin").RunCommand(ctx, bson.D{{Key: "balancerCollectionStatus", Value: ns}}).Decode(&out); err != nil {
			return err
		}
		if out.Compliant {
			calm++
		} else {
			calm = 0
		}
		// Compliant right after a migration can still change once.
		if calm == 3 {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
	}
	return nil
}

// share counts the documents that match filter on each shard, and returns
// the busiest shard's part of them.
func (s *sharded) share(ctx context.Context, db, coll string, filter bson.D) (busiest float64, counts [2]int64, err error) {
	for i, cl := range s.shards {
		if counts[i], err = cl.Database(db).Collection(coll).CountDocuments(ctx, filter); err != nil {
			return 0, counts, err
		}
	}
	all := counts[0] + counts[1]
	if all == 0 {
		return 0, counts, errors.New("no shard holds any of the new documents")
	}
	return float64(max(counts[0], counts[1])) / float64(all), counts, nil
}

// shardsOf returns how many shards the mongos asks for a query.
func (s *sharded) shardsOf(ctx context.Context, db, coll string, q lobbyQuery) (int, error) {
	find := bson.D{{Key: "find", Value: coll}, {Key: "filter", Value: q.Filter}}
	if len(q.Sort) > 0 {
		find = append(find, bson.E{Key: "sort", Value: q.Sort})
	}
	if q.Limit > 0 {
		find = append(find, bson.E{Key: "limit", Value: q.Limit})
	}
	var out struct {
		Planner struct {
			Winning struct {
				Shards []bson.Raw `bson:"shards"`
			} `bson:"winningPlan"`
		} `bson:"queryPlanner"`
	}
	err := s.mongos.Database(db).RunCommand(ctx, bson.D{{Key: "explain", Value: find}, {Key: "verbosity", Value: "queryPlanner"}}).Decode(&out)
	return len(out.Planner.Winning.Shards), err
}

// scattered explains the queries of a file and counts those that go to more
// than one shard.
func (r *Runner) scattered(ctx context.Context, s *sharded, coll string, queries []lobbyQuery) (int, error) {
	n := 0
	for _, q := range queries {
		shards, err := s.shardsOf(ctx, "studio", coll, q)
		if err != nil {
			return 0, err
		}
		if shards > 1 {
			n++
		}
		r.printf("   %-34s asks %d of 2 shards\n", q.Name, shards)
	}
	return n, nil
}
