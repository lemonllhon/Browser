import { useRef, type ClipboardEvent } from 'react'
import { Check, ImagePlus, Loader2, X } from 'lucide-react'
import type { RpaAssistantAttachmentsController } from './useRpaAssistantAttachments'

export function AssistantImagePicker({ attachments, disabled, maximum }: { attachments: RpaAssistantAttachmentsController; disabled: boolean; maximum: number }) {
  const inputRef = useRef<HTMLInputElement>(null)
  const selected = new Set(attachments.selectedIds)
  return (
    <div className="mt-2" data-rpa-assistant-attachments="true" tabIndex={disabled ? -1 : 0} onPaste={event => pasteImages(event, disabled, (files, source) => attachments.addFiles(files, source, maximum))}>
      <div className="flex items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <button type="button" className="inline-flex h-8 items-center gap-1 rounded-md px-2 text-xs text-[var(--color-text-secondary)] hover:bg-[var(--color-bg-muted)] disabled:cursor-not-allowed disabled:opacity-45" disabled={disabled || attachments.busy} onClick={() => inputRef.current?.click()}>
            {attachments.busy ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <ImagePlus className="h-3.5 w-3.5" />}上传图片
          </button>
          <input ref={inputRef} className="hidden" type="file" accept="image/*" multiple disabled={disabled} onChange={event => { const files = Array.from(event.target.files || []); event.target.value = ''; void attachments.addFiles(files, 'upload', maximum) }} />
          <span className="text-[11px] text-[var(--color-text-muted)]">已选 {attachments.selectedIds.length}/{maximum}</span>
        </div>
        {attachments.selectedIds.length > 0 ? <button type="button" className="inline-flex h-7 items-center gap-1 px-1 text-[11px] text-[var(--color-text-muted)] hover:text-[var(--color-text-primary)]" disabled={disabled} onClick={attachments.clearSelection}><X className="h-3 w-3" />取消引用</button> : null}
      </div>
      {attachments.error ? <p className="mt-1 break-words text-[11px] text-[var(--color-error)]">{attachments.error}</p> : null}
      {attachments.attachments.length > 0 ? (
        <div className="mt-2 flex gap-2 overflow-x-auto pb-1">
          {attachments.attachments.map(attachment => {
            const active = selected.has(attachment.attachmentId)
            return (
              <button key={attachment.attachmentId} type="button" aria-pressed={active} disabled={disabled || (!active && selected.size >= maximum)} onClick={() => attachments.toggle(attachment.attachmentId, maximum)} className={`relative h-16 w-16 shrink-0 overflow-hidden rounded-md border-2 disabled:cursor-not-allowed disabled:opacity-50 ${active ? 'border-[var(--color-accent)]' : 'border-[var(--color-border-default)]'}`} title={`${attachment.displayName} / ${formatBytes(attachment.sizeBytes)}`}>
                {attachments.previewUrls[attachment.attachmentId] ? <img src={attachments.previewUrls[attachment.attachmentId]} alt={attachment.displayName} className="h-full w-full object-cover" /> : <ImagePlus className="m-auto h-5 w-5 text-[var(--color-text-muted)]" />}
                {active ? <span className="absolute right-0 top-0 flex h-4 w-4 items-center justify-center bg-[var(--color-accent)] text-[var(--color-accent-foreground)]"><Check className="h-3 w-3" /></span> : null}
              </button>
            )
          })}
        </div>
      ) : <p className="mt-1 text-[11px] text-[var(--color-text-muted)]">可上传或粘贴图片，每次最多 4 张。</p>}
    </div>
  )
}

export function pasteImages(event: ClipboardEvent<HTMLElement>, disabled: boolean, addFiles: (files: File[], source: 'paste') => Promise<void>) {
  if (disabled) return
  const files = Array.from(event.clipboardData.files).filter(file => file.type.startsWith('image/'))
  if (files.length === 0) return
  event.preventDefault()
  void addFiles(files, 'paste')
}

function formatBytes(value: number): string {
  return value >= 1024 * 1024 ? `${(value / (1024 * 1024)).toFixed(1)} MB` : `${Math.max(1, Math.round(value / 1024))} KB`
}
