# 当前节点目录

## 通用

`trigger`、`execute-workflow`、`delay`、`export-data`、`webhook`、`blocks-group`、`block-package`、`clipboard`、`email`、`random-generator`、`wait-connections`、`notification`、`note`、`workflow-state`、`parameter-prompt`。

## 浏览器

`active-tab`、`new-tab`、`switch-tab`、`new-window`、`go-back`、`forward-page`、`close-tab`、`take-screenshot`、`browser-event`、`handle-dialog`、`handle-download`、`reload-tab`、`tab-url`、`cookie`、`reset-browser-data`。

`close-tab` 保持兼容 type，但可选择关闭标签页、真实浏览器窗口或当前工作流绑定实例。关闭窗口按 CDP `windowId` 处理并保留实例；关闭实例复用 `BrowserInstanceStop`，清理 Designer 会话并以 `stopWorkflow` 结束当前运行。

## Web 点击互动

`event-click`、`get-text`、`element-scroll`、`link`、`attribute-value`、`forms`、`javascript-code`、`trigger-event`、`switch-to`、`upload-file`、`hover-element`、`save-assets`、`press-key`、`create-element`。

## 控制流

`repeat-task`、`conditions`、`element-exists`、`while-loop`、`loop-data`、`loop-elements`、`loop-breakpoint`。

## 数据

`insert-data`、`delete-data`、`log-data`、`slice-variable`、`increase-variable`、`regex-variable`、`data-mapping`、`sort-data`。

## AI

`ai-agent`：AI 接管运行时节点（Agent Loop + 工具分发）。该节点不出现在 Automa 基线中，属于 Trace 原生能力；工具名到节点类型的映射见 `docs/rpa-ai-takeover-roadmap.md`。新增节点前先确认现有节点模式或组合模板是否已能表达需求，避免为单一场景制造重复节点。
