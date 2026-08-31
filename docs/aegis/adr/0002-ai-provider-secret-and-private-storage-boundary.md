# ADR 0002: AI Provider Secret And Private Storage Boundary

Date: `2026-08-31`
Status: `implementation candidate; remediation verification pending`

## Context

Provider settings, assistant audit, and bounded repair counters must survive
restart without entering workflow files, the application database, logs, or
backup archives. Provider keys require a stronger boundary than existing local
RPA credential storage.

## Decision

- Provider keys remain in the operating-system credential store or explicit
  memory-only mode. The frontend never receives stored key bytes or references.
- Provider metadata, redacted assistant sessions, failure chains, attempts, and
  cleanup tombstones live in `data/local-private/rpa-assistant.db`.
- `data/local-private/**`, including DB/WAL/SHM files, is denied by every backup,
  restore, import, and cloud path. Native workflow selectors and runtime-safe
  `selectorBinding` records remain normal workflow backup data.
- Session records use allowlisted bounded fields. Raw page context, screenshots,
  form values, full logs, credentials, and exact checkpoints are prohibited at
  repository boundaries.
- Session clear, retention disable, and downgrade purge use secure delete,
  vacuum, final WAL truncation, confirmation-bound settings changes, startup
  tombstone retry, and typed incomplete-erasure results.

## Alternatives

- Application database storage was rejected because backup and product-data
  ownership would become ambiguous.
- Plaintext key storage and host-derived encryption were rejected.
- Clearing repair counters with conversation history was rejected because it
  would reset the two-attempt safety boundary.

## Compatibility And Retirement

RPA run history remains execution evidence authority. Clearing assistant history
does not clear provider settings, RPA history, or unexpired repair counters.
Installing a binary predating private backup denial is blocked until confirmed
downgrade purge succeeds.

## Evidence

Gate 2 verified secret/private-store and backup-deny foundations. Plan 6 local
gates passed before final remediation. Maintenance now drains generation after
provider revocation before secret purge, and private-key denial normalizes case,
snake case, and kebab case. Remediation rerun and macOS/Linux packaged evidence
remain pending.

## Amendment - 2026-09-01 - Extend the local-private Assistant boundary with encrypted cross-restart conversation messages and image attachments, a dedicated attachment-store/v1 OS credential key, immutable workflow/session ownership, retention-aware ciphertext tombstones, and fail-closed future-schema handling.

- Status: amended

### Source Evidence

- Plan 7 implementation plus full Go, vet, race, 221 Vitest, 18 Playwright, Windows package, packaged smoke, and independent security review remediation.
### Change Summary

Extend the local-private Assistant boundary with encrypted cross-restart conversation messages and image attachments, a dedicated attachment-store/v1 OS credential key, immutable workflow/session ownership, retention-aware ciphertext tombstones, and fail-closed future-schema handling.

### Compatibility Boundary

Existing workflows, provider secrets, Runner, admissions, and pre-v4 sessions remain compatible; local-private data stays excluded from every backup path.

### Retirement Impact

Singular Provider image ownership is retired. Screenshot-only IPC/type names remain stateless adapters for one compatibility release and retire after no old frontend consumers remain.

### Baseline Sync

- Needed: needed
- Target: docs/aegis/baseline/2026-09-01-ai-rpa-multimodal-runtime-baseline.md
- Action: create snapshot
- Reason: Verified runtime now includes durable encrypted multimodal conversation ownership and generalized request-scoped image authorization.

### Evidence References

- docs/aegis/work/2026-09-01-ai-rpa-multimodal-conversation/90-evidence.md
### Boundary

This amendment is an advisory Aegis Method Pack record. It does not grant completion authority or replace project-authoritative architecture sources.
