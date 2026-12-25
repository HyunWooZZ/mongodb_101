#!/usr/bin/env bash
# Gives machine 2 a new copy of everything, and makes every member remember
# for 72 hours.
set -euo pipefail

mb_per_hour=50 # oplog, in the busiest hour
hours=72
size=$((mb_per_hour * hours * 5 / 4)) # and a quarter more: the studio grows

# Every member, because any of them may have to help the next one. The primary
# does not pass this setting on.
for n in 0 1; do
  mongosh --quiet --port $((PORT + n)) --eval "db.adminCommand({ replSetResizeOplog: 1, size: Double($size) })" >/dev/null
done

# Nobody has the entries that machine 2 needs: it starts from nothing, and
# copies the data from the others. Look twice before you wipe.
state=$(mongosh --quiet --port $((PORT + 2)) --eval 'print(rs.status().members.find(m => m.self).stateStr)')
[ "$state" = RECOVERING ] || { echo "machine 2 is $state, not RECOVERING: nothing to repair" >&2; exit 1; }
machine stop 2
machine wipe 2
# A new oplog is made with the size in the configuration file. Correct it
# everywhere, for the next machine that is wiped.
sed -i "s/oplogSizeMB: .*/oplogSizeMB: $size/" /machines/*/mongod.conf
machine start 2

deadline=$((SECONDS + 120))
until mongosh --quiet --port $((PORT + 2)) --eval 'quit(db.hello().secondary ? 0 : 1)' >/dev/null 2>&1; do
  [ $SECONDS -lt $deadline ] || { echo "machine 2 is not a secondary after 2 minutes" >&2; exit 1; }
  sleep 1
done
echo "machine 2 is back"
