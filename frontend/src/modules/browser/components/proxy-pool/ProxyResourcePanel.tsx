import type {ReactNode} from 'react'
import {Button, Card, Input, Switch, Table} from '../../../../shared/components'
import type {SortOrder, TableColumn} from '../../../../shared/components/Table'
import type {URLImportSourceMeta} from '../../utils/proxySourceMeta'
import type {ProxyDisplayInfo} from '../../utils/proxyDisplay'
import {ProxyCheckbox, ProxySelect} from '../BrowserThemeControls'
import {PROXY_POOL_TABLE_VIEWPORT_CLASS} from './proxyPoolLayout'

export type ProxyResourceView = 'proxies' | 'sources' | 'routes'

interface ProxyResourcePanelProps {
  resourceView: ProxyResourceView
  sourceCount: number
  routePanel: ReactNode
  sourceColumns: TableColumn<URLImportSourceMeta>[]
  sourceMetas: URLImportSourceMeta[]
  proxyColumns: TableColumn<ProxyDisplayInfo>[]
  proxies: ProxyDisplayInfo[]
  loading: boolean
  filterKeyword: string
  filterProtocol: string
  filterGroup: string
  filterProbeMode: string
  protocolOptions: string[]
  groups: string[]
  globalAutoRefreshEnabled: boolean
  globalRefreshIntervalM: string
  globalAutoDeleteEnabled: boolean
  allFilteredSelected: boolean
  someFilteredSelected: boolean
  selectedCount: number
  sortColumn: string
  sortOrder: SortOrder
  onResourceViewChange: (view: ProxyResourceView) => void
  onOpenImportCenter: () => void
  onFilterKeywordChange: (value: string) => void
  onFilterProtocolChange: (value: string) => void
  onFilterGroupChange: (value: string) => void
  onFilterProbeModeChange: (value: string) => void
  onClearFilters: () => void
  onGlobalAutoRefreshChange: (checked: boolean) => void
  onGlobalRefreshIntervalChange: (value: string) => void
  onGlobalRefreshIntervalBlur: () => void
  onGlobalAutoDeleteChange: (checked: boolean) => void
  onToggleAll: () => void
  onBatchSetProbePolicy: () => void
  onBatchDelete: () => void
  onSort: (input: { column: string; order: SortOrder }) => void
}

export function ProxyResourcePanel({
  resourceView,
  sourceCount,
  routePanel,
  sourceColumns,
  sourceMetas,
  proxyColumns,
  proxies,
  loading,
  filterKeyword,
  filterProtocol,
  filterGroup,
  filterProbeMode,
  protocolOptions,
  groups,
  globalAutoRefreshEnabled,
  globalRefreshIntervalM,
  globalAutoDeleteEnabled,
  allFilteredSelected,
  someFilteredSelected,
  selectedCount,
  sortColumn,
  sortOrder,
  onResourceViewChange,
  onOpenImportCenter,
  onFilterKeywordChange,
  onFilterProtocolChange,
  onFilterGroupChange,
  onFilterProbeModeChange,
  onClearFilters,
  onGlobalAutoRefreshChange,
  onGlobalRefreshIntervalChange,
  onGlobalRefreshIntervalBlur,
  onGlobalAutoDeleteChange,
  onToggleAll,
  onBatchSetProbePolicy,
  onBatchDelete,
  onSort,
}: ProxyResourcePanelProps) {
  const centeredSourceColumns = sourceColumns.map(column => ({
    ...column,
    align: column.align || 'center',
    headerAlign: column.headerAlign || 'center',
  }))
  const centeredProxyColumns = proxyColumns.map(column => ({
    ...column,
    align: column.align || 'center',
    headerAlign: column.headerAlign || 'center',
  }))

  return (
    <Card overflow="visible" className="min-h-0 flex-1" contentClassName="flex h-full min-h-0 flex-col">
      <div className="mb-4 flex shrink-0 items-center gap-2">
        <Button
          size="sm"
          variant={resourceView === 'proxies' ? undefined : 'secondary'}
          onClick={() => onResourceViewChange('proxies')}
        >
          代理节点
        </Button>
        <Button
          size="sm"
          variant={resourceView === 'routes' ? undefined : 'secondary'}
          onClick={() => onResourceViewChange('routes')}
        >
          代理路由
        </Button>
        <Button
          size="sm"
          variant={resourceView === 'sources' ? undefined : 'secondary'}
          onClick={() => onResourceViewChange('sources')}
        >
          订阅管理{sourceCount > 0 ? ` (${sourceCount})` : ''}
        </Button>
        <Button
          size="sm"
          variant="ghost"
          onClick={onOpenImportCenter}
        >
          添加资源
        </Button>
      </div>
      {resourceView === 'sources' && (
        <Table
          columns={centeredSourceColumns}
          data={sourceMetas}
          rowKey="sourceId"
          loading={loading}
          emptyText="暂无订阅来源，点击「添加资源」添加 Clash 订阅 URL"
          tableLayout="fixed"
          autoMinWidth
          maxHeight="none"
          className={PROXY_POOL_TABLE_VIEWPORT_CLASS}
        />
      )}
      {resourceView === 'proxies' && (
        <div className="flex min-h-0 flex-1 flex-col">
          <div className="mb-4 shrink-0 space-y-2">
            <div className="overflow-x-auto pb-1">
              <div className="flex min-w-max items-center gap-3">
                <Input
                  value={filterKeyword}
                  onChange={e => onFilterKeywordChange(e.target.value)}
                  placeholder="搜索名称或服务器..."
                  className="w-52 shrink-0"
                />
                <ProxySelect
                  value={filterProtocol}
                  onChange={onFilterProtocolChange}
                  surface="muted"
                  className="w-32 shrink-0"
                  options={protocolOptions.map(p => ({
                    value: p,
                    label: p === 'all' ? '全部协议' : p.toUpperCase(),
                  }))}
                />
                <ProxySelect
                  value={filterGroup}
                  onChange={onFilterGroupChange}
                  searchable
                  surface="muted"
                  searchPlaceholder="搜索分组"
                  className="w-36 shrink-0"
                  options={[
                    { value: 'all', label: '全部分组' },
                    ...groups.map(g => ({ value: g, label: g })),
                  ]}
                />
                <ProxySelect
                  value={filterProbeMode}
                  onChange={onFilterProbeModeChange}
                  surface="muted"
                  className="w-36 shrink-0"
                  options={[
                    { value: 'all', label: '检测方式' },
                    { value: 'direct', label: '直接检测' },
                    { value: 'chain', label: '链式检测' },
                    { value: 'auto', label: '自动前置' },
                    { value: 'front_unavailable', label: '等待前置' },
                    { value: 'config_error', label: '配置错误' },
                  ]}
                />
                {(filterProtocol !== 'all' || filterKeyword || filterGroup !== 'all' || filterProbeMode !== 'all') && (
                  <Button size="sm" variant="ghost" className="shrink-0" onClick={onClearFilters}>清除筛选</Button>
                )}
                <div className="flex h-9 shrink-0 items-center gap-2 rounded-lg border border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] px-2.5 shadow-[var(--shadow-sm)]">
                  <span className="text-xs text-[var(--color-text-muted)]">自动刷新</span>
                  <Switch
                    checked={globalAutoRefreshEnabled}
                    onChange={onGlobalAutoRefreshChange}
                  />
                  <Input
                    type="text"
                    inputMode="numeric"
                    pattern="[0-9]*"
                    value={globalRefreshIntervalM}
                    onChange={e => onGlobalRefreshIntervalChange(e.target.value)}
                    onBlur={onGlobalRefreshIntervalBlur}
                    className="h-7 w-16 bg-[var(--color-bg-surface)] text-center"
                    disabled={!globalAutoRefreshEnabled}
                    aria-label="全局自动刷新间隔分钟"
                  />
                  <span className="text-xs text-[var(--color-text-muted)]">分钟</span>
                  <span className="ml-1 text-xs text-[var(--color-text-muted)]">自动删除</span>
                  <Switch checked={globalAutoDeleteEnabled} onChange={onGlobalAutoDeleteChange} />
                </div>
              </div>
            </div>
            {(proxies.length > 0 || selectedCount > 0) && (
              <div className="flex h-8 min-w-0 flex-nowrap items-center justify-end gap-2 overflow-x-auto overflow-y-hidden">
                {proxies.length > 0 && (
                  <ProxyCheckbox
                    checked={allFilteredSelected}
                    indeterminate={someFilteredSelected && !allFilteredSelected}
                    onChange={onToggleAll}
                    ariaLabel="选择当前筛选的全部代理节点"
                    label="全选"
                    className="gap-1.5 select-none text-sm text-[var(--color-text-muted)]"
                  />
                )}
                {selectedCount > 0 && (
                  <>
                    <Button size="sm" variant="secondary" className="shrink-0" onClick={onBatchSetProbePolicy}>
                      设置检测路径 ({selectedCount})
                    </Button>
                    <Button size="sm" variant="danger" className="shrink-0" onClick={onBatchDelete}>
                      删除所选 ({selectedCount})
                    </Button>
                  </>
                )}
              </div>
            )}
          </div>
          <Table
            columns={centeredProxyColumns}
            data={proxies}
            rowKey="proxyId"
            loading={loading}
            emptyText="暂无代理配置，点击上方按钮添加或导入"
            sortColumn={sortColumn}
            sortOrder={sortOrder}
            onSort={onSort}
            tableLayout="fixed"
            autoMinWidth
            maxHeight="none"
            className={PROXY_POOL_TABLE_VIEWPORT_CLASS}
          />
        </div>
      )}
      {resourceView === 'routes' && (
        <div className="flex min-h-0 min-w-0 flex-1 flex-col">
          {routePanel}
        </div>
      )}
    </Card>
  )
}
