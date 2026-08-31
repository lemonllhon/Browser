# Fingerprint Profile v2 Manager Migration Plan

**Goal:** Implement every manager-side behavior defined by `docs/fingerprint-profile-v2-manager-migration-guide.md` that does not depend on an undefined Chromium status/ack or catalog-preflight interface, while making those deferred gaps explicit and non-active.

**Architecture:** `browser.FingerprintIntent` is the only active persisted fingerprint configuration. The manager owns a cryptographically random stable root seed, validates intent, and a single backend finalizer emits Chromium CLI. Legacy arrays are read only by one preflight converter and retained as a recoverable snapshot until a user-confirmed migration API commits them. React edits structured intent and never creates seeds, personas, or fingerprint CLI.

**Tech Stack:** Go, SQLite, protobuf-compatible custom wire codec, React/TypeScript, YAML configuration, Wails 3.

**Baseline/Authority Refs:** `docs/fingerprint-profile-v2-manager-migration-guide.md`; `C:/Users/Lemon/Desktop/chromium/docs/fingerprint-profile-parameter-contract-v2.md`; manager baseline `b370253e194a04c2086b36af91a85c892e12cd34`; task start HEAD `e35501d4426dfffd44ce4fff04659769adbdc2cd`.

**Compatibility Boundary:** Do not mutate existing profile rows automatically. Keep one version-aware legacy reader, a legacy snapshot, migration state, and journal revision. New records and explicit saves write v2 only. Do not delete instances, user-data directories, cookies, login state, backups, legacy snapshots, or live data. Do not invent Chromium status/ack, nonce transport, or persona-catalog contracts.

**TDD Route:**
- Mode: off
- Decision: skipped
- Strict authority: not applicable
- Test posture: post-change regression
- Reason: automatic TDD is disabled; this migration uses focused regression and negative source checks after each coherent slice.
- Verification: focused Go package tests, full Go tests, frontend build, protocol tests, and source scans.

**Verification:** `go test ./backend/internal/browser ./backend/internal/database ./backend/internal/transport/protoipc ./backend`; `go test ./...`; `npm run build` in `frontend`; negative `rg` scans for retired randomizers, retired writes, and passthroughs.

## Scope Check

### BaselineUsageDraft
- Required baseline refs: manager migration guide and Chromium v2 target contract.
- Acknowledged before plan refs: both refs, current model/DAO/launch/UI owners, database migrations, protocol and backup owners.
- Cited in plan refs: both refs and pinned manager baseline.
- Missing refs: complete runtime status schema, ack schema, launchNonce transport, Chromium catalog/preflight API.
- Decision: continue with all independent manager work; defer only missing-interface behavior.

### Requirement Ready Check
- Requirement source refs: manager migration guide sections 4-8, 10-15.
- Goals and scope refs: guide sections 1, 3, 5, 7, 8, 12, 13.
- User / scenario refs: platform auto/manual, no-platform GPU, create/edit/copy/batch/import/backup/start/cleanup.
- Acceptance / verification criteria refs: guide sections 14 and 15.
- Open blocker questions: exact status/ack and Chromium manual catalog validation contracts.
- Decision: ready for bounded implementation; blocked surfaces remain explicit gaps.

### Change Necessity
- User-visible need: stop manager persona synthesis and make stable structured intent authoritative across every ingress.
- No-change / non-code option: documentation cannot remove active randomizers, string authority, seed rotation, or raw bypasses.
- Minimum change boundary: browser model/DAO/migration/finalizer, all profile ingress owners, protobuf/wire mapping, frontend intent UI, defaults and tests.
- Decision: code-change.

### Existence Check
- Proposed new surface: versioned intent, migration projection, runtime projection, legacy migration operations.
- Existing owner / reuse candidate: `browser.Profile`, `ProfileDAO`, `normalizeProfileFingerprintArgs`, backend launch assembly, existing browser protocol.
- Why existing surface is insufficient: it stores only raw arrays and has no transaction covering intent plus migration journal.
- Creation proof: add fields and transaction methods to existing profile owner/DAO rather than a parallel service.
- Entropy / retirement impact: new intent replaces active `FingerprintArgs`; old arrays survive only inside the named legacy converter/snapshot.
- Decision: reuse-existing.

### Architecture Integrity Lens
- Invariant: one stored intent and one backend CLI finalizer; Chromium alone composes persona.
- Canonical owner / contract: `browser.FingerprintIntent` and the v2 manager guide.
- Responsibility overlap: Go/React/Serializer hardware randomizers and free-form fingerprint arrays.
- Higher-level simplification: route all ingress through profile validation and finalization instead of filtering separately in callers.
- Retirement / falsifier: active randomizer or direct fingerprint CLI construction outside finalizer fails verification.
- Verdict: proceed.

## Execution Readiness View
- Intent Lock: structured v2 intent and stable secret seed; no manager persona construction.
- Scope Fence: manager-only independent work; no Chromium repository edits and no guessed runtime protocol.
- Baseline Lock: cited v2 manager guide remains unchanged.
- Approved Behavior: mode matrix, manual constraints, secure seed, CLI rules, migration preflight/commit, ingress filtering, read-only projections.
- Owner / Contract Constraints: one backend finalizer; frontend never sees root seed; personaId is read-only runtime data.
- Compatibility Boundary: old data is not automatically rewritten; explicit migration preserves snapshot and journal atomically.
- Retirement Boundary: old arrays and five tombstones are migration-only after caller cutover.
- Task Batches: model/persistence; ingress/finalizer; frontend; verification/retirement.
- Test Obligations: mode matrix, seed lifecycle, migration fixtures/idempotence/rollback, bypass negatives, copy/restore/cleanup, frontend build.
- Review Gates: architecture and anti-entropy review before completion.
- Drift / Rewind Rules: stop if a second writer, randomizer, guessed Chromium contract, or live-data mutation appears.
- Evidence Required Before Completion: commit SHA, file list, commands/results, CLI fixtures, migration fixtures, tombstone scan, deferred-gap list.
- Advisory Boundary: method-pack execution guidance only; not completion authority.

## Tasks

### Task 1: Structured Intent And Persistence
**Files:** `backend/internal/browser/types.go`, new focused browser fingerprint owner files/tests, `backend/internal/database/sqlite.go`, `backend/internal/browser/profile_dao.go` and tests.

**Why:** Establish the sole active v2 model, secret handling, validation, and atomic persistence boundary.

**Impact/Compatibility:** Additive SQLite columns only; no row rewrite. API projections omit raw root seed.

**Steps:**
1. Define v2 intent, 15 manual constraints, locale/window/privacy intent, migration record, public projection, and runtime projection.
2. Add `crypto/rand` fixed-format seed generation, digest projection, mode validation, and deep-copy helpers.
3. Add SQLite columns for v2 intent, secret seed, legacy snapshot, migration state/journal, and runtime projection.
4. Update DAO scans/upserts and add a transaction method for user-confirmed migration commits.
5. Add focused model, seed, DAO, migration rollback, and idempotence tests; run the focused packages.

### Task 2: Legacy Preflight And One Finalizer
**Files:** `backend/fingerprint_random.go`, `backend/internal/browser/profile_args.go`, `backend/browser_launch_args.go` and tests.

**Why:** Replace active randomization with deterministic serialization and one read-only legacy classifier.

**Impact/Compatibility:** Legacy data remains readable but cannot launch until migrated or explicitly resolved when ambiguous.

**Steps:**
1. Implement legacy classification for auto/manual/SwiftShader/WARP/native-proof/ambiguous plus five tombstones and warnings.
2. Implement v2 intent validation and exact platform-auto/platform-manual/no-platform CLI serialization.
3. Reject/filter every protected switch, including separate-value forms, with stable reason codes.
4. Remove `math/rand`, launch-time completion, profile-ID seed derivation, and manager hardware catalogs.
5. Add mode, CLI fixture, legacy fixture, and bypass tests; run focused tests and negative scans.

### Task 3: Migrate All Backend Ingress Owners
**Files:** profile create/update/copy/defaults, settings/config, launch, cookie cleanup, backup/import/export/cloud/LaunchCode/API and protocol/wire owners found by repository scans.

**Why:** A v2 model is not authoritative while any ingress writes or launches raw arrays.

**Impact/Compatibility:** New/create/update/import writes v2. Existing legacy records are projected as migration preflight and remain untouched until confirmation. Copy gets a new seed; restore preserves the same instance seed; cookie cleanup preserves identity.

**Steps:**
1. Route create/update/defaults through intent validation and server-side seed creation.
2. Route copy through intent clone plus fresh seed; preserve seed for same-instance backup restore.
3. Stop cookie/cache cleanup from changing fingerprint identity.
4. Add v2 fields to protobuf and custom wire mapping without exposing raw seed or writable runtime/persona fields.
5. Update backup/import/export/cloud/LaunchCode/API to read legacy once, write v2, and sanitize launch arguments.
6. Replace launch assembly with the sole finalizer and block unresolved migrations.
7. Update default YAML/config to structured intent and remove protected GPU defaults.
8. Run focused ingress, protocol, backup, cleanup, and launch tests.

### Task 4: Structured Frontend Intent UI
**Files:** browser TypeScript types/API, `fingerprintSerializer.ts`, `FingerprintPanel.tsx`, `BrowserEditPage.tsx`, `BatchRandomFingerprintModal.tsx`, settings/default UI, related tests.

**Why:** React must stop generating seeds/personas and stop constructing fingerprint CLI.

**Impact/Compatibility:** Opening an old record is read-only. Users can choose platform auto/manual or no-platform GPU. Manual catalog compatibility is reported as pending Chromium validation rather than guessed by the manager.

**Steps:**
1. Replace fingerprint array types with public structured intent and migration/runtime projections.
2. Convert serializer into pure structured normalization/validation with no CLI or random functions.
3. Rebuild panel around the two top-level modes, auto explanation, 15 optional manual constraints, seed digest/status, and runtime/migration readback.
4. Remove seed/report/font-mode inputs, random hardware controls, renderer randomization, presets that synthesize personas, and unknown passthrough.
5. Make edit initialization read-only and validate mode/manual minimum only on explicit save.
6. Make batch creation reuse an intent template while backend creates an independent seed; remove `--disable-gpu*` defaults.
7. Update settings/default UI and run the frontend build.

### Task 5: Verification, Retirement, And Commit
**Files:** tests and implementation files changed above; no changes to the migration guide.

**Why:** Prove both that v2 works and old owners no longer carry active behavior.

**Steps:**
1. Run focused package tests and fix regressions without reintroducing compatibility writers.
2. Run `go test ./...` and `npm run build`.
3. Run negative source scans for fingerprint `Math.random`, fingerprint `math/rand`, hardware randomizers, retired writes, raw unknown passthrough, and writable personaId.
4. Inspect `git diff`, verify the guide is unchanged, and record deferred Chromium interface gaps.
5. Commit the coherent migration and record full SHA, change list, test output summary, CLI/migration fixture locations, and no-live-data-migration declaration.

## Risks And Retirement
- Manual constraint format can be validated locally, but catalog compatibility remains Chromium-owned and cannot be claimed until its API exists.
- Runtime status/ack remains deferred; current Running/DebugReady semantics cannot be represented as v2-complete.
- Existing user rows remain legacy and launch-blocked where ambiguity exists until explicit preflight confirmation and commit.
- Five tombstones remain literals only in the legacy converter, migration metadata, and negative tests.
- No live-state migration or deletion is authorized by this plan.
