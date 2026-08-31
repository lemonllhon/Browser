---
name: trace-rpa-node-development
description: 在 Trace-Browser Lemon-like Designer 中新增、修复或增强 RPA 节点，以 Automa 插件、源码或相近工作流作为最低行为基线，并通过 React、Go/Wails、CDP 和实例体系自主实现且超越它，再完整打通 Block Library、中文编辑器、配置校验、运行模板、元素选择器、控制流、变量状态、日志、导入导出和兼容测试。用于增加节点、借鉴并增强 Automa 功能、补齐编辑器、让节点真实执行或修复节点与选择器、Runner、日志的联动。
---

# Trace RPA 节点开发

## 原则

- 把节点视为端到端契约，不把“出现在 Block Library”当作完成。
- Automa 已有或存在相似能力时，先查 `temp/Automacrx` 的实际插件行为，再查可用的 `temp/automa` 源码；源码目录为空时明确证据缺口，并使用 `$trace-rpa-automa-migration` 的借鉴方法。
- Automa 对齐只是最低基线。保留成熟的用户模型和节点语义，将扩展内部实现转换为 Trace 的 React、Go/Wails、CDP、实例和持久化模式，并从可靠性、可观测性、选择器、数据、实例或设计效率中寻找增强点。
- 不为追求差异而堆功能；增强必须解决真实限制，并保持节点可理解、可组合、可诊断。
- 以 `shared/rpa/node-catalog.v1.json` 为节点数据契约，前端 view registry 和 Go Runner registry 只提供实现映射；不另建平行节点框架。
- 用户可见配置中文化；存储键和节点 type 保持稳定英文标识。
- Runner 控制无插件实例；DOM 能力走 CDP，系统能力走 Go/Wails。
- 保存完整运行状态，但步骤日志只保留诊断摘要，防止长流程内存和数据库膨胀。

开始前读 [node-contract.md](references/node-contract.md)。DOM 节点读 [selector-adaptation.md](references/selector-adaptation.md)。控制流或状态节点读 [runtime-and-control-flow.md](references/runtime-and-control-flow.md)。查节点范围时读 [node-catalog.md](references/node-catalog.md)。

## 开发流程

### 1. 定义节点语义

先写清：

- 对应或最接近的 Automa 节点/工作流、可借鉴部分、Trace 差异和增强项；没有对应能力时标记为 Trace 专属。
- 用户目标、Automa 限制，以及 Trace 要提供的可验证改进；不能只写“完全复刻”。
- `type`、中文名称、分类、用户场景。
- 输入配置、默认值、必填项、可见条件和错误提示。
- 输出字段、`variable:*` 变量和共享运行状态。
- 普通、真、假端口及循环返回路径。
- 是否依赖 DOM、标签页、实例、文件系统、系统 API 或其他节点状态。
- 失败、禁用、重试、超时、取消和从当前节点运行时的行为。

### 2. 实现前端契约

- 在 `shared/rpa/node-catalog.v1.json` 注册默认值、字段、端口、风险和 runtime keys；前端 icon/editor ID 只放 view registry。
- 中文编辑布局由 canonical sections 投影；复杂数据使用现有专用 `ConfigFieldKind`。
- 为动态显示条件添加可导出的 visible schema。
- 在 `normalizeNodeConfigForType` 兼容旧键、旧默认值和新增结构。
- 将用户可复用的输出变量加入运行模板候选。
- DOM 节点补元素选择器写入目标、专属操作、预览和不可用原因。

### 3. 实现 Runner 契约

- 在 `rpa_designer_runner_handlers.go` 注册节点 handler，并保持 catalog/registry exact-set conformance。
- 先解析运行模板和运行实例，再执行节点专用逻辑。
- 返回稳定的结构化输出；需要跨节点的数据写入命名明确的运行变量。
- 超时使用上下文取消；浏览器操作区分页面加载、元素出现和动作完成。
- 不在日志输出整张表、所有变量、全部详情或对象池；依赖现有压缩函数。
- 系统清理、下载、通知、剪切板等能力保持桌面语义，不伪装成页面 JavaScript。

### 4. 接入图和兼容层

- 控制流输出端口与 Runner 分支返回一致。
- 导入 Trace/Automa JSON 时映射旧 type 和旧配置。
- `nodeManifest.ts` 从 shared catalog 投影下载 envelope；不得反向生成第二份 catalog。
- 模板库引用节点时只使用已注册且可运行的配置。

### 5. 验证

- 为纯配置归一化、Runner 核心语义、状态生命周期和回归缺陷添加聚焦测试。
- 运行相关 Go 测试和前端构建；不把测试夹具过期等既有失败误判为本次回归。
- 不自行替用户做正式发行版的真实网页验收。功能完成后说明需要发布，并列出最小验收步骤。
- 同步对应 RPA 文档的已完成、部分完成和待验收状态。

## 禁止事项

- 不只增加表单而漏掉 Runner。
- 不把复杂结构序列化成难维护的自由文本。
- 不静默禁用回填按钮；必须解释节点要求和下一步。
- 不让真/假控制流退化成单一普通连线。
- 不因修复一个服务而破坏其他 Provider、旧工作流或从当前节点运行。
- 不提前加入 AI 自动建流逻辑；节点 Schema 只为未来能力保留稳定输入。
- 不复制 Automa 的 WebExtension 架构限制，也不因已达到 Automa 行为就提前结束开发。
