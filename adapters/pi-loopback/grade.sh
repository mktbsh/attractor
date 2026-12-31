#!/bin/sh
set -eu
# Distinguish infrastructure errors from an observed wrong answer.
test -f /submission && test -r /submission
expected=$(printf 'amber\nblue\ncyan\n' | sha256sum | cut -d' ' -f1)
observed=$(sha256sum /submission | cut -d' ' -f1)
if [ "$expected" = "$observed" ]; then
  printf 'pass\n'
else
  printf 'fail\n'
fi
