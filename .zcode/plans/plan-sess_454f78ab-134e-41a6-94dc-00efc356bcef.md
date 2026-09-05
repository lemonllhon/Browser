## 目标

允许 AI 对以下 7 类节点执行 **新增、修改、移动、连接、删除和请求运行**：

- `email`
- `cookie`
- `reset-browser-data`
- `javascript-code`
- `create-element`
- `blocks-group`
- `block-package`

“可以运行”定义为：AI 可以把这些节点加入工作流并发起试运行，但不能替用户确认高风险操作。上述节点统一进入后端风险评估和运行许可流程；CAPTCHA、Turnstile、security-control 绕过仍保持硬禁止。

## 权限模型

### Email

AI 可以：
- 新增、移动、连接、删除 Email 节点；
- 设置 `mode`（生成邮箱/接收验证码）、会话引用、输出变量名、超时、轮询策略等非敏感行为字段；
- 引用用户已经配置并授权的账号池或服务配置。

用户专属配置：
- 账号密码、App Password、refresh/access token、client secret；
- `adminAuth`、`customAuth`；
- 自定义 headers/body、Cloudflare/API JSON；
- 用户维护的账号池内容和服务 endpoint 凭据。

AI 创建后如果缺少可用服务配置，节点保持“待用户配置”，不能自动运行。运行时解析用户保存的 provider/账号池配置，不把凭据写入工作流 Patch 或模型上下文。

### Cookie

AI 可以创建并配置 get/set/remove 节点、Cookie 名称、域名、路径和变量引用；运行统一定为 `high`。

安全边界：
- AI 不得从上下文读取或写入明文 Cookie 值；值只能引用用户变量或由用户后续填写；
- 批量 `jsonCode` 和原始 Cookie 导入保持 user-only；
- get/set/remove 都需要风险预览，禁止静默导出 Cookie；
- 所有 origin 都必须经过相同授权，不再允许 plan/task 绕过。

### Reset Browser Data

AI 可以新增、修改模式、连接和删除；运行统一 `high`。确认弹窗必须显示 profile、`cookies-only`/`before-browser` 模式和具体清理范围。未授权时不得执行任何清理副作用。

### JavaScript Code

AI 可以生成和修改 `code`，也可以新增/删除节点；运行统一 `high`，并且：
- 禁止自动试跑；
- 运行确认中展示最终渲染后的代码摘要、调用的工作流和网络/存储能力；
- 后端策略扫描并拒绝 credential、Cookie/storage 导出、security-control/CAPTCHA 操作和不受控远程 preload；
- `preloadScripts` 仍保持 user-only，避免 AI 注入远程脚本依赖。

### Create Element

AI 可以生成静态 HTML/CSS 和受控事件逻辑，新增/修改/删除节点；运行统一 `high`。禁止远程 preload、credential/cookie/storage 访问和 security-control 注入。Selector 必须来自 trusted `ElementRef`，不能直接写 raw CSS/XPath。

### Blocks Group

AI 可以创建、修改、移动、连接和删除分组，但不能用一个可写的根 `blocks` 字段绕过子节点权限。实现为：
- 嵌套 definition 递归通过同一 Catalog、字段权限、selector grounding 和风险校验；
- 禁止把未校验的原始 `blocks` JSON 整体塞入 Patch；
- 分组运行风险取所有可达子节点的最高等级。

### Block Package

AI 可以创建、修改、移动、连接和删除包节点。`packageId` 不允许模型写任意字符串，改为 trusted package assignment：只能引用后端检索结果中属于当前 workflow、已存在且已校验的包。没有候选包时允许创建“待选择包”的草稿节点，但不得 admission commit 为可运行状态。

## 实施步骤

### 1. 收紧字段权限后再开放节点

修改 `shared/rpa/node-catalog.v1.json`：
- 将 7 类节点 `ai.eligible` 改为 `true`；
- 重新逐字段设置 `aiWritable`，敏感字段保持 `false`；
- 增加节点级 `trustedAssignments`/用户配置依赖描述；
- 把 Cookie/Create Element/JavaScript/Reset/Email/Group/Package 的 AI 最低风险统一设为 `high`；
- 保留 CAPTCHA、Turnstile、security-control 的 prohibited 规则；
- 更新 catalog hash 固定测试。

### 2. 扩展 Patch Validator

修改 `backend/internal/rpa/validator/patch.go` 及相关 grounding：
- 允许这 7 类节点的 add/update/move/remove 和 incident edge 操作；
- 敏感字段的 add/set/unset/nested JSON Pointer 全部后端拒绝；
- Cookie 值只允许变量引用，不允许模型 literal secret；
- Create Element selector 强制 trusted ElementAssignment；
- Blocks Group 对嵌套节点做递归权限和风险校验，不允许根字段绕过；
- Block Package 使用 trusted package assignment 并验证 workflow/package ownership；
- 修复 repair wildcard JSON path 匹配；
- 修复 repair `updateEdge` 字段当前带斜杠/不带斜杠的契约漂移。

### 3. 更新 AI 检索与 Prompt

修改 `backend/internal/rpaassistant/retrieval.go`、`orchestrator.go` 和 repair prompt：
- 将 7 类节点 Schema 暴露给 AI；
- Provider schema 只包含允许写的字段，不暴露现有敏感值；
- Email prompt 说明“创建节点并引用用户配置，不生成凭据/API secret”；
- JavaScript/Create Element prompt 明确禁止凭据、Cookie 导出、安全控件和远程脚本；
- Blocks/Package 使用 trusted resource reference，不允许模型发明 ID；
- 通用生成允许普通变量操作，但在 UI 和 prompt 中明确展示。

### 4. 统一所有运行来源的授权

修改 `backend/internal/rpa/authorization/**`、`app_rpa_authorization.go`、`app_rpa_designer_run.go`：
- interactive、plan、task 全部运行可达图风险评估；
- 删除非 interactive 直接放行；
- 依赖闭包失败直接拒绝，不能清空依赖后继续；
- Group/Package 在所有 origin 冻结依赖 digest；
- AI 生成的 7 类节点运行必须获得 TrialPermit 或新的持久计划授权；
- plan/task 的持久授权绑定 workflow execution hash、profile、target、依赖 digest、risk action IDs；工作流或包变化后自动失效；
- CAPTCHA/security-control 在 Runner dispatch 前再次硬拒绝，不能只依赖 selector 语义。

### 5. 修正自动应用和自动运行语义

修改 `RpaDesignerPage.tsx` 和 `useRpaAssistant.ts`：
- low/medium 可继续自动预览，但 high 节点不自动 apply；
- 7 类节点必须先显示 Ghost Diff、字段变更、风险摘要和用户待配置项；
- 用户显式“应用”后进入 dirty/undo 历史；
- 用户显式“运行”后才请求 TrialPermit；AI 不替用户确认；
- Email/Package 配置不完整时显示待配置并禁止运行；
- JavaScript/Create Element 在确认弹窗展示代码/HTML/CSS 摘要；
- Reset 显示清理范围；Cookie 显示 get/set/remove、域/path 和变量引用，不显示明文值。

### 6. Repair 与恢复

- 将 7 类节点逐个定义 `repairPolicy.eligible`，只开放明确、安全的路径；
- Email repair 可调整超时、轮询、查信方式、非敏感 provider 引用，不可改凭据；
- Reset/Cookie/JavaScript/Create Element 默认不自动 repair，必须用户重新确认；
- Group/Package repair 递归校验依赖；
- 自动 repair 应用后使用已验证的 checkpoint，从真实失败节点续跑；若不安全则只允许显式 full rerun；
- 任何图结构或高风险代码变化都让 `resumeSafe=false`。

### 7. 修复现存共享契约问题

一并修复审查发现的确定缺陷：
- `chat_completions` 与 Schema 的 `chat-completions` 命名统一；
- `assistant-event.v1.schema.json` 增加 `draft` 事件；
- 后端严格遵守 `IncludePage=false`，不得自动覆盖用户 opt-out；
- URL path 增加动态段和敏感标识脱敏；
- `ask` 截图模式增加一次性用户确认票据，而非只信任 renderer boolean。

### 8. 测试

新增/扩展测试：
- 7 节点 × add/update/move/remove × incident edge；
- 敏感字段 add/set/unset/nested path 全拒绝；
- Email 用户配置引用、缺配置不可运行、凭据不进入 prompt；
- Cookie get/set/remove 风险与变量引用；
- JavaScript/Create Element 高风险确认和禁止语义；
- Group/Package 递归校验、trusted package assignment、依赖 digest；
- interactive/plan/task × workflow/from-node/single-node 风险矩阵；
- 未授权时零副作用；permit 过期、重复消费、definition/profile/target/依赖变化；
- AI high-risk preview 不自动 apply、不自动 run；
- Repair checkpoint 安全续跑与 full rerun fallback；
- Chat Completions 协议、draft schema、context opt-out、URL 脱敏、截图票据；
- Catalog/schema/hash 更新和前端风险 UI。

## 验收结果

- AI 能创建、修改、连接、删除并请求运行这 7 类节点；
- Email 节点由 AI 创建，账号池、服务来源、自定义 API 与凭据由用户配置，模型看不到明文；
- Cookie/Reset/JavaScript/Create Element 等高风险节点不会自动执行，必须显示具体风险并由用户确认；
- Plan/Task 不再绕过风险与依赖校验；
- CAPTCHA、安全控件、凭据泄露和未经信任的远程脚本仍为硬禁止；
- AI 修改进入 undo/dirty，仍由用户显式保存/发布。