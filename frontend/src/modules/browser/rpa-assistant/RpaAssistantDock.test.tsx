import { fireEvent, render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { initialAssistantState } from './assistantState'
import { RpaAssistantDock } from './RpaAssistantDock'
import type { RpaAssistantPatchAdmission } from '../../../shared/ipc'
import type { useRpaAssistant } from './useRpaAssistant'

describe('RpaAssistantDock', () => {
  it('renders stable dock controls and unconfigured settings state', () => {
    const assistant = controller({ ...initialAssistantState(), open: true, status: 'unconfigured' })
    const openSettings = vi.fn()
    const { container } = render(<RpaAssistantDock assistant={assistant} selectedNodeCount={0} screenshotMetadata={null} onOpenSettings={openSettings} onTrialRun={vi.fn()} onOpenRun={vi.fn()} />)
    expect(container.querySelector('[data-rpa-assistant-dock="true"]')).toHaveStyle({ width: '400px' })
    expect(container.querySelector('[data-rpa-assistant-dock="true"]')).toHaveClass('max-xl:fixed')
    fireEvent.click(screen.getByRole('button', { name: 'Model settings' }))
    expect(openSettings).toHaveBeenCalled()
  })

  it('accepts a follow-up after applying and allows Modify with no selection', () => {
    const assistant = controller({ ...initialAssistantState(), open: true, configured: true, status: 'applied', prompt: 'Edit the delay node' })
    render(<RpaAssistantDock assistant={assistant} selectedNodeCount={0} screenshotMetadata={null} onOpenSettings={vi.fn()} onTrialRun={vi.fn()} onOpenRun={vi.fn()} />)
	fireEvent.click(screen.getByRole('button', { name: 'Modify' }))
	expect(assistant.setMode).toHaveBeenCalledWith('modify')
    fireEvent.click(screen.getByRole('button', { name: 'Send' }))
    expect(assistant.start).toHaveBeenCalledOnce()
  })

  it('keeps change navigation and manual apply for repair drafts', () => {
    const assistant = controller({ ...initialAssistantState(), open: true, configured: true, mode: 'repair', status: 'patch', admission: admission() })
    render(<RpaAssistantDock assistant={assistant} selectedNodeCount={1} screenshotMetadata={null} onOpenSettings={vi.fn()} onTrialRun={vi.fn()} onOpenRun={vi.fn()} />)
    expect(screen.getByRole('checkbox')).toBeDisabled()
    fireEvent.click(screen.getByTitle('Focus node change'))
    expect(assistant.focusChange).toHaveBeenCalledWith('node-new')
    fireEvent.click(screen.getByRole('button', { name: 'Apply draft' }))
    expect(assistant.apply).toHaveBeenCalled()
  })

  it('shows summaries and pending configuration while a workflow draft is being applied', () => {
    const highRisk = admission()
    highRisk.preview.risk = { level: 'high', findings: [{ actionId: 'submit-order', nodeId: 'node-new', nodeType: 'submit-form', risk: 'high', effect: 'Submits an order', targetSummary: 'Checkout form' }], actionIds: ['submit-order'] }
    highRisk.preview.unresolvedRequirements = ['Configure the payment credential']
    const assistant = controller({ ...initialAssistantState(), open: true, configured: true, status: 'patch', admission: highRisk })

    render(<RpaAssistantDock assistant={assistant} selectedNodeCount={1} screenshotMetadata={null} onOpenSettings={vi.fn()} onTrialRun={vi.fn()} onOpenRun={vi.fn()} />)

    expect(screen.getByText('风险摘要')).toBeInTheDocument()
    expect(screen.getByText(/Submits an order/)).toBeInTheDocument()
    expect(screen.getByText('待用户配置')).toBeInTheDocument()
    expect(screen.getByText('Configure the payment credential')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Apply draft' })).toBeNull()
  })

  it('disables Apply when backend preview blocks admission', () => {
    const blocked = admission()
    blocked.preview.applyEnabled = false
    blocked.preview.blockingReasons = ['Unresolved page element']
    const assistant = controller({ ...initialAssistantState(), open: true, configured: true, status: 'patch', admission: blocked })
    render(<RpaAssistantDock assistant={assistant} selectedNodeCount={0} screenshotMetadata={null} onOpenSettings={vi.fn()} onTrialRun={vi.fn()} onOpenRun={vi.fn()} />)
    expect(screen.getByRole('button', { name: 'Apply draft' })).toBeDisabled()
    expect(screen.getByText('Unresolved page element')).toBeInTheDocument()
  })

  it('shows current snapshot screenshot metadata and enables authorization', () => {
    const metadata = { imageSha256: 'a'.repeat(64), mime: 'image/png' as const, width: 800, height: 600, sizeBytes: 2048 }
    const assistant = controller({
      ...initialAssistantState(), open: true, configured: true, status: 'idle',
      context: { snapshotId: 'snapshot', profileId: 'profile', targetId: 'target', url: 'https://example.test/', title: 'Page', capturedAt: '2026-08-31T00:00:00Z', domSignature: 'dom', elementCount: 1, classification: 'public', redactedCount: 0, truncatedCount: 0, serializedBytes: 100, unresolvedCapabilities: [], screenshot: metadata },
    })
    render(<RpaAssistantDock assistant={assistant} selectedNodeCount={0} screenshotMetadata={metadata} onOpenSettings={vi.fn()} onTrialRun={vi.fn()} onOpenRun={vi.fn()} />)
    expect(screen.getByText('800x600 / 2 KB')).toBeInTheDocument()
    expect(screen.getByRole('checkbox')).toBeEnabled()
  })

  it('routes uploaded and pasted images into the Assistant composer', () => {
    const assistant = controller({ ...initialAssistantState(), open: true, configured: true, status: 'idle', prompt: 'Inspect image' })
    const { container } = render(<RpaAssistantDock assistant={assistant} selectedNodeCount={0} screenshotMetadata={null} onOpenSettings={vi.fn()} onTrialRun={vi.fn()} onOpenRun={vi.fn()} />)
    const image = new File(['image'], 'reference.png', { type: 'image/png' })
    fireEvent.change(container.querySelector('input[type="file"]')!, { target: { files: [image] } })
    expect(assistant.attachments.addFiles).toHaveBeenCalledWith([image], 'upload', 4)
	fireEvent.paste(screen.getByRole('textbox', { name: 'Message' }), { clipboardData: { files: [image] } })
    expect(assistant.attachments.addFiles).toHaveBeenCalledWith([image], 'paste', 4)
  })

  it('disables all image-send controls under never policy', () => {
    const assistant = controller({ ...initialAssistantState(), open: true, configured: true, status: 'idle' }, 'never')
    render(<RpaAssistantDock assistant={assistant} selectedNodeCount={0} screenshotMetadata={null} onOpenSettings={vi.fn()} onTrialRun={vi.fn()} onOpenRun={vi.fn()} />)
    expect(screen.getByText('从不允许：图片发送已关闭')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '上传图片' })).toBeDisabled()
  })

  it('shows complete conversation thumbnails and opens a large image preview', () => {
    const assistant = controller({ ...initialAssistantState(), open: true, configured: true, status: 'idle' })
    assistant.attachments.attachments = [{ attachmentId: 'image-1', sessionId: 'session', sourceKind: 'upload', displayName: 'reference.png', mime: 'image/png', width: 1200, height: 600, sizeBytes: 2048, sha256: 'a'.repeat(64), createdAt: '2026-09-01T00:00:00Z', expiresAt: '2026-10-01T00:00:00Z' }]
    assistant.attachments.messages = [{ messageId: 'message-1', sessionId: 'session', role: 'user', requestKind: 'chat', text: '查看图片', attachmentIds: ['image-1'], ordinal: 1, createdAt: '2026-09-01T00:00:00Z' }]
    assistant.attachments.previewUrls = { 'image-1': 'data:image/png;base64,AA==' }
    render(<RpaAssistantDock assistant={assistant} selectedNodeCount={0} screenshotMetadata={null} onOpenSettings={vi.fn()} onTrialRun={vi.fn()} onOpenRun={vi.fn()} />)
    const thumbnailButton = screen.getByRole('button', { name: '放大查看 reference.png' })
    expect(thumbnailButton.querySelector('img')).toHaveClass('object-contain')
    fireEvent.click(thumbnailButton)
    const previewButton = screen.getByRole('button', { name: '关闭图片预览' })
    expect(previewButton.querySelector('img')).toHaveAttribute('alt', 'reference.png')
  })
})

function controller(state: ReturnType<typeof initialAssistantState>, imagePolicy: 'ask' | 'always' | 'never' = 'ask'): ReturnType<typeof useRpaAssistant> {
  return {
    workflowId: 'workflow',
    state,
    imagePolicy,
    attachments: {
      sessionId: '', attachments: [], messages: [], selectedIds: [], previewUrls: {}, busy: false, error: '',
		ensureSession: vi.fn(() => 'session'), beginSession: vi.fn(), resume: vi.fn(async () => {}), restoreLatest: vi.fn(async () => {}), addFiles: vi.fn(async () => {}),
      toggle: vi.fn(), clearSelection: vi.fn(), addMessage: vi.fn(),
    },
    open: vi.fn(), close: vi.fn(async () => {}), refreshProvider: vi.fn(async () => {}), setMode: vi.fn(), setPrompt: vi.fn(),
    setScreenshotEnabled: vi.fn(async () => {}), start: vi.fn(async () => {}), continueAfterNavigation: vi.fn(async () => true), verifyAfterRun: vi.fn(async () => true), answerClarification: vi.fn(async () => {}),
    cancel: vi.fn(async () => true), apply: vi.fn(async () => true), recover: vi.fn(async () => true), discard: vi.fn(async () => {}),
    acceptRepairAdmission: vi.fn(), lastCommitResult: null, lastGeneratedSegment: null,
    resumeConversation: vi.fn(async () => {}),
    focusedChangeId: '', focusChange: vi.fn(),
  }
}

function admission(): RpaAssistantPatchAdmission {
  return {
    schemaVersion: 1, admissionId: 'admission-opaque-0001', sessionId: 'session', requestId: 'request', workflowId: 'workflow', state: 'active' as const,
    createdAt: '2026-08-31T00:00:00Z', expiresAt: '2026-08-31T00:10:00Z', baseDefinitionHash: 'a'.repeat(64), definitionHash: 'b'.repeat(64), executionHash: 'c'.repeat(64), snapshotId: 'snapshot', catalogHash: 'd'.repeat(64), catalogVersion: 1, promptVersion: 'workflow-generation.v1', providerVersion: 'provider/model/responses',
    preview: {
      nodes: [{ id: 'node-new', kind: 'added' as const, after: { id: 'node-new', type: 'delay', label: 'Wait', x: 40, y: 0 } }],
      edges: [], unresolvedRequirements: [], validation: { schemaVersion: 1, status: 'pass', findings: [], applyEnabled: true, blockingReasons: [] },
      risk: { level: 'low' as const, findings: [], actionIds: [] }, idMap: { new: 'node-new' }, applyEnabled: true, blockingReasons: [],
    },
  }
}
