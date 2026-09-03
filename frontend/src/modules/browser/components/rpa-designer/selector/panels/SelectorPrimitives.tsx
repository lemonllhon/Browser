import { type ReactNode, useEffect, useRef, useState } from 'react'
import { CheckCircle2, ChevronDown, Copy, Eye, MousePointer2 } from 'lucide-react'
import { Badge, Button, Input } from '../../../../../../shared/components'
import type {
  ProtoRpaElementSelectorPathSegment,
  ProtoRpaElementSelectorResult,
} from '../../../../../../shared/backend/client'
import { selectorCandidateKind } from '../../editor/fieldModel'
import { configToBool, numberFromUnknown, stringFromUnknown } from '../../model/configValue'
import {
  normalizeSelectorElementValues,
  selectorElementValueFallbackLabel,
} from '../attributeModel'
import { selectorScrollTargetLabel } from '../elementModel'
import type {
  SelectorAttributeValueOption,
  SelectorScrollTargetMode,
  SelectorValueKind,
} from '../types'
import {
  selectorActionKeyText,
  selectorKindText,
  selectorPathSegmentSummary,
  selectorRectSummary,
  selectorStabilityBadgeVariant,
  selectorStabilityFromScore,
  selectorStabilityText,
} from '../viewModel'

function SelectorStatusItem({ label, value, badge }: { label: string; value: string; badge: ReactNode }) {
  return (
    <div className="rounded-lg border border-[var(--color-border-muted)] px-4 py-3">
      <div className="flex items-center justify-between gap-2">
        <span className="text-xs text-[var(--color-text-muted)]">{label}</span>
        {badge}
      </div>
      <div className="mt-2 truncate text-sm font-medium text-[var(--color-text-primary)]" title={value}>{value}</div>
    </div>
  )
}

function SelectorInfoTile({ label, value }: { label: string; value: string }) {
  return (
    <div className="min-w-0 rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] px-2 py-1.5">
      <div className="text-[11px] text-[var(--color-text-muted)]">{label}</div>
      <div className="mt-0.5 truncate font-medium text-[var(--color-text-secondary)]" title={value}>{value}</div>
    </div>
  )
}

function SelectorScrollCandidateCard({
  title,
  mode,
  active,
  info,
  onSelect,
}: {
  title: string
  mode: SelectorScrollTargetMode
  active: boolean
  info: Record<string, unknown>
  onSelect: (mode: SelectorScrollTargetMode) => void
}) {
  const canScroll = configToBool(info.canScroll)
  const selector = stringFromUnknown(info.selector)
  const size = `${numberFromUnknown(info.clientWidth, 0)}x${numberFromUnknown(info.clientHeight, 0)} / ${numberFromUnknown(info.scrollWidth, 0)}x${numberFromUnknown(info.scrollHeight, 0)}`
  return (
    <button
      type="button"
      className={`min-w-0 rounded-lg border px-3 py-2 text-left transition ${active ? 'border-[var(--color-accent)] bg-[var(--color-accent-muted)]' : 'border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] hover:border-[var(--color-border-default)]'}`}
      onClick={() => onSelect(mode)}
    >
      <div className="flex items-center justify-between gap-2">
        <span className="truncate text-xs font-semibold text-[var(--color-text-primary)]">{title}</span>
        <Badge variant={canScroll ? 'success' : 'default'}>{canScroll ? '可滚动' : '不可滚'}</Badge>
      </div>
      <div className="mt-1 truncate text-[11px] text-[var(--color-text-muted)]" title={selector || title}>{selector || selectorScrollTargetLabel(mode)}</div>
      <div className="mt-1 text-[11px] text-[var(--color-text-muted)]">{size}</div>
    </button>
  )
}

function SelectorAttributeValuePicker({
  options,
  values,
  onChange,
}: {
  options: SelectorAttributeValueOption[]
  values: string[]
  onChange: (values: string[]) => void
}) {
  const [open, setOpen] = useState(false)
  const [keyword, setKeyword] = useState('')
  const rootRef = useRef<HTMLDivElement | null>(null)
  const normalizedValues = normalizeSelectorElementValues(values)
  const selected = new Set(normalizedValues)
  const selectedLabels = normalizedValues
    .map(value => options.find(option => option.value === value)?.label || selectorElementValueFallbackLabel(value))
  const summary = selectedLabels.length > 0 ? selectedLabels.join('、') : '选择属性内容'
  const filteredOptions = options.filter(option => {
    const text = `${option.label} ${option.preview} ${option.value}`.toLowerCase()
    return !keyword.trim() || text.includes(keyword.trim().toLowerCase())
  })

  useEffect(() => {
    if (!open) return
    function handlePointerDown(event: MouseEvent) {
      const target = event.target
      if (target instanceof Node && rootRef.current && !rootRef.current.contains(target)) setOpen(false)
    }
    function handleKeyDown(event: KeyboardEvent) {
      if (event.key === 'Escape') setOpen(false)
    }
    document.addEventListener('mousedown', handlePointerDown)
    document.addEventListener('keydown', handleKeyDown)
    return () => {
      document.removeEventListener('mousedown', handlePointerDown)
      document.removeEventListener('keydown', handleKeyDown)
    }
  }, [open])

  function toggleValue(value: string) {
    const next = selected.has(value)
      ? normalizedValues.filter(item => item !== value)
      : [...normalizedValues, value]
    onChange(next)
  }

  return (
    <div ref={rootRef} className="relative">
      <button
        type="button"
        className="flex h-9 w-full min-w-0 items-center justify-between gap-2 rounded-md border border-[var(--color-border-default)] bg-[var(--color-bg-surface)] px-3 text-left text-sm text-[var(--color-text-primary)] shadow-sm hover:border-[var(--color-accent)]"
        onClick={() => setOpen(current => !current)}
      >
        <span className="min-w-0 truncate">{summary}</span>
        <ChevronDown className="h-4 w-4 shrink-0 text-[var(--color-text-muted)]" />
      </button>
      {open ? (
        <div className="absolute left-0 right-0 top-10 z-50 max-h-80 overflow-auto rounded-md border border-[var(--color-border-default)] bg-[var(--color-bg-surface)] p-1 shadow-xl">
          <div className="sticky top-0 z-10 border-b border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-1">
            <Input
              value={keyword}
              onChange={event => setKeyword(event.target.value)}
              placeholder="搜索属性或下级标签：a、nobr a、href"
            />
            <div className="mt-1 px-1 text-[11px] text-[var(--color-text-muted)]">下级标签候选来自当前拾取元素内部，支持任意深度。</div>
          </div>
          {filteredOptions.length === 0 ? (
            <div className="px-2 py-3 text-xs text-[var(--color-text-muted)]">没有匹配的属性内容</div>
          ) : null}
          {filteredOptions.map(option => {
            const checked = selected.has(option.value)
            return (
              <button
                key={option.value}
                type="button"
                className={[
                  'flex w-full items-start gap-2 rounded px-2 py-2 text-left text-xs hover:bg-[var(--color-bg-muted)]',
                  checked ? 'bg-[var(--color-accent-muted)] text-[var(--color-text-primary)]' : 'text-[var(--color-text-secondary)]',
                ].join(' ')}
                onClick={() => toggleValue(option.value)}
              >
                <span className={[
                  'mt-0.5 flex h-4 w-4 shrink-0 items-center justify-center rounded border',
                  checked ? 'border-[var(--color-accent)] bg-[var(--color-accent)] text-[var(--color-accent-foreground)]' : 'border-[var(--color-border-default)]',
                ].join(' ')}>
                  {checked ? <CheckCircle2 className="h-3 w-3" /> : null}
                </span>
                <span className="min-w-0 flex-1">
                  <span className="block truncate font-medium">{option.label}</span>
                  <span className="mt-0.5 block truncate text-[11px] text-[var(--color-text-muted)]" title={option.preview || '无预览值'}>
                    {option.preview || '无预览值'}
                  </span>
                </span>
              </button>
            )
          })}
        </div>
      ) : null}
    </div>
  )
}

function SelectorCandidateList({
  candidates,
  onCopy,
  onApplySelector,
}: {
  candidates: ProtoRpaElementSelectorResult['selectorCandidates']
  onCopy: (value: string, label: string) => Promise<void>
  onApplySelector: (kind: SelectorValueKind, selector?: string) => void
}) {
  if (!candidates.length) return null

  return (
    <div className="rounded-lg border border-[var(--color-border-muted)] p-3">
      <div className="mb-2 flex items-center justify-between gap-2">
        <div>
          <div className="text-xs font-medium text-[var(--color-text-secondary)]">候选选择器与坐标</div>
          <div className="mt-0.5 text-[11px] text-[var(--color-text-muted)]">用于页面重开后比对多个可能位置</div>
        </div>
        <Badge variant="info">{candidates.length} 个</Badge>
      </div>
      <div className="space-y-2">
        {candidates.map((candidate, index) => {
          const kind = selectorCandidateKind(candidate.kind)
          return (
            <div key={`${candidate.kind}-${candidate.selector}-${index}`} className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] p-2">
              <div className="flex flex-wrap items-start justify-between gap-2">
                <div className="min-w-0">
                  <div className="flex items-center gap-2">
                    <Badge variant={candidate.count === 1 ? 'success' : 'warning'} size="sm">{candidate.count || 0} 个匹配</Badge>
                    <Badge variant={selectorStabilityBadgeVariant(candidate.stability || selectorStabilityFromScore(candidate.score))} size="sm">
                      {selectorStabilityText(candidate.stability || selectorStabilityFromScore(candidate.score))} {candidate.score || 0}
                    </Badge>
                    <span className="text-xs font-medium text-[var(--color-text-primary)]">{candidate.label || selectorKindText(kind)}</span>
                  </div>
                  <code className="mt-1 block max-h-16 overflow-auto break-all rounded bg-[var(--color-bg-surface)] px-2 py-1 text-[11px] text-[var(--color-text-primary)]">
                    {candidate.selector}
                  </code>
                </div>
                <div className="flex shrink-0 items-center gap-1">
                  <Button size="sm" variant="ghost" onClick={() => void onCopy(candidate.selector, candidate.label || selectorKindText(kind))}>
                    <Copy className="h-3.5 w-3.5" />
                    复制
                  </Button>
                  <Button size="sm" variant="secondary" onClick={() => onApplySelector(kind, candidate.selector)}>
                    <MousePointer2 className="h-3.5 w-3.5" />
                    回填
                  </Button>
                </div>
              </div>
              <div className="mt-2 grid gap-1.5">
                {candidate.rects.length > 0 ? candidate.rects.map((rect, rectIndex) => (
                  <div key={rectIndex} className="rounded bg-[var(--color-bg-surface)] px-2 py-1 text-[11px] leading-5 text-[var(--color-text-muted)]">
                    {selectorRectSummary(rect)}
                  </div>
                )) : (
                  <div className="rounded bg-[var(--color-bg-surface)] px-2 py-1 text-[11px] text-[var(--color-text-muted)]">暂无可见坐标</div>
                )}
              </div>
            </div>
          )
        })}
      </div>
    </div>
  )
}

function SelectorPathPanel({
  title,
  emptyText,
  segments,
}: {
  title: string
  emptyText: string
  segments: ProtoRpaElementSelectorPathSegment[]
}) {
  return (
    <div className="rounded-lg border border-[var(--color-border-muted)] p-3">
      <div className="mb-2 flex items-center justify-between gap-2">
        <span className="text-xs font-medium text-[var(--color-text-secondary)]">{title}</span>
        <Badge variant={segments.length > 0 ? 'info' : 'default'} size="sm">{segments.length > 0 ? `${segments.length} 层` : emptyText}</Badge>
      </div>
      {segments.length > 0 ? (
        <div className="space-y-1.5">
          {segments.map((segment, index) => (
            <div key={index} className="rounded bg-[var(--color-bg-secondary)] px-2 py-1.5 text-[11px] leading-5 text-[var(--color-text-muted)]">
              {selectorPathSegmentSummary(segment)}
            </div>
          ))}
        </div>
      ) : (
        <div className="rounded bg-[var(--color-bg-secondary)] px-2 py-1.5 text-[11px] text-[var(--color-text-muted)]">{emptyText}</div>
      )}
    </div>
  )
}

function SelectorActionPanel({ action }: { action: Record<string, unknown> }) {
  const entries = Object.entries(action || {})
    .filter(([key]) => ['findBy', 'recommendedSelector', 'needsFrameSwitch', 'needsShadowPierce', 'requiresCoordinateClick', 'targetKind', 'actionHint', 'actionReason', 'stabilityScore', 'locatorStrategy', 'dynamicHost', 'recomputeClickPoint', 'hostSelector'].includes(key))
    .map(([key, value]) => [selectorActionKeyText(key), String(value ?? '')] as [string, string])

  return (
    <div className="rounded-lg border border-[var(--color-border-muted)] p-3">
      <div className="mb-2 flex items-center justify-between gap-2">
        <span className="text-xs font-medium text-[var(--color-text-secondary)]">推荐执行信息</span>
        <Badge variant={action.requiresCoordinateClick || action.needsFrameSwitch || action.needsShadowPierce ? 'warning' : 'success'} size="sm">
          {action.requiresCoordinateClick ? '坐标点击' : action.needsFrameSwitch || action.needsShadowPierce ? '需要上下文' : '可直接执行'}
        </Badge>
      </div>
      <div className="space-y-1.5">
        {(entries.length > 0 ? entries : [['状态', '暂无推荐信息']]).map(([key, value]) => (
          <div key={key} className="grid grid-cols-[92px_minmax(0,1fr)] gap-2 rounded bg-[var(--color-bg-secondary)] px-2 py-1.5 text-[11px]">
            <span className="truncate text-[var(--color-text-muted)]">{key}</span>
            <span className="truncate text-[var(--color-text-primary)]" title={value}>{value}</span>
          </div>
        ))}
      </div>
    </div>
  )
}

function SelectorHistoryPanel({
  history,
  onUseResult,
  onCopy,
}: {
  history: ProtoRpaElementSelectorResult[]
  onUseResult: (item: ProtoRpaElementSelectorResult) => void
  onCopy: (value: string, label: string) => Promise<void>
}) {
  const items = history.slice(0, 6)
  return (
    <div className="rounded-lg border border-[var(--color-border-muted)] p-4">
      <div className="flex items-center justify-between gap-2">
        <div className="text-sm font-medium text-[var(--color-text-primary)]">拾取历史</div>
        <Badge variant={items.length > 0 ? 'info' : 'default'}>{items.length} 条</Badge>
      </div>
      <div className="mt-3 space-y-2">
        {items.length > 0 ? items.map((item, index) => (
          <div key={`${item.cssSelector}-${item.xpath}-${index}`} className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] p-2">
            <div className="flex items-start justify-between gap-2">
              <div className="min-w-0">
                <div className="truncate text-xs font-medium text-[var(--color-text-primary)]">{item.tagName || 'element'} / {selectorStabilityText(selectorStabilityFromScore(item.stabilityScore))} {item.stabilityScore || 0}</div>
                <div className="mt-1 truncate text-[11px] text-[var(--color-text-muted)]" title={item.text || item.cssSelector}>{item.text || item.cssSelector || item.xpath || '-'}</div>
              </div>
              <Button size="sm" variant="ghost" onClick={() => onUseResult(item)}>
                <Eye className="h-3.5 w-3.5" />
              </Button>
            </div>
            <div className="mt-2 flex flex-wrap gap-1">
              <Button size="sm" variant="ghost" onClick={() => void onCopy(item.cssSelector, '历史 CSS Selector')} disabled={!item.cssSelector}>
                <Copy className="h-3.5 w-3.5" />
                CSS
              </Button>
              <Button size="sm" variant="ghost" onClick={() => void onCopy(item.xpath, '历史 XPath')} disabled={!item.xpath}>
                <Copy className="h-3.5 w-3.5" />
                XPath
              </Button>
            </div>
          </div>
        )) : (
          <div className="rounded-md bg-[var(--color-bg-secondary)] px-3 py-6 text-center text-xs text-[var(--color-text-muted)]">暂无历史</div>
        )}
      </div>
    </div>
  )
}

function SelectorCopyLine({
  label,
  value,
  onCopy,
}: {
  label: string
  value: string
  onCopy: (value: string, label: string) => Promise<void>
}) {
  return (
    <div className="rounded-lg border border-[var(--color-border-muted)] p-3">
      <div className="mb-2 flex items-center justify-between gap-2">
        <span className="text-xs font-medium text-[var(--color-text-secondary)]">{label}</span>
        <Button size="sm" variant="ghost" onClick={() => void onCopy(value, label)} disabled={!value}>
          <Copy className="h-3.5 w-3.5" />
          复制
        </Button>
      </div>
      <code className="block max-h-24 overflow-auto break-all rounded bg-[var(--color-bg-secondary)] px-2 py-1.5 text-xs text-[var(--color-text-primary)]">
        {value || '-'}
      </code>
    </div>
  )
}

function KeyValueList({ title, entries }: { title: string; entries: Array<[string, string]> }) {
  return (
    <div className="rounded-lg border border-[var(--color-border-muted)] p-3">
      <div className="text-xs font-medium text-[var(--color-text-secondary)]">{title}</div>
      <div className="mt-2 space-y-1.5">
        {entries.length > 0 ? entries.map(([key, value]) => (
          <div key={key} className="grid grid-cols-[92px_minmax(0,1fr)] gap-2 text-xs">
            <span className="truncate text-[var(--color-text-muted)]" title={key}>{key}</span>
            <span className="truncate text-[var(--color-text-primary)]" title={value}>{value}</span>
          </div>
        )) : (
          <div className="text-xs text-[var(--color-text-muted)]">-</div>
        )}
      </div>
    </div>
  )
}

export {
  KeyValueList,
  SelectorActionPanel,
  SelectorAttributeValuePicker,
  SelectorCandidateList,
  SelectorCopyLine,
  SelectorHistoryPanel,
  SelectorInfoTile,
  SelectorPathPanel,
  SelectorScrollCandidateCard,
  SelectorStatusItem,
}
