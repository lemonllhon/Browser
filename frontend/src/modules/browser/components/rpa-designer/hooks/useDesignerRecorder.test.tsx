import { act, renderHook, waitFor } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import {
  getRpaDesignerRecorderResult,
  startRpaDesignerRecorder,
  stopRpaDesignerRecorder,
} from '../../../../../shared/backend/client'
import type { WorkflowDefinition } from '../model/types'
import { useDesignerRecorder } from './useDesignerRecorder'

vi.mock('../../../../../shared/backend/client', () => ({
  getRpaDesignerRecorderResult: vi.fn(),
  startRpaDesignerRecorder: vi.fn(),
  stopRpaDesignerRecorder: vi.fn(),
}))

vi.mock('../../../../../shared/components', () => ({
  toast: {
    success: vi.fn(),
    warning: vi.fn(),
    error: vi.fn(),
    info: vi.fn(),
  },
}))

const getRecorderResultMock = vi.mocked(getRpaDesignerRecorderResult)
const startRecorderMock = vi.mocked(startRpaDesignerRecorder)
const stopRecorderMock = vi.mocked(stopRpaDesignerRecorder)

const baseDefinition: WorkflowDefinition = {
  schemaVersion: 1,
  nodes: [{ id: 'trigger', type: 'trigger', label: 'Trigger', x: 0, y: 0, config: {} }],
  edges: [],
  variables: {},
  settings: {},
}

const session = {
  profileId: 'profile-1',
  profileName: 'Profile 1',
  debugPort: 9222,
  targetId: 'target-1',
  targetUrl: 'https://example.com',
  title: 'Example',
  connected: true,
  selectorActive: false,
  recorderActive: true,
}

function storedRecorder(active: boolean, events: unknown[] = []) {
  window.localStorage.setItem('trace:rpa-designer:recorder:workflow-1', JSON.stringify({
    profileId: 'profile-1',
    active,
    events,
    appliedEventIds: [],
  }))
}

function renderRecorder(options: { running?: boolean } = {}) {
  const updateDefinition = vi.fn()
  const setActionBusy = vi.fn()
  const onSelectNode = vi.fn()
  const onOpenWorkflows = vi.fn()
  const definitionRef = { current: baseDefinition }
  const hook = renderHook(() => useDesignerRecorder({
    workflowId: 'workflow-1',
    profiles: [{ profileId: 'profile-1', running: options.running ?? true }],
    resolvedProfileId: 'profile-1',
    definitionRef,
    updateDefinition,
    setActionBusy,
    onSelectNode,
    onOpenWorkflows,
  }))
  return { ...hook, updateDefinition, setActionBusy, onSelectNode, onOpenWorkflows }
}

describe('useDesignerRecorder', () => {
  beforeEach(() => {
    window.localStorage.clear()
    getRecorderResultMock.mockReset().mockResolvedValue({ active: false, events: [] })
    startRecorderMock.mockReset().mockResolvedValue(session)
    stopRecorderMock.mockReset().mockResolvedValue({ active: false, events: [] })
  })

  it('restores persisted drafts and reinjects the recorder script', async () => {
    getRecorderResultMock
      .mockResolvedValueOnce({ active: false, events: [] })
      .mockResolvedValue({ active: true, events: [] })
    storedRecorder(true, [{
      id: 'event-1',
      type: 'click',
      timestamp: '2026-08-30T00:00:00.000Z',
      url: 'https://example.com',
      title: 'Example',
      selector: '#buy',
    }])

    const { result } = renderRecorder()

    await waitFor(() => expect(result.current.recorder.active).toBe(true))
    expect(startRecorderMock).toHaveBeenCalledWith('profile-1')
    expect(result.current.recorder.restoreRequested).toBe(false)
    expect(result.current.recorder.events).toHaveLength(1)
  })

  it('recovers an active backend session and merges its events', async () => {
    getRecorderResultMock.mockResolvedValue({
      active: true,
      events: [{
        id: 'event-1',
        type: 'click',
        timestamp: '2026-08-30T00:00:00.000Z',
        url: 'https://example.com',
        title: 'Example',
        selector: '#buy',
      }],
    })

    const { result, unmount } = renderRecorder()

    await waitFor(() => expect(result.current.recorder.active).toBe(true))
    expect(result.current.recorder.events.map(event => event.id)).toEqual(['event-1'])
    expect(startRecorderMock).not.toHaveBeenCalled()
    unmount()
  })

  it('stops an active recorder before clearing its draft', async () => {
    getRecorderResultMock
      .mockResolvedValueOnce({ active: false, events: [] })
      .mockResolvedValue({ active: true, events: [] })
    const { result } = renderRecorder()
    await waitFor(() => expect(getRecorderResultMock).toHaveBeenCalled())

    await act(async () => result.current.start())
    await waitFor(() => expect(result.current.recorder.active).toBe(true))
    await act(async () => result.current.clear())

    expect(stopRecorderMock).toHaveBeenCalledWith('profile-1')
    expect(result.current.recorder.active).toBe(false)
    expect(result.current.recorder.events).toEqual([])
    expect(result.current.recorder.appliedEventIds).toEqual([])
  })

  it('appends new recorded events through definition history callbacks', async () => {
    storedRecorder(false, [{
      id: 'event-1',
      type: 'click',
      timestamp: '2026-08-30T00:00:00.000Z',
      url: 'https://example.com',
      title: 'Example',
      selector: '#buy',
    }])
    const { result, updateDefinition, onSelectNode, onOpenWorkflows } = renderRecorder()
    await waitFor(() => expect(result.current.recorder.events).toHaveLength(1))

    act(() => result.current.appendEvents())

    expect(updateDefinition).toHaveBeenCalledWith(expect.any(Function), expect.objectContaining({ forceHistory: true }))
    expect(onSelectNode).toHaveBeenCalledWith(expect.stringContaining('event-click'))
    expect(onOpenWorkflows).toHaveBeenCalled()
    expect(result.current.recorder.appliedEventIds).toEqual(['event-1'])
  })
})
