# Dogfood: execution capsule, trajectory and concepts

Main `e48d9e2443217c0fe6e5fd3846c94f1d4620b0a0` built through mise Go 1.27.5 was used to seal a real Attractor plan before the two actual Astra component workers were dispatched manually into separate Git worktrees. The integrator implemented capsule and CLI integration.

| Scope | Independent candidate | Operator independent rerun |
| --- | --- | --- |
| Pure trajectory analysis | 5402f1a9badf00f2b97ed03d3f64b7c308fa7858 | race + vet passed; 100.0% statement coverage |
| Concept AST + immutable registry | 38b3faa6d8700ef49630f17d2ff46bf9126c02e8 | race + vet passed; 95.0% statement coverage |

The operator separately added each scoped acceptance observation. The original harness run and exact replay returned both components eligible for human review, no attractor candidate. They are complementary components, not interchangeable competitors and not evidence of a common causal structure or completion of the integrated work. No live authenticated provider CLI or paid API call was made.

Plan: 56a0d9aef9b30b94156006441d8aeb9edcd0dd0cdbc12305b66ecd836bc55d65
Receipt: ce7bfe27d78d2d18b9ad7fd14f3122bedcf79e3ffce6c1669a624d2457118d20

Restore the exact worker and operator observation commits in a disposable clone:
```sh
base64 -d dogfood/capsule/worldlines.bundle.b64 > /tmp/attractor-capsule.bundle
git bundle verify /tmp/attractor-capsule.bundle
git fetch /tmp/attractor-capsule.bundle 'refs/heads/dogfood/capsule-*:refs/heads/dogfood/capsule-*'
attractor replay -repo . -receipt dogfood/capsule/records/ce7bfe27d78d2d18b9ad7fd14f3122bedcf79e3ffce6c1669a624d2457118d20.json
```

Restoration and exact replay were verified on a separate clone. The new integrated CLI tests use actual experiment receipts to derive temporal states and concept decisions. The native capsule fixture uses a hashed util-linux prlimit launcher and observes its resource limits; the development VM denied the attempted untrusted namespace setup. This is explicit trusted-local execution, not secure OS isolation for candidate code.
