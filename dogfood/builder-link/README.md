# Explicit linked Builder artifact provenance

The baseline main `b1cfdc2cd448a11f7e612937aea2df1aa025f394` sealed a fixed comparison plan `cc0674734157950c3b2f93b3c0f9f38a1de193b7c2e811fb6545717e41b58cb6` before the paired fixture. It generates a real controller artifact on the synthetic repository, exports and imports an actual private Git bundle, verifies the import, and completes all six explicit role slots. The checker really runs; the agent declarations and usage values are scripted. There is no actual provider or independent AI in this fixture.

The established manual commit-only route intentionally does not claim controller provenance. In the baseline, the operator explicitly verified the controller's receipt and imported its candidate first, then submitted the candidate commit without a receipt reference. The same final close replayed byte-identically after removing the separate controller receipt. This is a meaningful missing connection when an operator intends to preserve a durable chain from a controller-created artifact to its review, not a flaw in manual submissions.

The challenger reuses that exact candidate, original frozen role plan/contract, checker, and preceding stage-two close, and explicitly fills the Builder submission's optional `evidence` with the successful schema-2 controller receipt. The actual submit command verifies the imported candidate again (base/tree, direct parent, allowed path roster/mode/blob hashes). It creates a distinct Builder submission, stage-three close, review open, and independent artifact observation, not a modification of the original branch. The selected review roles receive only the original narrow claims plus the exact controller receipt digest; not its raw Git bundle. The operator still decides state, reads, usage, judgment and the selected cohort.

| Path | Checker launches on the exact candidate | Judgment / selected role close | Removal of controller receipt |
| --- | ---: | --- | --- |
| Commit-only | 1 | pass / eligible-for-human-review | same byte-identical result |
| Explicit receipt-linked | 1 | pass / eligible-for-human-review | rejects linked artifact/close |

Missing and corrupted receipt data reject the exact linked root; restoration permits identical replay. The untouched manual branch still replays after both negative manipulations. A rehashed receipt graph that claims a different observed candidate tree is structurally inconsistent with its linked Builder receipt and is rejected, even though its new outer hashes are correct. The actual CLI fixture also rejects a missing import, wrong candidate ID, unrelated evidence type, missing receipt, unknown failed controller receipt, and cross-stage observation reuse; none invokes a checker. Unit tests separately reject a historical schema-1 receipt as new controller-linked evidence, wrong view/commit/role, grant-only substitution, and unauthorized evidence fields. The real Pi RPC smoke exports the selected linked Verifier view and only the verified metadata and scoped observation, not raw candidate/bundle contents; no evaluator/model launch in slash handling.

This tests **structural dependency**, not the authenticity, time, identity or authority of a submitted claim. Rehashed, internally consistent false declarations are not authenticated. Git verification proves the selected local imported objects and recorded diff at the real submission/observation entrypoints; the offline verifier only reconstructs typed claims. Both real checks pass; the v1 operator-observation criterion marks manual as not meeting the optional durable-provenance goal, not as an invalid artifact or failed test. No auto submission, approval, promotion, model billing, speed/quality gain or causal superiority is implied.

## Run and inspect

```sh
mise run builder-link-demo
# For actual paired baseline/challenger binaries (same fixture):
bash examples/roles/artifact-demo.sh /path/to/old-attractor /tmp/new-link-fixture all
bash examples/roles/builder-link-demo.sh /path/to/new-attractor /tmp/new-link-fixture link
```

The exact measured roots are in [measurement.json](measurement.json). [Driver](driver) stores the actual synthetic evidence graph (including negative case records); [fixture bundle](fixture.bundle.b64) contains the candidate and its exact prerequisite. Restore read-only claims with a separate private store; this runs no checker:

```sh
(umask 077
 tmp=$(mktemp -d)
 trap 'rm -rf "$tmp"' EXIT
 mkdir "$tmp/store" "$tmp/repo"
 cp dogfood/builder-link/driver/*.json "$tmp/store/"
 base64 -d dogfood/builder-link/fixture.bundle.b64 > "$tmp/base.bundle"
 git init --template= "$tmp/repo"
 git -C "$tmp/repo" fetch "$tmp/base.bundle" refs/heads/candidate:refs/heads/candidate
 m=dogfood/builder-link/measurement.json
 receipt=$(jq -r .builder_receipt "$m")
 linked=$(jq -r .linked.close "$m")
 manual=$(jq -r .manual.close "$m")
 attractor role worker-builder-verify -store "$tmp/store" -id "$receipt" -repo "$tmp/repo"
 attractor role inspect -store "$tmp/store" -id "$linked"
 attractor role artifact-inspect -store "$tmp/store" -id "$(jq -r .linked.result "$m")"
 mv "$tmp/store/$receipt.json" "$tmp/removed.json"
 if attractor role inspect -store "$tmp/store" -id "$linked"; then exit 1; fi
 attractor role inspect -store "$tmp/store" -id "$manual"
)
```

The sealed v1 comparison and operator observation binding receipt `6b6b98906f905de54c268c895aa6d5cc9d48f8a1306e5f0b9e48746d8a41c089` are in [records](records), and both observation commits in the incremental bundle. Replay checks the observed criterion JSON not source tests, authorship or agent quality.

```sh
# Inside a disposable clone with prerequisite main b1cfdc2:
base64 -d dogfood/builder-link/worldlines.bundle.b64 > /tmp/attractor-builder-link.bundle
git bundle verify /tmp/attractor-builder-link.bundle
git fetch /tmp/attractor-builder-link.bundle 'refs/heads/dogfood/builder-link-*:refs/heads/dogfood/builder-link-*'
attractor replay -repo . -receipt dogfood/builder-link/records/6b6b98906f905de54c268c895aa6d5cc9d48f8a1306e5f0b9e48746d8a41c089.json
```
