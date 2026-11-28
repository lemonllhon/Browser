import { act, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { RpaDesignerPage } from './RpaDesignerPage'

const definition = {
  schemaVersion: 1,
  nodes: [{ id: 'generated', type: 'delay', x: 200, y: 0, label: 'Delay', config: { time: 100 } }],
  edges: [], variables: {}, settings: {},
}
const workflow = { workflowId: 'workflow', name: 'Test workflow', definitionJson: JSON.stringify(definition) }
const segment = { admissionId: 'draft', firstNodeId: 'generated', lastNodeIds: ['generated'], nodeIds: ['generated'], continuationRequired: false, definition }
const run = { runId: 'trial', status: 'success', startNodeId: 'generated', steps: [], runMode: 'from-node', durationMs: 0 }
const verify = vi.fn()
const continueGeneration = vi.fn()
const runTrial = vi.fn()
const previewFailure = vi.fn()
const startRepair = vi.fn()

vi.mock('../stores/browserSharedDataStore', () => ({
  useBrowserSharedData: () => ({ profiles: [{ profileId: 'profile' }], loading: {} }),
}))
vi.mock('../components/rpa-designer/hooks/useDesignerWorkflowController', () => ({
  useDesignerWorkflowController: () => ({
    activeWorkflow: workflow, workflows: [workflow], designerSettings: { defaultProfileId: 'profile' },
    loadSettings: vi.fn(), loadWorkflowVersions: vi.fn(), workflowVersions: [],
  }),
}))
vi.mock('../components/rpa-designer/hooks/useDesignerRecorder', () => ({ useDesignerRecorder: () => ({}) }))
vi.mock('../components/rpa-designer/workflow/WorkflowsPanel', () => ({ WorkflowsPanel: () => null }))
vi.mock('../components/rpa-designer/logs/ParameterPromptDialog', () => ({ ParameterPromptDialog: () => null }))
vi.mock('../rpa-assistant/RpaAssistantDock', () => ({
  RpaAssistantDock: ({ onTrialRun, onOpenRun }: { onTrialRun: () => void; onOpenRun: (id: string) => void }) => <>
    <button onClick={onTrialRun}>Assistant trial</button>
    <button onClick={() => onOpenRun('history')}>Open run history</button>
  </>,
}))
vi.mock('../rpa-assistant/useRpaAssistant', () => ({
  useRpaAssistant: () => ({
    state: { open: true, status: 'applied', requestId: 'request' },
    lastGeneratedSegment: segment, verifyAfterRun: verify, continueAfterNavigation: continueGeneration,
  }),
}))
vi.mock('../rpa-assistant/useRpaRepair', () => ({
  useRpaRepair: () => ({ state: {}, previewFailure, start: startRepair }),
}))
vi.mock('../rpa/useRpaDesignerTrialRun', () => ({
  useRpaDesignerTrialRun: () => ({ run: runTrial, approval: null }),
}))
vi.mock('../../../shared/backend/client', async importOriginal => ({
  ...await importOriginal<typeof import('../../../shared/backend/client')>(),
  onRpaDesignerRunEvent: () => () => {},
  listRpaDesignerRunHistory: async () => [],
  getRpaDesignerStorageSnapshot: async () => null,
  getRpaDesignerRunHistory: async () => ({ ...run, runId: 'history' }),
}))

async function openDesigner() {
  render(<MemoryRouter initialEntries={['/designer/workflow']} future={{ v7_startTransition: true, v7_relativeSplatPath: true }}><Routes>
    <Route path="/designer/:workflowId" element={<RpaDesignerPage />} />
  </Routes></MemoryRouter>)
  await screen.findByText('Assistant trial')
}

describe('designer assistant trial', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    segment.continuationRequired = false
    runTrial.mockResolvedValue(run)
  })

  it('only verifies an explicitly requested assistant trial, even when manual and historical runs start at the generated node', async () => {
    await openDesigner()
    await act(async () => { fireEvent.click(screen.getByRole('button', { name: '从当前节点' })) })
    expect(runTrial).toHaveBeenCalledWith(expect.objectContaining({ startNodeId: 'generated' }))
    expect(verify).not.toHaveBeenCalled()
    fireEvent.click(screen.getByText('Open run history'))
    await screen.findByText('步骤日志', {}, { timeout: 4000 })
    expect(verify).not.toHaveBeenCalled()
    fireEvent.click(screen.getByTitle('工作流：流程编排和调试入口'))
    fireEvent.click(await screen.findByText('Assistant trial'))
    await waitFor(() => expect(verify).toHaveBeenCalledWith(['generated']))
    expect(continueGeneration).not.toHaveBeenCalled()
  })

  it('continues a navigation segment only after its assistant trial succeeds', async () => {
    segment.continuationRequired = true
    await openDesigner()
    fireEvent.click(screen.getByText('Assistant trial'))
    await waitFor(() => expect(continueGeneration).toHaveBeenCalledWith(['generated']))
    expect(verify).not.toHaveBeenCalled()
  })

  it('opens the failed step log where the user can request an AI repair', async () => {
    const step = { stepId: 'step', nodeId: 'generated', nodeType: 'event-click', status: 'failed', error: 'Element missing' }
    runTrial.mockResolvedValue({ ...run, status: 'failed', steps: [step] })
    await openDesigner()
    fireEvent.click(screen.getByText('Assistant trial'))
    const repair = await screen.findByRole('button', { name: 'AI 修复' })
    expect(verify).not.toHaveBeenCalled()
    expect(continueGeneration).not.toHaveBeenCalled()
    expect(previewFailure).not.toHaveBeenCalled()
    expect(startRepair).not.toHaveBeenCalled()
    fireEvent.click(repair)
    expect(previewFailure).toHaveBeenCalledWith(expect.objectContaining({ runId: 'trial' }), step)
  })
})
