import type { MouseEvent } from 'react'

type DesktopWindow = {
  Minimise(): Promise<void>
  ToggleMaximise(): Promise<void>
  IsMaximised(): Promise<boolean>
  Close(): Promise<void>
}

type DesktopRuntimeWindow = Window & {
  _wails?: { invoke?: (message: string) => void }
  chrome?: { webview?: { postMessage?: (message: string) => void } }
  webkit?: { messageHandlers?: { external?: { postMessage?: (message: string) => void } } }
  wails?: { Window?: DesktopWindow; invoke?: (message: string) => void }
}

let runtimeReady: Promise<void> | undefined

// Wails injects only its native bridge. Load its bundled runtime before React
// mounts so window controls and the Proto IPC event hook see the complete API.
export function initializeDesktopRuntime(): Promise<void> {
  const appWindow = window as DesktopRuntimeWindow
  if (getDesktopWindow() || !(
    appWindow._wails?.invoke || appWindow.chrome?.webview?.postMessage ||
    appWindow.webkit?.messageHandlers?.external?.postMessage || appWindow.wails?.invoke
  )) {
    return Promise.resolve()
  }

  if (!runtimeReady) {
    // The native host serves an ES module; leave its URL out of Vite's bundle.
    const runtimeURL = '/wails/runtime.js'
    runtimeReady = import(/* @vite-ignore */ runtimeURL).then(runtime => {
      if (!runtime.Window) throw new Error('桌面窗口接口未就绪')
      if (!getDesktopWindow()) {
        appWindow.wails = { ...appWindow.wails, Window: runtime.Window as DesktopWindow }
      }
    }).catch(error => {
      runtimeReady = undefined
      throw error
    })
  }
  return runtimeReady
}

// This API targets the current webview, including the independent designer.
export function getDesktopWindow(): DesktopWindow | undefined {
  return (window as DesktopRuntimeWindow).wails?.Window
}

export function handleTitlebarDoubleClick(event: MouseEvent<HTMLElement>) {
  const target = event.target
  if (!(target instanceof Element) || event.button !== 0) return
  if (getComputedStyle(target).getPropertyValue('--wails-draggable').trim() !== 'drag') return

  void getDesktopWindow()?.ToggleMaximise().catch(error => {
    console.error('切换窗口最大化状态失败:', error)
  })
}
