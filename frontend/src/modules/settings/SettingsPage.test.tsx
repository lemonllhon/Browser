import { render, screen, waitFor } from '@testing-library/react'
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
    await user.click(screen.getByRole('button', { name: '初始化系统' }))

    await waitFor(() => expect(apiMocks.initializeSystemData).toHaveBeenCalledTimes(1))
    await waitFor(() => expect(aiSectionMounted).toHaveBeenCalledTimes(2))
  })
})
