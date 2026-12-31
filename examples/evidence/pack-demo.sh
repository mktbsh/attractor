#!/usr/bin/env bash
# Real exact-root export/verify/restore of the public synthetic role fixture.
set -euo pipefail
bin="$(realpath "${1:?binary}")"; root="$(realpath -m "${2:?new directory}")"; legacy="$(realpath "${3:-$bin}")"
project="$(cd "$(dirname "$0")/../.." && pwd)"
fixture="$project/dogfood/builder-link/driver"; m="$project/dogfood/builder-link/measurement.json"
id="$(jq -er .linked.close "$m")"; unrelated="$(jq -er .manual.close "$m")"
mkdir -m700 "$root" "$root/full-copy"
# Reproduce the former whole-store archive procedure with the actual old CLI.
cp "$fixture"/*.json "$root/full-copy/"
"$legacy" role inspect -store "$root/full-copy" -id "$id" > "$root/legacy-replay.json"
cmp "$root/legacy-replay.json" "$project/dogfood/builder-link/linked-close.json"
files="$(find "$root/full-copy" -type f | wc -l)"
bytes="$(find "$root/full-copy" -type f -printf '%s\n'|awk '{s+=$1} END{print s+0}')"
test -f "$root/full-copy/$unrelated.json"
snapshot(){ (cd "$fixture"; sha256sum *.json); }
snapshot > "$root/source.before"
"$bin" evidence export -store "$fixture" -id "$id" -out "$root/private.jsonl" > "$root/export.json"
"$bin" evidence verify-pack -pack "$root/private.jsonl" -id "$id" > "$root/verify.json"
"$bin" evidence restore -pack "$root/private.jsonl" -id "$id" -out "$root/restored" > "$root/restore.json"
cmp "$root/export.json" "$root/verify.json"; cmp "$root/export.json" "$root/restore.json"
"$bin" role inspect -store "$root/restored" -id "$id" > "$root/replayed.json"
cmp "$root/legacy-replay.json" "$root/replayed.json"
test ! -e "$root/restored/$unrelated.json"
test "$(stat -c %a "$root/private.jsonl")" = 600; test "$(stat -c %a "$root/restored")" = 700
test "$(find "$root/restored" -type f ! -perm 600 | wc -l)" -eq 0
test "$(jq -r .nodes "$root/export.json")" -eq "$(find "$root/restored" -type f|wc -l)"
test "$(jq -r .node_bytes "$root/export.json")" -eq "$(find "$root/restored" -type f -printf '%s\n'|awk '{s+=$1} END{print s+0}')"
test "$(jq -r .pack_bytes "$root/export.json")" -eq "$(stat -c %s "$root/private.jsonl")"
test "$(jq -r .pack_sha256 "$root/export.json")" = "$(sha256sum "$root/private.jsonl"|cut -d' ' -f1)"
"$bin" evidence export -store "$fixture" -id "$id" -out "$root/repeat.jsonl" >/dev/null
cmp "$root/private.jsonl" "$root/repeat.jsonl"
reject(){ if "$@" > "$root/rejected.stdout" 2> "$root/rejected.stderr"; then echo "Unexpected success: $*" >&2; exit 9; fi; }
reject "$bin" evidence export -store "$fixture" -id "$id" -id "$unrelated" -out "$root/wrong"
reject "$bin" evidence export -store "$fixture" -id "$id" -out "$root/private.jsonl"
reject "$bin" evidence restore -pack "$root/private.jsonl" -id "$id" -out "$root/restored"
reject "$bin" evidence restore -pack "$root/private.jsonl" -id "$unrelated" -out "$root/wrong"
reject "$bin" evidence restore -pack "$root/private.jsonl" -out "$root/wrong"
test ! -e "$root/wrong"
cp "$root/private.jsonl" "$root/extra.jsonl"; tail -1 "$root/private.jsonl" >> "$root/extra.jsonl"
reject "$bin" evidence restore -pack "$root/extra.jsonl" -id "$id" -out "$root/wrong"
sed '2d' "$root/private.jsonl" > "$root/missing.jsonl"
reject "$bin" evidence restore -pack "$root/missing.jsonl" -id "$id" -out "$root/wrong"
sed -E '2s/"id":"[a-f0-9]+"/"id":"0000000000000000000000000000000000000000000000000000000000000000"/' "$root/private.jsonl" > "$root/tampered.jsonl"
reject "$bin" evidence restore -pack "$root/tampered.jsonl" -id "$id" -out "$root/wrong"
test ! -e "$root/wrong"
printf 'private unrelated sentinel\n' > "$root/victim"
ln -s "$root/victim" "$root/alias"
reject "$bin" evidence export -store "$fixture" -id "$id" -out "$root/alias"
reject "$bin" evidence restore -pack "$root/private.jsonl" -id "$id" -out "$root/alias"
reject "$bin" evidence verify-pack -pack "$root/alias" -id "$id"
test "$(cat "$root/victim")" = 'private unrelated sentinel'
# Do not add outputs to the source store through its ordinary name or
# an alias. A restrictive umask never widens permissions.
reject "$bin" evidence export -store "$root/full-copy" -id "$id" -out "$root/full-copy/unwanted"
ln -s "$root/full-copy" "$root/store-alias"
reject "$bin" evidence export -store "$root/full-copy" -id "$id" -out "$root/store-alias/unwanted"
(umask 0277
 "$bin" evidence export -store "$fixture" -id "$id" -out "$root/restrictive.jsonl" >/dev/null
 "$bin" evidence restore -pack "$root/restrictive.jsonl" -id "$id" -out "$root/restrictive-store" >/dev/null
)
test "$(stat -c %a "$root/restrictive.jsonl")" = 600
test "$(stat -c %a "$root/restrictive-store")" = 700
test "$(find "$root/restrictive-store" -type f ! -perm 600 | wc -l)" -eq 0
# Add an unrelated explicit canary in a copied store, not the actual
# archived fixture: because export is exact reachability, it must output
# exactly the same pack bytes and never open an unrelated invalid object.
printf 'private unrelated canary' > "$root/full-copy/invalid-unrelated.json"
"$bin" evidence export -store "$root/full-copy" -id "$id" -out "$root/canary.jsonl" >/dev/null
cmp "$root/canary.jsonl" "$root/private.jsonl"
snapshot > "$root/source.after"; cmp "$root/source.before" "$root/source.after"
jq -n --arg root "$id" --arg excluded "$unrelated" --argjson files "$files" --argjson bytes "$bytes" --slurpfile p "$root/export.json" '{
 schema:1,root:$root,excluded_example:$excluded,
 baseline:{accepted:false,files:$files,bytes:$bytes,unrelated_included:true,replay_identical:true},
 challenger:{accepted:true,transfer_files:1,restored_files:$p[0].nodes,restored_bytes:$p[0].node_bytes,transfer_bytes:$p[0].pack_bytes,pack_sha256:$p[0].pack_sha256,unrelated_included:false,replay_identical:true},
 source_unchanged:true,repeat_pack_identical:true,negative_controls:13,no_execution:true}' > "$root/measurement.json"
cat "$root/measurement.json"
# Stable symlink/.. paths can mean a different actual destination from a
# lexically cleaned one. Reject ambiguity instead of choosing either.
mkdir "$root/left" "$root/right" "$root/right/child"
ln -s "$root/right/child" "$root/left/alias"
reject "$bin" evidence export -store "$fixture" -id "$id" -out "$root/left/alias/../ambiguous"
reject "$bin" evidence restore -pack "$root/private.jsonl" -id "$id" -out "$root/left/alias/../ambiguous"
reject "$bin" evidence export -store "$root/left/alias/.." -id "$id" -out "$root/wrong"
reject "$bin" evidence verify-pack -pack "$root/left/alias/../private.jsonl" -id "$id"
reject "$bin" evidence export -store "$fixture" -id "$id" -out "$root/not-a-file/"
test ! -e "$root/left/ambiguous";test ! -e "$root/right/ambiguous";test ! -e "$root/not-a-file"
printf 'Path ambiguity controls: symlink/parent traversal rejected, trailing separator export rejected.\n'
