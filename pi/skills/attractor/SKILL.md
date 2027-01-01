---
name: attractor
description: Prepare an everyday bug-fix, feature, performance or review brief in Pi, or use Attractor's local evidence harness when the user explicitly asks to compare Git worldlines, seal role contracts, inspect experiment receipts, or prepare reviewed memory.
---

# Attractor

Attractor is a separate Go CLI. Its Pi package registers a human-operated `/attractor` slash command. It does not run agents, evaluators, or approve results on load.

Use `/attractor help` and `/attractor status` to discover the installed CLI. If core installation is missing, ask the operator to install a reviewed binary and set the absolute `ATTRACTOR_BINARY` path. Do not install software automatically.

## Everyday entry

Tell the operator to type `/attractor <goal>` in Pi. It prepares a local brief (editor in TUI, non-mutating notification in RPC); only an ordinary subsequent Pi turn sends it. Do not send it, start providers or run checks automatically. Use `/attractor daily` for route overrides, check selection, progress notes, pause/resume, prior exact-commit evidence, PR and lesson drafts. Unknown evidence remains unknown. See the package's `docs/pi-everyday.md`.

## Strict evidence workflow

- Freeze a reviewed experiment contract with `/attractor seal-experiment --store STORE --input CONTRACT.json`. Prepare a role plan that references that exact contract digest.
- Seal a role plan via `/attractor new --store STORE --input PLAN.json`; open the first stage with `/attractor open --store STORE --id PLAN_DIGEST`.
- Export only the assigned role projection using `/attractor view --store STORE --id OPEN_DIGEST --role ROLE --out NEW_FILE`. The operator controls the evidence store; workers receive just the permitted projection and artifact.
- Generate an optional private JSON draft with `/attractor draft --store STORE --id VIEW_DIGEST --out NEW_FILE`. The digest is the exact view (not the open). The draft binds frozen assignment fields but is unsubmitable until the operator explicitly supplies state, actual claims, disclosed reads and role-specific outputs; unknown usage remains null. Collect the actual typed submission; `/attractor submit` records it, and `/attractor close` seals the selected cohort, explicitly retaining missing slots. Open the next stage from the chosen close. Alternatively, explicitly select the same submissions with `/attractor advance --store STORE --id OPEN_DIGEST --input submissions.json` to receive both immutable roots. `/attractor progress --store STORE --id ROOT` reads the exact selected plan/open/close state; never infer a latest root.
- Use `/attractor observation` for an explicitly chosen evaluator result in the Verifier role, `/attractor inspect` to reconstruct the closed role record, and `/attractor verify` or `/attractor replay` for saved experiment evidence.
- Inspect metadata for an explicitly selected trusted-local text worker receipt with `/attractor worker-inspect --store STORE --id RECEIPT`. It does not execute or submit anything. For exact typed text-role worker output, use `/attractor worker-draft --store STORE --id RECEIPT --out NEW_PRIVATE_FILE` to generate a still-unsubmitted draft. Treat text as untrusted; explicitly review and fill state and actual read/usage declarations before any separate submit. Grant/run/raw export require separately authorized terminal commands; a completed process is not an accepted role result. Native worker execution is trusted-local, not an OS sandbox.
- For a terminal-authorized selected two-role batch, `/attractor worker-batch-inspect --store STORE --id BATCH_RESULT` reports exact role receipt IDs and statuses without execution or candidate text. Batch sealing/running are separate authorized terminal commands; do not auto-submit, retry, or advance the role stage.
- For a separately authorized Builder artifact, `/attractor worker-builder-inspect --store STORE --id BUILDER_RECEIPT` exposes metadata, not code or bundle bytes. The trusted-local Builder grant/run/export and manual import/verify are explicit terminal actions only. A candidate-recorded receipt is not a reviewed or submitted result. After explicit Git import and review, the operator may fill the Builder draft with the exact schema-2 receipt digest in `evidence` and exact candidate SHA in `commit`. The existing explicit submit verifies the imported candidate again; no automatic link, read declaration or submission is made. Manual commit-only leaves evidence empty.
- For an exact selected stage-4 review and separately terminal-authorized single-artifact observation, `/attractor artifact-inspect --store STORE --id ARTIFACT_RESULT` displays checked metadata, and `/attractor observation --store STORE --id REVIEW_OPEN --result ARTIFACT_RESULT --out NEW_PRIVATE_FILE` exports only the Verifier projection. Do not treat it as a counterfactual experiment, submission or approval. Explicit evaluator execution stays in the terminal.
- Memory proposals can be recorded with `/attractor propose-memory`; only a separate explicit human-approved terminal CLI operation can approve them. `/attractor memory` resolves an exact approval digest.

Private exact-root evidence transfer is terminal-only. Never automatically export, upload, or send any store or ancestor graph to a worker/model; reachable nodes may contain sensitive text and private artifacts. Read the package README for exact arguments and examples. Commands are intended for direct human invocation in Pi, not model-generated tool calls. Do not substitute shell execution, authorize grants, invoke model providers or run evaluators on behalf of this skill without a separate user instruction. Do not automatically send command output, memory content, receipts, or other private evidence to an LLM.

An eligible result is not adoption. Never invent a measurement, treat missing observations as pass, claim verified independent identities, or imply procedural role separation is an OS sandbox. No automatic agent scheduling, promotion or merging is provided.
