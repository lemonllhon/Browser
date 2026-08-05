# Automa 插件与源码借鉴方法

## 参考输入

- `temp/Automacrx`：Automa 插件解压产物。用于确认 manifest、页面入口、运行时 bundle、资源、实际交互和配置字段。
- `temp/automa`：Automa 本地源码目录，来源为 `https://github.com/AutomaApp/automa.git`。每次任务先确认当前 HEAD；目录为空或缺少目标文件时不能声称已核对源码实现。
- `AutomaApp/automa`：官方上游。需要精确源码或本地目录为空时，按用户要求或任务需要查询，并记录所用 commit/tag。
- Trace 当前代码、文档、工作流和运行日志：用于判断已有实现和增强落点。

插件产物可以证明行为和字段存在，但压缩 bundle 中推断出的内部结构只能标记为推断。源码可以证明组件和执行路径，但仍需以当前 Trace 契约为实现边界。

## 借鉴步骤

### 1. 找到最近的 Automa 能力

- 已有节点：按节点中文名、英文 type、字段名、`Edit` 组件和执行 handler 搜索。
- 新需求：先判断它对应单节点、多个节点组合、录制器、元素选择器、Dashboard 页面还是工作流模板。
- 没有完全一致的功能时，选择最接近的用户模型，不强行制造一一对应。

建议搜索：

```powershell
rg -n "节点名|block-type|字段名|Edit" temp\automa temp\Automacrx
```

优先检查：

- `src/components/newtab/workflow/edit/Edit*.vue`：节点编辑字段和交互。
- `src/workflowEngine/blocksHandler/handler*.js`：节点运行语义。
- `src/workflowEngine/blocksHandler.js`：节点分发关系。
- `src/workflowEngine/WorkflowEngine.js`：执行图和生命周期。
- `src/components/content/selector/`：页面元素选择器行为。

### 2. 提取公开契约

记录以下内容，不只记录页面外观：

- 节点分类、名称、图标和默认配置。
- 编辑字段、显示条件、校验、提示和动态列表。
- 输入模板、输出变量、表格列和共享状态。
- 普通/真/假端口、循环回边和停止条件。
- 元素拾取、frame/shadow DOM、标签页和下载等浏览器约束。
- 执行成功、失败、超时、重试、取消和日志语义。
- 工作流导入导出、版本迁移和旧字段兼容。

### 3. 映射到 Trace

为每项契约选择：

- `直接映射`：用户语义一致，只转换技术栈。
- `原生增强`：保留 Automa 操作方式，用 Go CDP、实例、系统通知、文件选择、账号池或持久化增强。
- `组合模板`：多个现有节点即可形成可靠闭环，不新增重复原子节点。
- `Trace 专属`：Automa 没有对应能力，按 Trace 实例与桌面架构设计。

不得把插件消息总线、扩展存储或 extension API 直接作为 Trace Runner 依赖。

### 4. 形成增强方案

增强方案至少说明：

- Automa 原有能力与证据位置。
- Trace 已有能力与缺口。
- 保留的交互和配置语义。
- 新增的实例、CDP、选择器、状态、日志、模板或资源保护能力。
- 对旧工作流的兼容和迁移方式。
- 代码、文档和用户验收落点。

## 新需求决策

收到新需求时默认执行以下顺序：

1. 在 Automa 插件和源码中找相似能力。
2. 在 Trace 节点和模板库中找可复用能力。
3. 判断应增强现有节点、组合模板还是新增节点。
4. 用 Trace 原生架构实现，并保留可导入导出、可编辑和可诊断性。
5. 将结论更新到迁移矩阵、节点适配文档或模板库文档。

参考 Automa 不等于逐行复制。直接复用源码前先检查对应版本的许可证；仅借鉴行为时也要记录差异，避免把“类似”写成“完全一致”。
