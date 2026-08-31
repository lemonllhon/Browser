import { fireEvent, render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'

import { RpaDesignerTrialError, type RpaDesignerRunPreflight } from '../../../shared/backend/client'
import { RpaDesignerRiskApprovalModal } from './RpaDesignerRiskApprovalModal'
import type { RpaDesignerTrialApproval } from './useRpaDesignerTrialRun'

describe('RpaDesignerRiskApprovalModal', () => {
  it('renders backend findings and confirms once while pending', () => {
    const onConfirm = vi.fn()
    const { rerender } = render(<RpaDesignerRiskApprovalModal approval={approval()} onConfirm={onConfirm} onClose={vi.fn()} />)
    expect(screen.getByText('购买或支付确认')).toBeInTheDocument()
    expect(screen.getByText('purchase / button / https://example.com')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: '确认并试运行' }))
    expect(onConfirm).toHaveBeenCalledTimes(1)

    rerender(<RpaDesignerRiskApprovalModal approval={approval({ pending: true })} onConfirm={onConfirm} onClose={vi.fn()} />)
    expect(screen.getByRole('button', { name: '确认并试运行' })).toBeDisabled()
  })

  it('keeps typed issue errors visible without closing', () => {
    render(<RpaDesignerRiskApprovalModal approval={approval({ error: new RpaDesignerTrialError('trial_permit_expired', 'Approval expired', true) })} onConfirm={vi.fn()} onClose={vi.fn()} />)
    expect(screen.getByRole('alert')).toHaveTextContent('Approval expired')
  })
})

function approval(overrides: Partial<RpaDesignerTrialApproval> = {}): RpaDesignerTrialApproval {
  return {
    preflight: preflight(),
    request: { profileId: 'profile', workflowId: 'workflow', targetUrl: 'https://example.com', definitionJson: '{}', runMode: 'workflow', runId: 'run' },
    pending: false,
    error: null,
    ...overrides,
  }
}

function preflight(): RpaDesignerRunPreflight {
  return {
    preflightId: 'preflight', workflowId: 'workflow', executionHash: 'execution', runStartHash: 'run-start', riskLevel: 'high',
    findings: [{ actionId: 'action', risk: 'high', effect: 'purchase', ownerId: 'workflow', callPath: 'root', nodeId: 'node', nodeType: 'event-click', actionOrdinal: 0, targetSummary: 'purchase / button / https://example.com' }],
    actionIds: ['action'], reachable: { ownerId: 'workflow', callPath: 'root', startNodeId: 'node', nodeIds: ['node'], executionMode: 'workflow' },
    profileId: 'profile', targetId: 'target', targetOrigin: 'https://example.com', mode: 'workflow', startNodeId: '', bindingDigest: 'binding', dependencySnapshotDigest: 'dependencies', expiresAt: '2026-08-31T00:05:00Z',
  }
}
