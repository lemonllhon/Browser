import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import { AssistantSessionList, type AssistantSessionAPI } from './AssistantSessionList'

describe('AssistantSessionList', () => {
  it('renders usage linkage, missing-run state, retention, and confirmed clear result', async () => {
    const user = userEvent.setup()
    vi.spyOn(window, 'confirm').mockReturnValue(true)
    const api = sessionApi()
    const resume = vi.fn(async () => {})
    render(<AssistantSessionList api={api} currentWorkflowId="workflow" onResumeSession={resume} onOpenSettings={vi.fn()} onOpenRun={vi.fn()} />)
    expect(await screen.findByText('30 天')).toBeInTheDocument()
    await user.click(screen.getByText('Repair search'))
    expect(await screen.findByText('运行记录不可用')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: '继续此会话' }))
    expect(resume).toHaveBeenCalledWith('assistant-session-history')
    await user.click(screen.getByRole('button', { name: '返回会话列表' }))
    await user.click(screen.getByRole('button', { name: '清除助手历史' }))
    expect(await screen.findByText(/已清除 1 个会话/)).toBeInTheDocument()
  })
  it('keeps repair sessions read-only in the normal Assistant', async () => {
    const user = userEvent.setup()
    const api = sessionApi('repair-session-history')
    const resume = vi.fn(async () => {})
    render(<AssistantSessionList api={api} currentWorkflowId="workflow" onResumeSession={resume} onOpenSettings={vi.fn()} onOpenRun={vi.fn()} />)

    await user.click(await screen.findByText('Repair search'))

    expect(screen.getByText('修复会话仅供查看')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '继续此会话' })).not.toBeInTheDocument()
    expect(resume).not.toHaveBeenCalled()
  })
})

function sessionApi(sessionId = 'assistant-session-history'): AssistantSessionAPI {
  const session = { sessionId, workflowId: 'workflow', runId: 'run-pruned', runAvailable: false, status: 'run_unavailable', redactedUserText: 'Repair search', redactedAssistantText: '', decision: 'committed', provider: 'provider', model: 'model', protocol: 'responses', definitionHash: 'a'.repeat(64), eventCount: 1, sizeBytes: 100, createdAt: '2026-08-31T00:00:00Z', updatedAt: '2026-08-31T00:00:00Z', expiresAt: '2026-09-30T00:00:00Z', events: [{ requestId: 'request', globalSequence: 1, eventType: 'repair_attempt', stage: 'committed', provider: 'provider', model: 'model', protocol: 'responses', createdAt: '2026-08-31T00:00:00Z' }] }
  return { list: vi.fn(async () => ({ sessions: [session] })), load: vi.fn(async () => session), clear: vi.fn(async () => ({ deletedSessions: 1, deletedEvents: 1, physicalErasureComplete: true, code: 'cleared' })), settings: vi.fn(async () => ({ revision: 1, serviceUrl: '', protocol: 'automatic' as const, model: '', endpoints: { modelsUrl: '', responsesUrl: '', chatCompletionsUrl: '', messagesUrl: '' }, screenshotPolicy: 'ask' as const, conversationRetentionEnabled: true, conversationRetentionDays: 30, capability: null, keyState: 'unconfigured' as const, keyMask: '', keyCleanupPending: false })) }
}
