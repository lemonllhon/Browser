import { fireEvent, render, screen } from '@testing-library/react'
import { Square } from 'lucide-react'
import { describe, expect, it, vi } from 'vitest'
import type { WorkflowDefinition } from '../model/types'
import { BlockLibrary } from './BlockLibrary'
import { CanvasMiniMap } from './CanvasMiniMap'
import { workflowCanvasSize } from './geometry'
import type { BlockTemplate } from './types'

const template: BlockTemplate = {
  type: 'delay',
  label: 'Delay',
  group: '通用',
  icon: Square,
  description: 'Wait before continuing',
  defaultConfig: {},
  automaCategory: 'general',
  automaId: 'delay',
  docsUrl: '',
  editComponent: 'EditDelay',
  runnerHandler: 'delay',
  registryStatus: 'aligned',
}

describe('canvas leaf views', () => {
  it('keeps favorite clicks separate from adding a block and forwards search', () => {
    const onAddBlock = vi.fn()
    const onToggleFavorite = vi.fn()
    const onSearchChange = vi.fn()
    render(
      <BlockLibrary
        search=""
        groupedBlocks={[{ group: '通用', blocks: [template] }]}
        collapsedGroups={new Set()}
        pinnedState={{ favorites: [], pinned: [] }}
        onSearchChange={onSearchChange}
        onToggleGroup={vi.fn()}
        onAddBlock={onAddBlock}
        onBlockDragStart={vi.fn()}
        onToggleFavorite={onToggleFavorite}
        onTogglePinned={vi.fn()}
      />,
    )
    fireEvent.change(screen.getByPlaceholderText('搜索 block'), { target: { value: 'wait' } })
    fireEvent.click(screen.getByTitle('收藏'))
    expect(onSearchChange).toHaveBeenCalledWith('wait')
    expect(onToggleFavorite).toHaveBeenCalledWith('delay')
    expect(onAddBlock).not.toHaveBeenCalled()
    fireEvent.click(screen.getByText('Delay'))
    expect(onAddBlock).toHaveBeenCalledWith(template)
  })

  it('converts minimap pointer navigation back to logical canvas coordinates', () => {
    const definition: WorkflowDefinition = {
      schemaVersion: 1,
      nodes: [{ id: 'node', type: 'delay', label: 'Delay', x: 100, y: 100, config: {} }],
      edges: [],
      variables: {},
      settings: {},
    }
    const onJump = vi.fn()
    render(
      <CanvasMiniMap
        definition={definition}
        canvasSize={workflowCanvasSize(definition.nodes)}
        selectedNodeIds={new Set()}
        selectedNodeId=""
        viewport={{ scrollLeft: 0, scrollTop: 0, clientWidth: 600, clientHeight: 400 }}
        zoom={1}
        controlFlowBlockTypes={new Set()}
        onJump={onJump}
      />,
    )
    const map = screen.getByText('迷你地图').parentElement?.nextElementSibling as HTMLDivElement
    fireEvent(map, new MouseEvent('pointerdown', { bubbles: true, button: 0, clientX: 92, clientY: 63 }))
    expect(onJump.mock.calls[0][0]).toBeCloseTo(660)
    expect(onJump.mock.calls[0][1]).toBeCloseTo(450)
  })
})
