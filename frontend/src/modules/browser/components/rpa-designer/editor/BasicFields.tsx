import type { KeyboardEvent as ReactKeyboardEvent } from 'react'
import { Keyboard, Plus, Trash2 } from 'lucide-react'
import { Button, Input, Textarea } from '../../../../../shared/components'
import { configArray, configToText } from '../model/configValue'
import { displayText } from './display'

export function StringListField({
  value,
  placeholder,
  addLabel = '添加',
  onChange,
}: {
  value: unknown
  placeholder?: string
  addLabel?: string
  onChange: (value: string[]) => void
}) {
  const items = configArray<string>(value)

  function updateItem(index: number, nextValue: string) {
    onChange(items.map((item, itemIndex) => itemIndex === index ? nextValue : item))
  }

  function deleteItem(index: number) {
    onChange(items.filter((_, itemIndex) => itemIndex !== index))
  }

  return (
    <div className="space-y-2">
      {items.length === 0 ? (
        <div className="rounded-lg border border-dashed border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] px-3 py-4 text-center text-xs text-[var(--color-text-muted)]">
          暂无条目
        </div>
      ) : items.map((item, index) => (
        <div key={`${item}-${index}`} className="grid items-center gap-2 md:grid-cols-[minmax(0,1fr)_72px]">
          <Input value={item} placeholder={placeholder ? displayText(placeholder) : undefined} onChange={event => updateItem(index, event.target.value)} />
          <Button size="sm" variant="ghost" className="h-9 text-[var(--color-error)] hover:text-[var(--color-error)]" onClick={() => deleteItem(index)}>
            <Trash2 className="h-3.5 w-3.5" />
            删除
          </Button>
        </div>
      ))}
      <Button size="sm" variant="secondary" onClick={() => onChange([...items, ''])}>
        <Plus className="h-3.5 w-3.5" />
        {addLabel}
      </Button>
    </div>
  )
}

export function FileListField({
  value,
  placeholder,
  addLabel = '添加文件',
  onChange,
}: {
  value: unknown
  placeholder?: string
  addLabel?: string
  onChange: (value: string[]) => void
}) {
  const items = configArray<string>(value)

  function updateItem(index: number, nextValue: string) {
    onChange(items.map((item, itemIndex) => itemIndex === index ? nextValue : item))
  }

  function deleteItem(index: number) {
    onChange(items.filter((_, itemIndex) => itemIndex !== index))
  }

  return (
    <div className="space-y-2">
      <div className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] px-3 py-2 text-xs leading-5 text-[var(--color-text-muted)]">
        上传文件节点当前由 CDP 设置本地文件路径；请输入实例所在机器可访问的绝对路径。插入数据节点的文件导入请使用下方专用数据列表。
      </div>
      {items.length === 0 ? (
        <div className="rounded-lg border border-dashed border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] px-3 py-4 text-center text-xs text-[var(--color-text-muted)]">
          暂无文件路径
        </div>
      ) : items.map((item, index) => (
        <div key={`${item}-${index}`} className="grid items-center gap-2 md:grid-cols-[minmax(0,1fr)_72px]">
          <Input value={item} placeholder={placeholder ? displayText(placeholder) : 'C:\\\\path\\\\file.txt'} onChange={event => updateItem(index, event.target.value)} />
          <Button size="sm" variant="ghost" className="h-9 text-[var(--color-error)] hover:text-[var(--color-error)]" onClick={() => deleteItem(index)}>
            <Trash2 className="h-3.5 w-3.5" />
            删除
          </Button>
        </div>
      ))}
      <Button size="sm" variant="secondary" onClick={() => onChange([...items, ''])}>
        <Plus className="h-3.5 w-3.5" />
        {addLabel}
      </Button>
    </div>
  )
}

export function KeyRecorderField({
  value,
  multiline,
  rows,
  placeholder,
  onChange,
}: {
  value: unknown
  multiline?: boolean
  rows: number
  placeholder?: string
  onChange: (value: string) => void
}) {
  const text = configToText(value)

  function recordKey(event: ReactKeyboardEvent<HTMLInputElement | HTMLTextAreaElement>) {
    const combo = keyComboFromKeyboardEvent(event)
    if (!combo) return
    event.preventDefault()
    event.stopPropagation()
    if (multiline) {
      const next = text.trim() ? `${text.replace(/\s+$/g, '')}\n${combo}` : combo
      onChange(next)
      return
    }
    onChange(combo)
  }

  return (
    <div className="space-y-2">
      {multiline ? (
        <Textarea
          value={text}
          rows={rows}
          placeholder={placeholder ? displayText(placeholder) : '点击后按键录制，多组按键按行保存'}
          onKeyDown={recordKey}
          onChange={event => onChange(event.target.value)}
        />
      ) : (
        <Input
          value={text}
          placeholder={placeholder ? displayText(placeholder) : '点击后按键录制'}
          onKeyDown={recordKey}
          onChange={event => onChange(event.target.value)}
        />
      )}
      <div className="flex flex-wrap items-center gap-2 text-xs text-[var(--color-text-muted)]">
        <Keyboard className="h-3.5 w-3.5" />
        <span>聚焦输入框后按下组合键会自动记录；也可以手动输入 Enter、Esc、Ctrl+K。</span>
        {text ? (
          <button type="button" className="text-[var(--color-accent)] hover:underline" onClick={() => onChange('')}>
            清空
          </button>
        ) : null}
      </div>
    </div>
  )
}

function keyComboFromKeyboardEvent(event: ReactKeyboardEvent<HTMLInputElement | HTMLTextAreaElement>): string {
  const key = keyNameFromKeyboardEvent(event)
  if (!key || ['Control', 'Alt', 'Shift', 'Meta'].includes(key)) return ''
  const parts: string[] = []
  if (event.ctrlKey) parts.push('Ctrl')
  if (event.metaKey) parts.push('Meta')
  if (event.altKey) parts.push('Alt')
  if (event.shiftKey) parts.push('Shift')
  parts.push(key)
  return parts.join('+')
}

function keyNameFromKeyboardEvent(event: ReactKeyboardEvent<HTMLInputElement | HTMLTextAreaElement>): string {
  const raw = event.key || event.code || ''
  if (!raw) return ''
  const aliases: Record<string, string> = {
    Escape: 'Esc',
    ' ': 'Space',
    ArrowUp: 'Up',
    ArrowDown: 'Down',
    ArrowLeft: 'Left',
    ArrowRight: 'Right',
  }
  if (aliases[raw]) return aliases[raw]
  if (raw.length === 1) return raw.toUpperCase()
  return raw.replace(/^Key/, '').replace(/^Digit/, '')
}
