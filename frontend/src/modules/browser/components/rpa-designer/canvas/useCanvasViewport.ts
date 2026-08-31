import {
  type Dispatch,
  type MouseEvent as ReactMouseEvent,
  type PointerEvent as ReactPointerEvent,
  type SetStateAction,
  type WheelEvent as ReactWheelEvent,
  useEffect,
  useMemo,
  useRef,
  useState,
} from 'react'
import { clamp } from '../model/configValue'
import type { WorkflowDefinition } from '../model/types'
import {
  canvasPointFromClient,
  canvasZoomStep,
  centeredCanvasScrollPosition,
  maxCanvasZoom,
  minCanvasZoom,
  normalizeSelectionRect,
  rectsIntersect,
  roundZoom,
  selectionMoved,
  workflowCanvasSize,
  workflowNodeHeight,
  workflowNodeWidth,
  zoomAnchorScrollPosition,
} from './geometry'
import type {
  CanvasPanState,
  CanvasSelectionState,
  CanvasViewportState,
  ConnectDragState,
} from './types'

export function useCanvasViewport({
  workflowId,
  definition,
  ghostPoints = [],
  connectDrag,
  selectedNodeId,
  setSelectedEdgeId,
  onSelectNode,
  onSelectedNodeIdsChange,
  onCanvasInteraction,
}: {
  workflowId: string
  definition: WorkflowDefinition
  ghostPoints?: Array<{ x: number; y: number }>
  connectDrag: ConnectDragState | null
  selectedNodeId: string
  setSelectedEdgeId: Dispatch<SetStateAction<string>>
  onSelectNode: (nodeId: string) => void
  onSelectedNodeIdsChange: (nodeIds: string[]) => void
  onCanvasInteraction: () => void
}) {
  const canvasRef = useRef<HTMLDivElement | null>(null)
  const panStateRef = useRef<CanvasPanState | null>(null)
  const selectionStateRef = useRef<CanvasSelectionState | null>(null)
  const canvasOffsetRef = useRef({ offsetX: 0, offsetY: 0 })
  const suppressSelectedNodeSyncRef = useRef(false)
  const suppressCanvasClickClearRef = useRef(false)
  const [canvasZoom, setCanvasZoom] = useState(1)
  const [isCanvasPanning, setIsCanvasPanning] = useState(false)
  const [selectionBox, setSelectionBox] = useState<CanvasSelectionState | null>(null)
  const [selectedNodeIds, setSelectedNodeIds] = useState<Set<string>>(() => new Set())
  const [canvasViewport, setCanvasViewport] = useState<CanvasViewportState>({ scrollLeft: 0, scrollTop: 0, clientWidth: 0, clientHeight: 0 })
  const canvasSize = useMemo(() => workflowCanvasSize(definition.nodes, [
	...ghostPoints,
    connectDrag ? { x: Math.max(connectDrag.startX, connectDrag.currentX), y: Math.max(connectDrag.startY, connectDrag.currentY) } : null,
    connectDrag ? { x: Math.min(connectDrag.startX, connectDrag.currentX), y: Math.min(connectDrag.startY, connectDrag.currentY) } : null,
    selectionBox ? { x: Math.max(selectionBox.startX, selectionBox.currentX), y: Math.max(selectionBox.startY, selectionBox.currentY) } : null,
    selectionBox ? { x: Math.min(selectionBox.startX, selectionBox.currentX), y: Math.min(selectionBox.startY, selectionBox.currentY) } : null,
  ]), [connectDrag, definition.nodes, ghostPoints, selectionBox])

  function syncCanvasViewport() {
    const canvas = canvasRef.current
    if (!canvas) return
    setCanvasViewport({
      scrollLeft: canvas.scrollLeft,
      scrollTop: canvas.scrollTop,
      clientWidth: canvas.clientWidth,
      clientHeight: canvas.clientHeight,
    })
  }

  useEffect(() => {
    const previous = canvasOffsetRef.current
    const deltaX = canvasSize.offsetX - previous.offsetX
    const deltaY = canvasSize.offsetY - previous.offsetY
    canvasOffsetRef.current = { offsetX: canvasSize.offsetX, offsetY: canvasSize.offsetY }
    if (deltaX === 0 && deltaY === 0) return
    const canvas = canvasRef.current
    if (!canvas) return
    canvas.scrollLeft += deltaX * canvasZoom
    canvas.scrollTop += deltaY * canvasZoom
    syncCanvasViewport()
  }, [canvasSize.offsetX, canvasSize.offsetY, canvasZoom])

  function clearCanvasSelection() {
    suppressSelectedNodeSyncRef.current = false
    setSelectedNodeIds(new Set())
    onSelectNode('')
    setSelectedEdgeId('')
  }

  useEffect(() => {
    syncCanvasViewport()
    window.addEventListener('resize', syncCanvasViewport)
    return () => window.removeEventListener('resize', syncCanvasViewport)
  }, [workflowId, canvasZoom])
  useEffect(() => {
    if (suppressSelectedNodeSyncRef.current) {
      suppressSelectedNodeSyncRef.current = false
      return
    }
    if (selectedNodeId) {
      setSelectedNodeIds(current => current.has(selectedNodeId) && current.size === 1 ? current : new Set([selectedNodeId]))
      return
    }
    setSelectedNodeIds(current => current.size === 0 ? current : new Set())
  }, [selectedNodeId])
  useEffect(() => {
    onSelectedNodeIdsChange(Array.from(selectedNodeIds))
  }, [onSelectedNodeIdsChange, selectedNodeIds])

  function updateCanvasZoom(nextZoom: number, anchor?: { clientX: number; clientY: number }) {
    const canvas = canvasRef.current
    const next = roundZoom(clamp(nextZoom, minCanvasZoom, maxCanvasZoom))
    if (!canvas || !anchor) {
      setCanvasZoom(next)
      return
    }
    const rect = canvas.getBoundingClientRect()
    const anchorX = anchor.clientX - rect.left
    const anchorY = anchor.clientY - rect.top
    const nextScroll = zoomAnchorScrollPosition(anchorX, anchorY, canvas.scrollLeft, canvas.scrollTop, canvasZoom, next)
    setCanvasZoom(next)
    window.requestAnimationFrame(() => {
      canvas.scrollLeft = nextScroll.scrollLeft
      canvas.scrollTop = nextScroll.scrollTop
      syncCanvasViewport()
    })
  }

  function handleCanvasWheel(event: ReactWheelEvent<HTMLDivElement>) {
    if (!event.ctrlKey) return
    event.preventDefault()
    const direction = event.deltaY > 0 ? -1 : 1
    updateCanvasZoom(canvasZoom + direction * canvasZoomStep, { clientX: event.clientX, clientY: event.clientY })
  }

  function pointFromClient(clientX: number, clientY: number) {
    const canvas = canvasRef.current
    if (!canvas) return { x: 0, y: 0 }
    return canvasPointFromClient(clientX, clientY, canvas.getBoundingClientRect(), canvas.scrollLeft, canvas.scrollTop, canvasZoom, canvasSize)
  }

  function canStartCanvasPan(event: ReactPointerEvent<HTMLDivElement>): boolean {
    const wantsPan = event.button === 1 || (event.button === 0 && event.altKey)
    if (!wantsPan || connectDrag) return false
    const target = event.target
    if (!(target instanceof Element)) return false
    if (target.closest('[data-rpa-node-id], [data-rpa-output-node-id], [data-rpa-input-node-id], [data-rpa-edge-action], button, input, textarea, select')) return false
    return Boolean(target.closest('[data-rpa-pan-surface]') || target === canvasRef.current)
  }

  function canStartCanvasSelection(event: ReactPointerEvent<HTMLDivElement>): boolean {
    if (event.button !== 0 || connectDrag || event.altKey) return false
    const target = event.target
    if (!(target instanceof Element)) return false
    if (target.closest('[data-rpa-node-id], [data-rpa-output-node-id], [data-rpa-input-node-id], [data-rpa-edge-action], button, input, textarea, select')) return false
    return Boolean(target.closest('[data-rpa-pan-surface]') || target === canvasRef.current)
  }

  function handleCanvasPointerDown(event: ReactPointerEvent<HTMLDivElement>) {
    if (canStartCanvasSelection(event)) {
      const point = pointFromClient(event.clientX, event.clientY)
      const nextSelection: CanvasSelectionState = {
        pointerId: event.pointerId,
        startX: point.x,
        startY: point.y,
        currentX: point.x,
        currentY: point.y,
        append: event.shiftKey || event.ctrlKey || event.metaKey,
        baseNodeIds: Array.from(selectedNodeIds),
      }
      event.preventDefault()
      if (nextSelection.append) setSelectedEdgeId('')
      else clearCanvasSelection()
      selectionStateRef.current = nextSelection
      setSelectionBox(nextSelection)
      event.currentTarget.setPointerCapture(event.pointerId)
      return
    }
    if (!canStartCanvasPan(event)) return
    const canvas = canvasRef.current
    if (!canvas) return
    event.preventDefault()
    suppressCanvasClickClearRef.current = true
    panStateRef.current = {
      pointerId: event.pointerId,
      startX: event.clientX,
      startY: event.clientY,
      scrollLeft: canvas.scrollLeft,
      scrollTop: canvas.scrollTop,
    }
    setIsCanvasPanning(true)
    event.currentTarget.setPointerCapture(event.pointerId)
  }

  function handleCanvasPointerMove(event: ReactPointerEvent<HTMLDivElement>) {
    const selection = selectionStateRef.current
    if (selection && selection.pointerId === event.pointerId) {
      event.preventDefault()
      const point = pointFromClient(event.clientX, event.clientY)
      const nextSelection = { ...selection, currentX: point.x, currentY: point.y }
      selectionStateRef.current = nextSelection
      setSelectionBox(nextSelection)
      return
    }
    const pan = panStateRef.current
    const canvas = canvasRef.current
    if (!pan || !canvas || pan.pointerId !== event.pointerId) return
    event.preventDefault()
    canvas.scrollLeft = pan.scrollLeft - (event.clientX - pan.startX)
    canvas.scrollTop = pan.scrollTop - (event.clientY - pan.startY)
    syncCanvasViewport()
  }

  function stopCanvasPan(event: ReactPointerEvent<HTMLDivElement>) {
    const pan = panStateRef.current
    if (!pan || pan.pointerId !== event.pointerId) return
    panStateRef.current = null
    setIsCanvasPanning(false)
    if (event.currentTarget.hasPointerCapture(event.pointerId)) event.currentTarget.releasePointerCapture(event.pointerId)
  }

  function stopCanvasSelection(event: ReactPointerEvent<HTMLDivElement>) {
    const selection = selectionStateRef.current
    if (!selection || selection.pointerId !== event.pointerId) return
    const rect = normalizeSelectionRect(selection)
    const selectedInRect = definition.nodes
      .filter(node => rectsIntersect(rect, { left: node.x, top: node.y, right: node.x + workflowNodeWidth, bottom: node.y + workflowNodeHeight }))
      .map(node => node.id)
    const nextSelectedIds = selection.append ? new Set([...selection.baseNodeIds, ...selectedInRect]) : new Set(selectedInRect)
    const moved = selectionMoved(selection)
    selectionStateRef.current = null
    setSelectionBox(null)
    setSelectedNodeIds(nextSelectedIds)
    const firstSelectedNodeId = Array.from(nextSelectedIds)[0] || ''
    suppressSelectedNodeSyncRef.current = nextSelectedIds.size > 1
    onSelectNode(firstSelectedNodeId)
    if (nextSelectedIds.size > 0) setSelectedEdgeId('')
    if (nextSelectedIds.size > 0) onCanvasInteraction()
    suppressCanvasClickClearRef.current = moved
    if (event.currentTarget.hasPointerCapture(event.pointerId)) event.currentTarget.releasePointerCapture(event.pointerId)
    if (nextSelectedIds.size > 0) canvasRef.current?.focus({ preventScroll: true })
  }

  function jumpCanvasTo(logicalX: number, logicalY: number) {
    const canvas = canvasRef.current
    if (!canvas) return
    const next = centeredCanvasScrollPosition(logicalX, logicalY, canvasSize, canvasZoom, canvas)
    canvas.scrollLeft = next.scrollLeft
    canvas.scrollTop = next.scrollTop
    syncCanvasViewport()
  }

  function handleCanvasClick(event: ReactMouseEvent<HTMLDivElement>) {
    if (suppressCanvasClickClearRef.current) {
      suppressCanvasClickClearRef.current = false
      return
    }
    if (event.target === canvasRef.current) clearCanvasSelection()
  }

  function handleCanvasSurfaceClick(event: ReactMouseEvent<HTMLDivElement>) {
    if (suppressCanvasClickClearRef.current) {
      suppressCanvasClickClearRef.current = false
      return
    }
    if (event.target === event.currentTarget) clearCanvasSelection()
  }

  return {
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
    updateCanvasZoom,
    handleCanvasWheel,
    pointFromClient,
    canStartCanvasPan,
    canStartCanvasSelection,
    handleCanvasPointerDown,
    handleCanvasPointerMove,
    stopCanvasPan,
    stopCanvasSelection,
    jumpCanvasTo,
    handleCanvasClick,
    handleCanvasSurfaceClick,
  }
}
