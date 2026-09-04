import { useEffect, useMemo, useRef, useState } from 'react'
import { ChevronLeft, ChevronRight, Eye, MousePointer2, RotateCw, Sparkles } from 'lucide-react'
import { Badge, Button, FormItem, Input, Modal, Textarea } from '../../../../../shared/components'
import { RpaSelect as Select } from '../ui/RpaSelect'
import type { ProtoRpaElementSelectorResult } from '../../../../../shared/backend/client'
import { millisecondsSummary } from '../editor/fieldModel'
import { configToText, recordFromUnknown, stringFromUnknown } from '../model/configValue'
import { dataExportOptions } from '../model/options'
import type { EcommerceCaptureWizardConfig, EcommerceCaptureWizardPickRequest, WorkflowDefinition } from '../model/types'

export function ecommerceWizardLatestSelectorResult(result: ProtoRpaElementSelectorResult | null, history: ProtoRpaElementSelectorResult[]): ProtoRpaElementSelectorResult | null {
  const hasSelector = (item: ProtoRpaElementSelectorResult | null | undefined) => Boolean(item && (item.cssSelector || item.xpath || stringFromUnknown(item.listData?.itemSelector)))
  if (hasSelector(result)) return result
  return history.find(item => hasSelector(item)) || null
}

export function ecommerceWizardSelectorValueForField(key: keyof EcommerceCaptureWizardConfig, result: ProtoRpaElementSelectorResult | null): string {
  if (!result) return ''
  const listData = recordFromUnknown(result.listData)
  const itemSelector = stringFromUnknown(listData.itemSelector)
  const relativeSelector = stringFromUnknown(listData.relativeSelector)
  const cssSelector = stringFromUnknown(result.cssSelector) || stringFromUnknown((result.selectorCandidates || []).find(candidate => candidate.kind === 'cssSelector')?.selector)
  if (key === 'listItemSelector') return itemSelector || cssSelector
  if (['detailLinkSelector', 'listTitleSelector', 'listPriceSelector', 'listSalesSelector'].includes(key)) {
    return relativeSelector || cssSelector
  }
  return cssSelector || stringFromUnknown(result.xpath)
}

export function EcommerceCaptureWizardModal({
  open,
  onClose,
  selectorResult,
  selectorHistory,
  pendingPickRequest,
  onOpenElementSelector,
  onPickField,
  onPickApplied,
  onGenerate,
  createDefaultConfig,
  normalizeConfig,
  createPreviewDefinition,
}: {
  open: boolean
  onClose: () => void
  selectorResult: ProtoRpaElementSelectorResult | null
  selectorHistory: ProtoRpaElementSelectorResult[]
  pendingPickRequest: EcommerceCaptureWizardPickRequest | null
  onOpenElementSelector: () => void
  onPickField: (fieldKey: keyof EcommerceCaptureWizardConfig, label: string) => void
  onPickApplied: (request: EcommerceCaptureWizardPickRequest, selectorValue: string) => void
  onGenerate: (config: EcommerceCaptureWizardConfig) => void
  createDefaultConfig: () => EcommerceCaptureWizardConfig
  normalizeConfig: (config: Partial<EcommerceCaptureWizardConfig>) => EcommerceCaptureWizardConfig
  createPreviewDefinition: (config: Partial<EcommerceCaptureWizardConfig>) => WorkflowDefinition
}) {
  const [stepIndex, setStepIndex] = useState(0)
  const [config, setConfig] = useState<EcommerceCaptureWizardConfig>(() => createDefaultConfig())
  const appliedPickRequestRef = useRef('')
  const normalized = useMemo(() => normalizeConfig(config), [config, normalizeConfig])
  const previewDefinition = useMemo(() => createPreviewDefinition(normalized), [createPreviewDefinition, normalized])
  const latestSelector = useMemo(() => ecommerceWizardLatestSelectorResult(selectorResult, selectorHistory), [selectorResult, selectorHistory])
  const steps = [
    { title: '列表页', description: '设置列表页匹配、滚动和对象池' },
    { title: '列表字段', description: '配置列表项、标题、价格、销量和详情链接' },
    { title: '详情与规格', description: '配置详情字段和颜色尺寸价格联动' },
    { title: '导出预览', description: '确认生成的节点链路和导出格式' },
  ]
  const currentStep = steps[stepIndex]

  function patchConfig(key: keyof EcommerceCaptureWizardConfig, value: string | number) {
    setConfig(current => ({ ...current, [key]: value }))
  }

  useEffect(() => {
    if (!pendingPickRequest || appliedPickRequestRef.current === pendingPickRequest.id) return
    if (!selectorResult?.picked) return
    const selectorValue = ecommerceWizardSelectorValueForField(pendingPickRequest.fieldKey, selectorResult)
    if (selectorValue) {
      patchConfig(pendingPickRequest.fieldKey, selectorValue)
    }
    appliedPickRequestRef.current = pendingPickRequest.id
    onPickApplied(pendingPickRequest, selectorValue)
  }, [onPickApplied, pendingPickRequest, selectorResult])

  function numberValue(value: unknown): number {
    const next = Number(value)
    return Number.isFinite(next) ? next : 0
  }

  function selectorField(label: string, key: keyof EcommerceCaptureWizardConfig, placeholder = '') {
    const selectorValue = ecommerceWizardSelectorValueForField(key, latestSelector)
    return (
      <FormItem label={label}>
        <div className="space-y-2">
          <Textarea
            rows={2}
            value={configToText(config[key])}
            placeholder={placeholder}
            onChange={event => patchConfig(key, event.target.value)}
          />
          <div className="flex flex-wrap items-center gap-2">
            <Button
              type="button"
              size="sm"
              variant="ghost"
              className="h-7 px-2 text-[11px]"
              disabled={!selectorValue}
              onClick={() => patchConfig(key, selectorValue)}
              title={selectorValue || '暂无最近拾取结果'}
            >
              <MousePointer2 className="h-3.5 w-3.5" />
              使用最近拾取
            </Button>
            <Button
              type="button"
              size="sm"
              variant="ghost"
              className="h-7 px-2 text-[11px]"
              onClick={() => onPickField(key, label)}
            >
              <Eye className="h-3.5 w-3.5" />
              拾取并回填
            </Button>
          </div>
        </div>
      </FormItem>
    )
  }

  function textField(label: string, key: keyof EcommerceCaptureWizardConfig, placeholder = '') {
    return (
      <FormItem label={label}>
        <Input
          value={configToText(config[key])}
          placeholder={placeholder}
          onChange={event => patchConfig(key, event.target.value)}
        />
      </FormItem>
    )
  }

  function numberField(label: string, key: keyof EcommerceCaptureWizardConfig, min = 0) {
    return (
      <FormItem label={label}>
        <Input
          type="number"
          min={min}
          value={String(config[key])}
          onChange={event => patchConfig(key, numberValue(event.target.value))}
        />
      </FormItem>
    )
  }

  return (
    <Modal
      open={open}
      onClose={onClose}
      title="电商采集向导"
      width="900px"
      footer={(
        <div className="flex w-full flex-wrap items-center justify-between gap-2">
          <Button variant="ghost" onClick={() => setConfig(createDefaultConfig())}>
            <RotateCw className="h-4 w-4" />
            重置默认
          </Button>
          <div className="flex flex-wrap items-center gap-2">
            <Button variant="secondary" onClick={onClose}>取消</Button>
            <Button variant="secondary" onClick={() => setStepIndex(index => Math.max(0, index - 1))} disabled={stepIndex === 0}>
              <ChevronLeft className="h-4 w-4" />
              上一步
            </Button>
            {stepIndex < steps.length - 1 ? (
              <Button onClick={() => setStepIndex(index => Math.min(steps.length - 1, index + 1))}>
                下一步
                <ChevronRight className="h-4 w-4" />
              </Button>
            ) : (
              <Button onClick={() => onGenerate(normalized)}>
                <Sparkles className="h-4 w-4" />
                生成画布
              </Button>
            )}
          </div>
        </div>
      )}
    >
      <div className="max-h-[70vh] overflow-y-auto pr-1">
        <div className="mb-4 grid gap-2 md:grid-cols-4">
          {steps.map((step, index) => (
            <button
              key={step.title}
              type="button"
              className={[
                'rounded-lg border px-3 py-2 text-left transition-colors',
                index === stepIndex
                  ? 'border-[var(--color-accent)] bg-[var(--color-accent-muted)]'
                  : 'border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] hover:bg-[var(--color-bg-muted)]',
              ].join(' ')}
              onClick={() => setStepIndex(index)}
            >
              <div className="flex items-center gap-2 text-sm font-semibold text-[var(--color-text-primary)]">
                <span className="flex h-5 w-5 items-center justify-center rounded-full bg-[var(--color-bg-surface)] text-[11px]">{index + 1}</span>
                {step.title}
              </div>
              <div className="mt-1 line-clamp-2 text-[11px] leading-4 text-[var(--color-text-muted)]">{step.description}</div>
            </button>
          ))}
        </div>

        <div className="mb-4 rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] px-3 py-2">
          <div className="flex flex-wrap items-start justify-between gap-3">
            <div className="min-w-0">
              <div className="text-sm font-semibold text-[var(--color-text-primary)]">{currentStep.title}</div>
              <div className="mt-1 text-xs text-[var(--color-text-muted)]">{currentStep.description}</div>
            </div>
            {latestSelector ? (
              <Badge variant="success">最近拾取可用</Badge>
            ) : (
              <Button size="sm" variant="secondary" onClick={onOpenElementSelector}>
                <MousePointer2 className="h-3.5 w-3.5" />
                去元素选择器拾取
              </Button>
            )}
          </div>
          {pendingPickRequest ? (
            <div className="mt-2 rounded-md border border-[var(--color-accent)] bg-[var(--color-accent-muted)] px-2 py-1.5 text-[11px] text-[var(--color-text-secondary)]">
              正在等待拾取「{pendingPickRequest.label}」，拾取完成后会自动写入对应字段。
            </div>
          ) : null}
          {latestSelector ? (
            <div className="mt-2 rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] px-2 py-1.5 text-[11px] leading-5">
              <div className="flex min-w-0 flex-wrap items-center gap-2">
                <span className="font-medium text-[var(--color-text-secondary)]">{latestSelector.tagName || 'element'}</span>
                <span className="min-w-0 truncate text-[var(--color-text-muted)]" title={latestSelector.text || latestSelector.cssSelector}>
                  {latestSelector.text || latestSelector.cssSelector || latestSelector.xpath}
                </span>
              </div>
              <div className="mt-1 truncate font-mono text-[var(--color-text-muted)]" title={ecommerceWizardSelectorValueForField('listItemSelector', latestSelector)}>
                {ecommerceWizardSelectorValueForField('listItemSelector', latestSelector) || '-'}
              </div>
            </div>
          ) : null}
        </div>

        {stepIndex === 0 ? (
          <div className="grid gap-3 md:grid-cols-2">
            {textField('列表页匹配 URL', 'listMatchPattern', '*://s.taobao.com/*')}
            {textField('对象池 ID', 'poolId', 'taobaoItems')}
            {numberField('滚动补充次数', 'scrollRepeat', 1)}
            {numberField('每次纵向滚动增量', 'scrollY', 0)}
            <div>
              {numberField('滚动后等待毫秒', 'scrollWait', 0)}
              <div className="mt-1 text-xs leading-4 text-[var(--color-text-muted)]">{millisecondsSummary(configToText(config.scrollWait || 0))}</div>
            </div>
            <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] px-3 py-2 text-xs leading-5 text-[var(--color-text-muted)] md:col-span-2">
              生成后，`repeat-task` 会按滚动次数控制 `element-scroll`，每轮滚动后联动“采集列表字段”和“补充详情对象池”。
            </div>
          </div>
        ) : null}

        {stepIndex === 1 ? (
          <div className="grid gap-3 md:grid-cols-2">
            {selectorField('列表项选择器', 'listItemSelector', '.rpa-list-item')}
            {selectorField('详情链接/点击目标选择器', 'detailLinkSelector', 'a[href*="item.taobao.com"]')}
            {selectorField('列表商品名选择器', 'listTitleSelector', 'a[href*="item.taobao.com"]')}
            {selectorField('列表价格选择器', 'listPriceSelector', '[class*="price"], .price')}
            {selectorField('销量选择器', 'listSalesSelector', '[class*="sales"], [class*="deal"]')}
            <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] px-3 py-2 text-xs leading-5 text-[var(--color-text-muted)] md:col-span-2">
              这些字段会写入 `get-text` 的列表采集配置，同时详情链接会写入点击对象池，供后续循环点击详情页。
            </div>
          </div>
        ) : null}

        {stepIndex === 2 ? (
          <div className="grid gap-3 md:grid-cols-2">
            {selectorField('详情店铺名选择器', 'detailShopSelector', '.shop-name, [class*="shop"]')}
            {selectorField('详情商品名选择器', 'detailTitleSelector', 'h1, [class*="title"]')}
            {selectorField('基础价格选择器', 'detailPriceSelector', '[class*="price"], .price')}
            {selectorField('分类/面包屑选择器', 'detailCategorySelector', '[class*="category"], [class*="crumb"]')}
            {selectorField('颜色分类选项选择器', 'skuColorOptionSelector', '[class*="sku"] [title]')}
            {selectorField('尺寸选项选择器', 'skuSizeOptionSelector', '[class*="sku"] [title]')}
            {textField('规格取值属性', 'skuValueAttribute', 'title')}
            {selectorField('不可选规格选择器', 'skuDisabledSelector', '.disabled, [aria-disabled="true"]')}
            {selectorField('规格价格选择器', 'skuPriceSelector', '[class*="price"], .price')}
            {selectorField('库存选择器', 'skuStockSelector', '[class*="stock"], [class*="quantity"]')}
          </div>
        ) : null}

        {stepIndex === 3 ? (
          <div className="space-y-4">
            <div className="grid gap-3 md:grid-cols-2">
              {textField('导出文件名', 'exportName', 'taobao-detail-results')}
              <FormItem label="导出格式">
                <Select
                  value={config.exportType}
                  options={dataExportOptions}
                  onChange={event => patchConfig('exportType', event.target.value)}
                />
              </FormItem>
            </div>
            <div className="grid gap-3 md:grid-cols-3">
              <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] px-3 py-2">
                <div className="text-[11px] text-[var(--color-text-muted)]">节点</div>
                <div className="mt-1 text-lg font-semibold text-[var(--color-text-primary)]">{previewDefinition.nodes.length}</div>
              </div>
              <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] px-3 py-2">
                <div className="text-[11px] text-[var(--color-text-muted)]">连线</div>
                <div className="mt-1 text-lg font-semibold text-[var(--color-text-primary)]">{previewDefinition.edges.length}</div>
              </div>
              <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] px-3 py-2">
                <div className="text-[11px] text-[var(--color-text-muted)]">导出源</div>
                <div className="mt-1 text-sm font-semibold text-[var(--color-text-primary)]">商品详情结果</div>
              </div>
            </div>
            <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] p-3">
              <div className="text-sm font-semibold text-[var(--color-text-primary)]">将生成的流程</div>
              <div className="mt-2 grid max-h-[220px] gap-1.5 overflow-y-auto pr-1">
                {previewDefinition.nodes.map(node => (
                  <div key={node.id} className="flex min-w-0 items-center justify-between gap-3 rounded-md bg-[var(--color-bg-surface)] px-2 py-1.5 text-xs">
                    <span className="min-w-0 truncate text-[var(--color-text-primary)]" title={node.label}>{node.label}</span>
                    <span className="shrink-0 font-mono text-[10px] text-[var(--color-text-muted)]">{node.type}</span>
                  </div>
                ))}
              </div>
            </div>
          </div>
        ) : null}
      </div>
    </Modal>
  )
}
