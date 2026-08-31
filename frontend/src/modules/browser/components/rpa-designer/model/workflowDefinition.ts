import { normalizeEdgePathStrategy, normalizeEdgeType } from '../canvas/canvasModel'
import { createStarterDefinition } from '../workflow/workflowTemplates'
import { cloneConfig, configToBool, configToText, toConfigRecord, toStringRecord } from './configValue'
import { makeNodeID } from './ids'
import { blockTemplateFor, blockTemplates, normalizeBlockType } from './nodeCatalog'
import { defaultEmailCodeRegex } from './options'
import type { RpaBlockType, WorkflowDefinition, WorkflowEdge, WorkflowNode, WorkflowNodeConfig } from './types'
export { stringifyWorkflowDefinition } from '../../../rpa/workflowDefinition'

export function parseWorkflowDefinition(value: string): WorkflowDefinition {
  try {
    const raw = JSON.parse(value || '{}') as Partial<WorkflowDefinition>
    const nodes = Array.isArray(raw.nodes) ? raw.nodes.map(normalizeNode).filter(Boolean) as WorkflowNode[] : []
    const edges = Array.isArray(raw.edges) ? raw.edges.map(normalizeEdge).filter(Boolean) as WorkflowEdge[] : []
    return {
      schemaVersion: Number(raw.schemaVersion) || 1,
      nodes,
      edges,
      variables: toStringRecord(raw.variables),
      settings: toStringRecord(raw.settings),
    }
  } catch {
    return createStarterDefinition()
  }
}

function normalizeNode(value: unknown): WorkflowNode | null {
  if (!value || typeof value !== 'object') return null
  const raw = value as Partial<WorkflowNode>
  const type = normalizeBlockType(raw.type)
  const rawConfig = toConfigRecord(raw.config)
  const config = {
    ...cloneConfig(blockTemplateFor(type).defaultConfig),
    ...rawConfig,
  }
  return {
    id: typeof raw.id === 'string' && raw.id ? raw.id : makeNodeID(type),
    type,
    label: typeof raw.label === 'string' && raw.label ? raw.label : blockTemplateFor(type).label,
    x: typeof raw.x === 'number' ? raw.x : 120,
    y: typeof raw.y === 'number' ? raw.y : 120,
    config: normalizeNodeConfigForType(type, config, rawConfig),
  }
}

export function normalizeNodeConfigForType(type: RpaBlockType, config: WorkflowNodeConfig, rawConfig: WorkflowNodeConfig): WorkflowNodeConfig {
  if (type === 'email') {
    const codeRegex = configToText(rawConfig.codeRegex).trim()
    const codeExtractionSource = configToText(rawConfig.codeExtractionSource).trim().toLowerCase()
    const normalizedSource = ['body', 'subject', 'subject-body'].includes(codeExtractionSource) ? codeExtractionSource : 'body'
    if (!codeRegex || codeRegex === '\\b([0-9]{4,8})\\b') {
      config = { ...config, codeRegex: defaultEmailCodeRegex, codeExtractionSource: normalizedSource }
    } else if (config.codeExtractionSource !== normalizedSource) {
      config = { ...config, codeExtractionSource: normalizedSource }
    }
  }
  if (type === 'close-tab') {
    const requestedCloseType = configToText(rawConfig.closeType || config.closeType).trim().toLowerCase()
    const closeType = ['tab', 'window', 'instance'].includes(requestedCloseType) ? requestedCloseType : 'tab'
    const explicitCloseTarget = configToText(rawConfig.closeTarget).trim().toLowerCase()
    const legacyActiveTab = configToBool(rawConfig.activeTab ?? config.activeTab ?? true)
    const requestedCloseTarget = explicitCloseTarget || (legacyActiveTab ? 'active-tab' : configToText(rawConfig.url).trim() ? 'url-match' : 'active-tab')
    const closeTarget = ['active-tab', 'last-detail-target', 'url-match'].includes(requestedCloseTarget)
      ? requestedCloseTarget
      : 'active-tab'
    return {
      ...config,
      closeType,
      closeTarget,
      activeTab: closeTarget === 'active-tab',
      allWindows: configToBool(rawConfig.allWindows ?? config.allWindows ?? false),
    }
  }
  if (type !== 'element-scroll') return config
  const scrollStrategy = configToText(rawConfig.scrollStrategy || rawConfig.scrollMode).trim()
  const withStrategy = scrollStrategy
    ? { ...config, scrollStrategy: scrollStrategy === 'continuous' || scrollStrategy === 'controlled' || scrollStrategy === 'single' ? scrollStrategy : 'single' }
    : configToBool(rawConfig.continuousScroll)
      ? { ...config, scrollStrategy: 'continuous' }
      : { ...config, scrollStrategy: configToText(config.scrollStrategy || 'single') || 'single' }
  if (configToText(rawConfig.scrollTarget).trim()) return withStrategy
  const selector = configToText(config.selector).trim().toLowerCase()
  const pageSelectors = new Set(['', 'html', 'body', 'document', 'window', 'document.scrollingelement'])
  return {
    ...withStrategy,
    scrollTarget: pageSelectors.has(selector) ? 'page' : 'element',
  }
}

function normalizeEdge(value: unknown): WorkflowEdge | null {
  if (!value || typeof value !== 'object') return null
  const raw = value as Partial<WorkflowEdge>
  if (!raw.source || !raw.target) return null
  return {
    id: typeof raw.id === 'string' && raw.id ? raw.id : `edge-${raw.source}-${raw.target}`,
    source: raw.source,
    target: raw.target,
    label: typeof raw.label === 'string' ? raw.label : '',
    condition: typeof raw.condition === 'string' ? raw.condition : '',
    edgeType: normalizeEdgeType(raw.edgeType),
    pathStrategy: normalizeEdgePathStrategy(raw.pathStrategy),
    description: typeof raw.description === 'string' ? raw.description : '',
  }
}

export function resolveSelectedNodeAfterHistory(definition: WorkflowDefinition, selectedNodeId: string): string {
  if (selectedNodeId && definition.nodes.some(node => node.id === selectedNodeId)) return selectedNodeId
  return definition.nodes[0]?.id || ''
}

export function isKnownBlockType(value: unknown): value is string {
  return typeof value === 'string' && blockTemplates.some(template => template.type === value)
}
