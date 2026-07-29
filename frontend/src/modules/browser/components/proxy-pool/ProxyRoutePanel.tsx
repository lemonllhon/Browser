import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { Check, ChevronDown, HelpCircle, Pencil, Plus, Route, Trash2, X } from 'lucide-react'
import { Button, ConfirmModal, FormItem, Input, Modal, Select, Switch, Table, toast } from '../../../../shared/components'
import { deleteBrowserProxyRoute, fetchBrowserProxyRoutes, saveBrowserProxyRoutes } from '../../api'
import type { BrowserProxy, BrowserProxyRoute, BrowserProxyRouteRule, ProxyIPHealthResult } from '../../types'
import type { TableColumn } from '../../../../shared/components/Table'
import { resolveActionErrorMessage } from '../../utils/actionErrors'
import { formatProxyNodeLabel, formatProxyNodeTooltip, parseProxyIPHealth } from '../../utils/proxyDisplay'

type TargetType = 'proxy_id' | 'country'

interface LocationOption {
  value: string
  label: string
  kind: '国家' | '地区'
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

function createRoute(): BrowserProxyRoute {
  return {
    routeId: '',
    routeName: '',
    enabled: true,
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

function addLocationOption(options: Map<string, LocationOption>, value: string, label: string, kind: LocationOption['kind']) {
  const normalizedValue = value.trim()
  if (!normalizedValue) return
  const key = normalizedValue.toLocaleLowerCase()
  if (!options.has(key)) {
    options.set(key, { value: normalizedValue, label: label.trim() || normalizedValue, kind })
  }
}

interface LocationMultiSelectProps {
  value?: string
  options: LocationOption[]
  placeholder: string
  helperText?: string
  onChange: (value: string) => void
}

function LocationMultiSelect({ value, options, placeholder, helperText, onChange }: LocationMultiSelectProps) {
  const rootRef = useRef<HTMLDivElement>(null)
  const [open, setOpen] = useState(false)
  const [query, setQuery] = useState('')
  const selectedValues = useMemo(() => splitLocationValues(value), [value])
  const selectedKeys = useMemo(() => new Set(selectedValues.map(item => item.toLocaleLowerCase())), [selectedValues])
  const visibleOptions = useMemo(() => {
    const keyword = query.trim().toLocaleLowerCase()
    return options.filter(option => {
      if (selectedKeys.has(option.value.toLocaleLowerCase())) return false
      if (!keyword) return true
      return `${option.label} ${option.value} ${option.kind}`.toLocaleLowerCase().includes(keyword)
    })
  }, [options, query, selectedKeys])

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

  return (
    <div ref={rootRef} className="relative">
      <div
        role="combobox"
        aria-expanded={open}
        aria-haspopup="listbox"
        className="min-h-9 w-full cursor-text rounded-lg border border-[var(--color-border-default)] bg-[var(--color-bg-surface)] px-2 py-1.5 text-sm text-[var(--color-text-primary)] shadow-[var(--shadow-sm)] transition-colors focus-within:border-[var(--color-border-strong)] focus-within:ring-1 focus-within:ring-[var(--color-border-strong)]"
        onClick={() => setOpen(true)}
      >
        <div className="flex min-h-6 flex-wrap items-center gap-1">
          {selectedValues.map(selected => {
            const option = options.find(item => item.value.toLocaleLowerCase() === selected.toLocaleLowerCase())
            return (
              <span key={selected} className="inline-flex max-w-full items-center gap-1 rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-muted)] px-2 py-0.5 text-xs text-[var(--color-text-primary)]">
                <span className="truncate" title={option?.label || selected}>{option?.label || selected}</span>
                <button type="button" aria-label={`移除 ${option?.label || selected}`} className="shrink-0 rounded-sm bg-transparent p-0.5 text-[var(--color-text-muted)] transition-colors hover:bg-[var(--color-bg-surface)] hover:text-[var(--color-error)] focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-[var(--color-accent)]" onClick={event => { event.stopPropagation(); removeValue(selected) }}>
                  <X className="h-3 w-3" />
                </button>
              </span>
            )
          })}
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
            placeholder={selectedValues.length === 0 ? placeholder : '继续输入或选择'}
            className="min-w-[120px] flex-1 appearance-none border-0 bg-transparent px-1 py-0.5 text-sm leading-6 text-[var(--color-text-primary)] outline-none ring-0 caret-[var(--color-accent)] placeholder:text-[var(--color-text-muted)] focus:outline-none focus:ring-0"
            aria-label={placeholder}
            style={{ colorScheme: 'normal' }}
          />
          <ChevronDown className={`h-4 w-4 shrink-0 text-[var(--color-text-muted)] transition-transform ${open ? 'rotate-180' : ''}`} />
        </div>
      </div>
      {open && (
        <div className="absolute left-0 right-0 z-50 mt-1 overflow-hidden rounded-lg border border-[var(--color-border-strong)] bg-[var(--color-bg-elevated)] text-[var(--color-text-primary)] shadow-[var(--shadow-lg)]">
          <div className="max-h-52 overflow-y-auto bg-[var(--color-bg-elevated)] p-1" role="listbox" aria-multiselectable="true">
            {visibleOptions.map(option => (
              <button
                key={`${option.kind}:${option.value}`}
                type="button"
                role="option"
                aria-selected={false}
                className="flex w-full items-center justify-between gap-3 rounded-md border-0 bg-transparent px-2.5 py-2 text-left text-sm text-[var(--color-text-secondary)] transition-colors hover:bg-[var(--color-bg-muted)] hover:text-[var(--color-text-primary)] focus-visible:bg-[var(--color-bg-muted)] focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-inset focus-visible:ring-[var(--color-accent)]"
                onClick={() => addValues(option.value)}
              >
                <span className="min-w-0 truncate"><span className="mr-2 text-xs text-[var(--color-text-muted)]">{option.kind}</span>{option.label}</span>
                <Check className="h-4 w-4 shrink-0 text-[var(--color-accent)]" />
              </button>
            ))}
            {query.trim() && !selectedKeys.has(query.trim().toLocaleLowerCase()) && (
              <button type="button" className="flex w-full items-center gap-2 rounded-md border-0 bg-transparent px-2.5 py-2 text-left text-sm text-[var(--color-accent)] transition-colors hover:bg-[var(--color-bg-muted)] focus-visible:bg-[var(--color-bg-muted)] focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-inset focus-visible:ring-[var(--color-accent)]" onClick={() => addValues(query)}>
                <Plus className="h-4 w-4" />使用自定义值“{query.trim()}”
              </button>
            )}
            {visibleOptions.length === 0 && !query.trim() && <p className="px-2.5 py-3 text-xs text-[var(--color-text-muted)]">暂无健康检查结果，可直接输入国家代码或地区</p>}
          </div>
          <div className="border-t border-[var(--color-border-default)] px-2.5 py-2 text-[11px] text-[var(--color-text-muted)]">
            {helperText || '候选项来自已完成的 IP 健康检查；支持输入自定义值，多个值按任意一个匹配。'}
          </div>
        </div>
      )}
    </div>
  )
}

interface ProxyMultiSelectProps {
  value?: string[]
  options: { value: string; label: string; title?: string }[]
  placeholder: string
  onChange: (value: string[]) => void
}

function ProxyMultiSelect({ value, options, placeholder, onChange }: ProxyMultiSelectProps) {
  const rootRef = useRef<HTMLDivElement>(null)
  const [open, setOpen] = useState(false)
  const [query, setQuery] = useState('')
  const selectedValues = useMemo(() => Array.from(new Set((value || []).map(item => item.trim()).filter(Boolean))), [value])
  const selectedKeys = useMemo(() => new Set(selectedValues.map(item => item.toLowerCase())), [selectedValues])
  const visibleOptions = useMemo(() => {
    const keyword = query.trim().toLowerCase()
    return options.filter(option => !selectedKeys.has(option.value.toLowerCase()) && (!keyword || option.label.toLowerCase().includes(keyword)))
  }, [options, query, selectedKeys])

  useEffect(() => {
    if (!open) return
    const handlePointerDown = (event: PointerEvent) => {
      if (!rootRef.current?.contains(event.target as Node)) setOpen(false)
    }
    document.addEventListener('pointerdown', handlePointerDown)
    return () => document.removeEventListener('pointerdown', handlePointerDown)
  }, [open])

  const addValue = (proxyId: string) => {
    if (!selectedKeys.has(proxyId.toLowerCase())) onChange([...selectedValues, proxyId])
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
        <div className="flex min-h-6 flex-wrap items-center gap-1">
          {selectedValues.map(selected => {
            const option = options.find(item => item.value.toLowerCase() === selected.toLowerCase())
            return (
              <span key={selected} className="inline-flex max-w-full items-center gap-1 rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-muted)] px-2 py-0.5 text-xs text-[var(--color-text-primary)]">
                <span className="truncate" title={option?.title || option?.label || selected}>{option?.label || selected}</span>
                <button type="button" aria-label={`移除 ${option?.label || selected}`} className="shrink-0 rounded-sm bg-transparent p-0.5 text-[var(--color-text-muted)] transition-colors hover:bg-[var(--color-bg-surface)] hover:text-[var(--color-error)] focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-[var(--color-accent)]" onClick={event => { event.stopPropagation(); onChange(selectedValues.filter(item => item !== selected)) }}>
                  <X className="h-3 w-3" />
                </button>
              </span>
            )
          })}
          <input
            value={query}
            onChange={event => { setQuery(event.target.value); setOpen(true) }}
            onKeyDown={event => {
              if (event.key === 'Escape') setOpen(false)
              if (event.key === 'Backspace' && !query && selectedValues.length > 0) onChange(selectedValues.slice(0, -1))
            }}
            placeholder={selectedValues.length === 0 ? placeholder : '继续输入或选择'}
            className="min-w-[150px] flex-1 appearance-none border-0 bg-transparent px-1 py-0.5 text-sm leading-6 text-[var(--color-text-primary)] outline-none ring-0 caret-[var(--color-accent)] placeholder:text-[var(--color-text-muted)] focus:outline-none focus:ring-0"
            aria-label={placeholder}
          />
          <ChevronDown className={`h-4 w-4 shrink-0 text-[var(--color-text-muted)] transition-transform ${open ? 'rotate-180' : ''}`} />
        </div>
      </div>
      {open && (
        <div className="absolute left-0 right-0 z-50 mt-1 overflow-hidden rounded-lg border border-[var(--color-border-strong)] bg-[var(--color-bg-elevated)] text-[var(--color-text-primary)] shadow-[var(--shadow-lg)]">
          <div className="max-h-56 overflow-y-auto bg-[var(--color-bg-elevated)] p-1" role="listbox" aria-multiselectable="true">
            {visibleOptions.map(option => (
              <button key={option.value} type="button" role="option" aria-selected={false} className="flex w-full items-center justify-between gap-3 rounded-md border-0 bg-transparent px-2.5 py-2 text-left text-sm text-[var(--color-text-secondary)] transition-colors hover:bg-[var(--color-bg-muted)] hover:text-[var(--color-text-primary)] focus-visible:bg-[var(--color-bg-muted)] focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-inset focus-visible:ring-[var(--color-accent)]" onClick={() => addValue(option.value)}>
                <span className="min-w-0 truncate" title={option.title || option.label}>{option.label}</span>
                <Check className="h-4 w-4 shrink-0 text-[var(--color-accent)]" />
              </button>
            ))}
            {visibleOptions.length === 0 && <p className="px-2.5 py-3 text-xs text-[var(--color-text-muted)]">暂无可选代理节点，请先完成代理节点健康检查。</p>}
          </div>
          <div className="border-t border-[var(--color-border-default)] px-2.5 py-2 text-[11px] text-[var(--color-text-muted)]">可多选；节点按 IP 健康检查结果显示真实出口 IP 和地区。</div>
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

function normalizeEditableRoute(route: BrowserProxyRoute, proxies: BrowserProxy[]): BrowserProxyRoute {
  const selectableProxies = proxies.filter(proxy => !isDirectProxy(proxy))
  const selectableProxyIds = new Set(selectableProxies.map(proxy => proxy.proxyId))
  const defaultProxyId = route.defaultProxyId?.trim() || ''
  const hasValidDefaultProxy = selectableProxyIds.has(defaultProxyId)
  const defaultTargetType: TargetType = route.defaultTargetType === 'proxy_id' && hasValidDefaultProxy
    ? 'proxy_id'
    : route.defaultTargetType === 'country'
      ? 'country'
      : selectableProxies.length > 0 ? 'proxy_id' : 'country'

  const rules = route.rules
    .filter(rule => rule.targetType !== 'direct')
    .map(rule => {
      const targetType: TargetType = rule.targetType === 'proxy_id' ? 'proxy_id' : 'country'
      const proxyIds = targetType === 'proxy_id'
        ? ruleProxyIds(rule).filter(proxyId => selectableProxyIds.has(proxyId))
        : []
      return { ...rule, targetType, proxyId: proxyIds[0] || '', proxyIds }
    })
    .filter(rule => rule.targetType !== 'proxy_id' || rule.proxyIds.length > 0)

  return {
    ...route,
    defaultTargetType,
    defaultProxyId: defaultTargetType === 'proxy_id'
      ? (hasValidDefaultProxy ? defaultProxyId : selectableProxies[0]?.proxyId || '')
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
    return <span className="block min-w-0 truncate" title={formatProxyNodeTooltip(proxy, ipHealthResults[proxy.proxyId])}>{formatProxyNodeLabel(proxy, ipHealthResults[proxy.proxyId])}</span>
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
        className="inline-flex h-4 w-4 items-center justify-center rounded-full text-[var(--color-text-muted)] transition-colors hover:text-[var(--color-accent)] focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-[var(--color-accent)]"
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
}

export function ProxyRoutePanel({ proxies, ipHealthResults = {} }: ProxyRoutePanelProps) {
  const [routes, setRoutes] = useState<BrowserProxyRoute[]>([])
  const [loading, setLoading] = useState(true)
  const [editing, setEditing] = useState<BrowserProxyRoute | null>(null)
  const [saving, setSaving] = useState(false)
  const [deleting, setDeleting] = useState<BrowserProxyRoute | null>(null)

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

  const handleSave = async () => {
    if (!editing) return
    if (!editing.routeName.trim()) {
      toast.error('请输入路由名称')
      return
    }
    if (editing.defaultTargetType !== 'proxy_id' && editing.defaultTargetType !== 'country') {
      toast.error('请选择默认代理节点或国家/地区策略')
      return
    }
    const rules = editing.rules
      .filter(rule => rule.pattern.trim() && rule.targetType !== 'direct')
      .map(rule => ({
        ...rule,
        targetType: rule.targetType === 'proxy_id' ? 'proxy_id' as const : 'country' as const,
      }))
    if (rules.some(rule => rule.targetType === 'proxy_id' && ruleProxyIds(rule).length === 0)) {
      toast.error('指定代理节点的规则必须选择节点')
      return
    }
    if (rules.some(rule => rule.targetType === 'country' && splitLocationValues(rule.country).length === 0)) {
      toast.error('指定国家/地区的规则必须填写国家代码或名称')
      return
    }
    if (editing.defaultTargetType === 'proxy_id' && !editing.defaultProxyId) {
      toast.error('默认策略必须选择代理节点')
      return
    }
    if (editing.defaultTargetType === 'country' && splitLocationValues(editing.defaultCountry).length === 0) {
      toast.error('默认策略必须填写国家代码或名称')
      return
    }
    setSaving(true)
    try {
      const nextRoute: BrowserProxyRoute = {
        ...editing,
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
      toast.success('代理路由已删除，绑定实例已解除')
    } catch (error: unknown) {
      toast.error(resolveActionErrorMessage(error, '代理路由删除失败'))
    } finally {
      setDeleting(null)
    }
  }

  const proxyOptions = useMemo(() => [
    { value: '', label: '请选择代理节点' },
    ...proxies
      .filter(proxy => !isDirectProxy(proxy))
      .map(proxy => ({
        value: proxy.proxyId,
        label: formatProxyNodeLabel(proxy, ipHealthResults[proxy.proxyId]),
        title: formatProxyNodeTooltip(proxy, ipHealthResults[proxy.proxyId]),
      })),
  ], [ipHealthResults, proxies])

  const locationOptions = useMemo(() => {
    const healthByProxy = new Map<string, ProxyIPHealthResult>()
    Object.entries(ipHealthResults).forEach(([proxyId, result]) => {
      if (result?.ok) healthByProxy.set(proxyId, result)
    })
    proxies.forEach(proxy => {
      const result = parseProxyIPHealth(proxy, ipHealthResults[proxy.proxyId])
      if (result?.ok && !healthByProxy.has(proxy.proxyId)) healthByProxy.set(proxy.proxyId, result)
    })

    const options = new Map<string, LocationOption>()
    healthByProxy.forEach(result => {
      const country = result.country.trim()
      const region = result.region.trim()
      if (country) addLocationOption(options, country, country, '国家')
      if (region) addLocationOption(options, country ? `${country} / ${region}` : region, country ? `${country} / ${region}` : region, '地区')
    })
    return Array.from(options.values()).sort((left, right) => left.label.localeCompare(right.label))
  }, [ipHealthResults, proxies])

  const columns: TableColumn<BrowserProxyRoute>[] = [
    {
      key: 'routeName',
      title: '路由名称',
      width: '260px',
      render: (_, route) => (
        <div className="flex items-center gap-2 min-w-0">
          <Route className="w-4 h-4 shrink-0 text-[var(--color-accent)]" />
          <span className="truncate" title={route.routeName}>{route.routeName}</span>
        </div>
      ),
    },
    { key: 'enabled', title: '状态', width: '100px', render: value => value ? <span className="text-[var(--color-success)]">已启用</span> : <span className="text-[var(--color-text-muted)]">已停用</span> },
    { key: 'rules', title: '域名规则', width: '110px', render: (_, route) => `${route.rules.length} 条` },
    { key: 'defaultTargetType', title: '默认策略', width: '240px', render: (_, route) => targetSummary(route.defaultTargetType, route.defaultProxyId, route.defaultCountry, proxies, ipHealthResults) },
    {
      key: 'actions',
      title: '操作',
      width: '190px',
      render: (_, route) => (
        <div className="flex items-center justify-end gap-1 whitespace-nowrap">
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

  return (
    <>
      <div className="flex items-start justify-between gap-3 mb-4">
        <div>
          <p className="text-sm font-medium text-[var(--color-text-primary)]">按网站分流代理</p>
          <p className="text-xs text-[var(--color-text-muted)] mt-1">绑定到实例后，浏览器通过本地路由代理按域名选择节点；指定节点失效时会优先切换到已选择国家/地区的健康节点。</p>
        </div>
        <Button size="sm" onClick={() => setEditing(createRoute())}>
          <Plus className="w-4 h-4 mr-1" />新建路由
        </Button>
      </div>
      <Table
        columns={columns}
        data={routes}
        rowKey="routeId"
        loading={loading}
        emptyText="暂无代理路由，点击右上角新建"
        tableLayout="fixed"
        tableMinWidth="900px"
      />

      <Modal
        open={!!editing}
        onClose={() => setEditing(null)}
        title={editing?.routeId ? '编辑代理路由' : '新建代理路由'}
        width="900px"
        footer={<><Button variant="secondary" onClick={() => setEditing(null)}>取消</Button><Button onClick={() => void handleSave()} loading={saving}>保存路由</Button></>}
      >
        {editing && (
          <div className="space-y-5">
            <div className="grid grid-cols-1 md:grid-cols-[minmax(0,1fr)_auto] gap-4 items-end">
              <FormItem label="路由名称" required hint="例如：社交网站美国节点">
                <Input value={editing.routeName} onChange={event => updateEditing({ routeName: event.target.value })} placeholder="请输入路由名称" />
              </FormItem>
              <div className="flex items-center gap-2 pb-2 text-sm text-[var(--color-text-secondary)]">
                <Switch checked={editing.enabled} onChange={enabled => updateEditing({ enabled })} ariaLabel="启用代理路由" />
                启用路由
              </div>
            </div>

            <div className="rounded-lg border border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] p-4 space-y-3">
              <div>
                <p className="text-sm font-medium text-[var(--color-text-primary)]">默认策略</p>
                <p className="text-xs text-[var(--color-text-muted)] mt-1">没有命中域名规则时使用；请选择代理节点或国家/地区策略。</p>
              </div>
              <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
                <Select value={editing.defaultTargetType} onChange={event => handleDefaultTargetTypeChange(event.target.value as TargetType)} options={targetOptions} />
                {editing.defaultTargetType === 'proxy_id' && (
                  <>
                    <Select value={editing.defaultProxyId || ''} onChange={event => updateEditing({ defaultProxyId: event.target.value })} options={proxyOptions} />
                    <FormItem className="md:col-span-2" label="失效替换国家与地区 (可选)">
                      <LocationMultiSelect value={editing.defaultFallbackCountry} options={locationOptions} helperText="可多选；留空时使用原节点最近一次健康国家与地区" onChange={defaultFallbackCountry => updateEditing({ defaultFallbackCountry })} placeholder="选择或输入替换国家/地区" />
                    </FormItem>
                  </>
                )}
                {editing.defaultTargetType === 'country' && <LocationMultiSelect value={editing.defaultCountry} options={locationOptions} onChange={defaultCountry => updateEditing({ defaultCountry })} placeholder="选择或输入国家/地区，例如 US" />}
              </div>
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
                      <Select value={rule.targetType} onChange={event => handleTargetTypeChange(index, event.target.value as TargetType)} options={targetOptions} />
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
                        <LocationMultiSelect value={rule.fallbackCountry} options={locationOptions} helperText="可多选；留空时使用原节点最近一次健康国家与地区" onChange={fallbackCountry => updateRule(index, { fallbackCountry })} placeholder="选择或输入替换国家/地区" />
                      </FormItem>
                    </div>
                  )}
                  {rule.targetType === 'country' && (
                    <FormItem label="国家/地区" hint="可多选；从 IP 健康检测结果中挑选匹配的健康节点">
                      <LocationMultiSelect value={rule.country} options={locationOptions} onChange={country => updateRule(index, { country })} placeholder="选择或输入国家/地区" />
                    </FormItem>
                  )}
                </div>
              ))}
              {editing.rules.length === 0 && <p className="text-sm text-[var(--color-text-muted)] py-4 text-center">暂无网站规则，将使用默认策略。</p>}
            </div>
          </div>
        )}
      </Modal>

      <ConfirmModal
        open={!!deleting}
        onClose={() => setDeleting(null)}
        onConfirm={() => void handleDelete()}
        title="删除代理路由"
        content={`确定删除「${deleting?.routeName || ''}」吗？已绑定该路由的实例会解除路由绑定。`}
        confirmText="删除"
        danger
      />
    </>
  )
}
