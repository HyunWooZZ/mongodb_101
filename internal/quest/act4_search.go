package quest

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func init() { runKinds["search"] = func() RunSpec { return &searchRun{} } }

// searchRun grades L13. The learner's first script creates indexes on
// studio.players, the second one defines two functions that return
// pipelines. quest calls them, and compares what they find with the exact
// answers. SLIs:
//
//	name_recall         share of misspelled names whose player is among the
//	                    first five results
//	match_recall        share of the ten most similar players of the region
//	                    that are found
//	documents_per_search  documents read for one search (profiler)
type searchRun struct {
	Indexes  string `yaml:"indexes"`
	Queries  string `yaml:"queries"`
	Players  int    `yaml:"players"`
	Searches int    `yaml:"searches"` // of each kind
	Seed     int64  `yaml:"seed"`
}

const (
	styleSize   = 16
	nameResults = 5
	mateResults = 10
)

func (s *searchRun) Files() []string { return []string{s.Indexes, s.Queries} }

func (s *searchRun) Facts() []string {
	return []string{thousands(int64(s.Players)) + " players", fmt.Sprintf("%d misspelled names, and %d players who look for team mates", s.Searches, s.Searches)}
}

func (s *searchRun) Validate(*Quest) error {
	if s.Players < 1000 || s.Searches <= 0 {
		return errors.New("a search run needs players and searches")
	}
	if err := needScript(s.Indexes); err != nil {
		return err
	}
	return needScript(s.Queries)
}

// searchLab is the address of scripts/search.sh.
type searchLab struct {
	c    *Cluster
	port int
}

func (l searchLab) URI() string {
	return fmt.Sprintf("mongodb://quest:quest@localhost:%d/?authSource=admin&directConnection=true", l.port)
}

func (l searchLab) command(ctx context.Context, script string) *exec.Cmd {
	if l.c.Dev != "" {
		return exec.CommandContext(ctx, "docker", "exec", "-i", strings.Replace(l.c.Dev, "dev", "search", 1), "bash", "-c", script)
	}
	return exec.CommandContext(ctx, "kubectl", "-n", "mongo", "exec", "-i", "deploy/search", "-c", "mongod", "--", "bash", "-c", script)
}

type searcher struct {
	ID     string    `bson:"_id" json:"_id"`
	Name   string    `bson:"name" json:"name"`
	Region string    `bson:"region" json:"region"`
	Style  []float64 `bson:"style" json:"style"`
}

// people makes players with pronounceable names, all different, and a play
// style near one of a few typical ones.
func (s *searchRun) people(rng *rand.Rand) []searcher {
	first := []string{"Ka", "Ve", "Lo", "Mi", "Sha", "Dro", "Bel", "Tri", "Zu", "Fen", "Gar", "Nyx", "Or", "Pel", "Qui", "Ras"}
	middle := []string{"dra", "li", "mo", "ne", "ro", "su", "ti", "va", "xe", "zo", "bu", "gha", "ki", "pha"}
	last := []string{"dor", "gan", "lix", "mir", "nox", "ria", "sten", "thas", "vok", "wyn", "zar", "bel", "rok", "lune"}
	regions := []string{"asia", "europe", "north-america", "south-america"}
	centers := make([][]float64, 25)
	for i := range centers {
		centers[i] = make([]float64, styleSize)
		for d := range centers[i] {
			centers[i][d] = rng.NormFloat64()
		}
	}
	used := map[string]bool{}
	out := make([]searcher, 0, s.Players)
	for len(out) < s.Players {
		name := first[rng.Intn(len(first))] + middle[rng.Intn(len(middle))] + middle[rng.Intn(len(middle))] + last[rng.Intn(len(last))]
		if used[name] {
			continue
		}
		used[name] = true
		style := make([]float64, styleSize)
		center := centers[rng.Intn(len(centers))]
		for d := range style {
			style[d] = math.Round((center[d]+0.7*rng.NormFloat64())*1000) / 1000
		}
		out = append(out, searcher{ID: playerID(len(out)), Name: name, Region: regions[rng.Intn(len(regions))], Style: style})
	}
	return out
}

// misspell swaps two neighbouring letters behind the first one, as fast
// typing does, and forgets the capital letter.
func misspell(rng *rand.Rand, name string) string {
	b := []byte(strings.ToLower(name))
	for {
		i := 1 + rng.Intn(len(b)-2)
		if b[i] != b[i+1] {
			b[i], b[i+1] = b[i+1], b[i]
			return string(b)
		}
	}
}

func cosine(a, b []float64) float64 {
	var dot, na, nb float64
	for i := range a {
		dot, na, nb = dot+a[i]*b[i], na+a[i]*a[i], nb+b[i]*b[i]
	}
	return dot / math.Sqrt(na*nb)
}

// mates are the most similar other players in p's region, best first.
func mates(all []searcher, p searcher) []string {
	type scored struct {
		id string
		s  float64
	}
	var in []scored
	for _, o := range all {
		if o.Region == p.Region && o.ID != p.ID {
			in = append(in, scored{o.ID, cosine(o.Style, p.Style)})
		}
	}
	slices.SortFunc(in, func(a, b scored) int { return cmp.Compare(b.s, a.s) })
	var ids []string
	for _, x := range in[:min(mateResults, len(in))] {
		ids = append(ids, x.id)
	}
	return ids
}

type searchCases struct {
	Names []string   `json:"names"`
	Mates []searcher `json:"mates"`
}

// harness calls the learner's functions and prints one line of JSON per
// search. It is appended to the queries script.
const harness = `
;(() => {
  const cases = %s;
  const ids = (pipeline, most) => db.players.aggregate(pipeline).toArray().slice(0, most).map((d) => d._id);
  for (const name of cases.names) print("@found " + JSON.stringify(ids(findByName(name), %d)));
  for (const player of cases.mates) print("@found " + JSON.stringify(ids(findTeamMates(player), %d)));
})();
`

func (s *searchRun) Play(ctx context.Context, r *Runner, _ *Quest, _ string) (map[string]float64, error) {
	lab := searchLab{r.Cluster, r.Cluster.Port + 2000}
	client, err := mongo.Connect(options.Client().ApplyURI(lab.URI()).SetAppName("quest"))
	if err != nil {
		return nil, err
	}
	defer func() { _ = client.Disconnect(context.WithoutCancel(ctx)) }()
	db := client.Database("studio")
	players := db.Collection("players")
	r.printf("🧹 Filling studio.players of the search database with %s players\n", thousands(int64(s.Players)))
	if err := players.Drop(ctx); err != nil {
		return nil, err
	}
	rng := rand.New(rand.NewSource(s.Seed))
	all := s.people(rng)
	docs := make([]any, len(all))
	for i := range all {
		docs[i] = all[i]
	}
	if _, err := players.InsertMany(ctx, docs, options.InsertMany().SetOrdered(false)); err != nil {
		return nil, err
	}
	if ok, err := r.scriptAt(ctx, s.Indexes, 2*time.Minute, lab.URI(), lab.command); err != nil {
		return nil, err
	} else if !ok {
		return map[string]float64{"completed": 0}, nil
	}
	if ok, err := r.waitSearchable(ctx, players); err != nil || !ok {
		return map[string]float64{"completed": 0}, err
	}

	var cases searchCases
	var wanted [][]string
	for range s.Searches {
		p := all[rng.Intn(len(all))]
		cases.Names = append(cases.Names, misspell(rng, p.Name))
		wanted = append(wanted, []string{p.ID})
	}
	for range s.Searches {
		p := all[rng.Intn(len(all))]
		cases.Mates = append(cases.Mates, p)
		wanted = append(wanted, mates(all, p))
	}
	b, err := json.Marshal(cases)
	if err != nil {
		return nil, err
	}
	source, err := os.ReadFile(filepath.Join(r.Root, s.Queries))
	if err != nil {
		return nil, err
	}
	source = append(source, fmt.Sprintf(harness, b, nameResults, mateResults)...)
	r.printf("🎮 %d searches with the pipelines of %s\n", len(wanted), s.Queries)
	var out bytes.Buffer
	ok := false
	read, err := profiledOn(ctx, db, bson.D{{Key: "ns", Value: "studio.players"}}, func() (err error) {
		ok, err = r.mongosh(ctx, source, &out, 2*time.Minute, lab.URI(), lab.command)
		return err
	})
	if err != nil {
		return nil, err
	}
	var found [][]string
	for line := range strings.Lines(out.String()) {
		if rest, isFound := strings.CutPrefix(line, "@found "); isFound {
			var ids []string
			if err := json.Unmarshal([]byte(rest), &ids); err != nil {
				r.printf("⚠️  A search returned documents whose _id is not a player's: %.100s\n", rest)
				ok = false
				break
			}
			found = append(found, ids)
		} else {
			r.printf("   %s", line)
		}
	}
	if !ok || len(found) != len(wanted) {
		return map[string]float64{"completed": 0}, nil
	}
	sli := map[string]float64{"completed": 1,
		"name_recall":          recall(wanted[:s.Searches], found[:s.Searches]),
		"match_recall":         recall(wanted[s.Searches:], found[s.Searches:]),
		"documents_per_search": float64(read) / float64(len(wanted)),
	}
	for i := range s.Searches {
		if !slices.Contains(found[i], wanted[i][0]) {
			r.printf("⚖️  For example: nobody finds %s when typing %q\n", wanted[i][0], cases.Names[i])
			break
		}
	}
	return sli, nil
}

// waitSearchable waits until every search index has caught up with the
// collection. Without any search index there is nothing to wait for.
func (r *Runner) waitSearchable(ctx context.Context, c *mongo.Collection) (bool, error) {
	r.printf("⏳ Waiting until the search indexes are built\n")
	deadline := time.Now().Add(2 * time.Minute)
	for {
		cur, err := c.SearchIndexes().List(ctx, nil)
		if err != nil {
			return false, err
		}
		var indexes []struct {
			Name      string `bson:"name"`
			Status    string `bson:"status"`
			Queryable bool   `bson:"queryable"`
		}
		if err := cur.All(ctx, &indexes); err != nil {
			return false, err
		}
		waiting := ""
		for _, i := range indexes {
			if i.Status == "FAILED" {
				r.printf("⚠️  The search index %q cannot be built. Look at db.players.getSearchIndexes().\n", i.Name)
				return false, nil
			}
			if !i.Queryable {
				waiting = i.Name + " is " + i.Status
			}
		}
		if waiting == "" {
			return true, nil
		}
		if time.Now().After(deadline) {
			return false, fmt.Errorf("the search indexes are not ready after 2 minutes: %s", waiting)
		}
		time.Sleep(500 * time.Millisecond)
	}
}

// recall is the share of the wanted IDs that were found, over all searches.
func recall(wanted, found [][]string) float64 {
	hits, all := 0, 0
	for i := range wanted {
		all += len(wanted[i])
		for _, id := range wanted[i] {
			if slices.Contains(found[i], id) {
				hits++
			}
		}
	}
	return float64(hits) / float64(max(1, all))
}
