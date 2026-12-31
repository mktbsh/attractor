# Dogfood: building the Experiment Kernel

The existing Attractor binary at main `5ec016f8b5e10696407a5faab0cdf63e1b0b3f21` (Go 1.27.5 via mise) sealed the development plan before dispatching genuine Astra workers through manual, isolated Git worktree assignments.

| Component | Worker commit | Independent operator rerun |
|---|---|---|
| Evidence DAG | 5070fed05048ee962c02e6465649081d6b20b75d | `go test -race -count=1 -cover ./internal/evidence` and vet, exit 0; 89.9% statement coverage |
| Counterfactual comparison | 4e9d83ab62c13eb072251fece06785e9f2cb75c9 | `go test -race -count=1 -cover ./internal/counterfactual` and vet, exit 0; 100% statement coverage |

These are complementary component roles, **not competing implementations**. The operator independently inspected and tested each, then added the observation JSON in separate commits. The baseline v1 harness grouped neither as a failure and reproduced the exact receipt: both component scopes were accepted for human review, no attractor candidate. This validates the mechanisms of sealed brief / worktree / observation / replay; it does not independently prove full system acceptance or statistical causality. No external model CLI, networked paid model, or provider API call was made.

Plan ID: 0cfdcfc7b096795dda6932c82558b06e15c53d40d52052cf514d46fe70759ea5.
Receipt ID: add2069db13b1eedaf538a04d54fca34bdde355bc14ec2226d7335273d45373f.

The incremental Git bundle contains the two worker commits and separately created observation commits. Restore in a disposable clone with:

```sh
base64 -d dogfood/kernel/worldlines.bundle.b64 > /tmp/attractor-kernel.bundle
git bundle verify /tmp/attractor-kernel.bundle
git fetch /tmp/attractor-kernel.bundle 'refs/heads/dogfood/kernel-*:refs/heads/dogfood/kernel-*'
attractor replay -repo . -receipt dogfood/kernel/records/add2069db13b1eedaf538a04d54fca34bdde355bc14ec2226d7335273d45373f.json
```

This exact replay was independently reconstructed in a disposable clone. The new integrated `experiment` fixture separately assesses four-arm predictions, no-exec integrity verification, explicit re-execution, missing and negative trials, modified inputs and tampered graph; those outcomes are not inferred from the two individual worker tests. The covered fixture lacks an OS sandbox, live authenticated provider calls, production-scale experiments, and financial accounting. Those remain future work.
