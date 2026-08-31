import {
  type DragEvent as ReactDragEvent,
  type KeyboardEvent as ReactKeyboardEvent,
  type PointerEvent as ReactPointerEvent,
  useMemo,
  useRef,
  useState,
} from 'react'
import type { ProtoRpaDesignerStepLog } from '../../../../../shared/backend/client'
import { cloneConfig } from '../model/configValue'
import type {
  WorkflowEdgeType,
  WorkflowNode,
} from '../model/types'
import {
  canvasDropBlockMime,
  dataTransferHasType,
} from './canvasModel'
import {
  defaultWorkflowEdgeType,
  renderedWorkflowEdges,
  workflowNodeOutputPortY,
  workflowNodeOutputX,
} from './geometry'
import type {
  ConnectDragState,
  DesignerCanvasControllerProps,
  DragState,
} from './types'
import { useCanvasBlockLibrary } from './useCanvasBlockLibrary'
import { useCanvasClipboard } from './useCanvasClipboard'
import { useCanvasGraphCommands } from './useCanvasGraphCommands'
import { useCanvasViewport } from './useCanvasViewport'

export function useDesignerCanvasController({
  workflowId,
  definition,
  ghostPoints,
  designerRun,
  selectedNodeId,
  connectSourceId,
  blockTemplates,
  normalizeBlockType,
  controlFlowBlockTypes,
  onDefinitionChange,
  onUndo,
  onRedo,
  onSelectNode,
  onSelectedNodeIdsChange,
  onConnectSourceChange,
  onCanvasInteraction,
}: DesignerCanvasControllerProps) {
  const knownBlockTypes = useMemo(() => new Set(blockTemplates.map(template => template.type)), [blockTemplates])
  const {
    blockSearch,
    setBlockSearch,
    collapsedBlockGroups,
    blockLibraryPinned,
    groupedBlocks,
    toggleBlockFavorite,
    toggleBlockPinned,
    toggleBlockGroup,
    handleBlockDragStart,
  } = useCanvasBlockLibrary(blockTemplates, knownBlockTypes)
  const dragStateRef = useRef<DragState | null>(null)
  const [connectDrag, setConnectDrag] = useState<ConnectDragState | null>(null)
  const [connectSourceEdgeType, setConnectSourceEdgeType] = useState<WorkflowEdgeType>('normal')
  const [selectedEdgeId, setSelectedEdgeId] = useState('')
  const [editingEdgeId, setEditingEdgeId] = useState('')
  const [editingNodeId, setEditingNodeId] = useState('')
  const {
    canvasRef,
    canvasZoom,
    isCanvasPanning,
    selectionBox,
    selectedNodeIds,
    canvasViewport,
    canvasSize,
    setSelectedNodeIds,
    suppressSelectedNodeSyncRef,
    syncCanvasViewport,
    clearCanvasSelection,
    handleCanvasWheel,
    pointFromClient,
    handleCanvasPointerDown,
    handleCanvasPointerMove,
    stopCanvasPan,
    stopCanvasSelection,
    jumpCanvasTo,
    handleCanvasClick,
    handleCanvasSurfaceClick,
  } = useCanvasViewport({
    workflowId,
    definition,
    ghostPoints,
    connectDrag,
    selectedNodeId,
    setSelectedEdgeId,
    onSelectNode,
    onSelectedNodeIdsChange,
    onCanvasInteraction,
  })
  const {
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
  } = useCanvasGraphCommands({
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
  })
  const { deleteNodes, copySelectedNodes, pasteCopiedNodes } = useCanvasClipboard({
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
  })
  const renderedEdges = useMemo(
    () => renderedWorkflowEdges(definition, canvasSize, controlFlowBlockTypes),
    [canvasSize, controlFlowBlockTypes, definition],
  )
  const editingNode = useMemo(
    () => definition.nodes.find(node => node.id === editingNodeId) || null,
    [definition.nodes, editingNodeId],
  )
  const previewEdge = connectDrag ? {
    ...connectDrag,
    startX: connectDrag.startX + canvasSize.offsetX,
    startY: connectDrag.startY + canvasSize.offsetY,
    currentX: connectDrag.currentX + canvasSize.offsetX,
    currentY: connectDrag.currentY + canvasSize.offsetY,
    midX: Math.max(connectDrag.startX + canvasSize.offsetX + 36, (connectDrag.startX + connectDrag.currentX) / 2 + canvasSize.offsetX),
  } : null
  const selectedEdge = useMemo(
    () => renderedEdges.find(edge => edge.id === selectedEdgeId) || null,
    [renderedEdges, selectedEdgeId],
  )
  const editingEdge = useMemo(
    () => renderedEdges.find(edge => edge.id === editingEdgeId) || null,
    [editingEdgeId, renderedEdges],
  )
  const runStepByNodeId = useMemo(() => {
    const entries = new Map<string, ProtoRpaDesignerStepLog>()
    for (const step of designerRun?.steps || []) {
      if (step.nodeId) entries.set(step.nodeId, step)
    }
    return entries
  }, [designerRun])
  function inputNodeIdFromPoint(clientX: number, clientY: number): string {
    return document.elementFromPoint(clientX, clientY)?.closest<HTMLElement>('[data-rpa-input-node-id]')?.dataset.rpaInputNodeId || ''
  }

  function handleCanvasDragOver(event: ReactDragEvent<HTMLDivElement>) {
    if (!dataTransferHasType(event.dataTransfer, canvasDropBlockMime)) return
    event.preventDefault()
    event.dataTransfer.dropEffect = 'copy'
  }

  function handleCanvasDrop(event: ReactDragEvent<HTMLDivElement>) {
    if (!dataTransferHasType(event.dataTransfer, canvasDropBlockMime)) return
    const blockType = event.dataTransfer.getData(canvasDropBlockMime) || event.dataTransfer.getData('text/plain')
    const template = blockTemplates.find(item => item.type === normalizeBlockType(blockType))
    if (!template) return
    event.preventDefault()
    event.stopPropagation()
    addNode(template, pointFromClient(event.clientX, event.clientY))
  }

  function startConnectDrag(event: ReactPointerEvent<HTMLElement>, nodeId: string, edgeType?: WorkflowEdgeType) {
    if (event.button !== 0) return
    onCanvasInteraction()
    event.stopPropagation()
    const node = definition.nodes.find(item => item.id === nodeId)
    const nextEdgeType = edgeType || defaultWorkflowEdgeType(node, controlFlowBlockTypes)
    const fallbackPoint = pointFromClient(event.clientX, event.clientY)
    const startX = node ? node.x + workflowNodeOutputX : fallbackPoint.x
    const startY = node ? workflowNodeOutputPortY(node, nextEdgeType, controlFlowBlockTypes) + node.y : fallbackPoint.y
    setConnectDrag({
      sourceId: nodeId,
      edgeType: nextEdgeType,
      pointerId: event.pointerId,
      startX,
      startY,
      currentX: fallbackPoint.x,
      currentY: fallbackPoint.y,
    })
    onConnectSourceChange(nodeId)
    setConnectSourceEdgeType(nextEdgeType)
    event.currentTarget.setPointerCapture(event.pointerId)
  }

  function handleConnectPointerMove(event: ReactPointerEvent<HTMLElement>) {
    if (!connectDrag || connectDrag.pointerId !== event.pointerId) return
    const point = pointFromClient(event.clientX, event.clientY)
    setConnectDrag(current => current && current.pointerId === event.pointerId ? { ...current, currentX: point.x, currentY: point.y } : current)
  }

  function handleConnectPointerUp(event: ReactPointerEvent<HTMLElement>, explicitTargetId?: string) {
    if (!connectDrag || connectDrag.pointerId !== event.pointerId) return
    event.stopPropagation()
    const targetId = explicitTargetId || inputNodeIdFromPoint(event.clientX, event.clientY)
    const point = pointFromClient(event.clientX, event.clientY)
    const movement = Math.hypot(point.x - connectDrag.startX, point.y - connectDrag.startY)
    if (targetId && targetId !== connectDrag.sourceId) {
      addEdge(connectDrag.sourceId, targetId, connectDrag.edgeType)
      onConnectSourceChange('')
      setConnectSourceEdgeType('normal')
    } else if (movement < 6) {
      const shouldClear = connectSourceId === connectDrag.sourceId && connectSourceEdgeType === connectDrag.edgeType
      onConnectSourceChange(shouldClear ? '' : connectDrag.sourceId)
      setConnectSourceEdgeType(shouldClear ? 'normal' : connectDrag.edgeType)
    } else {
      onConnectSourceChange('')
      setConnectSourceEdgeType('normal')
    }
    if (event.currentTarget.hasPointerCapture(event.pointerId)) event.currentTarget.releasePointerCapture(event.pointerId)
    setConnectDrag(null)
  }

  function handleConnectPointerCancel(event: ReactPointerEvent<HTMLElement>) {
    if (!connectDrag || connectDrag.pointerId !== event.pointerId) return
    if (event.currentTarget.hasPointerCapture(event.pointerId)) event.currentTarget.releasePointerCapture(event.pointerId)
    setConnectDrag(null)
    onConnectSourceChange('')
    setConnectSourceEdgeType('normal')
  }

  function handleInputPortClick(event: { stopPropagation: () => void }, nodeId: string) {
    event.stopPropagation()
    if (connectSourceId && connectSourceId !== nodeId) {
      addEdge(connectSourceId, nodeId, connectSourceEdgeType)
      onConnectSourceChange('')
      setConnectSourceEdgeType('normal')
    }
  }

  function handleNodePointerDown(event: ReactPointerEvent<HTMLDivElement>, node: WorkflowNode) {
    if (event.button !== 0) return
    onCanvasInteraction()
    event.currentTarget.focus({ preventScroll: true })
    setSelectedEdgeId('')
    const dragNodeIds = selectedNodeIds.has(node.id) && selectedNodeIds.size > 1 ? selectedNodeIds : new Set([node.id])
    suppressSelectedNodeSyncRef.current = dragNodeIds.size > 1
    onSelectNode(node.id)
    setSelectedNodeIds(dragNodeIds)
    dragStateRef.current = {
      nodeId: node.id,
      pointerId: event.pointerId,
      startX: event.clientX,
      startY: event.clientY,
      nodeX: node.x,
      nodeY: node.y,
      startDefinition: cloneConfig(definition),
      moved: false,
      nodePositions: Object.fromEntries(definition.nodes
        .filter(item => dragNodeIds.has(item.id))
        .map(item => [item.id, { x: item.x, y: item.y }])),
    }
    event.currentTarget.setPointerCapture(event.pointerId)
  }

  function handleNodePointerMove(event: ReactPointerEvent<HTMLDivElement>) {
    const drag = dragStateRef.current
    if (!drag || drag.pointerId !== event.pointerId) return
    const dx = (event.clientX - drag.startX) / canvasZoom
    const dy = (event.clientY - drag.startY) / canvasZoom
    drag.moved = true
    onDefinitionChange(current => ({
      ...current,
      nodes: current.nodes.map(node => {
        const startPosition = drag.nodePositions?.[node.id]
        return startPosition ? { ...node, x: startPosition.x + dx, y: Math.max(16, startPosition.y + dy) } : node
      }),
    }), { recordHistory: false })
  }

  function handleNodePointerUp(event: ReactPointerEvent<HTMLDivElement>) {
    const drag = dragStateRef.current
    if (!drag || drag.pointerId !== event.pointerId) return
    dragStateRef.current = null
    if (drag.moved) onDefinitionChange(current => current, { historySnapshot: drag.startDefinition, forceHistory: true })
    if (event.currentTarget.hasPointerCapture(event.pointerId)) event.currentTarget.releasePointerCapture(event.pointerId)
  }

  function handleCanvasKeyDown(event: ReactKeyboardEvent<HTMLDivElement>) {
    const target = event.target
    if (target instanceof Element && target.closest('input, textarea, select, [contenteditable="true"]')) return
    const key = event.key.toLowerCase()
    const commandKey = event.ctrlKey || event.metaKey
    if (commandKey && !event.altKey && !event.shiftKey && key === 'c') {
      if (!copySelectedNodes()) return
      event.preventDefault()
      event.stopPropagation()
      return
    }
    if (commandKey && !event.altKey && !event.shiftKey && key === 'v') {
      if (!pasteCopiedNodes()) return
      event.preventDefault()
      event.stopPropagation()
      return
    }
    if (commandKey && key === 'z') {
      event.preventDefault()
      event.stopPropagation()
      if (event.shiftKey) onRedo()
      else onUndo()
      return
    }
    if (commandKey && key === 'y') {
      event.preventDefault()
      event.stopPropagation()
      onRedo()
      return
    }
    if (event.key !== 'Delete' && event.key !== 'Backspace') return
    if (!selectedEdgeId && !selectedNodeId && selectedNodeIds.size === 0) return
    event.preventDefault()
    event.stopPropagation()
    if (selectedEdgeId) deleteEdge(selectedEdgeId)
    else if (selectedNodeIds.size > 1) deleteNodes(new Set(selectedNodeIds))
    else if (selectedNodeId) deleteNode(selectedNodeId)
  }

  return {
    canvasRef,
    connectSourceEdgeType,
    blockSearch,
    setBlockSearch,
    collapsedBlockGroups,
    blockLibraryPinned,
    canvasZoom,
    isCanvasPanning,
    selectionBox,
    selectedNodeIds,
    canvasViewport,
    selectedEdgeId,
    setSelectedEdgeId,
    setEditingEdgeId,
    setEditingNodeId,
    groupedBlocks,
    canvasSize,
    renderedEdges,
    editingNode,
    previewEdge,
    selectedEdge,
    editingEdge,
    runStepByNodeId,
    syncCanvasViewport,
    clearCanvasSelection,
    addNode,
    deleteEdge,
    updateEdge,
    reconnectEdge,
    toggleBlockFavorite,
    toggleBlockPinned,
    deleteNode,
    updateNodeConfig,
    updateNodeLabel,
    toggleNodeEnabled,
    toggleNodeBreakpoint,
    toggleBlockGroup,
    handleBlockDragStart,
    handleCanvasDragOver,
    handleCanvasDrop,
    handleCanvasPointerDown,
    handleCanvasPointerMove,
    stopCanvasPan,
    stopCanvasSelection,
    startConnectDrag,
    handleConnectPointerMove,
    handleConnectPointerUp,
    handleConnectPointerCancel,
    handleInputPortClick,
    handleNodePointerDown,
    handleNodePointerMove,
    handleNodePointerUp,
    handleCanvasKeyDown,
    handleCanvasWheel,
    jumpCanvasTo,
    handleCanvasClick,
    handleCanvasSurfaceClick,
  }
}

export type DesignerCanvasController = ReturnType<typeof useDesignerCanvasController>
