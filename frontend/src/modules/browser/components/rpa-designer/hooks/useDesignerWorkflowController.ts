import { useEffect, useMemo, useState, type Dispatch, type SetStateAction } from 'react'
import {
  createRpaWorkflow,
  deleteRpaDesignerWorkflowVersion,
  deleteRpaWorkflow,
  getRpaDesignerSettings,
  listRpaDesignerWorkflowVersions,
  listRpaWorkflows,
  restoreRpaDesignerWorkflowVersion,
  saveRpaDesignerWorkflowVersion,
  updateRpaWorkflow,
  type ProtoRpaDesignerWorkflowVersionItem,
  type ProtoRpaWorkflow,
  type ProtoRpaWorkflowInput,
} from '../../../../../shared/backend/client'
import { toast } from '../../../../../shared/components'
import { errorToMessage } from '../model/errors'
import type { WorkflowDefinition } from '../model/types'
import { parseWorkflowDefinition } from '../model/workflowDefinition'
import { formatDesignerDateTime } from '../logs/runModel'
import {
  designerSettingsDefaults,
  normalizeDesignerSettingsForm,
  type DesignerSettingsForm,
} from '../settings/settingsModel'
import { upsertRpaWorkflow } from '../workflow/workflowTransferModel'
import type { SaveStatus } from './useWorkflowDefinitionHistory'

type Options = {
  routeWorkflowId: string
  definition: WorkflowDefinition
  stringifyDefinition: (definition: WorkflowDefinition) => string
  setSaveStatus: Dispatch<SetStateAction<SaveStatus>>
  setActionBusy: Dispatch<SetStateAction<string>>
  onActiveWorkflowDeleted: () => void
  onDefinitionRestored: (definition: WorkflowDefinition) => void
}

export function useDesignerWorkflowController({
  routeWorkflowId,
  definition,
  stringifyDefinition,
  setSaveStatus,
  setActionBusy,
  onActiveWorkflowDeleted,
  onDefinitionRestored,
}: Options) {
  const [workflows, setWorkflows] = useState<ProtoRpaWorkflow[]>([])
  const [workflowsLoading, setWorkflowsLoading] = useState(true)
  const [designerSettings, setDesignerSettings] = useState<DesignerSettingsForm>(designerSettingsDefaults)
  const [workflowVersions, setWorkflowVersions] = useState<ProtoRpaDesignerWorkflowVersionItem[]>([])
  const [workflowVersionsLoading, setWorkflowVersionsLoading] = useState(false)
  const activeWorkflow = useMemo(
    () => workflows.find(item => item.workflowId === routeWorkflowId) || null,
    [routeWorkflowId, workflows],
  )

  async function loadWorkflows(showToast = false) {
    setWorkflowsLoading(true)
    try {
      const nextWorkflows = await listRpaWorkflows()
      setWorkflows(nextWorkflows)
      if (showToast) toast.success('工作流列表已刷新')
    } catch (error) {
      toast.error(errorToMessage(error, '加载工作流列表失败'))
    } finally {
      setWorkflowsLoading(false)
    }
  }

  useEffect(() => {
    void loadWorkflows()
  }, [])

  async function loadSettings(targetWorkflowId = activeWorkflow?.workflowId || '', showToast = false) {
    if (!targetWorkflowId) {
      setDesignerSettings(designerSettingsDefaults)
      return
    }
    try {
      const next = await getRpaDesignerSettings(targetWorkflowId)
      setDesignerSettings(normalizeDesignerSettingsForm(next.settings))
      if (showToast) toast.success('Designer 设置已刷新')
    } catch (error) {
      toast.error(errorToMessage(error, '加载 Designer 设置失败'))
    }
  }

  async function loadWorkflowVersions(targetWorkflowId = activeWorkflow?.workflowId || '', showToast = false) {
    if (!targetWorkflowId) {
      setWorkflowVersions([])
      return
    }
    setWorkflowVersionsLoading(true)
    try {
      const versions = await listRpaDesignerWorkflowVersions(targetWorkflowId, 20)
      setWorkflowVersions(versions)
      if (showToast) toast.success('工作流版本已刷新')
    } catch (error) {
      toast.error(errorToMessage(error, '加载工作流版本失败'))
    } finally {
      setWorkflowVersionsLoading(false)
    }
  }

  function resetDetails() {
    setDesignerSettings(designerSettingsDefaults)
    setWorkflowVersions([])
    setWorkflowVersionsLoading(false)
  }

  function addCreatedWorkflow(workflow: ProtoRpaWorkflow) {
    setWorkflows(current => [workflow, ...current.filter(item => item.workflowId !== workflow.workflowId)])
  }

  async function saveWorkflow(nextInput?: Partial<ProtoRpaWorkflowInput>, options: { successMessage?: string } = {}) {
    if (!activeWorkflow) {
      toast.warning('请先创建或打开一个工作流')
      return
    }
    setSaveStatus('saving')
    setActionBusy('save')
    try {
      const updated = await updateRpaWorkflow(activeWorkflow.workflowId, {
        name: nextInput?.name ?? activeWorkflow.name,
        remark: nextInput?.remark ?? activeWorkflow.remark,
        definitionJson: nextInput?.definitionJson ?? stringifyDefinition(definition),
        expectedRevision: activeWorkflow.revision,
      })
      if (updated) {
        setWorkflows(current => current.map(item => item.workflowId === updated.workflowId ? updated : item))
        setSaveStatus('saved')
        toast.success(options.successMessage || '工作流已保存')
      }
    } catch (error) {
      setSaveStatus('dirty')
      toast.error(errorToMessage(error, '保存工作流失败'))
    } finally {
      setActionBusy('')
    }
  }

  async function saveWorkflowVersion(status: 'draft' | 'published') {
    if (!activeWorkflow) {
      toast.warning('请先创建或打开一个工作流')
      return
    }
    const definitionJson = stringifyDefinition(definition)
    const nowText = formatDesignerDateTime(new Date().toISOString())
    setActionBusy(status === 'published' ? 'workflow-version:publish' : 'workflow-version:draft')
    try {
      if (status === 'published') {
        const updated = await updateRpaWorkflow(activeWorkflow.workflowId, {
          name: activeWorkflow.name,
          remark: activeWorkflow.remark,
          definitionJson,
        })
        if (updated) {
          setWorkflows(current => current.map(item => item.workflowId === updated.workflowId ? updated : item))
          setSaveStatus('saved')
        }
      }
      const version = await saveRpaDesignerWorkflowVersion({
        workflowId: activeWorkflow.workflowId,
        name: status === 'published' ? `发布版本 ${nowText}` : `草稿版本 ${nowText}`,
        remark: activeWorkflow.remark,
        status,
        definitionJson,
      })
      setWorkflowVersions(current => [version, ...current.filter(item => item.versionId !== version.versionId)].slice(0, 20))
      toast.success(status === 'published' ? '工作流已发布为版本快照' : '草稿版本已保存')
    } catch (error) {
      toast.error(errorToMessage(error, status === 'published' ? '发布工作流版本失败' : '保存草稿版本失败'))
    } finally {
      setActionBusy('')
    }
  }

  async function restoreWorkflowVersion(version: ProtoRpaDesignerWorkflowVersionItem) {
    if (!activeWorkflow) return
    if (!window.confirm(`确定回滚到「${version.name || `v${version.versionNo}`}」吗？当前画布会被该版本的 definition 覆盖，并自动生成一条回滚版本记录。`)) return
    setActionBusy(`workflow-version:restore:${version.versionId}`)
    try {
      const result = await restoreRpaDesignerWorkflowVersion(activeWorkflow.workflowId, version.versionId)
      if (result.workflow) {
        const restoredWorkflow: ProtoRpaWorkflow = {
          workflowId: result.workflow.workflowId,
          name: result.workflow.name,
          remark: result.workflow.remark,
          definitionJson: result.workflow.definitionJson,
          createdAt: result.workflow.createdAt,
          updatedAt: result.workflow.updatedAt,
          revision: result.workflow.revision,
        }
        setWorkflows(current => upsertRpaWorkflow(current, restoredWorkflow))
        onDefinitionRestored(parseWorkflowDefinition(restoredWorkflow.definitionJson))
      }
      if (result.version) {
        setWorkflowVersions(current => [result.version as ProtoRpaDesignerWorkflowVersionItem, ...current.filter(item => item.versionId !== result.version?.versionId)].slice(0, 20))
      }
      await loadWorkflowVersions(activeWorkflow.workflowId)
      toast.success('工作流已回滚到所选版本')
    } catch (error) {
      toast.error(errorToMessage(error, '回滚工作流版本失败'))
    } finally {
      setActionBusy('')
    }
  }

  async function copyWorkflowVersion(version: ProtoRpaDesignerWorkflowVersionItem) {
    if (!activeWorkflow) return
    setActionBusy(`workflow-version:copy:${version.versionId}`)
    try {
      const created = await createRpaWorkflow({
        name: `${activeWorkflow.name} ${version.name || `v${version.versionNo}`} 副本`,
        remark: version.remark || activeWorkflow.remark,
        definitionJson: version.definitionJson,
      })
      if (created) {
        setWorkflows(current => [created, ...current])
        toast.success('已从版本复制为新工作流')
      }
    } catch (error) {
      toast.error(errorToMessage(error, '复制工作流版本失败'))
    } finally {
      setActionBusy('')
    }
  }

  async function deleteWorkflowVersion(version: ProtoRpaDesignerWorkflowVersionItem) {
    if (!window.confirm(`确定删除版本「${version.name || `v${version.versionNo}`}」吗？`)) return
    setActionBusy(`workflow-version:delete:${version.versionId}`)
    try {
      const ok = await deleteRpaDesignerWorkflowVersion(version.versionId)
      if (ok) {
        setWorkflowVersions(current => current.filter(item => item.versionId !== version.versionId))
        toast.success('工作流版本已删除')
      }
    } catch (error) {
      toast.error(errorToMessage(error, '删除工作流版本失败'))
    } finally {
      setActionBusy('')
    }
  }

  async function duplicateWorkflow(workflow: ProtoRpaWorkflow) {
    setActionBusy(`duplicate:${workflow.workflowId}`)
    try {
      const created = await createRpaWorkflow({
        name: `${workflow.name} 副本`,
        remark: workflow.remark,
        definitionJson: workflow.definitionJson,
      })
      if (created) {
        setWorkflows(current => [created, ...current])
        toast.success('工作流已复制')
      }
    } catch (error) {
      toast.error(errorToMessage(error, '复制工作流失败'))
    } finally {
      setActionBusy('')
    }
  }

  async function deleteWorkflow(workflow: ProtoRpaWorkflow) {
    setActionBusy(`delete:${workflow.workflowId}`)
    try {
      const ok = await deleteRpaWorkflow(workflow.workflowId)
      if (ok) {
        setWorkflows(current => current.filter(item => item.workflowId !== workflow.workflowId))
        if (routeWorkflowId === workflow.workflowId) onActiveWorkflowDeleted()
        toast.success('工作流已删除')
      }
    } catch (error) {
      toast.error(errorToMessage(error, '删除工作流失败'))
    } finally {
      setActionBusy('')
    }
  }

  return {
    workflows,
    setWorkflows,
    activeWorkflow,
    workflowsLoading,
    designerSettings,
    setDesignerSettings,
    workflowVersions,
    workflowVersionsLoading,
    loadWorkflows,
    loadSettings,
    loadWorkflowVersions,
    resetDetails,
    addCreatedWorkflow,
    saveWorkflow,
    saveWorkflowVersion,
    restoreWorkflowVersion,
    copyWorkflowVersion,
    deleteWorkflowVersion,
    duplicateWorkflow,
    deleteWorkflow,
  }
}
