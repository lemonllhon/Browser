import { useCallback, useEffect, useRef, useState } from 'react'
import type { WorkflowDefinition } from '../components/rpa-designer/model/types'
import type { ProtoRpaDesignerRunResult, ProtoRpaDesignerStepLog } from '../../../shared/ipc/rpaDesigner'
import {
  admissionFromRepairEvent,
  cancelRpaAssistantRepair,
  createRpaAssistantRequestId,
  issueRpaAssistantScreenshotAuthorization,
  onRpaAssistantRepair,
  previewRpaAssistantRepair,
  revokeRpaAssistantScreenshotAuthorization,
  startRpaAssistantRepair,
  type RpaAssistantRepairPreview,
} from '../../../shared/backend/client'
import type { useRpaAssistant } from './useRpaAssistant'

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

export function useRpaRepair({ workflowId, definitionRef, profileId, assistant, onFullRerun, onResumeFromNode }: {
  workflowId: string
  definitionRef: React.MutableRefObject<WorkflowDefinition>
  profileId: string
  assistant: AssistantController
  onFullRerun: () => void
  onResumeFromNode: (nodeId: string, checkpoint: { checkpointId: string; checkpointDigest: string; stateDigest: string }) => void
}) {
  const [state, setState] = useState<RpaRepairState>(initialState)
  const unsubscribeRef = useRef<(() => void) | null>(null)
  const screenshotAuthorizationRef = useRef('')
	const failureRef = useRef<{ run: ProtoRpaDesignerRunResult; step: ProtoRpaDesignerStepLog } | null>(null)
	const activeRequestRef = useRef<{ sessionId: string; requestId: string } | null>(null)

  const reset = useCallback(() => {
	const active = activeRequestRef.current
	activeRequestRef.current = null
	if (active) void cancelRpaAssistantRepair(active.sessionId, active.requestId)
    unsubscribeRef.current?.()
    unsubscribeRef.current = null
    if (screenshotAuthorizationRef.current) void revokeRpaAssistantScreenshotAuthorization(screenshotAuthorizationRef.current)
    screenshotAuthorizationRef.current = ''
	failureRef.current = null
    setState(initialState)
  }, [])

  useEffect(() => reset, [reset])
  useEffect(() => reset(), [profileId, reset, workflowId])

  const previewFailure = useCallback(async (run: ProtoRpaDesignerRunResult, step: ProtoRpaDesignerStepLog) => {
	failureRef.current = { run, step }
    const sessionId = createRpaAssistantRequestId('repair-session')
    const requestId = createRpaAssistantRequestId('repair-preview')
    setState({ ...initialState, phase: 'previewing', runId: run.runId, stepId: step.stepId, nodeId: step.nodeId, sessionId, requestId })
    try {
      const preview = await previewRpaAssistantRepair({ sessionId, requestId, workflowId, runId: run.runId, stepId: step.stepId, profileId, baseDefinition: structuredClone(definitionRef.current) })
      setState(current => current.requestId === requestId ? { ...current, phase: 'ready', preview } : current)
    } catch (error) {
      setState(current => current.requestId === requestId ? { ...current, phase: 'error', error: errorMessage(error) } : current)
    }
  }, [definitionRef, profileId, workflowId])

	const retry = useCallback(() => {
	  const failure = failureRef.current
	  if (failure) void previewFailure(failure.run, failure.step)
	}, [previewFailure])

  const start = useCallback(async () => {
    if (!state.preview || !state.preview.eligible || state.preview.exhausted) return
    const requestId = createRpaAssistantRequestId('repair')
    const sessionId = state.sessionId || createRpaAssistantRequestId('repair-session')
    let screenshotAuthorizationId = ''
    setState(current => ({ ...current, phase: 'repairing', requestId, sessionId, error: '' }))
    try {
      if (state.includeScreenshot) {
        const authorization = await issueRpaAssistantScreenshotAuthorization(requestId, state.preview.snapshotId)
        screenshotAuthorizationId = authorization.authorizationId
        screenshotAuthorizationRef.current = screenshotAuthorizationId
      }
      unsubscribeRef.current?.()
      unsubscribeRef.current = onRpaAssistantRepair(sessionId, requestId, event => {
		if (activeRequestRef.current?.requestId !== requestId) return
		if (event.type === 'failed') {
		  activeRequestRef.current = null
		  const attempt = typeof event.payload.attempt === 'number' ? event.payload.attempt : 0
		  const code = typeof event.payload.code === 'string' ? event.payload.code : 'Repair failed.'
		  setState(current => ({
			...current,
			phase: event.stage === 'cancelled' ? 'cancelled' : 'error',
			error: code,
			preview: current.preview && attempt > 0 ? { ...current.preview, attemptsUsed: Math.max(current.preview.attemptsUsed, attempt), exhausted: attempt >= current.preview.attemptsMaximum } : current.preview,
		  }))
          return
        }
        if (event.type === 'completed') {
		  activeRequestRef.current = null
          const admission = admissionFromRepairEvent(event)
          if (admission) {
            assistant.acceptRepairAdmission(sessionId, requestId, admission)
			const attempt = typeof event.payload.attempt === 'number' ? event.payload.attempt : 0
			setState(current => ({
			  ...current, phase: 'admission', admissionId: admission.admissionId,
			  preview: current.preview && attempt > 0 ? { ...current.preview, attemptsUsed: Math.max(current.preview.attemptsUsed, attempt), exhausted: attempt >= current.preview.attemptsMaximum } : current.preview,
			}))
          }
        }
      })
	  activeRequestRef.current = { sessionId, requestId }
      await startRpaAssistantRepair({
        sessionId, requestId, scopeId: state.preview.scope.scopeId, scopeDigest: state.preview.scope.digest,
        baseDefinition: structuredClone(definitionRef.current), includeScreenshot: state.includeScreenshot, screenshotAuthorizationId,
      })
    } catch (error) {
	  if (activeRequestRef.current?.requestId === requestId) activeRequestRef.current = null
      unsubscribeRef.current?.()
      unsubscribeRef.current = null
      setState(current => ({ ...current, phase: 'error', error: errorMessage(error) }))
    }
  }, [assistant, definitionRef, state.includeScreenshot, state.preview, state.sessionId])

  const cancel = useCallback(async () => {
    if (!state.sessionId || !state.requestId) return
	activeRequestRef.current = null
	unsubscribeRef.current?.()
	unsubscribeRef.current = null
	if (screenshotAuthorizationRef.current) void revokeRpaAssistantScreenshotAuthorization(screenshotAuthorizationRef.current)
	screenshotAuthorizationRef.current = ''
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
	  if (state.phase !== 'admission' || assistant.state.status !== 'idle' || assistant.state.admission) return
	  setState(current => current.phase === 'admission' ? { ...current, phase: 'error', admissionId: '', error: current.preview?.exhausted ? 'Repair attempts exhausted.' : 'Repair draft discarded. Refresh scope before another attempt.' } : current)
	}, [assistant.state.admission, assistant.state.status, state.phase])

  const fullRerun = useCallback(() => onFullRerun(), [onFullRerun])
  const resume = useCallback(() => {
    const recovery = state.recovery
    if (!recovery?.resumeSafe || !recovery.checkpointId || !recovery.checkpointDigest || !recovery.stateDigest) return
    onResumeFromNode(state.nodeId, { checkpointId: recovery.checkpointId, checkpointDigest: recovery.checkpointDigest, stateDigest: recovery.stateDigest })
  }, [onResumeFromNode, state.nodeId, state.recovery])

  return {
    state,
    previewFailure,
    start,
    cancel,
	retry,
    reset,
    fullRerun,
    resume,
    setIncludeScreenshot: (enabled: boolean) => setState(current => ({ ...current, includeScreenshot: enabled })),
  }
}

function errorMessage(error: unknown): string {
  const candidate = error as { message?: unknown }
  return typeof candidate?.message === 'string' ? candidate.message : 'Repair failed.'
}
