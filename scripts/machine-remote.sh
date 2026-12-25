#!/usr/bin/env bash
# The fleet's `machine` command (scripts/machine.sh), from your terminal.
#   machine status
#   OPLOG_MB=8 machine new 9.0
exec kubectl -n mongo exec deploy/fleet -c fleet -- env OPLOG_MB="${OPLOG_MB:-}" BOOT="${BOOT:-}" machine "$@"
