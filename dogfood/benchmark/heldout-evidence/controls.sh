#!/usr/bin/env bash
set -eu -o pipefail
src=$(cd "$(dirname "$0")" && pwd);bin=$(realpath "${1:?compiled attractor}");w=$(mktemp -d);trap 'rm -rf "$w"' EXIT
if bash "$src/negative-replay.sh" /bin/false > "$w/badbinary" 2>&1;then echo 'unusable CLI incorrectly passed' >&2;exit 1;fi
grep -Fxq E_POSITIVE_CONTROL_FAILED "$w/badbinary"
# Test semantic recurrence with a real deliberate definite decision and panic,
# not merely synthetic JSON. None of these diagnostic controls are score rows.
base64 -d "$src/fixtures/delivery.bundle.b64" > "$w/repo.bundle";git clone -q -b main "$w/repo.bundle" "$w/demo";cp "$src/fixtures/delivery_test.go.txt" "$w/demo/hidden_test.go"
mkdir "$w/tmp";export TMPDIR="$w/tmp" GOWORK=off GOTOOLCHAIN=local GOSUMDB=off GOPROXY=off CGO_ENABLED=0
for run in wrong panic skip;do
 cd "$w/demo";git show HEAD:solution.go > solution.go
 case "$run" in wrong) sed -i 's/return "unknown"/return "success"/' solution.go;;panic) sed -i 's/return "unknown"/panic("instrument fault")/' solution.go;;skip) git show origin/reference:solution.go > solution.go;sed -i 's/func TestExample(t \*testing.T){/func TestExample(t *testing.T){t.Skip("fixture");/' public_test.go;;esac
 rc=0;go test -json -timeout=12s -count=1 ./... > "$w/log" || rc=$?
 jq -es --arg task delivery --argjson rc "$rc" --argjson negative '["transport-only"]' --slurpfile policy "$src/case-catalog.json" -f "$src/regrade.jq" "$w/log" > "$w/score"
 case "$run" in wrong) jq -e '.states["transport-only"]=="recurred" and .outcome=="fail"' "$w/score" >/dev/null;;panic) jq -e '.states["transport-only"]=="unknown" and .outcome!="pass"' "$w/score" >/dev/null;;skip) jq -e '.public==false and .outcome!="pass"' "$w/score" >/dev/null;;esac
done
echo 'Unusable tool, panic and skipped public test cannot supply success; real definite assertion counted.'
