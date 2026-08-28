# Trace-Browser 指纹参数契约 v2 管理端迁移指南

> 状态：实施指导规范；不代表管理端已经完成修改
>
> 管理端基线：`wails3reactsqliteprotocol` / `b370253e194a04c2086b36af91a85c892e12cd34`
>
> Chromium 目标契约：`C:/Users/Lemon/Desktop/chromium/docs/fingerprint-profile-parameter-contract-v2.md`
>
> Chromium 执行计划：`C:/Users/Lemon/Desktop/chromium/docs/aegis/plans/2026-08-26-fingerprint-profile-parameter-contract-v2.md`

## 1. 目的与边界

本文用于把当前 Trace-Browser 管理端从“保存和随机生成完整硬件参数”迁移为“保存用户意图与稳定安全种子，由 Chromium 生成并验证完整 DevicePersona”。

管理端修改者必须遵守以下边界：

- Trace-Browser 只拥有用户意图、稳定根种子、迁移记录和运行状态展示。
- Chromium Browser 进程是完整 persona、GPU 执行策略和最终 canonical Profile 的唯一所有者。
- 管理端不得生成、选择或持久化完整硬件 persona，也不得把 Chromium 选中的 `personaId` 作为可写配置。
- `personaId`、requested/effective mode、fallback、degraded、隔离级别和运行报告均由 Chromium 回传，管理端只读展示。
- 本次迁移不得删除实例、用户数据目录、Cookie、登录态、备份或旧参数快照。
- 旧格式只允许一个版本感知的兼容读取器；新保存只写 v2，不允许长期双写旧 `fingerprintArgs` 语义和新结构化意图。
- 打开编辑页面必须只读，不得因为页面加载而生成 seed、随机硬件或修改实例。

## 2. 当前代码事实

下列行为已在上述管理端基线中确认，不是推测。

| 当前 owner | 当前行为 | v2 问题 |
| --- | --- | --- |
| `backend/fingerprint_random.go` | 使用 `math/rand` 和当前时间生成 seed、平台、品牌、GPU、CPU、内存、窗口尺寸、字体和媒体组合 | 管理端成为第二个 persona/GPU 选择器；组合可能不属于 Chromium 完整目录 |
| `backend/fingerprint_random.go::validateFingerprintArgsForLaunch` | 所有实例都强制要求有效 platform | 无法保存无 platform 的 native/SwiftShader/WARP 模式 |
| `backend/fingerprint_random.go::resolveFingerprintArgsForLaunch` | 启动时仍可能补全随机硬件 | 同一保存意图在启动边界发生不可审计变化 |
| `frontend/src/modules/browser/utils/fingerprintSerializer.ts` | 保存完整硬件字段，使用 `Math.random()` 生成 seed 和硬件，`unknownArgs` 原样追加 | 前端是第三个随机器；绕过参数可重新进入启动命令 |
| `frontend/src/modules/browser/components/FingerprintPanel.tsx` | 页面包含独立硬件随机器、可编辑 seed、平台版本、报告绝对路径、字体模式；选择 vendor 时随机 renderer | 打开/编辑配置可能改变身份；用户能拼接无效组合 |
| `frontend/src/modules/browser/components/BatchRandomFingerprintModal.tsx` | 批量模式逐实例随机完整设备画像；默认启动参数包含 `--disable-gpu` 和 `--disable-gpu-compositing` | 与 Chromium 中央 GPU 策略冲突 |
| `frontend/src/modules/browser/pages/BrowserEditPage.tsx` | 保存时强制 platform；普通 launchArgs 仍以开放文本保存 | 无平台 GPU 模式被阻止；仍需后端最终过滤 |
| `backend/internal/browser/profile_args.go` | 迁移部分旧参数，但 `fingerprintArgs` 仍是字符串数组权威 | 缺少结构化 v2 intent、迁移状态和字段级验证 |
| `backend/browser_launch_args.go` | 已过滤部分系统接管参数，但未识别普通参数仍可保留 | 外部启动入口仍可能成为策略旁路 |
| `backend/app_instance.go` | 启动前调用管理端随机补全；主要按进程/CDP判断启动 | 缺少 Chromium generation/status/ack 提交确认 |
| `backend/app_cookie.go` | 清理用户数据时重新生成指纹参数 | 清 Cookie 会意外旋转实例身份 |
| `backend/internal/browser/types.go`、`proto/trace/v1/browser.proto` | 主要持久化 `fingerprintArgs`、`launchArgs` 和单一 `runtimeWarning` | 无法表达 v2 intent、迁移阻塞、requested/effective 和 generation 状态 |
| `config.yaml`、`publish/config.init.*.yaml` | 默认指纹参数直接写 platform 等 CLI | 默认设置仍是旧字符串数组，没有模式化意图 |

## 3. 最终所有权模型

```text
Trace-Browser manager
  ├─ 保存 contractVersion=2
  ├─ 保存 requested platform/profile-mode/gpu-mode
  ├─ 保存 manual constraints
  ├─ 生成并保存安全 root seed
  ├─ 保存 region/lang/timezone/window/privacy intent
  ├─ 保存旧格式快照、迁移状态和迁移日志
  ├─ 过滤 launchArgs/unknownArgs 中的策略旁路
  └─ 只读显示 Chromium runtime status/report

Chromium Browser
  ├─ 解析唯一 raw request
  ├─ auto/manual 共用一个 DevicePersona selector
  ├─ 选择并持久化 personaId
  ├─ 决定架构、GPU、CPU、内存、屏幕、DPR、UA、字体、媒体等联动值
  ├─ 验证 Native/SwiftShader/WARP/degraded 实际执行后端
  ├─ 提交唯一 FinalizedResolution/canonical Profile
  └─ 输出 generation-tagged status/report/log
```

## 4. 当前与最终行为对照

| 功能 | 当前行为 | v2 最终行为 |
| --- | --- | --- |
| 模式分流 | 保存时强制 platform | 由 platform 是否存在分流；不增加第四个顶层持久化字段 |
| 平台画像 | 前端/Go 生成完整硬件组合 | `platform + profile-mode=auto/manual`；Chromium 生成完整 persona |
| 无平台模式 | 保存和启动被阻止 | 允许省略/native、SwiftShader、Windows WARP |
| 参数优先级 | platform/GPU/内部开关可能混合 | platform 最高；有 platform 时不生成 `gpu-mode` |
| 自动画像 | `auto-hardware=true`，多处随机硬件 | 保存 `profileMode=auto` 和稳定 seed；不保存完整硬件 |
| 手动画像 | 任意字段拼接，冲突通常只警告或替换 | 至少一个手动约束；约束必须匹配同一 DevicePersona，否则阻止保存/启动 |
| GPU | 前端静态随机 vendor/renderer | auto 不选择 GPU；manual 只保存目录约束 |
| 架构 | 独立随机 x64/arm64 | auto 由 persona 输出；manual 是完整 persona 的硬约束 |
| 屏幕 | 分辨率写入 `--window-size` | 区分窗口尺寸、逻辑屏幕、可用工作区和 DPR |
| Seed | 普通输入框；`Math.random`/`math/rand` | 后端 `crypto/rand` 生成并持久化；UI 不可查看或编辑原始 seed |
| 批量创建 | 每个实例随机完整硬件 | 每个实例只生成独立安全 seed；复用同一 intent 模板 |
| 复制实例 | 依赖默认参数或随机完整硬件 | 复制用户 intent，但生成新 seed；不复制 Chromium `personaId` |
| 编辑实例 | 页面加载可注入 seed/硬件默认值 | 只读加载；只有显式保存才写变更 |
| 清理 Cookie/缓存 | 可能重生成指纹 | 不旋转 seed/persona；身份轮换必须是独立显式操作 |
| 高级参数 | `unknownArgs` 原样保留 | 采用允许列表；策略开关拒绝/过滤并返回字段级错误 |
| 字体模式 | strict/compatible 可选 | 删除选择项；platform 固定 strict |
| Canvas/ClientRects | 三个旧入口仍可保存 | Canvas 图像/文本合并中央策略；ClientRects 退役并迁移警告 |
| 报告路径 | 用户填写绝对路径 | 普通 UI 删除；管理端按 UDD/launch generation 生成内部诊断路径 |
| 启动成功 | 主要根据进程、端口和 CDP | 必须收到匹配的 Chromium generation/status，写 ack 后才标记 Running/DebugReady |
| 降级展示 | 一个 `runtimeWarning` 字符串 | 展示 requested/effective、configuration/runtime fallback、degraded、isolationLevel、migration block |

## 5. v2 管理端持久化模型

不要继续把 `fingerprintArgs []string` 作为新记录的业务权威。建议在现有 Profile 中增加结构化版本字段；具体使用独立列还是版本化 JSON 由当前 SQLite/DAO owner 决定，但必须只有一个 v2 写入 owner。

```json
{
  "contractVersion": 2,
  "rootSeed": "manager-secret-not-returned-to-normal-ui",
  "requestedPlatform": "windows",
  "requestedProfileMode": "auto",
  "requestedGpuMode": null,
  "manualConstraints": {},
  "localeIntent": {
    "region": "CN",
    "lang": "zh-CN",
    "timezone": "Asia/Shanghai"
  },
  "windowIntent": {"width": 1280, "height": 800},
  "privacyIntent": {
    "webrtcPolicy": "disable_non_proxied_udp",
    "doNotTrack": false
  },
  "migration": {
    "status": "current",
    "reason": null,
    "legacySnapshotId": null,
    "warnings": [],
    "journalRevision": 1
  }
}
```

约束：

- `rootSeed` 使用 `crypto/rand`，编码格式固定且长度足够；不得由 profileId、时间、PID、`Math.random` 或 `math/rand` 推导。
- 普通 Profile API 和前端响应不返回原始 seed；只允许显示是否已生成或 seed digest。
- 管理端不得添加可写 `personaId`。Chromium 回传的 persona ID 进入只读 runtime projection。
- auto 模式的 `manualConstraints` 必须为空。
- manual 模式必须至少有一个约束。
- 无 platform 时 `requestedProfileMode=null`、`manualConstraints={}`，只允许 `requestedGpuMode`。
- 有 platform 时 `requestedGpuMode=null`；UI 可以显示“严格画像固定 SwiftShader 执行”，但不能保存执行后端覆盖。

## 6. 公开输入和手动约束

### 6.1 顶层输入

```text
requestedPlatform     = null | windows | linux | macos
requestedProfileMode  = null | auto | manual
requestedGpuMode      = null | native | swiftshader | warp
```

生效规则：

- 有 platform：profile mode 缺省等同 auto；gpu mode 不参与启动参数。
- 无 platform：profile mode 必须为空；gpu mode 缺省等同 native。
- WARP 只在 Windows 宿主执行；Linux/macOS 请求由 Chromium 规范化为 SwiftShader 并报告。
- 新 UI 只能产生枚举内值。外部原始 CLI 的非法 gpu mode 由 Chromium 安全兜底，但管理端结构化保存不得主动写入非法值。

### 6.2 manual 的 15 个约束

```text
platformVersion
architecture
brand
colorDepth
hardwareConcurrency
deviceMemory
touchPoints
canvasNoise
webglVendor
webglRenderer
audioNoise
fonts
mediaDevices
screenSize
dpr
```

这些字段只是完整 DevicePersona 的硬约束，不是 15 个独立随机器。管理端只做格式和明显模式冲突验证；最终目录匹配、别名规范化和能力可执行性由 Chromium 决定。

### 6.3 不属于 persona 选择器的输入

```text
region
lang
timezone
windowSize
webrtcPolicy
doNotTrack
diagnosticReportRequested
authorizedFontDir
```

- `windowSize` 是真实窗口大小，不是网页逻辑屏幕。
- `screenSize` 和 `dpr` 只允许 platform+manual。
- `region` 仅属于管理端，不传 Chromium；它可以协调 lang/timezone。
- report/font-dir 从普通 UI 移出，只保留开发、诊断或授权入口。

## 7. CLI 组装规则

CLI 必须由一个后端 finalizer 从结构化 intent 生成。React、Serializer、导入器、LaunchCode API 和批量创建不得直接拼接 fingerprint CLI。

### 7.1 platform + auto

```text
--fingerprint=<stable-internal-seed>
--fingerprint-platform=windows|linux|macos
--fingerprint-profile-mode=auto
```

可追加 lang、timezone、window-size、DNT，以及后端生成的诊断报告路径。不得追加 manual 字段、`gpu-mode`、ANGLE、Dawn 或 raw UA。

### 7.2 platform + manual

```text
--fingerprint=<stable-internal-seed>
--fingerprint-platform=<platform>
--fingerprint-profile-mode=manual
--fingerprint-architecture=<constraint>       # 仅当用户指定
--fingerprint-webgl-vendor=<constraint>       # 仅当用户指定
--fingerprint-webgl-renderer=<constraint>     # 仅当用户指定
--fingerprint-screen-size=<logical-width,height>
--fingerprint-dpr=<value>
```

其余手动字段按是否存在序列化。不得为未指定字段生成随机补充值。

### 7.3 无 platform

```text
--fingerprint=<stable-internal-seed>
--fingerprint-gpu-mode=native|swiftshader|warp  # native 可省略
```

不得追加 architecture、vendor、renderer、screen-size、DPR、font-dir 或完整 persona 字段。

### 7.4 用户参数面必须阻止的开关

以下参数不能从 `fingerprintArgs`、`launchArgs`、`unknownArgs`、导入文件、备份、复制、LaunchCode API 或额外启动参数进入最终命令：

```text
--disable-gpu
--disable-gpu-compositing
--use-angle
--use-webgpu-adapter
--enable-unsafe-swiftshader
--enable-unsafe-webgpu
--disable-software-rasterizer
--user-agent
--force-device-scale-factor
--touch-events
--trace-fingerprint-*
```

Chromium 内部仍可派生其中一部分开关，但管理端用户输入不能提供。过滤发生时应返回稳定 reason code，而不只是日志警告。

## 8. 旧记录一次性迁移

迁移分为只读预检、用户确认、原子提交三个阶段。实现代码可以先落地，但不得在没有迁移快照和用户确认的情况下批量修改现有实例。

### 8.1 只读预检

必须扫描所有入口：

- Profile `fingerprintArgs` 和 `launchArgs`
- 全局 `defaultFingerprintArgs` 和 `defaultLaunchArgs`
- SQLite Profile 记录
- 备份、恢复、导入、复制、云同步
- LaunchCode/Profile API
- 前端 `unknownArgs`
- 旧默认 YAML

每个实例输出转换结果、警告、阻塞原因和原始参数快照摘要；预检不能写回数据库。

### 8.2 转换规则

| 旧状态 | v2 结果 |
| --- | --- |
| `auto-hardware=true` | `profileMode=auto`；旧硬件/GPU/架构/字体值只进入快照，不进入活动 intent |
| 有 platform、无 auto 标记、无手动字段 | `profileMode=auto` |
| 有 platform、存在任意手动字段 | `profileMode=manual`；保留为约束，等待 Chromium 验证 |
| 无 platform、可证明旧 SwiftShader | `gpuMode=swiftshader` |
| 无 platform、可证明完整 WARP | `gpuMode=warp` |
| 无 platform、完整证据证明不存在软件/WARP意图 | `gpuMode=native` 或省略，并记录证明依据 |
| 无 platform、旧 GPU 意图未知/不完整/矛盾 | `migrationStatus=needs-user-resolution`；`requestedGpuMode=null`；禁止启动 |
| 旧 font-mode | 删除活动值；platform 内部显示 strict |
| 旧 Canvas image/measureText | 合并为中央 Canvas intent/tombstone |
| 旧 ClientRects | 退役并记录迁移警告 |

不得把“缺少字段”当成 native 证据，也不得把模糊旧记录交给 Chromium 的 invalid-gpu-mode 兜底。

### 8.3 原子提交

- 提交前保存可恢复的旧参数快照和迁移 journal。
- 同一事务写入 v2 intent、迁移 revision 和旧格式 tombstone。
- 失败时回滚到完整旧记录，不能留下半迁移状态。
- 转换器必须幂等；重复运行不能换 seed 或改变已确认意图。
- 新保存只写 v2；旧读取器不再参与正常启动路径。

## 9. 启动状态与 Chromium 握手

端口打开或 Chrome 进程存在不能单独代表指纹画像已经提交。

使用 Chromium 计划锁定的 UDD 文件协议：

```text
<user-data-dir>/Trace Fingerprint/runtime-status-v2.json
<user-data-dir>/Trace Fingerprint/runtime-ack-v2.json
```

Chromium status 至少包含：

```text
schemaVersion
generation
launchNonce
pid
state
profileDigest
reportGeneration
errorCode
effectiveMode
```

管理端启动流程：

1. 启动前记录旧 status 的摘要和元数据。
2. 生成本次 launchNonce，组装唯一最终 CLI。
3. 启动 Chromium，等待新的 status。
4. 只接受 PID、launchNonce、generation、schema 完整且与本次启动匹配的 finalized 状态。
5. 请求报告时，验证 report generation 与 status 一致。
6. CDP 稳定后写入匹配的 ack。
7. ack 成功后才设置 Running/DebugReady。
8. fallback/degraded/terminal/migration 状态进入结构化 UI，不重新计算 Chromium 策略。

## 10. UI 改造规范

### 10.1 顶层布局

提供两个互斥入口：

- 平台画像：选择 Windows/Linux/macOS，内部选择 auto/manual。
- 无平台 GPU：Native/SwiftShader/WARP。

不要创建一个可持久化的重复 `topLevelMode`；它只是 UI 对 `requestedPlatform` 是否存在的投影。

### 10.2 auto UI

- 显示目标平台和“由 Chromium 自动生成完整画像”。
- 不显示 vendor/renderer/architecture/CPU/内存/屏幕随机按钮。
- seed 只显示“已生成/摘要”，不提供普通输入框。
- Chromium 启动完成后只读显示 persona、公开 GPU、执行 GPU 和能力摘要。

### 10.3 manual UI

- 展示 15 个可选约束。
- 至少一个约束才能保存。
- vendor/renderer 提供目录别名输入或后续从 Chromium catalog API 获取的候选项；前端不得随机补 renderer。
- 冲突由保存预检和 Chromium 结果以字段级错误展示，不自动替换用户选择。

### 10.4 无平台 UI

- Native：明确提示暴露真实宿主 GPU。
- SwiftShader：明确提示诚实公开软件 GPU。
- WARP：标注 Windows-only、WebGL only、WebGPU unavailable；非 Windows 宿主提示将由 Chromium 规范化为 SwiftShader。
- degraded 只作为运行状态展示，不是第四个可选模式。

### 10.5 迁移和运行状态

UI 至少显示：

```text
requestedPlatform / effectivePlatform
requestedProfileMode / effectiveProfileMode
requestedGpuMode / effectiveGpuMode
configurationFallbackOccurred / reason
runtimeFallbackOccurred / reason
effectiveRuntimeStatus
isolationLevel
personaId（只读）
presentationGpu
executionGpu
migrationStatus / migrationReason
```

## 11. 逐文件修改指导

| 文件/owner | 修改要求 |
| --- | --- |
| `backend/fingerprint_random.go` | 拆除完整硬件随机器；增加 v2 intent 校验、CLI finalizer、安全 seed owner 和只读旧格式转换器；迁移完成后删除 `math/rand` 硬件路径 |
| `backend/fingerprint_random_test.go` | 改为模式矩阵、secure seed 稳定性、manual minimum、无平台模式、旁路拒绝和迁移夹具测试 |
| `frontend/src/modules/browser/utils/fingerprintSerializer.ts` | 改成 v2 结构化 intent serializer；删除 `Math.random`、硬件模板、原样 `unknownArgs`；只序列化允许字段 |
| `frontend/src/modules/browser/components/FingerprintPanel.tsx` | 按第10节重做模式 UI；删除普通 seed、report path、font-mode 和完整硬件随机按钮 |
| `frontend/src/modules/browser/components/BatchRandomFingerprintModal.tsx` | 批量创建只生成独立 seed；删除“随机完整设备画像”；移除默认 `--disable-gpu*` |
| `frontend/src/modules/browser/pages/BrowserEditPage.tsx` | 去掉 platform 强制要求；按模式验证；打开旧实例只读预检，不在 effect/init 中写值 |
| `backend/internal/browser/types.go` | 增加 versioned fingerprint intent、migration、runtime projection；旧 `FingerprintArgs` 仅作迁移输入 |
| `proto/trace/v1/browser.proto`、wire/API 映射 | 增加结构化 v2 字段和只读 runtime/migration 状态；普通 API 不返回 raw seed |
| `backend/internal/browser/profile.go`、DAO/SQLite | 新建、更新、复制、默认值、备份、导入都使用一个 v2 owner；复制生成新 seed；编辑/清 Cookie 保留 seed |
| `backend/internal/browser/profile_args.go` | 变成旧格式读取/分类器和最终旁路负向过滤；迁移完成后旧噪声不再是活动参数 |
| `backend/browser_launch_args.go` | 所有启动入口统一过滤底层 GPU/UA/内部参数；拒绝 reason code 可观察；不得仅记录后继续 |
| `backend/app_instance.go` | 删除启动时硬件随机补全；调用唯一 CLI finalizer；实现 status/ack generation 握手 |
| `backend/app_cookie.go` | 清 Cookie/缓存不改变 seed/persona；另设显式“轮换身份”操作（如产品需要） |
| `backend/internal/config/config.go`、`config.yaml`、`publish/config.init.*.yaml` | 默认配置迁移为 v2 intent；不再默认注入完整硬件或 `--disable-gpu*` |
| 备份/云同步/LaunchCode/Profile API | 读取旧格式、只写 v2；过滤 raw bypass；保留迁移快照；不得在外部 API 接受 personaId |

## 12. 退役顺序

退役对象属于代码退役，不是用户数据删除。

1. 先增加结构化 v2 model、读取器和 finalizer。
2. 迁移创建、编辑、复制、批量、启动、导入、备份和 API 调用方。
3. 增加负向测试，证明旧随机器和 raw bypass 不再承载行为。
4. 删除前端硬件随机器。
5. 删除 Serializer 硬件随机器和 `unknownArgs` 原样拼接。
6. 删除 Go 完整硬件随机器和启动时随机补全。
7. 保留一个只读旧格式转换器和五个 tombstone，直到迁移窗口结束。
8. 不删除旧实例数据；已迁移记录保留 snapshot/journal 用于恢复和审计。

## 13. 必须覆盖的入口

仅修改编辑页和启动函数不算完成。以下入口必须全部通过同一 v2 owner：

- 新建实例
- 编辑实例
- 复制实例
- 批量创建
- 默认设置
- 启动实例
- 启动码/HTTP Profile API
- 临时 extraLaunchArgs
- 备份/恢复
- 导入/导出
- 云同步
- Cookie/缓存清理
- 用户数据目录恢复
- 配置文件/YAML 默认值
- 前端高级参数文本区

## 14. 测试与交付证据

管理端 AI 完成后至少提供以下证据。

### 14.1 Go 测试

- platform auto/manual 和无 platform GPU 模式矩阵。
- 每个新实例使用不同 secure seed，同实例编辑/重启保持 seed。
- manual 无约束、auto 混入手动字段、平台/模式冲突。
- `launchArgs`、额外参数、LaunchCode、备份和 unknown 参数无法注入底层 GPU/UA 开关。
- 旧 auto/manual/SwiftShader/WARP/native/ambiguous 迁移夹具。
- 迁移预检只读、事务回滚、幂等、快照恢复。
- 复制生成新 seed；备份恢复同一实例保留 seed；清 Cookie 不换 seed。
- runtime status PID/nonce/generation/report mismatch、旧状态重放和 ack 重试。

### 14.2 前端验证

- `npm run build` 通过。
- auto 页面不再生成完整硬件。
- manual 至少一个约束且字段级冲突可见。
- 无 platform Native/SwiftShader/WARP 可以保存。
- seed/report/font-mode 不再是普通输入。
- 旧实例页面打开不产生保存差异。
- migration blocked、fallback、degraded、persona 状态展示正确。

### 14.3 负向源码检查

最终活动路径不得出现：

```text
Math.random() 用于指纹 seed/persona
math/rand 用于指纹 seed/persona
randomHardwareFingerprintConfig
randomHardwareFingerprintArgs
fingerprint-auto-hardware 作为新写入
fingerprint-font-mode 作为新写入
三个旧 fingerprinting noise 开关作为新写入
unknownArgs 原样进入最终 Chromium argv
管理端持久化可写 personaId
```

### 14.4 跨仓核验输入

交付时记录：

- Trace-Browser 完整 commit SHA。
- v2 schema/model 版本。
- 所有迁移入口和测试列表。
- 最终 CLI 捕获夹具。
- runtime status/ack 夹具。
- 五个 tombstone 的零活动 owner 检查。
- 未执行真实用户数据迁移的声明，或经明确授权后的迁移/回滚证据。

## 15. 完成定义

管理端侧只有同时满足以下条件才算完成：

- 前端、Serializer、Go 不再生成完整硬件 persona。
- 每个实例只有一个安全稳定 seed owner。
- 所有新写入使用结构化 v2 intent。
- auto/manual/无平台 GPU 模式在所有入口一致。
- 所有底层 GPU/UA/内部开关无法从用户参数进入最终 argv。
- 旧记录迁移是只读预检、快照、确认、原子写入和可回滚的。
- 模糊旧 GPU 意图阻止启动，不静默转 native。
- 管理端不写 personaId，只接受 Chromium generation-tagged 结果。
- 打开编辑页、清 Cookie、普通重启不会旋转身份。
- 管理端 commit SHA 可被 Chromium schema-v2 跨仓审计固定引用。

在 Chromium T4 原生运行矩阵通过之前，管理端只能标记为“代码完成、待跨仓运行时验收”，不得声明整个指纹契约已经实现。
