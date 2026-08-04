import { useEffect, useId, useMemo, useRef, useState } from 'react'
import type { ReactNode } from 'react'
import { Check, ChevronDown, Minus, Search, X } from 'lucide-react'

export interface ProxySelectOption {
  value: string
  label: string
  title?: string
  keywords?: string
  disabled?: boolean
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
  className?: string
  ariaLabel?: string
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
  className = '',
  ariaLabel,
}: ProxySelectProps) {
  const rootRef = useRef<HTMLDivElement>(null)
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

  useEffect(() => {
    if (!open) return
    const selectedIndex = visibleOptions.findIndex(option => option.value === value && !option.disabled)
    setActiveIndex(selectedIndex >= 0 ? selectedIndex : firstEnabledIndex(visibleOptions))
    const handlePointerDown = (event: PointerEvent) => {
      if (!rootRef.current?.contains(event.target as Node)) {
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

  return (
    <div ref={rootRef} className={`relative min-w-0 ${className}`}>
      <div
        className={`flex h-9 w-full items-center gap-2 rounded-lg border bg-[var(--color-bg-surface)] px-3 text-sm text-[var(--color-text-primary)] shadow-[var(--shadow-sm)] transition-colors focus-within:ring-2 ${borderClass} ${disabled ? 'cursor-not-allowed opacity-50' : 'cursor-pointer hover:border-[var(--color-border-strong)]'}`}
        role="combobox"
        aria-expanded={open}
        aria-controls={listboxId}
        aria-haspopup="listbox"
        aria-label={ariaLabel || placeholder}
        aria-disabled={disabled}
        onClick={openList}
        onKeyDown={handleKeyDown}
      >
        {searchable && open && <Search className="h-4 w-4 shrink-0 text-[var(--color-text-muted)]" aria-hidden="true" />}
        {searchable ? (
          <input
            ref={inputRef}
            value={open ? query : (selectedOption?.label || (value ? value : ''))}
            onChange={event => { setQuery(event.target.value); setOpen(true) }}
            onFocus={openList}
            placeholder={open ? searchPlaceholder : placeholder}
            disabled={disabled}
            className="min-w-0 flex-1 appearance-none border-0 bg-transparent p-0 text-sm text-[var(--color-text-primary)] outline-none ring-0 placeholder:text-[var(--color-text-muted)] focus:outline-none focus:ring-0"
          />
        ) : (
          <button
            type="button"
            disabled={disabled}
            className="min-w-0 flex-1 truncate border-0 bg-transparent p-0 text-left text-sm text-[var(--color-text-primary)] outline-none disabled:cursor-not-allowed"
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
                className={`flex w-full items-center justify-between gap-3 rounded-md border-0 px-2.5 py-2 text-left text-sm transition-colors focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-inset focus-visible:ring-[var(--color-accent)] ${index === activeIndex ? 'bg-[var(--color-bg-muted)] text-[var(--color-text-primary)]' : 'bg-transparent text-[var(--color-text-secondary)] hover:bg-[var(--color-bg-muted)] hover:text-[var(--color-text-primary)]'} disabled:cursor-not-allowed disabled:opacity-45`}
                onMouseEnter={() => { if (!option.disabled) setActiveIndex(index) }}
                onClick={() => selectOption(option)}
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
          className="min-w-0 flex-1 appearance-none border-0 bg-transparent p-0 text-sm text-[var(--color-text-primary)] outline-none ring-0 placeholder:text-[var(--color-text-muted)] focus:outline-none focus:ring-0 disabled:cursor-not-allowed"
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
                className={`flex w-full items-center justify-between gap-3 rounded-md border-0 px-2.5 py-2 text-left text-sm transition-colors focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-inset focus-visible:ring-[var(--color-accent)] ${index === activeIndex ? 'bg-[var(--color-bg-muted)] text-[var(--color-text-primary)]' : 'bg-transparent text-[var(--color-text-secondary)] hover:bg-[var(--color-bg-muted)] hover:text-[var(--color-text-primary)]'} disabled:cursor-not-allowed disabled:opacity-45`}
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
  const visibleOptions = useMemo(
    () => options.filter(option => !selectedKeys.has(option.value) && optionMatches(option, query)),
    [options, query, selectedKeys],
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

  const addValue = (option: ProxySelectOption) => {
    if (option.disabled || selectedKeys.has(option.value)) return
    onChange([...selectedValues, option.value])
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
        <div className="flex min-h-6 flex-wrap items-center gap-1">
          {selectedValues.map(selected => {
            const option = options.find(item => item.value === selected)
            return (
              <span key={selected} className="inline-flex max-w-full items-center gap-1 rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-muted)] px-2 py-0.5 text-xs text-[var(--color-text-primary)]" title={option?.title || option?.label || selected}>
                <span className="max-w-52 truncate">{option?.label || selected}</span>
                {!disabled && (
                  <button
                    type="button"
                    aria-label={`移除 ${option?.label || selected}`}
                    className="shrink-0 rounded-sm border-0 bg-transparent p-0.5 text-[var(--color-text-muted)] hover:bg-[var(--color-bg-surface)] hover:text-[var(--color-error)] focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-[var(--color-accent)]"
                    onClick={event => { event.stopPropagation(); removeValue(selected) }}
                  >
                    <X className="h-3 w-3" />
                  </button>
                )}
              </span>
            )
          })}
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
                addValue(visibleOptions[activeIndex])
              } else if (event.key === 'Backspace' && !query && selectedValues.length > 0) {
                removeValue(selectedValues[selectedValues.length - 1])
              } else if (event.key === 'Escape') {
                setOpen(false)
                setQuery('')
              } else if (event.key === 'Tab') {
                setOpen(false)
              }
            }}
            placeholder={selectedValues.length === 0 ? placeholder : searchPlaceholder}
            disabled={disabled}
            className="min-w-[140px] flex-1 appearance-none border-0 bg-transparent px-1 py-0.5 text-sm leading-6 text-[var(--color-text-primary)] outline-none ring-0 placeholder:text-[var(--color-text-muted)] focus:outline-none focus:ring-0 disabled:cursor-not-allowed"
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
            {visibleOptions.map((option, index) => (
              <button
                key={`${option.value}:${index}`}
                type="button"
                role="option"
                aria-selected={false}
                disabled={option.disabled}
                title={option.title || option.label}
                className={`flex w-full items-center justify-between gap-3 rounded-md border-0 px-2.5 py-2 text-left text-sm transition-colors focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-inset focus-visible:ring-[var(--color-accent)] ${index === activeIndex ? 'bg-[var(--color-bg-muted)] text-[var(--color-text-primary)]' : 'bg-transparent text-[var(--color-text-secondary)] hover:bg-[var(--color-bg-muted)] hover:text-[var(--color-text-primary)]'} disabled:cursor-not-allowed disabled:opacity-45`}
                onMouseEnter={() => { if (!option.disabled) setActiveIndex(index) }}
                onClick={() => addValue(option)}
              >
                <span className="min-w-0 truncate">{option.label}</span>
                <Check className="h-4 w-4 shrink-0 text-[var(--color-accent)]" aria-hidden="true" />
              </button>
            ))}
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
  return (
    <label
      className={`inline-flex shrink-0 items-center justify-center align-middle ${disabled ? 'cursor-not-allowed opacity-35' : 'cursor-pointer'} ${className}`}
      title={title}
      onClick={event => { if (stopPropagation) event.stopPropagation() }}
    >
      <input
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
