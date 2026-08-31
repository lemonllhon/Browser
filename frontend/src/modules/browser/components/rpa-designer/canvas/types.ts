import type { LucideIcon } from 'lucide-react'
import type { ProtoRpaDesignerRunResult } from '../../../../../shared/backend/client'
import type {
  BlockGroupKey,
  DefinitionChangeHandler,
  WorkflowDefinition,
  WorkflowEdge,
  WorkflowEdgeType,
  WorkflowNode,
  WorkflowNodeConfig,
} from '../model/types'

export type BlockTemplate = {
  type: string
  label: string
  group: BlockGroupKey
  icon: LucideIcon
  description: string
  defaultConfig: WorkflowNodeConfig
  automaCategory: string
  automaId: string
  docsUrl: string
  editComponent: string
  runnerHandler: string
  registryStatus: 'aligned' | 'compat'
}

export type WorkflowNodeClipboard = {
  nodes: WorkflowNode[]
  edges: WorkflowEdge[]
  pasteCount: number
}

export type DragState = {
  nodeId: string
  pointerId: number
  startX: number
  startY: number
  nodeX: number
  nodeY: number
  startDefinition: WorkflowDefinition
  moved: boolean
  nodePositions?: Record<string, { x: number; y: number }>
}

export type CanvasPanState = {
  pointerId: number
  startX: number
  startY: number
  scrollLeft: number
  scrollTop: number
}

export type CanvasSelectionState = {
  pointerId: number
  startX: number
  startY: number
  currentX: number
  currentY: number
  append: boolean
  baseNodeIds: string[]
}

export type CanvasViewportState = {
  scrollLeft: number
  scrollTop: number
  clientWidth: number
  clientHeight: number
}

export type CanvasSize = {
  width: number
  height: number
  left: number
  top: number
  offsetX: number
  offsetY: number
}

export type CanvasRect = {
  left: number
  top: number
  right: number
  bottom: number
}

export type ConnectDragState = {
  sourceId: string
  edgeType: WorkflowEdgeType
  pointerId: number
  startX: number
  startY: number
  currentX: number
  currentY: number
}

export type RenderedEdge = WorkflowEdge & {
  startX: number
  startY: number
  endX: number
  endY: number
  midX: number
  midY: number
}

export type BlockLibraryPinnedState = {
  favorites: string[]
  pinned: string[]
}

export type GroupedBlockTemplates = {
  group: BlockGroupKey
  blocks: BlockTemplate[]
}

export type ControlFlowOutputPort = {
  edgeType: WorkflowEdgeType
  label: string
  title: string
  y: number
  className: string
}

export type DesignerCanvasControllerProps = {
  workflowId: string
  definition: WorkflowDefinition
  ghostPoints?: Array<{ x: number; y: number }>
  designerRun: ProtoRpaDesignerRunResult | null
  selectedNodeId: string
  connectSourceId: string
  blockTemplates: BlockTemplate[]
  normalizeBlockType: (value: unknown) => string
  controlFlowBlockTypes: ReadonlySet<string>
  onDefinitionChange: DefinitionChangeHandler
  onUndo: () => void
  onRedo: () => void
  onSelectNode: (nodeId: string) => void
  onSelectedNodeIdsChange: (nodeIds: string[]) => void
  onConnectSourceChange: (nodeId: string) => void
  onCanvasInteraction: () => void
}
