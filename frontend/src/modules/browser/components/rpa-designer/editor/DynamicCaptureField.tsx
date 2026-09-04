import { useEffect, useRef, useState } from 'react'
import { Plus, Trash2 } from 'lucide-react'
import { Badge, Button, FormItem, Input, Textarea, toast } from '../../../../../shared/components'
import { RpaSelect as Select } from '../ui/RpaSelect'
import {
  previewRpaDesignerDynamicCapture,
  type ProtoRpaDesignerDynamicCapturePreview,
  type ProtoRpaElementSelectorResult,
} from '../../../../../shared/backend/client'
import {
  configArray,
  configToBool,
  configToText,
  numberFromUnknown,
  recordFromUnknown,
} from '../model/configValue'
import { errorToMessage } from '../model/errors'
import type { WorkflowNodeConfig } from '../model/types'
import { booleanOptions, millisecondsSummary, selectorFindOptions } from './fieldModel'
import {
  buildDynamicCapturePreview,
  dynamicCaptureFallbackSelectorList,
  dynamicCaptureFieldScanHitSelectors,
  dynamicCaptureRecordFromValue,
  dynamicCaptureScanConfigSignature,
  dynamicCaptureSelectorHistoryFromPageScan,
} from './dynamicCaptureModel'
import { DynamicCapturePreviewPanel } from './DynamicCapturePreview'

const dynamicCaptureWaitModeOptions = [
  { value: 'text-change', label: '等待文本变化' },
  { value: 'attribute-change', label: '等待属性变化' },
  { value: 'url-change', label: '等待 URL 变化' },
  { value: 'selector-appear', label: '等待元素出现' },
  { value: 'selector-disappear', label: '等待元素消失' },
  { value: 'delay', label: '仅固定等待' },
]
const dynamicCaptureFieldSourceOptions = [
  { value: 'text', label: '文本' },
  { value: 'attribute', label: '属性/元素内容' },
  { value: 'element', label: '完整元素对象' },
  { value: 'html', label: 'HTML' },
]
const dynamicCaptureValueTypeOptions = [
  { value: 'text', label: '文本' },
  { value: 'html', label: '完整 HTML' },
  { value: 'innerHTML', label: '内部 HTML' },
  { value: 'object', label: '完整元素对象' },
  { value: 'attributes', label: '全部属性对象' },
  { value: 'cssSelector', label: 'CSS Selector' },
  { value: 'xpath', label: 'XPath' },
  { value: 'attr:href', label: 'href' },
  { value: 'attr:src', label: 'src' },
  { value: 'attr:title', label: 'title' },
  { value: 'attr:alt', label: 'alt' },
  { value: 'attr:value', label: 'value' },
  { value: 'attr:data-sku-id', label: 'data-sku-id' },
]

export function DynamicCaptureConfigField({
  value,
  runtimeProfileId,
  onAddSelectorHistory,
  onChange,
}: {
  value: unknown
  runtimeProfileId?: string
  onAddSelectorHistory?: (items: ProtoRpaElementSelectorResult[]) => void
  onChange: (value: WorkflowNodeConfig) => void
}) {
  const config = dynamicCaptureRecordFromValue(value)
  const actionGroups = configArray<unknown>(config.actionGroups).map(group => recordFromUnknown(group))
  const captureFields = configArray<unknown>(config.captureFields).map(field => recordFromUnknown(field))
  const waitMode = configToText(config.waitForChangeMode || 'text-change')
  const waitNeedsSelector = waitMode !== 'url-change' && waitMode !== 'delay' && waitMode !== 'fixed-delay'
  const preview = buildDynamicCapturePreview(config, actionGroups, captureFields)
  const [pageScan, setPageScan] = useState<ProtoRpaDesignerDynamicCapturePreview | null>(null)
  const [pageScanBusy, setPageScanBusy] = useState(false)
  const [pageScanAutoRefresh, setPageScanAutoRefresh] = useState(false)
  const [pageScanAutoRefreshing, setPageScanAutoRefreshing] = useState(false)
  const pageScanAutoRefreshBaselineRef = useRef('')
  const scanSignature = dynamicCaptureScanConfigSignature(config)
  const scanAutoRefreshKey = `${runtimeProfileId || ''}\n${scanSignature}`
  const scanBusy = pageScanBusy || pageScanAutoRefreshing

  function patchConfig(patch: WorkflowNodeConfig) {
    onChange({ ...config, ...patch })
  }

  async function scanCurrentInstance() {
    const profileId = (runtimeProfileId || '').trim()
    if (!profileId) {
      toast.warning('请先在工作流设置中选择运行实例，再扫描当前页面。')
      return
    }
    setPageScanBusy(true)
    try {
      const result = await previewRpaDesignerDynamicCapture(profileId, JSON.stringify(config))
      setPageScan(result)
      pageScanAutoRefreshBaselineRef.current = scanAutoRefreshKey
      if (result.ok === false) {
        toast.warning(configToText(result.error) || '当前页面扫描未返回可用结果')
      } else {
        toast.success('已扫描当前实例页面')
      }
    } catch (error) {
      setPageScan({ ok: false, error: errorToMessage(error, '扫描当前实例页面失败') })
      toast.error(errorToMessage(error, '扫描当前实例页面失败'))
    } finally {
      setPageScanBusy(false)
    }
  }

  function togglePageScanAutoRefresh() {
    setPageScanAutoRefresh(current => {
      const next = !current
      if (next) pageScanAutoRefreshBaselineRef.current = scanAutoRefreshKey
      return next
    })
  }

  useEffect(() => {
    const profileId = (runtimeProfileId || '').trim()
    if (!pageScanAutoRefresh || !pageScan || pageScanBusy || pageScanAutoRefreshing || !profileId) return
    if (pageScanAutoRefreshBaselineRef.current === scanAutoRefreshKey) return
    const timer = window.setTimeout(() => {
      setPageScanAutoRefreshing(true)
      void previewRpaDesignerDynamicCapture(profileId, JSON.stringify(config))
        .then(result => {
          setPageScan(result)
          pageScanAutoRefreshBaselineRef.current = scanAutoRefreshKey
        })
        .catch(error => {
          setPageScan({ ok: false, error: errorToMessage(error, '自动重扫当前实例页面失败') })
          pageScanAutoRefreshBaselineRef.current = scanAutoRefreshKey
        })
        .finally(() => setPageScanAutoRefreshing(false))
    }, 900)
    return () => window.clearTimeout(timer)
  }, [config, pageScan, pageScanAutoRefresh, pageScanAutoRefreshing, pageScanBusy, runtimeProfileId, scanAutoRefreshKey])

  function patchNumber(key: string, rawValue: string) {
    patchConfig({ [key]: rawValue === '' ? '' : Number(rawValue) })
  }

  function addActionGroup() {
    const index = actionGroups.length + 1
    patchConfig({
      actionGroups: [
        ...actionGroups,
        {
          enabled: true,
          name: `规格组 ${index}`,
          key: `option${index}`,
          groupFindBy: 'cssSelector',
          groupSelector: '',
          optionFindBy: 'cssSelector',
          optionSelector: '',
          valueAttribute: '',
          disabledSelector: '',
          disabledTextPattern: '',
          previewOptionCount: '',
          previewOptions: '',
          includeHidden: false,
          optional: false,
        },
      ],
    })
  }

  function patchActionGroup(index: number, patch: WorkflowNodeConfig) {
    patchConfig({ actionGroups: actionGroups.map((group, groupIndex) => groupIndex === index ? { ...group, ...patch } : group) })
  }

  function deleteActionGroup(index: number) {
    patchConfig({ actionGroups: actionGroups.filter((_, groupIndex) => groupIndex !== index) })
  }

  function applyPageScanToPreviewOptions() {
    const scanGroups = configArray<unknown>(pageScan?.groups).map(group => recordFromUnknown(group))
    if (!pageScan || pageScan.ok === false || scanGroups.length === 0) {
      toast.warning('请先扫描当前实例并确认有可用规格组选项。')
      return
    }
    let applied = 0
    const nextGroups = actionGroups.map((group, index) => {
      const scanGroup = scanGroups[index]
      if (!scanGroup) return group
      const sampleValues = configArray<unknown>(scanGroup.sampleValues).map(item => configToText(item)).filter(Boolean)
      const usableCount = numberFromUnknown(scanGroup.usableCount, 0)
      if (usableCount <= 0 && sampleValues.length === 0) return group
      applied += 1
      return {
        ...group,
        previewOptionCount: usableCount || sampleValues.length,
        previewOptions: sampleValues.join('\n'),
      }
    })
    if (applied === 0) {
      toast.warning('实测结果中没有可应用的规格组选项。')
      return
    }
    patchConfig({ actionGroups: nextGroups })
    toast.success(`已应用 ${applied} 个规格组的实测选项`)
  }

  function applyPageScanFieldHitSelectors(index: number) {
    const scanFields = configArray<unknown>(pageScan?.fields).map(field => recordFromUnknown(field))
    const scanField = scanFields[index]
    const currentField = captureFields[index]
    if (!pageScan || pageScan.ok === false || !scanField || !currentField) {
      toast.warning('请先扫描当前实例并确认字段有命中结果。')
      return
    }
    const findBy = configToText(currentField.findBy || 'cssSelector')
    if (findBy && findBy !== 'cssSelector') {
      toast.warning('当前字段不是 CSS 查找方式，不能直接写入实测 CSS 备用选择器。')
      return
    }
    const primarySelector = configToText(currentField.selector || currentField.relativeSelector)
    const existingFallbacks = dynamicCaptureFallbackSelectorList(currentField)
    const existing = new Set([primarySelector, ...existingFallbacks].map(item => item.trim()).filter(Boolean))
    const additions = dynamicCaptureFieldScanHitSelectors(scanField)
      .filter(selector => selector && !existing.has(selector))
      .slice(0, 5)
    if (additions.length === 0) {
      toast.warning('没有新的实测命中 selector 可写入备用选择器。')
      return
    }
    patchCaptureField(index, {
      fallbackSelector: [...existingFallbacks, ...additions].join('\n'),
    })
    toast.success(`已写入 ${additions.length} 个实测备用 selector`)
  }

  function applyPageScanToSelectorHistory() {
    if (!pageScan || pageScan.ok === false) {
      toast.warning('请先扫描当前实例，再写入拾取历史。')
      return
    }
    if (!onAddSelectorHistory) {
      toast.warning('当前页面无法写入元素选择器拾取历史。')
      return
    }
    const items = dynamicCaptureSelectorHistoryFromPageScan(pageScan)
    if (items.length === 0) {
      toast.warning('当前扫描结果没有可写入拾取历史的 selector。')
      return
    }
    onAddSelectorHistory(items)
    toast.success(`已写入 ${items.length} 条拾取历史`)
  }

  function addCaptureField() {
    const index = captureFields.length + 1
    patchConfig({
      captureFields: [
        ...captureFields,
        {
          enabled: true,
          name: `field${index}`,
          selector: '',
          fallbackSelector: '',
          findBy: 'cssSelector',
          source: 'text',
          multiple: false,
          required: false,
        },
      ],
    })
  }

  function patchCaptureField(index: number, patch: WorkflowNodeConfig) {
    patchConfig({ captureFields: captureFields.map((field, fieldIndex) => fieldIndex === index ? { ...field, ...patch } : field) })
  }

  function deleteCaptureField(index: number) {
    patchConfig({ captureFields: captureFields.filter((_, fieldIndex) => fieldIndex !== index) })
  }

  function toggleFieldValueType(index: number, valueType: string) {
    const field = captureFields[index] || {}
    const values = configArray<string>(field.elementValues)
    const nextValues = values.includes(valueType)
      ? values.filter(value => value !== valueType)
      : [...values, valueType]
    patchCaptureField(index, {
      elementValues: nextValues,
      elementValue: nextValues.length === 1 ? nextValues[0] : '',
    })
  }

  function setFieldValueTypes(index: number, rawValue: string) {
    const nextValues = rawValue
      .split(/\r\n|\r|\n|,/)
      .map(item => item.trim())
      .filter(Boolean)
    patchCaptureField(index, {
      elementValues: Array.from(new Set(nextValues)),
      elementValue: nextValues.length === 1 ? nextValues[0] : '',
    })
  }

  return (
    <div className="space-y-4">
      <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] p-3">
        <div className="mb-3 flex flex-wrap items-start justify-between gap-2">
          <div>
            <div className="text-sm font-semibold text-[var(--color-text-primary)]">联动策略</div>
            <div className="mt-1 text-xs text-[var(--color-text-muted)]">点击颜色、尺寸等规格后，等待价格或库存变化，再读取结果字段。</div>
          </div>
          <Badge variant="info">{actionGroups.length} 组 / {captureFields.length} 字段</Badge>
        </div>
        <div className="grid items-end gap-3 md:grid-cols-2 xl:grid-cols-5">
          <FormItem label="点击后等待毫秒">
            <div className="space-y-1">
              <Input type="number" min={0} value={configToText(config.waitAfterActionMs ?? 500)} onChange={event => patchNumber('waitAfterActionMs', event.target.value)} />
              <div className="text-xs leading-4 text-[var(--color-text-muted)]">{millisecondsSummary(config.waitAfterActionMs ?? 500)}</div>
            </div>
          </FormItem>
          <FormItem label="等待变化方式">
            <Select value={waitMode} options={dynamicCaptureWaitModeOptions} onChange={event => patchConfig({ waitForChangeMode: event.target.value })} />
          </FormItem>
          <FormItem label="等待变化超时毫秒">
            <div className="space-y-1">
              <Input type="number" min={0} value={configToText(config.waitForChangeTimeoutMs ?? 3000)} onChange={event => patchNumber('waitForChangeTimeoutMs', event.target.value)} />
              <div className="text-xs leading-4 text-[var(--color-text-muted)]">{millisecondsSummary(config.waitForChangeTimeoutMs ?? 3000)}</div>
            </div>
          </FormItem>
          <FormItem label="要求确认变化">
            <Select value={configToBool(config.requireChangeConfirmation) ? 'true' : 'false'} options={booleanOptions} onChange={event => patchConfig({ requireChangeConfirmation: event.target.value === 'true' })} />
          </FormItem>
          <FormItem label="最大组合数">
            <Input type="number" min={1} value={configToText(config.maxCombinations ?? 200)} onChange={event => patchNumber('maxCombinations', event.target.value)} />
          </FormItem>
        </div>
        {waitNeedsSelector ? (
          <div className="mt-3 grid items-end gap-3 md:grid-cols-[140px_minmax(0,1fr)_minmax(160px,220px)]">
            <FormItem label="变化查找方式">
              <Select value={configToText(config.waitForChangeFindBy || 'cssSelector')} options={selectorFindOptions} onChange={event => patchConfig({ waitForChangeFindBy: event.target.value })} />
            </FormItem>
            <FormItem label="变化检测选择器">
              <Input value={configToText(config.waitForChangeSelector)} placeholder="例如价格区域 selector，留空则固定等待" onChange={event => patchConfig({ waitForChangeSelector: event.target.value })} />
            </FormItem>
            {waitMode === 'attribute-change' ? (
              <FormItem label="变化属性名">
                <Input value={configToText(config.waitForChangeAttribute)} placeholder="href / data-price / class" onChange={event => patchConfig({ waitForChangeAttribute: event.target.value })} />
              </FormItem>
            ) : null}
          </div>
        ) : (
          <div className="mt-3 rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] px-3 py-2 text-xs text-[var(--color-text-muted)]">
            {waitMode === 'url-change' ? 'URL 变化会监听当前详情页地址变化，不需要填写 selector。' : '固定等待只按点击后等待毫秒暂停，不检测页面变化。'}
          </div>
        )}
      </div>

      <DynamicCapturePreviewPanel
        preview={preview}
        pageScan={pageScan}
        runtimeProfileId={runtimeProfileId}
        scanning={scanBusy}
        autoRefresh={pageScanAutoRefresh}
        autoRefreshing={pageScanAutoRefreshing}
        onScan={() => void scanCurrentInstance()}
        onAutoRefreshChange={togglePageScanAutoRefresh}
        onApplyScanOptions={applyPageScanToPreviewOptions}
        onApplyFieldHitSelectors={applyPageScanFieldHitSelectors}
        onAddScanToHistory={applyPageScanToSelectorHistory}
      />

      <div className="space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <div className="text-sm font-semibold text-[var(--color-text-primary)]">规格动作组</div>
            <div className="mt-1 text-xs text-[var(--color-text-muted)]">每组代表一种可点击选项，例如颜色分类、尺寸。多组会自动组合。</div>
          </div>
          <Button type="button" size="sm" variant="secondary" onClick={addActionGroup}>
            <Plus className="h-3.5 w-3.5" />
            添加规格组
          </Button>
        </div>
        {actionGroups.length === 0 ? (
          <div className="rounded-lg border border-dashed border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] px-3 py-4 text-center text-xs text-[var(--color-text-muted)]">
            暂无规格组；如果只读取当前页面字段，可以只添加下方采集字段。
          </div>
        ) : actionGroups.map((group, index) => (
          <div key={index} className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3">
            <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
              <div className="flex min-w-0 items-center gap-2">
                <Badge variant={group.enabled === false ? 'default' : 'success'}>{group.enabled === false ? '禁用' : '启用'}</Badge>
                <span className="truncate text-sm font-medium text-[var(--color-text-primary)]">{configToText(group.name || `规格组 ${index + 1}`)}</span>
              </div>
              <Button type="button" size="sm" variant="ghost" className="text-[var(--color-error)] hover:text-[var(--color-error)]" onClick={() => deleteActionGroup(index)}>
                <Trash2 className="h-3.5 w-3.5" />
                删除
              </Button>
            </div>
            <div className="grid items-end gap-3 md:grid-cols-[92px_minmax(0,1fr)_minmax(0,1fr)]">
              <FormItem label="状态">
                <Select value={group.enabled === false ? 'false' : 'true'} options={booleanOptions} onChange={event => patchActionGroup(index, { enabled: event.target.value === 'true' })} />
              </FormItem>
              <FormItem label="组名称">
                <Input value={configToText(group.name)} placeholder="颜色分类" onChange={event => patchActionGroup(index, { name: event.target.value })} />
              </FormItem>
              <FormItem label="输出字段名">
                <Input value={configToText(group.key || group.dataColumn)} placeholder="color / size" onChange={event => patchActionGroup(index, { key: event.target.value })} />
              </FormItem>
            </div>
            <div className="mt-3 grid items-end gap-3 md:grid-cols-[140px_minmax(0,1fr)]">
              <FormItem label="组查找方式">
                <Select value={configToText(group.groupFindBy || group.findBy || 'cssSelector')} options={selectorFindOptions} onChange={event => patchActionGroup(index, { groupFindBy: event.target.value })} />
              </FormItem>
              <FormItem label="组范围选择器">
                <Input value={configToText(group.groupSelector)} placeholder="可留空表示全页面" onChange={event => patchActionGroup(index, { groupSelector: event.target.value })} />
              </FormItem>
              <FormItem label="选项查找方式">
                <Select value={configToText(group.optionFindBy || group.findBy || 'cssSelector')} options={selectorFindOptions} onChange={event => patchActionGroup(index, { optionFindBy: event.target.value })} />
              </FormItem>
              <FormItem label="选项选择器">
                <Input value={configToText(group.optionSelector || group.selector)} placeholder="规格按钮 selector" onChange={event => patchActionGroup(index, { optionSelector: event.target.value })} />
              </FormItem>
              <FormItem label="选项值属性">
                <Input value={configToText(group.valueAttribute || group.attributeName)} placeholder="title / data-value；留空读取文本" onChange={event => patchActionGroup(index, { valueAttribute: event.target.value })} />
              </FormItem>
              <FormItem label="禁用选项选择器">
                <Input value={configToText(group.disabledSelector)} placeholder='.disabled, [aria-disabled="true"], [data-disabled="true"]' onChange={event => patchActionGroup(index, { disabledSelector: event.target.value })} />
              </FormItem>
              <FormItem label="不可选文本/正则">
                <Input value={configToText(group.disabledTextPattern)} placeholder="售罄|缺货|无货|sold\\s*out" onChange={event => patchActionGroup(index, { disabledTextPattern: event.target.value })} />
              </FormItem>
            </div>
            <div className="mt-3 grid items-end gap-3 md:grid-cols-3">
              <FormItem label="包含隐藏选项">
                <Select value={configToBool(group.includeHidden) ? 'true' : 'false'} options={booleanOptions} onChange={event => patchActionGroup(index, { includeHidden: event.target.value === 'true' })} />
              </FormItem>
              <FormItem label="找不到时允许跳过">
                <Select value={configToBool(group.optional) ? 'true' : 'false'} options={booleanOptions} onChange={event => patchActionGroup(index, { optional: event.target.value === 'true' })} />
              </FormItem>
              <FormItem label="预估选项数">
                <Input type="number" min={0} value={configToText(group.previewOptionCount || group.estimatedOptionCount || group.optionCount)} placeholder="例如 6" onChange={event => patchActionGroup(index, { previewOptionCount: event.target.value === '' ? '' : Number(event.target.value) })} />
              </FormItem>
            </div>
            <FormItem label="预览选项值" className="mt-3" hint="每行或逗号分隔一个值；用于运行前组合预览，不影响真实页面采集。">
              <Textarea
                rows={2}
                value={configToText(group.previewOptions || group.sampleOptions || group.exampleOptions)}
                placeholder={'红色\n蓝色\nM\nL'}
                onChange={event => patchActionGroup(index, { previewOptions: event.target.value })}
              />
            </FormItem>
          </div>
        ))}
      </div>

      <div className="space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <div className="text-sm font-semibold text-[var(--color-text-primary)]">采集字段</div>
            <div className="mt-1 text-xs text-[var(--color-text-muted)]">每次规格组合点击完成后读取这些字段，例如价格、库存、图片、SKU ID。</div>
          </div>
          <Button type="button" size="sm" variant="secondary" onClick={addCaptureField}>
            <Plus className="h-3.5 w-3.5" />
            添加字段
          </Button>
        </div>
        {captureFields.length === 0 ? (
          <div className="rounded-lg border border-dashed border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] px-3 py-4 text-center text-xs text-[var(--color-text-muted)]">
            暂无采集字段；至少添加价格或库存字段才能形成可导出的 SKU 行。
          </div>
        ) : captureFields.map((field, index) => {
          const source = configToText(field.source || field.type || 'text')
          const attributeLike = source === 'attribute' || source === 'element' || source === 'html'
          const valueTypes = configArray<string>(field.elementValues)
          const outputName = configToText(field.dataColumn || field.name || field.key || `field${index + 1}`)
          const outputShape = attributeLike && (valueTypes.length > 1 || configToBool(field.multiple) || configToBool(field.elementMultiple))
            ? `${outputName}: []`
            : `${outputName}: "..."`;
          return (
            <div key={index} className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3">
              <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
                <div className="flex min-w-0 items-center gap-2">
                  <Badge variant={field.enabled === false ? 'default' : 'success'}>{field.enabled === false ? '禁用' : '启用'}</Badge>
                  <span className="truncate text-sm font-medium text-[var(--color-text-primary)]">{outputName}</span>
                  <span className="rounded-md bg-[var(--color-bg-secondary)] px-2 py-1 font-mono text-[11px] text-[var(--color-text-muted)]">{outputShape}</span>
                </div>
                <Button type="button" size="sm" variant="ghost" className="text-[var(--color-error)] hover:text-[var(--color-error)]" onClick={() => deleteCaptureField(index)}>
                  <Trash2 className="h-3.5 w-3.5" />
                  删除
                </Button>
              </div>
              <div className="grid items-end gap-3 md:grid-cols-[92px_minmax(0,1fr)_140px]">
                <FormItem label="状态">
                  <Select value={field.enabled === false ? 'false' : 'true'} options={booleanOptions} onChange={event => patchCaptureField(index, { enabled: event.target.value === 'true' })} />
                </FormItem>
                <FormItem label="输出字段名">
                  <Input value={configToText(field.name || field.dataColumn || field.key)} placeholder="price / stock" onChange={event => patchCaptureField(index, { name: event.target.value })} />
                </FormItem>
                <FormItem label="来源">
                  <Select value={source} options={dynamicCaptureFieldSourceOptions} onChange={event => patchCaptureField(index, { source: event.target.value })} />
                </FormItem>
              </div>
              <div className="mt-3 grid items-end gap-3 md:grid-cols-[140px_minmax(0,1fr)]">
                <FormItem label="查找方式">
                  <Select value={configToText(field.findBy || 'cssSelector')} options={selectorFindOptions} onChange={event => patchCaptureField(index, { findBy: event.target.value })} />
                </FormItem>
                <FormItem label="字段选择器">
                  <Input value={configToText(field.selector || field.relativeSelector)} placeholder="字段所在元素 selector，留空读取页面根元素" onChange={event => patchCaptureField(index, { selector: event.target.value })} />
                </FormItem>
              </div>
              <FormItem label="备用选择器" className="mt-3" hint="主选择器没有命中时按行依次尝试；适合价格、库存等多套 DOM。">
                <Textarea
                  rows={3}
                  value={configToText(field.fallbackSelector)}
                  placeholder={'[class*="Price"]\n.price, [data-price]'}
                  onChange={event => patchCaptureField(index, { fallbackSelector: event.target.value })}
                />
              </FormItem>
              {attributeLike ? (
                <div className="mt-3 space-y-3 rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] p-3">
                  <div className="grid items-end gap-3 md:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
                    <FormItem label="下级 CSS 选择器">
                      <Input value={configToText(field.attributeChildSelector || field.childSelector)} placeholder="例如 a、img、nobr a:nth-of-type(1)，可留空" onChange={event => patchCaptureField(index, { attributeChildSelector: event.target.value })} />
                    </FormItem>
                    <FormItem label="自定义属性名">
                      <Input value={configToText(field.attributeName || field.attribute)} placeholder="data-price；取值数组为空时生效" onChange={event => patchCaptureField(index, { attributeName: event.target.value })} />
                    </FormItem>
                  </div>
                  <FormItem label="取值内容（可多选）" hint="多选后输出数组；再次点击已选项会取消。">
                    <div className="flex flex-wrap gap-2">
                      {dynamicCaptureValueTypeOptions.map(option => {
                        const selected = valueTypes.includes(option.value)
                        return (
                          <button
                            key={option.value}
                            type="button"
                            className={[
                              'rounded-md border px-2 py-1 text-xs transition-colors',
                              selected
                                ? 'border-[var(--color-accent)] bg-[var(--color-accent-muted)] text-[var(--color-accent)]'
                                : 'border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] text-[var(--color-text-secondary)] hover:bg-[var(--color-bg-muted)]',
                            ].join(' ')}
                            onClick={() => toggleFieldValueType(index, option.value)}
                          >
                            {option.label}
                          </button>
                        )
                      })}
                    </div>
                  </FormItem>
                  <FormItem label="取值数组源码" hint="每行一个，可写 attr:data-id、child:a|attr:href 等高级表达式。">
                    <Textarea rows={3} value={valueTypes.join('\n')} onChange={event => setFieldValueTypes(index, event.target.value)} />
                  </FormItem>
                </div>
              ) : null}
              <div className="mt-3 grid items-end gap-3 md:grid-cols-2">
                <FormItem label="匹配多个">
                  <Select value={configToBool(field.multiple || field.elementMultiple) ? 'true' : 'false'} options={booleanOptions} onChange={event => patchCaptureField(index, { multiple: event.target.value === 'true', elementMultiple: event.target.value === 'true' })} />
                </FormItem>
                <FormItem label="必填">
                  <Select value={configToBool(field.required) ? 'true' : 'false'} options={booleanOptions} onChange={event => patchCaptureField(index, { required: event.target.value === 'true' })} />
                </FormItem>
              </div>
            </div>
          )
        })}
      </div>
    </div>
  )
}
