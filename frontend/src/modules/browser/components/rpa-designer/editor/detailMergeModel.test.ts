import { describe, expect, it } from 'vitest'
import {
  cleanDetailMergeConfig,
  detailMergeBoolValue,
  detailMergeConfigFromValue,
  detailMergeFieldRowsFromValue,
  detailMergeFirstConfiguredValue,
  detailMergeListFromRows,
} from './detailMergeModel'

describe('detail merge editor model', () => {
  it('reads legacy field aliases and preserves existing defaults', () => {
    const config = detailMergeConfigFromValue(JSON.stringify({
      parentFields: [{ field: 'shopName', value: '{{variables.shop}}' }],
      product: { itemId: '42' },
      enabled: '',
      includeLastSkus: '0',
    }))

    expect(detailMergeBoolValue(config.enabled, true)).toBe(true)
    expect(detailMergeBoolValue(config.includeLastSkus, true)).toBe(false)
    expect(detailMergeFieldRowsFromValue(detailMergeFirstConfiguredValue([], {}, '', config.parentFields))).toEqual([
      { id: 'detail-field-1-shopName', name: 'shopName', value: '{{variables.shop}}' },
    ])
    expect(detailMergeFieldRowsFromValue(config.product)).toEqual([
      { id: 'detail-field-1-itemId', name: 'itemId', value: '42' },
    ])
  })

  it('round trips rows through the exact output config shape and removes aliases', () => {
    const rows = [
      { id: 'shop-row', name: 'shopName', value: '{{variables.shop}}' },
      { id: 'meta-row', name: 'meta', value: '{"code":1}' },
    ]
    const details = detailMergeListFromRows(rows)

    expect(details).toEqual([
      { id: 'shop-row', name: 'shopName', value: '{{variables.shop}}' },
      { id: 'meta-row', name: 'meta', value: { code: 1 } },
    ])
    expect(detailMergeFieldRowsFromValue(details)).toEqual([
      rows[0],
      { ...rows[1], value: '{\n  "code": 1\n}' },
    ])
    expect(cleanDetailMergeConfig({
      parent: { old: true },
      parentFields: rows,
      appendMode: 'replace-last',
      mergeRowInto: 'both',
      skuVariable: 'legacySkus',
      details,
      enabled: true,
      includeLastSkus: false,
      emptyText: '',
      emptyList: [],
      emptyObject: {},
    })).toEqual({ details, enabled: true, includeLastSkus: false })
  })
})
