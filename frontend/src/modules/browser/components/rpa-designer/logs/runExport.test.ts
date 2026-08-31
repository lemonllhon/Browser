import { beforeEach, describe, expect, it, vi } from 'vitest'
import { toast } from '../../../../../shared/components'
import type { ProtoRpaDesignerRunResult } from '../../../../../shared/backend/client'
import { downloadJsonFile, downloadTextFile } from '../model/download'
import { downloadDesignerRunLog } from './runExport'

vi.mock('../../../../../shared/components', () => ({
  toast: {
    success: vi.fn(),
    warning: vi.fn(),
    error: vi.fn(),
    info: vi.fn(),
  },
}))

vi.mock('../model/download', async importOriginal => ({
  ...await importOriginal<typeof import('../model/download')>(),
  downloadJsonFile: vi.fn(),
  downloadTextFile: vi.fn(),
}))

const run: ProtoRpaDesignerRunResult = {
  runId: 'run:1',
  workflowId: 'workflow-1',
  status: 'success',
  runMode: 'workflow',
  startNodeId: '',
  profileId: 'profile-1',
  targetUrl: 'https://example.com',
  startedAt: '2026-08-30T00:00:00.000Z',
  endedAt: '2026-08-30T00:00:01.000Z',
  durationMs: 1000,
  steps: [],
  variables: { result: 'ok' },
}

describe('designer run export', () => {
  beforeEach(() => {
    vi.mocked(downloadJsonFile).mockReset()
    vi.mocked(downloadTextFile).mockReset()
  })

  it('exports JSON payload with sanitized filename', () => {
    downloadDesignerRunLog(run, 'json')

    expect(downloadJsonFile).toHaveBeenCalledWith('designer-run-run-1.json', expect.objectContaining({ run }))
    expect(toast.success).toHaveBeenCalledWith('日志 JSON 已导出')
  })

  it('exports CSV with explicit MIME type', () => {
    downloadDesignerRunLog(run, 'csv')

    expect(downloadTextFile).toHaveBeenCalledWith('designer-run-run-1.csv', expect.stringContaining('runId'), 'text/csv;charset=utf-8')
    expect(toast.success).toHaveBeenCalledWith('日志 CSV 已导出')
  })

  it('exports plain text with explicit MIME type', () => {
    downloadDesignerRunLog(run, 'plain-text')

    expect(downloadTextFile).toHaveBeenCalledWith('designer-run-run-1.txt', expect.stringContaining('run:1'), 'text/plain;charset=utf-8')
    expect(toast.success).toHaveBeenCalledWith('日志纯文本已导出')
  })
})
