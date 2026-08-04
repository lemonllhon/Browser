import { Sliders } from 'lucide-react'
import { PROXY_COLUMN_OPTIONS } from '../../config/proxyPoolColumns'
import type { ProxyPoolColumnOption } from '../../config/proxyPoolColumns'
import { ProxyCheckbox } from './ProxyThemeControls'

interface ProxyColumnVisibilityMenuProps {
  visibleColumnKeys: string[]
  onToggleColumn: (key: string) => void
  options?: ProxyPoolColumnOption[]
  label?: string
}

export function ProxyColumnVisibilityMenu({
  visibleColumnKeys,
  onToggleColumn,
  options = PROXY_COLUMN_OPTIONS,
  label = '显示列',
}: ProxyColumnVisibilityMenuProps) {
  return (
    <details className="relative">
      <summary className="list-none inline-flex items-center justify-center h-8 w-8 rounded-md border border-[var(--color-border-default)] text-[var(--color-text-muted)] hover:text-[var(--color-text-primary)] hover:bg-[var(--color-bg-secondary)] cursor-pointer" title={`选择${label}`}>
        <Sliders className="w-4 h-4" />
      </summary>
      <div className="absolute right-0 top-9 z-20 w-56 rounded-lg border border-[var(--color-border-default)] bg-[var(--color-bg-surface)] shadow-lg p-2">
        <div className="text-xs font-medium text-[var(--color-text-muted)] px-2 py-1">{label}</div>
        {options.map(option => (
          <ProxyCheckbox
            key={option.key}
            checked={visibleColumnKeys.includes(option.key)}
            disabled={option.locked}
            onChange={() => onToggleColumn(option.key)}
            ariaLabel={`${visibleColumnKeys.includes(option.key) ? '隐藏' : '显示'}${option.label}列`}
            label={option.label}
            className="flex w-full justify-start gap-2 rounded px-2 py-1.5 text-sm text-[var(--color-text-primary)] hover:bg-[var(--color-bg-secondary)]"
          />
        ))}
      </div>
    </details>
  )
}
