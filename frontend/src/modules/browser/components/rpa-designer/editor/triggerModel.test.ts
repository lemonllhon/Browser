import { describe, expect, it } from 'vitest'
import {
  contextMenuTypes,
  defaultParameterData,
  defaultParameterValue,
  normalizeSpecificDays,
  normalizeWorkflowParameter,
  toggleArrayValue,
  toggleSpecificDay,
  triggerConfigKeys,
  workflowParameterTypes,
} from './triggerModel'

describe('triggerModel', () => {
  it('normalizes parameter defaults without changing stored values', () => {
    expect(normalizeWorkflowParameter(null)).toEqual({
      name: 'param',
      type: 'string',
      description: '',
      defaultValue: '',
      placeholder: '文本',
      data: { required: false, masks: [], useMask: false, unmaskValue: false },
    })
    expect(normalizeWorkflowParameter({
      name: 'count',
      type: 'number',
      defaultValue: 7,
      data: { required: true, minimum: 1 },
    })).toEqual({
      name: 'count',
      type: 'number',
      description: '',
      defaultValue: 7,
      placeholder: '',
      data: { required: true, minimum: 1 },
    })
  })

  it('preserves parameter defaults and option shapes', () => {
    expect(['string', 'number', 'json', 'checkbox'].map(defaultParameterValue)).toEqual(['', 0, '{}', false])
    expect(defaultParameterData('string')).toEqual({ required: false, masks: [], useMask: false, unmaskValue: false })
    expect(defaultParameterData('checkbox')).toEqual({ required: false })
    expect(workflowParameterTypes.map(option => option.value)).toEqual(['string', 'number', 'json', 'checkbox'])
    expect(contextMenuTypes.map(option => option.value)).toEqual(['audio', 'editable', 'image', 'link', 'page', 'password', 'selection', 'video'])
    expect(triggerConfigKeys).toEqual([
      'type', 'interval', 'delay', 'fixedDelay', 'date', 'time', 'url', 'shortcut', 'activeInInput',
      'isUrlRegex', 'days', 'contextMenuName', 'contextTypes', 'parameters', 'preferParamsInTab',
      'observeElement', 'triggers',
    ])
  })

  it('normalizes and toggles schedule and context values', () => {
    const days = normalizeSpecificDays([1, { id: 3, times: ['09:30'] }, { id: 5, times: [] }, 'invalid'])
    expect(days).toEqual([
      { id: 1, times: ['00:00'] },
      { id: 3, times: ['09:30'] },
      { id: 5, times: ['00:00'] },
    ])
    expect(toggleSpecificDay(days, 3, '12:00')).toEqual([
      { id: 1, times: ['00:00'] },
      { id: 5, times: ['00:00'] },
    ])
    expect(toggleSpecificDay(days, 2, '12:00')).toEqual([...days, { id: 2, times: ['12:00'] }])
    expect(toggleArrayValue(['page'], 'image')).toEqual(['page', 'image'])
    expect(toggleArrayValue(['page', 'image'], 'page')).toEqual(['image'])
  })
})
