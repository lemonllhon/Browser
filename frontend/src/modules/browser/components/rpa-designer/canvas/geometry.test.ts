import { describe, expect, it } from 'vitest'
import type { WorkflowDefinition } from '../model/types'
import {
  canvasPointFromClient,
  edgePathD,
  normalizeSelectionRect,
  renderedWorkflowEdges,
  selectionMoved,
  workflowCanvasSize,
  workflowNodeUsesControlFlowPorts,
  zoomAnchorScrollPosition,
} from './geometry'
import type { CanvasSelectionState } from './types'

const definition: WorkflowDefinition = {
  schemaVersion: 1,
  nodes: [
    { id: 'source', type: 'conditions', label: 'Source', x: -100, y: -50, config: {} },
    { id: 'target', type: 'delay', label: 'Target', x: 400, y: 200, config: {} },
  ],
  edges: [{ id: 'edge-1', source: 'source', target: 'target', edgeType: 'condition-false', pathStrategy: 'step' }],
  variables: {},
  settings: {},
}

describe('canvas geometry', () => {
  it('expands and offsets the canvas for negative nodes', () => {
    expect(workflowCanvasSize(definition.nodes)).toEqual({
      width: 1980,
      height: 1310,
      left: -660,
      top: -410,
      offsetX: 660,
      offsetY: 410,
    })
  })

  it('renders control-flow ports and each edge path strategy', () => {
    const edge = renderedWorkflowEdges(definition, workflowCanvasSize(definition.nodes), new Set(['conditions']))[0]
    expect(edge).toMatchObject({ startX: 774, startY: 432, endX: 1056, endY: 664 })
    expect(edgePathD(edge)).toBe('M 774 432 L 915 432 L 915 664 L 1056 664')
    expect(edgePathD({ ...edge, pathStrategy: 'straight' })).toBe('M 774 432 L 1056 664')
    expect(edgePathD({ ...edge, pathStrategy: 'bezier' })).toBe('M 774 432 C 915 432, 915 664, 1056 664')
  })

  it('activates conditional ports from catalog conditions', () => {
    const ports = new Set(['conditions', 'event-click'])
    expect(workflowNodeUsesControlFlowPorts({ id: 'click', type: 'event-click', label: '', x: 0, y: 0, config: { clickMode: 'single' } }, ports)).toBe(false)
    expect(workflowNodeUsesControlFlowPorts({ id: 'click', type: 'event-click', label: '', x: 0, y: 0, config: { clickMode: 'loop-targets' } }, ports)).toBe(true)
  })

  it('normalizes selection and preserves zoom anchors', () => {
    const selection: CanvasSelectionState = {
      pointerId: 1,
      startX: 30,
      startY: 40,
      currentX: 10,
      currentY: 15,
      append: false,
      baseNodeIds: [],
    }
    expect(normalizeSelectionRect(selection)).toEqual({ left: 10, top: 15, right: 30, bottom: 40 })
    expect(selectionMoved(selection)).toBe(true)
    expect(zoomAnchorScrollPosition(100, 50, 300, 150, 1, 1.5)).toEqual({ scrollLeft: 500, scrollTop: 250 })
    expect(canvasPointFromClient(250, 180, { left: 50, top: 30 }, 300, 150, 2, { ...workflowCanvasSize([]), offsetX: 20, offsetY: 10 })).toEqual({ x: 230, y: 140 })
  })
})
