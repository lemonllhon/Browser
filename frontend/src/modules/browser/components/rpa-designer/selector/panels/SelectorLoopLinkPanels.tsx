import { useEffect, useState } from 'react'
import { MousePointer2, Save, Table2 } from 'lucide-react'
import { Badge, Button, FormItem, Input } from '../../../../../../shared/components'
import { RpaSelect as Select } from '../../ui/RpaSelect'
import type { ProtoRpaElementSelectorResult } from '../../../../../../shared/backend/client'
import { booleanOptions, selectorCandidateKind } from '../../editor/fieldModel'
import {
  configToBool,
  numberFromUnknown,
  recordFromUnknown,
  stringFromUnknown,
} from '../../model/configValue'
import type { WorkflowNode, WorkflowNodeConfig } from '../../model/types'
import { selectorElementExistsMatchCount } from '../conditionModel'
import {
  selectorLinkCandidates,
  selectorLinkDomainRelationText,
  selectorTriggerDefaultParams,
  selectorTriggerEventNameOptions,
  selectorTriggerEventRecommendation,
  selectorTriggerEventTypeForName,
} from '../targetModel'
import type { SelectorLinkCandidate } from '../types'
import { selectorKindText } from '../viewModel'
import { SelectorInfoTile } from './SelectorPrimitives'

function SelectorLoopElementsPanel({
  selectedNode,
  result,
  busy,
  onPickList,
  onPickAction,
  onApplyListToNode,
  onApplyActionToNode,
}: {
  selectedNode: WorkflowNode
  result: ProtoRpaElementSelectorResult | null
  busy: boolean
  onPickList: () => void
  onPickAction: () => void
  onApplyListToNode: (patch: WorkflowNodeConfig) => void | Promise<void>
  onApplyActionToNode: (patch: WorkflowNodeConfig) => void | Promise<void>
}) {
  const listPreview = recordFromUnknown(selectedNode.config.listPreview)
  const actionPreview = recordFromUnknown(selectedNode.config.actionPreview)
  const selector = stringFromUnknown(selectedNode.config.selector)
  const actionSelector = stringFromUnknown(selectedNode.config.actionElSelector)
  const findBy = selectorCandidateKind(stringFromUnknown(selectedNode.config.findBy) || 'cssSelector')
  const listData = recordFromUnknown(result?.listData)
  const pickedListCount = numberFromUnknown(listData.itemCount, selectorElementExistsMatchCount(result))
  const [loopId, setLoopId] = useState(stringFromUnknown(selectedNode.config.loopId) || 'items')
  const [maxLoop, setMaxLoop] = useState(stringFromUnknown(selectedNode.config.maxLoop) || '0')
  const [reverseLoop, setReverseLoop] = useState(configToBool(selectedNode.config.reverseLoop))
  const [loadMoreAction, setLoadMoreAction] = useState(stringFromUnknown(selectedNode.config.loadMoreAction) || 'none')
  const [scrollToBottom, setScrollToBottom] = useState(selectedNode.config.scrollToBottom === undefined ? true : configToBool(selectedNode.config.scrollToBottom))
  const [actionElMaxWaitTime, setActionElMaxWaitTime] = useState(String(numberFromUnknown(selectedNode.config.actionElMaxWaitTime, 5)))
  const [actionPageMaxWaitTime, setActionPageMaxWaitTime] = useState(String(numberFromUnknown(selectedNode.config.actionPageMaxWaitTime, 10)))

  useEffect(() => {
    setLoopId(stringFromUnknown(selectedNode.config.loopId) || 'items')
    setMaxLoop(stringFromUnknown(selectedNode.config.maxLoop) || '0')
    setReverseLoop(configToBool(selectedNode.config.reverseLoop))
    setLoadMoreAction(stringFromUnknown(selectedNode.config.loadMoreAction) || 'none')
    setScrollToBottom(selectedNode.config.scrollToBottom === undefined ? true : configToBool(selectedNode.config.scrollToBottom))
    setActionElMaxWaitTime(String(numberFromUnknown(selectedNode.config.actionElMaxWaitTime, 5)))
    setActionPageMaxWaitTime(String(numberFromUnknown(selectedNode.config.actionPageMaxWaitTime, 10)))
  }, [selectedNode.id, result?.cssSelector, result?.xpath])

  const loopPatch: WorkflowNodeConfig = {
    loopId,
    maxLoop,
    reverseLoop,
    loadMoreAction,
    scrollToBottom,
    actionElMaxWaitTime,
    actionPageMaxWaitTime,
  }

  return (
    <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] p-4">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <div className="text-sm font-semibold text-[var(--color-text-primary)]">循环元素拾取配置</div>
          <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">识别重复列表作为循环项；可额外拾取“加载更多”按钮或使用滚动加载策略。</div>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Badge variant={selector ? 'success' : 'warning'}>{selector ? selectorKindText(findBy) : '未配置列表'}</Badge>
          <Badge variant={loadMoreAction === 'click' ? 'info' : 'default'}>{loadMoreAction === 'click' ? '点击加载更多' : loadMoreAction === 'scroll' ? '滚动加载更多' : '无加载更多'}</Badge>
        </div>
      </div>

      <div className="mt-4 grid gap-3 xl:grid-cols-[minmax(0,0.95fr)_minmax(0,1.05fr)]">
        <div className="space-y-3 rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3">
          <div>
            <div className="text-xs font-medium text-[var(--color-text-secondary)]">循环列表 selector</div>
            <Input className="mt-2" value={selector} readOnly placeholder="识别列表后写入 selector" />
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <Button size="sm" variant="secondary" onClick={onPickList} disabled={busy}>
              <Table2 className="h-3.5 w-3.5" />
              识别循环列表
            </Button>
            <Button size="sm" variant="ghost" onClick={() => void onApplyListToNode(loopPatch)} disabled={busy}>
              当前拾取作为循环列表
            </Button>
          </div>
          <div className="grid gap-2 text-xs sm:grid-cols-2">
            <SelectorInfoTile label="已配置数量" value={String(numberFromUnknown(listPreview.itemCount, 0) || '-')} />
            <SelectorInfoTile label="当前拾取数量" value={String(pickedListCount || '-')} />
            <SelectorInfoTile label="Loop ID" value={loopId || '-'} />
            <SelectorInfoTile label="循环方向" value={reverseLoop ? '反向循环' : '正向循环'} />
          </div>
          <div className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] px-3 py-2 text-xs leading-5 text-[var(--color-text-muted)]">
            真分支：每次循环会把当前元素作为本轮上下文；假分支：所有元素遍历完成、达到最大循环次数或无更多元素后继续。
          </div>
        </div>

        <div className="space-y-3 rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3">
          <div className="grid gap-3 md:grid-cols-2">
            <FormItem label="Loop ID">
              <Input value={loopId} onChange={event => setLoopId(event.target.value)} placeholder="items" />
            </FormItem>
            <FormItem label="最大循环次数">
              <Input value={maxLoop} onChange={event => setMaxLoop(event.target.value)} placeholder="0 表示不限制" />
            </FormItem>
          </div>
          <div className="grid gap-3 md:grid-cols-2">
            <FormItem label="反向循环">
              <Select value={reverseLoop ? 'true' : 'false'} onChange={event => setReverseLoop(event.target.value === 'true')} options={booleanOptions} />
            </FormItem>
            <FormItem label="加载更多动作">
              <Select
                value={loadMoreAction}
                onChange={event => setLoadMoreAction(event.target.value)}
                options={[
                  { value: 'none', label: '无' },
                  { value: 'scroll', label: '滚动到底部' },
                  { value: 'click', label: '点击动作元素' },
                ]}
              />
            </FormItem>
          </div>

          {loadMoreAction === 'click' ? (
            <div className="space-y-3 rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3">
              <div>
                <div className="text-xs font-medium text-[var(--color-text-secondary)]">加载更多动作 selector</div>
                <Input className="mt-2" value={actionSelector} readOnly placeholder="拾取后写入 actionElSelector" />
              </div>
              <div className="flex flex-wrap items-center gap-2">
                <Button size="sm" variant="secondary" onClick={onPickAction} disabled={busy}>
                  <MousePointer2 className="h-3.5 w-3.5" />
                  拾取加载更多
                </Button>
                <Button size="sm" variant="ghost" onClick={() => void onApplyActionToNode(loopPatch)} disabled={busy}>
                  当前拾取作为加载更多
                </Button>
              </div>
              <div className="text-xs text-[var(--color-text-muted)]">
                {stringFromUnknown(actionPreview.text) || '点击加载更多适合分页按钮、展开更多、下一页等场景。'}
              </div>
            </div>
          ) : loadMoreAction === 'scroll' ? (
            <FormItem label="滚动到底部">
              <Select value={scrollToBottom ? 'true' : 'false'} onChange={event => setScrollToBottom(event.target.value === 'true')} options={booleanOptions} />
            </FormItem>
          ) : null}

          <div className="grid gap-3 md:grid-cols-2">
            <FormItem label="动作元素等待秒">
              <Input value={actionElMaxWaitTime} onChange={event => setActionElMaxWaitTime(event.target.value)} placeholder="5" />
            </FormItem>
            <FormItem label="页面等待秒">
              <Input value={actionPageMaxWaitTime} onChange={event => setActionPageMaxWaitTime(event.target.value)} placeholder="10" />
            </FormItem>
          </div>
        </div>
      </div>
    </div>
  )
}

function SelectorLinkPanel({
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
  const configuredPreview = recordFromUnknown(selectedNode.config.linkPreview)
  const candidates = result ? selectorLinkCandidates(result) : []
  const configuredSelector = stringFromUnknown(selectedNode.config.selector)
  const [candidateId, setCandidateId] = useState(candidates[0]?.id || 'picked')
  const [openInNewTab, setOpenInNewTab] = useState(configToBool(selectedNode.config.openInNewTab))
  const selectedCandidate = candidates.find(item => item.id === candidateId) || candidates[0] || null
  const findBy = selectorCandidateKind(stringFromUnknown(selectedNode.config.findBy) || 'cssSelector')
  const configuredNormalizedUrl = stringFromUnknown(configuredPreview.normalizedUrl)
  const configuredRiskHint = stringFromUnknown(configuredPreview.riskHint)
  const relation = selectedCandidate?.domainRelation || stringFromUnknown(configuredPreview.domainRelation) as SelectorLinkCandidate['domainRelation'] || 'empty'

  useEffect(() => {
    const nextCandidates = result ? selectorLinkCandidates(result) : []
    setCandidateId(nextCandidates[0]?.id || 'picked')
    setOpenInNewTab(configToBool(selectedNode.config.openInNewTab))
  }, [result?.cssSelector, result?.xpath, selectedNode.id])

  useEffect(() => {
    if (!configuredSelector && selectedCandidate?.ecommerceDetail) {
      setOpenInNewTab(true)
    }
  }, [configuredSelector, selectedCandidate?.id, selectedCandidate?.ecommerceDetail])

  const applyPatch: WorkflowNodeConfig = {
    linkCandidateId: candidateId,
    openInNewTab,
  }

  return (
    <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] p-4">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <div className="text-sm font-semibold text-[var(--color-text-primary)]">链接元素拾取配置</div>
          <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">支持直接拾取 a[href]，也支持从外层卡片/表格单元格下钻选择内部链接。</div>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Badge variant={configuredSelector ? 'success' : 'warning'}>{configuredSelector ? selectorKindText(findBy) : '未配置'}</Badge>
          <Badge variant={selectedCandidate?.source === 'child' || selectedCandidate?.source === 'ecommerce' ? 'info' : 'default'}>
            {selectedCandidate?.source === 'ecommerce' ? '泛化链接' : selectedCandidate?.source === 'child' ? '子级链接' : '当前元素'}
          </Badge>
          <Badge variant={selectedCandidate?.ecommerceDetail ? 'success' : relation === 'cross-site' ? 'warning' : 'default'}>
            {selectedCandidate?.ecommerceDetail ? '电商详情' : selectorLinkDomainRelationText(relation)}
          </Badge>
        </div>
      </div>

      <div className="mt-4 grid gap-3 xl:grid-cols-[minmax(0,0.9fr)_minmax(0,1.1fr)]">
        <div className="space-y-3 rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3">
          <div>
            <div className="text-xs font-medium text-[var(--color-text-secondary)]">链接 selector</div>
            <Input className="mt-2" value={configuredSelector} readOnly placeholder="拾取后写入 selector" />
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <Button size="sm" variant="secondary" onClick={onPickElement} disabled={busy}>
              <MousePointer2 className="h-3.5 w-3.5" />
              拾取链接元素
            </Button>
            <Button size="sm" variant="primary" onClick={() => void onApplyToNode(applyPatch)} disabled={busy}>
              <Save className="h-3.5 w-3.5" />
              回填链接配置
            </Button>
          </div>
          <div className="grid gap-2 text-xs sm:grid-cols-2">
            <SelectorInfoTile label="已配置 href" value={stringFromUnknown(configuredPreview.href) || '-'} />
            <SelectorInfoTile label="候选数量" value={String(candidates.length || '-')} />
            <SelectorInfoTile label="目标域名" value={selectedCandidate?.targetHost || stringFromUnknown(configuredPreview.targetHost) || '-'} />
            <SelectorInfoTile label="域名关系" value={selectorLinkDomainRelationText(relation)} />
            <SelectorInfoTile label="当前文本" value={selectedCandidate?.text || stringFromUnknown(configuredPreview.text) || '-'} />
            <SelectorInfoTile label="打开方式" value={openInNewTab ? '新标签页' : '当前标签页'} />
          </div>
        </div>

        <div className="space-y-3 rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3">
          <FormItem label="链接候选">
            {candidates.length > 0 ? (
              <Select
                value={selectedCandidate?.id || candidateId}
                onChange={event => setCandidateId(event.target.value)}
                options={candidates.map(item => ({ value: item.id, label: item.label }))}
              />
            ) : (
              <Input value="" readOnly placeholder="请先拾取链接或包含链接的元素" />
            )}
          </FormItem>
          <FormItem label="打开方式">
            <Select
              value={openInNewTab ? 'true' : 'false'}
              onChange={event => setOpenInNewTab(event.target.value === 'true')}
              options={[
                { value: 'false', label: '当前标签页打开' },
                { value: 'true', label: '新标签页打开' },
              ]}
            />
          </FormItem>
          <div className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3 text-xs leading-5 text-[var(--color-text-muted)]">
            <div className="font-medium text-[var(--color-text-secondary)]">预览</div>
            <div className="mt-2 break-all">href：{selectedCandidate?.href || stringFromUnknown(configuredPreview.href) || '-'}</div>
            <div className="mt-1 break-all">规范化 URL：{selectedCandidate?.normalizedUrl || configuredNormalizedUrl || '-'}</div>
            <div className="mt-1 break-words">文本：{selectedCandidate?.text || stringFromUnknown(configuredPreview.text) || '-'}</div>
            <div className="mt-1 break-all">selector：{selectedCandidate?.selector || configuredSelector || '-'}</div>
          </div>
          <div className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] px-3 py-2 text-xs leading-5 text-[var(--color-text-muted)]">
            {selectedCandidate?.riskHint || configuredRiskHint || '如果拾取的是商品卡片、td 或标题容器，请在“链接候选”中选择内部 a[href]，回填后运行时会点击真正的链接元素。'}
          </div>
        </div>
      </div>
    </div>
  )
}

function SelectorTriggerEventPanel({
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
  const configuredPreview = recordFromUnknown(selectedNode.config.triggerEventPreview)
  const recommendation = result ? selectorTriggerEventRecommendation(result) : recordFromUnknown(configuredPreview.recommendation)
  const selector = stringFromUnknown(selectedNode.config.selector)
  const findBy = selectorCandidateKind(stringFromUnknown(selectedNode.config.findBy) || 'cssSelector')
  const [eventName, setEventName] = useState(stringFromUnknown(selectedNode.config.eventName) || stringFromUnknown(recommendation.eventName) || 'click')
  const [eventType, setEventType] = useState(stringFromUnknown(selectedNode.config.eventType) || stringFromUnknown(recommendation.eventType) || 'mouse-event')

  useEffect(() => {
    const nextRecommendation = result ? selectorTriggerEventRecommendation(result) : recordFromUnknown(configuredPreview.recommendation)
    setEventName(stringFromUnknown(selectedNode.config.eventName) || stringFromUnknown(nextRecommendation.eventName) || 'click')
    setEventType(stringFromUnknown(selectedNode.config.eventType) || stringFromUnknown(nextRecommendation.eventType) || 'mouse-event')
  }, [result?.cssSelector, result?.xpath, selectedNode.id])

  const applyPatch: WorkflowNodeConfig = {
    eventName,
    eventType,
    eventParams: selectorTriggerDefaultParams(eventName),
  }

  return (
    <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] p-4">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <div className="text-sm font-semibold text-[var(--color-text-primary)]">触发器事件拾取配置</div>
          <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">按元素类型推荐 click、input、change、mouseenter、keydown，并写入事件目标 selector。</div>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Badge variant={selector ? 'success' : 'warning'}>{selector ? selectorKindText(findBy) : '未配置'}</Badge>
          <Badge variant="info">{eventName}</Badge>
        </div>
      </div>

      <div className="mt-4 grid gap-3 xl:grid-cols-[minmax(0,0.9fr)_minmax(0,1.1fr)]">
        <div className="space-y-3 rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3">
          <div>
            <div className="text-xs font-medium text-[var(--color-text-secondary)]">事件目标 selector</div>
            <Input className="mt-2" value={selector} readOnly placeholder="拾取后写入 selector" />
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <Button size="sm" variant="secondary" onClick={onPickElement} disabled={busy}>
              <MousePointer2 className="h-3.5 w-3.5" />
              拾取事件目标
            </Button>
            <Button size="sm" variant="primary" onClick={() => void onApplyToNode(applyPatch)} disabled={busy}>
              <Save className="h-3.5 w-3.5" />
              回填事件配置
            </Button>
          </div>
          <div className="grid gap-2 text-xs sm:grid-cols-2">
            <SelectorInfoTile label="标签" value={stringFromUnknown(result?.tagName) || stringFromUnknown(configuredPreview.tagName) || '-'} />
            <SelectorInfoTile label="推荐事件" value={stringFromUnknown(recommendation.eventName) || '-'} />
            <SelectorInfoTile label="推荐类型" value={stringFromUnknown(recommendation.eventType) || '-'} />
            <SelectorInfoTile label="原因" value={stringFromUnknown(recommendation.reason) || '-'} />
          </div>
        </div>

        <div className="space-y-3 rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3">
          <div className="grid gap-3 md:grid-cols-2">
            <FormItem label="事件名">
              <Select value={eventName} onChange={event => {
                const nextName = event.target.value
                setEventName(nextName)
                setEventType(selectorTriggerEventTypeForName(nextName))
              }} options={selectorTriggerEventNameOptions()} />
            </FormItem>
            <FormItem label="事件类型">
              <Select value={eventType} onChange={event => setEventType(event.target.value)} options={[
                { value: 'mouse-event', label: '鼠标事件' },
                { value: 'input-event', label: '输入事件' },
                { value: 'keyboard-event', label: '键盘事件' },
                { value: 'wheel-event', label: '滚轮事件' },
                { value: '', label: '普通 Event' },
              ]} />
            </FormItem>
          </div>
          <div className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] px-3 py-2 text-xs leading-5 text-[var(--color-text-muted)]">
            触发事件只派发 DOM Event，不等于真实鼠标点击。如果目标会导航或打开详情页，优先使用“点击元素”或“链接”节点。
          </div>
        </div>
      </div>
    </div>
  )
}

export { SelectorLinkPanel, SelectorLoopElementsPanel, SelectorTriggerEventPanel }
