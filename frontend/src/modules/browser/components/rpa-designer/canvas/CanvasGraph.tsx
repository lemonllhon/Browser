import type { PointerEvent as ReactPointerEvent, ReactNode } from 'react'
import { CheckCircle2, CircleDot, Play, Power, Settings, Trash2 } from 'lucide-react'
import {
  designerStepStatusText,
  runStepNodeClass,
  runStepTextClass,
} from '../logs/runModel'
import type { RpaBlockType, WorkflowDefinition } from '../model/types'
import type { RpaAssistantPreview } from '../../../../../shared/backend/client'
import { CanvasGhostDiff } from '../../../rpa-assistant/CanvasGhostDiff'
import { isNodeBreakpoint, isNodeDisabled, nodeNote } from './canvasModel'
import { CanvasEdgeToolbar } from './CanvasToolbar'
import {
  edgeLabel,
  edgeMotionDelay,
  edgeMotionDuration,
  edgePathD,
  edgeStrokeColor,
  edgeStrokeDash,
  selectionBoxStyle,
  workflowNodeControlFalsePortY,
  workflowNodeControlTruePortY,
  workflowNodeUsesControlFlowPorts,
} from './geometry'
import type { BlockTemplate, ControlFlowOutputPort } from './types'
import type { DesignerCanvasController } from './useDesignerCanvasController'

const controlFlowOutputPorts: ControlFlowOutputPort[] = [
  {
    edgeType: 'condition-true',
    label: '真',
    title: '真：条件成立、元素存在、次数/数据/元素仍在循环内时执行',
    y: workflowNodeControlTruePortY,
    className: 'border-[var(--color-success)] bg-[var(--color-success)] text-[var(--color-success-foreground)] shadow-[var(--color-success)]/20',
  },
  {
    edgeType: 'condition-false',
    label: '假',
    title: '假：条件不成立、元素不存在、循环结束或断点清除后执行',
    y: workflowNodeControlFalsePortY,
    className: 'border-[var(--color-error)] bg-[var(--color-error)] text-[var(--color-error-foreground)] shadow-[var(--color-error)]/20',
  },
]

export function CanvasGraph({
  definition,
  selectedNodeId,
  connectSourceId,
  controlFlowBlockTypes,
  nodeTemplateFor,
  onSelectNode,
  onRunNode,
  controller,
  assistantPreview,
  assistantActivity,
  assistantWorkingPoint,
  focusedAssistantChangeId,
}: {
  definition: WorkflowDefinition
  selectedNodeId: string
  connectSourceId: string
  controlFlowBlockTypes: ReadonlySet<string>
  nodeTemplateFor: (type: RpaBlockType) => BlockTemplate
  onSelectNode: (nodeId: string) => void
  onRunNode: (nodeId: string) => void
  controller: DesignerCanvasController
  assistantPreview?: RpaAssistantPreview | null
  assistantActivity?: string
  assistantWorkingPoint?: { x: number; y: number } | null
  focusedAssistantChangeId?: string
}) {
  return (
    <div
      ref={controller.canvasRef}
      tabIndex={0}
      className={[
        'relative h-full min-h-0 overflow-auto bg-[radial-gradient(circle_at_1px_1px,var(--color-border-strong)_1px,transparent_0)] outline-none [background-size:24px_24px] focus-visible:ring-2 focus-visible:ring-[var(--color-accent)]/30',
        controller.isCanvasPanning ? 'cursor-grabbing' : controller.selectionBox ? 'cursor-crosshair' : 'cursor-default',
      ].join(' ')}
      onDragOver={controller.handleCanvasDragOver}
      onDrop={controller.handleCanvasDrop}
      onKeyDown={controller.handleCanvasKeyDown}
      onPointerDown={controller.handleCanvasPointerDown}
      onPointerMove={event => {
        controller.handleCanvasPointerMove(event)
        controller.handleConnectPointerMove(event)
      }}
      onPointerUp={event => {
        controller.stopCanvasSelection(event)
        controller.stopCanvasPan(event)
        controller.handleConnectPointerUp(event)
      }}
      onPointerCancel={event => {
        controller.stopCanvasSelection(event)
        controller.stopCanvasPan(event)
        controller.handleConnectPointerCancel(event)
      }}
      onWheel={controller.handleCanvasWheel}
      onScroll={controller.syncCanvasViewport}
      onClick={controller.handleCanvasClick}
    >
      <div className="pointer-events-none absolute left-3 top-3 z-30 inline-flex rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] px-2 py-1 text-[11px] font-medium text-[var(--color-text-muted)] shadow-sm">
        {Math.round(controller.canvasZoom * 100)}% · 拖拽框选 · Alt/中键拖动画布
      </div>
      <CanvasEdgeToolbar
        edge={controller.selectedEdge}
        definition={definition}
        onEdit={controller.setEditingEdgeId}
        onDelete={controller.deleteEdge}
      />
      <div style={{ width: controller.canvasSize.width * controller.canvasZoom, height: controller.canvasSize.height * controller.canvasZoom }}>
        <div
          className="relative"
          data-rpa-pan-surface="true"
          style={{
            width: controller.canvasSize.width,
            height: controller.canvasSize.height,
            transform: `scale(${controller.canvasZoom})`,
            transformOrigin: '0 0',
          }}
          onClick={controller.handleCanvasSurfaceClick}
          >
          <CanvasGhostDiff
            preview={assistantPreview || null}
            offsetX={controller.canvasSize.offsetX}
            offsetY={controller.canvasSize.offsetY}
            width={controller.canvasSize.width}
            height={controller.canvasSize.height}
            focusedChangeId={focusedAssistantChangeId}
            activity={assistantActivity}
            workingPoint={assistantWorkingPoint}
          />
            <svg className="absolute left-0 top-0" width={controller.canvasSize.width} height={controller.canvasSize.height} aria-hidden="true">
            {controller.renderedEdges.map(edge => {
              const edgeColor = edgeStrokeColor(edge)
              const edgeSelected = controller.selectedEdgeId === edge.id
              return (
                <g key={edge.id}>
                  <path
                    data-rpa-edge-action="true"
                    d={edgePathD(edge)}
                    fill="none"
                    stroke="transparent"
                    strokeWidth="12"
                    strokeLinecap="round"
                    className="cursor-pointer"
                    onClick={event => {
                      event.stopPropagation()
                      controller.setSelectedEdgeId(edge.id)
                      onSelectNode('')
                    }}
                  />
                  <path
                    d={edgePathD(edge)}
                    fill="none"
                    stroke={edgeColor}
                    strokeWidth={edgeSelected ? 3 : 2}
                    strokeDasharray={edgeStrokeDash(edge)}
                    strokeLinecap="round"
                    opacity={edgeSelected ? 0.95 : 0.72}
                    className="pointer-events-none drop-shadow-sm"
                  />
                  <path
                    d={edgePathD(edge)}
                    fill="none"
                    stroke={edgeColor}
                    strokeWidth={edgeSelected ? 4 : 3}
                    strokeDasharray="1 18"
                    strokeLinecap="round"
                    opacity={edgeSelected ? 0.95 : 0.8}
                    className="pointer-events-none"
                  >
                    <animate
                      attributeName="stroke-dashoffset"
                      values="0;-19"
                      dur={`${edgeMotionDuration(edge)}s`}
                      begin={`${edgeMotionDelay(edge)}s`}
                      repeatCount="indefinite"
                    />
                  </path>
                  {edgeLabel(edge) ? (
                    <text
                      x={edge.midX}
                      y={edge.midY - 8}
                      textAnchor="middle"
                      className="pointer-events-none fill-[var(--color-text-secondary)] text-[11px] font-medium"
                    >
                      {edgeLabel(edge)}
                    </text>
                  ) : null}
                </g>
              )
            })}
            {controller.previewEdge ? (
              <path
                d={`M ${controller.previewEdge.startX} ${controller.previewEdge.startY} C ${controller.previewEdge.midX} ${controller.previewEdge.startY}, ${controller.previewEdge.midX} ${controller.previewEdge.currentY}, ${controller.previewEdge.currentX} ${controller.previewEdge.currentY}`}
                fill="none"
                stroke={edgeStrokeColor(controller.previewEdge)}
                strokeDasharray={edgeStrokeDash(controller.previewEdge)}
                strokeWidth="2.5"
                strokeLinecap="round"
                className="pointer-events-none"
              >
                <animate attributeName="stroke-dashoffset" values="0;-11" dur="1.1s" repeatCount="indefinite" />
              </path>
            ) : null}
          </svg>

          {controller.selectionBox ? (
            <div
              className="pointer-events-none absolute z-30 rounded border border-[var(--color-accent)] bg-[var(--color-accent)]/10"
              style={selectionBoxStyle(controller.selectionBox, controller.canvasSize)}
            />
          ) : null}

          {controller.renderedEdges.map(edge => controller.selectedEdgeId === edge.id ? (
            <button
              key={`delete-${edge.id}`}
              type="button"
              data-rpa-edge-action="true"
              className="absolute z-20 flex h-7 w-7 items-center justify-center rounded-full border border-[var(--color-error)]/35 bg-[var(--color-bg-surface)] text-[var(--color-error)] shadow-sm hover:bg-[var(--color-error-muted)]"
              style={{ left: edge.midX - 14, top: edge.midY - 14 }}
              onClick={event => {
                event.stopPropagation()
                controller.deleteEdge(edge.id)
              }}
              title="删除连线"
            >
              <Trash2 className="h-3.5 w-3.5" />
            </button>
          ) : null)}

          {definition.nodes.map(node => {
            const template = nodeTemplateFor(node.type)
            const Icon = template.icon
            const selected = node.id === selectedNodeId || controller.selectedNodeIds.has(node.id)
            const disabled = isNodeDisabled(node)
            const breakpoint = isNodeBreakpoint(node)
            const note = nodeNote(node)
            const runStep = controller.runStepByNodeId.get(node.id) || null
            const controlFlowNode = workflowNodeUsesControlFlowPorts(node, controlFlowBlockTypes)
            return (
              <div
                key={node.id}
                data-rpa-node-id={node.id}
                role="button"
                tabIndex={0}
                onPointerDown={event => controller.handleNodePointerDown(event, node)}
                onPointerMove={controller.handleNodePointerMove}
                onPointerUp={controller.handleNodePointerUp}
                onDoubleClick={() => controller.setEditingNodeId(node.id)}
                aria-pressed={selected}
                className={[
                  'absolute flex min-h-[108px] w-[218px] cursor-grab select-none flex-col rounded-lg border bg-[var(--color-bg-surface)] px-3 py-2.5 text-left shadow-sm transition-[background-color,border-color,box-shadow] active:cursor-grabbing',
                  runStep ? runStepNodeClass(runStep.status) : '',
                  selected ? 'border-[var(--color-accent)] bg-[var(--color-accent-muted)] ring-2 ring-[var(--color-accent)] ring-offset-2 ring-offset-[var(--color-bg-primary)] shadow-lg' : runStep ? '' : 'border-[var(--color-border-default)]',
                  connectSourceId === node.id ? 'ring-2 ring-[var(--color-warning)]' : '',
                  breakpoint ? 'border-l-4 border-l-[var(--color-warning)]' : '',
                  disabled ? 'opacity-60' : '',
                ].join(' ')}
                style={{ left: node.x + controller.canvasSize.offsetX, top: node.y + controller.canvasSize.offsetY }}
                title="拖动移动，双击编辑配置"
              >
                <span
                  className={[
                    'absolute -left-2 top-11 z-10 h-4 w-4 rounded-full border bg-[var(--color-bg-surface)] hover:border-[var(--color-accent)]',
                    connectSourceId && connectSourceId !== node.id ? 'border-[var(--color-warning)] ring-2 ring-[var(--color-warning)]/30' : 'border-[var(--color-border-default)]',
                  ].join(' ')}
                  role="button"
                  tabIndex={0}
                  title={connectSourceId ? '连接到此节点' : '输入端口'}
                  data-rpa-input-node-id={node.id}
                  onPointerDown={event => event.stopPropagation()}
                  onPointerUp={event => controller.handleConnectPointerUp(event, node.id)}
                  onClick={event => controller.handleInputPortClick(event, node.id)}
                />
                {controlFlowNode ? controlFlowOutputPorts.map(port => (
                  <span
                    key={port.edgeType}
                    className={[
                      'absolute -right-2 z-10 flex h-5 w-5 cursor-pointer items-center justify-center rounded-full border text-[10px] font-bold shadow-sm',
                      port.className,
                      connectSourceId === node.id && controller.connectSourceEdgeType === port.edgeType ? 'ring-2 ring-[var(--color-warning)] ring-offset-1 ring-offset-[var(--color-bg-surface)]' : '',
                    ].join(' ')}
                    style={{ top: port.y - 10 }}
                    role="button"
                    tabIndex={0}
                    title={`${port.title}，拖拽连接到目标节点`}
                    data-rpa-output-node-id={node.id}
                    data-rpa-output-edge-type={port.edgeType}
                    onPointerDown={event => controller.startConnectDrag(event, node.id, port.edgeType)}
                    onPointerMove={controller.handleConnectPointerMove}
                    onPointerUp={controller.handleConnectPointerUp}
                    onPointerCancel={controller.handleConnectPointerCancel}
                  >
                    {port.label}
                  </span>
                )) : (
                  <span
                    className="absolute -right-2 top-11 z-10 h-4 w-4 cursor-pointer rounded-full border border-[var(--color-accent)] bg-[var(--color-accent)] shadow-sm"
                    role="button"
                    tabIndex={0}
                    title="从此节点开始连线"
                    data-rpa-output-node-id={node.id}
                    onPointerDown={event => controller.startConnectDrag(event, node.id)}
                    onPointerMove={controller.handleConnectPointerMove}
                    onPointerUp={controller.handleConnectPointerUp}
                    onPointerCancel={controller.handleConnectPointerCancel}
                  />
                )}

                {selected ? (
                  <span className="pointer-events-none absolute -right-2 -top-2 z-20 inline-flex h-6 items-center gap-1 rounded-full border border-[var(--color-accent)] bg-[var(--color-accent)] px-2 text-[10px] font-semibold text-[var(--color-accent-foreground)] shadow-md">
                    <CheckCircle2 className="h-3 w-3" />
                    已选
                  </span>
                ) : null}
                {note ? <span className="mb-2 block max-h-12 overflow-hidden rounded-md bg-[var(--color-warning)]/10 px-2 py-1 text-[11px] leading-4 text-[var(--color-text-secondary)]">{note}</span> : null}
                {runStep ? (
                  <span className="mb-2 flex items-center justify-between gap-2 rounded-md bg-[var(--color-bg-secondary)] px-2 py-1 text-[11px] leading-4">
                    <span className={runStepTextClass(runStep.status)}>{designerStepStatusText(runStep.status)}</span>
                    <span className="text-[var(--color-text-muted)]">{runStep.durationMs}ms</span>
                  </span>
                ) : null}
                {breakpoint ? (
                  <span className="mb-2 inline-flex w-fit items-center gap-1 rounded-md bg-[var(--color-warning)]/15 px-2 py-1 text-[11px] font-medium text-[var(--color-warning)]">
                    <CircleDot className="h-3 w-3" />
                    断点
                  </span>
                ) : null}
                <span className="flex w-full items-start gap-3">
                  <span className={[
                    'flex h-9 w-9 shrink-0 items-center justify-center rounded-lg',
                    selected ? 'bg-[var(--color-accent)] text-[var(--color-accent-foreground)]' : 'bg-[var(--color-accent-muted)] text-[var(--color-accent)]',
                  ].join(' ')}>
                    <Icon className="h-4 w-4" />
                  </span>
                  <span className="min-w-0 flex-1">
                    <span className="block truncate text-sm font-semibold text-[var(--color-text-primary)]">{node.label}</span>
                    <span className="mt-1 block truncate text-xs text-[var(--color-text-muted)]">{template.description}</span>
                    <span className="mt-1 block truncate font-mono text-[11px] text-[var(--color-text-muted)]">{node.type}</span>
                  </span>
                </span>
                <span className="mt-2 flex w-full items-center justify-between gap-1 border-t border-[var(--color-border-muted)] pt-2">
                  <span className="text-[10px] text-[var(--color-text-muted)]">{disabled ? '已禁用' : '已启用'}{breakpoint ? ' · 断点' : ''}</span>
                  <span className="flex items-center gap-1">
                    <NodeToolButton title="设置" onPointerDown={event => event.stopPropagation()} onClick={() => controller.setEditingNodeId(node.id)}>
                      <Settings className="h-3.5 w-3.5" />
                    </NodeToolButton>
                    <NodeToolButton title={disabled ? '启用' : '禁用'} onPointerDown={event => event.stopPropagation()} onClick={() => controller.toggleNodeEnabled(node)}>
                      {disabled ? <CheckCircle2 className="h-3.5 w-3.5" /> : <Power className="h-3.5 w-3.5" />}
                    </NodeToolButton>
                    <NodeToolButton title={breakpoint ? '取消断点' : '设置断点'} active={breakpoint} onPointerDown={event => event.stopPropagation()} onClick={() => controller.toggleNodeBreakpoint(node)}>
                      <CircleDot className="h-3.5 w-3.5" />
                    </NodeToolButton>
                    <NodeToolButton title="运行当前节点" onPointerDown={event => event.stopPropagation()} onClick={() => onRunNode(node.id)}>
                      <Play className="h-3.5 w-3.5" />
                    </NodeToolButton>
                    <NodeToolButton title="删除" danger onPointerDown={event => event.stopPropagation()} onClick={() => controller.deleteNode(node.id)}>
                      <Trash2 className="h-3.5 w-3.5" />
                    </NodeToolButton>
                  </span>
                </span>
              </div>
            )
          })}
        </div>
      </div>
    </div>
  )
}

export function NodeToolButton({
  title,
  danger,
  active,
  children,
  onClick,
  onPointerDown,
}: {
  title: string
  danger?: boolean
  active?: boolean
  children: ReactNode
  onClick: () => void
  onPointerDown?: (event: ReactPointerEvent<HTMLButtonElement>) => void
}) {
  return (
    <button
      type="button"
      className={[
        'flex h-6 w-6 items-center justify-center rounded-md hover:bg-[var(--color-bg-muted)]',
        danger ? 'text-[var(--color-error)] hover:text-[var(--color-error)]' : 'text-[var(--color-text-muted)] hover:text-[var(--color-text-primary)]',
        active ? 'bg-[var(--color-warning)]/15 text-[var(--color-warning)] hover:text-[var(--color-warning)]' : '',
      ].join(' ')}
      title={title}
      onPointerDown={onPointerDown}
      onClick={event => {
        event.stopPropagation()
        onClick()
      }}
    >
      {children}
    </button>
  )
}
