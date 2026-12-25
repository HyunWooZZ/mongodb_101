package quest

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func init() { runKinds["stale"] = func() RunSpec { return &staleRun{} } }

// staleRun plays L19: a machine is away for so long that the others have
// forgotten what it missed, and the learner's script has to bring it back
// and see to it that this does not happen again. SLIs:
//
//	stale_members  members that have not caught up
//	covered_hours  how long a machine may be away, on the member with the
//	               shortest oplog, at the studio's busiest hour
//	longest_pause  seconds without a confirmed payment
//	lost_payments  confirmed, and not there afterwards
type staleRun struct {
	Script string   `yaml:"script"`
	Rate   float64  `yaml:"rate"`
	Limit  Duration `yaml:"timeout"`
	// MBPerHour is how much oplog the studio writes in its busiest hour.
	MBPerHour float64 `yaml:"mb_per_hour"`
}

func (s *staleRun) Files() []string { return []string{s.Script} }

func (s *staleRun) Facts() []string {
	return []string{
		fmt.Sprintf("the studio writes %.0f MB of oplog in its busiest hour", s.MBPerHour),
		fmt.Sprintf("%s payments a second", thousands(int64(s.Rate))),
		"time limit " + s.Limit.String(),
	}
}

func (s *staleRun) Validate(*Quest) error {
	if s.Rate <= 0 || s.MBPerHour <= 0 || s.Limit.Duration <= 0 {
		return errors.New("a stale run needs rate, mb_per_hour, and timeout")
	}
	return needShell(s.Script)
}

func (s *staleRun) Play(ctx context.Context, r *Runner, _ *Quest, _ string) (map[string]float64, error) {
	f, err := r.Cluster.Fleet()
	if err != nil {
		return nil, err
	}
	defer f.Close(context.WithoutCancel(ctx))
	r.printf("🧹 Setting up three machines with an oplog of 8 MB\n")
	if _, err := f.sh(ctx, "OPLOG_MB=8 BOOT=2 machine new 9.0"); err != nil {
		return nil, err
	}
	shop, err := f.openTill(ctx, "pay", s.Rate)
	if err != nil {
		return nil, err
	}
	defer shop.close(context.WithoutCancel(ctx))
	time.Sleep(time.Second)
	r.printf("🔌 Friday, 18:00: machine 2 is off, somebody pulled the wrong cable. The shop goes on\n")
	if err := f.forget(ctx, 2); err != nil {
		return nil, err
	}
	r.printf("🔌 Monday, 09:00: machine 2 is on again, and says RECOVERING\n")

	started := shop.mark()
	ok, err := f.script(ctx, r, s.Script, s.Limit.Duration)
	if err != nil {
		return nil, err
	}
	r.printf("🏁 The script ended after %s\n", time.Since(started).Round(time.Second))
	primary, st, err := f.settled(ctx, 15*time.Second)
	shop.close(ctx)
	sli := map[string]float64{"completed": 0, "longest_pause": roundTo(shop.pause.Seconds(), 1)}
	if ok {
		sli["completed"] = 1
	}
	if err != nil {
		r.printf("⚠️  %v\n", err)
		return sli, nil
	}

	r.printf("⚖️  Grading: asking every machine for its state and its oplog\n")
	stale, who := st.behind()
	if stale > 0 {
		r.printf("   not caught up: %s\n", strings.Join(who, ", "))
	}
	covered := math.Inf(1)
	for i := range 3 {
		size, keep, err := f.oplog(ctx, i)
		if err != nil {
			return nil, err
		}
		hours := max(size/s.MBPerHour, keep)
		r.printf("   machine %d: an oplog of %.0f MB, at least %.0f h: covers %.1f h\n", i, size, keep, hours)
		covered = min(covered, hours)
	}
	lost, err := shop.lost(ctx, f.direct[primary])
	if err != nil {
		return nil, err
	}
	sli["stale_members"] = float64(stale)
	sli["covered_hours"] = roundTo(covered, 1)
	sli["lost_payments"] = float64(lost)
	r.printf("\n   confirmed payments %d · lost %d\n", len(shop.acked), lost)
	return sli, nil
}

// oplog returns how many MB member i keeps of it, and for how many hours at
// least.
func (f *fleet) oplog(ctx context.Context, i int) (mb, hours float64, err error) {
	var stats struct {
		MaxSize float64 `bson:"maxSize"`
	}
	if err := f.direct[i].Database("local").RunCommand(ctx, bson.D{{Key: "collStats", Value: "oplog.rs"}}).Decode(&stats); err != nil {
		return 0, 0, err
	}
	var status struct {
		Truncation struct {
			Hours float64 `bson:"oplogMinRetentionHours"`
		} `bson:"oplogTruncation"`
	}
	err = f.direct[i].Database("admin").RunCommand(ctx, bson.D{{Key: "serverStatus", Value: 1}}).Decode(&status)
	return stats.MaxSize / (1 << 20), status.Truncation.Hours, err
}

// forget switches machine n off, writes until the others have dropped the
// oplog entries it needs, and switches it on again.
func (f *fleet) forget(ctx context.Context, n int) error {
	if _, err := f.sh(ctx, fmt.Sprintf("machine stop %d", n)); err != nil {
		return err
	}
	off := bson.Timestamp{T: uint32(time.Now().Unix()) + 1}
	primary, _, err := f.status(ctx)
	if err != nil {
		return err
	}
	events := f.direct[primary].Database("studio").Collection("events")
	text := strings.Repeat("x", 10000)
	deadline := time.Now().Add(time.Minute)
	for {
		docs := make([]any, 200)
		for i := range docs {
			docs[i] = bson.D{{Key: "text", Value: text}}
		}
		if _, err := events.InsertMany(ctx, docs); err != nil {
			return err
		}
		kept := 0
		for i := range 3 {
			if i == n {
				continue
			}
			var oldest struct {
				TS bson.Timestamp `bson:"ts"`
			}
			if err := f.direct[i].Database("local").Collection("oplog.rs").FindOne(ctx, bson.D{}).Decode(&oldest); err != nil {
				return err
			}
			if !oldest.TS.After(off) {
				kept++
			}
		}
		if kept == 0 {
			break
		}
		if time.Now().After(deadline) {
			return errors.New("the oplog still holds everything after a minute")
		}
		time.Sleep(200 * time.Millisecond)
	}
	if _, err := f.sh(ctx, fmt.Sprintf("machine start %d", n)); err != nil {
		return err
	}
	for time.Now().Before(deadline) {
		var hello struct {
			Secondary bool   `bson:"secondary"`
			Info      string `bson:"info"`
		}
		var self struct {
			State int `bson:"myState"`
		}
		if f.direct[n].Database("admin").RunCommand(ctx, bson.D{{Key: "hello", Value: 1}}).Decode(&hello) == nil && !hello.Secondary &&
			f.direct[n].Database("admin").RunCommand(ctx, bson.D{{Key: "replSetGetStatus", Value: 1}}).Decode(&self) == nil && self.State == 3 {
			// RECOVERING for a moment is a normal start.
			if time.Sleep(3 * time.Second); f.recovering(ctx, n) {
				return nil
			}
		}
		time.Sleep(250 * time.Millisecond)
	}
	return fmt.Errorf("machine %d caught up, although it should not", n)
}

func (f *fleet) recovering(ctx context.Context, n int) bool {
	var self struct {
		State int `bson:"myState"`
	}
	err := f.direct[n].Database("admin").RunCommand(ctx, bson.D{{Key: "replSetGetStatus", Value: 1}}).Decode(&self)
	return err == nil && self.State == 3
}
