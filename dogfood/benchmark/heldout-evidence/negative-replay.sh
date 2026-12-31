#!/usr/bin/env bash
# Regenerating row hashes cannot change what a submitted implementation did.
set -eu -o pipefail
b=$(realpath "${1:?compiled attractor}");src=$(cd "$(dirname "$0")" && pwd);w=$(mktemp -d);trap 'rm -rf "$w"' EXIT
cp -R "$src" "$w/pilot";cd "$w/pilot"
o=observations/delivery-base.json
jq '.recurrence["old-attempt"]="recurred"' "$o" > tmp;mv tmp "$o";digest=$(sha256sum "$o"|cut -d' ' -f1)
jq -c --arg s "$digest" 'if .task=="delivery" and .arm=="base" then .source_sha256=$s else . end' rows.jsonl > tmp;mv tmp rows.jsonl
if bash replay.sh "$b" >/dev/null 2>&1;then echo 'fabricated recurrence accepted' >&2;exit 1;fi
echo 'Regenerated receipt digest cannot assert a recurrence absent from actual grading.'
