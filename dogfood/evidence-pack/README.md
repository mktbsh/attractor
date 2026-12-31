# Private exact-root transfer comparison

The previous main `6da7f73d5d616cf51e6e8d77fc462b6e10fe68ff` sealed the comparison plan `8ce77801f4e4bc2e2139bb760bcb844d000fe6e2b3d2629fd248a40cdc103059` before the implementation's actual paired run. The task fixes one exact linked Builder role-close root from the public synthetic [Builder provenance fixture](../builder-link/README.md), with unchanged canonical evidence bytes and an identical selected typed role report. The criterion requires only the exact reachable closure, not every unrelated alternative in the store.

The baseline uses the former manual whole-store copy and invokes the real previous CLI's `role inspect`. The challenger uses the real new `evidence export`, `verify-pack`, `restore` and `role inspect` commands. Exact shared selected root and report bytes are the same. Results from the actual archived source store:

| Metric | Whole-store copy | Exact closure pack |
| --- | ---: | ---: |
| Files transferred | 75 | 1 |
| Bytes transferred (contents) | 52,165 | 21,672 |
| Restored evidence objects | 75 | 26 |
| Restored canonical evidence bytes | 52,165 | 19,423 |
| Unrelated branch included | yes | no |
| Identical selected typed replay | yes | yes |

The transfer count includes new JSON Lines manifest and framing overhead; no compression is used. Transfer bytes decreased by 58.5%, restored node bytes by 62.8%. These are content byte measurements, not filesystem allocation, network packet counts, timing or future compression claims. Different roots may reach every object, in which case a pack may be larger than the sum of node bytes.

All 13 rejected CLI controls (wrong/missing/duplicate selection, destination reuse, malformed/tampered/missing/extra objects, symlinks and source/alias writes) preserved the selected source. Unit tests separately reject FIFO input, inconsistent counts/ordering, duplicate keys, noncanonical records, root replacement and interrupted writes. An independent review then uncovered two additional boundary failures, fixed and covered by five real CLI path controls (literal symlink/parent traversal and export trailing slash) and a separate real SIGINT cancellation test on an actual valid 12 MiB pack. The 13-case historical measurement is retained, not rewritten. Actual restrictive umask 0277 still results in private Unix file/directory modes. Repeated export produced identical bytes and SHA-256; an unrelated invalid canary file in a copied store did not change the pack at all. Replay in the fresh store reproduced the original role report without the alternate manual close. All operations use structural evidence and no Git/evaluator/provider/model launch; no performance or model-quality benchmark.

This is a **synthetic public fixture**. The pack only omits unreachable objects; ancestors may still contain private memory, worker text, or source bundles. It is not encrypted, redacted or sanitized, and it conveys no permission to share private evidence. The terminal commands do not publish, upload, approve or submit a role, and there is no Pi export command. Receiver must use an independently selected expected root. Verification authenticates exact bytes relative to that root, not identity, authorship, actual execution or factual truth.

## Reproduce

```sh
mise run pack-demo
# With an actual previously built CLI as baseline:
bash examples/evidence/pack-demo.sh /path/to/new-attractor /tmp/new-pack-fixture /path/to/old-attractor
```

The [measurement](measurement.json) records exact counts and bytes. [selected.jsonl](selected.jsonl) is the exact actual new archive, containing **only** the selected synthetic fixture graph. Its digest `8ec79daedf5aa945db0f1b30e97325d2dba9456d8ba2dbeb7879818136a4f4bb` is not the role root. Verify and replay actual saved bytes without the source store:

```sh
(umask 077
 tmp=$(mktemp -d)
 trap 'rm -rf "$tmp"' EXIT
 root=732613e2a1630226bc59d1a95c13ec38ccd4a52df98041674674c0751793fb54
 attractor evidence verify-pack -id "$root" -pack dogfood/evidence-pack/selected.jsonl
 attractor evidence restore -id "$root" -pack dogfood/evidence-pack/selected.jsonl -out "$tmp/store"
 attractor role inspect -store "$tmp/store" -id "$root" > "$tmp/actual.json"
 cmp "$tmp/actual.json" dogfood/builder-link/linked-close.json
)
```

The [v1 operator-observation comparison](records) binds the independently measured criterion files from the old/new workflow. Receipt `a693ee3e36be3ddf0b8f891c2d0725f1784137373550f51b16efd7d55ad4e406` marks full copy as not meeting the exact-closure criterion, not as an invalid role report. This checks the observation files, not the native tool execution. Restore the incremental observation-only Git bundle into a disposable clone with prerequisite main `6da7f73`:

```sh
base64 -d dogfood/evidence-pack/worldlines.bundle.b64 > /tmp/attractor-pack-comparison.bundle
git bundle verify /tmp/attractor-pack-comparison.bundle
git fetch /tmp/attractor-pack-comparison.bundle 'refs/heads/dogfood/evidence-pack-*:refs/heads/dogfood/evidence-pack-*'
attractor replay -repo . -receipt dogfood/evidence-pack/records/a693ee3e36be3ddf0b8f891c2d0725f1784137373550f51b16efd7d55ad4e406.json
```
