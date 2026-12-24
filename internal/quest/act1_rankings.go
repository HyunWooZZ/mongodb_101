package quest

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math/rand"
	"slices"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func init() { runKinds["rankings"] = func() RunSpec { return &rankingsRun{} } }

// rankingsRun runs the learner's script that builds studio.rankings from
// studio.matches, and runs it again after matches were added and cancelled.
// SLIs, over both runs:
//
//	wrong_rows             rows that are missing, wrong, or should be gone
//	matches_read_per_match matches read per match that counts (profiler)
type rankingsRun struct {
	Script  string `yaml:"script"`
	Matches int    `yaml:"matches"` // over all ten seasons
	Players int    `yaml:"players"`
	Seed    int64  `yaml:"seed"`
}

const rankedSeason = "s10"

func (k *rankingsRun) Files() []string { return []string{k.Script} }

func (k *rankingsRun) Facts() []string {
	return []string{fmt.Sprintf("%s matches in ten seasons", thousands(int64(k.Matches))), "your script runs twice, with new and cancelled matches in between"}
}

func (k *rankingsRun) Validate(*Quest) error {
	if k.Matches < 1000 || k.Players < 10 {
		return errors.New("a rankings run needs matches and players")
	}
	return needScript(k.Script)
}

type match struct {
	ID      int32       `bson:"_id"`
	Season  string      `bson:"season"`
	State   string      `bson:"state"` // finished or cancelled
	Results []matchLine `bson:"results"`
}

type matchLine struct {
	PlayerID string `bson:"playerId"`
	Points   int32  `bson:"points"`
}

type rankRow struct {
	PlayerID string `bson:"_id"`
	Points   int64  `bson:"points"`
	Matches  int64  `bson:"matches"`
	Rank     int64  `bson:"rank"`
}

func (k *rankingsRun) match(rng *rand.Rand, id int, season string) match {
	m := match{ID: int32(id), Season: season, State: "finished"}
	if rng.Intn(20) == 0 {
		m.State = "cancelled"
	}
	for _, p := range rng.Perm(k.Players)[:4] {
		m.Results = append(m.Results, matchLine{PlayerID: playerID(p), Points: int32(rng.Intn(100))})
	}
	return m
}

func (k *rankingsRun) Play(ctx context.Context, r *Runner, _ *Quest, _ string) (map[string]float64, error) {
	client, err := r.Cluster.Client()
	if err != nil {
		return nil, err
	}
	db := client.Database("studio")
	coll := db.Collection("matches")
	r.printf("🧹 Filling studio.matches (index on season), and emptying studio.rankings\n")
	for _, name := range []string{"matches", "rankings"} {
		if err := db.Collection(name).Drop(ctx); err != nil {
			return nil, err
		}
	}
	rng := rand.New(rand.NewSource(k.Seed))
	all := make([]match, k.Matches)
	for i := range all {
		all[i] = k.match(rng, i, fmt.Sprintf("s%d", 1+rng.Intn(10)))
	}
	// One player whose only match of the season is cancelled later.
	loner := len(all)
	all = append(all, match{ID: int32(loner), Season: rankedSeason, State: "finished", Results: []matchLine{{PlayerID: "p-once", Points: 50}}})
	for part := range slices.Chunk(all, 5000) {
		if _, err := coll.InsertMany(ctx, part, options.InsertMany().SetOrdered(false)); err != nil {
			return nil, err
		}
	}
	if _, err := coll.Indexes().CreateOne(ctx, mongo.IndexModel{Keys: bson.D{{Key: "season", Value: 1}}}); err != nil {
		return nil, err
	}

	sli := map[string]float64{"completed": 1, "wrong_rows": 0, "matches_read_per_match": 0}
	for round := range 2 {
		if round == 1 {
			fresh := make([]match, k.Matches/100)
			for i := range fresh {
				fresh[i] = k.match(rng, len(all)+i, rankedSeason)
			}
			if _, err := coll.InsertMany(ctx, fresh); err != nil {
				return nil, err
			}
			all = append(all, fresh...)
			cancelled := []int32{int32(loner)}
			for i := range all {
				if all[i].Season == rankedSeason && i%50 == 0 {
					cancelled = append(cancelled, all[i].ID)
				}
			}
			for _, id := range cancelled {
				all[id].State = "cancelled"
			}
			if _, err := coll.UpdateMany(ctx, bson.D{{Key: "_id", Value: bson.D{{Key: "$in", Value: cancelled}}}}, bson.D{{Key: "$set", Value: bson.D{{Key: "state", Value: "cancelled"}}}}); err != nil {
				return nil, err
			}
			r.printf("📨 %d matches arrived, %d were cancelled\n", len(fresh), len(cancelled))
		}
		var ok bool
		read, err := r.profiled(ctx, "studio.matches", func() (err error) {
			ok, err = r.script(ctx, k.Script, time.Minute)
			return err
		})
		if err != nil {
			return nil, err
		}
		if !ok {
			return map[string]float64{"completed": 0}, nil
		}
		want, counted := rank(all, rankedSeason)
		cur, err := db.Collection("rankings").Find(ctx, bson.D{})
		if err != nil {
			return nil, err
		}
		var rows []rankRow
		if err := cur.All(ctx, &rows); err != nil {
			r.printf("⚠️  studio.rankings has rows of another shape: %v\n", err)
			return map[string]float64{"completed": 0}, nil
		}
		wrong, sample := gradeRankings(want, rows)
		r.printf("⚖️  Run %d: %d rows, %d wrong · read %s matches, %s count\n", round+1, len(rows), wrong, thousands(read), thousands(int64(counted)))
		if sample != "" {
			r.printf("   for example: %s\n", sample)
		}
		sli["wrong_rows"] += float64(wrong)
		sli["matches_read_per_match"] = max(sli["matches_read_per_match"], float64(read)/float64(counted))
	}
	return sli, nil
}

// rank is the right ranking of a season, and how many matches it counts.
// Players with equal points share a rank, and the next rank is left out.
func rank(all []match, season string) (map[string]rankRow, int) {
	rows := map[string]rankRow{}
	counted := 0
	for _, m := range all {
		if m.Season != season || m.State != "finished" {
			continue
		}
		counted++
		for _, l := range m.Results {
			row := rows[l.PlayerID]
			rows[l.PlayerID] = rankRow{PlayerID: l.PlayerID, Points: row.Points + int64(l.Points), Matches: row.Matches + 1}
		}
	}
	order := make([]rankRow, 0, len(rows))
	for _, row := range rows {
		order = append(order, row)
	}
	slices.SortFunc(order, func(a, b rankRow) int { return cmp.Compare(b.Points, a.Points) })
	for i := range order {
		order[i].Rank = int64(i + 1)
		if i > 0 && order[i].Points == order[i-1].Points {
			order[i].Rank = order[i-1].Rank
		}
		rows[order[i].PlayerID] = order[i]
	}
	return rows, counted
}

func gradeRankings(want map[string]rankRow, got []rankRow) (wrong int, sample string) {
	right := 0
	for _, row := range got {
		w, ok := want[row.PlayerID]
		switch {
		case ok && w == row:
			right++
			continue
		case ok:
			sample = fmt.Sprintf("%+v, want %+v", row, w)
		default:
			sample = fmt.Sprintf("%+v, who has no match that counts", row)
		}
		wrong++
	}
	for id, w := range want {
		if !slices.ContainsFunc(got, func(row rankRow) bool { return row.PlayerID == id }) {
			wrong++
			sample = fmt.Sprintf("no row for %+v", w)
		}
	}
	return wrong, sample
}
