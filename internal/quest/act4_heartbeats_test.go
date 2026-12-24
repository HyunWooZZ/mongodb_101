package quest

import (
	"testing"
	"time"
)

func TestGradeWindows(t *testing.T) {
	at := func(m int) windowKey { return windowKey{"s001", lobbyEpoch.Add(time.Duration(m) * time.Minute)} }
	avg := func(f float64) *float64 { return &f }
	want := map[windowKey]window{
		at(0):  {ID: at(0), Heartbeats: 20, Players: avg(50)},
		at(10): {ID: at(10)}, // silent
		at(20): {ID: at(20), Heartbeats: 19, Players: avg(60)},
	}
	right := []window{want[at(0)], {ID: at(10), Players: avg(50)}, {ID: at(20), Heartbeats: 19, Players: avg(60.001)}}
	if wrong, sample := gradeWindows(want, right); wrong != 0 {
		t.Errorf("the right windows: %d wrong, %s", wrong, sample)
	}
	// The silent window is missing, one count is wrong, one is made up.
	if wrong, _ := gradeWindows(want, []window{want[at(0)], {ID: at(20), Heartbeats: 18, Players: avg(60)}, {ID: at(30)}}); wrong != 3 {
		t.Errorf("wrong = %d, want 3", wrong)
	}
	if !silent(3, 60) || silent(3, 140) || silent(4, 60) || silent(13, 60) || !silent(13, 67) {
		t.Error("silent servers")
	}
}
