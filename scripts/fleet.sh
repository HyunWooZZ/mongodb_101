#!/usr/bin/env bash
# Runs Act 6's fleet: five simulated machines in one container, which quest
# and the learner's scripts stop, start, upgrade, and wipe with the command
# `machine` (scripts/machine.sh). It has replica sets of its own, so nothing
# a script breaks here reaches the other levels.
#
#   fleet.sh <port>     machine n listens on <port> + n
#
# A machine is on while /machines/<n>/on exists. A machine that was just
# switched on takes /machines/<n>/boot seconds until mongod starts, like a
# server that reboots. A crashed mongod stays down, so that quest decides when
# it returns.
set -u

export FLEET_PORT=$1
mkdir -p /machines /versions/9.0
ln -sf "$(command -v mongod)" /versions/9.0/mongod
printf '#!/bin/sh\nexec bash /scripts/machine.sh "$@"\n' >/usr/local/bin/machine
chmod +x /usr/local/bin/machine

# look_after is the service manager of machine n.
look_after() {
  local n=$1 dir=/machines/$1 pid
  while :; do
    if [ -e "$dir/on" ]; then
      sleep "$(cat "$dir/boot" 2>/dev/null || echo 0)"
      if [ -e "$dir/on" ]; then
        "/versions/$(cat "$dir/version")/mongod" --config "$dir/mongod.conf" >>"$dir/mongod.log" 2>&1 &
        pid=$!
        echo "$pid" >"$dir/pid"
        while kill -0 "$pid" 2>/dev/null; do wait "$pid"; done
        # It ended by itself, or was killed: stay down until switched on anew.
        while [ -e "$dir/on" ]; do sleep 0.1; done
      fi
    fi
    sleep 0.1
  done
}

for n in 0 1 2 3 4; do
  mkdir -p "/machines/$n/data"
  [ -e "/machines/$n/version" ] || echo 9.0 >"/machines/$n/version"
  # Whatever was on before the container restarted is off now.
  rm -f "/machines/$n/on" "/machines/$n/pid" "/machines/$n/lost"
  look_after "$n" &
done
# Lab only: this data is thrown away. A container with real data gives mongod
# the time to stop cleanly, and waits for it (scripts/member.sh).
trap 'kill $(cat /machines/*/pid 2>/dev/null) 2>/dev/null; exit 0' TERM INT
touch /tmp/fleet-ready
echo "the fleet is ready"
wait
