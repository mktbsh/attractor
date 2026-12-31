# Real Pi model-event fixture (no real inference)

This operator-only fixture is the bridge between existing no-model Pi RPC
smoke and future authorized model comparisons. It does **not** implement a
general model adapter, an autonomous six-role agent, or a scored public
benchmark. It uses:
- exactly Pi 1.12.0 from the existing locked test dependencies;
- a local OpenAI-compatible SSE server that emits predetermined answers and
  rejects unexpected request paths, prompts, provider/model and tool use;
- an actual Attractor experiment/role seal, Navigator view, typed submission,
  close, next-stage frame projection and paired CLI report;
- a separately executed Docker grader with a pinned base image, no network,
  read-only script, stdin-only submission bytes and hard container resource limits.

No provider keys are loaded, no requests are forwarded, and all fixtures are
synthetic. The dummy local credential has no external use. Pi's stdout
provider token counts are synthetic wire fields, **not** measured token usage
or billed cost. We count HTTP model requests that actually arrived and
completed assistant messages, not estimated model calls. These are model
protocol events, not inference requests.

Run with a trusted standard Linux local Docker socket and pinned mise tools:

```sh
mise exec -- go build -o /tmp/attractor ./cmd/attractor
mise exec -- npm ci --prefix pi/verify --include=dev --ignore-scripts --no-audit --no-fund
mise exec -- node adapters/pi-loopback/loopback.mjs /tmp/attractor
```

Pin and review the current Attractor source and its dependencies first.
CI has the same explicit invocation. The entry point accepts the trusted compiled fixture harness path and an optional **new** synthetic-output directory; never give it an arbitrary unreviewed
executable. It does not start paid inference or provider setup.

## Fixed comparison scope

Both arms use separate fresh Pi sessions/profiles and the same task/provider
and final output format. Known-good and known-bad inputs are first run in
separate Docker graders. A paired plan is sealed before model requests.

* **Baseline**: direct one-shot palette output from the scripted provider.
* **Treatment**: one extra Pi prompt containing the actual scoped Navigator
  view; the predetermined provider response is bound to that view. The
  explicit fixture operator records a typed role declaration including
  inspected reads, closes that stage and obtains the selected frame from the
  authorized next-stage projection. A new Pi prompt answers the same palette
  task with that frame. No theorist or builder role submission is claimed.
* The answer bytes from Pi are recorded, with only a final LF appended if
  absent. Each submitted artifact is graded by a fresh container against the
  fixed checker. Both outcomes must pass. It is not enough for an assistant
  to state it completed work, or for a role receipt to say submitted.

The only expected count difference is 1 vs 2 script-provider requests.
This is a deliberately easy integration test, not evidence of better model
quality. A successful fixture has two graded slots, two known-answer
controls and three real loopback requests, zero real model calls and zero
public-task scores. It may measure wall time in this environment; those
measurements include local setup/role operations and grading, not just
provider latency. The entire fixture fails if a request or grader does
not produce required evidence. It never invents success from absent
observations. The real performance ranking remains nonready.

## Reference evidence

Provide a new directory as the optional second argument to retain bounded,
explicitly allowlisted synthetic artifacts. The CI job archives that directory
for seven days. It contains exact plan, normalized rows, source receipts,
calibration/graded bytes, environment JSON, role nodes and report, plus a
byte hash manifest. The wire metadata records method/path, model/stream and
role/content hashes/byte lengths, not system prompt payload, credentials,
profiles or raw transcript. Different Pi system prompts across the fresh
profiles/extension are part of this fixture; they are not claimed identical
or proven equivalent for live providers.

The CI run uses network access to install dependencies/pull the pinned
public grader image. It is **not** a general network-isolated agent launcher.
The request endpoint itself is restricted to a private localhost socket and
the fixed synthetic model. The separate Docker grader has no network.
For actual evaluation of untrusted agents, use a separately enforced
network/file/tool isolation policy.

Re-run the core report without any Pi or Docker invocation:

```sh
id=$(jq -r .plan evidence/summary.json)
attractor benchmark report -store evidence/evidence -id "$id" -trials evidence/rows.jsonl > replay.json
jq -S . evidence/report.json > expected.json
jq -S . replay.json | cmp - expected.json
```

The report verifies normalized records, not model identity, timestamps,
network history or operator honesty; the additional artifact manifest and
receipt hashes retain CI evidence for separate inspection.

The stricter synthetic replay entry point validates the explicit file set,
manifest and node filename SHA-256 hashes, parent existence, typed role
close inspection, per-arm summary/receipt/row binding, exact artifact bytes,
observed wire metadata and core report:
```sh
mise exec -- node adapters/pi-loopback/replay.mjs /tmp/attractor evidence/
```
CI also proves that corrupting an artifact is refused, even when its outer
manifest hash is recomputed. It also rehashes a modified Navigator node in
the outer manifest and requires the separately bound node digest to fail. This checks consistency of archived synthetic
observations, not a cryptographic attestation by an independent remote actor.
