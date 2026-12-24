#!/usr/bin/env bash
# Runs one mongod and starts it again when it dies, like a node's service
# manager. The lab uses it instead of running mongod as the container's main
# process, because quest must be able to
#   - freeze mongod: PID 1 ignores SIGSTOP sent from inside its container;
#   - crash it many times: a container that keeps dying waits longer and
#     longer before Kubernetes restarts it;
#   - keep a crashed member down until the others have elected a new primary:
#     while /tmp/member-<index>.hold exists, mongod is not started again.
#
#   member.sh <index> <port> [mongod options...]
#
# The process ID is in /tmp/member-<index>.pid.
set -u

index=$1 port=$2
shift 2
pidfile=/tmp/member-$index.pid
hold=/tmp/member-$index.hold
dbpath=/data/db/member-$index
mkdir -p "$dbpath"

stopping=
pid=
# A clean stop (pod deleted, lab shut down): pass it on, and do not restart.
trap 'stopping=1; [ -n "$pid" ] && kill -TERM "$pid" 2>/dev/null' TERM INT

while [ -z "$stopping" ]; do
  if [ -e "$hold" ]; then
    sleep 0.2
    continue
  fi
  mongod --port "$port" --dbpath "$dbpath" --wiredTigerCacheSizeGB 0.25 "$@" >>/tmp/member-"$index".log 2>&1 &
  pid=$!
  echo "$pid" >"$pidfile"
  # A trapped signal ends wait early, so wait until the process is gone.
  while kill -0 "$pid" 2>/dev/null; do wait "$pid"; done
  rm -f "$pidfile"
  echo "member $index: mongod ($pid) ended"
  # Do not spin if mongod cannot start at all.
  [ -n "$stopping" ] || sleep 0.5
done
