# AI RPA Assistant Planning Intent

Date: `2026-08-29`
Status: `active planning`

## Requested Outcome

Convert the approved AI-assisted RPA design into six sequential, independently
verifiable implementation plans that an engineer can execute without relying on
conversation history.

## Scope

- Plan exact source owners, contracts, compatibility boundaries, tasks,
  verification commands, review gates, retirement triggers, and rollback
  surfaces for M0-M3.
- Preserve the approved order: catalog/validator, provider/private storage,
  page grounding, trial permits, generation/application, then repair/release.
- Update the Aegis index and planning evidence.

## Non-goals

- No feature source code, schema implementation, database migration, dependency
  installation, test execution, commit, or release action.
- No expansion to autonomous browser agents, platform billing, multiple provider
  profiles, or model-generated JavaScript.

## BaselineReadSetHint

- `docs/aegis/BASELINE-GOVERNANCE.md`.
- `docs/aegis/baseline/2026-08-29-initial-baseline.md`.
- `docs/aegis/specs/2026-08-29-ai-rpa-assistant-design.md`.
- Current Designer frontend, Runner backend, RPA persistence, backup, settings,
  and binary IPC owners cited by the approved spec.

## BaselineUsageDraft

- Required baseline refs: governance, initial dual baseline, approved design.
- Acknowledged before plan refs: all required refs.
- Cited in plans: required in every plan header.
- Missing refs: none blocking; exact implementation files are being mapped.
- Decision: continue.

## ImpactStatementDraft

- Affected planning surfaces: six plan documents, Aegis index, and planning work
  records.
- Future implementation layers: frontend, backend, shared contracts, IPC,
  local-private persistence, OS credentials, backup policy, and verification.
- Preserved invariants: Runner-only execution, user-controlled apply/run,
  existing workflow compatibility, no secret/plaintext fallback, and wiring-only
  growth in oversized owners.
- Primary planning risks: vague cross-language contracts, unsafe plan ordering,
  untracked backup exposure, and tasks that silently grow giant files.

## Execution Readiness View

- Intent Lock: produce the approved six-plan set, not feature code.
- Scope Fence: planning documents and planning evidence only.
- Baseline Lock: approved design and initial dual baseline.
- Approved Behavior: constrained WorkflowPatch, grounded elements, backend
  validation/commit, one-use trial permits, and bounded repair.
- Owner / Contract Constraints: one complete node catalog, backend admission and
  risk owners, provider calls in Go, existing Runner as sole executor.
- Compatibility Boundary: existing workflows and scheduled/task execution remain
  compatible; interactive high-risk Designer runs gain a permit gate.
- Retirement Boundary: inline schema owner retires only after equivalence and
  Runner conformance; no fallback owner is introduced.
- Task Batches: six gated plans in approved order.
- Test Obligations: exact focused commands, production build, cross-language
  contract tests, backup canaries, UI viewport evidence, and release benchmark.
- Review Gates: verification and architecture review after each plan.
- Drift / Rewind Rules: return to the approved spec if a plan adds a new owner,
  direct model execution, plaintext secret fallback, or workflow migration.
- Evidence Required Before Completion: six indexed plans, placeholder-free
  self-review, workspace status, and diff checks.
- Advisory Boundary: method-pack execution guidance only; not completion
  authority.
