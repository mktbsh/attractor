#!/usr/bin/env bash
set -euo pipefail
bin="$(realpath "${1:?binary}")";root="$(realpath -m "${2:?new dir}")";mkdir -m 700 "$root"
repo="$root/repo";git init -q "$repo";git -C "$repo" config user.name 'Attractor fixture';git -C "$repo" config user.email 'attractor@example.invalid';git -C "$repo" config commit.gpgSign false
printf committed > "$repo/input";git -C "$repo" add .;git -C "$repo" commit -qm baseline
sha="$(git -C "$repo" rev-parse HEAD)";printf dirty > "$repo/input"
mkdir "$root/deps";printf reviewed > "$root/deps/expected"
cat > "$root/program" <<'EOF'
#!/bin/sh
set -eu
test "$(cat "$1/input")" = committed
test "$(cat "$3/expected")" = reviewed
test ! -e "$1/.git"
test "$(ulimit -t)" = 2
test "$(ulimit -v)" = 262144
test "$(ulimit -n)" = 64
test "$(ulimit -f)" = 2048
printf successful
EOF
chmod 700 "$root/program"
runtime="$(realpath "$(command -v prlimit)")"
hash(){ sha256sum "$1"|cut -d' ' -f1; }
jq -n --arg c "$sha" --arg p "$(hash "$root/program")" --arg r "$(hash "$runtime")" --arg d "$(hash "$root/deps/expected")" '{schema:1,task:"trusted local bounded fixture",commit:$c,mode:"trusted-local",program_sha256:$p,runtime_sha256:$r,runtime_argv:[],dependencies:[{path:"expected",sha256:$d}],capabilities:["trusted-native","snapshot-read","scratch-write"],limits:{wall_seconds:5,output_bytes:1024,cpu_seconds:2,address_space_bytes:268435456,file_bytes:1048576,open_files:64}}' > "$root/spec.json"
spec="$("$bin" capsule seal -store "$root/store" -spec "$root/spec.json"|jq -er .capsule)"
if "$bin" capsule grant -store "$root/store" -id "$spec" -operator local > /dev/null 2>&1;then exit 2;fi
grant="$("$bin" capsule grant -store "$root/store" -id "$spec" -operator local -allow|jq -er .grant)"
if "$bin" capsule run -store "$root/store" -id "$grant" -repo "$repo" -program "$root/program" -runtime "$runtime" -dependencies "$root/deps" > /dev/null 2>&1;then exit 3;fi
r="$("$bin" capsule run -store "$root/store" -id "$grant" -repo "$repo" -program "$root/program" -runtime "$runtime" -dependencies "$root/deps" -allow|jq -er .receipt)"
"$bin" capsule inspect -store "$root/store" -id "$r" > "$root/result.json"
jq -e '.status=="completed" and .isolation=="none-trusted-local" and .output_bytes==10' "$root/result.json" >/dev/null
jq '.mode="untrusted"' "$root/spec.json" > "$root/untrusted.json"
untrusted="$("$bin" capsule seal -store "$root/store" -spec "$root/untrusted.json" |jq -er .capsule)"
if "$bin" capsule grant -store "$root/store" -id "$untrusted" -operator local -allow >/dev/null 2>&1;then exit 4;fi
printf changed > "$root/deps/expected"
if "$bin" capsule run -store "$root/store" -id "$grant" -repo "$repo" -program "$root/program" -runtime "$runtime" -dependencies "$root/deps" -allow > /dev/null 2>&1;then exit 5;fi
printf 'Capsule: actual prlimit + committed snapshot + pinned dependency; untrusted/unauthorized/tamper refused.\n'
jq '{status,isolation,output_bytes}' "$root/result.json"
# Real verified experiment evidence, not manually supplied outcomes.
bash "$(dirname "$0")/../experiment/demo.sh" "$bin" "$root/kernel"
k="$root/kernel";result="$(jq -er .result "$k/replay.json")";contract="$(jq -er .contract "$k/replay.json")";base="$(git -C "$k/repo" rev-parse HEAD)"
for w in cache retry;do
 jq -n --arg w "$w" --arg result "$result" --arg b "$(cat "$k/$w-base")" --arg t "$(cat "$k/$w-treatment")" --arg r "$(cat "$k/$w-reverted")" '{
 id:$w,points: [{checkpoint:"baseline",result:$result,world:$w,arm:"baseline",commit:$b},{checkpoint:"intermediate",result:$result,world:$w,arm:"treatment",commit:$t},{checkpoint:"terminal",result:$result,world:$w,arm:"revert",commit:$r}] }'
done | jq -s --arg base "$base" '{fact:"port",base:$base,tracks:.}' > "$root/trajectory.json"
trajectory="$("$bin" trajectory analyze -store "$k/store" -repo "$k/repo" -input "$root/trajectory.json" | jq -er .trajectory)"
"$bin" trajectory inspect -store "$k/store" -id "$trajectory" > "$root/trajectory-result.json"
jq -e '.convergence=="no-observed-convergence" and all(.tracks[]; .terminal=="fail" and any(.episodes[];.kind=="emergent-failure") and any(.episodes[];.kind=="recovery"))' "$root/trajectory-result.json" >/dev/null
# Incorrect chronology must be refused even when all observations individually valid.
jq '.tracks[0].points |= reverse' "$root/trajectory.json" > "$root/reversed.json"
if "$bin" trajectory analyze -store "$k/store" -repo "$k/repo" -input "$root/reversed.json" >/dev/null 2>&1;then exit 6;fi
# A later treatment as the first slot is not inherited failure.
jq '.tracks[0].points |= .[1:]' "$root/trajectory.json" > "$root/truncated.json"
if "$bin" trajectory analyze -store "$k/store" -repo "$k/repo" -input "$root/truncated.json" >/dev/null 2>&1;then exit 6;fi
# The missing baseline is unknown; a later known commit still belongs to its frozen world.
jq '.tracks[0].points[0] |= {checkpoint, result:"",world:"",arm:"",commit:""}' "$root/trajectory.json" > "$root/gap.json"
gap="$("$bin" trajectory analyze -store "$k/store" -repo "$k/repo" -input "$root/gap.json" | jq -er .trajectory)"
"$bin" trajectory inspect -store "$k/store" -id "$gap" | jq -e 'any(.tracks[]; .id=="cache" and .episodes[0].kind=="unknown" and .episodes[1].kind=="pass-after-gap")' >/dev/null
"$bin" fork -repo "$k/repo" -base "$base" -out "$root/unrelated-lines" unrelated
printf unrelated > "$root/unrelated-lines/unrelated/implementation.txt"
git -C "$root/unrelated-lines/unrelated" commit -qam unrelated
unrelated="$(git -C "$root/unrelated-lines/unrelated" rev-parse HEAD)"
jq --arg c "$unrelated" '.tracks[0].points[1] |= {checkpoint,result:"",world:"",arm:"",commit:$c} | .tracks[0].points[2] |= {checkpoint,result:"",world:"",arm:"",commit:""}' "$root/gap.json" > "$root/unrelated.json"
if "$bin" trajectory analyze -store "$k/store" -repo "$k/repo" -input "$root/unrelated.json" > "$root/unrelated.out" 2> "$root/unrelated.err";then exit 6;fi
grep -q 'does not descend from frozen baseline' "$root/unrelated.err"
jq -n --arg r "$result" --arg s "contract:$contract" '{
 concept:{id:"port-observed",version:1,definition:"The port observation under this exact reviewed contract.",scope:$s,
 applicability:{op:"or",children:[{op:"eq",fact:"check-port",value:"pass"},{op:"eq",fact:"check-port",value:"fail"}]},
 support:{op:"eq",fact:"check-port",value:"pass"},
 refute:{op:"eq",fact:"check-port",value:"fail"}},evidence:$r,rationale:"Reviewed actual port observation"}' > "$root/proposal.json"
prop="$("$bin" concept propose -store "$k/store" -input "$root/proposal.json"|jq -er .proposal)"
if "$bin" concept resolve -store "$k/store" -id "$prop" >/dev/null 2>&1;then exit 7;fi
if "$bin" concept approve -store "$k/store" -id "$prop" -operator local >/dev/null 2>&1;then exit 8;fi
active="$("$bin" concept approve -store "$k/store" -id "$prop" -operator local -allow|jq -er .approval)"
"$bin" concept assess -store "$k/store" -id "$active" -result "$result" -world cache -arm treatment | jq -e '.assessment.state=="supported"' >/dev/null
"$bin" concept assess -store "$k/store" -id "$active" -result "$result" -world cache -arm baseline | jq -e '.assessment.state=="refuted"' >/dev/null
jq --arg prev "$active" '.previous=$prev | .concept.version=2 | .concept.definition="Refined port observation"' "$root/proposal.json" > "$root/proposal-next.json"
next="$("$bin" concept propose -store "$k/store" -input "$root/proposal-next.json"|jq -er .proposal)"
active2="$("$bin" concept approve -store "$k/store" -id "$next" -operator local -allow|jq -er .approval)"
"$bin" concept resolve -store "$k/store" -id "$active"|jq -e '.version==1' >/dev/null
"$bin" concept resolve -store "$k/store" -id "$active2"|jq -e '.version==2' >/dev/null
printf 'Trajectory: actual baseline/recovery/revert linked to verified outcomes; reversed lineage rejected. Registry: scoped assessment, explicit approval, old concept retained.\n'
jq '{convergence,tracks}' "$root/trajectory-result.json"
