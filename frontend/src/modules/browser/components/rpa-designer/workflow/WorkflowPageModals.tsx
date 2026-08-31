import { useEffect, useState, type FormEvent } from 'react'
import { Eraser, Trash2 } from 'lucide-react'
import { Button, FormItem, Input, Modal, Textarea, toast } from '../../../../../shared/components'
import { createRpaWorkflow } from '../../../../../shared/backend/client'
import type { ProtoRpaWorkflow } from '../../../../../shared/ipc/rpa'
import { errorToMessage } from '../model/errors'
import { stringifyWorkflowDefinition } from '../model/workflowDefinition'
import { createStarterDefinition } from './workflowTemplates'

export function WorkflowCreateModal({
  open,
  onClose,
  onCreated,
}: {
  open: boolean
  onClose: () => void
  onCreated: (workflow: ProtoRpaWorkflow) => void
}) {
  const [name, setName] = useState('')
  const [remark, setRemark] = useState('')
  const [error, setError] = useState('')
  const [submitting, setSubmitting] = useState(false)

  useEffect(() => {
    if (!open) return
    setName('')
    setRemark('')
    setError('')
  }, [open])

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!name.trim()) {
      setError('请填写工作流名称')
      return
    }
    setSubmitting(true)
    try {
      const workflow = await createRpaWorkflow({
        name: name.trim(),
        remark: remark.trim(),
        definitionJson: stringifyWorkflowDefinition(createStarterDefinition()),
      })
      if (workflow) {
        toast.success('工作流已创建')
        onCreated(workflow)
      }
    } catch (error) {
      setError(errorToMessage(error, '创建工作流失败'))
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <Modal
      open={open}
      onClose={onClose}
      title="新建工作流"
      width="560px"
      footer={
        <>
          <Button type="button" variant="secondary" onClick={onClose}>取消</Button>
          <Button type="submit" form="rpa-workflow-create-form" loading={submitting}>创建</Button>
        </>
      }
    >
      <form id="rpa-workflow-create-form" className="space-y-4" onSubmit={handleSubmit}>
        {error ? (
          <div className="rounded-lg border border-[var(--color-error)]/30 bg-[var(--color-error)]/10 px-3 py-2 text-sm text-[var(--color-error)]">
            {error}
          </div>
        ) : null}
        <FormItem label="工作流名称" required>
          <Input value={name} onChange={event => setName(event.target.value)} placeholder="例如：订单状态检查" />
        </FormItem>
        <FormItem label="备注">
          <Textarea value={remark} onChange={event => setRemark(event.target.value)} rows={3} placeholder="记录该流程的目标或业务说明" />
        </FormItem>
      </form>
    </Modal>
  )
}

export function WorkflowCleanupModal({
  workflow,
  selectedNodeCount,
  onClose,
  onDeleteWorkflow,
  onDeleteSelectedNodes,
  onResetCanvas,
}: {
  workflow: ProtoRpaWorkflow | null
  selectedNodeCount: number
  onClose: () => void
  onDeleteWorkflow: (workflow: ProtoRpaWorkflow) => void
  onDeleteSelectedNodes: () => void
  onResetCanvas: () => void
}) {
  return (
    <Modal open={Boolean(workflow)} onClose={onClose} title="清理工作流" width="520px">
      <div className="space-y-3 text-sm text-[var(--color-text-secondary)]">
        <div>
          请选择要执行的清理动作：{workflow ? <span className="font-medium text-[var(--color-text-primary)]">{workflow.name}</span> : null}
        </div>
        <div className="grid gap-2">
          <Button
            type="button"
            variant="danger"
            className="justify-start"
            onClick={() => {
              if (workflow) onDeleteWorkflow(workflow)
              onClose()
            }}
          >
            <Trash2 className="h-3.5 w-3.5" />
            删除对应工作流
          </Button>
          <Button
            type="button"
            variant="secondary"
            className="justify-start"
            disabled={selectedNodeCount === 0}
            onClick={onDeleteSelectedNodes}
          >
            <Trash2 className="h-3.5 w-3.5" />
            删除画布已勾选节点{selectedNodeCount > 0 ? `（${selectedNodeCount} 个）` : ''}
          </Button>
          <Button type="button" variant="secondary" className="justify-start" onClick={onResetCanvas}>
            <Eraser className="h-3.5 w-3.5" />
            初始化画布，只保留工作流入口触发器
          </Button>
        </div>
        <div className="text-xs text-[var(--color-text-muted)]">删除工作流会校验 RPA 任务引用；初始化和删除节点只修改当前画布草稿，保存后才会写入工作流。</div>
      </div>
    </Modal>
  )
}
