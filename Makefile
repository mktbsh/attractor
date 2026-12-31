GO ?= go
.PHONY: verify test demo
test:
	$(GO) test -race ./...
verify: test
	test -z "$$(gofmt -l cmd internal)"
	$(GO) vet ./...
	$(GO) build ./...
demo:
	@set -eu; tmp=$$(mktemp -d); $(GO) build -o "$$tmp/attractor" ./cmd/attractor; bash examples/routing/demo.sh "$$tmp/attractor" "$$tmp/demo"

.PHONY: executable-demo
executable-demo:
	@set -eu; tmp=$$(mktemp -d); $(GO) build -o "$$tmp/attractor" ./cmd/attractor; bash examples/executable/demo.sh "$$tmp/attractor" "$$tmp/demo"
