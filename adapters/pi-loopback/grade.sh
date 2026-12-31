#!/bin/sh
set -eu
# Input arrives only through stdin from the trusted controller's frozen bytes;
# binding a private mode-0400 host file would require extra container privilege.
expected=$(printf 'amber\nblue\ncyan\n' | sha256sum | cut -d' ' -f1)
observed=$(sha256sum)
observed=${observed%% *}
if [ "$expected" = "$observed" ]; then
  printf 'pass\n'
else
  printf 'fail\n'
fi
