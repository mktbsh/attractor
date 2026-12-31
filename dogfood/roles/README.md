# Dogfood: scoped role components

Attractor on main `2ec2296373c1612f46be3dd71324104d7695461f` (built with mise Go 1.27.5) sealed independent component briefs before dispatch to two actual Astra workers in separate Git worktrees. The integrator independently reran the scoped acceptance checks and authored the observation commits.

| Component | Worker candidate | Operator rerun |
| --- | --- | --- |
| Role contract and typed declarations | 4bf8a280773ba1e5e7a816b96ce5201c6f54a0e5 | race + vet passed, 100.0% statement coverage |
| Versioned human-reviewed memory | fc5a42548abac13a208a75ac1f5c7231d2d510ba | race + vet passed, 94.7% statement coverage |

Plan: `0af10884fbe4378ee812bb237cfa8140a5089e5d8bb626b95ce667f7b0206b61`

Receipt: `3f6121e72978691ed4f5bb817872b48d980f2b4aa525769d4336b3a97bad81de`

Both scoped acceptances replayed; no attractor candidate was found. These are complementary tasks, **not** equivalent competitors or a causal experiment proving role protocols improve AI performance. The original evaluator verified operator-recorded JSON, not source-code tests. Scoped tests were actually run by the operator beforehand. Provider calls, token cost and agent wall-clock budget were not independently measured; no paid API was used.

Restore in a disposable clone (the bundle contains original worker and operator observation commits, based on the public repository's history):

```sh
base64 -d dogfood/roles/worldlines.bundle.b64 > /tmp/attractor-roles.bundle
git bundle verify /tmp/attractor-roles.bundle
git fetch /tmp/attractor-roles.bundle 'refs/heads/dogfood/roles-*:refs/heads/dogfood/roles-*'
attractor replay -repo . -receipt dogfood/roles/records/3f6121e72978691ed4f5bb817872b48d980f2b4aa525769d4336b3a97bad81de.json
```

The new `mise run roles-demo` is a **scripted** six-slot fixture with real Git snapshots and pinned evaluator executions. It shows that role boundaries, missing/contaminated slots, wrong reviewer judgment, staged scenario falsification and memory approval can be verified. It is not six independent model executions. The original cohort uses eight checker calls; a separate ambiguous-commit negative adds six calls (14 total in the fixture). Role and memory operations and replay themselves make zero checker calls. Nothing claims lower cost, higher success rate or hard isolation.

## Actual partial retrospective role review

The new role protocol was used to record a second, deliberately **incomplete retrospective** review. This was not a prospective six-agent experiment: the Builder candidate already existed, Navigator and Verifier records were operator-mediated, and no Theorist or Foresight submission was made. A fresh Astra 6.2 Ultra adversary received only its generated assignment projection and the assigned candidate checkout. Context separation was procedural, not technically attested.

The existing Experiment Kernel ran a pinned committed-file-presence checker against both actual worker commits: two executions, one pass (role model artifact present) and one fail (different memory component), with six missing treatment/sham/revert observations. The fixed counterfactual verdict was refuted by an already-passing baseline; this is not a causal test or a software-quality comparison. The independently rerun code tests above remain separate evidence. The new protocol retained the narrow verifier pass, missing hypotheses and scenario, unknown declared resource usage, and the actual adversarial fail challenge to interpreting labels as actor attestation. The final result is **blocked-by-observed-or-reported-failure**, not an adopted decision. The adversary's observation concerns the documented limitation of the pure declaration validator, not a claim that the typed CLI accepts fake evidence or that the code tests failed.

The exact selected role evidence graph, input artifacts and recorded output are under `retrospective/`. No external provider API was invoked. Verify the stored graph and compare the saved result without running any executable:

```sh
attractor role inspect -store dogfood/roles/retrospective/store \
  -id f18efea6afba68e0d3462308e8820fbaee410a065f54cd32c431c1c31756e063
attractor experiment replay -store dogfood/roles/retrospective/store \
  -id 28e7e21e97178d8ecc6769c17c8ae63de9378764d67941f3eeb7e3169ea4c10c
```

The original exact commits can be restored using the bundle above. No measured token usage or causal performance improvement is claimed. This record intentionally preserves a negative challenge and incomplete coverage rather than converting them to success.
