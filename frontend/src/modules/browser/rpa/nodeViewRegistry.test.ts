import { describe, expect, it } from 'vitest'
import { rpaNodeCatalog } from './nodeCatalog'
import { rpaNodeIcon } from './nodeIcons'
import { rpaNodeViewFor, rpaNodeViewTypes } from './nodeViewRegistry'

describe('RPA node view registry', () => {
  it('covers the exact canonical node set without redefining editor IDs', () => {
    expect(rpaNodeViewTypes()).toEqual(rpaNodeCatalog.nodes.map(node => node.type))
    rpaNodeCatalog.nodes.forEach(node => {
      const view = rpaNodeViewFor(node.type)
      expect(view?.editorId).toMatch(/^Edit[A-Z]/)
      expect(rpaNodeIcon(view?.iconKey || '')).toBeTypeOf('object')
    })
  })
})
