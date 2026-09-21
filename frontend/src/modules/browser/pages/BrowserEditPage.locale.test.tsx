import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createBrowserProfile, fetchBrowserProxyRoutes, updateBrowserProfile } from '../api'
import type { BrowserProfile, FingerprintIntent } from '../types'
import { defaultFingerprintIntent } from '../utils/fingerprintSerializer'
import { BrowserEditPage } from './BrowserEditPage'

vi.mock('../hooks/useVisibleRefresh', () => ({ useVisibleRefresh: vi.fn() }))
vi.mock('../api', () => ({ confirmBrowserFingerprintMigration: vi.fn(), createBrowserProfile: vi.fn(), fetchBrowserProxyRoutes: vi.fn(), openProfileUserDataDir: vi.fn(), openUserDataDir: vi.fn(), preflightBrowserFingerprintMigration: vi.fn(), updateBrowserProfile: vi.fn() }))
vi.mock('../components/ProxyPickerModal', () => ({ ProxyPickerModal: () => null }))
vi.mock('../components/ExtensionInitialization', () => ({ GroupExtensionInitOption: () => null }))
vi.mock('../stores/browserSharedDataStore', () => ({
  useBrowserSharedData: () => shared,
  getBrowserSharedDataSnapshot: () => shared,
  refreshBrowserSharedData: vi.fn().mockResolvedValue(undefined),
  setBrowserSharedProfile: vi.fn(),
}))
const shared = { cores: [], proxies: [], groups: [], tags: [], profiles: [] as BrowserProfile[], browserSettings: { defaultLaunchArgs: ['--no-first-run'] }, loaded: { cores: true, proxies: true, groups: true, tags: true, settings: true, profiles: true } }

beforeEach(() => {
  shared.profiles = []
  vi.mocked(fetchBrowserProxyRoutes).mockResolvedValue([])
})

function existingProfile(localeIntent: FingerprintIntent['localeIntent']): BrowserProfile {
  return {
    profileId: 'existing', profileName: '已有实例', userDataDir: '', coreId: '',
    fingerprintIntent: { ...defaultFingerprintIntent(), localeIntent },
    proxyId: 'jp', proxyConfig: '', launchArgs: ['--lang=zh-CN', '--timezone', 'Asia/Shanghai', '--disable-sync'],
    tags: [], keywords: [], groupId: '', fingerprintArgs: [],
    running: false, debugPort: 0, debugReady: false, pid: 0, runtimeWarning: '', lastError: '', createdAt: '', updatedAt: '',
  }
}

async function mount(id: string) {
  await act(async () => { render(<MemoryRouter initialEntries={[`/profiles/${id}`]} future={{ v7_startTransition: true, v7_relativeSplatPath: true }}><Routes>
    <Route path="/profiles/:id" element={<BrowserEditPage />} />
    <Route path="/browser/list" element={<div>实例列表目的页</div>} />
  </Routes></MemoryRouter>) })
}

function selectRegion(name: RegExp) {
  fireEvent.click(screen.getByRole('combobox', { name: '选择地区国家' }))
  fireEvent.click(screen.getByRole('option', { name }))
}

describe('instance editor locale ownership', () => {
  it('hides automatic locale on new profiles and saves empty locale after switching back from manual', async () => {
    await mount('new')
    expect(within(screen.getByRole('combobox', { name: '选择地区国家' })).getByRole('textbox')).toHaveValue('自动')
    expect(screen.queryByPlaceholderText('zh-CN')).not.toBeInTheDocument()
    selectRegion(/日本/)
    expect(screen.getByPlaceholderText('zh-CN')).toHaveValue('ja-JP')
    expect(screen.getByPlaceholderText('Asia/Shanghai')).toHaveValue('Asia/Tokyo')
    selectRegion(/^自动/)
    expect(screen.queryByPlaceholderText('zh-CN')).not.toBeInTheDocument()
    expect(screen.queryByPlaceholderText('Asia/Shanghai')).not.toBeInTheDocument()
    fireEvent.change(screen.getByPlaceholderText('请输入配置名称'), { target: { value: '自动地区实例' } })
    await act(async () => { fireEvent.click(screen.getByRole('button', { name: '保存配置' })) })
    await waitFor(() => expect(createBrowserProfile).toHaveBeenCalledTimes(1))
    expect(vi.mocked(createBrowserProfile).mock.calls[0][0].fingerprintIntent.localeIntent).toEqual({})
  })

  it('does not infer a manual country from stale language or timezone on existing profiles', async () => {
    shared.profiles = [existingProfile({ lang: 'en-US', timezone: 'America/New_York' })]
    await mount('existing')
    expect(within(screen.getByRole('combobox', { name: '选择地区国家' })).getByRole('textbox')).toHaveValue('自动')
    expect(screen.queryByPlaceholderText('zh-CN')).not.toBeInTheDocument()
    expect(screen.queryByPlaceholderText('Asia/Shanghai')).not.toBeInTheDocument()
  })

  it('clears a manual locale when editing and removes conflicting launch parameters on save', async () => {
    shared.profiles = [existingProfile({ region: 'US', lang: 'en-US', timezone: 'America/New_York' })]
    await mount('existing')
    expect(screen.getByPlaceholderText('zh-CN')).toHaveValue('en-US')
    selectRegion(/^自动/)
    expect(screen.queryByPlaceholderText('zh-CN')).not.toBeInTheDocument()
    await act(async () => { fireEvent.click(screen.getByRole('button', { name: '保存配置' })) })
    await waitFor(() => expect(updateBrowserProfile).toHaveBeenCalledTimes(1))
    const [id, input] = vi.mocked(updateBrowserProfile).mock.calls[0]
    expect(id).toBe('existing')
    expect(input.fingerprintIntent.localeIntent).toEqual({})
    expect(input.launchArgs).toEqual(['--disable-sync'])
  })
})
