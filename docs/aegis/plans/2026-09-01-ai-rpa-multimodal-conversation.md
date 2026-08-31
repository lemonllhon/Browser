# Plan 7: Persistent Multimodal RPA Assistant

**Goal:** Add `ask` / `always` / `never` image policy, persistent encrypted Assistant images, upload/paste/history references, ordered multi-image Provider requests, and identical Generate/Repair behavior without changing patch admission or Runner authority.

**Architecture:** The existing local-private Assistant store remains the single conversation authority. New message and attachment metadata live in its SQLite schema; ciphertext lives in a backup-excluded sibling root and is encrypted by a dedicated OS-credential key. The existing screenshot authorization owner is generalized into one request-scoped image authorization service. Provider adapters consume ordered image arrays. Frontend state holds attachment metadata only and uses typed IPC for bytes, grants, and conversation recovery.

**Tech Stack:** Go, SQLite, AES-GCM from Go stdlib, existing `secretstore`, binary proto IPC, React/TypeScript, Vitest, Wails 3.

**Baseline/Authority Refs:** `docs/aegis/specs/2026-08-29-ai-rpa-assistant-design.md` sections 5.4, 6, 8.6, 10.0, 14-19, 21-22; Plans 2, 5, and 6; ADR 0002; `CONTEXT.md` transient `ElementRef` boundary.

**Compatibility Boundary:** Existing workflows, patch validation/admission, trial permits, Runner, run history, and provider secrets remain unchanged. Existing Assistant sessions load with zero attachments/messages. No image bytes, plaintext conversation, attachment key, ciphertext locator, or local path enters logs, events, workflow storage, exports, full backup, or cloud backup.

**TDD Route:**
- Mode: off.
- Decision: skipped.
- Strict authority: not applicable.
- Test posture: minimum implementation with focused post-change regression and boundary tests.
- Reason: user did not request strict TDD; the existing project route is off.
- Verification: focused Go/TS tests after each batch, then frontend production build, Windows package build, packaged smoke, backup canaries, and independent review.

## Planning Readiness

### Requirement Ready Check

- Requirement source refs: approved 2026-09-01 addendum in the existing AI Assistant design.
- Goals and scope refs: approved product decisions 8-12 and M4.
- User/scenario refs: settings `始终允许`; Generate and automatic repair; text plus upload/paste images; historical references; cross-restart recovery.
- Acceptance refs: sections 21.4-21.5 and 22.
- Open blocker questions: none.
- Decision: ready.

### Change Necessity

- User-visible need: current code accepts only `ask`/`never`, stores no image attachments, and Provider requests carry one optional image.
- No-change option: manual screenshot toggle on each request.
- Why insufficient: it cannot upload/paste, select historical images, send multiple images, persist references, or auto-authorize Generate/Repair.
- Minimum boundary: existing settings, session store, image authorization, Provider adapters, IPC, Assistant/Repair hooks and focused UI.
- Decision: code-change.

### Existence Check

- Proposed new surface: encrypted attachment persistence and conversation messages.
- Existing reuse candidates: local-private Assistant SQLite store, secretstore, session retention/erasure, screenshot grants, Provider adapters.
- Why existing surface is insufficient: the session store rejects binary/private payloads and screenshot grants are transient/single-source.
- Creation proof: cross-restart image references require durable ciphertext plus metadata; text/image turns require ordered message records.
- Entropy impact: one attachment owner replaces screenshot-only authorization; no parallel history or plaintext fallback.
- Decision: add-with-proof inside existing Assistant ownership.

### Architecture Integrity Lens

- Invariant: AI produces conversation/patches but never executes RPA.
- Canonical contracts: Assistant Session/Attachment Store, Image Authorization service, ordered Provider images.
- Responsibility overlap: frontend never owns durable bytes; screenshot/upload/history use one grant owner.
- Higher-level simplification: replace `Image *ImageAttachment` and `ScreenshotAuthorizations` instead of adding sibling multi-image paths.
- Retirement: single-image Provider field and screenshot-only grant types die after all internal consumers migrate.
- Verdict: aligned.

### Plan-Time Complexity Check

- Source pressure: `orchestrator.go` 1532 lines, `sessions.go` 655, `AIProviderSettingsSection.tsx` 818, `useRpaAssistant.ts` 454.
- Governance: new attachment/message logic goes in focused files; existing large owners receive wiring and call-site replacement only. Extract Provider content assembly where it otherwise grows adapters.
- Budget result: at-risk but governed.
- Recommendation: add focused owner files and keep page/settings edits wiring-only.

### Anti-Entropy / Migration

- Deletion class: internal contract-carrying code.
- Path: delete-first for the single-image field and screenshot-only authorization after consumer migration.
- Persistent state: additive migration only; no deletion of existing live sessions or settings.
- Existing `ask` and `never` values retain meaning; default remains `ask`.
- No destructive live-state action is authorized by this plan.

## File Map

### Backend domain and persistence

- Modify `backend/internal/rpaassistant/providersettings/{types.go,service.go,inference.go}` and tests for `always` and image arrays.
- Modify `backend/internal/rpaassistant/provider/{types.go,responses.go,chat_completions.go,selection.go}` and tests to replace one image with ordered images.
- Create `backend/internal/rpaassistant/store/attachments.go` and `_test.go` for metadata/message CRUD, quotas, retention, tombstones, and restart reads.
- Create `backend/internal/rpaassistant/attachments.go` and `_test.go` for normalization, AES-GCM vault operations, secure zeroing, and ciphertext reconciliation.
- Replace `backend/internal/rpaassistant/context_authorization.go` contracts with generalized image grants; update contracts/orchestrator/repair tests.
- Modify `backend/internal/rpaassistant/store/migrations.go`, downgrade/backup privacy tests, and store schema tests.
- Modify `backend/internal/rpaassistant/secretstore/{store.go,keyring.go,memory.go}` only for the dedicated versioned attachment-key reference and conformance.
- Create `backend/internal/rpaassistant/conversation.go` and tests for bounded recent turns, attachment labels, and text-only chat request behavior.
- Modify `backend/internal/rpaassistant/orchestrator.go` and repair service only for new owner wiring and selected ordered images.

### Backend app and IPC

- Create `backend/app_rpa_assistant_attachments.go` for upload/list/grant/conversation handlers.
- Modify `backend/app_rpa_assistant.go`, generation/repair adapters, maintenance, smoke, backup guards, and lifecycle tests.
- Create `backend/internal/transport/protoipc/wire_rpa_assistant_attachments.go` and tests.
- Modify generation/repair wire contracts to carry attachment IDs and one image-authorization ID.
- Modify `backend/proto_rpa_assistant*.go` routing/handlers and tests.

### Frontend IPC and UI

- Create `frontend/src/shared/ipc/rpaAssistantAttachments.ts` and tests; export through existing IPC/client barrels.
- Modify `frontend/src/shared/ipc/rpaAssistant.ts`, generation, repair, and envelope constants for `always`, attachments, conversation turns, and image grants.
- Create `frontend/src/modules/browser/rpa-assistant/AssistantAttachmentComposer.tsx` and tests for upload, paste, selected chips, history picker, and policy states.
- Create `frontend/src/modules/browser/rpa-assistant/useRpaAssistantAttachments.ts` and tests for session restore, upload/paste, selection, cleanup, and stale-session suppression.
- Modify `useRpaAssistant.ts`, `useRpaRepair.ts`, `AssistantWorkspace.tsx`, `RepairFailureView.tsx`, and tests for policy-aware grants and ordered attachment IDs.
- Modify `AIProviderSettingsSection.tsx` and tests for the three policy values.

## Task 1: Persist The Three-Value Image Policy

**Why:** `always` must be durable and shared by Generate and Repair.

**Change Necessity:** Current domain validation and TypeScript normalization collapse every unknown value to `ask`.

**Impact/Compatibility:** Additive enum value; existing database column and wire field remain strings; default remains `ask`.

**Steps:**

1. Add `ScreenshotPolicyAlways ScreenshotPolicy = "always"` and allow it in `validScreenshotPolicy`.
2. Change inference image gating from `policy == ask` to `policy != never`.
3. Change frontend snapshot/input unions to `'ask' | 'always' | 'never'`, preserve `always` in `snapshotToDraft`, and render three equal radio choices with the approved Chinese labels and descriptions.
4. Add service normalization, wire round-trip, settings render/save, and inference allow/deny regression cases.
5. Run:
   - `go test ./backend/internal/rpaassistant/providersettings ./backend/internal/transport/protoipc -run 'Test.*(Screenshot|Metadata|ProviderSettings|Inference)' -count=1`
   - `npm run test -- --run src/modules/settings/AIProviderSettingsSection.test.tsx src/shared/ipc/rpaAssistant.test.ts`

## Task 2: Replace The Single-Image Provider Contract

**Why:** A text turn must carry multiple selected images in deterministic order on both protocols.

**Change Necessity:** `provider.Request.Image` and `providersettings.InferenceRequest.Image` accept exactly one image.

**Impact/Compatibility:** Internal-only replacement; migrate every call site in the same batch and retain no alias field.

**Steps:**

1. Replace `Image *ImageAttachment` with `Images []ImageAttachment` in Provider and inference requests.
2. Validate 0-4 images, PNG/JPEG MIME, non-empty <=2 MiB bytes, and aggregate <=8 MiB in `selection.go`.
3. Emit text followed by ordered image parts in Responses `input` content and Chat Completions `messages[].content`.
4. Zero image byte slices after Invoke returns; tests assert order, MIME/data URL, multiple images, invalid fifth image, and no single-image field references.
5. Update orchestrator and repair call sites to compile with an ordered slice.
6. Run `go test ./backend/internal/rpaassistant/provider ./backend/internal/rpaassistant/providersettings ./backend/internal/rpaassistant/repair -run 'Test.*(Image|Provider|Inference|Patch)' -count=1`.

## Task 3: Add The Encrypted Attachment And Message Store

**Why:** Selected images and conversation references must survive restart without entering backups or plaintext storage.

**Change Necessity:** Existing session events are bounded redacted audit records and deliberately reject raw image/private payloads.

**Impact/Compatibility:** Additive local-private schema; existing sessions load with empty messages/attachments. No existing rows are rewritten or deleted.

**Steps:**

1. Add migration tables:
   - `assistant_messages(message_id, session_id, ordinal, role, request_kind, ciphertext, nonce, redacted_text, created_at, expires_at)`;
   - `assistant_attachments(attachment_id, session_id, message_id, source_kind, display_name, mime, width, height, size_bytes, sha256, ciphertext_name, state, created_at, expires_at)`;
   - `assistant_message_attachments(message_id, attachment_id, ordinal)`;
   - extend cleanup tombstones with attachment ciphertext targets without storing absolute paths.
2. Extend secretstore reference validation with `AttachmentKeyAccount = "attachment-store/v1"`; create a random 32-byte key on first durable attachment and never reuse the provider credential.
3. Normalize browser-decodable uploads in the WebView through Canvas to PNG or JPEG; the backend accepts only normalized PNG/JPEG bytes and remains authoritative for decoded dimensions, size, and SHA-256. Add no image dependency.
4. Implement AES-GCM seal/open with random 12-byte nonce, staged ciphertext file, atomic rename, secure byte zeroing, session-scoped SHA-256 dedupe, 64 MiB session quota, and opaque generated filenames.
5. Implement message/attachment list/load methods, bounded thumbnail bytes, expiry reads, deletion tombstones, clear-history cascade, and startup reconciliation of staging/missing ciphertext.
6. Add tests for round-trip/restart, tamper, wrong key, wrong session, quota, dedupe, expiry, tombstone retry, disabled retention memory-only behavior, and existing-session compatibility.
7. Run `go test ./backend/internal/rpaassistant/store ./backend/internal/rpaassistant/secretstore ./backend/internal/rpaassistant -run 'Test.*(Attachment|Message|Retention|Migration|Secret)' -count=1`.

## Task 4: Generalize Request-Scoped Image Authorization

**Why:** Screenshots, uploads, pasted images, and historical references need one fail-closed outbound authority.

**Change Necessity:** Current grants bind one request to one snapshot and keep screenshot bytes in a transient map.

**Impact/Compatibility:** Replace internal screenshot authorization with one ordered multi-image grant. Existing frontend/backend compile together; no external compatibility carrier remains.

**Steps:**

1. Define `ImageAuthorization` with authorization/session/request IDs, ordered attachment descriptors, digests, expiry, and consumed state.
2. Allow the owner to register transient page screenshots and resolve durable attachment IDs through the attachment store; issue one grant for the exact ordered set.
3. Consume atomically once before Provider input; verify session/request/snapshot/attachment digest and revoke on cancel, close, target invalidation, expiry, provider change, or shutdown.
4. Implement policy resolution: `never` rejects images; `ask` accepts explicit current request selection; `always` auto-adds a current page screenshot only for Generate and Repair when available.
5. Migrate orchestrator and repair service to the generalized owner; delete screenshot-only type/method references after tests move.
6. Add authorization tests for mixed screenshot/upload/history order, always/no-screenshot, never, reuse, wrong session, stale snapshot, cancellation, and repair parity.
7. Run `go test ./backend/internal/rpaassistant ./backend/internal/rpaassistant/repair -run 'Test.*(ImageAuthorization|Screenshot|Repair|Orchestrator)' -count=1`.

## Task 5: Add Attachment/Conversation IPC And Runtime Wiring

**Why:** The WebView needs metadata-only session access and bounded byte upload without owning persistence.

**Change Necessity:** Current IPC exposes screenshot issue/revoke and redacted session audit only.

**Impact/Compatibility:** Additive method names and schema-versioned messages; generation/repair request fields change in lockstep with frontend.

**Steps:**

1. Add typed methods for attachment upload, list, thumbnail/load, selected image grant issue/revoke, message append/list, and conversation reopen.
2. Bound upload payload to 2 MiB plus metadata, validate decode before file write, and never include ciphertext names/paths or keys in responses.
3. Extend generation and repair start inputs with ordered attachment IDs plus `imageAuthorizationId`; remove `screenshotAuthorizationId` after all callers migrate.
4. Wire the attachment vault/store/authorization into `rpaAssistantRuntime`; include cleanup in maintenance, clear sessions, downgrade purge, provider change, and shutdown.
5. Extend backup guard and packaged smoke canaries to reject DB/table names, attachment root, plaintext/ciphertext markers, and attachment key references.
6. Add Go and TypeScript codec/handler/lifecycle tests.
7. Run:
   - `go test ./backend/internal/transport/protoipc ./backend -run 'TestRpaAssistant.*(Attachment|Conversation|Authorization|Lifecycle|Backup|Smoke)' -count=1`
   - `npm run test -- --run src/shared/ipc/rpaAssistantAttachments.test.ts src/shared/ipc/rpaAssistant.test.ts`

## Task 6: Implement The Multimodal Assistant UI

**Why:** Users need upload, paste, selected historical references, restart recovery, and clear policy feedback.

**Change Necessity:** Current Assistant is a single textarea plus one screenshot checkbox and cannot reopen editable conversation context.

**Impact/Compatibility:** Patch preview/apply/trial controls remain explicit; normal chat cannot call commit or Runner.

**Steps:**

1. Add an attachment hook scoped by session/workflow/profile epoch. Upload/paste immediately normalizes through IPC, stores returned metadata, and selects the new attachment for the current turn.
2. Add composer controls: upload button, paste handler, thumbnail chips with remove, history picker, max-four enforcement, upload progress, and typed failure state.
3. Render ordered conversation turns and image labels. Reopen a retained session through the existing session view without mixing it into another workflow/session.
4. On Generate/Modify, create request IDs, resolve policy, issue one image grant for explicit attachments plus auto screenshot under `always`, then submit text and ordered IDs. Preserve current pre-submission error handling and stale-scope suppression.
5. On Repair, use the identical policy/grant helper and expose upload/paste/history selection in `RepairFailureView`; no second authorization implementation.
6. Under `never`, disable image controls and show why. Under `ask`, retain manual screenshot control. Under `always`, show `当前页面截图将自动授权` and do not pre-create a grant before request.
7. Add component/hook tests for upload, paste, history selection, restart reopen, policy states, Generate/Repair parity, stale scope, and unselected-image exclusion.
8. Run `npm run test -- --run src/modules/browser/rpa-assistant src/modules/settings/AIProviderSettingsSection.test.tsx src/shared/ipc`.

## Task 7: Close Security, Compatibility, And Release Evidence

**Why:** Sensitive persistence and provider payload changes are not complete without erasure, archive, package, and UI evidence.

**Change Necessity:** Focused tests cannot prove backup exclusion, packaged key access, or compiled frontend/backend integration.

**Impact/Compatibility:** Verification only; no deployment over `D:\TraceBrowser\trace-browser.exe` without a separate user request.

**Steps:**

1. Run focused full Assistant tests and exact backup/privacy tests.
2. Run `go test ./backend/internal/rpaassistant/... ./backend/internal/transport/protoipc -count=1`, then run backend app tests through `scripts/verify-go-tests.ps1` with the exact Assistant test names touched by this plan.
3. Run `npm run test -- --run src/modules/browser/rpa-assistant src/modules/settings/AIProviderSettingsSection.test.tsx src/shared/ipc` and `npm run build` in `frontend`.
4. Run `git diff --check` and scan for lingering `ScreenshotAuthorizations`, singular `.Image`, plaintext image bytes in session events, and attachment paths in backup manifests.
5. Build `build/bin/trace-browser-ai-rpa-multimodal.exe` with `scripts/build-wails3-windows.ps1` and run `backend/cmd/rpa-assistant-packaged-smoke` against a fresh temporary state root.
6. Perform UI checks for settings three-state layout, upload/paste, four-image overflow, restart reopen, missing-key, `never`, and repair. If Windows capture remains unavailable, record the evidence gap without claiming a visual pass.
7. Request independent code/security review; retire all Critical/Important findings and update work evidence/reflection.
8. Evaluate ADR/baseline backfill for attachment ownership and generalized image authorization after runtime evidence exists.

## Execution Readiness View

- Intent Lock: persistent multimodal RPA Assistant with three policy values and Generate/Repair parity.
- Scope Fence: RPA Assistant only; no model image generation, direct browser execution, backup/cloud sync, or automatic unselected history send.
- Baseline Lock: approved addendum plus Plans 2/5/6 and ADR 0002.
- Owner Constraints: backend owns persistence, decryption, policy, authorization, Provider payload, and erasure; frontend owns selection/rendering only.
- Compatibility: additive store migration; existing sessions/workflows remain; default policy `ask`.
- Retirement: singular Provider image and screenshot-only grant owner are fully removed after consumer migration.
- Task Batches: policy; Provider arrays; encrypted store; authorization; IPC/runtime; UI/repair; release evidence.
- Test Obligations: policy parity, crypto/tamper, cross-restart, retention/erasure, wrong-session, multi-image protocol payloads, backup exclusion, build/package.
- Review Gates: after Tasks 3-4 security boundary, after Task 6 UX/contract, before completion independent review.
- Drift Rule: any plaintext fallback, duplicate grant owner, direct UI persistence, or automatic historical-image inclusion returns to design.
- Evidence Required: focused tests, production build, packaged smoke, diff/reference scans, review, and explicit uncovered UI/cross-platform gaps.
- Advisory Boundary: method-pack execution guidance only; not completion authority.

## Execution Route

- Decision: inline.
- Evidence: the tasks share evolving store/auth/wire contracts and overlap the existing uncommitted Assistant readiness fix; serial ownership reduces merge drift.
- Fallback: split only at a verified task boundary if context or build constraints require continuation.
- User confirmation required: no; approved scope and non-destructive additive migration permit execution.

## Rollback / Retirement / ADR Signals

- Rollback removes new UI and runtime wiring but must not delete live attachment rows/ciphertext without scoped confirmation. Additive migrations may remain inert.
- `ask`/`never` remain readable if a binary rolls back; `always` must normalize safely to `ask` in an older binary rather than corrupt settings.
- Retirement is complete only when no singular Provider image field or screenshot-only grant owner remains.
- ADR candidate after evidence: encrypted local-private attachment ownership, OS-key boundary, and generalized request-scoped image authorization.
- Baseline sync waits for verified runtime behavior; the plan/spec remains target state until then.
