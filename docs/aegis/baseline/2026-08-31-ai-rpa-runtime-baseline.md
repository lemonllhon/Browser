# AI RPA Runtime Baseline

Date: `2026-08-31`
Status: `Plans 1-5 runtime-ready; Plan 6 local gate passed before remediation; rerun pending`

## Verified Runtime Boundary

- Node Catalog and strict Validator are canonical contract/admission owners.
- Provider discovery/inference, OS secret storage, and private metadata storage
  are backend-owned.
- Page context is bounded/redacted; `ElementRef` is transient and
  `selectorBinding` is persisted runtime-safe provenance.
- Interactive runs use backend preflight, risk classification, one-use permits,
  and the existing Runner.
- Generation uses one memory-only admission/commit path and explicit frontend
  application with no auto-save or auto-run.

These surfaces have Gates 1-5 evidence in the implementation work record.

## Plan 6 Implemented Boundary

- Backend-issued immutable repair scopes bind failure chain, workflow/execution,
  catalog, evidence, failed run/step/node, expiry, paths, operations, and graph
  attachment boundaries.
- Private schema version 3 adds bounded redacted sessions/events, durable
  failure chains and attempts, and cleanup tombstones.
- Exact checkpoints are memory-only. Repair resume uses a one-use coordinator
  with normal risk permits and no compact fallback.
- Repair generation reserves one of two rounds immediately before existing
  `InferenceService`, permits one same-protocol schema correction, then reuses
  grounding, strict Validator, risk, Plan 5 admission, and commit.
- UI keeps manual repair separate, shows read-only scope/attempts/evidence, and
  requires explicit apply plus full-rerun or eligible resume choice.
- Five-family deterministic fixtures, grounding/mock-inference/strict-validation
  benchmark scorer, packaged smoke helper, and Windows/macOS/Linux workflow
  gates are present.
- Final-review remediation binds resume to committed repair execution authority,
  captures bounded canonical checkpoints against exact live pre-node page state,
  prepares repair requests before attempt reservation, and derives benchmark
  results from observed Runner effects.

Local Gate 6 commands passed before final-review remediation. Those receipts do
not verify the remediation edits; current Plan 6 state remains needs-verification.

## Privacy And Observability

Persisted observability is allowlisted and bounded to redacted text, task/patch/
report summaries, provider/model/protocol/usage, hashes, run links, typed errors,
scope/attempt state, and timestamps. It excludes secrets, raw page payloads,
screenshots, form values, complete logs, and exact checkpoint payloads.

## Release Status

- Feature-complete: `pre-remediation local gate passed; remediation rerun pending`.
- Release-ready: `no`.
- External model-quality M3: `not authorized; not run`.
- Cross-platform packaged M3: `Windows evidence recorded; macOS/Linux blockers`.
- Real-site acceptance: `not authorized; not run`.
