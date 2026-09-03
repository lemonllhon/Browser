import { ReactNode, useState } from 'react'
import { ChevronDown } from 'lucide-react'
import clsx from 'clsx'

interface CardProps {
  title?: string
  subtitle?: string
  children: ReactNode
  className?: string
  contentClassName?: string
  padding?: 'none' | 'sm' | 'md' | 'lg'
  actions?: ReactNode
  hover?: boolean
  overflow?: 'hidden' | 'visible'
  collapsible?: boolean
  defaultCollapsed?: boolean
}

export function Card({ 
  title, 
  subtitle, 
  children, 
  className,
  contentClassName,
  padding = 'md',
  actions,
  hover = false,
  overflow = 'hidden',
  collapsible = false,
  defaultCollapsed = false,
}: CardProps) {
  const [collapsed, setCollapsed] = useState(defaultCollapsed)
  const paddings = {
    none: '',
    sm: 'p-4',
    md: 'p-5',
    lg: 'p-6',
  }

  return (
    <div 
      className={clsx(
        'bg-[var(--color-bg-surface)] rounded-xl',
        overflow === 'visible' ? 'overflow-visible' : 'overflow-hidden',
        'border border-[var(--color-border-default)]',
        'transition-all duration-200',
        hover && 'hover:shadow-[var(--shadow-md)] hover:border-[var(--color-border-strong)]',
        className
      )}
    >
      {(title || actions) && (
        <div className="flex items-center justify-between px-5 py-4 border-b border-[var(--color-border-muted)]">
          <div className="flex items-center gap-2 min-w-0">
            {collapsible && (
              <button
                type="button"
                aria-label={collapsed ? `展开${title || ''}` : `收起${title || ''}`}
                aria-expanded={!collapsed}
                className="flex h-6 w-6 shrink-0 items-center justify-center rounded-md text-[var(--color-text-muted)] hover:bg-[var(--color-bg-muted)] hover:text-[var(--color-text-primary)] transition-colors"
                onClick={() => setCollapsed(v => !v)}
              >
                <ChevronDown className={clsx('h-4 w-4 transition-transform duration-200', collapsed && '-rotate-90')} />
              </button>
            )}
            <button
              type="button"
              disabled={!collapsible}
              className={clsx('text-left min-w-0', collapsible && 'cursor-pointer')}
              onClick={() => collapsible && setCollapsed(v => !v)}
            >
              {title && (
                <h3 className="text-sm font-semibold text-[var(--color-text-primary)]">
                  {title}
                </h3>
              )}
              {subtitle && (
                <p className="text-xs text-[var(--color-text-muted)] mt-0.5">
                  {subtitle}
                </p>
              )}
            </button>
          </div>
          {actions && <div className="flex items-center gap-2">{actions}</div>}
        </div>
      )}
      {!collapsed && (
        <div className={clsx(paddings[padding], contentClassName)}>{children}</div>
      )}
    </div>
  )
}
