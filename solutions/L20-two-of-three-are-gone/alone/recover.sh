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
  config.members = [me];
  rs.reconfig(config, { force: true });
  const deadline = Date.now() + 60000;
  while (!db.hello().isWritablePrimary) {
    if (Date.now() > deadline) { print('machine 2 is not primary after a minute'); quit(1); }
    sleep(100);
  }
  print('machine 2 is primary');"

