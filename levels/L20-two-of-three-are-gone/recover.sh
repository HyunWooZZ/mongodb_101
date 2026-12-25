#!/usr/bin/env bash
# Brings the shop back after the data center with machines 0 and 1 was lost.
#
# Machine 2 has all the data and is healthy, and still nobody can write.
# Machines 3 and 4 are new and empty, and switched off.
#
# `quest check L20-2` runs this script on machine 2. It can use:
#   machine status | start <n>
#   mongosh --port $((PORT + n)) --eval '...'     machine n alone
#   mongosh "$URI"                                the replica set, once it has
#                                                 a primary
#
# You inherited this script from a time when machines left one by one.
set -euo pipefail

# TODO(L20-2): machine 2 refuses this. Whom does it want to ask first, and
# what does it take to go on without them? Make sure that you understand what
# you are giving up (guide, section 2).
mongosh --quiet --port $((PORT + 2)) --eval "
  rs.remove('localhost:$PORT');
  rs.remove('localhost:$((PORT + 1))');"

# TODO(L20-2): one machine is a database, not a replica set. Bring in the
# new ones. Until when must they not have a say?
