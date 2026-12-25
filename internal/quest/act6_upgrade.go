package quest

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func init() { runKinds["upgrade"] = func() RunSpec { return &upgradeRun{} } }

// upgradeRun plays L18: the shop sells while the learner's script upgrades
// the machines of a replica set. SLIs:
//
//	lost_payments  confirmed, and not there afterwards
//	longest_pause  seconds without a confirmed payment
//	old_machines   members that do not run the new version, or do not run
//	elections      how often the replica set voted for a primary
//	no_way_back    1 if the script switched on the new version's data formats
type upgradeRun struct {
	Script string   `yaml:"script"`
	Rate   float64  `yaml:"rate"`
	From   string   `yaml:"from"`
	To     string   `yaml:"to"`
	Limit  Duration `yaml:"timeout"`
	// Boot is how many seconds machines 0, 1, and 2 take to come up.
	Boot []int `yaml:"boot"`
}

func (u *upgradeRun) Files() []string { return []string{u.Script} }

func (u *upgradeRun) Facts() []string {
	return []string{
		fmt.Sprintf("three machines with MongoDB %s, and %s payments a second", u.From, thousands(int64(u.Rate))),
		"time limit " + u.Limit.String(),
	}
}

func (u *upgradeRun) Validate(*Quest) error {
	if u.Rate <= 0 || u.From == "" || u.To == "" || u.Limit.Duration <= 0 || len(u.Boot) != 3 {
		return errors.New("an upgrade run needs rate, from, to, timeout, and three boot times")
	}
	return needShell(u.Script)
}

func (u *upgradeRun) Play(ctx context.Context, r *Runner, _ *Quest, _ string) (map[string]float64, error) {
	f, err := r.Cluster.Fleet()
	if err != nil {
		return nil, err
	}
	defer f.Close(context.WithoutCancel(ctx))
	r.printf("🧹 Setting up three machines with MongoDB %s\n", u.From)
	var boot strings.Builder
	for i, s := range u.Boot {
		fmt.Fprintf(&boot, "; echo %d >/machines/%d/boot", s, i)
	}
	if _, err := f.sh(ctx, "machine new "+u.From+boot.String()); err != nil {
		return nil, err
	}
	_, before, err := f.settled(ctx, 20*time.Second)
	if err != nil {
		return nil, err
	}
	shop, err := f.openTill(ctx, "pay", u.Rate)
	if err != nil {
		return nil, err
	}
	defer shop.close(context.WithoutCancel(ctx))
	r.printf("🎮 The shop is open: %.0f payments a second\n", u.Rate)
	time.Sleep(time.Second)
	started := shop.mark()
	ok, err := f.script(ctx, r, u.Script, u.Limit.Duration)
	if err != nil {
		return nil, err
	}
	r.printf("🏁 The script ended after %s\n", time.Since(started).Round(time.Second))
	// What a script leaves half done has to show.
	time.Sleep(2 * time.Second)
	shop.close(ctx)
	primary, st, err := f.settled(ctx, time.Minute)
	sli := map[string]float64{"completed": 0, "longest_pause": roundTo(shop.pause.Seconds(), 1)}
	if ok {
		sli["completed"] = 1
	}
	if err != nil {
		r.printf("⚠️  %v\n", err)
		return sli, nil
	}

	r.printf("⚖️  Grading: asking every machine\n")
	old, _ := st.behind()
	for i := range 3 {
		var info struct {
			Version string `bson:"version"`
		}
		_ = f.direct[i].Database("admin").RunCommand(ctx, bson.D{{Key: "buildInfo", Value: 1}}).Decode(&info)
		r.printf("   machine %d: MongoDB %s\n", i, info.Version)
		if info.Version != "" && !strings.HasPrefix(info.Version, u.To+".") {
			old++
		}
	}
	var fcv struct {
		Value struct {
			Version string `bson:"version"`
		} `bson:"featureCompatibilityVersion"`
	}
	if err := f.direct[primary].Database("admin").RunCommand(ctx, bson.D{{Key: "getParameter", Value: 1}, {Key: "featureCompatibilityVersion", Value: 1}}).Decode(&fcv); err != nil {
		return nil, err
	}
	lost, err := shop.lost(ctx, f.direct[primary])
	if err != nil {
		return nil, err
	}
	sli["old_machines"] = float64(old)
	sli["elections"] = float64(st.Term - before.Term)
	sli["lost_payments"] = float64(lost)
	sli["no_way_back"] = 0
	if fcv.Value.Version != u.From {
		sli["no_way_back"] = 1
	}
	r.printf("\n   confirmed payments %d · lost %d · data format %s\n", len(shop.acked), lost, fcv.Value.Version)
	r.printf("   the longest pause began %s after the script\n", shop.began.Sub(started).Round(time.Second))
	return sli, nil
}

func roundTo(v float64, digits int) float64 {
	p := 1.0
	for range digits {
		p *= 10
	}
	return float64(int64(v*p+0.5)) / p
}
