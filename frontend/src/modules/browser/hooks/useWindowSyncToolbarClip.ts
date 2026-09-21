import { useLayoutEffect, type RefObject } from 'react'
import { clipWindowSyncToolbar } from '../api'

// The native window stays large during CSS animation. Its visible/hit-test
// region must instead follow the capsule, otherwise its corners remain opaque.
export function useWindowSyncToolbarClip(ref: RefObject<HTMLElement>) {
  useLayoutEffect(() => {
    const element = ref.current
    if (!element || typeof ResizeObserver === 'undefined') return
    let active = true
    let sending = false
    let pending: { width: number; height: number } | undefined
    let last = ''
    const flush = async () => {
      if (sending) return
      sending = true
      try {
        while (active && pending) {
          const { width, height } = pending
          pending = undefined
          await clipWindowSyncToolbar(width, height)
        }
      } catch (error) {
        if (active) console.error('更新同步工具栏裁剪失败:', error)
      } finally {
        sending = false
      }
    }
    const measure = () => {
      const rect = element.getBoundingClientRect()
      const width = Math.ceil(rect.width), height = Math.ceil(rect.height)
      const key = `${width}:${height}`
      if (width <= 0 || height <= 0 || key === last) return
      last = key
      pending = { width, height }
      void flush()
    }
    const observer = new ResizeObserver(measure)
    observer.observe(element)
    measure()
    return () => { active = false; pending = undefined; observer.disconnect() }
  }, [ref])
}
