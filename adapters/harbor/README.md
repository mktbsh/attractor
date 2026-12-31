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
