import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const loadRuntime = vi.hoisted(() => vi.fn())

const currentWindow = () => ({
  Minimise: vi.fn().mockResolvedValue(undefined),
  ToggleMaximise: vi.fn().mockResolvedValue(undefined),
  IsMaximised: vi.fn().mockResolvedValue(false),
  Close: vi.fn().mockResolvedValue(undefined),
})

beforeEach(() => {
  vi.resetModules()
  vi.doUnmock('/wails/runtime.js')
  vi.doMock('/wails/runtime.js', () => loadRuntime())
  loadRuntime.mockReset()
  vi.stubGlobal('_wails', undefined)
  vi.stubGlobal('wails', undefined)
  vi.stubGlobal('chrome', undefined)
  vi.stubGlobal('webkit', undefined)
})

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('desktop window startup', () => {
  it.each(['windows', 'macos', 'linux'] as const)('initializes the %s native bridge', async platform => {
    const nativeWindow = currentWindow()
    if (platform === 'windows') {
      vi.stubGlobal('chrome', { webview: { postMessage: vi.fn() } })
    } else {
      // WKWebView and WebKitGTK expose the WebKit message handler.
      vi.stubGlobal('webkit', { messageHandlers: { external: { postMessage: vi.fn() } } })
    }
    loadRuntime.mockResolvedValue({ Window: nativeWindow })
    const { initializeDesktopRuntime, getDesktopWindow } = await import('./desktopWindow')
    await initializeDesktopRuntime()
    expect(getDesktopWindow()).toBe(nativeWindow)
    expect(loadRuntime).toHaveBeenCalledOnce()
  })

  it('keeps ordinary browser previews independent of the native runtime', async () => {
    const { initializeDesktopRuntime, getDesktopWindow } = await import('./desktopWindow')
    await initializeDesktopRuntime()
    expect(getDesktopWindow()).toBeUndefined()
    expect(loadRuntime).not.toHaveBeenCalled()
  })

  it('loads the runtime from the native host before enabling all three controls', async () => {
    // The packaged WebView initially has only the core bridge, not wails.Window.
    vi.stubGlobal('_wails', { invoke: vi.fn() })
    vi.stubGlobal('wails', {})
    const nativeWindow = currentWindow()
    let finishLoading!: (module: { Window: typeof nativeWindow }) => void
    loadRuntime.mockImplementation(() => new Promise(resolve => { finishLoading = resolve }))
    const { initializeDesktopRuntime, getDesktopWindow } = await import('./desktopWindow')
    const ready = initializeDesktopRuntime()
    expect(initializeDesktopRuntime()).toBe(ready)
    expect(getDesktopWindow()).toBeUndefined()

    await waitFor(() => expect(loadRuntime).toHaveBeenCalledOnce())
    finishLoading({ Window: nativeWindow })
    await ready

    const { WindowControls } = await import('../layout/WindowControls')
    render(<WindowControls />)
    await waitFor(() => expect(nativeWindow.IsMaximised).toHaveBeenCalledOnce())
    for (const name of ['最小化', '最大化', '关闭窗口']) {
      const button = screen.getByRole('button', { name })
      expect(button).toBeEnabled()
      fireEvent.click(button)
    }
    expect(nativeWindow.Minimise).toHaveBeenCalledOnce()
    expect(nativeWindow.ToggleMaximise).toHaveBeenCalledOnce()
    expect(nativeWindow.Close).toHaveBeenCalledOnce()
    expect(loadRuntime).toHaveBeenCalledOnce()
  })

  it('reuses an existing current-window runtime without replacing event handlers', async () => {
    const nativeWindow = currentWindow()
    vi.stubGlobal('wails', { Window: nativeWindow })
    const { initializeDesktopRuntime, getDesktopWindow } = await import('./desktopWindow')
    await initializeDesktopRuntime()
    expect(getDesktopWindow()).toBe(nativeWindow)
    expect(loadRuntime).not.toHaveBeenCalled()
  })

  it('preserves the read-only Window export installed by the bundled Wails runtime', async () => {
    vi.stubGlobal('_wails', { invoke: vi.fn() })
    const nativeWindow = currentWindow()
    const runtime = Object.defineProperty({}, 'Window', { get: () => nativeWindow })
    loadRuntime.mockImplementation(() => {
      vi.stubGlobal('wails', runtime)
      return runtime
    })
    const { initializeDesktopRuntime, getDesktopWindow } = await import('./desktopWindow')
    await initializeDesktopRuntime()
    expect(getDesktopWindow()).toBe(nativeWindow)
    expect(Object.getOwnPropertyDescriptor(runtime, 'Window')?.set).toBeUndefined()
  })

  it('reports a failed load instead of pretending the window controls are ready', async () => {
    vi.stubGlobal('chrome', { webview: { postMessage: vi.fn() } })
    loadRuntime.mockRejectedValue(new Error('加载桌面窗口运行时失败'))
    const { initializeDesktopRuntime, getDesktopWindow } = await import('./desktopWindow')
    await expect(initializeDesktopRuntime()).rejects.toThrow()
    expect(getDesktopWindow()).toBeUndefined()
  })

  it('does not accept a successful response that fails to expose the window API', async () => {
    vi.stubGlobal('_wails', { invoke: vi.fn() })
    loadRuntime.mockResolvedValue({ Window: undefined })
    const { initializeDesktopRuntime } = await import('./desktopWindow')
    await expect(initializeDesktopRuntime()).rejects.toThrow('桌面窗口接口未就绪')
  })
})
