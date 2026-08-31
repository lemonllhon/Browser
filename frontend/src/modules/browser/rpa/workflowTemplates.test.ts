import { describe, expect, it } from 'vitest'
import { instantiateWorkflowTemplate, workflowTemplateKeys, workflowTemplateBlueprints } from './workflowTemplates'

describe('shared RPA workflow templates', () => {
  it('instantiates all four logical-ref blueprints with deterministic IDs', () => {
    expect(workflowTemplateKeys()).toEqual(['ecommerce-list-detail', 'generic-list-capture', 'sku-price-capture', 'table-export'])
    const definition = instantiateWorkflowTemplate('generic-list-capture', (type, ref) => `${type}:${ref}`)
    expect(definition.nodes.map(node => node.id)).toEqual([
      'trigger:trigger', 'element-scroll:scroll', 'get-text:listContent', 'export-data:exportData',
    ])
    expect(definition.edges.map(edge => [edge.source, edge.target])).toEqual([
      ['trigger:trigger', 'element-scroll:scroll'],
      ['element-scroll:scroll', 'get-text:listContent'],
      ['get-text:listContent', 'export-data:exportData'],
    ])
    expect(definition.edges.every(edge => typeof edge.condition === 'string' && typeof edge.description === 'string')).toBe(true)
  })

  it('returns detached definitions with caller-provided fresh IDs', () => {
    let sequence = 0
    const first = instantiateWorkflowTemplate('table-export', type => `${type}-${++sequence}`)
    const second = instantiateWorkflowTemplate('table-export', type => `${type}-${++sequence}`)
    expect(first.nodes.map(node => node.id)).not.toEqual(second.nodes.map(node => node.id))
    first.nodes[0].config.type = 'changed'
    expect(second.nodes[0].config.type).not.toBe('changed')
    expect(Object.isFrozen(workflowTemplateBlueprints)).toBe(true)
  })
})
