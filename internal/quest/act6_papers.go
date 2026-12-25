package quest

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func init() { runKinds["papers"] = func() RunSpec { return &papersRun{} } }

// papersRun plays L21's new server: it starts a mongod with the learner's
// configuration file and tries out what the file promises. SLI:
//
//	open_points  points of the studio's list that the server does not meet
type papersRun struct {
	Config string `yaml:"config"`
}

func (p *papersRun) Files() []string { return []string{p.Config} }

func (p *papersRun) Facts() []string {
	return []string{"one new server, started with your file", "six points, each tried out on the running server"}
}

func (p *papersRun) Validate(*Quest) error {
	if !strings.HasPrefix(p.Config, "levels/") || filepath.Ext(p.Config) != ".conf" {
		return errors.New("config must be a .conf file under levels/")
	}
	return nil
}

// inspect starts the server and prints "ok|<point>" or "no|<point>|<what
// was seen>" for each point. The port and the data directory are the lab's.
const inspect = `
set -u
P=$1; D=/tmp/papers; LOG=/var/log/mongodb/mongod.log
pkill -KILL -f -- "--port $P " 2>/dev/null; sleep 0.2
rm -rf $D; mkdir -p $D/db /var/log/mongodb /etc/mongodb; rm -f /var/log/mongodb/*
openssl rand -base64 48 >/etc/mongodb/keyfile; chmod 400 /etc/mongodb/keyfile
cat >$D/mongod.conf
mongod --config $D/mongod.conf --port $P --dbpath $D/db </dev/null >$D/out 2>&1 &
pid=$!
trap 'kill -KILL $pid 2>/dev/null' EXIT
up=
for _ in $(seq 100); do
  (: </dev/tcp/127.0.0.1/$P) 2>/dev/null && { up=1; break; }
  kill -0 $pid 2>/dev/null || break
  sleep 0.2
done
if [ -z "$up" ]; then
  echo "dead|mongod did not start:"
  cat $D/out $LOG 2>/dev/null | grep -oE '"(msg|error|errmsg)":"[^"]*"|^[A-Z][^{]*' | tail -5 | sed 's/^/dead|  /'
  exit 0
fi
sh() { mongosh --quiet --port $P "$@" 2>&1; }
point() { if [ "$1" = 0 ]; then echo "ok|$2"; else echo "no|$2|$3"; fi; }

# Until there is a user, everybody on localhost may act (the localhost
# exception). So make one first, as the primary, and then knock.
sh --eval '
  try { rs.initiate({ _id: db.hello().setName || "shop", members: [{ _id: 0, host: "127.0.0.14:'$P'" }] }) } catch (e) {}
  for (let i = 0; i < 100 && !db.hello().isWritablePrimary; i++) sleep(100);
  try { db.getSiblingDB("admin").createUser({ user: "lab", pwd: "lab", roles: ["root"] }) } catch (e) {}' >/dev/null
seen=$(sh --eval 'try { db.adminCommand({ listDatabases: 1 }); print("in") } catch (e) { print(e.codeName) }' | tail -1)
[ "$seen" = Unauthorized ]; point $? "nobody gets in without a password" "a shell without a login could list the databases"

outside=$(hostname -I | tr ' ' '\n' | grep -E '^[0-9.]+$' | grep -v '^127\.' | head -1)
private=1; (: </dev/tcp/127.0.0.14/$P) 2>/dev/null && private=0
public=1; [ -n "$outside" ] && (: </dev/tcp/$outside/$P) 2>/dev/null && public=0
[ $private = 0 ] && [ $public = 1 ]
point $? "it listens on localhost and on its private address, 127.0.0.14, only" "$([ $private = 0 ] || echo "nothing on 127.0.0.14. ")$([ $public = 1 ] || echo "it also answers on $outside")"

read -r set cache max < <(mongosh --quiet "mongodb://lab:lab@127.0.0.1:$P/?authSource=admin&directConnection=true" --eval '
  const s = db.serverStatus();
  print([(s.repl || {}).setName || "none", Math.round(s.wiredTiger.cache["maximum bytes configured"] / 1048576), s.connections.current + s.connections.available].join(" "))' | tail -1)
[ "$set" = shop ]; point $? "it can join the replica set shop" "its replica set is: ${set:-unknown}"
[ "${cache:-0}" -ge 256 ] 2>/dev/null && [ "$cache" -le 512 ]; point $? "its cache leaves half of its 1 GB for everything else" "the cache may grow to ${cache:-?} MB"
[ "${max:-0}" -ge 1 ] 2>/dev/null && [ "$max" -le 500 ]; point $? "it takes at most 500 connections" "it takes ${max:-?}"

# What logrotate does: move the file away, and send a signal.
rotated=1
if [ -s $LOG ]; then
  mv $LOG $LOG.1; kill -USR1 $pid; sleep 1
  sh --eval 1 >/dev/null
  [ -s $LOG ] && [ -s $LOG.1 ] && rotated=0
fi
point $rotated "logrotate can take its log away" "$([ -e $LOG.1 ] && echo "after the signal it went on writing to the file that was moved" || echo "there is no $LOG")"
`

func (p *papersRun) Play(ctx context.Context, r *Runner, _ *Quest, _ string) (map[string]float64, error) {
	conf, err := os.ReadFile(filepath.Join(r.Root, p.Config))
	if err != nil {
		return nil, err
	}
	f, err := r.Cluster.Fleet()
	if err != nil {
		return nil, err
	}
	defer f.Close(context.WithoutCancel(ctx))
	r.printf("🔌 Starting a new server with %s\n", p.Config)
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	cmd := f.command(ctx, fmt.Sprintf("bash <(cat <<'INSPECT'\n%s\nINSPECT\n) %d", inspect, f.port+9))
	cmd.Stdin = bytes.NewReader(conf)
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("inspect: %w", err)
	}
	sli := map[string]float64{"completed": 1, "open_points": 0}
	r.printf("⚖️  Grading: trying out the studio's list\n\n")
	points := 0
	for line := range strings.Lines(string(out)) {
		parts := strings.SplitN(strings.TrimRight(line, "\n"), "|", 3)
		switch {
		case parts[0] == "ok" && len(parts) == 2:
			points++
			r.printf("   ✅ %s\n", parts[1])
		case parts[0] == "no" && len(parts) == 3:
			points++
			sli["open_points"]++
			r.printf("   ❌ %s\n      %s\n", parts[1], parts[2])
		case parts[0] == "dead":
			r.printf("   %s\n", parts[1])
		}
	}
	if points == 0 {
		return map[string]float64{"completed": 0}, nil
	}
	return sli, nil
}
