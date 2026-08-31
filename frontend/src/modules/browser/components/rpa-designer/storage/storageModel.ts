import type { ProtoRpaDesignerRunResult, ProtoRpaDesignerStorageSnapshot } from '../../../../../shared/ipc/rpaDesigner'
import {
  arrayFromUnknown,
  configToBool,
  numberFromUnknown,
  recordFromUnknown,
  stringFromUnknown,
} from '../model/configValue'
import { makeShortID } from '../model/ids'
import type { StorageVariableRow } from '../model/types'

export function resolveDesignerStorage(snapshot: ProtoRpaDesignerStorageSnapshot | null, run: ProtoRpaDesignerRunResult | null): Record<string, unknown> {
  const snapshotStorage = recordFromUnknown(snapshot?.storage)
  if (Object.keys(snapshotStorage).length > 0) return snapshotStorage

  const variables = recordFromUnknown(run?.variables)
  if (Object.keys(variables).length === 0) return {}

  const userVariables: Record<string, unknown> = {}
  Object.entries(variables).forEach(([key, value]) => {
    if (!key.startsWith('__')) userVariables[key] = value
  })

  return {
    variables: userVariables,
    allVariables: variables,
    table: variables.__table,
    loops: variables.__loops,
    clickTargetPools: variables.__clickTargetPools,
    detailResults: variables.__detailResults,
    lastSkus: variables.__lastSkus,
    workflows: variables.__workflows,
    notifications: variables.__notifications,
    waitConnections: variables.__waitConnections,
    globalData: variables.__globalData,
    credentials: variables.__credentials,
    dataColumns: variables.__dataColumns,
  }
}

export function maskStorageCredentials(credentials: Record<string, unknown>): Record<string, unknown> {
  const out: Record<string, unknown> = {}
  Object.entries(credentials).forEach(([key, value]) => {
    if (value && typeof value === 'object') {
      out[key] = '[已隐藏]'
      return
    }
    const text = String(value ?? '')
    out[key] = text ? `${'*'.repeat(Math.min(8, Math.max(4, text.length)))} (${text.length} 字符)` : ''
  })
  return out
}

export function storageVersionSourceText(source: string): string {
  if (source === 'run') return '运行'
  if (source === 'restore') return '回滚'
  if (source === 'import') return '导入'
  return '手动'
}

export function storageVersionBadgeVariant(source: string): 'default' | 'success' | 'error' | 'warning' | 'info' {
  if (source === 'run') return 'success'
  if (source === 'restore') return 'warning'
  if (source === 'import') return 'info'
  return 'default'
}

export function formatStorageBytes(value: number): string {
  if (!Number.isFinite(value) || value <= 0) return '0 B'
  if (value < 1024) return `${value} B`
  const kb = value / 1024
  if (kb < 1024) return `${kb.toFixed(kb >= 10 ? 0 : 1)} KB`
  const mb = kb / 1024
  return `${mb.toFixed(mb >= 10 ? 0 : 1)} MB`
}

export function storageVariableRowsFromRecord(variables: Record<string, unknown>): StorageVariableRow[] {
  return Object.entries(variables)
    .filter(([key]) => key && !key.startsWith('__'))
    .sort(([left], [right]) => left.localeCompare(right))
    .map(([key, value]) => ({
      id: makeShortID('storage-var'),
      key,
      valueText: formatStorageEditableJson(value),
    }))
}

export function storageVariablesFromRows(rows: StorageVariableRow[]): Record<string, unknown> {
  const out: Record<string, unknown> = {}
  const seen = new Set<string>()
  rows.forEach((row, index) => {
    const key = row.key.trim()
    if (!key) throw new Error(`第 ${index + 1} 个变量缺少变量名`)
    if (key.startsWith('__')) throw new Error(`变量 ${key} 是内部变量，请在对应 JSON 区域编辑`)
    if (seen.has(key)) throw new Error(`变量名重复：${key}`)
    seen.add(key)
    out[key] = parseStorageJsonValue(row.valueText, `变量 ${key}`)
  })
  return out
}

export function storageFromImportFile(value: unknown): Record<string, unknown> {
  const root = recordFromUnknown(value)
  if (Object.keys(root).length === 0) throw new Error('导入文件必须是 JSON 对象')
  const storage = root.storage && typeof root.storage === 'object' && !Array.isArray(root.storage)
    ? root.storage as Record<string, unknown>
    : root
  return normalizeStorageImportPayload(storage)
}

export function normalizeStorageImportPayload(value: Record<string, unknown>): Record<string, unknown> {
  const variables = recordFromUnknown(value.variables)
  const allVariables = recordFromUnknown(value.allVariables)
  const fallbackVariables = Object.fromEntries(Object.entries(allVariables).filter(([key]) => !key.startsWith('__')))
  const clickTargetPools = Object.keys(recordFromUnknown(value.clickTargetPools)).length > 0
    ? recordFromUnknown(value.clickTargetPools)
    : recordFromUnknown(allVariables.__clickTargetPools)
  const detailResults = arrayFromUnknown(value.detailResults).length > 0
    ? arrayFromUnknown(value.detailResults)
    : arrayFromUnknown(allVariables.__detailResults)
  const lastSkus = arrayFromUnknown(value.lastSkus).length > 0
    ? arrayFromUnknown(value.lastSkus)
    : arrayFromUnknown(allVariables.__lastSkus)
  return {
    variables: Object.keys(variables).length > 0 ? variables : fallbackVariables,
    table: arrayFromUnknown(value.table),
    loops: recordFromUnknown(value.loops),
    clickTargetPools,
    detailResults,
    lastSkus,
    workflows: recordFromUnknown(value.workflows),
    notifications: arrayFromUnknown(value.notifications),
    waitConnections: recordFromUnknown(value.waitConnections),
    globalData: recordFromUnknown(value.globalData),
    credentials: recordFromUnknown(value.credentials),
    dataColumns: arrayFromUnknown(value.dataColumns),
  }
}

export function parseStorageJsonTextSafe(value: string, kind: 'array' | 'object'): unknown[] | Record<string, unknown> {
  try {
    const parsed = JSON.parse(value || (kind === 'array' ? '[]' : '{}')) as unknown
    if (kind === 'array') return arrayFromUnknown(parsed)
    return recordFromUnknown(parsed)
  } catch {
    return kind === 'array' ? [] : {}
  }
}

export function summarizeClickTargetPools(value: unknown): {
  poolCount: number
  totalTargets: number
  currentIndex: number
  pending: number
  running: number
  done: number
  failed: number
  skipped: number
} {
  const pools = recordFromUnknown(value)
  const summary = {
    poolCount: Object.keys(pools).length,
    totalTargets: 0,
    currentIndex: 0,
    pending: 0,
    running: 0,
    done: 0,
    failed: 0,
    skipped: 0,
  }
  Object.values(pools).forEach(poolValue => {
    const pool = recordFromUnknown(poolValue)
    const targets = arrayFromUnknown(pool.targets)
    const index = Math.max(0, Math.min(numberFromUnknown(pool.index, 0), targets.length))
    summary.currentIndex += index
    summary.totalTargets += targets.length
    targets.forEach(targetValue => {
      const status = stringFromUnknown(recordFromUnknown(targetValue).status).trim().toLowerCase() || 'pending'
      if (status === 'running') summary.running += 1
      else if (status === 'done' || status === 'clicked') summary.done += 1
      else if (status === 'failed') summary.failed += 1
      else if (status === 'skipped') summary.skipped += 1
      else summary.pending += 1
    })
  })
  return summary
}

export function summarizeDetailResults(value: unknown): { itemCount: number; skuCount: number; disabledCount: number } {
  const items = arrayFromUnknown(value)
  let skuCount = 0
  let disabledCount = 0
  items.forEach(itemValue => {
    const item = recordFromUnknown(itemValue)
    const skus = arrayFromUnknown(item.skus)
    skuCount += skus.length
    skus.forEach(skuValue => {
      if (configToBool(recordFromUnknown(skuValue).disabled)) disabledCount += 1
    })
  })
  return { itemCount: items.length, skuCount, disabledCount }
}

export function summarizeSkuRows(value: unknown): { rowCount: number; disabledCount: number; fieldCount: number } {
  const rows = arrayFromUnknown(value)
  const fields = new Set<string>()
  let disabledCount = 0
  rows.forEach(rowValue => {
    const row = recordFromUnknown(rowValue)
    Object.keys(row).forEach(key => fields.add(key))
    if (configToBool(row.disabled)) disabledCount += 1
  })
  return { rowCount: rows.length, disabledCount, fieldCount: fields.size }
}

export function parseStorageJsonValue(value: string, label: string): unknown {
  const text = value.trim()
  if (!text) return ''
  try {
    return JSON.parse(text)
  } catch {
    throw new Error(`${label} 的值不是合法 JSON`)
  }
}

export function parseStorageJsonText(value: string, label: string, kind: 'array' | 'object'): unknown[] | Record<string, unknown> {
  const text = value.trim()
  const fallback = kind === 'array' ? [] : {}
  if (!text) return fallback
  let parsed: unknown
  try {
    parsed = JSON.parse(text)
  } catch {
    throw new Error(`${label} 不是合法 JSON`)
  }
  if (kind === 'array') {
    if (!Array.isArray(parsed)) throw new Error(`${label} 必须是数组 JSON`)
    return parsed
  }
  if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
    throw new Error(`${label} 必须是对象 JSON`)
  }
  return parsed as Record<string, unknown>
}

export function formatStorageEditableJson(value: unknown): string {
  try {
    return JSON.stringify(value ?? (Array.isArray(value) ? [] : {}), null, 2)
  } catch {
    return 'null'
  }
}

export function storageEditorItemCount(value: string, kind: 'array' | 'object'): number {
  try {
    const parsed = JSON.parse(value || (kind === 'array' ? '[]' : '{}')) as unknown
    if (kind === 'array') return Array.isArray(parsed) ? parsed.length : 0
    return parsed && typeof parsed === 'object' && !Array.isArray(parsed) ? Object.keys(parsed as Record<string, unknown>).length : 0
  } catch {
    return 0
  }
}
