import type {
  ProtoRpaDesignerStepLog,
  ProtoRpaElementSelectorPathSegment,
  ProtoRpaElementSelectorResult,
} from '../../../../../shared/backend/client'
import { dynamicCaptureRecordFromValue } from '../editor/dynamicCaptureModel'
import { selectorCandidateKind } from '../editor/fieldModel'
import {
  arrayFromUnknown,
  cloneConfig,
  isPlainObject,
  recordFromUnknown,
  stringFromUnknown,
} from '../model/configValue'
import type { WorkflowNode, WorkflowNodeConfig } from '../model/types'
import { normalizeStoredRect } from './storedModel'
import type {
  SelectorRepairCandidate,
  SelectorValueKind,
  SelectorWriteTarget,
} from './types'
import { selectorResultIsUsable } from './viewModel'

function selectorRepairCandidateFromStep(step: ProtoRpaDesignerStepLog): SelectorRepairCandidate | null {
  if (step.status !== 'failed' && !step.error) return null
  const output = recordFromUnknown(step.output)
  const repair = recordFromUnknown(output.selectorRepair)
  const input = recordFromUnknown(step.input)
  const config = recordFromUnknown(input.config)
  const fromRepairSelector = stringFromUnknown(repair.selector)
  const fromConfig = selectorRepairSelectorFromConfig(config)
  const selector = fromRepairSelector || fromConfig.selector
  if (!selector) return null
  return {
    selector,
    selectorKey: stringFromUnknown(repair.selectorKey) || fromConfig.selectorKey || 'selector',
    findBy: selectorCandidateKind(stringFromUnknown(repair.findBy) || stringFromUnknown(config.findBy) || 'cssSelector'),
    pageUrl: stringFromUnknown(repair.pageUrl) || step.pageUrl || '',
    runId: '',
    stepId: step.stepId,
    nodeId: step.nodeId,
    nodeType: step.nodeType,
    nodeLabel: step.nodeLabel || '',
    error: step.error || '',
  }
}

function selectorApplyConfigPatch(
  node: WorkflowNode,
  target: SelectorWriteTarget,
  kind: SelectorValueKind,
  selectorValue: string,
  result: ProtoRpaElementSelectorResult,
  repair: SelectorRepairCandidate | null,
): WorkflowNodeConfig {
  const nextFindBy = kind === 'xpath' ? 'xpath' : 'cssSelector'
  const pick: WorkflowNodeConfig = {}
  const patch: WorkflowNodeConfig = target.apply
    ? target.apply({ node, findBy: nextFindBy, selectorValue, result, repair, pick })
    : target.keyPath
      ? cloneConfig(node.config)
      : { ...(target.patch || {}) }

  if (!target.apply) {
    if (target.keyPath?.[0] === 'dynamicCapture') {
      patch.dynamicCapture = {
        ...dynamicCaptureRecordFromValue(node.config.dynamicCapture),
        ...recordFromUnknown(patch.dynamicCapture),
      }
    }
    if (target.keyPath) {
      setWorkflowConfigPathValue(patch, target.keyPath, selectorValue)
    } else {
      patch[target.key] = selectorValue
    }
    if (target.findByPath) {
      setWorkflowConfigPathValue(patch, target.findByPath, nextFindBy)
    } else if (target.findByKey) {
      patch[target.findByKey] = nextFindBy
    }
  }

  patch.framePath = safeSelectorPathSnapshot(result.framePath || [])
  patch.shadowPath = safeSelectorPathSnapshot(result.shadowPath || [])
  const safeAction = safeSelectorActionSnapshot(result.selectorAction)
  if (Object.keys(safeAction).length > 0) patch.selectorAction = safeAction
  return patch
}

function setWorkflowConfigPathValue(root: WorkflowNodeConfig, path: Array<string | number>, value: unknown) {
  if (path.length === 0) return
  let current: any = root
  path.forEach((segment, index) => {
    const last = index === path.length - 1
    if (last) {
      current[segment] = value
      return
    }
    const nextSegment = path[index + 1]
    const currentValue = current[segment]
    const nextValue = typeof nextSegment === 'number'
      ? Array.isArray(currentValue) ? currentValue : []
      : isPlainObject(currentValue) ? currentValue : {}
    current[segment] = nextValue
    current = nextValue
  })
}

function selectorPickSnapshot(
  target: SelectorWriteTarget,
  findBy: SelectorValueKind,
  selectorValue: string,
  result: ProtoRpaElementSelectorResult,
): WorkflowNodeConfig {
  return {
    pickedAt: new Date().toISOString(),
    selectorKey: target.key,
    findBy,
    selector: selectorValue,
    tagName: result.tagName || '',
    coordinateSpace: result.coordinateSpace || '',
    stabilityScore: result.stabilityScore || 0,
    framePath: safeSelectorPathSnapshot(result.framePath || []),
    shadowPath: safeSelectorPathSnapshot(result.shadowPath || []),
    selectorAction: safeSelectorActionSnapshot(result.selectorAction),
    target: selectorTargetSnapshot(result),
  }
}

function selectorRepairRecord(
  node: WorkflowNode,
  target: SelectorWriteTarget,
  findBy: SelectorValueKind,
  selectorValue: string,
  repair: SelectorRepairCandidate,
  pick: WorkflowNodeConfig,
): WorkflowNodeConfig {
  return {
    repairedAt: new Date().toISOString(),
    source: 'failed-step',
    runId: repair.runId,
    stepId: repair.stepId,
    nodeId: repair.nodeId || node.id,
    nodeType: repair.nodeType || node.type,
    nodeLabel: repair.nodeLabel || node.label,
    error: repair.error,
    selectorKey: target.key,
    oldSelectorKey: repair.selectorKey,
    oldSelector: repair.selector,
    oldFindBy: repair.findBy,
    newSelector: selectorValue,
    newFindBy: findBy,
    pick,
  }
}

function selectorRepairHistory(config: WorkflowNodeConfig, record: WorkflowNodeConfig): WorkflowNodeConfig[] {
  const current = arrayFromUnknown(config.selectorRepairHistory)
    .map(item => recordFromUnknown(item))
    .filter(item => Object.keys(item).length > 0)
  return [record, ...current].slice(0, 10)
}

function selectorCandidateSnapshots(candidates: ProtoRpaElementSelectorResult['selectorCandidates']): WorkflowNodeConfig[] {
  void candidates
  return []
}

function selectorTargetSnapshot(result: ProtoRpaElementSelectorResult): WorkflowNodeConfig {
  return {
    targetId: result.targetId || '',
    targetType: result.targetType || '',
  }
}

function safeSelectorActionSnapshot(value: unknown): WorkflowNodeConfig {
  const source = recordFromUnknown(value)
  const result: WorkflowNodeConfig = {}
  for (const key of ['actionHint', 'targetKind', 'locatorStrategy', 'hostSelector', 'responseSelector']) {
    const text = stringFromUnknown(source[key]).trim()
    if (text && safeRuntimeString(text)) result[key] = text
  }
  for (const key of ['requiresCoordinateClick', 'dynamicHost', 'needsFrameSwitch']) {
    if (typeof source[key] === 'boolean') result[key] = source[key]
  }
  const point = recordFromUnknown(source.clickPoint)
  const x = Number(point.x)
  const y = Number(point.y)
  if (Number.isFinite(x) && Number.isFinite(y) && x >= 0 && y >= 0) result.clickPoint = { x, y }
  return result
}

function safeSelectorPathSnapshot(path: ProtoRpaElementSelectorPathSegment[]): ProtoRpaElementSelectorPathSegment[] {
  return path.map(segment => {
    const result: ProtoRpaElementSelectorPathSegment = {}
    Object.entries(segment).forEach(([key, value]) => {
      if (/url|text|value|attribute|rect|title/i.test(key)) return
      if (typeof value === 'string' && safeRuntimeString(value)) result[key] = value
      if (typeof value === 'number' || typeof value === 'boolean') result[key] = value
    })
    return result
  }).filter(segment => Object.keys(segment).length > 0)
}

function safeRuntimeString(value: string): boolean {
  return !/[?@]|https?:|file:|[a-z]:[\\/]|(?:token|secret|password|credential|value)\s*[*^$|~]?=/i.test(value)
}

function isRuntimeSafeSelector(value: string): boolean {
  return Boolean(value.trim()) && safeRuntimeString(value)
}

function selectorRepairSelectorFromConfig(config: Record<string, unknown>): { selector: string; selectorKey: string } {
  for (const key of ['selector', 'elementSelector', 'actionElSelector']) {
    const selector = stringFromUnknown(config[key])
    if (selector) return { selector, selectorKey: key }
  }
  return { selector: '', selectorKey: '' }
}

function normalizeStoredSelectorCandidates(value: unknown): ProtoRpaElementSelectorResult['selectorCandidates'] {
  return arrayFromUnknown(value).map(item => {
    const raw = recordFromUnknown(item)
    return {
      kind: stringFromUnknown(raw.kind),
      label: stringFromUnknown(raw.label),
      selector: stringFromUnknown(raw.selector),
      count: Number(raw.count || 0),
      rects: arrayFromUnknown(raw.rects).map(rect => normalizeStoredRect(rect)),
      score: Number(raw.score || 0),
      stability: stringFromUnknown(raw.stability),
      framePath: arrayFromUnknown(raw.framePath).map(segment => recordFromUnknown(segment)).filter(segment => Object.keys(segment).length > 0) as ProtoRpaElementSelectorPathSegment[],
      shadowPath: arrayFromUnknown(raw.shadowPath).map(segment => recordFromUnknown(segment)).filter(segment => Object.keys(segment).length > 0) as ProtoRpaElementSelectorPathSegment[],
      selectorAction: recordFromUnknown(raw.selectorAction),
    }
  }).filter(item => item.selector)
}

function appendSelectorHistory(history: ProtoRpaElementSelectorResult[], result: ProtoRpaElementSelectorResult): ProtoRpaElementSelectorResult[] {
  if (!selectorResultIsUsable(result)) return history
  const key = `${result.pageUrl}|${result.cssSelector}|${result.xpath}`
  const next = [result, ...history.filter(item => `${item.pageUrl}|${item.cssSelector}|${item.xpath}` !== key)]
  return next.slice(0, 20)
}

export {
  appendSelectorHistory,
  normalizeStoredSelectorCandidates,
  selectorApplyConfigPatch,
  selectorCandidateSnapshots,
  selectorPickSnapshot,
  selectorRepairCandidateFromStep,
  selectorRepairHistory,
  selectorRepairRecord,
  selectorRepairSelectorFromConfig,
  selectorTargetSnapshot,
  safeSelectorActionSnapshot,
  safeSelectorPathSnapshot,
  isRuntimeSafeSelector,
  setWorkflowConfigPathValue,
}
