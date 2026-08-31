# Trace Browser Initial Baseline

Date: `2026-08-29`
Status: `initial dual-baseline snapshot`

## 1. Purpose

This snapshot records the current product and runtime boundaries before the
AI-assisted RPA workflow capability is implemented. Later work should use it to
distinguish an approved target-state change from accidental implementation
drift.

## 2. Workspace Structure

- `frontend/`: React 18, TypeScript, Vite, Zustand, React Router, Tailwind, and
  Lucide desktop WebView frontend.
- `backend/`: Go application services, Wails integration, binary IPC handlers,
  browser/CDP control, persistence, and native RPA execution.
- `backend/internal/rpa/`: RPA workflow, task, run, scheduler, and SQLite domain
  models.
- `backend/internal/transport/protoipc/`: handwritten binary Protobuf wire
  contracts.
- `docs/`: current feature overviews and feature-specific implementation plans.
- `skills/trace-rpa-*`: local RPA node and template development contracts.
- `sync-server/`: separate cloud sync and account service, not an AI or RPA
  execution owner.

## 3. Current Authority Surfaces

- `docs/trace-browser-feature-overview.md` is the strongest current product
  capability overview.
- `docs/rpa-plugin-capability-upgrade-taobao-sku-capture.md` records the existing
  machine-readable node schema and the constraint that future AI generation
  should use schemas and templates rather than uncontrolled scripts.
- `docs/rpa-element-selector-node-adaptation-plan.md` keeps element selection and
  execution inside Designer and the Go/CDP Runner.
- `skills/trace-rpa-node-development/references/node-contract.md` defines the
  end-to-end surfaces required for an RPA node.
- The root `README.md`, frontend package version, and older changelog are not
  sufficient release or architecture authorities.
- Before this snapshot there was no project baseline, ADR index, durable design
  spec directory, checked-in workflow JSON Schema, AI policy, or canonical IPC
  source definition.

## 4. Product / Requirement Baseline

### 4.1 Current Truth

- Trace Browser is a local-first Wails desktop workspace for isolated browser
  profiles, fingerprints, proxies, extensions, backup/sync, external CDP, and
  native browser RPA.
- The RPA Designer supports editable DAG workflows, 59 node types, templates,
  packages, versions, plans, storage, logs, element picking, recording,
  pause/resume, run-from-node, and scheduled execution.
- Users currently build workflows manually, from recordings, from element
  selection, or from structured templates and wizards.
- AI conversation, AI workflow generation, provider settings, and AI repair are
  not implemented.
- The approved target intent is recorded in
  `docs/aegis/specs/2026-08-29-ai-rpa-assistant-design.md`.

### 4.2 Non-negotiables

1. Existing non-AI workflow creation, editing, import/export, and execution must
   continue to work.
2. AI-generated content remains editable and does not bypass the existing
   workflow lifecycle.
3. A user explicitly applies generated changes and explicitly starts a trial
   run.
4. Page and account data remain local unless the applicable data policy and
   user authorization permit a redacted outbound context.

### 4.3 Product Non-goals

- A marketing landing page or separate AI chat product.
- Platform-provided model billing in the first release.
- Fully autonomous multi-page execution in the first release.
- Replacing manual RPA editing, recording, or element picking.

## 5. Architecture / Runtime Boundary Baseline

### 5.1 Current Truth

- `frontend/src/modules/browser/pages/RpaDesignerPage.tsx` currently owns the
  workflow type definitions, node defaults, block library, editor layouts,
  templates, node schema export, canvas, and most Designer panels.
- `backend/app_rpa_designer.go` currently owns CDP Designer sessions, recording,
  execution, storage, settings, logs, selector repair, and node dispatch.
- Workflow definitions are JSON DAGs with `schemaVersion`, nodes, edges,
  variables, and settings.
- The machine-readable node manifest is generated in the frontend from current
  block definitions. It is not yet a checked-in versioned cross-runtime
  contract.
- The Go/CDP Runner is the only native RPA execution owner.
- SQLite owns workflows, tasks, runs, Designer storage/settings/packages/plans,
  workflow versions, and scheduler state.
- Frontend and backend binary IPC contracts are handwritten separately.

### 5.2 Architecture Non-negotiables

1. The Go/CDP Runner remains the only browser action executor.
2. AI generation must be constrained by the supported node catalog and workflow
   contract.
3. Backend validation is required before an AI patch becomes eligible for user
   application.
4. There must be one canonical capability manifest, with generated or checked
   consumers verified for conformance.
5. AI provider calls originate in Go, not in the WebView.
6. Existing workflow schema compatibility is preserved unless a separately
   approved migration changes it.

### 5.3 Architecture Non-goals

- A second browser action runtime controlled directly by a model.
- A general-purpose AI platform before another verified consumer exists.
- Adding AI responsibilities directly to the existing oversized Designer files.
- Treating frontend-supplied schema data as a trusted backend authority.

## 6. Ownership / Contract Snapshot

| Surface | Current owner |
| --- | --- |
| Workflow CRUD and task persistence | `backend/internal/rpa` and App adapters |
| Designer frontend state and node catalog | `RpaDesignerPage.tsx` |
| Designer execution and CDP actions | `backend/app_rpa_designer.go` |
| Element capture and selector repair | Designer frontend plus Go/CDP session |
| RPA binary IPC | `wire_rpa_designer.go` and `rpaDesigner.ts` |
| Provider configuration | no current owner |
| AI orchestration and validation | no current owner |
| AI conversation/audit persistence | no current owner |

## 7. Current State And Risks

- `RpaDesignerPage.tsx` and `app_rpa_designer.go` are both over 26,000 lines and
  have multiple reasons to change.
- Unknown frontend node types can currently be normalized to `new-tab`; this is
  unsafe for AI input and must not be used as AI compatibility behavior.
- Backend workflow parsing performs only minimal JSON normalization and is not a
  complete graph/schema validator.
- Existing local RPA credential encryption derives a key from machine-visible
  values. It must not become the persistence mechanism for AI API keys.
- No frontend test command currently exists. Real external-site RPA acceptance
  is incomplete and cannot be the only repeatable verification baseline.

## 8. Alignment Use

- Read the Product / Requirement Baseline before changing AI user flows,
  approvals, data policy, risk classes, provider behavior, or acceptance goals.
- Read the Architecture / Runtime Boundary Baseline before changing schema
  ownership, validation, IPC, provider calls, CDP collection, execution, or
  persistence.
- Report `scope: both` when a change alters what AI may do and where that
  authority is enforced.

## 9. Compatibility Boundary

- Existing saved workflows remain loadable and executable.
- Existing manual and template-based Designer paths remain available without AI
  configuration.
- Existing Runner semantics and reserved runtime keys remain unchanged.
- AI provider credentials, assistant conversations, page snapshots, and audit
  metadata are excluded from workflow exports and cloud backups. Native selector
  fields and runtime-safe selector binding metadata remain part of a saved
  workflow and follow the existing workflow export/backup policy.
