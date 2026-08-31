import { configArray, configToText, recordFromUnknown } from '../model/configValue'
import { sanitizeFileSegment } from '../model/download'
import { makeShortID } from '../model/ids'
import type { WorkflowNodeConfig } from '../model/types'

export type DataMappingFieldRow = {
  id: string
  sourceName: string
  sourcePath: string
  outputName: string
}

export const dataMappingPathPresets = [
  'target.itemId',
  'target.detailUrl',
  'target.sourceUrl',
  'details.shopName',
  'details.detailTitle',
  'details.category',
  'skus.0.price',
  'skus.0.颜色分类',
  'skus.0.尺寸',
  'itemId',
  'detailUrl',
  'shopName',
  'detailTitle',
  'price',
  '颜色分类',
  '尺寸',
]

export function dataMappingRowsFromValue(value: unknown): DataMappingFieldRow[] {
  return configArray<unknown>(value).flatMap((item, index) => {
    const row = recordFromUnknown(item)
    const sourceName = configToText(row.name || row.source || row.sourceName)
    const sourcePath = configToText(row.path || row.dataPath || row.sourcePath)
    const directOutputName = configToText(row.outputName || row.destination || row.destinationName || row.destName || row.targetName)
    const destinations = configArray<unknown>(row.destinations).map(destination => recordFromUnknown(destination))
    if (destinations.length === 0) {
      return [{
        id: configToText(row.id) || dataMappingStableRowId(sourceName, sourcePath, directOutputName, index),
        sourceName,
        sourcePath,
        outputName: directOutputName,
      }]
    }
    return destinations.map((destination, destinationIndex) => {
      const outputName = configToText(destination.name || destination.destination || destination.destName || directOutputName)
      return {
        id: configToText(row.id) || dataMappingStableRowId(sourceName, sourcePath, outputName, index + destinationIndex),
        sourceName,
        sourcePath,
        outputName,
      }
    })
  })
}

export function dataMappingConfigFromRows(rows: DataMappingFieldRow[]): WorkflowNodeConfig[] {
  return rows.map(row => {
    const sourceName = row.sourceName.trim()
    const sourcePath = row.sourcePath.trim()
    const outputName = row.outputName.trim()
    const fallbackName = sourceName || dataMappingLastPathSegment(sourcePath) || outputName
    const config: WorkflowNodeConfig = {
      id: row.id || makeShortID('mapping'),
      name: fallbackName,
    }
    if (sourcePath) config.path = sourcePath
    if (outputName) {
      config.outputName = outputName
      config.destinations = [{ name: outputName }]
    }
    return config
  })
}

export function dataMappingStableRowId(sourceName: string, sourcePath: string, outputName: string, index: number): string {
  return `mapping-${index + 1}-${sanitizeFileSegment(outputName || sourceName || sourcePath || 'blank')}`
}

export function dataMappingLastPathSegment(path: string): string {
  const parts = path.split('.').map(part => part.trim()).filter(Boolean)
  for (let index = parts.length - 1; index >= 0; index -= 1) {
    if (!/^\d+$/.test(parts[index])) return parts[index]
  }
  return ''
}
