import { fireEvent, render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { RepairFailureView } from './RepairFailureView'
import type { RpaRepairState } from './useRpaRepair'
import type { RpaAssistantAttachmentsController } from './useRpaAssistantAttachments'

describe('RepairFailureView', () => {
  it('renders immutable backend scope, evidence, attempts, and separate generation command', () => {
    const start = vi.fn()
    render(<RepairFailureView state={state('ready')} onStart={start} onCancel={vi.fn()} onScreenshotChange={vi.fn()} onFullRerun={vi.fn()} onResume={vi.fn()} />)
    expect(screen.getByText('0/2')).toBeInTheDocument()
    expect(screen.getByText(/范围只读/)).toBeInTheDocument()
    expect(screen.getByText(/\/config\/delay/)).toBeInTheDocument()
    expect(screen.queryByRole('textbox')).not.toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: '生成修复' }))
    expect(start).toHaveBeenCalled()
  })

  it('shows charged cancellation, exhaustion, and explicit post-commit recovery choices', () => {
    const { rerender } = render(<RepairFailureView state={state('cancelled')} onStart={vi.fn()} onCancel={vi.fn()} onScreenshotChange={vi.fn()} onFullRerun={vi.fn()} onResume={vi.fn()} />)
    expect(screen.getByText(/本次机会已消耗/)).toBeInTheDocument()
    rerender(<RepairFailureView state={{ ...state('ready'), preview: { ...state('ready').preview!, attemptsUsed: 2, exhausted: true } }} onStart={vi.fn()} onCancel={vi.fn()} onScreenshotChange={vi.fn()} onFullRerun={vi.fn()} onResume={vi.fn()} />)
    expect(screen.getByText(/次数已用尽/)).toBeInTheDocument()
    const fullRerun = vi.fn()
    const resume = vi.fn()
    rerender(<RepairFailureView state={{ ...state('applied'), recovery: { defaultRecovery: 'full_rerun', resumeSafe: true, resumeReasons: [], checkpointId: 'checkpoint', checkpointDigest: 'digest', stateDigest: 'state' } }} onStart={vi.fn()} onCancel={vi.fn()} onScreenshotChange={vi.fn()} onFullRerun={fullRerun} onResume={resume} />)
    expect(screen.getByText(/修复已应用但尚未运行/)).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: '完整重跑' }))
    fireEvent.click(screen.getByRole('button', { name: '从安全 checkpoint 继续' }))
    expect(fullRerun).toHaveBeenCalledTimes(1)
    expect(resume).toHaveBeenCalledTimes(1)
  })

  it('shows always policy as checked automatic authorization', () => {
    const images = attachmentController()
    const { container } = render(<RepairFailureView state={state('ready')} imagePolicy="always" attachments={images} onStart={vi.fn()} onCancel={vi.fn()} onScreenshotChange={vi.fn()} onFullRerun={vi.fn()} onResume={vi.fn()} />)
    expect(screen.getByText('截图将自动授权')).toBeInTheDocument()
    expect(screen.getByRole('switch', { name: '本次修复允许截图' })).toBeChecked()
    expect(screen.getByRole('switch', { name: '本次修复允许截图' })).toBeDisabled()
    const image = new File(['image'], 'repair.png', { type: 'image/png' })
    fireEvent.change(container.querySelector('input[type="file"]')!, { target: { files: [image] } })
    expect(images.addFiles).toHaveBeenCalledWith([image], 'upload', 3)
    fireEvent.paste(container.querySelector('[data-rpa-assistant-attachments="true"]')!, { clipboardData: { files: [image] } })
    expect(images.addFiles).toHaveBeenCalledWith([image], 'paste', 3)
  })
})

function attachmentController(): RpaAssistantAttachmentsController {
  return {
    sessionId: 'session', attachments: [], messages: [], selectedIds: [], previewUrls: {}, busy: false, error: '',
	ensureSession: vi.fn(() => 'session'), beginSession: vi.fn(), resume: vi.fn(async () => {}), restoreLatest: vi.fn(async () => {}), addFiles: vi.fn(async () => {}),
    toggle: vi.fn(), clearSelection: vi.fn(), addMessage: vi.fn(),
  }
}

function state(phase: RpaRepairState['phase']): RpaRepairState {
  return { phase, runId: 'run', stepId: 'step', nodeId: 'delay', sessionId: 'session', requestId: 'request', admissionId: '', includeScreenshot: false, error: '', recovery: null, preview: { schemaVersion: 1, eligible: true, category: 'timeout', attemptsUsed: 0, attemptsMaximum: 2, exhausted: false, resumeAvailable: true, defaultRecovery: 'full_rerun', snapshotId: 'snapshot', evidence: { errorCode: 'timeout', categories: ['typed-error', 'redacted-page-context'], durationMs: 1000, pageOrigin: 'https://fixture.invalid', contextBytes: 2048, redactionCount: 2, neighborNodeCount: 1 }, scope: { schemaVersion: 1, scopeId: 'scope', digest: 'a'.repeat(64), failureChainId: 'chain', workflowId: 'workflow', baseDefinitionHash: 'b'.repeat(64), executionHash: 'c'.repeat(64), catalogVersion: 1, catalogHash: 'd'.repeat(64), failedRunId: 'run', failedStepId: 'step', failedNodeId: 'delay', category: 'timeout', allowedNodeIds: ['delay'], allowedEdgeIds: [], attachmentBoundaries: [], operationKinds: ['updateNode'], writablePaths: { delay: ['/config/delay'] }, allowedNewNodeTypes: [], allowedNewNodePaths: {}, evidenceDigest: 'e'.repeat(64), issuedAt: '2026-08-31T00:00:00Z', expiresAt: '2026-09-01T00:00:00Z' } } }
}
