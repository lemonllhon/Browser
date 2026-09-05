import { useEffect, useState } from 'react'
import { ExternalLink, History, RefreshCw, Settings, Trash2 } from 'lucide-react'
import { Badge, Button } from '../../../shared/components'
import {
  clearRpaAssistantSessions,
  getRpaAssistantProviderSettings,
  listRpaAssistantSessions,
  loadRpaAssistantSession,
  type RpaAssistantClearResult,
  type RpaAssistantSessionSummary,
} from '../../../shared/backend/client'

export type AssistantSessionAPI = {
  list: typeof listRpaAssistantSessions
  load: typeof loadRpaAssistantSession
  clear: typeof clearRpaAssistantSessions
  settings: typeof getRpaAssistantProviderSettings
}

const defaultSessionAPI: AssistantSessionAPI = { list: listRpaAssistantSessions, load: loadRpaAssistantSession, clear: clearRpaAssistantSessions, settings: getRpaAssistantProviderSettings }

export function AssistantSessionList({ onOpenSettings, onOpenRun, onResumeSession, currentWorkflowId = '', api = defaultSessionAPI }: { onOpenSettings: () => void; onOpenRun: (runId: string) => void; onResumeSession?: (sessionId: string) => Promise<void>; currentWorkflowId?: string; api?: AssistantSessionAPI }) {
  const [sessions, setSessions] = useState<RpaAssistantSessionSummary[]>([])
	const [nextBefore, setNextBefore] = useState('')
  const [selected, setSelected] = useState<RpaAssistantSessionSummary | null>(null)
  const [retentionEnabled, setRetentionEnabled] = useState(false)
  const [retentionDays, setRetentionDays] = useState(0)
  const [loading, setLoading] = useState(true)
  const [clearing, setClearing] = useState(false)
  const [clearResult, setClearResult] = useState<RpaAssistantClearResult | null>(null)
  const [error, setError] = useState('')

  async function refresh() {
    setLoading(true)
    setError('')
    try {
      const [page, provider] = await Promise.all([api.list(), api.settings()])
      setSessions(page.sessions)
	  setNextBefore(page.nextBefore || '')
      setRetentionEnabled(provider.conversationRetentionEnabled)
      setRetentionDays(provider.conversationRetentionDays)
      if (selected && !page.sessions.some(item => item.sessionId === selected.sessionId)) setSelected(null)
    } catch (cause) {
      setError(errorMessage(cause))
    } finally {
      setLoading(false)
    }
  }

	async function loadMore() {
	  if (!nextBefore || loading) return
	  setLoading(true)
	  setError('')
	  try {
		const page = await api.list(nextBefore)
		setSessions(current => [...current, ...page.sessions.filter(item => !current.some(existing => existing.sessionId === item.sessionId))])
		setNextBefore(page.nextBefore || '')
	  } catch (cause) {
		setError(errorMessage(cause))
	  } finally {
		setLoading(false)
	  }
	}

  useEffect(() => { void refresh() }, [])

  async function openSession(sessionId: string) {
    setError('')
    try {
      setSelected(await api.load(sessionId))
    } catch (cause) {
      setError(errorMessage(cause))
    }
  }

  async function clearHistory() {
    if (!window.confirm('确定清除本机助手会话吗？修复次数与 RPA 运行历史不会清除。')) return
    setClearing(true)
    setError('')
    try {
      const result = await api.clear()
      setClearResult(result)
      setSessions([])
      setSelected(null)
    } catch (cause) {
      setError(errorMessage(cause))
    } finally {
      setClearing(false)
    }
  }

  return (
    <div className="min-h-0 flex-1 overflow-auto" data-rpa-assistant-sessions="true">
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[var(--color-border-muted)] px-3 py-2.5">
        <div className="flex items-center gap-2 text-xs text-[var(--color-text-secondary)]"><History className="h-3.5 w-3.5" /><span>{sessions.length} 个本机会话</span><Badge variant={retentionEnabled ? 'success' : 'default'}>{retentionEnabled ? `${retentionDays} 天` : '不保留'}</Badge></div>
        <div className="flex gap-1"><button type="button" className="flex h-8 w-8 items-center justify-center rounded-md hover:bg-[var(--color-bg-muted)]" onClick={() => void refresh()} title="刷新会话" aria-label="刷新会话"><RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} /></button><button type="button" className="flex h-8 w-8 items-center justify-center rounded-md hover:bg-[var(--color-bg-muted)]" onClick={onOpenSettings} title="会话保留设置" aria-label="会话保留设置"><Settings className="h-3.5 w-3.5" /></button><button type="button" className="flex h-8 w-8 items-center justify-center rounded-md text-[var(--color-error)] hover:bg-[var(--color-error)]/10" onClick={() => void clearHistory()} title="清除助手历史" aria-label="清除助手历史" disabled={clearing}><Trash2 className="h-3.5 w-3.5" /></button></div>
      </div>
      {error ? <p className="m-3 break-words text-xs text-[var(--color-error)]">{error}</p> : null}
      {clearResult ? <p className="m-3 text-xs text-[var(--color-success)]">已清除 {clearResult.deletedSessions} 个会话，物理擦除{clearResult.physicalErasureComplete ? '完成' : '未完成'}</p> : null}
      {selected ? (
        <div className="space-y-3 px-3 py-3">
          <Button size="sm" variant="ghost" onClick={() => setSelected(null)}>返回会话列表</Button>
          <div><div className="text-sm font-semibold text-[var(--color-text-primary)]">{selected.redactedUserText || selected.decision || '助手会话'}</div><div className="mt-1 font-mono text-[11px] text-[var(--color-text-muted)]">{selected.sessionId}</div></div>
		  {selected.redactedAssistantText ? <p className="whitespace-pre-wrap break-words text-xs text-[var(--color-text-secondary)]">{selected.redactedAssistantText}</p> : null}
          <div className="grid grid-cols-2 gap-2 text-xs text-[var(--color-text-secondary)]"><div>Provider<br /><span className="text-[var(--color-text-muted)]">{selected.provider || '-'}</span></div><div>Model<br /><span className="text-[var(--color-text-muted)]">{selected.model || '-'}</span></div><div>Protocol<br /><span className="text-[var(--color-text-muted)]">{selected.protocol || '-'}</span></div><div>Events<br /><span className="text-[var(--color-text-muted)]">{selected.eventCount}</span></div></div>
		  {selected.usage ? <div className="text-xs text-[var(--color-text-secondary)]">Usage<br /><span className="text-[var(--color-text-muted)]">{formatUsage(selected.usage)}</span></div> : null}
	          {onResumeSession && selected.sessionId.startsWith('assistant-session-') ? <Button size="sm" disabled={Boolean(currentWorkflowId && selected.workflowId !== currentWorkflowId)} onClick={async () => { try { await onResumeSession(selected.sessionId) } catch (cause) { setError(errorMessage(cause)) } }}>继续此会话</Button> : null}
	          {selected.sessionId.startsWith('repair-session-') ? <Badge variant="warning">修复会话仅供查看</Badge> : null}
          {selected.runId ? selected.runAvailable ? <Button size="sm" variant="secondary" onClick={() => onOpenRun(selected.runId)}><ExternalLink className="h-3.5 w-3.5" />打开运行</Button> : <Badge variant="warning">运行记录不可用</Badge> : null}
          <div className="divide-y divide-[var(--color-border-muted)] border-y border-[var(--color-border-muted)]">{(selected.events || []).map(event => <div key={`${event.requestId}-${event.globalSequence}`} className="py-2 text-xs"><div className="flex justify-between gap-2"><span className="font-medium text-[var(--color-text-secondary)]">{event.eventType}</span><span className="text-[var(--color-text-muted)]">{event.stage}</span></div><div className="mt-1 text-[11px] text-[var(--color-text-muted)]">{new Date(event.createdAt).toLocaleString()}</div></div>)}</div>
        </div>
      ) : (
        <div className="divide-y divide-[var(--color-border-muted)]">{sessions.map(session => <button key={session.sessionId} type="button" className="block w-full px-3 py-3 text-left hover:bg-[var(--color-bg-muted)]" onClick={() => void openSession(session.sessionId)}><div className="flex items-center justify-between gap-2"><span className="min-w-0 truncate text-sm font-medium text-[var(--color-text-primary)]">{session.redactedUserText || session.decision || '助手会话'}</span><Badge variant={session.status === 'run_unavailable' ? 'warning' : 'default'}>{session.eventCount}</Badge></div><div className="mt-1 flex justify-between gap-2 text-[11px] text-[var(--color-text-muted)]"><span className="truncate">{session.model || session.provider || '-'}</span><span className="shrink-0">{new Date(session.updatedAt).toLocaleDateString()}</span></div></button>)}</div>
      )}
      {!loading && !selected && sessions.length === 0 ? <p className="px-3 py-8 text-center text-xs text-[var(--color-text-muted)]">暂无保留的助手会话</p> : null}
	  {!selected && nextBefore ? <div className="border-t border-[var(--color-border-muted)] p-3"><Button size="sm" variant="ghost" className="w-full" loading={loading} onClick={() => void loadMore()}>加载更多</Button></div> : null}
    </div>
  )
}

function errorMessage(error: unknown): string {
  const candidate = error as { message?: unknown }
  return typeof candidate?.message === 'string' ? candidate.message : '会话操作失败'
}

function formatUsage(usage: Record<string, unknown>): string {
  const input = typeof usage.inputTokens === 'number' ? usage.inputTokens : 0
  const output = typeof usage.outputTokens === 'number' ? usage.outputTokens : 0
  const total = typeof usage.totalTokens === 'number' ? usage.totalTokens : input + output
  return `${input} in / ${output} out / ${total} total`
}
