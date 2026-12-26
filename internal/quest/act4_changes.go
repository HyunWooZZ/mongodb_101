package quest

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readconcern"
	"go.mongodb.org/mongo-driver/v2/mongo/writeconcern"
)

func init() { runKinds["changes"] = func() RunSpec { return &changesRun{} } }

// changesRun plays L11: the shop writes purchases, and the learner's program
// follows them with a change stream and keeps studio.spending up to date,
// while quest crashes and restarts it. SLIs, summed over the players:
//
//	missed_changes    purchases that studio.spending does not count
//	repeated_changes  purchases that it counts more than once
//	wrong_amounts     players whose sum does not fit their purchases
type changesRun struct {
	Program   string  `yaml:"program"`
	Purchases int     `yaml:"purchases"`
	Rate      float64 `yaml:"rate"`
	Players   int     `yaml:"players"`
	Seed      int64   `yaml:"seed"`
	// CatchUp is how long the program may take after the last purchase.
	CatchUp Duration `yaml:"catch_up"`
}

func (h *changesRun) Files() []string { return []string{h.Program} }

func (h *changesRun) Facts() []string {
	return []string{
		fmt.Sprintf("%s purchases at %s/s by %s players", thousands(int64(h.Purchases)), thousands(int64(h.Rate)), thousands(int64(h.Players))),
		fmt.Sprintf("up to %s to catch up at the end", h.CatchUp.Duration),
	}
}

func (h *changesRun) Validate(*Quest) error {
	if h.Purchases <= 0 || h.Rate <= 0 || h.Players <= 0 || h.CatchUp.Duration <= 0 {
		return errors.New("a changes run needs purchases, rate, players, and catch_up")
	}
	return needProgram(h.Program)
}

type spending struct {
	Player    string `bson:"_id"`
	Purchases int64  `bson:"purchases"`
	Spent     int64  `bson:"spent"`
}

func (h *changesRun) Play(ctx context.Context, r *Runner, q *Quest, _ string) (map[string]float64, error) {
	bin, ok := r.build(ctx, h.Program)
	if !ok {
		return nil, nil
	}
	client, err := r.Cluster.Client()
	if err != nil {
		return nil, err
	}
	db := client.Database("studio", options.Database().SetReadConcern(readconcern.Majority()).SetWriteConcern(writeconcern.Majority()))
	r.printf("🧹 Emptying studio.purchases, studio.spending, and studio.progress\n")
	for _, name := range []string{"purchases", "spending", "progress"} {
		if err := db.Collection(name).Drop(ctx); err != nil {
			return nil, err
		}
		// A change stream can only follow what exists already on a server
		// that has just been emptied.
		if err := db.CreateCollection(ctx, name); err != nil {
			return nil, err
		}
	}
	svc, ok, err := r.startService(ctx, bin, 1, func(answer) {}, nil)
	if err != nil {
		return nil, err
	}
	if !ok {
		return map[string]float64{"completed": 0}, nil
	}
	r.printf("🎮 Running: %d purchases at %.0f/s\n", h.Purchases, h.Rate)
	waitChaos := r.startChaos(ctx, q.Chaos, svc)
	if err := h.shop(ctx, db.Collection("purchases")); err != nil {
		svc.Finish(0)
		return nil, err
	}
	if err := waitChaos(); err != nil {
		svc.Finish(0)
		return nil, err
	}

	r.printf("⏳ The shop closes. Waiting up to %s for your program to catch up\n", h.CatchUp.Duration)
	var sli map[string]float64
	sample := ""
	deadline := time.Now().Add(h.CatchUp.Duration)
	// A program that still makes progress is slow, not wrong: it gets the
	// time. One that has not counted anything for a while is done.
	last, still := -1.0, 0
	for calm := 0; ; {
		if sli, sample, err = h.grade(ctx, db); err != nil {
			svc.Finish(0)
			return nil, err
		}
		// Right twice in a row, a second apart: nothing is on its way that
		// would be counted again.
		if calm++; sli["missed_changes"] > 0 || sli["wrong_amounts"] > 0 {
			calm = 0
		}
		if still++; sli["missed_changes"] != last {
			last, still = sli["missed_changes"], 0
		}
		if calm == 2 || still == 6 || time.Now().After(deadline) || ctx.Err() != nil {
			break
		}
		time.Sleep(time.Second)
	}
	sli["completed"] = 0
	if svc.Finish(15 * time.Second) {
		sli["completed"] = 1
	}
	r.printf("⚖️  Missed %.0f · counted again %.0f\n", sli["missed_changes"], sli["repeated_changes"])
	if sample != "" {
		r.printf("   for example: %s\n", sample)
	}
	return sli, r.Cluster.WaitHealthy(ctx, 2*time.Minute)
}

// shop writes the purchases in small batches at the run's rate. A batch that
// a failover interrupts is written again: its IDs make that harmless.
func (h *changesRun) shop(ctx context.Context, c *mongo.Collection) error {
	rng := rand.New(rand.NewSource(h.Seed))
	start := time.Now()
	const size = 10
	for at := 0; at < h.Purchases; at += size {
		var docs []any
		for i := at; i < min(at+size, h.Purchases); i++ {
			item := shopItems[rng.Intn(len(shopItems))]
			docs = append(docs, bson.D{
				{Key: "_id", Value: fmt.Sprintf("buy-%x-%06d", h.Seed, i)},
				{Key: "playerId", Value: playerID(rng.Intn(h.Players))},
				{Key: "itemId", Value: item.id}, {Key: "amount", Value: item.price},
			})
		}
		for try := 0; ; try++ {
			_, err := c.InsertMany(ctx, docs, options.InsertMany().SetOrdered(false))
			if err == nil || mongo.IsDuplicateKeyError(err) {
				break
			}
			if try == 20 || ctx.Err() != nil {
				return fmt.Errorf("the shop cannot write: %w", err)
			}
			time.Sleep(time.Second)
		}
		time.Sleep(time.Until(start.Add(time.Duration(float64(at+size) / h.Rate * float64(time.Second)))))
	}
	return nil
}

func (h *changesRun) grade(ctx context.Context, db *mongo.Database) (map[string]float64, string, error) {
	read := func(coll string, pipeline bson.A) (map[string]spending, error) {
		cur, err := db.Collection(coll).Aggregate(ctx, pipeline)
		if err != nil {
			return nil, err
		}
		var rows []spending
		if err := cur.All(ctx, &rows); err != nil {
			return nil, err
		}
		m := map[string]spending{}
		for _, row := range rows {
			m[row.Player] = row
		}
		return m, nil
	}
	want, err := read("purchases", bson.A{bson.D{{Key: "$group", Value: bson.D{
		{Key: "_id", Value: "$playerId"}, {Key: "purchases", Value: bson.D{{Key: "$sum", Value: 1}}}, {Key: "spent", Value: bson.D{{Key: "$sum", Value: inEuroCents}}}}}}})
	if err != nil {
		return nil, "", err
	}
	got, err := read("spending", bson.A{})
	if err != nil {
		return nil, "", err
	}
	sli, sample := gradeSpending(want, got)
	return sli, sample, nil
}

// inEuroCents is what studio.Exchange (Java) makes of a purchase's amount.
var inEuroCents = bson.D{{Key: "$toLong", Value: bson.D{{Key: "$divide", Value: bson.A{bson.D{{Key: "$multiply", Value: bson.A{"$amount", 9}}}, 10}}}}}

func gradeSpending(want, got map[string]spending) (map[string]float64, string) {
	sli := map[string]float64{"missed_changes": 0, "repeated_changes": 0, "wrong_amounts": 0}
	sample := ""
	for id, w := range want {
		g := got[id]
		sli["missed_changes"] += float64(max(0, w.Purchases-g.Purchases))
		sli["repeated_changes"] += float64(max(0, g.Purchases-w.Purchases))
		if g.Spent != w.Spent {
			sli["wrong_amounts"]++
			sample = fmt.Sprintf("%s made %d purchases for %d, and studio.spending says %d for %d", id, w.Purchases, w.Spent, g.Purchases, g.Spent)
		}
	}
	return sli, sample
}
