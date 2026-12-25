#!/usr/bin/env bash
# Moves the shop's replica set and its clients to TLS in three steps. After
# each one everybody can talk to everybody, so each could last for a week.
set -euo pipefail

on() { # on <n> <JavaScript>: machine n, with TLS
  mongosh --quiet $TLS --port $((PORT + $1)) --eval "$2"
}

# back waits until machine n is a member again, and the others know it.
back() {
  local deadline=$((SECONDS + 120))
  until on "$1" 'const me = db.hello();
      const all = rs.status().members.every(m => ["PRIMARY", "SECONDARY"].includes(m.stateStr));
      quit((me.secondary || me.isWritablePrimary) && all ? 0 : 1)' >/dev/null 2>&1; do
    [ $SECONDS -lt $deadline ] || { echo "machine $1 is not back after 2 minutes, stopping here" >&2; exit 1; }
    sleep 1
  done
}

mode() { sed -i "s/^    mode: .*/    mode: $2/" "/machines/$1/mongod.conf"; }

# 1. Every machine takes both, and still talks plain text to the others. This
# needs a restart: one machine at a time, the primary last.
primary=$(mongosh --quiet "$URI" --eval 'print(db.hello().primary.split(":")[1])')
primary=$((primary - PORT))
order=()
for n in 0 1 2; do [ "$n" = "$primary" ] || order+=("$n"); done
for n in "${order[@]}" "$primary"; do
  sed -i "s|^net:|net:\n  tls:\n    mode: allowTLS\n    certificateKeyFile: /machines/certs/server.pem\n    CAFile: /machines/certs/ca.pem\n    allowInvalidCertificates: true|" "/machines/$n/mongod.conf"
  [ "$n" != "$primary" ] || mongosh --quiet "$URI" --eval 'rs.stepDown(60)' >/dev/null
  machine stop "$n"
  machine start "$n"
  back "$n"
done
echo "all machines understand TLS"

# 2. The machines use it among themselves, and then the shop does. The mode
# can be changed while they run; the file is for the next start.
for n in 0 1 2; do
  on "$n" 'db.adminCommand({ setParameter: 1, tlsMode: "preferTLS" })' >/dev/null
  mode "$n" preferTLS
done
machine clients tls
echo "everybody uses TLS"

# 3. Nobody is left who needs plain text: refuse it.
for n in 0 1 2; do
  on "$n" 'db.adminCommand({ setParameter: 1, tlsMode: "requireTLS" })' >/dev/null
  mode "$n" requireTLS
done
echo "nobody gets in without TLS"
