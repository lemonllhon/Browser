import type { ProtoRpaElementSelectorResult } from '../../../../../shared/backend/client'
import type { ConfigFieldOption } from '../editor/types'
import {
  cloneConfig,
  configArray,
  numberFromUnknown,
  recordFromUnknown,
  stringFromUnknown,
} from '../model/configValue'
import { makeShortID } from '../model/ids'
import type { WorkflowNodeConfig } from '../model/types'
import type {
  SelectorElementExistsMode,
  SelectorJavascriptSnippetKind,
  SelectorValueKind,
} from './types'
import { safeSelectorActionSnapshot, safeSelectorPathSnapshot } from './provenanceModel'

function selectorElementExistsModeFromConfig(value: unknown): SelectorElementExistsMode {
  const text = stringFromUnknown(value).trim()
  if (text === 'visible' || text === 'text-contains' || text === 'attribute-equals' || text === 'count-gte') return text
  if (text === 'text') return 'text-contains'
  if (text === 'attribute') return 'attribute-equals'
  if (text === 'count') return 'count-gte'
  return 'exists'
}

function selectorElementExistsModeLabel(mode: SelectorElementExistsMode): string {
  if (mode === 'visible') return '元素可见'
  if (mode === 'text-contains') return '文本匹配'
  if (mode === 'attribute-equals') return '属性匹配'
  if (mode === 'count-gte') return '数量大于等于'
  return '元素存在'
}

function selectorElementExistsPreview(result: ProtoRpaElementSelectorResult): WorkflowNodeConfig {
  const firstCandidate = (result.selectorCandidates || [])[0]
  return {
    tagName: result.tagName || '',
    count: firstCandidate?.count || 1,
    visible: selectorBoundingRectVisible(result.boundingRect || {}),
  }
}

function selectorJavascriptSnippetKindFromConfig(value: unknown): SelectorJavascriptSnippetKind {
  const text = stringFromUnknown(value)
  if (text === 'text' || text === 'attribute' || text === 'click' || text === 'scroll' || text === 'array') return text
  return 'query'
}

function selectorJavascriptSnippetLabel(kind: SelectorJavascriptSnippetKind): string {
  if (kind === 'text') return '读取文本'
  if (kind === 'attribute') return '读取属性'
  if (kind === 'click') return '点击元素'
  if (kind === 'scroll') return '滚动到元素'
  if (kind === 'array') return '批量提取数组'
  return '定位元素'
}

function selectorJavascriptSnippetFromPick(
  snippetKind: SelectorJavascriptSnippetKind,
  kind: SelectorValueKind,
  selectorValue: string,
  result: ProtoRpaElementSelectorResult,
  patch: WorkflowNodeConfig,
): string {
  const selectorLiteral = JSON.stringify(selectorValue)
  const variableName = selectorJavascriptIdentifier(stringFromUnknown(patch.variableName) || 'pickedValue')
  const attributeName = stringFromUnknown(patch.attributeName) || selectorFirstMeaningfulAttributeName(recordFromUnknown(result.attributes)) || 'href'
  const attributeLiteral = JSON.stringify(attributeName)
  const query = selectorJavascriptQuerySnippet(kind, selectorLiteral, snippetKind === 'array')
  if (snippetKind === 'text') {
    return `${query}
const ${variableName} = target ? String(target.innerText || target.textContent || "").replace(/\\s+/g, " ").trim() : "";
automaSetVariable(${JSON.stringify(variableName)}, ${variableName});
return automaNextBlock({ ${variableName}, selector });`
  }
  if (snippetKind === 'attribute') {
    return `${query}
const attributeName = ${attributeLiteral};
const ${variableName} = target ? String(target.getAttribute(attributeName) || "") : "";
automaSetVariable(${JSON.stringify(variableName)}, ${variableName});
return automaNextBlock({ ${variableName}, attributeName, selector });`
  }
  if (snippetKind === 'click') {
    return `${query}
if (!target) throw new Error("未找到点击目标: " + selector);
target.click();
return automaNextBlock({ clicked: true, selector });`
  }
  if (snippetKind === 'scroll') {
    return `${query}
if (!target) throw new Error("未找到滚动目标: " + selector);
target.scrollIntoView({ behavior: "smooth", block: "center", inline: "nearest" });
return automaNextBlock({ scrolled: true, selector });`
  }
  if (snippetKind === 'array') {
    return `${query}
const ${variableName} = elements.map((el, index) => ({
  index,
  text: String(el.innerText || el.textContent || "").replace(/\\s+/g, " ").trim(),
  href: el.href || el.getAttribute("href") || "",
  title: el.title || el.getAttribute("title") || "",
  tagName: String(el.tagName || "").toLowerCase()
}));
automaSetVariable(${JSON.stringify(variableName)}, ${variableName});
return automaNextBlock({ ${variableName}, count: ${variableName}.length, selector });`
  }
  return `${query}
return automaNextBlock({
  selector,
  found: Boolean(target),
  tagName: target ? String(target.tagName || "").toLowerCase() : "",
  text: target ? String(target.innerText || target.textContent || "").replace(/\\s+/g, " ").trim() : ""
});`
}

function selectorJavascriptQuerySnippet(kind: SelectorValueKind, selectorLiteral: string, multiple: boolean): string {
  if (kind === 'xpath') {
    if (multiple) {
      return `const selector = ${selectorLiteral};
const snapshot = document.evaluate(selector, document, null, XPathResult.ORDERED_NODE_SNAPSHOT_TYPE, null);
const elements = Array.from({ length: snapshot.snapshotLength }, (_, index) => snapshot.snapshotItem(index)).filter(Boolean);
const target = elements[0] || null;`
    }
    return `const selector = ${selectorLiteral};
const target = document.evaluate(selector, document, null, XPathResult.FIRST_ORDERED_NODE_TYPE, null).singleNodeValue;`
  }
  if (multiple) {
    return `const selector = ${selectorLiteral};
const elements = Array.from(document.querySelectorAll(selector));
const target = elements[0] || null;`
  }
  return `const selector = ${selectorLiteral};
const target = document.querySelector(selector);`
}

function selectorJavascriptIdentifier(value: string): string {
  const normalized = value.trim().replace(/[^a-zA-Z0-9_$]+/g, '_').replace(/^_+|_+$/g, '')
  if (!normalized) return 'pickedValue'
  return /^[a-zA-Z_$]/.test(normalized) ? normalized.slice(0, 48) : `picked_${normalized}`.slice(0, 48)
}

function selectorJavascriptMergeCode(value: unknown, snippet: string, insertMode: string): string {
  const current = typeof value === 'string' ? value.trim() : ''
  if (insertMode === 'replace' || !current) return snippet
  const finalNextBlock = /\n?\s*automaNextBlock\s*\([^)]*\)\s*;?\s*$/
  if (finalNextBlock.test(current)) {
    return current.replace(finalNextBlock, `\n\n${snippet}`)
  }
  return `${current}\n\n${snippet}`
}

function selectorConditionRuleFromPick(
  mode: SelectorElementExistsMode,
  kind: SelectorValueKind,
  selectorValue: string,
  result: ProtoRpaElementSelectorResult,
  patch: WorkflowNodeConfig,
): WorkflowNodeConfig {
  const baseData: WorkflowNodeConfig = {
    findBy: kind,
    selector: selectorValue,
  }
  if ((result.framePath || []).length > 0) baseData.framePath = safeSelectorPathSnapshot(result.framePath)
  if ((result.shadowPath || []).length > 0) baseData.shadowPath = safeSelectorPathSnapshot(result.shadowPath)
  const safeAction = safeSelectorActionSnapshot(result.selectorAction)
  if (Object.keys(safeAction).length > 0) baseData.selectorAction = safeAction

  if (mode === 'visible') {
    return {
      id: makeShortID('cond'),
      items: [{ category: 'element', type: 'element#visible', data: baseData }],
    }
  }
  if (mode === 'text-contains') {
    const expectedText = stringFromUnknown(patch.expectedText)
    return {
      id: makeShortID('cond'),
      items: [
        { category: 'element', type: 'element#text', data: { ...baseData, useTextContent: false } },
        { category: 'compare', type: selectorConditionCompareOperator(patch.textCompare, 'cnt') },
        { category: 'value', type: 'value', data: { value: expectedText } },
      ],
    }
  }
  if (mode === 'attribute-equals') {
    const attributes = recordFromUnknown(result.attributes)
    const attributeName = stringFromUnknown(patch.attributeName) || selectorFirstMeaningfulAttributeName(attributes)
    const expectedValue = stringFromUnknown(patch.expectedValue)
    return {
      id: makeShortID('cond'),
      items: [
        { category: 'element', type: 'element#attribute', data: { ...baseData, attrName: attributeName } },
        { category: 'compare', type: selectorConditionCompareOperator(patch.attributeCompare, 'eq') },
        { category: 'value', type: 'value', data: { value: expectedValue } },
      ],
    }
  }
  if (mode === 'count-gte') {
    return {
      id: makeShortID('cond'),
      items: [
        { category: 'element', type: 'element#count', data: baseData },
        { category: 'compare', type: 'gte' },
        { category: 'value', type: 'value', data: { value: Math.max(1, numberFromUnknown(patch.minCount, 1)) } },
      ],
    }
  }
  return {
    id: makeShortID('cond'),
    items: [{ category: 'element', type: 'element#exists', data: baseData }],
  }
}

function selectorConditionCompareOperator(value: unknown, fallback: string): string {
  const text = stringFromUnknown(value)
  if (text === 'contains') return 'cnt'
  if (text === 'contains-i') return 'cni'
  if (text === 'equals') return 'eq'
  if (text === 'equals-i') return 'eqi'
  if (text === 'regex') return 'rgx'
  return fallback
}

function mergeSelectorConditionIntoPaths(value: unknown, rule: WorkflowNodeConfig, insertMode: string): WorkflowNodeConfig[] {
  const nextPath = selectorConditionPathWithRule(rule)
  if (insertMode === 'replace') return [nextPath]
  const paths = configArray<unknown>(value).map(path => cloneConfig(recordFromUnknown(path)))
  if (insertMode === 'new-path' || paths.length === 0) return [...paths, nextPath]

  const [firstPath, ...restPaths] = paths
  const groups = configArray<unknown>(firstPath.conditions).map(group => cloneConfig(recordFromUnknown(group)))
  if (groups.length === 0) {
    firstPath.conditions = [selectorConditionGroupWithRule(rule)]
    return [firstPath, ...restPaths]
  }

  const [firstGroup, ...restGroups] = groups
  const rules = configArray<unknown>(firstGroup.conditions).map(item => cloneConfig(recordFromUnknown(item)))
  firstGroup.conditions = [...rules, rule]
  firstPath.conditions = [firstGroup, ...restGroups]
  return [firstPath, ...restPaths]
}

function mergeSelectorConditionIntoGroups(value: unknown, rule: WorkflowNodeConfig, insertMode: string): WorkflowNodeConfig[] {
  const nextGroup = selectorConditionGroupWithRule(rule)
  if (insertMode === 'replace') return [nextGroup]
  const groups = configArray<unknown>(value).map(group => cloneConfig(recordFromUnknown(group)))
  if (insertMode === 'new-group' || groups.length === 0) return [...groups, nextGroup]

  const [firstGroup, ...restGroups] = groups
  const rules = configArray<unknown>(firstGroup.conditions).map(item => cloneConfig(recordFromUnknown(item)))
  firstGroup.conditions = [...rules, rule]
  return [firstGroup, ...restGroups]
}

function selectorConditionPathConfigPath(value: unknown, insertMode: string): string {
  const paths = configArray<unknown>(value).map(path => recordFromUnknown(path))
  if (insertMode === 'replace') return '/config/conditions/0/conditions/0/conditions/0/items/0/data/selector'
  if (insertMode === 'new-path' || paths.length === 0) {
    return `/config/conditions/${paths.length}/conditions/0/conditions/0/items/0/data/selector`
  }
  const groups = configArray<unknown>(paths[0].conditions).map(group => recordFromUnknown(group))
  if (groups.length === 0) return '/config/conditions/0/conditions/0/conditions/0/items/0/data/selector'
  const ruleIndex = configArray<unknown>(groups[0].conditions).length
  return `/config/conditions/0/conditions/0/conditions/${ruleIndex}/items/0/data/selector`
}

function selectorConditionGroupConfigPath(value: unknown, insertMode: string): string {
  const groups = configArray<unknown>(value).map(group => recordFromUnknown(group))
  if (insertMode === 'replace') return '/config/conditions/0/conditions/0/items/0/data/selector'
  if (insertMode === 'new-group' || groups.length === 0) {
    return `/config/conditions/${groups.length}/conditions/0/items/0/data/selector`
  }
  const ruleIndex = configArray<unknown>(groups[0].conditions).length
  return `/config/conditions/0/conditions/${ruleIndex}/items/0/data/selector`
}

function selectorConditionPathWithRule(rule: WorkflowNodeConfig): WorkflowNodeConfig {
  return {
    id: makeShortID('path'),
    name: '元素条件路径',
    conditions: [selectorConditionGroupWithRule(rule)],
  }
}

function selectorConditionGroupWithRule(rule: WorkflowNodeConfig): WorkflowNodeConfig {
  return {
    id: makeShortID('group'),
    conditions: [rule],
  }
}

function selectorElementExistsMatchCount(result: ProtoRpaElementSelectorResult | null): number {
  if (!result) return 0
  const best = (result.selectorCandidates || [])[0]
  return numberFromUnknown(best?.count, result.cssSelector || result.xpath ? 1 : 0)
}

function selectorBoundingRectVisible(rect: Record<string, unknown>): boolean {
  return numberFromUnknown(rect.width, 0) > 0 && numberFromUnknown(rect.height, 0) > 0
}

function selectorFirstMeaningfulAttributeName(attributes: Record<string, unknown>): string {
  const preferred = ['id', 'name', 'href', 'src', 'title', 'alt', 'aria-label', 'role', 'class']
  for (const key of preferred) {
    if (stringFromUnknown(attributes[key])) return key
  }
  return Object.keys(attributes).find(key => stringFromUnknown(attributes[key])) || ''
}

function selectorAttributeNameOptions(attributes: Record<string, unknown>, currentName: string): ConfigFieldOption[] {
  const names = Object.keys(attributes).filter(key => stringFromUnknown(attributes[key]))
  if (currentName && !names.includes(currentName)) names.unshift(currentName)
  return names.slice(0, 80).map(key => ({
    value: key,
    label: `${key}${stringFromUnknown(attributes[key]) ? `: ${stringFromUnknown(attributes[key]).slice(0, 36)}` : ''}`,
  }))
}

export {
  mergeSelectorConditionIntoGroups,
  mergeSelectorConditionIntoPaths,
  selectorAttributeNameOptions,
  selectorBoundingRectVisible,
  selectorConditionCompareOperator,
  selectorConditionGroupConfigPath,
  selectorConditionGroupWithRule,
  selectorConditionPathConfigPath,
  selectorConditionPathWithRule,
  selectorConditionRuleFromPick,
  selectorElementExistsMatchCount,
  selectorElementExistsModeFromConfig,
  selectorElementExistsModeLabel,
  selectorElementExistsPreview,
  selectorFirstMeaningfulAttributeName,
  selectorJavascriptIdentifier,
  selectorJavascriptMergeCode,
  selectorJavascriptQuerySnippet,
  selectorJavascriptSnippetFromPick,
  selectorJavascriptSnippetKindFromConfig,
  selectorJavascriptSnippetLabel,
}
