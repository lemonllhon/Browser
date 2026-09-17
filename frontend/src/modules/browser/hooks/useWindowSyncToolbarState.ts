import { useCallback, useEffect, useRef, useState } from 'react'
import { getWindowSyncState, onWindowSyncStateChanged } from '../api'
import type { WindowSyncState } from '../types'

export function useWindowSyncToolbarState() {
  const [state, setState] = useState<WindowSyncState | null>(null)
  const [connection, setConnection] = useState<'connecting' | 'connected' | 'disconnected'>('connecting')
  const [loadingCommand, setLoadingCommand] = useState('')
  const mounted = useRef(false)
  const revision = useRef(0)
  const command = useRef<number | null>(null)
  const polling = useRef(false)

  const acceptState = useCallback((next: WindowSyncState | null, expectedRevision?: number) => {
    if (!mounted.current || (expectedRevision !== undefined && expectedRevision !== revision.current)) return
    revision.current++
    setState(next?.active ? next : null)
    setConnection('connected')
  }, [])

  const loadState = useCallback(async () => {
    if (polling.current || command.current !== null) return
    polling.current = true
    const expected = revision.current
    try {
      acceptState(await getWindowSyncState(), expected)
    } catch {
      // Retain the session and drafts on transport errors. A failure is not Stop.
      if (mounted.current && revision.current === expected) setConnection('disconnected')
    } finally {
      polling.current = false
    }
  }, [acceptState])

  useEffect(() => {
    mounted.current = true
    void loadState()
    const off = onWindowSyncStateChanged(next => acceptState(next))
    const timer = window.setInterval(() => void loadState(), 2500)
    return () => {
      mounted.current = false
      revision.current++
      off()
      window.clearInterval(timer)
    }
  }, [loadState, acceptState])

  const beginCommand = (name: string): number | null => {
    if (command.current !== null) return null
    const ticket = ++revision.current
    command.current = ticket
    setLoadingCommand(name)
    return ticket
  }
  const finishCommand = () => {
    command.current = null
    if (mounted.current) {
      setLoadingCommand('')
      void loadState()
    }
  }

  return { state, connection, loadingCommand, loadState, acceptState, beginCommand, finishCommand }
}
