import { ArrowRight, Minus, Move, Plus, RefreshCw } from 'lucide-react'
import type { RpaAssistantPreview } from '../../../shared/backend/client'

export function PatchChangeList({ preview, focusedChangeId, onFocusChange }: {
  preview: RpaAssistantPreview
  focusedChangeId: string
  onFocusChange: (id: string) => void
}) {
  const changes = [
    ...preview.nodes.map(change => ({ id: change.id, kind: change.kind, label: change.after?.label || change.before?.label || change.id, type: change.after?.type || change.before?.type || '', target: 'node' })),
    ...preview.edges.map(change => ({ id: change.id, kind: change.kind, label: `${change.after?.source || change.before?.source || ''} -> ${change.after?.target || change.before?.target || ''}`, type: '', target: 'edge' })),
  ]
  return (
    <div className="divide-y divide-[var(--color-border-muted)] border-y border-[var(--color-border-muted)]">
      {changes.map(change => {
        const Icon = change.kind === 'added' ? Plus : change.kind === 'removed' ? Minus : change.kind === 'moved' ? Move : RefreshCw
        return (
          <button
            key={`${change.target}-${change.id}`}
            type="button"
            className={[
              'flex w-full items-center gap-2 px-1 py-2 text-left text-xs hover:bg-[var(--color-bg-muted)]',
              focusedChangeId === change.id ? 'bg-[var(--color-accent-muted)] text-[var(--color-accent)]' : 'text-[var(--color-text-secondary)]',
            ].join(' ')}
            onClick={() => onFocusChange(change.id)}
            title={`Focus ${change.target} change`}
          >
            <Icon className="h-3.5 w-3.5 shrink-0" />
            <span className="min-w-0 flex-1 truncate">{change.label}</span>
            {change.type === 'email' ? (
              <span className="shrink-0 rounded border border-[var(--color-warning)]/40 bg-[var(--color-warning)]/15 px-1.5 py-0.5 text-[10px] text-[var(--color-warning)]">待用户配置</span>
            ) : null}
            {change.type === 'ai-agent' ? (
              <span className="shrink-0 rounded border border-[var(--color-accent)]/40 bg-[var(--color-accent-muted)] px-1.5 py-0.5 text-[10px] text-[var(--color-accent)]" title="该片段由 AI 运行时接管执行；运行成功后可在 AI Dock 接管记录中固化为普通节点">AI 接管片段</span>
            ) : null}
            <span className="uppercase opacity-70">{change.kind}</span>
            <ArrowRight className="h-3 w-3 shrink-0" />
          </button>
        )
      })}
    </div>
  )
}
