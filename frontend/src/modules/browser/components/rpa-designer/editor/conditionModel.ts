import { configArray, configToBool, configToText, recordFromUnknown } from '../model/configValue'
import { makeShortID } from '../model/ids'
import type { WorkflowNodeConfig } from '../model/types'

export type ConditionBuilderScope = 'paths' | 'groups'

export type ConditionDraftRule = {
  id: string
  mode: string
  leftSource: string
  leftValue: string
  operator: string
  rightValue: string
  elementType: string
  findBy: string
  selector: string
  attrName: string
  dataPath: string
  code: string
  useTextContent: boolean
}

export type ConditionDraftGroup = {
  id: string
  rules: ConditionDraftRule[]
}

export type ConditionDraftPath = {
  id: string
  name: string
  groups: ConditionDraftGroup[]
}

export const conditionCompareOptions = [
  { value: 'eq', label: '等于' },
  { value: 'eqi', label: '等于（忽略大小写）' },
  { value: 'nq', label: '不等于' },
  { value: 'gt', label: '大于' },
  { value: 'gte', label: '大于等于' },
  { value: 'lt', label: '小于' },
  { value: 'lte', label: '小于等于' },
  { value: 'cnt', label: '包含' },
  { value: 'cni', label: '包含（忽略大小写）' },
  { value: 'nct', label: '不包含' },
  { value: 'nci', label: '不包含（忽略大小写）' },
  { value: 'stw', label: '开头是' },
  { value: 'enw', label: '结尾是' },
  { value: 'rgx', label: '匹配正则' },
  { value: 'itr', label: '为真' },
  { value: 'ifl', label: '为假' },
]

export function createConditionDraftRule(): ConditionDraftRule {
  return {
    id: makeShortID('cond'),
    mode: 'compare',
    leftSource: 'value',
    leftValue: '',
    operator: 'eq',
    rightValue: '',
    elementType: 'element#exists',
    findBy: 'cssSelector',
    selector: '',
    attrName: '',
    dataPath: '',
    code: 'return true',
    useTextContent: false,
  }
}

export function createConditionDraftGroup(): ConditionDraftGroup {
  return { id: makeShortID('group'), rules: [createConditionDraftRule()] }
}

export function createConditionDraftPath(name = '默认路径'): ConditionDraftPath {
  return { id: makeShortID('path'), name, groups: [createConditionDraftGroup()] }
}

export function conditionDraftPathsFromValue(value: unknown, scope: ConditionBuilderScope): ConditionDraftPath[] {
  if (scope === 'groups') {
    return [{ ...createConditionDraftPath('While 条件'), id: 'while', groups: conditionDraftGroupsFromValue(value) }]
  }
  const rawPaths = configArray<unknown>(value)
  if (rawPaths.length === 0) return [createConditionDraftPath('默认路径')]
  return rawPaths.map((raw, index) => {
    const record = recordFromUnknown(raw)
    const path = createConditionDraftPath(configToText(record.name || `路径 ${index + 1}`))
    path.id = configToText(record.id || path.id)
    path.groups = record.conditions !== undefined
      ? conditionDraftGroupsFromValue(record.conditions)
      : [conditionDraftGroupFromLegacyPath(record)]
    return path
  })
}

function conditionDraftGroupsFromValue(value: unknown): ConditionDraftGroup[] {
  const rawGroups = configArray<unknown>(value)
  if (rawGroups.length === 0) return [createConditionDraftGroup()]
  return rawGroups.map(raw => {
    const groupRecord = recordFromUnknown(raw)
    const andGroups = configArray<unknown>(groupRecord.conditions)
    const group: ConditionDraftGroup = {
      id: configToText(groupRecord.id || makeShortID('group')),
      rules: andGroups.map(andGroup => conditionDraftRuleFromItems(configArray<unknown>(recordFromUnknown(andGroup).items))).filter(Boolean) as ConditionDraftRule[],
    }
    if (group.rules.length === 0) group.rules = [createConditionDraftRule()]
    return group
  })
}

function conditionDraftGroupFromLegacyPath(path: WorkflowNodeConfig): ConditionDraftGroup {
  const rule = createConditionDraftRule()
  rule.leftSource = 'value'
  rule.leftValue = configToText(path.compareValue || '{{last.value}}')
  rule.operator = normalizeConditionOperator(configToText(path.type || 'eq'))
  rule.rightValue = configToText(path.value)
  return { id: makeShortID('group'), rules: [rule] }
}

function conditionDraftRuleFromItems(items: unknown[]): ConditionDraftRule | null {
  if (items.length === 0) return null
  const first = recordFromUnknown(items[0])
  if (items.length === 1) return conditionDraftRuleFromSingleItem(first)
  const compare = recordFromUnknown(items.find(item => recordFromUnknown(item).category === 'compare') || items[1])
  const right = recordFromUnknown(items[items.length - 1])
  const rule = createConditionDraftRule()
  rule.mode = 'compare'
  conditionApplyLeftItem(rule, first)
  rule.operator = normalizeConditionOperator(configToText(compare.type || 'eq'))
  rule.rightValue = configToText(recordFromUnknown(right.data).value)
  return rule
}

function conditionDraftRuleFromSingleItem(item: WorkflowNodeConfig): ConditionDraftRule {
  const rule = createConditionDraftRule()
  const itemType = configToText(item.type)
  const data = recordFromUnknown(item.data)
  if (itemType === 'data#exists') {
    rule.mode = 'data-exists'
    rule.dataPath = configToText(data.dataPath)
    return rule
  }
  if (itemType.startsWith('code')) {
    rule.mode = 'code'
    rule.code = configToText(data.code || 'return true')
    return rule
  }
  if (itemType.startsWith('element')) {
    rule.mode = 'element'
    rule.elementType = itemType || 'element#exists'
    rule.findBy = configToText(data.findBy || 'cssSelector')
    rule.selector = configToText(data.selector)
    rule.attrName = configToText(data.attrName)
    rule.useTextContent = configToBool(data.useTextContent)
  }
  return rule
}

function conditionApplyLeftItem(rule: ConditionDraftRule, item: WorkflowNodeConfig) {
  const itemType = configToText(item.type)
  const data = recordFromUnknown(item.data)
  if (itemType === 'element#text') {
    rule.leftSource = 'element-text'
    rule.selector = configToText(data.selector)
    rule.findBy = configToText(data.findBy || 'cssSelector')
    rule.useTextContent = configToBool(data.useTextContent)
    return
  }
  if (itemType === 'element#attribute') {
    rule.leftSource = 'element-attribute'
    rule.selector = configToText(data.selector)
    rule.findBy = configToText(data.findBy || 'cssSelector')
    rule.attrName = configToText(data.attrName)
    return
  }
  if (itemType === 'element#count') {
    rule.leftSource = 'element-count'
    rule.selector = configToText(data.selector)
    rule.findBy = configToText(data.findBy || 'cssSelector')
    return
  }
  const leftValue = configToText(data.value)
  const variableMatch = leftValue.match(/^\{\{\s*variables\.([a-zA-Z0-9_.:@-]+)\s*\}\}$/)
  if (variableMatch) {
    rule.leftSource = 'variable'
    rule.leftValue = variableMatch[1]
    return
  }
  const lastMatch = leftValue.match(/^\{\{\s*last\.([a-zA-Z0-9_.:@-]+)\s*\}\}$/)
  if (lastMatch) {
    rule.leftSource = 'last'
    rule.leftValue = lastMatch[1]
    return
  }
  rule.leftSource = 'value'
  rule.leftValue = leftValue
}

export function conditionPathsFromDraft(paths: ConditionDraftPath[]): WorkflowNodeConfig[] {
  return paths.map(path => ({
    id: path.id || makeShortID('path'),
    name: path.name || '默认路径',
    conditions: conditionGroupsFromDraft(path.groups),
  }))
}

export function conditionGroupsFromDraft(groups: ConditionDraftGroup[]): WorkflowNodeConfig[] {
  return groups.map(group => ({
    id: group.id || makeShortID('group'),
    conditions: group.rules.map(rule => ({
      id: rule.id || makeShortID('cond'),
      items: conditionRuleToItems(rule),
    })),
  }))
}

function conditionRuleToItems(rule: ConditionDraftRule): WorkflowNodeConfig[] {
  if (rule.mode === 'data-exists') return [{ category: 'value', type: 'data#exists', data: { dataPath: rule.dataPath } }]
  if (rule.mode === 'code') return [{ category: 'value', type: 'code', data: { code: rule.code || 'return true' } }]
  if (rule.mode === 'element') {
    return [{
      category: 'element',
      type: rule.elementType || 'element#exists',
      data: {
        findBy: rule.findBy || 'cssSelector',
        selector: rule.selector,
        attrName: rule.attrName,
        useTextContent: rule.useTextContent,
      },
    }]
  }
  const items: WorkflowNodeConfig[] = [conditionLeftItemFromRule(rule), { category: 'compare', type: rule.operator || 'eq' }]
  if (!['itr', 'ifl'].includes(rule.operator)) {
    items.push({ category: 'value', type: 'value', data: { value: rule.rightValue } })
  }
  return items
}

function conditionLeftItemFromRule(rule: ConditionDraftRule): WorkflowNodeConfig {
  if (rule.leftSource === 'variable') {
    return { category: 'value', type: 'value', data: { value: rule.leftValue ? `{{variables.${rule.leftValue}}}` : '' } }
  }
  if (rule.leftSource === 'last') {
    const value = rule.leftValue.startsWith('{{') ? rule.leftValue : `{{last.${rule.leftValue || 'value'}}}`
    return { category: 'value', type: 'value', data: { value } }
  }
  if (rule.leftSource === 'element-text') {
    return { category: 'element', type: 'element#text', data: { findBy: rule.findBy || 'cssSelector', selector: rule.selector, useTextContent: rule.useTextContent } }
  }
  if (rule.leftSource === 'element-attribute') {
    return { category: 'element', type: 'element#attribute', data: { findBy: rule.findBy || 'cssSelector', selector: rule.selector, attrName: rule.attrName } }
  }
  if (rule.leftSource === 'element-count') {
    return { category: 'element', type: 'element#count', data: { findBy: rule.findBy || 'cssSelector', selector: rule.selector } }
  }
  return { category: 'value', type: 'value', data: { value: rule.leftValue } }
}

function normalizeConditionOperator(value: string): string {
  if (value === '==') return 'eq'
  if (value === '!=') return 'nq'
  if (value === '>') return 'gt'
  if (value === '>=') return 'gte'
  if (value === '<') return 'lt'
  if (value === '<=') return 'lte'
  if (value === '()') return 'cnt'
  return conditionCompareOptions.some(option => option.value === value) ? value : 'eq'
}

export function validateConditionDraftPaths(paths: ConditionDraftPath[], scope: ConditionBuilderScope): string {
  if (scope === 'paths' && paths.length === 0) return '至少需要一个条件路径'
  if (paths.some(path => path.groups.length === 0 || path.groups.some(group => group.rules.length === 0))) return '条件分组不能为空'
  return ''
}
