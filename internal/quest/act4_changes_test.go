package quest

import "testing"

func TestGradeSpending(t *testing.T) {
	row := func(id string, n, spent int64) spending { return spending{Player: id, Purchases: n, Spent: spent} }
	want := map[string]spending{"a": row("a", 3, 30), "b": row("b", 2, 20), "c": row("c", 1, 10), "d": row("d", 1, 5)}
	got := map[string]spending{"a": row("a", 3, 30), "b": row("b", 4, 40), "c": row("c", 0, 0)}
	sli, sample := gradeSpending(want, got)
	if sli["missed_changes"] != 2 || sli["repeated_changes"] != 2 || sli["wrong_amounts"] != 3 || sample == "" {
		t.Errorf("sli = %v, sample %q", sli, sample)
	}
	if sli, _ := gradeSpending(want, want); sli["missed_changes"]+sli["repeated_changes"]+sli["wrong_amounts"] != 0 {
		t.Errorf("equal tables: %v", sli)
	}
}
