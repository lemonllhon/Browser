import { act, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { WindowSyncState } from '../types'
import { WindowSyncFloatingToolbar } from './WindowSyncFloatingToolbar'

const api = vi.hoisted(() => ({
  getWindowSyncState: vi.fn(), onWindowSyncStateChanged: vi.fn(), resizeWindowSyncToolbar: vi.fn(), clipWindowSyncToolbar: vi.fn(),
  pauseWindowSync: vi.fn(), resumeWindowSync: vi.fn(), stopWindowSync: vi.fn(), showAllWindowSyncWindows: vi.fn(),
  applyWindowSyncLayout: vi.fn(), defaultWindowSyncLayoutSettings: vi.fn(), saveWindowSyncSettings: vi.fn(),
  windowSyncBatchInputDifferent: vi.fn(), windowSyncBatchInputSame: vi.fn(), windowSyncCloseBlankTabs: vi.fn(),
  windowSyncCloseCurrentTab: vi.fn(), windowSyncCloseOtherTabs: vi.fn(), windowSyncOpenUrls: vi.fn(),
}))
vi.mock('../api', () => api)

let session: WindowSyncState
let emitState: (state: WindowSyncState | null) => void
let unsubscribe: ReturnType<typeof vi.fn>

beforeEach(() => {
  for (const mock of Object.values(api)) mock.mockReset()
  session = {
    sessionId: 'session-1', active: true, paused: false, masterProfileId: 'master', profileIds: ['master', 'worker'],
    masterColor: '#2563eb', syncKeyboard: true, syncMouse: true,
    startedAt: '', updatedAt: '', layout: { mode: 'grid', scope: 'toolbar-screen', width: 900, height: 700, gapX: 0, gapY: 0, perRow: 2 },
    windows: ['master', 'worker'].map((profileId, index) => ({ profileId, profileName: index ? '店铺 B' : '店铺 A',
      master: index === 0, running: true, debugReady: true, canSync: true, debugPort: 9222 + index, pid: 100 + index })),
  }
  unsubscribe = vi.fn()
  api.getWindowSyncState.mockImplementation(async () => structuredClone(session))
  api.onWindowSyncStateChanged.mockImplementation(callback => { emitState = callback; return unsubscribe })
  api.resizeWindowSyncToolbar.mockResolvedValue(true)
  api.defaultWindowSyncLayoutSettings.mockReturnValue(session.layout)
})

async function openInputPanel() {
  await screen.findByText('窗口同步中')
  fireEvent.click(screen.getByRole('button', { name: '展开工具' }))
  fireEvent.click(screen.getByRole('button', { name: '输入' }))
  fireEvent.click(screen.getByRole('button', { name: '差异文本' }))
}

describe('Wails synchronization toolbar', () => {
  it('keeps pause visible and panels open when the pointer leaves', async () => {
    render(<WindowSyncFloatingToolbar />)
    await screen.findByText('窗口同步中')
    expect(screen.getByRole('button', { name: '暂停同步' })).toBeEnabled()
    expect(screen.queryByRole('button', { name: '输入' })).toBeNull()
    fireEvent.mouseEnter(screen.getByRole('main'))
    expect(screen.queryByRole('button', { name: '输入' })).toBeNull()
    await openInputPanel()
    fireEvent.mouseLeave(screen.getByRole('main'))
    expect(screen.getByText('批量输入', { exact: true })).toBeVisible()
  })

  it('retains unsent drafts after a failed poll and successful reconnection', async () => {
    render(<WindowSyncFloatingToolbar />)
    await openInputPanel()
    const inputs = screen.getAllByPlaceholderText('该窗口输入内容')
    fireEvent.change(inputs[0], { target: { value: '未发送 A' } })
    fireEvent.change(inputs[1], { target: { value: '未发送 B' } })
    api.getWindowSyncState.mockRejectedValueOnce(new Error('transport disconnected'))
    fireEvent.click(screen.getByRole('button', { name: '刷新状态' }))
    await screen.findByText('连接中断，正在重试')
    expect(inputs[0]).toHaveValue('未发送 A')
    expect(inputs[1]).toHaveValue('未发送 B')
    expect(screen.getByRole('button', { name: '暂停同步' })).toBeDisabled()
    fireEvent.click(screen.getByRole('button', { name: '刷新状态' }))
    await screen.findByText('窗口同步中')
    expect(inputs[0]).toHaveValue('未发送 A')
    expect(inputs[1]).toHaveValue('未发送 B')
    act(() => emitState({ ...session, sessionId: 'new-session' }))
    expect(inputs[0]).toHaveValue('')
    expect(inputs[1]).toHaveValue('')
  })

  it('ignores an old polling response after a newer Wails state event', async () => {
    let finishPoll!: (value: WindowSyncState) => void
    api.getWindowSyncState.mockReturnValueOnce(new Promise(resolve => { finishPoll = resolve }))
    const view = render(<WindowSyncFloatingToolbar />)
    act(() => emitState({ ...session, paused: true }))
    await screen.findByText('窗口同步已暂停')
    await act(async () => finishPoll(session))
    expect(screen.getByText('窗口同步已暂停')).toBeVisible()
    view.unmount()
    expect(unsubscribe).toHaveBeenCalledOnce()
  })

  it('prevents overlapping commands across pause and stop', async () => {
    let finishPause!: (value: WindowSyncState) => void
    api.pauseWindowSync.mockReturnValue(new Promise(resolve => { finishPause = resolve }))
    render(<WindowSyncFloatingToolbar />)
    await screen.findByText('窗口同步中')
    fireEvent.click(screen.getByRole('button', { name: '暂停同步' }))
    expect(screen.getByRole('button', { name: '停止同步' })).toBeDisabled()
    fireEvent.click(screen.getByRole('button', { name: '停止同步' }))
    expect(api.stopWindowSync).not.toHaveBeenCalled()
    session = { ...session, paused: true }
    await act(async () => finishPause(session))
    expect(await screen.findByRole('button', { name: '恢复同步' })).toBeEnabled()
  })

  it('orders native resize requests and skips superseded intermediate sizes', async () => {
    let finishResize!: (value: boolean) => void
    api.resizeWindowSyncToolbar.mockReturnValueOnce(new Promise(resolve => { finishResize = resolve }))
    render(<WindowSyncFloatingToolbar />)
    await waitFor(() => expect(api.resizeWindowSyncToolbar).toHaveBeenCalledWith(300, 44))
    await openInputPanel()
    expect(api.resizeWindowSyncToolbar).toHaveBeenCalledTimes(1)
    await act(async () => finishResize(true))
    await waitFor(() => expect(api.resizeWindowSyncToolbar).toHaveBeenLastCalledWith(880, 440))
    expect(api.resizeWindowSyncToolbar).toHaveBeenCalledTimes(2)
  })

  it('finishes the collapse animation before releasing the extra native window area', async () => {
    render(<WindowSyncFloatingToolbar />)
    await screen.findByText('窗口同步中')
    fireEvent.click(screen.getByRole('button', { name: '展开工具' }))
    await waitFor(() => expect(api.resizeWindowSyncToolbar).toHaveBeenLastCalledWith(880, 44))
    fireEvent.click(screen.getByRole('button', { name: '收起工具' }))
    expect(document.getElementById('window-sync-tools')).toHaveAttribute('inert')
    expect(screen.queryByRole('button', { name: '输入' })).toBeNull()
    expect(api.resizeWindowSyncToolbar).toHaveBeenLastCalledWith(880, 44)
    await waitFor(() => expect(api.resizeWindowSyncToolbar).toHaveBeenLastCalledWith(300, 44))
  })

  it('cancels a pending native shrink when tools are reopened during the animation', async () => {
    render(<WindowSyncFloatingToolbar />)
    await screen.findByText('窗口同步中')
    fireEvent.click(screen.getByRole('button', { name: '展开工具' }))
    await waitFor(() => expect(api.resizeWindowSyncToolbar).toHaveBeenLastCalledWith(880, 44))
    fireEvent.click(screen.getByRole('button', { name: '收起工具' }))
    await waitFor(() => expect(screen.getByRole('main').style.getPropertyValue('--window-sync-width')).toBe('300px'))
    fireEvent.click(screen.getByRole('button', { name: '展开工具' }))
    await act(async () => { await new Promise(resolve => window.setTimeout(resolve, 350)) })
    expect(api.resizeWindowSyncToolbar).toHaveBeenLastCalledWith(880, 44)
    expect(screen.getByRole('main').style.getPropertyValue('--window-sync-width')).toBe('880px')
    expect(document.getElementById('window-sync-tools')).not.toHaveAttribute('inert')
  })

  it('surfaces follower failures and live keyboard/mouse settings', async () => {
    session.windows[1].syncError = '未找到对应标签页，已跳过该次输入'
    render(<WindowSyncFloatingToolbar />)
    await screen.findByText('1 个窗口同步异常')
    fireEvent.click(screen.getByRole('button', { name: '展开工具' }))
    expect(screen.getByText('键盘开 · 鼠标开')).toBeVisible()
    fireEvent.click(screen.getByRole('button', { name: '列表' }))
    expect(screen.getByText(session.windows[1].syncError)).toBeVisible()
  })
})
