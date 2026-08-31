# Trace-Browser Fingerprint v2 Full Adaptation Plan

**Status:** Draft implementation plan. Marker ownership is locked: Trace-Browser only selects/reserves a launch-time number and serializes `--trace-instance-index`; Chromium alone renders Windows/macOS/Linux icon, taskbar/Dock, and tab-title badges. No dynamic Chromium index update is in scope.

**Goal:** Make `C:/Users/Lemon/Desktop/Trace-Browser` fully conform to Chromium 152 fingerprint schema v2, including structured intent, all profile ingress paths, explicit legacy migration, generation-tagged runtime report/status/ack, complete read-only runtime projection, and one exclusive running-instance marker/icon lease in the range `1..99`.

**Architecture:** Trace-Browser owns user intent, secure stable root seed, migration journal, launch correlation, read-only status display, and running marker leases. Chromium Browser process remains sole owner of `DevicePersona`, `personaId`, effective GPU policy, fallback, canonical Profile, report, final runtime status, and all native icon/badge rendering. `browser.FingerprintIntent` remains the only active manager fingerprint configuration; `FinalizeFingerprintCLI` remains the only fingerprint CLI emitter. Marker numbers are never Profile identity and never bind permanently to an instance. The backend generates a launch nonce/generation, atomically leases one free `1..99` value to that launch, serializes it once as `--trace-instance-index=<N>`, keeps it reserved through Chromium fallback relaunches and while the final Browser process exists, and releases it only after final process absence is verified. Chromium reads the switch at startup and renders the native icon/taskbar/Dock/tab badge. Pagination assigns temporary previews to non-running rows from currently unleased values; running rows display the lease of their current launch as `#01..#99`. A later launch of the same Profile may receive a different value. Trace-Browser never draws an icon, changes native icon state, or injects a duplicate page-title badge.

**Tech Stack:** Go, SQLite, protobuf/custom protowire, Wails 3, React/TypeScript, Vitest, Chromium UDD JSON file protocol.

**Baseline/Authority Refs:**
- Chromium machine contract: `C:/Users/Lemon/Desktop/chromium/.github/scripts/trace-fingerprint-parameter-contract.json`, `schema_version=2`, current blob `3ff4dd3ab8f9bc55a87b097e611242e14ba3ab4a`.
- Chromium runtime/manager contract: `C:/Users/Lemon/Desktop/chromium/docs/fingerprint-browser-instance-parameters.md`, current blob `944db6eee4c2f46f398b82b0a33424495c5a6354`.
- Chromium implementation baseline: `616c7f828cc18d9e685c21a028ad1da111fe37e0` on `test/chromium-152-native-gpu-workers`.
- Chromium runtime implementation owners: `fingerprint-runtime-status-ack.patch`, `fingerprint-persona-persistence-final-report.patch`, `fingerprint-device-persona-selector.patch`, and `trace-browser-instance-icon-badge.patch`. `fingerprint-runtime-status-ack.patch::WriteTraceFingerprintRuntimeStatus` is the pinned exact status schema authority, including `requestConstraintDigest` and `attemptConfigDigest`; `GetTraceInstanceIndex` is the source authority for `1..99`.
- Manager baseline: `1f8a02221828d2d240b7f390a412c2279516ddbd` on `wails3reactsqliteprotocol`.
- Manager migration guidance: `docs/fingerprint-profile-v2-manager-migration-guide.md`; do not modify it during implementation.

**Compatibility Boundary:** Preserve every existing profile, UDD, cookie, login state, backup, root seed, and legacy snapshot. Do not automatically rewrite legacy fingerprint records on page load. Explicit confirmation is required before persistent fingerprint migration. Marker leases are runtime state, never persisted in Profile/backup/config and never migrated as instance identity. Profile clone/import-as-new gets a fresh seed but no marker until start; exact same-instance restore preserves seed, intent, snapshot, and journal. No user input may supply `personaId`, runtime projection, `--trace-fingerprint-*`, `--trace-instance-index`, report path, or low-level GPU/UA switches.

**TDD Route:**
- Mode: off
- Decision: skipped
- Strict authority: not applicable
- Test posture: post-change regression plus protocol fixtures and negative source checks
- Reason: no explicit strict-TDD request; contract work needs focused fixtures followed by broad regression.
- Verification: focused Go tests after each task, frontend unit/build checks, final full Go/build checks, captured argv/status/report/ack fixtures, and Chromium external-source audit against the final clean manager SHA.

**Verification:**
```text
go test ./backend/internal/browser ./backend/internal/database ./backend/internal/transport/protoipc ./backend
go test ./...
npm run build                         # workdir frontend
npm run test -- --run                 # workdir frontend
git diff --check
$managerRoot = "C:/Users/Lemon/AppData/Local/Temp/opencode/trace-browser-fingerprint-v2"
$managerSha = git -C $managerRoot rev-parse HEAD
python -B .github/scripts/verify-trace-browser-patch-audit.py --manager-source $managerRoot --manager-sha $managerSha  # Chromium repo
```

## Aegis Visibility

Planning is required because completion crosses persisted fingerprint identity, two process owners, a launch commit protocol, duplicate legacy writers, and a concurrent `1..99` runtime lease that must remain collision-free across every start/stop path.

## Scope Check

### BaselineUsageDraft
- Required refs: schema-v2 machine contract, Chromium runtime contract, runtime status/ack patch, persona final-report patch, icon badge patch, manager migration guide, current manager implementation.
- Acknowledged before plan: all required refs plus manager Profile/DAO/proto/launch/runtime/list/edit/batch/backup/cloud/LaunchCode owners.
- Cited in plan: all required refs and pinned identities above.
- Missing refs: none for implementation planning. Chromium catalog preflight has no manager-callable API; final persona match remains launch/report owned by Chromium.
- Decision: continue.

### Requirement Ready Check
- Goal: all manager paths conform to current Chromium schema-v2 and icon/index contract.
- Scenarios: new/edit/copy/batch/defaults/list/detail/start/restart/new-window/LaunchCode/API/backup/import/cloud/recovery/legacy migration.
- Runtime acceptance: nonce, report, status, PID/relaunch, generation, ack, then Running/DebugReady.
- Marker acceptance: starting/running instance owns one exclusive runtime lease `1..99`; list shows that lease as `#NN`; Chromium argv/icon receives the same number. Non-running pagination uses only unleased values and may change after page/filter/group operations.
- Open blocker questions: none. Capacity behavior is fixed: any number of non-running profiles may exist, but the 100th concurrent start fails with `instance-marker-capacity-exhausted`. Stop releases its lease for later display/start allocation.
- Decision: ready.

### Change Necessity
- User-visible need: instances must start with coherent v2 persona requests, show committed Chromium results, and use a stable matching list/icon number.
- Non-code option: cannot change persistence, argv, status acceptance, or migration behavior.
- Minimum code boundary: existing Profile/DAO/proto/launch/runtime/config/backup/UI owners and tests.
- Decision: code-change.

### Existence Check
- New surfaces needed: centralized marker lease API/runtime-state field, migration RPCs, runtime status/report/ack parser/writer, structured default intent protocol.
- Existing owners reused: `Profile`, `SQLiteProfileDAO`, `FingerprintIntent`, `browserInstanceStartInternal`, `browser_runtime_state.go`, browser protobuf/wire, existing list/edit/detail/batch components.
- Creation proof: current owners cannot enforce an exclusive cross-caller marker lease, expose migration actions, or represent generation/digest/ack state.
- Entropy impact: keep page-relative labels only as non-running UI projection; remove frontend marker reservation authority, unsynchronized marker maps, Trace-Browser CDP/JavaScript title-marker injection, CDP-only Running promotion, writable legacy defaults, and duplicate frontend defaults as new surfaces become active.
- Decision: add fields/helpers inside existing ownership boundaries; no parallel service.

### Architecture Integrity Lens
- Invariant: one intent owner, one fingerprint CLI finalizer, one backend launch-generation marker-lease owner, one runtime commit gate.
- Canonical runtime owner: Chromium `FinalizedResolution`; manager only validates and projects it.
- Current overlap: frontend/Go/config defaults; frontend optimistic reservations/backend map/sorted profile ranks competing for marker authority; port/PID/CDP state and Chromium status both pretending to prove readiness; legacy arrays in generic profile writers.
- Higher-level simplification: promote only from one `validate report/status -> write ack -> mark running` path; all Browser-process launch callers use the backend lease and structured intent.
- Retirement falsifier: any user-provided protected switch, unreserved page label sent as running argv, duplicate lease, raw seed API/log, port-only Running promotion, or normal-path `FingerprintArgs` write fails completion.
- Verdict: proceed.

### Anti-Entropy Declaration
- Deletion class: internal code retirement plus contract-carrying migration paths.
- Old paths: frontend-owned reservations, sorted-profile marker fallback, unvalidated runtime marker map, `applyBrowserInstanceIdentityMarker`/`browserInstanceMarkerScript` manager title injection, legacy fingerprint/default writers, CDP-only success promotion, free-form fingerprint settings UI.
- New owners: backend launch-generation marker lease registry backed by shared runtime state, structured default `FingerprintIntent`, Chromium status/report plus manager ack commit gate.
- Preserved behavior: profiles/data, start/restart/open-window, explicit legacy readability, clone/import semantics.
- Retired behavior: hardware randomization, raw fingerprint CLI writes, silent legacy conversion, assigning a running marker from sorting/filtering, duplicate leases, manager-rendered/title-injected badges, port-only fingerprint success.
- External boundary: yes, SQLite/YAML/protobuf/HTTP/backup/cloud and Chromium argv/UDD protocol.
- Source-of-truth risk: possible only when user confirms fingerprint migration; marker leases are derived runtime state.
- Confirmation required: yes for live fingerprint migration; no for runtime marker allocation or code/tests/fixtures.

### Retirement Decision
- Path: delete-first for duplicate marker/default/readiness owners; bounded read-only compatibility for legacy persisted records; confirmation-first for actual fingerprint row migration.
- Non-edits: no profile/UDD/cookie/backup deletion; no automatic live migration in tests or startup.

## File Map

### Fingerprint model, defaults, migration
- `backend/internal/browser/fingerprint_v2.go`
- `backend/internal/browser/fingerprint_v2_test.go`
- `backend/internal/browser/types.go`
- `backend/internal/browser/profile.go`
- `backend/internal/browser/profile_dao.go`
- `backend/internal/browser/cached_daos.go`
- `backend/internal/database/sqlite.go`
- `backend/internal/config/config.go`
- `backend/app.go`

### Runtime handshake and launch filtering
- `backend/app_instance.go`
- `backend/browser_runtime_state.go`
- `backend/browser_runtime_shared_state.go`
- `backend/browser_launch_args.go`
- `backend/browser_process_monitor.go`
- platform process/PID helpers under `backend/process_tree_*.go`
- focused tests under `backend/*instance*test.go`, `browser_runtime_shared_state_test.go`

### Marker/icon runtime lease
- `backend/browser_instance_index.go`
- `backend/browser_instance_marker.go`
- `backend/browser_runtime_shared_state.go`
- `backend/browser_runtime_state.go`
- `backend/internal/transport/protoipc/wire_browser.go`
- `backend/proto_browser.go`
- `frontend/src/modules/browser/pages/BrowserListPage.tsx`
- `frontend/src/modules/browser/pages/BrowserDetailPage.tsx`
- browser list type/format helpers and tests

### UI, protocol, all ingress paths
- `frontend/src/modules/browser/types.ts`
- `frontend/src/shared/ipc/browser.ts`
- `frontend/src/modules/browser/api.ts`
- `frontend/src/modules/browser/utils/fingerprintSerializer.ts`
- `FingerprintPanel.tsx`, `BrowserEditPage.tsx`, `BatchRandomFingerprintModal.tsx`
- browser list/detail/settings components
- `backend/proto_browser.go`, browser proto and wire files
- `backend/internal/launchcode/profile_api.go`
- `backend/app_profile_backup.go`, `backend/app_backup_ops.go`, `backend/app_cloud_sync.go`, `backend/app_cloud_sync_transfer.go`
- `backend/cmd/profile-recover/main.go`, `backend/app_launchcode.go`, `backend/window_sync_candidates.go`
- `backend/internal/launchcode/profile_api.go`, `backend/browser_runtime_shared_state.go`

## Complexity Budget

- Runtime coordinator `app_instance.go`: over-budget if status parsing is added inline. Extract focused `backend/fingerprint_runtime_protocol.go` and tests; keep launch file wiring-only. Preserve the audited `--trace-fingerprint-launch-nonce=`, `--fingerprint-profile-report=`, `validateFingerprintRuntimeReport`, and call-order wrappers in `app_instance.go`/`browser_runtime_state.go` unless the Chromium machine-contract source-check paths are deliberately updated in the same cross-repo slice.
- `fingerprint_v2.go`: at-risk. Keep intent validation/CLI and all machine-audited runtime projection field names there; place JSON I/O/parsing mechanics in the runtime protocol file.
- `BrowserEditPage.tsx`: at-risk. Extract migration panel and intent-field parsing helpers; page remains form coordinator.
- Marker code: current ownership split. Consolidate lease/reservation/format/validation in `browser_instance_marker.go`; make frontend labels projection-only and index launch helper a thin serializer.
- Result: split tasks and extract focused files; no broad unrelated refactor.

## Execution Readiness View

- Intent Lock: manager stores intent/seed and owns runtime marker leases; Chromium stores persona/effective policy.
- Scope Fence: Trace-Browser intent/migration/handshake/lease implementation plus final Chromium contract SHA pin/audit; no persona catalog expansion and no Chromium icon implementation change.
- Baseline Lock: exact hashes and SHAs above; re-read if either repo changes before execution.
- Marker Lock: integer runtime lease `1..99`, keyed by launch nonce/generation and unique among starting/running Browser processes; UI `#%02d`; CLI decimal; Chromium icon receives same integer. No Profile persistence/binding and no running icon changes during pagination/filter/group operations.
- Compatibility Boundary: read old once, explicit atomic confirmation, no data deletion.
- Retirement Boundary: no page-relative calculation owns a running marker; no port-only fingerprint-ready path survives.
- Task Batches: marker lease; defaults/model/UI; migration; runtime handshake; ingress/backup; status UI; cross-repo closure.
- Test Obligations: mode/CLI, seed lifecycle, marker capacity/stability, migration rollback/idempotence, bypasses, report/status/ack mismatch matrix, all launch callers, frontend states.
- Review Gates: findings-first review after marker/default/migration batch and after runtime batch; final Chromium external audit.
- Drift Rule: stop if implementation needs manager persona synthesis, a second status owner, automatic live migration, or Chromium contract invention.
- Evidence Required: final manager SHA, file list, captured argv, report/status/ack fixtures, migration fixtures, marker fixtures, Go/frontend results, tombstone scan, Chromium audit.
- Advisory Boundary: execution guidance only; not completion authority.

## Tasks

### Task 0: Clean Execution Baseline And Contract Fixtures

**Files:** test fixtures only; no production behavior.

**Why:** Current main checkout contains unrelated RPA/backup/package changes. Fingerprint work must not overwrite or commit them.

**Impact/Compatibility:** Create a dedicated worktree from the latest user-approved clean base. If current concurrent changes must be included, wait until their owner commits them, then base the worktree on that commit. Do not stash/reset/clean the shared checkout.

**Steps:**
1. Capture HEAD, branch, status, worktree list, Chromium HEAD, and both authority file hashes.
2. Create a dedicated task branch/worktree; verify no unrelated paths are modified there.
3. Copy exact Chromium status/report/ack JSON examples into Go test fixtures, preserving field names and nullability from the implementation patch.
4. Add a source-contract fixture generated from all 41 entries in Chromium's JSON machine contract, plus the exact `GetTraceInstanceIndex` `1..99` parser behavior from `trace-browser-instance-icon-badge.patch`.
5. If the clean baseline lacks Vitest, add `vitest`, `jsdom`, `frontend/vitest.config.ts`, and an `npm run test` script before frontend behavior tests; do not depend on uncommitted files from the shared checkout.
6. Verify fixtures parse and baseline tests pass before production edits.

**Verification:** focused fixture tests plus `git status --short` showing only task-owned changes.

### Task 1: Centralize Running Marker/Icon Leases `1..99`

**Files:** `backend/browser_instance_marker.go`, `backend/browser_instance_index.go`, `backend/app_instance.go`, `backend/browser_runtime_state.go`, `backend/browser_runtime_shared_state.go`, proto/wire runtime projections, `BrowserListPage.tsx`, marker tests.

**Why:** Current frontend already skips markers used by running profiles, but ownership is split: React optimistically reserves values, backend accepts any positive client value, duplicate/range validation is absent, alternate start callers use unrelated sorted-profile fallbacks, and leases are lost on manager restart.

**Impact/Compatibility:** No Profile/SQLite/config/backup marker field is added. Marker is a runtime lease only. Existing non-running profiles keep no marker and may display different temporary numbers after pagination/filter/group changes. Running Chromium keeps its launch-time number until stop. Existing Chromium startup switch behavior is reused unchanged; no dynamic icon protocol or Chromium source modification is needed.

**Steps:**
1. Define backend-only lease operations under one mutex keyed by launch nonce/generation: `reserveBrowserInstanceMarker(launchID, profileID, preferred)`, `getBrowserInstanceMarkerForLaunch(launchID)`, `getActiveBrowserInstanceMarker(profileID)`, `releaseBrowserInstanceMarker(launchID)`, and `browserInstanceMarkerLeaseMap()`. `profileID` is only a current-runtime lookup association, never persistence or identity.
2. Validate all values as integers `1..99`. If frontend's preferred visible value is free, reserve it; otherwise atomically reserve the first free value. If none is free, return `instance-marker-capacity-exhausted`.
3. Hold lease from the beginning of Browser-process startup through pending finalization and Running. Manager-controlled restart and Chromium-controlled GPU fallback relaunch retain the same launch-chain lease while nonce remains active. A stop request never releases by itself; release only after final Browser-process absence is verified. Confirmed startup/restart terminal failure releases only when no replacement/surviving Browser exists. Do not release when profile leaves a page/filter/group or frontend component unmounts.
4. Store active lease metadata `{launchID, profileID, markerIndex, nonce, generation, pid, state}` in shared runtime state, not Profile config. During manager startup, load all previous active leases into a quarantined-reserved set before accepting any new start. Reconcile status/report/ack/process identity, then reclaim valid leases or release only after confirmed process absence; invalid/duplicate recovered leases stay unavailable until controlled recovery resolves them.
5. Remove `browserInstanceDisplayIndexMapLocked` and sorted-profile fallback from Browser-process launch. Alternate callers without a preferred number ask backend allocator for first free.
6. Keep frontend `buildVisibleInstanceMarkerLabels` as projection: reserve every backend-reported starting/running lease across all profiles, then assign current-page non-running rows the lowest free values. Cap at 99; rows without a free preview show `-` and start will return capacity error.
7. Remove frontend `reservedRuntimeMarkers` as authority. Pending UI may display the backend-returned actual lease; races are resolved by backend response, not local reservation.
8. Make list/detail, LaunchCode, HTTP API, RPA/window sync, backup cookie replay, cloud cookie export, and restart enter the same lease allocator. Enforce one Browser-process launch chain per Profile; running-profile command-forward/new-window reuses its current launch lease and acknowledged generation rather than creating a second lease.
9. Serialize exactly one `--trace-instance-index=<lease>` before launch targets and filter all user/extra copies. UI renders the running lease as `#%02d`; Chromium receives decimal without `#`.
10. Delete manager-side badge rendering/title injection: `applyBrowserInstanceIdentityMarker`, `applyBrowserInstanceTitleMarkerToPort`, `browserInstanceMarkerScript`, their delayed CDP calls, and callers. Chromium's native `--trace-instance-index` implementation is the only badge/title owner.
11. Add tests for no permanent Profile binding, same Profile receiving another marker on a later independent launch, preferred free/occupied, concurrent starts choosing different values, 1/9/10/99, invalid 0/100/negative/text, 99 concurrent leases, 100th start rejection, stop-request-before-exit retention, final-exit release, Chromium fallback relaunch retention, page/filter/group stability for running rows, dynamic reuse by non-running rows, manager restart quarantine/recovery, restart/new-window continuity, all alternate callers, and absence of manager title injection.

**Verification:** marker Go/protocol/frontend tests; captured argv and list projection prove the running lease, `#NN`, and Chromium icon value agree.

### Task 2: Make Structured Default Intent The Only Default Owner

**Files:** config/settings model, browser settings proto/wire/API, frontend shared store, edit/batch defaults, settings UI/tests.

**Why:** Current defaults exist independently in Go JSON text, frontend hard-coded factory, and bootstrap code; `defaultFingerprintArgs` remains a legacy carrier.

**Impact/Compatibility:** Add structured `DefaultFingerprintIntent`; retain `DefaultFingerprintArgs` only as read-only migration input. Settings responses do not expose seed because defaults do not own an instance seed.

**Steps:**
1. Replace `DefaultFingerprintIntentJSON` with typed config/protocol DTO mapped to the canonical intent type; do not add a second validation implementation. Migrate persisted JSON/default args through a version-aware reader, reserve removed protobuf tags, and preserve unsupported future versions read-only rather than rewriting them.
2. Enforce unsupported-version output-only behavior in backend Profile create/update, protobuf handlers, LaunchCode HTTP API, import, cloud, recovery, and generic DAO writers. Any attempted write returns `fingerprint-contract-version-unsupported`; read/list/export returns the untouched payload and migration state.
3. Normalize/validate defaults in one backend settings owner; auto must have empty constraints, manual must have one, no-platform must have only gpu-mode.
4. Make new profile, batch modal, bootstrap default profile, recovery tool, LaunchCode create, and import-as-new read the same backend default projection.
5. Remove frontend `defaultFingerprintIntent()` as authority; keep only a pure empty/loading fallback that cannot be submitted until settings load.
6. Remove writable `defaultFingerprintArgs` settings/UI/protobuf input; old config arrays remain converter-only.
7. Add settings round-trip, create/batch parity, and unsupported-version no-diff/rejection tests for every ingress above.

**Verification:** settings/protocol tests and frontend build/unit tests; source scan finds no independent Windows-auto default writer.

### Task 3: Complete Fingerprint Intent UI Semantics

**Files:** serializer/normalizer, `FingerprintPanel`, edit/batch pages, extracted field model/tests.

**Why:** Manual optional booleans lack three-state semantics, window input mutates invalid intermediate values, future contract versions are overwritten, and field-level validation is incomplete.

**Impact/Compatibility:** UI edits intent only; backend remains authoritative validator. No catalog/persona selection logic is added to React.

**Steps:**
1. Preserve unknown contract versions as unsupported/read-only; never rewrite them to 2 in frontend normalization.
2. Use three-state controls for Canvas/Audio: unspecified, true, false.
3. Keep window/screen/media/DPR/numeric text as local draft strings; parse on blur/save and attach stable field errors.
4. Add enum/select controls for architecture and known modes; vendor/renderer remain catalog aliases/free text until Chromium offers a catalog endpoint.
5. Display manual conflict errors without replacing user selections.
6. Rename batch UI to “批量创建画像实例”; state that backend generates independent seeds and Chromium selects personas.
7. Disable save until backend default is loaded and migration/contract state permits writing.
8. Add frontend tests for auto/manual/no-platform, three-state booleans, partial numeric input, unsupported version, and edit-load no-diff.

**Verification:** frontend unit tests and `npm run build`.

### Task 4: Expose Read-Only Legacy Preflight And Atomic Confirmation

**Files:** browser proto/wire/API, Manager migration methods/DAO, migration modal/list/detail, backup import preflight, tests.

**Why:** Internal migration methods exist but old profiles are permanently blocked because no user-facing RPC/UI invokes them.

**Impact/Compatibility:** Preflight is read-only. Confirmation commits intent, secure seed, complete legacy snapshot, journal revision, and tombstones in one SQLite transaction. Failure leaves the entire old row intact.

**Steps:**
1. Add protobuf methods/messages for single and batch preflight, migration proposal, field warnings, blocked reason, and confirm request with expected journal/profile revision.
2. Include both legacy fingerprint and launch argument evidence in snapshot/preflight; do not normalize away evidence before classification.
3. Make confirm idempotent: repeated same revision returns current projection without changing seed; stale revision fails.
4. Expose explicit native/SwiftShader/WARP resolution for ambiguous no-platform records; never infer native from absence.
5. Add UI modal from list/detail/edit showing source summary, proposed intent, warnings, identity-change notice, and explicit confirm.
6. Add import/restore preflight before profile package creation. Ambiguous records remain importable only as blocked migration candidates with preserved snapshot, not silently rejected or activated.
7. Add rollback, idempotence, stale revision, ambiguous, auto/manual/SwiftShader/WARP/native-proof, and no-load-write tests.

**Verification:** migration Go/protocol/UI tests and direct database before/after fixtures.

### Task 5: Implement Chromium Runtime Report/Status/Ack Protocol

**Files:** new focused `backend/fingerprint_runtime_protocol.go` and tests; wiring in app instance/runtime files; process helpers; Profile runtime projection schema/DAO/proto/frontend types.

**Why:** Current manager marks Running from process/port/CDP without proving Chromium committed the requested fingerprint generation. Chromium machine contract now requires this manager path.

**Impact/Compatibility:** Non-fingerprint process detection may remain diagnostic, but it cannot promote a managed v2 launch to Running/DebugReady. Old status/report files are never accepted.

**Steps:**
1. Extend `FingerprintRuntimeProjection` with current-generation fields: `schemaVersion`, `generationId`, `launchNonce`, final PID, `requestConstraintDigest`, `profileDigest`, `reportGeneration`, `attemptConfigDigest`, `errorCode`, requested/effective modes, validation/runtime state, fallback/ignored reasons, `resolutionSteps`, isolation, persona, presentation/execution GPU, `hostGpuRead`, capability surfaces, backend and WebGPU fields. Clear current projection before a new launch; retain historical data only in explicitly named history, never mixed into current status.
2. Generate a `crypto/rand` safe nonce of 32 bytes encoded as 64 lowercase hex characters; reject user-supplied nonce switches.
3. Generate a launch-unique absolute report path under `<UDD>/Trace Fingerprint/reports/<nonce>.json`; reject user report paths.
4. Add a per-UDD single-flight lock shared by list/detail/API/RPA/restart callers. A second concurrent start joins the same in-flight result or returns `fingerprint-launch-in-progress`; it never writes another nonce/report/ack into the same UDD.
5. Before launch, capture existing status/report metadata and digest; remove stale ack for this nonce only through safe file replacement rules.
6. Append exactly one internal nonce and report switch after filtering, then start Chromium.
7. Parse status with size limits and duplicate-key rejection according to pinned `WriteTraceFingerprintRuntimeStatus`. Require exact types for `schemaVersion:int=2`, `generation:string`, `launchNonce:string`, `pid:int>0`, `state:string(finalized|terminal-failed)`, `profileDigest:string`, `reportGeneration:string`, `errorCode:string`, `effectiveMode:string`, `requestConstraintDigest:string`, and `attemptConfigDigest:string`. Allow unknown additive schema-v2 fields instead of rejecting forward-compatible output.
8. Validate report against status: generation, profileDigest, attemptConfigDigest, requestConstraintDigest, committed/execution-verified state, and report generation. Do not recompute Chromium digest algorithms. Compare status/report digest equality and compare requested modes/constraints field-by-field against manager intent.
9. Validate relaunch PID by live process identity: executable/core path, UDD, nonce, and process-chain evidence; do not require the final PID to equal the short-lived launcher PID.
10. Wait for CDP stability and matching finalized status/report in either arrival order. Terminal status fails immediately with structured error.
11. Atomically write `<UDD>/Trace Fingerprint/runtime-ack-v2.json` via same-directory temp file, flush, close, and replace. Ack contains only the exact typed fields `schemaVersion`, `generation`, `launchNonce`, final `pid`, and `profileDigest`.
12. Only after ack succeeds call `markProfileRunningLocked` and set DebugReady. Ack write failure remains not-running and retries within bounded launch timeout.
13. Replace port-only startup promotion. For manager restart with an already-running Chromium, restore Running only after validating live final PID plus matching status, report, and existing ack; otherwise expose process-observed/unverified state and require recovery/restart.
14. Running-profile new-window command forwarding reuses the existing acknowledged runtime projection and marker; it does not issue a nonce or wait for another status.
15. Add tests for concurrent same-UDD starts, stale status replay, nonce/PID/schema/state/generation/report/digest mismatch, unknown additive fields, duplicate keys, report-before-status/status-before-report, relaunch PID, terminal failure, malformed/oversize JSON, atomic ack retry, manager restart/crash recovery, new-window reuse, stop/clone/restore clearing, and ack-before-Running order.

**Verification:** focused protocol/start/runtime tests; Chromium `manager_runtime_commit_ack` and `manager_runtime_projection_schema` source checks pass.

### Task 6: Complete List, Detail, And Runtime Readback

**Files:** profile types/proto/UI list/detail/fingerprint status components and tests.

**Why:** Current UI shows only partial persona/status and still centers `runtimeWarning`/CDP state.

**Impact/Compatibility:** Runtime fields remain read-only. UI never writes `personaId` or derives effective policy.

**Steps:**
1. Starting/running rows show their stable current-launch `#NN`; non-running rows show dynamic page-local previews from unleased values. Rows also show migration block, requested/effective mode, committed/degraded/fallback indicator, isolation level, and final status.
2. Detail/edit status section shows requested/effective platform/profile/gpu, configuration/runtime fallback and reason, personaId, presentation GPU, execution GPU, backends, generation, and report timestamp.
3. Distinguish process starting, Chromium finalizing, ack pending, Running, DebugReady, terminal failed, and migration blocked.
4. Show “changes apply after restart” by comparing persisted requested fields with the acknowledged report's requested fields; do not attempt to reproduce Chromium's constraint-digest algorithm.
5. Remove misleading fingerprint argument counts. Keep page-relative labels only for non-running rows, always excluding backend-reported leases; running rows display their lease.
6. Add component/model tests for auto/manual/native/SwiftShader/WARP/degraded/fallback/migration states.

**Verification:** frontend tests/build and manual screenshots at desktop/mobile widths.

### Task 7: Migrate Every Ingress, Backup, Cloud, And Recovery Path

**Files:** profile backup/full DB backup/cloud/transfer/LaunchCode/API/recovery/config/YAML and tests.

**Why:** Full conformance fails if any secondary path drops seed/snapshot, bypasses marker leasing, writes legacy arrays, injects protected args, or bypasses runtime ack.

**Impact/Compatibility:** Define explicit operation semantics:
- clone/import-as-new: copy intent, generate new seed, own no marker until start, never copy personaId;
- same-instance full restore: preserve seed, intent, migration snapshot/journal; runtime marker is neither backed up nor restored;
- legacy import: preflight then explicit confirmation;
- temporary internal launches: reserve a normal runtime lease and use the full status/ack gate.

**Steps:**
1. Audit and migrate exact owners: `backend/internal/browser/profile.go`, `backend/app.go` bootstrap/settings, `backend/proto_browser.go`, `backend/internal/launchcode/profile_api.go`, `backend/app_launchcode.go`, `backend/app_profile_backup.go::replayProfileBackupPlainCookieTask`, `backend/app_backup_ops.go`, `backend/app_cloud_sync.go`, `backend/app_cloud_sync_transfer.go::exportProfilePlainCookieSnapshot`, `backend/cmd/profile-recover/main.go`, `backend/window_sync_candidates.go::ensureWindowSyncProfilesReady`, and `backend/app_rpa_designer.go` at its `BrowserInstanceStartWithParams` call.
2. Add v2 seed/intent/snapshot/journal columns to every full-backup merge whitelist and restore identity check. Explicitly exclude runtime marker leases and runtime projections from config identity restore.
3. Version profile packages; never include runtime projection as writable config and never expose raw seed in ordinary export. Exact encrypted same-instance restore may carry seed only inside protected full backup.
4. Reject protected launch args at save/import/API boundaries with stable reason codes, while final launch filtering remains defense-in-depth.
5. Remove normal-path writes of `FingerprintArgs` and `DefaultFingerprintArgs`; literals remain only in converter, tombstone metadata, docs, and negative tests.
6. Generate a parameter-by-parameter manager matrix from Chromium's 41-entry JSON contract. Prove for every entry: classification, allowed source, value validation, serialization or manager-only removal, derived-switch rejection, and both `--key=value`/separate-value bypass forms.
7. Add entry-point matrix tests proving seed semantics, marker lease/release behavior, and protected-switch rejection.

**Verification:** backup/cloud/LaunchCode/recovery tests, full Go suite, negative source scans.

### Task 8: Cross-Repository Audit, Runtime Matrix, And SHA Pin

**Files:** tests/evidence; Chromium machine contract manager SHA only after manager commit. Do not alter approved behavior docs to hide failures.

**Why:** Chromium schema v2 explicitly rejects a manager that lacks runtime handshake/projection or whose pinned SHA differs from audited source.

**Impact/Compatibility:** No platform build/release in this task. Runtime tests use the already built/current v2 kernel where available; missing platform evidence remains explicit.

**Steps:**
1. Run focused and full manager tests/build; run `git diff --check` and findings-first review.
2. Run negative scans for fingerprint randomizers, retired writes, user personaId, raw seed API/log, unknown args passthrough, duplicate marker owner, and port-only Running promotion.
3. Capture final CLI fixtures for platform auto/manual, no-platform native/SwiftShader/WARP, and marker 1/9/10/99.
4. Run real Chromium scenarios for auto/manual/native/SwiftShader/WARP plus status/report/ack mismatch probes; verify each running row's lease equals its argv/icon and is released after stop.
5. Commit manager changes, ensure task checkout is clean, record full SHA and committed file list.
6. Before changing Chromium authority, request explicit permission to publish/push the manager commit, then verify the full SHA is reachable from the configured `manager_authority.repository`. If publication is not authorized, stop at `needs-publication` and do not pin an unreachable SHA.
7. Update Chromium machine contract `manager_authority.sha` to the published full manager SHA in a separate Chromium commit. If audited owner files moved, update exact external source-check paths/tokens in the same reviewed contract change; otherwise change SHA only.
8. Run Chromium patch audit with `--manager-source` and `--manager-sha`; both required external checks must pass.
9. Update factual manager current-behavior documentation, including `docs/fingerprint-browser-instance-parameters.md`, only after implementation/tests pass; keep the approved migration guide unchanged.
10. Record uncovered platform/T4 evidence without claiming cross-platform completion.

**Verification:** all commands in plan header plus runtime fixture matrix and Chromium audit.

## Verification Matrix

| Surface | Required evidence |
| --- | --- |
| Auto/manual/no-platform | exact final argv and mode tests |
| Secure identity | unique create/copy seeds; stable edit/restart/restore seed |
| Marker/icon | exclusive runtime lease 1..99, running `#NN`, one argv switch, Chromium-only rendering, release after stop |
| Legacy migration | read-only preflight, explicit atomic confirm, rollback, idempotence |
| Protected switches | save/import/API rejection plus final argv absence |
| All 41 parameters | generated classification/value/source/serialization/bypass matrix |
| Runtime commit | nonce/status/report/PID/generation match, atomic ack, ack-before-Running |
| Runtime UI | requested/effective/fallback/degraded/persona/GPU/generation display |
| Backup/cloud/recovery | operation-specific seed/snapshot semantics; runtime leases excluded |
| Cross-repo | clean manager SHA pinned and Chromium external audit green |

## Stop Conditions

- `done`: all manager tests/build, runtime handshake matrix, marker matrix, 41-parameter matrix, negative checks, clean published manager commit, and Chromium external audit pass. Real profiles may remain explicitly migration-blocked without invalidating code completion; no blocked profile may launch.
- `needs-verification`: implementation is green locally but real v2 kernel/T4 runtime evidence is unavailable.
- `needs-publication`: manager work is verified locally but publication/push approval or remote reachability is absent, so Chromium SHA pin is prohibited.
- `blocked`: Chromium status/report schema in checked source differs from pinned baseline, process identity cannot be verified safely, or frontend test baseline conflicts with concurrent work.
- `scope-exceeded`: a change requires Chromium persona/catalog behavior modification rather than manager adaptation.

## Risks And Retirement

- Profile count is unlimited, but at most 99 Browser processes may hold marker leases concurrently. The 100th start is rejected without changing profile data; stopping any leased instance frees capacity.
- Runtime relaunch PID validation is security-sensitive; executable/UDD/nonce identity must replace launcher-PID assumptions.
- Full DB restore and profile package import have different identity semantics; tests must prevent accidental seed reuse or rotation.
- `FingerprintArgs`, `DefaultFingerprintArgs`, frontend reservation state, sorted-profile running-marker fallback, and CDP-only readiness remain temporary debt only until their replacement task is verified; completion requires zero normal-path ownership.
- No real user data migration is executed by this plan without explicit scoped confirmation.

## Execution Route

- Decision: inline batches in a dedicated worktree, with independent findings-first reviews after Tasks 1-4 and Tasks 5-7.
- Evidence: tasks share Profile/proto/launch contracts, so parallel builders would overlap heavily; reviewer investigations can remain parallel.
- Fallback: if the latest clean baseline already integrates concurrent RPA/frontend-test changes, rebase the task worktree before Task 0 and rerun baseline checks.
- User confirmation required: no for code/fixtures/runtime marker leases; yes before applying fingerprint migration to real profiles or triggering Chromium platform builds/releases.
