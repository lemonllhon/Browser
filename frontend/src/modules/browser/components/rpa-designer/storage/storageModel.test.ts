import { describe, expect, it } from 'vitest'
import type { ProtoRpaDesignerRunResult } from '../../../../../shared/ipc/rpaDesigner'
import {
  maskStorageCredentials,
  normalizeStorageImportPayload,
  resolveDesignerStorage,
  storageVariableRowsFromRecord,
  storageVariablesFromRows,
  summarizeClickTargetPools,
  summarizeDetailResults,
} from './storageModel'

describe('RPA Designer storage model', () => {
  it('falls back from snapshots to run variables', () => {
    const run = { variables: { user: 'value', __table: [{ id: 1 }], __lastSkus: [{ disabled: true }] } } as unknown as ProtoRpaDesignerRunResult

    expect(resolveDesignerStorage(null, run)).toMatchObject({
      variables: { user: 'value' },
      table: [{ id: 1 }],
      lastSkus: [{ disabled: true }],
    })
  })

  it('preserves import fallbacks and variable row validation', () => {
    const imported = normalizeStorageImportPayload({ allVariables: { user: 1, __detailResults: [{ itemId: '1' }] } })
    expect(imported.variables).toEqual({ user: 1 })
    expect(imported.detailResults).toEqual([{ itemId: '1' }])

    const rows = storageVariableRowsFromRecord({ beta: 2, alpha: { ok: true }, __table: [] })
    expect(rows.map(row => row.key)).toEqual(['alpha', 'beta'])
    expect(storageVariablesFromRows(rows)).toEqual({ alpha: { ok: true }, beta: 2 })
  })

  it('preserves masking and runtime summaries', () => {
    expect(maskStorageCredentials({ token: 'secret', nested: { key: 'secret' } })).toEqual({
      token: '****** (6 字符)',
      nested: '[已隐藏]',
    })
    expect(summarizeClickTargetPools({ items: { index: 1, targets: [{ status: 'done' }, { status: 'pending' }] } })).toMatchObject({ totalTargets: 2, done: 1, pending: 1 })
    expect(summarizeDetailResults([{ skus: [{ disabled: true }, { disabled: false }] }])).toEqual({ itemCount: 1, skuCount: 2, disabledCount: 1 })
  })
})
