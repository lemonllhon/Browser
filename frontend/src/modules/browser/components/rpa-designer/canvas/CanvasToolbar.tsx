import { Settings, Trash2 } from 'lucide-react'
import { Badge, Button } from '../../../../../shared/components'
import type { WorkflowDefinition } from '../model/types'
import { edgePathStrategyLabel, edgeTypeLabel, nodeLabel } from './canvasModel'
import type { RenderedEdge } from './types'

export function CanvasToolbar({
  workflowName,
  workflowId,
  definition,
  selectedNodeCount,
  connectSourceId,
  connectSourceEdgeType,
}: {
  workflowName: string
  workflowId: string
  definition: WorkflowDefinition
  selectedNodeCount: number
  connectSourceId: string
  connectSourceEdgeType: unknown
}) {
  return (
    <div className="flex shrink-0 flex-wrap items-center justify-between gap-2 border-b border-[var(--color-border-muted)] px-3 py-3">
      <div className="min-w-0">
        <div className="truncate text-sm font-semibold text-[var(--color-text-primary)]">{workflowName}</div>
        <div className="mt-0.5 truncate font-mono text-xs text-[var(--color-text-muted)]">{workflowId}</div>
      </div>
      <div className="flex items-center gap-1.5">
        <Badge variant="default">{definition.nodes.length} 节点</Badge>
        <Badge variant="default">{definition.edges.length} 连线</Badge>
        {selectedNodeCount > 1 ? <Badge variant="info">已选 {selectedNodeCount} 个节点</Badge> : null}
        {connectSourceId ? <Badge variant="info">连线源：{nodeLabel(definition, connectSourceId)} · {edgeTypeLabel(connectSourceEdgeType)}</Badge> : null}
      </div>
    </div>
  )
}

export function CanvasEdgeToolbar({
  edge,
  definition,
  onEdit,
  onDelete,
}: {
  edge: RenderedEdge | null
  definition: WorkflowDefinition
  onEdit: (edgeId: string) => void
  onDelete: (edgeId: string) => void
}) {
  if (!edge) return null
  return (
    <div className="absolute right-3 top-3 z-30 w-64 rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3 text-xs shadow-lg">
      <div className="mb-2 flex items-center justify-between gap-2">
        <span className="font-semibold text-[var(--color-text-primary)]">连线</span>
        <span className="flex items-center gap-1">
          <Button size="sm" variant="ghost" className="h-7 px-2" onClick={() => onEdit(edge.id)}>
            <Settings className="h-3.5 w-3.5" />
            编辑
          </Button>
          <Button size="sm" variant="ghost" className="h-7 px-2 text-[var(--color-error)] hover:text-[var(--color-error)]" onClick={() => onDelete(edge.id)}>
            <Trash2 className="h-3.5 w-3.5" />
            删除
          </Button>
        </span>
      </div>
      <div className="space-y-1.5 text-[var(--color-text-muted)]">
        <div className="flex items-center justify-between gap-2">
          <span>从</span>
          <span className="truncate font-medium text-[var(--color-text-primary)]">{nodeLabel(definition, edge.source)}</span>
        </div>
        <div className="flex items-center justify-between gap-2">
          <span>到</span>
          <span className="truncate font-medium text-[var(--color-text-primary)]">{nodeLabel(definition, edge.target)}</span>
        </div>
        <div className="flex items-center justify-between gap-2">
          <span>类型</span>
          <span className="truncate font-medium text-[var(--color-text-primary)]">{edgeTypeLabel(edge.edgeType)}</span>
        </div>
        <div className="flex items-center justify-between gap-2">
          <span>路径</span>
          <span className="truncate font-medium text-[var(--color-text-primary)]">{edgePathStrategyLabel(edge.pathStrategy)}</span>
        </div>
        {edge.condition ? (
          <div className="rounded-md bg-[var(--color-bg-secondary)] px-2 py-1.5">
            <div className="text-[10px] text-[var(--color-text-muted)]">条件表达式</div>
            <div className="mt-0.5 line-clamp-2 font-mono text-[11px] text-[var(--color-text-primary)]">{edge.condition}</div>
          </div>
        ) : null}
      </div>
    </div>
  )
}
