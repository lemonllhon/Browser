import { describe, expect, it } from 'vitest'
import { smsDirectoryItems, smsDirectoryOptions, smsOffers } from './smsConfigModel'

describe('SMS configuration data', () => {
  it('retains provider IDs and bilingual search labels', () => {
    const items = smsDirectoryItems({ countries: [{ id: '1', name: 'Ukraine', localName: '乌克兰', operators: ['any'] }] }, 'countries')
    expect(smsDirectoryOptions(items, '1')[0]).toMatchObject({ value: '1', label: '乌克兰 · Ukraine' })
    expect(smsDirectoryOptions(items, '{{variables.country}}')[0].value).toBe('{{variables.country}}')
  })
  it('normalizes D operator groups, Grizzly nesting and SMSPool pools without selecting an offer', () => {
    expect(smsOffers([{ name: 'any', offers: [{ price: '0.15', count: 125 }] }])).toEqual([{ price: 0.15, operator: 'any', pool: '', available: 125, currency: '' }])
    expect(smsOffers({ '1': { tg: { cost: 0.5, count: 7 } } })[0]).toMatchObject({ price: 0.5, available: 7 })
    expect(smsOffers([{ pool: 7, price: '0.24' }])[0]).toMatchObject({ price: 0.24, pool: '7' })
    expect(smsOffers([{ price: 'not-a-price' }, { price: 0 }, { price: -1 }])).toEqual([])
  })
})
