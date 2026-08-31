import type { Dispatch, SetStateAction } from 'react'
import {
  createRpaWorkflow,
  getRpaDesignerSettings,
  getRpaDesignerStorageSnapshot,
  listRpaDesignerPackages,
  listRpaDesignerPlans,
  listRpaDesignerWorkflowVersions,
  saveRpaDesignerPackage,
  saveRpaDesignerPlan,
  saveRpaDesignerSettings,
  saveRpaDesignerStorageSnapshot,
  saveRpaDesignerWorkflowVersion,
  updateRpaWorkflow,
  type ProtoRpaDesignerPackage,
  type ProtoRpaWorkflow,
} from '../../../../../shared/backend/client'
import { toast } from '../../../../../shared/components'
import { downloadJsonFile, sanitizeFileSegment } from '../model/download'
import { errorToMessage } from '../model/errors'
import { blockTemplateFor } from '../model/nodeCatalog'
import type { WorkflowDefinition } from '../model/types'
import {
  isKnownBlockType,
  normalizeNodeConfigForType,
  parseWorkflowDefinition,
  stringifyWorkflowDefinition,
} from '../model/workflowDefinition'
import {
  definitionJsonWithDesignerPackageMeta,
  designerPackageMetaFromDefinition,
  normalizeDesignerPackageImportItem,
  normalizeDesignerPackageType,
  uniqueDesignerPackageName,
} from '../packages/packageModel'
import type { DesignerPackageImportItem } from '../packages/types'
import { uniqueDesignerPlanName } from '../plans/planModel'
import type { DesignerSettingsForm } from '../settings/settingsModel'
import { normalizeStorageImportPayload } from '../storage/storageModel'
import type { DesignerBundleImportItem } from '../workflow/types'
import { createWorkflowTransferModel, upsertRpaWorkflow } from '../workflow/workflowTransferModel'

const {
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
} = createWorkflowTransferModel({
  blockTemplateFor,
  designerPackageMetaFromDefinition,
  isKnownBlockType,
  normalizeDesignerPackageImportItem,
  normalizeDesignerPackageType,
  normalizeNodeConfigForType,
  parseWorkflowDefinition,
  stringifyWorkflowDefinition,
})

type Options = {
  workflows: ProtoRpaWorkflow[]
  setWorkflows: Dispatch<SetStateAction<ProtoRpaWorkflow[]>>
  activeWorkflow: ProtoRpaWorkflow | null
  definition: WorkflowDefinition
  designerSettings: DesignerSettingsForm
  setActionBusy: Dispatch<SetStateAction<string>>
  onOpenWorkflow: (workflowId: string) => void
}

type BundleReferenceMaps = {
  workflowIds: Record<string, string>
  packageIds: Record<string, string>
  versionIds: Record<string, string>
}

type BundleImportTarget = {
  source: DesignerBundleImportItem
  workflow: ProtoRpaWorkflow
  packagePairs: Array<{ source: DesignerPackageImportItem; saved: ProtoRpaDesignerPackage }>
}

async function createBundleImportTargets(
  importedItems: DesignerBundleImportItem[],
  workflows: ProtoRpaWorkflow[],
  conflictMode: 'uniquify' | 'overwrite' | 'skip',
  maps: BundleReferenceMaps,
): Promise<{ targets: BundleImportTarget[]; skippedCount: number }> {
  const names = new Set(workflows.map(item => item.name.trim()).filter(Boolean))
  const targets: BundleImportTarget[] = []
  let skippedCount = 0
  for (const item of importedItems) {
    const existing = workflows.find(workflow => workflow.name.trim() === item.name.trim()) || null
    if (existing && conflictMode === 'skip') {
      skippedCount += 1
      continue
    }
    const initialDefinitionJson = remapDesignerJsonReferences(item.definitionJson, maps.workflowIds, maps.packageIds)
    let saved: ProtoRpaWorkflow | null
    if (existing && conflictMode === 'overwrite') {
      saved = await updateRpaWorkflow(existing.workflowId, { name: existing.name, remark: item.remark, definitionJson: initialDefinitionJson })
    } else {
      const name = names.has(item.name) ? uniqueDesignerWorkflowName(item.name, names) : item.name
      names.add(name)
      saved = await createRpaWorkflow({ name, remark: item.remark, definitionJson: initialDefinitionJson })
    }
    if (!saved) continue
    if (item.sourceWorkflowId) maps.workflowIds[item.sourceWorkflowId] = saved.workflowId
    targets.push({ source: item, workflow: saved, packagePairs: [] })
  }
  return { targets, skippedCount }
}

async function importBundlePackages(target: BundleImportTarget, maps: BundleReferenceMaps) {
  const existingPackages = await listRpaDesignerPackages(target.workflow.workflowId).catch(() => [])
  const packageNames = new Set(existingPackages.map(item => item.name.trim()).filter(Boolean))
  for (const pkg of target.source.packages) {
    const name = uniqueDesignerPackageName(pkg.name, packageNames)
    packageNames.add(name)
    const saved = await saveRpaDesignerPackage({
      workflowId: target.workflow.workflowId,
      name,
      description: pkg.description,
      packageType: pkg.packageType,
      definitionJson: definitionJsonWithDesignerPackageMeta(
        remapDesignerJsonReferences(pkg.definitionJson, maps.workflowIds, maps.packageIds),
        pkg.packageMeta,
        parseWorkflowDefinition,
      ),
    })
    if (pkg.sourcePackageId) maps.packageIds[pkg.sourcePackageId] = saved.packageId
    target.packagePairs.push({ source: pkg, saved })
  }
}

async function persistBundlePackages(target: BundleImportTarget, maps: BundleReferenceMaps) {
  for (const pair of target.packagePairs) {
    await saveRpaDesignerPackage({
      packageId: pair.saved.packageId,
      workflowId: pair.saved.workflowId,
      name: pair.saved.name,
      description: pair.saved.description,
      packageType: normalizeDesignerPackageType(pair.saved.packageType),
      definitionJson: definitionJsonWithDesignerPackageMeta(
        remapDesignerJsonReferences(pair.source.definitionJson, maps.workflowIds, maps.packageIds),
        pair.source.packageMeta,
        parseWorkflowDefinition,
      ),
    })
  }
}

async function importBundlePlans(target: BundleImportTarget, maps: BundleReferenceMaps) {
  const existingPlans = await listRpaDesignerPlans(target.workflow.workflowId).catch(() => [])
  const planNames = new Set(existingPlans.map(item => item.name.trim()).filter(Boolean))
  for (const plan of target.source.plans) {
    const name = uniqueDesignerPlanName(plan.name, planNames)
    planNames.add(name)
    await saveRpaDesignerPlan({
      workflowId: target.workflow.workflowId,
      name,
      description: plan.description,
      planStatus: plan.planStatus,
      triggerType: plan.triggerType,
      trigger: remapDesignerValueReferences(plan.trigger, maps.workflowIds, maps.packageIds) as Record<string, unknown>,
    })
  }
}

async function importBundleVersions(target: BundleImportTarget, maps: BundleReferenceMaps): Promise<number> {
  let importedCount = 0
  const orderedVersions = [...target.source.versions].sort(compareDesignerWorkflowVersionImportItems)
  for (const version of orderedVersions) {
    const remappedSourceVersionId = remapDesignerReferenceString(version.sourceOriginVersionId || '', maps.versionIds, {})
    const saved = await saveRpaDesignerWorkflowVersion({
      workflowId: target.workflow.workflowId,
      name: designerWorkflowVersionImportName(version),
      remark: version.remark,
      status: normalizeDesignerWorkflowVersionStatus(version.status),
      definitionJson: remapDesignerJsonReferences(version.definitionJson, maps.workflowIds, maps.packageIds),
      sourceVersionId: remappedSourceVersionId || version.sourceOriginVersionId,
    })
    if (version.sourceVersionId) maps.versionIds[version.sourceVersionId] = saved.versionId
    importedCount += 1
  }
  return importedCount
}

async function persistBundleTarget(target: BundleImportTarget, maps: BundleReferenceMaps) {
  const definitionJson = remapDesignerJsonReferences(target.source.definitionJson, maps.workflowIds, maps.packageIds)
  const workflow = await updateRpaWorkflow(target.workflow.workflowId, {
    name: target.workflow.name,
    remark: target.source.remark,
    definitionJson,
  }) || { ...target.workflow, definitionJson }
  await persistBundlePackages(target, maps)
  await importBundlePlans(target, maps)
  if (target.source.storage) {
    await saveRpaDesignerStorageSnapshot(
      target.workflow.workflowId,
      normalizeStorageImportPayload(remapDesignerValueReferences(target.source.storage, maps.workflowIds, maps.packageIds) as Record<string, unknown>),
      'import',
    )
  }
  if (target.source.settings) {
    await saveRpaDesignerSettings(
      target.workflow.workflowId,
      remapDesignerValueReferences(target.source.settings, maps.workflowIds, maps.packageIds) as Record<string, unknown>,
    )
  }
  return { workflow, importedVersionCount: await importBundleVersions(target, maps) }
}

export function useDesignerWorkflowTransfer({
  workflows,
  setWorkflows,
  activeWorkflow,
  definition,
  designerSettings,
  setActionBusy,
  onOpenWorkflow,
}: Options) {
  function workflowForExport(workflow: ProtoRpaWorkflow): ProtoRpaWorkflow {
    if (activeWorkflow?.workflowId !== workflow.workflowId) return workflow
    return {
      ...workflow,
      definitionJson: stringifyWorkflowDefinition(definition),
      updatedAt: new Date().toISOString(),
    }
  }

  function exportWorkflow(workflow: ProtoRpaWorkflow) {
    try {
      const item = workflowForExport(workflow)
      downloadJsonFile(`trace-rpa-workflow-${sanitizeFileSegment(item.name || item.workflowId)}.json`, designerWorkflowExportPayload([item], 'trace-rpa-designer-workflow'))
      toast.success('工作流 JSON 已导出')
    } catch (error) {
      toast.error(errorToMessage(error, '导出工作流失败'))
    }
  }

  function exportAllWorkflows() {
    if (workflows.length === 0) {
      toast.warning('暂无可导出的工作流')
      return
    }
    try {
      downloadJsonFile('trace-rpa-workflows.json', designerWorkflowExportPayload(workflows.map(workflowForExport), 'trace-rpa-designer-workflows'))
      toast.success('工作流列表 JSON 已导出')
    } catch (error) {
      toast.error(errorToMessage(error, '导出工作流列表失败'))
    }
  }

  async function exportDesignerBundle() {
    if (workflows.length === 0) {
      toast.warning('暂无可导出的工作流')
      return
    }
    setActionBusy('workflow-bundle-export')
    try {
      const items = await Promise.all(workflows.map(async workflow => {
        const item = workflowForExport(workflow)
        const [packages, plans, storage, settings, versions] = await Promise.all([
          listRpaDesignerPackages(item.workflowId),
          listRpaDesignerPlans(item.workflowId),
          getRpaDesignerStorageSnapshot(item.workflowId),
          getRpaDesignerSettings(item.workflowId),
          listRpaDesignerWorkflowVersions(item.workflowId, 200),
        ])
        return designerBundleWorkflowExportRecord(item, packages, plans, storage, settings, versions)
      }))
      downloadJsonFile('trace-rpa-designer-bundle.json', designerBundleExportPayload(items))
      toast.success(`已导出 ${items.length} 个工作流的整包`)
    } catch (error) {
      toast.error(errorToMessage(error, '导出 Trace RPA 整包失败'))
    } finally {
      setActionBusy('')
    }
  }

  async function importWorkflowsFile(file: File) {
    setActionBusy('workflow-import')
    try {
      const parsed = JSON.parse(await file.text()) as unknown
      const importedItems = designerWorkflowsFromImportFile(parsed)
      if (importedItems.length === 0) {
        toast.warning('导入文件中没有可用工作流')
        return
      }
      const conflictMode = normalizeWorkflowImportConflictMode(designerSettings.importConflictMode)
      const names = new Set(workflows.map(item => item.name.trim()).filter(Boolean))
      const savedWorkflows: ProtoRpaWorkflow[] = []
      let skippedCount = 0
      for (const item of importedItems) {
        const existing = workflows.find(workflow => workflow.name.trim() === item.name.trim()) || null
        if (existing && conflictMode === 'skip') {
          skippedCount += 1
          continue
        }
        if (existing && conflictMode === 'overwrite') {
          const updated = await updateRpaWorkflow(existing.workflowId, {
            name: existing.name,
            remark: item.remark,
            definitionJson: item.definitionJson,
          })
          if (updated) savedWorkflows.push(updated)
          continue
        }
        const name = names.has(item.name) ? uniqueDesignerWorkflowName(item.name, names) : item.name
        names.add(name)
        const created = await createRpaWorkflow({
          name,
          remark: item.remark,
          definitionJson: item.definitionJson,
        })
        if (created) savedWorkflows.push(created)
      }
      setWorkflows(current => savedWorkflows.reduce((next, item) => upsertRpaWorkflow(next, item), current))
      if (savedWorkflows[0]) onOpenWorkflow(savedWorkflows[0].workflowId)
      const skippedText = skippedCount > 0 ? `，跳过 ${skippedCount} 个同名工作流` : ''
      toast.success(savedWorkflows.length > 0 ? `已导入 ${savedWorkflows.length} 个工作流${skippedText}` : `没有导入新的工作流${skippedText}`)
    } catch (error) {
      toast.error(errorToMessage(error, '导入工作流失败'))
    } finally {
      setActionBusy('')
    }
  }

  async function importDesignerBundleFile(file: File) {
    setActionBusy('workflow-bundle-import')
    try {
      const parsed = JSON.parse(await file.text()) as unknown
      const importedItems = designerBundleFromImportFile(parsed)
      if (importedItems.length === 0) {
        toast.warning('整包文件中没有可用工作流')
        return
      }
      const conflictMode = normalizeWorkflowImportConflictMode(designerSettings.importConflictMode)
      const maps: BundleReferenceMaps = { workflowIds: {}, packageIds: {}, versionIds: {} }
      const { targets, skippedCount } = await createBundleImportTargets(importedItems, workflows, conflictMode, maps)
      let importedVersionCount = 0
      for (const target of targets) await importBundlePackages(target, maps)
      const savedWorkflows: ProtoRpaWorkflow[] = []
      for (const target of targets) {
        const persisted = await persistBundleTarget(target, maps)
        savedWorkflows.push(persisted.workflow)
        importedVersionCount += persisted.importedVersionCount
      }

      setWorkflows(current => savedWorkflows.reduce((next, item) => upsertRpaWorkflow(next, item), current))
      if (savedWorkflows[0]) onOpenWorkflow(savedWorkflows[0].workflowId)
      const skippedText = skippedCount > 0 ? `，跳过 ${skippedCount} 个同名工作流` : ''
      const versionText = importedVersionCount > 0 ? `，版本 ${importedVersionCount} 条` : ''
      toast.success(savedWorkflows.length > 0 ? `已导入 ${savedWorkflows.length} 个工作流整包${versionText}${skippedText}` : `没有导入新的整包内容${skippedText}`)
    } catch (error) {
      toast.error(errorToMessage(error, '导入 Trace RPA 整包失败'))
    } finally {
      setActionBusy('')
    }
  }

  return {
    exportWorkflow,
    exportAllWorkflows,
    exportDesignerBundle,
    importWorkflowsFile,
    importDesignerBundleFile,
  }
}
