import { act, renderHook } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import {
  createRpaWorkflow,
  listRpaDesignerPackages,
  listRpaDesignerPlans,
  saveRpaDesignerPackage,
  saveRpaDesignerPlan,
  saveRpaDesignerSettings,
  saveRpaDesignerStorageSnapshot,
  saveRpaDesignerWorkflowVersion,
  updateRpaWorkflow,
  type ProtoRpaDesignerPackage,
  type ProtoRpaWorkflow,
} from '../../../../../shared/backend/client'
import { downloadJsonFile } from '../model/download'
import type { WorkflowDefinition } from '../model/types'
import { designerSettingsDefaults } from '../settings/settingsModel'
import { useDesignerWorkflowTransfer } from './useDesignerWorkflowTransfer'

vi.mock('../../../../../shared/backend/client', async importOriginal => ({
  ...await importOriginal<typeof import('../../../../../shared/backend/client')>(),
  createRpaWorkflow: vi.fn(),
  getRpaDesignerSettings: vi.fn(),
  getRpaDesignerStorageSnapshot: vi.fn(),
  listRpaDesignerPackages: vi.fn(),
  listRpaDesignerPlans: vi.fn(),
  listRpaDesignerWorkflowVersions: vi.fn(),
  saveRpaDesignerPackage: vi.fn(),
  saveRpaDesignerPlan: vi.fn(),
  saveRpaDesignerSettings: vi.fn(),
  saveRpaDesignerStorageSnapshot: vi.fn(),
  saveRpaDesignerWorkflowVersion: vi.fn(),
  updateRpaWorkflow: vi.fn(),
}))

vi.mock('../../../../../shared/components', async importOriginal => ({
  ...await importOriginal<typeof import('../../../../../shared/components')>(),
  toast: {
    success: vi.fn(),
    warning: vi.fn(),
    error: vi.fn(),
    info: vi.fn(),
  },
}))

vi.mock('../model/download', async importOriginal => ({
  ...await importOriginal<typeof import('../model/download')>(),
  downloadJsonFile: vi.fn(),
}))

const definition: WorkflowDefinition = {
  schemaVersion: 1,
  nodes: [{ id: 'node-current', type: 'delay', label: 'Current', x: 0, y: 0, config: { time: 100 } }],
  edges: [],
  variables: {},
  settings: {},
}

function workflow(overrides: Partial<ProtoRpaWorkflow> = {}): ProtoRpaWorkflow {
  return {
    workflowId: 'workflow-1',
    name: 'Workflow 1',
    remark: 'Remark',
    definitionJson: JSON.stringify({ ...definition, nodes: [] }),
    createdAt: '2026-08-30T00:00:00.000Z',
    updatedAt: '2026-08-30T00:00:00.000Z',
    revision: 0,
    ...overrides,
  }
}

function fileWithJson(value: unknown): File {
  return { text: async () => JSON.stringify(value) } as File
}

function renderTransfer(settings = designerSettingsDefaults) {
  const currentWorkflow = workflow()
  const setWorkflows = vi.fn()
  const setActionBusy = vi.fn()
  const onOpenWorkflow = vi.fn()
  const hook = renderHook(() => useDesignerWorkflowTransfer({
    workflows: [currentWorkflow],
    setWorkflows,
    activeWorkflow: currentWorkflow,
    definition,
    designerSettings: settings,
    setActionBusy,
    onOpenWorkflow,
  }))
  return { ...hook, setWorkflows, setActionBusy, onOpenWorkflow }
}

describe('useDesignerWorkflowTransfer', () => {
  beforeEach(() => {
    vi.mocked(createRpaWorkflow).mockReset()
    vi.mocked(updateRpaWorkflow).mockReset()
    vi.mocked(listRpaDesignerPackages).mockReset().mockResolvedValue([])
    vi.mocked(listRpaDesignerPlans).mockReset().mockResolvedValue([])
    vi.mocked(saveRpaDesignerPackage).mockReset()
    vi.mocked(saveRpaDesignerPlan).mockReset()
    vi.mocked(saveRpaDesignerSettings).mockReset()
    vi.mocked(saveRpaDesignerStorageSnapshot).mockReset()
    vi.mocked(saveRpaDesignerWorkflowVersion).mockReset()
    vi.mocked(downloadJsonFile).mockReset()
  })

  it('exports unsaved active-workflow definition state', () => {
    const { result } = renderTransfer()

    act(() => result.current.exportWorkflow(workflow()))

    expect(downloadJsonFile).toHaveBeenCalledWith(
      'trace-rpa-workflow-Workflow 1.json',
      expect.objectContaining({
        workflow: expect.objectContaining({
          workflowId: 'workflow-1',
          definitionJson: JSON.stringify(definition),
          definition: expect.objectContaining({ nodes: [expect.objectContaining({ id: 'node-current' })] }),
        }),
      }),
    )
  })

  it('imports unique workflows, updates catalog state, and opens the first result', async () => {
    const created = workflow({ workflowId: 'workflow-imported', name: 'Imported' })
    vi.mocked(createRpaWorkflow).mockResolvedValue(created)
    const { result, setWorkflows, setActionBusy, onOpenWorkflow } = renderTransfer()

    await act(async () => result.current.importWorkflowsFile(fileWithJson({
      workflow: {
        name: 'Imported',
        remark: 'Imported remark',
        definitionJson: JSON.stringify(definition),
      },
    })))

    expect(createRpaWorkflow).toHaveBeenCalledWith(expect.objectContaining({ name: 'Imported' }))
    const catalogUpdater = setWorkflows.mock.calls[0][0] as (current: ProtoRpaWorkflow[]) => ProtoRpaWorkflow[]
    expect(catalogUpdater([workflow()]).map(item => item.workflowId)).toContain('workflow-imported')
    expect(onOpenWorkflow).toHaveBeenCalledWith('workflow-imported')
    expect(setActionBusy.mock.calls).toEqual([['workflow-import'], ['']])
  })

  it('imports bundles in remap-safe workflow, package, resource, and version order', async () => {
    const workflowA = workflow({ workflowId: 'workflow-new-a', name: 'A' })
    const workflowB = workflow({ workflowId: 'workflow-new-b', name: 'B' })
    vi.mocked(createRpaWorkflow)
      .mockResolvedValueOnce(workflowA)
      .mockResolvedValueOnce(workflowB)
    vi.mocked(updateRpaWorkflow).mockImplementation(async workflowId => workflowId === 'workflow-new-a' ? workflowA : workflowB)
    vi.mocked(saveRpaDesignerPackage).mockImplementation(async input => ({
      packageId: input.packageId || (input.name === 'Package A' ? 'package-new-a' : 'package-new-b'),
      workflowId: input.workflowId,
      name: input.name,
      description: input.description || '',
      packageType: input.packageType || 'workflow-fragment',
      definitionJson: input.definitionJson,
      nodeCount: 0,
      edgeCount: 0,
      createdAt: '2026-08-30T00:00:00.000Z',
      updatedAt: '2026-08-30T00:00:00.000Z',
    } as ProtoRpaDesignerPackage))
    vi.mocked(saveRpaDesignerWorkflowVersion)
      .mockResolvedValueOnce({ versionId: 'version-new-1' } as never)
      .mockResolvedValueOnce({ versionId: 'version-new-2' } as never)
    const { result, setWorkflows, onOpenWorkflow } = renderTransfer()

    await act(async () => result.current.importDesignerBundleFile(fileWithJson({
      kind: 'trace-rpa-designer-bundle',
      workflows: [
        {
          workflow: {
            workflowId: 'workflow-old-a',
            name: 'A',
            definitionJson: JSON.stringify({
              ...definition,
              nodes: [{
                ...definition.nodes[0],
                config: { ...definition.nodes[0].config, linkedWorkflow: 'workflow-old-b', linkedPackage: 'package-old-b' },
              }],
            }),
          },
          packages: [{
            packageId: 'package-old-a',
            name: 'Package A',
            definitionJson: JSON.stringify({ ...definition, refs: ['workflow-old-b', 'package-old-b'] }),
          }],
          plans: [{ name: 'Plan A', trigger: { workflowId: 'workflow-old-b', packageId: 'package-old-b' } }],
          storage: { storage: { variables: { linked: 'workflow-old-b/package-old-b' } } },
          settings: { settings: { linked: 'workflow-old-b/package-old-b' } },
          versions: [
            { versionId: 'version-old-2', versionNo: 2, name: 'V2', sourceVersionId: 'version-old-1', definitionJson: JSON.stringify(definition) },
            { versionId: 'version-old-1', versionNo: 1, name: 'V1', definitionJson: JSON.stringify(definition) },
          ],
        },
        {
          workflow: { workflowId: 'workflow-old-b', name: 'B', definitionJson: JSON.stringify(definition) },
          packages: [{ packageId: 'package-old-b', name: 'Package B', definitionJson: JSON.stringify(definition) }],
        },
      ],
    })))

    const rewrittenPackageA = vi.mocked(saveRpaDesignerPackage).mock.calls.find(([input]) => input.packageId === 'package-new-a')?.[0]
    expect(rewrittenPackageA?.definitionJson).toContain('workflow-new-b')
    expect(rewrittenPackageA?.definitionJson).toContain('package-new-b')
    expect(updateRpaWorkflow).toHaveBeenCalledWith('workflow-new-a', expect.objectContaining({
      definitionJson: expect.stringContaining('workflow-new-b'),
    }))
    expect(updateRpaWorkflow).toHaveBeenCalledWith('workflow-new-a', expect.objectContaining({
      definitionJson: expect.stringContaining('package-new-b'),
    }))
    expect(saveRpaDesignerPlan).toHaveBeenCalledWith(expect.objectContaining({
      trigger: { workflowId: 'workflow-new-b', packageId: 'package-new-b' },
    }))
    expect(saveRpaDesignerStorageSnapshot).toHaveBeenCalledWith('workflow-new-a', expect.objectContaining({ variables: { linked: 'workflow-new-b/package-new-b' } }), 'import')
    expect(saveRpaDesignerSettings).toHaveBeenCalledWith('workflow-new-a', expect.objectContaining({ linked: 'workflow-new-b/package-new-b' }))
    expect(saveRpaDesignerWorkflowVersion).toHaveBeenNthCalledWith(2, expect.objectContaining({ sourceVersionId: 'version-new-1' }))
    expect(setWorkflows).toHaveBeenCalled()
    expect(onOpenWorkflow).toHaveBeenCalledWith('workflow-new-a')
  })
})
