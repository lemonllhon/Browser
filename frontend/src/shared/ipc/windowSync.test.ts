import { beforeEach, describe, expect, it, vi } from 'vitest'
import { concatBytes, readFields, decodeVarintField, encodeBoolField, encodeBytesField, encodeStringField } from './protobuf'
import { clipWindowSyncToolbar, decodeWindowSyncStateResponse, startWindowSync } from './windowSync'

const request = vi.hoisted(() => vi.fn())
vi.mock('./transport', () => ({ ProtoIpcClient: class { request = request } }))
beforeEach(() => request.mockReset().mockResolvedValue(new Uint8Array()))

describe('window synchronization IPC', () => {
  it('sends animated clipping bounds without resizing the host', async () => {
    await clipWindowSyncToolbar(533, 217)
    expect(request.mock.calls[0][0]).toBe('trace.windowSync.ToolbarResize')
    expect(readFields(request.mock.calls[0][1]).map(field => [field.fieldNumber, Number(decodeVarintField(field.value))])).toEqual([[3, 533], [4, 217]])
  })

  it('marks the first painted frame separately from size-only updates', async () => {
    await clipWindowSyncToolbar(300, 44, true)
    expect(readFields(request.mock.calls[0][1]).map(field => [field.fieldNumber, Number(decodeVarintField(field.value))])).toEqual([[3, 300], [4, 44], [5, 1]])
  })

  it('budgets startup time for each distinct profile', async () => {
    await startWindowSync({ profileIds: ['a', 'b', 'b', 'c'], masterProfileId: 'a' })
    expect(request).toHaveBeenCalledWith('trace.windowSync.Start', expect.any(Uint8Array), 210000)
  })

  it('decodes delivery errors and timestamps from the protobuf state event', () => {
    const candidate = concatBytes([encodeStringField(1, 'worker'), encodeStringField(12, '找不到标签页'), encodeStringField(13, '2026-09-17T00:00:00Z')])
    const payload = concatBytes([encodeBoolField(1, true), encodeBytesField(2, concatBytes([encodeBoolField(2, true), encodeBytesField(6, candidate)]))])
    expect(decodeWindowSyncStateResponse(payload).state?.windows[0]).toMatchObject({ profileId: 'worker', syncError: '找不到标签页', lastSyncedAt: '2026-09-17T00:00:00Z' })
  })
})
