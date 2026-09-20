import { act, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createBrowserProfile, fetchBrowserProxyRoutes } from '../api'
import { getRpaInstanceTemplate, saveRpaInstanceTemplate } from '../../../shared/ipc/rpaInstanceTemplates'
import { defaultFingerprintIntent } from '../utils/fingerprintSerializer'
import { BrowserEditPage, InstanceTemplateEditPage } from './BrowserEditPage'

const refresh = vi.hoisted(() => ({ callback: () => Promise.resolve() }))
vi.mock('../hooks/useVisibleRefresh', () => ({ useVisibleRefresh: (callback: () => Promise<void>) => { refresh.callback = callback } }))
vi.mock('../api', () => ({ confirmBrowserFingerprintMigration: vi.fn(), createBrowserProfile: vi.fn(), fetchBrowserProxyRoutes: vi.fn(), openProfileUserDataDir: vi.fn(), openUserDataDir: vi.fn(), preflightBrowserFingerprintMigration: vi.fn(), updateBrowserProfile: vi.fn() }))
vi.mock('../../../shared/ipc/rpaInstanceTemplates', () => ({ getRpaInstanceTemplate: vi.fn(), saveRpaInstanceTemplate: vi.fn() }))
vi.mock('../components/ProxyPickerModal', () => ({ ProxyPickerModal: () => null }))
vi.mock('../components/FingerprintPanel', () => ({ FingerprintPanel: () => null }))
vi.mock('../components/ExtensionInitialization', () => ({ GroupExtensionInitOption: () => null }))
vi.mock('../stores/browserSharedDataStore', () => ({
  useBrowserSharedData: () => shared,
  getBrowserSharedDataSnapshot: () => shared,
  refreshBrowserSharedData: vi.fn().mockResolvedValue(undefined),
  setBrowserSharedProfile: vi.fn(),
}))
const shared = { cores: [], proxies: [], groups: [{ groupId: 'group', groupName: '模板分组', parentId: '' }], tags: [], profiles: [], browserSettings: { defaultLaunchArgs: ['--no-first-run'] }, loaded: { cores: true, proxies: true, groups: true, tags: true, settings: true, profiles: true } }
const profile = { profileName: '模板前缀', userDataDir: '', coreId: '', fingerprintIntent: { ...defaultFingerprintIntent(), localeIntent: { lang: 'en-US', timezone: 'America/New_York' } }, proxyId: '', proxyConfig: '', launchArgs: ['--incognito', '--disable-sync'], tags: ['测试'], keywords: ['hello'], groupId: 'group', syncGroupExtensions: true }
const template = { templateId: 'template', name: '完整模板', remark: '保留模板配置', profile, createdAt: '', updatedAt: '' }
beforeEach(() => {
  vi.mocked(fetchBrowserProxyRoutes).mockResolvedValue([])
  vi.mocked(getRpaInstanceTemplate).mockResolvedValue(template)
  vi.mocked(saveRpaInstanceTemplate).mockResolvedValue(template)
})
async function mount(path: string) {
  await act(async () => { render(<MemoryRouter initialEntries={[path]} future={{ v7_startTransition: true, v7_relativeSplatPath: true }}><Routes>
    <Route path="/templates/:id" element={<InstanceTemplateEditPage />} />
    <Route path="/profiles/:id" element={<BrowserEditPage />} />
    <Route path="/browser/rpa/instance-templates" element={<div>模板列表目的页</div>} />
  </Routes></MemoryRouter>) })
}

describe('shared instance configuration editor', () => {
  it('loads and saves complete template configuration without overwriting it during shared-data refresh', async () => {
    await mount('/templates/template')
    expect(screen.getByDisplayValue('完整模板')).toBeInTheDocument()
    expect(screen.queryByText('用户数据目录（留空自动生成）')).not.toBeInTheDocument()
    await act(async () => { await refresh.callback() })
    await act(async () => { fireEvent.click(screen.getByRole('button', { name: '保存模板' })) })
    await waitFor(() => expect(saveRpaInstanceTemplate).toHaveBeenCalledTimes(1))
    const [id, saved] = vi.mocked(saveRpaInstanceTemplate).mock.calls[0]
    expect(id).toBe('template')
    expect(saved.name).toBe('完整模板')
    expect(saved.profile.launchArgs).toEqual(profile.launchArgs)
    expect(saved.profile.fingerprintIntent.localeIntent).toEqual(profile.fingerprintIntent.localeIntent)
    expect(saved.profile.syncGroupExtensions).toBe(true)
    expect(saved.profile.tags).toEqual(['测试'])
    expect(saved.profile.extensionRequestId).toBe('')
    expect(createBrowserProfile).not.toHaveBeenCalled()
    expect(screen.getByText('模板列表目的页')).toBeInTheDocument()
  })
  it('can save the ordinary new-instance configuration as a reusable template', async () => {
    await mount('/profiles/new')
    fireEvent.change(screen.getByPlaceholderText('请输入配置名称'), { target: { value: '从新建配置保存' } })
    await act(async () => { fireEvent.click(screen.getByRole('button', { name: '保存为实例模板' })) })
    await waitFor(() => expect(saveRpaInstanceTemplate).toHaveBeenCalledTimes(1))
    expect(vi.mocked(saveRpaInstanceTemplate).mock.calls[0][0]).toBe('')
    expect(vi.mocked(saveRpaInstanceTemplate).mock.calls[0][1].name).toBe('从新建配置保存')
    expect(createBrowserProfile).not.toHaveBeenCalled()
  })
})
