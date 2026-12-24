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
	cmd := command(ctx, fmt.Sprintf(`cat >/tmp/script.js && exec mongosh --quiet "%s" /tmp/script.js`, uri))
	cmd.Stdin, cmd.Stdout, cmd.Stderr = bytes.NewReader(source), out, out
	err = cmd.Run()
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
