import { act, fireEvent, render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { exportBrowserCookies, importBrowserCookies } from '../api'
import { downloadTextFile } from '../utils/browserListFormat'
import { CookieManagementModal } from './CookieManagementModal'

vi.mock('../api', () => ({
  exportBrowserCookies: vi.fn(),
  importBrowserCookies: vi.fn(),
}))
vi.mock('../utils/browserListFormat', async importOriginal => ({
  ...await importOriginal<typeof import('../utils/browserListFormat')>(),
  downloadTextFile: vi.fn(),
}))

describe('Cookie management', () => {
  it('routes clear to confirmation and retains export and import in the same dialog', async () => {
    vi.mocked(exportBrowserCookies).mockResolvedValueOnce('# Netscape HTTP Cookie File')
    vi.mocked(importBrowserCookies).mockResolvedValueOnce({ imported: 1, skipped: 0 })
    const onClose = vi.fn()
    const onClearCookies = vi.fn()
    render(<CookieManagementModal open profileId="source" profileName="测试实例" canExportCookies onClose={onClose} onClearCookies={onClearCookies} />)

    expect(screen.getByRole('heading', { name: 'Cookie 管理 · 测试实例' })).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: '清除全部 Cookie' }))
    expect(onClose).toHaveBeenCalledOnce()
    expect(onClearCookies).toHaveBeenCalledOnce()
    expect(exportBrowserCookies).not.toHaveBeenCalled()
    expect(importBrowserCookies).not.toHaveBeenCalled()

    await act(async () => { fireEvent.click(screen.getByRole('button', { name: '导出' })) })
    expect(exportBrowserCookies).toHaveBeenCalledWith('source', 'netscape')
    expect(downloadTextFile).toHaveBeenCalledWith(expect.stringMatching(/^cookies_测试实例_.*\.txt$/), '# Netscape HTTP Cookie File')

    fireEvent.click(screen.getByRole('button', { name: '导入 Cookie' }))
    const content = '[{"domain":"example.com","name":"session","value":"abc"}]'
    fireEvent.change(screen.getByRole('textbox'), { target: { value: content } })
    await act(async () => { fireEvent.click(screen.getByRole('button', { name: '导入' })) })
    expect(importBrowserCookies).toHaveBeenCalledWith('source', content)
    expect(onClose).toHaveBeenCalledTimes(3)
  })

  it('hides clear when unavailable and prevents clearing during a transfer', async () => {
    const props = { open: true, profileId: 'source', profileName: '测试实例', canExportCookies: false, onClose: vi.fn() }
    const { rerender } = render(<CookieManagementModal {...props} />)
    expect(screen.queryByRole('button', { name: '清除全部 Cookie' })).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: '导出' })).toBeDisabled()
    fireEvent.click(screen.getByRole('button', { name: '导入 Cookie' }))
    expect(screen.getByRole('button', { name: '导入' })).toBeEnabled()

    let finishImport!: (result: { imported: number; skipped: number }) => void
    vi.mocked(importBrowserCookies).mockReturnValueOnce(new Promise(resolve => { finishImport = resolve }))
    rerender(<CookieManagementModal {...props} onClearCookies={vi.fn()} />)
    fireEvent.change(screen.getByRole('textbox'), { target: { value: 'cookie content' } })
    fireEvent.click(screen.getByRole('button', { name: '导入' }))
    expect(screen.getByRole('button', { name: '清除全部 Cookie' })).toBeDisabled()
    expect(screen.getByRole('button', { name: '导出 Cookie' })).toBeDisabled()
    await act(async () => { finishImport({ imported: 1, skipped: 0 }) })
    expect(screen.getByRole('button', { name: '清除全部 Cookie' })).toBeEnabled()
  })
})
