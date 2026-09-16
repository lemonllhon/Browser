import { useProxyDeletionImpact } from '../../hooks/useProxyDeletionImpact'
import { type ChangeEvent, useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { AlertTriangle, ArrowRight, Check, CheckCircle, ChevronDown, Download, HelpCircle, Link2, Pencil, Plus, Route, Trash2, Upload, X } from 'lucide-react'
import { Alert, Badge, Button, ConfirmModal, FormItem, Input, Modal, Switch, Table, toast } from '../../../../shared/components'
import { deleteBrowserProxyRoute, fetchBrowserProxyRoutes, saveBrowserProxyRoutes } from '../../api'
import type { BrowserProxy, BrowserProxyRoute, BrowserProxyRouteRule, ProxyIPHealthResult } from '../../types'
import type { TableColumn } from '../../../../shared/components/Table'
import { onRuntimeEvent } from '../../../../shared/backend/runtime'
import { resolveActionErrorMessage } from '../../utils/actionErrors'
import { downloadTextFile } from '../../utils/browserListFormat'
import { formatProxyNodeLabel, formatProxyNodeTooltip, proxyHealthCountryCode, resolveProxyIPHealth } from '../../utils/proxyDisplay'
import { collectMissingProxyRouteIDs, mergeProxyRouteImport, parseProxyRouteImport, proxyRouteExportFilename, serializeProxyRoutes } from '../../utils/proxyRouteTransfer'
import { ProxySelect } from '../BrowserThemeControls'
import { PROXY_POOL_TABLE_VIEWPORT_CLASS } from './proxyPoolLayout'

type TargetType = 'proxy_id' | 'country'
type RouteMode = 'split' | 'chain' | 'hybrid'

interface LocationOption {
  value: string
  label: string
  kind: '国家' | '地区'
  healthyCount: number
}

type HealthStatus = 'healthy' | 'failed' | 'untested' | 'missing'

interface SelectionHealthStatus {
  tone: 'success' | 'warning' | 'error' | 'info'
  text: string
  title: string
}

interface ProxyOption {
  value: string
  label: string
  title?: string
  status: HealthStatus
  statusText: string
}

interface LocationHealthStats {
  healthy: number
  failed: number
  untested: number
}

interface RouteHealthIssue {
  severity: 'error' | 'warning' | 'info'
  scope: string
  target: string
  message: string
}

interface ModeRouteHealthIssue {
  route: BrowserProxyRoute
  issue: RouteHealthIssue
}

function ModeHealthIndicator({
  label,
  routeCount,
  issues,
}: {
  label: string
  routeCount: number
  issues: ModeRouteHealthIssue[]
}) {
  const hasError = issues.some(item => item.issue.severity === 'error')
  const hasIssue = issues.length > 0
  const toneClass = hasError
    ? 'bg-[var(--color-error-muted)] text-[var(--color-error)]'
    : hasIssue
      ? 'bg-[var(--color-warning-muted)] text-[var(--color-warning)]'
      : 'bg-[var(--color-success-muted)] text-[var(--color-success)]'

  return (
    <span className="group relative inline-flex shrink-0 rounded-full focus-visible:!outline-none focus-visible:ring-2 focus-visible:ring-[var(--color-accent)]/30 focus-visible:ring-offset-1" tabIndex={0}>
      <span
        role="img"
        aria-label={hasIssue ? `${label}存在 ${issues.length} 个健康问题` : `${label}状态正常`}
        className={`inline-flex h-5 w-5 items-center justify-center rounded-full ${toneClass}`}
      >
        {hasIssue ? <AlertTriangle className="h-3.5 w-3.5" /> : <CheckCircle className="h-3.5 w-3.5" />}
      </span>
      <span role="tooltip" className="pointer-events-none absolute left-0 top-full z-40 mt-2 hidden w-80 rounded-lg border border-[var(--color-border-strong)] bg-[var(--color-bg-elevated)] p-3 text-left text-xs font-normal leading-5 text-[var(--color-text-secondary)] shadow-[var(--shadow-lg)] group-hover:block group-focus:block">
        <span className="block font-medium text-[var(--color-text-primary)]">
          {label} · {hasIssue ? `${issues.length} 个问题` : '状态正常'}
        </span>
        {!hasIssue ? (
          <span className="mt-1 block text-[var(--color-success)]">
            {routeCount > 0 ? `${routeCount} 条路由均未发现失效目标。` : '当前暂无路由，未发现失效目标。'}
          </span>
        ) : (
          <span className="mt-1.5 block space-y-1">
            {issues.slice(0, 5).map(({ route, issue }, index) => (
              <span key={`${route.routeId}:${issue.scope}:${issue.target}:${index}`} className="block">
                <span className="font-medium text-[var(--color-text-primary)]">{route.routeName}：</span>
                {issue.message}
              </span>
            ))}
            {issues.length > 5 && <span className="block text-[var(--color-text-muted)]">另有 {issues.length - 5} 个问题，请在表格健康状态中查看。</span>}
          </span>
        )}
      </span>
    </span>
  )
}

const targetOptions = [
  { value: 'proxy_id', label: '指定代理节点' },
  { value: 'country', label: '指定国家/地区' },
]

function createRule(): BrowserProxyRouteRule {
  const id = typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function'
    ? crypto.randomUUID()
    : `rule-${Date.now()}-${Math.random().toString(16).slice(2)}`
  return { ruleId: id, pattern: '', targetType: 'country', proxyIds: [], country: '', fallbackCountry: '', enabled: true }
}

function createRoute(mode: RouteMode = 'split'): BrowserProxyRoute {
  if (mode === 'chain') {
    return {
      routeId: '',
      routeName: '',
      enabled: true,
      mode: 'chain',
      chain: { frontTargetType: 'proxy_id', frontProxyIds: [], frontCountry: '', finalProxyId: '' },
      defaultTargetType: 'direct',
      rules: [],
    }
  }
  if (mode === 'hybrid') {
    return {
      ...createRoute('split'),
      mode: 'hybrid',
      chain: { frontTargetType: 'proxy_id', frontProxyIds: [], frontCountry: '', finalProxyId: '' },
    }
  }
  return {
    routeId: '',
    routeName: '',
    enabled: true,
    mode: 'split',
    defaultTargetType: 'country',
    defaultProxyId: '',
    defaultCountry: '',
    defaultFallbackCountry: '',
    rules: [createRule()],
  }
}

function splitLocationValues(value: string | undefined): string[] {
  return Array.from(new Set(
    String(value || '')
      .split(/[,;\n\r]+/)
      .map(item => item.trim())
      .filter(Boolean),
  ))
}

function joinLocationValues(values: string[]): string {
  return splitLocationValues(values.join(',')).join(', ')
}

function addLocationOption(options: Map<string, LocationOption>, value: string, label: string, kind: LocationOption['kind'], healthyCount = 1) {
  const normalizedValue = value.trim()
  if (!normalizedValue) return
  const key = normalizedValue.toLocaleLowerCase()
  const existing = options.get(key)
  if (existing) {
    existing.healthyCount += healthyCount
  } else {
    options.set(key, { value: normalizedValue, label: label.trim() || normalizedValue, kind, healthyCount })
  }
}

function normalizeLocationKey(value: string): string {
  return value.trim().replace(/\s+/g, ' ').toLocaleLowerCase()
}

function healthResultLocationKeys(result: ProxyIPHealthResult | null | undefined): string[] {
  if (!result) return []
  const countryCode = proxyHealthCountryCode(result)
  const country = result.country.trim()
  const region = result.region.trim()
  return Array.from(new Set([
    countryCode,
    country,
    region,
    country && region ? `${country} / ${region}` : '',
    countryCode && region ? `${countryCode} / ${region}` : '',
  ].map(normalizeLocationKey).filter(Boolean)))
}

function healthResultMatchesLocation(result: ProxyIPHealthResult | null | undefined, target: string): boolean {
  const normalizedTarget = normalizeLocationKey(target)
  return !!normalizedTarget && healthResultLocationKeys(result).includes(normalizedTarget)
}

function healthStatusForResult(result: ProxyIPHealthResult | null | undefined): HealthStatus {
  if (!result) return 'untested'
  return result.ok ? 'healthy' : 'failed'
}

function healthStatusText(status: HealthStatus): string {
  switch (status) {
    case 'healthy': return '健康'
    case 'failed': return '检测失败'
    case 'missing': return '节点不存在'
    default: return '未检查'
  }
}

function formatHealthUpdatedAt(result: ProxyIPHealthResult | null | undefined): string {
  if (!result?.updatedAt) return ''
  const date = new Date(result.updatedAt)
  if (Number.isNaN(date.getTime())) return ''
  return `最近检查 ${date.toLocaleString()}`
}

function healthSelectionStatus(stats: LocationHealthStats): SelectionHealthStatus {
  const total = stats.healthy + stats.failed + stats.untested
  if (stats.healthy > 0) {
    const detail = stats.failed > 0 ? `，另有 ${stats.failed} 个检测失败` : ''
    return {
      tone: stats.failed > 0 ? 'warning' : 'success',
      text: `健康 ${stats.healthy}${detail}`,
      title: `匹配节点：健康 ${stats.healthy}，失败 ${stats.failed}，未检查 ${stats.untested}`,
    }
  }
  if (stats.failed > 0) {
    return {
      tone: 'error',
      text: '已失效',
      title: `当前没有健康节点，已有 ${stats.failed} 个节点检测失败`,
    }
  }
  if (stats.untested > 0) {
    return {
      tone: 'info',
      text: '未检查',
      title: `匹配到 ${stats.untested} 个未检查节点，请先执行 IP 健康检查`,
    }
  }
  return {
    tone: 'error',
    text: '无匹配节点',
    title: total === 0 ? '当前没有节点的健康检查结果' : '当前没有匹配的代理节点',
  }
}

interface LocationMultiSelectProps {
  value?: string
  options: LocationOption[]
  placeholder: string
  helperText?: string
  getValueStatus?: (value: string) => SelectionHealthStatus
  onChange: (value: string) => void
}

function LocationMultiSelect({ value, options, placeholder, helperText, getValueStatus, onChange }: LocationMultiSelectProps) {
  const rootRef = useRef<HTMLDivElement>(null)
  const [open, setOpen] = useState(false)
  const [query, setQuery] = useState('')
  const selectedValues = useMemo(() => splitLocationValues(value), [value])
  const selectedKeys = useMemo(() => new Set(selectedValues.map(item => item.toLocaleLowerCase())), [selectedValues])
  const selectedDetails = useMemo(() => selectedValues.map(selected => {
    const option = options.find(item => item.value.toLocaleLowerCase() === selected.toLocaleLowerCase())
    return { selected, option, status: getValueStatus?.(selected) }
  }), [getValueStatus, options, selectedValues])
  const selectedSummary = useMemo(() => selectedDetails.map(({ selected, option, status }) => `${option?.label || selected}${status ? ` · ${status.text}` : ''}`).join('、'), [selectedDetails])
  const selectedSummaryClass = useMemo(() => {
    if (selectedDetails.some(({ status }) => status?.tone === 'error')) return 'border-[var(--color-error)]/50 bg-[var(--color-error)]/10'
    if (selectedDetails.some(({ status }) => status?.tone === 'warning')) return 'border-[var(--color-warning)]/50 bg-[var(--color-warning)]/10'
    if (selectedDetails.length > 0 && selectedDetails.every(({ status }) => status?.tone === 'success')) return 'border-[var(--color-success)]/50 bg-[var(--color-success-muted)]'
    return 'border-[var(--color-border-muted)] bg-[var(--color-bg-muted)]'
  }, [selectedDetails])
  const visibleOptions = useMemo(() => {
    const keyword = query.trim().toLocaleLowerCase()
    return options.filter(option => {
      if (!keyword) return true
      return `${option.label} ${option.value} ${option.kind}`.toLocaleLowerCase().includes(keyword)
    })
  }, [options, query])

  useEffect(() => {
    if (!open) return
    const handlePointerDown = (event: PointerEvent) => {
      if (!rootRef.current?.contains(event.target as Node)) setOpen(false)
    }
    document.addEventListener('pointerdown', handlePointerDown)
    return () => document.removeEventListener('pointerdown', handlePointerDown)
  }, [open])

  const emitValues = (nextValues: string[]) => onChange(joinLocationValues(nextValues))
  const addValues = (rawValue: string) => {
    const nextValues = [...selectedValues]
    splitLocationValues(rawValue).forEach(item => {
      if (!nextValues.some(selected => selected.toLocaleLowerCase() === item.toLocaleLowerCase())) {
        nextValues.push(item)
      }
    })
    if (nextValues.length !== selectedValues.length) emitValues(nextValues)
    setQuery('')
  }
  const removeValue = (target: string) => emitValues(selectedValues.filter(item => item !== target))
  const toggleValue = (target: string) => {
    if (selectedKeys.has(target.toLocaleLowerCase())) {
      emitValues(selectedValues.filter(item => item.toLocaleLowerCase() !== target.toLocaleLowerCase()))
      setQuery('')
      return
    }
    addValues(target)
  }

  return (
    <div ref={rootRef} className="relative">
      <div
        role="combobox"
        aria-expanded={open}
        aria-haspopup="listbox"
        className="min-h-9 w-full cursor-text rounded-lg border border-[var(--color-border-default)] bg-[var(--color-bg-surface)] px-2 py-1.5 text-sm text-[var(--color-text-primary)] shadow-[var(--shadow-sm)] transition-colors focus-within:border-[var(--color-border-strong)] focus-within:ring-1 focus-within:ring-[var(--color-border-strong)]"
        onClick={() => setOpen(true)}
      >
        <div className="flex min-h-6 flex-nowrap items-center gap-1 overflow-hidden">
          {selectedValues.length > 0 && (
            <span className={`inline-flex min-w-0 flex-1 items-center gap-1 rounded-md border px-2 py-0.5 text-xs text-[var(--color-text-primary)] ${selectedSummaryClass}`} title={selectedSummary}>
              <span className="min-w-0 flex-1 truncate">{selectedSummary}</span>
              {selectedValues.length > 1 && <span className="shrink-0 text-[10px] text-[var(--color-text-muted)]">{selectedValues.length} 项</span>}
              <button type="button" aria-label={`清空 ${selectedValues.length} 个已选国家或地区`} className="shrink-0 rounded-sm bg-transparent p-0.5 text-[var(--color-text-muted)] transition-colors hover:bg-[var(--color-bg-surface)] hover:text-[var(--color-error)] focus-visible:!outline-none focus-visible:ring-1 focus-visible:ring-[var(--color-accent)]" onClick={event => { event.stopPropagation(); emitValues([]) }}>
                <X className="h-3 w-3" />
              </button>
            </span>
          )}
          <input
            value={query}
            onChange={event => { setQuery(event.target.value); setOpen(true) }}
            onKeyDown={event => {
              if (event.key === 'Enter' || event.key === ',') {
                event.preventDefault()
                addValues(query)
              } else if (event.key === 'Backspace' && !query && selectedValues.length > 0) {
                removeValue(selectedValues[selectedValues.length - 1])
              } else if (event.key === 'Escape') {
                setOpen(false)
              }
            }}
            placeholder={selectedValues.length === 0 ? placeholder : open ? '继续搜索' : ''}
            className={`${selectedValues.length === 0 ? 'min-w-[120px] flex-1' : open ? 'min-w-20 max-w-28 flex-1' : 'w-1 flex-none'} appearance-none border-0 bg-transparent px-1 py-0.5 text-sm leading-6 text-[var(--color-text-primary)] outline-none ring-0 caret-[var(--color-accent)] placeholder:text-[var(--color-text-muted)] focus:outline-none focus:ring-0 focus-visible:!outline-none`}
            aria-label={placeholder}
            style={{ colorScheme: 'normal' }}
          />
          <ChevronDown className={`h-4 w-4 shrink-0 text-[var(--color-text-muted)] transition-transform ${open ? 'rotate-180' : ''}`} />
        </div>
      </div>
      {open && (
        <div className="absolute left-0 right-0 z-50 mt-1 overflow-hidden rounded-lg border border-[var(--color-border-strong)] bg-[var(--color-bg-elevated)] text-[var(--color-text-primary)] shadow-[var(--shadow-lg)]">
          <div className="max-h-52 overflow-y-auto bg-[var(--color-bg-elevated)] p-1" role="listbox" aria-multiselectable="true">
            {visibleOptions.map(option => {
              const selected = selectedKeys.has(option.value.toLocaleLowerCase())
              return (
                <button
                  key={`${option.kind}:${option.value}`}
                  type="button"
                  role="option"
                  aria-selected={selected}
                  className={`flex w-full items-center gap-3 rounded-md border-0 px-2.5 py-2 text-left text-sm transition-colors hover:bg-[var(--color-bg-muted)] hover:text-[var(--color-text-primary)] focus-visible:bg-[var(--color-bg-muted)] focus-visible:!outline-none focus-visible:ring-1 focus-visible:ring-inset focus-visible:ring-[var(--color-accent)] ${selected ? 'bg-[var(--color-accent-muted)] text-[var(--color-text-primary)]' : 'bg-transparent text-[var(--color-text-secondary)]'}`}
                  onClick={() => toggleValue(option.value)}
                >
                  <span className="grid min-w-0 flex-1 grid-cols-[minmax(0,1fr)_7rem] items-center gap-3">
                    <span className="min-w-0 truncate"><span className="mr-2 text-xs text-[var(--color-text-muted)]">{option.kind}</span>{option.label}</span>
                    <span className="text-right text-[11px] font-medium text-[var(--color-success)]">{option.healthyCount} 个健康</span>
                  </span>
                  <span className="inline-flex w-14 shrink-0 justify-end">
                    {selected && (
                      <span className="inline-flex items-center gap-1 rounded-md bg-[var(--color-accent-muted)] px-1.5 py-0.5 text-[11px] font-medium text-[var(--color-accent)]">
                        <Check className="h-3.5 w-3.5" aria-hidden="true" />已选
                      </span>
                    )}
                  </span>
                </button>
              )
            })}
            {query.trim() && !selectedKeys.has(query.trim().toLocaleLowerCase()) && (
              <button type="button" className="flex w-full items-center gap-2 rounded-md border-0 bg-transparent px-2.5 py-2 text-left text-sm text-[var(--color-accent)] transition-colors hover:bg-[var(--color-bg-muted)] focus-visible:bg-[var(--color-bg-muted)] focus-visible:!outline-none focus-visible:ring-1 focus-visible:ring-inset focus-visible:ring-[var(--color-accent)]" onClick={() => addValues(query)}>
                <Plus className="h-4 w-4" />使用自定义值“{query.trim()}”
              </button>
            )}
            {visibleOptions.length === 0 && !query.trim() && <p className="px-2.5 py-3 text-xs text-[var(--color-text-muted)]">暂无健康检查通过的国家/地区；请先执行 IP 健康检查</p>}
          </div>
          <div className="border-t border-[var(--color-border-default)] px-2.5 py-2 text-[11px] text-[var(--color-text-muted)]">
            {helperText || '候选项只显示当前健康节点的最新国家/地区；失效的已选值会保留并标红。'}
          </div>
        </div>
      )}
    </div>
  )
}

interface ProxyMultiSelectProps {
  value?: string[]
  options: ProxyOption[]
  placeholder: string
  onChange: (value: string[]) => void
}

function ProxyMultiSelect({ value, options, placeholder, onChange }: ProxyMultiSelectProps) {
  const rootRef = useRef<HTMLDivElement>(null)
  const [open, setOpen] = useState(false)
  const [query, setQuery] = useState('')
  const selectedValues = useMemo(() => Array.from(new Set((value || []).map(item => item.trim()).filter(Boolean))), [value])
  const selectedKeys = useMemo(() => new Set(selectedValues.map(item => item.toLowerCase())), [selectedValues])
  const selectedDetails = useMemo(() => selectedValues.map(selected => ({
    selected,
    option: options.find(item => item.value.toLowerCase() === selected.toLowerCase()),
  })), [options, selectedValues])
  const selectedSummary = useMemo(() => selectedDetails.map(({ selected, option }) => `${option?.label || selected} · ${option?.statusText || '节点已失效'}`).join('、'), [selectedDetails])
  const selectedSummaryClass = useMemo(() => {
    if (selectedDetails.some(({ option }) => !option || option.status === 'failed' || option.status === 'missing')) return 'border-[var(--color-error)]/50 bg-[var(--color-error)]/10'
    if (selectedDetails.some(({ option }) => option?.status === 'untested')) return 'border-[var(--color-warning)]/50 bg-[var(--color-warning)]/10'
    return 'border-[var(--color-border-muted)] bg-[var(--color-bg-muted)]'
  }, [selectedDetails])
  const visibleOptions = useMemo(() => {
    const keyword = query.trim().toLowerCase()
    return options.filter(option => !keyword || `${option.label} ${option.title || ''}`.toLowerCase().includes(keyword))
  }, [options, query])

  useEffect(() => {
    if (!open) return
    const handlePointerDown = (event: PointerEvent) => {
      if (!rootRef.current?.contains(event.target as Node)) setOpen(false)
    }
    document.addEventListener('pointerdown', handlePointerDown)
    return () => document.removeEventListener('pointerdown', handlePointerDown)
  }, [open])

  const toggleValue = (proxyId: string) => {
    onChange(selectedKeys.has(proxyId.toLowerCase())
      ? selectedValues.filter(item => item.toLowerCase() !== proxyId.toLowerCase())
      : [...selectedValues, proxyId])
    setQuery('')
  }

  return (
    <div ref={rootRef} className="relative">
      <div
        role="combobox"
        aria-expanded={open}
        aria-haspopup="listbox"
        className="min-h-9 w-full cursor-text rounded-lg border border-[var(--color-border-default)] bg-[var(--color-bg-surface)] px-2 py-1.5 text-sm text-[var(--color-text-primary)] shadow-[var(--shadow-sm)] transition-colors focus-within:border-[var(--color-border-strong)] focus-within:ring-1 focus-within:ring-[var(--color-border-strong)]"
        onClick={() => setOpen(true)}
      >
        <div className="flex min-h-6 flex-nowrap items-center gap-1 overflow-hidden">
          {selectedValues.length > 0 && (
            <span className={`inline-flex min-w-0 flex-1 items-center gap-1 rounded-md border px-2 py-0.5 text-xs text-[var(--color-text-primary)] ${selectedSummaryClass}`} title={selectedSummary}>
              <span className="min-w-0 flex-1 truncate">{selectedSummary}</span>
              {selectedValues.length > 1 && <span className="shrink-0 text-[10px] text-[var(--color-text-muted)]">{selectedValues.length} 项</span>}
              <button type="button" aria-label={`清空 ${selectedValues.length} 个已选前置节点`} className="shrink-0 rounded-sm bg-transparent p-0.5 text-[var(--color-text-muted)] transition-colors hover:bg-[var(--color-bg-surface)] hover:text-[var(--color-error)] focus-visible:!outline-none focus-visible:ring-1 focus-visible:ring-[var(--color-accent)]" onClick={event => { event.stopPropagation(); onChange([]) }}>
                <X className="h-3 w-3" />
              </button>
            </span>
          )}
          <input
            value={query}
            onChange={event => { setQuery(event.target.value); setOpen(true) }}
            onKeyDown={event => {
              if (event.key === 'Escape') setOpen(false)
              if (event.key === 'Backspace' && !query && selectedValues.length > 0) onChange(selectedValues.slice(0, -1))
              if (event.key === 'Enter' && visibleOptions.length > 0) {
                event.preventDefault()
                toggleValue(visibleOptions[0].value)
              }
            }}
            placeholder={selectedValues.length === 0 ? placeholder : open ? '继续搜索' : ''}
            className={`${selectedValues.length === 0 ? 'min-w-[150px] flex-1' : open ? 'min-w-20 max-w-28 flex-1' : 'w-1 flex-none'} appearance-none border-0 bg-transparent px-1 py-0.5 text-sm leading-6 text-[var(--color-text-primary)] outline-none ring-0 caret-[var(--color-accent)] placeholder:text-[var(--color-text-muted)] focus:outline-none focus:ring-0 focus-visible:!outline-none`}
            aria-label={placeholder}
          />
          <ChevronDown className={`h-4 w-4 shrink-0 text-[var(--color-text-muted)] transition-transform ${open ? 'rotate-180' : ''}`} />
        </div>
      </div>
      {open && (
        <div className="absolute left-0 right-0 z-50 mt-1 overflow-hidden rounded-lg border border-[var(--color-border-strong)] bg-[var(--color-bg-elevated)] text-[var(--color-text-primary)] shadow-[var(--shadow-lg)]">
          <div className="max-h-56 overflow-y-auto bg-[var(--color-bg-elevated)] p-1" role="listbox" aria-multiselectable="true">
            {visibleOptions.map(option => {
              const selected = selectedKeys.has(option.value.toLowerCase())
              return (
                <button key={option.value} type="button" role="option" aria-selected={selected} className={`flex w-full items-center gap-3 rounded-md border-0 px-2.5 py-2 text-left text-sm transition-colors hover:bg-[var(--color-bg-muted)] hover:text-[var(--color-text-primary)] focus-visible:bg-[var(--color-bg-muted)] focus-visible:!outline-none focus-visible:ring-1 focus-visible:ring-inset focus-visible:ring-[var(--color-accent)] ${selected ? 'bg-[var(--color-accent-muted)] text-[var(--color-text-primary)]' : 'bg-transparent text-[var(--color-text-secondary)]'}`} onClick={() => toggleValue(option.value)}>
                  <span className="min-w-0 flex-1 truncate" title={option.title || option.label}>{option.label}</span>
                  <span className={`w-20 shrink-0 text-right text-[11px] font-medium ${option.status === 'healthy' ? 'text-[var(--color-success)]' : option.status === 'failed' || option.status === 'missing' ? 'text-[var(--color-error)]' : 'text-[var(--color-warning)]'}`}>{option.statusText}</span>
                  <span className="inline-flex w-14 shrink-0 justify-end">
                    {selected && (
                      <span className="inline-flex items-center gap-1 rounded-md bg-[var(--color-accent-muted)] px-1.5 py-0.5 text-[11px] font-medium text-[var(--color-accent)]">
                        <Check className="h-3.5 w-3.5" aria-hidden="true" />已选
                      </span>
                    )}
                  </span>
                </button>
              )
            })}
            {visibleOptions.length === 0 && <p className="px-2.5 py-3 text-xs text-[var(--color-text-muted)]">暂无匹配节点；请先导入节点并执行 IP 健康检查。</p>}
          </div>
          <div className="border-t border-[var(--color-border-default)] px-2.5 py-2 text-[11px] text-[var(--color-text-muted)]">可多选；节点状态和地区会随最新 IP 健康检查实时更新，失效的已选节点会保留并标红。</div>
        </div>
      )}
    </div>
  )
}

function normalizeRulePatterns(value: string): string {
  return Array.from(new Set(
    value
      .split(/[,;\n\r]+/)
      .map(item => item.trim().toLowerCase())
      .filter(Boolean),
  )).join(', ')
}

function isDirectProxy(proxy: Pick<BrowserProxy, 'proxyId' | 'proxyConfig'>): boolean {
  return proxy.proxyId === '__direct__' || proxy.proxyConfig.trim().toLowerCase() === 'direct://'
}

function healthResultForProxy(proxy: BrowserProxy, ipHealthResults: Record<string, ProxyIPHealthResult>): ProxyIPHealthResult | null {
  return resolveProxyIPHealth(proxy, Object.prototype.hasOwnProperty.call(ipHealthResults, proxy.proxyId) ? ipHealthResults[proxy.proxyId] : undefined)
}

function healthStatusForProxy(proxy: BrowserProxy, ipHealthResults: Record<string, ProxyIPHealthResult>): HealthStatus {
  return healthStatusForResult(healthResultForProxy(proxy, ipHealthResults))
}

function locationHealthStats(target: string, proxies: BrowserProxy[], ipHealthResults: Record<string, ProxyIPHealthResult>): LocationHealthStats {
  const stats: LocationHealthStats = { healthy: 0, failed: 0, untested: 0 }
  proxies.filter(proxy => !isDirectProxy(proxy)).forEach(proxy => {
    const result = healthResultForProxy(proxy, ipHealthResults)
    if (!result || !healthResultMatchesLocation(result, target)) return
    const status = healthStatusForResult(result)
    if (status === 'healthy') stats.healthy += 1
    else if (status === 'failed') stats.failed += 1
    else stats.untested += 1
  })
  return stats
}

function proxyTargetHealthStats(proxyIds: string[], proxies: BrowserProxy[], ipHealthResults: Record<string, ProxyIPHealthResult>) {
  let healthy = 0
  let failed = 0
  let untested = 0
  let missing = 0
  proxyIds.forEach(proxyId => {
    const proxy = proxies.find(item => item.proxyId.toLowerCase() === proxyId.toLowerCase())
    if (!proxy || isDirectProxy(proxy)) {
      missing += 1
      return
    }
    const status = healthStatusForProxy(proxy, ipHealthResults)
    if (status === 'healthy') healthy += 1
    else if (status === 'failed') failed += 1
    else untested += 1
  })
  return { healthy, failed, untested, missing }
}

function buildRouteHealthIssues(route: BrowserProxyRoute, proxies: BrowserProxy[], ipHealthResults: Record<string, ProxyIPHealthResult>): RouteHealthIssue[] {
  if (!route.enabled) return []
  const issues: RouteHealthIssue[] = []
  const addLocationIssues = (scope: string, rawValue: string | undefined) => {
    splitLocationValues(rawValue).forEach(target => {
      const stats = locationHealthStats(target, proxies, ipHealthResults)
      if (stats.healthy > 0 && stats.failed > 0) {
        issues.push({ severity: 'warning', scope, target, message: `${scope}「${target}」部分节点已失效，仍有 ${stats.healthy} 个健康节点` })
      } else if (stats.healthy > 0) {
        return
      } else if (stats.failed > 0) {
        issues.push({ severity: 'error', scope, target, message: `${scope}「${target}」已失效：当前没有健康节点，请更换国家/地区` })
      } else {
        issues.push({ severity: 'info', scope, target, message: `${scope}「${target}」暂无可确认的健康节点，请先执行 IP 健康检查` })
      }
    })
  }
  const addProxyIssues = (scope: string, proxyIds: string[]) => {
    const ids = Array.from(new Set(proxyIds.map(item => item.trim()).filter(Boolean)))
    if (ids.length === 0) return
    const stats = proxyTargetHealthStats(ids, proxies, ipHealthResults)
    const failedCount = stats.failed + stats.missing
    if (failedCount > 0 && stats.healthy > 0) {
      issues.push({ severity: 'warning', scope, target: `${failedCount} 个节点`, message: `${scope}有 ${failedCount} 个节点已失效，仍有 ${stats.healthy} 个健康节点` })
    } else if (failedCount > 0) {
      issues.push({ severity: 'error', scope, target: `${failedCount} 个节点`, message: `${scope}指定节点已失效，请更换节点` })
    } else if (stats.healthy === 0) {
      issues.push({ severity: 'info', scope, target: `${stats.untested} 个节点`, message: `${scope}尚未完成 IP 健康检查` })
    }
  }

  if (route.mode === 'chain' || route.mode === 'hybrid') {
    if (route.mode === 'chain') {
      const finalProxyId = route.chain?.finalProxyId?.trim() || ''
      const finalProxy = proxies.find(proxy => proxy.proxyId.toLowerCase() === finalProxyId.toLowerCase())
      if (!finalProxyId || !finalProxy || isDirectProxy(finalProxy)) {
        issues.push({ severity: 'error', scope: '最终出口', target: finalProxyId || '未选择', message: '最终出口节点不存在，请重新选择；链式模式不会自动替换最终出口。' })
      }
    }
    if (route.chain?.frontTargetType === 'country') addLocationIssues('前置代理', route.chain.frontCountry)
    else addProxyIssues('前置代理', route.chain?.frontProxyIds || [])
    if (route.mode === 'chain') return issues
  }

  if (route.defaultTargetType === 'proxy_id') addProxyIssues('默认策略', route.defaultProxyId ? [route.defaultProxyId] : [])
  if (route.defaultTargetType === 'country') addLocationIssues('默认策略', route.defaultCountry)
  route.rules.forEach((rule, index) => {
    const scope = `规则 ${index + 1}`
    if (!rule.enabled) return
    if (rule.targetType === 'proxy_id') addProxyIssues(scope, ruleProxyIds(rule))
    if (rule.targetType === 'country') addLocationIssues(scope, rule.country)
  })
  return issues
}

function normalizeEditableRoute(route: BrowserProxyRoute, proxies: BrowserProxy[]): BrowserProxyRoute {
  if (route.mode === 'chain') {
    return {
      ...route,
      mode: 'chain',
      chain: {
        frontTargetType: route.chain?.frontTargetType === 'country' ? 'country' : 'proxy_id',
        frontProxyIds: [...(route.chain?.frontProxyIds || [])],
        frontCountry: route.chain?.frontCountry || '',
        finalProxyId: route.chain?.finalProxyId || '',
      },
      defaultTargetType: 'direct',
      rules: [],
    }
  }
  const selectableProxies = proxies.filter(proxy => !isDirectProxy(proxy))
  const defaultProxyId = route.defaultProxyId?.trim() || ''
  const defaultTargetType: TargetType = route.defaultTargetType === 'proxy_id'
    ? 'proxy_id'
    : route.defaultTargetType === 'country'
      ? 'country'
      : selectableProxies.length > 0 ? 'proxy_id' : 'country'

  const rules = route.rules
    .filter(rule => rule.targetType !== 'direct')
    .map(rule => {
      const targetType: TargetType = rule.targetType === 'proxy_id' ? 'proxy_id' : 'country'
      const proxyIds = targetType === 'proxy_id'
        ? ruleProxyIds(rule)
        : []
      return { ...rule, targetType, proxyId: proxyIds[0] || '', proxyIds }
    })
    .filter(rule => rule.targetType !== 'proxy_id' || rule.proxyIds.length > 0)

  return {
    ...route,
    mode: route.mode === 'hybrid' ? 'hybrid' : 'split',
    chain: route.mode === 'hybrid' ? {
      frontTargetType: route.chain?.frontTargetType === 'country' ? 'country' : 'proxy_id',
      frontProxyIds: [...(route.chain?.frontProxyIds || [])],
      frontCountry: route.chain?.frontCountry || '',
      finalProxyId: '',
    } : undefined,
    defaultTargetType,
    defaultProxyId: defaultTargetType === 'proxy_id'
      ? defaultProxyId
      : '',
    defaultCountry: defaultTargetType === 'country' ? route.defaultCountry || '' : '',
    defaultFallbackCountry: defaultTargetType === 'proxy_id' ? route.defaultFallbackCountry || '' : '',
    rules,
  }
}

function targetSummary(targetType: string, proxyId: string | undefined, country: string | undefined, proxies: BrowserProxy[], ipHealthResults: Record<string, ProxyIPHealthResult>) {
  if (targetType === 'proxy_id') {
    const proxy = proxies.find(item => item.proxyId === proxyId)
    if (!proxy || isDirectProxy(proxy)) return '未配置代理策略'
    const health = healthResultForProxy(proxy, ipHealthResults)
    return <span className="block min-w-0 truncate" title={formatProxyNodeTooltip(proxy, health?.ok ? health : null)}>{formatProxyNodeLabel(proxy, health?.ok ? health : null)}</span>
  }
  if (targetType === 'country') return country || '未填写国家/地区'
  return '未配置代理策略'
}

function ruleProxyIds(rule: BrowserProxyRouteRule): string[] {
  return Array.from(new Set([...(rule.proxyIds || []), rule.proxyId || ''].map(item => item.trim()).filter(Boolean)))
}

function PatternHelp() {
  return (
    <span className="group relative inline-flex align-middle">
      <button
        type="button"
        aria-label="查看域名模式用法"
        className="inline-flex h-4 w-4 items-center justify-center rounded-full text-[var(--color-text-muted)] transition-colors hover:text-[var(--color-accent)] focus-visible:!outline-none focus-visible:ring-1 focus-visible:ring-[var(--color-accent)]"
      >
        <HelpCircle className="h-3.5 w-3.5" />
      </button>
      <span role="tooltip" className="pointer-events-none absolute left-0 top-full z-50 mt-2 hidden w-80 rounded-lg border border-[var(--color-border-strong)] bg-[var(--color-bg-elevated)] p-3 text-xs font-normal leading-5 text-[var(--color-text-secondary)] shadow-[var(--shadow-lg)] group-hover:block group-focus-within:block">
        <span className="font-medium text-[var(--color-text-primary)]">域名模式用法</span>
        <span className="mt-1 block">多个地址用英文逗号分隔：example.com, api.example.com</span>
        <span className="block">支持通配符：*.example.com、**.example.com、*</span>
        <span className="block">支持请求地址和路径：https://api.openai.com/v1/*、/api/chat/*</span>
        <span className="block">目标代理节点和失效替换国家/地区都支持多选。</span>
        <span className="mt-1 block text-[var(--color-text-muted)]">不区分 GET/POST/PUT 方法；HTTPS 加密连接只能按域名匹配，路径模式对 HTTP 完整地址生效；未命中时使用默认策略。</span>
      </span>
    </span>
  )
}

interface ProxyRoutePanelProps {
  proxies: BrowserProxy[]
  ipHealthResults?: Record<string, ProxyIPHealthResult>
  visibleColumnKeys: string[]
}

interface PendingRouteImport {
  fileName: string
  importedRoutes: BrowserProxyRoute[]
  added: number
  replaced: number
  missingProxyIds: string[]
}

export function ProxyRoutePanel({ proxies, ipHealthResults = {}, visibleColumnKeys }: ProxyRoutePanelProps) {
  const [routes, setRoutes] = useState<BrowserProxyRoute[]>([])
  const [activeMode, setActiveMode] = useState<RouteMode>('split')
  const [loading, setLoading] = useState(true)
  const [editing, setEditing] = useState<BrowserProxyRoute | null>(null)
  const [saving, setSaving] = useState(false)
  const [deleting, setDeleting] = useState<BrowserProxyRoute | null>(null)
 const deletionImpact = useProxyDeletionImpact('', deleting?.routeId || '')
  const [transferAction, setTransferAction] = useState<'import' | 'export' | null>(null)
  const [pendingImport, setPendingImport] = useState<PendingRouteImport | null>(null)
  const importInputRef = useRef<HTMLInputElement>(null)

  const loadRoutes = useCallback(async () => {
    setLoading(true)
    try {
      setRoutes(await fetchBrowserProxyRoutes())
    } catch (error: unknown) {
      toast.error(resolveActionErrorMessage(error, '代理路由加载失败'))
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    void loadRoutes()
  }, [loadRoutes])

  useEffect(() => {
    const offProxyUpdated = onRuntimeEvent('browser:proxies:updated', () => {
      // Subscription refreshes can replace the nodes referenced by an
      // automatic route. Reload the route snapshot immediately so the route
      // view and its health warnings use the same fresh data boundary.
      void loadRoutes()
    })
    const offRouteUpdated = onRuntimeEvent('browser:proxy-routes:updated', () => {
      void loadRoutes()
    })
    return () => {
      offProxyUpdated?.()
      offRouteUpdated?.()
    }
  }, [loadRoutes])

  const updateEditing = (patch: Partial<BrowserProxyRoute>) => {
    setEditing(current => current ? { ...current, ...patch } : current)
  }

  const updateRule = (index: number, patch: Partial<BrowserProxyRouteRule>) => {
    setEditing(current => {
      if (!current) return current
      const rules = current.rules.map((rule, ruleIndex) => ruleIndex === index ? { ...rule, ...patch } : rule)
      return { ...current, rules }
    })
  }

  const handleTargetTypeChange = (index: number, targetType: TargetType) => {
    const patch: Partial<BrowserProxyRouteRule> = { targetType, proxyId: '', proxyIds: [], country: '', fallbackCountry: '' }
    updateRule(index, patch)
  }

  const handleDefaultTargetTypeChange = (defaultTargetType: TargetType) => {
    updateEditing({ defaultTargetType, defaultProxyId: '', defaultCountry: '', defaultFallbackCountry: '' })
  }

  const updateChain = (patch: Partial<NonNullable<BrowserProxyRoute['chain']>>) => {
    setEditing(current => current ? {
      ...current,
      chain: {
        frontTargetType: current.chain?.frontTargetType || 'proxy_id',
        frontProxyIds: current.chain?.frontProxyIds || [],
        frontCountry: current.chain?.frontCountry || '',
        finalProxyId: current.chain?.finalProxyId || '',
        ...patch,
      },
    } : current)
  }

  const handleSave = async () => {
    if (!editing) return
    if (!editing.routeName.trim()) {
      toast.error('请输入路由名称')
      return
    }
    const mode: RouteMode = editing.mode === 'chain' ? 'chain' : editing.mode === 'hybrid' ? 'hybrid' : 'split'
    if (mode !== 'split') {
      const chain = editing.chain
      if (mode === 'chain' && !chain?.finalProxyId) {
        toast.error('请选择固定的最终出口节点')
        return
      }
      if (!chain || (chain.frontTargetType === 'proxy_id' && (chain.frontProxyIds || []).length === 0)) {
        toast.error('请选择至少一个前置节点')
        return
      }
      if (chain.frontTargetType === 'country' && splitLocationValues(chain.frontCountry).length === 0) {
        toast.error('请选择前置国家/地区')
        return
      }
      if (mode === 'chain' && (chain.frontProxyIds || []).some(proxyId => proxyId === chain.finalProxyId)) {
        toast.error('前置节点不能与最终出口节点相同')
        return
      }
    }
    if (mode !== 'chain' && editing.defaultTargetType !== 'proxy_id' && editing.defaultTargetType !== 'country') {
      toast.error('请选择默认代理节点或国家/地区策略')
      return
    }
    const rules = editing.rules
      .filter(rule => rule.pattern.trim() && rule.targetType !== 'direct')
      .map(rule => ({
        ...rule,
        targetType: rule.targetType === 'proxy_id' ? 'proxy_id' as const : 'country' as const,
      }))
    if (mode !== 'chain' && rules.some(rule => rule.targetType === 'proxy_id' && ruleProxyIds(rule).length === 0)) {
      toast.error('指定代理节点的规则必须选择节点')
      return
    }
    if (mode !== 'chain' && rules.some(rule => rule.targetType === 'country' && splitLocationValues(rule.country).length === 0)) {
      toast.error('指定国家/地区的规则必须填写国家代码或名称')
      return
    }
    if (mode !== 'chain' && editing.defaultTargetType === 'proxy_id' && !editing.defaultProxyId) {
      toast.error('默认策略必须选择代理节点')
      return
    }
    if (mode !== 'chain' && editing.defaultTargetType === 'country' && splitLocationValues(editing.defaultCountry).length === 0) {
      toast.error('默认策略必须填写国家代码或名称')
      return
    }
    setSaving(true)
    try {
      const nextRoute: BrowserProxyRoute = mode === 'chain'
        ? {
            ...editing,
            mode: 'chain',
            routeName: editing.routeName.trim(),
            chain: {
              frontTargetType: editing.chain?.frontTargetType === 'country' ? 'country' : 'proxy_id',
              frontProxyIds: editing.chain?.frontTargetType === 'country' ? [] : [...(editing.chain?.frontProxyIds || [])],
              frontCountry: editing.chain?.frontTargetType === 'country' ? joinLocationValues(splitLocationValues(editing.chain?.frontCountry)) : '',
              finalProxyId: editing.chain?.finalProxyId || '',
            },
            defaultTargetType: 'direct',
            defaultProxyId: '',
            defaultCountry: '',
            defaultFallbackCountry: '',
            rules: [],
          }
        : {
            ...editing,
            mode,
            chain: mode === 'hybrid' ? {
              frontTargetType: editing.chain?.frontTargetType === 'country' ? 'country' : 'proxy_id',
              frontProxyIds: editing.chain?.frontTargetType === 'country' ? [] : [...(editing.chain?.frontProxyIds || [])],
              frontCountry: editing.chain?.frontTargetType === 'country' ? joinLocationValues(splitLocationValues(editing.chain?.frontCountry)) : '',
              finalProxyId: '',
            } : undefined,
            routeName: editing.routeName.trim(),
            defaultCountry: joinLocationValues(splitLocationValues(editing.defaultCountry)),
            defaultFallbackCountry: joinLocationValues(splitLocationValues(editing.defaultFallbackCountry)),
            rules: rules.map(rule => ({
              ...rule,
              pattern: normalizeRulePatterns(rule.pattern),
              proxyId: ruleProxyIds(rule)[0] || '',
              proxyIds: rule.targetType === 'proxy_id' ? ruleProxyIds(rule) : [],
              country: joinLocationValues(splitLocationValues(rule.country)),
              fallbackCountry: joinLocationValues(splitLocationValues(rule.fallbackCountry)),
            })),
          }
      const nextRoutes = editing.routeId
        ? routes.map(route => route.routeId === editing.routeId ? nextRoute : route)
        : [...routes, nextRoute]
      await saveBrowserProxyRoutes(nextRoutes)
      setRoutes(await fetchBrowserProxyRoutes())
      setEditing(null)
      toast.success('代理路由已保存')
    } catch (error: unknown) {
      toast.error(resolveActionErrorMessage(error, '代理路由保存失败'))
    } finally {
      setSaving(false)
    }
  }

  const handleDelete = async () => {
    if (!deleting) return
    try {
      await deleteBrowserProxyRoute(deleting.routeId)
      setRoutes(current => current.filter(route => route.routeId !== deleting.routeId))
      toast.success('代理路由已删除，关联实例保留缺失绑定提示')
    } catch (error: unknown) {
      toast.error(resolveActionErrorMessage(error, '代理路由删除失败'))
    } finally {
      setDeleting(null)
    }
  }

  const handleExportRoutes = async () => {
    setTransferAction('export')
    try {
      const latestRoutes = await fetchBrowserProxyRoutes()
      setRoutes(latestRoutes)
      if (latestRoutes.length === 0) {
        toast.info('当前没有可导出的代理路由')
        return
      }
      downloadTextFile(
        proxyRouteExportFilename(),
        serializeProxyRoutes(latestRoutes),
        'application/json;charset=utf-8',
      )
      toast.success(`已导出 ${latestRoutes.length} 条代理路由`)
    } catch (error: unknown) {
      toast.error(resolveActionErrorMessage(error, '代理路由导出失败'))
    } finally {
      setTransferAction(null)
    }
  }

  const handleImportFile = async (event: ChangeEvent<HTMLInputElement>) => {
    const file = event.currentTarget.files?.[0]
    event.currentTarget.value = ''
    if (!file) return
    if (file.size > 5 * 1024 * 1024) {
      toast.error('代理路由导入文件不能超过 5 MB')
      return
    }
    setTransferAction('import')
    try {
      const importedRoutes = parseProxyRouteImport(await file.text())
      const latestRoutes = await fetchBrowserProxyRoutes()
      const mergeResult = mergeProxyRouteImport(latestRoutes, importedRoutes)
      const missingProxyIds = collectMissingProxyRouteIDs(importedRoutes, new Set(proxies.map(proxy => proxy.proxyId)))
      setRoutes(latestRoutes)
      setPendingImport({
        fileName: file.name,
        importedRoutes,
        added: mergeResult.added,
        replaced: mergeResult.replaced,
        missingProxyIds,
      })
    } catch (error: unknown) {
      toast.error(resolveActionErrorMessage(error, '代理路由导入文件解析失败'))
    } finally {
      setTransferAction(null)
    }
  }

  const handleConfirmImport = async () => {
    if (!pendingImport) return
    setTransferAction('import')
    try {
      // 确认时重新读取最新路由，避免导入确认框打开期间其他窗口的修改被覆盖。
      const latestRoutes = await fetchBrowserProxyRoutes()
      const mergeResult = mergeProxyRouteImport(latestRoutes, pendingImport.importedRoutes)
      await saveBrowserProxyRoutes(mergeResult.routes)
      const savedRoutes = await fetchBrowserProxyRoutes()
      setRoutes(savedRoutes)
      setPendingImport(null)
      toast.success(`代理路由导入完成：新增 ${mergeResult.added} 条，覆盖 ${mergeResult.replaced} 条`)
      if (pendingImport.missingProxyIds.length > 0) {
        toast.warning(`有 ${pendingImport.missingProxyIds.length} 个节点引用在当前代理池中不存在，请检查路由健康提示`)
      }
    } catch (error: unknown) {
      toast.error(resolveActionErrorMessage(error, '代理路由导入失败'))
    } finally {
      setTransferAction(null)
    }
  }

  const proxyOptions = useMemo<ProxyOption[]>(() => {
    const statusOrder: Record<HealthStatus, number> = { healthy: 0, untested: 1, failed: 2, missing: 3 }
    const options = proxies
      .filter(proxy => !isDirectProxy(proxy))
      .map(proxy => {
        const health = healthResultForProxy(proxy, ipHealthResults)
        const status = healthStatusForResult(health)
        const baseLabel = formatProxyNodeLabel(proxy, health?.ok ? health : null)
        const label = status === 'healthy' ? baseLabel : `${baseLabel} · ${healthStatusText(status)}`
        return {
          value: proxy.proxyId,
          label,
          title: `${formatProxyNodeTooltip(proxy, health?.ok ? health : null)}${health?.error ? ` · ${health.error}` : ''}${formatHealthUpdatedAt(health) ? ` · ${formatHealthUpdatedAt(health)}` : ''}`,
          status,
          statusText: healthStatusText(status),
        }
      })
      .sort((left, right) => statusOrder[left.status] - statusOrder[right.status] || left.label.localeCompare(right.label))
    const missingDefaultProxyId = editing?.mode === 'chain'
      ? (editing.chain?.finalProxyId || '')
      : editing?.defaultTargetType === 'proxy_id' ? (editing.defaultProxyId || '') : ''
    const missingDefaultProxy = missingDefaultProxyId && !options.some(option => option.value === missingDefaultProxyId)
    return [
      { value: '', label: '请选择代理节点', status: 'healthy', statusText: '请选择' },
      ...(missingDefaultProxy ? [{ value: missingDefaultProxyId, label: `${missingDefaultProxyId} · 节点不存在`, title: '当前路由绑定的节点已不存在，请选择新的健康节点', status: 'missing' as const, statusText: '节点不存在' }] : []),
      ...options,
    ]
  }, [editing, ipHealthResults, proxies])

  const locationOptions = useMemo(() => {
    const options = new Map<string, LocationOption>()
    proxies.forEach(proxy => {
      const result = healthResultForProxy(proxy, ipHealthResults)
      if (!result?.ok) return
      const country = result.country.trim()
      const region = result.region.trim()
      if (country) addLocationOption(options, country, country, '国家', 1)
      if (region) addLocationOption(options, country ? `${country} / ${region}` : region, country ? `${country} / ${region}` : region, '地区', 1)
    })
    return Array.from(options.values()).sort((left, right) => left.label.localeCompare(right.label))
  }, [ipHealthResults, proxies])

  const getLocationValueStatus = useCallback((value: string) => {
    return healthSelectionStatus(locationHealthStats(value, proxies, ipHealthResults))
  }, [ipHealthResults, proxies])

  const routeIssueMap = useMemo(() => {
    const map = new Map<string, RouteHealthIssue[]>()
    routes.forEach(route => map.set(route.routeId, buildRouteHealthIssues(route, proxies, ipHealthResults)))
    return map
  }, [ipHealthResults, proxies, routes])

  const visibleRoutes = useMemo(
    () => routes.filter(route => (route.mode === 'chain' || route.mode === 'hybrid' ? route.mode : 'split') === activeMode),
    [activeMode, routes],
  )

  const editingHealthIssues = useMemo(() => editing?.routeId ? buildRouteHealthIssues(editing, proxies, ipHealthResults) : [], [editing, ipHealthResults, proxies])
  const modeHealthSummaries = useMemo(() => {
    const summaries: Record<RouteMode, { routeCount: number; issues: ModeRouteHealthIssue[] }> = {
      split: { routeCount: 0, issues: [] },
      chain: { routeCount: 0, issues: [] },
      hybrid: { routeCount: 0, issues: [] },
    }
    routes.forEach(route => {
      const mode: RouteMode = route.mode === 'chain' || route.mode === 'hybrid' ? route.mode : 'split'
      summaries[mode].routeCount += 1
      ;(routeIssueMap.get(route.routeId) || [])
        .filter(issue => issue.severity !== 'info')
        .forEach(issue => summaries[mode].issues.push({ route, issue }))
    })
    return summaries
  }, [routeIssueMap, routes])

  const openRouteForHealthIssue = (route: BrowserProxyRoute) => {
    setEditing(normalizeEditableRoute(route, proxies))
  }

  const columns: TableColumn<BrowserProxyRoute>[] = [
    {
      key: 'routeName',
      title: '路由名称',
      width: '260px',
      render: (_, route) => (
        <div className="flex items-center justify-center gap-2 min-w-0">
          {route.mode === 'chain' || route.mode === 'hybrid' ? <Link2 className="w-4 h-4 shrink-0 text-[var(--color-accent)]" /> : <Route className="w-4 h-4 shrink-0 text-[var(--color-accent)]" />}
          <span className="truncate" title={route.routeName}>{route.routeName}</span>
        </div>
      ),
    },
    { key: 'enabled', title: '状态', width: '100px', render: value => value ? <span className="text-[var(--color-success)]">已启用</span> : <span className="text-[var(--color-text-muted)]">已停用</span> },
    { key: 'rules', title: activeMode === 'chain' ? '作用范围' : '域名规则', width: '110px', render: (_, route) => route.mode === 'chain' ? '全部流量' : `${route.rules.length} 条` },
    {
      key: 'defaultTargetType',
      title: activeMode === 'chain' ? '链路' : activeMode === 'hybrid' ? '前置与出口' : '默认策略',
      width: '300px',
      render: (_, route) => {
        if (route.mode === 'split' || !route.mode) return targetSummary(route.defaultTargetType, route.defaultProxyId, route.defaultCountry, proxies, ipHealthResults)
        const front = route.chain?.frontTargetType === 'country'
          ? (route.chain.frontCountry || '未选择前置地区')
          : `${route.chain?.frontProxyIds?.length || 0} 个前置节点`
        const finalProxy = proxies.find(proxy => proxy.proxyId === route.chain?.finalProxyId)
        const finalLabel = route.mode === 'hybrid' ? '按规则选择出口' : finalProxy?.proxyName || route.chain?.finalProxyId || '未选择最终出口'
        return <span className="flex min-w-0 items-center justify-center gap-1.5" title={`${front} → ${finalLabel}`}><span className="truncate">{front}</span><ArrowRight className="h-3.5 w-3.5 shrink-0 text-[var(--color-text-muted)]" /><span className="truncate">{finalLabel}</span></span>
      },
    },
    {
      key: 'health',
      title: '健康状态',
      width: '220px',
      render: (_, route) => {
        const issues = routeIssueMap.get(route.routeId) || []
        const firstIssue = issues[0]
        if (!firstIssue) return <Badge variant="success" size="sm" dot><CheckCircle className="h-3 w-3" />可用</Badge>
        const variant = firstIssue.severity === 'error' ? 'error' : firstIssue.severity === 'warning' ? 'warning' : 'info'
        return (
          <button type="button" className="mx-auto flex min-w-0 items-center justify-center gap-2 text-center" title={firstIssue.message} onClick={() => openRouteForHealthIssue(route)}>
            <Badge variant={variant} size="sm" dot><AlertTriangle className="h-3 w-3" />{firstIssue.severity === 'error' ? '需更换' : firstIssue.severity === 'warning' ? '部分失效' : '待检查'}</Badge>
            <span className="min-w-0 truncate text-xs text-[var(--color-text-muted)]">{firstIssue.message}</span>
          </button>
        )
      },
    },
    {
      key: 'actions',
      title: '操作',
      width: '190px',
      fixed: 'right',
      fixedWidth: true,
      render: (_, route) => (
        <div className="flex items-center justify-center gap-1 whitespace-nowrap">
          <Button size="sm" variant="ghost" onClick={() => setEditing(normalizeEditableRoute(route, proxies))}>
            <Pencil className="w-3.5 h-3.5 mr-1" />编辑
          </Button>
          <Button size="sm" variant="ghost" onClick={() => setDeleting(route)}>
            <Trash2 className="w-3.5 h-3.5 mr-1 text-[var(--color-error)]" />删除
          </Button>
        </div>
      ),
    },
  ]
  const visibleColumns = columns
    .filter(column => visibleColumnKeys.includes(column.key))
    .map(column => ({ ...column, align: column.align || 'center', headerAlign: column.headerAlign || 'center' } as TableColumn<BrowserProxyRoute>))

  return (
    <>
      <div className="flex flex-wrap items-start justify-between gap-3 mb-4">
        <div>
          <div className="flex flex-wrap items-center gap-2">
            {([
              { mode: 'split' as const, label: '路由分流', Icon: Route },
              { mode: 'chain' as const, label: '前置链式代理', Icon: Link2 },
              { mode: 'hybrid' as const, label: '混合模式', Icon: Link2 },
            ]).map(({ mode, label, Icon }) => (
              <div key={mode} className="inline-flex items-center gap-1.5">
                <Button size="sm" variant={activeMode === mode ? 'primary' : 'secondary'} onClick={() => setActiveMode(mode)}>
                  <Icon className="h-4 w-4" />{label}
                </Button>
                <ModeHealthIndicator label={label} routeCount={modeHealthSummaries[mode].routeCount} issues={modeHealthSummaries[mode].issues} />
              </div>
            ))}
          </div>
          <p className="text-xs text-[var(--color-text-muted)] mt-2">{activeMode === 'split' ? '按域名和路径选择不同出口；未命中规则时使用默认策略。' : activeMode === 'chain' ? '全部流量先经过可切换的前置节点，再连接固定最终出口；最终出口不会被静默替换。' : '先按域名和路径选择最终出口，再通过共享前置代理建立链路。'}</p>
        </div>
        <div className="flex flex-wrap items-center justify-end gap-2">
          <input ref={importInputRef} type="file" accept=".json,application/json" className="hidden" onChange={event => void handleImportFile(event)} />
          <Button size="sm" variant="secondary" loading={transferAction === 'import'} disabled={transferAction !== null} onClick={() => importInputRef.current?.click()}>
            <Upload className="w-4 h-4" />导入
          </Button>
          <Button size="sm" variant="secondary" loading={transferAction === 'export'} disabled={transferAction !== null || loading || routes.length === 0} onClick={() => void handleExportRoutes()}>
            <Download className="w-4 h-4" />导出
          </Button>
          <Button size="sm" onClick={() => setEditing(createRoute(activeMode))}>
            <Plus className="w-4 h-4" />{activeMode === 'chain' ? '新建链式代理' : activeMode === 'hybrid' ? '新建混合路由' : '新建路由分流'}
          </Button>
        </div>
      </div>
      <Table
        columns={visibleColumns}
        data={visibleRoutes}
        rowKey="routeId"
        loading={loading}
        emptyText={activeMode === 'chain' ? '暂无前置链式代理，点击右上角新建' : activeMode === 'hybrid' ? '暂无混合路由，点击右上角新建' : '暂无路由分流，点击右上角新建'}
        tableLayout="fixed"
        autoMinWidth
        maxHeight="none"
        className={PROXY_POOL_TABLE_VIEWPORT_CLASS}
      />

      <Modal
        open={!!editing}
        onClose={() => setEditing(null)}
        title={`${editing?.routeId ? '编辑' : '新建'}${editing?.mode === 'chain' ? '前置链式代理' : editing?.mode === 'hybrid' ? '混合模式' : '路由分流'}`}
        width="900px"
        footer={<><Button variant="secondary" onClick={() => setEditing(null)}>取消</Button><Button onClick={() => void handleSave()} loading={saving}>保存路由</Button></>}
      >
        {editing && (
          <div className="space-y-5">
            {editingHealthIssues.length > 0 && (
              <Alert
                type={editingHealthIssues.some(issue => issue.severity === 'error') ? 'error' : editingHealthIssues.some(issue => issue.severity === 'warning') ? 'warning' : 'info'}
                title="路由目标需要关注"
                message={(
                  <div className="space-y-1.5">
                    {editingHealthIssues.map(issue => <p key={`${issue.scope}:${issue.target}`}>{issue.message}</p>)}
                    <p className="text-xs text-[var(--color-text-muted)]">失效的已选国家/地区和节点会保留并标红；下方候选项只显示当前健康检查通过的最新结果，请直接选择新的有效目标。</p>
                  </div>
                )}
              />
            )}
            <div className="grid grid-cols-1 md:grid-cols-[minmax(0,1fr)_auto] gap-4 items-end">
              <FormItem label="路由名称" required hint={editing.mode === 'chain' ? '例如：海外前置 → 英国住宅出口' : editing.mode === 'hybrid' ? '例如：海外前置 + 网站分流' : '例如：社交网站美国节点'}>
                <Input value={editing.routeName} onChange={event => updateEditing({ routeName: event.target.value })} placeholder="请输入路由名称" />
              </FormItem>
              <div className="flex items-center gap-2 pb-2 text-sm text-[var(--color-text-secondary)]">
                <Switch checked={editing.enabled} onChange={enabled => updateEditing({ enabled })} ariaLabel="启用代理路由" />
                启用路由
              </div>
            </div>

            {editing.mode === 'chain' ? (
              <div className="space-y-4">
                <Alert
                  type="info"
                  title="固定出口的两跳链路"
                  message="浏览器 → 前置代理 → 最终出口 → 网站。仅前置候选可按健康状态切换；前置全部不可用或最终出口连接失败时会明确报错并阻断，不会降级为直连。"
                />
                <div className="rounded-lg border border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] p-4 space-y-3">
                  <div>
                    <p className="text-sm font-medium text-[var(--color-text-primary)]">1. 前置代理</p>
                    <p className="mt-1 text-xs text-[var(--color-text-muted)]">负责提供可访问最终节点的海外网络环境；多个候选会按健康状态依次故障切换。</p>
                  </div>
                  <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
                    <FormItem label="选择方式">
                      <ProxySelect
                        value={editing.chain?.frontTargetType || 'proxy_id'}
                        onChange={value => updateChain({ frontTargetType: value as TargetType, frontProxyIds: [], frontCountry: '' })}
                        options={targetOptions}
                      />
                    </FormItem>
                    {editing.chain?.frontTargetType === 'country' ? (
                      <FormItem label="前置国家/地区">
                        <LocationMultiSelect value={editing.chain.frontCountry} options={locationOptions} getValueStatus={getLocationValueStatus} onChange={frontCountry => updateChain({ frontCountry })} placeholder="选择一个或多个前置国家/地区" />
                      </FormItem>
                    ) : (
                      <FormItem label="前置节点（可多选）">
                        <ProxyMultiSelect
                          value={editing.chain?.frontProxyIds || []}
                          options={proxyOptions.slice(1).filter(option => option.value !== editing.chain?.finalProxyId)}
                          onChange={frontProxyIds => updateChain({ frontProxyIds })}
                          placeholder="选择一个或多个健康前置节点"
                        />
                      </FormItem>
                    )}
                  </div>
                </div>

                <div className="flex items-center justify-center gap-2 text-xs font-medium text-[var(--color-text-muted)]">
                  <span>前置代理</span><ArrowRight className="h-4 w-4 text-[var(--color-accent)]" /><span>固定最终出口</span>
                </div>

                <div className="rounded-lg border border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] p-4 space-y-3">
                  <div>
                    <p className="text-sm font-medium text-[var(--color-text-primary)]">2. 最终出口节点</p>
                    <p className="mt-1 text-xs text-[var(--color-text-muted)]">网站看到的是该节点的出口 IP。支持已导入的 HTTP、HTTPS、SOCKS5、订阅及复杂协议节点。</p>
                  </div>
                  <FormItem label="固定最终出口" required hint="最终出口不会因健康状态或连接失败而自动换成其他节点">
                    <ProxySelect
                      value={editing.chain?.finalProxyId || ''}
                      onChange={finalProxyId => updateChain({ finalProxyId, frontProxyIds: (editing.chain?.frontProxyIds || []).filter(id => id !== finalProxyId) })}
                      options={proxyOptions.filter(option => !editing.chain?.frontProxyIds?.includes(option.value))}
                      searchable
                      searchPlaceholder="搜索最终出口节点"
                    />
                  </FormItem>
                  <p className="text-[11px] text-[var(--color-text-muted)]">最终节点可能只能通过前置网络访问，因此这里不会仅凭“直连健康检查失败”自动剥夺选择；实际请求时会验证完整链路并返回明确错误。</p>
                </div>
              </div>
            ) : (
              <>
            {editing.mode === 'hybrid' && (
              <div className="space-y-4">
                <Alert
                  type="info"
                  title="前置代理与路由分流组合"
                  message="浏览器先按网站规则选出最终出口，再通过下方共享前置代理连接该出口。前置候选全部不可用时会明确报错，不会绕过前置代理。"
                />
                <div className="rounded-lg border border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] p-4 space-y-3">
                  <div>
                    <p className="text-sm font-medium text-[var(--color-text-primary)]">1. 共享前置代理</p>
                    <p className="mt-1 text-xs text-[var(--color-text-muted)]">所有非直连的默认策略和网站规则都会通过这组前置候选建立链路。</p>
                  </div>
                  <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
                    <FormItem label="选择方式">
                      <ProxySelect
                        value={editing.chain?.frontTargetType || 'proxy_id'}
                        onChange={value => updateChain({ frontTargetType: value as TargetType, frontProxyIds: [], frontCountry: '' })}
                        options={targetOptions}
                      />
                    </FormItem>
                    {editing.chain?.frontTargetType === 'country' ? (
                      <FormItem label="前置国家/地区">
                        <LocationMultiSelect value={editing.chain.frontCountry} options={locationOptions} getValueStatus={getLocationValueStatus} onChange={frontCountry => updateChain({ frontCountry })} placeholder="选择一个或多个前置国家/地区" />
                      </FormItem>
                    ) : (
                      <FormItem label="前置节点（可多选）">
                        <ProxyMultiSelect value={editing.chain?.frontProxyIds || []} options={proxyOptions.slice(1)} onChange={frontProxyIds => updateChain({ frontProxyIds })} placeholder="选择一个或多个健康前置节点" />
                      </FormItem>
                    )}
                  </div>
                </div>
                <div className="flex items-center justify-center gap-2 text-xs font-medium text-[var(--color-text-muted)]">
                  <span>网站规则选择出口</span><ArrowRight className="h-4 w-4 text-[var(--color-accent)]" /><span>通过共享前置建立链路</span>
                </div>
                <p className="text-xs font-medium text-[var(--color-text-primary)]">2. 最终出口分流规则</p>
              </div>
            )}
            <div className="rounded-lg border border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] p-4 space-y-3">
              <div>
                <p className="text-sm font-medium text-[var(--color-text-primary)]">默认策略</p>
                <p className="text-xs text-[var(--color-text-muted)] mt-1">没有命中域名规则时使用；请选择代理节点或国家/地区策略。</p>
              </div>
              <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
                <ProxySelect value={editing.defaultTargetType} onChange={value => handleDefaultTargetTypeChange(value as TargetType)} options={targetOptions} />
                {editing.defaultTargetType === 'proxy_id' && (
                  <>
                    <ProxySelect value={editing.defaultProxyId || ''} onChange={defaultProxyId => updateEditing({ defaultProxyId })} options={proxyOptions} searchable searchPlaceholder="搜索默认代理节点" />
                    <FormItem className="md:col-span-2" label="失效替换国家与地区 (可选)">
                      <LocationMultiSelect value={editing.defaultFallbackCountry} options={locationOptions} getValueStatus={getLocationValueStatus} helperText="可多选；候选项会随最新健康检查更新，留空时使用原节点最近一次健康国家与地区" onChange={defaultFallbackCountry => updateEditing({ defaultFallbackCountry })} placeholder="选择或输入替换国家/地区" />
                    </FormItem>
                  </>
                )}
                {editing.defaultTargetType === 'country' && <LocationMultiSelect value={editing.defaultCountry} options={locationOptions} getValueStatus={getLocationValueStatus} helperText="当前列表只显示健康节点的最新国家/地区；失效的已选值会保留并标红。" onChange={defaultCountry => updateEditing({ defaultCountry })} placeholder="选择或输入国家/地区，例如 US" />}
              </div>
              <p className="text-[11px] text-[var(--color-text-muted)]">当前有效国家/地区：{locationOptions.length > 0 ? locationOptions.slice(0, 10).map(option => `${option.label}（${option.healthyCount}）`).join('、') : '暂无健康节点，请先执行 IP 健康检查'}</p>
            </div>

            <div className="space-y-3">
              <div className="flex items-center justify-between">
                <div>
                  <p className="text-sm font-medium text-[var(--color-text-primary)]">网站规则</p>
                  <p className="text-xs text-[var(--color-text-muted)] mt-1">支持逗号分隔多个域名、通配符和带路径的请求地址；规则按最具体匹配优先。</p>
                </div>
                <Button size="sm" variant="secondary" onClick={() => setEditing(current => current ? { ...current, rules: [...current.rules, createRule()] } : current)}>
                  <Plus className="w-3.5 h-3.5 mr-1" />添加规则
                </Button>
              </div>
              {editing.rules.map((rule, index) => (
                <div key={rule.ruleId} className="rounded-lg border border-[var(--color-border-default)] p-3 space-y-3">
                  <div className="grid grid-cols-1 md:grid-cols-[minmax(0,1.2fr)_minmax(0,0.8fr)_auto] gap-2 items-end">
                    <FormItem label={<span className="inline-flex items-center gap-1">域名模式 <PatternHelp /></span>}>
                      <Input value={rule.pattern} onChange={event => updateRule(index, { pattern: event.target.value })} placeholder="例如 api.example.com, *.example.com/v1/*" />
                    </FormItem>
                    <FormItem label="目标类型">
                      <ProxySelect value={rule.targetType} onChange={value => handleTargetTypeChange(index, value as TargetType)} options={targetOptions} />
                    </FormItem>
                    <div className="flex items-center gap-2 pb-1">
                      <Switch checked={rule.enabled} onChange={enabled => updateRule(index, { enabled })} ariaLabel="启用域名规则" />
                      <Button size="sm" variant="ghost" onClick={() => setEditing(current => current ? { ...current, rules: current.rules.filter((_, ruleIndex) => ruleIndex !== index) } : current)} title="删除规则">
                        <Trash2 className="w-4 h-4 text-[var(--color-error)]" />
                      </Button>
                    </div>
                  </div>
                  {rule.targetType === 'proxy_id' && (
                    <div className="grid grid-cols-1 md:grid-cols-2 gap-2">
                      <FormItem label="代理节点（可多选）">
                        <ProxyMultiSelect
                          value={ruleProxyIds(rule)}
                          options={proxyOptions.slice(1)}
                          onChange={proxyIds => updateRule(index, { proxyIds, proxyId: proxyIds[0] || '' })}
                          placeholder="选择一个或多个代理节点"
                        />
                      </FormItem>
                      <FormItem label="失效替换国家与地区 (可选)">
                        <LocationMultiSelect value={rule.fallbackCountry} options={locationOptions} getValueStatus={getLocationValueStatus} helperText="可多选；候选项会随最新健康检查更新，留空时使用原节点最近一次健康国家与地区" onChange={fallbackCountry => updateRule(index, { fallbackCountry })} placeholder="选择或输入替换国家/地区" />
                      </FormItem>
                    </div>
                  )}
                  {rule.targetType === 'country' && (
                    <FormItem label="国家/地区" hint="可多选；候选项来自最新 IP 健康检查，失效的已选地区会明确提示">
                      <LocationMultiSelect value={rule.country} options={locationOptions} getValueStatus={getLocationValueStatus} onChange={country => updateRule(index, { country })} placeholder="选择或输入国家/地区" />
                    </FormItem>
                  )}
                </div>
              ))}
              {editing.rules.length === 0 && <p className="text-sm text-[var(--color-text-muted)] py-4 text-center">暂无网站规则，将使用默认策略。</p>}
            </div>
              </>
            )}
          </div>
        )}
      </Modal>

      <ConfirmModal
        open={!!deleting}
        onClose={() => setDeleting(null)}
        onConfirm={() => void handleDelete()}
        title="删除代理路由"
        content={`确定删除「${deleting?.routeName || ''}」吗？${deletionImpact} 已绑定的实例会保留路由配置，并在启动时提示路由缺失，请重新选择可用路由。`}
        confirmText="删除"
        danger
      />

      <Modal
        open={!!pendingImport}
        onClose={() => { if (transferAction !== 'import') setPendingImport(null) }}
        title="导入代理路由"
        width="520px"
        footer={(
          <>
            <Button variant="secondary" disabled={transferAction === 'import'} onClick={() => setPendingImport(null)}>取消</Button>
            <Button loading={transferAction === 'import'} onClick={() => void handleConfirmImport()}>确认导入</Button>
          </>
        )}
      >
        {pendingImport && (
          <div className="space-y-4 text-sm text-[var(--color-text-secondary)]">
            <div className="rounded-lg border border-[var(--color-border-default)] bg-[var(--color-bg-muted)] p-3">
              <p className="truncate font-medium text-[var(--color-text-primary)]" title={pendingImport.fileName}>{pendingImport.fileName}</p>
              <p className="mt-1 text-xs text-[var(--color-text-muted)]">共 {pendingImport.importedRoutes.length} 条：新增 {pendingImport.added} 条，覆盖同 ID 路由 {pendingImport.replaced} 条。</p>
            </div>
            <p>未出现在导入文件中的现有路由会保留；同一 routeId 的路由会使用导入内容覆盖。</p>
            {pendingImport.missingProxyIds.length > 0 && (
              <Alert
                type="warning"
                title={`有 ${pendingImport.missingProxyIds.length} 个节点引用不存在`}
                message={<p className="break-all text-xs">{pendingImport.missingProxyIds.slice(0, 12).join('、')}{pendingImport.missingProxyIds.length > 12 ? '……' : ''}<br />路由仍会导入，并在健康状态中提示更换节点。</p>}
              />
            )}
          </div>
        )}
      </Modal>
    </>
  )
}
