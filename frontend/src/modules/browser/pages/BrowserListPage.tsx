import { useCallback, useEffect, useMemo, useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { Edit2, Star, Trash2 } from 'lucide-react'
import { Alert, Badge, Button, Card, Modal, Table, toast } from '../../../shared/components'
import type { SortOrder, TableColumn } from '../../../shared/components/Table'
import type { BrowserCore, BrowserProfile, BrowserProxyRoute } from '../types'
import { fetchBrowserProxyRoutes, setBrowserProfileLocked } from '../api'
import { KeywordsModal } from '../components/KeywordsModal'
import { CookieManagementModal } from '../components/CookieManagementModal'
import { BrowserListHeaderPanel } from '../components/browser-list/BrowserListHeaderPanel'
import { BrowserListSettingsModal } from '../components/browser-list/BrowserListSettingsModal'
import { BrowserCoreEditModal } from '../components/browser-list/BrowserCoreEditModal'
import { BrowserWindowSyncLayoutModal, BrowserWindowSyncModal, BrowserWindowSyncSettingsModal } from '../components/browser-list/BrowserWindowSyncModals'
import { BrowserListFeedbackModals } from '../components/browser-list/BrowserListFeedbackModals'
import { CopyProfileNameButton, KeywordInlineRow, LaunchCodeCell } from '../components/browser-list/BrowserListCells'
import { BrowserListPagination, normalizeBrowserListPageSize } from '../components/browser-list/BrowserListPagination'
import { BrowserBatchToolbar } from '../components/browser-list/BrowserBatchToolbar'
import { BrowserProfileActions, getBrowserProfileTableActionColumnWidth } from '../components/browser-list/BrowserProfileActions'
import { useBrowserProfileOrderDnD } from '../hooks/useBrowserProfileOrderDnD'
import { useBrowserProfileDragCopy } from '../hooks/useBrowserProfileDragCopy'
import { useBrowserListViewState } from '../hooks/useBrowserListViewState'
import { useBrowserListData } from '../hooks/useBrowserListData'
import { useBrowserListRuntimeSync } from '../hooks/useBrowserListRuntimeSync'
import { useBrowserWindowSync } from '../hooks/useBrowserWindowSync'
import { useBrowserCoreSettings } from '../hooks/useBrowserCoreSettings'
import { useBrowserProfileBatchActions } from '../hooks/useBrowserProfileBatchActions'
import { useBrowserProfileRuntimeActions } from '../hooks/useBrowserProfileRuntimeActions'
import { InstanceBackupRestoreModal } from '../components/InstanceBackupRestoreModal'
import { ProfileTransferShareModal } from '../components/ProfileTransferShareModal'
import { BatchRandomFingerprintModal } from '../components/BatchRandomFingerprintModal'
import { BrowserCheckbox } from '../components/BrowserThemeControls'
import {
  BROWSER_LIST_BACKUP_DEMO_EVENT,
  type BackupRestoreDemoTab,
  type BrowserListBackupDemoDetail,
} from '../browserOnboardingEvents'
import {
  PROFILE_TRANSFER_DEEP_LINK_EVENT,
  profileTransferShareText,
  takeStoredProfileTransferDeepLink,
  type ProfileTransferDeepLinkPayload,
} from '../profileTransferDeepLink'
import { canShareProfileTransfer, fetchSyncAuthSession, loadSyncAuthSession, refreshSyncAuthSessionIfLoggedIn, SYNC_AUTH_CHANGED_EVENT, type SyncAuthSession } from '../../profile/syncAuth'
import { formatInstanceMarkerLabel, formatTime, getCookieActionTitle, resolveProfileStatus } from '../utils/browserListFormat'
import { filterAndSortBrowserProfiles, getBrowserProfileCoreLabel, resolveBrowserProfileCore } from '../utils/browserListFilters'
import { getBrowserProfileProxyDisplayName } from '../utils/browserListProxyDisplay'

const BROWSER_LIST_PAGE_SIZE_STORAGE_KEY = 'browser:listPageSize:v1'

const parseInstanceMarkerIndex = (profile: BrowserProfile) => {
  const direct = Number(profile.instanceMarkerIndex || 0)
  if (direct > 0) {
    return direct
  }
  const match = String(profile.instanceMarker || '').match(/#(\d{1,3})/)
  return match ? Number(match[1]) : 0
}

const formatInstanceMarkerIndex = (index: number) => (
  index > 0 ? `#${String(index).padStart(2, '0')}` : '-'
)

const parseInstanceMarkerLabelIndex = (label?: string) => {
  const match = String(label || '').match(/#?(\d{1,3})/)
  return match ? Number(match[1]) : 0
}

const buildVisibleInstanceMarkerLabels = (profiles: BrowserProfile[], allProfiles: BrowserProfile[], reservedRuntimeMarkers: Record<string, number> = {}) => {
  const hasReservedRuntimeMarkers = Object.values(reservedRuntimeMarkers).some(index => index > 0)
  const hasRunningProfiles = hasReservedRuntimeMarkers || allProfiles.some(profile => profile.running)
  if (!hasRunningProfiles) {
    return new Map(profiles.map((profile, index) => [profile.profileId, formatInstanceMarkerIndex(index + 1)]))
  }

  const reservedMarkers = new Set<number>()
  Object.values(reservedRuntimeMarkers).forEach(index => {
    if (index > 0) {
      reservedMarkers.add(index)
    }
  })
  allProfiles.forEach(profile => {
    if (!profile.running) return
    const marker = reservedRuntimeMarkers[profile.profileId] || parseInstanceMarkerIndex(profile)
    if (marker > 0) {
      reservedMarkers.add(marker)
    }
  })

  let nextMarker = 1
  let nextAvailableIndex = 0
  const availableMarkers: number[] = []
  while (availableMarkers.length < profiles.length) {
    if (!reservedMarkers.has(nextMarker)) {
      availableMarkers.push(nextMarker)
    }
    nextMarker += 1
  }

  return new Map(profiles.map(profile => {
    const reservedMarker = reservedRuntimeMarkers[profile.profileId] || 0
    const originalMarker = reservedMarker || parseInstanceMarkerIndex(profile)
    const marker = (reservedMarker > 0 || profile.running) && originalMarker > 0
      ? originalMarker
      : availableMarkers[nextAvailableIndex++] || originalMarker
    return [profile.profileId, formatInstanceMarkerIndex(marker)]
  }))
}

const readStoredBrowserListPageSize = () => {
  try {
    return normalizeBrowserListPageSize(Number(localStorage.getItem(BROWSER_LIST_PAGE_SIZE_STORAGE_KEY)))
  } catch {
    return 5
  }
}

export function BrowserListPage() {
  const navigate = useNavigate()
  const {
    viewMode,
    setViewMode,
    visibleColumnKeys,
    filters,
    setFilters,
    headerCollapsed,
    toggleHeaderCollapsed,
    toggleVisibleColumn,
  } = useBrowserListViewState()

  // 勾选状态
  const [selectedIds, setSelectedIds] = useState<Set<string>>(new Set())

  const {
    windowSyncModalOpen,
    windowSyncCandidates,
    windowSyncSelectedIds,
    windowSyncMasterId,
    windowSyncState,
    windowSyncLoading,
    windowSyncLayoutModalOpen,
    windowSyncLayout,
    windowSyncSettingsModalOpen,
    windowSyncSettings,
    setWindowSyncModalOpen,
    setWindowSyncMasterId,
    setWindowSyncState,
    setWindowSyncLayoutModalOpen,
    setWindowSyncLayout,
    setWindowSyncSettingsModalOpen,
    setWindowSyncSettings,
    loadWindowSyncCandidates,
    handleOpenWindowSyncModal,
    toggleWindowSyncCandidate,
    selectAllWindowSyncCandidates,
    clearWindowSyncCandidates,
    handleStartWindowSync,
    handleStopWindowSync,
    updateWindowSyncLayout,
    updateWindowSyncSettings,
    handleApplyWindowSyncLayout,
    handleSaveWindowSyncSettings,
  } = useBrowserWindowSync({ selectedIds })

  // 代理不支持弹窗
  const [opError, setOpError] = useState('')
  const [startingIds, setStartingIds] = useState<Set<string>>(new Set())
  const [stoppingIds, setStoppingIds] = useState<Set<string>>(new Set())
	const [lockingIds, setLockingIds] = useState<Set<string>>(new Set())
  const [backupModalOpen, setBackupModalOpen] = useState(false)
  const [profileTransferModalOpen, setProfileTransferModalOpen] = useState(false)
  const [profileTransferInitialShareText, setProfileTransferInitialShareText] = useState('')
  const [profileTransferOpening, setProfileTransferOpening] = useState(false)
  const [cloudSyncSession, setCloudSyncSession] = useState<SyncAuthSession | null>(() => loadSyncAuthSession())
  const [profileTransferShareAllowed, setProfileTransferShareAllowed] = useState(() => canShareProfileTransfer(loadSyncAuthSession()))
  const [backupDemoTab, setBackupDemoTab] = useState<BackupRestoreDemoTab | null>(null)
  const [batchRandomModalOpen, setBatchRandomModalOpen] = useState(false)
  const [currentPage, setCurrentPage] = useState(1)
  const [pageSize, setPageSizeState] = useState(readStoredBrowserListPageSize)
  const [sortColumn, setSortColumn] = useState<string>()
  const [sortOrder, setSortOrder] = useState<SortOrder>()
  const [reservedRuntimeMarkers, setReservedRuntimeMarkers] = useState<Record<string, number>>({})
  const [cookieManagementTarget, setCookieManagementTarget] = useState<BrowserProfile | null>(null)
  const [proxyRoutes, setProxyRoutes] = useState<BrowserProxyRoute[]>([])

  const setPageSize = useCallback((nextPageSize: number) => {
    const normalized = normalizeBrowserListPageSize(nextPageSize)
    setPageSizeState(normalized)
    try {
      localStorage.setItem(BROWSER_LIST_PAGE_SIZE_STORAGE_KEY, String(normalized))
    } catch { /* ignore */ }
  }, [])

  // 关键字弹窗
  const [kwModal, setKwModal] = useState<{ open: boolean; profile: BrowserProfile | null }>({ open: false, profile: null })

  const openKwModal = (profile: BrowserProfile) => setKwModal({ open: true, profile })
  const closeKwModal = () => setKwModal({ open: false, profile: null })

  const openCookieManagement = (profile: BrowserProfile) => {
    if (!profile.running || !profile.debugReady) {
      toast.warning('实例运行且调试接口就绪后才能管理 Cookie')
      return
    }
    setCookieManagementTarget(profile)
  }

  const {
    profiles,
    loading,
    proxies,
    groups,
    cores,
    updateProfilesState,
    mergeProfileState,
    loadProfiles,
    loadGroups,
    loadCores,
    loadProxies,
  } = useBrowserListData({ setStartingIds, setStoppingIds })

	const handleToggleProfileLock = useCallback(async (record: BrowserProfile) => {
	  if (lockingIds.has(record.profileId)) return
	  setLockingIds(prev => new Set(prev).add(record.profileId))
	  try {
		const updated = await setBrowserProfileLocked(record.profileId, !record.isLocked)
		mergeProfileState(updated)
		toast.success(record.isLocked ? '实例已解锁' : '实例已锁定，清空与删除操作已隐藏')
	  } catch (error: unknown) {
		toast.error(error instanceof Error ? error.message : '更新实例锁定状态失败')
	  } finally {
		setLockingIds(prev => {
		  const next = new Set(prev)
		  next.delete(record.profileId)
		  return next
		})
	  }
	}, [lockingIds, mergeProfileState])

  useEffect(() => {
    let mounted = true
    void fetchBrowserProxyRoutes()
      .then(routes => {
        if (mounted) setProxyRoutes(routes)
      })
      .catch(() => {
        if (mounted) setProxyRoutes([])
      })
    return () => {
      mounted = false
    }
  }, [])

  useEffect(() => {
    setReservedRuntimeMarkers(prev => {
      let changed = false
      const next = { ...prev }
      profiles.forEach(profile => {
        if (!profile.running) {
          if (!startingIds.has(profile.profileId) && next[profile.profileId]) {
            delete next[profile.profileId]
            changed = true
          }
          return
        }
        const marker = parseInstanceMarkerIndex(profile)
        if (marker > 0 && next[profile.profileId] !== marker) {
          next[profile.profileId] = marker
          changed = true
        }
      })
      return changed ? next : prev
    })
  }, [profiles, startingIds])

  const {
    settingsModalOpen,
    settings,
    launchText,
    savingSettings,
    coreModalOpen,
    coreForm,
    coreValidation,
    savingCore,
    setSettingsModalOpen,
    setLaunchText,
    handleSettingsFieldChange,
    setCoreModalOpen,
    setCoreForm,
    setCoreValidation,
    handleOpenSettings,
    handleSaveSettings,
    handleOpenCoreModal,
    handleValidateCorePath,
    handleSaveCore,
    handleDeleteCore,
    handleSetDefaultCore,
  } = useBrowserCoreSettings({ cores, loadCores })

  // 扩容管理
  const [expandModalOpen, setExpandModalOpen] = useState(false)

  useBrowserListRuntimeSync({
    loadProfiles,
    loadGroups,
    loadProxies,
    loadCores,
    setStartingIds,
    setStoppingIds,
    setWindowSyncState,
    setWindowSyncSettings,
    setWindowSyncLayout,
  })

  const applyCloudSyncSession = useCallback((session: SyncAuthSession | null) => {
    setCloudSyncSession(session)
    setProfileTransferShareAllowed(canShareProfileTransfer(session))
  }, [])

  const openProfileTransferModal = useCallback(async (initialShareText = '') => {
    if (profileTransferOpening) return
    setProfileTransferOpening(true)
    try {
      const current = loadSyncAuthSession()
      if (current?.authorized && current.authState !== 'invalid') {
        try {
          applyCloudSyncSession(await refreshSyncAuthSessionIfLoggedIn())
        } catch {
          applyCloudSyncSession(loadSyncAuthSession())
          setProfileTransferShareAllowed(false)
        }
      } else {
        applyCloudSyncSession(current)
      }
      setProfileTransferInitialShareText(initialShareText)
      setProfileTransferModalOpen(true)
    } finally {
      setProfileTransferOpening(false)
    }
  }, [applyCloudSyncSession, profileTransferOpening])

  useEffect(() => {
    const openProfileTransferDeepLink = (payload: ProfileTransferDeepLinkPayload | null) => {
      const text = profileTransferShareText(payload)
      if (!text) return
      void openProfileTransferModal(text)
    }

    openProfileTransferDeepLink(takeStoredProfileTransferDeepLink())
    const handleProfileTransferDeepLink = (event: Event) => {
      const stored = takeStoredProfileTransferDeepLink()
      openProfileTransferDeepLink(stored || (event as CustomEvent<ProfileTransferDeepLinkPayload>).detail || null)
    }

    window.addEventListener(PROFILE_TRANSFER_DEEP_LINK_EVENT, handleProfileTransferDeepLink)
    return () => {
      window.removeEventListener(PROFILE_TRANSFER_DEEP_LINK_EVENT, handleProfileTransferDeepLink)
    }
  }, [openProfileTransferModal])

  useEffect(() => {
    const handleBackupDemo = (event: Event) => {
      const detail = (event as CustomEvent<BrowserListBackupDemoDetail>).detail
      if (!detail?.open) {
        setBackupDemoTab(null)
        setBackupModalOpen(false)
        return
      }
      setBackupDemoTab(detail.tab || 'export')
      setBackupModalOpen(true)
    }

    window.addEventListener(BROWSER_LIST_BACKUP_DEMO_EVENT, handleBackupDemo)
    return () => {
      window.removeEventListener(BROWSER_LIST_BACKUP_DEMO_EVENT, handleBackupDemo)
    }
  }, [])

  useEffect(() => {
    let mounted = true
    const applySession = (session: SyncAuthSession | null) => {
      if (mounted) {
        applyCloudSyncSession(session)
      }
    }
    applySession(loadSyncAuthSession())
    void fetchSyncAuthSession().then(applySession).catch(() => {
      if (mounted) {
        applyCloudSyncSession(null)
      }
    })
    const handleSyncAuthChanged = (event: Event) => {
      applySession((event as CustomEvent<SyncAuthSession | null>).detail || null)
    }
    window.addEventListener(SYNC_AUTH_CHANGED_EVENT, handleSyncAuthChanged)
    return () => {
      mounted = false
      window.removeEventListener(SYNC_AUTH_CHANGED_EVENT, handleSyncAuthChanged)
    }
  }, [applyCloudSyncSession])

  const runningCount = useMemo(() => profiles.filter(p => p.running).length, [profiles])
  const allTags = useMemo(() => {
    const set = new Set<string>()
    profiles.forEach(p => p.tags?.forEach(t => set.add(t)))
    return Array.from(set).sort()
  }, [profiles])

  const defaultCore = useMemo(() => {
    return cores.find(core => core.isDefault) || cores[0] || null
  }, [cores])

  const resolveProfileCore = (profile: BrowserProfile) => resolveBrowserProfileCore(profile, cores, defaultCore)
  const getProfileCoreLabel = (profile: BrowserProfile) => getBrowserProfileCoreLabel(profile, cores, defaultCore)

  const isProfileStarting = (profileId: string) => startingIds.has(profileId)
  const isProfileStopping = (profileId: string) => stoppingIds.has(profileId)
  const {
    proxyErrorModal,
    proxyErrorMsg,
    pendingStartId,
    cookieClearTarget,
    setCookieClearTarget,
    closeProxyError,
    isProfileSwitchingProxy,
    isProfilePinning,
    isProfileClearingCookies,
    handleStart,
    handleStop,
    handleRestart,
    handleSwitchProxyNow,
    handlePinCenter,
    handleConfirmClearCookies,
  } = useBrowserProfileRuntimeActions({
    profiles,
    proxies,
    setStartingIds,
    setStoppingIds,
    mergeProfileState,
    loadProfiles,
    setOpError,
  })

  const isProfileBusy = (profileId: string) => isProfileStarting(profileId) || isProfileStopping(profileId) || isProfileSwitchingProxy(profileId) || isProfilePinning(profileId)
  const isWindowSyncMaster = (profileId: string) => !!windowSyncState?.active && windowSyncState.masterProfileId === profileId
  const cookieExportBlockedBySharePermission = Boolean(cloudSyncSession?.authorized && !profileTransferShareAllowed)
  const cookieExportDisabledReason = '当前账号或设备未开通实例流转分享权限，无法导出 Cookie'

  const getProfileStatus = (profile: BrowserProfile) => (
    resolveProfileStatus(profile.running, profile.debugReady, isProfileStarting(profile.profileId), isProfileStopping(profile.profileId))
  )

  const dragCopyTarget = {
    groupId: filters.groupId || undefined,
    proxyId: filters.proxyId || undefined,
    coreId: filters.coreId || undefined,
  }
  const dragCopyDestination = [
    filters.groupId && `分组 ${filters.groupId === '__ungrouped__' ? '未分组' : groups.find(group => group.groupId === filters.groupId)?.groupName || filters.groupId}`,
    filters.proxyId && `代理 ${filters.proxyId === '__none__' ? '无代理' : proxies.find(proxy => proxy.proxyId === filters.proxyId)?.proxyName || filters.proxyId}`,
    filters.coreId && `内核 ${cores.find(core => core.coreId === filters.coreId)?.coreName || filters.coreId}`,
  ].filter(Boolean).join(' · ') || '沿用来源配置'
  const dragCopy = useBrowserProfileDragCopy({
    target: dragCopyTarget,
    destination: dragCopyDestination,
    onCopied: () => {
      void Promise.allSettled([
        loadProfiles({ silent: true, syncRuntimeState: true }),
        loadGroups(),
      ])
    },
  })
  const dragCopyResult = dragCopy.activity?.phase === 'done' ? dragCopy.activity.result : null

  const {
    profileOrder,
    handleProfileDragOver,
    handleProfileDragLeave,
    handleProfileDrop,
    getProfileDragClassName,
    renderProfileDragHandle,
  } = useBrowserProfileOrderDnD({
    profiles,
    prepareCopy: dragCopy.prepareCopy,
    finishCopy: dragCopy.finishCopy,
  })

  const filteredProfiles = useMemo(() => filterAndSortBrowserProfiles({
    profiles,
    filters,
    profileOrder,
    cores,
    defaultCore,
    sortColumn,
    sortOrder,
  }), [profiles, filters, defaultCore, cores, profileOrder, sortColumn, sortOrder])
  const totalPages = Math.max(1, Math.ceil(filteredProfiles.length / pageSize))
  const pagedProfiles = useMemo(() => {
    const safePage = Math.min(Math.max(1, currentPage), totalPages)
    const start = (safePage - 1) * pageSize
    return filteredProfiles.slice(start, start + pageSize)
  }, [currentPage, filteredProfiles, pageSize, totalPages])
  const currentPageProfileIds = useMemo(() => pagedProfiles.map(item => item.profileId), [pagedProfiles])
  const selectedCurrentPageCount = useMemo(
    () => currentPageProfileIds.filter(profileId => selectedIds.has(profileId)).length,
    [currentPageProfileIds, selectedIds]
  )
  const currentPageFullySelected = currentPageProfileIds.length > 0 && selectedCurrentPageCount === currentPageProfileIds.length
  const handleSelectCurrentPage = useCallback(() => {
    setSelectedIds(prev => {
      const next = new Set(prev)
      currentPageProfileIds.forEach(profileId => next.add(profileId))
      return next
    })
  }, [currentPageProfileIds])
  const handleDeselectCurrentPage = useCallback(() => {
    setSelectedIds(prev => {
      const next = new Set(prev)
      currentPageProfileIds.forEach(profileId => next.delete(profileId))
      return next
    })
  }, [currentPageProfileIds])
  const instanceMarkerLabels = useMemo(() => buildVisibleInstanceMarkerLabels(pagedProfiles, profiles, reservedRuntimeMarkers), [pagedProfiles, profiles, reservedRuntimeMarkers])
  const fallbackInstanceMarkerLabels = useMemo(() => buildVisibleInstanceMarkerLabels(filteredProfiles, profiles, reservedRuntimeMarkers), [filteredProfiles, profiles, reservedRuntimeMarkers])
  const getVisibleInstanceMarkerIndex = useCallback((profileId: string) => (
    parseInstanceMarkerLabelIndex(instanceMarkerLabels.get(profileId) || fallbackInstanceMarkerLabels.get(profileId))
  ), [fallbackInstanceMarkerLabels, instanceMarkerLabels])
  const handleStartWithReservedMarker = useCallback((profileId: string, preferredMarkerIndex?: number) => {
    if (preferredMarkerIndex && preferredMarkerIndex > 0) {
      setReservedRuntimeMarkers(prev => ({ ...prev, [profileId]: preferredMarkerIndex }))
    }
    void handleStart(profileId, preferredMarkerIndex)
  }, [handleStart])
  const handleStopWithReleasedMarker = useCallback((profileId: string) => {
    setReservedRuntimeMarkers(prev => {
      if (!prev[profileId]) return prev
      const next = { ...prev }
      delete next[profileId]
      return next
    })
    void handleStop(profileId)
  }, [handleStop])

  useEffect(() => {
    setCurrentPage(1)
  }, [filters, sortColumn, sortOrder])

  useEffect(() => {
    setCurrentPage(prev => Math.min(Math.max(1, prev), totalPages))
  }, [totalPages])

  const selectedProfileIds = useMemo(() => Array.from(selectedIds), [selectedIds])
  const filteredProfileIds = useMemo(() => filteredProfiles.map(item => item.profileId), [filteredProfiles])

  const showKeywords = visibleColumnKeys.includes('keywords')
  const actionColumnWidth = useMemo(
    () => getBrowserProfileTableActionColumnWidth(pagedProfiles, showKeywords),
    [pagedProfiles, showKeywords],
  )

  const {
    batchLoading,
    copyModal,
    copyName,
    copyExtensions,
    copying,
    deleteTarget,
    batchDeleteConfirmOpen,
    setCopyName,
    setCopyExtensions,
    setDeleteTarget,
    setBatchDeleteConfirmOpen,
    openCopyModal,
    closeCopyModal,
    toggleSelect,
    handleSelectAll,
    handleDeselectAll,
    handleDelete,
    handleConfirmDelete,
    handleBatchStart,
    handleBatchStop,
    handleBatchDelete,
    handleConfirmBatchDelete,
    handleCopy,
  } = useBrowserProfileBatchActions({
    profiles,
    filteredProfiles,
    selectedIds,
    setSelectedIds,
    setStartingIds,
    setStoppingIds,
    mergeProfileState,
    loadProfiles,
    setOpError,
    getPreferredMarkerIndex: getVisibleInstanceMarkerIndex,
  })

  const getProxyDisplayName = (profile: BrowserProfile) => getBrowserProfileProxyDisplayName(profile, proxies, proxyRoutes)

  const allColumns: TableColumn<BrowserProfile>[] = [
    {
      key: 'selection',
      title: (
        <div className="flex items-center justify-center gap-1">
          <span className="h-7 w-7 shrink-0" aria-hidden="true" />
          <BrowserCheckbox
            checked={currentPageFullySelected}
            indeterminate={selectedCurrentPageCount > 0 && selectedCurrentPageCount < currentPageProfileIds.length}
            onChange={(checked) => {
              if (checked) handleSelectCurrentPage()
              else handleDeselectCurrentPage()
            }}
            ariaLabel="选择当前页实例"
            title="选择当前页"
          />
        </div>
      ),
      width: 76,
      fixedWidth: true,
      align: 'center',
      render: (_, record) => (
        <div className="flex items-center justify-center gap-1">
          {renderProfileDragHandle(record)}
          <BrowserCheckbox
            checked={selectedIds.has(record.profileId)}
            onChange={() => toggleSelect(record.profileId)}
            stopPropagation
            ariaLabel={`选择实例 ${record.profileName}`}
          />
        </div>
      ),
    },
    {
      key: 'instanceMarkerIndex',
      title: '标识',
      width: 76,
      fixedWidth: true,
      align: 'center',
      render: (_, record) => {
        const label = instanceMarkerLabels.get(record.profileId) || formatInstanceMarkerLabel(record)
        return (
          <span
            className="inline-flex h-6 min-w-[3.25rem] items-center justify-center rounded-md border border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] px-2 font-mono text-xs font-semibold text-[var(--color-text-primary)]"
            title={record.instanceMarker || `Trace ${label}`}
          >
            {label}
          </span>
        )
      },
    },
    {
      key: 'profileName',
      title: '实例名称',
      width: 220,
      minWidth: 200,
      sortable: true,
      render: (value, record) => (
        <div className="flex flex-col items-center gap-1 text-center">
          <div className="flex min-w-0 items-center justify-center gap-1.5">
            <Link className="text-[var(--color-accent)] text-sm font-medium hover:underline truncate" to={`/browser/detail/${record.profileId}`}>
              {String(value ?? '')}
            </Link>
            <CopyProfileNameButton name={record.profileName} />
            {isWindowSyncMaster(record.profileId) && (
              <Badge variant="info" size="sm" dot dotClassName="w-2 h-2" className="border border-[var(--color-accent)]/25">
                主控
              </Badge>
            )}
          </div>
          {record.tags && record.tags.length > 0 && (
            <div className="flex flex-wrap justify-center gap-1">
              {record.tags.map(tag => <Badge variant="default" key={tag}>{tag}</Badge>)}
            </div>
          )}
        </div>
      ),
    },
    {
      key: 'running',
      title: '状态',
      width: 110,
      fixedWidth: true,
      render: (_, record) => {
        const status = getProfileStatus(record)
        return <Badge variant={status.variant} dot className="whitespace-nowrap">{status.label}</Badge>
      },
    },
    {
      key: 'coreId',
      title: '核心',
      width: 160,
      minWidth: 140,
      render: (_, record) => {
        const label = getProfileCoreLabel(record)
        return <span className="block truncate text-xs" title={label}>{label}</span>
      },
    },
    {
      key: 'proxyId',
      title: '代理',
      width: 220,
      minWidth: 180,
      render: (_, record) => {
        const label = getProxyDisplayName(record)
        return <span className="block truncate text-xs" title={label}>{label}</span>
      },
    },
    {
      key: 'launchCode',
      title: '快捷打开码',
      width: 150,
      fixedWidth: true,
      render: (value, record) => <LaunchCodeCell profileId={record.profileId} code={typeof value === 'string' ? value : ''} onRefresh={loadProfiles} />,
    },
    {
      key: 'keywords',
      title: '关键字',
      width: 220,
      minWidth: 200,
      render: (value, record) => (
        <KeywordInlineRow
          keywords={Array.isArray(value) ? value.filter((item): item is string => typeof item === 'string') : []}
          onOpen={() => openKwModal(record)}
        />
      ),
    },
    {
      key: 'updatedAt',
      title: '上次更新',
      width: 160,
      fixedWidth: true,
      sortable: true,
      render: value => formatTime(typeof value === 'string' ? value : undefined),
    },
    {
      key: 'actions',
      title: '操作',
      width: actionColumnWidth,
      fixedWidth: true,
      fixed: 'right',
      align: 'center',
      headerAlign: 'center',
      render: (_, record) => {
        const isStarting = isProfileStarting(record.profileId)
        const isStopping = isProfileStopping(record.profileId)
        const isSwitchingProxy = isProfileSwitchingProxy(record.profileId)
        const isPinning = isProfilePinning(record.profileId)
        const isClearingCookies = isProfileClearingCookies(record.profileId)
        const isBusy = isProfileBusy(record.profileId)
        const isSyncMaster = isWindowSyncMaster(record.profileId)
        const disabledBySync = isSyncMaster
        const canClearCookies = !record.running || record.debugReady

        return (
          <BrowserProfileActions
            record={record}
            mode="table"
            disabledBySync={disabledBySync}
            isStarting={isStarting}
            isStopping={isStopping}
            isSwitchingProxy={isSwitchingProxy}
            isPinning={isPinning}
            isClearingCookies={isClearingCookies}
            isLocking={lockingIds.has(record.profileId)}
            isBusy={isBusy}
            canClearCookies={canClearCookies}
            showKeywordsAction={showKeywords}
            preferredMarkerIndex={getVisibleInstanceMarkerIndex(record.profileId)}
            clearCookieTitle={getCookieActionTitle(record, 'clear')}
            onStart={handleStartWithReservedMarker}
            onStop={handleStopWithReleasedMarker}
            onSwitchProxyNow={handleSwitchProxyNow}
            onPinCenter={handlePinCenter}
            onRestart={handleRestart}
            onOpenKeywords={openKwModal}
            onManageCookies={openCookieManagement}
            onClearCookies={setCookieClearTarget}
            onCopy={openCopyModal}
            onToggleLock={handleToggleProfileLock}
            onDelete={handleDelete}
          />
        )
      },
    },
  ]

  const columns = allColumns
    .filter(column => visibleColumnKeys.includes(column.key))
    .map(column => ({
      ...column,
      align: column.align || 'center' as const,
      headerAlign: column.headerAlign || column.align || 'center' as const,
    }))

  const coreColumns: TableColumn<BrowserCore>[] = [
    { key: 'coreName', title: '名称', width: 160, minWidth: 140, align: 'center', headerAlign: 'center' },
    { key: 'corePath', title: '路径', width: 300, minWidth: 240, align: 'center', headerAlign: 'center', render: value => <span className="block truncate" title={String(value || '')}>{String(value || '')}</span> },
    {
      key: 'isDefault',
      title: '默认',
      width: 80,
      fixedWidth: true,
      align: 'center',
      headerAlign: 'center',
      render: (value) => value ? <Star className="w-4 h-4 text-[var(--color-warning)] fill-[var(--color-warning)]" /> : null,
    },
    {
      key: 'actions',
      title: '操作',
      width: 148,
      fixedWidth: true,
      fixed: 'right',
      align: 'center',
      headerAlign: 'center',
      render: (_, record) => (
        <div className="flex justify-center gap-1">
          {!record.isDefault && (
            <Button size="sm" variant="ghost" onClick={() => handleSetDefaultCore(record.coreId)} title="设为默认"><Star className="w-4 h-4" /></Button>
          )}
          <Button size="sm" variant="ghost" onClick={() => handleOpenCoreModal(record)} title="编辑"><Edit2 className="w-4 h-4" /></Button>
          <Button size="sm" variant="ghost" onClick={() => handleDeleteCore(record.coreId)} title="删除"><Trash2 className="w-4 h-4" /></Button>
        </div>
      ),
    },
  ]

  return (
    <div className="flex h-full min-h-0 flex-col gap-5 overflow-hidden animate-fade-in">
      <div className="shrink-0 space-y-5">
        <BrowserListHeaderPanel
          profiles={profiles}
          profilesCount={profiles.length}
          filteredCount={filteredProfiles.length}
          runningCount={runningCount}
          headerCollapsed={headerCollapsed}
          viewMode={viewMode}
          visibleColumnKeys={visibleColumnKeys}
          filters={filters}
          proxies={proxies}
          cores={cores}
          allTags={allTags}
          groups={groups}
          onToggleHeaderCollapsed={toggleHeaderCollapsed}
          onRefresh={() => { void loadProfiles() }}
          onOpenBatchRandom={() => setBatchRandomModalOpen(true)}
          onOpenBackup={() => {
            setBackupDemoTab(null)
            setBackupModalOpen(true)
          }}
          onOpenProfileTransfer={() => { void openProfileTransferModal() }}
          onOpenWindowSync={handleOpenWindowSyncModal}
          onOpenSettings={handleOpenSettings}
          onOpenExpand={() => setExpandModalOpen(true)}
          profileTransferOpening={profileTransferOpening}
          onViewModeChange={setViewMode}
          onToggleColumn={toggleVisibleColumn}
          onFiltersChange={setFilters}
        />

        {/* 批量操作工具栏 */}
        <BrowserBatchToolbar
          selectedCount={selectedIds.size}
          totalCount={filteredProfiles.length}
          onSelectAll={handleSelectAll}
          onDeselectAll={handleDeselectAll}
          onBatchStart={handleBatchStart}
          onBatchStop={handleBatchStop}
          onBatchDelete={handleBatchDelete}
          batchLoading={batchLoading}
        />
      </div>

      <Card padding="none" className="min-h-0 flex-1" contentClassName="flex h-full min-h-0 flex-col">
        {dragCopy.activity && dragCopy.activity.phase !== 'done' && (
          <div className="m-3 mb-0 shrink-0" role="status">
            {dragCopy.activity.phase === 'copying' && (
              <Alert type="info" title="正在复制实例" message={dragCopy.activity.destination} />
            )}
            {dragCopy.activity.phase === 'error' && (
              <Alert type="error" title="实例复制失败" message={dragCopy.activity.message} closable onClose={dragCopy.clearActivity} />
            )}
          </div>
        )}
        <div
          className="relative flex min-h-0 flex-1 flex-col overflow-hidden"
          onDragOverCapture={dragCopy.handleCopyDragOver}
          onDragLeaveCapture={dragCopy.handleCopyDragLeave}
          onDropCapture={dragCopy.handleCopyDrop}
        >
          {dragCopy.copyHover && (
            <div className="pointer-events-none absolute inset-1 z-10 flex items-center justify-center rounded-lg border-2 border-dashed border-[var(--color-accent)] bg-[var(--color-bg-surface)]/90">
              <div className="px-4 text-center">
                <div className="font-semibold text-[var(--color-accent)]">松开鼠标，复制到当前窗口</div>
                <div className="mt-1 text-sm text-[var(--color-text-secondary)]">{dragCopyDestination}</div>
              </div>
            </div>
          )}
          {loading ? (
            <div className="flex min-h-0 flex-1 items-center justify-center py-16 text-sm text-[var(--color-text-muted)]">加载中...</div>
          ) : filteredProfiles.length === 0 ? (
            <div className="flex min-h-0 flex-1 items-center justify-center py-16 text-sm text-[var(--color-text-muted)]">暂无数据</div>
          ) : viewMode === 'table' ? (
            <Table
              columns={columns}
              data={pagedProfiles}
              rowKey="profileId"
              tableLayout="fixed"
              autoMinWidth
              maxHeight="none"
              className="min-h-0 min-w-0 flex-1"
              sortColumn={sortColumn}
              sortOrder={sortOrder}
              onSort={({ column, order }) => {
                setSortColumn(order ? column : undefined)
                setSortOrder(order)
              }}
              getRowProps={(record) => ({
                onDragOver: (event) => handleProfileDragOver(event, record.profileId, 'table'),
                onDragLeave: (event) => handleProfileDragLeave(event, record.profileId),
                onDrop: (event) => handleProfileDrop(event, record.profileId, 'table', pagedProfiles),
                className: getProfileDragClassName(record.profileId),
              })}
            />
          ) : (
            <div className="grid min-h-0 flex-1 grid-cols-1 gap-4 overflow-auto p-4 items-start content-start lg:grid-cols-2">
              {pagedProfiles.map((record) => {
                const isSelected = selectedIds.has(record.profileId)
                const core = resolveProfileCore(record)
                const status = getProfileStatus(record)
                const isStarting = isProfileStarting(record.profileId)
                const isStopping = isProfileStopping(record.profileId)
                const isSwitchingProxy = isProfileSwitchingProxy(record.profileId)
                const isPinning = isProfilePinning(record.profileId)
                const isClearingCookies = isProfileClearingCookies(record.profileId)
                const isBusy = isProfileBusy(record.profileId)
                const isSyncMaster = isWindowSyncMaster(record.profileId)
                const disabledBySync = isSyncMaster
                const canClearCookies = !record.running || record.debugReady

                return (
                  <div
                    key={record.profileId}
                    onDragOver={(event) => handleProfileDragOver(event, record.profileId, 'card')}
                    onDragLeave={(event) => handleProfileDragLeave(event, record.profileId)}
                    onDrop={(event) => handleProfileDrop(event, record.profileId, 'card', pagedProfiles)}
                    className={`flex flex-col border rounded-xl bg-[var(--color-bg-surface)] p-3 shadow-[0_1px_4px_rgba(0,0,0,0.08)] transition-all duration-200 h-[320px] overflow-hidden
                        ${isSelected ? 'border-[var(--color-accent)] ring-1 ring-[var(--color-accent)]/20' : 'border-[var(--color-border-default)] hover:border-[var(--color-accent)]'}
                        ${getProfileDragClassName(record.profileId)}
                      `}
                  >
                    {/* Header Row: Title, Status, Checkbox, Actions */}
                    <div className="flex flex-col gap-3 pb-3 border-b border-[var(--color-border-muted)]/50 shrink-0">

                      <div className="flex justify-between items-start gap-2">
                        <div className="flex items-center gap-2 flex-wrap">
                          {renderProfileDragHandle(record)}
                          <BrowserCheckbox
                            checked={isSelected}
                            onChange={() => toggleSelect(record.profileId)}
                            ariaLabel={`选择实例 ${record.profileName}`}
                            className="mt-0.5"
                          />
                          <span
                            className="inline-flex h-6 min-w-[3.25rem] items-center justify-center rounded-md border border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] px-2 font-mono text-xs font-semibold text-[var(--color-text-primary)]"
                            title={record.instanceMarker || `Trace ${instanceMarkerLabels.get(record.profileId) || formatInstanceMarkerLabel(record)}`}
                          >
                            {instanceMarkerLabels.get(record.profileId) || formatInstanceMarkerLabel(record)}
                          </span>
                          <div className="flex items-center gap-1.5 min-w-0">
                            <Link className="text-[var(--color-accent)] font-medium text-sm hover:text-[var(--color-accent)] transition-colors truncate max-w-[200px]" to={`/browser/detail/${record.profileId}`}>
                              {record.profileName}
                            </Link>
                            <CopyProfileNameButton name={record.profileName} />
                            {isSyncMaster && (
                              <Badge variant="info" size="sm" dot dotClassName="w-2 h-2" className="border border-[var(--color-accent)]/25">
                                主控
                              </Badge>
                            )}
                          </div>
                          {record.tags && record.tags.length > 0 && (
                            <div className="flex gap-1 ml-1">
                              {record.tags.map(tag => <Badge variant="default" key={tag}>{tag}</Badge>)}
                            </div>
                          )}
                        </div>

                        <Badge variant={status.variant} dot dotClassName="w-2 h-2 shrink-0">
                          {status.label}
                        </Badge>
                      </div>

                      <BrowserProfileActions
                        record={record}
                        mode="card"
                        disabledBySync={disabledBySync}
                        isStarting={isStarting}
                        isStopping={isStopping}
                        isSwitchingProxy={isSwitchingProxy}
                        isPinning={isPinning}
                        isClearingCookies={isClearingCookies}
                        isLocking={lockingIds.has(record.profileId)}
                        isBusy={isBusy}
                        canClearCookies={canClearCookies}
                        showKeywordsAction={showKeywords}
                        preferredMarkerIndex={getVisibleInstanceMarkerIndex(record.profileId)}
                        clearCookieTitle={getCookieActionTitle(record, 'clear')}
                        onStart={handleStartWithReservedMarker}
                        onStop={handleStopWithReleasedMarker}
                        onSwitchProxyNow={handleSwitchProxyNow}
                        onPinCenter={handlePinCenter}
                        onRestart={handleRestart}
                        onOpenKeywords={openKwModal}
                        onManageCookies={openCookieManagement}
                        onClearCookies={setCookieClearTarget}
                        onCopy={openCopyModal}
                        onToggleLock={handleToggleProfileLock}
                        onDelete={handleDelete}
                      />
                    </div>

                    {/* Body Grid: Key-Value Pairs */}
                    <div className="grid grid-cols-2 md:grid-cols-4 gap-4 py-2 shrink-0">
                      <div className="flex flex-col gap-0.5">
                        <span className="text-xs text-[var(--color-text-muted)] font-medium">内核版本</span>
                        <span className="text-xs text-[var(--color-text-primary)]">{core?.coreName || getProfileCoreLabel(record)}</span>
                      </div>
                      <div className="flex flex-col gap-0.5">
                        <span className="text-xs text-[var(--color-text-muted)] font-medium">代理配置</span>
                        <span className="text-xs text-[var(--color-text-primary)]">{getProxyDisplayName(record)}</span>
                      </div>
                      <div className="flex flex-col gap-0.5">
                        <span className="text-xs text-[var(--color-text-muted)] font-medium">快捷配置码</span>
                        <div className="mt-0.5"><LaunchCodeCell profileId={record.profileId} code={record.launchCode || ''} onRefresh={loadProfiles} /></div>
                      </div>
                      <div className="flex flex-col gap-0.5">
                        <span className="text-xs text-[var(--color-text-muted)] font-medium">上次更新时间</span>
                        <span className="text-xs text-[var(--color-text-primary)]">{formatTime(record.updatedAt)}</span>
                      </div>
                    </div>

                    {showKeywords && (
                      <div className="border-t border-[var(--color-border-muted)]/50 pt-2 flex items-start gap-2 flex-1 min-h-0">
                        <span className="text-xs font-medium text-[var(--color-text-primary)] shrink-0 pt-0.5">系统关键字</span>
                        <div className="flex-1 min-h-0 overflow-y-auto pr-1">
                          <KeywordInlineRow keywords={record.keywords || []} onOpen={() => openKwModal(record)} />
                        </div>
                      </div>
                    )}
                  </div>
                )
              })}
            </div>
          )}
        </div>
        <BrowserListPagination
          currentPage={currentPage}
          pageSize={pageSize}
          total={filteredProfiles.length}
          onPageChange={setCurrentPage}
          onPageSizeChange={(nextPageSize) => {
            setPageSize(nextPageSize)
            setCurrentPage(1)
          }}
        />
      </Card>

      {dragCopyResult && (
        <Modal
          open
          title="实例复制成功"
          width="460px"
          onClose={dragCopy.clearActivity}
          closeOnOverlayClick={false}
          footer={
            <>
              <Button variant="secondary" onClick={() => {
                dragCopy.clearActivity()
                navigate(`/browser/detail/${dragCopyResult.profileId}`)
              }}>
                查看实例
              </Button>
              <Button onClick={dragCopy.clearActivity}>确定</Button>
            </>
          }
        >
          <p className="break-words text-[var(--color-text-secondary)]">
            已将「{dragCopyResult.profileName}」复制到当前窗口。
          </p>
          {!!dragCopyResult.warnings?.length && (
            <div className="mt-3">
              <Alert type="warning" message={
                <ul className="list-disc pl-5">
                  {dragCopyResult.warnings.map((warning, index) => <li key={index}>{warning}</li>)}
                </ul>
              } />
            </div>
          )}
        </Modal>
      )}

      <InstanceBackupRestoreModal
        open={backupModalOpen}
        demoTab={backupDemoTab}
        onClose={() => {
          setBackupModalOpen(false)
          setBackupDemoTab(null)
        }}
        profiles={profiles}
        totalCount={profiles.length}
        selectedProfileIds={selectedProfileIds}
        filteredProfileIds={filteredProfileIds}
        onRestored={() => {
          void loadProfiles({ silent: true, syncRuntimeState: true })
          void loadGroups()
        }}
      />

      <ProfileTransferShareModal
        open={profileTransferModalOpen}
        initialShareText={profileTransferInitialShareText}
        onClose={() => {
          setProfileTransferModalOpen(false)
          setProfileTransferInitialShareText('')
        }}
        profiles={profiles}
        selectedProfileIds={selectedProfileIds}
        canShare={profileTransferShareAllowed}
        onRestored={() => {
          void loadProfiles({ silent: true, syncRuntimeState: true })
          void loadGroups()
        }}
      />

      <BatchRandomFingerprintModal
        open={batchRandomModalOpen}
        onClose={() => setBatchRandomModalOpen(false)}
        profiles={profiles}
        cores={cores}
        proxies={proxies}
        groups={groups}
        allTags={allTags}
        onGenerated={() => {
          void loadProfiles({ silent: true, syncRuntimeState: true })
          void loadGroups()
        }}
      />

      <BrowserListSettingsModal
        open={settingsModalOpen}
        settings={settings}
        launchText={launchText}
        saving={savingSettings}
        cores={cores}
        coreColumns={coreColumns}
        onClose={() => setSettingsModalOpen(false)}
        onSave={handleSaveSettings}
        onSettingsFieldChange={handleSettingsFieldChange}
        onLaunchTextChange={setLaunchText}
        onOpenCoreModal={() => handleOpenCoreModal()}
      />

      <BrowserWindowSyncModal
        open={windowSyncModalOpen}
        state={windowSyncState}
        candidates={windowSyncCandidates}
        selectedIds={windowSyncSelectedIds}
        masterId={windowSyncMasterId}
        loading={windowSyncLoading}
        onClose={() => setWindowSyncModalOpen(false)}
        onStop={handleStopWindowSync}
        onStart={handleStartWindowSync}
        onSelectAll={selectAllWindowSyncCandidates}
        onClear={clearWindowSyncCandidates}
        onRefresh={loadWindowSyncCandidates}
        onToggleCandidate={toggleWindowSyncCandidate}
        onMasterChange={setWindowSyncMasterId}
      />

      <BrowserWindowSyncLayoutModal
        open={windowSyncLayoutModalOpen}
        layout={windowSyncLayout}
        loading={windowSyncLoading}
        onClose={() => setWindowSyncLayoutModalOpen(false)}
        onApply={handleApplyWindowSyncLayout}
        onLayoutChange={setWindowSyncLayout}
        onLayoutPatch={updateWindowSyncLayout}
      />

      <BrowserWindowSyncSettingsModal
        open={windowSyncSettingsModalOpen}
        settings={windowSyncSettings}
        loading={windowSyncLoading}
        onClose={() => setWindowSyncSettingsModalOpen(false)}
        onSave={handleSaveWindowSyncSettings}
        onSettingsChange={updateWindowSyncSettings}
      />

      <BrowserCoreEditModal
        open={coreModalOpen}
        form={coreForm}
        validation={coreValidation}
        saving={savingCore}
        onClose={() => setCoreModalOpen(false)}
        onSave={handleSaveCore}
        onValidatePath={handleValidateCorePath}
        onFormChange={setCoreForm}
        onValidationReset={() => setCoreValidation(null)}
      />

      <BrowserListFeedbackModals
        proxyErrorOpen={proxyErrorModal}
        proxyErrorMessage={proxyErrorMsg}
        pendingStartId={pendingStartId}
        onCloseProxyError={closeProxyError}
        expandOpen={expandModalOpen}
        profileCount={profiles.length}
        onCloseExpand={() => setExpandModalOpen(false)}
        copyModal={copyModal}
        copyName={copyName}
        copyExtensions={copyExtensions}
        copying={copying}
        onCloseCopy={closeCopyModal}
        onCopyNameChange={setCopyName}
        onCopyExtensionsChange={setCopyExtensions}
        onConfirmCopy={profileId => handleCopy(profileId)}
        operationError={opError}
        onCloseOperationError={() => setOpError('')}
        cookieClearTarget={cookieClearTarget}
        onCloseCookieClear={() => setCookieClearTarget(null)}
        onConfirmCookieClear={handleConfirmClearCookies}
        deleteTarget={deleteTarget}
        onCloseDelete={() => setDeleteTarget(null)}
        onConfirmDelete={handleConfirmDelete}
        batchDeleteOpen={batchDeleteConfirmOpen}
        selectedCount={selectedIds.size}
        onCloseBatchDelete={() => setBatchDeleteConfirmOpen(false)}
        onConfirmBatchDelete={handleConfirmBatchDelete}
      />

      <CookieManagementModal
        open={!!cookieManagementTarget}
        profileId={cookieManagementTarget?.profileId || ''}
        profileName={cookieManagementTarget?.profileName || ''}
        canExportCookies={!cookieExportBlockedBySharePermission}
        exportDisabledReason={cookieExportDisabledReason}
        onClose={() => setCookieManagementTarget(null)}
        onClearCookies={cookieManagementTarget && !cookieManagementTarget.isLocked
          ? () => setCookieClearTarget(cookieManagementTarget)
          : undefined}
        onImported={async () => { await loadProfiles({ silent: true, syncRuntimeState: true }) }}
      />

      {/* 关键字弹窗 */}
      {kwModal.profile && (
        <KeywordsModal
          open={kwModal.open}
          profileId={kwModal.profile.profileId}
          profileName={kwModal.profile.profileName}
          initialKeywords={kwModal.profile.keywords || []}
          onClose={closeKwModal}
          onSaved={(keywords) => {
            updateProfilesState(prev => prev.map(p =>
              p.profileId === kwModal.profile!.profileId ? { ...p, keywords } : p
            ))
          }}
        />
      )}

    </div>
  )
}
