import {
  type Dispatch,
  type MutableRefObject,
  type RefObject,
  type SetStateAction,
  useEffect,
  useRef,
} from 'react'
import { toast } from '../../../../../shared/components'
import { cloneConfig } from '../model/configValue'
import { makeNodeID, makeShortID } from '../model/ids'
import type { DefinitionChangeHandler, WorkflowDefinition } from '../model/types'
import type { WorkflowNodeClipboard } from './types'

export function useCanvasClipboard({
  definition,
  selectedNodeIds,
  selectedNodeId,
  editingNodeId,
  canvasRef,
  suppressSelectedNodeSyncRef,
  setSelectedNodeIds,
  setEditingNodeId,
  setSelectedEdgeId,
  onCanvasInteraction,
  onDefinitionChange,
  onSelectNode,
}: {
  definition: WorkflowDefinition
  selectedNodeIds: Set<string>
  selectedNodeId: string
  editingNodeId: string
  canvasRef: RefObject<HTMLDivElement | null>
  suppressSelectedNodeSyncRef: MutableRefObject<boolean>
  setSelectedNodeIds: Dispatch<SetStateAction<Set<string>>>
  setEditingNodeId: Dispatch<SetStateAction<string>>
  setSelectedEdgeId: Dispatch<SetStateAction<string>>
  onCanvasInteraction: () => void
  onDefinitionChange: DefinitionChangeHandler
  onSelectNode: (nodeId: string) => void
}) {
  const nodeClipboardRef = useRef<WorkflowNodeClipboard | null>(null)

  function deleteNodes(nodeIds: Set<string>) {
    if (nodeIds.size === 0) return
    onCanvasInteraction()
    onDefinitionChange(current => ({
      ...current,
      nodes: current.nodes.filter(node => !nodeIds.has(node.id)),
      edges: current.edges.filter(edge => !nodeIds.has(edge.source) && !nodeIds.has(edge.target)),
    }))
    if (selectedNodeId && nodeIds.has(selectedNodeId)) onSelectNode('')
    if (editingNodeId && nodeIds.has(editingNodeId)) setEditingNodeId('')
    setSelectedNodeIds(new Set())
    setSelectedEdgeId('')
  }

  function copySelectedNodes(): boolean {
    const nodeIds = new Set(selectedNodeIds)
    if (nodeIds.size === 0 && selectedNodeId) nodeIds.add(selectedNodeId)
    if (nodeIds.size === 0) return false
    const nodes = definition.nodes.filter(node => nodeIds.has(node.id))
    if (nodes.length === 0) return false
    const edges = definition.edges.filter(edge => nodeIds.has(edge.source) && nodeIds.has(edge.target))
    nodeClipboardRef.current = { nodes: cloneConfig(nodes), edges: cloneConfig(edges), pasteCount: 0 }
    toast.success(`已复制 ${nodes.length} 个节点`)
    return true
  }

  function pasteCopiedNodes(): boolean {
    const clipboard = nodeClipboardRef.current
    if (!clipboard || clipboard.nodes.length === 0) return false
    const pasteCount = clipboard.pasteCount + 1
    const offset = pasteCount * 32
    const nodeIdMap = new Map<string, string>()
    clipboard.nodes.forEach(node => nodeIdMap.set(node.id, makeNodeID(node.type)))
    const pastedNodes = clipboard.nodes.map(node => ({
      ...cloneConfig(node),
      id: nodeIdMap.get(node.id) || makeNodeID(node.type),
      x: node.x + offset,
      y: node.y + offset,
      config: cloneConfig(node.config),
    }))
    const pastedEdges = clipboard.edges.flatMap(edge => {
      const source = nodeIdMap.get(edge.source)
      const target = nodeIdMap.get(edge.target)
      if (!source || !target) return []
      return [{ ...cloneConfig(edge), id: `${makeShortID('edge-copy')}-${source}-${target}`, source, target }]
    })
    const pastedNodeIds = new Set(pastedNodes.map(node => node.id))
    onCanvasInteraction()
    onDefinitionChange(current => ({ ...current, nodes: [...current.nodes, ...pastedNodes], edges: [...current.edges, ...pastedEdges] }))
    nodeClipboardRef.current = { ...clipboard, pasteCount }
    suppressSelectedNodeSyncRef.current = pastedNodeIds.size > 1
    setSelectedNodeIds(pastedNodeIds)
    onSelectNode(pastedNodes[0]?.id || '')
    setSelectedEdgeId('')
    canvasRef.current?.focus({ preventScroll: true })
    toast.success(`已粘贴 ${pastedNodes.length} 个节点`)
    return true
  }

  useEffect(() => {
    function handleWindowKeyDown(event: globalThis.KeyboardEvent) {
      if (event.key !== 'Delete' && event.key !== 'Backspace') return
      if (selectedNodeIds.size <= 1) return
      const target = event.target
      if (target instanceof Element && target.closest('input, textarea, select, [contenteditable="true"]')) return
      const canvas = canvasRef.current
      if (!canvas) return
      const activeElement = document.activeElement
      const isCanvasKeyboardContext = !activeElement || activeElement === document.body || activeElement === canvas || canvas.contains(activeElement)
      if (!isCanvasKeyboardContext) return
      event.preventDefault()
      event.stopPropagation()
      deleteNodes(new Set(selectedNodeIds))
    }
    window.addEventListener('keydown', handleWindowKeyDown)
    return () => window.removeEventListener('keydown', handleWindowKeyDown)
  }, [editingNodeId, onDefinitionChange, onSelectNode, selectedNodeId, selectedNodeIds])

  return { deleteNodes, copySelectedNodes, pasteCopiedNodes }
}
