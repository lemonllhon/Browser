import { act, renderHook, waitFor } from '@testing-library/react'
import type { DragEvent } from 'react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { BrowserProfile } from '../types'
import { PROFILE_DRAG_COPY_MIME, useBrowserProfileDragCopy } from './useBrowserProfileDragCopy'
import { useBrowserProfileOrderDnD } from './useBrowserProfileOrderDnD'

const mocks = vi.hoisted(() => ({
  getBrowserProfileDragEndpoint: vi.fn(),
  importBrowserProfileDrag: vi.fn(),
  offerBrowserProfileDrag: vi.fn(),
  warning: vi.fn(),
}))

vi.mock('../../../shared/ipc/browserProfileDrag', () => mocks)
vi.mock('../../../shared/components', () => ({ toast: { warning: mocks.warning, error: vi.fn() } }))

const profile = { profileId: 'source-1', profileName: 'A', running: false } as BrowserProfile
const token = `trace-browser-profile-drag:v1:43921:${'a'.repeat(64)}`

function dragEvent(formats: Record<string, string>) {
  const preventDefault = vi.fn()
  const stopPropagation = vi.fn()
  return {
    preventDefault,
    stopPropagation,
    currentTarget: document.createElement('div'),
    clientY: 1,
    dataTransfer: {
      types: Object.keys(formats),
      getData: (format: string) => formats[format] || '',
      setData: (format: string, value: string) => { formats[format] = value },
      dropEffect: 'none',
    },
  } as unknown as DragEvent<HTMLDivElement>
}

describe('cross-window profile drag copy', () => {
  beforeEach(() => {
    vi.resetAllMocks()
    localStorage.clear()
    mocks.getBrowserProfileDragEndpoint.mockResolvedValue(43921)
    mocks.offerBrowserProfileDrag.mockResolvedValue({})
  })

  it('registers the synchronous drag key only for its source profile and ignores same-window drops', async () => {
    const { result } = renderHook(() => useBrowserProfileDragCopy({
      target: {},
      destination: '沿用来源配置',
      onCopied: vi.fn(),
    }))
    await act(async () => {})

    const payload = result.current.prepareCopy(profile)
    expect(payload).toMatch(/^trace-browser-profile-drag:v1:43921:[0-9a-f]{64}$/)
    expect(mocks.offerBrowserProfileDrag).toHaveBeenCalledWith(profile.profileId, payload?.slice(-64))

    const event = dragEvent({ [PROFILE_DRAG_COPY_MIME]: payload! })
    act(() => {
      result.current.handleCopyDragOver(event)
      result.current.handleCopyDrop(event)
      result.current.finishCopy('move')
    })
    expect(event.preventDefault).not.toHaveBeenCalled()
    expect(mocks.importBrowserProfileDrag).not.toHaveBeenCalled()
  })

  it('accepts the plain-text fallback and sends the target filters captured on drop', async () => {
    const onCopied = vi.fn()
    mocks.importBrowserProfileDrag.mockResolvedValue({ profileId: 'new-1', profileName: '实例副本', warnings: [] })
    const { result } = renderHook(() => useBrowserProfileDragCopy({
      target: { groupId: '__ungrouped__', proxyId: '__none__', coreId: 'target-core' },
      destination: '未分组 · 无代理',
      onCopied,
    }))
    const event = dragEvent({ 'text/plain': token })

    act(() => result.current.handleCopyDragOver(event))
    expect(event.dataTransfer.dropEffect).toBe('copy')
    expect(result.current.copyHover).toBe(true)

    act(() => result.current.handleCopyDrop(event))
    expect(event.stopPropagation).toHaveBeenCalled()
    expect(mocks.importBrowserProfileDrag).toHaveBeenCalledWith(token, {
      groupId: '__ungrouped__', proxyId: '__none__', coreId: 'target-core',
    })
    expect(result.current.activity).toEqual({ phase: 'copying', destination: '未分组 · 无代理' })

    await waitFor(() => expect(onCopied).toHaveBeenCalledOnce())
    expect(result.current.activity?.phase).toBe('done')
  })

  it('keeps a running profile available for sorting and rejects unrelated text drops', async () => {
    const { result } = renderHook(() => useBrowserProfileDragCopy({
      target: {},
      destination: '沿用来源配置',
      onCopied: vi.fn(),
    }))
    await act(async () => {})

    expect(result.current.prepareCopy({ ...profile, running: true })).toBeUndefined()
    result.current.finishCopy('move')
    expect(mocks.warning).not.toHaveBeenCalled()
    expect(mocks.offerBrowserProfileDrag).not.toHaveBeenCalled()
    const event = dragEvent({ 'text/plain': 'abc' })
    act(() => result.current.handleCopyDrop(event))
    expect(mocks.importBrowserProfileDrag).not.toHaveBeenCalled()
  })

  it('reorders a same-window drag even when it also carries a copy token', () => {
    const other = { ...profile, profileId: 'source-2', profileName: 'B' }
    const profiles = [profile, other]
    const { result } = renderHook(() => useBrowserProfileOrderDnD({
      profiles,
      prepareCopy: () => token,
      finishCopy: vi.fn(),
    }))
    const event = dragEvent({})
    act(() => result.current.renderProfileDragHandle(profile).props.onDragStart(event))
    expect(event.dataTransfer.effectAllowed).toBe('copyMove')
    expect(event.dataTransfer.getData('text/plain')).toBe(token)
    act(() => {
      result.current.handleProfileDragOver(event, other.profileId, 'table')
      result.current.handleProfileDrop(event, other.profileId, 'table', profiles)
    })
    expect(event.dataTransfer.dropEffect).toBe('move')
    expect(result.current.profileOrder).toEqual([other.profileId, profile.profileId])
  })
})
