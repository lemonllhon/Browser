import { useEffect, useState } from 'react'
import { Copy, Minus, Square, X } from 'lucide-react'
import { getDesktopWindow } from '../backend/desktopWindow'

export function WindowControls() {
  const [maximised, setMaximised] = useState(false)
  const desktopWindow = getDesktopWindow()

  useEffect(() => {
    if (!desktopWindow) return
    let disposed = false
    let timer: number | undefined

    const refreshState = () => {
      void desktopWindow.IsMaximised().then(value => {
        if (!disposed) setMaximised(value)
      }).catch(error => console.error('读取窗口状态失败:', error))
    }
    const scheduleRefresh = () => {
      window.clearTimeout(timer)
      timer = window.setTimeout(refreshState, 80)
    }

    refreshState()
    window.addEventListener('resize', scheduleRefresh)
    window.addEventListener('focus', refreshState)
    return () => {
      disposed = true
      window.clearTimeout(timer)
      window.removeEventListener('resize', scheduleRefresh)
      window.removeEventListener('focus', refreshState)
    }
  }, [desktopWindow])

  const runAction = (action: 'Minimise' | 'ToggleMaximise' | 'Close') => {
    // Close uses the native close event, including the existing confirmation hook.
    void desktopWindow?.[action]().catch(error => console.error('窗口操作失败:', error))
  }

  return (
    <div className="window-controls window-no-drag" role="group" aria-label="窗口控制">
      <button
        type="button"
        className="window-control"
        aria-label="最小化"
        title="最小化"
        disabled={!desktopWindow}
        onClick={() => runAction('Minimise')}
      >
        <Minus aria-hidden="true" size={15} />
      </button>
      <button
        type="button"
        className="window-control"
        aria-label={maximised ? '还原窗口' : '最大化'}
        title={maximised ? '还原窗口' : '最大化'}
        disabled={!desktopWindow}
        onClick={() => runAction('ToggleMaximise')}
      >
        {maximised ? <Copy aria-hidden="true" size={13} /> : <Square aria-hidden="true" size={13} />}
      </button>
      <button
        type="button"
        className="window-control window-control-close"
        aria-label="关闭窗口"
        title="关闭窗口"
        disabled={!desktopWindow}
        onClick={() => runAction('Close')}
      >
        <X aria-hidden="true" size={17} />
      </button>
    </div>
  )
}
