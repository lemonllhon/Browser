# 代理核心库集成改造落地方案

## 1. 文档目的

本文档将“Xray、Mihomo、sing-box 从外部进程改为 Go 库集成”的设想，收敛为一套与当前 Trace Browser 代码结构相匹配、可以分阶段开发、测试和回滚的实施方案。

本文档不是直接改代码的任务清单，而是后续实现的技术基线。每个阶段都有明确的代码范围、验收条件和回滚边界。

### 1.1 目标

- 代理核心最终运行在 Trace Browser 主进程内，不再依赖随应用发布的 `xray`、`mihomo`、`sing-box` 可执行文件。
- 保留浏览器通过本地回环代理端点接入的方式，不改动 Chromium 的代理启动机制。
- 保留当前代理池复用、引用计数、探测引用、空闲回收、代理路由、自动切换、链式代理和浏览器实例绑定能力。
- 保持前端、Wails/IPC 方法、Profile 代理字段和 SQLite 配置格式不变。
- 支持迁移期间按内核选择运行模式，保证任何一个库集成阶段失败时可以回到当前进程模式。

### 1.2 非目标

- 不把浏览器改成直接调用 Go `http.Transport`。Chromium 仍然需要 `--proxy-server` 指向本地 HTTP/SOCKS5 端点。
- 不修改系统全局代理，不接管用户已有的 Clash Verge、系统代理或其他外部代理软件。
- 第一阶段不把 CDP `Network.setProxyOverride` 作为切换依赖。现有本地路由/切换中转已经可以在浏览器端保持固定端点。
- 不在 SQLite 中持久化引擎端口、实例 ID、引用计数或运行状态。
- 不以“所有内核都有 `Reload()` API”为前提设计第一版。热加载属于可选能力，不能阻塞基础迁移。

## 2. 当前架构基线

### 2.1 当前实际调用链

应用启动时在 `backend/app.go` 的 `startupOnce` 中创建：

- `proxy.NewXrayManager`
- `proxy.NewClashManager`
- `proxy.NewClashBridgeManager`
- `proxy.NewSingBoxManager`
- `NewProxyChainService`
- `NewProxyProbeService`
- `NewProxyMaintenanceCoordinator`

当前真正用于浏览器节点桥接的是 `XrayManager`、`ClashBridgeManager` 和 `SingBoxManager`。传统 `ClashManager` 仍然存在，但当前浏览器启动主链路使用的是 Mihomo bridge，传统 Clash 管理器主要在兼容代码和退出清理路径中出现，迁移前必须单独审计其全部调用点。

当前结构可以概括为：

```text
Profile
  |
  +-- ProxyRouteID ------------------> proxyRoutingBridge
  |                                      |
  |                                      +--> ProxyChainService
  |                                             |
  |                                             +--> XrayManager
  |                                             +--> ClashBridgeManager
  |                                             +--> SingBoxManager
  |
  +-- AutoProxySwitchEnabled --------> switchingProxyBridge
  |                                      |
  |                                      +--> 按请求选择节点
  |                                             +--> ProxyChainService / 各 Manager
  |
  +-- ProxyId / ProxyConfig ----------> 各 Manager.AcquireBridge
                                         |
                                         +--> 外部核心进程
```

### 2.2 当前桥接管理器的共同模型

`backend/internal/proxy/xray.go`、`clash_bridge.go` 和 `singbox.go` 都实现了相同的生命周期模式：

1. 根据节点配置、DNS、前置代理生成 `NodeKey`。
2. 用 `launchLocks[key]` 避免相同节点并发启动多个桥接。
3. 用 `Bridges[key]` 复用运行中的桥接。
4. 用 `RefCount` 区分浏览器长期引用和请求/探测引用。
5. 端口预留后启动外部核心，等待 `127.0.0.1:port` 就绪。
6. 引用计数归零后等待 45 秒，由 15 秒清理协程回收。
7. 通过 `cmd.Wait()` 监听外部进程异常退出。
8. `StopAll()` 在应用关闭时停止全部核心。

当前桥接对象包含 `Cmd`、`Pid`、`Port`、`Running`、`LastError`、`RefCount`、`LastUsedAt` 和 `Stopping`。迁移的核心不是删除这个模型，而是将其中的“进程状态”替换为“引擎实例状态”。

### 2.3 当前浏览器启动链路

`backend/app_instance.go` 的代理处理顺序为：

1. 读取 Profile 和最新代理池快照。
2. 如果设置了 `ProxyRouteID`，启动一个 `proxyRoutingBridge`。
3. 否则如果开启自动切换，启动一个 `switchingProxyBridge`。
4. 普通固定节点根据协议调用对应 Manager 的 `AcquireBridge`。
5. 必要时启动认证中转。
6. 将最终地址交给 `appendEffectiveProxyLaunchArgs`，生成 `--proxy-server=...`。
7. 启动独立的 Chromium 进程。
8. 浏览器退出时释放桥接引用和本地中转。

因此，库集成不需要重写 Profile 代理判断和浏览器启动参数。只要各 Manager 继续返回相同格式的本地代理 URL，上层行为即可保持不变。

### 2.4 当前路由和自动切换的关键事实

#### 代理路由

`backend/proxy_routing_bridge.go` 已经是主进程内的 HTTP 代理服务器，每个浏览器实例监听一个随机回环端口：

```text
Chrome
  -> http://127.0.0.1:<route-port>
  -> proxyRoutingBridge
  -> ProxyChainService
  -> 具体节点的标准上游或本地 SOCKS5 桥接端口
```

`ProxyChainService.ResolveProxyUpstreamWithProxies` 已经统一处理：

- `direct://`
- 标准 HTTP/HTTPS/SOCKS5
- Clash 原生节点
- sing-box 节点
- Xray 节点
- 前置链式代理
- 一次性 release 回调

迁移后不需要让路由桥直接查询某个内核对象的端口。它继续通过 `ProxyChainService` 获得标准上游 URL 和释放函数即可。这样能避免路由层绑定具体内核类型。

#### 自动切换

`backend/proxy_switch_bridge.go` 的切换桥本身也在主进程内。它在请求级别通过 `effectiveProxyURL` 选择当前节点，并在代际切换时关闭旧代连接。

因此，第一版不需要在切换时对一个长期运行的 Xray/Mihomo/sing-box 实例调用 `Reload()`。切换策略可以继续保持：

```text
新请求
  -> 读取当前节点
  -> EnginePool.Acquire
  -> 请求完成后 release

切换
  -> 更新当前节点和 generation
  -> 关闭旧 generation 的活动连接
  -> 后续请求获取新节点对应的 EngineInstance
```

这是比“停止旧引擎再重载新配置”更小、更符合现有代码的改造路径。

## 3. 必须先修正的设计假设

### 3.1 “库集成”不等于“没有端口”

Chromium 仍然只能可靠地通过代理命令行参数或本地中转端点接入。目标拓扑应为：

```text
Chrome
  -> 127.0.0.1:<ephemeral-port>
  -> 主进程内的 HTTP/SOCKS5 listener
  -> 嵌入式代理引擎
  -> 远程节点
```

消除的是外部核心进程，不是所有本地端口。端口只绑定到 `127.0.0.1`，不修改系统代理，也不影响用户已有的外部代理软件。

### 3.2 不能默认把端口配置成 `127.0.0.1:0`

当前代码使用 `reserveAvailablePort` 先保留端口，再关闭预留并启动外部进程，存在释放到绑定之间的竞争窗口。

嵌入式内核能否接收 Go 已创建的 `net.Listener`，取决于具体库 API。实现时按以下优先级处理：

1. 如果内核支持注入 listener，优先由适配器创建并移交 listener，避免端口竞争。
2. 如果内核只能接收端口号，继续使用当前端口预留、配置固定端口和就绪检查机制。
3. 只有在内核能返回真实监听地址时，才允许配置端口 `0`。

不能假定传入 `:0` 后就能从配置对象可靠地获得实际端口。

### 3.3 `recover` 不能隔离任意第三方 Panic

在调用适配器的 Go 栈上可以用 `defer/recover` 把一个同步调用的 Panic 转成引擎错误，但不能捕获第三方库在其他 Goroutine 中发生的 Panic。Go 的 `recover` 只对同一 Goroutine 的 Panic 生效。

因此：

- 适配器调用需要做同步边界保护。
- 引擎状态、端口和引用必须在 Panic 后清理。
- 不能把“每个引擎一个 Goroutine + recover”描述为进程级故障隔离。
- 如果需要真正的崩溃隔离，只能保留外部进程模式。
- 嵌入模式发布前必须增加长期运行和并发故障测试。

### 3.4 `Reload` 不是统一能力

Xray、Mihomo 和 sing-box 的实例创建、启动、停止、配置校验和重载接口并不天然一致。第一版接口不能把 `Reload` 设为所有适配器必须实现的方法。

建议将它设计为可选能力：

```go
type ReloadableEngine interface {
    Reload(ctx context.Context, spec EngineSpec) error
}
```

没有该能力时，统一采用“创建新实例 -> 验证就绪 -> 切换引用 -> 释放旧实例”的替代策略。对于当前按请求获取节点的自动切换路径，第一版直接依赖新 key 获取新实例，不需要热重载。

### 3.5 Mihomo 多实例能力是硬门槛

当前 `go.mod` 已直接依赖 `github.com/metacubex/mihomo v1.19.20`，但当前 Go 代码只使用了 Mihomo 的适配器能力，例如测速相关代码，并没有使用一个已经验证的、可创建多个独立实例并独立停止的 Mihomo 服务 API。

在引入 Mihomo 嵌入适配器前必须验证：

- 是否可以在同一主进程内创建多个互不污染的实例。
- 每个实例是否可以独立监听端口。
- 实例停止是否能释放 listener、连接、定时器和全局状态。
- 配置、日志、DNS、规则和代理选择状态是否会在实例间串扰。
- 是否支持当前版本和目标平台的 Windows/macOS/Linux 构建。
- 该 API 是否属于稳定公开 API，而不是依赖内部包或全局单例。

如果无法满足多实例和独立停止，不能用一个表面上的 `NewServer()` 包装掩盖问题。可选结论只有两个：

1. 保留 Mihomo 进程模式，并将“完全消除外部核心进程”延后到找到可行替代实现后。
2. 重新评估 Clash 节点的协议覆盖范围，用其他已验证内核承接当前实际支持的单节点能力，但不能声称保持完整 Clash 规则/策略组语义。

这个门槛必须在 POC 阶段得出结论，而不是在全量重构后才发现。

## 4. 目标架构

### 4.1 分层结构

```text
Wails / IPC / React
        |
        v
App / BrowserInstance
        |
        +--> proxyRoutingBridge
        +--> switchingProxyBridge
        +--> authenticatedProxyBridge
        |
        v
ProxyChainService
        |
        +--> XrayManager       -- 保持现有调用接口
        +--> ClashBridgeManager -- 保持现有调用接口
        +--> SingBoxManager     -- 保持现有调用接口
                         |
                         v
                 EnginePool / EngineInstance
                         |
              +----------+----------+
              |                     |
       Embedded adapter       Process adapter
       xray/mihomo/sing-box   迁移期间保留
              |
              v
       主进程内核对象 + 本地 listener
```

### 4.2 不立即把所有 Manager 合并成一个类

当前上层已经通过不同 Manager 选择协议。第一阶段不建议把所有逻辑一次性合并为一个“大一统代理管理器”，而是：

- 保留 `XrayManager`、`ClashBridgeManager`、`SingBoxManager` 的对外方法。
- 将三者内部的进程启动、就绪检查、停止和复用逻辑抽象为共同池逻辑。
- 每个 Manager 只负责协议识别、配置生成和对应适配器创建。
- 迁移完成后再评估是否需要统一 `EngineManager` 外观。

这样可以让 `ProxyChainService`、`app_instance.go`、探测和自动切换先不改调用协议，减少一次修改涉及的范围。

### 4.3 核心接口

以下是实现边界，不是要求严格采用的最终命名：

```go
type EngineStatus string

const (
    EngineNew      EngineStatus = "new"
    EngineStarting EngineStatus = "starting"
    EngineRunning  EngineStatus = "running"
    EngineStopping EngineStatus = "stopping"
    EngineStopped  EngineStatus = "stopped"
    EngineError    EngineStatus = "error"
)

type EngineSpec struct {
    Kind          string
    NodeKey       string
    Config        string
    DNSServers    string
    FrontUpstream string
    ListenHost    string
    ListenPort    int
}

type ProxyEngine interface {
    Start(ctx context.Context) error
    Stop(ctx context.Context) error
    ListenAddr() string
    Status() EngineStatus
}

type ProxyEngineFactory interface {
    New(ctx context.Context, spec EngineSpec) (ProxyEngine, error)
}

type ReloadableEngine interface {
    Reload(ctx context.Context, spec EngineSpec) error
}
```

约束：

- `ProxyEngine` 不暴露 `*exec.Cmd`、PID 或具体内核类型。
- `Start` 返回成功前必须完成配置校验和 listener 就绪验证。
- `Stop` 必须幂等，并且拥有明确的超时边界。
- `ListenAddr` 在 `Start` 成功后不可随意变化。若重载必须换端口，则必须通过新实例切换，不能修改正在被浏览器使用的地址。
- `Reload` 通过能力检测调用，不在基础接口中强制实现。

### 4.4 EngineInstance

建议用一个运行时元数据对象替代当前的 `XrayBridge`、`ClashBridge`、`SingBoxBridge` 中的进程字段：

```go
type EngineInstance struct {
    ID           string
    NodeKey      string
    Kind         string
    Engine       ProxyEngine
    ListenAddr   string
    Status       EngineStatus
    LastError    error
    RefCount     int
    LastUsedAt   time.Time
    StartedAt    time.Time
    Stopping     bool
    Generation   uint64
}
```

`ID` 是运行时唯一标识，不持久化。迁移初期可以继续把 `NodeKey` 作为上层 release key，以保持当前调用方不变；待所有 Manager 都改为实例池后，再决定是否将 ID 对外暴露。

### 4.5 EnginePool

每个协议 Manager 可以持有一个池，也可以在内部共享通用池实现。池必须提供以下行为：

| 行为 | 当前对应逻辑 | 嵌入模式实现 |
| --- | --- | --- |
| 节点复用 | `tryReuseBridge` / `registerBridge` | 根据 `NodeKey` 复用 `EngineInstance` |
| 并发启动互斥 | `launchLocks` | 保留每 key 的锁 |
| 长期引用 | `AcquireBridge` / `ReleaseBridge` | `RefCount` 加减 |
| 探测引用 | `EnsureProbeBridge` / `ReleaseProbeBridge` | 无长期引用时立即停止 |
| 空闲回收 | 45 秒 TTL、15 秒扫描 | 参数保持不变，停止引擎对象 |
| 关闭闸门 | `BeginShutdown` | 禁止新增实例和引用 |
| 全部停止 | `StopAll` | 使用 context 并发调用 `Engine.Stop` |
| 异常通知 | `OnBridgeDied` | 状态变为 `Error` 并发出相同事件 |

停止操作必须在释放锁后执行，不能在池互斥锁内调用第三方引擎的 `Stop`。

## 5. 各内核适配策略

### 5.1 Xray

当前实现位置：

- 配置解析：`backend/internal/proxy/parser.go`
- 配置生成：`backend/internal/proxy/xray.go` 的 `buildRuntimeConfig`
- 进程启动：`XrayManager.ensureBridge`
- 当前入站：`127.0.0.1:<port>` SOCKS5
- 当前链式配置：`proxySettings` 指向 `chain-front`

改造方式：

1. 保留当前 `ParseProxyNode` 和 Xray 配置生成语义。
2. 将运行时配置生成从“写临时配置文件”拆成可供库适配器使用的结构或 JSON 字节。
3. 固定 Xray Core 的具体版本，验证该版本的实例创建、配置加载、启动、停止和 listener 生命周期。
4. 为普通出口和带 `FrontUpstream` 的链式出口分别编写 adapter 测试。
5. 在确认库 API 后，再把 `exec.Command(binaryPath, "run", "-c", cfgPath)` 替换为嵌入式实例启动。

验收重点：

- VMess、VLESS、Trojan、Shadowsocks 的现有解析结果不变。
- 链式前置仍然使用标准 HTTP/HTTPS/SOCKS5 上游。
- 启动失败能返回配置错误或 listener 错误，而不是留下池内半成品实例。
- 停止后端口、连接和后台 Goroutine 均可回收。

### 5.2 sing-box

当前实现位置：

- 节点识别：`backend/internal/proxy/singbox_parser.go`
- outbound 生成：`BuildSingBoxOutbound`
- 配置生成：`backend/internal/proxy/singbox.go` 的 `buildConfig`
- 进程启动：`SingBoxManager.ensureBridge`
- 当前入站：`127.0.0.1:<port>` SOCKS5

改造方式：

1. 先选定经过验证的 sing-box library 版本和构建方式，不在文档阶段假定最终 import path 或 API 名称。
2. 以现有 `BuildSingBoxOutbound` 产物构造最小 `inbounds`、`outbounds` 和 `route` 配置。
3. 先验证单个 Hysteria2 实例启动、SOCKS5 连接和停止。
4. 再验证两个不同节点并发实例，确保端口、日志和连接状态互不干扰。
5. 最后加入链式 `detour`、TUIC、AnyTLS 和探测释放路径。

现有协议判断存在一个已知问题：`IsSingBoxProtocol` 对 YAML 形式识别了 `type: tuic`，但 URI 形式没有识别 `tuic://`。这不是库集成可以顺便忽略的问题，应在 sing-box POC 前单独补充解析测试和协议路由测试。

### 5.3 Mihomo / Clash Meta

当前实现位置：

- 协议识别和校验：`backend/internal/proxy/clash_bridge.go`
- 单节点临时配置：`ClashBridgeManager.buildRuntimeConfig`
- 进程启动：`ClashBridgeManager.ensureBridge`
- 当前行为：从 Clash YAML 中提取一个节点，生成临时单节点运行目录和 `TRACE-SELECT` 选择组。

迁移原则：

- 不能直接把当前 `ClashBridgeManager` 的 `exec.Command` 换成一个未经验证的全局 Mihomo API。
- 不能把完整 Clash 配置能力和当前“单节点临时配置”混为一谈。
- 第一版只需保持当前桥接实际支持的单节点行为，不额外承诺完整订阅规则、策略组和控制面板语义。

POC 必须至少覆盖：

1. 两个不同节点的并发实例。
2. 相同 `NodeKey` 的复用。
3. 不同 `NodeKey` 的独立端口。
4. 一个实例停止不能影响另一个实例。
5. DNS、日志和规则状态不串扰。
6. Windows、macOS、Linux 编译和运行。

任何一项失败时，Mihomo 不能进入 embedded 默认模式。

### 5.4 标准 HTTP/HTTPS/SOCKS5 和内置节点

以下路径不需要代理核心实例：

- `http://`
- `https://`
- `socks5://`
- `direct://`
- `__direct__`
- `__local__` 指向的外部/本地代理端口

`ProxyChainService` 应继续直接返回标准上游 URL。不得为了统一模型而给这些节点额外创建嵌入式核心。

## 6. 运行时模式和迁移兼容

### 6.1 分引擎运行模式

迁移期间增加内部运行模式，不暴露给普通用户，不新增数据库字段：

| 模式 | 作用 |
| --- | --- |
| `process` | 当前行为，使用外部核心进程 |
| `embedded` | 使用已通过门禁的库适配器 |
| `mixed` | 按内核分别选择，默认用于灰度和回滚 |

建议通过开发环境变量或仅开发版配置控制，例如：

```text
TRACE_PROXY_ENGINE_MODE=process|embedded|mixed
TRACE_PROXY_ENGINE_XRAY=process|embedded
TRACE_PROXY_ENGINE_SINGBOX=process|embedded
TRACE_PROXY_ENGINE_MIHOMO=process|embedded
```

正式版在所有内核通过验收前默认使用 `process` 或 `mixed`，不直接切换为全量 `embedded`。

### 6.2 兼容层原则

迁移期间保留这些 Manager 方法签名：

```text
AcquireBridge(...) (socksURL, bridgeKey, error)
AcquireChainedBridge(...) (socksURL, bridgeKey, error)
EnsureProbeBridge(...) (socksURL, release, error)
ReleaseBridge(bridgeKey)
ReleaseProbeBridge(bridgeKey)
BeginShutdown()
StopAll()
```

嵌入模式只替换这些方法内部的启动和停止实现。`ProxyChainService`、路由中转、自动切换、探测和浏览器启动可以先不感知 `ProxyEngine`。

### 6.3 失败回退

第一版不在同一个节点上自动从 embedded 透明回退到 process。原因是两个模式可能产生不同的运行时状态，自动回退容易造成重复实例、引用计数错误和请求重试不可控。

推荐策略：

- 启动前失败：清理 embedded 实例后按运行模式决定是否允许回退。
- 已有浏览器运行期间失败：标记引擎错误，路由/自动切换使用候选故障转移；固定节点通过现有 `proxy:bridge:died` 事件通知用户。
- 开发和灰度阶段可按节点或内核切回 `process` 后重新启动 Profile。
- 不恢复旧的浏览器 `--proxy-server` 到新端口，除非已经实现并验证了同端口替换或浏览器重启流程。

## 7. 生命周期设计

### 7.1 状态机

```text
New
 |
 v
Starting --失败--> Error
 |
 | listener / engine ready
 v
Running
 |
 | 引用归零 + TTL 到期 / StopAll
 v
Stopping
 |
 +--成功--> Stopped
 +--失败--> Error
```

状态转换要求：

- `Starting` 状态的实例不能返回给调用方。
- `Running` 状态必须有有效 `ListenAddr`。
- `Stopping` 状态不能被新的 Acquire 复用。
- `Error` 实例必须从可复用索引中删除，防止返回失效端口。
- 错误回调不得在池锁内执行。

### 7.2 Acquire / Release

固定节点启动：

```text
解析 Profile.ProxyId / ProxyConfig
  -> 计算 NodeKey
  -> 查找运行实例
  -> 命中且健康：RefCount++，返回本地 URL
  -> 未命中：按 key 加锁
  -> 再次查找，避免重复启动
  -> 构造 EngineSpec
  -> 创建并启动 ProxyEngine
  -> 验证 listener
  -> 放入池，RefCount=1
  -> 返回 socks5://127.0.0.1:<port>
```

释放规则保持当前行为：

- 浏览器/Profile 长期引用：`ReleaseBridge`，引用归零后等待空闲 TTL。
- 探测临时引用：`ReleaseProbeBridge`，没有其他长期引用时立即停止。
- 路由/自动切换请求：由现有 release 回调保证只释放一次。
- 任何启动失败都必须通过统一清理路径释放半成品实例、listener 和临时资源。

### 7.3 NodeKey 组成

当前 key 已经包含节点配置、部分 DNS 和前置上游。迁移后建议统一为：

```text
engine-kind
+ normalized-node-config
+ dns-servers
+ front-upstream
+ adapter-version
+ inbound-capability
```

加入 `adapter-version` 的目的是避免升级库或配置生成逻辑后错误复用旧实例。NodeKey 仍然只作为运行时缓存键，不写入 Profile 或 SQLite。

### 7.4 端口策略

- 所有内核入站继续绑定 `127.0.0.1`。
- 每个 EngineInstance 独立端口，不共享监听端口。
- 端口在实例生命周期内保持不变。
- 嵌入式引擎优先使用 listener 注入；不支持时沿用端口预留和就绪探测。
- 端口分配失败最多重试 3 次，重试逻辑不能造成旧实例泄漏。
- 端口就绪成功后才能把实例放入池并增加引用。

## 8. 与现有模块的改造边界

### 8.1 `backend/internal/proxy`

第一阶段建议新增或拆分以下职责：

| 建议文件/职责 | 内容 |
| --- | --- |
| `engine_types.go` | `EngineStatus`、`EngineSpec`、`ProxyEngine`、可选能力接口 |
| `engine_pool.go` | 通用实例池、引用计数、TTL、关闭闸门、并发启动 |
| `engine_process.go` | 迁移期间的外部进程适配器，封装当前 `exec.Cmd` 逻辑 |
| `xray_engine.go` | Xray 配置转换和 embedded adapter |
| `singbox_engine.go` | sing-box 配置转换和 embedded adapter |
| `mihomo_engine.go` | Mihomo 实例创建和独立生命周期验证后的 adapter |
| `xray.go` | 过渡期 Manager 外观和现有兼容方法 |
| `singbox.go` | 过渡期 Manager 外观和现有兼容方法 |
| `clash_bridge.go` | 过渡期 Manager 外观和现有兼容方法 |

不要求一次性按以上文件拆分。关键是让 `exec.Cmd` 不再出现在上层生命周期接口中。

### 8.2 `backend/proxy_chain_service.go`

第一版保持方法和返回值不变：

- `ResolveProxyUpstreamWithProxies`
- `ResolveChainedProxyUpstreamWithProxies`
- 上游 URL
- 一次性 release 函数

只需将 Manager 内部返回的 URL 从“外部进程 SOCKS 端口”改为“嵌入式引擎 listener 端口”。不要在本层引入具体 Xray、Mihomo 或 sing-box 类型。

### 8.3 `backend/proxy_routing_bridge.go`

第一版原则上不改路由选择算法和 HTTP CONNECT 处理。保留：

- 每个 Profile 一个本地 HTTP route listener。
- 域名、路径和国家规则匹配。
- 候选节点顺序和失败重试。
- `dialTarget` 通过 `ProxyChainService` 建立上游。
- 连接关闭后的 release。

只增加必要的运行时指标，例如当前 engine kind、instance ID 和失败阶段，不能把具体内核对象泄漏到路由选择模型中。

### 8.4 `backend/proxy_switch_bridge.go`

第一版保持自动切换算法、generation 和活动连接关闭逻辑不变。切换时不要求调用 `Reload()`：

- 当前节点仍由 switching bridge 管理。
- 新请求获取新节点的 EngineInstance。
- 旧请求使用原有 release 释放旧实例。
- 现有的请求失败重试逻辑继续工作。

只有在后续性能优化阶段，才考虑复用同一个支持 `ReloadableEngine` 的实例。

### 8.5 `backend/app_instance.go`

浏览器启动参数保持不变：

```text
--proxy-server=socks5://127.0.0.1:<engine-port>
```

或：

```text
--proxy-server=http://127.0.0.1:<route-or-switch-port>
```

继续由 `appendEffectiveProxyLaunchArgs` 清理用户配置中的冲突代理参数、PAC、QUIC 和 WebRTC 绕过设置。库集成不应改变这些安全边界。

### 8.6 `backend/app.go` 的引用映射

当前 `xrayBridgeRefs`、`clashBridgeRefs`、`singboxBridgeRefs` 是 Profile 到 bridge key 的映射。迁移后继续保留映射，值仍然可以是 NodeKey，内部再由池映射到 EngineInstance。

这样可以保留：

- Profile 启动成功后绑定引用。
- Profile 停止时释放引用。
- Profile 删除时清理引用。
- 应用关闭时清空映射。

同时修复迁移期间发现的清理遗漏：`browser_runtime_shared_state.go` 在删除运行时 Profile 时需要补充 `releaseProfileSingBoxBridge`，避免 sing-box 引用泄漏。

### 8.7 `backend/app_shutdown.go`

关闭顺序保持当前总体顺序：

1. 停止 RPA scheduler。
2. 停止探测和维护协调器。
3. 调用 `beginProxyRuntimeShutdown`，关闭各池的新增入口。
4. 停止浏览器进程。
5. 停止路由、自动切换和认证中转。
6. 并发停止各引擎池。
7. 停止 LaunchServer 和其他应用服务。

变化点：

- embedded 模式调用 `Engine.Stop(ctx)`，不调用 `taskkill`。
- process 模式仍保留当前进程树停止逻辑。
- `killResidualRuntimeProcesses` 只对迁移期间仍启用 process mode 的核心生效，不能在 embedded 模式下误杀用户自己运行的同名外部代理。
- 每个引擎停止必须有超时，单个第三方引擎卡住不能阻塞其他引擎和应用退出。

### 8.8 浏览器进程监控和残留进程清理

浏览器进程仍然是独立进程，`browser_process_monitor.go` 的 `cmd.Wait()` 不变。

需要移除或条件化的只有代理核心相关逻辑：

- embedded 模式不监听核心 PID。
- embedded 模式不把引擎状态写入浏览器 Profile 的持久运行时 JSON。
- process 模式保留旧的进程退出清理。
- 残留核心扫描必须知道当前运行模式，避免仅退出应用或用户外部代理共存时误处理。

## 9. 状态监控和错误处理

### 9.1 EngineHealthMonitor

新增一个由代理运行时统一拥有的健康监控器，而不是在每个适配器中各自创建不可控的定时器。

建议第一版每 5 秒检查：

- 实例状态是否仍为 `Running`。
- listener 是否仍然可连接。
- 引擎对象是否已返回错误状态。
- `Stopping` 实例是否超时。
- 引用计数、空闲时间和最后一次使用时间。

第一版不强制要求各内核提供流量统计 API。空闲回收继续使用引用计数和 `LastUsedAt`，流量统计作为后续优化能力。

### 9.2 错误事件

保留现有事件名：

- `proxy:bridge:failed`
- `proxy:bridge:died`

在原有字段基础上可追加：

```json
{
  "engine": "xray",
  "key": "short-key",
  "instanceId": "runtime-id",
  "status": "error",
  "error": "..."
}
```

已有前端只依赖 `engine`、`key`、`error` 时必须继续可用。引擎完整配置、密码和节点敏感信息不得进入事件或日志。

### 9.3 故障恢复策略

第一版采用“移除失效实例 + 由上层重新 Acquire”的策略：

- 路由桥：当前候选失败后继续尝试其他候选。
- 自动切换：按现有 generation 和重试规则切换节点。
- 固定节点：发出错误事件并标记 Profile 启动/运行错误；不伪造一个新的端口给浏览器。
- 探测任务：释放当前实例，按现有探测重试策略重新获取。

只有在验证了“同端口重启不会造成请求错乱”后，才允许对固定浏览器节点增加自动重建。

## 10. 配置更新和热加载

### 10.1 第一版采用新实例切换

云同步、代理编辑或订阅刷新导致节点配置变化时，不直接修改正在服务的 EngineInstance：

```text
旧配置产生旧 NodeKey
新配置产生新 NodeKey
请求新节点时创建新 EngineInstance
旧 Profile/请求释放旧实例引用
旧实例引用归零后按 TTL 回收
```

这样不依赖内核 Reload，也避免多个请求同时看到半更新配置。

### 10.2 可选 Reload

只有满足以下条件才启用 `ReloadableEngine`：

- 新配置可以在切换前完成独立校验。
- Reload 不改变 listener 地址，或可以被上层原子替换。
- Reload 失败不会破坏旧配置。
- 引擎库明确保证并发请求期间的线程安全。
- 有旧配置回滚或新实例替代路径。

第一版不为自动切换强行增加 Reload。自动切换已经是请求级获取和释放模型，新实例切换的风险更低。

## 11. 可分阶段实施路线

### 阶段 0：基线和门禁定义

范围：不改变用户行为。

工作项：

- 固定当前 `go.mod`、核心二进制版本和测试基线。
- 统计 Xray、Mihomo、sing-box 的实际协议覆盖。
- 审计 `ClashManager`、残留进程清理和备份恢复路径。
- 增加运行模式选择的设计，不先改变默认值。
- 为当前 `Acquire`、`Release`、TTL、Shutdown 和桥接事件建立行为基线。
- 补充 sing-box `tuic://` 协议判断测试。
- 修复 Profile 删除时遗漏释放 sing-box 引用的问题。

完成条件：

- `go test ./backend/internal/proxy` 通过。
- 现有代理路由和自动切换测试通过。
- 能列出每个内核的协议、链式和 UDP 支持矩阵。
- 明确 Mihomo 库的实例化 API 和版本可行性负责人。

### 阶段 1：抽取 Engine 合同，进程模式零行为变化

范围：`backend/internal/proxy` 内部重构。

工作项：

- 增加 `ProxyEngine`、`EngineSpec`、`EngineStatus` 和通用池抽象。
- 将当前 `exec.Cmd` 启动、等待、停止封装成 `ProcessEngine`。
- 让 Xray、Mihomo、sing-box Manager 继续调用旧方法，但内部先使用 ProcessEngine。
- 将端口、就绪检查、启动重试、StopAll 和错误状态统一到池逻辑。
- 保留当前事件和日志字段。

完成条件：

- 默认 process 模式行为与改造前一致。
- 现有浏览器、路由、探测和自动切换测试不需要改变业务断言。
- 池测试覆盖并发 Acquire、重复注册、引用释放、探测立即回收和关闭闸门。
- 进程模式仍可回滚，不依赖 embedded 库。

### 阶段 2：sing-box embedded POC

范围：只验证一个最小协议链路，不接管全部生产流量。

工作项：

- 选定 sing-box library 版本并确认平台构建条件。
- 实现最小 `SingBoxEmbeddedEngine`。
- 验证一个 Hysteria2 节点的启动、SOCKS5 连接、停止和端口释放。
- 验证两个实例并发运行和独立停止。
- 验证带 SOCKS5 前置的链式配置。
- 使用浏览器测试实例连接本地端点，不修改 `app_instance.go` 的参数逻辑。

完成条件：

- 可通过实际 HTTP/HTTPS 请求验证出口，而非只验证端口打开。
- 进程列表中没有新启动的 sing-box 子进程。
- 重复启动同一 NodeKey 能复用同一实例。
- POC 失败时不进入下一阶段，保留 process mode。

### 阶段 3：sing-box Manager 灰度

范围：sing-box 节点、探测、路由和自动切换。

工作项：

- `SingBoxManager` 按运行模式选择 ProcessEngine 或 EmbeddedEngine。
- 迁移 `EnsureBridge`、`AcquireBridge`、链式桥接和探测释放。
- 接入 EngineHealthMonitor。
- 验证 Hysteria2、TUIC、AnyTLS 和 YAML 节点。
- 验证 UDP 要求和 HTTP 前置拒绝逻辑仍然存在。

完成条件：

- 固定 Profile、代理路由、自动切换、单节点测速、批量测速和 IP 健康检查通过。
- embedded 与 process 模式的 `ProxyChainService` 返回 URL 类型和 release 行为一致。
- sing-box embedded 可以独立切回 process。

### 阶段 4：Xray embedded 迁移

范围：VMess、VLESS、Trojan、Shadowsocks 和链式代理。

工作项：

- 固定 Xray Core module 版本和构建标签。
- 使用现有解析器和配置生成逻辑建立 `XrayEmbeddedEngine`。
- 迁移静态 Profile、ProxyChainService、路由、自动切换和探测。
- 比较 process 与 embedded 的配置语义、TLS、WS/gRPC、DNS 和链式行为。

完成条件：

- 协议矩阵全部通过。
- 不再要求 `XrayBinaryPath` 才能在 embedded 模式启动。
- Xray 外部进程模式仍可用于回滚。

### 阶段 5：Mihomo 可行性 POC 和迁移决策

范围：先做独立性验证，再决定是否实现生产 adapter。

工作项：

- 验证当前 Mihomo 版本的公开实例生命周期 API。
- 编写两个独立实例的并发、端口、停止和状态隔离测试。
- 对比当前 `buildRuntimeConfig` 的单节点语义。
- 明确是否需要保留完整 Clash 规则/策略组能力。

决策门：

- 通过：实现 `MihomoEmbeddedEngine`，迁移单节点桥接，再做完整回归。
- 不通过：Mihomo 继续 process mode，并在发布说明中明确“完全无外部核心”目标尚未完成；不得提交一个不可靠的伪嵌入实现。

### 阶段 6：路由、切换和全量默认切换

范围：所有已通过内核门禁的协议。

工作项：

- 确认路由桥和自动切换桥只依赖 `ProxyChainService`，不直接引用具体引擎。
- 增加 EngineInstance 运行指标。
- 将默认模式从 process/mixed 切换为 embedded。
- 保留一个可诊断的 process fallback 开关，直到一个完整发布周期结束。
- 移除默认发布包中的核心可执行文件，但保留兼容代码直到回滚窗口结束。

完成条件：

- 不修改系统代理即可与外部代理软件共存。
- 浏览器实例、路由、切换、探测、云同步和关闭流程全部通过。
- 主进程退出后不存在由应用创建的代理核心子进程。
- 长时间运行测试无实例、listener、连接和 Goroutine 持续泄漏。

### 阶段 7：清理进程模式代码

只有阶段 6 完成一个完整发布周期后才能执行：

- 删除 `ProcessEngine` 和核心二进制查找逻辑。
- 删除代理核心的 `exec.Cmd`、PID、`cmd.Wait`、`taskkill` 和残留进程扫描。
- 删除未使用的 `ClashManager`，但必须先审计备份恢复和兼容路径。
- 更新构建脚本、发布目录、`bin/README.md` 和发布文档。
- 保留数据库和 Profile 配置兼容，不删除 `ProxyId`、`ProxyRouteID`、自动切换字段。

## 12. 测试和验收矩阵

### 12.1 EnginePool 单元测试

- 同一 NodeKey 并发 Acquire 只创建一个引擎。
- 不同 NodeKey 创建独立端口和实例。
- 长期引用与探测引用混合时不会提前停止。
- 探测引用释放后无长期引用时立即停止。
- 引用归零后 45 秒回收，未到期不回收。
- `BeginShutdown` 后不能创建新实例。
- `StopAll` 与并发 Acquire 不产生孤儿实例。
- 启动失败、停止失败和 Panic 后池索引一致。
- release 回调幂等，重复调用不产生负引用计数。

### 12.2 Adapter 集成测试

每个适配器至少测试：

- 配置校验失败。
- listener 启动和真实 HTTP/HTTPS 请求。
- 节点认证和 TLS 参数。
- 标准前置代理。
- 链式配置。
- 独立停止和端口释放。
- 同进程两个实例。
- 引擎异常后状态和事件。
- Windows、macOS、Linux 构建。

### 12.3 业务回归测试

- 固定 Profile 连接。
- `direct://`、标准 HTTP、HTTPS、SOCKS5。
- 代理路由 split、chain、hybrid。
- 自动切换 manual、interval、分组和失败重试。
- 单节点、批量和自动探测。
- 订阅拉取、云同步和节点配置更新。
- Profile 停止、Profile 删除、应用完整退出和仅退出应用。
- 同时运行多个浏览器 Profile。
- 与外部 Clash Verge 或系统代理同时运行。
- 浏览器启动参数只有一个有效 `--proxy-server`，并继续清理绕过参数。

### 12.4 性能和稳定性

至少收集以下指标：

- 单实例启动耗时。
- 首次请求延迟。
- 复用命中率。
- 每个引擎实例的内存增量。
- 多 Profile 并发 CPU 和内存。
- 空闲回收后的内存是否回落。
- 运行 24 小时后的实例、listener、连接和 Goroutine 数量。

库集成不能只比较“启动速度更快”。如果主进程内存、崩溃影响面或长期稳定性明显恶化，应保留 process mode 或调整目标。

## 13. 风险和应对

| 风险 | 影响 | 应对 |
| --- | --- | --- |
| 第三方库 Panic 或 fatal 行为 | 可能拖垮主程序 | 同步边界 recover、长期故障测试；不能把 recover 宣称为进程隔离；保留 process mode |
| Mihomo 全局状态 | 多节点串扰、无法独立停止 | 阶段 5 设为硬门禁，不通过则不嵌入 |
| 库 API 不稳定 | 升级困难、编译失败 | 固定版本、封装 adapter、禁止上层依赖内核类型 |
| listener 不能注入 | 端口竞争或无法获取真实端口 | 固定端口预留 + 就绪探测；必要时保留 process mode |
| Reload 失败 | 活跃请求中断 | 第一版不依赖 Reload，新旧实例按 NodeKey 切换 |
| 主进程内存增长 | 长时间运行不稳定 | 引擎状态、连接、Goroutine 和内存监控，空闲实例 TTL 回收 |
| UDP/QUIC 能力不一致 | Hysteria2/TUIC 链式失败 | 保留当前前置兼容性校验，按内核能力矩阵验收 |
| 进程清理误伤外部代理 | 用户其他代理被终止 | embedded 模式禁用代理核心残留扫描，缩小清理条件 |
| 发布包体积增大 | 安装包和构建时间增加 | 固定构建标签、比较包体积，必要时按平台裁剪能力 |
| 许可证或构建限制 | 无法发布 | 在 POC 期间确认依赖许可证、静态链接和各平台发布条件 |

## 14. 最终验收标准

只有同时满足以下条件，才可以宣布从“进程管理模式”切换为“库集成默认模式”：

1. Xray、sing-box 和 Mihomo 的可支持范围均有实际 POC 结论，未通过的范围有明确限制，而不是假设支持。
2. 浏览器、路由、自动切换、探测、链式代理和引用计数行为与当前基线一致。
3. embedded 模式运行时不调用对应核心的 `exec.Command`，不依赖对应二进制文件。
4. 每个引擎实例有独立 listener、状态、停止路径和错误事件。
5. 并发 Acquire、重复 release、空闲回收和应用关闭没有泄漏或竞态。
6. 配置更新不需要数据库增加运行时字段，旧 Profile 数据仍可启动。
7. 不修改系统代理时可以与外部代理软件共存。
8. process/mixed 模式可在发现线上问题时回滚，且回滚不会修改用户代理配置。
9. 完成 Windows、macOS、Linux 的构建和核心代理集成测试。
10. 经过至少一个完整发布周期的长时间运行和崩溃恢复观察。

## 15. 现有代码参考索引

| 主题 | 文件和符号 |
| --- | --- |
| App 初始化和 Manager 持有 | `backend/app.go`：`App`、`startupOnce` |
| Xray 管理器 | `backend/internal/proxy/xray.go`：`XrayManager`、`ensureBridge`、`AcquireBridge`、`ReleaseBridge`、`StopAll` |
| Mihomo 管理器 | `backend/internal/proxy/clash_bridge.go`：`ClashBridgeManager`、`ensureBridge`、`buildRuntimeConfig` |
| sing-box 管理器 | `backend/internal/proxy/singbox.go`：`SingBoxManager`、`ensureBridge`、`buildConfig` |
| 当前桥接字段 | `backend/internal/proxy/types.go`、`ClashBridge`、`SingBoxBridge` |
| 协议解析 | `backend/internal/proxy/parser.go`、`singbox_parser.go` |
| 统一上游解析 | `backend/proxy_chain_service.go`：`ResolveProxyUpstreamWithProxies`、`ResolveChainedProxyUpstreamWithProxies` |
| 路由中转 | `backend/proxy_routing_bridge.go`：`proxyRoutingBridge` |
| 自动切换 | `backend/proxy_switch_bridge.go`：`switchingProxyBridge` |
| 浏览器启动代理 | `backend/app_instance.go`、`backend/browser_launch_args.go` |
| Profile 引用绑定 | `backend/app.go`：`bindProfile*Bridge`、`releaseProfile*Bridge` |
| 浏览器退出释放 | `backend/app_instance.go`：`markProfileStoppedLocked`、`releaseProfile*Bridge` |
| 应用关闭 | `backend/app_shutdown.go`：`stopRuntimeServices`、`beginProxyRuntimeShutdown` |
| 浏览器进程监控 | `backend/browser_process_monitor.go` |
| 运行时 Profile 清理 | `backend/browser_runtime_shared_state.go` |
| 代理库依赖现状 | `go.mod`：当前直接依赖 Mihomo，未直接引入已验证的 Xray Core/sing-box runtime |

## 16. 当前进度记录

> 最后更新：2026-08-19。阶段 0、1、5 已完成；阶段 2 POC 完成；阶段 3 分派与回退完成（真机业务回归通过）；阶段 4 Xray embedded 完成；阶段 6 代码、发布侧与真机验收完成（默认 embedded + 发布包移除核心二进制 + 真机实例/切换/测速/健康/IP 检测/关闭流程通过、无子进程残留；路由/云同步/长时泄漏留待完整发布周期验收）。

### 阶段 0、1 结论（已完成）

- `internal/proxy` 全部 Manager 重构为 EnginePool 外观：`EnginePool`、`ProcessEngine`、`EngineSpec`/`EngineStatus`/`ProxyEngine` 合同落地，删除 `XrayBridge` 结构体与 `bridge_shutdown.go`。
- 进程模式零行为变化：默认 process，环境变量 `TRACE_PROXY_ENGINE_MODE`（process|embedded|mixed）+ 每内核 `TRACE_PROXY_ENGINE_XRAY/SINGBOX/MIHOMO`，未知值回落 process。
- 测试：`engine_pool_test.go`（fakeEngine，15 个用例）、`singbox_test.go` 池语义改写、`go test ./internal/proxy/...` 全绿。

### 阶段 2 sing-box embedded POC（已完成）

- 引入 `github.com/sagernet/sing-box v1.13.19`（含 sing、sing-mux、sing-tun、sing-vmess、smux、nftables 等新依赖；升级 zap、protobuf 等）。
- 实现 `singbox_engine.go`：`newSingBoxEmbeddedEngine`（配置校验）+ `SingBoxEmbeddedEngine`（Start/Stop/ListenAddr/Status/LastError/ExitChannel，stop 幂等）。
- 配置构建：`buildSingBoxStandardOutbound`（type=direct 时带 listen/listen_port 参数）+ outbound 字典，出口 `{tag: proxy-out}`；链式在 outbound 上追加 `detour: chain-front`。
- 解析与启动 API（v1.13 已核对）：`json.UnmarshalExtendedContext[option.Options]`（注意必须传入 `include.Context(ctx)`，否则报 "missing inbound fields registry in context"）、`box.New(box.Options{Context, Options})`、`(*Box).Start()/Close()`。
- 已知约束：
  - hysteria2/tuic/wireguard 协议需要 `with_quic` 构建标签（`include/quic.go` vs `quic_stub.go`）；`go test -tags with_quic ./internal/proxy/...` 已验证通过。
  - 与 mihomo embedded 相同：仅 TCP 中继（UDP Drop），QUIC 流量由浏览器回退 TCP。
  - 无认证 socks listener（等价 mihomo `socks.New` 无 auth）。
- 端到端测试 `singbox_engine_test.go` 全过：真实 HTTP 出口验证、SOCKS5 前置链式、双实例独立生命周期与端口释放、Stop 幂等、未知 outbound 类型拒绝。
- 验证方式：浏览器经本地端点走 socks5 出口（测试内直接发起 HTTP 请求验证出口数据，满足“实际 HTTP/HTTPS 请求验证出口”完成条件）；无子进程（embedded 不 spawn）；NodeKey 复用由 EnginePool 承担（池测试覆盖）。
- 依赖冲突处理：`go mod tidy` 曾报 `google.golang.org/genproto/googleapis/rpc/errdetails` ambiguous import（旧 monolith v0.0.0-20210602131652 vs 拆分模块）；将 monolith 升级到 v0.0.0-20260818201246-1b0934165a6f（拆分后版本，已移除 googleapis 子树）解决。
- 回归：`go test ./...` 仅剩 6 个既有失败（RPA 邮箱相关，已在 HEAD 通过 git worktree 复现确认与本次改动无关）。

### 阶段 3 sing-box Manager 灰度（已完成，待真机业务回归）

- `SingBoxManager` 模式分派已在 `buildEngine`：`engineModeFor(EngineKindSingBox)` 返回 embedded 时构造 `SingBoxEmbeddedEngine`，失败回退 process（`resolveBinary` + `NewProcessEngine`）。
- 关键修复：`box.New` 从 `Start()` 移到 `newSingBoxEmbeddedEngine` 构造阶段。原因：无 `with_quic` 构建时 hysteria2/tuic 的 outbound 构造器仍注册但返回 `ErrQUICNotIncluded`，失败只发生在 `box.New`；构造期失败让 buildEngine 把"协议不可用"识别为 adapter unavailability 并正确回退 process，而不是运行时启动错误。
- 模式解析器新增 `resetProxyEngineModesForTest()`（仅测试用），使 `t.Setenv` 后能重新读取环境变量。
- 新测试 `singbox_manager_embedded_test.go`：
  - 启动类（with_quic 构建下运行）：EnsureBridge 启动 inbound、proxyId 解析、Acquire 复用/引用计数/StopAll 回收、链式配置、Probe 立即释放、StopAll 停端口。注意 sing-box 节点全是 QUIC 协议，本地无法起真实服务器，故用 `net.Dial` 验证监听存在（真实流量已由引擎层 socks outbound 测试覆盖）。
  - 回退类（无 with_quic 构建下运行）：hy2 节点 → embedded 拒绝 → 回退 process → 断言二进制查找错误，证明回退路径真实执行。
  - HTTP 前置 + UDP 节点拒绝（两种构建都运行）。
  - `TestBuildSingBoxOutboundAllProtocols`：hy2/hysteria2/tuic/anytls URI + YAML 全协议解析。
  - `TestBuildSingBoxStandardOutboundSchemes`：socks/http 前置 outbound 构建与鉴权字段。
- 构建条件确认并落地：sing-box embedded 必须 `with_quic` 构建标签（hy2/tuic/wireguard）。已在全部应用构建入口添加：
  - `scripts/build-wails3-windows.ps1`（正式 Windows 构建）
  - `bat/dev.bat` 与 `build/config.yml`（dev 构建）
  - `Taskfile.yml` linux/darwin 构建
  - `publish/linux/publish-linux.sh`、`publish/mac/publish-mac.sh`（`GOFLAGS="-tags=with_quic"`）
  - 说明：无 tag 构建中，sing-box embedded 对任何合法 sing-box 节点都回退 process（产品节点全部是 QUIC 协议）。
- EngineHealthMonitor（§9 规划）未单独实现：pool 的 onDied/ExitChannel 机制已等效承载实例异常通知，`OnBridgeDied` 回调已接入。
- 待办（需要真机）：固定 Profile、代理路由、自动切换、单节点/批量测速、IP 健康检查在 embedded 模式下的端到端回归。

### 阶段 4 Xray embedded 迁移（已完成）

- 固定依赖：`github.com/xtls/xray-core v1.260327.0`（要求 go >= 1.26，go.mod 已升级；本地 go1.25 自动切 toolchain go1.26.6，CI 用 `go-version-file: go.mod` 自动适配）。与 sing-box v1.13.19 / mihomo 无依赖冲突。
- 实现 `xray_engine.go`（从 stub 替换为真实现）：
  - 配置生成与 process 模式共用：`buildRuntimeConfig` 重构，提取 `buildXrayConfigJSON(outbound, frontOutbound, port, dnsServers, logFile)` 纯函数；空 logFile 时 `loglevel: none` 全静默，非空保留原有文件日志。
  - 内存解析链：`serial.DecodeJSONConfig` → `conf.Config.Build()` → `core.New` → `Start/Close`（v25 无 FromJSON，配置从 reader 解码）。
  - 必须 `_ import "github.com/xtls/xray-core/main/distro/all"`：core 的 app/protocol/transport 全部靠 init() 注册，漏掉会报 `*proxyman.InboundConfig is not registered`。
  - 与 sing-box/mihomo 不同：Xray 协议（vmess/vless/trojan/ss）全内置无构建标签；socks inbound `udp: true` 原生支持 UDP 中继；HTTP/HTTPS 前置对 TCP 类节点合法（无 UDP 拒绝逻辑）。
- 新测试：
  - `xray_engine_test.go`：真实流量中继（socks outbound 本地服务器）、proxySettings 链式、双实例独立生命周期、Stop 幂等、未知协议拒绝、DNS 配置接受。
  - `xray_manager_embedded_test.go`：EnsureBridge 启动、proxyId 解析、Acquire 复用、socks5/HTTP 前置链式、Probe 立即释放、StopAll、vmess/vless/trojan/ss 协议矩阵 smoke（无 XrayBinaryPath）、解析失败 surface。
- 完成条件核对：协议矩阵全过 ✓；embedded 模式不再要求 `XrayBinaryPath` ✓（测试未设置二进制路径）；process 模式保留可回滚 ✓。
- 说明：Xray embedded 的"构造失败→回退 process"路径与 sing-box 共享同一 `buildEngine` 结构（已由 sing-box 测试覆盖）；manager 可达的合法节点 embedded 均能构造，回退实际仅对配置 bug 生效。

### 阶段 5 Mihomo 可行性 POC 与决策（已完成，门禁通过）

- `mihomo_engine.go`：真 embedded 实现 `MihomoEmbeddedEngine` + `mihomoBridgeTunnel`（TCP relay、UDP Drop、`nat.New()`）+ `proxyAsDialer`（`C.Proxy` 不实现 `C.Dialer`，链式需包装）。
- 关键踩坑记录：
  - `init()` 必须调 `inbound.SetAllowedIPs([]netip.Prefix{0.0.0.0/0, ::/0})`：空 lanAllowedIPs 会让 socks accept 循环关闭所有连接。
  - `ParseProxy` 前必须 `delete(node, "dialer-proxy")`。
  - 必须 `_ "github.com/metacubex/mihomo/dns"`。
  - mihomo HTTP outbound `HttpOption` 支持 `tls`/`sni` 字段。
- 端到端测试 `mihomo_engine_test.go` 全过：直连中继、SOCKS5 前置链式、双实例独立生命周期/端口释放、HTTP 前置+UDP 节点拒绝、Stop 幂等。
- 决策门结论：通过，可进入生产 adapter 阶段（阶段 5 的“实现 MihomoEmbeddedEngine”已完成）。
- 遗留：mihomo embedded 仅 TCP（UDP Drop），作为已知限制记录，浏览器 QUIC 回退 TCP 可接受。

### 阶段 6 路由、切换和全量默认切换（代码与发布侧已完成，待完整发布周期验收）

- 依赖纯净性：`proxy_routing_bridge.go` 的 `resolveSelectionUpstream` 原本就只调用 `app.resolveProxyUpstream/resolveChainedProxyUpstream`（ProxyChainService 包装）✓；`proxy_switch_bridge.go` 的 `effectiveProxyURL` 原本直接分派三个 Manager（约 50 行与 ProxyChainService 重复的代码），已重构为 `app.resolveProxyUpstreamWithProxies`（新增兼容包装），自动切换桥现在也只依赖 ProxyChainService。ProxyChainService 仍是唯一的引擎分派实现。
- 引擎运行指标：`EngineInstance` 已具备 `ID/NodeKey/Kind/ListenAddr/Status/LastError/RefCount/LastUsedAt/StartedAt/Stopping`，`EnginePool.snapshot()` 提供监控/测试读取；无需新增字段。
- 默认模式切换：`engine_mode.go` 默认已从 process 切换为 embedded——全局 `TRACE_PROXY_ENGINE_MODE` 为空/未知 → Mixed，每内核默认 embedded；`TRACE_PROXY_ENGINE_MODE=process` 仍是诊断回退开关（保留至回滚窗口结束）。新增 `engine_mode_test.go` 三个用例（默认 embedded、process 开关、每内核覆盖）。
- 发布包移除核心可执行文件（保留兼容代码与本地诊断工具）：
  - `bat/build.ps1` [8/8] 不再复制 `bin/` 到 `build/bin/bin`（改为清理残留）。
  - `.github/workflows/publish-windows.yml` 删除 "Verify runtime binaries" 步骤与 staging 中 runtime 复制；`publish/installer.nsi` 删除 SecRuntime 段（卸载清理保留，兼容旧安装残留）。
  - `bat/publish.ps1` 删除 `Assert-RuntimeHashes` 与 staging runtime 复制。
  - `publish/linux/publish-linux.sh`、`publish/mac/publish-mac.sh` 删除 runtime 函数、校验与 `bin/` 组装；`--skip-runtime-verify` 参数移除。
  - `tools/runtime/*`、`publish/runtime-sources.json`、`publish/runtime-manifest.json` 阶段 6 保留（仅本地 process 诊断）；**阶段 7 已整体删除**（`bin/`、`tools/runtime/`、两个 manifest、`publish-macos.yml` 的 verify 步骤、`publish-public.ps1` 的 `-SkipRuntimeCheck` 校验与参数）。
- 注意（阶段 6 回滚窗口语义，阶段 7 后不再适用）：`TRACE_PROXY_ENGINE_MODE=process` 在新发布包（无核心二进制）下会报"未找到可执行文件"。
- 真机验收（2026-08-19，dev 版 `-tags with_quic`，仓库根开发数据）全部通过：
  - 订阅导入 37 节点（clash-yaml 格式，hysteria2/vless 走 Mihomo embedded）；单节点测速（387ms ok）、批量测速（bridge 串行化）、批量 IP 健康检测（6/6 passed）、IPPure 批量 IP 检测（6/6 status=200，风险补充 ippure/ipwhois 成功）。
  - 手动切换（ProxySwitch 出口更新正常）、实例启动使用代理池（`--proxy-server=http://127.0.0.1:3236` 引擎桥）、实例关闭无残留。
  - 全程无 xray/sing-box/mihomo 子进程（embedded 生效）；探针桥"立即回收"正常；优雅退出（退出请求 → 清理完成 2.2s）后无残留进程、无残留端口。
  - 观察到的引擎链路：检测/探针/IPPure 走 Mihomo embedded 桥（`EnsureProbeBridge`，设计如此）；节点流量走桥接引擎（xray/sing-box/mihomo 按协议/格式分派）。
  - 验证期间临时使用 `TRACE_BROWSER_SKIP_UPDATE_CHECK` 环境变量关闭前端自动更新弹框干扰（`CheckAppUpdate` 短路返回"已跳过更新检查"）；真机验收完成后该控制已删除，恢复为始终检查（生产代码无该开关）。
  - 完成条件缺口：路由（proxy routes）、云同步、长时间运行泄漏检查未在本次真机覆盖；代理池/固定 Profile、切换、测速、健康/IP 检测、关闭流程均已覆盖。
- 阶段 6 完成条件中剩余的"路由、云同步、长时间运行泄漏"与完整发布周期验收合并，在真实发布版本上验收；验收通过后再进入阶段 7 进程模式代码清理。

### 阶段 7 清理进程模式代码（已完成）

> 说明：阶段 7 原计划要求阶段 6 完成一个完整发布周期后再执行；用户于 2026-08-19 真机验收通过后指示提前进入并执行完毕。

- 删除 `ProcessEngine`（`engine_process.go`）与三个管理器的核心二进制查找（`resolveBinary`/`resolveEnvPath`/`runtimePlatformDirs`、`XRAY_BINARY_PATH`/`SINGBOX_BINARY_PATH`/`MIHOMO_BINARY_PATH`/`CLASH_META_BINARY_PATH` 环境变量）。
- 删除代理核心的 `exec.Cmd`、PID、`cmd.Wait`、`taskkill`/`stopProcessTree`（`proxy/sysproc_*.go`）与 mihomo 版本兼容校验（`verifyMihomoCompatibleBinary` 系列）。
- 删除未使用的 `ClashManager`（`clash.go`）及其调用点：`app.go` 字段/初始化/Config 刷新、`app_shutdown.go` 的 `StopAll` goroutine 与 `BeginShutdown`、`app_backup_ops.go` 备份恢复路径（已审计：`ClashProfile` 无实现者，备份路径仅需同步回收桥接管理器）。
- 模式解析整体删除（`engine_mode.go` + `engine_mode_test.go`）：`TRACE_PROXY_ENGINE_MODE` 与每内核开关不再存在，三管理器 `buildEngine` 直接构造 embedded 引擎。
- 残留进程扫描（`residual_processes_*.go`）：不再匹配 `<root>/bin/` 下的运行时；保留 `chrome\` 浏览器残留清理与旧版本孤儿代理进程（命令行含 root 路径）防御清理，不 spawn 任何新进程。
- 配置：删除 `BrowserConfig.ClashBinaryPath/XrayBinaryPath/SingBoxBinaryPath`（`ChromeBinaryPath` 属浏览器内核，保留）。
- 测试：删除 `TestMihomoVersionTextDetection`、`TestMihomoBridgeStartsWithoutDownloadingPerNodeGeoIP`、`TestSingBoxManagerEmbeddedFallbackToProcess`；移除 `forceXrayEmbeddedMode/forceSingBoxEmbeddedMode` 及所有 env 开关调用（默认即 embedded）。
- 发布侧：删除 `bin/`（含 `README.md` 与平台目录）、`tools/runtime/`、`publish/runtime-manifest.json`、`publish/runtime-sources.json`；`publish-macos.yml` 删除 "Verify Darwin runtime binaries" 步骤；`publish-public.ps1` 删除 runtime 清单快照校验与 `-SkipRuntimeCheck` 参数；`publish-linux-docker.ps1` 的换行修复循环不再遍历 `tools/runtime/*.sh`；`publish/installer.nsi` 卸载时 `RMDir /r "$INSTDIR\bin"` 保留（兼容旧安装残留）。
- 文档：`publish/linux/README.md`、`publish/mac/README.md`、`docs/macos-release-process.md` 更新（runtime 相关描述改为已删除）。
- 保留（兼容要求）：数据库与 Profile 配置字段（`ProxyId`/`ProxyRouteID`/自动切换字段）不动；`apppath` 对 `bin` 的路径特例保留（旧安装兼容）。
- 回归：`go vet ./backend/...` 干净；默认构建与 `-tags with_quic` 构建通过；`go test ./backend/internal/proxy/...` 双套全绿（见下节验证）。

### 待办

- 阶段 3/6 收尾（需完整发布周期）：完整发布版本上验收——浏览器实例、路由、切换、探测、云同步、关闭流程全部通过、无残留子进程、长时间运行无泄漏；真机本次已覆盖实例/切换/探测/关闭（无残留），路由与云同步待补。
- 阶段 7 发布周期复验：阶段 7 代码在真实发布版本上回归（embedded 构建、发布包无核心二进制、升级自旧版本无孤儿进程）。

### 阶段 8 Mihomo v1.19.30 嵌入强化（自动化完成）

#### 目标和边界

- 继续使用 `ClashBridgeManager -> EnginePool -> MihomoEmbeddedEngine` 作为唯一所有权链，不引入完整 Mihomo executor、规则引擎、controller、TUN 或外部进程回退。
- Manager 公开方法与浏览器拿到的 `socks5://127.0.0.1:<port>` 契约保持不变。
- Chromium 的 `--disable-quic` 与 WebRTC 防泄漏参数保持不变；SOCKS UDP 先作为桥接能力开放，不在本阶段改变浏览器流量策略。
- 完整 Clash 配置仍按单节点桥接处理；多节点选择、规则和策略组不在本阶段实现。

#### TDD 和验证路线

- TDD mode：`off`；Decision：`skipped`；采用最小实现后专项回归，不要求严格 RED/GREEN。
- 每个切片必须通过 `go test ./backend/internal/proxy -count=1`。
- 阶段完成前必须通过：
  - `go test ./... -count=1`
  - `go test -tags with_quic ./backend/internal/proxy/... -count=1`
  - `go vet ./backend/...`
  - `go test -race ./backend/internal/proxy -run Mihomo -count=1`（平台工具链支持时）

#### 8.1 生命周期与资源所有权

- `MihomoEmbeddedEngine` 串行化 `Start/Stop`，启动失败也必须关闭端口预留、listener、最终 proxy 和前置 proxy。
- 每个 engine 持有独立运行 context、活动 TCP 连接集合与 wait group；`Stop` 取消拨号、关闭活动连接并有界等待 relay 退出。
- 测速临时创建的 `C.Proxy` 在成功、失败和取消路径都显式 `Close()`。
- 验证：启动失败资源释放、活动连接被 Stop 中断、Stop 幂等、双实例互不影响、重复测速无资源累积。

#### 8.2 协议能力矩阵与配置验证

- Clash/Mihomo 识别由 YAML 解析结果驱动，禁止仅凭任意正文包含 `type:` 误判。
- 维护单一的 embedded capability 判定：已知 Mihomo outbound、是否要求 `server/port`、是否支持 UDP、链式前置限制。
- `ValidateClashNativeConfig` 除结构检查外调用 `adapter.ParseProxy` 做实际构造验证并立即关闭，未知或当前构建不可用的协议在启动前返回明确错误。
- 明确拒绝有多个 `proxies` 且没有可确定单节点的配置，避免静默选择错误出口；订阅导入负责拆成单节点后再进入桥接。
- 验证：VLESS XHTTP、TrustTunnel、OpenVPN、Snell、GOST Relay、ShadowQUIC 的配置构造 smoke；未知类型、缺字段、多节点和链式 UDP 负例。

#### 8.3 每引擎 DNS

- 不修改 Mihomo 的 `resolver.DefaultResolver` / `ProxyServerHostResolver` 全局变量，避免多实例串扰。
- 从代理记录 `DnsServers` 或单节点 Clash DNS 中提取安全的 nameserver 列表，构造每引擎 Mihomo resolver。
- 通过 `adapter.WithDialerForAPI` 注入 resolver-aware direct dialer；有前置代理时，前置节点负责最终节点服务器的拨号，DNS 行为保持链式边界一致。
- 无有效自定义 DNS 时继续使用 Mihomo `SystemResolver`；不启用 fake-ip、固定 DNS listen、rule-set 或完整 Clash DNS 策略。
- 验证：自定义 DNS 实际收到代理服务器域名查询、不同 engine resolver 隔离、无配置回落系统解析、无 fake-ip 串扰。

#### 8.4 SOCKS UDP relay

- TCP 与 UDP 在同一 loopback 端口分别创建 `socks.New` 和 `socks.NewUDP` listener。
- `mihomoBridgeTunnel` 按客户端源地址维护有界 UDP association，调用最终 `C.Proxy.ListenPacketContext`，转发请求并将响应通过 `UDPPacket.WriteBack` 返回。
- association 在 engine Stop、空闲超时、读写错误时关闭；不复用 Mihomo 全局 tunnel/NAT，保持实例隔离。
- HTTP/HTTPS 前置代理继续拒绝 UDP-only 最终节点；SOCKS5 前置只有在其 UDP 能力通过端到端测试后才承诺 UDP 链式。
- 验证：SOCKS5 UDP ASSOCIATE 数据报、DNS echo/STUN 风格变源端口回包、Stop 回收 UDP listener/association、双实例隔离、TCP 回归。

#### 架构复核与完成条件

- Ownership：Mihomo 资源只由 `MihomoEmbeddedEngine` 持有，Manager/Pool 不持有 kernel 类型。
- Dependency direction：协议解析和能力判断留在 `internal/proxy`，backend service 仅消费标准 upstream。
- Retirement：UDP Drop 实现、无效 DNS 参数路径和字符串式误判在替代实现验证后删除，不保留双路径。
- 阶段完成需要自动化全绿；真实公网协议互操作、路由、云同步和长时间运行仍进入发布周期验收，不以本地 smoke 代替。

#### 完成记录（2026-08-27）

- 生命周期：`Start/Stop` admission 串行化；cleanup 异步且受每个调用方 context 约束；listener、活动 TCP、UDP association、proxy/front、DNS transport 和端口预留均归 engine 清理。并发 Stop、Close 阻塞、忽略 context 的 Dial 均有回归测试。
- 协议：结构化识别 Clash YAML/JSON；单节点调用 Mihomo `ParseProxy` 真构造验证；多节点 map/顶层数组明确拒绝；HTTPS 保留 TLS；新增 VLESS XHTTP、Snell v5、GOST Relay、TrustTunnel 构造 smoke。
- DNS：每 engine 独立 Mihomo resolver，通过 `WithDialerForAPI` 注入；自定义 DNS 实际收到代理服务器域名查询；双 engine resolver 隔离和 IPv6 DoT/DoH 地址测试通过；兼容 Mihomo nameserver fragment 参数（如 `https://223.6.6.6/dns-query#h3=true`），同时继续拒绝依赖完整 proxy registry 的无键代理选择 fragment；未写 Mihomo 全局 resolver。
- UDP：同一 loopback 端口启用 SOCKS TCP+UDP；association 按客户端源地址复用、上限 256、空闲 2 分钟；真实 SOCKS5 UDP ASSOCIATE -> UDP echo -> 变源地址回包及 Stop 回收通过。UDP 外层协议的前置链式仍在启动前拒绝；TCP MASQUE/OpenVPN/TrustTunnel 按配置放行。
- 自动化证据：默认与 `with_quic` Mihomo/Clash 专项均通过；`go test -race ./backend/internal/proxy -run "Mihomo|Clash" -count=20`、`go test -race -tags with_quic ./backend/internal/proxy/... -run "Mihomo|Clash" -count=10`、非 race 专项 100 轮均通过；OpenVPN/ShadowQUIC/TrustTunnel 等 adapter 构造在 race 下重复 20 轮通过。
- 压力验证发现并修复端口预留只占 TCP、可能选中 UDP 已占用端口的问题；`portReservation` 现同时保留同一 TCP+UDP 端口，双协议预留/释放 race 测试 1000 轮通过。一次无界 1000 轮全连接测试耗尽 Windows 13,977 个动态 TCP 端口并产生 14,506 个 TIME_WAIT，确认属于测试机端口池上限；端口自然回收后上述有界压力全部通过，不修改系统动态端口策略。
- 未覆盖：公网 OpenVPN/ShadowQUIC/TrustTunnel 等真实服务互操作仍需要可用节点凭据和服务端，不读取用户持久化代理数据，也不以本地构造 smoke 代替公网互操作。按用户要求，本轮未扩展到非 Mihomo backend/全仓 race。
