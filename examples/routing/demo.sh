#!/usr/bin/env bash
# Usage: bash examples/routing/demo.sh /path/to/attractor /new/output/directory
set -euo pipefail
bin="$(realpath "${1:?pass the built CLI path}")"
root="$(realpath -m "${2:?pass a new directory}")"
mkdir -m 700 "$root"
repo="$root/router"
git init -q "$repo"
git -C "$repo" config user.name "Attractor demo"
git -C "$repo" config user.email "attractor@example.invalid"
git -C "$repo" config commit.gpgSign false
printf '%s\n' '{"routes":{"/live":{"status":404}}}' > "$repo/routes.json"
git -C "$repo" add routes.json
git -C "$repo" commit -qm baseline
base="$(git -C "$repo" rev-parse HEAD)"
cat > "$root/plan.json" <<EOF
{
  "schema": 1, "task": "Make /live return 200 without changing the public route name.", "base": "$base",
  "checks": [{"id":"health","path":"routes.json","pointer":"/routes/~1live/status","equals":200}],
  "concepts": [{"id":"health-convergence","version":1,"definition":"Distinct routes to a fix leave the same observable health-contract failure.","check":"health","min_strategies":2,"refutation":"A passing baseline is a counterexample to inevitability. Below two matching failures there is no candidate."}],
  "slots": [
    {"strategy":"cache","approach":"Change route caching"},
    {"strategy":"retry","approach":"Change retry policy"}
  ]
}
EOF
plan="$("$bin" seal -plan "$root/plan.json" -out "$root/records" | jq -er .plan)"
# This deterministic executable implements the same protocol as a local AI adapter.
cat > "$root/worker" <<'WORKER'
#!/usr/bin/env bash
set -euo pipefail
strategy="$(jq -er .slot.strategy)"
case "$strategy" in
  cache) jq '.cache_ttl_seconds=30' routes.json > updated.json ;;
  retry) jq '.retry_count=2' routes.json > updated.json ;;
  *) exit 2 ;;
esac
mv updated.json routes.json
git add routes.json
git commit -qm "$strategy policy"
WORKER
chmod 700 "$root/worker"
for s in cache retry; do
  "$bin" brief -plan "$plan" -strategy "$s" > "$root/$s-brief.json"
  "$bin" dispatch -repo "$repo" -plan "$plan" -strategy "$s" -adapter "$root/worker" -out "$root/worker-$s" -allow-agent > "$root/binding-$s.json"
done
cache="$(jq -er .cache "$root/binding-cache.json")"
retry="$(jq -er .retry "$root/binding-retry.json")"
jq -s 'add' "$root/binding-cache.json" "$root/binding-retry.json" > "$root/control-bindings.json"
control_receipt="$("$bin" run -repo "$repo" -plan "$plan" -bindings "$root/control-bindings.json" -evidence "$root/records" | jq -er .receipt)"
jq -e '.attractor_candidates|length==1' "$control_receipt" >/dev/null
printf '%s\n' '{"strategy":"route","approach":"Correct one route entry","intervention":{"control":"cache","path":"routes.json","hypothesis":"The hard-coded health status causes the failure independent of caching."}}' > "$root/intervention.json"
plan="$("$bin" extend -repo "$repo" -receipt "$control_receipt" -slot "$root/intervention.json" -out "$root/records" | jq -er .plan)"
"$bin" fork -repo "$repo" -base "$cache" -out "$root/treatment" route
jq '.routes["/live"].status=200' "$root/treatment/route/routes.json" > "$root/updated.json"
mv "$root/updated.json" "$root/treatment/route/routes.json"
git -C "$root/treatment/route" commit -qam 'Correct declared route status'
route="$(git -C "$root/treatment/route" rev-parse HEAD)"
jq -n --arg c "$cache" --arg r "$retry" --arg t "$route" '{cache:$c,retry:$r,route:$t}' > "$root/bindings.json"
receipt="$("$bin" run -repo "$repo" -plan "$plan" -bindings "$root/bindings.json" -evidence "$root/records" | jq -er .receipt)"
"$bin" replay -repo "$repo" -receipt "$receipt" > "$root/replay.json"
jq -e '.attractor_candidates[0].strategies==["cache","retry"] and .comparisons[0].outcome=="recovered" and .lines[2].assessment=="eligible-for-human-review"' "$root/replay.json" >/dev/null
jq '.concepts[0] | .version=2 | .min_strategies=3' "$root/plan.json" > "$root/proposed-concept.json"
"$bin" propose -repo "$repo" -receipt "$receipt" -concept "$root/proposed-concept.json" -why 'Try a more conservative threshold in a future experiment.' > "$root/proposal.json"
jq -e '.status=="pending-human-review" and .replaces==1' "$root/proposal.json" >/dev/null
test "$(git -C "$repo" rev-parse HEAD)" = "$base"
printf 'Evidence: %s\n' "$receipt"
jq '{observations:[.lines[]|{strategy,assessment}],attractor_candidates,comparisons}' "$root/replay.json"
