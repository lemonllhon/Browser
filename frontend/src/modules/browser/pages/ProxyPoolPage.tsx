import { useProxyDeletionImpact } from '../hooks/useProxyDeletionImpact'
import { formatProxyAvailabilityLabel, formatProxyAvailabilityTooltip } from "../utils/proxyDisplay"
import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { ScanEye } from 'lucide-react'
import { Button, Card, ConfirmModal, toast } from '../../../shared/components'
import type { SortOrder, TableColumn } from '../../../shared/components/Table'
import type { BrowserProxy, BrowserProxyProbeMeta, BrowserProxyProbePolicy, ProxyIPHealthResult } from '../types'
import { saveBrowserProxies, fetchClashImportFromURL, fetchBrowserProxyMaintenanceConfig, saveBrowserProxyMaintenanceConfig, fetchBrowserProxySourcePolicies, saveBrowserProxySourcePolicy, deleteBrowserProxySourcePolicy, fetchBrowserProxySourceQuarantine, recoverBrowserProxySourceQuarantine, retryBrowserProxySourceQuarantine, refreshBrowserProxySource } from '../api'
import type { ProtoBrowserProxySourcePolicy, ProtoBrowserProxySourceQuarantine } from '../../../shared/ipc/proxy'
import { ProxyImportModal } from '../components/proxy-pool/ProxyImportModal'
import { ProxyImportPreviewModal } from '../components/proxy-pool/ProxyImportPreviewModal'
import type { ProxyImportSavedBatch, ProxyImportWorkspaceStep } from '../components/proxy-pool/ProxyImportPreviewModal'
import { ProxyEditModal } from '../components/proxy-pool/ProxyEditModal'
import type { ProxyEditForm } from '../components/proxy-pool/ProxyEditModal'
import { ProxyBatchProbePolicyModal } from '../components/proxy-pool/ProxyBatchProbePolicyModal'
import { ProxySourceEditModal } from '../components/proxy-pool/ProxySourceEditModal'
import { ProxyIPHealthDetailModal } from '../components/proxy-pool/ProxyIPHealthDetailModal'
import { ProxyPoolHeader } from '../components/proxy-pool/ProxyPoolHeader'
import { ProxyRowActions } from '../components/proxy-pool/ProxyRowActions'
import { ProxySourceRowActions } from '../components/proxy-pool/ProxySourceRowActions'
import { ProxyResourcePanel } from '../components/proxy-pool/ProxyResourcePanel'
import { ProxyRoutePanel } from '../components/proxy-pool/ProxyRoutePanel'
import { ProxyCheckbox } from '../components/BrowserThemeControls'
import { onRuntimeEvent } from '../../../shared/backend/runtime'
import type { ProxyResourceView } from '../components/proxy-pool/ProxyResourcePanel'
import {
  PROXY_COLUMN_OPTIONS,
  PROXY_ROUTE_COLUMN_OPTIONS,
  PROXY_SOURCE_COLUMN_OPTIONS,
  getLockedProxyColumnKeys,
  readStoredProxyColumnKeys,
  readStoredProxyRouteColumnKeys,
  readStoredProxySourceColumnKeys,
  writeStoredProxyColumnKeys,
  writeStoredProxyRouteColumnKeys,
  writeStoredProxySourceColumnKeys,
} from '../config/proxyPoolColumns'
import type { ProxyPoolColumnOption } from '../config/proxyPoolColumns'
import { INITIAL_DIRECT_IMPORT_FORM, buildDirectImportCandidate, buildDirectProxyConfigFromParts, parseDirectProxyBatchText, parseDirectProxyConfig } from '../utils/directProxyImport'
import { parseClashImportText } from '../utils/clashProxyImport'
import type { DirectImportForm } from '../utils/directProxyImport'
import { buildManualSourceURL, collectURLImportSources, defaultImportSourceName, isRefreshableSourceURL, normalizeSourceMeta, onStoredSourceMetasChanged, parseManualSourceURL, readStoredSourceMetas, resolveImportSourceID, sourceHostLabel, writeStoredSourceMetas } from '../utils/proxySourceMeta'
import type { URLImportSourceMeta } from '../utils/proxySourceMeta'
import { buildExactSourceRefreshFilter, buildSourceRefreshFilterSnapshot, normalizePreviewSearchText, previewHealthMatchesFilter, previewLatencyMatchesFilter, sourceRefreshFilterLabel } from '../utils/proxyPreviewFilters'
import type { PreviewHealthFilter, PreviewLatencyFilter } from '../utils/proxyPreviewFilters'
import { BUILTIN_PROXY_IDS, buildImportPreview, ensureBuiltinProxies, isBuiltinProxy, proxyHealthCountryCode, proxyHealthHasIPPureRisk, toDisplayList } from '../utils/proxyDisplay'
import type { ProxyDisplayInfo } from '../utils/proxyDisplay'
import { buildImportCandidatesFromClash, clearSourceIgnoredProxyNames, createExistingProxyIDPicker, nextProxyID, renameSourceProxyName } from '../utils/proxySourceRefresh'
import { DEFAULT_PROXY_REFRESH_INTERVAL_M, MAX_PROXY_REFRESH_INTERVAL_M, MIN_PROXY_REFRESH_INTERVAL_M, normalizeRefreshIntervalM } from '../utils/proxyRefreshConfig'
import { useProxyProbeState } from '../hooks/useProxyProbeState'
import { useProxyPreviewProbeState } from '../hooks/useProxyPreviewProbeState'
import { useVisibleRefresh } from '../hooks/useVisibleRefresh'
import { resolveActionErrorMessage } from '../utils/actionErrors'
import { getBrowserSharedDataSnapshot, refreshBrowserSharedData, useBrowserSharedData } from '../stores/browserSharedDataStore'

type ProxyImportMode = 'clash' | 'direct'

type ProxyMaintenanceSettings = {
  enabled: boolean
  intervalM: number
  autoDelete: boolean
}

function applyImportNamePrefix(name: string, prefix: string): string {
  const normalizedName = name.trim()
  const normalizedPrefix = prefix.trim()
  return normalizedPrefix ? `${normalizedPrefix}-${normalizedName}` : normalizedName
}

function defaultProbePolicy(mode: BrowserProxyProbePolicy['mode'] = 'direct'): BrowserProxyProbePolicy {
  return { mode, frontTargetType: 'auto', frontProxyIds: [], frontCountry: '', allowAutoFallback: true, autoPoolScope: 'all_healthy' }
}

function parseProbePolicy(raw?: string, fallback: BrowserProxyProbePolicy['mode'] = 'inherit'): BrowserProxyProbePolicy {
  try {
    const parsed = JSON.parse(raw || '{}') as BrowserProxyProbePolicy
    if (parsed.mode === 'direct' || parsed.mode === 'chain' || parsed.mode === 'inherit') {
      return { ...defaultProbePolicy(parsed.mode), ...parsed, allowAutoFallback: true }
    }
  } catch { /* ignore invalid historical data */ }
  return defaultProbePolicy(fallback)
}

function parseProbeMeta(raw?: string): BrowserProxyProbeMeta | null {
  try {
    const parsed = JSON.parse(raw || '{}') as BrowserProxyProbeMeta
    return parsed && typeof parsed.status === 'string' ? parsed : null
  } catch {
    return null
  }
}

function probePolicyLabel(policy: BrowserProxyProbePolicy): string {
  if (policy.mode === 'direct') return '直接检测'
  if (policy.mode === 'inherit') return '继承资源'
  if (policy.frontTargetType === 'proxy_id' && (policy.frontProxyIds?.length || 0) > 0) return `优先指定节点（${policy.frontProxyIds?.length}），失效自动补位`
  if (policy.frontTargetType === 'country' && policy.frontCountry?.trim()) return `优先 ${policy.frontCountry.trim()}，失效自动补位`
  return '自动健康前置'
}

const IP_HEALTH_CELL_CLASS = 'mx-auto flex h-11 w-full min-w-0 max-w-[190px] items-center justify-center gap-2 overflow-hidden pr-1'
const IP_HEALTH_INFO_CLASS = 'min-w-0 flex-1 overflow-hidden text-center'
const IP_HEALTH_DETAIL_BUTTON_CLASS = '!h-7 !w-7 !min-w-7 shrink-0 !rounded-full !border !border-[var(--color-border-default)] !bg-[var(--color-bg-surface)] !p-0 text-[var(--color-text-muted)] shadow-sm hover:!border-[var(--color-border-strong)] hover:!bg-[var(--color-bg-muted)] hover:text-[var(--color-accent)]'

function IPHealthDetailButton({ onOpen }: { onOpen: () => void }) {
  return (
    <Button
      size="sm"
      variant="ghost"
      className={IP_HEALTH_DETAIL_BUTTON_CLASS}
      title="查看健康来源与详情"
      aria-label="查看健康来源与详情"
      onClick={(event) => {
        event.stopPropagation()
        onOpen()
      }}
    >
      <ScanEye className="h-4 w-4" strokeWidth={1.8} aria-hidden="true" />
    </Button>
  )
}

function proxyIPHealthProgressLabel(stage?: string): string {
  switch ((stage || '').trim()) {
    case 'resolve_policy': return '解析检测策略...'
    case 'select_front': return '选择健康前置...'
    case 'prepare_chain': return '建立链式通道...'
    case 'wait_bridge': return '等待代理内核...'
    case 'wait_health_slot': return '等待检测通道...'
    case 'wait_shared': return '复用相同节点检测...'
    case 'ip_health_request': return '获取出口 IP...'
    case 'retry_request': return '重试出口检测...'
    case 'persist_result': return '保存健康结果...'
    default: return '等待检测...'
  }
}

function proxyIPHealthCompactData(result: ProxyIPHealthResult) {
  const countryCode = proxyHealthCountryCode(result) || '-'
  const country = result.country?.trim() || countryCode
  const region = result.region?.trim() || result.city?.trim() || '-'
  const healthValue = proxyHealthHasIPPureRisk(result)
    ? String(100 - Math.max(0, Math.min(100, Math.round(result.fraudScore))))
    : '-'
  return {
    countryCode,
    region,
    healthValue,
    title: `IP ${result.ip || '-'} · 国家 ${country} · 健康值 ${healthValue} · 地区 ${region}`,
  }
}

function readPersistedIPHealthMap(proxyList: BrowserProxy[]): Record<string, ProxyIPHealthResult> {
  const result: Record<string, ProxyIPHealthResult> = {}
  proxyList.forEach(proxy => {
    if (!proxy.lastIPHealthJson) return
    try {
      const parsed = JSON.parse(proxy.lastIPHealthJson) as ProxyIPHealthResult
      if (parsed && typeof parsed === 'object' && parsed.proxyId) {
        result[proxy.proxyId] = parsed
      }
    } catch {
      // Ignore malformed historical probe data.
    }
  })
  return result
}

function getCleanupProxyIds(
  proxyList: BrowserProxy[],
): string[] {
  return proxyList
    .filter(proxy => {
      if (isBuiltinProxy(proxy)) return false
	  try {
	    const meta = JSON.parse(proxy.lastProbeMetaJson || '{}') as { status?: string }
	    return meta.status === 'target_failed'
	  } catch {
	    return false
	  }
    })
    .map(proxy => proxy.proxyId)
}

function toggleColumnKeys(current: string[], key: string, options: ProxyPoolColumnOption[]) {
  const option = options.find(item => item.key === key)
  if (!option || option.locked) return current
  const next = current.includes(key) ? current.filter(item => item !== key) : [...current, key]
  return Array.from(new Set([...getLockedProxyColumnKeys(options), ...next]))
}

export function ProxyPoolPage() {
  const [proxies, setProxies] = useState<BrowserProxy[]>([])
  const [sourceArchive, setSourceArchive] = useState<URLImportSourceMeta[]>(readStoredSourceMetas)
  const [displayList, setDisplayList] = useState<ProxyDisplayInfo[]>([])
  const [loading, setLoading] = useState(true)
  const [groups, setGroups] = useState<string[]>([])

  const [filterProtocol, setFilterProtocol] = useState<string>('all')
  const [filterKeyword, setFilterKeyword] = useState('')
  const [filterGroup, setFilterGroup] = useState<string>('all')
  const [filterProbeMode, setFilterProbeMode] = useState<string>('all')
  const [visibleColumnKeys, setVisibleColumnKeys] = useState<string[]>(readStoredProxyColumnKeys)
  const [visibleSourceColumnKeys, setVisibleSourceColumnKeys] = useState<string[]>(readStoredProxySourceColumnKeys)
  const [visibleRouteColumnKeys, setVisibleRouteColumnKeys] = useState<string[]>(readStoredProxyRouteColumnKeys)
  const [resourceView, setResourceView] = useState<ProxyResourceView>('proxies')
  const [sortColumn, setSortColumn] = useState<string>('') // 默认不排序
  const [sortOrder, setSortOrder] = useState<SortOrder>(undefined)

  const [selectedIds, setSelectedIds] = useState<Set<string>>(new Set())
  const [batchDeleteConfirmOpen, setBatchDeleteConfirmOpen] = useState(false)
  const [batchProbePolicyModalOpen, setBatchProbePolicyModalOpen] = useState(false)
  const [batchProbePolicy, setBatchProbePolicy] = useState<BrowserProxyProbePolicy>(() => defaultProbePolicy('inherit'))
  const [deleteTimeoutConfirmOpen, setDeleteTimeoutConfirmOpen] = useState(false)

  const [importModalOpen, setImportModalOpen] = useState(false)
  const [importMode, setImportMode] = useState<ProxyImportMode>('clash')
  const [importUrl, setImportUrl] = useState('')
  const [importResolvedUrl, setImportResolvedUrl] = useState('')
  const [importText, setImportText] = useState('')
  const [importDnsServers, setImportDnsServers] = useState('')
  const [importNamePrefix, setImportNamePrefix] = useState('')
  const [importGroupName, setImportGroupName] = useState('')
  const [importSourceName, setImportSourceName] = useState('')
  const [importProbePolicy, setImportProbePolicy] = useState<BrowserProxyProbePolicy>(() => defaultProbePolicy('direct'))
  const [importSourceFetchPolicy, setImportSourceFetchPolicy] = useState<BrowserProxyProbePolicy>(() => defaultProbePolicy('direct'))
  const [directImportForm, setDirectImportForm] = useState<DirectImportForm>(() => ({ ...INITIAL_DIRECT_IMPORT_FORM }))
  const [directImportText, setDirectImportText] = useState('')
  const [previewModalOpen, setPreviewModalOpen] = useState(false)
  const [previewWorkspaceStep, setPreviewWorkspaceStep] = useState<ProxyImportWorkspaceStep>('select')
  const [savedImportBatches, setSavedImportBatches] = useState<ProxyImportSavedBatch[]>([])
  const [previewList, setPreviewList] = useState<ProxyDisplayInfo[]>([])
  const [previewSelectedIds, setPreviewSelectedIds] = useState<Set<string>>(new Set())
  const [previewKeyword, setPreviewKeyword] = useState('')
  const [previewLatencyFilter, setPreviewLatencyFilter] = useState<PreviewLatencyFilter>('all')
  const [previewHealthFilter, setPreviewHealthFilter] = useState<PreviewHealthFilter>('all')
  const [previewCountryFilter, setPreviewCountryFilter] = useState('all')
  const [previewSelectionSyncTick, setPreviewSelectionSyncTick] = useState(0)
  const [removedPreviewProxyNames, setRemovedPreviewProxyNames] = useState<string[]>([])
  const [importing, setImporting] = useState(false)
  const [fetchingImportUrl, setFetchingImportUrl] = useState(false)
  const [refreshingAllSources, setRefreshingAllSources] = useState(false)
  const [refreshingSourceIds, setRefreshingSourceIds] = useState<Set<string>>(new Set())
  const [globalAutoRefreshEnabled, setGlobalAutoRefreshEnabled] = useState(false)
  const [globalRefreshIntervalM, setGlobalRefreshIntervalM] = useState(String(DEFAULT_PROXY_REFRESH_INTERVAL_M))
  const [globalAutoDeleteEnabled, setGlobalAutoDeleteEnabled] = useState(true)
  const maintenanceConfigRef = useRef<ProxyMaintenanceSettings>({
    enabled: false,
    intervalM: DEFAULT_PROXY_REFRESH_INTERVAL_M,
    autoDelete: true,
  })
  const maintenanceSaveQueueRef = useRef<Promise<void>>(Promise.resolve())
  const maintenanceSaveRevisionRef = useRef(0)
  const [batchProbing, setBatchProbing] = useState(false)
  const [sourceEditModalOpen, setSourceEditModalOpen] = useState(false)
  const [sourcePolicies, setSourcePolicies] = useState<Record<string, ProtoBrowserProxySourcePolicy>>({})
  const [sourceQuarantine, setSourceQuarantine] = useState<ProtoBrowserProxySourceQuarantine[]>([])
  const [sourceQuarantineActionKey, setSourceQuarantineActionKey] = useState('')
  const [editingSource, setEditingSource] = useState<URLImportSourceMeta | null>(null)
  const [sourceEditForm, setSourceEditForm] = useState({
    sourceUrl: '', sourceDisplayName: '', groupName: '', namePrefix: '', dnsServers: '',
    nodeProbePolicy: defaultProbePolicy('direct'), sourceFetchPolicy: defaultProbePolicy('direct'),
  })
  const [sourceDeleteConfirmOpen, setSourceDeleteConfirmOpen] = useState(false)
  const [deletingSource, setDeletingSource] = useState<URLImportSourceMeta | null>(null)

  const [editModalOpen, setEditModalOpen] = useState(false)
  const [editingProxy, setEditingProxy] = useState<BrowserProxy | null>(null)
  const [editForm, setEditForm] = useState<ProxyEditForm>({
    proxyName: '',
    proxyConfig: '',
    dnsServers: '',
    groupName: '',
    proxyType: 'http',
    proxyServer: '',
    proxyPort: '',
    proxyUsername: '',
    proxyPassword: '',
    probePolicy: defaultProbePolicy('inherit'),
    allowAutoProbeFront: true,
  })
  const [saving, setSaving] = useState(false)

  const [deleteConfirmOpen, setDeleteConfirmOpen] = useState(false)
  const [deletingId, setDeletingId] = useState<string | null>(null)
  const sourceArchiveRef = useRef<URLImportSourceMeta[]>(sourceArchive)
  const refreshingSourceIdsRef = useRef<Set<string>>(new Set())
  const loadProxiesInFlightRef = useRef<Promise<void> | null>(null)
  const proxyWriteInFlightRef = useRef<Promise<void> | null>(null)
  const proxyDataRevisionRef = useRef(0)
  const sharedData = useBrowserSharedData(['proxyGroups'])

  const {
    latencyMap,
    setLatencyMap,
    ipHealthMap,
    setIPHealthMap,
    checkingIPHealthIds,
    ipHealthProgressMap,
    ipHealthDetailOpen,
    currentIPHealthDetail,
    closeIPHealthDetail,
    pruneProbeCaches,
    removeProbeResults,
    handleTestOne,
    handleTestAll: runTestAll,
    handleCheckOneIPHealth,
    handleCheckAllIPHealth: runCheckAllIPHealth,
    openIPHealthDetail,
    openIPHealthDetailResult,
    syncOpenIPHealthDetailResult,
  } = useProxyProbeState()
  const {
    previewLatencyMap,
    previewIPHealthMap,
    previewCheckingIPHealthIds,
    previewIPHealthProgressMap,
    previewTestingAll,
    previewCheckingAllIPHealth,
    resetPreviewProbeState,
    removePreviewProbeResults,
    handlePreviewTestAll: runPreviewTestAll,
    handlePreviewCheckIPHealth: runPreviewCheckIPHealth,
  } = useProxyPreviewProbeState()
  const refreshingAllSourcesRef = useRef(false)
  const batchProbeRunningRef = useRef(false)
  const globalRefreshInterval = useMemo(() => {
    const interval = normalizeRefreshIntervalM(Number(globalRefreshIntervalM || 0))
    return interval > 0 ? interval : DEFAULT_PROXY_REFRESH_INTERVAL_M
  }, [globalRefreshIntervalM])

  const currentDetailProxyId = currentIPHealthDetail?.proxyId || ''

  // Keep an already-open import-preview detail dialog in sync when its
  // serialized background risk supplement arrives.
  useEffect(() => {
    if (!ipHealthDetailOpen || !currentDetailProxyId) return
    syncOpenIPHealthDetailResult(previewIPHealthMap[currentDetailProxyId])
  }, [currentDetailProxyId, ipHealthDetailOpen, previewIPHealthMap, syncOpenIPHealthDetailResult])

  const fetchLatestProxyList = useCallback(async () => {
    await refreshBrowserSharedData(['proxies'], { silent: true })
    const raw = getBrowserSharedDataSnapshot().proxies
    return ensureBuiltinProxies(raw)
  }, [])

  const loadSourcePolicies = useCallback(async () => {
    const items = await fetchBrowserProxySourcePolicies()
    setSourcePolicies(Object.fromEntries(items.map(item => [item.sourceId, item])))
  }, [])

  const applyMaintenanceConfig = useCallback((config: ProxyMaintenanceSettings) => {
    const normalized = {
      enabled: config.enabled,
      intervalM: normalizeRefreshIntervalM(config.intervalM) || DEFAULT_PROXY_REFRESH_INTERVAL_M,
      autoDelete: config.autoDelete,
    }
    maintenanceConfigRef.current = normalized
    setGlobalAutoRefreshEnabled(normalized.enabled)
    setGlobalRefreshIntervalM(String(normalized.intervalM))
    setGlobalAutoDeleteEnabled(normalized.autoDelete)
  }, [])

  useEffect(() => {
    loadProxies()
  }, [])

  useEffect(() => {
    const loadRevision = maintenanceSaveRevisionRef.current
    void fetchBrowserProxyMaintenanceConfig().then(cfg => {
      if (maintenanceSaveRevisionRef.current === loadRevision) {
        applyMaintenanceConfig(cfg)
      }
    }).catch(() => undefined)
    void loadSourcePolicies().catch(() => undefined)
    const syncSourceArchive = () => {
      const stored = readStoredSourceMetas()
      sourceArchiveRef.current = stored
      setSourceArchive(stored)
    }
    const offSourceMetas = onStoredSourceMetasChanged(syncSourceArchive)
    return () => {
      offSourceMetas()
    }
  }, [applyMaintenanceConfig, loadSourcePolicies])


  useEffect(() => {
    writeStoredProxyColumnKeys(visibleColumnKeys)
  }, [visibleColumnKeys])

  useEffect(() => {
    writeStoredProxySourceColumnKeys(visibleSourceColumnKeys)
  }, [visibleSourceColumnKeys])

  useEffect(() => {
    writeStoredProxyRouteColumnKeys(visibleRouteColumnKeys)
  }, [visibleRouteColumnKeys])

  useEffect(() => {
    sourceArchiveRef.current = sourceArchive
  }, [sourceArchive])

  useEffect(() => {
    refreshingSourceIdsRef.current = refreshingSourceIds
  }, [refreshingSourceIds])

  useEffect(() => {
    if (!proxies.length) return
    pruneProbeCaches(new Set(proxies.map(p => p.proxyId)))
  }, [proxies])

  const loadProxies = async (silent = false) => {
    if (loadProxiesInFlightRef.current) {
      return loadProxiesInFlightRef.current
    }
    const pendingWrite = proxyWriteInFlightRef.current
    if (pendingWrite) {
      try {
        await pendingWrite
      } catch {
        // The write path reports its own error; a later event can retry the read.
      }
      if (proxyWriteInFlightRef.current === pendingWrite) {
        return
      }
    }
    const requestRevision = proxyDataRevisionRef.current
    const task = (async () => {
      if (!silent) {
        setLoading(true)
      }
      try {
        const proxyList = await fetchLatestProxyList()
        if (requestRevision !== proxyDataRevisionRef.current) {
          return
        }
        const validProxyIds = new Set(proxyList.map(proxy => proxy.proxyId))
        const persistedLatency: Record<string, number> = {}
        const persistedIPHealth = readPersistedIPHealthMap(proxyList)
        proxyList.forEach(proxy => {
          if (proxy.lastTestedAt) {
            persistedLatency[proxy.proxyId] = (proxy.lastTestOk ?? false)
              ? (proxy.lastLatencyMs ?? -2)
              : -2
          }
        })

        const archivedSources = collectURLImportSources(proxyList, sourceArchiveRef.current)
        sourceArchiveRef.current = archivedSources
        setSourceArchive(archivedSources)
        writeStoredSourceMetas(archivedSources)
        setProxies(proxyList)
        setDisplayList(toDisplayList(proxyList))
        setSelectedIds(prev => {
          const next = new Set<string>()
          prev.forEach(proxyId => {
            if (validProxyIds.has(proxyId)) {
              next.add(proxyId)
            }
          })
          return next
        })
        setLatencyMap(prev => {
          const next = { ...prev, ...persistedLatency }
          Object.entries(prev).forEach(([proxyId, latency]) => {
            if (latency === -1) {
              next[proxyId] = latency
            }
          })
          return next
        })
        // Replace the cache with the latest persisted probe results. Merging
        // here can resurrect an old country's health result after a node was
        // refreshed or its latest check failed.
        setIPHealthMap(persistedIPHealth)
        await refreshBrowserSharedData(['proxyGroups'], { silent: true })
        setGroups(getBrowserSharedDataSnapshot().proxyGroups)
      } finally {
        if (!silent) {
          setLoading(false)
        }
      }
    })()
    loadProxiesInFlightRef.current = task
    try {
      return await task
    } finally {
      if (loadProxiesInFlightRef.current === task) {
        loadProxiesInFlightRef.current = null
      }
    }
  }

  useEffect(() => {
    const offProxiesUpdated = onRuntimeEvent('browser:proxies:updated', () => {
      void loadProxies(true)
      void loadSourcePolicies().catch(() => undefined)
    })
    return () => {
      offProxiesUpdated?.()
    }
  }, [loadSourcePolicies])

  const canVisibleRefreshProxies = !saving &&
    !importing &&
    !fetchingImportUrl &&
    !refreshingAllSources &&
    refreshingSourceIds.size === 0 &&
    !editModalOpen &&
    !sourceEditModalOpen &&
    !importModalOpen &&
    !previewModalOpen &&
    !deleteConfirmOpen &&
    !batchDeleteConfirmOpen &&
    !batchProbePolicyModalOpen &&
    !deleteTimeoutConfirmOpen &&
    !sourceDeleteConfirmOpen

  useVisibleRefresh(() => loadProxies(true), 2000, canVisibleRefreshProxies)

  const updateSourceArchive = useCallback((updater: (current: URLImportSourceMeta[]) => URLImportSourceMeta[]) => {
    const next = updater(sourceArchiveRef.current)
    sourceArchiveRef.current = next
    setSourceArchive(next)
    writeStoredSourceMetas(next)
    return next
  }, [])

  const saveProxies = useCallback(async (list: BrowserProxy[]) => {
    const nextList = ensureBuiltinProxies(list)
    proxyDataRevisionRef.current += 1
    // Put the write behind one microtask so the in-flight barrier is visible
    // before the backend can emit its proxy-updated event.
    const task = Promise.resolve().then(async () => {
      await saveBrowserProxies(nextList)
      await refreshBrowserSharedData(['proxies', 'proxyGroups'], { silent: true })
      // The backend canonicalizes duplicate/missing hidden proxy IDs. Always
      // render that canonical list so two rows can never share probe state.
      const savedList = ensureBuiltinProxies(getBrowserSharedDataSnapshot().proxies)
      updateSourceArchive(current => collectURLImportSources(savedList, current))
      setProxies(savedList)
      setDisplayList(toDisplayList(savedList))
      setIPHealthMap(readPersistedIPHealthMap(savedList))
      // 刷新分组列表（可能有新分组加入）
      setGroups(getBrowserSharedDataSnapshot().proxyGroups)
    })
    proxyWriteInFlightRef.current = task
    try {
      await task
    } finally {
      if (proxyWriteInFlightRef.current === task) {
        proxyWriteInFlightRef.current = null
      }
    }
  }, [updateSourceArchive])

  useEffect(() => {
    if (sharedData.loaded.proxyGroups) {
      setGroups(sharedData.proxyGroups)
    }
  }, [sharedData.loaded.proxyGroups, sharedData.proxyGroups])

  const saveLatestProxies = useCallback(async (updater: (latest: BrowserProxy[]) => BrowserProxy[] | Promise<BrowserProxy[]>) => {
    const latest = await fetchLatestProxyList()
    const next = await updater(latest)
    await saveProxies(next)
    return next
  }, [fetchLatestProxyList, saveProxies])

  const sourceMetas = useMemo(() => collectURLImportSources(proxies, sourceArchive), [proxies, sourceArchive])
  const hasURLImportSources = sourceMetas.length > 0

  const refreshSingleSource = useCallback(async (sourceId: string, silent: boolean) => {
    const currentList = await fetchLatestProxyList()
    const metas = collectURLImportSources(currentList, sourceArchiveRef.current)
    const meta = metas.find(item => item.sourceId === sourceId)
    if (!meta) return false
    if (!isRefreshableSourceURL(meta.sourceUrl)) {
      if (!silent) toast.warning('手动添加的资源没有订阅 URL，不能刷新；可以编辑后补充 URL')
      return false
    }

    if (refreshingSourceIdsRef.current.has(sourceId)) return false
    setRefreshingSourceIds(prev => {
      const next = new Set(prev)
      next.add(sourceId)
      return next
    })

    try {
      await refreshBrowserProxySource(sourceId)
      await loadProxies(true)
      if (!silent) {
        toast.success(`订阅刷新成功：${meta.sourceUrl}`)
      }
      return true
    } catch (error: unknown) {
      if (!silent) {
        toast.error(resolveActionErrorMessage(error, '订阅刷新失败'))
      }
      return false
    } finally {
      setRefreshingSourceIds(prev => {
        const next = new Set(prev)
        next.delete(sourceId)
        return next
      })
    }
  }, [fetchLatestProxyList])

  const handleRefreshAllSources = useCallback(async (silent = false) => {
    const latest = await fetchLatestProxyList()
    const metas = collectURLImportSources(latest, sourceArchiveRef.current)
    if (metas.length === 0) {
      if (!silent) {
        toast.info('当前没有 URL 导入订阅')
      }
      return
    }

    refreshingAllSourcesRef.current = true
    setRefreshingAllSources(true)
    let successCount = 0
    try {
      for (const meta of metas) {
        // 串行刷新，避免并发保存导致覆盖
        // eslint-disable-next-line no-await-in-loop
        const ok = await refreshSingleSource(meta.sourceId, true)
        if (ok) successCount += 1
      }
    } finally {
      refreshingAllSourcesRef.current = false
      setRefreshingAllSources(false)
    }

    if (!silent) {
      if (successCount === metas.length) {
        toast.success(`订阅刷新完成：${successCount}/${metas.length}`)
      } else {
        toast.warning(`订阅刷新完成：成功 ${successCount}/${metas.length}`)
      }
    }
  }, [fetchLatestProxyList, refreshSingleSource])

  const persistMaintenanceConfig = useCallback((nextConfig: ProxyMaintenanceSettings) => {
    const normalized = {
      enabled: nextConfig.enabled,
      intervalM: normalizeRefreshIntervalM(nextConfig.intervalM) || DEFAULT_PROXY_REFRESH_INTERVAL_M,
      autoDelete: nextConfig.autoDelete,
    }
    applyMaintenanceConfig(normalized)
    const revision = ++maintenanceSaveRevisionRef.current
    const saveTask = maintenanceSaveQueueRef.current
      .catch(() => undefined)
      .then(() => saveBrowserProxyMaintenanceConfig(normalized))
    maintenanceSaveQueueRef.current = saveTask.then(() => undefined, () => undefined)

    return saveTask.then(saved => {
      if (maintenanceSaveRevisionRef.current === revision) {
        applyMaintenanceConfig(saved)
      }
      return saved
    }).catch(async error => {
      if (maintenanceSaveRevisionRef.current === revision) {
        try {
          const latest = await fetchBrowserProxyMaintenanceConfig()
          if (maintenanceSaveRevisionRef.current === revision) {
            applyMaintenanceConfig(latest)
          }
        } catch {
          // 保留用户最后一次选择，并由错误提示说明未保存成功。
        }
      }
      throw error
    })
  }, [applyMaintenanceConfig])

  const handleGlobalAutoRefreshChange = useCallback((enabled: boolean) => {
    void persistMaintenanceConfig({ ...maintenanceConfigRef.current, enabled }).catch(error => {
      toast.error(resolveActionErrorMessage(error, '保存全局自动刷新失败'))
    })
  }, [persistMaintenanceConfig])

  const handleGlobalAutoDeleteChange = useCallback((enabled: boolean) => {
    void persistMaintenanceConfig({ ...maintenanceConfigRef.current, autoDelete: enabled }).catch(error => {
      toast.error(resolveActionErrorMessage(error, '保存自动删除设置失败'))
    })
  }, [persistMaintenanceConfig])

  const handleGlobalRefreshIntervalChange = useCallback((value: string) => {
    const nextValue = value.replace(/\D/g, '')
    setGlobalRefreshIntervalM(nextValue)
    const numericValue = Number(nextValue)
    if (numericValue >= MIN_PROXY_REFRESH_INTERVAL_M && numericValue <= MAX_PROXY_REFRESH_INTERVAL_M) {
      void persistMaintenanceConfig({ ...maintenanceConfigRef.current, intervalM: numericValue }).catch(() => undefined)
    }
  }, [persistMaintenanceConfig])

  const handleGlobalRefreshIntervalBlur = useCallback(() => {
    const normalized = normalizeRefreshIntervalM(Number(globalRefreshIntervalM || 0)) || DEFAULT_PROXY_REFRESH_INTERVAL_M
    setGlobalRefreshIntervalM(String(normalized))
    void persistMaintenanceConfig({ ...maintenanceConfigRef.current, intervalM: normalized }).catch(error => {
      toast.error(resolveActionErrorMessage(error, '保存定时间隔失败'))
    })
  }, [globalRefreshIntervalM, persistMaintenanceConfig])

  const protocolOptions = useMemo(
    () => ['all', ...Array.from(new Set(displayList.filter(p => p.proxyId !== '__direct__').map(p => p.type).filter(t => t !== '-')))],
    [displayList]
  )

  const getLatencySortTuple = (proxyId: string): [number, number] => {
    const v = latencyMap[proxyId]
    if (v === undefined) return [4, Number.MAX_SAFE_INTEGER]
    if (v === -1) return [1, Number.MAX_SAFE_INTEGER] // 测延迟中
    if (v === -2) return [2, Number.MAX_SAFE_INTEGER] // 超时
    if (v === -3) return [3, Number.MAX_SAFE_INTEGER] // 不支持
    return [0, v] // 正常延迟
  }

  const compareText = (a: string, b: string) => a.localeCompare(b, 'zh-CN')

  const compareByColumn = (a: ProxyDisplayInfo, b: ProxyDisplayInfo, column: string) => {
    switch (column) {
      case 'proxyName':
        return compareText(a.proxyName || '', b.proxyName || '')
      case 'groupName':
        return compareText(a.groupName || '', b.groupName || '')
      case 'type':
        return compareText(a.type || '', b.type || '')
      case 'server':
        return compareText(a.server || '', b.server || '')
      case 'port':
        return (a.port || 0) - (b.port || 0)
      case 'latency': {
        const [rankA, valA] = getLatencySortTuple(a.proxyId)
        const [rankB, valB] = getLatencySortTuple(b.proxyId)
        if (rankA !== rankB) return rankA - rankB
        if (valA !== valB) return valA - valB
        return compareText(a.proxyName || '', b.proxyName || '')
      }
      default:
        return 0
    }
  }

  const filteredList = useMemo(() => {
    const filtered = displayList.filter(p => {
      if (p.proxyId === '__direct__') return false
      const matchProtocol = filterProtocol === 'all' || p.type === filterProtocol
      const matchKeyword = !filterKeyword || p.proxyName.toLowerCase().includes(filterKeyword.toLowerCase()) || p.server.toLowerCase().includes(filterKeyword.toLowerCase())
      const matchGroup = filterGroup === 'all' || p.groupName === filterGroup
      const policy = parseProbePolicy(p.probePolicyJson)
      const meta = parseProbeMeta(p.lastProbeMetaJson)
      const matchProbe = filterProbeMode === 'all' ||
        (filterProbeMode === 'direct' && (meta?.probeMode === 'direct' || policy.mode === 'direct')) ||
        (filterProbeMode === 'chain' && (meta?.probeMode === 'chain' || policy.mode === 'chain')) ||
        (filterProbeMode === 'auto' && policy.mode === 'chain' && (!policy.frontTargetType || policy.frontTargetType === 'auto')) ||
        (filterProbeMode === 'front_unavailable' && meta?.status === 'front_unavailable') ||
        (filterProbeMode === 'config_error' && meta?.status === 'config_error')
      return matchProtocol && matchKeyword && matchGroup && matchProbe
    })

    if (!sortColumn || !sortOrder) return filtered

    return [...filtered].sort((a, b) => {
      const cmp = compareByColumn(a, b, sortColumn)
      return sortOrder === 'asc' ? cmp : -cmp
    })
  }, [displayList, filterProtocol, filterKeyword, filterGroup, filterProbeMode, sortColumn, sortOrder, latencyMap])

  const allFilteredSelected = filteredList.length > 0 && filteredList.every(p => selectedIds.has(p.proxyId))
  const someFilteredSelected = filteredList.some(p => selectedIds.has(p.proxyId))
  const cleanupProxyIds = useMemo(
    () => getCleanupProxyIds(proxies),
    [proxies],
  )

  const deletionIDs = deleteConfirmOpen && deletingId ? [deletingId]
    : sourceDeleteConfirmOpen && deletingSource ? proxies.filter(item => item.sourceId === deletingSource.sourceId).map(item => item.proxyId)
    : batchDeleteConfirmOpen ? [...selectedIds]
    : deleteTimeoutConfirmOpen ? cleanupProxyIds : []
  const deletionImpact = useProxyDeletionImpact(deletionIDs.length ? JSON.stringify(deletionIDs.slice().sort()) : '')

  const previewCountryOptions = useMemo(() => {
    const countries = new Set<string>()
    Object.values(previewIPHealthMap).forEach(result => {
      const country = (result?.country || '').trim()
      if (result?.ok && country) countries.add(country)
    })
    return [
      { value: 'all', label: '全部地区' },
      ...Array.from(countries).sort((a, b) => a.localeCompare(b)).map(country => ({ value: country, label: country })),
    ]
  }, [previewIPHealthMap])

  const filteredPreviewList = useMemo(() => {
    const keyword = normalizePreviewSearchText(previewKeyword)
    return previewList.filter(item => {
      const latency = previewLatencyMap[item.proxyId]
      if (!previewLatencyMatchesFilter(latency, previewLatencyFilter)) return false

      const health = previewIPHealthMap[item.proxyId]
      const checking = previewCheckingIPHealthIds.has(item.proxyId)
      if (!previewHealthMatchesFilter(health, checking, previewHealthFilter)) return false

      if (previewCountryFilter !== 'all' && (health?.country || '') !== previewCountryFilter) return false

      if (!keyword) return true
      const searchText = [
        item.proxyName,
        item.groupName,
        item.type,
        item.server,
        item.port,
        health?.ip,
        health?.country,
        health?.region,
        health?.city,
        health?.asOrganization,
        health?.fraudScore,
        health?.isResidential ? '住宅 residential' : '机房 datacenter',
      ].map(normalizePreviewSearchText).join(' ')
      return searchText.includes(keyword)
    })
  }, [
    previewList,
    previewKeyword,
    previewLatencyFilter,
    previewHealthFilter,
    previewCountryFilter,
    previewLatencyMap,
    previewIPHealthMap,
    previewCheckingIPHealthIds,
  ])

  const previewSelectedCount = previewSelectedIds.size
  const previewSelectedItems = useMemo(
    () => previewList.filter(item => previewSelectedIds.has(item.proxyId)),
    [previewList, previewSelectedIds],
  )
  const previewAllFilteredSelected = filteredPreviewList.length > 0 && filteredPreviewList.every(p => previewSelectedIds.has(p.proxyId))
  const previewSomeFilteredSelected = filteredPreviewList.some(p => previewSelectedIds.has(p.proxyId))
  const previewHasActiveFilter = !!previewKeyword.trim() || previewLatencyFilter !== 'all' || previewHealthFilter !== 'all' || previewCountryFilter !== 'all'
  const previewTestableList = filteredPreviewList.filter(p => p.proxyConfig !== 'direct://')

  useEffect(() => {
    if (previewSelectionSyncTick === 0) return
    setPreviewSelectedIds(new Set(filteredPreviewList.map(item => item.proxyId)))
  }, [previewSelectionSyncTick])

  const requestPreviewSelectionSync = () => {
    setPreviewSelectionSyncTick(value => value + 1)
  }

  const buildCurrentPreviewSourceFilterJson = () => buildSourceRefreshFilterSnapshot(
    previewKeyword,
    previewLatencyFilter,
    previewHealthFilter,
    previewCountryFilter,
    Object.keys(previewIPHealthMap).length > 0
  )

  const previewSelectedIsWholeFilteredSet = previewHasActiveFilter &&
    previewSelectedItems.length === filteredPreviewList.length &&
    filteredPreviewList.every(item => previewSelectedIds.has(item.proxyId))
  const previewFirstBatchContainsEveryNode = savedImportBatches.length === 0 &&
    !previewHasActiveFilter && previewSelectedItems.length === previewList.length
  const previewSelectionRuleJson = previewSelectedIsWholeFilteredSet
    ? buildCurrentPreviewSourceFilterJson()
    : previewFirstBatchContainsEveryNode
      ? ''
      : buildExactSourceRefreshFilter(previewSelectedItems.map(item => applyImportNamePrefix(item.proxyName, importNamePrefix)))
  const previewSelectionRuleLabel = sourceRefreshFilterLabel(previewSelectionRuleJson) === '-'
    ? '全部节点'
    : sourceRefreshFilterLabel(previewSelectionRuleJson)

  const resetPreviewDetectionState = () => {
    setPreviewSelectedIds(new Set())
    setPreviewKeyword('')
    setPreviewLatencyFilter('all')
    setPreviewHealthFilter('all')
    setPreviewCountryFilter('all')
    setPreviewSelectionSyncTick(0)
    resetPreviewProbeState()
  }

  const handleToggleAll = () => {
    if (allFilteredSelected) {
      setSelectedIds(prev => {
        const next = new Set(prev)
        filteredList.forEach(p => next.delete(p.proxyId))
        return next
      })
    } else {
      setSelectedIds(prev => {
        const next = new Set(prev)
        filteredList.filter(p => !BUILTIN_PROXY_IDS.has(p.proxyId)).forEach(p => next.add(p.proxyId))
        return next
      })
    }
  }

  const handleToggleOne = (proxyId: string) => {
    if (BUILTIN_PROXY_IDS.has(proxyId)) return
    setSelectedIds(prev => {
      const next = new Set(prev)
      next.has(proxyId) ? next.delete(proxyId) : next.add(proxyId)
      return next
    })
  }

  const handleBatchDeleteConfirm = async () => {
    const deleteIds = new Set(selectedIds)
    try {
      let removedCount = 0
      await saveLatestProxies(latest => {
        removedCount = latest.filter(p => deleteIds.has(p.proxyId)).length
        return latest.filter(p => !deleteIds.has(p.proxyId))
      })
      if (removedCount === 0) {
        toast.info('选中的代理已经被其他窗口删除')
      } else {
        toast.success(`已删除 ${removedCount} 个代理`)
      }
      setSelectedIds(new Set())
    } catch (error: unknown) {
      toast.error(resolveActionErrorMessage(error, '删除失败'))
    }
  }

  const handleDeleteTimeoutConfirm = async () => {
    const deleteIds = new Set(cleanupProxyIds)
    if (deleteIds.size === 0) {
      setDeleteTimeoutConfirmOpen(false)
      toast.info('没有可删除的测延迟超时或 IP 健康失败节点')
      return
    }
    try {
      let removedCount = 0
      await saveLatestProxies(latest => {
        removedCount = latest.filter(p => deleteIds.has(p.proxyId)).length
        return latest.filter(p => !deleteIds.has(p.proxyId))
      })
      removeProbeResults(deleteIds)
      setSelectedIds(prev => {
        const next = new Set(prev)
        deleteIds.forEach(id => next.delete(id))
        return next
      })
      if (removedCount === 0) {
        toast.info('测延迟超时或 IP 健康失败节点已经被其他窗口处理')
      } else {
        toast.success(`已删除 ${removedCount} 个测延迟超时或 IP 健康失败节点`)
      }
    } catch (error: unknown) {
      toast.error(resolveActionErrorMessage(error, '删除失败'))
    } finally {
      setDeleteTimeoutConfirmOpen(false)
    }
  }

  const runBatchProbe = async (
    items: ProxyDisplayInfo[],
    notify = true,
    trigger = 'manual',
    shouldContinue: () => boolean = () => true,
  ) => {
    if (batchProbeRunningRef.current) return false
    const testable = items.filter(p => p.proxyConfig !== 'direct://' && p.proxyId !== '__local__')
    if (testable.length === 0) {
      if (notify) toast.info('当前没有可批量检测的代理节点')
      return false
    }

    batchProbeRunningRef.current = true
    setBatchProbing(true)
    try {
      await runTestAll(testable, trigger)
      if (!shouldContinue()) return false
      await runCheckAllIPHealth(testable, notify, trigger)
      return true
    } catch (error: unknown) {
      if (notify) toast.error(error instanceof Error ? error.message : '批量检测失败')
      return false
    } finally {
      batchProbeRunningRef.current = false
      setBatchProbing(false)
    }
  }

  const handleOpenBatchProbePolicy = () => {
    if (selectedIds.size === 0) return
    setBatchProbePolicy(defaultProbePolicy('inherit'))
    setBatchProbePolicyModalOpen(true)
  }

  const handleSaveBatchProbePolicy = async () => {
    const selected = new Set(selectedIds)
    if (selected.size === 0) {
      setBatchProbePolicyModalOpen(false)
      return
    }
    setSaving(true)
    try {
      let updatedCount = 0
      await saveLatestProxies(latest => latest.map(proxy => {
        if (!selected.has(proxy.proxyId) || BUILTIN_PROXY_IDS.has(proxy.proxyId)) return proxy
        updatedCount += 1
        return { ...proxy, probePolicyJson: JSON.stringify(batchProbePolicy) }
      }))
      setBatchProbePolicyModalOpen(false)
      toast.success(`已更新 ${updatedCount} 个节点的检测路径`)
    } catch (error: unknown) {
      toast.error(resolveActionErrorMessage(error, '批量设置检测路径失败'))
    } finally {
      setSaving(false)
    }
  }

  const handleBatchProbe = () => {
    void runBatchProbe(filteredList, true, 'manual-button')
  }

  const handleToggleAllPreview = () => {
    if (previewAllFilteredSelected) {
      setPreviewSelectedIds(prev => {
        const next = new Set(prev)
        filteredPreviewList.forEach(p => next.delete(p.proxyId))
        return next
      })
    } else {
      setPreviewSelectedIds(prev => {
        const next = new Set(prev)
        filteredPreviewList.forEach(p => next.add(p.proxyId))
        return next
      })
    }
  }

  const handleTogglePreviewOne = (proxyId: string) => {
    setPreviewSelectedIds(prev => {
      const next = new Set(prev)
      next.has(proxyId) ? next.delete(proxyId) : next.add(proxyId)
      return next
    })
  }

  const handleSelectOnlyFilteredPreview = () => {
    if (filteredPreviewList.length === 0) {
      toast.info('当前筛选没有可选择的代理')
      return
    }
    setPreviewSelectedIds(new Set(filteredPreviewList.map(item => item.proxyId)))
  }

  const removePreviewItems = (removeIds: Set<string>, trackIgnored = true) => {
    if (removeIds.size === 0) return
    const removedNames = previewList
      .filter(item => removeIds.has(item.proxyId))
      .map(item => item.proxyName)
    setPreviewList(prev => prev.filter(item => !removeIds.has(item.proxyId)))
    setPreviewSelectedIds(prev => {
      const next = new Set(prev)
      removeIds.forEach(id => next.delete(id))
      return next
    })
    removePreviewProbeResults(removeIds)
    if (trackIgnored) {
      setRemovedPreviewProxyNames(prev => [...prev, ...removedNames])
    }
  }

  const handlePreviewKeywordChange = (value: string) => {
    setPreviewKeyword(value)
    requestPreviewSelectionSync()
  }

  const handlePreviewLatencyFilterChange = (value: PreviewLatencyFilter) => {
    setPreviewLatencyFilter(value)
    requestPreviewSelectionSync()
  }

  const handlePreviewHealthFilterChange = (value: PreviewHealthFilter) => {
    setPreviewHealthFilter(value)
    requestPreviewSelectionSync()
  }

  const handlePreviewCountryFilterChange = (value: string) => {
    setPreviewCountryFilter(value)
    requestPreviewSelectionSync()
  }

  const handlePreviewTestAll = async () => {
    await runPreviewTestAll(previewTestableList)
    if (previewHasActiveFilter) requestPreviewSelectionSync()
  }

  const handlePreviewCheckIPHealth = async () => {
    await runPreviewCheckIPHealth(previewTestableList)
    if (previewHasActiveFilter) requestPreviewSelectionSync()
  }

  const renderLatency = (record: ProxyDisplayInfo) => {
    if (record.proxyConfig === 'direct://') {
      return <span className="text-[var(--color-text-muted)] text-xs">不适用</span>
    }
    const meta = parseProbeMeta(record.lastProbeMetaJson)
    if (meta?.status === 'front_unavailable') return <span className="text-[var(--color-warning)] text-xs" title={meta.error}>等待前置</span>
    if (meta?.status === 'config_error') return <span className="text-[var(--color-warning)] text-xs" title={meta.error}>配置错误</span>
    const val = latencyMap[record.proxyId]
    if (val === undefined) return <span className="text-[var(--color-text-muted)] text-xs">-</span>
    if (val === -1) return <span className="text-[var(--color-text-muted)] text-xs animate-pulse">测延迟中...</span>
    if (val === -2) return <span className="text-[var(--color-error)] text-xs">超时</span>
    if (val === -3) return <span className="text-[var(--color-text-muted)] text-xs">不支持</span>
    const color = val < 200 ? 'text-[var(--color-success)]' : val < 500 ? 'text-[var(--color-warning)]' : 'text-[var(--color-error)]'
    return <span className={`text-xs font-medium ${color}`}>{val} ms</span>
  }

  const renderIPHealth = (record: ProxyDisplayInfo) => {
    if (record.proxyConfig === 'direct://') {
      return <div className={IP_HEALTH_CELL_CLASS}><span className="text-[var(--color-text-muted)] text-xs">不适用</span></div>
    }
    if (checkingIPHealthIds.has(record.proxyId)) {
      const progress = proxyIPHealthProgressLabel(ipHealthProgressMap[record.proxyId])
      return <div className={IP_HEALTH_CELL_CLASS}><span className="truncate text-xs text-[var(--color-text-muted)] animate-pulse" title={progress}>{progress}</span></div>
    }

    const meta = parseProbeMeta(record.lastProbeMetaJson)
    if (meta?.status === 'front_unavailable') {
      return <div className={IP_HEALTH_CELL_CLASS}><span className="text-xs text-[var(--color-warning)] truncate" title={meta.error || '当前没有健康且协议兼容的前置节点'}>等待前置</span></div>
    }
    if (meta?.status === 'config_error') {
      return <div className={IP_HEALTH_CELL_CLASS}><span className="text-xs text-[var(--color-warning)] truncate" title={meta.error || '检测路径配置错误'}>配置错误</span></div>
    }
    const result = ipHealthMap[record.proxyId]
    if (!result) return <div className={IP_HEALTH_CELL_CLASS}><span className="text-[var(--color-text-muted)] text-xs">-</span></div>
    if (!result.ok) {
      return (
        <div className={IP_HEALTH_CELL_CLASS}>
          <div className={IP_HEALTH_INFO_CLASS}>
            <span className="text-xs text-[var(--color-error)] truncate" title={result.error || '检测失败'}>失败</span>
          </div>
          <IPHealthDetailButton onOpen={() => openIPHealthDetail(record.proxyId)} />
        </div>
      )
    }

    const compactHealth = proxyIPHealthCompactData(result)
    return (
      <div className={IP_HEALTH_CELL_CLASS}>
        <div className={IP_HEALTH_INFO_CLASS}>
          <div className="truncate text-xs text-[var(--color-text-primary)]" title={compactHealth.title}>{result.ip || '-'}</div>
          <div className="truncate text-[10px] text-[var(--color-success)]" title={compactHealth.title}>
            {compactHealth.countryCode} · {compactHealth.healthValue} · {compactHealth.region}
          </div>
        </div>
        <IPHealthDetailButton onOpen={() => openIPHealthDetail(record.proxyId)} />
      </div>
    )
  }

  const renderPreviewLatency = (record: ProxyDisplayInfo) => {
    if (record.proxyConfig === 'direct://') {
      return <span className="text-[var(--color-text-muted)] text-xs">不适用</span>
    }
    const val = previewLatencyMap[record.proxyId]
    if (val === undefined) return <span className="text-[var(--color-text-muted)] text-xs">-</span>
    if (val === -1) return <span className="text-[var(--color-text-muted)] text-xs animate-pulse">测延迟中...</span>
    if (val === -2) return <span className="text-[var(--color-error)] text-xs">超时</span>
    if (val === -3) return <span className="text-[var(--color-text-muted)] text-xs">不支持</span>
    const color = val < 200 ? 'text-[var(--color-success)]' : val < 500 ? 'text-[var(--color-warning)]' : 'text-[var(--color-error)]'
    return <span className={`text-xs font-medium ${color}`}>{val} ms</span>
  }

  const openPreviewIPHealthDetail = (proxyId: string) => {
    openIPHealthDetailResult(previewIPHealthMap[proxyId])
  }

  const renderPreviewIPHealth = (record: ProxyDisplayInfo) => {
    if (record.proxyConfig === 'direct://') {
      return <div className={IP_HEALTH_CELL_CLASS}><span className="text-[var(--color-text-muted)] text-xs">不适用</span></div>
    }
    if (previewCheckingIPHealthIds.has(record.proxyId)) {
      const progress = proxyIPHealthProgressLabel(previewIPHealthProgressMap[record.proxyId])
      return <div className={IP_HEALTH_CELL_CLASS}><span className="truncate text-xs text-[var(--color-text-muted)] animate-pulse" title={progress}>{progress}</span></div>
    }

    const result = previewIPHealthMap[record.proxyId]
    if (!result) return <div className={IP_HEALTH_CELL_CLASS}><span className="text-[var(--color-text-muted)] text-xs">-</span></div>
    if (!result.ok) {
      return (
        <div className={IP_HEALTH_CELL_CLASS}>
          <div className={IP_HEALTH_INFO_CLASS}>
            <span className="text-xs text-[var(--color-error)] truncate" title={result.error || '检测失败'}>失败</span>
          </div>
          <IPHealthDetailButton onOpen={() => openPreviewIPHealthDetail(record.proxyId)} />
        </div>
      )
    }

    const compactHealth = proxyIPHealthCompactData(result)
    return (
      <div className={IP_HEALTH_CELL_CLASS}>
        <div className={IP_HEALTH_INFO_CLASS}>
          <div className="truncate text-xs text-[var(--color-text-primary)]" title={compactHealth.title}>{result.ip || '-'}</div>
          <div className="truncate text-[10px] text-[var(--color-success)]" title={compactHealth.title}>
            {compactHealth.countryCode} · {compactHealth.healthValue} · {compactHealth.region}
          </div>
        </div>
        <IPHealthDetailButton onOpen={() => openPreviewIPHealthDetail(record.proxyId)} />
      </div>
    )
  }

  const toggleVisibleColumn = (key: string) => {
    setVisibleColumnKeys(prev => toggleColumnKeys(prev, key, PROXY_COLUMN_OPTIONS))
  }

  const toggleVisibleSourceColumn = (key: string) => {
    setVisibleSourceColumnKeys(prev => toggleColumnKeys(prev, key, PROXY_SOURCE_COLUMN_OPTIONS))
  }

  const toggleVisibleRouteColumn = (key: string) => {
    setVisibleRouteColumnKeys(prev => toggleColumnKeys(prev, key, PROXY_ROUTE_COLUMN_OPTIONS))
  }

  const allColumns: TableColumn<ProxyDisplayInfo>[] = [
    {
      key: 'checkbox',
      title: '',
      width: '40px',
      render: (_, record) => (
        <ProxyCheckbox
          checked={selectedIds.has(record.proxyId)}
          disabled={BUILTIN_PROXY_IDS.has(record.proxyId)}
          onChange={() => handleToggleOne(record.proxyId)}
          stopPropagation
          ariaLabel={`选择代理节点 ${record.proxyName}`}
        />
      ),
    },
    { key: 'proxyName', title: '代理名称', width: '180px', sortable: true, render: (_, record) => (
      <div className="min-w-0"><div className="truncate">{record.proxyName}</div><div className="text-[10px] text-[var(--color-text-muted)] truncate" title={formatProxyAvailabilityTooltip(proxies.find(item => item.proxyId === record.proxyId) || {})}>{formatProxyAvailabilityLabel(proxies.find(item => item.proxyId === record.proxyId) || {})}</div></div>
    ) },
    { key: 'groupName', title: '分组', width: '100px', sortable: true, render: (val) => val ? <span className="px-1.5 py-0.5 text-xs rounded bg-[var(--color-accent)]/10 text-[var(--color-accent)]">{String(val)}</span> : '-' },
    {
      key: 'source',
      title: '来源',
      width: '180px',
      render: (_, record) => {
        if (!record.sourceUrl) return '-'
        const host = sourceHostLabel(record.sourceUrl)
        return (
          <div className="text-xs leading-5">
            <div className="text-[var(--color-text-primary)] truncate" title={record.sourceUrl}>{host}</div>
            <div className="text-[var(--color-text-muted)]">
              {globalAutoRefreshEnabled ? `自动刷新 ${globalRefreshInterval} 分钟（全局）` : '手动刷新'}
            </div>
          </div>
        )
      },
    },
    { key: 'type', title: '类型', width: '90px', sortable: true },
    { key: 'server', title: '服务器', width: '180px', sortable: true },
    { key: 'port', title: '端口', width: '80px', sortable: true, render: (val) => String(val ?? '-') || '-' },
    {
      key: 'latency',
      title: '延迟',
      width: '90px',
      sortable: true,
      render: (_, record) => renderLatency(record),
    },
    {
      key: 'probePath',
      title: '检测路径',
      width: '170px',
      headerAlign: 'center',
      render: (_, record) => renderProbePath(record),
    },
    {
      key: 'ipHealth',
      title: 'IP健康',
      width: '220px',
      headerAlign: 'center',
      render: (_, record) => renderIPHealth(record),
    },
    {
      key: 'actions',
      title: '操作',
      width: '220px',
      headerAlign: 'center',
      fixed: 'right',
      fixedWidth: true,
      render: (_, record) => (
        <ProxyRowActions
          record={record}
          latencyValue={latencyMap[record.proxyId]}
          checkingIPHealth={checkingIPHealthIds.has(record.proxyId)}
          onTest={handleTestOne}
          onCheckIPHealth={handleCheckOneIPHealth}
          onEdit={handleEdit}
          onDelete={handleDeleteClick}
        />
      ),
    },
  ]

  const handleRemovePreviewProxy = (proxyId: string) => {
    removePreviewItems(new Set([proxyId]))
  }

  const previewColumns: TableColumn<ProxyDisplayInfo>[] = [
    {
      key: 'checkbox',
      title: (
        <ProxyCheckbox
          checked={previewAllFilteredSelected}
          indeterminate={previewSomeFilteredSelected && !previewAllFilteredSelected}
          onChange={handleToggleAllPreview}
          stopPropagation
          ariaLabel="选择当前筛选结果"
          title="选择当前筛选结果"
        />
      ),
      width: '36px',
      render: (_, record) => (
        <ProxyCheckbox
          checked={previewSelectedIds.has(record.proxyId)}
          onChange={() => handleTogglePreviewOne(record.proxyId)}
          stopPropagation
          ariaLabel={`选择待导入代理 ${record.proxyName}`}
        />
      ),
    },
    {
      key: 'proxyName',
      title: '代理名称',
      width: '220px',
      render: (_, record) => (
        <div className="min-w-0">
          <div className="truncate text-[var(--color-text-primary)]" title={record.proxyName}>{record.proxyName}</div>
          {record.groupName && <div className="text-[11px] text-[var(--color-text-muted)] truncate">{record.groupName}</div>}
        </div>
      ),
    },
    { key: 'type', title: '类型', width: '80px' },
    { key: 'server', title: '服务器', width: '170px', render: (val) => <span className="truncate block max-w-[170px]" title={String(val ?? '-')}>{String(val ?? '-')}</span> },
    { key: 'port', title: '端口', width: '70px', render: (val) => String(val ?? '-') || '-' },
    {
      key: 'latency',
      title: '延迟',
      width: '90px',
      render: (_, record) => renderPreviewLatency(record),
    },
    {
      key: 'ipHealth',
      title: 'IP健康',
      width: '220px',
      render: (_, record) => renderPreviewIPHealth(record),
    },
    {
      key: 'probePath',
      title: '检测路径',
      width: '170px',
      render: (_, record) => renderProbePath(record),
    },
    {
      key: 'actions',
      title: '操作',
      width: '96px',
      render: (_, record) => (
        <Button
          size="sm"
          variant="danger"
          onClick={() => handleRemovePreviewProxy(record.proxyId)}
        >
          删除
        </Button>
      ),
    },
  ]

  const handleEdit = (record: ProxyDisplayInfo) => {
    const proxy = proxies.find(p => p.proxyId === record.proxyId)
    if (proxy) {
      const localConfig = proxy.proxyId === '__local__' ? parseDirectProxyConfig(proxy.proxyConfig) : null
      setEditingProxy(proxy)
      setEditForm({
        proxyName: proxy.proxyName,
        proxyConfig: proxy.proxyConfig,
        dnsServers: proxy.dnsServers || '',
        groupName: proxy.groupName || '',
        proxyType: localConfig?.protocol || 'http',
        proxyServer: localConfig?.server || '',
        proxyPort: localConfig?.port || '',
        proxyUsername: localConfig?.username || '',
        proxyPassword: localConfig?.password || '',
        probePolicy: proxy.proxyId === '__local__' || proxy.proxyId === '__direct__'
          ? defaultProbePolicy('direct')
          : parseProbePolicy(proxy.probePolicyJson, 'inherit'),
        allowAutoProbeFront: proxy.proxyId === '__local__' || proxy.proxyId === '__direct__'
          ? false
          : proxy.allowAutoProbeFront !== false,
      })
      setEditModalOpen(true)
    }
  }

  const renderProbePath = (record: ProxyDisplayInfo) => {
    const policy = parseProbePolicy(record.probePolicyJson)
    const meta = parseProbeMeta(record.lastProbeMetaJson)
    if (meta?.status === 'front_unavailable') {
      return <div className="text-xs text-[var(--color-warning)]" title={meta.error}><div>等待前置</div><div className="truncate text-[11px] text-[var(--color-text-muted)]">目标节点未判定失效</div></div>
    }
    if (meta?.status === 'config_error') return <div className="text-xs text-[var(--color-warning)]" title={meta.error}>配置错误</div>
    if (meta?.probeMode === 'chain' || policy.mode === 'chain') {
      const front = meta?.actualFrontProxyName || meta?.actualFrontProxyId || (policy.frontTargetType === 'country' ? policy.frontCountry : '') || '自动健康前置'
      const replaced = meta?.frontSelection === 'auto_fallback' ? ' · 已自动替换' : ''
      return <div className="text-xs"><div className="text-[var(--color-text-primary)]">链式检测{replaced}</div><div className="truncate text-[11px] text-[var(--color-text-muted)]" title={front}>{front} → 当前节点</div></div>
    }
    if (policy.mode === 'inherit') {
      const inherited = record.sourceId ? parseProbePolicy(sourcePolicies[record.sourceId]?.probePolicyJson, 'direct') : defaultProbePolicy('direct')
      return <span className="text-xs text-[var(--color-text-muted)]" title={probePolicyLabel(inherited)}>继承资源 · {probePolicyLabel(inherited)}</span>
    }
    return <span className="text-xs text-[var(--color-text-muted)]">直接检测</span>
  }

  const handleSaveProxy = async () => {
    if (!editForm.proxyName.trim()) { toast.error('请输入代理名称'); return }
    if (!editingProxy) return
    let nextProxyConfig = editForm.proxyConfig
    if (editingProxy.proxyId === '__local__') {
      try {
        nextProxyConfig = buildDirectProxyConfigFromParts(
          editForm.proxyType,
          editForm.proxyServer,
          editForm.proxyPort,
          editForm.proxyUsername,
          editForm.proxyPassword,
        )
      } catch (error: unknown) {
        toast.error(error instanceof Error ? error.message : '代理配置无效')
        return
      }
    }
    setSaving(true)
    try {
      const latest = await fetchLatestProxyList()
      if (!latest.some(p => p.proxyId === editingProxy.proxyId)) {
        setEditModalOpen(false)
        setEditingProxy(null)
        toast.error('这个代理已被其他窗口删除，请重新选择')
        return
      }
      const newProxies = latest.map(p =>
        p.proxyId === editingProxy.proxyId
          ? {
              ...p,
              proxyName: editForm.proxyName,
              proxyConfig: nextProxyConfig,
              dnsServers: editForm.dnsServers,
              groupName: editForm.groupName,
              probePolicyJson: JSON.stringify(editingProxy.proxyId === '__local__' ? defaultProbePolicy('direct') : editForm.probePolicy),
              allowAutoProbeFront: editingProxy.proxyId === '__local__' ? false : editForm.allowAutoProbeFront,
            }
          : p
      )
      await saveProxies(newProxies)
      setEditModalOpen(false)
      toast.success('代理已更新')
    } catch (error: unknown) {
      toast.error(resolveActionErrorMessage(error, '保存失败'))
    } finally {
      setSaving(false)
    }
  }

  const handleDeleteClick = (proxyId: string) => {
    setDeletingId(proxyId)
    setDeleteConfirmOpen(true)
  }

  const handleDeleteConfirm = async () => {
    if (!deletingId) return
    try {
      const latest = await fetchLatestProxyList()
      if (!latest.some(p => p.proxyId === deletingId)) {
        setSelectedIds(prev => { const next = new Set(prev); next.delete(deletingId); return next })
        setDeletingId(null)
        toast.info('这个代理已经被其他窗口删除')
        return
      }
      const newProxies = latest.filter(p => p.proxyId !== deletingId)
      await saveProxies(newProxies)
      setSelectedIds(prev => { const next = new Set(prev); next.delete(deletingId); return next })
      toast.success('代理已删除')
    } catch (error: unknown) {
      toast.error(resolveActionErrorMessage(error, '删除失败'))
    }
    setDeletingId(null)
  }

  const handleImportModeChange = (nextMode: ProxyImportMode) => {
    setImportMode(nextMode)
    setImportResolvedUrl('')
    if (nextMode !== 'clash') {
      setImportUrl('')
      setImportDnsServers('')
    }
  }

  const handleOpenImportCenter = (mode: ProxyImportMode = 'clash') => {
    setImportMode(mode)
    setImportModalOpen(true)
  }

  const handleCloseImportWorkspace = () => {
    if (importing || fetchingImportUrl) return
    setImportModalOpen(false)
    setPreviewModalOpen(false)
    setPreviewWorkspaceStep('select')
    setSavedImportBatches([])
    setImportUrl('')
    setImportResolvedUrl('')
    setImportText('')
    setImportDnsServers('')
    setImportNamePrefix('')
    setImportGroupName('')
    setImportSourceName('')
    setImportProbePolicy(defaultProbePolicy('direct'))
    setImportSourceFetchPolicy(defaultProbePolicy('direct'))
    setDirectImportForm({ ...INITIAL_DIRECT_IMPORT_FORM })
    setDirectImportText('')
    setPreviewList([])
    resetPreviewDetectionState()
    setRemovedPreviewProxyNames([])
  }

  const handleEditSource = (source: URLImportSourceMeta) => {
    const policy = sourcePolicies[source.sourceId]
    setEditingSource(source)
    setSourceEditForm({
      sourceUrl: source.sourceUrl,
      sourceDisplayName: source.sourceDisplayName,
      groupName: source.sourceGroupName,
      namePrefix: source.sourceNamePrefix,
      dnsServers: source.sourceDnsServers,
      nodeProbePolicy: parseProbePolicy(policy?.probePolicyJson, 'direct'),
      sourceFetchPolicy: parseProbePolicy(policy?.fetchPolicyJson, 'direct'),
    })
    setSourceQuarantine([])
    void fetchBrowserProxySourceQuarantine(source.sourceId)
      .then(setSourceQuarantine)
      .catch(() => undefined)
    setSourceEditModalOpen(true)
  }

  const handleImportProbePolicyChange = (policy: BrowserProxyProbePolicy) => {
    setImportProbePolicy(policy)
    setPreviewList(current => current.map(item => ({ ...item, probePolicyJson: JSON.stringify(policy) })))
  }

  const handleSaveSource = async () => {
    if (!editingSource) return
    const nextURL = sourceEditForm.sourceUrl.trim()
    if (!nextURL) {
      toast.error('订阅 URL 不能为空')
      return
    }
    if (!parseManualSourceURL(nextURL)) {
      try {
        const parsed = new URL(nextURL)
        if (!['http:', 'https:'].includes(parsed.protocol)) {
          toast.error('订阅 URL 仅支持 HTTP / HTTPS；手动资源请保留 manual-* 标识')
          return
        }
      } catch {
        toast.error('订阅 URL 格式无效')
        return
      }
    }

    const nextGroup = sourceEditForm.groupName.trim()
    const nextDisplayName = sourceEditForm.sourceDisplayName.trim()
    const nextPrefix = sourceEditForm.namePrefix.trim()
    const nextDNS = sourceEditForm.dnsServers.trim()
    if (!nextDisplayName) {
      toast.error('资源名称不能为空')
      return
    }

    try {
      const latest = await fetchLatestProxyList()
      if (!latest.some(item => (item.sourceId || '').trim() === editingSource.sourceId)) {
        setSourceEditModalOpen(false)
        setEditingSource(null)
        toast.error('这个订阅已被其他窗口删除，请重新选择')
        return
      }
      const updated = latest.map(item => {
        if ((item.sourceId || '').trim() !== editingSource.sourceId) return item
        return {
          ...item,
          proxyName: renameSourceProxyName(item.proxyName, editingSource.sourceNamePrefix, nextPrefix),
          sourceDisplayName: nextDisplayName,
          groupName: nextGroup || undefined,
          dnsServers: nextDNS || undefined,
          sourceUrl: nextURL,
          sourceNamePrefix: nextPrefix || undefined,
        }
      })
      await saveProxies(updated)
      const savedPolicy = await saveBrowserProxySourcePolicy({
        sourceId: editingSource.sourceId,
        probePolicyJson: JSON.stringify(sourceEditForm.nodeProbePolicy),
        fetchPolicyJson: JSON.stringify(sourceEditForm.sourceFetchPolicy),
        updatedAt: '',
      })
      setSourcePolicies(current => ({ ...current, [savedPolicy.sourceId]: savedPolicy }))
      updateSourceArchive(current => current.map(item => {
        if (item.sourceId !== editingSource.sourceId) return item
        return normalizeSourceMeta({
          ...item,
          sourceDisplayName: nextDisplayName,
          sourceUrl: nextURL,
          sourceGroupName: nextGroup,
          sourceNamePrefix: nextPrefix,
          sourceDnsServers: nextDNS,
        })
      }))
      setSourceEditModalOpen(false)
      setEditingSource(null)
      toast.success('订阅已更新')
    } catch (error: unknown) {
      toast.error(resolveActionErrorMessage(error, '订阅保存失败'))
    }
  }

  const handleDeleteSourceClick = (source: URLImportSourceMeta) => {
    setDeletingSource(source)
    setSourceDeleteConfirmOpen(true)
  }

  const handleRecoverSourceQuarantine = async (item: ProtoBrowserProxySourceQuarantine) => {
    const actionKey = `${item.sourceId}:${item.nodeKey}:recover`
    setSourceQuarantineActionKey(actionKey)
    try {
      await recoverBrowserProxySourceQuarantine(item.sourceId, item.nodeKey)
      setSourceQuarantine(current => current.filter(value => value.nodeKey !== item.nodeKey))
      toast.success('已解除节点隔离；下次订阅刷新可重新导入')
    } catch (error: unknown) {
      toast.error(resolveActionErrorMessage(error, '解除隔离失败'))
    } finally {
      setSourceQuarantineActionKey('')
    }
  }

  const handleRetrySourceQuarantine = async (item: ProtoBrowserProxySourceQuarantine) => {
    const actionKey = `${item.sourceId}:${item.nodeKey}:retry`
    setSourceQuarantineActionKey(actionKey)
    try {
      await retryBrowserProxySourceQuarantine(item.sourceId, item.nodeKey)
      setSourceQuarantine(await fetchBrowserProxySourceQuarantine(item.sourceId))
      await loadProxies(true)
      toast.success('已重新拉取订阅并恢复可重试节点')
    } catch (error: unknown) {
      toast.error(resolveActionErrorMessage(error, '立即重试失败'))
    } finally {
      setSourceQuarantineActionKey('')
    }
  }

	const handleDeleteSourceConfirm = async () => {
		if (!deletingSource) return
		try {
			await deleteBrowserProxySourcePolicy(deletingSource.sourceId)
			clearSourceIgnoredProxyNames(deletingSource.sourceId)
			setSourcePolicies(current => {
        const next = { ...current }
        delete next[deletingSource.sourceId]
        return next
			})
			updateSourceArchive(current => current.filter(item => item.sourceId !== deletingSource.sourceId))
			await loadProxies(true)
			setDeletingSource(null)
			toast.success('订阅及其关联节点已彻底删除')
    } catch (error: unknown) {
      toast.error(resolveActionErrorMessage(error, '订阅删除失败'))
    }
  }

  const handleFetchImportURL = async () => {
    const targetURL = importUrl.trim()
    if (!targetURL) {
      toast.error('请输入订阅 URL')
      return
    }

    setFetchingImportUrl(true)
    try {
      const result = await fetchClashImportFromURL(targetURL, JSON.stringify(importSourceFetchPolicy))
      const content = (result?.content || '').trim()
      if (!content) {
        throw new Error('订阅内容为空')
      }

      setImportResolvedUrl((result?.url || targetURL).trim())
      setImportText(content)

      if (!importDnsServers.trim() && typeof result?.dnsServers === 'string' && result.dnsServers.trim()) {
        setImportDnsServers(result.dnsServers.trim())
      }
      if (!importGroupName.trim() && typeof result?.suggestedGroup === 'string' && result.suggestedGroup.trim()) {
        setImportGroupName(result.suggestedGroup.trim())
      }

      toast.success(`URL 获取成功，检测到 ${Math.max(0, Number(result?.proxyCount || 0))} 个代理`)
    } catch (error: unknown) {
      setImportResolvedUrl('')
      toast.error(resolveActionErrorMessage(error, 'URL 获取失败'))
    } finally {
      setFetchingImportUrl(false)
    }
  }

  const handleParseImport = () => {
    try {
      const candidates = importMode === 'clash'
        ? buildImportCandidatesFromClash(parseClashImportText(importText), '')
        : [
            ...parseDirectProxyBatchText(directImportText, directImportForm.protocol),
            ...(directImportForm.server.trim() || directImportForm.port.trim()
              ? [buildDirectImportCandidate(directImportForm)]
              : []),
          ]
      if (!candidates.length) {
        toast.error('未解析到可导入代理')
        return
      }
      const preview = buildImportPreview(candidates, '')
        .map(item => ({ ...item, probePolicyJson: JSON.stringify(importProbePolicy) }))
      resetPreviewDetectionState()
      setRemovedPreviewProxyNames([])
      setSavedImportBatches([])
      setPreviewWorkspaceStep('select')
      setImportSourceName('')
      setImportNamePrefix('')
      setPreviewList(preview)
      setPreviewSelectedIds(new Set(preview.map(item => item.proxyId)))
      setImportModalOpen(false)
      setPreviewModalOpen(true)
    } catch (error: unknown) {
      toast.error(`解析失败: ${resolveActionErrorMessage(error, '未知错误')}`)
    }
  }

  const handleBeginImportClassification = () => {
    if (previewSelectedCount === 0) {
      toast.error('请至少选择 1 个节点')
      return
    }
    setPreviewWorkspaceStep('classify')
  }

  const handleSaveImportBatch = async () => {
    const selectedPreviewList = previewList.filter(item => previewSelectedIds.has(item.proxyId))
    if (selectedPreviewList.length === 0) {
      toast.error('请至少选择 1 个节点后再保存')
      return
    }
    setImporting(true)
    try {
      const sourceURL = importMode === 'clash' ? (importResolvedUrl.trim() || importUrl.trim()) : ''
      const isURLImport = isRefreshableSourceURL(sourceURL)
      const sourceNamePrefix = importNamePrefix.trim()
      const sourceGroupName = importGroupName.trim()
      const sourceDisplayName = importSourceName.trim() || defaultImportSourceName(importMode, sourceGroupName, sourceNamePrefix, selectedPreviewList.length)
      const effectiveSourceURL = isURLImport ? sourceURL : buildManualSourceURL(importMode, sourceDisplayName)
      const sourceAutoRefresh = isURLImport ? globalAutoRefreshEnabled : false
      const sourceRefreshIntervalM = sourceAutoRefresh ? globalRefreshInterval : 0
      const sourceLastRefreshAt = isURLImport ? new Date().toISOString() : ''
      let sourceFilterJson = ''
      if (isURLImport) {
        const selectedIsWholeFilteredSet = previewHasActiveFilter &&
          selectedPreviewList.length === filteredPreviewList.length &&
          filteredPreviewList.every(item => previewSelectedIds.has(item.proxyId))
        const firstBatchContainsEveryNode = savedImportBatches.length === 0 &&
          !previewHasActiveFilter && selectedPreviewList.length === previewList.length
        if (selectedIsWholeFilteredSet) {
          sourceFilterJson = buildCurrentPreviewSourceFilterJson()
        } else if (!firstBatchContainsEveryNode) {
          sourceFilterJson = buildExactSourceRefreshFilter(
            selectedPreviewList.map(item => applyImportNamePrefix(item.proxyName, sourceNamePrefix)),
          )
        }
      }
      const latest = await fetchLatestProxyList()
      const sourceID = resolveImportSourceID(latest, effectiveSourceURL, sourceDisplayName, sourceNamePrefix, sourceGroupName, sourceFilterJson)
      const oldSourceProxies = sourceID
        ? latest.filter(item => (item.sourceId || '').trim() === sourceID)
        : []
      const pickExistingID = createExistingProxyIDPicker(oldSourceProxies)

      const oldSourceByID = new Map(oldSourceProxies.map(item => [item.proxyId, item]))
      const newProxies: BrowserProxy[] = selectedPreviewList.map((p) => {
        const proxyName = applyImportNamePrefix(p.proxyName, sourceNamePrefix)
        const proxyId = pickExistingID(proxyName, p.proxyConfig) || nextProxyID()
        const old = oldSourceByID.get(proxyId)
        const unchanged = old?.proxyConfig.trim() === p.proxyConfig.trim()
        const previewHealth = previewIPHealthMap[p.proxyId]
        const previewLatency = previewLatencyMap[p.proxyId]
        const hasPreviewLatency = previewLatency !== undefined && previewLatency !== -1
        const healthForSavedProxy = previewHealth
          ? { ...previewHealth, proxyId }
          : undefined
        const healthMeta = previewHealth
          ? JSON.stringify({
              status: previewHealth.status || (previewHealth.ok ? 'passed' : 'target_failed'),
              probeKind: 'ip_health',
              probeMode: previewHealth.probeMode || 'direct',
              actualFrontProxyId: previewHealth.actualFrontProxyId || '',
              frontSelection: previewHealth.frontSelection || '',
              failureStage: previewHealth.failureStage || '',
              error: previewHealth.error || '',
              updatedAt: previewHealth.updatedAt || new Date().toISOString(),
            })
          : undefined
        return {
          proxyId,
          proxyName,
          proxyConfig: p.proxyConfig,
          dnsServers: importMode === 'clash' ? importDnsServers.trim() || undefined : undefined,
          groupName: sourceGroupName || undefined,
          sourceId: sourceID || undefined,
          sourceUrl: effectiveSourceURL || undefined,
          sourceDisplayName: sourceDisplayName || undefined,
          sourceNamePrefix: sourceNamePrefix || undefined,
          sourceFilterJson: sourceFilterJson || undefined,
          sourceAutoRefresh,
          sourceRefreshIntervalM,
          sourceLastRefreshAt: sourceLastRefreshAt || undefined,
          probePolicyJson: old?.probePolicyJson || JSON.stringify(defaultProbePolicy('inherit')),
          allowAutoProbeFront: old?.allowAutoProbeFront !== false,
          lastLatencyMs: hasPreviewLatency ? (previewLatency >= 0 ? previewLatency : -1) : (unchanged ? old?.lastLatencyMs : undefined),
          lastTestOk: hasPreviewLatency ? previewLatency >= 0 : (unchanged ? old?.lastTestOk : undefined),
          lastTestedAt: hasPreviewLatency ? new Date().toISOString() : (unchanged ? old?.lastTestedAt : undefined),
          lastIPHealthJson: healthForSavedProxy ? JSON.stringify(healthForSavedProxy) : (unchanged ? old?.lastIPHealthJson : undefined),
          lastProbeMetaJson: healthMeta || (unchanged ? old?.lastProbeMetaJson : undefined),
        }
      })
      const allProxies = sourceID
        ? latest.filter(item => (item.sourceId || '').trim() !== sourceID).concat(newProxies)
        : [...latest, ...newProxies]
      await saveProxies(allProxies)
      if (sourceID) {
        const savedPolicy = await saveBrowserProxySourcePolicy({
          sourceId: sourceID,
          probePolicyJson: JSON.stringify(importProbePolicy),
          fetchPolicyJson: JSON.stringify(importMode === 'clash' ? importSourceFetchPolicy : defaultProbePolicy('direct')),
          updatedAt: '',
        })
        setSourcePolicies(current => ({ ...current, [savedPolicy.sourceId]: savedPolicy }))
      }
      setSavedImportBatches(current => [...current, {
        sourceId: sourceID,
        sourceDisplayName,
        count: newProxies.length,
        groupName: sourceGroupName,
        namePrefix: sourceNamePrefix,
        filterLabel: sourceRefreshFilterLabel(sourceFilterJson),
      }])
      const assignedIDs = new Set(selectedPreviewList.map(item => item.proxyId))
      setPreviewList(current => current.filter(item => !assignedIDs.has(item.proxyId)))
      removePreviewProbeResults(assignedIDs)
      setPreviewSelectedIds(new Set())
      setPreviewKeyword('')
      setPreviewLatencyFilter('all')
      setPreviewHealthFilter('all')
      setPreviewCountryFilter('all')
      setPreviewWorkspaceStep('select')
      setImportNamePrefix('')
      setImportGroupName('')
      setImportSourceName('')
      toast.success(`已保存资源“${sourceDisplayName}”，包含 ${newProxies.length} 个节点`)
    } catch (error: unknown) {
      toast.error(resolveActionErrorMessage(error, '保存这一批失败'))
    } finally {
      setImporting(false)
    }
  }

  const selectedCount = selectedIds.size
  const canParseImport = importMode === 'clash'
    ? !!importText.trim()
    : !!directImportText.trim() || (!!directImportForm.server.trim() && !!directImportForm.port.trim())

  const sourceColumns: TableColumn<URLImportSourceMeta>[] = [
    {
      key: 'sourceUrl',
      title: '资源 / 订阅',
      width: '300px',
      render: (_, record) => (
        <div className="mx-auto min-w-0 max-w-[280px] overflow-hidden text-center text-xs leading-5">
          <div className="text-[var(--color-text-primary)] truncate" title={record.sourceDisplayName || sourceHostLabel(record.sourceUrl)}>{record.sourceDisplayName || sourceHostLabel(record.sourceUrl)}</div>
          <div className="text-[var(--color-text-muted)] truncate" title={record.sourceUrl}>
            {parseManualSourceURL(record.sourceUrl) ? '手动添加资源' : `${sourceHostLabel(record.sourceUrl)} · ${record.sourceUrl}`}
          </div>
        </div>
      ),
    },
    { key: 'proxyCount', title: '节点数', width: '80px', render: (val) => typeof val === 'number' ? val : 0 },
    { key: 'sourceGroupName', title: '分组', width: '120px', render: (val) => val ? <span className="px-1.5 py-0.5 text-xs rounded bg-[var(--color-accent)]/10 text-[var(--color-accent)]">{String(val)}</span> : '-' },
    { key: 'sourceNamePrefix', title: '名称前缀', width: '120px', render: (val) => String(val ?? '-') || '-' },
    { key: 'sourceFilterJson', title: '刷新筛选', width: '150px', render: (_, record) => <span title={sourceRefreshFilterLabel(record.sourceFilterJson)}>{sourceRefreshFilterLabel(record.sourceFilterJson)}</span> },
    {
      key: 'probePath',
      title: '检测路径',
      width: '190px',
      render: (_, record) => probePolicyLabel(parseProbePolicy(sourcePolicies[record.sourceId]?.probePolicyJson, 'direct')),
    },
    {
      key: 'fetchPath',
      title: 'URL 拉取路径',
      width: '190px',
      render: (_, record) => parseManualSourceURL(record.sourceUrl)
        ? '不适用'
        : probePolicyLabel(parseProbePolicy(sourcePolicies[record.sourceId]?.fetchPolicyJson, 'direct')),
    },
    {
      key: 'sourceRefreshIntervalM',
      title: '刷新策略',
      width: '150px',
      render: () => globalAutoRefreshEnabled ? `全局 ${globalRefreshInterval} 分钟` : '手动刷新',
    },
    {
      key: 'sourceLastRefreshAt',
      title: '最近刷新',
      width: '180px',
      render: (val) => val ? new Date(String(val)).toLocaleString() : '-',
    },
    {
      key: 'actions',
      title: '操作',
      width: '320px',
      fixed: 'right',
      fixedWidth: true,
      render: (_, record) => (
        <ProxySourceRowActions
          record={record}
          refreshing={refreshingSourceIds.has(record.sourceId)}
          onRefresh={(sourceId) => void refreshSingleSource(sourceId, false)}
          onViewNodes={(source) => {
            setResourceView('proxies')
            setFilterProtocol('all')
            setFilterKeyword('')
            setFilterGroup(source.sourceGroupName || 'all')
          }}
          onEdit={handleEditSource}
          onDelete={handleDeleteSourceClick}
        />
      ),
    },
  ]

  const columns = allColumns.filter(column => visibleColumnKeys.includes(column.key))
  const visibleSourceColumns = sourceColumns.filter(column => visibleSourceColumnKeys.includes(column.key))
  const activeColumnOptions = resourceView === 'sources'
    ? PROXY_SOURCE_COLUMN_OPTIONS
    : resourceView === 'routes'
      ? PROXY_ROUTE_COLUMN_OPTIONS
      : PROXY_COLUMN_OPTIONS
  const activeVisibleColumnKeys = resourceView === 'sources'
    ? visibleSourceColumnKeys
    : resourceView === 'routes'
      ? visibleRouteColumnKeys
      : visibleColumnKeys
  const activeColumnMenuLabel = resourceView === 'sources'
    ? '订阅管理显示列'
    : resourceView === 'routes'
      ? '代理路由显示列'
      : '代理节点显示列'
  const toggleActiveColumn = resourceView === 'sources'
    ? toggleVisibleSourceColumn
    : resourceView === 'routes'
      ? toggleVisibleRouteColumn
      : toggleVisibleColumn

  return (
    <div className="flex h-full min-h-0 flex-col gap-5 overflow-hidden animate-fade-in">
      <ProxyPoolHeader
        refreshingAllSources={refreshingAllSources}
        hasURLImportSources={hasURLImportSources}
        batchProbing={batchProbing}
        filteredCount={filteredList.length}
         cleanupCount={cleanupProxyIds.length}
        visibleColumnKeys={activeVisibleColumnKeys}
        columnOptions={activeColumnOptions}
        columnMenuLabel={activeColumnMenuLabel}
        onRefreshAllSources={() => void handleRefreshAllSources(false)}
        onBatchProbe={handleBatchProbe}
        onDeleteTimeout={() => setDeleteTimeoutConfirmOpen(true)}
        onToggleColumn={toggleActiveColumn}
      />

      <Card>
        <div className="rounded-lg border border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] p-4">
          <p className="text-sm font-medium text-[var(--color-text-primary)]">自动切换说明</p>
          <p className="text-xs text-[var(--color-text-muted)] mt-1">
            这里维护的分组可在实例「新建配置 / 编辑配置」里选择为自动切换代理池。实例启动后浏览器连接本地固定中转端口，真实出口 IP 会在中转层按分钟轮询切换。
          </p>
        </div>
      </Card>

      <ProxyResourcePanel
        resourceView={resourceView}
        sourceCount={sourceMetas.length}
        routePanel={<ProxyRoutePanel proxies={proxies} ipHealthResults={ipHealthMap} visibleColumnKeys={visibleRouteColumnKeys} />}
        sourceColumns={visibleSourceColumns}
        sourceMetas={sourceMetas}
        proxyColumns={columns}
        proxies={filteredList}
        loading={loading}
        filterKeyword={filterKeyword}
        filterProtocol={filterProtocol}
        filterGroup={filterGroup}
        filterProbeMode={filterProbeMode}
        protocolOptions={protocolOptions}
        groups={groups}
        globalAutoRefreshEnabled={globalAutoRefreshEnabled}
        globalRefreshIntervalM={globalRefreshIntervalM}
        globalAutoDeleteEnabled={globalAutoDeleteEnabled}
        allFilteredSelected={allFilteredSelected}
        someFilteredSelected={someFilteredSelected}
        selectedCount={selectedCount}
        sortColumn={sortColumn}
        sortOrder={sortOrder}
        onResourceViewChange={setResourceView}
        onOpenImportCenter={() => handleOpenImportCenter('clash')}
        onFilterKeywordChange={setFilterKeyword}
        onFilterProtocolChange={setFilterProtocol}
        onFilterGroupChange={setFilterGroup}
        onFilterProbeModeChange={setFilterProbeMode}
        onClearFilters={() => { setFilterProtocol('all'); setFilterKeyword(''); setFilterGroup('all'); setFilterProbeMode('all') }}
        onGlobalAutoRefreshChange={handleGlobalAutoRefreshChange}
        onGlobalRefreshIntervalChange={handleGlobalRefreshIntervalChange}
        onGlobalRefreshIntervalBlur={handleGlobalRefreshIntervalBlur}
        onGlobalAutoDeleteChange={handleGlobalAutoDeleteChange}
        onToggleAll={handleToggleAll}
        onBatchSetProbePolicy={handleOpenBatchProbePolicy}
        onBatchDelete={() => setBatchDeleteConfirmOpen(true)}
        onSort={({ column, order }) => {
          setSortColumn(column)
          setSortOrder(order)
        }}
      />

      <ProxyImportModal
        open={importModalOpen}
        mode={importMode}
        importUrl={importUrl}
        resolvedUrl={importResolvedUrl}
        importText={importText}
        dnsServers={importDnsServers}
        directForm={directImportForm}
        directText={directImportText}
        fetching={fetchingImportUrl}
        canParse={canParseImport}
        probePolicy={importProbePolicy}
        sourceFetchPolicy={importSourceFetchPolicy}
        probeCandidates={proxies}
        ipHealthResults={ipHealthMap}
        onClose={handleCloseImportWorkspace}
        onParse={handleParseImport}
        onModeChange={handleImportModeChange}
        onImportUrlChange={setImportUrl}
        onResolvedUrlChange={setImportResolvedUrl}
        onFetchImportURL={handleFetchImportURL}
        onImportTextChange={setImportText}
        onDnsServersChange={setImportDnsServers}
        onDirectTextChange={setDirectImportText}
        onDirectFormChange={setDirectImportForm}
        onProbePolicyChange={handleImportProbePolicyChange}
        onSourceFetchPolicyChange={setImportSourceFetchPolicy}
      />

      <ProxyImportPreviewModal
        open={previewModalOpen}
        step={previewWorkspaceStep}
        importMode={importMode}
        sourceLabel={importResolvedUrl.trim() || importUrl.trim() || (importMode === 'clash' ? '手动订阅内容' : '手动代理内容')}
        sourceName={importSourceName}
        groupName={importGroupName}
        namePrefix={importNamePrefix}
        groups={groups}
        dnsServers={importDnsServers}
        keyword={previewKeyword}
        latencyFilter={previewLatencyFilter}
        healthFilter={previewHealthFilter}
        countryFilter={previewCountryFilter}
        countryOptions={previewCountryOptions}
        previewList={previewList}
        selectedItems={previewSelectedItems}
        filteredPreviewList={filteredPreviewList}
        selectedCount={previewSelectedCount}
        removedCount={removedPreviewProxyNames.length}
        testableCount={previewTestableList.length}
        testingAll={previewTestingAll}
        checkingAllIPHealth={previewCheckingAllIPHealth}
        importing={importing}
        columns={previewColumns}
        probePolicy={importProbePolicy}
        probeCandidates={proxies}
        ipHealthResults={ipHealthMap}
        savedBatches={savedImportBatches}
        selectionRuleLabel={previewSelectionRuleLabel}
        onClose={handleCloseImportWorkspace}
        onBackToImport={() => { setPreviewModalOpen(false); setImportModalOpen(true) }}
        onBeginClassify={handleBeginImportClassification}
        onBackToSelection={() => setPreviewWorkspaceStep('select')}
        onSaveBatch={handleSaveImportBatch}
        onSourceNameChange={setImportSourceName}
        onGroupNameChange={setImportGroupName}
        onNamePrefixChange={setImportNamePrefix}
        onKeywordChange={handlePreviewKeywordChange}
        onLatencyFilterChange={handlePreviewLatencyFilterChange}
        onHealthFilterChange={handlePreviewHealthFilterChange}
        onCountryFilterChange={handlePreviewCountryFilterChange}
        onTestAll={handlePreviewTestAll}
        onCheckIPHealth={handlePreviewCheckIPHealth}
        onSelectOnlyFiltered={handleSelectOnlyFilteredPreview}
        onSelectAll={() => setPreviewSelectedIds(new Set(previewList.map(item => item.proxyId)))}
        onClearSelection={() => setPreviewSelectedIds(new Set())}
        onProbePolicyChange={handleImportProbePolicyChange}
      />

      <ProxyEditModal
        open={editModalOpen}
        form={editForm}
        groups={groups}
        probeCandidates={proxies}
        ipHealthResults={ipHealthMap}
        isLocalProxy={editingProxy?.proxyId === '__local__'}
        saving={saving}
        onClose={() => setEditModalOpen(false)}
        onSave={handleSaveProxy}
        onFormChange={setEditForm}
      />

      <ProxyBatchProbePolicyModal
        open={batchProbePolicyModalOpen}
        selectedCount={selectedCount}
        policy={batchProbePolicy}
        candidates={proxies}
        ipHealthResults={ipHealthMap}
        saving={saving}
        onClose={() => setBatchProbePolicyModalOpen(false)}
        onSave={handleSaveBatchProbePolicy}
        onChange={setBatchProbePolicy}
      />

      <ProxySourceEditModal
        open={sourceEditModalOpen}
        form={sourceEditForm}
        groups={groups}
        probeCandidates={proxies}
        ipHealthResults={ipHealthMap}
        quarantineItems={sourceQuarantine}
        quarantineActionKey={sourceQuarantineActionKey}
        onClose={() => setSourceEditModalOpen(false)}
        onSave={handleSaveSource}
        onFormChange={setSourceEditForm}
        onRecoverQuarantine={item => void handleRecoverSourceQuarantine(item)}
        onRetryQuarantine={item => void handleRetrySourceQuarantine(item)}
      />

      <ProxyIPHealthDetailModal
        open={ipHealthDetailOpen}
        detail={currentIPHealthDetail}
        onClose={closeIPHealthDetail}
      />

      <ConfirmModal open={deleteConfirmOpen} onClose={() => setDeleteConfirmOpen(false)} onConfirm={handleDeleteConfirm}
        title="确认删除" content={`确定要删除这个代理吗？${deletionImpact} 此操作不可恢复。绑定节点的实例会保留配置，节点缺失时需重新选择；路由将按已有规则尝试备用节点。`} confirmText="删除" danger />

      <ConfirmModal open={batchDeleteConfirmOpen} onClose={() => setBatchDeleteConfirmOpen(false)} onConfirm={handleBatchDeleteConfirm}
        title="批量删除" content={`确定要删除选中的 ${selectedCount} 个代理吗？${deletionImpact} 此操作不可恢复。绑定节点的实例会保留配置，节点缺失时需重新选择；路由将按已有规则尝试备用节点。`} confirmText="删除" danger />

      <ConfirmModal open={deleteTimeoutConfirmOpen} onClose={() => setDeleteTimeoutConfirmOpen(false)} onConfirm={handleDeleteTimeoutConfirm}
        title="删除已确认失效节点" content={`确定要删除 ${cleanupProxyIds.length} 个已被结构化检测确认为目标失效的节点吗？${deletionImpact} 等待前置、配置错误、未检测、直连和应用代理都会保留，此操作不可恢复。绑定节点的实例会保留配置，节点缺失时需重新选择；路由将按已有规则尝试备用节点。`} confirmText="删除确认失效节点" danger />

      <ConfirmModal open={sourceDeleteConfirmOpen} onClose={() => setSourceDeleteConfirmOpen(false)} onConfirm={handleDeleteSourceConfirm}
        title="删除订阅" content={`确定删除订阅「${deletingSource ? sourceHostLabel(deletingSource.sourceUrl) : ''}」及其 ${deletingSource?.proxyCount || 0} 个节点吗？${deletionImpact} 此操作不可恢复。绑定节点的实例会保留配置，节点缺失时需重新选择；路由将按已有规则尝试备用节点。`} confirmText="删除订阅" danger />
    </div>
  )
}
