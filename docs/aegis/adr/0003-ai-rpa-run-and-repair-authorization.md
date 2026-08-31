# ADR 0003: AI RPA Run And Repair Authorization

Date: `2026-08-31`
Status: `implementation candidate; remediation verification pending`

## Context

Applying a patch must not execute it. High-risk actions need one-use permits,
and resuming a repaired failed node needs stronger state identity than the
existing compact pause context.

## Decision

- The existing Go/CDP Runner remains the only browser action executor.
- Interactive preflight freezes execution, dependencies, target, grounding, and
  risk into `RunStartSnapshot`; high-risk actions require a matching one-use
  `TrialPermit`.
- Before each executed node, the Runner adapter captures an exact bounded
  memory-only checkpoint. Terminal failure retains it for at most 24 hours.
- Repair resume is offered only for catalog-declared selector, wait, or other
  non-output/non-control-flow paths with matching predecessor, dependency,
  profile, target, page-binding, and risk projections.
- Preflight validates but does not consume repair checkpoint authority. At run
  start, one coordinator claims the checkpoint, rechecks page/dependency/target/
  risk identity, and consumes checkpoint plus any required permit as one locked
  transition before browser/profile side effects.
- Failed-node resume requires a resume-safe committed repair binding and exact
  admission/post-repair execution hash. Checkpoint capture enforces canonical
  byte/depth/item bounds and compares exact live pre-node page signature with a
  refreshed post-repair signature.
- Full rerun is always the default. Applying repair never starts a run.

## Alternatives

- Persisted exact checkpoints were rejected because they retain variables and
  page-dependent state beyond the run lifecycle.
- Compact resume fallback was rejected because it cannot prove dependency or
  target identity after a patch.
- Automatic post-repair execution was rejected because it bypasses user and
  risk authorization.

## Compatibility And Retirement

Normal pause/resume and manual repair remain. Restart preserves failure-chain
counts but invalidates exact repair resume. Checkpoints revoke on run success,
cancellation, profile/target close, expiry, or shutdown.

## Evidence

Gate 4 verified preflight and permit authority. Local Gate 6 passed before final
remediation; authorization/assistant race rerun and macOS/Linux packaged evidence
remain pending.
