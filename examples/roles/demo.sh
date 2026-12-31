#!/usr/bin/env bash
set -euo pipefail
bin="$(realpath "${1:?binary}")"; root="$(realpath -m "${2:?new directory}")"
mkdir -m700 "$root"
repo="$root/repo"; store="$root/store"
git init -q "$repo"; git -C "$repo" config user.name 'Attractor fixture'; git -C "$repo" config user.email 'attractor@example.invalid'; git -C "$repo" config commit.gpgSign false
printf 8080 > "$repo/port.txt"; printf normal > "$repo/label.txt"; printf baseline > "$repo/implementation.txt"
git -C "$repo" add .; git -C "$repo" commit -qm base; base="$(git -C "$repo" rev-parse HEAD)"
"$bin" fork -repo "$repo" -base "$base" -out "$root/lines" cache retry
for w in cache retry; do
 line="$root/lines/$w"; printf '%s' "$w" > "$line/implementation.txt"; git -C "$line" commit -qam "$w"
 git -C "$line" rev-parse HEAD > "$root/$w-base"
done
# The checker is frozen before any role view is created; run only after the
# analysis and build stages. Its count is an actual fixture invocation count.
cat > "$root/checker" <<EOF
#!/bin/sh
set -eu
printf x >> "$root/count"
cat >/dev/null
if [ "\$(cat "\$1/port.txt")" = 443 ];then
 printf '{"value":true,"signal":"port"}'
else
 printf '{"value":false,"signal":"port"}'
fi
EOF
chmod 700 "$root/checker"
hash(){ sha256sum "$1"|cut -d' ' -f1; }
htext(){ printf '%s' "$1"|sha256sum|cut -d' ' -f1; }
jq -n --arg b "$base" --arg sha "$(hash "$root/checker")" --arg env "$(htext 'trusted local fixture')" --arg f "$(htext 8080)" --arg t "$(htext 443)" --arg c "$(cat "$root/cache-base")" --arg r "$(cat "$root/retry-base")" '{
 schema:1,task:"Frozen controlled port experiment",base:$b,oracle:{checker_sha256:$sha,environment_sha256:$env,mode:"trusted-local"},
 budget:{timeout_seconds:5,max_executions:8},checks:[{id:"port",required:true,expected:true,description:"port equals 443"}],
 worlds:[{id:"cache",strategy:"cache implementation",baseline:$c},{id:"retry",strategy:"retry implementation",baseline:$r}],
 hypothesis:{id:"port-effect",variable:"default-port",outcome_check:"port",from:$f,to:$t,control_path:"port.txt",sham_path:"label.txt",claim:"Change only port",refutation:"A contradictory pattern challenges this claim."}}' > "$root/contract.json"
contract="$("$bin" experiment seal -store "$store" -contract "$root/contract.json"|jq -er .contract)"
# These role declarations are fixtures, not claimed independent human/AI runs.
jq -n --arg base "$base" --arg exp "$contract" '{
 schema:1,task:"Review a candidate under the frozen port check",scope:("contract:"+$exp),base:$base,experiment:$exp,knowledge:[],
 assignments: (["navigator","theorist","foresight","builder","verifier","adversary"]|map(. as $role | {role:$role,principal:("fixture-"+$role),context:("context-"+$role),budget:{calls:10,tokens:1000,seconds:120}}))}' > "$root/plan.json"
role(){ "$bin" role "$@" -store "$store"; }
mem(){ "$bin" memory "$@" -store "$store"; }
reject(){ if "$@" > "$root/rejected.stdout" 2> "$root/rejected.stderr"; then echo "Unexpected success: $*" >&2; exit 9; fi; }
jq '.assignments[5].principal=.assignments[4].principal' "$root/plan.json" > "$root/conflict.json"; reject role seal -repo "$repo" -input "$root/conflict.json"
jq '.base="aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"' "$root/plan.json" > "$root/rewrite.json"; reject role seal -repo "$repo" -input "$root/rewrite.json"
p="$(role seal -repo "$repo" -input "$root/plan.json"|jq -er .plan)"
open(){ role open -id "$1"|jq -er .open; }
view(){ role view -id "$1" -role "$2" > "$root/$2.view"; }
submission(){
 local r="$1" k="$2" statement="$3" commit="${4:-}" ev="${5:-}" judge="${6:-}" falsifier="${7:-}" horizon="${8:-}"
 jq --arg k "$k" --arg statement "$statement" --arg c "$commit" --arg ev "$ev" --arg j "$judge" --arg f "$falsifier" --arg h "$horizon" '{view,role:.assignment_view.assignment.role,principal:.assignment_view.assignment.principal,context:.assignment_view.assignment.context,reads:.assignment_view.allowed,state:"submitted",kind:$k,statement:$statement,commit:$c,evidence:$ev,judgment:$j,falsifier:$f,horizon:$h,usage:{calls:0,tokens:0,seconds:0}}' "$root/$r.view" > "$root/$r.sub"
}
submit(){ role submit -id "$1" -repo "$repo" -input "$root/$2.sub"; }
close(){
 local id="$1";shift
 printf '%s\n' "$@" | jq -Rsc '{submissions:split("\n")|map(select(length>0))}' > "$root/close.json"
 role close -id "$id" -input "$root/close.json" | jq -er .close
}
o1="$(open "$p")"; view "$o1" navigator
reject role view -id "$o1" -role builder
submission navigator frame 'Fixed objective: observe required port check.'
n="$(submit "$o1" navigator | jq -er .submission)"; c1="$(close "$o1" "$n")"
reject submit "$c1" navigator
o2="$(open "$c1")"; view "$o2" theorist; view "$o2" foresight
submission theorist hypothesis 'The selected port affects the checker.' '' '' '' 'A failed treatment challenges the hypothesis.'
t="$(submit "$o2" theorist | jq -er .submission)"
jq -e --arg t "$t" '(.assignment_view.allowed|index($t))==null' "$root/foresight.view" >/dev/null
submission foresight scenario 'Scenario: port should remain noncompliant at review (deliberately incorrect).' '' '' '' 'check:port=pass' 'selected review checkpoint'
cp "$root/foresight.sub" "$root/foresight.valid"
jq --arg t "$t" '.reads += [$t]' "$root/foresight.valid" > "$root/foresight.sub"
leak="$(submit "$o2" foresight|jq -er 'select(.assessment.state=="contaminated")|.submission')"
contaminatedClose="$(close "$o2" "$t" "$leak")"
role inspect -id "$contaminatedClose"|jq -e '.stages[1].rows[1].assessment.state=="contaminated"' >/dev/null
mv "$root/foresight.valid" "$root/foresight.sub"
f="$(submit "$o2" foresight|jq -er .submission)"
c2="$(close "$o2" "$t" "$f")"; o3="$(open "$c2")"; view "$o3" builder
reject submit "$o3" foresight
jq -e --arg f "$f" '(.assignment_view.allowed|index($f))==null' "$root/builder.view" >/dev/null
for w in cache retry; do
 start="$(cat "$root/$w-base")"
 "$bin" fork -repo "$repo" -base "$start" -out "$root/$w-branches" treatment sham
 printf 443 > "$root/$w-branches/treatment/port.txt"; git -C "$root/$w-branches/treatment" commit -qam treatment
 treat="$(git -C "$root/$w-branches/treatment" rev-parse HEAD)"; printf '%s' "$treat" > "$root/$w-treatment"
 printf sham > "$root/$w-branches/sham/label.txt"; git -C "$root/$w-branches/sham" commit -qam sham
 git -C "$root/$w-branches/sham" rev-parse HEAD > "$root/$w-sham"
 "$bin" fork -repo "$repo" -base "$treat" -out "$root/$w-revert" revert
 printf 8080 > "$root/$w-revert/revert/port.txt"; git -C "$root/$w-revert/revert" commit -qam revert
 git -C "$root/$w-revert/revert" rev-parse HEAD > "$root/$w-revert-sha"
done
candidate="$(cat "$root/cache-treatment")"
submission builder artifact 'Treatment changed the port; evaluation is independent.' "$candidate"
cp "$root/builder.sub" "$root/builder.valid"
jq '.judgment="pass"' "$root/builder.valid" > "$root/builder.sub"; reject submit "$o3" builder
jq --arg b "$base" '.commit=$b' "$root/builder.valid" > "$root/builder.sub"; reject submit "$o3" builder
mv "$root/builder.valid" "$root/builder.sub"
b="$(submit "$o3" builder|jq -er .submission)"
c3="$(close "$o3" "$b")"; o4="$(open "$c3")"; view "$o4" verifier; view "$o4" adversary
jq -e --arg t "$t" --arg f "$f" --arg n "$n" --arg b "$b" '(.assignment_view.allowed|length)==2 and (.assignment_view.allowed|index($b))!=null and (.assignment_view.allowed|index($n))==null and (.assignment_view.allowed|index($t))==null and (.assignment_view.allowed|index($f))==null' "$root/verifier.view" >/dev/null
test ! -e "$root/count"
for w in cache retry;do
 for a in treatment sham revert;do name="$a"; [ "$a" != revert ]||name=revert-sha
 jq -n --arg w "$w" --arg a "$a" --arg c "$(cat "$root/$w-$name")" '{world:$w,arm:$a,commit:$c}'
 done
done | jq -s '{trials:.}' > "$root/bindings.json"
r="$("$bin" experiment run -store "$store" -id "$contract" -bindings "$root/bindings.json" -repo "$repo" -checker "$root/checker" -allow-evaluator|jq -er .result)"
test "$(wc -c < "$root/count")" -eq 8
# A candidate can be listed in multiple trial slots; the role observation
# must not arbitrarily select the first pass among ambiguous assignments.
jq --arg c "$candidate" '.trials |= map(if .world=="retry" and .arm=="treatment" then .commit=$c else . end)' "$root/bindings.json" > "$root/ambiguous.json"
ambiguous="$("$bin" experiment run -store "$store" -id "$contract" -bindings "$root/ambiguous.json" -repo "$repo" -checker "$root/checker" -allow-evaluator | jq -er .result)"
reject role observation -id "$o4" -role verifier -result "$ambiguous"
# Required failure plus missing required observation is still failure at
# the role gate. A separate experiment/role plan keeps criteria immutable.
nchecks="$(wc -c < "$root/count")"
role observation -id "$o4" -role verifier -result "$r" > "$root/observation.json"
jq -e --arg c "$candidate" --arg r "$r" '.commit==$c and .result==$r and .judgment=="pass" and (.checks|length)==1 and (has("trials")|not)' "$root/observation.json" >/dev/null
reject role observation -id "$o4" -role adversary -result "$r"
submission verifier observation 'Required check observed.' "$candidate" "$r" pass
jq --arg r "$r" '.reads += [$r]' "$root/verifier.sub" > "$root/verifier.actual"; mv "$root/verifier.actual" "$root/verifier.sub"
cp "$root/verifier.sub" "$root/verifier.valid"
jq '.judgment="fail"' "$root/verifier.valid" > "$root/verifier.sub"
submit "$o4" verifier | jq -e '.assessment.state=="contaminated"' >/dev/null
mv "$root/verifier.valid" "$root/verifier.sub"
v="$(submit "$o4" verifier|jq -er .submission)"
submission adversary challenge 'No counterexample found under this fixture; not independent proof.' "$candidate" '' pass
a="$(submit "$o4" adversary|jq -er .submission)"
c4="$(close "$o4" "$v" "$a")"
role inspect -id "$c4" | jq -e '.decision=="inconclusive" and .stages[3].scenario.state=="falsifier-observed" and .separation=="procedural-unverified" and ([.stages[].rows[]]|length)==6' >/dev/null
reject role open -id "$c4"; reject submit "$c4" adversary
missing="$(close "$o4" "$a")"
role inspect -id "$missing"|jq -e '.decision=="inconclusive" and .stages[3].rows[0].assessment.state=="missing" and .stages[3].scenario.state=="unknown"' >/dev/null
# Same frozen result cannot be retroactively changed by adding the other root.
role inspect -id "$c4" > "$root/selected.json"; jq -e '.stages[3].rows[0].assessment.state=="submitted"' "$root/selected.json" >/dev/null
jq -n --arg scope "contract:$contract" --arg r "$r" '{entry:{id:"port-note",version:1,scope:$scope,statement:"Observed port behavior in this fixture",limitations:"One reviewed fixture; not a general causal guarantee"},evidence:$r,concept:"",previous:"",author:"fixture-navigator",rationale:"Retain scoped observation"}' > "$root/memory.json"
mp="$(mem propose -input "$root/memory.json"|jq -er .proposal)"
reject mem approve -id "$mp" -operator fixture-navigator -allow; reject mem approve -id "$mp" -operator human
reject mem resolve -id "$mp"
ma="$(mem approve -id "$mp" -operator human -allow|jq -er .approval)"
jq --arg ma "$ma" '.entry.version=2|.entry.limitations="Only the frozen fixture was measured"|.previous=$ma' "$root/memory.json" > "$root/memory-v2.json"
mp2="$(mem propose -input "$root/memory-v2.json"|jq -er .proposal)"; ma2="$(mem approve -id "$mp2" -operator human -allow|jq -er .approval)"
mem resolve -id "$ma"|jq -e '.version==1' >/dev/null; mem resolve -id "$ma2"|jq -e '.version==2' >/dev/null
# New plan can explicitly pin one approved note; prior plan cutoff unchanged.
jq --arg ma "$ma" '.knowledge=[$ma]' "$root/plan.json" > "$root/with-memory.json"
newp="$(role seal -repo "$repo" -input "$root/with-memory.json"|jq -er .plan)"; test "$newp" != "$p"
newopen="$(open "$newp")"; role view -id "$newopen" -role navigator|jq -e '.knowledge[0].kind=="approved-memory" and .knowledge[0].content.version==1' >/dev/null
role view -id "$o1" -role navigator|jq -e '(.knowledge|length)==0' >/dev/null
jq --arg mp "$mp" '.knowledge=[$mp]' "$root/plan.json" > "$root/pending.json"; reject role seal -repo "$repo" -input "$root/pending.json"
# The pinned approved memory is backed by the very same result: do not
# portray this previously known outcome as a new Foresight test.
view "$newopen" navigator; submission navigator frame 'The approved prior note is available.'
nn="$(submit "$newopen" navigator|jq -er .submission)"
np2="$(open "$(close "$newopen" "$nn")")"; view "$np2" theorist; view "$np2" foresight
submission theorist hypothesis 'Port still matters.' '' '' '' 'A failed check challenges the claim.'
nt="$(submit "$np2" theorist|jq -er .submission)"
submission foresight scenario 'Port will comply.' '' '' '' 'check:port=fail' 'review checkpoint'
nf="$(submit "$np2" foresight|jq -er .submission)"
np3="$(open "$(close "$np2" "$nt" "$nf")")"; view "$np3" builder
submission builder artifact 'Select prior known candidate' "$candidate"
nb="$(submit "$np3" builder|jq -er .submission)"
np4="$(open "$(close "$np3" "$nb")")"; view "$np4" verifier; view "$np4" adversary
role observation -id "$np4" -role verifier -result "$r" | jq -e '.knowledge_relation=="in-frozen-knowledge"' >/dev/null
submission verifier observation 'Historical required check observed.' "$candidate" "$r" pass
nv="$(submit "$np4" verifier|jq -er .submission)"
submission adversary challenge 'No new counterexample observed.' "$candidate" '' pass
na="$(submit "$np4" adversary|jq -er .submission)"
nc="$(close "$np4" "$nv" "$na")"
role inspect -id "$nc"|jq -e '.decision=="inconclusive" and .stages[3].scenario.state=="prior-known-not-tested"' >/dev/null
# Verify & all projections/approvals after explicit run never execute evaluator.
test "$nchecks" -eq 14
test "$(wc -c < "$root/count")" -eq "$nchecks"
printf 'Role protocol: 6 frozen slots, declared leak contaminated, conflicting roles/late submit/rewritten base rejected, scenario falsified, missing review inconclusive. Memory: pending/self approval denied, selected v1/v2 retained. Actual check executions: %s (normal cohort and ambiguous-commit negative), no-exec replay and role/memory commands: 0. Role submissions are scripted fixtures.\n' "$nchecks"
