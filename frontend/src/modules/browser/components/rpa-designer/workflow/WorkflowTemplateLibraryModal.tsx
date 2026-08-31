import { useMemo } from 'react'
import { Download, Sparkles, Workflow } from 'lucide-react'
import { Badge, Button, Modal } from '../../../../../shared/components'
import type { WorkflowDefinition, WorkflowValidationReport, WorkflowValidationStatus } from '../model/types'
import type { DesignerWorkflowTemplateItem } from './types'

function ecommerceValidationStatusText(status: WorkflowValidationStatus): string {
  if (status === 'pass') return '通过'
  if (status === 'warning') return '需确认'
  return '需修复'
}

function ecommerceValidationBadgeVariant(status: WorkflowValidationStatus): 'success' | 'warning' | 'error' {
  if (status === 'pass') return 'success'
  if (status === 'warning') return 'warning'
  return 'error'
}

export function WorkflowTemplateLibraryModal({
  open,
  definition,
  templates,
  onClose,
  onApplyTemplate,
  onOpenEcommerceWizard,
  createEcommerceDefinition,
  validateDefinition,
  downloadNodeSchemaManifest,
}: {
  open: boolean
  definition: WorkflowDefinition
  templates: DesignerWorkflowTemplateItem[]
  onClose: () => void
  onApplyTemplate: (template: DesignerWorkflowTemplateItem) => void
  onOpenEcommerceWizard: () => void
  createEcommerceDefinition: () => WorkflowDefinition
  validateDefinition: (definition: WorkflowDefinition) => WorkflowValidationReport
  downloadNodeSchemaManifest: () => void
}) {
  const previews = useMemo(() => {
    const entries = templates.map(template => {
      const definition = template.kind === 'wizard'
        ? createEcommerceDefinition()
        : template.createDefinition?.()
      return [template.key, definition] as const
    })
    return Object.fromEntries(entries) as Record<string, WorkflowDefinition | undefined>
  }, [])
  const validationReport = useMemo(() => validateDefinition(definition), [definition, validateDefinition])

  return (
    <Modal
      open={open}
      onClose={onClose}
      title="RPA 模板库"
      width="920px"
      footer={(
        <div className="flex w-full flex-wrap items-center justify-between gap-2">
          <Button variant="secondary" onClick={downloadNodeSchemaManifest}>
            <Download className="h-4 w-4" />
            导出节点 Schema JSON
          </Button>
          <Button variant="secondary" onClick={onClose}>关闭</Button>
        </div>
      )}
    >
      <div className="space-y-4">
        <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] px-3 py-2 text-xs leading-5 text-[var(--color-text-muted)]">
          选择一个模板会生成可编辑的画布骨架。电商列表到详情采集保留结构化向导，其它模板会直接应用到当前工作流草稿。节点 Schema JSON 可供后续知识库和对话生成工作流复用。
        </div>
        <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3">
          <div className="flex flex-wrap items-start justify-between gap-3">
            <div className="min-w-0">
              <div className="flex flex-wrap items-center gap-2">
                <div className="text-sm font-semibold text-[var(--color-text-primary)]">当前工作流电商采集自检</div>
                <Badge variant={ecommerceValidationBadgeVariant(validationReport.status)}>{ecommerceValidationStatusText(validationReport.status)}</Badge>
              </div>
              <div className="mt-1 text-xs leading-5 text-[var(--color-text-muted)]">{validationReport.summary}</div>
            </div>
            <div className="text-[11px] text-[var(--color-text-muted)]">
              {validationReport.checks.filter(check => check.status === 'pass').length}/{validationReport.checks.length} 项通过
            </div>
          </div>
          <div className="mt-3 grid gap-2 md:grid-cols-2">
            {validationReport.checks.map(check => (
              <div key={check.id} className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] px-2 py-2">
                <div className="flex items-center gap-2">
                  <Badge variant={ecommerceValidationBadgeVariant(check.status)}>{ecommerceValidationStatusText(check.status)}</Badge>
                  <span className="min-w-0 truncate text-xs font-medium text-[var(--color-text-primary)]" title={check.title}>{check.title}</span>
                </div>
                <div className="mt-1 text-[11px] leading-5 text-[var(--color-text-secondary)]">{check.description}</div>
                {check.status !== 'pass' ? <div className="mt-1 text-[11px] leading-5 text-[var(--color-text-muted)]">{check.action}</div> : null}
              </div>
            ))}
          </div>
        </div>
        <div className="grid gap-3 md:grid-cols-2">
          {templates.map(template => {
            const Icon = template.icon
            const preview = previews[template.key]
            return (
              <div key={template.key} className="flex min-h-[190px] flex-col rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3">
                <div className="flex items-start gap-3">
                  <div className="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg bg-[var(--color-bg-secondary)] text-[var(--color-accent)]">
                    <Icon className="h-4 w-4" />
                  </div>
                  <div className="min-w-0 flex-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <div className="min-w-0 truncate text-sm font-semibold text-[var(--color-text-primary)]" title={template.title}>{template.title}</div>
                      <Badge variant={template.kind === 'wizard' ? 'success' : 'default'}>{template.kind === 'wizard' ? '向导' : '模板'}</Badge>
                    </div>
                    <div className="mt-1 text-[11px] text-[var(--color-text-muted)]">{template.category}</div>
                  </div>
                </div>
                <p className="mt-3 line-clamp-3 text-xs leading-5 text-[var(--color-text-secondary)]">{template.description}</p>
                <div className="mt-3 flex flex-wrap gap-1.5">
                  {template.tags.map(tag => (
                    <span key={tag} className="rounded-md border border-[var(--color-border-muted)] px-1.5 py-0.5 text-[10px] text-[var(--color-text-muted)]">{tag}</span>
                  ))}
                </div>
                <div className="mt-auto flex flex-wrap items-center justify-between gap-2 pt-3">
                  <div className="text-[11px] text-[var(--color-text-muted)]">
                    {preview ? `${preview.nodes.length} 个节点 / ${preview.edges.length} 条连线` : '待接入生成器'}
                  </div>
                  {template.kind === 'wizard' ? (
                    <Button size="sm" onClick={onOpenEcommerceWizard}>
                      <Sparkles className="h-3.5 w-3.5" />
                      打开向导
                    </Button>
                  ) : (
                    <Button size="sm" onClick={() => onApplyTemplate(template)} disabled={!template.createDefinition}>
                      <Workflow className="h-3.5 w-3.5" />
                      应用模板
                    </Button>
                  )}
                </div>
              </div>
            )
          })}
        </div>
      </div>
    </Modal>
  )
}
