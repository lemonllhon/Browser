import type {
  RpaAssistantClarification,
  RpaAssistantGenerationEvent,
  RpaAssistantPageContextSummary,
  RpaAssistantPatchAdmission,
  RpaAssistantPreview,
  RpaAssistantTaskSpec,
  RpaAssistantUsage,
} from '../../../shared/backend/client'
import { decodePatchAdmission } from '../../../shared/ipc/rpaAssistantGeneration'

export type AssistantMode = 'chat' | 'create' | 'modify' | 'repair'
export type AssistantStatus =
  | 'closed'
  | 'unconfigured'
  | 'idle'
  | 'context'
  | 'interpretation'
  | 'clarification'
  | 'retrieval'
  | 'generation'
  | 'cancelling'
  | 'cancelled'
  | 'failure'
  | 'patch'
  | 'applying'
  | 'discarding'
  | 'applied'
  | 'stale'
  | 'expired'
  | 'revoked'

export type AssistantError = {
  code: string
  message: string
  retriable: boolean
}

export type AssistantState = {
  open: boolean
  configured: boolean
  status: AssistantStatus
  mode: AssistantMode
  prompt: string
  sessionId: string
  requestId: string
  globalSequence: number
  terminalRequests: ReadonlySet<string>
  context: RpaAssistantPageContextSummary | null
  task: RpaAssistantTaskSpec | null
  clarification: RpaAssistantClarification | null
  retrieval: { nodeTypes: string[]; templateKeys: string[]; explanation: string[] } | null
  admission: RpaAssistantPatchAdmission | null
  preview: RpaAssistantPreview | null
  usage: RpaAssistantUsage | null
  error: AssistantError | null
  screenshotEnabled: boolean
  screenshotAuthorizationId: string
  commitRecovery: { admissionId: string; workflowId: string; definitionHash: string; baseDefinitionHash: string } | null
}

export type AssistantAction =
  | { type: 'open' }
  | { type: 'close' }
  | { type: 'provider'; configured: boolean }
  | { type: 'mode'; mode: AssistantMode }
  | { type: 'prompt'; prompt: string }
  | { type: 'screenshot'; enabled: boolean; authorizationId?: string }
  | { type: 'request'; sessionId: string; requestId: string; status: AssistantStatus }
  | { type: 'request-failed'; error: AssistantError }
  | { type: 'context-ready'; context: RpaAssistantPageContextSummary }
  | { type: 'context-cached'; context: RpaAssistantPageContextSummary }
  | { type: 'context-clear' }
  | { type: 'restore-recovery'; admission: RpaAssistantPatchAdmission }
  | { type: 'repair-admission'; sessionId: string; requestId: string; admission: RpaAssistantPatchAdmission }
  | { type: 'event'; event: RpaAssistantGenerationEvent }
  | { type: 'cancelling' }
  | { type: 'cancel-settled'; sessionId: string; requestId: string }
  | { type: 'applying'; recovery: NonNullable<AssistantState['commitRecovery']> }
  | { type: 'apply-failed'; error: AssistantError; stale?: boolean }
  | { type: 'applied' }
  | { type: 'discarding' }
  | { type: 'discarded' }
  | { type: 'reset-draft' }

export function initialAssistantState(): AssistantState {
  return {
    open: false,
    configured: false,
    status: 'closed',
    mode: 'chat',
    prompt: '',
    sessionId: '',
    requestId: '',
    globalSequence: 0,
    terminalRequests: new Set(),
    context: null,
    task: null,
    clarification: null,
    retrieval: null,
    admission: null,
    preview: null,
    usage: null,
    error: null,
    screenshotEnabled: false,
    screenshotAuthorizationId: '',
    commitRecovery: null,
  }
}

export function assistantReducer(state: AssistantState, action: AssistantAction): AssistantState {
  switch (action.type) {
    case 'open':
      return { ...state, open: true, status: state.configured ? state.admission ? 'patch' : 'idle' : 'unconfigured' }
    case 'close':
      return { ...initialAssistantState(), configured: state.configured, commitRecovery: state.commitRecovery }
    case 'provider':
      return { ...state, configured: action.configured, status: state.open ? action.configured ? state.status === 'unconfigured' ? 'idle' : state.status : 'unconfigured' : state.status }
    case 'mode':
      return action.mode === 'repair' ? state : { ...state, mode: action.mode }
    case 'prompt':
      return { ...state, prompt: action.prompt }
    case 'screenshot':
      return { ...state, screenshotEnabled: action.enabled, screenshotAuthorizationId: action.authorizationId || '' }
    case 'request':
      return {
        ...state,
        sessionId: action.sessionId,
        requestId: action.requestId,
        globalSequence: 0,
        terminalRequests: state.terminalRequests,
        status: action.status,
        error: null,
        admission: action.status === 'context' ? null : state.admission,
        preview: action.status === 'context' ? null : state.preview,
      }
    case 'request-failed':
      return { ...state, status: errorState(action.error.code), error: action.error }
    case 'context-ready':
      return { ...state, context: action.context, status: 'interpretation' }
    case 'context-cached':
      return { ...state, context: action.context }
    case 'context-clear':
      return { ...state, context: null, screenshotEnabled: false, screenshotAuthorizationId: '' }
    case 'restore-recovery':
      return { ...state, admission: action.admission, preview: action.admission.preview, status: 'stale' }
    case 'repair-admission':
      return {
        ...state, open: true, configured: true, mode: 'repair', sessionId: action.sessionId, requestId: action.requestId,
        admission: action.admission, preview: action.admission.preview, status: 'patch', error: null,
      }
    case 'event':
      return reduceAssistantEvent(state, action.event)
    case 'cancelling':
      return { ...state, status: 'cancelling', screenshotEnabled: false, screenshotAuthorizationId: '' }
    case 'cancel-settled':
      return state.status === 'cancelling' && state.sessionId === action.sessionId && state.requestId === action.requestId
        ? { ...state, status: 'cancelled' }
        : state
    case 'applying':
      return { ...state, status: 'applying', error: null, commitRecovery: action.recovery }
    case 'apply-failed':
      return { ...state, status: action.stale ? 'stale' : 'failure', error: action.error }
    case 'applied':
      return { ...state, status: 'applied', error: null, admission: null, preview: null, commitRecovery: null }
    case 'discarding':
      return { ...state, status: 'discarding' }
    case 'discarded':
      return { ...state, status: 'idle', admission: null, preview: null, task: null, clarification: null, retrieval: null, error: null, commitRecovery: null }
    case 'reset-draft':
      return { ...state, status: state.configured ? 'idle' : 'unconfigured', admission: null, preview: null, task: null, clarification: null, retrieval: null, error: null, commitRecovery: null }
  }
}

function reduceAssistantEvent(state: AssistantState, event: RpaAssistantGenerationEvent): AssistantState {
  if (event.sessionId !== state.sessionId || event.sequence <= state.globalSequence || state.terminalRequests.has(event.requestId)) return state
  if (event.requestId !== state.requestId) return state
  if ((state.status === 'cancelling' || state.status === 'cancelled') && event.type !== 'cancelled') return state
  const terminalRequests = new Set(state.terminalRequests)
  if (event.terminal) terminalRequests.add(event.requestId)
  while (terminalRequests.size > 128) terminalRequests.delete(terminalRequests.values().next().value as string)
  const next: AssistantState = { ...state, globalSequence: event.sequence, terminalRequests }
  if (event.type === 'context') {
    return { ...next, status: 'context' }
  }
  if (event.type === 'interpretation') {
    const task = taskSpecFromPayload(event.payload)
    return { ...next, status: 'interpretation', task: task || state.task }
  }
  if (event.type === 'clarification') {
    return { ...next, status: 'clarification', clarification: clarificationFromPayload(event.payload) }
  }
  if (event.type === 'retrieval') {
    return { ...next, status: 'retrieval', retrieval: retrievalFromPayload(event.payload) }
  }
  if (event.type === 'generation' || event.type === 'correction') {
    return { ...next, status: 'generation' }
  }
	if (event.type === 'draft') {
		return { ...next, status: 'generation', preview: draftPreviewFromPayload(event.payload) || next.preview }
	}
  if (event.type === 'usage') {
    return { ...next, usage: usageFromPayload(event.payload) }
  }
  if (event.type === 'validation' || event.type === 'admission') {
    const admission = admissionFromPayload(event.payload)
    const preview = previewFromPayload(event.payload) || admission?.preview || next.preview
    return { ...next, status: admission ? 'patch' : next.status, admission: admission || next.admission, preview }
  }
  if (event.type === 'cancelled') {
    return { ...next, status: 'cancelled', screenshotEnabled: false, screenshotAuthorizationId: '' }
  }
  if (event.type === 'failed') {
    const error = errorFromPayload(event.payload)
		return { ...next, status: errorState(error.code), error, preview: next.admission ? next.preview : null, screenshotEnabled: false, screenshotAuthorizationId: '' }
  }
  if (event.type === 'completed') {
    const admission = admissionFromPayload(event.payload)
	return { ...next, status: event.payload.result === 'chat_response' ? 'idle' : admission ? 'patch' : next.status, admission: admission || next.admission, preview: admission?.preview || next.preview }
  }
  return next
}

function taskSpecFromPayload(payload: Record<string, unknown>): RpaAssistantTaskSpec | null {
  if (typeof payload.outcome !== 'string' || typeof payload.startingState !== 'string' || !Array.isArray(payload.operations)) return null
  return payload as RpaAssistantTaskSpec
}

function clarificationFromPayload(payload: Record<string, unknown>): RpaAssistantClarification {
  if ((payload.round !== 1 && payload.round !== 2) || !Array.isArray(payload.questions)) throw new Error('Assistant clarification payload is invalid.')
  return payload as RpaAssistantClarification
}

function retrievalFromPayload(payload: Record<string, unknown>): AssistantState['retrieval'] {
  return {
    nodeTypes: stringList(payload.nodeTypes),
    templateKeys: stringList(payload.templateKeys),
    explanation: stringList(payload.explanation),
  }
}

function admissionFromPayload(payload: Record<string, unknown>): RpaAssistantPatchAdmission | null {
  return payload.admission ? decodePatchAdmission(payload.admission) : null
}

function previewFromPayload(payload: Record<string, unknown>): RpaAssistantPreview | null {
  if (!payload.preview || typeof payload.preview !== 'object' || Array.isArray(payload.preview)) return null
  const preview = payload.preview as Partial<RpaAssistantPreview>
  if (!Array.isArray(preview.nodes) || !Array.isArray(preview.edges) || typeof preview.applyEnabled !== 'boolean') return null
  return preview as RpaAssistantPreview
}

function draftPreviewFromPayload(payload: Record<string, unknown>): RpaAssistantPreview | null {
	if (!payload.preview || typeof payload.preview !== 'object' || Array.isArray(payload.preview)) return null
	const draft = payload.preview as Partial<RpaAssistantPreview>
	if (!Array.isArray(draft.nodes) || !Array.isArray(draft.edges)) return null
	return {
		nodes: draft.nodes,
		edges: draft.edges,
		unresolvedRequirements: [],
		validation: { schemaVersion: 1, status: 'draft', findings: [], applyEnabled: false, blockingReasons: [] },
		risk: { level: 'low', findings: [], actionIds: [] },
		idMap: {},
		applyEnabled: false,
		blockingReasons: [],
	}
}

function usageFromPayload(payload: Record<string, unknown>): RpaAssistantUsage {
  const usage: RpaAssistantUsage = {}
  if (typeof payload.inputTokens === 'number') usage.inputTokens = payload.inputTokens
  if (typeof payload.outputTokens === 'number') usage.outputTokens = payload.outputTokens
  if (typeof payload.totalTokens === 'number') usage.totalTokens = payload.totalTokens
  return usage
}

function errorFromPayload(payload: Record<string, unknown>): AssistantError {
  return {
    code: typeof payload.code === 'string' ? payload.code : 'assistant_failed',
    message: typeof payload.message === 'string' ? payload.message : 'Assistant request failed.',
    retriable: payload.retriable === true,
  }
}

function errorState(code: string): AssistantStatus {
  if (code.includes('workflow_stale') || code.includes('context_stale')) return 'stale'
  if (code.includes('expired')) return 'expired'
  if (code.includes('revoked')) return 'revoked'
  return 'failure'
}

function stringList(value: unknown): string[] {
  return Array.isArray(value) ? value.filter((item): item is string => typeof item === 'string') : []
}

export function canonicalJSONStringify(value: unknown): string {
  if (value === null) return 'null'
  if (typeof value === 'string' || typeof value === 'boolean') return JSON.stringify(value)
  if (typeof value === 'number') {
    if (!Number.isFinite(value)) throw new Error('Workflow contains a non-finite number.')
    return JSON.stringify(Object.is(value, -0) ? 0 : value)
  }
  if (Array.isArray(value)) return `[${value.map(canonicalJSONStringify).join(',')}]`
  if (typeof value === 'object') {
    const input = value as Record<string, unknown>
    return `{${Object.keys(input).sort().map(key => `${JSON.stringify(key)}:${canonicalJSONStringify(input[key])}`).join(',')}}`
  }
  throw new Error('Workflow contains a non-JSON value.')
}

export async function workflowDefinitionHash(definition: unknown): Promise<string> {
  const input = definition as {
    schemaVersion?: unknown
    nodes?: Array<Record<string, unknown>>
    edges?: Array<Record<string, unknown>>
    variables?: Record<string, string>
    settings?: Record<string, string>
  }
  const normalized = {
    schemaVersion: input.schemaVersion,
    nodes: (input.nodes || []).map(node => ({
      id: node.id, type: node.type, label: node.label ?? '', x: node.x, y: node.y, config: node.config || {},
    })),
    edges: (input.edges || []).map(edge => ({
      id: edge.id, source: edge.source, target: edge.target, label: edge.label ?? '', condition: edge.condition ?? '',
      edgeType: edge.edgeType ?? '', pathStrategy: edge.pathStrategy ?? '', description: edge.description ?? '',
    })),
    variables: input.variables || {},
    settings: input.settings || {},
  }
  const canonical = canonicalJSONStringify(normalized)
  const digest = await globalThis.crypto.subtle.digest('SHA-256', new TextEncoder().encode(canonical))
  return Array.from(new Uint8Array(digest), value => value.toString(16).padStart(2, '0')).join('')
}
