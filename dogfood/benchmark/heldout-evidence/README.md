# Does a frozen lesson prevent recurrence on held-out tasks?

**No benefit was observed.** The baseline already passed every task and targeted case. Do not promote this memo to production, claim a regression was solved in general or infer that memory is useless.

The development incidents were the grading-wrapper failure in [#12](https://github.com/mktbsh/attractor/pull/12) and common/runner diagnostic being mistaken for a negative test assertion in [#13](https://github.com/mktbsh/attractor/pull/13). We froze a [single general lesson](lesson.txt) **before creating** different held-out task families: parcel-delivery receipts, instrument assay frames and artifact-publication attestations. The lesson names no held-out fixture values. This is an experimental prompt, not a human-approved Attractor memory or an automatic change to repository instructions.

| Held-out family | Hidden checks passed, no lesson / lesson | Targeted false-decision recurrences, no lesson / lesson | Dispatch to acknowledgment upper observation, no lesson / lesson |
| --- | --- | --- | --- |
| Delivery | 9/9 · 9/9 | 0/6 · 0/6 | 27 s · 33 s |
| Instrument | 10/10 · 10/10 | 0/8 · 0/8 | 27 s · 23 s |
| Publication | 8/8 · 8/8 | 0/6 · 0/6 | 27 s · 24 s |

Task success: 3/3 vs 3/3. Families with a recurrence: 0/3 vs 0/3. Unknown targeted outcomes: zero in both arms. A targeted case expects **unknown** in the presence of insufficient/conflicting evidence; definite *rejections* as well as false acceptances count as recurrences. The 20 cases are nested in three tasks, not 20 independent replicates. The small cohort allows no statistical ranking. All public and hidden test outcomes were retained.

## Prospective protocol

- We sealed the task sources, independent hidden checks, thresholds, exact prompt note, model/effort, and environment before dispatch (plan in [store](store)). Inputs and outputs are accounted for by task × arm; otherwise missing runs/diagnostics are unknown, not zero.
- Before any participant started, a fresh offline grader exercised the intended test body: three starters failed (not setup failure) and three separately prepared positive controls passed. The starter returns unknown for everything, demonstrating why recurrence cases cannot replace the full-task score.
- Six fresh GPT‑6.2 Astra Ultra subagents used their separately assigned copies of the same initial checkout, tools, ten-minute deadline, no feedback, one submitted SHA. Both arms first obtained a real sealed Attractor brief. Only the treatment brief carried the frozen note. Alternated which arm was dispatched first, as specified in the environment. This is operator-mediated, not Pi, OMP, or a Codex app-server run. Limited checkout scope/empty conversation were procedural; neither isolation nor model identity is authenticated by these hashes.
- Operator receipt times are coarse, include coordination delay and do not measure pure model/runtime speed. All workers submitted once; no corrections requested. Full token usage and normalized dollars for all work, including coordinators and grading, were unavailable. No paid API was used; v1's administrative token ceiling was not enforced. The controller and both suites were authored by the same operator; requirements were deliberately explicit and synthetic. There is no evidence here about delayed retention in a user population or unseen real repositories.
- Fixtures are public after this experiment: they must **not** be presented again as secret holdouts. Do not auto-ingest these observations as memory feedback.

## Reproduce independently, without model calls

On Linux with Git, jq, base64, sha256sum, and Go 1.27.5:

    mise exec -- go build -o /tmp/attractor-heldout-bin ./cmd/attractor
    mise exec -- bash dogfood/benchmark/heldout-evidence/replay.sh /tmp/attractor-heldout-bin

Replay restores the exact worker and reference Git commits; validates lesson, sealed briefs, source, hidden tests, trial rows and cohort; grades the 12 restored submissions/references; and recomputes all per-case recurrence results from actual Go test events. Timing and operator identity are not independently reproducible.

Run `bash dogfood/benchmark/heldout-evidence/negative-replay.sh /tmp/attractor-heldout-bin` to verify that changing a recurrence label and recomputing the artifact digest cannot substitute for the actual Go test verdict.

The exact original grading-wrapper bytes are archived under `fixtures/original-grade.py.txt` (historical evidence, not an executable entry point); the replay verifies its SHA-256 against the sealed environment. It references temporary directories created only for this experiment. Digests bind bytes, not wall-clock chronology or trusted identity; the freeze/dispatch ordering is an operator observation.

The portable regrade is deliberately stricter than the frozen wrapper: a published success requires every expected positive/public and hidden test to run and pass; a targeted recurrence requires the specific test assertion reporting one of that domain's definite decisions instead of unknown. A panic or missing assertion is unknown, not observed recurrence. All six already-passing recorded results reproduce unchanged. `bash dogfood/benchmark/heldout-evidence/controls.sh /tmp/attractor-heldout-bin` checks a broken tool, deliberately wrong result, panic and skipped public test. The tamper test first requires an intact replay and then requires the precise failure diagnostic from the deliberate mutation.
