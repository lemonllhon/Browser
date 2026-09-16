import { useEffect, useRef, useState } from 'react'
import { createPortal } from 'react-dom'
import { Check, Loader2, Search, Wifi, X } from 'lucide-react'
import type { BrowserProxy } from '../types'
import { browserProxyBatchCheckIPHealth, browserProxyBatchTestSpeed, browserProxyCheckIPHealth, browserProxyTestSpeed, onBrowserProxySpeedResult } from '../api'
import type { ProxyLatencyProbeResult } from '../api'
import { refreshBrowserSharedData, useBrowserSharedData } from '../stores/browserSharedDataStore'
import { createProbeEventQueue } from '../utils/probeEventQueue'
import { BUILTIN_PROXY_IDS, formatProxyLaunchLabel, formatProxyNodeTooltip, isProxyLaunchSelectable } from '../utils/proxyDisplay'

interface ProxyPickerModalProps {
  open: boolean
  currentProxyId: string
  onSelect: (proxy: BrowserProxy) => void
  onClose: () => void
}

type SpeedResult = { ok: boolean; latencyMs: number; error: string }

const ALL_GROUP = '__all__'
const BATCH_TEST_CONCURRENCY = 5
const BATCH_TEST_CHUNK_SIZE = 25

export function ProxyPickerModal({ open, currentProxyId, onSelect, onClose }: ProxyPickerModalProps) {
  const [displayProxies, setDisplayProxies] = useState<BrowserProxy[]>([])
  const [selectedGroup, setSelectedGroup] = useState<string>(ALL_GROUP)
  const [search, setSearch] = useState('')
  // proxyId -> speed result
  const [speedMap, setSpeedMap] = useState<Record<string, SpeedResult>>({})
  const [testingIds, setTestingIds] = useState<Set<string>>(new Set())
  const abortRef = useRef(false)
  const sharedData = useBrowserSharedData(['proxies', 'proxyGroups'])
  const groups = sharedData.proxyGroups
  const allProxies = sharedData.proxies
  const loading = sharedData.loading.proxies
    || sharedData.loading.proxyGroups
    || !sharedData.loaded.proxies
    || !sharedData.loaded.proxyGroups

  useEffect(() => {
    if (!open) return
    setSelectedGroup(ALL_GROUP)
    setSearch('')
    setSpeedMap({})
    setTestingIds(new Set())
    abortRef.current = false
    void refreshBrowserSharedData(['proxies', 'proxyGroups'], { silent: false })
    return () => {
      abortRef.current = true
    }
  }, [open])

  useEffect(() => {
    if (!open) return
    const validGroups = new Set([ALL_GROUP, ...groups])
    if (!validGroups.has(selectedGroup)) {
      setSelectedGroup(ALL_GROUP)
    }
  }, [groups, open, selectedGroup])

  useEffect(() => {
    if (!open) return
    setSpeedMap(prev => {
      const next: Record<string, SpeedResult> = {}
      allProxies.forEach(p => {
        if (prev[p.proxyId]) {
          next[p.proxyId] = prev[p.proxyId]
          return
        }
        if (p.lastTestedAt) {
          next[p.proxyId] = { ok: p.lastTestOk ?? false, latencyMs: p.lastLatencyMs ?? -1, error: '' }
        }
      })
      return next
    })
  }, [allProxies, open])

  useEffect(() => {
    let list = allProxies
    if (selectedGroup !== ALL_GROUP) {
      list = list.filter(p => p.groupName === selectedGroup)
    }
    if (search.trim()) {
      const q = search.trim().toLowerCase()
      list = list.filter(p =>
        (p.proxyName || '').toLowerCase().includes(q) ||
        (p.proxyConfig || '').toLowerCase().includes(q)
      )
    }

    const getSortTuple = (proxy: BrowserProxy): [number, number, string] => {
      const latest = speedMap[proxy.proxyId]
      const fromHistory = proxy.lastTestedAt
        ? { ok: proxy.lastTestOk ?? false, latencyMs: proxy.lastLatencyMs ?? -1 }
        : undefined
      const result = latest || fromHistory

      if (result?.ok && result.latencyMs >= 0) {
        return [0, result.latencyMs, proxy.proxyName || '']
      }
      if (proxy.proxyConfig === 'direct://') {
        return [2, Number.MAX_SAFE_INTEGER, proxy.proxyName || '']
      }
      if (result && !result.ok) {
        return [3, Number.MAX_SAFE_INTEGER, proxy.proxyName || '']
      }
      return [4, Number.MAX_SAFE_INTEGER, proxy.proxyName || '']
    }

    list = [...list].sort((a, b) => {
      const [rankA, latencyA, nameA] = getSortTuple(a)
      const [rankB, latencyB, nameB] = getSortTuple(b)
      if (rankA !== rankB) return rankA - rankB
      if (latencyA !== latencyB) return latencyA - latencyB
      return nameA.localeCompare(nameB, 'zh-CN')
    })

    setDisplayProxies(list)
  }, [selectedGroup, search, allProxies, speedMap])

  const testOne = async (proxyId: string, e: React.MouseEvent) => {
    e.stopPropagation()
    if (testingIds.has(proxyId)) return
    setTestingIds(prev => new Set(prev).add(proxyId))
    try {
      const result = await browserProxyTestSpeed(proxyId)
      await browserProxyCheckIPHealth(proxyId)
      await refreshBrowserSharedData(['proxies'], { silent: true })
      if (!abortRef.current) {
        setSpeedMap(prev => ({ ...prev, [proxyId]: { ok: result.ok, latencyMs: result.latencyMs, error: result.error } }))
      }
    } finally {
      setTestingIds(prev => { const s = new Set(prev); s.delete(proxyId); return s })
    }
  }

  const testAll = async () => {
    const ids = displayProxies.map(p => p.proxyId).filter(id => id !== '__direct__')
    if (ids.length === 0) return
    abortRef.current = false
    const idSet = new Set(ids)
    const eventQueue = createProbeEventQueue<ProxyLatencyProbeResult>(
      data => data.proxyId,
      items => {
        if (abortRef.current) return
        setTestingIds(prev => {
          const next = new Set(prev)
          items.forEach(result => {
            if (result.status === 'progress') next.add(result.proxyId)
            else next.delete(result.proxyId)
          })
          return next
        })
        setSpeedMap(prev => {
          const next = { ...prev }
          items.forEach(result => {
            if (result.status !== 'progress') {
              next[result.proxyId] = { ok: result.ok, latencyMs: result.latencyMs, error: result.error }
            }
          })
          return next
        })
      },
    )
    const off = onBrowserProxySpeedResult(data => {
      if (abortRef.current || !data?.proxyId || !idSet.has(data.proxyId)) return
      eventQueue.push(data)
    })
    try {
      for (let start = 0; start < ids.length; start += BATCH_TEST_CHUNK_SIZE) {
        const chunk = ids.slice(start, start + BATCH_TEST_CHUNK_SIZE)
        const results = await browserProxyBatchTestSpeed(chunk, BATCH_TEST_CONCURRENCY)
        await browserProxyBatchCheckIPHealth(chunk, BATCH_TEST_CONCURRENCY, 'picker')
        await refreshBrowserSharedData(['proxies'], { silent: true })
        if (!abortRef.current) {
          setSpeedMap(prev => {
            const next = { ...prev }
            results.forEach(result => {
              next[result.proxyId] = { ok: result.ok, latencyMs: result.latencyMs, error: result.error }
            })
            return next
          })
          setTestingIds(prev => {
            const next = new Set(prev)
            chunk.forEach(id => next.delete(id))
            return next
          })
        }
      }
    } finally {
      eventQueue.flush()
      eventQueue.dispose()
      off()
      setTestingIds(prev => {
        const next = new Set(prev)
        ids.forEach(id => next.delete(id))
        return next
      })
    }
  }

  if (!open) return null

  return createPortal(
    <div className="fixed inset-0 z-50 flex items-center justify-center" onClick={onClose}>
      <div className="absolute inset-0 bg-black/50 backdrop-blur-sm" />
      <div
        className="relative bg-[var(--color-bg-elevated)] border border-[var(--color-border)] rounded-xl shadow-2xl w-[720px] max-h-[580px] flex flex-col"
        onClick={e => e.stopPropagation()}
      >
        {/* Header */}
        <div className="flex items-center justify-between px-5 py-4 border-b border-[var(--color-border)]">
          <span className="font-semibold text-[var(--color-text-primary)]">从代理池选择</span>
          <button onClick={onClose} className="text-[var(--color-text-muted)] hover:text-[var(--color-text-primary)] transition-colors">
            <X className="w-4 h-4" />
          </button>
        </div>

        <div className="flex flex-1 min-h-0">
          {/* Left: group list */}
          <div className="w-44 border-r border-[var(--color-border)] flex flex-col py-2 overflow-y-auto shrink-0 bg-[var(--color-bg-muted)]">
            <GroupItem label="全部" active={selectedGroup === ALL_GROUP} count={allProxies.length} onClick={() => setSelectedGroup(ALL_GROUP)} />
            {groups.map(g => (
              <GroupItem key={g} label={g} active={selectedGroup === g}
                count={allProxies.filter(p => p.groupName === g).length}
                onClick={() => setSelectedGroup(g)} />
            ))}
            {groups.length === 0 && <p className="text-xs text-[var(--color-text-muted)] px-3 py-2">暂无分组</p>}
          </div>

          {/* Right: proxy list */}
          <div className="flex-1 flex flex-col min-h-0 overflow-hidden">
            {/* Search + test all */}
            <div className="px-3 py-2 border-b border-[var(--color-border)] flex gap-2 items-center">
              <div className="relative flex-1">
                <Search className="absolute left-2.5 top-1/2 -translate-y-1/2 w-3.5 h-3.5 text-[var(--color-text-muted)]" />
                <input
                  type="text"
                  value={search}
                  onChange={e => setSearch(e.target.value)}
                  placeholder="搜索代理名称或配置..."
                  className="w-full pl-8 pr-3 py-1.5 text-sm bg-[var(--color-bg-input)] border border-[var(--color-border)] rounded-lg text-[var(--color-text-primary)] placeholder-[var(--color-text-muted)] focus:outline-none focus:border-[var(--color-accent)]"
                />
              </div>
              <button
                onClick={testAll}
                disabled={testingIds.size > 0 || displayProxies.length === 0}
                className="shrink-0 flex items-center gap-1.5 px-3 py-1.5 text-xs rounded-lg border border-[var(--color-border)] text-[var(--color-text-secondary)] hover:text-[var(--color-accent)] hover:border-[var(--color-accent)] disabled:opacity-40 disabled:cursor-not-allowed transition-colors"
              >
                <Wifi className="w-3.5 h-3.5" />
                检测全部
              </button>
            </div>

            {/* List */}
            <div className="flex-1 overflow-y-auto">
              {loading ? (
                <div className="flex items-center justify-center h-24 text-sm text-[var(--color-text-muted)]">加载中...</div>
              ) : displayProxies.length === 0 ? (
                <div className="flex items-center justify-center h-24 text-sm text-[var(--color-text-muted)]">暂无代理</div>
              ) : (
                displayProxies.map(proxy => (
                  <ProxyRow
                    key={proxy.proxyId}
                    proxy={proxy}
                    selected={proxy.proxyId === currentProxyId}
                    testing={testingIds.has(proxy.proxyId)}
                    speedResult={speedMap[proxy.proxyId]}
					selectable={BUILTIN_PROXY_IDS.has(proxy.proxyId) || isProxyLaunchSelectable(proxy)}
                    onSelect={() => { onSelect(proxy); onClose() }}
                    onTest={e => testOne(proxy.proxyId, e)}
                  />
                ))
              )}
            </div>
          </div>
        </div>

        {/* Footer */}
        <div className="px-5 py-3 border-t border-[var(--color-border)] text-xs text-[var(--color-text-muted)]">
			共 {displayProxies.length} 条；配置完整的节点均可选择；启动优先复用可用结果，必要时快速验证，无需等待全池检测
        </div>
      </div>
    </div>,
    document.body
  )
}

function GroupItem({ label, active, count, onClick }: { label: string; active: boolean; count: number; onClick: () => void }) {
  return (
    <button
      onClick={onClick}
      className={`w-full text-left px-3 py-2 text-sm flex items-center justify-between gap-2 transition-colors ${
        active
          ? 'bg-[var(--color-accent-muted)] text-[var(--color-accent)] font-medium'
          : 'text-[var(--color-text-secondary)] hover:bg-[var(--color-bg-hover)]'
      }`}
    >
      <span className="truncate">{label}</span>
      <span className="text-xs text-[var(--color-text-muted)] shrink-0">{count}</span>
    </button>
  )
}

interface ProxyRowProps {
  proxy: BrowserProxy
  selected: boolean
  testing: boolean
  selectable: boolean
  speedResult?: SpeedResult
  onSelect: () => void
  onTest: (e: React.MouseEvent) => void
}

function SpeedBadge({ testing, result }: { testing: boolean; result?: SpeedResult }) {
  if (testing) return <Loader2 className="w-3.5 h-3.5 animate-spin text-[var(--color-text-muted)] shrink-0" />
  if (!result) return null
  if (!result.ok) return <span className="text-xs text-[var(--color-error)] shrink-0">失败</span>
  const color = result.latencyMs < 200 ? 'text-[var(--color-success)]' : result.latencyMs < 500 ? 'text-[var(--color-warning)]' : 'text-[var(--color-error)]'
  return <span className={`text-xs font-medium shrink-0 ${color}`}>{result.latencyMs}ms</span>
}

function ProxyRow({ proxy, selected, testing, selectable, speedResult, onSelect, onTest }: ProxyRowProps) {
  return (
    <div
      onClick={selectable ? onSelect : undefined}
      className={`w-full px-4 py-2.5 flex items-center gap-3 transition-colors border-b border-[var(--color-border)]/40 last:border-0 overflow-hidden ${selectable ? 'cursor-pointer' : 'cursor-not-allowed opacity-60'} ${
        selected ? 'bg-[var(--color-accent-muted)]' : 'hover:bg-[var(--color-bg-hover)]'
      }`}
    >
      <div className="flex-1 min-w-0 overflow-hidden">
        <div className="text-sm font-medium text-[var(--color-text-primary)] truncate" title={formatProxyNodeTooltip(proxy)}>
          {formatProxyLaunchLabel(proxy)}
          {proxy.groupName && <span className="ml-2 text-xs text-[var(--color-text-secondary)] font-normal">[{proxy.groupName}]</span>}
        </div>
        <div className="text-xs text-[var(--color-text-muted)] truncate mt-0.5 w-0 min-w-full">
          {proxy.proxyConfig}
        </div>
      </div>
      <SpeedBadge testing={testing} result={speedResult} />
      {!selectable && !testing && <span className="text-xs text-[var(--color-warning)] shrink-0">配置缺失</span>}
      <button
        onClick={onTest}
        disabled={testing}
        title="测延迟并检查健康"
        className="shrink-0 p-1 rounded text-[var(--color-text-muted)] hover:text-[var(--color-accent)] hover:bg-[var(--color-accent-muted)] disabled:opacity-40 transition-colors"
      >
        <Wifi className="w-3.5 h-3.5" />
      </button>
      {selected && <Check className="w-4 h-4 text-[var(--color-accent)] shrink-0" />}
    </div>
  )
}
