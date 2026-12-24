package quest

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"strings"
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

var shopItems = []struct {
	id    string
	price int64
}{{"gem_100", 1200}, {"gem_550", 5900}, {"battle_pass", 9900}, {"skin_dragon", 15000}}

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

	c, err := newClients(dir, p.Rate, p.Timeout.Duration, p.AskAgain.Duration)
	if err != nil {
		return nil, err
	}
	if err := p.sell(c); err != nil {
		return nil, err
	}
	r.printf("🎮 Running: %d payments at %.0f/s (time limit %s)\n", p.Payments, p.Rate, p.Timeout.Duration)
	open, clean, err := r.serve(ctx, q, bin, 1, c)
	if err != nil {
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
	g := gradePayments(c, stored)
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

// sell queues the payments.
func (p *paymentsRun) sell(c *clients) error {
	rng := rand.New(rand.NewSource(p.Seed))
	for i := range p.Payments {
		item := shopItems[rng.Intn(len(shopItems))]
		id := fmt.Sprintf("pay-%x-%06d", p.Seed, i)
		if err := c.Add(id, map[string]any{
			"paymentId": id,
			"playerId":  fmt.Sprintf("p%07d", rng.Intn(10000)),
			"itemId":    item.id,
			"amount":    item.price,
		}, rng.Float64() < p.UnheardRatio); err != nil {
			return err
		}
	}
	return nil
}

type paymentsGrade struct {
	ok         int
	lost       []string
	duplicates int
}

// gradePayments compares the answers with the payment IDs of the stored
// documents. A payment without an ok may be stored or not: neither is a loss.
func gradePayments(c *clients, stored []string) paymentsGrade {
	count := map[string]int{}
	for _, id := range stored {
		count[id]++
	}
	var g paymentsGrade
	for id, r := range c.reqs {
		if r.Answer == "ok" {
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
