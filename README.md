# Attractor

**A Git-native experiment harness for AI agents: explore different approaches, find recurring failures, and test targeted interventions.**

Running more agents is easy. Learning from their failures is harder. Attractor treats each strategy as a *worldline*, evaluates its committed result against the same predeclared contract, and preserves evidence across retries. Shared, versioned domain concepts turn recurring observations into testable hypotheses rather than new prompt instructions.

The worldline and attractor terminology is inspired by **Steins;Gate**. This is an independent, unofficial software project, not affiliated with the creators or rights holders of that work.

## Quickstart

Attractor is a Go CLI with no third-party Go dependencies. The module requires Go 1.27.5. [mise](https://mise.jdx.dev/) pins the same exact toolchain for local development and CI. The demo and verification use Bash, jq, GNU realpath, make, and a C compiler for Go's race detector.

```sh
git clone https://github.com/mktbsh/attractor.git
cd attractor
mise trust
mise install
mise run verify
```

No API key or paid model is needed. The [demo](examples/routing/demo.sh) creates its own temporary Git repository. Two deterministic local workers change cache and retry settings on separate branches, leaving the declared health-route status at 404. Attractor finds a recurring failure, seals a follow-up plan, and compares a one-file intervention that sets the status to 200. The original checkout is untouched.

Expected result (abridged):

```text
cache: failed
retry: failed
attractor candidate: health-convergence (cache, retry)
route: eligible-for-human-review
route vs cache: recovered
```

The CLI produces machine-readable JSON; the lines above summarize the actual demo output. The demo examines **committed configuration values**, not a running HTTP service. It verifies a complete harness workflow using deterministic workers, not an LLM benchmark.

## How it works

| Stage | Command | Purpose |
| --- | --- | --- |
| 1. Freeze the contract | `seal` | Bind the baseline Git SHA, task, distinct strategies, checks, and versioned concepts into a content-addressed plan. |
| 2. Explore | `brief`, `fork`, `dispatch` | Supply a structured brief and separate detached Git worktrees; optionally invoke a trusted local agent adapter. |
| 3. Observe | `run` | Apply the same evaluator to every candidate commit; save an immutable-by-convention receipt with pass/fail/unknown outcomes. |
| 4. Intervene | `extend` | After observing a failure, add one intervention while preserving the previous contract and control commits. |
| 5. Reproduce | `replay` | Reevaluate the recorded Git objects and compare the full result and any preceding receipt chain by SHA-256. |
| 6. Evolve the language | `propose` | Produce a versioned concept-change proposal tied to reproducible evidence for human review. |

A recurring failure is an **attractor candidate**, not proof of a shared cause. The evaluator excludes unchanged baselines, duplicate trees and overlapping post-baseline Git commit histories from corroboration. It cannot detect hidden information sharing or establish statistical independence.

## Use it in another repository

Build the CLI:

```sh
mise exec -- go build -o attractor ./cmd/attractor
./attractor help
```

For a complete runnable workflow, see [the demo script](examples/routing/demo.sh). In an experiment of your own, set `REPO` to a trusted local Git repository and create a `plan.json` containing its full baseline commit SHA, task, strategies, checks and concepts. Here is an example of a concept and its executable check, taken from the demo's plan structure:

```json
{
  "checks": [
    {
      "id": "health",
      "path": "routes.json",
      "pointer": "/routes/~1live/status",
      "equals": 200
    }
  ],
  "concepts": [
    {
      "id": "health-convergence",
      "version": 1,
      "definition": "Different strategies leave the same health-contract failure.",
      "check": "health",
      "min_strategies": 2,
      "refutation": "A passing strategy refutes inevitability."
    }
  ]
}
```

This is a plan excerpt, not a complete plan file. See the demo for all fields and shell variables.

```sh
# For a plan with cache and retry slots, from the Attractor checkout:
BASE_SHA=$(git -C "$REPO" rev-parse HEAD)
SEALED_PLAN=$(./attractor seal -plan plan.json -out ../records | jq -er .plan)
./attractor brief -plan "$SEALED_PLAN" -strategy cache
./attractor fork -repo "$REPO" -base "$BASE_SHA" -out ../lines cache retry

# Give each worker its own worktree. Have it commit its result.
# Write a JSON map from planned strategy IDs to their full commit SHAs.
RECEIPT=$(./attractor run -repo "$REPO" -plan "$SEALED_PLAN" \
  -bindings bindings.json -evidence ../records | jq -er .receipt)
./attractor replay -repo "$REPO" -receipt "$RECEIPT"
```

For an uncompleted slot, explicitly bind `unavailable:no-commit`, `unavailable:timeout`, or `unavailable:worker-error`. These are operator-reported reasons, not independently verified events. Unknown results stay in the planned cohort and do not vote as failures. A new plan may always be sealed; publish or retain the reviewed plan digest out of band if you must detect substitutions.

### Agent adapters

Attractor is model-provider-neutral. Give an existing agent its brief manually, or explicitly authorize a local trusted executable:

```sh
./attractor dispatch -repo "$REPO" -plan "$SEALED_PLAN" -strategy cache \
  -out ../cache-run -adapter /absolute/path/to/my-adapter -allow-agent
```

The adapter receives a JSON brief via stdin, runs in its assigned worktree, and must commit its result before exiting. The harness checks the commit's lineage and rejects a dirty worktree, then emits a strategy-to-SHA JSON binding. For a sealed follow-up plan, also supply `-control-commit` with its fixed control SHA. Dispatch does not include an LLM client, model credentials, or a parallel scheduler. Live model adapters have not been tested.

## Executable evaluation (v2 contract)

The original Git-JSON evaluator remains the default and old plans/receipts remain readable. For real tests, E2E assertions, formal verification or benchmark thresholds, add an optional `external` object to the plan. This pins the reviewer's **executable file**, not a candidate command:

```json
{
  "external": {
    "checker_sha256": "<sha256 of the operator-owned executable>",
    "mode": "trusted-local",
    "environment": "reviewed-toolchain-image-or-version",
    "timeout_seconds": 30
  }
}
```

The checker is a trusted executable authored, reviewed and stored outside candidate worktrees. The same checked executable bytes are copied to a fresh private process directory for every check. The plan cannot specify a shell or executable pathname. Explicitly supply its absolute path and an execution authorization for every command that will rerun evidence:

```sh
attractor run -repo "$REPO" -plan "$SEALED_PLAN" -bindings bindings.json \
  -evidence ../records -checker /absolute/checker -allow-evaluator
attractor replay -repo "$REPO" -receipt "$RECEIPT" \
  -checker /absolute/checker -allow-evaluator
```

The harness passes the checker a fresh snapshot directory as its sole argv argument, and a JSON request on stdin: `{"protocol":1,"commit":"...","check":{"id":"unit","path":"...","pointer":"","equals":true}}`. The directory is materialized from immutable Git blobs (not the candidate's working tree), without Git metadata, symlinks or submodules. It is bounded to 2,048 files, 1 MiB per blob and 32 MiB total. The checker owns the meaning of the check path and pointer in this mode. Use a stable check ID to select a **reviewer-owned** test/metric, not a candidate-written success flag. The checker must emit exactly one JSON response:

```json
{"value":false,"signal":"address-mismatch","facts":[{"id":"shared-default-port","value":"8080"}]}
```

The harness compares `value` against the sealed expectation and hashes its normalized JSON; the checker may instead explicitly return `{"unknown":true,"signal":"tool-unavailable"}`. Use stable identifiers and normalized fact values. Failures are not assumed just because a process crashes: invalid output, timeouts, missing input and evaluator exit errors become unknown. Each stream is limited to 1 MiB retained output. The evaluator timeout is 1–60 seconds; the complete CLI invocation has a two-minute deadline. The snapshot and copied executable are private temporary artifacts. Avoid placing personal information in facts or expectations (they enter receipts).

A pin verifies the checker file only; the operator must independently pin or review interpreters, dependencies, the host toolchain, launcher and configuration. `environment` is a claimed identity string, not independent attestation. **Trusted-local executes native code on the host and is not a sandbox.** Use only trusted candidate code in this mode. For untrusted candidates select `external-isolation` with `launcher_sha256`, supply the reviewed launcher via `-launcher /absolute/launcher`, and configure real OS/container isolation outside Attractor. The pinned launcher is invoked with checker and candidate-snapshot absolute paths as its two arguments and must forward stdin/stdout. It is responsible for read-only checker mounts, no host credential or network exposure, resource limits, and runtime/exit semantics. A missing or failed launcher never falls back to local execution. This interface does not attest that the supplied launcher provides isolation. No native isolation launcher has been verified in the development VM.

Exact replay (including `extend`, `propose`, and follow-up `dispatch`) reruns external checks and verifies normalized result/history. Nondeterministic benchmark numbers or environment drift may fail exact replay; use a stable threshold result if appropriate, or treat that difference as evidence. No automatic retries or promotion. Unlike the v1 demo, the new trusted fixture runs a real independently written Go unit test:

```sh
mise run executable-demo
```

Both alternative implementations fail a port assertion; the checker reports matching default-port facts. A follow-up changes only the constant and the same test recovers. The common-constraint intersection covers only counted matching-failure branches with nonoverlapping post-base Git history. It is a hypothesis generator, not proof of causality; record a falsification criterion and observe the fixed-control intervention before acting.

## Provider CLI integration

A local adapter remains supported through `dispatch`. The optional `provider` subcommand builds fixed CLI argument vectors for Codex and Claude Code, starts from the same sealed brief in a new worktree and leaves edits **uncommitted for review**. It does not launch either tool unless you opt in each time. A provider may spend money:

```sh
attractor provider -repo "$REPO" -plan "$SEALED_PLAN" -strategy cache \
  -provider codex -binary /absolute/path/to/codex -out ../codex-run \
  -timeout-seconds 60 -allow-provider
attractor provider -repo "$REPO" -plan "$SEALED_PLAN" -strategy retry \
  -provider claude -binary /absolute/path/to/claude -out ../claude-run \
  -max-turns 3 -budget-usd 0.5 -timeout-seconds 60 -allow-provider
```

Codex uses workspace-write, noninteractive approval refusal and an ephemeral invocation. Claude Code v2.1.248+ uses restricted mode, dontAsk, denies MCP tools, restricts the built-in tools to file reading/editing, limits turns and requests its provider-side estimated dollar cap. Codex does not supply a hard financial cap through this adapter; configure account/provider caps separately. Claude's estimate can differ from the actual bill and can overshoot. Provider credentials are restricted to the matching client variables and are not recorded in receipts. Client configuration files (including managed settings), hooks, project tools and process restrictions still require **operator-supplied external isolation** for adversarial use; a worktree does not establish an OS sandbox.

Review the actual diff, commit approved files with your Git identity, and supply its SHA via the normal bindings map. A successful provider process is reported as pending-human-commit, not as a candidate pass. Live authenticated provider sessions were **not called** by these tests. Fake local CLI executables verify arguments, explicit opt-in and worktree handling. The development experiment instead dispatched real Astra workers using generated briefs and manual commit bindings.

Official CLI references: [Codex](https://developers.openai.com/codex/cli/reference/) and [Claude Code](https://code.claude.com/docs/en/cli-reference).

## Evaluation and evidence

- **Fixed evaluator:** v1 reads regular JSON files straight from Git objects and compares JSON Pointer values to expectations. Missing files/values and invalid JSON fail; unavailable objects or invalid lineage produce unknown. Duplicate JSON keys are rejected. Numbers are compared lexically (`1` is not `1.0`). Candidate-generated code and tests are not executed. A candidate writing "tests passed" into JSON is not independent test evidence.
- **Executable concepts:** each concept identifies a check and a minimum number of nondependent matching failures. Definitions and refutations are shared human/agent descriptions, not automatically proved propositions. Corroboration excludes overlapping histories conservatively in plan order; it need not find the largest independent set.
- **Intervention:** the treatment commit must descend from its control and change only one declared file in the resulting tree. This compares check outcomes, not causal proof or minimum edit size. A follow-up plan includes the previous bindings and reconstructs all prior receipts; a mismatched hash or control substitution is rejected. A matching hash does not prove when or by whom the experiment was run.
- **Evidence:** receipts record the plan, commit/tree IDs, checks, observed blob digests and comparisons. The same result has the same receipt name. Replaying requires the relevant Git objects; preserve them through refs or backups. Avoid changing evaluator semantics without a version change.
- **Human review:** `run` exit code 0 means evidence was saved, not that a candidate succeeded. `replay` exit code 0 means evidence matches, including any failures. `propose` outputs a pending concept revision. Attractor does not merge, deploy or automatically adopt proposals.

## Trust boundaries

**A Git worktree is not a security sandbox.** Only use trusted repositories and adapters. Worktrees share Git metadata and configuration. Run untrusted code or workers in an external isolation environment with separate credentials and network/access controls.

The CLI requires explicit `-allow-agent` for adapter execution. It sets a 60-second adapter timeout and a two-minute overall deadline; this is not a hard CPU, memory, network or descendant-process limit. Configure provider credentials, permissions, budgets and any paid usage outside Attractor. It does not enforce token/cost budgets or provide live-model performance measurements.

Keep reviewed plans and receipts outside untrusted worktrees, and store copies independently. They contain the task, expected values and other operator-supplied text; avoid embedding secrets in them. Content addresses detect inconsistent content, not identity, provenance timing or malicious re-creation. Review production quality, safety, spending and deployment separately.

## Experiment Kernel and Evidence DAG

The separate `experiment` namespace is an opt-in typed experimental protocol. Existing `seal/run/replay/extend` commands and v1/v2 receipts retain their historical semantics. The new commands separate evaluating from reading past observations.

```sh
mise run experiment-demo
```

[The demo](examples/experiment/demo.sh) runs two fixed-control worlds with four arms each and two checks. Its synthetic port fixture tests a single manipulated file and a reviewed checker, not an external model. The CLI produces the following pattern:

| Arm | Fixed contract |
| --- | --- |
| baseline | a previously selected immutable world commit, with variable value equal to the frozen `from` blob hash |
| treatment | descendant of that baseline differing only in `control_path`, with the exact `to` blob hash |
| sham | descendant of the same baseline differing only in a separate `sham_path`; variable remains `from` |
| revert | descendant of the valid treatment whose final Git tree equals its baseline |

The observed outcome check is required. The hypothesis predicts baseline fail, treatment pass, sham fail, revert fail. **Supported** requires that complete pattern in every world. Known contradictory measurements with an observed baseline refute it; missing/unknown baseline is inconclusive. Missing, wrong-lineage or unverified nonbaseline intervention arms remain in the roster and are unknown, never failures. This supports or refutes a predeclared empirical pattern; it is not a statistical or general causal proof. Worlds must have distinct baseline trees and nonoverlapping post-base Git commit histories; unavailable baseline objects/history reject the whole cohort before evaluation because independence cannot be established. Trial histories beyond the fixed baselines are not asserted disjoint. Treatment must preserve the manipulated file's regular-file executable mode. Hidden copying, common dependencies and shared runtime are not ruled out by Git ancestry.

A complete contract (see demo for concrete JSON) includes task, full baseline SHA, external checker SHA-256, reviewed environment digest, optional isolation launcher digest, per-check timeout and total invocation budget, boolean checks with required/supplemental status, planned worlds with fixed commits, and hypothesis descriptors. The variable is identified separately from its outcome-check ID. The hypothesis freezes exact `from` / `to` blob SHA-256 values, intervention and sham file paths, claim and textual refutation. The enforced falsification rule is the four-arm pattern above, not a natural-language theorem. Every required check must pass to produce a human-review candidate; required unknown produces unknown, and optional unknown does not block a successful required result. Overall hypothesis support never authorizes promotion or means the complete task is successful.

```sh
attractor experiment seal -store records -contract contract.json
attractor experiment run -store records -id "$CONTRACT_ID" -repo "$REPO" \
  -bindings binding.json -checker /absolute/checker -allow-evaluator
attractor experiment verify -store records -id "$RESULT_ID"
attractor experiment replay -store records -id "$RESULT_ID"
attractor experiment reproduce -store records -id "$RESULT_ID" -repo "$REPO" \
  -checker /absolute/checker -allow-evaluator
```

Bindings are `{"trials":[{"world":"cache","arm":"treatment","commit":"<full SHA>"}]}`. Baseline commits are already in the contract; absent nonbaseline arms are explicitly retained as missing. The checker receives the same request protocol as executable evaluation; its check ID selects a reviewer-defined boolean observation. Invalid JSON, non-boolean values, timeout, crashes, missing inputs and unexpected manipulation proofs are unknown. The checker and launcher are pinned and invoked only with explicit permission. `environment_sha256` is an operator-provided digest of a reviewed environment manifest, not runtime attestation. Trusted-local is **not a sandbox** and must not run untrusted native code.

The local content-addressed graph stores typed contract → request → observations/execution → result nodes. Every request has an attempt ID; each observation stores its trial/arm, check ID, Git tree claim, manipulation-validity claim, execution-attempt status, normalized value digest and facts. Results link the exact request/observations and any prior result on reproduction. The original record is not rewritten. Preserve the trusted root digest independently; SHA-256 provides integrity relative to that root, not operator identity, timestamps or proof that the reported run really happened. This version does not cryptographically attest execution or preserve raw checker output; it does not provide a malicious-host or authenticated distributed trust boundary.

- **verify** reads only the graph and validates all transitive node hashes, types, assignments, budget, result relationships and normalized verdict consistency. It returns an integrity summary, not an execution result.
- **replay** performs the same no-exec validations and returns the stored assessment and four-arm verdict. No repository, checker or API is needed.
- **reproduce** verifies the saved result first and explicitly reruns the immutable cohort/checker via the same checker identity. It records a new attempt, new result and the number of differing normalized observations (including any missing or failed executions). It does not silently overwrite observations or force nondeterministic measurements to match.

Budgets are deliberately bounded (2–16 worlds, 1–16 checks, total potential checks <=112, 1–60 seconds per invocation, global CLI deadline two minutes). Counts are checker **attempts**; snapshot failures can occur before a process actually launches. There is no monetary/token accounting or OS resource attestation. Current store bounds are 1 MiB per node, 128 parents, 128 path depth, 2,048 reachable nodes and 64 MiB reachable graph bytes; oversized data/graphs fail closed. Reproduction ancestry validation is also bounded. Keep the store and its ancestors operator-controlled: an attacker with access to write new roots can forge a new consistent graph. `verify` does not re-read Git object contents or validate the truth of a stored manipulation claim. `reproduce` rechecks these against Git before invoking the checker.

**Measured on the deterministic fixture**: 16 checker launches during a complete run, zero additional launches for verify + replay, and 16 for explicit reproduction. The older v1 external evaluator (two worlds, one check on the same fixture) invoked the checker 2 times on run and 2 more times on replay. These are process counts, not matched-cohort performance or speedup benchmarks. Unknowns/refutations and graph tampering are also tested through the real CLI.

See [kernel dogfood](dogfood/kernel/README.md) for the actual two-Astra component development experiment, sealed through the pre-change Attractor CLI.

## Verification

```sh
mise run verify
```

Available tasks: `mise run test`, `mise run build`, `mise run demo`, `mise run executable-demo`, `mise run experiment-demo`, and `mise run verify`. The verification task checks formatting, runs Go tests with the race detector, runs `go vet`, builds the CLI, and exercises all three real CLI demos. It is also the CI entrypoint. Make remains available as a compatibility entrypoint for users who have already installed Go 1.27.5. Linux has been validated; coverage for other operating systems, live AI integrations and arbitrary untrusted project test runners remains future work.

## License

[MIT](LICENSE).
