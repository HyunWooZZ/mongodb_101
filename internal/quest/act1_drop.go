package quest

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readconcern"
	"go.mongodb.org/mongo-driver/v2/mongo/writeconcern"
)

func init() { runKinds["drop"] = func() RunSpec { return &dropRun{} } }

// dropRun plays L2's sale of a limited item: more players than items, all at
// once, one item each. The document in studio.drops says who got one. SLIs:
//
//	oversold_items         buyers beyond the stock
//	double_served_players  players who are listed more than once
//	broken_promises        answers that the document contradicts
//	unsold_items           items left although players were sent away
//	unanswered_requests    requests without an answer at the end
type dropRun struct {
	Program   string   `yaml:"program"`
	Instances int      `yaml:"instances"`
	Stock     int      `yaml:"stock"`
	Players   int      `yaml:"players"`
	Rate      float64  `yaml:"rate"`
	Timeout   Duration `yaml:"timeout"`
	AskAgain  Duration `yaml:"ask_again"`
	// AskTwiceEvery makes every n-th player miss the first answer and ask
	// again.
	AskTwiceEvery int `yaml:"ask_twice_every"`
}

const dropID = "dragon-skin"

func (d *dropRun) Files() []string { return []string{d.Program} }

func (d *dropRun) Facts() []string {
	f := []string{
		fmt.Sprintf("%s players want one of %s items, %s requests/s", thousands(int64(d.Players)), thousands(int64(d.Stock)), thousands(int64(d.Rate))),
		fmt.Sprintf("every %dth player asks twice", d.AskTwiceEvery),
	}
	if d.Instances > 1 {
		f = append(f, fmt.Sprintf("%d instances of your program", d.Instances))
	}
	return f
}

func (d *dropRun) Validate(*Quest) error {
	if d.Instances < 1 || d.Stock <= 0 || d.Players <= d.Stock || d.Rate <= 0 || d.Timeout.Duration <= 0 || d.AskAgain.Duration <= 0 || d.AskTwiceEvery < 2 {
		return errors.New("a drop run needs instances, stock, more players than stock, rate, timeout, ask_again, and ask_twice_every")
	}
	return needProgram(d.Program)
}

func (d *dropRun) Play(ctx context.Context, r *Runner, q *Quest, dir string) (map[string]float64, error) {
	bin, ok := r.build(ctx, d.Program)
	if !ok {
		return nil, nil
	}
	client, err := r.Cluster.Client()
	if err != nil {
		return nil, err
	}
	drops := client.Database("studio").Collection("drops", options.Collection().
		SetReadConcern(readconcern.Majority()).SetWriteConcern(writeconcern.Majority()))
	r.printf("🧹 Putting %d items on sale in studio.drops\n", d.Stock)
	if err := drops.Drop(ctx); err != nil {
		return nil, err
	}
	if _, err := drops.InsertOne(ctx, bson.D{{Key: "_id", Value: dropID}, {Key: "stock", Value: int32(d.Stock)}, {Key: "buyers", Value: bson.A{}}}); err != nil {
		return nil, err
	}

	c, err := newClients(dir, d.Rate, d.Timeout.Duration, d.AskAgain.Duration)
	if err != nil {
		return nil, err
	}
	// The first ones ask twice before the crowd arrives, while there is plenty
	// left. In the crowd all items can be gone before anybody has asked again,
	// and a program that gives them two would pass now and then.
	c.Early = 10
	for i := range d.Players {
		id := playerID(i)
		if err := c.Add(id, map[string]any{"dropId": dropID, "playerId": id}, i < c.Early || i%d.AskTwiceEvery == 0); err != nil {
			return nil, err
		}
	}
	r.printf("🎮 The sale starts: %d players at %.0f/s (time limit %s)\n", d.Players, d.Rate, d.Timeout.Duration)
	open, clean, err := r.serve(ctx, q, bin, d.Instances, c)
	if err != nil {
		return nil, err
	}

	r.printf("⚖️  Grading: comparing every answer with the drop's document\n")
	gctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	var doc struct {
		Buyers []string `bson:"buyers"`
	}
	if err := drops.FindOne(gctx, bson.D{{Key: "_id", Value: dropID}}).Decode(&doc); err != nil {
		r.printf("⚠️  studio.drops no longer has a readable document %q: %v\n", dropID, err)
		return map[string]float64{"completed": 0}, nil
	}
	sli := gradeDrop(c, d.Stock, doc.Buyers)
	sli["unanswered_requests"] = float64(open)
	sli["completed"] = 0
	if clean {
		sli["completed"] = 1
	}
	n := c.Answers()
	r.printf("\n   answered ok %d · refused %d · buyers in the document %d of %d items\n", n["ok"], n["refused"], len(doc.Buyers), d.Stock)
	return sli, nil
}

func playerID(i int) string { return fmt.Sprintf("p%07d", i) }

// gradeDrop compares the answers, by player, with the buyers in the document.
func gradeDrop(c *clients, stock int, buyers []string) map[string]float64 {
	slices.Sort(buyers)
	unique := slices.Compact(slices.Clone(buyers))
	broken, refused := 0, 0
	for player, r := range c.reqs {
		_, has := slices.BinarySearch(unique, player)
		if r.Answer == "ok" && !has || r.Answer == "refused" && has || r.Changed > 0 {
			broken++
		}
		if r.Answer == "refused" {
			refused++
		}
	}
	return map[string]float64{
		"oversold_items":        float64(max(0, len(buyers)-stock)),
		"double_served_players": float64(len(buyers) - len(unique)),
		"broken_promises":       float64(broken),
		// Items are only missing from the sale if somebody wanted them.
		"unsold_items": float64(min(refused, max(0, stock-len(buyers)))),
	}
}
