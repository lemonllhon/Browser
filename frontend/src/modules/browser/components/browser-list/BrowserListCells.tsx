import { useEffect, useRef, useState } from 'react'
import type { MouseEvent } from 'react'
import { ChevronDown, ChevronUp, Copy, Pencil, RefreshCw } from 'lucide-react'
import { toast } from '../../../../shared/components'
import { regenerateBrowserProfileCode, setBrowserProfileCode } from '../../api'
import { resolveActionErrorMessage } from '../../utils/actionErrors'

type LaunchCodeCellProps = {
  profileId: string
  code: string
  onRefresh: () => void
}

export function LaunchCodeCell({ profileId, code, onRefresh }: LaunchCodeCellProps) {
  const [loading, setLoading] = useState(false)

  const handleCopy = () => {
    if (!code) return
    navigator.clipboard.writeText(code).then(() => toast.success('已复制快捷码'))
  }

  const handleRegenerate = async () => {
    setLoading(true)
    try {
      await regenerateBrowserProfileCode(profileId)
      onRefresh()
      toast.success('快捷码已重新生成')
    } catch {
      toast.error('重新生成失败')
    } finally {
      setLoading(false)
    }
  }

  const handleCustomCode = async () => {
    const next = prompt('请输入自定义 Code（4-32位，仅支持字母/数字/_/-）', code || '')
    if (next == null) return
    const value = next.trim()
    if (!value) {
      toast.error('Code 不能为空')
      return
    }
    setLoading(true)
    try {
      const applied = await setBrowserProfileCode(profileId, value)
      onRefresh()
      toast.success(`Code 已更新为 ${applied}`)
    } catch (error: unknown) {
      toast.error(resolveActionErrorMessage(error, '设置自定义 Code 失败'))
    } finally {
      setLoading(false)
    }
  }

  if (!code) return <span className="text-[var(--color-text-muted)] text-xs">-</span>

  return (
    <div className="flex items-center gap-1">
      <code className="text-xs font-mono bg-[var(--color-bg-secondary)] px-1.5 py-0.5 rounded text-[var(--color-accent)]">{code}</code>
      <button onClick={handleCopy} className="p-0.5 hover:text-[var(--color-accent)] text-[var(--color-text-muted)] transition-colors" title="复制">
        <Copy className="w-3 h-3" />
      </button>
      <button onClick={handleRegenerate} disabled={loading} className="p-0.5 hover:text-[var(--color-accent)] text-[var(--color-text-muted)] transition-colors disabled:opacity-50" title="重新生成">
        <RefreshCw className="w-3 h-3" />
      </button>
      <button onClick={handleCustomCode} disabled={loading} className="p-0.5 hover:text-[var(--color-accent)] text-[var(--color-text-muted)] transition-colors disabled:opacity-50" title="自定义">
        <Pencil className="w-3 h-3" />
      </button>
    </div>
  )
}

export function CopyProfileNameButton({ name }: { name: string }) {
  const handleCopy = (event: MouseEvent) => {
    event.preventDefault()
    event.stopPropagation()
    if (!name) return
    navigator.clipboard.writeText(name).then(() => toast.success('已复制实例名称'))
  }

  return (
    <button
      type="button"
      onClick={handleCopy}
      className="p-0.5 rounded text-[var(--color-text-muted)] hover:text-[var(--color-accent)] hover:bg-[var(--color-bg-secondary)] transition-colors shrink-0"
      title="复制实例名称"
    >
      <Copy className="w-3 h-3" />
    </button>
  )
}

export function KeywordInlineRow({ keywords, onOpen }: { keywords: string[]; onOpen?: () => void }) {
  const [expanded, setExpanded] = useState(false)
  const cRef = useRef<HTMLDivElement | null>(null)
  const [isOverflowing, setIsOverflowing] = useState(false)

  useEffect(() => {
    if (cRef.current) {
      setIsOverflowing(cRef.current.scrollHeight > 36)
    }
  }, [cRef, keywords])

  const handleCopyKeyword = (event: MouseEvent, keyword: string) => {
    event.stopPropagation()
    if (!keyword) return
    navigator.clipboard.writeText(keyword)
      .then(() => toast.success('关键字已复制'))
      .catch(() => toast.error('复制失败'))
  }

  if (!keywords?.length) {
    return (
      <span
        className={`text-xs text-[var(--color-text-muted)] italic ${onOpen ? 'cursor-pointer' : ''}`}
        title={onOpen ? '单击编辑关键字' : undefined}
        onClick={onOpen}
      >
        暂无关键字
      </span>
    )
  }

  return (
    <div
      className={`flex items-start gap-4 w-full ${onOpen ? 'cursor-pointer' : ''}`}
      title={onOpen ? '单击编辑关键字' : undefined}
      onClick={onOpen}
    >
      <div
        ref={cRef}
        className={`flex flex-wrap gap-2 flex-1 transition-all duration-300 ${expanded ? '' : 'overflow-hidden max-h-[32px]'}`}
      >
        {keywords.map((kw, i) => (
          <button
            type="button"
            key={i}
            className="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-md text-xs text-left
              bg-[var(--color-bg-surface)] border border-[var(--color-border-default)]
              text-[var(--color-text-secondary)] max-w-[200px] hover:text-[var(--color-accent)] hover:border-[var(--color-accent)]/40 transition-colors"
            title={`复制关键字：${kw}`}
            onClick={event => handleCopyKeyword(event, kw)}
          >
            <span className="text-[var(--color-text-muted)] font-mono shrink-0">{i + 1}.</span>
            <span className="truncate">{kw}</span>
          </button>
        ))}
      </div>
      {isOverflowing && (
        <button
          onClick={(event) => {
            event.stopPropagation()
            setExpanded(!expanded)
          }}
          onDoubleClick={event => event.stopPropagation()}
          className="shrink-0 flex items-center gap-1 text-xs font-medium text-[var(--color-accent)] hover:text-[var(--color-accent-hover)] mt-1 focus:outline-none"
        >
          {expanded ? (
            <>收回 <ChevronUp className="w-3.5 h-3.5" /></>
          ) : (
            <>展开详情 <ChevronDown className="w-3.5 h-3.5" /></>
          )}
        </button>
      )}
    </div>
  )
}
