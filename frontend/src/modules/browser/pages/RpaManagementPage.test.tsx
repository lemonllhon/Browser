import { act, render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router-dom'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createRpaTask, getRpaSchedulerSnapshot, listRpaTasks, listRpaWorkflows, runRpaTaskNow, updateRpaTask } from '../../../shared/backend/client'
import { listRpaInstanceTemplates } from '../../../shared/ipc/rpaInstanceTemplates'
import { RpaManagementPage } from './RpaManagementPage'

vi.mock('../../../shared/backend/client', () => ({
  createRpaTask: vi.fn(), deleteRpaTask: vi.fn(), getRpaDesignerRunHistory: vi.fn(), getRpaSchedulerSnapshot: vi.fn(), isProtoIpcAvailable: vi.fn(), listRpaRuns: vi.fn(), listRpaTasks: vi.fn(), listRpaWorkflows: vi.fn(), openRpaDesignerWindow: vi.fn(), runRpaTaskNow: vi.fn(), saveRpaSchedulerPolicy: vi.fn(), setRpaTaskEnabled: vi.fn(), updateRpaTask: vi.fn(),
}))
vi.mock('../../../shared/ipc/rpaInstanceTemplates', async original => ({ ...await original<typeof import('../../../shared/ipc/rpaInstanceTemplates')>(), listRpaInstanceTemplates: vi.fn() }))
vi.mock('../stores/browserSharedDataStore', () => ({
  refreshBrowserSharedData: vi.fn().mockResolvedValue(undefined),
  useBrowserSharedData: () => ({ profiles: [{ profileId: 'existing', profileName: '已有浏览器', running: false }], loading: { profiles: false }, loaded: { profiles: true } }),
}))
const task = { taskId: 'task', taskName: '模板任务', workflowId: 'workflow', remark: '', taskType: 'immediate' as const, startTime: '', status: 'pending' as const, enabled: true, profileIds: [], instanceRunMode: 'sequential' as const, intervalValue: 10, intervalUnit: 'minute' as const, createdAt: '', updatedAt: '', lastRunAt: '', runCount: 0, configJson: '{"instanceTemplateId":"template","aiTakeoverOnFailure":false,"custom":1}' }

beforeEach(() => {
  vi.mocked(listRpaWorkflows).mockResolvedValue([{ workflowId: 'workflow', name: '测试工作流', remark: '', definitionJson: '', createdAt: '', updatedAt: '', revision: 0 }])
  vi.mocked(listRpaTasks).mockResolvedValue([])
  vi.mocked(getRpaSchedulerSnapshot).mockResolvedValue({ policy: { maxConcurrentTasks: 2, maxConcurrentPlans: 2, maxRetryCount: 1, retryBackoffSeconds: 30, missedWindowGraceSeconds: 300, compensateMissedWindows: true, updatedAt: '' }, states: [] })
  vi.mocked(listRpaInstanceTemplates).mockResolvedValue([{ templateId: 'template', name: '美国购物模板', remark: '使用美国环境', profile: {} as never, createdAt: '', updatedAt: '' }, { templateId: 'template-other', name: '日本购物模板', remark: '使用日本环境', profile: {} as never, createdAt: '', updatedAt: '' }])
  vi.mocked(createRpaTask).mockResolvedValue(task)
  vi.mocked(updateRpaTask).mockResolvedValue(task)
  vi.mocked(runRpaTaskNow).mockResolvedValue({ task, run: null })
})
const mount = async () => { await act(async () => { render(<MemoryRouter future={{ v7_startTransition: true, v7_relativeSplatPath: true }}><RpaManagementPage /></MemoryRouter>) }) }
function wrappedUser() {
  const user = userEvent.setup()
  return {
    click: async (...args: Parameters<typeof user.click>) => { await act(async () => { await user.click(...args) }) },
    type: async (...args: Parameters<typeof user.type>) => { await act(async () => { await user.type(...args) }) },
    selectOptions: async (...args: Parameters<typeof user.selectOptions>) => { await act(async () => { await user.selectOptions(...args) }) },
  }
}

describe('RPA instance template binding', () => {
  it('creates a parallel multi-template task without sending previously selected existing instances', async () => {
    const user = wrappedUser()
    await mount()
    await waitFor(() => expect(listRpaInstanceTemplates).toHaveBeenCalled())
    await user.click(screen.getByRole('button', { name: '新建 RPA 任务' }))
    await user.type(screen.getByPlaceholderText('例如：每日订单状态检查'), '每日购物')
    await user.click(screen.getByRole('checkbox'))
    await user.click(within(screen.getByRole('group', { name: '实例绑定来源' })).getByRole('button', { name: '实例模板' }))
    await user.click(screen.getByRole('checkbox', { name: '选择模板 日本购物模板' }))
    await user.click(screen.getByRole('checkbox', { name: '选择模板 美国购物模板' }))
    await user.click(screen.getByRole('button', { name: /并发运行/ }))
    await user.click(screen.getByRole('button', { name: '创建任务' }))
    await waitFor(() => expect(createRpaTask).toHaveBeenCalledTimes(1))
    const input = vi.mocked(createRpaTask).mock.calls[0][0]
    expect(input.profileIds).toEqual([])
    expect(JSON.parse(input.configJson || '{}')).toEqual({ instanceTemplateIds: ['template-other', 'template'] })
    expect(input.instanceRunMode).toBe('parallel')
  })
  it('edits a template task back to an existing instance and preserves other settings', async () => {
    vi.mocked(listRpaTasks).mockResolvedValue([task])
    const user = wrappedUser()
    await mount()
    await user.click(await screen.findByRole('button', { name: '修改' }))
    expect(screen.getByRole('checkbox', { name: '选择模板 美国购物模板' })).toBeChecked()
    expect(screen.getByRole('checkbox', { name: '选择模板 日本购物模板' })).not.toBeChecked()
    await user.click(screen.getByRole('button', { name: '已有实例' }))
    await user.click(screen.getByRole('checkbox'))
    await user.click(screen.getByRole('button', { name: '保存修改' }))
    await waitFor(() => expect(updateRpaTask).toHaveBeenCalledTimes(1))
    const input = vi.mocked(updateRpaTask).mock.calls[0][1]
    expect(input.profileIds).toEqual(['existing'])
    expect(JSON.parse(input.configJson || '{}')).toEqual({ aiTakeoverOnFailure: false, custom: 1 })
  })
  it('runs a persisted template task even when no concrete profiles are bound', async () => {
    vi.mocked(listRpaTasks).mockResolvedValue([{ ...task, configJson: '{"instanceTemplateIds":["template","template-other"]}' }])
    const user = wrappedUser()
    await mount()
    expect(screen.getByText('每轮新建 2 个实例')).toBeInTheDocument()
    await user.click(await screen.findByRole('button', { name: '运行' }))
    await waitFor(() => expect(runRpaTaskNow).toHaveBeenCalledWith('task'))
  })
  it('supports select all and clear, and blocks a task with no selected templates', async () => {
    const user = wrappedUser()
    await mount()
    await user.click(screen.getByRole('button', { name: '新建 RPA 任务' }))
    await user.type(screen.getByPlaceholderText('例如：每日订单状态检查'), '全选测试')
    await user.click(within(screen.getByRole('group', { name: '实例绑定来源' })).getByRole('button', { name: '实例模板' }))
    await user.click(screen.getByRole('button', { name: '全选' }))
    expect(screen.getByRole('checkbox', { name: '选择模板 美国购物模板' })).toBeChecked()
    expect(screen.getByRole('checkbox', { name: '选择模板 日本购物模板' })).toBeChecked()
    await user.click(screen.getByRole('button', { name: '清空' }))
    await user.click(screen.getByRole('button', { name: '创建任务' }))
    expect(screen.getByText('请至少选择一个实例模板')).toBeInTheDocument()
    expect(createRpaTask).not.toHaveBeenCalled()
  })
  it('reloads a multiple selection and saves removal without losing unrelated settings', async () => {
    vi.mocked(listRpaTasks).mockResolvedValue([{ ...task, instanceRunMode: 'parallel', configJson: '{"instanceTemplateIds":["template","template-other"],"custom":1}' }])
    const user = wrappedUser()
    await mount()
    await user.click(await screen.findByRole('button', { name: '修改' }))
    expect(screen.getByRole('checkbox', { name: '选择模板 日本购物模板' })).toBeChecked()
    await user.click(screen.getByRole('checkbox', { name: '选择模板 美国购物模板' }))
    await user.click(screen.getByRole('button', { name: '保存修改' }))
    const input = vi.mocked(updateRpaTask).mock.calls[0][1]
    expect(input.profileIds).toEqual([])
    expect(input.instanceRunMode).toBe('sequential')
    expect(JSON.parse(input.configJson || '{}')).toEqual({ instanceTemplateIds: ['template-other'], custom: 1 })
  })
})
