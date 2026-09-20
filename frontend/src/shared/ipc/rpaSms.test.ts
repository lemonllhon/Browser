import { beforeEach, describe, expect, it, vi } from 'vitest'
import { encodeStringField } from './protobuf'
const request = vi.hoisted(() => vi.fn())
vi.mock('./transport', async importOriginal => ({ ...await importOriginal<typeof import('./transport')>(), ProtoIpcClient: class { request = request } }))
import { encodeRpaDesignerSMSQueryRequest, encodeRpaDesignerSMSCredentialRequest, queryRpaDesignerSMS, saveRpaDesignerSMSCredential } from './rpaDesigner'
const hex = (bytes: Uint8Array) => Array.from(bytes).map(byte => byte.toString(16).padStart(2, '0')).join('')
beforeEach(() => request.mockReset())

describe('SMS editor IPC', () => {
  it('matches the additive backend field numbers', () => {
    expect(hex(encodeRpaDesignerSMSQueryRequest('w', {}, 'metadata', true))).toBe('0a017712027b7d1a086d657461646174612001')
    expect(hex(encodeRpaDesignerSMSCredentialRequest('w', 'p', 'r', 's'))).toBe('0a01771201701a0172220173')
  })
  it('allows enough time for bounded supplier requests and never includes keys in queries', async () => {
    request.mockResolvedValue(encodeStringField(1, JSON.stringify({ provider: 'hero-sms', action: 'get-countries', result: { countries: [] }, credentialRefs: [], credentialConfigured: false, capabilities: { countries: true } })))
    const result = await queryRpaDesignerSMS('workflow', { provider: 'hero-sms', credentialRef: 'main' }, 'get-countries')
    expect(request.mock.calls[0][0]).toBe('trace.rpa.DesignerSMSQuery')
    expect(request.mock.calls[0][2]).toBe(30000)
    expect(result.capabilities.countries).toBe(true)
    expect(result.connected).toBe(false)
  })
  it('returns only a protected credential reference and rejects unprotected saves', async () => {
    request.mockResolvedValue(encodeStringField(1, JSON.stringify({ ref: 'main', configured: true, protected: true, secret: 'must-not-return' })))
    expect(await saveRpaDesignerSMSCredential('workflow', 'hero-sms', 'main', 'local-key')).toEqual({ ref: 'main', configured: true, protected: true })
    request.mockResolvedValue(encodeStringField(1, JSON.stringify({ ref: 'main', configured: true, protected: false })))
    await expect(saveRpaDesignerSMSCredential('workflow', 'hero-sms', 'main', 'local-key')).rejects.toThrow('短信凭据未能保存')
  })
})
