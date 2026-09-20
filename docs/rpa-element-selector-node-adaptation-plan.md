# RPA 元素选择器与节点适配计划

更新时间：2026-09-20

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
- `selectorAdapterInsightForNode(node, result, targets)`：根据当前节点和拾取结果生成推荐写入目标、可用动作和风险提示。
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

## 验收门禁（Codex 自验）

后续开发严格按“单功能开发 -> 构建/测试 -> Codex 自验 -> 文档更新 -> 下一个功能”的顺序推进。

规则：

1. 每次只推进一个元素选择器适配功能或一个明确缺陷修复。
2. 功能完成后必须执行 Codex 自验，不能跳过验收直接进入下一个适配功能。
3. 自验通过后，必须把该项写入“已验收记录”，并开始下一个功能。
4. 自验未通过时，只修当前功能，不扩展新功能。
5. 文档中的节点状态必须随自验结果更新，不能只按代码完成情况更新。

## 当前待验收项

| 项目 | 关联节点 | 状态 | 已完成内容 | 验收要点 | 验收通过后动作 |
| --- | --- | --- | --- | --- | --- |
| 失败或停止后按节点重新运行 | 普通工作台运行 / 单节点运行 / 从当前节点运行 / 嵌套工作流 | 自动化回归通过，待更新应用验收 | 预检按可达范围校验绑定结构及原生 selector/findBy 一致性，DOM 匹配交由运行器逐节点定位；AI 修复续跑仍实时校验页面绑定，完整工作流和绑定继续冻结。 | 节点失败或手动停止后，从不同节点重新运行，不应要求所有下游元素在当前页面同时存在；真实缺失元素应在执行节点报定位或等待失败；配置不一致及 AI 修复页面失效仍应拒绝。 | 记录更新后应用的验收结果。 |

## 已验收记录

2026-09-20 自动化回归：复现节点失败、手动停止后分别从三个不同节点重跑时的 `selector bindings are stale or ambiguous`（六种场景修复前均失败）。此前只过滤上游与断开节点，仍会将所有可达下游绑定与停止时的页面匹配，提前拦截需要跳转、弹窗或等待的节点。普通工作台运行现只预检绑定配置，使用 `deferred` 明确记录待运行时定位，不再采集当前 DOM 或宣称已匹配元素；根流程和嵌套依赖一致。保留绑定版本、selector/findBy 一致性、执行快照、目标身份和许可完整性校验；Assistant 与 AI 修复默认保持实时页面校验。新增覆盖真实取消入口、失败后换节点、预检/许可/模拟 Runner、嵌套工作流执行、运行时缺失元素日志、损坏绑定及默认实时校验。`go test ./backend/...` 全部通过；真实页面待重新编译并启动应用后验收。

2026-09-18 自动化回归：`app_rpa_authorization.go` 的根工作流与嵌套依赖预检均按冻结快照中的可达范围过滤，忽略未执行的上游、断开和禁用节点。复现并修复邮箱接收验证码前误报 `selector bindings are stale or ambiguous`；覆盖预检、许可签发、模拟 Runner 启动、仍可达的失效绑定、子工作流范围，以及 GitHub launch code 邮件正文的 8 位验证码提取。授权及 grounding 包回归通过。完整工作流、执行哈希、页面目标一致性与修复断点校验保留；真实页面需更新应用后验收。

| 日期 | 项目 | 关联节点 | 验收结论 | 备注 |
| --- | --- | --- | --- | --- |
| 2026-09-18 | 手动编辑选择器绑定清理与表单列表回填修复 | 点击元素 / 表单 / 元素选择器 | 自动回归与前端构建通过，待新版真实页面验证 | 手动修改 selector/findBy 时按目录声明清理对应旧绑定、坐标和回退候选，保留 frame/shadow 查询范围；覆盖嵌套表单字段及删除行。列表结果由后端读取一次后清空，前端空轮询现保留已识别结果及根选择器令牌；停止拾取同步清空控件列表。基于用户 HTML 确认提交按钮唯一匹配，新增回归验证多次轮询后仍可回填勾选的 3/5 个控件。相关 30 项测试、`npm run build` 通过。 |
| 2026-09-01 | AI 元素拾取回填语义匹配修复 | 元素选择器 / 点击元素 / 获取内容 / 列表采集 | 自验通过，等待真实页面回归 | 手动拾取结果与语义采集器统一使用推断 role 和可访问名称，避免 `aria-label` 按钮等合法元素低于 0.85 匹配阈值；一次性 user-pick token 和阈值保持不变。新增精确回归测试，并通过全仓 Go 测试、竞态检查、前端 230 项测试及打包态冒烟验证。 |
| 2026-07-02 | 节点与元素选择器互动建议层 | 元素选择器 / 通用回填入口 / 点击元素 / 获取内容 / 动态采集 / 属性值 / 表单 / 滚动 / 条件 / 循环 / 链接 / iframe / 上传 / 资源 / 按键 / 截图 | 自验通过 | 在通用回填面板新增“节点适配建议”，会基于当前选中节点、拾取结果、列表模式、可点击代理、表单元信息、滚动元信息、链接/资源/iframe/上传候选、稳定性、frame/shadow 路径等生成推荐写入目标、可执行动作和风险提示；写入字段会跟随推荐目标自动切换，但用户仍可手动改选；适合淘宝/电商场景中减少把商品卡片、详情链接、价格区域、规格按钮、滚动容器误回填到错误字段。已通过 `npm run build`。 |
| 2026-07-02 | Designer 长流程日志膨胀与无响应修复 | Designer Runner / 运行日志 / 获取内容 `get-text captureMode=dynamic` | 自验通过，等待用户发布新版后真实回归 | 基于最新运行 `designer-run-1782961741180-asyt5t` 复盘：流程跑满 10 分钟后取消，`result_json` 达到 543MB，Trace-Browser 进程内存约 12GB，导致界面无响应；根因是每个步骤日志都重复写入约 4.85MB 的 `input.variables`，并在动态采集/插入节点输出完整 `variable:__table/__detailResults/__clickTargetPools`，同时 `get-text dynamic` 多个商品仍消耗 33-56 秒。已改为步骤日志摘要化：`variables`、`variable:*`、`rows/skus/clickTargets/table/detailResults` 只保存 count、key、少量 sample，完整数据继续写入 Designer Storage；`result_json` 顶层 variables 也改为摘要，避免最终事件再次推送大对象；详情循环内的动态 SKU 默认启用长流程预算保护，单商品动态采集默认约 18 秒运行预算、22 秒命令上限，并加快连续无变化组合的等待。已通过 `go test ./backend/...`、`npm run build`、`git diff --check`。 |
| 2026-07-02 | 真实淘宝详情循环长流程稳定性增强 | 点击元素 `event-click loop-targets` / 切换标签页 `switch-tab` / 获取内容 `get-text detail-fields/dynamic` / CDP Runner | 自验通过，等待用户发布新版后真实回归 | 基于最新真实淘宝运行 `designer-run-1782958345663-df16u7` 复盘：对象池已能收集 100 个详情目标，颜色/尺码/价格已能进入 SKU 行，但详情循环每个对象因先等新标签 target 再等页面 complete 接近 30 秒，详情字段可选项会等待 15 秒，动态 SKU 在价格不变化时每个组合等待 3 秒，最终 120 秒运行上限下只完成 3/100 个对象且未到导出。已改为对象池存在详情 URL 时 `loop-targets` 默认直接新开 URL，不再依赖滚动后旧元素坐标点击；新标签 target 等待与详情页可用等待拆分并默认短等，`switch-tab last-detail-target` 只等页面 interactive 后交给字段节点精确等待；详情字段非必填项默认短等待，避免“分类”等缺失字段拖满超时；动态规格新增连续超时后的自适应变化等待和组合内短等待；`Execution context was destroyed` 等瞬时导航错误会刷新 target 后重试一次；长详情循环默认运行超时提升到 10 分钟，旧 120 秒默认长流程会自动扩展。已通过 `go test ./backend/...`、`npm run build`、`git diff --check`。 |
| 2026-07-02 | 真实淘宝 SKU 尺码/价格与详情循环修复 | 获取内容 `get-text captureMode=dynamic` / 点击元素 `event-click loop-targets` / 导出数据 `export-data` / 元素选择器 | 自验通过，等待用户发布新版后真实回归 | 基于最新真实淘宝运行 `designer-run-1782949528235-06pfpy` 复盘：动态规格把“尺寸”误套到颜色组，导致尺码缺失且出现 `尺寸=颜色/颜色选项`；详情页关闭后循环点击继续使用已关闭详情 target，后续对象池全部 `websocket: bad handshake` 跳过；导出内容已生成但浏览器默认下载因 stale target 失败。已将动态规格预览和真实运行接入同一套 SKU 分组辅助逻辑：去掉 `skuValueWrap/valueWrap` 等内层容器作为组根，按“颜色/颜色分类”和“尺寸/尺码/规格/size”同义词匹配外层规格容器，过滤 label/title 节点，点击 `valueItem/button/a/role=button` 等真实可点击容器；价格字段后处理会把“平台加补后￥36.45优惠前￥42.6”清洗为当前价并保留 `__raw价格`；普通 `captureMode=text` 不再被默认空 `dynamicCapture` 误判为动态采集；元素选择器新增“新增颜色分类规格组”“新增尺码/尺寸规格组”写入入口，普通新增会按拾取文本推断组名和值属性；`loop-targets` 每轮优先恢复来源列表 target，避免关闭详情页后继续操作 stale target；`export-data` 浏览器默认下载失败时回退写入工作流下载目录并记录 warning。已通过 `go test ./backend/...`、`npm run build`、`git diff --check`。 |
| 2026-07-02 | 真实淘宝动态 SKU 防卡死保护 | 获取内容 `get-text captureMode=dynamic` / CDP Runner | 自验通过，待用户发布新版后真实回归 | 基于最新清空后的运行日志 `designer-run-1782946913464-igp9d6` 复盘：列表滚动与点击对象池补充已正常，池内 93 个详情对象，详情循环完成 2 个后卡在“采集规格价格”动态节点 360 秒并触发 CDP read timeout；已新增动态采集默认超时上限、运行预算返回部分结果、登录/验证/风控跳转页跳过诊断、无 `groupSelector` 时按淘宝/天猫 SKU 区块自动推断颜色/尺码分组、排除“颜色/尺码/近期热销”等非选项标签；CDP pooled WebSocket 遇到 read timeout 不再重试同一个 `Runtime.evaluate`，避免长脚本重复执行；`go test ./backend`、动态采集定向测试、`git diff --check` 均通过。 |
| 2026-07-02 | 扫描结果写入元素选择器候选历史 | 获取内容 `get-text captureMode=dynamic` / 元素选择器 | 自验通过 | 动态采集“页面实测命中”面板新增“写入历史”按钮；扫描当前实例成功后，可把规格组选项实测元素、字段实测命中元素转换为标准元素选择器候选历史，写入 `elementSelector.history`，来源标记为 `dynamic-scan`，并按页面 URL、CSS Selector、XPath 去重，最多追加 20 条；适合淘宝/电商详情页配置颜色、尺寸、价格等 selector 时，把真实页面扫描结果沉淀为后续节点可复用的候选元素；`npm run build`、`go test ./backend/...`、静态关键字检查均通过。 |
| 2026-07-02 | 规格组选项配置变更自动重扫 | 获取内容 `get-text captureMode=dynamic` | 自验通过 | 动态采集“规格组合预览”卡片新增“自动重扫”开关；在已有扫描结果且开启自动重扫后，规格组 selector、禁用判断、字段 selector/备用 selector、变化检测 selector 或运行实例变化会触发 900ms 防抖重扫当前实例页面；自动重扫不弹成功提示，失败会把错误显示到“页面实测命中”面板，避免编辑 selector 时被打扰；签名只包含真实影响页面扫描的配置，不会因 `previewOptions/previewOptionCount` 等纯预览字段变化反复重扫；`npm run build`、`go test ./backend/...`、静态关键字检查均通过。 |
| 2026-07-02 | 价格来源实测命中写入备用 selector | 获取内容 `get-text captureMode=dynamic` | 自验通过 | 动态采集“页面实测命中”的每个字段行新增“写入备用”按钮；扫描当前实例成功后，可从该字段实测命中的元素样例 CSS Selector 中提取最多 5 个未重复 selector，追加写入对应采集字段的 `fallbackSelector`，不会覆盖主 selector 或已有备用 selector；若字段当前查找方式不是 CSS，会提示用户而不自动混用 XPath/CSS；适合淘宝/电商详情页价格 DOM 多套结构下，把实测命中的价格来源快速沉淀为备用选择器；`npm run build`、`go test ./backend/...`、静态关键字检查均通过。 |
| 2026-07-02 | 实测规格选项一键应用到运行前预览 | 获取内容 `get-text captureMode=dynamic` | 自验通过 | 动态采集“规格组合预览”卡片新增“应用实测选项”按钮；在扫描当前实例成功后，可把每个实测规格组的 `usableCount` 和 `sampleValues` 按组顺序回写到 `previewOptionCount/previewOptions`，用于更新运行前组合数量和组合样例；该动作只影响预览配置，不改真实执行 selector、不点击页面，适合淘宝颜色/尺寸扫出后快速生成组合预估；`npm run build` 和静态关键字检查均通过。 |
| 2026-07-02 | 动态采集当前实例 selector 实测预览 | 获取内容 `get-text captureMode=dynamic` | 自验通过 | 动态采集编辑器新增“扫描当前实例”能力：会使用工作流当前运行实例/默认实例的真实页面做只读 DOM 扫描，不点击规格、不改变页面状态；后端新增 `trace.rpa.DesignerDynamicCapturePreview` IPC，复用运行器 DOM helper 和字段采集 helper，返回规格组选项命中数、可用选项数、样例值、采集字段主 selector 与备用 selector 命中数、样例值、变化检测 selector 命中状态、页面 URL/标题和 warning；前端在“规格组合预览”卡片中展示“页面实测命中”，便于淘宝/电商详情页配置颜色、尺寸、价格、库存 selector 时提前发现 0 命中、必填字段缺失和等待变化 selector 错误；`go test ./backend/...`、`npm run build`、静态关键字检查均通过。 |
| 2026-07-02 | 动态规格运行前组合预览 | 获取内容 `get-text captureMode=dynamic` | 自验通过 | 动态采集编辑器新增“规格组合预览”面板，支持按规格组的“预览选项值”或“预估选项数”计算运行前组合数量、有效执行组合数和最大组合数截断提示；展示组合样例，帮助配置淘宝颜色/尺寸等 SKU 组合；新增价格来源优先级预览，按价格字段展示主 selector、备用 selector 顺序、必填状态和字段来源；规格组新增 `previewOptionCount/previewOptions` 配置，仅用于运行前预览，不影响真实页面采集；`npm run build`、`go test ./backend/...`、静态字段检查均通过。 |
| 2026-07-02 | 真实鼠标事件点击增强 | 点击元素 `event-click` / 获取内容 `get-text captureMode=dynamic` | 自验通过 | 后端 DOM helper 新增 `rpaDesignerRealisticClick`，点击前会发送 pointer/mouse over、move、down、up 事件并聚焦元素，再执行 native click，失败时回退 dispatch click；单元素点击输出 `clickMethod/clickPoint`，动态规格 action 输出 `click.method/click.point`，用于排查淘宝/天猫等 React/Vue 事件代理页面中规格点击未触发价格联动的问题；新增静态单元测试确保单点击表达式和动态规格表达式都接入真实点击路径；`go test ./backend/...` 和静态字段检查通过。 |
| 2026-07-02 | 动态规格变化确认与价格来源诊断 | 获取内容 `get-text captureMode=dynamic` | 自验通过 | 动态 SKU 采集运行后会按组合写入 `__changeConfirmed/__changeWarning/__changeTimedOut/__changeBeforeValue/__changeAfterValue`，用于判断颜色/尺寸点击后价格或库存区域是否真的变化；价格字段会写入 `__priceSourceField/__priceSourceSelector/__priceSourceFallbackUsed/__priceSourceFallbackIndex/__priceSourceTargetCount`，可定位价格来自主 selector 还是备用 selector；输出新增 `dynamicDiagnostics` 汇总变化确认、未确认、超时、字段备用和价格备用次数；日志摘要新增“联动诊断”；电商详情/SKU 模板默认开启 `requireChangeConfirmation`，普通新节点默认关闭以兼容旧流程；新增单元测试覆盖动态诊断；`go test ./backend/...`、`npm run build`、静态字段检查均通过。 |
| 2026-07-02 | 详情结果列表字段别名保留与 CSV 展开 | 获取内容 `get-text detail-fields/dynamic` / 插入数据 `insert-data` 合并 | 自验通过 | 详情结果构建、动态 SKU 行合并和导出规范化统一应用点击对象别名：列表标题写入 `listTitle`，列表价格写入 `listPrice`，销量写入 `listSales`，店铺写入 `listShop`，列表行号写入 `sourceRowIndex`，详情链接写入 `detailUrl`；CSV 展开 SKU 时保留父级 `listPrice`，不会被 SKU 的 `价格` 覆盖；新增单元测试覆盖详情结果规范化和 CSV 展开；`go test ./backend/...`、`npm run build`、静态字段检查均通过。 |
| 2026-07-02 | 列表采集占位 selector 兜底 | 获取内容 `get-text` 列表采集 | 自验通过 | 针对旧模板和淘宝场景中的 `.rpa-list-item` 占位列表项，后端等待阶段不再死等占位 selector，会优先等待列表字段 selector；运行阶段遇到占位或空列表项时，会用电商商品卡片候选 selector、字段 selector 中的详情链接反推商品卡片，并在输出中返回 `requestedItemSelector/itemSelectorMode`，区分 `configured/ecommerce-fallback/field-inferred/not-found`；电商列表到详情模板默认列表项已改为淘宝/通用电商候选范围，不再默认只有 `.rpa-list-item`；新增单元测试覆盖占位等待兜底；`go test ./backend/...`、`npm run build`、静态字段检查均通过。 |
| 2026-07-02 | 点击对象池恢复与空采集策略 | 点击元素 `event-click collect-targets` | 自验通过 | 针对淘宝列表滚动后“补充详情对象池”失败为“未找到列表项”的场景，采集点击对象失败或无对象时会先从上游 `get-text` 的 `rows/captures/linkedGetContent`、`__table` 和用户变量数组中恢复带 `详情链接/商品链接/链接/url/href` 的点击对象，并补齐 `itemId/skuId/normalizedUrl/title/price/sales`；新增 `recoverTargetsFromContext` 和 `emptyTargetStrategy`，默认允许空采集继续并在日志输出 `warning/empty/recoverySource`，避免把“本轮无新增对象”和“节点崩溃”混在一起；直接执行和滚动联动 snapshot 路径均接入；新增单元测试覆盖恢复和空对象策略；`go test ./backend/...`、`npm run build`、静态字段检查均通过。 |
| 2026-07-02 | 动态规格不可选/缺货识别增强 | 获取内容 `get-text captureMode=dynamic` | 自验通过 | 规格选项不可选判断已从单一 selector 扩展为多信号识别：`disabledSelector`、原生 `disabled`、`aria-disabled`、`data-disabled/data-unavailable`、库存数量为 0、常见缺货 class、文本/正则和 `pointer-events:none`；运行输出会记录 `disabledReason/disabledSource/disabledTextPattern`，不可点击组合会带原因；动态采集编辑器新增“不可选文本/正则”，电商详情/SKU 模板默认覆盖“售罄/缺货/无货/不可选/sold out/out of stock/unavailable”；`go test ./backend/...`、`npm run build`、静态字段检查均通过。 |
| 2026-07-02 | 动态采集字段备用 selector 与来源诊断 | 获取内容 `get-text captureMode=dynamic` | 自验通过 | 采集字段支持主 selector、`fallbackSelector` 多行文本、`fallbackSelectors/alternativeSelectors` 数组按顺序尝试；运行日志字段 summary 会输出 `matchedSelector/matchedFindBy/fallbackUsed/fallbackIndex/targetCount`，用于判断价格、库存等字段来自主 selector 还是备用 selector；动态采集编辑器新增“备用选择器”；电商详情/SKU 模板的价格字段已预置价格备用 selector；`go test ./backend/...`、`npm run build`、静态字段检查均通过。 |
| 2026-07-02 | 详情字段逐字段等待与诊断 | 获取内容 `get-text captureMode=detail-fields` | 自验通过 | 详情字段采集支持节点级 `waitForDetailFields/detailFieldWaitTimeoutMs/failOnMissingRequired` 和字段级 `waitForSelector/waitTimeoutMs`；运行时逐字段等待异步渲染内容，输出每个字段的 `waitedMs/attempts/targetCount/timedOut/missing`，并汇总 `missingFields/timedOutFields`；必填字段缺失默认失败；电商详情采集模板已默认启用 15 秒字段等待；新增后端单元测试覆盖等待规则和命令超时；`go test ./backend/...`、`npm run build` 均通过。 |
| 2026-07-02 | 链接节点电商 URL 诊断与运行输出增强 | 链接 `link` / 点击元素 `event-click` | 自验通过 | 链接候选会补全相对/协议省略 URL，展示规范化 URL、目标域名、同域/同站跨子域/跨站关系和电商详情提示；未配置的新链接节点拾取电商详情链接时默认建议新标签页打开；单次点击/链接运行输出新增 `detailUrl/normalizedUrl/itemId/skuId/sourceUrl`，规范化保留淘宝、京东、1688、拼多多等商品参数；`go test ./backend/...`、`npm run build`、真实淘宝 CDP 只读验证均通过。 |
| 2026-07-02 | 点击元素可点击代理适配 | 点击元素 `event-click` | 自验通过 | 后端元素选择器新增 `listData.clickable`，返回当前元素及父级中的 `a/button/role=button/onclick/data-click/cursor:pointer` 等可点击候选；点击元素回填单个点击或列表点击目标时会优先使用推荐可点击代理，并在面板提示原因；`go test ./backend/...`、`npm run build`、真实淘宝 CDP 只读验证均通过。 |
| 2026-07-02 | 点击元素电商详情链接泛化适配 | 点击元素 `event-click` | 自验通过 | 已增强 `collect-targets`：旧占位 `.rpa-list-item` 不再阻塞运行，默认 `a[href]` 在淘宝/天猫/京东/1688/拼多多页面会自动收敛为商品详情链接；元素选择器支持直接拾取电商详情链接并写入可复用目标 selector；对象池支持从淘宝 `id`、拼多多 `goods_id`、京东路径 ID、1688 offer ID 提取 `itemId`；`go test ./backend/...`、`npm run build`、真实淘宝 CDP 只读采集验证均通过。 |
| 2026-06-30 | 点击元素拾取结果回填按钮置灰修复 | 点击元素 `event-click` | 自验通过 | 静态断言通过：三个回填按钮不再因 `result` 暂为空禁用，点击时会主动读取最近拾取结果；`npm run build --prefix frontend` 通过。 |
| 2026-06-30 | 属性值节点专属元素选择器适配 | 属性值 `attribute-value` | 自验通过 | 已新增属性值专属面板，支持属性多选、真实预览、`innerText/textContent/innerHTML/outerHTML`、完整元素/全部属性对象、下级标签候选；运行器支持 `elementValues`、下级选择和多属性数组；`npm run build --prefix frontend`、`go test ./backend/...`、静态断言均通过。 |
| 2026-06-30 | 表单节点专属元素选择器适配 | 表单 `forms` | 自验通过 | 已新增表单控件专属面板，支持识别 `input/select/textarea/checkbox/radio/contenteditable`、当前值、选项列表、可编辑状态；回填时主动读取最近拾取结果并写入 `selector/findBy/type/getValue/formPreview`；后端 selector 返回 `listData.form`，运行器兼容 `first-option/custom-position` 与 `first/position`；`npm run build --prefix frontend`、`go test ./backend/...`、静态断言均通过。 |
| 2026-06-30 | 滚动元素节点专属元素选择器适配 | 滚动元素 `element-scroll` | 自验通过 | 已新增滚动元素专属面板，支持“整个页面 / 当前拾取元素 / 最近可滚动父级”三种回填模式，显示 selected、nearestScrollable、page 的滚动能力与推荐目标；后端 selector 返回 `listData.scroll`；回填时可写入 `scrollTarget/selector/findBy/scrollStrategy/scrollPreview`；`npm run build --prefix frontend`、`go test ./backend/...`、静态断言均通过。 |
| 2026-06-30 | 元素存在节点专属元素选择器适配 | 元素存在 `element-exists` | 自验通过 | 已新增元素判断专属面板，支持存在、可见、文本匹配、属性匹配、数量大于等于五种模式，并展示真假分支语义；回填时写入 `selector/findBy/existsMode/elementExistsPreview`；后端 `selectorProbe` 支持按模式判断并输出 `conditionMode/count/text/visible`；`npm run build --prefix frontend`、`go test ./backend/...`、静态断言均通过。 |
| 2026-06-30 | 循环元素节点专属元素选择器适配 | 循环元素 `loop-elements` | 自验通过 | 已新增循环元素专属面板，支持列表范围识别、当前拾取作为循环列表、加载更多动作元素拾取、滚动/点击加载更多配置，并展示真分支为当前循环项、假分支为遍历结束；`list-root` 识别结果可自动写入循环元素 selector；`npm run build --prefix frontend`、`go test ./backend/...`、静态断言均通过。 |
| 2026-06-30 | 链接节点专属元素选择器适配 | 链接 `link` | 自验通过 | 已新增链接元素专属面板，支持当前链接与子级 `a[href]` 候选下钻、href/text 预览、新标签页打开配置；回填时写入 `selector/findBy/openInNewTab/linkPreview`；`npm run build --prefix frontend`、`go test ./backend/...`、静态断言均通过。 |
| 2026-06-30 | 触发器事件节点专属元素选择器适配 | 触发器事件 `trigger-event` | 自验通过 | 已新增触发器事件专属面板，可按拾取元素类型推荐 `click/input/change/mouseenter/keydown` 等事件，并写入 `selector/findBy/eventName/eventType/eventParams/triggerEventPreview`；面板提示 DOM Event 与真实点击节点的区别；`npm run build --prefix frontend`、`go test ./backend/...`、静态断言均通过。 |
| 2026-06-30 | 切换框架节点专属元素选择器适配 | 切换框架 `switch-to` | 自验通过 | 已新增 iframe/frame 专属面板，支持当前 iframe 拾取和 Frame 路径候选，展示 selector/src/frameUrl/层级预览；回填时写入 `windowType=iframe`、`selector/findBy/framePreview`；`npm run build --prefix frontend`、`go test ./backend/...`、静态断言均通过。 |
| 2026-06-30 | 上传文件节点专属元素选择器适配 | 上传文件 `upload-file` | 自验通过 | 已新增上传控件专属面板，支持 `input[type=file]` 校验、子级 file input 候选、accept/multiple/隐藏状态预览；回填时写入 `selector/findBy/waitForSelector/uploadPreview`；`npm run build --prefix frontend`、`go test ./backend/...`、静态断言均通过。 |
| 2026-06-30 | 悬停元素节点专属元素选择器适配 | 悬停元素 `hover-element` | 自验通过 | 已新增悬停元素专属面板，支持分别回填悬停目标和悬停后等待出现的元素；后端运行器支持 `waitAfterSelector/waitAfterFindBy/waitAfterTimeout/waitAfterRequired`；`npm run build --prefix frontend`、`go test ./backend/...`、静态断言均通过。 |
| 2026-06-30 | 保存资源节点专属元素选择器适配 | 保存资源 `save-assets` | 自验通过 | 已新增保存资源专属面板，支持图片、链接、视频、source、background-image 资源识别和子级资源候选下钻；回填时写入 `type=element`、`selector/findBy/resourcePreview`；`npm run build --prefix frontend`、`go test ./backend/...`、静态断言均通过。 |
| 2026-06-30 | 按键节点专属元素选择器适配 | 按键 `press-key` | 自验通过 | 已新增按键目标专属面板，支持输入框、textarea、select、button、a、contenteditable、tabindex、role 等可聚焦判断，并提示是否需要拾取内部可聚焦元素；回填时写入 `selector/action/keys/focusBeforePress/pressKeyPreview`；`npm run build --prefix frontend`、`go test ./backend/...`、静态断言均通过。 |
| 2026-06-30 | 循环数据节点元素模式专属适配 | 循环数据 `loop-data` | 自验通过 | 已新增循环数据元素模式专属面板，支持列表识别自动写入 `loopThrough=elements` 和 `elementSelector`，展示列表数量、Loop ID、最大循环次数和反向循环，并说明当前元素作为循环上下文；`npm run build --prefix frontend`、`go test ./backend/...`、静态断言均通过。 |
| 2026-06-30 | 截屏节点专属元素选择器适配 | 截屏 `take-screenshot` | 自验通过 | 已新增截图范围专属面板，支持元素截图/全页截图切换，元素模式读取最近拾取结果并回填 selector，显示元素尺寸预览；`npm run build --prefix frontend`、`go test ./backend/...`、静态断言均通过。 |
| 2026-06-30 | 创建元素节点专属元素选择器适配 | 创建元素 `create-element` | 自验通过 | 已新增创建元素插入锚点专属面板，支持拾取插入锚点、选择插入方式、展示标签和匹配数量预览，并写入 `selector/findBy/insertAt/waitForSelector/createElementPreview`；`npm run build --prefix frontend`、`go test ./backend/...`、静态断言均通过。 |
| 2026-06-30 | 条件节点专属元素选择器适配 | 条件 `conditions` | 自验通过 | 已新增条件节点元素拾取面板，支持元素存在、可见、文本匹配、属性匹配、数量大于等于，并可选择追加到第一条路径、新建路径或替换现有条件；后端运行器新增 `element#count` 数量读取；`npm run build --prefix frontend`、`go test ./backend/...`、静态断言均通过。 |
| 2026-06-30 | While 循环节点专属元素选择器适配 | While 循环 `while-loop` | 自验通过 | 已新增 While 循环条件拾取面板，支持元素存在、可见、文本匹配、属性匹配、数量大于等于，并可追加到第一组、新建 OR 分组或替换循环条件；面板明确真分支继续循环、假分支退出；`npm run build --prefix frontend`、`go test ./backend/...`、静态断言均通过。 |
| 2026-06-30 | JavaScript 代码节点专属元素选择器适配 | JavaScript 代码 `javascript-code` | 自验通过 | 已新增 JavaScript 代码元素片段生成面板，支持定位元素、读取文本、读取属性、点击、滚动到元素、批量提取数组；支持 CSS/XPath 生成、属性预览、输出变量名和追加/替换写入代码；`npm run build --prefix frontend`、`go test ./backend/...`、静态断言均通过。 |

## 已专属适配节点

| 节点 | 类型 | 当前适配能力 | 后续增强点 |
| --- | --- | --- | --- |
| 点击元素 `event-click` | Web 点击互动 | 支持单个点击拾取、列表项范围拾取、列表内点击目标拾取；可自动写入 `selector`、`itemSelector`、`targetSelector`；列表模式自动切到 `collect-targets`；会提示当前拾取结果是否像可点击元素；支持直接拾取淘宝/天猫/京东/1688/拼多多详情链接并自动泛化为可复用的电商详情目标 selector；运行时会把旧占位列表项转为目标优先采集，并从详情 URL 提取 `itemId` 用于对象池去重；元素选择器会识别当前元素及父级中的可点击代理，例如 `a[href]`、`button`、`role=button/link`、`onclick`、`data-click`、`cursor:pointer`，回填时优先使用推荐代理；采集对象池失败或无对象时可从上游列表采集结果、表格和变量数组里的链接字段恢复点击对象，空采集默认记录 warning 后继续；运行点击使用 pointer/mouse 事件序列加 native click，并输出 `clickMethod/clickPoint`。 | 后续可继续扩展更多电商平台详情链接模式，并增强 React/Vue 自定义组件事件代理识别。 |
| 获取内容 `get-text` | Web 点击互动 | 支持普通 selector、列表拾取、列表字段识别、多列表管理、字段映射、文本/属性/元素对象采集、属性子级选择、写入变量或表格；列表采集遇到 `.rpa-list-item` 等占位 selector 时，会用字段 selector、电商商品卡片候选和详情链接反推列表项，并输出 `itemSelectorMode` 诊断；详情字段模式支持逐字段等待异步渲染、字段级超时、必填缺失失败和日志诊断；详情结果会把列表侧标题、价格、销量、店铺、行号规范化为 `listTitle/listPrice/listSales/listShop/sourceRowIndex`，适合淘宝详情页店铺名、标题、价格、分类等延迟出现内容。 | 增强跨节点联动：滚动元素之后自动追加补充列表内容；点击详情页后自动合并详情字段和外层列表字段。 |
| 获取内容动态采集 `get-text captureMode=dynamic` | Web 点击互动 | 支持规格组、规格选项、禁用/缺货选项、变化等待 selector、价格/库存等采集字段写入；采集字段支持主 selector 与备用 selector 优先级，运行日志会记录实际命中的 selector、是否使用备用 selector、命中数量和 fallback 序号；不可选规格支持 selector、原生 disabled、aria/data 属性、库存为 0、缺货 class、文本/正则和 `pointer-events:none` 多信号识别，并输出 `disabledReason/disabledSource`；动态 SKU 行会继承列表侧 `listTitle/listPrice/listSales/listShop/sourceRowIndex`，CSV 展开时保留父级列表价和 SKU 价格；支持 `requireChangeConfirmation`，每个规格组合会输出变化确认、变化前后值、超时/跳过原因和价格来源 selector，日志摘要显示 `dynamicDiagnostics`；规格组选项预览和真实运行共用同一套 SKU 分组逻辑，可按“颜色/颜色分类”和“尺寸/尺码/规格/size”同义词推断外层规格容器，过滤 label/title 节点，并点击 `valueItem/button/a/role=button` 等真实可点击容器；价格字段会清洗当前价并保留 `__raw价格` 原始文本；元素选择器支持明确新增“颜色分类规格组”和“尺码/尺寸规格组”，普通新增会按拾取文本推断组名和值属性；编辑器支持运行前组合数量估算、组合样例、价格来源优先级预览，并可扫描当前运行实例真实页面，展示规格组选项实测命中、字段主/备用 selector 命中、变化检测 selector 命中和样例值；扫描成功后可一键把实测规格组选项应用到 `previewOptionCount/previewOptions`，用于更新组合预估；字段实测命中后可一键把实测元素 CSS 追加到对应字段 `fallbackSelector`，作为价格/库存等字段的备用来源；扫描结果可写入元素选择器候选历史，来源标记为 `dynamic-scan`，便于后续节点复用实测 selector；开启“自动重扫”后，影响扫描的 selector 配置或运行实例变化会防抖刷新页面实测命中。 | 后续可增强跨详情页批量动态采集模板，以及更多平台 SKU 结构识别。 |
| 属性值 `attribute-value` | Web 点击互动 | 支持专属属性值拾取面板；可从当前拾取元素选择 `href/src/title` 等真实属性、文本、`innerText`、`textContent`、`innerHTML`、`outerHTML`、完整元素对象、全部属性对象、CSS Selector、XPath；支持多选属性数组、真实预览、下级标签候选和回填 `elementValues`；运行器支持按 `elementValues` 和下级 selector 读取。 | 后续可继续增强属性类型推荐、缺失属性运行前校验、属性结果对象命名方式。 |
| 表单 `forms` | Web 点击互动 | 支持专属表单控件拾取面板；可识别 `input/select/textarea/checkbox/radio/contenteditable`，显示当前值、选项列表、可编辑/禁用状态；可选择写入表单值或读取表单值，并自动回填 selector、查找方式、控件类型、当前预览和运行所需配置。 | 后续可增强自定义组件适配，例如 Ant Design/Element UI 下拉、虚拟列表 select、日期选择器和级联选择器。 |
| 滚动元素 `element-scroll` | Web 点击互动 | 支持专属滚动目标拾取面板；可识别当前元素、最近可滚动父级和页面滚动能力，并在“整个页面 / 当前拾取元素 / 最近可滚动父级”之间给出推荐；回填时写入滚动目标、selector、查找方式、滚动策略、滚动增量和滚动预览。 | 后续可增强滚动结束判断的可视化预览，以及与获取内容、点击元素的循环补充采集关系提示。 |
| 元素存在 `element-exists` | 控制流 | 支持专属元素判断面板；可把拾取结果配置为存在、可见、文本匹配、属性匹配或数量判断，并提示真分支为条件满足、假分支为条件不满足；运行器已按 `existsMode` 真实判断。 | 后续可把相同能力复用到条件节点和 While 循环条件构建器。 |
| 循环元素 `loop-elements` | 控制流 | 支持专属循环列表拾取面板；列表识别结果可直接写入循环元素 selector，并保存列表数量预览；支持加载更多按钮拾取、滚动加载更多配置、Loop ID、最大循环次数和反向循环设置；明确真分支为当前循环项、假分支为遍历结束。 | 后续可把列表识别历史与循环元素复用打通，并增强每轮当前元素变量说明。 |
| 链接 `link` | Web 点击互动 | 支持专属链接拾取面板；可从当前拾取元素或外层卡片/表格单元格中识别子级 `a[href]` 候选，显示 href、文本、selector、规范化 URL、目标域名和同域/同站跨子域/跨站关系；可识别电商详情链接并建议新标签页打开；回填时保存链接诊断预览；运行时单次链接/点击会输出 `detailUrl/normalizedUrl/itemId/skuId/sourceUrl`，方便后续切换详情页与合并详情数据。 | 后续可增强打开详情后自动切换标签页模板、详情页返回/关闭模板，以及跨站登录态诊断。 |
| 触发器事件 `trigger-event` | Web 点击互动 | 支持专属事件触发面板；根据拾取元素类型推荐 click、input、change、mouseenter、keydown 等事件，展示推荐原因，并回填事件名、事件类型、事件参数和 selector。 | 后续可增强事件参数编辑器，例如键盘 key/code、鼠标坐标、Wheel delta、组合键。 |
| 切换框架 `switch-to` | Web 点击互动 | 支持专属 iframe/frame 拾取面板；可直接拾取 iframe，也可从拾取结果 Frame 路径中选择嵌套 iframe，显示 src、frameUrl 和层级，并自动回填 iframe 模式。 | 后续可增强跨域 iframe 不可访问时的诊断和多层 frame 切换链路生成。 |
| 上传文件 `upload-file` | Web 点击互动 | 支持专属文件上传控件面板；可校验当前元素是否为 `input[type=file]`，也可从父容器中识别子级 file input，展示 accept、multiple 和隐藏状态，并回填上传控件 selector。 | 后续可增强 label[for] 外部关联 input 识别和文件类型与 accept 的匹配校验。 |
| 悬停元素 `hover-element` | Web 点击互动 | 支持专属悬停面板；可先回填悬停目标，再拾取悬停后出现的菜单、弹层或 tooltip 作为等待元素；运行器会在悬停后等待该元素出现并可按配置失败终止。 | 后续可增强“悬停后保持页面状态并继续拾取”的自动化辅助，以及菜单项二次点击模板。 |
| 保存资源 `save-assets` | Web 点击互动 | 支持专属资源拾取面板；可识别当前元素或子级元素上的 `src/currentSrc/href/poster/background-image`，展示资源 URL、类型和 selector，并回填资源元素模式。 | 后续可增强资源 MIME 类型探测、文件名建议和批量资源选择。 |
| 按键 `press-key` | Web 点击互动 | 支持专属按键目标面板；可判断当前元素是否可聚焦，识别输入框、textarea、select、button、链接、contenteditable、tabindex 和常见 role，并回填 selector、按键动作和预览。 | 后续可增强真实键盘事件参数、组合键录入体验和焦点失败后的自动点击策略。 |
| 循环数据 `loop-data` | 控制流 | 当 `loopThrough=elements` 时支持专属元素列表拾取面板；列表识别可自动写入 `elementSelector`，保存数量预览，并提示当前元素作为循环上下文。 | 后续可增强与获取内容/点击元素的当前行变量联动说明。 |
| 截屏 `take-screenshot` | 浏览器 | 支持专属截图范围面板；可切换元素截图和全页截图，元素模式回填 selector 并显示尺寸预览，全页模式不需要 selector。 | 后续可增强实际截图区域预览图和文件名自动建议。 |
| 创建元素 `create-element` | Web 点击互动 | 支持专属创建元素插入锚点面板；可拾取要插入前后、替换或作为相邻节点的目标元素，回填 selector、查找方式、插入方式、等待目标元素和锚点预览。 | 后续可增强插入前后 DOM 差异预览、多个匹配元素的运行前风险确认。 |
| 条件 `conditions` | 控制流 | 支持专属条件元素拾取面板；可把当前拾取结果生成元素存在、元素可见、文本匹配、属性匹配、数量大于等于条件，并写入条件构建器路径；支持追加、新建路径和替换现有条件。 | 后续可增强多路径命名、条件命中预演和从日志失败处一键生成条件。 |
| While 循环 `while-loop` | 控制流 | 支持专属循环条件拾取面板；可把当前拾取结果生成循环条件组，支持追加到第一组、新建 OR 分组和替换循环条件；真分支继续循环，假分支退出循环。 | 后续可增强循环安全阈值提示、滚动元素/获取内容联动模板和循环退出原因预演。 |
| JavaScript 代码 `javascript-code` | Web 点击互动 | 支持专属元素代码片段生成面板；可从拾取结果生成 CSS/XPath 查询、文本读取、属性读取、点击、滚动、数组提取代码，并写入 JavaScript 节点。 | 后续可增强片段库、代码运行前语法检查和从当前节点上下文生成更复杂的循环模板。 |

## 部分适配节点

这些节点目前已经能通过元素选择器回填一部分字段，但还没有形成“节点专属配置体验”。

| 节点 | 类型 | 当前适配 | 缺口 | 建议优先级 |
| --- | --- | --- | --- | --- |
| 暂无 | - | - | - | - |

## 未完全适配但应补齐的节点

这些节点与页面元素或选择器有关，但当前元素选择器还没有直接写入它们的复杂配置结构。

| 节点 | 类型 | 需要适配的原因 | 建议能力 |
| --- | --- | --- | --- |
| 暂无 | - | - | - |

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
| 关闭标签页/窗口/实例 `close-tab` | 标签页、真实浏览器窗口或当前工作流绑定实例的生命周期控制，不依赖 DOM；关闭实例会终止当前工作流。 |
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

当前 P0-P3 路线图中的节点专属适配均已完成，并已在“已验收记录”中记录对应自验结果。下面保留原路线图作为能力边界和后续回归检查口径，不再表示待开发任务。

### P0：属性值节点专属适配

目标：解决属性内容选择、属性预览、子级标签下钻、多属性数组。

已完成：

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

已完成：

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

已完成：

- 根据元素类型自动推荐动作。
- 运行前校验元素是否满足节点要求。
- 给出可理解的预览和修复建议。

### P3：低频或高级节点适配

目标：增强高级用户效率，但不阻塞核心抓取能力。

范围：

- `take-screenshot`

已完成：

- 截图元素区域预览。

## Cloudflare Turnstile / closed Shadow DOM 适配

已完成点击元素专用适配：

- 元素拾取事件不再把 `html/body` 当作有效目标；当跨域 iframe 或 closed Shadow DOM 导致事件目标被浏览器重定向时，会按鼠标坐标二次命中页面元素。
- 对 `challenges.cloudflare.com` iframe、`cf-chl-widget` 和 `cf-turnstile-response` 宿主进行识别，优先生成稳定的 `:has(...)` 宿主选择器。
- 拾取结果的 `selectorAction` 会保存 `requiresCoordinateClick`、目标类型、可执行坐标和动作说明。
- 点击元素回填时跳过普通父级点击代理推断，保留验证组件的专用选择器和坐标信息。
- Go CDP Runner 执行点击元素时，遇到坐标点击目标会使用 `Input.dispatchMouseEvent` 的浏览器鼠标事件；无法穿透 closed Shadow DOM 时使用最新保存坐标。
- 跨域 iframe 无法通过页面 JavaScript 查询内部 DOM，因此不生成伪造的内部 selector；该适配只负责定位和点击验证组件，Turnstile 验证仍由页面和用户完成。
- 当用户点击的是“请验证您是真人”左侧复选框时，拾取结果不再保存组件中心点，而是保存组件左侧复选框区域的坐标；运行时会重新读取当前组件矩形并按同一规则计算坐标，避免页面重排后仍点击中心空白区域。
- 由于 Turnstile 使用跨域 iframe 与 closed Shadow DOM，元素选择器展示的是 iframe/宿主组件作为点击目标，而不是伪造无法访问的内部 checkbox；这属于可执行的兼容边界。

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

## 2026-09-18 表单列表显示与识别反馈

- 表单节点的专属面板显示在通用选择器详情之前；列表拾取返回的“已识别表单控件”、全选/取消选择和批量回填按钮直接可见，不再被 CSS/XPath、候选项和属性详情推到下方。
- `form-controls` 结果按表单范围解释；拾取 `fieldset` 或容器时，根据其子控件数量显示识别结果，不再提示容器“不是原生表单控件”。空列表显示原因和重新拾取入口。
- 页面内的表单列表悬停预览显示控件数量；点击后保留“已识别 N 个表单控件，请返回 Designer 选择后回填”的提示，不再要求填写通用列表 ID。
- 回归使用模拟验证码页面的 `fieldset` 与 8 个 `type=number`、`name="launch_code[]"` 输入框，覆盖容器/子控件点击、根选择器、CDP 消费、IPC 传输、界面显示顺序，以及后续空轮询保留结果和批量回填。
- 状态：代码与自动化验证完成；需更新前后端并重新开始拾取，正式页面验收待用户在发布版本完成。

### 回填误报页面已跳转

- 修复复用页面拾取脚本时，只刷新目标列表而未更新当前会话页面地址的问题。SPA 从注册页进入验证码页后，缓存地址现在会同步更新。
- 手动拾取令牌以实际点击时的页面 URL 为导航校验基准；在另一个已知页面拾取时，令牌绑定实际拾取的目标。iframe 的文档地址不覆盖父页面地址。
- 保留拾取后的真实导航校验，失败时显示中文提示并要求重新拾取，不自动跳过校验或提交旧选择器。
- 回归覆盖旧注册页缓存与验证码页拾取的表单根回填、真实导航拒绝、iframe 父页面归属、其他标签页及未知标签页拒绝。旧版本已发出的拾取令牌需在更新后重新拾取生成。

## 2026-09-19 编辑工作流保存冲突修复

- 根因：`rpaWorkflowToProto` 未复制数据库记录的 `Revision`，列表和保存响应中的版本始终为 0，导致编辑器保存已有工作流时误报“当前版本 3，本地版本 0”。现已补齐统一映射，创建、读取与更新响应均保留实际版本。
- 保留数据库版本冲突校验，不自动重试覆盖其他会话。保存成功后使用返回的新版本继续编辑；真实冲突时保留未保存状态，不重新加载画布。
- 自动化回归覆盖完整 IPC 创建、连续保存至版本 3、重新读取，以及旧版本保存被拒绝且已保存内容不变；前端覆盖从版本 3 连续保存到 4、5，以及真实冲突不重试、不刷新。
- 验证结果：后端 IPC 与 DAO 冲突回归、前端工作流控制器 5 项测试、`npm run build` 和 `git diff --check` 均通过；正式应用保存验收待更新后完成。
- 应用验收：重新编译并更新后端后，打开已有工作流，修改并连续保存两次，再重新打开确认内容。更新前可通过当前工作流的“导出 JSON”保留未保存画布，避免重启丢失编辑。

## 2026-07-30 本次增量

- 点击元素：补充 Turnstile 左侧复选框坐标策略；拾取和 Runner 执行均采用组件左侧偏移，目标组件重新定位后仍可点击。
- 元素选择器：命中点优先使用 `elementsFromPoint` 查找 Turnstile iframe/宿主，避免 closed Shadow DOM 的事件目标退化为 `body`。
- 运行日志复盘：当拾取结果落在 `challenges.cloudflare.com` iframe 内部并生成 `/html` 时，Runner 不再使用动态 iframe target；会优先切回外层页面，按 `div:has(> input[name="cf-turnstile-response"])` 定位宿主并重新计算左侧复选框坐标。
- 兼容历史工作流：已有 `targetKind=cloudflare-turnstile-host`、`selector=/html` 的节点也会在执行时查找外层隐藏响应 input 的父级宿主，不要求用户立即重新拾取。
- 邮箱节点专属账号池：编辑弹框打开或工作流最终运行完成后，会读取工作流运行存储中的 `__emailAccountPoolUsage`，把已完成验证码输入的账号同步显示为“已使用”。
- 邮箱节点专属账号池：增加按邮箱、账号 ID、地址、用户名、检测信息搜索，以及“一键删除全部”；批量导入与未使用/已使用/禁用分组继续保留。
