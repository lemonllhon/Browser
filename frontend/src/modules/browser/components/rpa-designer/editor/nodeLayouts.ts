import { rpaNodeCatalog } from '../../../rpa/nodeCatalog'
import { cloneConfig } from '../model/configValue'
import type {
  ConfigFieldDefinition,
  ConfigFieldKind,
  ConfigFieldSection,
  ConfigFieldVisiblePredicate,
  ConfigFieldVisibleSchema,
} from './types'
import {
  configFieldVisibleBool,
  configFieldVisibleEmpty,
  configFieldVisibleEmptyOrEquals,
  configFieldVisibleEquals,
  configFieldVisibleHasObject,
  configFieldVisibleIn,
  configFieldVisibleNever,
  configFieldVisibleNotBool,
  configFieldVisibleNotEquals,
  configFieldVisibleNotIn,
  configFieldsAll,
  configFieldsAny,
} from './visibility'

const fieldViewOverrides: Record<string, Record<string, Partial<ConfigFieldDefinition>>> = {
  'reset-browser-data': {
    resetMode: { disabled: true },
  },
}

type CatalogFieldProjection = {
  key: string
  label: string
  kind: string
  placeholder: string
  required: boolean
  hint: string
  rows: number
  min?: number | null
  max?: number | null
  span: string
  options: unknown[]
  objectFields: unknown[]
  addLabel: string
  language: string
  conditionScope: string
  visibleCondition: unknown
  uiHidden?: boolean
}

export const blockEditLayouts: Record<string, ConfigFieldSection[]> = Object.fromEntries(
  rpaNodeCatalog.nodes.map(node => [node.type, node.sections.map(section => ({
    title: section.title,
    description: section.description || undefined,
    fields: section.fields.filter(field => !(field as unknown as CatalogFieldProjection).uiHidden).map(field => catalogFieldToDefinition(node.type, field as unknown as CatalogFieldProjection)),
  })).filter(section => section.fields.length > 0)]),
)

function catalogFieldToDefinition(nodeType: string, field: CatalogFieldProjection): ConfigFieldDefinition {
  const span = field.span === 'full' || field.span === 'half' ? field.span : undefined
  const conditionScope = field.conditionScope === 'paths' || field.conditionScope === 'groups' ? field.conditionScope : undefined
  return {
    key: field.key,
    label: field.label || undefined,
    kind: field.kind as ConfigFieldKind,
    placeholder: field.placeholder || undefined,
    required: field.required || undefined,
    hint: field.hint || undefined,
    rows: field.rows || undefined,
    min: typeof field.min === 'number' ? field.min : undefined,
    max: typeof field.max === 'number' ? field.max : undefined,
    span,
    options: cloneConfig(field.options) as ConfigFieldDefinition['options'],
    objectFields: cloneConfig(field.objectFields) as ConfigFieldDefinition['objectFields'],
    addLabel: field.addLabel || undefined,
    language: field.language || undefined,
    conditionScope,
    visible: visiblePredicateFromSchema(field.visibleCondition as ConfigFieldVisibleSchema | null),
    ...fieldViewOverrides[nodeType]?.[field.key],
  }
}

function visiblePredicateFromSchema(schema: ConfigFieldVisibleSchema | null): ConfigFieldVisiblePredicate | undefined {
  if (!schema) return undefined
  switch (schema.op) {
    case 'equals': return configFieldVisibleEquals(schema.key, schema.value)
    case 'notEquals': return configFieldVisibleNotEquals(schema.key, schema.value)
    case 'emptyOrEquals': return configFieldVisibleEmptyOrEquals(schema.key, schema.value)
    case 'in': return configFieldVisibleIn(schema.key, schema.values)
    case 'notIn': return configFieldVisibleNotIn(schema.key, schema.values)
    case 'bool': return configFieldVisibleBool(schema.key)
    case 'notBool': return configFieldVisibleNotBool(schema.key)
    case 'empty': return configFieldVisibleEmpty(schema.key)
    case 'hasObject': return configFieldVisibleHasObject(schema.key)
    case 'all': return configFieldsAll(...schema.conditions.map(condition => visiblePredicateFromSchema(condition) || configFieldVisibleNever('无效可见条件')))
    case 'any': return configFieldsAny(...schema.conditions.map(condition => visiblePredicateFromSchema(condition) || configFieldVisibleNever('无效可见条件')))
    case 'custom': return configFieldVisibleNever(schema.description)
  }
}
