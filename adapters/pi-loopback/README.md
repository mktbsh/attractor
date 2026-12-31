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
  read-only inputs and hard container resource limits.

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
CI has the same explicit invocation. The entry point accepts only the
trusted compiled fixture harness path; never give it an arbitrary unreviewed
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
