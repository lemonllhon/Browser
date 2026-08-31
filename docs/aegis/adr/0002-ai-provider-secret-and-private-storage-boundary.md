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
