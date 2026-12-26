#!/usr/bin/env bash
# Plays a level end to end with known code variants and checks that each
# quest passes or fails as expected. Used by CI to prove a level is fair:
# the starter code must fail, and the reference solution must pass.
#
#   scripts/verify-level.sh <level-dir-name> [quests] [variants]
#                           e.g. L6-the-primary-is-gone, or L6-the-primary-is-gone L6-3
#
# With quests or variants (comma-separated), only their expectations are
# played; an empty string means all of them.
# Expectations live in solutions/<level>/expect.txt, one per line:
#   <variant> <quest-id> pass|fail
# Variant "starter" is the code as shipped. Any other variant is a directory
# solutions/<level>/<variant>/ whose files are copied over levels/<level>/.
# If the variant has a setup.sh, it runs first (for quests solved with
# commands, such as creating or fixing a topic) and is not copied.
#
# It puts variants into levels/ and takes them out again, also when it is
# interrupted. So it does not start while levels/ has changes of yours.
set -euo pipefail

LEVEL="$1"
QUESTS="${2:-}"
VARIANTS="${3:-}"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
LEVEL_DIR="$ROOT/levels/$LEVEL"
SOL_DIR="$ROOT/solutions/$LEVEL"
cd "$ROOT"

# Answers every NOTES.md section so the run is not blocked on predictions.
fill_notes() {
  sed -i.bak -E 's/^(## .+)$/\1\n\nfilled by verify-level.sh\n/' "$LEVEL_DIR/NOTES.md"
  rm -f "$LEVEL_DIR/NOTES.md.bak"
}

# expectations prints the lines to play: all, or those of QUESTS.
expectations() {
  awk -v quests="$QUESTS" -v variants="$VARIANTS" '
    /^[[:space:]]*(#|$)/ { next }
    (quests == "" || index("," quests ",", "," $2 ",")) &&
      (variants == "" || index("," variants ",", "," $1 ","))' "$SOL_DIR/expect.txt"
}

want_runs=$(expectations | wc -l)
if [[ $want_runs -eq 0 ]]; then
  echo "::error::$LEVEL has no expectations for quests '$QUESTS' and variants '$VARIANTS'"
  exit 1
fi

if [[ -n "$(git status --porcelain --untracked-files=no -- levels)" ]]; then
  echo "levels/ has changes that are not committed, and this script would overwrite them:" >&2
  git status --short --untracked-files=no -- levels >&2
  echo "Commit them, or put them aside with: git stash push -- levels" >&2
  exit 1
fi
trap 'git checkout -q -- levels' EXIT

failures=0
ran=0
# The loop reads expectations on fd 3 and every command gets /dev/null as
# stdin: a command that reads stdin (kubectl exec -i, for one) would
# otherwise swallow the remaining expectations and end the loop early.
while read -r variant quest want <&3; do
  ran=$((ran + 1))
  # All levels: the raid (L17) plays the code of others.
  git checkout -q -- levels
  if [[ "$variant" != "starter" ]]; then
    # Not the variant's own file times: Gradle takes a file for unchanged when
    # its size and time are, and two variants can differ in the order of two
    # lines. It would then play the variant before this one again.
    rsync -a --no-times --ignore-times --exclude setup.sh "$SOL_DIR/$variant/" "$LEVEL_DIR/"
    if [[ -f "$SOL_DIR/$variant/setup.sh" ]]; then
      echo "::group::$variant / $quest setup.sh"
      bash -euo pipefail "$SOL_DIR/$variant/setup.sh" </dev/null
      echo "::endgroup::"
    fi
  fi
  fill_notes

  echo "::group::$variant / $quest (want $want)"
  set +e
  bin/quest check "$quest" </dev/null
  code=$?
  if [[ $code == 3 ]]; then
    # The quest set up data to inspect; the answer is already in the notes.
    bin/quest check "$quest" </dev/null
    code=$?
  fi
  set -e
  echo "::endgroup::"

  case "$code" in
    0) got=pass ;;
    2) got=fail ;;
    *) echo "::error::$variant / $quest: quest exited with $code (environment error)"; exit 1 ;;
  esac
  if [[ "$got" == "$want" ]]; then
    echo "✅ $variant / $quest: $got as expected"
  else
    echo "::error::$variant / $quest: got $got, want $want"
    failures=$((failures + 1))
  fi
done 3< <(expectations)

if [[ $ran -ne $want_runs ]]; then
  echo "::error::ran $ran of $want_runs expectations"
  exit 1
fi
exit $((failures > 0))
