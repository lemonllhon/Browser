import { describe, expect, it } from 'vitest'
import nodeCatalogAsset from '@rpa-contracts/node-catalog.v1.json'
import workflowTemplates from '@rpa-contracts/workflow-templates.v1.json'
import { createRpaDesignerNodeSchemaManifest } from '../components/rpa-designer/model/nodeManifest'
import { parseWorkflowDefinition, stringifyWorkflowDefinition } from '../components/rpa-designer/model/workflowDefinition'
import { normalizeRpaCatalogNodeType, rpaAICatalogNodes, rpaCatalogNodeFor, rpaNodeCatalog } from './nodeCatalog'

function jsonValue<T>(value: T): T {
  return JSON.parse(JSON.stringify(value)) as T
}

function canonicalConfig(nodeType: string, config: Record<string, unknown>): Record<string, unknown> {
  const kinds = new Map(rpaCatalogNodeFor(nodeType)?.sections.flatMap(section => section.fields.map(field => [field.key, field.kind] as const)))
  return Object.fromEntries(Object.entries(config).map(([key, value]) => {
    if (typeof value === 'string' && kinds.get(key) === 'number' && value.trim() !== '') return [key, Number(value)]
    if (typeof value === 'string' && kinds.get(key) === 'boolean' && (value === 'true' || value === 'false')) return [key, value === 'true']
    return [key, value]
  }))
}

describe('shared RPA contracts alias', () => {
  it('loads the complete catalog and template blueprints through the shared alias', () => {
    expect(rpaNodeCatalog).toMatchObject({
      schemaVersion: 1,
      kind: 'trace-rpa-node-catalog',
    })
    expect(rpaNodeCatalog.nodes).toHaveLength(60)
    expect(new Set(rpaNodeCatalog.nodes.map(node => node.type))).toHaveProperty('size', 60)
    expect(rpaAICatalogNodes().every(node => node.ai.eligible)).toBe(true)
    expect(rpaCatalogNodeFor('delay')?.runnerHandler).toBe('delay')
    expect(normalizeRpaCatalogNodeType('go-forward')).toBe('forward-page')

    expect(workflowTemplates).toMatchObject({
      schemaVersion: 1,
      kind: 'trace-rpa-workflow-templates',
    })
    expect(workflowTemplates.templates).toHaveLength(4)
  })

  it('keeps shared catalog editing contracts equivalent to the current manifest', () => {
    const manifest = createRpaDesignerNodeSchemaManifest()
    expect(rpaNodeCatalog.nodes.map(node => node.type)).toEqual(manifest.nodes.map(node => node.type))

    rpaNodeCatalog.nodes.forEach(sharedNode => {
      const currentNode = manifest.nodes.find(node => node.type === sharedNode.type)
      expect(currentNode).toBeDefined()
      expect(sharedNode.defaultConfig).toEqual(jsonValue(currentNode?.creationDefaultConfig))
      expect(sharedNode.legacyDefaultConfig).toEqual(jsonValue(currentNode?.defaultConfig))
      const visibleSections = sharedNode.sections
        .map(section => ({ ...section, fields: section.fields.filter(field => !('uiHidden' in field) || !field.uiHidden) }))
        .filter(section => section.fields.length > 0)
      expect(visibleSections).toEqual(jsonValue(currentNode?.sections))
      expect(sharedNode.ports.map(port => {
        const normalized: Record<string, unknown> = { ...port }
        delete normalized.minEdges
        delete normalized.maxEdges
        delete normalized.requiredWhen
        return normalized
      })).toEqual(jsonValue(currentNode?.runnerSemantics.outputPorts))
    })
  })

  it('does not expose mutable imported catalog objects', () => {
    expect(Object.isFrozen(rpaNodeCatalog)).toBe(true)
    expect(Object.isFrozen(rpaNodeCatalog.nodes[0].defaultConfig)).toBe(true)
    expect(() => {
      ;(rpaNodeCatalog.nodes[0] as unknown as { label: string }).label = 'mutated'
    }).toThrow()
    expect(nodeCatalogAsset.nodes[0].label).not.toBe('mutated')
  })

  it('keeps logical template blueprints equivalent after runtime IDs are removed', () => {
    const manifest = createRpaDesignerNodeSchemaManifest()
    workflowTemplates.templates.forEach(sharedTemplate => {
      const currentTemplate = manifest.templates.find(template => template.key === sharedTemplate.key)
      expect(currentTemplate?.definition).toBeTruthy()
      const createdDefinition = currentTemplate?.definition
      if (!createdDefinition) return
      const definition = parseWorkflowDefinition(stringifyWorkflowDefinition(createdDefinition))
      const idToRef = new Map(definition.nodes.map((node, index) => [node.id, sharedTemplate.nodes[index]?.ref]))
      const normalizedNodes = definition.nodes.map(({ id: _id, ...node }, index) => ({ ref: sharedTemplate.nodes[index]?.ref, ...node, config: canonicalConfig(node.type, node.config) }))
      const normalizedEdges = definition.edges.map(({ id: _id, source, target, ...edge }) => ({
        sourceRef: idToRef.get(source),
        targetRef: idToRef.get(target),
        ...edge,
      }))
      expect(sharedTemplate.nodes).toEqual(jsonValue(normalizedNodes))
      expect(sharedTemplate.edges).toEqual(jsonValue(normalizedEdges))
      expect(sharedTemplate.variables).toEqual(jsonValue(definition.variables || {}))
      expect(sharedTemplate.settings).toEqual(jsonValue(definition.settings || {}))
    })
  })
})
