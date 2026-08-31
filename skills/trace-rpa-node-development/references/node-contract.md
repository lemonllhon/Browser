# 节点端到端契约

## 必改表面

1. 类型、默认配置、字段和端口：`shared/rpa/node-catalog.v1.json`。
2. Block Library：canonical catalog consumer + frontend node view registry。
3. 中文编辑布局：canonical sections 投影、`ConfigFieldDefinition` 和必要的 UI-only override。
4. 配置归一化：`normalizeNodeConfigForType`。
5. Runner 分发：`rpa_designer_runner_handlers.go` registry。
6. 节点专用 Go/CDP 执行函数。
7. 输出变量、表格或专用运行状态。
8. 控制流端口和下一节点选择。
9. 元素选择器适配；非 DOM 节点记录不适配原因。
10. Trace/Automa 导入别名和导出 Schema。
11. 步骤日志、错误、超时和状态恢复。
12. catalog schema、strict validator、Runner exact-set、前端聚焦测试、构建和文档。

## 配置规则

- 默认值必须能直接保存和重新打开。
- 布尔、数字、数组、对象保持真实类型；只在兼容旧定义时接受字符串形式。
- 复杂列表使用专用编辑器，例如表单控件、多元素点击、随机生成器输出、动态采集、详情合并和字段映射。
- `visible` 条件必须可转换成节点 Schema，避免模板/未来知识库看不到条件。
- 变量名变化时同步更新运行模板候选和引用迁移。

## 输出规则

- 普通业务结果使用顶层输出和 `variable:<name>`。
- 共享状态使用稳定保留键，例如 `__table`、`__detailResults`、`__clickTargetPools`、`__emailSessions`。
- 大对象进入存储，不在每个步骤日志重复完整内容。
- 输出必须包含定位问题所需的计数、模式、目标、耗时、停止原因或失败原因。

## 完成定义

节点只有在编辑、保存、重开、运行、日志、状态、控制流、选择器、导入导出和兼容路径均有明确结论后才算完成。
