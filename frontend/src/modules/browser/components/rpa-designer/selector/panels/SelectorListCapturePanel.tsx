import { useEffect, useState } from 'react'
import { MousePointer2, Pencil, Plus, RefreshCw, Save, Trash2 } from 'lucide-react'
import { Badge, Button, FormItem, Input } from '../../../../../../shared/components'
import { RpaSelect as Select } from '../../ui/RpaSelect'
import { numberFromUnknown, stringFromUnknown } from '../../model/configValue'
import type { WorkflowNode } from '../../model/types'
import {
  defaultSelectorElementValues,
  normalizeSelectorElementValues,
  selectorElementAttributeName,
  selectorElementValueOptions,
  selectorFieldSourceForUI,
} from '../attributeModel'
import {
  getTextNodeListSelector,
  selectorListCaptureApplyConfigs,
  selectorListCaptureFieldSummary,
  selectorListFieldName,
} from '../listCaptureModel'
import type {
  SelectorListCaptureDraft,
  SelectorListCaptureFieldDraft,
  SelectorListCaptureFieldSource,
  SelectorListCaptureSavedGroup,
  SelectorValueKind,
} from '../types'
import { SelectorAttributeValuePicker } from './SelectorPrimitives'

function SelectorListCapturePanel({
  draft,
  savedGroups,
  selectedNode,
  onDraftChange,
  onUsePickedAsList,
  onAddPickedField,
  onUpdateField,
  onDeleteField,
  onApplyToNode,
  onSaveListId,
  onSelectField,
  onConfirmDetectedField,
  onConfigureNextList,
  onSaveCurrentList,
}: {
  draft: SelectorListCaptureDraft
  savedGroups: SelectorListCaptureSavedGroup[]
  selectedNode: WorkflowNode | null
  onDraftChange: (patch: Partial<SelectorListCaptureDraft>) => void
  onUsePickedAsList: (kind?: SelectorValueKind) => void
  onAddPickedField: (kind?: SelectorValueKind) => void
  onUpdateField: (fieldId: string, patch: Partial<SelectorListCaptureFieldDraft>) => void
  onDeleteField: (fieldId: string) => void
  onApplyToNode: () => void
  onSaveListId: () => void
  onSelectField: () => void
  onConfirmDetectedField: (name: string, source: SelectorListCaptureFieldSource, elementValues: string[]) => void
  onConfigureNextList: () => void
  onSaveCurrentList: () => void
}) {
  const [pendingName, setPendingName] = useState('')
  const [pendingSource, setPendingSource] = useState<SelectorListCaptureFieldSource>('text')
  const [pendingElementValues, setPendingElementValues] = useState<string[]>([])
  const outputOptions = [
    { value: 'table', label: '写入表格' },
    { value: 'variable', label: '写入变量' },
    { value: 'both', label: '表格 + 变量' },
  ]
  const kindOptions = [
    { value: 'cssSelector', label: 'CSS Selector' },
    { value: 'xpath', label: 'XPath' },
  ]
  const sourceOptions = [
    { value: 'text', label: '文本' },
    { value: 'attribute', label: '属性' },
  ]
  const selectedNodeListSelector = getTextNodeListSelector(selectedNode)
  const applyCaptureCount = selectorListCaptureApplyConfigs(
    savedGroups,
    draft,
    selectedNodeListSelector?.selector || '',
    selectedNodeListSelector?.kind || draft.itemFindBy,
  ).length
  const applyReady = selectedNode?.type === 'get-text' && applyCaptureCount > 0
  const pendingElementValueOptions = selectorElementValueOptions(draft.pendingField?.attributes || {}, pendingElementValues, draft.pendingField)
  const showJsonKeyColumn = draft.outputMode === 'variable' || draft.outputMode === 'both'
  const showTableColumn = draft.outputMode === 'table' || draft.outputMode === 'both'
  const mappingGridClass = showJsonKeyColumn && showTableColumn
    ? 'lg:grid-cols-[150px_150px_110px_minmax(0,1fr)_96px]'
    : 'lg:grid-cols-[220px_110px_minmax(0,1fr)_96px]'
  const mappingTitle = draft.outputMode === 'table'
    ? '字段映射：表格列名 -> 采集值'
    : draft.outputMode === 'variable'
      ? '字段映射：JSON key -> 采集值'
      : '字段映射：表格列名 / JSON key -> 采集值'
  const mappingDescription = draft.outputMode === 'table'
    ? '例如 title -> 拳拳赤子心，运行后会写入存储表格的 title 列。'
    : draft.outputMode === 'variable'
      ? `例如 key -> 拳拳赤子心，运行后变量 ${draft.variableName || draft.listId || 'items'} 中会生成 key 字段。`
      : '表格列名控制存储表格，JSON key 控制变量对象；两个都可以单独命名。'
  const fieldPickButtonLabel = draft.phase === 'field-review' ? '重新选择列表字段' : '选择列表字段'

  useEffect(() => {
    if (!draft.pendingField) return
    setPendingName(selectorListFieldName(draft.pendingField, draft.fields.length))
    setPendingSource('text')
    setPendingElementValues(defaultSelectorElementValues(draft.pendingField))
  }, [draft.pendingField?.cssSelector])

  function handleSelectFieldClick() {
    if (draft.phase === 'field-review') onDraftChange({ phase: 'fields', pendingField: null })
    onSelectField()
  }

  return (
    <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] p-4">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <div className="text-sm font-semibold text-[var(--color-text-primary)]">列表采集到存储</div>
          <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">一个获取内容节点可以回填一组或多组列表。先选列表项，再选字段；配置下一组会保存当前组并继续拾取。</div>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          {draft.itemSelector || draft.fields.length > 0 ? (
            <Button size="sm" variant="ghost" onClick={() => onSaveCurrentList()}>
              <Save className="h-3.5 w-3.5" />
              保存当前组
            </Button>
          ) : null}
          {draft.itemSelector || draft.fields.length > 0 || savedGroups.length > 0 ? (
            <Button size="sm" variant="secondary" onClick={onConfigureNextList}>
              <RefreshCw className="h-3.5 w-3.5" />
              配置下一个列表
            </Button>
          ) : null}
          <Badge variant={selectedNode?.type === 'get-text' ? 'success' : 'warning'}>{selectedNode?.type === 'get-text' ? '可回填' : '请选择获取内容节点'}</Badge>
        </div>
      </div>

      {draft.phase === 'naming' ? (
        <div className="mt-4 rounded-lg border border-[var(--color-warning)]/40 bg-[var(--color-warning)]/10 p-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div>
              <div className="text-sm font-medium text-[var(--color-text-primary)]">已自动识别列表范围</div>
              <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">共识别 {draft.itemCount} 条重复列表项，请填写 Element list ID。</div>
            </div>
            <Badge variant="warning">等待命名</Badge>
          </div>
          <div className="mt-3 grid gap-2 sm:grid-cols-[minmax(0,1fr)_100px]">
            <Input value={draft.listId} onChange={event => onDraftChange({ listId: event.target.value })} placeholder="例如 items" />
            <Button size="sm" onClick={onSaveListId} disabled={!draft.listId.trim()}>
              <Save className="h-3.5 w-3.5" />
              保存
            </Button>
          </div>
        </div>
      ) : null}

      {draft.phase === 'fields' || draft.phase === 'field-review' ? (
        <div className="mt-4 rounded-lg border border-[var(--color-accent)]/30 bg-[var(--color-accent)]/5 p-3">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div>
              <div className="text-sm font-medium text-[var(--color-text-primary)]">列表：{draft.listId || 'items'}</div>
              <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">蓝色虚线表示列表行；黄色表示当前候选；保存后的字段会以红色实线显示。</div>
            </div>
            <Button
              size="sm"
              variant="secondary"
              onClick={handleSelectFieldClick}
              title={!draft.itemSelector.trim() && selectedNodeListSelector?.selector ? '使用当前获取内容节点 selector 进入字段识别' : '字段选错时可重新进入页面选择'}
            >
              <MousePointer2 className="h-3.5 w-3.5" />
              {fieldPickButtonLabel}
            </Button>
          </div>
        </div>
      ) : null}

      {draft.phase === 'field-review' && draft.pendingField ? (
        <div className="mt-3 rounded-lg border border-[var(--color-error)]/30 bg-[var(--color-error)]/5 p-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div>
              <div className="text-sm font-medium text-[var(--color-text-primary)]">确认字段</div>
              <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">识别到 {numberFromUnknown(draft.pendingField.listData?.fieldCount, 0)} 个同列元素</div>
            </div>
            <Badge variant="error">字段候选</Badge>
          </div>
          <div className="mt-3 grid gap-2 lg:grid-cols-[150px_130px_minmax(0,1fr)_100px]">
            <Input value={pendingName} onChange={event => setPendingName(event.target.value)} placeholder="字段名" />
            <Select value={pendingSource} onChange={event => setPendingSource(event.target.value as SelectorListCaptureFieldSource)} options={sourceOptions} />
            {pendingSource === 'attribute' ? (
              <SelectorAttributeValuePicker
                options={pendingElementValueOptions}
                values={pendingElementValues}
                onChange={setPendingElementValues}
              />
            ) : (
              <Input value={stringFromUnknown(draft.pendingField.listData?.relativeSelector)} readOnly />
            )}
            <Button size="sm" onClick={() => onConfirmDetectedField(pendingName, pendingSource, pendingElementValues)}>
              <Save className="h-3.5 w-3.5" />
              保存字段
            </Button>
          </div>
        </div>
      ) : null}

      <div className="mt-4 grid gap-3 lg:grid-cols-4">
        <FormItem label="列表名称">
          <Input value={draft.listId} onChange={event => onDraftChange({ listId: event.target.value, variableName: draft.variableName || event.target.value })} placeholder="items" />
        </FormItem>
        <FormItem label="输出方式">
          <Select value={draft.outputMode} onChange={event => onDraftChange({ outputMode: event.target.value as SelectorListCaptureDraft['outputMode'] })} options={outputOptions} />
        </FormItem>
        <FormItem label="变量名">
          <Input value={draft.variableName} onChange={event => onDraftChange({ variableName: event.target.value })} placeholder="items" disabled={draft.outputMode === 'table'} />
        </FormItem>
        <FormItem label="列表定位方式">
          <Select value={draft.itemFindBy} onChange={event => onDraftChange({ itemFindBy: event.target.value as SelectorValueKind })} options={kindOptions} />
        </FormItem>
      </div>

      <div className="mt-3 grid gap-2 lg:grid-cols-[minmax(0,1fr)_auto_auto]">
        <Input value={draft.itemSelector} onChange={event => onDraftChange({ itemSelector: event.target.value })} placeholder="列表项选择器，例如 .result-row" />
        <Button size="sm" variant="secondary" onClick={() => onUsePickedAsList('cssSelector')} title="优先使用列表拾取结果；没有拾取结果时使用当前获取内容节点 selector">
          <MousePointer2 className="h-3.5 w-3.5" />
          当前拾取作为列表
        </Button>
        <Button size="sm" variant="ghost" onClick={() => onUsePickedAsList('xpath')} title="使用 XPath 作为运行时列表项选择器">
          XPath
        </Button>
      </div>

      <div className="mt-4 rounded-lg border border-[var(--color-border-muted)]">
        <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[var(--color-border-muted)] px-3 py-2">
          <div>
            <div className="text-xs font-medium text-[var(--color-text-secondary)]">{mappingTitle}</div>
            <div className="mt-0.5 text-[11px] text-[var(--color-text-muted)]">{mappingDescription}</div>
          </div>
          <div className="flex items-center gap-2">
            <Button size="sm" variant="secondary" onClick={() => onAddPickedField('cssSelector')}>
              <Plus className="h-3.5 w-3.5" />
              添加当前字段
            </Button>
            <Button size="sm" variant="ghost" onClick={() => onAddPickedField('xpath')}>XPath 字段</Button>
          </div>
        </div>
        {draft.fields.length === 0 ? (
          <div className="px-3 py-5 text-xs text-[var(--color-text-muted)]">暂无字段。请在页面中拾取名称、销量等字段后点击“添加当前字段”。</div>
        ) : (
          <div className="divide-y divide-[var(--color-border-muted)]">
            <div className={`hidden gap-2 px-3 py-2 text-[11px] font-medium text-[var(--color-text-muted)] lg:grid ${mappingGridClass}`}>
              {showJsonKeyColumn ? <div>JSON key / 变量字段名</div> : null}
              {showTableColumn ? <div>表格列名</div> : null}
              <div>采集内容</div>
              <div>字段相对选择器 / 属性内容</div>
              <div>操作</div>
            </div>
            {draft.fields.map((field, index) => (
              <div key={field.id} className={`grid gap-2 px-3 py-3 ${mappingGridClass}`}>
                {showJsonKeyColumn ? (
                  <div className="space-y-1">
                    <div className="text-[11px] text-[var(--color-text-muted)]">第 {index + 1} 列 · JSON key</div>
                    <Input
                      value={field.name}
                      onChange={event => {
                        const nextName = event.target.value
                        onUpdateField(field.id, {
                          name: nextName,
                          dataColumn: field.dataColumn === field.name ? nextName : field.dataColumn,
                        })
                      }}
                      placeholder="例如 key/title"
                      title="写入变量或导出 JSON 时使用这个字段名"
                    />
                  </div>
                ) : null}
                {showTableColumn ? (
                  <div className="space-y-1">
                    <div className="text-[11px] text-[var(--color-text-muted)]">第 {index + 1} 列 · 表格列名</div>
                    <Input
                      value={field.dataColumn}
                      onChange={event => onUpdateField(field.id, { dataColumn: event.target.value })}
                      placeholder="例如 title/name"
                      title="写入存储表格时使用这个列名"
                    />
                  </div>
                ) : null}
                <div className="space-y-1">
                  <div className="text-[11px] text-[var(--color-text-muted)]">采集内容</div>
                  <Select
                    value={selectorFieldSourceForUI(field.source)}
                    onChange={event => {
                      const source = event.target.value as SelectorListCaptureFieldSource
                      const nextElementValues = source === 'attribute'
                        ? normalizeSelectorElementValues(field.elementValues, field.attributePreview, field.attributeName || field.elementValue)
                        : []
                      const nextElementValue = nextElementValues[0] || ''
                      onUpdateField(field.id, {
                        source,
                        elementValue: nextElementValue,
                        elementValues: nextElementValues,
                        attributeName: selectorElementAttributeName(nextElementValue),
                        elementMultiple: source === 'attribute' ? nextElementValues.length > 1 : false,
                      })
                    }}
                    options={sourceOptions}
                  />
                </div>
                <div className="space-y-1">
                  <div className="text-[11px] text-[var(--color-text-muted)]">字段相对选择器</div>
                  <Input value={field.relativeSelector || field.selector} onChange={event => onUpdateField(field.id, { relativeSelector: event.target.value })} placeholder="字段相对 selector" />
                  {selectorFieldSourceForUI(field.source) === 'attribute' ? (
                    <div className="space-y-1.5">
                      <SelectorAttributeValuePicker
                        options={selectorElementValueOptions(field.attributePreview || {}, normalizeSelectorElementValues(field.elementValues, field.attributePreview || {}, field.attributeName || field.elementValue))}
                        values={normalizeSelectorElementValues(field.elementValues, field.attributePreview || {}, field.attributeName || field.elementValue)}
                        onChange={elementValues => {
                          const normalizedValues = normalizeSelectorElementValues(elementValues, field.attributePreview || {}, field.attributeName || field.elementValue)
                          const elementValue = normalizedValues[0] || ''
                          onUpdateField(field.id, {
                            source: 'attribute',
                            elementValue,
                            elementValues: normalizedValues,
                            attributeName: selectorElementAttributeName(elementValue),
                            elementMultiple: normalizedValues.length > 1,
                          })
                        }}
                      />
                    </div>
                  ) : null}
                </div>
                <Button size="sm" variant="ghost" className="self-end text-[var(--color-error)] hover:text-[var(--color-error)]" onClick={() => onDeleteField(field.id)} title={`删除第 ${index + 1} 列`}>
                  <Trash2 className="h-3.5 w-3.5" />
                  删除
                </Button>
              </div>
            ))}
          </div>
        )}
      </div>

      <div className="mt-4 flex flex-wrap items-center justify-between gap-3">
        <div className="text-xs text-[var(--color-text-muted)]">回填后会在获取内容节点中启用批量列表采集，运行时按每组列表追加到存储表格或变量。</div>
        <Button
          size="sm"
          variant={applyReady ? 'primary' : 'secondary'}
          onClick={onApplyToNode}
          title={applyReady ? '回填到当前获取内容节点' : '点击查看还需要完成哪一步'}
        >
          <Save className="h-3.5 w-3.5" />
          {applyCaptureCount > 1 ? `回填 ${applyCaptureCount} 组列表到节点` : '回填列表采集到节点'}
        </Button>
      </div>
    </div>
  )
}

function SelectorSavedListGroupsPanel({
  groups,
  onLoad,
  onRename,
  onDelete,
}: {
  groups: SelectorListCaptureSavedGroup[]
  onLoad: (groupId: string) => void
  onRename: (groupId: string, name: string) => void
  onDelete: (groupId: string) => void
}) {
  return (
    <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)]">
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[var(--color-border-muted)] px-3 py-2">
        <div>
          <div className="text-xs font-medium text-[var(--color-text-secondary)]">列表拾取管理</div>
          <div className="mt-0.5 text-[11px] text-[var(--color-text-muted)]">管理每一组列表配置，可载入继续编辑，或删除不需要的列表组。</div>
        </div>
        <Badge variant={groups.length > 0 ? 'info' : 'default'}>{groups.length} 组</Badge>
      </div>
      {groups.length === 0 ? (
        <div className="px-3 py-5 text-xs text-[var(--color-text-muted)]">暂无列表组。完成一组列表字段后点击“保存当前组”或“配置下一个列表”。</div>
      ) : (
        <div className="space-y-2 p-3">
          {groups.map((group, index) => (
            <div key={group.id} className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3">
              <div className="space-y-2">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="text-[11px] font-medium text-[var(--color-text-muted)]">第 {index + 1} 组功能名称</div>
                  <div className="flex flex-wrap items-center justify-end gap-1.5">
                    <Badge variant="default">{group.capture.listId || 'items'}</Badge>
                    <Badge variant="info">{group.capture.fields.length} 列</Badge>
                  </div>
                </div>
                <Input value={group.name} onChange={event => onRename(group.id, event.target.value)} placeholder="列表名称" />
              </div>
              <div className="mt-2 min-w-0 space-y-1 rounded bg-[var(--color-bg-surface)] px-2 py-1.5 text-[11px] text-[var(--color-text-muted)]">
                {group.nodeLabel ? <div className="truncate" title={group.nodeLabel}>节点：{group.nodeLabel}</div> : null}
                <div className="truncate" title={group.capture.itemSelector}>列表项：{group.capture.itemSelector || '-'}</div>
                <div className="truncate" title={selectorListCaptureFieldSummary(group.capture)}>字段：{selectorListCaptureFieldSummary(group.capture) || '-'}</div>
              </div>
              <div className="mt-3 flex flex-wrap items-center justify-end gap-2 border-t border-[var(--color-border-muted)] pt-2">
                <Button size="sm" variant="secondary" onClick={() => onLoad(group.id)}>
                  <Pencil className="h-3.5 w-3.5" />
                  载入编辑
                </Button>
                <Button size="sm" variant="ghost" className="text-[var(--color-error)] hover:text-[var(--color-error)]" onClick={() => onDelete(group.id)}>
                  <Trash2 className="h-3.5 w-3.5" />
                  删除
                </Button>
              </div>
            </div>
          ))}
        </div>
      )}
    </div>
  )
}

export { SelectorListCapturePanel, SelectorSavedListGroupsPanel }
