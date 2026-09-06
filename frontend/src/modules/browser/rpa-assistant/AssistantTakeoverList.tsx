import { useCallback, useEffect, useState } from 'react'
import { Bot, ChevronDown, ChevronRight, GitMerge, RefreshCw } from 'lucide-react'
import {
  getRpaDesignerAIAgentRunDetail,
  listRpaDesignerAIAgentRuns,
  solidifyRpaDesignerAIAgentTrace,
} from '../../../shared/ipc/rpaDesigner'
import type { ProtoRpaDesignerAIAgentRun, ProtoRpaDesignerAIAgentStep } from '../../../shared/ipc/rpaDesigner'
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

export function AssistantTakeoverList({ workflowId, anchorNodeId, onSolidifyNodes }: { workflowId: string; anchorNodeId?: string; onSolidifyNodes?: (nodes: unknown[], edges: unknown[]) => void }) {
  const [runs, setRuns] = useState<ProtoRpaDesignerAIAgentRun[]>([])
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [expandedRunId, setExpandedRunId] = useState('')
  const [steps, setSteps] = useState<ProtoRpaDesignerAIAgentStep[]>([])
  const [stepsLoading, setStepsLoading] = useState(false)

  const refresh = useCallback(async () => {
    setLoading(true)
    setError('')
    try {
      setRuns(await listRpaDesignerAIAgentRuns(workflowId, 50))
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : '读取 AI 接管记录失败')
    } finally {
      setLoading(false)
    }
  }, [workflowId])

  useEffect(() => {
    setExpandedRunId('')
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
      const detail = await getRpaDesignerAIAgentRunDetail(run.runId)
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
      const result = await solidifyRpaDesignerAIAgentTrace({ runId: run.runId, afterNodeId: anchorNodeId || '', x: 120, y: 120 })
      onSolidifyNodes?.(result.nodes, result.edges)
      toast.success(`已把 ${result.count} 个成功步骤固化为普通节点，请检查后保存`)
    } catch (caught) {
      toast.error(caught instanceof Error ? caught.message : '固化 AI 轨迹失败')
    }
  }

  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <div className="flex items-center justify-between gap-2 border-b border-[var(--color-border-muted)] px-3 py-2">
        <span className="text-xs font-semibold text-[var(--color-text-primary)]">AI 接管记录</span>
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
      {!loading && runs.length === 0 && !error ? (
        <div className="flex flex-1 flex-col items-center justify-center gap-2 px-6 text-center">
          <Bot className="h-6 w-6 text-[var(--color-text-muted)]" />
          <p className="text-xs text-[var(--color-text-muted)]">暂无 AI 接管记录。开启「失败时由 AI 接管」后，运行中由 AI 执行的节点与失败接管会显示在这里。</p>
        </div>
      ) : null}
      <div className="min-h-0 flex-1 overflow-y-auto">
        {runs.map(run => (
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
