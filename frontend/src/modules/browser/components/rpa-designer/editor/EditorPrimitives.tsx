import { Input } from '../../../../../shared/components'
import { configToText } from '../model/configValue'
import { displayText } from './display'
import { uniqueTextValues } from './fieldModel'
import type { ConfigFieldOption } from './types'

export function ReferenceInputField({
  value,
  options,
  placeholder,
  emptyText,
  onChange,
}: {
  value: unknown
  options: string[]
  placeholder?: string
  emptyText: string
  onChange: (value: string) => void
}) {
  const text = configToText(value)
  const visibleOptions = uniqueTextValues(options).slice(0, 12)
  return (
    <div className="space-y-2">
      <Input
        value={text}
        placeholder={placeholder ? displayText(placeholder) : undefined}
        onChange={event => onChange(event.target.value)}
      />
      <div className="flex max-h-20 flex-wrap gap-1 overflow-auto">
        {visibleOptions.length > 0 ? visibleOptions.map(option => (
          <button
            key={option}
            type="button"
            className={[
              'rounded-md border px-2 py-1 font-mono text-[11px] transition-colors',
              option === text
                ? 'border-[var(--color-accent)] bg-[var(--color-accent-muted)] text-[var(--color-accent)]'
                : 'border-[var(--color-border-muted)] text-[var(--color-text-secondary)] hover:bg-[var(--color-bg-muted)]',
            ].join(' ')}
            onClick={() => onChange(option)}
          >
            {option}
          </button>
        )) : (
          <span className="text-xs text-[var(--color-text-muted)]">{emptyText}</span>
        )}
      </div>
    </div>
  )
}

export function TemplateTokenChips({
  tokens,
  onInsert,
}: {
  tokens: ConfigFieldOption[]
  onInsert: (token: string) => void
}) {
  if (tokens.length === 0) return null
  return (
    <div className="flex max-h-20 flex-wrap items-center gap-1 overflow-auto rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] px-2 py-1.5">
      <span className="mr-1 text-[11px] text-[var(--color-text-muted)]">运行模板（点击插入 / 拖动到输入值）</span>
      {tokens.slice(0, 14).map(token => (
        <button
          key={token.value}
          type="button"
          draggable
          className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] px-2 py-1 font-mono text-[11px] text-[var(--color-text-secondary)] transition-colors hover:border-[var(--color-accent)] hover:text-[var(--color-accent)]"
          title={token.label}
          onDragStart={event => event.dataTransfer.setData('text/plain', token.value)}
          onClick={() => onInsert(token.value)}
        >
          {token.value}
        </button>
      ))}
    </div>
  )
}
