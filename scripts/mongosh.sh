#!/usr/bin/env bash
# mongosh from the lab's MongoDB image, so nothing needs to be installed.
# Members use this machine's network, so localhost addresses work in the pod.
# It runs there, not here: pipe a script in instead of naming a local file.
#   mongosh "mongodb://localhost:27017/?replicaSet=studio" < my-script.js
tty=-i
[ -t 0 ] && [ -t 1 ] && tty=-it
exec kubectl -n mongo exec "$tty" mongo-0 -- mongosh "$@"
