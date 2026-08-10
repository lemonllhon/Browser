import { ChevronsLeft, ChevronLeft, ChevronRight, ChevronsRight } from 'lucide-react'
import { Button } from '../../../../shared/components'
import { BrowserSelect } from '../BrowserThemeControls'

interface BrowserListPaginationProps {
  currentPage: number
  pageSize: number
  total: number
  onPageChange: (page: number) => void
  onPageSizeChange: (pageSize: number) => void
}

export const BROWSER_LIST_PAGE_SIZE_OPTIONS = [5, 10, 15, 20, 50, 100]

export function normalizeBrowserListPageSize(value: number) {
  return BROWSER_LIST_PAGE_SIZE_OPTIONS.includes(value) ? value : 5
}

export function BrowserListPagination({
  currentPage,
  pageSize,
  total,
  onPageChange,
  onPageSizeChange,
}: BrowserListPaginationProps) {
  const totalPages = Math.max(1, Math.ceil(total / pageSize))
  const safePage = Math.min(Math.max(1, currentPage), totalPages)
  const start = total === 0 ? 0 : (safePage - 1) * pageSize + 1
  const end = total === 0 ? 0 : Math.min(total, safePage * pageSize)

  return (
    <div className="flex shrink-0 flex-col gap-3 border-t border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] px-4 py-3 text-sm text-[var(--color-text-secondary)] md:flex-row md:items-center md:justify-between">
      <div className="flex items-center gap-2">
        <span className="text-xs text-[var(--color-text-muted)]">每页</span>
        <BrowserSelect
          value={String(pageSize)}
          onChange={value => onPageSizeChange(normalizeBrowserListPageSize(Number(value)))}
          options={BROWSER_LIST_PAGE_SIZE_OPTIONS.map(value => ({ value: String(value), label: `${value} 条` }))}
          className="w-24"
        />
        <span className="text-xs text-[var(--color-text-muted)]">共 {total} 条</span>
      </div>
      <div className="flex items-center justify-between gap-3 md:justify-end">
        <span className="text-xs text-[var(--color-text-muted)]">
          {start}-{end} / {total}
        </span>
        <div className="flex items-center gap-1.5">
          <Button
            type="button"
            variant="secondary"
            size="sm"
            disabled={safePage <= 1}
            onClick={() => onPageChange(1)}
            title="第一页"
          >
            <ChevronsLeft className="h-4 w-4" />
          </Button>
          <Button
            type="button"
            variant="secondary"
            size="sm"
            disabled={safePage <= 1}
            onClick={() => onPageChange(safePage - 1)}
            title="上一页"
          >
            <ChevronLeft className="h-4 w-4" />
          </Button>
          <span className="inline-flex h-8 min-w-[4.5rem] items-center justify-center rounded-md border border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] px-2 text-xs font-medium text-[var(--color-text-primary)]">
            {safePage} / {totalPages}
          </span>
          <Button
            type="button"
            variant="secondary"
            size="sm"
            disabled={safePage >= totalPages}
            onClick={() => onPageChange(safePage + 1)}
            title="下一页"
          >
            <ChevronRight className="h-4 w-4" />
          </Button>
          <Button
            type="button"
            variant="secondary"
            size="sm"
            disabled={safePage >= totalPages}
            onClick={() => onPageChange(totalPages)}
            title="最后一页"
          >
            <ChevronsRight className="h-4 w-4" />
          </Button>
        </div>
      </div>
    </div>
  )
}
