import { afterEach, describe, expect, it, vi } from 'vitest'

import { encodeInt32Field, encodeStringField, concatBytes } from './protobuf'
import { appendRpaAssistantConversationMessage } from './rpaAssistantAttachments'
import { ProtoIpcClient } from './transport'

describe('RPA Assistant attachment IPC', () => {
  afterEach(() => { vi.restoreAllMocks() })

  it('decodes a conversation message with no attachments', async () => {
    vi.spyOn(ProtoIpcClient.prototype, 'request').mockResolvedValue(concatBytes([
      encodeInt32Field(1, 1),
      encodeStringField(2, JSON.stringify({
        messageId: 'message-1', sessionId: 'session-1', ordinal: 1, role: 'user', requestKind: 'chat',
        text: 'hello', attachmentIds: null, createdAt: '2026-09-01T00:00:00Z',
      })),
    ]))

    const message = await appendRpaAssistantConversationMessage({
      sessionId: 'session-1', workflowId: 'workflow-1', role: 'user', requestKind: 'chat', text: 'hello', attachmentIds: [],
    })

    expect(message.attachmentIds).toEqual([])
  })
})
