#!/usr/bin/env bash
# Opens the shop again with the one machine that is left, and then makes a
# replica set of three. A person has decided to run this: machines 0 and 1
# are gone for good, and cannot come back with a primary of their own.
set -euo pipefail

survivor=$((PORT + 2))

# There is no majority to agree on a new configuration, so it has to be
# forced. From here on, what only the lost machines knew is lost.
mongosh --quiet --port $survivor --eval "
  const config = rs.conf();
  // They have no say any more. Maybe somebody finds them.
  for (const m of config.members) if (m.host !== 'localhost:$survivor') { m.votes = 0; m.priority = 0; }
  rs.reconfig(config, { force: true });
  while (!db.hello().isWritablePrimary) sleep(100);
  print('machine 2 is primary');"

# The shop is open. Now the others, one at a time. rs.add lets a new member
# vote only when it has copied the data (newlyAdded), so nobody waits for it.
machine start 3
machine start 4
for n in 3 4; do
  deadline=$((SECONDS + 120))
  until mongosh --quiet --port $((PORT + n)) --eval 1 >/dev/null 2>&1; do
    [ $SECONDS -lt $deadline ] || { echo "machine $n does not answer" >&2; exit 1; }
    sleep 1
  done
  mongosh --quiet --port $survivor --eval "rs.add('localhost:$((PORT + n))')" >/dev/null
  until mongosh --quiet --port $((PORT + n)) --eval 'quit(db.hello().secondary ? 0 : 1)' >/dev/null 2>&1; do
    [ $SECONDS -lt $deadline ] || { echo "machine $n has not copied the data" >&2; exit 1; }
    sleep 1
  done
  echo "machine $n is a member"
done
