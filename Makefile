K3D_VERSION := v5.9.0

.PHONY: tools up down status build hooks

## tools: install k3d if missing, and a mongosh that runs inside the lab
tools:
	@command -v k3d >/dev/null || curl -sSfL https://raw.githubusercontent.com/k3d-io/k3d/$(K3D_VERSION)/install.sh | TAG=$(K3D_VERSION) bash
	@mkdir -p bin && cp scripts/mongosh.sh bin/mongosh && chmod +x bin/mongosh

## up: create the k3s cluster and start the replica set
up: tools
	scripts/cluster.sh up

## down: delete the cluster and all its data
down:
	scripts/cluster.sh down

## status: show the pods and the members' states
status:
	scripts/cluster.sh status

## build: build quest into bin/, and the Java programs
build:
	go build -o bin/quest ./cmd/quest
	./gradlew --quiet installDist

## hooks: check commit messages and gofmt/vet before each commit (for maintainers; optional)
hooks:
	git config core.hooksPath scripts/hooks
	@echo "Hooks installed. Undo with: git config --unset core.hooksPath"
