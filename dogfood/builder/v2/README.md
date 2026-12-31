# Revised Builder worker scope and repeat measurement

This is the subsequent run under the **same frozen comparison plan** in [v1 records](../README.md), after independent review identified the bounded Git stdout reader fast-path bypass and recommended avoiding original commit metadata in the worker repository. The final schema-2 grant uses only the approved tree and a parentless synthetic worker commit; the original commit raw object is retained only in the controller. The thin bundle's prerequisite description is normalized to a constant, with exact prerequisite object ID and pack preserved. The original v1 public fixture remains inspectable for historical evidence but the old grant cannot execute again.

The revised actual deterministic worker asserted the real source commit and its older parent object were unavailable, the exact tree hash matched, and no source configuration/remote was present. The controller created the **same** candidate commit `4e3bd4771b081238ad6c094ea55671f48b43741f` and tree `26d93e444255616db698dc81e5e7106c35a69252` as the manually constructed artifact, with exact original base parent.

| Path | Provenance receipts | Measured duration |
| --- | ---: | ---: |
| Manual write/index/commit | 0 | 14.01 ms |
| Controller grant/run | 1 | 117.67 ms |

The 451-byte normalized bundle was manually verified/imported and independently checked against the actual Git objects. No source worktree/reference change, role submission, model or checker invocation. No raw worker stdout retained. The measurements add provenance; they do not support a speed improvement or model-performance claim.

Same reproducibility script as original: `node examples/roles/measure-builder.mjs OLD_CLI NEW_CLI`. The updated public synthetic fixture source and saved driver nodes are included here. Verify without rerunning the worker:

```sh
(umask 077
 tmp=$(mktemp -d)
 trap 'rm -rf "$tmp"' EXIT
 mkdir "$tmp/store" "$tmp/repo"
 cp dogfood/builder/v2/driver/*.json "$tmp/store/"
 base64 -d dogfood/builder/v2/fixture-base.bundle.b64 > "$tmp/base.bundle"
 git init --template= "$tmp/repo"
 git -C "$tmp/repo" fetch "$tmp/base.bundle" refs/heads/fixture-base:refs/heads/fixture-base
 receipt=99be6cb6d07502df617e01cc1a718c9078094abd5e87de96b764238d25679475
 attractor role worker-builder-inspect -store "$tmp/store" -id "$receipt"
 attractor role worker-builder-export -store "$tmp/store" -id "$receipt" -out "$tmp/candidate.bundle"
 git -C "$tmp/repo" bundle verify "$tmp/candidate.bundle"
 git -C "$tmp/repo" fetch "$tmp/candidate.bundle" refs/heads/attractor-candidate:refs/heads/review-candidate
 attractor role worker-builder-verify -store "$tmp/store" -id "$receipt" -repo "$tmp/repo"
)
```

The final comparison receipt is `78fa0a49ab305a74cf039e8454fd3783728b8d7063173b3acf922183161b0e25`: manual failed and pinned eligible for review against the preserved provenance criterion; no attractor candidate. These are operator observation branches, not independent model strategies.

```sh
base64 -d dogfood/builder/v2/worldlines.bundle.b64 > /tmp/attractor-builder-v2.bundle
git bundle verify /tmp/attractor-builder-v2.bundle
git fetch /tmp/attractor-builder-v2.bundle 'refs/heads/dogfood/builder-v2-*:refs/heads/dogfood/builder-v2-*'
attractor replay -repo . -receipt dogfood/builder/v2/records/78fa0a49ab305a74cf039e8454fd3783728b8d7063173b3acf922183161b0e25.json
```
