GO ?= go
.PHONY: verify test build demo
test:
	$(GO) test -race ./...
build:
	$(GO) build ./...
verify: test build
	test -z "$$(gofmt -l cmd internal)"
	$(GO) vet ./...
demo:
	@set -eu; tmp=$$(mktemp -d); $(GO) build -o "$$tmp/attractor" ./cmd/attractor; bash examples/routing/demo.sh "$$tmp/attractor" "$$tmp/demo"

.PHONY: executable-demo
executable-demo:
	@set -eu; tmp=$$(mktemp -d); $(GO) build -o "$$tmp/attractor" ./cmd/attractor; bash examples/executable/demo.sh "$$tmp/attractor" "$$tmp/demo"

.PHONY: experiment-demo
experiment-demo:
	@set -eu; tmp=$$(mktemp -d); $(GO) build -o "$$tmp/attractor" ./cmd/attractor; bash examples/experiment/demo.sh "$$tmp/attractor" "$$tmp/demo"

.PHONY: capsule-demo
capsule-demo:
	@set -eu; tmp=$$(mktemp -d); $(GO) build -o "$$tmp/attractor" ./cmd/attractor; bash examples/capsule/demo.sh "$$tmp/attractor" "$$tmp/demo"

.PHONY: roles-demo
roles-demo:
	@set -eu; tmp=$$(mktemp -d); $(GO) build -o "$$tmp/attractor" ./cmd/attractor; bash examples/roles/demo.sh "$$tmp/attractor" "$$tmp/demo"
