import { describe, expect, it } from 'vitest'
import {
  appendTemplateToken,
  normalizeFormSelectOptionBy,
  selectorCandidateKind,
  selectorFormControlTypeFromConfig,
} from './fieldModel'

describe('editor field model', () => {
  it('normalizes selector and form values with the existing fallbacks', () => {
    expect(selectorCandidateKind('xpath')).toBe('xpath')
    expect(selectorCandidateKind('other')).toBe('cssSelector')
    expect(selectorFormControlTypeFromConfig('radio')).toBe('radio')
    expect(selectorFormControlTypeFromConfig('button')).toBe('text-field')
    expect(normalizeFormSelectOptionBy('custom-position')).toBe('position')
    expect(normalizeFormSelectOptionBy('unknown')).toBe('value')
  })

  it('appends template tokens without duplicating them', () => {
    expect(appendTemplateToken('', '{{variables.name}}')).toBe('{{variables.name}}')
    expect(appendTemplateToken('Hello', '{{variables.name}}')).toBe('Hello {{variables.name}}')
    expect(appendTemplateToken('Hello ', '{{variables.name}}')).toBe('Hello {{variables.name}}')
    expect(appendTemplateToken('Hello {{variables.name}}', '{{variables.name}}')).toBe('Hello {{variables.name}}')
  })
})
