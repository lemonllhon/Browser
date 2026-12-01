import { useCallback, useEffect, useRef, useState } from 'react'
import type { DragEvent } from 'react'
import { toast } from '../../../shared/components'
import {
  getBrowserProfileDragEndpoint,
  importBrowserProfileDrag,
  offerBrowserProfileDrag,
  type BrowserProfileDragResult,
  type BrowserProfileDragTarget,
} from '../../../shared/ipc/browserProfileDrag'
import type { BrowserProfile } from '../types'

export const PROFILE_DRAG_COPY_MIME = 'application/x-trace-profile-copy'
const profileDragTokenPattern = /^trace-browser-profile-drag:v1:[1-9][0-9]{0,4}:[0-9a-f]{64}$/

type CopyActivity =
  | { phase: 'copying'; destination: string }
  | { phase: 'done'; result: BrowserProfileDragResult }
  | { phase: 'error'; message: string }

type UseBrowserProfileDragCopyOptions = {
  target: BrowserProfileDragTarget
  destination: string
  onCopied: () => void
}

export function useBrowserProfileDragCopy({ target, destination, onCopied }: UseBrowserProfileDragCopyOptions) {
  const port = useRef<number>()
  const localDrag = useRef(false)
  const unavailableMessage = useRef('')
  const copying = useRef(false)
  const [copyHover, setCopyHover] = useState(false)
  const [activity, setActivity] = useState<CopyActivity | null>(null)

  const loadEndpoint = useCallback(() => {
    void getBrowserProfileDragEndpoint().then(value => { port.current = value }).catch(() => {
      // Same-window ordering is available while the copy endpoint is unavailable.
    })
  }, [])

  useEffect(loadEndpoint, [loadEndpoint])

  const prepareCopy = useCallback((profile: BrowserProfile): string | undefined => {
    localDrag.current = true
    unavailableMessage.current = ''
    if (profile.running) {
      unavailableMessage.current = '请先停止这个浏览器实例，再拖到另一个 Trace Browser 窗口。'
      return
    }
    if (!port.current) {
      unavailableMessage.current = '暂时无法跨窗口复制实例，请稍后重试。'
      loadEndpoint()
      return
    }
    const bytes = window.crypto.getRandomValues(new Uint8Array(32))
    const key = Array.from(bytes, byte => byte.toString(16).padStart(2, '0')).join('')
    void offerBrowserProfileDrag(profile.profileId, key).catch(error => {
      toast.error(error instanceof Error ? error.message : '无法准备实例复制，请重新拖拽。')
    })
    return `trace-browser-profile-drag:v1:${port.current}:${key}`
  }, [loadEndpoint])

  const finishCopy = useCallback((dropEffect: DataTransfer['dropEffect']) => {
    localDrag.current = false
    if (dropEffect !== 'move' && unavailableMessage.current) {
      toast.warning(unavailableMessage.current)
    }
    unavailableMessage.current = ''
  }, [])

  const handleCopyDragOver = (event: DragEvent<HTMLDivElement>) => {
    if (localDrag.current) return
    const types = Array.from(event.dataTransfer.types)
    if (!types.includes(PROFILE_DRAG_COPY_MIME) && !types.includes('text/plain')) return
    event.preventDefault()
    event.dataTransfer.dropEffect = copying.current ? 'none' : 'copy'
    setCopyHover(!copying.current)
  }

  const handleCopyDragLeave = (event: DragEvent<HTMLDivElement>) => {
    if (!(event.relatedTarget instanceof Node) || !event.currentTarget.contains(event.relatedTarget)) {
      setCopyHover(false)
    }
  }

  const handleCopyDrop = (event: DragEvent<HTMLDivElement>) => {
    setCopyHover(false)
    if (localDrag.current) return
    const token = event.dataTransfer.getData(PROFILE_DRAG_COPY_MIME) || event.dataTransfer.getData('text/plain')
    if (!profileDragTokenPattern.test(token)) return
    event.preventDefault()
    event.stopPropagation()
    if (copying.current) return
    copying.current = true
    setActivity({ phase: 'copying', destination })
    void importBrowserProfileDrag(token, target).then(result => {
      setActivity({ phase: 'done', result })
      onCopied()
    }).catch(error => {
      setActivity({ phase: 'error', message: error instanceof Error ? error.message : '请从源窗口重新拖拽实例。' })
    }).finally(() => {
      copying.current = false
    })
  }

  return {
    copyHover,
    activity,
    clearActivity: () => setActivity(null),
    prepareCopy,
    finishCopy,
    handleCopyDragOver,
    handleCopyDragLeave,
    handleCopyDrop,
  }
}
