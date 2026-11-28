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
  issueRpaAssistantImageAuthorization,
  appendRpaAssistantConversationMessage,
  listRpaAssistantAttachments,
	listRpaAssistantConversation,
	listRpaAssistantSessions,
  onRpaAssistantGeneration,
  revokeRpaAssistantAdmission,
  revokeRpaAssistantImageAuthorization,
  startRpaAssistantGeneration,
  submitRpaAssistantClarification,
  uploadRpaAssistantAttachment,
  type RpaAssistantClarificationAnswer,
  type RpaAssistantCommitResult,
  type RpaAssistantGenerationEvent,
  type RpaAssistantGenerationStartInput,
  type RpaAssistantPageContextSummary,
  type RpaAssistantPatchAdmission,
  type RpaAssistantImageAuthorization,
} from '../../../shared/backend/client'
import { assistantReducer, initialAssistantState, workflowDefinitionHash, type AssistantError, type AssistantMode } from './assistantState'
import { extendGeneratedSegment, generatedSegment, type GeneratedSegment } from './generatedSegment'
import { useRpaAssistantAttachments, type RpaAssistantAttachmentAPI } from './useRpaAssistantAttachments'

export type RpaAssistantImagePolicy = 'ask' | 'always' | 'never'
type WorkflowAssistantMode = Exclude<AssistantMode, 'repair'>
type GenerationStartOptions = {
	prompt: string
	mode: WorkflowAssistantMode
	selectedNodeIds: string[]
	continuation: boolean
	screenshotEnabled: boolean
	attachmentIds: string[]
	requestPrompt?: string
	requirePageContext?: boolean
}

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
  imagePolicy: () => Promise<RpaAssistantImagePolicy>
	issueImages: (input: { sessionId: string; workflowId: string; requestId: string; snapshotId?: string; attachmentIds: string[]; includeScreenshot: boolean }) => Promise<RpaAssistantImageAuthorization>
  revokeImages: (authorizationId: string, sessionId?: string, requestId?: string) => Promise<boolean>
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
  imagePolicy: async () => normalizeImagePolicy((await getRpaAssistantProviderSettings()).screenshotPolicy),
  issueImages: issueRpaAssistantImageAuthorization,
  revokeImages: revokeRpaAssistantImageAuthorization,
}

const defaultAttachmentAPI: RpaAssistantAttachmentAPI = {
  upload: uploadRpaAssistantAttachment,
  list: listRpaAssistantAttachments,
  listMessages: listRpaAssistantConversation,
	appendMessage: appendRpaAssistantConversationMessage,
	restoreSessionId: async workflowId => (await listRpaAssistantSessions('', 50)).sessions.find(session => session.workflowId === workflowId && session.sessionId.startsWith('assistant-session-'))?.sessionId || '',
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
  attachmentAPI?: RpaAssistantAttachmentAPI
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
  attachmentAPI = defaultAttachmentAPI,
}: UseRpaAssistantInput) {
  const [state, dispatch] = useReducer(assistantReducer, undefined, initialAssistantState)
  const [focusedChangeId, setFocusedChangeId] = useState('')
  const [lastCommitResult, setLastCommitResult] = useState<RpaAssistantCommitResult<WorkflowDefinition> | null>(null)
	const [lastGeneratedSegment, setLastGeneratedSegment] = useState<GeneratedSegment | null>(null)
  const [imagePolicy, setImagePolicy] = useState<RpaAssistantImagePolicy>('ask')
  const attachments = useRpaAssistantAttachments({ workflowId, api: attachmentAPI, createSessionId: createConversationSessionId })
  const stateRef = useRef(state)
  const workflowIdRef = useRef(workflowId)
  const previousWorkflowIdRef = useRef(workflowId)
  const previousProfileScopeRef = useRef(`${profileId}\u0000${targetId}`)
  const unsubscribeRef = useRef<(() => void) | null>(null)
  const subscribedSessionRef = useRef('')
  const pendingSessionRef = useRef('')
  const pendingRequestRef = useRef('')
  const applyLockRef = useRef('')
  const autoAppliedAdmissionRef = useRef('')
  const pendingCommitSessionRef = useRef('')
  const detachedSessionRef = useRef('')
  const recoveryAdmissionRef = useRef<RpaAssistantPatchAdmission | null>(null)
  const operationEpochRef = useRef(0)
  const dockOpenRef = useRef(false)
  const profileIdRef = useRef(profileId)
  const targetIdRef = useRef(targetId)
  const imageAuthorizationRef = useRef('')
  const persistedTerminalRequestsRef = useRef(new Set<string>())
	const requestKindsRef = useRef(new Map<string, string>())
	const continuationTaskRef = useRef<{ prompt: string; mode: WorkflowAssistantMode; nodeIds: string[]; screenshotEnabled: boolean; attachmentIds: string[]; verificationAttempts: number } | null>(null)

  workflowIdRef.current = workflowId
  profileIdRef.current = profileId
  targetIdRef.current = targetId

  useEffect(() => {
    stateRef.current = state
  }, [state])

  const refreshProvider = useCallback(async () => {
    try {
      const [configured, policy] = await Promise.all([transport.providerConfigured(), transport.imagePolicy()])
      setImagePolicy(policy)
      dispatch({ type: 'provider', configured })
    } catch {
      dispatch({ type: 'provider', configured: false })
    }
  }, [transport])

  useEffect(() => {
    void refreshProvider()
  }, [refreshProvider])

  useEffect(() => {
    if (imagePolicy !== 'never') return
    dispatch({ type: 'screenshot', enabled: false })
    attachments.clearSelection()
  }, [attachments.clearSelection, imagePolicy])

  const persistMessage = useCallback(async (sessionId: string, role: 'user' | 'assistant', requestKind: string, text: string, attachmentIds: string[] = []) => {
    if (!attachmentAPI.appendMessage) return
		const message = await attachmentAPI.appendMessage({ sessionId, workflowId: workflowIdRef.current, role, requestKind, text, attachmentIds })
    attachments.addMessage(message)
  }, [attachmentAPI, attachments.addMessage])

  const bindSession = useCallback((sessionId: string) => {
    const previousSessionId = subscribedSessionRef.current
    unsubscribeRef.current?.()
    if (previousSessionId && previousSessionId !== sessionId) {
      if (previousSessionId === pendingCommitSessionRef.current) detachedSessionRef.current = previousSessionId
      else void transport.closeSession(previousSessionId)
    }
    subscribedSessionRef.current = sessionId
    unsubscribeRef.current = transport.subscribe(sessionId, event => {
      dispatch({ type: 'event', event })
		if (event.type === 'draft' && typeof event.payload.workingNodeId === 'string') setFocusedChangeId(event.payload.workingNodeId)
		if (event.type === 'validation') {
			const preview = event.payload.preview as { nodes?: Array<{ id?: unknown }> } | undefined
			if (typeof preview?.nodes?.[0]?.id === 'string') setFocusedChangeId(preview.nodes[0].id)
		}
      if (!event.terminal || persistedTerminalRequestsRef.current.has(event.requestId)) return
      persistedTerminalRequestsRef.current.add(event.requestId)
      while (persistedTerminalRequestsRef.current.size > 128) persistedTerminalRequestsRef.current.delete(persistedTerminalRequestsRef.current.values().next().value as string)
      if (event.sessionId === stateRef.current.sessionId) {
        imageAuthorizationRef.current = ''
        dispatch({ type: 'screenshot', enabled: false })
      }
      const reply = terminalReply(event)
	  const requestKind = requestKindsRef.current.get(event.requestId) || 'generate'
	  requestKindsRef.current.delete(event.requestId)
	  if (reply) void persistMessage(event.sessionId, 'assistant', requestKind, reply)
      if (event.type === 'failed' || event.type === 'cancelled') void transport.closeSession(event.sessionId)
    })
  }, [persistMessage, transport])

  const revokeImages = useCallback(async () => {
    const authorizationId = imageAuthorizationRef.current
    if (!authorizationId) return
    imageAuthorizationRef.current = ''
    dispatch({ type: 'screenshot', enabled: false })
    try {
      await transport.revokeImages(authorizationId, stateRef.current.sessionId, stateRef.current.requestId)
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
		if (!attachments.sessionId) void attachments.restoreLatest()
		if (profileId && stateRef.current.mode !== 'chat') void captureContext(epoch, workflowId, profileId, targetId).catch(() => {})
	}, [attachments.restoreLatest, attachments.sessionId, captureContext, profileId, refreshProvider, targetId, workflowId])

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
	continuationTaskRef.current = null
    const commitPending = Boolean(applyLockRef.current && pendingCommitSessionRef.current === current.sessionId)
    if (commitPending) detachedSessionRef.current = current.sessionId
    const cancellation = !commitPending && current.requestId ? transport.cancel(current.sessionId, current.requestId) : Promise.resolve(false)
    const imageAuthorizationId = imageAuthorizationRef.current
    imageAuthorizationRef.current = ''
    const imageRevocation = imageAuthorizationId ? transport.revokeImages(imageAuthorizationId, current.sessionId, current.requestId) : Promise.resolve(false)
    const admissionRevocation = !commitPending && current.admission ? transport.revokeAdmission(current.admission.admissionId, 'session_closed') : Promise.resolve(false)
    const sessionClose = !commitPending && current.sessionId ? transport.closeSession(current.sessionId) : Promise.resolve()
    await Promise.allSettled([cancellation, imageRevocation, admissionRevocation, sessionClose])
  }, [transport])

  useEffect(() => {
    const previous = previousWorkflowIdRef.current
    previousWorkflowIdRef.current = workflowId
		if (!previous || previous === workflowId) return
		setLastCommitResult(null)
		setLastGeneratedSegment(null)
		continuationTaskRef.current = null
		if (stateRef.current.sessionId) void close()
  }, [close, workflowId])

  useEffect(() => {
    operationEpochRef.current++
  }, [profileId, targetId, workflowId])

  useEffect(() => {
    const scope = `${profileId}\u0000${targetId}`
    const previous = previousProfileScopeRef.current
    previousProfileScopeRef.current = scope
    if (previous === scope) return
    if (stateRef.current.sessionId && stateRef.current.status !== 'applied') void close()
    else dispatch({ type: 'context-clear' })
  }, [close, profileId, targetId])

  useEffect(() => () => {
    unsubscribeRef.current?.()
    const current = stateRef.current
    if (current.sessionId === pendingCommitSessionRef.current) detachedSessionRef.current = current.sessionId
    else if (current.sessionId) void transport.closeSession(current.sessionId)
    if (imageAuthorizationRef.current) void transport.revokeImages(imageAuthorizationRef.current, current.sessionId, current.requestId)
    if (applyLockRef.current) releaseMutationLock(applyLockRef.current)
  }, [releaseMutationLock, transport])

  const setScreenshotEnabled = useCallback(async (enabled: boolean) => {
    if (imagePolicy !== 'ask') return
    if (!enabled) await revokeImages()
    dispatch({ type: 'screenshot', enabled })
  }, [imagePolicy, revokeImages])

  const startRequest = useCallback(async (options?: GenerationStartOptions): Promise<boolean> => {
    if (['context', 'interpretation', 'retrieval', 'generation', 'cancelling', 'applying', 'discarding'].includes(stateRef.current.status)) return false
    const expectedWorkflowId = workflowId
    const expectedProfileId = profileId
    const expectedTargetId = targetId
    const epoch = ++operationEpochRef.current
    let request: RpaAssistantGenerationStartInput | undefined
    let sessionId = ''
    let requestId = ''
    let authorizationId = ''
    let screenshotEnabled = false
    let selectedAttachmentIds: string[] = []
    try {
      const current = stateRef.current
	  const prompt = (options?.prompt ?? current.prompt).trim()
	  const mode = options?.mode ?? current.mode
	  const requestedNodeIds = options?.selectedNodeIds ?? selectedNodeIds
	  screenshotEnabled = options?.screenshotEnabled ?? current.screenshotEnabled
      if (!current.configured) throw new Error('Configure and test an AI model first.')
      if (!workflowId) throw new Error('Open a workflow first.')
	  if (mode === 'repair') throw new Error('Repair mode is available in Plan 6.')
	  if (!prompt) throw new Error('Describe the workflow outcome first.')
      const [configured, policy] = await Promise.all([transport.providerConfigured(), transport.imagePolicy()])
      if (!scopeCurrent(epoch, expectedWorkflowId, expectedProfileId, expectedTargetId)) throw staleOperationError()
      if (!configured) throw new Error('Configure and test an AI model first.')
      setImagePolicy(policy)
      const before = structuredClone(definitionRef.current)
      const baseDefinitionHash = await workflowDefinitionHash(before)
      if (!scopeCurrent(epoch, expectedWorkflowId, expectedProfileId, expectedTargetId)) throw staleOperationError()
	  let context: RpaAssistantPageContextSummary | null = null
	  const screenshotRequired = policy === 'ask' && screenshotEnabled
	  const pageContextRequired = options?.requirePageContext === true || screenshotRequired
	  if (pageContextRequired && !expectedProfileId) throw new Error('请先连接要截图或调试的浏览器页面。')
	  if (expectedProfileId && (mode !== 'chat' || pageContextRequired || policy === 'always')) {
		try {
		  context = await captureContext(epoch, expectedWorkflowId, expectedProfileId, expectedTargetId)
		  } catch (error) {
			if (pageContextRequired || !scopeCurrent(epoch, expectedWorkflowId, expectedProfileId, expectedTargetId)) throw error
			dispatch({ type: 'context-clear' })
		  }
	  }
	  if (!scopeCurrent(epoch, expectedWorkflowId, expectedProfileId, expectedTargetId)) throw staleOperationError()
      const currentDefinitionHash = await workflowDefinitionHash(definitionRef.current)
      if (!scopeCurrent(epoch, expectedWorkflowId, expectedProfileId, expectedTargetId)) throw staleOperationError()
      if (baseDefinitionHash !== currentDefinitionHash) throw new Error('Workflow changed while page context was captured.')
      sessionId = pendingSessionRef.current || attachments.sessionId || attachments.ensureSession()
      requestId = pendingRequestRef.current || createRpaAssistantRequestId('assistant-request')
      pendingSessionRef.current = ''
      pendingRequestRef.current = ''
	  const includeScreenshot = policy === 'always' ? Boolean(context?.screenshot) : policy === 'ask' && screenshotEnabled
	  if (policy === 'ask' && screenshotEnabled && !context?.screenshot) throw new Error('No snapshot-bound screenshot is available.')
	  selectedAttachmentIds = policy === 'never' ? [] : options?.attachmentIds ?? attachments.selectedIds
      if (selectedAttachmentIds.length + (includeScreenshot ? 1 : 0) > 4) throw new Error('A request can include at most four images, including the current-page screenshot.')
      if (includeScreenshot || selectedAttachmentIds.length > 0) {
			const authorization = await transport.issueImages({
			sessionId, workflowId, requestId, snapshotId: includeScreenshot ? context?.snapshotId : undefined, attachmentIds: selectedAttachmentIds, includeScreenshot,
        })
        authorizationId = authorization.authorizationId
        imageAuthorizationRef.current = authorizationId
		dispatch({ type: 'screenshot', enabled: screenshotEnabled, authorizationId })
      }
	  const requestKind = mode === 'create' ? 'generate' : mode
	  if (!options?.continuation) await persistMessage(sessionId, 'user', requestKind, prompt, selectedAttachmentIds)
	  if (!scopeCurrent(epoch, expectedWorkflowId, expectedProfileId, expectedTargetId)) throw staleOperationError()
	  requestKindsRef.current.set(requestId, requestKind)
      bindSession(sessionId)
      dispatch({ type: 'request', sessionId, requestId, status: 'context' })
      request = {
        sessionId,
        requestId,
        workflowId,
        profileId,
		targetId: context?.targetId || '',
		snapshotId: context?.snapshotId,
		prompt: options?.requestPrompt ?? (options?.continuation ? continuationPrompt(prompt) : prompt),
		mode,
		selectedNodeIds: requestedNodeIds,
        baseDefinition: before,
        baseDefinitionHash,
		contextPolicy: {
		  includePage: Boolean(context),
		  includeSelectedGraph: true,
          includeScreenshot,
        },
        imageAuthorizationId: authorizationId,
      }
    } catch (error) {
	  if (requestId) requestKindsRef.current.delete(requestId)
      if (authorizationId) {
        imageAuthorizationRef.current = ''
        void transport.revokeImages(authorizationId, sessionId, requestId)
      }
      if (scopeCurrent(epoch, expectedWorkflowId, expectedProfileId, expectedTargetId)) {
        dispatch({ type: 'request-failed', error: errorFromUnknown(error) })
      }
      return false
    }
    if (!scopeCurrent(epoch, expectedWorkflowId, expectedProfileId, expectedTargetId)) throw staleOperationError()
    try {
      await transport.start(request)
	  if (!options?.continuation) {
		continuationTaskRef.current = { prompt: request.prompt, mode: request.mode, nodeIds: [], screenshotEnabled, attachmentIds: selectedAttachmentIds, verificationAttempts: 0 }
		attachments.clearSelection()
		dispatch({ type: 'prompt', prompt: '' })
	  }
    } catch (error) {
	  requestKindsRef.current.delete(requestId)
      if (authorizationId) void transport.revokeImages(authorizationId, sessionId, requestId)
      imageAuthorizationRef.current = ''
      void transport.closeSession(sessionId)
      if (scopeCurrent(epoch, expectedWorkflowId, expectedProfileId, expectedTargetId)) {
        const assistantError = errorFromUnknown(error)
        dispatch({ type: 'request-failed', error: assistantError })
        void persistMessage(sessionId, 'assistant', 'generate', assistantError.message)
      }
      return false
    }
    if (!scopeCurrent(epoch, expectedWorkflowId, expectedProfileId, expectedTargetId)) {
      void transport.cancel(sessionId, requestId)
      void transport.closeSession(sessionId)
      throw staleOperationError()
    }
	return true
  }, [attachments, bindSession, captureContext, definitionRef, persistMessage, profileId, scopeCurrent, selectedNodeIds, targetId, transport, workflowId])

	const start = useCallback(async (): Promise<void> => {
		continuationTaskRef.current = null
		await startRequest()
	}, [startRequest])

	const continueAfterNavigation = useCallback((nodeIds: string[]) => {
		const task = continuationTaskRef.current
		if (!task || nodeIds.length === 0) return Promise.resolve(false)
		return startRequest({ prompt: task.prompt, mode: task.mode, selectedNodeIds: nodeIds, continuation: true, screenshotEnabled: task.screenshotEnabled, attachmentIds: task.attachmentIds })
	}, [startRequest])

	const verifyAfterRun = useCallback((nodeIds: string[]) => {
		const task = continuationTaskRef.current
		if (!task || nodeIds.length === 0 || task.verificationAttempts >= 2) return Promise.resolve(false)
		task.verificationAttempts++
		return startRequest({
			prompt: task.prompt, mode: 'chat', selectedNodeIds: nodeIds, continuation: true,
			screenshotEnabled: task.screenshotEnabled, attachmentIds: task.attachmentIds,
			requestPrompt: verificationPrompt(task.prompt), requirePageContext: true,
		})
	}, [startRequest])

  const answerClarification = useCallback(async (answers: RpaAssistantClarificationAnswer[]) => {
    const current = stateRef.current
    if (!current.clarification || !current.requestId || !current.sessionId) return
    const requestId = createRpaAssistantRequestId('assistant-clarification')
    const forRequestId = current.requestId
	requestKindsRef.current.set(requestId, 'clarification')
    dispatch({ type: 'request', sessionId: current.sessionId, requestId, status: 'interpretation' })
	try {
	  await transport.clarify({
	    sessionId: current.sessionId,
	    requestId,
	    forRequestId,
	    round: current.clarification.round,
	    answers,
	  })
	} catch (error) {
	  requestKindsRef.current.delete(requestId)
	  const assistantError = errorFromUnknown(error)
	  dispatch({ type: 'request-failed', error: assistantError })
	  void persistMessage(current.sessionId, 'assistant', 'clarification', assistantError.message)
	}
  }, [persistMessage, transport])

  const cancel = useCallback(async () => {
    const current = stateRef.current
    if (!current.sessionId || !current.requestId) return false
    dispatch({ type: 'cancelling' })
    operationEpochRef.current++
    try {
      const [accepted] = await Promise.all([transport.cancel(current.sessionId, current.requestId), revokeImages()])
      return accepted
    } catch (error) {
      dispatch({ type: 'request-failed', error: errorFromUnknown(error) })
      return false
    } finally {
      dispatch({ type: 'cancel-settled', sessionId: current.sessionId, requestId: current.requestId })
    }
  }, [revokeImages, transport])

  const applyResult = useCallback(async (recover = false) => {
    const current = stateRef.current
    const admission = recover ? recoveryAdmissionRef.current || current.admission : current.admission
    if (!admission?.preview.applyEnabled || applyLockRef.current) return false
    const expectedWorkflowId = workflowIdRef.current
    if (admission.workflowId !== expectedWorkflowId) return false
    const before = structuredClone(definitionRef.current)
    const applyEpoch = operationEpochRef.current
    const expectedHash = await workflowDefinitionHash(before)
    if (operationEpochRef.current !== applyEpoch || !dockOpenRef.current || stateRef.current.admission?.admissionId !== admission.admissionId || applyLockRef.current) return false
    if (expectedHash !== admission.baseDefinitionHash) {
      dispatch({ type: 'apply-failed', stale: true, error: staleError('Workflow changed after preview.') })
      return false
    }
    const lockToken = acquireMutationLock()
    if (!lockToken) {
      dispatch({ type: 'apply-failed', error: { code: 'workflow_busy', message: '画布正在更新，请稍后重新应用。', retriable: true } })
      return false
    }
    applyLockRef.current = lockToken
    pendingCommitSessionRef.current = current.sessionId
    recoveryAdmissionRef.current = admission
    const recovery = {
      admissionId: admission.admissionId, workflowId: admission.workflowId,
      definitionHash: admission.definitionHash, baseDefinitionHash: admission.baseDefinitionHash,
    }
    dispatch({ type: 'applying', recovery })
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
		let segment = generatedSegment(admission.admissionId, before, result.definition, admission.continuationRequired === true, admission.preview.nodes.filter(change => change.after).map(change => change.id))
		const continuation = continuationTaskRef.current
		if (segment && continuation?.nodeIds.length) segment = extendGeneratedSegment(segment, continuation.nodeIds, result.definition)
		setLastGeneratedSegment(segment)
		if (segment && continuation) continuation.nodeIds = segment.nodeIds
      onSelectNode?.(admission.preview.nodes.find(change => change.after)?.after?.id || '')
      recoveryAdmissionRef.current = null
      dispatch({ type: 'applied' })
      void transport.closeSession(current.sessionId)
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

  useEffect(() => {
    const admission = state.admission
    if (!state.open || state.mode === 'repair' || state.status !== 'patch' || !admission?.preview.applyEnabled) return
    if (!state.terminalRequests.has(state.requestId) || autoAppliedAdmissionRef.current === admission.admissionId) return
    autoAppliedAdmissionRef.current = admission.admissionId
    void applyResult()
  }, [state.open, state.mode, state.status, state.admission, state.requestId, state.terminalRequests, applyResult])

  const discard = useCallback(async () => {
    const admission = stateRef.current.admission
    if (!admission) return
    dispatch({ type: 'discarding' })
    try {
      await transport.revokeAdmission(admission.admissionId, 'discard')
    } finally {
      void transport.closeSession(stateRef.current.sessionId)
      recoveryAdmissionRef.current = null
      dispatch({ type: 'discarded' })
    }
  }, [transport])

  const resumeConversation = useCallback(async (sessionId: string) => {
	if (!sessionId.startsWith('assistant-session-')) throw new Error('Repair conversations cannot be resumed in the workflow Assistant.')
    const current = stateRef.current
    if (current.admission || ['context', 'interpretation', 'retrieval', 'generation', 'applying'].includes(current.status)) {
      throw new Error('Please finish or discard the current Assistant request first.')
    }
    if (current.sessionId && current.sessionId !== sessionId) await transport.closeSession(current.sessionId)
    await attachments.resume(sessionId)
    pendingSessionRef.current = sessionId
    dispatch({ type: 'reset-draft' })
    dispatch({ type: 'prompt', prompt: '' })
  }, [attachments, transport])

  const acceptRepairAdmission = useCallback((sessionId: string, requestId: string, admission: RpaAssistantPatchAdmission) => {
    dockOpenRef.current = true
    operationEpochRef.current++
    setLastCommitResult(null)
    dispatch({ type: 'repair-admission', sessionId, requestId, admission })
  }, [])

  return {
    workflowId,
    state,
    imagePolicy,
    attachments,
    open,
    close,
    refreshProvider,
    setMode: (mode: AssistantMode) => dispatch({ type: 'mode', mode }),
    setPrompt: (prompt: string) => dispatch({ type: 'prompt', prompt }),
    setScreenshotEnabled,
    start,
	continueAfterNavigation,
	verifyAfterRun,
    answerClarification,
    cancel,
    apply: () => applyResult(false),
    recover: () => applyResult(true),
    discard,
    resumeConversation,
    acceptRepairAdmission,
    lastCommitResult,
	lastGeneratedSegment,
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
  const code = typeof candidate?.code === 'string' ? candidate.code : 'assistant_failed'
  return {
    code,
    message: code === 'collector_unavailable'
      ? 'Current page is unavailable. Click “连接页面” to start the selected profile and open the target page, then try again.'
      : typeof candidate?.message === 'string' ? candidate.message : 'Assistant operation failed.',
    retriable: false,
  }
}

function createConversationSessionId(): string {
  return createRpaAssistantRequestId('assistant-session')
}

function normalizeImagePolicy(value: string): RpaAssistantImagePolicy {
  return value === 'always' || value === 'never' ? value : 'ask'
}

function continuationPrompt(prompt: string): string {
	return `${prompt}\n\nThe navigation stage is already present in the current graph and has run successfully. Continue from the selected navigation node using the newly captured page context. Do not recreate navigation that is already in the graph.`
}

function verificationPrompt(prompt: string): string {
	return `Verify the current browser page and selected workflow nodes against this original task: ${prompt}\nIf the current page satisfies the requested outcome and stop condition, return a concise chat response. If it does not, return a task_spec that modifies the selected workflow nodes to correct the mismatch. Do not recreate steps that already work.`
}

function terminalReply(event: RpaAssistantGenerationEvent): string {
  if (event.type === 'cancelled') return 'The request was cancelled.'
  if (event.type === 'failed') return typeof event.payload.message === 'string' ? event.payload.message : 'Assistant generation failed.'
  if (event.type !== 'completed') return ''
	if (event.payload.result === 'chat_response' && typeof event.payload.text === 'string') return event.payload.text
  if (event.stage === 'clarification_required') return 'More information is required before the workflow can be generated.'
  if (event.payload.result === 'patch_ready') {
    const admission = event.payload.admission as RpaAssistantPatchAdmission | undefined
    const requirements = admission?.preview.unresolvedRequirements || []
    return ['工作流修改已生成。', ...requirements.map(item => `待配置：${item}`)].join('\n')
  }
  return 'The Assistant request completed.'
}
