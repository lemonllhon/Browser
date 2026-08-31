import { act, renderHook } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import type { WorkflowDefinition } from '../model/types'
import { useWorkflowDefinitionHistory } from './useWorkflowDefinitionHistory'

function definition(id: string): WorkflowDefinition {
  return {
    schemaVersion: 1,
    nodes: [{ id, type: 'delay', label: id, x: 0, y: 0, config: { time: 1 } }],
    edges: [],
    variables: {},
    settings: {},
  }
}

function renderHistory(selectedNodeId = 'a') {
  const onSelectedNodeIdChange = vi.fn()
  const onHistoryNavigation = vi.fn()
  const result = renderHook(() => useWorkflowDefinitionHistory({
    createInitialDefinition: () => definition('a'),
    stringifyDefinition: JSON.stringify,
    resolveSelectedNode: (value, selected) => value.nodes.some(node => node.id === selected) ? selected : value.nodes[0]?.id || '',
    selectedNodeId,
    onSelectedNodeIdChange,
    onHistoryNavigation,
  }))
  return { ...result, onSelectedNodeIdChange, onHistoryNavigation }
}

describe('useWorkflowDefinitionHistory', () => {
  it('records edits, ignores serialized no-ops, and clears redo after branching', () => {
    const { result } = renderHistory()
    act(() => result.current.updateDefinition(() => definition('b')))
    expect(result.current.canUndo).toBe(true)
    expect(result.current.saveStatus).toBe('dirty')

    act(() => result.current.undo())
    expect(result.current.definition.nodes[0].id).toBe('a')
    expect(result.current.canRedo).toBe(true)

    act(() => result.current.updateDefinition(() => definition('c')))
    expect(result.current.canRedo).toBe(false)
    const historySize = result.current.history.past.length
    act(() => result.current.updateDefinition(current => ({ ...current })))
    expect(result.current.history.past).toHaveLength(historySize)
  })

  it('supports live edits plus a forced drag checkpoint', () => {
    const { result } = renderHistory()
    const before = definition('a')
    act(() => result.current.updateDefinition(() => definition('moved'), { recordHistory: false }))
    expect(result.current.canUndo).toBe(false)
    act(() => result.current.updateDefinition(current => current, { historySnapshot: before, forceHistory: true }))
    act(() => result.current.undo())
    expect(result.current.definition.nodes[0].id).toBe('a')
  })

  it('replaces definitions without history and synchronizes the ref', () => {
    const { result } = renderHistory()
    act(() => result.current.updateDefinition(() => definition('b')))
    act(() => result.current.replaceDefinition(definition('restored'), 'saved'))
    expect(result.current.definition.nodes[0].id).toBe('restored')
    expect(result.current.definitionRef.current.nodes[0].id).toBe('restored')
    expect(result.current.history).toEqual({ past: [], future: [] })
    expect(result.current.saveStatus).toBe('saved')
  })

  it('caps history at 50 entries and keeps save status independent', () => {
    const { result } = renderHistory()
    for (let index = 0; index < 55; index += 1) {
      act(() => result.current.updateDefinition(() => definition(String(index))))
    }
    expect(result.current.history.past).toHaveLength(50)
    act(() => result.current.setSaveStatus('saved'))
    expect(result.current.saveStatus).toBe('saved')
    expect(result.current.canUndo).toBe(true)
  })

  it('blocks every definition mutation source during commit and admits one matching bypass', () => {
    const { result } = renderHistory()
    let token: string | null = null
    act(() => { token = result.current.acquireMutationLock() })
    expect(token).toBeTruthy()
    expect(result.current.mutationLocked).toBe(true)
    for (const source of ['keyboard', 'node', 'edge', 'recorder', 'picker', 'template', 'import']) {
      act(() => result.current.updateDefinition(() => definition(source)))
    }
    act(() => result.current.replaceDefinition(definition('version-restore'), 'saved'))
    act(() => {
      result.current.undo()
      result.current.redo()
    })
    expect(result.current.definition.nodes[0].id).toBe('a')
    expect(result.current.history.past).toHaveLength(0)
    act(() => result.current.updateDefinition(() => definition('committed'), { historySnapshot: definition('a'), forceHistory: true, mutationBypassToken: token! }))
    expect(result.current.definition.nodes[0].id).toBe('committed')
    expect(result.current.history.past).toHaveLength(1)
    act(() => result.current.releaseMutationLock(token!))
    expect(result.current.mutationLocked).toBe(false)
  })
})
