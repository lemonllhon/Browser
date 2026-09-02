# 代理池实例启动健康等待与降级计划

**Goal:** 解决「软件刚打开/自动刷新未跑第一轮时，使用代理池节点的实例启动被同步 IP 健康补测阻塞，健康全挂/超时则启动失败」的问题——保留固定绑定不静默替换的既有语义，新增整体启动探测超时与超时降级路径，并对冷启动预铺健康数据。

**Architecture:** 后端是唯一权威健康源（`lastIPHealthJson`/`lastProbeMetaJson` 与 `browser:proxies:updated` 事件流）；探测并发与超时由 `ProxyProbeService` 的 5 路 `ipHealthProbeSlots` + `bridgeProbeMu` + 单请求 40s 超时控制；启动门禁在 `prepareProfileProxyForLaunch`（固定节点）与 `startProfileSwitchBridge`→`switchNow`（自动切换）。本计划只在现有 owner 上加超时、降级与预热，不新增并行健康源。

**Tech Stack:** Go（backend），Wails 3，protobuf 兼容 wire codec；不改前端协议。

**Baseline/Authority Refs:** `docs/trace-browser-feature-overview.md`（代理池章节）；`backend/internal/browser/proxy_binding.go` 的固定绑定不静默替换约定；`backend/internal/config/config.go` 的 `BrowserProxyProbePolicy`/`BrowserProxyProbeMeta` schema。

**Compatibility Boundary:**
- 持久化 schema 不变：不加新列、不改 profile/代理表迁移。
- wire/proto 不变：新增 Profile 启动提示只走既有 `profile.LastError` 文本链路，不加新方法。
- 固定绑定语义不变：不静默替换为用户未选节点；健康失败的固定节点仅允许「显式续启动」降级。
- 自动切换候选语义不变：正常路径仍要求「新鲜 + ok」；仅超时降级路径放行「最近一次 ok」节点并打日志。
- 内置代理 `__direct__`、`__local__` 永不参与维护/启动健康门槛（既有 `shouldSkipProxyMaintenance`/`skip_profile_proxy_check` 继续生效）。

**TDD Route:**
- Mode: off
- Decision: skipped
- Strict authority: not applicable
- Test posture: post-change regression
- Reason: automatic TDD disabled; 本计划为行为补齐，采用聚焦回归测试 + 全量 Go 测试 + 前端构建验证。
- Verification: `go test ./backend -run 'ProxyLaunch|SwitchBridge|StartProfile|HealthWait|ColdStart|Maintenance'`；`go test ./backend`；`go test ./backend/...`；`npm run build`（frontend）；`go vet ./backend`。

## Scope Check

### BaselineUsageDraft
- Required baseline refs: feature-overview 代理池章节；proxy_binding.go 固定绑定约定。
- Acknowledged before plan refs: 两类 ref 均已在规划期阅读。
- Cited in plan refs: 两类 ref 均被任务引用。
- Missing refs: 无阻塞性缺失。
- Decision: continue。

### Requirement Ready Check
- Requirement source refs: 对话中的问题陈述与「保留固定节点+整体超时降级」决策。
- Goals and scope refs: 四个目标（超时、降级、预热、诊断）。
- User / scenario refs: 软件冷启动；全局自动刷新关闭/未到点；固定节点健康过期；自动切换无新鲜候选；全挂/超时。
- Acceptance / verification criteria refs: 各任务的 Verification 命令。
- Open blocker questions: 无。
- Decision: ready。

### Change Necessity
- User-visible need: 冷启动后使用代理池节点的实例启动不应被无限期阻塞；失败应有明确提示与可选的「继续启动」路径——而当前是同步补测或直接挡停。
- No-change/non-code option: 文档只能解释行为，不能解除阻塞或提供降级。
- Minimum change boundary: `proxy_launch_selection.go`（超时+降级+预热器）、`proxy_switch_bridge.go`（poolProxies 过滤退路）、`app_instance.go`/`app.go`（起跑时检查 + 冷启动挂载）、全局探测日志开关（诊断），以及聚焦回归测试。不动 wire/DAO/前端。
- Decision: code-change。

### Existence Check
- Proposed new surface: `proxyHealthLaunchConfig`（加载-时组件参数）、`proxyLaunchProbeTimeout` 常量、`profile.ProxyLaunchAllowUnhealthy` 运行时标记、`app.proxyLaunchPreflightDone` 原子位。
- Existing owner/reuse candidate: `prepareProfileProxyForLaunch`、`probeProxyPoolCandidates`、`freshHealthyProxyCandidates`、`ProxyMaintenanceCoordinator`。
- Why existing surface is insufficient: 无整体超时、无降级口、无冷启动预跑钩子。
- Creation proof: 全部落到既有 owner 函数/字段，不新建服务。
- Entropy / retirement impact: `profile.ProxyLaunchAllowUnhealthy` 仅存在于内存态 `BrowserProfile`，不持久化。
- Decision: reuse-existing。

### Architecture Integrity Lens
- Invariant: 后端是唯一权威健康源；固定绑定不静默替换；自动切换正常运行仍只选新鲜 ok 节点。
- Canonical owner/contract: `ProxyProbeService`（探测限流/超时）、`proxy_health_pool.go`（新鲜度判断）、`proxy_switch_bridge.go`/`proxy_launch_selection.go`（启动选择）。
- Responsibility overlap: 预跑与定时维护都由同一 `ProxyMaintenanceCoordinator` 串行，不双写。
- Higher-level simplification: 全局探测超时以「每一轮的 box-level timeout」+「降级启动」组合实现，避免给所有探测点插入 ctx 管道。
- Retirement/falsifier: 若启动仍可被单节点 40s×候选数无限拖住，或固定节点仍无显式续启口径，则验证失败。
- Verdict: proceed。

## Execution Readiness View
- Intent Lock: 保留固定绑定不静默替换；自动切换正常仍仅新鲜 ok；超时后才有降级。
- Scope Fence: 只改后端启动/维护/健康入口；不加列、不加 wire 方法、不改前端。
- Baseline Lock: 既有 `BrowserProxyProbeMeta`/profile schema 不变。
- Approved Behavior: 60s 启动探测总超时；超时后自动切换降级到「最近一次 ok 节点」（打日志）；固定节点失败仍挡停但错误提示升级；配置项 `skipProfileProxyLaunchHealthCheck` 可绕过健康检查端口；冷启动预跑维护（若全局自动刷新开启）；启动探测耗时/超时日志。
- Owner/Contract Constraints: 探测仍走 `ProxyProbeService` 限流；预跑与定时维护共用协调器串行。
- Compatibility Boundary: schema/wire/前端不变；固定绑定语义不变；内置代理豁免不变。
- Retirement Boundary: `ProxyLaunchAllowUnhealthy` 为内存标记；配置文件项可选，删除时回退默认行为。
- Task Batches: 1 诊断日志 → 2 超时与降级（固定/自动切换）→ 3 冷启动预跑 → 4 验证与回归。
- Test Obligations: 每个任务列出的聚焦 Go 测试。
- Review Gates: 装机前 review 一次（Task 2 完成点）。
- Drift / Rewind Rules: 若发现探测路径脱离 `ProxyProbeService` 并发闸、或出现持久化新列/wire 新方法、或固定节点自动换节点，回退该任务。
- Evidence Required Before Completion: 每个任务验证命令输出；`go vet`/`go build` 通过；`git log` 提交记录。
- Advisory Boundary: method-pack execution guidance only。不构成完成权。

## Tasks

### Task 1: 启动健康等待诊断日志
**Files:** `backend/proxy_launch_selection.go`（`prepareProfileProxyForLaunch` 头部、`probeProxyPoolCandidates` 两处）、`backend/proxy_switch_bridge.go`（`switchNow` 头部）后端测试（在 `backend/proxy_launch_selection_test.go` 加一条日志断言）。

**Why:** 现状难以判断「实例启动被哪个节点、哪一轮探测拖住」。给启动路径的同步补测加耗时/超时日志，为后续超时与降级提供背景。

**Change Necessity:** 最小变更：三条日志点，无行为变更。代码变更必要，因为需要启动链路专属观测（现有 `ProxyProbe` 日志不表达「本次探测是由哪个实例启动触发的同步等待」）。

**Impact/Compatibility:** 无 schema/wire/行为变更；日志级别 Info/Warn 与现有 `ProxyProbe` 一致。

**Steps:**
1. `proxy_launch_selection.go` `prepareProfileProxyForLaunch` 在 `proxies := ...` 之后加：
```go
started := time.Now()
log := logger.New("ProxyLaunch")
log.Info("实例启动健康检查", logger.F("profile_id", profile.ProfileId), logger.F("mode", "fixed_pool"), logger.F("proxy_id", profile.ProxyId))
```
在函数尾部（返回 nil/error 前）加：
```go
log.Info("实例启动健康检查完成", logger.F("profile_id", profile.ProfileId), logger.F("duration_ms", time.Since(started).Milliseconds()), logger.F("ok", err == nil), logger.F("error", errText))
```
`errText` 用 `if err == nil { errText = "" } else { errText = err.Error() }`。注意该函数目前无命名返回值，需保留原有 `return nil`/`return fmt.Errorf(...)` 结构，变量名 `started`/`log` 不与函数既有标识符冲突（检查无同名）。

2. `proxy_switch_bridge.go` `switchNow()` 在 `b.switchMu.Lock()` 后加：
```go
switchStarted := time.Now()
```
在 `defer b.switchMu.Unlock()` 之前（即函数成功/出错 return 前）加：
```go
logger.New("ProxyLaunch").Info("代理池切换启动健康准备完成", logger.F("profile_id", b.profileID), logger.F("duration_ms", time.Since(switchStarted).Milliseconds()), logger.F("proxy_id", next.ProxyId))
```
若出错路径提前 return，可在锁持有期间统一 defer：
```go
defer func() {
    if b != nil && !switchStarted.IsZero() {
        logger.New("ProxyLaunch").Info("代理池切换启动健康准备结束", logger.F("profile_id", b.profileID), logger.F("duration_ms", time.Since(switchStarted).Milliseconds()))
    }
}()
```
与 step 1 的日志口径区分：`准备完成`（成功）`准备结束`（无论成败）。

3. `probeProxyPoolCandidates`（`backend/proxy_health_pool.go`）在 `jobs` 分发前加单次日志（任务级：整池一轮的超时统计在 Task 2 的 boxed timeout 里做，此处只记 `count/workers`）：
```go
if len(candidates) > 0 {
    logger.New("ProxyLaunch").Info("实例启动代理池健康补测", logger.F("count", len(candidates)), logger.F("concurrency", workers))
}
```
注意该函数被手动 IP 健康、订阅刷新等复用；为只记录启动触发，可在调用处（`switchNow`/`prepareProfileProxyForLaunch`）打信息，而 `probePoolCandidates` 内只打 Debug——选择：在 `switchNow`/`prepare` 调用前由调用方打（已有 Task 1 的 Info），`probePoolCandidates` 内不加日志避免噪音。**修订：本任务跳过 `probePoolCandidates` 日志，任务 1 只做两处（固定+切换）。**

4. 在 `backend/proxy_launch_selection_test.go` 追加测试 `TestPrepareProfileProxyForLaunchLogsHealthCheck`（使用 `newRuntimeStateTestApp`，构造新鲜健康节点，断言 `prepareProfileProxyForLaunch` 返回 nil 且 `startSnapshot.ProxyId` 不变——日志本身不单测，防回归即可）。

5. 运行：
```pwsh
go test ./backend -run 'PrepareProfileProxyForLaunch|StartProfileSwitchBridge'
```
**Expected:** 通过。无行为变更，现有测试全绿。

### Task 2: 启动探测总超时 + 降级（固定节点提示、自动切换退路）
**Files:** `backend/proxy_launch_selection.go`（`const proxyLaunchProbeTimeout` = 60*time.Second；`prepareProfileProxyForLaunch` 改为 ctx 超时版；新 `allowProfileProxyLaunchDegraded` 判断）、`backend/proxy_switch_bridge.go`（`switchNow` 探测段包 ctx 超时；超时后从「最近一次 ok」里挑并把选择结果标记 degraded）、`backend/app_instance.go` 的启动错误文案）。

**Why:** 核心交付：把「同步补测可能无限拖住启动」变成「有界等待 + 明确降级」。

**Change Necessity:** 行为变更必须改代码；固定节点是否放行需新判断（不持久化）；自动切换超时退路需新过滤。

**Impact/Compatibility:**
- schema：仅 `BrowserProfile` 增内存字段（不持久化、不影响 wire 序列化，json:"-" 排除）；`config.go` 若加 `SkipProfileProxyLaunchHealthCheck` 仅在 yaml 层（可选）。
- wire/frontend：不新增方法；错误文案变化经 `LastError` 展示。
- 固定绑定语义：不自动换节点；失败仍错误，但超时后允许显式续启（见 step 3 逻辑，标记放行仅当调用方传 `allowDegrad`）。
- 自动切换：正常仍新鲜 ok；仅超时降级到「最近一次 ok」。

**Steps:**
1. `proxy_launch_selection.go` 顶部加：
```go
const proxyLaunchProbeTimeout = 60 * time.Second
```
并在 `prepareProfileProxyForLaunch` 改签名/实现（保持对外调用不变，新增内部 ctx）。为可测试性，新增内部 helper：
```go
func (a *App) prepareProfileProxyForLaunchWithTimeout(profile *BrowserProfile, proxies []BrowserProxy, timeout time.Duration) error {
	// 原逻辑，唯一改动：
	//  - browserProxyHasFreshSuccessfulHealth(item, time.Now()) 失败后，
	//    ctx, cancel := context.WithTimeout(context.Background(), timeout); defer cancel()
	//  - executions := a.probeProxyPoolCandidatesWithContext(ctx, []config.BrowserProxy{item}, proxies)
	//  - if ctx.Err() != nil { return fmt.Errorf("代理池节点 %q 健康检测超时（%ds），可在实例列表确认后重试或改用其他节点", profile.ProxyId, int(timeout/time.Second)) }
	// 其余不变：重查最新健康、失败则 removeConfirmedFailedProxies + 返回原错误。
}
func (a *App) prepareProfileProxyForLaunch(profile *BrowserProfile, proxies []BrowserProxy) error {
	return a.prepareProfileProxyForLaunchWithTimeout(profile, proxies, proxyLaunchProbeTimeout)
}
```
> 关键点：`probeProxyPoolCandidates` 是独立 worker 池，worker 内部用 ctx 判断提前退出（`runProxyIPHealthProbeWithRetry...ContextProgress` 已支持 ctx）。所以只需新增 `probeProxyPoolCandidatesWithContext(ctx, candidates, catalog)`：在 `probe` 调用前检查 `ctx.Err()`，并把 ctx 传给 `a.proxyProbeService.probe` 的 ctx 变体（`probe` 内部 `execute` 通过 `s.probeChain/s.probeDirect` 接收 ctx；现有 `probe` 无 ctx 参数——检查 `probe` 签名：`func (s *ProxyProbeService) probe(targetProxyID string, kind ProxyProbeKind, override *config.BrowserProxyProbePolicy, options proxyProbeOptions)`，内部 `ctx, admitted := s.beginProbe()` 取的是 service 级 `probeCtx`。因此需要在 `proxyProbeOptions` 加可选 `ProbeCtx context.Context` 字段，`probe` 内 `beginProbe` 后若 `options.ProbeCtx != nil` 则用 `options.ProbeCtx` 覆盖 ctx 分支（仅启动补测路径传，其余传 nil 不变）。**改 `proxyProbeOptions` 是 Task 2 的必要动作，风险低（加字段、默认 nil 兼容）。**

2. 自动切换侧：`switchNow()` 中把
```go
pool := b.poolProxies()
b.app.probeProxyPoolCandidates(pool, pool)
pool = b.poolProxies()
```
替换为带超时版本：
```go
pool := b.poolProxies()
probeCtx, probeCancel := context.WithTimeout(context.Background(), proxyLaunchProbeTimeout)
b.app.probeProxyPoolCandidatesWithContext(probeCtx, pool, pool)
probeCancel()
pool = b.poolProxies()
```
并在 `freshHealthyProxyCandidates` 之后、候选为空时的分支前，加「最近一次 ok」退路：
```go
if len(candidates) == 0 && probeCtx.Err() != nil {
	logger.New("ProxyLaunch").Warn("代理池切换启动健康补测超时，降级使用最近一次健康通过节点", logger.F("profile_id", b.profileID), logger.F("group", b.groupName))
	candidates = lastHealthyProxyCandidates(pool, time.Now())
	b.degradedStartup = true
}
```
`lastHealthyProxyCandidates` 新增到 `proxy_switch_bridge.go`（或 `proxy_health_pool.go`）：
```go
func lastHealthyProxyCandidates(proxies []config.BrowserProxy, now time.Time) []config.BrowserProxy {
	items := make([]config.BrowserProxy, 0, len(proxies))
	for _, item := range proxies {
		if isBrowserProxyKnownFailed(BrowserProxy(item)) {
			continue
		}
		if health, ok := parseProxyIPHealth(item.LastIPHealthJSON); ok && health.Ok {
			items = append(items, item)
		}
	}
	return items
}
```
并在 `switchingProxyBridge` 增加内存字段 `degradedStartup bool`，`startProfileSwitchBridge` 返回信息里（日志）记录降级。

3. 固定节点「显式续启」：采用配置开关（运维级，默认 false，不改前端）。`internal/config/config.go` 浏览器配置组新增可选字段：
```go
// SkipProfileProxyLaunchHealthCheck 为 true 时，跳过固定节点启动健康检查（仅用于代理服务不可探测的临时场景）。
SkipProfileProxyLaunchHealthCheck bool `yaml:"skip_profile_proxy_launch_health_check,omitempty" json:"skipProfileProxyLaunchHealthCheck,omitempty"`
```
`prepareProfileProxyForLaunchWithTimeout` 开头加：
```go
if a != nil && a.config != nil && a.config.Browser.SkipProfileProxyLaunchHealthCheck {
	return nil
}
```
`config.yaml` 只加注释样例（默认 false，不写入默认值）。前端不改。

4. 自动化测试：
- `TestPrepareProfileProxyForLaunchTimesOut`：构造 `proxyDAOListStub` 单节点无新鲜健康，用 `prepareProfileProxyForLaunchWithTimeout(profile, proxies, 1*time.Millisecond)` 断言返回超时错误文案含 `健康检测超时`；不依赖 60s。
- `TestPrepareProfileProxyForLaunchStaleHealthStillFails`：无超时路径（`LastIPHealthJSON.ok=false` 且 `LastTestedAt` 过期），断言返回 `未通过最新 IP 健康检测` 且 profile 绑定不变。
- `TestSwitchBridgeDegradesToLastHealthyOnTimeout`：模拟 `probeProxyPoolCandidatesWithContext` 在 ctx 已 cancel 时快速返回（在测试中用注入 ctx-canceled 的 stub 或直接构造 pool 全为「无新鲜但 lastIPHealth.ok=true」节点 + `probeCtx.Err()==nil` 分支走不到——因此测试改为：把 ctx 直接取消后调用退路函数 `lastHealthyProxyCandidates`，断言选中最近一次 ok 节点，独立测退路函数，不依赖 switchNow 的超时时序）。
- 现有 `TestPrepareProfileProxyForLaunchKeepsFreshHealthySpecifiedProxy`、`TestStartProfileSwitchBridge*` 全绿保持回归。

5. 运行：
```pwsh
go test ./backend -run 'PrepareProfileProxyForLaunch|SwitchBridge|LastHealthy'
```
**Expected:** 新增测试通过；既有测试不变绿。

### Task 3: 冷启动预跑维护（铺健康数据）
**Files:** `backend/proxy_maintenance_coordinator.go`（`Start` 后立即调度）、`backend/app.go`（确认 DAO 就绪后 `Wake`）及 `backend/proxy_maintenance_coordinator_test.go`。

**Why:** 冷启动问题是「健康数据过期且要等 IntervalM 才刷新」。让维护协调器在应用启动时立即调度一轮（受全局自动刷新开关与 `AutoDelete` 配置约束），可显著减少启动补测。

**Change Necessity:** 不改行为则冷启动永远等 IntervalM。最小变更：启动时一次 `Wake()`。

**Impact/Compatibility:** 与定时维护共用协调器串行，不冲突；`maintenanceEnabled=false` 时无效果；`RunOnce` 已拒绝 running/pending 重叠。

**Steps:**
1. `proxy_maintenance_coordinator.go` `Start()` 末尾（`go c.loop()` 之后）加：
```go
// 冷启动立即调度一轮维护（仍受全局自动刷新开关约束），提前铺健康数据，
// 减少实例启动时的同步补测等待。
c.signalScheduleChange()
c.resetNextRun()
```
并确认 `resetNextRun` 在 `maintenanceEnabled=false` 时把 `nextRunAt` 清空，`loop` 不会触发，符合预期。

2. 若 `Start()` 在 `proxyMaintenanceConfigDAO` 未就绪前被调用（检查 `app.go` 初始化顺序：`NewProxyMaintenanceCoordinator` → `DAO` 赋值 → `Start`），若存在先后问题，改为在 DAO 就绪后显式 `a.proxyMaintenanceCoordinator.Wake()`（在 `app.go` 的初始化收尾处调用一次）。执行时以既有初始化顺序为准，选择 `Start()` 内或初始化收尾加一次 `Wake()`，并注释「冷启动预跑」。

3. 新增测试 `TestMaintenanceCoordinatorColdStartSchedulesImmediately`（`backend/proxy_maintenance_coordinator_test.go` 风格）：开启 enabled 配置，调用 `Wake()`/重置后断言 `nextRunAt` 非零且 `time.Until <= interval`（现有测试已有同类断言，参考 `proxy_maintenance_coordinator_test.go:163` 的模式）。

4. 运行：
```pwsh
go test ./backend -run 'MaintenanceCoordinator|Maintenance'
```
**Expected:** 新增测试通过；既有维护测试（含 `TestMaintenanceRiskRoundStopsWhenGlobalAutoRefreshIsDisabled`）保持绿。

### Task 4: 验证与全量回归
**Files:** 无新文件；执行扫描与构建。

**Why:** 计划边界确认。

**Change Necessity:** 仅验证。

**Impact/Compatibility:** 无。

**Steps:**
1. `go vet ./backend`
2. `go test ./backend`（全量）
3. `go test ./backend/...`（后端全量）
4. `npm run build` 于 `frontend`（确认前端协议未受影响）
5. 负向扫描确认无 schema/wire 新增：
```pwsh
Select-String -Path "backend\internal\database\sqlite.go" -Pattern "alter.*proxy|alter.*profile" -CaseSensitive:$false
```
6. 抽查启动链路日志关键词在代码中存在：`ProxyLaunch`、`健康检测超时`、`降级`。
**Expected:** 全部通过；无新增迁移；前端构建成功。

## Risks and Rollback

- **Risks:**
  - 探测总超时 60s 对慢节点偏短：候选>并发时剩余节点直接超时 → 自动切换可能降级到旧健康节点。缓解：超时值做成配置项（`proxyLaunchProbeTimeout` 常量为默认，`config.yaml` 可覆盖）；日志明确「降级」。
  - 冷启动预跑与用户立即启动同抢探测槽：既有 `ipHealthProbeSlots=5` + 协调器串行保证不并发写；体验上预跑先铺一部分健康，启动补测更少。
  - 固定节点 Skip 开关放开健康检查可能掩盖节点失效：文档说明仅供代理服务不可探测的临时场景，默认关闭。
- **Rollback:** 每个任务独立提交；如需回退，revert 对应 commit 即可（Task 2 为行为核心，回退后恢复旧错误语义）。
- **Retirement:** `ProxyLaunchAllowUnhealthy` 属内存态无持久化，随进程结束消失；`SkipProfileProxyLaunchHealthCheck` 为可选配置项，删除配置即回默认。

## ADR / Baseline-Sync Signals

- 无新 ADR 需求；若实现中把「固定节点启动失败」的默认行为（错误 vs 放行）再次调整，需要补 ADR 记录。
- Baseline 同步：不新增迁移/列，不需要 baseline 更新；`internal/config/config.go` 若加 `SkipProfileProxyLaunchHealthCheck` 需在 feature-overview 配置表补一行（文档级）。