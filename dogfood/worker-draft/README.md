# Receipt-bound text-worker draft projection

The baseline CLI at `aec896715933152cb804bf34c233168de198fcfb` sealed the comparison before the final execution (plan `6deecae7735a657fae866481ad228931ae4c392c420523a472cd83e043b88294`). Frozen acceptance: zero manual claim-field transcriptions while preserving exact completed typed submissions, explicit operator declaration, invalid/untouched draft rejection and no evidence writes during projection.

The actual baseline CLI ran a deterministic worker executable for each of the three supported text roles using archived public stage roots. The same receipt was used by old and new paths.

| Role | Manual claim transfers | Projected claim transfers | Required explicit state/read edits | Manual CLI calls | Projected CLI calls |
| --- | ---: | ---: | ---: | ---: | ---: |
| Navigator | 1 | 0 | 2 | 3 | 2 |
| Theorist | 2 | 0 | 2 | 3 | 2 |
| Foresight | 3 | 0 | 2 | 3 | 2 |
| Total | 6 | 0 | 6 | 9 | 6 |

All three completed submission digests and assessment JSON matched exactly. All three untouched worker drafts were rejected without evidence-store changes. An actual successful worker process returning a forbidden `state` field was also rejected. Usage remains unknown and was not filled by the worker. No live model, checker, or human typing was measured. The 3 CLI calls saved are *top-level invocation counts* for these successful handoffs, excluding shared preparation, worker run and the intentional negative probes. Timing samples are reported in `measurement.json`; the tiny measurements are mixed and support no generalized speed claim.

Reproduce:

```sh
node examples/roles/measure-worker-draft.mjs /path/to/old-attractor /path/to/new-attractor dogfood/roles/retrospective/store
```

This is deterministic operator reproduction, not independent AI development. The old evaluator checks only operator-written observations. In the real nested Pi RPC fixture, a separate offline worker emits a typed candidate, the outer Pi shows metadata and privately exports a draft, and a later explicit operator completion produces the original expected typed result. That fixture is verified by `mise run pi-verify`, not included in the transcription counts.

The `driver/` directory contains the ten public fixture nodes added by the measurement, including the negative worker attempt. To verify offline without relaunching them:

```sh
(umask 077
 store=$(mktemp -d)
 trap 'rm -rf "$store"' EXIT
 cp dogfood/roles/retrospective/store/*.json "$store/"
 cp dogfood/worker-draft/driver/*.json "$store/"
 attractor role worker-draft -store "$store" -id efba3a088654631e662d4f7f5f845145317598e4d9d747aa7191a4a4ae75cf7b > "$store/navigator-draft.json"
 # The following must fail: extra worker claim of submission state.
 ! attractor role worker-draft -store "$store" -id 62364a8907559778664bb343b87f77807a7281d3ae2e962d5f371fd40c4c52e0
)
```

The comparison receipt `332013f1e909bce0706620095a887d579cd3b0adf1cc39a89430a6b50ecc0c70` records manual as failed and projected as eligible for human review against the exact transcription criterion, not an agent task-quality judgment. No attractor candidates. Restore operator observation branch objects in a disposable clone:

```sh
base64 -d dogfood/worker-draft/worldlines.bundle.b64 > /tmp/attractor-worker-draft.bundle
git bundle verify /tmp/attractor-worker-draft.bundle
git fetch /tmp/attractor-worker-draft.bundle 'refs/heads/dogfood/worker-draft-*:refs/heads/dogfood/worker-draft-*'
attractor replay -repo . -receipt dogfood/worker-draft/records/332013f1e909bce0706620095a887d579cd3b0adf1cc39a89430a6b50ecc0c70.json
```
