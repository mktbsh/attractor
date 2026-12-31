#!/usr/bin/env bash
set -euo pipefail
# Real executable contract test on a trusted, deterministic fixture. Not a sandbox test.
bin="$(realpath "${1:?built attractor CLI}")"
root="$(realpath -m "${2:?new output directory}")"
mkdir -m 700 "$root"
repo="$root/repo"
git init -q "$repo"
git -C "$repo" config user.name "Attractor fixture"
git -C "$repo" config user.email "attractor@example.invalid"
git -C "$repo" config commit.gpgSign false
cat > "$repo/go.mod" <<'EOF'
module example.invalid/fixture

go 1.24
EOF
cat > "$repo/port.go" <<'EOF'
package fixture
const Port=8080
func Address() int { return Port }
EOF
git -C "$repo" add .
git -C "$repo" commit -qm baseline
base="$(git -C "$repo" rev-parse HEAD)"
go_bin="$(realpath "$(command -v go)")"
# Create a reviewer-owned executable test fixture script with fixed expected assertion.
# Go tests are authored OUTSIDE the candidate; only production source is checked.
cat > "$root/checker" <<EOF
#!/bin/sh
set -eu
cd "\$1"
export GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off GOWORK=off CGO_ENABLED=0
export GOCACHE="$root/go-cache" GOENV=off
# Only the fixed sample's two production files are accepted by this particular checker.
# Reject candidate test fixtures, extra packages, go.mod directives, and workspaces;
# a real checker must review its domain-specific trust boundary.
if [ "\$(cat go.mod)" != "\$(printf 'module example.invalid/fixture\\n\\ngo 1.24')" ]; then
  printf '{"unknown":true,"signal":"unexpected-module"}'
  exit 0
fi
set -- ./*
if [ "\$#" -ne 2 ] || [ ! -f port.go ] || [ ! -f go.mod ]; then
  printf '{"unknown":true,"signal":"unexpected-files"}'
  exit 0
fi
cat > independent_test.go <<'TEST'
package fixture
import "testing"
func TestContract(t *testing.T) { if Address()!=443 { t.Fatalf("address contract: got %d",Address()) } }
TEST
if "$go_bin" test -count=1 -run '^TestContract$' ./... >result.log 2>&1; then
  printf '{"value":true,"signal":"contract-passed","facts":[{"id":"transport","value":"https"}]}'
elif grep -q 'address contract: got 8080' result.log; then
  printf '{"value":false,"signal":"address-mismatch","facts":[{"id":"shared-default-port","value":"8080"},{"id":"transport","value":"http"}]}'
else
  printf '{"unknown":true,"signal":"build-or-test-error"}'
fi
EOF
chmod 700 "$root/checker"
pin="$(sha256sum "$root/checker" | cut -d' ' -f1)"
# Use trusted fixture only. External execution is authorized on this exact checker.
jq -n --arg b "$base" --arg s "$pin" '{schema:1,task:"Expose TLS address 443",base:$b,external:{checker_sha256:$s,mode:"trusted-local",environment:"fixture-go-local",timeout_seconds:60},checks:[{id:"unit",path:"port.go",pointer:"",equals:true}],concepts:[{id:"address-contract",version:1,definition:"Alternative implementations fail the same independent assertion when port remains 8080.",check:"unit",min_strategies:2,refutation:"A passing branch without changing the shared default port refutes the hypothesis."}],slots:[{strategy:"cache",approach:"memoize address"},{strategy:"retry",approach:"recompute via loop"}]}' > "$root/plan.json"
plan="$("$bin" seal -plan "$root/plan.json" -out "$root/records" | jq -er .plan)"
"$bin" fork -repo "$repo" -base "$base" -out "$root/lines" cache retry
cat > "$root/lines/cache/port.go" <<'EOF'
package fixture
const Port=8080
var cached = Port
func Address() int { return cached }
EOF
cat > "$root/lines/retry/port.go" <<'EOF'
package fixture
const Port=8080
func Address() int { v:=0; for i:=0;i<2;i++{v=Port}; return v }
EOF
for s in cache retry; do git -C "$root/lines/$s" commit -qam "$s alternative"; done
c="$(git -C "$root/lines/cache" rev-parse HEAD)"
r="$(git -C "$root/lines/retry" rev-parse HEAD)"
jq -n --arg c "$c" --arg r "$r" '{cache:$c,retry:$r}' > "$root/bindings.json"
auth=(-repo "$repo" -allow-evaluator -checker "$root/checker")
if "$bin" run -repo "$repo" -plan "$plan" -bindings "$root/bindings.json" -evidence "$root/records" > /dev/null 2>&1; then echo "unauthorized evaluator ran" >&2;exit 1;fi
receipt="$("$bin" run "${auth[@]}" -plan "$plan" -bindings "$root/bindings.json" -evidence "$root/records" | jq -er .receipt)"
jq -e '.attractor_candidates[0].common_constraints|any(.id=="shared-default-port" and .value=="8080")' "$receipt" >/dev/null
printf '%s\n' '{"strategy":"port","approach":"change the shared constant only","intervention":{"control":"cache","path":"port.go","hypothesis":"The shared default port, not implementation approach, explains the observed failure."}}' > "$root/intervention.json"
extended="$("$bin" extend "${auth[@]}" -receipt "$receipt" -slot "$root/intervention.json" -out "$root/records" |jq -er .plan)"
"$bin" fork -repo "$repo" -base "$c" -out "$root/treatment" port
sed -i 's/Port=8080/Port=443/' "$root/treatment/port/port.go"
git -C "$root/treatment/port" commit -qam "one constant"
after="$(git -C "$root/treatment/port" rev-parse HEAD)"
jq --arg t "$after" '.port=$t' "$root/bindings.json" > "$root/extended-bindings.json"
result="$("$bin" run "${auth[@]}" -plan "$extended" -bindings "$root/extended-bindings.json" -evidence "$root/records" | jq -er .receipt)"
"$bin" replay "${auth[@]}" -receipt "$result" > "$root/replay.json"
jq -e '.comparisons[0].outcome=="recovered" and .lines[2].assessment=="eligible-for-human-review"' "$root/replay.json" >/dev/null
test "$(git -C "$repo" rev-parse HEAD)" = "$base"
jq '{evaluator,attractor_candidates,comparisons,lines:[.lines[]|{strategy,assessment}]}' "$root/replay.json"
