---
name: trace-rpa-template-library
description: 设计、实现、扩展或校验 Trace-Browser Lemon-like Designer 的 RPA 工作流模板库，以 Automa 工作流、包、录制器和节点组合为参考基线，再利用 Trace 的 React、Go/Wails、CDP、实例、状态和可观测性形成更强的模板 DAG、结构化向导、节点 Schema、自检、版本和导入导出兼容。用于新增模板、沉淀业务流程、维护电商列表到详情或 SKU 模板、生成可编辑节点图，或为未来知识库准备稳定模板数据。
---

# Trace RPA 模板库

## 模板定义

模板是可编辑、可保存、可导入导出并可由 Runner 执行的工作流图，不是截图、说明文档或不可展开的宏。

设计新模板前，先查 Automa 是否已有相近工作流、包、录制流程或节点组合。保留成熟的步骤组织和配置心智模型，但不要依赖插件运行时，也不把 Automa 模板能力视为上限；使用 Trace 的实例继承、元素选择器、Go CDP Runner、状态存储、日志、恢复和资源保护能力形成可验证增强。

默认复用 canonical template owner：

- `shared/rpa/workflow-templates.v1.json`
- `frontend/src/modules/browser/rpa/workflowTemplates.ts`
- `instantiateWorkflowTemplate`
- `workflowTemplateBlueprints`
- `frontend/src/modules/browser/components/rpa-designer/model/nodeManifest.ts` 下载 envelope projection

先读 [template-contract.md](references/template-contract.md)。设计业务路径时读 [built-in-patterns.md](references/built-in-patterns.md)。实现自检和发布兼容时读 [validation.md](references/validation.md)。

## 工作流程

### 1. 判断是否应该做模板

适合模板：多个现有节点组成稳定业务闭环，用户主要需要回填 selector、变量或少量策略。

不适合模板：底层 Runner 缺失、必须新增不可替代的原子能力、或流程无法用明确图和状态表达。此时先用 `$trace-rpa-node-development` 补节点。

若 Automa 有相近模板或录制结果，先提取节点顺序、分支、变量和用户需回填的配置，再决定直接映射、Trace 增强或重新组合；不要把 Automa 导出的 JSON 当成不可编辑的黑盒模板。

### 2. 定义模板契约

- 模板 ID、名称、版本、适用场景和非目标。
- 节点图、普通/真/假边和循环回边。
- 必填 selector、可选 selector、变量、数据列和输出格式。
- 运行前置条件：当前 URL、实例状态、登录状态、页面位置。
- 失败策略、超时、重试、最大组合、最大循环和资源保护。
- 用户生成后仍需修改的占位项。
- 相对 Automa 基线的增强点，例如实例策略、选择器韧性、增量数据、失败恢复、可观测性或资源保护。

### 3. 生成可编辑工作流

- 模板 blueprint 保存完整 canonical config；动态向导通过 logical ref 覆盖业务字段，不复制整张图。
- 每次生成新 ID，边引用真实 ID。
- `settings` 至少写入 `template`、`templateVersion`、`templateName`。
- `variables` 只写模板需要的初始变量和 `__dataColumns` 等结构。
- 不自动保存覆盖用户画布；覆盖前确认，生成后允许编辑和撤销。

### 4. 加入模板库与向导

- 简单模板可直接生成图。
- selector 多、步骤多或有业务参数时使用结构化向导。
- 向导字段旁可启动元素拾取并自动回填，也可使用最近拾取结果。
- 模板卡片说明产物和前置条件，不用营销式介绍。

### 5. 加入自检与 Schema

- 静态检查节点存在、配置非占位、边完整、真/假分支和循环回边正确。
- 校验节点 type 已注册、字段能被编辑器和 Runner 消费。
- 节点 Schema 导出包含字段、默认值、必填、选项、可见条件、Runner handler、输出端口和运行状态键。
- 保持模板定义可被未来知识库读取，但当前不实现 AI 自动生成。

### 6. 验证和交付

- 验证生成图能保存、重开、导出、导入和再次编辑。
- 对模板生成函数和结构自检添加聚焦测试或纯函数检查。
- 前端构建通过后，列出用户在正式发行版中的最小验收路径。
- 更新模板库和业务专项文档，区分“代码已完成”和“真实网站已验收”。

## 设计约束

- 优先组合现有节点，不为 `open-detail` 等场景轻易复制底层能力。
- 真/假边语义必须与控制节点一致。
- 懒加载采集要有滚动、追加去重和停止保护。
- 详情循环要有来源页、详情 target、关闭回源和对象池耗尽出口。
- 动态 SKU 要有动作组、变化等待、不可选组合和最大组合限制。
- 导出模板要明确 JSON 父子结构、CSV 展开和纯文本格式。
- 模板完成标准不是“能导入 Automa 流程”，而是能在 Trace 中独立编辑、稳定执行、定位问题并复用增强能力。
