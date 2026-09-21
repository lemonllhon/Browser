import { useLayoutEffect, type RefObject } from 'react'
import { clipWindowSyncToolbar } from '../api'

// Track painted bounds, not the larger native animation host. Show the hidden
// host only after layout/fonts and a paint opportunity, never on navigation.
export function useWindowSyncToolbarClip(ref: RefObject<HTMLElement>) {
  useLayoutEffect(() => {
    const element = ref.current
    if (!element) return
    let active = true
    let sending = false
    let pending: { width: number; height: number } | undefined
    let paintReady = false
    let presented = false
    let last = ''
    let frame = 0
    let fallback = 0
    let retry = 0
    const flush = async () => {
      if (sending) return
      sending = true
      try {
        while (active && pending) {
          const { width, height } = pending
          pending = undefined
          const ready = paintReady && !presented
          await clipWindowSyncToolbar(width, height, ready)
          if (ready) presented = true
        }
      } catch (error) {
        if (active) {
          console.error('更新同步工具栏裁剪失败:', error)
          // A transient bridge failure must not leave the new toolbar hidden.
          retry = window.setTimeout(() => measure(true), 300)
        }
      } finally {
        sending = false
      }
    }
    const measure = (force = false) => {
      if (!active) return
      const rect = element.getBoundingClientRect()
      const width = Math.ceil(rect.width), height = Math.ceil(rect.height)
      const key = `${width}:${height}`
      if (width <= 0 || height <= 0 || (!force && key === last)) return
      last = key
      pending = { width, height }
      void flush()
    }
    const observer = typeof ResizeObserver === 'undefined' ? undefined : new ResizeObserver(() => measure())
    observer?.observe(element)
    measure()
    const acknowledgePaint = () => {
      if (!active || paintReady) return
      paintReady = true
      window.clearTimeout(fallback)
      window.cancelAnimationFrame(frame)
      measure(true)
    }
    void Promise.resolve(document.fonts?.ready).then(() => {
      if (!active) return
      frame = window.requestAnimationFrame(() => {
        frame = window.requestAnimationFrame(acknowledgePaint)
      })
      // Hidden WebKit/WebView surfaces may suspend rAF. Fonts and forced layout
      // are already ready; give that surface a render task before revealing it.
      fallback = window.setTimeout(acknowledgePaint, 120)
    })
    return () => {
      active = false
      pending = undefined
      observer?.disconnect()
      window.cancelAnimationFrame(frame)
      window.clearTimeout(fallback)
      window.clearTimeout(retry)
    }
  }, [ref])
}
