import { Database, Download, FileUp, UploadCloud } from 'lucide-react'
import { Button, Modal } from '../../../../../shared/components'

export function WorkflowTransferModal({
  open,
  hasWorkflows,
  importBusy,
  bundleBusy,
  onClose,
  onExportAllWorkflows,
  onExportDesignerBundle,
  onImportWorkflows,
  onImportDesignerBundle,
}: {
  open: boolean
  hasWorkflows: boolean
  importBusy: boolean
  bundleBusy: boolean
  onClose: () => void
  onExportAllWorkflows: () => void
  onExportDesignerBundle: () => void
  onImportWorkflows: () => void
  onImportDesignerBundle: () => void
}) {
  return (
    <Modal
      open={open}
      onClose={onClose}
      title="导入与导出"
      width="560px"
      footer={<Button variant="secondary" onClick={onClose}>关闭</Button>}
    >
      <div className="grid gap-4">
        <div>
          <div className="text-sm font-semibold text-[var(--color-text-primary)]">导入</div>
          <div className="mt-2 grid gap-2">
            <Button variant="secondary" className="w-full justify-start" onClick={onImportWorkflows} loading={importBusy}>
              {!importBusy ? <UploadCloud className="h-4 w-4" /> : null}
              导入 Trace 工作流 JSON
            </Button>
            <Button variant="secondary" className="w-full justify-start" onClick={onImportDesignerBundle} loading={bundleBusy}>
              {!bundleBusy ? <FileUp className="h-4 w-4" /> : null}
              导入 Trace RPA 整包
            </Button>
          </div>
        </div>
        <div>
          <div className="text-sm font-semibold text-[var(--color-text-primary)]">导出</div>
          <div className="mt-2 grid gap-2">
            <Button variant="secondary" className="w-full justify-start" onClick={onExportAllWorkflows} disabled={!hasWorkflows}>
              <Download className="h-4 w-4" />
              导出全部 Trace RPA 工作流
            </Button>
            <Button variant="secondary" className="w-full justify-start" onClick={onExportDesignerBundle} loading={bundleBusy} disabled={!hasWorkflows}>
              {!bundleBusy ? <Database className="h-4 w-4" /> : null}
              导出 Trace RPA 整包
            </Button>
          </div>
        </div>
      </div>
    </Modal>
  )
}
