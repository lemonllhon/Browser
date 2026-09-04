import { fireEvent, render, screen, within } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { listRpaDesignerPackages } from '../../../../../shared/backend/client'
import type { WorkflowDefinition, WorkflowNode } from '../model/types'
import type { RenderedEdge } from '../canvas/types'
import { EdgeEditModal } from './EdgeEditModal'
import { NodeEditModal } from './NodeEditModal'

vi.mock('../../../../../shared/backend/client', () => ({
  listRpaDesignerPackages: vi.fn(),
}))

const nodes: WorkflowNode[] = [
  { id: 'node-1', type: 'execute-package', label: 'Package node', x: 0, y: 0, config: { packageId: '' } },
  { id: 'node-2', type: 'delay', label: 'Delay node', x: 100, y: 100, config: { time: 100 } },
]

const definition: WorkflowDefinition = {
  schemaVersion: 1,
  nodes,
  edges: [],
  variables: {},
  settings: {},
}

beforeEach(() => {
  vi.mocked(listRpaDesignerPackages).mockReset()
})

describe('NodeEditModal', () => {
  it('opens, loads package choices, patches config, and closes', async () => {
    vi.mocked(listRpaDesignerPackages).mockResolvedValue([{
      packageId: 'package-1',
      workflowId: 'workflow-1',
      name: 'Reusable package',
      description: '',
      packageType: 'workflow-fragment',
      definitionJson: '{}',
      nodeCount: 2,
      edgeCount: 1,
      createdAt: '',
      updatedAt: '',
    }])
    const onClose = vi.fn()
    const onUpdateConfig = vi.fn()

    render(
      <NodeEditModal
        node={nodes[0]}
        definition={definition}
        workflowId="workflow-1"
        designerRun={null}
        designerStorage={null}
        layout={[{ title: 'Package', fields: [{ key: 'packageId', label: '引用包', kind: 'package-select' }] }]}
        nodeTemplateFor={type => ({ label: type, defaultConfig: { packageId: '' } })}
        onClose={onClose}
        onUpdateLabel={vi.fn()}
        onUpdateConfig={onUpdateConfig}
        onDelete={vi.fn()}
        onToggleEnabled={vi.fn()}
        onToggleBreakpoint={vi.fn()}
      />,
    )

    expect(screen.getByText('编辑 Package node')).toBeInTheDocument()
    // 包选择下拉已主题化：调试断点下拉在前，包选择在下（初始值为空）
    fireEvent.click(screen.getAllByRole('combobox')[1])
    const packageOption = await screen.findByRole('option', { name: /Reusable package/ })
    fireEvent.click(packageOption)
    expect(listRpaDesignerPackages).toHaveBeenCalledWith('workflow-1')
    expect(onUpdateConfig).toHaveBeenCalledWith('node-1', 'packageId', 'package-1')

    fireEvent.click(screen.getByRole('button', { name: '完成' }))
    expect(onClose).toHaveBeenCalledTimes(1)
  })
})

describe('EdgeEditModal', () => {
  it('patches edge type, path, condition, and description', () => {
    const onUpdate = vi.fn()
    const edge: RenderedEdge = {
      id: 'edge-1',
      source: 'node-1',
      target: 'node-2',
      edgeType: 'normal',
      pathStrategy: 'bezier',
      startX: 0,
      startY: 0,
      endX: 100,
      endY: 100,
      midX: 50,
      midY: 50,
    }

    render(
      <EdgeEditModal
        edge={edge}
        nodes={nodes}
        edgeTypeOptions={[
          { value: 'normal', label: '普通连线' },
          { value: 'success', label: '成功连线' },
        ]}
        edgePathStrategyOptions={[
          { value: 'bezier', label: '贝塞尔曲线' },
          { value: 'straight', label: '直线' },
        ]}
        nodeTemplateFor={type => ({ label: type })}
        onClose={vi.fn()}
        onUpdate={onUpdate}
        onReconnect={vi.fn()}
        onDelete={vi.fn()}
      />,
    )

    expect(screen.getByText('编辑连线')).toBeInTheDocument()
    const edgeTypeItem = screen.getByText('连线类型').closest<HTMLElement>('[data-form-item]')!
    fireEvent.click(within(edgeTypeItem).getByRole('combobox'))
    fireEvent.click(screen.getByRole('option', { name: /成功连线/ }))
    const pathItem = screen.getByText('路径策略').closest<HTMLElement>('[data-form-item]')!
    fireEvent.click(within(pathItem).getByRole('combobox'))
    fireEvent.click(screen.getByRole('option', { name: /直线/ }))
    fireEvent.change(screen.getByPlaceholderText('例如 {{status}} === "ok"'), { target: { value: '{{ready}}' } })
    fireEvent.change(screen.getByPlaceholderText('说明这条边的用途、分支含义或失败路径。'), { target: { value: 'Success path' } })

    expect(onUpdate).toHaveBeenCalledWith('edge-1', { edgeType: 'success' })
    expect(onUpdate).toHaveBeenCalledWith('edge-1', { pathStrategy: 'straight' })
    expect(onUpdate).toHaveBeenCalledWith('edge-1', { condition: '{{ready}}' } )
    expect(onUpdate).toHaveBeenCalledWith('edge-1', { description: 'Success path' })
  })
})
