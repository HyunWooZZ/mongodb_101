#!/usr/bin/env bash
# Brings back game.purchases after the accident.
#
# What happened today:
#   03:00  the nightly dump of the database game, in $DUMP
#   17:42  a script set the amount of every purchase to 0
#   17:43  its author noticed, panicked, and dropped the collection
#   since  the shop goes on, and new purchases arrive in a new collection
#
# Every purchase that was confirmed has to be there again, with the amount it
# had at 17:41. Purchases that were refunded (deleted) before the accident
# stay away. Players have earned gold all day, and must keep it.
#
# `quest check L16-2` runs this script where the database tools are installed
# (mongodump, mongorestore, mongosh, mongod). It sets:
#   URI            the replica set, for example mongodb://...?replicaSet=studio
#   DUMP           the directory of the nightly dump
#   WORK           a directory of your own; it does not exist yet
#   SCRATCH_PORT   a free port, in case you want to start a second mongod
#
# You inherited this script. It has never been needed before.
set -eu

# TODO(L16-2): the dump is from 03:00. What happened to the purchases between
# then and 17:41, and where is that written down? And what else does --drop
# throw away?
mongorestore --quiet --uri "$URI" --drop "$DUMP"
