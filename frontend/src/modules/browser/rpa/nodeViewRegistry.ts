import { rpaNodeCatalog } from './nodeCatalog'

export type RpaNodeIconKey = string
export type RpaNodeView = {
  iconKey: RpaNodeIconKey
  editorId: string
}

const views = new Map<string, RpaNodeView>(rpaNodeCatalog.nodes.map(node => [node.type, {
  iconKey: node.type,
  editorId: editorIDForNodeType(node.type),
}]))

function editorIDForNodeType(type: string): string {
  const suffix = type.split('-').filter(Boolean).map(part => `${part.charAt(0).toUpperCase()}${part.slice(1)}`).join('')
  return `Edit${suffix || 'Block'}`
}

export function rpaNodeViewFor(type: string): RpaNodeView | undefined {
  return views.get(type)
}

export function rpaNodeViewTypes(): string[] {
  return Array.from(views.keys())
}
