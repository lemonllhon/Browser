import { useMemo, useState } from 'react'
import { ChevronLeft, Eye, Plus, Trash2 } from 'lucide-react'
import { Badge, Button, FormItem, Input, Modal } from '../../../../../shared/components'
import { RpaSelect as Select } from '../ui/RpaSelect'
import { configArray } from '../model/configValue'
import { makeShortID } from '../model/ids'
import type { WorkflowNodeConfig } from '../model/types'
import { displayText } from './display'
import {
  buildDesignerExportPreview,
  designerExportPlainText,
  designerExportSourceText,
  designerExportTypeText,
  exportFieldMappingRowsFromValue,
  exportFieldMappingsConfigFromRows,
  type ExportFieldMappingRow,
  type ExportPreviewRuntimeContext,
} from './exportModel'
import { booleanOptions, uniqueTextValues } from './fieldModel'

export function ExportFieldMappingsField({
  value,
  onChange,
}: {
  value: unknown
  onChange: (value: WorkflowNodeConfig[]) => void
}) {
  const rows = exportFieldMappingRowsFromValue(value)

  function save(nextRows: ExportFieldMappingRow[]) {
    onChange(exportFieldMappingsConfigFromRows(nextRows))
  }

  function updateRow(rowId: string, patch: Partial<ExportFieldMappingRow>) {
    save(rows.map(row => row.id === rowId ? { ...row, ...patch } : row))
  }

  function deleteRow(rowId: string) {
    save(rows.filter(row => row.id !== rowId))
  }

  return (
    <div className="space-y-3">
      <div className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] px-3 py-2 text-xs leading-5 text-[var(--color-text-muted)]">
        字段映射会影响预览和真实导出。关闭导出的字段会从 JSON/CSV 中移除；导出字段名为空时保留原字段名。
      </div>
      {rows.length === 0 ? (
        <div className="rounded-lg border border-dashed border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] px-3 py-4 text-center text-xs text-[var(--color-text-muted)]">
          暂无字段映射，导出时保留原字段。
        </div>
      ) : (
        <div className="divide-y divide-[var(--color-border-muted)] rounded-lg border border-[var(--color-border-muted)]">
          <div className="hidden items-center gap-2 px-3 py-2 text-[11px] font-medium text-[var(--color-text-muted)] lg:grid lg:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_96px_72px]">
            <div>原字段</div>
            <div>导出字段名</div>
            <div>是否导出</div>
            <div>操作</div>
          </div>
          {rows.map((row, index) => (
            <div key={row.id} className="grid items-end gap-2 px-3 py-3 lg:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_96px_72px]">
              <FormItem label={`原字段 ${index + 1}`}>
                <Input value={row.source} placeholder="shopName / price" onChange={event => updateRow(row.id, { source: event.target.value })} />
              </FormItem>
              <FormItem label="导出字段名">
                <Input value={row.target} placeholder="店铺名 / SKU价格" onChange={event => updateRow(row.id, { target: event.target.value })} />
              </FormItem>
              <FormItem label="导出">
                <Select value={row.enabled ? 'true' : 'false'} options={booleanOptions} onChange={event => updateRow(row.id, { enabled: event.target.value === 'true' })} />
              </FormItem>
              <Button size="sm" variant="ghost" className="h-9 self-end text-[var(--color-error)] hover:text-[var(--color-error)]" onClick={() => deleteRow(row.id)}>
                <Trash2 className="h-3.5 w-3.5" />
                删除
              </Button>
            </div>
          ))}
        </div>
      )}
      <Button size="sm" variant="secondary" onClick={() => save([...rows, { id: makeShortID('export-field'), source: '', target: '', enabled: true }])}>
        <Plus className="h-3.5 w-3.5" />
        添加字段映射
      </Button>
    </div>
  )
}

export function ExportFieldOrderField({
  value,
  mappings,
  placeholder,
  addLabel = '添加字段',
  onChange,
}: {
  value: unknown
  mappings: unknown
  placeholder?: string
  addLabel?: string
  onChange: (value: string[]) => void
}) {
  const [dragIndex, setDragIndex] = useState<number | null>(null)
  const items = configArray<string>(value)
  const mappingSuggestions = exportFieldMappingRowsFromValue(mappings)
    .filter(row => row.enabled && (row.target.trim() || row.source.trim()))
    .map(row => row.target.trim() || row.source.trim())
  const suggestions = uniqueTextValues(mappingSuggestions).filter(item => !items.includes(item))

  function updateItem(index: number, nextValue: string) {
    onChange(items.map((item, itemIndex) => itemIndex === index ? nextValue : item))
  }

  function moveItem(index: number, direction: -1 | 1) {
    const nextIndex = index + direction
    if (nextIndex < 0 || nextIndex >= items.length) return
    const next = [...items]
    const [item] = next.splice(index, 1)
    next.splice(nextIndex, 0, item)
    onChange(next)
  }

  function dropItem(index: number) {
    if (dragIndex === null || dragIndex === index) {
      setDragIndex(null)
      return
    }
    const next = [...items]
    const [item] = next.splice(dragIndex, 1)
    next.splice(index, 0, item)
    setDragIndex(null)
    onChange(next)
  }

  return (
    <div className="space-y-3">
      <div className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] px-3 py-2 text-xs leading-5 text-[var(--color-text-muted)]">
        字段顺序会影响 CSV 表头和预览；可拖拽排序，也可以用上移/下移按钮微调。
      </div>
      {items.length === 0 ? (
        <div className="rounded-lg border border-dashed border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] px-3 py-4 text-center text-xs text-[var(--color-text-muted)]">
          暂无字段顺序，CSV 会按剩余字段名排序。
        </div>
      ) : (
        <div className="space-y-2">
          {items.map((item, index) => (
            <div
              key={`${item}-${index}`}
              draggable
              onDragStart={() => setDragIndex(index)}
              onDragOver={event => event.preventDefault()}
              onDrop={() => dropItem(index)}
              onDragEnd={() => setDragIndex(null)}
              className={[
                'grid gap-2 rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-2 md:grid-cols-[32px_minmax(0,1fr)_112px]',
                dragIndex === index ? 'border-[var(--color-accent)] bg-[var(--color-accent-muted)]/40' : '',
              ].join(' ')}
            >
              <div className="flex h-9 items-center justify-center rounded-md bg-[var(--color-bg-secondary)] text-xs font-semibold text-[var(--color-text-muted)]" title="拖拽排序">
                {index + 1}
              </div>
              <Input value={item} placeholder={placeholder ? displayText(placeholder) : '字段名'} onChange={event => updateItem(index, event.target.value)} />
              <div className="flex items-center justify-end gap-1">
                <Button size="sm" variant="ghost" onClick={() => moveItem(index, -1)} disabled={index === 0} title="上移">
                  <ChevronLeft className="h-3.5 w-3.5 rotate-90" />
                </Button>
                <Button size="sm" variant="ghost" onClick={() => moveItem(index, 1)} disabled={index === items.length - 1} title="下移">
                  <ChevronLeft className="h-3.5 w-3.5 -rotate-90" />
                </Button>
                <Button size="sm" variant="ghost" className="text-[var(--color-error)] hover:text-[var(--color-error)]" onClick={() => onChange(items.filter((_, itemIndex) => itemIndex !== index))} title="删除">
                  <Trash2 className="h-3.5 w-3.5" />
                </Button>
              </div>
            </div>
          ))}
        </div>
      )}
      {suggestions.length > 0 ? (
        <div className="flex max-h-20 flex-wrap gap-1 overflow-auto rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] px-2 py-1.5">
          <span className="mr-1 text-[11px] text-[var(--color-text-muted)]">从字段映射添加</span>
          {suggestions.slice(0, 16).map(item => (
            <button
              key={item}
              type="button"
              className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] px-2 py-1 text-[11px] text-[var(--color-text-secondary)] transition-colors hover:border-[var(--color-accent)] hover:text-[var(--color-accent)]"
              onClick={() => onChange([...items, item])}
            >
              {item}
            </button>
          ))}
        </div>
      ) : null}
      <Button size="sm" variant="secondary" onClick={() => onChange([...items, ''])}>
        <Plus className="h-3.5 w-3.5" />
        {addLabel}
      </Button>
    </div>
  )
}

export function ExportPreviewField({
  config,
  previewContext,
}: {
  config: WorkflowNodeConfig
  previewContext?: ExportPreviewRuntimeContext
}) {
  const [open, setOpen] = useState(false)
  const preview = useMemo(() => buildDesignerExportPreview(config, previewContext), [config, previewContext])
  const csvLike = preview.type === 'csv'
  const jsonText = useMemo(() => JSON.stringify(Array.isArray(preview.payload) ? preview.items : preview.payload, null, 2), [preview.items, preview.payload])
  const plainText = useMemo(() => designerExportPlainText(preview.payload, config), [preview.payload, config])

  return (
    <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] p-3">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <div className="text-xs font-semibold text-[var(--color-text-secondary)]">导出前预览</div>
          <div className="mt-0.5 text-[11px] text-[var(--color-text-muted)]">
            数据源：{designerExportSourceText(preview.source)} / 格式：{designerExportTypeText(preview.type)} / {preview.rowCount} 行
          </div>
          <div className="mt-0.5 text-[11px] text-[var(--color-text-muted)]">预览仅显示本次导出的数据；实际运行时才会递增文件编号或合并已有文件。</div>
        </div>
        <Button size="sm" variant="secondary" onClick={() => setOpen(true)}>
          <Eye className="h-3.5 w-3.5" />
          打开预览
        </Button>
      </div>
      {preview.empty ? (
        <div className="mt-2 rounded-md border border-dashed border-[var(--color-border-default)] px-3 py-2 text-xs text-[var(--color-text-muted)]">
          当前存储/最近运行中没有可预览的数据；运行工作流后可在这里确认导出结构。
        </div>
      ) : null}
      <Modal
        open={open}
        onClose={() => setOpen(false)}
        title="导出预览"
        width="920px"
        footer={<Button type="button" onClick={() => setOpen(false)}>关闭</Button>}
      >
        <div className="space-y-3">
          <div className="flex flex-wrap items-center gap-2">
            <Badge variant={preview.empty ? 'warning' : 'success'}>{preview.empty ? '无数据' : `${preview.rowCount} 行`}</Badge>
            <Badge variant="info">{designerExportTypeText(preview.type)}</Badge>
            <Badge variant="default">{designerExportSourceText(preview.source)}</Badge>
            <span className="text-xs text-[var(--color-text-muted)]">最多显示 {preview.previewRows} 行</span>
          </div>

          {csvLike ? (
            <div className="overflow-hidden rounded-lg border border-[var(--color-border-muted)]">
              <div className="overflow-auto">
                <table className="min-w-full divide-y divide-[var(--color-border-muted)] text-left text-xs">
                  <thead className="bg-[var(--color-bg-secondary)] text-[var(--color-text-secondary)]">
                    <tr>
                      {preview.headers.length > 0 ? preview.headers.map(header => (
                        <th key={header} className="whitespace-nowrap px-3 py-2 font-medium">{header}</th>
                      )) : <th className="px-3 py-2 font-medium">value</th>}
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-[var(--color-border-muted)]">
                    {preview.rows.length > 0 ? preview.rows.map((row, rowIndex) => (
                      <tr key={rowIndex}>
                        {(preview.headers.length > 0 ? preview.headers : ['value']).map((_, cellIndex) => (
                          <td key={cellIndex} className="max-w-[220px] truncate px-3 py-2 text-[var(--color-text-primary)]" title={row[cellIndex] || ''}>
                            {row[cellIndex] || ''}
                          </td>
                        ))}
                      </tr>
                    )) : (
                      <tr>
                        <td className="px-3 py-6 text-center text-[var(--color-text-muted)]" colSpan={Math.max(preview.headers.length, 1)}>暂无预览行</td>
                      </tr>
                    )}
                  </tbody>
                </table>
              </div>
            </div>
          ) : preview.type === 'plain-text' ? (
            <pre className="max-h-[420px] overflow-auto rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] p-3 text-xs leading-5 text-[var(--color-text-primary)]">{plainText || '暂无文本预览'}</pre>
          ) : (
            <pre aria-label="JSON 导出预览" className="max-h-[420px] overflow-auto rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] p-3 text-xs leading-5 text-[var(--color-text-primary)]">{jsonText}</pre>
          )}
        </div>
      </Modal>
    </div>
  )
}
