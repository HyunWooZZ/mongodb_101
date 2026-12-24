package quest

import (
	"context"
	"fmt"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// profiled runs do and returns how many documents of the collection ns
// ("studio.matches") all operations read meanwhile. The primary's profiler
// counts them, so it does not matter how the learner's code reads.
func (r *Runner) profiled(ctx context.Context, ns string, do func() error) (docs int64, err error) {
	client, err := r.Cluster.Client()
	if err != nil {
		return 0, err
	}
	db := client.Database("studio")
	level := func(n int) error {
		return db.RunCommand(ctx, bson.D{{Key: "profile", Value: n}}).Err()
	}
	// The collection can only be changed while the profiler is off. The
	// default of 1 MB would drop entries of a busy run.
	if err := level(0); err != nil {
		return 0, err
	}
	profile := db.Collection("system.profile")
	if err := profile.Drop(ctx); err != nil {
		return 0, err
	}
	if err := db.CreateCollection(ctx, "system.profile", options.CreateCollection().SetCapped(true).SetSizeInBytes(64<<20)); err != nil {
		return 0, err
	}
	if err := level(2); err != nil {
		return 0, err
	}
	doErr := do()
	if err := level(0); err != nil {
		return 0, err
	}
	if doErr != nil {
		return 0, doErr
	}
	cur, err := profile.Aggregate(ctx, bson.A{
		bson.D{{Key: "$match", Value: bson.D{{Key: "ns", Value: ns}, {Key: "docsExamined", Value: bson.D{{Key: "$gt", Value: 0}}}}}},
		bson.D{{Key: "$group", Value: bson.D{{Key: "_id", Value: nil}, {Key: "docs", Value: bson.D{{Key: "$sum", Value: "$docsExamined"}}}}}},
	})
	if err != nil {
		return 0, fmt.Errorf("read the profile: %w", err)
	}
	var out []struct {
		Docs int64 `bson:"docs"`
	}
	if err := cur.All(ctx, &out); err != nil || len(out) == 0 {
		return 0, err
	}
	return out[0].Docs, nil
}
