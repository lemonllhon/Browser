import { describe, expect, it } from 'vitest'

import { encodeStringField } from './protobuf'
import {
  RpaDesignerTrialError,
  decodeRpaDesignerRunPreflightResponse,
  decodeRpaDesignerTrialPermitIssueResponse,
  encodeRpaDesignerRunPreflightRequest,
  encodeRpaDesignerTrialPermitIssueRequest,
  encodeRpaDesignerTrialPermitRevokeRequest,
} from './rpaDesignerTrial'

describe('RPA Designer trial IPC', () => {
  it('keeps run field 9 additive and internal origins absent', () => {
    const payload = encodeRpaDesignerRunPreflightRequest({
      profileId: 'profile', workflowId: 'workflow', targetUrl: 'https://example.com',
      definitionJson: '{}', runMode: 'workflow', runId: 'run', trialPermitId: 'permit',
      repairCheckpointId: 'checkpoint', repairCheckpointDigest: 'digest', repairStateDigest: 'state',
    })
    expect(new TextDecoder().decode(payload)).toContain('permit')
    expect(new TextDecoder().decode(payload)).not.toContain('designer-plan')
    expect(new TextDecoder().decode(payload)).not.toContain('rpa-task')
  })

  it('encodes issue and revoke IDs', () => {
    expect(new TextDecoder().decode(encodeRpaDesignerTrialPermitIssueRequest('preflight-1'))).toContain('preflight-1')
    expect(new TextDecoder().decode(encodeRpaDesignerTrialPermitRevokeRequest('permit-1'))).toContain('permit-1')
  })

  it('decodes sanitized risk and permit responses', () => {
    const preflight = decodeRpaDesignerRunPreflightResponse(encodeStringField(1, JSON.stringify({
      preflightId: 'preflight', workflowId: 'workflow', executionHash: 'execution', runStartHash: 'run-start',
      riskLevel: 'high', actionIds: ['action'], findings: [{
        actionId: 'action', risk: 'high', effect: 'purchase', ownerId: 'workflow', callPath: 'root',
        nodeId: 'node', nodeType: 'event-click', actionOrdinal: 0, targetSummary: 'purchase / button',
      }],
      reachable: { ownerId: 'workflow', callPath: 'root', startNodeId: 'node', nodeIds: ['node'], executionMode: 'workflow' },
      profileId: 'profile', targetId: 'target', targetOrigin: 'https://example.com', mode: 'workflow',
      startNodeId: '', bindingDigest: 'binding', dependencySnapshotDigest: 'dependencies', expiresAt: '2026-08-31T00:05:00Z',
    })))
    expect(preflight.findings[0]).toEqual(expect.objectContaining({ effect: 'purchase', targetSummary: 'purchase / button' }))
    expect(JSON.stringify(preflight)).not.toContain('selector')
    expect(JSON.stringify(preflight)).not.toContain('definition')

    const permit = decodeRpaDesignerTrialPermitIssueResponse(encodeStringField(1, JSON.stringify({
      permitId: 'permit', preflightId: 'preflight', workflowId: 'workflow', executionHash: 'execution',
      runStartHash: 'run-start', issuedAt: '2026-08-31T00:00:00Z', expiresAt: '2026-08-31T00:05:00Z',
    })))
    expect(permit.permitId).toBe('permit')
  })

  it('rejects missing or malformed typed payloads', () => {
    expect(() => decodeRpaDesignerRunPreflightResponse(new Uint8Array())).toThrowError(RpaDesignerTrialError)
    expect(() => decodeRpaDesignerTrialPermitIssueResponse(encodeStringField(1, '{'))).toThrowError(RpaDesignerTrialError)
  })

  it('marks bounded authorization capacity as retriable', () => {
    expect(new RpaDesignerTrialError('authorization_capacity', 'busy').retriable).toBe(true)
  })
})
