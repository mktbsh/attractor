#!/usr/bin/env bash
# Actual deterministic six-role operator fixture. Not independent AI workers.
# Run setup with the pre-change binary, then review with the new binary.
set -euo pipefail
bin="$(realpath "${1:?binary}")"; root="$(realpath -m "${2:?fixture directory}")"; phase="${3:-all}"
repo="$root/source"; store="$root/store"; review="$root/review"
role(){ "$bin" role "$@" -store "$store"; }
reject(){ if "$@" > "$root/rejected.stdout" 2> "$root/rejected.stderr"; then echo "Unexpected success: $*" >&2; exit 9; fi; }
hash(){ sha256sum "$1"|cut -d' ' -f1; }
htext(){ printf '%s' "$1"|sha256sum|cut -d' ' -f1; }
count(){ if test -e "$root/count"; then wc -c < "$root/count"; else echo 0; fi; }
view(){ role view -id "$1" -role "$2" > "$root/$2.view"; }
submission(){
 local r="$1" k="$2" statement="$3" commit="${4:-}" ev="${5:-}" judge="${6:-}" falsifier="${7:-}" horizon="${8:-}"
 jq --arg k "$k" --arg statement "$statement" --arg c "$commit" --arg ev "$ev" --arg j "$judge" --arg f "$falsifier" --arg h "$horizon" '{view,role:.assignment_view.assignment.role,principal:.assignment_view.assignment.principal,context:.assignment_view.assignment.context,reads:.assignment_view.allowed,state:"submitted",kind:$k,statement:$statement,commit:$c,evidence:$ev,judgment:$j,falsifier:$f,horizon:$h,usage:{calls:0,tokens:0,seconds:0}}' "$root/$r.view" > "$root/$r.sub"
}
submit(){ role submit -id "$1" -repo "$review" -input "$root/$2.sub"; }
advance(){
 local id="$1";shift
 printf '%s\n' "$@" | jq -Rsc '{submissions:split("\n")|map(select(length>0))}' > "$root/close.json"
 role advance -id "$id" -input "$root/close.json"
}
if [[ "$phase" == all || "$phase" == setup ]]; then
 mkdir -m700 "$root"
 git init -q --template= "$repo"; git -C "$repo" config user.name 'Attractor fixture'; git -C "$repo" config user.email 'attractor@example.invalid'; git -C "$repo" config commit.gpgSign false
 printf 8080 > "$repo/port.txt"; printf normal > "$repo/label.txt"; printf baseline > "$repo/implementation.txt"
 git -C "$repo" add .; git -C "$repo" commit -qm base; base="$(git -C "$repo" rev-parse HEAD)"
 "$bin" fork -repo "$repo" -base "$base" -out "$root/lines" cache retry
 for w in cache retry; do
  line="$root/lines/$w"; printf '%s' "$w" > "$line/implementation.txt"; git -C "$line" commit -qam "$w"
  git -C "$line" rev-parse HEAD > "$root/$w-base"
  git -C "$repo" branch "$w-base" "$(cat "$root/$w-base")"
 done
 # The private marker measures actual checker launches. Fault injection is
 # used only in negative controls, not the paired positive comparison.
 cat > "$root/checker" <<EOF
#!/bin/sh
set -eu
printf x >> "$root/count"
cat >/dev/null
if test -e "$root/fault"; then
 case "\$(cat "$root/fault")" in
  exit) exit 3;;
  malformed) printf 'invalid'; exit 0;;
  nonboolean) printf '{"value":42,"signal":"port"}'; exit 0;;
  fail) printf '{"value":false,"signal":"port"}'; exit 0;;
 esac
fi
if [ "\$(cat "\$1/port.txt")" = 443 ];then
 printf '{"value":true,"signal":"port","facts":[{"id":"checked-port","value":"443"}]}'
else
 printf '{"value":false,"signal":"port"}'
fi
EOF
 chmod 700 "$root/checker"
 jq -n --arg b "$base" --arg sha "$(hash "$root/checker")" --arg env "$(htext 'trusted local fixture')" --arg f "$(htext 8080)" --arg t "$(htext 443)" --arg c "$(cat "$root/cache-base")" --arg r "$(cat "$root/retry-base")" '{
 schema:1,task:"Frozen controlled port experiment",base:$b,oracle:{checker_sha256:$sha,environment_sha256:$env,mode:"trusted-local"},
 budget:{timeout_seconds:5,max_executions:8},checks:[{id:"port",required:true,expected:true,description:"port equals 443"}],
 worlds:[{id:"cache",strategy:"cache implementation",baseline:$c},{id:"retry",strategy:"retry implementation",baseline:$r}],
 hypothesis:{id:"port-effect",variable:"default-port",outcome_check:"port",from:$f,to:$t,control_path:"port.txt",sham_path:"label.txt",claim:"Change only port",refutation:"A contradictory pattern challenges this claim."}}' > "$root/contract.json"
 contract="$("$bin" experiment seal -store "$store" -contract "$root/contract.json"|jq -er .contract)"
 jq -n --arg base "$base" --arg exp "$contract" '{
 schema:1,task:"Review a direct-child candidate under the frozen port check",scope:("contract:"+$exp),base:$base,experiment:$exp,knowledge:[],
 assignments: (["navigator","theorist","foresight","builder","verifier","adversary"]|map(. as $role | {role:$role,principal:("fixture-"+$role),context:("context-"+$role),budget:{calls:10,tokens:1000,seconds:120}}))}' > "$root/plan.json"
 p="$(role seal -repo "$repo" -input "$root/plan.json"|jq -er .plan)"
 git clone -q --no-local "$repo" "$review"
 o1="$(role open -id "$p"|jq -er .open)"; view "$o1" navigator
 submission navigator frame 'Frozen required port check.'
 n="$(submit "$o1" navigator|jq -er .submission)"
 o2="$(advance "$o1" "$n"|jq -er .open)"; view "$o2" theorist; view "$o2" foresight
 submission theorist hypothesis 'The selected port affects the checker.' '' '' '' 'A failed candidate challenges the expected behavior.'
 t="$(submit "$o2" theorist|jq -er .submission)"
 submission foresight scenario 'Scenario: selected port should pass.' '' '' '' 'check:port=fail' 'selected review checkpoint'
 f="$(submit "$o2" foresight|jq -er .submission)"
 o3="$(advance "$o2" "$t" "$f"|jq -er .open)"; view "$o3" builder
 cat > "$root/worker" <<'EOF'
#!/bin/sh
set -eu
test "$(cat port.txt)" = 8080
test "$(git rev-list --count HEAD)" = 1
printf 443 > port.txt
EOF
 chmod 700 "$root/worker"
 printf '{"paths":["port.txt"]}' > "$root/paths.json"
 grant="$(role worker-builder-grant -id "$(jq -er .view "$root/builder.view")" -repo "$repo" -input "$root/paths.json" -worker-sha256 "$(hash "$root/worker")" -operator fixture-operator -timeout-seconds 5 -output-bytes 8192 -allow|jq -er .grant)"
 role worker-builder-run -id "$grant" -repo "$repo" -worker "$root/worker" -allow > "$root/builder-receipt.json"
 receipt="$(jq -er 'select(.status=="candidate-recorded")|.builder_receipt' "$root/builder-receipt.json")"
 candidate="$(jq -er .candidate_commit "$root/builder-receipt.json")"
 tree="$(jq -er .candidate_tree "$root/builder-receipt.json")"
 role worker-builder-export -id "$receipt" -out "$root/candidate.bundle" >/dev/null
 git -C "$review" bundle verify "$root/candidate.bundle" >/dev/null 2>&1
 git -C "$review" fetch -q "$root/candidate.bundle" refs/heads/attractor-candidate:refs/heads/candidate
 role worker-builder-verify -id "$receipt" -repo "$review"|jq -e '.git_verification=="verified-imported-candidate"' >/dev/null
 test "$(git -C "$repo" rev-parse HEAD)" = "$base"
 test "$(cat "$repo/port.txt")" = 8080
 test "$(git -C "$review" rev-parse "$candidate^")" = "$base"
 test "$(git -C "$review" show "$candidate:port.txt")" = 443
 submission builder artifact 'Imported controller-created direct-child candidate.' "$candidate"
 b="$(submit "$o3" builder|jq -er '.submission')"
 o4="$(advance "$o3" "$b"|jq -er .open)"
 view "$o4" verifier; view "$o4" adversary
 submission adversary challenge 'No counterexample in this scripted challenge; not proof of independent authorship.' "$candidate" '' pass
 # Deliberately attempt the old experiment-only route. The artifact is not
 # a descendant of cache baseline, so it MUST NOT be a valid treatment.
 test "$(count)" -eq 0
 jq -n --arg c "$candidate" '{trials:[{world:"cache",arm:"treatment",commit:$c}]}' > "$root/bindings.json"
 old="$("$bin" experiment run -store "$store" -repo "$review" -id "$contract" -bindings "$root/bindings.json" -checker "$root/checker" -allow-evaluator|jq -er .result)"
 test "$(count)" -eq 2
 role observation -id "$o4" -role verifier -result "$old" > "$root/old-observation.json"
 jq -e --arg c "$candidate" '.commit==$c and .judgment=="unknown" and (.checks|length)==1 and .checks[0].executed==false and .checks[0].proof.valid==false' "$root/old-observation.json" >/dev/null
 submission verifier observation 'Old route: no observation on direct-child candidate.' "$candidate" "$old" unknown
 v="$(submit "$o4" verifier|jq -er '.submission')"; a="$(submit "$o4" adversary|jq -er .submission)"
 oldclose="$(advance "$o4" "$v" "$a"|jq -er .close)"
 role inspect -id "$oldclose" > "$root/old-close.json"
 jq -e '.decision=="inconclusive" and ([.stages[].rows[]]|length)==6' "$root/old-close.json" >/dev/null
 jq -n --arg base "$base" --arg candidate "$candidate" --arg tree "$tree" --arg stage "$o4" --arg builder "$b" --arg receipt "$receipt" --arg contract "$contract" --arg old "$old" --arg close "$oldclose" '{schema:1,base:$base,candidate:$candidate,tree:$tree,stage:$stage,builder:$builder,builder_receipt:$receipt,contract:$contract,old_result:$old,old_close:$close,baseline:{accepted:false,judgment:"unknown",decision:"inconclusive",checker_launches:2,candidate_checker_attempts:0}}' > "$root/measurement.json"
 printf 'Baseline: 2 actual checker launches on fixed baselines, 0 candidate attempts; direct-child candidate unknown, six-role close inconclusive.\n'
fi
if [[ "$phase" == setup ]]; then exit 0; fi
if [[ "$phase" != all && "$phase" != review ]]; then echo 'phase must be all/setup/review' >&2; exit 2; fi
# New path added after the baseline-only fixture runs.
m="$root/measurement.json"; o4="$(jq -er .stage "$m")"; candidate="$(jq -er .candidate "$m")"; tree="$(jq -er .tree "$m")"
base="$(jq -er .base "$m")"
test "$(count)" -eq 2
before="$(find "$store" -type f | wc -l)"
# Dispatch must reject all unapproved or ambiguous selections before I/O.
reject role artifact-observe -id "$o4" -repo "$review" -checker "$root/checker"
reject role artifact-observe -id "$o4" -id "$o4" -repo "$review" -checker "$root/checker" -allow-evaluator
reject role artifact-observe -id "$o4" -repo "$review" -checker "$root/checker" -allow-evaluator -role adversary
reject role artifact-observe -id "$o4" -repo "$review" -checker "$root/checker" -allow-evaluator -launcher "$root/checker"
reject role artifact-observe -id "$o4" -repo "$repo" -checker "$root/checker" -allow-evaluator
cp "$root/checker" "$root/drifted"; printf '\n# digest mismatch' >> "$root/drifted"; chmod 700 "$root/drifted"
reject role artifact-observe -id "$o4" -repo "$review" -checker "$root/drifted" -allow-evaluator
test "$(find "$store" -type f | wc -l)" -eq "$before"; test "$(count)" -eq 2
# The actual selected artifact is imported in a separate Git repository.
# Dirty worktree must not affect committed snapshot checks.
printf dirty > "$review/port.txt"
role artifact-observe -id "$o4" -repo "$review" -checker "$root/checker" -allow-evaluator > "$root/artifact.json"
r="$(jq -er 'select(.scope=="single-artifact" and .judgment=="pass" and .executions==1 and .assessment=="not-submitted")|.result' "$root/artifact.json")"
test "$(count)" -eq 3
test "$(find "$store" -type f | wc -l)" -eq "$((before+2))"
jq -e --arg c "$candidate" --arg t "$tree" --arg o "$o4" --arg b "$(jq -er .builder "$m")" '.commit==$c and .tree==$t and .open==$o and .builder_submission==$b' "$root/artifact.json" >/dev/null
role artifact-inspect -id "$r" > "$root/artifact-inspect.json"
cmp "$root/artifact.json" "$root/artifact-inspect.json"
role progress -id "$o4"|jq -e '.state=="open" and .stage==4' >/dev/null
role observation -id "$o4" -role verifier -result "$r" > "$root/new-observation.json"
jq -e --arg c "$candidate" '.commit==$c and .judgment=="pass" and .knowledge_relation=="bound-selected-review-stage" and (.checks|length)==1 and .checks[0].executed==true and (.checks[0]|has("proof")|not)' "$root/new-observation.json" >/dev/null
reject role observation -id "$o4" -role adversary -result "$r"
submission verifier observation 'Required check observed on exact selected direct-child artifact.' "$candidate" "$r" pass
# Explicit manual review declaration; the independent checker did not submit.
cp "$root/verifier.sub" "$root/verifier.good"
jq '.judgment="fail"' "$root/verifier.good" > "$root/verifier.sub"
submit "$o4" verifier|jq -e '.assessment.state=="contaminated"' >/dev/null
mv "$root/verifier.good" "$root/verifier.sub"
v="$(submit "$o4" verifier|jq -er 'select(.assessment.state=="submitted")|.submission')"
a="$(submit "$o4" adversary|jq -er 'select(.assessment.state=="submitted")|.submission')"
newclose="$(advance "$o4" "$v" "$a"|jq -er .close)"
role inspect -id "$newclose" > "$root/new-close.json"
jq -e '.decision=="eligible-for-human-review" and .stages[3].scenario.state=="not-observed" and ([.stages[].rows[]]|length)==6 and .separation=="procedural-unverified"' "$root/new-close.json" >/dev/null
test "$(count)" -eq 3
# Failed, malformed, nonboolean and observed fail are different outcomes.
for fault in exit malformed nonboolean fail; do
 printf '%s' "$fault" > "$root/fault"
 role artifact-observe -id "$o4" -repo "$review" -checker "$root/checker" -allow-evaluator > "$root/$fault.json"
 x="$(jq -er .result "$root/$fault.json")"; role artifact-inspect -id "$x" >/dev/null
 judge=unknown; if [[ "$fault" == fail ]]; then judge=fail; fi
 jq -e --arg j "$judge" '.judgment==$j and .executions==1' "$root/$fault.json" >/dev/null
 submission verifier observation 'Observed negative control.' "$candidate" "$x" "$judge"
 nv="$(submit "$o4" verifier|jq -er .submission)"
 nc="$(advance "$o4" "$nv" "$a"|jq -er .close)"
 decision=inconclusive; if [[ "$fault" == fail ]]; then decision=blocked-by-observed-or-reported-failure; fi
 role inspect -id "$nc"|jq -e --arg d "$decision" '.decision==$d' >/dev/null
done
rm "$root/fault"
test "$(count)" -eq 7
# Identical candidate under an alternate Builder declaration is NOT the
# same selected close. A valid prior artifact receipt cannot cross the fence.
o3="$(jq -er '.stages[2].open' "$root/new-close.json")"
submission builder artifact 'Alternate declaration selecting same commit.' "$candidate"
otherb="$(submit "$o3" builder|jq -er .submission)"
other="$(advance "$o3" "$otherb"|jq -er .open)"
test "$other" != "$o4"
reject role observation -id "$other" -role verifier -result "$r"
view "$other" verifier
submission verifier observation 'Attempt to reuse other review stage receipt.' "$candidate" "$r" pass
submit "$other" verifier|jq -e '.assessment.state=="contaminated"' >/dev/null
test "$(count)" -eq 7
# Baseline immutable close still reproduces exactly, not overwritten.
role inspect -id "$(jq -er .old_close "$m")" > "$root/old-replayed.json"
cmp "$root/old-close.json" "$root/old-replayed.json"
test "$(git -C "$repo" rev-parse HEAD)" = "$base"; test "$(cat "$repo/port.txt")" = 8080
jq --arg r "$r" --arg c "$newclose" '.challenger={accepted:true,result:$r,close:$c,judgment:"pass",decision:"eligible-for-human-review",checker_launches:1,candidate_checker_attempts:1,no_automatic_submission:true} | .negative_controls={pre_dispatch_launches:0,exit:"unknown",malformed:"unknown",nonboolean:"unknown",fail:"fail",cross_stage_rejected:true,old_close_unchanged:true,checker_launches:4}' "$m" > "$root/final-measurement.json"
printf 'Challenger: 1 actual checker launch on exact candidate, pass; explicit six-role close eligible for human review. Negative controls 4 launches; 6 authorization/input rejections and all replay/inspection/projection/role paths executed no checker.\n'
