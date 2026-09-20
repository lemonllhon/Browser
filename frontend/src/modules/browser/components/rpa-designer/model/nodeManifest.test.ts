import { describe, expect, it } from 'vitest'
import { createRpaDesignerNodeSchemaManifest } from './nodeManifest'

describe('RPA Designer node manifest', () => {
  it('projects all nodes and templates', () => {
    const manifest = createRpaDesignerNodeSchemaManifest()
    expect(manifest).toMatchObject({
      schemaVersion: 1,
      kind: 'trace-rpa-designer-node-schema',
      nodeCount: 62,
      templateCount: 4,
    })
    expect(manifest.nodes.find(node => node.type === 'conditions')?.runnerSemantics.outputPorts.map(port => port.edgeType)).toEqual(['condition-true', 'condition-false'])
    expect(manifest.nodes.find(node => node.type === 'switch-to')?.runnerSemantics.runtimeStateKeys).toContain('__lemonRpaFrameSelector')
    expect(manifest.nodes.find(node => node.type === 'delay')?.creationDefaultConfig).toMatchObject({ time: '500', jitterMs: '0' })
    expect(manifest.nodes.find(node => node.type === 'delay')?.defaultConfig).toMatchObject({ time: 500, jitterMs: 0 })
    expect(manifest.nodes.flatMap(node => node.sections).some(section => section.fields.length === 0 || section.title === '契约补充')).toBe(false)
    expect(manifest.templates.map(item => [item.key, item.nodeCount, item.edgeCount])).toEqual([
      ['ecommerce-list-detail', 13, 14],
      ['generic-list-capture', 4, 3],
      ['sku-price-capture', 5, 4],
      ['table-export', 2, 1],
    ])
  })
})
