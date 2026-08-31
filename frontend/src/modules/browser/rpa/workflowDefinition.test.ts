import { describe, expect, it } from 'vitest'
import type { WorkflowDefinition } from './types'
import { parseWorkflowDefinitionEnvelope, stringifyWorkflowDefinition } from './workflowDefinition'

describe('shared workflow definition frontend contract', () => {
  it('round trips layout, edge semantics, variables, and settings', () => {
    const definition: WorkflowDefinition = {
      schemaVersion: 1,
      nodes: [{ id: 'node-1', type: 'delay', label: 'Delay', x: 120.5, y: 240.25, config: { time: 500 } }],
      edges: [{ id: 'edge-1', source: 'node-1', target: 'node-2', label: 'Next', condition: 'ok', edgeType: 'normal', pathStrategy: 'bezier', description: 'Continue' }],
      variables: { input: 'value' },
      settings: { template: 'test' },
    }
    expect(parseWorkflowDefinitionEnvelope(stringifyWorkflowDefinition(definition))).toEqual(definition)
  })

  it('rejects non-object envelopes', () => {
    expect(() => parseWorkflowDefinitionEnvelope('[]')).toThrow('must be an object')
  })

  it('drops non-string variable and setting values', () => {
    const parsed = parseWorkflowDefinitionEnvelope('{"variables":{"ok":"value","bad":1},"settings":{"name":"test","bad":[]}}')
    expect(parsed.variables).toEqual({ ok: 'value' })
    expect(parsed.settings).toEqual({ name: 'test' })
  })
})
