# RPA 工作流优化审查报告

- 审查日期：2026-09-20
- 审查范围：RPA 任务执行与调度、Designer、AI Agent、工作流契约与校验、SQLite 持久化、前端设计器与测试
- 审查方式：分域代码审查，重点项由独立审查员逐项复核
- 结论状态：11 项重点发现全部修复并完成回归验证

> 说明：下方“详细发现”保留修复前的证据、影响和原始建议，便于追溯；本节的实施状态和文末测试基线代表 2026-09-20 的最终结果。

## 实施完成记录

| 编号 | 状态 | 已落地结果 |
| --- | --- | --- |
| RPA-1 | 已完成 | Scheduler 使用专属取消上下文和 worker `WaitGroup`；停止后拒绝新任务并等待运行中 worker 退出。 |
| RPA-2 | 已完成 | `ConfigJSON` 在 Create/Update/读取链路中保留并校验，补齐 round-trip 与非法 JSON 测试。 |
| RPA-3 | 已完成 | 取消结果不再自动进入失败重试，后台调度和手动运行采用明确的重试许可。 |
| RPA-4 | 已完成 | 手动运行统一进入 Scheduler admission、并发和去重控制。 |
| RPA-5 | 已完成 | 保存、版本、包和执行入口统一使用严格 v1 schema；legacy 仅能通过显式迁移入口处理。 |
| RPA-6 | 已完成 | Designer 运行快照、存储快照和版本恢复改为单事务，故障注入测试验证完整回滚。 |
| RPA-7 | 已完成 | Agent 临时动作按真实节点重新执行风险评估，并限制 origin、grounding 引用和 selector 来源。 |
| RPA-8 | 已完成 | Provider、SQLite、IPC、失败链和审批记录统一脱敏；历史记录迁移和读取时均再次脱敏。 |
| RPA-9 | 已完成 | AI 记录、详情、固化和控制接口强制绑定 workflow/run，运行中控制对象校验工作流归属。 |
| RPA-10 | 已完成 | `fail`/`pause`、failure/needs-user 路由和未知值 fail closed 已统一。 |
| RPA-11 | 已完成 | grounding 获取失败会在模型推理和工具调用前终止，测试断言 inference 调用数为 0。 |

同时完成 RPA Designer 按面板和弹窗懒加载，并拆分共享契约 chunk，消除生产构建的 500 kB chunk 警告。

## 结论

本轮按安全边界、生命周期、正确性、数据一致性和性能五个阶段完成实施：

1. 封住 Agent 原始参数、页面结果和错误文本的敏感数据出口。
2. 修复 Scheduler 停止时未等待 worker 的生命周期竞态。
3. 恢复前端 RPA parity 和全量测试基线。
4. 完成取消重试、手动运行并发、工作流契约、事务、Agent 状态路由和 grounding 边界修复。
5. 完成 Designer code-splitting 和最终稳定性回归。

其中，敏感数据留存（RPA-8）和 Scheduler 停止竞态（RPA-1）为 High，现已分别通过集中脱敏/历史迁移和可取消 worker 生命周期修复。真实网站、外部 Provider 和 Windows 打包应用仍属于环境级验收范围。

## 分阶段实施结果

### P0：安全与生命周期边界（已完成）

- RPA-8：Agent 轨迹脱敏，阻止敏感参数和页面结果进入 SQLite、IPC 和 Provider 请求。
- RPA-1：Scheduler 增加专属取消上下文和 worker 等待；数据库关闭前确保 worker 已退出。
- RPA-9：限制 AI 记录、固化和控制接口的工作流归属，禁止空范围全局查询。

### P1：确定性功能错误（已完成）

- RPA-2：保留并校验任务 `ConfigJSON`，补 Create/Update round-trip 测试。
- RPA-10：统一 Agent fallback 配置、终止状态和工作流边路由，未知值 fail closed。
- RPA-11：grounding 失败时停止推理和工具调用，不要静默降级为空上下文。
- RPA-4：手动运行接入 Scheduler admission，避免重复执行和超并发。

### P2：数据一致性和失败语义（已完成）

- RPA-3：取消状态不要默认复用失败重试。
- RPA-5：统一工作流定义的保存、版本、导入和运行前契约校验。
- RPA-6：将多步 Designer 持久化操作合并进同一数据库事务。
- RPA-7：Agent 临时动作接入逐动作风险评估、origin 限制和 grounding 约束。

## 详细发现

### RPA-1：Scheduler 停止不等待运行中的 worker

- 严重度：**High**
- 类别：可靠性
- 状态：**已修复并回归通过（2026-09-20）**
- 位置：`backend/app_rpa_scheduler.go:65`、`:207`、`:247`；`backend/app_shutdown.go:30`

#### 问题

`Stop` 只关闭停止通道并等待扫描循环的 `done`。扫描器启动的 `runRpaTask` 和 `runDesignerPlan` goroutine 没有 `WaitGroup`、没有 Scheduler 专属取消上下文，也没有被停止流程跟踪。固定 2 秒等待结束后，调用方会继续关闭数据库。

#### 证据与影响

- `backend/app_rpa_scheduler.go:65-75` 的 `Stop` 只等待 `s.done`，该 channel 只由扫描循环关闭。
- `backend/app_rpa_scheduler.go:206-209`、`:238-246` 直接启动未登记的 worker goroutine。
- `backend/app_rpa_scheduler.go:260-284`、`:294-379` 的运行 worker 完成后仍会调用 `finishSchedulerTarget`、`SaveSchedulerState` 或 TaskRunner DAO 写入。
- `backend/app_shutdown.go:25-33` 停止 Scheduler 后继续进入 `finalizeShutdown`；`backend/app_shutdown.go:118-128` 随后关闭数据库。
- `backend/app_backup_ops.go:426-522` 的备份维护也存在旧 worker 与数据库重载、新 Scheduler 并行的窗口。
- Designer 默认运行超时为 600000ms，正常运行时间远超 2 秒：`backend/app_rpa_designer_run.go:134-140`。

可能结果：关闭或备份重载期间，worker 在数据库连接关闭后继续写入，导致运行结果丢失、清理不完整，甚至旧 Scheduler 与新 Scheduler 重复执行。

#### 验证

已运行：

```text
go test ./backend -run 'Test(RpaScheduler|ForceQuit|QuitAppOnly)' -count=1 2>&1
ok trace-browser/backend
```

聚焦测试通过，但没有覆盖 Stop 与运行中 worker 的生命周期竞态；本次未声称动态复现该竞态。

#### 建议

让 Scheduler 持有专属取消上下文和 worker `WaitGroup`。停止时先禁止新任务，再取消并等待已启动 worker，最后关闭数据库。超时必须标记未完成运行，并阻止 worker 继续写 DAO。`TriggerDesignerPlanNow` 和其他手动入口也必须检查停止状态。

---

### RPA-2：任务 `ConfigJSON` 在 DAO 归一化时被静默丢弃

- 严重度：**Medium**
- 类别：正确性
- 状态：**已修复并回归通过（2026-09-20）**
- 位置：`backend/internal/rpa/dao_sqlite.go:1783-1836`，重点 `:1825`

#### 问题

`TaskInput`、前端 RPC 和后端 proto 都传递 `ConfigJSON`，但 `normalizeTaskInput` 返回结构没有保留该字段。创建或更新任务后，`config_json` 被写成空字符串。

#### 证据与影响

- `ConfigJSON` 定义于 `backend/internal/rpa/types.go:54-85`。
- 前端生成并保存配置：`frontend/src/modules/browser/pages/RpaManagementPage.tsx:221-236,541-552`。
- RPC 和后端映射传递字段：`frontend/src/shared/ipc/rpa.ts:299-311`、`backend/proto_rpa.go:290-302`。
- `CreateTask`、`UpdateTask` 写入 `normalized.ConfigJSON`：`backend/internal/rpa/dao_sqlite.go:224-246,279-303`。
- 但归一化返回值未填充 `ConfigJSON`，读取时因此只得到空值。
- 执行器只在 `input.Task.ConfigJSON` 非空时生成任务级覆盖：`backend/app_rpa_executor.go:36-47`。
- `aiTakeoverOnFailure` 等允许覆盖项位于 `backend/rpa_designer_failure_takeover.go:485-510`。

结果：任务级 AI 接管等可选覆盖配置会在保存后静默失效，持久化任务行为与用户配置不一致。

#### 验证

```text
go test ./backend/internal/rpa -run 'TestSQLiteDAOTaskCRUD|TestSQLiteDAOWorkflowUpdateDelete' -count=1
ok trace-browser/backend/internal/rpa
```

测试通过，但现有 CRUD 用例未设置 `ConfigJSON`，没有覆盖 round-trip。

#### 建议

在 `normalizeTaskInput` 中保留 `strings.TrimSpace(input.ConfigJSON)`；非空值用 `json.Valid` 校验，非法 JSON 显式拒绝。补充 Create、Update、GetTask round-trip 测试，并验证 `aiTakeoverOnFailure` 能进入实际运行覆盖。

---

### RPA-3：取消状态被当作失败自动重试

- 严重度：**Medium**
- 类别：可靠性
- 状态：**已修复并回归通过（2026-09-20）**
- 位置：`backend/app_rpa_scheduler.go:509-555`

#### 问题

`finishSchedulerTarget` 使用 `status != RunStatusSuccess` 判断失败，因此 `RunStatusCancelled` 也会增加 `RetryCount` 并安排下一次重试。

#### 证据与影响

- `backend/app_rpa_scheduler.go:510-545` 将所有非成功状态归入失败重试分支。
- 默认策略允许一次重试并使用 30 秒退避：`backend/app_rpa_scheduler.go:721-729`。
- `backend/app_rpa_scheduler.go:399-403` 会把 `RetryCount > 0` 转换为 `RunTriggerRetry`。
- TaskRunner 在上下文取消时产生 `RunStatusCancelled`：`backend/internal/rpa/task_runner.go:177-210`。
- Designer 超时或显式取消会向上游传播 cancelled：`backend/app_rpa_designer_run.go:135-140,318-323,359-363,462-482`。

节点可能在取消前已经产生外部副作用。自动重跑可能重复提交、重复填写或重复执行不可回滚操作。多实例场景还会将取消与其他实例结果合并为 `partial_failed`，不能只处理单一顶层状态。

#### 验证

```text
go test ./backend -run 'TestRpaSchedulerRetryStateOverridesTaskSchedule|TestRpaSchedulerMissedWindowAndConcurrencyPolicy' -count=1
ok trace-browser/backend

go test ./backend/internal/rpa -run 'TestTaskRunnerSequentialStopsAfterFirstFailure|TestTaskRunnerSequentialAggregatesInstanceResults' -count=1
ok trace-browser/backend/internal/rpa
```

测试通过，但没有覆盖取消状态与 Scheduler 重试的组合契约。

#### 建议

区分用户取消、runner 超时、应用生命周期取消和部分实例取消。默认不要把取消复用普通失败重试；如确需补偿，增加显式 `retryOnCancel`、取消原因和幂等约束。

---

### RPA-4：手动运行绕过 Scheduler 并发控制

- 严重度：**Medium**
- 类别：可靠性
- 状态：**已修复并回归通过（2026-09-20）**
- 位置：`backend/app_rpa.go:114-127`、`backend/proto_rpa.go:164-180`

#### 问题

公开的 `RpaTaskRunNow` 直接新建 `TaskRunner` 执行，没有调用 `markTaskRunning`。同任务去重、`MaxConcurrentTasks` 和 Scheduler 状态登记只对后台扫描路径生效。

#### 证据与影响

- 手动入口直接调用 `rpa.NewTaskRunner(...).RunTask`：`backend/app_rpa.go:113-127`。
- 后台扫描启动前才调用 `markTaskRunning`：`backend/app_rpa_scheduler.go:188-213`。
- 并发和同任务保护实现于 `backend/app_rpa_scheduler.go:582-603`。
- 每次 `RunTask` 都会创建新的运行记录：`backend/internal/rpa/task_runner.go:64-109`、`backend/internal/rpa/dao_sqlite.go:1403-1477`。
- 数据库没有按 task 和 running 状态提供唯一活动运行保护：`backend/internal/database/sqlite.go:265-297`。
- 前端 `actionTaskId` 只是本地 UI 状态：`frontend/src/modules/browser/pages/RpaManagementPage.tsx:633-666,822-825`。

重复点击或多个 IPC 调用可以同时启动浏览器执行，并且运行状态不会被 Scheduler 统一展示。

#### 验证

```text
go test ./backend -run '^TestRpaSchedulerMissedWindowAndConcurrencyPolicy$' -count=1
ok trace-browser/backend

go test ./backend/internal/rpa -run 'TestTaskRunner(SequentialAggregatesInstanceResults|SequentialStopsAfterFirstFailure|ParallelRunsInstancesConcurrently)$' -count=1
ok trace-browser/backend/internal/rpa
```

现有测试证明 Scheduler admission 和 TaskRunner 行为，但没有覆盖两次手动 RPC 或手动运行与后台运行并发。

#### 建议

让手动入口复用同一 admission，并在 `defer` 中释放。若产品需要“强制运行”，增加显式 `force` 语义，但仍保留同任务互斥、容量限制和服务端状态。

---

### RPA-5：工作流契约校验在保存、版本和运行入口之间不一致

- 严重度：**Medium**
- 类别：正确性
- 状态：**已修复并回归通过（2026-09-20）**
- 位置：`backend/internal/rpa/dao_sqlite.go:1838-1854`、`backend/rpa_designer_workflow.go:47-70`

#### 问题

写入层主要检查 `json.Valid`，运行入口使用宽松 `json.Unmarshal`。严格的 `shared/rpa.ParseDefinitionJSON` 才检查未知字段、重复键、深度、大小和 schema，导致不同入口接受不同定义。

#### 证据与影响

- `normalizeWorkflowInput` 只做 `json.Valid`：`backend/internal/rpa/dao_sqlite.go:1838-1854`。
- Designer 运行与授权使用宽松解析：`backend/rpa_designer_workflow.go:47-70`、`backend/app_rpa_authorization.go:70-79`。
- 严格契约检查位于 `shared/rpa/contracts.go:56-91,503-550`。
- schema 使用 `additionalProperties:false` 等约束：`shared/rpa/schemas/workflow-definition.v1.schema.json:5-43`。
- 版本和包保存也使用宽松路径：`backend/internal/rpa/dao_sqlite.go:1216-1266,1960-1989`。
- 现有测试允许 `{}` 和 `legacyUnknown` 进入保存/重载：`backend/proto_rpa_workflow_test.go:24-36`、`backend/rpa_designer_workflow_test.go:44-55`。

结果：未知字段、重复键、缺少必需字段或超限定义可以被持久化和版本化，并在严格入口与宽松入口之间产生行为差异。当前授权、可达性和风险策略仍会拦截部分无效图，因此本项不是已证实的任意执行绕过。

#### 验证

```text
go test ./shared/rpa -run '^TestWorkflowDefinitionSchema$' -count=1
ok trace-browser/shared/rpa

go test ./backend -run 'TestProtoRpaWorkflowRevisionSurvivesSaveAndReload|TestRpaDesignerDefinitionRoundTrip' -count=1
ok trace-browser/backend

go test ./backend/internal/rpa -run '^(TestSQLiteDAOWorkflowUpdateDelete|TestSQLiteDAODesignerWorkflowVersions)$' -count=1
ok trace-browser/backend/internal/rpa
```

#### 建议

创建、更新、发布、版本保存、包导入和运行前统一使用 `shared/rpa.ParseDefinitionJSON`，必要时再调用 `validator.ValidateDefinition`。旧数据采用显式 legacy/migration 分支，不要把当前 `{}` 测试数据当作严格 v1 定义。

---

### RPA-6：多步 Designer 持久化操作缺少原子事务

- 严重度：**Medium**
- 类别：可靠性与审计一致性
- 状态：**已修复并回归通过（2026-09-20）**
- 位置：`backend/internal/rpa/dao_sqlite.go:361-459`、`:1320-1338`

#### 问题

运行记录、当前存储、历史版本，以及工作流恢复和恢复版本使用独立数据库操作。后续写入失败时，前序状态可能已经提交。

#### 证据与影响

- `SaveDesignerRun` 先写运行记录，再更新当前存储，再写版本：`backend/internal/rpa/dao_sqlite.go:366-429`。
- `saveDesignerStorageVersion` 直接使用另一条 `d.db.Exec`：`backend/internal/rpa/dao_sqlite.go:2052-2071`。
- `SaveDesignerStorageSnapshot` 先更新当前快照再写历史：`backend/internal/rpa/dao_sqlite.go:436-459`。
- `RestoreDesignerWorkflowVersion` 先更新工作流，再保存 restored 版本：`backend/internal/rpa/dao_sqlite.go:1320-1338`。
- 数据库单连接只提供串行化，不会把多个 Exec 自动合并为事务：`backend/internal/database/sqlite.go:675-695`。
- 外层运行结果保存还丢弃错误：`backend/app_rpa_designer_run.go:589-605`。

可能出现运行记录存在但快照版本缺失、恢复接口返回错误但工作流已经改变、审计历史与当前状态不一致。

#### 验证

```text
go test ./backend/internal/rpa -run 'TestSQLiteDAODesigner(WorkflowVersions|RunStoragePersistence)$' -count=1
ok trace-browser/backend/internal/rpa
```

测试只覆盖成功路径，没有故障注入或回滚断言。

#### 建议

让相关内部 helper 接收同一 `sql.Tx`，将运行记录、当前快照、历史版本和恢复操作放在同一事务中。补充可控失败测试，断言任一步失败时所有相关状态全部回滚。

---

### RPA-7：AI Agent 临时动作绕过逐动作风险评估

- 严重度：**Medium**
- 类别：安全
- 状态：**已修复并回归通过（2026-09-20）**
- 位置：`backend/app_rpa_designer_agent_tools.go:155-195`、`backend/app_rpa_designer_run.go:484-496`、`backend/internal/rpa/authorization/risk_policy.go:280-310`

#### 问题

Agent 启动时会评估静态工作流，但每轮模型生成的临时节点没有重新进入风险策略、TrialPermit 或 grounding 校验。`allowedTools` 只是字符串白名单，模型仍可提供 URL、selector 和表单值。

#### 证据与影响

- Agent 每轮临时节点在 `backend/app_rpa_designer_agent_tools.go:164-195` 构造后直接调用 Runner。
- 静态工作流授权位于 `backend/app_rpa_authorization.go:234-242`，不覆盖临时节点参数。
- `navigate` 只补协议，不限制 origin：`backend/app_rpa_designer.go:10669-10686,24802-24810`。
- click/forms 直接使用临时 selector/value：`backend/app_rpa_designer.go:11512-11536,12653-12712`。
- 目录风险策略对敏感 forms 语义可升级为 high：`shared/rpa/node-catalog.v1.json:14655-14669`、`backend/internal/rpa/authorization/risk_policy.go:280-310`。
- 外层运行路径当前允许部分高风险场景无 permit：`backend/app_rpa_designer_run.go:485-496`，相关行为由 `backend/app_rpa_designer_authorization_test.go:108-154` 锁定。

复核还发现 dispatch 缺口：`buildToolNode` 已映射到真实节点类型，但 `executeToolNode` 在 `backend/app_rpa_designer_agent_tools.go:190-195` 仍使用原始工具名查注册表。因此 `navigate/click/wait/scroll` 当前可能先因未注册而失败；不能据此断言这些工具已经成功产生副作用。`forms/get-text` 等名称匹配的路径仍可能进入真实处理器。

#### 验证

```text
go test ./backend -run '^TestRpaDesignerOriginRiskAuthorizationMatrix$|^TestRpaDesignerPlanTaskElevatedRiskRunsAreAuthorized$' -count=1 -v
# 所有子测试 PASS

go test ./backend -run 'TestRpaDesignerAgentTool|TestRpaDesignerRunnerCatalogConformance|TestRpaDesignerDispatchCompatibility' -count=1
# PASS

go test ./backend/internal/rpa/authorization -run 'TestRiskPolicy' -count=1
# PASS
```

测试验证工具映射和现有授权矩阵，但没有验证 Execute 层的逐动作风险拦截或真实浏览器副作用。

#### 建议

先修复工具名到真实节点类型的 lookup，再按映射后的真实节点和模型参数执行后端风险评估。限制目标 origin，要求 selector 来自 grounding，敏感 forms 必须有明确授权，并增加“无许可不得产生副作用”的 Execute 层测试。

---

### RPA-8：Agent 轨迹、页面文本和表单值未脱敏

- 严重度：**High**
- 类别：安全与隐私
- 状态：**已修复并回归通过（2026-09-20）**
- 位置：`backend/app_rpa_designer_agent_tools.go:164-186,199-217`、`backend/internal/rpaassistant/agent/loop.go:249-260`、`backend/internal/rpa/dao_sqlite_ai.go:84-123,274-305`、`backend/app_rpa_designer.go:12761-12797,12874-12893`

#### 问题

Agent 原始参数和 Runner 输出直接进入 `ToolResultTurn`、SQLite `params_json/result_json`、工具审批表、IPC 返回和后续 Provider 请求。DAO 只做大小截断，不做敏感字段投影。

#### 证据与影响

- `agent.Loop.Run` 直接保留模型调用参数：`backend/internal/rpaassistant/agent/loop.go:249-259`。
- Agent 工具执行将结果数据和错误直接写入 `ToolResultTurn`：`backend/app_rpa_designer_agent_tools.go:172-186`。
- AI 记录组装原始 `Data`、`Params`、`Error`：`backend/rpa_designer_ai_records.go:37-46`。
- SQLite 写入仅截断 1 MiB：`backend/internal/rpa/dao_sqlite_ai.go:100-123,289-306`。
- `forms` 接收 `{selector,value}`：`backend/app_rpa_designer_agent_tools.go:25-30,85-97`。
- Forms handler 可能返回实际 value：`backend/app_rpa_designer.go:20230,20242-20243,20277-20283`、`:12761-12797`。
- `get-text` 直接返回页面 text/texts：`backend/app_rpa_designer.go:20435-20446,12874-12893`。
- 下一轮推理会携带最近 ToolResultTurn，并发送给 Provider：`backend/internal/rpaassistant/agent/loop.go:223-230`、`backend/app_rpa_designer_agent.go:158-172`。
- 现有 `rpaDesignerSanitizeCredentialValue` 只覆盖普通运行结果的 `credentials` 键：`backend/app_rpa_designer.go:4456-4493`，不覆盖 Agent step/approval 表。

可能泄露密码、OTP、token、邮箱地址、页面文本和表单值，且泄露路径不止本地 SQLite，还包括 Designer IPC、固化配置和后续 Provider 请求。这违反设计文档的 “Never Sent/Redacted By Default” 边界：`docs/aegis/specs/2026-08-29-ai-rpa-assistant-design.md:769-795`。

#### 验证

```text
go test ./backend/internal/rpa -run 'TestRecordAndListAIAgent|TestRecordAIAgentSteps' -count=1
ok trace-browser/backend/internal/rpa
```

该测试只验证普通 selector 的 round-trip，没有敏感值不落库断言。独立审查确认了完整数据流，但没有使用真实密码或 Provider 做端到端动态测试。

#### 建议

在以下出口统一使用专用脱敏投影：

1. Provider 的 tool result。
2. `RecordAIAgentSteps` 和 `RecordAIToolApproval` 数据库写入。
3. IPC 明细、固化节点和前端返回。

至少处理 `forms.value`、formFields value、页面 text/value/html、URL 查询参数、邮箱/手机号、token/password/OTP，以及错误中的 expected/actual。对已存在的 AI steps、tool approvals 和失败 bundle 执行清理或迁移，并增加敏感值留存测试。

---

### RPA-9：AI 记录 API 缺少工作流归属校验

- 严重度：**Medium**
- 类别：对象级访问控制
- 状态：**已修复并回归通过（2026-09-20）**
- 位置：`backend/rpa_designer_ai_records.go:100-122,125-131,153-164`、`backend/rpa_designer_agent_control.go:78-101`、`backend/internal/rpa/dao_sqlite_ai.go:161-193,220-230`、`backend/proto_rpa_designer.go:736-809`

#### 问题

AI 运行列表允许空 `workflowId` 返回全局记录；detail 和 solidify 只凭 `runId` 读取；control 只凭 `runId:nodeId` 查控制对象，没有验证请求者对工作流、运行、profile 或 target 的归属。

#### 证据与影响

- 空 workflow 查询由 SQL 明确允许：`backend/internal/rpa/dao_sqlite_ai.go:162-185` 使用 `WHERE (? = '' OR workflow_id = ?)`。
- 现有测试直接断言空 workflow 可返回多个工作流记录：`backend/internal/rpa/dao_sqlite_ai_test.go:47-59`。
- detail 查询只按 `run_id`：`backend/rpa_designer_ai_records.go:107-121`、`backend/internal/rpa/dao_sqlite_ai.go:188-218`。
- solidify 使用相同 run-only 查询：`backend/rpa_designer_ai_records.go:148-164`。
- wire 请求只有 run ID：`backend/internal/transport/protoipc/wire_rpa_designer.go:213-233`。
- control registry key 只有 `runID:nodeID`：`backend/rpa_designer_agent_control.go:48-66,78-101`。
- 前端将返回节点直接追加到当前画布：`frontend/src/modules/browser/rpa-assistant/AssistantTakeoverList.tsx:81-105`、`frontend/src/modules/browser/pages/RpaDesignerPage.tsx:869-874`。

同一受信任 IPC 客户端如果获得或猜到 run ID，可能读取其他工作流的页面/工具轨迹、将其固化到当前画布，或暂停/终止其他运行。当前 binary IPC 有 loopback/token 保护，但 raw Wails 通道的外部可达性本次未端到端验证。

#### 验证

```text
go test ./backend/internal/rpa -run 'TestRecordAndListAIAgentRuns|TestRecordAIAgentStepsIdempotent|TestRecordAndListAIFailureChains' -count=1
ok trace-browser/backend/internal/rpa

go test ./backend/internal/transport/protoipc -run 'TestBinaryServerRejectsInvalidToken|TestRawMessageRoundTrip' -count=1
ok trace-browser/backend/internal/transport/protoipc
```

#### 建议

拒绝空 `workflowId` 的全局查询。detail 和 solidify 使用 `(run_id, workflow_id)` 联结过滤；控制对象保存并校验 workflow/run/profile/target 归属。真正的调用方授权需要服务端 capability 或会话绑定，不能只依赖客户端提交一个可伪造的 workflow ID。binary 和 raw IPC 两条路径都要覆盖测试。

---

### RPA-10：Agent `fallbackMode=pause` 实际按成功继续

- 严重度：**Medium**
- 类别：正确性与失败路由
- 状态：**已修复并回归通过（2026-09-20）**
- 位置：`backend/app_rpa_designer_agent.go:47-55,96-112`、`shared/rpa/node-catalog.v1.json:22345-22369,22452-22473`、`backend/app_rpa_designer.go:3388-3393`

#### 问题

实现只有 `fallbackMode == "fail"` 才返回错误。`pause`、未知配置值，以及 Agent 的 `needs_user`、`budget_exhausted`、`cancelled` 状态可能以成功步骤继续普通边。

#### 证据与影响

- `backend/app_rpa_designer_agent.go:48-51` 只对空配置设置默认 `fail`。
- `backend/app_rpa_designer_agent.go:96-112` 对非成功状态只有 `fail` 分支返回 error，其他值返回 nil error，且不设置 `stopWorkflow`。
- Agent 终止状态定义于 `backend/internal/rpaassistant/agent/loop.go:24-30`。
- Designer 主循环只对 `rawStep.Status == "failed"` 查找失败边：`backend/app_rpa_designer.go:3801-3829`、`backend/app_rpa_designer_run.go:358-429`。
- 目录声明端口为 `failure` / `needs-user`，而 `rpaDesignerFallbackEdge` 只匹配 `fallback`：`backend/app_rpa_designer.go:18553-18559`。
- 目录声明支持 `fail` / `pause`：`shared/rpa/node-catalog.v1.json:22345-22369`。

结果：模型超时、预算耗尽、需要用户或取消后，后续普通节点可能继续执行，造成错误动作链。

#### 验证

```text
go test ./backend/internal/rpaassistant/agent -run 'TestLoop(BudgetExhausted|StopsOnStaleObservation|SubCancelReturnsCancelled|UnknownActionFailsClosed)' -count=1
ok trace-browser/backend/internal/rpaassistant/agent

go test ./backend -run 'TestRpaDesignerNextEdge(UsesConditionFalseForFalseBranch|DoesNotUseFallbackForFalseBranch)' -count=1
ok trace-browser/backend

go test ./backend -run 'TestRpaDesignerRunnerCatalogConformance|TestRpaDesignerDispatchCompatibility' -count=1
ok trace-browser/backend
```

Agent Loop 和普通边选择测试通过，但没有覆盖 Designer handler 到 Agent 状态边路由的集成场景。

#### 建议

将 `fallbackMode` 规范化为枚举并对未知值 fail closed：

- `failed/cancelled/budget_exhausted` 进入 failure。
- `needs_user/paused` 进入 needs-user，并保存可恢复上下文。
- 只有明确成功才进入 normal。

同时统一目录与运行时边类型，补充每种 Agent 终止状态的边选择测试。

---

### RPA-11：grounding 失败时静默降级并继续调用工具

- 严重度：**Medium**
- 类别：可靠性与安全边界
- 状态：**已修复并回归通过（2026-09-20）**
- 位置：`backend/app_rpa_designer_agent_observer.go:30-40`、`backend/internal/rpaassistant/agent/loop.go:195-230`

#### 问题

grounding 服务不可用或 `CaptureContext` 失败时，`aiAgentPageObserver` 返回仅含 profile/target 的部分 observation 和 `nil` error。Agent Loop 因而继续调用模型，工具适配器继续接受模型生成的 selector。

#### 证据与影响

- `backend/app_rpa_designer_agent_observer.go:30-39` 两个失败分支都返回部分 observation 和 nil error。
- grounding adapter 与 collector 会产生可识别错误：`backend/rpa_assistant_grounding_adapter.go:22-25`、`backend/internal/rpaassistant/grounding/collector.go:55-70`。
- Loop 只有在 `Observer.Observe` 返回 error 时停止：`backend/internal/rpaassistant/agent/loop.go:195-200`。
- 收到部分 observation 后仍会调用模型和工具：`backend/internal/rpaassistant/agent/loop.go:219-230,247-264`。
- click/forms/get-text/scroll 直接使用模型 selector：`backend/app_rpa_designer_agent_tools.go:70-123`。
- click Runner 不要求 selector 来自 grounding 或 ElementRef：`backend/app_rpa_designer.go:11525-11541`。

grounding 故障会被伪装成“没有 DOM 证据但仍可继续操作”，可能消耗 Agent 步数并执行无证据页面动作。

#### 验证

```text
go test ./backend/internal/rpaassistant/agent -run 'TestLoop(FinishOnFirstTurn|ToolThenFinish|BudgetExhausted|StopsOnStaleObservation|UnknownActionFailsClosed)' -count=1
ok trace-browser/backend/internal/rpaassistant/agent

go test ./backend -run 'TestRpaDesignerAgentToolNodeType(MapsToRegisteredRunnerTypes|AdaptsParams)' -count=1
ok trace-browser/backend

go test ./backend/internal/rpaassistant/grounding -run 'Test(UntrustedEnvelope|ContextForProviderRejectsChangedTargetGeneration|CollectorCapabilitiesAreCategorical)' -count=1
ok trace-browser/backend/internal/rpaassistant/grounding
```

现有测试未覆盖 observer 失败传播，也未断言观察失败时 inference/tool 调用数为 0。

#### 建议

让 observer 返回带 grounding code 的 wrapped typed error，使 Loop 在模型调用前停止。若产品必须降级，返回显式 `groundingAvailable=false`，并在 Loop 中拒绝 inference/tool，而不是仅返回缺少字段的 observation。错误指标只记录脱敏 code，不记录 URL、selector 或页面内容。

## 测试基线

### 全量回归

```text
go test ./backend/... ./shared/rpa/... -count=1
```

后端、共享契约、命令行 smoke 包及 RPA 子包全部通过。

```text
npm --prefix frontend test -- --run
Test Files  76 passed (76)
Tests       313 passed (313)
```

前端全量测试和 RPA legacy parity 均通过。测试输出仍有既有 React `act(...)` 警告，但没有失败。

```text
npm --prefix frontend run build
```

前端 TypeScript 检查和生产构建通过，且不再出现 chunk 超过 500 kB 的警告。主要产物为：

- `RpaDesignerPage`：220.07 kB
- `WorkflowsPanel`：191.66 kB
- `ElementSelectorPanel`：194.07 kB
- `rpa-contracts`：329.23 kB

### 重复稳定性回归

```text
go test ./backend -run "TestRpaScheduler" -count=25
go test ./backend/internal/rpa -run "Test(RedactAIAudit|SanitizeStoredAIAuditData|SaveDesigner|TaskConfig)" -count=10
```

Scheduler 生命周期测试连续通过 25 次；脱敏、历史迁移、事务回滚和任务配置测试连续通过 10 次。

## 覆盖边界

本次没有覆盖：

- 真实网站、真实浏览器实例、邮件服务和外部 AI Provider 的运行行为。
- Windows 打包 Wails 应用的完整端到端运行。
- 数小时级调度 soak、多实例压力曲线和生产数据库 shutdown race 动态复现。
- legacy Automa 临时代码及未纳入当前执行链的生成产物。
- raw IPC 通道是否可被应用外部进程直接触达的端到端验证。

## 分阶段完成情况

1. [x] Agent 数据脱敏、历史清理和敏感值留存测试。
2. [x] Scheduler worker 生命周期、停止取消和数据库关闭顺序。
3. [x] AI 记录、固化和控制接口的 workflow/run 归属。
4. [x] `ConfigJSON` round-trip 和统一工作流契约校验。
5. [x] Agent fallback、needs-user、cancelled 状态和边路由。
6. [x] grounding 失败 fail closed 和零 inference 调用测试。
7. [x] 手动运行 Scheduler admission 和取消重试策略。
8. [x] Designer 多步持久化事务及故障回滚测试。
9. [x] RPA Designer code-splitting、全量回归和重复稳定性测试。
