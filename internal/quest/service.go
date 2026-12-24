package quest

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Learner programs are Java: Gradle subprojects of the build at the
// repository root, one per directory with a build.gradle.kts. They answer
// requests: quest writes one JSON object per line to their standard input,
// and studio.Requests prints these lines (anything else a program prints is
// for the learner and passed through):
const (
	readyLine    = "mongo-quest: ready"
	answerPrefix = "mongo-quest: answer " // <request ID> <ok|refused|error> [{"value": ...}]
	mailPrefix   = "mongo-quest: mail "   // <trade ID>, from studio.Mail
)

// build compiles a quest's program and returns the path that runs it. ok is
// false when the learner's code does not compile.
func (r *Runner) build(ctx context.Context, program string) (bin string, ok bool) {
	r.printf("🔨 Building %s\n", program)
	// ./levels/L6-the-primary-is-gone/payments -> :levels:L6-the-primary-is-gone:payments
	project := ":" + strings.ReplaceAll(filepath.ToSlash(filepath.Clean(program)), "/", ":")
	name := filepath.Base(program)
	cmd := exec.CommandContext(ctx, filepath.Join(r.Root, "gradlew"), "--quiet", "--console=plain", project+":installDist")
	cmd.Dir, cmd.Stdout, cmd.Stderr = r.Root, r.Out, r.Out
	if err := cmd.Run(); err != nil {
		r.printf("❌ Build failed. Fix the compile errors first.\n")
		return "", false
	}
	return filepath.Join(r.Root, program, "build", "install", name, "bin", name), true
}

// answer is what a program said about one request.
type answer struct {
	ID     string
	Status string // ok, refused, or error
	Value  string // {"value": ...}, if the answer has one
	At     time.Time
}

// service runs one or more instances of a learner's program.
type service struct {
	bin      string
	args     []string
	out      io.Writer
	onAnswer func(answer)
	// onMail, if set, hears about every mail the program sends.
	onMail func(id string)

	mu    sync.Mutex
	procs map[int]*proc
	// crashed counts instances that ended with an error on their own.
	crashed int
}

type proc struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	ready  chan struct{}
	done   chan struct{}
	killed bool // by quest's chaos
}

func newService(bin string, out io.Writer, onAnswer func(answer), args ...string) *service {
	return &service{bin: bin, args: args, out: out, onAnswer: onAnswer, procs: map[int]*proc{}}
}

// Start launches instance i. Its output is prefixed with [i].
func (s *service) Start(i int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p := s.procs[i]; p != nil && !p.over() {
		return fmt.Errorf("instance %d is already running", i)
	}
	cmd := exec.Command(s.bin, append(s.args, "-instance", fmt.Sprint(i))...)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	// One pipe for both streams keeps the learner's lines in order.
	pr, pw := io.Pipe()
	cmd.Stdout, cmd.Stderr = pw, pw
	p := &proc{cmd: cmd, stdin: stdin, ready: make(chan struct{}), done: make(chan struct{})}
	if err := cmd.Start(); err != nil {
		return err
	}
	s.procs[i] = p
	read := make(chan struct{})
	go func() {
		defer close(read)
		s.read(i, p, pr)
	}()
	go func() {
		err := cmd.Wait()
		pw.Close()
		<-read
		s.mu.Lock()
		if err != nil && !p.killed {
			s.crashed++
			fmt.Fprintf(s.out, "   [%d] ended with an error: %v\n", i, err)
		}
		s.mu.Unlock()
		close(p.done)
	}()
	return nil
}

func (s *service) read(i int, p *proc, out io.Reader) {
	var once sync.Once
	lines := bufio.NewReader(out)
	for {
		line, err := lines.ReadString('\n')
		text := strings.TrimRight(line, "\r\n")
		switch rest, isAnswer := strings.CutPrefix(text, answerPrefix); {
		case text == readyLine:
			once.Do(func() { close(p.ready) })
		case isAnswer:
			id, status, _ := strings.Cut(rest, " ")
			status, value, _ := strings.Cut(status, " ")
			s.onAnswer(answer{ID: id, Status: status, Value: value, At: time.Now()})
		case strings.HasPrefix(text, mailPrefix):
			if s.onMail != nil {
				s.onMail(strings.TrimPrefix(text, mailPrefix))
			}
		case text != "":
			fmt.Fprintf(s.out, "   [%d] %s\n", i, text)
		}
		if err != nil {
			return
		}
	}
}

func (p *proc) over() bool {
	select {
	case <-p.done:
		return true
	default:
		return false
	}
}

func (s *service) proc(i int) (*proc, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.procs[i]
	if p == nil || p.over() {
		return nil, fmt.Errorf("instance %d is not running", i)
	}
	return p, nil
}

// WaitReady waits until instance i reads requests, so that the clock and the
// chaos start with the traffic and not while a JVM starts.
func (s *service) WaitReady(ctx context.Context, i int, timeout time.Duration) error {
	p, err := s.proc(i)
	if err != nil {
		return err
	}
	select {
	case <-p.ready:
		return nil
	case <-p.done:
		return errors.New("the program ended before it read a request")
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(timeout):
		return fmt.Errorf("the program did not start reading requests within %s", timeout)
	}
}

// Send writes one request line to instance i.
func (s *service) Send(i int, line []byte) error {
	p, err := s.proc(i)
	if err != nil {
		return err
	}
	_, err = p.stdin.Write(append(line, '\n'))
	return err
}

// Kill crashes instance i.
func (s *service) Kill(i int) error {
	p, err := s.proc(i)
	if err != nil {
		return err
	}
	s.mu.Lock()
	p.killed = true
	s.mu.Unlock()
	return p.cmd.Process.Signal(syscall.SIGKILL)
}

// Finish ends the traffic: it closes every instance's standard input and
// waits for the programs to end. It reports whether all of them ended
// cleanly within timeout; the others are killed.
func (s *service) Finish(timeout time.Duration) bool {
	s.mu.Lock()
	var running []*proc
	for _, p := range s.procs {
		if !p.over() {
			running = append(running, p)
		}
	}
	s.mu.Unlock()
	for _, p := range running {
		p.stdin.Close()
	}
	deadline := time.After(timeout)
	clean := true
	for _, p := range running {
		select {
		case <-p.done:
			continue
		case <-deadline:
		}
		clean = false
		_ = p.cmd.Process.Kill()
		<-p.done
		deadline = time.After(0) // no more waiting for the others
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return clean && s.crashed == 0
}
