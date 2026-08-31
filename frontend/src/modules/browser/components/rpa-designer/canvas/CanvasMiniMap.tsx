import type { PointerEvent as ReactPointerEvent } from 'react'
import { clamp } from '../model/configValue'
import type { WorkflowDefinition } from '../model/types'
import {
  canvasHeight,
  canvasWidth,
  workflowNodeHeight,
  workflowNodeInputX,
  workflowNodeOutputPortY,
  workflowNodeOutputX,
  workflowNodePortY,
  workflowNodeWidth,
} from './geometry'
import type { CanvasSize, CanvasViewportState } from './types'

export function CanvasMiniMap({
  definition,
  canvasSize,
  selectedNodeIds,
  selectedNodeId,
  viewport,
  zoom,
  controlFlowBlockTypes,
  onJump,
}: {
  definition: WorkflowDefinition
  canvasSize: CanvasSize
  selectedNodeIds: Set<string>
  selectedNodeId: string
  viewport: CanvasViewportState
  zoom: number
  controlFlowBlockTypes: ReadonlySet<string>
  onJump: (x: number, y: number) => void
}) {
  const mapWidth = 184
  const mapHeight = 126
  const scaleX = mapWidth / Math.max(canvasWidth, canvasSize.width)
  const scaleY = mapHeight / Math.max(canvasHeight, canvasSize.height)
  const viewportRect = {
    left: clamp((viewport.scrollLeft / zoom) * scaleX, 0, mapWidth),
    top: clamp((viewport.scrollTop / zoom) * scaleY, 0, mapHeight),
    width: clamp((viewport.clientWidth / zoom) * scaleX, 8, mapWidth),
    height: clamp((viewport.clientHeight / zoom) * scaleY, 8, mapHeight),
  }

  function jumpFromPointer(event: ReactPointerEvent<HTMLDivElement>) {
    const rect = event.currentTarget.getBoundingClientRect()
    const x = clamp((event.clientX - rect.left) / scaleX, 0, canvasSize.width)
    const y = clamp((event.clientY - rect.top) / scaleY, 0, canvasSize.height)
    onJump(x - canvasSize.offsetX, y - canvasSize.offsetY)
  }

  function handlePointerDown(event: ReactPointerEvent<HTMLDivElement>) {
    if (event.button !== 0) return
    jumpFromPointer(event)
  }

  return (
    <div className="absolute bottom-3 right-3 z-30 rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-2 shadow-lg">
      <div className="mb-1.5 flex items-center justify-between gap-3 text-[10px] font-medium text-[var(--color-text-muted)]">
        <span>迷你地图</span>
        <span>{definition.nodes.length} 节点</span>
      </div>
      <div
        className="relative cursor-pointer overflow-hidden rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)]"
        style={{ width: mapWidth, height: mapHeight }}
        onPointerDown={handlePointerDown}
        onPointerMove={event => {
          if (event.buttons !== 1) return
          jumpFromPointer(event)
        }}
      >
        {definition.edges.map(edge => {
          const source = definition.nodes.find(node => node.id === edge.source)
          const target = definition.nodes.find(node => node.id === edge.target)
          if (!source || !target) return null
          const startX = (source.x + canvasSize.offsetX + workflowNodeOutputX) * scaleX
          const startY = (source.y + canvasSize.offsetY + workflowNodeOutputPortY(source, edge.edgeType, controlFlowBlockTypes)) * scaleY
          const endX = (target.x + canvasSize.offsetX + workflowNodeInputX) * scaleX
          const endY = (target.y + canvasSize.offsetY + workflowNodePortY) * scaleY
          return (
            <svg key={edge.id} className="pointer-events-none absolute inset-0" width={mapWidth} height={mapHeight} aria-hidden="true">
              <path
                d={`M ${startX} ${startY} C ${(startX + endX) / 2} ${startY}, ${(startX + endX) / 2} ${endY}, ${endX} ${endY}`}
                fill="none"
                stroke="var(--color-border-default)"
                strokeWidth="1"
              />
            </svg>
          )
        })}
        {definition.nodes.map(node => {
          const selected = selectedNodeIds.has(node.id) || selectedNodeId === node.id
          return (
            <div
              key={node.id}
              className={[
                'absolute rounded-sm border',
                selected ? 'border-[var(--color-warning)] bg-[var(--color-warning)]' : 'border-[var(--color-accent)] bg-[var(--color-accent)]/60',
              ].join(' ')}
              style={{
                left: (node.x + canvasSize.offsetX) * scaleX,
                top: (node.y + canvasSize.offsetY) * scaleY,
                width: Math.max(workflowNodeWidth * scaleX, 8),
                height: Math.max(workflowNodeHeight * scaleY, 6),
              }}
              title={node.label}
            />
          )
        })}
        <div
          className="pointer-events-none absolute rounded-sm border border-[var(--color-warning)] bg-[var(--color-warning)]/10"
          style={viewportRect}
        />
      </div>
    </div>
  )
}
