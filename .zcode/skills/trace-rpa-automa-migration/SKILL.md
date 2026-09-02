---
name: trace-rpa-automa-migration
description: 分析 Automa 源码、扩展行为和工作流节点，把它作为功能基线而非最终目标，并规划由 Trace-Browser 自主实现且超越 Automa 的 Lemon-like Designer、Go CDP Runner 与 RPA 管理体系。用于梳理 Automa 功能、设计 Trace 原生增强、维护 RPA 迁移计划、划分实施阶段、判断完成度，或评估某项能力应借鉴、增强、重做、组合还是暂缓。
---

# Trace RPA Automa 迁移规划

## 核心口径

- 将历史需求里的 `ERP` 统一解释为 `RPA`，除非用户明确指业务 ERP 系统。
- 使用产品名 `Lemon-like Designer`，不要恢复 `Automa-like Designer`。
- Automa 是可学习的功能与交互基线，不是 Trace 的产品边界；不得以“和 Automa 一样”作为最终完成标准。
- 目标是理解 Automa 为什么这样设计，保留有效的用户心智和工作流语义，再用 Trace 自主的 React、Go/Wails、CDP、实例体系重新实现并形成更强能力。
- 目标不是在浏览器中安装 Automa 扩展，而是由 Trace-Browser 原生 Go CDP Runner 驱动无插件实例。
- Designer 核心能力优先于 RPA 任务调度；只有 Designer 工作台、节点、Runner、存储、日志、导入导出和模板能力稳定后，才联动任务管理与调度。
- AI 对话建流和知识库属于最后阶段。除非用户重新明确授权，不把 AI 写成当前实现任务或已完成功能。

## 证据优先级

按以下顺序确认事实：

1. 用户最新需求和用户提供的工作流、运行日志、截图。
2. Trace-Browser 当前代码和数据库契约。
3. `docs/` 中的 RPA 专项文档。
4. `temp/automa` 中的 Automa 源码；目录为空时明确记录缺失。
5. `temp/Automacrx` 中的扩展解压产物，仅用于验证运行时入口和可见行为，不把 bundle 反推结果当成源码事实。
6. Automa 上游源码或文档；只有需要最新事实或用户要求时再联网核对。

先读 [project-map.md](references/project-map.md) 和 [beyond-automa-principles.md](references/beyond-automa-principles.md)。需要从插件或源码借鉴已有功能、为新需求寻找 Automa 参照时读 [automa-reference-method.md](references/automa-reference-method.md)。需要定位节点注册表、编辑组件、Runner、content handler、元素选择器或录制器时读 [automa-source-map.md](references/automa-source-map.md)。需要完整节点和 Dashboard 对照时读 [capability-matrix.md](references/capability-matrix.md)。需要重排阶段或更新落地文档时读 [migration-gates.md](references/migration-gates.md)。

源码更新或不确定目录状态时运行：

```powershell
powershell -ExecutionPolicy Bypass -File scripts/scan_automa_source.ps1 -AutomaRoot temp/automa
```

脚本输出当前 commit、版本、节点注册信息，以及 Edit、workflow handler、content handler 的匹配关系。它只读取源码，不安装依赖、不构建 Automa。

## 工作流程

### 1. 建立能力基线

- 记录 `git -C temp/automa rev-parse HEAD` 和 `package.json` 版本，避免把不同版本行为混在一起。
- 对已有功能和新需求都先查找最接近的 Automa 节点、编辑界面、工作流组合或 Dashboard 功能；没有对应能力时再设计 Trace 专属方案。
- 找到 Automa 对应页面、Edit 组件、节点默认配置、执行 handler、状态存储和导入导出结构。
- 找到 Trace-Browser 对应注册表、中文编辑布局、Runner case、元素选择器适配、日志和持久化实现。
- 对每项能力标记：`已完成`、`部分完成`、`未完成`、`明确暂缓`。
- “页面存在”不等于完成；编辑、运行、状态、日志、导入导出和回归缺一时最多标记部分完成。

### 2. 做迁移决策

对每项能力选择一种路径：

- `直接映射`：语义、配置和输出基本一致。
- `原生增强`：保留 Automa 用户模型，但用 CDP、实例和桌面能力增强。
- `组合模板`：不新增孤立节点，用现有节点图表达高阶能力。
- `Trace 专属`：实例绑定、指纹重置、系统通知、账号池等桌面原生能力。
- `暂缓`：AI、外部云协作或当前没有运行闭环的能力。

说明选择理由、兼容边界、迁移风险和至少一项 Trace 增强价值，不要求内部实现照搬 Vue 或扩展 API。若没有合理增强项，也要说明为什么保持等价行为已经是当前最优选择。

借鉴 Automa 时保留成熟的交互概念、配置语义、节点输出和工作流组合；实现层优先转换为 Trace 的 React、Go/Wails、CDP、实例和持久化模式。在直接复制源码前检查上游许可证与版本，不把扩展 bundle 或浏览器扩展 API 变成正式运行依赖。

不得复制 Automa 的历史限制。扩展存储容量、content script 生命周期、单浏览器上下文、弱可观测性或选择器脆弱性等问题，应利用 Trace 桌面端和实例架构重新设计。

### 3. 设计落地架构

- Designer 窗口负责工作流、包、计划、存储、日志、设置、元素选择器。
- Go 后端负责运行图、CDP、实例生命周期、变量/表格、下载、通知、计划和运行日志。
- 元素选择器通过当前运行实例的 CDP 连接工作；开始拾取和列表拾取应自动连接。
- 工作流定义保持可导入导出、可版本化、可由模板生成；运行状态与定义分离。
- RPA 管理页只消费稳定的 Designer 工作流和计划，不复制 Designer 内部实现。

### 4. 输出可执行计划

计划必须包含：

- 当前事实和证据位置。
- 范围、非目标、依赖和数据契约。
- 按风险排序的阶段，每阶段有明确产物和退出条件。
- 前端、后端、数据库、Runner、元素选择器、导入导出、日志、文档的文件级落点。
- 兼容旧工作流的归一化或迁移策略。
- 相对 Automa 的保留项、重做项和明确增强项，并给出可验证的价值指标。
- 用户验收点；真实网页和正式发行版验收留给用户执行。

## 维护规则

- 不用“完全复刻”掩盖实现差异；逐项说明兼容度。
- 不把 Automa 功能清单当作上限；完成度同时检查功能基线、Trace 原生实现和增强价值。
- 已完成与待完成分开记录，不能删除历史遗留项来制造完成感。
- 新增节点能力时改用 `$trace-rpa-node-development`。
- 新增模板、向导或模板自检时改用 `$trace-rpa-template-library`。
- 用户要求更新迁移文档时，先核对代码和运行证据，再更新状态。
