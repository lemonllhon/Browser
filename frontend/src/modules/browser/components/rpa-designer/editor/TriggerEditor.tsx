import { useState } from 'react'
import { Plus, Trash2 } from 'lucide-react'
import { Button, FormItem, Input, Textarea, toast } from '../../../../../shared/components'
import { RpaSelect as Select } from '../ui/RpaSelect'
import { RpaDatePicker, RpaTimePicker } from '../ui/RpaDateTimeControls'
import { clamp, cloneConfig, configArray, configToBool, configToText } from '../model/configValue'
import { makeShortID } from '../model/ids'
import type { WorkflowNode, WorkflowNodeConfig, WorkflowParameterItem, WorkflowTriggerItem } from '../model/types'
import { normalizeWorkflowTrigger, weekDays, workflowTriggerTypes } from '../plans/planSupport'
import { booleanOptions } from './fieldModel'
import {
  contextMenuTypes,
  defaultParameterData,
  defaultParameterValue,
  normalizeSpecificDays,
  normalizeWorkflowParameter,
  toggleArrayValue,
  toggleSpecificDay,
  workflowParameterTypes,
} from './triggerModel'

export function TriggerBlockEditor({
  node,
  onUpdateConfig,
}: {
  node: WorkflowNode
  onUpdateConfig: (key: string, value: unknown) => void
}) {
  const [triggerTypeToAdd, setTriggerTypeToAdd] = useState(workflowTriggerTypes[0]?.value || 'interval')
  const triggers = configArray<WorkflowTriggerItem>(node.config.triggers).map(normalizeWorkflowTrigger)
  const parameters = configArray<WorkflowParameterItem>(node.config.parameters).map(normalizeWorkflowParameter)
  const preferParamsInTab = configToBool(node.config.preferParamsInTab)

  function saveTriggers(nextTriggers: WorkflowTriggerItem[]) {
    onUpdateConfig('triggers', nextTriggers)
  }

  function saveParameters(nextParameters: WorkflowParameterItem[]) {
    onUpdateConfig('parameters', nextParameters)
  }

  function addTrigger() {
    const meta = workflowTriggerTypes.find(item => item.value === triggerTypeToAdd) || workflowTriggerTypes[0]
    if (!meta) return
    if (meta.onlyOne && triggers.some(trigger => trigger.type === meta.value)) {
      toast.info('该触发类型只能添加一次')
      return
    }
    saveTriggers([...triggers, {
      id: makeShortID('trigger'),
      type: meta.value,
      data: cloneConfig(meta.data),
    }])
  }

  function updateTrigger(index: number, patch: WorkflowNodeConfig | null) {
    saveTriggers(triggers.map((trigger, triggerIndex) => triggerIndex === index
      ? { ...trigger, data: patch === null ? null : { ...(trigger.data || {}), ...patch } }
      : trigger))
  }

  function deleteTrigger(index: number) {
    saveTriggers(triggers.filter((_, triggerIndex) => triggerIndex !== index))
  }

  function addParameter() {
    saveParameters([...parameters, {
      name: 'param',
      type: 'string',
      description: '',
      defaultValue: '',
      placeholder: '文本',
      data: { required: false, masks: [], useMask: false, unmaskValue: false },
    }])
  }

  function updateParameter(index: number, patch: Partial<WorkflowParameterItem>) {
    saveParameters(parameters.map((parameter, parameterIndex) => parameterIndex === index
      ? normalizeWorkflowParameter({ ...parameter, ...patch })
      : parameter))
  }

  function deleteParameter(index: number) {
    saveParameters(parameters.filter((_, parameterIndex) => parameterIndex !== index))
  }

  return (
    <div className="space-y-4">
      <section className="rounded-lg border border-[var(--color-border-muted)] p-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <div className="text-sm font-semibold text-[var(--color-text-primary)]">编辑触发器</div>
            <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">{triggers.length} 个触发器</div>
          </div>
          <div className="flex items-center gap-2">
            <Select
              className="h-8 min-w-[150px] text-xs"
              value={triggerTypeToAdd}
              onChange={event => setTriggerTypeToAdd(event.target.value)}
              options={workflowTriggerTypes.map(item => ({ value: item.value, label: item.label }))}
            />
            <Button size="sm" variant="secondary" onClick={addTrigger}>
              <Plus className="h-3.5 w-3.5" />
              添加触发器
            </Button>
          </div>
        </div>

        <div className="mt-3 space-y-2">
          {triggers.length === 0 ? (
            <div className="rounded-lg border border-dashed border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] px-3 py-6 text-center text-sm text-[var(--color-text-muted)]">
              暂无触发器
            </div>
          ) : triggers.map((trigger, index) => {
            const triggerLabel = workflowTriggerTypes.find(item => item.value === trigger.type)?.label || trigger.type
            return (
              <div key={trigger.id || `${trigger.type}-${index}`} className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)]">
                <div className="flex items-center justify-between gap-3 border-b border-[var(--color-border-muted)] px-3 py-2">
                  <div className="min-w-0">
                    <div className="truncate text-sm font-medium text-[var(--color-text-primary)]">{triggerLabel}</div>
                    <div className="truncate font-mono text-[10px] text-[var(--color-text-muted)]">{trigger.type}</div>
                  </div>
                  <Button size="sm" variant="ghost" className="text-[var(--color-error)] hover:text-[var(--color-error)]" onClick={() => deleteTrigger(index)}>
                    <Trash2 className="h-3.5 w-3.5" />
                    删除
                  </Button>
                </div>
                <div className="p-3">
                  <WorkflowTriggerForm
                    trigger={trigger}
                    onChange={patch => updateTrigger(index, patch)}
                  />
                </div>
              </div>
            )
          })}
        </div>
      </section>

      <section className="rounded-lg border border-[var(--color-border-muted)] p-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <div className="text-sm font-semibold text-[var(--color-text-primary)]">参数</div>
            <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">{parameters.length} 个参数</div>
          </div>
          <div className="flex items-center gap-2">
            <Select
              className="h-8 min-w-[140px] text-xs"
              value={preferParamsInTab ? 'true' : 'false'}
              onChange={event => onUpdateConfig('preferParamsInTab', event.target.value === 'true')}
              options={[
                { value: 'false', label: '优先弹框' },
                { value: 'true', label: '优先页面内' },
              ]}
            />
            <Button size="sm" variant="secondary" onClick={addParameter}>
              <Plus className="h-3.5 w-3.5" />
              添加参数
            </Button>
          </div>
        </div>

        <div className="mt-3 space-y-3">
          {parameters.length === 0 ? (
            <div className="rounded-lg border border-dashed border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] px-3 py-6 text-center text-sm text-[var(--color-text-muted)]">
              暂无参数
            </div>
          ) : parameters.map((parameter, index) => (
            <div key={`${parameter.name}-${index}`} className="rounded-lg border border-[var(--color-border-muted)] p-3">
              <div className="grid items-end gap-3 md:grid-cols-[minmax(0,1fr)_150px_minmax(0,1fr)]">
                <FormItem label="名称">
                  <Input value={parameter.name} onChange={event => updateParameter(index, { name: event.target.value.replace(/\s/g, '_') })} />
                </FormItem>
                <FormItem label="类型">
                  <Select
                    value={parameter.type}
                    onChange={event => updateParameter(index, { type: event.target.value, data: defaultParameterData(event.target.value) })}
                    options={workflowParameterTypes.map(item => ({ value: item.value, label: item.label }))}
                  />
                </FormItem>
                <FormItem label="占位提示">
                  <Input value={parameter.placeholder} onChange={event => updateParameter(index, { placeholder: event.target.value })} />
                </FormItem>
              </div>
              <div className="mt-3 grid items-end gap-3 md:grid-cols-[minmax(0,1fr)_130px]">
                <FormItem label="默认值">
                  {parameter.type === 'checkbox' ? (
                    <Select
                      value={configToBool(parameter.defaultValue) ? 'true' : 'false'}
                      onChange={event => updateParameter(index, { defaultValue: event.target.value === 'true' })}
                      options={booleanOptions}
                    />
                  ) : (
                    <Input
                      value={configToText(parameter.defaultValue)}
                      type={parameter.type === 'number' ? 'number' : 'text'}
                      onChange={event => updateParameter(index, { defaultValue: parameter.type === 'number' ? Number(event.target.value || 0) : event.target.value })}
                    />
                  )}
                </FormItem>
                <FormItem label="是否必填">
                  <Select
                    value={configToBool(parameter.data?.required) ? 'true' : 'false'}
                    onChange={event => updateParameter(index, { data: { ...parameter.data, required: event.target.value === 'true' } })}
                    options={booleanOptions}
                  />
                </FormItem>
              </div>
              <div className="mt-3 grid items-end gap-3 md:grid-cols-[minmax(0,1fr)_90px]">
                <FormItem label="说明">
                  <Textarea value={parameter.description} rows={2} onChange={event => updateParameter(index, { description: event.target.value })} />
                </FormItem>
                <div className="flex items-end">
                  <Button size="sm" variant="ghost" className="h-9 text-[var(--color-error)] hover:text-[var(--color-error)]" onClick={() => deleteParameter(index)}>
                    <Trash2 className="h-3.5 w-3.5" />
                    删除
                  </Button>
                </div>
              </div>
            </div>
          ))}
        </div>
      </section>
    </div>
  )
}

export function WorkflowTriggerForm({
  trigger,
  onChange,
}: {
  trigger: WorkflowTriggerItem
  onChange: (patch: WorkflowNodeConfig | null) => void
}) {
  const data = trigger.data || {}

  if (trigger.type === 'interval') {
    const fixedDelay = configToBool(data.fixedDelay)
    return (
      <div className="grid items-end gap-3 md:grid-cols-3">
        <FormItem label="间隔秒数">
          <Input type="number" min={1} max={360} value={configToText(data.interval || 60)} onChange={event => onChange({ interval: clamp(Number(event.target.value || 1), 1, 360) })} />
        </FormItem>
        {!fixedDelay ? (
          <FormItem label="随机延迟秒数">
            <Input type="number" min={0} max={20} value={configToText(data.delay || 5)} onChange={event => onChange({ delay: clamp(Number(event.target.value || 0), 0, 20) })} />
          </FormItem>
        ) : null}
        <FormItem label="固定延迟">
          <Select
            value={fixedDelay ? 'true' : 'false'}
            onChange={event => onChange({ fixedDelay: event.target.value === 'true' })}
            options={booleanOptions}
          />
        </FormItem>
      </div>
    )
  }

  if (trigger.type === 'cron-job') {
    return (
      <FormItem label="Cron 表达式">
        <Input value={configToText(data.expression)} placeholder="0 15 10 ? * *" onChange={event => onChange({ expression: event.target.value })} />
      </FormItem>
    )
  }

  if (trigger.type === 'context-menu') {
    const selectedTypes = configArray<string>(data.contextTypes)
    return (
      <div className="space-y-3">
        <FormItem label="右键菜单名称">
          <Input value={configToText(data.contextMenuName)} onChange={event => onChange({ contextMenuName: event.target.value })} />
        </FormItem>
        <div>
          <div className="mb-2 text-xs font-medium text-[var(--color-text-muted)]">显示位置</div>
          <div className="flex flex-wrap gap-2">
            {contextMenuTypes.map(type => (
              <ToggleChip
                key={type.value}
                active={selectedTypes.includes(type.value)}
                label={type.label}
                onClick={() => onChange({ contextTypes: toggleArrayValue(selectedTypes, type.value) })}
              />
            ))}
          </div>
        </div>
      </div>
    )
  }

  if (trigger.type === 'date') {
    return (
      <div className="grid items-end gap-3 md:grid-cols-2">
        <FormItem label="日期">
          <RpaDatePicker value={configToText(data.date)} onChange={event => onChange({ date: event.target.value })} />
        </FormItem>
        <FormItem label="时间">
          <RpaTimePicker withSeconds value={configToText(data.time || '00:00')} onChange={event => onChange({ time: event.target.value || '00:00' })} />
        </FormItem>
      </div>
    )
  }

  if (trigger.type === 'specific-day') {
    const days = normalizeSpecificDays(data.days)
    return (
      <div className="space-y-3">
        <div>
          <div className="mb-2 text-xs font-medium text-[var(--color-text-muted)]">星期</div>
          <div className="flex flex-wrap gap-2">
            {weekDays.map(day => (
              <ToggleChip
                key={day.value}
                active={days.some(item => item.id === day.value)}
                label={day.label}
                onClick={() => onChange({ days: toggleSpecificDay(days, day.value, configToText(data.time || '00:00')) })}
              />
            ))}
          </div>
        </div>
        <FormItem label="时间">
          <RpaTimePicker withSeconds value={configToText(data.time || '00:00')} onChange={event => onChange({ time: event.target.value || '00:00' })} />
        </FormItem>
      </div>
    )
  }

  if (trigger.type === 'visit-web') {
    return (
      <div className="space-y-3">
        <FormItem label="网址">
          <Input value={configToText(data.url)} onChange={event => onChange({ url: event.target.value })} />
        </FormItem>
        <div className="grid items-end gap-3 md:grid-cols-2">
          <FormItem label="使用正则">
            <Select
              value={configToBool(data.isUrlRegex) ? 'true' : 'false'}
              onChange={event => onChange({ isUrlRegex: event.target.value === 'true' })}
              options={booleanOptions}
            />
          </FormItem>
          <FormItem label="支持 SPA 页面">
            <Select
              value={configToBool(data.supportSPA) ? 'true' : 'false'}
              onChange={event => onChange({ supportSPA: event.target.value === 'true' })}
              options={booleanOptions}
            />
          </FormItem>
        </div>
      </div>
    )
  }

  if (trigger.type === 'keyboard-shortcut') {
    return (
      <div className="grid items-end gap-3 md:grid-cols-[minmax(0,1fr)_180px]">
        <FormItem label="快捷键">
          <Input value={configToText(data.shortcut)} placeholder="Ctrl+Shift+K" onChange={event => onChange({ shortcut: event.target.value })} />
        </FormItem>
        <FormItem label="输入框内生效">
          <Select
            value={configToBool(data.activeInInput) ? 'true' : 'false'}
            onChange={event => onChange({ activeInInput: event.target.value === 'true' })}
            options={booleanOptions}
          />
        </FormItem>
      </div>
    )
  }

  return (
    <div className="rounded-lg bg-[var(--color-bg-secondary)] px-3 py-3 text-xs text-[var(--color-text-muted)]">
      无附加配置
    </div>
  )
}

export function ToggleChip({ active, label, onClick }: { active: boolean; label: string; onClick: () => void }) {
  return (
    <button
      type="button"
      className={[
        'rounded-md border px-2.5 py-1 text-xs transition-colors',
        active
          ? 'border-[var(--color-accent)] bg-[var(--color-accent-muted)] text-[var(--color-accent)]'
          : 'border-[var(--color-border-muted)] text-[var(--color-text-secondary)] hover:bg-[var(--color-bg-muted)]',
      ].join(' ')}
      onClick={event => {
        event.stopPropagation()
        onClick()
      }}
    >
      {label}
    </button>
  )
}

export function WorkflowParametersField({
  value,
  onChange,
}: {
  value: unknown
  onChange: (value: WorkflowParameterItem[]) => void
}) {
  const parameters = configArray<WorkflowParameterItem>(value).map(normalizeWorkflowParameter)

  function addParameter() {
    onChange([...parameters, {
      name: 'param',
      type: 'string',
      description: '',
      defaultValue: '',
      placeholder: '文本',
      data: defaultParameterData('string'),
    }])
  }

  function updateParameter(index: number, patch: Partial<WorkflowParameterItem>) {
    onChange(parameters.map((parameter, parameterIndex) => parameterIndex === index
      ? normalizeWorkflowParameter({ ...parameter, ...patch })
      : parameter))
  }

  function deleteParameter(index: number) {
    onChange(parameters.filter((_, parameterIndex) => parameterIndex !== index))
  }

  return (
    <div className="space-y-2 md:col-span-2">
      {parameters.length === 0 ? (
        <div className="rounded-lg border border-dashed border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] px-3 py-4 text-center text-xs text-[var(--color-text-muted)]">
          暂无参数
        </div>
      ) : parameters.map((parameter, index) => (
        <div key={`${parameter.name}-${index}`} className="rounded-lg border border-[var(--color-border-muted)] p-3">
          <div className="grid items-center gap-2 md:grid-cols-[minmax(0,1fr)_140px]">
            <Input value={parameter.name} placeholder="参数名称" onChange={event => updateParameter(index, { name: event.target.value.replace(/\s/g, '_') })} />
            <Select
              value={parameter.type}
              onChange={event => updateParameter(index, { type: event.target.value, data: defaultParameterData(event.target.value), defaultValue: defaultParameterValue(event.target.value) })}
              options={workflowParameterTypes.map(item => ({ value: item.value, label: item.label }))}
            />
          </div>
          <div className="mt-2 grid items-center gap-2 md:grid-cols-2">
            <Input value={parameter.placeholder} placeholder="占位提示" onChange={event => updateParameter(index, { placeholder: event.target.value })} />
            {parameter.type === 'checkbox' ? (
              <Select
                value={configToBool(parameter.defaultValue) ? 'true' : 'false'}
                onChange={event => updateParameter(index, { defaultValue: event.target.value === 'true' })}
                options={[
                  { value: 'false', label: '默认否' },
                  { value: 'true', label: '默认是' },
                ]}
              />
            ) : (
              <Input
                value={configToText(parameter.defaultValue)}
                type={parameter.type === 'number' ? 'number' : 'text'}
                placeholder="默认值"
                onChange={event => updateParameter(index, { defaultValue: parameter.type === 'number' ? Number(event.target.value || 0) : event.target.value })}
              />
            )}
          </div>
          <div className="mt-2 grid items-end gap-2 md:grid-cols-[minmax(0,1fr)_110px_80px]">
            <Textarea value={parameter.description} rows={2} placeholder="说明" onChange={event => updateParameter(index, { description: event.target.value })} />
            <Select
              value={configToBool(parameter.data?.required) ? 'true' : 'false'}
              onChange={event => updateParameter(index, { data: { ...parameter.data, required: event.target.value === 'true' } })}
              options={[
                { value: 'false', label: '可选' },
                { value: 'true', label: '必填' },
              ]}
            />
            <Button size="sm" variant="ghost" className="h-9 text-[var(--color-error)] hover:text-[var(--color-error)]" onClick={() => deleteParameter(index)}>
              <Trash2 className="h-3.5 w-3.5" />
              删除
            </Button>
          </div>
        </div>
      ))}
      <Button size="sm" variant="secondary" onClick={addParameter}>
        <Plus className="h-3.5 w-3.5" />
        添加参数
      </Button>
    </div>
  )
}
