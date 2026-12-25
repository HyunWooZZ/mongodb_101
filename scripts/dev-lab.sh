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
#   scripts/dev-lab.sh start fleet [n]
#                                  Act 6's machines, on 30017-30021 or 30117-30121
#   QUEST_DEV_LAB=1 bin/quest check L6-2
#
# Containers are removed with their volumes (-v): the image makes two for
# every container, and they would stay behind, hundreds of MB each.
set -euo pipefail

IMAGE=mongo:9.0.9
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
component=
extra=(--memory 1200m)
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
      docker rm -fv "$name" >/dev/null 2>&1 || true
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
        extra+=(-e BIND_IP=0.0.0.0)
        name="mongoquest-sharded-$lab" first=$((28017 + 100 * (lab - 1))) ports=3 ready=/tmp/sharded-ready
        ;;
      search)
        extra+=(-e BIND_IP=0.0.0.0)
        name="mongoquest-search-$lab" first=$((29017 + 100 * (lab - 1))) ports=1 ready=/tmp/search-ready
        ;;
      fleet)
        name="mongoquest-fleet-$lab" first=$((30017 + 100 * (lab - 1))) ports=5 ready=/tmp/fleet-ready
        # The program of the version to upgrade from (k8s/fleet.yaml does the same).
        docker run --rm -v mongoquest-versions:/versions mongo:8.0.40 \
          bash -c '[ -x /versions/8.0/mongod ] || { mkdir -p /versions/8.0 && cp /usr/bin/mongod /versions/8.0/; }'
        extra=(--memory 1800m -v mongoquest-versions:/versions -e FLEET_BIND=0.0.0.0 -e "FLEET_PORT=$first")
        ;;
      *)
        echo "unknown component '$component' (known: sharded, search, fleet)" >&2
        exit 2
        ;;
    esac
    if [ -z "$(docker ps -q --filter "name=^$name\$")" ]; then
      docker rm -fv "$name" "$name-mongot" >/dev/null 2>&1 || true
      docker run -d --name "$name" "${extra[@]}" -p "127.0.0.1:$first-$((first + ports - 1)):$first-$((first + ports - 1))" \
        -v "$ROOT/scripts:/scripts:ro" "$IMAGE" bash "/scripts/$component.sh" "$first" >/dev/null
    fi
    deadline=$((SECONDS + 60))
    until docker exec "$name" test -e "$ready" 2>/dev/null; do
      [ $SECONDS -lt $deadline ] || { echo "not ready after a minute: docker logs $name" >&2; exit 1; }
      sleep 0.3
    done
    if [ "$component" = search ] && [ -z "$(docker ps -q --filter "name=^$name-mongot\$")" ]; then
      docker rm -fv "$name-mongot" >/dev/null 2>&1 || true
      # It shares the database's network, so localhost is the same for both.
      docker run -d --name "$name-mongot" --memory 1200m --network "container:$name" -v "$ROOT/scripts:/scripts:ro" \
        --entrypoint sh mongodb/mongodb-community-search:1.80.0 /scripts/mongot.sh "$first" >/dev/null
    fi
    ;;
  down)
    docker rm -fv "$name" "mongoquest-sharded-$lab" "mongoquest-search-$lab-mongot" "mongoquest-search-$lab" "mongoquest-fleet-$lab" >/dev/null 2>&1 || true
    ;;
  *)
    echo "usage: scripts/dev-lab.sh up | down [n], or start <component> [n]" >&2
    exit 2
    ;;
esac
