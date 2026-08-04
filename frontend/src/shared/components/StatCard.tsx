import { ReactNode } from 'react'
import clsx from 'clsx'

interface StatCardProps {
  title: string
  value: string | number
  icon?: ReactNode
  compact?: boolean
  trend?: {
    value: number
    label: string
  }
}

export function StatCard({ title, value, icon, compact = false, trend }: StatCardProps) {
  return (
    <div 
      className={clsx(
        'bg-[var(--color-bg-surface)] rounded-xl overflow-hidden',
        'border border-[var(--color-border-default)]',
        'transition-all duration-200',
        'hover:border-[var(--color-border-strong)]',
        'group'
      )}
    >
      <div className={clsx(compact ? 'px-4 py-3' : 'p-5')}>
        <div className={clsx('flex justify-between gap-4', compact ? 'items-center' : 'items-start')}>
          <div className={clsx('flex-1 min-w-0', compact && 'flex items-center gap-3')}>
            <p className="text-xs text-[var(--color-text-muted)] font-medium tracking-wide uppercase">
              {title}
            </p>
            <p className={clsx('font-semibold text-[var(--color-text-primary)] tabular-nums', compact ? 'text-xl' : 'mt-2 text-2xl')}>
              {value}
            </p>
            {trend && (
              <div className={clsx('flex items-center gap-1.5', compact ? 'ml-auto' : 'mt-2')}>
                <span className={clsx(
                  'text-xs font-medium',
                  trend.value >= 0 ? 'text-[var(--color-success)]' : 'text-[var(--color-error)]'
                )}>
                  {trend.value >= 0 ? '↑' : '↓'} {Math.abs(trend.value)}%
                </span>
                <span className="text-xs text-[var(--color-text-muted)]">
                  {trend.label}
                </span>
              </div>
            )}
          </div>
          {icon && (
            <div className={clsx(
              'bg-[var(--color-bg-muted)] flex shrink-0 items-center justify-center text-[var(--color-text-secondary)] transition-colors group-hover:bg-[var(--color-accent-muted)]',
              compact ? 'h-9 w-9 rounded-lg' : 'h-11 w-11 rounded-xl',
            )}>
              {icon}
            </div>
          )}
        </div>
      </div>
    </div>
  )
}
