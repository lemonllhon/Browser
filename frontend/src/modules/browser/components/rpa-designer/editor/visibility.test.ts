import { describe, expect, it } from 'vitest'
import type { WorkflowNode } from '../model/types'
import {
  configFieldVisibleBool,
  configFieldVisibleEmptyOrEquals,
  configFieldVisibleEquals,
  configFieldsAll,
} from './visibility'

const node = { id: 'node', type: 'delay', label: '延迟', x: 0, y: 0, config: {} } as WorkflowNode

describe('RPA Designer field visibility', () => {
  it('preserves boolean and text coercion', () => {
    expect(configFieldVisibleEquals('mode', 'text')({ mode: 'text' }, node)).toBe(true)
    expect(configFieldVisibleBool('enabled')({ enabled: 'true' }, node)).toBe(true)
    expect(configFieldVisibleEmptyOrEquals('mode', 'text')({}, node)).toBe(true)
  })

  it('preserves serializable schemas through composition', () => {
    const predicate = configFieldsAll(configFieldVisibleEquals('mode', 'text'), configFieldVisibleBool('enabled'))
    expect(predicate._schema).toEqual({
      op: 'all',
      conditions: [
        { op: 'equals', key: 'mode', value: 'text' },
        { op: 'bool', key: 'enabled' },
      ],
    })
  })
})
