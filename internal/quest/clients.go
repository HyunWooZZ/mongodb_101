package quest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// clients play the game servers of a service quest: they send requests at a
// steady rate to the instances of the learner's program, one after the
// other, and send a request again after an error or without an answer. Every
// answer goes into the ledger.
type clients struct {
	Rate float64
	// Timeout is when the clients give up on whatever is still open.
	Timeout time.Duration
	// AskAgain is how long a client waits for an answer.
	AskAgain time.Duration
	// Early is how many of the first requests are over, repetitions
	// included, before the others begin.
	Early int

	// Mails counts the mails the program sent, by ID (studio.Mail).
	Mails map[string]int

	mu    sync.Mutex
	order []string
	reqs  map[string]*request
	log   *json.Encoder
	file  *os.File
}

type request struct {
	line []byte
	// unheard: the client misses the first answer and asks once more.
	unheard bool

	// Answer is the first ok or refused, "" while there is none. Changed
	// counts later answers that contradict it.
	Answer  string
	Value   string // what the first answer carried
	Changed int
	next    time.Time
	sent    bool
	// Errors counts the answers "error".
	Errors int
	// Then makes the client's next request from the value of the first ok
	// answer, or nil. It is sent at once, whatever the rate.
	Then     func(value string) *followUp
	followUp bool
}

// followUp is a request that a client sends because of an answer.
type followUp struct {
	ID   string
	Body map[string]any
	Then func(value string) *followUp
}

func newClients(dir string, rate float64, timeout, askAgain time.Duration) (*clients, error) {
	f, err := os.Create(filepath.Join(dir, "ledger.jsonl"))
	if err != nil {
		return nil, err
	}
	return &clients{Rate: rate, Timeout: timeout, AskAgain: askAgain,
		Mails: map[string]int{}, reqs: map[string]*request{}, log: json.NewEncoder(f), file: f}, nil
}

// Add queues a request. body must be a JSON object without an "id" field.
func (c *clients) Add(id string, body map[string]any, unheard bool) error {
	return c.add(id, body, &request{unheard: unheard})
}

// AddChain queues the first request of a client that goes on asking.
func (c *clients) AddChain(f followUp) error {
	return c.add(f.ID, f.Body, &request{Then: f.Then})
}

func (c *clients) add(id string, body map[string]any, r *request) error {
	line := map[string]any{"id": id}
	for k, v := range body {
		line[k] = v
	}
	b, err := json.Marshal(line)
	if err != nil {
		return err
	}
	if _, dup := c.reqs[id]; dup {
		return fmt.Errorf("request %s exists twice", id)
	}
	r.line = b
	c.order = append(c.order, id)
	c.reqs[id] = r
	return nil
}

// answered takes one answer from the learner's program.
func (c *clients) answered(a answer) {
	c.mu.Lock()
	defer c.mu.Unlock()
	r := c.reqs[a.ID]
	if r == nil {
		return // not one of ours
	}
	_ = c.log.Encode(map[string]any{"at": a.At, "request": a.ID, "answer": a.Status})
	switch {
	case a.Status == "error":
		r.Errors++
		r.next = a.At.Add(200 * time.Millisecond)
	case r.Answer == "":
		r.Answer, r.Value = a.Status, a.Value
		r.next = a.At.Add(100 * time.Millisecond) // for an unheard answer
		if r.Then == nil || a.Status != "ok" {
			return
		}
		if f := r.Then(a.Value); f != nil {
			// IDs are made by quest, so a duplicate is a mistake in quest.
			if err := c.add(f.ID, f.Body, &request{Then: f.Then, followUp: true}); err != nil {
				panic(err)
			}
		}
	default:
		r.unheard = false
		if a.Status != r.Answer {
			r.Changed++
		}
	}
}

func (c *clients) mailed(id string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.Mails[id]++
}

func (r *request) open() bool { return r.Answer == "" || r.unheard }

// due returns the lines to send now, and how many requests are still open.
func (c *clients) due(now time.Time, started int) (lines [][]byte, open int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for i, id := range c.order {
		r := c.reqs[id]
		if !r.open() {
			continue
		}
		open++
		if (i < started || r.followUp) && (!r.sent || now.After(r.next)) {
			r.sent = true
			r.next = now.Add(c.AskAgain)
			lines = append(lines, r.line)
		}
	}
	return lines, open
}

// over reports whether nobody waits for one of the first n requests any more.
func (c *clients) over(n int) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, id := range c.order[:min(n, len(c.order))] {
		if c.reqs[id].open() {
			return false
		}
	}
	return true
}

// Play sends everything to svc's instances 0 to n-1 and returns how many
// requests were still open when the time was up.
func (c *clients) Play(ctx context.Context, svc *service, n int) (open int) {
	defer c.file.Close()
	// A program that stops reading would block the clients for good.
	stuck := time.AfterFunc(c.Timeout+10*time.Second, func() {
		for i := range n {
			_ = svc.Kill(i)
		}
	})
	defer stuck.Stop()
	start := time.Now()
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	turn := 0
	crowd := start // when the requests after the early ones began
	early := c.Early
	for {
		now := time.Now()
		if early > 0 && c.over(early) {
			early, crowd = 0, now
		}
		started := c.Early + int(c.Rate*now.Sub(crowd).Seconds()) + 1
		if early > 0 {
			started = early
		}
		var lines [][]byte
		lines, open = c.due(now, started)
		if open == 0 || now.Sub(start) > c.Timeout || ctx.Err() != nil {
			return open
		}
		for _, l := range lines {
			// The next instance that is alive takes it. If none is, the
			// request stays open and is sent again later.
			for range n {
				turn++
				if svc.Send(turn%n, l) == nil {
					break
				}
			}
		}
		<-tick.C
	}
}

// Errors counts the answers "error" to all requests.
func (c *clients) Errors() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := 0
	for _, r := range c.reqs {
		n += r.Errors
	}
	return n
}

// Answers counts the requests by their first answer.
func (c *clients) Answers() map[string]int {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := map[string]int{}
	for _, r := range c.reqs {
		n[r.Answer]++
	}
	return n
}

// startService starts n instances of the learner's program. ok is false when
// one of them does not begin to read requests, which has been reported then.
func (r *Runner) startService(ctx context.Context, bin string, n int, onAnswer func(answer), onMail func(string), args ...string) (svc *service, ok bool, err error) {
	svc = newService(bin, r.Out, onAnswer, append([]string{"-uri", r.Cluster.URI()}, args...)...)
	svc.onMail = onMail
	if ok, err = r.startAll(ctx, svc, n); !ok {
		return nil, false, err
	}
	return svc, true, nil
}

// startAll starts instances 0 to n-1 of svc and waits until they read
// requests. ok is false when one does not, which has been reported then.
func (r *Runner) startAll(ctx context.Context, svc *service, n int) (ok bool, err error) {
	for i := range n {
		if err := svc.Start(i); err != nil {
			svc.Finish(0)
			return false, err
		}
	}
	for i := range n {
		if err := svc.WaitReady(ctx, i, 30*time.Second); err != nil {
			svc.Finish(0)
			r.printf("⚠️  Instance %d: %v\n", i, err)
			return false, nil
		}
	}
	return true, nil
}

// serve plays the clients and the quest's chaos against n instances of the
// learner's program, and waits until the replica set is whole again. open
// counts the requests that never got an answer; clean reports that every
// instance ended without an error.
func (r *Runner) serve(ctx context.Context, q *Quest, bin string, n int, c *clients) (open int, clean bool, err error) {
	svc, ok, err := r.startService(ctx, bin, n, c.answered, c.mailed)
	if !ok || err != nil {
		c.file.Close()
		return len(c.order), false, err
	}
	waitChaos := r.startChaos(ctx, q.Chaos, svc)
	open = c.Play(ctx, svc, n)
	// Before Finish: chaos may still start an instance that has to be ended.
	unfair := waitChaos()
	clean = svc.Finish(15 * time.Second)
	r.printf("🩺 Waiting for the replica set to recover\n")
	return open, clean, errors.Join(unfair, r.Cluster.WaitHealthy(ctx, 2*time.Minute))
}
