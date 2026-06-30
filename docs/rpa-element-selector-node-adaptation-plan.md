# RPA 元素选择器与节点适配计划

更新时间：2026-06-30

## 文档目标

本文档专门记录 Lemon-like Designer 中“元素选择器”和各类工作流节点的适配关系，用于后续持续补齐节点级拾取体验。

元素选择器不应该只是返回一个 CSS Selector 或 XPath，而应该根据当前选中的节点自动判断：

- 当前拾取结果可以写入哪个配置字段。
- 当前元素是否满足该节点的运行条件。
- 当前元素还能转成哪些更容易理解的配置动作。
- 是否需要专属拾取流程，例如列表项、列表内点击目标、属性内容、表单控件、iframe、滚动容器。

## 当前实现入口

主要前端入口：

- `frontend/src/modules/browser/pages/RpaDesignerPage.tsx`
- `selectorWriteTargetsForNode(node)`：当前节点可写入的选择器目标。
- `SelectorClickElementPanel`：点击元素节点专属拾取面板。
- `SelectorListCapturePanel`：获取内容节点的列表采集面板。
- `dynamicCaptureSelectorWriteTargets(node)`：获取内容节点的动态规格/价格采集写入目标。

主要后端入口：

- `backend/app_rpa_designer.go`
- CDP Runner 负责在专用实例页面注入拾取脚本、返回 selector、候选 selector、元素属性、坐标、frame/shadow 路径等结果。

## 适配等级定义

| 等级 | 名称 | 判断标准 |
| --- | --- | --- |
| A | 已专属适配 | 有节点专属面板、专属拾取模式、自动写入多个字段、基础校验或提示。 |
| B | 部分适配 | 能通过通用 selector 回填，或有少量 patch，但缺少节点语义判断、预览、校验和专属流程。 |
| C | 未适配但值得适配 | 当前几乎不能从元素选择器直接配置，但节点与页面元素有关，后续应该补齐。 |
| D | 暂不考虑 | 节点不是 DOM 元素驱动，或元素选择器对用户配置帮助不大。 |

## 已专属适配节点

| 节点 | 类型 | 当前适配能力 | 后续增强点 |
| --- | --- | --- | --- |
| 点击元素 `event-click` | Web 点击互动 | 支持单个点击拾取、列表项范围拾取、列表内点击目标拾取；可自动写入 `selector`、`itemSelector`、`targetSelector`；列表模式自动切到 `collect-targets`；会提示当前拾取结果是否像可点击元素。 | 增加更强的可点击判断：`onclick`、`role=button`、光标样式、父级点击代理、子级链接下钻；增加“拾取商品卡片后自动识别详情链接”的快捷适配。 |
| 获取内容 `get-text` | Web 点击互动 | 支持普通 selector、列表拾取、列表字段识别、多列表管理、字段映射、文本/属性/元素对象采集、属性子级选择、写入变量或表格。 | 增强跨节点联动：滚动元素之后自动追加补充列表内容；点击详情页后自动合并详情字段和外层列表字段。 |
| 获取内容动态采集 `get-text captureMode=dynamic` | Web 点击互动 | 支持规格组、规格选项、禁用选项、变化等待 selector、价格/库存等采集字段写入；适合淘宝等规格价格联动页面。 | 增加规格组合预览、点击后变化确认、缺货/不可选状态识别、价格来源优先级。 |

## 部分适配节点

这些节点目前已经能通过元素选择器回填一部分字段，但还没有形成“节点专属配置体验”。

| 节点 | 类型 | 当前适配 | 缺口 | 建议优先级 |
| --- | --- | --- | --- | --- |
| 滚动元素 `element-scroll` | Web 点击互动 | 可回填 `selector`；运行层已支持整个页面滚动、元素滚动、持续滚动、等待元素出现。 | 选择器侧还不能判断当前元素是否可滚动，不能推荐“整个页面 / 当前元素 / 最近可滚动父级”。 | P1 |
| 属性值 `attribute-value` | Web 点击互动 | 可回填主 `selector`。 | 缺少属性下拉、多属性选择、属性预览、子级标签无限下钻、`href/src/title/text/html/outerHTML/all attributes` 快捷选择。 | P0 |
| 表单 `forms` | Web 点击互动 | 可回填主 `selector`。 | 缺少控件类型识别：`input/select/textarea/checkbox/radio`；不能预览当前值、选项列表、可编辑状态。 | P1 |
| 链接 `link` | Web 点击互动 | 可回填主 `selector`。 | 缺少 href 预览、链接文本预览、是否新开标签页建议、父子级链接下钻。 | P2 |
| 触发器事件 `trigger-event` | Web 点击互动 | 可回填主 `selector`。 | 缺少按元素类型推荐事件：按钮 click、输入框 input/change、下拉 mouseenter、键盘 keydown。 | P2 |
| 切换框架 `switch-to` | Web 点击互动 | 可回填 iframe selector，并自动 patch 为 iframe 模式。 | 缺少 iframe 校验、frame 路径预览、嵌套 iframe 层级提示。 | P2 |
| 上传文件 `upload-file` | Web 点击互动 | 可回填主 `selector`。 | 缺少 `input[type=file]` 校验；不能提示隐藏 input、label 代理点击、accept 类型。 | P2 |
| 悬停元素 `hover-element` | Web 点击互动 | 可回填主 `selector`。 | 缺少“悬停后等待某元素出现”的二次拾取；不能识别菜单、弹层、tooltip。 | P2 |
| 保存资源 `save-assets` | Web 点击互动 | 可回填资源元素 selector，并自动 patch 为元素模式。 | 缺少 `src/currentSrc/href/background-image` 资源预览和资源类型判断。 | P2 |
| 按键 `press-key` | Web 点击互动 | 可回填目标元素 selector。 | 缺少可聚焦判断、是否需要先 click/focus、输入框/textarea/contenteditable 识别。 | P2 |
| 创建元素 `create-element` | Web 点击互动 | 可回填插入锚点 selector。 | 缺少插入位置预览、目标锚点是否稳定、插入前后 DOM 预览。 | P3 |
| 截屏 `take-screenshot` | 浏览器 | 可回填元素 selector，并自动 patch 为元素截图。 | 缺少截图区域预览、元素尺寸提示、全页/元素截图快捷切换。 | P3 |
| 元素存在 `element-exists` | 控制流 | 可回填主 selector。 | 缺少判断模式：存在、可见、文本包含、属性匹配、数量大于；缺少真假分支语义提示。 | P1 |
| 循环数据 `loop-data` | 控制流 | 当 `loopThrough=elements` 时可回填 `elementSelector`，并自动 patch 为元素循环。 | 缺少列表识别、循环项数量预览、当前项变量说明。 | P2 |
| 循环元素 `loop-elements` | 控制流 | 可回填循环元素 selector；可回填加载更多动作元素 `actionElSelector` 并 patch 为 click 加载更多。 | 缺少重复项识别、加载更多按钮识别、滚动加载策略建议、真假分支说明。 | P1 |

## 未完全适配但应补齐的节点

这些节点与页面元素或选择器有关，但当前元素选择器还没有直接写入它们的复杂配置结构。

| 节点 | 类型 | 需要适配的原因 | 建议能力 |
| --- | --- | --- | --- |
| 条件 `conditions` | 控制流 | 条件构建器内部可以表达元素条件，但元素选择器不能直接把结果写入某条条件。 | 拾取后可创建条件项：元素存在、元素可见、文本包含、属性等于、数量判断。 |
| While 循环 `while-loop` | 控制流 | 与条件节点类似，循环条件经常依赖页面元素。 | 拾取后创建循环条件，并提示真分支为继续循环、假分支为结束。 |
| JavaScript 代码 `javascript-code` | Web 点击互动 | 不直接需要 selector 字段，但用户经常需要基于拾取元素生成 JS。 | 可选增强：从拾取结果生成 `document.querySelector(...)`、读取属性、点击、滚动、提取数组的代码片段。 |

## 暂不考虑适配的节点

这些节点当前不建议做元素选择器适配，原因是它们不是 DOM 元素驱动，或者使用元素选择器不会明显降低配置成本。

### 通用节点

| 节点 | 原因 |
| --- | --- |
| 延迟 `delay` | 时间等待，不依赖 DOM。 |
| 导出数据 `export-data` | 数据导出，不依赖页面元素。 |
| HTTP 请求 `webhook` | 网络请求配置，不依赖 DOM。 |
| 模块组 `blocks-group` | 组织节点，不依赖 DOM。 |
| 节点包 `block-package` | 引用节点包，不依赖 DOM。 |
| 剪切板 `clipboard` | 读写剪切板，不依赖 DOM。 |
| 等待连接 `wait-connections` | 流程控制，不依赖 DOM。 |
| 通知 `notification` | 系统通知，不依赖 DOM。 |
| 注释 `note` | 画布说明，不依赖 DOM。 |
| 工作流状态 `workflow-state` | 控制工作流状态，不依赖 DOM。 |
| 参数提醒 `parameter-prompt` | 运行前参数输入，不依赖 DOM。 |

### 浏览器节点

| 节点 | 原因 |
| --- | --- |
| 活动标签页 `active-tab` | 标签页状态控制，不依赖 DOM。 |
| 新建标签页 `new-tab` | URL/标签页创建，不依赖 DOM。 |
| 切换标签页 `switch-tab` | 标签页匹配，不依赖 DOM 元素。 |
| 新建窗口 `new-window` | 窗口创建，不依赖 DOM。 |
| 返回 `go-back` | 浏览历史操作，不依赖 DOM。 |
| 前进 `forward-page` | 浏览历史操作，不依赖 DOM。 |
| 关闭标签页/窗口 `close-tab` | 标签页/窗口关闭，不依赖 DOM。 |
| 浏览器事件 `browser-event` | 标签页加载等事件，不依赖 DOM selector。 |
| 处理对话框 `handle-dialog` | 原生 dialog 处理，不依赖 DOM。 |
| 处理下载 `handle-download` | 下载事件处理，不依赖 DOM。 |
| 重新加载标签页 `reload-tab` | 页面刷新，不依赖 DOM。 |
| 获取标签页 URL `tab-url` | 标签页 URL 读取，不依赖 DOM。 |
| Cookies `cookie` | Cookie 读写，不依赖 DOM。 |

### 控制流节点

| 节点 | 原因 |
| --- | --- |
| 重复任务 `repeat-task` | 次数循环，不直接依赖 DOM；它可以控制滚动元素/获取内容/点击元素，但自身不需要拾取。 |
| 循环断点 `loop-breakpoint` | 循环状态控制，不直接依赖 DOM。 |

### 数据节点

| 节点 | 原因 |
| --- | --- |
| 插入数据 `insert-data` | 数据写入，不直接依赖 DOM。 |
| 删除数据 `delete-data` | 数据删除，不直接依赖 DOM。 |
| 获取日志数据 `log-data` | 日志读取，不依赖 DOM。 |
| 切片变量 `slice-variable` | 变量处理，不依赖 DOM。 |
| 增加变量 `increase-variable` | 变量处理，不依赖 DOM。 |
| RegEx 变量 `regex-variable` | 变量处理，不依赖 DOM。 |
| 数据映射 `data-mapping` | 数据转换，不依赖 DOM。 |
| 排序数据 `sort-data` | 数据排序，不依赖 DOM。 |

## 推荐的适配器结构

后续不要继续把所有逻辑堆在 `selectorWriteTargetsForNode` 中，建议抽象成节点适配器注册表。

```ts
type ElementSelectorNodeAdapter = {
  nodeTypes: string[]
  status: 'ready' | 'partial' | 'planned' | 'ignored'
  pickModes: Array<'single' | 'list-root' | 'list-field' | 'child' | 'frame' | 'resource'>
  getWriteTargets(node: WorkflowNode): SelectorWriteTarget[]
  inferActions?(result: ProtoRpaElementSelectorResult, node: WorkflowNode): SelectorSuggestedAction[]
  validate?(result: ProtoRpaElementSelectorResult, node: WorkflowNode): SelectorValidationResult[]
  preview?(result: ProtoRpaElementSelectorResult, node: WorkflowNode): SelectorPreviewSection[]
  apply?(action: SelectorSuggestedAction, node: WorkflowNode): WorkflowNodeConfig
}
```

适配器应该输出给 UI 的内容：

- 当前拾取可作为：主选择器、列表项、点击目标、属性来源、表单控件、iframe、滚动容器、资源元素。
- 当前拾取存在的问题：不可点击、不是文件 input、不是 iframe、元素不可见、属性不存在、匹配数量为 0。
- 当前拾取的预览：文本、HTML、属性、资源 URL、表单值、匹配数量、坐标、frame/shadow 路径。

## 优先级路线图

### P0：属性值节点专属适配

目标：解决属性内容选择、属性预览、子级标签下钻、多属性数组。

要做：

- 拾取后显示属性列表：`href`、`src`、`title`、`alt`、`class`、`id`、`data-*`。
- 支持选择 `text`、`innerText`、`textContent`、`innerHTML`、`outerHTML`、完整元素对象、全部属性对象。
- 支持多选属性，导出时形成数组或对象。
- 支持从当前元素向子级标签持续下钻，例如 `td > nobr > a:nth-of-type(1)`。
- 每个属性选择项都显示真实预览值。
- 点击外部后属性下拉自动收起。

验收：

- 用户不需要手写 `attributeName` 也能完成属性值节点配置。
- 多属性选择时可以看到每个属性的预览。
- 对表格、商品卡片、链接列表都能从外层元素下钻到内部链接。

### P1：高频操作节点专属适配

目标：把最常用的 DOM 操作节点从“填 selector”升级为“按用途配置”。

范围：

- `forms`
- `element-scroll`
- `element-exists`
- `loop-elements`

要做：

- 表单节点自动识别控件类型和值。
- 滚动节点自动识别最近可滚动父级。
- 元素存在节点支持存在/可见/文本/属性/数量判断。
- 循环元素节点复用列表识别能力，并能配置加载更多。

### P2：页面行为节点适配

目标：补齐点击、链接、资源、iframe、悬停、上传、按键等页面行为。

范围：

- `link`
- `trigger-event`
- `switch-to`
- `upload-file`
- `hover-element`
- `save-assets`
- `press-key`

要做：

- 根据元素类型自动推荐动作。
- 运行前校验元素是否满足节点要求。
- 给出可理解的预览和修复建议。

### P3：低频或高级节点适配

目标：增强高级用户效率，但不阻塞核心抓取能力。

范围：

- `create-element`
- `take-screenshot`
- `javascript-code`
- `conditions`
- `while-loop`

要做：

- 截图元素区域预览。
- 创建元素插入锚点预览。
- 根据拾取结果生成 JS 片段。
- 条件和 while 节点支持从拾取结果创建条件项。

## 统一交互要求

后续所有专属适配都应遵守这些规则：

1. 用户点击“开始拾取”或专属拾取按钮时，如果实例未连接，应自动连接后再拾取。
2. 拾取结果必须保留，切换菜单后再回到元素选择器不能丢失。
3. 当前节点不同，元素选择器展示的专属操作也不同。
4. 回填按钮不能静默置灰，不能操作时必须给出原因和下一步提示。
5. 拾取结果应该用“当前元素可以作为...”的方式展示，不要求用户理解内部字段名。
6. 专属面板不得覆盖通用 selector 结果，用户仍然可以复制 CSS/XPath。
7. 所有自动 patch 都必须可见，用户能知道写入了哪些字段。
8. 节点运行前必须能校验关键问题，例如元素不存在、不可点击、属性不存在、不是 iframe、不是文件 input。

## 推荐的用户视角文案

拾取到链接元素时：

- 作为点击目标
- 读取链接地址
- 读取链接文本
- 保存链接资源
- 加入列表点击目标

拾取到商品卡片时：

- 作为列表项范围
- 识别内部详情链接
- 识别商品名称字段
- 识别价格字段
- 配合滚动持续追加采集

拾取到表单控件时：

- 作为文本输入框
- 作为下拉选择框
- 作为勾选框
- 读取当前表单值

拾取到滚动区域时：

- 滚动整个页面
- 滚动当前元素
- 滚动最近可滚动父级
- 滚动后联动获取内容

## 开发注意事项

- 元素选择器适配是 Designer 内部能力，不依赖浏览器插件。
- 运行执行仍应通过 Go CDP Runner 控制无插件实例。
- 不要在核心适配完成前引入 AI 自动构建流程；AI 后续作为知识库和对话式生成工作流能力接入。
- 每次新增节点适配后，需要同步更新本文档的节点状态。
- 新增适配需要同时考虑：编辑面板、元素选择器面板、运行时配置、日志输出、导入导出兼容。
