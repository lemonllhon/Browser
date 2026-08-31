import { describe, expect, it } from 'vitest'
import type { ProtoRpaDesignerRunEvent, ProtoRpaDesignerRunResult } from '../../../../../shared/ipc/rpaDesigner'
import { designerRunLogToCsv, mergeDesignerRunEvent } from './runModel'

describe('RPA Designer run model', () => {
  it('merges step and terminal events without duplicating steps', () => {
    const started: ProtoRpaDesignerRunEvent = { eventType: 'step', runId: 'run-1', status: 'running', step: {
      stepId: 'step-1', nodeId: 'node-1', nodeType: 'delay', nodeLabel: '延迟', status: 'success',
      startedAt: '', endedAt: '', durationMs: 1, input: {}, output: {},
    } }
    const current = mergeDesignerRunEvent(null, started)
    const updated = mergeDesignerRunEvent(current, { ...started, status: 'success', eventType: 'completed' })

    expect(updated.status).toBe('success')
    expect(updated.steps).toHaveLength(1)
  })

  it('preserves CSV quoting', () => {
    const run = {
      runId: 'run-1', workflowId: 'workflow-1', status: 'failed', runMode: 'workflow', startNodeId: '',
      profileId: 'profile-1', targetUrl: 'https://example.com', startedAt: '', endedAt: '', durationMs: 10,
      error: 'bad, "quoted"', steps: [], variables: {},
    } as ProtoRpaDesignerRunResult

    const csv = designerRunLogToCsv(run)
    expect(csv).toContain('"bad, ""quoted"""')
  })
})
