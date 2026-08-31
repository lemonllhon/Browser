# Plan 3: Page Context, Redaction, And Element Grounding

## Goal

Capture a bounded semantic page context through existing Designer CDP sessions,
redact it before external use, resolve snapshot-scoped `ElementRef` assignments
into native selector fields plus runtime-safe `selectorBinding`, and preserve
manual picker and legacy workflow compatibility.

## Architecture

`backend/internal/rpaassistant/grounding` owns transient snapshots, semantic
collection, redaction, DOM signatures, matching, and catalog-driven field
assignments. Existing Designer/CDP code is an adapter, not a second collector.
Snapshots stay in memory. Saved workflows contain only executable native fields
and additive binding metadata; they do not contain `ElementRef` or page context.

## Tech Stack

- Existing Go CDP/WebSocket infrastructure and Designer target sessions.
- Embedded bounded JavaScript collector executed through CDP.
- Plan 1 catalog/schemas/validator and frontend Vitest harness.
- Existing binary IPC and selector picker UI.

## Baseline / Authority Refs

- `docs/aegis/BASELINE-GOVERNANCE.md`.
- `docs/aegis/baseline/2026-08-29-initial-baseline.md`.
- Approved design sections 9, 10.3, 11, 14, 19, 21, and 22.
- Plan 1 complete catalog and selector-binding schema.
- Plan 2 provider/private-store gate, consumed only as interfaces; no provider
  call is made in this plan.

## Compatibility Boundary

- Workflow envelope remains version 1; no database migration.
- Existing workflows without `selectorBinding` continue to load, save, export,
  import, and run through native selector fields.
- Existing manual picker remains available and gains binding metadata for new
  picks.
- Existing legacy selector fallbacks remain Runner compatibility behavior, not
  an AI grounding path.
- No AI-authored raw CSS/XPath becomes apply-enabled.
- Do not add generation, risk permits, assistant UI, or repair.

## TDD Route

- Mode: off.
- Decision: skipped.
- Strict authority: not applicable.
- Test posture: focused implementation followed by fixture-backed unit,
  integration, race, privacy-canary, compatibility, and performance regression.
- Reason: TDD mode is off; page-data and selector persistence still require
  fail-closed verification.
- Verification: commands below.

## Verification

For every focused Go `-run` command below, first invoke
`scripts/verify-go-tests.ps1` with the exact listed test names so a zero-match run
fails.

```powershell
go test ./backend/internal/rpaassistant/grounding -count=1
go test -race ./backend/internal/rpaassistant/grounding -count=1
go test ./backend/internal/transport/protoipc -run 'TestRpaAssistant(PageContext|ElementAssignment)' -count=1
go test ./backend -run 'TestRpa(AssistantPageContext|ElementRef|SelectorBinding|DesignerFrame|ElementSelector)' -count=1
go test ./backend/... -count=1
npm run test --prefix frontend -- --run src/modules/browser/rpa/selectorAssignments.test.ts
npm run build --prefix frontend
go test -tags=cdp_integration ./backend -run 'TestRpaAssistantGroundingFixtures|TestRpaAssistantCaptureP95' -count=1
git diff --check
```

## Planning Readiness

### Requirement Ready Check

- Requirement source: approved design page-context and ElementRef contract.
- Scenario: user opens a real page; AI references locally observed elements;
  committed workflow remains native and self-contained.
- Acceptance: zero forbidden outbound fields, 50KB bound, exact matching formula,
  100% grounding for apply-enabled required interactions.
- Open blockers: Plans 1-2 must pass.
- Decision: ready with prerequisite gates.

### Change Necessity

- User-visible need: page-aware workflow generation without invented selectors.
- No-change option: send existing picker result/raw DOM or let model write CSS.
- Why insufficient: picker metadata includes sensitive/raw fields, current
  selector scoring is permissive, and model selectors are ungrounded.
- Minimum boundary: one grounding domain, a thin CDP adapter, catalog assignment
  metadata, IPC, and manual-picker integration.
- Decision: code-change.

### Existence Check

- New surfaces: PageContextSnapshot collector/store, redactor, matcher,
  assignment resolver, selectorBinding.
- Reuse: existing sessions, picker scripts, candidates, frame/shadow helpers,
  catalog, validator, and native selector fields.
- Why insufficient: no bounded/redacted context, no ElementRef lifecycle, no
  strict semantic match, and no persisted provenance.
- Creation proof: each surface closes an approved privacy or grounding boundary.
- Entropy impact: legacy execution selectors remain; no second Runner or page
  driver is created.
- Decision: add-with-proof.

### Architecture Integrity Lens

- Invariant: snapshot is transient; saved workflow is native and executable.
- Canonical owner: grounding package plus catalog-declared assignment paths.
- Overlap to avoid: recorder data as context, frontend-only bindings, legacy
  probe fallback as admission.
- Higher-level simplification: picker and AI admission share one resolver.
- Retirement: stop new writes of raw pick metadata after equivalent manual
  picker evidence; preserve old reads.
- Verdict: proceed after Plan 2.

### BaselineUsageDraft

- Required refs: governance, initial baseline, approved design, Gates 1-2.
- Acknowledged before planning: current selector/picker/recorder/frame owners and
  Plan 1 catalog hashes.
- Cited in this plan: all required refs.
- Missing refs: none; a missing catalog selector path rewinds to Plan 1.
- Decision: continue.

### Plan Pressure Test

- Owner / contract / retirement: grounding package owns new writes; old reads
  remain compatibility-only.
- Architecture integrity: no catalog amendment after Gate 1 and no second CDP
  driver/matcher.
- Verification: privacy, fixture, binding, legacy, backup, race, p95.
- Executability: eight ordered tasks with focused commands.
- Pressure result: proceed after Gates 1-2.

### Complexity Budget

- Artifact class: source, test, selector contract, and privacy complexity.
- Current pressure: grounding-related functions are embedded in giant files.
- Projected pressure: within new package/helper; over-budget if collector or
  assignment logic is added in place.
- Budget result: at-risk and governed.
- Planned governance: Gate-2 line snapshot, frontend <=100 wiring lines, backend
  <=75 wiring lines, no new cohesive block over 40 lines in either giant owner.

### Plan-Time Complexity Check

- Existing pressure: collector/picker/recorder and frontend assignment logic are
  embedded in giant files.
- Better boundary: embedded collector asset, grounding package, thin App adapter,
  frontend pure assignment helper.
- Recommendation: extract/reuse; giant files receive wiring only and must remain
  within approved budgets.

### Execution Readiness View

- Intent Lock: bounded context, redaction, ElementRef, binding persistence.
- Scope Fence: no provider call, generation/admission UI, permit, or repair.
- Baseline Lock: Gates 1-2 hashes/evidence and current selector compatibility.
- Owner Constraints: catalog paths immutable after Gate 1; grounding service
  owns snapshot/matching/assignment; Runner consumes native selectors.
- Compatibility: workflows without bindings use legacy selectors unchanged.
- Retirement: stop new unsafe pick metadata; preserve old reads.
- Task Batches: contract verification, store, collector, redaction/privacy,
  matching, assignment, picker/IPC, gate.
- Test Obligations: exact unit/race/CDP/save/export/archive/build/p95 commands.
- Review Gate: architecture checkpoint before Plan 4.
- Drift / Rewind: missing selector/repair path returns to Plan 1, updates hash,
  and reruns Gates 1-2 before Plan 3 resumes.
- Evidence: catalog hash, privacy canaries, fixture results, line counts.
- Advisory Boundary: planning guidance, not completion authority.

### TaskStartSnapshot

Before first write, record branch/status, Gate 1 catalog/schema hashes, Gate 2
archive canary evidence, and current line counts for both giant owners. Confirm
no snapshot/private page-context file exists on disk.

### Execution Unit Rule

Execute one grounding owner, one catalog path family, or one fixture expectation
per 2-5 minute unit. Add collector fields only with the matching redaction and
fixture assertion in the same small unit. Run the task-focused command after
each file group; any catalog gap rewinds immediately instead of continuing.

## File Map

### Create

- `backend/internal/rpaassistant/grounding/types.go`.
- `backend/internal/rpaassistant/grounding/collector.go` and `collector.js`.
- `backend/internal/rpaassistant/grounding/policy.go` and `redactor.go`.
- `backend/internal/rpaassistant/grounding/signature.go` and `matching.go`.
- `backend/internal/rpaassistant/grounding/assignment.go` and `store.go`.
- Focused `*_test.go` files for every owner.
- `backend/rpa_assistant_grounding_adapter.go` and tests.
- `frontend/src/modules/browser/rpa/selectorAssignments.ts` and tests.
- Controlled pages under `backend/testdata/rpa-grounding/` for ordinary,
  dynamic, iframe, Shadow DOM, ambiguity, redaction, and closed/inaccessible
  boundaries.

### Modify

- No Plan 1 catalog/schema asset. If any selector, binding, risk, or repair path
  is missing, stop and rewind Plan 1 rather than amending the catalog here.
- `backend/proto_rpa_assistant.go` and
  `backend/internal/transport/protoipc/wire_rpa_assistant.go`.
- `frontend/src/shared/ipc/rpaAssistant.ts`.
- `frontend/src/modules/browser/pages/RpaDesignerPage.tsx` for picker wiring only.
- Existing focused selector/frame tests where they own compatibility evidence.

## Task 1: Freeze Grounding Contracts And Fixture Expectations

**Files:** read-only Plan 1 schemas/catalog plus
`backend/internal/rpaassistant/grounding/types.go` and contract tests.

**Why:** collection and assignment must agree on safe fields and every writable
selector path before CDP logic is added.

**Change Necessity:** current selector paths are implicit and inconsistent across
single/nested nodes; Plan 3 must verify and consume the Gate-1 typed declaration.
Any missing declaration rewinds Gate 1 rather than creating one here.

**Impact / Compatibility:** additive metadata; old configs remain readable.

**Steps:**

1. Verify every required selector, matching `findBy`, binding path, selector
   action, candidate, frame/shadow, risk, and repair path already exists in the
   Gate-1 catalog. If one is missing, stop and rewind Gate 1; do not modify it in
   Plan 3.
2. Cover representative nested shapes: `event-click.multiClicks`,
   `forms.formFields`, `get-text` lists/details/dynamic groups, conditions,
   loops, hover waits, screenshots, and press-key targets.
3. Consume canonical `PageContextSnapshot`, `ElementRef`, `ElementAssignment`,
   `ResolvedElementBinding`, freshness result, and typed grounding errors from
   the approved schemas.
4. Assert unsupported/custom paths are `aiWritable: false`; do not infer or
   patch a partial mapping.
5. Version the controlled page fixture manifest and expected interactive
   elements, redactions, signatures, and assignment paths.
6. Run shared contract/catalog tests before implementing collection.

The grounding owner must expose these exact backend APIs:

```go
func (s *Service) Capture(ctx context.Context, req CaptureRequest) (SnapshotSummary, error)
func (s *Service) ContextForProvider(ctx context.Context, snapshotID string, req ContextRequest) (UntrustedPageContext, error)
func (s *Service) ResolveAssignments(ctx context.Context, req ResolveAssignmentsRequest) (ResolvedAssignments, error)
func (s *Service) VerifyBindings(ctx context.Context, req VerifyBindingsRequest) (BindingVerification, error)
func (s *Service) RegisterUserPick(ctx context.Context, req UserPickObservation) (UserPickToken, error)
func (s *Service) ConsumeUserPick(ctx context.Context, req ConsumeUserPickRequest) (ResolvedAssignments, error)
```

`ResolveAssignmentsRequest` contains `operationId`, snapshot ID, exact
node/client reference, catalog config path, binding role, ElementRef, and
required flag. `ContextForProvider` is backend-internal; IPC returns only
`SnapshotSummary` and opaque IDs.

**Focused verification:** `go test ./shared/rpa
./backend/internal/rpaassistant/grounding -run
'Test(GroundingContract|CatalogSelectorPaths|GroundingAPITypes)' -count=1`.
Expected: named cases execute and Gate-1 hashes are unchanged.

## Task 2: Add A Bounded Transient Snapshot Store

**Files:** grounding store/types/tests.

**Why:** ElementRef must be scoped, cancellable, and unavailable after expiry or
navigation without persisting page data.

**Change Necessity:** no current owner ties observed elements to a snapshot and
definition operation.

**Impact / Compatibility:** memory-only App service; restart clears all entries.

**Steps:**

1. Store snapshots by random snapshot ID with profile/target IDs, canonical
   origin/path, DOM signature, timestamps, and safe element records.
2. Use snapshot-scoped opaque element IDs; never expose raw map pointers or CDP
   node IDs as authority.
3. Bound the store to ten-minute TTL, eight snapshots per profile, and 64 total;
   evict oldest unused entries deterministically.
4. Revoke snapshots on target close, navigation, profile session stop, explicit
   cancel, and application shutdown.
5. Add injected clock/ID tests for expiry, eviction, revoke/read races, and
   restart-empty behavior under `-race`.

Manual pick tokens are five-minute, one-use observations bound to profile,
target, element, and catalog path; discard/navigation/session close revokes them.

**Focused verification:** `go test -race
./backend/internal/rpaassistant/grounding -run
'Test(SnapshotStore|UserPickToken).*(Expire|Evict|Revoke|Concurrent)' -count=20`.
Expected: exactly one consume wins and no snapshot survives restart/shutdown.

## Task 3: Collect Semantic Page Context Through Existing CDP Sessions

**Files:** collector asset/domain, App adapter, controlled fixtures/tests.

**Why:** model context must describe the actual page without raw DOM or values.

**Change Necessity:** recorder and picker scripts are interactive/raw and cannot
serve as outbound context.

**Impact / Compatibility:** read-only CDP operation; existing picker/recorder
scripts and sessions remain unchanged.

**Steps:**

1. Embed `collector.js`; do not concatenate user text into executable script.
2. Collect only visible semantic text and interactive elements: tag, role,
   accessible name, state, allowlisted attributes, bounding box, safe ancestry,
   candidate inputs, frame/shadow provenance, and target metadata.
3. Never read form values, cookies, storage, headers, full HTML, browser
   fingerprint, account pools, or local paths.
4. Traverse the current page, same-origin frames, open Shadow DOM, and existing
   OOPIF target adapters. Record inaccessible/closed boundaries as explicit
   unresolved capabilities.
5. Add cancellation/deadline checks between targets and before storing results.
6. Use existing selector candidate generation only as input; recalculate
   stability under the strict matcher before admission.
7. Test fixture collection across ordinary/frame/shadow/dynamic pages and assert
   zero execution side effects.

**Focused verification:** `go test -tags=cdp_integration ./backend -run
'TestRpaAssistantGroundingFixtures' -count=1`. Expected: all versioned fixture IDs
execute, collected context has no forbidden field, and no page effect occurs.

## Task 4: Redact, Classify, And Deterministically Truncate

**Files:** policy/redactor owners and tests.

**Why:** outbound context must enforce privacy before Provider serialization.

**Change Necessity:** existing logger masking is key-name based and not recursive
enough for page structures.

**Impact / Compatibility:** only assistant context uses the new redactor; existing
logs remain unchanged in this plan.

**Steps:**

1. Remove URL query/fragment and reject embedded credentials.
2. Wrap every text/attribute observation in a versioned `untrusted-page-data`
   envelope. Remove secret/input values, sensitive attributes, request/storage data, and
   absolute paths before any snapshot is exposed through IPC.
3. Redact emails, phones, account/order identifiers, tokens, one-time codes,
   and configured sensitive terms from visible text and labels.
4. Return classification/redaction counts without original values.
5. Serialize and enforce the 50KB limit after redaction. Keep task/page metadata,
   then interactive elements, then bounded text; truncate deterministically by
   relevance/stability and return truncation counts.
6. Long text, file names/content, HTML fragments, and screenshots stay absent by
   default and require Plan 5 one-request authorization; Plan 3 exposes no
   boolean that can enable them.
7. Add nested map/slice, Unicode, long text, malicious prompt-injection text,
   attribute, URL, and secret
   canary tests. Search serialized output for every canary.

**Focused verification:** `go test ./backend/internal/rpaassistant/grounding -run
'Test(Redaction|ContextPolicy|UntrustedEnvelope|ContextLimit)' -count=1`.
Expected: all canaries are absent and serialized default context is <=50KB.

## Task 5: Implement DOM Signature And Exact Matching V1

**Files:** signature/matching owners and fixture tests.

**Why:** stale or ambiguous elements must fail closed at commit and run time.

**Change Necessity:** current heuristic scores can treat dynamic IDs/classes as
stable and do not implement the approved semantic threshold.

**Impact / Compatibility:** strict matcher applies to new bindings only; legacy
Runner selector behavior is unchanged.

**Steps:**

1. Canonicalize target ID, origin/path, frame tree, and safe ordered interactive
fingerprints; exclude values, timestamps, random IDs/classes, and counters.
2. Compute signature SHA-256 and material-change ratio; target/frame/navigation
mismatch, missing required element, or >30% change is material.
3. Implement matching weights exactly: selector uniqueness/stability 0.35,
   stable attributes 0.25, tag/role 0.15, normalized-name hash 0.15, frame/path
   0.10.
4. Require score >=0.85 and margin >=0.10 over second candidate; target/frame
   mismatch fails immediately.
5. Require unique preferred selector match or a single semantic best match.
6. Version the algorithm and add dynamic-ID, duplicate-label, moved-element,
   frame replacement, Shadow DOM, and ambiguous-competitor tests.

**Focused verification:** `go test ./backend/internal/rpaassistant/grounding -run
'Test(DOMSignature|MatchV1|Ambiguity|MaterialChange)' -count=1`. Expected: exact
scores/thresholds match fixtures and ambiguous/stale cases fail closed.

## Task 6: Resolve Element Assignments Into Native Config

**Files:** assignment/privacy owners and tests; Plan 1 catalog/schema is read-only.

**Why:** model references must become executable fields without persisting the
snapshot.

**Change Necessity:** a flat ElementRef list cannot map multiple/nested selector
roles safely.

**Impact / Compatibility:** additive `selectorBinding`; native selector fields
remain the Runner contract.

**Steps:**

1. Accept only operation ID, snapshot ID, ElementRef, existing node ID/new-node
   client ref, catalog config path, binding role, and required flag; reject raw
   selectors.
2. Validate path/role/type/AI-writable compatibility and uniqueness.
3. Resolve and populate native selector, `findBy`, candidates, frame/shadow path,
   and selector action for that exact catalog path.
4. Apply selector-admission privacy before persistence: allow only catalog-
   approved stable attributes; reject selectors/candidates containing URL query
   values, credentials/tokens, emails/account/order IDs, file paths/names, form
   values, or sensitive attribute values.
5. Canonicalize persisted page pattern to origin plus safe path pattern. Remove
   query/fragment; replace numeric IDs, UUIDs, emails, account/order/token-like,
   high-entropy, and configured-sensitive path segments with `{dynamic}`; keep
   only allowlisted static slugs and cap the pattern at 256 bytes.
6. Persist versioned binding source, safe page pattern, selected/fallback selectors,
   frame/shadow paths, captured time, matching version, and hashed semantic
   fingerprint; omit ElementRef/snapshot/raw text/rectangles.
7. Require native selector/findBy to match `binding.selected`; required paths
   must be grounded; optional paths are grounded or empty.
8. Add nested/multiple selector tests, invalid path/role/ref, stale snapshot,
   sensitive URL-path/privacy canaries, ambiguity, closed boundary, and no-
   partial-mutation cases across save/reopen/export/Plan-2 archive tests.

**Focused verification:** `go test ./backend/internal/rpaassistant/grounding -run
'Test(ResolveAssignments|SelectorPrivacy|SelectorBindingPersistence)' -count=1`.
Expected: required assignments resolve atomically and every sensitive selector
canary is rejected before native config is returned.

## Task 7: Expose The Internal Resolver And Route Manual Picks

**Files:** App/proto/wire/client adapter, selectorAssignments helper,
`RpaDesignerPage.tsx` wiring, tests.

**Why:** Plan 5 AI admission and current manual picks need one backend binding
contract without duplicating assignment logic.

**Change Necessity:** current frontend writes raw pick metadata and special cases
in a giant file.

**Impact / Compatibility:** existing manual behavior remains; new picks gain
runtime-safe bindings and omit unsafe metadata.

**Steps:**

1. Add IPC for context capture/refresh/cancel that returns only summary/counts/
   opaque snapshot ID. Keep context body and AI assignment resolution backend-
   internal for Plan 5.
2. Return a scoped `user-pick` token and safe candidate IDs with new picker
   results while preserving
   existing typed fields for current UI display.
3. Build a pure frontend assignment application helper that accepts only the
   backend-resolved native config patch and validates its catalog path.
4. Route new manual picks through one-use token consumption and backend
   resolution; preserve explicit host/
   coordinate strategies for inaccessible closed content.
5. Stop new writes of raw picked text, attributes, query URLs, input values, and
   bounding rectangles into workflow configs after save/reopen equivalence tests.
6. Keep reading legacy pick metadata for existing workflows; do not add a
   new-write fallback.
7. Add IPC round-trips, component/pure-helper tests, save/reopen/export tests,
   and existing selector/frame regressions.

**Focused verification:**

```powershell
go test ./backend/internal/transport/protoipc ./backend -run 'TestRpaAssistant(PageContextSummary|UserPickToken|SelectorBindingSaveExport)' -count=1
npm run test --prefix frontend -- --run src/modules/browser/rpa/selectorAssignments.test.ts
go test ./backend -run 'TestRpaDesigner(ElementSelector|Frame|LegacySelectorCompatibility)' -count=1
go test ./backend -run 'Test(FullBackupExcludesAIPrivate|CloudFullBackupExcludesAIPrivate)' -count=1
```

Expected: named tests execute; new saves contain safe bindings, legacy workflows
run, and private selector copies remain absent from archives.

## Task 8: Close Gate 3

1. Run all verification commands and privacy-canary searches.
2. Measure at least 30 controlled captures and record p95; require <2 seconds on
   the benchmark hardware manifest.
3. Save/export generated bindings, restart without snapshots/sessions/provider,
   and run through native fields.
4. Open/run legacy workflows without bindings and compare behavior.
5. Confirm giant files stay within wiring budgets and no second CDP driver or
   matcher exists.
6. Run `git diff --numstat` against TaskStartSnapshot. Enforce frontend <=100
   wiring lines, backend <=75, no cohesive giant-file block >40 lines.
7. Architecture-review data classification, ElementRef lifecycle, native field
   ownership, old-read/new-write retirement, and closed boundary behavior.
8. Stop before Plan 4 if any forbidden context leaks, required assignment is
   unresolved, or a saved workflow depends on a snapshot.

## Risks And Rollback

- OOPIF/frame navigation races can invalidate context during collection. Fail
  stale and recapture; do not retry against a different target silently.
- Dynamic classes/IDs can inflate selector confidence. The strict matcher owns
  admission even when legacy candidate scores are higher.
- Nested node shapes may share a `findBy` field. Catalog paths must encode the
  real compatibility constraint or mark the role non-AI-writable.
- Rollback removes new context/binding writes while retaining native selectors;
  additive binding metadata is ignored safely by old Runners.

## Retirement

- Stop new unsafe pick-metadata writes after equivalence evidence.
- Preserve old metadata reads only for persisted workflow compatibility.
- Do not retire legacy Runner selector fallback in this plan.
- ADR signal: PageContext trust boundary, matching version, selectorBinding
  persistence, old-read/new-write compatibility, and closed-content policy.

## Gate 3 Exit

- Plans 1-2 remain green.
- Context is bounded, redacted, cancellable, and memory-only.
- Apply-enabled required interactions are 100% grounded.
- `VerifyBindings` is a stable backend API and Plan 4 preflight/run enforcement
  explicitly consumes it for new bindings; workflows without bindings remain on
  legacy native-selector behavior.
- Saved workflows run without ElementRef/snapshot/session/provider.
- Legacy workflows remain compatible.
- Architecture checkpoint is `continue`; otherwise stop before Plan 4.

When execution-time commit authority exists, create one scoped commit only after
each coherent task passes focused verification. Otherwise leave task-owned
changes uncommitted and record status/evidence explicitly.
