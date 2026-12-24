package quest

import (
	"context"
	"errors"
	"fmt"
	"math"
	"math/rand"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func init() { runKinds["heartbeats"] = func() RunSpec { return &heartbeatsRun{} } }

// heartbeatsRun plays L12: the learner's script creates studio.heartbeats,
// quest fills it, and in the second quest another script makes a report from
// it. SLIs:
//
//	bytes_per_heartbeat   the collection's data, divided by its heartbeats
//	documents_read        documents (or buckets) read for one server's hour
//	retention_error_days  difference between the expiry and 30 days
//	wrong_windows         windows of the report that are missing or wrong
type heartbeatsRun struct {
	Script string `yaml:"script"`
	// Report is the second script, if the quest has one.
	Report  string `yaml:"report"`
	Servers int    `yaml:"servers"`
	Hours   int    `yaml:"hours"`
	Seed    int64  `yaml:"seed"`
}

const (
	beat          = 30 * time.Second
	reportWindow  = 10 * time.Minute
	retentionDays = 30
)

func (h *heartbeatsRun) beats() int { return h.Hours * int(time.Hour/beat) }

func (h *heartbeatsRun) Files() []string {
	if h.Report == "" {
		return []string{h.Script}
	}
	return []string{h.Report, h.Script}
}

func (h *heartbeatsRun) Facts() []string {
	return []string{fmt.Sprintf("%d servers, a heartbeat every %s for %d hours: about %s", h.Servers, beat, h.Hours, thousands(int64(h.Servers*h.beats())))}
}

func (h *heartbeatsRun) Validate(*Quest) error {
	if h.Servers < 20 || h.Hours < 2 {
		return errors.New("a heartbeats run needs at least 20 servers and 2 hours")
	}
	if h.Report != "" {
		if err := needScript(h.Report); err != nil {
			return err
		}
	}
	return needScript(h.Script)
}

type windowKey struct {
	Server string    `bson:"server"`
	From   time.Time `bson:"from"`
}

type window struct {
	ID         windowKey `bson:"_id"`
	Heartbeats int64     `bson:"heartbeats"`
	Players    *float64  `bson:"players"`
}

func serverID(i int) string { return fmt.Sprintf("s%03d", i) }

// silent says whether a server sent nothing at beat k: every tenth server is
// down for 40 minutes, each at another time.
func silent(server, k int) bool {
	if server%10 != 3 {
		return false
	}
	from := 60 + server/10*7
	return k >= from && k < from+80
}

func (h *heartbeatsRun) Play(ctx context.Context, r *Runner, _ *Quest, _ string) (map[string]float64, error) {
	client, err := r.Cluster.Client()
	if err != nil {
		return nil, err
	}
	db := client.Database("studio")
	r.printf("🧹 Dropping studio.heartbeats and studio.server_load\n")
	for _, name := range []string{"heartbeats", "server_load"} {
		if err := db.Collection(name).Drop(ctx); err != nil {
			return nil, err
		}
	}
	if ok, err := r.script(ctx, h.Script, time.Minute); err != nil {
		return nil, err
	} else if !ok {
		return map[string]float64{"completed": 0}, nil
	}
	c := db.Collection("heartbeats")
	r.printf("🎮 The servers send their heartbeats\n")
	want, n, err := h.fill(ctx, c)
	if err != nil {
		return nil, err
	}
	sli := map[string]float64{"completed": 1}
	if h.Report != "" {
		if ok, err := r.script(ctx, h.Report, time.Minute); err != nil {
			return nil, err
		} else if !ok {
			return map[string]float64{"completed": 0}, nil
		}
		cur, err := db.Collection("server_load").Find(ctx, bson.D{})
		if err != nil {
			return nil, err
		}
		var got []window
		if err := cur.All(ctx, &got); err != nil {
			r.printf("⚠️  studio.server_load has documents of another shape: %v\n", err)
			return map[string]float64{"completed": 0}, nil
		}
		wrong, sample := gradeWindows(want, got)
		sli["wrong_windows"] = float64(wrong)
		r.printf("⚖️  %d windows, %d expected, %d wrong\n", len(got), len(want), wrong)
		if sample != "" {
			r.printf("   for example: %s\n", sample)
		}
		return sli, nil
	}

	var stats struct {
		Size float64 `bson:"size"`
	}
	if err := db.RunCommand(ctx, bson.D{{Key: "collStats", Value: "heartbeats"}}).Decode(&stats); err != nil {
		return nil, err
	}
	sli["bytes_per_heartbeat"] = stats.Size / float64(n)
	found := 0
	from := lobbyEpoch.Add(time.Hour)
	read, err := r.profiled(ctx, "studio", func() error {
		cur, err := c.Find(ctx, bson.D{{Key: "server.id", Value: serverID(7)}, {Key: "at", Value: bson.D{{Key: "$gte", Value: from}, {Key: "$lt", Value: from.Add(time.Hour)}}}})
		if err != nil {
			return err
		}
		var docs []bson.Raw
		err = cur.All(ctx, &docs)
		found = len(docs)
		return err
	})
	if err != nil {
		return nil, err
	}
	if found != int(time.Hour/beat) {
		r.printf("⚠️  server %s sent %d heartbeats in that hour, and the collection returns %d\n", serverID(7), int(time.Hour/beat), found)
		sli["completed"] = 0
	}
	sli["documents_read"] = float64(read)
	days, err := expiryDays(ctx, c)
	if err != nil {
		return nil, err
	}
	sli["retention_error_days"] = math.Abs(days - retentionDays)
	r.printf("⚖️  %s heartbeats, %.1f MB · one server's hour: %d documents read · expiry: %s\n", thousands(int64(n)), stats.Size/1e6, read,
		map[bool]string{true: "never", false: fmt.Sprintf("after %.4g days", days)}[days == 0])
	return sli, nil
}

// fill writes the heartbeats, and returns the right report and how many
// heartbeats there are.
func (h *heartbeatsRun) fill(ctx context.Context, c *mongo.Collection) (map[windowKey]window, int, error) {
	rng := rand.New(rand.NewSource(h.Seed))
	regions := []string{"asia", "europe", "north-america", "south-america"}
	want := map[windowKey]window{}
	sums := map[windowKey]float64{}
	n := 0
	batch := make([]any, 0, 5000)
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		_, err := c.InsertMany(ctx, batch, options.InsertMany().SetOrdered(false))
		batch = batch[:0]
		return err
	}
	for k := range h.beats() {
		at := lobbyEpoch.Add(time.Duration(k) * beat)
		for s := range h.Servers {
			key := windowKey{serverID(s), at.Truncate(reportWindow)}
			w := want[key]
			w.ID = key
			if silent(s, k) {
				want[key] = w
				continue
			}
			players := 20 + rng.Intn(80)
			w.Heartbeats++
			want[key] = w
			sums[key] += float64(players)
			batch = append(batch, bson.D{
				{Key: "at", Value: at},
				{Key: "server", Value: bson.D{{Key: "id", Value: serverID(s)}, {Key: "region", Value: regions[s%len(regions)]}}},
				{Key: "players", Value: int32(players)}, {Key: "cpu", Value: int32(20 + rng.Intn(60))}, {Key: "tickMs", Value: int32(16 + rng.Intn(4))},
			})
			n++
			if len(batch) == cap(batch) {
				if err := flush(); err != nil {
					return nil, 0, err
				}
			}
		}
	}
	for key, w := range want {
		if w.Heartbeats > 0 {
			avg := sums[key] / float64(w.Heartbeats)
			w.Players = &avg
			want[key] = w
		}
	}
	return want, n, flush()
}

func gradeWindows(want map[windowKey]window, got []window) (wrong int, sample string) {
	seen := map[windowKey]bool{}
	for _, g := range got {
		g.ID.From = g.ID.From.UTC()
		w, ok := want[g.ID]
		switch {
		case !ok || seen[g.ID]:
			sample = fmt.Sprintf("a window that should not be there: %s from %s", g.ID.Server, g.ID.From.Format("15:04"))
		case g.Heartbeats != w.Heartbeats:
			sample = fmt.Sprintf("%s from %s has %d heartbeats, and should have %d", g.ID.Server, g.ID.From.Format("15:04"), g.Heartbeats, w.Heartbeats)
		// What a window without heartbeats says about players is not checked.
		case w.Players != nil && (g.Players == nil || math.Abs(*g.Players-*w.Players) > 0.01):
			sample = fmt.Sprintf("%s from %s has the wrong average of players", g.ID.Server, g.ID.From.Format("15:04"))
		default:
			seen[g.ID] = true
			continue
		}
		seen[g.ID] = true
		wrong++
	}
	for key := range want {
		if !seen[key] {
			wrong++
			sample = fmt.Sprintf("no window for %s from %s", key.Server, key.From.Format("15:04"))
		}
	}
	return wrong, sample
}

// expiryDays returns after how many days documents expire, 0 for never:
// from the options of a time series collection, or from a TTL index.
func expiryDays(ctx context.Context, c *mongo.Collection) (float64, error) {
	specs, err := c.Database().ListCollectionSpecifications(ctx, bson.D{{Key: "name", Value: c.Name()}})
	if err != nil || len(specs) == 0 {
		return 0, err
	}
	const day = 24 * 60 * 60
	if s, ok := specs[0].Options.Lookup("expireAfterSeconds").AsInt64OK(); ok {
		return float64(s) / day, nil
	}
	cur, err := c.Indexes().List(ctx)
	if err != nil {
		return 0, err
	}
	for cur.Next(ctx) {
		if s, ok := cur.Current.Lookup("expireAfterSeconds").AsInt64OK(); ok {
			return float64(s) / day, nil
		}
	}
	return 0, cur.Err()
}
