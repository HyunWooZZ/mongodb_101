#!/usr/bin/env bash
# A small replica set in one Docker container, for working on Mongo Quest
# itself on a Mac. Learners and CI use the k3s lab (scripts/cluster.sh);
# both run mongod through scripts/member.sh, so chaos works the same way.
#
#   scripts/dev-lab.sh up [n]      lab n (1 by default) on ports 27017-27019,
#   scripts/dev-lab.sh down [n]    lab 2 on 27117-27119, and so on
#   scripts/dev-lab.sh start sharded [n]
#                                  Act 3's cluster for lab n, on 28017-28019
#                                  or 28117-28119
#   scripts/dev-lab.sh start search [n]
#                                  L13's database and mongot, on 29017 or 29117
#   QUEST_DEV_LAB=1 bin/quest check L6-2
set -euo pipefail

IMAGE=mongo:9.0.9
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
component=
if [ "${1:-}" = start ]; then
  component="${2:-}"
  set -- start "${3:-1}"
fi
lab="${2:-1}"
name="mongoquest-dev-$lab"
first=$((27017 + 100 * (lab - 1)))

case "${1:-}" in
  up)
    if [ -z "$(docker ps -q --filter "name=^$name\$")" ]; then
      docker rm -f "$name" >/dev/null 2>&1 || true
      # Members listen on every address here: Docker forwards the published
      # ports to the container's own address, not to its localhost.
      docker run -d --name "$name" --memory 1200m -e "FIRST_PORT=$first" \
        -p "127.0.0.1:$first-$((first + 2)):$first-$((first + 2))" \
        -v "$ROOT/scripts:/scripts:ro" "$IMAGE" bash -c '
          for i in 0 1 2; do
            bash /scripts/member.sh $i $((FIRST_PORT + i)) --replSet studio --bind_ip_all &
          done
          wait' >/dev/null
    fi
    deadline=$((SECONDS + 30))
    until docker exec "$name" bash -c 'for i in 0 1 2; do </dev/tcp/localhost/$((FIRST_PORT + i)) || exit 1; done' 2>/dev/null; do
      [ $SECONDS -lt $deadline ] || { echo "a member does not answer after 30 s: docker logs $name" >&2; exit 1; }
      sleep 0.3
    done
    docker exec "$name" mongosh --quiet --port "$first" /scripts/initiate.js
    ;;
  start)
    case "$component" in
      sharded)
        name="mongoquest-sharded-$lab" first=$((28017 + 100 * (lab - 1))) ports=3 ready=/tmp/sharded-ready
        ;;
      search)
        name="mongoquest-search-$lab" first=$((29017 + 100 * (lab - 1))) ports=1 ready=/tmp/search-ready
        ;;
      *)
        echo "unknown component '$component' (known: sharded, search)" >&2
        exit 2
        ;;
    esac
    if [ -z "$(docker ps -q --filter "name=^$name\$")" ]; then
      docker rm -f "$name" "$name-mongot" >/dev/null 2>&1 || true
      docker run -d --name "$name" --memory 1200m -p "127.0.0.1:$first-$((first + ports - 1)):$first-$((first + ports - 1))" \
        -v "$ROOT/scripts:/scripts:ro" "$IMAGE" bash "/scripts/$component.sh" "$first" >/dev/null
    fi
    deadline=$((SECONDS + 60))
    until docker exec "$name" test -e "$ready" 2>/dev/null; do
      [ $SECONDS -lt $deadline ] || { echo "not ready after a minute: docker logs $name" >&2; exit 1; }
      sleep 0.3
    done
    if [ "$component" = search ] && [ -z "$(docker ps -q --filter "name=^$name-mongot\$")" ]; then
      docker rm -f "$name-mongot" >/dev/null 2>&1 || true
      # It shares the database's network, so localhost is the same for both.
      docker run -d --name "$name-mongot" --memory 1200m --network "container:$name" -v "$ROOT/scripts:/scripts:ro" \
        --entrypoint sh mongodb/mongodb-community-search:1.80.0 /scripts/mongot.sh "$first" >/dev/null
    fi
    ;;
  down)
    docker rm -f "$name" "mongoquest-sharded-$lab" "mongoquest-search-$lab-mongot" "mongoquest-search-$lab" >/dev/null 2>&1 || true
    ;;
  *)
    echo "usage: scripts/dev-lab.sh up | down [n], or start <component> [n]" >&2
    exit 2
    ;;
esac
