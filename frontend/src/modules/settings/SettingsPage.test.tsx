import { act, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ThemeProvider } from '../../shared/theme/ThemeContext'
import { defaultSettings } from './types'
import { SettingsPage } from './SettingsPage'

const apiMocks = vi.hoisted(() => ({
  checkAppUpdate: vi.fn(),
  downloadAppUpdate: vi.fn(),
  fetchAppConfig: vi.fn(),
  fetchSettings: vi.fn(),
  initializeSystemData: vi.fn(),
  installDownloadedAppUpdate: vi.fn(),
  openAppReleasePage: vi.fn(),
  resetSettings: vi.fn(),
  saveSettings: vi.fn(),
  exportSystemConfig: vi.fn(),
  importSystemConfig: vi.fn(),
  onAppUpdateDownloadProgress: vi.fn(() => () => undefined),
  onBackupExportProgress: vi.fn(() => () => undefined),
  onBackupImportProgress: vi.fn(() => () => undefined),
}))

const aiSectionMounted = vi.hoisted(() => vi.fn())

vi.mock('./api', () => apiMocks)
vi.mock('./AIProviderSettingsSection', async () => {
  const React = await vi.importActual<typeof import('react')>('react')
  return {
    AIProviderSettingsSection: () => {
      React.useEffect(() => {
        aiSectionMounted()
      }, [])
      return <div>AI provider snapshot</div>
    },
  }
})

describe('SettingsPage', () => {
  beforeEach(() => {
    apiMocks.fetchSettings.mockResolvedValue({ ...defaultSettings })
    apiMocks.fetchAppConfig.mockResolvedValue({ name: defaultSettings.appName, version: 'test', projectGithubUrl: 'https://example.test' })
    apiMocks.initializeSystemData.mockResolvedValue({ cancelled: false, message: 'initialized' })
  })

  afterEach(() => {
    vi.clearAllMocks()
    vi.restoreAllMocks()
  })

  it('remounts backend-owned AI settings after successful system initialization', async () => {
    const user = userEvent.setup()
    vi.spyOn(window, 'confirm').mockReturnValue(true)
    render(
      <MemoryRouter>
        <ThemeProvider>
          <SettingsPage />
        </ThemeProvider>
      </MemoryRouter>,
    )

    expect(await screen.findByText('AI provider snapshot')).toBeInTheDocument()
    await waitFor(() => expect(aiSectionMounted).toHaveBeenCalledTimes(1))
    await act(async () => { await user.click(screen.getByRole('button', { name: '初始化系统' })) })

    await waitFor(() => expect(apiMocks.initializeSystemData).toHaveBeenCalledTimes(1))
    await waitFor(() => expect(aiSectionMounted).toHaveBeenCalledTimes(2))
  })
  it('offers installation for a verified local package and keeps it reusable after an install error', async () => {
    const user = userEvent.setup()
    const asset = { name: 'setup.exe', size: 100, downloadUrl: 'https://example.test/setup.exe' }
    apiMocks.checkAppUpdate.mockResolvedValue({ currentVersion: '1.0.0', latestVersion: '1.1.0', hasUpdate: true, downloaded: true,
      distributionKind: 'installer', recommendedPackageKind: 'installer', asset, installerAsset: asset, message: '本地已有更新包' })
    apiMocks.downloadAppUpdate.mockResolvedValue({ version: '1.1.0', installerPath: 'C:/updates/setup.exe' })
    apiMocks.installDownloadedAppUpdate.mockRejectedValueOnce(new Error('installer could not start')).mockResolvedValueOnce(true)
    render(<MemoryRouter><ThemeProvider><SettingsPage /></ThemeProvider></MemoryRouter>)
    const checkButton = await screen.findByRole('button', { name: '检查更新' })
    await act(async () => { await user.click(checkButton) })
    const install = await screen.findByRole('button', { name: '安装已下载更新' })
    expect(screen.queryByRole('button', { name: '下载并安装官方更新' })).not.toBeInTheDocument()
    await act(async () => { await user.click(install) })
    expect(apiMocks.installDownloadedAppUpdate).toHaveBeenCalledWith('C:/updates/setup.exe')
    expect(screen.getByRole('button', { name: '安装已下载更新' })).toBeEnabled()
    await act(async () => { await user.click(screen.getByRole('button', { name: '安装已下载更新' })) })
    expect(apiMocks.installDownloadedAppUpdate).toHaveBeenCalledTimes(2)
    await waitFor(() => expect(screen.queryByRole('button', { name: '安装已下载更新' })).not.toBeInTheDocument())
  })

})
