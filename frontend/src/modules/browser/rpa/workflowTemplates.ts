import templateAsset from '@rpa-contracts/workflow-templates.v1.json'
import type { WorkflowDefinition, WorkflowEdge, WorkflowEdgePathStrategy, WorkflowEdgeType, WorkflowNode } from './types'
import { rpaCatalogNodeFor } from './nodeCatalog'

export type WorkflowNodeIDFactory = (nodeType: string, logicalRef: string) => string

function deepFreeze<T>(value: T): T {
  if (value && typeof value === 'object' && !Object.isFrozen(value)) {
    Object.freeze(value)
    Object.values(value as Record<string, unknown>).forEach(item => deepFreeze(item))
  }
  return value
}

export const workflowTemplateBlueprints = deepFreeze(structuredClone(templateAsset.templates))

export function instantiateWorkflowTemplate(key: string, createNodeID: WorkflowNodeIDFactory): WorkflowDefinition {
  const template = workflowTemplateBlueprints.find(item => item.key === key)
  if (!template) throw new Error(`Unknown RPA workflow template: ${key}`)
  const ids = new Map(template.nodes.map(node => [node.ref, createNodeID(node.type, node.ref)]))
  const nodes: WorkflowNode[] = template.nodes.map(node => ({
    id: ids.get(node.ref) || '', type: node.type, label: node.label, x: node.x, y: node.y,
    config: designerTemplateConfig(node.type, node.config),
  }))
  const edges: WorkflowEdge[] = template.edges.map(edge => {
    const optional = edge as unknown as Record<string, unknown>
    const source = ids.get(edge.sourceRef) || ''
    const target = ids.get(edge.targetRef) || ''
    const edgeType = (edge.edgeType || 'normal') as WorkflowEdgeType
    return {
      id: `edge-${source}-${target}-${edgeType}`, source, target,
      label: edge.label || '', edgeType,
      pathStrategy: (edge.pathStrategy || 'bezier') as WorkflowEdgePathStrategy,
      condition: typeof optional.condition === 'string' ? optional.condition : '',
      description: typeof optional.description === 'string' ? optional.description : '',
    }
  })
  return {
    schemaVersion: template.schemaVersion,
    nodes,
    edges,
    variables: structuredClone(template.variables) as unknown as Record<string, string>,
    settings: structuredClone(template.settings) as unknown as Record<string, string>,
  }
}

function designerTemplateConfig(nodeType: string, config: Record<string, unknown>): Record<string, unknown> {
  const defaults = rpaCatalogNodeFor(nodeType)?.defaultConfig as Record<string, unknown> | undefined
  return Object.fromEntries(Object.entries(structuredClone(config)).map(([key, value]) => {
    const defaultValue = defaults?.[key]
    if (typeof defaultValue === 'string' && (typeof value === 'number' || typeof value === 'boolean')) return [key, String(value)]
    return [key, value]
  }))
}

export function workflowTemplateKeys(): string[] {
  return workflowTemplateBlueprints.map(template => template.key)
}
