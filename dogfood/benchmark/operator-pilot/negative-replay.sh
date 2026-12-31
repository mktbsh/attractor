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
