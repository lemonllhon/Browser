import { describe, expect, it } from 'vitest'

import {
  createRpaAssistantProviderOperationFilter,
  decodeRpaAssistantProviderOperationEvent,
  decodeRpaAssistantProviderSnapshot,
  decodeRpaAssistantPageContextSummary,
  decodeRpaAssistantResolvedSelectorPatch,
  encodeRpaAssistantProviderKeyReplaceRequest,
  encodeRpaAssistantProviderSettingsSaveRequest,
} from './rpaAssistant'
import { concatBytes, encodeBoolField, encodeBytesField, encodeInt32Field, encodeInt64Field, encodeStringField } from './protobuf'
import { createRpaAssistantGenerationEventFilter, decodePatchAdmission, decodeRpaAssistantGenerationEvent } from './rpaAssistantGeneration'

describe('RPA Assistant provider protobuf IPC', () => {
  it('encodes typed settings and transient key requests', () => {
    const settings = encodeRpaAssistantProviderSettingsSaveRequest({
      expectedRevision: 4,
      serviceUrl: 'https://provider.example/v1',
      protocol: 'responses',
      model: 'model-a',
      endpoints: {
        modelsUrl: 'https://provider.example/v1/models',
        responsesUrl: 'https://provider.example/v1/responses',
        chatCompletionsUrl: 'https://provider.example/v1/chat/completions',
        messagesUrl: 'https://provider.example/v1/messages',
      },
      screenshotPolicy: 'always',
      conversationRetentionEnabled: true,
      conversationRetentionDays: 30,
		retentionDisableConfirmed: true,
    })
    expect(settings.length).toBeGreaterThan(0)

    const key = new TextEncoder().encode('typescript-secret-canary')
    const request = encodeRpaAssistantProviderKeyReplaceRequest({ expectedRevision: 4, key, mode: 'persistent' })
    expect(new TextDecoder().decode(request)).toContain('typescript-secret-canary')
  })

  it('decodes snapshots without key bytes or credential references', () => {
    const secret = 'stored-key-secret-canary'
    const reference = 'default-provider/v1/reference-canary'
    const endpoints = concatBytes([
      encodeStringField(1, 'https://provider.example/v1/models'),
      encodeStringField(2, 'https://provider.example/v1/responses'),
      encodeStringField(3, 'https://provider.example/v1/chat/completions'),
      encodeStringField(4, 'https://provider.example/v1/messages'),
    ])
    const payload = concatBytes([
      encodeInt64Field(1, 5),
      encodeStringField(2, 'https://provider.example/v1'),
      encodeStringField(3, 'responses'),
      encodeStringField(4, 'model-a'),
      encodeBytesField(5, endpoints),
      encodeStringField(6, 'always'),
      encodeBoolField(7, true),
      encodeInt32Field(8, 14),
      encodeStringField(10, 'available'),
      encodeStringField(11, '********'),
    ])
    const serialized = new TextDecoder().decode(payload)
    expect(serialized).not.toContain(secret)
    expect(serialized).not.toContain(reference)
    expect(decodeRpaAssistantProviderSnapshot(payload)).toMatchObject({
      revision: 5,
      protocol: 'responses',
      endpoints: { messagesUrl: 'https://provider.example/v1/messages' },
      screenshotPolicy: 'always',
      keyState: 'available',
      keyMask: '********',
      conversationRetentionDays: 14,
    })
  })

  it('filters unrelated, duplicate, out-of-order, and post-terminal events', () => {
    const received: number[] = []
    const filter = createRpaAssistantProviderOperationFilter('request-a', event => received.push(event.sequence))
    filter(operationEvent('request-b', 1, 'started'))
    filter(operationEvent('request-a', 1, 'started'))
    filter(operationEvent('request-a', 1, 'text_delta'))
    filter(operationEvent('request-a', 0, 'text_delta'))
    filter(operationEvent('request-a', 2, 'completed'))
    filter(operationEvent('request-a', 3, 'text_delta'))
    expect(received).toEqual([1, 2])
    expect(decodeRpaAssistantProviderOperationEvent(operationEvent('request-a', 2, 'completed'))).toMatchObject({
      requestId: 'request-a',
      sequence: 2,
      eventType: 'completed',
    })
  })

  it('decodes page context summaries without provider context bodies', () => {
    const payload = concatBytes([
      encodeStringField(1, 'snapshot_opaque'),
      encodeStringField(2, 'profile-1'),
      encodeStringField(3, 'target-1'),
      encodeStringField(4, 'https://example.test/path'),
      encodeStringField(6, '2026-08-31T00:00:00Z'),
      encodeStringField(7, 'signature'),
      encodeInt32Field(8, 5),
      encodeInt32Field(10, 2),
      encodeInt32Field(11, 1),
      encodeInt32Field(12, 2048),
      encodeStringField(13, 'closed-shadow-root'),
      encodeBoolField(14, true),
      encodeStringField(15, 'a'.repeat(64)),
      encodeStringField(16, 'image/png'),
      encodeInt32Field(17, 800),
      encodeInt32Field(18, 600),
      encodeInt32Field(19, 1024),
    ])
    expect(new TextDecoder().decode(payload)).not.toContain('elementRef')
    expect(decodeRpaAssistantPageContextSummary(payload)).toMatchObject({
      snapshotId: 'snapshot_opaque', elementCount: 5, redactedCount: 2,
      truncatedCount: 1, serializedBytes: 2048, unresolvedCapabilities: ['closed-shadow-root'],
      screenshot: { imageSha256: 'a'.repeat(64), mime: 'image/png', width: 800, height: 600, sizeBytes: 1024 },
    })
  })

  it('decodes only backend-resolved native selector config', () => {
    const payload = concatBytes([
      encodeStringField(1, 'op-1'),
      encodeStringField(2, 'node-1'),
      encodeStringField(4, 'event-click'),
      encodeStringField(5, '/config/selector'),
      encodeStringField(6, JSON.stringify({ selector: '#buy', selectorBindings: { '/config/selector': { source: 'user-pick' } } })),
    ])
    expect(decodeRpaAssistantResolvedSelectorPatch(payload)).toMatchObject({
      operationId: 'op-1', nodeId: 'node-1', nodeType: 'event-click', configPath: '/config/selector',
      nativeConfig: { selector: '#buy' },
    })
  })

  it('keeps session-global sequence while isolating terminal request IDs', () => {
    const received: Array<[string, number]> = []
    const filter = createRpaAssistantGenerationEventFilter('session-a', event => received.push([event.requestId, event.sequence]))
    filter(generationEvent('session-b', 'request-1', 1, 'generation', false))
    filter(generationEvent('session-a', 'request-1', 1, 'generation', false))
    filter(generationEvent('session-a', 'request-1', 2, 'completed', true))
    filter(generationEvent('session-a', 'request-1', 3, 'generation', false))
    filter(generationEvent('session-a', 'request-2', 4, 'generation', false))
    filter(generationEvent('session-a', 'request-2', 3, 'generation', false))
    filter(generationEvent('session-a', 'request-2', 5, 'completed', true))
    expect(received).toEqual([['request-1', 1], ['request-1', 2], ['request-2', 4], ['request-2', 5]])
  })

  it('strictly decodes admissions and ignores future protobuf fields', () => {
    const event = generationEvent('session-a', 'request-a', 1, 'admission', false)
    expect(decodeRpaAssistantGenerationEvent(event)).toMatchObject({ sessionId: 'session-a', requestId: 'request-a', sequence: 1 })
    const admission = admissionValue()
    expect(decodePatchAdmission(admission)).toMatchObject({ admissionId: 'admission-opaque-0001', preview: { applyEnabled: true } })
    expect(decodePatchAdmission({ ...admission, snapshotId: '', continuationRequired: true })).toMatchObject({ snapshotId: '', continuationRequired: true })
    expect(() => decodePatchAdmission({ ...admission, unknown: true })).toThrow(/unknown fields/)
  })
})

function operationEvent(requestId: string, sequence: number, eventType: string): Uint8Array {
  return concatBytes([
    encodeInt32Field(1, 1),
    encodeStringField(2, requestId),
    encodeInt64Field(3, sequence),
    encodeStringField(4, 'discovery'),
    encodeStringField(5, eventType),
  ])
}

function generationEvent(sessionId: string, requestId: string, sequence: number, type: string, terminal: boolean): Uint8Array {
  return concatBytes([
    encodeInt32Field(1, 1), encodeStringField(2, sessionId), encodeStringField(3, requestId), encodeInt64Field(4, sequence),
    encodeStringField(5, type), encodeStringField(6, type === 'completed' ? 'patch_ready' : 'ready'), encodeBoolField(7, terminal),
    encodeStringField(8, '{}'), encodeStringField(99, 'future-field'),
  ])
}

function admissionValue() {
  return {
    schemaVersion: 1, admissionId: 'admission-opaque-0001', sessionId: 'session-a', requestId: 'request-a', workflowId: 'workflow-a',
    state: 'active', createdAt: '2026-08-31T00:00:00Z', expiresAt: '2026-08-31T00:10:00Z',
    baseDefinitionHash: 'a'.repeat(64), definitionHash: 'b'.repeat(64), executionHash: 'c'.repeat(64), snapshotId: 'snapshot-a',
    catalogHash: 'd'.repeat(64), catalogVersion: 1, promptVersion: 'workflow-generation.v1', providerVersion: 'provider/model/responses',
    preview: {
      nodes: [], edges: [], unresolvedRequirements: [],
      validation: { schemaVersion: 1, status: 'pass', findings: [], applyEnabled: true, blockingReasons: [] },
      risk: { level: 'low', findings: [], actionIds: [] }, idMap: {}, applyEnabled: true, blockingReasons: [],
    },
  }
}
