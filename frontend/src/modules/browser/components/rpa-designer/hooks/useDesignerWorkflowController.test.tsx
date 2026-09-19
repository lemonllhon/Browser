import { act, renderHook, waitFor } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import {
  createRpaWorkflow,
  deleteRpaDesignerWorkflowVersion,
  deleteRpaWorkflow,
  getRpaDesignerSettings,
  listRpaDesignerWorkflowVersions,
  listRpaWorkflows,
  restoreRpaDesignerWorkflowVersion,
  saveRpaDesignerWorkflowVersion,
  updateRpaWorkflow,
  type ProtoRpaDesignerWorkflowVersionItem,
  type ProtoRpaWorkflow,
} from '../../../../../shared/backend/client'
import type { WorkflowDefinition } from '../model/types'
import { toast } from '../../../../../shared/components'
import { useDesignerWorkflowController } from './useDesignerWorkflowController'

vi.mock('../../../../../shared/backend/client', () => ({
  createRpaWorkflow: vi.fn(),
  deleteRpaDesignerWorkflowVersion: vi.fn(),
  deleteRpaWorkflow: vi.fn(),
  getRpaDesignerSettings: vi.fn(),
  listRpaDesignerWorkflowVersions: vi.fn(),
  listRpaWorkflows: vi.fn(),
  restoreRpaDesignerWorkflowVersion: vi.fn(),
  saveRpaDesignerWorkflowVersion: vi.fn(),
  updateRpaWorkflow: vi.fn(),
}))

vi.mock('../../../../../shared/components', () => ({
  toast: {
    success: vi.fn(),
    warning: vi.fn(),
    error: vi.fn(),
    info: vi.fn(),
  },
}))

const definition: WorkflowDefinition = {
  schemaVersion: 1,
  nodes: [{ id: 'node-1', type: 'delay', label: 'Delay', x: 0, y: 0, config: { time: 100 } }],
  edges: [],
  variables: {},
  settings: {},
}

function workflow(overrides: Partial<ProtoRpaWorkflow> = {}): ProtoRpaWorkflow {
  return {
    workflowId: 'workflow-1',
    name: 'Workflow 1',
    remark: 'Remark',
    definitionJson: JSON.stringify(definition),
    createdAt: '2026-08-30T00:00:00.000Z',
    updatedAt: '2026-08-30T00:00:00.000Z',
    revision: 3,
    ...overrides,
  }
}

function version(overrides: Partial<ProtoRpaDesignerWorkflowVersionItem> = {}): ProtoRpaDesignerWorkflowVersionItem {
  return {
    versionId: 'version-1',
    workflowId: 'workflow-1',
    versionNo: 1,
    name: 'Version 1',
    remark: '',
    status: 'draft',
    definitionJson: JSON.stringify(definition),
    sourceVersionId: '',
    nodeCount: 1,
    edgeCount: 0,
    definitionSize: 100,
    createdAt: '2026-08-30T00:00:00.000Z',
    ...overrides,
  }
}

function renderController() {
  const setSaveStatus = vi.fn()
  const setActionBusy = vi.fn()
  const onActiveWorkflowDeleted = vi.fn()
  const onDefinitionRestored = vi.fn()
  const hook = renderHook(() => useDesignerWorkflowController({
    routeWorkflowId: 'workflow-1',
    definition,
    stringifyDefinition: JSON.stringify,
    setSaveStatus,
    setActionBusy,
    onActiveWorkflowDeleted,
    onDefinitionRestored,
  }))
  return { ...hook, setSaveStatus, setActionBusy, onActiveWorkflowDeleted, onDefinitionRestored }
}

describe('useDesignerWorkflowController', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    vi.mocked(listRpaWorkflows).mockReset().mockResolvedValue([workflow()])
    vi.mocked(getRpaDesignerSettings).mockReset().mockResolvedValue({
      workflowId: 'workflow-1',
      settings: { importConflictMode: 'skip', storageVersionRetention: 12 },
      updatedAt: '2026-08-30T00:00:00.000Z',
    })
    vi.mocked(listRpaDesignerWorkflowVersions).mockReset().mockResolvedValue([version()])
    vi.mocked(updateRpaWorkflow).mockReset().mockResolvedValue(workflow())
    vi.mocked(saveRpaDesignerWorkflowVersion).mockReset().mockResolvedValue(version())
    vi.mocked(restoreRpaDesignerWorkflowVersion).mockReset()
    vi.mocked(createRpaWorkflow).mockReset().mockResolvedValue(workflow({ workflowId: 'workflow-copy' }))
    vi.mocked(deleteRpaDesignerWorkflowVersion).mockReset().mockResolvedValue(true)
    vi.mocked(deleteRpaWorkflow).mockReset().mockResolvedValue(true)
    vi.spyOn(window, 'confirm').mockReturnValue(true)
  })

  it('loads workflow catalog, settings, and versions', async () => {
    const { result } = renderController()
    await waitFor(() => expect(result.current.activeWorkflow?.workflowId).toBe('workflow-1'))

    await act(async () => {
      await result.current.loadSettings('workflow-1')
      await result.current.loadWorkflowVersions('workflow-1')
    })

    expect(result.current.designerSettings.importConflictMode).toBe('skip')
    expect(result.current.designerSettings.storageVersionRetention).toBe(12)
    expect(result.current.workflowVersions.map(item => item.versionId)).toEqual(['version-1'])
  })

  it('publishes the current definition and updates save state', async () => {
    const { result, setSaveStatus, setActionBusy } = renderController()
    await waitFor(() => expect(result.current.activeWorkflow).not.toBeNull())

    await act(async () => result.current.saveWorkflowVersion('published'))

    expect(updateRpaWorkflow).toHaveBeenCalledWith('workflow-1', expect.objectContaining({ definitionJson: JSON.stringify(definition) }))
    expect(saveRpaDesignerWorkflowVersion).toHaveBeenCalledWith(expect.objectContaining({ workflowId: 'workflow-1', status: 'published' }))
    expect(setSaveStatus).toHaveBeenCalledWith('saved')
    expect(setActionBusy).toHaveBeenLastCalledWith('')
  })

  it('uses the loaded revision and the returned revision for successive saves', async () => {
    vi.mocked(updateRpaWorkflow)
      .mockResolvedValueOnce(workflow({ revision: 4 }))
      .mockResolvedValueOnce(workflow({ revision: 5 }))
    const { result, setSaveStatus } = renderController()
    await waitFor(() => expect(result.current.activeWorkflow?.revision).toBe(3))

    await act(async () => result.current.saveWorkflow())
    expect(updateRpaWorkflow).toHaveBeenNthCalledWith(1, 'workflow-1', expect.objectContaining({
      expectedRevision: 3,
      definitionJson: JSON.stringify(definition),
    }))
    expect(result.current.activeWorkflow?.revision).toBe(4)

    await act(async () => result.current.saveWorkflow())
    expect(updateRpaWorkflow).toHaveBeenNthCalledWith(2, 'workflow-1', expect.objectContaining({ expectedRevision: 4 }))
    expect(result.current.activeWorkflow?.revision).toBe(5)
    expect(setSaveStatus).toHaveBeenLastCalledWith('saved')
  })

  it('keeps unsaved edits after a real conflict without reloading or retrying over another session', async () => {
    const conflict = '保存冲突：工作流已被其他会话修改（当前版本4，本地版本3），请刷新后重试'
    vi.mocked(updateRpaWorkflow).mockRejectedValueOnce(new Error(conflict))
    const { result, setSaveStatus, setActionBusy, onDefinitionRestored } = renderController()
    await waitFor(() => expect(result.current.activeWorkflow?.revision).toBe(3))
    const originalWorkflow = result.current.activeWorkflow

    await act(async () => result.current.saveWorkflow())

    expect(updateRpaWorkflow).toHaveBeenCalledTimes(1)
    expect(listRpaWorkflows).toHaveBeenCalledTimes(1)
    expect(result.current.activeWorkflow).toBe(originalWorkflow)
    expect(onDefinitionRestored).not.toHaveBeenCalled()
    expect(setSaveStatus).toHaveBeenLastCalledWith('dirty')
    expect(setActionBusy).toHaveBeenLastCalledWith('')
    expect(toast.error).toHaveBeenCalledWith(conflict)
  })

  it('restores definitions and deletes the active workflow through page callbacks', async () => {
    const restored = workflow({ definitionJson: JSON.stringify({ ...definition, nodes: [{ ...definition.nodes[0], id: 'restored' }] }) })
    vi.mocked(restoreRpaDesignerWorkflowVersion).mockResolvedValue({ workflow: restored, version: version({ status: 'restored' }) })
    const { result, onDefinitionRestored, onActiveWorkflowDeleted } = renderController()
    await waitFor(() => expect(result.current.activeWorkflow).not.toBeNull())

    await act(async () => result.current.restoreWorkflowVersion(version()))
    expect(onDefinitionRestored).toHaveBeenCalledWith(expect.objectContaining({ nodes: [expect.objectContaining({ id: 'restored' })] }))

    await act(async () => result.current.deleteWorkflow(workflow()))
    expect(onActiveWorkflowDeleted).toHaveBeenCalled()
    expect(result.current.workflows).toEqual([])
  })
})
