package quest

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// TestLevelFiles checks every real level definition for mistakes that would
// otherwise only show up when a learner (or CI) plays the level.
func TestLevelFiles(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	levels, err := LoadLevels(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(levels) == 0 {
		t.Fatal("no levels found")
	}
	knownTypes := []string{"tutorial", "mission", "boss", "quiz", "exploration"}
	seen := map[string]bool{}
	for _, l := range levels {
		t.Run(l.ID, func(t *testing.T) {
			if l.Title == "" || l.Book == "" || l.Act == 0 {
				t.Errorf("level needs title, book, and act")
			}
			if _, err := os.Stat(filepath.Join(root, l.Guide)); err != nil {
				t.Errorf("guide: %v", err)
			}
			for _, c := range l.Needs {
				if !slices.Contains(Components, c) {
					t.Errorf("needs unknown component %q (known: %v)", c, Components)
				}
			}
			sections, err := readNotes(l.NotesPath())
			if err != nil {
				t.Fatalf("notes: %v", err)
			}
			for i := range l.Quests {
				q := &l.Quests[i]
				if seen[q.ID] {
					t.Errorf("duplicate quest id %s", q.ID)
				}
				seen[q.ID] = true
				if !strings.HasPrefix(q.ID, l.ID+"-") || !slices.Contains(knownTypes, q.Type) {
					t.Errorf("%s: wrong level prefix or unknown type %q", q.ID, q.Type)
				}
				if q.Points <= 0 || q.Title == "" || q.Goal == "" {
					t.Errorf("%s: needs points, title, and goal", q.ID)
				}
				for _, h := range slices.Concat(q.Predict, q.Answer) {
					if _, ok := sections[h]; !ok {
						t.Errorf("%s: NOTES.md has no section %q", q.ID, h)
					}
				}
				if (q.Type == "mission" || q.Type == "boss") && (len(q.Hints) == 0 || q.Run == nil || len(q.SLOs) == 0) {
					t.Errorf("%s: missions and boss fights need hints, a run, and slos", q.ID)
				}
				// Act 6's runs break something themselves, before the script starts.
				if q.Type == "boss" && len(q.Chaos) == 0 && !slices.Contains(l.Needs, "fleet") {
					t.Errorf("%s: a boss fight needs chaos", q.ID)
				}
				for i, c := range q.Chaos {
					if chaosActions[c.Action] == nil {
						t.Errorf("%s: unknown chaos action %q", q.ID, c.Action)
					}
					if i > 0 && c.At.Duration < q.Chaos[i-1].At.Duration {
						t.Errorf("%s: chaos steps must be in order", q.ID)
					}
				}
				for _, s := range q.SLOs {
					if plainSLOs[s.SLI] == "" {
						t.Errorf("%s: SLI %q has no plain text (plainSLOs)", q.ID, s.SLI)
					}
					if s.Op != "<=" && s.Op != ">=" || s.Why == "" {
						t.Errorf("%s: SLO %s needs op <= or >=, and a why", q.ID, s.SLI)
					}
				}
				if q.Run == nil {
					continue
				}
				if err := q.Run.Spec.Validate(q); err != nil {
					t.Errorf("%s: %v", q.ID, err)
				}
				for _, f := range q.Run.Spec.Files() {
					if _, err := os.Stat(filepath.Join(root, f)); err != nil {
						t.Errorf("%s: %v", q.ID, err)
					}
				}
			}
		})
	}
}

func TestRunDecodesByKind(t *testing.T) {
	for _, c := range []struct{ name, in, want string }{
		{"known", "{kind: payments, payments: 5}", ""},
		{"misspelled field", "{kind: payments, paymnts: 5}", "paymnts"},
		{"unknown kind", "{kind: nope}", "unknown run kind"},
	} {
		var r Run
		err := yaml.Unmarshal([]byte(c.in), &r)
		if (err == nil) != (c.want == "") || err != nil && !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want %q", c.name, err, c.want)
		}
	}
}
