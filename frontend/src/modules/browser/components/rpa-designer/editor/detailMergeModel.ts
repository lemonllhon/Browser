import {
  configToBool,
  configToText,
  isPlainObject,
  parseJsonConfigValue,
  recordFromUnknown,
} from '../model/configValue'
import { sanitizeFileSegment } from '../model/download'
import { makeShortID } from '../model/ids'
import type { WorkflowNodeConfig } from '../model/types'

export type DetailMergeFieldRow = {
  id: string
  name: string
  value: string
}

export function detailMergeConfigFromValue(value: unknown): WorkflowNodeConfig {
  const parsed = typeof value === 'string' && value.trim() ? parseJsonConfigValue(value) : value
  return { ...recordFromUnknown(parsed) }
}

export function detailMergeBoolValue(value: unknown, fallback: boolean): boolean {
  if (value === undefined || value === null || value === '') return fallback
  return configToBool(value)
}

export function detailMergeFirstConfiguredValue(...values: unknown[]): unknown {
  for (const value of values) {
    if (value === undefined || value === null) continue
    if (typeof value === 'string' && !value.trim()) continue
    if (Array.isArray(value) && value.length === 0) continue
    if (isPlainObject(value) && Object.keys(value).length === 0) continue
    return value
  }
  return undefined
}

export function detailMergeFieldRowsFromValue(value: unknown): DetailMergeFieldRow[] {
  const parsed = typeof value === 'string' && value.trim() ? parseJsonConfigValue(value) : value
  if (Array.isArray(parsed)) {
    return parsed.map((item, index) => {
      const row = recordFromUnknown(item)
      const name = configToText(row.name || row.field || row.key || row.dataColumn || row.columnId)
      return {
        id: configToText(row.id) || detailMergeStableRowId(name, index),
        name,
        value: configToText(row.value),
      }
    })
  }
  const record = recordFromUnknown(parsed)
  return Object.entries(record).map(([name, item], index) => ({
    id: detailMergeStableRowId(name, index),
    name,
    value: configToText(item),
  }))
}

export function detailMergeStableRowId(name: string, index: number): string {
  return `detail-field-${index + 1}-${sanitizeFileSegment(name || 'blank')}`
}

export function detailMergeListFromRows(rows: DetailMergeFieldRow[]): WorkflowNodeConfig[] {
  return rows.map(row => ({
    id: row.id || makeShortID('detail-field'),
    name: row.name,
    value: parseJsonConfigValue(row.value),
  }))
}

export function cleanDetailMergeConfig(config: WorkflowNodeConfig): WorkflowNodeConfig {
  const out: WorkflowNodeConfig = {}
  Object.entries(config).forEach(([key, value]) => {
    if (['parent', 'parentFields', 'detailFields', 'product', 'productFields', 'skuVariable', 'rowsVariable', 'appendMode', 'mergeRowInto'].includes(key)) return
    if (value === undefined || value === null) return
    if (typeof value === 'string' && value.trim() === '') return
    if (Array.isArray(value) && value.length === 0) return
    if (isPlainObject(value) && Object.keys(value).length === 0) return
    out[key] = value
  })
  return out
}
