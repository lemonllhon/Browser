import { ReactNode } from 'react'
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
}: CardProps) {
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
          <div>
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
          </div>
          {actions && <div className="flex items-center gap-2">{actions}</div>}
        </div>
      )}
      <div className={clsx(paddings[padding], contentClassName)}>{children}</div>
    </div>
  )
}
