package quest

import (
	"fmt"
	"testing"
)

func TestScreens(t *testing.T) {
	var items []string
	for i := range 25 {
		items = append(items, fmt.Sprint(i))
	}
	if !sameScreen(`{"value": ["2", "1", "0"]}`, items[:3]) {
		t.Error("a short backpack, newest first, is right")
	}
	full := `{"value": ["24","23","22","21","20","19","18","17","16","15","14","13","12","11","10","9","8","7","6","5"]}`
	if !sameScreen(full, items) {
		t.Error("the 20 newest are right")
	}
	for _, wrong := range []string{"", `{"value": ["0", "1", "2"]}`, `{"value": 3}`} {
		if sameScreen(wrong, items[:3]) {
			t.Errorf("%q should be wrong", wrong)
		}
	}
	if !sameValue(`{"value": 25}`, 25) || sameValue(`{"value": 24}`, 25) || sameValue("", 0) || sameValue("{}", 0) {
		t.Error("sameValue")
	}
}
