import { useEffect, useId, useLayoutEffect, useMemo, useRef, useState } from 'react'
import type { CSSProperties, MouseEvent as ReactMouseEvent, ReactNode } from 'react'
import { createPortal } from 'react-dom'
import { Check, ChevronDown, Minus, Search, X } from 'lucide-react'

export interface ProxySelectOption {
  value: string
  label: string
  title?: string
  keywords?: string
  disabled?: boolean
  meta?: string
  metaTone?: 'success' | 'warning' | 'error' | 'info' | 'muted'
}

interface ProxySelectProps {
  value: string
  options: readonly ProxySelectOption[]
  onChange: (value: string) => void
  placeholder?: string
  searchPlaceholder?: string
  emptyText?: string
  searchable?: boolean
  disabled?: boolean
  error?: boolean
  surface?: 'default' | 'muted'
  className?: string
  ariaLabel?: string
  title?: string
}

function optionMetaToneClass(tone: ProxySelectOption['metaTone']): string {
  switch (tone) {
    case 'success': return 'text-[var(--color-success)]'
    case 'warning': return 'text-[var(--color-warning)]'
    case 'error': return 'text-[var(--color-error)]'
    case 'info': return 'text-[var(--color-info)]'
    default: return 'text-[var(--color-text-muted)]'
  }
}

function ProxySelectOptionContent({ option, selected }: { option: ProxySelectOption; selected: boolean }) {
  return (
    <>
      <span className="min-w-0 flex-1 truncate">{option.label}</span>
      <span className="flex shrink-0 items-center justify-end gap-2">
        {option.meta && (
          <span className={`min-w-[7rem] text-right text-[11px] font-medium ${optionMetaToneClass(option.metaTone)}`}>
            {option.meta}
          </span>
        )}
        {selected && (
          <span className="inline-flex items-center gap-1 rounded-md bg-[var(--color-accent-muted)] px-1.5 py-0.5 text-[11px] font-medium text-[var(--color-accent)]">
            <Check className="h-3.5 w-3.5" aria-hidden="true" />
            已选
          </span>
        )}
      </span>
    </>
  )
}

function optionMatches(option: ProxySelectOption, query: string): boolean {
  const keyword = query.trim().toLocaleLowerCase()
  if (!keyword) return true
  return `${option.label} ${option.value} ${option.title || ''} ${option.keywords || ''}`.toLocaleLowerCase().includes(keyword)
}

function firstEnabledIndex(options: readonly ProxySelectOption[]): number {
  return options.findIndex(option => !option.disabled)
}

function nextEnabledIndex(options: readonly ProxySelectOption[], current: number, direction: 1 | -1): number {
  if (options.length === 0) return -1
  let index = current
  for (let step = 0; step < options.length; step += 1) {
    index = (index + direction + options.length) % options.length
    if (!options[index]?.disabled) return index
  }
  return -1
}

export function useAnchoredPopup<T extends HTMLElement>(open: boolean, anchorRef: { current: T | null }): CSSProperties | undefined {
  const [style, setStyle] = useState<CSSProperties>()

  useLayoutEffect(() => {
    if (!open) {
      setStyle(undefined)
      return
    }
    const updatePosition = () => {
      const anchor = anchorRef.current
      if (!anchor) return
      const rect = anchor.getBoundingClientRect()
      const gap = 4
      const availableBelow = window.innerHeight - rect.bottom - gap - 8
      const availableAbove = rect.top - gap - 8
      const openAbove = availableBelow < 160 && availableAbove > availableBelow
      const nextStyle: CSSProperties = {
        position: 'fixed',
        left: Math.max(8, rect.left),
        width: Math.min(rect.width, window.innerWidth - 16),
        maxHeight: Math.max(120, openAbove ? availableAbove : availableBelow),
        zIndex: 200,
      }
      if (openAbove) nextStyle.bottom = window.innerHeight - rect.top + gap
      else nextStyle.top = rect.bottom + gap
      setStyle(nextStyle)
    }

    updatePosition()
    window.addEventListener('resize', updatePosition)
    window.addEventListener('scroll', updatePosition, true)
    return () => {
      window.removeEventListener('resize', updatePosition)
      window.removeEventListener('scroll', updatePosition, true)
    }
  }, [anchorRef, open])

  return style
}

export function ProxySelect({
  value,
  options,
  onChange,
  placeholder = '请选择',
  searchPlaceholder = '输入关键词搜索',
  emptyText = '暂无匹配选项',
  searchable = false,
  disabled = false,
  error = false,
  surface = 'default',
  className = '',
  ariaLabel,
  title,
}: ProxySelectProps) {
  const rootRef = useRef<HTMLDivElement>(null)
  const popupRef = useRef<HTMLDivElement>(null)
  const inputRef = useRef<HTMLInputElement>(null)
  const listboxId = useId()
  const [open, setOpen] = useState(false)
  const [query, setQuery] = useState('')
  const [activeIndex, setActiveIndex] = useState(-1)
  const selectedOption = useMemo(() => options.find(option => option.value === value), [options, value])
  const visibleOptions = useMemo(
    () => searchable ? options.filter(option => optionMatches(option, query)) : [...options],
    [options, query, searchable],
  )
  const popupStyle = useAnchoredPopup(open && !disabled, rootRef)

  useEffect(() => {
    if (!open) return
    const selectedIndex = visibleOptions.findIndex(option => option.value === value && !option.disabled)
    setActiveIndex(selectedIndex >= 0 ? selectedIndex : firstEnabledIndex(visibleOptions))
    const handlePointerDown = (event: PointerEvent) => {
      const target = event.target as Node
      if (!rootRef.current?.contains(target) && !popupRef.current?.contains(target)) {
        setOpen(false)
        setQuery('')
      }
    }
    document.addEventListener('pointerdown', handlePointerDown)
    return () => document.removeEventListener('pointerdown', handlePointerDown)
  }, [open, value, visibleOptions])

  const openList = () => {
    if (disabled) return
    setOpen(true)
    if (searchable && !open) {
      setQuery('')
      requestAnimationFrame(() => inputRef.current?.focus())
    }
  }

  const closeList = () => {
    setOpen(false)
    setQuery('')
  }

  const selectOption = (option: ProxySelectOption) => {
    if (option.disabled) return
    onChange(option.value)
    closeList()
  }

  const handleKeyDown = (event: React.KeyboardEvent<HTMLElement>) => {
    if (disabled) return
    if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
      event.preventDefault()
      if (!open) {
        openList()
        return
      }
      setActiveIndex(current => nextEnabledIndex(visibleOptions, current, event.key === 'ArrowDown' ? 1 : -1))
      return
    }
    if (event.key === 'Enter' || event.key === ' ') {
      if (!open) {
        event.preventDefault()
        openList()
      } else if (event.key === 'Enter' && activeIndex >= 0) {
        event.preventDefault()
        selectOption(visibleOptions[activeIndex])
      }
      return
    }
    if (event.key === 'Escape') {
      event.preventDefault()
      closeList()
    }
    if (event.key === 'Tab') closeList()
  }

  const borderClass = error
    ? 'border-[var(--color-error)] focus-within:border-[var(--color-error)] focus-within:ring-[var(--color-error)]/20'
    : 'border-[var(--color-border-default)] focus-within:border-[var(--color-border-strong)] focus-within:ring-[var(--color-border-strong)]/20'
  const surfaceClass = surface === 'muted' ? 'bg-[var(--color-bg-secondary)]' : 'bg-[var(--color-bg-surface)]'

  return (
    <div ref={rootRef} className={`relative min-w-0 ${className}`}>
      <div
        className={`flex h-9 w-full items-center gap-2 rounded-lg border px-3 text-sm text-[var(--color-text-primary)] shadow-[var(--shadow-sm)] transition-colors focus-within:ring-2 ${surfaceClass} ${borderClass} ${disabled ? 'cursor-not-allowed opacity-50' : 'cursor-pointer hover:border-[var(--color-border-strong)]'}`}
        role="combobox"
        aria-expanded={open}
        aria-controls={listboxId}
        aria-haspopup="listbox"
        aria-label={ariaLabel || placeholder}
        aria-disabled={disabled}
        title={title}
        onClick={openList}
        onKeyDown={handleKeyDown}
      >
        {searchable && open && <Search className="h-4 w-4 shrink-0 text-[var(--color-text-muted)]" aria-hidden="true" />}
        {searchable ? (
          <>
            <input
              ref={inputRef}
              value={open ? query : (selectedOption?.label || (value ? value : ''))}
              onChange={event => { setQuery(event.target.value); setOpen(true) }}
              onFocus={openList}
              placeholder={open ? searchPlaceholder : placeholder}
              disabled={disabled}
              className="min-w-0 flex-1 appearance-none border-0 bg-transparent p-0 text-sm text-[var(--color-text-primary)] outline-none ring-0 placeholder:text-[var(--color-text-muted)] focus:outline-none focus:ring-0 focus-visible:!outline-none"
            />
            {!open && selectedOption?.meta && (
              <span className={`shrink-0 text-[11px] font-medium ${optionMetaToneClass(selectedOption.metaTone)}`}>{selectedOption.meta}</span>
            )}
          </>
        ) : (
          <button
            type="button"
            disabled={disabled}
            className="min-w-0 flex-1 truncate border-0 bg-transparent p-0 text-left text-sm text-[var(--color-text-primary)] outline-none focus-visible:!outline-none disabled:cursor-not-allowed"
            onClick={event => { event.stopPropagation(); open ? closeList() : openList() }}
          >
            <span className={selectedOption || value ? '' : 'text-[var(--color-text-muted)]'} title={selectedOption?.title || selectedOption?.label || value}>
              {selectedOption?.label || value || placeholder}
            </span>
          </button>
        )}
        <button
          type="button"
          tabIndex={-1}
          disabled={disabled}
          aria-label={open ? '收起选项' : '展开选项'}
          className="shrink-0 border-0 bg-transparent p-0 text-[var(--color-text-muted)] disabled:cursor-not-allowed"
          onClick={event => { event.stopPropagation(); open ? closeList() : openList() }}
        >
          <ChevronDown className={`h-4 w-4 transition-transform ${open ? 'rotate-180' : ''}`} />
        </button>
      </div>
      {open && !disabled && popupStyle && createPortal(
        <div ref={popupRef} style={popupStyle} className="overflow-x-hidden overflow-y-auto rounded-lg border border-[var(--color-border-strong)] bg-[var(--color-bg-elevated)] text-[var(--color-text-primary)] shadow-[var(--shadow-lg)]">
          <div id={listboxId} role="listbox" className="max-h-60 overflow-y-auto bg-[var(--color-bg-elevated)] p-1">
            {visibleOptions.map((option, index) => (
              <button
                key={`${option.value}:${index}`}
                type="button"
                role="option"
                aria-selected={option.value === value}
                disabled={option.disabled}
                title={option.title || option.label}
                className={`flex w-full items-center gap-3 rounded-md border-0 px-2.5 py-2 text-left text-sm transition-colors focus-visible:!outline-none focus-visible:ring-1 focus-visible:ring-inset focus-visible:ring-[var(--color-accent)] ${option.value === value ? 'bg-[var(--color-accent-muted)] text-[var(--color-text-primary)]' : index === activeIndex ? 'bg-[var(--color-bg-muted)] text-[var(--color-text-primary)]' : 'bg-transparent text-[var(--color-text-secondary)] hover:bg-[var(--color-bg-muted)] hover:text-[var(--color-text-primary)]'} disabled:cursor-not-allowed disabled:opacity-45`}
                onMouseEnter={() => { if (!option.disabled) setActiveIndex(index) }}
                onClick={() => selectOption(option)}
              >
                <ProxySelectOptionContent option={option} selected={option.value === value} />
              </button>
            ))}
            {visibleOptions.length === 0 && <p className="px-2.5 py-3 text-xs text-[var(--color-text-muted)]">{emptyText}</p>}
          </div>
        </div>,
        document.body,
      )}
    </div>
  )
}

interface ProxyEditableSelectProps {
  value: string
  options: readonly ProxySelectOption[]
  onChange: (value: string) => void
  placeholder?: string
  emptyText?: string
  disabled?: boolean
  className?: string
  ariaLabel?: string
}

export function ProxyEditableSelect({
  value,
  options,
  onChange,
  placeholder = '输入或选择',
  emptyText = '暂无匹配选项，可直接使用当前输入',
  disabled = false,
  className = '',
  ariaLabel,
}: ProxyEditableSelectProps) {
  const rootRef = useRef<HTMLDivElement>(null)
  const inputRef = useRef<HTMLInputElement>(null)
  const listboxId = useId()
  const [open, setOpen] = useState(false)
  const [activeIndex, setActiveIndex] = useState(-1)
  const normalizedValue = value.trim().toLocaleLowerCase()
  const exactMatch = options.some(option => option.value.toLocaleLowerCase() === normalizedValue || option.label.toLocaleLowerCase() === normalizedValue)
  const visibleOptions = useMemo(
    () => options.filter(option => optionMatches(option, exactMatch ? '' : value)),
    [exactMatch, options, value],
  )

  useEffect(() => {
    if (!open) return
    setActiveIndex(firstEnabledIndex(visibleOptions))
    const handlePointerDown = (event: PointerEvent) => {
      if (!rootRef.current?.contains(event.target as Node)) setOpen(false)
    }
    document.addEventListener('pointerdown', handlePointerDown)
    return () => document.removeEventListener('pointerdown', handlePointerDown)
  }, [open, visibleOptions])

  const chooseOption = (option: ProxySelectOption) => {
    if (option.disabled) return
    onChange(option.value)
    setOpen(false)
  }

  return (
    <div ref={rootRef} className={`relative min-w-0 ${className}`}>
      <div
        role="combobox"
        aria-expanded={open}
        aria-controls={listboxId}
        aria-haspopup="listbox"
        aria-label={ariaLabel || placeholder}
        aria-disabled={disabled}
        className={`flex h-9 w-full items-center gap-2 rounded-lg border border-[var(--color-border-default)] bg-[var(--color-bg-surface)] px-3 text-sm text-[var(--color-text-primary)] shadow-[var(--shadow-sm)] transition-colors focus-within:border-[var(--color-border-strong)] focus-within:ring-2 focus-within:ring-[var(--color-border-strong)]/20 ${disabled ? 'cursor-not-allowed opacity-50' : 'cursor-text hover:border-[var(--color-border-strong)]'}`}
        onClick={() => { if (!disabled) { setOpen(true); inputRef.current?.focus() } }}
      >
        <Search className="h-4 w-4 shrink-0 text-[var(--color-text-muted)]" aria-hidden="true" />
        <input
          ref={inputRef}
          value={value}
          onChange={event => { onChange(event.target.value); setOpen(true) }}
          onFocus={() => { if (!disabled) setOpen(true) }}
          onKeyDown={event => {
            if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
              event.preventDefault()
              setOpen(true)
              setActiveIndex(current => nextEnabledIndex(visibleOptions, current, event.key === 'ArrowDown' ? 1 : -1))
            } else if (event.key === 'Enter' && open && activeIndex >= 0) {
              event.preventDefault()
              chooseOption(visibleOptions[activeIndex])
            } else if (event.key === 'Escape') {
              setOpen(false)
            } else if (event.key === 'Tab') {
              setOpen(false)
            }
          }}
          placeholder={placeholder}
          disabled={disabled}
          className="min-w-0 flex-1 appearance-none border-0 bg-transparent p-0 text-sm text-[var(--color-text-primary)] outline-none ring-0 placeholder:text-[var(--color-text-muted)] focus:outline-none focus:ring-0 focus-visible:!outline-none disabled:cursor-not-allowed"
        />
        <button
          type="button"
          tabIndex={-1}
          disabled={disabled}
          aria-label={open ? '收起选项' : '展开选项'}
          className="shrink-0 border-0 bg-transparent p-0 text-[var(--color-text-muted)] disabled:cursor-not-allowed"
          onClick={event => { event.stopPropagation(); if (!disabled) { setOpen(current => !current); inputRef.current?.focus() } }}
        >
          <ChevronDown className={`h-4 w-4 transition-transform ${open ? 'rotate-180' : ''}`} />
        </button>
      </div>
      {open && !disabled && (
        <div className="absolute left-0 right-0 z-[70] mt-1 overflow-hidden rounded-lg border border-[var(--color-border-strong)] bg-[var(--color-bg-elevated)] text-[var(--color-text-primary)] shadow-[var(--shadow-lg)]">
          <div id={listboxId} role="listbox" className="max-h-60 overflow-y-auto bg-[var(--color-bg-elevated)] p-1">
            {visibleOptions.map((option, index) => (
              <button
                key={`${option.value}:${index}`}
                type="button"
                role="option"
                aria-selected={option.value === value}
                disabled={option.disabled}
                title={option.title || option.label}
                className={`flex w-full items-center justify-between gap-3 rounded-md border-0 px-2.5 py-2 text-left text-sm transition-colors focus-visible:!outline-none focus-visible:ring-1 focus-visible:ring-inset focus-visible:ring-[var(--color-accent)] ${index === activeIndex ? 'bg-[var(--color-bg-muted)] text-[var(--color-text-primary)]' : 'bg-transparent text-[var(--color-text-secondary)] hover:bg-[var(--color-bg-muted)] hover:text-[var(--color-text-primary)]'} disabled:cursor-not-allowed disabled:opacity-45`}
                onMouseEnter={() => { if (!option.disabled) setActiveIndex(index) }}
                onClick={() => chooseOption(option)}
              >
                <span className="min-w-0 truncate">{option.label}</span>
                {option.value === value && <Check className="h-4 w-4 shrink-0 text-[var(--color-accent)]" aria-hidden="true" />}
              </button>
            ))}
            {visibleOptions.length === 0 && <p className="px-2.5 py-3 text-xs text-[var(--color-text-muted)]">{emptyText}</p>}
          </div>
        </div>
      )}
    </div>
  )
}

interface ProxyMultiSelectProps {
  value: string[]
  options: readonly ProxySelectOption[]
  onChange: (value: string[]) => void
  placeholder?: string
  searchPlaceholder?: string
  emptyText?: string
  disabled?: boolean
  className?: string
  ariaLabel?: string
}

export function ProxyMultiSelect({
  value,
  options,
  onChange,
  placeholder = '请选择',
  searchPlaceholder = '输入名称、服务器或地区搜索',
  emptyText = '暂无匹配选项',
  disabled = false,
  className = '',
  ariaLabel,
}: ProxyMultiSelectProps) {
  const rootRef = useRef<HTMLDivElement>(null)
  const inputRef = useRef<HTMLInputElement>(null)
  const listboxId = useId()
  const [open, setOpen] = useState(false)
  const [query, setQuery] = useState('')
  const [activeIndex, setActiveIndex] = useState(-1)
  const selectedValues = useMemo(() => Array.from(new Set(value.filter(Boolean))), [value])
  const selectedKeys = useMemo(() => new Set(selectedValues), [selectedValues])
  const selectedOptions = useMemo(
    () => selectedValues.map(selected => ({
      value: selected,
      option: options.find(item => item.value === selected),
    })),
    [options, selectedValues],
  )
  const selectedSummary = useMemo(
    () => selectedOptions.map(({ value: selected, option }) => `${option?.label || selected}${option?.meta ? ` · ${option.meta}` : ''}`).join('、'),
    [selectedOptions],
  )
  const selectedSummaryClass = useMemo(() => {
    if (selectedOptions.some(({ option }) => !option || option.metaTone === 'error')) return 'border-[var(--color-error)]/50 bg-[var(--color-error)]/10'
    if (selectedOptions.some(({ option }) => option?.metaTone === 'warning')) return 'border-[var(--color-warning)]/50 bg-[var(--color-warning)]/10'
    if (selectedOptions.length > 0 && selectedOptions.every(({ option }) => option?.metaTone === 'success')) return 'border-[var(--color-success)]/50 bg-[var(--color-success-muted)]'
    return 'border-[var(--color-border-muted)] bg-[var(--color-bg-muted)]'
  }, [selectedOptions])
  const visibleOptions = useMemo(
    () => options.filter(option => optionMatches(option, query)),
    [options, query],
  )

  useEffect(() => {
    if (!open) return
    setActiveIndex(firstEnabledIndex(visibleOptions))
    const handlePointerDown = (event: PointerEvent) => {
      if (!rootRef.current?.contains(event.target as Node)) {
        setOpen(false)
        setQuery('')
      }
    }
    document.addEventListener('pointerdown', handlePointerDown)
    return () => document.removeEventListener('pointerdown', handlePointerDown)
  }, [open, visibleOptions])

  const toggleValue = (option: ProxySelectOption) => {
    if (option.disabled) return
    onChange(selectedKeys.has(option.value)
      ? selectedValues.filter(item => item !== option.value)
      : [...selectedValues, option.value])
    setQuery('')
    requestAnimationFrame(() => inputRef.current?.focus())
  }

  const removeValue = (target: string) => onChange(selectedValues.filter(item => item !== target))

  return (
    <div ref={rootRef} className={`relative min-w-0 ${className}`}>
      <div
        role="combobox"
        aria-expanded={open}
        aria-controls={listboxId}
        aria-haspopup="listbox"
        aria-label={ariaLabel || placeholder}
        aria-disabled={disabled}
        className={`min-h-9 w-full rounded-lg border border-[var(--color-border-default)] bg-[var(--color-bg-surface)] px-2 py-1.5 text-sm text-[var(--color-text-primary)] shadow-[var(--shadow-sm)] transition-colors focus-within:border-[var(--color-border-strong)] focus-within:ring-2 focus-within:ring-[var(--color-border-strong)]/20 ${disabled ? 'cursor-not-allowed opacity-50' : 'cursor-text hover:border-[var(--color-border-strong)]'}`}
        onClick={() => { if (!disabled) { setOpen(true); inputRef.current?.focus() } }}
      >
        <div className="flex min-h-6 flex-nowrap items-center gap-1 overflow-hidden">
          {selectedValues.length > 0 && (
            <span className={`inline-flex min-w-0 flex-1 items-center gap-1 rounded-md border px-2 py-0.5 text-xs text-[var(--color-text-primary)] ${selectedSummaryClass}`} title={selectedSummary}>
              <span className="min-w-0 flex-1 truncate">{selectedSummary}</span>
              {selectedValues.length > 1 && <span className="shrink-0 text-[10px] text-[var(--color-text-muted)]">{selectedValues.length} 项</span>}
              {!disabled && (
                <button
                  type="button"
                  aria-label={`清空 ${selectedValues.length} 个已选项`}
                  className="shrink-0 rounded-sm border-0 bg-transparent p-0.5 text-[var(--color-text-muted)] hover:bg-[var(--color-bg-surface)] hover:text-[var(--color-error)] focus-visible:!outline-none focus-visible:ring-1 focus-visible:ring-[var(--color-accent)]"
                  onClick={event => { event.stopPropagation(); onChange([]) }}
                >
                  <X className="h-3 w-3" />
                </button>
              )}
            </span>
          )}
          <Search className="h-3.5 w-3.5 shrink-0 text-[var(--color-text-muted)]" aria-hidden="true" />
          <input
            ref={inputRef}
            value={query}
            onChange={event => { setQuery(event.target.value); setOpen(true) }}
            onFocus={() => { if (!disabled) setOpen(true) }}
            onKeyDown={event => {
              if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
                event.preventDefault()
                setOpen(true)
                setActiveIndex(current => nextEnabledIndex(visibleOptions, current, event.key === 'ArrowDown' ? 1 : -1))
              } else if (event.key === 'Enter' && activeIndex >= 0) {
                event.preventDefault()
                toggleValue(visibleOptions[activeIndex])
              } else if (event.key === 'Backspace' && !query && selectedValues.length > 0) {
                removeValue(selectedValues[selectedValues.length - 1])
              } else if (event.key === 'Escape') {
                setOpen(false)
                setQuery('')
              } else if (event.key === 'Tab') {
                setOpen(false)
              }
            }}
            placeholder={selectedValues.length === 0 ? placeholder : open ? searchPlaceholder : ''}
            disabled={disabled}
            className={`${selectedValues.length === 0 ? 'min-w-[140px] flex-1' : open ? 'min-w-20 max-w-28 flex-1' : 'w-1 flex-none'} appearance-none border-0 bg-transparent px-1 py-0.5 text-sm leading-6 text-[var(--color-text-primary)] outline-none ring-0 placeholder:text-[var(--color-text-muted)] focus:outline-none focus:ring-0 focus-visible:!outline-none disabled:cursor-not-allowed`}
          />
          <button
            type="button"
            tabIndex={-1}
            disabled={disabled}
            aria-label={open ? '收起选项' : '展开选项'}
            className="shrink-0 border-0 bg-transparent p-0 text-[var(--color-text-muted)] disabled:cursor-not-allowed"
            onClick={event => { event.stopPropagation(); if (!disabled) { setOpen(current => !current); inputRef.current?.focus() } }}
          >
            <ChevronDown className={`h-4 w-4 transition-transform ${open ? 'rotate-180' : ''}`} />
          </button>
        </div>
      </div>
      {open && !disabled && (
        <div className="absolute left-0 right-0 z-[70] mt-1 overflow-hidden rounded-lg border border-[var(--color-border-strong)] bg-[var(--color-bg-elevated)] text-[var(--color-text-primary)] shadow-[var(--shadow-lg)]">
          <div id={listboxId} role="listbox" aria-multiselectable="true" className="max-h-60 overflow-y-auto bg-[var(--color-bg-elevated)] p-1">
            {visibleOptions.map((option, index) => {
              const selected = selectedKeys.has(option.value)
              return (
                <button
                  key={`${option.value}:${index}`}
                  type="button"
                  role="option"
                  aria-selected={selected}
                  disabled={option.disabled}
                  title={option.title || option.label}
                  className={`flex w-full items-center gap-3 rounded-md border-0 px-2.5 py-2 text-left text-sm transition-colors focus-visible:!outline-none focus-visible:ring-1 focus-visible:ring-inset focus-visible:ring-[var(--color-accent)] ${selected ? 'bg-[var(--color-accent-muted)] text-[var(--color-text-primary)]' : index === activeIndex ? 'bg-[var(--color-bg-muted)] text-[var(--color-text-primary)]' : 'bg-transparent text-[var(--color-text-secondary)] hover:bg-[var(--color-bg-muted)] hover:text-[var(--color-text-primary)]'} disabled:cursor-not-allowed disabled:opacity-45`}
                  onMouseEnter={() => { if (!option.disabled) setActiveIndex(index) }}
                  onClick={() => toggleValue(option)}
                >
                  <ProxySelectOptionContent option={option} selected={selected} />
                </button>
              )
            })}
            {visibleOptions.length === 0 && <p className="px-2.5 py-3 text-xs text-[var(--color-text-muted)]">{emptyText}</p>}
          </div>
        </div>
      )}
    </div>
  )
}

interface ProxyCheckboxProps {
  checked: boolean
  onChange: (checked: boolean) => void
  indeterminate?: boolean
  disabled?: boolean
  ariaLabel: string
  title?: string
  className?: string
  stopPropagation?: boolean
  label?: ReactNode
}

export function ProxyCheckbox({
  checked,
  onChange,
  indeterminate = false,
  disabled = false,
  ariaLabel,
  title,
  className = '',
  stopPropagation = false,
  label,
}: ProxyCheckboxProps) {
  const inputRef = useRef<HTMLInputElement>(null)

  const handleLabelClick = (event: ReactMouseEvent<HTMLLabelElement>) => {
    if (!stopPropagation) return
    event.stopPropagation()

    // 表格中的隐藏 input 会在鼠标点击后被浏览器自动滚动到可视区域。
    // 当它位于最后一行且选择工具栏随状态更新时，WebView2 可能把外层页面
    // 一并滚到表格下方。由主题控件接管指针点击，并使用 preventScroll 聚焦，
    // 同时保留 Tab / Space 操作 input 的原生键盘语义。
    if (event.target === inputRef.current) return
    event.preventDefault()
    if (disabled) return
    inputRef.current?.focus({ preventScroll: true })
    onChange(indeterminate ? true : !checked)
  }

  return (
    <label
      className={`inline-flex shrink-0 items-center align-middle ${disabled ? 'cursor-not-allowed opacity-35' : 'cursor-pointer'} ${className}`}
      title={title}
      onClick={handleLabelClick}
    >
      <input
        ref={inputRef}
        type="checkbox"
        className="peer sr-only"
        checked={checked}
        disabled={disabled}
        aria-label={ariaLabel}
        aria-checked={indeterminate ? 'mixed' : checked}
        onChange={event => onChange(event.target.checked)}
      />
      <span className={`flex h-4 w-4 items-center justify-center rounded border transition-colors peer-focus-visible:ring-2 peer-focus-visible:ring-[var(--color-accent)]/35 peer-focus-visible:ring-offset-1 peer-focus-visible:ring-offset-[var(--color-bg-surface)] ${checked || indeterminate ? 'border-[var(--color-accent)] bg-[var(--color-accent)] text-[var(--color-accent-foreground)]' : 'border-[var(--color-border-strong)] bg-[var(--color-bg-surface)] text-transparent hover:border-[var(--color-accent)]'}`} aria-hidden="true">
        {indeterminate ? <Minus className="h-3 w-3" strokeWidth={2.5} /> : <Check className="h-3 w-3" strokeWidth={2.5} />}
      </span>
      {label && <span>{label}</span>}
    </label>
  )
}

interface BrowserRadioProps {
  checked: boolean
  onChange: () => void
  name: string
  disabled?: boolean
  ariaLabel: string
  title?: string
  className?: string
  label?: ReactNode
}

export function BrowserRadio({
  checked,
  onChange,
  name,
  disabled = false,
  ariaLabel,
  title,
  className = '',
  label,
}: BrowserRadioProps) {
  return (
    <label className={`inline-flex shrink-0 items-center gap-2 align-middle ${disabled ? 'cursor-not-allowed opacity-35' : 'cursor-pointer'} ${className}`} title={title}>
      <input
        type="radio"
        name={name}
        className="peer sr-only"
        checked={checked}
        disabled={disabled}
        aria-label={ariaLabel}
        onChange={onChange}
      />
      <span className={`flex h-4 w-4 items-center justify-center rounded-full border bg-[var(--color-bg-surface)] transition-colors peer-focus-visible:ring-2 peer-focus-visible:ring-[var(--color-accent)]/35 peer-focus-visible:ring-offset-1 peer-focus-visible:ring-offset-[var(--color-bg-surface)] ${checked ? 'border-[var(--color-accent)]' : 'border-[var(--color-border-strong)] hover:border-[var(--color-accent)]'}`} aria-hidden="true">
        <span className={`h-2 w-2 rounded-full bg-[var(--color-accent)] transition-transform ${checked ? 'scale-100' : 'scale-0'}`} />
      </span>
      {label && <span>{label}</span>}
    </label>
  )
}

interface BrowserColorPickerProps {
  value: string
  onChange: (value: string) => void
  ariaLabel: string
  disabled?: boolean
  className?: string
}

export function BrowserColorPicker({ value, onChange, ariaLabel, disabled = false, className = '' }: BrowserColorPickerProps) {
  return (
    <label className={`relative inline-flex h-9 w-12 shrink-0 overflow-hidden rounded-lg border border-[var(--color-border-default)] bg-[var(--color-bg-surface)] p-1 shadow-[var(--shadow-sm)] transition-colors focus-within:border-[var(--color-border-strong)] focus-within:ring-2 focus-within:ring-[var(--color-border-strong)]/20 ${disabled ? 'cursor-not-allowed opacity-50' : 'cursor-pointer hover:border-[var(--color-border-strong)]'} ${className}`}>
      <input
        type="color"
        value={value}
        onChange={event => onChange(event.target.value)}
        disabled={disabled}
        aria-label={ariaLabel}
        className="absolute inset-0 h-full w-full cursor-pointer opacity-0 disabled:cursor-not-allowed"
      />
      <span className="h-full w-full rounded border border-black/10" style={{ backgroundColor: value }} aria-hidden="true" />
    </label>
  )
}

export {
  ProxyCheckbox as BrowserCheckbox,
  ProxyEditableSelect as BrowserEditableSelect,
  ProxyMultiSelect as BrowserMultiSelect,
  ProxySelect as BrowserSelect,
}
export type { ProxySelectOption as BrowserSelectOption }
