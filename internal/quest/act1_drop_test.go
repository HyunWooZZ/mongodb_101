package quest

import (
	"maps"
	"testing"
)

func TestGradeDrop(t *testing.T) {
	c := &clients{reqs: map[string]*request{
		"a": {Answer: "ok"}, "b": {Answer: "ok"}, "c": {Answer: "refused"}, "d": {Answer: "refused"}, "e": {},
	}}
	for _, tc := range []struct {
		name   string
		stock  int
		buyers []string
		want   [4]float64 // oversold, double served, broken promises, unsold
	}{
		{"right", 2, []string{"b", "a"}, [4]float64{0, 0, 0, 0}},
		{"a lost update", 2, []string{"a"}, [4]float64{0, 0, 1, 1}},
		{"served twice", 2, []string{"a", "b", "a"}, [4]float64{1, 1, 0, 0}},
		{"refused, but has one", 3, []string{"a", "b", "c"}, [4]float64{0, 0, 1, 0}},
		{"an unknown answer is no broken promise", 3, []string{"a", "b", "e"}, [4]float64{0, 0, 0, 0}},
	} {
		got := gradeDrop(c, tc.stock, tc.buyers)
		want := map[string]float64{"oversold_items": tc.want[0], "double_served_players": tc.want[1], "broken_promises": tc.want[2], "unsold_items": tc.want[3]}
		if !maps.Equal(got, want) {
			t.Errorf("%s: got %v, want %v", tc.name, got, want)
		}
	}
}
