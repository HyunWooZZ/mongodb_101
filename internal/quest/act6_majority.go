package quest

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func init() { runKinds["majority"] = func() RunSpec { return &majorityRun{} } }

// majorityRun plays L20: two of three machines are gone for good, and the
// learner's script has to make a whole replica set of what is left and two
// spare machines. SLIs:
//
//	seconds_down    until the first payment is confirmed again
//	longest_pause   seconds without a confirmed payment after that
//	healthy_voters  members that vote and have caught up
//	dead_members    members of the configuration that no longer exist
//	lost_payments   confirmed before or after the accident, and not there
type majorityRun struct {
	Script string   `yaml:"script"`
	Rate   float64  `yaml:"rate"`
	Limit  Duration `yaml:"timeout"`
	// Boot is how many seconds a spare machine takes to come up.
	Boot int `yaml:"boot"`
}

func (m *majorityRun) Files() []string { return []string{m.Script} }

func (m *majorityRun) Facts() []string {
	return []string{
		fmt.Sprintf("%s payments a second", thousands(int64(m.Rate))),
		fmt.Sprintf("a spare machine takes %d seconds to boot", m.Boot),
		"time limit " + m.Limit.String(),
	}
}

func (m *majorityRun) Validate(*Quest) error {
	if m.Rate <= 0 || m.Boot <= 0 || m.Limit.Duration <= 0 {
		return errors.New("a majority run needs rate, boot, and timeout")
	}
	return needShell(m.Script)
}

func (m *majorityRun) Play(ctx context.Context, r *Runner, _ *Quest, _ string) (map[string]float64, error) {
	f, err := r.Cluster.Fleet()
	if err != nil {
		return nil, err
	}
	defer f.Close(context.WithoutCancel(ctx))
	r.printf("🧹 Setting up three machines, and two spare ones\n")
	if _, err := f.sh(ctx, fmt.Sprintf("BOOT=%d machine new 9.0", m.Boot)); err != nil {
		return nil, err
	}
	before, err := f.openTill(ctx, "before", m.Rate)
	if err != nil {
		return nil, err
	}
	time.Sleep(3 * time.Second)
	before.close(ctx)
	// Every confirmed payment has reached machine 2, so that a script can
	// lose none. The guide says why nobody can promise that in general.
	if err := f.copied(ctx, before, 2); err != nil {
		return nil, err
	}
	r.printf("💥 The data center with machines 0 and 1 is under water. Machine 2 is alone\n")
	if _, err := f.sh(ctx, `for n in 0 1; do cd /machines/$n; rm -f on; touch lost; kill -KILL "$(cat pid)"; done; sleep 0.5; rm -rf /machines/0/data /machines/1/data`); err != nil {
		return nil, err
	}
	after, err := f.openTill(ctx, "after", m.Rate)
	if err != nil {
		return nil, err
	}
	defer after.close(context.WithoutCancel(ctx))
	started := time.Now()
	ok, err := f.script(ctx, r, m.Script, m.Limit.Duration)
	if err != nil {
		return nil, err
	}
	r.printf("🏁 The script ended after %s\n", time.Since(started).Round(time.Second))
	primary, st, err := f.settled(ctx, 10*time.Second)
	after.close(ctx)
	sli := map[string]float64{"completed": 0}
	if ok {
		sli["completed"] = 1
	}
	if !after.first.IsZero() {
		sli["seconds_down"] = roundTo(after.first.Sub(started).Seconds(), 1)
		sli["longest_pause"] = roundTo(after.pause.Seconds(), 1)
	}
	if err != nil {
		r.printf("⚠️  %v\n", err)
		return sli, nil
	}

	r.printf("⚖️  Grading: reading the configuration and every payment\n")
	var reply struct {
		Config struct {
			Members []struct {
				Host  string `bson:"host"`
				Votes int    `bson:"votes"`
			} `bson:"members"`
		} `bson:"config"`
	}
	if err := f.direct[primary].Database("admin").RunCommand(ctx, bson.D{{Key: "replSetGetConfig", Value: 1}}).Decode(&reply); err != nil {
		return nil, err
	}
	_, behind := st.behind()
	voters, dead := 0, 0
	for _, c := range reply.Config.Members {
		switch {
		case strings.HasSuffix(c.Host, fmt.Sprint(f.port)), strings.HasSuffix(c.Host, fmt.Sprint(f.port+1)):
			dead++
		case c.Votes > 0 && !strings.Contains(strings.Join(behind, " ")+" ", c.Host+" "):
			voters++
		}
	}
	for _, m := range st.Members {
		r.printf("   %s %s\n", m.Name, m.State)
	}
	lostBefore, err := before.lost(ctx, f.direct[primary])
	if err != nil {
		return nil, err
	}
	lostAfter, err := after.lost(ctx, f.direct[primary])
	if err != nil {
		return nil, err
	}
	sli["healthy_voters"] = float64(voters)
	sli["dead_members"] = float64(dead)
	sli["lost_payments"] = float64(lostBefore + lostAfter)
	r.printf("\n   confirmed before %d · after %d · lost %d\n", len(before.acked), len(after.acked), lostBefore+lostAfter)
	return sli, nil
}

// copied waits until machine n itself has every confirmed payment.
func (f *fleet) copied(ctx context.Context, t *till, n int) error {
	deadline := time.Now().Add(20 * time.Second)
	for {
		missing, err := t.lost(ctx, f.direct[n])
		if err == nil && missing == 0 {
			// On disk, too, and known to be committed.
			_, err = f.direct[n].Database("studio").Collection("payments").CountDocuments(ctx, bson.D{}, options.Count().SetHint("_id_"))
			return err
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("machine %d has not caught up: %d payments are missing (%v)", n, missing, err)
		}
		time.Sleep(200 * time.Millisecond)
	}
}
