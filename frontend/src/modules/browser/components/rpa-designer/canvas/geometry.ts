import type { CSSProperties } from 'react'
import { clamp } from '../model/configValue'
import { rpaCatalogNodeFor } from '../../../rpa/nodeCatalog'
import type { WorkflowDefinition, WorkflowEdge, WorkflowEdgeType, WorkflowNode } from '../model/types'
import type { CanvasRect, CanvasSelectionState, CanvasSize, RenderedEdge } from './types'

export const canvasWidth = 1320
export const canvasHeight = 900
export const canvasExpansionPaddingX = 560
export const canvasExpansionPaddingY = 360
export const workflowNodeWidth = 218
export const workflowNodeHeight = 108
export const workflowNodeOutputX = 214
export const workflowNodeInputX = -4
export const workflowNodePortY = 54
export const workflowNodeControlTruePortY = 36
export const workflowNodeControlFalsePortY = 72
export const minCanvasZoom = 0.5
export const maxCanvasZoom = 1.8
export const canvasZoomStep = 0.1

export function workflowCanvasSize(
  nodes: WorkflowNode[],
  extraPoints: Array<{ x: number; y: number } | null | undefined> = [],
): CanvasSize {
  let minX = 0
  let minY = 0
  let maxX = canvasWidth
  let maxY = canvasHeight
  for (const node of nodes) {
    if (node.x < 0) minX = Math.min(minX, node.x - canvasExpansionPaddingX)
    if (node.y < 0) minY = Math.min(minY, node.y - canvasExpansionPaddingY)
    maxX = Math.max(maxX, node.x + workflowNodeWidth + canvasExpansionPaddingX)
    maxY = Math.max(maxY, node.y + workflowNodeHeight + canvasExpansionPaddingY)
  }
  for (const point of extraPoints) {
    if (!point) continue
    if (point.x < 0) minX = Math.min(minX, point.x - canvasExpansionPaddingX)
    if (point.y < 0) minY = Math.min(minY, point.y - canvasExpansionPaddingY)
    maxX = Math.max(maxX, point.x + canvasExpansionPaddingX)
    maxY = Math.max(maxY, point.y + canvasExpansionPaddingY)
  }
  const left = Math.floor(minX)
  const top = Math.floor(minY)
  const right = Math.ceil(Math.max(canvasWidth, maxX))
  const bottom = Math.ceil(Math.max(canvasHeight, maxY))
  return {
    width: Math.max(canvasWidth, right - left),
    height: Math.max(canvasHeight, bottom - top),
    left,
    top,
    offsetX: -left,
    offsetY: -top,
  }
}

export function roundZoom(value: number): number {
  return Math.round(value * 100) / 100
}

export function workflowNodeUsesControlFlowPorts(node: WorkflowNode | null | undefined, controlFlowBlockTypes: ReadonlySet<string>): boolean {
  if (!node) return false
  const catalogNode = rpaCatalogNodeFor(node.type)
  if (!catalogNode) return controlFlowBlockTypes.has(node.type)
  return catalogNode.ports.some((port) => {
    const conditional = port.edgeType === 'condition-true' || port.edgeType === 'condition-false'
    const requiredWhen = 'requiredWhen' in port ? port.requiredWhen as Record<string, unknown> : undefined
    return conditional && portConditionMatches(requiredWhen, node.config)
  })
}

function portConditionMatches(condition: Record<string, unknown> | undefined, config: WorkflowNode['config']): boolean {
  if (!condition || Object.keys(condition).length === 0) return true
  const key = String(condition.path || '').replace(/^\/config\//, '')
  const value = config?.[key]
  if (condition.op === 'equals') return value === condition.value
  if (condition.op === 'in' && Array.isArray(condition.values)) return condition.values.includes(value)
  return false
}

export function defaultWorkflowEdgeType(
  sourceNode: WorkflowNode | undefined,
  controlFlowBlockTypes: ReadonlySet<string>,
): WorkflowEdgeType {
  return workflowNodeUsesControlFlowPorts(sourceNode, controlFlowBlockTypes) ? 'condition-true' : 'normal'
}

export function workflowNodeOutputPortY(
  node: WorkflowNode,
  edgeType: WorkflowEdgeType | undefined,
  controlFlowBlockTypes: ReadonlySet<string>,
): number {
  if (!workflowNodeUsesControlFlowPorts(node, controlFlowBlockTypes)) return workflowNodePortY
  if (edgeType === 'condition-false' || edgeType === 'fallback') return workflowNodeControlFalsePortY
  if (edgeType === 'condition-true') return workflowNodeControlTruePortY
  return workflowNodePortY
}

export function renderedWorkflowEdges(
  definition: WorkflowDefinition,
  canvasSize: CanvasSize,
  controlFlowBlockTypes: ReadonlySet<string>,
): RenderedEdge[] {
  return definition.edges.flatMap(edge => {
    const source = definition.nodes.find(node => node.id === edge.source)
    const target = definition.nodes.find(node => node.id === edge.target)
    if (!source || !target) return []
    const startX = source.x + canvasSize.offsetX + workflowNodeOutputX
    const startY = source.y + canvasSize.offsetY + workflowNodeOutputPortY(source, edge.edgeType, controlFlowBlockTypes)
    const endX = target.x + canvasSize.offsetX + workflowNodeInputX
    const endY = target.y + canvasSize.offsetY + workflowNodePortY
    return [{
      ...edge,
      startX,
      startY,
      endX,
      endY,
      midX: Math.max(startX + 36, (startX + endX) / 2),
      midY: (startY + endY) / 2,
    }]
  })
}

export function edgePathD(edge: Pick<RenderedEdge, 'startX' | 'startY' | 'endX' | 'endY' | 'midX' | 'pathStrategy'>): string {
  const strategy = edge.pathStrategy || 'bezier'
  if (strategy === 'straight') return `M ${edge.startX} ${edge.startY} L ${edge.endX} ${edge.endY}`
  if (strategy === 'step') return `M ${edge.startX} ${edge.startY} L ${edge.midX} ${edge.startY} L ${edge.midX} ${edge.endY} L ${edge.endX} ${edge.endY}`
  return `M ${edge.startX} ${edge.startY} C ${edge.midX} ${edge.startY}, ${edge.midX} ${edge.endY}, ${edge.endX} ${edge.endY}`
}

export function edgeStrokeColor(edge: Pick<WorkflowEdge, 'edgeType'> & Partial<Pick<WorkflowEdge, 'id' | 'source' | 'target'>>): string {
  if (edge.edgeType === 'condition-true') return 'hsl(152 66% 40%)'
  if (edge.edgeType === 'condition-false') return 'hsl(352 78% 56%)'
  if (edge.edgeType === 'fallback') return 'hsl(36 88% 48%)'
  if (edge.edgeType === 'success') return 'hsl(204 76% 48%)'
  const hash = stableEdgeHash(`${edge.id || 'preview'}|${edge.source || ''}|${edge.target || ''}|${edge.edgeType || 'normal'}`)
  const hue = (hash * 137.508) % 360
  return `hsl(${Math.round(hue)} 76% 52%)`
}

export function edgeStrokeDash(edge: Pick<WorkflowEdge, 'edgeType'>): string {
  if (edge.edgeType === 'fallback') return '7 6'
  if (edge.edgeType === 'condition-true') return '10 4'
  if (edge.edgeType === 'condition-false') return '3 6'
  return '9 7'
}

export function edgeMotionDuration(edge: WorkflowEdge): number {
  const hash = stableEdgeHash(`duration|${edge.id}|${edge.source}|${edge.target}`)
  return 1.2 + (hash % 5) * 0.12
}

export function edgeMotionDelay(edge: WorkflowEdge): number {
  const hash = stableEdgeHash(`delay|${edge.id}|${edge.source}|${edge.target}`)
  return -((hash % 9) * 0.11)
}

function stableEdgeHash(value: string): number {
  let hash = 0
  for (let index = 0; index < value.length; index += 1) hash = (hash * 31 + value.charCodeAt(index)) >>> 0
  return hash
}

export function edgeLabel(edge: WorkflowEdge): string {
  const explicit = (edge.label || '').trim()
  if (explicit) return explicit
  if (edge.edgeType === 'condition-true') return '真'
  if (edge.edgeType === 'condition-false') return '假'
  if (edge.edgeType === 'fallback') return 'fallback'
  if (edge.edgeType === 'success') return 'success'
  return ''
}

export function normalizeSelectionRect(selection: CanvasSelectionState): CanvasRect {
  return {
    left: Math.min(selection.startX, selection.currentX),
    top: Math.min(selection.startY, selection.currentY),
    right: Math.max(selection.startX, selection.currentX),
    bottom: Math.max(selection.startY, selection.currentY),
  }
}

export function selectionMoved(selection: CanvasSelectionState): boolean {
  return Math.abs(selection.currentX - selection.startX) > 3 || Math.abs(selection.currentY - selection.startY) > 3
}

export function selectionBoxStyle(selection: CanvasSelectionState, canvasSize: CanvasSize): CSSProperties {
  const rect = normalizeSelectionRect(selection)
  return {
    left: rect.left + canvasSize.offsetX,
    top: rect.top + canvasSize.offsetY,
    width: Math.max(1, rect.right - rect.left),
    height: Math.max(1, rect.bottom - rect.top),
  }
}

export function rectsIntersect(a: CanvasRect, b: CanvasRect): boolean {
  return a.left <= b.right && a.right >= b.left && a.top <= b.bottom && a.bottom >= b.top
}

export function canvasPointFromClient(
  clientX: number,
  clientY: number,
  rect: Pick<DOMRect, 'left' | 'top'>,
  scrollLeft: number,
  scrollTop: number,
  zoom: number,
  canvasSize: CanvasSize,
): { x: number; y: number } {
  return {
    x: (clientX - rect.left + scrollLeft) / zoom - canvasSize.offsetX,
    y: (clientY - rect.top + scrollTop) / zoom - canvasSize.offsetY,
  }
}

export function zoomAnchorScrollPosition(
  anchorX: number,
  anchorY: number,
  scrollLeft: number,
  scrollTop: number,
  currentZoom: number,
  nextZoom: number,
): { scrollLeft: number; scrollTop: number } {
  const logicalX = (anchorX + scrollLeft) / currentZoom
  const logicalY = (anchorY + scrollTop) / currentZoom
  return {
    scrollLeft: logicalX * nextZoom - anchorX,
    scrollTop: logicalY * nextZoom - anchorY,
  }
}

export function centeredCanvasScrollPosition(
  logicalX: number,
  logicalY: number,
  canvasSize: CanvasSize,
  zoom: number,
  viewport: Pick<HTMLElement, 'clientWidth' | 'clientHeight' | 'scrollWidth' | 'scrollHeight'>,
): { scrollLeft: number; scrollTop: number } {
  return {
    scrollLeft: clamp((logicalX + canvasSize.offsetX) * zoom - viewport.clientWidth / 2, 0, viewport.scrollWidth - viewport.clientWidth),
    scrollTop: clamp((logicalY + canvasSize.offsetY) * zoom - viewport.clientHeight / 2, 0, viewport.scrollHeight - viewport.clientHeight),
  }
}
