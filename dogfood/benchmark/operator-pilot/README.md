# Three paired development tasks with actual models

**No improvement was demonstrated.** Six new GPT‑6.2 Astra workers at the same Ultra reasoning effort attempted three small Go tasks. Plain instructions and the same instructions plus Attractor's sealed assignment brief both passed 3/3 on the corrected grader. This is an operator-mediated smoke pilot of the brief, not a benchmark of Pi, OMP, Codex app-server, model providers or the full Attractor protocol.

| Task | Plain / brief corrected result | Dispatch to operator acknowledgment (s), plain / brief |
| --- | --- | --- |
| Clip, union and coalesce integer time windows | pass / pass | 21 / 29 |
| Look up escaped paths in decoded JSON | pass / pass | 26 / 32 |
| Cursor-paginate deduplicated composite keys | pass / pass | 36 / 28 |

**Design.** Before dispatch we fixed the [protocol](protocol.txt.b64), same toolchain and initial commit per pair, task and hidden-test hashes, one submission, no rescue, and a 600-second cutoff per worker. Order within pairs was plain-first, brief-first, plain-first. All six agents were requested with empty conversation history; separation from the other arms and the operator grader was procedural, not an identity attestation, hostile-code sandbox or OS-level isolation. Each brief worker invoked the real `attractor brief` command. It repeated the contract, not implementation hints. No prior solutions or outcomes were supplied to later agents. Each arm returned a distinct immutable commit. Corrections requested: zero. Setups/approval latency and coarse operator receipt timing are included in or affect the displayed intervals. These are not direct agent runtime, end-to-end grading time, or a valid speed comparison. Tokens, subscription allocation and total cost (all workers, operator, reviewers and graders) were unavailable. The large administrative token ceiling in the v1 format was **not enforced or measured**; this study was matched on wall-clock deadline, not a verified token budget.

**Failures preserved.** The primary [plan](plan.json) was sealed before task dispatch. The grading process set TMPDIR to its fresh module's root. Go ignored go.mod and did not run any submitted solution's tests: all six primary observations are infrastructure failures/unknown, not six failed solutions. On the corrected wrapper we moved TMPDIR to a child. The [secondary plan](plan-fixed.json) was sealed **after some submissions, before any candidate grading or test outcome was known**. We did not substitute candidates, tasks, tests, or timings. Every starter failed inside the test with its intended panic; three separately constructed positive references passed. No worker retried. The repaired run was deliberately retrospective and does not overwrite the primary result. Both-pass 3, discordant 0; too few tasks for a meaningful performance claim, and no bootstrap interval. Avoid a percentage gain claim, including from the 83 vs 89 seconds summed here.

**Reproduction.** On Linux with Git, jq, sha256sum, base64, and mise Go 1.27.5, from the repo root:

    mise exec -- go build -o /tmp/attractor-pilot ./cmd/attractor
    mise exec -- bash dogfood/benchmark/operator-pilot/replay.sh /tmp/attractor-pilot

The script checks the public evidence projections, recomputes both aggregate reports, restores exact submissions and independently executes all 12 negative/positive/submission checks. It does not run a model, invoke a paid API or reproduce the original session timing. The raw operator wrappers were local; the archived contracts contain their hashes. Published grade artifacts are minimized projections linked to original local artifact hashes; they are **not signed attestations**. Raw agent conversations and machine-specific compiler diagnostics are not distributed. The three disjoint tasks are now public; they must not be reused as secret holdouts to prove a future memory or role optimization.
