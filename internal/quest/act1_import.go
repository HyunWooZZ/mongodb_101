package quest

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"strconv"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func init() { runKinds["import"] = func() RunSpec { return &importRun{} } }

// importRun runs the learner's import twice: once on the export of the old
// system, and again after more lines have arrived. SLIs:
//
//	missing_players  players in the export, but not in studio.players
//	wrong_types      players with a field of the wrong BSON type
//	stale_players    players whose values are not those of their last line
//	unknown_players  documents that belong to no player in the export
type importRun struct {
	Script  string `yaml:"script"`
	Players int    `yaml:"players"`
	Seed    int64  `yaml:"seed"`
}

func (m *importRun) Files() []string { return []string{m.Script} }

func (m *importRun) Facts() []string {
	return []string{thousands(int64(m.Players)) + " players, some of them exported more than once", "your script runs twice, with new lines in between"}
}

func (m *importRun) Validate(*Quest) error {
	if m.Players < 100 {
		return errors.New("an import run needs at least 100 players")
	}
	return needScript(m.Script)
}

// player is the truth about one player: the last line of the export.
type player struct {
	name    string
	joined  time.Time
	gold    int64
	premium bool
}

// export writes lines for the old system's players to c, and remembers the
// last one for each.
type export struct {
	c     *mongo.Collection
	rng   *rand.Rand
	line  int32
	truth map[string]player
	batch []any
}

func (e *export) add(id string) {
	p, known := e.truth[id]
	if !known {
		p = player{
			name:    fmt.Sprintf("%s%d", []string{"Fox", "Owl", "Lynx", "Orca", "Wren"}[e.rng.Intn(5)], e.rng.Intn(10000)),
			joined:  lobbyEpoch.Add(-time.Duration(e.rng.Int63n(int64(1000 * 24 * time.Hour)))).Truncate(time.Second),
			premium: e.rng.Intn(5) == 0,
		}
	}
	// A repeated line always differs, so that an older one is noticed. Some
	// amounts do not fit into 32 bits.
	p.gold += 1 + e.rng.Int63n(50_000)
	if e.rng.Intn(50) == 0 {
		p.gold += 5_000_000_000
	}
	e.truth[id] = p
	e.line++
	premium := "no"
	if p.premium {
		premium = "yes"
	}
	e.batch = append(e.batch, bson.D{
		{Key: "_id", Value: e.line},
		{Key: "playerId", Value: id},
		{Key: "name", Value: p.name},
		{Key: "joined", Value: p.joined.Format(time.RFC3339)},
		{Key: "gold", Value: strconv.FormatInt(p.gold, 10)},
		{Key: "premium", Value: premium},
	})
}

func (e *export) flush(ctx context.Context) error {
	_, err := e.c.InsertMany(ctx, e.batch)
	e.batch = nil
	return err
}

func (m *importRun) Play(ctx context.Context, r *Runner, _ *Quest, _ string) (map[string]float64, error) {
	client, err := r.Cluster.Client()
	if err != nil {
		return nil, err
	}
	db := client.Database("studio")
	players := db.Collection("players")
	e := &export{c: db.Collection("signup_log"), rng: rand.New(rand.NewSource(m.Seed)), truth: map[string]player{}}
	r.printf("🧹 Writing the export to studio.signup_log, and emptying studio.players\n")
	for _, c := range []*mongo.Collection{players, e.c} {
		if err := c.Drop(ctx); err != nil {
			return nil, err
		}
	}
	for i := range m.Players {
		e.add(playerID(i))
		if i%50 == 49 { // an older player once more
			e.add(playerID(e.rng.Intn(i)))
		}
	}
	if err := e.flush(ctx); err != nil {
		return nil, err
	}
	for round := range 2 {
		if round == 1 {
			for i := range m.Players / 20 {
				e.add(playerID(m.Players + i))
				e.add(playerID(e.rng.Intn(m.Players)))
			}
			if err := e.flush(ctx); err != nil {
				return nil, err
			}
			r.printf("📨 %d more lines arrived\n", m.Players/10)
		}
		if ok, err := r.script(ctx, m.Script, time.Minute); err != nil {
			return nil, err
		} else if !ok {
			return map[string]float64{"completed": 0}, nil
		}
	}

	r.printf("⚖️  Grading: comparing studio.players with the last line of every player\n")
	cur, err := players.Find(ctx, bson.D{}, options.Find().SetBatchSize(5000))
	if err != nil {
		return nil, err
	}
	var docs []bson.Raw
	if err := cur.All(ctx, &docs); err != nil {
		return nil, err
	}
	sli, sample := gradeImport(e.truth, docs)
	if sample != nil {
		r.printf("\n   for example: %s\n", sample)
	}
	return sli, nil
}

// gradeImport checks the documents and returns one that is wrong, if any.
func gradeImport(truth map[string]player, docs []bson.Raw) (map[string]float64, bson.Raw) {
	var types, stale, unknown int
	var sample bson.Raw
	found := map[string]bool{}
	for _, d := range docs {
		id, _ := d.Lookup("_id").StringValueOK()
		want, ok := truth[id]
		if !ok {
			unknown++
			sample = d
			continue
		}
		found[id] = true
		name, okName := d.Lookup("name").StringValueOK()
		joined, okJoined := d.Lookup("joinedAt").DateTimeOK()
		premium, okPremium := d.Lookup("premium").BooleanOK()
		// A double cannot hold every large amount exactly.
		gold, okGold := d.Lookup("gold").Int64OK()
		if g, ok := d.Lookup("gold").Int32OK(); ok {
			gold, okGold = int64(g), true
		}
		switch {
		case !okName || !okJoined || !okPremium || !okGold:
			types++
			sample = d
		case name != want.name || joined != want.joined.UnixMilli() || premium != want.premium || gold != want.gold:
			stale++
			sample = d
		}
	}
	return map[string]float64{
		"completed":       1,
		"missing_players": float64(len(truth) - len(found)),
		"wrong_types":     float64(types),
		"stale_players":   float64(stale),
		"unknown_players": float64(unknown),
	}, sample
}
