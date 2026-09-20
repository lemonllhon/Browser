import { Square } from 'lucide-react'
import { describe, expect, it } from 'vitest'
import type { WorkflowDefinition } from '../model/types'
import { parseWorkflowDefinitionEnvelope, stringifyWorkflowDefinition } from '../../../rpa/workflowDefinition'
import {
  groupBlockTemplatesForLibrary,
  normalizeBlockLibraryPinnedState,
  updateWorkflowNodeConfigWithRuntimeRenames,
} from './canvasModel'
import type { BlockTemplate } from './types'

function block(type: string, label: string, group: BlockTemplate['group']): BlockTemplate {
  return {
    type,
    label,
    group,
    icon: Square,
    description: `${label} description`,
    defaultConfig: {},
    automaCategory: group,
    automaId: type,
    docsUrl: '',
    editComponent: `Edit${label}`,
    runnerHandler: type,
    registryStatus: 'aligned',
  }
}

describe('canvas model', () => {
  it.each([
    ['phoneVariableName', 'phoneNumber'], ['codeVariableName', 'smsCode'], ['activationIdVariableName', 'activationId'], ['resultVariableName', 'smsResult'],
  ])('migrates downstream SMS %s references', (key, name) => {
    const definition: WorkflowDefinition = {
      schemaVersion: 1, variables: {}, settings: {},
      nodes: [
        { id: 'sms', type: 'sms-verification', label: '', x: 0, y: 0, config: {} },
        { id: 'form', type: 'forms', label: '', x: 1, y: 0, config: { formFields: [{ value: `{{variables.${name}}}`, valueVariableName: name, smsSessionKey: 'chosen' }] } },
        { id: 'other', type: 'forms', label: '', x: 2, y: 0, config: { value: `{{variables.${name}}}` } },
      ], edges: [{ id: 'edge', source: 'sms', target: 'form' }],
    }
    const updated = updateWorkflowNodeConfigWithRuntimeRenames(definition, 'sms', key, 'renamed')
    expect(updated.nodes[1].config.formFields).toEqual([{ value: '{{variables.renamed}}', valueVariableName: 'renamed', smsSessionKey: 'chosen' }])
    expect(updated.nodes[2]).toBe(definition.nodes[2])
  })

  it('keeps split array references connected after renaming the output', () => {
    const definition: WorkflowDefinition = {
      schemaVersion: 1,
      nodes: [
        { id: 'split', type: 'text-split', label: '', x: 0, y: 0, config: { variableName: 'digits' } },
        { id: 'forms', type: 'forms', label: '', x: 1, y: 0, config: { formFields: [
          { selector: '.code', value: '{{variables.digits}}', valueVariableName: 'digits' },
          { selector: '#first', value: '{{variables.digits.0}}', description: '{{variables.digits.length}}' },
          { selector: '#other', value: '{{variables.digitsOther.0}}' },
        ] } },
        { id: 'nextSplit', type: 'text-split', label: '', x: 2, y: 0, config: { inputVariableName: 'variables.digits.0', valueVariableName: 'digits.1' } },
      ],
      edges: [{ id: 'a', source: 'split', target: 'forms' }, { id: 'b', source: 'forms', target: 'nextSplit' }],
      variables: {}, settings: {},
    }
    const updated = updateWorkflowNodeConfigWithRuntimeRenames(definition, 'split', 'variableName', 'codeDigits')
    expect(updated.nodes[1].config.formFields).toEqual([
      { selector: '.code', value: '{{variables.codeDigits}}', valueVariableName: 'codeDigits' },
      { selector: '#first', value: '{{variables.codeDigits.0}}', description: '{{variables.codeDigits.length}}' },
      { selector: '#other', value: '{{variables.digitsOther.0}}' },
    ])
    expect(updated.nodes[2].config.inputVariableName).toBe('variables.codeDigits.0')
    expect(updated.nodes[2].config.valueVariableName).toBe('codeDigits.1')
  })

  it('filters persisted preferences and sorts pinned then favorite blocks', () => {
    const registry = [block('delay', 'Delay', '通用'), block('note', 'Note', '通用'), block('click', 'Click', 'Web 点击互动')]
    const pinnedState = normalizeBlockLibraryPinnedState(
      { favorites: ['delay', 'missing'], pinned: ['note', 'missing'] },
      new Set(registry.map(item => item.type)),
    )
    expect(pinnedState).toEqual({ favorites: ['delay'], pinned: ['note'] })
    expect(groupBlockTemplatesForLibrary(registry, '', pinnedState)[0].blocks.map(item => item.type)).toEqual(['note', 'delay'])
    expect(groupBlockTemplatesForLibrary(registry, 'click', pinnedState)).toMatchObject([{ group: 'Web 点击互动', blocks: [{ type: 'click' }] }])
  })

  it('renames runtime references only in downstream nodes', () => {
    const definition: WorkflowDefinition = {
      schemaVersion: 1,
      nodes: [
        { id: 'email', type: 'email', label: 'Email', x: 0, y: 0, config: { emailVariableName: 'oldEmail' } },
        { id: 'next', type: 'forms', label: 'Next', x: 1, y: 1, config: { value: '{{variables.oldEmail}}', sourceEmailVariableName: 'oldEmail' } },
        { id: 'other', type: 'forms', label: 'Other', x: 2, y: 2, config: { value: '{{variables.oldEmail}}' } },
      ],
      edges: [{ id: 'edge', source: 'email', target: 'next' }],
      variables: {},
      settings: {},
    }
    const updated = updateWorkflowNodeConfigWithRuntimeRenames(definition, 'email', 'emailVariableName', 'newEmail')
    expect(updated.nodes[0].config.emailVariableName).toBe('newEmail')
    expect(updated.nodes[1].config).toEqual({ value: '{{variables.newEmail}}', sourceEmailVariableName: 'newEmail' })
    expect(updated.nodes[2]).toBe(definition.nodes[2])
  })

  it('does not persist a stale form binding after editing the click selector to a submit button', () => {
    const definition: WorkflowDefinition = {
      schemaVersion: 1,
      nodes: [{
        id: 'click', type: 'event-click', label: 'Click', x: 0, y: 0,
        config: {
          selector: 'form.position-relative.js-octocaptcha-parent', findBy: 'cssSelector',
          selectorBindings: { '/config/selector': { source: 'user-pick', selected: { kind: 'cssSelector', selector: 'form.position-relative.js-octocaptcha-parent' } } },
          selectorAction: { clickPoint: { x: 1412.25, y: 695.5 } },
          selectorCandidates: [{ selector: 'form.position-relative.js-octocaptcha-parent' }],
        },
      }],
      edges: [], variables: {}, settings: {},
    }
    const selector = 'div.tmp-px-sm-0.tmp-px-4:nth-of-type(3) > button[type="submit"]'
    const updated = updateWorkflowNodeConfigWithRuntimeRenames(definition, 'click', 'selector', selector)
    const reopened = parseWorkflowDefinitionEnvelope(stringifyWorkflowDefinition(updated))
    expect(reopened.nodes[0].config).toEqual({ selector, findBy: 'cssSelector' })
    expect(definition.nodes[0].config.selectorBindings).toBeDefined()
  })
})
