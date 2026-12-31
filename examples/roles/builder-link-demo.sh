#!/usr/bin/env bash
# Same candidate, checker and frozen role cohort, two selected submissions.
set -euo pipefail
bin="$(realpath "${1:?binary}")"; root="$(realpath -m "${2:?fixture directory}")"; phase="${3:-all}"
repo="$root/source"; store="$root/store"; review="$root/review"; m="$root/final-measurement.json"
if [[ "$phase" == all ]]; then
 bash "$(dirname "$0")/artifact-demo.sh" "$bin" "$root" all
elif [[ "$phase" != link ]]; then
 echo "phase must be all/link" >&2; exit 2
fi
role(){ "$bin" role "$@" -store "$store"; }
reject(){ if "$@" > "$root/rejected.stdout" 2> "$root/rejected.stderr"; then echo "Unexpected success: $*" >&2; exit 9; fi; }
count(){ wc -c < "$root/count"; }
nodes(){ find "$store" -maxdepth 1 -type f -name '*.json' | wc -l; }
advance(){
 local id="$1";shift
 printf '%s\n' "$@" | jq -Rsc '{submissions:split("\n")|map(select(length>0))}' > "$root/close-link.json"
 role advance -id "$id" -input "$root/close-link.json"
}
view(){ role view -id "$1" -role "$2" > "$root/$2.link-view"; }
submit(){ role submit -id "$1" -repo "$review" -input "$root/$2.link-sub"; }
receipt="$(jq -er .builder_receipt "$m")"; candidate="$(jq -er .candidate "$m")"; tree="$(jq -er .tree "$m")"
manualClose="$(jq -er .challenger.close "$m")"; manualResult="$(jq -er .challenger.result "$m")"; base="$(jq -er .base "$m")"
o3="$(jq -er '.stages[2].open' "$root/new-close.json")"; checkCount="$(count)"
manualSubmission="$(jq -er .builder "$m")"; manual="$store/$manualSubmission.json"
jq -e --arg receipt "$receipt" '(.parents|index($receipt))==null and .payload.evidence==""' "$manual" >/dev/null
# Baseline does not depend on the controller receipt. Removing that
# separately verified object does not falsify its claimed lineage.
mv "$store/$receipt.json" "$root/removed-builder.json"
role inspect -id "$manualClose" > "$root/manual-removal-replay.json"
cmp "$root/new-close.json" "$root/manual-removal-replay.json"
mv "$root/removed-builder.json" "$store/$receipt.json"
jq --arg ev "$receipt" '.payload|.evidence=$ev|.reads+=[$ev]' "$manual" > "$root/builder.link-sub"
cp "$root/builder.link-sub" "$root/linked.valid"
before="$(nodes)"
# The receipt is not an approval or claim authority. Full typed chain and
# actual imported Git objects are required at the separate submit action.
reject role submit -id "$o3" -repo "$repo" -input "$root/builder.link-sub"
jq --arg b "$base" '.commit=$b' "$root/linked.valid" > "$root/builder.link-sub"; reject submit "$o3" builder
jq --arg ev "$manualResult" '.evidence=$ev|.reads[-1]=$ev' "$root/linked.valid" > "$root/builder.link-sub"; reject submit "$o3" builder
jq --arg ev "$(h=$(printf missing | sha256sum);echo "${h%% *}")" '.evidence=$ev|.reads[-1]=$ev' "$root/linked.valid" > "$root/builder.link-sub"; reject submit "$o3" builder
test "$(nodes)" -eq "$before"; test "$(count)" -eq "$checkCount"
# Generate an actual failed controller attempt (same exact view); it
# cannot be attached as a successful candidate receipt.
printf '#!/bin/sh\nexit 3\n' > "$root/failed-worker"; chmod 700 "$root/failed-worker"
failedHash="$(sha256sum "$root/failed-worker"|cut -d' ' -f1)"
badGrant="$(role worker-builder-grant -id "$(jq -er .view "$root/linked.valid")" -repo "$repo" -input "$root/paths.json" -worker-sha256 "$failedHash" -operator fixture-operator -timeout-seconds 5 -output-bytes 8192 -allow|jq -er .grant)"
badReceipt="$(role worker-builder-run -id "$badGrant" -repo "$repo" -worker "$root/failed-worker" -allow|jq -er 'select(.status=="unknown")|.builder_receipt')"
before="$(nodes)"
jq --arg ev "$badReceipt" '.evidence=$ev|.reads[-1]=$ev' "$root/linked.valid" > "$root/builder.link-sub"; reject submit "$o3" builder
test "$(nodes)" -eq "$before"; test "$(count)" -eq "$checkCount"
mv "$root/linked.valid" "$root/builder.link-sub"
linked="$(submit "$o3" builder|jq -er 'select(.assessment.state=="submitted")|.submission')"
jq -e --arg receipt "$receipt" '.parents[1]==$receipt and .payload.evidence==$receipt and (.parents|length)==2' "$store/$linked.json" >/dev/null
o4="$(advance "$o3" "$linked"|jq -er .open)"
test "$o4" != "$(jq -er .stage "$m")"
view "$o4" verifier; view "$o4" adversary
for r in verifier adversary; do
 jq -e --arg receipt "$receipt" --arg candidate "$candidate" --arg b "$linked" '.knowledge|length==1 and .[0].id==$b and .[0].content.builder_receipt==$receipt and .[0].content.commit==$candidate and (.[0].content|has("artifact")|not)' "$root/$r.link-view" >/dev/null
 # Only the same role outputs, bound to the exact new view.
 old="$(jq -er --arg role "$r" '.stages[3].rows[]|select(.role==$role)|.submission' "$root/new-close.json")"
 jq --slurpfile v "$root/$r.link-view" '.payload|.view=$v[0].view|.reads=$v[0].assignment_view.allowed' "$store/$old.json" > "$root/$r.link-sub"
done
reject role observation -id "$o4" -role verifier -result "$manualResult"
role artifact-observe -id "$o4" -repo "$review" -checker "$root/checker" -allow-evaluator > "$root/linked-artifact.json"
result="$(jq -er --arg tree "$tree" --arg b "$linked" 'select(.judgment=="pass" and .tree==$tree and .builder_submission==$b and .executions==1 and .assessment=="not-submitted")|.result' "$root/linked-artifact.json")"
role observation -id "$o4" -role verifier -result "$result" > "$root/linked-observation.json"
jq --arg result "$result" '.evidence=$result|.reads+=[$result]' "$root/verifier.link-sub" > "$root/verifier.link-temp"; mv "$root/verifier.link-temp" "$root/verifier.link-sub"
v="$(submit "$o4" verifier|jq -er 'select(.assessment.state=="submitted")|.submission')"
a="$(submit "$o4" adversary|jq -er 'select(.assessment.state=="submitted")|.submission')"
close="$(advance "$o4" "$v" "$a"|jq -er .close)"
role inspect -id "$close" > "$root/linked-close.json"
jq -e '.decision=="eligible-for-human-review" and .stages[3].scenario.state=="not-observed"' "$root/linked-close.json" >/dev/null
test "$(count)" -eq "$((checkCount+1))"
# Actual missing/tampered object: only the explicitly linked root is
# invalidated. The frozen old unlinked root is still byte-identical.
mv "$store/$receipt.json" "$root/removed-builder.json"
reject role inspect -id "$close"
reject role artifact-inspect -id "$result"
reject role observation -id "$o4" -role verifier -result "$result"
role inspect -id "$manualClose" > "$root/unlinked-replay.json"
cmp "$root/new-close.json" "$root/unlinked-replay.json"
printf '{}' > "$store/$receipt.json"
reject role inspect -id "$close"
role inspect -id "$manualClose" > "$root/unlinked-tamper-replay.json"
cmp "$root/new-close.json" "$root/unlinked-tamper-replay.json"
mv "$root/removed-builder.json" "$store/$receipt.json"
role inspect -id "$close" > "$root/linked-replay.json"; cmp "$root/linked-close.json" "$root/linked-replay.json"
# Rehash an imported graph with mismatching artifact tree. This is not an
# attack on the original digest: the test presents a different root whose
# internal structural claims must still be rejected during offline inspect.
request="$(jq -er .request "$root/linked-artifact.json")"
# evidence.Store canonical Node uses exact top-level order:
# schema, kind, parents, payload. Only payload keys are lexicographic.
canonical(){
 jq -c '{schema,kind,parents,payload}' | tr -d '\n'
}
jq -cS '.payload.tree=("0"*40)' "$store/$request.json" | canonical > "$root/forged-request.json"
fr="$(sha256sum "$root/forged-request.json"|cut -d' ' -f1)"
cp "$root/forged-request.json" "$store/$fr.json"
jq -cS --arg id "$fr" '.parents=[$id]|.payload.request=$id' "$store/$result.json" | canonical > "$root/forged-result.json"
bad="$(sha256sum "$root/forged-result.json"|cut -d' ' -f1)"
cp "$root/forged-result.json" "$store/$bad.json"
reject role artifact-inspect -id "$bad"
grep -q 'observed tree differs from explicitly linked Builder receipt' "$root/rejected.stderr"

test "$(count)" -eq "$((checkCount+1))"
jq --arg receipt "$receipt" --arg b "$linked" --arg o "$o4" --arg r "$result" --arg c "$close" '{
 schema:1,base,candidate,tree,contract,builder_receipt:$receipt,
 manual:{accepted:false,submission:.builder,review_open:.stage,result:.challenger.result,close:.challenger.close,judgment:"pass",decision:"eligible-for-human-review",linked_receipt:false,removal_rejected:false},
 linked:{accepted:true,submission:$b,review_open:$o,result:$r,close:$c,judgment:"pass",decision:"eligible-for-human-review",linked_receipt:true,removal_rejected:true,tamper_rejected:true,checker_launches:1},
 unlinked_still_replays:true,no_extra_checker_on_replay:true}' "$m" > "$root/link-measurement.json"
printf 'Linked Builder: same direct-child commit/tree, same pass/eligible result, removal and tamper rejected only linked path; one explicit checker launch, 0 on replay or denied submissions.\n'
