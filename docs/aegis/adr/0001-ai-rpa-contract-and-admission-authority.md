# ADR 0001: AI RPA Contract And Admission Authority

Date: `2026-08-31`
Status: `implementation candidate; remediation verification pending`

## Context

AI generation and repair must produce native RPA workflows without creating a
second workflow format, patch engine, selector authority, or execution path.
Model output is untrusted and may be structurally valid while violating graph,
grounding, repair-scope, or policy constraints.

## Decision

- The versioned Node Catalog remains the capability and repair-policy contract.
- The backend strict Validator remains the only patch evaluation authority.
- Plan 3 grounding resolves `ElementRef` assignments into native selector fields
  and runtime-safe `selectorBinding` records. Raw model selectors are never an
  apply path.
- Plan 5 `PatchAdmission` is the only preview and commit path for both generation
  and repair. Repair adds immutable scope bindings to that admission rather than
  adding a repair-specific patch engine.
- Frontend preview, ghost rendering, and history application consume backend
  admission results. They do not reinterpret patch operations.

## Alternatives

- Whole-definition model output was rejected because it overwrites unrelated
  work and weakens atomic conflict checks.
- A repair-specific patch/apply engine was rejected because it creates duplicate
  validation and commit owners.
- Frontend selector or graph validation was rejected as a trust boundary.

## Compatibility And Retirement

Manual editing, templates, recording, selector picking, and manual selector
repair remain available. No model JSON import, raw-selector fallback, permissive
unknown-node normalization, or repair apply bypass is retained.

## Evidence

Gates 1 and 5 verified catalog, Validator, grounding, and admission ownership.
Plan 6 local Gate 6 passed before final-review remediation. Workflow JSON v1
backup round-trip coverage now explicitly preserves runtime-safe
`selectorBinding` while rejecting persisted `ElementRef`; remediation rerun is
pending.
