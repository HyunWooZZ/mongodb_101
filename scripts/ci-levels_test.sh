#!/usr/bin/env bash
# Tests which levels scripts/ci-levels.sh picks for a set of changed files.
# When you change a rule there, add a case here.
set -uo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
PICK="$ROOT/scripts/ci-levels.sh"
ALL="$("$PICK" --list all)"
L6="$("$PICK" --list L6-the-primary-is-gone,L17-the-raid)"
L9="$("$PICK" --list L9-splitting-the-matches)"
L18="$("$PICK" --list L18-nobody-notices)"
ACT2="$(jq -c '[.[] | select(.act == 2 or .act == 7)]' <<<"$ALL")"
ACT3="$(jq -c '[.[] | select(.act == 3)]' <<<"$ALL")"
failures=0

# expect <name> <want JSON> <changed path>...
expect() {
  local name="$1" want="$2" got
  shift 2
  got="$(printf '%s\n' "$@" | "$PICK" --files 2>/dev/null)"
  if [ "$got" != "$want" ]; then
    echo "✗ $name: got $got, want $want"
    failures=$((failures + 1))
  fi
}

expect "a level the raid plays" "$L6" levels/L6-the-primary-is-gone/payments/src/main/java/payments/PaymentService.java
expect "a level and docs"    "$L9" levels/L9-splitting-the-matches/level.yaml docs/design.md README.md
expect "a deleted level"     '[]' levels/L99-gone/level.yaml
expect "docs and spoilers"   '[]' docs/design.md docs/ko/design.md spoilers/L6-the-primary-is-gone.yaml mkdocs.yml
expect "a guide"             "$L18" docs/levels/L18-nobody-notices.md
expect "a deleted guide"     '[]' docs/levels/L99-gone.md
expect "unit tests"          '[]' internal/quest/level_test.go java/studio/src/test/java/studio/FlagsTest.java
expect "an act's code"       "$ACT3" internal/quest/act3_shardkey.go
expect "code the raid uses"  "$ACT2" internal/quest/act2_payments.go
expect "the engine"          "$ALL" internal/quest/run.go
expect "the lab"             "$ALL" k8s/mongo.yaml
expect "the workflow itself" "$ALL" .github/workflows/levels.yml
expect "act code and engine" "$ALL" internal/quest/act2_payments.go scripts/member.sh

if [ "$failures" -gt 0 ]; then exit 1; fi
echo "level selection: ok"
