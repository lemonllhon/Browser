# Plan 4: Interactive Risk Preflight And Trial Permits

## Goal

Add deterministic backend risk assessment and one-use, five-minute trial permits
for interactive high-risk Designer runs, consume permits before any browser/run
side effect, and preserve trusted Designer plan and RPA task execution behavior.

## Architecture

`shared/rpa.ExecutionHash` remains the only semantic-definition hash owner.
`backend/internal/rpa/authorization` owns reachable-risk projection, immutable
RunStartSnapshot, Risk Policy, preflight, and permit state. Public DesignerRun IPC is
interactive-only. Scheduler/task callers use backend-trusted origins that cannot
be selected by IPC input. `RpaDesignerRun` recomputes risk and consumes a permit
before emitting events, clearing profile data, creating history, or starting a
browser session.

## Tech Stack

- Plan 1 catalog/validator/hash contracts.
- Plan 3 selector binding and target semantics.
- Existing Go Runner, RPA DAO/scheduler/task runner, handwritten IPC.
- React/Vitest and existing modal/control system.

## Baseline / Authority Refs

- `docs/aegis/BASELINE-GOVERNANCE.md`.
- Initial baseline execution and compatibility boundaries.
- Approved design sections 10.4, 12, 17-22, and 24.
- Plans 1-3 gate evidence.

## Compatibility Boundary

- Existing interactive low/medium Designer runs remain one-click.
- Interactive high-risk workflow/from-node/single-node runs, including from-node
  requests carrying resume context, require a backend
  permit bound to the exact execution snapshot.
- Existing manual/scheduled `designer-plan` and `rpa-task` paths remain permit-
  exempt through trusted backend origins, not caller-controlled strings.
- Workflow/run-history schema, events after successful authorization,
  cancellation, pause/resume, and Runner node semantics remain compatible.
- Existing manual JavaScript remains executable but high-risk; AI authorship
  prohibition is enforced later by patch validation.

## TDD Route

- Mode: off.
- Decision: skipped.
- Strict authority: not applicable.
- Test posture: minimum authorization extraction followed by deterministic unit,
  race, no-side-effect, IPC, frontend, and full regression tests.
- Reason: strict TDD is disabled; execution authority still requires concurrency
  and negative-path evidence.
- Verification: commands below.

## Verification

For every focused Go `-run` command below, first invoke
`scripts/verify-go-tests.ps1` with the exact listed test names so a zero-match run
fails.

```powershell
go test ./backend/internal/rpa/authorization -count=1
go test -race ./backend/internal/rpa/authorization -run 'Test.*(Concurrent|Consume|Revoke|Expire)' -count=20
go test ./backend/internal/transport/protoipc -run 'TestRpaDesigner.*(Preflight|Permit|RunRequest)' -count=1
go test ./backend -run 'TestRpaDesigner.*(Risk|Permit|RunOrigin|NoBrowserSideEffect)' -count=1
go test ./backend/... -count=1
npm run test --prefix frontend -- --run rpaDesignerTrial
npm run build --prefix frontend
git diff --check
```

## Planning Readiness

### Requirement Ready Check

- Requirement source: approved high-risk confirmation and trial-permit contract.
- Scenario: user runs a Designer definition; backend assesses exact reachable
  effects; high risk pauses for explicit confirmation; exactly one run consumes
  the permit.
- Acceptance: zero unapproved interactive high-risk effects and unchanged
  plan/task behavior.
- Open blockers: Plans 1-3 must pass; execution-hash spec correction is recorded.
- Decision: ready with prerequisite gates.

### Change Necessity

- User-visible need: AI-generated high-risk workflows cannot execute from a
  preview or stale approval.
- No-change option: frontend confirmation around current Run button.
- Why insufficient: direct IPC can bypass frontend and currently spoof
  `designer-plan`/`rpa-task`; approval must be consumed before backend side
  effects.
- Minimum boundary: authorization domain, trusted run-origin adapter, additive
  IPC field/methods, and dedicated risk UI.
- Decision: code-change.

### Existence Check

- New surfaces: Risk Policy, execution snapshot/hash, preflight, permit store,
  risk modal/hook.
- Reuse: canonical catalog/validator, existing Runner, IPC, in-memory service
  patterns, run toolbar.
- Why insufficient: current run request has no approval and run mode is caller-
  controlled.
- Creation proof: authorization is a new security owner and must not live in UI
  or giant Runner files.
- Entropy impact: memory-only one-use state; no database/fallback/feature bypass.
- Decision: add-with-proof.

### Architecture Integrity Lens

- Invariant: Runner starts only after backend authorization; trusted origins are
  unforgeable through IPC.
- Canonical owners: authorization package and extracted run adapter.
- Overlap to avoid: frontend-only gates, duplicated risk logic, runMode string as
  trust evidence.
- Higher-level simplification: one backend assessment path for all interactive
  runs.
- Retirement: public IPC no longer accepts internal plan/task origin; old field
  values are rejected.
- Verdict: proceed after Plan 3.

### BaselineUsageDraft

- Required refs: governance, initial baseline, approved design, Gates 1-3.
- Acknowledged before planning: run IPC, scheduler/task callers, current side-
  effect order, nested workflow/package carriers, and binding API.
- Cited in this plan: all required refs.
- Missing refs: none; non-finite dynamic dependencies fail closed.
- Decision: continue.

### Plan Pressure Test

- Owner / contract / retirement: Plan 1 hashes definition; authorization owns
  run-start state/risk/permit; IPC cannot claim internal origin.
- Architecture integrity: frozen input/dependency snapshot before consumption.
- Verification: all nodes, binding freshness, race, no-side-effect, scheduler/
  task golden compatibility, frontend build.
- Executability: baseline Task 0 plus seven ordered tasks with focused commands.
- Pressure result: proceed after Gates 1-3.

### Complexity Budget

- Artifact class: source, test, execution-authority contract complexity.
- Current pressure: run/UI orchestration in giant owners.
- Projected pressure: within authorization/extracted run/hook files; over-budget
  if logic remains in giant owners.
- Budget result: at-risk and governed.
- Planned governance: snapshot line counts, backend giant net smaller, frontend
  <=100 wiring lines, backend <=75 wiring lines, no cohesive block >40 lines.

### Plan-Time Complexity Check

- Existing pressure: run orchestration is in the 26K-line backend file and UI
  orchestration in the 28K-line frontend file.
- Better boundary: authorization package, extracted run file, hook/modal.
- Recommendation: extract-first; giant owners receive wiring only and become net
  smaller where run orchestration moves.

### Execution Readiness View

- Intent Lock: interactive risk/preflight/permit and trusted origins only.
- Scope Fence: no generation/application/repair/session persistence.
- Baseline Lock: Gates 1-3 hashes, binding verification, current run compatibility.
- Owner Constraints: Plan 1 hash API; authorization RunStart/Risk/Permit; existing
  Runner executes exact frozen snapshot.
- Compatibility: low/medium interactive remains one-click; scheduler/task golden
  behavior unchanged; high old clients fail closed.
- Retirement: remove public internal-mode claims and frontend risk authority.
- Task Batches: snapshot/origin, risk, permit, run extraction/enforcement, IPC,
  UI, gate.
- Test Obligations: exact hash/snapshot/dependency/binding/race/no-side-effect/
  scheduler/task/UI commands.
- Review Gate: architecture checkpoint before Plan 5.
- Drift / Rewind: any field/selector/dependency omitted from RunStart returns to
  the snapshot task; any catalog gap rewinds Gate 1.
- Evidence: Plan 1 hashes, Gate 3 binding API, golden plan/task outputs, line counts.
- Advisory Boundary: planning guidance, not completion authority.

### TaskStartSnapshot

Before first write, record branch/status, Gates 1-3 evidence/hashes, current giant
file line counts, every current `RpaDesignerRun` caller, and side-effect order.
Golden fixture hashes are initially `pending`; Task 0 must create/verify them
against the untouched Runner and update the snapshot before any extraction or
authorization behavior edit.

### Execution Unit Rule

Execute one snapshot field, dependency carrier, risk rule, state transition,
caller extraction, or codec field per 2-5 minute unit with its focused test.
Preserve a buildable boundary after each task. Do not move Runner orchestration
and change authorization semantics in the same unverified edit.

## File Map

### Create

- `backend/internal/rpa/authorization/risk_policy.go` and tests.
- `backend/internal/rpa/authorization/run_start_snapshot.go` and tests.
- `backend/internal/rpa/authorization/reachable_risk.go` and tests.
- `backend/internal/rpa/authorization/dependencies.go` and tests.
- `backend/internal/rpa/authorization/trial_permit.go`, `errors.go`, and tests.
- `backend/app_rpa_designer_run.go` and authorization integration tests.
- `backend/internal/rpa/run_snapshot.go` and
  `backend/internal/rpa/dao_sqlite_run_snapshot.go` with tests.
- `backend/testdata/rpa-authorization/designer-plan-golden.json`.
- `backend/testdata/rpa-authorization/rpa-task-golden.json`.
- `backend/app_rpa_authorization_golden_test.go`.
- `backend/internal/transport/protoipc/wire_rpa_designer_trial.go` and tests.
- `backend/proto_rpa_designer_trial.go` and tests.
- `frontend/src/shared/ipc/rpaDesignerTrial.ts` and tests.
- `frontend/src/modules/browser/rpa/useRpaDesignerTrialRun.ts` and tests.
- `frontend/src/modules/browser/rpa/RpaDesignerRiskApprovalModal.tsx` and tests.

### Modify

- `backend/app.go`, `backend/app_rpa_designer.go`,
  `backend/app_rpa_scheduler.go`, `backend/app_rpa_executor.go`, and focused
  Runner/scheduler/task tests.
- `backend/proto_rpa_designer.go` and existing Designer run wire/client types.
- `frontend/src/shared/ipc/envelope.ts`, `index.ts`, shared backend client exports,
  and `frontend/src/modules/browser/pages/RpaDesignerPage.tsx` wiring.

## Task 0: Freeze Existing Plan And Task Goldens

**Files:** `backend/app_rpa_authorization_golden_test.go` and the two exact golden
JSON files. Do not modify Runner, scheduler, task executor, DAO, or IPC in this
task.

**Why:** compatibility expectations must come from untouched behavior, not from
the extracted implementation they are meant to verify.

**Steps:**

1. Add deterministic fixtures for immediate/scheduled Designer plan and
   sequential/parallel RPA task success/error, including event order, run
   history, instance results, durations normalized to fixture tokens, and codes.
2. Run the golden tests against the untouched Runner and review every expected
   field; do not add a post-extraction update mode.
3. Record SHA-256 for both golden files in TaskStartSnapshot and Aegis evidence.
4. Add a guard test that fails if a regeneration environment flag is present.
5. Stop unless both goldens pass before any Task 1 source file changes.

**Focused verification:**

```powershell
scripts/verify-go-tests.ps1 -Package ./backend -Names TestRpaDesignerPlanGoldenBaseline,TestRpaTaskGoldenBaseline,TestGoldenRegenerationDisabled -Count 1
```

Expected: three exact tests execute against untouched behavior and two immutable
golden hashes are recorded. Later tasks may never regenerate them.

## Task 1: Define Trusted Origins And Execution Projection

**Files:** authorization hash/dependency owners and run callers/tests.

**Why:** permits must cover everything the Runner can execute and internal run
origins must not be caller claims.

**Change Necessity:** current `runMode` string can spoof exempt paths; current
hash assumptions omit edge fields the Runner still reads.

**Impact / Compatibility:** execution behavior is unchanged; trust and hash
calculation become explicit.

**Steps:**

1. Define backend-only `RunOrigin` for interactive, designer-plan, and rpa-task;
   it is absent from all JSON/proto/public DTOs. Define a narrow interactive
   request-mode type separate from the broader result/history mode union.
2. Restrict public DesignerRun parsing to the existing workflow/from-node/
   single-node vocabulary; resume remains from-node plus validated resume context.
   Reject unknown/internal strings. Scheduler/task wrappers set RunOrigin in Go.
3. Consume Plan 1 `ExecutionHash` for the complete semantic definition. Build a
   separately named reachable-risk projection for selected start/scope; it never
   replaces or weakens the complete execution hash.
4. Add one DAO read-snapshot API that loads workflow definition, Designer
   settings, restored storage/variables/reserved state, requested resume context,
   packages, and nested workflow dependencies consistently.
5. Enumerate every dependency carrier: `execute-workflow`, block packages/groups,
   rendered package/workflow IDs, JavaScript/create-element
   `automaExecWorkflow` calls, and recursive package contents. Preserve the
   current Runner depth limit of five, limit closure to 64 definitions/packages
   and 2MB canonical JSON, and reject cycles.
6. Render dependency IDs from the initial run inputs. If an executable carrier
   can select a non-finite target after runtime mutation, block interactive
   preflight; do not authorize wildcard targets.
7. Call Plan 3 `VerifyBindings` first. Build immutable `RunStartSnapshot` from
   that backend result, containing canonical definition/execution
   hash, reachable risk scope, profile/target/page origin, mode/start, DAO
   settings, cloned restored storage/variables/reserved state, full resume
   context, rendered initial values, binding verification digest, and frozen
   dependency map. Hash it separately as `runStartHash`.
8. Add tests for layout-only, config/edge/variable/settings/storage/resume/target/
   profile/mode/start/origin/dependency changes and every dynamic carrier.

Expose these APIs:

```go
func BuildRunStartSnapshot(ctx context.Context, reader RunSnapshotReader, req InteractiveRunRequest, bindings grounding.BindingVerification) (RunStartSnapshot, error)
func AssessReachableRisk(ctx context.Context, policy RiskPolicy, snapshot RunStartSnapshot) (RiskAssessment, error)
func RunStartHash(snapshot RunStartSnapshot) (string, error)
```

**Focused verification:**

```powershell
go test ./backend/internal/rpa/authorization ./backend/internal/rpa -run 'Test(RunStartSnapshot|DependencyClosure|DynamicDependency|TrustedRunOrigin|ExecutionHashReuse)' -count=1
```

Expected: named cases execute, internal modes are absent from wire types, and
every Runner-read initial input changes `runStartHash`.

## Task 2: Implement The Canonical Risk Policy

**Files:** risk policy/catalog rules/tests.

**Why:** risk cannot depend on model rationale or frontend labels.

**Change Necessity:** node-level defaults do not distinguish ordinary clicks
from submit/delete/purchase effects.

**Impact / Compatibility:** only interactive preflight behavior changes; Runner
semantics do not.

**Steps:**

1. Consume catalog minimum floors and declarative config/selector-semantic rules.
2. Classify final form submits, upload, external HTTP/Webhook, notifications,
   instance close, JavaScript, cookie writes/clear, reset, and security-control
   interactions according to the approved policy.
3. Fail ambiguous final/destructive semantics conservatively to high.
4. Compute deterministic action IDs from node ID, effect, origin, relevant
   config, binding role/path, and action ordinal. Namespace every action by
   owning workflow/package ID and dependency call path so duplicate child node
   IDs cannot collide.
5. Sort findings deterministically and expose only sanitized target summaries.
6. Add exact coverage for all 59 node types/config modes and representative
   multi-action/nested nodes.

Expose:

```go
type RiskPolicy interface {
    Assess(ctx context.Context, input RiskInput) (RiskAssessment, error)
}
```

`RiskInput` contains canonical definition/catalog hash, root reachable projection,
the complete frozen dependency map/call paths, recursively projected child
effects, resolved selector semantics, target origin, and frozen initial values.
Plan 5 may call `Assess` for preview classification but cannot issue/consume
permits.

**Focused verification:** `go test ./backend/internal/rpa/authorization -run
'TestRiskPolicy(AllCatalogNodes|ConfigSensitive|MultiAction|Conservative|RecursiveDependency|NamespacedActionIDs)' -count=1`.
Expected: all 59 types have deterministic coverage, low-risk roots calling
high-risk children become high, duplicate child node IDs have distinct action
IDs, and model text cannot lower risk.

## Task 3: Implement Preflight And One-use Permit State Machines

**Files:** permit/errors owners and race tests.

**Why:** approvals must be exact, expiring, revocable, and concurrency-safe.

**Change Necessity:** no existing state binds confirmation to an execution
snapshot.

**Impact / Compatibility:** memory-only service; restart revokes all state.

**Steps:**

1. Preflight calls Plan 3 `VerifyBindings` first, builds RunStartSnapshot from
   that result, then assesses risk. Define result with opaque ID, complete
   execution hash, runStartHash,
   risk level, sorted findings/action IDs, reachable scope, profile, mode/start,
   binding digest, and frozen dependency snapshot digest.
2. Use injected clock/random source and five-minute TTL for preflight/permit.
3. Allow one permit issue per matching preflight after explicit request; recheck
   dependencies and expected execution hash.
4. Implement atomic states for active, consumed, revoked, expired, and issued;
   retain bounded tombstones until TTL cleanup for deterministic errors.
5. Bind permit to workflow, execution hash, runStartHash, profile, mode/start,
   target ID/origin, binding digest, risk IDs, issue/expiry timestamps, and
   dependency snapshot hash.
6. Implement revoke and consume so exactly one concurrent terminal transition
   wins; `now >= expiresAt` is expired.
7. Add race tests for concurrent issue/consume/revoke/expiry and service shutdown.

**Focused verification:**

```powershell
go test -race ./backend/internal/rpa/authorization -run 'TestTrialPermit(Issue|Mismatch|ConcurrentConsume|Revoke|Expire|Shutdown)' -count=20
```

Expected: exactly one terminal transition wins and no state persists after restart.

## Task 4: Extract And Enforce Run Orchestration

**Files:** `app_rpa_designer_run.go`, giant backend owner, scheduler/executor, and
integration tests.

**Why:** authorization must precede every current side effect and internal
origins must be forced by backend calls.

**Change Necessity:** current order emits started/registers cancellation and may
clear/start a profile before authorization.

**Impact / Compatibility:** authorized runs reuse existing execution/events/
history; no workflow/DB migration.

**Steps:**

1. Move run orchestration from `app_rpa_designer.go` into the focused run file;
   leave node implementations and wiring separate.
2. Expose an interactive App entry for IPC and unexported trusted wrappers for
   scheduler plans and task executor.
3. Call Plan 3 `VerifyBindings` against the actual profile/target/frame state,
   then build a fresh complete RunStartSnapshot from that result; never trust
   client hashes/findings. New bindings fail stale/ambiguous closed; workflows
   without binding metadata continue legacy native-selector behavior.
4. Compare complete execution hash, runStartHash, fresh binding digest, and
   dependency digest to preflight/permit. Freeze the exact cloned settings/
   storage/variables/resume/dependency map before permit consumption.
5. Require/consume matching permit for high risk before cancellation
   registration, started event, reset, session startup, or history write.
6. Check cancellation immediately after authorization and before first side
   effect.
7. Execute only from the frozen RunStartSnapshot; nested workflow/package lookup
   during this run resolves from its map and cannot reload DAO changes.
8. Preserve scheduler/task result/history/event golden fixtures exactly and
   prove no permit read/consume occurs for trusted origins. Golden files cover
   immediate/scheduled Designer plan plus sequential/parallel task success/error,
   event order, run history, instance results, and error codes. Create them from
   the pre-extraction baseline and prohibit regenerating expectations after the
   extraction to make a failing test pass.
9. Add no-side-effect tests for missing/expired/revoked/consumed/mismatched
   permits and direct internal-mode spoofing.

**Focused verification:**

```powershell
go test ./backend -run 'TestRpaDesigner(RunAuthorizationNoSideEffect|RunUsesFrozenSnapshot|VerifyBindingsBeforeConsume|InteractiveModeSpoofRejected|PlanTaskGoldenCompatibility)' -count=1
```

Expected: named tests execute; unauthorized paths produce zero event/history/
reset/session effect and scheduler/task golden outputs remain exact.

## Task 5: Add Trial IPC Contracts

**Files:** new trial wire/proto/client owners and existing run request.

**Why:** frontend needs preflight, issue, revoke, and permit-bound run operations.

**Change Necessity:** current wire has only the run request.

**Impact / Compatibility:** additive methods; `trialPermitId` is field 9 and old
fields remain unchanged.

**Steps:**

1. Add `DesignerRunPreflight`, `DesignerTrialPermitIssue`, and
   `DesignerTrialPermitRevoke` methods.
2. Add optional `trialPermitId` as run-request field 9 in Go and TypeScript.
3. Return typed risk and permit errors; omit internal dependency definitions and
   raw selector/config secrets.
4. Add Go codec round-trips, missing/unknown fields, field-9 compatibility, and
   handler tests.
5. Add TypeScript encoders/decoders, typed client errors, and exports.
6. Prove old client low/medium requests work and old client high-risk requests
   fail closed with `risk_approval_required`.

**Focused verification:**

```powershell
go test ./backend/internal/transport/protoipc ./backend -run 'TestRpaDesigner(TrialCodec|TrialHandlers|RunRequestField9|InternalModeRejected)' -count=1
npm run test --prefix frontend -- --run src/shared/ipc/rpaDesignerTrial.test.ts
```

Expected: named tests execute, old fields round-trip, field 9 is additive, and no
public DTO includes RunOrigin.

## Task 6: Add The Interactive Risk UI

**Files:** hook/modal/tests and Designer wiring.

**Why:** high-risk users need an explicit, inspectable confirmation flow without
double submit.

**Change Necessity:** generic ConfirmModal closes before async issue failure and
cannot own immutable run snapshots.

**Impact / Compatibility:** existing toolbar/canvas run commands call one new
hook; low/medium remains immediate.

**Steps:**

1. Capture an immutable run request snapshot before preflight.
2. For low/medium, submit the exact snapshot without a permit after successful
   preflight.
3. For high risk, render a dedicated modal listing each action/effect/target
   summary; require one explicit confirm.
4. Disable duplicate confirm while issue/run is pending and keep typed issue
   errors visible without closing.
5. Submit the exact snapshot and permit ID; revoke permits issued but not
   submitted due to close/navigation/local cancellation.
6. On semantic definition/profile/mode/start change, discard preflight/permit and
   require a new flow; layout-only change may retain execution hash.
7. Route full/from-node/single-node/resume buttons through the hook; keep plan/task
   UI unchanged.
8. Test low/medium, high confirm, cancel, double click, issue failure, stale
   definition, expiry, and typed backend errors.

**Focused verification:**

```powershell
npm run test --prefix frontend -- --run src/modules/browser/rpa/useRpaDesignerTrialRun.test.ts src/modules/browser/rpa/RpaDesignerRiskApprovalModal.test.tsx
npm run build --prefix frontend
```

Expected: all confirmation states execute, duplicate issue/run count is one, and
the production build exits 0.

## Task 7: Close Gate 4

1. Run all verification commands and repeat race tests 20 times.
2. Assert unauthorized paths emit no run event/history and cause no profile
   reset, browser/session startup, or node execution.
3. Compare plan/task immediate/scheduled/sequential/parallel behavior and records.
4. Inspect logs/backups/IPC for permit/preflight/dependency snapshot leakage.
5. Confirm public IPC cannot select trusted internal origins.
6. Confirm giant backend/frontend owners respect line budgets.
7. Run `git diff --numstat` against TaskStartSnapshot; backend giant must be net
   smaller after extraction, frontend <=100 wiring lines, and neither receives a
   cohesive block >40 lines.
8. Architecture-review trust origin, projection, nested dependency TOCTOU,
   permit state, side-effect ordering, and rollback.
9. Stop before Plan 5 unless every high-risk interactive effect is permit-gated.

## Risks And Rollback

- Dynamic nested workflows may not be statically enumerable. Fail preflight or
  require an exact bounded target set; do not hash a wildcard.
- Moving run orchestration can regress cancellation/events. Keep behavior tests
  around the extracted boundary.
- Old frontends cannot confirm high-risk runs. This is intentional fail-closed
  compatibility; low/medium remains usable.
- Roll back frontend/backend authorization as one release bundle. Do not add an
  emergency switch that restores unrestricted high-risk execution; a kill
  switch may only block all interactive high-risk runs.

## Retirement

- Retire caller-controlled `designer-plan`/`rpa-task` origin at public IPC.
- Retire duplicate frontend risk decisions; frontend renders backend findings.
- No permit persistence or compatibility fallback is retained.
- ADR signal: trusted origins, execution projection, dependency snapshot,
  one-use permit state, and high-risk compatibility behavior.

## Gate 4 Exit

- Plans 1-3 remain green.
- Unapproved interactive high-risk execution count is zero.
- Permit concurrency/expiry/revoke/consume is race-clean.
- Plan/task execution is unchanged and unspoofable through IPC.
- Authorization occurs before every side effect.
- Architecture checkpoint is `continue`; otherwise stop before Plan 5.

When execution-time commit authority exists, create one scoped commit only after
each coherent task passes focused verification. Otherwise leave task-owned
changes uncommitted and record status/evidence explicitly.
