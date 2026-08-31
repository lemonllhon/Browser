import { useCallback, useEffect, useRef, useState } from 'react'
import type { RpaAssistantAttachment, RpaAssistantConversationMessage } from '../../../shared/backend/client'

export type RpaAssistantAttachmentAPI = {
  restoreSessionId?: (workflowId: string) => Promise<string>
  upload?: (input: { sessionId: string; workflowId: string; sourceKind: 'upload' | 'paste'; displayName: string; mime: 'image/png' | 'image/jpeg'; imageBytes: Uint8Array }) => Promise<RpaAssistantAttachment>
	list?: (sessionId: string, workflowId: string) => Promise<RpaAssistantAttachment[]>
	listMessages?: (sessionId: string, workflowId: string) => Promise<RpaAssistantConversationMessage[]>
	appendMessage?: (input: { sessionId: string; workflowId: string; role: 'user' | 'assistant'; requestKind: string; text: string; attachmentIds: string[] }) => Promise<RpaAssistantConversationMessage>
}

export function useRpaAssistantAttachments({ workflowId, api, createSessionId }: { workflowId: string; api: RpaAssistantAttachmentAPI; createSessionId: () => string }) {
  const [sessionId, setSessionId] = useState('')
  const [attachments, setAttachments] = useState<RpaAssistantAttachment[]>([])
  const [messages, setMessages] = useState<RpaAssistantConversationMessage[]>([])
  const [selectedIds, setSelectedIds] = useState<string[]>([])
  const [previewUrls, setPreviewUrls] = useState<Record<string, string>>({})
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
	const sessionRef = useRef('')
	const previewUrlsRef = useRef<Record<string, string>>({})
	const operationEpochRef = useRef(0)

  useEffect(() => { sessionRef.current = sessionId }, [sessionId])
  useEffect(() => { previewUrlsRef.current = previewUrls }, [previewUrls])
  useEffect(() => () => revokeURLs(previewUrlsRef.current), [])
	useEffect(() => {
		operationEpochRef.current++
		revokeURLs(previewUrlsRef.current)
		previewUrlsRef.current = {}
    sessionRef.current = ''
    setSessionId('')
    setAttachments([])
    setMessages([])
    setSelectedIds([])
		setPreviewUrls({})
		setBusy(false)
		setError('')
  }, [workflowId])

	const ensureSession = useCallback(() => {
		const current = sessionRef.current || createSessionId()
		if (!sessionRef.current) {
			operationEpochRef.current++
			sessionRef.current = current
			setSessionId(current)
			setBusy(false)
		}
    return current
	}, [createSessionId])
	const beginSession = useCallback((nextSessionId: string) => {
		operationEpochRef.current++
		revokeURLs(previewUrlsRef.current)
		previewUrlsRef.current = {}
		sessionRef.current = nextSessionId
		setSessionId(nextSessionId)
		setAttachments([])
		setMessages([])
		setSelectedIds([])
		setPreviewUrls({})
		setBusy(false)
		setError('')
	}, [])

	const resume = useCallback(async (nextSessionId: string) => {
		if (!nextSessionId || !api.list || !api.listMessages) return
		const epoch = ++operationEpochRef.current
		const expectedWorkflowId = workflowId
		setBusy(true)
    setError('')
    try {
			const [nextAttachments, nextMessages] = await Promise.all([api.list(nextSessionId, expectedWorkflowId), api.listMessages(nextSessionId, expectedWorkflowId)])
			if (operationEpochRef.current !== epoch) {
				return
			}
			revokeURLs(previewUrlsRef.current)
			previewUrlsRef.current = {}
      sessionRef.current = nextSessionId
      setSessionId(nextSessionId)
      setAttachments(nextAttachments)
      setMessages(nextMessages)
      setSelectedIds([])
			setPreviewUrls({})
    } catch (cause) {
			if (operationEpochRef.current === epoch) setError(errorMessage(cause))
			throw cause
		} finally {
			if (operationEpochRef.current === epoch) setBusy(false)
		}
	}, [api, workflowId])

  const restoreLatest = useCallback(async () => {
    if (!workflowId || !api.restoreSessionId) return
		const epoch = operationEpochRef.current
    try {
      const restored = await api.restoreSessionId(workflowId)
			if (operationEpochRef.current !== epoch) return
      if (restored) await resume(restored)
    } catch {
      // Starting a new conversation remains available.
    }
  }, [api, resume, workflowId])

  const addFiles = useCallback(async (files: File[], sourceKind: 'upload' | 'paste', maximum = 4) => {
		if (!api.upload || files.length === 0) return
		const currentSession = ensureSession()
		const epoch = operationEpochRef.current
    setBusy(true)
    setError('')
    try {
      for (const file of files) {
        const normalized = await normalizeImage(file)
        try {
				const attachment = await api.upload({
            sessionId: currentSession, workflowId, sourceKind, displayName: normalized.name,
            mime: normalized.mime, imageBytes: normalized.bytes,
				})
				if (operationEpochRef.current !== epoch || sessionRef.current !== currentSession) continue
				setAttachments(current => current.some(item => item.attachmentId === attachment.attachmentId) ? current : [...current, attachment])
				setSelectedIds(current => current.includes(attachment.attachmentId) || current.length >= maximum ? current : [...current, attachment.attachmentId])
				setPreviewUrls(current => {
					if (current[attachment.attachmentId]) URL.revokeObjectURL(current[attachment.attachmentId])
					return { ...current, [attachment.attachmentId]: URL.createObjectURL(new Blob([copyBuffer(normalized.bytes)], { type: normalized.mime })) }
				})
        } finally {
          normalized.bytes.fill(0)
        }
      }
    } catch (cause) {
		if (operationEpochRef.current === epoch) setError(errorMessage(cause))
	} finally {
		if (operationEpochRef.current === epoch) setBusy(false)
    }
  }, [api, ensureSession, workflowId])

  const toggle = useCallback((attachmentId: string, maximum = 4) => {
    setSelectedIds(current => current.includes(attachmentId) ? current.filter(id => id !== attachmentId) : current.length < maximum ? [...current, attachmentId] : current)
  }, [])
  const clearSelection = useCallback(() => setSelectedIds([]), [])
  const addMessage = useCallback((message: RpaAssistantConversationMessage) => {
	if (message.sessionId !== sessionRef.current) return
    setMessages(current => [...current.filter(item => item.messageId !== message.messageId), message].sort((left, right) => left.ordinal - right.ordinal))
  }, [])

  return {
    sessionId, attachments, messages, selectedIds, previewUrls, busy, error,
		ensureSession, beginSession, resume, restoreLatest, addFiles, toggle,
    clearSelection,
    addMessage,
  }
}

export type RpaAssistantAttachmentsController = ReturnType<typeof useRpaAssistantAttachments>

async function normalizeImage(file: File): Promise<{ name: string; mime: 'image/png' | 'image/jpeg'; bytes: Uint8Array }> {
	if (!file.type.startsWith('image/')) throw new Error('请选择图片文件。')
	if (file.size > 32 * 1024 * 1024) throw new Error('原始图片不能超过 32 MiB。')
  const bitmap = await createImageBitmap(file)
  try {
    const scale = Math.min(1, 2048 / bitmap.width, 2048 / bitmap.height)
    const canvas = document.createElement('canvas')
    canvas.width = Math.max(1, Math.round(bitmap.width * scale))
    canvas.height = Math.max(1, Math.round(bitmap.height * scale))
    const context = canvas.getContext('2d')
    if (!context) throw new Error('无法处理图片。')
    context.drawImage(bitmap, 0, 0, canvas.width, canvas.height)
    const preferred: 'image/png' | 'image/jpeg' = file.type === 'image/jpeg' ? 'image/jpeg' : 'image/png'
    let blob = await canvasBlob(canvas, preferred, 0.9)
    if (blob.size > 2 * 1024 * 1024) blob = await canvasBlob(canvas, 'image/jpeg', 0.82)
    if (blob.size > 2 * 1024 * 1024) blob = await canvasBlob(canvas, 'image/jpeg', 0.68)
    if (blob.size > 2 * 1024 * 1024) throw new Error('图片压缩后仍超过 2 MiB。')
    const mime = blob.type === 'image/jpeg' ? 'image/jpeg' : 'image/png'
    const extension = mime === 'image/jpeg' ? '.jpg' : '.png'
    const stem = file.name.replace(/\.[^.]+$/, '') || 'image'
    return { name: `${stem}${extension}`, mime, bytes: new Uint8Array(await blob.arrayBuffer()) }
  } finally {
    bitmap.close()
  }
}

function canvasBlob(canvas: HTMLCanvasElement, type: 'image/png' | 'image/jpeg', quality: number): Promise<Blob> {
  return new Promise((resolve, reject) => canvas.toBlob(blob => blob ? resolve(blob) : reject(new Error('无法编码图片。')), type, quality))
}

function revokeURLs(values: Record<string, string>) { Object.values(values).forEach(value => URL.revokeObjectURL(value)) }
function copyBuffer(bytes: Uint8Array): ArrayBuffer { const result = new ArrayBuffer(bytes.byteLength); new Uint8Array(result).set(bytes); return result }
function errorMessage(error: unknown): string { const candidate = error as { message?: unknown }; return typeof candidate?.message === 'string' ? candidate.message : '图片处理失败。' }
