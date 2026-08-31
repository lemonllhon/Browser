# AI RPA Gate 6 Release Evidence

Date: `2026-08-31`
Status: `local Gate 6 passed before final-review remediation; remediation rerun pending`

| Gate | Required evidence | Current status |
| --- | --- | --- |
| Repair scope and attempts | scope binding, all outcomes, two-round race, restart | passed before remediation; rerun pending |
| Resume authorization | safe/unsafe matrix, expiry/restart, checkpoint+permit race | passed before remediation; rerun pending |
| Session retention | migration, idempotency, retention, clear, tombstone retry | passed before remediation; rerun pending |
| Privacy and backup | DB/WAL/SHM, archive/import, logs/IPC/trace/screenshot canaries | passed before remediation; rerun pending |
| Deterministic quality | five families x ten, exact scoring, zero unsafe effects | passed before remediation; scorer remediated; rerun pending |
| Performance | context <=50KB, capture p95 <2s over >=30 samples | passed before remediation; rerun pending |
| Frontend | unit, production build, repair/session/settings viewports | passed before remediation; cancellation remediation rerun pending |
| Packaged hosts | Windows amd64, macOS arm64, Linux amd64 smoke | Windows evidence recorded before remediation; macOS/Linux remain blockers |
| Model quality | 50 paid runs, >=45 valid first, >=43 complete | needs paid-resource authorization |
| Real-site acceptance | selected credential-free manual evidence | needs traffic authorization |

## Implemented Evidence Producers

- Deterministic fixture server: `backend/cmd/rpa-assistant-fixture-server`.
- Benchmark runner: `backend/cmd/rpa-assistant-benchmark`.
- Deterministic measurements: fixture HTTP, grounding capture/redaction, mock
  `InferenceService`, strict patch validation, exact scorer math.
- Model-quality measurements: configured `InferenceService` returns native
  `WorkflowPatch`; local strict validation, production ElementRef resolution,
  and fixture effect coverage derive scores instead of model self-grading.
- Manifest: `qa/rpa-assistant/benchmark.v1.json`.
- Packaged helper: `backend/cmd/rpa-assistant-packaged-smoke`.
- Hidden app smoke mode: `--rpa-assistant-smoke --state-root <empty-temp>`.
- Playwright repair/release spec:
  `frontend/e2e/rpa-assistant-repair-release.spec.ts`.
- Publish workflow `ai-e2e` and host smoke jobs for Windows, macOS, and Linux.

Local Go, race, frontend, build, deterministic benchmark, viewport, and Windows
host receipts passed before final review. Final-review remediation then tightened
workflow compatibility, drain ordering, resume authority, checkpoint bounds,
repair reservation, denylist normalization, Runner effect scoring, typed errors,
and frontend cancellation. Per execution hold, no test/build/race receipt covers
those edits yet. Paid model-quality and macOS/Linux packaged evidence remain
release blockers; release-ready is not claimed.
