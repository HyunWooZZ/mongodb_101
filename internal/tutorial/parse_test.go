package tutorial

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The guides themselves: what they mark is what the runner understands.
func TestGuides(t *testing.T) {
	guides, err := filepath.Glob("../../docs/levels/L*.md")
	if err != nil || len(guides) == 0 {
		t.Fatalf("no guides: %v", err)
	}
	twoShells, background := map[string]bool{}, map[string]bool{}
	for _, path := range guides {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		level, _, _ := strings.Cut(filepath.Base(path), "-")
		sections, err := Parse(string(b))
		if err != nil {
			t.Errorf("%s: %v", level, err)
		}
		// The raid has no tutorial.
		if len(sections) == 0 && level != "L17" {
			t.Errorf("%s: no commands found", level)
		}
		for _, s := range sections {
			uri := ""
			for _, b := range s.Blocks {
				if _, u := b.Opens(); u != "" {
					uri = u
				}
				background[level] = background[level] || b.Background
				if b.Lang != "javascript" {
					continue
				}
				if uri == "" {
					t.Errorf("%s, %s: javascript before any mongosh", level, s.Title)
				}
				// mongosh runs the line before at once, and takes such a line
				// for one of its own commands, like .help.
				for line := range strings.Lines(b.Body) {
					if strings.HasPrefix(strings.TrimSpace(line), ".") {
						t.Errorf("%s: a line begins with a dot, put it at the end of the one before: %s", level, line)
					}
				}
				for _, step := range b.Steps() {
					twoShells[level] = twoShells[level] || step.Shell == 2
				}
			}
		}
	}
	for _, l := range []string{"L2", "L8", "L11", "L14"} {
		if !twoShells[l] {
			t.Errorf("%s: its second shell was not found", l)
		}
	}
	for _, l := range []string{"L18", "L22"} {
		if !background[l] {
			t.Errorf("%s: the block that goes on was not found", l)
		}
	}
}

func TestSteps(t *testing.T) {
	b := Block{Lang: "javascript", Body: `// In both shells, first
w = 1
// ... then shell 2:
w = 2      // read the error

// Is it there yet?
x.ready    // repeat until it says true
y          // says nothing
`}
	want := []Step{
		{Shell: 1, Code: "// In both shells, first\nw = 1"},
		{Shell: 2, Code: "// In both shells, first\nw = 1"},
		{Shell: 2, Code: "// ... then shell 2:\nw = 2      // read the error", Fails: true},
		{Shell: 2, Code: "x.ready    // repeat until it says true", Repeat: true},
		{Shell: 2, Code: "y          // says nothing", Silent: true},
	}
	got := b.Steps()
	if len(got) != len(want) {
		t.Fatalf("got %d steps, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("step %d: got %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestFailure(t *testing.T) {
	for text, want := range map[string]bool{
		"studio> Uncaught MongoServerError[E11000]: E11000 duplicate key": true,
		"MongoServerError[Unauthorized]: not authorized":                  true,
		"TypeError: Cannot read properties of null":                       true,
		"{ acknowledged: true, errors: 0 }":                               false,
	} {
		if failure.MatchString(text) != want {
			t.Errorf("%q: failure is not %v", text, want)
		}
	}
}
