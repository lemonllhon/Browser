import { fireEvent, render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { isAIRepairEligibleStep, LogsPanel } from '../components/rpa-designer/logs/LogsPanel'
import type { useRpaRepair } from '../rpa-assistant/useRpaRepair'

describe('LogsPanel repair compatibility', () => {
  it('keeps manual selector repair separate from backend-scoped AI repair', () => {
    const manual = vi.fn()
    const ai = vi.fn(async () => {})
    render(<LogsPanel run={{ runId: 'run', workflowId: 'workflow', status: 'failed', runMode: 'workflow', startNodeId: 'node', profileId: 'profile', targetUrl: 'https://fixture.invalid', startedAt: '2026-08-31T00:00:00Z', endedAt: '2026-08-31T00:00:01Z', durationMs: 1000, error: 'failed', variables: {}, steps: [{ stepId: 'step', nodeId: 'node', nodeType: 'event-click', nodeLabel: 'Click', status: 'failed', startedAt: '2026-08-31T00:00:00Z', endedAt: '2026-08-31T00:00:01Z', durationMs: 1000, input: {}, output: {}, error: 'selector missing', pageUrl: 'https://fixture.invalid' }] }} history={[]} historyLoading={false} historyStatusFilter="all" historyKeyword="" historyBefore="" logExportFormat="json" exportFormatOptions={[{ value: 'json', label: 'JSON' }]} focusRequest={0} actionBusy="" onOpenHistoryRun={vi.fn()} onRefreshHistory={vi.fn()} onHistoryStatusChange={vi.fn()} onHistoryKeywordChange={vi.fn()} onHistoryBeforeChange={vi.fn()} onApplyHistoryFilter={vi.fn()} onPruneHistory={vi.fn()} cancelling={false} onCancelRun={vi.fn()} onResumeRun={vi.fn()} onSelectNode={vi.fn()} canRepairSelector={() => true} onRepairSelector={manual} repair={{ state: { phase: 'idle', runId: '', stepId: '', nodeId: '', sessionId: '', requestId: '', preview: null, admissionId: '', includeScreenshot: false, error: '', recovery: null }, previewFailure: ai, start: vi.fn(), cancel: vi.fn(), retry: vi.fn(), reset: vi.fn(), fullRerun: vi.fn(), resume: vi.fn(), setIncludeScreenshot: vi.fn() } as unknown as ReturnType<typeof useRpaRepair>} onExportRun={vi.fn()} />)
    fireEvent.click(screen.getByRole('button', { name: 'AI 修复' }))
    expect(ai).toHaveBeenCalled()
    expect(manual).not.toHaveBeenCalled()
    fireEvent.click(screen.getByRole('button', { name: '修复选择器' }))
    expect(manual).toHaveBeenCalled()
  })

  it('hides AI repair for backend-declared ineligible failures', () => {
    expect(isAIRepairEligibleStep({ nodeType: 'event-click', status: 'failed', errorCode: 'policy' } as never)).toBe(false)
    expect(isAIRepairEligibleStep({ nodeType: 'event-click', status: 'failed', errorCode: 'selector_missing' } as never)).toBe(true)
  })
})
