#!/usr/bin/env bash
# Creates or removes the lab: k3s (through k3d) and the replica set "studio".
#
#   scripts/cluster.sh up      create everything and wait until it is ready
#   scripts/cluster.sh down    delete the cluster and all its data
#   scripts/cluster.sh status  show the pods and the members' states
#   scripts/cluster.sh start <component>
#                              start a component that only some levels need
#                              (they list it under `needs:` in level.yaml)
#   scripts/cluster.sh stop [component]
#                              stop it again, or all of them, and free their
#                              memory. Their data goes with them; the next
#                              `quest check` starts what it needs
#
# Linux only (Codespaces, GitHub Actions). On a Mac, scripts/dev-lab.sh runs a
# replica set in Docker for work on Mongo Quest itself.
set -euo pipefail

CLUSTER=mongo-quest
NS=mongo
ROOT="$(cd "$(dirname "$0")/.." && pwd)"

up() {
  if ! k3d cluster list "$CLUSTER" >/dev/null 2>&1; then
    # Host networking: members listen on this machine's localhost, with no
    # Docker port proxy in between. A proxy accepts connections even while a
    # member is down, and clients cannot tell that from a server that hangs.
    k3d cluster create "$CLUSTER" \
      --network host \
      --no-lb \
      --k3s-arg "--disable=traefik@server:0" \
      --k3s-arg "--disable=metrics-server@server:0" \
      --wait
  else
    # The cluster survives a stopped Codespace, but its containers do not
    # restart on their own. Starting a running cluster is a no-op.
    k3d cluster start "$CLUSTER" --wait
  fi
  wait_for_api
  kubectl get namespace "$NS" >/dev/null 2>&1 || kubectl create namespace "$NS"
  load_scripts
  kubectl -n "$NS" apply -f "$ROOT/k8s/mongo.yaml"
  echo "Waiting for the replica set (the first start downloads MongoDB)..."
  kubectl -n "$NS" rollout status statefulset/mongo --timeout=300s
  kubectl -n "$NS" exec mongo-0 -- mongosh --quiet --port 27017 /scripts/initiate.js
  echo "MongoDB is ready: mongodb://localhost:27017,localhost:27018,localhost:27019/?replicaSet=studio"
}

# load_scripts gives the pods the current version of the lab's scripts.
load_scripts() {
  kubectl -n "$NS" create configmap scripts --dry-run=client -o yaml \
    --from-file="$ROOT/scripts/member.sh" --from-file="$ROOT/scripts/initiate.js" \
    --from-file="$ROOT/scripts/sharded.sh" --from-file="$ROOT/scripts/search.sh" \
    --from-file="$ROOT/scripts/mongot.sh" --from-file="$ROOT/scripts/fleet.sh" \
    --from-file="$ROOT/scripts/machine.sh" | kubectl -n "$NS" apply -f - >/dev/null
}

# wait_for_api waits up to 2 minutes for the API server and the node.
wait_for_api() {
  local deadline=$((SECONDS + 120))
  until kubectl get --raw=/readyz >/dev/null 2>&1; do
    if ((SECONDS > deadline)); then
      echo "The Kubernetes API server is not ready after 2 minutes. Try: make down && make up" >&2
      return 1
    fi
    sleep 1
  done
  kubectl wait node --all --for=condition=Ready --timeout=120s >/dev/null
}

status() {
  kubectl -n "$NS" get pods -o wide
  # Any member can describe the others.
  for i in 0 1 2; do
    kubectl -n "$NS" exec "mongo-$i" -- timeout 5 mongosh --quiet --port $((27017 + i)) \
      --eval 'rs.status().members.forEach(m => print(m.name, m.stateStr))' 2>/dev/null && return
  done
  echo "no member answered" >&2
  return 1
}

# start brings up one optional component and waits until it answers.
start() {
  case "${1:-}" in
    sharded)
      load_scripts
      kubectl -n "$NS" apply -f "$ROOT/k8s/sharded.yaml" >/dev/null
      kubectl -n "$NS" rollout status deployment/sharded --timeout=180s >/dev/null
      echo "The sharded cluster is ready: mongodb://localhost:28017"
      ;;
    search)
      load_scripts
      kubectl -n "$NS" apply -f "$ROOT/k8s/search.yaml" >/dev/null
      kubectl -n "$NS" rollout status deployment/search --timeout=300s >/dev/null
      echo "Search is ready: mongodb://quest:quest@localhost:29017/?authSource=admin"
      ;;
    fleet)
      load_scripts
      kubectl -n "$NS" apply -f "$ROOT/k8s/fleet.yaml" >/dev/null
      kubectl -n "$NS" rollout status deployment/fleet --timeout=300s >/dev/null
      echo "The fleet is ready: five machines on localhost:30017 to 30021"
      ;;
    *)
      echo "unknown component '${1:-}' (known: sharded, search, fleet)" >&2
      return 2
      ;;
  esac
}

# stop removes one optional component, or all of them, and waits until it is
# gone. The replica set stays.
stop() {
  local c components=(sharded search fleet)
  case "${1:-}" in
    '') ;;
    sharded | search | fleet) components=("$1") ;;
    *)
      echo "unknown component '$1' (known: sharded, search, fleet)" >&2
      return 2
      ;;
  esac
  for c in "${components[@]}"; do
    kubectl -n "$NS" delete -f "$ROOT/k8s/$c.yaml" --ignore-not-found --cascade=foreground --timeout=120s
  done
}

case "${1:-}" in
  up) up ;;
  down) k3d cluster delete "$CLUSTER" ;;
  status) status ;;
  start) start "${2:-}" ;;
  stop) stop "${2:-}" ;;
  *)
    echo "usage: scripts/cluster.sh up | down | status | start <component> | stop [component]" >&2
    exit 2
    ;;
esac
