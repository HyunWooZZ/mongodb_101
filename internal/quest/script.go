package quest

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// needScript is the check every kind with a mongosh script shares.
func needScript(path string) error {
	if !strings.HasPrefix(path, "levels/") || filepath.Ext(path) != ".js" {
		return errors.New("script must be a .js file under levels/")
	}
	return nil
}

// script runs a learner's mongosh script against the replica set's database
// studio. ok is false when the script fails, which has been reported then.
func (r *Runner) script(ctx context.Context, path string, timeout time.Duration) (ok bool, err error) {
	return r.scriptAt(ctx, path, timeout, r.Cluster.URI(), func(ctx context.Context, script string) *exec.Cmd {
		return r.Cluster.command(ctx, 0, true, script)
	})
}

// scriptAt runs a script against the database studio at uri. command makes a
// command that runs a shell script, with standard input, where uri works.
func (r *Runner) scriptAt(ctx context.Context, path string, timeout time.Duration, uri string, command func(context.Context, string) *exec.Cmd) (ok bool, err error) {
	b, err := os.ReadFile(filepath.Join(r.Root, path))
	if err != nil {
		return false, err
	}
	r.printf("📜 Running %s\n", path)
	w := &prefixWriter{prefix: "   ", out: r.Out}
	defer w.flush()
	return r.mongosh(ctx, b, w, timeout, uri, command)
}

// mongosh runs source and writes what it prints to out.
func (r *Runner) mongosh(ctx context.Context, source []byte, out io.Writer, timeout time.Duration, uri string, command func(context.Context, string) *exec.Cmd) (ok bool, err error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	// mongosh reads the script from a file, not from standard input: only
	// then does it stop at the first error and say so in its exit status.
	uri = strings.Replace(uri, "/?", "/studio?", 1)
	err = runInside(ctx, fmt.Sprintf(`cat >/tmp/script.js && mongosh --quiet "%s" /tmp/script.js`, uri), source, out, command)
	var exit *exec.ExitError
	switch {
	case ctx.Err() != nil:
		r.printf("⏰ The script did not finish within %s\n", timeout)
		return false, nil
	case errors.As(err, &exit):
		r.printf("⚠️  The script stopped with an error\n")
		return false, nil
	}
	return err == nil, err
}

// runInside runs a shell script in one of the lab's containers, with source
// as its standard input. command makes the command that does so.
//
// When ctx ends, only kubectl (or docker) on this computer dies, and what it
// has started in the container goes on: a learner's script would still write
// while the next quest runs. So the shell leaves its process ID there, which
// is also the ID of its process group, and the whole group is ended.
func runInside(ctx context.Context, script string, source []byte, out io.Writer, command func(context.Context, string) *exec.Cmd) error {
	cmd := command(ctx, fmt.Sprintf("echo $$ >%[1]s; { %[2]s\n}; code=$?; rm -f %[1]s; exit $code", insidePID, script))
	cmd.Stdin, cmd.Stdout, cmd.Stderr = bytes.NewReader(source), out, out
	err := cmd.Run()
	if err != nil {
		// Not only when ctx is over: Ctrl+C reaches kubectl at the same time
		// as quest. A script that ended by itself has nothing left to end.
		ectx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
		defer cancel()
		_ = command(ectx, endInside).Run()
	}
	return err
}

const insidePID = "/tmp/quest-script.pid"

// endInside ends what runInside has started: first politely, so that a
// script can clean up behind itself, and after five seconds by force.
const endInside = `pid=$(cat ` + insidePID + ` 2>/dev/null) || exit 0
kill -TERM -- "-$pid" 2>/dev/null
for _ in $(seq 50); do kill -0 -- "-$pid" 2>/dev/null || break; sleep 0.1; done
kill -KILL -- "-$pid" 2>/dev/null
rm -f ` + insidePID

// prefixWriter prefixes each complete line written to it.
type prefixWriter struct {
	mu     sync.Mutex
	prefix string
	out    io.Writer
	buf    bytes.Buffer
}

func (w *prefixWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.buf.Write(p)
	for {
		line, err := w.buf.ReadBytes('\n')
		if err != nil {
			w.buf.Write(line) // incomplete line: keep for later
			break
		}
		fmt.Fprintf(w.out, "%s%s", w.prefix, line)
	}
	return len(p), nil
}

func (w *prefixWriter) flush() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.buf.Len() > 0 {
		fmt.Fprintf(w.out, "%s%s\n", w.prefix, w.buf.String())
		w.buf.Reset()
	}
}
