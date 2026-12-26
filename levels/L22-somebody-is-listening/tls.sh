#!/usr/bin/env bash
# Moves the shop's replica set and its clients to TLS.
#
# `quest check L22-2` runs this script on the machines while the shop sells.
# Afterwards the power fails, and every machine starts from its file. The
# script can use:
#   machine stop <n> | start <n>
#   machine clients tls               gives the shop's programs their TLS
#                                     settings; returns when they use them
#   /machines/<n>/mongod.conf         what mongod n starts with
#   /machines/certs/ca.pem            the studio's certificate authority
#   /machines/certs/server.pem        certificate and key of the machines
#   /machines/certs/client.pem        certificate and key of a client
#   mongosh $TLS --port $((PORT + n)) --eval '...'
#                                     machine n alone, with TLS. Without $TLS:
#                                     without it.
#
# You inherited this script. It was written for the day before the opening,
# when there was nobody to disturb. And it was written to run once: a second
# run would put the TLS lines into the files again.
set -euo pipefail

# TODO(L22-2): machine 0 has just been restarted and speaks only TLS. Whom
# can it talk to at this moment? And the shop?
#
# There are more modes than "off" and "only TLS" (guide, section 3).
for n in 0 1 2; do
  sed -i "s|^net:|net:\n  tls:\n    mode: requireTLS\n    certificateKeyFile: /machines/certs/server.pem\n    CAFile: /machines/certs/ca.pem|" "/machines/$n/mongod.conf"
  machine stop "$n"
  machine start "$n"
done
machine clients tls
