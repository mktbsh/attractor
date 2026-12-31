#!/usr/bin/env bash
# This is accounting/CLI verification, not a model or leaderboard comparison.
set -euo pipefail
bin="$(realpath "${1:?attractor}")"
root="$(realpath -m "${2:?new output directory}")"; mkdir -m 700 "$root"
sha(){ printf '%s' "$1" | sha256sum | cut -d' ' -f1; }
jq -n --arg env "$(sha fixture-image)" --arg a "$(sha task-a)" --arg b "$(sha task-b)" --arg grade "$(sha fixture-grader)" '{
 schema:1,dataset:"accounting-fixture",revision:"v1",mode:"deterministic-fixture",model:"fixture",effort:"none",environment_sha256:$env,cost_basis:"unavailable",wall_ms:30000,token_cap:0,repetitions:1,
 baseline:{id:"baseline",revision:"1"},candidate:{id:"candidate",revision:"2"},
 tasks:[{id:"a",input_sha256:$a,grader_sha256:$grade},{id:"b",input_sha256:$b,grader_sha256:$grade}]
}' > "$root/plan.json"
id=$("$bin" benchmark seal -store "$root/store" -input "$root/plan.json" | jq -er .plan)
touch "$root/rows.jsonl"
report(){ "$bin" benchmark report -store "$root/store" -id "$id" -trials "$1"; }
report "$root/rows.jsonl" | jq -e '.baseline.unknown==2 and .candidate.unknown==2 and .paired.delta_low==-1 and .paired.delta_high==1' >/dev/null
# Schema-shaped generated fixtures (not real Harbor runs).
for arm in baseline candidate; do
 version=1; reward=0
 if [[ $arm == candidate ]]; then version=2; reward=1; fi
 for task in a b; do
  [[ $arm != candidate || $task != b ]] || continue # absent result: not zero
  case "$arm/$task" in baseline/a) n=1;; baseline/b) n=2;; candidate/a) n=3;; esac
  jq -n --arg name "$task" --arg chk "$(sha task-"$task")" --arg arm "$arm" --arg ver "$version" --arg trial "00000000-0000-4000-8000-00000000000$n" --argjson reward "$reward" '{
   schema_version:1,id:$trial,task_name:$name,task_checksum:$chk,agent_info:{name:$arm,version:$ver,model_info:{name:"fixture"}},
   agent_result:{n_input_tokens:0,n_output_tokens:0},reward_valid:true,verifier_environment_mode:"separate",verifier_result:{rewards:{reward:$reward}},
   started_at:"2026-01-01T00:00:00Z",finished_at:"2026-01-01T00:00:00.123Z"
  }' > "$root/$arm-$task.json"
  "$bin" benchmark import-harbor -store "$root/store" -id "$id" -arm "$arm" -repeat 1 -input "$root/$arm-$task.json" >> "$root/rows.jsonl"
 done
done
report "$root/rows.jsonl" > "$root/report.json"
jq -e '.baseline.planned==2 and .baseline.failed==2 and .candidate.passed==1 and .candidate.unknown==1 and .paired.candidate_only==1 and .paired.delta_low==0.5 and .paired.delta_high==1 and .candidate.cost_micro_usd_per_success==null' "$root/report.json" >/dev/null
tac "$root/rows.jsonl" > "$root/reversed.jsonl"
report "$root/reversed.jsonl" | cmp - "$root/report.json"
cat "$root/rows.jsonl" "$root/rows.jsonl" > "$root/dup.jsonl"
if report "$root/dup.jsonl" >/dev/null 2>&1; then echo "duplicate accepted" >&2; exit 1; fi
jq '{plan, mode, baseline, candidate, paired}' "$root/report.json"

# A crashed same-model trial can lack agent_result entirely. Do not turn an
# explicit agent timeout into a possible success merely because meters are gone.
jq '.mode="same-model"|.token_cap=500' "$root/plan.json" > "$root/timeout-plan.json"
tid=$("$bin" benchmark seal -store "$root/store" -input "$root/timeout-plan.json" | jq -er .plan)
jq 'del(.agent_result,.verifier_result)|.exception_info={exception_type:"AgentTimeoutError"}' "$root/baseline-a.json" > "$root/timeout.json"
"$bin" benchmark import-harbor -store "$root/store" -id "$tid" -arm baseline -repeat 1 -input "$root/timeout.json" | jq -e '.outcome=="timeout" and (has("tokens")|not)' >/dev/null
