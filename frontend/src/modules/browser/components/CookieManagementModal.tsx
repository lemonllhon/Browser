import { useRef, useState } from 'react'
import type { ChangeEvent } from 'react'
import { Download, Eraser, FileUp } from 'lucide-react'
import { Button, Modal, Textarea, toast } from '../../../shared/components'
import type { CookieExportFormat, CookieImportResult } from '../types'
import { exportBrowserCookies, importBrowserCookies } from '../api'
import { resolveActionErrorMessage } from '../utils/actionErrors'
import { downloadTextFile, sanitizeFilenamePart } from '../utils/browserListFormat'
import { BrowserSelect } from './BrowserThemeControls'

interface Props {
  open: boolean
  profileId: string
  profileName: string
  canExportCookies: boolean
  exportDisabledReason?: string
  onClose: () => void
  onClearCookies?: () => void
  onImported?: (result: CookieImportResult) => void | Promise<void>
}

type TransferMode = 'export' | 'import'

export function CookieManagementModal({
  open,
  profileId,
  profileName,
  canExportCookies,
  exportDisabledReason = '',
  onClose,
  onClearCookies,
  onImported,
}: Props) {
  const [mode, setMode] = useState<TransferMode>('export')
  const [format, setFormat] = useState<CookieExportFormat>('netscape')
  const [content, setContent] = useState('')
  const [exporting, setExporting] = useState(false)
  const [importing, setImporting] = useState(false)
  const fileInputRef = useRef<HTMLInputElement | null>(null)

  const reset = () => {
    setMode('export')
    setFormat('netscape')
    setContent('')
  }

  const resetAndClose = () => {
    reset()
    onClose()
  }

  const close = () => {
    if (exporting || importing) return
    resetAndClose()
  }

  const handleExport = async () => {
    if (!canExportCookies) {
      toast.warning(exportDisabledReason || '当前账号或设备未开通实例流转分享权限，无法导出 Cookie')
      return
    }
    setExporting(true)
    try {
      const exported = await exportBrowserCookies(profileId, format)
      const stamp = new Date().toISOString().replace(/[:.]/g, '-')
      const extension = format === 'json' ? 'json' : 'txt'
      const filename = `cookies_${sanitizeFilenamePart(profileName || profileId)}_${stamp}.${extension}`
      downloadTextFile(filename, exported)
      toast.success(`Cookie 已导出（${format === 'json' ? 'JSON' : 'Netscape'}）`)
      resetAndClose()
    } catch (error: unknown) {
      toast.error(resolveActionErrorMessage(error, '导出 Cookie 失败'))
    } finally {
      setExporting(false)
    }
  }

  const handleFileChange = async (event: ChangeEvent<HTMLInputElement>) => {
    const file = event.target.files?.[0]
    event.target.value = ''
    if (!file) return
    try {
      setContent(await file.text())
      setMode('import')
    } catch {
      toast.error('读取 Cookie 文件失败')
    }
  }

  const handleImport = async () => {
    const trimmed = content.trim()
    if (!trimmed) {
      toast.error('请粘贴 Cookie 内容或选择文件')
      return
    }
    setImporting(true)
    try {
      const result = await importBrowserCookies(profileId, trimmed)
      toast.success(`Cookie 已导入：成功 ${result.imported}${result.skipped ? `，跳过 ${result.skipped}` : ''}`)
      await onImported?.(result)
      reset()
      onClose()
    } catch (error: unknown) {
      toast.error(resolveActionErrorMessage(error, '导入 Cookie 失败'))
    } finally {
      setImporting(false)
    }
  }

  return (
    <Modal
      open={open}
      onClose={close}
      title={`Cookie 管理 · ${profileName || profileId}`}
      width="680px"
      footer={(
        <Button variant="secondary" onClick={close} disabled={exporting || importing}>关闭</Button>
      )}
    >
      <div className="space-y-4">
        <div className="flex flex-wrap gap-2 border-b border-[var(--color-border-muted)] pb-3">
          <Button size="sm" variant={mode === 'export' ? 'secondary' : 'ghost'} onClick={() => setMode('export')} disabled={exporting || importing}>
            <Download className="w-4 h-4" />
            导出 Cookie
          </Button>
          <Button size="sm" variant={mode === 'import' ? 'secondary' : 'ghost'} onClick={() => setMode('import')} disabled={exporting || importing}>
            <FileUp className="w-4 h-4" />
            导入 Cookie
          </Button>
          {onClearCookies && (
            <Button
              size="sm"
              variant="ghost"
              className="ml-auto text-[var(--color-error)] hover:text-[var(--color-error)] hover:bg-[var(--color-error-muted)]"
              disabled={exporting || importing}
              onClick={() => { resetAndClose(); onClearCookies() }}
            >
              <Eraser className="w-4 h-4" />
              清除全部 Cookie
            </Button>
          )}
        </div>

        {mode === 'export' ? (
          <div className="space-y-3">
            <p className="text-sm text-[var(--color-text-muted)]">请选择要导出的 Cookie 文件格式。</p>
            <div className="flex items-end gap-3">
              <label className="flex-1 space-y-1.5">
                <span className="text-sm font-medium text-[var(--color-text-secondary)]">导出格式</span>
                <BrowserSelect
                  value={format}
                  onChange={value => setFormat(value as CookieExportFormat)}
                  disabled={exporting}
                  ariaLabel="Cookie 导出格式"
                  options={[
                    { value: 'netscape', label: 'Netscape 文本（.txt）' },
                    { value: 'json', label: 'JSON 数组（.json）' },
                  ]}
                />
              </label>
              <Button onClick={handleExport} loading={exporting} disabled={!canExportCookies}>
                <Download className="w-4 h-4" />
                导出
              </Button>
            </div>
            {!canExportCookies && (
              <p className="text-xs text-[var(--color-text-muted)]">{exportDisabledReason || '当前账号或设备未开通 Cookie 导出权限'}</p>
            )}
          </div>
        ) : (
          <div className="space-y-3">
            <div className="flex items-start justify-between gap-3">
              <p className="text-sm text-[var(--color-text-muted)]">
                自动识别 Netscape 文本和浏览器扩展 JSON 数组格式，支持选择文件或粘贴内容。
              </p>
              <>
                <input
                  ref={fileInputRef}
                  type="file"
                  accept=".txt,.json,text/plain,application/json"
                  className="hidden"
                  onChange={handleFileChange}
                />
                <Button size="sm" variant="ghost" onClick={() => fileInputRef.current?.click()} disabled={importing}>
                  <FileUp className="w-4 h-4" />
                  选择文件
                </Button>
              </>
            </div>
            <Textarea
              value={content}
              onChange={event => setContent(event.target.value)}
              rows={14}
              placeholder={'# Netscape HTTP Cookie File\n.example.com\tTRUE\t/\tFALSE\t0\tsession\tabc123\n\n或粘贴 JSON：[{"domain":"example.com","name":"session","value":"abc123","path":"/"}]'}
              className="font-mono text-xs"
            />
            <div className="flex justify-end">
              <Button onClick={handleImport} loading={importing}>导入</Button>
            </div>
          </div>
        )}
      </div>
    </Modal>
  )
}
