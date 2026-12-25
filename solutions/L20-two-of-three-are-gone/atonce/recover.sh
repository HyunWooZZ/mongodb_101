#!/usr/bin/env bash
# One configuration, one command: the machine that is left, and the new ones.
set -euo pipefail
survivor=$((PORT + 2))
machine start 3
machine start 4
mongosh --quiet --port $survivor --eval "
  const config = rs.conf();
  config.members = config.members.filter(m => m.host === 'localhost:$survivor');
  config.members.push({ _id: 3, host: 'localhost:$((PORT + 3))' }, { _id: 4, host: 'localhost:$((PORT + 4))' });
  rs.reconfig(config, { force: true });
  while (!rs.status().members.every(m => ['PRIMARY', 'SECONDARY'].includes(m.stateStr))) sleep(500);"
