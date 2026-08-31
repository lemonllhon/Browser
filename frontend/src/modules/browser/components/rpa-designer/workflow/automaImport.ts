import type { BlockTemplate } from '../canvas/types'
import {
  arrayFromUnknown,
  cloneConfig,
  configToText,
  finiteNumberFromUnknown,
  recordFromUnknown,
  stringFromUnknown,
  stringifyConfigValue,
  toConfigRecord,
  toStringRecord,
} from '../model/configValue'
import { makeNodeID } from '../model/ids'
import type {
  RpaBlockType,
  WorkflowDefinition,
  WorkflowEdge,
  WorkflowEdgeType,
  WorkflowNode,
  WorkflowNodeConfig,
} from '../model/types'
import type { DesignerWorkflowImportItem } from './types'
import { normalizeRpaCatalogNodeType } from '../../../rpa/nodeCatalog'

export type AutomaWorkflowImportRecord = Record<string, unknown>

type AutomaDrawflowNodeRecord = Record<string, unknown>

type AutomaDrawflowEdgeRecord = Record<string, unknown>

export type AutomaImportDependencies = {
  blockTemplateFor: (type: RpaBlockType) => BlockTemplate
  isKnownBlockType: (value: unknown) => boolean
  normalizeNodeConfigForType: (type: RpaBlockType, config: WorkflowNodeConfig, rawConfig: WorkflowNodeConfig) => WorkflowNodeConfig
  stringifyWorkflowDefinition: (definition: WorkflowDefinition) => string
}

export function normalizeLegacyBlockType(value: unknown): RpaBlockType {
  const rawType = typeof value === 'string' ? value : ''
  return (normalizeRpaCatalogNodeType(rawType) || rawType) as RpaBlockType
}

export function normalizeAutomaWorkflowImportItem(record: AutomaWorkflowImportRecord, dependencies: AutomaImportDependencies): DesignerWorkflowImportItem {
  const definition = automaWorkflowDefinitionFromRecord(record, dependencies)
  const importedName = stringFromUnknown(record.name) || stringFromUnknown(record.workflowName) || 'Automa 导入工作流'
  const description = stringFromUnknown(record.description) || stringFromUnknown(record.remark)
  return {
    sourceWorkflowId: stringFromUnknown(record.id) || stringFromUnknown(record.workflowId),
    name: importedName,
    remark: description ? `${description}\n\n来源: Automa JSON` : '来源: Automa JSON',
    definitionJson: dependencies.stringifyWorkflowDefinition(definition),
  }
}

export function hasDesignerWorkflowDefinition(record: Record<string, unknown>): boolean {
  if (typeof record.definitionJson === 'string' && record.definitionJson.trim()) return true
  const definition = record.definition || record.workflowDefinition
  if (definition && typeof definition === 'object' && !Array.isArray(definition)) return true
  return Array.isArray(record.nodes) && Array.isArray(record.edges) && (
    record.schemaVersion !== undefined ||
    record.variables !== undefined ||
    record.settings !== undefined
  )
}

export function isAutomaWorkflowRecord(record: Record<string, unknown>): boolean {
  return Boolean(automaDrawflowFromRecord(record))
}

export function automaWorkflowDefinitionFromRecord(record: AutomaWorkflowImportRecord, dependencies: AutomaImportDependencies): WorkflowDefinition {
  const drawflow = automaDrawflowFromRecord(record)
  if (!drawflow) throw new Error('Automa JSON 缺少 drawflow.nodes/edges 或 drawflow.Home.data')
  const nodes = automaArrayFromCollection(drawflow.nodes).map(value => normalizeAutomaNode(value, dependencies)).filter(Boolean) as WorkflowNode[]
  const edges = automaArrayFromCollection(drawflow.edges).map(normalizeAutomaEdge).filter(Boolean) as WorkflowEdge[]
  const globalData = automaGlobalDataFromRecord(record)
  const table = record.table ?? record.dataColumns
  const settings = {
    ...toStringRecord(record.settings),
    automaImportSource: 'automa-json',
    automaId: stringFromUnknown(record.id),
    automaFolderId: stringFromUnknown(record.folderId),
    automaIcon: stringFromUnknown(record.icon),
    automaCreatedAt: stringFromUnknown(record.createdAt),
    automaUpdatedAt: stringFromUnknown(record.updatedAt),
    automaVersion: stringFromUnknown(record.version),
    automaExtVersion: stringFromUnknown(record.extVersion),
    automaIsDisabled: stringifyConfigValue(record.isDisabled),
    automaTrigger: configToText(record.trigger),
    automaGlobalData: configToText(globalData),
    automaTable: configToText(table),
    automaDataColumns: configToText(record.dataColumns),
  }
  return {
    schemaVersion: 1,
    nodes,
    edges,
    variables: toStringRecord(globalData),
    settings,
  }
}

function automaDrawflowFromRecord(record: AutomaWorkflowImportRecord): Record<string, unknown> | null {
  const rawDrawflow = record.drawflow !== undefined ? parseAutomaObject(record.drawflow) : null
  if (rawDrawflow) {
    const current = automaNormalizeCurrentDrawflow(rawDrawflow)
    if (current) return current
    const legacy = automaLegacyDrawflowToVueFlow(rawDrawflow)
    if (legacy) return legacy
  }
  const current = automaNormalizeCurrentDrawflow(record)
  if (current && !hasDesignerWorkflowDefinition(record)) return current
  const legacy = automaLegacyDrawflowToVueFlow(record)
  return legacy
}

function automaNormalizeCurrentDrawflow(drawflow: Record<string, unknown>): Record<string, unknown> | null {
  const nodes = automaArrayFromCollection(drawflow.nodes)
  const edges = automaArrayFromCollection(drawflow.edges)
  if (nodes.length === 0) return null
  return {
    ...drawflow,
    nodes,
    edges,
    x: finiteNumberFromUnknown(drawflow.x, 0),
    y: finiteNumberFromUnknown(drawflow.y, 0),
    zoom: finiteNumberFromUnknown(drawflow.zoom, 1),
  }
}

function automaLegacyDrawflowToVueFlow(drawflow: Record<string, unknown>): Record<string, unknown> | null {
  const home = automaLegacyHomeData(drawflow)
  if (Object.keys(home).length === 0) return null
  const nodes: AutomaDrawflowNodeRecord[] = []
  const edges: AutomaDrawflowEdgeRecord[] = []
  Object.entries(home).forEach(([blockKey, value]) => {
    const block = recordFromUnknown(value)
    const id = stringFromUnknown(block.id) || blockKey
    nodes.push({
      id,
      label: stringFromUnknown(block.name) || stringFromUnknown(block.label) || 'unknown',
      type: stringFromUnknown(block.html) || stringFromUnknown(block.type) || 'BlockBasic',
      position: {
        x: finiteNumberFromUnknown(block.pos_x, 120),
        y: finiteNumberFromUnknown(block.pos_y, 120),
      },
      data: {
        ...recordFromUnknown(block.data),
        automaLegacyBlockKey: blockKey,
      },
    })
    const outputs = recordFromUnknown(block.outputs)
    Object.entries(outputs).forEach(([outputKey, outputValue]) => {
      const output = recordFromUnknown(outputValue)
      const outputToken = automaOutputTokenFromLegacyKey(outputKey)
      arrayFromUnknown(output.connections).forEach((connection, connectionIndex) => {
        const connectionRecord = recordFromUnknown(connection)
        const target = stringFromUnknown(connectionRecord.node)
        if (!target) return
        edges.push({
          id: `automa-legacy-edge-${id}-${outputToken}-${target}-${connectionIndex}`,
          source: id,
          target,
          sourceHandle: `${id}-output-${outputToken}`,
          targetHandle: `${target}-${stringFromUnknown(connectionRecord.input).replace('_', '-') || 'input-1'}`,
        })
      })
    })
  })
  return { nodes, edges, x: finiteNumberFromUnknown(drawflow.x, 0), y: finiteNumberFromUnknown(drawflow.y, 0), zoom: finiteNumberFromUnknown(drawflow.zoom, 1) }
}

function automaLegacyHomeData(drawflow: Record<string, unknown>): Record<string, unknown> {
  const candidates = [
    recordFromUnknown(recordFromUnknown(recordFromUnknown(drawflow.drawflow).Home).data),
    recordFromUnknown(recordFromUnknown(drawflow.Home).data),
    recordFromUnknown(recordFromUnknown(recordFromUnknown(recordFromUnknown(drawflow.drawflow).drawflow).Home).data),
  ]
  return candidates.find(candidate => Object.keys(candidate).length > 0) || {}
}

function automaArrayFromCollection(value: unknown): unknown[] {
  if (Array.isArray(value)) return value
  const record = recordFromUnknown(value)
  return Object.entries(record).map(([key, item]) => {
    const itemRecord = recordFromUnknown(item)
    return Object.keys(itemRecord).length > 0 && itemRecord.id === undefined ? { ...itemRecord, id: key } : item
  })
}

function automaGlobalDataFromRecord(record: AutomaWorkflowImportRecord): unknown {
  const raw = record.globalData
  if (typeof raw !== 'string') return raw
  const trimmed = raw.trim()
  if (!trimmed) return {}
  try {
    return JSON.parse(trimmed) as unknown
  } catch {
    return raw
  }
}

function parseAutomaObject(value: unknown): Record<string, unknown> | null {
  if (typeof value === 'string') {
    try {
      const parsed = JSON.parse(value) as unknown
      return recordFromUnknown(parsed)
    } catch {
      throw new Error('Automa drawflow 不是合法 JSON')
    }
  }
  const record = recordFromUnknown(value)
  return Object.keys(record).length > 0 ? record : null
}

function normalizeAutomaNode(value: unknown, dependencies: AutomaImportDependencies): WorkflowNode | null {
  const raw = recordFromUnknown(value)
  if (Object.keys(raw).length === 0) return null
  const data = toConfigRecord(raw.data)
  const rawLabel = stringFromUnknown(raw.label) || stringFromUnknown(raw.name) || stringFromUnknown(data.type) || stringFromUnknown(data.blockType)
  const rawComponent = stringFromUnknown(raw.type) || stringFromUnknown(raw.html)
  const type = knownTraceBlockTypeFromAutomaNode(raw, data, dependencies)
  const position = recordFromUnknown(raw.position)
  const computedPosition = recordFromUnknown(raw.computedPosition)
  const x = finiteNumberFromUnknown(position.x, finiteNumberFromUnknown(computedPosition.x, finiteNumberFromUnknown(raw.pos_x, 120)))
  const y = finiteNumberFromUnknown(position.y, finiteNumberFromUnknown(computedPosition.y, finiteNumberFromUnknown(raw.pos_y, 120)))
  if (!type) {
    return {
      id: stringFromUnknown(raw.id) || makeNodeID('automa-unsupported'),
      type: 'note',
      label: rawLabel ? `未兼容: ${rawLabel}` : '未兼容 Automa 节点',
      x,
      y,
      config: {
        ...cloneConfig(dependencies.blockTemplateFor('note').defaultConfig),
        note: rawLabel ? `Automa 节点「${rawLabel}」暂未在 Trace RPA 中实现，原始配置已保留。` : 'Automa 节点暂未在 Trace RPA 中实现，原始配置已保留。',
        color: 'yellow',
        automaUnsupported: true,
        automaOriginalLabel: rawLabel,
        automaOriginalType: rawComponent,
        automaOriginalNodeId: stringFromUnknown(raw.id),
        automaOriginalData: data,
      },
    }
  }
  const config = {
    ...cloneConfig(dependencies.blockTemplateFor(type).defaultConfig),
    ...data,
    automaOriginalLabel: rawLabel,
    automaOriginalType: rawComponent,
    automaOriginalNodeId: stringFromUnknown(raw.id),
  }
  return {
    id: stringFromUnknown(raw.id) || makeNodeID(type),
    type,
    label: dependencies.blockTemplateFor(type).label,
    x,
    y,
    config: dependencies.normalizeNodeConfigForType(type, config, data),
  }
}

function normalizeAutomaEdge(value: unknown, index: number): WorkflowEdge | null {
  const raw = recordFromUnknown(value)
  const source = stringFromUnknown(raw.source)
  const target = stringFromUnknown(raw.target)
  if (!source || !target) return null
  const outputToken = automaOutputTokenFromHandle(stringFromUnknown(raw.sourceHandle) || stringFromUnknown(raw.output) || stringFromUnknown(raw.outputName))
  const edgeType = automaEdgeTypeFromOutputToken(outputToken)
  return {
    id: stringFromUnknown(raw.id) || `automa-edge-${source}-${outputToken || '1'}-${target}-${index}`,
    source,
    target,
    label: stringFromUnknown(raw.label) || automaEdgeLabelFromOutputToken(outputToken),
    condition: automaEdgeConditionFromOutputToken(outputToken) || stringFromUnknown(recordFromUnknown(raw.data).condition),
    edgeType,
    pathStrategy: 'bezier',
    description: stringFromUnknown(raw.label) || '',
  }
}

function knownTraceBlockTypeFromAutomaNode(raw: Record<string, unknown>, data: WorkflowNodeConfig, dependencies: AutomaImportDependencies): RpaBlockType | null {
  const candidates = [
    raw.label,
    raw.name,
    data.type,
    data.blockType,
    data.taskId,
    data.taskID,
    data.blockId,
    data.blockID,
    data.automaId,
    data.automaID,
    data.name,
    data.label,
  ]
  for (const candidate of candidates) {
    const type = knownTraceBlockTypeFromAutomaLabel(candidate, dependencies)
    if (type) return type
  }
  const component = stringFromUnknown(raw.type) || stringFromUnknown(raw.html) || stringFromUnknown(data.component)
  return (normalizeRpaCatalogNodeType(component) || null) as RpaBlockType | null
}

function knownTraceBlockTypeFromAutomaLabel(value: unknown, dependencies: AutomaImportDependencies): RpaBlockType | null {
  const raw = stringFromUnknown(value)
  if (!raw) return null
  const direct = normalizeRpaCatalogNodeType(raw) || raw
  if (dependencies.isKnownBlockType(direct)) return direct
  const normalized = normalizeAutomaBlockAliasKey(raw)
  const aliased = normalizeRpaCatalogNodeType(normalized) || normalized
  return dependencies.isKnownBlockType(aliased) ? aliased : null
}

function normalizeAutomaBlockAliasKey(value: string): string {
  return value
    .trim()
    .replace(/([a-z0-9])([A-Z])/g, '$1-$2')
    .replace(/[\s_./:()]+/g, '-')
    .replace(/-+/g, '-')
    .replace(/^-|-$/g, '')
    .toLowerCase()
}

function automaOutputTokenFromHandle(handle: string): string {
  const normalized = handle.trim()
  if (!normalized) return '1'
  if (normalized === 'fallback') return 'fallback'
  const match = /(?:^|[-_])output[-_](.+)$/.exec(normalized)
  if (match?.[1]) return match[1]
  if (/^output[-_]?/.test(normalized)) return automaOutputTokenFromLegacyKey(normalized)
  return normalized
}

function automaOutputTokenFromLegacyKey(key: string): string {
  return key.replace(/^output[_-]?/, '') || '1'
}

function automaEdgeTypeFromOutputToken(token: string): WorkflowEdgeType {
  if (token === 'fallback' || token === '2') return 'fallback'
  if (token && token !== '1') return 'condition-true'
  return 'normal'
}

function automaEdgeLabelFromOutputToken(token: string): string {
  if (token === 'fallback' || token === '2') return 'Fallback'
  if (token && token !== '1') return token
  return ''
}

function automaEdgeConditionFromOutputToken(token: string): string {
  if (!token || token === '1' || token === '2' || token === 'fallback') return ''
  return token
}
