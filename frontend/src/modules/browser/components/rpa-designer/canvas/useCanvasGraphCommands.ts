import type { Dispatch, SetStateAction } from 'react'
import { toast } from '../../../../../shared/components'
import { makeNodeID } from '../model/ids'
import type {
  DefinitionChangeHandler,
  WorkflowDefinition,
  WorkflowEdge,
  WorkflowEdgeType,
  WorkflowNode,
} from '../model/types'
import {
  isNodeBreakpoint,
  isNodeDisabled,
  normalizeEdgeType,
  updateWorkflowNodeConfigWithRuntimeRenames,
} from './canvasModel'
import {
  defaultWorkflowEdgeType,
  workflowNodePortY,
  workflowNodeWidth,
} from './geometry'
import type { BlockTemplate } from './types'

export function useCanvasGraphCommands({
  definition,
  selectedNodeId,
  selectedEdgeId,
  editingEdgeId,
  editingNodeId,
  controlFlowBlockTypes,
  onDefinitionChange,
  onSelectNode,
  onCanvasInteraction,
  setSelectedEdgeId,
  setEditingEdgeId,
  setEditingNodeId,
  setSelectedNodeIds,
}: {
  definition: WorkflowDefinition
  selectedNodeId: string
  selectedEdgeId: string
  editingEdgeId: string
  editingNodeId: string
  controlFlowBlockTypes: ReadonlySet<string>
  onDefinitionChange: DefinitionChangeHandler
  onSelectNode: (nodeId: string) => void
  onCanvasInteraction: () => void
  setSelectedEdgeId: Dispatch<SetStateAction<string>>
  setEditingEdgeId: Dispatch<SetStateAction<string>>
  setEditingNodeId: Dispatch<SetStateAction<string>>
  setSelectedNodeIds: Dispatch<SetStateAction<Set<string>>>
}) {
  function addNode(template: BlockTemplate, position?: { x: number; y: number }) {
    onCanvasInteraction()
    const offset = definition.nodes.length * 24
    const maxNodeX = definition.nodes.reduce((max, node) => Math.max(max, node.x), 120)
    const x = position ? position.x - workflowNodeWidth / 2 : Math.max(160 + (offset % 260), maxNodeX + 260)
    const y = position ? Math.max(16, position.y - workflowNodePortY) : 150 + (offset % 220)
    const node: WorkflowNode = {
      id: makeNodeID(template.type),
      type: template.type,
      label: template.label,
      x,
      y,
      config: { ...template.defaultConfig },
    }
    onDefinitionChange(current => ({ ...current, nodes: [...current.nodes, node] }))
    onSelectNode(node.id)
  }

  function addEdge(source: string, target: string, preferredEdgeType?: WorkflowEdgeType) {
    if (!source || !target || source === target) return
    onCanvasInteraction()
    onDefinitionChange(current => {
      const sourceNode = current.nodes.find(node => node.id === source)
      const edgeType = preferredEdgeType || defaultWorkflowEdgeType(sourceNode, controlFlowBlockTypes)
      if (current.edges.some(edge => edge.source === source && edge.target === target && normalizeEdgeType(edge.edgeType) === edgeType)) return current
      return {
        ...current,
        edges: [...current.edges, { id: `edge-${source}-${target}-${Date.now()}`, source, target, edgeType, pathStrategy: 'bezier' }],
      }
    })
  }

  function deleteEdge(edgeId: string) {
    onCanvasInteraction()
    onDefinitionChange(current => ({ ...current, edges: current.edges.filter(edge => edge.id !== edgeId) }))
    if (selectedEdgeId === edgeId) setSelectedEdgeId('')
    if (editingEdgeId === edgeId) setEditingEdgeId('')
  }

  function updateEdge(edgeId: string, patch: Partial<WorkflowEdge>) {
    onDefinitionChange(current => ({
      ...current,
      edges: current.edges.map(edge => edge.id === edgeId ? { ...edge, ...patch } : edge),
    }))
  }

  function reconnectEdge(edgeId: string, source: string, target: string) {
    if (!source || !target || source === target) {
      toast.warning('连线起点和终点不能相同')
      return
    }
    onDefinitionChange(current => {
      const currentEdge = current.edges.find(edge => edge.id === edgeId)
      const edgeType = normalizeEdgeType(currentEdge?.edgeType)
      const duplicate = current.edges.some(edge => edge.id !== edgeId && edge.source === source && edge.target === target && normalizeEdgeType(edge.edgeType) === edgeType)
      if (duplicate) {
        toast.warning('已存在相同起点、终点和类型的连线')
        return current
      }
      return { ...current, edges: current.edges.map(edge => edge.id === edgeId ? { ...edge, source, target } : edge) }
    })
  }

  function deleteNode(nodeId: string) {
    onCanvasInteraction()
    onDefinitionChange(current => ({
      ...current,
      nodes: current.nodes.filter(node => node.id !== nodeId),
      edges: current.edges.filter(edge => edge.source !== nodeId && edge.target !== nodeId),
    }))
    if (selectedNodeId === nodeId) onSelectNode('')
    if (editingNodeId === nodeId) setEditingNodeId('')
    setSelectedNodeIds(current => {
      if (!current.has(nodeId)) return current
      const next = new Set(current)
      next.delete(nodeId)
      return next
    })
  }

  function updateNodeConfig(nodeId: string, key: string, value: unknown) {
    onDefinitionChange(current => updateWorkflowNodeConfigWithRuntimeRenames(current, nodeId, key, value))
  }

  function updateNodeLabel(nodeId: string, value: string) {
    onDefinitionChange(current => ({
      ...current,
      nodes: current.nodes.map(node => node.id === nodeId ? { ...node, label: value } : node),
    }))
  }

  function toggleNodeEnabled(node: WorkflowNode) {
    updateNodeConfig(node.id, 'disableBlock', !isNodeDisabled(node))
  }

  function toggleNodeBreakpoint(node: WorkflowNode) {
    updateNodeConfig(node.id, 'debugBreakpoint', !isNodeBreakpoint(node))
  }

  return {
    addNode,
    addEdge,
    deleteEdge,
    updateEdge,
    reconnectEdge,
    deleteNode,
    updateNodeConfig,
    updateNodeLabel,
    toggleNodeEnabled,
    toggleNodeBreakpoint,
  }
}
