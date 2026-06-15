import { useEffect, useRef, useState } from 'react'
import { Sliders } from 'lucide-react'
import { PROFILE_COLUMN_OPTIONS } from '../../config/browserListTable'

interface BrowserColumnVisibilityMenuProps {
  visibleColumnKeys: string[]
  onToggleColumn: (key: string) => void
}

export function BrowserColumnVisibilityMenu({ visibleColumnKeys, onToggleColumn }: BrowserColumnVisibilityMenuProps) {
  const [open, setOpen] = useState(false)
  const rootRef = useRef<HTMLDivElement | null>(null)

  useEffect(() => {
    if (!open) return
    const handleMouseDown = (event: MouseEvent) => {
      if (rootRef.current?.contains(event.target as Node)) return
      setOpen(false)
    }
    const handleKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') setOpen(false)
    }
    document.addEventListener('mousedown', handleMouseDown)
    document.addEventListener('keydown', handleKeyDown)
    return () => {
      document.removeEventListener('mousedown', handleMouseDown)
      document.removeEventListener('keydown', handleKeyDown)
    }
  }, [open])

  return (
    <div ref={rootRef} className="relative shrink-0">
      <button
        type="button"
        className="p-1.5 rounded text-[var(--color-text-muted)] hover:text-[var(--color-text-primary)] hover:bg-[var(--color-bg-secondary)] cursor-pointer"
        title="选择显示列"
        onClick={() => setOpen(prev => !prev)}
      >
        <Sliders className="w-4 h-4" />
      </button>
      {open && (
        <div className="absolute right-0 top-9 z-20 w-56 rounded-lg border border-[var(--color-border-default)] bg-[var(--color-bg-surface)] shadow-lg p-2">
          <div className="text-xs font-medium text-[var(--color-text-muted)] px-2 py-1">显示列</div>
          {PROFILE_COLUMN_OPTIONS.map(option => (
            <label key={option.key} className="flex items-center gap-2 px-2 py-1.5 text-sm text-[var(--color-text-primary)] rounded hover:bg-[var(--color-bg-secondary)] cursor-pointer">
              <input
                type="checkbox"
                className="w-4 h-4 accent-[var(--color-accent)]"
                checked={visibleColumnKeys.includes(option.key)}
                disabled={option.locked}
                onChange={() => onToggleColumn(option.key)}
              />
              <span>{option.label}</span>
            </label>
          ))}
        </div>
      )}
    </div>
  )
}
