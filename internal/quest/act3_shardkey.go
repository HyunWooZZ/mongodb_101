package quest

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"path/filepath"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func init() { runKinds["shardkey"] = func() RunSpec { return &shardKeyRun{} } }

// shardKeyRun grades the shard key that the learner's script gives
// studio.matches. SLIs:
//
//	scattered_queries    queries of the workload that ask every shard
//	busiest_shard_share  the busiest shard's part of the matches that are
//	                     played after the collection was sharded
type shardKeyRun struct {
	Script  string `yaml:"script"`
	Queries string `yaml:"queries"`
	Matches int    `yaml:"matches"` // before sharding
	Tonight int    `yaml:"tonight"` // after it
	Players int    `yaml:"players"`
	Seed    int64  `yaml:"seed"`
}

func (k *shardKeyRun) Files() []string { return []string{k.Script} }

func (k *shardKeyRun) Facts() []string {
	return []string{fmt.Sprintf("%s matches of %s players, then %s more", thousands(int64(k.Matches)), thousands(int64(k.Players)), thousands(int64(k.Tonight))), "queries in " + k.Queries}
}

func (k *shardKeyRun) Validate(*Quest) error {
	if k.Matches <= 0 || k.Tonight <= 0 || k.Players <= 0 || k.Queries == "" {
		return errors.New("a shardkey run needs matches, tonight, players, and queries")
	}
	return needScript(k.Script)
}

func (k *shardKeyRun) docs(rng *rand.Rand, from, n int) []any {
	docs := make([]any, n)
	for i := range docs {
		// Most players live in one region.
		region := "asia"
		if r := rng.Intn(10); r > 5 {
			region = []string{"europe", "north-america", "south-america"}[r%3]
		}
		docs[i] = bson.D{
			{Key: "_id", Value: fmt.Sprintf("m-%08d", from+i)},
			{Key: "playerId", Value: playerID(rng.Intn(k.Players))},
			{Key: "region", Value: region},
			{Key: "result", Value: []string{"win", "loss"}[rng.Intn(2)]},
			{Key: "startedAt", Value: lobbyEpoch.Add(time.Duration(from+i) * 10 * time.Second)},
			{Key: "replay", Value: strings.Repeat("x", 200)},
		}
	}
	return docs
}

func (k *shardKeyRun) Play(ctx context.Context, r *Runner, _ *Quest, _ string) (map[string]float64, error) {
	queries, err := loadQueries(filepath.Join(r.Root, k.Queries))
	if err != nil {
		return nil, err
	}
	s, err := r.Cluster.Sharded()
	if err != nil {
		return nil, err
	}
	defer s.Close(context.WithoutCancel(ctx))
	matches := s.mongos.Database("studio").Collection("matches")
	r.printf("🧹 Filling studio.matches with %s matches, all on one shard\n", thousands(int64(k.Matches)))
	if err := matches.Drop(ctx); err != nil {
		return nil, err
	}
	rng := rand.New(rand.NewSource(k.Seed))
	insert := func(from, n int) error {
		for at := from; at < from+n; at += 5000 {
			if _, err := matches.InsertMany(ctx, k.docs(rng, at, min(5000, from+n-at)), options.InsertMany().SetOrdered(false)); err != nil {
				return err
			}
		}
		return nil
	}
	if err := insert(0, k.Matches); err != nil {
		return nil, err
	}
	if ok, err := r.scriptAt(ctx, k.Script, 2*time.Minute, s.URI(), s.command); err != nil {
		return nil, err
	} else if !ok {
		return map[string]float64{"completed": 0}, nil
	}
	key, err := s.key(ctx, "studio.matches")
	if err != nil {
		return nil, err
	}
	if key == nil {
		r.printf("⚠️  studio.matches is not sharded after your script\n")
		return map[string]float64{"completed": 0}, nil
	}
	r.printf("⏳ Shard key %v: waiting for the balancer\n", key)
	if err := s.waitBalanced(ctx, "studio.matches", 90*time.Second); err != nil {
		return nil, err
	}
	r.printf("🎮 Tonight's matches: %s\n", thousands(int64(k.Tonight)))
	if err := insert(k.Matches, k.Tonight); err != nil {
		return nil, err
	}
	busiest, counts, err := s.share(ctx, "studio", "matches", bson.D{{Key: "_id", Value: bson.D{{Key: "$gte", Value: fmt.Sprintf("m-%08d", k.Matches)}}}})
	if err != nil {
		return nil, err
	}
	r.printf("⚖️  Tonight's matches by shard: %d and %d\n", counts[0], counts[1])
	n, err := r.scattered(ctx, s, "matches", queries)
	if err != nil {
		return nil, err
	}
	return map[string]float64{"completed": 1, "scattered_queries": float64(n), "busiest_shard_share": busiest}, nil
}
