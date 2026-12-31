#!/bin/sh
set -eu
mkdir -p /logs/verifier
printf 'amber\nblue\ncyan\n' > /tmp/expected-palette
if cmp -s /tmp/expected-palette /app/palette.txt; then reward=1; else reward=0; fi
printf '%s\n' "$reward" > /logs/verifier/reward.txt
