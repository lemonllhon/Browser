import { useEffect, useState } from 'react'
import { MousePointer2, Plus, Save, Table2, Trash2 } from 'lucide-react'
import { Badge, Button, Input } from '../../../../../../shared/components'
import { RpaSelect as Select } from '../../ui/RpaSelect'
import type { ProtoRpaElementSelectorResult } from '../../../../../../shared/backend/client'
import { clickModeOptions } from '../../editor/configFieldsModel'
import {
  defaultMultiClickStep,
  millisecondsSummary,
  selectorCandidateKind,
  selectorFindOptions,
} from '../../editor/fieldModel'
import {
  configArray,
  configToText,
  isPlainObject,
  numberFromUnknown,
  recordFromUnknown,
  stringFromUnknown,
} from '../../model/configValue'
import { makeShortID } from '../../model/ids'
import type { WorkflowNode, WorkflowNodeConfig } from '../../model/types'
import {
  attributeNodeConfiguredElementValues,
  defaultSelectorElementValues,
  normalizeSelectorElementValues,
  selectorElementValueFallbackLabel,
  selectorElementValueOptions,
  selectorElementValuePreview,
} from '../attributeModel'
import {
  selectorRecommendedClickableCandidate,
  selectorResultLooksClickable,
  selectorResultRequiresCoordinateClick,
} from '../targetModel'
import { hasNonPlaceholderSelector, selectorKindText } from '../viewModel'
import { SelectorAttributeValuePicker } from './SelectorPrimitives'

function SelectorClickElementPanel({
  selectedNode,
  result,
  selectorActive,
  busy,
  onPickSingle,
  onPickListItem,
  onPickClickTarget,
  onUsePickedAsSingle,
  onUsePickedAsListItem,
  onUsePickedAsClickTarget,
  onUsePickedAsMultiClick,
  onUpdateMultiClickSteps,
}: {
  selectedNode: WorkflowNode
  result: ProtoRpaElementSelectorResult | null
  selectorActive: boolean
  busy: boolean
  onPickSingle: () => void
  onPickListItem: () => void
  onPickClickTarget: () => void
  onUsePickedAsSingle: () => void | Promise<void>
  onUsePickedAsListItem: () => void | Promise<void>
  onUsePickedAsClickTarget: () => void | Promise<void>
  onUsePickedAsMultiClick: () => void | Promise<void>
  onUpdateMultiClickSteps: (steps: WorkflowNodeConfig[]) => void
}) {
  const clickMode = configToText(selectedNode.config.clickMode || 'single') || 'single'
  const clickModeLabel = clickModeOptions.find(option => option.value === clickMode)?.label || '单元素点击'
  const singleSelector = stringFromUnknown(selectedNode.config.selector)
  const itemSelector = stringFromUnknown(selectedNode.config.itemSelector)
  const itemFindBy = selectorCandidateKind(stringFromUnknown(selectedNode.config.itemFindBy) || 'cssSelector')
  const targetSelector = stringFromUnknown(selectedNode.config.targetSelector)
  const targetFindBy = selectorCandidateKind(stringFromUnknown(selectedNode.config.targetFindBy) || 'cssSelector')
  const hasListItemSelector = hasNonPlaceholderSelector(itemSelector)
  const canPickSingle = clickMode !== 'collect-targets'
  const listPickerDisabled = ['single', 'multi-clicks', 'long-press'].includes(clickMode)
  const canPickClickTarget = !listPickerDisabled && (!hasListItemSelector || itemFindBy === 'cssSelector') && (clickMode !== 'collect-targets' || hasListItemSelector)
  const multiClickSteps = configArray<unknown>(selectedNode.config.multiClicks).map(item => isPlainObject(item) ? { ...defaultMultiClickStep, ...item } : { ...defaultMultiClickStep })
  const pickedLooksClickable = result ? selectorResultLooksClickable(result) : false
  const coordinateClick = result ? selectorResultRequiresCoordinateClick(result) : false
  const clickableProxy = result && !coordinateClick ? selectorRecommendedClickableCandidate(result) : null
  const proxyDistance = numberFromUnknown(clickableProxy?.distance, 0)

  function updateMultiClickStep(index: number, key: string, value: unknown) {
    onUpdateMultiClickSteps(multiClickSteps.map((step, stepIndex) => stepIndex === index ? { ...step, [key]: value } : step))
  }

  function deleteMultiClickStep(index: number) {
    onUpdateMultiClickSteps(multiClickSteps.filter((_, stepIndex) => stepIndex !== index))
  }

  function addEmptyMultiClickStep() {
    onUpdateMultiClickSteps([...multiClickSteps, { ...defaultMultiClickStep, id: makeShortID('multi-click'), label: `点击步骤 ${multiClickSteps.length + 1}` }])
  }
  const proxyReason = stringFromUnknown(clickableProxy?.reason)
  const proxyText = stringFromUnknown(clickableProxy?.text)

  return (
    <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] p-4">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <div className="text-sm font-semibold text-[var(--color-text-primary)]">点击元素拾取配置</div>
          <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">单个点击写入主选择器；列表点击可先识别列表项，也可直接拾取电商详情链接自动生成对象池。</div>
        </div>
        <Badge variant={clickMode === 'collect-targets' ? 'info' : clickMode === 'long-press' ? 'warning' : 'default'}>{clickModeLabel}</Badge>
      </div>

      <div className="mt-4 grid gap-3 lg:grid-cols-3">
        <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3">
          <div className="flex items-center justify-between gap-2">
            <div className="text-xs font-medium text-[var(--color-text-secondary)]">{clickMode === 'long-press' ? '持续按压目标' : '单个点击元素'}</div>
            <Badge variant={singleSelector ? 'success' : 'warning'}>{singleSelector ? '已配置' : '未配置'}</Badge>
          </div>
          <Input className="mt-2" value={singleSelector} readOnly placeholder="selector" />
          <div className="mt-3 flex flex-wrap items-center gap-2">
            <Button size="sm" variant="secondary" onClick={onPickSingle} disabled={busy || selectorActive || !canPickSingle} title={canPickSingle ? '拾取单个点击元素' : '采集点击对象模式请先拾取列表项'}>
              <MousePointer2 className="h-3.5 w-3.5" />
              {clickMode === 'multi-clicks' ? '开始拾取' : clickMode === 'long-press' ? '持续按压拾取' : '单个点击拾取'}
            </Button>
            <Button size="sm" variant="ghost" onClick={() => void (clickMode === 'multi-clicks' ? onUsePickedAsMultiClick() : onUsePickedAsSingle())} disabled={busy || !canPickSingle}>
              {clickMode === 'multi-clicks' ? '回填为下一步' : clickMode === 'long-press' ? '回填持续按压目标' : coordinateClick ? '回填验证组件' : '回填当前拾取'}
            </Button>
          </div>
        </div>

        <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3">
          <div className="flex items-center justify-between gap-2">
            <div className="text-xs font-medium text-[var(--color-text-secondary)]">列表项范围</div>
            <Badge variant={hasListItemSelector ? 'success' : 'warning'}>{hasListItemSelector ? selectorKindText(itemFindBy) : '可选'}</Badge>
          </div>
          <Input className="mt-2" value={itemSelector} readOnly placeholder="列表项 selector，例如 .item-card" />
          <div className="mt-3 flex flex-wrap items-center gap-2">
            <Button size="sm" variant="secondary" onClick={onPickListItem} disabled={busy || selectorActive || listPickerDisabled} title={listPickerDisabled ? '单元素点击和多元素点击请使用“开始拾取”' : '识别列表项'}>
              <Table2 className="h-3.5 w-3.5" />
              识别列表项
            </Button>
            <Button size="sm" variant="ghost" onClick={() => void onUsePickedAsListItem()} disabled={busy || listPickerDisabled}>
              当前拾取作为列表项
            </Button>
          </div>
        </div>

        <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3">
          <div className="flex items-center justify-between gap-2">
            <div className="text-xs font-medium text-[var(--color-text-secondary)]">列表内点击目标</div>
            <Badge variant={targetSelector ? 'success' : 'warning'}>{targetSelector ? selectorKindText(targetFindBy) : '未配置'}</Badge>
          </div>
          <Input className="mt-2" value={targetSelector} readOnly placeholder="相对 selector，或电商详情链接泛化 selector" />
          <div className="mt-3 flex flex-wrap items-center gap-2">
            <Button
              size="sm"
              variant="secondary"
              onClick={onPickClickTarget}
              disabled={busy || selectorActive || !canPickClickTarget}
              title={listPickerDisabled ? '单元素点击和多元素点击请使用“开始拾取”后回填' : canPickClickTarget ? (hasListItemSelector ? '在列表范围内选择可点击元素' : '直接拾取可点击元素，运行时会自动推断外层列表项') : 'XPath 列表范围不能用于页面可视化字段识别，可直接普通拾取后回填'}
            >
              <MousePointer2 className="h-3.5 w-3.5" />
              识别点击目标
            </Button>
            <Button size="sm" variant="ghost" onClick={() => void onUsePickedAsClickTarget()} disabled={busy || !canPickClickTarget}>
              当前拾取作为点击目标
            </Button>
          </div>
        </div>
      </div>

      {clickMode === 'multi-clicks' ? (
        <div className="mt-3 rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div>
              <div className="text-sm font-semibold text-[var(--color-text-primary)]">多元素点击步骤</div>
              <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">点击上方“开始拾取”，每拾取一个元素后点击“回填当前拾取”，即可继续添加下一步。</div>
            </div>
            <Button size="sm" variant="secondary" onClick={() => void onUsePickedAsMultiClick()} disabled={busy || !result} title={result ? '把当前拾取添加为下一个点击步骤' : '请先开始拾取一个元素'}>
              <MousePointer2 className="h-3.5 w-3.5" />
              回填当前拾取为下一步
            </Button>
          </div>
          <div className="mt-3 space-y-2">
            {multiClickSteps.length === 0 ? (
              <div className="rounded-md border border-dashed border-[var(--color-border-default)] px-3 py-3 text-center text-xs text-[var(--color-text-muted)]">还没有点击步骤</div>
            ) : multiClickSteps.map((step, index) => (
              <div key={configToText(step.id) || index} className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-2">
                <div className="flex items-center gap-2">
                  <Badge variant="info">{index + 1}</Badge>
                  <Input className="h-8 min-w-0 flex-1" value={configToText(step.selector)} readOnly placeholder="selector" title={configToText(step.selector)} />
                  <Button size="sm" variant="ghost" className="text-[var(--color-error)] hover:text-[var(--color-error)]" onClick={() => deleteMultiClickStep(index)} title="删除此步骤">
                    <Trash2 className="h-3.5 w-3.5" />
                  </Button>
                </div>
                <div className="mt-2 grid gap-2 sm:grid-cols-3">
                  <Input value={configToText(step.label)} placeholder="步骤名称" onChange={event => updateMultiClickStep(index, 'label', event.target.value)} />
                  <Select value={selectorCandidateKind(configToText(step.findBy) || 'cssSelector')} onChange={event => updateMultiClickStep(index, 'findBy', event.target.value)} options={selectorFindOptions} />
                  <div className="space-y-1">
                    <Input type="number" min={0} max={600000} value={configToText(step.delayMs)} placeholder="点击后等待毫秒" onChange={event => updateMultiClickStep(index, 'delayMs', Math.max(0, Number(event.target.value) || 0))} />
                    <div className="text-xs leading-4 text-[var(--color-text-muted)]">{millisecondsSummary(step.delayMs)}</div>
                  </div>
                </div>
              </div>
            ))}
          </div>
          <Button size="sm" variant="ghost" className="mt-3" onClick={addEmptyMultiClickStep}>
            <Plus className="h-3.5 w-3.5" />
            添加空白步骤
          </Button>
        </div>
      ) : null}

      <div className="mt-3 rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] px-3 py-2 text-xs leading-5 text-[var(--color-text-muted)]">
        {result ? (
          coordinateClick
            ? '已识别为需要坐标点击的验证组件（可能位于跨域 iframe 或 closed Shadow DOM）。回填后每次运行都会重新查找当前验证框并按当前尺寸计算点击位置，不会保存易变化的内部 iframe；验证码挑战仍由页面和用户完成。'
            : proxyDistance > 0
            ? `当前拾取元素本身不一定可点击，已识别父级点击代理：${proxyReason || '可点击元素'}${proxyText ? ` · ${proxyText.slice(0, 48)}` : ''}。回填时会优先使用该代理。`
            : pickedLooksClickable ? '当前拾取结果看起来是可点击元素，可回填为单个点击或列表点击目标。' : '当前拾取结果不是标准 a/button/role=button；如果页面用 div 绑定点击事件也可以回填，但建议试运行确认。'
        ) : (
          '列表点击对象运行时会采集可点击目标，写入点击对象池，再由 loop-targets 节点逐个点击详情。'
        )}
      </div>
    </div>
  )
}

function SelectorAttributeValuePanel({
  selectedNode,
  result,
  busy,
  onPickElement,
  onApplyToNode,
}: {
  selectedNode: WorkflowNode
  result: ProtoRpaElementSelectorResult | null
  busy: boolean
  onPickElement: () => void
  onApplyToNode: (elementValues: string[]) => void | Promise<void>
}) {
  const configuredPreview = recordFromUnknown(selectedNode.config.attributePreview)
  const attributes = result?.attributes || configuredPreview
  const configuredElementValuesKey = JSON.stringify(configArray<string>(selectedNode.config.elementValues))
  const configuredElementValue = stringFromUnknown(selectedNode.config.elementValue)
  const configuredAttributeName = stringFromUnknown(selectedNode.config.attributeName)
  const configuredValues = attributeNodeConfiguredElementValues(selectedNode, attributes)
  const [elementValues, setElementValues] = useState<string[]>(() => configuredValues.length ? configuredValues : defaultSelectorElementValues(result))
  const selector = stringFromUnknown(selectedNode.config.selector)
  const findBy = selectorCandidateKind(stringFromUnknown(selectedNode.config.findBy) || 'cssSelector')
  const options = selectorElementValueOptions(attributes, elementValues, result)
  const selectedOptions = elementValues.map(value => {
    const option = options.find(item => item.value === value)
    return {
      value,
      label: option?.label || selectorElementValueFallbackLabel(value),
      preview: option?.preview || selectorElementValuePreview(value, attributes, result),
    }
  })

  useEffect(() => {
    const nextConfigured = attributeNodeConfiguredElementValues(selectedNode, result?.attributes || configuredPreview)
    setElementValues(nextConfigured.length ? nextConfigured : defaultSelectorElementValues(result))
  }, [configuredAttributeName, configuredElementValue, configuredElementValuesKey, result?.cssSelector, result?.xpath, selectedNode.id])

  return (
    <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] p-4">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <div className="text-sm font-semibold text-[var(--color-text-primary)]">属性值拾取配置</div>
          <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">选择要读取的文本、属性、HTML、完整元素对象，或当前元素内部任意下级标签的属性内容。</div>
        </div>
        <Badge variant={selector ? 'success' : 'warning'}>{selector ? selectorKindText(findBy) : '未配置'}</Badge>
      </div>

      <div className="mt-4 grid gap-3 lg:grid-cols-[minmax(0,1fr)_minmax(0,1.25fr)]">
        <div className="space-y-3 rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3">
          <div>
            <div className="text-xs font-medium text-[var(--color-text-secondary)]">属性元素选择器</div>
            <Input className="mt-2" value={selector} readOnly placeholder="拾取后写入 selector" />
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <Button size="sm" variant="secondary" onClick={onPickElement} disabled={busy}>
              <MousePointer2 className="h-3.5 w-3.5" />
              拾取属性元素
            </Button>
            <Button size="sm" variant="primary" onClick={() => void onApplyToNode(elementValues)} disabled={busy || elementValues.length === 0}>
              <Save className="h-3.5 w-3.5" />
              回填属性值到节点
            </Button>
          </div>
          <div className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] px-3 py-2 text-xs leading-5 text-[var(--color-text-muted)]">
            回填后会设置为读取动作，并写入 `elementValues`。多选属性会按数组输出；选择下级标签候选时会在运行时从当前元素内部继续查找。
          </div>
        </div>

        <div className="space-y-3 rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3">
          <div>
            <div className="text-xs font-medium text-[var(--color-text-secondary)]">属性内容</div>
            <div className="mt-1 text-[11px] text-[var(--color-text-muted)]">再次点击已选项可取消；点击外部会自动收起。预览值来自当前拾取元素。</div>
          </div>
          <SelectorAttributeValuePicker
            options={options}
            values={elementValues}
            onChange={values => setElementValues(normalizeSelectorElementValues(values, attributes))}
          />
          <div className="max-h-52 space-y-2 overflow-auto rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-2">
            {selectedOptions.length === 0 ? (
              <div className="px-1 py-2 text-xs text-[var(--color-text-muted)]">请选择至少一个属性内容。</div>
            ) : selectedOptions.map(option => (
              <div key={option.value} className="rounded border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] px-2 py-1.5">
                <div className="truncate text-xs font-medium text-[var(--color-text-secondary)]" title={option.label}>{option.label}</div>
                <div className="mt-0.5 truncate text-[11px] text-[var(--color-text-muted)]" title={option.preview || '无预览值'}>
                  {option.preview || '无预览值'}
                </div>
              </div>
            ))}
          </div>
        </div>
      </div>
    </div>
  )
}

export { SelectorAttributeValuePanel, SelectorClickElementPanel }
