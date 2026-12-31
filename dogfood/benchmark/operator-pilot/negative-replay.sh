#!/usr/bin/env bash
# A rehashed primary artifact with a substituted candidate SHA must not replay.
set -eu -o pipefail
src=$(cd "$(dirname "$0")" && pwd);bin=$(realpath "${1:?compiled attractor}")
d=$(mktemp -d);trap 'rm -rf "$d"' EXIT; cp -R "$src" "$d/pilot"; cd "$d/pilot"
f=artifacts/windows-plain-primary.json
jq '.submitted="1111111111111111111111111111111111111111"' "$f" > tmp;mv tmp "$f"
dhash=$(sha256sum "$f"|cut -d' ' -f1)
jq -c --arg sha "$dhash" 'if .task=="windows" and .arm=="plain" then .source_sha256=$sha else . end' primary.jsonl > tmp;mv tmp primary.jsonl
if bash replay.sh "$bin" >/dev/null 2>&1; then echo 'forged receipt incorrectly accepted' >&2;exit 1;fi
echo 'Rehashed receipt with changed original submission rejected.'

cp "$src/artifacts/windows-plain-primary.json" "$f";cp "$src/primary.jsonl" .
sed '1d' "$src/secondary.jsonl" > secondary.jsonl
id=$("$bin" benchmark seal -store "$d/store" -input plan-fixed.json|jq -er .plan)
"$bin" benchmark report -store "$d/store" -id "$id" -trials secondary.jsonl > secondary-results.json
if bash replay.sh "$bin" >/dev/null 2>&1;then echo 'dropped slot accepted' >&2;exit 1;fi
echo 'Dropped captured slot rejected even with regenerated aggregate.'
