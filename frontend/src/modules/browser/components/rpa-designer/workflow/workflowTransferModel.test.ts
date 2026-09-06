import { describe, expect, it } from 'vitest'
import type { ProtoRpaWorkflow } from '../../../../../shared/backend/client'
import type { BlockTemplate } from '../canvas/types'
import type { DesignerPackageType } from '../packages/types'
import type { WorkflowDefinition } from '../model/types'
import { createWorkflowTransferModel, type WorkflowTransferModelDependencies } from './workflowTransferModel'

function parseDefinition(value: string): WorkflowDefinition {
  const raw = JSON.parse(value || '{}') as Partial<WorkflowDefinition>
  return {
    schemaVersion: Number(raw.schemaVersion) || 1,
    nodes: Array.isArray(raw.nodes) ? raw.nodes : [],
    edges: Array.isArray(raw.edges) ? raw.edges : [],
    variables: raw.variables || {},
    settings: raw.settings || {},
  }
}

function stringifyDefinition(definition: WorkflowDefinition): string {
  return JSON.stringify({
    schemaVersion: 1,
    nodes: definition.nodes,
    edges: definition.edges,
    variables: definition.variables || {},
    settings: definition.settings || {},
  })
}

const dependencies: WorkflowTransferModelDependencies = {
  blockTemplateFor: type => ({ type, label: type, defaultConfig: {} } as BlockTemplate),
  designerPackageMetaFromDefinition: () => ({ version: '1.0.0', dependencies: [], reuseScope: 'current-workflow' }),
  isKnownBlockType: value => typeof value === 'string' && ['new-tab', 'note'].includes(value),
  normalizeDesignerPackageImportItem: value => {
    const record = value as Record<string, unknown>
    return {
      sourcePackageId: String(record.packageId || ''),
      name: String(record.name || '导入包'),
      description: String(record.description || ''),
      packageType: 'workflow-fragment',
      packageMeta: { version: '1.0.0', dependencies: [], reuseScope: 'current-workflow' },
      definitionJson: String(record.definitionJson || '{}'),
    }
  },
  normalizeDesignerPackageType: value => (['workflow-fragment', 'blocks-group', 'block-package'].includes(value) ? value : 'workflow-fragment') as DesignerPackageType,
  normalizeNodeConfigForType: (_type, config) => config,
  parseWorkflowDefinition: parseDefinition,
  stringifyWorkflowDefinition: stringifyDefinition,
}

const model = createWorkflowTransferModel(dependencies)

function workflow(overrides: Partial<ProtoRpaWorkflow> = {}): ProtoRpaWorkflow {
  return {
    workflowId: 'workflow-1',
    name: 'Workflow',
    remark: 'Remark',
    definitionJson: '{"schemaVersion":1,"nodes":[],"edges":[],"variables":{},"settings":{}}',
    createdAt: '2026-01-01T00:00:00.000Z',
    updatedAt: '2026-01-02T00:00:00.000Z',
    revision: 0,
    ...overrides,
  }
}

describe('workflow transfer model', () => {
  it('preserves workflow export JSON fields and bundle summary shape', () => {
    const payload = model.designerWorkflowExportPayload([workflow()], 'trace-rpa-designer-workflow')
    expect(payload).toMatchObject({
      schemaVersion: 1,
      kind: 'trace-rpa-designer-workflow',
      workflow: {
        workflowId: 'workflow-1',
        name: 'Workflow',
        remark: 'Remark',
        definition: { schemaVersion: 1, nodes: [], edges: [], variables: {}, settings: {} },
      },
    })
    expect(payload.exportedAt).toEqual(expect.any(String))
    if (!('workflow' in payload)) throw new Error('expected single-workflow export payload')

    const bundle = model.designerBundleExportPayload([{
      workflow: payload.workflow,
      packages: [{}],
      plans: [{}, {}],
      versions: [{}, {}, {}],
      storage: null,
      settings: {},
    } as never])
    expect(bundle.summary).toEqual({ workflowCount: 1, packageCount: 1, planCount: 2, versionCount: 3, storageCount: 0, settingsCount: 1 })
  })

  it('normalizes nested Trace imports and bundle fallbacks', () => {
    const imports = model.designerWorkflowsFromImportFile({
      workflows: JSON.stringify({
        parent: {
          workflowId: 'parent-id',
          name: 'Parent',
          definition: { nodes: [], edges: [] },
          includedWorkflows: {
            child: { workflowId: 'child-id', name: 'Child', definitionJson: '{"nodes":[],"edges":[]}' },
          },
        },
      }),
    })
    expect(imports.map(item => item.name)).toEqual(['Child', 'Parent'])
    expect(imports.every(item => JSON.parse(item.definitionJson).schemaVersion === 1)).toBe(true)

    const [bundle] = model.designerBundleFromImportFile({
      kind: 'trace-rpa-designer-bundle',
      workflows: [{
        workflow: { workflowId: 'source', name: 'Bundle', definitionJson: '{"nodes":[],"edges":[]}' },
        packages: [{ packageId: 'package-source', name: 'Package', definitionJson: '{}' }],
        storage: { storageJson: '{"variables":{"token":1}}' },
        settings: { settingsJson: '{"importConflictMode":"skip"}' },
      }],
    })
    expect(bundle).toMatchObject({ sourceWorkflowId: 'source', name: 'Bundle', packages: [{ sourcePackageId: 'package-source' }] })
    expect(bundle.storage).toMatchObject({ variables: { token: 1 } })
    expect(bundle.settings).toEqual({ importConflictMode: 'skip' })
  })

  it('remaps references recursively while preserving invalid JSON fallback', () => {
    const value = { 'workflow-old': ['workflow-old/package-old', { ref: 'package-old' }] }
    expect(model.remapDesignerValueReferences(value, { 'workflow-old': 'workflow-new' }, { 'package-old': 'package-new' })).toEqual({
      'workflow-new': ['workflow-new/package-new', { ref: 'package-new' }],
    })
    expect(model.remapDesignerJsonReferences('{broken', { old: 'new' }, {})).toBe('{broken')
    expect(model.remapDesignerReferenceString('old/old', { old: 'new' }, {})).toBe('new/new')
  })

  it('preserves name, conflict, version, and workflow upsert rules', () => {
    expect(model.uniqueDesignerWorkflowName('Orders', new Set(['Orders', 'Orders 导入']))).toBe('Orders 导入 2')
    expect(model.normalizeWorkflowImportConflictMode('overwrite')).toBe('overwrite')
    expect(model.normalizeWorkflowImportConflictMode('unknown')).toBe('uniquify')
    expect(model.normalizeDesignerWorkflowVersionStatus('restored')).toBe('restored')
    expect(model.normalizeDesignerWorkflowVersionStatus('unknown')).toBe('draft')

    const merged = model.upsertRpaWorkflow(
      [workflow({ workflowId: 'old', updatedAt: '2026-01-01T00:00:00.000Z' })],
      workflow({ workflowId: 'new', updatedAt: '2026-02-01T00:00:00.000Z' }),
    )
    expect(merged.map(item => item.workflowId)).toEqual(['new', 'old'])
  })
})
