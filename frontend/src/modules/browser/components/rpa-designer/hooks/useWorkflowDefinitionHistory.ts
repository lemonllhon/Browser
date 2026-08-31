import { useCallback, useEffect, useRef, useState, type Dispatch, type SetStateAction } from 'react'
import { cloneConfig } from '../model/configValue'
import type { DefinitionChangeHandler, DefinitionChangeOptions, DefinitionHistoryState, WorkflowDefinition } from '../model/types'

export type SaveStatus = 'idle' | 'dirty' | 'saving' | 'saved'

type Options = {
  createInitialDefinition: () => WorkflowDefinition
  stringifyDefinition: (definition: WorkflowDefinition) => string
  resolveSelectedNode: (definition: WorkflowDefinition, selectedNodeId: string) => string
  selectedNodeId: string
  onSelectedNodeIdChange: (nodeId: string) => void
  onHistoryNavigation: () => void
}

export type WorkflowDefinitionHistory = {
  definition: WorkflowDefinition
  definitionRef: React.MutableRefObject<WorkflowDefinition>
  history: DefinitionHistoryState
  saveStatus: SaveStatus
  setSaveStatus: Dispatch<SetStateAction<SaveStatus>>
  updateDefinition: DefinitionChangeHandler
  replaceDefinition: (definition: WorkflowDefinition, saveStatus: SaveStatus, options?: { forceWhileLocked?: boolean }) => void
  undo: () => void
  redo: () => void
  canUndo: boolean
  canRedo: boolean
  mutationLocked: boolean
  acquireMutationLock: () => string | null
  releaseMutationLock: (token: string) => void
}

export function useWorkflowDefinitionHistory({
  createInitialDefinition,
  stringifyDefinition,
  resolveSelectedNode,
  selectedNodeId,
  onSelectedNodeIdChange,
  onHistoryNavigation,
}: Options): WorkflowDefinitionHistory {
  const [definition, setDefinition] = useState<WorkflowDefinition>(createInitialDefinition)
  const [history, setHistory] = useState<DefinitionHistoryState>({ past: [], future: [] })
  const [saveStatus, setSaveStatus] = useState<SaveStatus>('idle')
  const [mutationLocked, setMutationLocked] = useState(false)
  const definitionRef = useRef(definition)
  const mutationLockRef = useRef('')

  useEffect(() => {
    definitionRef.current = definition
  }, [definition])

  const updateDefinition = useCallback((updater: (current: WorkflowDefinition) => WorkflowDefinition, options: DefinitionChangeOptions = {}) => {
    if (mutationLockRef.current && options.mutationBypassToken !== mutationLockRef.current) return
    const recordHistory = options.recordHistory ?? true
    setDefinition(current => {
      const next = updater(current)
      if (!options.forceHistory && stringifyDefinition(next) === stringifyDefinition(current)) return current
      if (recordHistory) {
        const historyEntry = cloneConfig(options.historySnapshot || current)
        setHistory(currentHistory => ({
          past: [...currentHistory.past.slice(-49), historyEntry],
          future: [],
        }))
      }
      setSaveStatus('dirty')
      definitionRef.current = next
      return next
    })
  }, [stringifyDefinition])

  const replaceDefinition = useCallback((nextDefinition: WorkflowDefinition, nextSaveStatus: SaveStatus, options: { forceWhileLocked?: boolean } = {}) => {
    if (mutationLockRef.current && !options.forceWhileLocked) return
    mutationLockRef.current = ''
    setMutationLocked(false)
    definitionRef.current = nextDefinition
    setDefinition(nextDefinition)
    setHistory({ past: [], future: [] })
    setSaveStatus(nextSaveStatus)
  }, [])

  const undo = useCallback(() => {
    if (mutationLockRef.current) return
    setHistory(currentHistory => {
      const previous = currentHistory.past[currentHistory.past.length - 1]
      if (!previous) return currentHistory
      const currentDefinition = definitionRef.current
      const restored = cloneConfig(previous)
      setDefinition(() => {
        setSaveStatus('dirty')
        return restored
      })
      definitionRef.current = restored
      onSelectedNodeIdChange(resolveSelectedNode(previous, selectedNodeId))
      onHistoryNavigation()
      return {
        past: currentHistory.past.slice(0, -1),
        future: [cloneConfig(currentDefinition), ...currentHistory.future.slice(0, 49)],
      }
    })
  }, [onHistoryNavigation, onSelectedNodeIdChange, resolveSelectedNode, selectedNodeId])

  const redo = useCallback(() => {
    if (mutationLockRef.current) return
    setHistory(currentHistory => {
      const next = currentHistory.future[0]
      if (!next) return currentHistory
      const currentDefinition = definitionRef.current
      const restored = cloneConfig(next)
      setDefinition(() => {
        setSaveStatus('dirty')
        return restored
      })
      definitionRef.current = restored
      onSelectedNodeIdChange(resolveSelectedNode(next, selectedNodeId))
      onHistoryNavigation()
      return {
        past: [...currentHistory.past.slice(-49), cloneConfig(currentDefinition)],
        future: currentHistory.future.slice(1),
      }
    })
  }, [onHistoryNavigation, onSelectedNodeIdChange, resolveSelectedNode, selectedNodeId])

  const acquireMutationLock = useCallback(() => {
    if (mutationLockRef.current) return null
    const token = globalThis.crypto?.randomUUID?.() || `definition-lock-${Date.now().toString(36)}-${Math.random().toString(36).slice(2)}`
    mutationLockRef.current = token
    setMutationLocked(true)
    return token
  }, [])

  const releaseMutationLock = useCallback((token: string) => {
    if (!token || mutationLockRef.current !== token) return
    mutationLockRef.current = ''
    setMutationLocked(false)
  }, [])

  return {
    definition,
    definitionRef,
    history,
    saveStatus,
    setSaveStatus,
    updateDefinition,
    replaceDefinition,
    undo,
    redo,
    canUndo: history.past.length > 0,
    canRedo: history.future.length > 0,
    mutationLocked,
    acquireMutationLock,
    releaseMutationLock,
  }
}
