# RPA 手机验证码节点研究与落地方案

> 最新进展（本地时间 2026-09-21，Asia/Shanghai）：已实现短信专用配置面板、受保护凭据保存、国家/服务搜索选择、连接测试和报价回填。Hero 的公开目录现已接通；10 个真实目录查询经正式二进制 IPC 联调通过。当前实现与实测边界见第 22 节；第 20、21 节为历史记录。真实付费申请/收码仍需有效 API Key 与选定服务，尚未执行。

## 1. 目标

在现有 RPA Designer 中新增独立的 `sms-verification` 节点，用于自有系统、测试环境或明确授权的注册流程：

1. 根据服务、国家、运营商和价格条件获取一个手机号。
2. 将手机号交给后续 Forms 节点填写。
3. 在页面触发发送短信验证码。
4. 由后置 SMS 节点自动继承前置节点的激活会话并轮询验证码。
5. 将验证码交给后续 Forms 节点填写。
6. 根据流程结果完成或取消激活。

推荐工作流：

```text
SMS（获取手机号）
  -> Forms（手机号，sms-number）
  -> Click（注册 / 发送验证码）
  -> SMS（接收验证码）
  -> Forms（验证码，sms-code）
  -> Click（提交注册）
  -> SMS（完成激活，可选）
```

第一版明确限制为单次号码申请，不提供批量购买、批量注册链接、自动切换国家/服务/价格、自动补充余额、CAPTCHA 绕过或风控规避能力。

## 2. 仓库研究结论

### 2.1 节点契约和前端注册

RPA 节点以共享 Catalog 为唯一契约来源：

- `shared/rpa/node-catalog.v1.json`
  - 定义节点类型、默认配置、编辑字段、端口、运行状态键、AI 风险和修复范围。
- `shared/rpa/contracts.go`
  - 定义 Catalog、Workflow、Patch 等 Go 契约。
- `shared/rpa/assets.go`
  - 将 Catalog、模板和 JSON Schema 嵌入后端。
- `frontend/src/modules/browser/rpa/nodeCatalog.ts`
  - 直接读取并冻结共享 Catalog。
- `frontend/src/modules/browser/rpa/nodeViewRegistry.ts`
  - 从 Catalog 自动生成节点视图注册和编辑器 ID。
- `frontend/src/modules/browser/components/rpa-designer/model/nodeCatalog.tsx`
  - 从 Catalog 自动生成 Block Library 项。
- `frontend/src/modules/browser/components/rpa-designer/editor/nodeLayouts.ts`
  - 将 Catalog sections 投影为编辑表单。

因此新增节点不需要维护第二套前端节点清单。必须新增 Catalog 节点、后端 Runner 注册和图标映射；菜单、布局和基础编辑器会自动生成。

### 2.2 Runner 和工作流执行

关键执行链路：

```text
DesignerRun IPC
  -> RpaDesignerRun
  -> runRpaDesignerNode
  -> executeRpaDesignerNode
  -> rpaDesignerRunnerRegistry
  -> 节点 Handler
  -> variable:* 输出写回 runCtx.Variables
```

相关文件：

- `backend/app_rpa_designer_run.go`
  - 建立运行快照、运行上下文、图索引和节点循环。
- `backend/rpa_designer_runner_registry.go`
  - 根据 `node.Type` 找到 Handler。
- `backend/rpa_designer_runner_handlers.go`
  - 注册节点类型与 Handler ID。
- `backend/app_rpa_designer.go`
  - 包含通用执行、变量写回、表单和邮箱会话逻辑。

节点输出中以 `variable:` 开头的键会被写回运行变量。`LastOutput` 每执行一个节点都会被覆盖，因此跨节点会话不能只依赖最近输出。

### 2.3 现有邮箱节点可复用的模式

现有 `email` 节点通过两个动作覆盖注册流程：

- `generate`
- `receive-code`

邮箱节点已经验证了以下模式：

- 生成和接收使用同一节点类型。
- 生成节点保存 session，后续接收节点恢复 session。
- 中间经过 Click、Delay、Forms 等节点时，不依赖 `LastOutput`。
- 表单通过专用来源读取邮箱和验证码。
- 收到验证码只进入 `code_received`；表单成功写入验证码后才进入 `completed`。
- 服务凭据不能进入公开 session、运行输出或 AI 上下文。

SMS 节点沿用上述交互和生命周期原则，但不能复用邮箱地址模型。现有邮箱代码会规范化 `x@y.z` 地址，并按 `emailAddress/emailCode/__emailSessions` 反查会话；手机号不符合该契约。

### 2.4 表单值来源

当前 Forms 支持：

- `text`
- `email-address`
- `email-code`
- `variable`

相关位置：

- `backend/app_rpa_designer.go`
  - `rpaDesignerResolveFormInputValue`
  - `rpaDesignerCompleteEmailCodeInput`
  - 多格 OTP 拆分脚本。
- `frontend/src/modules/browser/components/rpa-designer/editor/fieldModel.ts`
  - `formValueSourceOptions`。
- `frontend/src/modules/browser/components/rpa-designer/editor/CollectionFields.tsx`
  - Forms 字段集合编辑。
- `frontend/src/modules/browser/components/rpa-designer/selector/panels/SelectorFormsPanel.tsx`
  - 元素拾取后的表单配置。

手机节点需要新增 `sms-number` 和 `sms-code`，并提供独立的 `smsSessionKey`。

### 2.5 凭据存储

现有 Designer Storage 支持 `variables.__credentials`：

- 保存时由 `rpaDesignerProtectStorage` 本地加密。
- 读取时由 `rpaDesignerUnprotectStorage` 恢复。
- 存储和日志展示时使用脱敏摘要。
- Storage 面板已有凭据 JSON 编辑入口。

SMS 节点只保存 `credentialRef`，运行时从 `__credentials` 读取 API Key。API Key 不进入节点配置、普通变量、步骤输出或 AI 上下文。

## 3. 节点设计决策

### 3.1 独立节点类型

节点类型：`sms-verification`。

不将 SMS 作为 `email` provider，原因：

- 手机号不是邮箱地址。
- 激活 ID 是短信服务的核心身份，邮箱流程没有相同概念。
- 号码取消、完成、重发和退款状态与邮箱生命周期不同。
- 混用会产生 `emailAddress` 中存手机号、`emailCode` 中存 SMS code 等隐性兼容债务。

### 3.2 单节点多动作

`mode` 支持：

| 动作 | 含义 | 是否可能产生费用或状态变更 |
| --- | --- | --- |
| `acquire-number` | 获取一个手机号 | 是，购买一个号码 |
| `receive-code` | 轮询当前激活的验证码 | 否，只读查询 |
| `resend-code` | 请求同一号码接收新验证码 | 是，改变激活状态 |
| `finish` | 完成远端激活或本地完成 | 是，改变激活状态 |
| `cancel` | 取消激活并按供应商规则退款 | 是，改变激活状态 |
| `get-offers` | 查询报价和库存 | 否 |
| `get-balance` | 查询余额 | 否 |

普通工作流默认只需要三个业务阶段：获取手机号、接收验证码、完成或取消。

## 4. 会话模型

### 4.1 运行状态键

新增：

- `__smsSessions`
- `__lastSmsSession`
- `__lastSmsSessionKey`

`__smsSessions` 是当前工作流运行中非敏感 SMS 会话的权威来源。API Key 和认证头不进入这些对象。

### 4.2 Session 字段

```text
SmsSession {
  sessionKey
  sourceNodeId
  sourceWorkflowId
  runId
  activationId
  phoneNumber
  provider
  service
  country
  operator
  price
  status
  createdAt
  receivedAt
  codeReceivedAt
  codeInputCompletedAt
  completedAt
  cancelledAt
}
```

可以保留供应商返回的非敏感诊断字段，但不得保存：

- API Key；
- Authorization / X-API-KEY Header；
- 包含 Key 的 Grizzly 完整 URL；
- 完整短信正文；
- Provider client 私有状态。

### 4.3 输出变量

默认输出：

- `phoneNumber`
- `smsCode`
- `activationId`

节点允许配置：

- `phoneVariableName`
- `codeVariableName`
- `activationIdVariableName`

手机号和验证码是流程所需的敏感运行数据，可以存在于运行变量中供下游节点使用；步骤日志和 AI 失败上下文必须仅展示摘要，不在顶层输出重复完整值。

## 5. 自动继承规范

### 5.1 继承优先级

`receive-code`、`resend-code`、`finish` 和 `cancel` 按以下顺序解析激活会话：

1. **显式 activation ID**
   - `activationId` 配置渲染后非空时，按 ID 精确匹配。
   - 若 ID 不属于当前工作流恢复出的 session，可建立仅包含该 ID 的显式会话，但仍需当前 provider 和凭据引用。
2. **显式 session key**
   - `sessionKey` 非空时按 key 精确匹配。
   - 必须验证 `sourceWorkflowId` 与当前工作流一致。
3. **自动沿线上游继承**
   - `activationId` 和 `sessionKey` 均为空时，从当前节点沿工作流入边反向搜索。
   - 只考虑本次运行实际创建、状态仍允许操作、来源节点为 `acquire-number` 的 session。

### 5.2 最近上游的判定

自动继承不能简单使用 `__lastSmsSession`。建议算法：

1. 从当前节点按入边做反向广度优先搜索，计算每个上游节点到当前节点的最短距离。
2. 读取 `__smsSessions`，过滤：
   - `sourceWorkflowId` 等于当前工作流；
   - `sourceNodeId` 存在于当前节点的上游集合；
   - session 由本轮 `acquire-number` 执行产生；
   - 状态为 `active`、`waiting_code` 或 `code_received` 等允许状态。
3. 选择距离最小的候选。
4. 最小距离只有一个候选时自动继承。
5. 最小距离存在多个候选时返回歧义错误，要求显式填写 `sessionKey` 或 activation ID。

这样可支持：

```text
获取手机号 -> Delay -> Click -> 接收验证码
获取手机号 -> Forms -> Click -> Delay -> 接收验证码
```

中间节点覆盖 `LastOutput` 不影响继承。

### 5.3 分支和汇合

分支规则：

- 分支上下文必须深拷贝 `__smsSessions`，不能共享可变 map。
- 每个分支只看到父分支已有 session 和本分支新建 session。
- 分支汇合时合并 SMS session；同 key 不同 activation ID 视为冲突，不能后到覆盖。
- 汇合后若接收节点同时看到多个同距离候选，必须报歧义。
- 不允许按创建时间、map 顺序或“最后一个输出”猜选。

示例：

```text
              -> SMS 获取号码 A -> ... -|
Trigger / Fanout                         |-> Wait Connections -> SMS 接收
              -> SMS 获取号码 B -> ... -|
```

上述汇合后的接收节点必须指定 `sessionKey=A` 或 `sessionKey=B`。

### 5.4 重复申请保护

同一 `sessionKey` 已存在未结束激活时再次执行 `acquire-number`：

- 默认拒绝；
- 不静默覆盖；
- 不自动取消旧激活；
- 不自动重新购买。

只有用户显式执行 `cancel` 或 `finish`，再进入新的获取号码节点，才能复用该 key。

### 5.5 下单结果未知

购买请求发出后若连接在响应前中断，无法判断服务端是否已经创建订单。此时：

- 返回 `sms_order_outcome_unknown`；
- 不自动重试购买；
- 不自动换 provider、国家或价格；
- 允许用户通过供应商活动列表或控制台核对。

## 6. 生命周期

建议状态：

```text
active
  -> waiting_code
  -> code_received
  -> code_input_completed
  -> finished

active / waiting_code
  -> cancelled

任意远端结果未知
  -> unknown
```

约束：

- 获取号码成功后为 `active`。
- 开始轮询后可标记 `waiting_code`。
- 收到验证码后为 `code_received`。
- Forms 成功写入 `sms-code` 后为 `code_input_completed`。
- 只有显式 `finish` 或明确的本地完成策略进入 `finished`。
- 收到验证码不等于注册成功，不在收码阶段自动调用 finish。
- `autoCancelOnTimeout` 默认关闭；超时默认只停止轮询。

## 7. Provider Adapter 规范

统一能力：

```text
ListCountries(provider)
ListServices(provider, country?)
GetOffers(provider, service, country)
GetBalance(provider)
AcquireNumber(provider, service, country, operator, maxPrice)
PollCode(provider, activationId)
Resend(provider, activationId)
Cancel(provider, activationId)
Finish(provider, activationId)
```

统一返回模型：

```text
Activation {
  id
  phoneNumber
  provider
  service
  country
  operator
  price
  status
  createdAt
}

Verification {
  code
  status
  receivedAt
  textSummary
}
```

`Finish`、`Resend` 等能力必须通过 capability 显式判断。供应商没有接口时返回 `sms_capability_not_supported`，不能假装远端已完成。

## 8. Provider 研究结果

### 8.1 Hero SMS

官方文档：<https://hero-sms.com/cn/api>。

已确认：

- Base URL：`https://hero-sms.com/api/v1`
- 认证：`Authorization: ApiKey <token>`
- 获取号码：`POST /activations`
  - `amount=1`
  - `country`
  - `service`
  - `verificationType="sms"`
  - 可选 `operator`、`maxPrice`、`fixedPrice`
- 最新 OTP：`GET /activations/{activationId}/otp/last`
  - `data.smsCode`
  - `data.smsText`
  - `data.receivedAt`
- OTP 列表：`GET /activations/{activationId}/otp`
- 完成：`POST /activations/{activationId}/finish`
- 取消：`DELETE /activations/{activationId}`
- 报价：`GET /activations/offers/sms`
- 活动激活：`GET /activations`

错误至少区分 401、402、403、404、409、422、429 和 5xx。

优先使用正式 REST v1，不使用把 `api_key` 放入查询参数的兼容入口。

### 8.2 SMSOTPs

官方文档：<https://smsotps.com/apidocs#getting-started>。

已确认：

- Base URL：`https://api.smsotps.com/api/`
- 认证：`X-API-KEY: <key>`
- 请求使用 JSON `Accept` 和 `Content-Type`。
- 余额：`GET /balance`

Provider A / B：

- 国家和服务映射：站点静态 JSON。
- 报价：`GET /p_a/offers/{service}/{country}` 或 `/p_b/offers/{service}/{country}`。
- 获取号码：`POST /order-number`
  - `provider=provider_a` 或 `provider_b`
  - `service`
  - `country`
  - 可选 `operator`、`max_price`
- 状态：`GET /number-status/{id}`
  - `number`
  - `status`
  - `sms_code`
  - `full_text`
- 取消：`POST /cancel-number/{id}`
- 重发：`POST /resend-sms/{id}`

Provider D：

- 获取号码响应可能使用 `phone` 而不是 `number`。
- 状态可能使用 `STATUS_OK:<code>` 文本。
- Adapter 必须单独解析 Provider D 响应，不能假设 A/B JSON 格式。

Provider C 是链接验证和批量链接订单，包含 `quantity`，第一版明确排除。

### 8.3 Grizzly SMS

官方文档：<https://grizzlysms.com/docs>。

已确认其兼容 SMS-Activate API：

- Base URL：`https://api.grizzlysms.com/stubs/handler_api.php`
- 认证：查询参数 `api_key`
- 获取号码：`action=getNumber`
  - `service`
  - `country`，可为空或 `any`
  - 可选 `maxPrice`、`minPrice`、`providerIds`、`exceptProviderIds`、`phoneException`
- 成功响应：`ACCESS_NUMBER:<activationId>:<phone>`
- 状态：`action=getStatus&id=<id>`
  - `STATUS_WAIT_CODE`
  - `STATUS_WAIT_RETRY:<lastcode>`
  - `STATUS_WAIT_RESEND`
  - `STATUS_CANCEL`
  - `STATUS_OK:<code>`
- 状态变更：`action=setStatus&id=<id>&status=<status>`
  - `-1` / `8`：取消
  - `1`：确认号码可用
  - `3`：等待同号码新验证码
  - `6`：完成
- 常见错误：
  - `BAD_KEY`
  - `NO_BALANCE`
  - `NO_NUMBERS`
  - `NO_ACTIVATION`
  - `BAD_ACTION`
  - `BAD_STATUS`
  - `SERVICE_UNAVAILABLE_REGION`

由于 API Key 必须出现在请求 URL，Grizzly Adapter 必须：

- 只在内存中构造 URL；
- 错误不得包含完整 URL；
- 日志只记录固定 path 和 action；
- 禁止将 query、RequestURI 或重定向地址写入步骤输出；
- 默认禁止跨域重定向；
- 通过测试断言 key 不进入运行结果和 AI 上下文。

### 8.4 SMSPool

用户提供的官方文章：<https://www.smspool.net/article/how-to-use-the-smspool-api-0dd6eadf4c>。

当前浏览器和直接抓取均被 Cloudflare 人机验证或 HTTP 403 拦截，尚未可靠确认：

- Base URL；
- 认证头或查询参数；
- 获取号码、状态、取消、重发和完成接口；
- 状态、错误、退款及限流语义；
- 是否存在 bulk/link 等不适合普通节点的能力。

因此第一版不把 SMSPool 放入 Catalog provider 选项。获得可访问的官方文档、OpenAPI 文件或文章正文后，再单独补充 Adapter 规格；不依据第三方博客或记忆猜测参数。

## 9. Catalog 配置规范

### 9.1 通用字段

| 字段 | 默认值 | 说明 |
| --- | --- | --- |
| `provider` | `hero-sms` | Hero、SMSOTPs A/B/D、Grizzly |
| `mode` | `acquire-number` | 当前动作 |
| `credentialRef` | 空 | `__credentials` 中的引用名 |
| `sessionKey` | 空 | 空表示自动继承或生成默认 key |
| `activationId` | 空 | 可使用运行模板显式指定 |
| `inheritMode` | `auto-upstream` | 自动上游、session key、activation ID |
| `timeoutMs` | `120000` | 接收验证码总超时 |
| `pollIntervalMs` | `5000` | 轮询间隔，运行时限制最小值 |
| `autoCancelOnTimeout` | `false` | 超时默认不自动修改远端状态 |
| `allowResend` | `true` | Provider 支持时允许重发 |
| `finishMode` | `auto` | `auto/provider/local` |

### 9.2 号码条件

- `service`
- `country`
- `operator`
- `maxPrice`
- Grizzly 专用：
  - `minPrice`
  - `providerIds`
  - `exceptProviderIds`
  - `phoneException`

不提供 `amount` 或 `quantity` 可编辑字段，Runner 固定单次购买。

### 9.3 输出变量

- `phoneVariableName=phoneNumber`
- `codeVariableName=smsCode`
- `activationIdVariableName=activationId`

## 10. 凭据解析规范

受保护凭据建议结构：

```json
{
  "hero-main": { "apiKey": "<secret>" },
  "smsotps-main": { "apiKey": "<secret>" },
  "grizzly-main": { "apiKey": "<secret>" }
}
```

节点只保存：

```json
{
  "provider": "hero-sms",
  "credentialRef": "hero-main"
}
```

解析规则：

1. 从 `runCtx.Variables["__credentials"]` 读取对象。
2. 按 `credentialRef` 查找。
3. 支持凭据值为字符串或 `{apiKey: string}`，但输出统一只返回引用名和配置状态。
4. 找不到、为空或已脱敏占位时返回 `sms_invalid_credentials`，不把值带入错误。
5. 禁止从普通节点字段 `apiKey/token/key` 回退读取明文。

## 11. 后端实施方案

### 11.1 Runner

- 在 `backend/rpa_designer_runner_handlers.go` 注册：
  - `NodeType: "sms-verification"`
  - `HandlerID: "smsVerification"`
- 新建 `backend/rpa_designer_sms_verification.go`。

### 11.2 新文件职责

建议拆分为：

```text
rpaDesignerRunSMSVerification
  -> normalize mode/provider
  -> resolve credential
  -> resolve/create session
  -> call provider adapter
  -> normalize output
  -> write variable:* keys
```

主要 Helper：

- `rpaDesignerSMSCredential`
- `rpaDesignerSMSAcquire`
- `rpaDesignerSMSPoll`
- `rpaDesignerSMSResend`
- `rpaDesignerSMSCancel`
- `rpaDesignerSMSFinish`
- `rpaDesignerSMSSessionOutput`
- `rpaDesignerSMSSessionForNode`
- `rpaDesignerSMSUpstreamDistances`
- `rpaDesignerSMSMergeSessions`

### 11.3 HTTP 约束

- 请求必须绑定 `context.Context`。
- 单次 HTTP 超时和总轮询超时分离。
- 响应体限制建议为 1 MiB。
- 禁止自动跨域重定向携带认证头。
- 下单请求不自动重试。
- 轮询仅对临时网络错误、429 或 5xx 做有界等待；401、402、403、404、参数错误立即终止。
- 错误只包含 provider、固定 action、HTTP 状态和脱敏业务码。

### 11.4 错误分类

建议错误码：

- `sms_invalid_credentials`
- `sms_insufficient_balance`
- `sms_no_numbers`
- `sms_rate_limited`
- `sms_activation_not_found`
- `sms_poll_timeout`
- `sms_cancel_failed`
- `sms_capability_not_supported`
- `sms_order_outcome_unknown`
- `sms_provider_error`

这些错误实现现有 `RPAErrorCode()` 接口，并加入运行错误允许列表。

### 11.5 工作流定义和分支上下文

自动上游继承需要当前冻结工作流定义。实施时可：

- 为 SMS 增加只读的 `SMSWorkflowDefinition`；或
- 将现有邮箱专用冻结定义字段逐步泛化为通用 `WorkflowDefinition`。

第一版应选择最小改动方案，避免为了 SMS 重构整个邮箱恢复链路。

并行分支克隆时必须深拷贝 SMS session，汇合时执行显式合并和冲突检测。

## 12. Forms 联动方案

### 12.1 新值来源

新增：

- `sms-number`
- `sms-code`

表单字段新增 `smsSessionKey`，与 `emailSessionKey` 并列。

解析：

- `sms-number`：读取选中 SMS session 的 `phoneNumber`。
- `sms-code`：读取选中 SMS session 的 `code`。
- 缺少 session 或 code 时直接返回可操作中文错误，不向页面写入空字符串。

### 12.2 多格 OTP

现有自动拆分识别集合加入 `sms-code`。当 selector 命中多个输入框时：

- 单字符格按字符拆分；
- 有 `maxlength` 时按长度分段；
- 单个输入框保持完整验证码。

### 12.3 完成标记

Forms 成功写入 `sms-code` 后：

- session 进入 `code_input_completed`；
- 记录 `codeInputCompletedAt`；
- 不自动调用 Provider finish；
- 显式 `finish` 节点决定是否调用远端完成。

## 13. 前端实施方案

必改：

- `frontend/src/modules/browser/rpa/nodeIcons.tsx`
  - 增加 `sms-verification` 的 Lucide 图标。
- `frontend/src/modules/browser/components/rpa-designer/editor/fieldModel.ts`
  - 增加 `sms-number`、`sms-code`。
  - 默认 Forms 行增加 `smsSessionKey`。
- `CollectionFields.tsx`
  - SMS 来源显示“手机验证码会话 Key”。
- `SelectorFormsPanel.tsx`
  - 拾取表单时可选 SMS 来源并回填 session key。
- `createClickFormActions.ts`
  - 将 `smsSessionKey` 保存到 Forms 配置。
- `configFieldsModel.ts`
  - 增加 `phoneNumber`、`smsCode`、`activationId` 和最近 SMS session 模板 token。
- `canvasModel.ts`
  - 修改 SMS 输出变量名时迁移下游模板引用。

第一版使用 Catalog 声明式字段，不要求增加动态国家/服务查询 UI。后续如果需要搜索式国家/服务/报价选择，再增加专用 Provider 配置组件和 ProtoIPC；不能让前端直接持有 API Key 请求供应商。

## 14. 风险和 AI 边界

以下动作至少为高风险：

- `acquire-number`
- `resend-code`
- `finish`
- `cancel`

失败接管规则：

- AI 可以分析配置、余额不足、状态不一致和超时原因。
- AI 不得自动重新购买号码。
- AI 不得修改 provider、国家、服务、运营商或价格后再次执行。
- AI 不得读取 `__credentials`、手机号、短信正文或验证码。
- AI 不得建议绕过 CAPTCHA 或第三方风控。

## 15. 持久化与兼容

- 第一版不新增 SQLite 表和 migration。
- 工作流节点配置继续保存在 definition JSON。
- 非敏感 SMS session 通过运行变量进入现有运行存储。
- API Key 继续由 `__credentials` 加密存储。
- 旧工作流没有 `sms-verification` 节点，不需要迁移。
- Catalog 新增节点后，节点总数预计从 61 增为 62。
- 必须同步 Catalog hash、前端 parity fixture、分组计数和 Runner conformance 测试。

## 16. 测试计划

### 16.1 Provider Mock

所有测试使用 `httptest.Server` 或注入的本地 Transport，不调用真实供应商。

Hero：

- `Authorization: ApiKey` Header。
- 申请 body 固定 `amount=1` 和 `verificationType=sms`。
- 手机号、激活 ID 和价格解析。
- `data.smsCode` 轮询。
- finish / cancel。

SMSOTPs：

- `X-API-KEY` Header。
- A/B 的 `number`、`sms_code`。
- D 的 `phone`、`STATUS_OK:<code>`。
- cancel / resend。
- 不允许 Provider C / quantity。

Grizzly：

- `ACCESS_NUMBER` 解析。
- `STATUS_WAIT_CODE`、`STATUS_WAIT_RETRY`、`STATUS_WAIT_RESEND`、`STATUS_CANCEL`、`STATUS_OK`。
- `setStatus` 的 1、3、6、8。
- URL 中存在请求所需 key，但错误、日志和输出中不得出现 key。

### 16.2 会话继承

- 获取后直接接收。
- 经过 Delay / Click / Forms 后接收。
- 显式 activation ID 优先。
- 显式 session key 次优先。
- 自动选择最近上游生成节点。
- 并行汇合多候选报歧义。
- 兄弟分支不泄漏 session。
- 同 key 重复获取被拒绝。
- 中间节点覆盖 LastOutput 后仍可恢复。
- 跨工作流 session 被拒绝。

### 16.3 Forms

- `sms-number` 写入手机号。
- `sms-code` 写入验证码。
- 缺少 session/code 时不填空值。
- 多格 OTP 自动拆分。
- Forms 成功后进入 `code_input_completed`。

### 16.4 安全

- API Key 不进入节点 config。
- API Key 不进入步骤 input/output、运行历史、错误和 AI failure bundle。
- Grizzly 完整 URL 不进入日志。
- 下单连接中断只发起一次请求并返回 `sms_order_outcome_unknown`。
- 轮询可重试但不会触发新订单。

### 16.5 契约与回归

需要同步或新增：

- `backend/rpa_designer_runner_registry_test.go`
- `shared/rpa/contract_test.go`
- `shared/rpa/canonicaljson_test.go`
- `backend/internal/rpa/authorization/risk_policy_test.go`
- SMS failure takeover 测试
- `frontend/src/modules/browser/rpa/nodeCatalog.test.ts`
- `frontend/src/modules/browser/rpa/nodeViewRegistry.test.ts`
- `frontend/src/modules/browser/rpa/legacyParity.test.ts`
- `frontend/src/modules/browser/components/rpa-designer/model/nodeCatalog.test.ts`
- `nodeManifest.test.ts`
- `nodeLayouts.test.ts`
- `canvasModel.test.ts`
- `configFieldsModel.test.ts`

验证顺序：

1. SMS Provider 和会话定向 Go 测试。
2. Shared Catalog / Runner conformance 测试。
3. Forms 和前端定向 Vitest。
4. `npm run build`。
5. `go test ./backend/...` 及 shared RPA 测试。

## 17. 分阶段实施

### 阶段 A：最小后端闭环

- Catalog 节点。
- Runner 注册。
- Hero、SMSOTPs A/B/D、Grizzly Adapter。
- 受保护凭据引用。
- 单线 session 获取和接收。
- Provider mock 测试。

### 阶段 B：沿线继承和 Forms

- 上游最短距离继承。
- 分支深拷贝、汇合冲突和歧义处理。
- `sms-number` / `sms-code`。
- 多格 OTP 和生命周期完成标记。

### 阶段 C：风险、诊断和完整回归

- 风险策略和失败接管。
- 错误分类和脱敏。
- Catalog count/hash/parity 更新。
- 前后端完整测试。

### 阶段 D：可选增强

- Provider 连接测试按钮。
- 动态国家、服务、运营商和报价 UI。
- 活动激活诊断面板。
- SMSPool 官方契约核验后新增 Adapter。

## 18. 验收标准

- 获取节点能输出手机号、激活 ID 和 session key。
- 接收节点留空 session key 时能沿当前执行路径继承最近上游生成会话。
- 中间普通节点不会破坏继承。
- 分支汇合存在多个候选时不会猜选。
- Forms 可直接选择 `sms-number` 和 `sms-code`。
- Hero、SMSOTPs A/B/D、Grizzly 的响应差异被正确归一化。
- 不重复购买、不无限轮询、不自动换价或换 provider。
- API Key 不进入工作流明文、运行日志和 AI 上下文。
- SMSPool 在官方契约核验前不可选。
- 现有邮箱节点和旧工作流回归通过。

## 19. 明确不做

- SMSOTPs Provider C 批量链接。
- 任意 Provider 的批量购买。
- 自动无限重试、自动换国家/服务/价格。
- 自动补充余额。
- CAPTCHA 或安全控件绕过。
- 未核实的 SMSPool API。
- API Key 明文节点配置或 URL 日志。
- 为单一 Provider 新建数据库表或独立 IPC。


## 20. 实现交付记录（2026-09-20）

### 20.1 已实现

- 后端：`backend/rpa_designer_sms_provider.go`、`backend/rpa_designer_sms_verification.go`、`backend/rpa_designer_sms_redaction.go`。
- Catalog 和 Runner 均注册 `sms-verification`；节点总数 62，通用组 16；共享 Catalog hash、前端 parity 和契约测试已同步。
- 获取号码固定单次；显式激活 ID、会话 Key、最近上游三级选择；会话保留工作流和运行身份；拒绝重复申请与跨工作流误用。
- 并行分支深拷贝 SMS 会话，汇合检测同 key 不同激活及同一会话的冲突更新；有歧义时要求指定会话，不依据 `LastOutput` 猜选。
- 申请结果未知会保存 `unknown` 会话并阻止重购。HTTP 请求绑定 context、单请求超时 20 秒、响应上限 1 MiB、禁止重定向；轮询最小间隔 500 毫秒、总超时最多 30 分钟，只重试临时连接错误、429 或 5xx。
- Forms 编辑器和拾取面板均支持 `sms-number`、`sms-code` 和独立 `smsSessionKey`；多格 OTP 复用现有拆分逻辑；成功填写后仅标记 `code_input_completed`。
- Forms 留空会话 Key 时可沿线找到上游 SMS 明确选中的会话，包括使用显式激活 ID 恢复的会话；生命周期节点自动继承仍仅接受本次运行实际申请的会话。
- 输出变量支持自定义与下游引用迁移；重发/重新申请清空旧验证码别名；分支汇合从已合并的会话同步变量，多个会话共用同名变量时清空歧义值。
- 凭据仅通过 `__credentials` 引用；拒绝明文节点凭据字段和凭据模板读取；步骤日志与失败分析同时保护 API Key、手机号及字母数字验证码。完整短信正文不会保存到会话或输出。
- SMS 失败接管仅做分析，不允许自动重新购买或变更采购条件；修复字段仅保留轮询间隔与超时。

会话额外保存 `credentialRef`（引用名）、`code`、`previousCode`、`revision`、`selectedNodeId`、`selectedRunId` 和 `outputBindings`。其中手机号和验证码是下游执行所需的敏感运行数据；会话不含 API Key 或请求认证头。

### 20.2 实际能力表

| 配置 | 获取 / 收码 / 取消 | 重发 | 完成 | 报价 | 余额 |
| --- | --- | --- | --- | --- | --- |
| Hero SMS | 支持 | 当前适配器不支持 | 远端或本地 | 支持 | 尚无已核验接口，返回不支持 |
| SMSOTPs A / B | 支持 | 支持 | 本地；强制远端时返回不支持 | 支持 | 支持 |
| SMSOTPs D | 支持，兼容 `phone` 和文本状态 | 支持 | 本地；强制远端时返回不支持 | 尚无已核验接口，返回不支持 | 支持 |
| Grizzly | 支持 | 支持 | 远端或本地 | 支持 | 支持 |

接口映射依据本方案已有研究记录。本次补充访问官方文档遇到 HTTP 403 / TLS 连接超时，因此没有猜测 Hero 余额、Hero 重发或 SMSOTPs D 报价接口。动态国家/服务目录、连接测试 UI 与 SMSPool 仍留在阶段 D。

`finishMode=auto` 在支持远端完成时调用远端接口，否则明确输出 `providerFinished=false` 并只完成本地会话。`finishMode=provider` 不会将本地完成伪装成远端完成。

### 20.3 配置步骤

1. 在工作流存储的受保护凭据中配置，例如 `{"hero-main":{"apiKey":"<实际密钥>"}}`。
2. 放置“手机验证码”节点，动作选择“获取手机号”，填写供应商、服务代码、国家代码、凭据引用 `hero-main`；不在节点中填写密钥。
3. 后续 Forms 字段选择 `sms-number`，连接页面发送验证码动作。
4. 放置“手机验证码 / 接收验证码”，单线流程的激活 ID、会话 Key 和凭据引用可留空，继承上游会话。
5. 后续 Forms 字段选择 `sms-code`。提交完成后显式执行 `finish`，或在需要取消时执行 `cancel`。
6. 多号码汇合时填写各自的 `sessionKey`；下单结果未知时先到供应商控制台核对，再填写原会话 Key 和显式激活 ID 接管，不能直接重购。

### 20.4 验证

- SMS Provider Mock、错误分类、凭据保护、重定向/响应体限制、轮询与取消、会话选择、实际 Runner 分支汇合、Forms 生命周期和日志/AI 脱敏测试。
- 前端相关回归：39 个测试文件、170 项测试通过，包含 SMS 表单回填、输出变量引用迁移、Catalog 和 parity。
- `npm --prefix frontend run build`：通过 TypeScript 和 Vite 生产构建。
- `go test ./backend/... ./shared/rpa`：全部通过，包含完整后端、共享契约、风险策略和现有邮箱节点回归。

所有 SMS 测试使用本地 `httptest.Server` / 注入 Transport，不连接真实供应商，不产生号码购买费用；真实供应商的连通性和账户权限尚未实测。


## 21. API 补充实现与剩余阻塞（2026-09-21，本地时间）

### 21.1 本轮核对的一手资料

- SMSOTPs：`https://smsotps.com/apidocs`。官方页面中的国家/服务映射是站点根路径 `/provider_a_countries.json`、`/provider_a_services.json`，B/D 同理，不是 `/assets/data/`。A/B/D 的目录文件均已取得实际 JSON。
- Grizzly：`https://grizzlysms.com/docs`。已读到 `getCountries` 和 `getServicesList` 的官方契约。
- SMSPool：官网 API 页面链接的官方 Postman 集合 `https://api.smspool.net/resources/postman.json`。已取得集合，并验证无凭据 GET 服务目录可以返回实际服务列表。
- Hero：`https://hero-sms.com/api` 可返回页面外壳，但文档停在 `Loading documentation...`；其必需 JS 在直接请求和常规 Chrome 加载中均持续返回 403。没有获得可核对的新接口规范。没有使用验证码绕过、伪造认证或尝试付费请求。

### 21.2 已新增的能力

| 供应商 | 国家/服务目录 | 报价 | 新增的生命周期能力 |
| --- | --- | --- | --- |
| SMSOTPs A/B | 根路径静态 JSON，公开查询不发送 API Key | 保持已有实现 | 显式 provider 完成模式可以查询并确认 `status=completed` |
| SMSOTPs D | 根路径静态 JSON | `GET /api/p_d/offers/{service}/{country}`，保留运营商、价格与库存 | 查询完成状态；`STATUS_OK:<code>` 仅表示收到代码，不能证明完成 |
| Grizzly | `action=getCountries` / `action=getServicesList` | 保持已有实现 | 保持已有重发、取消、远端完成 |
| SMSPool | `GET /country/retrieve_all` / `GET /service/retrieve_all` | `POST /request/pricing`，支持 country/service/pool/max_price 条件 | 单次申请、轮询、取消、重发和显式终态确认 |

统一查询动作已加入节点菜单：`get-countries`、`get-services`，并保留 `get-offers`、`get-balance`。查询结果写入 `resultVariableName`（默认 `smsResult`）：目录为 `smsResult.countries` / `smsResult.services`，每项含 `id`、`name`，按供应商能力保留 `code` 和 `operators`。目录不会沿用旧报价摘要的 100 项截断；仍受 1 MiB 响应体和 10000 项上限约束。

查询结果变量支持模板提示和下游引用改名迁移。SMSPool 新增 `pool` 字段；运营商字段对应其可用的 carrier 参数。没有新增 IPC、数据表或批量购买入口。

### 21.3 按文档修正的请求与状态细节

- SMSOTPs 国家 ID 使用 JSON 整数；A/B 的限价参数为 `max_price`，D 为 `maxPrice`。模板生成的价格也按数值发送。非法价格或不支持的运营商条件会在下单前拒绝。
- SMSPool POST 使用表单编码，按官方集合发送 Bearer 认证及表单 key；公开目录 GET 不携带凭据。密钥不会出现在请求 URL。
- SMSPool 购买使用 `/purchase/sms`，硬编码 `quantity=1`、`activation_type=SMS`、`create_token=0`，解析 `order_id`、完整号码和价格。
- SMSPool `/sms/check`：状态 1 等待、3 收到短信、6 已退款/取消。完整短信字段 `full_sms` 不进入输出或会话。
- SMSPool `/sms/resend` 可能返回新订单 ID。Runner 保存 `previousActivationId` 并更新会话与激活 ID 输出变量，后续收码/取消使用新 ID。旧码关联原激活 ID；新订单收到相同码值也不会被误判为旧订单的重复响应。
- SMSPool `/sms/activate` 会改变激活/退款语义，不是完成接口，因此没有用它替代 finish。
- `finishMode=auto` 对没有主动完成接口的供应商继续只做本地完成，输出 `providerFinished=false`。
- `finishMode=provider` 对 SMSOTPs/SMSPool执行只读终态确认：SMSOTPs 的 `completed` 或 SMSPool 的状态 3 可确认远端已完成，输出 `providerFinished=true`、`providerFinishMethod=status-confirmation`；其他状态返回明确错误，且不会改写为 `finished` 或调用重发/激活来代替完成。

### 21.4 明确仍未完成的部分

1. **Hero 余额、重发、国家/服务目录**：目前未取得可访问的官方接口契约，适配器仍返回不支持；未写入推测的 URL 或参数。需要 Hero 官方 OpenAPI/Swagger 文件或这些接口的完整文档正文。
2. **SMSOTPs 强制改变远端状态的 finish**：取得的官方文档列出了查询、下单、状态、取消与重发，没有独立 finish 请求。当前只实现已完成状态核验；若供应商另有主动完成接口，需要其正式说明才能继续接入。

上述两项不能用“等待实测”概括；其中仍缺少可实现的正式接口契约。动态下拉选择与独立连接测试 UI 仍属原方案的可选增强，不影响已新增的节点查询动作。

### 21.5 本轮验证

- 新增 `backend/rpa_designer_sms_api_extensions_test.go`，使用本地 HTTP Mock 覆盖目录路径/认证隔离、完整目录、D 限价参数、SMSPool 单次订单/重发新 ID/错误/查询、远端状态确认和不合法下单条件。
- `go test ./backend -run TestRpaDesignerSMS -count=1`：通过。
- 前端相关 13 个文件、61 项测试：通过，含新增配置、结果变量迁移和 Catalog parity。
- `go test ./backend/... ./shared/rpa`：全部通过。
- `npm --prefix frontend run build`：TypeScript 和 Vite 生产构建通过。
- 所有付费或需凭据的业务接口只做 Mock 测试；实际网络访问仅用于读取官方文档和公开目录。


## 22. 无需手填代码的配置面板与真实联调

### 22.1 使用方式

短信节点现有专用配置面板：

1. 选择动作和服务商。
2. 在“添加 / 更新凭据”中填入 API Key，点击“保存并使用”。密钥由后端加密保存到当前工作流，节点只保留引用名。
3. 使用可搜索的国家、服务、运营商选择器；Hero 国家支持中英文搜索。无需手查国家或服务代码。
4. 点击“测试连接与余额”（Hero 为“测试连接”）。选择国家和服务后，面板自动查询报价；点击“使用此报价”可以填入对应运营商、号码池和价格上限。
5. 保存节点配置，通过正常工作流执行申请号码、填写手机号、接收验证码和填写验证码。

接收、取消、完成仍支持上游会话继承；它们不要求重复选择国家和服务。目录查询、连接测试和报价按钮本身不会购买、取消、重发或完成远端订单。

### 22.2 Hero 目录的真实来源

已实测以下官方公开接口不需要密钥：

- `https://hero-sms.com/stubs/handler_api.php?action=getCountries`
- `https://hero-sms.com/stubs/handler_api.php?action=getServicesList`

仅公开目录使用这两个接口，不向它们传递 `api_key` 或认证头；已有申请、收码、取消、完成继续使用 REST v1。Hero 的余额/重发仍未接入，界面禁用对应不支持的动作。连接测试使用已记录的只读激活列表接口验证认证，并丢弃全部激活内容，不把手机号或验证码返回编辑器。

### 22.3 后端与凭据边界

- 新增 `DesignerSMSQuery` 与 `DesignerSMSCredentialSave` 两个 ProtoIPC 方法。查询入口严格限制为元数据、目录、报价、余额和连接测试，不能通过更改 config.mode 触发付费动作。
- API Key 仅通过独立保存请求传入，保存响应只有引用名和保护状态；密钥不进入节点配置。保存过程在单个 SQLite 事务内读取并更新当前快照，保留其他运行变量和凭据，失败时回滚。
- 解密失败的旧凭据不会被新保存请求覆盖；同一 SMSOTPs 账号可在 A/B/D 间使用，已标明归属的凭据不能被误发到其他供应商。
- 目录在后端短期缓存，重新加载按钮可以强制刷新；报价与认证检查不使用该缓存。请求超时为 20 秒，前端查询 IPC 等待上限为 30 秒。
- 切换服务商、国家或凭据时，编辑器忽略过期响应；更新同名凭据后不会沿用旧连接测试结果。

### 22.4 真实联调结果

通过生产 ProtoIPC Dispatcher、实际编解码和生产 HTTP Transport 发起以下请求，强制绕过目录缓存，没有注入 Mock 数据：

| 服务商 | 国家数量 | 服务数量 |
| --- | ---: | ---: |
| Hero SMS | 195 | 811 |
| SMSOTPs A | 195 | 808 |
| SMSOTPs B | 205 | 1134 |
| SMSOTPs D | 198 | 1081 |
| SMSPool | 151 | 1386 |

这是本次联调时的结果，后续数量随供应商目录变化。10 个公开查询全部通过，耗时约 15 秒。对应测试为 `TestRpaDesignerSMSLivePublicEditor`，需显式设置 `TRACE_SMS_LIVE_PUBLIC=1` 才会访问真实网络；正常回归保持离线。

本地运行中应用的工作流存储没有发现已配置的短信凭据。因此 Grizzly 的认证目录、各供应商的真实认证/余额/报价，以及付费申请、页面触发短信、收到真实验证码，还没有完成真实账号联调。它们已有后端实现、专用 UI 与 Mock 覆盖，不能将公开目录通过说成付费收码已经通过。

### 22.5 验证与测试程序

- 后端全量 `go test ./backend/... ./shared/rpa` 通过；随后增加的跨服务商凭据约束已通过全部 SMS 定向回归。
- 前端相关 28 个文件、113 项测试通过，覆盖搜索选择、报价回填、凭据保存、过期响应隔离和 IPC 编码。
- TypeScript、Vite 生产构建及 Windows 原生程序编译通过。
- 测试程序：`D:\TraceBrowser\trace-browser-sms-preview.exe`。已放在当前安装目录旁，以沿用该目录的数据；退出旧程序后运行测试版即可使用新面板。
- 源构建产物：`build/bin/trace-browser-sms-preview.exe`。
