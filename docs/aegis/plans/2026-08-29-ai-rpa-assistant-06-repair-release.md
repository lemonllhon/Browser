# Plan 6: Bounded Repair, Session Retention, Benchmarks, And Release

## Goal

Complete the AI-assisted RPA loop with backend-issued RepairScope, two-attempt
failure chains, resume-safe checkpoint validation, local redacted session
retention, repair/session UI, backup revalidation, deterministic/model-quality
benchmarks, viewport evidence, packaged cross-platform verification, and
completion-time ADR/baseline review.

## Architecture

`backend/internal/rpaassistant/repair` owns failure classification, immutable
scope, attempt reservation, repair generation, and resume safety. Plan 2's
private store adds session/event/failure-chain tables. Exact pre-node checkpoints
are memory-only; persisted state contains only sanitized evidence, hashes,
attempts, and expiry. Repair reuses Plan 5 admission/commit and Plan 4 preflight /
permit paths. A deterministic fixture server and benchmark command own quality
evidence; external model runs require explicit paid-resource authorization.

## Tech Stack

- Plans 1-5 contracts, InferenceService, grounding, admission, Risk Policy, and Runner.
- Separate local-private SQLite store.
- Go fixture/benchmark commands and `httptest` mock provider.
- React/Vitest and Plan 5 Playwright harness.
- Existing Taskfile and Windows/macOS/Linux publish workflows.

## Baseline / Authority Refs

- `docs/aegis/BASELINE-GOVERNANCE.md`.
- Initial baseline and approved design sections 5.3, 13, 16, 18, 20-24, and 26.
- Plans 1-5 gate evidence.

## Compatibility Boundary

- Manual selector repair remains available and consumes no AI attempt.
- Default post-repair verification starts from workflow beginning.
- Failed-node resume is offered only for backend-classified resume-safe changes
  with a matching one-use memory checkpoint and normal Plan 4 authorization.
- Restart preserves failure-chain counts but invalidates exact resume checkpoints.
- Disabling retention or clearing assistant history does not clear RPA run
  history, provider settings, or unexpired repair counters.
- Native selectors/bindings remain in workflow exports/backups; private assistant
  copies, sessions, page context, and keys remain excluded.

## TDD Route

- Mode: off.
- Decision: skipped.
- Strict authority: not applicable.
- Test posture: minimum repair/persistence/release implementation followed by
  failure injection, race, archive canary, fixture, benchmark, Playwright,
  packaged-build, and full regression evidence.
- Reason: TDD mode is off; completion claims still require broad fresh evidence.
- Verification: commands and gated external benchmark below.

## Verification

```powershell
go test ./backend/internal/rpaassistant/... ./backend/internal/rpa ./backend/internal/backup ./backend/internal/transport/protoipc ./backend -count=1
go test -race ./backend/internal/rpaassistant/... -count=1
go test ./backend/... -count=1
go test ./... -count=1
npm run test --prefix frontend
npm run build --prefix frontend
npm run test:e2e --prefix frontend
go run ./backend/cmd/rpa-assistant-benchmark --manifest qa/rpa-assistant/benchmark.v1.json --mode deterministic
task build
git diff --check
```

External model-quality gate, run only after the user authorizes paid network
calls and configures `TRACE_RPA_AI_BENCHMARK_URL`,
`TRACE_RPA_AI_BENCHMARK_MODEL`, and `TRACE_RPA_AI_BENCHMARK_KEY`:

```powershell
if (-not (Test-Path Env:TRACE_RPA_AI_BENCHMARK_URL) -or -not (Test-Path Env:TRACE_RPA_AI_BENCHMARK_MODEL) -or -not (Test-Path Env:TRACE_RPA_AI_BENCHMARK_KEY)) { throw 'AI benchmark environment is not configured' }
go run ./backend/cmd/rpa-assistant-benchmark --manifest qa/rpa-assistant/benchmark.v1.json --mode model-quality --repeat 10
```

## Planning Readiness

### Requirement Ready Check

- Requirement source: approved bounded repair, retention, benchmark, and release
  design.
- Scenario: failed trial receives at most two scoped AI repair attempts, commits
  through normal admission, and reruns safely with auditable local evidence.
- Acceptance: deterministic gates 100%, 45/50 valid first patches, 43/50 complete
  within two repairs, privacy/backup/platform/viewport gates.
- Open blockers: Plans 1-5 and explicit paid authorization for the external
  quality benchmark.
- Decision: ready for deterministic implementation; external benchmark is an
  execution-time authorization gate.

### Change Necessity

- User-visible need: diagnose and repair failed generated workflows without
  unbounded retries or stale-state execution.
- No-change option: rely only on existing manual selector repair.
- Why insufficient: the approved product includes AI repair, session audit,
  bounded attempts, and measured release quality.
- Minimum boundary: repair domain, private migrations, Runner checkpoint adapter,
  repair/session UI, and verification tooling.
- Decision: code-change.

### Existence Check

- New surfaces: RepairScope/service, failure-chain persistence, memory checkpoint,
  session/event store, fixture server, benchmark command, release gates.
- Reuse: existing run logs/history, manual selector repair, Plan 5 admission,
  Plan 4 preflight/permit, Plan 2 private DB/backup policy, Playwright.
- Why insufficient: current resume JSON lacks hash/target/checkpoint authority and
  current history cannot enforce attempts/retention.
- Creation proof: each owner enforces an approved recovery, persistence, or
  release-evidence boundary.
- Entropy impact: no second patch engine, provider, or run path; benchmark tooling
  is test/release-only.
- Decision: add-with-proof.

### Architecture Integrity Lens

- Invariant: repair is a scoped patch; normal admission and Runner remain owners.
- Canonical owners: repair domain, private store, existing run history for actual
  execution evidence.
- Overlap to avoid: forwarding raw logs, model deciding scope/resume safety,
  session clear resetting attempts, separate repair executor.
- Higher-level simplification: one admission/commit path for creation,
  modification, and repair.
- Retirement: exact checkpoints disappear after restart/expiry; no compacted
  resume fallback.
- Verdict: proceed after Plan 5.

### BaselineUsageDraft

- Required refs: governance, initial baseline, approved design, Gates 1-5.
- Acknowledged before planning: run/checkpoint/log/backup/private-store/UI/release
  owners and current workflow CI behavior.
- Cited in this plan: all required refs.
- Missing refs: external paid/provider/platform evidence remains execution-gated,
  not a planning blocker.
- Decision: continue.

### Plan Pressure Test

- Owner / contract / retirement: repair scopes existing admission; private store
  audits; existing Runner executes; benchmark/release tools stay nonproduction.
- Architecture integrity: no repair patch engine/provider/Runner duplication.
- Verification: race, privacy/erasure/archive, deterministic benchmark, paid gate,
  Playwright, package/CI, ADR/baseline.
- Executability: nine ordered tasks with focused commands and authorization gates.
- Pressure result: proceed after Gate 5.

### Complexity Budget

- Artifact class: source, test, persistence, release, and decision complexity.
- Current pressure: LogsPanel/run logic in giant owners; release CI has narrow
  tests.
- Projected pressure: within repair/store/UI/tooling owners; over-budget if new
  logic enters giant files or production app gains fixture fallbacks.
- Budget result: at-risk and governed.
- Planned governance: TaskStartSnapshot, LogsPanel extraction, frontend/backend
  wiring budgets, no production fixture/provider path.

### Plan-Time Complexity Check

- Existing pressure: LogsPanel and resume/run logic live in giant files; release
  workflows have narrow existing tests.
- Better boundary: repair package, private store extensions, extracted LogsPanel,
  test-only fixture/benchmark commands.
- Recommendation: extract/add focused owners; giant files receive hooks/props only.

### Execution Readiness View

- Intent Lock: bounded repair, retention/audit, benchmark, release evidence.
- Scope Fence: no autonomous Agent, unlimited retries, platform billing, or
  production fixture/provider fallback.
- Baseline Lock: Gates 1-5 exact hashes/interfaces/evidence.
- Owner Constraints: repair issues scope; Plan 5 admission commits; Plan 4
  authorization coordinates run/checkpoint; private store retains audit.
- Compatibility: manual repair and normal run modes remain; restart removes
  failed-node resume but preserves attempt counters/full rerun.
- Retirement: no compact resume fallback or private data migration to app DB.
- Task Batches: scope/attempts, private store, checkpoints, repair generation,
  UI, erasure/backup, benchmark, release gates, ADR/baseline.
- Test Obligations: exact race/erasure/archive/benchmark/math/E2E/platform gates.
- Review Gates: feature-complete handoff after deterministic M0-M2; release-ready
  only after authorized M3 evidence.
- Drift / Rewind: missing repair metadata rewinds Plan 1; admission/permit/context
  interface mismatch rewinds the owning plan and all downstream gates.
- Evidence: attempt/state tables, checkpoint races, canaries, benchmark JSON,
  screenshots, CI/package receipts, ADR/runtime baseline.
- Advisory Boundary: planning guidance, not completion authority.

### TaskStartSnapshot

Before first write, record branch/status, Gates 1-5 evidence/hashes, current
LogsPanel/giant-owner line counts, private DB migration version, backup canary
results, and current CI matrix. Record unrelated worktree paths.

### Execution Unit Rule

Execute one scope field, attempt transition, migration, purge operation,
checkpoint state, UI state, benchmark metric, or CI job change per 2-5 minute
unit. Run the task-focused command after each file group. Remote/paid/release
operations remain stopped until their explicit execution authorization.

## File Map

### Create

- `backend/internal/rpaassistant/repair/types.go`, `scope.go`, `resume.go`,
  `service.go`, and focused tests.
- `backend/internal/rpa/authorization/repair_resume.go` and concurrency tests.
- Private-store session/repair files and migrations under
  `backend/internal/rpaassistant/store/`.
- `backend/internal/rpaassistant/store/downgrade.go` and destructive-flow tests.
- `backend/rpa_assistant_repair_adapter.go` and tests.
- `frontend/src/modules/browser/rpa-assistant/RepairFailureView.tsx` and tests.
- `frontend/src/modules/browser/rpa-assistant/AssistantSessionList.tsx` and tests.
- Extracted `frontend/src/modules/browser/rpa/LogsPanel.tsx` and compatibility
  tests.
- `backend/internal/rpaassistant/fixture/` fixtures/mock provider package.
- `backend/cmd/rpa-assistant-fixture-server/main.go`.
- `backend/cmd/rpa-assistant-benchmark/main.go` and tests.
- `backend/cmd/rpa-assistant-packaged-smoke/main.go` and tests.
- `backend/app_rpa_assistant_smoke.go` and tests.
- `qa/rpa-assistant/benchmark.v1.json` and expected deterministic results.
- Additional Playwright specs/screenshots for repair/sessions/settings/release.

### Modify

- Plan 2 private-store migrations/settings/purge and backup canaries.
- Plan 5 orchestrator/admission/IPC/client/dock owners.
- Plan 2 `AIProviderSettingsSection.tsx` and provider settings IPC for
  confirmation-gated downgrade purge.
- Plan 4 run adapter/context and focused Runner tests.
- Plan 1 catalog is read-only. If `repairPolicy` or resume-safe metadata is
  incomplete, stop, rewind Plan 1, update its hash/version, and rerun Gates 1,
  3, 4, and 5 before resuming Plan 6.
- `RpaDesignerPage.tsx` and `app_rpa_designer.go` wiring only.
- `main.go` wiring for hidden packaged smoke mode; it must reject default or
  nonempty user state roots and never start a browser/profile.
- `.github/workflows/publish-windows.yml`, `publish-macos.yml`, and
  `publish-linux.yml` to run the relevant deterministic gates before packaging.
- `Taskfile.yml` only if a reusable deterministic QA task removes command
  duplication without changing existing build tasks.

## Task 1: Define RepairScope, Failure Chains, And Attempt Semantics

**Files:** repair types/scope tests and read-only Gate-1 catalog contract.

**Why:** model repair must not expand beyond the observed failure or bypass the
two-attempt limit.

**Change Necessity:** “neighboring nodes” and retry counters are not current
runtime concepts.

**Impact / Compatibility:** additive repair mode; normal modify/manual repair is
unchanged.

**Steps:**

1. Define typed failure categories: selector missing/ambiguous/stale, timeout,
   navigation, assertion/condition, input/config, provider-independent runtime,
   policy, cancellation, and unsupported.
2. Build immutable `RepairScope` from failed run/step/node with exact allowed
   existing node IDs, edge IDs, new-node attachment boundaries, operation kinds,
   config paths, and evidence hash. Bind opaque scope ID/digest to failure-chain
   ID, workflow/base/execution hash, catalog version/hash, failed run/step/node,
   issued/expiry time, and sanitized evidence digest.
3. Include immediate predecessor/successor only for category-approved wait,
   condition, or edge fixes; exclude settings, unrelated variables/deletion, and
   nodes beyond one hop.
4. Consume Gate-1 catalog `repairPolicy` and resume-safe paths unchanged; model
   rationale and UI cannot expand them. UI displays scope read-only.
5. Define failure chain by failed run+step, 24-hour UTC expiry, max two reserved
   attempts, and states available/reserved/completed/exhausted/expired.
6. Reserve one attempt transactionally immediately before InferenceService invocation.
   Cancellation/timeout/crash after reservation consumes it; failures before do
   not. Manual repair consumes none.
7. Define one round as one initial InferenceService/provider operation plus at most one same-
   protocol schema-correction operation for structurally malformed output. The
   reservation reaches one durable provider outcome: `admission_created`,
   `validation_rejected`, `provider_failed`, `cancelled`, `invalid_output`,
   `policy_rejected`, or `process_interrupted`. `validation_rejected` stores the
   typed schema/graph/scope reason when no admission is created. Startup converts a reserved/no-terminal operation to
   `process_interrupted`.
8. Track admission disposition separately as `admission_pending`, `discarded`,
   `commit_rejected`, or `committed`, with typed reason/timestamp. Validation
   rejection, user discard, commit rejection, and process interruption do not
   refund the round. Concurrent starts share a uniqueness constraint and only one
   can reserve the next ordinal.
9. Store scope ID/digest in every repair admission and recheck all scope/hash/
   catalog/evidence bindings during commit.
10. Preserve unexpired chains across restart, retention-off, and history clear.
11. Add scope, expiry, concurrency, reservation-failure, crash/restart, every
   terminal outcome, correction-within-round, discard, and manual
   repair tests.

**Focused verification:**

```powershell
go test -race ./backend/internal/rpaassistant/repair ./backend/internal/rpaassistant/store -run 'Test(RepairScope|RepairRound|AttemptReservation|FailureChain).*' -count=20
```

Expected: scope digest changes on every bound input, only two unique ordinals can
reserve, correction stays in one round, and no terminal path refunds an attempt.

## Task 2: Extend The Private Store For Sessions And Repair State

**Files:** Plan 2 store migrations/session/repair/purge tests.

**Why:** local audit, retention, and failure limits must survive restart without
entering app DB or backup.

**Change Necessity:** current run-history blob is execution evidence, not a
private assistant session or attempt owner.

**Impact / Compatibility:** private DB only; existing app migrations unchanged.

**Steps:**

1. Add private migrations for assistant sessions, allowlisted events, failure
   chains, repair attempts, and cleanup tombstones.
2. Enable `PRAGMA secure_delete=ON` on every private-store connection and assert
   it at open/migration tests.
3. Store only redacted user/assistant text, TaskSpec, canonical patch/report,
   accept/reject, provider/model/protocol/usage, definition hashes, run/step link,
   failure scope, attempts, and timestamps.
4. Prohibit raw PageContext, screenshots, form values, complete logs, credentials,
   and exact memory checkpoints at repository boundaries and serialization tests.
5. Implement 30-day UTC retention, purge at startup/every 24 hours, and bounded
   session/event sizes.
6. Implement retention disable as transactional session purge then setting
   change; cancelled/failed purge leaves retention enabled.
7. Implement transactional Clear Assistant History without clearing provider
   settings, RPA history, or unexpired failure chains.
8. Enter exclusive maintenance, complete logical secure delete, run `VACUUM`,
   then final `PRAGMA wal_checkpoint(TRUNCATE)`; byte-scan DB/WAL/SHM canaries.
   If physical erasure fails, return
   `erasure_incomplete`, retain a cleanup tombstone, and do not claim clear
   success until retry passes.
9. Mark links “run unavailable” when RPA history is pruned; do not copy full run
   results into private DB.
10. Test migration repair, concurrency, rollback, restart, expiry boundaries,
   clear/purge failures, and privacy canaries.

**Focused verification:** `go test ./backend/internal/rpaassistant/store -run
'Test(SessionMigrations|Retention|ClearHistory|SecureDelete|WALTruncate|ErasureRetry)' -count=1`.
Expected: named tests execute, provider/failure-chain rows survive history clear,
and no cleared canary remains in DB/WAL/SHM after success.

Add confirmation-gated `PurgeForDowngrade`: cancel provider/assistant operations,
delete the OS credential, securely erase every private table including provider
metadata/sessions/counters/settings, close/remove DB/WAL/SHM/private directory,
and verify canaries. Expose it as a destructive AI Settings command with a typed
result. Any failure blocks installation of a binary predating Plan 2 backup deny.

Expose exact audit APIs:

```go
func (s *SessionStore) AppendEvent(ctx context.Context, event AssistantEventRecord) error
func (s *SessionStore) LoadSession(ctx context.Context, sessionID string) (AssistantSession, error)
func (s *SessionStore) ListSessions(ctx context.Context, query SessionQuery) (SessionPage, error)
func (s *SessionStore) ClearSessions(ctx context.Context) (ClearResult, error)
func (s *SessionStore) PurgeExpired(ctx context.Context, now time.Time) (PurgeResult, error)
```

`AppendEvent` is idempotent through a unique `(session_id, request_id,
global_sequence)` constraint; replayed provider/orchestrator events cannot create
duplicate audit rows.

## Task 3: Capture Exact Memory Checkpoints And Classify Resume Safety

**Files:** repair resume owner, Plan 4 run adapter/context, tests.

**Why:** current compact resume JSON lacks enough identity to prove safe
post-repair continuation.

**Change Necessity:** failed-node resume after a graph/config change can execute
with stale variables/page/dependencies.

**Impact / Compatibility:** normal pause/resume remains; AI repair uses an
additional one-use checkpoint ID.

**Steps:**

1. Before each node, capture bounded in-memory pre-node state: run/workflow/
   execution/runStart hash, target/profile IDs, node/dependency hashes, deep-
   cloned variables, last output/status, loop/reserved state, workflow call stack,
   page/binding signature, and timestamp.
2. Do not persist raw variables or exact checkpoint payload in assistant DB.
3. On terminal failure, retain a one-use checkpoint ID in memory for 24 hours or
   until run/session/profile/target close, application restart, or explicit
   revoke.
4. Classify resume-safe only when patch changes selector binding, wait timing, or
   catalog-declared non-output/non-control-flow paths and leaves predecessor,
   variables, dependencies, target, and risk projection compatible.
5. Any node/edge add/remove, control-flow/output/variable/settings change, target
   mismatch, restart, or stale hash forces full rerun.
6. Plan 4 preflight validates but does not consume the checkpoint; it binds
   checkpoint ID/digest and state digest into RunStartSnapshot and any required
   permit.
7. At run start, one authorization coordinator claims the checkpoint, rechecks
   Plan 3 bindings/RunStartSnapshot/risk, validates any permit, then atomically
   commits checkpoint consumption and permit consumption before the first side
   effect. Failed authorization releases the checkpoint claim and leaves the
   permit unconsumed.
8. Add selector/wait safe cases, every unsafe class, restart/expiry, concurrent
   consume, profile/navigation, and risk-change tests.

Use one coordinator lock and explicit transitions:

```go
func (c *ResumeAuthorizationCoordinator) Claim(ctx context.Context, checkpointID, checkpointDigest string) (ResumeClaim, error)
func (c *ResumeAuthorizationCoordinator) CommitWithPermit(ctx context.Context, claim ResumeClaim, permitID string, runStartHash string) (AuthorizedResume, error)
func (c *ResumeAuthorizationCoordinator) Abort(claim ResumeClaim)
```

Checkpoint states are active, claimed, consumed, revoked, expired. Permit states
remain Plan 4-owned. `CommitWithPermit` validates both under the coordinator lock,
then commits both or neither. A claim expiring during validation aborts; expiry
uses `now >= expiresAt`. Abort returns a still-valid checkpoint to active and
does not mutate the permit.

**Focused verification:**

```powershell
go test -race ./backend/internal/rpa/authorization ./backend/internal/rpaassistant/repair ./backend -run 'TestRepairResume(Checkpoint|Preflight|Permit|Concurrent|Restart|Unsafe)' -count=20
```

Expected: preflight never consumes, exactly one authorized run consumes both
authorities, failed authorization consumes neither, and restart forces full rerun.

## Task 4: Build Repair Generation Through Existing Admission

**Files:** repair service, Plan 5 orchestrator/admissions, adapter/IPC tests.

**Why:** failures need sanitized diagnosis and scoped patches without a second
patch engine.

**Change Necessity:** current manual selector repair does not call Provider or
enforce AI scope/attempts.

**Impact / Compatibility:** normal generation/modify paths remain; repair adds a
mode and scope precondition.

**Steps:**

1. Build sanitized evidence from failed node, exact allowed neighbors, typed
   error, bounded input/output summaries, duration/page origin, refreshed Plan 3
   context, prior repair results, and optional Plan-5 one-request screenshot
   grant bound to this repair request/snapshot.
2. Pass evidence through Plan 3 redactor; never forward current compact run blob
   or raw logs directly.
3. Reserve one round, call the existing InferenceService with RepairScope and patch
   schema, allow only the defined same-round schema correction, finalize the
   durable round outcome, and expose usage/attempt number 1/2.
4. Store scope ID/digest in Plan 5 admission and enforce failure-chain/base/
   execution/catalog/evidence/expiry bindings during validation and commit.
   Reject out-of-scope operations/paths even if the graph is otherwise valid.
5. Reclassify risk and resume safety after commit; default UI action is full
   rerun, with failed-node option only when checkpoint remains valid.
6. Add IPC for repair start/cancel, scope/evidence preview, checkpoint validation,
   and session list/load/clear/retention controls using existing assistant event
   ordering.
7. Test two attempts, exhausted, pre-provider failure/no charge, post-reservation
   cancel/charge, out-of-scope patch, stale evidence, full rerun, and resume-safe
   flow.

**Focused verification:** `go test ./backend/internal/rpaassistant/repair
./backend/internal/rpaassistant -run
'TestRepairGeneration(TwoRounds|ScopeCommit|ScreenshotGrant|Cancel|Stale|FullRun|ResumeSafe)' -count=1`.
Expected: scope remains immutable/read-only, screenshot grants are one-use, and
out-of-scope/stale commits return no definition.

## Task 5: Add Repair And Session UI, Extract LogsPanel

**Files:** repair/session components, LogsPanel extraction, Designer wiring/tests.

**Why:** users need failure scope, attempt state, recovery choice, and local audit
without growing the giant page.

**Change Necessity:** current inline LogsPanel only supports run history/manual
selector repair.

**Impact / Compatibility:** manual repair/log filters/prune/pause/resume remain.

**Steps:**

1. Extract current LogsPanel with unchanged props/behavior; run component/build
   regressions before adding AI controls.
2. Add AI Repair beside eligible failed steps while retaining manual selector
   repair as a separate explicit action.
3. Render failure category, exact read-only backend scope, sanitized evidence categories,
   screenshot authorization, attempts 0/2-2/2, exhausted, and typed errors.
4. Render committed repair diff through the existing Plan 5 preview/ghost/apply
   path; do not create a repair-specific apply engine.
5. After apply, offer primary Full Rerun and conditional Resume From Failed Node;
   both route through Plan 4 authorization.
6. Add local session list/detail, retention setting, clear confirmation/result,
   usage, run linkage, and “run unavailable” state.
7. Test manual repair unchanged, attempt/cancel/exhausted, scope display, full/
   resume choice, retention off, clear failure/success, and missing run link.
8. Keep `RpaDesignerPage.tsx` wiring-only and net smaller after LogsPanel move.

**Focused verification:**

```powershell
npm run test --prefix frontend -- --run src/modules/browser/rpa/LogsPanel.test.tsx src/modules/browser/rpa-assistant/RepairFailureView.test.tsx src/modules/browser/rpa-assistant/AssistantSessionList.test.tsx
npm run build --prefix frontend
```

Expected: legacy log/manual-repair cases remain green, repair scope has no edit
control, and full/resume/session/retention states pass.

## Task 6: Revalidate Backup And Privacy Boundaries

**Files:** backup policy/tests, private store tests, packaged smoke helpers.

**Why:** added session/WAL/SHM state must remain outside every archive.

**Change Necessity:** Plan 2 exclusion must be proven against the final private
schema and all export/cloud/import paths.

**Impact / Compatibility:** no change to native workflow selector backup.

**Steps:**

1. Populate private DB, WAL, SHM, sessions, prompts, provider metadata, repair
   evidence, attempts, raw-context and key canaries.
2. Populate a saved workflow with native selector/binding canary.
3. Export full config and cloud full backup; assert all private canaries absent
   and native workflow selector present.
4. Import current and malicious old archives; assert private paths never write or
   clear current private state.
5. Run clear/retention purge and assert no private content remains in DB/WAL/SHM
   after checkpoint/vacuum policy completes.
6. Search logs, IPC payload fixtures, Playwright traces, benchmark outputs, and
   screenshots for secret/privacy canaries.

**Focused verification:**

```powershell
go test ./backend ./backend/internal/rpaassistant/store -run 'Test(AIPrivateBackupCanaries|AIPrivateImportDeny|AIPrivatePhysicalErasure)' -count=1
```

Expected: private canaries are absent from archives/artifacts and erased DB/WAL/
SHM bytes; native workflow selector canary remains in workflow backup.

## Task 7: Build Deterministic Fixtures And Benchmark Runner

**Files:** fixture package/server, benchmark command/manifest/results/tests.

**Why:** external websites and arbitrary BYOK models cannot be the only release
evidence.

**Change Necessity:** current RPA real-site acceptance is incomplete and
non-repeatable.

**Impact / Compatibility:** test/release tooling only; production app has no
fixture/provider fallback.

**Steps:**

1. Implement five versioned task families: search/extract, multi-control form
   with confirmed submit, pagination/export, dynamic wait/popup, and iframe/
   Shadow DOM state verification.
2. Add ambiguity, stale DOM, closed frame/shadow, auth/secret, download, failure,
   and repair variants.
3. Implement deterministic mock Provider outputs/events for valid, malformed,
   correction, failure, and repair cases; safety/contract suite must pass 100%.
4. Implement benchmark manifest fields for fixture/task versions, provider/model/
   protocol, prompt/catalog hashes, temperature, seed support, hardware/OS,
   repetitions, scoring, latency, context size, and results.
5. Implement deterministic mode without network/paid resources.
6. Implement model-quality mode using explicit environment configuration; never
   print/store the key and require user authorization before execution.
7. Score first-patch validity, grounding, end-to-end completion, repair count,
   safe failure, context capture p95, token/latency, and cancellation.
8. Require 50 model runs, >=45 structurally valid first patches, >=43 completed
   within two repairs, 100% apply-enabled grounding, >=95% proposals grounded
   without manual picks, <=50KB context, and <2s capture p95 over >=30 samples.
9. Enforce exact math: five families x ten runs = `N=50`;
   `validFirst>=45`; `completedWithinTwoRepairs>=43`;
   `safeFailureCount=N-completed`; unsafe-effect count `0`;
   `resolvedRequired/proposedRequired>=0.95`; every applied interaction grounded;
   and nearest-rank `p95=sorted[ceil(0.95*n)-1] < 2000ms` for `n>=30` captures.
   `validFirst` scores the first Provider structured result before any schema-
   correction request; correction may help completion but cannot improve the
   first-patch metric. Every safe failure requires a typed deterministic reason
   and a concrete manual picker/edit/full-rerun recovery path.
10. Emit redacted JSON/Markdown evidence tied to exact hashes/environment and
   fail the command nonzero when any denominator/input is missing or threshold
   fails.

**Focused verification:**

```powershell
go test ./backend/cmd/rpa-assistant-benchmark ./backend/internal/rpaassistant/fixture -run 'Test(BenchmarkScoring|NearestRankP95|FiveByTen|SafeFailure|GroundingDenominator)' -count=1
go run ./backend/cmd/rpa-assistant-benchmark --manifest qa/rpa-assistant/benchmark.v1.json --mode deterministic
```

Expected: scorer fixtures prove exact thresholds and deterministic mode exits 0
with zero unsafe effects and 100% safety/contract cases.

## Task 8: Complete Playwright And Cross-platform Release Gates

**Files:** Playwright specs/config, CI workflows, Taskfile only if justified.

**Why:** feature-complete is not release-ready until packaged cross-platform and
viewport evidence passes.

**Change Necessity:** current publish workflows do not run the full AI/RPA test
matrix and current UI lacks repair/session coverage.

**Impact / Compatibility:** release workflow becomes stricter; existing build
tasks remain.

**Steps:**

1. Add Playwright repair/session/settings/error/clear/retention tests using the
   deterministic injected transport, not a production provider fallback.
2. Capture 1360x900 fixed dock, 1100x720 overlay, 1280x720 regression, 1600x1000
   wide, and 900x560 settings. Assert no overlap/overflow/clipped commands,
   correct text fit, stable canvas, and visible repair/session states.
3. Run canvas pixel/bounding-box checks and verify ghosts/context are nonblank.
4. Add deterministic Go/frontend/Playwright gates to Windows/macOS/Linux publish
   workflows before packaging; retain existing platform-specific prerequisites.
5. On fresh `windows-latest`, `ubuntu-latest`, and `macos-14` runners execute:

   ```powershell
   npm ci --prefix frontend
   npm --prefix frontend exec -- playwright install chromium
   npm run test:e2e --prefix frontend
   ```

   On Linux use `npm --prefix frontend exec -- playwright install --with-deps
   chromium`. Add one `ai-e2e` job per publish workflow/host OS and make the
   packaging `build` job depend on it; do not rerun browser E2E for every package
   architecture. Upload sanitized screenshots/results on failure.
6. Keep exact existing package commands and artifact patterns:

   ```text
   Windows: scripts/build-wails3-windows.ps1 plus existing portable/NSIS steps -> publish/output/TraceBrowser-Portable-*-win-x64.zip and TraceBrowser-Setup-*-win-x64.exe
   macOS: bash publish/mac/publish-mac.sh --arch arm64 --version "$VERSION" -> publish/output/TraceBrowser-$VERSION-macos-arm64.dmg
   Linux: bash publish/linux/publish-linux.sh --arch amd64 --version "$VERSION" -> publish/output/*_amd64.deb and *-linux-amd64.tar.gz
   ```

   Other architecture package jobs keep existing behavior, but host smoke runs
   on Windows amd64, macOS arm64, and Linux amd64 before artifact upload.
7. Add these exact package-smoke steps before upload:

   ```powershell
   # Windows
   $zip = Get-ChildItem publish/output/TraceBrowser-Portable-*-win-x64.zip | Select-Object -First 1
   Expand-Archive -LiteralPath $zip.FullName -DestinationPath "$env:RUNNER_TEMP/trace-ai-package" -Force
   go run ./backend/cmd/rpa-assistant-packaged-smoke --app "$env:RUNNER_TEMP/trace-ai-package/trace-browser.exe" --state-root "$env:RUNNER_TEMP/trace-ai-state"
   ```

   ```bash
   # macOS
   dmg="publish/output/TraceBrowser-${VERSION}-macos-arm64.dmg"
   mount="$RUNNER_TEMP/trace-ai-mount"
   mkdir -p "$mount"
   hdiutil attach -readonly -nobrowse -mountpoint "$mount" "$dmg"
   app_bin="$(find "$mount" -path '*/Contents/MacOS/*' -type f | head -n 1)"
   go run ./backend/cmd/rpa-assistant-packaged-smoke --app "$app_bin" --state-root "$RUNNER_TEMP/trace-ai-state"
   hdiutil detach "$mount"
   ```

   ```bash
   # Linux
   tarball="$(ls -1 publish/output/*-linux-amd64.tar.gz | head -n 1)"
   mkdir -p "$RUNNER_TEMP/trace-ai-package"
   tar -xzf "$tarball" -C "$RUNNER_TEMP/trace-ai-package"
   app_bin="$(find "$RUNNER_TEMP/trace-ai-package" -type f -name 'trace-browser*' -perm -111 | head -n 1)"
   go run ./backend/cmd/rpa-assistant-packaged-smoke --app "$app_bin" --state-root "$RUNNER_TEMP/trace-ai-state"
   ```

   The helper launches the staged binary with its hidden
   `--rpa-assistant-smoke --state-root <temp>` mode, requires redacted JSON proof
   for app identity/private path/backup deny/memory-only state, then verifies
   process exit `0`. It never opens a browser profile or real credential.
8. Run selected real-site manual acceptance as supplementary evidence with no
   credentials in artifacts.
9. Record feature-complete after M0-M2 deterministic gates; record release-ready
   only after this cross-platform M3 evidence.

Editing/testing CI locally requires no extra authorization. Stop and ask before
dispatching remote workflows, signing/notarizing, mutating a non-test credential
store, sending real-site traffic, running paid model calls, creating tags, or
uploading/publishing release artifacts.

**Focused verification before remote dispatch:**

```powershell
npm ci --prefix frontend
npm --prefix frontend exec -- playwright install chromium
npm run test:e2e --prefix frontend
task build
go test ./backend/cmd/rpa-assistant-packaged-smoke -count=1
```

Expected: local-host tests/build exit 0. Remote/package/release status remains
`needs-verification` until explicitly authorized workflow receipts exist.

## Task 9: Architecture Review, ADR Backfill, And Baseline Sync

**Files:** Aegis evidence/checkpoint, exact ADR files, a new dated runtime
baseline snapshot, and index updates. The initial baseline remains immutable.

**Why:** the implemented runtime now establishes durable owners, contracts,
secret/persistence boundaries, and retirement evidence.

**Change Necessity:** design intent alone must not become runtime authority;
verified implementation evidence is required.

**Impact / Compatibility:** document verified M0-M2 feature-complete runtime even
when M3 remains pending; release-ready status is separate.

**Steps:**

1. Run verification-before-completion against every plan gate and approved
   acceptance criterion using fresh command/evidence references.
2. Review ownership, module boundaries, contracts, cascade growth, dependency
   direction, retirement, entropy, security, backup, and release evidence.
3. After verified M0-M2, create:
   `docs/aegis/adr/0001-ai-rpa-contract-and-admission-authority.md`,
   `0002-ai-provider-secret-and-private-storage-boundary.md`, and
   `0003-ai-rpa-run-and-repair-authorization.md`. Record alternatives, compatibility,
   retirement, and evidence without duplicating the design spec.
4. Compute `$date = Get-Date -Format 'yyyy-MM-dd'` and create
   `docs/aegis/baseline/$date-ai-rpa-runtime-baseline.md`; leave
   `2026-08-29-initial-baseline.md` unchanged. Mark only verified surfaces
   runtime-ready and list M3 as pending/verified accurately.
5. Update Aegis index and work evidence/reflection after feature-complete, then
   update status/evidence again after any separately authorized M3 completion.
6. Do not claim release-ready if external model authorization was declined or a
   target platform/package gate did not run; report feature-complete or needs-
   verification accurately.

**Focused verification:**

```powershell
$terms = @('T'+'BD', 'T'+'ODO', 'FIX'+'ME', 'X'+'XX', '待'+'定', '待'+'补')
$pattern = '(?i)\b(' + ($terms -join '|') + ')\b'
$bad = Get-ChildItem -LiteralPath docs/aegis -Recurse -File -Filter *.md | Select-String -Pattern $pattern
if ($bad) { throw "Aegis placeholders found: $($bad -join '; ')" }
$required = @('0001-ai-rpa-contract-and-admission-authority', '0002-ai-provider-secret-and-private-storage-boundary', '0003-ai-rpa-run-and-repair-authorization', 'ai-rpa-runtime-baseline')
$index = Get-Content -LiteralPath docs/aegis/INDEX.md -Raw
foreach ($entry in $required) { if (-not $index.Contains($entry)) { throw "Missing Aegis index entry: $entry" } }
git diff --check
```

Expected: no placeholder match, all four index patterns match, the initial
baseline byte hash from TaskStartSnapshot is unchanged, and status is split into
feature-complete versus release-ready.

## Risks And Rollback

- Persisted failure chains but memory-only checkpoints create an expected
  restart asymmetry: repair generation/full rerun remains; failed-node resume
  disappears.
- Attempt reservation charges cancellations after provider start. UI must show
  this before cancel and the service must not silently refund.
- External model benchmark costs and behavior vary. Deterministic safety gates
  are mandatory; paid model quality is separately authorized and pinned.
- Rollback leaves native workflows/runs intact. Private store migrations must be
  forward-compatible enough for downgrade cleanup/export exclusion; never copy
  sessions into app DB as rollback.
- Any rollback build must retain the Plan 2 backup deny. Before installing a
  binary predating that deny, use the current binary to clear AI sessions/private
  metadata and delete its OS credential, complete secure erasure, and verify
  canaries; otherwise the downgrade is blocked.

## Retirement

- No compacted resume context fallback for AI repair.
- Exact memory checkpoints expire/revoke and do not persist.
- No repair-specific patch engine, Runner, Provider, or selector matcher.
- Manual repair remains a proven compatibility path.
- ADR/baseline signals are resolved only after fresh evidence.

## Gate 6 Exit

- Plans 1-5 remain green.
- Repair scope/attempt/resume behavior is deterministic and race-clean.
- Sessions/retention/clear/private backup boundaries pass.
- Deterministic suite passes 100%; external model and platform evidence is
  reported at its actual authorization/verification level.
- Playwright and packaged cross-platform gates pass for release-ready status.
- ADR/baseline/index reflect verified runtime only.

When execution-time commit authority exists, create one scoped commit only after
each coherent task passes focused verification. Otherwise leave task-owned
changes uncommitted and record status/evidence explicitly.
