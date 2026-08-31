# Implementation Evidence

## Plan 1 Task 1

- `npm run test`: passed, one test file and one smoke test.
- `npm run build`: passed; existing large-chunk warning remains for
  `RpaDesignerPage` at 705.78 kB.
- Dependency install: completed with pinned compatible major versions.
- npm audit signal: 11 findings reported (5 moderate, 5 high, 1 critical);
  no automatic audit fix was run because it can change dependency behavior.
- Production source behavior: unchanged.
- Commit: none; user did not request Git commits.

## Evidence Boundary

Task 1 proves only the frontend test harness and production build. It does not
prove any AI/RPA runtime behavior.

## RPA Designer Decomposition Prerequisite

- `RpaDesignerPage.tsx`: reduced from 28,181 to 822 lines and retains route,
  tab/modal, cross-domain handoff, and child composition responsibilities.
- Canonical hooks: definition history, run, recorder, workflow CRUD/version,
  and workflow transfer; old page implementations removed without fallback.
- Package pure helpers moved from `PackagesPanel.tsx` to `packageModel.ts`, so
  hooks/models no longer depend on a React component owner.
- Focused controller/model coverage added for run events/cancel/resume/history,
  recorder recovery/persistence/append/clear, workflow CRUD/version restore,
  simple and bundle transfer ordering/remapping, package serialization, and run
  export formats.
- Full frontend verification: 36 test files / 103 tests passed with one worker;
  post-review focused additions passed 10/10; production build passed.
- `git diff --check`: passed; existing large Designer chunk warning remains.
- Independent architecture review: no open decomposition findings; advisory
  verdict `continue to AI Plan 1 Task 2`.
- No real-browser full manual smoke was performed in this slice.

## Plan 1 Task 2

- Canonical assets: 59 catalog nodes, four logical-ref templates, eight Draft
  2020-12 schemas, bounded valid/invalid workflow fixtures, and five fixed QA
  task families.
- Catalog contract explicitly records version, aliases, effective defaults,
  declarative fields/visibility, ports and conditional cardinality, entry/loop
  roles, runtime/reserved keys, selector assignments, AI eligibility/risk, and
  repair paths.
- Go owner: embedded asset/schema loaders, immutable clone returns, schema
  compilation, canonical workflow/patch/validation types, nine discriminated
  operations, duplicate-key/depth/size parsing limits, RFC 8785 JCS, and SHA-256
  definition/execution/node/edge/value hashes.
- Hash safety covers non-finite/unsafe integers, exponent forms, invalid UTF-8,
  custom marshalers, cycles, aliasing, map keys, JSON tags, absent values, and
  layout-only versus semantic changes. Runner-read edge path fields remain in
  `executionHash`; edge identity and ignored definition metadata do not.
- Catalog hash:
  `b286baab8ce24976249012801b14c12f13be3535483d6d8afc7fb23957ce174c`.
- Exact Go verifier: all 15 Task 2 proofs passed; verifier positive/negative
  self-test passed; `go test ./shared/rpa -count=1` passed.
- Frontend conformance: shared alias loads assets and proves current manifest
  defaults/editor sections/ports/templates are semantically equivalent.
- Full frontend regression: 39 test files / 114 tests passed with one worker;
  production build passed with the existing large Designer chunk warning.
- `git diff --check`: passed.
- Task 2 does not wire strict validation into legacy save/import/run and does
  not change Runner execution behavior.

## Plan 1 Task 3

- Added `backend/internal/rpa/validator` focused owners for limits, catalog/config
  validation, graph/SCC validation, variable policy, grounding, JSON Pointer
  mutation, and atomic patch evaluation.
- Definition validation enforces shared schemas, dynamic limits, catalog node
  eligibility, field types/options/ranges/visibility, unique graph identity,
  entry/reachability, conditional port cardinality, loop structure, reserved
  variables, and deterministic findings/actions.
- Patch validation performs byte/depth/string/operation limits before schema,
  canonical-number admission, global client-ref preallocation, base node/edge/
  value preconditions, complete incident-edge checks, ordered clone application,
  required selector grounding, raw-selector prohibition, result graph limits,
  and final definition/execution hashes.
- Adversarial tests cover cross-kind/existing-ID ref collisions, operation-order
  conflicts, parent structured selector injection, ElementRef mismatch, array
  JSON Pointers and invalid escapes, nested input aliasing, nil variable maps,
  unsafe integers, schema bypass attempts, oversized strings, reserved nested
  and loop/insert-data outputs, and non-growing legacy graph limits.
- Exact verifier: 12 planned/adversarial validator tests passed.
- `go test ./backend/internal/rpa/validator -count=1`: passed.
- `go test ./shared/rpa -count=1`: passed.
- Frontend shared-contract conformance and production build: passed; existing
  large Designer chunk warning remains.
- Validator source/test files range from 90 to 720 lines; no file exceeds the
  800-line contract budget.
- Independent findings-first review iterated to `CONTINUE` with no remaining
  Critical, Important, or Minor finding.
- Validator remains unwired from legacy save/import/run paths in Task 3.

## Plan 1 Tasks 4-6

- Workflow adapters preserve node layout, complete edge fields, variables,
  settings, permissive legacy JSON parsing, and detached mutable state.
- Runner dispatch moved from giant switch to a lazy 59-entry registry; exact
  catalog type/handler conformance, four catalog groups, shared aliases,
  preprocessing, unknown handling, ordinary/control/prohibited dispatch, and
  full `backend/...` regression passed in focused Task 4 evidence.
- Shared catalog now distinguishes Designer creation defaults from typed legacy/
  Runner defaults; strict validator normalizes AI add-node operations with typed
  defaults while frontend preserves existing saved-node JSON types.
- Frontend catalog, workflow types, view registry/icons, template instantiator,
  manifest envelope, and editor layouts consume shared assets. Ecommerce wizard
  applies logical-ref overrides to canonical blueprint; metadata is single-owned.
- Frozen baseline parity hashes cover UI catalog semantics, normalized template
  semantics, exact node order, runtime/control-flow/ports, and manifest envelope.
- Catalog closure tests require every creation/legacy/template/binding root to
  have a field contract; all four trusted built-in templates pass strict
  definition/graph validation.
- Strict patch validation allows untouched manual AI-ineligible nodes but rejects
  operations that modify them; real compatibility alias `go-forward` remains
  rejected by strict validation and confined to frontend import compatibility.
- `ExecutionHash` excludes current template/import-only workflow settings; design
  now records this Runner-evidence boundary and future update trigger.
- Giant owners: `RpaDesignerPage.tsx` 28,181 -> 822 lines;
  `app_rpa_designer.go` 26,636 -> 26,452 lines.
- Canvas controller: 799 -> 409 lines after extracting four focused hooks;
  all canvas focused tests/build pass.
- Gate 1 security closure rejects picker-owned coordinate metadata, requires
  grounding for every Runner-read list/detail/dynamic selector path, preserves
  unchanged legacy validation findings, rejects ambiguous duplicate-ID targets,
  and bounds validation reports.
- Catalog-driven event-click port activation and Automa aliases have no parallel
  frontend owner.
- Final verification: frontend 44 files / 126 tests passed; production build
  passed with the existing Designer chunk warning; `go test ./... -count=1`
  and `git diff --check` passed.
- Chrome headless route smoke rendered the Designer shell at 1440x1000; static
  preview remained in backend-loading state because Wails IPC is unavailable.
- Final Gate 1 findings-first review verdict: `CONTINUE`, no issue.

## Plan 2 Task 1

- `backend/internal/backup` owns normalized `data/local-private/**` exclusion for
  app-relative, archive, canonical source, traversal, case, Win32 alias, and
  symlink-resolved paths.
- Manual and cloud export skip private sources before open; import rejects private
  archive entries before path creation and denies every canonical copy target.
- Restore reset recursively preserves private state; explicit initialization
  removes it and now returns cleanup failures instead of reporting false success.
- DB/WAL/SHM, prompt, provider, key, page-context, private-selector, native-
  selector, source-remap, destination-remap, and staging-symlink canaries pass.
- Exact five-test verifier and `go test ./backend/... -count=1` passed.

## Plan 2 Gate 2

- Added bounded same-origin provider discovery, private-HTTP DNS rebinding
  defense, normalized Responses/Chat SSE adapters, and explicit protocol tests.
- Added OS SecretStore with memory-only fallback, private SQLite metadata,
  transactional key lifecycle, credential leases, typed IPC, lifecycle
  maintenance, and isolated AI settings UI.
- Secrets/references remain backend-only; backups, profile deletion, snapshots,
  initialization, transport buffers, and configured path aliases enforce private
  boundaries.
- Unified verification passed: `go test ./... -count=1`, assistant race tests,
  `go vet ./backend/...`, frontend 47 files / 152 tests, production build,
  Windows OS SecretStore conformance, exact IPC/backup tests, and diff check.
- Final narrow review of all prior Gate 2 blockers returned `CONTINUE`.

## Plan 3 Gate 3

- Added transient snapshots and one-use ElementRef/user-pick identities,
  semantic CDP collection, recursive privacy policy, deterministic 50KB context,
  signature/matching v1, and atomic catalog-driven assignments.
- Persisted `selectorBindings` contain native selector provenance only; snapshots,
  ElementRefs, raw text, values, rectangles, and page context remain transient.
- Manual picker new writes route through backend resolution; legacy selector reads
  remain compatible. Navigation/target/session generation changes fail stale.
- Catalog hash after required grounding-contract rewind:
  `149cd0c9bd5c7112a7ec798a11cdb5186e3b25be87b66844b6181320ab64dc84`.
- Unified verification passed: `go test ./...`, grounding race, tagged CDP
  fixture/p95 tests, frontend 48 files / 165 tests, production build, vet,
  exact IPC/legacy/backup tests, and diff check. Final review: `CONTINUE`.

## Plan 4 Gate 4

- Added trusted run origins, frozen reachable/dependency projections, canonical
  effect risk, binding preflight, bounded one-use permits, exact target/hash/
  context binding, and centralized run orchestration.
- Added typed trial IPC and interactive high-risk approval UI with outer and
  inner single-flight guards and best-effort permit revocation.
- Unified verification passed: `go test ./...`, authorization race count 20,
  frontend 51 files / 182 tests, production build, vet, exact permit/IPC/
  origin/no-side-effect tests, and diff check. Final review: `CONTINUE`.

## Plan 5 Gate 5

- Added task interpretation/clarification, bounded retrieval, grounded
  multimodal generation, strict correction/admission, memory-only commit and
  recovery, typed streaming IPC, and Designer assistant UI/ghost diff.
- Context/screenshot policy, snapshot identity/freshness, risk/apply eligibility,
  cancellation/admission atomicity, CAS apply, and route/session epochs fail
  closed.
- Unified verification passed: `go test ./...`, admission/orchestrator race,
  frontend 55 files / 205 tests, production build, Chromium E2E 13/13, vet,
  exact generation/commit tests, and diff check. Final review: `CONTINUE`.

## Plan 6 Implementation Inventory

- Added backend-issued immutable repair scope, deterministic failure categories,
  two-attempt durable chains, provider outcomes, admission dispositions, and
  strict scope/commit rebinding.
- Added redacted bounded assistant sessions/events, startup/24-hour retention,
  secure clear, WAL truncation, cleanup tombstones, retry, and confirmed
  downgrade purge.
- Added memory-only pre-node checkpoints, resume-safe classification, preflight
  binding, and checkpoint/permit authorization coordinator before side effects.
- Repair invokes existing `InferenceService`, Plan 3 grounding, strict Validator,
  risk policy, and Plan 5 admission/commit. No repair patch engine, Runner,
  selector matcher, provider fallback, automatic apply, or automatic run exists.
- Added repair/session/settings UI while preserving manual selector repair and
  wiring-only giant owners.
- Added five-family fixture server/mock provider, exact benchmark scoring,
  packaged smoke mode/helper, Playwright release surfaces, and publish gates.
- Added planned Go/frontend/IPC/Playwright tests and privacy/archive/performance/
  package evidence producers.
- Closed static boundary gaps before Gate 6: no message/selector heuristic can
  classify repair eligibility; native workflow selectors are omitted from repair
  prompts; new nodes receive catalog repair-path allowlists; current page,
  dependency, profile, target, state, and risk bindings are rechecked before
  checkpoint consumption; permit consumption occurs inside the checkpoint commit.
- Retention disable now requires a confirmed successful secure session purge.
  Pending erasure tombstones retry before startup succeeds, and clear success
  follows final WAL truncation. Session expiry remains anchored to session
  creation time and configured retention.
- Deterministic benchmark rows now come from fixture HTTP surfaces, Plan 3
  grounding capture, mock `InferenceService`, and strict `WorkflowPatch`
  validation. Model-quality transport also uses configured `InferenceService`;
  model output is a native patch, while Validator, production grounding, and
  fixture effect scoring derive results locally. Evidence stores only typed
  counters/codes and measured bounds.
- Verification evidence: `gofmt` completed successfully on Plan 6 Go owners and
  touched wiring. Per user instruction, no test, build, vet, review, diff check,
  commit, stage, remote workflow, paid call, package, signing, traffic, or publish
  operation ran. Compile/runtime status remains unknown until unified Gate 6.

## Final Review Remediation

- Local Gate 6 passed before remediation; that evidence does not cover current
  edits.
- Publish gates now require `go test ./...`, authorization plus assistant race
  suites, and target-OS SecretStore conformance before packaging.
- Workflow JSON v1 backup/export-import coverage preserves `selectorBinding` and
  proves `ElementRef` absent.
- Generation drains before maintenance/downgrade secret purge. Repair preparation
  completes before attempt reservation; checkpoints are canonically bounded and
  bind exact live page state plus committed post-repair execution authority.
- Benchmark config hash uses effective redacted model/provider overrides, while
  completion, grounding, and unsafe effects derive from observed Runner effects.
- Current remediation has formatting-only evidence. Paid model-quality and
  macOS/Linux packaged runs remain blockers.
