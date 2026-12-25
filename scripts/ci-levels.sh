#!/usr/bin/env bash
# Picks the levels CI must play and prints one job per act as a JSON array:
# [{"act": 2, "levels": "L6-the-primary-is-gone L7-..."}]. Levels of an act
# share one lab, so its start-up is paid once per act and not once per level.
#
#   scripts/ci-levels.sh <base-ref> [head-ref]   levels affected by base..head
#   scripts/ci-levels.sh --list <a,b|all>        named levels
#   scripts/ci-levels.sh --files < paths         levels affected by these paths
#
# Rules for a changed file:
#   levels/<L>/...                               level L
#   docs/levels/<L>.md                           level L: CI runs its commands
#   docs, *.md, spoilers/, editor and docs-site  nothing: they change no grading
#   settings, contribution checks, unit tests    (the test job loads them all)
#   an actN/ directory or a file named actN_*    the levels of act N
# The raid (L17) plays the programs of L2, L6, L8, and L11, so changes to these
# levels and to the code of their acts play it too.
#   anything else (engine, lab, build)           every level
# An empty or unknown base (a new branch) also means every level.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
# No mapfile: this also runs on macOS, with bash 3.2.
ALL=()
for d in "$ROOT"/levels/*/; do ALL+=("$(basename "$d")"); done

act_of() { sed -nE 's/^act: ([0-9]+)[[:space:]]*$/\1/p' "$ROOT/levels/$1/level.yaml"; }

# jobs prints the job matrix for the levels given as arguments.
jobs() {
  local l
  for l in "$@"; do
    [ -f "$ROOT/levels/$l/level.yaml" ] && printf '%s\t%s\n' "$(act_of "$l")" "$l"
  done | sort -u | sort -t"$(printf '\t')" -k1,1n -k2.2,2n |
    jq -Rnc '[inputs | split("\t")] | group_by(.[0] | tonumber) | map({act: (.[0][0] | tonumber), levels: (map(.[1]) | join(" "))})'
}

if [ "${1:-}" = "--list" ]; then
  if [ "${2:-all}" = all ]; then
    jobs "${ALL[@]}"
    exit 0
  fi
  picked=()
  for l in ${2//,/ }; do
    [ -d "$ROOT/levels/$l" ] || { echo "unknown level: $l (have: ${ALL[*]})" >&2; exit 1; }
    picked+=("$l")
  done
  jobs "${picked[@]}"
  exit 0
fi

# classify reads changed paths on stdin and prints the job matrix.
classify() {
  local picked=() f l act
  while IFS= read -r f; do
    case "$f" in
      '' | *_test.go | *_test.sh | */src/test/*) ;;
      levels/*)
        l="${f#levels/}"
        picked+=("${l%%/*}")
        case "$l" in L2-* | L6-* | L8-* | L11-*) picked+=(L17-the-raid) ;; esac
        ;;
      docs/levels/L*.md)
        l="${f#docs/levels/}"
        picked+=("${l%.md}")
        ;;
      docs/* | spoilers/* | *.md | mkdocs.yml | LICENSE | .gitignore | .gitattributes) ;;
      .vscode/* | .devcontainer/* | .github/workflows/docs.yml | .github/workflows/conventions.yml | .github/workflows/solutions-pr.yml) ;;
      scripts/check-title.sh | scripts/hooks/* | scripts/dev-lab.sh | scripts/ci-levels.sh | internal/quest/brief.go) ;;
      *)
        act=$(sed -nE 's#^(.*/)?act([0-9]+)[_/].*$#\2#p' <<<"$f")
        if [ -z "$act" ]; then
          echo "$f is shared: playing every level" >&2
          jobs "${ALL[@]}"
          return
        fi
        for l in "${ALL[@]}"; do
          [ "$(act_of "$l")" = "$act" ] && picked+=("$l")
        done
        case "$act" in 1 | 2 | 4) picked+=(L17-the-raid) ;; esac
        ;;
    esac
  done
  jobs ${picked[@]+"${picked[@]}"}
}

if [ "${1:-}" = "--files" ]; then
  classify
  exit 0
fi

base="${1:-}"
if [ -z "$base" ] || ! git -C "$ROOT" cat-file -e "$base^{commit}" 2>/dev/null; then
  echo "no usable base ($base): playing every level" >&2
  jobs "${ALL[@]}"
  exit 0
fi
git -C "$ROOT" diff --name-only "$base" "${2:-HEAD}" | classify
