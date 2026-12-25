#!/usr/bin/env bash
# Gives machine 2 a new copy of everything, and makes every member remember
# for 72 hours.
set -euo pipefail

mb_per_hour=50 # oplog, in the busiest hour
hours=72
size=$((mb_per_hour * hours * 5 / 4)) # and a quarter more: the studio grows

on() { mongosh --quiet --port $((PORT + $1)) --eval "$2"; }

# The next step deletes a copy of the data. So look first.
# 1. The other two are healthy: they hold the only good copies.
others=$(on 0 'print(rs.status().members.filter(m => !m.name.endsWith(":'$((PORT + 2))'")).map(m => m.stateStr).sort().join())')
[ "$others" = PRIMARY,SECONDARY ] || { echo "the other members are $others: wiping a third copy is not safe" >&2; exit 1; }
# 2. Machine 2 really cannot catch up. RECOVERING alone does not say so: a
#    member can be in that state for a moment and come back by itself.
last=$(on 2 'print(rs.status().members.find(m => m.self).optime.ts.t)')
for n in 0 1; do
  oldest=$(on "$n" 'print(db.getSiblingDB("local").oplog.rs.find().sort({ $natural: 1 }).limit(1).toArray()[0].ts.t)')
  [ "$oldest" -gt "$last" ] || { echo "machine $n still has what machine 2 needs: let it catch up" >&2; exit 1; }
done

# Every member, because any of them may have to help the next one. The primary
# does not pass this setting on.
for n in 0 1; do
  on "$n" "db.adminCommand({ replSetResizeOplog: 1, size: Double($size) })" >/dev/null
done

# Nobody has the entries that machine 2 needs: it starts from nothing, and
# copies the data from the others.
machine stop 2
machine wipe 2
# A new oplog is made with the size in the configuration file. Correct it
# everywhere, for the next machine that is wiped.
sed -i "s/oplogSizeMB: .*/oplogSizeMB: $size/" /machines/*/mongod.conf
machine start 2

# SECONDARY alone does not mean up to date, so look at the lag, too. Lab only:
# two minutes. With real data this takes hours, and is watched, not awaited.
deadline=$((SECONDS + 120))
until on 2 '
  const members = rs.status().members;
  const primary = members.find(m => m.stateStr === "PRIMARY");
  const me = members.find(m => m.self);
  quit(primary && me.stateStr === "SECONDARY" && primary.optimeDate - me.optimeDate < 2000 ? 0 : 1)' >/dev/null 2>&1; do
  [ $SECONDS -lt $deadline ] || { echo "machine 2 has not caught up after 2 minutes" >&2; exit 1; }
  sleep 1
done
echo "machine 2 is back"
