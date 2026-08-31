import { act, renderHook, waitFor } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import type { WorkflowDefinition } from '../components/rpa-designer/model/types'
import type { RpaAssistantCommitResult, RpaAssistantGenerationEvent, RpaAssistantPatchAdmission } from '../../../shared/backend/client'
import { useRpaAssistant, type RpaAssistantTransport } from './useRpaAssistant'

describe('useRpaAssistant', () => {
  it('applies one matching commit through one locked history update with fixed IDs', async () => {
    const harness = renderAssistant()
    await harness.start()
    harness.transport.emitAdmission()
    await waitFor(() => expect(harness.result.current.state.status).toBe('patch'))
    await act(async () => { await harness.result.current.apply() })
    expect(harness.acquireMutationLock).toHaveBeenCalledTimes(1)
    expect(harness.releaseMutationLock).toHaveBeenCalledWith('lock-token')
    expect(harness.updateDefinition).toHaveBeenCalledTimes(1)
    const [, options] = harness.updateDefinition.mock.calls[0]
    expect(options).toMatchObject({ forceHistory: true, mutationBypassToken: 'lock-token', historySnapshot: harness.definition })
    expect(harness.result.current.state.status).toBe('applied')
    expect(harness.transport.commit).toHaveBeenCalledTimes(1)
  })

  it('retains committed recovery and refuses overwrite after response CAS mismatch', async () => {
    let resolveCommit!: (result: RpaAssistantCommitResult<WorkflowDefinition>) => void
    const harness = renderAssistant({ commit: vi.fn(() => new Promise(resolve => { resolveCommit = resolve })) })
    await harness.start()
    harness.transport.emitAdmission()
    await waitFor(() => expect(harness.result.current.state.status).toBe('patch'))
    let applying!: Promise<boolean>
    act(() => { applying = harness.result.current.apply() })
    await waitFor(() => expect(typeof resolveCommit).toBe('function'))
    harness.definitionRef.current = { ...harness.definition, nodes: [{ ...harness.definition.nodes[0], x: 99 }] }
    resolveCommit(harness.transport.commitResult())
    await act(async () => { await applying })
    expect(harness.updateDefinition).not.toHaveBeenCalled()
    expect(harness.result.current.state.status).toBe('stale')
    expect(harness.releaseMutationLock).toHaveBeenCalledWith('lock-token')
  })

  it('changes local cancellation state before backend completion and ignores late apply state', async () => {
    const harness = renderAssistant()
    await harness.start()
    harness.transport.emit({ type: 'generation', stage: 'requesting_patch' })
    await waitFor(() => expect(harness.result.current.state.status).toBe('generation'))
    const started = performance.now()
    act(() => { void harness.result.current.cancel() })
    expect(harness.result.current.state.status).toBe('cancelling')
    expect(performance.now() - started).toBeLessThan(250)
    harness.transport.emit({ type: 'cancelled', stage: 'cancelled', terminal: true })
    harness.transport.emitAdmission()
    await waitFor(() => expect(harness.result.current.state.status).toBe('cancelled'))
    expect(harness.result.current.state.admission).toBeNull()
  })

  it('keeps screenshot authorization default-off, one request scoped, and revokes it', async () => {
    const harness = renderAssistant()
    expect(harness.result.current.state.screenshotEnabled).toBe(false)
    act(() => harness.result.current.open())
    await waitFor(() => expect(harness.result.current.state.context?.screenshot).not.toBeNull())
    await act(async () => { await harness.result.current.setScreenshotEnabled(true) })
    expect(harness.transport.issueScreenshot).toHaveBeenCalledTimes(1)
    expect(harness.result.current.state.screenshotAuthorizationId).toBe('screenshot-grant')
    await act(async () => { await harness.result.current.setScreenshotEnabled(false) })
    expect(harness.transport.revokeScreenshot).toHaveBeenCalledWith('screenshot-grant', '')
    expect(harness.result.current.state.screenshotEnabled).toBe(false)
  })

  it('closes session and admission on workflow route switch', async () => {
    const harness = renderAssistant()
    await harness.start()
    harness.transport.emitAdmission()
    await waitFor(() => expect(harness.result.current.state.admission).not.toBeNull())
    harness.rerender({ workflowId: 'workflow-2' })
    await waitFor(() => expect(harness.transport.closeSession).toHaveBeenCalled())
    expect(harness.transport.revokeAdmission).toHaveBeenCalledWith('admission-opaque-0001', 'session_closed')
  })

  it('closes previous backend session when replacing subscription', async () => {
    const harness = renderAssistant()
    await harness.start()
    const firstSessionId = harness.result.current.state.sessionId
    await act(async () => { await harness.result.current.start() })
    expect(harness.transport.closeSession).toHaveBeenCalledWith(firstSessionId)
  })

  it('retains committed recovery identity across route close and delayed response', async () => {
    let resolveCommit!: (result: RpaAssistantCommitResult<WorkflowDefinition>) => void
    const harness = renderAssistant({ commit: vi.fn(() => new Promise(resolve => { resolveCommit = resolve })) })
    await harness.start()
    harness.transport.emitAdmission()
    await waitFor(() => expect(harness.result.current.state.status).toBe('patch'))
    act(() => { void harness.result.current.apply() })
    await waitFor(() => expect(harness.result.current.state.status).toBe('applying'))
    harness.rerender({ workflowId: 'workflow-2' })
    await waitFor(() => expect(harness.result.current.state.open).toBe(false))
    expect(harness.transport.revokeAdmission).not.toHaveBeenCalledWith('admission-opaque-0001', 'session_closed')
    resolveCommit(harness.transport.commitResult())
    await waitFor(() => expect(harness.transport.closeSession).toHaveBeenCalled())
    expect(harness.result.current.state.commitRecovery?.admissionId).toBe('admission-opaque-0001')
    harness.rerender({ workflowId: 'workflow' })
    act(() => harness.result.current.open())
    await waitFor(() => expect(harness.result.current.state.status).toBe('stale'))
    expect(harness.result.current.state.admission?.admissionId).toBe('admission-opaque-0001')
  })

  it('suppresses stale generation send after workflow changes during context capture', async () => {
    let resolveContext!: (value: Awaited<ReturnType<RpaAssistantTransport['captureContext']>>) => void
    const captureContext = vi.fn(() => new Promise<Awaited<ReturnType<RpaAssistantTransport['captureContext']>>>(resolve => { resolveContext = resolve }))
    const harness = renderAssistant({ captureContext })
    await waitFor(() => expect(harness.result.current.state.configured).toBe(true))
    act(() => {
      harness.result.current.open()
      harness.result.current.setPrompt('Move start')
    })
    let start!: Promise<void>
    act(() => { start = harness.result.current.start() })
    await waitFor(() => expect(typeof resolveContext).toBe('function'))
    harness.rerender({ workflowId: 'workflow-2' })
    resolveContext({ snapshotId: 'snapshot', profileId: 'profile', targetId: 'target', url: 'https://example.test/', title: 'Page', capturedAt: '2026-08-31T00:00:00Z', domSignature: 'dom', elementCount: 1, classification: 'public', redactedCount: 0, truncatedCount: 0, serializedBytes: 100, unresolvedCapabilities: [], screenshot: null })
    await act(async () => { await expect(start).rejects.toThrow(/scope changed/) })
    expect(harness.transport.start).not.toHaveBeenCalled()
  })

  it('starts generation cancellation before screenshot revocation', async () => {
    const order: string[] = []
    const harness = renderAssistant({
      cancel: vi.fn(async () => { order.push('cancel'); return true }),
      revokeScreenshot: vi.fn(async () => { order.push('revoke'); return true }),
    })
    act(() => harness.result.current.open())
    await waitFor(() => expect(harness.result.current.state.context?.screenshot).not.toBeNull())
    await act(async () => { await harness.result.current.setScreenshotEnabled(true) })
    act(() => harness.result.current.setPrompt('Move start'))
    await act(async () => { await harness.result.current.start() })
    await act(async () => { await harness.result.current.cancel() })
    expect(order.slice(-2)).toEqual(['cancel', 'revoke'])
  })
})

function renderAssistant(overrides: Partial<RpaAssistantTransport> = {}) {
  const definition: WorkflowDefinition = { schemaVersion: 1, nodes: [{ id: 'trigger', type: 'trigger', label: 'Start', x: 0, y: 0, config: {} }], edges: [], variables: {}, settings: {} }
  const definitionRef = { current: definition }
  const transport = createTransport(overrides)
  const updateDefinition = vi.fn()
  const acquireMutationLock = vi.fn(() => 'lock-token')
  const releaseMutationLock = vi.fn()
  const hook = renderHook(({ workflowId }) => useRpaAssistant({
    workflowId,
    definitionRef,
    profileId: 'profile',
    selectedNodeIds: ['trigger'],
    updateDefinition,
    acquireMutationLock,
    releaseMutationLock,
    transport,
  }), { initialProps: { workflowId: 'workflow' } })
  const start = async () => {
    await waitFor(() => expect(hook.result.current.state.configured).toBe(true))
    act(() => {
      hook.result.current.open()
      hook.result.current.setPrompt('Move start')
    })
    await act(async () => { await hook.result.current.start() })
  }
  return { ...hook, start, transport, updateDefinition, acquireMutationLock, releaseMutationLock, definition, definitionRef }
}

function createTransport(overrides: Partial<RpaAssistantTransport>) {
  let listener: ((event: RpaAssistantGenerationEvent) => void) | null = null
  let input: Parameters<RpaAssistantTransport['start']>[0] | null = null
  let sequence = 0
  const transport: RpaAssistantTransport & {
    emit: (event: Partial<RpaAssistantGenerationEvent> & Pick<RpaAssistantGenerationEvent, 'type' | 'stage'>) => void
    emitAdmission: () => void
    commitResult: () => RpaAssistantCommitResult<WorkflowDefinition>
  } = {
    providerConfigured: vi.fn(async () => true),
    captureContext: vi.fn(async profileId => ({ snapshotId: 'snapshot', profileId, targetId: 'target', url: 'https://example.test/', title: 'Page', capturedAt: '2026-08-31T00:00:00Z', domSignature: 'dom', elementCount: 3, classification: 'public', redactedCount: 1, truncatedCount: 0, serializedBytes: 512, unresolvedCapabilities: [], screenshot: { imageSha256: 'a'.repeat(64), mime: 'image/png' as const, width: 800, height: 600, sizeBytes: 1024 } })),
    start: vi.fn(async value => { input = value }),
    clarify: vi.fn(async () => {}),
    cancel: vi.fn(async () => true),
    subscribe: vi.fn((_sessionId, callback) => { listener = callback; return () => { listener = null } }),
    commit: vi.fn(async () => transport.commitResult()),
    recover: vi.fn(async () => transport.commitResult()),
    revokeAdmission: vi.fn(async () => true),
    closeSession: vi.fn(async () => {}),
    issueScreenshot: vi.fn(async (requestId, snapshotId) => ({ authorizationId: 'screenshot-grant', requestId, snapshotId, imageSha256: 'a'.repeat(64), mime: 'image/png' as const, width: 800, height: 600, sizeBytes: 1024, expiresAt: '2026-08-31T00:10:00Z' })),
    revokeScreenshot: vi.fn(async () => true),
    emit: event => listener?.({ schemaVersion: 1, sessionId: input?.sessionId || '', requestId: input?.requestId || '', sequence: ++sequence, terminal: false, payload: {}, ...event }),
    emitAdmission: () => transport.emit({ type: 'admission', stage: 'ready', payload: { admission: admission(input?.baseDefinitionHash || '') } }),
    commitResult: () => ({ schemaVersion: 1, admissionId: 'admission-opaque-0001', workflowId: 'workflow', definition: { ...definitionForResult(), nodes: [...definitionForResult().nodes, { id: 'node-fixed', type: 'delay', label: 'Wait', x: 40, y: 0, config: {} }] }, definitionHash: 'b'.repeat(64), executionHash: 'c'.repeat(64), idMap: { new: 'node-fixed' }, validation: admission('').preview.validation, risk: admission('').preview.risk, committedAt: '2026-08-31T00:01:00Z' }),
    ...overrides,
  }
  return transport
}

function definitionForResult(): WorkflowDefinition {
  return { schemaVersion: 1, nodes: [{ id: 'trigger', type: 'trigger', label: 'Start', x: 0, y: 0, config: {} }], edges: [], variables: {}, settings: {} }
}

function admission(baseDefinitionHash: string): RpaAssistantPatchAdmission {
  return {
    schemaVersion: 1, admissionId: 'admission-opaque-0001', sessionId: 'session', requestId: 'request', workflowId: 'workflow', state: 'active', createdAt: '2026-08-31T00:00:00Z', expiresAt: '2026-08-31T00:10:00Z', baseDefinitionHash: baseDefinitionHash || 'a'.repeat(64), definitionHash: 'b'.repeat(64), executionHash: 'c'.repeat(64), snapshotId: 'snapshot', catalogHash: 'd'.repeat(64), catalogVersion: 1, promptVersion: 'workflow-generation.v1', providerVersion: 'provider/model/responses',
    preview: { nodes: [{ id: 'node-fixed', kind: 'added', after: { id: 'node-fixed', type: 'delay', label: 'Wait', x: 40, y: 0 } }], edges: [], unresolvedRequirements: [], validation: { schemaVersion: 1, status: 'pass', findings: [], applyEnabled: true, blockingReasons: [] }, risk: { level: 'low', findings: [], actionIds: [] }, idMap: { new: 'node-fixed' }, applyEnabled: true, blockingReasons: [] },
  }
}
