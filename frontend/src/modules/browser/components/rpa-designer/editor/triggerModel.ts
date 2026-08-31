import { configArray, isPlainObject, toConfigRecord } from '../model/configValue'
import type { WorkflowNodeConfig, WorkflowParameterItem } from '../model/types'

export const triggerConfigKeys = [
  'type',
  'interval',
  'delay',
  'fixedDelay',
  'date',
  'time',
  'url',
  'shortcut',
  'activeInInput',
  'isUrlRegex',
  'days',
  'contextMenuName',
  'contextTypes',
  'parameters',
  'preferParamsInTab',
  'observeElement',
  'triggers',
]

export const workflowParameterTypes = [
  { value: 'string', label: '文本输入' },
  { value: 'number', label: '数字输入' },
  { value: 'json', label: 'JSON 输入' },
  { value: 'checkbox', label: '勾选框' },
]

export const contextMenuTypes = [
  { value: 'audio', label: '音频' },
  { value: 'editable', label: '可编辑区域' },
  { value: 'image', label: '图片' },
  { value: 'link', label: '链接' },
  { value: 'page', label: '页面' },
  { value: 'password', label: '密码框' },
  { value: 'selection', label: '选中文本' },
  { value: 'video', label: '视频' },
]

export function normalizeWorkflowParameter(value: unknown): WorkflowParameterItem {
  const raw = isPlainObject(value) ? value : {}
  const type = typeof raw.type === 'string' && raw.type ? raw.type : 'string'
  return {
    name: typeof raw.name === 'string' && raw.name ? raw.name : 'param',
    type,
    description: typeof raw.description === 'string' ? raw.description : '',
    defaultValue: raw.defaultValue ?? defaultParameterValue(type),
    placeholder: typeof raw.placeholder === 'string' ? raw.placeholder : (type === 'string' ? '文本' : ''),
    data: { ...defaultParameterData(type), ...toConfigRecord(raw.data) },
  }
}

export function defaultParameterValue(type: string): unknown {
  if (type === 'number') return 0
  if (type === 'checkbox') return false
  if (type === 'json') return '{}'
  return ''
}

export function defaultParameterData(type: string): WorkflowNodeConfig {
  if (type === 'string') return { required: false, masks: [], useMask: false, unmaskValue: false }
  return { required: false }
}

export function toggleArrayValue<T>(values: T[], value: T): T[] {
  return values.includes(value) ? values.filter(item => item !== value) : [...values, value]
}

export function normalizeSpecificDays(value: unknown): Array<{ id: number; times: string[] }> {
  const rawDays = configArray<unknown>(value)
  return rawDays.map(day => {
    if (typeof day === 'number') return { id: day, times: ['00:00'] }
    if (isPlainObject(day)) {
      return {
        id: Number(day.id ?? 0),
        times: configArray<string>(day.times).length > 0 ? configArray<string>(day.times) : ['00:00'],
      }
    }
    return null
  }).filter(Boolean) as Array<{ id: number; times: string[] }>
}

export function toggleSpecificDay(days: Array<{ id: number; times: string[] }>, dayId: number, time: string): Array<{ id: number; times: string[] }> {
  if (days.some(day => day.id === dayId)) return days.filter(day => day.id !== dayId)
  return [...days, { id: dayId, times: [time || '00:00'] }]
}
