# Everyday work in Pi

After [installing the package](../README.md#pi-package), open interactive Pi and **ask normally**, e.g. `このバグを直して` or `Review this PR`. There is no additional submit, skill invocation or Go setup. Installing the extension enables this lightweight route in the TUI. The footer shows its state and current route. Your ordinary Pi send still goes to your selected model under your existing account and permissions.

The router looks for a small set of English/Japanese engineering requests. A software-specific signal is required as well as an action; generic writing requests like `履歴書の誤字を修正して` do not qualify. Exact GitHub PR URLs are recognized with review intent, without fetching them. On a match, the existing model requests receive a fixed workflow section (for example, reproduce → smallest causal fix → regression check). Your exact user message is not rewritten or copied into that section. The extension does not read files, select tools/models, spawn workers, run the check or publish anything. The model can act using its normal existing tools in response to **your request**. The suggestions are not enforcement or independent evidence. An unmatched prompt goes to Pi unchanged by this router; no classifier model runs. The recipe is projected into the provider-bound transcript, not stored as a session prompt.

- `/attractor auto`: inspect enabled state, override and last projected route's observed tool starts before any later user/custom message is delivered (not proof that checks passed). A queued input does not stop work already underway before delivery.
- `/attractor auto off` or `on`: change this session only. For a disabled startup default, launch `ATTRACTOR_AUTO=off pi`; no config file is written. A new/reloaded session reads the startup default again.
- `/attractor auto next review`: choose a recipe for the next eligible ordinary text turn that receives the projection (a veto leaves it armed). Available: fix, feature, perf, review, investigate. It does not send anything.
- No added guidance on RPC/print, extension-origin input, slash commands, explicit worksheet drafts, images, long/multiline inputs, or input identified by Pi as streaming/queued. A session load alone never launches work. The same request-time recipe remains available for tool continuations of the original user message. Pi can deliver steering and follow-up messages inside that same run: as soon as another user/custom message is delivered, Attractor stops projecting its recipe and stops attributing later tool starts to the original route, even when the text is identical or would otherwise match. No duplicate route is created. Earlier model responses and already-started operations cannot be undone; ordinary conversation history can still influence future behavior. This is advisory guidance, not a safety boundary. If another extension rewrites or removes the source message, occupies the same system section or requests an opaque full prompt replacement before the first provider request, the router fails closed. The status describes our projection, not proof that a downstream extension or provider transmitted it verbatim. Other extensions can also modify a turn.

### Optional editable worksheet

For an explicit preview, checkpoint or strict evidence handoff, type:

```text
/attractor ログイン画面の表示が遅い。計測して改善したい
```

This **prepares a reviewable work brief**, not a model request. The example selects the performance recipe: baseline on fixed inputs, change one bottleneck, repeat under the same conditions. Review the text in Pi's composer. Press Enter yourself to send it as a normal Pi turn with your existing model, permissions and charges, or clear the editor to operate the worksheet without sending anything. In RPC, Pi cannot read the client’s composer. Attractor instead emits the complete reviewable brief in a notification, never changes the composer, and never sends the draft. Copy it into a new user message yourself.

The first brief needs one slash invocation, no JSON, and no Go binary. The strict evidence commands still require the separately installed matching core. New tasks do not require six roles: the default is one normal Pi session. A suggestion to seek separate verification is **not** an independent reviewer. For independently assigned roles and replayable results, use the [strict workflow](operating-loop.md). No other session is launched by these commands.

The router uses small English and Japanese keyword rules, not a classifier service. It prioritizes review, performance, bug fix, feature, then a read-only investigation fallback. This is a starting point, not guaranteed intent recognition. Override a misclassification. If a goal begins with a reserved command name or quote, or includes CLI flags, write `/attractor goal <literal goal>`.

## One worksheet through review

| In Pi | What happens |
| --- | --- |
| `/attractor daily` | Show current route and controls. |
| `/attractor daily route review` | Choose fix, feature, perf, review or investigate. |
| `/attractor daily budget light` | Select light, standard or deep instructions. This neither changes the Pi model nor caps spend. Use Pi's native `/model` for the model/effort. |
| `/attractor daily check go` | Select a discovered verification lead for this task. Only regular root marker files are detected: go.mod, Makefile, mise.toml, package.json. Their contents are never loaded and no project command is executed. `none` clears selection. |
| `/attractor daily brief` | Rebuild the work draft with the selected recipe, model display and check. Review/execute project checks separately; marker presence is not a pass. |
| `/attractor daily note "Reproduced on empty input; add the regression next."` | Record a short operator-reported progress note. Not proof of work. |
| `/attractor daily pause "/private/dir/session.json"` | Write one new owner-only file (at most 8192 serialized UTF-8 bytes) in an existing trusted directory and clear active state only after success. Does not overwrite. Oversized checkpoints are rejected before file creation; shorten the note to retry. |
| `/attractor daily resume "/private/dir/session.json"` | Restore goal, note, route, preference and check in the same project after restart; no providers, commands, permissions, or prior results restored. Review against current code. |
| `/attractor daily observe --store STORE --id RESULT --commit SHA` | Read a selected saved artifact result through the Go core; require a completed result for exactly that commit, not an attempt or unrelated SHA. No new test. |
| `/attractor daily pr` / `daily lesson` | Prepare (but do not send) a PR-description or learning-hypothesis prompt. Includes only the selected saved result's ID, commit and judgment, or explicitly unknown. No remote write, merge, or memory adoption. |
| `/attractor daily discard` | Drop only the in-memory worksheet; deliberately saved checkpoints and evidence are untouched. |

A brief in the TUI editor or RPC notification is not saved by pause. Capture outstanding work in the note; use Git and Pi's own session handling for code/chat. A checkpoint is unencrypted, is **not** part of the content-addressed evidence store, and should neither be committed nor shared. Only resume files you own and reviewed. Trust the destination directory and its ancestors; file permissions do not protect against your own account. One worksheet lives in the extension instance; switching Pi sessions/projects or reloading can discard it. A new goal cannot silently replace an active one.

A selected artifact result records saved claims about its own contract at its exact SHA. Selecting that SHA is not proof the contract covers the worksheet or that the working tree still matches. Never infer release readiness, a cost ceiling, or a measured improvement from a prepared brief. Review, PR publication and explicitly scoped memory adoption remain separate decisions.


## Reproduce the entry-point check

Run `mise run pi-verify` on Linux. The suite installs the local package and a pinned Git fixture into separate disposable profiles. It exercises a non-mutating draft notification in actual Pi 1.12.0 RPC with an existing unsent client draft, a private pause and fresh-process resume, a wrong-commit rejection and a separate core-checker receipt. Through a clean host it then observes zero requests while preparing a review brief, and exactly one HTTP request containing that unchanged brief after the simulated operator explicitly submits it to a **loopback-only** responder. This is a transport and UX check, not a measurement of live model quality, spend, or macOS terminal rendering.

The Linux `pi-verify` suite also types 20 ordinary prompts and session controls into a real Pi terminal (util-linux `script`) against a credential-free localhost model fixture. It observes exactly 24 HTTP requests, including four native read-tool continuations of a disposable fixture file. It checks exact user text, selected model and tool declaration, routes and pass-through requests (including Japanese writing requests), steering and follow-up delivery while streaming, scoped tool-start counts, resumption without saving the recipe or making an extra request, and both extension load orders for a full native prompt override. It does not measure model quality, billing, or macOS behavior.
