# TodoCheckpointDraft

- Completed: inspected current two-value screenshot policy, one-image Provider contract, request-scoped screenshot grant, Assistant/repair UI, and redacted session persistence.
- Completed: user confirmed Generate and automatic repair scope, upload/paste support, historical image references, and cross-restart references.
- Completed: user approved the encrypted local-private attachment-store design.
- Completed: synchronized policy, UI, conversation, provider, authorization, encryption, retention/erasure, migration, and verification contracts into the existing AI Assistant design specification.
- Completed: self-review removed the stale `vision` deferral and made filesystem erasure tombstone-driven rather than claiming cross-resource atomic deletion.
- Completed: user approved the recommended design and explicitly asked to start implementation.
- Completed: wrote and self-reviewed Plan 7, including execution readiness, compatibility, migration, and verification boundaries.
- Completed: Task 1 — `ask` / `always` / `never` now round-trips through settings, UI, IPC, validation, and inference gating.
- Evidence: focused Go tests passed for provider settings/proto IPC; focused Vitest passed 31 tests (pre-existing React `act(...)` warnings remain non-failing).
- Completed: Task 2 — internal Provider/inference requests now carry ordered image slices; both protocols emit every image in order; validation enforces 4 images, 2 MiB each, 8 MiB aggregate.
- Evidence: focused Task 2 tests and the full `backend/internal/rpaassistant/...` suite passed; repository search found no retained Go `.Image`/`Image:` single-image field references.
- Completed: Task 3 — schema v4, AES-GCM attachment/message persistence, dedicated credential reference, restart reads, memory-only retention-off behavior, session-scoped dedupe/quota, ciphertext erasure tombstones, and startup staging reconciliation are implemented.
- Evidence: focused attachment/message/retention/migration/secret/erasure tests passed, including restart, tamper, wrong-key, plaintext-database canary, memory-only, clear-history file erasure, and staging cleanup.
- Completed: Task 4 — one image authorization owner now resolves transient screenshots and durable/memory-only attachments into an exact ordered, digest-verified, one-use grant bound to session/request/snapshot.
- Evidence: mixed screenshot/upload/paste authorization order, wrong-session failure, one-use consumption, Generate clarification reuse, and Repair regressions passed.
- Completed: Task 5 — typed binary IPC now covers upload/list/load, message append/list, image grant issue/revoke, and Generation/Repair image-authorization fields; runtime owns one attachment service wired to the persistent store and OS credential store.
- Evidence: Go attachment codec/backend handler tests passed and the complete frontend TypeScript check passed.
- Completed: Task 6 — upload/paste/history selection, automatic latest-session reopen, metadata-only image placeholders, stale-workflow suppression, and Generate/Repair policy-aware image grants are implemented.
- Completed: Task 7 — non-mutating Chat, expiry and immutable workflow boundaries, authorization lifetime/capacity, workflow-bound metadata authentication, bounded prior conversation, future-schema refusal, full local tests, Windows build, packaged smoke, and independent-review remediation are implemented.
- Completed: follow-up regression — plain Chat now ignores an unrequested selected-profile page, including invalid URLs and empty canvases; Create/Modify and explicit screenshots retain strict page validation.
- Completed: follow-up image regression — attachment-only grants no longer fail against an independent page snapshot; screenshot grants still require exact snapshots; conversation images preserve aspect ratio and support click-to-enlarge preview.
- Evidence: see `90-evidence.md`; 61/229 Vitest, 18 Playwright, full Go, vet, race, production build, and packaged smoke passed.
- Active: none.
- Next: optional paid-model, real-site, and macOS/Linux release evidence when separately authorized/available.
- Blocked on: none.

## DriftCheckDraft

- Intent: aligned.
- Compatibility: additive settings/IPC/store evolution; existing workflows and Runner remain untouched.
- New owner/fallback: one required attachment owner; no fallback plaintext or duplicate history owner.
- Persistent-state deletion: none authorized.
- Decision: local implementation complete; preserve the combined uncommitted run-readiness and multimodal changes for user review.

## TaskStartSnapshot

- Workspace: `C:/Users/Lemon/Desktop/Trace-Browser`.
- Branch: `wails3reactsqliteprotocol`, HEAD `7b9a7fb4d0f43a88ab62ded3dae650d1fcffde2a`.
- Upstream divergence: ahead 25, behind 0.
- Staged changes: none.
- Active Git operation: none.
- Worktrees: main workspace plus the pre-existing `feat/fingerprint-v2-full-adaptation` worktree.
- Existing dirty state: the prior AI/RPA run-readiness fix plus this feature's specification/plan/work records; these changes are in scope and must be preserved.
