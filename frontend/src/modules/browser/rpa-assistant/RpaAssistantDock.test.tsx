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

  it('supports mode, keyboard focus, patch navigation, and backend apply eligibility', () => {
    const assistant = controller({ ...initialAssistantState(), open: true, configured: true, status: 'patch', prompt: 'Collect', admission: admission() })
    render(<RpaAssistantDock assistant={assistant} selectedNodeCount={1} screenshotMetadata={null} onOpenSettings={vi.fn()} onTrialRun={vi.fn()} onOpenRun={vi.fn()} />)
    expect(screen.getByRole('button', { name: 'Repair' })).toBeDisabled()
    expect(screen.getByRole('checkbox')).toBeDisabled()
    fireEvent.click(screen.getByTitle('Focus node change'))
    expect(assistant.focusChange).toHaveBeenCalledWith('node-new')
    fireEvent.click(screen.getByRole('button', { name: 'Apply draft' }))
    expect(assistant.apply).toHaveBeenCalled()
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
})

function controller(state: ReturnType<typeof initialAssistantState>): ReturnType<typeof useRpaAssistant> {
  return {
    state,
    open: vi.fn(), close: vi.fn(async () => {}), refreshProvider: vi.fn(async () => {}), setMode: vi.fn(), setPrompt: vi.fn(),
    setScreenshotEnabled: vi.fn(async () => {}), start: vi.fn(async () => {}), answerClarification: vi.fn(async () => {}),
    cancel: vi.fn(async () => true), apply: vi.fn(async () => true), recover: vi.fn(async () => true), discard: vi.fn(async () => {}),
    acceptRepairAdmission: vi.fn(), lastCommitResult: null,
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
