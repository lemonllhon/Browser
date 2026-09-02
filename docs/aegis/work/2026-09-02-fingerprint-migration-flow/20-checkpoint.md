# 旧指纹显式迁移闭环 - Checkpoint

- Task ID: 2026-09-02-fingerprint-migration-flow
- Current todo: 确认现有启动错误提示、编辑页弹窗和协议测试模式。
- Active slice: 协议和 UI 入口设计对齐。
- Blocked on: none
- Next step: 读取现有 owner 和相邻 UI/API 测试后实施最小接线。

## Checkpoint Update

- Current todo: 运行完整回归、检查协议/UI 接线和旧路径残留。
- Active slice: 完整验证与变更审查。
- Completed todos:
- 确认启动错误、编辑页弹窗和协议模式。
- 暴露预检/确认 RPC 并验证原子迁移。
- 实现条件迁移按钮、歧义 GPU 选择和保存失败跳转。
- Evidence refs:
- go focused migration tests passed
- frontend fingerprint migration unit tests passed
- frontend production build passed
- Blocked on: none
- Next step: 运行 go test ./...、前端完整测试、负向扫描和独立审查。

## DriftCheckDraft

- Scope status: 仍限于管理端迁移 RPC、编辑 UI 和启动提示。
- Compatibility status: 旧记录只读预检，确认后原子写 v2 并保留快照；未自动迁移真实数据。
- Retirement status: 活动 fingerprint_args 和 launch_args 中的旧指纹开关由确认事务同时清除；旧快照和转换器按设计保留。
- New risk signals:
- 发现 launch_args 旧开关重载风险，已纳入同一事务并补回归测试。
- Advisory decision: continue

## Checkpoint Update

- Current todo: 完成最终证据和交付说明。
- Active slice: 最终收尾。
- Completed todos:
- 启动失败迁移引导、编辑页条件入口、保存失败迁移按钮已完成。
- Manager 重新预检并原子提交，完整旧证据和快照保留。
- 默认值回灌、分离值解析和前端 stale refresh 风险已修复。
- 相关 Go 包、前端 UI 状态测试和生产构建通过，独立复审无代码阻断项。
- Evidence refs:
- go test ./backend/internal/transport/protoipc ./backend/internal/browser ./backend -count=1
- npm test -- --run src/modules/browser/utils/fingerprintMigrationUi.test.ts
- npm run build
- Blocked on: none
- Next step: 由用户在真实旧实例上执行一次可控迁移验收。

## DriftCheckDraft

- Scope status: 实现仍限于编辑页显式迁移、启动提示及其必要的持久化/默认值安全边界。
- Compatibility status: 普通编辑不自动迁移；current 实例不显示入口；完整旧参数仅保存在迁移快照，UDD/Cookie/登录态不变。
- Retirement status: 成功迁移后 fingerprint_args 清空、managed launch flags 不再回灌；只读旧转换器和快照保留至迁移窗口结束。
- New risk signals:
- 真实实例手工交互与事务失败注入尚未执行，自动化证据覆盖协议、Owner、持久化和 UI 状态模型。
- Advisory decision: continue
