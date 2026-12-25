package tutorial

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	// limit is how long a step or a bash block may take.
	limit = 4 * time.Minute
	// patience is how long a step may keep the other shell waiting: some are
	// meant to go on while the learner looks from the other side.
	patience = 5 * time.Second
)

var (
	failure = regexp.MustCompile(`\b(Mongo\w*|Type|Reference|Syntax|Range|Internal)Error\b|\bUncaught\b`)
	prompt  = regexp.MustCompile(`(?m)^(?:[\w-]* ?\[[^\]\n]*\] [\w-]*> ?|\| )+`)
)

// Runner runs sections and writes what happens to Out.
type Runner struct {
	Out io.Writer

	uri    string
	shells map[int]*shell
	behind *background // the block that goes on in another terminal
}

// Run plays one section. The error says what did not work.
func (r *Runner) Run(ctx context.Context, s Section) error {
	r.uri, r.shells, r.behind = "", map[int]*shell{}, nil
	defer func() {
		for _, sh := range r.shells {
			sh.kill()
		}
		if r.behind != nil {
			r.behind.stop()
		}
	}()
	for _, b := range s.Blocks {
		waiting := r.behind
		r.behind = nil
		var err error
		if b.Lang == "bash" {
			err = r.bash(ctx, b)
		} else {
			err = r.javascript(ctx, b)
		}
		if waiting != nil {
			if e := r.finish(waiting); err == nil {
				err = e
			}
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (r *Runner) show(out string) {
	out = prompt.ReplaceAllString(out, "")
	n := 0
	for line := range strings.Lines(out) {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if n++; n > 30 {
			fmt.Fprintln(r.Out, "      ...")
			return
		}
		fmt.Fprintf(r.Out, "      %.160s\n", strings.TrimRight(line, "\n"))
	}
}

func (r *Runner) bash(ctx context.Context, b Block) error {
	commands, uri := b.Opens()
	if uri != "" {
		// Another shell from here on.
		for _, sh := range r.shells {
			sh.kill()
		}
		r.uri, r.shells = uri, map[int]*shell{}
	}
	last := ""
	if b.Background {
		// Its last line is what goes on.
		commands = strings.TrimRight(commands, "\n")
		i := strings.LastIndex(commands, "\n")
		commands, last = commands[:i+1], commands[i+1:]
	}
	if strings.TrimSpace(commands) != "" {
		fmt.Fprintf(r.Out, "   $ %s\n", strings.ReplaceAll(strings.TrimSpace(commands), "\n", "\n   $ "))
		cctx, cancel := context.WithTimeout(ctx, limit)
		defer cancel()
		cmd := exec.CommandContext(cctx, "bash", "-e", "-c", commands)
		cmd.WaitDelay = 2 * time.Second
		out, err := cmd.CombinedOutput()
		r.show(string(out))
		if err != nil {
			return fmt.Errorf("a command failed: %w", err)
		}
	}
	if last == "" {
		return nil
	}
	fmt.Fprintf(r.Out, "   $ %s     (goes on)\n", last)
	var out buffer
	cmd := exec.Command("bash", "-c", last)
	cmd.Stdout, cmd.Stderr = &out, &out
	cmd.WaitDelay = 2 * time.Second
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	time.Sleep(patience)
	r.behind = &background{what: last, out: &out, stop: func() {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		_ = cmd.Wait()
	}}
	return nil
}

// background is a block that goes on in another terminal, to show something.
type background struct {
	what string
	out  *buffer
	stop func()
}

// finish ends the background once it has shown something. That can take a
// moment: a shop whose database was away reports only when it is back.
func (r *Runner) finish(b *background) error {
	shown := func() string { return strings.TrimSpace(prompt.ReplaceAllString(b.out.String(), "")) }
	for deadline := time.Now().Add(time.Minute); shown() == "" && time.Now().Before(deadline); {
		time.Sleep(time.Second)
	}
	time.Sleep(time.Second) // the rest of it
	b.stop()
	what, _, _ := strings.Cut(strings.TrimSpace(b.what), "\n")
	fmt.Fprintf(r.Out, "   meanwhile, %s ...\n", what)
	r.show(b.out.String())
	if shown() == "" {
		return fmt.Errorf("it showed nothing: %s", what)
	}
	return nil
}

func (r *Runner) shell(i int) (*shell, error) {
	if sh := r.shells[i]; sh != nil {
		return sh, nil
	}
	if r.uri == "" {
		return nil, fmt.Errorf("javascript, but no block before it opens mongosh")
	}
	sh, err := open(r.uri)
	if err == nil {
		r.shells[i] = sh
	}
	return sh, err
}

func (r *Runner) javascript(ctx context.Context, b Block) error {
	if b.Background {
		sh, err := r.shell(1)
		if err != nil {
			return err
		}
		fmt.Fprintf(r.Out, "   > %s     (goes on)\n", strings.ReplaceAll(strings.TrimSpace(b.Body), "\n", "\n   > "))
		sh.send(b.Body)
		delete(r.shells, 1)
		time.Sleep(patience)
		r.behind = &background{what: b.Body, out: &sh.out, stop: sh.kill}
		return nil
	}
	steps := b.Steps()
	type open struct {
		step Step
		end  func(time.Duration) (string, bool)
	}
	var late []open
	// settle waits for the step that still runs in a shell (0: in any).
	settle := func(shell int) error {
		var rest []open
		for _, o := range late {
			if shell != 0 && o.step.Shell != shell {
				rest = append(rest, o)
				continue
			}
			out, done := o.end(limit)
			fmt.Fprintf(r.Out, "   %d> ... and in the end\n", o.step.Shell)
			if err := r.judge(o.step, out, done); err != nil {
				return err
			}
		}
		late = rest
		return nil
	}
	for i, s := range steps {
		if err := settle(s.Shell); err != nil {
			return err
		}
		sh, err := r.shell(s.Shell)
		if err != nil {
			return err
		}
		fmt.Fprintf(r.Out, "   %d> %s\n", s.Shell, strings.ReplaceAll(s.Code, "\n", fmt.Sprintf("\n   %d> ", s.Shell)))
		if s.Repeat {
			if err := r.repeat(sh, s); err != nil {
				return err
			}
			continue
		}
		wait := limit
		if i+1 < len(steps) && steps[i+1].Shell != s.Shell {
			wait = patience
		}
		end := sh.send(s.Code)
		out, done := end(wait)
		if !done && wait == patience {
			fmt.Fprintf(r.Out, "      (goes on)\n")
			late = append(late, open{s, end})
			continue
		}
		if err := r.judge(s, out, done); err != nil {
			return err
		}
	}
	if err := settle(0); err != nil {
		return err
	}
	return ctx.Err()
}

func (r *Runner) repeat(sh *shell, s Step) error {
	deadline := time.Now().Add(90 * time.Second)
	for {
		out, done := sh.send(s.Code)(limit)
		if done && regexp.MustCompile(`\btrue\b`).MatchString(out) {
			r.show(out)
			return nil
		}
		if time.Now().After(deadline) {
			r.show(out)
			return fmt.Errorf("it never said true: %s", s.Code)
		}
		time.Sleep(time.Second)
	}
}

func (r *Runner) judge(s Step, out string, done bool) error {
	r.show(out)
	switch failed := failure.MatchString(out); {
	case !done:
		return fmt.Errorf("no end after %s: %s", limit, s.Code)
	case failed && !s.Fails:
		return fmt.Errorf("an error that the guide does not announce: %s", s.Code)
	case !failed && s.Fails:
		return fmt.Errorf("the guide says \"read the error\", and there is none: %s", s.Code)
	case !s.Silent && strings.TrimSpace(prompt.ReplaceAllString(out, "")) == "":
		// Mostly a field that does not exist (any more).
		return fmt.Errorf("it shows nothing, and the guide does not say so: %s", s.Code)
	}
	return nil
}

// shell is a mongosh that reads what is typed.
type shell struct {
	cmd   *exec.Cmd
	stdin io.WriteCloser
	out   buffer
	n     int
}

func open(uri string) (*shell, error) {
	sh := &shell{cmd: exec.Command("mongosh", uri, "--quiet")}
	sh.cmd.Stdout, sh.cmd.Stderr = &sh.out, &sh.out
	sh.cmd.WaitDelay = 2 * time.Second
	var err error
	if sh.stdin, err = sh.cmd.StdinPipe(); err != nil {
		return nil, err
	}
	return sh, sh.cmd.Start()
}

// send types code. end waits until it is done, and returns what it printed.
func (sh *shell) send(code string) (end func(time.Duration) (string, bool)) {
	sh.n++
	from := len(sh.out.String())
	mark := fmt.Sprintf("@@end %d@@", sh.n)
	// In two parts, so that the typed line itself is not taken for the end.
	fmt.Fprintf(sh.stdin, "%s\nprint(\"@@\" + \"end %d@@\")\n", strings.TrimRight(code, "\n"), sh.n)
	return func(wait time.Duration) (string, bool) {
		deadline := time.Now().Add(wait)
		for {
			out := sh.out.String()[from:]
			if before, _, ok := strings.Cut(out, mark); ok {
				return before, true
			}
			if time.Now().After(deadline) {
				return out, false
			}
			time.Sleep(50 * time.Millisecond)
		}
	}
}

func (sh *shell) kill() {
	_ = sh.stdin.Close()
	_ = sh.cmd.Process.Kill()
	_ = sh.cmd.Wait()
}

// buffer is a bytes.Buffer that can be read while it is written.
type buffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (b *buffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.Write(p)
}

func (b *buffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.String()
}
