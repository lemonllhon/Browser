# AI RPA Multimodal Conversation

## TaskIntentDraft

- Requested outcome: add `始终允许` screenshot policy and make RPA Assistant a persistent multimodal conversation that supports text, uploads, clipboard images, historical image references, Generate, and automatic repair.
- Scope: AI settings, conversation UI/state, image attachment persistence, request-scoped authorization, multi-image provider payloads, retention/erasure, IPC, tests, and packaging.
- Non-goals: model image generation, sending all historical images automatically, direct model execution, cloud attachment sync, attachment inclusion in backups, or a general-purpose AI framework outside RPA Assistant.
- Success evidence: policy semantics are enforced end to end; text and selected images reach both provider protocols; references survive restart while retained; clear/expiry/downgrade remove ciphertext and metadata; existing patch/repair/run authority remains unchanged.
- Stop: done, needs-verification, blocked, or scope-exceeded.

## BaselineReadSetHint

- `docs/aegis/specs/2026-08-29-ai-rpa-assistant-design.md`
- `docs/aegis/plans/2026-08-29-ai-rpa-assistant-05-generation-ui.md`
- `docs/aegis/plans/2026-08-29-ai-rpa-assistant-06-repair-release.md`
- Existing provider settings, Assistant orchestrator, screenshot authorization, session store, backup-exclusion, and provider adapter contracts.

## BaselineUsageDraft

- Required baseline refs: approved AI Assistant design and implemented Plans 5-6 boundaries.
- Acknowledged before design: one-request screenshot grants, local-private session retention, backup exclusion, Runner-only execution, and raw snapshot non-persistence.
- Design delta: user-approved persistent encrypted image attachments and multi-turn RPA conversation supersede the prior screenshot-only/raw-image-non-persistence behavior for explicitly authorized attachments.
- Missing refs: none blocking design update.
- Decision: update existing owner specification, then user review.

## TaskStartSnapshot

- Branch: `wails3reactsqliteprotocol`.
- HEAD: `7b9a7fb`.
- Worktree already contains the completed, uncommitted AI RPA run-readiness fix and its work record; this task may later overlap Assistant hook/tests but must preserve those changes.
- No implementation source edit has been made for multimodal conversation.

## ImpactStatementDraft

- Affected owners: provider settings, Assistant UI/state/orchestrator, provider message contract, local-private store, attachment encryption/key lifecycle, retention/erasure, backup guards, and IPC.
- Preserved invariants: selected images only; request-bound outbound authority; no provider/Runner direct calls from UI; no image bytes in logs/events/backups/cloud; explicit patch application and run authorization remain.
- Persistence boundary: one encrypted attachment owner linked to existing Assistant sessions; no parallel conversation history or fallback plaintext store.
- Architecture review required: yes, for persistence, encryption, provider contract, and privacy changes.

## Anti-Entropy Decision

- Path: additive canonical-owner change; no live-state deletion is authorized.
- Existing sessions remain readable and gain no synthetic attachments.
- New attachment metadata/ciphertext is owned only by the local-private Assistant store; session deletion/expiry is the sole cascade owner.
- Any cleanup of existing live session data remains confirmation-first and outside this design approval.
