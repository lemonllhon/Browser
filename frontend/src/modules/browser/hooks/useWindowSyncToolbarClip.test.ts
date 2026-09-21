import { act, renderHook, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { useWindowSyncToolbarClip } from './useWindowSyncToolbarClip'

const clip = vi.hoisted(() => vi.fn())
vi.mock('../api', () => ({ clipWindowSyncToolbar: clip }))
let measure: () => void
const disconnect = vi.fn()
beforeEach(() => {
  clip.mockReset().mockResolvedValue(true)
  disconnect.mockReset()
  vi.stubGlobal('ResizeObserver', class {
    constructor(callback: () => void) { measure = callback }
    observe() {}
    disconnect = disconnect
  })
})
afterEach(() => { vi.unstubAllGlobals() })

it('follows painted bounds and coalesces frames while native clipping is in flight', async () => {
  let finish!: (value: boolean) => void
  clip.mockReturnValueOnce(new Promise(resolve => { finish = resolve }))
  const element = document.createElement('main')
  let width = 300, height = 44
  element.getBoundingClientRect = () => ({ width, height } as DOMRect)
  const { unmount } = renderHook(() => useWindowSyncToolbarClip({ current: element }))
  expect(clip).toHaveBeenCalledWith(300, 44)
  act(() => { width = 401; measure(); width = 533.2; height = 216.8; measure() })
  expect(clip).toHaveBeenCalledTimes(1)
  await act(async () => finish(true))
  expect(clip).toHaveBeenLastCalledWith(534, 217)
  expect(clip).toHaveBeenCalledTimes(2)
  act(() => measure())
  expect(clip).toHaveBeenCalledTimes(2)
  act(() => { width = 300; height = 44; measure() })
  await waitFor(() => expect(clip).toHaveBeenLastCalledWith(300, 44))
  unmount()
  expect(disconnect).toHaveBeenCalledOnce()
})

it('does not apply queued clipping to a closed toolbar', async () => {
  let finish!: (value: boolean) => void
  clip.mockReturnValueOnce(new Promise(resolve => { finish = resolve }))
  const element = document.createElement('main')
  let width = 300
  element.getBoundingClientRect = () => ({ width, height: 44 } as DOMRect)
  const { unmount } = renderHook(() => useWindowSyncToolbarClip({ current: element }))
  act(() => { width = 880; measure() })
  unmount()
  await act(async () => finish(true))
  expect(clip).toHaveBeenCalledTimes(1)
})
