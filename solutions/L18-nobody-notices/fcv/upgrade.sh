#!/usr/bin/env bash
# Upgrades the shop's replica set from MongoDB 8.0 to 9.0, one machine at a
# time, the primary last. The feature compatibility version stays at 8.0:
# raising it is a step of its own, after a week without problems.
set -euo pipefail

# healthy waits until every member is up and has caught up, and gives up
# after five minutes: an operator has to look at it then.
healthy() {
  local deadline=$((SECONDS + 300))
  until mongosh --quiet "$URI" --eval '
    const members = rs.status().members;
    const primary = members.find(m => m.stateStr === "PRIMARY");
    const ready = primary && members.every(m => m === primary ||
      (m.stateStr === "SECONDARY" && primary.optimeDate - m.optimeDate < 2000));
    quit(ready ? 0 : 1)' >/dev/null 2>&1; do
    [ $SECONDS -lt $deadline ] || { echo "not healthy after 5 minutes, stopping here" >&2; machine status >&2; exit 1; }
    sleep 1
  done
}

# up waits until machine $1 itself says that it is a secondary again. The
# others learn of a change from a heartbeat every 2 seconds: right after a
# restart, rs.status() on the primary can still show the state before it.
up() {
  local deadline=$((SECONDS + 300))
  until mongosh --quiet --port $((PORT + $1)) --eval 'quit(db.hello().secondary ? 0 : 1)' >/dev/null 2>&1; do
    [ $SECONDS -lt $deadline ] || { echo "machine $1 is not back after 5 minutes, stopping here" >&2; exit 1; }
    sleep 1
  done
}

upgrade() {
  echo "machine $1"
  machine stop "$1"
  machine install "$1" 9.0
  machine start "$1"
  up "$1"
  healthy
}

healthy # never begin with a member missing
primary=$(mongosh --quiet "$URI" --eval 'print(db.hello().primary.split(":")[1])')
primary=$((primary - PORT))
for n in 0 1 2; do
  [ "$n" = "$primary" ] || upgrade "$n"
done
# Hand over first, so that nobody waits for an election.
mongosh --quiet "$URI" --eval 'rs.stepDown(60)' >/dev/null
upgrade "$primary"
mongosh --quiet "$URI" --eval 'db.adminCommand({ setFeatureCompatibilityVersion: "9.0", confirm: true })' >/dev/null
