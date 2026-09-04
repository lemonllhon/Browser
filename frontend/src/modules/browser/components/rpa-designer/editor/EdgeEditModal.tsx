import { Trash2 } from 'lucide-react'
import { Button, FormItem, Input, Modal, Textarea } from '../../../../../shared/components'
import { RpaSelect as Select } from '../ui/RpaSelect'
import type {
  RpaBlockType,
  WorkflowEdge,
  WorkflowEdgePathStrategy,
  WorkflowEdgeType,
  WorkflowNode,
} from '../model/types'
import type { RenderedEdge } from '../canvas/types'

type EdgeEditOption = {
  value: string
  label: string
}

type EdgeEditModalProps = {
  edge: RenderedEdge | null
  nodes: WorkflowNode[]
  edgeTypeOptions: EdgeEditOption[]
  edgePathStrategyOptions: EdgeEditOption[]
  nodeTemplateFor: (type: RpaBlockType) => { label: string }
  onClose: () => void
  onUpdate: (edgeId: string, patch: Partial<WorkflowEdge>) => void
  onReconnect: (edgeId: string, source: string, target: string) => void
  onDelete: (edgeId: string) => void
}

export function EdgeEditModal({
  edge,
  nodes,
  edgeTypeOptions,
  edgePathStrategyOptions,
  nodeTemplateFor,
  onClose,
  onUpdate,
  onReconnect,
  onDelete,
}: EdgeEditModalProps) {
  if (!edge) return null
  const nodeOptions = nodes.map(node => ({ value: node.id, label: `${node.label || nodeTemplateFor(node.type).label} (${node.type})` }))

  return (
    <Modal
      open={Boolean(edge)}
      onClose={onClose}
      title="编辑连线"
      width="720px"
      footer={
        <>
          <Button type="button" variant="ghost" className="text-[var(--color-error)] hover:text-[var(--color-error)]" onClick={() => {
            onDelete(edge.id)
            onClose()
          }}>
            <Trash2 className="h-4 w-4" />
            删除连线
          </Button>
          <Button type="button" onClick={onClose}>完成</Button>
        </>
      }
    >
      <div className="space-y-4">
        <section className="rounded-lg border border-[var(--color-border-muted)] p-3">
          <div className="mb-3 text-sm font-semibold text-[var(--color-text-primary)]">重连</div>
          <div className="grid items-end gap-3 md:grid-cols-2">
            <FormItem label="起点节点">
              <Select
                value={edge.source}
                onChange={event => onReconnect(edge.id, event.target.value, edge.target)}
                options={nodeOptions}
              />
            </FormItem>
            <FormItem label="终点节点">
              <Select
                value={edge.target}
                onChange={event => onReconnect(edge.id, edge.source, event.target.value)}
                options={nodeOptions}
              />
            </FormItem>
          </div>
        </section>

        <section className="rounded-lg border border-[var(--color-border-muted)] p-3">
          <div className="mb-3 text-sm font-semibold text-[var(--color-text-primary)]">边属性</div>
          <div className="grid items-end gap-3 md:grid-cols-2">
            <FormItem label="连线标签">
              <Input value={edge.label || ''} placeholder="例如 success / false / retry" onChange={event => onUpdate(edge.id, { label: event.target.value })} />
            </FormItem>
            <FormItem label="连线类型">
              <Select
                value={edge.edgeType || 'normal'}
                onChange={event => onUpdate(edge.id, { edgeType: event.target.value as WorkflowEdgeType })}
                options={edgeTypeOptions}
              />
            </FormItem>
            <FormItem label="路径策略">
              <Select
                value={edge.pathStrategy || 'bezier'}
                onChange={event => onUpdate(edge.id, { pathStrategy: event.target.value as WorkflowEdgePathStrategy })}
                options={edgePathStrategyOptions}
              />
            </FormItem>
            <FormItem label="连线 ID">
              <Input value={edge.id} disabled />
            </FormItem>
            <FormItem label="条件表达式" className="md:col-span-2" hint="Phase 4 仅保存设计配置；Phase 5 runner 接入后解释执行。">
              <Textarea
                value={edge.condition || ''}
                rows={4}
                placeholder='例如 {{status}} === "ok"'
                onChange={event => onUpdate(edge.id, { condition: event.target.value })}
              />
            </FormItem>
            <FormItem label="备注" className="md:col-span-2">
              <Textarea
                value={edge.description || ''}
                rows={3}
                placeholder="说明这条边的用途、分支含义或失败路径。"
                onChange={event => onUpdate(edge.id, { description: event.target.value })}
              />
            </FormItem>
          </div>
        </section>
      </div>
    </Modal>
  )
}
