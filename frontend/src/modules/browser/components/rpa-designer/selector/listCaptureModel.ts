import type { ProtoRpaElementSelectorResult } from '../../../../../shared/backend/client'
import { selectorCandidateKind } from '../editor/fieldModel'
import { cloneConfig, stringFromUnknown } from '../model/configValue'
import { makeShortID } from '../model/ids'
import type { WorkflowNode, WorkflowNodeConfig } from '../model/types'
import {
  normalizeSelectorElementValues,
  selectorElementAttributeName,
  selectorFieldSourceForUI,
} from './attributeModel'
import type {
  SelectorListCaptureDraft,
  SelectorListCaptureFieldDraft,
  SelectorListCaptureSavedGroup,
  SelectorValueKind,
} from './types'
import { hasNonPlaceholderSelector } from './viewModel'

function createSelectorListCaptureDraft(listId = 'items'): SelectorListCaptureDraft {
  return {
    listId,
    itemSelector: '',
    itemFindBy: 'cssSelector',
    outputMode: 'table',
    variableName: listId,
    fields: [],
    phase: 'idle',
    itemCount: 0,
    pendingField: null,
    groundingResult: null,
  }
}

function selectorListFieldName(_result: ProtoRpaElementSelectorResult, index: number): string {
  const raw = index === 0 ? 'key' : `key${index + 1}`
  return raw.replace(/[^a-zA-Z0-9_\u4e00-\u9fa5-]+/g, '_').replace(/^_+|_+$/g, '').slice(0, 40) || `key${index + 1}`
}

function cloneSelectorListCaptureDraft(capture: SelectorListCaptureDraft): SelectorListCaptureDraft {
  return {
    ...capture,
    fields: capture.fields.map(field => {
      const source = selectorFieldSourceForUI(field.source)
      const elementValues = source === 'attribute'
        ? normalizeSelectorElementValues(field.elementValues, field.attributePreview || {}, field.attributeName || field.elementValue)
        : []
      const elementValue = elementValues[0] || ''
      return {
        ...field,
        source,
        attributeName: selectorElementAttributeName(elementValue),
        elementValue,
        elementValues,
        elementMultiple: source === 'attribute' ? elementValues.length > 1 : false,
        attributeChildSelector: source === 'attribute' ? stringFromUnknown(field.attributeChildSelector) : '',
        attributePreview: field.attributePreview || {},
        groundingResult: field.groundingResult ? cloneConfig(field.groundingResult) : null,
      }
    }),
    pendingField: capture.pendingField ? cloneConfig(capture.pendingField) : null,
    groundingResult: capture.groundingResult ? cloneConfig(capture.groundingResult) : null,
  }
}

function selectorListCaptureHasContent(capture: SelectorListCaptureDraft): boolean {
  return Boolean(capture.itemSelector.trim() || capture.fields.length > 0)
}

function selectorListCaptureFieldSummary(capture: SelectorListCaptureDraft): string {
  return capture.fields
    .map(field => field.name.trim() || field.dataColumn.trim())
    .filter(Boolean)
    .join('、')
}

function selectorListCaptureToConfig(
  capture: SelectorListCaptureDraft,
  fallbackItemSelector = '',
  fallbackFindBy: SelectorValueKind = 'cssSelector',
): WorkflowNodeConfig | null {
  const itemSelector = capture.itemSelector.trim() || fallbackItemSelector.trim()
  if (!itemSelector) return null
  const fields = capture.fields.filter(field => field.name.trim() && (field.relativeSelector.trim() || field.selector.trim()))
  if (fields.length === 0) return null
  const listId = capture.listId.trim() || capture.variableName.trim() || 'items'
  const variableName = capture.variableName.trim() || listId
  const outputMode = capture.outputMode || 'table'
  return {
    enabled: true,
    listId,
    itemSelector,
    itemFindBy: capture.itemSelector.trim() ? capture.itemFindBy : fallbackFindBy,
    outputMode,
    variableName,
    fields: fields.map(field => {
      const source = selectorFieldSourceForUI(field.source)
      const elementValues = source === 'attribute'
        ? normalizeSelectorElementValues(field.elementValues, field.attributePreview || {}, field.attributeName || field.elementValue)
        : []
      const elementValue = elementValues[0] || ''
      return {
        name: field.name.trim(),
        dataColumn: outputMode === 'variable' ? '' : (field.dataColumn.trim() || field.name.trim()),
        selector: field.selector.trim(),
        relativeSelector: field.relativeSelector.trim(),
        findBy: field.findBy,
        source,
        attributeName: selectorElementAttributeName(elementValue),
        elementValue,
        elementValues,
        elementMultiple: source === 'attribute' ? elementValues.length > 1 : false,
        attributeChildSelector: source === 'attribute' ? stringFromUnknown(field.attributeChildSelector).trim() : '',
      }
    }),
  }
}

function selectorListCaptureConfigKey(config: WorkflowNodeConfig): string {
  const listId = normalizeSelectorListId(stringFromUnknown(config.listId))
  if (listId) return `id:${listId}`
  return `selector:${stringFromUnknown(config.itemSelector)}`
}

function selectorListCaptureApplyConfigs(
  groups: SelectorListCaptureSavedGroup[],
  currentCapture: SelectorListCaptureDraft,
  fallbackItemSelector = '',
  fallbackFindBy: SelectorValueKind = 'cssSelector',
): WorkflowNodeConfig[] {
  const drafts = [
    ...groups.map(group => group.capture),
    currentCapture,
  ]
  const orderedKeys: string[] = []
  const byKey = new Map<string, WorkflowNodeConfig>()
  drafts.forEach((capture, index) => {
    const isCurrentCapture = index === drafts.length - 1
    const config = selectorListCaptureToConfig(
      capture,
      isCurrentCapture ? fallbackItemSelector : '',
      isCurrentCapture ? fallbackFindBy : capture.itemFindBy,
    )
    if (!config) return
    const key = selectorListCaptureConfigKey(config)
    if (!byKey.has(key)) orderedKeys.push(key)
    byKey.set(key, config)
  })
  return orderedKeys.map(key => byKey.get(key)).filter((config): config is WorkflowNodeConfig => Boolean(config))
}

function upsertSelectorListGroup(
  groups: SelectorListCaptureSavedGroup[],
  capture: SelectorListCaptureDraft,
  name: string,
  selectedNode: WorkflowNode | null,
  selectedNodeLabel = selectedNode?.label || selectedNode?.type || '',
): SelectorListCaptureSavedGroup[] {
  const now = new Date().toISOString()
  const normalizedName = name.trim() || capture.listId || 'items'
  const listId = normalizeSelectorListId(normalizedName) || capture.listId || 'items'
  const nextCapture = {
    ...cloneSelectorListCaptureDraft(capture),
    listId,
    variableName: capture.variableName || listId,
  }
  const existingId = groups.find(group => group.id === capture.listId || group.capture.listId === capture.listId)?.id
  const nextGroup: SelectorListCaptureSavedGroup = {
    id: existingId || makeShortID('list-group'),
    name: normalizedName,
    capture: nextCapture,
    nodeId: selectedNode?.id || '',
    nodeLabel: selectedNode ? selectedNodeLabel : '',
    createdAt: groups.find(group => group.id === existingId)?.createdAt || now,
    updatedAt: now,
  }
  if (!existingId) return [nextGroup, ...groups]
  return groups.map(group => group.id === existingId ? nextGroup : group)
}

function nextSelectorListGroupName(groups: SelectorListCaptureSavedGroup[], currentName: string): string {
  const base = normalizeSelectorListId(currentName) || 'items'
  const used = new Set(groups.map(group => group.capture.listId || normalizeSelectorListId(group.name)).filter(Boolean))
  let index = Math.max(2, groups.length + 1)
  let next = `${base}${index}`
  while (used.has(next)) {
    index += 1
    next = `${base}${index}`
  }
  return next
}

function uniqueSelectorListFieldName(name: string, fields: SelectorListCaptureFieldDraft[]): string {
  const base = normalizeSelectorListId(name) || 'key'
  const used = new Set(fields.map(field => field.name.trim()).filter(Boolean))
  if (!used.has(base)) return base
  let index = 2
  while (used.has(`${base}${index}`)) index += 1
  return `${base}${index}`
}

function normalizeSelectorListId(value: string): string {
  const words = value.trim().replace(/[^a-zA-Z0-9_\u4e00-\u9fa5-]+/g, ' ').split(/\s+/).filter(Boolean)
  if (words.length === 0) return ''
  const [first, ...rest] = words
  const normalized = first.toLowerCase() + rest.map(word => word.charAt(0).toUpperCase() + word.slice(1)).join('')
  return normalized.replace(/^[^a-zA-Z_]+/, '').slice(0, 48)
}

function deriveRelativeSelector(parentSelector: string, childSelector: string): string {
  const parent = parentSelector.trim()
  const child = childSelector.trim()
  if (!parent || !child) return child
  if (child === parent) return ':scope'
  if (child.startsWith(`${parent} > `)) return child.slice(parent.length + 3).trim()
  if (child.startsWith(`${parent} `)) return child.slice(parent.length + 1).trim()
  return child
}

function getTextNodeListSelector(node: WorkflowNode | null): { selector: string; kind: SelectorValueKind } | null {
  if (!node || node.type !== 'get-text') return null
  const selector = stringFromUnknown(node.config.selector).trim()
  if (!selector) return null
  return {
    selector,
    kind: selectorCandidateKind(stringFromUnknown(node.config.findBy) || 'cssSelector'),
  }
}

function clickNodeListSelector(node: WorkflowNode | null): { selector: string; kind: SelectorValueKind } | null {
  if (!node || node.type !== 'event-click') return null
  const selector = stringFromUnknown(node.config.itemSelector).trim()
  if (!hasNonPlaceholderSelector(selector)) return null
  return {
    selector,
    kind: selectorCandidateKind(stringFromUnknown(node.config.itemFindBy) || 'cssSelector'),
  }
}

export {
  clickNodeListSelector,
  cloneSelectorListCaptureDraft,
  createSelectorListCaptureDraft,
  deriveRelativeSelector,
  getTextNodeListSelector,
  nextSelectorListGroupName,
  normalizeSelectorListId,
  selectorListCaptureApplyConfigs,
  selectorListCaptureConfigKey,
  selectorListCaptureFieldSummary,
  selectorListCaptureHasContent,
  selectorListCaptureToConfig,
  selectorListFieldName,
  uniqueSelectorListFieldName,
  upsertSelectorListGroup,
}
