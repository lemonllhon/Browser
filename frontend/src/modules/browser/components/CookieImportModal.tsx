import { useRef, useState } from 'react'
import type { ChangeEvent } from 'react'
import { FileUp } from 'lucide-react'
import { Button, Modal, Textarea, toast } from '../../../shared/components'
import type { CookieImportResult } from '../types'
import { importBrowserCookies } from '../api'
import { resolveActionErrorMessage } from '../utils/actionErrors'

interface Props {
  open: boolean
  profileId: string
  onClose: () => void
  onImported?: (result: CookieImportResult) => void | Promise<void>
}

export function CookieImportModal({ open, profileId, onClose, onImported }: Props) {
  const [content, setContent] = useState('')
  const [importing, setImporting] = useState(false)
  const fileInputRef = useRef<HTMLInputElement | null>(null)

  const close = () => {
    setContent('')
    onClose()
  }

  const handleFileChange = async (event: ChangeEvent<HTMLInputElement>) => {
    const file = event.target.files?.[0]
    event.target.value = ''
    if (!file) return
    try {
      setContent(await file.text())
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
      close()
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
      title="导入 Cookie"
      width="680px"
      footer={(
        <>
          <Button variant="secondary" onClick={close} disabled={importing}>取消</Button>
          <Button onClick={handleImport} loading={importing}>导入</Button>
        </>
      )}
    >
      <div className="space-y-3">
        <div className="flex items-center justify-between gap-3">
          <p className="text-sm text-[var(--color-text-muted)]">
            自动识别 Netscape 文本和浏览器扩展 JSON 数组格式，支持粘贴或导入文件。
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
      </div>
    </Modal>
  )
}
