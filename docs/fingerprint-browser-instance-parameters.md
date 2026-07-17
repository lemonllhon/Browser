# 指纹浏览器实例参数与功能说明

本文档整理 Trace Browser 中“指纹浏览器实例”的核心参数、启动行为和关联功能，方便产品配置、前端表单、外部 API 和后端启动逻辑对齐。

## 实例定义

一个浏览器实例可以理解为一份可独立启动和管理的浏览器画像，主要由以下内容组成：

- 独立用户数据目录：隔离 Cookie、缓存、扩展数据、站点登录态等本地数据。
- 浏览器内核：指定实例使用哪个 Chrome/Chromium 内核。
- 指纹参数：控制浏览器品牌、系统、语言、时区、窗口、硬件、Canvas、WebGL、Audio、字体、WebRTC 等环境特征。
- 代理配置：可以绑定代理池节点、填写手动代理，也可以启用代理池自动切换。
- 启动参数：持久化的 Chromium 启动参数，例如无痕模式、禁用同步等。
- 管理信息：名称、标签、关键字、分组、快捷启动码。
- 运行态：进程 PID、调试端口、调试是否就绪、最近错误、最近启动/停止时间。

## 参数总览

| 参数 | 类型 | 创建/编辑可写 | 说明 |
|------|------|----------------|------|
| `profileId` | string | 否 | 实例唯一 ID，由系统生成。 |
| `profileName` | string | 是 | 实例名称，列表、详情、启动服务中展示。 |
| `userDataDir` | string | 是 | 用户数据目录。为空时创建实例会使用 `profileId`；相对路径会落在全局 `userDataRoot` 下。 |
| `coreId` | string | 是 | 浏览器内核 ID。为空时使用默认内核。 |
| `fingerprintArgs` | string[] | 是 | 指纹配置参数数组，由指纹面板维护。 |
| `proxyId` | string | 是 | 代理池节点 ID。传入后会按代理池配置回填实际代理。 |
| `proxyConfig` | string | 是 | 手动代理配置。未选择 `proxyId` 时生效。 |
| `proxyBindSourceId` | string | 否 | 当前绑定代理来自哪个代理订阅/来源。 |
| `proxyBindSourceUrl` | string | 否 | 绑定代理来源地址。 |
| `proxyBindName` | string | 否 | 绑定代理展示名。 |
| `proxyBindUpdatedAt` | string | 否 | 代理绑定信息更新时间。 |
| `autoProxySwitchEnabled` | boolean | 是 | 是否启用代理池自动切换。启用后会忽略 `proxyId` 和 `proxyConfig`。 |
| `autoProxySwitchGroupName` | string | 是 | 自动切换使用的代理池分组。为空表示全部代理池节点。 |
| `autoProxySwitchMode` | string | 是 | 自动切换模式：`interval` 定时轮询，`manual` 仅手动切换。 |
| `autoProxySwitchIntervalM` | number | 是 | 定时切换间隔，单位分钟，保存时约束到 `1-1440`。 |
| `autoProxySwitchRotateByGroup` | boolean | 是 | 在全部代理池节点范围内，是否优先跨代理分组轮换。指定分组时强制关闭。 |
| `autoProxySwitchLastProxyId` | string | 否 | 自动切换最近一次使用的代理 ID，运行时维护。 |
| `launchArgs` | string[] | 是 | 实例持久化启动参数。不要放系统接管参数和 `--fingerprint*` 参数。 |
| `tags` | string[] | 是 | 标签，用于筛选、批量管理、默认内容规则和启动选择器。 |
| `keywords` | string[] | 是 | 业务关键字，供 `/api/launch` 等外部启动入口检索实例。 |
| `groupId` | string | 是 | 所属分组 ID。 |
| `launchCode` | string | 否 | 快捷启动码，可在详情页或外部启动 API 中使用。 |
| `running` | boolean | 否 | 实例当前是否运行。 |
| `debugPort` | number | 否 | 当前 CDP 调试端口，启动时自动分配。 |
| `debugReady` | boolean | 否 | CDP 调试端口是否就绪。 |
| `pid` | number | 否 | 浏览器进程 PID。 |
| `runtimeWarning` | string | 否 | 当前运行提示，例如部分能力降级。 |
| `lastError` | string | 否 | 最近一次启动或运行失败原因。 |
| `createdAt` | string | 否 | 创建时间。 |
| `updatedAt` | string | 否 | 更新时间。 |
| `lastStartAt` | string | 否 | 最近启动时间。 |
| `lastStopAt` | string | 否 | 最近停止时间。 |
| `instanceMarkerIndex` | number | 否 | 前端运行态展示标识序号。 |
| `instanceMarker` | string | 否 | 前端运行态展示标识文本。 |

## 基础信息

### `profileName`

实例名称是用户侧主要识别字段。列表、详情页、批量操作、多窗口同步、RPA 绑定、外部启动服务都会展示或使用它。

### `userDataDir`

`userDataDir` 决定实例的本地浏览器数据目录：

- 为空：创建时默认使用 `profileId`。
- 相对路径：解析到全局 `browser.userDataRoot` 下；如果全局未配置，默认落到应用 `data` 目录。
- 绝对路径：直接使用用户填写的目录。

目录中会保存站点登录态、Cookie、LocalStorage、缓存、扩展数据、书签等。因此同一实例应保持稳定的 `userDataDir`，不建议频繁修改。

### `coreId`

指定实例使用的浏览器内核：

- 为空或 `default`：使用系统默认内核。
- 指定 ID：使用内核管理中对应的 Chrome/Chromium 路径。

启动前后端会解析内核路径，如果内核不存在或路径无效，实例启动会失败并写入 `lastError`。

### `tags`、`keywords`、`groupId`

这三类字段用于实例管理和脚本选择：

- `tags`：适合表达可复用分类，例如业务线、账号类型、国家地区。
- `keywords`：适合表达业务检索词，例如账号编号、店铺名、任务名。
- `groupId`：用于树形分组管理和批量移动。

外部启动 API 支持通过 `profileId`、`profileName`、`launchCode`、`keywords`、`tags`、`groupId` 等方式定位实例。

## 指纹参数

`fingerprintArgs` 是实例的指纹专用参数数组。前端指纹面板会把结构化配置序列化为 CLI 参数，后端启动时再合并、补全和过滤。

指纹参数不要写入 `launchArgs`。编辑页保存时会从 `launchArgs` 中移除 `--fingerprint`、`--fingerprint=*` 和 `--fingerprint-*`，并统一交给 `fingerprintArgs` 管理。

### 指纹字段与启动参数映射

| 配置项 | 参数 | 作用 |
|--------|------|------|
| 自动随机硬件画像 | `--fingerprint-auto-hardware=true` | 保存策略标记。启动时后端会为缺失的硬件画像项生成随机值。 |
| 指纹种子 | `--fingerprint=<seed>` | 控制 Canvas、WebGL、Audio 等随机噪声的根种子。 |
| 浏览器品牌 | `--fingerprint-brand=<brand>` | 模拟 Chrome、Edge、Safari 等品牌。 |
| 操作系统 | `--fingerprint-platform=<platform>` | 模拟 Windows、macOS、Linux 等平台。 |
| 地区 | `--fingerprint-region=<country>` | 配置页地区联动和后端语言/时区补全提示，最终不会作为浏览器参数透传。 |
| 语言 | `--lang=<locale>` | 浏览器语言，例如 `zh-CN`、`en-US`。 |
| 时区 | `--timezone=<iana>` | IANA 时区，例如 `Asia/Shanghai`、`America/New_York`。 |
| 分辨率 | `--window-size=<width,height>` | 浏览器窗口尺寸，例如 `1920,1080`。 |
| 色深 | `--fingerprint-color-depth=<bits>` | 屏幕色深，例如 `24`、`30`、`32`。 |
| CPU 核心数 | `--fingerprint-hardware-concurrency=<n>` | `navigator.hardwareConcurrency` 画像。 |
| 设备内存 | `--fingerprint-device-memory=<gb>` | `navigator.deviceMemory` 画像。 |
| Canvas 噪声 | `--fingerprint-canvas-noise=true/false` | 是否对 Canvas 指纹加入噪声。 |
| WebGL 供应商 | `--fingerprint-webgl-vendor=<vendor>` | WebGL vendor，例如 Intel、NVIDIA、AMD、Apple。 |
| WebGL 渲染器 | `--fingerprint-webgl-renderer=<renderer>` | WebGL renderer，例如 `Intel(R) UHD Graphics 630`。 |
| Audio 噪声 | `--fingerprint-audio-noise=true/false` | 是否对 Audio 指纹加入噪声。 |
| 字体列表 | `--fingerprint-fonts=<fonts>` | 逗号分隔的字体列表。 |
| WebRTC 策略 | `--webrtc-ip-handling-policy=<policy>` | WebRTC IP 泄漏控制策略。 |
| Do Not Track | `--fingerprint-do-not-track=true/false` | DNT 标识。 |
| 媒体设备 | `--fingerprint-media-devices=<camera,mic,speaker>` | 摄像头、麦克风、扬声器数量，例如 `2,1,1`。 |
| 触摸点数 | `--fingerprint-touch-points=<n>` | 最大触摸点数量。 |

### 指纹面板功能

指纹面板提供以下能力：

- 指纹种子：手动填写或随机生成。没有固定种子时，后端会按实例 ID 补一个稳定种子。
- 指纹预设：内置 Windows/Chrome、macOS/Chrome、Windows/Edge、地区用户等预设。
- 硬件画像一键随机：立即生成并保存一套设备识别。
- 自动随机硬件画像：每次重启时重新生成种子、品牌、系统、屏幕、CPU、内存、WebGL、噪声、WebRTC、媒体设备和字体；语言与时区保持当前配置。
- 地区联动：编辑页地区选择会同步写入 `--fingerprint-region`、`--lang`、`--timezone`。
- 高级模式：以“每行一个参数”的方式查看和编辑原始指纹参数。
- 一致性提示：当前端检测到品牌、平台、WebGL、分辨率等组合不自然时，会提示用户调整。

### 后端启动补全规则

启动时后端会处理 `fingerprintArgs`：

- 启动时如果代理 IP 健康信息提供了有效的 IANA 时区，会优先使用该时区并覆盖当前 `--timezone`。
- 如果代理 IP 没有可用的精确时区，保留实例现有的 `--timezone` 参数；没有现有参数时保持缺省，不根据国家猜测或随机生成时区。
- 缺少 `--lang` 时仍可根据 `--fingerprint-region` 或代理出口国家补全；显式配置 `--fingerprint-region` 时可按地区预设补全时区。
- `--fingerprint-region` 只作为配置和补全提示使用，最终不会传给浏览器。
- 如果启用 `--fingerprint-auto-hardware=true`，启动时会生成缺失的硬件画像参数，并移除该策略标记。
- 如果最终没有 `--fingerprint=<seed>`，后端会基于 `profileId` 生成一个稳定种子，保证同一实例基础指纹稳定。

## 代理参数

实例支持三种代理模式：无代理、代理池节点、手动代理。

### `proxyId`

`proxyId` 指向代理池中的某个节点。创建或更新实例时，如果传入有效的 `proxyId`：

- 后端会读取代理池节点的 `proxyConfig`。
- 实例会记录代理绑定来源、名称、更新时间等信息。
- 手动填写的 `proxyConfig` 会被代理池节点配置覆盖。

### `proxyConfig`

`proxyConfig` 是手动代理配置，适用于不走代理池的实例。常见形式：

```text
http://user:pass@127.0.0.1:8080
socks5://127.0.0.1:1080
direct://
```

`direct://` 表示强制直连，用于覆盖系统全局代理。启动时后端会把有效代理转换为 `--proxy-server=<value>`。

### 代理桥接

启动时后端会根据代理协议自动处理桥接：

- 需要账号密码的 HTTP/SOCKS 代理会通过本地认证中转处理。
- Clash/Mihomo 原生节点会通过 mihomo 桥接为本地 SOCKS。
- hysteria2、tuic、anytls 等会通过 sing-box 桥接。
- vmess、vless、trojan、ss 等会通过 xray 桥接。

如果桥接启动失败，实例启动会失败，并把原因写入 `lastError`。

## 代理池自动切换

启用 `autoProxySwitchEnabled` 后，实例启动时会连接本地固定中转，实际出口由代理池切换器决定。

| 参数 | 说明 |
|------|------|
| `autoProxySwitchEnabled` | 开启后，编辑页会清空并忽略 `proxyId` 与 `proxyConfig`。 |
| `autoProxySwitchGroupName` | 指定轮询分组；为空表示全部代理池节点。 |
| `autoProxySwitchMode` | `interval` 为定时轮询；`manual` 为仅手动切换。 |
| `autoProxySwitchIntervalM` | 定时轮询间隔，单位分钟。 |
| `autoProxySwitchRotateByGroup` | 仅在使用全部代理池节点时可用，表示切换时优先跨分组。 |
| `autoProxySwitchLastProxyId` | 记录最近一次切换到的代理，供详情页展示当前出口。 |

自动切换模式下，后端会追加 `--disable-quic`，降低 QUIC 绕过代理或连接复用导致出口不一致的概率。

## 启动参数

`launchArgs` 是实例的普通启动参数数组，会持久化保存。新建实例时，如果全局默认启动参数为空，前端默认使用：

```text
--disable-sync
--no-first-run
```

编辑页还提供“无痕模式打开”开关，本质是向 `launchArgs` 中写入或移除：

```text
--incognito
```

### 启动参数合并顺序

实例启动时，最终参数大致按以下顺序组合：

1. 系统接管参数：`--user-data-dir`、`--remote-debugging-port`、`--disable-session-crashed-bubble`。
2. 指纹参数：`fingerprintArgs` 经过地区、随机硬件、种子补全后的结果。
3. 代理参数：有效代理转为 `--proxy-server`；自动切换时可能追加 `--disable-quic`。
4. 扩展参数：实例绑定扩展会生成 `--load-extension`。
5. 实例持久化启动参数：`launchArgs`。
6. 本次启动临时参数：外部启动 API 的 `start.launchArgs` 或内部调用传入的附加参数。
7. 启动目标 URL：本次指定 URL 或默认打开页规则。

### 系统接管参数

以下参数由系统统一管理，不应手动写入 `launchArgs` 或外部启动临时参数：

| 参数 | 系统用途 |
|------|----------|
| `--user-data-dir` | 保证实例使用自己的用户数据目录。 |
| `--remote-debugging-port` | 分配 CDP 调试端口，用于运行态检测、标签页、Cookie、RPA、多窗口同步等能力。 |
| `--remote-debugging-address` | 调试监听地址，由系统保留。 |
| `--remote-debugging-pipe` | 调试管道参数，由系统保留。 |
| `--proxy-server` | 由代理池、手动代理或自动切换中转生成。 |
| `--load-extension` | 由扩展绑定功能生成。 |
| `--fingerprint`、`--fingerprint=*`、`--fingerprint-*` | 由 `fingerprintArgs` 统一管理。 |

后端会在启动前过滤这些参数，并记录“忽略由系统接管的浏览器启动参数”的日志。

## 运行态与诊断

运行态字段由后端维护，前端主要用于展示和诊断：

- `running`：实例是否处于运行中。
- `pid`：浏览器进程 PID。
- `debugPort`：CDP 调试端口。
- `debugReady`：调试端口是否可连接。
- `lastStartAt` / `lastStopAt`：最近启动、停止时间。
- `lastError`：启动失败、代理桥接失败、内核路径错误等最近错误。
- `runtimeWarning`：实例可以运行但存在风险或降级时的提示。

详情页支持启动、停止、重启、打开 URL、查看标签页、管理 Cookie；启用代理自动切换且实例运行中时，还可以手动切换出口。

## 关联功能

### 实例列表与批量管理

列表页围绕 `BrowserProfile` 展示实例基础信息和运行态，支持：

- 按标签、关键字、分组等维度筛选。
- 新建、编辑、复制、删除实例。
- 启动、停止、重启实例。
- 批量设置标签、移除标签、移动分组。
- 复制实例名称、查看快捷启动码和运行状态。

复制实例时，指纹可以选择保留、重新生成种子或随机硬件画像。

### 快捷启动与 Launch API

`launchCode` 用于外部快速启动：

- 可以通过详情页查看、复制、重新生成。
- 外部服务支持 `GET /api/launch/{code}` 或 `POST /api/launch`。
- `keywords`、`tags`、`groupId` 也可作为外部脚本选择实例的条件。
- `start.launchArgs`、`start.startUrls`、`start.skipDefaultStartUrls` 是本次启动临时参数，不会写回实例配置。

### 默认打开页与书签

启动时会按全局、标签和分组规则合并默认打开页和默认书签：

- 默认书签会写入用户数据目录，已存在的 URL 不重复添加。
- 默认打开页会附加到启动目标 URL 中。
- 外部启动可以通过 `skipDefaultStartUrls` 跳过默认打开页。

### 扩展管理

扩展可以绑定到实例：

- 支持导入扩展包、扩展目录或 URL。
- 支持按实例分配扩展，模式包括共享和独享。
- 启动时系统生成 `--load-extension`，用户不需要手动填写。
- 支持扩展数据同步，把源实例的扩展数据同步到目标实例。

### Cookie、快照与备份

围绕实例用户数据目录提供：

- Cookie 列表、清空、导入、导出。
- 快照创建、恢复、删除。
- 实例备份导出和导入。

恢复快照或导入备份前，应确认目标实例未运行，避免浏览器进程占用文件。

### 多窗口同步

多窗口同步使用运行实例的 CDP 调试能力：

- 需要实例处于可同步状态，通常要求 `running=true` 且 `debugReady=true`。
- 支持主控实例与受控实例。
- 支持同步鼠标、键盘、批量输入、打开 URL、关闭标签页。
- 布局参数包括 `mode`、`scope`、`width`、`height`、`gapX`、`gapY`、`perRow`。

多窗口同步依赖实例窗口和调试端口，因此不要手动覆盖 `--remote-debugging-port`。

### RPA 绑定实例

RPA 设计器和任务执行依赖实例的调试连接：

- 通过实例 ID 或运行态定位浏览器。
- 依赖 CDP 标签页、DOM、元素选择器等能力。
- 实例未运行或调试未就绪时，需要先启动实例或等待 `debugReady=true`。

## 创建/更新输入示例

```json
{
  "profileName": "buyer-001",
  "userDataDir": "buyers/buyer-001",
  "coreId": "",
  "fingerprintArgs": [
    "--fingerprint=123456",
    "--fingerprint-brand=Chrome",
    "--fingerprint-platform=windows",
    "--fingerprint-region=US",
    "--lang=en-US",
    "--timezone=America/New_York",
    "--window-size=1920,1080",
    "--fingerprint-color-depth=24",
    "--fingerprint-hardware-concurrency=8",
    "--fingerprint-device-memory=8",
    "--fingerprint-canvas-noise=true",
    "--fingerprint-webgl-vendor=Intel",
    "--fingerprint-webgl-renderer=Intel(R) UHD Graphics 630",
    "--fingerprint-audio-noise=true",
    "--fingerprint-fonts=Arial,Helvetica,Times New Roman",
    "--webrtc-ip-handling-policy=disable_non_proxied_udp",
    "--fingerprint-do-not-track=false",
    "--fingerprint-media-devices=2,1,1",
    "--fingerprint-touch-points=0"
  ],
  "proxyId": "proxy-us-001",
  "proxyConfig": "",
  "autoProxySwitchEnabled": false,
  "autoProxySwitchGroupName": "",
  "autoProxySwitchMode": "interval",
  "autoProxySwitchIntervalM": 5,
  "autoProxySwitchRotateByGroup": false,
  "launchArgs": [
    "--disable-sync",
    "--no-first-run",
    "--incognito"
  ],
  "tags": ["电商", "北美"],
  "keywords": ["buyer-001", "amazon"],
  "groupId": "group-sales-us"
}
```

## 最佳实践

- 指纹参数统一通过指纹面板或 `fingerprintArgs` 维护，不要混到 `launchArgs`。
- 代理池节点优先使用 `proxyId`；临时单个代理才使用 `proxyConfig`。
- 启用代理池自动切换后，不再维护 `proxyId` 和 `proxyConfig`，只维护切换分组和模式。
- 不要手动覆盖系统接管参数，尤其是 `--user-data-dir`、`--remote-debugging-port`、`--proxy-server`、`--load-extension`。
- 同一实例的 `userDataDir` 应保持稳定，否则 Cookie、登录态、扩展数据和快照关联都会变化。
- 对外部脚本，优先使用 `launchCode`、`keywords`、`tags`、`groupId` 建立稳定选择器，少依赖可改名的 `profileName`。
- 多窗口同步、Cookie 管理、RPA、标签页管理都依赖 CDP 调试端口，应等待 `debugReady=true` 后再执行后续自动化动作。
