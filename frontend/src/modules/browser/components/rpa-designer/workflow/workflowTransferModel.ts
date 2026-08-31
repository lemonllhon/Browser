import type {
  ProtoRpaDesignerPackage,
  ProtoRpaDesignerPlan,
  ProtoRpaDesignerSettings,
  ProtoRpaDesignerStorageSnapshot,
  ProtoRpaDesignerWorkflowVersionItem,
  ProtoRpaWorkflow,
} from '../../../../../shared/backend/client'
import { cloneConfig, numberFromUnknown, recordFromUnknown, stringFromUnknown, arrayFromUnknown } from '../model/configValue'
import { importConflictModeOptions } from '../model/options'
import type { WorkflowDefinition } from '../model/types'
import type { DesignerPackageImportItem, DesignerPackageMeta, DesignerPackageType } from '../packages/types'
import { normalizeDesignerPlanImportItem, normalizeDesignerPlanStatus } from '../plans/planModel'
import { normalizeDesignerPlanTriggerType } from '../plans/planSupport'
import { normalizeStorageImportPayload } from '../storage/storageModel'
import {
  hasDesignerWorkflowDefinition,
  isAutomaWorkflowRecord,
  normalizeAutomaWorkflowImportItem,
  type AutomaImportDependencies,
} from './automaImport'
import type { DesignerBundleImportItem, DesignerWorkflowImportItem, DesignerWorkflowVersionImportItem } from './types'

export type WorkflowTransferModelDependencies = AutomaImportDependencies & {
  parseWorkflowDefinition: (value: string) => WorkflowDefinition
  designerPackageMetaFromDefinition: (definitionJson: string) => DesignerPackageMeta
  normalizeDesignerPackageImportItem: (value: unknown) => DesignerPackageImportItem
  normalizeDesignerPackageType: (value: string) => DesignerPackageType
}

export function upsertRpaWorkflow(workflows: ProtoRpaWorkflow[], next: ProtoRpaWorkflow): ProtoRpaWorkflow[] {
  const merged = [next, ...workflows.filter(item => item.workflowId !== next.workflowId)]
  return merged.sort((left, right) => new Date(right.updatedAt || right.createdAt).getTime() - new Date(left.updatedAt || left.createdAt).getTime())
}

export function createWorkflowTransferModel(dependencies: WorkflowTransferModelDependencies) {
const {
  designerPackageMetaFromDefinition,
  normalizeDesignerPackageImportItem,
  normalizeDesignerPackageType,
  parseWorkflowDefinition,
  stringifyWorkflowDefinition,
} = dependencies

function designerWorkflowExportPayload(workflows: ProtoRpaWorkflow[], kind: 'trace-rpa-designer-workflow' | 'trace-rpa-designer-workflows') {
  const items = workflows.map(item => ({
    workflowId: item.workflowId,
    name: item.name,
    remark: item.remark,
    definitionJson: item.definitionJson,
    definition: parseWorkflowDefinition(item.definitionJson),
    createdAt: item.createdAt,
    updatedAt: item.updatedAt,
  }))
  const base = {
    schemaVersion: 1,
    kind,
    exportedAt: new Date().toISOString(),
  }
  return kind === 'trace-rpa-designer-workflow'
    ? { ...base, workflow: items[0] || null }
    : { ...base, workflows: items }
}

function designerBundleExportPayload(items: ReturnType<typeof designerBundleWorkflowExportRecord>[]) {
  return {
    schemaVersion: 1,
    kind: 'trace-rpa-designer-bundle',
    exportedAt: new Date().toISOString(),
    workflows: items,
    summary: {
      workflowCount: items.length,
      packageCount: items.reduce((total, item) => total + item.packages.length, 0),
      planCount: items.reduce((total, item) => total + item.plans.length, 0),
      versionCount: items.reduce((total, item) => total + item.versions.length, 0),
      storageCount: items.filter(item => item.storage).length,
      settingsCount: items.filter(item => item.settings).length,
    },
  }
}

function designerBundleWorkflowExportRecord(
  workflow: ProtoRpaWorkflow,
  packages: ProtoRpaDesignerPackage[],
  plans: ProtoRpaDesignerPlan[],
  storage: ProtoRpaDesignerStorageSnapshot,
  settings: ProtoRpaDesignerSettings,
  versions: ProtoRpaDesignerWorkflowVersionItem[],
) {
  return {
    workflow: designerWorkflowExportRecord(workflow),
    packages: packages.map(designerPackageExportRecord),
    plans: plans.map(designerPlanExportRecord),
    versions: versions.map(designerWorkflowVersionExportRecord),
    storage: designerStorageExportRecord(storage),
    settings: designerSettingsExportRecord(settings),
  }
}

function designerWorkflowExportRecord(item: ProtoRpaWorkflow) {
  return {
    workflowId: item.workflowId,
    name: item.name,
    remark: item.remark,
    definitionJson: item.definitionJson,
    definition: parseWorkflowDefinition(item.definitionJson),
    createdAt: item.createdAt,
    updatedAt: item.updatedAt,
  }
}

function designerPackageExportRecord(item: ProtoRpaDesignerPackage) {
  return {
    packageId: item.packageId,
    workflowId: item.workflowId,
    name: item.name,
    description: item.description,
    packageType: normalizeDesignerPackageType(item.packageType),
    packageMeta: designerPackageMetaFromDefinition(item.definitionJson),
    definitionJson: item.definitionJson,
    nodeCount: item.nodeCount,
    edgeCount: item.edgeCount,
    createdAt: item.createdAt,
    updatedAt: item.updatedAt,
  }
}

function designerPlanExportRecord(item: ProtoRpaDesignerPlan) {
  return {
    planId: item.planId,
    workflowId: item.workflowId,
    name: item.name,
    description: item.description,
    planStatus: normalizeDesignerPlanStatus(item.planStatus),
    triggerType: normalizeDesignerPlanTriggerType(item.triggerType),
    trigger: cloneConfig(item.trigger || {}),
    triggerJson: item.triggerJson,
    previewText: item.previewText,
    createdAt: item.createdAt,
    updatedAt: item.updatedAt,
  }
}

function designerWorkflowVersionExportRecord(item: ProtoRpaDesignerWorkflowVersionItem) {
  return {
    versionId: item.versionId,
    workflowId: item.workflowId,
    versionNo: item.versionNo,
    name: item.name,
    remark: item.remark,
    status: normalizeDesignerWorkflowVersionStatus(item.status),
    definitionJson: item.definitionJson,
    definition: parseWorkflowDefinition(item.definitionJson),
    sourceVersionId: item.sourceVersionId,
    nodeCount: item.nodeCount,
    edgeCount: item.edgeCount,
    definitionSize: item.definitionSize,
    createdAt: item.createdAt,
  }
}

function designerStorageExportRecord(item: ProtoRpaDesignerStorageSnapshot) {
  return {
    workflowId: item.workflowId,
    storage: cloneConfig(item.storage || {}),
    updatedRunId: item.updatedRunId,
    updatedAt: item.updatedAt,
  }
}

function designerSettingsExportRecord(item: ProtoRpaDesignerSettings) {
  return {
    workflowId: item.workflowId,
    settings: cloneConfig(item.settings || {}),
    updatedAt: item.updatedAt,
  }
}

function designerWorkflowsFromImportFile(value: unknown): DesignerWorkflowImportItem[] {
  if (Array.isArray(value)) return value.flatMap(normalizeDesignerWorkflowImportItems)
  const root = recordFromUnknown(value)
  if (Object.keys(root).length === 0) throw new Error('导入文件必须是 JSON 对象或工作流数组')
  if (root.workflows !== undefined) {
    const workflowRecords = workflowImportRecordsFromUnknown(root.workflows)
    if (workflowRecords.length > 0) return workflowRecords.flatMap(normalizeDesignerWorkflowImportItems)
  }
  const workflowRecord = root.workflow && typeof root.workflow === 'object' && !Array.isArray(root.workflow)
    ? root.workflow
    : root
  return normalizeDesignerWorkflowImportItems(workflowRecord)
}

function workflowImportRecordsFromUnknown(value: unknown): unknown[] {
  if (Array.isArray(value)) return value
  if (typeof value === 'string' && value.trim()) {
    try {
      return workflowImportRecordsFromUnknown(JSON.parse(value) as unknown)
    } catch {
      throw new Error('workflows 字段不是合法 JSON')
    }
  }
  const record = recordFromUnknown(value)
  if (Object.keys(record).length === 0) return []
  if (record.workflows !== undefined) return workflowImportRecordsFromUnknown(record.workflows)
  if (record.workflow && typeof record.workflow === 'object' && !Array.isArray(record.workflow)) return [record.workflow]
  if (hasDesignerWorkflowDefinition(record) || isAutomaWorkflowRecord(record)) return [record]
  return Object.values(record).filter(item => {
    const itemRecord = recordFromUnknown(item)
    return Object.keys(itemRecord).length > 0
  })
}

function designerBundleFromImportFile(value: unknown): DesignerBundleImportItem[] {
  const root = recordFromUnknown(value)
  if (Object.keys(root).length === 0) throw new Error('整包导入文件必须是 JSON 对象')
  const kind = stringFromUnknown(root.kind)
  if (kind && kind !== 'trace-rpa-designer-bundle') {
    throw new Error('请选择 Trace RPA Designer 整包 JSON')
  }
  const workflowRecords = Array.isArray(root.workflows)
    ? root.workflows
    : root.workflow
      ? [root]
      : []
  if (workflowRecords.length === 0) throw new Error('整包文件缺少 workflows')
  return workflowRecords.map(normalizeDesignerBundleImportItem)
}

function normalizeDesignerBundleImportItem(value: unknown): DesignerBundleImportItem {
  const record = recordFromUnknown(value)
  const workflowRecord = record.workflow && typeof record.workflow === 'object' && !Array.isArray(record.workflow)
    ? recordFromUnknown(record.workflow)
    : record
  const workflow = normalizeDesignerWorkflowImportItem(workflowRecord)
  const sourceWorkflowId = stringFromUnknown(workflowRecord.workflowId) || workflow.sourceWorkflowId || ''
  return {
    ...workflow,
    sourceWorkflowId,
    packages: arrayFromUnknown(record.packages).map(normalizeDesignerPackageImportItem),
    plans: arrayFromUnknown(record.plans).map(normalizeDesignerPlanImportItem),
    versions: arrayFromUnknown(record.versions).map(normalizeDesignerWorkflowVersionImportItem),
    storage: designerStorageFromBundleRecord(record.storage),
    settings: designerSettingsFromBundleRecord(record.settings),
  }
}

function designerStorageFromBundleRecord(value: unknown): Record<string, unknown> | null {
  const record = recordFromUnknown(value)
  if (Object.keys(record).length === 0) return null
  if (record.storage !== undefined) return normalizeStorageImportPayload(recordFromUnknown(record.storage))
  if (typeof record.storageJson === 'string' && record.storageJson.trim()) {
    try {
      return normalizeStorageImportPayload(recordFromUnknown(JSON.parse(record.storageJson)))
    } catch {
      throw new Error('整包中的 storageJson 不是合法 JSON')
    }
  }
  return normalizeStorageImportPayload(record)
}

function designerSettingsFromBundleRecord(value: unknown): Record<string, unknown> | null {
  const record = recordFromUnknown(value)
  if (Object.keys(record).length === 0) return null
  if (record.settings && typeof record.settings === 'object' && !Array.isArray(record.settings)) {
    return recordFromUnknown(record.settings)
  }
  if (typeof record.settingsJson === 'string' && record.settingsJson.trim()) {
    try {
      return recordFromUnknown(JSON.parse(record.settingsJson))
    } catch {
      throw new Error('整包中的 settingsJson 不是合法 JSON')
    }
  }
  return record
}

function normalizeDesignerWorkflowImportItems(value: unknown): DesignerWorkflowImportItem[] {
  const record = recordFromUnknown(value)
  const includedWorkflows = recordFromUnknown(record.includedWorkflows)
  const includedItems = Object.values(includedWorkflows).flatMap(normalizeDesignerWorkflowImportItems)
  return [...includedItems, normalizeDesignerWorkflowImportItem(record)]
}

function normalizeDesignerWorkflowImportItem(value: unknown): DesignerWorkflowImportItem {
  const record = recordFromUnknown(value)
  if (!hasDesignerWorkflowDefinition(record) && isAutomaWorkflowRecord(record)) {
    return normalizeAutomaWorkflowImportItem(record, dependencies)
  }
  return {
    sourceWorkflowId: stringFromUnknown(record.workflowId),
    name: stringFromUnknown(record.name) || stringFromUnknown(record.workflowName) || '导入工作流',
    remark: stringFromUnknown(record.remark) || stringFromUnknown(record.description),
    definitionJson: definitionJsonFromWorkflowImport(record),
  }
}

function definitionJsonFromWorkflowImport(record: Record<string, unknown>): string {
  if (typeof record.definitionJson === 'string' && record.definitionJson.trim()) {
    return normalizeDesignerWorkflowDefinitionJson(record.definitionJson)
  }
  const definition = record.definition || record.workflowDefinition
  if (definition && typeof definition === 'object' && !Array.isArray(definition)) {
    return normalizeDesignerWorkflowDefinitionJson(JSON.stringify(definition))
  }
  if (Array.isArray(record.nodes) && Array.isArray(record.edges) && (
    record.schemaVersion !== undefined ||
    record.variables !== undefined ||
    record.settings !== undefined
  )) {
    return normalizeDesignerWorkflowDefinitionJson(JSON.stringify(record))
  }
  throw new Error('导入工作流缺少 definitionJson 或 definition')
}

function normalizeDesignerWorkflowDefinitionJson(definitionJson: string): string {
  let parsed: unknown
  try {
    parsed = JSON.parse(definitionJson)
  } catch {
    throw new Error('导入工作流的 definitionJson 不是合法 JSON')
  }
  if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
    throw new Error('导入工作流的 definitionJson 必须是对象 JSON')
  }
  return stringifyWorkflowDefinition(parseWorkflowDefinition(JSON.stringify(parsed)))
}

function normalizeDesignerWorkflowVersionImportItem(value: unknown): DesignerWorkflowVersionImportItem {
  const record = recordFromUnknown(value)
  return {
    sourceVersionId: stringFromUnknown(record.versionId),
    workflowId: stringFromUnknown(record.workflowId),
    versionNo: numberFromUnknown(record.versionNo, 0),
    name: stringFromUnknown(record.name) || '导入版本',
    remark: stringFromUnknown(record.remark),
    status: normalizeDesignerWorkflowVersionStatus(stringFromUnknown(record.status)),
    definitionJson: definitionJsonFromWorkflowImport(record),
    sourceOriginVersionId: stringFromUnknown(record.sourceVersionId),
    createdAt: stringFromUnknown(record.createdAt),
  }
}

function compareDesignerWorkflowVersionImportItems(left: DesignerWorkflowVersionImportItem, right: DesignerWorkflowVersionImportItem): number {
  const byVersion = left.versionNo - right.versionNo
  if (byVersion !== 0) return byVersion
  return new Date(left.createdAt || 0).getTime() - new Date(right.createdAt || 0).getTime()
}

function designerWorkflowVersionImportName(version: DesignerWorkflowVersionImportItem): string {
  const name = version.name.trim()
  if (name) return name
  return version.versionNo > 0 ? `导入版本 v${version.versionNo}` : '导入版本'
}

function normalizeDesignerWorkflowVersionStatus(value: unknown): ProtoRpaDesignerWorkflowVersionItem['status'] {
  if (value === 'published' || value === 'restored') return value
  return 'draft'
}

function uniqueDesignerWorkflowName(baseName: string, usedNames: Set<string>): string {
  const base = baseName.trim() || '导入工作流'
  if (!usedNames.has(base)) return base
  const imported = `${base} 导入`
  if (!usedNames.has(imported)) return imported
  for (let index = 2; index < 1000; index += 1) {
    const candidate = `${imported} ${index}`
    if (!usedNames.has(candidate)) return candidate
  }
  return `${imported} ${Date.now()}`
}

function normalizeWorkflowImportConflictMode(value: string): 'uniquify' | 'overwrite' | 'skip' {
  return importConflictModeOptions.some(option => option.value === value) ? value as 'uniquify' | 'overwrite' | 'skip' : 'uniquify'
}

function remapDesignerJsonReferences(definitionJson: string, workflowIdMap: Record<string, string>, packageIdMap: Record<string, string>): string {
  try {
    const parsed = JSON.parse(definitionJson || '{}') as unknown
    return JSON.stringify(remapDesignerValueReferences(parsed, workflowIdMap, packageIdMap))
  } catch {
    return definitionJson
  }
}

function remapDesignerValueReferences(value: unknown, workflowIdMap: Record<string, string>, packageIdMap: Record<string, string>): unknown {
  if (typeof value === 'string') return remapDesignerReferenceString(value, workflowIdMap, packageIdMap)
  if (Array.isArray(value)) return value.map(item => remapDesignerValueReferences(item, workflowIdMap, packageIdMap))
  if (!value || typeof value !== 'object') return value
  const out: Record<string, unknown> = {}
  Object.entries(value as Record<string, unknown>).forEach(([key, item]) => {
    const nextKey = remapDesignerReferenceString(key, workflowIdMap, packageIdMap)
    out[nextKey] = remapDesignerValueReferences(item, workflowIdMap, packageIdMap)
  })
  return out
}

function remapDesignerReferenceString(value: string, workflowIdMap: Record<string, string>, packageIdMap: Record<string, string>): string {
  let next = value
  Object.entries({ ...workflowIdMap, ...packageIdMap }).forEach(([from, to]) => {
    if (!from || !to || from === to) return
    next = next.split(from).join(to)
  })
  return next
}

return {
  compareDesignerWorkflowVersionImportItems,
  designerBundleExportPayload,
  designerBundleFromImportFile,
  designerBundleWorkflowExportRecord,
  designerWorkflowExportPayload,
  designerWorkflowsFromImportFile,
  designerWorkflowVersionImportName,
  normalizeDesignerWorkflowVersionStatus,
  normalizeWorkflowImportConflictMode,
  remapDesignerJsonReferences,
  remapDesignerReferenceString,
  remapDesignerValueReferences,
  uniqueDesignerWorkflowName,
  upsertRpaWorkflow,
}
}
