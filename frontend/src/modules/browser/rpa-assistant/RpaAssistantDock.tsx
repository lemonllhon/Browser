import { useEffect, useRef, useState } from 'react'
import { Bot, History, Settings, X } from 'lucide-react'
import type { useRpaAssistant } from './useRpaAssistant'
import type { RpaAssistantScreenshotMetadata } from '../../../shared/backend/client'
import { AssistantWorkspace } from './AssistantWorkspace'
import { AssistantSessionList } from './AssistantSessionList'

type Controller = ReturnType<typeof useRpaAssistant>

export function RpaAssistantDock({ assistant, selectedNodeCount, screenshotMetadata, recentFailure, onOpenSettings, onTrialRun, onOpenRun }: {
  assistant: Controller
  selectedNodeCount: number
  screenshotMetadata: RpaAssistantScreenshotMetadata | null
  recentFailure?: string
  onOpenSettings: () => void
  onTrialRun: () => void
  onOpenRun: (runId: string) => void
}) {
  const [width, setWidth] = useState(400)
  const [view, setView] = useState<'assistant' | 'sessions'>('assistant')
  const dragStart = useRef<{ x: number; width: number } | null>(null)

  useEffect(() => {
    function move(event: PointerEvent) {
      if (!dragStart.current) return
      setWidth(Math.max(380, Math.min(420, dragStart.current.width + dragStart.current.x - event.clientX)))
    }
    function stop() { dragStart.current = null }
    window.addEventListener('pointermove', move)
    window.addEventListener('pointerup', stop)
    return () => {
      window.removeEventListener('pointermove', move)
      window.removeEventListener('pointerup', stop)
    }
  }, [])

  if (!assistant.state.open) return null
  return (
    <aside
      className="relative z-40 ml-2 flex h-[calc(100vh-230px)] min-h-[660px] shrink-0 flex-col overflow-hidden border border-[var(--color-border-default)] bg-[var(--color-bg-surface)] shadow-lg max-xl:fixed max-xl:inset-y-3 max-xl:right-3 max-xl:ml-0 max-xl:h-auto max-xl:min-h-0 max-xl:max-w-[calc(100vw-24px)]"
      style={{ width }}
      data-rpa-assistant-dock="true"
    >
      <button
        type="button"
        className="absolute -left-1 top-0 hidden h-full w-2 cursor-col-resize xl:block"
        onPointerDown={event => { dragStart.current = { x: event.clientX, width } }}
        title="Resize assistant"
        aria-label="Resize assistant"
      />
      <header className="flex h-12 shrink-0 items-center gap-2 border-b border-[var(--color-border-muted)] px-3">
        <Bot className="h-4 w-4 text-[var(--color-accent)]" />
        <span className="min-w-0 flex-1 truncate text-sm font-semibold text-[var(--color-text-primary)]">RPA Assistant</span>
        <button type="button" className="flex h-8 w-8 items-center justify-center rounded-md text-[var(--color-text-muted)] hover:bg-[var(--color-bg-muted)]" onClick={() => setView(current => current === 'assistant' ? 'sessions' : 'assistant')} title={view === 'assistant' ? '本机会话' : '返回助手'} aria-label={view === 'assistant' ? '本机会话' : '返回助手'}>{view === 'assistant' ? <History className="h-4 w-4" /> : <Bot className="h-4 w-4" />}</button>
        <button type="button" className="flex h-8 w-8 items-center justify-center rounded-md text-[var(--color-text-muted)] hover:bg-[var(--color-bg-muted)]" onClick={onOpenSettings} title="Model settings" aria-label="Open model settings"><Settings className="h-4 w-4" /></button>
        <button type="button" className="flex h-8 w-8 items-center justify-center rounded-md text-[var(--color-text-muted)] hover:bg-[var(--color-bg-muted)]" onClick={() => void assistant.close()} title="Close assistant"><X className="h-4 w-4" /></button>
      </header>
      {view === 'assistant' ? <AssistantWorkspace
        assistant={assistant}
        selectedNodeCount={selectedNodeCount}
        screenshotMetadata={screenshotMetadata}
        recentFailure={recentFailure}
        onOpenSettings={onOpenSettings}
        onTrialRun={onTrialRun}
      /> : <AssistantSessionList currentWorkflowId={assistant.workflowId} onOpenSettings={onOpenSettings} onOpenRun={onOpenRun} onResumeSession={async sessionId => { await assistant.resumeConversation(sessionId); setView('assistant') }} />}
    </aside>
  )
}
