import { useMemo } from 'react'
import { Sliders } from 'lucide-react'
import { PROXY_COLUMN_OPTIONS } from '../../config/proxyPoolColumns'
import type { ProxyPoolColumnOption } from '../../config/proxyPoolColumns'
import { ProxyCheckbox } from '../BrowserThemeControls'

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
  const orderedOptions = useMemo(() => {
    const visualLength = (value: string) => Array.from(value.replace(/\s+/g, '')).reduce(
      (total, character) => total + (/^[\x00-\xff]$/.test(character) ? 1 : 2),
      0,
    )
    return options
      .map((option, index) => ({ option, index }))
      .sort((left, right) => {
        if (left.option.key === 'checkbox') return -1
        if (right.option.key === 'checkbox') return 1
        if (left.option.key === 'actions') return 1
        if (right.option.key === 'actions') return -1
        return visualLength(left.option.label) - visualLength(right.option.label) || left.index - right.index
      })
      .map(item => item.option)
  }, [options])

  return (
    <details className="relative">
      <summary className="list-none inline-flex items-center justify-center h-8 w-8 rounded-md border border-[var(--color-border-default)] text-[var(--color-text-muted)] hover:text-[var(--color-text-primary)] hover:bg-[var(--color-bg-secondary)] cursor-pointer" title={`选择${label}`}>
        <Sliders className="w-4 h-4" />
      </summary>
      <div className="absolute right-0 top-9 z-20 w-60 rounded-lg border border-[var(--color-border-default)] bg-[var(--color-bg-surface)] p-2 shadow-[var(--shadow-lg)]">
        <div className="text-xs font-medium text-[var(--color-text-muted)] px-2 py-1">{label}</div>
        {orderedOptions.map(option => (
          <ProxyCheckbox
            key={option.key}
            checked={visibleColumnKeys.includes(option.key)}
            disabled={option.locked}
            onChange={() => onToggleColumn(option.key)}
            ariaLabel={`${visibleColumnKeys.includes(option.key) ? '隐藏' : '显示'}${option.label}列`}
            label={option.label}
            className="flex w-full !justify-start gap-2 rounded-md px-2 py-1.5 text-sm text-[var(--color-text-primary)] hover:bg-[var(--color-bg-secondary)]"
          />
        ))}
      </div>
    </details>
  )
}
