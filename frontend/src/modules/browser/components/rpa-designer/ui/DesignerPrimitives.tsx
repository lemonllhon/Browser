import type { ReactNode } from 'react'
import { CheckCircle2 } from 'lucide-react'

export function EmptyDashboardState({ icon, title, description }: { icon: ReactNode; title: string; description: string }) {
  return (
    <div className="rounded-lg border border-dashed border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] px-4 py-10 text-center">
      <div className="mx-auto flex h-10 w-10 items-center justify-center rounded-lg bg-[var(--color-accent-muted)] text-[var(--color-accent)]">
        {icon}
      </div>
      <div className="mt-3 text-sm font-semibold text-[var(--color-text-primary)]">{title}</div>
      <div className="mt-1 text-sm text-[var(--color-text-muted)]">{description}</div>
    </div>
  )
}

export function FlowLine({ label, value }: { label: string; value: string }) {
  return (
    <div className="flex items-center justify-between gap-3 rounded-md bg-[var(--color-bg-secondary)] px-3 py-2">
      <span>{label}</span>
      <span className="font-medium text-[var(--color-text-primary)]">{value}</span>
    </div>
  )
}

export function MetricPanel({ label, value, hint, icon, active = false, onClick }: { label: string; value: string; hint: string; icon: ReactNode; active?: boolean; onClick?: () => void }) {
  const className = [
    'rounded-lg border px-4 py-3 text-left transition-colors',
    active ? 'border-[var(--color-accent)] bg-[var(--color-accent-muted)] shadow-[0_0_0_2px_var(--color-accent-muted)]' : 'border-[var(--color-border-muted)] hover:border-[var(--color-border-strong)]',
    onClick ? 'cursor-pointer hover:bg-[var(--color-bg-muted)]' : '',
  ].join(' ')
  const content = (
    <>
      <div className="flex items-center justify-between gap-3">
        <span className={['text-xs', active ? 'font-medium text-[var(--color-accent)]' : 'text-[var(--color-text-muted)]'].join(' ')}>{label}</span>
        <span className="flex items-center gap-1.5 text-[var(--color-accent)]">
          {active ? <CheckCircle2 className="h-3.5 w-3.5" /> : null}
          {icon}
        </span>
      </div>
      <div className="mt-2 text-2xl font-semibold text-[var(--color-text-primary)]">{value}</div>
      <div className="mt-1 break-words text-xs text-[var(--color-text-muted)]">{hint}</div>
    </>
  )
  if (onClick) {
    return <button type="button" className={className} onClick={onClick}>{content}</button>
  }
  return <div className={className}>{content}</div>
}

export function SettingLine({ label, value }: { label: string; value: string }) {
  return (
    <div className="flex items-center justify-between gap-3 rounded-lg border border-[var(--color-border-muted)] px-4 py-3">
      <span className="text-sm text-[var(--color-text-secondary)]">{label}</span>
      <span className="text-sm font-medium text-[var(--color-text-primary)]">{value}</span>
    </div>
  )
}
