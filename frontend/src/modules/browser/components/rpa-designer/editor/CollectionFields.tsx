import { Plus, Trash2 } from 'lucide-react'
import { Badge, Button, FormItem, Input, Textarea } from '../../../../../shared/components'
import { RpaSelect as Select } from '../ui/RpaSelect'
import { configArray, configToBool, configToText, isPlainObject, stringFromUnknown } from '../model/configValue'
import { makeShortID } from '../model/ids'
import type { WorkflowNodeConfig } from '../model/types'
import { ReferenceInputField, TemplateTokenChips } from './EditorPrimitives'
import { displayOptions, displayText } from './display'
import {
  appendTemplateToken,
  booleanOptions,
  defaultFormField,
  defaultMultiClickStep,
  formControlTypeOptions,
  formValueSourceOptions,
  millisecondsSummary,
  normalizeFormSelectOptionBy,
  selectorCandidateKind,
  selectorFindOptions,
  selectorFormControlTypeFromConfig,
} from './fieldModel'
import type { ConfigEditorContext, ConfigObjectFieldDefinition } from './types'

export function MultiClickStepsField({
  value,
  onChange,
}: {
  value: unknown
  onChange: (value: WorkflowNodeConfig[]) => void
}) {
  const rows = configArray<unknown>(value).map(item => isPlainObject(item) ? { ...defaultMultiClickStep, ...item } : { ...defaultMultiClickStep })

  function updateRow(index: number, key: string, nextValue: unknown) {
    onChange(rows.map((row, rowIndex) => rowIndex === index ? { ...row, [key]: nextValue } : row))
  }

  function deleteRow(index: number) {
    onChange(rows.filter((_, rowIndex) => rowIndex !== index))
  }

  function addRow() {
    const id = makeShortID('multi-click')
    onChange([...rows, { ...defaultMultiClickStep, id, label: `点击步骤 ${rows.length + 1}` }])
  }

  return (
    <div className="space-y-3">
      {rows.length === 0 ? (
        <div className="rounded-lg border border-dashed border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] px-3 py-4 text-center text-xs text-[var(--color-text-muted)]">
          暂无点击步骤，请从元素选择器“开始拾取”后回填，或手动添加步骤。
        </div>
      ) : rows.map((row, index) => (
        <div key={configToText(row.id) || index} className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3">
          <div className="mb-3 flex items-center justify-between gap-2">
            <div className="flex min-w-0 items-center gap-2">
              <Badge variant="info">步骤 {index + 1}</Badge>
              <Input className="h-8 max-w-56" value={configToText(row.label)} placeholder="例如 删除按钮" onChange={event => updateRow(index, 'label', event.target.value)} />
            </div>
            <Button size="sm" variant="ghost" className="text-[var(--color-error)] hover:text-[var(--color-error)]" onClick={() => deleteRow(index)} title="删除此点击步骤">
              <Trash2 className="h-3.5 w-3.5" />
              删除
            </Button>
          </div>
          <div className="grid items-end gap-3 md:grid-cols-[minmax(0,1fr)_150px_150px]">
            <FormItem label="选择器" required hint="支持 CSS Selector / XPath">
              <Input value={configToText(row.selector)} placeholder="例如 .delete-button" onChange={event => updateRow(index, 'selector', event.target.value)} />
            </FormItem>
            <FormItem label="查找方式">
              <Select value={selectorCandidateKind(configToText(row.findBy) || 'cssSelector')} onChange={event => updateRow(index, 'findBy', event.target.value)} options={selectorFindOptions} />
            </FormItem>
            <FormItem label="点击后等待（毫秒）" hint="下一步前等待">
              <div className="space-y-1">
                <Input type="number" min={0} max={600000} value={configToText(row.delayMs)} onChange={event => updateRow(index, 'delayMs', Math.max(0, Number(event.target.value) || 0))} />
                <div className="text-xs leading-4 text-[var(--color-text-muted)]">{millisecondsSummary(row.delayMs)}</div>
              </div>
            </FormItem>
          </div>
          <div className="mt-3 grid items-end gap-3 md:grid-cols-2">
            <FormItem label="等待元素出现">
              <Select value={configToBool(row.waitForSelector) ? 'true' : 'false'} onChange={event => updateRow(index, 'waitForSelector', event.target.value === 'true')} options={booleanOptions} />
            </FormItem>
            <FormItem label="等待元素超时（毫秒）">
              <div className="space-y-1">
                <Input type="number" min={0} max={600000} value={configToText(row.waitSelectorTimeout)} onChange={event => updateRow(index, 'waitSelectorTimeout', Math.max(0, Number(event.target.value) || 0))} />
                <div className="text-xs leading-4 text-[var(--color-text-muted)]">{millisecondsSummary(row.waitSelectorTimeout)}</div>
              </div>
            </FormItem>
          </div>
        </div>
      ))}
      <Button size="sm" variant="secondary" onClick={addRow}>
        <Plus className="h-3.5 w-3.5" />
        添加点击步骤
      </Button>
    </div>
  )
}

export function FormControlListField({
  value,
  editorContext,
  onChange,
}: {
  value: unknown
  editorContext: ConfigEditorContext
  onChange: (value: WorkflowNodeConfig[]) => void
}) {
  const rows = configArray<unknown>(value).map(item => isPlainObject(item) ? { ...defaultFormField, ...item } : { ...defaultFormField })

  function updateRow(index: number, key: string, nextValue: unknown) {
    onChange(rows.map((row, rowIndex) => rowIndex === index ? { ...row, [key]: nextValue } : row))
  }

  function deleteRow(index: number) {
    onChange(rows.filter((_, rowIndex) => rowIndex !== index))
  }

  function addRow() {
    const usedIds = new Set(rows.map(row => configToText(row.id)).filter(Boolean))
    let id = makeShortID('form-field')
    while (usedIds.has(id)) id = makeShortID('form-field')
    onChange([...rows, { ...defaultFormField, id, label: `表单控件 ${rows.length + 1}`, selector: '', variableName: '' }])
  }

  return (
    <div className="space-y-3">
      {rows.length === 0 ? (
        <div className="rounded-lg border border-dashed border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] px-3 py-4 text-center text-xs text-[var(--color-text-muted)]">
          暂无表单控件，请从右侧元素选择器点击“列表拾取”自动识别，或添加一项后手动填写选择器。
        </div>
      ) : rows.map((row, index) => {
        const type = selectorFormControlTypeFromConfig(row.type)
        const source = stringFromUnknown(row.valueSource) || 'text'
        return (
          <div key={configToText(row.id) || index} className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3">
            <div className="mb-3 flex items-center justify-between gap-2">
              <div className="flex min-w-0 items-center gap-2">
                <Badge variant="info">控件 {index + 1}</Badge>
                <span className="truncate text-sm font-semibold text-[var(--color-text-primary)]" title={configToText(row.label)}>{configToText(row.label) || '未命名控件'}</span>
                {type === 'radio' && configToText(row.groupName) ? <Badge size="sm" variant="default">单选组：{configToText(row.groupName)}</Badge> : null}
              </div>
              <Button size="sm" variant="ghost" className="text-[var(--color-error)] hover:text-[var(--color-error)]" onClick={() => deleteRow(index)} title="删除此控件">
                <Trash2 className="h-3.5 w-3.5" />
                删除
              </Button>
            </div>
            <div className="grid items-end gap-3 md:grid-cols-2">
              <FormItem label="控件名称">
                <Input value={configToText(row.label)} placeholder="例如 First name" onChange={event => updateRow(index, 'label', event.target.value)} />
              </FormItem>
              <FormItem label="控件类型">
                <Select value={type} onChange={event => updateRow(index, 'type', event.target.value)} options={formControlTypeOptions} />
              </FormItem>
            </div>
            <div className="mt-3 grid items-end gap-3 md:grid-cols-[minmax(0,1fr)_130px]">
              <FormItem label="选择器" required hint="列表拾取会自动写入；也可以手动调整为更稳定的 CSS/XPath。">
                <Input value={configToText(row.selector)} placeholder="CSS Selector" onChange={event => updateRow(index, 'selector', event.target.value)} />
              </FormItem>
              <FormItem label="查找方式">
                <Select value={selectorCandidateKind(configToText(row.findBy))} onChange={event => updateRow(index, 'findBy', event.target.value)} options={selectorFindOptions} />
              </FormItem>
            </div>
            <div className="mt-3 grid items-end gap-3 md:grid-cols-2">
              <FormItem label="输入值来源" hint="拆分节点的数组可作为输入值：每项按页面顺序填入一个匹配输入框。单项可用 {{variables.codeDigits.0}}。">
                <Select value={source} onChange={event => updateRow(index, 'valueSource', event.target.value)} options={formValueSourceOptions} />
              </FormItem>
              <FormItem label="输出变量名（读取动作可用）">
                <Input value={configToText(row.variableName)} placeholder="可留空" onChange={event => updateRow(index, 'variableName', event.target.value)} />
              </FormItem>
            </div>
            {type === 'checkbox' || type === 'radio' ? (
              <div className="mt-3 grid items-end gap-3 md:grid-cols-2">
                <FormItem label={type === 'radio' ? '目标状态（单选组）' : '目标状态'} hint={type === 'radio' ? '单选框只能选择同组中的一个；“保持当前”不会取消整个单选组。' : '多个复选框可以分别设置为选中或取消选中。'}>
                  <Select value={configToBool(row.selected) ? 'true' : 'false'} onChange={event => updateRow(index, 'selected', event.target.value === 'true')} options={type === 'radio' ? [
                    { value: 'true', label: '选择此项' },
                    { value: 'false', label: '保持当前选择' },
                  ] : [
                    { value: 'true', label: '选中' },
                    { value: 'false', label: '取消选中' },
                  ]} />
                </FormItem>
                <FormItem label="读取当前状态">
                  <Select value={configToBool(row.getValue) ? 'true' : 'false'} onChange={event => updateRow(index, 'getValue', event.target.value === 'true')} options={booleanOptions} />
                </FormItem>
              </div>
            ) : (
              <div className="mt-3 space-y-3">
                {source === 'variable' ? (
                  <FormItem label="来源变量名" required>
                    <Input value={configToText(row.valueVariableName)} placeholder="例如 generatedValue" onChange={event => updateRow(index, 'valueVariableName', event.target.value)} />
                  </FormItem>
                ) : source === 'sms-number' || source === 'sms-code' ? (
                  <FormItem label="手机验证码会话 Key">
                    <Input value={configToText(row.smsSessionKey)} placeholder="留空继承最近上游手机验证码会话" onChange={event => updateRow(index, 'smsSessionKey', event.target.value)} />
                  </FormItem>
                ) : source === 'email-address' || source === 'email-code' ? (
                  <FormItem label="邮箱会话 Key">
                    <Input value={configToText(row.emailSessionKey)} placeholder="留空使用当前流程最近邮箱会话" onChange={event => updateRow(index, 'emailSessionKey', event.target.value)} />
                  </FormItem>
                ) : (
                  <FormItem label={type === 'select' ? '选择值' : '输入值'}>
                    <Textarea
                      rows={2}
                      value={configToText(row.value)}
                      placeholder={type === 'select' ? '按下方选择方式匹配 value 或文本' : '支持变量模板，例如 {{variables.emailAddress}}'}
                      onChange={event => updateRow(index, 'value', event.target.value)}
                      onDragOver={event => event.preventDefault()}
                      onDrop={event => {
                        event.preventDefault()
                        const token = event.dataTransfer.getData('text/plain')
                        if (token) updateRow(index, 'value', appendTemplateToken(configToText(row.value), token))
                      }}
                    />
                    <TemplateTokenChips tokens={editorContext.templateTokens} onInsert={token => updateRow(index, 'value', appendTemplateToken(configToText(row.value), token))} />
                  </FormItem>
                )}
                {type === 'select' ? (
                  <div className="grid items-end gap-3 md:grid-cols-2">
                    <FormItem label="下拉选择方式">
                      <Select value={normalizeFormSelectOptionBy(row.selectOptionBy)} onChange={event => updateRow(index, 'selectOptionBy', normalizeFormSelectOptionBy(event.target.value))} options={[
                        { value: 'value', label: '按 value' },
                        { value: 'text', label: '按文本' },
                        { value: 'first', label: '第一个选项' },
                        { value: 'last', label: '最后一个选项' },
                        { value: 'position', label: '按位置' },
                      ]} />
                    </FormItem>
                    {normalizeFormSelectOptionBy(row.selectOptionBy) === 'position' ? (
                      <FormItem label="选项位置">
                        <Input value={configToText(row.optionPosition || '1')} onChange={event => updateRow(index, 'optionPosition', event.target.value)} />
                      </FormItem>
                    ) : null}
                  </div>
                ) : null}
                <div className="grid items-end gap-3 md:grid-cols-2">
                  <FormItem label="输入前清空">
                    <Select value={configToBool(row.clearValue) ? 'true' : 'false'} onChange={event => updateRow(index, 'clearValue', event.target.value === 'true')} options={booleanOptions} />
                  </FormItem>
                  <FormItem label="逐字符填入多个输入框">
                    <Select value={configToBool(row.splitValueAcrossElements) ? 'true' : 'false'} onChange={event => updateRow(index, 'splitValueAcrossElements', event.target.value === 'true')} options={booleanOptions} />
                  </FormItem>
                </div>
              </div>
            )}
          </div>
        )
      })}
      <div className="flex flex-wrap items-center gap-2">
        <Button size="sm" variant="secondary" onClick={addRow}>
          <Plus className="h-3.5 w-3.5" />
          添加表单控件
        </Button>
        <Button size="sm" variant="ghost" className="text-[var(--color-error)] hover:text-[var(--color-error)]" onClick={() => onChange([])} disabled={rows.length === 0}>
          <Trash2 className="h-3.5 w-3.5" />
          清空全部控件
        </Button>
      </div>
    </div>
  )
}

export function ObjectListField({
  value,
  fields,
  editorContext,
  addLabel = '添加',
  onChange,
}: {
  value: unknown
  fields: ConfigObjectFieldDefinition[]
  editorContext: ConfigEditorContext
  addLabel?: string
  onChange: (value: WorkflowNodeConfig[]) => void
}) {
  const rows = configArray<unknown>(value).map(row => isPlainObject(row) ? row : {})
  const blankRow = Object.fromEntries(fields.map(field => [field.key, field.kind === 'boolean' ? false : '']))

  function updateRow(index: number, key: string, nextValue: unknown) {
    onChange(rows.map((row, rowIndex) => rowIndex === index ? { ...row, [key]: nextValue } : row))
  }

  function deleteRow(index: number) {
    onChange(rows.filter((_, rowIndex) => rowIndex !== index))
  }

  return (
    <div className="space-y-2">
      {rows.length === 0 ? (
        <div className="rounded-lg border border-dashed border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] px-3 py-4 text-center text-xs text-[var(--color-text-muted)]">
          暂无条目
        </div>
      ) : rows.map((row, index) => (
        <div key={index} className="rounded-lg border border-[var(--color-border-muted)] p-2">
          <div className="grid items-start gap-2 md:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_72px]">
            {fields.map(field => (
              <ObjectListCell
                key={field.key}
                field={field}
                value={row[field.key]}
                editorContext={editorContext}
                onChange={nextValue => updateRow(index, field.key, nextValue)}
              />
            ))}
            <Button size="sm" variant="ghost" className="mt-6 h-9 self-start text-[var(--color-error)] hover:text-[var(--color-error)]" onClick={() => deleteRow(index)}>
              <Trash2 className="h-3.5 w-3.5" />
              删除
            </Button>
          </div>
        </div>
      ))}
      <Button size="sm" variant="secondary" onClick={() => onChange([...rows, blankRow])}>
        <Plus className="h-3.5 w-3.5" />
        {addLabel}
      </Button>
    </div>
  )
}

export function ObjectListCell({
  field,
  value,
  editorContext,
  onChange,
}: {
  field: ConfigObjectFieldDefinition
  value: unknown
  editorContext: ConfigEditorContext
  onChange: (value: unknown) => void
}) {
  if (field.kind === 'boolean') {
    return (
      <FormItem label={displayText(field.label)}>
        <Select value={configToBool(value) ? 'true' : 'false'} onChange={event => onChange(event.target.value === 'true')} options={booleanOptions} />
      </FormItem>
    )
  }

  if (field.kind === 'select') {
    const options = field.options || []
    return (
      <FormItem label={displayText(field.label)}>
        <Select value={configToText(value || options[0]?.value || '')} onChange={event => onChange(event.target.value)} options={options.length > 0 ? displayOptions(options) : [{ value: '', label: '-' }]} />
      </FormItem>
    )
  }

  if (field.kind === 'textarea') {
    return (
      <FormItem label={displayText(field.label)}>
        <Textarea
          value={configToText(value)}
          rows={3}
          placeholder={field.placeholder ? displayText(field.placeholder) : undefined}
          onChange={event => onChange(event.target.value)}
        />
      </FormItem>
    )
  }

  if (field.kind === 'variable-ref') {
    return (
      <FormItem label={displayText(field.label)}>
        <ReferenceInputField
          value={value}
          options={editorContext.variableNames}
          placeholder={field.placeholder}
          emptyText="暂无变量"
          onChange={onChange}
        />
      </FormItem>
    )
  }

  if (field.kind === 'table-column') {
    return (
      <FormItem label={displayText(field.label)}>
        <ReferenceInputField
          value={value}
          options={editorContext.dataColumns}
          placeholder={field.placeholder}
          emptyText="暂无数据列"
          onChange={onChange}
        />
      </FormItem>
    )
  }

  return (
    <FormItem label={displayText(field.label)}>
      <Input
        type={field.kind === 'number' ? 'number' : 'text'}
        value={configToText(value)}
        placeholder={field.placeholder ? displayText(field.placeholder) : undefined}
        onChange={event => onChange(field.kind === 'number' ? Number(event.target.value || 0) : event.target.value)}
      />
    </FormItem>
  )
}
