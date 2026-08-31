import { describe, expect, it } from 'vitest'
import type { BlockTemplate } from '../canvas/types'
import type { RpaBlockType, WorkflowDefinition, WorkflowNodeConfig } from '../model/types'
import {
  automaWorkflowDefinitionFromRecord,
  normalizeAutomaWorkflowImportItem,
  normalizeLegacyBlockType,
  type AutomaImportDependencies,
} from './automaImport'

const knownTypes = new Set(['new-tab', 'event-click', 'note'])
const dependencies: AutomaImportDependencies = {
  blockTemplateFor: (type: RpaBlockType) => ({
    type,
    label: type === 'new-tab' ? 'New tab' : type === 'event-click' ? 'Click' : 'Note',
    defaultConfig: { disableBlock: false },
  } as unknown as BlockTemplate),
  isKnownBlockType: value => typeof value === 'string' && knownTypes.has(value),
  normalizeNodeConfigForType: (_type: RpaBlockType, config: WorkflowNodeConfig) => config,
  stringifyWorkflowDefinition: (definition: WorkflowDefinition) => JSON.stringify(definition),
}

describe('Automa workflow import compatibility', () => {
  it('normalizes current drawflow nodes, edges, variables, and metadata', () => {
    const definition = automaWorkflowDefinitionFromRecord({
      id: 'automa-1',
      globalData: '{"token":7}',
      drawflow: {
        nodes: [
          { id: 'n1', label: 'new-tab', position: { x: 10, y: 20 }, data: { url: 'https://example.com' } },
          { id: 'n2', label: 'click-element', position: { x: 30, y: 40 }, data: { selector: '#buy' } },
        ],
        edges: [{ source: 'n1', target: 'n2', sourceHandle: 'n1-output-2' }],
      },
    }, dependencies)

    expect(definition.nodes).toMatchObject([
      { id: 'n1', type: 'new-tab', label: 'New tab', x: 10, y: 20, config: { url: 'https://example.com' } },
      { id: 'n2', type: 'event-click', label: 'Click', x: 30, y: 40, config: { selector: '#buy' } },
    ])
    expect(definition.edges).toMatchObject([{ source: 'n1', target: 'n2', edgeType: 'fallback', label: 'Fallback' }])
    expect(definition.variables).toEqual({ token: '7' })
    expect(definition.settings).toMatchObject({ automaImportSource: 'automa-json', automaId: 'automa-1' })
  })

  it('preserves unsupported nodes and legacy Home drawflow connections', () => {
    const definition = automaWorkflowDefinitionFromRecord({
      drawflow: {
        Home: {
          data: {
            a: {
              id: 'a',
              name: 'UnknownWidget',
              pos_x: 5,
              pos_y: 6,
              data: { custom: true },
              outputs: { output_2: { connections: [{ node: 'b', input: 'input_1' }] } },
            },
            b: { id: 'b', name: 'new-tab', pos_x: 7, pos_y: 8, data: {}, outputs: {} },
          },
        },
      },
    }, dependencies)

    expect(definition.nodes[0]).toMatchObject({ type: 'note', label: '未兼容: UnknownWidget' })
    expect(definition.nodes[0].config).toMatchObject({ automaUnsupported: true, automaOriginalData: { custom: true, automaLegacyBlockKey: 'a' } })
    expect(definition.edges[0]).toMatchObject({ source: 'a', target: 'b', edgeType: 'fallback', label: 'Fallback' })
  })

  it('keeps legacy aliases and Automa import JSON shape', () => {
    expect(normalizeLegacyBlockType('browser.openUrl')).toBe('new-tab')
    const imported = normalizeAutomaWorkflowImportItem({
      id: 'source-id',
      name: 'Imported',
      description: 'From Automa',
      drawflow: { nodes: [{ id: 'n1', label: 'new-tab', data: {} }], edges: [] },
    }, dependencies)

    expect(imported).toMatchObject({
      sourceWorkflowId: 'source-id',
      name: 'Imported',
      remark: 'From Automa\n\n来源: Automa JSON',
    })
    expect(JSON.parse(imported.definitionJson)).toMatchObject({ schemaVersion: 1, nodes: [{ type: 'new-tab' }] })
  })
})
