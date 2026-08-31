# Plan 5: AI Generation, Patch Commit, And Designer UI

## Goal

Add the page-aware RPA assistant: task interpretation, bounded clarification,
catalog/template retrieval, structured WorkflowPatch generation, backend
admission/commit, a right-side Designer dock with canvas ghost diff, and one-
history-entry application. Saving and trial execution remain explicit existing
actions protected by Plan 4.

## Architecture

`backend/internal/rpaassistant` orchestrates Plan 2 InferenceService, Plan 3 Context /
ElementResolver, Plan 1 Catalog/Validator, and Plan 4 RiskPolicy interfaces.
The model produces only structured patches. A memory-only `PatchAdmission` owns
the canonical patch, fixed ID map, preview definition/diff, hashes, bindings,
validation, and risk. `CommitWorkflowPatch` is the only apply authority.

## Tech Stack

- Plans 1-4 contracts and backend services.
- Existing Go/Wails binary IPC and event sink.
- React 18, Zustand-compatible reducer patterns, Lucide controls, Vitest.
- Playwright Chromium for Designer viewport/interaction evidence.

## Baseline / Authority Refs

- `docs/aegis/BASELINE-GOVERNANCE.md`.
- Initial baseline and approved design sections 5-7, 10-11, 17-23, and 24.
- Plans 1-4 gate evidence and interfaces.

## Compatibility Boundary

- Existing workflow CRUD, templates, recorder, picker, import/export, packages,
  versions, plans, storage, logs, save, and run remain available without AI.
- AI does not auto-save, publish, create tasks/plans, or execute.
- Unknown node normalization and permissive import adapters never receive model
  output.
- A successful commit updates only current frontend definition/history; existing
  Save controls own persistence.
- Assistant sessions remain memory-only until Plan 6.

## TDD Route

- Mode: off.
- Decision: skipped.
- Strict authority: not applicable.
- Test posture: minimum orchestration/UI implementation followed by focused
  contract, provider-mock, admission race, reducer/component, build, and
  Playwright regression.
- Reason: TDD mode is off; atomic application and user-facing states still need
  end-to-end evidence.
- Verification: commands below.

## Verification

```powershell
go test ./backend/internal/rpaassistant -count=1
go test -race ./backend/internal/rpaassistant -run 'TestAdmission.*Concurrent' -count=20
go test ./backend/internal/transport/protoipc -run RpaAssistant -count=1
go test ./backend -run 'TestRpaAssistant|TestCommitWorkflowPatch' -count=1
go test ./backend/... -count=1
npm run test --prefix frontend -- --run src/modules/browser/rpa-assistant src/shared/ipc/rpaAssistant.test.ts
npm run build --prefix frontend
npm run test:e2e --prefix frontend -- --project=chromium e2e/rpa-assistant.spec.ts
git diff --check
```

## Planning Readiness

### Requirement Ready Check

- Requirement source: approved constrained-patch design and approved assistant
  interaction.
- Scenario: user describes a page task, answers up to two clarifications,
  previews a grounded valid patch, applies once, then chooses save/run manually.
- Acceptance: atomic no-partial commit, one undo entry, stale/cancel safety,
  all required UI states and viewport evidence.
- Open blockers: Plans 1-4 must pass.
- Decision: ready with prerequisite gates.

### Change Necessity

- User-visible need: natural language to editable native workflow.
- No-change option: export JSON from a chat response and import it manually.
- Why insufficient: no page grounding, strict validation, atomic commit,
  preview, cancellation, or risk boundary.
- Minimum boundary: orchestrator/admission owners, additive IPC, focused assistant
  components/state, and wiring into existing history/canvas.
- Decision: code-change.

### Existence Check

- New surfaces: task/assistant event contracts, orchestrator, admission store,
  dock/reducer/ghost diff, Playwright assistant fixture.
- Reuse: provider, context, catalog/templates, validator, risk policy, existing
  definition history/canvas/save/run.
- Why insufficient: no owner coordinates these capabilities or exposes a user
  draft lifecycle.
- Creation proof: each new surface owns an approved product state or atomicity
  boundary.
- Entropy impact: no second workflow lifecycle, executor, or persisted chat
  owner.
- Decision: add-with-proof.

### Architecture Integrity Lens

- Invariant: model suggests; backend admits/commits; user applies; Runner executes.
- Canonical owners: orchestrator/admission and existing definition history.
- Overlap to avoid: frontend patch application, model text parsing, canvas ghost
  entering real definition, assistant auto-save/run.
- Higher-level simplification: one commit API returns the exact normalized
  definition consumed by current Designer state.
- Retirement: admissions expire/revoke; no generation fallback bypasses them.
- Verdict: proceed after Plan 4.

### BaselineUsageDraft

- Required refs: governance, initial baseline, approved design, Gates 1-4.
- Acknowledged before planning: upstream API contracts, Designer state/history/
  canvas owners, and all assistant UI approvals.
- Cited in this plan: all required refs.
- Missing refs: none.
- Decision: continue.

### Plan Pressure Test

- Owner / contract / retirement: orchestrator coordinates; admission commits;
  existing history applies; RiskPolicy classifies but permits remain run-only.
- Architecture integrity: no frontend patch engine or commit-to-permit coupling.
- Verification: contract/provider mock/race/UI/build/Playwright/compatibility.
- Executability: nine ordered tasks with focused commands.
- Pressure result: proceed after Gates 1-4.

### Complexity Budget

- Artifact class: source, test, UI workflow, and admission contract complexity.
- Current pressure: Designer/canvas/page in one 28K-line owner.
- Projected pressure: within assistant modules; over-budget if chat/diff logic is
  added to the page.
- Budget result: at-risk and governed.
- Planned governance: TaskStartSnapshot, <=100 page wiring lines, no cohesive
  page block >40 lines, and canvas extraction if ghost wiring exceeds budget.

### Plan-Time Complexity Check

- Existing pressure: Designer page/canvas/workflow panels are in a 28K-line file.
- Better boundary: `rpa-assistant` component/state directory and a pointer-inert
  canvas overlay.
- Recommendation: add focused files; Designer receives props/mounting only and
  stays within 100 net wiring lines.

### Execution Readiness View

- Intent Lock: generation, preview, backend commit, and explicit apply only.
- Scope Fence: no auto-save/run, repair/session persistence, or permit issuance.
- Baseline Lock: Gates 1-4 exact APIs/hashes/evidence.
- Owner Constraints: provider stateless call; grounding internal context;
  validator evaluates; RiskPolicy classifies; admission commits; history applies.
- Compatibility: all manual workflows/tools remain; Save/Run stay explicit.
- Retirement: no direct JSON import, frontend patch engine, or model-text parser.
- Task Batches: contracts/interfaces, retrieval, clarification, generation,
  admission, IPC, dock, ghost/apply, Playwright gate.
- Test Obligations: exact mock/race/CAS/reducer/component/build/viewport commands.
- Review Gate: architecture checkpoint before Plan 6.
- Drift / Rewind: interface mismatch rewinds owning prior plan; commit never
  requests a permit or consumes Plan 4 state.
- Evidence: upstream hashes, admission races, one-history/CAS, screenshots/boxes.
- Advisory Boundary: planning guidance, not completion authority.

### TaskStartSnapshot

Before first write, record branch/status, Gate 1-4 evidence/hashes, current
Designer page line count, and the existing `updateDefinition`, canvas-transform,
save, and run call sites. Record unrelated worktree paths.

### Execution Unit Rule

Execute one contract/event, retrieval rule, orchestrator transition, admission
transition, IPC method, reducer state, or component state per 2-5 minute unit.
Run the task-focused command after each file group. Keep Apply disabled until
backend and frontend contract tests for the current slice both pass.

## File Map

### Create

- `shared/rpa/schemas/assistant-task.v1.schema.json`.
- `shared/rpa/schemas/assistant-event.v1.schema.json`.
- `shared/rpa/schemas/patch-admission.v1.schema.json`.
- `backend/internal/rpaassistant/contracts.go` and tests.
- `backend/internal/rpaassistant/retrieval.go` and tests.
- `backend/internal/rpaassistant/orchestrator.go` and tests.
- `backend/internal/rpaassistant/admissions.go` and race tests.
- `backend/internal/rpaassistant/context_authorization.go` and tests.
- `backend/app_rpa_assistant.go` generation/commit adapter tests.
- Frontend directory `frontend/src/modules/browser/rpa-assistant/` containing
  `assistantState.ts`, `useRpaAssistant.ts`, `RpaAssistantDock.tsx`,
  `AssistantWorkspace.tsx`, `PatchChangeList.tsx`, `CanvasGhostDiff.tsx`, and
  collocated tests.
- `frontend/playwright.config.ts`, `frontend/e2e/rpa-assistant.spec.ts`, and a
  deterministic injected/mock assistant transport fixture.

### Modify

- Existing assistant proto/wire/client/App lifecycle owners from Plans 2-3.
- `frontend/src/shared/ipc/envelope.ts`, `index.ts`, shared backend client exports.
- `frontend/src/modules/browser/pages/RpaDesignerPage.tsx` for toolbar, dock,
  state callbacks, ghost props, and commit-to-history wiring only.
- `frontend/package.json` and lockfile for Playwright scripts/dependency.

## Task 1: Finalize Task, Event, Diff, And Admission Contracts

**Files:** shared schemas, backend/frontend contract types/tests.

**Why:** provider output, backend stream, preview, and UI reducer must share exact
states before orchestration.

**Change Necessity:** generic chat messages cannot enforce two-round
clarification, patch-only output, sequence, or commit identity.

**Impact / Compatibility:** additive assistant contracts; no workflow change.

**Steps:**

1. Define `TaskSpec` with outcome, starting state, inputs, ordered operations,
   expected output, stop condition, constraints, and prohibited effects.
2. Define clarification request/answer with round 1-2, stable question IDs,
   structured options/free text, and blocking reason.
3. Define assistant events for context, interpretation, clarification,
   retrieval, generation, correction, validation, admission, cancellation, and
   terminal state using Plan 2 sequence/terminal invariants.
4. Define backend preview diff with added/updated/moved/removed nodes/edges,
   before/after node and edge geometry, unresolved requirements, validation
   findings, risk findings, fixed ID map, backend `applyEnabled`, and blocking
   reasons.
5. Define admission summary with opaque ID, ten-minute expiry, base/execution
   hashes, snapshot ID, catalog/prompt/provider versions, and preview result.
6. Compile/validate schemas in Go and decode them strictly in TypeScript tests.

Lock these upstream/owner interfaces before orchestration:

```go
type Catalog interface {
    Hash() string
    Select(CapabilityQuery) (CapabilitySelection, error)
    Templates(TemplateQuery) (TemplateSelection, error)
}
type Inference interface {
    Invoke(context.Context, providersettings.InferenceRequest, func(provider.Event) error) (provider.Result, error)
}
type ContextService interface {
    Capture(context.Context, grounding.CaptureRequest) (grounding.SnapshotSummary, error)
    ContextForProvider(context.Context, string, grounding.ContextRequest) (grounding.UntrustedPageContext, error)
    ResolveAssignments(context.Context, grounding.ResolveAssignmentsRequest) (grounding.ResolvedAssignments, error)
}
type Validator interface {
    EvaluatePatch(base rpa.WorkflowDefinition, patch rpa.WorkflowPatch, ctx rpa.EvaluationContext) (rpa.PatchEvaluation, error)
}
type AdmissionStore interface {
    Create(AdmissionDraft) (PatchAdmission, error)
    Commit(context.Context, CommitRequest) (CommitResult, error)
    Revoke(string, RevokeReason) error
}
```

Plan 2 InferenceService resolves endpoint/model/protocol/key internally and its
low-level provider operation uses its own operation ID/sequence. The orchestrator
owns a session-global sequence plus separate request IDs. Every generation,
clarification, correction, or later repair request has exactly one terminal;
repair starts a new request in the same session and may continue the session-
global sequence. Reducers ignore late events only for their terminal request,
not for future requests in the session.

Add a default-off one-request screenshot authorization bound to assistant
request ID, snapshot ID, image SHA-256, MIME (`image/png` or `image/jpeg`),
dimensions <=2048x2048, and size <=2MB. It is one-use, cancellable, memory-only,
never logged/persisted, and consumed before the screenshot enters Provider input.

**Focused verification:** `go test ./shared/rpa
./backend/internal/rpaassistant -run
'Test(AssistantContracts|InterfaceConformance|AssistantEventSequence|ScreenshotAuthorization)' -count=1`.
Expected: schemas compile, all prior-plan implementations satisfy interfaces,
one terminal per request/session-global sequence is monotonic, a generation
terminal followed by a new simulated repair request is accepted, overlapping
cancellation affects only its request, and screenshot grants are one-use/default-off.

## Task 2: Implement Bounded Capability Retrieval

**Files:** retrieval owner/tests and Plan 1 catalog/template APIs.

**Why:** sending all 59 nodes increases token cost and generation ambiguity.

**Change Necessity:** no current task-to-capability retrieval owner exists.

**Impact / Compatibility:** deterministic local selection only; no embeddings or
external retrieval service.

**Steps:**

1. Map normalized task terms, selected nodes, current graph types, page roles,
   and known output needs to catalog tags/categories/template tags.
2. Rank direct matches, existing selected types, matched template types, required
   control/data dependencies, then safe common support nodes.
3. Return at most 20 node schemas and four templates; include all transitive
   types required by a selected template within that budget.
4. If a template alone exceeds the budget, return a typed retrieval failure; do
   not send the complete catalog.
5. Produce deterministic order and a retrieval explanation without page secrets.
6. Add tests for five fixture tasks, selected-node modification, unsupported
   needs, budget limits, stable ordering, and never-all-59 behavior.

**Focused verification:** `go test ./backend/internal/rpaassistant -run
'TestCapabilityRetrieval(FiveFamilies|SelectedNodes|Budget|StableOrder|NeverAll)' -count=1`.
Expected: named cases execute, selection <=20 nodes/4 templates, and no result is
the complete catalog.

## Task 3: Implement Task Interpretation And Clarification

**Files:** orchestrator/contracts tests with mock Provider/Context/Catalog.

**Why:** model needs a complete task contract before generating graph changes.

**Change Necessity:** a single free-text prompt cannot distinguish missing input,
  output, stop, or destructive intent.

**Impact / Compatibility:** no definition changes before admission/commit.

**Steps:**

1. Start a generation request with workflow/base hash, profile/target,
   user prompt, selected node IDs, context policy, and request ID.
2. Capture/attach Plan 3 context summary and selected current graph; reject stale
   workflow/context before provider call.
3. Ask Plan 2 InferenceService for structured TaskSpec or one clarification
   request; orchestrator never resolves a key or endpoint.
4. Permit at most two blocking clarification rounds; preserve question IDs and
   reject answers for old request/round IDs.
5. After round two, return a typed incomplete-task failure if required intent is
   still missing; do not guess destructive/final effects.
6. Add cancellation at every boundary and ignore late provider events.
7. Test complete, one-round, two-round, exhausted, stale, provider failure, and
   cancellation flows.

**Focused verification:** `go test ./backend/internal/rpaassistant -run
'TestTaskInterpretation(Complete|OneRound|TwoRounds|Exhausted|Stale|Cancel)' -count=1`.
Expected: no flow exceeds two rounds and late provider events cannot advance state.

## Task 4: Generate And Strictly Validate WorkflowPatch

**Files:** orchestrator/tests consuming Plans 1-4 interfaces.

**Why:** accepted TaskSpec must become a valid, grounded, risk-classified patch.

**Change Necessity:** Provider structured output alone is not admission authority.

**Impact / Compatibility:** no frontend mutation; preview-only output.

**Steps:**

1. Build provider input from TaskSpec, redacted page context, bounded current
   graph, selected catalog/templates, patch schema, and prohibited effects.
   Treat the Plan 3 page envelope as untrusted data and keep system instructions
   outside it.
2. Request exactly one structured `WorkflowPatch` through Plan 2
   InferenceService; its provider snapshot selects protocol/model/endpoint.
3. Reject text-only, multiple tool calls/choices, unknown nodes, raw AI
   selectors, patch limits, and schema failures.
4. Permit one visible schema-correction request on the same protocol; do not
   retry business logic or parse JSON from text.
5. Run Plan 1 patch/graph validation, Plan 3 element assignment resolution and
   freshness, then Plan 4 risk classification.
   Risk classification informs preview only; it does not issue or consume a
   TrialPermit and cannot block applying an otherwise valid high-risk workflow.
6. Apply to a deep clone with preallocated IDs and build the backend preview
   definition/diff. Never expose a partial clone.
7. Test valid creation/modification, invalid graph/config/ref, correction,
   prohibited node, stale base/context, and atomic rollback.

**Focused verification:** `go test ./backend/internal/rpaassistant -run
'TestGeneratePatch(Valid|Correction|InvalidGraph|RawSelector|Prohibited|Stale|AtomicRollback)' -count=1`.
Expected: valid requests produce one preview; invalid cases produce no admission;
high-risk valid previews remain apply-eligible but are marked for run approval.

## Task 5: Implement Memory-only PatchAdmission And Commit

**Files:** admissions owner/tests and App adapter.

**Why:** time passes between preview and user apply; the backend must recheck all
preconditions and preserve preview identity.

**Change Necessity:** frontend application of an earlier validated patch creates
TOCTOU and ID drift.

**Impact / Compatibility:** commit returns a definition but does not save it.

**Steps:**

1. Store canonical patch, preview definition/diff, fixed ID map, hashes,
   snapshot/bindings, validation/risk, provider/prompt/catalog versions, and
   expiry by opaque admission ID.
2. Bound to ten-minute TTL, four active admissions per workflow, and 32 total;
   revoke oldest unused deterministically.
3. Revoke on discard, workflow/session close, provider change, request cancel,
   and app shutdown/restart while state is active.
4. Implement linear states `active -> committing -> committed|rejected` plus
   `active -> revoked|expired`. Enter `committing` with one CAS/mutex
   linearization point; committing admissions cannot expire/evict/revoke.
   Shutdown/navigation cancels in-flight revalidation and produces rejected.
   Retain bounded committed/rejected tombstones and committed result for ten
   minutes so the frontend can recover idempotently.
5. `CommitWorkflowPatch` accepts admission ID/current definition, recomputes full
   base hash, revalidates page/target assignments, policy, graph, apply
   eligibility, and returns final normalized definition/hashes/report. It never
   issues, checks, or consumes a Plan 4 permit; run authorization remains inside
   `RpaDesignerRun`.
6. Preserve preview ID map. Any failure returns no definition and does not consume
   current frontend state; stale/expired/consumed cannot be retried as new.
7. Add race tests for concurrent commit/revoke/expiry, workflow edits, page
   navigation, provider change, shutdown during revalidation, and idempotent
   committed-result recovery.

**Focused verification:**

```powershell
go test -race ./backend/internal/rpaassistant -run 'TestAdmission(Commit|Revoke|Expire|Shutdown|Recover).*Concurrent' -count=20
```

Expected: one terminal state wins, committing is never evicted, and commit has no
permit-store call.

## Task 6: Add Generation IPC And Lifecycle Wiring

**Files:** existing assistant proto/wire/client/App owners and tests.

**Why:** frontend needs typed start/clarify/cancel/commit/revoke operations and a
single ordered event stream.

**Change Necessity:** provider-operation IPC from Plan 2 does not carry workflow
generation state.

**Impact / Compatibility:** additive methods/event; no existing Designer IPC
changes.

**Steps:**

1. Add generation start, clarification submit, cancel, patch validate,
   `CommitWorkflowPatch`, committed-result get, admission revoke, and one-request
   screenshot authorization issue/revoke methods.
2. Add `rpa:assistant:generation-event` with version/request/session/sequence and
   exactly one terminal state.
3. Cancel active operations and revoke admissions on App shutdown.
4. Add typed sanitized errors for stale workflow/context, clarification, model
   structure, validation, policy, screenshot authorization, and admission
   expiry/revoke/consume/rejected.
5. Add Go wire/handler and TypeScript codec/event-order tests, including unknown
   fields and late/out-of-order events.

**Focused verification:**

```powershell
go test ./backend/internal/transport/protoipc ./backend -run 'TestRpaAssistant(GenerationCodec|GenerationHandlers|ScreenshotAuthorization|CommitRecovery)' -count=1
npm run test --prefix frontend -- --run src/shared/ipc/rpaAssistant.test.ts
```

Expected: named tests execute, screenshot bytes never appear in events/logs, and
committed result can be retrieved without a second commit.

## Task 7: Build Assistant State And Right-side Dock

**Files:** frontend assistant state/hook/components/tests.

**Why:** users need a focused collaboration flow inside the current canvas.

**Change Necessity:** adding chat state directly to the giant page would violate
owner/complexity constraints.

**Impact / Compatibility:** assistant opens only by explicit toolbar action;
closed state preserves current workspace.

**Steps:**

1. Implement a reducer/state machine for unconfigured, context, interpretation,
   clarification, retrieval, generation, cancellation, failure, patch,
   commit/discard, applied, stale, expired, and revoked states.
2. Filter by session ID/global sequence and request ID. A terminal closes only
   its request; late events for that request are ignored while a later repair or
   modify request in the same session continues at a higher global sequence.
3. Build a 380-420px resizable dock on wide Designer windows and an overlay at
   constrained width; keep dimensions stable through loading/error content.
4. Provide contextual modes create, modify selected nodes, and a disabled repair
   entry explaining Plan 6 state through controls rather than feature copy.
5. Add explicit attachments for page, selected graph, recent failure, and
   default-off screenshot authorization; show snapshot-bound image category,
   dimensions/size, outbound context categories, and redaction counts. Toggling
   creates/revokes a one-request backend grant, not a persistent policy boolean.
6. Add prompt/clarification controls, Cancel, Apply, Discard, settings shortcut,
   validation/risk/unresolved lists, provider usage, and backend-derived
   `applyEnabled`/blocking reasons. Disable Apply in UI when false; commit still
   rechecks authoritatively.
7. Use Lucide icons/tooltips and existing compact design tokens; do not add a
   separate top-level AI page or nested card layout.
8. Add reducer/component tests for every required state, focus/keyboard behavior,
   narrow/wide mode, cancel, and stale transitions.

**Focused verification:** `npm run test --prefix frontend -- --run
src/modules/browser/rpa-assistant`. Expected: every state executes, Apply follows
backend eligibility, and screenshot grant is default-off/one-request/revoked on
cancel.

## Task 8: Add Canvas Ghost Diff And One-entry Apply

**Files:** ghost/list components, Designer canvas/page wiring, tests.

**Why:** users must inspect exact graph changes before applying.

**Change Necessity:** a textual patch list alone cannot show placement/edges and
frontend must not recreate backend operations.

**Impact / Compatibility:** ghost data is pointer-inert and never enters current
definition until commit succeeds.

**Steps:**

1. Require backend diff to include before/after node and edge projections with
   stable coordinates and IDs.
2. Pass ghost projections into `DesignerCanvas`, include ghost extents in canvas
   size calculations, and render inside the same pan/zoom coordinate surface as
   real nodes. Ghosts remain pointer-events-none.
3. Keep real selection/drag/connect handlers bound only to current definition.
4. Show matching patch list entries and navigate/focus corresponding ghost or
   real node without mutating either.
5. Before Apply, capture workflow ID, exact before definition, and definition
   hash; enable one central definition-mutation lock used by
   `updateDefinition`, undo/redo, drag/connect, recorder, picker, template/import,
   and node editors. Only a commit-result application with matching expected hash
   may bypass it.
6. Call backend commit. Before applying the response, CAS-check active workflow
   ID and current hash. On mismatch/route switch, do not overwrite; retain the
   idempotent committed result for explicit recovery/regeneration and release
   the lock.
7. On matching success only, call existing `updateDefinition` once with returned
   definition, exact before snapshot, forced history, and commit bypass token.
   Mark save dirty; do not call save/version/run.
8. On Discard, revoke active admission and remove ghost/list state.
9. Add tests for keyboard/node/edge/undo/redo/recorder/picker/template/import
   attempts during Apply, route close/workflow switch, response CAS mismatch,
   committed-result recovery, one undo entry, fixed IDs, explicit Save, and Plan
   4 run path.
10. Mount toolbar/dock/ghost through wiring-only additions to
   `RpaDesignerPage.tsx`; enforce line budget.

**Focused verification:**

```powershell
npm run test --prefix frontend -- --run src/modules/browser/rpa-assistant/CanvasGhostDiff.test.tsx src/modules/browser/rpa-assistant/useRpaAssistant.test.ts
npm run build --prefix frontend
```

Expected: ghost bounds follow pan/zoom, concurrent mutations never overwrite,
and one matching commit creates exactly one undo entry.

## Task 9: Add Playwright Viewport Evidence And Close Gate 5

**Files:** package/Playwright config, deterministic injected transport, e2e spec.

**Why:** dock/canvas/toolbars must remain usable at actual desktop dimensions.

**Change Necessity:** jsdom cannot prove bounding boxes, overflow, or ghost/canvas
layout.

**Impact / Compatibility:** test-only browser transport; production still uses
binary IPC.

**Steps:**

1. Run:

   ```powershell
   npm install --prefix frontend --save-dev @playwright/test@^1.46.1
   npm --prefix frontend exec -- playwright install chromium
   ```

2. Add scripts `test:e2e: playwright test` and a config that starts Vite on a
   fixed test port with an injected mock assistant/backend client.
3. Exercise unconfigured, context, clarification, generating, patch-ready,
   validation failure, stale, applying, applied, and cancelled states.
4. Capture 1360x900, 1100x720, and 1600x1000 screenshots; assert dock 380-420px
   when fixed, overlay at narrow width, no horizontal overflow/overlap, readable
   controls, stable canvas, and visible pointer-inert ghosts.
5. Measure local cancel UI transition and require <=250ms; late events cannot
   re-enable Apply.
6. On a clean runner, run `npm ci --prefix frontend` then
   `npm --prefix frontend exec -- playwright install chromium` before E2E.
7. Run all plan verification commands and compatibility smoke.
8. Confirm Gate 4 evidence is a plan prerequisite and trial run still uses its
   permit-enforced path; commit itself has no permit dependency.
9. Run `git diff --numstat` against TaskStartSnapshot and enforce <=100 page
   wiring lines/no cohesive block >40 lines.
10. Architecture-review orchestration interfaces, admission atomicity, UI owner,
   history integration, and absence of auto-save/run.

**Focused verification:** `npm run test:e2e --prefix frontend --
--project=chromium e2e/rpa-assistant.spec.ts`. Expected: all named viewport/state
cases pass and screenshots contain nonblank canvas/ghost pixels with no overlap.

## Risks And Rollback

- Model quality is variable. Deterministic safety gates reject or preview-only;
  never relax schema/grounding/risk to improve apparent success.
- Canvas overlay may drift from local pan/zoom. Consume the same viewport
  transform read-only and verify screenshots.
- A late stream can race cancellation/commit. Reducer and backend admission
  terminal states both fail closed.
- Rollback removes assistant entry/IPC/orchestrator/admissions together. Current
  workflow state remains native; no chat/session migration exists yet.

## Retirement

- Admissions and generation operations are memory-only and expire/revoke.
- No direct model JSON import or frontend patch engine is retained.
- Existing manual/template/recorder flows remain first-class compatibility paths.
- ADR signal: orchestrator interfaces, PatchAdmission/commit authority, user-
  controlled lifecycle, retrieval budget, and one-history-entry integration.

## Gate 5 Exit

- Plans 1-4 remain green.
- Valid patch preview/commit is atomic, grounded, risk-classified, and ID-stable.
- No precommit mutation, auto-save, auto-run, or direct provider call exists.
- All assistant states and actual Designer viewports pass.
- Giant file budget is respected.
- Architecture checkpoint is `continue`; otherwise stop before Plan 6.

When execution-time commit authority exists, create one scoped commit only after
each coherent task passes focused verification. Otherwise leave task-owned
changes uncommitted and record status/evidence explicitly.
