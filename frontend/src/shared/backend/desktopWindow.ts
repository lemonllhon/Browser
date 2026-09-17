import type { MouseEvent } from 'react'

type DesktopWindow = {
  Minimise(): Promise<void>
  ToggleMaximise(): Promise<void>
  IsMaximised(): Promise<boolean>
  Close(): Promise<void>
}

// Wails injects this API before the app boots. It targets the current webview,
// so controls in the independent designer window never affect the main window.
export function getDesktopWindow(): DesktopWindow | undefined {
  return (window as Window & { wails?: { Window?: DesktopWindow } }).wails?.Window
}

export function handleTitlebarDoubleClick(event: MouseEvent<HTMLElement>) {
  const target = event.target
  if (!(target instanceof Element) || event.button !== 0) return
  if (getComputedStyle(target).getPropertyValue('--wails-draggable').trim() !== 'drag') return

  void getDesktopWindow()?.ToggleMaximise().catch(error => {
    console.error('切换窗口最大化状态失败:', error)
  })
}
