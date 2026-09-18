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
  updateConfigWithManualSelectorEdit,
} from './selectorAssignments'
import type { WorkflowDefinition, WorkflowNode, WorkflowNodeConfig } from './types'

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

  it('clears the old binding, coordinates and fallback targets when a picked selector is edited', () => {
    const config = pickedConfig('form.position-relative.js-octocaptcha-parent')
    const original = structuredClone(config)
    const updated = updateConfigWithManualSelectorEdit('event-click', config, 'selector', 'button[type="submit"]')
    expect(updated).toEqual({
      selector: 'button[type="submit"]', findBy: 'cssSelector',
      framePath: [{ selector: '#frame' }], shadowPath: ['#shadow'],
      __framePathOverride: true, __shadowPathOverride: true, waitSelectorTimeout: 5000,
    })
    expect(config).toEqual(original)
  })

  it('clears a binding when only its selector kind changes', () => {
    const updated = updateConfigWithManualSelectorEdit('event-click', pickedConfig('button'), 'findBy', 'xpath')
    expect(updated.findBy).toBe('xpath')
    expect(updated.selectorBindings).toBeUndefined()
    expect(updated.selectorAction).toBeUndefined()
  })

  it('preserves valid bindings for unchanged selectors and unrelated edits', () => {
    const config = pickedConfig('button')
    expect(updateConfigWithManualSelectorEdit('event-click', config, 'selector', 'button')).toEqual(config)
    expect(updateConfigWithManualSelectorEdit('event-click', config, 'selector', ' button ').selectorBindings).toBe(config.selectorBindings)
    expect(updateConfigWithManualSelectorEdit('event-click', config, 'waitSelectorTimeout', 10000)).toEqual({ ...config, waitSelectorTimeout: 10000 })
    const stale = { ...config, selector: '.new' }
    expect(updateConfigWithManualSelectorEdit('event-click', stale, 'waitSelectorTimeout', 10000).selectorBindings).toBe(config.selectorBindings)
  })

  it('repairs a previously saved mismatch when the current selector is explicitly entered again', () => {
    const config = { ...pickedConfig('form'), selector: 'button' }
    const updated = updateConfigWithManualSelectorEdit('event-click', config, 'selector', 'button')
    expect(updated.selector).toBe('button')
    expect(updated.selectorBindings).toBeUndefined()
    expect(updated.selectorCandidates).toBeUndefined()
  })

  it('invalidates only edited form fields and prunes bindings for removed collection rows', () => {
    const first = pickedConfig('#email')
    const second = pickedConfig('#password')
    delete first.selectorBindings
    delete second.selectorBindings
    const config = {
      formFields: [first, second],
      selectorBindings: {
        '/config/formFields/0/selector': { source: 'user-pick', selected: { selector: '#email', kind: 'cssSelector' } },
        '/config/formFields/1/selector': { source: 'user-pick', selected: { selector: '#password', kind: 'cssSelector' } },
      },
    }
    const updated = updateConfigWithManualSelectorEdit('forms', config, 'formFields', [{ ...first, selector: '#new-email' }, second])
    expect(updated.selectorBindings).toEqual({ '/config/formFields/1/selector': config.selectorBindings['/config/formFields/1/selector'] })
    const fields = updated.formFields as WorkflowNodeConfig[]
    expect(fields[0].selectorAction).toBeUndefined()
    expect(fields[0].selectorCandidates).toBeUndefined()
    expect(fields[1]).toEqual(second)
    expect(config.formFields[0]).toEqual(first)

    const shortened = updateConfigWithManualSelectorEdit('forms', config, 'formFields', [first])
    expect(shortened.selectorBindings).toEqual({ '/config/formFields/0/selector': config.selectorBindings['/config/formFields/0/selector'] })
    expect(shortened.formFields).toEqual([first])
  })

  it('clears legacy picker fallback metadata even when no binding was saved', () => {
    const config = pickedConfig('.old')
    delete config.selectorBindings
    const updated = updateConfigWithManualSelectorEdit('event-click', config, 'selector', '.new')
    expect(updated.selectorCandidates).toBeUndefined()
    expect(updated.lastSelectorPick).toBeUndefined()
    expect(updated.recordingProvenance).toBeUndefined()
  })
})

function pickedConfig(selector: string): WorkflowNodeConfig {
  return {
    selector, findBy: 'cssSelector', waitSelectorTimeout: 5000,
    selectorBindings: { '/config/selector': { source: 'user-pick', selected: { selector, kind: 'cssSelector' } } },
    selectorAction: { clickPoint: { x: 100, y: 200 }, requiresCoordinateClick: true, selectorCandidates: [{ selector }] },
    selectorCandidates: [{ selector }], lastSelectorPick: { selector },
    lastSelectorRepair: { selector }, selectorRepairHistory: [{ selector }],
    recordingProvenance: { selector }, recordedEvent: { selector },
    framePath: [{ selector: '#frame' }], shadowPath: ['#shadow'],
    __framePathOverride: true, __shadowPathOverride: true,
  }
}

function workflow(workflowNode: WorkflowNode): WorkflowDefinition {
  return { schemaVersion: 1, nodes: [workflowNode], edges: [], variables: {}, settings: {} }
}
