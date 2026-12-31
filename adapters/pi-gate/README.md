# Independently admitted synthetic Pi requests

[The hook characterization](../pi-admission/README.md) demonstrated why a
Pi extension exception is **not** a hard provider admission boundary. This
follow-up deliberately stops short of a live proxy. A standalone Go stdlib
loopback server sits in a separate process from the real Pi 1.12.0 CLI and
has **only** a fixed in-process synthetic response function. There are no
upstream URLs, API credentials, external inference, remote execution or
arbitrary model/provider dispatch. "Forward" means entering that function,
not sending a model request to a real service.

For each disposable trial, the operator emits a bounded exact JSON
contract, supplies its SHA-256 and starts a fresh local gate. The gate
counts every HTTP handler arrival; up to the arrival cap may be considered
for admission. It reserves declared Content-Length bytes before reading,
rejects unknown/chunked lengths, limits per-request/cumulative body bytes
and never refunds reservations after malformed input, interruption or
failed responses. The forward reservation and synthetic response start
are decided under a mutex, including 429/retry consumption. Time and
byte caps plus exact method/path/auth-placeholder/model/prompt/message
shape checks precede admission. No unknown tool/custom route does work.
The service listens on a numeric IPv4 loopback port only. Status comes
from stdout at shutdown (the controller controls stdin), not an
unaccounted HTTP request.

A digest binds the supplied contract bytes; it is not a signed grant or
proof of operator identity. The runner uses fixed synthetic inputs and
no user data. The temporary process can lose state if it crashes;
there is no crash-safe multi-process ledger. HTTP malformed transport
frames rejected by the standard library before the handler are outside
handler counts. Arrival, byte reservation and time caps constrain
admission to the synthetic responder, not all possible traffic delivered
to the socket or an already in-flight write. Rejected handler arrivals
are counted even beyond the admission cap.

```sh
mise exec -- go test -race ./adapters/pi-gate -v
mise exec -- go build -o /tmp/fixture-gate ./adapters/pi-gate
mise exec -- npm ci --prefix pi/verify --include=dev --ignore-scripts --no-audit --no-fund
mise exec -- node adapters/pi-gate/pi.mjs /tmp/fixture-gate
```

The actual client fixture repeats the three observed hook-throw
fail-open scenarios and the abort scenario through an independent
admission process. It also compares a permitted versus refused retry.
Go regression cases exercise concurrent reservations, malformed messages,
invalid source/protocol/length, partial body and deadline conditions.

This is strictly a synthetic characterization and admission mechanism:
no hard monetary or model-token budget, durable authorization, OS
egress isolation or external provider identity is claimed. A real
authorized provider gateway would additionally need authenticated scoped
grants, enforceable OS/network policy (preventing direct provider access),
durable all-actor atomic reservations using defensible charge bounds,
complete provider reconciliation and actual safe model access on both arms.
Keep the live [benchmark plan](../harbor/README.md) nonready.
