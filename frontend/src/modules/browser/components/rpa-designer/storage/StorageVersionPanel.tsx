import { useState } from 'react'
import { History, RefreshCw, RotateCw, Trash2 } from 'lucide-react'
import { Badge, Button, toast } from '../../../../../shared/components'
import { RpaSelect as Select } from '../ui/RpaSelect'
import { RpaDateTimePicker } from '../ui/RpaDateTimeControls'
import type { ProtoRpaDesignerStorageVersionItem, ProtoRpaDesignerStorageVersionPruneFilter } from '../../../../../shared/ipc/rpaDesigner'
import { clamp } from '../model/configValue'
import { formatDesignerDateTime, localDateTimeInputToISOString } from '../logs/runModel'
import { EmptyDashboardState } from '../ui/DesignerPrimitives'
import { formatStorageBytes, storageVersionBadgeVariant, storageVersionSourceText } from './storageModel'

const storageVersionSourceOptions = [
  { value: 'all', label: '全部来源' },
  { value: 'run', label: '运行' },
  { value: 'manual', label: '手动' },
  { value: 'import', label: '导入' },
  { value: 'restore', label: '回滚' },
]

export function StorageVersionPanel({
  versions,
  loading,
  busy,
  retention,
  onRefresh,
  onRestore,
  onPrune,
}: {
  versions: ProtoRpaDesignerStorageVersionItem[]
  loading: boolean
  busy: string
  retention: number
  onRefresh: () => void
  onRestore: (versionId: string) => void
  onPrune: (filter?: ProtoRpaDesignerStorageVersionPruneFilter) => void
}) {
  const retentionCount = clamp(retention, 1, 200)
  const [pruneSource, setPruneSource] = useState('all')
  const [pruneBefore, setPruneBefore] = useState('')

  function pruneByCondition() {
    const before = localDateTimeInputToISOString(pruneBefore)
    if (pruneSource === 'all' && !before) {
      toast.warning('请先选择来源或时间，再按条件清理；清空全部请点击清空版本。')
      return
    }
    onPrune({ source: pruneSource, before })
  }

  function clearAllVersions() {
    onPrune({ keep: 0 })
  }

  return (
    <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)]">
      <div className="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--color-border-muted)] px-4 py-3">
        <div>
          <div className="text-sm font-semibold text-[var(--color-text-primary)]">存储版本</div>
          <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">{versions.length} 条最近版本 / 设置保留最近 {retentionCount} 条；清空与按条件清理不受保留数量限制</div>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Select className="w-32" value={pruneSource} onChange={event => setPruneSource(event.target.value)} options={storageVersionSourceOptions} />
          <RpaDateTimePicker
            className="w-52"
            value={pruneBefore}
            onChange={event => setPruneBefore(event.target.value)}
            ariaLabel="清理早于此时间的存储版本"
          />
          <Button size="sm" variant="secondary" onClick={onRefresh} loading={loading}>
            {!loading ? <RefreshCw className="h-3.5 w-3.5" /> : null}
            刷新
          </Button>
          <Button size="sm" variant="secondary" onClick={pruneByCondition} loading={busy === 'advanced-prune'} disabled={versions.length === 0}>
            {busy !== 'advanced-prune' ? <Trash2 className="h-3.5 w-3.5" /> : null}
            按条件清理
          </Button>
          <Button size="sm" variant="danger" onClick={clearAllVersions} loading={busy === 'prune'} disabled={versions.length === 0} title="彻底删除当前工作流全部存储版本">
            {busy !== 'prune' ? <Trash2 className="h-3.5 w-3.5" /> : null}
            清空版本
          </Button>
        </div>
      </div>
      {versions.length === 0 ? (
        <div className="px-4 py-6">
          <EmptyDashboardState icon={<History className="h-5 w-5" />} title="暂无存储版本" description="保存或运行 workflow 后会自动生成版本。" />
        </div>
      ) : (
        <div className="divide-y divide-[var(--color-border-muted)]">
          {versions.slice(0, 8).map(version => (
            <div key={version.versionId} className="flex flex-wrap items-center gap-3 px-4 py-3">
              <div className="min-w-[180px] flex-1">
                <div className="flex items-center gap-2">
                  <Badge variant={storageVersionBadgeVariant(version.source)}>{storageVersionSourceText(version.source)}</Badge>
                  <span className="font-mono text-[11px] text-[var(--color-text-muted)]">{formatStorageBytes(version.storageSize)}</span>
                </div>
                <div className="mt-1 truncate font-mono text-xs text-[var(--color-text-secondary)]">{version.sourceId || version.versionId}</div>
              </div>
              <div className="min-w-[160px] text-xs text-[var(--color-text-muted)]">{formatDesignerDateTime(version.createdAt)}</div>
              <Button size="sm" variant="ghost" onClick={() => onRestore(version.versionId)} loading={busy === `restore:${version.versionId}`}>
                {busy !== `restore:${version.versionId}` ? <RotateCw className="h-3.5 w-3.5" /> : null}
                回滚
              </Button>
            </div>
          ))}
        </div>
      )}
    </div>
  )
}
