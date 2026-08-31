import { describe, expect, it } from 'vitest'
import {
  mergeEmailAccountPoolRuntimeUsage,
  normalizeDesignerSettingsForm,
  parseEmailAccountImportText,
  parseEmailAccountPool,
} from './settingsModel'

describe('RPA Designer settings model', () => {
  it('preserves legacy settings aliases and clamps', () => {
    const settings = normalizeDesignerSettingsForm({
      runnerTimeoutMs: 1,
      emailAccounts: [{ email: 'user@example.com' }],
      storageVersionRetention: 999,
    })
    expect(settings.runnerTimeoutMs).toBe(5000)
    expect(settings.storageVersionRetention).toBe(200)
    expect(parseEmailAccountPool(settings.emailAccountPoolJson)[0].email).toBe('user@example.com')
  })

  it('preserves text account imports', () => {
    const accounts = parseEmailAccountImportText('user@example.com----password----client-id----refresh-token')
    expect(accounts).toHaveLength(1)
    expect(accounts[0]).toMatchObject({ email: 'user@example.com', password: 'password' })
  })

  it('merges runtime account usage without removing configured fields', () => {
    const value = JSON.stringify([{ id: 'mail-1', email: 'user@example.com', enabled: true }])
    const merged = parseEmailAccountPool(mergeEmailAccountPoolRuntimeUsage(value, {
      allVariables: { __emailAccountPoolUsage: { 'mail-1': { status: 'used', usedAt: '2026-08-30T00:00:00Z' } } },
    }))
    expect(merged[0]).toMatchObject({ email: 'user@example.com', used: true, usedAt: '2026-08-30T00:00:00Z' })
  })
})
