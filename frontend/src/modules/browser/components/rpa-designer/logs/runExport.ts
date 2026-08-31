import { toast } from '../../../../../shared/components'
import type { ProtoRpaDesignerRunResult } from '../../../../../shared/backend/client'
import { downloadJsonFile, downloadTextFile, sanitizeFileSegment } from '../model/download'
import { errorToMessage } from '../model/errors'
import type { DesignerExportFormat } from './runModel'
import {
  designerRunLogPayload,
  designerRunLogToCsv,
  designerRunLogToPlainText,
} from './runModel'

export function downloadDesignerRunLog(run: ProtoRpaDesignerRunResult, format: DesignerExportFormat = 'json') {
  try {
    const fileBase = `designer-run-${sanitizeFileSegment(run.runId || 'log')}`
    if (format === 'csv') {
      downloadTextFile(`${fileBase}.csv`, designerRunLogToCsv(run), 'text/csv;charset=utf-8')
      toast.success('日志 CSV 已导出')
      return
    }
    if (format === 'plain-text') {
      downloadTextFile(`${fileBase}.txt`, designerRunLogToPlainText(run), 'text/plain;charset=utf-8')
      toast.success('日志纯文本已导出')
      return
    }
    downloadJsonFile(`${fileBase}.json`, designerRunLogPayload(run))
    toast.success('日志 JSON 已导出')
  } catch (error) {
    toast.error(errorToMessage(error, '导出日志失败'))
  }
}
