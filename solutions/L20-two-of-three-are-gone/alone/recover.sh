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
  config.members = config.members.filter(m => m.host === 'localhost:$survivor');
  rs.reconfig(config, { force: true });
  while (!db.hello().isWritablePrimary) sleep(100);
  print('machine 2 is primary');"

