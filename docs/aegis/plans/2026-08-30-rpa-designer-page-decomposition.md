# RPA Designer Page Decomposition Plan

## Goal

Reduce `RpaDesignerPage.tsx` from 28,181 lines to a route-level coordinator by
moving cohesive behavior into focused modules without changing observable RPA
Designer behavior, workflow JSON, IPC, persistence, or Runner semantics. Resume
the AI six-plan implementation only after this refactor passes its gate.

## Architecture

`RpaDesignerPage.tsx` retains route resolution, active tab/modal state,
cross-domain handoffs, and child composition. New owners live under
`frontend/src/modules/browser/components/rpa-designer/` with one-way dependency
direction: `model -> feature models/hooks -> components -> page`.

## Tech Stack

- React 18, TypeScript 5.3, Vite 5.
- Existing Vitest/jsdom/Testing Library harness.
- Existing backend IPC clients and workflow contracts unchanged.

## Baseline / Authority Refs

- `docs/aegis/specs/2026-08-29-ai-rpa-assistant-design.md` complexity boundary.
- `docs/aegis/plans/2026-08-29-ai-rpa-assistant-01-catalog-validator.md`.
- Implementation TaskStartSnapshot in
  `docs/aegis/work/2026-08-29-ai-rpa-assistant-implementation/10-intent.md`.
- Committed source baseline at HEAD `1f8a02221828d2d240b7f390a412c2279516ddbd`.

## Compatibility Boundary

- Preserve all current workflow parsing/stringifying, aliases, defaults,
  templates, recorder conversion, selector write-back, import/export, history,
  run, package, plan, storage, settings, and log behavior.
- No workflow schema, IPC, backend, database, or runtime behavior change.
- Existing old-read compatibility stays intact; canonical writers remain
  unchanged.
- User-owned `BrowserProfileActions.tsx` is out of scope.

## TDD Route

- Mode: off.
- Decision: skipped.
- Strict authority: not applicable.
- Test posture: characterization tests plus focused post-extraction regression
  and production build after every batch.
- Verification: `npm run test` and `npm run build` after each batch; final line,
  lingering-reference, and route smoke checks.

## Change Necessity

- User-visible need: maintainable RPA Designer development without regressions.
- No-change option: keep a 28K-line page.
- Why insufficient: mixed owners make every AI/RPA edit high-risk and block the
  approved complexity budget.
- Minimum boundary: move existing declarations without redesigning behavior.
- Decision: code-change.

## Complexity Budget

- Baseline page: 28,181 lines.
- Final page target: <=2,000 lines.
- New maintained file hard limit: 800 lines.
- Split trigger: >650 lines when React state, backend I/O, and compatibility
  normalization coexist.
- No new cohesive function >80 lines unless it is an unchanged mechanical move
  with a follow-up split in the same batch.
- Every batch must reduce the page line count and leave no duplicate owner.

## Anti-Entropy Declaration

- Deletion Class: code-retirement.
- Old Path/Object: moved inline declarations in `RpaDesignerPage.tsx`.
- New Canonical Owner: focused files under `components/rpa-designer/`.
- Expected Preserved Behavior: all existing Designer UI and serialized/runtime
  behavior.
- Expected Retired Behavior: none; only old declaration locations retire.
- External Boundary Touched: no.
- Source-of-Truth Data Risk: none.
- User Confirmation Required: no; the user explicitly requested this internal
  refactor.

## Retirement Decision

- Path: delete-first.
- Why: internal code ownership only, with committed baseline and build/tests.
- Non-edits: backend, DB, workflow schema, persisted data, external APIs.

## Module Map

- `model/`: workflow/canvas/editor types, config values, workflow definition,
  node editor schema, catalog, templates, manifest, validation, recorder/import
  compatibility.
- `workflow/`: workflow shell/list/template modals and transfer/import services.
- `canvas/`: controller, graph, block library, minimap, node/edge dialogs.
- `editor/`: generic field dispatcher, primitives, collections, conditions,
  dynamic capture, data/export editors.
- `packages/`, `plans/`, `storage/`, `logs/`, `settings/`: domain panels and pure
  models.
- `selector/`: session hook, adapters, write-back/models, grouped panels.
- `hooks/`: definition history, run controller, recorder controller, workflow
  transfer coordinator.
- `ui/`: shared Designer-only metric/empty/info primitives.

## Batch 0: Characterization And Leaf Contracts

1. Add tests for workflow definition round trip, template/manifest counts,
   visibility schemas, run-event merging, and key compatibility readers.
2. Extract pure types and generic unknown/config conversion helpers.
3. Verify test/build and delete old declarations immediately.

## Batch 1: Catalog, Templates, Manifest, And Validation

1. Move editor schema/options/visibility helpers.
2. Move defaults, aliases, pure node metadata, and icon/view mapping separately.
3. Move template builders, manifest projection, and ecommerce validation.
4. Update the contract exporter to import `nodeManifest` directly.
5. Verify semantic catalog/template output and remove page re-export.

## Batch 2: Workflow Transfer And Definition Models

1. Move workflow/bundle export, import, Automa compatibility, and reference
   remapping into pure services.
2. Move recorder conversion/persistence helpers.
3. Add round-trip/invalid-input tests and verify build.

## Batch 3: Editors

1. Extract editor primitives and pure field models.
2. Extract collection, export, condition, dynamic-capture, data/detail editors.
3. Extract generic ConfigFields dispatcher last.
4. Extract node/edge modals and trigger/email editor owners.

## Batch 4: Canvas And Workflow UI

1. Extract minimap/graph/block library leaf views.
2. Extract canvas controller while preserving pointer/selection/history refs.
3. Leave DesignerCanvas as composition <=300 lines.
4. Extract workflow list, detail, transfer, template, recorder, and version UI.

## Batch 5: Packages, Plans, Storage, Logs, And Settings

1. Extract pure models before React panels.
2. Move each panel and modal as a cohesive owner.
3. Preserve settings/email/storage compatibility aliases and load/save order.

## Batch 6: Element Selector

1. Extract selector value/list/form/condition/candidate/write-back models.
2. Extract grouped leaf panels below 650 lines.
3. Extract session and list-capture hooks.
4. Move ElementSelectorPanel shell last and preserve repair/wizard handoffs.

## Batch 7: Page Hooks And Final Orchestration

1. Extract definition-history, run, recorder, and transfer hooks.
2. Keep route/tab/modal/cross-domain refresh composition in the page.
3. Remove all lingering moved declarations and page imports from lower layers.

## Verification Plan

- Main-path check: focused tests and production build after every batch.
- Lingering-reference check: moved symbol has one definition and no lower module
  imports the page.
- Negative check: old inline declarations no longer exist.
- Boundary check: no backend/schema/IPC/persistence diff.
- Final checks: page <=2,000 lines; every new file <=800; full frontend tests and
  build pass; route-level manual smoke covers drag, edit, connect, templates,
  import/export, logs, storage, plans, packages, recorder, and selector repair.

## Gate Exit

- `RpaDesignerPage.tsx` <=2,000 lines.
- No new file exceeds 800 lines.
- All moved symbols have one canonical owner and no fallback copy.
- Full frontend tests/build pass.
- Existing serialized templates/manifest remain semantically equal.
- Architecture review is `continue`; then resume AI Plan 1 Task 2.

No Git commit is performed unless explicitly requested.
