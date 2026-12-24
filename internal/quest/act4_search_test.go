package quest

import (
	"math/rand"
	"slices"
	"strings"
	"testing"
)

func TestSearchTruth(t *testing.T) {
	all := []searcher{
		{ID: "me", Region: "asia", Style: []float64{1, 0}},
		{ID: "near", Region: "asia", Style: []float64{0.9, 0.1}},
		{ID: "far", Region: "asia", Style: []float64{0, 1}},
		{ID: "abroad", Region: "europe", Style: []float64{1, 0}},
	}
	if got := mates(all, all[0]); !slices.Equal(got, []string{"near", "far"}) {
		t.Errorf("mates = %v", got)
	}
	if got := recall([][]string{{"a"}, {"b", "c"}}, [][]string{{"x", "a"}, {"c"}}); got != 2.0/3 {
		t.Errorf("recall = %v", got)
	}
	rng := rand.New(rand.NewSource(1))
	for range 100 {
		typed := misspell(rng, "Kadramir")
		if typed == "kadramir" || typed[0] != 'k' || len(typed) != 8 || strings.ToLower(typed) != typed {
			t.Fatalf("misspelled as %q", typed)
		}
	}
	people := (&searchRun{Players: 3000}).people(rng)
	names := map[string]bool{}
	for _, p := range people {
		names[p.Name] = true
	}
	if len(people) != 3000 || len(names) != 3000 {
		t.Errorf("%d people with %d names", len(people), len(names))
	}
}
