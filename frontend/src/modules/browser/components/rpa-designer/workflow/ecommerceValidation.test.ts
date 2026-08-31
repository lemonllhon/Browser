import { describe, expect, it } from 'vitest'
import { createEcommerceWorkflowValidationReport } from './ecommerceValidation'
import { createEcommerceCaptureTemplateDefinition } from './workflowTemplates'

describe('RPA ecommerce workflow validation', () => {
  it('accepts the complete built-in template structure', () => {
    const report = createEcommerceWorkflowValidationReport(createEcommerceCaptureTemplateDefinition())
    expect(report.status).toBe('pass')
    expect(report.checks.some(check => check.status === 'error')).toBe(false)
  })

  it('rejects an empty graph', () => {
    const report = createEcommerceWorkflowValidationReport({ schemaVersion: 1, nodes: [], edges: [], variables: {}, settings: {} })
    expect(report.status).toBe('error')
    expect(report.checks.some(check => check.status === 'error')).toBe(true)
  })
})
