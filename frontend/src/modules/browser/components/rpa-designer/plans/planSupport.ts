import type { ProtoRpaDesignerPlan, ProtoRpaSchedulerTargetState } from '../../../../../shared/backend/client'
import { clamp, cloneConfig, configArray, configToBool, configToText, isPlainObject, numberFromUnknown, toConfigRecord } from '../model/configValue'
import { makeNodeID, makeShortID } from '../model/ids'
import type { WorkflowDefinition, WorkflowNode, WorkflowNodeConfig, WorkflowTriggerItem } from '../model/types'
import type { DesignerPlanForm, DesignerPlanTriggerType } from './types'

export const designerPlanTriggerOptions: Array<{ value: DesignerPlanTriggerType; label: string }> = [
  { value: 'interval', label: '间隔计划' },
  { value: 'cron-job', label: 'Cron 定时' },
  { value: 'date', label: '指定日期' },
  { value: 'specific-day', label: '指定星期' },
]

export const weekDays = [
  { value: 0, label: '周日' },
  { value: 1, label: '周一' },
  { value: 2, label: '周二' },
  { value: 3, label: '周三' },
  { value: 4, label: '周四' },
  { value: 5, label: '周五' },
  { value: 6, label: '周六' },
]

export function createDesignerPlanTriggerDefaults(triggerType: DesignerPlanTriggerType): Partial<DesignerPlanForm> {
  if (triggerType === 'cron-job') return { expression: '0 9 * * 1-5', date: '', time: '09:00', days: [1, 2, 3, 4, 5] }
  if (triggerType === 'date') return { date: '', time: '09:00', expression: '', days: [1, 2, 3, 4, 5] }
  if (triggerType === 'specific-day') return { days: [1, 2, 3, 4, 5], time: '09:00', expression: '', date: '' }
  return { interval: 60, delay: 0, fixedDelay: false, expression: '', date: '', time: '09:00', days: [1, 2, 3, 4, 5] }
}

export function isDesignerPlanTriggerType(value: unknown): value is DesignerPlanTriggerType {
  return typeof value === 'string' && designerPlanTriggerOptions.some(option => option.value === value)
}

export function workflowTriggerFromDesignerPlan(plan: ProtoRpaDesignerPlan): WorkflowTriggerItem {
  const trigger = plan.trigger || {}
  return {
    id: designerPlanTriggerId(plan.planId),
    type: normalizeDesignerPlanTriggerType(plan.triggerType),
    data: {
      ...workflowTriggerDataFromDesignerPlan(plan.triggerType, trigger),
      designerPlanId: plan.planId,
      designerPlanName: plan.name,
      designerPlanStatus: plan.planStatus,
    },
  }
}

export function syncDesignerPlansToTriggerDefinition(definition: WorkflowDefinition, plans: ProtoRpaDesignerPlan[], triggerDefaultConfig: WorkflowNodeConfig): WorkflowDefinition {
  const planTriggers = plans.map(workflowTriggerFromDesignerPlan)
  return updateTriggerNodeTriggers(definition, currentTriggers => [
    ...currentTriggers.filter(trigger => !isDesignerPlanSyncedTrigger(trigger)),
    ...planTriggers,
  ], triggerDefaultConfig)
}

export function updateTriggerNodeTriggers(definition: WorkflowDefinition, updater: (currentTriggers: WorkflowTriggerItem[]) => WorkflowTriggerItem[], triggerDefaultConfig: WorkflowNodeConfig): WorkflowDefinition {
  const triggerIndex = definition.nodes.findIndex(node => node.type === 'trigger')
  if (triggerIndex === -1) {
    const triggerNode: WorkflowNode = {
      id: makeNodeID('trigger'),
      type: 'trigger',
      label: '触发器',
      x: 120,
      y: 160,
      config: {
        ...cloneConfig(triggerDefaultConfig),
        triggers: updater([]),
      },
    }
    return {
      ...definition,
      nodes: [triggerNode, ...definition.nodes],
    }
  }
  return {
    ...definition,
    nodes: definition.nodes.map((node, index) => {
      if (index !== triggerIndex) return node
      const currentTriggers = configArray<WorkflowTriggerItem>(node.config.triggers).map(normalizeWorkflowTrigger)
      return {
        ...node,
        config: {
          ...node.config,
          triggers: updater(currentTriggers),
        },
      }
    }),
  }
}

export function schedulerStatesForDesignerPlans(states: ProtoRpaSchedulerTargetState[]): Record<string, ProtoRpaSchedulerTargetState> {
  return Object.fromEntries(
    states
      .filter(state => state.targetType === 'designer-plan' && state.targetId)
      .map(state => [state.targetId, state]),
  )
}

export function normalizeDesignerPlanTriggerType(value: string): DesignerPlanTriggerType {
  return designerPlanTriggerOptions.some(option => option.value === value) ? value as DesignerPlanTriggerType : 'interval'
}

export function dateFromDesignerPlanDateTime(dateText: string, timeText: string): Date | null {
  const dateParts = dateText.trim().split('-').map(part => Number(part))
  if (dateParts.length !== 3 || dateParts.some(part => !Number.isFinite(part))) return null
  const [year, month, day] = dateParts
  const [hour, minute] = parseDesignerPlanTime(timeText)
  const date = new Date(year, month - 1, day, hour, minute, 0, 0)
  if (date.getFullYear() !== year || date.getMonth() !== month - 1 || date.getDate() !== day) return null
  return date
}

export function parseDesignerPlanTime(timeText: string): [number, number] {
  const parts = timeText.trim().split(':').map(part => Number(part))
  const hour = clamp(parts[0] ?? 0, 0, 23)
  const minute = clamp(parts[1] ?? 0, 0, 59)
  return [hour, minute]
}

export function parseDesignerCronField(value: string, min: number, max: number): number[] | null {
  const text = value.trim()
  if (!text) return null
  const out = new Set<number>()
  const pushRange = (start: number, end: number, step = 1) => {
    if (!Number.isFinite(start) || !Number.isFinite(end) || step <= 0) return false
    if (start < min || end > max || start > end) return false
    for (let item = start; item <= end; item += step) out.add(item)
    return true
  }
  for (const part of text.split(',')) {
    const [rangePart, stepPart] = part.split('/')
    const step = stepPart ? Number(stepPart) : 1
    if (rangePart === '*') {
      if (!pushRange(min, max, step)) return null
      continue
    }
    if (rangePart.includes('-')) {
      const [start, end] = rangePart.split('-').map(item => Number(item))
      if (!pushRange(start, end, step)) return null
      continue
    }
    const single = Number(rangePart)
    if (!pushRange(single, single, step)) return null
  }
  return out.size > 0 ? Array.from(out).sort((left, right) => left - right) : null
}

export function normalizeWorkflowTrigger(value: unknown): WorkflowTriggerItem {
  const raw = isPlainObject(value) ? value : {}
  const type = typeof raw.type === 'string' && raw.type ? raw.type : 'interval'
  const meta = workflowTriggerTypes.find(item => item.value === type)
  return {
    id: typeof raw.id === 'string' && raw.id ? raw.id : makeShortID('trigger'),
    type,
    data: raw.data === null ? null : { ...(cloneConfig(meta?.data || {}) || {}), ...toConfigRecord(raw.data) },
  }
}


export const workflowTriggerTypes = [
  { value: 'interval', label: '间隔触发', onlyOne: false, data: { interval: 60, delay: 5, fixedDelay: false } },
  { value: 'cron-job', label: 'Cron 定时触发', onlyOne: false, data: { expression: '' } },
  { value: 'context-menu', label: '右键菜单触发', onlyOne: true, data: { contextMenuName: '', contextTypes: [] } },
  { value: 'date', label: '指定日期触发', onlyOne: false, data: { date: '', time: '00:00' } },
  { value: 'specific-day', label: '指定星期触发', onlyOne: false, data: { days: [], time: '00:00' } },
  { value: 'on-startup', label: '启动时触发', onlyOne: true, data: null },
  { value: 'visit-web', label: '访问网页触发', onlyOne: false, data: { url: '', isUrlRegex: false, supportSPA: false } },
  { value: 'keyboard-shortcut', label: '快捷键触发', onlyOne: false, data: { shortcut: '', activeInInput: false } },
]

export function workflowTriggerDataFromDesignerPlan(triggerType: string, trigger: Record<string, unknown>): WorkflowNodeConfig {
  if (triggerType === 'cron-job') return { expression: configToText(trigger.expression).trim() }
  if (triggerType === 'date') return { date: configToText(trigger.date), time: configToText(trigger.time || '00:00') }
  if (triggerType === 'specific-day') {
    const time = configToText(trigger.time || '00:00')
    return {
      time,
      days: designerPlanDaysFromUnknown(trigger.days).map(day => ({ id: day, times: [time] })),
    }
  }
  return {
    interval: Math.max(1, numberFromUnknown(trigger.interval ?? trigger.intervalSeconds, 60)),
    delay: Math.max(0, numberFromUnknown(trigger.delay ?? trigger.delaySeconds, 0)),
    fixedDelay: configToBool(trigger.fixedDelay),
  }
}

export function isDesignerPlanSyncedTrigger(trigger: WorkflowTriggerItem): boolean {
  return trigger.id.startsWith('designer-plan:') || Boolean(configToText(trigger.data?.designerPlanId))
}


export function designerPlanTriggerId(planId: string): string {
  return `designer-plan:${planId}`
}


export function designerPlanDaysFromUnknown(value: unknown): number[] {
  if (!Array.isArray(value)) return []
  return value
    .map(item => isPlainObject(item) ? numberFromUnknown(item.id, -1) : numberFromUnknown(item, -1))
    .filter(day => day >= 0 && day <= 6)
    .filter((day, index, list) => list.indexOf(day) === index)
    .sort((left, right) => left - right)
}
