import { describe, expect, it } from 'vitest'
import templateAsset from '@rpa-contracts/workflow-templates.v1.json'
import fixture from './testdata/legacy-parity.v1.json'
import { rpaNodeCatalog } from './nodeCatalog'
import { rpaNodeViewFor } from './nodeViewRegistry'

async function hash(value: unknown): Promise<string> {
  const digest = await crypto.subtle.digest('SHA-256', new TextEncoder().encode(JSON.stringify(stableValue(value))))
  return Array.from(new Uint8Array(digest)).map(byte => byte.toString(16).padStart(2, '0')).join('')
}

function stableValue(value: unknown): unknown {
  if (Array.isArray(value)) return value.map(stableValue)
  if (!value || typeof value !== 'object') return value
  return Object.fromEntries(Object.entries(value as Record<string, unknown>).sort(([left], [right]) => left < right ? -1 : left > right ? 1 : 0).map(([key, item]) => [key, stableValue(item)]))
}

describe('pre-extraction RPA parity fixture', () => {
  it('preserves frozen UI catalog and template semantics', async () => {
    const uiCatalog = rpaNodeCatalog.nodes.map(node => {
      const ports = node.ports.map(port => {
        const normalized: Record<string, unknown> = { ...port }
        delete normalized.minEdges
        delete normalized.maxEdges
        delete normalized.requiredWhen
        return normalized
      })
      return {
        type: node.type,
        label: node.label,
        group: node.group,
        description: node.description,
        defaultConfig: node.defaultConfig,
        legacyDefaultConfig: node.legacyDefaultConfig,
        sections: node.sections.filter(section => section.title !== '契约补充'),
        ports,
        editorId: rpaNodeViewFor(node.type)?.editorId,
        runnerHandler: node.runnerHandler,
      }
    })
    expect(await hash(uiCatalog)).toBe(fixture.uiCatalogHash)
    const legacyNormalizedTemplates = templateAsset.templates.map(template => ({
      ...template,
      nodes: template.nodes.map(node => {
        const defaults = rpaNodeCatalog.nodes.find(item => item.type === node.type)?.defaultConfig as Record<string, unknown> | undefined
        return {
          ...node,
          config: Object.fromEntries(Object.entries(node.config).map(([key, value]) => {
            const defaultValue = defaults?.[key]
            if (typeof defaultValue === 'string' && (typeof value === 'number' || typeof value === 'boolean')) return [key, String(value)]
            return [key, value]
          })),
        }
      }),
      edges: template.edges.map(edge => {
        const normalized: Record<string, unknown> = { ...edge }
        if (normalized.condition === '') delete normalized.condition
        if (normalized.description === '') delete normalized.description
        return normalized
      }),
    }))
    expect(await hash(legacyNormalizedTemplates)).toBe(fixture.templateBlueprintHash)
    expect(await hash(rpaNodeCatalog.nodes.map(node => node.type))).toBe(fixture.nodeTypeOrderHash)

    const runtimeSemantics = rpaNodeCatalog.nodes.map(node => ({
      type: node.type,
      runtimeStateKeys: node.runtimeStateKeys,
      controlFlow: node.controlFlow,
      ports: node.ports,
    }))
    expect(await hash(runtimeSemantics)).toBe(fixture.runtimeSemanticsHash)

    const manifestNodes = rpaNodeCatalog.nodes.map(node => ({
      type: node.type,
      label: node.label,
      group: node.group,
      description: node.description,
      automaCategory: node.automaCategory,
      automaId: node.automaId,
      docsUrl: node.docsUrl,
      editComponent: rpaNodeViewFor(node.type)?.editorId,
      runnerHandler: node.runnerHandler,
      registryStatus: node.registryStatus,
      defaultConfig: node.legacyDefaultConfig,
      creationDefaultConfig: node.defaultConfig,
      sections: node.sections.filter(section => section.title !== '契约补充'),
      runnerSemantics: {
        handler: node.runnerHandler,
        outputPorts: node.ports.map(port => ({ edgeType: port.edgeType, label: port.label, condition: port.condition })),
        runtimeStateKeys: node.runtimeStateKeys,
        controlFlow: node.controlFlow,
        disableBlockSupported: Object.prototype.hasOwnProperty.call(node.legacyDefaultConfig, 'disableBlock'),
      },
    }))
    const manifestTemplates = templateAsset.templates.map(template => ({
      key: template.key,
      title: template.title,
      category: template.category,
      description: template.description,
      tags: template.tags,
      kind: template.kind,
      nodeCount: template.nodes.length,
      edgeCount: template.edges.length,
    }))
    expect(await hash({
      schemaVersion: 1,
      kind: 'trace-rpa-designer-node-schema',
      nodeCount: manifestNodes.length,
      templateCount: manifestTemplates.length,
      nodes: manifestNodes,
      templates: manifestTemplates,
    })).toBe(fixture.manifestEnvelopeHash)
  })
})
