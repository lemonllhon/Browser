import { Button, Modal } from '../../../../shared/components'
import { isProtoJSONObject } from '../../../../shared/ipc/json'
import type { ProxyIPHealthResult } from '../../types'

interface ProxyIPHealthDetailModalProps {
  open: boolean
  detail: ProxyIPHealthResult | null
  onClose: () => void
}

export function ProxyIPHealthDetailModal({ open, detail, onClose }: ProxyIPHealthDetailModalProps) {
  const supplement = detail && isProtoJSONObject(detail.rawData?.riskSupplement) ? detail.rawData.riskSupplement : null
  const summary = supplement && isProtoJSONObject(supplement.summary) ? supplement.summary : null
  const typeDisputed = summary?.typeStatus === 'disputed'
  const providerSpecificScores = summary?.riskScoreStatus === 'provider_specific'

  return (
    <Modal
      open={open}
      onClose={onClose}
      title="IP健康原始返回"
      width="760px"
      footer={<Button variant="secondary" onClick={onClose}>关闭</Button>}
    >
      <div className="space-y-3">
        {detail && (
          <>
            <div className="text-xs text-[var(--color-text-muted)]">
              代理ID：{detail.proxyId} | 来源：{detail.source} | 时间：{detail.updatedAt}
            </div>
            {!detail.ok && (
              <div className="text-sm text-red-500">{detail.error || '检测失败'}</div>
            )}
            {(typeDisputed || providerSpecificScores) && (
              <div className="rounded-lg border border-amber-200 bg-amber-50 px-3 py-2 text-xs leading-5 text-amber-800">
                {typeDisputed && <div>补充源对节点类型的判断存在分歧，请按来源分别查看。</div>}
                {providerSpecificScores && <div>不同补充源的评分口径不同，不进行换算、平均或互相覆盖。</div>}
              </div>
            )}
            <pre className="max-h-[420px] overflow-auto text-xs leading-5 rounded-lg bg-[var(--color-bg-secondary)] border border-[var(--color-border)] p-3">
              {JSON.stringify(detail.rawData || {}, null, 2)}
            </pre>
          </>
        )}
      </div>
    </Modal>
  )
}
