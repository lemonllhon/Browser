import { describe, expect, it } from 'vitest'
import {
  createDefaultEcommerceCaptureWizardConfig,
  createEcommerceCaptureTemplateDefinition,
  designerWorkflowTemplates,
  normalizeEcommerceCaptureWizardConfig,
} from './workflowTemplates'
import { parseWorkflowDefinition, stringifyWorkflowDefinition } from '../model/workflowDefinition'

describe('RPA Designer workflow templates', () => {
  it('preserves template graph counts', () => {
    const definitions = designerWorkflowTemplates.map(template => template.kind === 'wizard'
      ? createEcommerceCaptureTemplateDefinition()
      : template.createDefinition?.())
    expect(designerWorkflowTemplates.map(item => item.key)).toEqual([
      'ecommerce-list-detail',
      'generic-list-capture',
      'sku-price-capture',
      'table-export',
    ])
    expect(definitions.map(item => [item?.nodes.length, item?.edges.length])).toEqual([[13, 14], [4, 3], [5, 4], [2, 1]])
  })

  it('preserves wizard normalization bounds and fallbacks', () => {
    const defaults = createDefaultEcommerceCaptureWizardConfig()
    expect(normalizeEcommerceCaptureWizardConfig({ scrollRepeat: 1000, scrollY: 0, poolId: ' 123 pool ' })).toMatchObject({
      scrollRepeat: 100,
      scrollY: defaults.scrollY,
      poolId: 'Pool',
    })
  })

  it('normalizes template serialized types once and remains stable', () => {
    const definitions = designerWorkflowTemplates.map(template => template.kind === 'wizard' ? createEcommerceCaptureTemplateDefinition() : template.createDefinition?.()).filter(Boolean)
    definitions.forEach((definition) => {
      const normalized = parseWorkflowDefinition(stringifyWorkflowDefinition(definition!))
      expect(parseWorkflowDefinition(stringifyWorkflowDefinition(normalized))).toEqual(normalized)
    })
  })
})
