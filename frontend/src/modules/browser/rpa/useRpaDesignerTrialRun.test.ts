import { act, renderHook, waitFor } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import {
  issueRpaDesignerTrialPermit,
  preflightRpaDesignerRun,
  revokeRpaDesignerTrialPermit,
  runRpaDesignerWorkflow,
  RpaDesignerTrialError,
  type ProtoRpaDesignerRunInput,
  type ProtoRpaDesignerRunResult,
  type RpaDesignerRunPreflight,
} from '../../../shared/backend/client'
import { useRpaDesignerTrialRun } from './useRpaDesignerTrialRun'

vi.mock('../../../shared/backend/client', () => ({
  issueRpaDesignerTrialPermit: vi.fn(),
  preflightRpaDesignerRun: vi.fn(),
  revokeRpaDesignerTrialPermit: vi.fn(),
  runRpaDesignerWorkflow: vi.fn(),
  RpaDesignerTrialError: class RpaDesignerTrialError extends Error {
    code: string
    retriable: boolean
    constructor(code: string, message: string, retriable = false) {
      super(message)
      this.code = code
      this.retriable = retriable
    }
  },
}))

describe('useRpaDesignerTrialRun', () => {
  beforeEach(() => {
    vi.mocked(preflightRpaDesignerRun).mockReset().mockResolvedValue(preflight('low'))
    vi.mocked(issueRpaDesignerTrialPermit).mockReset().mockResolvedValue(permit())
    vi.mocked(revokeRpaDesignerTrialPermit).mockReset().mockResolvedValue(true)
    vi.mocked(runRpaDesignerWorkflow).mockReset().mockResolvedValue(runResult())
  })

  it.each(['low', 'medium'] as const)('submits %s risk with exact immutable snapshot', async riskLevel => {
    vi.mocked(preflightRpaDesignerRun).mockResolvedValue(preflight(riskLevel))
    const { result } = renderHook(() => useRpaDesignerTrialRun({ contextKey: 'context' }))
    const input = runInput()
    await act(async () => { await result.current.run(input) })
    input.definitionJson = '{"changed":true}'

    expect(preflightRpaDesignerRun).toHaveBeenCalledWith(expect.objectContaining({ definitionJson: '{}' }))
    expect(runRpaDesignerWorkflow).toHaveBeenCalledWith(expect.objectContaining({ definitionJson: '{}' }))
    expect(vi.mocked(runRpaDesignerWorkflow).mock.calls[0][0]).not.toHaveProperty('trialPermitId')
    expect(issueRpaDesignerTrialPermit).not.toHaveBeenCalled()
  })

  it.each(['low', 'medium'] as const)('single-flights concurrent %s runs', async riskLevel => {
    vi.mocked(preflightRpaDesignerRun).mockResolvedValue(preflight(riskLevel))
    const { result } = renderHook(() => useRpaDesignerTrialRun({ contextKey: 'context' }))
    const calls = [result.current.run(runInput()), result.current.run(runInput()), result.current.run(runInput())]

    expect(calls[0]).toBe(calls[1])
    expect(calls[1]).toBe(calls[2])
    await expect(Promise.all(calls)).resolves.toHaveLength(3)
    expect(preflightRpaDesignerRun).toHaveBeenCalledTimes(1)
    expect(runRpaDesignerWorkflow).toHaveBeenCalledTimes(1)
  })

  it('single-flights concurrent high-risk runs without overwriting approval', async () => {
    vi.mocked(preflightRpaDesignerRun).mockResolvedValue(preflight('high'))
    const { result } = renderHook(() => useRpaDesignerTrialRun({ contextKey: 'context' }))
    let calls: Array<Promise<ProtoRpaDesignerRunResult | null>> = []
    act(() => { calls = [result.current.run(runInput()), result.current.run(runInput()), result.current.run(runInput())] })
    await waitFor(() => expect(result.current.approval).not.toBeNull())

    expect(calls[0]).toBe(calls[1])
    expect(calls[1]).toBe(calls[2])
    await act(async () => { await result.current.confirm() })
    await expect(Promise.all(calls)).resolves.toHaveLength(3)
    expect(preflightRpaDesignerRun).toHaveBeenCalledTimes(1)
    expect(issueRpaDesignerTrialPermit).toHaveBeenCalledTimes(1)
    expect(runRpaDesignerWorkflow).toHaveBeenCalledTimes(1)
  })

  it('issues once and submits once on duplicate high-risk confirmation', async () => {
    vi.mocked(preflightRpaDesignerRun).mockResolvedValue(preflight('high'))
    const { result } = renderHook(() => useRpaDesignerTrialRun({ contextKey: 'context' }))
    let runPromise: Promise<ProtoRpaDesignerRunResult | null> = Promise.resolve(null)
    act(() => { runPromise = result.current.run(runInput()) })
    await waitFor(() => expect(result.current.approval).not.toBeNull())

    await act(async () => { await Promise.all([result.current.confirm(), result.current.confirm()]) })
    await expect(runPromise).resolves.toMatchObject({ status: 'success' })
    expect(issueRpaDesignerTrialPermit).toHaveBeenCalledTimes(1)
    expect(runRpaDesignerWorkflow).toHaveBeenCalledTimes(1)
    expect(runRpaDesignerWorkflow).toHaveBeenCalledWith(expect.objectContaining({ trialPermitId: 'permit-1' }))
  })

  it('cancels a pending issue and revokes the permit when it arrives', async () => {
    vi.mocked(preflightRpaDesignerRun).mockResolvedValue(preflight('high'))
    let resolveIssue: (value: ReturnType<typeof permit>) => void = () => undefined
    vi.mocked(issueRpaDesignerTrialPermit).mockReturnValue(new Promise<ReturnType<typeof permit>>(resolve => { resolveIssue = resolve }))
    const { result } = renderHook(() => useRpaDesignerTrialRun({ contextKey: 'context' }))
    let runPromise: Promise<ProtoRpaDesignerRunResult | null> = Promise.resolve(null)
    act(() => { runPromise = result.current.run(runInput()) })
    await waitFor(() => expect(result.current.approval).not.toBeNull())
    act(() => { void result.current.confirm() })
    await waitFor(() => expect(issueRpaDesignerTrialPermit).toHaveBeenCalledTimes(1))
    await act(async () => { await result.current.cancel(); resolveIssue(permit()) })
    await expect(runPromise).resolves.toBeNull()
    await waitFor(() => expect(revokeRpaDesignerTrialPermit).toHaveBeenCalledWith('permit-1'))
    expect(runRpaDesignerWorkflow).not.toHaveBeenCalled()
  })

  it('keeps typed issue failure visible and invalidates stale context', async () => {
    vi.mocked(preflightRpaDesignerRun).mockResolvedValue(preflight('high'))
    vi.mocked(issueRpaDesignerTrialPermit).mockRejectedValue(new RpaDesignerTrialError('trial_permit_expired', 'Approval expired', true))
    const { result, rerender } = renderHook(({ contextKey }) => useRpaDesignerTrialRun({ contextKey }), { initialProps: { contextKey: 'context-a' } })
    let runPromise: Promise<ProtoRpaDesignerRunResult | null> = Promise.resolve(null)
    act(() => { runPromise = result.current.run(runInput()) })
    await waitFor(() => expect(result.current.approval).not.toBeNull())
    await act(async () => { await result.current.confirm() })
    expect(result.current.approval?.error).toMatchObject({ code: 'trial_permit_expired', message: 'Approval expired' })

    rerender({ contextKey: 'context-b' })
    await expect(runPromise).resolves.toBeNull()
    await waitFor(() => expect(result.current.approval).toBeNull())
  })

  it('fails prohibited preflight without issuing or running', async () => {
    vi.mocked(preflightRpaDesignerRun).mockResolvedValue(preflight('prohibited'))
    const { result } = renderHook(() => useRpaDesignerTrialRun({ contextKey: 'context' }))
    let caught: unknown
    await act(async () => {
      try {
        await result.current.run(runInput())
      } catch (error) {
        caught = error
      }
    })
    expect(caught).toMatchObject({ code: 'policy_prohibited' })
    expect(issueRpaDesignerTrialPermit).not.toHaveBeenCalled()
    expect(runRpaDesignerWorkflow).not.toHaveBeenCalled()
  })

  it('best-effort revokes an issued permit when execution rejects', async () => {
    vi.mocked(preflightRpaDesignerRun).mockResolvedValue(preflight('high'))
    vi.mocked(runRpaDesignerWorkflow).mockRejectedValue(new Error('execute failed'))
    const { result } = renderHook(() => useRpaDesignerTrialRun({ contextKey: 'context' }))
    const runPromise = result.current.run(runInput())
    const rejection = expect(runPromise).rejects.toMatchObject({ code: 'trial_request_failed' })
    await waitFor(() => expect(result.current.approval).not.toBeNull())

    await act(async () => { await result.current.confirm() })
    await rejection
    expect(revokeRpaDesignerTrialPermit).toHaveBeenCalledWith('permit-1')
  })
})

function runInput(): ProtoRpaDesignerRunInput {
  return { profileId: 'profile', workflowId: 'workflow', targetUrl: 'https://example.com', definitionJson: '{}', runMode: 'workflow', runId: 'run' }
}

function runResult(): ProtoRpaDesignerRunResult {
  return { runId: 'run', workflowId: 'workflow', status: 'success', runMode: 'workflow', startNodeId: '', profileId: 'profile', targetUrl: 'https://example.com', startedAt: '', endedAt: '', durationMs: 0, steps: [] }
}

function permit() {
  return { permitId: 'permit-1', preflightId: 'preflight-1', workflowId: 'workflow', executionHash: 'execution', runStartHash: 'run-start', issuedAt: '2026-08-31T00:00:00Z', expiresAt: '2026-08-31T00:05:00Z' }
}

function preflight(riskLevel: RpaDesignerRunPreflight['riskLevel']): RpaDesignerRunPreflight {
  return {
    preflightId: 'preflight-1', workflowId: 'workflow', executionHash: 'execution', runStartHash: 'run-start', riskLevel,
    findings: riskLevel === 'low' ? [] : [{ actionId: 'action', risk: riskLevel, effect: 'purchase', ownerId: 'workflow', callPath: 'root', nodeId: 'node', nodeType: 'event-click', actionOrdinal: 0, targetSummary: 'purchase / button' }],
    actionIds: riskLevel === 'low' ? [] : ['action'],
    reachable: { ownerId: 'workflow', callPath: 'root', startNodeId: 'node', nodeIds: ['node'], executionMode: 'workflow' },
    profileId: 'profile', targetId: 'target', targetOrigin: 'https://example.com', mode: 'workflow', startNodeId: '', bindingDigest: 'binding', dependencySnapshotDigest: 'dependencies', expiresAt: '2026-08-31T00:05:00Z',
  }
}
