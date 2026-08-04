import type { ReactNode } from 'react'
import { Button, Card, Input, Select, Switch, Table } from '../../../../shared/components'
import type { SortOrder, TableColumn } from '../../../../shared/components/Table'
import type { URLImportSourceMeta } from '../../utils/proxySourceMeta'
import type { ProxyDisplayInfo } from '../../utils/proxyDisplay'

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
    headerAlign: column.headerAlign || 'center',
  }))
  const centeredProxyColumns = proxyColumns.map(column => ({
    ...column,
    headerAlign: column.headerAlign || 'center',
  }))

  return (
    <Card>
      <div className="flex items-center gap-2 mb-4">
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
          tableMinWidth="1280px"
        />
      )}
      {resourceView === 'proxies' && (
        <>
          <div className="flex flex-wrap items-center gap-3 mb-4">
            <Input
              value={filterKeyword}
              onChange={e => onFilterKeywordChange(e.target.value)}
              placeholder="搜索名称或服务器..."
              className="w-[220px]"
            />
            <Select
              value={filterProtocol}
              onChange={e => onFilterProtocolChange(e.target.value)}
              className="w-36 bg-[var(--color-bg-secondary)]"
              options={protocolOptions.map(p => ({
                value: p,
                label: p === 'all' ? '全部协议' : p.toUpperCase(),
              }))}
            />
            <Select
              value={filterGroup}
              onChange={e => onFilterGroupChange(e.target.value)}
              className="w-40 bg-[var(--color-bg-secondary)]"
              options={[
                { value: 'all', label: '全部分组' },
                ...groups.map(g => ({ value: g, label: g })),
              ]}
            />
            <Select
              value={filterProbeMode}
              onChange={e => onFilterProbeModeChange(e.target.value)}
              className="w-40 bg-[var(--color-bg-secondary)]"
              options={[
                { value: 'all', label: '全部检测方式' },
                { value: 'direct', label: '直接检测' },
                { value: 'chain', label: '链式检测' },
                { value: 'auto', label: '自动前置' },
                { value: 'front_unavailable', label: '等待前置' },
                { value: 'config_error', label: '配置错误' },
              ]}
            />
            {(filterProtocol !== 'all' || filterKeyword || filterGroup !== 'all' || filterProbeMode !== 'all') && (
              <Button size="sm" variant="ghost" onClick={onClearFilters}>清除筛选</Button>
            )}
            <div className="flex shrink-0 items-center gap-2 rounded-md border border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] px-2 py-1.5">
              <span className="text-xs text-[var(--color-text-muted)]">全局自动刷新</span>
              <Switch
                checked={globalAutoRefreshEnabled}
                onChange={onGlobalAutoRefreshChange}
              />
              <Input
                type="number"
                min={10}
                max={60}
                value={globalRefreshIntervalM}
                onChange={e => onGlobalRefreshIntervalChange(e.target.value)}
                onBlur={onGlobalRefreshIntervalBlur}
                className="w-24"
                disabled={!globalAutoRefreshEnabled}
              />
              <span className="text-xs text-[var(--color-text-muted)]">分钟</span>
              <span className="ml-1 text-xs text-[var(--color-text-muted)]">自动删除确认失效</span>
              <Switch checked={globalAutoDeleteEnabled} onChange={onGlobalAutoDeleteChange} />
            </div>
            <div className="flex-1" />
            {proxies.length > 0 && (
              <label className="flex items-center gap-1.5 text-sm text-[var(--color-text-muted)] cursor-pointer select-none">
                <input
                  type="checkbox"
                  checked={allFilteredSelected}
                  ref={el => { if (el) el.indeterminate = someFilteredSelected && !allFilteredSelected }}
                  onChange={onToggleAll}
                  className="w-4 h-4 rounded border-[var(--color-border)] accent-[var(--color-primary)] cursor-pointer"
                />
                全选
              </label>
            )}
            {selectedCount > 0 && (
              <div className="flex items-center gap-2">
                <Button size="sm" variant="secondary" onClick={onBatchSetProbePolicy}>
                  设置检测路径 ({selectedCount})
                </Button>
                <Button size="sm" variant="danger" onClick={onBatchDelete}>
                  删除所选 ({selectedCount})
                </Button>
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
          />
        </>
      )}
      {resourceView === 'routes' && routePanel}
    </Card>
  )
}
