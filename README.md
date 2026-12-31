# Attractor

**A Git-native experiment harness for AI agents: explore different approaches, find recurring failures, and test targeted interventions.**

Running more agents is easy. Learning from their failures is harder. Attractor treats each strategy as a *worldline*, evaluates its committed result against the same predeclared contract, and preserves evidence across retries. Shared, versioned domain concepts turn recurring observations into testable hypotheses rather than new prompt instructions.

The worldline and attractor terminology is inspired by **Steins;Gate**. This is an independent, unofficial software project, not affiliated with the creators or rights holders of that work.

## Quickstart

Attractor is a Go CLI with no third-party Go dependencies. The following has been verified on Linux with Go 1.26.12 and Git 2.56.1. The module targets Go 1.24 or later. The demo and verification use Bash, jq, GNU realpath, make, and a C compiler for Go's race detector.

```sh
git clone https://github.com/mktbsh/attractor.git
cd attractor
make verify demo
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
go build -o attractor ./cmd/attractor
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

## Verification

```sh
make verify demo
```

The local entrypoint checks formatting, runs Go tests with the race detector, runs `go vet`, builds the CLI and exercises the real Git/CLI demo. Linux has been validated; coverage for other operating systems, live AI integrations and arbitrary project test runners remains future work.

## License

[MIT](LICENSE).
