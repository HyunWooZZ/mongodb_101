#!/bin/sh
# The search half of L13's lab: mongot keeps the search indexes and answers
# $search and $vectorSearch for the mongod of scripts/search.sh. The two talk
# over localhost only, so there is no TLS.
#
#   mongot.sh <mongod port>    gRPC on <port> + 11, health check on <port> + 63
set -eu

port=$1
mkdir -p /tmp/mongot
printf mongot >/tmp/password # no newline: mongot takes the file as it is
chmod 400 /tmp/password
cat >/tmp/mongot.yml <<CONFIG
syncSource:
  replicaSet:
    hostAndPort: "localhost:$port"
    scramAuth:
      username: mongot
      authSource: admin
      passwordFile: /tmp/password
      tls: {enabled: false}
storage: {dataPath: "/tmp/mongot"}
server:
  grpc:
    address: "localhost:$((port + 11))"
    tls: {mode: "disabled"}
metrics: {enabled: false}
healthCheck: {address: "localhost:$((port + 63))"}
logging: {verbosity: WARN}
CONFIG
exec /mongot-on-prem/mongot --config /tmp/mongot.yml --jvm-flags "-Xmx512m"
