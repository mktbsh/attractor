#!/usr/bin/env bash
# Run on trusted local fixtures only. Needs a built attractor, Go 1.27.5,
# and Git, jq, sha256sum, base64 on Linux.
set -eu -o pipefail
bin=$(realpath "${1:?path to trusted attractor}"); src=$(cd "$(dirname "$0")" && pwd)
test "$(go env GOVERSION)" = go1.27.5
work=$(mktemp -d); trap 'rm -rf "$work"' EXIT
export GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off GOWORK=off CGO_ENABLED=0
# Do not put a go.mod in TMPDIR's own root: Go deliberately ignores it there.
mkdir -p "$work/gotmp"; export TMPDIR="$work/gotmp"
sum() { sha256sum | cut -d' ' -f1; }
for mode in primary secondary; do
  plan="$src/plan.json"; environment="$src/environment.json"
  if [[ $mode == secondary ]]; then plan="$src/plan-fixed.json"; environment="$src/environment-fixed.json"; fi
  id=$("$bin" benchmark seal -store "$work/records" -input "$plan"|jq -er .plan)
  test -f "$src/store/$id.json"; cmp "$work/records/$id.json" "$src/store/$id.json"
  test "$(sum < "$environment")" = "$(jq -er .environment_sha256 "$plan")"
  test "$(base64 -d "$src/protocol.txt.b64" | sum)" = "$(jq -er .protocol_sha256 "$environment")"
  "$bin" benchmark report -store "$work/records" -id "$id" -trials "$src/$mode.jsonl" | cmp "$src/$mode-results.json" -
  while IFS= read -r r; do
    read -r task arm digest <<<"$(jq -r '[.task,.arm,.source_sha256]|join(" ")' <<<"$r")"
    test "$(sum < "$src/artifacts/$task-$arm-$mode.json")" = "$digest"
  done < "$src/$mode.jsonl"
done
for task in windows pointer paging; do
  raw="$work/$task.bundle"; base64 -d "$src/fixtures/$task.bundle.b64" > "$raw"; repo="$work/$task-repo";git clone -q -b main "$raw" "$repo"
  test "$(git -C "$repo" archive --format=tar HEAD | sum)" = "$(jq -er --arg k "$task" '.tasks[]|select(.id==$k)|.input_sha256' "$src/plan.json")"
  test "$(sum < "$src/fixtures/${task}_test.go.txt")" = "$(jq -er --arg k "$task" '.tasks[]|select(.id==$k)|.grader_sha256' "$src/plan.json")"
  for arm in main reference plain brief; do
    area="$work/$task-$arm"; mkdir "$area"; commit=$(git -C "$repo" rev-parse "origin/$arm^{commit}")
    if [[ $arm == plain || $arm == brief ]]; then
      test "$commit" = "$(jq -er .submitted "$src/artifacts/$task-$arm-secondary.json")"
      test "$(git -C "$repo" show "$commit:solution.go"|sum)" = "$(jq -er .source_sha256 "$src/artifacts/$task-$arm-secondary.json")"
    fi
    git -C "$repo" show HEAD:go.mod > "$area/go.mod";git -C "$repo" show HEAD:public_test.go > "$area/public_test.go"
    git -C "$repo" show "$commit:solution.go" > "$area/solution.go";cp "$src/fixtures/${task}_test.go.txt" "$area/operator_test.go"
    if [[ $arm == main ]]; then
      if (cd "$area" && go test -count=1 -timeout=12s ./...) > "$area/log" 2>&1; then exit 1; fi
      grep -Fq 'panic: not implemented' "$area/log"
    else
      (cd "$area" && go test -count=1 -timeout=12s ./...)
    fi
  done
done
echo 'Archived primary (6 infrastructure failures); reproduced corrected gates: 3 negative, 3 positive references, 6 submissions.'
