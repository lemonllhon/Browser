export function makeNodeID(type: string): string {
  return `${type.replace(/[^a-zA-Z0-9]/g, '-')}-${Date.now()}-${Math.random().toString(16).slice(2, 8)}`
}

export function makeShortID(prefix: string): string {
  return `${prefix}-${Math.random().toString(36).slice(2, 7)}`
}
