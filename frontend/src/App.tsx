import { Suspense, lazy, useEffect, useState } from 'react'
import type { ComponentType, ReactNode } from 'react'
import { BrowserRouter as Router, Routes, Route, Navigate, useLocation, useNavigate } from 'react-router-dom'
import { ThemeProvider } from './shared/theme'
import { Layout } from './shared/layout'
import { WindowControls } from './shared/layout/WindowControls'
import { handleTitlebarDoubleClick } from './shared/backend/desktopWindow'
import { ToastContainer, Modal, Button, ConfirmModal, Loading, Progress, toast } from './shared/components'
import { AlertCircle } from 'lucide-react'
import { useNotificationStore } from './store/notificationStore'
import { useBackupStore } from './store/backupStore'
import {
  APP_UPDATE_OPEN_PENDING_EVENT,
  appUpdateInstallLabel, appUpdateReleaseKey,
  hasDeferredAppUpdate,
  rememberDeferredAppUpdate,
} from './shared/appUpdateUi'
import {
  consumePendingProfileTransferDeepLink,
  detectLegacyAppBundle,
  forceQuitApp,
  onRpaDesignerNotificationEvent,
  quitAppOnly,
  saveWindowState,
  stopBrowserInstance,
  trashLegacyAppBundle,
  type ProtoRpaDesignerNotification,
} from './shared/backend/client'
import {
  checkAppUpdate,
  downloadAppUpdate,
  installDownloadedAppUpdate,
  onAppUpdateDownloadProgress,
  onAppUpdatePending,
  onAppUpdatePendingInstallFailed,
  onAppUpdatePendingNotification,
  openAppReleasePage,
  type AppUpdateDownloadProgress,
  type AppUpdateInfo,
  type AppUpdatePendingUpdate,
} from './modules/settings/api'
import {
  getRuntimeEnvironment,
  getRuntimeWindowSize,
  hideRuntimeWindow,
  isRuntimeWindowMaximised,
  isRuntimeWindowMinimised,
  isRuntimeWindowNormal,
  minimiseRuntimeWindow,
  onRuntimeEvent,
  quitRuntime,
} from './shared/backend/runtime'
import {
  PROFILE_TRANSFER_DEEP_LINK_EVENT,
  isProfileTransferDeepLinkPayload,
  storeProfileTransferDeepLink,
  type ProfileTransferDeepLinkPayload,
} from './modules/browser/profileTransferDeepLink'

function lazyNamed<TModule extends Record<string, ComponentType<any>>>(
  loader: () => Promise<TModule>,
  exportName: keyof TModule,
) {
  return lazy(async () => {
    const module = await loader()
    return {
      default: module[exportName] as ComponentType<any>,
    }
  })
}

const DashboardPage = lazyNamed(() => import('./modules/dashboard/DashboardPage'), 'DashboardPage')
const SettingsPage = lazyNamed(() => import('./modules/settings/SettingsPage'), 'SettingsPage')
const ProfilePage = lazyNamed(() => import('./modules/profile/ProfilePage'), 'ProfilePage')
const AdminKeygenPage = lazyNamed(() => import('./modules/profile/AdminKeygenPage'), 'AdminKeygenPage')
const ChartsPage = lazyNamed(() => import('./modules/charts/ChartsPage'), 'ChartsPage')
const BrowserListPage = lazyNamed(() => import('./modules/browser/pages/BrowserListPage'), 'BrowserListPage')
const BrowserDetailPage = lazyNamed(() => import('./modules/browser/pages/BrowserDetailPage'), 'BrowserDetailPage')
const BrowserEditPage = lazyNamed(() => import('./modules/browser/pages/BrowserEditPage'), 'BrowserEditPage')
const BrowserCopyPage = lazyNamed(() => import('./modules/browser/pages/BrowserCopyPage'), 'BrowserCopyPage')
const BrowserLogsPage = lazyNamed(() => import('./modules/browser/pages/BrowserLogsPage'), 'BrowserLogsPage')
const ProxyPoolPage = lazyNamed(() => import('./modules/browser/pages/ProxyPoolPage'), 'ProxyPoolPage')
const CoreManagementPage = lazyNamed(() => import('./modules/browser/pages/CoreManagementPage'), 'CoreManagementPage')
const ExtensionManagementPage = lazyNamed(() => import('./modules/browser/pages/ExtensionManagementPage'), 'ExtensionManagementPage')
const RpaManagementPage = lazyNamed(() => import('./modules/browser/pages/RpaManagementPage'), 'RpaManagementPage')
const InstanceTemplateManagementPage = lazyNamed(() => import('./modules/browser/pages/InstanceTemplateManagementPage'), 'InstanceTemplateManagementPage')
const InstanceTemplateEditPage = lazyNamed(() => import('./modules/browser/pages/BrowserEditPage'), 'InstanceTemplateEditPage')
const RpaDesignerPage = lazyNamed(() => import('./modules/browser/pages/RpaDesignerPage'), 'RpaDesignerPage')
const LaunchApiDocsPage = lazyNamed(() => import('./modules/browser/pages/LaunchApiDocsPage'), 'LaunchApiDocsPage')
const OrganizationManagementPage = lazyNamed(() => import('./modules/browser/pages/OrganizationManagementPage'), 'OrganizationManagementPage')
const AutomationPage = lazyNamed(() => import('./modules/browser/pages/AutomationPage'), 'AutomationPage')
const UsageTutorialPage = lazyNamed(() => import('./modules/browser/pages/UsageTutorialPage'), 'UsageTutorialPage')
const QuickLaunchModal = lazyNamed(() => import('./modules/browser/components/QuickLaunchModal'), 'QuickLaunchModal')
const FirstRunOnboarding = lazy(async () => {
  const module = await import('./modules/onboarding/components/FirstRunOnboarding')
  return { default: module.FirstRunOnboarding }
})

function runWithTimeout<T>(task: Promise<T>, timeoutMs: number): Promise<T | undefined> {
  let timer = 0
  const guardedTask = task.catch(() => undefined)
  const timeout = new Promise<undefined>(resolve => {
    timer = window.setTimeout(() => resolve(undefined), timeoutMs)
  })
  return Promise.race([guardedTask, timeout]).finally(() => {
    if (timer) {
      window.clearTimeout(timer)
    }
  })
}

async function saveNormalWindowSize() {
  await runWithTimeout(saveNormalWindowSizeNow(), 450)
}

async function saveNormalWindowSizeNow() {
  try {
    const [isNormal, isMaximised, isMinimised] = await Promise.all([
      isRuntimeWindowNormal().catch(() => false),
      isRuntimeWindowMaximised().catch(() => false),
      isRuntimeWindowMinimised().catch(() => false),
    ])
    if (!isNormal || isMaximised || isMinimised) return

    const size = await getRuntimeWindowSize()
    const width = Math.round(Number(size?.w || 0))
    const height = Math.round(Number(size?.h || 0))
    if (width <= 0 || height <= 0) return
    await saveWindowState(width, height)
  } catch {
    // 窗口状态保存失败不影响主流程。
  }
}

function useWailsNotifications() {
  const addNotification = useNotificationStore((s) => s.addNotification)

  useEffect(() => {
    const offCrashed = onRuntimeEvent(
      'browser:instance:crashed',
      (data: { profileId: string; profileName: string; error: string }) => {
        addNotification({
          type: 'error',
          title: '实例异常退出',
          message: `「${data.profileName || data.profileId}」意外崩溃：${data.error}`,
        })
      }
    )

    const offBridgeFailed = onRuntimeEvent(
      'proxy:bridge:failed',
      (data: { profileId: string; profileName: string; error: string }) => {
        addNotification({
          type: 'error',
          title: '代理连接失败',
          message: `「${data.profileName || data.profileId}」代理桥接启动失败：${data.error}`,
        })
      }
    )

    const offBridgeDied = onRuntimeEvent(
      'proxy:bridge:died',
      (data: { key: string; error: string }) => {
        addNotification({
          type: 'warning',
          title: '连接池节点失效',
          message: `代理节点 ${data.key} 连接中断，相关实例可能无法访问网络`,
        })
      }
    )

    const offPendingUpdate = onAppUpdatePendingNotification(
      (data) => {
        addNotification({
          type: 'info',
          title: '更新已准备好',
          message: data?.message || (data?.version ? `版本 ${data.version} 已下载，可在系统设置中完成安装` : '更新安装包已下载，可在系统设置中完成安装'),
          action: { route: '/settings?update=1' },
        })
      }
    )

    const offPendingInstallFailed = onAppUpdatePendingInstallFailed(
      (data) => {
        addNotification({
          type: 'error',
          title: '自动安装更新失败',
          message: data?.error || '启动安装程序失败，可在更新弹窗中手动重试',
          action: { route: '/settings?update=1' },
        })
      }
    )

    const offRpaNotification = onRpaDesignerNotificationEvent((data) => {
      const title = data.title || 'RPA 通知'
      const message = data.message || 'RPA 工作流发出通知'
      addNotification({
        type: 'info',
        title,
        message,
      })
      void showSystemNotification(data).then((shown) => {
        if (!shown) {
          toast.warning('系统通知未显示，请检查系统通知权限')
        }
      })
    })

    return () => {
      offCrashed?.()
      offBridgeFailed?.()
      offBridgeDied?.()
      offPendingUpdate?.()
      offPendingInstallFailed?.()
      offRpaNotification?.()
    }
  }, [addNotification])
}

async function showSystemNotification(data: ProtoRpaDesignerNotification): Promise<boolean> {
  if (typeof window === 'undefined' || !('Notification' in window)) {
    return false
  }
  try {
    const NotificationCtor = window.Notification
    let permission = NotificationCtor.permission
    if (permission === 'default') {
      permission = await NotificationCtor.requestPermission()
    }
    if (permission !== 'granted') {
      return false
    }
    const options: NotificationOptions & { image?: string } = {
      body: data.message || undefined,
      icon: data.iconUrl || undefined,
      tag: data.runId || data.createdAt || undefined,
    }
    if (data.imageUrl) {
      options.image = data.imageUrl
    }
    new NotificationCtor(data.title || 'RPA 通知', options)
    return true
  } catch (error) {
    console.warn('RPA system notification failed', error)
    return false
  }
}

function ProfileTransferDeepLinkBridge() {
  const navigate = useNavigate()

  useEffect(() => {
    let lastHandled = ''

    const handlePayload = (payload?: ProfileTransferDeepLinkPayload | null) => {
      if (!isProfileTransferDeepLinkPayload(payload)) return
      const key = String(payload.url || '')
      if (key && key === lastHandled) return
      lastHandled = key
      storeProfileTransferDeepLink(payload)
      navigate('/browser/list')
    }

    const off = onRuntimeEvent<ProfileTransferDeepLinkPayload>(PROFILE_TRANSFER_DEEP_LINK_EVENT, payload => {
      handlePayload(payload)
      void consumePendingProfileTransferDeepLink().catch(() => undefined)
    })

    const timers = [300, 1000, 2500].map(delay => window.setTimeout(() => {
      void consumePendingProfileTransferDeepLink()
        .then(handlePayload)
        .catch(() => undefined)
    }, delay))

    return () => {
      off?.()
      timers.forEach(timer => window.clearTimeout(timer))
    }
  }, [navigate])

  return null
}

type PendingUpdateInfo = AppUpdatePendingUpdate
type UpdateProgressInfo = AppUpdateDownloadProgress

function isOfficialInstallableUpdate(kind?: string) {
  return kind === 'installer' || kind === 'selfupdate'
}

const AUTO_UPDATE_STATE_STORAGE_KEY = 'trace_app_update_auto_check_state'
const AUTO_UPDATE_INTERVAL_MS = 5 * 60 * 1000
const AUTO_UPDATE_FOCUS_COOLDOWN_MS = 10 * 60 * 1000

type AutoUpdateCheckState = {
  lastCheckedAt: string
  lastNotifiedVersion: string
  deferredVersions: string[]
}

function readAutoUpdateCheckState(): AutoUpdateCheckState {
  const fallback: AutoUpdateCheckState = {
    lastCheckedAt: '',
    lastNotifiedVersion: '',
    deferredVersions: [],
  }
  if (typeof window === 'undefined') return fallback
  try {
    const raw = window.localStorage.getItem(AUTO_UPDATE_STATE_STORAGE_KEY)
    if (!raw) return fallback
    const parsed = JSON.parse(raw) as Partial<AutoUpdateCheckState>
    return {
      lastCheckedAt: typeof parsed.lastCheckedAt === 'string' ? parsed.lastCheckedAt : '',
      lastNotifiedVersion: typeof parsed.lastNotifiedVersion === 'string' ? parsed.lastNotifiedVersion : '',
      deferredVersions: Array.isArray(parsed.deferredVersions)
        ? Array.from(new Set(parsed.deferredVersions.filter((version): version is string => typeof version === 'string' && version.trim().length > 0)))
        : [],
    }
  } catch {
    return fallback
  }
}

function writeAutoUpdateCheckState(state: AutoUpdateCheckState) {
  if (typeof window === 'undefined') return
  try {
    window.localStorage.setItem(AUTO_UPDATE_STATE_STORAGE_KEY, JSON.stringify({
      lastCheckedAt: state.lastCheckedAt,
      lastNotifiedVersion: state.lastNotifiedVersion,
      deferredVersions: state.deferredVersions.slice(-20),
    }))
  } catch {
    // localStorage 不可用时不阻断更新检查。
  }
}

function useAutoUpdateCheck() {
  const addNotification = useNotificationStore((s) => s.addNotification)
  const [updateInfo, setUpdateInfo] = useState<AppUpdateInfo | null>(null)
  const [pendingUpdate, setPendingUpdate] = useState<PendingUpdateInfo | null>(null)
  const [updateProgress, setUpdateProgress] = useState<UpdateProgressInfo | null>(null)
  const [open, setOpen] = useState(false)
  const [action, setAction] = useState<'none' | 'download-now'>('none')

  useEffect(() => {
    let cancelled = false
    let checkInFlight: Promise<void> | null = null

    const runAutoCheck = async (reason: string) => {
      if (cancelled || checkInFlight) return

      const task = (async () => {
        try {
          const info = await checkAppUpdate()
          if (cancelled) return

          const state = readAutoUpdateCheckState()
          state.lastCheckedAt = new Date().toISOString()

          if (info?.hasUpdate) {
            const releaseKey = appUpdateReleaseKey(info.latestVersion, info.releaseUrl)
            const version = String(info.latestVersion || releaseKey).trim()
            const alreadyNotified = state.lastNotifiedVersion === version
              || state.deferredVersions.includes(version)
              || hasDeferredAppUpdate(releaseKey)

            setUpdateInfo(info)
            setOpen(true)
            if (!alreadyNotified) {
              state.lastNotifiedVersion = version
              const manual = info.recommendedPackageKind === 'manual'
              addNotification({
                type: 'info',
                title: '发现新版本',
                message: manual
                  ? `Trace Browser ${info.latestVersion} 已发布，可打开下载页手动下载当前平台发布包`
                  : `Trace Browser ${info.latestVersion} 已发布，可下载当前平台安装包更新`,
                action: { route: '/settings?update=1' },
              })
            }
          }

          writeAutoUpdateCheckState(state)
        } catch (error) {
          const detail = error instanceof Error ? error.message : String(error)
          console.info(`Auto update check skipped (${reason}): ${detail}`)
        }
      })()

      checkInFlight = task
      try {
        await task
      } finally {
        if (checkInFlight === task) checkInFlight = null
      }
    }

    const shouldCheckOnFocus = () => {
      if (document.visibilityState !== 'visible') return false
      const lastCheckedAt = Date.parse(readAutoUpdateCheckState().lastCheckedAt)
      return !Number.isFinite(lastCheckedAt) || Date.now() - lastCheckedAt >= AUTO_UPDATE_FOCUS_COOLDOWN_MS
    }

    const handleFocus = () => {
      if (shouldCheckOnFocus()) void runAutoCheck('focus')
    }

    const handleVisibilityChange = () => {
      if (shouldCheckOnFocus()) void runAutoCheck('visibility')
    }

    const startupTimer = window.setTimeout(() => {
      void runAutoCheck('startup')
    }, 1800)
    const interval = window.setInterval(() => {
      if (document.visibilityState === 'visible') void runAutoCheck('interval')
    }, AUTO_UPDATE_INTERVAL_MS)

    window.addEventListener('focus', handleFocus)
    document.addEventListener('visibilitychange', handleVisibilityChange)

    return () => {
      cancelled = true
      window.clearTimeout(startupTimer)
      window.clearInterval(interval)
      window.removeEventListener('focus', handleFocus)
      document.removeEventListener('visibilitychange', handleVisibilityChange)
    }
  }, [addNotification])

  useEffect(() => {
    const off = onAppUpdatePending((data: PendingUpdateInfo) => {
      setPendingUpdate(data || {})
      setOpen(true)
      addNotification({
        type: 'info',
        title: '更新已准备好',
        message: data?.version ? `版本 ${data.version} 已下载，可选择现在安装` : '更新安装包已下载，可选择现在安装',
        action: { event: APP_UPDATE_OPEN_PENDING_EVENT },
      })
    })
    return () => {
      off?.()
    }
  }, [addNotification])

  useEffect(() => {
    const handleOpenPendingUpdate = () => {
      if (pendingUpdate) setOpen(true)
    }
    window.addEventListener(APP_UPDATE_OPEN_PENDING_EVENT, handleOpenPendingUpdate)
    return () => window.removeEventListener(APP_UPDATE_OPEN_PENDING_EVENT, handleOpenPendingUpdate)
  }, [pendingUpdate])

  useEffect(() => {
    const off = onAppUpdateDownloadProgress((data: UpdateProgressInfo) => {
      if (!data || typeof data !== 'object') return
      setUpdateProgress({
        phase: String(data.phase || 'downloading'),
        progress: Number.isFinite(data.progress) ? Math.max(0, Math.min(100, Math.round(data.progress))) : 0,
        message: String(data.message || '正在下载更新...'),
      })
    })
    return () => {
      off?.()
    }
  }, [])

  const handleDownload = async (installOnRestart: boolean) => {
    if (!updateInfo) return
    if (installOnRestart || !isOfficialInstallableUpdate(updateInfo.recommendedPackageKind)) {
      await openAppReleasePage(updateInfo.releaseUrl || '')
      return
    }
    setUpdateProgress({
      phase: 'starting',
      progress: 0,
      message: '正在核对最新版本和本地更新包...',
    })
    setAction('download-now')
    try {
      const res = await downloadAppUpdate(updateInfo, installOnRestart)
      if (res.cancelled) return
      setUpdateInfo(current => current ? { ...current, latestVersion: res.version || current.latestVersion, downloaded: true } : current)
      addNotification({
        type: 'success',
        title: updateInfo.distributionKind === 'portable' ? '便携版更新包已下载' : '当前平台安装包已下载',
        message: updateInfo.distributionKind === 'portable'
          ? '便携版更新包已下载，应用将自动替换并重启'
          : '安装程序即将打开，应用会自动退出',
      })
      await installDownloadedAppUpdate(res?.installerPath || res?.extractedPath || res?.packagePath || '')
      setOpen(false)
    } catch (error) {
      addNotification({
        type: 'error',
        title: '更新失败',
        message: error instanceof Error ? error.message : '下载或安装更新失败',
      })
    } finally {
      setAction('none')
    }
  }

  const handleInstallPending = async () => {
    setAction('download-now')
    try {
      await installDownloadedAppUpdate(pendingUpdate?.installerPath || '')
    } catch (error) {
      addNotification({
        type: 'error',
        title: '安装更新失败',
        message: error instanceof Error ? error.message : '启动安装程序失败',
      })
      setAction('none')
    }
  }

  const isManualUpdate = updateInfo?.recommendedPackageKind === 'manual'
  const isPortableUpdate = updateInfo?.distributionKind === 'portable'
  const canApplyOfficialUpdate = isOfficialInstallableUpdate(updateInfo?.recommendedPackageKind) && !!updateInfo?.installerAsset
  const updateReleaseKey = appUpdateReleaseKey(
    pendingUpdate?.version || updateInfo?.latestVersion,
    pendingUpdate?.releaseUrl || updateInfo?.releaseUrl,
  )
  const canDeferUpdate = action === 'none' && !hasDeferredAppUpdate(updateReleaseKey)

  const handleDeferUpdate = () => {
    if (!canDeferUpdate) return
    const version = String(updateInfo?.latestVersion || pendingUpdate?.version || updateReleaseKey).trim()
    const state = readAutoUpdateCheckState()
    state.deferredVersions = Array.from(new Set([...state.deferredVersions, version])).slice(-20)
    writeAutoUpdateCheckState(state)
    rememberDeferredAppUpdate(updateReleaseKey)
    setOpen(false)
  }

  const modal = (
    <Modal
      open={open}
      onClose={handleDeferUpdate}
      title={pendingUpdate || updateInfo?.downloaded ? '更新已准备好' : '发现新版本'}
      width="540px"
      closable={canDeferUpdate}
      footer={
        <>
          {canDeferUpdate && (
            <Button variant="secondary" onClick={handleDeferUpdate}>
              稍后
            </Button>
          )}
          <Button variant={isManualUpdate ? 'primary' : 'secondary'} onClick={() => openAppReleasePage(updateInfo?.releaseUrl || pendingUpdate?.releaseUrl || '')} disabled={action !== 'none'}>
            下载页
          </Button>
          {pendingUpdate ? (
            <Button variant="danger" onClick={handleInstallPending} loading={action === 'download-now'} disabled={action !== 'none' && action !== 'download-now'}>
              立即安装
            </Button>
          ) : (
            <>
              {!isManualUpdate && (
              <Button variant="danger" onClick={() => handleDownload(false)} loading={action === 'download-now'} disabled={!canApplyOfficialUpdate || (action !== 'none' && action !== 'download-now')}>
                  {appUpdateInstallLabel(updateInfo)}
                </Button>
              )}
            </>
          )}
        </>
      }
    >
      <div className="space-y-3 text-sm text-[var(--color-text-secondary)]">
        {pendingUpdate ? (
          <p>版本 {pendingUpdate.version || '最新版本'} 已下载完成，可以现在启动安装程序。</p>
        ) : (
          <>
            <p>
              当前版本 {updateInfo?.currentVersion || '-'}，最新版本 {updateInfo?.latestVersion || '-'}。
            </p>
            {updateInfo?.asset ? (
              <div className="space-y-1 text-xs text-[var(--color-text-muted)]">
                {updateInfo.installerAsset && <p>当前平台安装包：{updateInfo.installerAsset.name}</p>}
              </div>
            ) : !isManualUpdate ? (
              <p className="text-xs text-[var(--color-warning)]">未匹配到当前系统安装包，可打开下载页手动下载。</p>
            ) : (
              <p className="text-xs text-[var(--color-warning)]">当前为解压版，请打开下载页手动下载适合当前平台的发布包。</p>
            )}
          </>
        )}
        <p className="text-xs text-[var(--color-text-muted)]">
          {pendingUpdate
            ? '安装程序启动后应用会自动退出，方便更新文件完成替换。'
            : isManualUpdate
              ? '解压版不在应用内自动下载或替换文件，请下载适合当前平台的发布包后手动安装或解压。'
              : isPortableUpdate
                ? '当前为便携版：下载并校验更新包后，只替换主程序，不会覆盖配置、数据、内核和代理运行时。'
                : '当前为安装版：下载当前平台安装包后会打开安装程序，并自动退出当前应用。'}
        </p>
        {!canDeferUpdate && action === 'none' && (
          <p className="text-xs font-medium text-[var(--color-warning)]">
            该版本已经使用过一次“稍后”，本次提示需要选择下载或安装操作，不能再次关闭。
          </p>
        )}
          {updateInfo?.downloaded && <p className="text-xs text-[var(--color-success)]">本地已有最新版本更新包，将核对后直接安装，无需重复下载。</p>}
        {updateProgress && (
          <div className="rounded-md border border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] px-3 py-2 space-y-2">
            <div className="flex items-center justify-between text-xs">
              <span>{updateProgress.message}</span>
              <span className="text-[var(--color-text-muted)]">{updateProgress.progress}%</span>
            </div>
            <Progress
              percent={updateProgress.progress}
              size="sm"
              status={updateProgress.phase === 'error' ? 'error' : updateProgress.phase === 'done' ? 'success' : 'normal'}
            />
          </div>
        )}
      </div>
    </Modal>
  )

  return modal
}

const LEGACY_APP_CLEANUP_DISMISS_KEY = 'trace-browser.legacy-app-cleanup.dismissed'

function LegacyAppCleanupModal() {
  const addNotification = useNotificationStore((s) => s.addNotification)
  const [legacyApp, setLegacyApp] = useState<{ appPath: string; metadataPaths: string[] }>({ appPath: '', metadataPaths: [] })
  const [open, setOpen] = useState(false)

  useEffect(() => {
    let dismissed = false
    try {
      dismissed = window.localStorage.getItem(LEGACY_APP_CLEANUP_DISMISS_KEY) === '1'
    } catch {
      dismissed = false
    }
    if (dismissed) return

    let cancelled = false
    const timer = window.setTimeout(() => {
      detectLegacyAppBundle()
        .then((result) => {
          if (!cancelled && result?.found && (result.appPath || result.metadataPaths.length > 0)) {
            setLegacyApp(result)
            setOpen(true)
          }
        })
        .catch(() => {})
    }, 2600)
    return () => {
      cancelled = true
      window.clearTimeout(timer)
    }
  }, [])

  const dismiss = () => {
    setOpen(false)
    try {
      window.localStorage.setItem(LEGACY_APP_CLEANUP_DISMISS_KEY, '1')
    } catch {}
  }

  const handleConfirm = async () => {
    try {
      await trashLegacyAppBundle(legacyApp.appPath, legacyApp.metadataPaths)
      dismiss()
      addNotification({
        type: 'success',
        title: '旧版本已清理',
        message: '旧版软件及残留数据已移入废纸篓，可随时从废纸篓恢复或彻底删除',
      })
    } catch (error) {
      console.error('TrashLegacyAppBundle failed', error)
      dismiss()
      addNotification({
        type: 'error',
        title: '旧版本清理失败',
        message: '移入废纸篓失败，请手动删除旧版软件及残留文件',
      })
    }
  }

  return (
    <ConfirmModal
      open={open}
      onClose={dismiss}
      onConfirm={handleConfirm}
      title="检测到旧版本应用"
      confirmText="移入废纸篓"
      danger
      content={
        <div className="space-y-2 text-sm">
          <p>系统中仍保留着旧版本软件。</p>
          <p className="text-xs text-[var(--color-text-muted)]">
            用户数据已自动迁移，确认后会把相关内容移入废纸篓，不会影响当前应用。
          </p>
        </div>
      }
    />
  )
}

function CloseConfirmModal() {
  const [open, setOpen] = useState(false)
  const [platform, setPlatform] = useState('windows')
  const [quittingAction, setQuittingAction] = useState<'minimize' | 'app-only' | 'app-and-browser' | null>(null)
  const importInProgress = useBackupStore((s) => s.importInProgress)
  const importProgress = useBackupStore((s) => s.importProgress)
  const importMessage = useBackupStore((s) => s.importMessage)
  const supportsTray = platform === 'windows'
  const quitting = quittingAction !== null

  useEffect(() => {
    const off = onRuntimeEvent('app:request-close', () => {
      setQuittingAction(null)
      setOpen(true)
    })
    return () => {
      if (typeof off === 'function') off()
    }
  }, [])

  useEffect(() => {
    let cancelled = false

    getRuntimeEnvironment()
      .then((info) => {
        if (!cancelled && info?.platform) {
          setPlatform(info.platform)
        }
      })
      .catch(() => {})

    return () => {
      cancelled = true
    }
  }, [])

  const closeModal = () => {
    if (quitting) return
    setOpen(false)
  }

  const handleMinimize = async () => {
    if (quitting) return
    setOpen(false)
    if (supportsTray) {
      // 等待后端确认窗口 SW_HIDE 完成，避免托盘 OnShow/焦点事件在隐藏
      // RPC 到达前抢先 Show，导致任务栏按钮残留与通知区图标重复。
      setQuittingAction('minimize')
      try {
        await hideRuntimeWindow()
      } finally {
        setQuittingAction(null)
      }
      return
    }
    minimiseRuntimeWindow()
  }

  const handleQuitAppOnly = async () => {
    setQuittingAction('app-only')
    try {
      await runWithTimeout(saveNormalWindowSize(), 500)
    } catch (error) {
      console.error('QuitAppOnly failed', error)
    }
    // The backend quit handler is intentionally fire-and-forget. Do not keep
    // the modal locked while Wails is waiting for the process to exit.
    void quitAppOnly().catch((error) => console.error('QuitAppOnly request failed', error))
    setOpen(false)
    setQuittingAction(null)
    quitRuntime()
  }

  const handleQuitAppAndBrowsers = async () => {
    setQuittingAction('app-and-browser')
    try {
      await runWithTimeout(saveNormalWindowSize(), 500)
    } catch (error) {
      console.error('Save window state before ForceQuit failed', error)
    }
    // Send exactly one full-shutdown request. quitRuntime only provides a
    // window-close fallback; it must not submit a second ForceQuit RPC. Give
    // the backend enough time to stop browsers and proxy runtimes first, so a
    // second Wails close callback cannot race the cleanup lock.
    void forceQuitApp().catch((error) => console.error('ForceQuit request failed', error))
    setOpen(false)
    setQuittingAction(null)
    quitRuntime(16000)
  }

  return (
    <Modal
      open={open}
      onClose={closeModal}
      title={importInProgress ? '关闭应用确认' : undefined}
      width={importInProgress ? '360px' : '420px'}
      closable={!quitting}
    >
      <div className="flex flex-col items-center pt-2 pb-6 px-4">
        <div className={`w-12 h-12 rounded-full flex items-center justify-center mb-4 ${
          importInProgress ? 'bg-[var(--color-warning-muted)] text-[var(--color-warning)]' : 'bg-[var(--color-error-muted)] text-[var(--color-error)]'
        }`}>
          <AlertCircle className="w-6 h-6" />
        </div>
        {importInProgress && (
          <h3 className="text-lg font-medium text-[var(--color-text-primary)] mb-2">
            正在加载中，是否关闭？
          </h3>
        )}
        {importInProgress ? (
          <p className="text-sm text-[var(--color-text-secondary)] text-center mb-6">
            当前正在加载配置
            {importProgress > 0 ? `（${importProgress}%）` : ''}。
            <br />
            {importMessage || '强制关闭会中断本次加载，是否仍要关闭应用？'}
          </p>
        ) : (
          <p className="mb-6 text-sm text-center text-[var(--color-text-secondary)]">
            可仅退出应用，或关闭所有应用、浏览器与代理程序。
          </p>
        )}

        <div className={`w-full ${importInProgress ? 'flex gap-3' : 'flex flex-col gap-2'}`}>
          {importInProgress ? (
            <>
              <Button variant="secondary" className="flex-1" onClick={closeModal} disabled={quitting}>
                继续加载
              </Button>
              <Button
                variant="danger"
                className="flex-1"
                onClick={handleQuitAppAndBrowsers}
                loading={quittingAction === 'app-and-browser'}
              >
                仍要关闭
              </Button>
            </>
          ) : (
            <>
              <Button
                variant="secondary"
                className="w-full"
                onClick={supportsTray ? handleMinimize : closeModal}
                disabled={quitting}
              >
                {supportsTray ? '最小化到托盘' : '取消'}
              </Button>
              <Button
                className="w-full"
                onClick={handleQuitAppOnly}
                loading={quittingAction === 'app-only'}
                disabled={quitting}
              >
                仅退出应用
              </Button>
              <Button
                variant="danger"
                className="w-full"
                onClick={handleQuitAppAndBrowsers}
                loading={quittingAction === 'app-and-browser'}
                disabled={quitting}
              >
                退出所有应用与浏览器
              </Button>
            </>
          )}
        </div>
      </div>
    </Modal>
  )
}

type WindowSyncMasterClosedPayload = {
  profileId?: string
  profileName?: string
  key?: string
  remainingProfileIds?: string[]
}

function remainingSyncProfileIds(payload: WindowSyncMasterClosedPayload): string[] {
  const rawIds = Array.isArray(payload?.remainingProfileIds)
    ? payload.remainingProfileIds
    : String(payload?.key || '').split(/\r?\n/)
  const seen = new Set<string>()
  const ids: string[] = []
  for (const rawId of rawIds) {
    const id = String(rawId || '').trim()
    if (!id || seen.has(id)) continue
    seen.add(id)
    ids.push(id)
  }
  return ids
}

function WindowSyncMasterClosedModal() {
  const [pending, setPending] = useState<{ masterName: string; profileIds: string[] } | null>(null)
  const [closing, setClosing] = useState(false)

  useEffect(() => {
    return onRuntimeEvent<WindowSyncMasterClosedPayload>('window-sync:master-closed', payload => {
      const profileIds = remainingSyncProfileIds(payload || {})
      const masterName = String(payload?.profileName || payload?.profileId || '主控窗口')
      if (profileIds.length === 0) {
        toast.warning(`主控窗口「${masterName}」已关闭，窗口同步已停止`)
        return
      }
      setClosing(false)
      setPending({ masterName, profileIds })
    })
  }, [])

  const closeModal = () => {
    if (closing) return
    setPending(null)
  }

  const closeRemainingProfiles = async () => {
    if (!pending) return
    setClosing(true)
    const results = await Promise.allSettled(pending.profileIds.map(profileId => stopBrowserInstance(profileId)))
    const failed = results.filter(result => result.status === 'rejected').length
    if (failed > 0) {
      toast.warning(`已关闭部分剩余实例，${failed} 个实例关闭失败`)
    } else {
      toast.success(`已关闭剩余 ${pending.profileIds.length} 个同步实例`)
    }
    setClosing(false)
    setPending(null)
  }

  return (
    <Modal
      open={!!pending}
      onClose={closeModal}
      title="窗口同步已停止"
      width="420px"
      closable={!closing}
    >
      <div className="space-y-5">
        <div className="text-sm leading-6 text-[var(--color-text-secondary)]">
          主控实例「{pending?.masterName}」已关闭，窗口同步已立即停止。是否关闭剩余 {pending?.profileIds.length || 0} 个同步实例？
        </div>
        <div className="flex justify-end gap-3">
          <Button variant="secondary" onClick={closeModal} disabled={closing}>
            保留实例
          </Button>
          <Button variant="danger" onClick={closeRemainingProfiles} loading={closing}>
            关闭剩余实例
          </Button>
        </div>
      </div>
    </Modal>
  )
}

function AppRoutes({ fallback }: { fallback: ReactNode }) {
  const location = useLocation()
  const isRpaDesigner = location.pathname.startsWith('/browser/rpa/designer')

  if (isRpaDesigner) {
    return (
      <div className="flex h-full min-h-0 flex-col overflow-hidden bg-[var(--color-bg-base)]">
        <header
          className="window-titlebar flex h-10 shrink-0 items-center justify-between border-b border-[var(--color-border-default)] bg-[var(--color-bg-surface)] pl-4 pr-2"
          onDoubleClick={handleTitlebarDoubleClick}
        >
          <span className="text-sm font-medium text-[var(--color-text-secondary)]">Lemon-like Designer</span>
          <WindowControls />
        </header>
        <div className="min-h-0 flex-1 overflow-auto p-5">
          <Suspense fallback={fallback}>
            <Routes>
              <Route path="/browser/rpa/designer" element={<RpaDesignerPage />} />
              <Route path="/browser/rpa/designer/:workflowId" element={<RpaDesignerPage />} />
            </Routes>
          </Suspense>
        </div>
      </div>
    )
  }

  return (
    <Layout>
      <Suspense fallback={fallback}>
        <Routes>
          <Route path="/" element={<DashboardPage />} />
          <Route path="/charts" element={<ChartsPage />} />
          <Route path="/settings" element={<SettingsPage />} />
          <Route path="/profile" element={<ProfilePage />} />
          <Route path="/admin/keygen" element={<AdminKeygenPage />} />
          <Route path="/browser/list" element={<BrowserListPage />} />
          <Route path="/browser/detail/:id" element={<BrowserDetailPage />} />
          <Route path="/browser/edit/:id" element={<BrowserEditPage />} />
          <Route path="/browser/copy/:id" element={<BrowserCopyPage />} />
          <Route path="/browser/monitor" element={<Navigate to="/browser/list" replace />} />
          <Route path="/browser/logs" element={<BrowserLogsPage />} />
          <Route path="/browser/proxy-pool" element={<ProxyPoolPage />} />
          <Route path="/browser/cores" element={<CoreManagementPage />} />
          <Route path="/browser/extensions" element={<ExtensionManagementPage />} />
          <Route path="/browser/rpa" element={<RpaManagementPage />} />
          <Route path="/browser/rpa/instance-templates" element={<InstanceTemplateManagementPage />} />
          <Route path="/browser/rpa/instance-templates/:id" element={<InstanceTemplateEditPage />} />
          <Route path="/browser/bookmarks" element={<Navigate to="/browser/organization?tab=defaults" replace />} />
          <Route path="/browser/start-urls" element={<Navigate to="/browser/organization?tab=defaults" replace />} />
          <Route path="/browser/automation" element={<AutomationPage />} />
          <Route path="/browser/launch-api" element={<LaunchApiDocsPage />} />
          <Route path="/browser/organization" element={<OrganizationManagementPage />} />
          <Route path="/browser/tags" element={<Navigate to="/browser/organization" replace />} />
          <Route path="/browser/groups" element={<Navigate to="/browser/organization?tab=groups" replace />} />
          <Route path="/system/tutorial" element={<UsageTutorialPage />} />
        </Routes>
      </Suspense>
    </Layout>
  )
}

function App() {
  useWailsNotifications()
  const autoUpdateModal = useAutoUpdateCheck()
  const [quickLaunchOpen, setQuickLaunchOpen] = useState(false)
  const routeFallback = (
    <div className="flex min-h-[240px] items-center justify-center py-10">
      <Loading text="页面加载中..." />
    </div>
  )

  useEffect(() => {
    const preventPageZoomShortcut = (event: KeyboardEvent) => {
      if (!(event.ctrlKey || event.metaKey)) return
      if (!['+', '-', '=', '0', 'Add', 'Subtract'].includes(event.key)) return
      event.preventDefault()
    }
    const preventPageZoomWheel = (event: WheelEvent) => {
      if (!(event.ctrlKey || event.metaKey)) return
      event.preventDefault()
    }
    const preventPageZoomGesture = (event: Event) => {
      event.preventDefault()
    }
    const wheelOptions: AddEventListenerOptions = { capture: true, passive: false }

    window.addEventListener('keydown', preventPageZoomShortcut, true)
    window.addEventListener('wheel', preventPageZoomWheel, wheelOptions)
    document.addEventListener('gesturestart', preventPageZoomGesture, wheelOptions)
    document.addEventListener('gesturechange', preventPageZoomGesture, wheelOptions)
    return () => {
      window.removeEventListener('keydown', preventPageZoomShortcut, true)
      window.removeEventListener('wheel', preventPageZoomWheel, wheelOptions)
      document.removeEventListener('gesturestart', preventPageZoomGesture, wheelOptions)
      document.removeEventListener('gesturechange', preventPageZoomGesture, wheelOptions)
    }
  }, [])

  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.isComposing) return
      if (!(event.ctrlKey || event.metaKey)) return
      if (event.key.toLowerCase() !== 'k') return
      event.preventDefault()
      setQuickLaunchOpen((prev) => !prev)
    }

    window.addEventListener('keydown', onKeyDown)
    return () => {
      window.removeEventListener('keydown', onKeyDown)
    }
  }, [])

  useEffect(() => {
    let timer: number | undefined

    const scheduleSave = () => {
      if (timer) window.clearTimeout(timer)
      timer = window.setTimeout(() => {
        void saveNormalWindowSize()
      }, 600)
    }

    window.addEventListener('resize', scheduleSave)
    scheduleSave()
    return () => {
      if (timer) window.clearTimeout(timer)
      window.removeEventListener('resize', scheduleSave)
    }
  }, [])

  return (
    <ThemeProvider>
      <Router>
        <ProfileTransferDeepLinkBridge />
        <AppRoutes fallback={routeFallback} />
        <ToastContainer />
        {autoUpdateModal}
        <LegacyAppCleanupModal />
        <CloseConfirmModal />
        <WindowSyncMasterClosedModal />
        <Suspense fallback={null}>
          <FirstRunOnboarding />
        </Suspense>
        <Suspense fallback={null}>
          {quickLaunchOpen ? (
            <QuickLaunchModal open={quickLaunchOpen} onClose={() => setQuickLaunchOpen(false)} />
          ) : null}
        </Suspense>
      </Router>
    </ThemeProvider>
  )
}

export default App
