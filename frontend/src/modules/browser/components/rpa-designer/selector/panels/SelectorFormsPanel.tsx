import { useEffect, useState } from 'react'
import { CheckCircle2, MousePointer2, Save, Table2 } from 'lucide-react'
import { Badge, Button, FormItem, Input, Textarea } from '../../../../../../shared/components'
import { RpaSelect as Select } from '../../ui/RpaSelect'
import type { ProtoRpaElementSelectorResult } from '../../../../../../shared/backend/client'
import {
  appendTemplateToken,
  booleanOptions,
  formValueSourceOptions,
  normalizeFormSelectOptionBy,
  selectorCandidateKind,
  selectorFormControlTypeFromConfig,
} from '../../editor/fieldModel'
import {
  configToBool,
  firstNonEmptyText,
  recordFromUnknown,
  stringFromUnknown,
} from '../../model/configValue'
import type { WorkflowNode, WorkflowNodeConfig } from '../../model/types'
import {
  selectorFormChecked,
  selectorFormControlKey,
  selectorFormControls,
  selectorFormControlType,
  selectorFormCurrentValue,
  selectorFormIsControl,
  selectorFormIsEditable,
  selectorFormMetadata,
  selectorFormMetaText,
  selectorFormOptions,
  selectorFormStatusText,
  selectorFormSuggestedValue,
} from '../elementModel'
import type { SelectorFormAction, SelectorFormControlType } from '../types'
import { selectorKindText } from '../viewModel'
import { SelectorInfoTile } from './SelectorPrimitives'

function SelectorFormsPanel({
  selectedNode,
  result,
  formControls,
  busy,
  onPickElement,
  onPickList,
  onApplyControlList,
  onApplyToNode,
}: {
  selectedNode: WorkflowNode
  result: ProtoRpaElementSelectorResult | null
  formControls: unknown[]
  busy: boolean
  onPickElement: () => void
  onPickList: () => void
  onApplyControlList: (controls: unknown[]) => void | Promise<void>
  onApplyToNode: (patch: WorkflowNodeConfig) => void | Promise<void>
}) {
  const configuredPreview = recordFromUnknown(selectedNode.config.formPreview)
  const formMeta = result ? selectorFormMetadata(result) : configuredPreview
  const selector = stringFromUnknown(selectedNode.config.selector)
  const findBy = selectorCandidateKind(stringFromUnknown(selectedNode.config.findBy) || 'cssSelector')
  const inferredType = selectorFormControlType(result, selectorFormControlTypeFromConfig(selectedNode.config.type))
  const [action, setAction] = useState<SelectorFormAction>(configToBool(selectedNode.config.getValue) ? 'get' : 'set')
  const [formType, setFormType] = useState<SelectorFormControlType>(selectorFormControlTypeFromConfig(selectedNode.config.type) || inferredType)
  const [valueSource, setValueSource] = useState(stringFromUnknown(selectedNode.config.valueSource) || 'text')
  const [value, setValue] = useState(stringFromUnknown(selectedNode.config.value))
  const [valueVariableName, setValueVariableName] = useState(stringFromUnknown(selectedNode.config.valueVariableName))
  const [smsSessionKey, setSmsSessionKey] = useState(stringFromUnknown(selectedNode.config.smsSessionKey))
  const [emailSessionKey, setEmailSessionKey] = useState(stringFromUnknown(selectedNode.config.emailSessionKey))
  const [selected, setSelected] = useState(configToBool(selectedNode.config.selected))
  const [clearValue, setClearValue] = useState(selectedNode.config.clearValue === undefined ? true : configToBool(selectedNode.config.clearValue))
  const [splitValueAcrossElements, setSplitValueAcrossElements] = useState(configToBool(selectedNode.config.splitValueAcrossElements))
  const [selectOptionBy, setSelectOptionBy] = useState(normalizeFormSelectOptionBy(selectedNode.config.selectOptionBy))
  const [optionPosition, setOptionPosition] = useState(stringFromUnknown(selectedNode.config.optionPosition) || '1')
  const formOptions = selectorFormOptions(formMeta)
  const currentValue = selectorFormCurrentValue(formMeta, result)
  const isEditable = selectorFormIsEditable(formMeta)
  const isFormControl = selectorFormIsControl(formMeta, result)
  const selectedOption = formOptions.find(option => option.selected)
  const valueSelectOptions = formOptions.map(option => ({
    value: selectOptionBy === 'text' ? option.text || option.value : option.value,
    label: `${option.index}. ${option.text || option.value || '空选项'}${option.selected ? '（当前）' : ''}`,
  }))
  const detectedControls = selectorFormControls(result).length > 0 ? selectorFormControls(result) : formControls
  const isFormList = stringFromUnknown(result?.listData?.mode) === 'form-controls' || detectedControls.length > 0
  const formStatusText = isFormList
    ? detectedControls.length > 0
      ? `已识别 ${detectedControls.length} 个表单控件，选择需要的控件后点击“回填选中控件”。`
      : '当前表单范围内没有识别到可回填的控件，请重新拾取包含输入框的表单容器。'
    : selectorFormStatusText(formMeta, result)
  const [selectedControlKeys, setSelectedControlKeys] = useState<string[]>([])
  const detectedControlKeys = detectedControls.map((control, index) => selectorFormControlKey(control, index)).join('|')

  useEffect(() => {
    setSelectedControlKeys(detectedControls.map((control, index) => selectorFormControlKey(control, index)))
  }, [detectedControlKeys])

  useEffect(() => {
    const nextType = selectorFormControlType(result, selectorFormControlTypeFromConfig(selectedNode.config.type))
    setFormType(selectorFormControlTypeFromConfig(selectedNode.config.type) || nextType)
    setAction(configToBool(selectedNode.config.getValue) ? 'get' : 'set')
    setValueSource(stringFromUnknown(selectedNode.config.valueSource) || 'text')
    setValue(stringFromUnknown(selectedNode.config.value) || selectorFormSuggestedValue(formMeta))
    setValueVariableName(stringFromUnknown(selectedNode.config.valueVariableName))
    setSmsSessionKey(stringFromUnknown(selectedNode.config.smsSessionKey))
    setEmailSessionKey(stringFromUnknown(selectedNode.config.emailSessionKey))
    setSelected(selectedNode.config.selected === undefined ? selectorFormChecked(formMeta) : configToBool(selectedNode.config.selected))
    setClearValue(selectedNode.config.clearValue === undefined ? true : configToBool(selectedNode.config.clearValue))
    setSplitValueAcrossElements(configToBool(selectedNode.config.splitValueAcrossElements))
    setSelectOptionBy(normalizeFormSelectOptionBy(selectedNode.config.selectOptionBy))
    setOptionPosition(stringFromUnknown(selectedNode.config.optionPosition) || '1')
  }, [result?.cssSelector, result?.xpath, selectedNode.id])

  const applyPatch: WorkflowNodeConfig = {
    formAction: action,
    type: formType,
    valueSource,
    value,
    valueVariableName,
    emailSessionKey,
    smsSessionKey,
    selected,
    clearValue,
    splitValueAcrossElements,
    selectOptionBy,
    optionPosition,
  }

  return (
    <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] p-4">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <div className="text-sm font-semibold text-[var(--color-text-primary)]">表单控件拾取配置</div>
          <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">自动识别 input、select、textarea、checkbox、radio，回填选择器、控件类型和值。</div>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Badge variant={selector ? 'success' : 'warning'}>{selector ? selectorKindText(findBy) : '未配置'}</Badge>
          <Badge variant={isFormList || isFormControl ? 'success' : 'warning'}>{isFormList ? `表单范围 · ${detectedControls.length} 个控件` : isFormControl ? '表单控件' : '可能不是表单控件'}</Badge>
        </div>
      </div>

      {detectedControls.length > 0 ? (
        <div className="mt-4 rounded-lg border border-[var(--color-accent)]/40 bg-[var(--color-accent)]/5 p-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div>
              <div className="text-sm font-semibold text-[var(--color-text-primary)]">已识别表单控件</div>
              <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">列表拾取会自动识别输入框、下拉框、复选框和单选框；可逐行选择，也可一键全选后回填。</div>
              <div className="mt-1 text-xs text-[var(--color-text-muted)]">复选框/开关支持同时选择多个；单选框按 name 分组，同组运行时以最后一个“选择此项”的控件为准。</div>
            </div>
            <div className="flex items-center gap-2">
              <Button size="sm" variant="ghost" onClick={() => setSelectedControlKeys([])} disabled={selectedControlKeys.length === 0}>清空选择</Button>
              <Button size="sm" variant="secondary" onClick={() => setSelectedControlKeys(detectedControls.map((control, index) => selectorFormControlKey(control, index)))} disabled={selectedControlKeys.length === detectedControls.length}>全选</Button>
              <Badge variant="info">已选 {selectedControlKeys.length} / {detectedControls.length}</Badge>
              <Button size="sm" variant="primary" onClick={() => void onApplyControlList(detectedControls.filter((control, index) => selectedControlKeys.includes(selectorFormControlKey(control, index))))} disabled={busy || selectedControlKeys.length === 0}>
                <Save className="h-3.5 w-3.5" />
                回填选中控件
              </Button>
            </div>
          </div>
          <div className="mt-3 grid gap-2 lg:grid-cols-2">
            {detectedControls.map((control, index) => {
              const key = selectorFormControlKey(control, index)
              const selectedByUser = selectedControlKeys.includes(key)
              const meta = recordFromUnknown(control)
              const type = selectorFormControlTypeFromConfig(meta.suggestedType || meta.controlType || meta.type)
              const label = firstNonEmptyText(meta.labelText, meta.name, meta.placeholder, meta.text, `控件 ${index + 1}`)
              const isCheckable = type === 'checkbox' || type === 'radio'
              const currentChecked = configToBool(meta.checked)
              const groupName = type === 'radio' ? stringFromUnknown(meta.name) : ''
              return (
                <button key={key} type="button" aria-pressed={selectedByUser} className={["flex items-start gap-2 rounded-md border p-2 text-left transition-colors", selectedByUser ? 'border-[var(--color-accent)] bg-[var(--color-bg-surface)]' : 'border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] text-[var(--color-text-muted)]'].join(' ')} onClick={() => setSelectedControlKeys(current => current.includes(key) ? current.filter(item => item !== key) : [...current, key])}>
                  <span className={["mt-0.5 flex h-4 w-4 shrink-0 items-center justify-center rounded border", selectedByUser ? 'border-[var(--color-accent)] bg-[var(--color-accent)] text-[var(--color-accent-foreground)]' : 'border-[var(--color-border-default)]'].join(' ')}>
                    {selectedByUser ? <CheckCircle2 className="h-3 w-3" /> : null}
                  </span>
                  <span className="min-w-0 flex-1">
                    <span className="flex flex-wrap items-center gap-1.5">
                      <span className={["truncate text-xs font-medium", selectedByUser ? 'text-[var(--color-text-primary)]' : 'text-[var(--color-text-muted)]'].join(' ')}>{label}</span>
                      <Badge size="sm" variant="default">{type === 'select' ? '下拉框' : type === 'checkbox' ? '复选框' : type === 'radio' ? '单选框' : '输入框'}</Badge>
                    </span>
                    <code className="mt-1 block truncate text-[11px] text-[var(--color-text-muted)]" title={stringFromUnknown(meta.selector)}>{stringFromUnknown(meta.selector) || '-'}</code>
                    <span className="mt-1 block truncate text-[11px] text-[var(--color-text-muted)]">当前值：{String(meta.currentValue ?? meta.text ?? '-')}</span>
                    {isCheckable ? <span className="mt-1 block text-[11px] text-[var(--color-text-muted)]">当前状态：{currentChecked ? '已选中' : '未选中'}{groupName ? ` · 单选组：${groupName}` : ''}</span> : null}
                  </span>
                </button>
              )
            })}
          </div>
        </div>
      ) : isFormList ? (
        <div role="status" className="mt-4 rounded-lg border border-[var(--color-warning)]/30 bg-[var(--color-warning)]/10 p-3 text-sm text-[var(--color-text-secondary)]">
          {formStatusText}
        </div>
      ) : null}

      <div className="mt-4 grid gap-3 xl:grid-cols-[minmax(0,0.9fr)_minmax(0,1.1fr)]">
        <div className="space-y-3 rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3">
          <div>
            <div className="text-xs font-medium text-[var(--color-text-secondary)]">控件选择器</div>
            <Input className="mt-2" value={selector} readOnly placeholder="拾取后写入 selector" />
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <Button size="sm" variant="secondary" onClick={onPickElement} disabled={busy}>
              <MousePointer2 className="h-3.5 w-3.5" />
              开始拾取
            </Button>
            <Button size="sm" variant="secondary" onClick={onPickList} disabled={busy}>
              <Table2 className="h-3.5 w-3.5" />
              列表拾取表单
            </Button>
            <Button size="sm" variant="primary" onClick={() => void onApplyToNode(applyPatch)} disabled={busy}>
              <Save className="h-3.5 w-3.5" />
              回填表单配置
            </Button>
          </div>
          <div className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] px-3 py-2 text-xs leading-5 text-[var(--color-text-muted)]">
            {formStatusText}
          </div>
          <div className="grid gap-2 text-xs sm:grid-cols-2">
            <SelectorInfoTile label="标签" value={selectorFormMetaText(formMeta, 'tagName') || stringFromUnknown(result?.tagName) || '-'} />
            <SelectorInfoTile label="类型" value={selectorFormMetaText(formMeta, 'inputType') || inferredType} />
            <SelectorInfoTile label="名称" value={selectorFormMetaText(formMeta, 'name') || '-'} />
            <SelectorInfoTile label="占位/标签" value={selectorFormMetaText(formMeta, 'placeholder') || selectorFormMetaText(formMeta, 'labelText') || '-'} />
            <SelectorInfoTile label="当前值" value={String(currentValue === '' ? '-' : currentValue)} />
            <SelectorInfoTile label="状态" value={isEditable ? '可编辑' : '禁用或只读'} />
          </div>
        </div>

        <div className="space-y-3 rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3">
          <div className="grid gap-3 md:grid-cols-2">
            <FormItem label="表单动作">
              <Select
                value={action}
                onChange={event => setAction(event.target.value as SelectorFormAction)}
                options={[
                  { value: 'set', label: '写入/选择表单值' },
                  { value: 'get', label: '读取表单值' },
                ]}
              />
            </FormItem>
            <FormItem label="控件类型">
              <Select
                value={formType}
                onChange={event => setFormType(event.target.value as SelectorFormControlType)}
                options={[
                  { value: 'text-field', label: '文本输入 / textarea / contenteditable' },
                  { value: 'select', label: '下拉选择 select' },
                  { value: 'checkbox', label: '复选框 checkbox' },
                  { value: 'radio', label: '单选框 radio' },
                ]}
                disabled={action === 'get'}
              />
            </FormItem>
          </div>

          {action === 'get' ? (
            <div className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] px-3 py-2 text-xs leading-5 text-[var(--color-text-muted)]">
              回填后会启用“获取表单值”，默认写入数据列。当前预览值：{String(currentValue === '' ? '空' : currentValue)}
            </div>
          ) : formType === 'checkbox' || formType === 'radio' ? (
            <FormItem label={formType === 'radio' ? '目标状态（单选组）' : '目标状态'} hint={formType === 'radio' ? '选择此项会触发真实点击；保持当前不会尝试取消原生单选组。' : '运行时会触发真实点击，并同步 input/change 事件。'}>
              <Select
                value={selected ? 'true' : 'false'}
                onChange={event => setSelected(event.target.value === 'true')}
                options={formType === 'radio' ? [
                  { value: 'true', label: '选择此项' },
                  { value: 'false', label: '保持当前选择' },
                ] : [
                  { value: 'true', label: '选中' },
                  { value: 'false', label: '取消选中' },
                ]}
              />
            </FormItem>
          ) : formType === 'select' ? (
            <div className="space-y-3">
              <div className="grid gap-3 md:grid-cols-2">
                <FormItem label="输入值来源">
                  <Select value={valueSource} onChange={event => setValueSource(event.target.value)} options={formValueSourceOptions} />
                </FormItem>
                <FormItem label="选择方式">
                  <Select
                    value={selectOptionBy}
                    onChange={event => setSelectOptionBy(normalizeFormSelectOptionBy(event.target.value))}
                    options={[
                      { value: 'value', label: '按 value' },
                      { value: 'text', label: '按文本' },
                      { value: 'first', label: '第一个选项' },
                      { value: 'last', label: '最后一个选项' },
                      { value: 'position', label: '按位置' },
                    ]}
                  />
                </FormItem>
                {selectOptionBy === 'position' ? (
                  <FormItem label="选项位置">
                    <Input value={optionPosition} onChange={event => setOptionPosition(event.target.value)} placeholder="从 1 开始" />
                  </FormItem>
                ) : selectOptionBy === 'first' || selectOptionBy === 'last' || valueSource !== 'text' ? null : (
                  <FormItem label={selectOptionBy === 'text' ? '目标文本' : '目标 value'}>
                    {valueSelectOptions.length > 0 ? (
                      <Select value={value} onChange={event => setValue(event.target.value)} options={valueSelectOptions} />
                    ) : (
                      <Input value={value} onChange={event => setValue(event.target.value)} placeholder={selectOptionBy === 'text' ? '选项文本' : '选项 value'} />
                    )}
                  </FormItem>
                )}
              </div>
              {valueSource === 'variable' ? (
                <FormItem label="来源变量名">
                  <Input value={valueVariableName} onChange={event => setValueVariableName(event.target.value)} placeholder="变量名" />
                </FormItem>
              ) : valueSource === 'sms-number' || valueSource === 'sms-code' ? (
                <FormItem label="手机验证码会话 Key">
                  <Input value={smsSessionKey} onChange={event => setSmsSessionKey(event.target.value)} placeholder="留空继承最近上游手机验证码会话" />
                </FormItem>
              ) : valueSource === 'email-address' || valueSource === 'email-code' ? (
                <FormItem label="邮箱会话 Key">
                  <Input value={emailSessionKey} onChange={event => setEmailSessionKey(event.target.value)} placeholder="默认留空使用最近邮箱节点" />
                </FormItem>
              ) : null}
              <div className="max-h-40 overflow-auto rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-2 text-xs">
                {formOptions.length === 0 ? (
                  <div className="px-1 py-2 text-[var(--color-text-muted)]">当前拾取结果没有 select 选项预览。</div>
                ) : formOptions.map(option => (
                  <button
                    key={`${option.index}-${option.value}-${option.text}`}
                    type="button"
                    className="flex w-full items-center justify-between gap-2 rounded px-2 py-1.5 text-left hover:bg-[var(--color-bg-muted)]"
                    onClick={() => setValue(selectOptionBy === 'text' ? option.text : option.value)}
                  >
                    <span className="min-w-0 truncate text-[var(--color-text-secondary)]">{option.index}. {option.text || option.value || '空选项'}</span>
                    <span className="shrink-0 text-[var(--color-text-muted)]">{option.selected ? '当前' : option.disabled ? '禁用' : option.value}</span>
                  </button>
                ))}
              </div>
            </div>
          ) : (
            <div className="space-y-3">
              <FormItem label="输入值来源">
                <Select value={valueSource} onChange={event => setValueSource(event.target.value)} options={formValueSourceOptions} />
              </FormItem>
              {valueSource === 'variable' ? (
                <FormItem label="来源变量名">
                  <Input value={valueVariableName} onChange={event => setValueVariableName(event.target.value)} placeholder="变量名" />
                </FormItem>
              ) : valueSource === 'sms-number' || valueSource === 'sms-code' ? (
                <FormItem label="手机验证码会话 Key">
                  <Input value={smsSessionKey} onChange={event => setSmsSessionKey(event.target.value)} placeholder="留空继承最近上游手机验证码会话" />
                </FormItem>
              ) : valueSource === 'email-address' || valueSource === 'email-code' ? (
                <FormItem label="邮箱会话 Key">
                  <Input value={emailSessionKey} onChange={event => setEmailSessionKey(event.target.value)} placeholder="默认留空使用最近邮箱节点" />
                </FormItem>
              ) : (
                <FormItem label="输入值">
                  <Textarea
                    rows={4}
                    value={value}
                    onChange={event => setValue(event.target.value)}
                    placeholder="要写入表单的文本，支持变量表达式"
                    onDragOver={event => event.preventDefault()}
                    onDrop={event => {
                      event.preventDefault()
                      const token = event.dataTransfer.getData('text/plain')
                      if (token) setValue(current => appendTemplateToken(current, token))
                    }}
                  />
                </FormItem>
              )}
              <FormItem label="逐字符填入多个输入框">
                <Select value={splitValueAcrossElements ? 'true' : 'false'} onChange={event => setSplitValueAcrossElements(event.target.value === 'true')} options={booleanOptions} />
              </FormItem>
              <FormItem label="输入前清空">
                <Select value={clearValue ? 'true' : 'false'} onChange={event => setClearValue(event.target.value === 'true')} options={booleanOptions} />
              </FormItem>
            </div>
          )}

          <div className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] px-3 py-2 text-xs leading-5 text-[var(--color-text-muted)]">
            {formType === 'select' && selectedOption ? `当前选项：${selectedOption.text || selectedOption.value}` : '回填后会同步保存当前拾取快照，便于后续 selector 修复和运行日志定位。'}
          </div>
        </div>
      </div>
    </div>
  )
}

export { SelectorFormsPanel }
