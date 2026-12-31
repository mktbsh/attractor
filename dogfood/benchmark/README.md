# Building the paired benchmark with Attractor

Before implementing this change the operator sealed a CLI contract against `f1a70a51d2d158313368304e6cb0374c331f0dd2`: a two-task, two-repetition plan with **zero** observed rows must retain four unknown slots per arm, both cost-per-success values unreported, and paired success-rate bounds [-1,+1]. The saved checker verified the planned/unknown counts in both arms, the baseline cost field and both delta bounds; additional committed Go tests check both cost paths. The existing Go harness created two real worktrees and a strategy-specific brief. One operator carried out both branches; this is not evidence of independent agent actors.

| Checked worldline | Result of predeclared check |
| --- | --- |
| Unmodified main implementation plus control marker (`0ce81633c85e3cc78cf640cd288a2d2e0f18c222`) | Failed: no sealed benchmark command |
| Implemented CLI (`2962aea1ffb43191f3bcb1dfaadcc0645fba4bcf`) | Passed on the external checker |

Both candidate programs were rebuilt from immutable Git snapshots by the same pinned trusted-local checker. Original run 5.401 s; explicit replay 3.466 s and the same verdicts. These are two single VM wall-time observations with a shared Go cache, not speed measurements of Pi, an isolated security benchmark, a causal test, a success-rate gain, or an LLM comparison. Token usage and subscription cost were not available. No paid API or Harbor container was launched.

The [frozen plan and result](records) identify the exact local checker bytes (its toolchain paths were machine-specific). The original checkout and checker are not portable; for a reproducible portable CLI regression use `mise run benchmark-demo` and `go test ./internal/benchmark`. The records are reported observations; they are not portable proof-of-execution or a claim that a hash verifies operator identity.
