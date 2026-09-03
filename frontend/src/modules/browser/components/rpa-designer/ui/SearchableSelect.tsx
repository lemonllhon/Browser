import { useEffect, useRef, useState } from 'react'
import { CheckCircle2, ChevronDown, Search } from 'lucide-react'
import { Input } from '../../../../../shared/components'

export function SearchableSelect({
  options,
  value,
  onChange,
  disabled,
  className,
  searchPlaceholder = '搜索',
  title,
}: {
  options: Array<{ value: string; label: string }>
  value: string
  onChange: (value: string) => void
  disabled?: boolean
  className?: string
  searchPlaceholder?: string
  title?: string
}) {
  const rootRef = useRef<HTMLDivElement | null>(null)
  const searchRef = useRef<HTMLInputElement | null>(null)
  const [open, setOpen] = useState(false)
  const [keyword, setKeyword] = useState('')
  const query = keyword.trim().toLowerCase()
  const selectedOption = options.find(option => option.value === value)
  const filteredOptions = query
    ? options.filter(option => `${option.label} ${option.value}`.toLowerCase().includes(query))
    : options
  const visibleOptions = selectedOption && !filteredOptions.some(option => option.value === selectedOption.value)
    ? [selectedOption, ...filteredOptions]
    : filteredOptions

  useEffect(() => {
    if (!open) return
    const timer = window.setTimeout(() => searchRef.current?.focus(), 0)
    function handlePointerDown(event: PointerEvent) {
      if (!rootRef.current || rootRef.current.contains(event.target as Node)) return
      setOpen(false)
    }
    document.addEventListener('pointerdown', handlePointerDown)
    return () => {
      window.clearTimeout(timer)
      document.removeEventListener('pointerdown', handlePointerDown)
    }
  }, [open])

  function selectValue(nextValue: string) {
    onChange(nextValue)
    setKeyword('')
    setOpen(false)
  }

  return (
    <div ref={rootRef} className={['relative', className || ''].join(' ')} title={title}>
      <button
        type="button"
        className="flex h-9 w-full items-center justify-between gap-2 rounded-lg border border-[var(--color-border-default)] bg-[var(--color-bg-surface)] px-3 text-left text-sm text-[var(--color-text-primary)] transition-colors hover:border-[var(--color-border-strong)] disabled:cursor-not-allowed disabled:bg-[var(--color-bg-muted)] disabled:text-[var(--color-text-muted)]"
        disabled={disabled}
        onClick={() => setOpen(current => !current)}
      >
        <span className="min-w-0 truncate">{selectedOption?.label || options[0]?.label || '请选择'}</span>
        <ChevronDown className="h-3.5 w-3.5 shrink-0 text-[var(--color-text-muted)]" />
      </button>
      {open ? (
        <div className="absolute left-0 right-0 top-[calc(100%+4px)] z-50 rounded-lg border border-[var(--color-border-default)] bg-[var(--color-bg-surface)] p-2 shadow-lg">
          <div className="relative mb-2">
            <Search className="pointer-events-none absolute left-2.5 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-[var(--color-text-muted)]" />
            <Input
              ref={searchRef}
              className="h-8 w-full pl-8 pr-3 text-xs"
              value={keyword}
              onChange={event => setKeyword(event.target.value)}
              onKeyDown={event => {
                if (event.key === 'Escape') setOpen(false)
                if (event.key === 'Enter' && visibleOptions[0]) selectValue(visibleOptions[0].value)
              }}
              placeholder={searchPlaceholder}
              aria-label={searchPlaceholder}
            />
          </div>
          <div className="max-h-56 overflow-auto">
            {visibleOptions.length > 0 ? visibleOptions.map(option => {
              const selected = option.value === value
              return (
                <button
                  key={option.value || '__empty__'}
                  type="button"
                  className={['flex w-full items-center justify-between gap-2 rounded-md px-2.5 py-2 text-left text-xs hover:bg-[var(--color-bg-muted)]', selected ? 'bg-[var(--color-accent-muted)] text-[var(--color-accent)]' : 'text-[var(--color-text-secondary)]'].join(' ')}
                  onClick={() => selectValue(option.value)}
                >
                  <span className="min-w-0 truncate">{option.label}</span>
                  {selected ? <CheckCircle2 className="h-3.5 w-3.5 shrink-0" /> : null}
                </button>
              )
            }) : (
              <div className="px-2.5 py-3 text-xs text-[var(--color-text-muted)]">没有匹配的实例</div>
            )}
          </div>
        </div>
      ) : null}
    </div>
  )
}
