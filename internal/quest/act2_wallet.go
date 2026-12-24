package quest

import (
	"context"
	"errors"
	"fmt"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func init() { runKinds["wallet"] = func() RunSpec { return &walletRun{} } }

// walletRun plays L7: a player earns gold, and right after the confirmation
// the game shows the balance. Whatever the service answers to "earn" comes
// back with the next request for the balance, as "after". SLIs:
//
//	stale_reads          balances without gold that was confirmed before
//	primary_read_share   share of the reads that the primary served
//	unanswered_requests  requests without an answer at the end
type walletRun struct {
	Program string `yaml:"program"`
	Players int    `yaml:"players"`
	// Rounds is how often each player earns gold and looks at the balance.
	Rounds  int      `yaml:"rounds"`
	Rate    float64  `yaml:"rate"`
	Timeout Duration `yaml:"timeout"`
}

func (w *walletRun) Files() []string { return []string{w.Program} }

func (w *walletRun) Facts() []string {
	return []string{fmt.Sprintf("%s players, %d times each: earn gold, then look at the balance", thousands(int64(w.Players)), w.Rounds)}
}

func (w *walletRun) Validate(*Quest) error {
	if w.Players <= 0 || w.Rounds <= 0 || w.Rate <= 0 || w.Timeout.Duration <= 0 {
		return errors.New("a wallet run needs players, rounds, rate, and timeout")
	}
	return needProgram(w.Program)
}

// chain is one player's requests from round on, with gold earned so far.
func (w *walletRun) chain(player string, round int, gold float64, stale func(player, got string, want float64)) *followUp {
	if round == w.Rounds {
		return nil
	}
	gold += float64(round + 1)
	return &followUp{
		ID:   fmt.Sprintf("earn-%s-%d", player, round),
		Body: map[string]any{"op": "earn", "playerId": player, "gold": round + 1},
		Then: func(value string) *followUp {
			body := map[string]any{"op": "balance", "playerId": player}
			if after := jsonValue(value); after != nil {
				body["after"] = after
			}
			return &followUp{ID: fmt.Sprintf("balance-%s-%d", player, round), Body: body, Then: func(value string) *followUp {
				if !sameValue(value, gold) {
					stale(player, value, gold)
				}
				return w.chain(player, round+1, gold, stale)
			}}
		},
	}
}

func (w *walletRun) Play(ctx context.Context, r *Runner, q *Quest, dir string) (map[string]float64, error) {
	bin, ok := r.build(ctx, w.Program)
	if !ok {
		return nil, nil
	}
	client, err := r.Cluster.Client()
	if err != nil {
		return nil, err
	}
	r.printf("🧹 Giving %d players an empty wallet in studio.wallets\n", w.Players)
	if err := fillWallets(ctx, client.Database("studio").Collection("wallets"), w.Players, bson.E{Key: "gold", Value: int64(0)}); err != nil {
		return nil, err
	}
	c, err := newClients(dir, w.Rate, w.Timeout.Duration, w.Timeout.Duration)
	if err != nil {
		return nil, err
	}
	staleReads, sample := 0, ""
	for i := range w.Players {
		// answered calls this under the clients' lock.
		if err := c.AddChain(*w.chain(playerID(i), 0, 0, func(player, got string, want float64) {
			staleReads++
			sample = fmt.Sprintf("%s had %v gold, and was shown %.60s", player, want, got)
		})); err != nil {
			return nil, err
		}
	}
	before, err := r.Cluster.Reads(ctx, "studio.wallets")
	if err != nil {
		return nil, err
	}
	primary, err := r.Cluster.Primary(ctx, -1)
	if err != nil {
		return nil, err
	}
	r.printf("🎮 Running (time limit %s)\n", w.Timeout.Duration)
	open, clean, err := r.serve(ctx, q, bin, 1, c)
	if err != nil {
		return nil, err
	}
	after, err := r.Cluster.Reads(ctx, "studio.wallets")
	if err != nil {
		return nil, err
	}
	var all int64
	for i := range members {
		all += after[i] - before[i]
	}
	sli := map[string]float64{"completed": 0, "stale_reads": float64(staleReads), "unanswered_requests": float64(open), "primary_read_share": 1}
	if clean {
		sli["completed"] = 1
	}
	if all > 0 {
		sli["primary_read_share"] = float64(after[primary]-before[primary]) / float64(all)
	}
	r.printf("⚖️  %d requests answered, %d reads on the server, by member: %d, %d, %d (primary: member %d)\n",
		c.Answers()["ok"], all, after[0]-before[0], after[1]-before[1], after[2]-before[2], primary)
	if sample != "" {
		r.printf("   for example: %s\n", sample)
	}
	return sli, nil
}
