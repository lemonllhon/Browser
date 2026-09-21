import { useEffect, useRef, useState } from 'react'
import { resizeWindowSyncToolbar } from '../api'

export const collapsedToolbarSize = { width: 300, height: 44 }
export const expandedToolbarWidth = 880
export const panelToolbarHeight = 440
export const toolbarAnimationMs = 260

// Grow the transparent native host before animating the capsule; shrink it only
// after the CSS transition. Keep every native request ordered, even on reversal.
export function useWindowSyncToolbarSize(width: number, height: number) {
  const [visibleSize, setVisibleSize] = useState(collapsedToolbarSize)
  const nativeSize = useRef({ width: 0, height: 0 })
  const resizeQueue = useRef<Promise<unknown>>(Promise.resolve())

  useEffect(() => {
    let current = true
    let cancelWait: (() => void) | undefined
    const waitForAnimation = (duration: number) => new Promise<void>(resolve => {
      const timer = window.setTimeout(() => { cancelWait = undefined; resolve() }, duration)
      cancelWait = () => { window.clearTimeout(timer); resolve() }
    })
    resizeQueue.current = resizeQueue.current.catch(() => {}).then(async () => {
      if (!current) return
      const envelope = {
        width: Math.max(nativeSize.current.width, width),
        height: Math.max(nativeSize.current.height, height),
      }
      if (envelope.width !== nativeSize.current.width || envelope.height !== nativeSize.current.height) {
        await resizeWindowSyncToolbar(envelope.width, envelope.height)
        nativeSize.current = envelope
      }
      if (!current) return
      setVisibleSize({ width, height })
      if (width < nativeSize.current.width || height < nativeSize.current.height) {
        const reducedMotion = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches
        // Allow React to commit the new CSS dimensions before starting the wait.
        await new Promise<void>(resolve => window.requestAnimationFrame(() => resolve()))
        if (!current) return
        if (!reducedMotion) await waitForAnimation(toolbarAnimationMs)
        if (!current) return
        await resizeWindowSyncToolbar(width, height)
        nativeSize.current = { width, height }
      }
    }).catch(error => {
      if (current) console.error('调整同步工具窗大小失败:', error)
    })
    return () => { current = false; cancelWait?.() }
  }, [width, height])

  return visibleSize
}
