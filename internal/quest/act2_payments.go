package quest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readconcern"
	"go.mongodb.org/mongo-driver/v2/mongo/writeconcern"
)

func init() { runKinds["payments"] = func() RunSpec { return &paymentsRun{} } }

// paymentsRun plays the game servers of L6: they hand payments to the
// learner's service and ask again, with the same payment ID, until the
// service says that a payment is stored. SLIs:
//
//	lost_payments       answered ok, but not in studio.payments
//	duplicate_payments  extra documents for a payment that is already there
//	unpaid_payments     never answered ok, however often the servers asked
type paymentsRun struct {
	Program  string   `yaml:"program"`
	Payments int      `yaml:"payments"`
	Rate     float64  `yaml:"rate"`
	Seed     int64    `yaml:"seed"`
	Timeout  Duration `yaml:"timeout"`
	// AskAgain is how long a game server waits for an answer before it sends
	// the payment again.
	AskAgain Duration `yaml:"ask_again"`
	// UnheardRatio is the share of payments whose ok never reaches the game
	// server, so that it sends a payment again that is already stored.
	UnheardRatio float64 `yaml:"unheard_ratio"`
}

func (p *paymentsRun) Files() []string { return []string{p.Program} }

func (p *paymentsRun) Facts() []string {
	return []string{
		fmt.Sprintf("%s payments at %s/s", thousands(int64(p.Payments)), thousands(int64(p.Rate))),
		fmt.Sprintf("sent again after an error, or after %s without an answer", p.AskAgain.Duration),
		percent(p.UnheardRatio) + " sent again although you answered ok",
	}
}

func (p *paymentsRun) Validate(*Quest) error {
	if p.Payments <= 0 || p.Rate <= 0 || p.Timeout.Duration <= 0 || p.AskAgain.Duration <= 0 {
		return errors.New("a payments run needs payments, rate, timeout, and ask_again")
	}
	return needProgram(p.Program)
}

type payment struct {
	ID       string `json:"paymentId"`
	PlayerID string `json:"playerId"`
	ItemID   string `json:"itemId"`
	Amount   int64  `json:"amount"`
}

var shopItems = []struct {
	id    string
	price int64
}{{"gem_100", 1200}, {"gem_550", 5900}, {"battle_pass", 9900}, {"skin_dragon", 15000}}

// till is the ledger: what each payment was answered, and when to ask again.
type till struct {
	mu    sync.Mutex
	state map[string]*asked
	log   *json.Encoder
}

type asked struct {
	line  []byte
	times int
	next  time.Time
	ok    bool
	// unheard: the game server misses the first ok and asks once more.
	unheard bool
}

func (t *till) answered(a answer) {
	t.mu.Lock()
	defer t.mu.Unlock()
	s := t.state[a.ID]
	if s == nil {
		return // not one of ours
	}
	_ = t.log.Encode(map[string]any{"at": a.At, "payment": a.ID, "answer": a.Status})
	if a.Status != "ok" {
		s.next = a.At.Add(200 * time.Millisecond)
		return
	}
	if s.ok {
		s.unheard = false
	}
	s.ok = true
	if s.unheard {
		s.next = a.At.Add(100 * time.Millisecond)
	}
}

// due returns the payments to ask about again now, and how many are open.
func (t *till) due(now time.Time, wait time.Duration) (lines [][]byte, open int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, s := range t.state {
		if s.ok && !s.unheard {
			continue
		}
		open++
		if now.After(s.next) {
			s.times++
			s.next = now.Add(wait)
			lines = append(lines, s.line)
		}
	}
	return lines, open
}

func (p *paymentsRun) Play(ctx context.Context, r *Runner, q *Quest, dir string) (map[string]float64, error) {
	bin, ok := r.build(ctx, p.Program)
	if !ok {
		return nil, nil
	}
	client, err := r.Cluster.Client()
	if err != nil {
		return nil, err
	}
	coll := client.Database("studio").Collection("payments", options.Collection().
		SetReadConcern(readconcern.Majority()).SetWriteConcern(writeconcern.Majority()))
	r.printf("🧹 Emptying studio.payments\n")
	if err := coll.Drop(ctx); err != nil {
		return nil, err
	}

	f, err := os.Create(filepath.Join(dir, "ledger.jsonl"))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	t := &till{state: map[string]*asked{}, log: json.NewEncoder(f)}
	svc := newService(bin, r.Out, t.answered, "-uri", URI)
	if err := svc.Start(0); err != nil {
		return nil, err
	}
	if err := svc.WaitReady(ctx, 0, 30*time.Second); err != nil {
		svc.Finish(0)
		r.printf("⚠️  %v\n", err)
		return map[string]float64{"completed": 0}, nil
	}

	r.printf("🎮 Running: %d payments at %.0f/s (time limit %s)\n", p.Payments, p.Rate, p.Timeout.Duration)
	waitChaos := r.startChaos(ctx, q.Chaos, svc)
	// A program that stopped reading would block the game servers for good.
	stuck := time.AfterFunc(p.Timeout.Duration+10*time.Second, func() { _ = svc.Kill(0) })
	open := p.sell(ctx, svc, t)
	stuck.Stop()
	clean := svc.Finish(15 * time.Second)
	waitChaos()

	r.printf("🩺 Waiting for the replica set to recover\n")
	if err := r.Cluster.WaitHealthy(ctx, 2*time.Minute); err != nil {
		return nil, err
	}
	r.printf("⚖️  Grading: comparing every answer with studio.payments\n")
	gctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	cur, err := coll.Find(gctx, bson.D{}, options.Find().SetProjection(bson.D{{Key: "paymentId", Value: 1}}))
	if err != nil {
		return nil, err
	}
	var docs []struct {
		ID        any    `bson:"_id"`
		PaymentID string `bson:"paymentId"`
	}
	if err := cur.All(gctx, &docs); err != nil {
		return nil, err
	}
	stored := make([]string, len(docs))
	for i, d := range docs {
		stored[i] = d.PaymentID
		// A program that uses the payment ID as _id need not store it twice.
		if id, ok := d.ID.(string); ok && d.PaymentID == "" {
			stored[i] = id
		}
	}
	g := t.grade(stored)
	r.printf("\n   answered ok %d · documents %d · lost %d · duplicates %d · never answered ok %d\n",
		g.ok, len(stored), len(g.lost), g.duplicates, open)
	if n := len(g.lost); n > 0 {
		r.printf("   lost, e.g.: %s\n", strings.Join(g.lost[:min(n, 5)], ", "))
	}
	sli := map[string]float64{
		"completed":          0,
		"lost_payments":      float64(len(g.lost)),
		"duplicate_payments": float64(g.duplicates),
		"unpaid_payments":    float64(open),
	}
	if clean {
		sli["completed"] = 1
	}
	return sli, nil
}

// sell sends payments at the run's rate and asks again about unanswered
// ones, until all are answered ok or the time is up. It returns how many
// are still open.
func (p *paymentsRun) sell(ctx context.Context, svc *service, t *till) int {
	rng := rand.New(rand.NewSource(p.Seed))
	start := time.Now()
	deadline := start.Add(p.Timeout.Duration)
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	made := 0
	for {
		now := time.Now()
		for made < p.Payments && float64(made) < p.Rate*now.Sub(start).Seconds() {
			item := shopItems[rng.Intn(len(shopItems))]
			pay := payment{
				ID:       fmt.Sprintf("pay-%x-%06d", p.Seed, made),
				PlayerID: fmt.Sprintf("p%07d", rng.Intn(10000)),
				ItemID:   item.id, Amount: item.price,
			}
			b, _ := json.Marshal(struct {
				ID string `json:"id"`
				payment
			}{pay.ID, pay})
			t.mu.Lock()
			t.state[pay.ID] = &asked{line: b, unheard: rng.Float64() < p.UnheardRatio}
			t.mu.Unlock()
			made++
		}
		lines, open := t.due(now, p.AskAgain.Duration)
		if made == p.Payments && open == 0 {
			return 0
		}
		if now.After(deadline) || ctx.Err() != nil {
			return open + p.Payments - made
		}
		for _, l := range lines {
			if svc.Send(0, l) != nil {
				return open + p.Payments - made // the program is gone
			}
		}
		<-tick.C
	}
}

type paymentsGrade struct {
	ok         int
	lost       []string
	duplicates int
}

// grade compares the answers with the payment IDs of the stored documents.
// A payment without an ok may be stored or not: neither is a loss.
func (t *till) grade(stored []string) paymentsGrade {
	t.mu.Lock()
	defer t.mu.Unlock()
	count := map[string]int{}
	for _, id := range stored {
		count[id]++
	}
	var g paymentsGrade
	for id, s := range t.state {
		if s.ok {
			g.ok++
			if count[id] == 0 {
				g.lost = append(g.lost, id)
			}
		}
		if n := count[id]; n > 1 {
			g.duplicates += n - 1
		}
	}
	return g
}
