import { act, renderHook, waitFor } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import type { WorkflowDefinition } from '../components/rpa-designer/model/types'
import type { RpaAssistantCommitResult, RpaAssistantGenerationEvent, RpaAssistantPageContextSummary, RpaAssistantPatchAdmission } from '../../../shared/backend/client'
import { useRpaAssistant, type RpaAssistantTransport } from './useRpaAssistant'
import type { RpaAssistantAttachmentAPI } from './useRpaAssistantAttachments'

describe('useRpaAssistant', () => {
	it('sends a normal multimodal chat turn without requesting a workflow patch', async () => {
		const appendMessage = vi.fn(async (input: Parameters<NonNullable<RpaAssistantAttachmentAPI['appendMessage']>>[0]) => ({
			...input, messageId: `${input.role}-message`, ordinal: input.role === 'user' ? 1 : 2, createdAt: '2026-08-31T00:00:00Z',
		}))
		const harness = renderAssistant({}, { appendMessage }, '')
		await waitFor(() => expect(harness.result.current.state.configured).toBe(true))
		act(() => {
			harness.result.current.open()
			harness.result.current.setPrompt('Explain this workflow')
		})
		await act(async () => { await harness.result.current.start() })
		expect(harness.transport.start).toHaveBeenCalledWith(expect.objectContaining({ mode: 'chat' }))
		const request = vi.mocked(harness.transport.start).mock.calls[0][0]
		expect(request.contextPolicy).toMatchObject({ includePage: false, includeSelectedGraph: true })
		expect(request.selectedNodeIds).toEqual(['trigger'])
		expect(harness.transport.captureContext).not.toHaveBeenCalled()
		harness.transport.emit({ type: 'completed', stage: 'chat_response', terminal: true, payload: { result: 'chat_response', text: 'This workflow starts here.' } })
		await waitFor(() => expect(harness.result.current.state.status).toBe('idle'))
		await waitFor(() => expect(appendMessage).toHaveBeenCalledWith(expect.objectContaining({ role: 'assistant', requestKind: 'chat', text: 'This workflow starts here.' })))
	})

	it('sends chat from an empty canvas without validating the selected browser page', async () => {
		const captureContext = vi.fn(async () => { throw new Error('page URL is invalid') })
		const emptyDefinition: WorkflowDefinition = { schemaVersion: 1, nodes: [], edges: [], variables: {}, settings: {} }
		const harness = renderAssistant({ captureContext }, {}, 'profile', emptyDefinition)
		await waitFor(() => expect(harness.result.current.state.configured).toBe(true))
		act(() => {
			harness.result.current.open()
			harness.result.current.setPrompt('How should I start?')
		})
		await act(async () => { await harness.result.current.start() })
		expect(captureContext).not.toHaveBeenCalled()
		expect(harness.transport.start).toHaveBeenCalledWith(expect.objectContaining({
			mode: 'chat', baseDefinition: emptyDefinition, contextPolicy: expect.objectContaining({ includePage: false, includeScreenshot: false }),
		}))
		expect(harness.result.current.state.error).toBeNull()
	})

	it('lets Create navigate from about:blank when initial page capture is unavailable', async () => {
		const captureContext = vi.fn(async () => { throw new Error('page URL is invalid') })
		const harness = renderAssistant({ captureContext })
		await waitFor(() => expect(harness.result.current.state.configured).toBe(true))
		act(() => harness.result.current.setMode('create'))
		await waitFor(() => expect(harness.result.current.state.mode).toBe('create'))
		act(() => {
			harness.result.current.open()
			harness.result.current.setPrompt('Open Baidu and search for Beijing weather')
		})
		await act(async () => { await harness.result.current.start() })
		expect(captureContext).toHaveBeenCalled()
		expect(harness.transport.start).toHaveBeenCalledWith(expect.objectContaining({
			mode: 'create', selectedNodeIds: ['trigger'], contextPolicy: expect.objectContaining({ includePage: false, includeSelectedGraph: true }),
		}))
		expect(harness.result.current.state.error).toBeNull()
	})

  it.each(['create', 'modify'] as const)('starts %s with no browser connected', async mode => {
    const harness = renderAssistant({}, {}, '')
    act(() => harness.result.current.setMode(mode))
    await harness.start()
    expect(harness.transport.start).toHaveBeenCalledWith(expect.objectContaining({
      mode, profileId: '', contextPolicy: { includePage: false, includeScreenshot: false, includeSelectedGraph: true },
    }))
    expect(harness.transport.captureContext).not.toHaveBeenCalled()
  })

  it('keeps repair changes in preview for manual review', async () => {
    const harness = renderAssistant()
    const repair = admission('')
    act(() => harness.result.current.acceptRepairAdmission('repair-session', 'repair-request', repair))
    expect(harness.result.current.state.status).toBe('patch')
    expect(harness.transport.commit).not.toHaveBeenCalled()
  })

  it('shows clarification submission failures instead of leaving interpretation pending', async () => {
    const harness = renderAssistant({ clarify: vi.fn(async () => { throw new Error('clarification unavailable') }) })
    await harness.start()
    harness.transport.emit({ type: 'clarification', stage: 'clarification_required', payload: { round: 1, questions: [{ questionId: 'q', prompt: 'Choose', answerKind: 'single_choice', options: ['a'], blockingReason: 'required' }] } })
    await waitFor(() => expect(harness.result.current.state.status).toBe('clarification'))

    await act(async () => { await harness.result.current.answerClarification([{ questionId: 'q', values: ['a'] }]) })

    expect(harness.result.current.state.status).toBe('failure')
    expect(harness.result.current.state.error?.message).toBe('clarification unavailable')
  })

  it('retains the generated segment and its task when a browser is selected after offline authoring', async () => {
    const harness = renderAssistant({}, {}, '')
    await harness.start()
    harness.transport.emitAdmission()
    harness.transport.emit({ type: 'completed', stage: 'patch_ready', terminal: true, payload: { result: 'patch_ready' } })
    await waitFor(() => expect(harness.result.current.state.status).toBe('applied'))
    harness.rerender({ workflowId: 'workflow', selectedProfileId: 'live-profile' })
    expect(harness.result.current.state.open).toBe(true)
    expect(harness.result.current.lastGeneratedSegment?.nodeIds).toContain('node-fixed')
    await act(async () => { await harness.result.current.verifyAfterRun(['node-fixed']) })
    expect(harness.transport.start).toHaveBeenLastCalledWith(expect.objectContaining({
      profileId: 'live-profile', prompt: expect.stringContaining('Move start'), selectedNodeIds: ['node-fixed'],
      contextPolicy: expect.objectContaining({ includePage: true }),
    }))
  })

  it('rejects repair conversations from normal Assistant recovery', async () => {
    const harness = renderAssistant()
    await waitFor(() => expect(harness.result.current.state.configured).toBe(true))

    await expect(harness.result.current.resumeConversation('repair-session-old')).rejects.toThrow('Repair conversations')
    expect(harness.result.current.attachments.sessionId).toBe('')
  })

  it('writes a completed chat authoring request to the canvas once with an undo snapshot', async () => {
    const harness = renderAssistant()
    await harness.start()
    harness.transport.emitAdmission()
    await waitFor(() => expect(harness.result.current.state.status).toBe('patch'))
    expect(harness.transport.commit).not.toHaveBeenCalled()
    harness.transport.emit({ type: 'completed', stage: 'patch_ready', terminal: true, payload: { result: 'patch_ready' } })
    await waitFor(() => expect(harness.result.current.state.status).toBe('applied'))
    harness.transport.emit({ type: 'completed', stage: 'patch_ready', terminal: true, payload: { result: 'patch_ready' } })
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
    harness.transport.emit({ type: 'completed', stage: 'patch_ready', terminal: true, payload: { result: 'patch_ready' } })
    await waitFor(() => expect(typeof resolveCommit).toBe('function'))
    harness.definitionRef.current = { ...harness.definition, nodes: [{ ...harness.definition.nodes[0], x: 99 }] }
    resolveCommit(harness.transport.commitResult())
    await waitFor(() => expect(harness.result.current.state.status).toBe('stale'))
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

  it('settles cancellation when the backend request already ended', async () => {
    const harness = renderAssistant({ cancel: vi.fn(async () => false) })
    await harness.start()
    harness.transport.emit({ type: 'generation', stage: 'requesting_patch' })
    await waitFor(() => expect(harness.result.current.state.status).toBe('generation'))
    await act(async () => { await harness.result.current.cancel() })
    harness.transport.emitAdmission()
    harness.transport.emit({ type: 'completed', stage: 'patch_ready', terminal: true, payload: { result: 'patch_ready' } })
    expect(harness.result.current.state.status).toBe('cancelled')
    expect(harness.transport.commit).not.toHaveBeenCalled()
  })

  it('accepts restarted event sequences for a follow-up in the same conversation', async () => {
    const harness = renderAssistant()
    await harness.start()
    harness.transport.emit({ type: 'failed', stage: 'failed', terminal: true, sequence: 8, payload: { code: 'model_structure_invalid', message: 'invalid patch' } })
    await waitFor(() => expect(harness.result.current.state.status).toBe('failure'))
    act(() => harness.result.current.setPrompt('Continue'))
    await act(async () => { await harness.result.current.start() })
    harness.transport.emit({ type: 'generation', stage: 'requesting_patch', sequence: 1 })
    await waitFor(() => expect(harness.result.current.state.status).toBe('generation'))
  })

  it('captures a fresh page snapshot for every workflow generation request', async () => {
    let capture = 0
    const captureContext = vi.fn(async (profileId: string): Promise<RpaAssistantPageContextSummary> => ({
      snapshotId: `snapshot-${++capture}`, profileId, targetId: 'target', url: 'https://example.test/', title: 'Page',
      capturedAt: '2026-08-31T00:00:00Z', domSignature: `dom-${capture}`, elementCount: 3, classification: 'public',
      redactedCount: 0, truncatedCount: 0, serializedBytes: 512, unresolvedCapabilities: [], screenshot: null,
    }))
    const harness = renderAssistant({ captureContext })
    await waitFor(() => expect(harness.result.current.state.configured).toBe(true))
    act(() => harness.result.current.setMode('create'))
    await waitFor(() => expect(harness.result.current.state.mode).toBe('create'))
    act(() => { harness.result.current.open(); harness.result.current.setPrompt('Create nodes') })
    await act(async () => { await harness.result.current.start() })
    expect(vi.mocked(harness.transport.start).mock.calls[0][0]).toMatchObject({ snapshotId: 'snapshot-2', contextPolicy: { includeSelectedGraph: true } })
    harness.transport.emit({ type: 'failed', stage: 'failed', terminal: true, payload: { code: 'model_structure_invalid' } })
    await waitFor(() => expect(harness.result.current.state.status).toBe('failure'))
    act(() => harness.result.current.setPrompt('Try again'))
    await act(async () => { await harness.result.current.start() })
    expect(vi.mocked(harness.transport.start).mock.calls[1][0].snapshotId).toBe('snapshot-3')
  })

  it('issues one request-scoped image authorization at Generate time and revokes it', async () => {
    const harness = renderAssistant()
    expect(harness.result.current.state.screenshotEnabled).toBe(false)
    act(() => harness.result.current.open())
    await waitFor(() => expect(harness.result.current.state.context?.screenshot).not.toBeNull())
    await act(async () => { await harness.result.current.setScreenshotEnabled(true) })
    expect(harness.transport.issueImages).not.toHaveBeenCalled()
    act(() => harness.result.current.setPrompt('Use this screenshot'))
    await act(async () => { await harness.result.current.start() })
    expect(harness.transport.issueImages).toHaveBeenCalledWith(expect.objectContaining({ includeScreenshot: true, snapshotId: 'snapshot' }))
    expect(harness.result.current.state.screenshotAuthorizationId).toBe('screenshot-grant')
    await act(async () => { await harness.result.current.setScreenshotEnabled(false) })
    expect(harness.transport.revokeImages).toHaveBeenCalledWith('screenshot-grant', expect.any(String), expect.any(String))
    expect(harness.result.current.state.screenshotEnabled).toBe(false)
  })

  it('restores a retained image reference and auto-authorizes the current screenshot under always policy', async () => {
    const appendMessage = vi.fn(async (input: Parameters<NonNullable<RpaAssistantAttachmentAPI['appendMessage']>>[0]) => ({
      ...input, messageId: 'message', ordinal: 1, createdAt: '2026-08-31T00:00:00Z',
    }))
    const harness = renderAssistant({ imagePolicy: vi.fn(async () => 'always') }, {
      list: vi.fn(async sessionId => [{ attachmentId: 'attachment-1', sessionId, sourceKind: 'upload' as const, displayName: 'reference.png', mime: 'image/png' as const, width: 20, height: 20, sizeBytes: 100, sha256: 'b'.repeat(64), createdAt: '2026-08-31T00:00:00Z', expiresAt: '2026-09-30T00:00:00Z' }]),
      listMessages: vi.fn(async () => []),
      appendMessage,
    })
    await waitFor(() => expect(harness.result.current.state.configured).toBe(true))
    act(() => harness.result.current.open())
		await act(async () => { await harness.result.current.resumeConversation('assistant-session-retained') })
    act(() => {
      harness.result.current.attachments.toggle('attachment-1')
      harness.result.current.setPrompt('Use the retained image')
    })
    await act(async () => { await harness.result.current.start() })
		expect(harness.transport.issueImages).toHaveBeenCalledWith(expect.objectContaining({ sessionId: 'assistant-session-retained', includeScreenshot: true, attachmentIds: ['attachment-1'] }))
    expect(appendMessage).toHaveBeenCalledWith(expect.objectContaining({ attachmentIds: ['attachment-1'], text: 'Use the retained image' }))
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

  it('does not submit a second request while generation is active', async () => {
    const harness = renderAssistant()
    await harness.start()
    await act(async () => { await harness.result.current.start() })
    expect(harness.transport.start).toHaveBeenCalledTimes(1)
  })

  it('retains committed recovery identity across route close and delayed response', async () => {
    let resolveCommit!: (result: RpaAssistantCommitResult<WorkflowDefinition>) => void
    const harness = renderAssistant({ commit: vi.fn(() => new Promise(resolve => { resolveCommit = resolve })) })
    await harness.start()
    harness.transport.emitAdmission()
    harness.transport.emit({ type: 'completed', stage: 'patch_ready', terminal: true, payload: { result: 'patch_ready' } })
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
	  harness.result.current.setMode('create')
    })
    let start!: Promise<void>
    act(() => { start = harness.result.current.start() })
    await waitFor(() => expect(typeof resolveContext).toBe('function'))
    harness.rerender({ workflowId: 'workflow-2' })
    resolveContext({ snapshotId: 'snapshot', profileId: 'profile', targetId: 'target', url: 'https://example.test/', title: 'Page', capturedAt: '2026-08-31T00:00:00Z', domSignature: 'dom', elementCount: 1, classification: 'public', redactedCount: 0, truncatedCount: 0, serializedBytes: 100, unresolvedCapabilities: [], screenshot: null })
    await act(async () => { await start })
    expect(harness.transport.start).not.toHaveBeenCalled()
    expect(harness.result.current.state.status).toBe('idle')
  })

	it('suppresses stale generation after user-message persistence crosses a workflow change', async () => {
		let resolveAppend!: (value: Awaited<ReturnType<NonNullable<RpaAssistantAttachmentAPI['appendMessage']>>>) => void
		let appendInput!: Parameters<NonNullable<RpaAssistantAttachmentAPI['appendMessage']>>[0]
		const appendMessage = vi.fn((input: Parameters<NonNullable<RpaAssistantAttachmentAPI['appendMessage']>>[0]) => {
			appendInput = input
			return new Promise<Awaited<ReturnType<NonNullable<RpaAssistantAttachmentAPI['appendMessage']>>>>(resolve => { resolveAppend = resolve })
		})
		const harness = renderAssistant({}, { appendMessage })
		await waitFor(() => expect(harness.result.current.state.configured).toBe(true))
		act(() => {
			harness.result.current.open()
			harness.result.current.setPrompt('Move start')
			harness.result.current.setMode('create')
		})
		let start!: Promise<void>
		act(() => { start = harness.result.current.start() })
		await waitFor(() => expect(typeof resolveAppend).toBe('function'))
		harness.rerender({ workflowId: 'workflow-2' })
		resolveAppend({ ...appendInput, messageId: 'old-user-message', ordinal: 1, createdAt: '2026-08-31T00:00:00Z' })
		await act(async () => { await start })
		expect(harness.transport.start).not.toHaveBeenCalled()
		expect(harness.result.current.attachments.messages).toEqual([])
	})

  it.each(['ask', 'always'] as const)('continues without an optional screenshot when capture is unavailable under %s policy', async policy => {
    const harness = renderAssistant({
      captureContext: vi.fn(async () => { throw Object.assign(new Error('page offline'), { code: 'collector_unavailable' }) }),
      imagePolicy: vi.fn(async () => policy),
    })
    act(() => harness.result.current.setMode('create'))
    await harness.start()
    expect(harness.transport.start).toHaveBeenCalledWith(expect.objectContaining({
      snapshotId: undefined, contextPolicy: expect.objectContaining({ includePage: false, includeScreenshot: false }),
    }))
    expect(harness.transport.issueImages).not.toHaveBeenCalled()
  })

  it('shows the capture error when a screenshot is explicitly requested', async () => {
    const harness = renderAssistant({
      captureContext: vi.fn(async () => { throw Object.assign(new Error('semantic page context could not be collected'), { code: 'collector_unavailable' }) }),
    })
    await waitFor(() => expect(harness.result.current.state.configured).toBe(true))
    act(() => {
      harness.result.current.open()
      harness.result.current.setPrompt('Collect the page')
	  harness.result.current.setMode('create')
    })

    await act(async () => { await harness.result.current.setScreenshotEnabled(true) })
    await act(async () => { await harness.result.current.start() })

    expect(harness.result.current.state.status).toBe('failure')
    expect(harness.result.current.state.error).toMatchObject({ code: 'collector_unavailable' })
    expect(harness.result.current.state.error?.message).toContain('连接页面')
    expect(harness.transport.start).not.toHaveBeenCalled()
  })

  it('shows provider changes detected before submission', async () => {
    const providerConfigured = vi.fn()
      .mockResolvedValueOnce(true)
      .mockResolvedValue(false)
    const harness = renderAssistant({ providerConfigured })
    await waitFor(() => expect(harness.result.current.state.configured).toBe(true))
    act(() => {
      harness.result.current.open()
      harness.result.current.setPrompt('Collect the page')
    })

    await act(async () => { await harness.result.current.start() })

    expect(harness.result.current.state.status).toBe('failure')
    expect(harness.result.current.state.error?.message).toContain('Configure and test an AI model')
    expect(harness.transport.start).not.toHaveBeenCalled()
  })

  it('starts generation cancellation before screenshot revocation', async () => {
    const order: string[] = []
    const harness = renderAssistant({
      cancel: vi.fn(async () => { order.push('cancel'); return true }),
      revokeImages: vi.fn(async () => { order.push('revoke'); return true }),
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

function renderAssistant(overrides: Partial<RpaAssistantTransport> = {}, attachmentAPI: RpaAssistantAttachmentAPI = {}, profileId = 'profile', definitionOverride?: WorkflowDefinition) {
  const definition: WorkflowDefinition = definitionOverride || { schemaVersion: 1, nodes: [{ id: 'trigger', type: 'trigger', label: 'Start', x: 0, y: 0, config: {} }], edges: [], variables: {}, settings: {} }
  const definitionRef = { current: definition }
  const transport = createTransport(overrides)
  const updateDefinition = vi.fn()
  const acquireMutationLock = vi.fn(() => 'lock-token')
  const releaseMutationLock = vi.fn()
  const initialProps: { workflowId: string; selectedProfileId?: string } = { workflowId: 'workflow' }
  const hook = renderHook(({ workflowId, selectedProfileId }) => useRpaAssistant({
    workflowId,
    definitionRef,
	profileId: selectedProfileId ?? profileId,
    selectedNodeIds: ['trigger'],
    updateDefinition,
    acquireMutationLock,
    releaseMutationLock,
    transport,
    attachmentAPI,
  }), { initialProps })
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
    imagePolicy: vi.fn(async () => 'ask'),
    captureContext: vi.fn(async profileId => ({ snapshotId: 'snapshot', profileId, targetId: 'target', url: 'https://example.test/', title: 'Page', capturedAt: '2026-08-31T00:00:00Z', domSignature: 'dom', elementCount: 3, classification: 'public', redactedCount: 1, truncatedCount: 0, serializedBytes: 512, unresolvedCapabilities: [], screenshot: { imageSha256: 'a'.repeat(64), mime: 'image/png' as const, width: 800, height: 600, sizeBytes: 1024 } })),
    start: vi.fn(async value => { input = value }),
    clarify: vi.fn(async () => {}),
    cancel: vi.fn(async () => true),
    subscribe: vi.fn((_sessionId, callback) => { listener = callback; return () => { listener = null } }),
    commit: vi.fn(async () => transport.commitResult()),
    recover: vi.fn(async () => transport.commitResult()),
    revokeAdmission: vi.fn(async () => true),
    closeSession: vi.fn(async () => {}),
    issueImages: vi.fn(async input => ({ authorizationId: 'screenshot-grant', sessionId: input.sessionId, requestId: input.requestId, snapshotId: input.snapshotId, images: [{ sourceKind: 'page_screenshot', referenceId: input.snapshotId || '', imageSha256: 'a'.repeat(64), mime: 'image/png' as const, width: 800, height: 600, sizeBytes: 1024 }], expiresAt: '2026-08-31T00:10:00Z' })),
    revokeImages: vi.fn(async () => true),
    emit: event => act(() => listener?.({ schemaVersion: 1, sessionId: input?.sessionId || '', requestId: input?.requestId || '', sequence: ++sequence, terminal: false, payload: {}, ...event })),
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
