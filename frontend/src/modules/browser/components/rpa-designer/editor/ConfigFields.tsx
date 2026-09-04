import { useMemo } from 'react'
import { FolderOpen, HelpCircle, X } from 'lucide-react'
import { Button, FormItem, Input, Textarea, toast } from '../../../../../shared/components'
import { RpaSelect as Select } from '../ui/RpaSelect'
import { chooseRpaDesignerExportDirectory } from '../../../../../shared/backend/client'
import { configToBool, configToText, parseJsonConfigValue } from '../model/configValue'
import { errorToMessage } from '../model/errors'
import type { WorkflowDefinition, WorkflowNode, WorkflowNodeConfig } from '../model/types'
import { FileListField, KeyRecorderField, StringListField } from './BasicFields'
import { FormControlListField, MultiClickStepsField, ObjectListField } from './CollectionFields'
import { CodeConfigField, ConditionBuilderField } from './ConditionBuilder'
import { DataMappingListField, DetailMergeConfigField, InsertDataListField, SelectorActionConfigField } from './DataFields'
import { DynamicCaptureConfigField } from './DynamicCaptureField'
import { ReferenceInputField, TemplateTokenChips } from './EditorPrimitives'
import { ExportFieldMappingsField, ExportFieldOrderField, ExportPreviewField } from './ExportFields'
import { RandomGeneratorOutputsField } from './RandomGeneratorFields'
import { WorkflowParametersField } from './TriggerEditor'
import {
  clickModeHelp,
  clickModeOptions,
  configFieldSupportsRuntimeTemplate,
  configFieldUsesMilliseconds,
  configLabel,
  createConfigEditorContext,
  defaultConfigField,
  editorConfigForNode,
  emailOutlookAddressModeOptions,
  inferConfigFieldKind,
  parseNumberConfigValue,
  type ConfigNodeTemplateLookup,
  validateConfigField,
} from './configFieldsModel'
import { displayOptions, displayText } from './display'
import type { ExportPreviewRuntimeContext } from './exportModel'
import { appendTemplateToken, booleanOptions, millisecondsSummary, pressDurationSummary } from './fieldModel'
import type { ConfigEditorContext, ConfigFieldDefinition, ConfigFieldOption, ConfigFieldSection } from './types'

export function ConfigFields({
  node,
  definition,
  defaultConfig,
  layout,
  nodeTemplateFor,
  skipKeys = [],
  packageOptions = [],
  exportPreviewContext,
  runtimeProfileId,
  onAddSelectorHistory,
  onChange,
}: {
  node: WorkflowNode
  definition?: WorkflowDefinition
  defaultConfig: WorkflowNodeConfig
  layout?: ConfigFieldSection[]
  nodeTemplateFor: ConfigNodeTemplateLookup
  skipKeys?: string[]
  packageOptions?: ConfigFieldOption[]
  exportPreviewContext?: ExportPreviewRuntimeContext
  runtimeProfileId?: string
  onAddSelectorHistory?: ConfigEditorContext['onAddSelectorHistory']
  onChange: (key: string, value: unknown) => void
}) {
  const config = editorConfigForNode(node, definition, defaultConfig)
  const editorContext = useMemo(
    () => createConfigEditorContext(definition, node, runtimeProfileId, onAddSelectorHistory, nodeTemplateFor),
    [definition, node, runtimeProfileId, onAddSelectorHistory, nodeTemplateFor],
  )
  const allKeys = Object.keys(config).filter(key => !skipKeys.includes(key))
  if (allKeys.length === 0 && !layout) {
    return <div className="rounded-lg bg-[var(--color-bg-secondary)] px-3 py-3 text-xs text-[var(--color-text-muted)]">该节点暂无配置项。</div>
  }

  const handledKeys = new Set<string>()
  const visibleSections = (layout || []).map(section => ({
    ...section,
    fields: section.fields.filter(field => {
      handledKeys.add(field.key)
      return !skipKeys.includes(field.key) && (!field.visible || field.visible(config, node))
    }),
  })).filter(section => section.fields.length > 0)
  const advancedKeys = allKeys.filter(key => !handledKeys.has(key))
  const advancedFields = advancedKeys.map(key => defaultConfigField(key, config[key]))

  return (
    <div className="space-y-3 md:col-span-2">
      {visibleSections.length > 0 ? visibleSections.map(section => (
        <ConfigFieldSectionView
          key={section.title}
          section={section}
          config={config}
          editorContext={editorContext}
          packageOptions={packageOptions}
          exportPreviewContext={exportPreviewContext}
          onChange={onChange}
        />
      )) : null}

      {advancedFields.length > 0 ? (
        <ConfigFieldSectionView
          section={{
            title: visibleSections.length > 0 ? '高级字段' : '配置字段',
            description: visibleSections.length > 0 ? '暂未专用化的 Automa data 字段保留在这里，避免丢失兼容信息。' : undefined,
            fields: advancedFields,
          }}
          config={config}
          editorContext={editorContext}
          packageOptions={packageOptions}
          exportPreviewContext={exportPreviewContext}
          onChange={onChange}
        />
      ) : null}
    </div>
  )
}

export function ConfigFieldSectionView({
  section,
  config,
  editorContext,
  packageOptions = [],
  exportPreviewContext,
  onChange,
}: {
  section: ConfigFieldSection
  config: WorkflowNodeConfig
  editorContext: ConfigEditorContext
  packageOptions?: ConfigFieldOption[]
  exportPreviewContext?: ExportPreviewRuntimeContext
  onChange: (key: string, value: unknown) => void
}) {
  return (
    <section className="rounded-lg border border-[var(--color-border-muted)] p-3">
      <div className="mb-3">
        <div className="text-sm font-semibold text-[var(--color-text-primary)]">{displayText(section.title)}</div>
        {section.description ? <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">{displayText(section.description)}</div> : null}
      </div>
      <div className="grid items-end gap-3 md:grid-cols-2">
        {section.fields.map(field => (
          <ConfigFieldView
            key={field.key}
            field={field}
            value={config[field.key]}
            config={config}
            editorContext={editorContext}
            packageOptions={packageOptions}
            exportPreviewContext={exportPreviewContext}
            onChange={onChange}
          />
        ))}
      </div>
    </section>
  )
}

export function ConfigFieldView({
  field,
  value,
  config,
  editorContext,
  packageOptions = [],
  exportPreviewContext,
  onChange,
}: {
  field: ConfigFieldDefinition
  value: unknown
  config: WorkflowNodeConfig
  editorContext: ConfigEditorContext
  packageOptions?: ConfigFieldOption[]
  exportPreviewContext?: ExportPreviewRuntimeContext
  onChange: (key: string, value: unknown) => void
}) {
  const kind = field.kind || inferConfigFieldKind(field.key, value)
  const error = validateConfigField(field, value)
  const className = field.span === 'full' || ['parameters', 'json', 'object-list', 'random-generator-list', 'form-control-list', 'multi-click-list', 'string-list', 'code', 'condition-builder', 'selector-action', 'file-list', 'insert-data-list', 'folder-path', 'dynamic-capture', 'detail-merge', 'data-mapping-list', 'export-field-mappings', 'export-field-order', 'export-preview', 'email-address-mode'].includes(kind)
    ? 'md:col-span-2'
    : undefined

  return (
    <FormItem
      label={displayText(field.label || configLabel(field.key))}
      required={field.required}
      hint={field.hint ? displayText(field.hint) : undefined}
      error={error}
      className={className}
    >
      {renderConfigControl({ field: { ...field, kind }, value, config, editorContext, packageOptions, exportPreviewContext, onChange, hasError: Boolean(error) })}
    </FormItem>
  )
}

export function renderConfigControl({
  field,
  value,
  config,
  editorContext,
  packageOptions = [],
  exportPreviewContext,
  onChange,
  hasError,
}: {
  field: ConfigFieldDefinition
  value: unknown
  config: WorkflowNodeConfig
  editorContext: ConfigEditorContext
  packageOptions?: ConfigFieldOption[]
  exportPreviewContext?: ExportPreviewRuntimeContext
  onChange: (key: string, value: unknown) => void
  hasError: boolean
}) {
  const kind = field.kind || 'text'

  if (kind === 'parameters') {
    return <WorkflowParametersField value={value} onChange={next => onChange(field.key, next)} />
  }

  if (kind === 'boolean') {
    return <Select value={configToBool(value) ? 'true' : 'false'} onChange={event => onChange(field.key, event.target.value === 'true')} options={booleanOptions} disabled={field.disabled} error={hasError} />
  }

  if (kind === 'click-mode') {
    const options = field.options || clickModeOptions
    const valueText = configToText(value || options[0]?.value || 'single')
    return (
      <div className="flex items-center gap-2">
        <Select className="min-w-0 flex-1" value={valueText} onChange={event => onChange(field.key, event.target.value)} options={displayOptions(options)} disabled={field.disabled} error={hasError} title={clickModeHelp(valueText)} />
        <span className="group relative inline-flex h-8 w-8 shrink-0 items-center justify-center rounded-full text-[var(--color-text-muted)] hover:bg-[var(--color-bg-secondary)] hover:text-[var(--color-accent)]" title={clickModeHelp(valueText)}>
          <HelpCircle className="h-4 w-4" aria-hidden="true" />
          <span className="pointer-events-none absolute right-0 top-full z-50 mt-2 hidden w-80 rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] px-3 py-2 text-left text-xs leading-5 text-[var(--color-text-secondary)] shadow-lg group-hover:block">
            {clickModeHelp(valueText)}
          </span>
        </span>
      </div>
    )
  }

  if (kind === 'press-duration') {
    return (
      <div className="flex items-center gap-2">
        <Input className="min-w-0 flex-1" value={configToText(value)} type="number" min={field.min} max={field.max} placeholder={field.placeholder ? displayText(field.placeholder) : undefined} error={hasError} onChange={event => onChange(field.key, parseNumberConfigValue(event.target.value, field))} />
        <span className="shrink-0 whitespace-nowrap text-xs text-[var(--color-text-muted)]">{pressDurationSummary(value)}</span>
      </div>
    )
  }

  if (kind === 'select') {
    const options = field.options || []
    const valueText = configToText(value || options[0]?.value || '')
    return <Select value={valueText} onChange={event => onChange(field.key, event.target.value)} options={options.length > 0 ? displayOptions(options) : [{ value: valueText, label: displayText(valueText || '-') }]} disabled={field.disabled} error={hasError} />
  }

  if (kind === 'email-address-mode') {
    const options = field.options || emailOutlookAddressModeOptions
    const selected = configToText(value || options[0]?.value || 'account-email')
    return (
      <div className="grid items-stretch gap-2 sm:grid-cols-2">
        {options.map(option => (
          <button
            key={option.value}
            type="button"
            className={[
              'min-h-16 rounded-md border px-3 py-2 text-left transition-colors',
              selected === option.value
                ? 'border-[var(--color-accent)] bg-[var(--color-accent-muted)] text-[var(--color-accent)]'
                : 'border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] text-[var(--color-text-secondary)] hover:border-[var(--color-accent)]/50',
            ].join(' ')}
            onClick={() => onChange(field.key, option.value)}
          >
            <span className="block text-xs font-semibold">{displayText(option.label)}</span>
            <span className="mt-1 block text-[11px] leading-4 text-[var(--color-text-muted)]">
              {option.value === 'plus-alias' ? '按“每批别名数量”生成 +alias 收件地址；别名独立结算，邮件仍由原账号接收。' : '从未使用账号组选择一个原始邮箱地址。'}
            </span>
          </button>
        ))}
      </div>
    )
  }

  if (kind === 'package-select') {
    const valueText = configToText(value)
    const options = [
      { value: '', label: packageOptions.length > 0 ? '不引用包，使用 Blocks JSON' : '暂无可引用包' },
      ...packageOptions,
    ]
    if (valueText && !options.some(option => option.value === valueText)) options.push({ value: valueText, label: `未知包：${valueText}` })
    return <Select value={valueText} onChange={event => onChange(field.key, event.target.value)} options={options} error={hasError} />
  }

  if (kind === 'number') {
    return (
      <div className="space-y-1">
        <Input value={configToText(value)} type="number" min={field.min} max={field.max} placeholder={field.placeholder ? displayText(field.placeholder) : undefined} error={hasError} onChange={event => onChange(field.key, parseNumberConfigValue(event.target.value, field))} />
        {configFieldUsesMilliseconds(field) ? <div className="text-xs leading-4 text-[var(--color-text-muted)]">{millisecondsSummary(value)}</div> : null}
      </div>
    )
  }

  if (kind === 'folder-path') {
    const pathText = configToText(value)
    return (
      <div className="grid items-center gap-2 md:grid-cols-[minmax(0,1fr)_116px_72px]">
        <Input value={pathText} placeholder={field.placeholder ? displayText(field.placeholder) : undefined} error={hasError} onChange={event => onChange(field.key, event.target.value)} />
        <Button
          type="button"
          size="sm"
          variant="secondary"
          className="h-9"
          onClick={async () => {
            try {
              const result = await chooseRpaDesignerExportDirectory()
              if (!result.cancelled && result.path) onChange(field.key, result.path)
            } catch (error) {
              toast.error(errorToMessage(error, '选择导出文件夹失败'))
            }
          }}
        >
          <FolderOpen className="h-3.5 w-3.5" />
          选择文件夹
        </Button>
        <Button type="button" size="sm" variant="ghost" className="h-9" disabled={!pathText} onClick={() => onChange(field.key, '')}>
          <X className="h-3.5 w-3.5" />
          清空
        </Button>
      </div>
    )
  }

  if (kind === 'json') {
    return <Textarea value={configToText(value)} rows={field.rows || 4} placeholder={field.placeholder ? displayText(field.placeholder) : undefined} error={hasError} onChange={event => onChange(field.key, parseJsonConfigValue(event.target.value))} />
  }

  if (kind === 'code' || kind === 'expression') {
    return (
      <div className="space-y-2">
        <CodeConfigField value={value} language={field.language || (kind === 'expression' ? 'expression' : 'text')} rows={field.rows || (kind === 'expression' ? 4 : 8)} placeholder={field.placeholder} error={hasError} onChange={next => onChange(field.key, next)} />
        {kind === 'expression' ? <TemplateTokenChips tokens={editorContext.templateTokens} onInsert={token => onChange(field.key, appendTemplateToken(configToText(value), token))} /> : null}
      </div>
    )
  }

  if (kind === 'condition-builder') return <ConditionBuilderField value={value} scope={field.conditionScope || 'paths'} editorContext={editorContext} onChange={next => onChange(field.key, next)} />
  if (kind === 'variable-ref') return <ReferenceInputField value={value} options={editorContext.variableNames} placeholder={field.placeholder} emptyText="暂无变量，可直接输入变量名" onChange={next => onChange(field.key, next)} />
  if (kind === 'table-column') return <ReferenceInputField value={value} options={editorContext.dataColumns} placeholder={field.placeholder} emptyText="暂无数据列，可直接输入列名" onChange={next => onChange(field.key, next)} />
  if (kind === 'selector-action') return <SelectorActionConfigField value={value} onChange={next => onChange(field.key, next)} />
  if (kind === 'dynamic-capture') return <DynamicCaptureConfigField value={value} runtimeProfileId={editorContext.runtimeProfileId} onAddSelectorHistory={editorContext.onAddSelectorHistory} onChange={next => onChange(field.key, next)} />
  if (kind === 'detail-merge') return <DetailMergeConfigField value={value} editorContext={editorContext} onChange={next => onChange(field.key, next)} />

  if (kind === 'file-list') {
    return <FileListField value={value} placeholder={field.placeholder} addLabel={field.addLabel ? displayText(field.addLabel) : undefined} onChange={next => onChange(field.key, next)} />
  }
  if (kind === 'key-recorder') {
    return <KeyRecorderField value={value} multiline={field.span === 'full'} rows={field.rows || 4} placeholder={field.placeholder} onChange={next => onChange(field.key, next)} />
  }
  if (kind === 'insert-data-list') return <InsertDataListField value={value} editorContext={editorContext} onChange={next => onChange(field.key, next)} />
  if (kind === 'data-mapping-list') return <DataMappingListField value={value} editorContext={editorContext} onChange={next => onChange(field.key, next)} />
  if (kind === 'export-field-mappings') return <ExportFieldMappingsField value={value} onChange={next => onChange(field.key, next)} />
  if (kind === 'export-field-order') return <ExportFieldOrderField value={value} mappings={config.fieldMappings} placeholder={field.placeholder} addLabel={field.addLabel ? displayText(field.addLabel) : undefined} onChange={next => onChange(field.key, next)} />
  if (kind === 'export-preview') return <ExportPreviewField config={config} previewContext={exportPreviewContext} />

  if (kind === 'textarea') {
    return (
      <div className="space-y-2">
        <Textarea value={configToText(value)} rows={field.rows || 3} placeholder={field.placeholder ? displayText(field.placeholder) : undefined} error={hasError} onChange={event => onChange(field.key, event.target.value)} />
        {configFieldSupportsRuntimeTemplate(field) ? <TemplateTokenChips tokens={editorContext.templateTokens} onInsert={token => onChange(field.key, appendTemplateToken(configToText(value), token))} /> : null}
      </div>
    )
  }
  if (kind === 'string-list') return <StringListField value={value} placeholder={field.placeholder} addLabel={field.addLabel ? displayText(field.addLabel) : undefined} onChange={next => onChange(field.key, next)} />
  if (kind === 'object-list') return <ObjectListField value={value} fields={field.objectFields || [{ key: 'name', label: 'Name' }, { key: 'value', label: 'Value' }]} editorContext={editorContext} addLabel={field.addLabel ? displayText(field.addLabel) : undefined} onChange={next => onChange(field.key, next)} />
  if (kind === 'random-generator-list') return <RandomGeneratorOutputsField value={value} editorContext={editorContext} onChange={next => onChange(field.key, next)} />
  if (kind === 'form-control-list') return <FormControlListField value={value} editorContext={editorContext} onChange={next => onChange(field.key, next)} />
  if (kind === 'multi-click-list') return <MultiClickStepsField value={value} onChange={next => onChange(field.key, next)} />

  return (
    <div className="space-y-2">
      <Input value={configToText(value)} placeholder={field.placeholder ? displayText(field.placeholder) : undefined} error={hasError} onChange={event => onChange(field.key, event.target.value)} />
      {configFieldSupportsRuntimeTemplate(field) ? <TemplateTokenChips tokens={editorContext.templateTokens} onInsert={token => onChange(field.key, appendTemplateToken(configToText(value), token))} /> : null}
    </div>
  )
}
