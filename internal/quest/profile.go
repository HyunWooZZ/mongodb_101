package quest

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// profiled runs do and returns how many documents of a collection
// ("studio.matches"), or of a whole database ("studio"), all operations read
// meanwhile. The primary's profiler counts them, so it does not matter how
// the learner's code reads. Reads from secondaries are not seen.
func (r *Runner) profiled(ctx context.Context, ns string, do func() error) (docs int64, err error) {
	name, collection, _ := strings.Cut(ns, ".")
	filter := bson.D{{Key: "docsExamined", Value: bson.D{{Key: "$gt", Value: 0}}}, {Key: "ns", Value: bson.D{{Key: "$ne", Value: name + ".system.profile"}}}}
	if collection != "" {
		filter[1].Value = ns
	}
	client, err := r.Cluster.Client()
	if err != nil {
		return 0, err
	}
	return profiledOn(ctx, client.Database(name), filter, do)
}

// profiledOn does the same on any database that is not sharded. filter picks
// the profile's entries.
func profiledOn(ctx context.Context, db *mongo.Database, filter bson.D, do func() error) (docs int64, err error) {
	level := func(ctx context.Context, n int) error {
		return db.RunCommand(ctx, bson.D{{Key: "profile", Value: n}}).Err()
	}
	// The collection can only be changed while the profiler is off. The
	// default of 1 MB would drop entries of a busy run.
	if err := level(ctx, 0); err != nil {
		return 0, err
	}
	profile := db.Collection("system.profile")
	if err := profile.Drop(ctx); err != nil {
		return 0, err
	}
	if err := db.CreateCollection(ctx, "system.profile", options.CreateCollection().SetCapped(true).SetSizeInBytes(64<<20)); err != nil {
		return 0, err
	}
	doErr := level(ctx, 2)
	if doErr == nil {
		doErr = do()
	}
	// Also when the check was interrupted: a profiler that stays on slows
	// down everything that comes after it.
	offCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if err := errors.Join(doErr, level(offCtx, 0)); err != nil {
		return 0, err
	}
	cur, err := profile.Aggregate(ctx, bson.A{
		bson.D{{Key: "$match", Value: filter}},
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
