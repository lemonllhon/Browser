import { configArray, configToBool, configToText, isPlainObject, recordFromUnknown } from '../model/configValue'
import { updateConfigWithManualSelectorEdit } from '../../../rpa/selectorAssignments'
import type {
  BlockGroupKey,
  WorkflowDefinition,
  WorkflowEdgePathStrategy,
  WorkflowEdgeType,
  WorkflowNode,
  WorkflowNodeConfig,
} from '../model/types'
import type { BlockLibraryPinnedState, BlockTemplate, GroupedBlockTemplates } from './types'

export const blockGroupOrder: BlockGroupKey[] = ['通用', '浏览器', 'Web 点击互动', '控制流', '数据', 'AI']
export const canvasDropBlockMime = 'application/x-rpa-block'
export const edgeTypeOptions = [
  { value: 'normal', label: '普通连线' },
  { value: 'success', label: '成功连线' },
  { value: 'fallback', label: '失败兜底 / fallback' },
  { value: 'condition-true', label: '真：条件成立 / 循环体' },
  { value: 'condition-false', label: '假：条件不成立 / 循环结束' },
]
export const edgePathStrategyOptions = [
  { value: 'bezier', label: '贝塞尔曲线' },
  { value: 'straight', label: '直线' },
  { value: 'step', label: '折线路径' },
]

export function normalizeEdgeType(value: unknown): WorkflowEdgeType {
  return edgeTypeOptions.some(option => option.value === value) ? value as WorkflowEdgeType : 'normal'
}

export function normalizeEdgePathStrategy(value: unknown): WorkflowEdgePathStrategy {
  return edgePathStrategyOptions.some(option => option.value === value) ? value as WorkflowEdgePathStrategy : 'bezier'
}

export function edgeTypeLabel(value: unknown): string {
  const normalized = normalizeEdgeType(value)
  return edgeTypeOptions.find(option => option.value === normalized)?.label || normalized
}

export function edgePathStrategyLabel(value: unknown): string {
  const normalized = normalizeEdgePathStrategy(value)
  return edgePathStrategyOptions.find(option => option.value === normalized)?.label || normalized
}

export function nodeLabel(definition: WorkflowDefinition, nodeId: string): string {
  return definition.nodes.find(node => node.id === nodeId)?.label || nodeId
}

export function isNodeDisabled(node: WorkflowNode): boolean {
  return configToBool(node.config.disableBlock)
}

export function isNodeBreakpoint(node: WorkflowNode): boolean {
  return configToBool(node.config.debugBreakpoint)
}

export function nodeNote(node: WorkflowNode): string {
  return configToText(node.type === 'note' ? node.config.note : node.config.description || node.config.note || '').trim()
}

export function normalizeBlockLibraryPinnedState(value: unknown, knownBlockTypes: ReadonlySet<string>): BlockLibraryPinnedState {
  const parsed = value && typeof value === 'object' ? value as Partial<BlockLibraryPinnedState> : {}
  return {
    favorites: Array.isArray(parsed.favorites) ? parsed.favorites.filter(item => typeof item === 'string' && knownBlockTypes.has(item)) : [],
    pinned: Array.isArray(parsed.pinned) ? parsed.pinned.filter(item => typeof item === 'string' && knownBlockTypes.has(item)) : [],
  }
}

export function sortBlockTemplatesForLibrary(
  blocks: BlockTemplate[],
  pinnedState: BlockLibraryPinnedState,
  registry: BlockTemplate[],
): BlockTemplate[] {
  return [...blocks].sort((a, b) => {
    const aPinned = pinnedState.pinned.includes(a.type) ? 0 : 1
    const bPinned = pinnedState.pinned.includes(b.type) ? 0 : 1
    if (aPinned !== bPinned) return aPinned - bPinned
    const aFavorite = pinnedState.favorites.includes(a.type) ? 0 : 1
    const bFavorite = pinnedState.favorites.includes(b.type) ? 0 : 1
    if (aFavorite !== bFavorite) return aFavorite - bFavorite
    return registry.indexOf(a) - registry.indexOf(b)
  })
}

export function groupBlockTemplatesForLibrary(
  registry: BlockTemplate[],
  search: string,
  pinnedState: BlockLibraryPinnedState,
): GroupedBlockTemplates[] {
  const query = search.trim().toLowerCase()
  return blockGroupOrder.map(group => ({
    group,
    blocks: sortBlockTemplatesForLibrary(registry.filter(template => {
      if (template.group !== group) return false
      if (!query) return true
      return [template.label, template.type, template.description, template.automaCategory, template.editComponent, template.runnerHandler]
        .join(' ')
        .toLowerCase()
        .includes(query)
    }), pinnedState, registry),
  })).filter(item => item.blocks.length > 0)
}

export function toggleString(values: string[], value: string): string[] {
  return values.includes(value) ? values.filter(item => item !== value) : [...values, value]
}

export function dataTransferHasType(dataTransfer: Pick<DataTransfer, 'types'>, type: string): boolean {
  return Array.from(dataTransfer.types).includes(type)
}

type RuntimeVariableRename = {
  from: string
  to: string
}

function effectiveRuntimeOutputVariableName(value: unknown, fallback: string): string {
  const text = configToText(value).trim()
  return text || fallback
}

function runtimeVariableRenamesForConfigChange(node: WorkflowNode, key: string, value: unknown): RuntimeVariableRename[] {
  if (node.type === 'sms-verification' && ['phoneVariableName', 'codeVariableName', 'activationIdVariableName', 'resultVariableName'].includes(key)) {
    const fallback = { phoneVariableName: 'phoneNumber', codeVariableName: 'smsCode', activationIdVariableName: 'activationId', resultVariableName: 'smsResult' }[key] || ''
    const from = effectiveRuntimeOutputVariableName(node.config[key], fallback)
    const to = effectiveRuntimeOutputVariableName(value, fallback)
    return from && to && from !== to ? [{ from, to }] : []
  }
  if (node.type === 'email' && (key === 'emailVariableName' || key === 'codeVariableName')) {
    const fallback = key === 'emailVariableName' ? 'emailAddress' : 'emailCode'
    const from = effectiveRuntimeOutputVariableName(node.config[key], fallback)
    const to = effectiveRuntimeOutputVariableName(value, fallback)
    return from && to && from !== to ? [{ from, to }] : []
  }
  if (['random-generator', 'text-split'].includes(node.type) && key === 'variableName') {
    const fallback = node.type === 'text-split' ? 'splitResult' : 'generatedValue'
    const from = effectiveRuntimeOutputVariableName(node.config[key], fallback)
    const to = effectiveRuntimeOutputVariableName(value, fallback)
    return from && to && from !== to ? [{ from, to }] : []
  }
  if (node.type === 'random-generator' && key === 'outputs') {
    const previousRows = configArray<unknown>(node.config.outputs)
    const nextRows = configArray<unknown>(value)
    const renames: RuntimeVariableRename[] = []
    nextRows.forEach((item, index) => {
      const previous = recordFromUnknown(previousRows[index])
      const next = recordFromUnknown(item)
      const legacyName = index === 0 && previousRows.length === 0 ? node.config.variableName : ''
      const from = effectiveRuntimeOutputVariableName(previous.variableName || previous.outputVariableName || previous.name || legacyName, '')
      const to = effectiveRuntimeOutputVariableName(next.variableName || next.outputVariableName || next.name, '')
      if (from && to && from !== to) renames.push({ from, to })
    })
    return renames
  }
  return []
}

function replaceRuntimeVariableTemplate(value: string, renames: RuntimeVariableRename[]): string {
  return renames.reduce((result, rename) => result
    .split(`{{variables.${rename.from}}}`)
    .join(`{{variables.${rename.to}}}`)
    .split(`{{variables.${rename.from}.`)
    .join(`{{variables.${rename.to}.`), value)
}

function renameRuntimeVariableReferences(
  value: unknown,
  renames: RuntimeVariableRename[],
  contextKey = '',
  variableObject = false,
): unknown {
  if (typeof value === 'string') {
    const templateValue = replaceRuntimeVariableTemplate(value, renames)
    const directVariableReference = ['valueVariableName', 'inputVariableName', 'varSourceName', 'sourceEmailVariableName', 'receiveEmailVariableName'].includes(contextKey)
    if (!variableObject && !directVariableReference) return templateValue
    const path = value.trim()
    for (const rename of renames) {
      for (const prefix of ['', 'variables.']) {
        const from = `${prefix}${rename.from}`
        if (path === from || path.startsWith(`${from}.`)) {
          return value.replace(path, `${prefix}${rename.to}${path.slice(from.length)}`)
        }
      }
    }
    return templateValue
  }
  if (Array.isArray(value)) return value.map(item => renameRuntimeVariableReferences(item, renames, contextKey, variableObject))
  if (!isPlainObject(value)) return value

  const record = recordFromUnknown(value)
  const isVariableObject = variableObject || configToText(record.type).trim().toLowerCase() === 'variable'
  return Object.fromEntries(Object.entries(record).map(([key, item]) => [
    key,
    renameRuntimeVariableReferences(item, renames, key, isVariableObject),
  ]))
}

function downstreamWorkflowNodeIds(definition: WorkflowDefinition, sourceNodeId: string): Set<string> {
  const outgoing = new Map<string, string[]>()
  definition.edges.forEach(edge => {
    const targets = outgoing.get(edge.source) || []
    targets.push(edge.target)
    outgoing.set(edge.source, targets)
  })

  const downstream = new Set<string>()
  const queue = [...(outgoing.get(sourceNodeId) || [])]
  while (queue.length > 0) {
    const nodeId = queue.shift()
    if (!nodeId || downstream.has(nodeId)) continue
    downstream.add(nodeId)
    queue.push(...(outgoing.get(nodeId) || []))
  }
  return downstream
}

export function updateWorkflowNodeConfigWithRuntimeRenames(
  definition: WorkflowDefinition,
  nodeId: string,
  key: string,
  value: unknown,
): WorkflowDefinition {
  const sourceNode = definition.nodes.find(node => node.id === nodeId)
  if (!sourceNode) return definition
  const renames = runtimeVariableRenamesForConfigChange(sourceNode, key, value)
  const downstreamIds = renames.length > 0 ? downstreamWorkflowNodeIds(definition, nodeId) : new Set<string>()

  return {
    ...definition,
    nodes: definition.nodes.map(node => {
      if (node.id === nodeId) return { ...node, config: updateConfigWithManualSelectorEdit(node.type, node.config, key, value) }
      if (!downstreamIds.has(node.id)) return node
      return {
        ...node,
        config: renameRuntimeVariableReferences(node.config, renames) as WorkflowNodeConfig,
      }
    }),
  }
}
