package quest

import (
	"testing"
	"time"
)

func TestClientsAskAgain(t *testing.T) {
	c, err := newClients(t.TempDir(), 100, time.Second, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer c.file.Close()
	for _, id := range []string{"fine", "failed", "unheard", "silent"} {
		if err := c.Add(id, map[string]any{"n": 1}, id == "unheard"); err != nil {
			t.Fatal(err)
		}
	}
	if err := c.Add("fine", nil, false); err == nil {
		t.Error("a second request with the same ID was accepted")
	}
	now := time.Now()
	want := func(when string, at time.Time, started, lines, open int) {
		t.Helper()
		l, o := c.due(at, started)
		if len(l) != lines || o != open {
			t.Errorf("%s: %d lines and %d open, want %d and %d", when, len(l), o, lines, open)
		}
	}
	want("two have started", now, 2, 2, 4)
	if c.over(1) {
		t.Error("a request without an answer is over")
	}
	want("the others start", now, 4, 2, 4)
	want("nobody waited long enough", now.Add(time.Millisecond), 4, 0, 4)

	c.answered(answer{ID: "fine", Status: "ok", At: now})
	c.answered(answer{ID: "failed", Status: "error", At: now})
	c.answered(answer{ID: "unheard", Status: "ok", At: now})
	c.answered(answer{ID: "not ours", Status: "ok", At: now})
	want("after an error, and an ok nobody heard", now.Add(500*time.Millisecond), 4, 2, 3)

	c.answered(answer{ID: "unheard", Status: "refused", At: now})
	if r := c.reqs["unheard"]; r.Answer != "ok" || r.Changed != 1 || r.open() {
		t.Errorf("a changed answer: %+v", r)
	}
	want("after a second without an answer", now.Add(2*time.Second), 4, 2, 2)
	if !c.over(1) || c.over(2) {
		t.Error("the first request is over, and the second is not")
	}
}
