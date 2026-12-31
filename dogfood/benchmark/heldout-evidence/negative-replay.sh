#!/usr/bin/env bash
# Regenerating row hashes cannot change what a submitted implementation did.
set -eu -o pipefail
b=$(realpath "${1:?compiled attractor}");src=$(cd "$(dirname "$0")" && pwd);w=$(mktemp -d);trap 'rm -rf "$w"' EXIT
# First run all genuine data. An unrelated failure must not make this test green.
bash "$src/replay.sh" "$b" > "$w/control.log" || { echo "E_POSITIVE_CONTROL_FAILED" >&2; exit 1; }
cp -R "$src" "$w/pilot";cd "$w/pilot"
o=observations/delivery-base.json
jq '.recurrence["old-attempt"]="recurred"' "$o" > tmp;mv tmp "$o";digest=$(sha256sum "$o"|cut -d' ' -f1)
jq -c --arg s "$digest" 'if .task=="delivery" and .arm=="base" then .source_sha256=$s else . end' rows.jsonl > tmp;mv tmp rows.jsonl
rc=0;bash replay.sh "$b" > "$w/tamper.log" 2>&1 || rc=$?
if [[ $rc != 42 ]] || ! grep -Fxq 'E_RECURRENCE_MISMATCH delivery/base' "$w/tamper.log";then
 echo 'E_WRONG_NEGATIVE_FAILURE' >&2;cat "$w/tamper.log" >&2;exit 1
fi
echo 'Regenerated receipt digest cannot assert a recurrence absent from actual grading.'
