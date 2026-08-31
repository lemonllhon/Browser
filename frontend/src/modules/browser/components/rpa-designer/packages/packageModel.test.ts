import { describe, expect, it } from 'vitest'
import type { ProtoRpaDesignerPackage } from '../../../../../shared/ipc/rpaDesigner'
import type { WorkflowDefinition } from '../model/types'
import {
  definitionJsonWithDesignerPackageMeta,
  designerPackageExportPayload,
  designerPackageMetaFromDefinition,
  designerPackagesFromImportFile,
  normalizeDesignerPackageType,
  uniqueDesignerPackageName,
} from './packageModel'

const definition: WorkflowDefinition = {
  schemaVersion: 1,
  nodes: [],
  edges: [],
  variables: {},
  settings: {},
}

function packageItem(): ProtoRpaDesignerPackage {
  return {
    packageId: 'package-1',
    workflowId: 'workflow-1',
    name: 'Package 1',
    description: 'Description',
    packageType: 'workflow-fragment',
    definitionJson: JSON.stringify({ ...definition, packageMeta: { version: '2.0.0', dependencies: ['base'], reuseScope: 'export-import' } }),
    nodeCount: 0,
    edgeCount: 0,
    createdAt: '2026-08-30T00:00:00.000Z',
    updatedAt: '2026-08-30T00:00:00.000Z',
  }
}

describe('designer package model', () => {
  it('normalizes package types and metadata defaults', () => {
    expect(normalizeDesignerPackageType('blocks-group')).toBe('blocks-group')
    expect(normalizeDesignerPackageType('unknown')).toBe('workflow-fragment')
    expect(designerPackageMetaFromDefinition('{broken')).toEqual({
      version: '1.0.0',
      dependencies: [],
      reuseScope: 'current-workflow',
    })
    expect(designerPackageMetaFromDefinition(packageItem().definitionJson)).toEqual({
      version: '2.0.0',
      dependencies: ['base'],
      reuseScope: 'export-import',
    })
  })

  it('writes metadata without changing workflow content', () => {
    const result = JSON.parse(definitionJsonWithDesignerPackageMeta(
      JSON.stringify({ ...definition, custom: { keep: true } }),
      { version: '3.0.0', dependencies: ['one'], reuseScope: 'export-import', updatedAt: 'fixed' },
      value => JSON.parse(value) as WorkflowDefinition,
    )) as Record<string, unknown>

    expect(result).toMatchObject({
      schemaVersion: 1,
      nodes: [],
      custom: { keep: true },
      packageMeta: { version: '3.0.0', dependencies: ['one'], reuseScope: 'export-import', updatedAt: 'fixed' },
    })
  })

  it('normalizes import envelopes and rejects invalid definitions', () => {
    expect(designerPackagesFromImportFile({ packages: [packageItem()] })).toEqual([
      expect.objectContaining({ sourcePackageId: 'package-1', name: 'Package 1', packageType: 'workflow-fragment' }),
    ])
    expect(() => designerPackagesFromImportFile({ name: 'Broken', definitionJson: '[]' })).toThrow('definitionJson 必须是对象 JSON')
    expect(uniqueDesignerPackageName('Package', new Set(['Package', 'Package 导入']))).toBe('Package 导入 2')
  })

  it('preserves package export envelope and metadata', () => {
    const payload = designerPackageExportPayload('workflow-1', [packageItem()], 'trace-rpa-designer-package')
    expect(payload).toMatchObject({
      schemaVersion: 1,
      kind: 'trace-rpa-designer-package',
      workflowId: 'workflow-1',
      package: {
        packageId: 'package-1',
        packageMeta: { version: '2.0.0', dependencies: ['base'], reuseScope: 'export-import' },
      },
    })
  })
})
