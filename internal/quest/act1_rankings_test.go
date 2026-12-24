package quest

import "testing"

func TestRankAndGrade(t *testing.T) {
	line := func(id string, points int32) matchLine { return matchLine{PlayerID: id, Points: points} }
	want, counted := rank([]match{
		{Season: "s10", State: "finished", Results: []matchLine{line("a", 10), line("b", 30), line("c", 20)}},
		{Season: "s10", State: "finished", Results: []matchLine{line("a", 20), line("d", 5)}},
		{Season: "s10", State: "cancelled", Results: []matchLine{line("d", 99)}},
		{Season: "s9", State: "finished", Results: []matchLine{line("e", 99)}},
	}, "s10")
	if counted != 2 || len(want) != 4 {
		t.Fatalf("counted %d matches, %d rows", counted, len(want))
	}
	for id, r := range map[string]rankRow{"a": {"a", 30, 2, 1}, "b": {"b", 30, 1, 1}, "c": {"c", 20, 1, 3}, "d": {"d", 5, 1, 4}} {
		if want[id] != r {
			t.Errorf("%s: got %+v, want %+v", id, want[id], r)
		}
	}
	if wrong, sample := gradeRankings(want, []rankRow{{"a", 30, 2, 1}, {"b", 30, 1, 1}, {"c", 20, 1, 3}, {"d", 5, 1, 4}}); wrong != 0 {
		t.Errorf("the right rows: %d wrong, %s", wrong, sample)
	}
	// c is counted twice, d is missing, and e should be gone.
	if wrong, _ := gradeRankings(want, []rankRow{{"a", 30, 2, 1}, {"b", 30, 1, 1}, {"c", 40, 2, 1}, {"e", 99, 1, 1}}); wrong != 3 {
		t.Errorf("wrong = %d, want 3", wrong)
	}
}
