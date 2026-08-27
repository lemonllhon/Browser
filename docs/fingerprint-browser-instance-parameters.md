# 指纹浏览器实例参数与功能说明

本文档整理 Trace Browser 中“指纹浏览器实例”的核心参数、启动行为和关联功能，方便产品配置、前端表单、外部 API 和后端启动逻辑对齐。

## Chromium 149 本次修正与新增

- 新增 `--fingerprint-architecture=<auto|x64|arm64>`。显式架构是硬约束；省略或使用 `auto` 时，根据有效指纹种子在目标平台的合法架构中稳定选择，并联动合成 GPU、UA-CH 与硬件画像。
- 合成 GPU 目录升级为 `chromium-149-profile-catalog-v2`，当前内置 17 个模板，覆盖 Windows、Linux、macOS 的 x64/arm64 硬件画像及两个显式 SwiftShader 软件画像。
- 新增 `--fingerprint-platform-version=<auto|version-profile-id>`，内置 Windows 3 个、macOS 4 个、Linux 4 个版本画像。
- 新增 `--fingerprint-profile-report=<absolute-json-path>`，记录请求值、最终画像、替换原因和隔离后端状态。
- `--fingerprint-platform` 改为严格画像的必需硬约束；空值、非法值以及无平台的版本/报告请求会阻止启动。
- `--fingerprint-brand` 统一支持 `chrome`、`chromium`、`edge`、`brave`、`opera`、`vivaldi`，并同步经典 UA、UA-CH 和可实现的品牌 API。
- Canvas/Audio 噪声改为种子稳定策略；WebGL vendor/renderer 改为合成 GPU 目录的筛选约束，不再把所有平台统一公开为 SwiftShader。
- 字体改为私有严格集合，增加中文/emoji 开源字形、平台别名和递归保护，避免中文方框及字体 fallback 引发的 `STATUS_STACK_OVERFLOW`。
- 参数审计补齐 3 个旧版低层噪声兼容开关，修正内部屏幕/主题开关的实际名称，并明确实例管理端、中央画像和浏览器内部派生参数的边界。
- 单个平台构建只保留 Actions artifact；三平台同一 workflow 全部成功并完成人工运行验收后，最终 job 才允许创建 GitHub Release。

本节描述的是已落地行为，不代表三平台 Release 已完成验收。[Windows x64 构建 run 29567255609](https://github.com/lemon-casino/chromium/actions/runs/29567255609) 已于 2026-07-17 完成编译、链接和打包，`windows` job 为 `success`；Linux/macOS、arm64 以及跨宿主运行矩阵仍必须通过后文门禁。

## 实例定义

一个浏览器实例可以理解为一份可独立启动和管理的浏览器画像，主要由以下内容组成：

- 独立用户数据目录：隔离 Cookie、缓存、扩展数据、站点登录态等本地数据。
- 浏览器内核：指定实例使用哪个 Chrome/Chromium 内核。
- 指纹参数：控制浏览器品牌、系统、语言、时区、窗口、硬件、Canvas、WebGL、Audio、字体、WebRTC 等环境特征。
- 代理配置：可以绑定代理池节点、填写手动代理，也可以启用代理池自动切换。
- 启动参数：持久化的 Chromium 启动参数，例如无痕模式、禁用同步等。
- 管理信息：名称、标签、关键字、分组、快捷启动码。
- 运行态：进程 PID、调试端口、调试是否就绪、最近错误、最近启动/停止时间。

## 实例序号与内核图标参数契约

Trace Browser 在 Windows、macOS、Linux 三个平台统一向浏览器主进程传入：

```text
--trace-instance-index=<positive-decimal-integer>
```

示例：实例序号为 7 时，启动参数为 `--trace-instance-index=7`。

### 实例管理端责任

- 每次启动浏览器主进程时都传入且只传入一个 `--trace-instance-index`。
- 参数值是当前运行态实例序号，最小值为 `1`；缺失或无法解析实例序号时，实例管理端回退传入 `1`。
- 参数必须放在 URL、`about:blank` 等启动目标之前。
- 用户在 `launchArgs` 或单次附加参数中填写的同名参数必须移除，以实例管理端生成的值为唯一有效值。
- 运行中实例打开新窗口时继续传入同一个序号，不能重新分配。
- 实例管理端不再生成、写入或替换任何实例图标，不再修改 Windows 窗口图标、macOS app bundle/Dock 图标或 Linux desktop/WM_CLASS。

### Chromium 内核责任

- 浏览器主进程只解析 `--trace-instance-index`；推荐在 command-line switch 常量中定义 `trace-instance-index`。
- 参数值只接受十进制正整数。缺失、空值、非数字、零或负数时使用内核默认图标，不因该参数阻止浏览器启动。
- 参数只决定实例图标中的数字下标，不参与指纹、用户数据目录、代理、扩展、窗口标题、单实例锁或业务身份计算。
- Windows、macOS、Linux 使用同一套数字、位置、颜色和缩放规则；平台层只负责把同一个最终图像应用到对应的窗口/任务栏/Dock 表面。
- 主进程负责生成图标并应用；应用层不会传递图标路径、位图、颜色或平台专用参数。
- 需要子进程读取时，由主进程显式传播规范化后的参数；renderer/GPU/network 子进程不得各自重新解析或生成不同图标。
- 同一主进程创建的新窗口必须复用启动时解析出的序号；运行期间不动态改变。

### 推荐内核解析规则

```text
raw = command_line.GetSwitchValueASCII("trace-instance-index")
if raw is a base-10 integer and raw > 0:
    effective_index = raw
    render_and_apply_instance_icon(effective_index)
else:
    keep_default_icon()
```

验收时应直接启动三个平台的内核并观察 `--trace-instance-index=1`、`7`、`12`；同一数字在三个平台的图案必须一致，非法值与缺失参数必须保持默认图标且正常启动。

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

指纹参数不要写入 `launchArgs`。编辑页保存时会从 `launchArgs` 中移除 `--fingerprint`、`--fingerprint=*` 和 `--fingerprint-*`，并统一交给 `fingerprintArgs` 管理。三个旧版开关使用不同的 `--fingerprinting-*` 前缀，实例管理端也应把它们显式归类到 `fingerprintArgs` 并从 `launchArgs` 去重，不能只依赖 `--fingerprint-*` 前缀过滤。

### 指纹字段与启动参数映射

| 配置项 | 参数 | 作用 |
|--------|------|------|
| 自动随机硬件画像 | `--fingerprint-auto-hardware=true` | 实例管理后端的保存策略标记，不会透传给 Chromium。后端可先补齐缺失值，但浏览器最终仍按平台目录验证整个硬件元组，目录外组合会被替换。 |
| 指纹种子 | `--fingerprint=<seed>` | 中央画像的确定性选择根种子，用于稳定选择平台版本、虚拟架构、GPU、品牌替代、硬件组、媒体数量及启用后的 Canvas/Audio 稳定噪声。 |
| 浏览器品牌 | `--fingerprint-brand=<chrome|chromium|edge|brave|opera|vivaldi>` | 从六个 Chromium 品牌契约中选择；同步经典 UA、UA-CH 和可实现的品牌特征。输入别名 `google chrome`/`google-chrome`、`microsoft edge`/`microsoft-edge`/`edg`、`opr` 会分别规范为 `chrome`、`edge`、`opera`。Safari 与自定义品牌不属于严格画像。 |
| 操作系统 | `--fingerprint-platform=<windows|macos|linux>` | 严格硬约束；同步 `navigator.platform`、经典 UA 系统段、UA-CH、字体、屏幕和隔离后端，不接受移动平台或从宿主系统推断。输入别名 `win`、`mac`、`darwin` 会规范化并写入替换报告。 |
| 操作系统版本 | `--fingerprint-platform-version=<auto|version-profile-id>` | 未指定或 `auto` 时按种子稳定选择；显式版本不兼容时改选同平台目录版本，并写入诊断报告。 |
| 虚拟架构 | `--fingerprint-architecture=<auto|x64|arm64>` | 显式 `x64`/`arm64` 是硬约束；未指定或 `auto` 时按种子稳定选择。`x86_64`/`amd64` 规范为 `x64`，`aarch64` 规范为 `arm64`。Apple M 系列联动 arm64，macOS Intel/AMD 联动 x64，其他 GPU 只从对应架构目录选择。 |
| 画像报告 | `--fingerprint-profile-report=<absolute-json-path>` | 将请求值、有效画像、UA-CH、替换原因、品牌契约和字体/GPU/媒体/WebRTC 后端状态写入绝对路径 JSON。 |
| 地区 | `--fingerprint-region=<country>` | 配置页地区联动和后端语言/时区补全提示，最终不会作为浏览器参数透传。 |
| 语言 | `--lang=<locale>` | 浏览器语言，例如 `zh-CN`、`en-US`。 |
| 时区 | `--timezone=<iana>` | IANA 时区，例如 `Asia/Shanghai`、`America/New_York`。 |
| 分辨率 | `--window-size=<width,height>` | 浏览器窗口尺寸，例如 `1920,1080`。 |
| 色深 | `--fingerprint-color-depth=<bits>` | 与分辨率、CPU、内存和触摸一起匹配硬件目录；当前首版目录的有效值为 `24`，其他值会按完整元组替换。 |
| CPU 核心数 | `--fingerprint-hardware-concurrency=<n>` | `navigator.hardwareConcurrency` 画像。 |
| 设备内存 | `--fingerprint-device-memory=<gb>` | `navigator.deviceMemory` 画像。 |
| Canvas 噪声 | `--fingerprint-canvas-noise=true/false` | 参数继续兼容；启用时由指纹种子产生稳定结果，同一画像内不做逐次调用随机抖动。 |
| WebGL 供应商 | `--fingerprint-webgl-vendor=<vendor>` | 参数继续兼容并作为 GPU 家族约束；接受目录内规范名/别名，冲突值会按平台、版本和虚拟架构替换并报告。 |
| WebGL 渲染器 | `--fingerprint-webgl-renderer=<renderer>` | 参数继续兼容并作为 GPU 模板约束；未指定时按种子选择，指定值与平台或架构冲突时替换并报告。 |
| Audio 噪声 | `--fingerprint-audio-noise=true/false` | 参数继续兼容；启用时由指纹种子产生稳定结果，不读取宿主音频硬件。 |
| 字体列表 | `--fingerprint-fonts=<fonts>` | 逗号分隔的网页字体名称 allow-list，只控制可探测范围，不安装字体，也不代替虚拟字体目录或内置字体包。 |
| 虚拟字体目录 | `--fingerprint-font-dir=<absolute-path>` | 可选的字体目录。指定后优先加载目录中的字体；未指定时使用浏览器内置字体包。该参数不代替 `--fingerprint-platform`。 |
| 虚拟字体模式 | `--fingerprint-font-mode=<strict|compatible>` | 参数继续兼容；中央严格画像固定为 `strict`。`compatible` 会被替换并写入报告，避免宿主字体参与渲染。 |
| WebRTC 策略 | `--webrtc-ip-handling-policy=<policy>` | 严格画像强制为 `disable_non_proxied_udp`，并同步强制策略开关，避免宿主地址通过非代理 UDP 暴露。 |
| Do Not Track | `--fingerprint-do-not-track=true/false` | 合法显式布尔值保留；缺失或非法值归一化为 `false`。 |
| 媒体设备 | `--fingerprint-media-devices=<camera,mic,speaker>` | 仅接受目录组合 `0,1,1`、`1,1,1`、`1,1,2`、`2,1,1`；其他值按种子替换。实际 capture/audio 使用虚拟后端，不枚举宿主设备。 |
| 触摸点数 | `--fingerprint-touch-points=<n>` | 最大触摸点数量，属于分辨率、DPR、色深、CPU 和内存同一个硬件元组。 |
| 旧版 Canvas 图像噪声 | `--fingerprinting-canvas-image-data-noise` | 仅按“开关存在”启用 Canvas 图像数据扰动；当前实现使用 `--fingerprint` 种子稳定计算。中央严格画像优先使用 `--fingerprint-canvas-noise=true`。 |
| 旧版 Canvas 文本噪声 | `--fingerprinting-canvas-measuretext-noise` | 仅按“开关存在”启用 `measureText()` 扰动；当前实现使用 `--fingerprint` 种子稳定计算。 |
| 旧版布局矩形噪声 | `--fingerprinting-client-rects-noise` | 仅按“开关存在”启用 `getClientRects()`/`getBoundingClientRect()` 扰动；当前没有对应的中央布尔参数。 |

前三个 `--fingerprinting-*` 是兼容层开关，不是中央 `TraceFingerprintProfile` 的画像字段：它们不会参与平台、版本、架构、GPU 或硬件目录选择，也不会出现在 `--fingerprint-profile-report` 的 `replacements` 中。`--fingerprint-canvas-noise=true` 会同时启用 Canvas 图像数据和 `measureText()` 两条路径，但不会自动启用 Client Rects；不要再重复追加前两个旧版开关。存在旧版图像或文本开关时，即使同时写了 `--fingerprint-canvas-noise=false`，对应 runtime feature 仍会被旧版开关启用。只有明确需要布局矩形扰动时才单独使用 `--fingerprinting-client-rects-noise`。未提供种子时，这些稳定扰动也会使用共享的 `trace-browser-default-seed`，因此生产实例仍应显式提供独立种子。

### 参数归属与传递边界

| 层级 | 参数 | 处理边界 |
|------|------|----------|
| 实例管理端策略 | `--fingerprint-auto-hardware`、`--fingerprint-region` | 只用于保存、表单联动和启动前补全，传给 Chromium 前必须移除。 |
| 中央画像公开输入 | 种子、平台/版本/架构/品牌/报告、硬件、Canvas/Audio、WebGL、DNT、媒体，以及 `--window-size`、`--webrtc-ip-handling-policy` | 在浏览器主进程启动早期统一校验、选择和改写；最终值再传播到 renderer/GPU/network 子进程。 |
| 虚拟字体公开输入 | `--fingerprint-fonts`、`--fingerprint-font-dir`、`--fingerprint-font-mode` | 由虚拟字体子系统读取；中央画像启用时会先把 mode 强制为 `strict`，平台/版本决定默认 allow-list 和内置目录。 |
| Trace Browser 独立输入 | `--timezone` | 直接控制 IANA 时区覆盖，但不参与平台版本、架构、GPU、硬件或品牌选择。 |
| Chromium 标准输入 | `--lang` | 控制浏览器语言；中央画像不根据平台或种子改写它。 |
| 低层兼容输入 | 3 个 `--fingerprinting-*` | 直接开启对应 Blink runtime feature，不进入中央画像目录和诊断 JSON。 |
| 扩展启动设置 | 3 个 `--trace-browser-extension-*` | 属于 `launchArgs`，只修改当前用户配置中的扩展设置，与指纹画像选择无关。 |
| 内部派生输入 | `--trace-fingerprint-*` 及下文强制开关 | 由中央画像生成或覆盖，禁止在实例配置中手工维护。 |

除上表明确列出的实例管理端策略外，实际 Chromium 参数以 `components/ungoogled/ungoogled_switches.cc` 和中央画像解析器为准。ChromeOS 的 `fingerprint-sensor-location`、OOBE `fingerprint-setup` 等同名字段属于生物识别功能，与本项目的浏览器指纹画像无关，不应加入 `fingerprintArgs`。

### 严格画像启用条件与默认值

严格跨平台画像必须传入非空且有效的 `--fingerprint-platform`。只传种子、品牌、硬件、字体或旧指纹参数不会隐式猜测目标系统；未传平台时中央 `TraceFingerprintProfile` 不启用，浏览器可能继续使用宿主默认行为。空平台、非法平台，或者在没有平台时单独传入架构、平台版本或报告参数都会阻止启动。

| 未显式传入的项目 | 最终行为 |
|------------------|----------|
| `--fingerprint` | 通过实例管理后端启动时，后端按 `profileId` 生成稳定种子；直接启动 Chromium 时使用共享的 `trace-browser-default-seed`。生产实例应始终显式设置不同种子。 |
| `--fingerprint-platform-version` | 等同 `auto`，从目标平台有效目录按种子稳定选择。 |
| `--fingerprint-architecture` | 等同 `auto`。先应用能够唯一确定架构的 GPU 约束，否则从目标平台的 `x64`/`arm64` 合法画像中按种子稳定选择。 |
| `--fingerprint-brand` | 默认使用 `chrome`；非法、自定义或 Safari 值会按种子改选六个合法品牌之一并报告。 |
| WebGL vendor/renderer | 未指定时只从目标平台和虚拟架构的硬件合成模板中稳定选择，不会默认选择 SwiftShader 软件画像。 |
| 硬件元组 | 从目标平台目录稳定选择一整组分辨率、工作区、DPR、色深、CPU、内存和触摸值。 |
| `--fingerprint-media-devices` | 从虚拟媒体目录稳定选择合法的摄像头、麦克风和扬声器数量。 |
| `--fingerprint-fonts` | 使用目标平台及版本的默认网页可见名称清单，实际字形来自私有字体集合。 |
| `--fingerprint-font-mode` | 严格画像始终写成 `strict`。 |
| DNT、Canvas/Audio 噪声 | 缺失时均为 `false`；非法布尔值也替换为 `false` 并报告。 |
| WebRTC | 无论是否传入，最终普通策略和强制策略均为 `disable_non_proxied_udp`。 |
| `--fingerprint-profile-report` | 不创建报告文件；建议测试、排错和发布验收时始终传入绝对路径。 |

#### 内部派生参数与强制改写

下表是中央画像对最终命令行执行的内部操作，不应由实例配置手工传入或依赖用户值覆盖：

| 内部参数或操作 | 最终行为 |
|----------------|----------|
| `--trace-fingerprint-screen-size=<width,height>` | 写入硬件元组的逻辑屏幕尺寸；省略 `trace-` 前缀的旧写法无效。 |
| `--trace-fingerprint-avail-screen-size=<width,height>` | 写入同一元组的可用工作区；省略 `trace-` 前缀的旧写法无效。 |
| `--trace-fingerprint-theme-profile=chromium-neutral-v1` | 固定宿主无关的主题画像；省略 `trace-` 前缀的旧写法无效。 |
| `--force-device-scale-factor=<dpr>` | 覆盖为硬件元组中的 DPR；用户值不能单独保留。 |
| `--touch-events=enabled|disabled` | 由最终 `touchPoints > 0` 联动生成。 |
| `--webrtc-ip-handling-policy`、`--force-webrtc-ip-handling-policy` | 两者都强制为 `disable_non_proxied_udp`。 |
| `--use-angle=swiftshader`、`--use-webgpu-adapter=swiftshader`、`--enable-unsafe-swiftshader` | 固定隔离执行后端；网页公开 GPU 字段仍来自合成 GPU 模板。 |
| 移除 `--disable-software-rasterizer` | 避免与强制 SwiftShader 执行后端冲突。 |
| `--disable-accelerated-video-decode`、`--disable-accelerated-video-encode` | 始终追加，避免媒体能力读取宿主 GPU 路径。 |
| `--use-fake-device-for-media-stream=device-count=<cameraCount>` | 摄像头数量来自最终媒体目录记录；麦克风/扬声器的网页枚举数量由同一记录合成。 |
| 移除 `--user-agent` | 经典 UA 必须由最终平台和品牌契约生成，用户自定义 UA 不能覆盖。 |

中央画像还会把 `--window-size`、色深、CPU、内存、触摸、DNT、媒体数量、Canvas/Audio 开关、字体模式以及 WebGL vendor/renderer 全部回写成最终规范值。`--fingerprint-architecture` 是公开用户参数，不属于内部派生开关。

### 跨系统识别与虚拟字体系统

`--fingerprint-platform` 是中央 `TraceFingerprintProfile` 的硬约束。浏览器进程在启动 renderer、GPU 与网络子进程前只解析一次画像，并把原有参数归一化为一个完整契约。网页可见的 `navigator.platform`、经典 UA、低熵/高熵 UA Client Hints、屏幕、CPU、内存、触摸、DNT、字体、WebGL/WebGPU、媒体设备和 WebRTC 都从该契约读取；严格画像不读取宿主操作系统版本、GPU、内存、字体或媒体设备。

`--fingerprint-platform` 也是唯一的虚拟字体画像选择器。不要增加或传入 `--fingerprint-font-profile`。严格桌面画像只接受 `windows`、`macos` 和 `linux`；`win`、`mac`、`darwin` 仅作为输入别名并会归一化。Android、iOS、Safari 及自定义浏览器品牌不进入该目录，因为桌面 Chromium 构建无法提供它们的完整内核与能力结构。

#### 平台版本目录

`--fingerprint-platform-version` 可省略。省略或写 `auto` 时，以 `--fingerprint`、目标平台和目录版本为输入稳定选择；相同种子、平台与目录版本会得到相同结果，品牌不参与版本选择。需要新画像时更换种子。显式 ID 只在所属平台内有效，跨平台或未知 ID 会被替换为同平台合法版本，并记录原因。

| 平台 | 有效版本画像 ID | 经典 UA 与 UA-CH 规则 |
|------|-----------------|-----------------------|
| Windows | `win10-22h2`、`win11-23h2`、`win11-24h2` | 经典 UA 均保持 `Windows NT 10.0; Win64; x64`；UA-CH `platformVersion` 分别使用目录采集值 `10.0.0`、`15.0.0`、`19.0.0`。Windows 11 不直接写入经典 UA。 |
| macOS | `macos-13`、`macos-14`、`macos-15`、`macos-26` | 经典 UA 保持 Chromium 降熵系统段 `Macintosh; Intel Mac OS X 10_15_7`；具体版本由 UA-CH `platformVersion`、字体别名和能力画像表达。 |
| Linux | `ubuntu-22.04`、`ubuntu-24.04`、`debian-12`、`fedora-42` | 经典 UA 使用虚拟架构对应的 Linux 系统段；按 Chromium 降熵规则，UA-CH `platformVersion` 保持空字符串，发行版 ID 只选择内部目录，不伪造非标准版本号。 |

目录版本升级为 `chromium-149-profile-catalog-v2`。UA-CH 数值必须随 Chromium major 重新审核，不能凭经验修改。每条记录同时保存经典 UA 系统段、UA-CH、虚拟架构/位数、合成 GPU、字体及别名、主题、emoji、媒体/编解码器以及合法硬件元组。虚拟架构与构建产物架构解耦：网页字段使用最终虚拟画像，诊断报告分别记录 `effective` 与 `buildArchitecture`。

#### 虚拟架构与合成 GPU

`--fingerprint-architecture` 的规范值为 `auto`、`x64` 和 `arm64`，同时接受 `x86_64`/`amd64`/`aarch64` 输入别名并规范化。显式 `x64`/`arm64` 是硬约束；其他非法值按 `auto` 处理并写入 `replacements`。未指定或 `auto` 时，若显式 GPU 约束能唯一确定架构，则先采用 GPU 推导结果；否则使用 `--fingerprint`、平台、平台版本和目录版本稳定选择架构。

中央 `TraceFingerprintGpuProfile` 的选择顺序固定为：平台 → 平台版本 → 虚拟架构 → WebGL vendor/renderer 过滤 → 种子稳定选择 GPU → 关联硬件、UA/UA-CH、WebGPU、字体和媒体归一化。稳定选择使用种子、选择作用域、目标平台、有效版本、虚拟架构和目录版本共同计算；同一组输入始终得到同一结果。

| 平台 | x64 合成 GPU | arm64 合成 GPU | 对外后端画像 |
|------|--------------|----------------|----------------|
| Windows | Intel、NVIDIA、AMD | Qualcomm、验证过的 ARM 家族 | ANGLE D3D11/Vulkan |
| Linux | Mesa Intel、Mesa AMD、NVIDIA | Mesa ARM、Qualcomm、验证过的 ARM 家族 | OpenGL/Vulkan |
| macOS | Intel、AMD | Apple M1/M2/M3/M4 系列 | Metal |
| 软件画像 | Google SwiftShader | Google SwiftShader | SwiftShader/Vulkan |

当前 17 个模板由 Windows x64 3 个、Windows arm64 1 个、Linux x64 3 个、Linux arm64 2 个、macOS x64 2 个、macOS arm64 4 个以及跨平台软件画像 2 个组成。完整 ID、WebGL/WebGPU 字段和能力组见机器可读的 [GPU 目录](./fingerprint-gpu-catalog-v2.json)，其结构由 [JSON Schema](./fingerprint-gpu-catalog-v2.schema.json) 约束，构建前由 `tools/validate-fingerprint-gpu-catalog.py` 与 C++ 目录逐项核对。

显式架构与 GPU 冲突时保留架构并替换 GPU；Apple M 系列不得与 x64 组合，macOS Intel/AMD 不得与 arm64 组合，NVIDIA/D3D 不得用于 macOS，Metal 不得用于 Windows。SwiftShader 只作为显式软件画像，不再成为所有平台的公开默认值。详细模板、选择算法、数据边界和 JSON 契约见 [纯模拟 GPU 画像目录](./fingerprint-gpu-synthetic-profiles.md)。

底层执行仍固定使用不读取宿主 GPU 的 SwiftShader，网页公开的 vendor、renderer、GL/GLSL 和 WebGPU adapter 则来自最终合成模板。公开 features/limits 只能使用 `webgl1-swiftshader-safe-v1`、`webgl2-swiftshader-safe-v1` 和 `webgpu-swiftshader-safe-v1` 能力子集；指纹模式还会隐藏 WebGPU developer features 下的底层 memory heap 和 subgroup matrix 诊断数据。报告中的 `gpu.backend` 表示公开合成后端，`backends.executionGpu=swiftshader` 明确记录实际隔离执行后端，二者不能混为同一字段。

#### 品牌矩阵

`--fingerprint-brand` 在三个桌面平台统一接受以下六个规范值：

| 品牌 | 经典 UA | UA Client Hints 与品牌特征 |
|------|---------|-----------------------------|
| `chrome` | `Chrome/<version>` | 正常 GREASE、Chromium 与 `Google Chrome` 品牌。 |
| `chromium` | 保持兼容的 `Chrome/<version>` | Chromium 品牌，不把经典产品 token 改成非兼容结构。 |
| `edge` | `Chrome/... Safari/537.36 Edg/<version>` | 增加 `Microsoft Edge` 品牌；`Edg` 必须位于 Safari token 之后。 |
| `brave` | 保持 Chrome 兼容结构 | 增加 Brave UA-CH，并仅在该品牌画像下提供 `navigator.brave.isBrave()`。 |
| `opera` | `Chrome/... Safari/537.36 OPR/<version>` | 增加 Opera UA-CH；产品 token 位于 Safari token 之后。 |
| `vivaldi` | `Chrome/... Safari/537.36 Vivaldi/<version>` | 使用显式品牌模式的 Vivaldi token 和 UA-CH。 |

六个规范品牌在三个桌面平台和两种虚拟架构上都可使用；品牌在平台、版本和架构确定后生成 UA 契约，但不筛选或改变 GPU、硬件和媒体候选集。未知品牌、Safari 或自定义字符串不会只替换一个 token，而会按种子改选六个合法品牌之一，并在报告中记录。品牌产品版本属于 `desktop-brands-v1` 契约；升级 Chromium major 时应更新参考采集和契约版本。

首版 `desktop-brands-v1` 保证 Chromium 可控制部分的结构一致性，但不会凭空实现各厂商的全部闭源服务、更新器或专有 API。Edge、Opera 和 Vivaldi 的经典 UA 后缀及 UA-CH 全版本当前跟随本 Chromium 构建版本；若某一厂商使用独立产品版本映射，必须先用同 Chromium major 的干净官方浏览器采集并升级品牌契约，不能手写一个看似合理的营销版本。发布验收必须分别观察六品牌；要求最小品牌特征面时优先使用 `chrome` 或 `chromium`。

#### 参数归一化

原有参数全部继续可传入，并新增一个虚拟架构参数；中央画像会把相互矛盾的值替换成一个合法组合：

- `window-size`、色深、CPU、内存和触摸点作为关联硬件元组验证，不能独立拼出目录外组合；格式错误也必须报告，而不是按“未指定”处理。
- Canvas/Audio 噪声开关继续生效，但输出必须按种子稳定，不能逐次调用随机变化。
- WebGL/WebGPU 使用与平台、版本和虚拟架构一致的合成 GPU 模板；底层保持隔离软件渲染，公开能力不得超过实际后端可实现的子集。
- 字体模式固定为 `strict`。网页只看到目标平台允许名称，实际渲染使用进程私有开源字体及确定性别名，不回退到宿主字体。
- 媒体数量来自合法目录组合，实际采集使用 fake capture/audio 后端；不枚举真实摄像头、麦克风或扬声器。
- WebRTC 同时设置普通与强制策略为 `disable_non_proxied_udp`。
- 屏幕始终公开一个目录内逻辑屏幕；`screen`、DPR、工作区、Window Management 的多屏数量、内外置标志和 HDR/sRGB 属性都不读取宿主显示器。
- CSS 系统颜色、强制色、深浅色、控件和滚动条使用固定的 `chromium-neutral-v1` 浅色契约，不读取宿主主题或强调色。该首版契约追求跨宿主一致，不能冒充某个平台原生控件像素。
- Web Audio 未显式指定采样率时固定为 `48000`；硬件视频编码和解码关闭，避免媒体能力从宿主 GPU 分叉。
- DNT 的合法显式布尔值保留；缺失或非法值归一化为 `false`。
- `--fingerprint-platform` 非法时启动失败，不从宿主系统猜测；平台版本、品牌或其他软约束冲突时自动改选并报告。
- 用户额外传入的 `--user-agent` 会被移除，经典 UA 只能由最终平台与品牌契约生成，避免自定义 UA 绕过 UA-CH 一致性检查。

#### 内置联动顺序与冲突规则

中央画像不是逐个独立覆盖字段，而是按固定顺序合成一份不可拆分的画像。实际顺序如下：

| 顺序 | 输入与动作 | 联动结果 |
|------|------------|----------|
| 1 | 检查 `--fingerprint-platform` | 规范为 `windows`、`macos` 或 `linux` 并启用严格画像；平台是后续目录的根约束。 |
| 2 | 解析 `--fingerprint` | 缺失时写入 `trace-browser-default-seed`；报告只保存短哈希，不保存原始种子。 |
| 3 | 选择平台版本 | 合法显式 ID 保留；`auto`、缺失、未知或跨平台 ID 按种子从同平台目录稳定选择。 |
| 4 | 选择虚拟架构 | 显式规范架构优先；`auto` 先尝试由 GPU 家族唯一推导，否则按种子在 `x64`/`arm64` 中选择。构建产物架构只写报告，不限制虚拟架构。 |
| 5 | 选择合成 GPU | 先锁定硬件/软件画像类别，再按平台和虚拟架构过滤；vendor/renderer 只作为目录筛选条件，最终回写完整模板值。 |
| 6 | 生成 UA 与品牌 | 平台、版本和架构生成系统段及 UA-CH；品牌只控制六品牌契约、UA-CH 品牌和兼容产品后缀，不反向改变 GPU 或硬件。 |
| 7 | 选择硬件元组 | `window-size`、色深、CPU、内存和触摸必须共同命中一个目录记录；DPR、工作区和内外置标志随该记录一起产生。 |
| 8 | 选择媒体和布尔项 | 媒体数量从固定目录选择；DNT、Canvas/Audio 开关解析后写成规范 `true`/`false`。 |
| 9 | 强制隔离后端 | 字体改为 strict、GPU 执行改为 SwiftShader、WebRTC 改为安全策略、媒体改为 fake capture，并生成内部派生开关。 |
| 10 | 写诊断报告 | 使用全部最终值生成 JSON；绝对路径、目录创建、序列化或写文件任一步失败都会阻止启动。 |

冲突处理以硬约束优先，不会为了保留一个字符串制造跨平台组合：

| 请求情况 | 实际处理 |
|----------|----------|
| 没有平台，也没有架构/版本/报告 | 中央画像保持禁用；单独传种子、品牌、硬件、字体或 3 个旧版噪声开关不会自动猜平台。 |
| 没有平台但传了架构、版本或报告 | 启动失败，提示这些参数需要 `--fingerprint-platform`。 |
| 平台为空、非法或移动平台 | 启动失败，不读取宿主平台兜底。 |
| 平台别名 `win`/`mac`/`darwin` | 规范为 `windows`/`macos` 并在值发生变化时记录 replacement。 |
| 架构别名 `x86_64`/`amd64`/`aarch64` | 规范为 `x64`/`x64`/`arm64`；显式规范架构仍是硬约束。 |
| 架构为未知值 | 按 `auto` 处理，最终架构和原因写入报告。 |
| 架构为 `auto`，GPU 包含 Apple M、Intel、NVIDIA、AMD、Qualcomm、Adreno、Mali 等可判定家族 | 先按平台兼容性推导架构；例如 macOS Apple M → arm64，macOS Intel/AMD → x64，Adreno/Mali → arm64。 |
| 显式架构与请求 GPU 冲突 | 保留架构，从同平台同架构目录换成兼容 GPU；不静默改架构。 |
| vendor 或 renderer 包含 `swiftshader`、`google inc. (google)` 或 `software` | 明确进入软件画像类别；软件请求不会反向推导架构。 |
| 未传 GPU，或请求了无法命中的普通硬件字符串 | 只从同平台同架构的硬件模板选择；不会因为匹配失败降级成公开 SwiftShader。非空请求被替换时写入报告。 |
| 显式架构在 GPU 或硬件目录中没有记录 | 画像初始化失败；当前 v2 目录为三平台的 x64/arm64 都提供了记录。 |
| 任意一个硬件输入格式错误 | 整组请求视为无效，忽略所有请求约束并按种子重选完整元组；只对用户实际传入的字段逐项记录 replacement。 |
| 硬件字段格式正确但组合不在目录中 | 同样重选一个同平台同架构完整元组，不能分别保留看似合法的单值。 |
| 媒体数量格式错误或不在 4 个目录组合中 | 按种子选择合法组合并报告。 |
| 字体模式为 `compatible` 或其他值 | 严格画像最终统一写成 `strict`；字体目录和 allow-list 不改变平台、架构、GPU 或硬件选择。 |
| 用户传入 `--user-agent`、DPR、GPU 后端或硬件视频开关 | 按“内部派生参数与强制改写”处理，用户值没有最终优先权。 |

稳定选择不是一个全局随机数重复取模，而是为不同类别使用独立作用域：

| 结果 | 稳定选择键 |
|------|------------|
| 平台版本 | 种子 + 平台 + 目录版本 |
| 自动架构 | 种子 + 平台 + 有效平台版本 + 目录版本；可被唯一 GPU 家族推导覆盖 |
| GPU、硬件、媒体、非法品牌替代 | 种子 + 各自作用域 + 平台 + 有效平台版本 + 有效架构 + 目录版本 |
| Canvas、Audio、Client Rects 的具体扰动 | 种子 + API 作用域 + 通道/索引等稳定位置参数 |

因此，合法显式品牌不会改变同一组输入已经选出的平台版本、架构、GPU 或硬件；更换种子、目标平台、有效平台版本、有效架构或目录版本才可能改变这些稳定选择。GPU 的显式家族约束和硬件元组的显式字段则会先缩小候选集，再在候选集中稳定选择。

中央布尔解析器接受 `1`/`true`/`yes`/`on` 和 `0`/`false`/`no`/`off`（不区分大小写、忽略首尾空白），最终统一写成 `true` 或 `false`。空值或其他字符串在严格画像中按非法值处理为 `false`。三个旧版 `--fingerprinting-*` 是“参数存在即启用”的开关，即使写成 `=false` 也仍会启用，使用时不要附加值。

`--window-size` 可解析 `1920,1080`、`1920x1080` 或 `1920X1080`，最终总会规范为逗号格式。`--fingerprint-color-depth`、CPU、内存和触摸值即使能解析，也只有完整组合命中当前目录记录才会保留；首版目录的色深均为 24 位。

#### 不进入中央画像选择的联动

- `--fingerprint-region` 是实例管理端提示。管理端可用它或代理出口国家补全缺失的 `--lang` 和 `--timezone`，随后必须删除 region 参数。
- `--lang` 和 `--timezone` 不属于平台版本/GPU/硬件目录的选择键，也不会写入当前画像 JSON；调用方要保证语言、时区与业务地区需求一致。
- `--fingerprint-font-dir` 只改变私有字体文件来源，`--fingerprint-fonts` 只改变网页可见名称 allow-list；目标平台和版本仍决定默认名称、别名及内置补充目录。
- 三个扩展设置参数只在扩展系统加载完成后修改当前用户配置，不会改变指纹种子或中央画像。

诊断报告示例：

```text
--fingerprint=account-42-device-3
--fingerprint-platform=windows
--fingerprint-platform-version=auto
--fingerprint-architecture=auto
--fingerprint-brand=edge
--fingerprint-profile-report=D:\TraceBrowser\reports\account-42.json
```

报告不会写入原始种子，只保存短种子哈希；主要字段为 `catalogVersion`、`platform`、`architecture.requested/effective/buildArchitecture`、`gpu.templateId/effectiveVendor/effectiveRenderer/capabilities`、经典 UA 系统段、有效 UA-CH/位数/wow64、`brand.contractVersion`、单屏硬件组、`backends` 和逐项 `replacements`。报告路径必须是绝对路径，目录创建或写入失败会阻止带报告参数的启动，避免误以为诊断已落盘。

报告主要字段节选（为便于阅读省略部分硬件和后端字段；`auto` 的具体结果由种子决定）：

```json
{
  "catalogVersion": "chromium-149-profile-catalog-v2",
  "seedHash": "0123456789abcdef",
  "platform": {
    "requestedPlatform": "windows",
    "requestedVersion": "auto",
    "effectivePlatform": "windows",
    "effectiveVersionProfile": "win11-24h2",
    "uaChPlatform": "Windows",
    "uaChPlatformVersion": "19.0.0",
    "architecture": "arm",
    "bitness": "64",
    "wow64": false,
    "classicUaOsInfo": "Windows NT 10.0; Win64; x64",
    "navigatorPlatform": "Win32"
  },
  "architecture": {
    "requested": "auto",
    "effective": "arm64",
    "selectionSource": "seed",
    "buildArchitecture": "x64"
  },
  "gpu": {
    "synthetic": true,
    "hostGpuRead": false,
    "catalogVersion": "chromium-149-profile-catalog-v2",
    "templateId": "win-arm64-qualcomm-adreno-x1-d3d11-r1",
    "requestedVendor": "",
    "requestedRenderer": "",
    "effectiveVendor": "Google Inc. (Qualcomm)",
    "effectiveRenderer": "ANGLE (Qualcomm, Adreno(TM) X1-85 GPU, Direct3D11 vs_5_0 ps_5_0, D3D11)",
    "backend": "d3d11",
    "glVersion": "OpenGL ES 3.0",
    "glslVersion": "OpenGL ES GLSL ES 3.00",
    "softwareProfile": false,
    "capabilities": {
      "webgl1": "webgl1-swiftshader-safe-v1",
      "webgl2": "webgl2-swiftshader-safe-v1",
      "webgpu": "webgpu-swiftshader-safe-v1"
    },
    "replacements": []
  },
  "brand": {
    "id": "edge",
    "uaChBrand": "Microsoft Edge",
    "classicUaSuffix": "Edg",
    "contractVersion": "desktop-brands-v1"
  },
  "hardware": {
    "screenWidth": 1920,
    "screenHeight": 1080,
    "screenCount": 1,
    "deviceScaleFactor": 1.0,
    "colorDepth": 24,
    "hardwareConcurrency": 8,
    "deviceMemory": 8,
    "touchPoints": 0
  },
  "backends": {
    "fonts": "private-strict",
    "theme": "chromium-neutral-v1",
    "webgl": "synthetic-d3d11",
    "webgpu": "synthetic-d3d11",
    "executionGpu": "swiftshader",
    "media": "fake-capture",
    "webrtc": "disable_non_proxied_udp",
    "audioSampleRate": 48000
  },
  "replacements": []
}
```

网页不能直接读取本地报告路径。验收时在 [fingerprint-self-test.html](./fingerprint-self-test.html) 中手动选择该 JSON，并逐项比较网页实测值；报告只说明浏览器最终选择了什么，不代替运行态检测。

虚拟字体系统按以下规则选择字体来源：

1. 未指定 `--fingerprint-platform` 时，不自动启用虚拟字体画像，保持浏览器所在操作系统的正常字体行为。
2. 指定 `--fingerprint-platform`、但未指定 `--fingerprint-font-dir` 时，加载浏览器内置的跨平台公共字体包，再按目标平台的字族映射对外表现为 Windows、macOS 或 Linux 字体画像。
3. 同时指定 `--fingerprint-font-dir` 时，先注册目录字体，再注册内置公共字体包和可选的平台补充包。要覆盖内置映射，目录字体的内部 family 名应使用下表中的目标字族（例如 `Arimo`）；不在映射表内的自定义字族可通过 `--fingerprint-fonts` 显式放行。
4. `--fingerprint-font-mode=strict` 时禁止回退到宿主机字体；目录无效、字体损坏或缺字时也只能使用内置字体包。
5. 中央画像收到 `--fingerprint-font-mode=compatible` 时会改为 `strict` 并报告原因。若以后恢复兼容模式，必须作为独立的非隔离契约发布，不能与严格画像共用验收结果。

当指定 `--fingerprint-platform` 时，虚拟字体模式固定使用 `strict`。需要兼容少数未被内置字体覆盖的字符时，应把有再分发许可的字体放入显式 `--fingerprint-font-dir`，不能借宿主字体兜底。未指定平台时，`--fingerprint-font-mode` 不得单独创建一个隐式平台画像。

`--fingerprint-font-dir` 必须是当前机器上的绝对目录。Windows、Linux 和 macOS 均递归扫描 `.ttf`、`.otf`、`.ttc`、`.otc` 字体文件；外部目录先于内置目录加载，每个来源按 UTF-8 路径排序、去重，并最多接收 4096 个字体文件，避免文件系统枚举顺序影响实例结果。目录不存在、字体损坏或没有可用字体时写入诊断日志，继续尝试内置字体来源。

内置字体先从 `<DIR_ASSETS>/trace_fonts/common` 读取，再读取可选的 `<DIR_ASSETS>/trace_fonts/<规范平台值>` 和 `<DIR_ASSETS>/trace_fonts/<规范平台值>/<版本画像 ID>` 补充目录。当前发行包只需要一份 `common`，不复制多份相同字体；规范平台和版本仍由中央画像决定，不根据宿主系统推断：

```text
trace_fonts/
  common/                 # 当前固定内置包，所有桌面宿主共用
    MANIFEST.json
    LICENSES.txt
    *.ttf / *.ttc
  windows/                # 可选的平台增量，不随当前包创建
    win11-24h2/           # 可选的版本增量
  macos/                  # 可选的平台增量
    macos-15/             # 可选的版本增量
  linux/                  # 可选的平台增量
    ubuntu-24.04/         # 可选的发行版增量
```

平台字族不会假装集成无授权的商业字体，而是确定性映射到私有开源替代字体。网页仍看到目标画像允许的名称，Arimo、Tinos、Cousine 等底层实现名称不会因此自动出现在 `document.fonts.check()` 或 Local Font Access 的可见名单中。

| 请求类别或目标平台名称 | 私有内置字族 |
|------------------------|--------------|
| `system-ui`、`sans-serif`、Windows 的 Arial/Calibri/Segoe UI/Tahoma/Verdana、macOS 的 Arial/Helvetica、Linux 的 DejaVu Sans/Liberation Sans/Noto Sans/Ubuntu | Arimo |
| `serif`、Windows 的 Cambria/Times New Roman、macOS 的 Times/Times New Roman、Linux 的 DejaVu Serif/Liberation Serif/Noto Serif | Tinos |
| `monospace`、Windows 的 Consolas/Courier New、macOS 的 Courier/Menlo/Monaco、Linux 的 DejaVu Sans Mono/Liberation Mono | Cousine |
| `emoji` | Noto Color Emoji |
| `math`、Windows 的 Segoe UI Symbol | Noto Sans Symbols 2 |
| `cursive`、`fantasy` | Gelasio |
| `fangsong` | Noto Sans CJK SC（来自 Noto Sans CJK 可变 TTC） |
| Windows 的 Microsoft YaHei/Microsoft JhengHei/SimHei/SimSun、macOS 的 PingFang SC/PingFang TC/Hiragino Sans GB、Linux 的 Noto Sans CJK SC/WenQuanYi Zen Hei | Noto Sans CJK SC |

字体采用进程私有注册，不安装到 Windows、macOS 或 Linux 的系统字体目录，也不会影响其他应用程序。Windows 在浏览器 DirectWrite 集合和 renderer DWrite 代理中注册，Linux 注册到浏览器进程内 FontService 使用的 Fontconfig，macOS 则在浏览器与每个 renderer 中通过 CoreText 注册；macOS renderer 只获得内置资源和显式 `--fingerprint-font-dir` 的只读沙箱权限。

当前 `strict` 实现使用 fail-closed 隔离。Windows 的 Skia/DirectWrite、renderer DWrite 代理和 Local Font Access 只使用私有字体集合；Linux 用空的系统字体集创建独立 Fontconfig，再只加入应用字体。CoreText 没有等价的进程级“仅自定义集合”开关，因此 macOS 在 Blink 字体匹配、字符 fallback 和 Local Font Access 枚举处核对 `kCTFontURLAttribute`，只接受本进程已注册字体文件的 URL。任一严格集合初始化失败时不得静默恢复宿主集合。虽然底层仍保留旧 `compatible` 解析分支，中央画像会在启动子进程前把它归一化为 `strict`，因此不能把它当成当前严格画像的宿主字体兜底开关。这些限制针对网页字体面，浏览器原生界面在 macOS 上仍可能使用宿主系统字体。

`--fingerprint-fonts` 仍然只是网页可探测字体的显式 allow-list，不表示字体文件目录，也不负责安装字体。未显式传入时，使用平台与版本画像对应的内置清单；Ubuntu、Debian 与 Fedora 不再公开同一份发行版字体名。显式传入时始终优先于默认清单。只要指定了 `--fingerprint-platform`，即使目标平台与宿主平台相同，也应用画像清单，避免同平台实例把宿主额外安装的字体暴露出去。CSS 通用字族会自动加入允许集合，不能用该参数屏蔽 `serif`、`sans-serif`、`monospace`、`system-ui` 等通用 fallback。别名解析检测并拒绝“名称映射回自身”，避免 fallback 再入导致 `STATUS_STACK_OVERFLOW`。

网页可见名称层使用同一份大小写不敏感、去除首尾空白并去重的名单控制 Blink 字体探测和 Local Font Access。`document.fonts.check()`、CSS `local()`/唯一字体名匹配会经过该名单；`queryLocalFonts()` 返回表则按 family、full name 和 PostScript name 过滤。该层只统一“网页能看到哪些名称”，并不能证明同名字族来自虚拟目录；字体文件来源、原生 fallback 和宿主字体隔离仍由严格私有集合负责。

内置字体包来自 Chromium 149 源码 `DEPS` 固定的 `chromium-fonts` 对象：

```text
URL: https://storage.googleapis.com/chromium-fonts/9c07d19d9c5ee1ff94f717e6fb17e0c8c354e6f9
archive size: 33413117 bytes
archive SHA-256: f0e9628f9e43e3f3476cde06a1849058de460e0e037b7449ce0d42b9a73c37d5
```

构建只从该归档选取清单固定的 24 个文件：Arimo、Cousine、Tinos、Gelasio 各四个字形，Noto Sans CJK 可变 TTC、Noto Color Emoji、Noto Sans Symbols 2、Noto Sans Khmer、Noto Sans Tibetan，以及 Lohit Devanagari/Gurmukhi/Tamil。字体本体合计 `48452040` 字节（约 `46.21 MiB`）。`chrome/app/resources/trace_fonts/MANIFEST.json` 固定每个文件的名称、大小和 SHA-256；构建时任一字节不一致都会失败。Chromium 的 `third_party/test_fonts/LICENSE` 也会校验后复制为 `LICENSES.txt`。

归档由 `downloads.ini` 下载。tarball 构建沿用标准下载缓存；`utils/clone.py` 的 clone 构建缓存到保留的 `uc_staging/download_cache`，恢复构建时不会重复下载已通过 SHA-256 校验的归档。传输中断若留下残缺文件，本次运行可能先退出；下次运行会在校验失败后删除该文件并自动重试一次。

桌面发行包的落点如下：

| 构建目标 | 打包位置 |
|----------|----------|
| Windows portable | `chrome.exe` 输出目录下的 `trace_fonts/common` |
| Windows mini-installer | Chrome 版本目录下的 `trace_fonts/common` |
| Linux deb/rpm/tar | 浏览器安装根目录下的 `trace_fonts/common` |
| macOS app | `Chromium Framework.framework/Resources/trace_fonts/common` |

当前内置包不包含 Nerd Fonts；Nerd Fonts/Symbols Nerd Font 以后可作为终端与图标字符补充，但不能替代完整网页字体。内置包不得包含无再分发许可的 Apple、Microsoft 或其他商业系统字体；用户自备字体可通过 `--fingerprint-font-dir` 加载，授权责任由字体提供者承担。

参数优先级如下：

```text
--fingerprint-platform
  -> 选择目标平台字段、内置字体清单和字族映射
--fingerprint-font-dir（可选）
  -> 覆盖同名字族，并补充内置字体包
--fingerprint-font-mode
  -> 严格画像中强制为 strict；当前不允许最后回退到宿主字体
--fingerprint-fonts（可选）
  -> 最终限制网页能够探测到的字体名称
```

使用内置 macOS 字体画像并禁止 Windows 字体泄露：

```text
--fingerprint-platform=macos
--fingerprint-font-mode=strict
```

使用用户提供的字体目录；目录字体不完整时仍只允许回退到内置字体：

```text
--fingerprint-platform=macos
--fingerprint-font-dir=D:\TraceBrowser\fonts\macos
--fingerprint-font-mode=strict
```

Linux 和 macOS 路径示例：

```text
--fingerprint-platform=linux
--fingerprint-font-dir=/opt/trace-browser/fonts/linux
--fingerprint-font-mode=strict

--fingerprint-platform=macos
--fingerprint-font-dir="/Applications/Trace Browser.app/Contents/Resources/fonts/macos"
--fingerprint-font-mode=strict
```

网页字体面需要同时控制字体解析与 fallback、`document.fonts.check()`、CSS `local()`、Local Font Access API 和字体名称枚举。只把字体文件加入 DirectWrite、CoreText 或 Fontconfig，而没有统一这些探测入口，仍会泄露宿主字体。

> 实施状态：中央 `TraceFingerprintProfile` 与 `TraceFingerprintGpuProfile` 已完成三平台版本目录、六品牌、虚拟架构、17 个合成 GPU 模板、架构专属硬件组、单逻辑屏幕、固定浅色主题、48 kHz Audio、虚拟媒体、WebRTC 和 JSON 报告归一化；字体层已完成版本目录、中文/emoji 开源字体、平台别名、严格私有集合、Local Font Access 过滤及别名递归保护。目录 JSON/Schema 与 C++ 补丁均已接入 Actions 前置校验，虚拟架构/GPU 中央契约 16 项单元测试以及 profile、renderer 传播、WebGL1、WebGL2、WebGPU 和 Blink helper 对象已在 Windows x64 源码树增量编译通过；run 29567255609 也已完成 Windows x64 全量编译、链接和打包。Linux/macOS、arm64 构建与三平台运行矩阵仍是发布门禁。

这里的系统伪装针对浏览器向网页暴露的字段，不会把 Windows 可执行文件变成真正的 macOS 或 Linux 内核。Fingerprint 等服务端的 Browser Tampering 还会结合网络出口、IP/代理、活动 CDP、VM、真实性能计时和画像统计稀有度判断；本项目消除受控浏览器字段之间及其与宿主环境之间的确定性矛盾，但不保证固定得到 `tampering=false` 或某个 Suspect Score。需要接近原生画像时，仍应在目标操作系统 runner 上构建和验证。

#### 测试与发布门禁

本地页面 [fingerprint-self-test.html](./fingerprint-self-test.html) 用于对照 JSON 报告和网页实际值。载入报告后至少验证以下项目：

GitHub Actions 的单平台 tag 构建只上传 Actions artifact，不再直接写入 GitHub Release。需要正式发布时，手动运行 `Trace Browser Platform Binary Release`，同时选择 Linux、Windows 和 macOS，打开 `publish_release`，并在完成下面的运行矩阵后显式确认 `release_validation_approved`。最终 `publish` job 只有在三个构建 job 均为 `success` 时才会下载、核对并一次性发布三平台产物和补丁包；`Trace Browser Patch Artifact` workflow 也只保留 Actions artifact，不会绕过该门禁创建 Release。

多架构构建输入如下：`linux_arch=x64|arm64`、`windows_arch=x64|arm64`、`macos_arch=x86_64|arm64`。Linux ARM64 必须由带 `ARM64` 标签的原生 self-hosted runner 执行；Windows ARM64 在现有 X64 runner 上通过 `build.py --arm` 交叉构建，并使用独立的 `E:\trace-browser-actions\chromium-platform-arm64` 缓存目录；macOS 由平台脚本接收目标架构。tag 自动构建仍默认 x64/x86_64，其他架构应使用 `workflow_dispatch` 显式选择。

- `auto` 在相同种子、平台和目录版本下重复启动结果不变；批量不同种子能覆盖多个合法版本，且不出现目录外 ID。
- 合法显式版本保持不变；跨平台或未知版本被同平台版本替换，日志和 `replacements` 同时给出原因。
- 六品牌 × 三平台 × 各平台版本 × 两种虚拟架构逐项比较经典 UA、UA-CH、`navigator.platform`、Brave API、字体、CSS 系统颜色、屏幕/DPR、合成 GPU、Audio、媒体数量和触摸。
- 同一目标画像分别在 Windows、macOS、Linux 宿主启动时，受控字段、Canvas/Audio 自测哈希、字体清单及系统颜色完全相同。
- Window Management 获得权限后仍只返回一个逻辑屏幕；不得出现宿主显示器标签、数量、坐标或 HDR 参数。
- 中文与 emoji 页面不出现方框；切换平台和版本反复加载不触发 `STATUS_STACK_OVERFLOW`；`document.fonts.check()` 与 Local Font Access 不返回目录外字体。
- Windows 10/11 的经典 UA 保持冻结结构，macOS 具体版本不写入冻结系统段，Linux 的 UA-CH `platformVersion` 始终为空。
- 中央契约单元测试、补丁零 fuzz 应用、Windows/Linux/macOS 对应架构编译、发行包字体资产校验和上述运行回归全部通过。

任一门禁失败时必须停止上传 Release。Fingerprint Playground 的 Browser Tampering 和 Suspect Score 只记录为外部观测结果，不作为可以承诺固定值的单元测试断言。

### 指纹面板功能

指纹面板提供以下能力：

- 指纹种子：手动填写或随机生成。没有固定种子时，后端会按实例 ID 补一个稳定种子。
- 指纹预设：内置 Windows/Chrome、macOS/Chrome、Windows/Edge、地区用户等预设。
- 平台版本与诊断：当前可在高级模式中加入 `--fingerprint-platform-version` 和 `--fingerprint-profile-report`；保存后应以报告中的最终画像为准，不能只看输入框请求值。
- 虚拟架构：使用 `--fingerprint-architecture=auto|x64|arm64`；`auto` 按种子稳定选择，并根据架构联动显示合法 GPU 家族。
- 硬件画像一键随机：前端生成请求值并保存，浏览器仍会把分辨率、色深、CPU、内存和触摸作为完整目录元组复核。
- 自动随机硬件画像：该管理策略可能在重启时改变种子或请求字段；每次启动得到的结果仍会被中央目录归一化，但更换种子必然形成新画像。需要 Visitor ID 和基础画像稳定的实例不要启用该轮换策略。
- 地区联动：编辑页地区选择会同步写入 `--fingerprint-region`、`--lang`、`--timezone`。
- 高级模式：以“每行一个参数”的方式查看和编辑原始指纹参数。
- 一致性提示：当前端检测到品牌、平台、WebGL、分辨率等组合不自然时，会提示用户调整。

### 后端启动补全规则

启动时后端会处理 `fingerprintArgs`：

- `--lang` 按实例配置原值传递；代理出口存在精确的 IANA 时区时，启动阶段用该时区覆盖 `--timezone`，保持浏览器时区与代理 IP 一致；无法解析出精确 IP 时区则保留实例原有值，不随机猜测国家或时区。
- `--fingerprint-region` 只作为配置和补全提示使用，最终不会传给浏览器。
- 如果启用 `--fingerprint-auto-hardware=true`，启动时后端会生成缺失的硬件请求值并移除该策略标记；Chromium 随后按目标平台目录验证整个元组，后端生成值不具有最终决定权。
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

所有非直连代理模式（单节点、代理池自动切换、按网站代理路由）都会追加 `--disable-quic`，并强制 WebRTC 使用 `disable_non_proxied_udp`，降低 QUIC 或非代理 UDP 绕过代理导致出口不一致、宿主地址暴露的风险。代理参数始终排在用户启动参数之后；PAC、自动代理、代理绕过列表以及可启用 QUIC 的覆盖参数会被移除。代理池或路由实际选中 `direct://` 时允许按配置回退本地 IP；明确配置为 `direct://` 时不享受代理出口保护。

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

### 扩展启动设置

以下参数也属于实例的 `launchArgs`，用于在浏览器启动后自动设置扩展选项：

| 参数 | 说明 |
|------|------|
| `--trace-browser-extension-developer-mode` | 自动开启当前用户配置的扩展开发者模式。该参数只要存在即生效，不需要填写值。 |
| `--trace-browser-extension-user-scripts=<all|extension_id[,extension_id...]>` | 自动开启扩展详情中的“允许运行用户脚本”。可以使用 `all`，也可以填写一个或多个扩展 ID。 |
| `--trace-browser-extension-incognito=<all|extension_id[,extension_id...]>` | 自动开启扩展详情中的“在无痕模式下启用”。可以使用 `all`，也可以填写一个或多个扩展 ID。 |

扩展系统完成加载后才会执行这些设置，避免扩展尚未注册时写入失败。两个扩展 ID 参数接收的是一个扩展 ID 集合：多个 ID 使用英文逗号分隔，不需要重复写启动参数；它们只作用于当前用户配置中已经安装的扩展，例如：

```text
--trace-browser-extension-developer-mode
--trace-browser-extension-user-scripts=abcdefghijklmnopabcdefghijklmnop,ponmlkjihgfedcbaponmlkjihgfedcba
--trace-browser-extension-incognito=abcdefghijklmnopabcdefghijklmnop,ponmlkjihgfedcbaponmlkjihgfedcba
```

使用限制：

- `--trace-browser-extension-user-scripts` 不会给扩展授予 `userScripts` 权限，只会开启扩展已经声明或可以申请的“允许运行用户脚本”设置；不支持该能力的扩展会跳过。
- `--trace-browser-extension-incognito` 不能绕过扩展 manifest、企业策略或平台限制；扩展不允许无痕模式时会跳过。
- 使用 `all` 时只处理当前实例用户数据目录中已安装的扩展；浏览器运行后新安装的扩展不会自动回填。
- 开启无痕模式权限可能会重新加载已经启用的扩展，因此应在浏览器启动参数中配置，不建议运行中频繁切换。

### 启动参数合并顺序

实例启动时，最终参数大致按以下顺序组合：

1. 系统接管参数：`--user-data-dir`、`--remote-debugging-port`、`--disable-session-crashed-bubble`。
2. 扩展参数：实例绑定扩展会生成 `--load-extension`。
3. 指纹参数：`fingerprintArgs` 经过地区、随机硬件、种子补全后的结果。
4. 实例持久化启动参数：`launchArgs`。
5. 本次启动临时参数：外部启动 API 的 `start.launchArgs` 或内部调用传入的附加参数。
6. 最终代理与防泄漏参数：有效代理转为 `--proxy-server`；非直连代理追加 `--disable-quic`、`--force-webrtc-ip-handling-policy=disable_non_proxied_udp` 和 `--webrtc-ip-handling-policy=disable_non_proxied_udp`。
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
    "--fingerprint=buyer-001-device-1",
    "--fingerprint-brand=edge",
    "--fingerprint-platform=windows",
    "--fingerprint-platform-version=auto",
    "--fingerprint-architecture=auto",
    "--fingerprint-profile-report=D:\\TraceBrowser\\reports\\buyer-001.json",
    "--fingerprint-region=US",
    "--lang=en-US",
    "--timezone=America/New_York",
    "--window-size=1920,1080",
    "--fingerprint-color-depth=24",
    "--fingerprint-hardware-concurrency=8",
    "--fingerprint-device-memory=8",
    "--fingerprint-canvas-noise=false",
    "--fingerprint-audio-noise=false",
    "--fingerprint-fonts=Arial,Segoe UI,Microsoft YaHei,Times New Roman",
    "--fingerprint-font-mode=strict",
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

该示例故意不手写 `--user-agent`、WebGL vendor/renderer、DPR、工作区、主题、WebGPU 和 fake-media 内部开关；中央画像会从最终版本、品牌及硬件目录生成这些值。JSON 中 Windows 路径必须使用双反斜杠。启动后应读取报告确认 `effectiveVersionProfile`、硬件组和 `replacements`，再用自测页核对网页实测值。

## 最佳实践

- 指纹参数统一通过指纹面板或 `fingerprintArgs` 维护，不要混到 `launchArgs`。
- 所有严格实例都显式设置唯一且稳定的 `--fingerprint` 和有效 `--fingerprint-platform`；不要让多个实例共享直接 CLI 的默认种子。
- 平台版本优先使用 `auto` 或文档列出的 ID，不要把 Windows 11 写入经典 UA，也不要给 Linux 伪造发行版 UA-CH 版本。
- 虚拟架构通常使用 `auto`；需要指定时只使用 `x64` 或 `arm64`，并让 WebGL vendor/renderer 从该架构的目录中选择。
- 不手写 `--user-agent`、宿主 GPU、宿主字体或内部派生开关。需要观察归一化结果时传入绝对报告路径，并检查 `replacements`。
- 新画像首次发布前，用 `fingerprint-self-test.html` 验证中文/emoji、UA/UA-CH、虚拟架构、单屏、合成 GPU、Audio、媒体和字体；任一项失败时只保留 Actions artifact，不发布 Release。
- 代理池节点优先使用 `proxyId`；临时单个代理才使用 `proxyConfig`。
- 启用代理池自动切换后，不再维护 `proxyId` 和 `proxyConfig`，只维护切换分组和模式。
- 不要手动覆盖系统接管参数，尤其是 `--user-data-dir`、`--remote-debugging-port`、`--proxy-server`、`--load-extension`。
- 同一实例的 `userDataDir` 应保持稳定，否则 Cookie、登录态、扩展数据和快照关联都会变化。
- 对外部脚本，优先使用 `launchCode`、`keywords`、`tags`、`groupId` 建立稳定选择器，少依赖可改名的 `profileName`。
- 多窗口同步、Cookie 管理、RPA、标签页管理都依赖 CDP 调试端口，应等待 `debugReady=true` 后再执行后续自动化动作。
