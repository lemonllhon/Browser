import type { RpaAssistantPreview } from '../../../shared/backend/client'

export function CanvasGhostDiff({
  preview,
  offsetX,
  offsetY,
  width,
  height,
  focusedChangeId,
}: {
  preview: RpaAssistantPreview | null
  offsetX: number
  offsetY: number
  width: number
  height: number
  focusedChangeId?: string
}) {
  if (!preview) return null
  return (
    <div className="pointer-events-none absolute inset-0 z-10" data-rpa-assistant-ghost-layer="true" aria-hidden="true">
      <svg className="absolute left-0 top-0 overflow-visible" width={width} height={height}>
        {preview.edges.flatMap(change => {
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
      {preview.nodes.map(change => {
        const projection = change.kind === 'removed' ? change.before : change.after
        if (!projection) return null
        const focused = focusedChangeId === change.id
        return (
          <div
            key={change.id}
            data-rpa-assistant-ghost-id={change.id}
            className={[
              'absolute flex h-[108px] w-[218px] flex-col justify-between rounded-lg border-2 border-dashed px-3 py-2.5 shadow-sm',
              change.kind === 'removed'
                ? 'border-[var(--color-error)] bg-[var(--color-error-muted)]/70 text-[var(--color-error)] opacity-70'
                : change.kind === 'updated' || change.kind === 'moved'
                  ? 'border-[var(--color-warning)] bg-[var(--color-warning)]/10 text-[var(--color-text-primary)]'
                  : 'border-[var(--color-success)] bg-[var(--color-success)]/10 text-[var(--color-text-primary)]',
              focused ? 'ring-4 ring-[var(--color-accent)]/30' : '',
            ].join(' ')}
            style={{ left: projection.x + offsetX, top: projection.y + offsetY }}
          >
            <span className="text-xs font-semibold uppercase">{change.kind}</span>
            <span className="truncate text-sm font-semibold">{projection.label || projection.type}</span>
            <span className="truncate font-mono text-[11px] opacity-75">{projection.id}</span>
          </div>
        )
      })}
    </div>
  )
}
