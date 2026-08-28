# 需要前置代理节点的测延迟与 IP 健康检测落地方案

## 1. 文档目标

本文档定义 Trace Browser 对“必须先进入境外代理环境，才能连接目标代理节点”的检测方案，覆盖：

- URL 订阅、YAML、Base64 和分享链接中的节点。
- 单条或批量导入的 HTTP、HTTPS、SOCKS5 节点。
- SS、VMess、VLESS、Trojan、Hysteria2、TUIC、AnyTLS 等复杂协议节点。
- 单节点测延迟、单节点 IP 健康检查。
- 25 个节点一批的手动批量检测。
- 全局自动刷新触发的定时检测与失效清理。
- 导入预览阶段尚未保存的临时节点检测。

目标是让单节点、批量和自动检测使用完全相同的链路和判定标准，避免把“需要前置代理”或“前置暂时不可用”误判为目标节点失效。

## 2. 核心结论

检测系统需要增加独立的“检测路径策略”，并复用代理路由已有的链式代理运行能力。

链式检测路径：

```text
检测程序 → 健康前置代理 → 被检测目标节点 → 测试网站
```

必须遵守两个不同层面的规则：

1. 前置候选自动故障切换：用户指定的候选优先；用户未指定，或者指定候选失效时，程序自动选择其他健康且协议兼容的前置节点。
2. 链路失败时禁止降级为直连：如果没有任何健康前置可用，应显示“等待前置”并明确报错，不能绕过前置直接检测目标节点。

因此，“自动补充前置候选”和“禁止绕过前置代理”并不冲突：前者允许在前置池内部切换，后者禁止从链式检测降级成直连检测。

## 3. 当前实现与问题

当前测延迟和 IP 健康检查从 `backend/proxy_probe.go` 进入普通检测流程。复杂协议可以通过 Xray、Mihomo 或 sing-box 建立本地桥接，但检测流程没有读取“该目标节点需要经过哪个前置网络”的配置。

代理路由运行时已经在 `backend/proxy_routing_bridge.go` 中实现：

- `resolveProxyUpstream`
- `resolveChainedProxyUpstream`
- Xray `AcquireChainedBridge`
- Mihomo `AcquireChainedBridge`
- sing-box `EnsureChainedBridge`

本方案不重新实现一套链式协议转换，而是将上述能力抽取为共享链路服务，同时供代理路由和节点检测调用。

另外，当前存在前端全局自动刷新和后端独立 IP 健康维护调度器。最终应合并成一个统一维护协调器，避免关闭全局自动刷新后，后台调度器仍修改节点检测状态。

## 4. 检测路径配置模型

### 4.1 节点检测策略

```go
type BrowserProxyProbePolicy struct {
    Mode                string   `json:"mode"`
    FrontTargetType     string   `json:"frontTargetType"`
    FrontProxyIds       []string `json:"frontProxyIds,omitempty"`
    FrontCountry        string   `json:"frontCountry,omitempty"`
    AllowAutoFallback   bool     `json:"allowAutoFallback"`
    AutoPoolScope       string   `json:"autoPoolScope,omitempty"`
}
```

字段约定：

| 字段 | 取值 | 说明 |
| --- | --- | --- |
| `mode` | `inherit`、`direct`、`chain` | 继承资源、直接检测或链式检测 |
| `frontTargetType` | `proxy_id`、`country`、`auto` | 指定节点、指定国家/地区或完全自动 |
| `frontProxyIds` | 节点 ID 数组 | 用户偏好的前置候选，按顺序优先尝试 |
| `frontCountry` | 国家/地区列表 | 自动选择时优先使用的国家和地区 |
| `allowAutoFallback` | 固定为 `true` | 指定候选全部失效时继续从健康池自动补位 |
| `autoPoolScope` | `all_healthy`、`group` | 自动候选池范围，第一版默认全部健康节点 |

第一版不提供“指定候选失败后立即放弃”的严格模式。只要检测策略为 `chain`，程序就必须自动寻找健康前置；全部健康前置都不可用时才停止。

### 4.2 配置优先级

```text
节点单独设置 > 所属订阅或导入资源设置 > 默认直接检测
```

- 节点为 `inherit`：使用所属资源策略。
- 节点为 `direct`：即使资源设置为链式，该节点仍直接检测。
- 节点为 `chain`：使用节点自身前置偏好。
- 节点和资源均无设置：保持现有直接检测行为。

### 4.3 自动前置资格

节点进入自动前置池必须同时满足：

1. 不是当前被检测的目标节点。
2. 不是内置直连节点和应用本地代理。
3. 自身不依赖另一个前置代理；第一版禁止递归链路。
4. 最近一次直接测延迟通过，且结果仍在有效期内。
5. 当前未处于连续失败、删除中或配置错误状态。
6. 协议能力与最终节点兼容。
7. 没有被用户标记为“禁止作为自动前置”。

允许作为前置的节点可以是 HTTP、HTTPS、SOCKS5、SS、VMess、VLESS 等，只要它本身能够在当前网络中独立连接。这里的“独立连接”不等于不使用本地协议桥接，而是指不需要另一个业务前置节点。

### 4.4 订阅拉取路径与节点检测路径分离

特殊订阅需要分别配置两个路径，不能混成一个开关：

1. `sourceFetchPolicy`：定时刷新时，程序如何访问订阅 URL。
2. `nodeProbePolicy`：订阅解析出的节点如何执行测延迟和 IP 健康检查。

默认情况下，订阅 URL 直接拉取、节点按资源检测策略执行。若订阅 URL 本身也只有在境外网络中才能访问，用户可以把订阅拉取路径设置为：

- 直接拉取。
- 自动选择健康前置拉取。
- 优先指定节点或国家/地区，失效后自动补位。

订阅 URL 拉取失败只表示资源刷新失败。必须保留该资源当前已有节点，不能把资源内节点批量判定为失效或清空。

## 5. 健康前置自动选择算法

### 5.1 候选生成顺序

对每一个需要链式检测的目标节点，按以下顺序构建候选队列：

1. 用户明确指定且当前健康的前置节点，保留用户设置顺序。
2. 用户指定国家/地区内的其他健康节点。
3. 与目标策略指定国家/地区相同的健康节点。
4. 全局自动前置池中的其他健康节点。
5. 尚未检测、但满足前置资格的节点；先执行一次轻量直接连通性确认，通过后临时加入本轮候选。

所有层级合并后按节点 ID 去重，并始终排除目标节点自身。

### 5.2 候选排序评分

同一优先级中的候选按以下规则排序：

```text
用户显式顺序
→ 最近直接检测成功
→ 协议兼容度
→ 最近失败次数更少
→ 延迟更低
→ 当前活动链路负载更低
→ 节点 ID 稳定排序
```

建议使用可观测的评分模型：

```text
score = preferencePenalty
      + staleHealthPenalty
      + protocolPenalty
      + consecutiveFailurePenalty
      + latencyMs
      + activeChainCount * loadWeight
```

分数越低越优先。

### 5.3 运行时故障切换

对候选队列逐个执行：

```text
前置候选 A → 目标节点 → 检测端点
失败后释放 A
前置候选 B → 目标节点 → 检测端点
失败后释放 B
……
任一完整链路成功即结束
```

候选失败只影响该候选本轮评分，不应立即把目标节点标记为失败。

当用户指定候选全部失效时，应在日志和界面中显示：

```text
指定前置候选不可用，已自动切换到健康前置：美国前置 03
```

当用户完全没有指定时，应显示：

```text
已自动选择健康前置：新加坡前置 02
```

### 5.4 没有健康前置时

如果显式候选、地区候选、全局健康池和可即时确认的未检测候选全部不可用：

- 检测结果设为 `front_unavailable`。
- 显示“等待前置”，使用黄色提示而不是红色失效。
- 不覆盖目标节点之前成功的延迟和 IP 健康结果。
- 不增加目标节点的连续失败次数。
- 不允许进入自动删除集合。
- 返回本轮尝试过的候选和失败阶段，便于诊断。

## 6. 协议兼容性

自动选择前置前必须先判断最终节点的传输需求。

| 最终节点需求 | 可用前置 | 不可用前置 |
| --- | --- | --- |
| 仅 TCP | HTTP、HTTPS、SOCKS5 及其他支持 TCP 的节点 | 无 TCP 能力的节点 |
| 需要 UDP | SOCKS5 或可承载 UDP 的复杂协议前置 | 普通 HTTP、HTTPS 前置 |

如果最终节点需要 UDP，而所有候选都是 HTTP/HTTPS，应返回：

```text
当前最终节点需要 UDP，现有健康 HTTP/HTTPS 前置不兼容；请增加 SOCKS5 或支持 UDP 的前置节点。
```

协议不兼容属于 `config_error` 或 `front_unavailable`，不能判定最终节点失效。

## 7. 统一检测服务

新增统一服务：

```go
type ProxyProbeService struct {
    app *App
}

func (s *ProxyProbeService) Probe(
    targetProxyID string,
    kind ProxyProbeKind,
    override *BrowserProxyProbePolicy,
) ProxyProbeResult
```

`kind` 包含：

- `latency`
- `ip_health`

统一执行流程：

```mermaid
flowchart LR
    A["单个 / 批量 / 自动 / 导入预览"] --> B["ProxyProbeService"]
    B --> C["解析节点与资源检测策略"]
    C -->|direct| D["直接连接目标节点"]
    C -->|chain| E["生成健康前置候选队列"]
    E --> F["自动尝试前置候选"]
    F --> G["前置 → 目标节点"]
    D --> H["测延迟或 IPPure 检测"]
    G --> H
    H --> I["结构化状态持久化"]
    I --> J["节点、路由和清理状态同步"]
```

单节点、批量、自动检测不得各自维护独立实现。

## 8. 链式探测执行步骤

1. 从数据库读取目标节点。
2. 合并节点策略和资源策略，得到有效检测计划。
3. 如果是直接检测，进入现有探测流程。
4. 如果是链式检测，生成自动前置候选队列。
5. 通过共享链路服务调用 `resolveChainedProxyUpstream(target, front)`。
6. 获得指向最终节点的本地 SOCKS 中转地址。
7. 通过该地址执行轻量 HTTP HEAD 测延迟，禁止下载测速。
8. IP 健康检查通过同一完整链路请求 IPPure。
9. 成功后记录实际使用的前置节点，而不是只记录配置中的首选候选。
10. 请求结束后释放前置和最终桥接引用。

链路建立能力应从 `proxy_routing_bridge.go` 抽取到共享文件，例如：

```text
backend/proxy_chain_service.go
```

代理路由和检测服务都调用该共享服务，保证浏览器真实使用路径与检测路径一致。

## 9. 检测状态模型

不能继续只使用成功和失败两个状态。

| 状态 | 含义 | 页面表现 | 自动删除 |
| --- | --- | --- | --- |
| `passed` | 完整检测成功 | 绿色；注明直接或链式 | 否 |
| `target_failed` | 至少一个前置可用，但目标完整链路仍失败 | 红色 | 可进入候选 |
| `front_unavailable` | 没有健康且兼容的前置，无法判断目标 | 黄色“等待前置” | 禁止 |
| `config_error` | 循环引用、协议不兼容或配置缺失 | 黄色“配置错误” | 禁止 |
| `untested` | 尚未检测 | 灰色 | 禁止 |

结果元数据示例：

```json
{
  "status": "passed",
  "probeMode": "chain",
  "frontSelection": "auto_fallback",
  "preferredFrontProxyIds": ["front-us-01"],
  "actualFrontProxyId": "front-us-03",
  "actualFrontProxyName": "美国前置 03",
  "attemptedFrontProxyIds": ["front-us-01", "front-us-03"],
  "failureStage": "",
  "latencyMs": 842,
  "updatedAt": "2026-08-04T12:00:00+08:00"
}
```

失败阶段使用结构化枚举：

- `resolve_policy`
- `select_front`
- `prepare_front`
- `prepare_target`
- `connect_target`
- `latency_request`
- `ip_health_request`
- `response_parse`

## 10. 数据库迁移

追加迁移版本 25，不修改已有迁移。

```sql
ALTER TABLE browser_proxies
ADD COLUMN probe_policy_json TEXT NOT NULL DEFAULT '{"mode":"inherit"}';

ALTER TABLE browser_proxies
ADD COLUMN last_probe_meta_json TEXT NOT NULL DEFAULT '';

ALTER TABLE browser_proxies
ADD COLUMN allow_auto_probe_front INTEGER NOT NULL DEFAULT 1;

CREATE TABLE IF NOT EXISTS browser_proxy_source_probe_policies (
    source_id         TEXT PRIMARY KEY,
    probe_policy_json TEXT NOT NULL DEFAULT '{"mode":"direct"}',
    fetch_policy_json TEXT NOT NULL DEFAULT '{"mode":"direct"}',
    source_meta_json  TEXT NOT NULL DEFAULT '',
    updated_at        TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS browser_proxy_source_quarantine (
    source_id         TEXT NOT NULL,
    node_key          TEXT NOT NULL,
    proxy_name        TEXT NOT NULL DEFAULT '',
    config_hash       TEXT NOT NULL DEFAULT '',
    reason            TEXT NOT NULL DEFAULT '',
    first_failed_at   TEXT NOT NULL DEFAULT '',
    last_failed_at    TEXT NOT NULL DEFAULT '',
    retry_after       TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (source_id, node_key)
);

CREATE TABLE IF NOT EXISTS browser_proxy_maintenance_config (
    config_id          TEXT PRIMARY KEY,
    enabled            INTEGER NOT NULL DEFAULT 0,
    interval_m         INTEGER NOT NULL DEFAULT 10,
    auto_delete        INTEGER NOT NULL DEFAULT 1,
    updated_at         TEXT NOT NULL DEFAULT ''
);
```

兼容原则：

- 所有旧节点默认 `inherit`。
- 没有资源策略时解析为 `direct`，所以旧用户升级后行为不变。
- `last_probe_meta_json` 只记录新检测状态，旧延迟和 IP 健康字段继续保留。
- 当状态是 `front_unavailable` 时，不覆盖旧的成功结果。
- `source_meta_json` 保存订阅 URL 与刷新筛选快照，保证资源全部进入隔离区后仍能在到期时自动重新拉取和验证。

## 11. Proto 与 IPC

`BrowserProxy` 追加字段，不复用已有字段编号：

```protobuf
string probe_policy_json = 18;
string last_probe_meta_json = 19;
bool allow_auto_probe_front = 20;
```

导入预览输入追加：

```protobuf
message BrowserProxyPreviewTestInput {
  string proxy_id = 1;
  string proxy_config = 2;
  string probe_policy_json = 3;
}
```

检测结果追加：

```protobuf
string status = 6;
string probe_mode = 7;
string actual_front_proxy_id = 8;
string front_selection = 9;
string failure_stage = 10;
```

资源策略需要增加列表、保存和删除 IPC 方法，不能只保存在前端本地存储。

## 12. 批量检测

保留现有约束：

- 每批 25 个节点。
- 每批完成后才进入下一批。
- 只有当前批次显示检测动画。
- 逻辑 worker 数量最多 5 个。

新增限制：

- 普通直接测延迟最多并发 5 个。
- 链式桥接创建最多并发 2 个。
- IPPure 全局最多并发 2 个。
- 相同链路可以复用桥接进程，但每次探测使用独立 HTTP 请求。
- 前置候选选择使用本批开始时的健康快照；候选运行失败时立即降权并自动尝试下一候选。

单个检测和批量检测必须进入相同的 `ProxyProbeService.Probe`，只允许调度方式不同。

## 13. 全局自动刷新、定时检测与后台调度

### 13.1 统一协调器

建立后端唯一的 `ProxyMaintenanceCoordinator`，替代前端定时器、独立测延迟调度器和独立 IP 健康调度器同时运行的情况。

全局开关、10 至 60 分钟间隔和自动删除开关必须保存到后端配置，前端只负责展示和修改。协调器在每个批次、每个订阅以及每次持久化前都重新检查开关，防止用户关闭后继续启动新任务。

### 13.2 一轮完整定时任务

一轮定时任务使用开始时的节点和策略快照，严格按以下阶段执行：

```text
阶段 A：获取跨窗口任务锁并读取最新配置
→ 阶段 B：预检和更新可作为前置的健康候选池
→ 阶段 C：对现有节点按有效检测策略执行 25 个一批测延迟
→ 阶段 D：对现有节点按相同策略执行 25 个一批 IP 健康检查
→ 阶段 E：整轮完成后统一计算可删除节点
→ 阶段 F：一次性删除或隔离确认失效节点
→ 阶段 G：统一刷新所有到期订阅，每个订阅只刷新一次
→ 阶段 H：对订阅新增或配置变化的节点执行一次增量检测
→ 阶段 I：主动刷新代理节点、订阅管理和代理路由
→ 阶段 J：释放任务锁并计算下一轮时间
```

订阅刷新不会跟随每个 25 节点批次执行。只有现有节点的完整测延迟、IP 健康和统一清理全部结束后，才进入一次订阅刷新阶段。

阶段 H 只检测本轮订阅刷新新增或配置发生变化的节点，不再次刷新订阅，也不形成循环。新增节点第一次失败只记录状态，需满足后续确认条件才允许自动删除。

### 13.3 特殊节点在定时任务中的行为

对订阅节点以及手动导入的 HTTP、HTTPS、SOCKS5 节点，协调器必须逐个解析有效检测策略：

- `direct`：按现有直接检测方式处理。
- `chain` 且有健康偏好候选：优先使用偏好候选。
- `chain` 且偏好候选失效：自动选择其他健康且兼容的前置。
- `chain` 且未指定候选：直接从健康前置池自动选择。
- `chain` 且没有任何健康前置：记录 `front_unavailable`，保留节点并等待下一轮。

依赖同一前置的多个目标节点可以复用前置桥接进程，但必须分别记录目标节点结果。某个前置运行时失败后，应在本轮候选池中立即降权，后续目标自动选择其他前置。

### 13.4 订阅定时刷新

每个到期订阅先解析自己的 `sourceFetchPolicy`：

- 直接拉取成功：按原流程解析。
- 直接拉取失败且配置允许自动前置：通过健康前置候选重新拉取。
- 偏好前置失败：自动尝试其他健康前置。
- 所有拉取路径失败：保留旧节点、旧检测结果和路由绑定，只记录订阅刷新失败。

订阅刷新成功后：

- 新节点继承资源 `nodeProbePolicy`。
- 旧节点保留节点级覆盖设置。
- 配置未变化的节点保留检测结果和连续失败计数。
- 配置变化的节点清空旧检测结论，进入本轮增量检测队列。
- 被隔离且尚未到重试时间的节点不重新加入活动代理池。

### 13.5 定时器与并发规则

- 全局自动刷新关闭时，不允许启动任何定时订阅刷新、测延迟、IP 健康检查或自动删除。
- 关闭开关后，正在执行的当前网络请求可以安全结束，但不得再启动下一节点、下一批或下一订阅。
- 一轮未完成时到达下一时间点，不允许重叠执行，只记录一个待执行轮次。
- 当前轮完成时若已经超过下一轮截止时间，只补执行一轮，不能累积多轮并发任务。
- 程序重启后从最后完成时间重新计算，不应一启动就立即同时触发多个过期任务。
- 同一时刻全应用只能有一个维护协调器持有任务锁。

### 13.6 自动删除基本规则

- 自动删除只接受结构化状态 `target_failed`。
- `front_unavailable`、`config_error`、`untested` 和订阅拉取失败都禁止删除。
- 前置候选全部失效时，依赖这些前置的目标节点全部进入“等待前置”。
- 自动删除默认要求连续两轮 `target_failed`，避免一次网络波动误删。
- 自动删除必须在整轮测延迟和 IP 健康全部完成后统一执行，不能检测完一个节点就立即删除。
- 自动删除结束后才能刷新订阅，避免列表和订阅刷新同时写入导致节点复活或覆盖。

## 14. 导入与编辑界面

### 14.1 订阅与代理导入

增加“节点检测方式”：

```text
○ 直接检测
● 通过前置代理检测
```

选择链式检测后显示：

```text
前置选择
[自动选择健康前置 / 优先指定节点 / 优先指定国家和地区]

优先前置节点
[支持多选，可留空]

优先国家和地区
[支持多选，可留空]
```

固定提示：

```text
未指定前置时将自动选择健康前置；指定候选失效时也会自动切换到其他健康且协议兼容的前置节点，不会降级为直连。
```

同一配置适用于订阅、YAML、分享链接和批量 HTTP/HTTPS/SOCKS5。

### 14.2 导入预览

增加“检测路径”列和批量操作：

- 继承资源：自动健康前置。
- 继承资源：优先美国前置，失效自动补位。
- 节点覆盖：直接检测。
- 节点覆盖：优先指定节点，失效自动补位。

预览测延迟和 IP 健康应使用尚未保存的 `probe_policy_json` 执行真实链式检测。

### 14.3 节点编辑

增加节点级检测设置：

- 继承订阅或导入资源。
- 直接检测。
- 自动选择健康前置。
- 优先指定节点，失效自动补位。
- 优先指定国家和地区，失效自动补位。

增加“允许作为自动前置”开关。内置直连和应用本地代理固定关闭。

### 14.4 订阅管理

增加“检测路径”列：

```text
直接检测
自动健康前置
优先美国地区，失效自动补位
```

编辑订阅后，所有 `inherit` 节点立即使用新的资源策略。

订阅编辑器还应增加独立的“订阅 URL 拉取路径”：

- 直接拉取。
- 自动选择健康前置。
- 优先指定节点，失效自动补位。
- 优先指定国家和地区，失效自动补位。

节点检测路径和订阅 URL 拉取路径必须分别显示，避免用户误以为设置了节点检测前置就会自动改变订阅下载路径。

## 15. 订阅刷新继承规则

- 新节点自动继承资源策略。
- 已存在节点保留节点级覆盖设置。
- 节点 ID 被复用时，数据库必须保留原 `probe_policy_json`。
- 刷新构建节点对象时不能把未传入的策略覆盖成默认空值。
- 修改资源前置偏好后，新旧 `inherit` 节点同时生效。
- 如果资源优先候选被删除，节点自动从健康池补位，不需要逐个修改。
- 资源节点全部被删除后，资源策略仍保存在后端策略表中。
- 定时刷新订阅时，应先读取后端资源策略，再生成新节点，不能依赖当前页面是否打开。
- 订阅 URL 拉取失败时保留原节点，不得使用空结果覆盖已有资源。
- 被自动删除的订阅节点进入后端隔离表，避免紧接着的订阅刷新立即把同一个失效配置重新导入。
- 隔离键使用 `source_id + node_key`；`node_key` 根据标准化节点身份生成，不能只使用显示名称。
- 节点配置哈希发生变化时视为新配置，可解除旧隔离并重新进入待检测状态。
- 隔离达到重试时间后允许重新导入一次，先标记为待检测，仍失败则重新隔离。

## 16. 节点列表状态与操作

建议在健康状态附近显示检测路径：

```text
链式可用
美国前置 03 → 当前节点
```

自动替换后：

```text
链式可用 · 已自动替换前置
原候选：美国前置 01
实际使用：美国前置 03
```

没有健康前置时：

```text
等待前置
当前没有健康且协议兼容的前置节点，目标节点未判定失效
```

筛选项增加：

- 全部检测方式。
- 直接检测。
- 链式检测。
- 自动前置。
- 等待前置。
- 配置错误。

## 17. 删除规则

“删除超时/失败节点”和自动清理必须使用结构化状态：

| 状态 | 是否删除 |
| --- | --- |
| `passed` | 否 |
| `target_failed` | 是，自动删除需满足连续失败次数 |
| `front_unavailable` | 否 |
| `config_error` | 否 |
| `untested` | 否 |

当实际使用的自动前置失效时，只更新该前置的状态并重新选举，不应连带删除依赖它的目标节点。

### 17.1 链式节点确认失败条件

链式目标只有满足以下条件才能进入 `target_failed`：

1. 至少有一个前置节点已成功建立连接。
2. 前置到目标节点的链式桥接已经实际尝试。
3. 目标请求在重试后仍然失败。
4. 有多个健康前置时，至少使用两个不同前置复核；只有一个健康前置时，使用同一前置进行延迟确认重试。
5. 失败原因不是前置选择失败、协议不兼容、桥接管理器未初始化或检测端点临时限流。

只要不能证明失败发生在目标节点侧，就应归为 `front_unavailable` 或 `config_error`，禁止删除。

### 17.2 订阅节点隔离

URL 订阅节点被自动删除后，如果随后刷新订阅，远端内容通常仍会包含该节点。为防止节点在同一轮立即重新出现，应执行：

```text
从活动代理池删除
→ 写入 browser_proxy_source_quarantine
→ 刷新订阅时过滤隔离键
→ 到重试时间或配置哈希变化后允许重新验证
```

隔离记录不是永久黑名单。建议默认 24 小时后允许一次重新验证，也允许用户在订阅管理中点击“查看隔离节点”并手动恢复。

### 17.3 手动导入节点

手动导入且没有可刷新 URL 的 HTTP、HTTPS、SOCKS5 或其他节点，自动删除后直接从活动代理池移除，不需要订阅隔离记录。但删除判定仍必须遵守检测路径状态和连续失败要求。

### 17.4 前置节点被删除

如果被删除节点同时是其他节点的偏好前置：

- 从偏好候选显示中标记为已失效或不存在。
- 依赖节点立即重新计算自动前置候选。
- 找到替代前置时继续正常检测。
- 找不到替代前置时进入“等待前置”。
- 不得连带删除任何依赖目标节点。

## 18. 日志

每次检测记录：

```text
run_id
trigger
batch_index
target_proxy_id
target_proxy_name
probe_mode
front_selection
preferred_front_proxy_ids
actual_front_proxy_id
attempted_front_proxy_ids
candidate_score
attempt
failure_stage
status
latency_ms
error
```

日志示例：

```text
链式测延迟开始 target=UK-01 preferred_front=US-01
指定前置不可用 front=US-01 stage=prepare_front
自动选择健康前置 front=US-03 selection=auto_fallback
最终节点桥接成功
HTTP HEAD 成功 latency=842ms
链式测延迟完成 status=passed
```

禁止打印代理密码、完整订阅内容和包含认证信息的完整代理 URL。

每轮全局维护还应记录：

```text
maintenance_run_id
scheduled_at
started_at
interval_m
existing_proxy_count
direct_probe_count
chain_probe_count
front_unavailable_count
target_failed_count
deleted_manual_count
quarantined_source_count
source_refresh_success_count
source_refresh_failed_count
delta_probe_count
cancelled_by_switch
completed_at
```

## 19. 主要修改文件

后端：

- `backend/internal/config/config.go`
- `backend/internal/database/sqlite.go`
- `backend/internal/browser/proxy_dao.go`
- `backend/internal/browser/proxy_source_policy_dao.go`（新增）
- `backend/internal/browser/proxy_quarantine_dao.go`（新增）
- `backend/proxy_probe.go`
- `backend/proxy_routing_bridge.go`
- `backend/proxy_chain_service.go`（新增）
- `backend/proxy_maintenance_coordinator.go`（新增）
- `backend/proxy_ip_health_scheduler.go`
- `backend/internal/browser/proxy_speed.go`
- `backend/internal/proxy/http_client.go`
- `backend/app.go`
- `backend/proto_proxy.go`
- `backend/internal/transport/protoipc/wire_proxy.go`
- `proto/trace/v1/proxy.proto`

前端：

- `frontend/src/modules/browser/pages/ProxyPoolPage.tsx`
- `frontend/src/modules/browser/hooks/useProxyProbeState.ts`
- `frontend/src/modules/browser/hooks/useProxyPreviewProbeState.ts`
- `frontend/src/modules/browser/components/proxy-pool/ProxyImportModal.tsx`
- `frontend/src/modules/browser/components/proxy-pool/ProxyEditModal.tsx`
- `frontend/src/modules/browser/components/proxy-pool/ProxySourceEditModal.tsx`
- `frontend/src/modules/browser/utils/proxySourceMeta.ts`
- `frontend/src/modules/browser/utils/proxySourceRefresh.ts`
- `frontend/src/shared/ipc/proxy.ts`

## 20. 实施阶段

### 阶段一：数据与共享链路

1. 增加迁移版本 25。
2. 增加节点和资源检测策略类型。
3. 抽取共享链式代理服务。
4. 实现自动前置候选生成、排序和故障切换。
5. 增加循环引用和协议兼容校验。
6. 增加订阅拉取路径、隔离表和后端全局维护配置。

### 阶段二：统一检测服务

1. 实现 `ProxyProbeService`。
2. 单节点测延迟接入。
3. 单节点 IP 健康接入。
4. 25 个批量检测接入。
5. 导入预览检测接入。
6. 增加结构化检测状态和日志。

### 阶段三：界面和资源继承

1. 导入窗口增加资源级检测策略。
2. 导入预览增加节点级覆盖。
3. 节点编辑和批量设置增加检测路径。
4. 订阅编辑增加检测策略。
5. 节点列表增加实际前置和等待前置状态。
6. 订阅刷新保留节点覆盖并继承资源策略。
7. 订阅编辑增加独立的 URL 拉取路径。
8. 订阅管理增加隔离节点查看、恢复和立即重试入口。

### 阶段四：自动维护与清理

1. 合并前后端独立调度入口。
2. 全局开关控制所有自动检测。
3. 自动清理改用结构化状态。
4. URL 订阅自动删除接入后端隔离表，避免刷新后立即复活。
5. 订阅刷新接入直接、自动前置和偏好前置拉取策略。
6. 订阅刷新后只对新增和变化节点执行一次增量检测。
7. 代理路由监听检测状态变化并主动刷新提示。
8. 增加取消、待执行轮次和跨窗口锁。

## 21. 验收标准

1. 用户未指定前置时，程序能自动选择健康前置完成检测。
2. 用户指定的前置失效时，程序自动切换其他健康前置。
3. 自动选择必须排除目标节点自身和依赖前置的节点。
4. 自动选择必须过滤与最终节点协议不兼容的前置。
5. HTTP、HTTPS、SOCKS5 最终节点可通过前置完成测延迟和 IP 健康检查。
6. IP 健康返回最终目标节点出口 IP，而不是前置出口 IP。
7. 单个、批量和自动检测使用相同链路并得到一致结果。
8. 每批只有当前 25 个节点显示检测状态。
9. 所有健康前置都不可用时，目标节点显示“等待前置”。
10. “等待前置”节点不会被手动或自动清理误删。
11. 订阅刷新后，新节点继续继承自动前置策略。
12. 节点级设置可以覆盖资源设置。
13. 全局自动刷新关闭后，不再触发后台测延迟和 IP 健康检查。
14. 用户指定候选被删除后，无需修改节点即可自动补位。
15. 重启、备份和恢复后检测策略不丢失。
16. 日志能够还原偏好候选、实际候选、切换原因和失败阶段。
17. 全局定时任务必须完成所有旧节点检测后，才统一删除并刷新订阅一次。
18. 特殊订阅 URL 直接拉取失败时，可以自动通过健康前置刷新。
19. 订阅 URL 所有拉取路径失败时保留旧节点，不能用空列表覆盖。
20. 链式节点只有确认目标失败才能自动删除；前置不可用不能增加连续失败次数。
21. URL 订阅节点被自动删除后进入隔离表，不会在同一轮订阅刷新中立即重新出现。
22. 隔离到期或节点配置变化后，可以重新进入待检测状态。
23. 手动 HTTP、HTTPS、SOCKS5 节点按同一结构化判定执行自动删除。
24. 前置节点被删除后，依赖节点自动重选健康前置，不发生连带删除。
25. 自动刷新进行中关闭开关后，不再启动下一节点、下一批、下一订阅或删除阶段。

## 22. 实例代理池严格健康与删除闭环（自动化完成）

### 22.1 用户确认的行为

- `AutoDelete=true` 时，正式手动批量检测和自动维护均在本轮确认 `target_failed` 后立即删除节点。
- 只允许删除 `target_failed`；`front_unavailable`、`config_error`、`untested`、直连和应用代理必须保留。
- URL 订阅节点删除前写入隔离区，避免刷新后立即复活。
- 实例代理池只选择“当前维护周期 + 5 分钟容差”内有成功 IP 健康结果的节点；维护关闭或配置不可读时使用默认 60 + 5 分钟。失败、未检测和过期节点不进入候选。
- 候选没有新鲜结果时先执行并发健康检测，再重新读取代理池；仍无健康节点则明确失败，不回退失败节点。
- 节点删除、订阅刷新移除节点或删除整个订阅后，统一修复 Profile 绑定；无法重关联的池绑定清空旧 ID/配置，禁止继续使用已删除配置。
- 运行中的自动切换 bridge 如果当前节点被删除或不再健康，立即切换并关闭旧 generation 连接；无健康替代节点时后续请求明确失败。

### 22.2 单一 owner

- 确认失效节点删除、订阅隔离、快照同步、Profile 修复、事件广播和运行中 bridge 切换统一由 backend helper 负责。
- 自动维护和正式手动批量检测调用同一删除 helper，不保留两套删除判定。
- `LastProbeMetaJSON` 是删除判定 owner；新鲜成功 `LastIPHealthJSON` 是实例代理池候选 owner。旧 `LastTestOk` 不再单独把节点提升为可用候选。

### 22.3 TDD 与验证

- TDD mode：off；使用变更后回归，不要求严格 RED/GREEN。
- 覆盖手动批量立即删除、维护删除、隔离、source refresh/source delete 绑定修复、全失败不回退、未测节点预检、过期成功排除、运行中 bridge 切换。
- 运行 `go test ./backend -count=1`、`go test ./backend/internal/browser -count=1`、`go test ./... -count=1` 和 frontend build/typecheck。

## 23. 完成定义

只有同时满足以下条件，功能才算完成：

- 检测路径配置已进入 SQLite、配置模型、Proto、IPC 和前端类型。
- 代理路由与检测服务共用同一个链式建立实现。
- 显式候选优先、失效自动补位、未指定自动选择已经落地。
- 单个、批量、预览、自动检测全部接入统一服务。
- `front_unavailable` 与 `target_failed` 已完全分离。
- 删除逻辑不会删除等待前置或配置错误节点。
- 全局自动刷新关闭时没有独立后台检测。
- 全局定时任务遵守“整轮检测、统一删除、一次订阅刷新、增量检测”的固定顺序。
- 特殊订阅拉取和节点检测分别支持自动健康前置与候选失效补位。
- URL 订阅的自动删除使用后端隔离记录，不会被紧接着的订阅刷新抵消。
- 手动导入的 HTTP、HTTPS、SOCKS5 与订阅节点使用同一自动删除判定。
- 单元测试、协议配置测试、批量调度测试、SQLite 迁移测试和前端生产构建全部通过。
