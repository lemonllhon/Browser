import type { RpaAssistantResolvedSelectorPatch } from '../../../shared/backend/client'
import { normalizeRpaCatalogNodeType, rpaCatalogNodeFor } from './nodeCatalog'
import type { WorkflowDefinition, WorkflowNode, WorkflowNodeConfig } from './types'

type SelectorAssignmentContract = {
  selectorPath?: string
  selectorPathPattern?: string
  findByPath?: string
  findByPathPattern?: string
  bindingPath: string
  selectorActionPath?: string
  role: string
  required?: boolean
  aiWritable?: boolean
}

export type ManualPickGroundingScope = {
  operationId: string
  nodeId: string
  clientRef: string
  nodeType: string
  configPath: string
  bindingRole: string
  required: boolean
  config: WorkflowNodeConfig
}

export function selectorAssignmentForPath(nodeType: string, configPath: string): SelectorAssignmentContract | null {
  const node = rpaCatalogNodeFor(normalizeRpaCatalogNodeType(nodeType))
  if (!node) return null
  return (node.selectorAssignments as readonly SelectorAssignmentContract[]).find(contract => pathCaptures(selectorPath(contract), configPath) !== null) || null
}

export function selectorConfigPath(key: string, keyPath?: Array<string | number>): string {
  const segments = keyPath?.length ? keyPath : [key]
  return `/config/${segments.map(segment => escapePointer(String(segment))).join('/')}`
}

export function createManualPickGroundingScope(node: WorkflowNode, configPath: string, operationId: string): ManualPickGroundingScope {
  const contract = selectorAssignmentForPath(node.type, configPath)
  if (!contract) throw new Error(`Selector path ${configPath} is not catalog-declared for ${node.type}`)
  return {
    operationId,
    nodeId: node.id,
    clientRef: '',
    nodeType: normalizeRpaCatalogNodeType(node.type),
    configPath,
    bindingRole: contract.role,
    required: Boolean(contract.required),
    config: configWithPath(node.config, configPath),
  }
}

export function applyResolvedSelectorAssignment(
  definition: WorkflowDefinition,
  patch: RpaAssistantResolvedSelectorPatch,
): WorkflowDefinition {
  const nodeIndex = definition.nodes.findIndex(node => node.id === patch.nodeId)
  if (nodeIndex < 0 || patch.clientRef) throw new Error('Resolved selector target is not an existing workflow node')
  const node = definition.nodes[nodeIndex]
  const nodeType = normalizeRpaCatalogNodeType(node.type)
  if (!nodeType || nodeType !== normalizeRpaCatalogNodeType(patch.nodeType)) throw new Error('Resolved selector node type changed')
  const contract = selectorAssignmentForPath(nodeType, patch.configPath)
  if (!contract) throw new Error('Resolved selector path is not catalog-declared')

  const selector = valueAtPath(patch.nativeConfig, patch.configPath)
  if (typeof selector !== 'string' || !selector.trim()) throw new Error('Resolved native selector is missing')
  const bindingRoot = valueAtPath(patch.nativeConfig, contract.bindingPath)
  const binding = isRecord(bindingRoot) ? bindingRoot[patch.configPath] : undefined
  if (!isRecord(binding) || binding.source !== 'user-pick' || !isRecord(binding.selected) || binding.selected.selector !== selector) {
    throw new Error('Resolved selector binding does not match native selector')
  }

  const config = structuredClone(node.config)
  setPath(config, patch.configPath, selector)
  const captures = pathCaptures(selectorPath(contract), patch.configPath) || []
  const findByPath = companionPath(contract.findByPath, contract.findByPathPattern, captures)
  if (findByPath) {
    const findBy = valueAtPath(patch.nativeConfig, findByPath)
    if (typeof findBy !== 'string' || findBy !== binding.selected.kind) throw new Error('Resolved findBy does not match binding')
    setPath(config, findByPath, findBy)
  }
  const currentBindings = valueAtPath(config, contract.bindingPath)
  setPath(config, contract.bindingPath, { ...(isRecord(currentBindings) ? currentBindings : {}), [patch.configPath]: structuredClone(binding) })
  const actionPath = companionPath(contract.selectorActionPath, contract.selectorActionPath, captures)
  const action = actionPath ? valueAtPath(patch.nativeConfig, actionPath) : undefined
  if (actionPath && isRecord(action)) {
    setPath(config, actionPath, structuredClone(action))
    for (const key of ['framePath', 'shadowPath', 'selectorCandidates', '__framePathOverride', '__shadowPathOverride']) {
      const path = siblingPath(actionPath, key)
      const value = valueAtPath(patch.nativeConfig, path)
      if (value !== undefined) setPath(config, path, structuredClone(value))
    }
  }

  const nodes = definition.nodes.slice()
  nodes[nodeIndex] = { ...node, config }
  return { ...definition, nodes }
}

export function selectorCandidateID(
  candidates: Array<{ candidateId?: string; kind: string; selector: string }>,
  kind: string,
  selector: string,
): string {
  return candidates.find(candidate => candidate.kind === kind && candidate.selector === selector)?.candidateId || ''
}

export function nextFormFieldSelectorConfigPath(config: WorkflowNodeConfig): string {
  const explicit = Array.isArray(config.formFields) ? config.formFields : []
  const materializedCount = explicit.length > 0
    ? explicit.filter(field => isRecord(field) && typeof field.selector === 'string' && field.selector.trim()).length
    : typeof config.selector === 'string' && config.selector.trim() ? 1 : 0
  return `/config/formFields/${materializedCount}/selector`
}

export function updateConfigWithManualSelectorEdit(
  nodeType: string,
  config: WorkflowNodeConfig,
  key: string,
  value: unknown,
): WorkflowNodeConfig {
  const updated = { ...config, [key]: value }
  const contracts = rpaCatalogNodeFor(normalizeRpaCatalogNodeType(nodeType))?.selectorAssignments || []
  let result = updated
  for (const contract of contracts as readonly SelectorAssignmentContract[]) {
    const pattern = selectorPath(contract)
    const paths = new Set([...concretePaths(config, pattern), ...concretePaths(updated, pattern)])
    // Removed collection rows can still have bindings indexed by their old paths.
    const bindings = valueAtPath(config, contract.bindingPath)
    if (isRecord(bindings)) {
      Object.keys(bindings).forEach(path => {
        if (pathCaptures(pattern, path) !== null) paths.add(path)
      })
    }
    for (const path of paths) {
      const captures = pathCaptures(pattern, path) || []
      const findByPath = companionPath(contract.findByPath, contract.findByPathPattern, captures)
      if (pointerParts(path)?.[0] !== key && pointerParts(findByPath)?.[0] !== key) continue
      const selector = selectorText(valueAtPath(updated, path))
      const findBy = selectorText(valueAtPath(updated, findByPath))
      const binding = isRecord(bindings) ? bindings[path] : undefined
      const staleBinding = isRecord(binding) && (!isRecord(binding.selected)
        || binding.selected.selector !== selector
        || (findByPath !== '' && binding.selected.kind !== findBy))
      if (!staleBinding && selectorText(valueAtPath(config, path)) === selector
        && selectorText(valueAtPath(config, findByPath)) === findBy) continue

      if (result === updated) result = structuredClone(updated)
      const currentBindings = valueAtPath(result, contract.bindingPath)
      if (isRecord(currentBindings)) {
        delete currentBindings[path]
        if (Object.keys(currentBindings).length === 0) deletePath(result, contract.bindingPath)
      }
      const actionPath = companionPath(contract.selectorActionPath, contract.selectorActionPath, captures)
      if (actionPath) {
        deletePath(result, actionPath)
        // Old candidates and coordinates could otherwise click the previously picked element.
        // Keep frame/shadow scope so editing a selector inside an iframe still works.
        for (const field of ['selectorCandidates', 'lastSelectorPick', 'lastSelectorRepair', 'selectorRepairHistory', 'recordingProvenance', 'recordedEvent']) {
          deletePath(result, siblingPath(actionPath, field))
        }
      }
    }
  }
  return result
}

export function stripPickerSelectorProvenance(
  patch: Record<string, unknown>,
  existing: Record<string, unknown>,
): Record<string, unknown> {
  const pickerOwned = new Set([
    'framePath', 'shadowPath', 'selectorCandidates', 'selectorAction', 'selectorBindings',
    '__framePathOverride', '__shadowPathOverride', 'lastSelectorPick', 'lastSelectorRepair', 'selectorRepairHistory',
  ])
  const strip = (value: unknown, prior: unknown): unknown => {
    if (Array.isArray(value)) {
      const priorArray = Array.isArray(prior) ? prior : []
      return value.map((item, index) => strip(item, priorArray[index]))
    }
    if (!isRecord(value)) return structuredClone(value)
    const priorRecord = isRecord(prior) ? prior : {}
    const result: Record<string, unknown> = {}
    Object.entries(value).forEach(([key, item]) => {
      if (pickerOwned.has(key)) {
        if (Object.prototype.hasOwnProperty.call(priorRecord, key)) result[key] = structuredClone(priorRecord[key])
        return
      }
      result[key] = strip(item, priorRecord[key])
    })
    return result
  }
  return strip(patch, existing) as Record<string, unknown>
}

function configWithPath(config: WorkflowNodeConfig, path: string): WorkflowNodeConfig {
  const result = structuredClone(config)
  if (valueAtPath(result, path) === undefined) setPath(result, path, '')
  return result
}

function selectorPath(contract: SelectorAssignmentContract): string {
  return contract.selectorPath || contract.selectorPathPattern || ''
}

function companionPath(exact: string | undefined, pattern: string | undefined, captures: string[]): string {
  const value = exact || pattern || ''
  let captureIndex = 0
  return value.replace(/\*/g, () => escapePointer(captures[captureIndex++] || ''))
}

function siblingPath(path: string, key: string): string {
  return `${path.slice(0, path.lastIndexOf('/'))}/${key}`
}

function pathCaptures(pattern: string, concrete: string): string[] | null {
  const patternParts = pointerParts(pattern)
  const concreteParts = pointerParts(concrete)
  if (!patternParts || !concreteParts || patternParts.length !== concreteParts.length) return null
  const captures: string[] = []
  for (let index = 0; index < patternParts.length; index += 1) {
    if (patternParts[index] === '*') captures.push(concreteParts[index])
    else if (patternParts[index] !== concreteParts[index]) return null
  }
  return captures
}

function selectorText(value: unknown): string {
  return typeof value === 'string' ? value.trim() : ''
}

function concretePaths(config: WorkflowNodeConfig, pattern: string): string[] {
  const parts = pointerParts(pattern)
  if (!parts) return []
  const expand = (current: unknown, index: number, path: string): string[] => {
    if (index === parts.length) return [path]
    const part = parts[index]
    if (part === '*') {
      if (!Array.isArray(current) && !isRecord(current)) return []
      return Object.keys(current).flatMap(key => expand((current as Record<string, unknown>)[key], index + 1, `${path}/${escapePointer(key)}`))
    }
    const child = Array.isArray(current) ? current[Number(part)] : isRecord(current) ? current[part] : undefined
    return expand(child, index + 1, `${path}/${escapePointer(part)}`)
  }
  return expand(config, 0, '/config')
}

function deletePath(config: WorkflowNodeConfig, path: string) {
  const parent = valueAtPath(config, path.slice(0, path.lastIndexOf('/')))
  const parts = pointerParts(path)
  const key = parts?.[parts.length - 1]
  if (key !== undefined && isRecord(parent)) delete parent[key]
}

function valueAtPath(config: WorkflowNodeConfig, path: string): unknown {
  if (path === '/config') return config
  const parts = pointerParts(path)
  if (!parts) return undefined
  let current: unknown = config
  for (const part of parts) {
    if (Array.isArray(current)) current = current[Number(part)]
    else if (isRecord(current)) current = current[part]
    else return undefined
  }
  return current
}

function setPath(config: WorkflowNodeConfig, path: string, value: unknown) {
  const parts = pointerParts(path)
  if (!parts?.length) throw new Error('Selector config path is invalid')
  let current: Record<string, unknown> | unknown[] = config
  parts.forEach((part, index) => {
    const last = index === parts.length - 1
    const nextIsIndex = /^\d+$/.test(parts[index + 1] || '')
    if (Array.isArray(current)) {
      const itemIndex = Number(part)
      if (!Number.isInteger(itemIndex) || itemIndex < 0) throw new Error('Selector config array path is invalid')
      while (current.length <= itemIndex) current.push(nextIsIndex ? [] : {})
      if (last) current[itemIndex] = value
      else {
        if (!isRecord(current[itemIndex]) && !Array.isArray(current[itemIndex])) current[itemIndex] = nextIsIndex ? [] : {}
        current = current[itemIndex] as Record<string, unknown> | unknown[]
      }
      return
    }
    if (last) current[part] = value
    else {
      if (!isRecord(current[part]) && !Array.isArray(current[part])) current[part] = nextIsIndex ? [] : {}
      current = current[part] as Record<string, unknown> | unknown[]
    }
  })
}

function pointerParts(path: string): string[] | null {
  if (!path.startsWith('/config/')) return null
  try {
    return path.slice('/config/'.length).split('/').map(unescapePointer)
  } catch {
    return null
  }
}

function escapePointer(value: string): string {
  return value.replace(/~/g, '~0').replace(/\//g, '~1')
}

function unescapePointer(value: string): string {
  if (/~(?:[^01]|$)/.test(value)) throw new Error('Invalid JSON pointer')
  return value.replace(/~1/g, '/').replace(/~0/g, '~')
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return Boolean(value && typeof value === 'object' && !Array.isArray(value))
}
