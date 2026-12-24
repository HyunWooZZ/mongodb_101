package quest

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func init() { runKinds["queries"] = func() RunSpec { return &queriesRun{} } }

// queriesRun grades the indexes that the learner's script creates on
// studio.rooms. It asks the server how it runs each query of the workload
// (explain), so the numbers do not depend on how busy the machine is. SLIs:
//
//	entries_per_result  the worst query's index entries or documents read,
//	                    whichever is more, per document returned
//	in_memory_sorts     queries that sort what they found
//	collection_scans    queries that use no index
//	secondary_indexes   indexes besides _id
//
// Documents read alone would not do: an index with the range before the sort
// holds the sort field too, so the server sorts index entries in memory and
// then fetches just as few documents as with the right index.
type queriesRun struct {
	Script string `yaml:"script"`
	// Queries is a file with the workload, which the learner reads too.
	Queries string `yaml:"queries"`
	Rooms   int    `yaml:"rooms"`
	Seed    int64  `yaml:"seed"`
}

type lobbyQuery struct {
	Name   string `bson:"name"`
	Filter bson.D `bson:"filter"`
	Sort   bson.D `bson:"sort"`
	Limit  int64  `bson:"limit"`
}

func (s *queriesRun) Files() []string { return []string{s.Script} }

func (s *queriesRun) Facts() []string {
	return []string{thousands(int64(s.Rooms)) + " rooms", "queries in " + s.Queries}
}

func (s *queriesRun) Validate(*Quest) error {
	if s.Rooms <= 0 || s.Queries == "" {
		return errors.New("a queries run needs rooms and queries")
	}
	return needScript(s.Script)
}

func loadQueries(path string) ([]lobbyQuery, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var f struct {
		Queries []lobbyQuery `bson:"queries"`
	}
	if err := bson.UnmarshalExtJSON(b, false, &f); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if len(f.Queries) == 0 {
		return nil, fmt.Errorf("%s: no queries", path)
	}
	return f.Queries, nil
}

func (s *queriesRun) Play(ctx context.Context, r *Runner, _ *Quest, _ string) (map[string]float64, error) {
	queries, err := loadQueries(filepath.Join(r.Root, s.Queries))
	if err != nil {
		return nil, err
	}
	client, err := r.Cluster.Client()
	if err != nil {
		return nil, err
	}
	rooms := client.Database("studio").Collection("rooms")
	r.printf("🧹 Filling studio.rooms with %s rooms, without indexes\n", thousands(int64(s.Rooms)))
	if err := s.seed(ctx, rooms); err != nil {
		return nil, err
	}
	ok, err := r.script(ctx, s.Script, 2*time.Minute)
	if err != nil {
		return nil, err
	}
	if !ok {
		return map[string]float64{"completed": 0}, nil
	}

	r.printf("⚖️  Grading: asking the server how it runs each query\n\n")
	sli := map[string]float64{"completed": 1, "in_memory_sorts": 0, "collection_scans": 0, "entries_per_result": 0}
	tw := tabwriter.NewWriter(r.Out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "   query\treturned\tindex entries\tdocuments\tindex\t")
	for _, q := range queries {
		p, err := explain(ctx, rooms, q)
		if err != nil {
			return nil, err
		}
		note := ""
		if p.sorts {
			sli["in_memory_sorts"]++
			note = "sorts in memory"
		}
		if p.scan {
			sli["collection_scans"]++
			note = strings.TrimPrefix(note+", reads everything", ", ")
		}
		sli["entries_per_result"] = max(sli["entries_per_result"], float64(max(p.keys, p.docs))/float64(max(1, p.returned)))
		fmt.Fprintf(tw, "   %s\t%d\t%d\t%d\t%s\t%s\n", q.Name, p.returned, p.keys, p.docs, p.index, note)
	}
	tw.Flush()
	specs, err := rooms.Indexes().ListSpecifications(ctx)
	if err != nil {
		return nil, err
	}
	sli["secondary_indexes"] = float64(len(specs) - 1)
	return sli, nil
}

// plan is what matters of an explain.
type plan struct {
	returned, keys, docs int64
	index                string
	sorts, scan          bool
}

func explain(ctx context.Context, c *mongo.Collection, q lobbyQuery) (plan, error) {
	find := bson.D{{Key: "find", Value: c.Name()}, {Key: "filter", Value: q.Filter}}
	if len(q.Sort) > 0 {
		find = append(find, bson.E{Key: "sort", Value: q.Sort})
	}
	if q.Limit > 0 {
		find = append(find, bson.E{Key: "limit", Value: q.Limit})
	}
	var out struct {
		Planner struct {
			Winning bson.Raw `bson:"winningPlan"`
		} `bson:"queryPlanner"`
		Stats struct {
			Returned int64 `bson:"nReturned"`
			Keys     int64 `bson:"totalKeysExamined"`
			Docs     int64 `bson:"totalDocsExamined"`
		} `bson:"executionStats"`
	}
	err := c.Database().RunCommand(ctx, bson.D{{Key: "explain", Value: find}, {Key: "verbosity", Value: "executionStats"}}).Decode(&out)
	p := plan{returned: out.Stats.Returned, keys: out.Stats.Keys, docs: out.Stats.Docs, index: "none"}
	p.walk(out.Planner.Winning)
	return p, err
}

// walk collects the stages of a winning plan, wherever they are nested: the
// two query engines and index unions arrange them differently.
func (p *plan) walk(doc bson.Raw) {
	elems, err := doc.Elements()
	if err != nil {
		return
	}
	for _, e := range elems {
		v := e.Value()
		if s, ok := v.StringValueOK(); ok {
			switch {
			case e.Key() == "stage" && s == "SORT":
				p.sorts = true
			case e.Key() == "stage" && s == "COLLSCAN":
				p.scan = true
			case e.Key() == "indexName":
				p.index = s
			}
		}
		if d, ok := v.DocumentOK(); ok {
			p.walk(d)
		}
		if a, ok := v.ArrayOK(); ok {
			p.walk(bson.Raw(a))
		}
	}
}

// lobbyEpoch is when the lobby's data starts. It is fixed, so that the dates
// in the queries mean the same on every day.
var lobbyEpoch = time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)

// seed fills c with rooms from the last 30 days: 20% open, 20% playing, and
// the rest closed.
func (s *queriesRun) seed(ctx context.Context, c *mongo.Collection) error {
	if err := c.Drop(ctx); err != nil {
		return err
	}
	rng := rand.New(rand.NewSource(s.Seed))
	regions := []string{"asia", "europe", "north-america", "south-america"}
	modes := []string{"battle", "race", "co-op"}
	batch := make([]any, 0, 5000)
	for i := range s.Rooms {
		created := lobbyEpoch.Add(time.Duration(rng.Int63n(int64(30 * 24 * time.Hour)))).Truncate(time.Millisecond)
		room := bson.D{
			{Key: "_id", Value: int32(i)},
			{Key: "region", Value: regions[rng.Intn(len(regions))]},
			{Key: "mode", Value: modes[rng.Intn(len(modes))]},
			{Key: "hostId", Value: playerID(rng.Intn(s.Rooms / 5))},
			{Key: "rating", Value: int32(rng.Intn(3000))},
			{Key: "createdAt", Value: created},
		}
		switch n := rng.Intn(10); {
		case n < 2:
			room = append(room, bson.E{Key: "state", Value: "open"})
		case n < 4:
			room = append(room, bson.E{Key: "state", Value: "playing"})
		default:
			room = append(room, bson.E{Key: "state", Value: "closed"},
				bson.E{Key: "closedAt", Value: created.Add(time.Duration(5+rng.Intn(55)) * time.Minute)})
		}
		batch = append(batch, room)
		if len(batch) == cap(batch) || i == s.Rooms-1 {
			if _, err := c.InsertMany(ctx, batch, options.InsertMany().SetOrdered(false)); err != nil {
				return err
			}
			batch = batch[:0]
		}
	}
	return nil
}
