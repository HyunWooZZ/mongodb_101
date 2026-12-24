#!/usr/bin/env bash
# A small replica set in one Docker container, for working on Mongo Quest
# itself on a Mac. Learners and CI use the k3s lab (scripts/cluster.sh);
# both run mongod through scripts/member.sh, so chaos works the same way.
#
#   scripts/dev-lab.sh up [n]      lab n (1 by default) on ports 27017-27019,
#   scripts/dev-lab.sh down [n]    lab 2 on 27117-27119, and so on
#   QUEST_DEV_LAB=1 bin/quest check L6-2
set -euo pipefail

IMAGE=mongo:9.0.9
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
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
  down)
    docker rm -f "$name" >/dev/null
    ;;
  *)
    echo "usage: scripts/dev-lab.sh up | down [n]" >&2
    exit 2
    ;;
esac
