package quest

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func init() { runKinds["tls"] = func() RunSpec { return &tlsRun{} } }

// tlsRun plays L22: the shop sells while the learner's script moves a
// replica set and its clients to TLS. Afterwards the power fails, and what
// counts is how the machines come back. SLIs:
//
//	longest_pause       seconds without a confirmed payment
//	lost_payments       confirmed, and not there afterwards
//	stale_members       members that are not back after the power cut
//	plaintext_accepted  members that still talk to a client without TLS
//	blind_members       members that do not check certificates
type tlsRun struct {
	Script string   `yaml:"script"`
	Rate   float64  `yaml:"rate"`
	Limit  Duration `yaml:"timeout"`
}

func (t *tlsRun) Files() []string { return []string{t.Script} }

func (t *tlsRun) Facts() []string {
	return []string{
		fmt.Sprintf("three machines without TLS, and %s payments a second", thousands(int64(t.Rate))),
		"after your script, the power fails and comes back",
		"time limit " + t.Limit.String(),
	}
}

func (t *tlsRun) Validate(*Quest) error {
	if t.Rate <= 0 || t.Limit.Duration <= 0 {
		return errors.New("a tls run needs rate and timeout")
	}
	return needShell(t.Script)
}

// credentials reads the CA's certificate and the client's own.
func (f *fleet) credentials(ctx context.Context) (*tls.Config, error) {
	ca, err := f.sh(ctx, "cat /machines/certs/ca.pem")
	if err != nil {
		return nil, err
	}
	client, err := f.sh(ctx, "cat /machines/certs/client.pem")
	if err != nil {
		return nil, err
	}
	pair, err := tls.X509KeyPair([]byte(client), []byte(client))
	if err != nil {
		return nil, err
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM([]byte(ca)) {
		return nil, errors.New("the lab's CA certificate is not readable")
	}
	return &tls.Config{RootCAs: pool, Certificates: []tls.Certificate{pair}, MinVersion: tls.VersionTLS12}, nil
}

func (t *tlsRun) Play(ctx context.Context, r *Runner, _ *Quest, _ string) (map[string]float64, error) {
	plain, err := r.Cluster.Fleet()
	if err != nil {
		return nil, err
	}
	defer plain.Close(context.WithoutCancel(ctx))
	r.printf("🧹 Setting up three machines, and a certificate for each\n")
	if _, err := plain.sh(ctx, "BOOT=2 machine new 9.0 && machine certs"); err != nil {
		return nil, err
	}
	cfg, err := plain.credentials(ctx)
	if err != nil {
		return nil, err
	}
	secure, err := r.Cluster.fleet(cfg)
	if err != nil {
		return nil, err
	}
	defer secure.Close(context.WithoutCancel(ctx))
	if _, _, err := plain.settled(ctx, 20*time.Second); err != nil {
		return nil, err
	}
	shop, err := plain.openTill(ctx, "pay", t.Rate)
	if err != nil {
		return nil, err
	}
	defer shop.close(context.WithoutCancel(ctx))
	r.printf("🎮 The shop is open: %.0f payments a second, without TLS\n", t.Rate)
	time.Sleep(time.Second)

	// `machine clients tls` in the script gives the shop its new settings.
	wctx, stop := context.WithCancel(ctx)
	defer stop()
	started := shop.mark()
	go func() {
		for wctx.Err() == nil {
			if want, err := plain.sh(wctx, "cat /machines/clients-want 2>/dev/null || true"); err == nil && want == "tls" {
				client, err := secure.connect(secure.URI())
				if err != nil {
					return
				}
				shop.use(client)
				r.printf("   🎮 the shop uses TLS from now on (t+%s)\n", time.Since(started).Round(time.Second))
				_, _ = plain.sh(wctx, "echo tls >/machines/clients-have")
				return
			}
			time.Sleep(300 * time.Millisecond)
		}
	}()
	ok, err := plain.script(ctx, r, t.Script, t.Limit.Duration)
	if err != nil {
		return nil, err
	}
	r.printf("🏁 The script ended after %s\n", time.Since(started).Round(time.Second))
	time.Sleep(2 * time.Second)
	shop.close(ctx)
	stop()
	sli := map[string]float64{"completed": 0, "longest_pause": roundTo(shop.pause.Seconds(), 1)}
	if ok {
		sli["completed"] = 1
	}
	if shop.pause > time.Second {
		r.printf("   the longest pause began %s after the script\n", shop.began.Sub(started).Round(time.Second))
	}

	r.printf("🔌 The power fails, and all machines start again\n")
	if _, err := plain.sh(ctx, `for n in 0 1 2; do echo 0 >/machines/$n/boot; rm -f /machines/$n/on; kill -KILL "$(cat /machines/$n/pid)" 2>/dev/null || true; done; sleep 1; touch /machines/{0,1,2}/on`); err != nil {
		return nil, err
	}
	// The members answer with or without TLS, whatever the script left behind.
	f := secure
	primary, st, err := secure.settled(ctx, 40*time.Second)
	if err != nil {
		f = plain
		if primary, st, err = plain.settled(ctx, 5*time.Second); err != nil {
			r.printf("⚠️  %v, neither with TLS nor without\n", err)
			return sli, nil
		}
	}
	r.printf("⚖️  Grading: knocking at every machine, with and without TLS\n")
	stale, who := st.behind()
	if stale > 0 {
		r.printf("   not back: %s\n", strings.Join(who, ", "))
	}
	open, blind := 0, 0
	for i := range 3 {
		inPlain := t.answers(ctx, plain, i)
		inTLS := t.answers(ctx, secure, i)
		var opts struct {
			Parsed struct {
				Net struct {
					TLS struct {
						CAFile           string `bson:"CAFile"`
						AnyCertificate   bool   `bson:"allowInvalidCertificates"`
						AnyHostname      bool   `bson:"allowInvalidHostnames"`
						CertificateGiven string `bson:"certificateKeyFile"`
					} `bson:"tls"`
				} `bson:"net"`
			} `bson:"parsed"`
		}
		if err := f.direct[i].Database("admin").RunCommand(ctx, bson.D{{Key: "getCmdLineOpts", Value: 1}}).Decode(&opts); err != nil {
			return nil, err
		}
		c := opts.Parsed.Net.TLS
		checks := c.CAFile != "" && !c.AnyCertificate && !c.AnyHostname
		if inPlain {
			open++
		}
		if !checks {
			blind++
		}
		r.printf("   machine %d: without TLS %s, with TLS %s, checks certificates: %v\n", i, yes(inPlain), yes(inTLS), checks)
	}
	lost, err := shop.lost(ctx, f.direct[primary])
	if err != nil {
		return nil, err
	}
	sli["stale_members"] = float64(stale)
	sli["plaintext_accepted"] = float64(open)
	sli["blind_members"] = float64(blind)
	sli["lost_payments"] = float64(lost)
	r.printf("\n   confirmed payments %d · lost %d\n", len(shop.acked), lost)
	return sli, nil
}

func yes(b bool) string {
	if b {
		return "answers"
	}
	return "refuses"
}

// answers knocks with a new connection: one that exists may stay as it is.
func (t *tlsRun) answers(ctx context.Context, f *fleet, i int) bool {
	cl, err := f.connect(fmt.Sprintf("mongodb://localhost:%d/?directConnection=true", f.port+i))
	if err != nil {
		return false
	}
	defer func(cl *mongo.Client) { _ = cl.Disconnect(ctx) }(cl)
	return cl.Database("admin").RunCommand(ctx, bson.D{{Key: "hello", Value: 1}}).Err() == nil
}
