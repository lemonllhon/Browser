import { act, fireEvent, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router-dom'
import { describe, expect, it, vi } from 'vitest'
import { copyBrowserProfile } from '../../api'
import type { BrowserProfile } from '../../types'
import { useBrowserProfileBatchActions } from '../../hooks/useBrowserProfileBatchActions'
import { encodeBrowserProfileCopyRequest } from '../../../../shared/ipc/browser'
import { decodeVarintField, readFields } from '../../../../shared/ipc/protobuf'
import { BrowserListFeedbackModals } from './BrowserListFeedbackModals'
import { BrowserProfileActions, getBrowserProfileTableActionCount } from './BrowserProfileActions'

vi.mock('../../api', () => ({ copyBrowserProfile: vi.fn().mockResolvedValue(null) }))

function CopyDialog({ running = false }: { running?: boolean }) {
  const profile = { profileId: 'source', profileName: '油猴实例', running } as BrowserProfile
  const actions = useBrowserProfileBatchActions({
    profiles: [profile], filteredProfiles: [profile], selectedIds: new Set(),
    setSelectedIds: vi.fn(), setStartingIds: vi.fn(), setStoppingIds: vi.fn(),
    mergeProfileState: vi.fn(), loadProfiles: vi.fn().mockResolvedValue([]), setOpError: vi.fn(),
  })
  return <MemoryRouter future={{ v7_startTransition: true, v7_relativeSplatPath: true }}>
    <button onClick={() => actions.openCopyModal(profile)}>克隆</button>
    <BrowserListFeedbackModals
      proxyErrorOpen={false} proxyErrorMessage="" pendingStartId={null} onCloseProxyError={vi.fn()}
      expandOpen={false} profileCount={1} onCloseExpand={vi.fn()}
      copyModal={actions.copyModal} copyName={actions.copyName} copyExtensions={actions.copyExtensions}
      copying={actions.copying} onCloseCopy={actions.closeCopyModal} onCopyNameChange={actions.setCopyName}
      onCopyExtensionsChange={actions.setCopyExtensions} onConfirmCopy={actions.handleCopy}
      operationError="" onCloseOperationError={vi.fn()}
      cookieClearTarget={null} onCloseCookieClear={vi.fn()} onConfirmCookieClear={vi.fn()}
      deleteTarget={null} onCloseDelete={vi.fn()} onConfirmDelete={vi.fn()}
      batchDeleteOpen={false} selectedCount={0} onCloseBatchDelete={vi.fn()} onConfirmBatchDelete={vi.fn()}
    />
  </MemoryRouter>
}

describe('instance copy extension option', () => {
  it.each(['table', 'card'] as const)('shows clone when stopped and one Cookie action when running in %s mode', mode => {
    const profile = { profileId: 'source', profileName: '油猴实例', running: false, debugReady: true } as BrowserProfile
    const onCopy = vi.fn()
    const onManageCookies = vi.fn()
    const actions = (running: boolean) => <MemoryRouter future={{ v7_startTransition: true, v7_relativeSplatPath: true }}>
      <BrowserProfileActions
        record={{ ...profile, running }} mode={mode} disabledBySync={false}
        isStarting={false} isStopping={false} isSwitchingProxy={false} isPinning={false}
        isClearingCookies={false} isLocking={false} isBusy={false} canClearCookies
        showKeywordsAction={false} clearCookieTitle="清空"
        onStart={vi.fn()} onStop={vi.fn()} onSwitchProxyNow={vi.fn()} onPinCenter={vi.fn()}
        onRestart={vi.fn()} onOpenKeywords={vi.fn()} onManageCookies={onManageCookies}
        onClearCookies={vi.fn()} onCopy={onCopy} onToggleLock={vi.fn()} onDelete={vi.fn()}
      />
    </MemoryRouter>
    const { rerender } = render(actions(false))
    fireEvent.click(screen.getByTitle('克隆'))
    expect(onCopy).toHaveBeenCalledWith(profile)
    expect(screen.getByRole('button', { name: '清空用户数据' })).toBeEnabled()
    expect(screen.queryByRole('button', { name: 'Cookie 管理' })).not.toBeInTheDocument()
    expect(screen.getAllByRole('button')).toHaveLength(getBrowserProfileTableActionCount(profile, false))

    rerender(actions(true))
    expect(screen.queryByTitle('克隆')).not.toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Cookie 管理' }))
    expect(onManageCookies).toHaveBeenCalledWith({ ...profile, running: true })
    expect(screen.queryByRole('button', { name: /清空/ })).not.toBeInTheDocument()
    expect(screen.getAllByRole('button')).toHaveLength(getBrowserProfileTableActionCount({ ...profile, running: true }, false))

    rerender(actions(false))
    expect(screen.getByTitle('克隆')).toBeEnabled()
  })

  it('opts in, submits the flag, closes on success and resets for the next copy', async () => {
    const user = userEvent.setup()
    render(<CopyDialog />)
    await act(async () => { await user.click(screen.getByText('克隆')) })
    expect(screen.getByRole('checkbox', { name: '复制插件及插件数据' })).not.toBeChecked()
    await act(async () => { await user.click(screen.getByRole('checkbox', { name: '复制插件及插件数据' })) })
    await act(async () => { await user.click(screen.getByRole('button', { name: '确认复制' })) })
    await waitFor(() => expect(copyBrowserProfile).toHaveBeenCalledWith('source', '油猴实例 (副本)', true))
    expect(screen.queryByRole('button', { name: '确认复制' })).not.toBeInTheDocument()
    await act(async () => { await user.click(screen.getByText('克隆')) })
    expect(screen.getByRole('checkbox', { name: '复制插件及插件数据' })).not.toBeChecked()
    await act(async () => { await user.click(screen.getByRole('button', { name: '确认复制' })) })
    expect(copyBrowserProfile).toHaveBeenLastCalledWith('source', '油猴实例 (副本)', false)
  })

  it('requires a stopped source only when copying plugin data', async () => {
    const user = userEvent.setup()
    render(<CopyDialog running />)
    await act(async () => { await user.click(screen.getByText('克隆')) })
    expect(screen.getByRole('button', { name: '确认复制' })).toBeEnabled()
    await act(async () => { await user.click(screen.getByRole('checkbox', { name: '复制插件及插件数据' })) })
    expect(screen.getByRole('button', { name: '确认复制' })).toBeDisabled()
    expect(screen.getByRole('status')).toHaveTextContent('请先停止实例')
  })

  it('encodes the opt-in as protobuf field 3 and keeps legacy requests unchanged', () => {
    const input = { profileId: 'source', newName: 'copy' }
    expect(readFields(encodeBrowserProfileCopyRequest(input)).map(field => field.fieldNumber)).toEqual([1, 2])
    const flag = readFields(encodeBrowserProfileCopyRequest({ ...input, copyExtensions: true })).find(field => field.fieldNumber === 3)!
    expect(decodeVarintField(flag.value)).toBe(1n)
  })
})
