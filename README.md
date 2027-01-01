# Attractor

**A Git-native experiment harness for AI agents: explore different approaches, find recurring failures, and test targeted interventions.**

Running more agents is easy. Learning from their failures is harder. Attractor treats each strategy as a *worldline*, evaluates its committed result against the same predeclared contract, and preserves evidence across retries. Shared, versioned domain concepts turn recurring observations into testable hypotheses rather than new prompt instructions.

The worldline and attractor terminology is inspired by **Steins;Gate**. This is an independent, unofficial software project, not affiliated with the creators or rights holders of that work.

**Developing in Pi?** After installation, type **Fix the empty-input bug** directly into interactive Pi. [Automatic workflow routing](docs/pi-everyday.md) guides the existing turn; the explicit worksheet is optional. The experiment kernel below is available when the work calls for independent evidence.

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

## Pi package

Install Attractor as a [Pi package](https://github.com/earendil-works/pi/blob/main/packages/coding-agent/docs/packages.md) without forking Pi. The Go harness remains independent of Pi or any model provider. The package is tested against `@earendil-works/pi-coding-agent@1.12.0` and Node 24.24.0; the pinned host dependency and lockfile under `pi/verify` are for testing only. There are no package runtime dependencies or installation scripts.

If you already have Pi and only want [everyday work briefs](docs/pi-everyday.md), review a revision of the package and install it directly; no Go binary or provider setup is required to prepare a brief. If needed, install the tested Pi host first with a compatible Node version.

```sh
npm install -g @earendil-works/pi-coding-agent@1.12.0
git clone https://github.com/mktbsh/attractor.git
cd attractor
# Review and check out a trusted revision before installing.
pi install "$PWD"
# Or install from git, pinned to the reviewed revision:
# pi install git:github.com/mktbsh/attractor@FULL_COMMIT_SHA
```

For strict evidence operations (including selecting a saved result), build the matching reviewed Go core separately from that revision and set the absolute executable path:

```sh
mise trust
mise install
mise exec -- go build -o "$PWD/bin/attractor" ./cmd/attractor
export ATTRACTOR_BINARY="$PWD/bin/attractor"
```

For a no-model trial, skip the global `pi install "$PWD"` step and use
the disposable first-run tutorial below instead. For normal use, restart Pi
after installation. The package declares an extension and skill at its repository root, and the command is available in any project where the operator has installed the package. An explicit `ATTRACTOR_BINARY` avoids accidentally running a project-local or PATH-shadowed binary. This path, the local Git environment and the evidence directory must be operator-controlled; Pi extensions are not a security sandbox.

### First run without a model or a project

After building the Go CLI and installing the pinned Pi executable, try a
complete short tutorial without configuring a provider or touching an existing
Pi profile or project:

```sh
mise exec -- node pi/first-run.mjs "$PWD/bin/attractor" "$(command -v pi)"
```

The script installs the actual reviewed local Pi package into a **new
disposable profile**, creates its own temporary Git repository, prepares the
four input files (experiment contract, role plan, reviewed Navigator
submission, selected submission list) and executes the real Pi slash
commands through RPC. The typed unfinished draft is explicitly rejected,
then a deterministic operator-authored frame is recorded. It prints the exact
commands, displayed digests and selected results, advances to stage 2
(Theorist/Foresight), verifies the saved close and cleans up all temporary
files and evidence. No model, evaluator, credential or background process is
requested. The example intentionally stops before actual development; it
does not demonstrate AI autonomy, approved memory or a successful artifact
evaluation.

Expected final summary includes `navigator_submission: "recorded"`,
`next_stage: 2`, `model_calls: 0` and `evaluator_calls: 0`.
Both core and Pi paths must be absolute, trusted executables; this tutorial
uses Pi 1.12.0 on the supported Linux/Node toolchain. To use the same
workflow in your own project, retain an operator-owned evidence directory
and supply reviewed task, Git base, experiment and role contracts as below.
Do not treat the tutorial's synthetic claims as real project instructions.

If you have not installed Pi globally, the exact locked verification host is
also sufficient:

```sh
mise exec -- npm ci --prefix pi/verify --include=dev --ignore-scripts --no-audit --no-fund
mise exec -- node pi/first-run.mjs "$PWD/bin/attractor" "$PWD/pi/verify/node_modules/.bin/pi"
```

### Human-operated entry point

In interactive Pi, type:

```text
/attractor help
/attractor status
/attractor seal-experiment --store /private/attractor-records --input contract.json
/attractor new --store /private/attractor-records --input role-plan.json
/attractor open --store /private/attractor-records --id PLAN_DIGEST
/attractor view --store /private/attractor-records --id OPEN_DIGEST --role navigator --out navigator-view.json
/attractor draft --store /private/attractor-records --id VIEW_DIGEST --out navigator-submission.json
# Explicitly edit the draft before submitting.
/attractor submit --store /private/attractor-records --id OPEN_DIGEST --input navigator-submission.json
/attractor close --store /private/attractor-records --id OPEN_DIGEST --input submissions.json
/attractor inspect --store /private/attractor-records --id CLOSE_DIGEST --out report.json
```

Replace the digest placeholders with the exact returned IDs, and use reviewed typed JSON files (see the [role example](examples/roles/demo.sh) for the complete frozen contract, plan and submission shapes). `new` seals a role plan against an already sealed experiment, not an invented experiment or a model-generated plan. Repeat open/view/submit/close from the preceding selected close to operate the next stage. To reduce repetitive commands, use `/attractor advance --store STORE --id OPEN_DIGEST --input submissions.json`, which returns the exact close and the next open (no next-open digest displayed at the final stage). `/attractor progress --store STORE --id SELECTED_ROOT` reports the verified plan/open/close stage and role names without reading or writing a mutable current pointer. Advance requires an explicit submission list; it never scans for submissions or chooses one automatically. `draft` takes the exact *View digest* displayed by Pi when exporting a view (or the `.view` field in the saved JSON; not the file's SHA-256 checksum or stage open), validates it against its parent, and emits only a typed JSON template to a new private file. Frozen assignment fields and, when available, the review target commit are copied. State is deliberately `draft` (invalid for submit); reads and usage are null, claims, judgments and evidence are blank. Change state and complete actual fields explicitly; an unknown read declaration cannot qualify as uncontaminated, and missing required fields are rejected. This is not identity, cost, or read attestation. The source repository is Pi's current project directory. Relative paths resolve against that directory; single or double quotes may surround a whole path with spaces.

Read actual selected evidence, without launching an evaluator:

```text
/attractor observation --store /private/attractor-records --id REVIEW_OPEN --result EXPERIMENT_RESULT --out verifier-observation.json
/attractor verify --store /private/attractor-records --id EXPERIMENT_RESULT
/attractor replay --store /private/attractor-records --id EXPERIMENT_RESULT --out experiment-report.json
/attractor trajectory --store /private/attractor-records --id TRAJECTORY --out trajectory.json
/attractor concept --store /private/attractor-records --id APPROVAL --out concept.json
/attractor propose-memory --store /private/attractor-records --input memory-proposal.json
/attractor memory --store /private/attractor-records --id APPROVAL --out memory.json
/attractor worker-inspect --store /private/attractor-records --id WORKER_RECEIPT
/attractor worker-batch-inspect --store /private/attractor-records --id BATCH_RESULT
/attractor worker-builder-inspect --store /private/attractor-records --id BUILDER_RECEIPT
/attractor artifact-inspect --store /private/attractor-records --id ARTIFACT_RESULT
/attractor worker-draft --store /private/attractor-records --id WORKER_RECEIPT --out reviewed-candidate-draft.json
/attractor worldline-replay --receipt receipt.json --out worldline-report.json
```

Legacy worldline replay reads committed Git values or refuses when a legacy external evaluator would need authorization. Role/experiment replay and inspection reconstruct saved claims, not fresh measurements. For actual checker execution, worktree creation, capsule grants, trusted-local role worker execution, human memory/concept approval, or potentially billed provider dispatch, use the existing explicit Go CLI in a terminal. The Pi package intentionally provides no such slash command, LLM-callable execution tool, arbitrary shell forwarding, or automatic agent spawning. For matched ordinary TUI turns the auto router projects one fixed advisory recipe section onto provider requests for that user message. It does not save the recipe in the session transcript, inject it into later queued user messages, or copy user or repository text into it.

The skill describes the manual workflow. Loading the package registers the command and local TUI routing hooks and discovers the skill; it does not create files, inspect a repo, launch a process, send messages, request credentials, or call a model on its own. Strict evidence slash invocations run only mapped core commands with fixed argv, a bounded deadline/output and allowlisted environment. It emits compact notifications containing identifiers and status, not raw claims; raw projections must be exported to an explicit new file (exclusive creation, mode 0600 on Unix). Do not distribute the evidence store, unrelated role records, or unreviewed exports. The configured Pi session may already have other capabilities, so this extension does not prove independent identities or context isolation and cannot prevent an operator/other extension/model from reading data via separately granted access.

### Verification

```sh
mise run pi-verify
```

This uses the pinned host package and real Pi RPC in a fresh local profile, without API credentials, context files, MCP servers, tools or session persistence. It tests local install and pinned git-source installation via a fixture URL mapped to a local committed repo, extension and skill discovery, explicit slash operations against the actual Go CLI, output permission/no overwrite, evidence verification and exact replay. The smoke also runs a deterministic pinned text-worker fixture which starts a second fresh offline Pi RPC process, exercises its registered command, and returns private candidate bytes without model/tool events or submission. The slash surface refuses worker/batch execution, exposes receipt and batch metadata and can explicitly export a typed, still-unsubmitted worker draft to a new private file. Every RPC slash response must be `handled` with no model or tool events; the unit suite separately checks bounded subprocesses, parsers, environment filtering and file safety. The everyday non-destructive RPC handoff additionally verifies exactly one loopback-only Pi response after explicit operator submission. Live model dispatch, paid API calls and an independently enforced OS sandbox are not tested or provided.

## Compare harnesses

Freeze a paired task cohort before running agents, import independently graded trial observations, and compare success, effort, and cost without dropping failures or missing trials. `mise run benchmark-demo` runs the offline accounting fixture. See the [paired benchmark guide](examples/benchmark/README.md) for the CLI, supported Harbor v1 subset, isolation assumptions and held-out memory protocol.

For an end-to-end operating sequence, actual measured fixtures, and limits on comparative adoption, see the [operator runbook](docs/operating-loop.md).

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

## Execution Capsule, Worldline Trajectory, Concept Registry

These independent opt-in commands extend the experiment DAG; prior commands and receipts are unchanged.

```sh
mise run capsule-demo
```

This runs a real trusted native capsule, then uses actual experiment result receipts to analyze temporal checkpoints and propose, approve and assess versioned concepts. It also covers refused execution, digest substitution, wrong checkpoint order, and an unapproved concept. The fixture uses local executables and no model API.

### Execution Capsule

A `capsule` spec seals a task, full Git commit, reviewer-owned program executable SHA-256, **prlimit-compatible runtime/launcher SHA-256**, a literal program argument list, explicitly reviewed dependency file hashes and resource limits. See [the real CLI fixture](examples/capsule/demo.sh) for a complete spec. It is a separate worker/checker execution mechanism and does not transparently replace the earlier provider/experiment runners. It invokes the pinned launcher with fixed util-linux `prlimit` arguments and the pinned program with the committed snapshot, new scratch directory, and pinned dependency directory as positional arguments.

```sh
attractor capsule seal -store records -spec capsule.json
attractor capsule grant -store records -id "$CAPSULE" -operator local-reviewer -allow
attractor capsule run -store records -id "$GRANT" -repo "$REPO" \
  -program /absolute/reviewed-program -runtime /usr/bin/prlimit \
  -dependencies /absolute/reviewed-dependencies -allow
attractor capsule inspect -store records -id "$CAPSULE_RECEIPT"
```

**Only the explicit `trusted-local` native mode is implemented.** The operator must review the exact launcher as a compatible, trustworthy prlimit executable before granting. A launcher hash is identity, not proof that it applied its arguments. The program receives a fresh regular-file Git snapshot (maximum 2,048 files / 32 MiB), no original worktree or Git metadata in the designated inputs, and pinned dependency bytes (32 files, 1 MiB per file, 8 MiB total). Runtime and program binaries are limited to 32 MiB each. The approved capability labels are `trusted-native`, `snapshot-read`, `scratch-write`; these describe consent and designated inputs, **not confined filesystem permissions**. The process environment is stripped to fixed PATH/HOME/TMPDIR/locale. The real prlimit fixture observes CPU, address-space, file-size and open-file limits; resource ceilings are per-process, not aggregate quotas. Time limits and bounded output cancel the process group on Linux. Programs must not detach/background descendants or use additional credentials/services. This is not hard confinement: native code can access other host paths and network, shell interpreters, dynamic libraries and kernel remain trusted. There is no untrusted fallback. `untrusted` fails before grant and before execution; the development VM could not establish the required Linux namespace isolation (netlink EPERM). The reviewed runner is Linux-only.

A grant records the exact capsule digest and explicitly authorized capability set plus operator label. Each run again needs `-allow`. The label/flag does not authenticate human identity or prevent reuse of a copied granted digest. The resulting immutable receipt records commit/tree, attempt nonce, exit status, bounded output digest/length, timestamps and isolation mode. Raw output is not published. `completed` only means the process returned zero; it is not a check verdict or acceptance. Inspect reads the DAG and validates typed relationships without running commands. External trust/approval and execution environment attestation remain future work.

### Worldline Trajectory

```sh
attractor trajectory analyze -store records -repo "$REPO" -input trajectory.json
attractor trajectory inspect -store records -id "$TRAJECTORY_RECORD"
```

Each track has the ID of one assigned world and the complete sealed roster must be retained, with an explicitly aligned list of named baseline/intermediate/terminal checkpoint slots. The first measured slot must match the world's fixed baseline arm and commit (or explicitly remain unknown). Each measured point points to an existing verified experiment result and its exact world/arm/commit; it does **not** accept a self-declared pass/fail. The selected `fact` is a check ID and must derive from the same frozen experiment contract across measured slots. The analyzer checks both strict Git ancestry within each track and nonoverlap of observed post-base histories across tracks. Missing observation slots are unknown, not fail/pass. Supply a common named grid; pad unavailable points with empty result/world/arm and an empty or known commit. The report stores the input, derived points and computation under an immutable evidence root; inspect reconstructs derived observations from the saved result DAG (no Git/executable calls, not independent attestation of the original Git history check).

Episodes label inherited failure (and its duration), emergent failure immediately following pass, recovery, and separated unknown gaps. A repeated failure from a common baseline alone is **not convergence after divergence**; observed pass/fail divergence at a comparable checkpoint followed by all failing is required. These labels describe observed ordered snapshots, not unobserved history or causal proof. A trajectory record does not independently certify the authority of its originating receipt.

### Executable concepts

The registry stores immutable `concept-proposal` → explicit `concept-approval` evidence nodes. A versioned concept has a bounded AST of `eq`, `and`, `or`, `not` predicates and separate applicability, support and refutation conditions. Missing observed facts are unknown (three-valued logic); invalid or conflicting evidence does not become a positive conclusion. Proposals reference a typed verified experiment result; the CLI requires scope `contract:<exact contract digest>`, avoiding cross-experiment reinterpretation. The registry enforces that same evidence scope on proposal, approval and resolution; the pure predicate evaluator can also be used outside the registry.

```sh
attractor concept propose -store records -input proposal.json
attractor concept approve -store records -id "$PROPOSAL" -operator local-reviewer -allow
attractor concept resolve -store records -id "$APPROVAL"
attractor concept assess -store records -id "$APPROVAL" -result "$EXPERIMENT_RESULT" \
  -world cache -arm treatment
```

The CLI obtains the AST-relevant facts from the chosen measured trial (unknown check omitted; conflicting equal-ID facts omitted rather than forcing a value). `check-<id>` is reserved for measured check status. Facts from arbitrary user JSON do not enter this assessment command. A concept can be supported, refuted, conflicting, inconclusive, or not-applicable. A pending proposal cannot resolve as active. Approval is a recorded operator decision, not proof of identity or scientific truth, and does not automatically adopt a change. An active version is selected by its approval digest, not by a mutable global latest pointer. The next version references the preceding approval; old approvals and old result semantics remain unchanged.

### Development experiment and scope

[Dogfood](dogfood/capsule/README.md) preserves actual component briefs and scoped operator observations. The real integration fixture exercises capsule limits and trust boundaries, trajectory recovery/relapse, ordering rejection, concept approval refusal, v1/v2 semantic persistence. Pure trajectory tests separately cover convergence after divergence and unknown gaps. Live provider connections, costs, authenticated human identities, enforceable isolation for untrusted code, and automatic agent scheduling have **not** been implemented or certified by this slice.

## Private exact-root evidence transfer

Never copy the entire evidence directory merely to inspect one result. Select a single known root explicitly, then move only its content-addressed ancestor closure to a **new private file**, and restore it into a **new private store**. The recipient should obtain the expected root out of band rather than trust a root declared by the pack.

```sh
attractor evidence export -store records -id "$ROOT" -out new-private-evidence.jsonl
attractor evidence verify-pack -pack new-private-evidence.jsonl -id "$ROOT"
attractor evidence restore -pack new-private-evidence.jsonl -id "$ROOT" -out new-private-store
# Also verify the restored typed workflow, when ROOT is an exact role close:
attractor role inspect -store new-private-store -id "$ROOT"
```

A pack is a deterministic canonical JSON Lines file: one schema-1 manifest (root digest, node count, canonical node byte count), followed by the exact parent-first order of `id` and canonical node bytes, with a final newline. It uses the same 2,048-node, 64 MiB graph and 1 MiB node limits as the store, plus bounded per-line/envelope overhead. The current implementation buffers the bounded pack and decoded nodes in memory; it is not a constant-memory streaming archive. Verification rejects malformed, noncanonical, duplicate, missing, out-of-order or unrelated objects, bad digests, graph bounds, mismatching expected root and appended data. It verifies the graph, not the semantics of each claim: follow with explicit typed role/experiment replay. No command launches a checker, provider, agent or Git import. Reports show only the selected root, counts, pack digest, bytes, and integrity status.

The exporter reads only explicitly reachable verified objects; it never enumerates the source store. Its final publication is an exclusive hard link of a completely written and synced private temporary file (requires local hard-link support), refusing preexisting destination names, including symlinks and directories. The source store remains unchanged; destination must be outside it. Restore checks the whole pack before creating a new directory and writes only fixed digest filenames, parent-first and root last, with exclusive creation. It checks the final exact file set and each byte. Unix modes are 0600 for files and 0700 for the new directory; use an operator-controlled private destination parent (including ancestors). Path aliases to the source store and selected output/input symlinks are not accepted as destinations/files. For pack operations all literal parent-traversal components (`..`) are rejected before path normalization; file paths must also not end with a separator or a final dot. Explicit verification and restore honor cancellation during bounded reads and per-node checks and return no successful verification on cancellation. No preexisting store can be merged, updated, or overwritten. An interrupted restore or filesystem failure may leave an incomplete **new** directory; the command returns no success. Inspect it locally, remove it if it is yours, and retry with a new destination; never select the root on failure. A highly restrictive umask that prevents opening the new directory may require retrying with normal private umask 077. This is not a defense against a hostile local operating-system account or arbitrary concurrent mutation of trusted directories; Windows confidentiality requires the operator's private ACLs, not POSIX mode bits.

**Private, not sanitized or encrypted.** The exact selected ancestors may contain raw worker text, approved memory, source artifact bundles, personal information or secrets. Reduced scope is not permission to distribute the pack. Only transfer to an explicitly authorized recipient through an appropriate protected channel; never give a worker the whole graph in place of its narrow role projection. This is a terminal-only operation, not a Pi slash command, and performs no upload, external communication, promotion or approval. No authentication of authorship, time order, observed execution, or factual claims is implied by a successful digest check.

The [measured exact-closure fixture](dogfood/evidence-pack/README.md) uses a real archived role-close DAG with multiple alternative outcomes. Copying all 75 objects (52,165 canonical bytes) versus the actual portable pack (21,672 bytes; 26 restored objects and 19,423 canonical bytes) produces the exact same selected replay. Unrelated records and canaries are excluded. This measures transfer and restored bytes for that fixture, not general compression, runtime speed or privacy guarantees.

## Role Protocol and Approved Memory

A provider-neutral protocol separates framing, conjecture, implementation, observation and challenge. Each plan seals one existing Experiment Kernel contract (including its base, evaluator identity, required checks and experiment budget), explicit knowledge snapshot and six distinct role/principal/context labels with declared call, token and time budgets. The operator creates fresh contexts and supplies only role-specific projections.

| Stage | Role | Output | Disclosed prior work |
| --- | --- | --- | --- |
| 1 | Navigator | Frame | Selected approved memory |
| 2 | Theorist | Falsifiable hypothesis | Frame and selected memory |
| 2 | Foresight | Scenario, horizon, falsifier | Frame and selected memory |
| 3 | Builder | Exact Git artifact commit | Frame, hypothesis and selected memory |
| 4 | Verifier | Observation from exact typed result | Builder artifact |
| 4 | Adversary | Counterexample/challenge judgment | Builder artifact |

All views include the frozen contract scope, checks and task. Same-stage outputs are withheld from each other; Foresight's scenario is withheld from Builder and reviewers; reviewers cannot see each other's judgments. Verifier receives the selected observation via a separate verifier-only projection. It may declare this exact additional read (the cited typed result is checked below). The digest identifies the full source receipt, not proof of which projection was viewed; only distribute the scoped output. Verifier must cite either a verified experiment result from the selected contract with a unique exact matching candidate trial commit or a verified single-artifact observation bound to the exact selected review open. Both must match the required-check judgment. Duplicate assignment of that commit is ambiguous and cannot certify an artifact; known required failure takes precedence over missing checks. Its result is an observation, not a decision to merge. Adversary's challenge is a declaration, not independent executable proof. Builder cannot submit a judgment. The final close distinguishes `eligible-for-human-review`, `inconclusive`, and `blocked-by-observed-or-reported-failure`; none is promotion or authorization. A scenario must have a falsifier of the form `check:<frozen-check-id>=pass|fail`. The final close derives whether the falsifier appears in the selected verified candidate. A disproved scenario alone leaves the workflow inconclusive, not a Foresight veto or artifact failure. If the receipt was already reachable from the sealed knowledge cutoff, the scenario is `prior-known-not-tested`. Separately rooted experiment receipts still have unverified relative time. A single-artifact observation is structurally bound to the selected review stage, but the graph and declared horizon do not authenticate wall-clock chronology or prove a prospective test.

```sh
attractor role seal -store records -repo "$REPO" -input role-plan.json
attractor role open -store records -id "$PLAN"
attractor role view -store records -id "$OPEN" -role navigator > navigator-view.json
attractor role submit -store records -id "$OPEN" -repo "$REPO" -input navigator-submission.json
attractor role close -store records -id "$OPEN" -input submissions.json
attractor role open -store records -id "$CLOSE" # next stage
attractor role observation -store records -id "$REVIEW_OPEN" -role verifier -result "$EXPERIMENT_RESULT"
attractor role inspect -store records -id "$FINAL_CLOSE"
attractor role progress -store records -id "$SELECTED_ROOT"
attractor role advance -store records -id "$OPEN" -input submissions.json
(umask 077; set -C; attractor role draft -store records -id "$VIEW" > submission-draft.json)
```

Use the [complete runnable example](examples/roles/demo.sh) for plan, view and submission JSON shapes. Close input has the exact selected `{"submissions":[...digests]}` list, including an empty list for an entirely missing stage. Every planned role is represented in the result; missing, unavailable, contaminated and unknown are not successes. The workflow separately checks declared usage (nullable counters; null is unknown, never zero) and disclosed reads. Over-budget, outside-view reads and mismatched assigned labels cannot support eligibility. Actual provider billing and context access are not measured or enforced by these declarations. A successful submission with unknown usage may inform later permitted work but cannot yield final eligibility.

The evidence DAG fixes each stage to the prior selected close and the sealed plan, rejecting stale-stage submissions and contract rewrites. `advance` uses the exact same close operation and opens only its successor; final stage returns no open. If interrupted after storing a valid close, retrying the same input yields the same close/open digests; callers can also explicitly open that close. No mutable current pointer is written, and another selection can only produce a separate immutable branch. Individual nodes use the store's atomic create-if-absent link; both nodes are not a single filesystem transaction. A trace of a first completed write may remain after interruption. `progress` verifies only the selected root and its ancestry, never discovers newer records. Calling close on a historical open may yield an alternate immutable branch, never rewrite the chosen close; the operator must retain the authoritative digest. This is not a mutable task registry or authenticated wall clock, and cannot prevent undisclosed reads, collusion, falsified principals, provider-side context reuse or creation of an alternative root. **Do not give workers access to the evidence directory.** Give only projected briefs and explicitly authorized artifacts via independently controlled worker environments. Separation is reported as `procedural-unverified`, not a sandbox or authenticated identity. The stage protocol never launches an agent, evaluates arbitrary candidate code, grants external access, or promotes a change. The separate explicit trusted-local worker handoff below can run a reviewed native adapter, without changing any stage or making a submission. For executable evaluation use the separate explicitly authorized Experiment Kernel or the single-artifact observation command below and their isolation constraints.

### Observe one selected Builder artifact

A direct-child Builder candidate is not necessarily an experimental treatment or other trial. Do not invent a comparison world just to evaluate it. Once an operator explicitly submits the actual imported commit and selects the Builder close, stage 4 has an exact candidate to observe:

```sh
# Existing approved experiment contract already pins this checker.
attractor role artifact-observe -store records -id "$REVIEW_OPEN" \
  -repo "$REVIEW_REPO" -checker "$PWD/reviewed-checker" -allow-evaluator
# Use the result digest from above, not the request or a file checksum.
attractor role artifact-inspect -store records -id "$ARTIFACT_RESULT"
(umask 077; set -C; attractor role observation -store records -id "$REVIEW_OPEN" \
  -role verifier -result "$ARTIFACT_RESULT" > verifier-observation.json)
```

This is a separate single-artifact check, not an experimental result, manipulated-variable comparison, or evidence of a general causal effect. It reuses the sealed contract's checker identity, trusted-local/external-isolation mode, environment declaration, control-path hint, ordered required/supplemental boolean checks and per-check timeout. The externally isolated mode also requires the original absolute pinned launcher with `-launcher`; there is no trusted-local fallback. The operator authorizes each invocation in the terminal. The command verifies the exact selected commit/tree and strict frozen-base Git ancestry in the explicitly chosen trusted repository; the checker receives a private committed regular-file snapshot, not dirty worktree data, source Git configuration, roles' discussion or an evidence-store path. Keep the checker and any launcher under independent operator control, not Builder control. An executable that reads or launches candidate-controlled code is not safe just because it is pinned.

The driver records a unique attempt bound to the exact review open, previous selected Builder close, Builder submission, candidate commit/tree, frozen evaluator identity and contract. It performs a bounded check for writable evidence and creates an immutable attempt before running the ordered checks. Every frozen check has a terminal row; an unattempted check is unknown, a known required failure dominates other unknowns, and supplemental failures do not gate the required verdict. Evaluator-attempt counts can include setup failures before a process starts. There is no trial assignment, discover-latest behavior, automatic retry, role-budget inference, submission or adoption. A single bounded artifact cohort (up to 16 ordered checks, always within the existing experiment execution cap per invocation) is separate from the counterfactual cohort; repeated explicit invocations are independent attempts, not a cumulative spending limit. All executions obey the CLI's overall deadline and contract per-check timeout; on ordinary cancellation the driver attempts to retain unknown rows. An interrupted attempt may be inspected by its request digest as `attempt-only` and unknown; storage failure, SIGKILL or crash can prevent a terminal record.

The checker runs in a private temporary directory under system `/tmp` on Linux, with a minimal environment and bounded stdout/stderr. Linux process group cleanup on normal/nonzero exit and cancellation uses the same unreaped-child lifecycle as the role-worker driver. This does **not** contain detached children, authenticate isolation, verify the complete runtime/dependency environment, or enforce hard filesystem/network/CPU/memory limits. For untrusted execution use a genuinely enforced external launcher reviewed independently; a hash of its executable alone is not proof. Other platforms retain the existing executable evaluator lifecycle. Only typed outcomes, bounded fact values and hashes are retained; do not put secrets into checker facts.

`artifact-inspect` and the Verifier-only `role observation` projection verify saved typed claims without Git or checker execution; they do not authenticate authorship, measured time or the original tree/runner. The artifact receipt names the observed tree at execution. Another selected Builder close cannot reuse it even if the candidate commit is identical. The Verifier must still review the observation, explicitly supply a matching evidence and judgment in a typed submission, then the operator selects it and the independent Adversary's declaration. Concept registry, memory, and counterfactual experiment reports continue to use experimental evidence; no causal inference or admission follows from this artifact receipt alone.

In Pi, `/attractor artifact-inspect --store STORE --id ARTIFACT_RESULT` shows metadata only. `/attractor observation --store STORE --id REVIEW_OPEN --result ARTIFACT_RESULT --out NEW_PRIVATE_FILE` exports the scoped observation to a new private file, never executes a checker. See the [actual six-role fixture and measured gap](dogfood/artifact-review/README.md). The baseline binds a direct-child candidate to a trial whose lineage cannot pass and correctly leaves it unknown; the challenger checks that same candidate directly, without changing the experimental verdict or accepting a fabricated self-assessment.

### Explicit trusted-local text workers

For Navigator, Theorist and Foresight, an operator may bind a reviewed local executable to the **exact stored view digest**, authorize one invocation, then inspect its returned provenance and export candidate output for manual review. The Builder has a separate restricted artifact driver below; artifact review roles remain manual scoped work. This is an optional driver, not an automatic role scheduler or a model service.

For example, on Linux, create a new private executable containing this deterministic echo fixture (not a model integration):

```sh
(umask 077; set -C; printf '#!/bin/sh\nset -eu\ncat\n' > ./reviewed-worker)
chmod 700 ./reviewed-worker
sha256sum ./reviewed-worker
# Substitute the actual hash and selected view; keep the store private.
attractor role worker-grant -store records -id "$VIEW" \
  -worker-sha256 "$HASH" -operator operator -timeout-seconds 5 -output-bytes 8192 -allow
# Use the exact grant digest from the preceding command.
attractor role worker-run -store records -id "$GRANT" \
  -worker "$PWD/reviewed-worker" -allow
attractor role worker-inspect -store records -id "$RECEIPT"
attractor role worker-export -store records -id "$RECEIPT" -out new-private-candidate.json
```

The grant freezes the role view, canonical projected brief bytes' SHA-256, reviewed executable hash, operator label and bounds. The wall deadline is at most 60 seconds and may not exceed the selected assignment's declared seconds budget; combined retained stdout/stderr is at most 64 KiB. The executable receives **only the canonical JSON brief on stdin** (the view export without the CLI's terminating newline), no command-line arguments. The driver verifies and copies the regular executable bytes before launching, rejecting symlinks, hash drift and non-regular files. On Linux it uses a fresh private directory under system `/tmp` (ignoring the caller's TMPDIR; requires space and execution permission) for cwd/HOME/TMPDIR and a minimal fixed environment, not the operator's credentials, Pi profile, repository or store paths. No shell command constructed from the brief is passed to an interpreter by the driver.

**This is not a sandbox.** A trusted native executable can still access host files or network using OS privileges. Its interpreters and dependencies are not pinned by the executable digest. Deadline, Ctrl-C and ordinary SIGTERM cancel the POSIX process group and bound pipe waiting, with an unknown execution receipt when the store remains writable; SIGKILL, crash or power loss cannot provide that guarantee. On Linux, direct-worker exit (zero or nonzero) also triggers cleanup of the original process group before reaping the worker. A descendant that leaves that process group or deliberately detaches is not contained. There is no hard memory, CPU, filesystem, network, concurrent-call or cumulative provider-cost enforcement. Do not authorize unreviewed or hostile code, and grant any model/billing access separately. A stored grant is not principal authentication or a standing permission; every invocation requires an explicit `-allow`. Repeated authorized runs create distinct attempts, not edits to an old receipt. Do not use a historical view to infer the currently selected stage.

A successful process exit records `completed`, not a valid declaration. Deadline, output cutoff and process errors remain `unknown`; a failed receipt cannot be exported as a candidate. The driver checks DAG capacity and performs a private write/sync/link/remove preflight before dispatch. Later disk failure, permissions changes or concurrent store mutation can still prevent recording. Output is bounded and retained inside the private receipt as bytes, while only status/identifiers/hashes/counts appear in summary output; stderr content is discarded. Inspect/export verify saved structural claims and never relaunch the worker. Export exclusively creates a new 0600 file; an interrupted or failed filesystem export may require removing the partial file manually. The driver cannot authenticate actor identity, record all provider usage, or attest that stdout is true; all usage counters remain null. No role submission, approval, checker run, or promotion is triggered. Review and translate any candidate output into an explicit typed submission using the existing draft workflow.

Pi offers `/attractor worker-inspect --store STORE --id WORKER_RECEIPT` and the private text-draft projection below. Grant/run/raw export remain explicit terminal commands. The real offline Pi RPC smoke demonstrates an extension command in a new profile without credentials, model calls, or tool execution; it is not a tested model adapter. See [worker dogfood](dogfood/worker/README.md) for the deterministic handoff comparison and replayable public receipt.

#### Project a typed worker candidate into an unsubmitted draft

A reviewed text-role adapter may return the following exact versioned JSON object on stdout (no prose, code fences, duplicate, extra, missing or null keys):

```json
{
  "schema": 1,
  "view": "<exact input view digest>",
  "role": "navigator",
  "statement": "Proposed framing; review before use.",
  "falsifier": "",
  "horizon": ""
}
```

Theorist requires a nonblank falsifier and empty horizon. Foresight requires a nonblank horizon and a falsifier of the form `check:<frozen-check-id>=pass|fail` from the selected experiment. Navigator requires both blank. All claims are bounded to the existing role declaration text limits. Principal/context labels, read disclosures, usage, evidence, commit, judgment, state, approval and extra fields are not part of this candidate protocol.

Given a successful **selected worker receipt ID**, project it without rerunning the worker:

```sh
(umask 077; set -C; attractor role worker-draft -store records -id "$WORKER_RECEIPT" > new-review-draft.json)
```

In Pi:

```text
/attractor worker-inspect --store STORE --id WORKER_RECEIPT
/attractor worker-draft --store STORE --id WORKER_RECEIPT --out new-review-draft.json
```

The driver verifies the full receipt and its exact grant/view/role, then copies only allowed candidate text into the existing frozen assignment draft. An unknown process result, a different view or role, extra authority fields, or invalid text is rejected. The draft is deterministic and read-only with respect to evidence; it never submits, invokes another worker or checker, or makes an authorization decision. The Pi notification exposes the selected worker receipt digest and actual view digest, not the private text; export requires an unused private file.

Treat all candidate text as untrusted data. Review/edit it, explicitly declare state and actual reads, and provide independently known usage or retain null before submitting through the existing selected stage. A draft is still unsubmitable as-is: `state=draft`, `reads=null`, usage all null. Simply changing state without disclosure cannot make it uncontaminated. This is a convenience projection, not attestation of the candidate's truth or of later human edits; a subsequent submission is a separate existing typed record with no claim of verified worker authorship. Retain the chosen worker receipt separately for comparison. The [three-role dogfood](dogfood/worker-draft/README.md) reports actual transcription counts and same typed submission digests, not human time savings or model performance.

#### Coordinate the two complementary stage-two workers

The explicit local batch driver coordinates **only Theorist and Foresight** at the same immutable stage-two open. Other roles retain their existing workflows. It does not infer a current stage, run unrelated workers, create submissions, approve outcomes, or advance the plan.

First obtain both exact selected views and their individually authorized worker grants, as described above. Then write a reviewed `batch-plan.json` with exactly the following fields and ordered grant IDs:

```json
{
  "schema": 1,
  "open": "<selected stage-two open digest>",
  "grants": ["<theorist grant digest>", "<foresight grant digest>"],
  "parallelism": 2,
  "timeout_seconds": 20
}
```

The ordered grants must refer to distinct expected roles for this exact open, not another stage, replay root, or historical branch. The immutable batch plan freezes parallelism (1 for serial or 2 for concurrent execution) and the overall wall deadline (1–60 seconds); the separate individual grant deadlines still apply. The plan stores no worker path or additional credentials.

```sh
attractor role worker-batch-seal -store records -id "$OPEN" -input batch-plan.json
attractor role worker-batch-inspect -store records -id "$BATCH_PLAN"
```

Prepare a separate private `batch-workers.json` using the actual absolute pinned executable paths and exactly the corresponding ordered grants:

```json
{
  "schema": 1,
  "workers": [
    {"grant": "<theorist grant digest>", "path": "/absolute/reviewed-theorist-worker"},
    {"grant": "<foresight grant digest>", "path": "/absolute/reviewed-foresight-worker"}
  ]
}
```

```sh
attractor role worker-batch-run -store records -id "$BATCH_PLAN" -input batch-workers.json -allow
attractor role worker-batch-inspect -store records -id "$BATCH_RESULT"
```

Every explicit batch invocation verifies both frozen projected brief hashes, exact executable bytes and conservative combined evidence graph/storage bounds **before launching either worker**. A bad second worker cannot launch the first. A new immutable attempt with a unique nonce references the sealed batch plan and is saved before launch; its ID is reported to stderr. Workers have only their own brief and separate private cwd/HOME/TMPDIR, with no new arguments, inherited credentials, repository or evidence paths. Their individually bounded receipts reference that exact attempt and grant. The final result has both ordered role slots, even on mixed process failures or normal cancellation: `completed` is a process exit only, `unknown` includes timeout, output limit, process or setup failure; `not-run` denotes a cancelled queued slot. No new submission exists until the operator explicitly reviews and submits one using the existing workflow.

The records are content-addressed saved claims. `worker-batch-inspect` checks the selected plan, attempt or terminal result without launching anything, verifies exact roster and worker receipt linkage, rejects assembly from another attempt, and never searches for a newer result. Inspecting an attempt alone reports `attempt-only`, not a terminal conclusion. A completed result can include unknown or missing executions. Linux worker exit cleans up the original process group; SIGTERM and Ctrl-C cancel the bounded process groups and retain terminal rows when storage is available; SIGKILL, process crash, or late disk failure can leave only an attempt or partial receipts. Inspect any recorded ID explicitly; no implicit retry/resume or automatic adoption exists. The deadline bounds dispatch/execution, not subsequent finite pipe cleanup and persistence.

**Procedural separation, not OS isolation.** Workers remain explicitly trusted local native code; overlapping execution is not proof of independent identities or lack of cross-worker communication. Output totals are bounded by the two individual grants. There is no cumulative provider-cost, CPU, memory or filesystem isolation guarantee. All aggregate provider usage is unknown.

Pi supports only `/attractor worker-batch-inspect --store STORE --id BATCH_RESULT` (also accepts an exact plan or attempt). It returns the two selected roles/receipt IDs/statuses, not candidate text. Use a successful worker receipt with the private `worker-draft` workflow; inspect never dispatches workers. The [batch dogfood](dogfood/batch/README.md) compares actual elapsed wall time for repeated identical deterministic fixture work, not model performance.

#### Explicit trusted-local Builder artifact worker

The separate Builder driver allows an operator to authorize edits to a **sorted list of 1–32 existing regular files** in the exact frozen source commit. It starts a reviewed native executable in a fresh independent private repository, not a linked worktree of the original repository. Only the approved committed tree is copied into the worker repository. Its detached HEAD is a deterministic synthetic parentless commit of that exact tree; the original raw commit (author, message, parent identifiers) and historical objects, source remotes, local configuration, credentials, dirty worktree and other refs are not copied. The projected brief deliberately identifies the approved original SHA/tree. The separate controller alone reconstructs the exact original base commit and marks it shallow to create the candidate. A worker receives only the projected Builder brief, explicit allowed paths and the private repo; no source path or evidence store is passed. The committed tree may itself contain sensitive information; authorize only content appropriate to share with the selected worker.

The Linux-only initial driver supports regular files (maximum 2,048 files, 1 MiB per file, 32 MiB total snapshot), and requires /usr/bin/git for the controller. It does not support symlinks, gitlinks, file additions/deletions, permission changes, nested or editable Git metadata, or additional generated directories. Worker cwd, HOME and TMPDIR are private, fixed Git configuration disables hooks and network protocols for cooperative Git calls; no inherited credentials are passed. **Native trusted-local execution is not an OS sandbox or network firewall**. An arbitrary executable or detached child can still use host privileges or access other data. No hard CPU/memory/disk budget or model usage bound is provided. The worker process's authorized wall deadline is 1–60s within the frozen role budget, output cap at most 64 KiB. Controller setup and bounded post-run Git plumbing are separate from worker execution duration, subject to the overall CLI deadline. Do not authorize untrusted code or automatic provider spending.

Only the operator can choose the Builder view, repository, paths and reviewed executable. For example, if the approved base has `src/example.go` and changing it is intended, prepare:

```json
{"paths":["src/example.go"]}
```

```sh
attractor role worker-builder-grant -store records -id "$BUILDER_VIEW" \
  -repo "$REPO" -input builder-paths.json -worker-sha256 "$HASH" \
  -operator operator -timeout-seconds 20 -output-bytes 8192 -allow
attractor role worker-builder-run -store records -id "$GRANT" -repo "$REPO" \
  -worker /absolute/reviewed-worker -allow
attractor role worker-builder-inspect -store records -id "$BUILDER_RECEIPT"
```

After the worker exits, the controller never invokes Git in the worker-mutated repository or interprets its index, config, hooks, commit or refs. It checks the actual bounded regular file tree, ignores only the top-level real `.git` directory (never transfers it), requires all original files and paths/modes intact, and accepts only changed bytes on granted paths. It rejects no-change, out-of-scope, symlink, special, missing/new path and oversized output. It creates a second clean independent repository and rebuilds the exact base and resulting tree using fixed raw Git plumbing (no filters), then produces one direct-child candidate with controller identity and deterministic timestamp. The candidate is not an agent-authored proof or reviewed result. The original selected repository remains unmodified by the driver.

Receipts record the frozen grant, worker/projected brief hash by reference, process status, bounded output hashes/counts (stdout/stderr contents are not stored), exact candidate/base identities, changed file digest/mode claims, and a private thin Git bundle (up to 512 KiB) requiring the approved original base (schema-2 driver replaces the bundle prerequisite description with a constant, preserving exact parent identity and pack). Historical schema-1 fixtures can contain the approved commit subject. Historical schema-1 grants used the original raw commit in the worker repository; their saved receipts can be inspected/exported/reverified, but those grants cannot be executed again. New schema-2 grants use the synthetic worker root. A nonzero, cancelled, output-limit or invalid artifact attempt yields unknown, never an exportable candidate. The original Linux process group is killed before reaping the direct worker on normal/failure exits; SIGTERM and Ctrl-C produce an unknown receipt when storage remains available. No guarantee for hostile detach, crash, SIGKILL or concurrent storage failure. No stage is advanced or role submission created.

Inspection validates saved structural claims, bundle framing and digest without executing the native worker or importing objects. Import and actual verification are separate operator actions; only import a reviewed bundle into a disposable trusted repository containing the exact base:

```sh
attractor role worker-builder-export -store records -id "$BUILDER_RECEIPT" -out review-candidate.bundle
git -C "$REVIEW_REPO" bundle verify "$PWD/review-candidate.bundle"
git -C "$REVIEW_REPO" fetch "$PWD/review-candidate.bundle" refs/heads/attractor-candidate:refs/heads/review-candidate
attractor role worker-builder-verify -store records -id "$BUILDER_RECEIPT" -repo "$REVIEW_REPO"
```

The last command uses fixed read-only Git queries to verify actual imported candidate/base tree, single exact parent, changed paths and mode/blob digests. It does not import, execute tests, accept the change or write to the repository. Review the code and explicitly use the existing Builder draft/submission workflow if desired. A manual commit-only declaration leaves `evidence` empty. For a controller-created schema-2 candidate, an operator may explicitly link its exact successful receipt to that submission: set the draft's `commit` to the imported candidate SHA and `evidence` to the chosen Builder receipt digest (not its grant, result file hash or bundle checksum), and complete the rest of the actual declaration, including disclosed reads. The selected receipt is the one additional role-specific output evidence permitted in the Builder's read declaration. The normal `role submit -repo "$REVIEW_REPO"` validates the exact stage/view/grant/candidate, then runs the read-only Git import verification again before recording the submission. No artifact is imported automatically; the standalone verification command is still available. Historical schema-1 receipts remain inspect/export/verify only, not eligible for new linked submissions.

An eligible linked submission makes the exact receipt a content-addressed parent of that submission. Subsequent selected closes, review opens and verified observations therefore require that receipt and its ancestors. Removing or altering it fails offline integrity, while a separate manual commit-only root remains valid and does not claim this provenance. The stage-4 projection exposes the selected receipt digest alongside the selected Builder claim, not raw bundle bytes or extra access permission. `artifact-observe` repeats Git verification of the linked candidate and refuses a mismatching tree or allowed diff before checker launch. Offline artifact receipt verification compares the claimed tree to the linked controller receipt, and experimental projections reject a conflicting known tree. Verification of saved claims alone does not establish that the original Git check took place, authenticate authorship, or prove that two agents were independent. Neither linked submission nor its successful artifact observation approves the candidate. See [linked provenance fixture](dogfood/builder-link/README.md). Pi exposes only `/attractor worker-builder-inspect --store STORE --id BUILDER_RECEIPT` (metadata); grant/run/export/verify remain separately explicit terminal actions. See [final Builder fixture evidence](dogfood/builder/v2/README.md) for deterministic manual vs controller artifact comparison and actual bundle import.

### Approved memory

Retain cross-stage or later-cohort knowledge by making an explicit versioned memory proposal that references a verified experiment result and optional approved concept. Scope is exactly the referenced experiment contract digest; statements and limitations are required. Human approval is recorded by a separately labeled operator and requires explicit `-allow`. This rejects identical author/approver labels, not fraudulent identities.

```sh
attractor memory propose -store records -input memory.json
attractor memory approve -store records -id "$PROPOSAL" -operator human-reviewer -allow
attractor memory resolve -store records -id "$APPROVAL"
```

A proposal is not active memory. A new version refers to the preceding approved digest, keeps the same ID and scope, and does not overwrite earlier versions. Choose the approval digest deliberately in a new sealed plan's `knowledge` array; the prior plan's cutoff remains unchanged. Human-reviewed notes are not automatically true, and knowledge from another contract is not silently transferred. There is no mutable latest pointer, background agent learning loop or automatic adoption of concepts. Reviewers see only the approved projected knowledge specified by the role policy, not the whole prior DAG.

The [role dogfood record](dogfood/roles/README.md) and `mise run roles-demo` distinguish actual component workers, operator-run checks and scripted role declarations. Verify/replay inspect saved typed claims without launching a checker.

## Verification

```sh
mise run verify
```

Available tasks: `mise run test`, `mise run build`, `mise run demo`, `mise run executable-demo`, `mise run experiment-demo`, `mise run capsule-demo`, `mise run roles-demo`, and `mise run verify`. The verification task checks formatting, runs Go tests with the race detector, runs `go vet`, builds the CLI, and exercises the JSON, executable and integrated experiment/capsule/role analysis demos. It is also the CI entrypoint. Make remains available as a compatibility entrypoint for users who have already installed Go 1.27.5. Linux has been validated; coverage for other operating systems, live AI integrations and arbitrary untrusted project test runners remains future work.

## License

[MIT](LICENSE).

For trusted single-task Go evaluations, the optional [calibration gate](examples/calibration/README.md) checks that a known answer passes and a known bad input fails **inside the intended test**, before dispatch. Run `mise run calibration-demo`.
