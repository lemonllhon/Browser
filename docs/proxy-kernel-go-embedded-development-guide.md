# 代理内核 Go 嵌入开发指南

本文说明 Trace Browser 当前代理内核的管理方式、三大内核的 Go 库嵌入结构，以及开发、调试、测试和扩展时必须遵守的边界。

本文描述的是当前实现。代理内核从外部进程迁移到 Go 库的历史、阶段决策和验收记录见 [proxy-engine-library-migration-plan.md](./proxy-engine-library-migration-plan.md)。

## 1. 当前状态

Trace Browser 当前使用三套代理内核，全部编译进主程序并运行在同一 Go 进程内：

| 内核 | Go 依赖 | 当前 Manager | Embedded Engine |
| --- | --- | --- | --- |
| Xray Core | `github.com/xtls/xray-core` | `XrayManager` | `XrayEmbeddedEngine` |
| Mihomo | `github.com/metacubex/mihomo` | `ClashBridgeManager` | `MihomoEmbeddedEngine` |
| sing-box | `github.com/sagernet/sing-box` | `SingBoxManager` | `SingBoxEmbeddedEngine` |

版本以 [go.mod](../go.mod) 为准。当前基线为 Go 1.26、Mihomo v1.19.30、sing-box v1.13.19 和 Xray Core v1.260327.0。

当前不存在以下运行路径：

- 外部 `xray`、`mihomo`、`sing-box` 子进程
- 代理内核二进制查找和下载
- `ProcessEngine`
- `TRACE_PROXY_ENGINE_MODE` 或每内核 process fallback
- 旧 `ClashManager`

`ClashBridgeManager` 是 Mihomo Manager 的历史命名。它管理的是 Mihomo embedded engine，不是旧 Clash 子进程。

## 2. 架构总览

```text
Browser startup    Probe / HTTP client    Route / Switch / Source
       |                    |                       |
       v                    v                       v
 app_instance.go      http_client.go        ProxyChainService
       |                    |                       |
       +--------------------+-----------------------+
                            |
                 +----------+-----------+
                 |          |           |
                 v          v           v
            XrayManager  ClashBridge  SingBoxManager
                            Manager
       |          |           |
       +----------+-----------+
                  |
             EnginePool
                  |
             EngineSpec
                  |
       +----------+-----------+
       |          |           |
       v          v           v
 XrayEmbedded  MihomoEmbedded  SingBoxEmbedded
    Engine         Engine          Engine
       |          |           |
       +----------+-----------+
                  |
          socks5://127.0.0.1:<port>
```

关键所有权边界：

- `ProxyChainService` 是链式代理、route、switch 和 source upstream 的共享构造入口，但不是当前所有调用场景的唯一分派点。
- Manager 负责节点识别、配置转换、NodeKey 和公开 acquire/release API。
- `EnginePool` 负责实例复用、引用计数、端口分配、重试、空闲回收和 shutdown admission。
- Embedded Engine 负责具体内核实例、listener、连接和内核资源的生命周期。
- 浏览器启动和直接探针当前仍各自调用三个 Manager；route/switch/source 调用方通过标准 upstream URL 和 release 函数解耦内核类型。

主要代码：

- [proxy_chain_service.go](../backend/proxy_chain_service.go)
- [engine_types.go](../backend/internal/proxy/engine_types.go)
- [engine_pool.go](../backend/internal/proxy/engine_pool.go)
- [xray.go](../backend/internal/proxy/xray.go)
- [clash_bridge.go](../backend/internal/proxy/clash_bridge.go)
- [singbox.go](../backend/internal/proxy/singbox.go)

## 3. 应用初始化

应用完成配置和数据库初始化后创建三个 Manager：

```go
a.xrayMgr = proxy.NewXrayManager(cfg, a.appRoot)
a.clashBridgeMgr = proxy.NewClashBridgeManager(cfg, a.appRoot)
a.singboxMgr = proxy.NewSingBoxManager(cfg, a.appRoot)
```

初始化入口见 [app.go](../backend/app.go)。每个 Manager 创建一个独立 `EnginePool`，并启动自己的空闲回收循环。

三个 Pool 不共享实例 map。相同 NodeKey 只在同一种内核内部复用。

## 4. 统一 Engine 契约

### 4.1 EngineSpec

`EngineSpec` 是 Manager 到 Engine 的统一构造参数：

```go
type EngineSpec struct {
    Kind          string
    NodeKey       string
    Config        string
    DNSServers    string
    FrontUpstream string
    ListenHost    string
    ListenPort    int
}
```

字段语义：

| 字段 | 含义 |
| --- | --- |
| `Kind` | `xray`、`mihomo` 或 `singbox` |
| `NodeKey` | Pool 缓存和引用计数键，不持久化 |
| `Config` | 当前单节点原始配置 |
| `DNSServers` | 当前代理记录的 DNS 配置；并非三内核都使用 |
| `FrontUpstream` | 链式代理前置节点的标准 upstream URL |
| `ListenHost` | 当前固定为 `127.0.0.1` |
| `ListenPort` | Pool 分配的本地端口 |

NodeKey 必须包含会改变流量行为的所有输入。Xray 和 Mihomo 当前包含节点、DNS 和前置 upstream；sing-box 包含节点和前置 upstream。

### 4.2 ProxyEngine

```go
type ProxyEngine interface {
    Start(ctx context.Context) error
    Stop(ctx context.Context) error
    ListenAddr() string
    Status() EngineStatus
}
```

契约要求：

- `Start` 返回时 listener 已可用。
- `Stop` 必须幂等。
- `ListenAddr` 在启动成功后不可变化。
- Engine 不向上层暴露内核对象、PID 或子进程类型。
- Engine 构造失败或启动失败时应释放已经创建的资源；Mihomo 已完整实现该边界，Xray/sing-box 当前仍存在 `EngineError` 后 Stop 可能不执行内核 Close 的缺口。

当前 `ReloadableEngine` 和 `EngineExitNotifier` 是可选接口。三个实际 embedded engine 当前均未实现 reload，也没有主动意外退出通知。

## 5. EnginePool

`EnginePool` 是三内核共享的实例管理实现。

### 5.1 获取实例

Manager 调用：

```go
socksURL, err := pool.acquire(spec, pin, factory)
```

执行顺序：

1. 检查 shutdown admission。
2. 根据 NodeKey 尝试复用健康实例。
3. 获取该 NodeKey 的启动锁，避免重复启动。
4. 同时预留一个 TCP+UDP loopback 端口。
5. 调用 factory 构造 embedded engine。
6. Pool 调用 `Start`，最多重试三次。
7. 注册实例并返回 `socks5://127.0.0.1:<port>`。

端口预留实现位于 [xray.go](../backend/internal/proxy/xray.go)。虽然文件名属于 Xray，这个 `portReservation` 是整个 proxy package 的共享实现。它同时占用同一 TCP 和 UDP 端口，避免 Mihomo TCP listener 启动后才发现 UDP 端口已被占用。

预留端口在 Engine 真正绑定 listener 前释放，因此这是冲突预检，不是 socket handoff。Engine 启动仍必须处理释放后发生的竞争并允许 Pool 换端口重试。

### 5.2 引用语义

| API | 引用行为 | 释放行为 |
| --- | --- | --- |
| `AcquireBridge` | `RefCount + 1` | 调用 `ReleaseBridge` 后等待空闲 TTL |
| Manager `AcquireChainedBridge` | 只增加最终 engine 引用 | 调用对应 Manager 的 `ReleaseBridge` |
| Service `ResolveChainedProxyUpstream*` | 先持有前置引用，再持有最终引用 | 组合 release 先释放最终、再释放前置 |
| `EnsureProbeBridge` | 临时 pin | release 后引用归零则立即停止 |
| `EnsureBridge` | 不增加长期引用 | 允许后续空闲回收 |

默认参数：

- 空闲 TTL：45 秒
- 清理扫描：15 秒
- 启动重试：3 次
- Engine Stop context：8 秒；Mihomo 有界响应，Xray/sing-box 不是硬性耗时上限

调用方拿到 release 后必须在 HTTP client、浏览器或 route 真正停止后调用。不能只释放 URL 而继续持有连接。

### 5.3 Shutdown admission

退出流程先调用每个 Manager 的 `BeginShutdown()`。Pool 关闭 admission 后：

- 拒绝后续所有 acquire，包括复用已有实例。
- 已在运行的实例仍可被 StopAll 获取并停止。
- 探针不能在 StopAll 快照之后注册新 engine。

## 6. 协议识别和内核分派

共享链路构造入口为 [proxy_chain_service.go](../backend/proxy_chain_service.go)。浏览器启动的 [app_instance.go](../backend/app_instance.go) 和直接探针的 [http_client.go](../backend/internal/proxy/http_client.go) 当前保留相同的独立分派。共同顺序如下：

| 输入 | 处理方式 |
| --- | --- |
| `direct://` | 返回空 upstream，不启动内核 |
| 结构化 Clash YAML/JSON 或 `clash://` | Mihomo |
| `hysteria2://`、`hysteria://`、`hy2://`、`tuic://`、`anytls://` | sing-box |
| `vmess://`、`vless://`、`trojan://`、`ss://` 等 | Xray |
| `http://`、`https://`、`socks5://` | 直接作为标准 upstream |

Mihomo 判断先于 sing-box 和 Xray。因此 Clash YAML 中的 `type: hysteria2`、`type: tuic` 或 `type: anytls` 走 Mihomo，而相应分享链接通常走 sing-box。

Mihomo 识别必须基于解析后的 YAML/JSON 结构，不能恢复为字符串搜索 `type:`。配置验证会：

1. 解析单节点结构。
2. 检查 capability 表中的已知类型和 `server/port` 要求。
3. 拒绝包含多个节点的配置，避免静默选错出口。
4. 调用 Mihomo `adapter.ParseProxy` 真构造并立即 `Close`。

能力表位于 [mihomo_capabilities.go](../backend/internal/proxy/mihomo_capabilities.go)。新增 Mihomo 类型时必须同步更新该表和构造 smoke 测试。

## 7. Xray Embedded

实现文件：

- [xray.go](../backend/internal/proxy/xray.go)
- [xray_engine.go](../backend/internal/proxy/xray_engine.go)
- [parser.go](../backend/internal/proxy/parser.go)

构造链路：

```text
Xray 分享链接
        -> Xray outbound map
        -> buildXrayConfigJSON
        -> serial.DecodeJSONConfig
        -> conf.Config.Build
        -> core.New
        -> instance.Start
```

关键实现点：

- `_ "github.com/xtls/xray-core/main/distro/all"` 负责通过 `init()` 注册协议和传输。
- 本地 SOCKS inbound 固定指向 `proxy-out`。
- SOCKS inbound 设置 `udp: true`。
- 链式代理通过 `proxySettings.tag = chain-front`。
- Xray 协议不依赖 `with_quic` 构建标签。

Xray DNS 支持：

- 带非空 `dns.nameserver` 的 Clash DNS 块，可附加 `fallback`
- 逗号分隔服务器列表
- 纯 IP DNS
- DoH `https://`

当前 Xray 配置转换会过滤 `tls://` DoT。不要假设三内核 DNS 支持范围一致。

## 8. Mihomo Embedded

实现文件：

- [clash_bridge.go](../backend/internal/proxy/clash_bridge.go)
- [mihomo_engine.go](../backend/internal/proxy/mihomo_engine.go)
- [mihomo_capabilities.go](../backend/internal/proxy/mihomo_capabilities.go)
- [mihomo_dns.go](../backend/internal/proxy/mihomo_dns.go)
- [mihomo_udp.go](../backend/internal/proxy/mihomo_udp.go)

Mihomo 当前不是完整 Mihomo runtime。项目只使用：

- `adapter.ParseProxy` 创建单个 outbound
- `listener/socks.New` 创建 TCP SOCKS listener
- `listener/socks.NewUDP` 创建 UDP SOCKS listener
- 自定义 `mihomoBridgeTunnel` 转发 TCP/UDP
- `adapter.WithDialerForAPI` 注入 DNS dialer或前置代理

当前不启用：

- 完整 executor
- rule engine 和 proxy group
- provider 自动更新
- controller API
- TUN
- sniffing
- 完整 Clash DNS runtime
- 多节点配置选择

### 8.1 生命周期

`MihomoEmbeddedEngine` 持有：

- TCP listener
- UDP listener
- 最终 `C.Proxy`
- 可选前置 `C.Proxy`
- 每 engine DNS resolver cleanup
- 活动 TCP 连接集合
- UDP association map
- engine context 和 wait group

`Start` 和 `Stop` 通过 lifecycle mutex 协调。Stop 会：

1. 关闭 admission 并取消 engine context。
2. 关闭 TCP/UDP listener。
3. 关闭活动 TCP 连接和 UDP association。
4. 并发触发最终 proxy 和前置 proxy 的 `Close`。
5. 等待 relay 和 association 退出。
6. 清理 DNS transport 和端口预留。

Stop cleanup 在独立 goroutine 中执行，每个调用方可用自己的 context 有界等待。cleanup 未完成时禁止重新 Start。

### 8.2 DNS

配置了节点 DNS 时，Mihomo 会创建每 engine 独立 resolver；没有有效自定义 DNS 时走 Mihomo 系统解析路径。实现不会写入 Mihomo 全局变量：

- `resolver.DefaultResolver`
- `resolver.ProxyServerHostResolver`

支持的 nameserver scheme：

- `udp://`
- `tcp://`
- `tls://`
- `http://` / `https://`
- `quic://`
- `system://`

支持 IPv4、括号 IPv6、自定义端口和键值 fragment，例如：

```yaml
dns:
  proxy-server-nameserver:
    - https://223.6.6.6/dns-query#h3=true
```

`#h3=true` 会进入 Mihomo `NameServer.Params`。无等号的 `#proxy-name` 依赖完整 proxy registry，轻量 embedded 模式会明确拒绝。

只读取以下 DNS 字段：

- `proxy-server-nameserver`
- `default-nameserver`
- `nameserver`

不读取 fake-ip、fallback、nameserver-policy、rule-set 或固定 DNS listen。这些属于完整 Mihomo runtime，不应注入单节点 bridge。

### 8.3 UDP

Mihomo TCP 和 UDP listener 共用同一 loopback 端口。

UDP association 行为：

- 按 SOCKS 客户端源地址复用。
- 每 engine 上限 256。
- 空闲超时 2 分钟。
- Stop、读写错误或 context 取消时关闭。
- `UDPPacket` payload 在 `Drop` 前复制，回包通过保存的 `WriteBack` 返回。

浏览器启动仍强制 `--disable-quic` 和 `disable_non_proxied_udp` WebRTC 策略。Mihomo 支持 SOCKS UDP 不代表 Chromium 当前会使用 QUIC；隐私边界没有随内核能力自动放宽。

### 8.4 链式代理限制

Mihomo TCP 链式使用：

```go
adapter.WithDialerForAPI(&proxyAsDialer{proxy: front})
```

`proxyAsDialer.ListenPacket` 当前不支持。因此需要 packet dialer 的最终节点只要存在前置代理，就必须在 engine 构造前拒绝。

条件判断包括：

- Hysteria/Hysteria2/TUIC/WireGuard/ShadowQUIC 等 UDP 外层协议
- MASQUE 非 `network: h2`
- OpenVPN 非 TCP proto
- TrustTunnel `quic: true`

当前不承诺 SOCKS5 前置的 UDP 链式。

## 9. sing-box Embedded

实现文件：

- [singbox.go](../backend/internal/proxy/singbox.go)
- [singbox_parser.go](../backend/internal/proxy/singbox_parser.go)
- [singbox_engine.go](../backend/internal/proxy/singbox_engine.go)

构造链路：

```text
分享链接
  -> BuildSingBoxOutbound
  -> option.Options JSON
  -> include.Context
  -> UnmarshalExtendedContext
  -> box.New
  -> Box.Start
```

关键实现点：

- 本地 SOCKS inbound tag 为 `socks-in`。
- route 固定将 `socks-in` 发往 `proxy-out`。
- 链式代理通过最终 outbound 的 `detour = chain-front`。
- `box.New` 在构造阶段验证当前构建是否包含协议。

sing-box 库中的 Hysteria2、TUIC、WireGuard 等 QUIC 相关注册依赖 `with_quic`。当前项目 parser 接收 Hysteria2、TUIC 和 AnyTLS 分享链接，不接收 WireGuard 输入。发布和正式构建必须使用该 tag。

当前 `SingBoxManager` 不读取代理记录的 `DnsServers`，sing-box 使用库默认解析路径。这是现状，不应在调用层假装已支持节点独立 DNS。

## 10. 单节点和链式代理

### 10.1 单节点

```text
BrowserProxy
   -> ResolveProxyUpstreamWithProxies
   -> Manager.AcquireBridge
   -> EnginePool.acquire
   -> socks5://127.0.0.1:<port>
```

返回值同时包含 release。调用方必须确保所有使用该 upstream 的客户端已关闭，再调用 release。

### 10.2 链式

当前链式只支持：

```text
客户端 -> 前置节点 -> 最终出口节点 -> 目标站点
```

构造流程：

1. `ProxyChainService` 先解析前置节点为标准 upstream。
2. 最终节点 Manager 构造带 `FrontUpstream` 的 engine。
3. 对外仍只返回最终 engine 的本地 SOCKS URL。
4. release 先释放最终 engine，再释放前置节点。

release 使用 `sync.Once`，防止调用方重复释放引用。

当前不支持递归多跳链，也不执行完整 Clash proxy group。

## 11. 浏览器实例绑定

浏览器 Profile 启动成功后，App 将 engine bridgeKey 绑定到 Profile。三内核分别维护：

- Profile -> Xray bridgeKey
- Profile -> Mihomo bridgeKey
- Profile -> sing-box bridgeKey

启动失败时 defer 负责释放刚 acquire 的引用；只有浏览器真正启动成功，引用所有权才转交给 Profile。

以下事件必须释放 Profile 引用：

- 正常停止浏览器
- 浏览器进程退出
- 调试端口消失
- Profile 删除
- 应用完整退出

相关实现见 [app_instance.go](../backend/app_instance.go) 和 [browser_runtime_shared_state.go](../backend/browser_runtime_shared_state.go)。

## 12. 测速和健康检测

### 12.1 测速

测速默认向 `http://www.gstatic.com/generate_204` 发起一次 HEAD 请求。

- 复杂协议通过 `EnsureProbeBridge` 创建临时 bridge。
- 标准代理可直接创建 HTTP Transport 或 Mihomo adapter。
- 临时 `C.Proxy` 必须显式 `Close`。
- HTTP client 关闭 idle connections 后才能释放 bridge。

实现见 [speedtest.go](../backend/internal/proxy/speedtest.go) 和 [http_client.go](../backend/internal/proxy/http_client.go)。

### 12.2 健康检测

健康检测通过项目自己的 HTTP endpoint 和 fallback 完成，不使用 Mihomo 内置 URLTest 调度器。

当前调度边界：

- 单节点 bridge 探测受全局 5 路 gate 限制。
- 手动单节点优先于批量和后台任务。
- 普通健康检测有固定并发槽。
- 链式探测最多并发准备 2 路链路，不经过单节点全局 bridge gate。
- 相同节点和策略可共享一次执行。

统一入口见 [proxy_probe_service.go](../backend/proxy_probe_service.go)。

## 13. 应用退出

完整退出分为两个阶段，入口见 [app.go](../backend/app.go) 和 [app_shutdown.go](../backend/app_shutdown.go)。

`ForceQuit` 在 Wails 回调路径同步执行预关闭：

1. 设置完整退出模式。
2. 停止并排空代理探针。
3. 停止维护协调器。
4. 对三个 Manager 执行 `BeginShutdown`。
5. 异步启动 `stopRuntimeServices`，最多等待 15 秒；超时后触发进程树终止兜底。

`stopRuntimeServices` 是幂等清理阶段：

1. 停止 RPA scheduler。
2. 取消并等待代理探针。
3. 停止代理维护任务。
4. 再次幂等关闭三个 Manager admission。
5. 关闭 Chromium 实例。
6. 释放 switch、route 和 auth bridge。
7. 并行执行三个 Manager 的 `StopAll`。
8. 清空 Profile bridgeKey 表。

`EnginePool` 给每个 Engine Stop 传入 8 秒 context。Mihomo 按该 context 有界等待；Xray 和 sing-box 当前直接调用内核 `Close`，8 秒不是它们的硬性耗时上限。完整 ForceQuit 另有 15 秒总保护。

“只退出应用、保留浏览器”与 embedded 内核存在天然边界：主进程退出后本地代理 listener 消失，使用复杂代理的浏览器即使进程仍在，也不能继续依赖 embedded engine 联网。

## 14. 构建和发布

正式构建必须启用 `with_quic`：

```bash
go build -tags with_quic ./...
```

项目 Taskfile 构建入口：

```bash
task build
```

Windows 构建由 `scripts/build-wails3-windows.ps1` 完成；Linux 和 macOS Task 直接传入 `-tags with_quic`。

发布包不应包含代理内核二进制。代理能力来自 Go 链接产物，不要重新添加 `bin/xray`、`bin/mihomo`、`bin/sing-box` 或下载逻辑。

Windows 普通构建不一定需要 GCC，但运行 Go race detector 需要 CGO 和可用的 x86_64 GCC：

```powershell
go env -w CGO_ENABLED=1
go test -race ./backend/internal/proxy
```

## 15. 测试矩阵

### 15.1 Proxy package

```bash
go test ./backend/internal/proxy -count=1
go test -tags with_quic ./backend/internal/proxy/... -count=1
```

### 15.2 Mihomo race

```bash
go test -race ./backend/internal/proxy -run "Mihomo|Clash|ReserveAvailablePort" -count=1
go test -race -tags with_quic ./backend/internal/proxy/... -run "Mihomo|Clash|ReserveAvailablePort" -count=1
```

高重复测试应保持有界。Windows 动态 TCP 端口数量有限；不要在一个进程内无节制运行上千轮真实连接测试，否则 TIME_WAIT 会耗尽本机端口池。当前建议：

```bash
go test ./backend/internal/proxy -run "Mihomo|Clash" -count=100
go test -race ./backend/internal/proxy -run "Mihomo|Clash" -count=20
```

### 15.3 全仓回归

```bash
go test ./... -count=1
go vet ./backend/...
```

协议构造 smoke 只证明配置可以被当前库版本构造，不证明公网服务互操作。OpenVPN、ShadowQUIC、TrustTunnel 等协议还需要真实服务端和凭据验证。

## 16. 增加或调整协议

新增协议时按以下顺序工作。

### 16.1 确定输入格式和内核 owner

- Clash YAML/JSON 类型优先由 Mihomo 管理。
- sing-box 分享链接由 `singbox_parser.go` 管理。
- Xray 分享链接由 `parser.go` 和 `xray.go` 管理。
- 标准 HTTP/HTTPS/SOCKS5 不应无理由启动 embedded engine。

当前分派存在于 `ProxyChainService`、浏览器启动和直接探针三个调用点。新增协议时必须同步核对这些调用点；长期方向是继续向共享 owner 收敛，不能再增加第四套判断。

### 16.2 更新解析和验证

- 增加明确的正向和负向配置样例。
- Mihomo 类型同步更新 capability map。
- 检查是否要求 `server/port`。
- 检查外层传输是否需要 packet dialer。
- 调用真实库构造 API验证，不只检查字段存在。

### 16.3 更新 NodeKey

任何影响流量的输入都必须进入 NodeKey，例如：

- 原始节点配置
- DNS 配置
- 前置 upstream
- 未来新增的内核选项

漏入 NodeKey 会让 Pool 错误复用不同配置的实例。

### 16.4 保持生命周期所有权

- Manager 不能持有内核实例。
- Pool 不能依赖具体内核类型。
- Engine 必须拥有 listener、连接、内核对象和 cleanup。
- 构造失败和 Start 失败必须可 Stop。
- 探针 release 必须在 client 关闭后执行。

### 16.5 补充测试

至少包含：

- 配置构造 smoke
- 真 TCP 数据面
- 有 UDP 能力时的 SOCKS UDP 数据面
- 链式正向和不支持组合负例
- 双实例隔离
- Stop 幂等和端口释放
- DNS 配置和 resolver 隔离
- 默认与 `with_quic` 构建
- race 验证

## 17. 调试入口

| 日志模块 | 含义 |
| --- | --- |
| `Xray` | Xray Manager、Pool 和 engine |
| `Mihomo` | ClashBridgeManager 和 Mihomo engine |
| `SingBox` | sing-box Manager、Pool 和 engine |
| `ProxyHealth` | 出口 IP 健康检测 |
| `ProxyProbe` | 探针调度和阶段状态 |
| `ProxySwitch` | Profile 自动/手动切换 |

常见错误：

| 错误 | 排查方向 |
| --- | --- |
| `管理器正在关闭` | shutdown admission 已关闭，检查退出并发调用 |
| `端口不可用` | 检查 TCP/UDP 端口占用和 Pool 重试日志 |
| `Mihomo DNS 配置无效` | 检查 scheme、IPv6 括号、fragment 是否为 `key=value` |
| `当前 Mihomo embedded 不支持节点类型` | capability map 或当前 Mihomo build 不包含该类型 |
| `前置链式代理暂不支持需要 UDP...` | 最终节点外层需要 packet dialer，当前前置链只承诺 TCP |
| `ErrQUICNotIncluded` | 构建缺少 `with_quic` |
| bridge 本地端口健康但公网失败 | 本地 listener 存活不代表远端节点可用，运行真实 probe |

调试时禁止记录完整带密码的代理 URL、token、证书私钥或订阅正文。

## 18. 不变量和当前限制

开发时必须维持以下不变量：

1. 三内核只以 Go 库运行，不恢复外部进程双路径。
2. 所有 listener 只绑定 loopback。
3. 链式、route、switch 和 source 继续通过 `ProxyChainService`；新增协议不得扩大现有重复分派面。
4. Manager 负责配置，Engine 负责运行资源，Pool 负责复用和引用。
5. release 与实际使用方生命周期一致。
6. Mihomo DNS 不写全局 resolver。
7. 不因支持 SOCKS UDP 自动放宽 Chromium QUIC/WebRTC 防泄漏策略。
8. 不把构造 smoke 描述为真实公网互操作完成。

当前已知限制：

- 无运行中 reload，配置变化通过新 NodeKey/新实例切换。
- 实际 embedded engine 没有主动意外退出通知。
- Mihomo 不执行完整 Clash runtime。
- Mihomo UDP 外层节点不支持前置链式。
- sing-box 没有接入代理记录的独立 DNS。
- 单节点 bridge 探测全局并发上限为 5，链式准备并发上限为 2。
- 分派判断仍存在 `ProxyChainService`、浏览器启动和直接探针三个调用点。
- Xray/sing-box 在 Start 失败后的资源清理弱于统一 Engine 契约。
- Xray/sing-box Stop 对 context 的有界性弱于 Mihomo。
- “退出应用但保留浏览器”不能保留 embedded 代理服务。
- 公网新协议互操作、长时间发布包运行和完整发布周期仍需真实环境证据。
