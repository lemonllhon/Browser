# 元素选择器适配契约

## 适配等级

- A：专属面板、专属拾取模式、自动写入、校验和预览。
- B：通用 selector 可回填，但缺少节点语义。
- C：值得适配但尚未接入。
- D：非 DOM 驱动，明确不适配。

## DOM 节点必查

- 单元素、列表根、列表字段、子级下钻、iframe、资源和坐标拾取中需要哪些模式。
- CSS/XPath、frame/shadow 路径、匹配数量、可见性和稳定性。
- 元素是否可点击、可输入、可滚动、是文件 input 或 iframe。
- 文本、HTML、属性、完整元素对象、多属性数组和真实预览。
- 切换 Designer 菜单后拾取状态是否保留。
- 点击开始拾取或列表拾取时是否自动连接当前实例。

## 关键入口

- `selectorWriteTargetsForNode`
- `selectorAdapterInsightForNode`
- `SelectorClickElementPanel`
- `SelectorListCapturePanel`
- `dynamicCaptureSelectorWriteTargets`

## 高频专属语义

- `event-click`：单元素、多元素、持续按压、采集对象池、循环对象池；不同模式限制不同拾取入口。
- `get-text`：单字段、列表采集、详情字段、动态 SKU；支持属性下钻和多个列表组。
- `forms`：单个或批量表单控件，每个 selector 对应独立输入来源和值。
- `element-scroll`：页面、元素、最近可滚动父级，并可与获取内容或对象池采集联动。
- `attribute-value`：属性、多属性数组、文本/HTML/Selector/XPath/对象和无限子级下钻。
- `switch-to`、`upload-file`、`save-assets`：校验元素类型，不能只回填任意 selector。

## 特殊边界

跨域 iframe 和 closed Shadow DOM 不允许伪造内部 selector。可保存可执行宿主、iframe 或坐标，并在运行时重新定位。验证码组件只做定位与交互兼容，不做验证码绕过。
