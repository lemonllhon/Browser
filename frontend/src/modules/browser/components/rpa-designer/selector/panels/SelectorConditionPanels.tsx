import { useEffect, useState } from 'react'
import { MousePointer2, Save } from 'lucide-react'
import { Badge, Button, FormItem, Input } from '../../../../../../shared/components'
import { RpaSelect as Select } from '../../ui/RpaSelect'
import type { ProtoRpaElementSelectorResult } from '../../../../../../shared/backend/client'
import { booleanOptions, millisecondsSummary, selectorCandidateKind } from '../../editor/fieldModel'
import {
  configArray,
  configToBool,
  numberFromUnknown,
  recordFromUnknown,
  stringFromUnknown,
} from '../../model/configValue'
import type { WorkflowNode, WorkflowNodeConfig } from '../../model/types'
import {
  selectorAttributeNameOptions,
  selectorElementExistsMatchCount,
  selectorElementExistsModeFromConfig,
  selectorElementExistsModeLabel,
  selectorElementExistsPreview,
  selectorFirstMeaningfulAttributeName,
} from '../conditionModel'
import type { SelectorElementExistsMode } from '../types'
import { selectorKindText } from '../viewModel'
import { SelectorInfoTile } from './SelectorPrimitives'

function SelectorConditionsPanel({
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
  onApplyToNode: (patch: WorkflowNodeConfig) => void | Promise<void>
}) {
  const configuredPreview = recordFromUnknown(selectedNode.config.selectorConditionPreview)
  const preview = result ? selectorElementExistsPreview(result) : configuredPreview
  const attributes = result?.attributes || recordFromUnknown(preview.attributes)
  const [mode, setMode] = useState<SelectorElementExistsMode>(selectorElementExistsModeFromConfig(selectedNode.config.selectorConditionMode || 'exists'))
  const [insertMode, setInsertMode] = useState(stringFromUnknown(selectedNode.config.conditionInsertMode) || 'append-first')
  const [expectedText, setExpectedText] = useState(stringFromUnknown(selectedNode.config.selectorConditionExpectedText))
  const [textCompare, setTextCompare] = useState(stringFromUnknown(selectedNode.config.selectorConditionTextCompare) || 'contains')
  const [attributeName, setAttributeName] = useState(stringFromUnknown(selectedNode.config.selectorConditionAttributeName))
  const [expectedValue, setExpectedValue] = useState(stringFromUnknown(selectedNode.config.selectorConditionExpectedValue))
  const [attributeCompare, setAttributeCompare] = useState(stringFromUnknown(selectedNode.config.selectorConditionAttributeCompare) || 'equals')
  const [minCount, setMinCount] = useState(String(numberFromUnknown(selectedNode.config.selectorConditionMinCount, 1)))
  const lastPick = recordFromUnknown(selectedNode.config.lastSelectorPick)
  const selector = result?.cssSelector || result?.xpath || stringFromUnknown(lastPick.selector)
  const findBy = selectorCandidateKind(result?.cssSelector ? 'cssSelector' : result?.xpath ? 'xpath' : stringFromUnknown(lastPick.findBy) || 'cssSelector')
  const matchCount = selectorElementExistsMatchCount(result) || numberFromUnknown(preview.count, 0)
  const attributeOptions = selectorAttributeNameOptions(attributes, attributeName)
  const pathCount = configArray<unknown>(selectedNode.config.conditions).length

  useEffect(() => {
    setMode(selectorElementExistsModeFromConfig(selectedNode.config.selectorConditionMode || 'exists'))
    setInsertMode(stringFromUnknown(selectedNode.config.conditionInsertMode) || 'append-first')
    setExpectedText(stringFromUnknown(selectedNode.config.selectorConditionExpectedText) || stringFromUnknown(result?.text))
    setTextCompare(stringFromUnknown(selectedNode.config.selectorConditionTextCompare) || 'contains')
    const firstAttribute = selectorFirstMeaningfulAttributeName(attributes)
    setAttributeName(stringFromUnknown(selectedNode.config.selectorConditionAttributeName) || firstAttribute)
    setExpectedValue(stringFromUnknown(selectedNode.config.selectorConditionExpectedValue || (firstAttribute ? attributes[firstAttribute] : '')))
    setAttributeCompare(stringFromUnknown(selectedNode.config.selectorConditionAttributeCompare) || 'equals')
    setMinCount(String(numberFromUnknown(selectedNode.config.selectorConditionMinCount, Math.max(1, matchCount || 1))))
  }, [selectedNode.id, result?.cssSelector, result?.xpath])

  const applyPatch: WorkflowNodeConfig = {
    conditionMode: mode,
    existsMode: mode,
    conditionInsertMode: insertMode,
    expectedText,
    textCompare,
    attributeName,
    expectedValue,
    attributeCompare,
    minCount,
    selectorConditionExpectedText: expectedText,
    selectorConditionTextCompare: textCompare,
    selectorConditionAttributeName: attributeName,
    selectorConditionExpectedValue: expectedValue,
    selectorConditionAttributeCompare: attributeCompare,
    selectorConditionMinCount: minCount,
  }

  return (
    <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] p-4">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <div className="text-sm font-semibold text-[var(--color-text-primary)]">条件节点元素拾取配置</div>
          <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">把当前页面元素生成条件项；条件成立走真分支，不成立走假分支。</div>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Badge variant={selector ? 'success' : 'warning'}>{selector ? selectorKindText(findBy) : '未拾取'}</Badge>
          <Badge variant="info">{pathCount} 条路径</Badge>
        </div>
      </div>

      <div className="mt-4 grid gap-3 xl:grid-cols-[minmax(0,0.9fr)_minmax(0,1.1fr)]">
        <div className="space-y-3 rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3">
          <SelectorInfoTile label="当前 selector" value={selector || '-'} />
          <div className="grid gap-2 text-xs sm:grid-cols-2">
            <SelectorInfoTile label="标签" value={stringFromUnknown(preview.tagName) || stringFromUnknown(result?.tagName) || '-'} />
            <SelectorInfoTile label="匹配数量" value={String(matchCount || '-')} />
            <SelectorInfoTile label="可见性" value={configToBool(preview.visible) ? '可见' : '待运行确认'} />
            <SelectorInfoTile label="文本" value={stringFromUnknown(preview.text) || stringFromUnknown(result?.text) || '-'} />
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <Button size="sm" variant="secondary" onClick={onPickElement} disabled={busy}>
              <MousePointer2 className="h-3.5 w-3.5" />
              拾取条件元素
            </Button>
            <Button size="sm" variant="primary" onClick={() => void onApplyToNode(applyPatch)} disabled={busy}>
              <Save className="h-3.5 w-3.5" />
              写入条件构建器
            </Button>
          </div>
          <div className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] px-3 py-2 text-xs leading-5 text-[var(--color-text-muted)]">
            写入后仍可在右侧“条件构建器”继续编辑。文本、属性和数量判断会生成可执行比较条件。
          </div>
        </div>

        <div className="space-y-3 rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3">
          <div className="grid gap-3 md:grid-cols-2">
            <FormItem label="条件类型">
              <Select
                value={mode}
                onChange={event => setMode(selectorElementExistsModeFromConfig(event.target.value))}
                options={[
                  { value: 'exists', label: '元素存在' },
                  { value: 'visible', label: '元素可见' },
                  { value: 'text-contains', label: '文本匹配' },
                  { value: 'attribute-equals', label: '属性匹配' },
                  { value: 'count-gte', label: '数量大于等于' },
                ]}
              />
            </FormItem>
            <FormItem label="写入方式">
              <Select
                value={insertMode}
                onChange={event => setInsertMode(event.target.value)}
                options={[
                  { value: 'append-first', label: '追加到第一条路径' },
                  { value: 'new-path', label: '新建条件路径' },
                  { value: 'replace', label: '替换现有条件' },
                ]}
              />
            </FormItem>
          </div>

          {mode === 'text-contains' ? (
            <div className="grid gap-3 md:grid-cols-2">
              <FormItem label="期望文本">
                <Input value={expectedText} onChange={event => setExpectedText(event.target.value)} placeholder="包含的文本或正则" />
              </FormItem>
              <FormItem label="文本比较">
                <Select
                  value={textCompare}
                  onChange={event => setTextCompare(event.target.value)}
                  options={[
                    { value: 'contains', label: '包含' },
                    { value: 'contains-i', label: '包含（忽略大小写）' },
                    { value: 'equals', label: '等于' },
                    { value: 'equals-i', label: '等于（忽略大小写）' },
                    { value: 'regex', label: '正则匹配' },
                  ]}
                />
              </FormItem>
            </div>
          ) : mode === 'attribute-equals' ? (
            <div className="grid gap-3 md:grid-cols-2">
              <FormItem label="属性名">
                <Select value={attributeName} onChange={event => {
                  const nextName = event.target.value
                  setAttributeName(nextName)
                  setExpectedValue(stringFromUnknown(attributes[nextName]))
                }} options={attributeOptions.length > 0 ? attributeOptions : [{ value: attributeName || 'href', label: attributeName || 'href' }]} />
              </FormItem>
              <FormItem label="期望属性值">
                <Input value={expectedValue} onChange={event => setExpectedValue(event.target.value)} placeholder="属性值" />
              </FormItem>
              <FormItem label="属性比较">
                <Select
                  value={attributeCompare}
                  onChange={event => setAttributeCompare(event.target.value)}
                  options={[
                    { value: 'equals', label: '等于' },
                    { value: 'contains', label: '包含' },
                    { value: 'contains-i', label: '包含（忽略大小写）' },
                    { value: 'regex', label: '正则匹配' },
                  ]}
                />
              </FormItem>
            </div>
          ) : mode === 'count-gte' ? (
            <FormItem label="最少匹配数量">
              <Input type="number" min={1} value={minCount} onChange={event => setMinCount(event.target.value)} />
            </FormItem>
          ) : (
            <div className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] px-3 py-2 text-xs leading-5 text-[var(--color-text-muted)]">
              {mode === 'visible' ? '运行时会判断元素存在且 display/visibility/opacity/尺寸可见。' : '运行时只判断该 selector 至少能找到一个元素。'}
            </div>
          )}
        </div>
      </div>
    </div>
  )
}

function SelectorWhileLoopPanel({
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
  onApplyToNode: (patch: WorkflowNodeConfig) => void | Promise<void>
}) {
  const configuredPreview = recordFromUnknown(selectedNode.config.selectorConditionPreview)
  const preview = result ? selectorElementExistsPreview(result) : configuredPreview
  const attributes = result?.attributes || recordFromUnknown(preview.attributes)
  const [mode, setMode] = useState<SelectorElementExistsMode>(selectorElementExistsModeFromConfig(selectedNode.config.selectorConditionMode || 'exists'))
  const [insertMode, setInsertMode] = useState(stringFromUnknown(selectedNode.config.conditionInsertMode) || 'append-first')
  const [expectedText, setExpectedText] = useState(stringFromUnknown(selectedNode.config.selectorConditionExpectedText))
  const [textCompare, setTextCompare] = useState(stringFromUnknown(selectedNode.config.selectorConditionTextCompare) || 'contains')
  const [attributeName, setAttributeName] = useState(stringFromUnknown(selectedNode.config.selectorConditionAttributeName))
  const [expectedValue, setExpectedValue] = useState(stringFromUnknown(selectedNode.config.selectorConditionExpectedValue))
  const [attributeCompare, setAttributeCompare] = useState(stringFromUnknown(selectedNode.config.selectorConditionAttributeCompare) || 'equals')
  const [minCount, setMinCount] = useState(String(numberFromUnknown(selectedNode.config.selectorConditionMinCount, 1)))
  const lastPick = recordFromUnknown(selectedNode.config.lastSelectorPick)
  const selector = result?.cssSelector || result?.xpath || stringFromUnknown(lastPick.selector)
  const findBy = selectorCandidateKind(result?.cssSelector ? 'cssSelector' : result?.xpath ? 'xpath' : stringFromUnknown(lastPick.findBy) || 'cssSelector')
  const matchCount = selectorElementExistsMatchCount(result) || numberFromUnknown(preview.count, 0)
  const attributeOptions = selectorAttributeNameOptions(attributes, attributeName)
  const groupCount = configArray<unknown>(selectedNode.config.conditions).length

  useEffect(() => {
    setMode(selectorElementExistsModeFromConfig(selectedNode.config.selectorConditionMode || 'exists'))
    setInsertMode(stringFromUnknown(selectedNode.config.conditionInsertMode) || 'append-first')
    setExpectedText(stringFromUnknown(selectedNode.config.selectorConditionExpectedText) || stringFromUnknown(result?.text))
    setTextCompare(stringFromUnknown(selectedNode.config.selectorConditionTextCompare) || 'contains')
    const firstAttribute = selectorFirstMeaningfulAttributeName(attributes)
    setAttributeName(stringFromUnknown(selectedNode.config.selectorConditionAttributeName) || firstAttribute)
    setExpectedValue(stringFromUnknown(selectedNode.config.selectorConditionExpectedValue || (firstAttribute ? attributes[firstAttribute] : '')))
    setAttributeCompare(stringFromUnknown(selectedNode.config.selectorConditionAttributeCompare) || 'equals')
    setMinCount(String(numberFromUnknown(selectedNode.config.selectorConditionMinCount, Math.max(1, matchCount || 1))))
  }, [selectedNode.id, result?.cssSelector, result?.xpath])

  const applyPatch: WorkflowNodeConfig = {
    conditionMode: mode,
    existsMode: mode,
    conditionInsertMode: insertMode,
    expectedText,
    textCompare,
    attributeName,
    expectedValue,
    attributeCompare,
    minCount,
    selectorConditionExpectedText: expectedText,
    selectorConditionTextCompare: textCompare,
    selectorConditionAttributeName: attributeName,
    selectorConditionExpectedValue: expectedValue,
    selectorConditionAttributeCompare: attributeCompare,
    selectorConditionMinCount: minCount,
  }

  return (
    <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] p-4">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <div className="text-sm font-semibold text-[var(--color-text-primary)]">While 循环条件拾取配置</div>
          <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">条件满足走真分支继续循环；条件不满足走假分支退出循环。</div>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Badge variant={selector ? 'success' : 'warning'}>{selector ? selectorKindText(findBy) : '未拾取'}</Badge>
          <Badge variant="info">{groupCount} 个条件组</Badge>
        </div>
      </div>

      <div className="mt-4 grid gap-3 xl:grid-cols-[minmax(0,0.9fr)_minmax(0,1.1fr)]">
        <div className="space-y-3 rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3">
          <SelectorInfoTile label="循环条件 selector" value={selector || '-'} />
          <div className="grid gap-2 text-xs sm:grid-cols-2">
            <SelectorInfoTile label="标签" value={stringFromUnknown(preview.tagName) || stringFromUnknown(result?.tagName) || '-'} />
            <SelectorInfoTile label="匹配数量" value={String(matchCount || '-')} />
            <SelectorInfoTile label="可见性" value={configToBool(preview.visible) ? '可见' : '待运行确认'} />
            <SelectorInfoTile label="文本" value={stringFromUnknown(preview.text) || stringFromUnknown(result?.text) || '-'} />
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <Button size="sm" variant="secondary" onClick={onPickElement} disabled={busy}>
              <MousePointer2 className="h-3.5 w-3.5" />
              拾取循环条件元素
            </Button>
            <Button size="sm" variant="primary" onClick={() => void onApplyToNode(applyPatch)} disabled={busy}>
              <Save className="h-3.5 w-3.5" />
              写入 While 条件
            </Button>
          </div>
          <div className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] px-3 py-2 text-xs leading-5 text-[var(--color-text-muted)]">
            持续滚动、加载更多、列表采集等循环场景，可以用数量或可见性作为退出条件。
          </div>
        </div>

        <div className="space-y-3 rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3">
          <div className="grid gap-3 md:grid-cols-2">
            <FormItem label="循环条件类型">
              <Select
                value={mode}
                onChange={event => setMode(selectorElementExistsModeFromConfig(event.target.value))}
                options={[
                  { value: 'exists', label: '元素存在' },
                  { value: 'visible', label: '元素可见' },
                  { value: 'text-contains', label: '文本匹配' },
                  { value: 'attribute-equals', label: '属性匹配' },
                  { value: 'count-gte', label: '数量大于等于' },
                ]}
              />
            </FormItem>
            <FormItem label="写入方式">
              <Select
                value={insertMode}
                onChange={event => setInsertMode(event.target.value)}
                options={[
                  { value: 'append-first', label: '追加到第一组' },
                  { value: 'new-group', label: '新建 OR 分组' },
                  { value: 'replace', label: '替换循环条件' },
                ]}
              />
            </FormItem>
          </div>

          {mode === 'text-contains' ? (
            <div className="grid gap-3 md:grid-cols-2">
              <FormItem label="期望文本">
                <Input value={expectedText} onChange={event => setExpectedText(event.target.value)} placeholder="包含的文本或正则" />
              </FormItem>
              <FormItem label="文本比较">
                <Select
                  value={textCompare}
                  onChange={event => setTextCompare(event.target.value)}
                  options={[
                    { value: 'contains', label: '包含' },
                    { value: 'contains-i', label: '包含（忽略大小写）' },
                    { value: 'equals', label: '等于' },
                    { value: 'equals-i', label: '等于（忽略大小写）' },
                    { value: 'regex', label: '正则匹配' },
                  ]}
                />
              </FormItem>
            </div>
          ) : mode === 'attribute-equals' ? (
            <div className="grid gap-3 md:grid-cols-2">
              <FormItem label="属性名">
                <Select value={attributeName} onChange={event => {
                  const nextName = event.target.value
                  setAttributeName(nextName)
                  setExpectedValue(stringFromUnknown(attributes[nextName]))
                }} options={attributeOptions.length > 0 ? attributeOptions : [{ value: attributeName || 'href', label: attributeName || 'href' }]} />
              </FormItem>
              <FormItem label="期望属性值">
                <Input value={expectedValue} onChange={event => setExpectedValue(event.target.value)} placeholder="属性值" />
              </FormItem>
              <FormItem label="属性比较">
                <Select
                  value={attributeCompare}
                  onChange={event => setAttributeCompare(event.target.value)}
                  options={[
                    { value: 'equals', label: '等于' },
                    { value: 'contains', label: '包含' },
                    { value: 'contains-i', label: '包含（忽略大小写）' },
                    { value: 'regex', label: '正则匹配' },
                  ]}
                />
              </FormItem>
            </div>
          ) : mode === 'count-gte' ? (
            <FormItem label="最少匹配数量">
              <Input type="number" min={1} value={minCount} onChange={event => setMinCount(event.target.value)} />
            </FormItem>
          ) : (
            <div className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] px-3 py-2 text-xs leading-5 text-[var(--color-text-muted)]">
              {mode === 'visible' ? '元素保持可见时继续循环；不可见或不存在时走假分支退出。' : '元素存在时继续循环；不存在时走假分支退出。'}
            </div>
          )}
        </div>
      </div>
    </div>
  )
}

function SelectorElementExistsPanel({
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
  onApplyToNode: (patch: WorkflowNodeConfig) => void | Promise<void>
}) {
  const configuredPreview = recordFromUnknown(selectedNode.config.elementExistsPreview)
  const preview = result ? selectorElementExistsPreview(result) : configuredPreview
  const attributes = result?.attributes || recordFromUnknown(preview.attributes)
  const selector = stringFromUnknown(selectedNode.config.selector)
  const findBy = selectorCandidateKind(stringFromUnknown(selectedNode.config.findBy) || 'cssSelector')
  const [mode, setMode] = useState<SelectorElementExistsMode>(selectorElementExistsModeFromConfig(selectedNode.config.existsMode))
  const [expectedText, setExpectedText] = useState(stringFromUnknown(selectedNode.config.expectedText))
  const [textCompare, setTextCompare] = useState(stringFromUnknown(selectedNode.config.textCompare) || 'contains')
  const [attributeName, setAttributeName] = useState(stringFromUnknown(selectedNode.config.attributeName))
  const [expectedValue, setExpectedValue] = useState(stringFromUnknown(selectedNode.config.expectedValue || selectedNode.config.attributeValue))
  const [attributeCompare, setAttributeCompare] = useState(stringFromUnknown(selectedNode.config.attributeCompare) || 'equals')
  const [minCount, setMinCount] = useState(String(numberFromUnknown(selectedNode.config.minCount, 1)))
  const [tryCount, setTryCount] = useState(String(numberFromUnknown(selectedNode.config.tryCount, 1)))
  const [timeout, setTimeoutValue] = useState(String(numberFromUnknown(selectedNode.config.timeout, 500)))
  const [throwError, setThrowError] = useState(configToBool(selectedNode.config.throwError))
  const attributeOptions = selectorAttributeNameOptions(attributes, attributeName)
  const matchCount = selectorElementExistsMatchCount(result)

  useEffect(() => {
    setMode(selectorElementExistsModeFromConfig(selectedNode.config.existsMode))
    setExpectedText(stringFromUnknown(selectedNode.config.expectedText) || stringFromUnknown(result?.text))
    setTextCompare(stringFromUnknown(selectedNode.config.textCompare) || 'contains')
    setAttributeName(stringFromUnknown(selectedNode.config.attributeName) || selectorFirstMeaningfulAttributeName(attributes))
    setExpectedValue(stringFromUnknown(selectedNode.config.expectedValue || selectedNode.config.attributeValue || (selectorFirstMeaningfulAttributeName(attributes) ? attributes[selectorFirstMeaningfulAttributeName(attributes)] : '')))
    setAttributeCompare(stringFromUnknown(selectedNode.config.attributeCompare) || 'equals')
    setMinCount(String(numberFromUnknown(selectedNode.config.minCount, Math.max(1, matchCount || 1))))
    setTryCount(String(numberFromUnknown(selectedNode.config.tryCount, 1)))
    setTimeoutValue(String(numberFromUnknown(selectedNode.config.timeout, 500)))
    setThrowError(configToBool(selectedNode.config.throwError))
  }, [result?.cssSelector, result?.xpath, selectedNode.id])

  const applyPatch: WorkflowNodeConfig = {
    existsMode: mode,
    expectedText,
    textCompare,
    attributeName,
    expectedValue,
    attributeCompare,
    minCount,
    tryCount,
    timeout,
    throwError,
  }

  return (
    <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] p-4">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <div className="text-sm font-semibold text-[var(--color-text-primary)]">元素判断拾取配置</div>
          <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">把拾取结果配置成存在、可见、文本、属性或数量判断；满足走真分支，不满足走假分支。</div>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Badge variant={selector ? 'success' : 'warning'}>{selector ? selectorKindText(findBy) : '未配置'}</Badge>
          <Badge variant="info">{selectorElementExistsModeLabel(mode)}</Badge>
        </div>
      </div>

      <div className="mt-4 grid gap-3 xl:grid-cols-[minmax(0,0.9fr)_minmax(0,1.1fr)]">
        <div className="space-y-3 rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3">
          <div>
            <div className="text-xs font-medium text-[var(--color-text-secondary)]">判断元素选择器</div>
            <Input className="mt-2" value={selector} readOnly placeholder="拾取后写入 selector" />
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <Button size="sm" variant="secondary" onClick={onPickElement} disabled={busy}>
              <MousePointer2 className="h-3.5 w-3.5" />
              拾取判断元素
            </Button>
            <Button size="sm" variant="primary" onClick={() => void onApplyToNode(applyPatch)} disabled={busy}>
              <Save className="h-3.5 w-3.5" />
              回填判断配置
            </Button>
          </div>
          <div className="grid gap-2 text-xs sm:grid-cols-2">
            <SelectorInfoTile label="标签" value={stringFromUnknown(preview.tagName) || stringFromUnknown(result?.tagName) || '-'} />
            <SelectorInfoTile label="匹配数量" value={String(matchCount || stringFromUnknown(preview.count) || '-')} />
            <SelectorInfoTile label="可见性" value={configToBool(preview.visible) ? '可见' : '待运行确认'} />
            <SelectorInfoTile label="文本" value={stringFromUnknown(preview.text) || stringFromUnknown(result?.text) || '-'} />
          </div>
          <div className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] px-3 py-2 text-xs leading-5 text-[var(--color-text-muted)]">
            真分支：条件满足继续；假分支：条件不满足、超时或数量不足后继续。开启抛错时假分支前会终止当前运行。
          </div>
        </div>

        <div className="space-y-3 rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3">
          <div className="grid gap-3 md:grid-cols-2">
            <FormItem label="判断模式">
              <Select
                value={mode}
                onChange={event => setMode(selectorElementExistsModeFromConfig(event.target.value))}
                options={[
                  { value: 'exists', label: '元素存在' },
                  { value: 'visible', label: '元素可见' },
                  { value: 'text-contains', label: '文本匹配' },
                  { value: 'attribute-equals', label: '属性匹配' },
                  { value: 'count-gte', label: '数量大于等于' },
                ]}
              />
            </FormItem>
            <FormItem label="不满足时抛错">
              <Select value={throwError ? 'true' : 'false'} onChange={event => setThrowError(event.target.value === 'true')} options={booleanOptions} />
            </FormItem>
          </div>

          {mode === 'text-contains' ? (
            <div className="grid gap-3 md:grid-cols-2">
              <FormItem label="期望文本">
                <Input value={expectedText} onChange={event => setExpectedText(event.target.value)} placeholder="包含的文本或正则" />
              </FormItem>
              <FormItem label="文本比较">
                <Select
                  value={textCompare}
                  onChange={event => setTextCompare(event.target.value)}
                  options={[
                    { value: 'contains', label: '包含' },
                    { value: 'contains-i', label: '包含（忽略大小写）' },
                    { value: 'equals', label: '等于' },
                    { value: 'equals-i', label: '等于（忽略大小写）' },
                    { value: 'regex', label: '正则匹配' },
                  ]}
                />
              </FormItem>
            </div>
          ) : mode === 'attribute-equals' ? (
            <div className="space-y-3">
              <div className="grid gap-3 md:grid-cols-2">
                <FormItem label="属性名">
                  {attributeOptions.length > 0 ? (
                    <Select value={attributeName} onChange={event => {
                      const nextName = event.target.value
                      setAttributeName(nextName)
                      setExpectedValue(stringFromUnknown(attributes[nextName]))
                    }} options={attributeOptions} />
                  ) : (
                    <Input value={attributeName} onChange={event => setAttributeName(event.target.value)} placeholder="href / class / data-id" />
                  )}
                </FormItem>
                <FormItem label="属性比较">
                  <Select
                    value={attributeCompare}
                    onChange={event => setAttributeCompare(event.target.value)}
                    options={[
                      { value: 'equals', label: '等于' },
                      { value: 'contains', label: '包含' },
                      { value: 'contains-i', label: '包含（忽略大小写）' },
                      { value: 'regex', label: '正则匹配' },
                    ]}
                  />
                </FormItem>
              </div>
              <FormItem label="期望属性值">
                <Input value={expectedValue} onChange={event => setExpectedValue(event.target.value)} placeholder="属性值" />
              </FormItem>
            </div>
          ) : mode === 'count-gte' ? (
            <FormItem label="最少匹配数量">
              <Input value={minCount} onChange={event => setMinCount(event.target.value)} placeholder="1" />
            </FormItem>
          ) : (
            <div className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] px-3 py-2 text-xs leading-5 text-[var(--color-text-muted)]">
              {mode === 'visible' ? '可见判断会检查 display、visibility、opacity 和元素尺寸。' : '存在判断只要求 selector 至少匹配一个元素。'}
            </div>
          )}

          <div className="grid gap-3 md:grid-cols-2">
            <FormItem label="尝试次数">
              <Input value={tryCount} onChange={event => setTryCount(event.target.value)} placeholder="1" />
            </FormItem>
            <FormItem label="单次超时毫秒">
              <div className="space-y-1">
                <Input value={timeout} onChange={event => setTimeoutValue(event.target.value)} placeholder="500" />
                <div className="text-xs leading-4 text-[var(--color-text-muted)]">{millisecondsSummary(timeout)}</div>
              </div>
            </FormItem>
          </div>
        </div>
      </div>
    </div>
  )
}

export { SelectorConditionsPanel, SelectorElementExistsPanel, SelectorWhileLoopPanel }
