import { useCallback, useEffect, useRef, useState } from 'react'
import type { WorkflowDefinition } from '../components/rpa-designer/model/types'
import type { ProtoRpaDesignerRunResult, ProtoRpaDesignerStepLog } from '../../../shared/ipc/rpaDesigner'
import {
  admissionFromRepairEvent,
  appendRpaAssistantConversationMessage,
  cancelRpaAssistantRepair,
  createRpaAssistantRequestId,
  getRpaAssistantProviderSettings,
  issueRpaAssistantImageAuthorization,
  listRpaAssistantAttachments,
	listRpaAssistantConversation,
	listRpaAssistantSessions,
  onRpaAssistantRepair,
  previewRpaAssistantRepair,
  revokeRpaAssistantImageAuthorization,
  startRpaAssistantRepair,
  uploadRpaAssistantAttachment,
  type RpaAssistantRepairPreview,
} from '../../../shared/backend/client'
import type { useRpaAssistant } from './useRpaAssistant'
import { useRpaAssistantAttachments, type RpaAssistantAttachmentAPI } from './useRpaAssistantAttachments'

type AssistantController = ReturnType<typeof useRpaAssistant>

export type RpaRepairState = {
  phase: 'idle' | 'previewing' | 'ready' | 'repairing' | 'admission' | 'applied' | 'cancelled' | 'error'
  runId: string
  stepId: string
  nodeId: string
  sessionId: string
  requestId: string
  preview: RpaAssistantRepairPreview | null
  admissionId: string
  includeScreenshot: boolean
  error: string
  recovery: { defaultRecovery: 'full_rerun'; resumeSafe: boolean; resumeReasons: string[]; checkpointId?: string; checkpointDigest?: string; stateDigest?: string } | null
}

const initialState: RpaRepairState = { phase: 'idle', runId: '', stepId: '', nodeId: '', sessionId: '', requestId: '', preview: null, admissionId: '', includeScreenshot: false, error: '', recovery: null }
const repairAttachmentAPI: RpaAssistantAttachmentAPI = {
	upload: uploadRpaAssistantAttachment, list: listRpaAssistantAttachments,
	listMessages: listRpaAssistantConversation, appendMessage: appendRpaAssistantConversationMessage,
	restoreSessionId: async workflowId => (await listRpaAssistantSessions('', 50)).sessions.find(session => session.workflowId === workflowId && session.sessionId.startsWith('repair-session-'))?.sessionId || '',
}

export function useRpaRepair({ workflowId, definitionRef, profileId, assistant, onFullRerun, onResumeFromNode }: {
  workflowId: string
  definitionRef: React.MutableRefObject<WorkflowDefinition>
  profileId: string
  assistant: AssistantController
  onFullRerun: () => void
  onResumeFromNode: (nodeId: string, checkpoint: { checkpointId: string; checkpointDigest: string; stateDigest: string }) => void
}) {
  const [state, setState] = useState<RpaRepairState>(initialState)
  const attachments = useRpaAssistantAttachments({ workflowId, api: repairAttachmentAPI, createSessionId: createRepairSessionId })
  const unsubscribeRef = useRef<(() => void) | null>(null)
  const imageAuthorizationRef = useRef('')
	const failureRef = useRef<{ run: ProtoRpaDesignerRunResult; step: ProtoRpaDesignerStepLog } | null>(null)
	const activeRequestRef = useRef<{ sessionId: string; requestId: string } | null>(null)
	const repairSessionRef = useRef('')
	const automaticRunIdRef = useRef('')
	const automaticStartedRunIdRef = useRef('')
	const operationEpochRef = useRef(0)

  const reset = useCallback(() => {
	operationEpochRef.current++
	const active = activeRequestRef.current
	activeRequestRef.current = null
	if (active) void cancelRpaAssistantRepair(active.sessionId, active.requestId)
    unsubscribeRef.current?.()
    unsubscribeRef.current = null
    if (imageAuthorizationRef.current) void revokeRpaAssistantImageAuthorization(imageAuthorizationRef.current, active?.sessionId, active?.requestId)
    imageAuthorizationRef.current = ''
	failureRef.current = null
	repairSessionRef.current = ''
	automaticRunIdRef.current = ''
	automaticStartedRunIdRef.current = ''
    setState(initialState)
  }, [])

  useEffect(() => reset, [reset])
  useEffect(() => reset(), [profileId, reset, workflowId])
  useEffect(() => { if (assistant.imagePolicy === 'never') attachments.clearSelection() }, [assistant.imagePolicy, attachments.clearSelection])

  const persistMessage = useCallback(async (sessionId: string, role: 'user' | 'assistant', text: string, attachmentIds: string[] = []) => {
    if (!repairAttachmentAPI.appendMessage) return
		const message = await repairAttachmentAPI.appendMessage({ sessionId, workflowId, role, requestKind: 'repair', text, attachmentIds })
    attachments.addMessage(message)
	}, [attachments.addMessage, workflowId])

  const previewFailure = useCallback(async (run: ProtoRpaDesignerRunResult, step: ProtoRpaDesignerStepLog) => {
	const epoch = ++operationEpochRef.current
	failureRef.current = { run, step }
		let restoredSessionId = repairSessionRef.current
		if (!restoredSessionId && repairAttachmentAPI.restoreSessionId) {
			try { restoredSessionId = await repairAttachmentAPI.restoreSessionId(workflowId) } catch { /* A new repair conversation remains available. */ }
		}
		if (operationEpochRef.current !== epoch) return
		const sessionId = restoredSessionId || createRpaAssistantRequestId('repair-session')
		repairSessionRef.current = sessionId
    const requestId = createRpaAssistantRequestId('repair-preview')
    setState({ ...initialState, phase: 'previewing', runId: run.runId, stepId: step.stepId, nodeId: step.nodeId, sessionId, requestId })
    try {
      const preview = await previewRpaAssistantRepair({ sessionId, requestId, workflowId, runId: run.runId, stepId: step.stepId, profileId, baseDefinition: structuredClone(definitionRef.current) })
		if (operationEpochRef.current !== epoch) return
		if (restoredSessionId) await attachments.resume(sessionId)
		else attachments.beginSession(sessionId)
		if (operationEpochRef.current !== epoch) return
      setState(current => current.requestId === requestId ? { ...current, phase: 'ready', preview } : current)
    } catch (error) {
	  if (operationEpochRef.current === epoch) setState(current => current.requestId === requestId ? { ...current, phase: 'error', error: errorMessage(error) } : current)
    }
  }, [attachments, definitionRef, profileId, workflowId])

	const retry = useCallback(() => {
	  const failure = failureRef.current
	  if (failure) void previewFailure(failure.run, failure.step)
	}, [previewFailure])

  const start = useCallback(async () => {
    if (!state.preview || !state.preview.eligible || state.preview.exhausted) return
	const epoch = ++operationEpochRef.current
    const requestId = createRpaAssistantRequestId('repair')
    const sessionId = state.sessionId || createRpaAssistantRequestId('repair-session')
    let imageAuthorizationId = ''
    let includeScreenshot = false
    setState(current => ({ ...current, phase: 'repairing', requestId, sessionId, error: '' }))
    try {
      const configuredPolicy = (await getRpaAssistantProviderSettings()).screenshotPolicy
	  if (operationEpochRef.current !== epoch) return
      const policy = configuredPolicy === 'always' || configuredPolicy === 'never' ? configuredPolicy : 'ask'
      includeScreenshot = state.preview.screenshotAvailable !== false && (policy === 'always' || (policy === 'ask' && state.includeScreenshot))
      const selectedAttachmentIds = policy === 'never' ? [] : attachments.selectedIds
      if (selectedAttachmentIds.length + (includeScreenshot ? 1 : 0) > 4) throw new Error('每次修复最多发送 4 张图片，包含当前页截图。')
      if (includeScreenshot || selectedAttachmentIds.length > 0) {
			const authorization = await issueRpaAssistantImageAuthorization({ sessionId, workflowId, requestId, snapshotId: includeScreenshot ? state.preview.snapshotId : undefined, attachmentIds: selectedAttachmentIds, includeScreenshot })
        imageAuthorizationId = authorization.authorizationId
		if (operationEpochRef.current !== epoch) {
		  void revokeRpaAssistantImageAuthorization(imageAuthorizationId, sessionId, requestId)
		  return
		}
        imageAuthorizationRef.current = imageAuthorizationId
      }
      await persistMessage(sessionId, 'user', `AI 修复：${state.preview.category}`, selectedAttachmentIds)
	  if (operationEpochRef.current !== epoch) {
		if (imageAuthorizationId) void revokeRpaAssistantImageAuthorization(imageAuthorizationId, sessionId, requestId)
		return
	  }
      unsubscribeRef.current?.()
      unsubscribeRef.current = onRpaAssistantRepair(sessionId, requestId, event => {
		if (operationEpochRef.current !== epoch || activeRequestRef.current?.requestId !== requestId) return
		if (event.type === 'failed') {
		  imageAuthorizationRef.current = ''
		  activeRequestRef.current = null
		  const attempt = typeof event.payload.attempt === 'number' ? event.payload.attempt : 0
		  const code = typeof event.payload.code === 'string' ? event.payload.code : 'Repair failed.'
		  setState(current => ({
			...current,
			phase: event.stage === 'cancelled' ? 'cancelled' : 'error',
			error: code,
			preview: current.preview && attempt > 0 ? { ...current.preview, attemptsUsed: Math.max(current.preview.attemptsUsed, attempt), exhausted: attempt >= current.preview.attemptsMaximum } : current.preview,
		  }))
		  void persistMessage(sessionId, 'assistant', code)
          return
        }
        if (event.type === 'completed') {
		  imageAuthorizationRef.current = ''
		  activeRequestRef.current = null
          const admission = admissionFromRepairEvent(event)
          if (admission) {
            assistant.acceptRepairAdmission(sessionId, requestId, admission)
			const attempt = typeof event.payload.attempt === 'number' ? event.payload.attempt : 0
			setState(current => ({
			  ...current, phase: 'admission', admissionId: admission.admissionId,
			  preview: current.preview && attempt > 0 ? { ...current.preview, attemptsUsed: Math.max(current.preview.attemptsUsed, attempt), exhausted: attempt >= current.preview.attemptsMaximum } : current.preview,
			}))
			void persistMessage(sessionId, 'assistant', '修复草稿已生成，请在 Assistant 预览中确认。')
          }
        }
      })
	  activeRequestRef.current = { sessionId, requestId }
      await startRpaAssistantRepair({
        sessionId, requestId, scopeId: state.preview.scope.scopeId, scopeDigest: state.preview.scope.digest,
        baseDefinition: structuredClone(definitionRef.current), includeScreenshot, imageAuthorizationId,
      })
	  if (operationEpochRef.current !== epoch) {
		void cancelRpaAssistantRepair(sessionId, requestId)
		return
	  }
      attachments.clearSelection()
    } catch (error) {
	  if (imageAuthorizationId) void revokeRpaAssistantImageAuthorization(imageAuthorizationId, sessionId, requestId)
	  if (imageAuthorizationRef.current === imageAuthorizationId) imageAuthorizationRef.current = ''
	  if (activeRequestRef.current?.requestId === requestId) {
		activeRequestRef.current = null
		unsubscribeRef.current?.()
		unsubscribeRef.current = null
	  }
	  if (operationEpochRef.current === epoch) setState(current => ({ ...current, phase: 'error', error: errorMessage(error) }))
    }
	}, [assistant, attachments, definitionRef, persistMessage, state.includeScreenshot, state.preview, state.sessionId, workflowId])

  const cancel = useCallback(async () => {
    if (!state.sessionId || !state.requestId) return
	activeRequestRef.current = null
	unsubscribeRef.current?.()
	unsubscribeRef.current = null
	if (imageAuthorizationRef.current) void revokeRpaAssistantImageAuthorization(imageAuthorizationRef.current, state.sessionId, state.requestId)
	imageAuthorizationRef.current = ''
	setState(current => ({ ...current, phase: 'cancelled' }))
	try {
	  const accepted = await cancelRpaAssistantRepair(state.sessionId, state.requestId)
	  if (!accepted) setState(current => ({ ...current, phase: 'error', error: 'Repair operation already ended.' }))
	} catch (error) {
	  setState(current => ({ ...current, phase: 'error', error: errorMessage(error) }))
	}
  }, [state.requestId, state.sessionId])

  useEffect(() => {
    const result = assistant.lastCommitResult
    if (!result?.repairRecovery || result.admissionId !== state.admissionId) return
    setState(current => ({ ...current, phase: 'applied', recovery: result.repairRecovery || null }))
  }, [assistant.lastCommitResult, state.admissionId])

	useEffect(() => {
		if (state.phase !== 'ready' || automaticRunIdRef.current !== state.runId || automaticStartedRunIdRef.current === state.runId) return
		automaticStartedRunIdRef.current = state.runId
		void start()
	}, [start, state.phase, state.runId])

	useEffect(() => {
	  if (state.phase !== 'admission' || assistant.state.status !== 'idle' || assistant.state.admission) return
	  setState(current => current.phase === 'admission' ? { ...current, phase: 'error', admissionId: '', error: current.preview?.exhausted ? 'Repair attempts exhausted.' : 'Repair draft discarded. Refresh scope before another attempt.' } : current)
	}, [assistant.state.admission, assistant.state.status, state.phase])

  const fullRerun = useCallback(() => onFullRerun(), [onFullRerun])
	const repairAutomatically = useCallback((run: ProtoRpaDesignerRunResult, step: ProtoRpaDesignerStepLog) => {
		automaticRunIdRef.current = run.runId
		automaticStartedRunIdRef.current = ''
		void previewFailure(run, step)
	}, [previewFailure])
  const resume = useCallback(() => {
    const recovery = state.recovery
    if (!recovery?.resumeSafe || !recovery.checkpointId || !recovery.checkpointDigest || !recovery.stateDigest) return
    onResumeFromNode(state.nodeId, { checkpointId: recovery.checkpointId, checkpointDigest: recovery.checkpointDigest, stateDigest: recovery.stateDigest })
  }, [onResumeFromNode, state.nodeId, state.recovery])

  return {
    state,
    attachments,
    previewFailure,
	repairAutomatically,
	automaticRunId: automaticRunIdRef.current,
    start,
    cancel,
	retry,
    reset,
    fullRerun,
    resume,
    imagePolicy: assistant.imagePolicy,
    setIncludeScreenshot: (enabled: boolean) => setState(current => ({ ...current, includeScreenshot: enabled })),
  }
}

function createRepairSessionId(): string {
  return createRpaAssistantRequestId('repair-session')
}

function errorMessage(error: unknown): string {
  const candidate = error as { message?: unknown }
  return typeof candidate?.message === 'string' ? candidate.message : 'Repair failed.'
}
