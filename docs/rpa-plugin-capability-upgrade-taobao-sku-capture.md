# RPA 电商列表到详情页采集能力增强完整方案

## 0. 执行版总纲

本节用于把用户当前的想法、已有节点能力、当前 MD 方案和后续需要提升的能力重新归纳为一套可直接执行的开发路线。

### 0.1 当前结论

当前不建议优先新增一个完全独立的 `open-detail` 打开详情页节点。更合理的落地方式是增强现有节点，让它们形成稳定闭环：

```text
滚动元素
-> 获取内容：持续补充列表字段
-> 点击元素：持续补充可点击详情对象池
-> 点击元素：按对象池循环点击
-> 切换标签页：进入详情页
-> 获取内容：采集详情字段和联动 SKU
-> 插入数据 / 数据映射：合并父子结果
-> 关闭标签页：回到列表页
-> 点击元素：继续下一个对象
-> 导出数据：JSON/CSV/纯文本
```

`open-detail` 后续可以作为“电商采集向导”生成出来的组合模板或快捷封装，但底层执行能力应继续复用 `event-click + switch-tab + close-tab + get-text + export-data`。这样不会把电商详情页采集做成孤立能力，也能兼容淘宝、天猫、京东、1688、普通 B2B/B2C 列表页等页面。

### 0.2 用户需求重新归纳

用户想实现的是“列表页外部数据 + 详情页内部数据 + SKU 联动数据”的完整自动化采集能力，核心不是单次点击，而是一个可持续循环：

- 列表页会滚动懒加载，滚动一次就要补充一次可采集内容。
- 获取内容节点不仅要补充表格数据，也要能配合点击元素补充可点击对象池。
- 点击元素如果面对的是一组列表对象，就应该变成有真/假分支的循环控制节点。
- 真分支表示“还有下一个可点击对象，已点击并进入详情采集链路”。
- 假分支表示“对象池全部处理完毕，可以进入导出或收尾节点”。
- 详情页中颜色、尺寸等选项会影响价格和库存，获取内容必须支持点击后等待变化再采集。
- 导出 JSON 要保留商品父级 + `skus` 子数组，CSV 要能展开成一行一个 SKU。
- AI/知识库能力暂缓，等 RPA Designer 能力完整后，再基于这些结构化节点配置做“对话生成工作流”。

### 0.3 当前已有能力

| 能力层 | 已有能力 | 可直接复用 |
| --- | --- | --- |
| 画布 | 节点、连线、真/假控制流、多选、滚动缩放、Block Library | 可承载列表到详情采集流程 |
| 元素选择器 | 单元素拾取、列表拾取、多列表管理、属性内容增强、动态采集实测扫描写入候选历史 | 可辅助配置列表项、字段、点击目标、规格组选项和详情字段 selector |
| `element-scroll` | 页面/元素滚动、持续滚动、等待、滚动后联动获取内容/点击对象池 | 可触发淘宝等懒加载列表 |
| `get-text` | 普通内容、列表采集、详情字段、动态规格采集基础 | 可采列表、详情、SKU |
| `get-text dynamicCapture` | 已支持真实页面扫描、规格组合预览、变化确认、字段备用 selector、淘宝/天猫 SKU 区块自动分组、运行预算、风控/登录跳转页跳过诊断 | 避免淘宝详情页 selector 过宽或盾页跳转时卡死整条流程 |
| `event-click` | 单点点击、采集对象池、循环对象池 | 可作为详情循环入口 |
| `switch-tab` | 支持按上次详情、来源、点击 URL、targetId 切换 | 可进入详情页 |
| `close-tab` | 支持关闭详情并激活来源标签页 | 可回到列表页继续循环 |
| `export-data` | 商品详情结果数据源、JSON 嵌套、CSV 展开、字段映射、预览 | 可输出父子结构 |
| 日志/存储 | 运行日志、存储卡片、版本、清空/按条件删除 | 可用于调试闭环 |

### 0.4 主要剩余缺口

| 优先级 | 缺口 | 影响 | 推荐处理 |
| --- | --- | --- | --- |
| P0 | 真实实例闭环验证不足 | 淘宝详情可能新标签、当前页跳转、异步打开都不同 | 用已登录中国内环境连续验证 20 个商品对象：点击、切换、采集、关闭、回源 |
| P0 | `get-text dynamicCapture` 需要新版真实回归 | 最新日志已确认列表对象池正常，卡点在详情动态 SKU；已补默认超时上限、运行预算、登录/验证/风控页跳过、淘宝/天猫 SKU 自动分组和 CDP read timeout 不重试 | 用户发布新版后清空日志，再用真实详情页验证规格组、选项、价格、库存回填后的运行结果 |
| P1 | 滚动元素与控制流的联动策略已完成基础配置，仍缺真实场景验收 | 持续滚动停止原因、控制流接管、对象池补充需要在 Taobao 长列表中验证 | 保留 `single/continuous/controlled` 策略，补真实实例验证 |
| P1 | 复杂采集日志基础摘要已完成，仍需真实长流程回归 | 调试时需要快速定位第几个商品、哪个规格组合失败 | 已在日志中展示对象 index/count、itemId/detailUrl、SKU 组合、分支和错误策略，后续用真实淘宝流程继续校验可读性 |
| P2 | 电商采集结构化向导、最近拾取回填、向导内嵌拾取自动回填、模板库首版、节点 schema 导出和真实验证前自检已接入 | 用户可以通过模板库选择电商向导、通用列表采集、SKU 规格价格采集、表格导出等模板，也可以直接在字段旁启动拾取并自动回填 selector；模板库可导出机器可读节点 schema JSON，并对当前工作流做电商采集结构自检 | 后续做真实 Taobao 页面回填验收 |

### 0.5 最小可落地闭环

第一条必须跑通的闭环如下：

```mermaid
flowchart LR
  A["触发器"] --> B["切换标签页: 淘宝列表页"]
  B --> C{"重复任务: 滚动 N 次"}
  C -- "真" --> D["滚动元素: 页面持续滚动"]
  D --> E["获取内容: 追加列表字段"]
  E --> F["点击元素: 采集详情对象池"]
  F --> C
  C -- "假" --> G{"点击元素: 循环详情对象池"}
  G -- "真" --> H["切换标签页: 上次详情页"]
  H --> I["获取内容: 详情字段"]
  I --> J["获取内容: 颜色 x 尺寸 x 价格"]
  J --> K["插入数据/数据映射: 追加详情结果"]
  K --> L["关闭详情页并激活列表页"]
  L --> G
  G -- "假" --> M["导出数据: 商品详情结果"]
```

该闭环验收通过后，再做向导、模板、AI 生成工作流，否则上层功能会依赖不稳定基础。

### 0.6 数据流标准

后续所有相关节点都应围绕这些运行时变量协同：

| 运行时变量 | 用途 |
| --- | --- |
| `__table` | 普通表格行，兼容已有导出和数据处理 |
| `__clickTargetPools` | 点击对象池，保存列表页详情对象 |
| `__lastClickTarget` | 当前正在处理的详情对象 |
| `__lastSourceTargetId` | 来源列表页标签 ID |
| `__lastDetailTargetId` | 当前详情页标签 ID |
| `__lastDetail` | 当前详情页基础字段 |
| `__lastSkus` | 当前商品 SKU 明细 |
| `__lastDetailResult` | 当前商品完整父子结果 |
| `__detailResults` | 全部商品详情结果数组 |

### 0.7 开发执行顺序

后续开发按下面顺序推进，不再优先做 AI，也不先做调度管理页联动：

1. **真实闭环验证**：用真实 Taobao 列表页验证 `event-click loop-targets -> switch-tab -> get-text -> close-tab -> loop-targets` 连续 20 个对象。
2. **动态规格回填**：元素选择器一键回填 `get-text dynamicCapture` 的规格组、选项、价格和库存字段。
3. **滚动控制策略**：让 `element-scroll` 在无控制流时持续滚动，在有控制流时明确受 `repeat-task/while/loop-*` 控制。
4. **日志可观测增强**：对象池、详情结果、SKU 组合、失败对象能在 Designer 日志中直接看懂。
5. **电商采集向导**：通过“选择列表项 -> 选择点击目标 -> 选择详情字段 -> 选择规格组 -> 生成工作流”降低配置成本。
6. **模板化与知识库预留**：沉淀淘宝/天猫/通用电商模板，后续 AI 对话基于模板和节点 schema 生成工作流。

### 0.8 可执行验收口径

每个阶段完成都必须同时满足：

- 前端能配置，不要求用户手写复杂 JSON。
- 后端 Runner 能真实执行。
- 日志能看出当前对象、当前分支、当前详情页、当前 SKU 组合。
- 存储能看到结果变量。
- 至少有单元测试覆盖关键数据结构。
- `go test ./backend/...` 通过。
- `npm run build --prefix frontend` 通过。

### 0.9 当前整理版状态

截至 2026-06-30，底层节点闭环已经从“概念方案”进入“可配置、可运行、可导出”的阶段：

| 模块 | 当前状态 | 后续重点 |
| --- | --- | --- |
| 列表滚动采集 | `element-scroll` 已支持单次/持续/受控制流控制三种策略，后续 `get-text` 和 `event-click collect-targets` 可随滚动追加采集，并输出空转、步数、停止原因和对象池增量 | 真实 Taobao 列表中验证长页面懒加载和对象池持续增长 |
| 列表内容采集 | `get-text` 支持列表字段、属性/元素内容、多列表采集 | 在真实电商列表中验证字段稳定性和去重 |
| 点击对象池 | `event-click collect-targets/loop-targets` 已支持对象池、去重、真/假分支 | 真实实例连续 20 个对象验证，补强失败恢复日志 |
| 标签页联动 | `switch-tab/close-tab` 已支持上次详情、来源页、URL/targetId 回源 | 验证当前页跳转、新标签、延迟创建等差异场景 |
| 详情与 SKU | `get-text detail-fields/dynamic` 已能输出 `__lastDetail/__lastSkus/__detailResults`，元素选择器可回填规格组、选项、价格、库存字段 | 真实 Taobao 联调，验证颜色 x 尺寸价格变化采集 |
| 数据合并 | `insert-data detailMerge`、`data-mapping` 字段路径可视化已完成 | 增加更多内置路径模板和错误提示 |
| 导出 | `export-data` 已支持详情结果、JSON/CSV/纯文本模板、字段映射、字段顺序、预览弹窗、仅预览 | 后续增加更多电商导出模板预设 |
| 存储观测 | 对象池、详情结果、SKU 卡片已可查看/编辑/清空；存储版本支持按来源/时间清理和全量清空 | 日志中继续补强当前对象和规格组合可读性 |
| 日志观测 | 日志页已支持状态/时间/关键词筛选、按条件删除、全量清空；步骤日志已有运行摘要，覆盖滚动、对象池、详情循环、SKU 组合、详情结果和失败策略；导出日志会带出摘要字段 | 后续在真实长流程中继续校验摘要可读性 |

因此下一步不再优先新增 `open-detail` 独立节点，而是继续把现有节点链路打磨成稳定模板。`open-detail` 更适合作为向导生成的组合模板，而不是新的底层 Runner 能力。

### 0.10 已完成功能回落

截至 2026-06-30，下面这些功能已经进入代码或 Designer 可配置状态，后续不应重复规划为“从零开发”，只需要继续做真实实例验收、细节修补和模板化封装。

| 模块 | 已完成内容 | 后续处理 |
| --- | --- | --- |
| RPA 入口与工作台 | RPA 管理入口、独立 Lemon-like Designer 窗口、专用流程设计菜单、工作流目录、包、计划、存储、日志、设置、元素选择器等 Designer 内部模块已经搭建 | 后续 RPA 任务管理/调度联动等到 Designer 核心流程稳定后再接入 |
| 画布基础体验 | Block Library、节点拖拽、节点配置、真/假分支、彩色虚线连线、连线删除、节点多选、框选、拖动画布、缩放、迷你地图、Delete/Del 删除多选节点等能力已完成 | 继续优化复杂流程下的布局和分支可读性 |
| 工作流目录 | 工作流新建、打开、复制、删除、Trace JSON 导入导出、详情眼睛弹窗、卡片瘦身、操作紧凑化、模板库入口、电商采集向导入口、向导字段拾取自动回填、节点 schema 导出、当前工作流电商采集自检已经完成 | 后续补真实页面回填验收 |
| Block Library | 已按通用、浏览器、Web 点击互动、控制流、数据五大类整理 Automa 对齐节点，节点配置已中文化和结构化 | 后续继续补每个节点的真实 Runner 覆盖率和高级校验 |
| 元素选择器 | 专用实例连接、自动连接后拾取、单元素拾取、列表拾取、列表拾取管理、多列表追加、字段识别、字段映射、属性内容增强、子级元素递进查找、回填到 `get-text/dynamicCapture` 等能力已完成 | 后续在真实电商详情页验证规格组、价格、库存 selector 的稳定性 |
| 浏览操作录制 | 开始/停止录制、实例关闭自动结束录制、清空录制、追加节点等基础能力已完成 | 后续可把录制结果和采集向导进一步融合 |
| Runner 通信 | 原生 Go CDP Runner 已承担无插件浏览器执行，支持注入脚本、选择器拾取、节点执行和运行时变量传递 | 后续强化长流程中断恢复和错误上下文 |
| 滚动元素 | 支持整个页面/指定元素滚动、单次/持续/受控制流控制策略、等待间隔、保护超时、空转停止次数、最大滚动步数、停止原因输出；滚动后可联动 `get-text` 追加内容，也可联动 `event-click collect-targets` 追加点击对象池，并输出对象池总数/新增/重复/状态统计 | 后续补真实 Taobao 长列表端到端验证 |
| 获取内容 | `get-text` 已改为“获取内容”语义，支持普通文本、列表采集、详情字段、属性/元素/多属性数组、子级内容、动态规格采集、等待变化和不可选组合标记 | 后续补多个规格组笛卡尔积、必填字段策略和真实页面回归 |
| 点击元素 | 支持单点点击、`collect-targets` 采集点击对象池、`loop-targets` 循环对象池、真/假分支、失败策略、重试、URL 兜底和对象状态统计 | 后续用真实 Taobao 连续 20 个商品验证点击、切换、关闭、回源 |
| 标签页联动 | `switch-tab` 支持上次详情、来源页、点击对象 URL、targetId；`close-tab` 支持关闭详情页并激活来源页 | 后续验证当前页跳转、新标签页打开、延迟创建等不同页面行为 |
| 数据合并 | `insert-data detailMerge`、`data-mapping` 详情结果数据源、字段路径、输出字段名、SKU 扁平化基础能力已完成 | 后续增加更多电商路径模板和错误提示 |
| 导出数据 | 支持导出文件夹选择、下载策略、详情结果数据源、JSON 父子结构、CSV 一行一个 SKU、纯文本模板逐行输出、字段映射、字段禁用、字段顺序、导出预览和 `previewOnly` | 后续补更多电商导出模板预设 |
| 通知/剪切板/标签页加载 | 系统通知调用、剪切板双向赋值、新建/切换标签页等待加载等节点能力已补齐 | 后续继续做更多节点的真实 Runner 验证 |
| 存储与日志 | 存储卡片选中、编辑、清空当前/清空全部、点击对象池、详情结果、SKU 结果观测；存储版本支持来源/时间按条件清理和全量清空；日志查看、状态/时间/关键词筛选、清空、按条件删除、步骤运行摘要、日志导出摘要已完成；运行摘要已覆盖详情循环对象、SKU 组合和失败策略 | 后续用真实淘宝长流程继续校验可读性 |

后续开发原则：已经完成的底层能力只做验证和增强，不再新增与它们重复的独立节点；例如 `open-detail` 不作为底层新节点优先实现，而是作为电商采集向导生成的节点组合模板。

### 0.11 本轮已回落完成项索引

本节用于防止后续继续把已经完成的能力重复规划。下面这些能力已经回落到本文档的状态表、实现进度和 16.x 任务清单中。

| 完成项 | 已回落位置 | 当前口径 |
| --- | --- | --- |
| 滚动联动点击对象池 | 0.3、0.9、0.10、15、16.4 | `element-scroll` 后续直接连接 `event-click collect-targets` 时，滚动每执行一次都会补充点击对象池，并输出 `linkedClickTargets`、对象池总数、新增数、重复数、状态统计和 `variable:__clickTargetPools` |
| 滚动联动内容采集 | 0.3、0.9、0.10、15、16.4 | `element-scroll` 后续直接连接 `get-text` 时，滚动每执行一次都会追加采集内容，用于懒加载列表页持续补充数据 |
| 点击对象池循环 | 0.9、0.10、15、16.2 | `event-click collect-targets/loop-targets` 已支持对象池、去重、真/假分支、对象状态、失败策略、重试和 URL 兜底 |
| 日志运行摘要 | 0.9、0.10、15、16.5 | Designer 步骤日志已展示滚动停止原因、联动采集数量、点击对象池增量、详情对象进度、SKU 组合、详情结果和失败策略 |
| 日志导出摘要 | 0.10、15、16.5 | 运行日志导出 JSON、CSV、纯文本时会带出 `summary` 摘要字段，便于离线排查 |
| 纯文本模板导出 | 0.9、0.10、15、16.6 | `export-data` 支持 `textTemplate/plainTextTemplate/exportTemplate/template`，支持字段路径占位、行分隔符转义，并按详情结果父级 + SKU 扁平行渲染 |
| 导出预览与字段控制 | 0.9、0.10、15、16.6 | JSON/CSV/纯文本预览、字段映射、字段禁用、字段顺序、`previewOnly` 已进入可配置状态 |
| 动态规格必填缺失追踪 | 0.10、15、16.3 | `get-text dynamicCapture` 会输出每行 `__missingFields` 和汇总 `missingRequiredFields`，日志摘要显示“必填缺失” |
| 动态采集扫描写入候选历史 | 0.3、0.9、15、16.3 | `get-text dynamicCapture` 的“页面实测命中”可把规格组选项和字段命中的 selector 写入元素选择器候选历史，来源标记为 `dynamic-scan`，后续配置淘宝颜色、尺寸、价格、库存字段时可复用真实页面命中过的 selector |
| 数据合并与详情结果 | 0.9、0.10、15、16.1 | `insert-data detailMerge`、`data-mapping` 详情结果数据源、嵌套路径、SKU 扁平化已经落地 |
| 存储观测与清理 | 0.9、0.10、15、16.5 | 存储页已支持点击对象池、详情结果、SKU 结果查看/编辑/清空，存储版本支持按条件清理和全量清空 |
| 电商采集向导 | 15、16.7、16.8 | 工作流目录“模板”按钮已升级为模板库入口；电商列表到详情采集保留四步结构化向导，可配置列表页、滚动、列表字段、详情字段、SKU 规格价格、导出格式；向导可读取元素选择器最近拾取结果并回填 selector，也可从字段旁直接启动拾取并自动回填 |
| 单元测试覆盖 | 15、16.1、16.2、16.3、16.4、16.6 | 已覆盖对象池、滚动策略、滚动联动点击对象池、详情合并、导出预览/模板、动态规格缺失字段等关键数据结构 |

仍不能标记为完成的内容：

- 真实 Taobao 中国内环境连续 20 个商品对象闭环验证。
- 真实 Taobao 长列表中 `__table` 和 `__clickTargetPools` 持续增长验证。
- 真实详情页颜色 x 尺寸 x 价格变化采集联调。
- Phase 7 真实页面回填联动和 Taobao 闭环验证；当前已完成结构化四步向导、最近拾取结果回填、向导内嵌启动拾取和自动回填。
- Phase 16.8 后续 AI 预留；当前已完成 Designer 模板库首版、电商采集向导、多模板骨架和节点 schema 导出，AI 功能继续暂缓，等 Designer 核心能力稳定后再做知识库和对话生成。

### 0.12 最新完成项回落

更新时间：2026-06-30。

本节只记录已经进入代码或 Designer 可操作状态的完成项，方便后续继续开发时先对齐边界。

| 完成项 | 当前状态 | 文档落点 |
| --- | --- | --- |
| 电商采集向导弹框 | 已完成四步向导：列表页、列表字段、详情与规格、导出预览；支持配置列表页匹配、对象池 ID、滚动策略、列表字段、详情字段、SKU 规格价格和导出格式 | 15、16.7 |
| 参数化模板生成 | 已由 `createEcommerceCaptureTemplateDefinition(input)` 生成可编辑画布骨架，不再是固定假数据；生成前会确认是否覆盖当前画布，生成后不自动保存 | 15、16.7 |
| 生成节点链路 | 已生成 `switch-tab -> repeat-task -> element-scroll -> get-text -> event-click collect-targets -> event-click loop-targets -> switch-tab last-detail-target -> get-text detail-fields -> get-text dynamic -> insert-data detailMerge -> close-tab -> export-data detail-results` | 0.5、15、16.7 |
| 真/假分支 | 已保留关键控制流：`repeat-task` 真分支进入滚动补充、假分支进入对象池循环；`event-click loop-targets` 真分支进入详情采集、假分支进入导出 | 15、16.7 |
| 最近拾取回填 | 向导已接入元素选择器当前结果和拾取历史，支持“使用最近拾取”把 CSS selector / XPath 回填到列表项、点击目标、列表字段、详情字段和 SKU 字段 | 15、16.7 |
| 去元素选择器继续拾取 | 向导支持跳转到元素选择器页面继续拾取，并保留当前向导配置；回到向导后可以继续使用最近拾取回填 | 15、16.7 |
| 向导字段内嵌拾取 | 向导字段旁“拾取并回填”会创建带字段上下文的拾取请求，自动切到元素选择器、连接实例、启动拾取，拾取完成后重新打开向导并把 selector 写入对应字段 | 15、16.7 |
| 模板库首版 | 工作流目录“模板”按钮已打开 RPA 模板库，内置电商列表到详情采集向导、通用列表采集、SKU 规格价格采集和表格导出四个模板；直接模板会生成可编辑画布骨架，电商模板继续进入结构化向导 | 15、16.8 |
| 节点 Schema 导出 | 模板库已增加“导出节点 Schema JSON”，导出的 manifest 覆盖全部 Block Library 节点、默认配置、配置分区、字段类型、默认值、必填、可见条件、Runner handler、输出端口、运行时状态键和模板定义 | 16.8 |
| 真实验证前自检 | 模板库顶部已增加“当前工作流电商采集自检”，静态检查滚动补充、列表采集、列表项 selector、点击对象池、详情点击 selector、真/假分支、详情切页回源、详情字段、SKU 动态采集、详情结果导出等关键结构 | 16.2、16.4、16.7 |
| 默认选中节点 | 模板生成后默认选中“采集列表字段”节点，方便后续用元素选择器继续回填列表相关 selector | 16.7 |
| 验证状态 | 最近一次代码验证已通过 `npm run build --prefix frontend`、`go test ./backend/...` 和 `git diff --check`；本文档回落本身只修改 Markdown | 15 |

后续仍未完成的边界保持不变：真实 Taobao 页面闭环验证仍是后续任务；AI 对话生成继续暂缓。

## 1. 目标

本方案用于增强 Lemon-like Designer 的 RPA 插件能力，使其可以完成以下完整链路：

```text
打开列表页
-> 多次滚动加载列表
-> 持续补充列表数据和可点击详情对象
-> 滚动结束后循环点击每个详情对象
-> 切换到详情页
-> 获取详情静态字段
-> 点击颜色/尺寸等联动选项并采集价格
-> 关闭详情页并回到列表页
-> 点击下一个详情对象
-> 所有对象完成后导出 JSON/CSV/纯文本
```

该能力优先用于 Taobao 商品列表和详情页，但设计上应是通用电商页面能力，不把实现写死在 Taobao 的 DOM 结构上。Taobao 页面需要中国内网络环境、登录态和真实实例浏览器，本方案默认在 Trace-Browser 的已登录实例中运行，不做验证码绕过、风控绕过或权限绕过。

## 2. 用户当前需求归纳

用户希望从 Taobao 列表页抓取商品数据，并进入每个商品详情页采集更完整的信息：

- 列表页外层数据：商品名、列表价格、销量、详情链接等。
- 详情页数据：店铺名、商品名、基础价格、发货/服务信息。
- 联动规格数据：颜色分类、尺寸、不同规格组合对应的价格、库存/可售状态。
- 输出数据：JSON 保留父子结构，CSV 可以一行一个 SKU。

用户提出的核心流程语义：

- `重复任务 -> 滚动元素 -> 获取内容` 已经可以在多次滚动中持续补充外部列表数据。
- `重复任务 -> 滚动元素 -> 点击元素` 也应该可以在多次滚动中持续补充“可点击详情对象池”。
- 滚动补充结束后，`点击元素` 进入列表循环点击模式。
- 如果 `点击元素` 是单个元素，走普通分支。
- 如果 `点击元素` 是一组列表对象，它就是控制流节点：
  - 真分支：还有下一个点击对象，点击后进入详情页采集。
  - 假分支：所有点击对象完成，进入导出或汇总。
- 详情采集流程是周而复始的：

```text
点击元素
-> 切换标签页
-> 获取内容
-> 关闭标签页
-> 回到点击元素点击下一个
-> 切换标签页
-> ...
```

## 3. 用户给定验证页面

列表页：

```text
https://s.taobao.com/search?q=%E8%A1%A3%E6%9C%8D&commend=all&ssid=s5-e&search_type=item&sourceId=tb.index&ie=utf8&initiative_id=tbindexz_20170306&tab=all&spm=a21bo.jianhua%2Fa.search_manual.0&clientPreloadId=preload_1782732146577&preLoadOrigin=https%3A%2F%2Fwww.taobao.com&usePreLoad=true
```

详情页示例：

```text
https://item.taobao.com/item.htm?id=958884259769&skuId=5890468825867
```

## 4. 当前节点能力盘点

### 已具备的能力

| 节点 | 当前能力 | 可支撑的部分 |
| --- | --- | --- |
| `switch-tab` 切换标签页 | 按 URL/标题/索引等切换，支持创建和等待加载 | 打开列表页、切到已有页面 |
| `element-scroll` 滚动元素 | 支持页面/元素滚动、单次/持续/受控制流控制、等待、停止原因、滚动后联动 `get-text` 或 `event-click collect-targets` | 触发列表懒加载并持续补充列表数据/点击对象池 |
| `get-text` 获取内容 | 支持普通文本采集、`listCapture/listCaptures` 列表采集、详情字段、动态规格采集、写入 `__table/__lastDetail/__lastSkus/__detailResults` | 抓外层列表、详情字段、SKU 规格价格 |
| `repeat-task` 重复任务 | 真分支执行循环体，次数结束走假分支 | 控制滚动次数 |
| `export-data` 导出数据 | 导出 `data-columns`、商品详情结果、JSON/CSV/纯文本、字段映射、字段顺序和预览 | 导出外层列表、详情父子结构和 SKU 扁平行 |
| `event-click` 点击元素 | 支持单点点击、`collect-targets` 采集点击对象池、`loop-targets` 循环对象池、真/假分支、失败策略和 URL 兜底 | 作为详情循环入口 |
| `close-tab` 关闭标签页 | 关闭当前标签页/窗口 | 详情页采集后关闭 |
| `loop-data` 循环数据 | 遍历表格/变量数据，有真/假分支 | 兼容旧式表格行循环 |
| `insert-data/data-mapping` | 写入表格/变量、`detailMerge` 合并详情结果、详情结果数据源、字段路径和 SKU 扁平化 | 合并详情和 SKU 数据 |

### 已经支撑目标的内部能力

- `get-text` 的 `listCapture/listCaptures` 已能输出多字段行数据。
- `element-scroll` 已支持和后续 `get-text`、`event-click collect-targets` 联动采集。
- `event-click collect-targets/loop-targets` 已支持对象池、真/假分支、状态统计和失败策略。
- `switch-tab/close-tab` 已能围绕上次详情页、来源页、点击对象 URL 和 targetId 做标签页联动。
- `get-text detail-fields/dynamic`、`insert-data detailMerge`、`data-mapping` 和 `export-data detail-results` 已形成详情/SKU 父子结果链路。
- Runner 中已有 `__table`、`__clickTargetPools`、`__lastDetail`、`__lastSkus`、`__lastDetailResult`、`__detailResults` 等协作变量。

### 当前缺口

| 缺口 | 影响 |
| --- | --- |
| 真实 Taobao 闭环验证不足 | 需要确认登录态、中国内网络、详情页打开方式、关闭回源和连续 20 个对象的稳定性 |
| `dynamicCapture` 真实 SKU 页面联调不足 | 颜色/尺寸/库存/价格 selector 的稳定性和价格变化等待策略还需要真实页面验证 |
| 复杂日志摘要需要真实长流程校验 | 当前已覆盖滚动、对象池、详情循环、SKU 组合和失败策略，仍需在真实 Taobao 长流程中确认可读性 |
| 向导真实页面验收不足 | 当前已有结构化向导、最近拾取回填和字段旁拾取自动回填，但还没有在真实 Taobao 页面中完成列表到详情闭环验收 |
| 模板库和路径预设不足 | 已有电商列表到详情内置向导模板，后续仍需沉淀淘宝/天猫/通用电商模板库和更多路径预设 |

## 5. 总体架构设计

### 两阶段执行模型

本能力应拆成两个明确阶段。

### 阶段一：滚动补充阶段

目标：随着页面滚动，不断补充文本数据和可点击详情对象。

```mermaid
flowchart LR
  A["重复任务"] -- "真: 继续滚动" --> B["滚动元素"]
  B --> C["获取内容: 补充列表数据"]
  C --> D["点击元素: 采集点击对象"]
  D --> A
  A -- "假: 滚动结束" --> E["点击元素: 循环点击对象池"]
```

阶段一完成后应得到：

- `__table`：外层商品数据表。
- `__clickTargetPools[poolId]`：详情点击对象池。

### 阶段二：详情循环阶段

目标：按对象池逐个点击详情页，采集详情和联动规格数据。

```mermaid
flowchart LR
  A["点击元素: 循环点击对象池"] -- "真: 点击当前对象" --> B["切换标签页: 详情页"]
  B --> C["获取内容: 详情静态字段"]
  C --> D["获取内容: 联动规格价格"]
  D --> E["数据映射/插入数据"]
  E --> F["关闭详情标签页/回到列表"]
  F --> A
  A -- "假: 对象池完成" --> G["导出数据"]
```

## 6. 数据结构设计

### 6.1 点击对象池

新增运行时变量：

```json
{
  "__clickTargetPools": {
    "taobaoItems": {
      "poolId": "taobaoItems",
      "sourceNodeId": "event-click-xxx",
      "index": 0,
      "targets": []
    }
  }
}
```

点击对象结构：

```json
{
  "id": "item:958884259769",
  "poolId": "taobaoItems",
  "status": "pending",
  "rowIndex": 1,
  "itemId": "958884259769",
  "skuId": "5890468825867",
  "href": "https://item.taobao.com/item.htm?id=958884259769&skuId=5890468825867",
  "normalizedUrl": "https://item.taobao.com/item.htm?id=958884259769",
  "text": "美式翻边性感牛仔短裤...",
  "title": "美式翻边性感牛仔短裤...",
  "price": "19.8",
  "selector": "div.item-card:nth-of-type(1)",
  "targetSelector": "a.item-link",
  "sourceTargetId": "列表页 targetId",
  "detailTargetId": "",
  "boundingRect": {
    "x": 0,
    "y": 0,
    "width": 0,
    "height": 0
  },
  "rawRow": {}
}
```

状态枚举：

- `pending`：未点击。
- `running`：正在采集详情。
- `done`：详情采集完成。
- `failed`：失败，可重试或跳过。
- `skipped`：被规则跳过。

去重优先级：

1. `itemId`
2. `normalizedUrl`
3. `href`
4. `skuId`
5. `title + price`
6. `selector + text`

### 6.2 详情结果结构

建议新增运行时变量：

```json
{
  "__detailResults": [
    {
      "itemId": "958884259769",
      "detailUrl": "https://item.taobao.com/item.htm?id=958884259769",
      "listTitle": "列表页标题",
      "listPrice": "19.8",
      "shopName": "淡淡裤",
      "detailTitle": "美式翻边性感牛仔短裤女夏季辣妹低腰显瘦蓝灰色弹力直筒紧身热裤",
      "skus": []
    }
  ]
}
```

SKU 明细结构：

```json
{
  "skuId": "5890468825867",
  "颜色分类": "深蓝色【今年流行/博主同款】",
  "尺寸": "XS",
  "price": "19.8",
  "stockStatus": "有货",
  "disabled": false
}
```

### 6.3 CSV 扁平化结构

CSV 默认一行一个 SKU：

```text
itemId,detailUrl,shopName,detailTitle,颜色分类,尺寸,price,stockStatus,disabled
958884259769,https://item.taobao.com/item.htm?id=958884259769,淡淡裤,...,深蓝色【今年流行/博主同款】,XS,19.8,有货,false
```

## 7. 节点增强方案

### 7.1 `event-click/link` 点击元素增强

这是本方案的核心节点。

新增模式：

| 模式 | 说明 | 分支 |
| --- | --- | --- |
| `single` 单元素点击 | 当前已有能力，点击一个 selector | 普通成功分支 |
| `collect-targets` 采集点击对象 | 扫描当前页面列表项，把详情点击对象追加到对象池 | 普通成功分支 |
| `loop-targets` 循环点击对象池 | 从对象池取下一个对象并点击 | 真/假分支 |
| `current-row` 当前行点击 | 兼容 `loop-data`，点击当前循环行对应对象 | 普通或真/假可选 |

新增配置：

```json
{
  "clickMode": "collect-targets",
  "poolId": "taobaoItems",
  "itemSelector": "",
  "targetSelector": "a",
  "targetFindBy": "cssSelector",
  "openMode": "new-tab",
  "waitNewTab": true,
  "waitNewTabTimeout": 10000,
  "dedupeBy": ["itemId", "normalizedUrl", "href", "title+price"],
  "resetPoolOnStart": false,
  "maxTargets": 500,
  "sourceFields": [
    { "name": "title", "selector": "", "source": "text" },
    { "name": "price", "selector": "", "source": "text" }
  ]
}
```

采集模式输出：

```json
{
  "ok": true,
  "mode": "collect-targets",
  "poolId": "taobaoItems",
  "targetCount": 80,
  "newTargetCount": 20,
  "duplicateCount": 5,
  "clickTargets": []
}
```

循环点击模式输出：

```json
{
  "ok": true,
  "mode": "loop-targets",
  "branch": "true",
  "poolId": "taobaoItems",
  "index": 3,
  "count": 80,
  "currentTarget": {},
  "sourceTargetId": "列表页 targetId",
  "detailTargetId": "详情页 targetId",
  "detailUrl": "https://item.taobao.com/item.htm?id=958884259769"
}
```

循环结束输出：

```json
{
  "ok": true,
  "mode": "loop-targets",
  "branch": "false",
  "poolId": "taobaoItems",
  "index": 80,
  "count": 80
}
```

画布端口规则：

- `single` 和 `collect-targets`：普通输出端口。
- `loop-targets`：显示真/假两个输出端口。
- 普通连线、真线、假线颜色和标签要明显区分。

### 7.2 `switch-tab` 切换标签页增强

新增匹配来源：

- 上一步输出的 `detailTargetId`。
- 上一步输出的 `detailUrl`。
- 当前点击对象的 `itemId`。
- 当前点击对象的 `normalizedUrl`。

新增配置：

```json
{
  "findTabBy": "last-output-target-id",
  "targetIdFrom": "last.detailTargetId",
  "fallbackMatchPattern": "*item.taobao.com/item.htm*",
  "waitTabLoaded": true,
  "waitTabLoadedTimeout": 30000,
  "waitSelector": "",
  "waitSelectorTimeout": 10000
}
```

验收：

- `event-click` 新开详情页后，`switch-tab` 能稳定切到对应详情页。

### 7.3 `close-tab` 关闭标签页增强

当前能力（2026-08-04 代码已实现，待发行版验收）：

- 关闭当前活动标签页、上一步详情页 targetId，或按 URL 匹配关闭多个标签页。
- 使用 `Target.closeTarget` 后确认 target 已真实消失，CDP 返回失败或目标仍存在时节点直接失败。
- 关闭后可自动激活来源列表页 `sourceTargetId`。
- 关闭浏览器窗口时通过 `Browser.getWindowForTarget` 定位真实 `windowId`，关闭该窗口的全部页面，而不是只关闭当前 tab。
- 关闭最后一个窗口或全部已有窗口时创建独立空白替代窗口，保留当前实例继续运行。
- 新增 `closeType=instance`：复用实例列表的 `BrowserInstanceStop(profileId)`，关闭工作流实际绑定的实例、清理 Designer 会话并终止当前工作流。
- `closeType=instance` 是终止动作：Runner 仅使用当前运行会话的 `session.ProfileID`，不接受任意实例 ID；节点成功后返回 `stopWorkflow=true`，因此其后的普通连线节点不会再执行。
- 如果详情页没有新开标签，而是在当前页打开，则支持 `go-back` 或 `switch-tab` 回列表页。

主要配置：

```json
{
  "closeType": "tab | window | instance",
  "closeTarget": "active-tab | last-detail-target | url-match",
  "activateAfterClose": "auto | source-target",
  "allWindows": false
}
```

### 7.4 `get-text` 获取内容增强

分三层增强。

### A. 列表字段增强

新增字段快捷类型：

- 详情链接 URL。
- URL 参数解析。
- 图片 URL。
- 全部属性对象。
- 完整元素对象。

输出内置字段：

- `$rowIndex`
- `$itemText`
- `$itemSelector`
- `$itemRect`
- `$detailUrl`
- `$itemId`
- `$skuId`

### B. 详情字段采集模式

一次配置多个详情字段：

```json
{
  "captureMode": "detail-fields",
  "fields": [
    { "name": "shopName", "selector": "", "source": "text" },
    { "name": "detailTitle", "selector": "", "source": "text" },
    { "name": "basePrice", "selector": "", "source": "text" }
  ],
  "saveTo": "lastDetail"
}
```

### C. 联动采集模式 `dynamicCapture`

用于颜色/尺寸/价格这类点击后变化的数据。

```json
{
  "captureMode": "dynamic",
  "dynamicCapture": {
    "actionGroups": [
      {
        "name": "颜色分类",
        "groupSelector": "",
        "optionSelector": "",
        "selectedSelector": "",
        "disabledSelector": ""
      },
      {
        "name": "尺寸",
        "groupSelector": "",
        "optionSelector": "",
        "selectedSelector": "",
        "disabledSelector": ""
      }
    ],
    "captureFields": [
      { "name": "price", "selector": "", "source": "text" },
      { "name": "stockStatus", "selector": "", "source": "text" }
    ],
    "waitAfterActionMs": 500,
    "waitForChangeSelector": "",
    "waitForChangeMode": "text-change",
    "maxCombinations": 200,
    "appendMode": "variable-and-table"
  }
}
```

运行步骤：

1. 找到联动动作组。
2. 枚举每组可用选项。
3. 生成笛卡尔积。
4. 逐个点击组合。
5. 等待价格、库存、URL 或 DOM 稳定。
6. 采集字段。
7. 合并当前商品父级数据。
8. 追加为 `skus` 或扁平行。

### 7.5 `sku-capture` 规格价格采集节点

`sku-capture` 可以作为 `get-text dynamicCapture` 的电商专用封装。

短期建议：

- 先实现 `get-text dynamicCapture`。
- 再用 `sku-capture` 作为 UI 预设，自动生成 dynamicCapture 配置。

### 7.6 `insert-data/data-mapping/export-data` 增强

需要支持：

- 父商品数据 + 详情字段 + SKU 数组合并。
- JSON 保留嵌套结构。
- CSV 展开为一行一个 SKU。
- 字段重命名和字段顺序配置。
- 导出前预览。

## 8. UI/UX 方案

### 8.1 点击元素配置页

新增模式切换：

- 单元素点击。
- 采集点击对象。
- 循环点击对象池。
- 当前行点击。

采集点击对象配置区域：

- 列表项选择器。
- 点击目标选择器。
- 对象池 ID。
- 去重规则。
- 最大对象数。
- 是否每次运行清空对象池。
- 对象池预览。

循环点击对象池配置区域：

- 对象池 ID。
- 起始位置。
- 失败策略：跳过、重试、停止。
- 完成后是否清空对象池。

### 8.2 元素选择器增强

新增拾取模式：

- 列表项拾取。
- 列表点击目标拾取。
- 详情字段拾取。
- 联动规格组拾取。
- 联动价格字段拾取。

### 8.3 画布连线

- `event-click` 单元素/采集模式：普通输出端口。
- `event-click` 循环对象池模式：真/假输出端口。
- 真分支建议绿色或蓝色，假分支建议橙色或灰色。
- 端口 tooltip 要说明：
  - 真：已点击当前对象，进入详情页。
  - 假：对象池执行完成。

### 8.4 调试面板

日志里增加：

- 当前对象池 ID。
- 当前对象 index/count。
- 当前 itemId/detailUrl。
- 本次新增对象数和重复对象数。
- 当前规格组合。
- 价格变化前后。
- 失败原因。

存储里增加：

- 点击对象池卡片。
- 详情结果卡片。
- SKU 行数统计。

## 9. Runner 实现方案

当前实现补充：

- Designer 默认运行超时已从 120 秒提升到 10 分钟。
- 已保存旧默认 `120000ms` 的工作流，如果结构包含 `event-click loop-targets + get-text dynamic + export/close-detail` 长详情循环，运行时会自动扩展到 10 分钟。
- 用户在设置中显式填写非默认运行超时时，Runner 尊重用户配置。

### 9.1 运行时状态

在 `rpaDesignerRunContext.Variables` 中维护：

- `__clickTargetPools`
- `__detailResults`
- `__lastClickTarget`
- `__lastDetailTargetId`
- `__lastSourceTargetId`

### 9.2 采集对象池

新增函数：

```go
rpaDesignerRunClickCollectTargets(...)
```

职责：

- 在当前页面执行 JS，按 `itemSelector/targetSelector` 提取对象。
- 规范化 URL。
- 解析 `itemId/skuId`。
- 合并到 `__clickTargetPools[poolId]`。
- 输出新增/重复/总数。

### 9.3 循环点击对象池

新增函数：

```go
rpaDesignerRunClickLoopTargets(...)
```

职责：

- 读取对象池当前 index。
- 如果 index >= count，输出假分支。
- 否则取当前 target。
- 尝试在当前列表页重新定位 DOM 并点击。
- 若 DOM 不存在但 target 有 `href`，按配置直接打开 URL。
- 记录 `sourceTargetId/detailTargetId`。
- 输出真分支。

### 9.4 分支选择

Runner 需要让 `event-click/link` 输出控制流分支：

- `branch = true`：进入详情采集。
- `branch = false`：进入导出。

单元素和采集模式不使用真/假分支。

### 9.5 标签页恢复

`close-tab` 执行后：

- 优先关闭 `last.detailTargetId`。
- 激活 `last.sourceTargetId`。
- 如果来源标签页不存在，按列表页 URL 重新切换或打开。

### 9.6 联动采集

新增函数：

```go
rpaDesignerRunGetTextDynamicCapture(...)
```

职责：

- 执行页面 JS 枚举动作组。
- 点击每个组合。
- 等待变化。
- 采集字段。
- 输出 rows/skus。
- 追加到变量或表格。

## 10. 开发阶段

### Phase 1：基础状态和模板变量

目标：

- 增加统一模板变量渲染。
- 增加点击对象池运行时结构。

范围：

- 后端：模板渲染覆盖 URL、selector、文本值。
- 后端：新增 `__clickTargetPools` 读写工具。
- 前端：变量插入器增加当前点击对象、对象池字段。
- 测试：模板能从 `last/currentTarget/loopData` 渲染 URL 和 selector。

验收：

- `new-tab/switch-tab/event-click/get-text` 能使用 `{{last.currentTarget.href}}`。

当前状态：已完成。Runner 会在每个节点执行前递归渲染配置里的字符串模板，覆盖 URL、selector、文本值和嵌套数组/对象；Designer 配置编辑器已提供运行时模板快捷插入。

### Phase 2：点击元素采集对象池

目标：

- `event-click` 支持采集点击对象模式。

范围：

- 前端：点击元素配置页新增模式和对象池配置。
- 后端：实现采集对象池表达式。
- 日志：输出 `targetCount/newTargetCount/duplicateCount`。
- 存储：能看到对象池内容。

验收：

- `repeat-task -> element-scroll -> event-click` 多次执行后，对象池持续增长并去重。

### Phase 3：点击元素列表循环

目标：

- `event-click` 支持对象池循环点击和真/假分支。

范围：

- 前端：画布根据模式显示真/假端口。
- 后端：对象池 index 状态维护。
- 后端：点击当前对象，记录 source/detail target。
- 后端：对象池完成后输出假分支。

验收：

- `event-click` 真分支能逐个进入详情页。
- 所有对象完成后走假分支到导出。

### Phase 4：标签页联动

目标：

- 点击详情页后稳定切换，详情采集后稳定回到列表页。

范围：

- `switch-tab` 支持上一步 targetId/detailUrl 匹配。
- `close-tab` 支持关闭详情并激活来源列表。
- 增加错误恢复：详情标签页丢失、来源标签页丢失。

验收：

- `点击元素 -> 切换标签页 -> 关闭标签页 -> 回到点击元素` 能连续执行不少于 20 个对象。

### Phase 5：获取内容详情字段和联动采集

目标：

- `get-text` 支持详情字段采集和 dynamicCapture。

范围：

- 前端：详情字段配置 UI。
- 前端：联动动作组配置 UI。
- 后端：动态点击、等待变化、采集字段。
- 日志：记录每个组合。

验收：

- 示例详情页能采集店铺名、商品名、基础价格。
- 能枚举颜色 x 尺寸并采集每个组合价格。

### Phase 6：数据合并和导出

目标：

- 商品父数据和 SKU 子数据可清晰输出。

范围：

- `data-mapping` 支持父子合并。
- `insert-data` 支持追加详情结果。
- `export-data` 支持 JSON 嵌套和 CSV 展开。
- 导出预览。

验收：

- JSON 中每个商品包含 `skus` 数组。
- CSV 一行一个 SKU。

### Phase 7：电商采集向导

目标：

- 降低用户配置成本，一键生成节点链路。

向导步骤：

1. 选择列表项。
2. 选择标题、价格、销量。
3. 选择点击目标。
4. 配置滚动补充次数。
5. 选择详情页标题、店铺、价格。
6. 选择颜色/尺寸规格组。
7. 预览 SKU 矩阵。
8. 生成工作流。

验收：

- 用户通过向导可生成完整流程，不需要手写 JS。

## 11. 最终推荐节点链路

```mermaid
flowchart LR
  A["触发器"] --> B["切换标签页: 列表页"]
  B --> C{"重复任务: 滚动补充"}
  C -- "真" --> D["滚动元素"]
  D --> E["获取内容: 列表数据"]
  E --> F["点击元素: 采集点击对象"]
  F --> C
  C -- "假" --> G{"点击元素: 循环点击对象池"}
  G -- "真" --> H["切换标签页: 详情页"]
  H --> I["获取内容: 详情字段"]
  I --> J["获取内容: 联动规格价格"]
  J --> K["数据映射/插入数据"]
  K --> L["关闭详情页/回到列表"]
  L --> G
  G -- "假" --> M["导出数据"]
```

## 12. 验收标准

基础验收：

- 在中国内网络和已登录实例浏览器中，列表页能滚动补充不少于 20 个商品。
- `get-text` 能采集标题、列表价格、销量。
- `event-click` 采集对象池能生成不少于 20 个详情点击对象。
- 对象池能按 `itemId/detailUrl` 去重。

循环验收：

- `event-click` 对象池循环模式真分支能逐个点击商品。
- `switch-tab` 能切到对应详情页。
- `close-tab` 后能回到来源列表页。
- 对象池完成后走假分支到导出。

详情验收：

- 能采集详情页店铺名、商品名、基础价格。
- 能识别颜色分类、尺寸两个规格维度。
- 能输出每个规格组合对应价格。
- 不可选/售罄规格不会让流程中断。

导出验收：

- JSON 非空，每个商品包含 `skus` 数组。
- CSV 非空，一行一个 SKU。
- 导出字段包含店铺名、商品名、颜色分类、尺寸、价格。

稳定性验收：

- 遇到登录、验证码、页面异常时暂停或跳过，不无提示失败。
- 采集日志能定位失败发生在哪个商品、哪个规格组合。

## 13. 风险和边界

- Taobao DOM 变化快，必须优先使用相对选择器、文本邻近关系、属性和多候选 selector。
- 强 `nth-of-type` 选择器只能作为兜底，不应作为主方案。
- 价格可能有活动价、平台补贴价、优惠前价格，必须允许用户指定最终价格字段。
- SKU 价格必须点击后等待变化，不能只读取初始 DOM。
- 部分商品没有尺寸或只有单规格，联动采集必须兼容。
- 详情页可能复用当前 URL 或更新 `skuId`，需要读取点击后的 URL 或页面状态。
- 不做验证码绕过，只支持用户手动处理后继续。

## 14. 优先实现顺序

推荐先做最小可用闭环：

1. `event-click` 采集点击对象池。
2. `event-click` 对象池循环真/假分支。
3. `switch-tab/close-tab` 与详情页 targetId 联动。
4. `get-text` 详情字段采集。
5. `get-text dynamicCapture` 联动规格价格。
6. `export-data` JSON/CSV 父子结构导出。
7. 电商采集结构化向导、最近拾取回填和向导内嵌启动拾取自动回填已完成，真实 Taobao 页面闭环验证待执行。

这样第一阶段完成后就能跑通：

```text
滚动补充点击对象 -> 点击详情 -> 切页 -> 获取详情基础字段 -> 关闭详情 -> 下一个 -> 导出
```

后续再补 SKU 联动和导出增强，风险最低。

## 15. 当前实现进度

更新时间：2026-06-30。

### 已落地

- Lemon-like Designer 基础工作台已落地：
  - 进入流程设计会打开独立 Designer 窗口，左侧菜单为流程设计专用的工作流、包、计划、存储、日志、设置、元素选择器。
  - 工作流目录支持新建、打开、复制、删除、Trace JSON 导入导出，已隐藏 Automa 导出入口。
  - 工作流详情眼睛弹窗可查看工作流元信息和节点概览，节点概览区域固定高度并允许滚动。
  - 工作流目录卡片已瘦身，长名称省略显示，操作按钮紧凑化并左对齐。
  - 工作流目录新增“模板”按钮，打开某个工作流后会进入电商采集向导弹框。
  - “模板”按钮已升级为 RPA 模板库入口，首版内置 4 个模板：
    - 电商列表到详情采集：打开结构化向导。
    - 通用列表采集：生成 `element-scroll -> get-text(listCapture) -> export-data` 的列表采集骨架。
    - SKU 规格价格采集：生成 `get-text detail-fields -> get-text dynamic -> insert-data detailMerge -> export-data detail-results` 的详情页 SKU 骨架。
    - 表格导出：生成可直接配置 JSON/CSV/纯文本导出的表格导出骨架。
  - 模板库新增“导出节点 Schema JSON”，可导出 `trace-rpa-designer-node-schema.json`：
    - 覆盖全部 Block Library 节点。
    - 自动合并配置编辑器字段和默认配置补充字段。
    - 字段包含类型、默认值、必填、选项、提示、可见条件。
    - Runner 语义包含 handler、输出端口、运行时状态键和是否控制流。
    - 同时带出模板库模板定义，供后续知识库和对话生成工作流复用。
  - 模板库顶部新增“当前工作流电商采集自检”：
    - 检查 `repeat-task + element-scroll` 滚动补充链路。
    - 检查 `get-text` 列表采集和列表项 selector 是否仍为占位。
    - 检查 `event-click collect-targets/loop-targets` 对象池循环。
    - 检查对象池真/假分支和导出分支是否完整。
    - 检查 `switch-tab last-detail-target` 和 `close-tab last-detail-target` 是否能形成详情页回源链路。
    - 检查 `get-text detail-fields/dynamic`、SKU 规格价格采集和 `export-data detail-results`。
  - 电商采集向导包含列表页、列表字段、详情与规格、导出预览四步，可配置 URL 匹配、滚动次数、列表项、详情链接、列表字段、详情字段、颜色/尺寸/价格/库存 selector 和导出格式。
  - 电商采集向导字段旁支持“拾取并回填”：点击后会自动切到元素选择器、连接当前运行实例、启动元素拾取，拾取完成后重新打开向导并写入对应字段。
  - 向导仍保留“使用最近拾取”，可从当前拾取结果或拾取历史手动回填 selector。
  - 向导生成 `repeat-task -> element-scroll -> get-text -> event-click collect-targets -> event-click loop-targets -> switch-tab -> get-text detail-fields -> get-text dynamic -> insert-data detailMerge -> close-tab -> export-data detail-results` 节点链路。
  - 向导默认保留真/假分支：滚动补充完成后进入对象池循环，对象池完成后进入导出；生成时会询问是否覆盖当前画布，生成后不自动保存。
- 画布和 Block Library 基础体验已落地：
  - Block Library 已按通用、浏览器、Web 点击互动、控制流、数据五大类整理。
  - 节点可拖入画布，节点双击进入中文结构化编辑，节点卡片支持删除、设置、启用/禁用、运行和注释展示。
  - 画布支持 Ctrl + 鼠标滚轮缩放、单击拖动画布、框选多节点、多选移动、Delete/Del 删除多选节点。
  - 节点选中样式、真/假分支端口、普通/真/假连线样式已增强；连线为彩色动态虚线，真/假分支与普通连线可区分。
  - 迷你地图固定在画布右下角，右侧配置栏默认折叠以增加画布可用面积。
- 元素选择器和列表拾取已落地：
  - 点击“开始拾取”或“列表拾取”时会先连接实例，再进入拾取状态，减少手动连接步骤。
  - 专用实例和默认实例选择支持搜索，元素选择器默认优先跟随工作流使用实例。
  - 拾取状态可在菜单切换后持续保持，除非用户停止拾取或实例关闭。
  - 列表拾取支持外层范围、字段识别、字段保存、列表拾取管理、多组列表追加、编辑和删除。
  - 属性内容增强为可拾取全部内容：text、HTML、CSS Selector、XPath、完整元素对象、全部属性对象、href/src/title/alt/value/data-* 等多属性数组。
  - 属性内容支持从当前元素继续向下级标签查找，例如从 `td` 递进到内部 `a/img/span` 后再取文本或属性。
  - 元素选择器可把规格组、规格选项、价格字段、库存字段和联动等待选择器回填到 `get-text dynamicCapture`。
- 浏览操作录制基础能力已落地：
  - 支持开始/停止录制、同步录制事件、清空录制事件和追加到画布。
  - 录制过程中如果对应实例浏览器关闭，会自动结束录制，避免后台状态残留。
- `element-scroll` 滚动元素能力已增强：
  - 支持 `single` 单次滚动、`continuous` 持续滚动、`controlled` 受控制流控制三种策略。
  - 支持整个页面滚动和元素滚动，保留 CSS/XPath 选择器查找。
  - 支持滚动到可视区域、横向/纵向增量、平滑滚动、每次滚动后等待毫秒。
  - 持续滚动支持保护超时、空转停止次数、最大滚动步数；`0` 表示对应限制不启用。
  - Runner 输出 `strategy/maxIdle/maxSteps/stopReason/timedOut/reachedEnd/iterations`，方便日志判断为何停止。
  - 当后续直接连接 `get-text` 时，滚动每执行一次就会追加采集一次内容，避免只采集初始页面。
  - 当后续直接连接 `event-click collect-targets` 时，滚动每执行一次就会追加采集一次点击对象池，避免长列表懒加载后只收集首屏详情对象。
  - 联动点击对象池输出会带出 `linkedClickTargets/clickTargetPoolId/clickTargetCount/newClickTargets/duplicateClickTargets/clickTargetPoolStats`，并同步 `variable:__clickTargetPools`。
  - 被滚动节点吸收执行的后续 `event-click collect-targets` 会被 Runner 标记为已捕获，避免同一次流程里再次重复采集。
- `event-click` 已增加点击模式：
  - `single`：保留原单元素点击能力。
  - `collect-targets`：从列表项中采集详情点击对象，不立即进入详情页。
  - `loop-targets`：按对象池 index 循环点击详情对象。
  - `loop-targets` 在对象池目标已有详情 URL 时默认直接新开 URL，避免淘宝长列表滚动后旧元素坐标/selector 变化导致点错商品或无法弹出新标签。
  - 详情循环的新标签等待已拆分为 target 短等待和详情页可用等待，`switch-tab last-detail-target` 默认等页面 interactive 后交给详情字段节点继续等具体元素，减少长流程中无效等待。
- `event-click collect-targets` 后端已支持：
  - `itemSelector/itemFindBy` 查找列表项。
  - `targetSelector/targetFindBy` 在列表项内查找可点击详情目标。
  - 自动提取 `href/detailUrl/itemId/skuId/text/title/selector/targetSelector/boundingRect`。
  - 写入运行变量 `__clickTargetPools`。
  - 按 `itemId/normalizedUrl/skuId/selector+text` 去重。
  - 支持 `maxTargets` 限制单次采集数量。
  - 支持 `resetPoolOnStart` 主动重置对象池，默认仍为追加去重。
- `event-click loop-targets` 后端已支持：
  - 从对象池取当前对象并维护 `index`。
  - 输出 `__lastClickTarget/currentTarget/detailUrl/href`。
  - 对象存在时走真分支，对象池完成时走假分支。
  - 新采集对象默认 `pending`，循环点击时会更新为 `running/done/failed/skipped`。
  - 对象已有 `detailUrl/normalizedUrl/href` 时会优先使用对象池保存的 URL 直接新开详情页，避免滚动后的旧 DOM 坐标点击到错误商品。
  - DOM 目标丢失时按“保存的目标 selector -> 列表项内目标 selector -> URL”顺序兜底。
  - 支持失败策略：失败停止、跳过并继续、失败重试次数。
  - 跳过失败对象时，会在同一次 loop 节点执行中继续尝试下一个对象，避免错误进入详情采集分支。
  - 输出对象池统计 `poolStats`，包含 total/pending/running/done/failed/skipped。
- Designer 存储页已增加点击对象池可观测能力：
  - 运行存储会将 `__clickTargetPools` 标准化为 `clickTargetPools` 顶层区，同时保留到 `allVariables.__clickTargetPools`。
  - 存储页增加“点击对象池”卡片，显示总对象数、对象池数量、当前 index 和失败数量。
  - 点击“点击对象池”卡片可查看/编辑对象池 JSON；“清空当前”和“清空全部”会包含对象池。
  - 导入/导出 Designer 存储会保留 `clickTargetPools`。
- Designer 画布已支持：
  - `event-click` 只有在 `loop-targets` 模式下显示真/假输出端口。
  - `loop-targets` 新连线默认走真分支。
  - 普通 `event-click` 仍保持普通单输出端口。
- 标签页联动已开始落地：
  - `event-click loop-targets` 新标签页点击后会尝试识别详情页 `detailTargetId/detailUrl`。
  - 新标签 target 检测与页面可用等待已拆分；有 URL 兜底时 target 检测默认短等，避免 15-30 秒无效等待。
  - `switch-tab` 支持按“上次详情标签页、上次来源标签页、上次点击对象 URL、指定 targetId”切换。
  - `switch-tab last-detail-target` 默认等到页面 interactive 即可，后续由详情字段节点按 selector 精确等待。
  - `close-tab` 支持关闭“上次详情标签页”，并可在关闭后激活“上次来源标签页”。
  - Taobao 详情 URL 匹配支持用 `id/skuId` 归一化比较，降低长参数 URL 变化带来的误匹配。
- 运行时模板变量已补齐：
  - Runner 会在节点执行前递归渲染配置模板，URL、selector、文本、请求体、嵌套 `dataList` 等字段都可使用运行时变量。
  - 支持 `{{last.currentTarget.href}}`、`{{last.currentTarget.selector}}`、`{{last.detailTargetId}}`、`{{variables.__lastClickTarget.href}}`、`{{variables.__clickTargetPools}}`、`{{loopData.data}}` 等模板。
  - Designer 配置编辑器在输入框、文本域和表达式字段中提供“运行模板”快捷插入。
  - 变量候选已包含 `__lastClickTarget`、`__clickTargetPools`、`__lastDetail`、`__lastSkus`、`__lastDetailResult`、`__detailResults`、`__table`。
- `get-text` Phase 5 基础能力已落地：
  - 新增 `captureMode: text/detail-fields/dynamic`。
  - `detail-fields` 支持一次采集多个详情字段，写入 `lastDetail` 和 `__lastDetail`。
  - `detail-fields` 字段取值支持 text、HTML、属性、全部属性对象、完整元素对象、多属性数组、子级属性。
  - `detail-fields` 对非必填字段默认短等待，必填字段仍按配置等待，避免可选分类/面包屑缺失时拖慢每个商品详情循环。
  - `dynamic` 支持 `dynamicCapture.actionGroups` 枚举颜色/尺寸等可点击规格组。
  - `dynamic` 支持逐个点击规格组合、等待文本变化、采集价格/库存等字段。
  - `dynamic` 支持连续等待变化超时后的自适应短等待，以及组合内多个规格按钮的中间短等待，减少价格不变化时的长流程阻塞。
  - `dynamic` 输出 `skus/rows`，并自动合并当前点击对象和上一轮详情字段。
  - `dynamic` 写入 `skus`、`__lastSkus`、`__lastDetailResult`、`__detailResults`，可按配置追加到 `__table`。
  - Designer 已为 `get-text` 增加“普通内容 / 详情字段 / 联动规格/价格”配置入口。
- `export-data` Phase 6 基础能力已落地：
  - 新增导出数据源 `detail-results`，读取 `__detailResults`，无列表时回退到 `__lastDetailResult`。
  - JSON 导出会规范化商品结构，将 `target/details` 合并为商品父级字段，并保留 `skus` 数组。
  - CSV 导出会自动展开商品父级字段 + 单个 SKU 字段，一行一个 SKU。
  - Designer 导出节点已增加“商品详情结果”数据源选项。
  - 导出节点支持 `fieldMappings/exportFieldMappings/fieldAliases` 字段重命名。
  - 字段映射支持原字段、导出字段名、是否导出；关闭导出的字段会从 JSON/CSV 中移除。
  - CSV 导出支持 `fieldOrder/exportFieldOrder/csvFieldOrder` 字段顺序。
  - 导出结果会输出 `preview`，包含预览 headers/rows/items。
  - 支持 `previewOnly` 只生成预览和导出内容，不写文件、不触发浏览器下载。
  - Designer 导出节点已增加字段映射可视化编辑、字段顺序拖拽/上移/下移、预览行数、仅预览配置入口。
  - Designer 导出节点已增加导出预览弹窗：
    - JSON 预览显示当前存储/最近运行中的父子结构。
    - CSV 预览显示表格 header 和前 N 行。
    - 纯文本预览按当前 payload 转换显示。
- `insert-data/data-mapping` Phase 6 合并能力已开始落地：
  - `insert-data` 支持 `appendDetailResult/detailMerge`，可把当前点击对象、`__lastDetail`、`__lastSkus` 和本节点字段合并为商品详情结果。
  - `insert-data` 会更新 `__lastDetailResult` 并追加到 `__detailResults`。
  - `detailMerge` 支持额外 `details/parentFields/detailFields` 字段和 `topLevel/productFields` 顶层字段。
  - `detailMerge` 支持从指定 SKU 变量读取子表，默认回退到 `__lastSkus`。
  - `data-mapping` 新增详情结果数据源：
    - `detail-results`：商品父子嵌套结果。
    - `detail-results-flat`：SKU 展开扁平行。
    - `last-detail-result`：当前商品详情结果。
    - `last-skus`：当前商品 SKU 数组。
  - `data-mapping` Runner 已支持字段路径和输出字段名：
    - `path/sourcePath/dataPath` 可读取 `details.shopName`、`target.itemId`、`skus.0.price` 等嵌套路径。
    - `outputName/destinationName/destName` 可直接指定输出字段名。
    - 保持兼容原有 `name -> destinations` 映射。
  - Designer 插入数据节点已增加“详情结果合并”配置区域。
  - Designer 插入数据节点的 `detailMerge` 已从纯 JSON 升级为可视化合并规则：
    - 可配置启用状态、追加/替换模式、当前插入行用途。
    - 可选择是否包含上次详情字段、当前插入行和上次 SKU。
    - 可指定 SKU 来源变量。
    - 可维护额外商品父级字段和商品顶层字段，并支持运行模板快捷插入。
  - Designer 插入数据节点已补充写入说明：数据列追加到 `__table`，变量写入运行变量，详情结果追加到 `__detailResults`。
  - Designer 数据映射节点已增加详情结果相关数据源选项。
  - Designer 数据映射节点已从通用 object-list 升级为字段映射编辑器：
    - 每行配置来源字段、嵌套路径和输出字段名。
    - 内置常用电商路径快捷选择。
    - 路径为空时读取平铺来源字段，路径存在时优先读取路径。
- Designer 存储观测已增强：
  - 存储快照显式带出 `detailResults` / `lastSkus`，分别对应 `variables.__detailResults` / `variables.__lastSkus`。
  - 存储快照显式带出 `clickTargetPools`，对应 `variables.__clickTargetPools`。
  - 存储页新增“详情结果”和“SKU 结果”卡片。
  - 存储页新增“点击对象池”卡片。
  - 卡片可点击查看/编辑对应 JSON，再次点击可回到全部存储视图。
  - 清空当前卡片和清空全部会同步清理点击对象池、详情结果、SKU 结果。
  - 存储版本支持按来源、时间按条件清理。
  - “清空版本”会彻底删除当前工作流全部存储版本，不受设置中的存储版本保留数量限制。
- Designer 日志观测已增强：
  - 日志页支持状态、时间、搜索关键词筛选。
  - 按条件删除会复用状态、时间、搜索关键词；清空日志会彻底删除当前工作流全部运行日志和步骤日志，不受日志保留数量限制。
  - 步骤日志新增“运行摘要”，可直接看到滚动策略、滚动次数、停止原因、空转/步数/超时限制、联动列表/内容采集次数。
  - 当滚动联动 `event-click collect-targets` 时，运行摘要会显示对象池 ID、总数、新增数和重复数。
  - 当执行 `event-click loop-targets` 时，运行摘要会显示对象池、当前对象进度、itemId、详情页 URL、真/假分支、对象池状态、尝试次数、跳过数量和失败策略。
  - 当执行 `get-text dynamic` 时，运行摘要会显示 SKU 组合数、禁用组合数、字段列表和一个组合示例。
  - 当节点输出 `detailResult/detailResultCount` 时，运行摘要会显示 itemId、商品名、店铺名、SKU 数量和详情结果总数。
  - Designer run 日志导出 JSON/CSV/纯文本时会带出 `summary` / 摘要字段，便于离线排查。
- 其他节点补强已落地：
  - `notification` 通知节点已接入系统通知调用。
  - `clipboard` 剪切板节点支持从变量或表格列写入剪切板，也保留从剪切板写入变量或表格列。
  - `new-tab/switch-tab/new-window` 的“等待标签页加载”会真正等待目标标签页加载完成。
  - `export-data` 支持节点级导出文件夹选择；未选择时按设置中的下载保存策略处理。
  - 浏览器默认下载策略、工作流下载目录和用户选择位置策略已经纳入导出路径逻辑。
- 已增加单元测试：
  - 点击对象池按商品 ID/URL 去重。
  - 点击对象池对象初始状态为 `pending`，对象池状态统计可识别 pending/running/done/failed/skipped。
  - `event-click loop-targets` 会生成目标 selector、列表项内目标 selector 和 URL 兜底配置。
  - `event-click loop-targets` 支持失败停止/跳过策略和 URL 兜底开关。
  - Designer 存储规范化会保留并恢复 `__clickTargetPools`。
  - 空对象池时 `loop-targets` 走假分支。
  - `event-click loop-targets` 被识别为控制流节点。
  - Taobao 详情 URL 按 `id/skuId` 匹配。
  - `switch-tab` 能使用上次详情对象切换到详情标签页。
  - `get-text` 采集模式识别、动态行合并、详情结果追加。
  - `export-data detail-results` JSON 保留 `skus`，CSV 展开为一行一个 SKU。
  - `export-data` 字段重命名、字段顺序和 `previewOnly`。
  - `export-data` 禁用字段不会出现在真实导出中。
  - `insert-data` 合并当前点击对象、详情字段、SKU 和插入字段到 `__detailResults`。
  - `data-mapping` 读取 `detail-results-flat` 并映射为 SKU 扁平行。
  - `data-mapping` 支持嵌套路径读取、数组路径 `skus.0.price` 和直接 `outputName` 输出字段。
  - `dynamicCapture` 表达式支持属性变化、URL 变化、selector 出现/消失等高级等待模式。
  - `dynamicCapture` 会保留初始禁用规格候选，并在组合执行时把仍不可选的组合输出为 `disabled: true`，不会中断整组采集。
  - Designer 存储规范化会保留并恢复 `__detailResults` 和 `__lastSkus`。
  - 节点配置模板渲染可从运行上下文读取 `last.currentTarget`、`variables.__lastClickTarget` 等字段，并支持嵌套配置。
  - `element-scroll` 策略归一化、旧版 `continuousScroll` 兼容、受控制流控制策略、滚动后联动 `event-click collect-targets`、联动输出跳过已执行节点逻辑。
  - 滚动联动点击对象池输出会保留 `linkedClickTargets`、对象池统计和 `variable:__clickTargetPools`。

### 已验证

- 上一轮 `go test ./backend/...` 通过。
- 上一轮 `npm run build --prefix frontend` 通过。
- 本轮 `go test ./backend/...` 通过。
- 本轮 `npm run build --prefix frontend` 通过。

### 待继续

- Phase 4 剩余：需要用真实浏览器实例验证连续 20 个详情页的打开、切换、关闭、回源列表闭环。
- Phase 5 剩余：`get-text dynamicCapture` 已有中文结构化编辑器、高级等待策略、不可选组合标记和元素选择器基础回填；后续需要用真实 Taobao/电商详情页验证颜色 x 尺寸组合点击后的价格变化采集。
- Phase 6 剩余：`insert-data` 详情合并、`data-mapping` 字段映射、`export-data` 导出预览、纯文本模板基础能力已具备；后续保留更多电商导出模板和真实数据 UI 微调。
- Phase 6B/滚动联动剩余：验证 `element-scroll continuous/controlled` 在真实 Taobao 长列表中的停止原因、追加内容和追加点击对象池效果。
- 日志可观测剩余：运行摘要已覆盖滚动停止原因、限制参数、联动内容采集、点击对象池增量、详情循环对象、SKU 组合、详情结果和失败策略；后续主要在真实淘宝长流程中校验摘要是否足够直观。
- Phase 7 剩余：结构化电商采集向导、最近拾取回填、向导内嵌拾取自动回填、模板库首版、节点 schema 导出和真实验证前结构自检已完成；真实页面回填联动、真实 Taobao 闭环验证仍待执行。

## 16. 后续开发任务清单

本清单用于后续逐项开发和验收。执行时优先从 P0 开始，不要在 P0 闭环稳定前开发 AI 对话生成。

### 16.1 P0：详情结果合并能力

目标：让列表页数据、详情页字段、SKU 联动字段可以稳定合并成 `__detailResults`。

当前状态：基础 Runner、Designer 配置入口、`insert-data detailMerge` 可视化编辑器、`data-mapping` 字段路径编辑器、导出预览基础能力和单元测试已完成；后续继续补运行时预览和更多 UI 细节。

后端任务：

- [x] 在 `insert-data` 中增加 `detailMerge` 配置。
- [x] 支持把当前 `__lastClickTarget`、`__lastDetail`、`__lastSkus` 和用户插入字段合并成一个商品详情结果。
- [x] 支持追加到 `__detailResults`，并更新 `__lastDetailResult`。
- [x] 在 `data-mapping` 中增加详情结果数据源：
  - `detail-results`：父子嵌套结构。
  - `detail-results-flat`：一行一个 SKU 的扁平结构。
  - `last-detail-result`：当前商品详情结果。
  - `last-skus`：当前商品 SKU 数组。
- [x] 在 `data-mapping` 中支持字段路径：
  - `path/sourcePath/dataPath` 嵌套读取。
  - `outputName/destinationName/destName` 直接输出字段名。
  - 兼容原 `name -> destinations`。

前端任务：

- [x] `insert-data` 节点增加“详情结果合并”区域。
- [x] `insert-data detailMerge` 增加可视化合并规则编辑：
  - 启用状态、追加/替换模式、当前插入行用途。
  - 是否包含上次详情字段、当前插入行和上次 SKU。
  - SKU 来源变量。
  - 额外商品父级字段和商品顶层字段。
- [x] `data-mapping` 节点数据源下拉增加详情结果相关选项。
- [x] `data-mapping` 节点增加可视化字段映射编辑器：
  - 来源字段。
  - 嵌套路径。
  - 输出字段名。
  - 常用电商路径快捷填充。
- [x] 表单说明继续细化：
  - 写入变量是写运行变量。
  - 写入表格是追加到 `__table`。
  - 写入详情结果是追加到 `__detailResults`。

测试任务：

- [x] 单测：`insert-data` 能把 `__lastClickTarget + __lastDetail + __lastSkus` 合并进 `__detailResults`。
- [x] 单测：`data-mapping` 读取 `detail-results-flat` 后能输出 SKU 扁平行。
- [x] 单测：`data-mapping` 可读取嵌套路径和数组路径，并按输出字段名写出。
- [x] 单测：没有 SKU 时仍能输出商品父级结果。

验收：

- 运行完成后，存储页能看到 `__detailResults` 非空。
- JSON 导出有 `skus` 子数组。
- CSV 导出一行一个 SKU。

### 16.2 P0：点击对象池循环稳定性

目标：真实浏览器实例中能连续处理多个详情页。

当前状态：Runner 的对象池状态、失败策略、重试次数、跳过失败对象继续下一个、嵌套 selector / URL 兜底和日志输出字段已补强；真实淘宝实例连续 20 个对象的端到端验证仍待执行。

后端任务：

- [x] `event-click loop-targets` 日志增加：
  - `poolId`
  - `index/count`
  - `itemId`
  - `detailUrl`
  - `sourceTargetId`
  - `detailTargetId`
  - `branch`
- [x] 点击目标丢失时的兜底顺序固定为：
  1. 用对象池保存的 selector 重新查找。
  2. 用 `targetSelector` 在当前列表项内查找。
  3. 用 `href/detailUrl` 直接打开。
  4. 标记当前对象 failed，并按配置跳过或停止。
- [x] 对象池增加对象状态更新：
  - `pending`
  - `running`
  - `done`
  - `failed`
  - `skipped`

前端任务：

- [x] `event-click` 配置中增加失败策略：
  - 跳过并继续。
  - 重试 N 次。
  - 失败停止。
- [x] 存储页增加点击对象池卡片，显示总数、当前 index、失败数。

测试任务：

- [x] 单测：对象池完成后走假分支。
- [x] 单测：点击失败策略、URL 兜底开关和对象池状态统计。
- [x] 单测：新采集对象初始状态为 `pending`。
- [ ] 真实实例验证：对象状态从 `pending -> running -> done/failed/skipped` 正确变更。

验收：

- [ ] 在真实实例中连续处理不少于 20 个对象。
- [ ] 关闭详情页后能回到来源列表。
- [ ] 中途失败对象可在日志和存储中定位。

### 16.3 P0：`get-text dynamicCapture` 可视化编辑器

目标：用户不需要手写 JSON 就能配置颜色、尺寸、价格采集。

当前状态：基础中文结构化编辑器、高级等待策略、不可选组合 `disabled` 标记、必填字段缺失聚合和元素选择器基础回填已完成，并保持兼容原有 `dynamicCapture` JSON；真实 Taobao 详情页联调仍待继续。

前端任务：

- [x] `get-text` 的“联动规格/价格”模式拆成中文表单：
  - 规格组名称。
  - 规格组容器 selector。
  - 选项 selector。
  - 禁用 selector。
  - 点击后等待毫秒。
  - 等待变化字段。
  - 等待变化超时。
  - 最大组合数。
- [x] 采集字段使用结构化编辑：
  - 字段名。
  - selector。
  - 内容类型：text、HTML、属性、全部属性、完整元素、多属性数组。
  - 属性名/多属性名。
  - 下级 CSS 选择器，用于从父元素继续向下找 `a/img/span` 等子内容。
  - 是否必填。
- [x] 支持常用属性内容多选：
  - `href`
  - `src`
  - `title`
  - `alt`
  - `value`
  - `data-sku-id`
  - 全部属性对象。
  - 完整元素对象。
  - CSS Selector。
  - XPath。
- [x] 支持“取值数组源码”，可用每行一个高级表达式继续扩展：
  - `attr:data-id`
  - `child:a|attr:href`
  - `child:img|attr:src`
- [x] 支持从元素选择器回填：
  - 规格组。
  - 规格选项。
  - 价格字段。
  - 库存字段。
  - 联动等待变化选择器。
  - 已有采集字段选择器。
- [x] 支持把“扫描当前实例”的实测命中结果写入元素选择器候选历史：
  - 规格组选项。
  - 采集字段主/备用 selector 命中元素。
  - 来源标记为 `dynamic-scan`，并按页面 URL、CSS Selector、XPath 去重。

后端任务：

- [x] 保持兼容现有 `dynamicCapture` JSON。
- [x] 当前已支持固定等待和文本变化等待。
- [x] 增强等待策略：
  - 固定等待。
  - 文本变化。
  - 属性变化。
  - URL 参数变化。
  - selector 出现/消失。
- [x] 对不可选规格组合返回 `disabled: true`，不让流程中断。

测试任务：

- [x] 单测：动态采集表达式包含高级等待模式和配置字段。
- [x] 单测：动态采集表达式包含不可选组合 `disabled` 标记逻辑。
- [x] 单测：多个规格组生成笛卡尔积。
- [x] 单测：禁用选项被跳过或标记。
- [x] 单测：字段缺失时按必填策略处理。
- [x] 日志摘要显示 `missingRequiredFields` / `__missingFields` 中的必填缺失字段。

验收：

- 用户能通过表单配置颜色 x 尺寸 x 价格。
- 输出 `__lastSkus` 和 `__detailResults`。

### 16.4 P1：滚动与控制流联动策略

目标：让 `element-scroll` 在没有控制流时可以持续滚动，在有控制流时受控制流控制。

当前状态：前端配置项和 Runner 基础能力已落地，`single/continuous/controlled` 三种策略已经可配置；持续滚动支持保护超时、空转停止次数、最大滚动步数和停止原因输出；滚动后可联动 `get-text` 追加内容，也可联动 `event-click collect-targets` 追加点击对象池并输出对象池增量统计。真实 Taobao 长列表场景仍需要继续验收，尤其是滚动后对象池是否持续补充。

后端任务：

- [x] `element-scroll` 增加滚动策略：
  - `single`：滚动一次。
  - `continuous`：持续滚动直到超时、到底、外部停止。
  - `controlled`：由 `repeat-task/while/loop-*` 控制次数。
- [x] 兼容旧配置：旧的 `continuousScroll: true` 自动归一为 `scrollStrategy: continuous`。
- [x] 无控制流连接且为持续滚动时，可由 Runner 自己持续滚动，不依赖外层重复任务。
- [x] 当后续节点是 `get-text` 时，滚动一次就追加采集一次内容。
- [x] 当后续节点是 `event-click collect-targets` 时，滚动一次就追加采集一次点击对象。
- [x] 联动点击对象池输出 `linkedClickTargets`、对象池总数、新增数、重复数、状态统计和 `variable:__clickTargetPools`。
- [x] 被滚动节点吸收执行的后续 `event-click collect-targets` 会被 Runner 跳过，避免重复执行。
- [x] 增加停止条件：
  - 滚动距离没有变化。
  - 列表数量没有增长。
  - 超过最大空转次数。
  - 达到最大滚动步数。
  - 达到保护超时。
- [x] 输出停止原因：
  - `timeout`
  - `stable-boundary`
  - `max-steps`
- [x] 增加滚动策略和停止条件的单元测试。
- [x] 增加滚动后联动点击对象池采集的单元测试。

前端任务：

- [x] 滚动元素配置中把“单次滚动、持续滚动、受控制流控制”说明清楚。
- [x] 增加“保护超时毫秒”配置。
- [x] 增加“空转停止次数”配置，`0` 表示不因空转停止。
- [x] 增加“最大滚动步数”配置，`0` 表示不限制步数。
- [x] 持续滚动配置只在持续滚动或旧版 `continuousScroll` 配置存在时显示。
- [x] 日志面板中把 `stopReason` 翻译成用户可读的中文停止原因。
- [x] 日志运行摘要显示滚动策略、停止原因、限制参数、联动列表/内容采集和点击对象池增量统计。

验收：

- [ ] 淘宝列表滚动时，`__table` 能持续增长。
- [ ] 淘宝列表滚动时，`__clickTargetPools` 能持续增长。
- [ ] 没有控制流时持续滚动不会只执行两次后意外停止，除非触发明确停止条件。
- [ ] 有控制流时，`repeat-task/while/loop-*` 能控制滚动节点的执行次数，滚动节点自身不抢占外层循环。

### 16.5 P1：存储与日志观测增强

目标：调试复杂采集流程时，用户能看懂当前执行到哪里。

存储页任务：

- [x] 增加点击对象池卡片。
- [x] 增加详情结果卡片。
- [x] 增加 SKU 结果卡片。
- [x] 卡片点击后显示对应数据，再次点击取消选中并显示全部。
- [x] 卡片提供清空当前类数据和清空全部。
- [x] 存储版本支持按来源、时间按条件清理。
- [x] 存储版本“清空版本”彻底删除当前工作流全部存储版本，不受保留数量限制。

日志页任务：

- [x] 清空日志：彻底删除当前工作流全部运行日志和步骤日志。
- [x] 按条件删除：复用状态、时间、搜索关键词。
- [x] 步骤日志增加运行摘要，显示滚动策略、次数、停止原因、限制参数。
- [x] 步骤日志运行摘要显示联动列表/内容采集数量和点击对象池总数、新增数、重复数。
- [x] 日志 JSON/CSV/纯文本导出增加 `summary` / 摘要字段。
- [x] 详情循环日志聚合摘要显示当前对象 index/count。
- [x] 详情循环日志聚合摘要显示当前 itemId/detailUrl。
- [x] 详情循环日志聚合摘要显示 SKU 组合数量、禁用数量、字段和组合示例。
- [x] 详情循环日志聚合摘要显示当前分支 true/false。
- [x] 详情循环日志聚合摘要显示错误原因、尝试次数、跳过数量和失败策略。

验收：

- 用户能从日志定位某个商品或某个规格组合失败。
- 用户能从存储页直接查看对象池、详情结果、SKU 结果。

### 16.6 P1：导出预览增强

目标：导出前能确认最终数据结构。

当前状态：基础导出预览已完成，JSON/CSV/纯文本都能在 Designer 导出节点中打开预览；字段映射、字段禁用、字段顺序会同时影响预览和真实导出；纯文本支持按模板逐行输出，详情结果会按 SKU 展开后渲染。

前端任务：

- [x] `export-data` 增加预览弹窗。
- [x] JSON 预览显示父子结构。
- [x] CSV 预览显示表格。
- [x] 纯文本预览显示当前 payload 的文本化结果。
- [x] 字段映射支持：
  - 原字段。
  - 导出字段名。
  - 是否导出。
- [x] 字段顺序支持：
  - 字段顺序。
- [x] 字段顺序可拖拽、上移、下移、删除。
- [x] 字段顺序可从字段映射建议中快速添加。
- [x] SKU 展开策略：
  - JSON 保留 `skus`。
  - CSV 展开 SKU。
- [x] 纯文本按模板输出。

后端任务：

- [x] 保持 `previewOnly` 不写文件。
- [x] 返回 preview headers/rows/items。
- [x] 字段映射支持数组配置，并识别 `enabled/export/include/disabled/exclude`。
- [x] 禁用字段会从 JSON/CSV 递归排除。
- [x] 字段顺序影响 CSV 表头排序。
- [x] 支持导出字段模板：
  - `textTemplate/plainTextTemplate/exportTemplate/template` 可配置纯文本模板。
  - 支持 `{{字段名}}`、`{{skus.0.price}}`、`{{item.detailUrl}}`、`{{rowNumber}}`、`{{total}}` 等路径占位。
  - `rowSeparator` 支持 `\n`、`\r`、`\t` 转义。
  - 商品详情结果会按 CSV 同样的父级 + SKU 扁平行规则渲染。

测试任务：

- [x] 单测：`detail-results` JSON 保留 `skus`。
- [x] 单测：`detail-results` CSV 展开为一行一个 SKU。
- [x] 单测：字段重命名影响 CSV 表头。
- [x] 单测：字段顺序影响 CSV 表头排序。
- [x] 单测：禁用字段不会出现在真实导出中。
- [x] 单测：纯文本模板可使用字段映射后的中文字段，并按 SKU 展开逐行输出。

验收：

- [x] 用户能在不生成文件的情况下看到前 5/10/20 行预览。
- [x] 字段改名、字段禁用和字段顺序能影响预览和最终导出。
- [x] 纯文本模板输出可由用户配置。

### 16.7 P2：电商采集向导

目标：把复杂节点组合封装成低门槛向导。

当前状态：电商列表到详情采集结构化向导已完成。工作流目录“模板”按钮已升级为模板库入口；用户可从模板库进入四步向导，在向导里配置列表页、滚动、列表字段、详情字段、SKU 规格价格和导出格式，也可使用元素选择器最近拾取结果回填 selector，或直接从字段旁启动拾取并自动回填 selector，最后生成完整画布骨架。如果当前画布已有节点，会先确认是否覆盖。模板库已提供当前工作流电商采集自检，帮助真实运行前确认对象池循环、详情回源、SKU 动态采集和导出链路。真实页面回填联动和真实 Taobao 闭环验证仍待继续执行。

已完成结构化向导：

- [x] 工作流目录增加电商采集向导入口。
- [x] 向导支持四步配置：列表页、列表字段、详情与规格、导出预览。
- [x] 用户可在向导中填写列表页匹配、对象池 ID、滚动次数、滚动增量、滚动等待。
- [x] 用户可在向导中填写列表项、详情点击目标、列表商品名、列表价格、销量 selector。
- [x] 用户可在向导中填写详情店铺名、详情商品名、基础价格、分类 selector。
- [x] 用户可在向导中填写颜色分类、尺寸、不可选规格、规格价格、库存 selector。
- [x] 用户可在向导中选择导出文件名和导出格式，并预览将生成的节点数量、连线数量和节点列表。
- [x] 向导可读取元素选择器当前结果或拾取历史，支持“使用最近拾取”回填 selector。
- [x] 向导可跳转到元素选择器页面继续拾取，并保留当前向导配置。
- [x] 向导字段旁支持“拾取并回填”，可自动切到元素选择器、连接实例、启动拾取，并在拾取完成后回到向导写入对应字段。
- [x] 生成前检测当前画布是否已有内容，并提示覆盖确认。
- [x] 生成后不自动保存，允许用户先检查和编辑每个节点。
- [x] 生成后默认选中“采集列表字段”节点，方便从元素选择器回填列表 selector。
- [x] 向导生成节点链：
  - `switch-tab`：切换到列表页。
  - `repeat-task`：控制滚动补充次数。
  - `element-scroll`：页面滚动补充，默认受控制流控制。
  - `get-text`：采集列表字段。
  - `event-click collect-targets`：补充详情点击对象池。
  - `event-click loop-targets`：循环点击详情对象池。
  - `switch-tab last-detail-target`：切换到详情页。
  - `get-text detail-fields`：采集详情字段。
  - `get-text dynamic`：采集颜色/尺寸/价格/库存等规格联动数据。
  - `insert-data/detailMerge`：以 `replace-last` 合并详情结果，避免重复追加。
  - `close-tab last-detail-target`：关闭详情页并回到来源列表。
  - `export-data detail-results`：导出商品详情结果。
- [x] 模板保留关键真/假分支：
  - `repeat-task` 真分支进入滚动补充，假分支进入详情对象循环。
  - `event-click loop-targets` 真分支处理当前详情，假分支进入导出。

向导步骤：

1. 选择列表页实例。
2. 拾取列表项范围。
3. 拾取标题、价格、销量、详情链接。
4. 配置滚动补充策略。
5. 拾取详情页店铺名、商品名、基础价格。
6. 拾取颜色/尺寸规格组。
7. 拾取价格和库存字段。
8. 预览对象池和 SKU 结果。
9. 生成工作流。

生成的节点：

- `switch-tab`
- `repeat-task`
- `element-scroll`
- `get-text`
- `event-click collect-targets`
- `event-click loop-targets`
- `switch-tab last-detail-target`
- `get-text detail-fields`
- `get-text dynamic`
- `insert-data/detailMerge`
- `close-tab last-detail-target`
- `export-data detail-results`

验收：

- [x] 用户可以通过结构化向导生成可编辑工作流骨架。
- [x] 生成后仍可在画布中手动编辑每个节点。
- [x] 用户通过向导配置列表、详情、SKU 和导出，不需要手动编辑 JSON。
- [x] 用户可以用元素选择器最近拾取结果回填向导字段。
- [x] 用户可以在向导字段旁直接启动元素选择器拾取并自动回填。
- [x] 用户可以在真实运行前通过模板库查看当前工作流电商采集结构自检结果。
- [ ] 真实 Taobao 页面中通过向导回填 selector 后能跑通列表到详情采集。

### 16.8 P2：模板和后续 AI 预留

目标：先沉淀机器可读的节点 schema，后续再接 AI 对话生成。

当前状态：Designer 已接入 RPA 模板库首版，工作流目录“模板”按钮会打开模板库；电商列表到详情采集继续进入结构化向导，通用列表采集、SKU 规格价格采集、表格导出三个模板可直接生成可编辑画布骨架。模板库已支持导出机器可读节点 schema JSON，覆盖全部 Block Library 节点、字段、默认值、可见条件、Runner handler、输出端口、运行时状态键和模板定义。AI 对话生成仍未接入。

任务：

- [x] 为每个 RPA 节点补充结构化 schema：
  - 字段名。
  - 类型。
  - 默认值。
  - 是否必填。
  - 可见条件。
  - Runner 语义。
- 为典型场景保存模板：
  - [x] 通用列表采集：已作为模板库直接生成骨架落地。
  - [x] 电商列表到详情采集：已作为 Designer 内置结构化向导和模板骨架落地。
  - [x] SKU 规格价格采集：已作为模板库直接生成骨架落地。
  - [x] 表格导出：已作为模板库直接生成骨架落地。
- AI 后续只基于 schema 和模板生成节点，不直接生成不可控脚本。

验收：

- [x] 不接 AI 的情况下，电商列表到详情向导已经能被 Designer 生成工作流骨架。
- [x] 模板库支持多模板选择和复用，首版包含电商列表到详情采集、通用列表采集、SKU 规格价格采集、表格导出。
- [x] 节点 schema 完整覆盖字段、默认值、可见条件和 Runner 语义，并可从模板库导出 JSON。
- 后续接 AI 时可复用同一套 schema。

### 16.9 P1：画布无限扩展与列表项等待增强

目标：解决真实运行中暴露出的两个基础问题：画布横向移动时节点被固定画布边界卡住，以及淘宝等动态列表页上列表项尚未渲染完成就立即报错 `未找到列表项`。

当前状态：已完成代码落地，等待用户发布版本后在真实 Taobao/中国内环境验收。

已完成：

- [x] 画布尺寸从固定 `1320x900` 改为按节点、连线预览和框选范围向左右/下方动态扩展。
- [x] 节点拖动不再被固定 `canvasWidth - nodeWidth` 限制，节点可向左或向右持续扩展画布。
- [x] 画布高度也会根据节点位置动态扩展，避免纵向拖动到边界后被卡住。
- [x] 迷你地图改为使用动态画布尺寸缩放，节点不会再显示为挤在最左或最右。
- [x] 浏览操作录制追加节点时不再按固定画布宽度折返，录制节点会沿横向继续追加。
- [x] `event-click collect-targets` 增加“等待列表项出现 / 等待超时毫秒”配置项。
- [x] `event-click collect-targets` Runner 在采集点击对象池前会先等待列表项 selector 出现。
- [x] `get-text` 列表采集 Runner 在执行列表采集前会先等待列表项 selector 出现。
- [x] 列表项等待对旧工作流默认生效：旧 JSON 即使没有开启等待，也会在列表类节点上按超时窗口等待，避免立即失败。
- [x] 通用等待 helper 遇到空 selector 会直接跳过，避免新建空节点默认等待时报空 selector 超时。
- [x] 电商采集向导生成的“采集列表字段”和“补充详情对象池”默认开启等待，超时时间为 15000ms。
- [x] 通用列表采集模板默认开启列表项等待，超时时间为 15000ms。

验收：

- [ ] 在 Designer 画布中向左或向右拖动节点，画布应持续扩展，迷你地图应按新范围显示节点位置。
- [ ] 新建/录制多个节点后，节点不应被固定画布宽度折返卡在边缘。
- [ ] 使用 Taobao 列表页运行“滚动元素 -> 获取内容 -> 点击元素 collect-targets”链路时，动态渲染慢的情况下应先等待列表项，而不是立刻出现 `未找到列表项`。
- [ ] 当 selector 确实错误或页面无列表项时，日志应显示等待超时类错误，便于定位 selector 或页面渲染问题。

### 16.10 P1：点击元素专属元素选择器适配

目标：点击元素节点不再直接套用“获取内容”的列表采集 UI。元素选择器在选中 `event-click` 节点时，应提供点击元素自己的单个拾取、列表项拾取和列表内点击目标拾取。

当前状态：已完成前端 Designer 适配，等待用户发布后在真实列表页验收。

已完成：

- [x] 选中 `event-click` 点击元素节点时，元素选择器显示“点击元素拾取配置”专属面板。
- [x] 点击元素专属面板提供三类配置：
  - 单个点击元素：写入 `selector + findBy`，并切换为 `clickMode=single`。
  - 列表项范围：写入 `itemSelector + itemFindBy`，并切换为 `clickMode=collect-targets`。
  - 列表内点击目标：写入 `targetSelector + targetFindBy`，并切换为 `clickMode=collect-targets`。
- [x] 点击元素的“识别列表项”不再重置或复用获取内容的 `listCapture` 草稿。
- [x] 点击元素的“识别点击目标”优先使用当前点击元素节点上的 `itemSelector`，不会拿之前获取内容节点残留的列表 selector。
- [x] `list-root` 结果在点击元素模式下会直接回填到 `itemSelector`。
- [x] `list-field` 结果在点击元素模式下会直接回填到 `targetSelector`，优先使用列表范围内的相对 selector。
- [x] 普通“回填到当前节点”下拉对点击元素增加三个明确目标：单个点击选择器、列表项选择器、列表点击目标选择器。
- [x] 选中点击元素时隐藏右侧“列表拾取管理”，避免和获取内容的列表采集管理混淆。
- [x] 对非标准 `a/button/role=button` 的点击目标给出提醒，允许回填但提示需要试运行确认。

验收：

- [ ] 选择点击元素节点后，元素选择器不再展示“列表采集到存储”的获取内容配置面板。
- [ ] 点击“识别列表项”后，实例浏览器中点击一条列表项，Designer 应直接写入点击元素节点的 `itemSelector`。
- [ ] 点击“识别点击目标”后，实例浏览器中点击列表内链接/按钮，Designer 应直接写入点击元素节点的 `targetSelector`。
- [ ] 对列表点击对象运行 `event-click collect-targets` 时，应能采集点击对象池，而不是生成获取内容字段采集配置。
