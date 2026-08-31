# AI RPA Run Readiness Regression

## TaskIntent

- Requested outcome: restore a safe, understandable path for Designer trial runs and make Assistant Generate failures visible.
- Scope: explicit target-page connection, disconnected-target preflight guidance, and local Assistant pre-submission failure state.
- Non-goals: model-to-Runner execution, automatic browser startup inside run/preflight, permit bypass, Runner/provider/schema changes.
- Success evidence: `连接页面` starts the selected profile through the existing session API; all run modes retain the existing preflight/permit/Runner path; fresh runs receive actionable connection guidance; resume/repair refuse a lost pinned page; Generate renders local failures.
- Stop: done, needs-verification, blocked, or scope-exceeded.

## BaselineReadSet

- `CONTEXT.md`
- `docs/aegis/specs/2026-08-29-ai-rpa-assistant-design.md`
- `docs/aegis/plans/2026-08-29-ai-rpa-assistant-04-trial-permits.md`
- `docs/aegis/plans/2026-08-29-ai-rpa-assistant-05-generation-ui.md`
- `skills/trace-rpa-node-development/references/node-contract.md`

## TaskStartSnapshot

- Branch: `wails3reactsqliteprotocol`
- HEAD: `7b9a7fb`
- Worktree: clean before this task.
- Runtime evidence: `D:\TraceBrowser\trace-browser.exe` was running; no managed browser/debug target was active; AI provider metadata was configured and available; no Assistant session/event was created by the failed Generate attempt.

## ImpactStatement

- User-visible behavior: select an instance and target, click `连接页面`, then use trial run/from-node/Assistant Generate.
- Compatibility: actual execution still begins with trial preflight and permit handling; `连接页面` is a separate explicit readiness action.
- Safety: reconnect is not suggested for paused resume or repair checkpoints because their page binding cannot safely move to a replacement target.
- Architecture review: completed; the rejected automatic-start design was removed, so no authorization boundary or execution owner changed.

## Change Necessity

- No-change option: require users to start a profile outside Designer and leave Generate rejections invisible.
- Why insufficient: the UI offers stopped profiles without an actionable readiness path, while `void assistant.start()` hides local rejections.
- Minimum boundary: reuse the existing Designer session-start API, preserve the existing run controller/preflight owner, and reduce pre-submission Assistant errors into existing local state.
- Decision: code change.
