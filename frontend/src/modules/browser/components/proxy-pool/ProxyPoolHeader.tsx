import { Button } from '../../../../shared/components'
import { ProxyColumnVisibilityMenu } from './ProxyColumnVisibilityMenu'

interface ProxyPoolHeaderProps {
  refreshingAllSources: boolean
  hasURLImportSources: boolean
  batchProbing: boolean
  filteredCount: number
  cleanupCount: number
  visibleColumnKeys: string[]
  onRefreshAllSources: () => void
  onBatchProbe: () => void
  onDeleteTimeout: () => void
  onToggleColumn: (key: string) => void
}

export function ProxyPoolHeader({
  refreshingAllSources,
  hasURLImportSources,
  batchProbing,
  filteredCount,
  cleanupCount,
  visibleColumnKeys,
  onRefreshAllSources,
  onBatchProbe,
  onDeleteTimeout,
  onToggleColumn,
}: ProxyPoolHeaderProps) {
  return (
    <div className="flex flex-wrap items-center justify-between gap-3">
      <div>
        <h1 className="text-xl font-semibold text-[var(--color-text-primary)]">代理资源中心</h1>
        <p className="text-sm text-[var(--color-text-muted)] mt-1">统一管理订阅、YAML 节点与 HTTP / HTTPS / SOCKS5 批量导入</p>
      </div>
      <div className="flex flex-wrap justify-end gap-2">
        <Button
          size="sm"
          variant="secondary"
          className="shrink-0"
          onClick={onRefreshAllSources}
          loading={refreshingAllSources}
          disabled={!hasURLImportSources}
        >
          刷新订阅
        </Button>
        <Button size="sm" variant="secondary" className="shrink-0" onClick={onBatchProbe} loading={batchProbing} disabled={filteredCount === 0}>批量测延迟/健康</Button>
        <Button
          size="sm"
          variant="danger"
          className="shrink-0"
          onClick={onDeleteTimeout}
           disabled={cleanupCount === 0}
           title="删除除直连和应用代理之外，最近测延迟超时或 IP 健康检查失败的节点"
         >
          删除超时/失败节点{cleanupCount > 0 ? ` (${cleanupCount})` : ''}
        </Button>
        <ProxyColumnVisibilityMenu visibleColumnKeys={visibleColumnKeys} onToggleColumn={onToggleColumn} />
      </div>
    </div>
  )
}
