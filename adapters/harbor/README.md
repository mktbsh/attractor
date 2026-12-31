# Terminal-Bench 2.1: select → verify → inspect → decide

This **optional** adapter lives outside the Go core. Nothing in ordinary
Attractor or Pi execution installs Harbor, contacts a model, starts Docker,
or uploads a job. A package pin is not a measured score. A token/API
credential is not required to inspect these tasks.

## Reproduce the reviewed three-task slice

Use Python 3.12+ with Harbor 0.32.0 in a clean virtual environment.
The [official wheel](https://pypi.org/project/harbor/0.32.0/) is SHA-256
pinned in `requirements.txt`; its transitive Python dependencies are not
fully locked. The running Harbor version is checked before use.

    python3.12 -m venv /tmp/attractor-harbor
    /tmp/attractor-harbor/bin/pip install -r adapters/harbor/requirements.txt
    py=/tmp/attractor-harbor/bin/python
    "$py" adapters/harbor/prepare.py --select regex-log

The last command is offline: it lists only reviewed content-addressed refs,
reports local bytes as **not inspected**, and emits argv for an optional
`harbor run … --print-config` **oracle configuration preview**, never a model
launch. Without a selector the fixed cohort is cancellation/async,
multi-source data merge and log-regex; repeated/unknown IDs are refused.
No implicit selection of an entire dataset.

For an actual byte check, acquire the [official
catalog](https://github.com/harbor-framework/terminal-bench-2-1/blob/12b7565679ce5006230b820666353673a133db93/tasks/dataset.toml)
and these three folders **once** (network only for these git operations):

    git clone --filter=blob:none --no-checkout https://github.com/harbor-framework/terminal-bench-2-1.git /tmp/tb21
    git -C /tmp/tb21 sparse-checkout set tasks/cancel-async-tasks tasks/multi-source-data-merger tasks/regex-log
    git -C /tmp/tb21 checkout --detach 12b7565679ce5006230b820666353673a133db93
    "$py" adapters/harbor/prepare.py --tasks-root /tmp/tb21/tasks > readiness.json

Use a trusted, static checkout. No instruction, solution, Dockerfile or test
from these public tasks is executed. The adapter checks the full catalog
SHA-256, each allowlisted name+published package digest, and the actual
local folder using Harbor's parser and packager. Missing tasks stay missing;
tampered bytes fail. `package_digest` (registry/TrialLock), `trial_checksum`
(legacy v1 result binding), and `verifier_files_sha256` (our SHA-256 of the
JSON list of packaged test paths and byte hashes) are **distinct**. This
verifier-file fingerprint alone does not pin the runtime image or prove grader
independence. The full package pins additional task inputs/metadata. No
attestation that upstream chose the right tests is made.

The frozen catalog's three stock tasks all declare **shared verification**:
under the existing strict importer their reward is not an independently
verified pass. Readiness can yield `benchmark_tasks` to fill the tasks array
of a [paired plan](../../examples/benchmark/README.md), but **never reports
the comparison ready**. Before planning a scored comparison, decide how to
independently regrade each task (or retain it as unverified), pin the grader
runtime/images including dependencies, demonstrate genuine model access on
both arms, and seal model+effort, revisions, tool rights, budgets and
repetitions. Material verifier/environment changes are a **new experimental
variant**, not an unqualified official Terminal-Bench score. Model exposure,
daemon status and billed cost are not inferred by this read-only tool.

## Actual adapter controls, without inference

    mise exec -- go build -o /tmp/attractor ./cmd/attractor
    "$py" -m unittest discover -s adapters/harbor
    "$py" adapters/harbor/smoke.py --attractor /tmp/attractor
    # Optional: local Linux Docker socket + Compose, public base image access
    "$py" adapters/harbor/smoke.py --attractor /tmp/attractor --docker

Default smoke uses **real** Harbor task parsing/packaging, CLI config resolution
and official TrialResult serialization with **constructed** rewards (zero
container trials). The optional Docker path seals a new fixture-only plan,
then actually invokes Harbor's official `nop` and `oracle` on our tiny palette
task with a separate verifier, in fresh trials, without a model or provider
environment variables. It imports only emitted trial results, requires no
exceptions and expected verifier rewards **0 / 1**, and checks the paired Go
report. No remote backends, model, uncontrolled benchmark task, leaderboard
submission or cost attribution. The task's own agent and verifier do not need
network access. Workflow `Harbor fixture controls` exercises these on a
standard Ubuntu runner. Do not run untrusted tasks with the runner's Docker
socket. No credentials, result logs or trial prompts are uploaded.

This exercises the adapter, not agent quality. Missing Docker is **not a
passing Docker smoke**; missing real model access is **not a benchmark score**.

## Frozen comparison draft: Pi vs OMP or Pi + Attractor

The next step is to produce a non-executable draft of the experimental
contract. This prevents changing tasks, arms, budgets or the experiment order
once results are observed. It is **not** a dispatcher or a credential manager.

The exact comparison scope must be one pair:

| Arm | Compared behavior | Current readiness |
| --- | --- | --- |
| Pi | Pi 1.12.0, pinned provider model, clean profile, single-agent stock Harbor adapter | Official adapter configuration preview validated |
| OMP | One exact release, matching provider model/effective effort, independently recreated grader and environment | Operator must build/test custom execution/accounting; no built-in Harbor adapter in reviewed version |
| Pi + Attractor | Same Pi release, same model/effort/tool rights and operator budget; explicit staged role handoffs with Attractor's pinned revision | Manual operator stage flow available; no measured live model adapter |
| Nested Codex app-server | Pi orchestrates a different Codex tool/agent loop via explicitly authorized provider session | A different system under test; **not** this same-model study. Use a separate `nested-codex` plan |

Here is an illustrative input specification. Produce all hash values locally
from actual, non-secret evidence files after reviewing them. A repeated or
default hash does not replace a missing manifest. The script validates shape and exact manifest bytes,
not the truth of supplied declarations or that the model revision exists.

```json
{
  "schema": 1,
  "comparison": "pi-v-attractor",
  "model": "provider/specific-model",
  "model_revision": "<provider-confirmed-revision-label>",
  "model_revision_evidence_sha256": "<sha256 of model identity evidence>",
  "effort": "high",
  "candidate_revision": "<40 lowercase hex Attractor commit>",
  "repetitions": 2,
  "wall_ms": 180000,
  "token_cap": 40000,
  "call_cap": 40,
  "runner_manifest_sha256": "<sha256>",
  "policy_manifest_sha256": "<sha256>",
  "baseline_profile_sha256": "<sha256>",
  "candidate_profile_sha256": "<sha256>",
  "operator_protocol_sha256": "<sha256>",
  "grading_protocol_sha256": "<sha256>"
}
```

Use `comparison: "pi-v-omp"` and an exact OMP release instead of an
Attractor commit if evaluating OMP. The model string is the exact
provider/name reported by the intended native client. The distinct revision
evidence is an explicit declaration, not inferred from that alias.
The effort must be one supported Pi level; additionally verify that the
chosen model/provider **actually honors** it in both agents. No default,
auto, or latest selector proves model equality.

Retain the underlying reviewed evidence and manifests outside task workspaces. Put the exact files in a private trusted directory, named after the input hash field without the `_sha256` suffix plus `.json` (for example `model_revision_evidence.json`, `runner_manifest.json`, `policy_manifest.json`, `baseline_profile.json`, `candidate_profile.json`, `operator_protocol.json`, and `grading_protocol.json`). The adapter hashes at most 1 MiB per file without exposing its contents. Do not include credentials. This checks bytes, not semantic correctness:

* Runner: immutable image and dependency hashes, actual client versions,
  separate clean trial directories, command/tool policies, resource/egress
  bounds and non-secret provider route identifiers.
* Policy: a real all-actor request, input+output token, wall-time and monetary
  stop mechanism. One client timeout, token budget, or `--max-turns` option
  alone cannot bound retries, subagents or another model. Costs are unknown
  unless separately reconciled. No new billable usage is authorized by a
  study specification.
* Profiles: exact prompts, settings and tools per arm, all auxiliary model
  settings, extension/skill revisions and any configuration differences.
  Provider auth is established separately using normal user-owned login;
  never copy auth files between agents, inspect credentials in traces, or
  put them into manifests.
* Operator: state transitions, allowed disclosures, no retry/rescue for
  an autonomous success, explicit role assignments/limits, timing,
  grading and review overhead. Pin the protocol before collecting results.
* Grading: frozen original hidden test identities and trusted grader
  image/dependency/entrypoint hashes; positive/negative controls, separate
  fresh grading environment, and complete definition of timeout/unknown.
  Grade the same submitted bytes through the same policy for each arm.

Use the local bytes validated in the previous section:

```sh
"$py" adapters/harbor/study.py --spec study.json --tasks-root /tmp/tb21/tasks --evidence-root /private/reviewed-manifests > draft.json
jq '.comparison_ready,.blockers,.planned_slots' draft.json
jq '.schedule' draft.json
jq '.baseline_preview_argv' draft.json
```

The schedule alternates arm order across task/repetition pairs. A two-
repetition plan executes each arm first once on each task. Neither arm
receives the other's work, results, grader or approved memory. Record all
scheduled slots, including unavailable ones. Keep the exact schedule and
environment JSON, whose digest binds the plan. The draft includes argv
arrays ending in `--print-config`, for the official Harbor Pi adapter
only. Run such an array with a trusted subprocess and no credential
environment if you want to inspect its config; never concatenate the
arguments into a shell command. Do not strip `--print-config` and mistake
that for a ready study. The model revision evidence, total budgets and
candidate workflow are not enforced by those config options.

No candidate launcher is fabricated. The appropriate next integration
depends on the treatment:

* Direct [Pi CLI](https://github.com/earendil-works/pi/blob/v1.12.0/packages/coding-agent/docs/cli.md)
  and [OMP CLI](https://github.com/can1357/oh-my-pi/blob/main/docs/cli-reference.md)
  expose print/structured-event modes and model selection. Revalidate
  installed versions and capabilities, and retain actual model identities,
  tool and child calls. OMP's `--offline` does not make an OS network
  sandbox or certify that all additional model costs are zero. Pin the
  client build, config and actual provider route; disable unrelated
  discoveries and auxiliary models.
* If evaluating Pi + Attractor, install the exact Pi package/Go core
  revision in a fresh profile, seal the [role
  contract](../../README.md#role-protocol-and-approved-memory), open its
  stages within the intended protocol and budget, and give each candidate
  role its actual selected projection in a separate context. Use the
  navigator/theorist/foresight/builder/verifier/adversary outputs according
  to the sealed protocol, then independently verify the final artifact.
  Merely installing an unused Pi extension is not treatment. A human
  writing code or resolving a conflict for a candidate is not autonomous
  success and must be declared. The operator's time and all role/repair
  model calls count against treatment's total budget.
* A Codex app-server connection requires normal documented, authorized
  [app-server authentication](https://developers.openai.com/codex/app-server)
  and a writable app-server state directory. A catalog listing or login
  status alone does not confirm a model can complete a turn. Never use
  private service endpoints, copy session credentials or bypass managed
  filesystem restrictions. A worker adapter receiving credentials needs
  a separately reviewed authorization boundary; the trusted-local worker
  driver intentionally omits inherited credentials.

Only after resolving the blockers (including independent grading, actually
equal effective model+effort, approved model spend, and defensible complete
accounting) should an operator turn the draft into a real sealed plan.
Changing graders/tasks or the environment policy requires a new plan.
Keep exact bytes of `environment_json`, not prettified JSON, when checking
the displayed SHA-256. The core accepts a valid plan shape even if the
underlying claims are false; no shape validation can attest independence.

For a genuine comparison, preserve every result under a unique planned slot
and use the [native or strict Harbor import workflow](../../examples/benchmark/README.md).
Stock shared-verifier results remain unverified. A separately regraded variant
is not an official leaderboard result. A gap in model roster, provider
billing, timing, or final grading stays unknown; it cannot be mined for a
winner. Do not publish raw run data, prompts, or credentials.

Three tasks/repeated trials are a smoke-sized cohort, not a statistically
meaningful ranking. Once the public-task grader variant and both live
adapters are sound, predeclare a broader reviewed held-out set before
expanding. Select tasks by independent families to avoid pseudo-replication;
for costs, use the same billing basis across both arms and include failed
trials/retries. A model running in one harness does not imply the other
supports it.
