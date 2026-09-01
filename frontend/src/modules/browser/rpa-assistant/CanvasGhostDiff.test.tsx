import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { CanvasGhostDiff } from './CanvasGhostDiff'
import type { RpaAssistantPreview } from '../../../shared/backend/client'

describe('CanvasGhostDiff', () => {
  it('renders backend geometry in the shared coordinate surface without pointer actions', () => {
    const { container } = render(<CanvasGhostDiff preview={preview()} offsetX={50} offsetY={30} width={1320} height={900} focusedChangeId="node-new" />)
    const layer = container.querySelector('[data-rpa-assistant-ghost-layer="true"]')
    expect(layer).toHaveClass('pointer-events-none')
    const node = container.querySelector('[data-rpa-assistant-ghost-id="node-new"]') as HTMLElement
    expect(node).toHaveStyle({ left: '470px', top: '190px' })
    expect(node).toHaveClass('ring-4')
    expect(container.querySelector('path')?.getAttribute('d')).toContain('M 368 244')
    expect(screen.getByText('Extract title')).toBeInTheDocument()
  })

  it('renders removed projections without introducing real controls', () => {
    const removed = preview()
    removed.nodes = [{ id: 'old', kind: 'removed', before: { id: 'old', type: 'delay', label: 'Old wait', x: 10, y: 20 } }]
    const { container } = render(<CanvasGhostDiff preview={removed} offsetX={0} offsetY={0} width={500} height={400} />)
    expect(screen.getByText('Old wait')).toBeInTheDocument()
    expect(container.querySelectorAll('button')).toHaveLength(0)
  })

  it('shows a non-persistent animated node while AI is creating the patch', () => {
    const { container } = render(<CanvasGhostDiff preview={null} offsetX={20} offsetY={10} width={800} height={600} activity="AI 正在创建节点" workingPoint={{ x: 300, y: 120 }} />)
    const node = container.querySelector('[data-rpa-assistant-working-node="true"]') as HTMLElement
    expect(node).toHaveStyle({ left: '320px', top: '130px' })
    expect(screen.getByText('AI 正在创建节点')).toBeInTheDocument()
    expect(node.querySelector('.motion-safe\\:animate-ping')).toBeInTheDocument()
  })
})

function preview(): RpaAssistantPreview {
  return {
    nodes: [{ id: 'node-new', kind: 'added', after: { id: 'node-new', type: 'get-text', label: 'Extract title', x: 420, y: 160 } }],
    edges: [{ id: 'edge-new', kind: 'added', after: { id: 'edge-new', source: 'trigger', target: 'node-new', label: '', condition: '', edgeType: 'normal', pathStrategy: 'bezier', description: '', sourceX: 318, sourceY: 214, targetX: 420, targetY: 214 } }],
    unresolvedRequirements: [], validation: { schemaVersion: 1, status: 'pass', findings: [], applyEnabled: true, blockingReasons: [] },
    risk: { level: 'low', findings: [], actionIds: [] }, idMap: {}, applyEnabled: true, blockingReasons: [],
  }
}
