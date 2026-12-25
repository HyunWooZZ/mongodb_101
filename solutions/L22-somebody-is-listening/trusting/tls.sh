#!/usr/bin/env bash
# Moves the shop's replica set and its clients to TLS in three steps. After
# each one everybody can talk to everybody, so each could last for a week. The
# script can be started again after it has stopped anywhere: it does only what
# is not done yet.
set -euo pipefail

# ask <n> <JavaScript>: machine n, with TLS or, if it does not know it yet,
# without.
ask() {
  mongosh --quiet $TLS --port $((PORT + $1)) --eval "$2" 2>/dev/null ||
    mongosh --quiet --port $((PORT + $1)) --eval "$2" 2>/dev/null
}

# whole <n>: machine n says that it is a member, that nobody is missing, and
# that everybody has caught up.
whole() {
  ask "$1" 'const members = rs.status().members;
    const primary = members.find(m => m.stateStr === "PRIMARY");
    const me = db.hello();
    quit((me.secondary || me.isWritablePrimary) && primary && members.every(m => m === primary ||
      (m.stateStr === "SECONDARY" && primary.optimeDate - m.optimeDate < 2000)) ? 0 : 1)' >/dev/null
}
wait_whole() {
  local deadline=$((SECONDS + 300))
  until whole "$1"; do
    [ $SECONDS -lt $deadline ] || { echo "machine $1: the replica set is not whole after 5 minutes, stopping here" >&2; exit 1; }
    sleep 1
  done
}

# raise <n> <mode>: the running mongod, one step up at most, and the file for
# its next start.
raise() {
  ask "$1" 'const modes = ["disabled", "allowTLS", "preferTLS", "requireTLS"];
    const now = modes.indexOf(db.adminCommand({ getParameter: 1, tlsMode: 1 }).tlsMode);
    if (now < modes.indexOf("'"$2"'")) db.adminCommand({ setParameter: 1, tlsMode: "'"$2"'" });' >/dev/null
  sed -i "s/^    mode: .*/    mode: $2/" "/machines/$1/mongod.conf"
}

# 1. Every machine takes both, and still talks plain text to the others. This
# needs a restart: one machine at a time, the primary last.
wait_whole 0
primary=$(ask 0 'print(db.hello().primary.split(":")[1])')
primary=$((primary - PORT))
order=()
for n in 0 1 2; do [ "$n" = "$primary" ] || order+=("$n"); done
for n in "${order[@]}" "$primary"; do
  now=$(ask "$n" 'print(db.adminCommand({ getParameter: 1, tlsMode: 1 }).tlsMode)' || true) # nothing: it is off
  if [ -n "$now" ] && [ "$now" != disabled ]; then continue; fi
  if [ "$n" = "$primary" ]; then ask "$n" 'rs.stepDown(60)' >/dev/null; fi
  grep -q '^  tls:' "/machines/$n/mongod.conf" ||
    sed -i "s|^net:|net:\n  tls:\n    mode: allowTLS\n    certificateKeyFile: /machines/certs/server.pem\n    CAFile: /machines/certs/ca.pem\n    allowInvalidCertificates: true|" "/machines/$n/mongod.conf"
  if [ -n "$now" ]; then machine stop "$n"; fi
  machine start "$n"
  sleep 1
  wait_whole "$n"
done
echo "all machines understand TLS"

# 2. The machines use it among themselves, and then the shop does.
for n in 0 1 2; do raise "$n" preferTLS; done
machine clients tls
echo "everybody uses TLS"

# 3. Nobody is left who needs plain text: refuse it. At work, first make sure
# of that: new connections must all show up in serverStatus().transportSecurity.
for n in 0 1 2; do raise "$n" requireTLS; done
echo "nobody gets in without TLS"
