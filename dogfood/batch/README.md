# Coordinated two-role worker comparison

The baseline binary from `4afd22ce2ca4f4c4a9e203d157e3ce0a7f0c6833` sealed plan `5ea79026dd0fb8aa7f7137d388169af6c3bdbc78ba83d4ac8df9e2aa0556103f` before the trials. Fixed criterion: same role/view/grant and deterministic output bytes, both frozen slots retained in a batch attempt, no submission, explicit authorization, and parallel wall time less than the serial fixture. The existing JSON evaluator checks operator-written observations, not the processes directly.

The same two reviewed shell scripts sleep for 0.4 seconds and emit fixed typed candidate bytes against the public archived stage-two projection. Five paired trials alternate order:

| Pair | Serial wall ms | Batch wall ms |
| --- | ---: | ---: |
| 1 | 841.24 | 558.91 |
| 2 | 864.80 | 545.76 |
| 3 | 889.98 | 475.17 |
| 4 | 856.10 | 506.86 |
| 5 | 835.54 | 508.63 |
| Median | 856.10 | 508.63 |

Batch wall time was lower in all five pairs; the ratio of the medians is approximately 1.68× (40.6% lower measured wall time). All ten role outputs are byte-identical across the two routes, and all ten batch slots have distinct terminal receipts linked to their exact attempt. Top-level launch invocations are two vs one; common projection/grant setup, the extra one-time batch seal and post-run inspection are excluded from the timed portion. This deliberately sleep-heavy fixture demonstrates process overlap, **not** less CPU, model tokens, actual human time, task quality or independently authenticated roles. Model calls were zero and usage is unknown.

Reproduce with the actual baseline and challenger binaries:

```sh
node examples/roles/measure-batch.mjs /path/to/old-attractor /path/to/new-attractor dogfood/roles/retrospective/store
```

The retained `driver/` DAG includes all five paired trials' public serial receipts, batch attempt/results/receipts, shared batch plan, grants and new views. For offline verification without rerunning the worker:

```sh
(umask 077
 store=$(mktemp -d)
 trap 'rm -rf "$store"' EXIT
 cp dogfood/roles/retrospective/store/*.json "$store/"
 cp dogfood/batch/driver/*.json "$store/"
 attractor role worker-batch-inspect -store "$store" -id 9875c80bb7d032635b91758ee2ea8d2dd558c2e103f214fd05708f469017aa07
)
```

The race tests separately exercise mixed nonzero/success, deadline with a not-run serial slot, actual SIGTERM to a production-entrypoint process, wrong second worker hash before the first launches, receipt from another attempt, and exact fanout preflight. The real Pi smoke verifies the two-slot metadata, refuses slash execution, and privately projects candidates from both selected worker receipts without changing the stage. No model used.

The comparison receipt `380a9b93776a7245805d4bafcf78e3c3988325676b019fb018f15c97a577a745` records serial as failed and batch as eligible for review **against the frozen coordination/wall-time criterion**; that is not an adoption decision. The branches contain operator observations, not independent AI strategies. Restore in a disposable clone:

```sh
base64 -d dogfood/batch/worldlines.bundle.b64 > /tmp/attractor-batch.bundle
git bundle verify /tmp/attractor-batch.bundle
git fetch /tmp/attractor-batch.bundle 'refs/heads/dogfood/batch-*:refs/heads/dogfood/batch-*'
attractor replay -repo . -receipt dogfood/batch/records/380a9b93776a7245805d4bafcf78e3c3988325676b019fb018f15c97a577a745.json
```
