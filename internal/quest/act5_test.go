package quest

import (
	"slices"
	"testing"
)

func TestGradeRestore(t *testing.T) {
	want := map[string]int64{"a": 100, "b": 200, "c": 300}
	gold := map[string]int64{"p": 10, "q": 20}
	if sli, sample := gradeRestore(want, want, gold, gold); sli["lost_purchases"]+sli["wrong_purchases"]+sli["damaged_players"] != 0 || sample != "" {
		t.Errorf("a perfect restore: %v %q", sli, sample)
	}
	// a is missing, b was set to 0, refunded is back, and q was reset.
	sli, _ := gradeRestore(want, map[string]int64{"b": 0, "c": 300, "refunded": 5}, gold, map[string]int64{"p": 10, "q": 0})
	if sli["lost_purchases"] != 1 || sli["wrong_purchases"] != 2 || sli["damaged_players"] != 1 {
		t.Errorf("a bad restore: %v", sli)
	}
}

func TestAttemptsCoverBothSides(t *testing.T) {
	for _, team := range teams() {
		for _, allowed := range []bool{true, false} {
			if !slices.ContainsFunc(attempts, func(a attempt) bool { return a.team == team && a.allowed == allowed }) {
				t.Errorf("%s has no attempt with allowed=%v", team, allowed)
			}
		}
	}
}
