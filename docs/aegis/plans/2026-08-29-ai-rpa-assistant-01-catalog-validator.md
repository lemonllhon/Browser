# Plan 1: Canonical RPA Catalog And Validator

## Goal

Create one complete, versioned contract for all 59 RPA nodes, add a strict
backend workflow/patch validator and frontend test harness, prove catalog-to-
Runner conformance, and retire the inline schema ownership without changing
existing workflow behavior.

## Architecture

`shared/rpa/node-catalog.v1.json` and `workflow-templates.v1.json` are the
canonical data contracts. The frontend
keeps only view-specific icon/custom-editor mappings. Go embeds the shared
assets and owns strict AI admission through `backend/internal/rpa/validator`.
The current permissive import/runtime compatibility paths remain separate and
are never called for AI input.

## Tech Stack

- JSON Schema draft 2020-12.
- Go 1.26 with `github.com/santhosh-tekuri/jsonschema/v6 v6.0.2` and
  `github.com/gowebpki/jcs v1.0.1`.
- React 18, TypeScript 5.3, Vite 5.
- Vitest 1, jsdom 24, and React Testing Library 14.

## Baseline / Authority Refs

- `docs/aegis/BASELINE-GOVERNANCE.md`.
- `docs/aegis/baseline/2026-08-29-initial-baseline.md`.
- `docs/aegis/specs/2026-08-29-ai-rpa-assistant-design.md`, sections 7.4,
  10-11, 19-22, and 24.
- `skills/trace-rpa-node-development/references/node-contract.md`.
- `skills/trace-rpa-node-development/references/node-catalog.md`.

## Compatibility Boundary

- Keep workflow envelope `schemaVersion: 1` and existing saved JSON readable.
- Do not make strict AI validation a prerequisite for existing manual save,
  import, scheduled tasks, or Runner entry points in this plan.
- Keep existing Trace and Automa alias behavior; isolate it behind compatibility
  adapters.
- Preserve all four current templates, editor fields, defaults, ports, reserved
  runtime keys, and Runner dispatch semantics.
- Unknown AI nodes fail. Existing non-AI compatibility normalization remains
  isolated until separately retired.

## TDD Route

- Mode: off.
- Decision: skipped.
- Strict authority: not applicable.
- Test posture: minimum extraction and contract changes followed by focused
  post-change regression and conformance tests.
- Reason: the approved Aegis mode disables strict TDD; this plan still requires
  tests proportional to a cross-runtime contract change.
- Verification: focused frontend/Go tests, full frontend build, backend suite,
  and final full Go suite.

## Verification

```powershell
npm run test --prefix frontend
npm run test --prefix frontend -- --run src/modules/browser/rpa
npm run build --prefix frontend
go test ./shared/rpa ./backend/internal/rpa/validator -count=1
go test ./backend -run 'Test(NodeCatalog|WorkflowValidator|RpaDesignerRunnerCatalogConformance)' -count=1
go test ./backend/... -count=1
go test ./... -count=1
git diff --check
```

Expected result: all commands exit `0`; catalog, frontend view registry, and
Runner registry contain the same 59 unique node types; both oversized owners are
net smaller.

## Planning Readiness

### Requirement Ready Check

- Requirement source refs: approved design and node end-to-end contract.
- Goals and scope refs: approved design M0 and Plan 1 gate.
- User / scenario refs: AI may generate only supported editable native nodes.
- Acceptance refs: spec sections 21.2, 21.4, 22, and 24.
- Open blocker questions: none.
- Decision: ready.

### Change Necessity

- User-visible need: models need a machine-readable and enforceable RPA
  capability boundary.
- No-change option: keep exporting an inferred frontend manifest.
- Why code change is necessary: the current manifest is frontend-only,
  incomplete for nested selector/runtime contracts, nondeterministic, and not
  enforced by the backend.
- Minimum change boundary: shared contract assets, focused validator/registry
  owners, frontend consumers, and wiring-only edits in existing giant files.
- Decision: code-change.

### Existence Check

- Proposed new surfaces: shared catalog/schemas, strict validator, frontend test
  harness, explicit Runner registry.
- Existing reuse candidates: inline defaults/layouts/manifest, Runner switch,
  current Vite build.
- Why insufficient: no cross-runtime authority, no strict admission, no
  conformance test, and no frontend test command.
- Creation proof: each new owner removes a responsibility from an oversized
  owner or establishes a contract required by all later plans.
- Entropy / retirement impact: delete inline ownership after equivalence; do not
  ship two catalogs.
- Decision: add-with-proof.

### Architecture Integrity Lens

- Invariant: one complete node contract; Runner remains execution authority.
- Canonical owner: `shared/rpa/node-catalog.v1.json` plus versioned schemas.
- Responsibility overlap: React view registry and Go registry may map UI/runtime
  implementations but cannot redefine data contracts.
- Higher-level simplification: strict backend validation replaces caller-side
  checks for AI admission.
- Retirement: delete inline defaults/layout/manifest owners after equivalence
  and conformance pass.
- Verdict: split owner and proceed.

### Plan Pressure Test

- Owner / contract / retirement: explicit and evidence-gated.
- Architecture integrity: complete catalog, filtered AI view.
- Verification scope: cross-language, templates, Runner, build, regressions.
- Task executability: bounded extraction slices with exact paths.
- Pressure result: proceed.

### BaselineUsageDraft

- Required refs: governance, initial baseline, approved design, node contract.
- Acknowledged before planning: all required refs and current inline/Runner
  owners.
- Cited in this plan: all required refs.
- Missing refs: none.
- Decision: continue.

### Complexity Budget

- Artifact class: source, test, and cross-runtime contract complexity.
- Current pressure: frontend/backend giant owners exceed 26K lines.
- Projected pressure: within focused owners; over-budget if catalog/editor/
  validator logic is added in place.
- Budget result: at-risk and governed.
- Planned governance: exact line-count snapshot, net-smaller giant owners, and no
  new cohesive block over 40 lines in either giant owner.

### Plan-Time Complexity Check

- Target files: 28K-line `RpaDesignerPage.tsx`, 26K-line
  `app_rpa_designer.go`, and new focused owners.
- Existing pressure: strongly over-budget and mixed-purpose.
- Owner fit: new contract/validator files have single reasons to change.
- Add-in-place risk: prohibited for new catalog or validator logic.
- Better boundary: shared catalog, frontend RPA modules, Go validator/registry.
- Recommendation: extract-first; both giant files must be net smaller.

### Execution Readiness View

- Intent Lock: complete catalog and strict validator only.
- Scope Fence: no provider, context capture, permit, generation, or repair.
- Baseline Lock: approved design and current 59-node/Runner evidence.
- Owner Constraints: `shared/rpa` owns types/catalog/hash/schema; frontend owns
  views; backend validator admits AI; Runner registry executes.
- Compatibility: strict validation is not wired to legacy save/import/run.
- Retirement: old catalog/schema owner deletes only after equivalence.
- Task Batches: harness, contracts/types, validator, Runner adapter, frontend
  extraction, retirement.
- Test Obligations: contract vectors, exact sets, templates, build, backend/full.
- Review Gate: architecture checkpoint before Plan 2.
- Drift / Rewind: any missing selector/repair/risk metadata returns to the
  complete catalog task and reruns Gate 1.
- Evidence: exact catalog/schema hashes, 59-type conformance, and line counts.
- Advisory Boundary: planning guidance, not completion authority.

### TaskStartSnapshot

Before the first source write, record branch/status, the approved-spec SHA-256,
Plan 1 baseline refs, and line counts for `RpaDesignerPage.tsx` and
`app_rpa_designer.go`. Record unrelated worktree paths and do not stage, edit,
or revert them.

### Execution Unit Rule

Execute one named file/function/test vector per 2-5 minute unit. Catalog work is
split by the five node groups; editor work by the five editor files; schema work
by one schema plus its focused test. Run the task's focused command after each
file group. Do not batch an entire numbered subsystem step into one unreviewed
edit.

## File Map

### Create

- `shared/rpa/node-catalog.v1.json`.
- `shared/rpa/workflow-templates.v1.json`.
- `shared/rpa/schemas/node-catalog.v1.schema.json`.
- `shared/rpa/schemas/workflow-templates.v1.schema.json`.
- `shared/rpa/schemas/workflow-definition.v1.schema.json`.
- `shared/rpa/schemas/workflow-patch.v1.schema.json`.
- `shared/rpa/schemas/page-context.v1.schema.json`.
- `shared/rpa/schemas/selector-binding.v1.schema.json`.
- `shared/rpa/schemas/validation-report.v1.schema.json`.
- `shared/rpa/schemas/assistant-error.v1.schema.json`.
- `shared/rpa/assets.go`, `contracts.go`, `canonicaljson.go`, and focused tests.
- `shared/rpa/testdata/valid-workflow.json` and bounded invalid fixtures.
- `frontend/vitest.config.ts` and `frontend/src/test/setup.ts`.
- `frontend/src/modules/browser/rpa/types.ts`.
- `frontend/src/modules/browser/rpa/nodeCatalog.ts`.
- `frontend/src/modules/browser/rpa/nodeViewRegistry.ts`.
- `frontend/src/modules/browser/rpa/nodeIcons.tsx`.
- `frontend/src/modules/browser/rpa/workflowDefinition.ts`.
- `frontend/src/modules/browser/rpa/workflowTemplates.ts`.
- `frontend/src/modules/browser/rpa/nodeManifest.ts`.
- Collocated `*.test.ts` files for those frontend owners.
- `backend/internal/rpa/validator/validator.go`, `graph.go`, `limits.go`, and
  `validator_test.go`.
- `backend/rpa_designer_runner_registry.go` and
  `backend/rpa_designer_runner_registry_test.go`.
- `backend/rpa_designer_workflow.go` and
  `backend/rpa_designer_workflow_test.go`.
- `qa/rpa-assistant/fixtures.v1.json` with five approved task-family IDs,
  expected effects, and a stable fixture version.
- `scripts/verify-go-tests.ps1` and focused self-tests.

### Modify

- `frontend/package.json`, `frontend/package-lock.json`,
  `frontend/tsconfig.json`, `frontend/tsconfig.node.json`, and
  `frontend/vite.config.ts`.
- `frontend/src/modules/browser/pages/RpaDesignerPage.tsx`.
- `backend/app_rpa_designer.go`, `go.mod`, and `go.sum`.
- `skills/trace-rpa-node-development/references/node-catalog.md`.
- `skills/trace-rpa-node-development/references/node-contract.md`.
- `skills/trace-rpa-template-library/SKILL.md`.

## Task 1: Add The Frontend Test Harness

**Files:** frontend package/config/setup files and
`frontend/src/test/setup.test.ts`.

**Why:** every later plan adds interactive frontend states, while the repository
currently has no frontend test command.

**Change Necessity:** production build alone cannot verify reducers, codecs,
catalog projections, or component state transitions. The minimum owner is a
Vitest/jsdom harness that reuses React/Vite conventions.

**Impact / Compatibility:** no production behavior changes; keep existing
`dev`, `build`, and `preview` scripts unchanged.

**Steps:**

1. Run:

   ```powershell
   npm install --prefix frontend --save-dev vitest@^1.6.1 jsdom@^24.1.3 @testing-library/react@^14.3.1 @testing-library/jest-dom@^6.6.3 @testing-library/user-event@^14.5.2
   ```

2. Add scripts to `frontend/package.json`:

   ```json
   "test": "vitest run",
   "test:watch": "vitest"
   ```

3. Configure `frontend/vitest.config.ts` with React SWC, `jsdom`, globals,
   `src/test/setup.ts`, CSS enabled, and alias `@` to `frontend/src`.
4. In `setup.ts`, import `@testing-library/jest-dom/vitest`, clean up after each
   test, and restore mocks.
5. Add one deterministic smoke test that renders a button and verifies its
   accessible name.
6. Run `npm run test --prefix frontend` and expect one passing test with no
   unhandled error.
7. Run `npm run build --prefix frontend` and expect TypeScript/Vite success.

**Focused verification:** the two commands in steps 6-7. Expected: the named
smoke test executes and both commands exit 0.

## Task 2: Define And Embed The Complete Contract

**Files:** all `shared/rpa` assets, tests, `go.mod`, `go.sum`, and Vite/TypeScript
shared-path configuration.

**Why:** later providers, grounding, patch admission, and risk policy require a
single versioned contract available to TypeScript and Go.

**Change Necessity:** an AI-only subset or generated download would leave the
current frontend and Runner as competing authorities. The minimum stable path is
a complete catalog with filtered `aiEligible` metadata.

**Impact / Compatibility:** contract extraction only; no current caller switches
in this task.

**Steps:**

1. Add `github.com/santhosh-tekuri/jsonschema/v6 v6.0.2` and
   `github.com/gowebpki/jcs v1.0.1` as direct dependencies; run `go mod tidy`.
2. Define the catalog schema with required fields `version`, `nodes`, unique
   `type`, aliases, effective defaults, field schemas, declarative visibility,
   `aiWritable`, ports, logical Runner handler, runtime keys, selector paths,
   minimum risk, risk rules, `repairPolicy`, resume-safe paths, and `aiEligible`.
3. Populate all 59 nodes from `automaBlockDefaults`, `blockEditLayouts`,
   `blockTemplates`, selector write-target adapters, and Runner behavior. Resolve
   every creation-default/export-default mismatch explicitly; do not coerce all
   strings or numbers globally.
4. Mark non-serializable custom visibility fields `aiWritable: false`.
5. Define the seven approved schemas with `$id`, `schemaVersion: 1`, bounded
   strings/arrays/depth, discriminated patch operations, and `additionalProperties`
   rules that match the approved spec.
6. Implement `shared/rpa/assets.go` with `//go:embed` for the catalog and schemas.
7. Define canonical Go `WorkflowDefinition`, `WorkflowNode`, `WorkflowEdge`,
   discriminated `WorkflowPatch` operations, `ElementAssignment`,
   `ValidationFinding`, `ValidationReport`, and `PatchEvaluation` in
   `contracts.go`; backend adapters must not create another canonical Go owner.
8. Expose these pure APIs:

   ```go
   func ParseDefinitionJSON(raw []byte, limits Limits) (WorkflowDefinition, error)
   func CatalogHash() string
   func SchemaHashes() map[string]string
   func CompileSchema(id string) (*jsonschema.Schema, error)
   func DefinitionHash(def WorkflowDefinition) (string, error)
   func ExecutionHash(def WorkflowDefinition) (string, error)
   func NodeHash(node WorkflowNode) (string, error)
   func EdgeHash(edge WorkflowEdge) (string, error)
   func ValueHash(value any, present bool) (string, error)
   ```

9. Implement RFC 8785 through pinned JCS; reject duplicate JSON keys and
   non-finite numbers before canonicalization. Test official vectors plus
   numeric, Unicode, key-order, absent-value, and rejection cases.
10. Add tests for schema compilation, exact node count/type uniqueness, required
   runtime/selector metadata, valid fixtures, invalid bounds, and stable SHA-256
   hashes.
11. Add the shared directory to Vite `server.fs.allow`, and add
   `@rpa-contracts/* -> ../shared/rpa/*` to TypeScript/Vitest aliases.
12. Add the fixed five-family fixture manifest for Plans 3/6.
13. Define four shared template blueprints with stable logical node references,
    type/config/edge data, and template metadata. Frontend instantiation replaces
    logical refs with fresh runtime IDs; Go retrieval reads the same blueprint.
    Add conformance against normalized current templates.
14. Add `scripts/verify-go-tests.ps1`. It accepts package and exact test names,
    runs `go test -list`, fails if any name is absent, then runs an anchored union.
    Its interface is
    `-Package <go-package> -Names <string[]> -Count <int=1>` and it propagates the
    `go test` exit code.
15. Run `go test ./shared/rpa -count=1` and the frontend smoke/build commands.

**Focused verification:**

```powershell
go test ./shared/rpa -run 'Test(Catalog|Schemas|CanonicalJSON|ContractTypes|FixtureManifest)' -count=1
```

Expected: named tests execute, schema/hash vectors pass, and node count is 59.

**Task 2 execution units:**

| Unit | Exact file/content | Focused proof |
| --- | --- | --- |
| 2A | `node-catalog.v1.schema.json`: catalog envelope/node metadata | `TestNodeCatalogSchema` |
| 2B | `node-catalog.v1.json`: 15 General nodes | `TestCatalogGroupGeneral15` |
| 2C | same catalog: 15 Browser nodes | `TestCatalogGroupBrowser15` |
| 2D | same catalog: 14 Web interaction nodes | `TestCatalogGroupWeb14` |
| 2E | same catalog: 7 Control flow nodes | `TestCatalogGroupControl7` |
| 2F | same catalog: 8 Data nodes and exact total | `TestCatalogGroupData8AndTotal59` |
| 2G | `workflow-templates.v1.schema.json` plus four logical-ref blueprints | `TestSharedTemplateBlueprints4` |
| 2H | `workflow-definition.v1.schema.json` | `TestWorkflowDefinitionSchema` |
| 2I | `workflow-patch.v1.schema.json` and every discriminated operation | `TestWorkflowPatchSchemaOperations` |
| 2J | `page-context.v1.schema.json` | `TestPageContextSchema` |
| 2K | `selector-binding.v1.schema.json` | `TestSelectorBindingSchema` |
| 2L | validation-report and assistant-error schemas | `TestValidationAndErrorSchemas` |
| 2M | canonical Go types/loaders/embedded assets | `TestContractTypesAndAssets` |
| 2N | RFC 8785/JCS and all hash functions | `TestCanonicalJSONAndHashes` |
| 2O | Vite/TS aliases and JSON imports | frontend `nodeCatalog.test.ts` |
| 2P | fixed fixture manifest | `TestFixtureManifestFiveFamilies` |

For each unit run `scripts/verify-go-tests.ps1` with the listed exact test (or
the named frontend test), and stop before the next row unless the test exists and
passes. One row is one execution/review unit; node groups are never populated in
one combined edit.

## Task 3: Implement Strict Backend Validation

**Files:** `backend/internal/rpa/validator/*` and shared contract tests.

**Why:** AI output must fail before it reaches permissive normalization or the
Runner.

**Change Necessity:** current parsing only checks JSON syntax and trims fields;
the minimum change is one backend validator consumed by later admission paths.

**Impact / Compatibility:** validator is the sole patch evaluation/precondition
owner; shared/rpa owns only types, schemas, and canonical hashes. Do not wire
strict validation into legacy save/import/run paths in Plan 1.

**Steps:**

1. Consume canonical `shared/rpa` types and define validator-owned deterministic
   findings with code, severity, operation/node/edge location, config path,
   message, and required action.
2. Parse with byte/depth/count limits before schema validation.
3. Validate catalog node types, allowed config fields/types, required and
   visibility rules, ports, variables, reserved keys, and AI eligibility.
4. Validate unique IDs, edge endpoints, a catalog-valid entry, and reachability
   for every added node. Enforce catalog-declared port cardinality; reachable
   condition/element/loop controllers require one true and one false/exit branch.
5. Compute strongly connected components. A generated cycle is valid only when
   its component has exactly one catalog-declared loop controller, every back
   edge targets that controller, no edge enters the body except through the
   controller, and a false/exit path leaves the component. Limit 16 loop
   controllers, 100 nodes per component, and the existing 200-step runtime cap.
6. Implement all-or-nothing patch preconditions and canonical RFC 8785/SHA-256
   definition, execution, node, edge, and value hashes.
7. Keep layout/display projections separate from execution projections, but
   include every field currently read by the Runner until runtime behavior is
   changed and verified.
8. Add table tests for each failure class, deterministic finding order, hash
   stability, graph limits, and valid current templates.
9. Run `go test ./backend/internal/rpa/validator -count=1` and expect all cases
   to pass without touching SQLite or CDP.

Expose only these evaluation APIs:

```go
func ValidateDefinition(ctx ValidationContext, def rpa.WorkflowDefinition) (rpa.ValidationReport, error)
func ValidatePatch(ctx ValidationContext, base rpa.WorkflowDefinition, patch rpa.WorkflowPatch) (rpa.PatchEvaluation, error)
```

`PatchEvaluation` contains normalized clone, fixed ID map, hashes, operations,
and canonical shared report types. No shared/rpa function applies preconditions.

**Focused verification:**

```powershell
go test ./backend/internal/rpa/validator -run 'TestValidate(Definition|Patch|Branches|Loops|Limits)' -count=1
```

Expected: named tests execute and each invalid fixture returns its declared code.

**Task 3 execution units:**

| Unit | Exact file/function | Exact proof |
| --- | --- | --- |
| 3A | `limits.go`: byte/depth/node/edge/string guards | `TestValidateLimits` |
| 3B | `validator.go`: schema/catalog/config fields | `TestValidateCatalogFields` |
| 3C | `graph.go`: IDs/endpoints/entry/reachability | `TestValidateGraphReachability` |
| 3D | `graph.go`: port/branch cardinality | `TestValidateBranches` |
| 3E | `graph.go`: SCC/loop invariants | `TestValidateLoops` |
| 3F | `validator.go`: variables/reserved/AI eligibility | `TestValidateVariablesAndEligibility` |
| 3G | `validator.go`: preconditions/atomic clone/ID map | `TestValidatePatchAtomicity` |
| 3H | shared hashes in validator results | `TestValidatePatchHashes` |

Run each exact proof through `scripts/verify-go-tests.ps1`; one row is one
implementation/review unit.

## Task 4: Extract Workflow Types And The Runner Registry

**Files:** backend workflow/registry files, `app_rpa_designer.go`, and tests.

**Why:** the complete catalog must prove every advertised handler exists, while
the giant backend owner must not receive another registry.

**Change Necessity:** the current private workflow structs omit layout and the
Runner switch is not enumerable. Extracting both is the minimum conformance
boundary.

**Impact / Compatibility:** preserve function signatures and runtime behavior;
move code without changing node semantics.

**Steps:**

1. Add conversion adapters in `rpa_designer_workflow.go` between current App
   runtime values and canonical `shared/rpa` types. Move private duplicate
   structs only after callers use the adapter; do not create another canonical
   type owner.
2. Move `executeRpaDesignerNode` dispatch into an explicit registry file. Each
   entry maps catalog handler ID to the existing implementation; shared handlers
   remain explicit aliases.
3. Reject unknown handlers exactly as before at runtime.
4. Add exact-set tests across 59 catalog types, frontend handler IDs, and Go
   registry entries.
5. Add representative dispatch regression tests for ordinary, control-flow,
   shared-handler, prohibited-for-AI, and unknown types.
6. Run the focused backend commands, then `go test ./backend/... -count=1`.
7. Confirm `app_rpa_designer.go` is net smaller and contains no new catalog or
   validator owner.

**Focused verification:**

```powershell
go test ./backend -run 'TestRpaDesigner(RunnerCatalogConformance|WorkflowAdapter|DispatchCompatibility)' -count=1
```

Expected: 59 exact handlers and unchanged representative dispatch outputs.

**Task 4 execution units:**

| Unit | Exact file/change | Exact proof |
| --- | --- | --- |
| 4A | `rpa_designer_workflow.go`: node/edge adapters | `TestRpaDesignerWorkflowAdapter` |
| 4B | same adapter: definition/JSON round trip | `TestRpaDesignerDefinitionRoundTrip` |
| 4C | Runner registry structure and unknown handler | `TestRpaDesignerRunnerRegistry` |
| 4D | registry General handlers | `TestRunnerRegistryGeneral15` |
| 4E | registry Browser handlers | `TestRunnerRegistryBrowser15` |
| 4F | registry Web handlers | `TestRunnerRegistryWeb14` |
| 4G | registry Control/Data handlers | `TestRunnerRegistryControlAndData15` |
| 4H | shared-handler alias dispatch | `TestRunnerSharedHandlerAliases` |
| 4I | giant-file caller switch and exact-set conformance | `TestRpaDesignerRunnerCatalogConformance` |

Run each proof through `scripts/verify-go-tests.ps1`; move one handler group per
unit and keep the backend buildable after each row.

## Task 5: Extract Frontend Catalog Consumers

**Files:** frontend RPA modules, tests, and `RpaDesignerPage.tsx`.

**Why:** Designer editing and AI schema export must consume the same catalog
without moving React-specific views into the shared contract.

**Change Necessity:** keeping defaults/layouts/templates inline would preserve a
duplicate source of truth. The minimum path separates data from view mappings.

**Impact / Compatibility:** preserve labels, icons, editor controls, templates,
drag/drop types, import/export, and schema download.

**Steps:**

1. Move workflow TypeScript types and serialization/normalization helpers to
   `types.ts` and `workflowDefinition.ts`.
2. Build `nodeCatalog.ts` as a typed import of the canonical JSON and expose
   lookup/filter APIs; never mutate imported catalog objects.
3. Keep `nodeViewRegistry.ts` data-only: map node type to icon key and editor ID.
   Resolve icons in `nodeIcons.tsx`. Existing complex editor components may stay
   in the page during Plan 1; the registry cannot import them or create a cycle.
   Their later extraction is allowed only as separately named files <=600 lines
   with functions <=80 lines and is not required for Gate 1.
4. Implement `workflowTemplates.ts` as a consumer/instantiator of shared template
   blueprints, injecting fresh runtime IDs deterministically in tests.
5. Implement `nodeManifest.ts` as a projection of catalog plus templates. Remove
   `exportedAt` and generated IDs before semantic-equivalence comparison.
6. Run old and new manifest generation in tests and compare normalized nodes,
   fields, defaults, ports, state keys, and templates.
7. Switch Designer call sites to the extracted owners in small groups: types,
   defaults/layouts, view registry, templates, manifest download, then
   visibility.
8. After each group, run the focused frontend tests and production build.
9. Confirm `RpaDesignerPage.tsx` is net smaller and receives no new cohesive
   owner over 40 lines.

**Focused verification:**

```powershell
npm run test --prefix frontend -- --run src/modules/browser/rpa
npm run build --prefix frontend
```

Expected: catalog/view/template/manifest/editor tests run and both commands exit 0.

**Task 5 execution units:**

| Unit | Exact frontend owner/change | Exact proof |
| --- | --- | --- |
| 5A | `types.ts` and workflow JSON round trip | `workflowDefinition.test.ts` |
| 5B | `nodeCatalog.ts` immutable import/lookups | `nodeCatalog.test.ts` |
| 5C | data-only view registry/icons exact set | `nodeViewRegistry.test.ts` |
| 5D | shared template instantiation/fresh IDs | `workflowTemplates.test.ts` |
| 5E | manifest projection/equivalence | `nodeManifest.test.ts` |
| 5F | page type/serialization call-site switch | focused frontend RPA suite |
| 5G | page defaults/layout data switch | focused frontend RPA suite |
| 5H | page template/manifest/visibility switch | focused frontend RPA suite |

Run the named test after each row and `npm run build --prefix frontend` after
5F-5H. One row is one reviewable migration unit.

## Task 6: Retire Inline Ownership And Close Gate 1

**Files:** giant owners, skill references, Aegis checkpoint/evidence, and all
tests from this plan.

**Why:** shipping two catalogs would leave later plans unable to know which
contract is authoritative.

**Change Necessity:** removal is required only after equivalence evidence; no
runtime fallback is justified after the new owner passes.

**Impact / Compatibility:** keep alias adapters and the downloadable export
envelope, including `exportedAt` and runtime template IDs. Exclude dynamic fields
only from canonical hashing/equivalence; do not alter the external download
shape without consumer evidence.

**Steps:**

1. Delete inline defaults, layouts, template registry, and manifest generation
   only after their extracted consumers pass semantic-equivalence tests.
2. Keep import alias maps in a named compatibility module or clearly marked
   extracted section; do not let strict AI validation call them.
3. Update node/template skill references to point to shared catalog and the
   strict-validation completion checklist.
4. Run every plan verification command with fresh output.
5. Inspect `git diff --stat` and enforce the approved giant-file budgets.
6. Run architecture review across ownership, module boundaries, contracts,
   cascade growth, dependency direction, retirement, and entropy.
7. Stop before Plan 2 if any catalog type, template, default, selector path,
   runtime key, or Runner handler lacks evidence.

**Focused verification:** run all header commands plus:

```powershell
git diff --numstat -- frontend/src/modules/browser/pages/RpaDesignerPage.tsx backend/app_rpa_designer.go
```

Expected: all gates pass and both giant owners have negative net line delta.

**Task 6 execution units:**

| Unit | Exact retirement change | Exact proof |
| --- | --- | --- |
| 6A | freeze old/new normalized equivalence evidence | all catalog/template tests |
| 6B | delete inline defaults owner | frontend RPA suite/build |
| 6C | delete inline layout data owner | frontend RPA suite/build |
| 6D | delete inline template data owner | template/manifest suite/build |
| 6E | delete inline manifest owner; keep envelope projection | manifest/download compatibility test |
| 6F | update node/template source pointers | path/link scan |
| 6G | line budgets and seven-dimension review | full header verification |

Do not start a row until the prior row's proof passes; no dual-read fallback is
introduced between rows.

## Risks And Rollback

- Default type divergences may reveal existing saved/runtime mismatches. Resolve
  each against save/reopen/Runner evidence; do not add generic coercion.
- Nested custom editor fields may not be representable immediately. Mark them
  non-AI-writable rather than inventing partial semantics.
- Existing templates contain nondeterministic IDs. Normalize only test identity,
  not user-facing runtime IDs.
- Rollback before owner switch is file-local. After switch, revert catalog
  consumers and registry extraction together; do not retain a runtime dual-read
  fallback.

## Retirement

- Retire current inline manifest/default/layout ownership after equivalence.
- Keep Trace/Automa import aliases as proven compatibility carriers.
- Revisit those aliases only with persisted workflow evidence and a separately
  approved retirement decision.
- ADR signal: preserve catalog owner, generation direction, compatibility
  adapters, and conformance evidence for completion-time ADR backfill.

## Gate 1 Exit

- All verification commands pass.
- Catalog/frontend/Runner exact set is 59.
- Strict unknown-node rejection is proven independently from legacy adapters.
- Existing workflows and templates require no migration.
- Both giant owners are net smaller.
- No duplicate catalog or fallback ships.
- Architecture checkpoint decision is `continue`; otherwise stop before Plan 2.

When execution-time commit authority exists, create one scoped commit only after
each coherent task passes its focused verification. Otherwise leave task-owned
changes uncommitted and record status/evidence explicitly.
