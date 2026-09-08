# RPA 邮箱节点落地计划

> **状态注记（2026-09-09）：** 「未完成」节中的真实外部邮箱服务验收（Hotmail/Outlook/Cloudflare）与 Microsoft Graph OAuth 图形化授权向导暂缓推进——用户计划后续自行接入其他开源邮箱服务后再统一验收。节点代码与本地模拟能力保持已交付状态。

## 背景

注册类 RPA 流程需要在同一条工作流中完成：

1. 生成或分配一个邮箱地址。
2. 在表单节点中输入该邮箱。
3. 执行若干点击、跳转或等待节点。
4. 等待邮箱收到验证码。
5. 在后续表单节点中输入验证码。

示例流程来自 X.AI 注册页：先点击“使用邮箱注册”，再填写 `input[data-testid="email"]`，随后进入验证码页面输入一次性安全代码。

GuJumpgate-v0.2.0 邮箱服务参考已确认位于 `C:\Users\Lemon\Downloads\GuJumpgate-v0.2.0`，本阶段重点参考：

- `cloudflare-temp-email-utils.js`
- `background/generated-email-helpers.js`
- `hotmail-utils.js`
- `mail-provider-utils.js`

## 已完成

### Designer 节点能力

- 新增 `email` 节点，名称为“邮箱”，位于“通用”分类。
- 邮箱节点支持两个模式：
  - `generate`：生成邮箱。
  - `receive-code`：接收验证码。
- 邮箱节点支持服务来源：
  - `outlook-pool`：Hotmail / Outlook 账号池。
  - `cloudflare-temp`：Cloudflare Temp Email API。
  - `api`：自定义邮箱 API。
- 邮箱节点支持 `sessionKey`，用于把生成邮箱和后续收码节点绑定到同一邮箱会话；生成邮箱留空默认写入 `default`，接收验证码留空会优先使用最近邮箱会话。
- 当接收验证码节点留空 `sessionKey` 时，Runner 会优先使用运行变量 `emailAddress` 反查对应的邮箱会话地址，再继承该会话的真实 `sessionKey`、邮箱服务、账号和收件地址；即使中间穿插输入邮箱的表单节点，也不会因为最近输出变化而串用其他邮箱。
- 接收验证码节点会优先继承邮箱会话中记录的服务来源，避免新建收码节点时 UI 默认的 Hotmail / Outlook 覆盖前面 Cloudflare/API 生成邮箱的来源。
- 同一邮箱存在多封符合条件的邮件时，Runner 会统一读取 `receivedAt/receivedDateTime/received_at/createdAt/internalDate` 等常见时间字段并按最新时间倒序；同时兼容 RFC3339、RFC1123、带时区普通日期和毫秒时间戳格式，优先提取最新一封邮件的验证码。
- 同一工作流中间即使穿插点击、延迟、切换标签页等节点，后续邮箱收码节点和表单节点仍可通过最近邮箱会话或同一 `sessionKey` 复用前面生成的邮箱。
- 邮箱节点支持发件人、主题关键词、验证码正则、等待超时、轮询间隔、API URL、Headers、Body、JSON 路径等配置。
- 发件人和主题关键词支持单个值，也支持逗号、分号、换行分隔的多个值；Runner 同时兼容 GuJumpgate 风格 `senderFilters`、`subjectFilters`、`requiredKeywords` 数组。
- 未填写发件人时，收码逻辑会优先按邮件时间字段选择最新邮件；没有时间字段时保持接口返回顺序。
- 接收验证码默认会使用邮箱会话的生成时间作为邮件时间基线，只提取生成邮箱之后到达的邮件，避免 Hotmail / Outlook 账号池复用邮箱时误拿旧验证码；节点可通过“允许旧邮件验证码”关闭该过滤，也可调整“时间过滤缓冲毫秒”。
- Cloudflare Temp Email 模式在节点面板中直接提供 `baseUrl`、`adminAuth`、`customAuth`、随机子域名、查询模式、邮件读取数量、详情兜底和读后删除；自定义 API 模式才显示 `createUrl/receiveUrl`。

### 邮箱节点内账号池管理

- Hotmail / Outlook 账号池支持：
  - 添加账号。
  - 删除账号。
  - 批量导入账号支持 `email----password----clientId----refreshToken` 和 `email----password----refreshToken----clientId` 两种四段顺序；系统按 Client ID 的 UUID 结构自动判断第三、第四段，不要求用户手工选择格式。
  - Thunderbird 公共 OAuth Client ID `9e5f94bc-e8a4-4e73-b8be-63364c29d753` 及其旧版 Client ID 会自动识别为 IMAP OAuth2，不再错误写入 Microsoft Graph 查信配置。
  - 批量导入会过滤中文/英文表头、BOM 和非邮箱行，避免把 `账号----密码----ID----Token` 或 `email----password----clientId----refreshToken` 这类表头误导入账号池。
  - 账号池管理提供“全部、未使用、已使用、禁用”分组筛选；账号详情默认折叠，批量导入和检测可用性始终位于账号列表上方。
  - 真实可用性检测：可测试 `receiveUrl` API 网关、Microsoft Graph、Outlook REST、IMAP 密码登录以及 IMAP OAuth2 `XOAUTH2` 登录并访问 INBOX。
  - 邮箱节点双击编辑并选择 Hotmail / Outlook 服务后，可直接使用当前工作流账号池管理器，完成批量导入、分组、检测和保存，不需要离开节点编辑弹窗。
  - 账号池 `receiveUrl` 测试会渲染 `{{email}}` 和 `{{sessionId}}`，其中 `sessionId` 默认取账号 `sessionId/accountId/id/email`，与真实 API 查信模板行为一致。
  - 保存 `email`、`password/appPassword`、`enabled`、`checkMethod`、`imapHost`、`imapPort`、IMAP OAuth token/client/tenant/scope/token URL、`receiveUrl`、Graph token/client、Outlook REST token/client、Outlook API Base URL/Messages URL 覆盖配置。

### 邮箱节点服务配置

- Designer“设置”页不再展示邮箱服务配置；Hotmail / Outlook 账号池、Cloudflare Temp Email 和自定义邮箱 API 都在邮箱节点编辑弹框中按服务来源配置。
- 选择 `Hotmail / Outlook 账号池` 后显示账号池管理器；选择 `cloudflare-temp` 或 `api` 后显示对应服务 JSON 配置、预设/重置和“测试邮箱 API 服务”。
- 节点服务 JSON 与生成邮箱、接收验证码字段一起保存到当前工作流节点；Runner 会优先读取节点配置，兼容旧版本遗留的工作流设置字段。
- Cloudflare Temp Email / 自定义 API 支持 JSON 配置：
  - Cloudflare Temp Email 预设：
    - `preset: cloudflare-temp-email`
    - `baseUrl`
    - `adminAuth`
    - `customAuth`
    - `domain`
    - `useRandomSubdomain`
    - `mailLimit`
    - `fetchDetails`
    - `deleteAfterRead`
  - `createUrl`
  - `receiveUrl`
  - `headers`
  - `emailPath`
  - `sessionIdPath`
  - `messagesPath`
  - `codePath`
- 自定义邮箱 API 创建邮箱返回值会优先使用 `emailPath/sessionIdPath`，也会自动兜底识别 `email`、`address`、`mail`、`data.email`、`data.address`、`addressId/address_id` 等常见字段。
- Cloudflare Temp Email / 自定义 API 配置支持“测试邮箱 API 服务”，可测试创建邮箱接口与收信接口。
- 节点编辑器提供“套用 Cloudflare 预设”按钮，可直接生成 GuJumpgate 风格的 Cloudflare Temp Email 配置模板。

### 表单节点联动

- 表单节点新增“输入值来源”：
  - 手动输入文本。
  - 邮箱节点生成的邮箱。
  - 邮箱节点接收的验证码。
  - 指定变量。
- 表单专用拾取面板也同步支持邮箱地址/验证码来源。
- 表单节点可通过 `emailSessionKey` 指定使用某个邮箱会话；留空时使用最近邮箱节点输出。
- 表单节点读取邮箱/验证码时优先使用运行变量中的邮箱会话；如果是调试或从当前节点运行，变量尚未应用但 `LastOutput` 仍是邮箱节点输出，也会从最近邮箱输出兜底取值。
- 表单节点选择邮箱地址或验证码作为输入来源时，如果找不到邮箱会话，或验证码尚未由“接收验证码”节点写入，会直接中止并返回中文错误，避免真实注册页被填入空值后难以定位。
- 表单节点新增“逐字符填入多个输入框”，用于验证码页的多格 OTP 输入：
  - selector 可指向多个验证码输入框。
  - selector 也可以指向验证码输入区域外层容器，Runner 会自动向下查找子级 `input/textarea/select/contenteditable`。
  - value 来源可选择“邮箱节点接收的验证码”。
  - 当 value 来源为“邮箱节点接收的验证码”，并且 selector 实际匹配到多个可输入元素时，Runner 会自动启用多格验证码拆分填入；只匹配单个输入框时保持单输入行为。
  - Runner 会把验证码按字符依次写入每个匹配输入框。
  - 如果验证码控件是 2 个三位输入框或类似分组输入，Runner 会优先按输入框 `maxlength` 自动分段。
  - 表单写入使用原生 value setter，并触发 beforeinput/input/change/keyup/blur 等事件，以适配 React/Vue 等受控输入框和常见 OTP 验证码组件。

### 邮箱使用周期（2026-07-30）

- 邮箱会话采用统一生命周期：`active`（生成邮箱）-> `code_received`（成功收取验证码）-> `completed`（验证码表单成功写入）。
- “接收验证码”只代表验证码已经拿到，不会提前把 Hotmail / Outlook 账号标记为已使用；只有 Forms 节点以 `email-code`、`verification-code` 或 `code` 来源成功写入并完成回读后，才会结算本次邮箱周期。
- Hotmail / Outlook 账号在生成时先标记为本次运行 `reserved`，验证码表单成功后再标记 `completed/used`。循环重新进入“生成邮箱”时会跳过本次运行已占用的账号；账号池没有新账号时明确报错，不回退重用旧账号。
- Cloudflare Temp Email、自定义 API 以及后续接入的邮箱服务都必须复用同一会话生命周期契约。服务适配器负责生成和收码，Runner 统一由验证码 Forms 成功回写触发最终完成状态。
- Runner 维护本次运行的 `__emailAddressLifecycle` 地址历史；即使 Cloudflare/API 服务异常重复返回旧地址，也会拒绝继续生成，避免循环把验证码串到上一个邮箱。
- 代码中的 `rpaDesignerEmailCodeSessionOutput` 和 `rpaDesignerCompleteEmailCodeInput` 保留了上述边界注释，后续新增邮箱服务不得在收码阶段调用账号完成逻辑。

### Runner 执行能力

- `email` 节点已接入 `executeRpaDesignerNode`。
- 生成邮箱时会输出：
  - `emailAddress`
  - 自定义邮箱变量名
  - `__emailSessions`
  - `__lastEmailSession`
  - `__lastEmailSessionKey`
- 接收验证码时会输出：
  - `emailCode`
  - 自定义验证码变量名
  - 更新后的 `__emailSessions`
  - `__lastEmailSession`
- 邮箱节点运行日志会在顶层保留关键诊断字段：`requestedProvider`、`effectiveProvider`、`requestedCheckMethod`、`effectiveCheckMethod`、`sessionId`、`filterAfterTimestamp`、`receivedAt`、`lastMessage` 邮件摘要等；完整邮箱会话仍写入变量供后续节点使用，日志压缩时不会丢失排障所需信息。
- 验证码提取支持字母数字和连字符格式（例如 `MZ5-FIJ`），邮箱节点默认使用通用正则 `(?i)(?:code|验证码|安全代码|verification|security|otp|pin|passcode)[^A-Za-z0-9]{0,40}([A-Za-z0-9]{2,12}(?:-[A-Za-z0-9]{2,12})?)|\\b([0-9]{4,8})\\b`；同时会对多个候选进行语义和长度排序，避免把邮件日期中的 `2026` 等年份误当验证码，并保留带明确标签的 4 位验证码兼容性。
- API 查信会按 `timeoutMs` 和 `pollIntervalMs` 轮询，支持按发件人、主题关键词过滤，并用 `codePath` 或 `codeRegex` 提取验证码。
- 邮箱节点的 API URL / Headers / Body 模板会在邮箱会话建立后渲染，支持在收码接口中直接使用 `{{email}}`、`{{sessionId}}`、`{{emailSession.sessionId}}` 等占位符，避免通用节点预渲染提前把邮箱会话字段清空。
- Graph / API / Cloudflare Temp Email / IMAP 共用邮件时间基线过滤；IMAP 会解析原始邮件 `Date` 头参与过滤。
- Cloudflare Temp Email 预设执行能力：
  - 生成邮箱：调用 `POST /admin/new_address`。
  - 生成邮箱路径可通过 `createPath/registerPath/newAddressPath` 覆盖；默认 `/admin/new_address` 返回 404/405 时会尝试 `/admin/register`、`/admin/address`、`/admin/addresses`，兼容不同自建 Worker 的注册接口。
  - 生成邮箱 Body 可通过 `createBody/registerBody` 覆盖或追加字段，支持 `{{email}}`、`{{localPart}}`、`{{domain}}` 模板变量。
  - 查信列表：调用 `GET /admin/mails?address=...`。
  - 邮件详情兜底：列表邮件未命中验证码时调用 `GET /admin/mails/{id}`。
  - 可选读后删除：`deleteAfterRead=true` 时调用 `DELETE /admin/mails/{id}`。
  - 支持 `x-admin-auth`、`x-custom-auth` Header。
  - 支持 `data/items/messages/mails/results/rows` 等常见列表字段归一化。
  - 支持 `mail_from/body_html/raw/original_recipient` 等 Cloudflare Temp Email 常见字段归一化。
- Hotmail / Outlook 账号池可用于生成邮箱。
- Hotmail / Outlook 账号池支持随机取号和同一次运行内顺序轮换取号，顺序策略会用运行期游标避免循环注册时一直使用第一个账号。
- Hotmail / Outlook 生成邮箱节点支持填写“指定账号邮箱/ID”，可用账号池中的 `email/id/accountId` 精确选择某个已启用账号；留空时才按随机或顺序策略取号。
- Hotmail / Outlook 账号池生成邮箱支持两种方式：
  - 使用账号池原始邮箱。
  - 生成 Outlook/Hotmail Plus 随机别名，例如 `base+trace-ab12cd34@outlook.com`；会话中保留原始 `accountEmail/mailboxEmail`，后续收码仍通过原始账号查信。
- 邮箱节点编辑器会把两种生成方式并列显示；选择 Plus 随机别名后再显示别名前缀和随机长度，避免下拉框只露出“原始邮箱”造成只有一种生成方式的误解。
- 使用 Plus 随机别名时，Graph/API/IMAP 收码会把本次生成的别名写入 `targetEmail`，如果邮件里有 `toRecipients`、`recipient`、`original_recipient` 或原始 `To/Cc/Bcc` 邮件头，会优先按目标别名过滤，避免同一邮箱账号收到多个注册流程验证码时串码。
- `checkMethod=api` 时，收码可通过账号行或节点配置中的 `receiveUrl` API 网关完成。
- `checkMethod=auto` 时，Runner 会按账号能力自动选择：
  - 账号行配置了 `receiveUrl`：走 API 网关。
  - 账号行显式选择 IMAP、配置 IMAP OAuth token，或识别到 Thunderbird 公共 Client ID：走 IMAP OAuth2。
  - 账号行显式选择 `outlook`、`outlook-rest`、`microsoft-outlook` 或配置 Outlook REST 专用 token：走 Outlook REST。
  - 账号行配置了 Graph token / refresh token：走 Microsoft Graph。
  - Hotmail / Outlook 账号池未配置 API/Graph：走 IMAP。
- Cloudflare Temp Email / 自定义 API 会强制走 API 收码路径；即使旧节点残留 `checkMethod=graph/outlook/imap`，Runner 也会兜底为 `api`，避免误去查 Outlook 账号池。
- 邮箱节点内“检测可用性”与 Runner 使用同一优先级：显式选择和上次检测成功方式优先；`auto` 会结合 API、IMAP OAuth2、Outlook REST、Graph 和密码 IMAP 能力选择真实可用方式。
- 邮箱节点内“测试邮箱 API 服务”与 Runner 复用同一套 Cloudflare 创建邮箱逻辑，支持 `createPath/registerPath` 和 `createBody/registerBody`，避免编辑器测试通过/节点运行失败的配置不一致。
- `checkMethod=graph` 时，Runner 会通过 Microsoft Graph 读取 Inbox 最新邮件并提取验证码，支持 access token 或 refresh token 换取 access token。
- `checkMethod=outlook` 时，Runner 会通过 `https://outlook.office.com/api/v2.0/me/mailfolders/INBOX/messages` 风格的 Outlook REST 接口读取最新邮件；可直接使用 access token，也可使用 refresh token + clientId 换取 access token，兼容 GuJumpgate 的 Outlook transport 思路。
- Outlook REST 的 Base URL / Messages URL / token 在账号池中配置；邮箱节点选择 Outlook REST 查信时不再显示自定义 `receiveUrl` 字段，避免与 API 网关查信混用。
- `checkMethod=imap` 时，Runner 优先使用 `imapRefreshToken + imapClientId` 换取 access token，再通过 `AUTHENTICATE XOAUTH2` 登录；未配置 OAuth 凭据时才使用 `password/appPassword` 基础登录。
- OAuth refresh token 换取 access token 时不再强制追加固定 Graph scope；scope 留空会沿用 refresh token 的原授权范围，显式配置 scope 失败时会兼容重试无 scope，并把令牌过期、Client ID 不匹配、scope 未授权等错误分类为中文提示。
- IMAP/API/Graph/Outlook REST 共用验证码提取逻辑，已支持：
  - 按发件人过滤。
  - 按主题关键词过滤。
  - 多发件人 / 多主题关键词过滤。
  - 结构化验证码字段兜底，支持 `code`、`otp`、`verificationCode`、`verification_code`、`securityCode`、`passcode` 等常见字段；也支持 `data/result/message/mail/payload` 等嵌套返回。
  - 按邮件时间字段选择最新邮件。
  - MIME encoded subject 解码。
  - `quoted-printable` / `base64` 正文解码。
  - HTML 邮件转文本后提取验证码。
- 新增后端 `DesignerEmailAccountTest` IPC，用于邮箱节点编辑器账号池真实可用性测试。
- 新增后端 `DesignerEmailServiceTest` IPC，用于邮箱节点编辑器 Cloudflare Temp Email / 自定义 API 服务测试。

### 验证

- 新增后端测试：
  - 账号池生成邮箱后，表单从邮箱会话取邮箱地址。
  - Hotmail / Outlook 账号池可生成 Plus 随机别名，并能通过会话 `accountId/accountEmail` 解析回原始账号。
  - Hotmail / Outlook 账号池顺序策略在同一次运行中按账号池顺序轮换。
  - Hotmail / Outlook 账号池可通过 `accountEmail/accountId` 精确选择指定账号，并在账号不存在或未启用时返回中文错误。
  - 本地 HTTP API 模拟收信后，邮箱节点提取验证码，表单从邮箱会话取验证码。
  - X.AI 注册类完整线性链路回归：API 生成邮箱、表单读取邮箱、中间穿插点击输出、收码节点留空发件人时按最新邮件提取验证码、后续表单读取验证码并启用多格验证码输入配置。
  - 邮箱收码接口模板回归：`receiveUrl` 中的 `{{email}}` 和 `{{sessionId}}` 会在邮箱会话可用后再渲染，避免收码 API 缺少会话参数。
  - Runner 执行入口回归：通过 `executeRpaDesignerNode` 执行邮箱收码节点时，不会走通用配置预渲染导致 `{{email}}` / `{{sessionId}}` 提前变空。
  - 邮箱会话可跨中间普通节点输出继续复用，后续收码节点留空 `sessionKey` 也能使用最近邮箱会话。
  - API 生成邮箱后，即使收码节点仍带 UI 默认的 `outlook-pool`，Runner 也会继承 session provider 并走 API 收码。
  - 表单节点可从最近邮箱 `LastOutput` 兜底读取邮箱地址或验证码，覆盖调试运行时变量尚未应用的场景。
  - 表单节点选择邮箱来源但缺少邮箱会话/验证码时会返回明确错误，不会继续填空字符串。
  - 接收验证码会自动用生成邮箱会话的 `createdAt` 过滤旧邮件，只取基线之后的验证码。
  - 接收验证码可按目标收件人/别名过滤，避免同一邮箱账号里多个验证码混用。
    - Hotmail / Outlook 别名收码已进一步收紧：接收节点默认读取 `emailAddress` 当前值，也可通过“接收邮箱变量名”绑定自定义生成邮箱输出变量；只要该变量存在有效邮箱地址，就以它为最高优先级解析最新邮箱会话，不会因导入工作流残留的 session key 退回上一轮邮箱。
    - 生成邮箱节点修改“邮箱变量名”时，工作流会沿 DAG 自动更新后续接收验证码节点的“接收邮箱变量名”，并继续迁移 Forms 等后续节点中的 `{{variables.旧变量名}}` 运行模板，不需要重复手工配置。
    - Outlook `+alias` 只允许精确匹配当前输出别名，不再把原始账号邮箱作为候选，也不会接受缺少收件人元数据的邮件；候选邮件按收件时间倒序，并只在本轮邮箱生成时间之后取最新一封。
    - 别名收码默认扩大 Graph / Outlook REST / IMAP 候选读取范围到 50 封，运行输出记录实际邮箱变量名、目标地址、邮件收件人、邮件 ID 和收件时间，便于排查多账号、多别名并行时的错配。
    - 状态：代码已完成，等待用户发布新版后用真实 Hotmail / Outlook 别名池验收；按当前协作约定，本次未自行启动软件或执行功能验收。
  - 原始 IMAP 邮件可从 `Date` 头解析时间并参与旧邮件过滤。
  - 多格验证码表单脚本会在 selector 命中外层容器时继续向下查找子级输入框。
  - 表单来源为邮箱验证码时，selector 匹配多个输入框会自动按多格 OTP 方式拆分填入，不要求用户额外开启“逐字符填入多个输入框”。
  - 表单填入脚本会补发 beforeinput 与键盘事件，覆盖依赖键盘事件推进状态的邮箱/验证码输入组件。
  - 账号池可用性测试走 `receiveUrl` API 网关。
  - 账号池 API 可用性测试会渲染 `{{email}}`、`{{sessionId}}`。
  - Cloudflare/API 服务测试走 `createUrl` + `receiveUrl` 并渲染 `{{email}}`、`{{sessionId}}`。
  - API 消息列表带时间字段时默认提取最新邮件中的验证码。
  - Microsoft Graph 本地模拟收信并提取 HTML 邮件验证码。
  - Microsoft Graph 账号池可用性测试。
  - Microsoft Graph refresh token 换取 access token 后收码。
  - Outlook REST 本地模拟收信并从 `Subject/From/BodyPreview/Body/ReceivedDateTime` 这类大写字段中提取验证码。
  - Outlook REST 账号池可用性测试。
  - `auto` 查信方式在账号同时配置 Outlook REST 和 Graph 时，账号池测试与 Runner 收码都会优先走 Outlook REST，确保节点编辑器测试与真实运行一致。
  - Designer Runner 内联流程图执行 `邮箱生成 -> 中间节点 -> 邮箱收码`，验证中间节点覆盖 `LastOutput` 后仍可通过会话继续收取验证码，并可被表单值来源读取。
  - 表单节点运行时在进入浏览器操作前解析 `email-address/email-code`，缺少邮箱会话或验证码时会直接返回中文错误，避免在真实页面上表现为无意义的选择器/输入失败。
  - `auto` 查信方式在账号同时配置 API 和 Graph 时优先测试 API 网关。
  - quoted-printable HTML MIME 邮件解码并提取验证码。
  - Cloudflare Temp Email 预设：创建邮箱、列表查信、详情兜底提取验证码。
  - Cloudflare Temp Email 预设：自定义 `/admin/register` 创建路径和 Body 模板；默认创建路径 404 时自动回退到注册路径。
  - Cloudflare Temp Email 预设：邮箱节点编辑器服务测试。
  - Cloudflare Temp Email 节点编辑器服务测试同样覆盖自定义 `/admin/register` 路径和 Body 模板。
  - API / Cloudflare / Graph 返回结构化 `code/otp/verification_code` 字段时可直接提取验证码，不再必须依赖正文文本。
  - 自定义 API / Cloudflare 创建邮箱返回 `address` 或嵌套 `data.address/data.addressId` 时，Runner 和节点编辑器测试都能自动识别邮箱与会话 ID。
  - 邮箱节点输出经过 Designer 运行日志压缩后，仍保留顶层 provider、查信方式、sessionId、邮件摘要和验证码等诊断字段，同时 `variable:__lastEmailSession` 继续以摘要形式记录，避免日志膨胀。
- 已通过：
  - `go test ./backend/...`
  - `npm run build`（frontend）

### 验证码表单输入回退（2026-07-30）

- 已修复“邮箱节点已正确识别验证码，但表单节点回读为空”的问题。
- 表单节点先保留原有 DOM setter 和 `input/change` 事件路径；当写入后的实际值为空或与期望值不一致时，Runner 会自动：
  1. 重新定位并聚焦表单控件。
  2. 通过 CDP `Input.insertText` 驱动页面受控输入组件。
  3. 若页面仍未接受文本，再使用 CDP 逐字符键盘事件输入，支持字母、数字和连字符验证码。
  4. 回读并校验实际输入值，成功后在运行输出中记录 `inputMethod`、`cdpFallbackUsed` 和 `verified`。
- 当前回退适用于 `text-field` 表单，包括配置值使用 `{{variables.emailCode}}` 模板但 `valueSource` 仍为“文本”的工作流；不会对下拉框、复选框、单选框或“读取表单值”动作启用。
- 如果 CDP 输入后仍无法回读到验证码，表单节点会明确报错“验证码已识别但未能写入输入框”，不再伪报成功，便于定位选择器或页面控件问题。

### 账号池编辑状态同步与管理（2026-07-30）

- 邮箱节点编辑弹框的 Hotmail / Outlook 账号池会读取当前工作流存储中的 `__emailAccountPoolUsage`，将运行中已经完成“接收验证码 -> Forms 成功写入验证码”的账号动态合并为“已使用”，并显示使用时间；未完成的 `reserved` / `code_received` 不会提前标记为已使用。
- 工作流最终运行状态发生变化后，仍打开的邮箱节点编辑弹框会刷新账号池状态；用户正在编辑但尚未保存的账号池内容不会被运行状态刷新覆盖。
- 账号池支持搜索邮箱、账号 ID、地址、用户名和检测错误信息；搜索与“未使用 / 已使用 / 禁用”分组可同时使用。
- 账号池增加“一键删除全部”，删除需确认，并遵循现有规则：只修改编辑内容，点击“保存账号池”后才写入工作流设置。
- 账号池卡片支持单选或多选；单个账号仍可使用“恢复未使用”，多选后可一次清除多个账号的“已使用”状态，并可清除当前选择。
- 账号池增加“删除不可用账号”，一次删除检测失败、已禁用或邮箱格式无效的账号；删除前显示数量并二次确认。
- 批量导入继续支持：
  - `邮箱----密码----client_id----refresh_token`
  - `邮箱----密码----refresh_token----client_id`

这部分只负责 Designer 编辑状态和账号池管理；账号是否真正结算仍由 Runner 的邮箱生命周期控制，只有验证码成功写入 Forms 后才进入 `completed/used`。

## 未完成

- 真实外部邮箱服务验收：
  - 目前 Microsoft Graph、API、IMAP 已有本地模拟测试覆盖。
  - 还需要用户提供或配置真实 Hotmail / Outlook / Cloudflare Temp Email 环境后，用新版客户端跑一次完整注册流程验收。
- Microsoft Graph OAuth 授权向导：
  - 当前支持账号池中保存 `graphAccessToken`，或使用 `graphRefreshToken + graphClientId` 自动换 token。
  - 后续可以做图形化 OAuth 登录/授权向导，减少手工粘贴 token 的成本。
- Cloudflare Temp Email 真实服务验收：
  - 当前已按 GuJumpgate 的 `/admin/new_address`、`/admin/mails`、`/admin/mails/{id}` 做本地模拟测试。
  - 还需要在真实自建 Cloudflare Temp Email Worker 上测试 `Admin Auth`、域名、随机子域、详情接口是否与部署版本一致。

## 推荐工作流

1. 邮箱节点：生成邮箱，`sessionKey=signup`。
2. 表单节点：输入邮箱，`valueSource=email-address`，`emailSessionKey=signup`。
3. 点击元素：提交注册。
4. 等待/切换/点击节点：进入验证码页面。
5. 邮箱节点：接收验证码，`sessionKey=signup`，配置发件人或主题关键词。
6. 表单节点：输入验证码，`valueSource=email-code`，`emailSessionKey=signup`；如果页面是多格验证码输入框，启用“逐字符填入多个输入框”并让 selector 匹配所有验证码格。
7. 点击元素：确认邮箱。
