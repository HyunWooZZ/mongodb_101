#!/usr/bin/env bash
# A new replica set is made in seconds.
set -euo pipefail
machine stop 2
machine wipe 2
for n in 2 3 4; do machine start $n; done
for n in 2 3 4; do until mongosh --quiet --port $((PORT + n)) --eval 1 >/dev/null 2>&1; do sleep 1; done; done
mongosh --quiet --port $((PORT + 2)) --eval "
  rs.initiate({ _id: 'fleet', members: [2, 3, 4].map(i => ({ _id: i, host: 'localhost:' + ($PORT + i) })) });
  while (!db.hello().isWritablePrimary) sleep(100);"
