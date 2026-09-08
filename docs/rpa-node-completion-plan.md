# RPA 节点功能全面完善 实现计划

> **面向 AI 代理的工作者：** 必需子技能：executing-plans（内联执行）。步骤使用复选框（`- [ ]`）语法来跟踪进度。

**目标：** 消除 2026-09-09 全节点盘点发现的全部可在本轮完成的功能缺口：ai-agent 画布入口缺失、workflow-state 跨运行停止缺失、parameter-prompt 无交互输入、current-row 点击模式被禁用、wait-connections 输出信息不足；并把架构依赖项与用户自理项定性归档。

**架构：** 全部改动不触碰 `shared/rpa/node-catalog.v1.json`（catalog hash 不变，无迁移成本）。经与 `temp/automa` 源码核对，browser-event（5 事件）与 cookie（get/set/remove）已达成 Automa 完全对齐，不是缺口。wait-connections 的多分支并行等待依赖真实并发 runner（当前 `rpaDesignerRunInlineDefinition` 是单路径线性遍历器），本轮仅做元数据增强与定性文档化。

**技术栈：** Go 后端（Wails + protoipc 手写 wire）、React 前端（TypeScript）。

**规格：** 2026-09-09 会话的三代理盘点报告（后端 60 节点实现度、前端 UI 完整度、11 份文档缺口提取）；本文档即本轮的唯一执行依据。

## 全局约束

- 不修改 `shared/rpa/node-catalog.v1.json` 与 `shared/rpa/schemas/`（hash `27fa8fde6d5c206d8c6597a7fd9c31379a12209917f2beb5c85ced6be0369074` 钉死在 `shared/rpa/canonicaljson_test.go:47`）。
- 邮箱节点真实服务验收（Hotmail/Outlook/Cloudflare）、Graph OAuth 图形向导：用户宣布后续自行接入其他开源邮箱服务，本轮一律不做，仅在 `docs/rpa-email-node-plan.md` 加暂缓注记。
- `reset-browser-data` 运行期仅清 Cookies、完整重置仅在入口预检：这是「运行畅通原则」的设计红线（运行中拒绝清数据目录），不是缺口，不改。
- 节点运行无阻止：parameter-prompt 的交互等待必须有超时与默认值兜底，任何情况下不得让运行卡死。
- protoipc 是手写 protobuf wire：新增字段必须追加 field number，沿用 `wire_rpa_designer.go` 既有 encode/decode 样板。
- 每个任务独立提交，提交信息用中文 Conventional Commits 短句。

## 明确排除项（定性，不做）

| 项 | 排除原因 |
| --- | --- |
| 邮箱真实服务验收 / Graph OAuth 向导 | 用户后续自行接入开源邮箱服务 |
| wait-connections 真并行等待 | 依赖并发分支执行器（真实 runner 阶段），单路径遍历器下无法真实现 |
| reset-browser-data 运行期完整重置 | 设计红线：运行中禁止清用户数据目录（指纹安全） |
| browser-event / cookie 扩展 | 已与 Automa 完全对齐（temp/automa handlerBrowserEvent.js:92-99、handlerCookie.js:48-76 核对） |
| insert-data 旧版 .xls / xlsx 导出 | 需引入新依赖，现有 json/csv 满足且已明确报错 |
| 40 节点 D 级选择器适配、SKU 21 项增强、适配器注册表重构 | 文档声明「有意不做/后续增强」，需真实站点验收，属 backlog |
| element-scroll incX/incY 标 uiHidden | 纯 catalog 内部一致性，visibleCondition 已保证 UI 永不显示，不值得动 hash |

---

### 任务 1：ai-agent 画布入口补齐（前端）

**文件：**
- 修改：`frontend/src/modules/browser/rpa/types.ts:2`
- 修改：`frontend/src/modules/browser/components/rpa-designer/canvas/canvasModel.ts:12`
- 修改：`frontend/src/modules/browser/rpa/nodeIcons.tsx`
- 测试：`frontend` 现有单测 + `npm run build`

- [x] **步骤 1：BlockGroupKey 增加 `'AI'`**，`blockGroupOrder` 在末尾追加 `'AI'`。
- [x] **步骤 2：`nodeIcons.tsx` 为 `ai-agent` 注册专属图标**（Sparkles 类 lucide 图标）。
- [x] **步骤 3：`npm run build` 通过；确认 Block Library 分组渲染出「AI」组且含 ai-agent**（canvasModel 的 `groupBlockTemplatesForLibrary` 按 order 分组，无需再改）。
- [x] **步骤 4：Commit** `feat(rpa): ai-agent 节点进入 Block Library`

### 任务 2：workflow-state 跨运行停止（后端）

**文件：**
- 修改：`backend/app_rpa_designer.go`（`rpaDesignerActiveRuns` :555、`rpaDesignerRunWorkflowState` :10039）
- 修改：`backend/app_rpa_designer_run.go`（注册表写入 :142）
- 测试：`backend/app_rpa_designer_workflow_state_test.go`（新建）

- [x] **步骤 1：注册表值从 `context.CancelFunc` 扩为 `rpaDesignerActiveRun{Cancel context.CancelFunc; WorkflowID, WorkflowName, RunID string}`**（更新 run.go 写入点与 RunCancel/authorization_test 读取点）。
- [x] **步骤 2：新增失败测试**：向注册表注册 3 个假运行（A=当前，B/C=其他 workflow），构造 runCtx 调 `rpaDesignerRunWorkflowState`，断言 stop-all（exceptCurrent=true）时 B/C 的 cancel 被调用、A 不被调、输出无 stopWorkflow；stop-specific（workflowsToStop=[B 的 workflowID]）时仅 B 被取消；exceptCurrent=false 时输出含 stopWorkflow。
- [x] **步骤 3：运行测试确认失败** → **实现**：stop-all 遍历注册表取消非当前运行；stop-specific 按 WorkflowID/WorkflowName 匹配取消；保留既有 stopWorkflow/throwError 语义；更新 message 文案（删除「Designer MVP 仅能影响当前试运行」）。
- [x] **步骤 4：测试通过** → **Commit** `feat(rpa): workflow-state 支持跨运行 stop-all/stop-specific`

### 任务 3：parameter-prompt 交互参数输入（proto + 后端 + 前端）

**文件：**
- 修改：`backend/internal/transport/protoipc/wire_rpa_designer.go`（常量 + encode/decode）
- 修改：`backend/proto_rpa_designer.go`（dispatcher 注册 + handler）
- 修改：`backend/app_rpa_designer.go`（`rpaDesignerRunParameterPrompt` :10008 + pending 注册表）
- 修改：`frontend/src/shared/ipc/rpaDesigner.ts`（resolve 方法 + prompt 事件）
- 修改：`frontend/src/modules/browser/components/rpa-designer/hooks/useDesignerRunController.ts`（订阅 + 弹窗回调）
- 修改：`frontend/src/modules/browser/components/rpa-designer/logs/LogsPanel.tsx` 或 Designer 页（参数弹窗）
- 测试：`backend/internal/transport/protoipc/wire_rpa_designer_test.go`、`backend/app_rpa_designer_parameter_prompt_test.go`（新建）

- [x] **步骤 1：wire 层**：新增 `EventRpaDesignerParameterPrompt = "rpa:designer:parameter-prompt"`、`MethodRpaDesignerParameterPromptResolve = "trace.rpa.DesignerParameterPromptResolve"`；事件负载复用 `RpaDesignerJSONResponse`（JSON：runId/promptId/parameters[{name,label,defaultValue}]）；新增 `EncodeRpaDesignerParameterPromptResolveRequest/Decode...`（field1 runId, field2 promptId, field3 valuesJSON），配 roundtrip 测试。
- [x] **步骤 2：后端失败测试**：注册 pending prompt（假 channel），调 `RpaDesignerParameterPromptResolve` 传值，断言 channel 收到值且注册表清理；再测超时路径：无 resolve 时 `rpaDesignerRunParameterPrompt` 在 timeout 后回落默认值（用短 timeout），输出 mode=default-values-timeout。
- [x] **步骤 3：实现**：全局 `rpaDesignerPendingParameterPrompts`（mu + map[promptID]chan map[string]any）；节点 handler 渲染 parameters（name/label/defaultValue 模板渲染）、emit 事件、`select { case values := <-ch: case <-time.After(timeout): case <-ctx.Done(): }`，resolve 后写变量（复用既有 typed 解析）；`handleProtoRpaDesignerParameterPromptResolve` 解码后调 App 方法。
- [x] **步骤 4：前端**：ipc 桥接 `onRpaDesignerParameterPrompt` + `resolveRpaDesignerParameterPrompt`；运行控制器订阅，prompt 到达时以状态暴露给 Designer 页；LogsPanel/画布内弹窗渲染（label+默认值可改），提交调 resolve，取消按钮按默认值立即 resolve。
- [x] **步骤 5：后端测试通过 + `npm run build`** → **Commit** `feat(rpa): parameter-prompt 支持运行中交互式参数输入`

### 任务 4：current-row 点击模式启用（前端 + 后端核实）

**文件：**
- 修改：`frontend/src/modules/browser/components/rpa-designer/editor/configFieldsModel.ts:38,47`
- 测试：后端既有 click 测试族核实 current-row 分支

- [x] **步骤 1：补齐后端**：核实发现后端仅归一化了 `current-row` 但分发 switch 无分支（会静默退化为单击）。新增 `rpaDesignerCurrentRowClickTarget`（从 `__lastLoopId`/`__loops` 取当前行元素 selector）与 `rpaDesignerRunClickCurrentRow` 分发分支，单测覆盖无循环/无选择器/正常改写三条路径。
- [x] **步骤 2：前端解除 disabled**，帮助文案改为描述真实行为。
- [x] **步骤 3：`npm run build` + 后端相关测试** → **Commit** `feat(rpa): 启用 event-click 当前行点击模式`

### 任务 5：wait-connections 元数据增强与定性（后端 + 文档）

**文件：**
- 修改：`backend/app_rpa_designer.go:9947`（`rpaDesignerRunWaitConnections`）
- 修改：`docs/rpa-node-completion-plan.md`（本文件「后续阶段」节）

- [x] **步骤 1：输出增加 `arrivedFlows`（到达来源边列表）与 `expectedFlows`（specificFlow=true 时的 flowBlockId）**，specificFlow 命中/未命中在 message 中明示；更新 message 说明并行等待归属并发 runner 阶段。
- [x] **步骤 2：后端单测（新建或并入既有）断言输出键**。
- [x] **步骤 3：Commit** `feat(rpa): wait-connections 输出到达流元数据`

### 任务 6：文档增补

**文件：**
- 修改：`.zcode/skills/trace-rpa-automa-migration/references/capability-matrix.md`（补 AI 分组行）
- 修改：`.zcode/skills/trace-rpa-node-development/references/node-catalog.md`（补 AI 分类）
- 修改：`docs/rpa-email-node-plan.md`（顶部暂缓注记：用户将接入其他开源邮箱服务，真实服务验收与 OAuth 向导延后）

- [x] **步骤 1：三处文档按上述内容增补**。
- [x] **步骤 2：Commit** `docs(rpa): 节点能力矩阵补 AI 分组，邮箱计划标注暂缓`

### 任务 7：全量回归与收尾

- [x] **步骤 1：`cd backend && go test ./...` 全绿**
- [x] **步骤 2：`cd frontend && npm run build` 通过（必要时跑 rpa-designer 相关单测）**
- [x] **步骤 3：逐任务提交已在各任务完成；确认 `git log` 干净**

## 后续阶段（本计划明确移交，不在本轮）

1. ~~**真实并发 runner**：wait-connections 多分支并行等待~~ —— **已于 2026-09-09 完成**（见下方「并行分支执行器」节）。
2. **邮箱开源服务接入**：用户自理；接入点 `rpaDesignerRunEmail` 与邮箱服务配置层。
3. **SKU/选择器 21 项真实站点增强**：需用户真实环境验收，见 `docs/rpa-plugin-capability-upgrade-taobao-sku-capture.md` 第 15/16 节。

## 并行分支执行器（2026-09-09 追加，已完成）

**能力：** 扇出节点的多条普通连线各起一个分支 goroutine 并行推进；分支到达未放行的多入边 `wait-connections` 汇合点时登记到达并暂停；全部分支结束后按到达顺序写入汇合状态、放行汇合点、合并分支变量，并从首个汇合点继续主流程。任一分支失败即取消其余分支并让运行失败；分支内 stopWorkflow 同样终结运行。

**并发安全模型：**
- 每分支克隆运行上下文（变量独立演进，汇合时合并：标量后到覆盖、map 按键合并）。
- 浏览器会话共享，`rpaDesignerRunShared.browserMu` 在节点粒度互斥——页面动作永不并发，真正并行的是延迟、HTTP、邮箱等待等非浏览器节点。
- DOM 新鲜度指针共享，因浏览器互斥而与串行语义等价。
- 扇出上限 8 分支；控制流节点（conditions/循环族）走端口选路不扇出；`edgeType` 非 normal/success 的连线不参与扇出。

**实现位置：** `backend/app_rpa_designer.go`——`rpaDesignerRunShared`、`rpaDesignerFanoutEdges`、`rpaDesignerCloneBranchContext`、`rpaDesignerMergeBranchVariables`、`rpaDesignerRunParallelBranches`，主循环四处接线（halt-at-join、浏览器互斥、StopRequested、扇出检查）；`execute-workflow`/`blocks-group` 子上下文透传 Shared。

**测试：** `app_rpa_designer_parallel_branches_test.go`——双 450ms 分支并行（耗时 <850ms 即并行成立）、webhook 真实执行、变量合并回主运行、汇合点恰好执行一次、到达记录 ≥2；失败分支取消兄弟分支并让运行失败、汇合不再执行。
