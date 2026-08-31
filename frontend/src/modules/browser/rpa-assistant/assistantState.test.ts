import { describe, expect, it } from 'vitest'
import { assistantReducer, canonicalJSONStringify, initialAssistantState, workflowDefinitionHash } from './assistantState'
import type { RpaAssistantGenerationEvent, RpaAssistantPatchAdmission } from '../../../shared/backend/client'

describe('RPA assistant reducer', () => {
  it('covers unconfigured, request phases, cancellation, and failure states', () => {
    let state = assistantReducer(initialAssistantState(), { type: 'open' })
    expect(state.status).toBe('unconfigured')
    state = assistantReducer(state, { type: 'provider', configured: true })
    state = assistantReducer(state, { type: 'screenshot', enabled: true, authorizationId: 'grant' })
    state = assistantReducer(state, { type: 'request-failed', error: { code: 'collector_unavailable', message: 'Start the profile', retriable: true } })
    expect(state.status).toBe('failure')
    expect(state.screenshotAuthorizationId).toBe('grant')
    state = assistantReducer(state, { type: 'request', sessionId: 'session', requestId: 'request', status: 'context' })
    for (const [type, expected] of [
      ['context', 'context'], ['interpretation', 'interpretation'], ['retrieval', 'retrieval'], ['generation', 'generation'],
    ] as const) {
      state = assistantReducer(state, { type: 'event', event: event(type, state.globalSequence + 1) })
      expect(state.status).toBe(expected)
    }
    state = assistantReducer(state, { type: 'cancelling' })
    expect(state.status).toBe('cancelling')
    state = assistantReducer(state, { type: 'event', event: event('cancelled', state.globalSequence + 1, {}, true) })
    expect(state.status).toBe('cancelled')
  })

  it('supports clarification, patch, apply, discard, stale, expired, and revoked states', () => {
    let state = configuredRequestState()
    state = assistantReducer(state, { type: 'event', event: event('clarification', 1, { round: 1, questions: [{ questionId: 'q', prompt: 'Choose', answerKind: 'single_choice', options: ['a'], blockingReason: 'required' }] }) })
    expect(state.status).toBe('clarification')
    state = assistantReducer(state, { type: 'request', sessionId: 'session', requestId: 'request-2', status: 'interpretation' })
    state = assistantReducer(state, { type: 'event', event: event('admission', 2, { admission: admission() }, false, 'request-2') })
    expect(state.status).toBe('patch')
    expect(state.admission?.preview.applyEnabled).toBe(true)
    state = assistantReducer(state, { type: 'applying', recovery: { admissionId: 'admission-opaque-0001', workflowId: 'workflow', definitionHash: 'b'.repeat(64), baseDefinitionHash: 'a'.repeat(64) } })
    expect(state.status).toBe('applying')
    state = assistantReducer(state, { type: 'applied' })
    expect(state.status).toBe('applied')
    expect(state.admission).toBeNull()
    expect(state.preview).toBeNull()
    state = assistantReducer(state, { type: 'discarding' })
    state = assistantReducer(state, { type: 'discarded' })
    expect(state.status).toBe('idle')
    for (const [code, expected] of [['workflow_stale', 'stale'], ['admission_expired', 'expired'], ['admission_revoked', 'revoked']] as const) {
      state = configuredRequestState()
      state = assistantReducer(state, { type: 'event', event: event('failed', 1, { code, message: code, retriable: false }, true) })
      expect(state.status).toBe(expected)
    }
  })

  it('uses session-global order and terminal request isolation', () => {
    let state = configuredRequestState()
    state = assistantReducer(state, { type: 'event', event: event('generation', 2) })
    state = assistantReducer(state, { type: 'event', event: event('completed', 3, {}, true) })
    const terminal = state
    state = assistantReducer(state, { type: 'event', event: event('generation', 4) })
    expect(state).toBe(terminal)
    state = assistantReducer(state, { type: 'request', sessionId: 'session', requestId: 'repair', status: 'generation' })
    state = assistantReducer(state, { type: 'event', event: event('generation', 4, {}, false, 'repair') })
    expect(state.globalSequence).toBe(4)
    const ordered = state
    state = assistantReducer(state, { type: 'event', event: event('generation', 3, {}, false, 'repair') })
    expect(state).toBe(ordered)
  })

	it('returns normal chat responses to idle without a patch admission', () => {
		let state = configuredRequestState()
		state = assistantReducer(state, { type: 'event', event: event('generation', 1) })
		state = assistantReducer(state, { type: 'event', event: event('completed', 2, { result: 'chat_response', text: 'answer' }, true) })
		expect(state.status).toBe('idle')
		expect(state.admission).toBeNull()
	})

  it('bounds retained terminal request identities', () => {
    let state = configuredRequestState()
    for (let index = 1; index <= 140; index++) {
      const requestId = `request-${index}`
      state = assistantReducer(state, { type: 'request', sessionId: 'session', requestId, status: 'generation' })
      state = assistantReducer(state, { type: 'event', event: event('completed', index, {}, true, requestId) })
    }
    expect(state.terminalRequests.size).toBe(128)
    expect(state.terminalRequests.has('request-1')).toBe(false)
    expect(state.terminalRequests.has('request-140')).toBe(true)
  })

  it('canonicalizes and hashes definitions independently of object key order', async () => {
    expect(canonicalJSONStringify({ b: 2, a: 1 })).toBe('{"a":1,"b":2}')
    const left = { schemaVersion: 1, nodes: [], edges: [], variables: { b: '2', a: '1' }, settings: {} }
    const right = { settings: {}, variables: { a: '1', b: '2' }, edges: [], nodes: [], schemaVersion: 1 }
    expect(await workflowDefinitionHash(left)).toBe(await workflowDefinitionHash(right))
  })
})

function configuredRequestState() {
  let state = assistantReducer(initialAssistantState(), { type: 'provider', configured: true })
  state = assistantReducer(state, { type: 'open' })
  return assistantReducer(state, { type: 'request', sessionId: 'session', requestId: 'request', status: 'context' })
}

function event(type: RpaAssistantGenerationEvent['type'], sequence: number, payload: Record<string, unknown> = {}, terminal = false, requestId = 'request'): RpaAssistantGenerationEvent {
  return { schemaVersion: 1, sessionId: 'session', requestId, sequence, type, stage: type, terminal, payload }
}

function admission(): RpaAssistantPatchAdmission {
  return {
    schemaVersion: 1, admissionId: 'admission-opaque-0001', sessionId: 'session', requestId: 'request-2', workflowId: 'workflow', state: 'active',
    createdAt: '2026-08-31T00:00:00Z', expiresAt: '2026-08-31T00:10:00Z', baseDefinitionHash: 'a'.repeat(64), definitionHash: 'b'.repeat(64), executionHash: 'c'.repeat(64), snapshotId: 'snapshot', catalogHash: 'd'.repeat(64), catalogVersion: 1, promptVersion: 'workflow-generation.v1', providerVersion: 'provider/model/responses',
    preview: { nodes: [], edges: [], unresolvedRequirements: [], validation: { schemaVersion: 1, status: 'pass', findings: [], applyEnabled: true, blockingReasons: [] }, risk: { level: 'low', findings: [], actionIds: [] }, idMap: {}, applyEnabled: true, blockingReasons: [] },
  }
}
