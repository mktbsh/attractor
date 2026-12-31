# Role transition operation count

A narrow reproducible comparison of the existing explicit `close` + `open` workflow and combined `advance`. After an exploratory run, an explicit baseline Attractor plan froze the acceptance criterion. Ten new paired measurements, alternating order, were performed with real Go 1.27.5 binaries from main `f1a70a51d2d158313368304e6cb0374c331f0dd2` and the candidate containing the new commands. Both used copied, identical archived selected-cohort evidence. This is idempotent historical replay, not collection of fresh submissions, model inference, or human interaction time.

The exact final existing root `f18efea6afba68e0d3462308e8820fbaee410a065f54cd32c431c1c31756e063` and decoded inspection report matched for every pair. Existing transition commands were 7 (four closes and three subsequent opens); combined advance used 4 (-42.9%). Initial open and final inspect, common to both, are excluded. Median local transition wall time in this run was 104.89 ms vs 64.38 ms (-38.6%). The sample includes local process overhead/reads and writing each temporary selection JSON; it excludes starting the toolchain, copying the store, user and agent time. No evaluator or model calls were made by design: measured commands were only role open/close/advance/inspect; the zero counters record that command scope, not separately instrumented provider telemetry. These measurements do not establish portable performance or model cost savings.

Reproduce with two already built trusted binaries:

```sh
node examples/roles/measure-progress.mjs /path/to/old-attractor /path/to/new-attractor dogfood/roles/retrospective/store
```

`measurement.json` records individual samples. The subsequent sealed plan and receipt record the operator-written measurement acceptance; the baseline harness did not itself time subprocesses or authenticate the observation.

Sealed plan: `72bd5761e3d628605a34dc6863c7f97645daee5bbadaaeca787b636bfd9cf718`. Its acceptance criterion is at most four transition commands in all ten runs, same final digest/report, zero checker/model invocations. Actual operator-supplied manual branch failed the count criterion (7); advance branch passed (4) and became eligible for human review. These are two distinct measurement record branches, not independent AI development approaches. No attractor candidate or causal claim resulted.

Receipt: `953e1cc017e3ee8677c69b7459f5af3935ba7f58ded0636120e8cbe43edc1fb2`.

Restore in a disposable clone:

```sh
base64 -d dogfood/progress/worldlines.bundle.b64 > /tmp/attractor-progress.bundle
git bundle verify /tmp/attractor-progress.bundle
git fetch /tmp/attractor-progress.bundle 'refs/heads/dogfood/progress-*:refs/heads/dogfood/progress-*'
attractor replay -repo . -receipt dogfood/progress/records/953e1cc017e3ee8677c69b7459f5af3935ba7f58ded0636120e8cbe43edc1fb2.json
```
