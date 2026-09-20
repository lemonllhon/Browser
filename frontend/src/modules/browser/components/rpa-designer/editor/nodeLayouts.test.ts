import { describe, expect, it } from 'vitest'
import type { WorkflowNode } from '../model/types'
import { blockEditLayouts } from './nodeLayouts'
import { validateConfigField } from './configFieldsModel'

function field(nodeType: string, key: string) {
  return blockEditLayouts[nodeType].flatMap(section => section.fields).find(item => item.key === key)
}

describe('canonical node editor layouts', () => {
  it('allows all-variable export and offers the new conflict policies beside existing choices', () => {
    const variableField = field('export-data', 'variableName')!
    expect(validateConfigField(variableField, '')).toBe('')
    expect(variableField.hint).toContain('所有用户变量')
    expect(field('export-data', 'onConflict')?.options?.map(option => option.value)).toEqual(['uniquify', 'increment', 'append', 'overwrite', 'prompt'])
  })

  it('covers all nodes and restores declarative visibility', () => {
    expect(Object.keys(blockEditLayouts)).toHaveLength(62)
    const visible = field('switch-tab', 'targetId')?.visible
    const node = { id: 'switch', type: 'switch-tab', label: '', x: 0, y: 0, config: {} } as WorkflowNode
    expect(visible?.({ findTabBy: 'target-id' }, node)).toBe(true)
    expect(visible?.({ findTabBy: 'tab-index' }, node)).toBe(false)
  })

  it('keeps UI-only disabled overrides out of the data contract', () => {
    expect(field('reset-browser-data', 'resetMode')?.disabled).toBe(true)
    expect(Object.values(blockEditLayouts).flat().some(section => section.fields.length === 0 || section.title === '契约补充')).toBe(false)
  })
})
