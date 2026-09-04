import type { ChangeEvent } from 'react'
import { BrowserSelect, type BrowserSelectOption } from '../../BrowserThemeControls'

/**
 * Theme-aware select used by RPA panels. The synthetic event keeps existing
 * field editors compatible while the rendered control is a custom combobox.
 */
export function RpaSelect({
  value,
  options,
  onChange,
  className,
  disabled,
  error,
  title,
  searchable = false,
  placeholder = '请选择',
  searchPlaceholder = '输入关键词搜索',
  emptyText = '暂无匹配选项',
  ariaLabel,
}: {
  value: string
  options: readonly BrowserSelectOption[]
  onChange: (event: ChangeEvent<HTMLSelectElement>) => void
  className?: string
  disabled?: boolean
  error?: boolean
  title?: string
  searchable?: boolean
  placeholder?: string
  searchPlaceholder?: string
  emptyText?: string
  ariaLabel?: string
}) {
  return (
    <BrowserSelect
      value={value}
      options={options}
      onChange={nextValue => onChange({ target: { value: nextValue } } as ChangeEvent<HTMLSelectElement>)}
      className={className}
      disabled={disabled}
      error={error}
      title={title}
      searchable={searchable}
      placeholder={placeholder}
      searchPlaceholder={searchPlaceholder}
      emptyText={emptyText}
      ariaLabel={ariaLabel}
    />
  )
}
