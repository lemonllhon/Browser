import { fireEvent, render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { RepairFailureView } from './RepairFailureView'
import type { RpaRepairState } from './useRpaRepair'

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
    rerender(<RepairFailureView state={{ ...state('applied'), recovery: { defaultRecovery: 'full_rerun', resumeSafe: true, resumeReasons: [], checkpointId: 'checkpoint', checkpointDigest: 'digest', stateDigest: 'state' } }} onStart={vi.fn()} onCancel={vi.fn()} onScreenshotChange={vi.fn()} onFullRerun={vi.fn()} onResume={vi.fn()} />)
    expect(screen.getByRole('button', { name: '完整重跑' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '从失败节点继续' })).toBeInTheDocument()
  })
})

function state(phase: RpaRepairState['phase']): RpaRepairState {
  return { phase, runId: 'run', stepId: 'step', nodeId: 'delay', sessionId: 'session', requestId: 'request', admissionId: '', includeScreenshot: false, error: '', recovery: null, preview: { schemaVersion: 1, eligible: true, category: 'timeout', attemptsUsed: 0, attemptsMaximum: 2, exhausted: false, resumeAvailable: true, defaultRecovery: 'full_rerun', snapshotId: 'snapshot', evidence: { errorCode: 'timeout', categories: ['typed-error', 'redacted-page-context'], durationMs: 1000, pageOrigin: 'https://fixture.invalid', contextBytes: 2048, redactionCount: 2, neighborNodeCount: 1 }, scope: { schemaVersion: 1, scopeId: 'scope', digest: 'a'.repeat(64), failureChainId: 'chain', workflowId: 'workflow', baseDefinitionHash: 'b'.repeat(64), executionHash: 'c'.repeat(64), catalogVersion: 1, catalogHash: 'd'.repeat(64), failedRunId: 'run', failedStepId: 'step', failedNodeId: 'delay', category: 'timeout', allowedNodeIds: ['delay'], allowedEdgeIds: [], attachmentBoundaries: [], operationKinds: ['updateNode'], writablePaths: { delay: ['/config/delay'] }, allowedNewNodeTypes: [], allowedNewNodePaths: {}, evidenceDigest: 'e'.repeat(64), issuedAt: '2026-08-31T00:00:00Z', expiresAt: '2026-09-01T00:00:00Z' } } }
}
