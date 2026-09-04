import type { RpaAssistantPreview } from '../../../shared/backend/client'

export function CanvasGhostDiff({
  preview,
  offsetX,
  offsetY,
  width,
  height,
  focusedChangeId,
  activity,
  workingPoint,
}: {
  preview: RpaAssistantPreview | null
  offsetX: number
  offsetY: number
  width: number
  height: number
  focusedChangeId?: string
  activity?: string
  workingPoint?: { x: number; y: number } | null
}) {
  if (!preview && !workingPoint) return null
  return (
    <div className="pointer-events-none absolute inset-0 z-10" data-rpa-assistant-ghost-layer="true">
      <svg className="absolute left-0 top-0 overflow-visible" width={width} height={height}>
        {preview?.edges.flatMap(change => {
          const projections = change.kind === 'removed'
            ? change.before ? [{ projection: change.before, tone: 'removed' }] : []
            : change.after ? [{ projection: change.after, tone: change.kind }] : []
          return projections.map(({ projection, tone }) => {
            const startX = projection.sourceX + offsetX
            const startY = projection.sourceY + offsetY
            const endX = projection.targetX + offsetX
            const endY = projection.targetY + offsetY
            const middleX = Math.max(startX + 36, (startX + endX) / 2)
            return (
              <path
                key={`${change.id}-${tone}`}
                d={`M ${startX} ${startY} C ${middleX} ${startY}, ${middleX} ${endY}, ${endX} ${endY}`}
                fill="none"
                stroke={tone === 'removed' ? 'var(--color-error)' : tone === 'updated' ? 'var(--color-warning)' : 'var(--color-success)'}
                strokeWidth="3"
                strokeDasharray="7 6"
                opacity="0.8"
              />
            )
          })
        })}
      </svg>
      {workingPoint && !preview ? (
        <div
          role="status"
          aria-live="polite"
          data-rpa-assistant-working-node="true"
          className="absolute flex h-[108px] w-[218px] flex-col items-center justify-center gap-2 overflow-visible rounded-lg border-2 border-dashed border-[var(--color-accent)] bg-[var(--color-accent)]/10 px-3 py-2.5 text-center text-[var(--color-text-primary)] shadow-sm motion-safe:animate-pulse"
          style={{ left: workingPoint.x + offsetX, top: workingPoint.y + offsetY }}
        >
          <span aria-hidden="true" className="absolute -inset-2 rounded-xl border-2 border-[var(--color-accent)]/45 motion-safe:animate-ping motion-reduce:hidden" />
          <span className="text-sm font-semibold">{activity || 'AI 正在处理节点'}</span>
          <span className="text-[11px] text-[var(--color-text-muted)]">完成后将显示真实节点预览</span>
        </div>
      ) : null}
      {preview?.nodes.map(change => {
        const projection = change.kind === 'removed' ? change.before : change.after
        if (!projection) return null
        const focused = focusedChangeId === change.id
		const active = Boolean(activity) && (!focusedChangeId || focused)
        return (
          <div
            key={change.id}
            aria-hidden="true"
            data-rpa-assistant-ghost-id={change.id}
            className={[
              'absolute flex h-[108px] w-[218px] flex-col justify-between rounded-lg border-2 border-dashed px-3 py-2.5 shadow-sm',
              change.kind === 'removed'
                ? 'border-[var(--color-error)] bg-[var(--color-error-muted)]/70 text-[var(--color-error)]'
                : change.kind === 'updated' || change.kind === 'moved'
                  ? 'border-[var(--color-warning)] bg-[var(--color-warning)]/10 text-[var(--color-text-primary)]'
                  : 'border-[var(--color-success)] bg-[var(--color-success)]/10 text-[var(--color-text-primary)]',
              focused ? 'ring-4 ring-[var(--color-accent)]/30' : '',
            ].join(' ')}
            style={{ left: projection.x + offsetX, top: projection.y + offsetY }}
          >
			{active ? <span className="absolute -inset-2 rounded-xl border-2 border-[var(--color-accent)]/45 motion-safe:animate-ping motion-reduce:hidden" /> : null}
			{active ? <span className="text-[11px] font-semibold text-[var(--color-accent)]">{activity}</span> : null}
            <span className="text-xs font-semibold uppercase">{change.kind}</span>
            <span className="truncate text-sm font-semibold">{projection.label || projection.type}</span>
            <span className="truncate font-mono text-[11px] text-[var(--color-text-secondary)]">{projection.id}</span>
          </div>
        )
      })}
    </div>
  )
}
