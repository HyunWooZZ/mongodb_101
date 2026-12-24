package quest

import (
	"encoding/json"
	"io"
	"testing"
	"time"
)

func TestTillAsksAgainAndGrades(t *testing.T) {
	now := time.Now()
	till := &till{log: json.NewEncoder(io.Discard), state: map[string]*asked{
		"stored": {}, "lost": {}, "twice": {}, "error": {}, "unheard": {unheard: true},
	}}
	if lines, open := till.due(now, time.Second); len(lines) != 5 || open != 5 {
		t.Fatalf("first round: %d lines, %d open", len(lines), open)
	}
	for _, id := range []string{"stored", "lost", "twice", "unheard"} {
		till.answered(answer{ID: id, Status: "ok", At: now})
	}
	till.answered(answer{ID: "error", Status: "error", At: now})
	till.answered(answer{ID: "not ours", Status: "ok", At: now})

	// The failed one and the one whose ok was not heard are asked again.
	if lines, open := till.due(now.Add(500*time.Millisecond), time.Second); len(lines) != 2 || open != 2 {
		t.Fatalf("second round: %d lines, %d open", len(lines), open)
	}
	till.answered(answer{ID: "unheard", Status: "ok", At: now})
	if _, open := till.due(now, time.Second); open != 1 {
		t.Errorf("open = %d, want only the failed one", open)
	}

	// "error" is stored although its answer was an error: not a loss, and
	// not a duplicate.
	g := till.grade([]string{"stored", "twice", "twice", "twice", "unheard", "error"})
	if g.ok != 4 || len(g.lost) != 1 || g.lost[0] != "lost" || g.duplicates != 2 {
		t.Errorf("grade = %+v", g)
	}
}
