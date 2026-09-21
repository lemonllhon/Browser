import { act, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { InstanceBackupRestoreModal } from './InstanceBackupRestoreModal'

const api = vi.hoisted(() => ({
  chooseProfileBackupImportPackage: vi.fn(), exportProfileBackup: vi.fn(), importProfileBackup: vi.fn(),
  listCloudProfileBackups: vi.fn(), prepareCloudProfileBackupRestore: vi.fn(), uploadCloudProfileBackup: vi.fn(),
  onCloudProfileBackupProgress: vi.fn(() => () => undefined), onProfileBackupProgress: vi.fn(() => () => undefined),
}))
vi.mock('../api', () => api)
const preview = {
  cancelled: false, zipPath: 'backup.zip', profileCount: 1, cookieProfileCount: 0,
  summary: { version: 1, profileCount: 1, cookieProfileCount: 0 },
  profiles: [{ profileId: 'one', profileName: 'Instance 1' }],
}
const props = {
  open: true, onClose: vi.fn(), profiles: [], totalCount: 1,
  selectedProfileIds: ['one'], filteredProfileIds: ['one'], onRestored: vi.fn(),
}
describe('InstanceBackupRestoreModal completion', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    api.exportProfileBackup.mockResolvedValue({ ...preview, exported: 1 })
    api.chooseProfileBackupImportPackage.mockResolvedValue(preview)
    api.importProfileBackup.mockResolvedValue({ ...preview, imported: 1, failed: 0 })
    api.listCloudProfileBackups.mockResolvedValue({ list: [{ id: 'cloud-1', name: 'Cloud backup', sizeBytes: 100 }] })
    api.prepareCloudProfileBackupRestore.mockResolvedValue(preview)
  })
  it('keeps completed export state through selection refresh and only resets on reopen', async () => {
    const user = userEvent.setup()
    const view = render(<InstanceBackupRestoreModal {...props} />)
    await act(async () => { await user.click(screen.getByRole('button', { name: '开始导出' })) })
    await waitFor(() => expect(api.exportProfileBackup).toHaveBeenCalledTimes(1))
    expect(screen.queryByRole('button', { name: '开始导出' })).not.toBeInTheDocument()
    view.rerender(<InstanceBackupRestoreModal {...props} selectedProfileIds={['one']} filteredProfileIds={['one']} />)
    expect(screen.queryByRole('button', { name: '开始导出' })).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: '关闭' })).toBeEnabled()
    view.rerender(<InstanceBackupRestoreModal {...props} open={false} />)
    view.rerender(<InstanceBackupRestoreModal {...props} />)
    expect(screen.getByRole('button', { name: '开始导出' })).toBeEnabled()
  })
  it('retains restore completion when onRestored refreshes the instance list', async () => {
    const user = userEvent.setup()
    const onRestored = vi.fn(() => view.rerender(<InstanceBackupRestoreModal {...props} selectedProfileIds={[]} onRestored={onRestored} />))
    const view = render(<InstanceBackupRestoreModal {...props} onRestored={onRestored} />)
    await act(async () => { await user.click(screen.getByRole('button', { name: '导入恢复' })) })
    await act(async () => { await user.click(screen.getByRole('button', { name: '选择实例备份包' })) })
    await act(async () => { await user.click(screen.getByRole('button', { name: '开始恢复' })) })
    await waitFor(() => expect(onRestored).toHaveBeenCalledTimes(1))
    expect(screen.queryByRole('button', { name: '开始恢复' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '开始导出' })).not.toBeInTheDocument()
    expect(api.importProfileBackup).toHaveBeenCalledTimes(1)
  })
  it('retains the validated cloud preview and does not download the same backup again', async () => {
    const user = userEvent.setup()
    render(<InstanceBackupRestoreModal {...props} demoTab="restore-cloud" />)
    const previewButton = await screen.findByRole('button', { name: '下载预览' })
    await act(async () => { await user.click(previewButton) })
    const ready = await screen.findByRole('button', { name: '已下载并校验' })
    expect(ready).toBeDisabled()
    await act(async () => { await user.click(ready) })
    expect(api.prepareCloudProfileBackupRestore).toHaveBeenCalledTimes(1)
    expect(screen.getByRole('button', { name: '开始恢复' })).toBeEnabled()
  })
  it('prevents double submission and locks input while exporting', async () => {
    let finish!: (value: unknown) => void
    api.exportProfileBackup.mockReturnValue(new Promise(resolve => { finish = resolve }))
    const user = userEvent.setup()
    render(<InstanceBackupRestoreModal {...props} />)
    await act(async () => { await user.dblClick(screen.getByRole('button', { name: '开始导出' })) })
    expect(api.exportProfileBackup).toHaveBeenCalledTimes(1)
    expect(screen.getByRole('button', { name: '导入恢复' })).toBeDisabled()
    await act(async () => finish({ ...preview, exported: 1 }))
  })
  it('allows retry after cancellation or complete failure without marking success', async () => {
    api.importProfileBackup.mockResolvedValueOnce({ ...preview, cancelled: true, imported: 0, failed: 0 })
      .mockResolvedValueOnce({ ...preview, imported: 0, failed: 1 })
    const user = userEvent.setup()
    render(<InstanceBackupRestoreModal {...props} />)
    await act(async () => { await user.click(screen.getByRole('button', { name: '导入恢复' })) })
    await act(async () => { await user.click(screen.getByRole('button', { name: '选择实例备份包' })) })
    await act(async () => { await user.click(screen.getByRole('button', { name: '开始恢复' })) })
    expect(screen.getByRole('button', { name: '开始恢复' })).toBeEnabled()
    await act(async () => { await user.click(screen.getByRole('button', { name: '开始恢复' })) })
    expect(screen.getByRole('button', { name: '开始恢复' })).toBeEnabled()
    expect(props.onRestored).not.toHaveBeenCalled()
  })
  it('allows closing a completed cloud export while the optional list refresh is pending', async () => {
    api.uploadCloudProfileBackup.mockResolvedValue({ profileBackup: { ...preview, exported: 1 } })
    api.listCloudProfileBackups.mockReturnValue(new Promise(() => undefined))
    const user = userEvent.setup()
    render(<InstanceBackupRestoreModal {...props} />)
    await act(async () => { await user.click(screen.getByRole('button', { name: '云端备份' })) })
    await act(async () => { await user.click(screen.getByRole('button', { name: '上传云端' })) })
    await waitFor(() => expect(screen.getByRole('button', { name: '关闭' })).toBeEnabled())
    expect(screen.queryByRole('button', { name: '上传云端' })).not.toBeInTheDocument()
    expect(api.uploadCloudProfileBackup).toHaveBeenCalledTimes(1)
  })

})
