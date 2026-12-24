package quest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readconcern"
	"go.mongodb.org/mongo-driver/v2/mongo/writeconcern"
)

func init() { runKinds["trades"] = func() RunSpec { return &tradesRun{} } }

// tradesRun plays L8: players pay each other in gems, some of them all the
// time. SLIs:
//
//	gems_changed         gems that appeared or vanished, over all wallets
//	wrong_balances       wallets that differ from the confirmed trades
//	negative_balances    wallets below zero
//	changed_answers      trades with two different answers
//	duplicate_mails      mails beyond the first about a trade
//	error_answers        answers "error"
//	unanswered_requests  requests without an answer at the end
type tradesRun struct {
	Program   string   `yaml:"program"`
	Instances int      `yaml:"instances"`
	Players   int      `yaml:"players"`
	Gems      int64    `yaml:"gems"` // that each player starts with
	Trades    int      `yaml:"trades"`
	Rate      float64  `yaml:"rate"`
	Seed      int64    `yaml:"seed"`
	Timeout   Duration `yaml:"timeout"`
	AskAgain  Duration `yaml:"ask_again"`
	// UnheardRatio is the share of trades whose first answer gets lost, so
	// that the game server asks again.
	UnheardRatio float64 `yaml:"unheard_ratio"`
}

func (t *tradesRun) Files() []string { return []string{t.Program} }

func (t *tradesRun) Facts() []string {
	return []string{
		fmt.Sprintf("%s trades at %s/s between %s players with %d gems each", thousands(int64(t.Trades)), thousands(int64(t.Rate)), thousands(int64(t.Players)), t.Gems),
		"a third of them with one of three traders",
		percent(t.UnheardRatio) + " asked again although you answered",
		fmt.Sprintf("%d instances of your program", t.Instances),
	}
}

func (t *tradesRun) Validate(*Quest) error {
	if t.Instances < 1 || t.Players < 10 || t.Gems <= 0 || t.Trades <= 0 || t.Rate <= 0 || t.Timeout.Duration <= 0 || t.AskAgain.Duration <= 0 {
		return errors.New("a trades run needs instances, players, gems, trades, rate, timeout, and ask_again")
	}
	return needProgram(t.Program)
}

type trade struct {
	from, to string
	gems     int64
}

func (t *tradesRun) Play(ctx context.Context, r *Runner, q *Quest, dir string) (map[string]float64, error) {
	bin, ok := r.build(ctx, t.Program)
	if !ok {
		return nil, nil
	}
	client, err := r.Cluster.Client()
	if err != nil {
		return nil, err
	}
	db := client.Database("studio")
	wallets := db.Collection("wallets", options.Collection().SetReadConcern(readconcern.Majority()).SetWriteConcern(writeconcern.Majority()))
	r.printf("🧹 Giving %d players %d gems each in studio.wallets, and dropping studio.trades\n", t.Players, t.Gems)
	if err := fillWallets(ctx, wallets, t.Players, bson.E{Key: "gems", Value: t.Gems}); err != nil {
		return nil, err
	}
	if err := db.Collection("trades").Drop(ctx); err != nil {
		return nil, err
	}
	// A program that crashes leaves its transactions open on the server, and
	// they keep the wallets they have changed. By default the server clears
	// them up only after 60 seconds, longer than a player waits.
	const lifetime = "transactionLifetimeLimitSeconds"
	if err := r.Cluster.SetParameter(ctx, lifetime, 5); err != nil {
		return nil, err
	}
	defer func() { _ = r.Cluster.SetParameter(context.WithoutCancel(ctx), lifetime, 60) }()
	c, err := newClients(dir, t.Rate, t.Timeout.Duration, t.AskAgain.Duration)
	if err != nil {
		return nil, err
	}
	rng := rand.New(rand.NewSource(t.Seed))
	trades := map[string]trade{}
	for i := range t.Trades {
		p := rng.Perm(t.Players)[:2]
		if i%3 == 0 { // one of the three traders whom everybody visits
			p[i/3%2] = i / 3 % 3
			if p[0] == p[1] {
				p[0] = 3
			}
		}
		id := fmt.Sprintf("trade-%x-%05d", t.Seed, i)
		tr := trade{playerID(p[0]), playerID(p[1]), 1 + rng.Int63n(t.Gems/2)}
		trades[id] = tr
		if err := c.Add(id, map[string]any{"tradeId": id, "from": tr.from, "to": tr.to, "gems": tr.gems}, rng.Float64() < t.UnheardRatio); err != nil {
			return nil, err
		}
	}
	r.printf("🎮 Running: %d trades at %.0f/s (time limit %s)\n", t.Trades, t.Rate, t.Timeout.Duration)
	open, clean, err := r.serve(ctx, q, bin, t.Instances, c)
	if err != nil {
		return nil, err
	}

	r.printf("⚖️  Grading: comparing every wallet with the confirmed trades\n")
	cur, err := wallets.Find(ctx, bson.D{})
	if err != nil {
		return nil, err
	}
	var docs []struct {
		ID   string `bson:"_id"`
		Gems int64  `bson:"gems"`
	}
	if err := cur.All(ctx, &docs); err != nil {
		return nil, err
	}
	got := map[string]int64{}
	for _, d := range docs {
		got[d.ID] = d.Gems
	}
	sli, sample := t.grade(c, trades, got)
	sli["unanswered_requests"] = float64(open)
	sli["error_answers"] = float64(c.Errors())
	if clean {
		sli["completed"] = 1
	}
	n := c.Answers()
	r.printf("\n   answered ok %d · refused %d · errors on the way %d · mails for %d trades\n", n["ok"], n["refused"], c.Errors(), len(c.Mails))
	if sample != "" {
		r.printf("   for example: %s\n", sample)
	}
	return sli, nil
}

func (t *tradesRun) grade(c *clients, trades map[string]trade, got map[string]int64) (map[string]float64, string) {
	want := map[string]int64{}
	for i := range t.Players {
		want[playerID(i)] = t.Gems
	}
	sli := map[string]float64{"completed": 0, "wrong_balances": 0, "negative_balances": 0, "changed_answers": 0, "duplicate_mails": 0}
	for id, r := range c.reqs {
		if tr := trades[id]; r.Answer == "ok" {
			want[tr.from] -= tr.gems
			want[tr.to] += tr.gems
		}
		if r.Changed > 0 {
			sli["changed_answers"]++
		}
		sli["duplicate_mails"] += float64(max(0, c.Mails[id]-1))
	}
	var total int64
	sample := ""
	for id, gems := range want {
		if got[id] != gems {
			sli["wrong_balances"]++
			sample = fmt.Sprintf("%s has %d gems, and should have %d", id, got[id], gems)
		}
	}
	for _, gems := range got {
		total += gems
		if gems < 0 {
			sli["negative_balances"]++
		}
	}
	change := total - int64(t.Players)*t.Gems
	sli["gems_changed"] = float64(max(change, -change))
	return sli, sample
}

// fillWallets starts c over with one wallet per player.
func fillWallets(ctx context.Context, c *mongo.Collection, players int, balance bson.E) error {
	if err := c.Drop(ctx); err != nil {
		return err
	}
	docs := make([]any, players)
	for i := range docs {
		docs[i] = bson.D{{Key: "_id", Value: playerID(i)}, balance}
	}
	_, err := c.InsertMany(ctx, docs)
	return err
}

// jsonValue unpacks the value of an answer, nil if it has none.
func jsonValue(s string) json.RawMessage {
	var v struct {
		Value json.RawMessage `json:"value"`
	}
	if json.Unmarshal([]byte(s), &v) != nil {
		return nil
	}
	return v.Value
}
