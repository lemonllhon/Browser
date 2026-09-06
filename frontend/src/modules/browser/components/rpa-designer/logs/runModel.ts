import type {
  ProtoRpaDesignerRunEvent,
  ProtoRpaDesignerRunResult,
  ProtoRpaDesignerStepLog,
} from '../../../../../shared/ipc/rpaDesigner'
import { designerStepOutputInsightText } from './runInsights'

export type DesignerExportFormat = 'json' | 'csv' | 'plain-text'

export function createDesignerRunId(): string {
  return `designer-run-${Date.now()}-${Math.random().toString(36).slice(2, 8)}`
}

export function mergeDesignerRunEvent(current: ProtoRpaDesignerRunResult | null, event: ProtoRpaDesignerRunEvent): ProtoRpaDesignerRunResult {
  if (event.run) return event.run

  const base: ProtoRpaDesignerRunResult = current && (!event.runId || current.runId === event.runId)
    ? current
    : {
        runId: event.runId,
        status: event.status === 'failed' || event.status === 'cancelled' || event.status === 'paused' ? event.status : 'running',
        runMode: 'workflow',
        startNodeId: '',
        profileId: '',
        targetUrl: '',
        startedAt: new Date().toISOString(),
        endedAt: '',
        durationMs: 0,
        steps: [],
        variables: {},
      }

  if (event.runId && base.runId && event.runId !== base.runId) return base

  const steps = event.step ? upsertDesignerStep(base.steps, event.step) : base.steps
  const nextStatus = nextDesignerRunStatusFromEvent(base.status, event)
  const final = isDesignerRunFinalStatus(nextStatus) || isDesignerRunFinalEvent(event.eventType)
  const endedAt = final && !base.endedAt ? new Date().toISOString() : base.endedAt

  return {
    ...base,
    status: nextStatus,
    endedAt,
    durationMs: final ? elapsedMs(base.startedAt) : base.durationMs,
    error: event.error || base.error,
    steps,
  }
}

export function isDesignerRunFinalStatus(status: string): boolean {
  return status === 'success' || status === 'failed' || status === 'cancelled' || status === 'paused'
}

export function isDesignerRunFinalEvent(eventType: string): boolean {
  return eventType === 'completed' || eventType === 'failed' || eventType === 'cancelled' || eventType === 'paused'
}

export function designerRunStatusText(status: string): string {
  if (status === 'success') return '成功'
  if (status === 'failed') return '失败'
  if (status === 'cancelled') return '已取消'
  if (status === 'paused') return '已暂停'
  if (status === 'running') return '运行中'
  return status || '-'
}

export function designerWorkflowVersionStatusText(status: string): string {
  if (status === 'published') return '已发布'
  if (status === 'restored') return '回滚'
  return '草稿'
}

export function designerWorkflowVersionBadgeVariant(status: string): 'default' | 'success' | 'warning' | 'info' {
  if (status === 'published') return 'success'
  if (status === 'restored') return 'warning'
  if (status === 'draft') return 'info'
  return 'default'
}

export function designerRunModeText(mode: string): string {
  if (mode === 'from-node') return '从当前节点运行'
  if (mode === 'single-node') return '运行当前节点'
  if (mode === 'designer-plan') return '计划调度运行'
  if (mode === 'rpa-task') return 'RPA 任务运行'
  return '完整试运行'
}

export function designerRunCompleteText(mode: string): string {
  if (mode === 'from-node') return '已从当前节点运行完成'
  if (mode === 'single-node') return '当前节点运行完成'
  if (mode === 'designer-plan') return '计划调度运行完成'
  if (mode === 'rpa-task') return 'RPA 任务运行完成'
  return 'Designer 试运行完成'
}

export function designerStepStatusText(status: string): string {
  if (status === 'success') return '成功'
  if (status === 'failed') return '失败'
  if (status === 'skipped') return '跳过'
  if (status === 'paused') return '暂停'
  if (status === 'cancelled') return '已取消'
  if (status === 'running') return '运行中'
  return status || '-'
}

export function runStepNodeClass(status: string): string {
  if (status === 'failed') return 'border-[var(--color-error)] bg-[var(--color-error)]/5'
  if (status === 'paused' || status === 'cancelled') return 'border-[var(--color-warning)] bg-[var(--color-warning)]/5'
  if (status === 'success') return 'border-[var(--color-success)] bg-[var(--color-success)]/5'
  if (status === 'skipped') return 'border-[var(--color-border-strong)] bg-[var(--color-bg-secondary)]'
  return ''
}

export function runStepTextClass(status: string): string {
  if (status === 'failed') return 'font-medium text-[var(--color-error)]'
  if (status === 'paused' || status === 'cancelled') return 'font-medium text-[var(--color-warning)]'
  if (status === 'success') return 'font-medium text-[var(--color-success)]'
  return 'font-medium text-[var(--color-text-muted)]'
}

export function designerRunLogPayload(run: ProtoRpaDesignerRunResult) {
  return {
    schemaVersion: 1,
    kind: 'trace-rpa-designer-run-log',
    exportedAt: new Date().toISOString(),
    run,
    taskLog: designerRunTaskLogRecord(run),
  }
}

export function designerRunTaskLogRecord(run: ProtoRpaDesignerRunResult) {
  return {
    runId: run.runId,
    workflowId: run.workflowId || '',
    source: 'designer',
    status: run.status,
    runMode: run.runMode,
    profileId: run.profileId,
    targetUrl: run.targetUrl,
    startedAt: run.startedAt,
    endedAt: run.endedAt,
    durationMs: run.durationMs,
    error: run.error || '',
    stepLogs: run.steps.map((step, index) => ({
      index: index + 1,
      stepId: step.stepId,
      nodeId: step.nodeId,
      nodeType: step.nodeType,
      nodeLabel: step.nodeLabel,
      status: step.status,
      startedAt: step.startedAt,
      endedAt: step.endedAt,
      durationMs: step.durationMs,
      pageUrl: step.pageUrl || '',
      error: step.error || '',
      summary: designerStepOutputInsightText(step),
      input: step.input || {},
      output: step.output || {},
    })),
  }
}

export function designerRunLogToCsv(run: ProtoRpaDesignerRunResult): string {
  const rows = [[
    'runId', 'workflowId', 'status', 'runMode', 'profileId', 'targetUrl', 'startedAt', 'endedAt', 'durationMs',
    'stepIndex', 'stepId', 'nodeId', 'nodeType', 'nodeLabel', 'stepStatus', 'stepStartedAt', 'stepEndedAt',
    'stepDurationMs', 'pageUrl', 'error', 'summary', 'input', 'output',
  ]]
  const steps = run.steps.length > 0 ? run.steps : [{
    stepId: '', nodeId: '', nodeType: '', nodeLabel: '', status: run.status, startedAt: run.startedAt,
    endedAt: run.endedAt, durationMs: run.durationMs, input: {}, output: {}, error: run.error || '', pageUrl: '',
  } as ProtoRpaDesignerStepLog]
  steps.forEach((step, index) => {
    rows.push([
      run.runId, run.workflowId || '', run.status, run.runMode, run.profileId, run.targetUrl, run.startedAt, run.endedAt,
      String(run.durationMs), String(index + 1), step.stepId, step.nodeId, step.nodeType, step.nodeLabel, step.status,
      step.startedAt, step.endedAt, String(step.durationMs), step.pageUrl || '', step.error || '',
      designerStepOutputInsightText(step), JSON.stringify(step.input || {}), JSON.stringify(step.output || {}),
    ])
  })
  return rows.map(row => row.map(csvCell).join(',')).join('\r\n')
}

export function designerRunLogToPlainText(run: ProtoRpaDesignerRunResult): string {
  const lines = [
    `运行 ID: ${run.runId}`,
    `工作流 ID: ${run.workflowId || '-'}`,
    `状态: ${designerRunStatusText(run.status)}`,
    `模式: ${designerRunModeText(run.runMode)}`,
    `实例: ${run.profileId || '-'}`,
    `目标页面: ${run.targetUrl || '-'}`,
    `开始时间: ${formatDesignerDateTime(run.startedAt)}`,
    `结束时间: ${formatDesignerDateTime(run.endedAt)}`,
    `耗时: ${run.durationMs}ms`,
  ]
  if (run.error) lines.push(`错误: ${run.error}`)
  lines.push('', 'Step Log:')
  if (run.steps.length === 0) {
    lines.push('  暂无 step')
    return lines.join('\n')
  }
  run.steps.forEach((step, index) => {
    lines.push('', `${index + 1}. ${step.nodeLabel || step.nodeId || '-'} (${step.nodeType || '-'})`, `   状态: ${designerStepStatusText(step.status)} / ${step.durationMs}ms`, `   节点 ID: ${step.nodeId || '-'}`, `   页面: ${step.pageUrl || '-'}`)
    if (step.error) lines.push(`   错误: ${step.error}`)
    const summary = designerStepOutputInsightText(step)
    if (summary) lines.push(`   摘要: ${summary}`)
    lines.push(`   输入: ${formatLogJson(step.input || {})}`, `   输出: ${formatLogJson(step.output || {})}`)
  })
  return lines.join('\n')
}

export function normalizeDesignerLogExportFormat(value: string): DesignerExportFormat {
  if (value === 'csv' || value === 'plain-text') return value
  return 'json'
}

export function localDateTimeInputToISOString(value: string): string {
  const text = value.trim()
  if (!text) return ''
  const date = new Date(text)
  if (!Number.isFinite(date.getTime())) return text
  return date.toISOString()
}

export function formatLogJson(value: unknown): string {
  try {
    const text = JSON.stringify(value, (_, item) => typeof item === 'string' && item.length > 1200 ? `${item.slice(0, 1200)}...（已截断 ${item.length} 字符）` : item, 2)
    if (text.length > 5000) return `${text.slice(0, 5000)}\n...（日志内容已截断）`
    return text
  } catch {
    return String(value ?? '')
  }
}

export function formatDesignerDateTime(value: string) {
  if (!value) return '-'
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return value
  return date.toLocaleString('zh-CN', { hour12: false })
}

function upsertDesignerStep(steps: ProtoRpaDesignerStepLog[], step: ProtoRpaDesignerStepLog): ProtoRpaDesignerStepLog[] {
  const index = steps.findIndex(item => item.stepId && item.stepId === step.stepId)
  if (index < 0) return [...steps, step]
  return steps.map((item, itemIndex) => itemIndex === index ? step : item)
}

function nextDesignerRunStatusFromEvent(current: ProtoRpaDesignerRunResult['status'], event: ProtoRpaDesignerRunEvent): ProtoRpaDesignerRunResult['status'] {
  if (event.eventType === 'cancel-requested') return current
  if (event.eventType === 'step') {
    if (event.step?.status === 'paused') return 'paused'
    if (event.step?.status === 'cancelled') return 'cancelled'
    return current
  }
  if (event.status === 'success' || event.status === 'failed' || event.status === 'cancelled' || event.status === 'paused' || event.status === 'running') return event.status
  return current
}

export function elapsedMs(startedAt: string): number {
  const started = Date.parse(startedAt)
  if (!Number.isFinite(started)) return 0
  return Math.max(0, Date.now() - started)
}

function csvCell(value: string): string {
  return `"${String(value ?? '').replace(/"/g, '""')}"`
}
