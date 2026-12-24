package quest

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func init() { runKinds["reshard"] = func() RunSpec { return &reshardRun{} } }

// reshardRun plays L10: most events belong to one guild, so the shard that
// holds it takes most writes. The learner's script has to spread them while
// the game goes on writing. SLIs:
//
//	lost_writes          confirmed events that are gone at the end
//	failed_writes        events the game could not write
//	busiest_shard_share  the busiest shard's part of the events written after
//	                     the script
//	scattered_queries    queries of the workload that ask every shard
type reshardRun struct {
	Script  string  `yaml:"script"`
	Queries string  `yaml:"queries"`
	Events  int     `yaml:"events"` // before the script
	After   int     `yaml:"after"`  // measured after it
	Rate    float64 `yaml:"rate"`   // of the game's writes meanwhile
	Seed    int64   `yaml:"seed"`
}

func (h *reshardRun) Files() []string { return []string{h.Script} }

func (h *reshardRun) Facts() []string {
	return []string{fmt.Sprintf("%s events, 7 of 10 of them in one guild", thousands(int64(h.Events))), fmt.Sprintf("the game writes %s/s while your script runs", thousands(int64(h.Rate))), "queries in " + h.Queries}
}

func (h *reshardRun) Validate(*Quest) error {
	if h.Events <= 0 || h.After <= 0 || h.Rate <= 0 || h.Queries == "" {
		return errors.New("a reshard run needs events, after, rate, and queries")
	}
	return needScript(h.Script)
}

func guildEvent(rng *rand.Rand, id string) bson.D {
	guild := "guild-world"
	if rng.Intn(10) >= 7 {
		guild = fmt.Sprintf("guild-%03d", rng.Intn(300))
	}
	return bson.D{
		{Key: "_id", Value: id},
		{Key: "guildId", Value: guild},
		{Key: "playerId", Value: playerID(rng.Intn(5000))},
		{Key: "kind", Value: []string{"chat", "raid", "gift"}[rng.Intn(3)]},
		{Key: "note", Value: strings.Repeat("x", 150)},
	}
}

func (h *reshardRun) Play(ctx context.Context, r *Runner, _ *Quest, _ string) (map[string]float64, error) {
	queries, err := loadQueries(filepath.Join(r.Root, h.Queries))
	if err != nil {
		return nil, err
	}
	s, err := r.Cluster.Sharded()
	if err != nil {
		return nil, err
	}
	defer s.Close(context.WithoutCancel(ctx))
	db := s.mongos.Database("studio")
	r.printf("🧹 Filling studio.guild_events with %s events, sharded by { guildId: 1 }\n", thousands(int64(h.Events)))
	// Whatever an earlier script left behind goes too.
	names, err := db.ListCollectionNames(ctx, bson.D{{Key: "name", Value: bson.Regex{Pattern: "^guild_events"}}})
	if err != nil {
		return nil, err
	}
	for _, name := range append(names, "guild_events") {
		if err := db.Collection(name).Drop(ctx); err != nil {
			return nil, err
		}
	}
	if err := s.mongos.Database("admin").RunCommand(ctx, bson.D{{Key: "shardCollection", Value: "studio.guild_events"}, {Key: "key", Value: bson.D{{Key: "guildId", Value: 1}}}}).Err(); err != nil {
		return nil, err
	}
	events := db.Collection("guild_events")
	rng := rand.New(rand.NewSource(h.Seed))
	fill := func(prefix string, n int) error {
		for at := 0; at < n; at += 5000 {
			var docs []any
			for i := at; i < min(at+5000, n); i++ {
				docs = append(docs, guildEvent(rng, fmt.Sprintf("%s-%07d", prefix, i)))
			}
			if _, err := events.InsertMany(ctx, docs, options.InsertMany().SetOrdered(false)); err != nil {
				return err
			}
		}
		return nil
	}
	if err := fill("old", h.Events); err != nil {
		return nil, err
	}

	game := h.play(ctx, events)
	time.Sleep(time.Second)
	r.printf("🎮 The game writes %.0f events/s\n", h.Rate)
	started := time.Now()
	ok, err := r.scriptAt(ctx, h.Script, 3*time.Minute, s.URI(), s.command)
	r.printf("   (your script took %s)\n", time.Since(started).Round(time.Second))
	time.Sleep(2 * time.Second)
	confirmed, failed, sample := game()
	if err != nil {
		return nil, err
	}
	if !ok {
		return map[string]float64{"completed": 0}, nil
	}
	if err := s.waitBalanced(ctx, "studio.guild_events", 60*time.Second); err != nil {
		return nil, fmt.Errorf("%w (is studio.guild_events still sharded?)", err)
	}
	if err := fill("new", h.After); err != nil {
		return nil, err
	}

	stored, err := events.CountDocuments(ctx, bson.D{{Key: "_id", Value: bson.Regex{Pattern: "^live-"}}})
	if err != nil {
		return nil, err
	}
	busiest, counts, err := s.share(ctx, "studio", "guild_events", bson.D{{Key: "_id", Value: bson.Regex{Pattern: "^new-"}}})
	if err != nil {
		return nil, err
	}
	r.printf("⚖️  Written meanwhile: %d confirmed, %d of them still there, %d failed · afterwards by shard: %d and %d\n", confirmed, stored, failed, counts[0], counts[1])
	if sample != "" {
		r.printf("   a failed write: %.150s\n", sample)
	}
	n, err := r.scattered(ctx, s, "guild_events", queries)
	if err != nil {
		return nil, err
	}
	return map[string]float64{"completed": 1, "lost_writes": float64(max(0, confirmed-stored)), "failed_writes": float64(failed),
		"busiest_shard_share": busiest, "scattered_queries": float64(n)}, nil
}

// play writes events at the run's rate until stop is called. A write whose
// outcome is unknown counts as failed: the driver has tried again already.
func (h *reshardRun) play(ctx context.Context, events *mongo.Collection) (stop func() (confirmed, failed int64, sample string)) {
	ctx, cancel := context.WithCancel(ctx)
	var ok, bad atomic.Int64
	var example atomic.Value
	example.Store("")
	var wg sync.WaitGroup
	const writers = 8
	for w := range writers {
		wg.Go(func() {
			rng := rand.New(rand.NewSource(h.Seed + int64(w)))
			tick := time.NewTicker(time.Duration(writers / h.Rate * float64(time.Second)))
			defer tick.Stop()
			for i := 0; ; i++ {
				select {
				case <-ctx.Done():
					return
				case <-tick.C:
				}
				// Not ctx: a write in progress is finished, so that every
				// outcome is known.
				wctx, done := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
				_, err := events.InsertOne(wctx, guildEvent(rng, fmt.Sprintf("live-%d-%07d", w, i)))
				done()
				if err != nil {
					bad.Add(1)
					example.Store(err.Error())
				} else {
					ok.Add(1)
				}
			}
		})
	}
	return func() (int64, int64, string) {
		cancel()
		wg.Wait()
		return ok.Load(), bad.Load(), example.Load().(string)
	}
}
