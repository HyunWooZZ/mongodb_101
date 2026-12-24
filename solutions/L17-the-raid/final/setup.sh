#!/usr/bin/env bash
# The raid plays the code of earlier levels: put their references in place.
set -euo pipefail
cd "$(dirname "$0")/../../.."
for level in L2-the-limited-drop L6-the-primary-is-gone L8-the-trade L11-follow-the-changes; do
  rsync -a --no-times --ignore-times "solutions/$level/final/" "levels/$level/"
done
