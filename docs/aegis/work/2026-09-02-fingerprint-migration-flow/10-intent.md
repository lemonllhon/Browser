# 旧指纹显式迁移闭环 - Intent

## TaskIntentDraft

- Requested outcome: 旧指纹实例在启动和编辑场景得到明确迁移入口，并通过预检、用户确认和原子提交完成 v2 迁移。
- Goal: 旧指纹实例在启动和编辑场景得到明确迁移入口，并通过预检、用户确认和原子提交完成 v2 迁移。
- Success evidence:
- 迁移 RPC、编辑页条件按钮、歧义选择、启动失败引导及聚焦测试和前端构建全部通过。
- Stop condition: done=完整迁移闭环验证通过；blocked=现有协议或持久化 owner 无法安全复用；needs-verification=实现完成但构建或交互证据不足；scope-exceeded=必须修改 Chromium 契约。
- Non-goals:
- 不批量迁移真实实例，不改 Chromium persona/runtime 契约，不删除旧快照。
- Scope: 复用现有 FingerprintMigrationPreflight/ConfirmFingerprintMigration，补 Proto IPC、编辑页迁移交互和启动失败引导。
- Change kinds:
- bugfix
- Risk hints:
- 跨前端、IPC 和 SQLite 原子迁移边界；不得自动迁移或丢失旧参数快照。

## BaselineReadSetHint

- docs/fingerprint-profile-v2-manager-migration-guide.md
- docs/aegis/plans/2026-08-30-trace-browser-fingerprint-v2-full-adaptation.md

## BaselineUsageDraft

- Required baseline refs:
- docs/fingerprint-profile-v2-manager-migration-guide.md
- docs/aegis/plans/2026-08-30-trace-browser-fingerprint-v2-full-adaptation.md
- Acknowledged before plan:
- none
- Cited in plan:
- none
- Missing refs:
- docs/fingerprint-profile-v2-manager-migration-guide.md
- docs/aegis/plans/2026-08-30-trace-browser-fingerprint-v2-full-adaptation.md
- Advisory decision: needs-baseline-readback

## ImpactStatementDraft

- Compatibility boundary: 旧记录继续只读预检；普通编辑不隐式迁移；已是 current 的实例不显示迁移入口。
- Affected layers:
- frontend
- proto-ipc
- backend-browser-manager
- Owners:
- backend/internal/browser.Manager migration methods
- Invariants:
- 只有用户显式确认才能把旧 fingerprintArgs 原子迁移为 v2 intent，且保留旧参数快照。
- Non-goals:
- 不批量迁移真实实例，不改 Chromium persona/runtime 契约，不删除旧快照。

These records are Method Pack drafts / hints, not authoritative runtime decisions.

## BaselineUsageDraft

- Required baseline refs:
- docs/fingerprint-profile-v2-manager-migration-guide.md
- docs/aegis/plans/2026-08-30-trace-browser-fingerprint-v2-full-adaptation.md
- Delivered context refs:
- none
- Acknowledged before plan:
- docs/fingerprint-profile-v2-manager-migration-guide.md
- docs/aegis/plans/2026-08-30-trace-browser-fingerprint-v2-full-adaptation.md
- Cited in plan:
- docs/fingerprint-profile-v2-manager-migration-guide.md §8
- docs/aegis/plans/2026-08-30-trace-browser-fingerprint-v2-full-adaptation.md Task 4
- Missing refs:
- none
- Advisory decision: continue
