import { useEffect, useMemo, useRef, useState } from 'react'
import { AlertTriangle, CheckCircle2, Clipboard, Cloud, Search, Share2, Upload } from 'lucide-react'
import { Button, Modal, Progress, toast } from '../../../shared/components'
import {
  createProfileTransferShare,
  importProfileBackup,
  onCloudProfileTransferProgress,
  onProfileBackupProgress,
  prepareProfileTransferShareRestore,
  resolveProfileTransferShare,
  type BrowserProfileBackupActionResult,
  type BrowserProfileBackupProgress,
  type CloudSyncProfileTransferShareCreateResult,
  type CloudSyncProfileTransferShareResolveResult,
} from '../api'
import type { BrowserProfile } from '../types'
import { resolveActionErrorMessage } from '../utils/actionErrors'
import { BrowserCheckbox } from './BrowserThemeControls'

interface Props {
  open: boolean
  initialShareText?: string
  onClose: () => void
  profiles: BrowserProfile[]
  selectedProfileIds: string[]
  canShare: boolean
  onRestored: () => void
}

type ProgressLog = {
  id: string
  text: string
  phase: string
  time: string
}

type OperationScope = 'share' | 'receive'

export function ProfileTransferShareModal({
  open,
  initialShareText,
  onClose,
  profiles,
  selectedProfileIds,
  canShare,
  onRestored,
}: Props) {
  const [tab, setTab] = useState<'share' | 'receive'>('share')
  const [selectedIds, setSelectedIds] = useState<Set<string>>(new Set())
  const [includeCookies, setIncludeCookies] = useState(true)
  const [includePlainCookies, setIncludePlainCookies] = useState(true)
  const [restoreCookies, setRestoreCookies] = useState(true)
  const [busy, setBusy] = useState(false)
  const [progress, setProgress] = useState<BrowserProfileBackupProgress | null>(null)
  const [logs, setLogs] = useState<ProgressLog[]>([])
  const [createdShare, setCreatedShare] = useState<CloudSyncProfileTransferShareCreateResult | null>(null)
  const [shareText, setShareText] = useState('')
  const [resolvedShare, setResolvedShare] = useState<CloudSyncProfileTransferShareResolveResult | null>(null)
  const [preview, setPreview] = useState<BrowserProfileBackupActionResult | null>(null)
  const [restoreProfileIds, setRestoreProfileIds] = useState<Set<string>>(new Set())
  const [restoreCompleted, setRestoreCompleted] = useState(false)
  const [receiveFeedback, setReceiveFeedback] = useState<{ tone: 'success' | 'error'; text: string } | null>(null)
  const [operationScope, setOperationScopeState] = useState<OperationScope>('share')
  const operationScopeRef = useRef<OperationScope>('share')
  const wasOpenRef = useRef(false)
  const lastInitialShareTextRef = useRef('')

  const stoppedProfiles = useMemo(() => profiles.filter(profile => !profile.running), [profiles])
  const runningCount = profiles.length - stoppedProfiles.length
  const selectedStoppedProfiles = useMemo(
    () => stoppedProfiles.filter(profile => selectedIds.has(profile.profileId)),
    [selectedIds, stoppedProfiles],
  )
  const restoreProfiles = preview?.profiles || []
  const canRestore = !!preview && !restoreCompleted && (restoreProfiles.length === 0 || restoreProfileIds.size > 0)
  const shareProgress = operationScope === 'share' ? progress : null
  const receiveProgress = operationScope === 'receive' ? progress : null
  const hasReceiveStatus = !!receiveFeedback || !!receiveProgress || !!resolvedShare || !!preview

  const setOperationScope = (scope: OperationScope) => {
    operationScopeRef.current = scope
    setOperationScopeState(scope)
  }

  useEffect(() => {
    if (!open) {
      wasOpenRef.current = false
      lastInitialShareTextRef.current = ''
      return
    }
    const incomingShareText = (initialShareText || '').trim()
    const justOpened = !wasOpenRef.current
    const incomingChanged = incomingShareText && incomingShareText !== lastInitialShareTextRef.current
    wasOpenRef.current = true
    if (!justOpened && !incomingChanged) return
    lastInitialShareTextRef.current = incomingShareText
    const nextTab = incomingShareText || !canShare ? 'receive' : 'share'
    const stoppedSet = new Set(stoppedProfiles.map(profile => profile.profileId))
    const initialSelected = selectedProfileIds.filter(profileId => stoppedSet.has(profileId))
    setTab(nextTab)
    setOperationScope(nextTab)
    if (justOpened) {
      setSelectedIds(new Set(initialSelected))
      setIncludeCookies(true)
      setIncludePlainCookies(true)
      setRestoreCookies(true)
      setBusy(false)
      setProgress(null)
      setLogs([])
      setCreatedShare(null)
    }
    if (incomingShareText) setShareText(incomingShareText)
    else if (justOpened) setShareText('')
    setResolvedShare(null)
    setPreview(null)
    setRestoreProfileIds(new Set())
    setRestoreCompleted(false)
    setReceiveFeedback(null)
  }, [canShare, initialShareText, open, selectedProfileIds, stoppedProfiles])

  useEffect(() => {
    if (open && !canShare && tab === 'share') {
      setTab('receive')
      setOperationScope('receive')
    }
  }, [canShare, open, tab])

  useEffect(() => {
    if (!open) return
    const applyProgress = (item: BrowserProfileBackupProgress) => {
      setOperationScopeState(operationScopeRef.current)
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
    const offCloud = onCloudProfileTransferProgress(applyProgress)
    const offProfile = onProfileBackupProgress(applyProgress)
    return () => {
      offCloud()
      offProfile()
    }
  }, [open])

  const toggleProfile = (profileId: string) => {
    setSelectedIds(prev => {
      const next = new Set(prev)
      if (next.has(profileId)) next.delete(profileId)
      else next.add(profileId)
      return next
    })
    setCreatedShare(null)
  }

  const toggleRestoreProfile = (profileId: string) => {
    setRestoreProfileIds(prev => {
      const next = new Set(prev)
      if (next.has(profileId)) next.delete(profileId)
      else next.add(profileId)
      return next
    })
  }

  const handleCreateShare = async () => {
    if (selectedIds.size === 0) {
      toast.warning('请选择已停止实例')
      return
    }
    setBusy(true)
    setOperationScope('share')
    setProgress({ phase: 'starting', progress: 0, message: '准备创建实例流转分享...' })
    setLogs([])
    setCreatedShare(null)
    try {
      const result = await createProfileTransferShare({
        profileIds: Array.from(selectedIds),
        includeCookies,
        includePlainCookiesWhenRunning: includePlainCookies,
        expiresInHours: 24,
      })
      setCreatedShare(result)
      setProgress({ phase: 'done', progress: 100, message: `流转分享已生成：${result.profileBackup?.profileCount || selectedIds.size} 个实例` })
    } catch (error: unknown) {
      toast.error(resolveActionErrorMessage(error, '创建实例流转分享失败'))
    } finally {
      setBusy(false)
    }
  }

  const handleResolveShare = async () => {
    if (!shareText.trim()) {
      toast.warning('请粘贴分享链接或授权码')
      return
    }
    setBusy(true)
    setOperationScope('receive')
    setProgress({ phase: 'starting', progress: 0, message: '正在解析流转分享...' })
    setLogs([])
    setResolvedShare(null)
    setPreview(null)
    setRestoreCompleted(false)
    setReceiveFeedback(null)
    try {
      const result = await resolveProfileTransferShare(shareText)
      setResolvedShare(result)
      setProgress({ phase: 'done', progress: 100, message: '流转分享解析通过' })
      setReceiveFeedback({ tone: 'success', text: '流转分享可接收。下载并校验后，一次性授权码会被消耗。' })
      toast.success('流转分享解析通过')
    } catch (error: unknown) {
      const message = resolveProfileTransferReceiveError(error, '流转分享解析失败')
      toast.error(message)
      setReceiveFeedback({ tone: 'error', text: message })
      setProgress({ phase: 'error', progress: 100, message })
    } finally {
      setBusy(false)
    }
  }

  const handleDownloadShare = async () => {
    if (!shareText.trim()) {
      toast.warning('请粘贴分享链接或授权码')
      return
    }
    setBusy(true)
    setOperationScope('receive')
    setProgress({ phase: 'starting', progress: 0, message: '准备接收实例流转分享...' })
    setLogs([])
    setPreview(null)
    setRestoreCompleted(false)
    setReceiveFeedback(null)
    try {
      const result = await prepareProfileTransferShareRestore(shareText)
      setPreview(result)
      setRestoreProfileIds(new Set((result.profiles || []).map(item => item.profileId).filter(Boolean)))
      setReceiveFeedback({ tone: 'success', text: '流转分享包已下载并校验通过。可以选择实例开始恢复。' })
      toast.success('流转分享已下载并校验通过')
    } catch (error: unknown) {
      const message = resolveProfileTransferReceiveError(error, '接收实例流转分享失败')
      toast.error(message)
      setReceiveFeedback({ tone: 'error', text: message })
      setProgress({ phase: 'error', progress: 100, message })
    } finally {
      setBusy(false)
    }
  }

  const handleRestore = async () => {
    const zipPath = preview?.zipPath || preview?.summary?.zipPath || ''
    if (!zipPath) {
      toast.warning('请先下载并校验分享包')
      return
    }
    setBusy(true)
    setOperationScope('receive')
    setProgress(null)
    setLogs([])
    try {
      const result = await importProfileBackup({
        zipPath,
        restoreCookies,
        profileIds: restoreProfiles.length > 0 ? Array.from(restoreProfileIds) : undefined,
      })
      setRestoreCompleted(true)
      toast.success(`实例恢复完成：成功 ${result.imported}${result.failed ? `，失败 ${result.failed}` : ''}`)
      onRestored()
    } catch (error: unknown) {
      toast.error(resolveActionErrorMessage(error, '实例恢复失败'))
    } finally {
      setBusy(false)
    }
  }

  const footerAction = tab === 'share' && canShare
    ? (
      <Button onClick={handleCreateShare} loading={busy} disabled={selectedIds.size === 0 || !!createdShare}>
        <Share2 className="w-4 h-4" />
        {createdShare ? '已生成' : '生成分享'}
      </Button>
    )
    : preview
      ? (
        <Button onClick={handleRestore} loading={busy} disabled={!canRestore}>
          <Upload className="w-4 h-4" />
          {restoreCompleted ? '已恢复' : '开始恢复'}
        </Button>
      )
      : resolvedShare
        ? (
          <Button onClick={handleDownloadShare} loading={busy}>
            <Cloud className="w-4 h-4" />
            下载并校验
          </Button>
        )
        : (
          <Button onClick={handleResolveShare} loading={busy}>
            <Search className="w-4 h-4" />
            解析分享
          </Button>
        )

  const progressStatus = progress?.phase === 'error'
    ? 'error'
    : progress?.phase === 'done'
      ? 'success'
      : 'normal'
  const implicitCloseLocked = busy || !!createdShare || !!resolvedShare || !!preview || !!receiveFeedback || restoreCompleted

  return (
    <Modal
      open={open}
      onClose={() => {
        if (!busy) onClose()
      }}
      title={canShare ? '实例流转' : '接收流转分享'}
      width="820px"
      closable={!implicitCloseLocked}
      footer={(
        <>
          <Button variant="secondary" onClick={onClose} disabled={busy}>关闭</Button>
          {footerAction}
        </>
      )}
    >
      <div className="space-y-4">
        <div className="inline-flex rounded-lg border border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] p-1 shadow-inner">
          {canShare && <SegmentButton active={tab === 'share'} label="分享实例" onClick={() => setTab('share')} />}
          <SegmentButton active={tab === 'receive'} label="接收恢复" onClick={() => setTab('receive')} />
        </div>

        {canShare && tab === 'share' && <div className="rounded-md border border-[var(--color-info)]/35 bg-[var(--color-info-muted)] px-3 py-2 text-xs leading-5 text-[var(--color-info)]">
          流转分享会上传未加密的实例备份包，并由 24 小时一次性授权码保护。请只发给可信接收方。
        </div>}

        {tab === 'share' && canShare ? (
          <div className="grid grid-cols-1 lg:grid-cols-[1.1fr_0.9fr] gap-4">
            <div className="rounded-md border border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] p-3 space-y-3">
              <div className="flex items-center justify-between gap-2">
                <div>
                  <div className="text-sm font-medium text-[var(--color-text-primary)]">已停止实例</div>
                  <div className="text-xs text-[var(--color-text-muted)] mt-0.5">
                    已选 {selectedIds.size} / 可分享 {stoppedProfiles.length}{runningCount > 0 ? `，${runningCount} 个运行中需先停止` : ''}
                  </div>
                </div>
                <div className="flex gap-2">
                  <Button type="button" size="sm" variant="ghost" onClick={() => {
                    setSelectedIds(new Set(stoppedProfiles.map(item => item.profileId)))
                    setCreatedShare(null)
                  }}>
                    全选
                  </Button>
                  <Button type="button" size="sm" variant="ghost" onClick={() => {
                    setSelectedIds(new Set())
                    setCreatedShare(null)
                  }}>
                    清空
                  </Button>
                </div>
              </div>
              <div className="max-h-72 overflow-y-auto space-y-1 pr-1">
                {stoppedProfiles.length === 0 ? (
                  <div className="py-10 text-center text-sm text-[var(--color-text-muted)]">没有已停止实例</div>
                ) : stoppedProfiles.map(profile => (
                  <BrowserCheckbox
                    key={profile.profileId}
                    className="w-full justify-start gap-2 rounded px-2 py-1.5 text-sm text-[var(--color-text-primary)] hover:bg-[var(--color-bg-muted)] [&>span:last-child]:flex [&>span:last-child]:min-w-0 [&>span:last-child]:flex-1 [&>span:last-child]:items-center [&>span:last-child]:gap-2"
                    checked={selectedIds.has(profile.profileId)}
                    onChange={() => toggleProfile(profile.profileId)}
                    ariaLabel={`选择分享实例 ${profile.profileName || profile.profileId}`}
                    label={(
                      <>
                        <span className="min-w-0 flex-1 truncate">{profile.profileName || profile.profileId}</span>
                        <span className="shrink-0 text-xs text-[var(--color-text-muted)]">{profile.profileId}</span>
                      </>
                    )}
                  />
                ))}
              </div>
            </div>

            <div className="space-y-3">
              <div className="rounded-md border border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] p-3 space-y-2">
                <div className="text-sm font-medium text-[var(--color-text-primary)]">分享范围</div>
                <CheckboxRow
                  checked={includeCookies}
                  onChange={checked => {
                    setIncludeCookies(checked)
                    setIncludePlainCookies(checked)
                  }}
                  label="包含非无痕持久 Cookie"
                />
                <CheckboxRow
                  checked={includePlainCookies}
                  onChange={setIncludePlainCookies}
                  label="额外生成跨平台 Cookie 快照"
                  disabled={!includeCookies}
                />
              </div>

              <div className="rounded-md border border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] p-3 space-y-2">
                <div className="text-sm font-medium text-[var(--color-text-primary)]">本次分享</div>
                <div className="space-y-1 text-xs text-[var(--color-text-muted)]">
                  {selectedStoppedProfiles.length === 0 ? (
                    <div>尚未选择实例</div>
                  ) : selectedStoppedProfiles.slice(0, 6).map(profile => (
                    <div key={profile.profileId} className="truncate">{profile.profileName || profile.profileId}</div>
                  ))}
                  {selectedStoppedProfiles.length > 6 && <div>还有 {selectedStoppedProfiles.length - 6} 个实例</div>}
                </div>
              </div>

              {((busy && operationScope === 'share') || shareProgress || createdShare) && (
                <div className={`rounded-md border p-3 space-y-3 ${
                  createdShare
                    ? 'border-[var(--color-success)]/35 bg-[var(--color-success-muted)] text-[var(--color-success)]'
                    : 'border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] text-[var(--color-text-primary)]'
                }`}>
                  <div className="flex items-center justify-between gap-3">
                    <div className="flex min-w-0 items-center gap-2 text-sm font-medium">
                      {createdShare ? <CheckCircle2 className="h-4 w-4 shrink-0" /> : <Cloud className="h-4 w-4 shrink-0" />}
                      <span className="truncate">{createdShare ? '分享已生成' : '生成进度'}</span>
                    </div>
                    <span className="shrink-0 text-xs opacity-75">{Math.round(shareProgress?.progress || (createdShare ? 100 : 0))}%</span>
                  </div>
                  <Progress percent={shareProgress?.progress || (createdShare ? 100 : 0)} status={progressStatus} />
                  <div className="text-xs leading-5 opacity-80">
                    {createdShare
                      ? `有效期至 ${formatDate(createdShare.expiresAt)}`
                      : shareProgress?.message || '正在准备生成实例流转分享...'}
                  </div>
                  {createdShare && (
                    <>
                      <div>
                        <div className="mb-1 text-xs font-medium">短授权码</div>
                        <div className="flex items-center gap-2">
                          <code className="min-w-0 flex-1 rounded border border-[var(--color-success)]/35 bg-[var(--color-bg-surface)] px-2 py-1 text-sm font-semibold text-[var(--color-success)]">{createdShare.code}</code>
                          <Button type="button" size="sm" variant="secondary" onClick={() => copyText(createdShare.code, '授权码')}>
                            <Clipboard className="w-4 h-4" />
                          </Button>
                        </div>
                      </div>
                      <div>
                        <div className="mb-1 text-xs font-medium">分享链接</div>
                        <textarea
                          readOnly
                          value={createdShare.shareUrl || createdShare.directUrl}
                          className="h-16 w-full resize-none rounded-md border border-[var(--color-success)]/35 bg-[var(--color-bg-surface)] px-2 py-1 text-xs text-[var(--color-success)] outline-none"
                        />
                        <div className="mt-2 flex justify-end">
                          <Button type="button" size="sm" variant="secondary" onClick={() => copyText(createdShare.shareUrl || createdShare.directUrl, '分享链接')}>
                            <Clipboard className="w-4 h-4" />
                            复制
                          </Button>
                        </div>
                      </div>
                    </>
                  )}
                  {!createdShare && logs.length > 0 && (
                    <div className="max-h-20 overflow-y-auto space-y-1 text-xs text-[var(--color-text-muted)]">
                      {logs.slice(-4).map(log => (
                        <div key={log.id} className="flex gap-2">
                          <span className="shrink-0 tabular-nums">{log.time}</span>
                          <span className="min-w-0 truncate">{log.text}</span>
                        </div>
                      ))}
                    </div>
                  )}
                </div>
              )}
            </div>
          </div>
        ) : (
          <div className="space-y-4">
            <div>
              <div className="text-sm font-medium text-[var(--color-text-primary)] mb-2">分享链接或授权码</div>
              <textarea
                value={shareText}
                onChange={event => {
                  setShareText(event.target.value)
                  setResolvedShare(null)
                  setPreview(null)
                  setRestoreCompleted(false)
                  setReceiveFeedback(null)
                }}
                placeholder="粘贴 trace-browser://profile-transfer?... 分享链接、/v1/sync/shares/... 地址或短授权码"
                className="h-24 w-full resize-none rounded-md border border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] px-3 py-2 text-sm text-[var(--color-text-primary)] outline-none focus:border-[var(--color-accent)]"
              />
            </div>

            {hasReceiveStatus && (
              <div className={`rounded-md border p-3 space-y-3 ${
                receiveFeedback?.tone === 'error'
                    ? 'border-[var(--color-error)]/35 bg-[var(--color-error-muted)] text-[var(--color-error)]'
                  : preview
                    ? 'border-[var(--color-success)]/35 bg-[var(--color-success-muted)] text-[var(--color-success)]'
                    : 'border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] text-[var(--color-text-primary)]'
              }`}>
                <div className="flex items-center justify-between gap-3">
                  <div className="flex min-w-0 items-center gap-2 text-sm font-medium">
                    {receiveFeedback?.tone === 'error'
                      ? <AlertTriangle className="h-4 w-4 shrink-0" />
                      : preview
                        ? <CheckCircle2 className="h-4 w-4 shrink-0" />
                        : <Cloud className="h-4 w-4 shrink-0" />}
                    <span className="truncate">{preview ? '下载校验完成' : resolvedShare ? '流转分享可接收' : '接收进度'}</span>
                  </div>
                  {receiveProgress && <span className="shrink-0 text-xs opacity-75">{Math.round(receiveProgress.progress || 0)}%</span>}
                </div>

                {receiveProgress && (
                  <Progress percent={receiveProgress.progress || 0} status={progressStatus} />
                )}

                {(receiveFeedback || receiveProgress) && (
                  <div className="text-xs leading-5 opacity-85">
                    {receiveFeedback?.text || receiveProgress?.message || '正在处理流转分享...'}
                  </div>
                )}

                {logs.length > 0 && receiveProgress && receiveProgress.phase !== 'done' && (
                  <div className="max-h-20 overflow-y-auto space-y-1 text-xs text-[var(--color-text-muted)]">
                    {logs.slice(-4).map(log => (
                      <div key={log.id} className="flex gap-2">
                        <span className="shrink-0 tabular-nums">{log.time}</span>
                        <span className="min-w-0 truncate">{log.text}</span>
                      </div>
                    ))}
                  </div>
                )}

                {resolvedShare && (
                  <div className="grid grid-cols-1 gap-3 border-t border-current/10 pt-3 text-sm sm:grid-cols-2">
                    <InfoItem label="备份名称" value={resolvedShare.backup.name || resolvedShare.backup.id} />
                    <InfoItem label="分享状态" value={formatShareStatus(resolvedShare.share)} />
                    <InfoItem label="同步服务" value={resolvedShare.serverURL} />
                    <InfoItem label="文件大小" value={formatFileSize(resolvedShare.backup.sizeBytes)} />
                    <InfoItem label="过期时间" value={formatDate(resolvedShare.share.expiresAt)} />
                  </div>
                )}

                {preview && (
                  <div className="space-y-3 border-t border-current/10 pt-3">
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <div>
                        <div className="text-sm font-medium">待恢复实例</div>
                        <div className="mt-0.5 text-xs opacity-75">
                          已选 {restoreProfileIds.size} / {restoreProfiles.length || preview.profileCount}，Cookie 实例 {preview.cookieProfileCount}
                        </div>
                      </div>
                      <CheckboxRow checked={restoreCookies} onChange={setRestoreCookies} label="恢复 Cookie 数据" />
                    </div>
                    {restoreProfiles.length > 0 && (
                      <div className="max-h-48 overflow-y-auto space-y-1 pr-1">
                        {restoreProfiles.map(profile => (
                          <BrowserCheckbox
                            key={profile.profileId}
                            className="w-full justify-start gap-2 rounded px-2 py-1.5 text-sm hover:bg-[var(--color-bg-muted)] [&>span:last-child]:flex [&>span:last-child]:min-w-0 [&>span:last-child]:flex-1 [&>span:last-child]:items-center [&>span:last-child]:gap-2"
                            checked={restoreProfileIds.has(profile.profileId)}
                            onChange={() => toggleRestoreProfile(profile.profileId)}
                            ariaLabel={`选择恢复实例 ${profile.profileName || profile.profileId}`}
                            label={(
                              <>
                                <span className="min-w-0 flex-1 truncate">{profile.profileName || profile.profileId}</span>
                                <span className="shrink-0 text-xs opacity-75">{profile.hasCookies ? '含 Cookie' : '无 Cookie'}</span>
                              </>
                            )}
                          />
                        ))}
                      </div>
                    )}
                  </div>
                )}
              </div>
            )}
          </div>
        )}
      </div>
    </Modal>
  )
}

function SegmentButton({ active, label, onClick }: { active: boolean; label: string; onClick: () => void }) {
  return (
    <button
      type="button"
      aria-pressed={active}
      className={`h-8 px-4 rounded-md text-sm font-medium transition-all duration-200 ${active ? 'bg-[var(--color-accent)] text-[var(--color-accent-foreground)] shadow-md ring-1 ring-[var(--color-accent)]/40' : 'text-[var(--color-text-secondary)] hover:bg-[var(--color-bg-muted)] hover:text-[var(--color-text-primary)]'}`}
      onClick={onClick}
    >
      {label}
    </button>
  )
}

function CheckboxRow({ checked, onChange, label, disabled = false }: { checked: boolean; onChange: (checked: boolean) => void; label: string; disabled?: boolean }) {
  return <BrowserCheckbox checked={checked} onChange={onChange} disabled={disabled} ariaLabel={label} className="justify-start gap-2 text-sm text-[var(--color-text-primary)]" label={label} />
}

function InfoItem({ label, value }: { label: string; value: string }) {
  return (
    <div className="min-w-0">
      <div className="text-xs text-[var(--color-text-muted)]">{label}</div>
      <div className="mt-1 truncate text-[var(--color-text-primary)]" title={value}>{value || '-'}</div>
    </div>
  )
}

async function copyText(value: string, label: string) {
  const text = String(value || '')
  if (!text) return
  try {
    await navigator.clipboard.writeText(text)
    toast.success(`${label}已复制`)
  } catch {
    toast.error('复制失败')
  }
}

function formatDate(value: string): string {
  if (!value) return '-'
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return value
  return date.toLocaleString('zh-CN', {
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  })
}

function formatFileSize(bytes: number): string {
  if (!bytes) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  let value = Number(bytes)
  let index = 0
  while (value >= 1024 && index < units.length - 1) {
    value /= 1024
    index++
  }
  return `${value.toFixed(index === 0 ? 0 : 1)} ${units[index]}`
}

function formatShareStatus(share: CloudSyncProfileTransferShareResolveResult['share']): string {
  const status = String(share.effectiveStatus || share.status || '').trim().toLowerCase()
  if (!status || ['active', 'ready', 'valid', 'available', 'unused', 'pending'].includes(status)) return '可接收'
  if (status.includes('expire')) return '已失效'
  if (status.includes('used') || status.includes('consume') || status.includes('limit') || status.includes('exhaust')) return '次数已消耗完'
  if (status.includes('revoke') || status.includes('cancel') || status.includes('disable')) return '已撤销'
  if (status.includes('delete') || status.includes('remove')) return '已删除'
  return status
}

function resolveProfileTransferReceiveError(error: unknown, fallback: string): string {
  const message = resolveActionErrorMessage(error, fallback)
  const details = error && typeof error === 'object' && 'details' in error
    ? String((error as { details?: unknown }).details || '').trim()
    : ''
  const combined = details && !message.includes(details) ? `${message}：${details}` : message
  const normalized = combined.toLowerCase()
  if (normalized.includes('expired') || normalized.includes('expire') || combined.includes('已失效') || combined.includes('过期')) {
    return combined.includes('已失效') ? combined : `${fallback}：流转分享已失效或已过期，请让分享方重新生成分享`
  }
  if (
    normalized.includes('already used') ||
    normalized.includes('used') ||
    normalized.includes('consumed') ||
    normalized.includes('download limit') ||
    normalized.includes('limit exceeded') ||
    normalized.includes('exhausted') ||
    combined.includes('次数') ||
    combined.includes('已使用') ||
    combined.includes('消耗')
  ) {
    return combined.includes('次数已消耗完') ? combined : `${fallback}：流转分享次数已消耗完，请让分享方重新生成分享`
  }
  if (normalized.includes('revoked') || normalized.includes('recalled') || normalized.includes('cancel') || combined.includes('撤销')) {
    return combined.includes('撤销') ? combined : `${fallback}：流转分享已被撤销，请让分享方重新生成分享`
  }
  if (normalized.includes('not found') || normalized.includes('404') || combined.includes('不存在')) {
    return combined.includes('不存在') ? combined : `${fallback}：流转分享不存在或授权码不正确`
  }
  return combined
}
