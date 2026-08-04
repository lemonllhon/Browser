import { Button, Modal } from '../../../../shared/components'
import type { BrowserProxy, BrowserProxyProbePolicy } from '../../types'
import { ProxyProbePolicyFields } from './ProxyProbePolicyFields'

interface ProxyBatchProbePolicyModalProps {
  open: boolean
  selectedCount: number
  policy: BrowserProxyProbePolicy
  candidates: BrowserProxy[]
  saving: boolean
  onClose: () => void
  onSave: () => void
  onChange: (policy: BrowserProxyProbePolicy) => void
}

export function ProxyBatchProbePolicyModal({
  open,
  selectedCount,
  policy,
  candidates,
  saving,
  onClose,
  onSave,
  onChange,
}: ProxyBatchProbePolicyModalProps) {
  return (
    <Modal
      open={open}
      onClose={onClose}
      title={`批量设置检测路径（${selectedCount}）`}
      width="680px"
      footer={
        <>
          <Button variant="secondary" onClick={onClose} disabled={saving}>取消</Button>
          <Button onClick={onSave} loading={saving}>应用到所选节点</Button>
        </>
      }
    >
      <div className="space-y-3">
        <p className="text-sm text-[var(--color-text-muted)]">
          仅修改所选节点的检测路径，不改变节点地址、订阅归属和已有检测结果。
        </p>
        <ProxyProbePolicyFields
          policy={policy}
          candidates={candidates}
          allowInherit
          onChange={onChange}
        />
      </div>
    </Modal>
  )
}
