// Package quest loads level definitions, runs quests against the lab, and
// keeps the learner's progress.
package quest

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type Level struct {
	ID    string `yaml:"id"`
	Title string `yaml:"title"`
	Act   int    `yaml:"act"`
	Book  string `yaml:"book"`
	Guide string `yaml:"guide"`
	Notes string `yaml:"notes"`
	// SLA is the promise Partition Studio makes to another team in the story.
	// Quest SLOs are the internal targets that keep that promise.
	SLA    string  `yaml:"sla"`
	Quests []Quest `yaml:"quests"`
	// Needs lists optional lab components (see Components) that quest
	// starts before any quest of this level runs.
	Needs []string `yaml:"needs"`

	dir string
}

type Quest struct {
	ID     string `yaml:"id"`
	Type   string `yaml:"type"` // tutorial | mission | boss | quiz | exploration
	Title  string `yaml:"title"`
	Goal   string `yaml:"goal"`
	Points int    `yaml:"points"`
	// Read lists the guide's headings to read before this quest, without the
	// leading #s.
	Read []string `yaml:"read"`
	// Steps split a mission into parts a learner can finish one at a time.
	Steps []Step `yaml:"steps"`
	// Predict lists NOTES.md sections that must be written before a run.
	Predict []string `yaml:"predict"`
	// Answer lists NOTES.md sections that must be written to pass.
	Answer []string    `yaml:"answer"`
	Run    *Run        `yaml:"run"`
	SLOs   []SLO       `yaml:"slos"`
	Chaos  []ChaosStep `yaml:"chaos"`
	// Hints and Review live in spoilers/<level>.yaml, so that a learner who
	// opens level.yaml does not read them by accident.
	Hints  []string `yaml:"-"`
	Review string   `yaml:"-"`
}

// Run is how a quest is played. Each kind has its own fields: `kind` picks
// the type that decodes the others.
type Run struct {
	Kind string
	Spec RunSpec
}

// RunSpec is one kind of run, registered in runKinds by the file that
// implements it.
type RunSpec interface {
	// Files are the files the run takes from the learner, relative to the
	// repository root. A program is its directory.
	Files() []string
	// Facts describe the run's traffic and scale, for the brief.
	Facts() []string
	// Validate finds mistakes in level.yaml that would otherwise only show
	// when the level is played.
	Validate(q *Quest) error
	// Play runs the quest and measures its SLIs. A nil map means that the
	// quest could not be played because of the learner's code (already
	// reported); an error is a problem with the lab.
	Play(ctx context.Context, r *Runner, q *Quest, dir string) (map[string]float64, error)
}

// runKinds makes an empty spec for each kind.
var runKinds = map[string]func() RunSpec{}

func (r *Run) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind != yaml.MappingNode {
		return fmt.Errorf("line %d: run must be a mapping", n.Line)
	}
	fields := *n
	fields.Content = nil
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == "kind" {
			r.Kind = n.Content[i+1].Value
			continue
		}
		fields.Content = append(fields.Content, n.Content[i], n.Content[i+1])
	}
	make, ok := runKinds[r.Kind]
	if !ok {
		return fmt.Errorf("line %d: unknown run kind %q (known: %s)", n.Line, r.Kind, strings.Join(slices.Sorted(maps.Keys(runKinds)), ", "))
	}
	r.Spec = make()
	if len(fields.Content) == 0 {
		return nil
	}
	// Node.Decode ignores unknown fields; decodeStrict does not.
	b, err := yaml.Marshal(&fields)
	if err != nil {
		return err
	}
	if err := decodeStrict(b, r.Spec); err != nil {
		return fmt.Errorf("run at line %d: %w", n.Line, err)
	}
	return nil
}

// Step is one part of a quest. Its code is marked TODO(<quest ID><step ID>),
// like TODO(L3-2b), and its SLOs (names of the quest's SLIs) tell the learner
// when it is done. SLOs no step names must hold in every step.
type Step struct {
	ID    string   `yaml:"id"`
	Title string   `yaml:"title"`
	SLOs  []string `yaml:"slos"`
}

// completedSLO is graded in every run, on top of the quest's own SLOs.
var completedSLO = SLO{SLI: "completed", Op: ">=", Target: 1, Why: "exits without error within the time limit"}

// SLO is one objective on one SLI measured by the referee.
type SLO struct {
	SLI    string  `yaml:"sli"`
	Op     string  `yaml:"op"` // "<=" or ">="
	Target float64 `yaml:"target"`
	Unit   string  `yaml:"unit"`
	Why    string  `yaml:"why"`
}

func (s SLO) Met(v float64) bool {
	if s.Op == ">=" {
		return v >= s.Target
	}
	return v <= s.Target
}

type Duration struct{ time.Duration }

func (d *Duration) UnmarshalYAML(n *yaml.Node) error {
	v, err := time.ParseDuration(n.Value)
	d.Duration = v
	return err
}

// decodeStrict rejects fields v does not have: a misspelled one, or hints and
// reviews put back into level.yaml.
func decodeStrict(b []byte, v any) error {
	d := yaml.NewDecoder(bytes.NewReader(b))
	d.KnownFields(true)
	return d.Decode(v)
}

// loadSpoilers fills in the quests' hints and reviews from path, which holds
// them by quest ID.
func (l *Level) loadSpoilers(path string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	spoilers := map[string]struct {
		Hints  []string `yaml:"hints"`
		Review string   `yaml:"review"`
	}{}
	if err := decodeStrict(b, &spoilers); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	for i := range l.Quests {
		q := &l.Quests[i]
		q.Hints, q.Review = spoilers[q.ID].Hints, spoilers[q.ID].Review
		delete(spoilers, q.ID)
	}
	for id := range spoilers {
		return fmt.Errorf("%s: %s has no quest %q", path, l.ID, id)
	}
	return nil
}

// LoadLevels reads every levels/*/level.yaml under root, with its hints and
// reviews from spoilers/, ordered by act and then by level number (L2 before
// L10). A level that is added later has a high number, whatever its act is,
// and the raid stays the last one.
func LoadLevels(root string) ([]*Level, error) {
	paths, err := filepath.Glob(filepath.Join(root, "levels", "*", "level.yaml"))
	if err != nil {
		return nil, err
	}
	var levels []*Level
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		var l Level
		if err := decodeStrict(b, &l); err != nil {
			return nil, fmt.Errorf("%s: %w", p, err)
		}
		l.dir = filepath.Dir(p)
		if err := l.loadSpoilers(filepath.Join(root, "spoilers", filepath.Base(l.dir)+".yaml")); err != nil {
			return nil, err
		}
		levels = append(levels, &l)
	}
	// IDs are "L<n>" without leading zeros, so a shorter ID is a smaller number.
	slices.SortFunc(levels, func(a, b *Level) int {
		return cmp.Or(cmp.Compare(a.Act, b.Act), cmp.Compare(len(a.ID), len(b.ID)), strings.Compare(a.ID, b.ID))
	})
	return levels, nil
}

// Find returns the quest with the given ID and its level.
func Find(levels []*Level, id string) (*Level, *Quest, error) {
	for _, l := range levels {
		for i := range l.Quests {
			if strings.EqualFold(l.Quests[i].ID, id) {
				return l, &l.Quests[i], nil
			}
		}
	}
	return nil, nil, fmt.Errorf("no quest %q (see `quest status`)", id)
}

func (l *Level) NotesPath() string { return filepath.Join(l.dir, l.Notes) }

// needProgram is the check every kind with a Java program shares.
func needProgram(program string) error {
	if !strings.HasPrefix(program, "./levels/") {
		return errors.New("program must be a directory under ./levels/")
	}
	return nil
}
