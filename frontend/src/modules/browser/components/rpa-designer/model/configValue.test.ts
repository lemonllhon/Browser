import { describe, expect, it } from 'vitest'
import {
  arrayFromUnknown,
  clamp,
  cloneConfig,
  configArray,
  configToBool,
  configToText,
  finiteNumberFromUnknown,
  firstNonEmptyText,
  isPlainObject,
  numberFromUnknown,
  parseJsonConfigValue,
  recordFromUnknown,
  stringFromUnknown,
  toConfigRecord,
} from './configValue'

describe('RPA Designer config values', () => {
  it('preserves existing numeric and text coercion', () => {
    expect(numberFromUnknown('2.6', 0)).toBe(3)
    expect(numberFromUnknown('bad', 7)).toBe(7)
    expect(finiteNumberFromUnknown('2.6', 0)).toBe(2.6)
    expect(stringFromUnknown(' value ')).toBe('value')
    expect(firstNonEmptyText('', '  ', ' value ')).toBe('value')
  })

  it('preserves existing record and array fallbacks', () => {
    expect(recordFromUnknown({ key: 1 })).toEqual({ key: 1 })
    expect(recordFromUnknown([])).toEqual({})
    expect(arrayFromUnknown(['a'])).toEqual(['a'])
    expect(arrayFromUnknown('a')).toEqual([])
    expect(toConfigRecord({ key: 1 })).toEqual({ key: 1 })
  })

  it('preserves JSON, boolean, clone, and clamp behavior', () => {
    const source = { nested: { value: 1 } }
    const cloned = cloneConfig(source)
    expect(cloned).toEqual(source)
    expect(cloned).not.toBe(source)
    expect(configToText({ key: 1 })).toContain('"key": 1')
    expect(configToBool('true')).toBe(true)
    expect(configToBool('false')).toBe(false)
    expect(configArray<number>('[1,2]')).toEqual([1, 2])
    expect(parseJsonConfigValue('{"key":1}')).toEqual({ key: 1 })
    expect(parseJsonConfigValue('plain')).toBe('plain')
    expect(isPlainObject({})).toBe(true)
    expect(isPlainObject([])).toBe(false)
    expect(clamp(12, 0, 10)).toBe(10)
  })
})
