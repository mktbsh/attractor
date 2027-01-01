# Everyday work in Pi

After [installing the package](../README.md#pi-package), open Pi in a project and type:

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
