import { useMemo } from 'react'
import { Button, Modal } from '../../../../../shared/components'
import type { ProtoRpaWorkflow } from '../../../../../shared/backend/client'
import { formatDesignerDateTime } from '../logs/runModel'
import type { WorkflowDefinition } from '../model/types'
import { formatStorageBytes } from '../storage/storageModel'

export function WorkflowDetailModal({
  workflow,
  onClose,
  parseDefinition,
  createEmptyDefinition,
}: {
  workflow: ProtoRpaWorkflow | null
  onClose: () => void
  parseDefinition: (value: string) => WorkflowDefinition
  createEmptyDefinition: () => WorkflowDefinition
}) {
  const definition = useMemo(() => workflow ? parseDefinition(workflow.definitionJson) : createEmptyDefinition(), [createEmptyDefinition, parseDefinition, workflow])

  return (
    <Modal
      open={Boolean(workflow)}
      onClose={onClose}
      title="工作流详情"
      width="620px"
      footer={<Button variant="secondary" onClick={onClose}>关闭</Button>}
    >
      {workflow ? (
        <div className="space-y-4">
          <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] p-3">
            <div className="truncate text-base font-semibold text-[var(--color-text-primary)]" title={workflow.name}>{workflow.name}</div>
            <div className="mt-1 text-sm text-[var(--color-text-muted)]">{workflow.remark || '暂无备注'}</div>
          </div>

          <div className="grid gap-2 sm:grid-cols-2">
            <WorkflowDetailField label="工作流 ID" value={workflow.workflowId} mono />
            <WorkflowDetailField label="定义大小" value={formatStorageBytes(workflow.definitionJson.length)} />
            <WorkflowDetailField label="创建时间" value={formatDesignerDateTime(workflow.createdAt)} />
            <WorkflowDetailField label="更新时间" value={formatDesignerDateTime(workflow.updatedAt)} />
            <WorkflowDetailField label="节点数量" value={`${definition.nodes.length} 个`} />
            <WorkflowDetailField label="连线数量" value={`${definition.edges.length} 条`} />
            <WorkflowDetailField label="变量数量" value={`${Object.keys(definition.variables || {}).length} 个`} />
            <WorkflowDetailField label="设置项" value={`${Object.keys(definition.settings || {}).length} 个`} />
          </div>

          <div className="rounded-lg border border-[var(--color-border-muted)] p-3">
            <div className="text-sm font-semibold text-[var(--color-text-primary)]">节点概览</div>
            {definition.nodes.length > 0 ? (
              <div className="mt-2 grid max-h-[220px] gap-1.5 overflow-y-auto overflow-x-hidden pr-1">
                {definition.nodes.map(node => (
                  <div key={node.id} className="flex min-w-0 items-center justify-between gap-3 rounded-md bg-[var(--color-bg-secondary)] px-2 py-1.5 text-xs">
                    <span className="min-w-0 truncate text-[var(--color-text-primary)]" title={node.label}>{node.label}</span>
                    <span className="shrink-0 font-mono text-[10px] text-[var(--color-text-muted)]">{node.type}</span>
                  </div>
                ))}
              </div>
            ) : (
              <div className="mt-2 text-xs text-[var(--color-text-muted)]">暂无节点</div>
            )}
          </div>
        </div>
      ) : null}
    </Modal>
  )
}

export function WorkflowDetailField({ label, value, mono }: { label: string; value: string; mono?: boolean }) {
  return (
    <div className="min-w-0 rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] px-3 py-2">
      <div className="text-[11px] text-[var(--color-text-muted)]">{label}</div>
      <div className={['mt-1 truncate text-sm text-[var(--color-text-primary)]', mono ? 'font-mono text-xs' : ''].join(' ')} title={value}>
        {value || '-'}
      </div>
    </div>
  )
}
