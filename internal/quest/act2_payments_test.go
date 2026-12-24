package quest

import "testing"

func TestGradePayments(t *testing.T) {
	c := &clients{reqs: map[string]*request{
		"stored": {Answer: "ok"}, "lost": {Answer: "ok"}, "twice": {Answer: "ok"}, "unknown": {},
	}}
	// "unknown" is stored although it was never confirmed: not a loss, and
	// not a duplicate.
	g := gradePayments(c, []string{"stored", "twice", "twice", "twice", "unknown"})
	if g.ok != 3 || len(g.lost) != 1 || g.lost[0] != "lost" || g.duplicates != 2 {
		t.Errorf("grade = %+v", g)
	}
}
