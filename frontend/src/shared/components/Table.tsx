import type { CSSProperties, HTMLAttributes, MouseEvent, ReactNode } from 'react'
import clsx from 'clsx'
import { ArrowUp, ArrowDown } from 'lucide-react'

export type SortOrder = 'asc' | 'desc' | undefined

export interface SorterResult {
  column: string
  order: SortOrder
}

export interface TableColumn<T> {
  key: string
  title: ReactNode
  width?: string | number
  minWidth?: string | number
  maxWidth?: string | number
  fixed?: 'left' | 'right'
  fixedWidth?: boolean
  align?: 'left' | 'center' | 'right'
  headerAlign?: 'left' | 'center' | 'right'
  render?: (value: unknown, record: T, index: number) => ReactNode
  sortable?: boolean // 是否可排序
}

interface TableProps<T> {
  columns: TableColumn<T>[]
  data: T[]
  rowKey: string | ((record: T) => string)
  loading?: boolean
  emptyText?: string
  onRowClick?: (record: T) => void
  className?: string
  maxHeight?: string  // 表格最大高度，默认 'calc(100vh - 320px)'
  stickyHeader?: boolean  // 是否固定表头，默认 true
  onSort?: (sorterResult: SorterResult) => void // 排序变化回调
  sortColumn?: string // 当前排序的列
  sortOrder?: SortOrder // 当前排序方式
  tableLayout?: 'auto' | 'fixed'
  tableMinWidth?: string
  autoMinWidth?: boolean
  density?: 'default' | 'compact'
  getRowProps?: (record: T, index: number) => HTMLAttributes<HTMLTableRowElement>
}

export function Table<T extends object>({
  columns,
  data,
  rowKey,
  loading = false,
  emptyText = '暂无数据',
  onRowClick,
  className,
  maxHeight = 'calc(100vh - 320px)',
  stickyHeader = true,
  onSort,
  sortColumn,
  sortOrder,
  tableLayout = 'auto',
  tableMinWidth,
  autoMinWidth = false,
  density = 'default',
  getRowProps,
}: TableProps<T>) {
  const getRowKey = (record: T, index: number): string => {
    if (typeof rowKey === 'function') {
      return rowKey(record)
    }
    const value = getRecordValue(record, rowKey)
    return value === undefined || value === null ? index.toString() : String(value)
  }

  const getRecordValue = (record: T, key: string): unknown => (record as Record<string, unknown>)[key]

  const renderDefaultCell = (value: unknown): ReactNode => {
    if (value === null || value === undefined) return null
    if (typeof value === 'string' || typeof value === 'number') return value
    if (typeof value === 'boolean') return value ? '是' : '否'
    return String(value)
  }

  const pixelWidth = (value: string | number | undefined) => {
    if (typeof value === 'number') return value
    const matched = typeof value === 'string' ? value.trim().match(/^(\d+(?:\.\d+)?)px$/) : null
    return matched ? Number(matched[1]) : 0
  }

  const resolvedTableMinWidth = tableMinWidth || (autoMinWidth
    ? `${columns.reduce((total, column) => total + (pixelWidth(column.minWidth) || pixelWidth(column.width) || 120), 0)}px`
    : undefined)

  const columnStyle = (column: TableColumn<T>): CSSProperties => {
    const fixedWidth = column.fixedWidth ? column.width : undefined
    return {
      width: column.width,
      minWidth: fixedWidth || column.minWidth,
      maxWidth: fixedWidth || column.maxWidth,
    }
  }

  const headerCellClassName = density === 'compact'
    ? 'px-2.5 py-2 text-[11px] font-semibold text-[var(--color-text-muted)] uppercase tracking-wider bg-[var(--color-bg-muted)]'
    : 'px-4 py-3 text-xs font-semibold text-[var(--color-text-muted)] uppercase tracking-wider bg-[var(--color-bg-muted)]'
  const bodyCellClassName = density === 'compact'
    ? 'px-2.5 py-2 text-xs text-[var(--color-text-secondary)] transition-colors duration-150 group-hover:bg-[var(--color-bg-muted)]'
    : 'px-4 py-3.5 text-sm text-[var(--color-text-secondary)] transition-colors duration-150 group-hover:bg-[var(--color-bg-muted)]'

  if (loading) {
    return (
      <div className={clsx('flex items-center justify-center py-16', className)} style={{ maxHeight }}>
        <div className="flex flex-col items-center gap-3">
          <div className="w-6 h-6 border-2 border-[var(--color-border-default)] border-t-[var(--color-accent)] rounded-full animate-spin" />
          <span className="text-sm text-[var(--color-text-muted)]">加载中...</span>
        </div>
      </div>
    )
  }

  const handleSortClick = (column: TableColumn<T>) => {
    if (!column.sortable || !onSort) return;

    let newOrder: SortOrder;
    if (sortColumn !== column.key) {
      newOrder = 'asc';
    } else {
      newOrder = sortOrder === 'asc' ? 'desc' : sortOrder === 'desc' ? undefined : 'asc';
    }

    onSort({ column: column.key, order: newOrder });
  };

  // 渲染排序图标
  const renderSortIcon = (column: TableColumn<T>) => {
    if (!column.sortable) return null;

    if (sortColumn === column.key) {
      if (sortOrder === 'asc') {
        return <ArrowUp className="w-3.5 h-3.5 ml-1 text-[var(--color-accent)]" />;
      }
      if (sortOrder === 'desc') {
        return <ArrowDown className="w-3.5 h-3.5 ml-1 text-[var(--color-accent)]" />;
      }
    }

    return (
      <span className="text-[var(--color-text-muted)] ml-1 opacity-40 group-hover:opacity-70">
        <ArrowUp className="w-3 h-3" />
      </span>
    );
  };

  return (
    <div
      className={clsx('overflow-auto', className)}
      style={{ maxHeight }}
    >
      <table className="min-w-full w-full" style={{ tableLayout, minWidth: resolvedTableMinWidth, width: '100%' }}>
        <colgroup>
          {columns.map(column => <col key={column.key} style={columnStyle(column)} />)}
        </colgroup>
        <thead className={clsx(stickyHeader && 'sticky top-0 z-10')}>
          <tr>
            {columns.map((col) => (
              <th
                key={col.key}
                className={clsx(
                  headerCellClassName,
                  (col.headerAlign || col.align) === 'center' && 'text-center',
                  (col.headerAlign || col.align) === 'right' && 'text-right',
                  !(col.headerAlign || col.align) && 'text-left',
                  col.sortable && 'cursor-pointer group hover:text-[var(--color-text-primary)]',
                  col.fixed === 'right' && 'sticky right-0 z-20 border-l border-[var(--color-border-default)]',
                  col.fixed === 'left' && 'sticky left-0 z-20 border-r border-[var(--color-border-default)]'
                )}
                style={columnStyle(col)}
                onClick={() => col.sortable && handleSortClick(col)}
              >
                <span
                  className={clsx(
                    'flex items-center',
                    (col.headerAlign || col.align) === 'center' && 'justify-center',
                    (col.headerAlign || col.align) === 'right' && 'justify-end'
                  )}
                >
                  {col.title}
                  {renderSortIcon(col)}
                </span>
              </th>
            ))}
          </tr>
        </thead>
        <tbody className="divide-y divide-[var(--color-border-muted)] bg-[var(--color-bg-surface)]">
          {data.length === 0 ? (
            <tr>
              <td colSpan={columns.length} className="px-4 py-16 text-center">
                <div className="flex flex-col items-center gap-2">
                  <div className="w-12 h-12 rounded-full bg-[var(--color-bg-muted)] flex items-center justify-center">
                    <svg className="w-6 h-6 text-[var(--color-text-muted)]" fill="none" viewBox="0 0 24 24" stroke="currentColor">
                      <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={1.5} d="M20 13V6a2 2 0 00-2-2H6a2 2 0 00-2 2v7m16 0v5a2 2 0 01-2 2H6a2 2 0 01-2-2v-5m16 0h-2.586a1 1 0 00-.707.293l-2.414 2.414a1 1 0 01-.707.293h-3.172a1 1 0 01-.707-.293l-2.414-2.414A1 1 0 006.586 13H4" />
                    </svg>
                  </div>
                  <span className="text-sm text-[var(--color-text-muted)]">{emptyText}</span>
                </div>
              </td>
            </tr>
          ) : (
            data.map((record, index) => {
              const rowProps = getRowProps?.(record, index) || {}
              const {
                className: rowClassName,
                onClick: rowOnClick,
                ...restRowProps
              } = rowProps

              return (
                <tr
                  key={getRowKey(record, index)}
                  {...restRowProps}
                  className={clsx(
                    'group hover:bg-[var(--color-bg-muted)]/50 transition-colors duration-150',
                    onRowClick && 'cursor-pointer',
                    rowClassName
                  )}
                  onClick={(event: MouseEvent<HTMLTableRowElement>) => {
                    rowOnClick?.(event)
                    if (!event.defaultPrevented) {
                      onRowClick?.(record)
                    }
                  }}
                >
                  {columns.map((col) => (
                    <td
                      key={col.key}
                      className={clsx(
                        bodyCellClassName,
                        col.align === 'center' && 'text-center',
                        col.align === 'right' && 'text-right',
                        col.fixed === 'right' && 'sticky right-0 z-[5] border-l border-[var(--color-border-default)] bg-[var(--color-bg-surface)] group-hover:bg-[var(--color-bg-muted)]',
                        col.fixed === 'left' && 'sticky left-0 z-[5] border-r border-[var(--color-border-default)] bg-[var(--color-bg-surface)] group-hover:bg-[var(--color-bg-muted)]'
                      )}
                      style={columnStyle(col)}
                    >
                      {col.render
                        ? col.render(getRecordValue(record, col.key), record, index)
                        : renderDefaultCell(getRecordValue(record, col.key))}
                    </td>
                  ))}
                </tr>
              )
            })
          )}
        </tbody>
      </table>
    </div>
  )
}
