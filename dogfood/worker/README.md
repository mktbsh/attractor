# Pinned role worker handoff

The baseline binary from `6c450aa1a5d42621e13c3a963b323370716782d6` sealed the comparison before the final execution: `fea073eed6525b591cc23695d86c97cf9019e540c2fb966119ab5d980e5df989`. The fixed criterion was identical deterministic output from the same archived, public role projection, a durable independently inspectable receipt bound to the exact view/brief/executable, explicit authorization, successful private export, and no new submission. The baseline JSON evaluator checks the operator-written observation, not the native code's behavior itself.

The actual binary-to-worker handoff was measured once using a deterministic `cat` executable and the historical Navigator projection. Both paths used the same 1,222 bytes and produced byte-identical output (SHA-256 `bce2007d7c12f95700ebf5bb1033e2f953f2bc87e0e31db6c76975a2e606efc9`).

| Path | Script-invoked processes | Wall time | Typed worker receipts | New evidence nodes |
| --- | ---: | ---: | ---: | ---: |
| Manual export / worker | 2 | 19.57 ms | 0 | 0 |
| Grant / run / inspect / export | 4 | 42.73 ms | 1 | 2 |

Process counts cover the explicit top-level invocations in the comparison script (not every descendant process or setup operation). The reviewed handoff costs extra operations in this tiny fixture; it adds structured provenance, not a demonstrated speed improvement. No model, evaluator, or human typing was measured. Usage fields remain null. The two record branches contain operator-written observations, not new independent AI strategies.

Reproduce with trusted old and new binaries:

```sh
node examples/roles/measure-worker.mjs /path/to/old-attractor /path/to/new-attractor dogfood/roles/retrospective/store
```

A real deterministic Pi RPC worker is separately exercised by `mise run pi-verify`: it starts a new offline profile with its own fixture command and reports actual handled RPC response without agent or tool events. That fixture does not call a model and is not used as the performance comparison.

The pinned route's public driver grant/receipt are retained in `driver/`. These records contain only this public test projection. Verify offline, without executing the worker, by copying the archived public DAG and these two nodes to a new private directory:

```sh
(umask 077
 store=$(mktemp -d)
 cp dogfood/roles/retrospective/store/*.json "$store/"
 cp dogfood/worker/driver/*.json "$store/"
 attractor role worker-inspect -store "$store" -id bd987b61191491d1fd31d02da20acff3885156be327a4fe3ee5993a9289aeedc
)
```

The comparison receipt `e716b4b34f4f5e1ace2b87fc8a5c5649c35aa9fb40fa56819dd2f97e71c30fff` records manual as failed and pinned as eligible for human review against the frozen receipt-provenance criterion. Neither result is an agent acceptance, adoption decision, or demonstrated causal improvement. No attractor candidates.

Restore the comparison record branches in a disposable clone and replay:

```sh
base64 -d dogfood/worker/worldlines.bundle.b64 > /tmp/attractor-worker.bundle
git bundle verify /tmp/attractor-worker.bundle
git fetch /tmp/attractor-worker.bundle 'refs/heads/dogfood/worker-*:refs/heads/dogfood/worker-*'
attractor replay -repo . -receipt dogfood/worker/records/e716b4b34f4f5e1ace2b87fc8a5c5649c35aa9fb40fa56819dd2f97e71c30fff.json
```
