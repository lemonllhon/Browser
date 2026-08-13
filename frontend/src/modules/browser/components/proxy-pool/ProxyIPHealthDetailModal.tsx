import { Button, Modal } from '../../../../shared/components'
import { isProtoJSONObject } from '../../../../shared/ipc/json'
import type { ProxyIPHealthResult } from '../../types'

interface ProxyIPHealthDetailModalProps {
  open: boolean
  detail: ProxyIPHealthResult | null
  onClose: () => void
}

interface RiskTrendPoint {
  checkedAt: string
  fraudScore: number
  status: string
  ip: string
}

function textValue(value: unknown): string {
  return typeof value === 'string' ? value : value == null ? '' : String(value)
}

function riskTrendPoints(detail: ProxyIPHealthResult | null): RiskTrendPoint[] {
  const history = detail?.rawData?.riskSupplementHistory
  if (!Array.isArray(history)) return []
  return history.flatMap(value => {
    if (!isProtoJSONObject(value)) return []
    const score = Number(value.fraudScore)
    const checkedAt = textValue(value.checkedAt)
    if (!Number.isFinite(score) || !checkedAt) return []
    return [{
      checkedAt,
      fraudScore: Math.max(0, Math.min(100, score)),
      status: textValue(value.status),
      ip: textValue(value.ip),
    }]
  })
}

function formatCheckedAt(value: string): string {
  const parsed = new Date(value)
  if (Number.isNaN(parsed.getTime())) return value || '-'
  return parsed.toLocaleString()
}

function RiskTrendChart({ points }: { points: RiskTrendPoint[] }) {
  if (points.length < 2) return null
  const width = 660
  const height = 176
  const padding = { left: 38, right: 18, top: 18, bottom: 34 }
  const plotWidth = width - padding.left - padding.right
  const plotHeight = height - padding.top - padding.bottom
  const x = (index: number) => padding.left + (plotWidth * index) / (points.length - 1)
  const y = (score: number) => padding.top + plotHeight * (1 - score / 100)
  const polyline = points.map((point, index) => `${x(index)},${y(point.fraudScore)}`).join(' ')
  const latest = points[points.length - 1]
  const scores = points.map(point => point.fraudScore)

  return (
    <section className="rounded-xl border border-[var(--color-border)] bg-[var(--color-bg-surface)] p-3" aria-label="风险评分趋势">
      <div className="mb-2 flex items-center justify-between gap-3">
        <div>
          <div className="text-sm font-medium text-[var(--color-text-primary)]">风险评分趋势</div>
          <div className="text-xs text-[var(--color-text-muted)]">仅展示可比较的 0–100 风险评分；补充源失败不会改判主健康。</div>
        </div>
        <div className="shrink-0 text-right">
          <div className="text-lg font-semibold text-[var(--color-info)]">{latest.fraudScore}</div>
          <div className="text-[11px] text-[var(--color-text-muted)]">最近 · 共 {points.length} 次</div>
        </div>
      </div>
      <svg className="h-auto w-full" viewBox={`0 0 ${width} ${height}`} role="img" aria-label={`风险评分从 ${points[0].fraudScore} 变化到 ${latest.fraudScore}`}>
        {[0, 25, 50, 75, 100].map(score => (
          <g key={score}>
            <line x1={padding.left} x2={width - padding.right} y1={y(score)} y2={y(score)} stroke="var(--color-border)" strokeWidth="1" />
            <text x={padding.left - 8} y={y(score) + 4} textAnchor="end" fontSize="10" fill="var(--color-text-muted)">{score}</text>
          </g>
        ))}
        <polyline points={polyline} fill="none" stroke="var(--color-info)" strokeWidth="2.5" strokeLinejoin="round" strokeLinecap="round" />
        {points.map((point, index) => (
          <circle key={`${point.checkedAt}-${index}`} cx={x(index)} cy={y(point.fraudScore)} r="4" fill="var(--color-bg-surface)" stroke="var(--color-info)" strokeWidth="2">
            <title>{`${formatCheckedAt(point.checkedAt)} · 风险 ${point.fraudScore}${point.ip ? ` · ${point.ip}` : ''}${point.status ? ` · ${point.status}` : ''}`}</title>
          </circle>
        ))}
        <text x={padding.left} y={height - 10} textAnchor="start" fontSize="10" fill="var(--color-text-muted)">{formatCheckedAt(points[0].checkedAt)}</text>
        <text x={width - padding.right} y={height - 10} textAnchor="end" fontSize="10" fill="var(--color-text-muted)">{formatCheckedAt(latest.checkedAt)}</text>
      </svg>
      <div className="mt-1 flex gap-4 text-[11px] text-[var(--color-text-muted)]">
        <span>最低 {Math.min(...scores)}</span>
        <span>最高 {Math.max(...scores)}</span>
        <span>变化 {latest.fraudScore - points[0].fraudScore > 0 ? '+' : ''}{latest.fraudScore - points[0].fraudScore}</span>
      </div>
    </section>
  )
}

export function ProxyIPHealthDetailModal({ open, detail, onClose }: ProxyIPHealthDetailModalProps) {
  const supplement = detail && isProtoJSONObject(detail.rawData?.riskSupplement) ? detail.rawData.riskSupplement : null
  const summary = supplement && isProtoJSONObject(supplement.summary) ? supplement.summary : null
  const typeDisputed = summary?.typeStatus === 'disputed'
  const providerSpecificScores = summary?.riskScoreStatus === 'provider_specific'
  const riskStatus = textValue(detail?.rawData?.riskSupplementStatus) || 'pending'
  const riskSource = textValue(detail?.rawData?.riskSupplementSource) || 'risk-aggregate'
  const riskCheckedAt = textValue(detail?.rawData?.riskSupplementCheckedAt)
  const points = riskTrendPoints(detail)
  const primarySource = (detail?.source || 'trace-cloudflare').replace(/\+risk-aggregate/gi, '')

  return (
    <Modal
      open={open}
      onClose={onClose}
      title="IP 健康来源与详情"
      width="880px"
      footer={<Button variant="secondary" onClick={onClose}>关闭</Button>}
    >
      <div className="space-y-3">
        {detail && (
          <>
            <div className="grid gap-3 md:grid-cols-2">
              <section className="rounded-xl border border-[var(--color-border)] bg-[var(--color-bg-secondary)] p-3">
                <div className="text-xs text-[var(--color-text-muted)]">主健康来源</div>
                <div className="mt-1 text-sm font-medium text-[var(--color-text-primary)]">{primarySource}</div>
                <div className="mt-2 text-xs leading-5 text-[var(--color-text-secondary)]">
                  <div>状态：<span className={detail.ok ? 'text-[var(--color-success)]' : 'text-[var(--color-error)]'}>{detail.ok ? '健康通过' : '检测失败'}</span></div>
                  <div>出口：{detail.ip || '-'}</div>
                  <div>地区：{[detail.country, detail.region, detail.city].filter(Boolean).join(' / ') || '-'}</div>
                  <div>时间：{formatCheckedAt(detail.updatedAt)}</div>
                </div>
              </section>
              <section className="rounded-xl border border-[var(--color-border)] bg-[var(--color-bg-secondary)] p-3">
                <div className="text-xs text-[var(--color-text-muted)]">后台风险补充</div>
                <div className="mt-1 text-sm font-medium text-[var(--color-text-primary)]">{riskSource}</div>
                <div className="mt-2 text-xs leading-5 text-[var(--color-text-secondary)]">
                  <div>状态：{riskStatus === 'passed' ? '已完成' : riskStatus === 'partial' ? '部分完成' : riskStatus === 'failed' ? '补充失败（不影响健康）' : '后台排队/待补充'}</div>
                  <div>评分：{supplement && typeof supplement.fraudScore === 'number' ? supplement.fraudScore : '暂无可比较评分'}</div>
                  <div>时间：{riskCheckedAt ? formatCheckedAt(riskCheckedAt) : '-'}</div>
                  <div>规则：单节点串行，不占用批量主健康并发</div>
                </div>
              </section>
            </div>
            {!detail.ok && (
              <div className="text-sm text-[var(--color-error)]">{detail.error || '检测失败'}</div>
            )}
            {(typeDisputed || providerSpecificScores) && (
              <div className="rounded-lg border border-[var(--color-warning)] bg-[var(--color-warning-muted)] px-3 py-2 text-xs leading-5 text-[var(--color-text-primary)]">
                {typeDisputed && <div>补充源对节点类型的判断存在分歧，请按来源分别查看。</div>}
                {providerSpecificScores && <div>不同补充源的评分口径不同，不进行换算、平均或互相覆盖。</div>}
              </div>
            )}
            <RiskTrendChart points={points} />
            <div>
              <div className="mb-2 text-xs font-medium text-[var(--color-text-secondary)]">完整检测数据</div>
              <pre className="max-h-[360px] overflow-auto rounded-lg border border-[var(--color-border)] bg-[var(--color-bg-secondary)] p-3 text-xs leading-5 text-[var(--color-text-primary)]">
                {JSON.stringify(detail.rawData || {}, null, 2)}
              </pre>
            </div>
          </>
        )}
      </div>
    </Modal>
  )
}
