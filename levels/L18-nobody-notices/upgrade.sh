#!/usr/bin/env bash
# Upgrades the shop's replica set from MongoDB 8.0 to 9.0.
#
# The replica set "fleet" runs on machines 0, 1, and 2. `quest check L18-2`
# runs this script on them while the shop sells. It can use:
#   machine status | stop <n> | install <n> <version> | start <n>
#   mongosh "$URI"                                   the replica set
#   mongosh --port $((PORT + n)) --eval '...'        machine n alone
#
# `machine start` returns at once. The machine boots, then mongod reads its
# files, and then it copies what it has missed.
#
# The studio's rule for upgrades: the way back to 8.0 stays open for a week.
#
# You inherited this script. It has worked on the test system for years. The
# test system has one machine.
set -euo pipefail

# TODO(L18-2): the shop needs two of the three machines at any moment. When
# is it safe to stop the next one, and how can the script know? And which
# machine should be the last one?
#
# TODO(L18-3): one machine takes much longer to boot than the others. Does
# your script wait for a time, or for a state?
for n in 0 1 2; do
  machine stop "$n"
  machine install "$n" 9.0
  machine start "$n"
done
