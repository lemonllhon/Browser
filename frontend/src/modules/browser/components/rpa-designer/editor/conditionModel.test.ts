import { describe, expect, it } from 'vitest'
import {
  conditionDraftPathsFromValue,
  conditionGroupsFromDraft,
  conditionPathsFromDraft,
  validateConditionDraftPaths,
} from './conditionModel'

describe('condition model', () => {
  it('round-trips paths scope with variable templates exactly', () => {
    const value = [{
      id: 'path-ready',
      name: 'Ready',
      conditions: [{
        id: 'group-ready',
        conditions: [{
          id: 'rule-ready',
          items: [
            { category: 'value', type: 'value', data: { value: '{{variables.status}}' } },
            { category: 'compare', type: 'eq' },
            { category: 'value', type: 'value', data: { value: 'ready' } },
          ],
        }],
      }],
    }]

    const draft = conditionDraftPathsFromValue(value, 'paths')
    value[0].conditions[0].conditions[0].id = draft[0].groups[0].rules[0].id

    expect(conditionPathsFromDraft(draft)).toEqual(value)
  })

  it('round-trips groups scope with last-output templates exactly', () => {
    const value = [{
      id: 'while-group',
      conditions: [{
        id: 'while-rule',
        items: [
          { category: 'value', type: 'value', data: { value: '{{last.value}}' } },
          { category: 'compare', type: 'nq' },
          { category: 'value', type: 'value', data: { value: 'done' } },
        ],
      }],
    }]
    const draft = conditionDraftPathsFromValue(value, 'groups')
    value[0].conditions[0].id = draft[0].groups[0].rules[0].id

    expect(draft[0].id).toBe('while')
    expect(conditionGroupsFromDraft(draft[0].groups)).toEqual(value)
  })

  it.each([
    ['==', 'eq'],
    ['!=', 'nq'],
    ['>', 'gt'],
    ['>=', 'gte'],
    ['<', 'lt'],
    ['<=', 'lte'],
    ['()', 'cnt'],
  ])('normalizes legacy operator %s to %s', (legacy, normalized) => {
    const draft = conditionDraftPathsFromValue([{
      id: 'legacy-path',
      name: 'Legacy',
      compareValue: 'left',
      type: legacy,
      value: 'right',
    }], 'paths')

    expect(draft[0].groups[0].rules[0].operator).toBe(normalized)
    expect(conditionPathsFromDraft(draft)[0]).toMatchObject({
      id: 'legacy-path',
      name: 'Legacy',
      conditions: [{
        conditions: [{
          items: [
            { category: 'value', type: 'value', data: { value: 'left' } },
            { category: 'compare', type: normalized },
            { category: 'value', type: 'value', data: { value: 'right' } },
          ],
        }],
      }],
    })
  })

  it('round-trips element selector condition fields exactly', () => {
    const value = [{
      id: 'selector-group',
      conditions: [{
        id: 'selector-rule',
        items: [{
          category: 'element',
          type: 'element#attribute',
          data: {
            findBy: 'xpath',
            selector: '//a[@data-id="42"]',
            attrName: 'href',
            useTextContent: false,
          },
        }],
      }],
    }]
    const draft = conditionDraftPathsFromValue(value, 'groups')
    value[0].conditions[0].id = draft[0].groups[0].rules[0].id

    expect(conditionGroupsFromDraft(draft[0].groups)).toEqual(value)
  })

  it('rejects empty condition groups', () => {
    expect(validateConditionDraftPaths([{ id: 'empty', name: 'Empty', groups: [] }], 'paths')).toBe('条件分组不能为空')
    expect(validateConditionDraftPaths([{
      id: 'empty-rules',
      name: 'Empty rules',
      groups: [{ id: 'group', rules: [] }],
    }], 'paths')).toBe('条件分组不能为空')
  })
})
