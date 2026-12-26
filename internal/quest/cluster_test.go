package quest

import "testing"

func TestLastInChain(t *testing.T) {
	const a, b, c = "localhost:27017", "localhost:27018", "localhost:27019"
	for name, tt := range map[string]struct {
		primary int
		sources [members]string
		want    int
	}{
		"both copy from the primary":   {0, [members]string{"", a, a}, 1},
		"member 2 copies from 1":       {0, [members]string{"", a, b}, 2},
		"member 1 copies from 2":       {0, [members]string{"", c, a}, 1},
		"another primary, and a chain": {2, [members]string{c, a, ""}, 1},
		"one has no source yet":        {0, [members]string{"", "", b}, 2},
	} {
		if got := lastInChain(tt.primary, 27017, tt.sources); got != tt.want {
			t.Errorf("%s: got member %d, want %d", name, got, tt.want)
		}
	}
}
