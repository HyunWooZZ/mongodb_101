K3D_VERSION := v5.9.0

.PHONY: tools up down status fleet stop build hooks

## tools: install k3d if missing, and mongosh and machine, which run inside the lab
tools:
	@for i in 1 2 3 4; do \
		command -v k3d >/dev/null && break; [ $$i = 1 ] || sleep 5; \
		curl --retry 3 --retry-all-errors -sSfL https://raw.githubusercontent.com/k3d-io/k3d/$(K3D_VERSION)/install.sh | TAG=$(K3D_VERSION) bash; \
	done; command -v k3d >/dev/null || { echo "k3d could not be installed: is GitHub reachable? Try again" >&2; exit 1; }
	@mkdir -p bin && cp scripts/mongosh.sh bin/mongosh && cp scripts/machine-remote.sh bin/machine && chmod +x bin/mongosh bin/machine

## up: create the k3s cluster and start the replica set
up: tools
	scripts/cluster.sh up

## down: delete the cluster and all its data
down:
	scripts/cluster.sh down

## status: show the pods and the members' states
status:
	scripts/cluster.sh status

## fleet: start Act 6's five machines, for a tutorial (quest check starts what it needs)
fleet: tools
	scripts/cluster.sh start fleet

## stop: stop what only some levels need (sharded, search, fleet) and free its memory
stop:
	scripts/cluster.sh stop

## build: build quest into bin/, and the Java programs
build:
	go build -o bin/quest ./cmd/quest
	./gradlew --quiet installDist

## hooks: check commit messages and gofmt/vet before each commit (for maintainers; optional)
hooks:
	git config core.hooksPath scripts/hooks
	@echo "Hooks installed. Undo with: git config --unset core.hooksPath"
