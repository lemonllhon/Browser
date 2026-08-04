import { Button, Input, Modal, Table } from '../../../../shared/components'
import type { TableColumn } from '../../../../shared/components/Table'
import type { ProxyDisplayInfo } from '../../utils/proxyDisplay'
import type { BrowserProxy, BrowserProxyProbePolicy, ProxyIPHealthResult } from '../../types'
import { PREVIEW_HEALTH_FILTER_OPTIONS, PREVIEW_LATENCY_FILTER_OPTIONS } from '../../utils/proxyPreviewFilters'
import type { PreviewHealthFilter, PreviewLatencyFilter } from '../../utils/proxyPreviewFilters'
import { ProxyProbePolicyFields } from './ProxyProbePolicyFields'
import { ProxySelect } from '../BrowserThemeControls'

interface ProxyImportPreviewModalProps {
  open: boolean
  importMode: 'clash' | 'direct'
  dnsServers: string
  keyword: string
  latencyFilter: PreviewLatencyFilter
  healthFilter: PreviewHealthFilter
  countryFilter: string
  countryOptions: { value: string; label: string }[]
  previewList: ProxyDisplayInfo[]
  filteredPreviewList: ProxyDisplayInfo[]
  selectedCount: number
  removedCount: number
  testableCount: number
  testingAll: boolean
  checkingAllIPHealth: boolean
  importing: boolean
  columns: TableColumn<ProxyDisplayInfo>[]
  probePolicy: BrowserProxyProbePolicy
  probeCandidates: BrowserProxy[]
  ipHealthResults: Record<string, ProxyIPHealthResult>
  onClose: () => void
  onBackToImport: () => void
  onConfirmImport: () => void
  onKeywordChange: (value: string) => void
  onLatencyFilterChange: (value: PreviewLatencyFilter) => void
  onHealthFilterChange: (value: PreviewHealthFilter) => void
  onCountryFilterChange: (value: string) => void
  onTestAll: () => void
  onCheckIPHealth: () => void
  onSelectOnlyFiltered: () => void
  onSelectAll: () => void
  onClearSelection: () => void
  onProbePolicyChange: (policy: BrowserProxyProbePolicy) => void
}

export function ProxyImportPreviewModal({
  open,
  importMode,
  dnsServers,
  keyword,
  latencyFilter,
  healthFilter,
  countryFilter,
  countryOptions,
  previewList,
  filteredPreviewList,
  selectedCount,
  removedCount,
  testableCount,
  testingAll,
  checkingAllIPHealth,
  importing,
  columns,
  probePolicy,
  probeCandidates,
  ipHealthResults,
  onClose,
  onBackToImport,
  onConfirmImport,
  onKeywordChange,
  onLatencyFilterChange,
  onHealthFilterChange,
  onCountryFilterChange,
  onTestAll,
  onCheckIPHealth,
  onSelectOnlyFiltered,
  onSelectAll,
  onClearSelection,
  onProbePolicyChange,
}: ProxyImportPreviewModalProps) {
  return (
    <Modal
      open={open}
      onClose={onClose}
      title="确认导入以下代理"
      width="980px"
      footer={
        <>
          <Button variant="secondary" onClick={onBackToImport}>返回修改</Button>
          <Button onClick={onConfirmImport} loading={importing} disabled={selectedCount === 0}>
            导入选中{selectedCount > 0 ? ` (${selectedCount})` : ''}
          </Button>
        </>
      }
    >
      <div className="space-y-3">
        {importMode === 'clash' && dnsServers.trim() && (
          <p className="text-xs text-[var(--color-text-muted)] bg-[var(--color-bg-secondary)] px-3 py-2 rounded">已配置批量 DNS，将应用到以下所有代理</p>
        )}
        <ProxyProbePolicyFields
          label="批量检测路径"
          policy={probePolicy}
          candidates={probeCandidates}
          ipHealthResults={ipHealthResults}
          onChange={onProbePolicyChange}
        />
        <div className="grid grid-cols-1 lg:grid-cols-[minmax(260px,1fr)_170px_170px_170px] gap-2">
          <Input
            value={keyword}
            onChange={e => onKeywordChange(e.target.value)}
            placeholder="搜索名称、服务器、国家、地区、IP、运营商"
          />
          <ProxySelect
            value={latencyFilter}
            onChange={value => onLatencyFilterChange(value as PreviewLatencyFilter)}
            options={PREVIEW_LATENCY_FILTER_OPTIONS}
          />
          <ProxySelect
            value={healthFilter}
            onChange={value => onHealthFilterChange(value as PreviewHealthFilter)}
            options={PREVIEW_HEALTH_FILTER_OPTIONS}
          />
          <ProxySelect
            value={countryFilter}
            onChange={onCountryFilterChange}
            searchable
            searchPlaceholder="搜索国家或地区"
            options={countryOptions}
          />
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Button size="sm" variant="secondary" className="shrink-0" onClick={onTestAll} loading={testingAll} disabled={testableCount === 0}>检测延迟</Button>
          <Button size="sm" variant="secondary" className="shrink-0" onClick={onCheckIPHealth} loading={checkingAllIPHealth} disabled={testableCount === 0}>检测IP健康</Button>
          <Button size="sm" variant="ghost" className="shrink-0" onClick={onSelectOnlyFiltered} disabled={filteredPreviewList.length === 0}>只选择当前筛选</Button>
          <Button size="sm" variant="ghost" className="shrink-0" onClick={onSelectAll} disabled={previewList.length === 0}>全选</Button>
          <Button size="sm" variant="ghost" className="shrink-0" onClick={onClearSelection} disabled={selectedCount === 0}>清空选择</Button>
        </div>
        <p className="text-xs text-[var(--color-text-muted)]">
          共 {previewList.length} 条，当前显示 {filteredPreviewList.length} 条，已选择 {selectedCount} 条，已删除 {removedCount} 条。确认导入只会导入已选择的代理。
        </p>
        <Table columns={columns} data={filteredPreviewList} rowKey="proxyId" maxHeight="420px" emptyText="无代理数据" tableMinWidth="980px" />
      </div>
    </Modal>
  )
}
