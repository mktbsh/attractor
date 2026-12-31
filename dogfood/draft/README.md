# Typed draft declaration ergonomics

The baseline Attractor from `52cd7144fdc7bd651d7b7eb3a1d95e45e1779a96` sealed a scoped comparison before its final execution (plan `39d96b4e766e17af80130fbf8b1111f5b5bce747b41b91e70306289b76412ad7`). The fixed criterion: at most four explicitly changed Navigator top-level fields, untouched draft rejected, and exact completed submission/assessment retained. This is a deterministic replay of four archived actual declarations, not a human typing test.

The old route required explicitly constructing 14 top-level fields per declaration (including blank/default fields and the usage object). The draft route required changing only values that differ from the safe starting template:

| Role | Manual assignments | Draft field edits |
| --- | ---: | ---: |
| Navigator | 14 | 4 |
| Builder | 14 | 5 |
| Verifier | 14 | 6 |
| Adversary | 14 | 5 |
| Total | 56 | 20 |

That is 64.3% fewer top-level field assignments/edits in this specific scripted construction. The exact submission digest and assessment matched for all four, and untouched drafts were rejected without additional evidence objects. Draft path wall time was higher in this run because it includes generation and an intentional rejected submission, i.e. more CLI processes; the raw measurements report it explicitly, with no speed or token-cost claim. The previously missing analysis roles remain missing; this replay does not generate their ideas or observations.

Reproduce using two trusted binaries. Restore the original component worker bundle first, as described in [dogfood roles](../roles/README.md), so the core can verify the Builder commit:

```sh
node examples/roles/measure-draft.mjs /path/to/old-attractor /path/to/new-attractor dogfood/roles/retrospective/store .
```

Only frozen assignment identity, role kind and known exact reviewer artifact are copied. No model was called; no evaluator was run. The operator must provide explicit read disclosures, state, claim and role-specific fields. Unknown usage is null. The baseline harness verifies the operator-written record, not human time, identity or costs.

Receipt `0e4815fc2ab6024743271a0dfd01ed19424ae68f267e2e531a13153ab9cba179`: manual failed the at-most-four criterion; template was eligible for human review. There were no attractor candidates. The branches are operator observation records, not independent AI development strategies.

Restore the record branches in a disposable clone:

```sh
base64 -d dogfood/draft/worldlines.bundle.b64 > /tmp/attractor-draft.bundle
git bundle verify /tmp/attractor-draft.bundle
git fetch /tmp/attractor-draft.bundle 'refs/heads/dogfood/draft-*:refs/heads/dogfood/draft-*'
attractor replay -repo . -receipt dogfood/draft/records/0e4815fc2ab6024743271a0dfd01ed19424ae68f267e2e531a13153ab9cba179.json
```
