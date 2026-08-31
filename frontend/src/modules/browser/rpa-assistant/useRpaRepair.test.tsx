import { act, renderHook } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import type { WorkflowDefinition } from '../components/rpa-designer/model/types'
import type { ProtoRpaDesignerRunResult, ProtoRpaDesignerStepLog } from '../../../shared/ipc/rpaDesigner'

const mocks = vi.hoisted(() => ({
  listSessions: vi.fn(),
  preview: vi.fn(),
}))

vi.mock('../../../shared/backend/client', async importOriginal => ({
  ...await importOriginal<typeof import('../../../shared/backend/client')>(),
  listRpaAssistantSessions: mocks.listSessions,
  previewRpaAssistantRepair: mocks.preview,
}))

import { useRpaRepair } from './useRpaRepair'

describe('useRpaRepair', () => {
  it('does not restore or preview an old workflow after route reset', async () => {
    let resolveSessions!: (value: { sessions: [] }) => void
    mocks.listSessions.mockImplementation(() => new Promise(resolve => { resolveSessions = resolve }))
    const definition: WorkflowDefinition = { schemaVersion: 1, nodes: [], edges: [], variables: {}, settings: {} }
    const assistant = { imagePolicy: 'ask', lastCommitResult: null, state: { status: 'idle', admission: null } }
    const hook = renderHook(({ workflowId }) => useRpaRepair({
      workflowId,
      definitionRef: { current: definition },
      profileId: 'profile',
      assistant: assistant as never,
      onFullRerun: vi.fn(),
      onResumeFromNode: vi.fn(),
    }), { initialProps: { workflowId: 'workflow-a' } })
    const run = { runId: 'run-a' } as ProtoRpaDesignerRunResult
    const step = { stepId: 'step-a', nodeId: 'node-a' } as ProtoRpaDesignerStepLog
    let preview!: Promise<void>
    act(() => { preview = hook.result.current.previewFailure(run, step) })
    hook.rerender({ workflowId: 'workflow-b' })
    resolveSessions({ sessions: [] })
    await act(async () => { await preview })

    expect(mocks.preview).not.toHaveBeenCalled()
    expect(hook.result.current.state.phase).toBe('idle')
    expect(hook.result.current.state.sessionId).toBe('')
  })
})
