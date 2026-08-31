import { AlertTriangle, ShieldAlert } from 'lucide-react'

import { Button, Modal } from '../../../shared/components'
import type { RpaDesignerTrialApproval } from './useRpaDesignerTrialRun'

type Props = {
  approval: RpaDesignerTrialApproval | null
  onConfirm: () => void
  onClose: () => void
}

export function RpaDesignerRiskApprovalModal({ approval, onConfirm, onClose }: Props) {
  if (!approval) return null
  const { preflight, pending, error } = approval
  return (
    <Modal
      open
      onClose={onClose}
      title="高风险试运行确认"
      width="640px"
      closable={!pending}
      closeOnOverlayClick={false}
      footer={(
        <>
          <Button variant="secondary" onClick={onClose} disabled={pending}>取消</Button>
          <Button variant="danger" onClick={onConfirm} loading={pending} disabled={pending}>
            {!pending ? <ShieldAlert className="h-4 w-4" /> : null}
            确认并试运行
          </Button>
        </>
      )}
    >
      <div className="space-y-4">
        <div className="flex items-start gap-3 border-b border-[var(--color-border-muted)] pb-4">
          <AlertTriangle className="mt-0.5 h-5 w-5 shrink-0 text-[var(--color-warning)]" />
          <div className="min-w-0">
            <p className="text-sm font-medium text-[var(--color-text-primary)]">{preflight.findings.length} 个需确认操作</p>
            <p className="mt-1 break-all text-xs text-[var(--color-text-muted)]">{preflight.targetOrigin || '当前页面'}</p>
          </div>
        </div>
        <ul className="max-h-[45vh] divide-y divide-[var(--color-border-muted)] overflow-y-auto" aria-label="高风险操作列表">
          {preflight.findings.map(finding => (
            <li key={finding.actionId} className="py-3 first:pt-0 last:pb-0">
              <div className="flex items-start justify-between gap-3">
                <div className="min-w-0">
                  <p className="text-sm font-medium text-[var(--color-text-primary)]">{effectLabel(finding.effect)}</p>
                  <p className="mt-1 break-words text-xs text-[var(--color-text-secondary)]">{finding.targetSummary}</p>
                </div>
                <span className="shrink-0 text-xs font-medium text-[var(--color-danger)]">{riskLabel(finding.risk)}</span>
              </div>
            </li>
          ))}
        </ul>
        {error ? (
          <div role="alert" className="border-l-2 border-[var(--color-danger)] bg-[var(--color-danger-muted)] px-3 py-2 text-sm text-[var(--color-danger)]">
            {error.message}
          </div>
        ) : null}
      </div>
    </Modal>
  )
}

function effectLabel(effect: string): string {
  const labels: Record<string, string> = {
    purchase: '购买或支付确认',
    delete: '删除操作',
    submit: '最终表单提交',
    'final-confirmation': '最终确认',
    'external-http': '外部 HTTP 请求',
    notification: '系统通知',
    'file-upload': '文件上传',
    'instance-close': '关闭浏览器实例',
    'window-close': '关闭浏览器窗口',
    'arbitrary-script': '执行 JavaScript',
  }
  return labels[effect] || effect
}

function riskLabel(risk: string): string {
  if (risk === 'medium') return '中风险'
  if (risk === 'prohibited') return '禁止'
  return '高风险'
}
