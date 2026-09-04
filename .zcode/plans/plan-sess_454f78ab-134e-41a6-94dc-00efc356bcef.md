## 目标
把 RPA 设计器中所有普通枚举/布尔下拉从共享原生 `<select>` 统一迁移到实例列表正在使用的主题化 `BrowserSelect`，并审查其他 RPA 原生控件：可替代的选择控件主题化，文本/数字/日期/时间/文件等必须保留原生语义的控件继续保留但确保主题样式一致。

## 当前结论
- 实例列表使用 `modules/browser/components/BrowserThemeControls.tsx` 中的 `ProxySelect`，导出别名为 `BrowserSelect`；它支持主题背景、Portal、搜索、键盘上下选择、Escape/Tab 关闭、禁用项和 `aria`。
- RPA 的普通 `Select` 在 `shared/components/Form.tsx:67` 返回原生 `<select>`。
- RPA 普通枚举字段覆盖 `editor/`、`selector/panels/`、`settings/`、`storage/`、`packages/`、`plans/`、`workflow/`、`logs/` 等多个目录。
- RPA 中的文本、数字、JSON、代码、日期、时间、密码输入没有等价的现有自定义控件，应保留原生 `Input`/`Textarea` 语义；文件选择器必须保留隐藏的原生 `input[type=file]`，由主题化按钮触发；`details/summary` 账号折叠控件是语义化原生折叠，不替换。
- `SearchableSelect` 已经是自定义控件，不属于本次“原生控件”替换范围；可在验证阶段确认其主题行为。

## 实施步骤

1. **建立 RPA 下拉适配层**
   - 在 `modules/browser/components/rpa-designer/ui/` 新增一个轻量 `RpaSelect` 适配组件，内部复用 `BrowserSelect`，统一 RPA 的 `value: string`、`options`、`onChange(value)`、`disabled`、`error`、`className`、`ariaLabel`、搜索参数和空状态参数。
   - 复用 `BrowserSelectOption` 类型，避免各字段编辑器重复声明 option 类型。
   - 必要时给 `BrowserSelect` 增加可选 `title`/触发器提示支持，并保持现有实例列表调用兼容。
   - 保持 `BrowserSelect` 的 Portal 和主题 token 样式，确保节点编辑弹窗、选择器面板、滚动容器内不会被 overflow 裁剪。

2. **迁移节点编辑器中的普通枚举字段**
   - `editor/ConfigFields.tsx`：`boolean`、普通 `select`、`package-select`、`click-mode`、邮箱地址模式等可见枚举改用 `RpaSelect`；将 DOM event 回调改为直接接收字符串，并保留布尔转换、字段校验和 disabled/error 行为。
   - `editor/NodeEditModal.tsx`：调试断点下拉改用 `RpaSelect`，保留布尔转换和可访问名称。
   - `editor/ConditionBuilder.tsx`、`DataFields.tsx`、`CollectionFields.tsx`、`DynamicCaptureField.tsx`、`ExportFields.tsx`、`RandomGeneratorFields.tsx`、`TriggerEditor.tsx`、`EdgeEditModal.tsx`：逐个迁移所有枚举/布尔 `<Select>`，保留各自的联合类型转换、字段更新逻辑和宽度 class。

3. **迁移其他 RPA 面板中的原生枚举控件**
   - `selector/panels/` 全部 `Select`：动作、查找方式、条件模式、目标类型、滚动策略、事件类型、列表输出模式等统一改为 `RpaSelect`。
   - `settings/SettingsPanel.tsx`、`settings/EmailAccountPoolEditor.tsx`：运行器策略、账号检测方式、启用状态、使用状态等改为主题化下拉。
   - `storage/StorageVersionPanel.tsx`、`packages/PackagesPanel.tsx`、`plans/PlansPanel.tsx`、`workflow/EcommerceCaptureWizardModal.tsx`、`logs/LogsPanel.tsx`：全部枚举/布尔下拉改为 `RpaSelect`。
   - 对每个控件补充合适的 `ariaLabel`；需要搜索的候选项优先启用 `searchable`，普通短枚举保持非搜索模式。
   - 逐个把 `onChange={event => ... event.target.value ...}` 改成 `onChange={value => ... value ...}`，数字/联合类型转换保留在回调内部。

4. **审查其他原生控件并分类处理**
   - 保留并检查：文本/数字/JSON/代码/日期/时间/密码 `Input`/`Textarea`，以及隐藏文件上传 `input[type=file]`；确保它们继承主题背景、文字、placeholder、disabled、focus 样式。
   - 保留语义化 `details/summary`，但补充主题化 focus-visible 和展开状态样式（如果当前缺失）。
   - 对 RPA 中若发现可见的原生 checkbox/radio/switch，改用现有 `BrowserCheckbox`/`BrowserRadio` 或共享主题化 `Checkbox`/`Switch`；不替换隐藏的文件输入和日期/时间控件。
   - 不修改已经自定义的 `SearchableSelect`，除非审查发现明确的主题/可读性问题。

5. **补充和更新测试**
   - 新增 `ui/RpaSelect.test.tsx`，验证主题化下拉的打开、Portal listbox、点击选项、`onChange(value)`、键盘 Arrow + Enter、Escape、disabled option 和 searchable 过滤。
   - 更新 `editor/EditModals.test.tsx`：将原生 `fireEvent.change` 改成自定义下拉交互，覆盖节点名称、调试断点和配置字段更新。
   - 新增或扩展 `editor/ConfigFields.test.tsx`，覆盖 boolean/select/package-select 的字符串到业务值转换、error/disabled、可见字段和 advanced fallback。
   - 若 `SearchableSelect` 或 `BrowserSelect` 的现有交互没有测试，补充最小受控组件测试，保证后续主题修改不会回退为原生控件。

6. **验证和回归检查**
   - 全项目扫描 RPA 目录，确认普通枚举路径不再导入/渲染共享原生 `Select`；仅允许必要的原生文本、数字、日期、时间、文件输入。
   - 运行 `npx tsc --noEmit`。
   - 运行 RPA 相关 Vitest，再运行完整 Vitest。
   - 运行 `npm run build`，确认 Portal、Tailwind 类和 CSS 编译通过。
   - 检查 `git diff --check`，确保只涉及控件替换、主题样式和测试，不改业务协议/运行逻辑。

## 预期结果
- Email 节点“动作”“服务来源”“查信方式”、节点“调试断点”和所有 RPA 枚举字段都显示为与实例列表一致的主题化下拉。
- 草木灰、暗夜黑及其他主题下，选中项、hover、disabled、focus、下拉浮层均使用同一套 token，不再出现浏览器原生白色/系统色下拉菜单。
- 文本、数字、代码、日期、文件等需要原生能力的控件仍保持正确的输入和系统交互语义。