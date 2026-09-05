import { useEffect, useState } from 'react'
import { AlertTriangle, Camera, Check, FileJson, Globe2, Loader2, MessageCircle, MousePointer2, Play, RotateCcw, Send, Settings, Sparkles, Square } from 'lucide-react'
import { Badge, Button, Modal } from '../../../shared/components'
import type { RpaAssistantClarificationAnswer, RpaAssistantClarificationQuestion } from '../../../shared/ipc'
import type { RpaAssistantScreenshotMetadata } from '../../../shared/backend/client'
import type { useRpaAssistant } from './useRpaAssistant'
import { PatchChangeList } from './PatchChangeList'
import { AssistantImagePicker, pasteImages } from './AssistantImagePicker'

type Controller = ReturnType<typeof useRpaAssistant>

export function AssistantWorkspace({
  assistant,
  selectedNodeCount,
  screenshotMetadata,
  recentFailure,
  onOpenSettings,
  onTrialRun,
}: {
  assistant: Controller
  selectedNodeCount: number
  screenshotMetadata: RpaAssistantScreenshotMetadata | null
  recentFailure?: string
  onOpenSettings: () => void
  onTrialRun: () => void
}) {
  const { state } = assistant
  const screenshotAvailable = Boolean(screenshotMetadata && state.context?.snapshotId)
  const busy = ['context', 'interpretation', 'retrieval', 'generation', 'cancelling', 'applying', 'discarding'].includes(state.status)
  const screenshotChecked = assistant.imagePolicy === 'always' ? screenshotAvailable : assistant.imagePolicy === 'ask' && state.screenshotEnabled
  const imagesDisabled = assistant.imagePolicy === 'never' || busy || state.status === 'patch'
  const selectedImageLimit = 4 - (screenshotChecked ? 1 : 0)
  return (
    <div className="flex min-h-0 flex-1 flex-col overflow-hidden">
      {state.status === 'unconfigured' ? (
        <div className="flex flex-1 flex-col items-center justify-center gap-3 px-6 text-center">
          <Settings className="h-8 w-8 text-[var(--color-text-muted)]" />
          <p className="text-sm font-medium text-[var(--color-text-primary)]">AI model unavailable</p>
          <Button size="sm" onClick={onOpenSettings}><Settings className="h-3.5 w-3.5" />Model settings</Button>
        </div>
      ) : (
        <div className="min-h-0 flex-1 overflow-y-auto px-4 py-3">
          <ModeSelector mode={state.mode} selectedNodeCount={selectedNodeCount} onChange={assistant.setMode} disabled={busy} />
          <div className="mt-3 border-y border-[var(--color-border-muted)] py-2">
            <ContextRow icon={Globe2} label={state.context?.title || 'Current page'} value={state.context ? `${state.context.elementCount} elements / ${state.context.redactedCount} redacted` : 'Capture on request'} />
            <ContextRow icon={FileJson} label="Selected graph" value={`${selectedNodeCount} nodes`} />
            <ContextRow icon={AlertTriangle} label="Recent failure" value={recentFailure || 'None'} />
            <label className="flex min-h-8 items-center gap-2 text-xs text-[var(--color-text-secondary)]">
              <Camera className="h-3.5 w-3.5 shrink-0" />
              <span className="min-w-0 flex-1">Screenshot</span>
              {screenshotMetadata ? <span className="text-[var(--color-text-muted)]">{screenshotMetadata.width}x{screenshotMetadata.height} / {formatBytes(screenshotMetadata.sizeBytes)}</span> : null}
              <input
                type="checkbox"
                checked={screenshotChecked}
                disabled={assistant.imagePolicy !== 'ask' || !screenshotAvailable || busy}
                onChange={event => void assistant.setScreenshotEnabled(event.target.checked)}
                title={assistant.imagePolicy === 'always' ? '系统设置为始终自动授权' : assistant.imagePolicy === 'never' ? '系统设置已禁止图片发送' : screenshotAvailable ? 'Authorize snapshot image for next request' : 'No snapshot image available'}
              />
            </label>
            <p className="pb-1 text-right text-[11px] text-[var(--color-text-muted)]">{assistant.imagePolicy === 'always' ? '始终允许：有截图时自动发送' : assistant.imagePolicy === 'never' ? '从不允许：图片发送已关闭' : '每次询问：仅本次请求生效'}</p>
          </div>

          <ConversationHistory assistant={assistant} />

		  <label className="mt-3 block text-xs font-medium text-[var(--color-text-secondary)]" htmlFor="rpa-assistant-prompt">{state.mode === 'chat' ? 'Message' : 'Outcome'}</label>
          <textarea
            id="rpa-assistant-prompt"
            value={state.prompt}
            disabled={busy || state.status === 'patch'}
            onChange={event => assistant.setPrompt(event.target.value)}
            onPaste={event => pasteImages(event, imagesDisabled, (files, source) => assistant.attachments.addFiles(files, source, selectedImageLimit))}
            className="mt-1 min-h-[92px] w-full resize-y rounded-md border border-[var(--color-border-default)] bg-[var(--color-bg-primary)] px-3 py-2 text-sm text-[var(--color-text-primary)] outline-none focus:border-[var(--color-accent)]"
			placeholder={state.mode === 'chat' ? 'Ask about the page or workflow; images can be pasted here' : 'Describe desired page outcome; images can be pasted here'}
          />
          <AssistantImagePicker attachments={assistant.attachments} disabled={imagesDisabled} maximum={selectedImageLimit} />

          {state.task ? <TaskSummary task={state.task} /> : null}
          {state.status === 'clarification' && state.clarification ? <ClarificationForm clarification={state.clarification} onSubmit={assistant.answerClarification} /> : null}
          {state.admission ? (
            <DraftPreview
              assistant={assistant}
              applying={state.status === 'applying'}
              onTrialRun={onTrialRun}
            />
			) : state.preview && state.status !== 'generation' ? <BlockedPreview preview={state.preview} focusedChangeId={assistant.focusedChangeId} onFocusChange={assistant.focusChange} /> : null}
          {state.error ? <ErrorState code={state.error.code} message={state.error.message} /> : null}
          {state.status === 'applied' ? (
            <div className="mt-4 flex items-center justify-between border-y border-[var(--color-border-muted)] py-3">
              <span className="inline-flex items-center gap-2 text-sm text-[var(--color-success)]"><Check className="h-4 w-4" />Draft applied</span>
              <Button size="sm" variant="secondary" onClick={onTrialRun}><Play className="h-3.5 w-3.5" />Trial run</Button>
            </div>
          ) : null}
        </div>
      )}

      {state.configured ? (
        <div className="flex shrink-0 items-center justify-between gap-2 border-t border-[var(--color-border-muted)] px-4 py-3">
          <span className="min-w-0 truncate text-xs text-[var(--color-text-muted)]">{statusLabel(state.status)}{state.usage?.totalTokens ? ` / ${state.usage.totalTokens} tokens` : ''}</span>
          {busy && state.status !== 'applying' && state.status !== 'discarding' ? (
            <Button size="sm" variant="danger" onClick={() => void assistant.cancel()}>
              {state.status === 'cancelling' ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Square className="h-3.5 w-3.5" />}
              Cancel
            </Button>
          ) : !state.admission && state.status !== 'applied' ? (
            <Button size="sm" onClick={() => void assistant.start()} disabled={!state.prompt.trim() || state.mode === 'repair' || assistant.attachments.busy}>
			  <Send className="h-3.5 w-3.5" />{state.mode === 'chat' ? 'Send' : 'Generate'}
            </Button>
          ) : null}
        </div>
      ) : null}
    </div>
  )
}

function formatBytes(value: number): string {
  return value >= 1024 * 1024 ? `${(value / (1024 * 1024)).toFixed(1)} MB` : `${Math.max(1, Math.round(value / 1024))} KB`
}

function ConversationHistory({ assistant }: { assistant: Controller }) {
  const [imagePreview, setImagePreview] = useState<{ src: string; name: string } | null>(null)
  if (assistant.attachments.messages.length === 0) return null
  const byId = new Map(assistant.attachments.attachments.map(item => [item.attachmentId, item]))
  return (
    <>
      <div className="mt-3 space-y-2" data-rpa-assistant-conversation="true">
        {assistant.attachments.messages.map(message => (
          <div key={message.messageId} className={`rounded-md px-3 py-2 text-xs ${message.role === 'user' ? 'ml-7 bg-[var(--color-accent-muted)] text-[var(--color-text-primary)]' : 'mr-7 bg-[var(--color-bg-muted)] text-[var(--color-text-secondary)]'}`}>
            <p className="whitespace-pre-wrap break-words">{message.text}</p>
            {message.attachmentIds.length > 0 ? (
              <div className="mt-2 flex flex-wrap gap-1.5">
                {message.attachmentIds.map(id => {
                  const attachment = byId.get(id)
                  const preview = assistant.attachments.previewUrls[id]
                  const name = attachment?.displayName || '会话图片'
                  return preview ? (
                    <button key={id} type="button" aria-label={`放大查看 ${name}`} title={name} onClick={() => setImagePreview({ src: preview, name })} className="h-20 w-28 overflow-hidden rounded border border-[var(--color-border-default)] bg-black/5 p-1 cursor-zoom-in hover:border-[var(--color-accent)]">
                      <img src={preview} alt={name} className="h-full w-full object-contain" />
                    </button>
                  ) : <span key={id} className="rounded border border-[var(--color-border-default)] px-2 py-1 text-[10px]">{attachment?.displayName || '图片不可用'}</span>
                })}
              </div>
            ) : null}
          </div>
        ))}
      </div>
      <Modal open={Boolean(imagePreview)} onClose={() => setImagePreview(null)} title={imagePreview?.name} width="900px" maxWidth="94vw">
        {imagePreview ? (
          <button type="button" aria-label="关闭图片预览" onClick={() => setImagePreview(null)} className="flex max-h-[74vh] w-full cursor-zoom-out items-center justify-center overflow-auto rounded bg-black/5">
            <img src={imagePreview.src} alt={imagePreview.name} className="max-h-[74vh] max-w-full object-contain" />
          </button>
        ) : null}
      </Modal>
    </>
  )
}

function BlockedPreview({ preview, focusedChangeId, onFocusChange }: {
  preview: NonNullable<Controller['state']['preview']>
  focusedChangeId: string
  onFocusChange: (id: string) => void
}) {
  return (
    <div className="mt-4 border-t border-[var(--color-border-muted)] pt-3">
      <div className="flex items-center justify-between"><span className="text-sm font-semibold text-[var(--color-text-primary)]">Validation preview</span><Badge variant="error">blocked</Badge></div>
      <div className="mt-2"><PatchChangeList preview={preview} focusedChangeId={focusedChangeId} onFocusChange={onFocusChange} /></div>
      <ul className="mt-3 space-y-1 text-xs text-[var(--color-error)]">
        {preview.validation.findings.map((finding, index) => <li key={`${finding.code}-${index}`}>{finding.message}</li>)}
        {preview.blockingReasons.map(reason => <li key={reason}>{reason}</li>)}
      </ul>
    </div>
  )
}

function ModeSelector({ mode, selectedNodeCount, onChange, disabled }: {
  mode: Controller['state']['mode']
  selectedNodeCount: number
  onChange: Controller['setMode']
  disabled: boolean
}) {
  const modes = [
	{ value: 'chat' as const, label: 'Chat', icon: MessageCircle, disabled: false },
    { value: 'create' as const, label: 'Create', icon: Sparkles, disabled: false },
    { value: 'modify' as const, label: 'Modify', icon: MousePointer2, disabled: selectedNodeCount === 0 },
  ]
  return (
    <div className="grid grid-cols-3 overflow-hidden rounded-md border border-[var(--color-border-default)]">
      {modes.map(item => {
        const Icon = item.icon
        return (
          <button
            key={item.value}
            type="button"
            disabled={disabled || item.disabled}
            onClick={() => onChange(item.value)}
            className={[
              'flex h-9 items-center justify-center gap-1 border-r border-[var(--color-border-default)] px-2 text-xs last:border-r-0 disabled:cursor-not-allowed disabled:opacity-45',
              mode === item.value ? 'bg-[var(--color-accent-muted)] text-[var(--color-accent)]' : 'text-[var(--color-text-secondary)] hover:bg-[var(--color-bg-muted)]',
            ].join(' ')}
			title={item.label}
          >
            <Icon className="h-3.5 w-3.5" />{item.label}
          </button>
        )
      })}
    </div>
  )
}

function ContextRow({ icon: Icon, label, value }: { icon: typeof Globe2; label: string; value: string }) {
  return (
    <div className="flex min-h-8 items-center gap-2 text-xs">
      <Icon className="h-3.5 w-3.5 shrink-0 text-[var(--color-text-muted)]" />
      <span className="min-w-0 flex-1 text-[var(--color-text-secondary)]">{label}</span>
      <span className="max-w-[190px] truncate text-right text-[var(--color-text-muted)]" title={value}>{value}</span>
    </div>
  )
}

function TaskSummary({ task }: { task: NonNullable<Controller['state']['task']> }) {
  return (
    <div className="mt-4 border-t border-[var(--color-border-muted)] pt-3 text-xs">
      <div className="flex items-center justify-between"><span className="font-semibold text-[var(--color-text-primary)]">Task</span><Badge variant="info">{task.operations.length} steps</Badge></div>
      <p className="mt-2 text-[var(--color-text-secondary)]">{task.outcome}</p>
      <ol className="mt-2 space-y-1 text-[var(--color-text-muted)]">
        {task.operations.map((operation, index) => <li key={`${index}-${operation}`}>{index + 1}. {operation}</li>)}
      </ol>
      <p className="mt-2 border-t border-[var(--color-border-muted)] pt-2 text-[var(--color-text-secondary)]">Stop: {task.stopCondition}</p>
    </div>
  )
}

function ClarificationForm({ clarification, onSubmit }: {
  clarification: NonNullable<Controller['state']['clarification']>
  onSubmit: (answers: RpaAssistantClarificationAnswer[]) => Promise<void>
}) {
  const [values, setValues] = useState<Record<string, string[]>>({})
  useEffect(() => setValues({}), [clarification.round])
  const complete = clarification.questions.every(question => (values[question.questionId] || []).some(Boolean))
  return (
    <div className="mt-4 border-t border-[var(--color-border-muted)] pt-3">
      <div className="flex items-center justify-between"><span className="text-sm font-semibold text-[var(--color-text-primary)]">Clarification</span><Badge variant="warning">Round {clarification.round}/2</Badge></div>
      {clarification.questions.map(question => (
        <QuestionField key={question.questionId} question={question} values={values[question.questionId] || []} onChange={next => setValues(current => ({ ...current, [question.questionId]: next }))} />
      ))}
      <Button className="mt-3 w-full" size="sm" disabled={!complete} onClick={() => void onSubmit(clarification.questions.map(question => ({ questionId: question.questionId, values: values[question.questionId] || [] })))}>
        <Send className="h-3.5 w-3.5" />Continue
      </Button>
    </div>
  )
}

function QuestionField({ question, values, onChange }: { question: RpaAssistantClarificationQuestion; values: string[]; onChange: (values: string[]) => void }) {
  return (
    <fieldset className="mt-3">
      <legend className="text-xs font-medium text-[var(--color-text-secondary)]">{question.prompt}</legend>
      <p className="mt-0.5 text-[11px] text-[var(--color-text-muted)]">{question.blockingReason}</p>
      {question.answerKind === 'free_text' ? (
        <input className="mt-2 h-9 w-full rounded-md border border-[var(--color-border-default)] bg-[var(--color-bg-primary)] px-2 text-sm" value={values[0] || ''} onChange={event => onChange([event.target.value])} />
      ) : (
        <div className="mt-2 grid gap-1">
          {question.options.map(option => {
            const checked = values.includes(option)
            return (
              <label key={option} className="flex min-h-8 items-center gap-2 rounded-md px-2 text-xs hover:bg-[var(--color-bg-muted)]">
                <input
                  type={question.answerKind === 'single_choice' ? 'radio' : 'checkbox'}
                  name={question.questionId}
                  checked={checked}
                  onChange={() => onChange(question.answerKind === 'single_choice' ? [option] : checked ? values.filter(value => value !== option) : [...values, option])}
                />
                {option}
              </label>
            )
          })}
        </div>
      )}
    </fieldset>
  )
}

function DraftPreview({ assistant, applying, onTrialRun }: { assistant: Controller; applying: boolean; onTrialRun: () => void }) {
  const admission = assistant.state.admission
  if (!admission) return null
  const preview = admission.preview
  return (
    <div className="mt-4 border-t border-[var(--color-border-muted)] pt-3">
      <div className="flex items-center justify-between gap-2">
        <span className="text-sm font-semibold text-[var(--color-text-primary)]">Draft changes</span>
        <Badge variant={preview.applyEnabled ? preview.risk.level === 'high' ? 'warning' : 'success' : 'error'}>{preview.risk.level}</Badge>
      </div>
      <div className="mt-2"><PatchChangeList preview={preview} focusedChangeId={assistant.focusedChangeId} onFocusChange={assistant.focusChange} /></div>
      {preview.validation.findings.length > 0 ? (
        <ul className="mt-3 space-y-1 text-xs text-[var(--color-text-secondary)]">
          {preview.validation.findings.map((finding, index) => <li key={`${finding.code}-${index}`}>{finding.severity}: {finding.message}</li>)}
        </ul>
      ) : null}
      {preview.risk.findings.length > 0 ? (
        <div className="mt-3 border-l-2 border-[var(--color-warning)] pl-2">
          <p className="text-xs font-semibold text-[var(--color-warning)]">风险摘要</p>
          <ul className="mt-1 space-y-1 text-xs text-[var(--color-warning)]">
            {preview.risk.findings.map(finding => <li key={finding.actionId}>{finding.risk}: {finding.effect} / {finding.targetSummary}</li>)}
          </ul>
        </div>
      ) : null}
      {preview.unresolvedRequirements.length > 0 ? (
        <div className="mt-3 border-l-2 border-[var(--color-accent)] pl-2">
          <p className="text-xs font-semibold text-[var(--color-text-primary)]">待用户配置</p>
          <ul className="mt-1 space-y-1 text-xs text-[var(--color-text-secondary)]">{preview.unresolvedRequirements.map(requirement => <li key={requirement}>{requirement}</li>)}</ul>
        </div>
      ) : null}
      {preview.blockingReasons.length > 0 ? (
        <ul className="mt-3 space-y-1 text-xs text-[var(--color-error)]">{preview.blockingReasons.map(reason => <li key={reason}>{reason}</li>)}</ul>
      ) : null}
      <div className="mt-3 grid grid-cols-2 gap-2">
        <Button size="sm" variant="secondary" disabled={applying} onClick={() => void assistant.discard()}>Discard</Button>
        <Button size="sm" disabled={!preview.applyEnabled || applying} onClick={() => void assistant.apply()}>
          {applying ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Check className="h-3.5 w-3.5" />}Apply draft
        </Button>
      </div>
      {assistant.state.status === 'stale' ? (
        <Button className="mt-2 w-full" size="sm" variant="secondary" onClick={() => void assistant.recover()}><RotateCcw className="h-3.5 w-3.5" />Recover committed result</Button>
      ) : null}
      {assistant.state.status === 'applied' ? <Button className="mt-2 w-full" size="sm" variant="secondary" onClick={onTrialRun}><Play className="h-3.5 w-3.5" />Trial run</Button> : null}
    </div>
  )
}

function ErrorState({ code, message }: { code: string; message: string }) {
  return (
    <div className="mt-4 border-y border-[var(--color-error)]/30 bg-[var(--color-error-muted)] px-3 py-2 text-xs text-[var(--color-error)]">
      <p className="font-semibold">{code}</p><p className="mt-1">{message}</p>
    </div>
  )
}

function statusLabel(status: Controller['state']['status']): string {
  const labels: Record<Controller['state']['status'], string> = {
    closed: 'Closed', unconfigured: 'Unconfigured', idle: 'Ready', context: 'Capturing context', interpretation: 'Interpreting',
    clarification: 'Clarification required', retrieval: 'Selecting capabilities', generation: 'Generating patch', cancelling: 'Cancelling',
    cancelled: 'Cancelled', failure: 'Failed', patch: 'Patch ready', applying: 'Applying', discarding: 'Discarding', applied: 'Applied',
    stale: 'Stale', expired: 'Expired', revoked: 'Revoked',
  }
  return labels[status]
}
