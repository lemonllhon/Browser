import { useEffect, useRef, useState } from 'react'
import {
  CheckCircle2,
  Download,
  Eye,
  FileText,
  Globe2,
  History,
  MousePointer2,
  Play,
  RefreshCw,
  RotateCw,
  Search,
  SlidersHorizontal,
  Square,
  Timer,
  Trash2,
  Bot,
} from 'lucide-react'
import { Badge, Button, Input, toast } from '../../../../../shared/components'
import { RpaSelect as Select } from '../ui/RpaSelect'
import { RpaDateTimePicker } from '../ui/RpaDateTimeControls'
import type {
  ProtoRpaDesignerRunHistoryItem,
  ProtoRpaDesignerRunPruneFilter,
  ProtoRpaDesignerRunResult,
  ProtoRpaDesignerRunStatus,
  ProtoRpaDesignerStepLog,
} from '../../../../../shared/ipc/rpaDesigner'
import { controlRpaDesignerAIAgent } from '../../../../../shared/ipc/rpaDesigner'
import { arrayFromUnknown, configToBool, numberFromUnknown, recordFromUnknown, stringFromUnknown } from '../model/configValue'
import { errorToMessage } from '../model/errors'
import { EmptyDashboardState, MetricPanel } from '../ui/DesignerPrimitives'
import { designerStepOutputInsightItems, frameAwareMatchedBadgeVariant, frameAwareMatchedText } from './runInsights'
import type { DesignerExportFormat } from './runModel'
import { rpaCatalogNodeFor } from '../../../rpa/nodeCatalog'
import { RepairFailureView } from '../../../rpa-assistant/RepairFailureView'
import type { useRpaRepair } from '../../../rpa-assistant/useRpaRepair'
import {
  designerRunModeText,
  designerRunStatusText,
  designerStepStatusText,
  elapsedMs,
  formatDesignerDateTime,
  formatLogJson,
  localDateTimeInputToISOString,
  normalizeDesignerLogExportFormat,
} from './runModel'

const designerRunHistoryStatusOptions = [
  { value: 'all', label: '全部状态' },
  { value: 'success', label: '成功' },
  { value: 'failed', label: '失败' },
  { value: 'paused', label: '暂停' },
  { value: 'cancelled', label: '已取消' },
  { value: 'running', label: '运行中' },
]

export function LogsPanel({
  run,
  history,
  historyLoading,
  historyStatusFilter,
  historyKeyword,
  historyBefore,
  logExportFormat,
  exportFormatOptions,
  focusRequest,
  actionBusy,
  onOpenHistoryRun,
  onRefreshHistory,
  onHistoryStatusChange,
  onHistoryKeywordChange,
  onHistoryBeforeChange,
  onApplyHistoryFilter,
  onPruneHistory,
  cancelling,
  onCancelRun,
  onResumeRun,
  onSelectNode,
  canRepairSelector,
  onRepairSelector,
  repair,
  onExportRun,
}: {
  run: ProtoRpaDesignerRunResult | null
  history: ProtoRpaDesignerRunHistoryItem[]
  historyLoading: boolean
  historyStatusFilter: ProtoRpaDesignerRunStatus | 'all'
  historyKeyword: string
  historyBefore: string
  logExportFormat: string
  exportFormatOptions: Array<{ value: string; label: string }>
  focusRequest: number
  actionBusy: string
  onOpenHistoryRun: (runId: string) => void
  onRefreshHistory: () => void
  onHistoryStatusChange: (status: ProtoRpaDesignerRunStatus | 'all') => void
  onHistoryKeywordChange: (keyword: string) => void
  onHistoryBeforeChange: (before: string) => void
  onApplyHistoryFilter: () => void
  onPruneHistory: (filter?: ProtoRpaDesignerRunPruneFilter) => void
  cancelling: boolean
  onCancelRun: () => void
  onResumeRun: () => void
  onSelectNode: (nodeId: string) => void
  canRepairSelector: (step: ProtoRpaDesignerStepLog) => boolean
  onRepairSelector: (step: ProtoRpaDesignerStepLog) => void
  repair: ReturnType<typeof useRpaRepair>
  onExportRun: (run: ProtoRpaDesignerRunResult, format: DesignerExportFormat) => void
}) {
  const [exportFormat, setExportFormat] = useState<DesignerExportFormat>(normalizeDesignerLogExportFormat(logExportFormat))
  const stepLogRef = useRef<HTMLDivElement | null>(null)

  useEffect(() => setExportFormat(normalizeDesignerLogExportFormat(logExportFormat)), [logExportFormat])
  useEffect(() => {
    if (!focusRequest || !run?.runId) return
    const timer = window.setTimeout(() => stepLogRef.current?.scrollIntoView({ behavior: 'smooth', block: 'start' }), 80)
    return () => window.clearTimeout(timer)
  }, [focusRequest, run?.runId])

  if (!run) {
    return (
      <div className="space-y-4">
        <DesignerRunHistoryList history={history} loading={historyLoading} activeRunId="" actionBusy={actionBusy} statusFilter={historyStatusFilter} keyword={historyKeyword} before={historyBefore} onOpenRun={onOpenHistoryRun} onRefresh={onRefreshHistory} onStatusChange={onHistoryStatusChange} onKeywordChange={onHistoryKeywordChange} onBeforeChange={onHistoryBeforeChange} onApplyFilter={onApplyHistoryFilter} onPrune={onPruneHistory} />
        <EmptyDashboardState icon={<FileText className="h-5 w-5" />} title="暂无运行日志" description="点击工作流页的试运行，或从上方历史记录打开一次 Designer run。" />
      </div>
    )
  }

  const successCount = run.steps.filter(step => step.status === 'success').length
  const failedCount = run.steps.filter(step => step.status === 'failed').length
  const skippedCount = run.steps.filter(step => step.status === 'skipped').length
  const pausedCount = run.steps.filter(step => step.status === 'paused').length
  const cancelledCount = run.steps.filter(step => step.status === 'cancelled').length
  const durationMs = run.status === 'running' ? elapsedMs(run.startedAt) : run.durationMs

  return (
    <div className="space-y-4">
      <DesignerRunHistoryList history={history} loading={historyLoading} activeRunId={run.runId} actionBusy={actionBusy} statusFilter={historyStatusFilter} keyword={historyKeyword} before={historyBefore} onOpenRun={onOpenHistoryRun} onRefresh={onRefreshHistory} onStatusChange={onHistoryStatusChange} onKeywordChange={onHistoryKeywordChange} onBeforeChange={onHistoryBeforeChange} onApplyFilter={onApplyHistoryFilter} onPrune={onPruneHistory} />
      {run.warnings && run.warnings.length > 0 ? (
        <div className="rounded-lg border border-[var(--color-warning)]/30 bg-[var(--color-warning)]/10 px-3 py-2 text-xs text-[var(--color-warning)]">
          {run.warnings.map((warning, index) => <div key={index}>{warning}</div>)}
        </div>
      ) : null}
      <div className="grid gap-3 md:grid-cols-4">
        <MetricPanel label="运行状态" value={designerRunStatusText(run.status)} hint={`${designerRunModeText(run.runMode)} / ${run.startNodeId || run.runId || '-'}`} icon={<Play className="h-4 w-4" />} />
        <MetricPanel label="节点成功" value={String(successCount)} hint={`${failedCount} 失败 / ${skippedCount} 跳过 / ${pausedCount} 暂停 / ${cancelledCount} 取消`} icon={<CheckCircle2 className="h-4 w-4" />} />
        <MetricPanel label="耗时" value={`${durationMs}ms`} hint={formatDesignerDateTime(run.endedAt || run.startedAt)} icon={<Timer className="h-4 w-4" />} />
        <MetricPanel label="目标页面" value={run.targetUrl ? '已连接' : '-'} hint={run.targetUrl || run.profileId || '-'} icon={<Globe2 className="h-4 w-4" />} />
      </div>
      <div ref={stepLogRef} className="rounded-lg border border-[var(--color-border-muted)] scroll-mt-4">
        <div className="flex items-center justify-between gap-3 border-b border-[var(--color-border-muted)] px-4 py-3">
          <div><div className="text-sm font-semibold text-[var(--color-text-primary)]">步骤日志</div><div className="mt-0.5 text-xs text-[var(--color-text-muted)]">{run.steps.length} 个节点步骤</div></div>
          <div className="flex items-center gap-2">
            {run.status === 'paused' && run.pauseContext?.currentNodeId ? <Button size="sm" variant="secondary" onClick={onResumeRun} disabled={actionBusy === 'designer-connect'}><RotateCw className="h-3.5 w-3.5" />继续</Button> : null}
            {run.status === 'running' ? <Button size="sm" variant="danger" onClick={onCancelRun} loading={cancelling}>{cancelling ? null : <Square className="h-3.5 w-3.5" />}停止</Button> : null}
            <Select className="w-28" value={exportFormat} onChange={event => setExportFormat(normalizeDesignerLogExportFormat(event.target.value))} options={exportFormatOptions} />
            <Button size="sm" variant="secondary" onClick={() => onExportRun(run, exportFormat)}><Download className="h-3.5 w-3.5" />导出</Button>
            <Badge variant={run.status === 'success' ? 'success' : run.status === 'failed' ? 'error' : run.status === 'paused' || run.status === 'cancelled' ? 'warning' : 'info'}>{designerRunStatusText(run.status)}</Badge>
          </div>
        </div>
        <div className="divide-y divide-[var(--color-border-muted)]">
          {run.steps.length === 0 ? <div className="px-4 py-8"><EmptyDashboardState icon={<FileText className="h-5 w-5" />} title={run.status === 'running' ? '等待 step' : '没有 step'} description={run.status === 'running' ? 'Designer 正在启动实例或执行首个节点，step 会实时追加到这里。' : '后端没有返回节点执行步骤。'} /></div> : run.steps.map((step, index) => (
            <div key={`${step.stepId}-${index}`} className="grid gap-3 px-4 py-3 lg:grid-cols-[180px_minmax(0,1fr)_minmax(0,1fr)]">
              <div className="min-w-0">
                <div className="flex items-center gap-2"><Badge variant={step.status === 'success' ? 'success' : step.status === 'failed' ? 'error' : step.status === 'paused' || step.status === 'cancelled' ? 'warning' : 'default'}>{designerStepStatusText(step.status)}</Badge><span className="text-xs text-[var(--color-text-muted)]">{step.durationMs}ms</span></div>
                <button type="button" className="mt-2 block max-w-full truncate text-left text-sm font-medium text-[var(--color-accent)] hover:underline" onClick={() => onSelectNode(step.nodeId)} title="回到画布定位节点">{step.nodeLabel || step.nodeId}</button>
                <div className="mt-1 truncate font-mono text-[11px] text-[var(--color-text-muted)]">{step.nodeType}</div>
                <FrameAwareStepSummary step={step} />
                <StepOutputInsight step={step} />
                {step.pageUrl ? <div className="mt-1 line-clamp-2 text-[11px] text-[var(--color-text-muted)]">{step.pageUrl}</div> : null}
              </div>
              <LogJsonBlock title="输出" value={step.output || {}} />
              <div className="min-w-0 space-y-2">
                {step.status === 'running' && (step.nodeType === 'ai-agent-takeover' || step.nodeType === 'ai-agent-progress') && run.status === 'running' ? (
				  <AgentControlButtons runId={run.runId} workflowId={run.workflowId || ''} nodeId={step.nodeId} />
                ) : null}
                {step.error ? <div className="rounded-md border border-[var(--color-error)]/30 bg-[var(--color-error)]/10 px-3 py-2 text-xs text-[var(--color-error)]">{step.error}</div> : null}
                <AiRepairSuggestion step={step} onRepair={() => void repair.previewFailure(run, step)} canRepair={isAIRepairEligibleStep(step)} />
                {isAIRepairEligibleStep(step) ? <div className="flex flex-wrap gap-2"><Button size="sm" variant="secondary" onClick={() => void repair.previewFailure(run, step)}><Bot className="h-3.5 w-3.5" />AI 修复</Button></div> : null}
                {canRepairSelector(step) ? <div className="rounded-md border border-[var(--color-warning)]/30 bg-[var(--color-warning)]/10 px-3 py-2"><div className="flex flex-wrap items-center justify-between gap-2"><div className="text-xs font-medium text-[var(--color-text-primary)]">选择器需要修复</div><Button size="sm" variant="secondary" onClick={() => onRepairSelector(step)}><MousePointer2 className="h-3.5 w-3.5" />修复选择器</Button></div></div> : null}
                {repair.state.runId === run.runId && repair.state.stepId === step.stepId ? <RepairFailureView state={repair.state} imagePolicy={repair.imagePolicy} attachments={repair.attachments} onStart={() => void repair.start()} onRetry={repair.retry} onCancel={() => void repair.cancel()} onScreenshotChange={repair.setIncludeScreenshot} onFullRerun={repair.fullRerun} onResume={repair.resume} /> : null}
                <LogJsonBlock title="输入" value={step.input || {}} compact />
              </div>
            </div>
          ))}
        </div>
      </div>
    </div>
  )
}

export function isAIRepairEligibleStep(step: ProtoRpaDesignerStepLog): boolean {
  if (step.status !== 'failed' || !rpaCatalogNodeFor(step.nodeType)?.repairPolicy.eligible) return false
  return !['policy', 'policy_prohibited', 'cancelled', 'unsupported'].includes(step.errorCode || '')
}

// 运行中 AI 接管/Agent 节点的子级控制：终止只结束 Agent 自身，
// 运行按失败节点语义收尾；暂停/继续在步与步之间挂起。
function AgentControlButtons({ runId, workflowId, nodeId }: { runId: string; workflowId: string; nodeId: string }) {
  async function act(action: 'pause' | 'resume' | 'cancel') {
    try {
	  await controlRpaDesignerAIAgent({ runId, workflowId, nodeId, action })
      toast.success(action === 'cancel' ? '已终止 AI 接管，运行按失败节点语义收尾' : action === 'pause' ? 'AI 接管已暂停' : 'AI 接管已继续')
    } catch (error) {
      toast.error(errorToMessage(error, 'AI 接管控制失败'))
    }
  }
  return (
    <div className="flex flex-wrap gap-2">
      <Button size="sm" variant="secondary" onClick={() => void act('pause')}>暂停接管</Button>
      <Button size="sm" variant="secondary" onClick={() => void act('resume')}>继续接管</Button>
      <Button size="sm" variant="danger" onClick={() => void act('cancel')}>终止接管</Button>
    </div>
  )
}

// AI 失败接管分析结论（后端回填到失败步骤 output.aiRepairSuggestion）：
// 展示原因假设与修复建议，并可一键进入既有 AI 修复流程生成静态修复候选。
function AiRepairSuggestion({ step, onRepair, canRepair }: { step: ProtoRpaDesignerStepLog; onRepair: () => void; canRepair: boolean }) {
  const suggestion = (step.output as Record<string, unknown> | undefined)?.aiRepairSuggestion as Record<string, unknown> | undefined
  if (!suggestion) return null
  const rootCause = typeof suggestion.rootCause === 'string' ? suggestion.rootCause : ''
  const suggestedFix = typeof suggestion.suggestedFix === 'string' ? suggestion.suggestedFix : ''
  const summary = typeof suggestion.summary === 'string' ? suggestion.summary : ''
  if (!rootCause && !suggestedFix && !summary) return null
  return (
    <div className="rounded-md border border-[var(--color-accent)]/30 bg-[var(--color-accent-muted)] px-3 py-2">
      <div className="mb-1 flex items-center gap-1.5 text-xs font-medium text-[var(--color-accent)]"><Bot className="h-3.5 w-3.5" />AI 失败分析</div>
      {rootCause ? <div className="text-xs leading-5 text-[var(--color-text-secondary)]"><span className="text-[var(--color-text-muted)]">原因：</span>{rootCause}</div> : null}
      {suggestedFix ? <div className="mt-0.5 text-xs leading-5 text-[var(--color-text-secondary)]"><span className="text-[var(--color-text-muted)]">建议：</span>{suggestedFix}</div> : null}
      {!rootCause && !suggestedFix && summary ? <div className="text-xs leading-5 text-[var(--color-text-secondary)]">{summary}</div> : null}
      {canRepair ? <Button size="sm" variant="secondary" className="mt-2" onClick={onRepair}><Bot className="h-3.5 w-3.5" />生成修复候选</Button> : null}
    </div>
  )
}

function DesignerRunHistoryList({ history, loading, activeRunId, actionBusy, statusFilter, keyword, before, onOpenRun, onRefresh, onStatusChange, onKeywordChange, onBeforeChange, onApplyFilter, onPrune }: {
  history: ProtoRpaDesignerRunHistoryItem[]; loading: boolean; activeRunId: string; actionBusy: string; statusFilter: ProtoRpaDesignerRunStatus | 'all'; keyword: string; before: string
  onOpenRun: (runId: string) => void; onRefresh: () => void; onStatusChange: (status: ProtoRpaDesignerRunStatus | 'all') => void; onKeywordChange: (keyword: string) => void; onBeforeChange: (before: string) => void; onApplyFilter: () => void; onPrune: (filter?: ProtoRpaDesignerRunPruneFilter) => void
}) {
  function pruneByCondition() {
    const effectiveBefore = localDateTimeInputToISOString(before)
    const effectiveKeyword = keyword.trim()
    if (statusFilter === 'all' && !effectiveBefore && !effectiveKeyword) {
      toast.warning('请先选择状态、时间或搜索日志，再按条件删除；清空全部请点击清空日志。')
      return
    }
    onPrune({ status: statusFilter, before: effectiveBefore, keyword: effectiveKeyword })
  }
  return (
    <div className="rounded-lg border border-[var(--color-border-muted)]">
      <div className="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--color-border-muted)] px-4 py-3">
        <div><div className="text-sm font-semibold text-[var(--color-text-primary)]">运行历史</div><div className="mt-0.5 text-xs text-[var(--color-text-muted)]">{history.length} 条 Designer 试运行记录 / 清空与按条件删除不受设置保留数量限制</div></div>
        <div className="flex flex-wrap items-center gap-2">
          <Select className="w-28" value={statusFilter} onChange={event => onStatusChange(event.target.value as ProtoRpaDesignerRunStatus | 'all')} options={designerRunHistoryStatusOptions} />
          <RpaDateTimePicker className="w-52" value={before} onChange={event => onBeforeChange(event.target.value)} ariaLabel="筛选早于此时间的日志" />
          <div className="relative w-52 max-w-full"><Search className="pointer-events-none absolute left-3 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-[var(--color-text-muted)]" /><Input className="pl-8" placeholder="搜索日志" value={keyword} onChange={event => onKeywordChange(event.target.value)} onKeyDown={event => { if (event.key === 'Enter') onApplyFilter() }} /></div>
          <Button size="sm" variant="secondary" onClick={onApplyFilter} loading={loading}>{!loading ? <Search className="h-3.5 w-3.5" /> : null}筛选</Button>
          <Button size="sm" variant="secondary" onClick={onRefresh} loading={loading}>{!loading ? <RefreshCw className="h-3.5 w-3.5" /> : null}刷新</Button>
          <Button size="sm" variant="secondary" onClick={pruneByCondition} loading={actionBusy === 'run-history:advanced-prune'}>{actionBusy !== 'run-history:advanced-prune' ? <Trash2 className="h-3.5 w-3.5" /> : null}按条件删除</Button>
          <Button size="sm" variant="danger" onClick={() => onPrune()} loading={actionBusy === 'run-history:prune'} title="彻底删除当前工作流全部运行日志">{actionBusy !== 'run-history:prune' ? <Trash2 className="h-3.5 w-3.5" /> : null}清空日志</Button>
        </div>
      </div>
      {history.length === 0 ? <div className="px-4 py-6"><EmptyDashboardState icon={<History className="h-5 w-5" />} title="暂无历史记录" description="运行 workflow 后会自动保存 Designer run 和 step log。" /></div> : <div className="divide-y divide-[var(--color-border-muted)]">{history.map(item => {
        const active = item.runId === activeRunId
        return <div key={item.runId} className={['flex flex-wrap items-center gap-3 px-4 py-3', active ? 'bg-[var(--color-accent-muted)]' : ''].join(' ')} onDoubleClick={() => onOpenRun(item.runId)}><div className="min-w-[160px] flex-1"><div className="flex items-center gap-2"><Badge variant={item.status === 'success' ? 'success' : item.status === 'failed' ? 'error' : item.status === 'paused' || item.status === 'cancelled' ? 'warning' : 'info'}>{designerRunStatusText(item.status)}</Badge><span className="font-mono text-[11px] text-[var(--color-text-muted)]">{item.runMode}</span></div><div className="mt-1 truncate font-mono text-xs text-[var(--color-text-secondary)]">{item.runId}</div></div><div className="min-w-[140px] text-xs text-[var(--color-text-muted)]"><div>{formatDesignerDateTime(item.endedAt || item.startedAt || item.createdAt)}</div><div className="mt-1">{item.stepCount} steps / {item.durationMs}ms</div></div><Button size="sm" variant={active ? 'secondary' : 'ghost'} onClick={() => onOpenRun(item.runId)} loading={actionBusy === `history:${item.runId}`} title="查看这次运行的步骤日志">{actionBusy !== `history:${item.runId}` ? <Eye className="h-3.5 w-3.5" /> : null}查看日志</Button></div>
      })}</div>}
    </div>
  )
}

function FrameAwareStepSummary({ step }: { step: ProtoRpaDesignerStepLog }) {
  const meta = recordFromUnknown(step.output?.frameAware)
  if (Object.keys(meta).length === 0) return null
  const targetUrl = stringFromUnknown(meta.targetUrl)
  const requestedTargetUrl = stringFromUnknown(meta.requestedTargetUrl)
  const targetId = stringFromUnknown(meta.targetId)
  const requestedTargetId = stringFromUnknown(meta.requestedTargetId)
  const targetType = stringFromUnknown(meta.targetType) || 'page'
  const matched = stringFromUnknown(meta.targetMatched) || 'current'
  const frameDepth = numberFromUnknown(meta.framePathDepth, 0)
  const shadowDepth = numberFromUnknown(meta.shadowPathDepth, 0)
  const lookupError = stringFromUnknown(meta.targetLookupError)
  const urlCandidates = arrayFromUnknown(meta.targetUrlCandidates).map(stringFromUnknown).filter(Boolean)
  const selectorFallback = recordFromUnknown(meta.selectorFallback)
  const selectorFallbackUsed = configToBool(selectorFallback.used)
  const showContext = configToBool(meta.frameAware) || matched !== 'current' || frameDepth > 0 || shadowDepth > 0 || requestedTargetId || requestedTargetUrl || selectorFallbackUsed
  if (!showContext) return null
  const targetLine = targetUrl || targetId || '当前页面'
  const requestedLine = requestedTargetUrl || requestedTargetId || ''
  const fallbackSelector = stringFromUnknown(selectorFallback.selector)
  const fallbackOriginal = stringFromUnknown(selectorFallback.originalSelector)
  const fallbackSource = stringFromUnknown(selectorFallback.source)
  const fallbackIndex = numberFromUnknown(selectorFallback.candidateIndex, -1)
  const fallbackLabel = stringFromUnknown(selectorFallback.candidateLabel)
  return <div className="mt-2 rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] px-2 py-1.5 text-[11px] leading-5"><div className="flex flex-wrap items-center gap-1.5"><Badge variant={frameAwareMatchedBadgeVariant(matched)} size="sm">{frameAwareMatchedText(matched)}</Badge><span className="truncate text-[var(--color-text-secondary)]">{targetType}</span></div><div className="mt-1 truncate font-mono text-[var(--color-text-muted)]" title={targetLine}>{targetLine}</div>{requestedLine && requestedLine !== targetLine ? <div className="truncate text-[var(--color-text-muted)]" title={requestedLine}>请求：{requestedLine}</div> : null}{frameDepth > 0 || shadowDepth > 0 ? <div className="text-[var(--color-text-muted)]">Frame {frameDepth} / Shadow {shadowDepth}</div> : null}{urlCandidates.length > 1 ? <div className="truncate text-[var(--color-text-muted)]" title={urlCandidates.join('\n')}>URL 候选 {urlCandidates.length} 个</div> : null}{selectorFallbackUsed ? <div className="mt-1 rounded border border-[var(--color-warning)]/30 bg-[var(--color-warning)]/10 px-2 py-1 text-[var(--color-text-secondary)]"><div className="flex flex-wrap items-center gap-1.5"><Badge variant="warning" size="sm">选择器兜底</Badge><span className="truncate">{fallbackSource || 'candidate'}{fallbackIndex >= 0 ? ` #${fallbackIndex}` : ''}{fallbackLabel ? ` / ${fallbackLabel}` : ''}</span></div><div className="mt-1 truncate font-mono text-[var(--color-text-muted)]" title={fallbackSelector}>{fallbackSelector || '-'}</div>{fallbackOriginal && fallbackOriginal !== fallbackSelector ? <div className="truncate font-mono text-[var(--color-text-muted)]" title={fallbackOriginal}>原：{fallbackOriginal}</div> : null}</div> : null}{lookupError ? <div className="truncate text-[var(--color-error)]" title={lookupError}>Target 查询失败</div> : null}</div>
}

function StepOutputInsight({ step }: { step: ProtoRpaDesignerStepLog }) {
  const items = designerStepOutputInsightItems(step)
  if (items.length === 0) return null
  return <div className="mt-2 rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] px-2 py-1.5 text-[11px] leading-5"><div className="mb-1 flex items-center gap-1.5 text-[var(--color-text-muted)]"><SlidersHorizontal className="h-3.5 w-3.5" />运行摘要</div><div className="space-y-1">{items.map((item, index) => <div key={`${item.label}-${index}`} className="flex min-w-0 items-center gap-1.5">{item.badge ? <Badge variant={item.badge} size="sm">{item.label}</Badge> : <span className="shrink-0 text-[var(--color-text-muted)]">{item.label}</span>}<span className="min-w-0 truncate text-[var(--color-text-secondary)]" title={item.value}>{item.value}</span></div>)}</div></div>
}

function LogJsonBlock({ title, value, compact }: { title: string; value: unknown; compact?: boolean }) {
  return <div className="min-w-0 rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] px-3 py-2"><div className="mb-1 text-[11px] font-medium text-[var(--color-text-muted)]">{title}</div><pre className={['overflow-auto whitespace-pre-wrap break-words font-mono text-[11px] leading-5 text-[var(--color-text-secondary)]', compact ? 'max-h-28' : 'max-h-44'].join(' ')}>{formatLogJson(value)}</pre></div>
}
