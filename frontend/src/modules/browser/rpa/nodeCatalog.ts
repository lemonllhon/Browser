import catalogAsset from '@rpa-contracts/node-catalog.v1.json'

type DeepReadonly<T> = T extends (...args: never[]) => unknown
  ? T
  : T extends readonly (infer Item)[]
    ? readonly DeepReadonly<Item>[]
    : T extends object
      ? { readonly [Key in keyof T]: DeepReadonly<T[Key]> }
      : T

export type RpaNodeCatalog = DeepReadonly<typeof catalogAsset>
export type RpaCatalogNode = RpaNodeCatalog['nodes'][number]

function deepFreeze<T>(value: T): DeepReadonly<T> {
  if (value && typeof value === 'object' && !Object.isFrozen(value)) {
    Object.freeze(value)
    Object.values(value as Record<string, unknown>).forEach(item => deepFreeze(item))
  }
  return value as DeepReadonly<T>
}

export const rpaNodeCatalog: RpaNodeCatalog = deepFreeze(structuredClone(catalogAsset))

const nodesByType = new Map(rpaNodeCatalog.nodes.map(node => [node.type, node]))
const aliases = new Map<string, string>()
rpaNodeCatalog.nodes.forEach(node => node.aliases.forEach(alias => aliases.set(alias, node.type)))

export function rpaCatalogNodeFor(type: string): RpaCatalogNode | undefined {
  return nodesByType.get(type)
}

export function normalizeRpaCatalogNodeType(value: unknown): string {
  const type = typeof value === 'string' ? value : ''
  return nodesByType.has(type) ? type : aliases.get(type) || ''
}

export function rpaAICatalogNodes(): readonly RpaCatalogNode[] {
  return rpaNodeCatalog.nodes.filter(node => node.ai.eligible)
}
