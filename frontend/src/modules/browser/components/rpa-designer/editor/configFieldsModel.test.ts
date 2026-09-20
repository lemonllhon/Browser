import { describe, expect, it } from 'vitest'
import type { WorkflowDefinition, WorkflowNode, WorkflowNodeConfig } from '../model/types'
import {
  createConfigEditorContext,
  editorConfigForNode,
  inferConfigFieldKind,
  isResetBrowserDataEntryNode,
  runtimeTemplateTokenOptions,
  validateConfigField,
} from './configFieldsModel'

function node(type: string, config: WorkflowNodeConfig = {}, id = type): WorkflowNode {
  return { id, type, label: '', x: 0, y: 0, config }
}

function definition(nodes: WorkflowNode[], edges: WorkflowDefinition['edges'] = []): WorkflowDefinition {
  return { schemaVersion: 1, nodes, edges, variables: {}, settings: {} }
}

describe('config fields model', () => {
  it('preserves SMS form sessions and suggests custom output tokens', () => {
    const form = node('forms', { valueSource: 'sms-code', smsSessionKey: 'chosen' })
    const sms = node('sms-verification', { phoneVariableName: 'signupPhone', codeVariableName: 'signupCode', activationIdVariableName: 'signupActivation', resultVariableName: 'directoryResult' })
    const workflow = definition([sms, form])
    const config = editorConfigForNode(form, workflow, {})
    expect(config.formFields).toEqual([expect.objectContaining({ valueSource: 'sms-code', smsSessionKey: 'chosen' })])
    expect(config).not.toHaveProperty('smsSessionKey')
    const context = createConfigEditorContext(workflow, form, undefined, undefined, type => ({ label: type }))
    expect(context.variableNames).toEqual(expect.arrayContaining(['phoneNumber', 'smsCode', 'activationId', 'signupPhone', 'signupCode', 'signupActivation', 'smsResult', 'directoryResult']))
    expect(runtimeTemplateTokenOptions(context.variableNames).map(token => token.value)).toEqual(expect.arrayContaining(['{{variables.signupPhone}}', '{{variables.signupCode}}', '{{variables.signupActivation}}', '{{variables.__lastSmsSession.code}}', '{{variables.directoryResult}}', '{{variables.smsResult.countries}}', '{{variables.smsResult.services}}']))
  })

  it('suggests split arrays, indexes and length in downstream runtime templates', () => {
    const active = node('forms')
    const workflow = definition([node('text-split', { variableName: 'codeDigits' }), active])
    const context = createConfigEditorContext(workflow, active, undefined, undefined, type => ({ label: type }))
    const tokens = runtimeTemplateTokenOptions(context.variableNames)
    expect(tokens.map(token => token.value)).toEqual(expect.arrayContaining([
      '{{variables.codeDigits}}', '{{variables.codeDigits.0}}', '{{variables.codeDigits.1}}', '{{variables.codeDigits.length}}',
    ]))
  })

  it('recognizes and normalizes reset-browser-data entry nodes', () => {
    const trigger = node('trigger')
    const reset = node('reset-browser-data')
    const workflow = definition([trigger, reset], [{ id: 'edge', source: trigger.id, target: reset.id }])

    expect(isResetBrowserDataEntryNode(reset, workflow)).toBe(true)
    expect(editorConfigForNode(reset, workflow, { resetMode: 'cookies-only', keep: true })).toEqual({ resetMode: 'before-browser', keep: true })

    workflow.edges.push({ id: 'other', source: trigger.id, target: 'later' })
    expect(isResetBrowserDataEntryNode(reset, workflow)).toBe(false)
    expect(editorConfigForNode(reset, workflow, { resetMode: 'before-browser' }).resetMode).toBe('cookies-only')
  })

  it('converts legacy random generator and form fields without retaining flattened keys', () => {
    const randomConfig = editorConfigForNode(
      node('random-generator', { generatorType: 'password', variableName: 'secret', length: 24 }),
      undefined,
      { outputs: [], generatorType: 'random-words', variableName: 'generatedValue' },
    )
    expect(randomConfig.outputs).toEqual([expect.objectContaining({ generatorType: 'password', variableName: 'secret', length: 24 })])
    expect(randomConfig).not.toHaveProperty('generatorType')
    expect(randomConfig).not.toHaveProperty('variableName')
    expect(randomConfig).not.toHaveProperty('length')

    const formConfig = editorConfigForNode(
      node('forms', { label: 'Email', selector: '#email', findBy: 'xpath', type: 'select', selected: false, selectOptionBy: 'custom-position' }),
      undefined,
      { formFields: [], waitForSelector: false },
    )
    expect(formConfig.formFields).toEqual([expect.objectContaining({
      id: 'form-field-1',
      label: 'Email',
      selector: '#email',
      findBy: 'xpath',
      type: 'select',
      selected: false,
      selectOptionBy: 'position',
    })])
    expect(formConfig).not.toHaveProperty('selector')
    expect(formConfig).not.toHaveProperty('findBy')
    expect(formConfig).not.toHaveProperty('type')
  })

  it('preserves generic field inference and validation', () => {
    expect(inferConfigFieldKind('parameters', [])).toBe('parameters')
    expect(inferConfigFieldKind('variableName', '')).toBe('variable-ref')
    expect(inferConfigFieldKind('payload', {})).toBe('json')
    expect(inferConfigFieldKind('timeout', '')).toBe('number')
    expect(validateConfigField({ key: 'count', kind: 'number', min: 2, max: 4 }, '1')).toBe('不能小于 2')
    expect(validateConfigField({ key: 'payload', kind: 'json' }, '{')).toBe('JSON 格式不正确')
    expect(validateConfigField({ key: 'files', kind: 'file-list', required: true }, [])).toBe('至少需要一个文件路径')
  })

  it('collects editor context and deduplicates runtime template tokens', () => {
    const active = node('email', { emailVariableName: 'inbox', dataColumn: 'email' }, 'active')
    const workflow = definition([
      active,
      { ...node('random-generator', { outputs: [{ variableName: 'secret' }] }, 'random'), label: 'Generator' },
    ])
    workflow.variables = { account: 'value', __dataColumns: '["sku","price"]' }
    const onAddSelectorHistory = () => undefined
    const context = createConfigEditorContext(workflow, active, 'profile-1', onAddSelectorHistory, type => ({ label: `Type ${type}` }))

    expect(context.variableNames).toEqual(expect.arrayContaining(['account', 'inbox', 'secret', 'generatedValue']))
    expect(context.dataColumns).toEqual(expect.arrayContaining(['email', 'price', 'sku']))
    expect(context.nodeOptions).toEqual([
      { value: 'active', label: 'Type email / 当前' },
      { value: 'random', label: 'Generator' },
    ])
    expect(context.runtimeProfileId).toBe('profile-1')
    expect(context.onAddSelectorHistory).toBe(onAddSelectorHistory)

    const tokens = runtimeTemplateTokenOptions(['account', 'generatedValue', 'account'])
    expect(tokens.filter(token => token.value === '{{variables.account}}')).toHaveLength(1)
    expect(tokens.filter(token => token.value === '{{variables.generatedValue}}')).toHaveLength(1)
  })
})
