import { useCallback, useEffect, useReducer, useRef, useState } from 'react'
import type { DefinitionChangeHandler, WorkflowDefinition } from '../components/rpa-designer/model/types'
import {
  cancelRpaAssistantGeneration,
  captureRpaAssistantPageContext,
  closeRpaAssistantSession,
  commitRpaAssistantPatch,
  createRpaAssistantRequestId,
  getRpaAssistantCommittedResult,
  getRpaAssistantProviderSettings,
  issueRpaAssistantScreenshotAuthorization,
  onRpaAssistantGeneration,
  revokeRpaAssistantAdmission,
  revokeRpaAssistantScreenshotAuthorization,
  startRpaAssistantGeneration,
  submitRpaAssistantClarification,
  type RpaAssistantClarificationAnswer,
  type RpaAssistantCommitResult,
  type RpaAssistantGenerationEvent,
  type RpaAssistantGenerationStartInput,
  type RpaAssistantPageContextSummary,
  type RpaAssistantPatchAdmission,
  type RpaAssistantScreenshotAuthorization,
} from '../../../shared/backend/client'
import { assistantReducer, initialAssistantState, workflowDefinitionHash, type AssistantError, type AssistantMode } from './assistantState'

export type RpaAssistantTransport = {
  providerConfigured: () => Promise<boolean>
  captureContext: (profileId: string, targetId?: string) => Promise<RpaAssistantPageContextSummary>
  start: (input: RpaAssistantGenerationStartInput) => Promise<void>
  clarify: (input: { sessionId: string; requestId: string; forRequestId: string; round: number; answers: RpaAssistantClarificationAnswer[] }) => Promise<void>
  cancel: (sessionId: string, requestId: string) => Promise<boolean>
  subscribe: (sessionId: string, callback: (event: RpaAssistantGenerationEvent) => void) => () => void
  commit: (admissionId: string, workflowId: string, definition: WorkflowDefinition) => Promise<RpaAssistantCommitResult<WorkflowDefinition>>
  recover: (admissionId: string) => Promise<RpaAssistantCommitResult<WorkflowDefinition>>
  revokeAdmission: (admissionId: string, reason?: string) => Promise<boolean>
  closeSession: (sessionId: string) => Promise<void>
  issueScreenshot: (requestId: string, snapshotId: string) => Promise<RpaAssistantScreenshotAuthorization>
  revokeScreenshot: (authorizationId: string, requestId?: string) => Promise<boolean>
}

const defaultTransport: RpaAssistantTransport = {
  providerConfigured: async () => {
    const provider = await getRpaAssistantProviderSettings()
    return Boolean(provider.model && (provider.keyState === 'available' || provider.keyState === 'memory_only') && provider.capability?.supported)
  },
  captureContext: captureRpaAssistantPageContext,
  start: startRpaAssistantGeneration,
  clarify: submitRpaAssistantClarification,
  cancel: cancelRpaAssistantGeneration,
  subscribe: onRpaAssistantGeneration,
  commit: commitRpaAssistantPatch,
  recover: getRpaAssistantCommittedResult,
  revokeAdmission: revokeRpaAssistantAdmission,
  closeSession: closeRpaAssistantSession,
  issueScreenshot: issueRpaAssistantScreenshotAuthorization,
  revokeScreenshot: revokeRpaAssistantScreenshotAuthorization,
}

export type UseRpaAssistantInput = {
  workflowId: string
  definitionRef: React.MutableRefObject<WorkflowDefinition>
  profileId: string
  targetId?: string
  selectedNodeIds: string[]
  updateDefinition: DefinitionChangeHandler
  acquireMutationLock: () => string | null
  releaseMutationLock: (token: string) => void
  onSelectNode?: (nodeId: string) => void
  transport?: RpaAssistantTransport
}

export function useRpaAssistant({
  workflowId,
  definitionRef,
  profileId,
  targetId = '',
  selectedNodeIds,
  updateDefinition,
  acquireMutationLock,
  releaseMutationLock,
  onSelectNode,
  transport = defaultTransport,
}: UseRpaAssistantInput) {
  const [state, dispatch] = useReducer(assistantReducer, undefined, initialAssistantState)
  const [focusedChangeId, setFocusedChangeId] = useState('')
  const [lastCommitResult, setLastCommitResult] = useState<RpaAssistantCommitResult<WorkflowDefinition> | null>(null)
  const stateRef = useRef(state)
  const workflowIdRef = useRef(workflowId)
  const previousWorkflowIdRef = useRef(workflowId)
  const previousProfileScopeRef = useRef(`${profileId}\u0000${targetId}`)
  const unsubscribeRef = useRef<(() => void) | null>(null)
  const subscribedSessionRef = useRef('')
  const pendingSessionRef = useRef('')
  const pendingRequestRef = useRef('')
  const applyLockRef = useRef('')
  const pendingCommitSessionRef = useRef('')
  const detachedSessionRef = useRef('')
  const recoveryAdmissionRef = useRef<RpaAssistantPatchAdmission | null>(null)
  const operationEpochRef = useRef(0)
  const dockOpenRef = useRef(false)
  const profileIdRef = useRef(profileId)
  const targetIdRef = useRef(targetId)

  workflowIdRef.current = workflowId
  profileIdRef.current = profileId
  targetIdRef.current = targetId

  useEffect(() => {
    stateRef.current = state
  }, [state])

  const refreshProvider = useCallback(async () => {
    try {
      dispatch({ type: 'provider', configured: await transport.providerConfigured() })
    } catch {
      dispatch({ type: 'provider', configured: false })
    }
  }, [transport])

  useEffect(() => {
    void refreshProvider()
  }, [refreshProvider])

  const bindSession = useCallback((sessionId: string) => {
    const previousSessionId = subscribedSessionRef.current
    unsubscribeRef.current?.()
    if (previousSessionId && previousSessionId !== sessionId) {
      if (previousSessionId === pendingCommitSessionRef.current) detachedSessionRef.current = previousSessionId
      else void transport.closeSession(previousSessionId)
    }
    subscribedSessionRef.current = sessionId
    unsubscribeRef.current = transport.subscribe(sessionId, event => dispatch({ type: 'event', event }))
  }, [transport])

  const revokeScreenshot = useCallback(async () => {
    const authorizationId = stateRef.current.screenshotAuthorizationId
    if (!authorizationId) return
    dispatch({ type: 'screenshot', enabled: false })
    try {
      await transport.revokeScreenshot(authorizationId, stateRef.current.requestId)
    } catch {
      // Local authorization state remains off; backend TTL/revocation owns cleanup.
    }
  }, [transport])

  const scopeCurrent = useCallback((epoch: number, expectedWorkflowId: string, expectedProfileId: string, expectedTargetId: string) => (
    operationEpochRef.current === epoch && dockOpenRef.current && workflowIdRef.current === expectedWorkflowId &&
    profileIdRef.current === expectedProfileId && targetIdRef.current === expectedTargetId
  ), [])

  const captureContext = useCallback(async (epoch: number, expectedWorkflowId: string, expectedProfileId: string, expectedTargetId: string) => {
    if (!expectedProfileId) throw new Error('Select a running browser profile first.')
    const cached = stateRef.current.context
    if (cached && cached.profileId === expectedProfileId && (!expectedTargetId || cached.targetId === expectedTargetId)) return cached
    const context = await transport.captureContext(expectedProfileId, expectedTargetId)
    if (!scopeCurrent(epoch, expectedWorkflowId, expectedProfileId, expectedTargetId)) throw staleOperationError()
    if (context.profileId !== expectedProfileId || (expectedTargetId && context.targetId !== expectedTargetId)) throw staleOperationError()
    dispatch({ type: 'context-cached', context })
    return context
  }, [scopeCurrent, transport])

  const open = useCallback(() => {
    dockOpenRef.current = true
    const epoch = ++operationEpochRef.current
    dispatch({ type: 'open' })
    if (recoveryAdmissionRef.current?.workflowId === workflowId) dispatch({ type: 'restore-recovery', admission: recoveryAdmissionRef.current })
    void refreshProvider()
    if (profileId) void captureContext(epoch, workflowId, profileId, targetId).catch(() => {})
  }, [captureContext, profileId, refreshProvider, targetId, workflowId])

  const close = useCallback(async () => {
    const current = stateRef.current
    dockOpenRef.current = false
    operationEpochRef.current++
    dispatch({ type: 'close' })
    unsubscribeRef.current?.()
    unsubscribeRef.current = null
    subscribedSessionRef.current = ''
    pendingSessionRef.current = ''
    pendingRequestRef.current = ''
    const commitPending = Boolean(applyLockRef.current && pendingCommitSessionRef.current === current.sessionId)
    if (commitPending) detachedSessionRef.current = current.sessionId
    const cancellation = !commitPending && current.requestId ? transport.cancel(current.sessionId, current.requestId) : Promise.resolve(false)
    const screenshotRevocation = current.screenshotAuthorizationId ? transport.revokeScreenshot(current.screenshotAuthorizationId, current.requestId) : Promise.resolve(false)
    const admissionRevocation = !commitPending && current.admission ? transport.revokeAdmission(current.admission.admissionId, 'session_closed') : Promise.resolve(false)
    const sessionClose = !commitPending && current.sessionId ? transport.closeSession(current.sessionId) : Promise.resolve()
    await Promise.allSettled([cancellation, screenshotRevocation, admissionRevocation, sessionClose])
  }, [transport])

  useEffect(() => {
    const previous = previousWorkflowIdRef.current
    previousWorkflowIdRef.current = workflowId
    if (previous && previous !== workflowId && stateRef.current.sessionId) void close()
  }, [close, workflowId])

  useEffect(() => {
    operationEpochRef.current++
  }, [profileId, targetId, workflowId])

  useEffect(() => {
    const scope = `${profileId}\u0000${targetId}`
    const previous = previousProfileScopeRef.current
    previousProfileScopeRef.current = scope
    if (previous === scope) return
    if (stateRef.current.sessionId) void close()
    else dispatch({ type: 'context-clear' })
  }, [close, profileId, targetId])

  useEffect(() => () => {
    unsubscribeRef.current?.()
    const current = stateRef.current
    if (current.sessionId === pendingCommitSessionRef.current) detachedSessionRef.current = current.sessionId
    else if (current.sessionId) void transport.closeSession(current.sessionId)
    if (current.screenshotAuthorizationId) void transport.revokeScreenshot(current.screenshotAuthorizationId, current.requestId)
    if (applyLockRef.current) releaseMutationLock(applyLockRef.current)
  }, [releaseMutationLock, transport])

  const setScreenshotEnabled = useCallback(async (enabled: boolean) => {
    if (!enabled) {
      await revokeScreenshot()
      return
    }
    const expectedWorkflowId = workflowIdRef.current
    const expectedProfileId = profileIdRef.current
    const expectedTargetId = targetIdRef.current
    const epoch = operationEpochRef.current
    const context = await captureContext(epoch, expectedWorkflowId, expectedProfileId, expectedTargetId)
    if (!scopeCurrent(epoch, expectedWorkflowId, expectedProfileId, expectedTargetId) || !context.screenshot) throw new Error('No snapshot-bound screenshot is available.')
    const sessionId = pendingSessionRef.current || createRpaAssistantRequestId('assistant-session')
    const requestId = pendingRequestRef.current || createRpaAssistantRequestId('assistant-request')
    pendingSessionRef.current = sessionId
    pendingRequestRef.current = requestId
    const authorization = await transport.issueScreenshot(requestId, context.snapshotId)
    if (!scopeCurrent(epoch, expectedWorkflowId, expectedProfileId, expectedTargetId) || (stateRef.current.context && stateRef.current.context.snapshotId !== context.snapshotId)) {
      await transport.revokeScreenshot(authorization.authorizationId, requestId)
      throw staleOperationError()
    }
    dispatch({ type: 'screenshot', enabled: true, authorizationId: authorization.authorizationId })
  }, [captureContext, revokeScreenshot, scopeCurrent, transport])

  const start = useCallback(async () => {
    const current = stateRef.current
    if (!current.configured) throw new Error('Configure and test an AI model first.')
    if (!workflowId) throw new Error('Open a workflow first.')
    if (!profileId) throw new Error('Select a running browser profile first.')
    if (!current.prompt.trim()) throw new Error('Describe the workflow outcome first.')
    if (current.mode === 'repair') throw new Error('Repair mode is available in Plan 6.')
    const expectedWorkflowId = workflowId
    const expectedProfileId = profileId
    const expectedTargetId = targetId
    const epoch = ++operationEpochRef.current
    const configured = await transport.providerConfigured()
    if (!scopeCurrent(epoch, expectedWorkflowId, expectedProfileId, expectedTargetId)) throw staleOperationError()
    if (!configured) throw new Error('Configure and test an AI model first.')
    const before = structuredClone(definitionRef.current)
    const baseDefinitionHash = await workflowDefinitionHash(before)
    if (!scopeCurrent(epoch, expectedWorkflowId, expectedProfileId, expectedTargetId)) throw staleOperationError()
    const context = await captureContext(epoch, expectedWorkflowId, expectedProfileId, expectedTargetId)
    if (!scopeCurrent(epoch, expectedWorkflowId, expectedProfileId, expectedTargetId) || (stateRef.current.context && stateRef.current.context.snapshotId !== context.snapshotId)) throw staleOperationError()
    const currentDefinitionHash = await workflowDefinitionHash(definitionRef.current)
    if (!scopeCurrent(epoch, expectedWorkflowId, expectedProfileId, expectedTargetId)) throw staleOperationError()
    if (baseDefinitionHash !== currentDefinitionHash) throw new Error('Workflow changed while page context was captured.')
    const sessionId = pendingSessionRef.current || createRpaAssistantRequestId('assistant-session')
    const requestId = pendingRequestRef.current || createRpaAssistantRequestId('assistant-request')
    pendingSessionRef.current = ''
    pendingRequestRef.current = ''
    bindSession(sessionId)
    dispatch({ type: 'request', sessionId, requestId, status: 'context' })
    if (!scopeCurrent(epoch, expectedWorkflowId, expectedProfileId, expectedTargetId)) throw staleOperationError()
    await transport.start({
      sessionId,
      requestId,
      workflowId,
      profileId,
      targetId: context.targetId,
      snapshotId: context.snapshotId,
      prompt: current.prompt.trim(),
      mode: current.mode,
      selectedNodeIds: current.mode === 'modify' ? selectedNodeIds : [],
      baseDefinition: before,
      baseDefinitionHash,
      contextPolicy: {
        includePage: true,
        includeSelectedGraph: current.mode === 'modify',
        includeScreenshot: current.screenshotEnabled,
      },
      screenshotAuthorizationId: current.screenshotAuthorizationId,
    })
    if (!scopeCurrent(epoch, expectedWorkflowId, expectedProfileId, expectedTargetId)) {
      void transport.cancel(sessionId, requestId)
      void transport.closeSession(sessionId)
      throw staleOperationError()
    }
  }, [bindSession, captureContext, definitionRef, profileId, scopeCurrent, selectedNodeIds, targetId, transport, workflowId])

  const answerClarification = useCallback(async (answers: RpaAssistantClarificationAnswer[]) => {
    const current = stateRef.current
    if (!current.clarification || !current.requestId || !current.sessionId) return
    const requestId = createRpaAssistantRequestId('assistant-clarification')
    const forRequestId = current.requestId
    dispatch({ type: 'request', sessionId: current.sessionId, requestId, status: 'interpretation' })
    await transport.clarify({
      sessionId: current.sessionId,
      requestId,
      forRequestId,
      round: current.clarification.round,
      answers,
    })
  }, [transport])

  const cancel = useCallback(async () => {
    const current = stateRef.current
    if (!current.sessionId || !current.requestId) return false
    dispatch({ type: 'cancelling' })
    operationEpochRef.current++
    const cancellation = transport.cancel(current.sessionId, current.requestId)
    const screenshotRevocation = revokeScreenshot()
    const [accepted] = await Promise.all([cancellation, screenshotRevocation])
    return accepted
  }, [revokeScreenshot, transport])

  const applyResult = useCallback(async (recover = false) => {
    const current = stateRef.current
    const admission = recover ? recoveryAdmissionRef.current || current.admission : current.admission
    if (!admission || !admission.preview.applyEnabled) return false
    const expectedWorkflowId = workflowIdRef.current
    if (admission.workflowId !== expectedWorkflowId) return false
    const before = structuredClone(definitionRef.current)
    const expectedHash = await workflowDefinitionHash(before)
    if (expectedHash !== admission.baseDefinitionHash) {
      dispatch({ type: 'apply-failed', stale: true, error: staleError('Workflow changed after preview.') })
      return false
    }
    const lockToken = acquireMutationLock()
    if (!lockToken) return false
    applyLockRef.current = lockToken
    pendingCommitSessionRef.current = current.sessionId
    recoveryAdmissionRef.current = admission
    const recovery = {
      admissionId: admission.admissionId, workflowId: admission.workflowId,
      definitionHash: admission.definitionHash, baseDefinitionHash: admission.baseDefinitionHash,
    }
    dispatch({ type: 'applying', recovery })
    const applyEpoch = operationEpochRef.current
    try {
      const result = recover
        ? await transport.recover(admission.admissionId)
        : await transport.commit(admission.admissionId, expectedWorkflowId, before)
      const currentHash = await workflowDefinitionHash(definitionRef.current)
      if (workflowIdRef.current !== expectedWorkflowId || currentHash !== expectedHash) {
        if (operationEpochRef.current === applyEpoch) dispatch({ type: 'apply-failed', stale: true, error: staleError('Committed result is retained, but active workflow changed before application.') })
        return false
      }
      if (result.workflowId !== expectedWorkflowId || result.definitionHash !== admission.definitionHash) {
        if (operationEpochRef.current === applyEpoch) dispatch({ type: 'apply-failed', error: staleError('Committed result does not match admitted preview.') })
        return false
      }
      updateDefinition(() => result.definition, {
        historySnapshot: before,
        forceHistory: true,
        mutationBypassToken: lockToken,
      })
      setLastCommitResult(result)
      onSelectNode?.(admission.preview.nodes.find(change => change.after)?.after?.id || '')
      recoveryAdmissionRef.current = null
      dispatch({ type: 'applied' })
      return true
    } catch (error) {
      const assistantError = errorFromUnknown(error)
      if (operationEpochRef.current === applyEpoch) dispatch({ type: 'apply-failed', stale: assistantError.code.includes('stale'), error: assistantError })
      return false
    } finally {
      releaseMutationLock(lockToken)
      if (applyLockRef.current === lockToken) applyLockRef.current = ''
      pendingCommitSessionRef.current = ''
      const detachedSessionId = detachedSessionRef.current
      if (detachedSessionId) {
        detachedSessionRef.current = ''
        void transport.closeSession(detachedSessionId)
      }
    }
  }, [acquireMutationLock, definitionRef, onSelectNode, releaseMutationLock, transport, updateDefinition])

  const discard = useCallback(async () => {
    const admission = stateRef.current.admission
    if (!admission) return
    dispatch({ type: 'discarding' })
    try {
      await transport.revokeAdmission(admission.admissionId, 'discard')
    } finally {
      recoveryAdmissionRef.current = null
      dispatch({ type: 'discarded' })
    }
  }, [transport])

  const acceptRepairAdmission = useCallback((sessionId: string, requestId: string, admission: RpaAssistantPatchAdmission) => {
    dockOpenRef.current = true
    operationEpochRef.current++
    setLastCommitResult(null)
    dispatch({ type: 'repair-admission', sessionId, requestId, admission })
  }, [])

  return {
    state,
    open,
    close,
    refreshProvider,
    setMode: (mode: AssistantMode) => dispatch({ type: 'mode', mode }),
    setPrompt: (prompt: string) => dispatch({ type: 'prompt', prompt }),
    setScreenshotEnabled,
    start,
    answerClarification,
    cancel,
    apply: () => applyResult(false),
    recover: () => applyResult(true),
    discard,
    acceptRepairAdmission,
    lastCommitResult,
    focusedChangeId,
    focusChange: setFocusedChangeId,
  }
}

function staleError(message: string): AssistantError {
  return { code: 'workflow_stale', message, retriable: false }
}

function staleOperationError(): Error {
  return new Error('Assistant operation scope changed before request submission.')
}

function errorFromUnknown(error: unknown): AssistantError {
  const candidate = error as { code?: unknown; message?: unknown }
  return {
    code: typeof candidate?.code === 'string' ? candidate.code : 'assistant_failed',
    message: typeof candidate?.message === 'string' ? candidate.message : 'Assistant operation failed.',
    retriable: false,
  }
}
