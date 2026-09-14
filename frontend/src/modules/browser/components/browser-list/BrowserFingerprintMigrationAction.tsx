import { useEffect, useRef, useState } from 'react'
import { Wand2 } from 'lucide-react'
import { Button, Modal, Select } from '../../../../shared/components'
import { ProtoIpcError } from '../../../../shared/ipc/transport'
import { confirmBrowserFingerprintMigration, fetchBrowserProfiles, preflightBrowserFingerprintMigration } from '../../api'
import { refreshBrowserSharedData, setBrowserSharedProfile } from '../../stores/browserSharedDataStore'
import type { BrowserProfile, FingerprintIntent } from '../../types'
import { getFingerprintMigrationUiState } from '../../utils/fingerprintMigrationUi'

type MigrationStatus = 'pending' | 'working' | 'success' | 'skipped' | 'blocked' | 'failed'
type GpuMode = NonNullable<FingerprintIntent['requestedGpuMode']>
type MigrationResult = {
  profileId: string
  profileName: string
  status: MigrationStatus
  message: string
}

const statusLabels: Record<MigrationStatus, string> = {
  pending: '待处理', working: '迁移中', success: '已迁移', skipped: '已跳过', blocked: '待选择', failed: '失败',
}

const gpuModeOptions = [
  { value: '', label: '请选择迁移后的 GPU 模式', disabled: true },
  { value: 'native', label: 'Native（使用宿主 GPU）' },
  { value: 'swiftshader', label: 'SwiftShader（软件 GPU）' },
  { value: 'warp', label: 'WARP（仅 Windows / WebGL）' },
]

function migrationErrorMessage(error: unknown): string {
  if (error instanceof ProtoIpcError && error.details.trim()) return `${error.message}：${error.details}`
  return error instanceof Error ? error.message : '旧指纹迁移失败，请重试'
}

export function BrowserFingerprintMigrationAction({ profiles }: { profiles: BrowserProfile[] }) {
  const legacyProfiles = profiles.filter(profile => getFingerprintMigrationUiState(profile.fingerprintIntent).showMigrationAction)
  const [open, setOpen] = useState(false)
  const [busy, setBusy] = useState(false)
  const [stopping, setStopping] = useState(false)
  const [results, setResults] = useState<MigrationResult[]>([])
  const [gpuModes, setGpuModes] = useState<Record<string, GpuMode | ''>>({})
  const [batchGpuMode, setBatchGpuMode] = useState<GpuMode | ''>('')
  const [refreshError, setRefreshError] = useState('')
  const inFlight = useRef(false)
  const stopRequested = useRef(false)
  const mounted = useRef(true)

  useEffect(() => {
    mounted.current = true
    return () => { mounted.current = false; stopRequested.current = true }
  }, [])

  const updateResult = (profileId: string, status: MigrationStatus, message: string) => {
    if (mounted.current) setResults(current => current.map(item => item.profileId === profileId ? { ...item, status, message } : item))
  }

  const migrate = async (targets: MigrationResult[], reset: boolean) => {
    if (inFlight.current || !targets.length) return
    inFlight.current = true
    stopRequested.current = false
    setBusy(true)
    setStopping(false)
    setOpen(true)
    setRefreshError('')
    const targetIds = new Set(targets.map(item => item.profileId))
    setResults(current => (reset ? targets : current).map(item => targetIds.has(item.profileId) ? { ...item, status: 'pending', message: '等待迁移' } : item))
    try {
      // Refresh once per batch; the backend checks the live state again while
      // holding the same operation lock used by instance launch.
      const latest = new Map((await fetchBrowserProfiles()).map(profile => [profile.profileId, profile]))
      for (const target of targets) {
        if (stopRequested.current) break
        const profile = latest.get(target.profileId)
        if (!profile) {
          updateResult(target.profileId, 'skipped', '实例已不存在')
          continue
        }
        if (!getFingerprintMigrationUiState(profile.fingerprintIntent).showMigrationAction) {
          setBrowserSharedProfile(profile)
          updateResult(target.profileId, 'skipped', '已使用新指纹，无需重复迁移')
          continue
        }
        if (profile.running) {
          updateResult(target.profileId, 'skipped', '实例正在运行，停止后可重试')
          continue
        }
        updateResult(target.profileId, 'working', '正在分析旧参数并迁移')
        try {
          const preflight = await preflightBrowserFingerprintMigration(target.profileId)
          if (stopRequested.current) {
            updateResult(target.profileId, 'pending', '已暂停，可继续迁移')
            break
          }
          const gpuMode = reset ? undefined : gpuModes[target.profileId]
          if (preflight.blocked && !gpuMode) {
            updateResult(target.profileId, 'blocked', '旧参数无法确定 GPU 模式，请选择后继续迁移')
            continue
          }
          const migrated = await confirmBrowserFingerprintMigration(target.profileId, preflight.blocked ? gpuMode || undefined : undefined)
          if (!migrated) throw new Error('后端未返回迁移后的实例配置')
          if (getFingerprintMigrationUiState(migrated.fingerprintIntent).showMigrationAction) throw new Error('实例仍为旧指纹，请重试')
          setBrowserSharedProfile(migrated)
          updateResult(target.profileId, 'success', `迁移完成，已保留 ${preflight.legacyArgsCount} 条旧参数快照`)
        } catch (error) {
          updateResult(target.profileId, 'failed', migrationErrorMessage(error))
        }
      }
    } catch (error) {
      if (mounted.current) setResults(current => current.map(item => targetIds.has(item.profileId) && item.status === 'pending'
        ? { ...item, status: 'failed', message: migrationErrorMessage(error) }
        : item))
    } finally {
      try { await refreshBrowserSharedData(['profiles'], { silent: true }) }
      catch (error) { if (mounted.current) setRefreshError(`刷新实例列表失败：${migrationErrorMessage(error)}`) }
      inFlight.current = false
      if (mounted.current) { setBusy(false); setStopping(false) }
    }
  }

  const retryTargets = results.filter(item => item.status === 'pending' || item.status === 'failed'
    || (item.status === 'skipped' && legacyProfiles.some(profile => profile.profileId === item.profileId))
    || (item.status === 'blocked' && gpuModes[item.profileId]))
  const completed = results.filter(item => item.status !== 'pending' && item.status !== 'working').length
  const count = (status: MigrationStatus) => results.filter(item => item.status === status).length

  return <>
    {legacyProfiles.length > 0 && <Button
      variant="secondary" size="sm" className="shrink-0 whitespace-nowrap"
      loading={busy}
      title={`迁移全部 ${legacyProfiles.length} 个旧指纹实例，不受列表筛选、分页或勾选影响；运行中的实例会跳过`}
      onClick={() => {
        setGpuModes({})
        setBatchGpuMode('')
        void migrate(legacyProfiles.map(profile => ({ profileId: profile.profileId, profileName: profile.profileName, status: 'pending', message: '等待迁移' })), true)
      }}
    ><Wand2 className="w-4 h-4" />一键迁移旧指纹（{legacyProfiles.length}）</Button>}
    <Modal
      open={open} onClose={() => { if (!busy) setOpen(false) }}
      title="旧指纹批量迁移" width="760px" closable={!busy} closeOnOverlayClick={!busy}
      footer={<>
        {busy ? <Button variant="secondary" disabled={stopping} onClick={() => { stopRequested.current = true; setStopping(true) }}>{stopping ? '正在停止…' : '停止后续迁移'}</Button>
          : <>
            <Button variant="secondary" onClick={() => setOpen(false)}>关闭</Button>
            {retryTargets.length > 0 && <Button onClick={() => void migrate(retryTargets, false)}>继续／重试待处理项（{retryTargets.length}）</Button>}
          </>}
      </>}
    >
      <div className="space-y-4 text-sm">
        <p className="text-[var(--color-text-muted)]">逐个迁移全部旧指纹配置，保留旧参数快照和实例数据。运行中的实例会跳过；需要选择 GPU 模式的实例可在下方处理。</p>
        <div role="status" className="space-y-2">
          <p>{busy ? '正在处理' : '本轮已结束'}：{completed} / {results.length} · 已迁移 {count('success')} · 待选择 {count('blocked')} · 已跳过 {count('skipped')} · 失败 {count('failed')}</p>
          <progress aria-label="旧指纹迁移进度" max={Math.max(results.length, 1)} value={completed} className="h-2 w-full accent-[var(--color-accent)]" />
        </div>
        {refreshError && <p role="alert" className="text-[var(--color-error)]">{refreshError}</p>}
        {count('blocked') > 1 && <div className="space-y-2 rounded-lg border border-[var(--color-border-default)] p-3">
          <p>统一设置待选择项的 GPU 模式，也可在下方逐项选择。</p>
          <div className="flex flex-wrap items-center gap-2">
            <Select aria-label="批量设置迁移后的 GPU 模式" value={batchGpuMode} disabled={busy} options={gpuModeOptions}
              className="min-w-0 flex-1" onChange={event => setBatchGpuMode(event.target.value as GpuMode | '')} />
            <Button size="sm" variant="secondary" disabled={busy || !batchGpuMode} onClick={() => setGpuModes(current => ({
              ...current, ...Object.fromEntries(results.filter(item => item.status === 'blocked').map(item => [item.profileId, batchGpuMode])),
            }))}>应用到待选择项</Button>
          </div>
        </div>}
        <div className="max-h-80 space-y-2 overflow-y-auto">
          {results.map(item => <div key={item.profileId} className="rounded-lg border border-[var(--color-border-default)] p-3 space-y-2">
            <div className="flex items-center justify-between gap-3">
              <span className="min-w-0 break-words font-medium">{item.profileName || item.profileId}</span>
              <span className={`shrink-0 text-xs ${item.status === 'failed' ? 'text-[var(--color-error)]' : 'text-[var(--color-text-muted)]'}`}>{statusLabels[item.status]}</span>
            </div>
            <p className="break-words text-xs text-[var(--color-text-muted)]">{item.message}</p>
            {item.status === 'blocked' && <Select
              aria-label={`${item.profileName}迁移后的 GPU 模式`} disabled={busy}
              value={gpuModes[item.profileId] || ''}
              onChange={event => setGpuModes(current => ({ ...current, [item.profileId]: event.target.value as GpuMode | '' }))}
              options={gpuModeOptions}
            />}
          </div>)}
        </div>
      </div>
    </Modal>
  </>
}
