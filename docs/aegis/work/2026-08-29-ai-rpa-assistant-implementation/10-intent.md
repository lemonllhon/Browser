# AI RPA Assistant Implementation Intent

Date: `2026-08-29`
Status: `active - RPA Designer decomposition prerequisite`

## Goal

Implement the approved six-plan AI-assisted RPA workstream in strict gate order.
Only Plan 1 may execute until Gate 1 verification and architecture review pass.
The user inserted a behavior-preserving decomposition prerequisite before Plan 1
Task 2 continues.

## TaskStartSnapshot

- Root: `C:/Users/Lemon/Desktop/Trace-Browser`.
- HEAD: `1f8a02221828d2d240b7f390a412c2279516ddbd`.
- Branch: `wails3reactsqliteprotocol`; upstream divergence `0 behind / 21 ahead`.
- Staged paths: none.
- Pre-existing unstaged paths: `.gitignore` and
  `frontend/src/modules/browser/components/browser-list/BrowserProfileActions.tsx`.
- Pre-existing untracked paths: `docs/aegis/` planning/design workspace.
- Active Git operations: none.
- Worktrees: one, current workspace only.
- Approved spec SHA-1 object hash:
  `c3c27328668f6c46dd625cec42e5696fd3f9163c`.
- `RpaDesignerPage.tsx`: 28,181 lines.
- `app_rpa_designer.go`: 26,636 lines.

The user-owned `BrowserProfileActions.tsx` modification is outside this
workstream and must not be edited, staged, reverted, or included in evidence.

## TDD Route

- Mode: off.
- Decision: skipped.
- Strict authority: not applicable.
- Test posture: minimum implementation plus focused post-change regression.
- Verification: each Plan 1 task's exact commands and Gate 1 full suite.

## Change Necessity

- User-visible need: natural-language, page-aware generation of native workflows.
- No-change option: current manual/template/recorder-only Designer.
- Why code change is necessary: there is no cross-runtime catalog, strict AI
  admission, frontend test harness, Provider, grounding, permit, or assistant.
- Minimum boundary: execute the six approved plans in order; Task 1 is testing
  harness only.
- Decision: code-change.

## Complexity Budget

- Current pressure: frontend/backend Designer owners are materially oversized.
- Task 1 target: package/config/test files only.
- Projected Task 1 pressure: within-budget.
- Plan 1 rule: no new responsibility in either giant owner; later edits are
  extraction or wiring only and both must be net smaller at Gate 1.

## BaselineUsageDraft

- Required: governance, initial baseline, approved design, Plan 1.
- Acknowledged: all required refs.
- Missing: none.
- Decision: continue.
