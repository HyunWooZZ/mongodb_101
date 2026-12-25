#!/usr/bin/env bash
# Upgrades the shop's replica set from MongoDB 8.0 to 9.0, one machine at a
# time, the primary last. The feature compatibility version stays at 8.0:
# raising it is a step of its own, after a week without problems.
set -euo pipefail

# Long enough for every machine we have seen.
healthy() { sleep 12; }

upgrade() {
  echo "machine $1"
  machine stop "$1"
  machine install "$1" 9.0
  machine start "$1"
  healthy
}

primary=$(mongosh --quiet "$URI" --eval 'print(db.hello().primary.split(":")[1])')
primary=$((primary - PORT))
for n in 0 1 2; do
  [ "$n" = "$primary" ] || upgrade "$n"
done
# Hand over first, so that nobody waits for an election.
mongosh --quiet "$URI" --eval 'rs.stepDown(60)' >/dev/null
upgrade "$primary"
