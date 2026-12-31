# Single-artifact review of a real direct-child Builder candidate

The baseline binary, built from main `fe17de07a5265a3b3389d516a8e2b7d8ab9bb1db`, sealed the comparison plan in [records](records) before the fixture ran. The fixed criterion was to observe the exact selected direct-child artifact with a frozen independent checker and complete the six-role workflow without assigning a false experimental arm, crossing the selected-stage boundary or automatically submitting or approving a role.

This is one deterministic operator workflow fixture, not a model-quality benchmark. It uses a synthetic source repository and two fixed independent baseline commits, the actual Builder controller, explicit private bundle export and Git import to a separate repository. The candidate changes the port from 8080 to 443 and is a direct child of the source base, not of either experimental baseline. Every role declaration is scripted; the checker actually runs. Adversary submits a separate explicitly selected fixture declaration but is not a real independent model.

| Path | Actual checker launches | Candidate check attempts | Observation | Final selected role close |
| --- | ---: | ---: | --- | --- |
| Existing trial-only projection (baseline) | 2 | 0 | unknown; invalid treatment lineage | inconclusive |
| Scoped single-artifact observation (challenger) | 1 | 1 | pass; exact imported candidate | eligible-for-human-review |

The baseline correctly rejected the candidate's experimental lineage. The two launches evaluated the fixed baseline commits, **not** the intended Builder candidate. This is a capability gap, not a baseline evaluator defect. Both paths use the same selected stage, candidate, frozen checker and role declarations; the Verifier cites the different actual observations. The alternative closes remain immutable and independently inspectable. The improvement is a missing observation becoming available through the correct scope, not changing an unknown into pass by fiat, claiming causal support, proving role independence, adopting code, or showing model speed or quality gains.

Four additional checker launches exercise negative controls: a process error, malformed response and nonboolean value remain unknown; a genuine false result blocks the role gate. Six denied dispatches (missing approval, duplicate selector, unrelated role flag, unexpected launcher, missing candidate in source and checker digest mismatch) invoke no checker or write any evidence. Inspect, observation export and role submission/close do not run the checker. A receipt from the same exact commit in a different selected Builder close is rejected. The final role statuses are declarations and the fixture usage values are scripted zeroes, not provider telemetry; no model API call occurred in this fixture. The observed marker counts are actual checker launches, not CPU, cost or wall-time estimates.

The real Pi RPC smoke separately validates the metadata-only slash command and exact Verifier projection export (0600, no overwrite, no model activity, no evaluator launch through Pi). The Go tests reject malformed imported receipt relationships and enforce required/supplemental semantics. Saved receipt verification checks content-addressed structure, not authenticated authorship, chronology, isolation or truth claims.

## Reproduce

```sh
# Use the pinned toolchain and actual new binary.
mise run artifact-demo
# For a paired baseline/challenger measurement with the SAME fixture:
bash examples/roles/artifact-demo.sh /path/to/baseline-attractor /tmp/new-artifact-fixture setup
bash examples/roles/artifact-demo.sh /path/to/challenger-attractor /tmp/new-artifact-fixture review
```

The fixture's checker contains a private temporary marker path, and the contract's checker hash pins those actual bytes per run. The script generates a new sealed contract on rerun; the retained historical receipt is verified without executing that temporary checker.

The [measurement](measurement.json) records the exact roots. The [driver](driver) contains the synthetic evidence graph; the [fixture bundle](fixture.bundle.b64) contains the actual disposable Git fixture. To verify the saved observations without any evaluator invocation:

```sh
(umask 077
 tmp=$(mktemp -d)
 trap 'rm -rf "$tmp"' EXIT
 mkdir "$tmp/store" "$tmp/repo"
 cp dogfood/artifact-review/driver/*.json "$tmp/store/"
 base64 -d dogfood/artifact-review/fixture.bundle.b64 > "$tmp/fixture.bundle"
 git init --template= "$tmp/repo"
 git -C "$tmp/repo" bundle verify "$tmp/fixture.bundle"
 git -C "$tmp/repo" fetch "$tmp/fixture.bundle" refs/heads/candidate:refs/heads/candidate
 m=dogfood/artifact-review/measurement.json
 git -C "$tmp/repo" rev-parse "$(jq -r .candidate "$m")^{tree}"
 attractor role worker-builder-verify -store "$tmp/store" -id "$(jq -r .builder_receipt "$m")" -repo "$tmp/repo"
 attractor role artifact-inspect -store "$tmp/store" -id "$(jq -r .challenger.result "$m")"
 attractor role observation -store "$tmp/store" -id "$(jq -r .stage "$m")" -role verifier -result "$(jq -r .challenger.result "$m")"
 attractor role inspect -store "$tmp/store" -id "$(jq -r .old_close "$m")"
 attractor role inspect -store "$tmp/store" -id "$(jq -r .challenger.close "$m")"
)
```

The v1 comparison receipt binds operator observation commits derived from these actual fixture outcomes. The v1 JSON evaluator verifies the recorded criterion files, not the native checker run. This comparison is not a new causal trial or two independent AI strategies.

The sealed comparison plan is `4726c90b4dd6bfbf79b6fa61a73c566bcfd05f523f034a39e546cfecf430217d`, receipt `2c8c0947566da8b973ddf913a95dfd3ae337597cd0a2cd0e60483f81f942785d`; the two observation branches are preserved in `worldlines.bundle.b64`. Restore the incremental bundle in a disposable clone after main `fe17de0`, then replay:

```sh
base64 -d dogfood/artifact-review/worldlines.bundle.b64 > /tmp/attractor-artifact-review.bundle
git bundle verify /tmp/attractor-artifact-review.bundle
git fetch /tmp/attractor-artifact-review.bundle 'refs/heads/dogfood/artifact-review-*:refs/heads/dogfood/artifact-review-*'
attractor replay -repo . -receipt dogfood/artifact-review/records/2c8c0947566da8b973ddf913a95dfd3ae337597cd0a2cd0e60483f81f942785d.json
```
