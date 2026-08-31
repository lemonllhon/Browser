import type { ProtoRpaElementSelectorResult } from '../../../../../shared/ipc/rpaDesigner'
import type { WorkflowNode, WorkflowNodeConfig } from '../model/types'

export type ConfigFieldKind = 'text' | 'textarea' | 'number' | 'boolean' | 'select' | 'json' | 'parameters' | 'string-list' | 'object-list' | 'random-generator-list' | 'form-control-list' | 'multi-click-list' | 'package-select' | 'code' | 'condition-builder' | 'variable-ref' | 'selector-action' | 'file-list' | 'key-recorder' | 'table-column' | 'insert-data-list' | 'expression' | 'folder-path' | 'dynamic-capture' | 'detail-merge' | 'data-mapping-list' | 'export-field-mappings' | 'export-field-order' | 'export-preview' | 'email-address-mode' | 'click-mode' | 'press-duration'

export type ConfigFieldOption = {
  value: string
  label: string
  disabled?: boolean
}

export type ConfigFieldVisibleSchema =
  | { op: 'equals' | 'notEquals' | 'emptyOrEquals'; key: string; value: string | number | boolean }
  | { op: 'in' | 'notIn'; key: string; values: string[] }
  | { op: 'bool' | 'notBool' | 'empty' | 'hasObject'; key: string }
  | { op: 'all' | 'any'; conditions: ConfigFieldVisibleSchema[] }
  | { op: 'custom'; description: string }

export type ConfigFieldVisiblePredicate = ((config: WorkflowNodeConfig, node: WorkflowNode) => boolean) & {
  _schema?: ConfigFieldVisibleSchema
}

export type ConfigEditorContext = {
  variableNames: string[]
  dataColumns: string[]
  nodeOptions: ConfigFieldOption[]
  templateTokens: ConfigFieldOption[]
  runtimeProfileId?: string
  onAddSelectorHistory?: (items: ProtoRpaElementSelectorResult[]) => void
}

export type ConfigObjectFieldDefinition = {
  key: string
  label: string
  kind?: 'text' | 'number' | 'boolean' | 'select' | 'textarea' | 'variable-ref' | 'table-column'
  placeholder?: string
  options?: ConfigFieldOption[]
}

export type ConfigFieldDefinition = {
  key: string
  label?: string
  kind?: ConfigFieldKind
  disabled?: boolean
  placeholder?: string
  required?: boolean
  hint?: string
  rows?: number
  min?: number
  max?: number
  span?: 'full' | 'half'
  options?: ConfigFieldOption[]
  visible?: ConfigFieldVisiblePredicate
  objectFields?: ConfigObjectFieldDefinition[]
  addLabel?: string
  language?: string
  conditionScope?: 'paths' | 'groups'
}

export type ConfigFieldSection = {
  title: string
  description?: string
  fields: ConfigFieldDefinition[]
}
