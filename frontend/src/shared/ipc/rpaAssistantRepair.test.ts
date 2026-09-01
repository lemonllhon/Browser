import { describe, expect, it } from 'vitest'
import { concatBytes, encodeBoolField, encodeInt32Field, encodeInt64Field, encodeStringField } from './protobuf'
import { admissionFromRepairEvent, decodeRpaAssistantRepairEvent } from './rpaAssistantRepair'

describe('RPA Assistant repair IPC', () => {
  it('decodes ordered repair events and strict repair admissions without raw page data', () => {
    const admission = { schemaVersion: 1, admissionId: 'admission', sessionId: 'session', requestId: 'request', workflowId: 'workflow', state: 'active', createdAt: '2026-08-31T00:00:00Z', expiresAt: '2026-08-31T00:10:00Z', baseDefinitionHash: 'a'.repeat(64), definitionHash: 'b'.repeat(64), executionHash: 'c'.repeat(64), snapshotId: 'snapshot', catalogHash: 'd'.repeat(64), catalogVersion: 1, promptVersion: 'workflow-repair.v2', providerVersion: 'provider/model/responses', repairScopeId: 'scope', repairScopeDigest: 'e'.repeat(64), failureChainId: 'chain', repairEvidenceDigest: 'f'.repeat(64), repairAttempt: 1, preview: { nodes: [], edges: [], unresolvedRequirements: [], validation: { schemaVersion: 1, status: 'pass', findings: [], applyEnabled: true, blockingReasons: [] }, risk: { level: 'low', findings: [], actionIds: [] }, idMap: {}, applyEnabled: true, blockingReasons: [] } }
    const payload = concatBytes([encodeInt32Field(1, 1), encodeStringField(2, 'session'), encodeStringField(3, 'request'), encodeInt64Field(4, 1), encodeStringField(5, 'completed'), encodeStringField(6, 'admission_created'), encodeBoolField(7, true), encodeStringField(8, JSON.stringify({ admission }))])
    const event = decodeRpaAssistantRepairEvent(payload)
    expect(admissionFromRepairEvent(event)).toMatchObject({ repairScopeId: 'scope', repairAttempt: 1 })
    expect(new TextDecoder().decode(payload)).not.toContain('pageContext')
  })
})
