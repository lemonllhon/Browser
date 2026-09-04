import { MousePointer2, Plus, Trash2 } from 'lucide-react'
import { Badge, Button, FormItem, Input, Textarea } from '../../../../../shared/components'
import { RpaSelect as Select } from '../ui/RpaSelect'
import { configArray, configToBool, configToText, isPlainObject, recordFromUnknown } from '../model/configValue'
import { makeShortID } from '../model/ids'
import type { WorkflowNodeConfig } from '../model/types'
import {
  dataMappingConfigFromRows,
  dataMappingLastPathSegment,
  dataMappingPathPresets,
  dataMappingRowsFromValue,
  type DataMappingFieldRow,
} from './dataMappingModel'
import {
  cleanDetailMergeConfig,
  detailMergeBoolValue,
  detailMergeConfigFromValue,
  detailMergeFieldRowsFromValue,
  detailMergeFirstConfiguredValue,
  detailMergeListFromRows,
  type DetailMergeFieldRow,
} from './detailMergeModel'
import { ReferenceInputField, TemplateTokenChips } from './EditorPrimitives'
import { appendTemplateToken, booleanOptions, selectorFindOptions, uniqueTextValues } from './fieldModel'
import type { ConfigEditorContext } from './types'

const insertDataFileActionOptions = [
  { value: 'default', label: '自动识别' },
  { value: 'text', label: '按文本读取' },
  { value: 'base64', label: 'Base64' },
  { value: 'json', label: 'JSON / CSV / xlsx 数组' },
  { value: 'json-header', label: 'CSV / xlsx 首行作为字段' },
]

export function SelectorActionConfigField({
  value,
  onChange,
}: {
  value: unknown
  onChange: (value: WorkflowNodeConfig) => void
}) {
  const action = recordFromUnknown(value)
  const clickPoint = recordFromUnknown(action.clickPoint)

  function patchAction(patch: WorkflowNodeConfig) {
    onChange({ ...action, ...patch })
  }

  function patchClickPoint(patch: WorkflowNodeConfig) {
    patchAction({ clickPoint: { ...clickPoint, ...patch } })
  }

  return (
    <div className="space-y-3 rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] p-3">
      <div className="flex items-center gap-2 text-xs font-medium text-[var(--color-text-secondary)]">
        <MousePointer2 className="h-3.5 w-3.5" />
        元素拾取/录制回填的执行建议
      </div>
      <div className="grid items-end gap-2 md:grid-cols-2">
        <FormItem label="查找方式">
          <Select value={configToText(action.findBy || 'cssSelector')} onChange={event => patchAction({ findBy: event.target.value })} options={selectorFindOptions} />
        </FormItem>
        <FormItem label="稳定性分数">
          <Input type="number" min={0} max={100} value={configToText(action.stabilityScore)} onChange={event => patchAction({ stabilityScore: Number(event.target.value || 0) })} />
        </FormItem>
      </div>
      <FormItem label="推荐选择器">
        <Textarea rows={2} value={configToText(action.recommendedSelector)} onChange={event => patchAction({ recommendedSelector: event.target.value })} />
      </FormItem>
      <div className="grid items-end gap-2 md:grid-cols-2">
        <FormItem label="点击 X">
          <Input type="number" value={configToText(clickPoint.x)} onChange={event => patchClickPoint({ x: Number(event.target.value || 0) })} />
        </FormItem>
        <FormItem label="点击 Y">
          <Input type="number" value={configToText(clickPoint.y)} onChange={event => patchClickPoint({ y: Number(event.target.value || 0) })} />
        </FormItem>
      </div>
      <FormItem label="动作提示">
        <Input value={configToText(action.actionHint)} onChange={event => patchAction({ actionHint: event.target.value })} />
      </FormItem>
    </div>
  )
}

export function InsertDataListField({
  value,
  editorContext,
  onChange,
}: {
  value: unknown
  editorContext: ConfigEditorContext
  onChange: (value: WorkflowNodeConfig[]) => void
}) {
  const rows = configArray<unknown>(value).map(row => isPlainObject(row) ? row : {})

  function addRow() {
    onChange([...rows, { type: 'column', name: '', value: '', isFile: false, action: 'default', filePath: '', xlsSheet: '', xlsRange: '' }])
  }

  function updateRow(index: number, patch: WorkflowNodeConfig) {
    onChange(rows.map((row, rowIndex) => rowIndex === index ? { ...row, ...patch } : row))
  }

  function deleteRow(index: number) {
    onChange(rows.filter((_, rowIndex) => rowIndex !== index))
  }

  return (
    <div className="space-y-3">
      {rows.length === 0 ? (
        <div className="rounded-lg border border-dashed border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] px-3 py-4 text-center text-xs text-[var(--color-text-muted)]">
          暂无插入数据
        </div>
      ) : rows.map((row, index) => {
        const itemType = configToText(row.type || 'column')
        const isFile = configToBool(row.isFile)
        return (
          <div key={index} className="rounded-lg border border-[var(--color-border-muted)] p-3">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="text-xs font-medium text-[var(--color-text-secondary)]">数据项 {index + 1}</div>
              <Button size="sm" variant="ghost" className="text-[var(--color-error)] hover:text-[var(--color-error)]" onClick={() => deleteRow(index)}>
                <Trash2 className="h-3.5 w-3.5" />
                删除
              </Button>
            </div>
            <div className="mt-2 grid items-start gap-3 md:grid-cols-[130px_minmax(0,1fr)_120px]">
              <FormItem label="写入目标">
                <Select value={itemType || 'column'} onChange={event => updateRow(index, { type: event.target.value })} options={[{ value: 'column', label: '数据列' }, { value: 'variable', label: '变量' }]} />
              </FormItem>
              <FormItem label={itemType === 'variable' ? '变量名' : '列名'}>
                <ReferenceInputField
                  value={row.name}
                  options={itemType === 'variable' ? editorContext.variableNames : editorContext.dataColumns}
                  placeholder={itemType === 'variable' ? 'variableName' : 'column_name'}
                  emptyText={itemType === 'variable' ? '暂无变量' : '暂无数据列'}
                  onChange={next => updateRow(index, { name: next })}
                />
              </FormItem>
              <FormItem label="来源">
                <Select value={isFile ? 'true' : 'false'} onChange={event => updateRow(index, { isFile: event.target.value === 'true' })} options={[{ value: 'false', label: '直接值' }, { value: 'true', label: '文件导入' }]} />
              </FormItem>
            </div>
            {isFile ? (
              <div className="mt-3 grid items-end gap-3 md:grid-cols-[minmax(0,1fr)_160px]">
                <FormItem label="文件路径 / URL / Data URL">
                  <Input value={configToText(row.filePath)} placeholder="C:\\data.csv / https://... / data:..." onChange={event => updateRow(index, { filePath: event.target.value })} />
                </FormItem>
                <FormItem label="读取方式">
                  <Select value={configToText(row.action || 'default')} onChange={event => updateRow(index, { action: event.target.value })} options={insertDataFileActionOptions} />
                </FormItem>
                <FormItem label="xlsx 工作表">
                  <Input value={configToText(row.xlsSheet)} placeholder="Sheet1 或留空" onChange={event => updateRow(index, { xlsSheet: event.target.value })} />
                </FormItem>
                <FormItem label="xlsx 范围">
                  <Input value={configToText(row.xlsRange)} placeholder="A1:C20 或留空" onChange={event => updateRow(index, { xlsRange: event.target.value })} />
                </FormItem>
              </div>
            ) : (
              <FormItem label="值" className="mt-3">
                <Textarea rows={3} value={configToText(row.value)} placeholder='文本、JSON、{{variables.name}}' onChange={event => updateRow(index, { value: event.target.value })} />
              </FormItem>
            )}
          </div>
        )
      })}
      <Button size="sm" variant="secondary" onClick={addRow}>
        <Plus className="h-3.5 w-3.5" />
        添加数据
      </Button>
    </div>
  )
}

export function DetailMergeConfigField({
  value,
  editorContext,
  onChange,
}: {
  value: unknown
  editorContext: ConfigEditorContext
  onChange: (value: WorkflowNodeConfig) => void
}) {
  const config = detailMergeConfigFromValue(value)
  const detailRows = detailMergeFieldRowsFromValue(detailMergeFirstConfiguredValue(config.details, config.parent, config.parentFields, config.detailFields))
  const topLevelRows = detailMergeFieldRowsFromValue(detailMergeFirstConfiguredValue(config.topLevel, config.product, config.productFields))
  const enabled = detailMergeBoolValue(config.enabled, true)
  const includeLastDetail = detailMergeBoolValue(config.includeLastDetail, true)
  const includeInsertedRow = detailMergeBoolValue(config.includeInsertedRow, true)
  const includeLastSkus = detailMergeBoolValue(config.includeLastSkus, true)
  const rowRole = configToText(config.rowRole || config.mergeRowInto || 'details')
  const mode = configToText(config.mode || config.appendMode || 'append')
  const skusVariable = configToText(config.skusVariable || config.skuVariable || config.rowsVariable)

  function patchConfig(patch: WorkflowNodeConfig) {
    onChange(cleanDetailMergeConfig({ ...config, ...patch }))
  }

  return (
    <div className="space-y-3">
      <div className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] px-3 py-2 text-xs leading-5 text-[var(--color-text-muted)]">
        默认会合并当前点击对象、上次详情字段和上次 SKU。这里填写任意细化规则后，即使上方“追加到商品详情结果”为否，仍会按本规则执行；如需临时关闭，请把“启用细化合并”设为否。
      </div>

      <div className="grid items-end gap-3 md:grid-cols-3">
        <FormItem label="启用细化合并">
          <Select value={enabled ? 'true' : 'false'} options={booleanOptions} onChange={event => patchConfig({ enabled: event.target.value === 'true' })} />
        </FormItem>
        <FormItem label="写入模式">
          <Select
            value={mode || 'append'}
            options={[
              { value: 'append', label: '追加到详情结果' },
              { value: 'replace-last', label: '替换最后一条详情结果' },
            ]}
            onChange={event => patchConfig({ mode: event.target.value })}
          />
        </FormItem>
        <FormItem label="当前插入行用途">
          <Select
            value={rowRole || 'details'}
            options={[
              { value: 'details', label: '作为商品父级字段' },
              { value: 'skus', label: '作为 SKU 明细行' },
              { value: 'both', label: '父级字段和 SKU 都写入' },
            ]}
            onChange={event => patchConfig({ rowRole: event.target.value })}
          />
        </FormItem>
        <FormItem label="包含上次详情字段">
          <Select value={includeLastDetail ? 'true' : 'false'} options={booleanOptions} onChange={event => patchConfig({ includeLastDetail: event.target.value === 'true' })} />
        </FormItem>
        <FormItem label="包含当前插入行">
          <Select value={includeInsertedRow ? 'true' : 'false'} options={booleanOptions} onChange={event => patchConfig({ includeInsertedRow: event.target.value === 'true' })} />
        </FormItem>
        <FormItem label="包含上次 SKU">
          <Select value={includeLastSkus ? 'true' : 'false'} options={booleanOptions} onChange={event => patchConfig({ includeLastSkus: event.target.value === 'true' })} />
        </FormItem>
      </div>

      <FormItem label="SKU 来源变量" hint="为空时优先使用 __lastSkus，再回退到 last.skus。">
        <ReferenceInputField
          value={skusVariable}
          options={editorContext.variableNames}
          placeholder="__lastSkus"
          emptyText="暂无变量，可直接输入"
          onChange={next => patchConfig({ skusVariable: next })}
        />
      </FormItem>

      <DetailMergeFieldList
        title="额外商品父级字段"
        description="写入 detailResult.details，可用于补充店铺名、商品名、分类、详情页 URL 等字段。值支持 {{variables.xxx}} / {{last.currentTarget.href}} 模板。"
        rows={detailRows}
        editorContext={editorContext}
        onChange={rows => patchConfig({ details: detailMergeListFromRows(rows) })}
      />

      <DetailMergeFieldList
        title="商品顶层字段"
        description="写入 detailResult 顶层，适合放 itemId、detailUrl、sourceUrl 等需要和 details/skus 平级的字段。"
        rows={topLevelRows}
        editorContext={editorContext}
        onChange={rows => patchConfig({ topLevel: detailMergeListFromRows(rows) })}
      />
    </div>
  )
}

export function DetailMergeFieldList({
  title,
  description,
  rows,
  editorContext,
  onChange,
}: {
  title: string
  description: string
  rows: DetailMergeFieldRow[]
  editorContext: ConfigEditorContext
  onChange: (rows: DetailMergeFieldRow[]) => void
}) {
  function updateRow(rowId: string, patch: Partial<DetailMergeFieldRow>) {
    onChange(rows.map(row => row.id === rowId ? { ...row, ...patch } : row))
  }

  function deleteRow(rowId: string) {
    onChange(rows.filter(row => row.id !== rowId))
  }

  return (
    <div className="rounded-lg border border-[var(--color-border-muted)]">
      <div className="flex flex-wrap items-start justify-between gap-3 border-b border-[var(--color-border-muted)] px-3 py-2">
        <div>
          <div className="text-xs font-semibold text-[var(--color-text-secondary)]">{title}</div>
          <div className="mt-0.5 text-[11px] leading-5 text-[var(--color-text-muted)]">{description}</div>
        </div>
        <Button size="sm" variant="secondary" onClick={() => onChange([...rows, { id: makeShortID('detail-field'), name: '', value: '' }])}>
          <Plus className="h-3.5 w-3.5" />
          添加字段
        </Button>
      </div>
      {rows.length === 0 ? (
        <div className="px-3 py-5 text-xs text-[var(--color-text-muted)]">暂无额外字段，运行时会使用默认合并来源。</div>
      ) : (
        <div className="divide-y divide-[var(--color-border-muted)]">
          {rows.map((row, index) => (
            <div key={row.id} className="grid items-start gap-2 px-3 py-3 lg:grid-cols-[180px_minmax(0,1fr)_74px]">
              <FormItem label={`字段名 ${index + 1}`}>
                <Input value={row.name} placeholder="shopName / price / itemId" onChange={event => updateRow(row.id, { name: event.target.value })} />
              </FormItem>
              <FormItem label="字段值">
                <div className="space-y-2">
                  <Textarea rows={2} value={row.value} placeholder="{{variables.xxx}} 或固定文本 / JSON" onChange={event => updateRow(row.id, { value: event.target.value })} />
                  <TemplateTokenChips tokens={editorContext.templateTokens} onInsert={token => updateRow(row.id, { value: appendTemplateToken(row.value, token) })} />
                </div>
              </FormItem>
              <Button size="sm" variant="ghost" className="mt-6 h-9 self-start text-[var(--color-error)] hover:text-[var(--color-error)]" onClick={() => deleteRow(row.id)}>
                <Trash2 className="h-3.5 w-3.5" />
                删除
              </Button>
            </div>
          ))}
        </div>
      )}
    </div>
  )
}

export function DataMappingListField({
  value,
  editorContext,
  onChange,
}: {
  value: unknown
  editorContext: ConfigEditorContext
  onChange: (value: WorkflowNodeConfig[]) => void
}) {
  const rows = dataMappingRowsFromValue(value)
  const sourceOptions = uniqueTextValues([...editorContext.dataColumns, ...dataMappingPathPresets.map(path => dataMappingLastPathSegment(path))])

  function save(nextRows: DataMappingFieldRow[]) {
    onChange(dataMappingConfigFromRows(nextRows))
  }

  function updateRow(rowId: string, patch: Partial<DataMappingFieldRow>) {
    save(rows.map(row => row.id === rowId ? { ...row, ...patch } : row))
  }

  function deleteRow(rowId: string) {
    save(rows.filter(row => row.id !== rowId))
  }

  return (
    <div className="space-y-3">
      <div className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] px-3 py-2 text-xs leading-5 text-[var(--color-text-muted)]">
        来源字段用于平铺表格或 SKU 展开结果；路径用于详情父子结构。输出字段名为空时会沿用来源字段或路径末级字段名。
      </div>
      {rows.length === 0 ? (
        <div className="rounded-lg border border-dashed border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] px-3 py-4 text-center text-xs text-[var(--color-text-muted)]">
          暂无字段映射；不配置时会原样输出来源数据。
        </div>
      ) : (
        <div className="divide-y divide-[var(--color-border-muted)] rounded-lg border border-[var(--color-border-muted)]">
          <div className="hidden items-center gap-2 px-3 py-2 text-[11px] font-medium text-[var(--color-text-muted)] lg:grid lg:grid-cols-[minmax(0,1fr)_minmax(0,1.2fr)_minmax(0,1fr)_72px]">
            <div>来源字段</div>
            <div>嵌套路径</div>
            <div>输出字段名</div>
            <div>操作</div>
          </div>
          {rows.map((row, index) => (
            <div key={row.id} className="grid items-start gap-2 px-3 py-3 lg:grid-cols-[minmax(0,1fr)_minmax(0,1.2fr)_minmax(0,1fr)_72px]">
              <FormItem label={`来源字段 ${index + 1}`}>
                <ReferenceInputField
                  value={row.sourceName}
                  options={sourceOptions}
                  placeholder="shopName / price"
                  emptyText="暂无来源字段，可直接输入"
                  onChange={next => updateRow(row.id, { sourceName: next })}
                />
              </FormItem>
              <FormItem label="路径">
                <div className="space-y-2">
                  <Input value={row.sourcePath} placeholder="details.shopName / skus.0.price" onChange={event => updateRow(row.id, { sourcePath: event.target.value })} />
                  <div className="flex max-h-16 flex-wrap gap-1 overflow-auto">
                    {dataMappingPathPresets.slice(0, 12).map(path => (
                      <button
                        key={path}
                        type="button"
                        className={[
                          'rounded-md border px-2 py-1 font-mono text-[11px] transition-colors',
                          row.sourcePath === path
                            ? 'border-[var(--color-accent)] bg-[var(--color-accent-muted)] text-[var(--color-accent)]'
                            : 'border-[var(--color-border-muted)] text-[var(--color-text-secondary)] hover:bg-[var(--color-bg-muted)]',
                        ].join(' ')}
                        onClick={() => updateRow(row.id, { sourcePath: row.sourcePath === path ? '' : path })}
                      >
                        {path}
                      </button>
                    ))}
                  </div>
                </div>
              </FormItem>
              <FormItem label="输出字段名">
                <Input value={row.outputName} placeholder={row.sourceName || dataMappingLastPathSegment(row.sourcePath) || '输出字段'} onChange={event => updateRow(row.id, { outputName: event.target.value })} />
              </FormItem>
              <Button size="sm" variant="ghost" className="mt-6 h-9 self-start text-[var(--color-error)] hover:text-[var(--color-error)]" onClick={() => deleteRow(row.id)}>
                <Trash2 className="h-3.5 w-3.5" />
                删除
              </Button>
            </div>
          ))}
        </div>
      )}
      <div className="flex flex-wrap items-center gap-2">
        <Button size="sm" variant="secondary" onClick={() => save([...rows, { id: makeShortID('mapping'), sourceName: '', sourcePath: '', outputName: '' }])}>
          <Plus className="h-3.5 w-3.5" />
          添加映射
        </Button>
        <Badge variant="default">路径优先；路径为空时读取来源字段</Badge>
      </div>
    </div>
  )
}
