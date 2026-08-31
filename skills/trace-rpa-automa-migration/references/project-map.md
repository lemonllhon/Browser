# 项目事实地图

## Trace-Browser

- Canonical 节点/模板契约：`shared/rpa/node-catalog.v1.json`、`shared/rpa/workflow-templates.v1.json`
- Designer route 协调：`frontend/src/modules/browser/pages/RpaDesignerPage.tsx`；catalog/template consumers：`frontend/src/modules/browser/rpa/`
- Go Runner registry/workflow adapters：`backend/rpa_designer_runner_*.go`、`backend/rpa_designer_workflow.go`；CDP 节点实现仍在 `backend/app_rpa_designer.go`
- 元素选择器与节点适配状态：`docs/rpa-element-selector-node-adaptation-plan.md`
- 电商列表到详情、SKU 与模板库路线：`docs/rpa-plugin-capability-upgrade-taobao-sku-capture.md`
- 邮箱节点与表单联动：`docs/rpa-email-node-plan.md`
- 删除数据和实例重置节点：`docs/rpa-designer-data-and-profile-reset.md`

## Automa 参考

- 源码目录：`temp/automa`
- 扩展解压目录：`temp/Automacrx`
- 上游来源：`AutomaApp/automa`

`temp/automa` 已从 `https://github.com/AutomaApp/automa.git` 浅克隆，初始基线为 `main@a4cbe34a60c92873c48c2470ca8ab1d96c22c7a0`。每次任务先用 `git -C temp/automa rev-parse HEAD` 重新确认当前版本，不把初始基线误写成永久最新版。

### Automa 源码定位

- 节点编辑组件：`temp/automa/src/components/newtab/workflow/edit/Edit*.vue`
- 画布和编辑器组件：`temp/automa/src/components/newtab/workflow/editor/`
- 工作流引擎：`temp/automa/src/workflowEngine/WorkflowEngine.js`
- 节点分发：`temp/automa/src/workflowEngine/blocksHandler.js`
- 节点执行器：`temp/automa/src/workflowEngine/blocksHandler/handler*.js`
- 模板渲染：`temp/automa/src/workflowEngine/templating/`
- 页面元素选择器：`temp/automa/src/components/content/selector/`
- 扩展入口与页面脚本：`temp/automa/src/background/`、`content/`、`newtab/`、`popup/`

仓库 README 说明源码按 AGPL 或 Automa Commercial License 授权。分析行为和契约后优先独立实现；直接复制源码前必须核对 `temp/automa/LICENSE.txt` 和目标发行方式。

## 关键 Trace 注册点

- `shared/rpa/node-catalog.v1.json`：节点、默认值、字段、端口、runtime/risk/repair 契约。
- `frontend/src/modules/browser/rpa/nodeViewRegistry.ts` / `nodeIcons.tsx`：前端 view-only 映射。
- `blockEditLayouts`：从 canonical sections 恢复的中文结构化编辑布局。
- `automaBlockTypeAliases` / `automaComponentBlockAliases`：Automa 导入兼容。
- `normalizeNodeConfigForType`：旧工作流和默认值归一化。
- `rpa_designer_runner_handlers.go`：Runner handler registry。
- `selectorWriteTargetsForNode` / `selectorAdapterInsightForNode`：节点与元素选择器契约。
- `createRpaDesignerNodeSchemaManifest`：机器可读节点 Schema。

## 名称与边界

- 产品功能名称：RPA 管理、RPA 设计工作台、Lemon-like Designer。
- 运行目标：Trace-Browser 实例，不依赖 Automa 插件。
- `temp/Automacrx` 是参考输入，不进入正式运行依赖。
- `skills/` 是开发知识资产，当前不应自动进入应用发布包。
