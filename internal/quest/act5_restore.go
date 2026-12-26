package quest

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/writeconcern"
)

func init() { runKinds["restore"] = func() RunSpec { return &restoreRun{} } }

// restoreRun plays L16: a dump is made, the game goes on, somebody ruins the
// purchases and drops the collection, and the game still goes on. Then the
// learner's shell script has to bring the purchases back. SLIs:
//
//	lost_purchases   purchases that were confirmed and are not there
//	wrong_purchases  purchases with a wrong amount, or that were refunded
//	                 (deleted) before the accident and are back
//	damaged_players  players whose last change was undone
type restoreRun struct {
	Script string `yaml:"script"` // a shell script
	Seed   int64  `yaml:"seed"`
	// Before, Between, and After count the purchases before the dump,
	// between it and the accident, and after the accident.
	Before  int `yaml:"before"`
	Between int `yaml:"between"`
	After   int `yaml:"after"`
}

func (s *restoreRun) Files() []string { return []string{s.Script} }

func (s *restoreRun) Facts() []string {
	return []string{fmt.Sprintf("%s purchases before the dump, %s after it, and %s after the accident", thousands(int64(s.Before)), thousands(int64(s.Between)), thousands(int64(s.After)))}
}

func (s *restoreRun) Validate(*Quest) error {
	if s.Before <= 0 || s.Between <= 0 || s.After <= 0 {
		return errors.New("a restore run needs before, between, and after")
	}
	if !strings.HasPrefix(s.Script, "levels/") || filepath.Ext(s.Script) != ".sh" {
		return errors.New("script must be a .sh file under levels/")
	}
	return nil
}

func (s *restoreRun) Play(ctx context.Context, r *Runner, _ *Quest, _ string) (map[string]float64, error) {
	script, err := os.ReadFile(filepath.Join(r.Root, s.Script))
	if err != nil {
		return nil, err
	}
	client, err := r.Cluster.Client()
	if err != nil {
		return nil, err
	}
	db := client.Database("game", options.Database().SetWriteConcern(writeconcern.Majority()))
	purchases, players := db.Collection("purchases"), db.Collection("players")
	r.printf("🧹 Starting the database game over\n")
	if err := db.Drop(ctx); err != nil {
		return nil, err
	}
	rng := rand.New(rand.NewSource(s.Seed))
	truth, gold := map[string]int64{}, map[string]int64{}
	next := 0
	// play is a stretch of the game: purchases, a few refunds and
	// corrections of older ones, and players who earn gold.
	play := func(n int) error {
		var older []string
		for i := range next {
			if id := fmt.Sprintf("buy-%06d", i); truth[id] > 0 {
				older = append(older, id)
			}
		}
		for range n {
			id, amount := fmt.Sprintf("buy-%06d", next), int64(100*(1+rng.Intn(150)))
			next++
			if _, err := purchases.InsertOne(ctx, bson.D{{Key: "_id", Value: id}, {Key: "amount", Value: amount}}); err != nil {
				return err
			}
			truth[id] = amount
		}
		for i := range min(20, len(older)/2) {
			id := older[rng.Intn(len(older))]
			if truth[id] == 0 {
				continue
			}
			if i%2 == 0 {
				if _, err := purchases.DeleteOne(ctx, bson.D{{Key: "_id", Value: id}}); err != nil {
					return err
				}
				delete(truth, id)
			} else {
				if _, err := purchases.UpdateOne(ctx, bson.D{{Key: "_id", Value: id}}, bson.D{{Key: "$inc", Value: bson.D{{Key: "amount", Value: 50}}}}); err != nil {
					return err
				}
				truth[id] += 50
			}
		}
		for range 100 {
			id := playerID(rng.Intn(200))
			gold[id] += 10
			if _, err := players.UpdateOne(ctx, bson.D{{Key: "_id", Value: id}}, bson.D{{Key: "$set", Value: bson.D{{Key: "gold", Value: gold[id]}}}}, options.UpdateOne().SetUpsert(true)); err != nil {
				return err
			}
		}
		return nil
	}

	if err := play(s.Before); err != nil {
		return nil, err
	}
	r.printf("💾 03:00 the nightly dump: /tmp/backup/dump\n")
	if _, err := r.Cluster.sh(ctx, 0, fmt.Sprintf(`rm -rf /tmp/backup && mongodump --quiet --uri "%s" --db game --out /tmp/backup/dump`, r.Cluster.URI())); err != nil {
		return nil, err
	}
	if err := play(s.Between); err != nil {
		return nil, err
	}
	r.printf("💥 17:42 a script sets the amount of every purchase to 0. Its author notices, and drops the collection\n")
	if _, err := purchases.UpdateMany(ctx, bson.D{}, bson.D{{Key: "$set", Value: bson.D{{Key: "amount", Value: int64(0)}}}}); err != nil {
		return nil, err
	}
	if err := purchases.Drop(ctx); err != nil {
		return nil, err
	}
	// What is gone cannot be refunded or corrected any more.
	kept := truth
	truth = map[string]int64{}
	if err := play(s.After); err != nil {
		return nil, err
	}
	for id, amount := range kept {
		truth[id] = amount
	}
	r.printf("🎮 The game goes on: %d more purchases\n", s.After)

	r.printf("📜 Running %s\n", s.Script)
	rctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	w := &prefixWriter{prefix: "   ", out: r.Out}
	scratch := r.Cluster.Port + 900
	runErr := runInside(rctx, fmt.Sprintf(`cat >/tmp/restore.sh && URI="%s" DUMP=/tmp/backup/dump WORK=/tmp/backup/work SCRATCH_PORT=%d bash /tmp/restore.sh`, r.Cluster.URI(), scratch), script, w,
		func(ctx context.Context, script string) *exec.Cmd { return r.Cluster.command(ctx, 0, true, script) })
	w.flush()
	// A scratch mongod that the script left behind would keep the port, also
	// when the check was interrupted. [-] keeps pkill from finding the shell
	// that runs it.
	_, _ = r.Cluster.sh(context.WithoutCancel(ctx), 0, fmt.Sprintf(`pkill -KILL -f -- "[-]-port %d" ; rm -rf /tmp/backup; true`, scratch))
	if runErr != nil {
		r.printf("⚠️  The script stopped with an error: %v\n", runErr)
		return map[string]float64{"completed": 0}, nil
	}

	r.printf("⚖️  Grading: comparing every purchase and every player\n")
	amounts, err := numbers(ctx, purchases, "amount")
	if err != nil {
		return nil, err
	}
	golds, err := numbers(ctx, players, "gold")
	if err != nil {
		return nil, err
	}
	sli, sample := gradeRestore(truth, amounts, gold, golds)
	r.printf("\n   purchases %d of %d · players %d of %d\n", len(amounts), len(truth), len(golds), len(gold))
	if sample != "" {
		r.printf("   for example: %s\n", sample)
	}
	return sli, nil
}

func numbers(ctx context.Context, c *mongo.Collection, field string) (map[string]int64, error) {
	cur, err := c.Find(ctx, bson.D{})
	if err != nil {
		return nil, err
	}
	out := map[string]int64{}
	for cur.Next(ctx) {
		id, _ := cur.Current.Lookup("_id").StringValueOK()
		out[id], _ = cur.Current.Lookup(field).AsInt64OK()
	}
	return out, cur.Err()
}

func gradeRestore(purchases, gotPurchases, gold, gotGold map[string]int64) (map[string]float64, string) {
	sli := map[string]float64{"completed": 1, "lost_purchases": 0, "wrong_purchases": 0, "damaged_players": 0}
	sample := ""
	for id, amount := range purchases {
		switch got, ok := gotPurchases[id]; {
		case !ok:
			sli["lost_purchases"]++
			sample = id + " is missing"
		case got != amount:
			sli["wrong_purchases"]++
			sample = fmt.Sprintf("%s has amount %d, and should have %d", id, got, amount)
		}
	}
	for id := range gotPurchases {
		if _, ok := purchases[id]; !ok {
			sli["wrong_purchases"]++
			sample = id + " was refunded before the accident, and is back"
		}
	}
	for id, g := range gold {
		if gotGold[id] != g {
			sli["damaged_players"]++
			sample = fmt.Sprintf("player %s has %d gold, and had %d", id, gotGold[id], g)
		}
	}
	return sli, sample
}
