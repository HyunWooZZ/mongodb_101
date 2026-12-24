package quest

import (
	"encoding/json"
	"testing"
)

func TestGradeTrades(t *testing.T) {
	run := &tradesRun{Players: 3, Gems: 100}
	a, b, x := playerID(0), playerID(1), playerID(2)
	trades := map[string]trade{"t1": {a, b, 30}, "t2": {b, x, 10}, "t3": {a, x, 99}}
	c := &clients{Mails: map[string]int{"t1": 1, "t2": 3}, reqs: map[string]*request{
		"t1": {Answer: "ok"}, "t2": {Answer: "ok"}, "t3": {Answer: "refused", Changed: 1},
	}}
	sli, _ := run.grade(c, trades, map[string]int64{a: 70, b: 120, x: 110})
	for name, want := range map[string]float64{"gems_changed": 0, "wrong_balances": 0, "negative_balances": 0, "changed_answers": 1, "duplicate_mails": 2} {
		if sli[name] != want {
			t.Errorf("%s = %v, want %v", name, sli[name], want)
		}
	}
	// t1 was paid twice, but received once.
	sli, _ = run.grade(c, trades, map[string]int64{a: -40, b: 120, x: 110})
	for name, want := range map[string]float64{"gems_changed": 110, "wrong_balances": 1, "negative_balances": 1} {
		if sli[name] != want {
			t.Errorf("after a double payment, %s = %v, want %v", name, sli[name], want)
		}
	}
}

func TestWalletChain(t *testing.T) {
	w := &walletRun{Rounds: 2}
	var stale []float64
	next := w.chain("p1", 0, 0, func(_, _ string, want float64) { stale = append(stale, want) })
	var ids []string
	for _, answer := range []string{`{"value": {"t": 5}}`, `{"value": 1}`, "", `{"value": 1}`} {
		ids = append(ids, next.ID)
		if next.ID == "balance-p1-0" && string(next.Body["after"].(json.RawMessage)) != `{"t": 5}` {
			t.Errorf("after = %s", next.Body["after"])
		}
		if next.ID == "balance-p1-1" && next.Body["after"] != nil {
			t.Error("no value to hand back")
		}
		next = next.Then(answer)
	}
	if next != nil || len(ids) != 4 || ids[3] != "balance-p1-1" {
		t.Errorf("chain: %v, then %v", ids, next)
	}
	// The second balance should have been 1 + 2.
	if len(stale) != 1 || stale[0] != 3 {
		t.Errorf("stale = %v", stale)
	}
}
