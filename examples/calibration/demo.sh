#!/usr/bin/env bash
# One trusted Go package, known answer and empty implementation. No model or
# uploaded/private code. Requires Bash, Git coreutils, jq, Go, and the CLI.
set -euo pipefail
bin=$(realpath "${1:?compiled CLI}");o=$(realpath -m "${2:?new output}");mkdir -m 700 "$o";store="$o/store"
sha(){ sha256sum "$1"|cut -d' ' -f1; }
printf 'module lab.invalid/cal\n\ngo 1.27.5\n' > "$o/go.mod"
cat > "$o/grade_test.go" <<'GO'
package cal
import "testing"
func TestKnown(t *testing.T) { if Code()!=3 {t.Error("ATTRACTOR_NEGATIVE:code-mismatch")} }
GO
printf 'package cal\nfunc Code()int{return 3}\n' > "$o/positive.go"
printf 'package cal\nfunc Code()int{return 0}\n' > "$o/negative.go"
for mode in broken fixed;do
  printf '%s\n' "Go $(go env GOVERSION), trusted offline command; TMPDIR=$mode, single package, -count=1 -run ^TestKnown$" > "$o/$mode.env"
  envsha=$(sha "$o/$mode.env"); checker=$(sha "$o/grade_test.go"); negative=$(sha "$o/negative.go"); positive=$(sha "$o/positive.go")
  jq -n --arg env "$envsha" --arg chk "$checker" --arg src "$negative" '{schema:1,dataset:"go-calibration",revision:"1",mode:"deterministic-fixture",model:"fixture",effort:"none",environment_sha256:$env,cost_basis:"unavailable",wall_ms:60000,token_cap:0,repetitions:1,baseline:{id:"plain",revision:"v1"},candidate:{id:"brief",revision:"v1"},tasks:[{id:"code",input_sha256:$src,grader_sha256:$chk}]}' > "$o/$mode-plan.json"
  plan=$("$bin" benchmark seal -store "$store" -input "$o/$mode-plan.json"|jq -er .plan)
  jq -n --arg p "$plan" --arg env "$envsha" --arg chk "$checker" --arg pos "$positive" --arg neg "$negative" '{schema:1,benchmark_plan:$p,environment_sha256:$env,task:"code",checker_sha256:$chk,positive_source_sha256:$pos,negative_source_sha256:$neg,package:"lab.invalid/cal",test:"TestKnown",negative_signal:"ATTRACTOR_NEGATIVE:code-mismatch"}' > "$o/$mode-contract.json"
  id=$("$bin" calibration seal -store "$store" -input "$o/$mode-contract.json"|jq -er .contract)
  for role in positive negative;do
    d="$o/$mode-$role";mkdir -p "$d/tmp";cp "$o/go.mod" "$o/grade_test.go" "$d/";cp "$o/$role.go" "$d/solution.go"
    tmp="$d/tmp"; [[ $mode == fixed ]] || tmp="$d" # intentionally recreate ignored go.mod incident
    if (cd "$d" && TMPDIR="$tmp" GOWORK=off GOPROXY=off GOSUMDB=off GOTOOLCHAIN=local go test -json -count=1 -run '^TestKnown$' ./...) > "$d/trace" 2> "$d/diagnostic"; then rc=0; else rc=$?; fi
    src=$(sha "$o/$role.go");jq -n --arg id "$id" --arg e "$envsha" --arg c "$checker" --arg s "$src" --argjson exit "$rc" '{contract:$id,environment_sha256:$e,checker_sha256:$c,source_sha256:$s,exit:$exit}' > "$d/binding"
    "$bin" calibration observe -store "$store" -contract "$id" -role "$role" -binding "$d/binding" -trace "$d/trace" > "$d/observation"
  done
  "$bin" calibration dispatch -store "$store" -contract "$id" -positive "$(jq -er .observation "$o/$mode-positive/observation")" -negative "$(jq -er .observation "$o/$mode-negative/observation")" > "$o/$mode-dispatch.json"
  jq -n --arg p "$plan" --arg s "$(sha "$o/positive.go")" '{plan:$p,task:"code",repeat:1,arm:"plain",outcome:"pass",source_sha256:$s,run_id:"fixture-1"}' | jq -c . > "$o/$mode-row"
  report(){ "$bin" calibration report -store "$store" -contract "$id" -trials "$o/$mode-row" "$@"; }
  report |jq -e '.report.baseline.passed==0 and .report.baseline.unverified==1 and .report.candidate.unreported==1' >/dev/null
  if [[ $mode == broken ]]; then
    jq -e '.ready==false and .ticket==null' "$o/$mode-dispatch.json" >/dev/null
  else
    ticket=$(jq -er 'select(.ready==true)|.ticket' "$o/$mode-dispatch.json")
    report -ticket "$ticket"|jq -e '.report.baseline.unverified==1' >/dev/null
    # New, distinct post-ticket execution. Never stamp the older untagged row.
    trial="$o/submitted-after-dispatch";mkdir -p "$trial/tmp";cp "$o/go.mod" "$o/grade_test.go" "$trial/"
    printf 'package cal\nfunc Code()int{return 1+2}\n' > "$trial/solution.go";printf '%s\n' "$ticket" > "$trial/dispatch_ticket"
    (cd "$trial" && TMPDIR="$trial/tmp" GOWORK=off GOPROXY=off GOSUMDB=off GOTOOLCHAIN=local go test -json -count=1 -run '^TestKnown$' ./...) > "$trial/go-test.jsonl"
    jq -es 'any(.[]; .Action=="pass" and .Package=="lab.invalid/cal" and .Test=="TestKnown")' "$trial/go-test.jsonl" >/dev/null
    jq -cn --arg p "$plan" --arg t "$(cat "$trial/dispatch_ticket")" --arg s "$(sha "$trial/go-test.jsonl")" '{plan:$p,task:"code",repeat:1,arm:"plain",outcome:"pass",source_sha256:$s,run_id:"post-ticket-run",dispatch_ticket:$t}' > "$o/$mode-row"
    report -ticket "$ticket" |jq -e '.report.baseline.passed==1 and .report.candidate.unknown==1' >/dev/null
    other=$(jq -er .contract "$o/broken-positive/binding")
    if "$bin" calibration report -store "$store" -contract "$other" -ticket "$ticket" -trials "$o/$mode-row" >/dev/null 2>&1;then echo 'cross-plan ticket accepted' >&2;exit 1;fi
  fi
done
echo '4 control executions + 1 new post-ticket submission: original TMPDIR-root failure blocked, repaired 2-control gate ready. Unbound or pre-ticket rows not promoted.'
