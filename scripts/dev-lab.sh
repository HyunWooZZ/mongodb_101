#!/usr/bin/env bash
# A small replica set in one Docker container, for working on Mongo Quest
# itself on a Mac. Learners and CI use the k3s lab (scripts/cluster.sh);
# both run mongod through scripts/member.sh, so chaos works the same way.
#
#   scripts/dev-lab.sh up | down
#   QUEST_DEV_LAB=1 bin/quest check L6-2
set -euo pipefail

NAME=mongoquest-dev
IMAGE=mongo:9.0.9
ROOT="$(cd "$(dirname "$0")/.." && pwd)"

case "${1:-}" in
  up)
    if [ -z "$(docker ps -q --filter "name=^$NAME\$")" ]; then
      docker rm -f "$NAME" >/dev/null 2>&1 || true
      # Members listen on every address here: Docker forwards the published
      # ports to the container's own address, not to its localhost.
      docker run -d --name "$NAME" --memory 1200m -p 127.0.0.1:27017-27019:27017-27019 \
        -v "$ROOT/scripts:/scripts:ro" "$IMAGE" bash -c '
          for i in 0 1 2; do
            bash /scripts/member.sh $i $((27017 + i)) --replSet studio --bind_ip_all &
          done
          wait' >/dev/null
    fi
    deadline=$((SECONDS + 30))
    until docker exec "$NAME" bash -c 'for p in 27017 27018 27019; do </dev/tcp/localhost/$p || exit 1; done' 2>/dev/null; do
      [ $SECONDS -lt $deadline ] || { echo "a member does not answer after 30 s: docker logs $NAME" >&2; exit 1; }
      sleep 0.3
    done
    docker exec "$NAME" mongosh --quiet --port 27017 /scripts/initiate.js
    ;;
  down)
    docker rm -f "$NAME" >/dev/null
    ;;
  *)
    echo "usage: scripts/dev-lab.sh up | down" >&2
    exit 2
    ;;
esac
