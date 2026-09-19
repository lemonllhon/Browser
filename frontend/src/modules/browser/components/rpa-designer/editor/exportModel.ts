import type { ProtoRpaDesignerRunResult } from '../../../../../shared/ipc/rpaDesigner'
import { arrayFromUnknown, clamp, configToBool, configToText, isPlainObject, numberFromUnknown, parseJsonConfigValue, recordFromUnknown } from '../model/configValue'
import { sanitizeFileSegment } from '../model/download'
import { makeShortID } from '../model/ids'
import { dataExportOptions } from '../model/options'
import type { WorkflowNodeConfig } from '../model/types'
import { normalizeDesignerLogExportFormat, type DesignerExportFormat } from '../logs/runModel'
import { uniqueTextValues } from './fieldModel'

export const dataToExportOptions = [
  { value: 'data-columns', label: '数据列' },
  { value: 'detail-results', label: '商品详情结果' },
  { value: 'google-sheets', label: 'Google 表格' },
  { value: 'variable', label: '变量' },
]

export type ExportPreviewRuntimeContext = {
  storage: Record<string, unknown>
  run: ProtoRpaDesignerRunResult | null
}

export type ExportFieldMappingRow = {
  id: string
  source: string
  target: string
  enabled: boolean
}

export type DesignerExportPreview = {
  type: DesignerExportFormat
  source: string
  previewRows: number
  rowCount: number
  headers: string[]
  rows: string[][]
  items: unknown[]
  payload: unknown
  empty: boolean
}

export function exportFieldMappingRowsFromValue(value: unknown): ExportFieldMappingRow[] {
  const parsed = typeof value === 'string' && value.trim() ? parseJsonConfigValue(value) : value
  if (Array.isArray(parsed)) {
    return parsed.map((item, index) => {
      const row = recordFromUnknown(item)
      const source = configToText(row.source || row.from || row.key || row.name || row.field)
      const target = configToText(row.target || row.to || row.label || row.exportName || row.title)
      return {
        id: configToText(row.id) || exportFieldMappingStableRowId(source, target, index),
        source,
        target,
        enabled: !exportFieldMappingRecordDisabled(row),
      }
    })
  }
  const record = recordFromUnknown(parsed)
  if (Object.keys(record).length > 0) {
    return Object.entries(record).map(([source, item], index) => {
      const nested = recordFromUnknown(item)
      const target = Object.keys(nested).length > 0
        ? configToText(nested.target || nested.to || nested.label || nested.name)
        : configToText(item)
      return {
        id: exportFieldMappingStableRowId(source, target, index),
        source,
        target,
        enabled: Object.keys(nested).length === 0 ? true : !exportFieldMappingRecordDisabled(nested),
      }
    })
  }
  if (typeof parsed === 'string' && parsed.trim()) {
    return parsed.split(/[\r\n,]+/).flatMap((line, index) => {
      const text = line.trim()
      if (!text) return []
      const match = text.match(/^(.+?)\s*(?:=>|:|=)\s*(.+)$/)
      if (!match) return []
      const source = match[1].trim()
      const target = match[2].trim()
      return [{ id: exportFieldMappingStableRowId(source, target, index), source, target, enabled: true }]
    })
  }
  return []
}

export function exportFieldMappingsConfigFromRows(rows: ExportFieldMappingRow[]): WorkflowNodeConfig[] {
  return rows.map(row => ({
    id: row.id || makeShortID('export-field'),
    source: row.source,
    target: row.target,
    enabled: row.enabled,
  }))
}

function exportFieldMappingStableRowId(source: string, target: string, index: number): string {
  return `export-field-${index + 1}-${sanitizeFileSegment(source || target || 'blank')}`
}

function exportFieldMappingRecordDisabled(record: Record<string, unknown>): boolean {
  if (Object.prototype.hasOwnProperty.call(record, 'enabled') && !configToBool(record.enabled)) return true
  if (Object.prototype.hasOwnProperty.call(record, 'export') && !configToBool(record.export)) return true
  if (Object.prototype.hasOwnProperty.call(record, 'include') && !configToBool(record.include)) return true
  if (configToBool(record.disabled) || configToBool(record.exclude)) return true
  return false
}

export function buildDesignerExportPreview(config: WorkflowNodeConfig, previewContext?: ExportPreviewRuntimeContext): DesignerExportPreview {
  const type = normalizeDesignerLogExportFormat(configToText(config.type || 'json'))
  const source = configToText(config.dataToExport || 'data-columns') || 'data-columns'
  const previewRows = clamp(numberFromUnknown(config.previewRows, 5), 1, 50)
  const storage = previewContext?.storage || {}
  let payload = designerExportPayload(config, storage)
  payload = applyDesignerExportFieldExclusions(payload, exportFieldMappingRowsFromValue(config.fieldMappings))
  payload = applyDesignerExportFieldMappings(payload, designerExportFieldMappingMap(config.fieldMappings))

  if (type === 'csv') {
    const rows = designerExportCsvRows(payload, config)
    const headers = rows[0] || ['value']
    const bodyRows = rows.slice(1, previewRows + 1)
    return {
      type,
      source,
      previewRows,
      rowCount: Math.max(rows.length - 1, 0),
      headers,
      rows: bodyRows,
      items: bodyRows.map(row => Object.fromEntries(headers.map((header, index) => [header, row[index] || '']))),
      payload,
      empty: designerExportPayloadEmpty(payload) || rows.length <= 1,
    }
  }

  // JSON exports keep their top-level shape; objects are records, not key/value rows.
  const items = type === 'json'
    ? payload === undefined ? [] : Array.isArray(payload) ? payload : [payload]
    : designerExportDataItemsFromValue(payload)
  return {
    type,
    source,
    previewRows,
    rowCount: items.length,
    headers: [],
    rows: [],
    items: items.slice(0, previewRows),
    payload,
    empty: (payload !== null && designerExportPayloadEmpty(payload)) || items.length === 0,
  }
}

function designerExportPayload(config: WorkflowNodeConfig, storage: Record<string, unknown>): unknown {
  const source = configToText(config.dataToExport || 'data-columns') || 'data-columns'
  const variables = recordFromUnknown(storage.variables)
  const allVariables = recordFromUnknown(storage.allVariables)
  if (source === 'data-columns' || source === 'table') {
    const table = arrayFromUnknown(storage.table)
    if (table.length > 0) return table
    const variableName = configToText(config.variableName)
    if (variableName) return allVariables[variableName] ?? variables[variableName] ?? []
    return []
  }
  if (source === 'detail-results' || source === 'details' || source === 'ecommerce-detail-results') {
    const detailResults = arrayFromUnknown(storage.detailResults).length > 0
      ? arrayFromUnknown(storage.detailResults)
      : arrayFromUnknown(allVariables.__detailResults)
    const fallback = detailResults.length > 0 ? detailResults : arrayFromUnknown(storage.lastSkus).length > 0
      ? [{ skus: arrayFromUnknown(storage.lastSkus) }]
      : []
    const lastDetail = recordFromUnknown(allVariables.__lastDetailResult)
    const items = fallback.length > 0 ? fallback : Object.keys(lastDetail).length > 0 ? [lastDetail] : []
    return items.map(item => normalizeDesignerExportDetailResult(item)).filter(item => Object.keys(item).length > 0)
  }
  if (source === 'variable') {
    const variableName = configToText(config.variableName).trim()
    if (!variableName) {
      return Object.fromEntries(Object.entries({ ...allVariables, ...variables }).filter(([key]) => !key.startsWith('__')))
    }
    if (Object.prototype.hasOwnProperty.call(allVariables, variableName)) return allVariables[variableName]
    return variables[variableName]
  }
  if (source === 'workflow') {
    const workflows = recordFromUnknown(storage.workflows)
    const workflowResults = Object.keys(workflows).length > 0 ? workflows : recordFromUnknown(allVariables.__workflows)
    const refKey = configToText(config.refKey)
    return refKey ? workflowResults[refKey] : workflowResults
  }
  return []
}

function normalizeDesignerExportDetailResult(value: unknown): Record<string, unknown> {
  const raw = recordFromUnknown(value)
  if (Object.keys(raw).length === 0) return {}
  const product: Record<string, unknown> = {}
  const target = recordFromUnknown(raw.target)
  Object.entries(target).forEach(([key, item]) => {
    if (key === 'text' || key === 'title') {
      if (product.listTitle === undefined) product.listTitle = item
    } else if (key === 'href' || key === 'url' || key === 'normalizedUrl') {
      if (product.detailUrl === undefined) product.detailUrl = item
    } else if (key === 'rowIndex') {
      if (product.sourceRowIndex === undefined) product.sourceRowIndex = item
    } else if (!['boundingRect', 'itemBoundingRect', 'selector', 'targetSelector', 'status'].includes(key)) {
      if (product[key] === undefined) product[key] = item
    }
  })
  Object.entries(raw).forEach(([key, item]) => {
    if (['target', 'details', 'skus', 'rows'].includes(key)) return
    product[key] = item
  })
  Object.entries(recordFromUnknown(raw.details)).forEach(([key, item]) => {
    product[key] = item
  })
  const skus = designerRowsFromUnknown(raw.skus).length > 0 ? designerRowsFromUnknown(raw.skus) : designerRowsFromUnknown(raw.rows)
  product.skus = skus
  return product
}

function designerRowsFromUnknown(value: unknown): Record<string, unknown>[] {
  return arrayFromUnknown(value).map(item => recordFromUnknown(item)).filter(item => Object.keys(item).length > 0)
}

function applyDesignerExportFieldExclusions(value: unknown, rows: ExportFieldMappingRow[]): unknown {
  const excluded = new Set(rows.filter(row => !row.enabled).map(row => row.source.trim()).filter(Boolean))
  if (excluded.size === 0) return value
  return applyDesignerExportFieldExclusionSet(value, excluded)
}

function applyDesignerExportFieldExclusionSet(value: unknown, excluded: Set<string>): unknown {
  if (Array.isArray(value)) return value.map(item => applyDesignerExportFieldExclusionSet(item, excluded))
  if (!isPlainObject(value)) return value
  const out: Record<string, unknown> = {}
  Object.entries(value).forEach(([key, item]) => {
    if (excluded.has(key.trim())) return
    out[key] = applyDesignerExportFieldExclusionSet(item, excluded)
  })
  return out
}

function designerExportFieldMappingMap(value: unknown): Record<string, string> {
  const out: Record<string, string> = {}
  exportFieldMappingRowsFromValue(value).forEach(row => {
    const source = row.source.trim()
    const target = row.target.trim()
    if (row.enabled && source && target) out[source] = target
  })
  return out
}

function applyDesignerExportFieldMappings(value: unknown, mappings: Record<string, string>): unknown {
  if (Object.keys(mappings).length === 0) return value
  if (Array.isArray(value)) return value.map(item => applyDesignerExportFieldMappings(item, mappings))
  if (!isPlainObject(value)) return value
  const out: Record<string, unknown> = {}
  Object.entries(value).forEach(([key, item]) => {
    out[mappings[key] || key] = applyDesignerExportFieldMappings(item, mappings)
  })
  return out
}

function designerExportDataItemsFromValue(value: unknown): unknown[] {
  if (value === undefined || value === null) return []
  if (Array.isArray(value)) return value
  if (isPlainObject(value)) {
    return Object.keys(value).sort((left, right) => left.localeCompare(right)).map(key => ({ key, value: value[key] }))
  }
  if (typeof value === 'string') {
    const parsed = value.trim() && (value.trim().startsWith('{') || value.trim().startsWith('[')) ? parseJsonConfigValue(value) : value
    if (parsed !== value) return designerExportDataItemsFromValue(parsed)
    const lines = value.split(/[\r\n]+/).map(line => line.trim()).filter(Boolean)
    return lines.length > 0 ? lines : value ? [value] : []
  }
  return [value]
}

export function designerExportCsvRows(payload: unknown, config: WorkflowNodeConfig): string[][] {
  const variableRecord = configToText(config.dataToExport).trim() === 'variable' && isPlainObject(payload)
  let items = variableRecord ? [payload] : designerExportDataItemsFromValue(payload)
  if (!variableRecord) {
    const flatDetailRows = flattenDesignerDetailResultsForCsv(items)
    if (flatDetailRows.length > 0) items = flatDetailRows
  }
  if (items.length === 0) return [['value']]
  const mapRows = items.map(item => recordFromUnknown(item))
  const hasMap = mapRows.some(row => Object.keys(row).length > 0)
  if (!hasMap) return [['value'], ...items.map(item => [designerExportComparableString(item)])]
  const headers = designerOrderCsvHeaders(uniqueTextValues(mapRows.flatMap(row => Object.keys(row))), designerExportFieldOrder(config))
  return [
    headers,
    ...items.map(item => {
      const row = recordFromUnknown(item)
      return headers.map(header => designerExportComparableString(row[header]))
    }),
  ]
}

function flattenDesignerDetailResultsForCsv(items: unknown[]): Record<string, unknown>[] {
  const out: Record<string, unknown>[] = []
  let detected = false
  items.forEach(item => {
    const raw = recordFromUnknown(item)
    if (Object.keys(raw).length === 0) return
    const hasDetailShape = Object.keys(recordFromUnknown(raw.details)).length > 0
      || Object.keys(recordFromUnknown(raw.target)).length > 0
      || arrayFromUnknown(raw.skus).length > 0
      || arrayFromUnknown(raw.rows).length > 0
    if (!hasDetailShape) return
    detected = true
    const product = normalizeDesignerExportDetailResult(raw)
    const skus = designerRowsFromUnknown(product.skus)
    delete product.skus
    if (skus.length === 0) {
      out.push(designerFlattenMapForCsv(product))
      return
    }
    skus.forEach(sku => {
      out.push({
        ...designerFlattenMapForCsv(product),
        ...designerFlattenMapForCsv(sku),
      })
    })
  })
  return detected ? out : []
}

function designerFlattenMapForCsv(input: Record<string, unknown>, prefix = ''): Record<string, unknown> {
  const out: Record<string, unknown> = {}
  Object.entries(input).forEach(([key, value]) => {
    const trimmedKey = key.trim()
    if (!trimmedKey || trimmedKey.startsWith('__')) return
    const nextKey = prefix ? `${prefix}.${trimmedKey}` : trimmedKey
    if (isPlainObject(value)) {
      Object.assign(out, designerFlattenMapForCsv(value, nextKey))
      return
    }
    out[nextKey] = value
  })
  return out
}

function designerExportFieldOrder(config: WorkflowNodeConfig): string[] {
  const raw = configStringList(config.fieldOrder)
  const mappings = designerExportFieldMappingMap(config.fieldMappings)
  const seen = new Set<string>()
  const out: string[] = []
  raw.forEach(item => {
    const field = (mappings[item] || item).trim()
    if (!field || seen.has(field)) return
    seen.add(field)
    out.push(field)
  })
  return out
}

function configStringList(value: unknown): string[] {
  const parsed = typeof value === 'string' && value.trim() ? parseJsonConfigValue(value) : value
  if (Array.isArray(parsed)) return parsed.map(item => configToText(item)).filter(Boolean)
  if (typeof parsed === 'string') return parsed.split(/[\r\n,]+/).map(item => item.trim()).filter(Boolean)
  return []
}

function designerOrderCsvHeaders(headers: string[], fieldOrder: string[]): string[] {
  const headerSet = new Set(headers)
  const used = new Set<string>()
  const ordered: string[] = []
  fieldOrder.forEach(field => {
    if (!headerSet.has(field) || used.has(field)) return
    ordered.push(field)
    used.add(field)
  })
  return [...ordered, ...headers.filter(header => !used.has(header)).sort((left, right) => left.localeCompare(right))]
}

function designerExportComparableString(value: unknown): string {
  if (value === undefined || value === null) return ''
  if (typeof value === 'string') return value
  if (typeof value === 'number' || typeof value === 'boolean') return String(value)
  try {
    return JSON.stringify(value)
  } catch {
    return String(value)
  }
}

export function designerExportPlainText(value: unknown, config?: WorkflowNodeConfig): string {
  const template = configToText(config?.textTemplate || config?.plainTextTemplate || config?.exportTemplate || config?.template).trim()
  if (!template) {
    if (typeof value === 'string') return value
    if (Array.isArray(value)) return value.map(item => designerExportComparableString(item)).join('\n')
    return designerExportComparableString(value)
  }
  const separator = decodeDesignerExportTextEscapes(configToText(config?.rowSeparator || '\n')) || '\n'
  const items = designerPlainTextTemplateItems(value)
  return items.map((item, index) => renderDesignerPlainTextTemplate(template, designerPlainTextTemplateContext(item, index, items.length))).join(separator)
}

function decodeDesignerExportTextEscapes(value: string): string {
  return value
    .replace(/\\\\/g, '\\')
    .replace(/\\r/g, '\r')
    .replace(/\\n/g, '\n')
    .replace(/\\t/g, '\t')
}

function designerPlainTextTemplateItems(value: unknown): unknown[] {
  const dataItems = designerExportDataItemsFromValue(value)
  const flatDetailRows = flattenDesignerDetailResultsForCsv(dataItems)
  if (flatDetailRows.length > 0) return flatDetailRows
  if (isPlainObject(value)) return [value]
  return dataItems
}

function designerPlainTextTemplateContext(item: unknown, index: number, total: number): Record<string, unknown> {
  const row = recordFromUnknown(item)
  return {
    ...row,
    index,
    rowNumber: index + 1,
    total,
    item,
    row: item,
    value: item,
  }
}

function renderDesignerPlainTextTemplate(template: string, context: Record<string, unknown>): string {
  return template.replace(/\{\{\s*([^{}]+?)\s*\}\}/g, (_, rawPath: string) => {
    let path = rawPath.trim()
    ;['item.', 'row.', '$item.', '$row.'].forEach(prefix => {
      if (path.startsWith(prefix)) path = path.slice(prefix.length)
    })
    const { value, found } = designerDataPathGet(context, path)
    return found ? designerExportComparableString(value) : ''
  })
}

function designerDataPathGet(value: unknown, path: string): { value: unknown; found: boolean } {
  const parts = path.trim().replace(/^\./, '').split('.').filter(Boolean)
  let current = value
  if (parts.length === 0) return { value: current, found: true }
  for (const part of parts) {
    if (Array.isArray(current)) {
      const index = Number(part)
      if (!Number.isInteger(index) || index < 0 || index >= current.length) return { value: undefined, found: false }
      current = current[index]
      continue
    }
    if (isPlainObject(current)) {
      const record = recordFromUnknown(current)
      if (!Object.prototype.hasOwnProperty.call(record, part)) return { value: undefined, found: false }
      current = record[part]
      continue
    }
    return { value: undefined, found: false }
  }
  return { value: current, found: true }
}

function designerExportPayloadEmpty(value: unknown): boolean {
  if (value === undefined || value === null) return true
  if (typeof value === 'string') return value.trim() === ''
  if (Array.isArray(value)) return value.length === 0
  if (isPlainObject(value)) return Object.keys(value).length === 0
  return false
}

export function designerExportSourceText(value: string): string {
  return dataToExportOptions.find(option => option.value === value)?.label || value || '数据列'
}

export function designerExportTypeText(value: DesignerExportFormat): string {
  return dataExportOptions.find(option => option.value === value)?.label || value
}
