import { recordFromUnknown } from '../model/configValue'

function normalizeStoredRect(value: unknown): Record<string, number | string> {
  const raw = recordFromUnknown(value)
  const out: Record<string, number | string> = {}
  Object.entries(raw).forEach(([key, item]) => {
    if (typeof item === 'number' || typeof item === 'string') out[key] = item
  })
  return out
}

export { normalizeStoredRect }
