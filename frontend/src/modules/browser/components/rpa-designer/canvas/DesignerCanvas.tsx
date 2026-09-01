import { useEffect, useMemo } from 'react'
import { Workflow } from 'lucide-react'
import type {
  ProtoRpaDesignerRunResult,
  ProtoRpaDesignerStorageSnapshot,
  ProtoRpaElementSelectorResult,
  ProtoRpaWorkflow,
  RpaAssistantPreview,
} from '../../../../../shared/backend/client'
import { EdgeEditModal } from '../editor/EdgeEditModal'
import { NodeEditModal } from '../editor/NodeEditModal'
import type { ConfigFieldSection } from '../editor/types'
import { isDesignerRunFinalStatus } from '../logs/runModel'
import type {
  DefinitionChangeHandler,
  RpaBlockType,
  WorkflowDefinition,
} from '../model/types'
import { EmptyDashboardState } from '../ui/DesignerPrimitives'
import { BlockLibrary } from './BlockLibrary'
import { CanvasGraph } from './CanvasGraph'
import { CanvasMiniMap } from './CanvasMiniMap'
import { CanvasToolbar } from './CanvasToolbar'
import { edgePathStrategyOptions, edgeTypeOptions } from './canvasModel'
import type { AssistantStatus } from '../../../rpa-assistant/assistantState'
import type { BlockTemplate } from './types'
import { useDesignerCanvasController } from './useDesignerCanvasController'

export type DesignerCanvasProps = {
  workflow: ProtoRpaWorkflow | null
  definition: WorkflowDefinition
  designerRun: ProtoRpaDesignerRunResult | null
  designerStorage: ProtoRpaDesignerStorageSnapshot | null
  selectedNodeId: string
  connectSourceId: string
  runtimeProfileId?: string
  blockTemplates: BlockTemplate[]
  blockEditLayouts: Record<string, ConfigFieldSection[]>
  blockTemplateFor: (type: RpaBlockType) => BlockTemplate
  normalizeBlockType: (value: unknown) => RpaBlockType
  controlFlowBlockTypes: ReadonlySet<string>
  onAddSelectorHistory?: (items: ProtoRpaElementSelectorResult[]) => void
  onDefinitionChange: DefinitionChangeHandler
  onUndo: () => void
  onRedo: () => void
  onSelectNode: (nodeId: string) => void
  onSelectedNodeIdsChange: (nodeIds: string[]) => void
  onConnectSourceChange: (nodeId: string) => void
  onRunNode: (nodeId: string) => void
  onCanvasInteraction: () => void
  assistantPreview?: RpaAssistantPreview | null
  assistantStatus?: AssistantStatus
  focusedAssistantChangeId?: string
}

export function DesignerCanvas({
  workflow,
  definition,
  designerRun,
  designerStorage,
  selectedNodeId,
  connectSourceId,
  runtimeProfileId,
  blockTemplates,
  blockEditLayouts,
  blockTemplateFor,
  normalizeBlockType,
  controlFlowBlockTypes,
  onAddSelectorHistory,
  onDefinitionChange,
  onUndo,
  onRedo,
  onSelectNode,
  onSelectedNodeIdsChange,
  onConnectSourceChange,
  onRunNode,
  onCanvasInteraction,
  assistantPreview = null,
  assistantStatus = 'idle',
  focusedAssistantChangeId = '',
}: DesignerCanvasProps) {
  const assistantActivity = assistantCanvasActivity(assistantStatus, Boolean(assistantPreview))
  const assistantWorkingPoint = useMemo(() => {
    if (!assistantActivity || assistantPreview) return null
    const anchor = definition.nodes.find(node => node.id === selectedNodeId)
      || (definition.nodes.length > 0 ? definition.nodes.reduce((rightmost, node) => node.x > rightmost.x ? node : rightmost) : undefined)
    return anchor ? { x: anchor.x + 300, y: anchor.y } : { x: 280, y: 120 }
  }, [assistantActivity, assistantPreview, definition.nodes, selectedNodeId])
  const ghostPoints = useMemo(() => [
    ...(assistantPreview?.nodes.flatMap(change => {
      const projection = change.kind === 'removed' ? change.before : change.after
      return projection ? [{ x: projection.x, y: projection.y }] : []
    }) || []),
    ...(assistantWorkingPoint ? [assistantWorkingPoint] : []),
  ], [assistantPreview, assistantWorkingPoint])
  const controller = useDesignerCanvasController({
    workflowId: workflow?.workflowId || '',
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
  })

  useEffect(() => {
    if (!assistantPreview || !focusedAssistantChangeId) return
    const change = assistantPreview.nodes.find(item => item.id === focusedAssistantChangeId)
    const projection = change?.after || change?.before
    if (projection) controller.jumpCanvasTo(projection.x + 109, projection.y + 54)
  }, [assistantPreview, controller.jumpCanvasTo, focusedAssistantChangeId])

  if (!workflow) {
    return (
      <div className="flex h-full min-h-0 items-center justify-center rounded-lg border border-dashed border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] p-8">
        <EmptyDashboardState icon={<Workflow className="h-5 w-5" />} title="请选择工作流" description="从左侧目录打开工作流，或新建一个工作流进入画布。" />
      </div>
    )
  }

  return (
    <div className="flex h-full min-h-0 min-w-0 flex-col overflow-hidden rounded-lg border border-[var(--color-border-muted)]">
      <CanvasToolbar
        workflowName={workflow.name}
        workflowId={workflow.workflowId}
        definition={definition}
        selectedNodeCount={controller.selectedNodeIds.size}
        connectSourceId={connectSourceId}
        connectSourceEdgeType={controller.connectSourceEdgeType}
      />
      <div className="grid min-h-0 flex-1 grid-cols-[210px_minmax(0,1fr)] items-stretch overflow-hidden">
        <BlockLibrary
          search={controller.blockSearch}
          groupedBlocks={controller.groupedBlocks}
          collapsedGroups={controller.collapsedBlockGroups}
          pinnedState={controller.blockLibraryPinned}
          onSearchChange={controller.setBlockSearch}
          onToggleGroup={controller.toggleBlockGroup}
          onAddBlock={controller.addNode}
          onBlockDragStart={controller.handleBlockDragStart}
          onToggleFavorite={controller.toggleBlockFavorite}
          onTogglePinned={controller.toggleBlockPinned}
        />
        <div className="relative min-h-0 overflow-hidden">
          <CanvasGraph
            definition={definition}
            selectedNodeId={selectedNodeId}
            connectSourceId={connectSourceId}
            controlFlowBlockTypes={controlFlowBlockTypes}
            nodeTemplateFor={blockTemplateFor}
            onSelectNode={onSelectNode}
            onRunNode={onRunNode}
            controller={controller}
            assistantPreview={assistantPreview}
            assistantActivity={assistantActivity}
            assistantWorkingPoint={assistantWorkingPoint}
            focusedAssistantChangeId={focusedAssistantChangeId}
          />
          <NodeEditModal
            node={controller.editingNode}
            definition={definition}
            workflowId={workflow.workflowId}
            designerRun={designerRun}
            designerStorage={designerStorage}
            layout={controller.editingNode ? blockEditLayouts[controller.editingNode.type] : undefined}
            nodeTemplateFor={blockTemplateFor}
            runtimeProfileId={runtimeProfileId}
            onAddSelectorHistory={onAddSelectorHistory}
            runtimeRefreshToken={designerRun && isDesignerRunFinalStatus(designerRun.status) ? `${designerRun.runId}:${designerRun.status}` : ''}
            onClose={() => controller.setEditingNodeId('')}
            onUpdateLabel={controller.updateNodeLabel}
            onUpdateConfig={controller.updateNodeConfig}
            onDelete={controller.deleteNode}
            onToggleEnabled={controller.toggleNodeEnabled}
            onToggleBreakpoint={controller.toggleNodeBreakpoint}
          />
          <EdgeEditModal
            edge={controller.editingEdge}
            nodes={definition.nodes}
            edgeTypeOptions={edgeTypeOptions}
            edgePathStrategyOptions={edgePathStrategyOptions}
            nodeTemplateFor={blockTemplateFor}
            onClose={() => controller.setEditingEdgeId('')}
            onUpdate={controller.updateEdge}
            onReconnect={controller.reconnectEdge}
            onDelete={controller.deleteEdge}
          />
          <CanvasMiniMap
            definition={definition}
            canvasSize={controller.canvasSize}
            selectedNodeIds={controller.selectedNodeIds}
            selectedNodeId={selectedNodeId}
            viewport={controller.canvasViewport}
            zoom={controller.canvasZoom}
            controlFlowBlockTypes={controlFlowBlockTypes}
            onJump={controller.jumpCanvasTo}
          />
        </div>
      </div>
    </div>
  )
}

function assistantCanvasActivity(status: AssistantStatus, hasPreview: boolean): string {
  if (hasPreview && (status === 'context' || status === 'interpretation' || status === 'retrieval' || status === 'generation')) return 'AI 正在校验节点'
  switch (status) {
    case 'context': return 'AI 正在核对页面'
    case 'interpretation': return 'AI 正在理解任务'
    case 'retrieval': return 'AI 正在分析节点能力'
    case 'generation': return 'AI 正在创建节点'
    case 'cancelling': return 'AI 正在中断'
    default: return ''
  }
}
