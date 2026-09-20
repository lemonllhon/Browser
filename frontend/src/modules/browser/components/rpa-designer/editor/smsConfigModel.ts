import { recordFromUnknown, stringFromUnknown } from '../model/configValue'

export type SmsDirectoryItem = { id: string; name: string; localName?: string; code?: string; operators: string[] }
export type SmsOffer = { price: number; operator: string; pool: string; available?: number; currency: string }

export function smsDirectoryItems(result: unknown, kind: 'countries' | 'services'): SmsDirectoryItem[] {
  const values = recordFromUnknown(result)[kind]
  if (!Array.isArray(values)) return []
  return values.map(value => {
    const item = recordFromUnknown(value)
    return { id: stringFromUnknown(item.id), name: stringFromUnknown(item.name), localName: stringFromUnknown(item.localName), code: stringFromUnknown(item.code), operators: Array.isArray(item.operators) ? item.operators.filter((v): v is string => typeof v === 'string') : [] }
  }).filter(item => item.id && item.name)
}
export function smsDirectoryOptions(items: SmsDirectoryItem[], selected: string) {
  const options = items.map(item => ({ value: item.id, label: item.localName && item.localName !== item.name ? `${item.localName} · ${item.name}` : item.name, keywords: `${item.id} ${item.name} ${item.localName || ''} ${item.code || ''}` }))
  if (selected && !options.some(option => option.value === selected)) options.unshift({ value: selected, label: `已保存：${selected}`, keywords: selected })
  return options
}
export function smsOffers(result: unknown): SmsOffer[] {
  const rows: SmsOffer[] = []
  const seen = new Set<string>()
  const visit = (value: unknown, inherited: Partial<SmsOffer>, depth: number) => {
    if (depth > 8 || rows.length >= 10000) return
    if (Array.isArray(value)) { value.forEach(item => visit(item, inherited, depth + 1)); return }
    if (!value || typeof value !== 'object') return
    const item = recordFromUnknown(value)
    const context = {
      operator: stringFromUnknown(item.operator) || (Array.isArray(item.offers) ? stringFromUnknown(item.name) : '') || inherited.operator || '',
      pool: item.pool === undefined ? inherited.pool || '' : String(item.pool),
      currency: stringFromUnknown(item.currency) || inherited.currency || '',
    }
    const rawPrice = item.price ?? item.cost
    const price = typeof rawPrice === 'number' || typeof rawPrice === 'string' && rawPrice.trim() ? Number(rawPrice) : NaN
    if (Number.isFinite(price) && price > 0) {
      const rawCount = item.available ?? item.count ?? item.stock
      const available = typeof rawCount === 'number' || typeof rawCount === 'string' && rawCount.trim() ? Number(rawCount) : undefined
      const key = `${price}|${context.operator}|${context.pool}`
      if (!seen.has(key)) { seen.add(key); rows.push({ ...context, price, available: available !== undefined && Number.isFinite(available) ? available : undefined }) }
    }
    Object.entries(item).forEach(([key, child]) => { if (child && typeof child === 'object') visit(child, key === 'offers' ? context : { ...inherited, ...context }, depth + 1) })
  }
  visit(result, {}, 0)
  return rows.sort((a, b) => a.price - b.price || a.operator.localeCompare(b.operator))
}
