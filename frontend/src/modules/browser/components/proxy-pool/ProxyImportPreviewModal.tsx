import { CheckCircle2 } from 'lucide-react'
import { Button, FormItem, Input, Modal, Table } from '../../../../shared/components'
import type { TableColumn } from '../../../../shared/components/Table'
import type { ProxyDisplayInfo } from '../../utils/proxyDisplay'
import type { BrowserProxy, BrowserProxyProbePolicy, ProxyIPHealthResult } from '../../types'
import { PREVIEW_HEALTH_FILTER_OPTIONS, PREVIEW_LATENCY_FILTER_OPTIONS } from '../../utils/proxyPreviewFilters'
import type { PreviewHealthFilter, PreviewLatencyFilter } from '../../utils/proxyPreviewFilters'
import { ProxyProbePolicyFields } from './ProxyProbePolicyFields'
import { ProxyEditableSelect, ProxySelect } from '../BrowserThemeControls'

export type ProxyImportWorkspaceStep = 'select' | 'classify'

export interface ProxyImportSavedBatch {
  sourceId: string
  sourceDisplayName: string
  count: number
  groupName: string
  namePrefix: string
  filterLabel: string
}

interface ProxyImportPreviewModalProps {
  open: boolean
  step: ProxyImportWorkspaceStep
  importMode: 'clash' | 'direct'
  sourceLabel: string
  sourceName: string
  groupName: string
  namePrefix: string
  groups: string[]
  dnsServers: string
  keyword: string
  latencyFilter: PreviewLatencyFilter
  healthFilter: PreviewHealthFilter
  countryFilter: string
  countryOptions: { value: string; label: string }[]
  previewList: ProxyDisplayInfo[]
  selectedItems: ProxyDisplayInfo[]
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
  savedBatches: ProxyImportSavedBatch[]
  selectionRuleLabel: string
  onClose: () => void
  onBackToImport: () => void
  onBeginClassify: () => void
  onBackToSelection: () => void
  onSaveBatch: () => void
  onSourceNameChange: (value: string) => void
  onGroupNameChange: (value: string) => void
  onNamePrefixChange: (value: string) => void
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
  step,
  importMode,
  sourceLabel,
  sourceName,
  groupName,
  namePrefix,
  groups,
  dnsServers,
  keyword,
  latencyFilter,
  healthFilter,
  countryFilter,
  countryOptions,
  previewList,
  selectedItems,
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
  savedBatches,
  selectionRuleLabel,
  onClose,
  onBackToImport,
  onBeginClassify,
  onBackToSelection,
  onSaveBatch,
  onSourceNameChange,
  onGroupNameChange,
  onNamePrefixChange,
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
  const classifiedCount = savedBatches.reduce((total, batch) => total + batch.count, 0)
  const footer = step === 'select' ? (
    <>
      <Button variant="secondary" onClick={onClose}>关闭</Button>
      <Button variant="ghost" onClick={onBackToImport}>返回资源输入</Button>
      {previewList.length > 0 ? (
        <Button onClick={onBeginClassify} disabled={selectedCount === 0}>
          下一步：设置选中节点{selectedCount > 0 ? ` (${selectedCount})` : ''}
        </Button>
      ) : (
        <Button onClick={onClose}>完成并关闭</Button>
      )}
    </>
  ) : (
    <>
      <Button variant="secondary" onClick={onClose} disabled={importing}>关闭</Button>
      <Button variant="ghost" onClick={onBackToSelection} disabled={importing}>返回检测页面</Button>
      <Button onClick={onSaveBatch} loading={importing} disabled={selectedCount === 0}>
        保存这一批并返回检测
      </Button>
    </>
  )

  return (
    <Modal
      open={open}
      onClose={onClose}
      closeOnOverlayClick={false}
      title="订阅与代理导入 · 节点归类"
      width="1280px"
      maxWidth="calc(100vw - 24px)"
      footer={footer}
    >
      <div className="space-y-3">
        <div className="flex items-center gap-2 text-xs" aria-label="导入步骤">
          <span className="rounded-full bg-[var(--color-accent-muted)] px-2.5 py-1 font-medium text-[var(--color-accent)]">1 输入资源</span>
          <span className="text-[var(--color-text-muted)]">→</span>
          <span className={`rounded-full px-2.5 py-1 font-medium ${step === 'select' ? 'bg-[var(--color-accent)] text-[var(--color-accent-foreground)]' : 'bg-[var(--color-accent-muted)] text-[var(--color-accent)]'}`}>2 检测与选择</span>
          <span className="text-[var(--color-text-muted)]">→</span>
          <span className={`rounded-full px-2.5 py-1 font-medium ${step === 'classify' ? 'bg-[var(--color-accent)] text-[var(--color-accent-foreground)]' : 'bg-[var(--color-bg-secondary)] text-[var(--color-text-muted)]'}`}>3 设置并保存</span>
          <span className="ml-auto min-w-0 truncate text-[var(--color-text-muted)]" title={sourceLabel}>{sourceLabel}</span>
        </div>

        {savedBatches.length > 0 && (
          <div className="rounded-lg border border-[var(--color-success)]/30 bg-[var(--color-success-muted)] px-3 py-2">
            <div className="flex items-center justify-between gap-3">
              <span className="inline-flex items-center gap-1.5 text-xs font-medium text-[var(--color-success)]">
                <CheckCircle2 className="h-4 w-4" aria-hidden="true" />
                已保存 {savedBatches.length} 条订阅管理记录，共 {classifiedCount} 个节点
              </span>
              <span className="text-xs text-[var(--color-text-muted)]">待归类 {previewList.length} 个</span>
            </div>
            <div className="mt-2 flex max-h-16 flex-wrap gap-1.5 overflow-y-auto">
              {savedBatches.map((batch, index) => (
                <span
                  key={`${batch.sourceId}-${index}`}
                  className="max-w-full truncate rounded-md border border-[var(--color-success)]/25 bg-[var(--color-bg-surface)] px-2 py-1 text-[11px] text-[var(--color-text-secondary)]"
                  title={`${batch.sourceDisplayName} · ${batch.count} 个节点 · ${batch.groupName || '无分组'} · ${batch.namePrefix || '无前缀'} · ${batch.filterLabel}`}
                >
                  {batch.sourceDisplayName} · {batch.count} 个
                </span>
              ))}
            </div>
          </div>
        )}

        {step === 'select' ? (
          <>
            {importMode === 'clash' && dnsServers.trim() && (
              <p className="rounded bg-[var(--color-bg-secondary)] px-3 py-2 text-xs text-[var(--color-text-muted)]">已配置批量 DNS，将应用到本次会话保存的资源</p>
            )}
            <ProxyProbePolicyFields
              label="当前批次检测路径"
              policy={probePolicy}
              candidates={probeCandidates}
              ipHealthResults={ipHealthResults}
              onChange={onProbePolicyChange}
            />
            <div className="grid grid-cols-1 gap-2 lg:grid-cols-[minmax(260px,1fr)_170px_170px_170px]">
              <Input
                value={keyword}
                onChange={e => onKeywordChange(e.target.value)}
                placeholder="搜索名称、服务器、国家、地区、IP、运营商"
              />
              <ProxySelect value={latencyFilter} onChange={value => onLatencyFilterChange(value as PreviewLatencyFilter)} options={PREVIEW_LATENCY_FILTER_OPTIONS} />
              <ProxySelect value={healthFilter} onChange={value => onHealthFilterChange(value as PreviewHealthFilter)} options={PREVIEW_HEALTH_FILTER_OPTIONS} />
              <ProxySelect value={countryFilter} onChange={onCountryFilterChange} searchable searchPlaceholder="搜索国家或地区" options={countryOptions} />
            </div>
            <div className="flex flex-wrap items-center gap-2">
              <Button size="sm" variant="secondary" className="shrink-0" onClick={onTestAll} loading={testingAll} disabled={testableCount === 0}>检测延迟</Button>
              <Button size="sm" variant="secondary" className="shrink-0" onClick={onCheckIPHealth} loading={checkingAllIPHealth} disabled={testableCount === 0}>检测IP健康</Button>
              <Button size="sm" variant="ghost" className="shrink-0" onClick={onSelectOnlyFiltered} disabled={filteredPreviewList.length === 0}>只选择当前筛选</Button>
              <Button size="sm" variant="ghost" className="shrink-0" onClick={onSelectAll} disabled={previewList.length === 0}>全选待归类</Button>
              <Button size="sm" variant="ghost" className="shrink-0" onClick={onClearSelection} disabled={selectedCount === 0}>清空选择</Button>
            </div>
            <p className="text-xs text-[var(--color-text-muted)]">
              待归类 {previewList.length} 条，当前显示 {filteredPreviewList.length} 条，已选择 {selectedCount} 条，已排除 {removedCount} 条。筛选条件会保存到这一批资源，后续订阅刷新继续按相同规则筛选。
            </p>
            <Table columns={columns} data={filteredPreviewList} rowKey="proxyId" maxHeight="400px" density="compact" emptyText={savedBatches.length > 0 ? '所有节点均已完成归类' : '无代理数据'} tableMinWidth="980px" />
          </>
        ) : (
          <div className="space-y-4">
            <div className="rounded-lg border border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] px-4 py-3">
              <p className="text-sm font-medium text-[var(--color-text-primary)]">正在设置 {selectedCount} 个选中节点</p>
              <p className="mt-1 text-xs text-[var(--color-text-muted)]">刷新筛选：{selectionRuleLabel}。保存后立即生成独立订阅记录，再返回检测页面选择下一批。</p>
            </div>
            <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
              <FormItem label="资源名称（可选）" className="lg:col-span-2">
                <Input value={sourceName} onChange={e => onSourceNameChange(e.target.value)} placeholder="例如：美国健康节点、韩国住宅节点；留空自动生成" />
              </FormItem>
              <FormItem label="分组名称（可选）">
                <ProxyEditableSelect
                  value={groupName}
                  onChange={onGroupNameChange}
                  options={groups.map(group => ({ value: group, label: group }))}
                  placeholder="输入或选择分组，例如：美国、韩国、住宅"
                />
              </FormItem>
              <FormItem label="名称前缀（可选）">
                <Input value={namePrefix} onChange={e => onNamePrefixChange(e.target.value)} placeholder="例如：US、KR、住宅" />
              </FormItem>
            </div>
            <ProxyProbePolicyFields
              label="保存后的节点检测路径"
              policy={probePolicy}
              candidates={probeCandidates}
              ipHealthResults={ipHealthResults}
              onChange={onProbePolicyChange}
            />
            <div className="rounded-lg border border-[var(--color-border-default)]">
              <div className="border-b border-[var(--color-border-default)] px-3 py-2 text-xs font-medium text-[var(--color-text-secondary)]">本批节点预览</div>
              <div className="max-h-40 overflow-y-auto p-2">
                <div className="grid grid-cols-1 gap-1 sm:grid-cols-2">
                  {selectedItems.map(item => (
                    <span key={item.proxyId} className="truncate rounded bg-[var(--color-bg-secondary)] px-2 py-1.5 text-xs text-[var(--color-text-secondary)]" title={item.proxyName}>
                      {namePrefix.trim() ? `${namePrefix.trim()}-${item.proxyName}` : item.proxyName}
                    </span>
                  ))}
                </div>
              </div>
            </div>
          </div>
        )}
      </div>
    </Modal>
  )
}
