# Operating Attractor: evidence before adoption

Freeze a question, compare work, observe independently, preserve the selected evidence, and learn only what the evidence supports. An eligible artifact and a demonstrated improvement to the harness are different outcomes. Neither automatically authorizes adoption.

## Choose the right loop

| Question | Workflow | Meaning of completion |
| --- | --- | --- |
| Will this artifact meet independently selected checks? | [Role Protocol and single-artifact observation](../README.md#role-protocol-and-approved-memory) | Exact observed checks and separate review; eligibility for human review |
| Why does a failure recur across distinct approaches? | [Experiment Kernel](../README.md#experiment-kernel-and-evidence-dag), [trajectory](../README.md#worldline-trajectory) | Observed pattern and a targeted, falsifiable comparison; not generalized proof |
| Does a harness change improve success or resource usage? | [Paired benchmark](../examples/benchmark/README.md), [held-out lesson experiment](../dogfood/benchmark/heldout-evidence/README.md) | Matched cohort, independently graded outcomes and explicit uncertainty |

Routine tasks need not use six model sessions. Use the smallest frozen workflow that preserves the necessary independence and quality checks; more orchestration is not inherently better.

## Start with the real Pi package, without a model

From a reviewed Attractor checkout on Linux, with mise, Git, Bash, jq, GNU realpath and make available, run this one command block. It installs the pinned dependencies locally, builds the core, and executes the real Pi tutorial in a disposable profile. No global Pi installation, user credentials, model or evaluator is needed. Toolchain/package installation may require network access; the tutorial itself uses offline Pi.

```sh
mise trust && mise install && \
  mkdir -p bin && \
  mise exec -- go build -o "$PWD/bin/attractor" ./cmd/attractor && \
  mise exec -- npm ci --prefix pi/verify --include=dev --ignore-scripts --no-audit --no-fund && \
  mise exec -- node pi/first-run.mjs "$PWD/bin/attractor" "$PWD/pi/verify/node_modules/.bin/pi"
```

The [first-run tutorial](../README.md#first-run-without-a-model-or-a-project) runs actual slash commands through RPC, rejects the untouched draft, records an explicit Navigator frame, verifies its close, and opens stage two. Expected: `navigator_submission: "recorded"`, `next_stage: 2`, zero model and evaluator calls. It does not build an actual project artifact. If using your own reviewed installation, `/attractor status` checks the core CLI before following the [interactive entry point](../README.md#human-operated-entry-point).

## Full six-role artifact and portable replay

Run this after building the core above. These are real CLI operations on a synthetic fixture with scripted role declarations. The Builder and checker actually execute; no LLM is called.

```sh
(set -eu
 umask 077
 tmp=$(mktemp -d)
 trap 'rm -rf "$tmp"' EXIT
 bin="$PWD/bin/attractor"
 bash examples/roles/builder-link-demo.sh "$bin" "$tmp/role"
 # Retain exactly the selected linked final close, not an inferred latest root.
 root=$(jq -er .linked.close "$tmp/role/link-measurement.json")
 "$bin" evidence export -store "$tmp/role/store" -id "$root" -out "$tmp/selected.jsonl"
 "$bin" evidence verify-pack -pack "$tmp/selected.jsonl" -id "$root"
 "$bin" evidence restore -pack "$tmp/selected.jsonl" -id "$root" -out "$tmp/review-store"
 "$bin" role inspect -store "$tmp/review-store" -id "$root" > "$tmp/replay.json"
 cmp "$tmp/replay.json" "$tmp/role/linked-close.json"
 jq '{decision,separation,integrity}' "$tmp/replay.json"
)
```

The real [fixture](../examples/roles/builder-link-demo.sh) exercises separate local Builder snapshots, bounded artifact creation, explicit Git bundle import and verification, receipt-linked Builder submission, separate exact-artifact observation, and six selected role slots. The fresh store reconstructs the exact selected report (`eligible-for-human-review`, `procedural-unverified`, `verified-saved-claims`), including its controller provenance. The fixture also tests that missing or tampered linked evidence is rejected, without invalidating a different commit-only submission. The checker need not run for replay. This establishes saved structure, not authenticated authorship, hard isolation or model-quality improvement.

Run the standard complete verification with `mise run verify && mise run experiment-demo && mise run pi-verify`. The first-run tutorial above and real Pi RPC smoke are separate from the six-role fixture.

## Operate on a real project

1. **Freeze.** Seal the task, exact source commit, checks, reviewed checker/launcher identity and limits before any work. Distinguish artifact acceptance from hypotheses about cause. Give workers only their assigned projections and explicitly authorized source.
2. **Work.** Use separate contexts and [trusted local drivers](../README.md#explicit-trusted-local-text-workers) or manual environments. Actual usage can be unknown. Worker output is not a role submission; a draft cannot approve or submit itself.
3. **Select.** Review typed role output, explicitly disclose reads and usage, choose the exact cohort, and advance from the selected root. Stage-two batch execution does not select the answers. Procedural context separation is not an OS sandbox.
4. **Observe.** Verify the imported Builder candidate in a disposable trusted Git repository. When using the controller driver, explicitly bind its successful schema-2 receipt to the Builder submission. Run the frozen independent checker with terminal authorization after selecting the Builder close. Do not assign an invented experimental arm merely to evaluate a direct-child candidate. Keep the Verifier observation separate from the Adversary challenge.
5. **Preserve.** Inspect the selected final close. Export a [private exact-root pack](../README.md#private-exact-root-evidence-transfer) only when a separately authorized operator needs the full selected graph. It is not encryption or sanitization: reachable worker output, memory and artifacts remain private. The receiver must know the expected root independently.
6. **Decide.** A known required failure blocks the artifact; incomplete evidence is not success. A scoped lesson can be proposed against reviewed evidence, but only explicitly approved versions enter future knowledge. Do not feed held-out test outcomes back into a frozen comparison. Real-code merge, deployment and memory adoption remain separate human decisions.

## What the measurements establish

These are retained, scoped operator/fixture comparisons, not additive speedups or measured human labor savings.

| Property | Measured result | Reference |
| --- | --- | --- |
| Stage transition | 7 → 4 top-level CLI invocations, same final digest in ten paired trials | [progress](../dogfood/progress/README.md) |
| Typed draft | 14 → 4/5/6/5 field assignments in four examples; identical completed submissions, untouched drafts rejected | [draft](../dogfood/draft/README.md) |
| Text-worker handoff | 0 → 1 typed provenance receipt, identical 1,222 output bytes; extra work (2 → 4 process invocations) | [worker](../dogfood/worker/README.md) |
| Worker draft | 6 → 0 claim transfers and 9 → 6 CLI invocations across three roles; six explicit state/read edits retained | [worker draft](../dogfood/worker-draft/README.md) |
| Two-worker batch | Median 856.10 → 508.63 ms, five sleep-heavy paired trials; 10/10 output hashes equal | [batch](../dogfood/batch/README.md) |
| Builder snapshot | Identical direct parent and tree; 0 → 1 typed receipt; 14.01 vs 117.67 ms for unequal provenance work | [Builder v2](../dogfood/builder/v2/README.md) |
| Single-artifact verification | Old route 2 baseline checks, 0 candidate checks, unknown; new route 1 exact candidate check, pass and selected human-review eligibility | [artifact review](../dogfood/artifact-review/README.md) |
| Linked provenance | Both pass; missing/tampered receipt invalidates only the linked result, manual result unchanged | [Builder link](../dogfood/builder-link/README.md) |
| Private transfer | 75 files / 52,165 B → 1 pack / 21,672 B → 26 restored files / 19,423 B; same selected report | [pack](../dogfood/evidence-pack/README.md) |

Trust boundaries remain important. Trusted native workers may use host privileges; pinning a binary or restricting a Git tree does not prove hard process isolation. A successful subprocess is not an approved role. The archive stores content-addressed claims, not independent attestation. Unknown provider usage is not zero. Small local timings and byte counts do not establish task quality, token efficiency or CPU throughput.

## Before claiming that Attractor improves AI performance

Regrade the actual archived submissions from both earlier model pilots, without invoking the models again:

```sh
mise exec -- bash dogfood/benchmark/operator-pilot/replay.sh "$PWD/bin/attractor"
mise exec -- bash dogfood/benchmark/operator-pilot/negative-replay.sh "$PWD/bin/attractor"
mise exec -- bash dogfood/benchmark/heldout-evidence/replay.sh "$PWD/bin/attractor"
mise exec -- bash dogfood/benchmark/heldout-evidence/negative-replay.sh "$PWD/bin/attractor"
mise exec -- bash dogfood/benchmark/heldout-evidence/controls.sh "$PWD/bin/attractor"
```

The brief pilot's original six infrastructure-unknown observations remain preserved. Corrected grading: **3/3 vs 3/3**. The held-out lesson pilot: **3/3 vs 3/3**, zero observed recurrence in 20 targeted cases per arm across three task families. Neither demonstrated a quality advantage. Tokens and complete cost are unknown; the cases are now public and cannot be reused as secret holdouts. The scripts reproduce the archived submissions, separately executed checker outcomes and negative controls, not the original provider sessions or reported time. No general adoption decision follows.

Actual pinned Pi HTTP fixtures also exposed a crucial budget boundary. Three throwing denial hooks still sent HTTP requests, and one provider callback led to two wire attempts on retry. The [independent synthetic admission gate](../adapters/pi-gate/README.md) refused those three attempts before its fixed responder and blocked the additional retry under a single reservation. It has no upstream provider or durable monetary reservation; this is not a production billing guard. The [real Pi loopback test](../adapters/pi-loopback/README.md) measured one vs two scripted HTTP requests and both artifacts passed separate grading, not actual inference quality.

A normal live Codex app-server turn was blocked in the development environment; authorized production inference remains unverified. A login status or catalog listing does not demonstrate a completed turn. Do not copy credentials, inspect hidden managed sessions or bypass access restrictions. The [comparison protocol](../adapters/harbor/README.md) deliberately accounts for a nested Codex agent loop as a different system under test.

Before comparing genuinely authorized live model arms:

- Pin effective model/version/effort, runner, operator protocol, tools and separate contexts. Obtain explicit authorization for spend and access.
- Establish an enforceable external admission boundary and hard limits, including all retries/children, durable reservations and complete reconciled costs. The Pi extension alone cannot enforce this.
- Freeze a fresh unseen task cohort and independent grader before dispatch. Verify positive/negative grading controls. Regrading an existing artifact is not another independent execution or source of additional usage.
- Measure every planned slot, including failures, unknowns, complete end-to-end timing and costs when claiming efficiency. Compare paired outcomes with predeclared quality/safety margins; small or incomplete samples cannot substantiate superiority.
- Record the human decision and limitations: retain the current workflow, revise an explicit hypothesis, or conduct another experiment. Do not automatically promote memory, merge code or claim benchmark superiority.

Use the verified local capabilities when helpful; the evidence for general comparative superiority remains insufficient.
