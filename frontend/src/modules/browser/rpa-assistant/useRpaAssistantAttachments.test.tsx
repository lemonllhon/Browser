import { act, renderHook } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { useRpaAssistantAttachments, type RpaAssistantAttachmentAPI } from './useRpaAssistantAttachments'

describe('useRpaAssistantAttachments', () => {
  it('does not restore a stale session after the workflow changes', async () => {
    let resolveList!: (value: []) => void
    const api: RpaAssistantAttachmentAPI = {
      list: vi.fn(() => new Promise(resolve => { resolveList = resolve })),
      listMessages: vi.fn(async () => []),
    }
    const hook = renderHook(({ workflowId }) => useRpaAssistantAttachments({ workflowId, api, createSessionId: () => 'new-session' }), { initialProps: { workflowId: 'workflow-a' } })
    let restore!: Promise<void>
    act(() => { restore = hook.result.current.resume('old-session') })
    hook.rerender({ workflowId: 'workflow-b' })
    resolveList([])
    await act(async () => { await restore })

    expect(api.list).toHaveBeenCalledWith('old-session', 'workflow-a')
    expect(hook.result.current.sessionId).toBe('')
    expect(hook.result.current.busy).toBe(false)
  })

  it('does not let a stale latest-session lookup start a resume', async () => {
    let resolveRestore!: (value: string) => void
    const api: RpaAssistantAttachmentAPI = {
      restoreSessionId: vi.fn(() => new Promise(resolve => { resolveRestore = resolve })),
      list: vi.fn(async () => []),
      listMessages: vi.fn(async () => []),
    }
    const hook = renderHook(({ workflowId }) => useRpaAssistantAttachments({ workflowId, api, createSessionId: () => 'new-session' }), { initialProps: { workflowId: 'workflow-a' } })
    let restore!: Promise<void>
    act(() => { restore = hook.result.current.restoreLatest() })
    hook.rerender({ workflowId: 'workflow-b' })
    resolveRestore('workflow-a-session')
    await act(async () => { await restore })

    expect(api.list).not.toHaveBeenCalled()
    expect(hook.result.current.sessionId).toBe('')
  })

	it('ignores a message returned for a session cleared by workflow change', () => {
		const hook = renderHook(({ workflowId }) => useRpaAssistantAttachments({ workflowId, api: {}, createSessionId: () => 'new-session' }), { initialProps: { workflowId: 'workflow-a' } })
		act(() => hook.result.current.beginSession('workflow-a-session'))
		hook.rerender({ workflowId: 'workflow-b' })
		act(() => hook.result.current.addMessage({
			messageId: 'old-message', sessionId: 'workflow-a-session', ordinal: 1, role: 'user', requestKind: 'chat', text: 'old', attachmentIds: [], createdAt: '2026-08-31T00:00:00Z',
		}))
		expect(hook.result.current.messages).toEqual([])
	})
})
