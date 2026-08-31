import { act, renderHook } from '@testing-library/react'
import { Square } from 'lucide-react'
import type { PointerEvent as ReactPointerEvent } from 'react'
import { describe, expect, it, vi } from 'vitest'
import type { DefinitionChangeHandler, WorkflowDefinition } from '../model/types'
import type { BlockTemplate, DesignerCanvasControllerProps } from './types'
import { useDesignerCanvasController } from './useDesignerCanvasController'

const template: BlockTemplate = {
  type: 'delay',
  label: 'Delay',
  group: '通用',
  icon: Square,
  description: 'Delay',
  defaultConfig: {},
  automaCategory: 'general',
  automaId: 'delay',
  docsUrl: '',
  editComponent: 'EditDelay',
  runnerHandler: 'delay',
  registryStatus: 'aligned',
}
const definition: WorkflowDefinition = {
  schemaVersion: 1,
  nodes: [{ id: 'node-1', type: 'delay', label: 'Delay', x: 100, y: 120, config: {} }],
  edges: [],
  variables: {},
  settings: {},
}

function props(onDefinitionChange: DefinitionChangeHandler): DesignerCanvasControllerProps {
  return {
    workflowId: 'workflow-1',
    definition,
    designerRun: null,
    selectedNodeId: 'node-1',
    connectSourceId: '',
    blockTemplates: [template],
    normalizeBlockType: value => String(value),
    controlFlowBlockTypes: new Set(),
    onDefinitionChange,
    onUndo: vi.fn(),
    onRedo: vi.fn(),
    onSelectNode: vi.fn(),
    onSelectedNodeIdsChange: vi.fn(),
    onConnectSourceChange: vi.fn(),
    onCanvasInteraction: vi.fn(),
  }
}

describe('designer canvas controller', () => {
  it('captures the pointer and records one drag history snapshot on release', () => {
    const onDefinitionChange = vi.fn<Parameters<DefinitionChangeHandler>, ReturnType<DefinitionChangeHandler>>()
    const { result } = renderHook(() => useDesignerCanvasController(props(onDefinitionChange)))
    const target = document.createElement('div')
    const setPointerCapture = vi.fn()
    const releasePointerCapture = vi.fn()
    Object.assign(target, { setPointerCapture, releasePointerCapture, hasPointerCapture: () => true })
    const pointerEvent = (clientX: number, clientY: number) => ({
      button: 0,
      pointerId: 7,
      clientX,
      clientY,
      currentTarget: target,
    }) as unknown as ReactPointerEvent<HTMLDivElement>

    act(() => result.current.handleNodePointerDown(pointerEvent(20, 30), definition.nodes[0]))
    act(() => result.current.handleNodePointerMove(pointerEvent(50, 70)))
    act(() => result.current.handleNodePointerUp(pointerEvent(50, 70)))

    expect(setPointerCapture).toHaveBeenCalledWith(7)
    expect(releasePointerCapture).toHaveBeenCalledWith(7)
    const [moveUpdater, moveOptions] = onDefinitionChange.mock.calls[0]
    expect(moveUpdater(definition).nodes[0]).toMatchObject({ x: 130, y: 160 })
    expect(moveOptions).toEqual({ recordHistory: false })
    expect(onDefinitionChange.mock.calls[1][1]).toEqual({ historySnapshot: definition, forceHistory: true })
  })

  it('writes both canvas drag payload formats', () => {
    const { result } = renderHook(() => useDesignerCanvasController(props(vi.fn())))
    const setData = vi.fn()
    const dataTransfer = { effectAllowed: 'none', setData } as unknown as DataTransfer
    act(() => result.current.handleBlockDragStart({ dataTransfer } as React.DragEvent<HTMLElement>, template))
    expect(dataTransfer.effectAllowed).toBe('copy')
    expect(setData).toHaveBeenNthCalledWith(1, 'application/x-rpa-block', 'delay')
    expect(setData).toHaveBeenNthCalledWith(2, 'text/plain', 'delay')
  })
})
