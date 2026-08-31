import type { ProtoRpaElementSelectorResult } from '../../../../../shared/backend/client'
import { describe, expect, it } from 'vitest'
import type { WorkflowNode } from '../model/types'
import {
  mergeSelectorConditionIntoGroups,
  mergeSelectorConditionIntoPaths,
  selectorConditionGroupConfigPath,
  selectorConditionPathConfigPath,
  selectorConditionRuleFromPick,
} from './conditionModel'
import {
  createSelectorListCaptureDraft,
  selectorListCaptureToConfig,
} from './listCaptureModel'
import { selectorApplyConfigPatch } from './provenanceModel'
import {
  selectorResultRequiresCoordinateClick,
  selectorTurnstileStableSelector,
} from './targetModel'
import { resolveAndCommitUserPickBatch } from './userPickBatch'

const result: ProtoRpaElementSelectorResult = {
  picked: true,
  tagName: 'button',
  text: 'Buy',
  cssSelector: '.buy-button',
  xpath: '//button',
  attributes: { 'data-id': '42', role: 'button' },
  frameUrl: 'https://shop.example/frame',
  pageUrl: 'https://shop.example/item',
  pageTitle: 'Item',
  targetId: 'target-1',
  targetUrl: 'https://shop.example/item',
  targetTitle: 'Item',
  targetType: 'page',
  coordinateSpace: 'frame-viewport',
  boundingRect: { x: 10, y: 20, width: 80, height: 30 },
  selectorCandidates: [{
    kind: 'cssSelector',
    label: 'data-id',
    selector: '[data-id="42"]',
    count: 1,
    rects: [{ x: 10, y: 20, width: 80, height: 30 }],
    score: 94,
    stability: 'high',
    framePath: [],
    shadowPath: [],
    selectorAction: {},
  }],
  framePath: [{ selector: 'iframe.checkout' }],
  shadowPath: [{ hostSelector: 'checkout-widget', mode: 'open' }],
  selectorAction: { needsFrameSwitch: true },
  stabilityScore: 94,
  listData: {},
}

describe('selector pure models', () => {
  it('serializes list fields without flattening nested attribute choices', () => {
    const capture = createSelectorListCaptureDraft('products')
    capture.itemSelector = '.product'
    capture.outputMode = 'both'
    capture.variableName = 'products'
    capture.fields = [{
      id: 'field-1',
      name: 'url',
      dataColumn: 'product_url',
      selector: '.product a',
      relativeSelector: 'a',
      findBy: 'cssSelector',
      source: 'attribute',
      attributeName: 'href',
      elementValue: 'child:a|attr:href',
      elementValues: ['child:a|attr:href', 'text'],
      elementMultiple: true,
      attributeChildSelector: 'a',
      attributePreview: {},
    }]

    expect(selectorListCaptureToConfig(capture)).toMatchObject({
      listId: 'products',
      itemSelector: '.product',
      outputMode: 'both',
      fields: [{
        name: 'url',
        dataColumn: 'product_url',
        relativeSelector: 'a',
        source: 'attribute',
        attributeName: 'href',
        elementValues: ['child:a|attr:href', 'text'],
        elementMultiple: true,
      }],
    })
  })

  it('keeps condition path and while-group nesting intact', () => {
    const rule = selectorConditionRuleFromPick('attribute-equals', 'cssSelector', '.buy-button', result, {
      attributeName: 'data-id',
      expectedValue: '42',
      attributeCompare: 'equals',
    })
    const paths = mergeSelectorConditionIntoPaths([], rule, 'append-first')
    const groups = mergeSelectorConditionIntoGroups([], rule, 'append-first')

    expect(paths[0].conditions).toEqual([{ id: expect.any(String), conditions: [rule] }])
    expect(groups).toEqual([{ id: expect.any(String), conditions: [rule] }])
    expect(rule).toMatchObject({
      items: [
        { category: 'element', type: 'element#attribute', data: { selector: '.buy-button', attrName: 'data-id' } },
        { category: 'compare', type: 'eq' },
        { category: 'value', type: 'value', data: { value: '42' } },
      ],
    })
  })

  it('targets the concrete appended condition path and rule indexes', () => {
    const existingPaths = [{ conditions: [{ conditions: [{ items: [] }, { items: [] }] }] }]
    const existingGroups = [{ conditions: [{ items: [] }] }]
    expect(selectorConditionPathConfigPath(existingPaths, 'append-first')).toBe('/config/conditions/0/conditions/0/conditions/2/items/0/data/selector')
    expect(selectorConditionPathConfigPath(existingPaths, 'new-path')).toBe('/config/conditions/1/conditions/0/conditions/0/items/0/data/selector')
    expect(selectorConditionGroupConfigPath(existingGroups, 'append-first')).toBe('/config/conditions/0/conditions/1/items/0/data/selector')
    expect(selectorConditionGroupConfigPath(existingGroups, 'new-group')).toBe('/config/conditions/1/conditions/0/items/0/data/selector')
  })

  it('writes nested config paths with runtime-safe repair provenance only', () => {
    const node: WorkflowNode = {
      id: 'node-1',
      type: 'get-text',
      label: 'Product title',
      x: 0,
      y: 0,
      config: { dynamicCapture: { captureFields: [{ selector: '.old', findBy: 'cssSelector' }] } },
    }
    const patch = selectorApplyConfigPatch(node, {
      key: 'dynamicCapture.captureFields.0.selector',
      label: 'Dynamic field',
      keyPath: ['dynamicCapture', 'captureFields', 0, 'selector'],
      findByPath: ['dynamicCapture', 'captureFields', 0, 'findBy'],
    }, 'xpath', '//button', result, {
      selector: '.old',
      selectorKey: 'selector',
      findBy: 'cssSelector',
      pageUrl: result.pageUrl,
      runId: 'run-1',
      stepId: 'step-1',
      nodeId: node.id,
      nodeType: node.type,
      nodeLabel: node.label,
      error: 'not found',
    })

    expect(patch.dynamicCapture).toMatchObject({ captureFields: [{ selector: '//button', findBy: 'xpath' }] })
    expect(patch).toMatchObject({
      framePath: result.framePath,
      shadowPath: result.shadowPath,
      selectorAction: result.selectorAction,
    })
    expect(patch.lastSelectorRepair).toBeUndefined()
    expect(patch.selectorRepairHistory).toBeUndefined()
    expect(JSON.stringify(patch)).not.toContain(result.text)
    expect(JSON.stringify(patch)).not.toContain(result.pageUrl)
    expect(JSON.stringify(patch)).not.toContain('boundingRect')
  })

  it('uses a stable Turnstile host selector for coordinate clicks', () => {
    const turnstile = {
      ...result,
      selectorAction: {
        requiresCoordinateClick: true,
        dynamicHost: true,
        targetKind: 'cloudflare-turnstile-frame',
        hostSelector: '#cf-chl-widget-random123',
      },
    }

    expect(selectorResultRequiresCoordinateClick(turnstile)).toBe(true)
    expect(selectorTurnstileStableSelector(turnstile)).toBe('div:has(> input[name="cf-turnstile-response"])')
  })

  it('explicitly clears stale frame and shadow paths for a top-document pick', () => {
    const node: WorkflowNode = {
      id: 'node-1', type: 'event-click', label: 'Click', x: 0, y: 0,
      config: { selector: '.old', framePath: [{ selector: 'iframe.old' }], shadowPath: [{ hostSelector: 'old-host' }] },
    }
    const patch = selectorApplyConfigPatch(node, { key: 'selector', label: 'Selector', findByKey: 'findBy' }, 'cssSelector', '.buy', {
      ...result,
      framePath: [],
      shadowPath: [],
    }, null)
    expect(patch.framePath).toEqual([])
    expect(patch.shadowPath).toEqual([])
  })

  it('resolves every list assignment before one atomic commit', async () => {
    const commits: number[][] = []
    const success = await resolveAndCommitUserPickBatch([1, 2, 3], async value => value * 10, resolved => commits.push(resolved))
    expect(success).toBe(true)
    expect(commits).toEqual([[10, 20, 30]])

    const failedCommits: number[][] = []
    const failed = await resolveAndCommitUserPickBatch([1, 2, 3], async value => value === 2 ? null : value * 10, resolved => failedCommits.push(resolved))
    expect(failed).toBe(false)
    expect(failedCommits).toEqual([])
  })
})
