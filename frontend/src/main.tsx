import ReactDOM from 'react-dom/client'
import App from './App'
import { ThemeProvider } from './shared/theme'
import { WindowSyncFloatingToolbar } from './modules/browser/components/WindowSyncFloatingToolbar'
import { WindowSyncMasterClosedPrompt } from './modules/browser/components/WindowSyncMasterClosedPrompt'
import { initializeDesktopRuntime } from './shared/backend/desktopWindow'
import './index.css'

type WailsRuntimeWindow = Window & {
  _wails?: {
    invoke?: (message: string) => void
  }
  chrome?: {
    webview?: {
      postMessage?: (message: string) => void
    }
  }
  webkit?: {
    messageHandlers?: {
      external?: {
        postMessage?: (message: string) => void
      }
    }
  }
  wails?: {
    invoke?: (message: string) => void
  }
}

function notifyWailsRuntimeReady() {
  const appWindow = window as WailsRuntimeWindow
  const invoke = appWindow._wails?.invoke
    ?? appWindow.chrome?.webview?.postMessage?.bind(appWindow.chrome.webview)
    ?? appWindow.webkit?.messageHandlers?.external?.postMessage?.bind(appWindow.webkit.messageHandlers.external)
    ?? appWindow.wails?.invoke

  try {
    invoke?.('wails:runtime:ready')
  } catch (error) {
    if (window.location.hostname !== '127.0.0.1' && window.location.hostname !== 'localhost') {
      console.warn('Wails3 runtime ready fallback failed:', error)
    }
  }
}

function applyRpaDesignerBootstrapRoute(searchParams: URLSearchParams) {
  if (searchParams.get('rpaDesigner') !== '1') {
    return
  }

  const workflowId = searchParams.get('workflowId')?.trim() || ''
  const designerPath = workflowId
    ? `/browser/rpa/designer/${encodeURIComponent(workflowId)}`
    : '/browser/rpa/designer'
  window.history.replaceState(null, '', designerPath)
}

async function bootstrap() {
  await initializeDesktopRuntime().catch(error => {
    console.error('初始化桌面窗口运行时失败:', error)
  })
  notifyWailsRuntimeReady()
  ;(window as Window & { __ANT_APP_BOOTED__?: boolean }).__ANT_APP_BOOTED__ = true

  const searchParams = new URLSearchParams(window.location.search)
  const isWindowSyncToolbar = searchParams.get('toolbar') === '1'
  const isWindowSyncPrompt = searchParams.get('windowSyncPrompt') === 'master-closed'
  const isRpaDesigner = searchParams.get('rpaDesigner') === '1'
  const isRpaAssistantFixture = import.meta.env.DEV && searchParams.get('rpaAssistantFixture') === '1'

  if (!isWindowSyncToolbar && !isWindowSyncPrompt && isRpaDesigner) {
    applyRpaDesignerBootstrapRoute(searchParams)
  }

  const RpaAssistantFixture = isRpaAssistantFixture
    ? (await import('./modules/browser/rpa-assistant/RpaAssistantE2EFixture')).RpaAssistantE2EFixture
    : null
  ReactDOM.createRoot(document.getElementById('root')!).render(
    isWindowSyncToolbar ? (
      <WindowSyncFloatingToolbar />
    ) : isWindowSyncPrompt ? (
      <ThemeProvider>
        <WindowSyncMasterClosedPrompt />
      </ThemeProvider>
    ) : RpaAssistantFixture ? (
      <RpaAssistantFixture />
    ) : (
      <App />
    ),
  )
}

void bootstrap()

