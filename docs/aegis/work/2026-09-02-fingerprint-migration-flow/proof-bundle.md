# Proof Bundle - 2026-09-02-fingerprint-migration-flow

## Method Pack Boundary

This proof bundle is an advisory Aegis Method Pack record. It does not determine evidence sufficiency, produce authoritative `GateDecision`, or grant `completion authority`.

## Task Intent

- Requested outcome: 旧指纹实例在启动和编辑场景得到明确迁移入口，并通过预检、用户确认和原子提交完成 v2 迁移。
- Scope: 复用现有 FingerprintMigrationPreflight/ConfirmFingerprintMigration，补 Proto IPC、编辑页迁移交互和启动失败引导。

## Impact

- Compatibility boundary: 旧记录继续只读预检；普通编辑不隐式迁移；已是 current 的实例不显示迁移入口。
- Non-goals:
- 不批量迁移真实实例，不改 Chromium persona/runtime 契约，不删除旧快照。

## Evidence Bundle Refs

- docs/aegis/work/2026-09-02-fingerprint-migration-flow/evidence-bundle-draft-backend-migration-focused.json
- docs/aegis/work/2026-09-02-fingerprint-migration-flow/evidence-bundle-draft-backend-migration-regression-final.json
- docs/aegis/work/2026-09-02-fingerprint-migration-flow/evidence-bundle-draft-frontend-build-final.json
- docs/aegis/work/2026-09-02-fingerprint-migration-flow/evidence-bundle-draft-frontend-build.json
- docs/aegis/work/2026-09-02-fingerprint-migration-flow/evidence-bundle-draft-frontend-migration-unit.json
- docs/aegis/work/2026-09-02-fingerprint-migration-flow/evidence-bundle-draft-full-suite-baseline-gaps.json

## Drift Check

- Scope status: 实现仍限于编辑页显式迁移、启动提示及其必要的持久化/默认值安全边界。
- Compatibility status: 普通编辑不自动迁移；current 实例不显示入口；完整旧参数仅保存在迁移快照，UDD/Cookie/登录态不变。
- Retirement status: 成功迁移后 fingerprint_args 清空、managed launch flags 不再回灌；只读旧转换器和快照保留至迁移窗口结束。
- Advisory decision: continue
