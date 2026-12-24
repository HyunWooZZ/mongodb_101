#!/usr/bin/env bash
set -eu
# Careful with the rest, but the day since the dump is missing.
mongorestore --quiet --uri "$URI" --nsInclude game.purchases "$DUMP"
