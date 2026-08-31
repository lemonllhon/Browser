import { describe, expect, it } from 'vitest'
import {
  dataMappingConfigFromRows,
  dataMappingLastPathSegment,
  dataMappingRowsFromValue,
} from './dataMappingModel'

describe('data mapping editor model', () => {
  it('normalizes source, path, output, and destination aliases', () => {
    expect(dataMappingRowsFromValue([
      { id: 'price-row', source: 'skuPrice', dataPath: 'skus.0.price', destinationName: 'retailPrice' },
      { sourceName: 'shop', sourcePath: 'details.shopName', destinations: [{ destination: 'shopName' }, { destName: 'storeName' }] },
      { name: 'item', path: 'target.itemId', targetName: 'itemId' },
    ])).toEqual([
      { id: 'price-row', sourceName: 'skuPrice', sourcePath: 'skus.0.price', outputName: 'retailPrice' },
      { id: 'mapping-2-shopName', sourceName: 'shop', sourcePath: 'details.shopName', outputName: 'shopName' },
      { id: 'mapping-3-storeName', sourceName: 'shop', sourcePath: 'details.shopName', outputName: 'storeName' },
      { id: 'mapping-3-itemId', sourceName: 'item', sourcePath: 'target.itemId', outputName: 'itemId' },
    ])
  })

  it('round trips normalized rows through the exact output config shape', () => {
    const rows = [
      { id: 'price-row', sourceName: 'skuPrice', sourcePath: 'skus.0.price', outputName: 'retailPrice' },
      { id: 'shop-row', sourceName: 'shop', sourcePath: 'details.shopName', outputName: '' },
    ]
    const config = dataMappingConfigFromRows(rows)

    expect(config).toEqual([
      { id: 'price-row', name: 'skuPrice', path: 'skus.0.price', outputName: 'retailPrice', destinations: [{ name: 'retailPrice' }] },
      { id: 'shop-row', name: 'shop', path: 'details.shopName' },
    ])
    expect(dataMappingRowsFromValue(config)).toEqual(rows)
    expect(dataMappingLastPathSegment(' skus . 0 . price ')).toBe('price')
    expect(dataMappingLastPathSegment('0.1')).toBe('')
  })
})
