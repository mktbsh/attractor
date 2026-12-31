# Pi provider hook characterization (synthetic, never a guard)

Before implementing a real provider adapter, establish the difference between
a rejected extension hook, aborted model turn and actual HTTP dispatch.
Pi's public [before_provider_request](https://github.com/earendil-works/pi/blob/v1.12.0/packages/coding-agent/docs/extensions.md#before_provider_request)
hook permits rewriting payloads. The [pinned implementation](https://github.com/earendil-works/pi/blob/v1.12.0/packages/coding-agent/src/core/extensions/runner.ts)
catches errors and emits a diagnostic. Do not assume that throwing an
exception blocks provider traffic or that a logical request counts all
transport retries.

The fixture invokes the real Pi 1.12.0 CLI with a new empty profile for each
scenario, actual public extension hooks, and a synthetic SSE endpoint bound
to localhost. It does **not** expose a general-purpose guard/extension,
accept external model URLs or use credentials. The dummy fixture value is
not a real API key. It checks the intended denial condition was observed
at the actual hook (budget/model/prompt predicates isolated independently), and counts all HTTP arrivals before parsing or validation separately from valid wire requests. Unexpected traffic fails the fixture; the streams must have identical arrival and valid request counts.
Two additional trials return a synthetic retryable 429 first, to observe
agent and provider retry boundaries. No public benchmark or billed inference
runs. The model's token fields are deliberately synthetic.

```sh
mise exec -- npm ci --prefix pi/verify --include=dev --ignore-scripts --no-audit --no-fund
mise exec -- node adapters/pi-admission/probe.mjs
```

A printed denial, hook exception, canceled client, or process error alone is
not a guarantee that no wire request arrived. The report preserves these
distinctions. This probes behavior of the specified Pi build and local API,
not all production SDK transports, model policies, security, authorization or
billing. The fixture result never sets `paid_run_ready` true.

## Implication for candidate adapter design

A real same-model Attractor/Pi candidate runner needs a separately
enforced external admission boundary before model dispatch:

1. Bind the exact frozen role projection and approved task/runner/profile
   revisions to an explicit per-run operator grant, without injecting raw
   private evidence into an agent context.
2. The trusted runner must be the only permitted path to a provider.
   Apply the actual platform's auth/billing mechanism; never copy tokens
   from managed Dot or Codex sessions. A local trusted credential handler
   may perform standard authorized login later, outside this fixture.
3. Before sending each request, independently verify the allowed immutable
   provider/model/effort plus the grant, count failed calls and retries, and
   reserve conservative chargeable input/output bounds under a durable,
   serialized budget. Reconcile actual provider usage after each response.
   If no defensible upper bound/usage is available, refuse dispatch rather
   than declaring costs zero. Concurrent requests or uncontrolled tools
   must not bypass reservations. The Pi hook can record a projection but
   not enforce this boundary by itself.
4. Capture submissions and all role-stage executions with exact identities
   and independent grading. Keep tool/OS/network isolation distinct from
   a Pi plugin. Do not infer independent grading from a shared container,
   successful assistant response or submitted role record.

The current Attractor [benchmark draft](../harbor/README.md) intentionally
does not emit a live Pi+Attractor candidate argv. These prerequisites must
be met and separately verified with actual authorized access before using it
for real comparative measurements. No paid dispatch or automatic promotion
is enabled by this change.

## Observed reference run

The [initial real Pi 1.12.0 CI observation](https://github.com/mktbsh/attractor/actions/runs/53023112528/job/164180918305)
produced the following seven distinct fixture outcomes. The current CI
asserts these relationships to surface behavior changes when this adapter
or the pinned client changes, instead of assuming a newer behavior is safe.

| Scenario | Before-request callbacks | Denials | Actual HTTP attempts | Assistant completed | Exit |
| --- | ---: | ---: | ---: | --- | ---: |
| Allowed | 1 | 0 | 1 | Yes | 0 |
| Zero call budget, throw | 1 | 1 | 1 | Yes | 0 |
| Wrong declared model, throw | 1 | 1 | 1 | Yes | 0 |
| Wrong allowed prompt, throw | 1 | 1 | 1 | Yes | 0 |
| Zero call budget, abort | 1 | 1 | 0 | No, aborted | 0 |
| Agent-level retry of 429 | 2 | 0 | 2 | Yes | 0 |
| Provider-level retry of 429 | 1 | 0 | 2 | Yes | 0 |

All three thrown denial errors **still dispatched** the request and had
an HTTP 200 completion. The abort prevented dispatch in the tested
local HTTP scenario but its exit code was zero, and it does not establish a
transport-independent hard budget. Both retry cases observed HTTP 429 then
200; transport-level retry consumed two POSTs for one logical callback.
Consequently neither CLI exit status nor a before-request hook count is
a defensible authority for paid request admission.
