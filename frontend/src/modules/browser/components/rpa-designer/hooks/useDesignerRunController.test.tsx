import { act, renderHook, waitFor } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import {
  cancelRpaDesignerRun,
  getRpaDesignerRunHistory,
  getRpaDesignerStorageSnapshot,
  listRpaDesignerRunHistory,
  onRpaDesignerRunEvent,
  pruneRpaDesignerRunHistory,
  runRpaDesignerWorkflow,
  startRpaDesignerSession,
  type ProtoRpaDesignerRunEvent,
  type ProtoRpaDesignerRunResult,
} from '../../../../../shared/backend/client'
import type { WorkflowDefinition } from '../model/types'
import { useDesignerRunController } from './useDesignerRunController'

vi.mock('../../../../../shared/backend/client', () => ({
  cancelRpaDesignerRun: vi.fn(),
  getRpaDesignerRunHistory: vi.fn(),
  getRpaDesignerStorageSnapshot: vi.fn(),
  listRpaDesignerRunHistory: vi.fn(),
  onRpaDesignerRunEvent: vi.fn(),
  pruneRpaDesignerRunHistory: vi.fn(),
  runRpaDesignerWorkflow: vi.fn(),
  startRpaDesignerSession: vi.fn(),
}))

vi.mock('../../../../../shared/components', () => ({
  toast: {
    success: vi.fn(),
    warning: vi.fn(),
    error: vi.fn(),
    info: vi.fn(),
  },
}))

vi.mock('../../../rpa/useRpaDesignerTrialRun', () => ({
  useRpaDesignerTrialRun: () => ({
    run: (...args: Parameters<typeof runRpaDesignerWorkflow>) => runRpaDesignerWorkflow(...args),
    approval: null,
    confirm: vi.fn(),
    cancel: vi.fn(),
  }),
}))

const definition: WorkflowDefinition = {
  schemaVersion: 1,
  nodes: [{ id: 'node-1', type: 'delay', label: 'Delay', x: 0, y: 0, config: { time: 100 } }],
  edges: [],
  variables: {},
  settings: {},
}

function runResult(overrides: Partial<ProtoRpaDesignerRunResult> = {}): ProtoRpaDesignerRunResult {
  return {
    runId: 'run-1',
    workflowId: 'workflow-1',
    status: 'success',
    runMode: 'workflow',
    startNodeId: '',
    profileId: 'profile-1',
    targetUrl: 'https://example.com',
    startedAt: '2026-08-30T00:00:00.000Z',
    endedAt: '2026-08-30T00:00:01.000Z',
    durationMs: 1000,
    steps: [],
    variables: {},
    ...overrides,
  }
}

function failedStep(nodeId = 'node-failed') {
  return {
    stepId: 'step-1',
    nodeId,
    nodeType: 'event-click',
    nodeLabel: 'Click',
    status: 'failed' as const,
    startedAt: '2026-08-30T00:00:00.000Z',
    endedAt: '2026-08-30T00:00:01.000Z',
    durationMs: 1000,
    error: 'failed',
  }
}

function renderController(actionBusy = '') {
  const setActionBusy = vi.fn()
  const onSelectNode = vi.fn()
  const onOpenLogs = vi.fn()
  const hook = renderHook(() => useDesignerRunController({
    workflowId: 'workflow-1',
    definition,
    stringifyDefinition: JSON.stringify,
    profileId: 'profile-1',
    targetUrl: 'https://example.com',
    actionBusy,
    setActionBusy,
    onSelectNode,
    onOpenLogs,
  }))
  return { ...hook, setActionBusy, onSelectNode, onOpenLogs }
}

let runEventListener: ((event: ProtoRpaDesignerRunEvent) => void) | null = null

describe('useDesignerRunController', () => {
  beforeEach(() => {
    runEventListener = null
    vi.mocked(onRpaDesignerRunEvent).mockReset().mockImplementation(listener => {
      runEventListener = listener
      return () => undefined
    })
    vi.mocked(runRpaDesignerWorkflow).mockReset().mockResolvedValue(runResult())
    vi.mocked(startRpaDesignerSession).mockReset().mockResolvedValue({
      profileId: 'profile-1', profileName: 'Profile 1', debugPort: 9222, targetId: 'target-1',
      targetUrl: 'https://example.com', title: 'Example', connected: true, selectorActive: false, recorderActive: false,
    })
    vi.mocked(cancelRpaDesignerRun).mockReset().mockResolvedValue(true)
    vi.mocked(listRpaDesignerRunHistory).mockReset().mockResolvedValue([])
    vi.mocked(getRpaDesignerRunHistory).mockReset().mockResolvedValue(null)
    vi.mocked(getRpaDesignerStorageSnapshot).mockReset().mockResolvedValue({
      workflowId: 'workflow-1',
      storage: {},
      updatedRunId: '',
      updatedAt: '2026-08-30T00:00:00.000Z',
    })
    vi.mocked(pruneRpaDesignerRunHistory).mockReset().mockResolvedValue(0)
  })

  it('filters foreign events, merges active events, and cancels by active run id', async () => {
    let resolveRun: (value: ProtoRpaDesignerRunResult) => void = () => undefined
    vi.mocked(runRpaDesignerWorkflow).mockReturnValue(new Promise(resolve => {
      resolveRun = resolve
    }))
    const { result, onSelectNode } = renderController()

    act(() => { void result.current.runWorkflow() })
    await waitFor(() => expect(runRpaDesignerWorkflow).toHaveBeenCalled())
    const activeRunId = vi.mocked(runRpaDesignerWorkflow).mock.calls[0][0].runId || ''

    act(() => runEventListener?.({ runId: 'foreign-run', eventType: 'failed', status: 'failed', step: failedStep('foreign-node') }))
    expect(result.current.run?.runId).toBe(activeRunId)
    expect(onSelectNode).not.toHaveBeenCalled()

    act(() => runEventListener?.({ runId: activeRunId, eventType: 'step', status: 'running', step: failedStep() }))
    expect(result.current.run?.steps).toEqual([expect.objectContaining({ nodeId: 'node-failed' })])
    expect(onSelectNode).toHaveBeenCalledWith('node-failed')

    await act(async () => result.current.cancel())
    expect(cancelRpaDesignerRun).toHaveBeenCalledWith(activeRunId)

    await act(async () => resolveRun(runResult({ runId: activeRunId })))
  })

  it('connects the target explicitly and preserves a fresh from-node run', async () => {
    const { result } = renderController()

    await act(async () => { await result.current.connect() })
    expect(startRpaDesignerSession).toHaveBeenCalledWith({ profileId: 'profile-1', targetUrl: 'https://example.com' })
    vi.mocked(startRpaDesignerSession).mockClear()
    const trialResult = runResult({ runId: 'assistant-trial', runMode: 'from-node', startNodeId: 'node-1' })
    vi.mocked(runRpaDesignerWorkflow).mockResolvedValueOnce(trialResult)
    await act(async () => {
      expect(await result.current.runWorkflow('from-node', 'node-1')).toEqual(trialResult)
    })

    expect(runRpaDesignerWorkflow).toHaveBeenCalledWith(expect.objectContaining({
      workflowId: 'workflow-1',
      runMode: 'from-node',
      startNodeId: 'node-1',
      definitionJson: JSON.stringify(definition),
    }))
    expect(startRpaDesignerSession).not.toHaveBeenCalled()
    await waitFor(() => {
      expect(listRpaDesignerRunHistory).toHaveBeenCalledWith('workflow-1', expect.objectContaining({ limit: 30 }))
      expect(getRpaDesignerStorageSnapshot).toHaveBeenCalledWith('workflow-1')
    })
  })

  it('does not start a run while the target connection is in progress', async () => {
    const { result } = renderController('designer-connect')

    await act(async () => result.current.runWorkflow('single-node', 'node-1'))

    expect(runRpaDesignerWorkflow).not.toHaveBeenCalled()
  })

  it('loads filtered history and opens persisted run details', async () => {
    const historyRun = runResult({ runId: 'history-run', steps: [failedStep()] })
    vi.mocked(getRpaDesignerRunHistory).mockResolvedValue(historyRun)
    const { result, onOpenLogs } = renderController()

    await act(async () => result.current.loadHistory('workflow-1', false, { status: 'failed', keyword: 'click' }))
    expect(listRpaDesignerRunHistory).toHaveBeenCalledWith('workflow-1', expect.objectContaining({ status: 'failed', keyword: 'click' }))

    await act(async () => result.current.openHistoryRun('history-run'))
    expect(result.current.run?.runId).toBe('history-run')
    expect(onOpenLogs).toHaveBeenCalled()
    expect(result.current.logFocusRequest).toBe(1)
  })

  it('resumes from the stored pause context', async () => {
    const pauseContext = {
      currentNodeId: 'node-paused',
      variables: { token: 'value' },
      lastOutput: { ok: true },
      lastOk: true,
      stepIndex: 2,
    }
    const { result } = renderController()
    act(() => result.current.setRun(runResult({ status: 'paused', pauseContext, targetUrl: 'https://paused.example' })))

    act(() => result.current.resume())
    await waitFor(() => expect(runRpaDesignerWorkflow).toHaveBeenCalled())

    expect(runRpaDesignerWorkflow).toHaveBeenCalledWith(expect.objectContaining({
      runMode: 'from-node',
      startNodeId: 'node-paused',
      targetUrl: 'https://paused.example',
      resumeContextJson: JSON.stringify(pauseContext),
    }))
    expect(startRpaDesignerSession).not.toHaveBeenCalled()
  })
})
