import { useEffect, useState } from 'react'
import { MousePointer2, Save } from 'lucide-react'
import { Badge, Button, FormItem, Input } from '../../../../../../shared/components'
import { RpaSelect as Select } from '../../ui/RpaSelect'
import type { ProtoRpaElementSelectorResult } from '../../../../../../shared/backend/client'
import {
  booleanOptions,
  millisecondsSummary,
  selectorCandidateKind,
} from '../../editor/fieldModel'
import {
  configToBool,
  numberFromUnknown,
  recordFromUnknown,
  stringFromUnknown,
} from '../../model/configValue'
import type { WorkflowNode, WorkflowNodeConfig } from '../../model/types'
import {
  selectorAttributeNameOptions,
  selectorElementExistsPreview,
  selectorFirstMeaningfulAttributeName,
  selectorJavascriptSnippetFromPick,
  selectorJavascriptSnippetKindFromConfig,
  selectorJavascriptSnippetLabel,
} from '../conditionModel'
import {
  selectorScrollHintText,
  selectorScrollMetadata,
  selectorScrollNearestScrollableFromMeta,
  selectorScrollPageInfo,
  selectorScrollRecommendedTarget,
  selectorScrollSelectedInfo,
  selectorScrollTargetLabel,
  selectorScrollTargetModeFromConfig,
} from '../elementModel'
import { scrollStrategyOptions } from '../panelOptions'
import type { SelectorJavascriptSnippetKind, SelectorScrollTargetMode } from '../types'
import { selectorKindText } from '../viewModel'
import { SelectorInfoTile, SelectorScrollCandidateCard } from './SelectorPrimitives'

function SelectorElementScrollPanel({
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
  const configuredPreview = recordFromUnknown(selectedNode.config.scrollPreview)
  const scrollMeta = result ? selectorScrollMetadata(result) : configuredPreview
  const recommendedTarget = selectorScrollRecommendedTarget(scrollMeta)
  const explicitTargetMode = stringFromUnknown(selectedNode.config.scrollSelectorMode).trim()
  const configuredTargetMode = explicitTargetMode
    ? selectorScrollTargetModeFromConfig(explicitTargetMode)
    : result
      ? recommendedTarget
      : selectorScrollTargetModeFromConfig(stringFromUnknown(selectedNode.config.scrollTarget) === 'page' ? 'page' : 'picked')
  const [targetMode, setTargetMode] = useState<SelectorScrollTargetMode>(configuredTargetMode)
  const [scrollStrategy, setScrollStrategy] = useState(stringFromUnknown(selectedNode.config.scrollStrategy) || 'single')
  const [scrollX, setScrollX] = useState(String(numberFromUnknown(selectedNode.config.scrollX, 0)))
  const [scrollY, setScrollY] = useState(String(numberFromUnknown(selectedNode.config.scrollY, 800)))
  const [scrollWait, setScrollWait] = useState(String(numberFromUnknown(selectedNode.config.scrollWait, 500)))
  const [maxIdleScrolls, setMaxIdleScrolls] = useState(String(numberFromUnknown(selectedNode.config.maxIdleScrolls, 2)))
  const [maxScrollSteps, setMaxScrollSteps] = useState(String(numberFromUnknown(selectedNode.config.maxScrollSteps, 1000)))
  const [scrollIntoView, setScrollIntoView] = useState(configToBool(selectedNode.config.scrollIntoView))
  const selectedInfo = selectorScrollSelectedInfo(scrollMeta)
  const nearestInfo = selectorScrollNearestScrollableFromMeta(scrollMeta)
  const pageInfo = selectorScrollPageInfo(scrollMeta)
  const selector = stringFromUnknown(selectedNode.config.selector)
  const findBy = selectorCandidateKind(stringFromUnknown(selectedNode.config.findBy) || 'cssSelector')

  useEffect(() => {
    const nextMeta = result ? selectorScrollMetadata(result) : configuredPreview
    const nextRecommended = selectorScrollRecommendedTarget(nextMeta)
    const nextExplicitMode = stringFromUnknown(selectedNode.config.scrollSelectorMode).trim()
    const nextConfigured = nextExplicitMode
      ? selectorScrollTargetModeFromConfig(nextExplicitMode)
      : result
        ? nextRecommended
        : selectorScrollTargetModeFromConfig(stringFromUnknown(selectedNode.config.scrollTarget) === 'page' ? 'page' : 'picked')
    setTargetMode(nextConfigured)
    setScrollStrategy(stringFromUnknown(selectedNode.config.scrollStrategy) || 'single')
    setScrollX(String(numberFromUnknown(selectedNode.config.scrollX, 0)))
    setScrollY(String(numberFromUnknown(selectedNode.config.scrollY, 800)))
    setScrollWait(String(numberFromUnknown(selectedNode.config.scrollWait, 500)))
    setMaxIdleScrolls(String(numberFromUnknown(selectedNode.config.maxIdleScrolls, 2)))
    setMaxScrollSteps(String(numberFromUnknown(selectedNode.config.maxScrollSteps, 1000)))
    setScrollIntoView(configToBool(selectedNode.config.scrollIntoView))
  }, [result?.cssSelector, result?.xpath, selectedNode.id])

  const applyPatch: WorkflowNodeConfig = {
    scrollSelectorMode: targetMode,
    scrollStrategy,
    scrollX,
    scrollY,
    scrollWait,
    maxIdleScrolls,
    maxScrollSteps,
    scrollIntoView,
  }

  return (
    <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] p-4">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <div className="text-sm font-semibold text-[var(--color-text-primary)]">滚动元素拾取配置</div>
          <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">识别当前元素、最近可滚动父级和整个页面，回填为页面滚动或容器滚动。</div>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Badge variant={selector ? 'success' : 'default'}>{selector ? selectorKindText(findBy) : '页面/未配置'}</Badge>
          <Badge variant="info">推荐：{selectorScrollTargetLabel(recommendedTarget)}</Badge>
        </div>
      </div>

      <div className="mt-4 grid gap-3 xl:grid-cols-[minmax(0,0.95fr)_minmax(0,1.05fr)]">
        <div className="space-y-3 rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3">
          <div>
            <div className="text-xs font-medium text-[var(--color-text-secondary)]">当前节点选择器</div>
            <Input className="mt-2" value={selector} readOnly placeholder="页面滚动不需要 selector" />
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <Button size="sm" variant="secondary" onClick={onPickElement} disabled={busy}>
              <MousePointer2 className="h-3.5 w-3.5" />
              拾取滚动元素
            </Button>
            <Button size="sm" variant="primary" onClick={() => void onApplyToNode(applyPatch)} disabled={busy}>
              <Save className="h-3.5 w-3.5" />
              回填滚动配置
            </Button>
          </div>
          <div className="grid gap-2 md:grid-cols-3">
            <SelectorScrollCandidateCard title="当前元素" mode="picked" active={targetMode === 'picked'} info={selectedInfo} onSelect={setTargetMode} />
            <SelectorScrollCandidateCard title="可滚动父级" mode="nearest-parent" active={targetMode === 'nearest-parent'} info={nearestInfo} onSelect={setTargetMode} />
            <SelectorScrollCandidateCard title="整个页面" mode="page" active={targetMode === 'page'} info={pageInfo} onSelect={setTargetMode} />
          </div>
        </div>

        <div className="space-y-3 rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3">
          <div className="grid gap-3 md:grid-cols-2">
            <FormItem label="滚动目标">
              <Select
                value={targetMode}
                onChange={event => setTargetMode(selectorScrollTargetModeFromConfig(event.target.value))}
                options={[
                  { value: 'page', label: '整个页面' },
                  { value: 'picked', label: '当前拾取元素' },
                  { value: 'nearest-parent', label: '最近可滚动父级' },
                ]}
              />
            </FormItem>
            <FormItem label="滚动策略">
              <Select value={scrollStrategy} onChange={event => setScrollStrategy(event.target.value)} options={scrollStrategyOptions} />
            </FormItem>
          </div>

          <div className="grid gap-3 md:grid-cols-2">
            <FormItem label="横向滚动增量">
              <Input value={scrollX} onChange={event => setScrollX(event.target.value)} placeholder="0" />
            </FormItem>
            <FormItem label="纵向滚动增量">
              <Input value={scrollY} onChange={event => setScrollY(event.target.value)} placeholder="800" />
            </FormItem>
          </div>

          <div className="grid gap-3 md:grid-cols-3">
            <FormItem label="每次等待毫秒">
              <div className="space-y-1">
                <Input value={scrollWait} onChange={event => setScrollWait(event.target.value)} placeholder="500" />
                <div className="text-xs leading-4 text-[var(--color-text-muted)]">{millisecondsSummary(scrollWait)}</div>
              </div>
            </FormItem>
            <FormItem label="空转停止次数">
              <Input value={maxIdleScrolls} onChange={event => setMaxIdleScrolls(event.target.value)} placeholder="2" />
            </FormItem>
            <FormItem label="最大滚动步数">
              <Input value={maxScrollSteps} onChange={event => setMaxScrollSteps(event.target.value)} placeholder="1000" />
            </FormItem>
          </div>

          <FormItem label="滚动到可视区域">
            <Select value={scrollIntoView ? 'true' : 'false'} onChange={event => setScrollIntoView(event.target.value === 'true')} options={booleanOptions} />
          </FormItem>

          <div className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] px-3 py-2 text-xs leading-5 text-[var(--color-text-muted)]">
            {selectorScrollHintText(targetMode, scrollMeta)}
          </div>
        </div>
      </div>
    </div>
  )
}

function SelectorJavascriptCodePanel({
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
  const configuredPreview = recordFromUnknown(selectedNode.config.selectorJavascriptPreview)
  const preview = result ? selectorElementExistsPreview(result) : configuredPreview
  const attributes = result?.attributes || recordFromUnknown(preview.attributes)
  const [snippetKind, setSnippetKind] = useState<SelectorJavascriptSnippetKind>(selectorJavascriptSnippetKindFromConfig(selectedNode.config.selectorJavascriptSnippetKind))
  const [insertMode, setInsertMode] = useState(stringFromUnknown(selectedNode.config.codeInsertMode) || 'append')
  const [attributeName, setAttributeName] = useState(stringFromUnknown(selectedNode.config.selectorJavascriptAttributeName))
  const [variableName, setVariableName] = useState(stringFromUnknown(selectedNode.config.selectorJavascriptVariableName) || 'pickedValue')
  const lastPick = recordFromUnknown(selectedNode.config.lastSelectorPick)
  const selector = result?.cssSelector || result?.xpath || stringFromUnknown(lastPick.selector)
  const findBy = selectorCandidateKind(result?.cssSelector ? 'cssSelector' : result?.xpath ? 'xpath' : stringFromUnknown(lastPick.findBy) || 'cssSelector')
  const attributeOptions = selectorAttributeNameOptions(attributes, attributeName)
  const previewSnippet = selector && result
    ? selectorJavascriptSnippetFromPick(snippetKind, findBy, selector, result, { attributeName, variableName })
    : ''

  useEffect(() => {
    setSnippetKind(selectorJavascriptSnippetKindFromConfig(selectedNode.config.selectorJavascriptSnippetKind))
    setInsertMode(stringFromUnknown(selectedNode.config.codeInsertMode) || 'append')
    const firstAttribute = selectorFirstMeaningfulAttributeName(attributes)
    setAttributeName(stringFromUnknown(selectedNode.config.selectorJavascriptAttributeName) || firstAttribute)
    setVariableName(stringFromUnknown(selectedNode.config.selectorJavascriptVariableName) || 'pickedValue')
  }, [selectedNode.id, result?.cssSelector, result?.xpath])

  const applyPatch: WorkflowNodeConfig = {
    snippetKind,
    codeInsertMode: insertMode,
    attributeName,
    variableName,
    selectorJavascriptSnippetKind: snippetKind,
    selectorJavascriptAttributeName: attributeName,
    selectorJavascriptVariableName: variableName,
  }

  return (
    <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] p-4">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <div className="text-sm font-semibold text-[var(--color-text-primary)]">JavaScript 代码元素片段生成</div>
          <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">根据当前拾取元素生成可执行片段，写入 JavaScript 节点的代码区域。</div>
        </div>
        <Badge variant={selector ? 'success' : 'warning'}>{selector ? selectorKindText(findBy) : '未拾取'}</Badge>
      </div>

      <div className="mt-4 grid gap-3 xl:grid-cols-[minmax(0,0.9fr)_minmax(0,1.1fr)]">
        <div className="space-y-3 rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3">
          <SelectorInfoTile label="当前 selector" value={selector || '-'} />
          <div className="grid gap-2 text-xs sm:grid-cols-2">
            <SelectorInfoTile label="标签" value={stringFromUnknown(preview.tagName) || stringFromUnknown(result?.tagName) || '-'} />
            <SelectorInfoTile label="文本" value={stringFromUnknown(preview.text) || stringFromUnknown(result?.text) || '-'} />
            <SelectorInfoTile label="属性预览" value={attributeName ? stringFromUnknown(attributes[attributeName]) || '-' : '-'} />
            <SelectorInfoTile label="片段类型" value={selectorJavascriptSnippetLabel(snippetKind)} />
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <Button size="sm" variant="secondary" onClick={onPickElement} disabled={busy}>
              <MousePointer2 className="h-3.5 w-3.5" />
              拾取代码目标
            </Button>
            <Button size="sm" variant="primary" onClick={() => void onApplyToNode(applyPatch)} disabled={busy}>
              <Save className="h-3.5 w-3.5" />
              写入 JavaScript 节点
            </Button>
          </div>
        </div>

        <div className="space-y-3 rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3">
          <div className="grid gap-3 md:grid-cols-2">
            <FormItem label="片段类型">
              <Select
                value={snippetKind}
                onChange={event => setSnippetKind(selectorJavascriptSnippetKindFromConfig(event.target.value))}
                options={[
                  { value: 'query', label: '定位元素' },
                  { value: 'text', label: '读取文本' },
                  { value: 'attribute', label: '读取属性' },
                  { value: 'click', label: '点击元素' },
                  { value: 'scroll', label: '滚动到元素' },
                  { value: 'array', label: '批量提取数组' },
                ]}
              />
            </FormItem>
            <FormItem label="写入方式">
              <Select
                value={insertMode}
                onChange={event => setInsertMode(event.target.value)}
                options={[
                  { value: 'append', label: '追加到现有代码' },
                  { value: 'replace', label: '替换全部代码' },
                ]}
              />
            </FormItem>
          </div>
          <div className="grid gap-3 md:grid-cols-2">
            <FormItem label="输出变量名">
              <Input value={variableName} onChange={event => setVariableName(event.target.value)} placeholder="pickedValue" />
            </FormItem>
            {snippetKind === 'attribute' ? (
              <FormItem label="属性名">
                <Select value={attributeName} onChange={event => setAttributeName(event.target.value)} options={attributeOptions.length > 0 ? attributeOptions : [{ value: attributeName || 'href', label: attributeName || 'href' }]} />
              </FormItem>
            ) : null}
          </div>
          <div className="overflow-hidden rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)]">
            <div className="border-b border-[var(--color-border-muted)] px-3 py-2 text-xs font-medium text-[var(--color-text-secondary)]">片段预览</div>
            <pre className="max-h-52 overflow-auto p-3 text-[11px] leading-5 text-[var(--color-text-secondary)]">{previewSnippet || '请先拾取元素以生成预览'}</pre>
          </div>
        </div>
      </div>
    </div>
  )
}

export { SelectorElementScrollPanel, SelectorJavascriptCodePanel }
