# Automa 源码地图

## 当前基线

- 仓库：`https://github.com/AutomaApp/automa.git`
- 本地目录：`temp/automa`
- 初始克隆：`main@a4cbe34a60c92873c48c2470ca8ab1d96c22c7a0`
- `package.json` 版本：`1.30.00`
- 技术栈：Vue 3、Vue Flow、WebExtension、IndexedDB/Dexie、独立 workflow engine 与 content scripts。

每次分析先重新读取 HEAD 和版本。上述值是本地首次下载基线，不代表永久最新版。

## 节点定义与编辑器

### 节点注册表

`src/utils/shared.js` 的 `tasks` 保存节点公开定义，重点字段包括：

- 节点 ID、`name`、`description`、`category`。
- `component`、`editComponent`。
- `inputs`、`outputs`、`maxConnection`。
- `refDataKeys` 和默认 `data`。

先从这里确定节点默认配置和端口，再检查编辑器与执行器。

### 编辑器分发

`src/components/newtab/workflow/WorkflowEditBlock.vue` 使用 `require.context` 加载 `workflow/edit/Edit*.vue`，再按节点的 `editComponent` 动态渲染。

重点目录：

- `src/components/newtab/workflow/edit/Edit*.vue`
- `src/components/newtab/workflow/edit/TriggerEvent/`
- `src/components/newtab/workflow/settings/`
- `src/components/newtab/workflow/editor/`

分析双击编辑功能时，同时读取 `tasks[id].data` 与对应 `Edit*.vue`，避免漏掉默认值、动态字段和专用子组件。

## Runner 执行链路

### 工作流调度

- `src/workflowEngine/WorkflowManager.js`：创建引擎并注入 handlers。
- `src/workflowEngine/WorkflowEngine.js`：工作流生命周期、状态和 worker 管理。
- `src/workflowEngine/WorkflowWorker.js`：读取 block、模板替换、handler 选择、日志和后继节点。
- `src/workflowEngine/blocksHandler.js`：动态注册 `workflowEngine/blocksHandler/handler*.js`。

`WorkflowWorker.js` 先按 block label 的 camelCase 查 workflow handler；找不到且分类为 `interaction` 时转到通用 `interactionBlock`。

### Workflow handlers

目录：`src/workflowEngine/blocksHandler/`

适合验证标签页、窗口、循环、条件、数据、导出、通知、计划状态等后台执行语义。

### Content handlers

- 注册：`src/content/blocksHandler.js`
- 实现：`src/content/blocksHandler/handler*.js`

适合验证点击、表单、获取文本、滚动、悬停、按键、上传和页面 JavaScript 等 DOM 交互语义。Trace 中这些能力应转换为 CDP，不依赖 Automa content script。

## 元素选择器与录制器

### 元素选择器

- 主目录：`src/content/elementSelector/`
- selector 生成：`generateElementsSelector.js`
- 列表选择：`listSelector.js`
- frame 上下文：`selectorFrameContext.js`
- 可执行节点面板：`src/components/content/selector/SelectorBlocks.vue`

`SelectorBlocks.vue` 当前直接关联 Forms、Get Text、Event Click、Trigger Event 和 Element Scroll，可作为 Trace 元素选择器节点专属适配的参考基线。

### 工作流录制

- 页面录制服务：`src/content/services/recordWorkflow/`
- 新标签页启动与转换：`src/newtab/utils/startRecordWorkflow.js`、`RecordWorkflowUtils.js`

分析录制行为时同时检查事件监听、`addBlock.js`、选择器生成和生成节点的默认配置。

## Dashboard 与存储

- 路由：`src/newtab/router.js`
- 工作流：`src/newtab/pages/workflows/`
- 包：`src/newtab/pages/Packages.vue`
- 计划：`src/newtab/pages/ScheduledWorkflow.vue`
- 存储：`src/newtab/pages/Storage.vue`、`storage/`
- 日志：`src/newtab/pages/logs/`
- 设置：`src/newtab/pages/settings/`
- 状态 Store：`src/stores/`
- 数据库：`src/db/`

Trace 的 Lemon-like Designer 可以借鉴信息架构和操作模型，但数据持久化继续使用 Trace 自己的 SQLite/Wails 契约。

## 单节点追踪顺序

1. 在 `src/utils/shared.js` 找 `tasks[节点ID]`。
2. 根据 `editComponent` 打开对应 `Edit*.vue`。
3. 在 `workflowEngine/blocksHandler/` 查后台 handler。
4. 对 interaction 节点继续查 `content/blocksHandler/`。
5. 检查 `src/locales/zh/blocks.json` 和英文文案。
6. 检查元素选择器、录制器和导入转换是否对该节点有专用处理。
7. 映射到 Trace 的注册表、中文编辑器、选择器适配、Go Runner、状态、日志和 Schema。

## 常用搜索

```powershell
rg -n "'get-text'|EditGetText|handlerGetText" temp/automa/src
rg -n "'event-click'|EditEventClick|handlerEventClick" temp/automa/src
rg -n "selector|multiple|iframe|shadow" temp/automa/src/content temp/automa/src/components/content
rg -n "refDataKeys|inputs|outputs|editComponent" temp/automa/src/utils/shared.js
```

源码仅作为行为和契约参考。直接复制代码前检查 `LICENSE.txt`；不要把 WebExtension 消息、扩展存储或 content script 作为 Trace 的运行依赖。
