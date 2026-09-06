import type { ProtoRpaDesignerPlan, ProtoRpaDesignerPlanInput } from '../../../../../shared/ipc/rpaDesigner'
import { configArray, configToBool, configToText, isPlainObject, numberFromUnknown, recordFromUnknown, stringFromUnknown } from '../model/configValue'
import type { WorkflowDefinition, WorkflowNodeConfig, WorkflowTriggerItem } from '../model/types'
import { formatDesignerDateTime } from '../logs/runModel'
import type { DesignerPlanForm, DesignerPlanImportItem, DesignerPlanStatus, DesignerPlanTriggerType } from './types'
import {
  dateFromDesignerPlanDateTime,
  designerPlanDaysFromUnknown,
  designerPlanTriggerOptions,
  isDesignerPlanTriggerType,
  normalizeDesignerPlanTriggerType,
  parseDesignerCronField,
  parseDesignerPlanTime,
  updateTriggerNodeTriggers,
  weekDays,
  workflowTriggerFromDesignerPlan,
} from './planSupport'

const designerPlanStatusOptions: Array<{ value: DesignerPlanStatus; label: string }> = [
  { value: 'draft', label: '草稿' },
  { value: 'ready', label: '已准备' },
  { value: 'disabled', label: '已禁用' },
]

export function normalizeDesignerPlanImportItem(value: unknown): DesignerPlanImportItem {
  const record = recordFromUnknown(value)
  const trigger = record.trigger && typeof record.trigger === 'object' && !Array.isArray(record.trigger)
    ? recordFromUnknown(record.trigger)
    : triggerFromPlanImportJson(record.triggerJson)
  return {
    sourcePlanId: stringFromUnknown(record.planId),
    name: stringFromUnknown(record.name) || '导入计划',
    description: stringFromUnknown(record.description),
    planStatus: normalizeDesignerPlanStatus(stringFromUnknown(record.planStatus)),
    triggerType: normalizeDesignerPlanTriggerType(stringFromUnknown(record.triggerType)),
    trigger,
  }
}

export function triggerFromPlanImportJson(value: unknown): Record<string, unknown> {
  if (typeof value !== 'string' || !value.trim()) return {}
  try {
    return recordFromUnknown(JSON.parse(value))
  } catch {
    throw new Error('导入计划的 triggerJson 不是合法 JSON')
  }
}

export function createDesignerPlanForm(): DesignerPlanForm {
  return {
    planId: '',
    name: '',
    description: '',
    planStatus: 'draft',
    triggerType: 'interval',
    interval: 60,
    delay: 0,
    fixedDelay: false,
    expression: '',
    date: '',
    time: '09:00',
    days: [1, 2, 3, 4, 5],
    aiTakeoverOverride: 'default',
  }
}

export function designerPlanFormFromRecord(plan: ProtoRpaDesignerPlan): DesignerPlanForm {
  const trigger = plan.trigger || {}
  const triggerType = normalizeDesignerPlanTriggerType(plan.triggerType)
  return {
    ...createDesignerPlanForm(),
    aiTakeoverOverride: planTriggerTakeoverOverride(trigger),
    planId: plan.planId,
    name: plan.name,
    description: plan.description,
    planStatus: normalizeDesignerPlanStatus(plan.planStatus),
    triggerType,
    interval: numberFromUnknown(trigger.interval ?? trigger.intervalSeconds, 60),
    delay: numberFromUnknown(trigger.delay ?? trigger.delaySeconds, 0),
    fixedDelay: Boolean(trigger.fixedDelay),
    expression: configToText(trigger.expression),
    date: configToText(trigger.date),
    time: configToText(trigger.time || '09:00'),
    days: designerPlanDaysFromUnknown(trigger.days),
  }
}

export function designerPlanTriggerFromForm(form: DesignerPlanForm): Record<string, unknown> {
  const trigger: Record<string, unknown> = (() => {
    if (form.triggerType === 'cron-job') return { expression: form.expression.trim() }
    if (form.triggerType === 'date') return { date: form.date, time: form.time || '00:00' }
    if (form.triggerType === 'specific-day') return { days: [...form.days].sort((left, right) => left - right), time: form.time || '00:00' }
    return { interval: Math.max(1, form.interval), delay: Math.max(0, form.delay), fixedDelay: form.fixedDelay }
  })()
  if (form.aiTakeoverOverride === 'on') trigger.aiTakeoverOnFailure = true
  else if (form.aiTakeoverOverride === 'off') trigger.aiTakeoverOnFailure = false
  return trigger
}

// 计划 trigger 中保存的 AI 接管覆盖；'default' 表示跟随工作流设置。
export function planTriggerTakeoverOverride(trigger: Record<string, unknown> | undefined): 'default' | 'on' | 'off' {
  if (!trigger || !('aiTakeoverOnFailure' in trigger)) return 'default'
  return trigger.aiTakeoverOnFailure ? 'on' : 'off'
}

export function upsertDesignerPlanTriggerIntoDefinition(definition: WorkflowDefinition, plan: ProtoRpaDesignerPlan, triggerDefaultConfig: WorkflowNodeConfig): WorkflowDefinition {
  const nextTrigger = workflowTriggerFromDesignerPlan(plan)
  return updateTriggerNodeTriggers(definition, currentTriggers => {
    const triggers = currentTriggers.filter(trigger => {
      const triggerPlanId = configToText(trigger.data?.designerPlanId)
      return trigger.id !== nextTrigger.id && triggerPlanId !== plan.planId
    })
    return [...triggers, nextTrigger]
  }, triggerDefaultConfig)
}

export function designerPlanInputFromWorkflowTrigger(workflowId: string, trigger: WorkflowTriggerItem, index: number, currentPlans: ProtoRpaDesignerPlan[]): ProtoRpaDesignerPlanInput | null {
  if (!isDesignerPlanTriggerType(trigger.type)) return null
  const data = trigger.data || {}
  const triggerType = trigger.type
  const existingPlanId = configToText(data.designerPlanId).trim()
  const existingPlan = currentPlans.find(plan => plan.planId === existingPlanId) || null
  const fallbackName = `${designerPlanTriggerText(triggerType)} ${index + 1}`
  const name = configToText(data.designerPlanName).trim() || existingPlan?.name || fallbackName
  return {
    planId: existingPlanId || undefined,
    workflowId,
    name,
    description: existingPlan?.description || '从触发器节点导入的 Designer 计划。',
    planStatus: normalizeDesignerPlanStatus(configToText(data.designerPlanStatus) || existingPlan?.planStatus || 'ready'),
    triggerType,
    trigger: designerPlanTriggerFromWorkflowTrigger(triggerType, data),
  }
}

export function designerPlanTriggerFromWorkflowTrigger(triggerType: DesignerPlanTriggerType, data: WorkflowNodeConfig): Record<string, unknown> {
  if (triggerType === 'cron-job') return { expression: configToText(data.expression).trim() }
  if (triggerType === 'date') return { date: configToText(data.date), time: configToText(data.time || '00:00') }
  if (triggerType === 'specific-day') {
    const time = designerPlanTimeFromSpecificDayData(data)
    return {
      days: designerPlanDaysFromUnknown(data.days),
      time,
    }
  }
  return {
    interval: Math.max(1, numberFromUnknown(data.interval ?? data.intervalSeconds, 60)),
    delay: Math.max(0, numberFromUnknown(data.delay ?? data.delaySeconds, 0)),
    fixedDelay: configToBool(data.fixedDelay),
  }
}

export function designerPlanTimeFromSpecificDayData(data: WorkflowNodeConfig): string {
  const directTime = configToText(data.time).trim()
  if (directTime) return directTime
  const rawDays = Array.isArray(data.days) ? data.days : []
  for (const day of rawDays) {
    if (!isPlainObject(day)) continue
    const times = configArray<string>(day.times)
    if (times[0]) return times[0]
  }
  return '00:00'
}

export function upsertDesignerPlan(plans: ProtoRpaDesignerPlan[], next: ProtoRpaDesignerPlan): ProtoRpaDesignerPlan[] {
  const merged = [next, ...plans.filter(item => item.planId !== next.planId)]
  return merged.sort((left, right) => new Date(right.updatedAt || right.createdAt).getTime() - new Date(left.updatedAt || left.createdAt).getTime())
}

export function uniqueDesignerPlanName(baseName: string, usedNames: Set<string>): string {
  const base = baseName.trim() || '导入计划'
  if (!usedNames.has(base)) return base
  const imported = `${base} 导入`
  if (!usedNames.has(imported)) return imported
  for (let index = 2; index < 1000; index += 1) {
    const candidate = `${imported} ${index}`
    if (!usedNames.has(candidate)) return candidate
  }
  return `${imported} ${Date.now()}`
}

export function normalizeDesignerPlanStatus(value: string): DesignerPlanStatus {
  return designerPlanStatusOptions.some(option => option.value === value) ? value as DesignerPlanStatus : 'draft'
}

export function designerPlanStatusText(value: string): string {
  return designerPlanStatusOptions.find(option => option.value === value)?.label || '草稿'
}

export function designerPlanTriggerText(value: string): string {
  return designerPlanTriggerOptions.find(option => option.value === value)?.label || '间隔计划'
}

export function designerPlanStatusBadgeVariant(value: string): 'default' | 'success' | 'error' | 'warning' | 'info' {
  if (value === 'ready') return 'success'
  if (value === 'disabled') return 'warning'
  return 'default'
}

export function designerPlanTriggerBadgeVariant(value: string): 'default' | 'success' | 'error' | 'warning' | 'info' {
  if (value === 'cron-job') return 'info'
  if (value === 'date') return 'warning'
  if (value === 'specific-day') return 'success'
  return 'default'
}

export function designerPlanPreviewFromForm(form: DesignerPlanForm): string {
  return designerPlanPreviewText(form.triggerType, designerPlanTriggerFromForm(form))
}

export function designerPlanPreviewText(triggerType: string, trigger: Record<string, unknown>): string {
  if (triggerType === 'cron-job') {
    const expression = configToText(trigger.expression).trim()
    return expression ? `Cron: ${expression}` : 'Cron 表达式未填写'
  }
  if (triggerType === 'date') {
    const date = configToText(trigger.date).trim()
    const time = configToText(trigger.time || '00:00')
    return date ? `${date} ${time} 执行一次` : '指定日期未填写'
  }
  if (triggerType === 'specific-day') {
    const days = designerPlanWeekdaysText(designerPlanDaysFromUnknown(trigger.days))
    const time = configToText(trigger.time || '00:00')
    return days ? `${days} ${time} 执行` : '未选择星期'
  }
  const interval = numberFromUnknown(trigger.interval ?? trigger.intervalSeconds, 60)
  const delay = numberFromUnknown(trigger.delay ?? trigger.delaySeconds, 0)
  return delay > 0 ? `延迟 ${delay} 秒后，每 ${interval} 秒触发一次` : `每 ${interval} 秒触发一次`
}

export function designerPlanNextRunText(triggerType: string, trigger: Record<string, unknown>, status = 'ready'): string {
  if (status === 'disabled') return '已禁用，不会触发'
  const now = new Date()
  let nextRun: Date | null = null
  let fallback = '暂不能预估'

  if (triggerType === 'cron-job') {
    const expression = configToText(trigger.expression).trim()
    nextRun = expression ? nextRunFromCronExpression(expression, now) : null
    fallback = expression ? '复杂 Cron 暂不能预估，后续由 scheduler 解析' : 'Cron 表达式未填写'
  } else if (triggerType === 'date') {
    nextRun = dateFromDesignerPlanDateTime(configToText(trigger.date), configToText(trigger.time || '00:00'))
    fallback = nextRun ? '指定时间已过期' : '指定日期未填写'
    if (nextRun && nextRun.getTime() <= now.getTime()) nextRun = null
  } else if (triggerType === 'specific-day') {
    nextRun = nextRunFromDesignerWeekdays(designerPlanDaysFromUnknown(trigger.days), configToText(trigger.time || '00:00'), now)
    fallback = '未选择星期'
  } else {
    const delay = Math.max(0, numberFromUnknown(trigger.delay ?? trigger.delaySeconds, 0))
    const interval = Math.max(1, numberFromUnknown(trigger.interval ?? trigger.intervalSeconds, 60))
    nextRun = new Date(now.getTime() + (delay > 0 ? delay : interval) * 1000)
  }

  const text = nextRun ? formatDesignerDateTime(nextRun.toISOString()) : fallback
  return status === 'draft' ? `草稿预览：${text}` : text
}

export function nextRunFromDesignerWeekdays(days: number[], timeText: string, now: Date): Date | null {
  if (days.length === 0) return null
  const [hour, minute] = parseDesignerPlanTime(timeText)
  for (let offset = 0; offset <= 7; offset += 1) {
    const candidate = new Date(now)
    candidate.setDate(now.getDate() + offset)
    candidate.setHours(hour, minute, 0, 0)
    if (candidate.getTime() > now.getTime() && days.includes(candidate.getDay())) return candidate
  }
  return null
}

export function nextRunFromCronExpression(expression: string, now: Date): Date | null {
  const parts = expression.trim().split(/\s+/)
  if (parts.length < 5) return null
  const [minutePart, hourPart, dayOfMonthPart, monthPart, dayOfWeekPart] = parts
  if (dayOfMonthPart !== '*' || monthPart !== '*') return null
  const minutes = parseDesignerCronField(minutePart, 0, 59)
  const hours = parseDesignerCronField(hourPart, 0, 23)
  const weekDays = parseDesignerCronField(dayOfWeekPart, 0, 7)?.map(day => day === 7 ? 0 : day)
  if (!minutes || !hours || !weekDays) return null

  const candidate = new Date(now)
  candidate.setSeconds(0, 0)
  candidate.setMinutes(candidate.getMinutes() + 1)
  const maxMinutes = 366 * 24 * 60
  for (let index = 0; index < maxMinutes; index += 1) {
    if (minutes.includes(candidate.getMinutes()) && hours.includes(candidate.getHours()) && weekDays.includes(candidate.getDay())) {
      return candidate
    }
    candidate.setMinutes(candidate.getMinutes() + 1)
  }
  return null
}

export function designerPlanWeekdaysText(days: number[]): string {
  return days.map(day => weekDays.find(item => item.value === day)?.label || '').filter(Boolean).join('、')
}

export function toggleDesignerPlanDay(days: number[], day: number): number[] {
  if (days.includes(day)) return days.filter(item => item !== day)
  return [...days, day].sort((left, right) => left - right)
}
