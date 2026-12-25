#!/usr/bin/env bash
# The machines of the lab's fleet: five servers, simulated in one container,
# each with a mongod that a service manager looks after. Act 6's scripts use
# this command as `machine`. At work you would do the same with ssh and
# systemctl, with Ansible, or let a Kubernetes operator do it.
#
#   machine status              one line per machine
#   machine stop <n>            stop mongod cleanly; returns when it has ended
#   machine start <n>           start the machine; returns AT ONCE, like a
#                               reboot: mongod answers some seconds later
#   machine install <n> <8.0|9.0>
#                               replace the MongoDB program (stopped machines)
#   machine wipe <n>            delete mongod's data (stopped machines)
#   machine new [8.0|9.0]       start over: wipes ALL machines, and makes the
#                               replica set "fleet" of machines 0, 1, and 2.
#                               OPLOG_MB sets the size of the oplog, BOOT how
#                               long a machine boots from then on, NET and
#                               PARAMETERS add a setting to these sections
#   machine certs               make a certificate authority and certificates
#                               for the machines and a client in certs/
#   machine clients tls         give the shop's programs their TLS settings;
#                               returns when they use them (quest is the shop)
#
# Machine n listens on port FLEET_PORT + n. Its directory /machines/<n> holds
# mongod.conf, which you may edit, data/, and mongod.log.
#
# Lab only: nobody has to log in, and the members are called localhost,
# because all of them are on one computer. At work every member has a login
# (L15, L21) and a name of its own that all the others can resolve.
set -euo pipefail

FLEET=/machines
port=${FLEET_PORT:?}

usage() { sed -n '7,23s/^# \{0,1\}//p' "$0" >&2; exit 2; }
fail() { echo "machine: $*" >&2; exit 1; }

# running prints the process ID of machine n's mongod, if there is one.
running() {
  local pid
  pid=$(cat "$FLEET/$1/pid" 2>/dev/null) && kill -0 "$pid" 2>/dev/null && echo "$pid"
}

stopped() {
  [ ! -e "$FLEET/$1/on" ] || fail "machine $1 is running: stop it first"
}

known() {
  [[ "${1:-}" =~ ^[0-4]$ ]] || usage
  [ ! -e "$FLEET/$1/lost" ] || fail "machine $1 does not answer: its data center is gone"
}

case "${1:-}" in
  status)
    for n in 0 1 2 3 4; do
      state="stopped"
      [ -e "$FLEET/$n/on" ] && state="booting"
      running "$n" >/dev/null && state="running"
      [ -e "$FLEET/$n/lost" ] && state="lost"
      echo "machine $n  localhost:$((port + n))  $state  MongoDB $(cat "$FLEET/$n/version")"
    done
    ;;
  stop)
    known "${2:-}"
    rm -f "$FLEET/$2/on"
    if pid=$(running "$2"); then
      kill -TERM "$pid"
      while kill -0 "$pid" 2>/dev/null; do sleep 0.1; done
      # A real machine takes longer to go down than this one, and longer than
      # the others need to notice: they ask each other every 2 seconds.
      sleep 3
    fi
    rm -f "$FLEET/$2/pid"
    ;;
  start)
    known "${2:-}"
    [ ! -e "$FLEET/$2/on" ] || fail "machine $2 is already on"
    touch "$FLEET/$2/on"
    ;;
  install)
    known "${2:-}"
    [ -x "/versions/${3:-none}/mongod" ] || fail "there is no MongoDB '${3:-}' here (known: 8.0, 9.0)"
    stopped "$2"
    echo "$3" >"$FLEET/$2/version"
    ;;
  wipe)
    known "${2:-}"
    stopped "$2"
    rm -rf "$FLEET/$2/data"
    mkdir -p "$FLEET/$2/data"
    ;;
  new)
    version=${2:-9.0}
    [ -x "/versions/$version/mongod" ] || usage
    for n in 0 1 2 3 4; do
      rm -f "$FLEET/$n/on" "$FLEET/$n/lost"
      if pid=$(running "$n"); then kill -KILL "$pid"; fi
    done
    for n in 0 1 2 3 4; do
      while running "$n" >/dev/null; do sleep 0.1; done
      rm -rf "$FLEET/$n/data" "$FLEET/$n/pid" "$FLEET/$n/mongod.log"
      mkdir -p "$FLEET/$n/data"
      echo "$version" >"$FLEET/$n/version"
      echo 0 >"$FLEET/$n/boot"
      # Lab only: all machines share one computer, so the cache is small.
      cat >"$FLEET/$n/mongod.conf" <<CONF
net:
  port: $((port + n))
  bindIp: ${FLEET_BIND:-localhost}
  ${NET:-}
replication:
  replSetName: fleet
  oplogSizeMB: ${OPLOG_MB:-64}
storage:
  dbPath: $FLEET/$n/data
  wiredTiger:
    engineConfig:
      cacheSizeGB: 0.25
setParameter:
  # Lab only, to save time: a clean stop waits 15 seconds by default, so that
  # clients can finish and move away.
  shutdownTimeoutMillisForSignaledShutdown: 2000
  ${PARAMETERS:-}
CONF
      # Lab only: a small oplog that forgets at once, not every 5 minutes.
      [ -z "${OPLOG_MB:-}" ] || printf '  oplogTruncationCheckPeriodSeconds: 1\n  syncdelay: 1\n' >>"$FLEET/$n/mongod.conf"
    done
    # Give the service managers time to see that everything is off.
    sleep 0.3
    touch "$FLEET/0/on" "$FLEET/1/on" "$FLEET/2/on"
    for n in 0 1 2; do
      deadline=$((SECONDS + 30))
      until (: <"/dev/tcp/localhost/$((port + n))") 2>/dev/null; do
        [ $SECONDS -lt $deadline ] || fail "machine $n does not answer: $(tail -1 "$FLEET/$n/mongod.log")"
        sleep 0.1
      done
    done
    mongosh --quiet --port "$port" --eval "
      rs.initiate({ _id: 'fleet', members: [0, 1, 2].map(i => ({ _id: i, host: 'localhost:' + ($port + i) })) });
      const deadline = Date.now() + 30000;
      while (rs.status().members.map(m => m.stateStr).sort().join() !== 'PRIMARY,SECONDARY,SECONDARY') {
        if (Date.now() > deadline) { print('not ready: ' + rs.status().members.map(m => m.stateStr)); quit(1); }
        // Do not wait 10 seconds for the first election.
        try { db.adminCommand({ replSetStepUp: 1 }) } catch (e) {}
        sleep(100);
      }"
    for n in 0 1 2 3 4; do echo "${BOOT:-4}" >"$FLEET/$n/boot"; done
    ;;
  certs)
    certs=$FLEET/certs
    rm -rf "$certs" "$FLEET"/clients-*
    mkdir -p "$certs"
    cd "$certs"
    # Lab only: one certificate for all machines, and the authority's key on
    # one of them. At work every machine has its own, and the key is far away.
    openssl req -x509 -newkey rsa:2048 -nodes -days 30 -subj "/O=Partition Studio/CN=Studio CA" \
      -keyout ca.key -out ca.pem 2>/dev/null
    issue() { # issue <name> <subject> <extensions>
      openssl req -newkey rsa:2048 -nodes -subj "$2" -keyout "$1.key" -out "$1.csr" 2>/dev/null
      openssl x509 -req -in "$1.csr" -CA ca.pem -CAkey ca.key -CAcreateserial -days 30 -out "$1.crt" \
        -extfile <(printf '%s\n' "$3") 2>/dev/null
      cat "$1.crt" "$1.key" >"$1.pem"
      chmod 600 "$1.pem"
      rm "$1.key" "$1.csr" "$1.crt"
    }
    issue server "/O=Partition Studio/OU=Database/CN=localhost" $'subjectAltName=DNS:localhost,IP:127.0.0.1\nextendedKeyUsage=serverAuth,clientAuth'
    issue client "/O=Partition Studio/OU=Shop/CN=shop" $'subjectAltName=DNS:shop\nextendedKeyUsage=clientAuth'
    ;;
  clients)
    [ "${2:-}" = tls ] || usage
    echo tls >"$FLEET/clients-want"
    deadline=$((SECONDS + 30))
    until [ "$(cat "$FLEET/clients-have" 2>/dev/null)" = tls ]; do
      [ $SECONDS -lt $deadline ] || fail "nobody took the new settings: is the shop open?"
      sleep 0.2
    done
    ;;
  *) usage ;;
esac
