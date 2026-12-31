# Explicit Builder artifact comparison (initial schema-1 pilot)

See [v2 repeat measurement](v2/README.md) for the final synthetic parentless worker and normalized bundle prerequisite. These initial observations are preserved unchanged; historical grant is inspect/export/reverify only.

The baseline binary at `cae282754dbc0c657395b8f9d1be7de9b4498657` sealed comparison `e00cb2c65856c387b0e47885d7cb40c162b1f3a17c65a5d39c5c2a70cd8fd73a` before the final execution. The criterion: identical approved-source artifact tree, exact direct parent, unchanged source checkout, private bundle export and manual import verification, durable bounded worker provenance, and no role submission.

A synthetic local source repository contains a prior commit, an approved base, unrelated branches, dummy private local configuration and an intentionally dirty file. The pinned worker received only the approved committed snapshot in a fresh shallow independent repository. It edited one explicit existing regular file. A separate controller-owned repository produced the candidate without reading worker Git config or executing its hooks. The original worktree and refs were unchanged.

| Path | Candidate commitment | Verified provenance receipts | Measured duration |
| --- | --- | ---: | ---: |
| Manual | `4e3bd4771b081238ad6c094ea55671f48b43741f` | 0 | 29.56 ms |
| Controller | `4e3bd4771b081238ad6c094ea55671f48b43741f` | 1 | 156.12 ms |

Identical tree `26d93e444255616db698dc81e5e7106c35a69252`, exact original parent `711cece972fbba113a2821d60225bd0acf3534cd`, private candidate bundle 424 bytes. The explicit operator export, Git bundle verification/fetch to a separate clone, and read-only core artifact verification succeeded. The same candidate hash is a deliberately deterministic fixture (same author/committer metadata and timestamp), not proof of independent agent authorship.

The elapsed measurements are a single manual write/index/commit and the controller's grant+run, excluding common setup and later verification/import. The latter includes extra provenance operations, not a speed comparison. No evaluator or model was invoked; provider usage remains unknown. The operator observation branches are records, not independent AI agents. The baseline JSON evaluator reads the observations, not the native process.

Reproduce:

```sh
node examples/roles/measure-builder.mjs /path/to/old-attractor /path/to/new-attractor
```

Verify the retained public fixture without rerunning the worker. This creates a new disposable repository, imports the synthetic base first, then the explicitly exported candidate:

```sh
(umask 077
 tmp=$(mktemp -d)
 trap 'rm -rf "$tmp"' EXIT
 mkdir "$tmp/store" "$tmp/repo"
 cp dogfood/builder/driver/*.json "$tmp/store/"
 base64 -d dogfood/builder/fixture-base.bundle.b64 > "$tmp/base.bundle"
 git init --template= "$tmp/repo"
 git -C "$tmp/repo" fetch "$tmp/base.bundle" refs/heads/fixture-base:refs/heads/fixture-base
 receipt=fb8f94fff25f1ad334691f1fe3fd2f35464bd28921998c437145e698992ca193
 attractor role worker-builder-inspect -store "$tmp/store" -id "$receipt"
 attractor role worker-builder-export -store "$tmp/store" -id "$receipt" -out "$tmp/candidate.bundle"
 git -C "$tmp/repo" bundle verify "$tmp/candidate.bundle"
 git -C "$tmp/repo" fetch "$tmp/candidate.bundle" refs/heads/attractor-candidate:refs/heads/review-candidate
 attractor role worker-builder-verify -store "$tmp/store" -id "$receipt" -repo "$tmp/repo"
)
```

The race suite separately rejects out-of-scope changes, new/deleted files, modes, symlinks, FIFOs, invalid .git type, output cap, too-large files, empty change and nonzero worker exit. It checks the controller does not run worker hooks and production-entrypoint SIGTERM cannot produce an artifact. The real Pi smoke runs the deterministic local Builder through explicit terminal authorization, inspects metadata without candidate text and does an explicit fixture bundle import. It does not execute a model.

Comparison receipt `708cf87d541990776ee9ec9ab6dbb95ee223c8c6a4f53ec5bb0d7c8af8a5e13f` records manual as failed and pinned as eligible for review against the provenance criterion, no attractor candidates. No submission or approval is made.

```sh
base64 -d dogfood/builder/worldlines.bundle.b64 > /tmp/attractor-builder.bundle
git bundle verify /tmp/attractor-builder.bundle
git fetch /tmp/attractor-builder.bundle 'refs/heads/dogfood/builder-*:refs/heads/dogfood/builder-*'
attractor replay -repo . -receipt dogfood/builder/records/708cf87d541990776ee9ec9ab6dbb95ee223c8c6a4f53ec5bb0d7c8af8a5e13f.json
```
