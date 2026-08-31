import { describe, expect, it } from 'vitest'
import type { ProtoRpaDesignerStepLog } from '../../../../../shared/ipc/rpaDesigner'
import {
  designerStepOutputInsightItems,
  designerStepOutputInsightText,
  frameAwareMatchedBadgeVariant,
  frameAwareMatchedText,
} from './runInsights'

function step(partial: Partial<ProtoRpaDesignerStepLog>): ProtoRpaDesignerStepLog {
  return {
    stepId: 'step-1',
    nodeId: 'node-1',
    nodeType: 'element-scroll',
    nodeLabel: '滚动',
    status: 'success',
    startedAt: '',
    endedAt: '',
    durationMs: 10,
    input: {},
    output: {},
    ...partial,
  }
}

describe('RPA Designer run insights', () => {
  it('preserves scroll summaries', () => {
    const value = step({
      output: {
        strategy: 'continuous',
        iterations: 3,
        reachedEnd: true,
        hasMoreScroll: false,
        stopReason: 'stable-boundary',
      },
    })

    expect(designerStepOutputInsightItems(value)).toEqual(expect.arrayContaining([
      expect.objectContaining({ label: '滚动', value: '持续滚动 / 3 次 / 后续已无更多滚动' }),
      expect.objectContaining({ label: '停止原因', value: '连续空转且已到滚动边界' }),
    ]))
  })

  it('preserves object-pool progress text', () => {
    const value = step({
      nodeType: 'event-click',
      output: { mode: 'loop-targets', poolId: 'items', index: 2, count: 4, poolDone: false },
      input: { config: { failureStrategy: 'skip' } },
    })

    expect(designerStepOutputInsightText(value)).toContain('详情对象: items / 当前 2/4')
  })

  it('preserves frame match labels and badges', () => {
    expect(frameAwareMatchedText('target-id')).toBe('命中 targetId')
    expect(frameAwareMatchedBadgeVariant('target-id')).toBe('success')
    expect(frameAwareMatchedBadgeVariant('not-found')).toBe('warning')
  })
})
