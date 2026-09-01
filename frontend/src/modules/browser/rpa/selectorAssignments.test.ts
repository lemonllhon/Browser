import { describe, expect, it } from 'vitest'

import { selectorWriteTargetsForNode } from '../components/rpa-designer/selector/adapterRegistry'
import { rpaNodeCatalog } from './nodeCatalog'
import { parseWorkflowDefinitionEnvelope, stringifyWorkflowDefinition } from './workflowDefinition'
import {
  applyResolvedSelectorAssignment,
  createManualPickGroundingScope,
  nextFormFieldSelectorConfigPath,
  selectorAssignmentForPath,
  selectorCandidateID,
  selectorConfigPath,
  stripPickerSelectorProvenance,
} from './selectorAssignments'
import type { WorkflowDefinition, WorkflowNode } from './types'

const node: WorkflowNode = {
  id: 'click-1', type: 'event-click', label: 'Click', x: 0, y: 0,
  config: { selector: '.legacy', findBy: 'cssSelector', clickMode: 'single' },
}

describe('selector assignments', () => {
  it('validates exact and nested catalog selector paths', () => {
    expect(selectorAssignmentForPath('event-click', '/config/selector')?.role).toBe('click-target')
    expect(selectorAssignmentForPath('event-click', '/config/multiClicks/3/selector')?.role).toBe('ordered-click-target')
    expect(selectorAssignmentForPath('event-click', '/config/customSelector')).toBeNull()
    expect(selectorAssignmentForPath('create-element', '/config/selector')?.role).toBe('create-element-anchor')
    expect(selectorAssignmentForPath('javascript-code', '/config/selectorJavascript/selector')?.role).toBe('javascript-target')
    expect(selectorAssignmentForPath('forms', '/config/formPickerRoot/selector')?.role).toBe('form-root')
  })

  it('catalog-declares every generic selector picker target', () => {
    for (const catalogNode of rpaNodeCatalog.nodes) {
      if (catalogNode.type === 'forms') continue
      const workflowNode: WorkflowNode = {
        id: `audit-${catalogNode.type}`, type: catalogNode.type, label: catalogNode.label, x: 0, y: 0,
        config: structuredClone(catalogNode.defaultConfig),
      }
      for (const target of selectorWriteTargetsForNode(workflowNode)) {
        const path = selectorConfigPath(target.key, target.keyPath)
        expect(selectorAssignmentForPath(catalogNode.type, path), `${catalogNode.type} ${path}`).not.toBeNull()
      }
    }
  })

  it('creates scope without mutating node config', () => {
    const scope = createManualPickGroundingScope(node, '/config/multiClicks/0/selector', 'pick-op-1')
    expect(scope).toMatchObject({ nodeId: 'click-1', nodeType: 'event-click', bindingRole: 'ordered-click-target' })
    expect(scope.config.multiClicks).toEqual([{ selector: '' }])
    expect(node.config.multiClicks).toBeUndefined()
  })

  it('applies only catalog-native backend fields and persists across save, reopen, and export', () => {
    const definition = workflow(node)
    const resolved = applyResolvedSelectorAssignment(definition, {
      operationId: 'pick-op-1', nodeId: 'click-1', clientRef: '', nodeType: 'event-click', configPath: '/config/selector',
      nativeConfig: {
        selector: '[data-testid="buy"]',
        findBy: 'cssSelector',
        selectorBindings: {
          '/config/selector': {
            schemaVersion: 1,
            source: 'user-pick',
            pagePattern: 'https://example.test/products/{dynamic}',
            selected: { kind: 'cssSelector', selector: '[data-testid="buy"]', score: 1, stability: 'high' },
            fallbacks: [], framePath: [], shadowPath: [], capturedAt: '2026-08-31T00:00:00Z', matchingVersion: 1,
            fingerprint: { tag: 'button', role: 'button', nameHash: 'a', stableAttributesHash: 'b', coarsePathHash: 'c' },
          },
        },
        selectorAction: { actionHint: 'click' },
        framePath: [], shadowPath: [], __framePathOverride: true, __shadowPathOverride: true,
        text: 'raw text canary', attributes: { value: 'secret input canary' },
        pageUrl: 'https://example.test/?token=query-canary', boundingRect: { x: 1, y: 2 },
      },
    })

    const serialized = stringifyWorkflowDefinition(resolved)
    const reopened = parseWorkflowDefinitionEnvelope(serialized)
    const exported = JSON.stringify({ workflows: [{ definitionJson: stringifyWorkflowDefinition(reopened) }] })
    expect(reopened.nodes[0].config).toMatchObject({
      selector: '[data-testid="buy"]', findBy: 'cssSelector', selectorAction: { actionHint: 'click' },
      framePath: [], shadowPath: [], __framePathOverride: true, __shadowPathOverride: true,
    })
    expect(JSON.stringify(reopened.nodes[0].config.selectorBindings)).toContain('user-pick')
    for (const forbidden of ['raw text canary', 'secret input canary', 'query-canary', 'boundingRect']) {
      expect(exported).not.toContain(forbidden)
    }
  })

  it('rejects mismatched paths and preserves legacy metadata reads', () => {
    const legacy = workflow({ ...node, config: { ...node.config, lastSelectorPick: { text: 'legacy-readable', pageUrl: 'https://legacy.test/?q=1' } } })
    expect(parseWorkflowDefinitionEnvelope(stringifyWorkflowDefinition(legacy)).nodes[0].config.lastSelectorPick).toEqual(legacy.nodes[0].config.lastSelectorPick)
    expect(() => applyResolvedSelectorAssignment(legacy, {
      operationId: 'pick-op-1', nodeId: 'click-1', clientRef: '', nodeType: 'event-click', configPath: '/config/not-declared', nativeConfig: {},
    })).toThrow(/catalog-declared/)
  })

  it('selects opaque candidate IDs without returning selectors', () => {
    expect(selectorCandidateID([
      { candidateId: 'candidate_opaque', kind: 'cssSelector', selector: '#buy' },
    ], 'cssSelector', '#buy')).toBe('candidate_opaque')
  })

  it('computes appended form field paths from materialized fields', () => {
    expect(nextFormFieldSelectorConfigPath({ selector: '.legacy' })).toBe('/config/formFields/1/selector')
    expect(nextFormFieldSelectorConfigPath({ formFields: [{ selector: '.one' }, { selector: '' }, { selector: '.two' }] })).toBe('/config/formFields/2/selector')
  })

  it('strips picker-owned provenance while retaining existing trusted values', () => {
    const existing = {
      dynamicCapture: { captureFields: [{ selector: '.old', selectorAction: { actionHint: 'click' } }] },
      selectorBindings: { '/config/selector': { source: 'user-pick' } },
    }
    const stripped = stripPickerSelectorProvenance({
      dynamicCapture: { captureFields: [{ selector: '.new', selectorAction: { clickPoint: { x: 1, y: 2 } }, framePath: [{ selector: 'iframe.new' }] }] },
      selectorAction: { clickPoint: { x: 1, y: 2 } },
      selectorBindings: { injected: true },
    }, existing)
    expect(stripped).toEqual({
      dynamicCapture: { captureFields: [{ selector: '.new', selectorAction: { actionHint: 'click' } }] },
      selectorBindings: existing.selectorBindings,
    })
  })
})

function workflow(workflowNode: WorkflowNode): WorkflowDefinition {
  return { schemaVersion: 1, nodes: [workflowNode], edges: [], variables: {}, settings: {} }
}
