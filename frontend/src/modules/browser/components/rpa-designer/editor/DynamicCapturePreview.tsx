import { CheckCircle2, History, Plus, RefreshCw, Search } from 'lucide-react'
import { Badge, Button } from '../../../../../shared/components'
import type { ProtoRpaDesignerDynamicCapturePreview } from '../../../../../shared/ipc/rpaDesigner'
import { configArray, configToBool, configToText, numberFromUnknown, recordFromUnknown } from '../model/configValue'
import {
  dynamicCaptureFieldScanHitSelectors,
  dynamicCaptureScanValuePreview,
  type DynamicCapturePreview,
} from './dynamicCaptureModel'

export function DynamicCapturePreviewPanel({
  preview,
  pageScan,
  runtimeProfileId,
  scanning,
  autoRefresh,
  autoRefreshing,
  onScan,
  onAutoRefreshChange,
  onApplyScanOptions,
  onApplyFieldHitSelectors,
  onAddScanToHistory,
}: {
  preview: DynamicCapturePreview
  pageScan: ProtoRpaDesignerDynamicCapturePreview | null
  runtimeProfileId?: string
  scanning: boolean
  autoRefresh: boolean
  autoRefreshing: boolean
  onScan: () => void
  onAutoRefreshChange: () => void
  onApplyScanOptions: () => void
  onApplyFieldHitSelectors: (index: number) => void
  onAddScanToHistory: () => void
}) {
  const comboBadge = preview.estimateKnown
    ? preview.capped
      ? 'warning'
      : 'success'
    : 'default'
  const combinationText = preview.estimateKnown
    ? `${preview.effectiveCombinations}${preview.capped ? ` / ${preview.estimatedCombinations}` : ''}`
    : '待配置'
  return (
    <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] p-3">
      <div className="mb-3 flex flex-wrap items-start justify-between gap-2">
        <div>
          <div className="text-sm font-semibold text-[var(--color-text-primary)]">规格组合预览</div>
          <div className="mt-1 text-xs text-[var(--color-text-muted)]">按当前规格组和采集字段预估运行范围。</div>
        </div>
        <div className="flex flex-wrap items-center justify-end gap-2">
          <Badge variant={comboBadge}>{combinationText} 组</Badge>
          <Button type="button" size="sm" variant="secondary" onClick={onScan} loading={scanning} disabled={!runtimeProfileId || scanning} title={runtimeProfileId ? '扫描当前运行实例页面' : '请先选择运行实例'}>
            {!scanning ? <Search className="h-3.5 w-3.5" /> : null}
            扫描当前实例
          </Button>
          <Button type="button" size="sm" variant={autoRefresh ? 'secondary' : 'ghost'} onClick={onAutoRefreshChange} disabled={!runtimeProfileId || scanning} title="配置变更后自动重扫当前实例">
            <RefreshCw className={['h-3.5 w-3.5', autoRefreshing ? 'animate-spin' : ''].join(' ')} />
            自动重扫
          </Button>
          <Button type="button" size="sm" variant="ghost" onClick={onApplyScanOptions} disabled={!pageScan || pageScan.ok === false || scanning} title="把实测规格组选项写入运行前组合预览">
            <CheckCircle2 className="h-3.5 w-3.5" />
            应用实测选项
          </Button>
        </div>
      </div>
      <div className="grid items-stretch gap-2 md:grid-cols-4">
        <SelectorInfoTile label="规格组" value={`${preview.groups.length}`} />
        <SelectorInfoTile label="执行组合" value={combinationText} />
        <SelectorInfoTile label="最大组合数" value={`${preview.maxCombinations}`} />
        <SelectorInfoTile label="采集字段" value={`${preview.captureFieldCount}`} />
      </div>
      <DynamicCapturePageScanPanel scan={pageScan} onApplyFieldHitSelectors={onApplyFieldHitSelectors} onAddScanToHistory={onAddScanToHistory} />
      {preview.sampleCombos.length > 0 ? (
        <div className="mt-3 flex flex-wrap gap-2">
          {preview.sampleCombos.map((combo, index) => (
            <span key={`${combo}-${index}`} className="max-w-full truncate rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] px-2 py-1 text-xs text-[var(--color-text-secondary)]" title={combo}>
              {combo}
            </span>
          ))}
        </div>
      ) : (
        <div className="mt-3 rounded-md border border-dashed border-[var(--color-border-default)] px-3 py-2 text-xs text-[var(--color-text-muted)]">
          暂无可展示的组合样例。
        </div>
      )}
      {preview.priceSources.length > 0 ? (
        <div className="mt-3 space-y-2">
          <div className="text-xs font-medium text-[var(--color-text-secondary)]">价格来源优先级</div>
          {preview.priceSources.map(source => (
            <div key={source.name} className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-2">
              <div className="flex flex-wrap items-center gap-2">
                <span className="text-xs font-medium text-[var(--color-text-primary)]">{source.name}</span>
                <Badge variant={source.required ? 'warning' : 'default'}>{source.required ? '必填' : '可选'}</Badge>
                <Badge variant="info">{source.source || 'text'}</Badge>
              </div>
              <div className="mt-2 space-y-1">
                {source.selectors.length > 0 ? source.selectors.map(selector => (
                  <div key={`${source.name}-${selector.kind}-${selector.index}-${selector.selector}`} className="grid items-center gap-2 text-[11px] md:grid-cols-[74px_minmax(0,1fr)]">
                    <span className="text-[var(--color-text-muted)]">{selector.label}</span>
                    <code className="truncate rounded bg-[var(--color-bg-muted)] px-1.5 py-0.5 text-[var(--color-text-secondary)]" title={selector.selector}>{selector.selector}</code>
                  </div>
                )) : (
                  <div className="text-xs text-[var(--color-text-muted)]">未配置字段选择器。</div>
                )}
              </div>
            </div>
          ))}
        </div>
      ) : null}
      {preview.warnings.length > 0 ? (
        <div className="mt-3 space-y-1">
          {preview.warnings.map(warning => (
            <div key={warning} className="rounded-md border border-[var(--color-warning)]/35 bg-[var(--color-warning-muted)] px-2 py-1 text-xs text-[var(--color-warning)]">
              {warning}
            </div>
          ))}
        </div>
      ) : null}
    </div>
  )
}

export function DynamicCapturePageScanPanel({
  scan,
  onApplyFieldHitSelectors,
  onAddScanToHistory,
}: {
  scan: ProtoRpaDesignerDynamicCapturePreview | null
  onApplyFieldHitSelectors: (index: number) => void
  onAddScanToHistory: () => void
}) {
  if (!scan) {
    return (
      <div className="mt-3 rounded-md border border-dashed border-[var(--color-border-default)] px-3 py-2 text-xs text-[var(--color-text-muted)]">
        尚未扫描当前实例；配置淘宝/电商详情页时，可先打开详情页并点击“扫描当前实例”确认规格、价格、库存 selector 是否命中。
      </div>
    )
  }

  const groups = configArray<unknown>(scan.groups).map(group => recordFromUnknown(group))
  const fields = configArray<unknown>(scan.fields).map(field => recordFromUnknown(field))
  const waitTarget = recordFromUnknown(scan.waitTarget)
  const summary = recordFromUnknown(scan.summary)
  const warnings = configArray<unknown>(scan.warnings).map(item => configToText(item)).filter(Boolean)
  const ok = scan.ok !== false
  const pageTitle = configToText(scan.title || scan.pageUrl || '当前页面')
  const pageUrl = configToText(scan.pageUrl)
  const estimatedCombinations = numberFromUnknown(summary.estimatedCombinations, 0)
  return (
    <div className="mt-3 rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3">
      <div className="mb-3 flex flex-wrap items-start justify-between gap-2">
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-2">
            <span className="text-xs font-semibold text-[var(--color-text-primary)]">页面实测命中</span>
            <Badge variant={ok ? 'success' : 'warning'}>{ok ? '已扫描' : '扫描异常'}</Badge>
          </div>
          <div className="mt-1 truncate text-[11px] text-[var(--color-text-muted)]" title={pageUrl}>{pageTitle}</div>
        </div>
        <div className="flex flex-wrap items-center justify-end gap-1">
          <span className="text-[11px] text-[var(--color-text-muted)]">{configToText(scan.scannedAt)}</span>
          <Button type="button" size="sm" variant="ghost" onClick={onAddScanToHistory} disabled={!ok} title="把扫描命中的规格选项和字段元素写入元素选择器拾取历史">
            <History className="h-3.5 w-3.5" />
            写入历史
          </Button>
        </div>
      </div>
      {ok ? (
        <>
          <div className="grid items-stretch gap-2 md:grid-cols-4">
            <SelectorInfoTile label="实测规格组" value={`${groups.length}`} />
            <SelectorInfoTile label="实测组合" value={estimatedCombinations > 0 ? `${estimatedCombinations}` : '待确认'} />
            <SelectorInfoTile label="采集字段" value={`${fields.length}`} />
            <SelectorInfoTile label="等待 selector" value={configToBool(waitTarget.ok) ? '已命中' : '未命中'} />
          </div>
          {groups.length > 0 ? (
            <div className="mt-3 space-y-2">
              <div className="text-[11px] font-medium text-[var(--color-text-secondary)]">规格组选项</div>
              {groups.map((group, index) => {
                const sampleValues = configArray<unknown>(group.sampleValues).map(item => configToText(item)).filter(Boolean)
                const usableCount = numberFromUnknown(group.usableCount, 0)
                const optionCount = numberFromUnknown(group.optionCount, 0)
                return (
                  <div key={`${configToText(group.name)}-${index}`} className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] p-2">
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <div className="min-w-0">
                        <div className="truncate text-xs font-medium text-[var(--color-text-primary)]">{configToText(group.name || `规格组 ${index + 1}`)}</div>
                        <code className="mt-1 block truncate text-[11px] text-[var(--color-text-muted)]" title={configToText(group.selector)}>{configToText(group.selector || '未配置选项选择器')}</code>
                      </div>
                      <div className="flex flex-wrap items-center gap-1">
                        <Badge variant={usableCount > 0 ? 'success' : 'warning'}>{usableCount} 可用</Badge>
                        <Badge variant="default">{optionCount} 命中</Badge>
                      </div>
                    </div>
                    {sampleValues.length > 0 ? (
                      <div className="mt-2 flex flex-wrap gap-1">
                        {sampleValues.slice(0, 6).map(value => (
                          <span key={value} className="max-w-full truncate rounded border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] px-1.5 py-0.5 text-[11px] text-[var(--color-text-secondary)]" title={value}>{value}</span>
                        ))}
                      </div>
                    ) : (
                      <div className="mt-2 text-[11px] text-amber-600 dark:text-amber-200">{configToText(group.warning || '没有可用样例')}</div>
                    )}
                  </div>
                )
              })}
            </div>
          ) : null}
          {fields.length > 0 ? (
            <div className="mt-3 space-y-2">
              <div className="text-[11px] font-medium text-[var(--color-text-secondary)]">字段 selector 实测</div>
              {fields.map((field, index) => (
                <DynamicCaptureFieldScanRow key={`${configToText(field.name)}-${index}`} field={field} index={index} onApplyHitSelectors={onApplyFieldHitSelectors} />
              ))}
            </div>
          ) : null}
          {configToBool(waitTarget.needsSelector) ? (
            <div className="mt-3 rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] p-2">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <span className="text-[11px] font-medium text-[var(--color-text-secondary)]">变化检测 selector</span>
                <Badge variant={configToBool(waitTarget.ok) ? 'success' : 'warning'}>{numberFromUnknown(waitTarget.count, 0)} 命中</Badge>
              </div>
              <code className="mt-1 block truncate text-[11px] text-[var(--color-text-muted)]" title={configToText(waitTarget.selector)}>{configToText(waitTarget.selector || '未配置')}</code>
              {configToText(waitTarget.warning) ? <div className="mt-1 text-[11px] text-amber-600 dark:text-amber-200">{configToText(waitTarget.warning)}</div> : null}
            </div>
          ) : null}
        </>
      ) : (
        <div className="rounded-md border border-[var(--color-warning)]/35 bg-[var(--color-warning-muted)] px-3 py-2 text-xs text-[var(--color-warning)]">
          {configToText(scan.error || '扫描当前实例页面失败')}
        </div>
      )}
      {warnings.length > 0 ? (
        <div className="mt-3 space-y-1">
          {warnings.slice(0, 4).map(warning => (
            <div key={warning} className="rounded-md border border-[var(--color-warning)]/35 bg-[var(--color-warning-muted)] px-2 py-1 text-[11px] text-[var(--color-warning)]">
              {warning}
            </div>
          ))}
        </div>
      ) : null}
    </div>
  )
}

export function DynamicCaptureFieldScanRow({
  field,
  index,
  onApplyHitSelectors,
}: {
  field: Record<string, unknown>
  index: number
  onApplyHitSelectors: (index: number) => void
}) {
  const selectors = configArray<unknown>(field.selectors).map(selector => recordFromUnknown(selector))
  const name = configToText(field.name || `字段 ${index + 1}`)
  const targetCount = numberFromUnknown(field.targetCount, 0)
  const sampleValues = configArray<unknown>(field.sampleValues).map(value => dynamicCaptureScanValuePreview(value)).filter(Boolean)
  const hitSelectors = dynamicCaptureFieldScanHitSelectors(field)
  return (
    <div className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] p-2">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-2">
            <span className="truncate text-xs font-medium text-[var(--color-text-primary)]">{name}</span>
            <Badge variant={configToBool(field.required) ? 'warning' : 'default'}>{configToBool(field.required) ? '必填' : '可选'}</Badge>
            <Badge variant="info">{configToText(field.source || 'text')}</Badge>
          </div>
          {sampleValues.length > 0 ? (
            <div className="mt-1 truncate text-[11px] text-[var(--color-text-muted)]" title={sampleValues.join(' / ')}>{sampleValues.join(' / ')}</div>
          ) : null}
        </div>
        <div className="flex flex-wrap items-center justify-end gap-1">
          <Badge variant={targetCount > 0 ? 'success' : 'warning'}>{targetCount} 命中</Badge>
          <Button type="button" size="sm" variant="ghost" onClick={() => onApplyHitSelectors(index)} disabled={hitSelectors.length === 0} title="把实测命中的元素 CSS 写入该字段备用选择器">
            <Plus className="h-3.5 w-3.5" />
            写入备用
          </Button>
        </div>
      </div>
      <div className="mt-2 space-y-1">
        {selectors.map((selector, selectorIndex) => (
          <div key={`${configToText(selector.selector)}-${selectorIndex}`} className="grid items-center gap-2 text-[11px] md:grid-cols-[64px_52px_minmax(0,1fr)]">
            <span className="text-[var(--color-text-muted)]">{configToText(selector.label || selector.source || 'selector')}</span>
            <span className={numberFromUnknown(selector.count, 0) > 0 ? 'text-emerald-600 dark:text-emerald-300' : 'text-amber-600 dark:text-amber-200'}>{numberFromUnknown(selector.count, 0)} 命中</span>
            <code className="truncate rounded bg-[var(--color-bg-muted)] px-1.5 py-0.5 text-[var(--color-text-secondary)]" title={configToText(selector.selector)}>{configToText(selector.selector || ':scope')}</code>
          </div>
        ))}
      </div>
      {configToText(field.warning) ? <div className="mt-2 text-[11px] text-amber-600 dark:text-amber-200">{configToText(field.warning)}</div> : null}
    </div>
  )
}

function SelectorInfoTile({ label, value }: { label: string; value: string }) {
  return (
    <div className="min-w-0 rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] px-2 py-1.5">
      <div className="text-[11px] text-[var(--color-text-muted)]">{label}</div>
      <div className="mt-0.5 truncate font-medium text-[var(--color-text-secondary)]" title={value}>{value}</div>
    </div>
  )
}
