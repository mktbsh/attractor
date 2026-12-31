#!/usr/bin/env bash
# Regrade first-party frozen source bundles only; not a hostile-code sandbox.
set -eu -o pipefail
bin=$(realpath "${1:?path to attractor}"); src=$(cd "$(dirname "$0")" && pwd)
test "$(go env GOVERSION)" = go1.27.5
root=$(mktemp -d); trap 'rm -rf "$root"' EXIT;mkdir "$root/tmp";export TMPDIR="$root/tmp" GOWORK=off GOTOOLCHAIN=local GOSUMDB=off GOPROXY=off CGO_ENABLED=0
sum(){ sha256sum|cut -d' ' -f1; }
id=$("$bin" benchmark seal -store "$root/store" -input "$src/plan.json"|jq -er .plan)
cmp "$root/store/$id.json" "$src/store/$id.json";test "$(sum < "$src/environment.json")" = "$(jq -er .environment_sha256 "$src/plan.json")"; test "$(sum < "$src/lesson.txt")" = "$(jq -er .lesson_sha256 "$src/environment.json")"
jq -es --slurpfile p "$src/plan.json" '([.[]|[.task,.arm,.repeat]]|sort)==([$p[0].tasks[].id as $t|[$p[0].baseline.id,$p[0].candidate.id][] as $a|[$t,$a,1]]|sort)' "$src/rows.jsonl" >/dev/null
"$bin" benchmark report -store "$root/store" -id "$id" -trials "$src/rows.jsonl" |cmp - "$src/report.json"
for task in delivery instrument publication;do
 p="$root/$task-repo"; base64 -d "$src/fixtures/$task.bundle.b64" > "$root/$task.bundle";git clone -q -b main "$root/$task.bundle" "$p"
 test "$(git -C "$p" archive --format=tar HEAD|sum)" = "$(jq -er --arg t "$task" '.tasks[]|select(.id==$t)|.input_sha256' "$src/plan.json")"
 test "$(sum < "$src/fixtures/${task}_test.go.txt")" = "$(jq -er --arg t "$task" '.tasks[]|select(.id==$t)|.grader_sha256' "$src/plan.json")"
 lesson=$(cat "$src/lesson.txt")
 for arm in main reference base lesson;do
   sha=$(git -C "$p" rev-parse "origin/$arm^{commit}"); area="$root/$task-$arm";mkdir "$area"
   if [[ $arm == base || $arm == lesson ]];then
     # Restore immutable brief against the exact starting commit.
     out=$("$bin" brief -repo "$p" -plan "$src/contracts/$task/"*.plan.json -strategy "$arm")
     test "$(jq -er .base <<<"$out")" = "$(git -C "$p" rev-parse HEAD)"
     test "$(jq -er .task <<<"$out")" = "$(git -C "$p" show HEAD:README.md | head -n 1)"
     approach=$(jq -er .slot.approach <<<"$out")
     expected="Implement the supplied requirements.";if [[ $arm == lesson ]];then expected+=" $lesson";fi
     test "$approach" = "$expected"
     obs="$src/observations/$task-$arm.json"
     test "$sha" = "$(jq -er .commit "$obs")";test "$(git -C "$p" show "$sha:solution.go"|sum)" = "$(jq -er .source_sha256 "$obs")"
     row=$(jq -c --arg t "$task" --arg a "$arm" 'select(.task==$t and .arm==$a)' "$src/rows.jsonl")
     jq -e --arg t "$task" --arg a "$arm" --argjson row "$row" --arg h "$(sum < "$obs")" '(.task==$t and .arm==$a and .outcome==$row.outcome and .wall_ms==$row.wall_ms and .wall_ms==((.operator_receipt_upper_utc|fromdateiso8601)-(.operator_dispatched_utc|fromdateiso8601))*1000 and $row.source_sha256==$h and $row.run_id==($t+"-"+$a) and $row.corrections==0 and .wall_ms<=600000 and .wall_ms>=0)' "$obs" >/dev/null
   fi
   git -C "$p" show "$sha:solution.go" > "$area/solution.go";for f in go.mod public_test.go;do git -C "$p" show HEAD:"$f" > "$area/$f";done;cp "$src/fixtures/${task}_test.go.txt" "$area/hidden_test.go"
   if (cd "$area" && go test -json -timeout=12s -count=1 ./...) > "$area/log";then rc=0;else rc=$?;fi
   if [[ $arm == main ]];then test "$rc" = 1;jq -es 'any(.[];.Action=="fail" and .Test=="TestHidden")' "$area/log" >/dev/null;continue;fi
   if [[ $arm == reference ]];then test "$rc" = 0;jq -es 'any(.[];.Action=="pass" and .Test=="TestHidden")' "$area/log" >/dev/null;continue;fi
   jq -es --arg t "$task" --argjson rc "$rc" --slurpfile p "$src/environment.json" --slurpfile o "$obs" '
   def names($action):[.[]|select(.Action==$action)|.Test//""|select(startswith("TestHidden/"))|ltrimstr("TestHidden/")];
   . as $log|(names("run")) as $run|(names("pass")) as $pass|(names("fail")) as $fail|
   ($p[0].negative_labels[$t]|map(. as $key|{key:$key,value:(if ($run|index($key))==null then "unknown" elif ($fail|index($key))!=null then "recurred" elif ($pass|index($key))!=null then "no-recurrence" else "unknown" end)})|from_entries) as $states|
   ($o[0].recurrence==$states and $o[0].exit==$rc and ($run|length)==$o[0].hidden_subtests_run and ($pass|length)==$o[0].hidden_subtests_pass and $o[0].public==any($log[];.Test=="TestExample" and .Action=="pass") and
   $o[0].outcome==(if $rc==0 and all($states[];.=="no-recurrence") and any($log[];.Action=="pass" and .Test=="TestHidden") then "pass" elif $rc!=0 and any($log[];.Action=="fail" and .Test=="TestHidden") then "fail" else "infra" end))
   ' "$area/log" >/dev/null
 done
done
echo "Three paired tasks and six references regraded; frozen lesson, briefs, full cohort and recurrence evidence matched."
