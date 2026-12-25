package quest

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/writeconcern"
)

func init() { runKinds["pool"] = func() RunSpec { return &poolRun{} } }

// poolRun plays L21's evening: everybody opens the friend list at the same
// moment, every read takes a while, and the server takes a limited number of
// connections. SLIs:
//
//	peak_connections     the most connections the server had at once
//	new_connections      how many were opened during the run
//	error_answers        requests that were answered with an error
//	unanswered_requests  requests without an answer when the time was up
//
// How long a read takes is set with a fail point, so that the arithmetic is
// the same on every machine.
type poolRun struct {
	Program   string   `yaml:"program"`
	Instances int      `yaml:"instances"`
	Requests  int      `yaml:"requests"`
	Rate      float64  `yaml:"rate"`
	ReadMS    int      `yaml:"read_ms"`
	Limit     int      `yaml:"max_connections"`
	Timeout   Duration `yaml:"timeout"`
}

func (p *poolRun) Files() []string { return []string{p.Program} }

func (p *poolRun) Facts() []string {
	return []string{
		fmt.Sprintf("%s requests at once, for %d instances of your program", thousands(int64(p.Requests)), p.Instances),
		fmt.Sprintf("a read takes %d ms tonight", p.ReadMS),
		fmt.Sprintf("the server takes %d connections, and about 25 of them are not yours", p.Limit),
		"all answers within " + p.Timeout.String(),
	}
}

func (p *poolRun) Validate(*Quest) error {
	if p.Instances <= 0 || p.Requests <= 0 || p.Rate <= 0 || p.ReadMS <= 0 || p.Limit <= 0 || p.Timeout.Duration <= 0 {
		return errors.New("a pool run needs instances, requests, rate, read_ms, max_connections, and timeout")
	}
	return needProgram(p.Program)
}

type connections struct {
	Current  int64 `bson:"current"`
	Created  int64 `bson:"totalCreated"`
	Rejected int64 `bson:"rejected"`
}

func (f *fleet) connections(ctx context.Context, n int) (connections, error) {
	var out struct {
		Connections connections `bson:"connections"`
	}
	err := f.direct[n].Database("admin").RunCommand(ctx, bson.D{{Key: "serverStatus", Value: 1}, {Key: "metrics", Value: 0}, {Key: "wiredTiger", Value: 0}, {Key: "tcmalloc", Value: 0}}).Decode(&out)
	return out.Connections, err
}

func (p *poolRun) Play(ctx context.Context, r *Runner, _ *Quest, dir string) (map[string]float64, error) {
	bin, ok := r.build(ctx, p.Program)
	if !ok {
		return nil, nil
	}
	f, err := r.Cluster.Fleet()
	if err != nil {
		return nil, err
	}
	defer f.Close(context.WithoutCancel(ctx))
	r.printf("🧹 Setting up a server that takes %d connections\n", p.Limit)
	if _, err := f.sh(ctx, fmt.Sprintf("NET='maxIncomingConnections: %d' PARAMETERS='enableTestCommands: true' machine new 9.0", p.Limit)); err != nil {
		return nil, err
	}
	primary, _, err := f.settled(ctx, 20*time.Second)
	if err != nil {
		return nil, err
	}
	server := f.direct[primary]
	friends := server.Database("studio").Collection("friends", options.Collection().SetWriteConcern(writeconcern.Majority()))
	docs := make([]any, 1000)
	for i := range docs {
		docs[i] = bson.D{{Key: "_id", Value: playerID(i)}, {Key: "friends", Value: bson.A{playerID(i + 1), playerID(i + 2)}}}
	}
	if _, err := friends.InsertMany(ctx, docs); err != nil {
		return nil, err
	}
	if err := server.Database("admin").RunCommand(ctx, bson.D{{Key: "configureFailPoint", Value: "failCommand"}, {Key: "mode", Value: "alwaysOn"}, {Key: "data", Value: bson.D{
		{Key: "failCommands", Value: bson.A{"find"}}, {Key: "blockConnection", Value: true}, {Key: "blockTimeMS", Value: p.ReadMS}}}}).Err(); err != nil {
		return nil, err
	}

	c, err := newClients(dir, p.Rate, p.Timeout.Duration, p.Timeout.Duration)
	if err != nil {
		return nil, err
	}
	for i := range p.Requests {
		if err := c.Add(fmt.Sprintf("list-%06d", i), map[string]any{"playerId": playerID(i % 1000)}, false); err != nil {
			return nil, err
		}
	}
	before, err := f.connections(ctx, primary)
	if err != nil {
		return nil, err
	}
	// Watch the server from now on: the programs connect when they start.
	peak := before.Current
	wctx, stop := context.WithCancel(ctx)
	watched := make(chan struct{})
	go func() {
		defer close(watched)
		for wctx.Err() == nil {
			if now, err := f.connections(wctx, primary); err == nil {
				peak = max(peak, now.Current)
			}
			time.Sleep(20 * time.Millisecond)
		}
	}()
	r.printf("🎮 20:00, and everybody opens the friend list: %d requests for %d instances\n", p.Requests, p.Instances)
	svc := newService(bin, r.Out, c.answered, "-uri", f.membersURI())
	open, clean := p.Requests, false
	if ok, err = r.startAll(ctx, svc, p.Instances); err == nil && ok {
		open = c.Play(ctx, svc, p.Instances)
		clean = svc.Finish(15 * time.Second)
	}
	stop()
	<-watched
	if err != nil {
		return nil, err
	}
	after, err := f.connections(ctx, primary)
	if err != nil {
		return nil, err
	}
	sli := map[string]float64{
		"completed":           0,
		"peak_connections":    float64(peak),
		"new_connections":     float64(after.Created - before.Created),
		"error_answers":       float64(c.Errors()),
		"unanswered_requests": float64(open),
	}
	if clean {
		sli["completed"] = 1
	}
	r.printf("\n   connections before %d, at most %d · opened %d · refused by the server %d\n", before.Current, peak, after.Created-before.Created, after.Rejected-before.Rejected)
	return sli, nil
}
