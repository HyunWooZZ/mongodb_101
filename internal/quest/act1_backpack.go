package quest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"slices"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func init() { runKinds["backpack"] = func() RunSpec { return &backpackRun{} } }

// backpackRun plays L4: players collect items, then open their backpacks. How
// the items are stored is up to the learner, so the referee looks only at the
// answers and at what the server did. SLIs:
//
//	wrong_screens         screens that do not show the 20 newest items
//	wrong_counts          backpacks that do not count all of their items
//	largest_document_kb   the largest document in the learner's database
//	documents_per_screen  documents read to open a backpack (profiler)
//	unanswered_requests   requests without an answer at the end
type backpackRun struct {
	Program string `yaml:"program"`
	Players int    `yaml:"players"`
	Items   int    `yaml:"items"`
	// WhaleItems is how many of the items one player collects.
	WhaleItems int      `yaml:"whale_items"`
	Rate       float64  `yaml:"rate"`
	Seed       int64    `yaml:"seed"`
	Timeout    Duration `yaml:"timeout"`
}

const (
	backpackDB = "backpack"
	screenSize = 20
)

func (b *backpackRun) Files() []string { return []string{b.Program} }

func (b *backpackRun) Facts() []string {
	return []string{
		fmt.Sprintf("%s players collect %s items, one of them %s", thousands(int64(b.Players)), thousands(int64(b.Items)), thousands(int64(b.WhaleItems))),
		"then they open their backpacks",
	}
}

func (b *backpackRun) Validate(*Quest) error {
	if b.Players < 100 || b.WhaleItems <= screenSize || b.Items <= b.WhaleItems || b.Rate <= 0 || b.Timeout.Duration <= 0 {
		return errors.New("a backpack run needs players, items, whale_items, rate, and timeout")
	}
	return needProgram(b.Program)
}

func (b *backpackRun) Play(ctx context.Context, r *Runner, _ *Quest, dir string) (map[string]float64, error) {
	bin, ok := r.build(ctx, b.Program)
	if !ok {
		return nil, nil
	}
	client, err := r.Cluster.Client()
	if err != nil {
		return nil, err
	}
	db := client.Database(backpackDB)
	r.printf("🧹 Dropping the database %s\n", backpackDB)
	if err := db.Drop(ctx); err != nil {
		return nil, err
	}

	// Nothing fails here, so nobody asks twice: on a slow machine a repeated
	// request would only look like an item that was found twice.
	collect, err := newClients(dir, b.Rate, b.Timeout.Duration, b.Timeout.Duration)
	if err != nil {
		return nil, err
	}
	// The truth: every player's items in the order they were found. Items
	// are found a second apart, so "newest" is never a tie.
	rng := rand.New(rand.NewSource(b.Seed))
	owners := make([]int, b.Items)
	for i := range owners {
		if i >= b.WhaleItems {
			owners[i] = 1 + rng.Intn(b.Players-1) // player 0 is the whale
		}
	}
	rng.Shuffle(len(owners), func(i, j int) { owners[i], owners[j] = owners[j], owners[i] })
	truth := map[string][]string{}
	kinds := []string{"sword", "shield", "potion", "map", "ring"}
	for i, owner := range owners {
		player, item := playerID(owner), fmt.Sprintf("item-%06d", i)
		truth[player] = append(truth[player], item)
		if err := collect.Add(item, map[string]any{"op": "add", "playerId": player, "item": map[string]any{
			"itemId": item, "kind": kinds[rng.Intn(len(kinds))],
			"foundAt": map[string]any{"$date": lobbyEpoch.Add(time.Duration(i) * time.Second).Format(time.RFC3339)},
		}}, false); err != nil {
			return nil, err
		}
	}
	screens, err := newClients(dir, 500, b.Timeout.Duration, b.Timeout.Duration)
	if err != nil {
		return nil, err
	}
	counts, err := newClients(dir, 500, b.Timeout.Duration, b.Timeout.Duration)
	if err != nil {
		return nil, err
	}
	for i := range 200 {
		player := playerID(i * (b.Players / 200))
		if err := screens.Add("open-"+player, map[string]any{"op": "open", "playerId": player}, false); err != nil {
			return nil, err
		}
		if err := counts.Add("count-"+player, map[string]any{"op": "count", "playerId": player}, false); err != nil {
			return nil, err
		}
	}

	svc, ok, err := r.startService(ctx, bin, 1, func(a answer) {
		collect.answered(a)
		screens.answered(a)
		counts.answered(a)
	}, nil, "-db", backpackDB)
	if err != nil {
		return nil, err
	}
	if !ok {
		return map[string]float64{"completed": 0}, nil
	}
	r.printf("🎮 %s items are found at %.0f/s\n", thousands(int64(b.Items)), b.Rate)
	open := collect.Play(ctx, svc, 1)
	r.printf("🎮 %d players open their backpacks\n", len(screens.order))
	read, err := r.profiled(ctx, backpackDB, func() error {
		open += screens.Play(ctx, svc, 1)
		return nil
	})
	if err != nil {
		svc.Finish(0)
		return nil, err
	}
	open += counts.Play(ctx, svc, 1)
	clean := svc.Finish(15 * time.Second)

	r.printf("⚖️  Grading: comparing the screens, and measuring the documents\n")
	largest, where, err := largestDocument(ctx, db)
	if err != nil {
		return nil, err
	}
	sli := map[string]float64{"completed": 0, "unanswered_requests": float64(open), "wrong_screens": 0, "wrong_counts": 0,
		"largest_document_kb": float64(largest) / 1024, "documents_per_screen": float64(read) / float64(len(screens.order))}
	if clean {
		sli["completed"] = 1
	}
	sample := ""
	for player, items := range truth {
		if s, asked := screens.reqs["open-"+player]; asked && !sameScreen(s.Value, items) {
			sli["wrong_screens"]++
			sample = fmt.Sprintf("%s: %.200s", player, s.Value)
		}
		if c, asked := counts.reqs["count-"+player]; asked && !sameValue(c.Value, float64(len(items))) {
			sli["wrong_counts"]++
			sample = fmt.Sprintf("%s has %d items, not %.60s", player, len(items), c.Value)
		}
	}
	if sample != "" {
		r.printf("   for example: %s\n", sample)
	}
	r.printf("   the largest document is in %s\n", where)
	return sli, nil
}

// sameScreen compares an answer with the newest items, newest first.
func sameScreen(value string, items []string) bool {
	want := slices.Clone(items[max(0, len(items)-screenSize):])
	slices.Reverse(want)
	var got struct {
		Value []string `json:"value"`
	}
	return json.Unmarshal([]byte(value), &got) == nil && slices.Equal(got.Value, want)
}

func sameValue(value string, want float64) bool {
	var got struct {
		Value *float64 `json:"value"`
	}
	return json.Unmarshal([]byte(value), &got) == nil && got.Value != nil && *got.Value == want
}

// largestDocument returns the size in bytes of the largest document in db.
func largestDocument(ctx context.Context, db *mongo.Database) (size int64, where string, err error) {
	names, err := db.ListCollectionNames(ctx, bson.D{{Key: "name", Value: bson.D{{Key: "$not", Value: bson.Regex{Pattern: `^system\.`}}}}, {Key: "type", Value: "collection"}})
	if err != nil {
		return 0, "", err
	}
	where = "none"
	for _, name := range names {
		cur, err := db.Collection(name).Aggregate(ctx, bson.A{bson.D{{Key: "$group", Value: bson.D{
			{Key: "_id", Value: nil}, {Key: "size", Value: bson.D{{Key: "$max", Value: bson.D{{Key: "$bsonSize", Value: "$$ROOT"}}}}}}}}})
		if err != nil {
			return 0, "", err
		}
		var out []struct {
			Size int64 `bson:"size"`
		}
		if err := cur.All(ctx, &out); err != nil {
			return 0, "", err
		}
		if len(out) == 1 && out[0].Size > size {
			size, where = out[0].Size, name
		}
	}
	return size, where, nil
}
