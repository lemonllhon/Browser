import { useCallback, useEffect, useState } from 'react'
import { AlertTriangle, Bot, ChevronDown, ChevronRight, GitMerge, RefreshCw } from 'lucide-react'
import {
  getRpaDesignerAIAgentRunDetail,
  listRpaDesignerAIAgentRuns,
  listRpaDesignerAIFailureChains,
  solidifyRpaDesignerAIAgentTrace,
} from '../../../shared/ipc/rpaDesigner'
import type { ProtoRpaDesignerAIAgentRun, ProtoRpaDesignerAIAgentStep, ProtoRpaDesignerAIFailureChain } from '../../../shared/ipc/rpaDesigner'
import { formatDesignerDateTime } from '../components/rpa-designer/logs/runModel'
import { Button, toast } from '../../../shared/components'

// AI 接管记录列表：展示当前工作流最近的 Agent 运行（ai-agent 节点 + 失败接管），
// 点击展开每一步工具调用明细。数据来自 rpa_ai_agent_runs / rpa_ai_agent_steps。

function statusBadgeClass(status: string): string {
  switch (status) {
    case 'success':
      return 'border-[var(--color-success)]/40 bg-[var(--color-success)]/15 text-[var(--color-success)]'
    case 'needs_user':
    case 'budget_exceeded':
    case 'paused':
      return 'border-[var(--color-warning)]/40 bg-[var(--color-warning)]/15 text-[var(--color-warning)]'
    case 'failed':
      return 'border-[var(--color-danger)]/40 bg-[var(--color-danger)]/15 text-[var(--color-danger)]'
    default:
      return 'border-[var(--color-border-strong)] bg-[var(--color-bg-muted)] text-[var(--color-text-muted)]'
  }
}

const statusLabels: Record<string, string> = {
  success: '成功',
  failed: '失败',
  needs_user: '待人工',
  budget_exceeded: '步数耗尽',
  paused: '已暂停',
  cancelled: '已取消',
  running: '运行中',
}

function kindLabel(kind: string): string {
  return kind === 'takeover' ? '失败接管' : 'AI 节点'
}

type TakeoverView = 'runs' | 'chains'

export function AssistantTakeoverList({ workflowId, anchorNodeId, onSolidifyNodes }: { workflowId: string; anchorNodeId?: string; onSolidifyNodes?: (nodes: unknown[], edges: unknown[]) => void }) {
  const [view, setView] = useState<TakeoverView>('runs')
  const [runs, setRuns] = useState<ProtoRpaDesignerAIAgentRun[]>([])
  const [chains, setChains] = useState<ProtoRpaDesignerAIFailureChain[]>([])
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [expandedRunId, setExpandedRunId] = useState('')
  const [steps, setSteps] = useState<ProtoRpaDesignerAIAgentStep[]>([])
  const [stepsLoading, setStepsLoading] = useState(false)
  const [expandedChainId, setExpandedChainId] = useState('')

  const refresh = useCallback(async () => {
    setLoading(true)
    setError('')
    try {
      const [runList, chainList] = await Promise.all([
        listRpaDesignerAIAgentRuns(workflowId, 50),
        listRpaDesignerAIFailureChains(workflowId, 50).catch(() => []),
      ])
      setRuns(runList)
      setChains(chainList)
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : '读取 AI 接管记录失败')
    } finally {
      setLoading(false)
    }
  }, [workflowId])

  useEffect(() => {
    setExpandedRunId('')
    setExpandedChainId('')
    setSteps([])
    void refresh()
  }, [refresh])

  async function toggleRun(run: ProtoRpaDesignerAIAgentRun) {
    if (expandedRunId === run.runId) {
      setExpandedRunId('')
      setSteps([])
      return
    }
    setExpandedRunId(run.runId)
    setStepsLoading(true)
    try {
	  const detail = await getRpaDesignerAIAgentRunDetail(workflowId, run.runId)
      setSteps(detail.steps)
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : '读取运行明细失败')
      setSteps([])
    } finally {
      setStepsLoading(false)
    }
  }

  async function solidify(run: ProtoRpaDesignerAIAgentRun) {
    try {
	  const result = await solidifyRpaDesignerAIAgentTrace({ runId: run.runId, workflowId, afterNodeId: anchorNodeId || '', x: 120, y: 120 })
      onSolidifyNodes?.(result.nodes, result.edges)
      toast.success(`已把 ${result.count} 个成功步骤固化为普通节点，请检查后保存`)
    } catch (caught) {
      toast.error(caught instanceof Error ? caught.message : '固化 AI 轨迹失败')
    }
  }

  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <div className="flex items-center justify-between gap-2 border-b border-[var(--color-border-muted)] px-3 py-2">
        <div className="flex items-center gap-1">
          <button
            type="button"
            className={`rounded-md px-2 py-1 text-xs ${view === 'runs' ? 'bg-[var(--color-accent-muted)] font-medium text-[var(--color-accent)]' : 'text-[var(--color-text-muted)] hover:bg-[var(--color-bg-muted)]'}`}
            onClick={() => setView('runs')}
          >
            Agent 运行
          </button>
          <button
            type="button"
            className={`rounded-md px-2 py-1 text-xs ${view === 'chains' ? 'bg-[var(--color-accent-muted)] font-medium text-[var(--color-accent)]' : 'text-[var(--color-text-muted)] hover:bg-[var(--color-bg-muted)]'}`}
            onClick={() => setView('chains')}
          >
            失败上下文{chains.length > 0 ? ` (${chains.length})` : ''}
          </button>
        </div>
        <button
          type="button"
          className="flex h-7 items-center gap-1 rounded-md px-2 text-xs text-[var(--color-text-muted)] hover:bg-[var(--color-bg-muted)] disabled:opacity-50"
          onClick={() => void refresh()}
          disabled={loading}
        >
          <RefreshCw className={`h-3 w-3 ${loading ? 'animate-spin' : ''}`} />
          刷新
        </button>
      </div>
      {error ? <div className="px-3 py-2 text-xs text-[var(--color-danger)]">{error}</div> : null}
      {view === 'runs' && !loading && runs.length === 0 && !error ? (
        <div className="flex flex-1 flex-col items-center justify-center gap-2 px-6 text-center">
          <Bot className="h-6 w-6 text-[var(--color-text-muted)]" />
          <p className="text-xs text-[var(--color-text-muted)]">暂无 AI 接管记录。开启「失败时由 AI 接管」后，运行中由 AI 执行的节点与失败接管会显示在这里。</p>
        </div>
      ) : null}
      {view === 'chains' && !loading && chains.length === 0 && !error ? (
        <div className="flex flex-1 flex-col items-center justify-center gap-2 px-6 text-center">
          <AlertTriangle className="h-6 w-6 text-[var(--color-text-muted)]" />
          <p className="text-xs text-[var(--color-text-muted)]">暂无失败上下文记录。开启接管后每次节点失败（含 AI 分析结论与当时上下文）会记录在这里。</p>
        </div>
      ) : null}
      <div className="min-h-0 flex-1 overflow-y-auto">
        {view === 'chains' ? chains.map(chain => {
          const chainKey = `${chain.runId}-${chain.createdAt}-${chain.nodeId}`
          return (
          <div key={chainKey} className="border-b border-[var(--color-border-muted)]">
            <button
              type="button"
              className="flex w-full items-center gap-2 px-3 py-2 text-left text-xs hover:bg-[var(--color-bg-muted)]"
              onClick={() => setExpandedChainId(current => current === chainKey ? '' : chainKey)}
            >
              {expandedChainId === chainKey ? <ChevronDown className="h-3.5 w-3.5 shrink-0" /> : <ChevronRight className="h-3.5 w-3.5 shrink-0" />}
              <span className={`shrink-0 rounded border px-1.5 py-0.5 text-[10px] ${statusBadgeClass(chain.outcome)}`}>{statusLabels[chain.outcome] || chain.outcome || '已记录'}</span>
              <span className="shrink-0 rounded border border-[var(--color-border-strong)] bg-[var(--color-bg-muted)] px-1.5 py-0.5 text-[10px] text-[var(--color-text-secondary)]">{chain.classification}</span>
              <span className="min-w-0 flex-1 truncate text-[var(--color-text-secondary)]" title={chain.summary}>{chain.summary || `${chain.nodeType} 失败`}</span>
              <span className="shrink-0 text-[10px] text-[var(--color-text-muted)]">{formatDesignerDateTime(chain.createdAt)}</span>
            </button>
            {expandedChainId === chainKey ? (
              <div className="space-y-1.5 bg-[var(--color-bg-muted)]/40 px-3 pb-2 pt-1">
                <div className="text-[10px] text-[var(--color-text-muted)]">运行 {chain.runId} · 节点 {chain.nodeId}（{chain.nodeType}）</div>
                <BundleDetail title="失败节点" value={chain.bundle.failedNode} />
                <BundleDetail title="上游节点（意图来源）" value={chain.bundle.upstream} />
                <BundleDetail title="下游节点（期望目标）" value={chain.bundle.downstream} />
                <BundleDetail title="页面观察" value={chain.bundle.page} />
                {typeof chain.bundle.error === 'string' && chain.bundle.error ? (
                  <div className="text-[10px] leading-4 text-[var(--color-danger)]">错误：{chain.bundle.error}</div>
                ) : null}
                {chain.summary ? <div className="text-[10px] leading-4 text-[var(--color-text-secondary)]">{chain.summary}</div> : null}
              </div>
            ) : null}
          </div>
          )
        }) : runs.map(run => (
          <div key={run.runId} className="border-b border-[var(--color-border-muted)]">
            <button
              type="button"
              className="flex w-full items-center gap-2 px-3 py-2 text-left text-xs hover:bg-[var(--color-bg-muted)]"
              onClick={() => void toggleRun(run)}
            >
              {expandedRunId === run.runId ? <ChevronDown className="h-3.5 w-3.5 shrink-0" /> : <ChevronRight className="h-3.5 w-3.5 shrink-0" />}
              <span className="shrink-0 rounded border border-[var(--color-border-strong)] bg-[var(--color-bg-muted)] px-1.5 py-0.5 text-[10px] text-[var(--color-text-secondary)]">{kindLabel(run.kind)}</span>
              <span className={`shrink-0 rounded border px-1.5 py-0.5 text-[10px] ${statusBadgeClass(run.status)}`}>{statusLabels[run.status] || run.status}</span>
              <span className="min-w-0 flex-1 truncate text-[var(--color-text-secondary)]">{run.summary || run.objective}</span>
              <span className="shrink-0 text-[10px] text-[var(--color-text-muted)]">{run.stepCount}/{run.maxSteps || '∞'} 步</span>
            </button>
            {expandedRunId === run.runId ? (
              <div className="space-y-1 bg-[var(--color-bg-muted)]/40 px-3 pb-2 pt-1">
                <div className="text-[10px] text-[var(--color-text-muted)]">
                  {formatDesignerDateTime(run.startedAt)} · {run.durationMs}ms · 节点 {run.nodeId}
                </div>
                {run.stopReason ? <div className="text-[10px] text-[var(--color-text-muted)]">停止原因：{run.stopReason}</div> : null}
                {run.status === 'success' && onSolidifyNodes ? (
                  <Button size="sm" variant="secondary" onClick={() => void solidify(run)}>
                    <GitMerge className="h-3.5 w-3.5" />固化为普通节点
                  </Button>
                ) : null}
                {stepsLoading ? <div className="text-[10px] text-[var(--color-text-muted)]">读取明细…</div> : null}
                {!stepsLoading && steps.length === 0 ? <div className="text-[10px] text-[var(--color-text-muted)]">无步骤明细</div> : null}
                {steps.map(step => (
                  <div key={`${step.runId}-${step.stepIndex}`} className="flex items-start gap-2 text-[10px]">
                    <span className="w-4 shrink-0 text-right text-[var(--color-text-muted)]">{step.stepIndex}</span>
                    <span className={`shrink-0 font-medium ${step.ok ? 'text-[var(--color-success)]' : 'text-[var(--color-danger)]'}`}>{step.tool}</span>
                    <span className="min-w-0 flex-1 text-[var(--color-text-secondary)]">{step.error || step.summary || (step.ok ? '完成' : '失败')}</span>
                    <span className="shrink-0 text-[var(--color-text-muted)]">{step.durationMs}ms</span>
                  </div>
                ))}
              </div>
            ) : null}
          </div>
        ))}
      </div>
    </div>
  )
}

// 失败上下文 bundle 子项：数组渲染为多行，对象渲染为键值摘要，其余跳过。
function BundleDetail({ title, value }: { title: string; value: unknown }) {
  if (!value || typeof value !== 'object') return null
  const items = Array.isArray(value) ? value : [value]
  const rows = items.filter(item => item && typeof item === 'object') as Array<Record<string, unknown>>
  if (rows.length === 0) return null
  return (
    <div>
      <div className="text-[10px] font-medium text-[var(--color-text-muted)]">{title}</div>
      <div className="mt-0.5 space-y-1">
        {rows.map((row, index) => (
          <div key={index} className="rounded bg-[var(--color-bg-primary)] px-2 py-1 text-[10px] leading-4">
            <span className="font-medium text-[var(--color-text-primary)]">{typeof row.label === 'string' && row.label ? row.label : typeof row.type === 'string' ? row.type : `#${index + 1}`}</span>
            <span className="ml-1.5 text-[var(--color-text-muted)]">{typeof row.type === 'string' && row.label ? `(${row.type})` : ''}</span>
            {row.config && typeof row.config === 'object' ? (
              <span className="ml-1.5 text-[var(--color-text-secondary)]">{Object.keys(row.config as Record<string, unknown>).slice(0, 6).map(key => `${key}=${stringifyBrief((row.config as Record<string, unknown>)[key])}`).join('　')}</span>
            ) : null}
          </div>
        ))}
      </div>
    </div>
  )
}

function stringifyBrief(value: unknown): string {
  if (value === null || value === undefined) return ''
  if (typeof value === 'string') return value.length > 40 ? `${value.slice(0, 40)}…` : value
  if (typeof value === 'number' || typeof value === 'boolean') return String(value)
  return ''
}
