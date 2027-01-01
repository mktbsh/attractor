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

.PHONY: pi-verify
pi-verify:
	npm ci --prefix pi/verify --include=dev --ignore-scripts --no-audit --no-fund
	node --test pi/verify/*.test.mjs
	node pi/verify/auto-tui.mjs
	@set -eu; tmp=$$(mktemp -d); trap 'rm -rf "$$tmp"' EXIT; $(GO) build -o "$$tmp/attractor" ./cmd/attractor; node pi/verify/smoke.mjs "$$tmp/attractor"

.PHONY: benchmark-demo
benchmark-demo:
	@set -eu; tmp=$$(mktemp -d); trap 'rm -rf "$$tmp"' EXIT; $(GO) build -o "$$tmp/attractor" ./cmd/attractor; bash examples/benchmark/demo.sh "$$tmp/attractor" "$$tmp/demo"

.PHONY: calibration-demo
calibration-demo:
	@set -eu; tmp=$$(mktemp -d); trap 'rm -rf "$$tmp"' EXIT; $(GO) build -o "$$tmp/attractor" ./cmd/attractor; bash examples/calibration/demo.sh "$$tmp/attractor" "$$tmp/demo"

.PHONY: artifact-demo
artifact-demo:
	@set -eu; tmp=$$(mktemp -d); trap 'rm -rf "$$tmp"' EXIT; $(GO) build -o "$$tmp/attractor" ./cmd/attractor; bash examples/roles/artifact-demo.sh "$$tmp/attractor" "$$tmp/demo"

.PHONY: builder-link-demo
builder-link-demo:
	@set -eu; tmp=$$(mktemp -d); trap 'rm -rf "$$tmp"' EXIT; $(GO) build -o "$$tmp/attractor" ./cmd/attractor; bash examples/roles/builder-link-demo.sh "$$tmp/attractor" "$$tmp/demo"

.PHONY: pack-demo
pack-demo:
	@set -eu; tmp=$$(mktemp -d); trap 'rm -rf "$$tmp"' EXIT; $(GO) build -o "$$tmp/attractor" ./cmd/attractor; bash examples/evidence/pack-demo.sh "$$tmp/attractor" "$$tmp/demo"
