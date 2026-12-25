#!/usr/bin/env bash
# Brings machine 2 back into the shop's replica set.
#
# It was off from Friday to Monday. Now it is on again, answers, and says
# RECOVERING. It has said so for hours. The other two members serve the shop,
# and must go on doing so.
#
# `quest check L19-2` runs this script on the machines. It can use:
#   machine status | stop <n> | start <n> | wipe <n>
#   mongosh "$URI"                                the replica set
#   mongosh --port $((PORT + n)) --eval '...'     machine n alone
#   /machines/<n>/mongod.conf                     what mongod n starts with
#
# You inherited this script. It has helped with printers.
set -euo pipefail

# TODO(L19-2a): why does machine 2 not just copy what it has missed? And
# where can it still get everything?
machine stop 2
machine start 2

# TODO(L19-2b): next month it is another machine, and another long weekend.
# For how many hours do the members remember, at the studio's busiest? Who
# has to remember: the machine that was away, or the others?
