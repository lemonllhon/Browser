import { describe, expect, it } from 'vitest'
import { rpaCatalogNodeFor } from '../../../rpa/nodeCatalog'
import { blockTemplateFor, blockTemplates, normalizeBlockType } from './nodeCatalog'

describe('RPA Designer node catalog', () => {
  it('preserves all 61 unique node types and group counts', () => {
    expect(blockTemplates).toHaveLength(61)
    expect(new Set(blockTemplates.map(item => item.type)).size).toBe(61)
    const groupCounts = blockTemplates.reduce<Record<string, number>>((counts, item) => {
      counts[item.group] = (counts[item.group] || 0) + 1
      return counts
    }, {})
    expect(groupCounts).toEqual({
      通用: 15,
      浏览器: 15,
      'Web 点击互动': 14,
      控制流: 7,
      数据: 9,
      AI: 1,
    })
  })

  it('preserves creation defaults and compatibility fallback', () => {
    expect(blockTemplateFor('delay').defaultConfig).toMatchObject({ time: '500', jitterMs: '0' })
    expect(rpaCatalogNodeFor('delay')?.legacyDefaultConfig).toMatchObject({ time: 500, jitterMs: 0 })
    expect(normalizeBlockType('go-forward')).toBe('forward-page')
    expect(normalizeBlockType('unsupported-node')).toBe('new-tab')
  })
})
