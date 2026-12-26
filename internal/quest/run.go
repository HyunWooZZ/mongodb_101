package quest

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"text/tabwriter"
	"time"
)

type Runner struct {
	Root    string
	Cluster *Cluster
	Out     io.Writer
}

func (r *Runner) printf(format string, a ...any) { fmt.Fprintf(r.Out, format, a...) }

// Check runs one quest and reports whether it passed. prepared reports that
// the learner has something to do first (write a prediction), which does not
// count as an attempt. Errors are reserved for problems with the
// environment, not with the learner's solution.
func (r *Runner) Check(ctx context.Context, l *Level, q *Quest) (passed, prepared bool, sli map[string]float64, err error) {
	missing, err := missingSections(l.NotesPath(), q.Predict)
	if err != nil {
		return false, false, nil, err
	}
	if len(missing) > 0 {
		r.printf("✋ Write your prediction first: section %[2]s in %[1]s\n", rel(r.Root, l.NotesPath()), quoteAll(missing))
		return false, true, nil, nil
	}

	for _, c := range l.Needs {
		if err := r.start(ctx, c); err != nil {
			return false, false, nil, err
		}
	}

	passed = true
	if q.Run != nil {
		if passed, sli, err = r.run(ctx, q); err != nil {
			return false, false, nil, err
		}
	}

	missing, err = missingSections(l.NotesPath(), q.Answer)
	if err != nil {
		return false, false, nil, err
	}
	if len(missing) > 0 {
		r.printf("📝 Notes still empty: %s\n", quoteAll(missing))
		passed = false
	}
	return passed, false, sli, nil
}

// start brings up an optional component with scripts/cluster.sh, which
// returns at once when it is already running.
func (r *Runner) start(ctx context.Context, component string) error {
	r.printf("🧩 Starting %s\n", component)
	cmd := exec.CommandContext(ctx, filepath.Join(r.Root, "scripts", "cluster.sh"), "start", component)
	if r.Cluster.Dev != "" {
		cmd = exec.CommandContext(ctx, filepath.Join(r.Root, "scripts", "dev-lab.sh"), "start", component, os.Getenv("QUEST_DEV_LAB"))
	}
	cmd.Dir, cmd.Stdout, cmd.Stderr = r.Root, r.Out, r.Out
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("start %s: %w", component, err)
	}
	return nil
}

func (r *Runner) run(ctx context.Context, q *Quest) (bool, map[string]float64, error) {
	dir := filepath.Join(r.Root, ".quest", "runs", q.ID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return false, nil, err
	}
	r.printf("🧹 Checking the replica set\n")
	// An earlier check that was interrupted may have left members frozen.
	if err := r.Cluster.Restore(ctx); err != nil {
		return false, nil, fmt.Errorf("%w (is the lab running? `make up`)", err)
	}
	if err := r.Cluster.WaitHealthy(ctx, time.Minute); err != nil {
		return false, nil, err
	}
	// Whatever happens, leave a whole replica set to the next quest.
	defer func() { _ = r.Cluster.Restore(context.WithoutCancel(ctx)) }()

	sli, err := q.Run.Spec.Play(ctx, r, q, dir)
	if err != nil || sli == nil {
		return false, nil, err
	}
	return r.printSLOs(q, sli), sli, nil
}

// ChaosStep is one failure, At after the traffic starts.
type ChaosStep struct {
	At     Duration `yaml:"at"`
	Action string   `yaml:"action"`
	// Target is the instance number for *_instance actions.
	Target int `yaml:"target"`
}

// chaosActions are the actions level.yaml may use.
var chaosActions = map[string]func(context.Context, *chaos, ChaosStep) (string, error){
	// Crashed, not frozen: while a frozen member sleeps, the kernel goes on
	// taking the oplog that the primary sends it, and the member reads all
	// of it when it wakes up (docs/design.md, "Making failures fair").
	"crash_secondaries": func(ctx context.Context, c *chaos, _ ChaosStep) (string, error) {
		p, err := c.r.Cluster.Primary(ctx, -1)
		if err != nil {
			return "", err
		}
		c.primary = p
		for i := range members {
			if i == p {
				continue
			}
			if err := c.r.Cluster.Crash(ctx, i); err != nil {
				return "", err
			}
			c.down = append(c.down, i)
		}
		return fmt.Sprintf("members %v crashed: member %d, the primary, is alone", c.down, p), nil
	},
	"return_secondaries": func(ctx context.Context, c *chaos, _ ChaosStep) (string, error) {
		back := c.down
		c.down = nil
		for _, i := range back {
			if err := c.r.Cluster.Release(ctx, i); err != nil {
				return "", err
			}
		}
		return fmt.Sprintf("members %v start again", back), nil
	},
	// A backup that locks a secondary's files: it answers reads, with what it
	// had when the lock began.
	"lag_secondary": func(ctx context.Context, c *chaos, _ ChaosStep) (string, error) {
		i, err := c.r.Cluster.HoldBack(ctx)
		c.lagging, c.unfair = i, err
		return fmt.Sprintf("member %d, a secondary, stopped copying (a backup locked it); it still answers reads", i), err
	},
	"catch_up": func(ctx context.Context, c *chaos, _ ChaosStep) (string, error) {
		if c.lagging < 0 {
			return "", errors.New("no member was locked")
		}
		return fmt.Sprintf("the backup is done: member %d catches up", c.lagging), c.r.Cluster.Unlock(ctx, c.lagging)
	},
	"crash_primary": func(ctx context.Context, c *chaos, _ ChaosStep) (string, error) {
		p := c.primary
		if p < 0 {
			var err error
			if p, err = c.r.Cluster.Primary(ctx, -1); err != nil {
				return "", err
			}
		}
		c.primary = -1
		if err := c.r.Cluster.Crash(ctx, p); err != nil {
			return "", err
		}
		c.wg.Go(func() { c.failover(ctx, p) })
		return fmt.Sprintf("member %d, the primary, crashed (SIGKILL)", p), nil
	},
	"kill_instance": func(_ context.Context, c *chaos, s ChaosStep) (string, error) {
		return fmt.Sprintf("instance %d of your program crashed (SIGKILL)", s.Target), c.svc.Kill(s.Target)
	},
	"start_instance": func(_ context.Context, c *chaos, s ChaosStep) (string, error) {
		return fmt.Sprintf("instance %d of your program started again", s.Target), c.svc.Start(s.Target)
	},
}

// chaos plays a quest's failures while traffic runs.
type chaos struct {
	r     *Runner
	svc   *service
	start time.Time
	wg    sync.WaitGroup
	// down are the secondaries that crash_secondaries keeps down, and
	// primary is the member it left alone (-1 when unknown).
	down    []int
	primary int
	// lagging is the member that lag_secondary holds back, or -1.
	lagging int
	// unfair is why the failure that the quest is about did not happen. A
	// wrong answer could pass then, so nothing may be graded.
	unfair error
}

// startChaos plays steps in the background, counting from now. wait returns
// once every step is over, crashed members included. Steps go on when the
// program ends early, so the replica set is whole again for the referee. An
// error from wait means that the run cannot be graded.
func (r *Runner) startChaos(ctx context.Context, steps []ChaosStep, svc *service) (wait func() error) {
	c := &chaos{r: r, svc: svc, start: time.Now(), primary: -1, lagging: -1}
	c.wg.Go(func() {
		for _, s := range steps {
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Until(c.start.Add(s.At.Duration))):
			}
			msg, err := chaosActions[s.Action](ctx, c, s)
			if err != nil {
				msg = fmt.Sprintf("%s failed: %v", s.Action, err)
			}
			c.say(msg)
		}
	})
	return func() error {
		c.wg.Wait()
		if c.unfair != nil {
			return fmt.Errorf("nothing was graded, because the lab did not play the failure (run the check again): %w", c.unfair)
		}
		return nil
	}
}

func (c *chaos) say(msg string) {
	c.r.printf("💥 t+%s %s\n", time.Since(c.start).Round(time.Second), msg)
}

// failover keeps a crashed primary down until the others have elected a new
// one, then lets it come back.
func (c *chaos) failover(ctx context.Context, old int) {
	i, err := c.r.Cluster.WaitPrimary(ctx, old, time.Minute)
	if err != nil {
		c.say(err.Error())
	} else {
		c.say(fmt.Sprintf("member %d was elected primary; member %d may come back", i, old))
	}
	if err := c.r.Cluster.Release(ctx, old); err != nil {
		c.say(err.Error())
	}
}

func (r *Runner) printSLOs(q *Quest, sli map[string]float64) bool {
	all := append([]SLO{completedSLO}, q.SLOs...)
	tw := tabwriter.NewWriter(r.Out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "\n   SLI\tmeasured\tSLO\tresult")
	passed := true
	for _, s := range all {
		v, measured := sli[s.SLI]
		ok := measured && s.Met(v)
		passed = passed && ok
		mark, shown := "✅", fmtNum(v, s.Unit)
		if !ok {
			mark = "❌"
		}
		if !measured {
			shown = "not measured"
		}
		fmt.Fprintf(tw, "   %s\t%s\t%s %s\t%s\n", s.SLI, shown, s.Op, fmtNum(s.Target, s.Unit), mark)
	}
	tw.Flush()
	return passed
}

func fmtNum(v float64, unit string) string {
	s := strconv.FormatFloat(v, 'f', -1, 64)
	if v != float64(int64(v)) {
		s = strconv.FormatFloat(v, 'f', 4, 64)
	}
	if unit != "" {
		s += " " + unit
	}
	return s
}

func quoteAll(xs []string) string {
	q := make([]string, len(xs))
	for i, x := range xs {
		q[i] = "\"## " + x + "\""
	}
	return strings.Join(q, ", ")
}

func rel(root, p string) string {
	if r, err := filepath.Rel(root, p); err == nil {
		return r
	}
	return p
}
