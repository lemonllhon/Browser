import { act, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { CoreManagementPage } from './CoreManagementPage'

const mocks = vi.hoisted(() => ({
  BrowserCoreDownload: vi.fn(), cancelBrowserCoreDownload: vi.fn(), deleteBrowserCore: vi.fn(),
  fetchCoreExtendedInfo: vi.fn(), fetchBrowserSettings: vi.fn(), onBrowserCoreDownloadProgress: vi.fn(),
  openCorePath: vi.fn(), renameBrowserCorePath: vi.fn(), saveBrowserCore: vi.fn(), saveBrowserSettings: vi.fn(),
  scanBrowserCores: vi.fn(), setDefaultBrowserCore: vi.fn(), validateBrowserCorePath: vi.fn(),
}))
const shared = vi.hoisted(() => ({
  cores: [] as Array<{ coreId: string; coreName: string; corePath: string; isDefault: boolean }>, proxies: [], loaded: { settings: true, proxies: true },
  browserSettings: { userDataRoot: '', defaultFingerprintArgs: [], defaultLaunchArgs: [], defaultProxy: '', startReadyTimeoutMs: 3000, startStableWindowMs: 1200 },
}))
vi.mock('../api', () => mocks)
vi.mock('../stores/browserSharedDataStore', () => ({
  useBrowserSharedData: () => shared, getBrowserSharedDataSnapshot: () => shared,
  refreshBrowserSharedData: vi.fn(async () => undefined), setBrowserSharedSettings: vi.fn(),
}))
vi.mock('../../../shared/backend/runtime', () => ({
  getRuntimeEnvironment: vi.fn(async () => ({ platform: 'windows', arch: 'amd64' })),
  onRuntimeEvent: vi.fn(() => () => undefined), openExternalURL: vi.fn(),
}))
let progress!: (event: { phase: string; progress: number; message: string; corePath?: string }) => void

describe('CoreManagementPage download completion', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    shared.cores = []
    mocks.validateBrowserCorePath.mockResolvedValue({ valid: true, message: '' })
    mocks.fetchCoreExtendedInfo.mockResolvedValue([])
    mocks.BrowserCoreDownload.mockResolvedValue(true)
    mocks.onBrowserCoreDownloadProgress.mockImplementation(callback => { progress = callback; return () => undefined })
    vi.stubGlobal('fetch', vi.fn(async () => new Response(JSON.stringify({ releases: [{
      releaseId: 1, tagName: 'v150', version: '150', name: 'Chromium 150',
      assets: [{ name: 'chromium-150-windows-amd64.zip', size: 100, downloadUrl: 'https://browser.lemon.vin/download/chromium/release/1/asset/chromium-150-windows-amd64.zip' }],
    }] }), { status: 200 })))
  })
  afterEach(() => { vi.unstubAllGlobals() })
  it('offers only close after a completed download and permits a fresh task after reopening', async () => {
    const user = userEvent.setup()
    render(<CoreManagementPage />)
    await act(async () => { await user.click(screen.getByRole('button', { name: '下载内核' })) })
    await waitFor(() => expect(screen.getByRole('button', { name: '开始下载' })).toBeEnabled())
    await act(async () => { await user.click(screen.getByRole('button', { name: '开始下载' })) })
    expect(mocks.BrowserCoreDownload).toHaveBeenCalledTimes(1)
    await act(async () => progress({ phase: 'done', progress: 100, message: '内核下载完成', corePath: 'chrome/chromium-150' }))
    expect(screen.queryByRole('button', { name: '开始下载' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '重新下载' })).not.toBeInTheDocument()
    await act(async () => { await user.click(screen.getByRole('button', { name: '关闭' })) })
    await act(async () => { await user.click(screen.getByRole('button', { name: '下载内核' })) })
    expect(screen.getByRole('button', { name: '开始下载' })).toBeEnabled()
  })
  it('offers retry after a failed download', async () => {
    const user = userEvent.setup()
    render(<CoreManagementPage />)
    await act(async () => { await user.click(screen.getByRole('button', { name: '下载内核' })) })
    await act(async () => progress({ phase: 'error', progress: 0, message: '下载失败' }))
    expect(screen.getByRole('button', { name: '重新下载' })).toBeEnabled()
  })
  it('does not offer to download a selected kernel that is already installed', async () => {
    shared.cores = [{ coreId: 'existing', coreName: 'chromium-150-windows-amd64', corePath: 'chrome/existing', isDefault: false }]
    const user = userEvent.setup()
    render(<CoreManagementPage />)
    await act(async () => { await user.click(screen.getByRole('button', { name: '下载内核' })) })
    expect(await screen.findByText('本地已安装该内核，可直接使用。')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '开始下载' })).not.toBeInTheDocument()
    expect(mocks.BrowserCoreDownload).not.toHaveBeenCalled()
  })

})
