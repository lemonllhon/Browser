import { describe, expect, it } from 'vitest'
import {
  buildDynamicCapturePreview,
  dynamicCaptureFallbackSelectorList,
  dynamicCaptureFieldScanHitSelectors,
  dynamicCaptureScanConfigSignature,
  dynamicCaptureSelectorHistoryFromPageScan,
} from './dynamicCaptureModel'

describe('dynamic capture model', () => {
  it('preserves combination limits, sample order, price detection, and fallback priority', () => {
    const priceField = {
      name: 'salePrice',
      selector: '.price',
      fallbackSelectors: [{ selector: '.fallback-a' }, '.fallback-b'],
      alternativeSelectors: [{ relativeSelector: '.alternative' }],
      fallbackSelector: '.fallback-a\n.price-sale',
      alternativeSelector: '.final-price',
      source: 'text',
      required: true,
    }
    const preview = buildDynamicCapturePreview(
      { maxCombinations: 3 },
      [
        { name: '颜色', key: 'color', previewOptions: '红色\n蓝色' },
        { name: '尺寸', key: 'size', previewOptions: 'S,M' },
      ],
      [priceField, { name: 'stock', selector: '.stock', enabled: false }],
    )

    expect(preview).toMatchObject({
      captureFieldCount: 1,
      estimatedCombinations: 4,
      effectiveCombinations: 3,
      estimateKnown: true,
      capped: true,
      sampleCombos: [
        '颜色=红色 / 尺寸=S',
        '颜色=红色 / 尺寸=M',
        '颜色=蓝色 / 尺寸=S',
        '颜色=蓝色 / 尺寸=M',
      ],
    })
    expect(dynamicCaptureFallbackSelectorList(priceField)).toEqual([
      '.fallback-a',
      '.fallback-b',
      '.alternative',
      '.price-sale',
      '.final-price',
    ])
    expect(preview.priceSources).toEqual([{
      name: 'salePrice',
      required: true,
      source: 'text',
      selectors: [
        { label: '主选择器', selector: '.price', kind: 'primary', index: -1 },
        { label: '备用 1', selector: '.fallback-a', kind: 'fallback', index: 0 },
        { label: '备用 2', selector: '.fallback-b', kind: 'fallback', index: 1 },
        { label: '备用 3', selector: '.alternative', kind: 'fallback', index: 2 },
        { label: '备用 4', selector: '.price-sale', kind: 'fallback', index: 3 },
        { label: '备用 5', selector: '.final-price', kind: 'fallback', index: 4 },
      ],
    }])
  })

  it('signs only scan-relevant config and filters measured CSS hits', () => {
    const config = {
      actionGroups: [{ optionSelector: '.option', previewOptions: 'red' }],
      captureFields: [{ selector: '.price', fallbackSelector: '.sale\n.sale' }],
      waitForChangeSelector: '.price',
      maxCombinations: 10,
    }
    const signature = dynamicCaptureScanConfigSignature(config)

    expect(dynamicCaptureScanConfigSignature({
      ...config,
      actionGroups: [{ optionSelector: '.option', previewOptions: 'blue' }],
      maxCombinations: 99,
    })).toBe(signature)
    expect(dynamicCaptureScanConfigSignature({
      ...config,
      captureFields: [{ selector: '.new-price', fallbackSelector: '.sale' }],
    })).not.toBe(signature)
    expect(dynamicCaptureFieldScanHitSelectors({
      selectors: [
        { count: 2, sampleSelectors: ['.price', '/html/body', '(.//span)', '.price', '.sale'] },
        { count: 0, sampleSelectors: ['.ignored'] },
      ],
    })).toEqual(['.price', '.sale'])
  })

  it('converts scan groups and fields to deduplicated selector history', () => {
    const history = dynamicCaptureSelectorHistoryFromPageScan({
      ok: true,
      pageUrl: 'https://shop.test/item',
      title: 'Item',
      groups: [{
        name: '颜色',
        samples: [
          { value: '红色', selector: '.red', xpath: '//button[1]' },
          { value: '红色重复', selector: '.red', xpath: '//button[1]' },
        ],
      }],
      fields: [{
        name: 'price',
        selectors: [{ count: 1, source: 'primary', sampleSelectors: ['.price'], sampleValues: ['¥99'] }],
      }],
    })

    expect(history).toHaveLength(2)
    expect(history[0]).toMatchObject({
      text: '颜色 / 红色',
      cssSelector: '.red',
      xpath: '//button[1]',
      pageUrl: 'https://shop.test/item',
      pageTitle: 'Item',
      stabilityScore: 76,
    })
    expect(history[1]).toMatchObject({
      text: 'price / ¥99',
      cssSelector: '.price',
      stabilityScore: 74,
    })
  })
})
