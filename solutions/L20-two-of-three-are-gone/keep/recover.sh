#!/usr/bin/env bash
# Opens the shop again with the one machine that is left, and then makes a
# replica set of three.
#
# Started by a person, never by an alarm: only a person can go and see that
# machines 0 and 1 are off, and see to it that they stay off.
set -euo pipefail

survivor=$((PORT + 2))
here() { mongosh --quiet --port $survivor --eval "$1"; }

# If anybody else answers, force is the wrong tool. That also makes it safe to
# start this script a second time.
others=$(here 'print(rs.status().members.filter(m => !m.self && m.health === 1).map(m => m.name).join(" "))')
if [ -n "$others" ]; then
  echo "these members answer: $others. Use rs.add and rs.remove on the primary" >&2
  exit 1
fi
if [ -t 0 ]; then
  read -rp "Has somebody SEEN that the other machines are off, and will stay off? (yes) " answer
  [ "$answer" = yes ] || exit 1
fi
# At work: a snapshot of this machine's disk now. It is the only copy.
here 'print(EJSON.stringify(rs.conf()))' >"/machines/2/config-before-$(date +%Y%m%d-%H%M%S).json"

# There is no majority to agree on a new configuration, so it has to be
# forced. From here on, what only the lost machines knew is lost.
here "
  const config = rs.conf();
  const me = config.members.find(m => m.host === 'localhost:$survivor');
  // It may have been the far-away member that must never be primary.
  Object.assign(me, { votes: 1, priority: 1, hidden: false, secondaryDelaySecs: 0 });
  // The others have no say any more. Maybe somebody finds them.
  for (const m of config.members) if (m !== me) { m.votes = 0; m.priority = 0; }
  rs.reconfig(config, { force: true });
  const deadline = Date.now() + 60000;
  while (!db.hello().isWritablePrimary) {
    if (Date.now() > deadline) { print('machine 2 is not primary after a minute'); quit(1); }
    sleep(100);
  }
  print('machine 2 is primary');"

# The shop is open. Now the others, one at a time, without force. rs.add lets
# a new member vote only when it has copied the data (newlyAdded, which
# rs.conf() does not show), so nobody waits for it.
wait_for() { # Lab only: two minutes. With real data the copy takes hours.
  local what=$1 deadline=$((SECONDS + 120))
  shift
  until "$@" >/dev/null 2>&1; do
    [ $SECONDS -lt $deadline ] || { echo "$what: not after 2 minutes" >&2; exit 1; }
    sleep 1
  done
}
answers() { mongosh --quiet --port $((PORT + $1)) --eval 1; }
votes() {
  here "
    const state = rs.status().members.find(m => m.name === 'localhost:$((PORT + $1))').stateStr;
    const waiting = db.getSiblingDB('local').system.replset.findOne().members.some(m => m.newlyAdded);
    quit(state === 'SECONDARY' && !waiting ? 0 : 1)"
}
machine start 3
machine start 4
for n in 3 4; do
  wait_for "machine $n answers" answers "$n"
  here "rs.add('localhost:$((PORT + n))')" >/dev/null
  wait_for "machine $n has the data and a vote" votes "$n"
  echo "machine $n is a member"
done
echo "Now give the programs the new addresses, and never let machines 0 and 1 start again."
