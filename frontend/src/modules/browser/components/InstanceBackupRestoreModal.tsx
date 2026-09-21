import { useEffect, useMemo, useRef, useState } from 'react'
import { Cloud, Download, FileArchive, RefreshCw, Upload } from 'lucide-react'
import { Button, Modal, Progress, toast } from '../../../shared/components'
import {
  chooseProfileBackupImportPackage,
  exportProfileBackup,
  importProfileBackup,
  listCloudProfileBackups,
  onCloudProfileBackupProgress,
  onProfileBackupProgress,
  prepareCloudProfileBackupRestore,
  uploadCloudProfileBackup,
  type BrowserProfileBackupActionResult,
  type BrowserProfileBackupProgress,
  type CloudSyncBackupItem,
} from '../api'
import type { BrowserProfile } from '../types'
import { resolveActionErrorMessage } from '../utils/actionErrors'
import type { BackupRestoreDemoTab } from '../browserOnboardingEvents'
import { BrowserCheckbox } from './BrowserThemeControls'

type ExportScope = 'all' | 'selected' | 'filtered' | 'custom'

interface Props {
  open: boolean
  onClose: () => void
  profiles: BrowserProfile[]
  totalCount: number
  selectedProfileIds: string[]
  filteredProfileIds: string[]
  onRestored: () => void
  demoTab?: BackupRestoreDemoTab | null
}

type ProgressLog = {
  id: string
  text: string
  phase: string
  time: string
}

const cookieNotice = '仅备份非无痕窗口中的持久 Cookie。无痕窗口关闭后不会保留 Cookie，实例关闭时也无法读取无痕内容。'

function resolveDemoTab(tab?: BackupRestoreDemoTab | null): 'export' | 'restore' {
  return tab === 'restore' || tab === 'restore-cloud' ? 'restore' : 'export'
}

function resolveDemoRestoreSource(tab?: BackupRestoreDemoTab | null): 'local' | 'cloud' {
  return tab === 'restore-cloud' ? 'cloud' : 'local'
}

export function InstanceBackupRestoreModal({
  open,
  onClose,
  profiles,
  totalCount,
  selectedProfileIds,
  filteredProfileIds,
  onRestored,
  demoTab,
}: Props) {
  const [tab, setTab] = useState<'export' | 'restore'>('export')
  const [exportTarget, setExportTarget] = useState<'local' | 'cloud'>('local')
  const [restoreSource, setRestoreSource] = useState<'local' | 'cloud'>('local')
  const [scope, setScope] = useState<ExportScope>('all')
  const [includeCookies, setIncludeCookies] = useState(true)
  const [includePlainCookies, setIncludePlainCookies] = useState(false)
  const [restoreCookies, setRestoreCookies] = useState(true)
  const [busy, setBusy] = useState(false)
  const busyRef = useRef(false)
  const [preparedCloudBackupId, setPreparedCloudBackupId] = useState('')
  const [preparingCloudBackupId, setPreparingCloudBackupId] = useState('')
  const [progress, setProgress] = useState<BrowserProfileBackupProgress | null>(null)
  const [logs, setLogs] = useState<ProgressLog[]>([])
  const [preview, setPreview] = useState<BrowserProfileBackupActionResult | null>(null)
  const [lastResult, setLastResult] = useState<BrowserProfileBackupActionResult | null>(null)
  const [customProfileIds, setCustomProfileIds] = useState<Set<string>>(new Set())
  const [restoreProfileIds, setRestoreProfileIds] = useState<Set<string>>(new Set())
  const [exportCompleted, setExportCompleted] = useState(false)
  const [restoreCompleted, setRestoreCompleted] = useState(false)
  const [cloudBackups, setCloudBackups] = useState<CloudSyncBackupItem[]>([])
  const [cloudBackupsLoading, setCloudBackupsLoading] = useState(false)

  const selectedCount = selectedProfileIds.length
  const filteredCount = filteredProfileIds.length

  useEffect(() => {
    if (!open) return
    setScope(selectedCount > 0 ? 'selected' : 'all')
    setTab(resolveDemoTab(demoTab))
    setExportTarget('local')
    setRestoreSource(resolveDemoRestoreSource(demoTab))
    setProgress(null)
    setLogs([])
    setPreview(null)
    setLastResult(null)
    setCustomProfileIds(new Set(selectedProfileIds))
    setRestoreProfileIds(new Set())
    setExportCompleted(false)
    setRestoreCompleted(false)
    setPreparedCloudBackupId('')
    setPreparingCloudBackupId('')
    // Selection/list refreshes must not reset an in-flight or completed task.
    // Take the initial selection only when a new modal session opens.
  }, [open])

  useEffect(() => {
    if (!open || !demoTab) return
    setTab(resolveDemoTab(demoTab))
    setRestoreSource(resolveDemoRestoreSource(demoTab))
  }, [demoTab, open])

  useEffect(() => {
    if (!open) return
    const applyProgress = (item: BrowserProfileBackupProgress) => {
      if (!busyRef.current) return
      setProgress(item)
      setLogs(prev => [
        ...prev.slice(-39),
        {
          id: `${Date.now()}-${prev.length}`,
          text: item.message || item.phase,
          phase: item.phase,
          time: item.timestamp || new Date().toLocaleTimeString('zh-CN', { hour12: false }),
        },
      ])
    }
    const offProfile = onProfileBackupProgress(applyProgress)
    const offCloud = onCloudProfileBackupProgress(applyProgress)
    return () => {
      offProfile()
      offCloud()
    }
  }, [open])

  useEffect(() => {
    if (!open || tab !== 'restore' || restoreSource !== 'cloud') return
    void handleCloudBackupRefresh(false)
  }, [open, tab, restoreSource])

  const exportCount = useMemo(() => {
    if (scope === 'selected') return selectedCount
    if (scope === 'filtered') return filteredCount
    if (scope === 'custom') return customProfileIds.size
    return totalCount
  }, [customProfileIds.size, filteredCount, scope, selectedCount, totalCount])

  const activeExportProfileIds = () => {
    if (scope === 'selected') return selectedProfileIds
    if (scope === 'filtered') return filteredProfileIds
    if (scope === 'custom') return Array.from(customProfileIds)
    return []
  }

  const restoreProfiles = preview?.profiles || []
  const restoreSelectedCount = restoreProfiles.length > 0 ? restoreProfileIds.size : preview ? (preview.summary.profileCount || preview.profileCount) : 0
  const canRestore = !!preview && !preview.cancelled && !restoreCompleted && (restoreProfiles.length === 0 || restoreProfileIds.size > 0)

  const setScopeValue = (next: ExportScope) => {
    setScope(next)
  }

  const toggleCustomProfile = (profileId: string) => {
    setCustomProfileIds(prev => {
      const next = new Set(prev)
      if (next.has(profileId)) next.delete(profileId)
      else next.add(profileId)
      return next
    })
  }

  const toggleRestoreProfile = (profileId: string) => {
    setRestoreProfileIds(prev => {
      const next = new Set(prev)
      if (next.has(profileId)) next.delete(profileId)
      else next.add(profileId)
      return next
    })
  }

  const handleExport = async () => {
    if (busyRef.current || exportCompleted) return
    if (exportCount <= 0) {
      toast.warning('没有可导出的实例')
      return
    }
    busyRef.current = true
    setBusy(true)
    setProgress(null)
    setLogs([])
    setLastResult(null)
    try {
      const input = {
        scope,
        profileIds: activeExportProfileIds(),
        includeCookies,
        includePlainCookiesWhenRunning: includePlainCookies,
      }
      const result = exportTarget === 'cloud'
        ? (await uploadCloudProfileBackup(input)).profileBackup
        : await exportProfileBackup(input)
      setLastResult(result)
      if (result.cancelled) {
        setProgress(null)
        toast.info(result.message || '已取消导出')
      } else {
        setExportCompleted(true)
        setProgress({ phase: 'done', progress: 100, message: result.message || '实例备份完成' })
        toast.success(exportTarget === 'cloud'
          ? `实例云端备份已上传：${result.profileCount || result.exported} 个实例`
          : `实例备份已导出：${result.profileCount || result.exported} 个实例`)
        if (exportTarget === 'cloud') {
          void handleCloudBackupRefresh(false)
        }
      }
    } catch (error: unknown) {
      toast.error(resolveActionErrorMessage(error, '实例备份导出失败'))
    } finally {
      busyRef.current = false
      setBusy(false)
    }
  }

  const handleChoosePackage = async () => {
    if (busyRef.current || restoreCompleted) return
    setRestoreSource('local')
    busyRef.current = true
    setBusy(true)
    setProgress(null)
    setLogs([])
    setLastResult(null)
    try {
      const result = await chooseProfileBackupImportPackage()
      if (result.cancelled) {
        toast.info(result.message || '已取消选择')
      } else {
        setPreview(result)
        setRestoreProfileIds(new Set((result.profiles || []).map(item => item.profileId).filter(Boolean)))
        setRestoreCompleted(false)
        toast.success('实例备份包校验通过')
      }
    } catch (error: unknown) {
      toast.error(resolveActionErrorMessage(error, '实例备份包校验失败'))
    } finally {
      busyRef.current = false
      setBusy(false)
    }
  }

  const handleCloudBackupRefresh = async (notify = true) => {
    setCloudBackupsLoading(true)
    try {
      const result = await listCloudProfileBackups()
      setCloudBackups(result.list || [])
      if (notify) toast.success('实例云端备份列表已刷新')
    } catch (error: unknown) {
      toast.error(resolveActionErrorMessage(error, '获取实例云端备份失败'))
    } finally {
      setCloudBackupsLoading(false)
    }
  }

  const handlePrepareCloudRestore = async (backup: CloudSyncBackupItem) => {
    if (busyRef.current || restoreCompleted || (preparedCloudBackupId === backup.id && preview)) return
    setPreparingCloudBackupId(backup.id)
    setPreparedCloudBackupId('')
    setPreview(null)
    setRestoreSource('cloud')
    busyRef.current = true
    setBusy(true)
    setProgress({ phase: 'starting', progress: 0, message: '准备下载实例云端备份...' })
    setLogs([])
    setLastResult(null)
    try {
      const result = await prepareCloudProfileBackupRestore(backup.id)
      if (result.cancelled) {
        setProgress(null)
        toast.info(result.message || '已取消下载')
        return
      }
      setPreview(result)
      setPreparedCloudBackupId(backup.id)
      setRestoreProfileIds(new Set((result.profiles || []).map(item => item.profileId).filter(Boolean)))
      setRestoreCompleted(false)
      setProgress({ phase: 'done', progress: 100, message: '实例云端备份已下载并校验通过' })
      toast.success('实例云端备份已下载并校验通过')
    } catch (error: unknown) {
      toast.error(resolveActionErrorMessage(error, '实例云端备份校验失败'))
    } finally {
      setPreparingCloudBackupId('')
      busyRef.current = false
      setBusy(false)
    }
  }

  const handleRestore = async () => {
    if (busyRef.current || !canRestore) return
    const zipPath = preview?.zipPath || preview?.summary?.zipPath || ''
    if (!zipPath) {
      toast.warning('请先选择实例备份包')
      return
    }
    busyRef.current = true
    setBusy(true)
    setProgress(null)
    setLogs([])
    setLastResult(null)
    try {
      const result = await importProfileBackup({
        zipPath,
        restoreCookies,
        profileIds: restoreProfiles.length > 0 ? Array.from(restoreProfileIds) : undefined,
      })
      setLastResult(result)
      if (result.cancelled) {
        setProgress(null)
        toast.info(result.message || '已取消恢复')
        return
      }
      const completed = result.imported > 0 || !result.failed
      setRestoreCompleted(completed)
      const message = `实例恢复完成：成功 ${result.imported}${result.failed ? `，失败 ${result.failed}` : ''}`
      setProgress({ phase: result.failed ? 'error' : 'done', progress: 100, message })
      if (result.failed) toast.warning(message)
      else toast.success(message)
      if (completed) onRestored()
    } catch (error: unknown) {
      toast.error(resolveActionErrorMessage(error, '实例恢复失败'))
    } finally {
      busyRef.current = false
      setBusy(false)
    }
  }

  const completed = tab === 'export' ? exportCompleted : restoreCompleted

  const progressStatus = progress?.phase === 'error'
    ? 'error'
    : progress?.phase === 'done'
      ? 'success'
      : 'normal'

  return (
    <Modal
      open={open}
      onClose={() => {
        if (!busyRef.current) onClose()
      }}
      title="实例备份与恢复"
      width="760px"
      closable={!busy}
      footer={
        <>
          <Button variant="secondary" onClick={onClose} disabled={busy}>关闭</Button>
          {!completed && (tab === 'export' ? (
            <Button onClick={handleExport} loading={busy} disabled={exportCount <= 0 || exportCompleted}>
              {exportTarget === 'cloud' ? <Cloud className="w-4 h-4" /> : <Download className="w-4 h-4" />}
              {exportCompleted ? (exportTarget === 'cloud' ? '已上传' : '已导出') : (exportTarget === 'cloud' ? '上传云端' : '开始导出')}
            </Button>
          ) : (
            <Button onClick={handleRestore} loading={busy} disabled={!canRestore}>
              <Upload className="w-4 h-4" />
              {restoreCompleted ? '已恢复' : '开始恢复'}
            </Button>
          ))}
        </>
      }
    >
      <div className="space-y-4">
        <div className="inline-flex rounded-lg border border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] p-1 shadow-inner">
          <button
            type="button"
            disabled={busy || completed}
            aria-pressed={tab === 'export'}
            className={`h-8 px-4 rounded-md text-sm font-medium transition-all duration-200 ${tab === 'export' ? 'bg-[var(--color-accent)] text-[var(--color-accent-foreground)] shadow-md ring-1 ring-[var(--color-accent)]/40' : 'text-[var(--color-text-secondary)] hover:bg-[var(--color-bg-muted)] hover:text-[var(--color-text-primary)]'}`}
            onClick={() => setTab('export')}
          >
            导出
          </button>
          <button
            type="button"
            disabled={busy || completed}
            aria-pressed={tab === 'restore'}
            className={`h-8 px-4 rounded-md text-sm font-medium transition-all duration-200 ${tab === 'restore' ? 'bg-[var(--color-accent)] text-[var(--color-accent-foreground)] shadow-md ring-1 ring-[var(--color-accent)]/40' : 'text-[var(--color-text-secondary)] hover:bg-[var(--color-bg-muted)] hover:text-[var(--color-text-primary)]'}`}
            onClick={() => setTab('restore')}
          >
            导入恢复
          </button>
        </div>

        <div className="rounded-md border border-[var(--color-warning)]/35 bg-[var(--color-warning-muted)] px-3 py-2 text-xs leading-5 text-[var(--color-warning)]">
          {cookieNotice}
        </div>

        <fieldset disabled={busy || completed} className="min-w-0 disabled:opacity-60">
        {tab === 'export' ? (
          <div className="space-y-4">
            <div>
              <div className="text-sm font-medium text-[var(--color-text-primary)] mb-2">备份位置</div>
              <div className="inline-flex rounded-lg border border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] p-1">
                <ModeButton active={exportTarget === 'local'} label="本地文件" onClick={() => {
                  setExportTarget('local')
                  setExportCompleted(false)
                }} />
                <ModeButton active={exportTarget === 'cloud'} label="云端备份" onClick={() => {
                  setExportTarget('cloud')
                  setExportCompleted(false)
                }} />
              </div>
            </div>

            <div>
              <div className="text-sm font-medium text-[var(--color-text-primary)] mb-2">导出范围</div>
              <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-2">
                <ScopeButton active={scope === 'all'} label="全部实例" count={totalCount} onClick={() => setScopeValue('all')} />
                <ScopeButton active={scope === 'selected'} label="列表已选" count={selectedCount} disabled={selectedCount === 0} onClick={() => setScopeValue('selected')} />
                <ScopeButton active={scope === 'filtered'} label="当前筛选" count={filteredCount} disabled={filteredCount === 0} onClick={() => setScopeValue('filtered')} />
                <ScopeButton active={scope === 'custom'} label="自定义实例" count={customProfileIds.size} disabled={profiles.length === 0} onClick={() => setScopeValue('custom')} />
              </div>
            </div>

            {scope === 'custom' && (
              <div className="rounded-md border border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] p-3 space-y-2">
                <div className="flex items-center justify-between gap-2">
                  <div className="text-sm font-medium text-[var(--color-text-primary)]">选择要备份的实例</div>
                  <div className="flex gap-2">
                    <Button
                      type="button"
                      size="sm"
                      variant="ghost"
                      onClick={() => {
                        setCustomProfileIds(new Set(profiles.map(item => item.profileId)))
                      }}
                    >
                      全选
                    </Button>
                    <Button
                      type="button"
                      size="sm"
                      variant="ghost"
                      onClick={() => {
                        setCustomProfileIds(new Set())
                      }}
                    >
                      清空
                    </Button>
                  </div>
                </div>
                <div className="max-h-44 overflow-y-auto space-y-1 pr-1">
                  {profiles.map(profile => (
                    <BrowserCheckbox
                      key={profile.profileId}
                      className="w-full justify-start gap-2 rounded px-2 py-1.5 text-sm text-[var(--color-text-primary)] hover:bg-[var(--color-bg-muted)] [&>span:last-child]:flex [&>span:last-child]:min-w-0 [&>span:last-child]:flex-1 [&>span:last-child]:items-center [&>span:last-child]:gap-2"
                      checked={customProfileIds.has(profile.profileId)}
                      onChange={() => toggleCustomProfile(profile.profileId)}
                      ariaLabel={`选择实例 ${profile.profileName || profile.profileId}`}
                      label={(
                        <>
                          <span className="min-w-0 flex-1 truncate">{profile.profileName || profile.profileId}</span>
                          <span className="shrink-0 text-xs text-[var(--color-text-muted)]">{profile.running ? '运行中' : '已停止'}</span>
                        </>
                      )}
                    />
                  ))}
                </div>
              </div>
            )}

            <div className="space-y-2">
              <BrowserCheckbox checked={includeCookies} onChange={setIncludeCookies} ariaLabel="包含非无痕持久 Cookie" className="justify-start gap-2 text-sm text-[var(--color-text-primary)]" label="包含非无痕持久 Cookie" />
              <BrowserCheckbox checked={includePlainCookies} onChange={setIncludePlainCookies} disabled={!includeCookies} ariaLabel="运行中实例额外导出明文 Cookie 快照" className="justify-start gap-2 text-sm text-[var(--color-text-primary)]" label="运行中实例额外导出明文 Cookie 快照" />
            </div>

            <div className="rounded-md border border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] px-3 py-2 text-sm text-[var(--color-text-secondary)]">
              将{exportTarget === 'cloud' ? '上传' : '导出'} {exportCount} 个实例，恢复时默认创建新实例并自动重命名。
            </div>
          </div>
        ) : (
          <div className="space-y-4">
            <div>
              <div className="text-sm font-medium text-[var(--color-text-primary)] mb-2">恢复来源</div>
              <div className="inline-flex rounded-lg border border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] p-1">
                <ModeButton active={restoreSource === 'local'} label="本地文件" onClick={() => {
                  setRestoreSource('local')
                  setPreview(null)
                  setRestoreCompleted(false)
                }} />
                <ModeButton active={restoreSource === 'cloud'} label="云端备份" onClick={() => {
                  setRestoreSource('cloud')
                  setPreview(null)
                  setRestoreCompleted(false)
                }} />
              </div>
            </div>

            {restoreSource === 'local' ? (
              <Button variant="secondary" onClick={handleChoosePackage} loading={busy}>
                <FileArchive className="w-4 h-4" />
                选择实例备份包
              </Button>
            ) : (
              <div className="rounded-md border border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] p-3 space-y-3">
                <div className="flex items-center justify-between gap-3">
                  <div>
                    <div className="text-sm font-medium text-[var(--color-text-primary)]">实例云端备份</div>
                    <div className="mt-1 text-xs text-[var(--color-text-muted)]">选择云端备份后会先下载并校验，再进行恢复。</div>
                  </div>
                  <Button
                    type="button"
                    size="sm"
                    variant="secondary"
                    onClick={() => handleCloudBackupRefresh(true)}
                    loading={cloudBackupsLoading}
                    disabled={busy}
                  >
                    <RefreshCw className="w-3.5 h-3.5" />
                    刷新
                  </Button>
                </div>
                {cloudBackups.length === 0 ? (
                  <div className="rounded border border-[var(--color-border-muted)] bg-[var(--color-bg-primary)] px-3 py-6 text-center text-sm text-[var(--color-text-muted)]">
                    {cloudBackupsLoading ? '正在加载实例云端备份...' : '暂无实例云端备份'}
                  </div>
                ) : (
                  <div className="max-h-48 overflow-y-auto divide-y divide-[var(--color-border-muted)] rounded border border-[var(--color-border-muted)] bg-[var(--color-bg-primary)]">
                    {cloudBackups.map(backup => (
                      <div key={backup.id} className="flex items-center justify-between gap-3 px-3 py-2">
                        <div className="min-w-0">
                          <div className="truncate text-sm font-medium text-[var(--color-text-primary)]" title={backup.name || backup.id}>
                            {backup.name || backup.id}
                          </div>
                          <div className="mt-1 flex flex-wrap gap-x-3 gap-y-1 text-xs text-[var(--color-text-muted)]">
                            <span>{formatCloudBackupTime(backup.createdAt)}</span>
                            <span>{formatBytes(backup.sizeBytes)}</span>
                            <span className="max-w-[180px] truncate" title={backup.id}>{backup.id}</span>
                          </div>
                        </div>
                        <Button
                          type="button"
                          size="sm"
                          variant="secondary"
                          onClick={() => handlePrepareCloudRestore(backup)}
                          loading={preparingCloudBackupId === backup.id}
                          disabled={busy || (preparedCloudBackupId === backup.id && !!preview)}
                        >
                          <Cloud className="w-3.5 h-3.5" />
                          {preparedCloudBackupId === backup.id && preview ? '已下载并校验' : '下载预览'}
                        </Button>
                      </div>
                    ))}
                  </div>
                )}
              </div>
            )}
            {preview && !preview.cancelled && (
              <div className="rounded-md border border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] p-3 space-y-3">
                <div className="flex items-start justify-between gap-3">
                  <div>
                    <div className="text-sm font-medium text-[var(--color-text-primary)]">备份包摘要</div>
                    <div className="mt-1 text-xs text-[var(--color-text-muted)] break-all">{preview.zipPath}</div>
                  </div>
                  <span className="text-xs text-[var(--color-text-muted)]">v{preview.summary.version || 1}</span>
                </div>
                <div className="grid grid-cols-2 sm:grid-cols-4 gap-2 text-xs">
                  <SummaryItem label="实例数" value={String(preview.summary.profileCount || preview.profileCount)} />
                  <SummaryItem label="Cookie 实例" value={String(preview.summary.cookieProfileCount || preview.cookieProfileCount)} />
                  <SummaryItem label="创建时间" value={formatSummaryTime(preview.summary.createdAt || preview.createdAt)} />
                  <SummaryItem label="来源系统" value={preview.summary.sourceOs || '-'} />
                </div>
                <BrowserCheckbox checked={restoreCookies} onChange={setRestoreCookies} ariaLabel="恢复非无痕持久 Cookie" className="justify-start gap-2 text-sm text-[var(--color-text-primary)]" label="恢复非无痕持久 Cookie" />
                {restoreProfiles.length > 0 && (
                  <div className="space-y-2">
                    <div className="flex items-center justify-between gap-2">
                      <div className="text-sm font-medium text-[var(--color-text-primary)]">
                        选择要恢复的实例（已选 {restoreSelectedCount} / {restoreProfiles.length}）
                      </div>
                      <div className="flex gap-2">
                        <Button type="button" size="sm" variant="ghost" onClick={() => {
                          setRestoreProfileIds(new Set(restoreProfiles.map(item => item.profileId)))
                        }}>
                          全选
                        </Button>
                        <Button type="button" size="sm" variant="ghost" onClick={() => {
                          setRestoreProfileIds(new Set())
                        }}>
                          清空
                        </Button>
                      </div>
                    </div>
                    <div className="max-h-48 overflow-y-auto rounded border border-[var(--color-border-muted)] bg-[var(--color-bg-primary)] divide-y divide-[var(--color-border-muted)]">
                      {restoreProfiles.map(profile => (
                        <BrowserCheckbox
                          key={profile.profileId}
                          className="w-full justify-start gap-2 px-3 py-2 text-sm text-[var(--color-text-primary)] hover:bg-[var(--color-bg-muted)] [&>span:last-child]:flex [&>span:last-child]:min-w-0 [&>span:last-child]:flex-1 [&>span:last-child]:items-center [&>span:last-child]:gap-2"
                          checked={restoreProfileIds.has(profile.profileId)}
                          onChange={() => toggleRestoreProfile(profile.profileId)}
                          ariaLabel={`选择恢复实例 ${profile.profileName || profile.profileId}`}
                          label={(
                            <>
                              <span className="min-w-0 flex-1 text-left">
                                <span className="block truncate">{profile.profileName || profile.profileId}</span>
                                <span className="block truncate text-xs text-[var(--color-text-muted)]">{profile.userDataDir || profile.profileId}</span>
                              </span>
                              <span className="shrink-0 text-xs text-[var(--color-text-muted)]">{profile.hasCookies ? `Cookie ${profile.cookieFileCount}` : '无 Cookie'}</span>
                            </>
                          )}
                        />
                      ))}
                    </div>
                  </div>
                )}
                <div className="text-xs text-[var(--color-text-muted)]">
                  恢复模式：创建新实例；冲突处理：自动重命名。
                </div>
              </div>
            )}
          </div>
        )}

        </fieldset>

        {progress && (
          <div className="rounded-md border border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] px-3 py-2 space-y-2">
            <div className="flex items-center justify-between text-xs">
              <span className="text-[var(--color-text-secondary)]">{progress.message || '处理中'}</span>
              <span className="text-[var(--color-text-muted)]">{progress.entryIndex && progress.entryTotal ? `${progress.entryIndex}/${progress.entryTotal}` : progress.phase}</span>
            </div>
            <Progress percent={progress.progress} size="sm" status={progressStatus} />
          </div>
        )}

        {logs.length > 0 && (
          <div className="rounded-md border border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] p-3">
            <div className="flex items-center justify-between text-xs mb-2">
              <span className="text-[var(--color-text-secondary)]">处理日志</span>
              <span className="text-[var(--color-text-muted)]">{logs.length} 条</span>
            </div>
            <div className="max-h-32 overflow-y-auto space-y-1">
              {logs.map(item => (
                <div key={item.id} className="text-xs leading-5 font-mono">
                  <span className="text-[var(--color-text-muted)] mr-2">{item.time}</span>
                  <span className={item.phase === 'error' ? 'text-[var(--color-error)]' : item.phase === 'done' ? 'text-[var(--color-success)]' : 'text-[var(--color-text-secondary)]'}>
                    {item.text}
                  </span>
                </div>
              ))}
            </div>
          </div>
        )}

        {lastResult?.warnings?.length ? (
          <div className="rounded-md border border-[var(--color-warning)]/30 bg-[var(--color-warning)]/10 p-3">
            <div className="text-sm font-medium text-[var(--color-text-primary)] mb-2">处理提示</div>
            <div className="max-h-28 overflow-y-auto space-y-1">
              {lastResult.warnings.slice(0, 20).map((item, index) => (
                <div key={`${item.profileId || index}-${index}`} className="text-xs leading-5 text-[var(--color-text-secondary)]">
                  {item.profileName || item.profileId || '实例'}：{item.message}
                </div>
              ))}
            </div>
          </div>
        ) : null}
      </div>
    </Modal>
  )
}

function ScopeButton({ active, label, count, disabled, onClick }: { active: boolean; label: string; count: number; disabled?: boolean; onClick: () => void }) {
  const activeClass = 'border-[var(--color-accent)] bg-[var(--color-accent-muted)] text-[var(--color-accent)] shadow-sm'
  const inactiveClass = 'border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] text-[var(--color-text-primary)] hover:border-[var(--color-accent)] hover:bg-[var(--color-bg-muted)]'
  return (
    <button
      type="button"
      disabled={disabled}
      aria-pressed={active}
      onClick={onClick}
      className={`h-16 rounded-md border px-3 text-left transition-colors ${active ? activeClass : inactiveClass} ${disabled ? 'opacity-50 cursor-not-allowed' : ''}`}
    >
      <div className={`text-sm font-medium ${active ? 'text-[var(--color-accent)]' : 'text-[var(--color-text-primary)]'}`}>{label}</div>
      <div className={`mt-1 text-xs ${active ? 'text-[var(--color-accent)]' : 'text-[var(--color-text-muted)]'}`}>{count} 个实例</div>
    </button>
  )
}

function ModeButton({ active, label, onClick }: { active: boolean; label: string; onClick: () => void }) {
  return (
    <button
      type="button"
      aria-pressed={active}
      onClick={onClick}
      className={`h-8 rounded-md px-4 text-sm font-medium transition-all duration-200 ${active ? 'bg-[var(--color-accent)] text-[var(--color-accent-foreground)] shadow-sm' : 'text-[var(--color-text-secondary)] hover:bg-[var(--color-bg-muted)] hover:text-[var(--color-text-primary)]'}`}
    >
      {label}
    </button>
  )
}

function SummaryItem({ label, value }: { label: string; value: string }) {
  return (
    <div className="rounded border border-[var(--color-border-muted)] bg-[var(--color-bg-primary)] px-2 py-2">
      <div className="text-[var(--color-text-muted)]">{label}</div>
      <div className="mt-1 font-medium text-[var(--color-text-primary)] truncate">{value}</div>
    </div>
  )
}

function formatSummaryTime(value?: string) {
  if (!value) return '-'
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? value : date.toLocaleString('zh-CN')
}

function formatCloudBackupTime(value?: string) {
  if (!value) return '时间未知'
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? value : date.toLocaleString('zh-CN')
}

function formatBytes(bytes: number): string {
  if (!bytes) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB']
  let size = bytes
  let index = 0
  while (size >= 1024 && index < units.length - 1) {
    size /= 1024
    index += 1
  }
  return `${size.toFixed(1)} ${units[index]}`
}
