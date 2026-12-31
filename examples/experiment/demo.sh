#!/usr/bin/env bash
set -euo pipefail
bin="$(realpath "${1:?binary}")"
root="$(realpath -m "${2:?new directory}")"
mkdir -m 700 "$root"
repo="$root/repo"
git init -q "$repo"
git -C "$repo" config user.name "Attractor fixture"
git -C "$repo" config user.email "attractor@example.invalid"
git -C "$repo" config commit.gpgSign false
printf '%s\n' 8080 > "$repo/port.txt"
printf '%s\n' baseline > "$repo/label.txt"
printf '%s\n' baseline > "$repo/implementation.txt"
git -C "$repo" add .
git -C "$repo" commit -qm base
base="$(git -C "$repo" rev-parse HEAD)"
"$bin" fork -repo "$repo" -base "$base" -out "$root/lines" cache retry
for w in cache retry; do
 dir="$root/lines/$w"
 printf '%s\n' "$w" > "$dir/implementation.txt"
 git -C "$dir" commit -qam "$w"
 start="$(git -C "$dir" rev-parse HEAD)"
 printf '%s\n' "$start" > "$root/$w-base"
 "$bin" fork -repo "$repo" -base "$start" -out "$root/$w-branches" treatment sham
 printf '%s\n' 443 > "$root/$w-branches/treatment/port.txt"
 git -C "$root/$w-branches/treatment" commit -qam treatment
 treat="$(git -C "$root/$w-branches/treatment" rev-parse HEAD)"
 printf '%s\n' "$treat" > "$root/$w-treatment"
 printf '%s\n' sham > "$root/$w-branches/sham/label.txt"
 git -C "$root/$w-branches/sham" commit -qam sham
 git -C "$root/$w-branches/sham" rev-parse HEAD > "$root/$w-sham"
 "$bin" fork -repo "$repo" -base "$treat" -out "$root/$w-revert" revert
 printf '%s\n' 8080 > "$root/$w-revert/revert/port.txt"
 git -C "$root/$w-revert/revert" commit -qam revert
 git -C "$root/$w-revert/revert" rev-parse HEAD > "$root/$w-reverted"
done
# Trusted fixture, no claimed sandbox. Checker log outside candidate validates no-exec path.
cat > "$root/checker" <<EOF
#!/bin/sh
set -eu
printf x >> "$root/count"
req=\$(cat)
id=\$(printf '%s' "\$req" | jq -r .check.id)
case "\$id" in
port) if [ "\$(cat "\$1/port.txt")" = 443 ];then
 printf '{"value":true,"signal":"port"}'
else
 printf '{"value":false,"signal":"port"}'
fi ;;
supplemental) printf '{"unknown":true,"signal":"not-measured"}' ;;
esac
EOF
chmod 700 "$root/checker"
sha="$(sha256sum "$root/checker"|cut -d' ' -f1)"
from="$(printf '%s\n' 8080|sha256sum|cut -d' ' -f1)"
to="$(printf '%s\n' 443|sha256sum|cut -d' ' -f1)"
env="$(printf '%s' 'trusted shell fixture'|sha256sum|cut -d' ' -f1)"
jq -n --arg b "$base" --arg sha "$sha" --arg e "$env" --arg f "$from" --arg t "$to" --arg c "$(cat "$root/cache-base")" --arg r "$(cat "$root/retry-base")" '{
 schema:1,task:"Validate port hypothesis with fixed control, sham and revert",base:$b,
 oracle:{checker_sha256:$sha,environment_sha256:$e,mode:"trusted-local"},
 budget:{timeout_seconds:5,max_executions:16},
 checks:[{id:"port",required:true,expected:true,description:"port should be 443"},{id:"supplemental",required:false,expected:true,description:"optional observation"}],
 worlds:[{id:"cache",strategy:"cache implementation",baseline:$c},{id:"retry",strategy:"retry implementation",baseline:$r}],
 hypothesis:{id:"shared-port",variable:"default-port",outcome_check:"port",from:$f,to:$t,control_path:"port.txt",sham_path:"label.txt",claim:"Changing only port predicts outcome across both worlds",refutation:"A passing baseline, sham, or revert, or failing treatment in any known baseline refutes this predicted pattern."}}' > "$root/contract.json"
for w in cache retry; do
 for arm in treatment sham reverted;do
  name="$arm"; [ "$arm" != reverted ] || name=revert
  jq -n --arg w "$w" --arg a "$name" --arg c "$(cat "$root/$w-$arm")" '{world:$w,arm:$a,commit:$c}'
 done
done | jq -s '{trials:.}' > "$root/binding.json"
auth=(-repo "$repo" -store "$root/store" -checker "$root/checker" -allow-evaluator)
id="$("$bin" experiment seal -store "$root/store" -contract "$root/contract.json"|jq -er .contract)"
# A bare run is NOT authorization.
if "$bin" experiment run -store "$root/store" -id "$id" -bindings "$root/binding.json" -repo "$repo" > /dev/null 2>&1;then exit 3;fi
test ! -e "$root/count"
res="$("$bin" experiment run "${auth[@]}" -id "$id" -bindings "$root/binding.json"|jq -er .result)"
test "$(wc -c < "$root/count")" -eq 16
"$bin" experiment verify -store "$root/store" -id "$res" > "$root/verify.json"
"$bin" experiment replay -store "$root/store" -id "$res" > "$root/replay.json"
jq -e --arg res "$res" '.integrity=="verified-saved-claims" and .result==$res and .nodes>16' "$root/verify.json" >/dev/null
test "$(wc -c < "$root/count")" -eq 16
jq -e '.hypothesis_verdict.status=="supported" and .executions==16 and ([.trials[]|select(.trial.arm=="treatment")|.assessment]|all(.=="eligible-for-human-review"))' "$root/replay.json" >/dev/null
"$bin" experiment reproduce "${auth[@]}" -id "$res" > "$root/reproduced.json"
test "$(wc -c < "$root/count")" -eq 32
jq -e --arg res "$res" '.result!=$res and .prior==$res and .hypothesis_verdict.status=="supported" and (.changed_observations // 0)==0' "$root/reproduced.json" >/dev/null
jq '.trials |= map(select(.world!="retry" or .arm!="treatment"))' "$root/binding.json" > "$root/missing.json"
missing="$("$bin" experiment run "${auth[@]}" -id "$id" -bindings "$root/missing.json"|jq -er .result)"
"$bin" experiment replay -store "$root/store" -id "$missing" | jq -e '.hypothesis_verdict.status=="inconclusive" and (.trials|length)==8' >/dev/null
# True negative: a separate sealed checker expects success on sham regardless of variable.
sed 's/if \[ "\$(cat "\$1\/port.txt")" = 443 \];then/if [ "$(cat "$1\/port.txt")" = 443 ] || [ "$(cat "$1\/label.txt")" = sham ];then/' "$root/checker" > "$root/negative-checker"
chmod 700 "$root/negative-checker"
pin="$(sha256sum "$root/negative-checker"|cut -d' ' -f1)"
jq --arg pin "$pin" '.oracle.checker_sha256=$pin' "$root/contract.json" > "$root/negative.json"
nid="$("$bin" experiment seal -store "$root/store" -contract "$root/negative.json"|jq -er .contract)"
negative="$("$bin" experiment run -repo "$repo" -store "$root/store" -checker "$root/negative-checker" -allow-evaluator -id "$nid" -bindings "$root/binding.json"|jq -er .result)"
"$bin" experiment replay -store "$root/store" -id "$negative" | jq -e '.hypothesis_verdict.status=="refuted"' >/dev/null
# File digests and complete provenance verified without running a checker; tamper result.
cp -r "$root/store" "$root/tampered"
printf '{}\n' > "$root/tampered/$res.json"
if "$bin" experiment verify -store "$root/tampered" -id "$res" > /dev/null 2>&1;then exit 4;fi
printf 'Initial explicit run 16 checker invocations; verify + replay 0; explicit reproduce 16.\n'
jq '{hypothesis_verdict,executions}' "$root/replay.json"
jq '{hypothesis_verdict,prior,executions}' "$root/reproduced.json"
printf 'Missing trial => inconclusive; negative sham => refuted; tamper rejected.\n'
