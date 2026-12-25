#!/usr/bin/env bash
# Upgrades the shop's replica set from MongoDB 8.0 to 9.0, one machine at a
# time, the primary last. The feature compatibility version stays at 8.0:
# raising it is a step of its own, after a week without problems.
set -euo pipefail

# primary prints the number of the primary's machine, or nothing.
primary() {
  local port
  port=$(mongosh --quiet "$URI" --eval 'print(db.hello().primary.split(":")[1])' 2>/dev/null) || return 0
  echo $((port - PORT))
}

# wait_for repeats a command until it succeeds, and gives up after five
# minutes: somebody has to look at it then. Going on would be worse.
wait_for() { # wait_for <what> <command...>
  local what=$1 deadline=$((SECONDS + 300))
  shift
  until "$@" >/dev/null 2>&1; do
    [ $SECONDS -lt $deadline ] || { echo "$what: not after 5 minutes, stopping here" >&2; machine status >&2; exit 1; }
    sleep 1
  done
}

# healthy: every member is up and has caught up.
healthy() {
  mongosh --quiet "$URI" --eval '
    const members = rs.status().members;
    const primary = members.find(m => m.stateStr === "PRIMARY");
    const ready = primary && members.every(m => m === primary ||
      (m.stateStr === "SECONDARY" && primary.optimeDate - m.optimeDate < 2000));
    quit(ready ? 0 : 1)'
}

# back: machine $1 itself says that it is a secondary again. The others learn
# of a change from a heartbeat every 2 seconds: right after a restart,
# rs.status() on the primary can still show the state before it.
back() { mongosh --quiet --port $((PORT + $1)) --eval 'quit(db.hello().secondary ? 0 : 1)'; }

upgrade() {
  echo "machine $1"
  machine stop "$1"
  machine install "$1" 9.0
  machine start "$1"
  wait_for "machine $1 is back" back "$1"
  wait_for "all members have caught up" healthy
}

# Before the first machine is touched: nobody is missing, and the data has the
# format that 9.0 can start from.
wait_for "all members have caught up" healthy
for n in 0 1 2; do
  format=$(mongosh --quiet --port $((PORT + n)) --eval 'print(db.adminCommand({ getParameter: 1, featureCompatibilityVersion: 1 }).featureCompatibilityVersion.version)')
  [ "$format" = 8.0 ] || { echo "machine $n has feature compatibility version $format, not 8.0" >&2; exit 1; }
done

last=$(primary)
for n in 0 1 2; do
  [ "$n" = "$last" ] || upgrade "$n"
done
# Hand over first, and see that somebody has taken over.
mongosh --quiet "$URI" --eval 'rs.stepDown(60)' >/dev/null
moved() { local now; now=$(primary); [ -n "$now" ] && [ "$now" != "$last" ]; }
wait_for "there is a new primary" moved
upgrade "$last"
mongosh --quiet "$URI" --eval 'db.adminCommand({ setFeatureCompatibilityVersion: "9.0", confirm: true })' >/dev/null
