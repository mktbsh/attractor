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
# Workload, grader tests, public input and budgets cannot change in an amendment.
jq -es '.[0] as $a|.[1] as $b|($a|del(.environment_sha256,.revision))==($b|del(.environment_sha256,.revision))' "$src/plan.json" "$src/plan-fixed.json" >/dev/null
jq -es '.[0] as $a|.[1] as $b|($a|del(.checker_sha256))==($b|del(.checker_sha256,.original_plan,.reason)) and ($a.checker_sha256!=$b.checker_sha256)' "$src/environment.json" "$src/environment-fixed.json" >/dev/null
for mode in primary secondary; do
  plan="$src/plan.json"; environment="$src/environment.json"
  if [[ $mode == secondary ]]; then plan="$src/plan-fixed.json"; environment="$src/environment-fixed.json"; fi
  id=$("$bin" benchmark seal -store "$work/records" -input "$plan"|jq -er .plan)
  if [[ $mode == primary ]]; then test "$id" = "$(jq -er .original_plan "$src/environment-fixed.json")";fi
  test -f "$src/store/$id.json"; cmp "$work/records/$id.json" "$src/store/$id.json"
  test "$(sum < "$environment")" = "$(jq -er .environment_sha256 "$plan")"
  test "$(base64 -d "$src/protocol.txt.b64" | sum)" = "$(jq -er .protocol_sha256 "$environment")"
  # These published captures contain all six submitted slots; unlike the
  # general-purpose benchmark, losing one capture is an integrity error here.
  jq -es --slurpfile p "$plan" '([.[]|[.task,.arm,.repeat]]|sort)==([$p[0].tasks[].id as $t|[$p[0].baseline.id,$p[0].candidate.id][] as $a|[$t,$a,1]]|sort)' "$src/$mode.jsonl" >/dev/null
  "$bin" benchmark report -store "$work/records" -id "$id" -trials "$src/$mode.jsonl" | cmp "$src/$mode-results.json" -
  while IFS= read -r r; do
    read -r task arm digest <<<"$(jq -r '[.task,.arm,.source_sha256]|join(" ")' <<<"$r")"
    artifact="$src/artifacts/$task-$arm-$mode.json"
    test "$(sum < "$artifact")" = "$digest"
    jq -e --argjson r "$r" --arg m "$mode" '(.task==$r.task and .arm==$r.arm and .analysis==$m and .elapsed_to_ack_ms==$r.wall_ms and .outcome==$r.outcome and $r.repeat==1 and $r.corrections==0 and $r.run_id==($m+"-"+.task+"-"+.arm)) and (.elapsed_to_ack_ms==((.operator_received_before_utc|fromdateiso8601)-(.dispatch_utc|fromdateiso8601))*1000)' "$artifact" >/dev/null
  done < "$src/$mode.jsonl"
done
for task in windows pointer paging; do
  for participant in plain brief; do
    jq -es 'def identity: {task,arm,submitted,source_sha256,dispatch_utc,operator_received_before_utc,elapsed_to_ack_ms}; (.[0]|identity)==(.[1]|identity) and .[0].outcome=="infra" and .[1].outcome=="pass"' "$src/artifacts/$task-$participant-primary.json" "$src/artifacts/$task-$participant-secondary.json" >/dev/null
  done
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
