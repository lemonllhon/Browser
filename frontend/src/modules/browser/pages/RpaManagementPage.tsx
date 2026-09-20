import { FormEvent, useEffect, useMemo, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import {
  AlertTriangle,
  Clock,
  ExternalLink,
  FileText,
  Layers,
  Pencil,
  Play,
  Plus,
  Power,
  PowerOff,
  RefreshCw,
  Search,
  Settings2,
  Trash2,
  Workflow,
} from 'lucide-react'
import { Badge, Button, Card, ConfirmModal, FormItem, Input, Modal, Select, Table, Textarea, toast } from '../../../shared/components'
import type { TableColumn } from '../../../shared/components/Table'
import {
  createRpaTask,
  deleteRpaTask as deleteRpaTaskById,
  getRpaDesignerRunHistory,
  getRpaSchedulerSnapshot,
  isProtoIpcAvailable,
  listRpaRuns,
  listRpaTasks,
  listRpaWorkflows,
  openRpaDesignerWindow as openRpaDesignerNativeWindow,
  runRpaTaskNow,
  saveRpaSchedulerPolicy,
  setRpaTaskEnabled,
  updateRpaTask,
  type ProtoRpaDesignerRunResult,
  type ProtoRpaDesignerStepLog,
  type ProtoRpaInstanceRunMode,
  type ProtoRpaIntervalUnit,
  type ProtoRpaRun,
  type ProtoRpaRunStatus,
  type ProtoRpaSchedulerPolicy,
  type ProtoRpaSchedulerSnapshot,
  type ProtoRpaSchedulerTargetState,
  type ProtoRpaTask,
  type ProtoRpaTaskInput,
  type ProtoRpaTaskType,
  type ProtoRpaWorkflow,
} from '../../../shared/backend/client'
import { listRpaInstanceTemplates, taskInstanceTemplateIds, withTaskInstanceTemplates, type RpaInstanceTemplate } from '../../../shared/ipc/rpaInstanceTemplates'
import { InstanceTemplatePicker } from '../components/InstanceTemplatePicker'
import type { BrowserProfile } from '../types'
import { refreshBrowserSharedData, useBrowserSharedData } from '../stores/browserSharedDataStore'

type RpaTaskType = ProtoRpaTaskType
type RpaDisplayStatus = 'pending' | 'executed' | 'disabled'
type RpaInstanceRunMode = ProtoRpaInstanceRunMode
type RpaIntervalUnit = ProtoRpaIntervalUnit

type RpaWorkflowOption = ProtoRpaWorkflow
type RpaTask = ProtoRpaTask

type RpaTaskForm = {
  taskName: string
  workflowId: string
  profileIds: string[]
  bindingSource: 'existing' | 'template'
  instanceTemplateIds: string[]
  instanceRunMode: RpaInstanceRunMode
  remark: string
  taskType: RpaTaskType
  startTime: string
  intervalValue: string
  intervalUnit: RpaIntervalUnit
  aiTakeoverOverride: 'default' | 'on' | 'off'
}

type RpaTaskModalState = {
  open: boolean
  mode: 'create' | 'edit'
  task: RpaTask | null
}

type RpaSchedulerPolicyForm = {
  maxConcurrentTasks: string
  maxConcurrentPlans: string
  maxRetryCount: string
  retryBackoffSeconds: string
  missedWindowGraceSeconds: string
  compensateMissedWindows: boolean
}

const LEGACY_RPA_TASK_STORAGE_KEY = 'trace:rpa:tasks:v1'

const taskTypeOptions = [
  { value: 'all', label: '全部类型' },
  { value: 'immediate', label: '立即执行' },
  { value: 'scheduled', label: '定时任务' },
  { value: 'loop', label: '循环任务' },
]

const statusOptions = [
  { value: 'all', label: '全部状态' },
  { value: 'pending', label: '未开始' },
  { value: 'executed', label: '已执行' },
  { value: 'disabled', label: '已禁用' },
]

const taskTypeText: Record<RpaTaskType, string> = {
  immediate: '立即执行',
  scheduled: '定时任务',
  loop: '循环任务',
}

const runStatusText: Record<ProtoRpaRunStatus, string> = {
  running: '运行中',
  success: '成功',
  failed: '失败',
  partial_failed: '部分失败',
  cancelled: '已取消',
}

const emptySchedulerSnapshot: ProtoRpaSchedulerSnapshot = {
  policy: {
    maxConcurrentTasks: 2,
    maxConcurrentPlans: 2,
    maxRetryCount: 1,
    retryBackoffSeconds: 30,
    missedWindowGraceSeconds: 300,
    compensateMissedWindows: true,
    updatedAt: '',
  },
  states: [],
}

function createEmptyForm(workflowId = ''): RpaTaskForm {
  return {
    taskName: '',
    workflowId,
    profileIds: [],
    bindingSource: 'existing',
    instanceTemplateIds: [],
    instanceRunMode: 'sequential',
    remark: '',
    taskType: 'immediate',
    startTime: '',
    intervalValue: '10',
    intervalUnit: 'minute',
    aiTakeoverOverride: 'default',
  }
}

function schedulerPolicyFormFromPolicy(policy: ProtoRpaSchedulerPolicy): RpaSchedulerPolicyForm {
  return {
    maxConcurrentTasks: String(policy.maxConcurrentTasks || 2),
    maxConcurrentPlans: String(policy.maxConcurrentPlans || 2),
    maxRetryCount: String(policy.maxRetryCount ?? 1),
    retryBackoffSeconds: String(policy.retryBackoffSeconds || 30),
    missedWindowGraceSeconds: String(policy.missedWindowGraceSeconds || 300),
    compensateMissedWindows: policy.compensateMissedWindows !== false,
  }
}

function formatDateTime(value: string) {
  if (!value) return '-'
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return value
  return date.toLocaleString('zh-CN', { hour12: false })
}

function toLocalInputValue(value: string) {
  if (!value) return ''
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return ''
  const local = new Date(date.getTime() - date.getTimezoneOffset() * 60000)
  return local.toISOString().slice(0, 16)
}

function fromLocalInputValue(value: string) {
  if (!value) return ''
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return ''
  return date.toISOString()
}

function profileDisplayLabel(profile: BrowserProfile | undefined, fallbackId: string) {
  if (!profile) return fallbackId
  return profile.profileName || profile.profileId || fallbackId
}

function getWorkflowName(workflowId: string, workflowsById: Map<string, RpaWorkflowOption>) {
  return workflowsById.get(workflowId)?.name || workflowId
}

function getDisplayStatus(task: RpaTask): RpaDisplayStatus {
  if (!task.enabled) return 'disabled'
  if (task.status === 'success' || task.status === 'failed') return 'executed'
  return 'pending'
}

function formFromTask(task: RpaTask): RpaTaskForm {
  return {
    taskName: task.taskName,
    workflowId: task.workflowId,
    profileIds: task.profileIds,
    bindingSource: taskInstanceTemplateIds(task.configJson).length ? 'template' : 'existing',
    instanceTemplateIds: taskInstanceTemplateIds(task.configJson),
    instanceRunMode: task.instanceRunMode,
    remark: task.remark,
    taskType: task.taskType,
    startTime: toLocalInputValue(task.startTime),
    intervalValue: String(task.intervalValue || 10),
    intervalUnit: task.intervalUnit || 'minute',
    aiTakeoverOverride: taskConfigOverrideMode(task.configJson),
  }
}

// 任务 config_json 中的 AI 接管覆盖读取；'default' 表示跟随工作流设置。
function taskConfigOverrideMode(configJson: string | undefined): 'default' | 'on' | 'off' {
  if (!configJson) return 'default'
  try {
    const parsed = JSON.parse(configJson) as Record<string, unknown>
    if (!('aiTakeoverOnFailure' in parsed)) return 'default'
    return parsed.aiTakeoverOnFailure ? 'on' : 'off'
  } catch {
    return 'default'
  }
}

function taskConfigJsonFromMode(mode: 'default' | 'on' | 'off', previousConfig: string | undefined): string {
  const config: Record<string, unknown> = (() => {
    if (!previousConfig) return {}
    try {
      const parsed = JSON.parse(previousConfig) as Record<string, unknown>
      return parsed && typeof parsed === 'object' ? parsed : {}
    } catch {
      return {}
    }
  })()
  if (mode === 'default') {
    delete config.aiTakeoverOnFailure
  } else {
    config.aiTakeoverOnFailure = mode === 'on'
  }
  return JSON.stringify(config)
}

function taskMatchesSearch(
  task: RpaTask,
  search: string,
  profilesById: Map<string, BrowserProfile>,
  workflowsById: Map<string, RpaWorkflowOption>,
  templates: RpaInstanceTemplate[],
) {
  const query = search.trim().toLocaleLowerCase()
  if (!query) return true
  const profileLabels = task.profileIds.map(profileId => profileDisplayLabel(profilesById.get(profileId), profileId)).join(' ')
  const text = [
    task.taskName,
    task.workflowId,
    getWorkflowName(task.workflowId, workflowsById),
    task.remark,
    profileLabels,
    ...templates.filter(template => taskInstanceTemplateIds(task.configJson).includes(template.templateId)).map(template => template.name),
  ].join(' ').toLocaleLowerCase()
  return text.includes(query)
}

export function RpaManagementPage() {
  const navigate = useNavigate()
  const sharedData = useBrowserSharedData(['profiles'])
  const profiles = sharedData.profiles
  const profilesLoading = sharedData.loading.profiles && !sharedData.loaded.profiles
  const [instanceTemplates, setInstanceTemplates] = useState<RpaInstanceTemplate[]>([])
  const [tasks, setTasksState] = useState<RpaTask[]>([])
  const [workflows, setWorkflows] = useState<RpaWorkflowOption[]>([])
  const [schedulerSnapshot, setSchedulerSnapshot] = useState<ProtoRpaSchedulerSnapshot>(emptySchedulerSnapshot)
  const [schedulerModalOpen, setSchedulerModalOpen] = useState(false)
  const [schedulerForm, setSchedulerForm] = useState<RpaSchedulerPolicyForm>(() => schedulerPolicyFormFromPolicy(emptySchedulerSnapshot.policy))
  const [schedulerSaving, setSchedulerSaving] = useState(false)
  const [rpaLoading, setRpaLoading] = useState(true)
  const [search, setSearch] = useState('')
  const [typeFilter, setTypeFilter] = useState('all')
  const [statusFilter, setStatusFilter] = useState('all')
  const [taskModal, setTaskModal] = useState<RpaTaskModalState>({ open: false, mode: 'create', task: null })
  const [form, setForm] = useState<RpaTaskForm>(() => createEmptyForm())
  const [formError, setFormError] = useState('')
  const [deleteTarget, setDeleteTarget] = useState<RpaTask | null>(null)
  const [recordsTarget, setRecordsTarget] = useState<RpaTask | null>(null)
  const [runRecords, setRunRecords] = useState<ProtoRpaRun[]>([])
  const [recordsLoading, setRecordsLoading] = useState(false)
  const [designerRunDetails, setDesignerRunDetails] = useState<Record<string, ProtoRpaDesignerRunResult | null>>({})
  const [designerLogsLoading, setDesignerLogsLoading] = useState(false)
  const [refreshing, setRefreshing] = useState(false)
  const [submitting, setSubmitting] = useState(false)
  const [actionTaskId, setActionTaskId] = useState('')
  const [designerLaunching, setDesignerLaunching] = useState(false)
  const selectedInstanceCount = form.bindingSource === 'template' ? form.instanceTemplateIds.length : form.profileIds.length

  const sortedProfiles = useMemo(() => {
    return [...profiles].sort((a, b) => {
      const left = profileDisplayLabel(a, a.profileId)
      const right = profileDisplayLabel(b, b.profileId)
      return left.localeCompare(right, 'zh-CN', { numeric: true, sensitivity: 'base' })
    })
  }, [profiles])

  const profilesById = useMemo(() => {
    return new Map(profiles.map(profile => [profile.profileId, profile]))
  }, [profiles])

  const workflowsById = useMemo(() => {
    return new Map(workflows.map(workflow => [workflow.workflowId, workflow]))
  }, [workflows])

  const schedulerStatesByTarget = useMemo(() => {
    const map = new Map<string, ProtoRpaSchedulerTargetState>()
    schedulerSnapshot.states.forEach(state => {
      map.set(`${state.targetType}:${state.targetId}`, state)
    })
    return map
  }, [schedulerSnapshot.states])

  const filteredTasks = useMemo(() => {
    return tasks.filter(task => {
      if (typeFilter !== 'all' && task.taskType !== typeFilter) return false
      if (statusFilter !== 'all' && getDisplayStatus(task) !== statusFilter) return false
      return taskMatchesSearch(task, search, profilesById, workflowsById, instanceTemplates)
    })
  }, [profilesById, search, statusFilter, tasks, typeFilter, workflowsById, instanceTemplates])

  const stats = useMemo(() => {
    const disabled = tasks.filter(task => !task.enabled).length
    const executed = tasks.filter(task => task.enabled && getDisplayStatus(task) === 'executed').length
    const pending = tasks.filter(task => task.enabled && getDisplayStatus(task) === 'pending').length
    const running = schedulerSnapshot.states.filter(state => state.targetType === 'rpa-task' && state.running).length
    const errors = schedulerSnapshot.states.filter(state => state.targetType === 'rpa-task' && state.lastError).length
    return { total: tasks.length, disabled, executed, pending, running, errors }
  }, [schedulerSnapshot.states, tasks])

  useEffect(() => {
    localStorage.removeItem(LEGACY_RPA_TASK_STORAGE_KEY)
    void loadRpaData()
  }, [])

  useEffect(() => {
    const runIds = Array.from(new Set(
      runRecords.flatMap(run => run.instances.map(instance => instance.designerRunId).filter(Boolean)),
    ))
    if (runIds.length === 0) {
      setDesignerRunDetails({})
      setDesignerLogsLoading(false)
      return
    }
    let cancelled = false
    async function loadDesignerRuns() {
      setDesignerLogsLoading(true)
      try {
        const entries = await Promise.all(runIds.map(async runId => {
          try {
            const detail = await getRpaDesignerRunHistory(runId)
            return [runId, detail] as const
          } catch {
            return [runId, null] as const
          }
        }))
        if (!cancelled) {
          setDesignerRunDetails(Object.fromEntries(entries))
        }
      } finally {
        if (!cancelled) setDesignerLogsLoading(false)
      }
    }
    void loadDesignerRuns()
    return () => {
      cancelled = true
    }
  }, [runRecords])

  async function loadRpaData(showToast = false) {
    setRpaLoading(true)
    try {
      const [nextWorkflows, nextTasks, nextScheduler, nextTemplates] = await Promise.all([
        listRpaWorkflows(),
        listRpaTasks(),
        getRpaSchedulerSnapshot(),
        listRpaInstanceTemplates(),
      ])
      setInstanceTemplates(nextTemplates)
      setWorkflows(nextWorkflows)
      setTasksState(nextTasks)
      setSchedulerSnapshot(nextScheduler)
      setSchedulerForm(schedulerPolicyFormFromPolicy(nextScheduler.policy))
      if (showToast) toast.success('RPA 任务列表已刷新')
    } catch (error) {
      toast.error(errorToMessage(error, '加载 RPA 数据失败'))
    } finally {
      setRpaLoading(false)
    }
  }

  function updateForm<K extends keyof RpaTaskForm>(key: K, value: RpaTaskForm[K]) {
    setForm(prev => ({ ...prev, [key]: value }))
    setFormError('')
  }

  function getTaskSchedulerState(taskId: string) {
    return schedulerStatesByTarget.get(`rpa-task:${taskId}`) || null
  }

  function openSchedulerModal() {
    setSchedulerForm(schedulerPolicyFormFromPolicy(schedulerSnapshot.policy))
    setSchedulerModalOpen(true)
  }

  function updateSchedulerForm<K extends keyof RpaSchedulerPolicyForm>(key: K, value: RpaSchedulerPolicyForm[K]) {
    setSchedulerForm(prev => ({ ...prev, [key]: value }))
  }

  async function handleSaveSchedulerPolicy(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const policy = {
      maxConcurrentTasks: positiveIntFromText(schedulerForm.maxConcurrentTasks, 2),
      maxConcurrentPlans: positiveIntFromText(schedulerForm.maxConcurrentPlans, 2),
      maxRetryCount: nonNegativeIntFromText(schedulerForm.maxRetryCount, 1),
      retryBackoffSeconds: positiveIntFromText(schedulerForm.retryBackoffSeconds, 30),
      missedWindowGraceSeconds: positiveIntFromText(schedulerForm.missedWindowGraceSeconds, 300),
      compensateMissedWindows: schedulerForm.compensateMissedWindows,
    }
    setSchedulerSaving(true)
    try {
      const snapshot = await saveRpaSchedulerPolicy(policy)
      setSchedulerSnapshot(snapshot)
      setSchedulerModalOpen(false)
      toast.success('RPA 调度策略已保存')
    } catch (error) {
      toast.error(errorToMessage(error, '保存 RPA 调度策略失败'))
    } finally {
      setSchedulerSaving(false)
    }
  }

  function openCreateModal() {
    setForm(createEmptyForm(workflows[0]?.workflowId || ''))
    setFormError('')
    setTaskModal({ open: true, mode: 'create', task: null })
  }

  function openDesignerFallback(path: string) {
    const designerWindow = window.open(
      path,
      'trace-lemon-like-designer',
      'width=1360,height=900,menubar=no,toolbar=no,location=no,status=no'
    )

    if (designerWindow) {
      designerWindow.focus()
      toast.success('已打开 Lemon-like Designer 工作台')
      return
    }

    toast.warning('弹出窗口被拦截，已在当前窗口打开 Designer')
    navigate(path)
  }

  async function openDesignerWindow(workflowId?: string) {
    const path = workflowId ? `/browser/rpa/designer/${workflowId}` : '/browser/rpa/designer'
    const hasNativeIPC = isProtoIpcAvailable()
    setDesignerLaunching(true)
    try {
      if (hasNativeIPC) {
        const opened = await openRpaDesignerNativeWindow(workflowId || '')
        if (!opened) {
          throw new Error('后端未确认 Designer 窗口已打开')
        }
        toast.success('已打开 Lemon-like Designer 独立窗口')
        return
      }
      openDesignerFallback(path)
    } catch (error) {
      console.warn('打开 Lemon-like Designer 独立窗口失败:', error)
      if (hasNativeIPC) {
        toast.error('打开 Lemon-like Designer 独立窗口失败，请稍后重试')
        return
      }
      openDesignerFallback(path)
    } finally {
      setDesignerLaunching(false)
    }
  }

  function openEditModal(task: RpaTask) {
    setForm(formFromTask(task))
    setFormError('')
    setTaskModal({ open: true, mode: 'edit', task })
  }

  function closeTaskModal() {
    setTaskModal({ open: false, mode: 'create', task: null })
    setFormError('')
  }

  function toggleProfile(profileId: string) {
    setForm(prev => {
      const selected = new Set(prev.profileIds)
      if (selected.has(profileId)) {
        selected.delete(profileId)
      } else {
        selected.add(profileId)
      }
      const profileIds = Array.from(selected)
      return {
        ...prev,
        profileIds,
        instanceRunMode: profileIds.length > 1 ? prev.instanceRunMode : 'sequential',
      }
    })
    setFormError('')
  }

  function selectTemplates(instanceTemplateIds: string[]) {
    setForm(prev => ({ ...prev, instanceTemplateIds, instanceRunMode: instanceTemplateIds.length > 1 ? prev.instanceRunMode : 'sequential' }))
    setFormError('')
  }

  function selectRunningProfiles() {
    const runningIds = sortedProfiles.filter(profile => profile.running).map(profile => profile.profileId)
    setForm(prev => ({
      ...prev,
      profileIds: runningIds,
      instanceRunMode: runningIds.length > 1 ? prev.instanceRunMode : 'sequential',
    }))
    setFormError('')
  }

  function validateForm() {
    if (!form.taskName.trim()) return '请填写任务名称'
    if (workflows.length === 0) return '暂无可用工作流，请先点击“进入流程设计”创建工作流'
    if (!form.workflowId.trim()) return '请选择工作流 ID'
    if (form.bindingSource === 'existing' && form.profileIds.length === 0) return '请至少绑定一个实例'
    if (form.bindingSource === 'template' && !form.instanceTemplateIds.length) return '请至少选择一个实例模板'
    if (form.bindingSource === 'template' && form.instanceTemplateIds.some(id => !instanceTemplates.some(item => item.templateId === id))) return '所选模板已缺失，请取消选择或重新选择'
    if ((form.taskType === 'scheduled' || form.taskType === 'loop') && !form.startTime) return '请选择开始时间'
    if (form.taskType === 'loop') {
      const intervalValue = Number(form.intervalValue)
      if (!Number.isFinite(intervalValue) || intervalValue <= 0) return '循环间隔必须大于 0'
    }
    if (selectedInstanceCount > 1 && !form.instanceRunMode) return '请选择多实例运行类型'
    return ''
  }

  async function handleSubmitTask(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const error = validateForm()
    if (error) {
      setFormError(error)
      return
    }

    const startTime = form.taskType === 'immediate' ? '' : fromLocalInputValue(form.startTime)
    const intervalValue = Math.max(1, Math.round(Number(form.intervalValue) || 10))
    const profileIds = form.bindingSource === 'template' ? [] : form.profileIds
    const input: ProtoRpaTaskInput = {
      taskName: form.taskName.trim(),
      workflowId: form.workflowId,
      remark: form.remark.trim(),
      taskType: form.taskType,
      startTime,
      profileIds,
      instanceRunMode: selectedInstanceCount > 1 ? form.instanceRunMode : 'sequential',
      intervalValue,
      intervalUnit: form.intervalUnit,
      configJson: withTaskInstanceTemplates(taskConfigJsonFromMode(form.aiTakeoverOverride, taskModal.task?.configJson), form.bindingSource === 'template' ? form.instanceTemplateIds : []),
    }

    setSubmitting(true)
    try {
      if (taskModal.mode === 'edit' && taskModal.task) {
        const updated = await updateRpaTask(taskModal.task.taskId, input)
        if (updated) {
          setTasksState(prev => prev.map(task => task.taskId === updated.taskId ? updated : task))
        }
        toast.success('RPA 任务已修改')
      } else {
        const created = await createRpaTask(input)
        if (created) {
          setTasksState(prev => [created, ...prev])
        }
        toast.success('RPA 任务已创建')
      }
      closeTaskModal()
    } catch (error) {
      setFormError(errorToMessage(error, '保存 RPA 任务失败'))
    } finally {
      setSubmitting(false)
    }
  }

  async function deleteTask(task: RpaTask) {
    setActionTaskId(task.taskId)
    try {
      const ok = await deleteRpaTaskById(task.taskId)
      if (ok) {
        setTasksState(prev => prev.filter(item => item.taskId !== task.taskId))
        toast.success('RPA 任务已删除')
      }
    } catch (error) {
      toast.error(errorToMessage(error, '删除 RPA 任务失败'))
    } finally {
      setActionTaskId('')
    }
  }

  async function toggleTaskEnabled(task: RpaTask) {
    setActionTaskId(task.taskId)
    try {
      const updated = await setRpaTaskEnabled(task.taskId, !task.enabled)
      if (updated) {
        setTasksState(prev => prev.map(item => item.taskId === updated.taskId ? updated : item))
      }
      toast.success(task.enabled ? '任务已禁用' : '任务已启用')
    } catch (error) {
      toast.error(errorToMessage(error, '更新 RPA 任务状态失败'))
    } finally {
      setActionTaskId('')
    }
  }

  async function loadRunRecords(taskId: string) {
    if (!taskId) return
    setRecordsLoading(true)
    try {
      const runs = await listRpaRuns(taskId, 20)
      setRunRecords(runs)
      const snapshot = await getRpaSchedulerSnapshot()
      setSchedulerSnapshot(snapshot)
    } catch (error) {
      toast.error(errorToMessage(error, '加载 RPA 运行记录失败'))
    } finally {
      setRecordsLoading(false)
    }
  }

  function openRecordsModal(task: RpaTask) {
    setRecordsTarget(task)
    setRunRecords([])
    void loadRunRecords(task.taskId)
  }

  function closeRecordsModal() {
    setRecordsTarget(null)
    setRunRecords([])
  }

  async function runTaskNow(task: RpaTask) {
    if (!task.enabled) {
      toast.warning('任务已禁用，请启用后再运行')
      return
    }
    if (task.profileIds.length === 0 && !taskInstanceTemplateIds(task.configJson).length) {
      toast.error('任务未绑定实例，无法运行')
      return
    }
    setActionTaskId(task.taskId)
    try {
      const result = await runRpaTaskNow(task.taskId)
      if (result.task) {
        setTasksState(prev => prev.map(item => item.taskId === result.task?.taskId ? result.task : item))
        setRecordsTarget(prev => prev?.taskId === result.task?.taskId ? result.task : prev)
      }
      const run = result.run
      if (run) {
        setRunRecords(prev => {
          if (recordsTarget?.taskId !== run.taskId) return prev
          return [run, ...prev.filter(item => item.runId !== run.runId)]
        })
        if (run.status === 'success') {
          toast.success(`已完成「${task.taskName}」`)
        } else {
          toast.warning(run.error || '运行记录已生成，任务未成功完成')
        }
      }
      const snapshot = await getRpaSchedulerSnapshot()
      setSchedulerSnapshot(snapshot)
      await refreshBrowserSharedData(['profiles', 'groups', 'tags'], { silent: true })
    } catch (error) {
      toast.error(errorToMessage(error, '运行 RPA 任务失败'))
    } finally {
      setActionTaskId('')
    }
  }

  async function handleRefresh() {
    setRefreshing(true)
    try {
      await Promise.all([
        refreshBrowserSharedData(['profiles'], { silent: false }),
        loadRpaData(true),
      ])
    } finally {
      setRefreshing(false)
    }
  }

  function renderTaskType(task: RpaTask) {
    const variant = task.taskType === 'immediate' ? 'info' : task.taskType === 'scheduled' ? 'warning' : 'success'
    return <Badge variant={variant}>{taskTypeText[task.taskType]}</Badge>
  }

  function renderStatus(task: RpaTask) {
    const status = getDisplayStatus(task)
    if (status === 'disabled') return <Badge variant="default" dot>已禁用</Badge>
    if (status === 'executed') {
      return <Badge variant={task.status === 'failed' ? 'warning' : 'success'} dot>已执行</Badge>
    }
    return <Badge variant="info" dot>未开始</Badge>
  }

  function renderProfiles(task: RpaTask) {
    const templateIds = taskInstanceTemplateIds(task.configJson)
    if (templateIds.length) {
      return <div className="space-y-1">
        <div className="flex flex-wrap gap-1">{templateIds.map(id => {
          const template = instanceTemplates.find(item => item.templateId === id)
          return <Badge key={id} variant={template ? 'info' : 'warning'}>模板 · {template?.name || '模板已缺失'}</Badge>
        })}</div>
        <p className="text-xs text-[var(--color-text-muted)]">每轮新建 {templateIds.length} 个实例</p>
      </div>
    }
    if (task.profileIds.length === 0) return <span className="text-[var(--color-text-muted)]">-</span>
    const labels = task.profileIds.map(profileId => profileDisplayLabel(profilesById.get(profileId), profileId))
    const visible = labels.slice(0, 2)
    const hiddenCount = Math.max(0, labels.length - visible.length)
    return (
      <div className="flex min-w-0 flex-wrap items-center gap-1.5" title={labels.join('、')}>
        {visible.map(label => (
          <span key={label} className="max-w-[120px] truncate rounded-md bg-[var(--color-bg-muted)] px-2 py-1 text-xs text-[var(--color-text-secondary)]">
            {label}
          </span>
        ))}
        {hiddenCount > 0 ? (
          <span className="rounded-md bg-[var(--color-accent-muted)] px-2 py-1 text-xs text-[var(--color-accent)]">+{hiddenCount}</span>
        ) : null}
      </div>
    )
  }

  function renderSchedulerState(task: RpaTask) {
    const state = getTaskSchedulerState(task.taskId)
    if (!state) {
      return <span className="text-xs text-[var(--color-text-muted)]">暂无调度状态</span>
    }
    return (
      <div className="min-w-0 text-xs">
        <div className="flex flex-wrap items-center gap-1.5">
          <Badge size="sm" variant={state.running ? 'info' : 'default'} dot>{state.running ? '运行中' : '空闲'}</Badge>
          {state.retryCount > 0 ? <Badge size="sm" variant="warning">重试 {state.retryCount}</Badge> : null}
        </div>
        <div className="mt-1 truncate text-[var(--color-text-secondary)]" title={formatDateTime(state.nextRunAt)}>
          下次：{formatDateTime(state.nextRunAt)}
        </div>
        {state.lastError ? (
          <div className="mt-1 flex min-w-0 items-center gap-1 text-[var(--color-warning)]" title={state.lastError}>
            <AlertTriangle className="h-3 w-3 shrink-0" />
            <span className="truncate">{state.lastError}</span>
          </div>
        ) : null}
      </div>
    )
  }

  const columns: TableColumn<RpaTask>[] = [
    {
      key: 'taskName',
      title: '任务名称',
      width: 170,
      render: (_, record) => (
        <div className="min-w-0">
          <div className="truncate font-medium text-[var(--color-text-primary)]" title={record.taskName}>{record.taskName}</div>
          <div className="mt-1 text-xs text-[var(--color-text-muted)]">运行 {record.runCount} 次</div>
        </div>
      ),
    },
    {
      key: 'workflowId',
      title: '工作流ID',
      width: 190,
      render: (_, record) => (
        <div className="min-w-0">
          <div className="truncate font-mono text-xs text-[var(--color-text-primary)]" title={record.workflowId}>{record.workflowId}</div>
          <div className="mt-1 truncate text-xs text-[var(--color-text-muted)]" title={getWorkflowName(record.workflowId, workflowsById)}>
            {getWorkflowName(record.workflowId, workflowsById)}
          </div>
        </div>
      ),
    },
    {
      key: 'remark',
      title: '备注',
      width: 190,
      render: (_, record) => (
        <span className="block max-w-[180px] truncate" title={record.remark || '-'}>
          {record.remark || '-'}
        </span>
      ),
    },
    {
      key: 'taskType',
      title: '类型',
      width: 100,
      render: (_, record) => renderTaskType(record),
    },
    {
      key: 'aiTakeover',
      title: '失败 AI 接管',
      width: 110,
      render: (_, record) => {
        const mode = taskConfigOverrideMode(record.configJson)
        const label = mode === 'on' ? '开启' : mode === 'off' ? '关闭' : '跟随工作流'
        const variant = mode === 'on' ? 'warning' : mode === 'off' ? 'default' : 'info'
        return <span title="失败时由 AI 接管（覆盖工作流设置）" className="inline-flex"><Badge size="sm" variant={variant}>{label}</Badge></span>
      },
    },
    {
      key: 'startTime',
      title: '开始时间',
      width: 150,
      render: (_, record) => formatDateTime(record.startTime || record.lastRunAt || record.createdAt),
    },
    {
      key: 'status',
      title: '状态',
      width: 95,
      render: (_, record) => renderStatus(record),
    },
    {
      key: 'profileIds',
      title: '绑定实例',
      width: 190,
      render: (_, record) => renderProfiles(record),
    },
    {
      key: 'scheduler',
      title: '调度',
      width: 210,
      render: (_, record) => renderSchedulerState(record),
    },
    {
      key: 'actions',
      title: '操作',
      width: 360,
      align: 'right',
      render: (_, record) => (
        <div className="flex flex-wrap items-center justify-end gap-1.5">
          <Button size="sm" variant="ghost" className="px-2" title="立即运行" onClick={() => void runTaskNow(record)} loading={actionTaskId === record.taskId}>
            {actionTaskId !== record.taskId ? <Play className="h-3.5 w-3.5" /> : null}
            运行
          </Button>
          <Button size="sm" variant="ghost" className="px-2" title="查看记录" onClick={() => openRecordsModal(record)}>
            <FileText className="h-3.5 w-3.5" />
            记录
          </Button>
          <Button size="sm" variant="ghost" className="px-2" title="打开工作流" onClick={() => openDesignerWindow(record.workflowId)}>
            <ExternalLink className="h-3.5 w-3.5" />
            工作流
          </Button>
          <Button
            size="sm"
            variant="ghost"
            className="px-2"
            title={record.enabled ? '禁用任务' : '启用任务'}
            onClick={() => void toggleTaskEnabled(record)}
            loading={actionTaskId === record.taskId}
          >
            {actionTaskId !== record.taskId ? (record.enabled ? <PowerOff className="h-3.5 w-3.5" /> : <Power className="h-3.5 w-3.5" />) : null}
            {record.enabled ? '禁用' : '启用'}
          </Button>
          <Button size="sm" variant="ghost" className="px-2" title="修改" onClick={() => openEditModal(record)}>
            <Pencil className="h-3.5 w-3.5" />
            修改
          </Button>
          <Button size="sm" variant="ghost" className="px-2 text-[var(--color-error)] hover:text-[var(--color-error)]" title="删除" onClick={() => setDeleteTarget(record)}>
            <Trash2 className="h-3.5 w-3.5" />
            删除
          </Button>
        </div>
      ),
    },
  ]

  const selectedWorkflow = workflowsById.get(form.workflowId)

  return (
    <div className="space-y-5 animate-fade-in">
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <h1 className="text-xl font-semibold text-[var(--color-text-primary)]">RPA 管理</h1>
          <p className="mt-1 text-sm text-[var(--color-text-muted)]">
            管理 RPA 任务、绑定实例和执行方式与 流程设计器
          </p>
        </div>
        <div className="flex flex-wrap items-center justify-end gap-2">
          <Button size="sm" variant="secondary" onClick={() => openDesignerWindow()} loading={designerLaunching}>
            {!designerLaunching ? <Workflow className="h-4 w-4" /> : null}
            进入流程设计
          </Button>
          <Button size="sm" variant="secondary" onClick={openSchedulerModal}>
            <Settings2 className="h-4 w-4" />
            调度策略
          </Button>
          <Button size="sm" onClick={openCreateModal}>
            <Plus className="h-4 w-4" />
            新建 RPA 任务
          </Button>
          <Button size="sm" variant="secondary" onClick={() => navigate('/browser/rpa/instance-templates')}>
            <Layers className="h-4 w-4" />实例模板
          </Button>
        </div>
      </div>

      <div className="grid gap-3 md:grid-cols-6">
        <RpaStat label="任务总数" value={stats.total} />
        <RpaStat label="未开始" value={stats.pending} />
        <RpaStat label="已执行" value={stats.executed} />
        <RpaStat label="已禁用" value={stats.disabled} />
        <RpaStat label="运行中" value={stats.running} />
        <RpaStat label="调度错误" value={stats.errors} />
      </div>

      <Card title="RPA 任务列表" subtitle="任务配置、真实执行器和定时/循环调度已接入；运行日志会写入 RPA 记录并关联 Designer 日志">
        <div className="mb-4 grid gap-3 lg:grid-cols-[minmax(260px,1fr)_160px_160px_auto]">
          <div className="relative min-w-0">
            <Search className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--color-text-muted)]" />
            <Input
              value={search}
              onChange={event => setSearch(event.target.value)}
              placeholder="搜索任务名称、工作流 ID、备注或实例"
              className="pl-9"
            />
          </div>
          <Select options={taskTypeOptions} value={typeFilter} onChange={event => setTypeFilter(event.target.value)} />
          <Select options={statusOptions} value={statusFilter} onChange={event => setStatusFilter(event.target.value)} />
          <Button size="md" variant="secondary" onClick={handleRefresh} loading={refreshing || profilesLoading}>
            {!refreshing && !profilesLoading ? <RefreshCw className="h-4 w-4" /> : null}
            刷新
          </Button>
        </div>

        <Table
          columns={columns}
          data={filteredTasks}
          rowKey="taskId"
          emptyText={rpaLoading ? '正在加载 RPA 任务...' : '暂无 RPA 任务。点击左上角“新建 RPA 任务”开始配置。'}
          tableLayout="fixed"
          tableMinWidth="1660px"
          maxHeight="calc(100vh - 390px)"
        />
      </Card>

      <Modal
        open={schedulerModalOpen}
        onClose={() => setSchedulerModalOpen(false)}
        title="RPA 调度策略"
        width="680px"
        footer={
          <>
            <Button type="button" variant="secondary" onClick={() => setSchedulerModalOpen(false)}>取消</Button>
            <Button type="submit" form="rpa-scheduler-policy-form" loading={schedulerSaving}>保存策略</Button>
          </>
        }
      >
        <form id="rpa-scheduler-policy-form" className="space-y-4" onSubmit={handleSaveSchedulerPolicy}>
          <div className="grid gap-4 md:grid-cols-2">
            <FormItem label="RPA 任务最大并发">
              <Input type="number" min={1} value={schedulerForm.maxConcurrentTasks} onChange={event => updateSchedulerForm('maxConcurrentTasks', event.target.value)} />
            </FormItem>
            <FormItem label="Designer 计划最大并发">
              <Input type="number" min={1} value={schedulerForm.maxConcurrentPlans} onChange={event => updateSchedulerForm('maxConcurrentPlans', event.target.value)} />
            </FormItem>
            <FormItem label="失败最大重试次数">
              <Input type="number" min={0} value={schedulerForm.maxRetryCount} onChange={event => updateSchedulerForm('maxRetryCount', event.target.value)} />
            </FormItem>
            <FormItem label="重试退避（秒）">
              <Input type="number" min={1} value={schedulerForm.retryBackoffSeconds} onChange={event => updateSchedulerForm('retryBackoffSeconds', event.target.value)} />
            </FormItem>
            <FormItem label="错过窗口宽限（秒）">
              <Input type="number" min={1} value={schedulerForm.missedWindowGraceSeconds} onChange={event => updateSchedulerForm('missedWindowGraceSeconds', event.target.value)} />
            </FormItem>
            <FormItem label="错过窗口补偿">
              <label className="flex h-10 items-center gap-2 rounded-lg border border-[var(--color-border-default)] px-3 text-sm text-[var(--color-text-secondary)]">
                <input
                  type="checkbox"
                  checked={schedulerForm.compensateMissedWindows}
                  onChange={event => updateSchedulerForm('compensateMissedWindows', event.target.checked)}
                  className="h-4 w-4 rounded border-[var(--color-border-default)]"
                />
                补跑宽限外错过的任务
              </label>
            </FormItem>
          </div>
          <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] px-3 py-2 text-xs text-[var(--color-text-muted)]">
            当前策略更新时间：{formatDateTime(schedulerSnapshot.policy.updatedAt)}
          </div>
        </form>
      </Modal>

      <Modal
        open={taskModal.open}
        onClose={closeTaskModal}
        title={taskModal.mode === 'edit' ? '修改 RPA 任务' : '新建 RPA 任务'}
        width="760px"
        footer={
          <>
            <Button type="button" variant="secondary" onClick={closeTaskModal}>取消</Button>
            <Button type="submit" form="rpa-task-form" loading={submitting}>{taskModal.mode === 'edit' ? '保存修改' : '创建任务'}</Button>
          </>
        }
      >
        <form id="rpa-task-form" className="space-y-4" onSubmit={handleSubmitTask}>
          {formError ? (
            <div className="rounded-lg border border-[var(--color-error)]/30 bg-[var(--color-error)]/10 px-3 py-2 text-sm text-[var(--color-error)]">
              {formError}
            </div>
          ) : null}

          <div className="grid gap-4 md:grid-cols-2">
            <FormItem label="任务名称" required>
              <Input value={form.taskName} onChange={event => updateForm('taskName', event.target.value)} placeholder="例如：每日订单状态检查" />
            </FormItem>
            <FormItem label="工作流 ID" required hint="来自流程设计器">
              <Select
                value={form.workflowId}
                onChange={event => updateForm('workflowId', event.target.value)}
                options={[
                  { value: '', label: workflows.length > 0 ? '请选择工作流' : '暂无工作流，请先进入流程设计创建' },
                  ...workflows.map(workflow => ({ value: workflow.workflowId, label: `${workflow.workflowId} / ${workflow.name}` })),
                ]}
              />
            </FormItem>
          </div>

          {workflows.length === 0 ? (
            <div className="rounded-lg border border-[var(--color-warning)]/30 bg-[var(--color-warning)]/10 px-3 py-2 text-xs text-[var(--color-text-secondary)]">
              暂无可绑定工作流。请先点击左上角“进入流程设计”，在 Lemon-like Designer 中创建工作流目录项。
            </div>
          ) : null}

          {selectedWorkflow ? (
            <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] px-3 py-2 text-xs text-[var(--color-text-muted)]">
              {selectedWorkflow.remark}
            </div>
          ) : null}

          <FormItem label="绑定实例" required hint={form.bindingSource === 'template' ? '每个选中的模板各新建一个独立实例，支持顺序或并发运行；自动重试复用本轮已创建的实例。' : '选择一个或多个实例执行该任务'}>
            <div className="mb-3 flex gap-2" role="group" aria-label="实例绑定来源">
              <Button type="button" size="sm" variant={form.bindingSource === 'existing' ? 'primary' : 'secondary'} aria-pressed={form.bindingSource === 'existing'} onClick={() => updateForm('bindingSource', 'existing')}>已有实例</Button>
              <Button type="button" size="sm" variant={form.bindingSource === 'template' ? 'primary' : 'secondary'} aria-pressed={form.bindingSource === 'template'} onClick={() => updateForm('bindingSource', 'template')}>实例模板</Button>
            </div>
            {form.bindingSource === 'template' ? <InstanceTemplatePicker
              templates={instanceTemplates}
              selectedIds={form.instanceTemplateIds}
              onChange={selectTemplates}
              onManage={() => navigate('/browser/rpa/instance-templates')}
            /> : <div className="rounded-lg border border-[var(--color-border-default)] bg-[var(--color-bg-surface)]">
              <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[var(--color-border-muted)] px-3 py-2">
                <span className="text-xs text-[var(--color-text-muted)]">已选 {form.profileIds.length} 个实例</span>
                <div className="flex items-center gap-2">
                  <Button type="button" size="sm" variant="ghost" onClick={() => updateForm('profileIds', [])}>清空</Button>
                  <Button type="button" size="sm" variant="secondary" onClick={selectRunningProfiles} disabled={sortedProfiles.every(profile => !profile.running)}>
                    选择运行中
                  </Button>
                </div>
              </div>
              <div className="max-h-48 overflow-y-auto p-2">
                {sortedProfiles.length === 0 ? (
                  <div className="px-2 py-8 text-center text-sm text-[var(--color-text-muted)]">
                    暂无可绑定实例，请先在实例列表中创建浏览器实例。
                  </div>
                ) : (
                  <div className="grid gap-2 md:grid-cols-2">
                    {sortedProfiles.map(profile => {
                      const checked = form.profileIds.includes(profile.profileId)
                      return (
                        <label
                          key={profile.profileId}
                          className="flex cursor-pointer items-center gap-3 rounded-lg border border-[var(--color-border-muted)] px-3 py-2 hover:bg-[var(--color-bg-muted)]"
                        >
                          <input
                            type="checkbox"
                            checked={checked}
                            onChange={() => toggleProfile(profile.profileId)}
                            className="h-4 w-4 rounded border-[var(--color-border-default)]"
                          />
                          <span className="min-w-0 flex-1">
                            <span className="block truncate text-sm text-[var(--color-text-primary)]">{profileDisplayLabel(profile, profile.profileId)}</span>
                            <span className="block truncate text-xs text-[var(--color-text-muted)]">{profile.profileId}</span>
                          </span>
                          <Badge variant={profile.running ? 'success' : 'default'} size="sm">
                            {profile.running ? '运行中' : '停止'}
                          </Badge>
                        </label>
                      )
                    })}
                  </div>
                )}
              </div>
            </div>}
          </FormItem>

          {selectedInstanceCount > 1 ? (
            <FormItem label="多实例运行类型" required>
              <div className="grid gap-2 sm:grid-cols-2">
                <button
                  type="button"
                  onClick={() => updateForm('instanceRunMode', 'sequential')}
                  className={[
                    'rounded-lg border px-3 py-3 text-left transition-colors',
                    form.instanceRunMode === 'sequential'
                      ? 'border-[var(--color-accent)] bg-[var(--color-accent-muted)] text-[var(--color-accent)]'
                      : 'border-[var(--color-border-default)] text-[var(--color-text-secondary)] hover:bg-[var(--color-bg-muted)]',
                  ].join(' ')}
                >
                  <span className="block text-sm font-medium">顺序运行</span>
                  <span className="mt-1 block text-xs text-[var(--color-text-secondary)]">一个实例完成后再执行下一个</span>
                </button>
                <button
                  type="button"
                  onClick={() => updateForm('instanceRunMode', 'parallel')}
                  className={[
                    'rounded-lg border px-3 py-3 text-left transition-colors',
                    form.instanceRunMode === 'parallel'
                      ? 'border-[var(--color-accent)] bg-[var(--color-accent-muted)] text-[var(--color-accent)]'
                      : 'border-[var(--color-border-default)] text-[var(--color-text-secondary)] hover:bg-[var(--color-bg-muted)]',
                  ].join(' ')}
                >
                  <span className="block text-sm font-medium">并发运行</span>
                  <span className="mt-1 block text-xs text-[var(--color-text-secondary)]">多个实例同时运行同一个工作流</span>
                </button>
              </div>
            </FormItem>
          ) : null}

          <div className="grid gap-4 md:grid-cols-2">
            <FormItem label="RPA 任务类型" required>
              <Select
                value={form.taskType}
                onChange={event => updateForm('taskType', event.target.value as RpaTaskType)}
                options={[
                  { value: 'immediate', label: '立即执行' },
                  { value: 'scheduled', label: '定时任务' },
                  { value: 'loop', label: '循环任务' },
                ]}
              />
            </FormItem>
            {(form.taskType === 'scheduled' || form.taskType === 'loop') ? (
              <FormItem label="开始时间" required>
                <Input type="datetime-local" value={form.startTime} onChange={event => updateForm('startTime', event.target.value)} />
              </FormItem>
            ) : (
              <FormItem label="开始时间">
                <Input disabled value="立即执行任务由操作栏手动触发" />
              </FormItem>
            )}
          </div>

          {form.taskType === 'loop' ? (
            <div className="grid gap-4 md:grid-cols-2">
              <FormItem label="循环间隔" required>
                <Input type="number" min={1} value={form.intervalValue} onChange={event => updateForm('intervalValue', event.target.value)} />
              </FormItem>
              <FormItem label="间隔单位" required>
                <Select
                  value={form.intervalUnit}
                  onChange={event => updateForm('intervalUnit', event.target.value as RpaIntervalUnit)}
                  options={[
                    { value: 'minute', label: '分钟' },
                    { value: 'hour', label: '小时' },
                    { value: 'day', label: '天' },
                  ]}
                />
              </FormItem>
            </div>
          ) : null}

          <FormItem label="失败时由 AI 接管" hint="覆盖工作流设置中的同名开关；默认表示跟随工作流设置">
            <Select
              value={form.aiTakeoverOverride}
              onChange={event => updateForm('aiTakeoverOverride', event.target.value as 'default' | 'on' | 'off')}
              options={[
                { value: 'default', label: '跟随工作流设置' },
                { value: 'on', label: '开启（覆盖）' },
                { value: 'off', label: '关闭（覆盖）' },
              ]}
            />
          </FormItem>

          <FormItem label="备注">
            <Textarea
              value={form.remark}
              onChange={event => updateForm('remark', event.target.value)}
              rows={3}
              placeholder="记录任务目的、执行限制或业务备注"
            />
          </FormItem>
        </form>
      </Modal>

      <Modal
        open={Boolean(recordsTarget)}
        onClose={closeRecordsModal}
        title="执行记录"
        width="820px"
        footer={<Button type="button" variant="secondary" onClick={closeRecordsModal}>关闭</Button>}
      >
        {recordsTarget ? (
          <div className="space-y-4">
            <div className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] px-3 py-2">
              <div>
                <div className="text-sm font-medium text-[var(--color-text-primary)]">{recordsTarget.taskName}</div>
                <div className="mt-1 text-xs text-[var(--color-text-muted)]">工作流 ID：{recordsTarget.workflowId}</div>
              </div>
              <Button size="sm" variant="ghost" onClick={() => void loadRunRecords(recordsTarget.taskId)} loading={recordsLoading}>
                {!recordsLoading ? <RefreshCw className="h-3.5 w-3.5" /> : null}
                刷新
              </Button>
            </div>
            {recordsLoading ? (
              <div className="py-10 text-center text-sm text-[var(--color-text-muted)]">正在加载运行记录...</div>
            ) : runRecords.length === 0 ? (
              <div className="py-10 text-center text-sm text-[var(--color-text-muted)]">暂无运行记录，可以在操作栏点击“运行”。</div>
            ) : (
              <div className="space-y-3">
                {runRecords.map(run => (
                  <div key={run.runId} className="rounded-lg border border-[var(--color-border-muted)] px-3 py-3">
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <div className="flex min-w-0 items-center gap-2">
                        <Badge variant={runStatusVariant(run.status)}>{runStatusText[run.status] || run.status}</Badge>
                        <span className="truncate text-sm text-[var(--color-text-primary)]">{formatDateTime(run.startedAt || run.createdAt)}</span>
                      </div>
                      <span className="text-xs text-[var(--color-text-muted)]">{run.durationMs} ms</span>
                    </div>
                    <div className="mt-2 text-xs text-[var(--color-text-muted)]">
                      {run.instanceRunMode === 'parallel' ? '并发运行' : '顺序运行'} / {run.triggerType === 'manual' ? '手动触发' : run.triggerType}
                    </div>
                    {run.error ? (
                      <div className="mt-2 rounded-md bg-[var(--color-bg-secondary)] px-2 py-1.5 text-xs text-[var(--color-warning)]">
                        {run.error}
                      </div>
                    ) : null}
                    <div className="mt-3 space-y-2">
                      {run.instances.map(instance => {
                        const profileLabel = instance.profileId ? profileDisplayLabel(profilesById.get(instance.profileId), instance.profileId) : '实例尚未创建'
                        const designerRun = instance.designerRunId ? designerRunDetails[instance.designerRunId] : null
                        const visibleSteps = designerRun?.steps.slice(0, 6) || []
                        return (
                          <div key={instance.runInstanceId} className="rounded-md bg-[var(--color-bg-secondary)] px-2 py-2">
                            <div className="flex flex-wrap items-center justify-between gap-2">
                              <div className="min-w-0">
                                <div className="truncate text-xs font-medium text-[var(--color-text-primary)]" title={profileLabel}>{profileLabel}</div>
                                <div className="mt-0.5 truncate text-xs text-[var(--color-text-muted)]" title={instance.profileId}>{instance.profileId}</div>
                                {instance.instanceTemplateId && <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">来源模板：{instanceTemplates.find(template => template.templateId === instance.instanceTemplateId)?.name || instance.instanceTemplateId}</div>}
                              </div>
                              <div className="flex items-center gap-2">
                                <Badge size="sm" variant={runStatusVariant(instance.status)}>{runStatusText[instance.status] || instance.status}</Badge>
                                <span className="text-xs text-[var(--color-text-muted)]">{instance.durationMs} ms</span>
                              </div>
                            </div>
                            {instance.designerRunId ? (
                              <div className="mt-2 rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-primary)] px-2 py-2">
                                <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
                                  <span className="font-mono text-[var(--color-text-secondary)]" title={instance.designerRunId}>{instance.designerRunId}</span>
                                  <div className="flex items-center gap-2">
                                    <Badge size="sm" variant={runStatusVariant((instance.designerStatus || instance.status) as ProtoRpaRunStatus)}>
                                      {runStatusText[(instance.designerStatus || instance.status) as ProtoRpaRunStatus] || instance.designerStatus || instance.status}
                                    </Badge>
                                    <span className="text-[var(--color-text-muted)]">{instance.designerStepCount || designerRun?.steps.length || 0} steps</span>
                                    <AiTakeoverBadge steps={designerRun?.steps || []} />
                                  </div>
                                </div>
                                {designerRun?.warnings && designerRun.warnings.length > 0 ? (
                                  <div className="mt-1 text-[10px] text-[var(--color-warning)]" title={designerRun.warnings.join('；')}>
                                    {designerRun.warnings.length} 条运行告警
                                  </div>
                                ) : null}
                                {designerLogsLoading && !designerRun ? (
                                  <div className="mt-2 text-xs text-[var(--color-text-muted)]">正在加载 Designer step log...</div>
                                ) : visibleSteps.length > 0 ? (
                                  <div className="mt-2 space-y-1">
                                    {visibleSteps.map(step => (
                                      <div key={step.stepId || `${step.nodeId}-${step.startedAt}`} className="grid gap-2 rounded bg-[var(--color-bg-secondary)] px-2 py-1.5 text-xs md:grid-cols-[90px_minmax(0,1fr)_70px]">
                                        <Badge size="sm" variant={designerStepStatusVariant(step.status)}>{designerStepStatusText(step.status)}</Badge>
                                        <span className="truncate text-[var(--color-text-primary)]" title={`${step.nodeLabel || step.nodeType} / ${step.nodeId}`}>
                                          {step.nodeLabel || step.nodeType || step.nodeId}
                                        </span>
                                        <span className="text-right text-[var(--color-text-muted)]">{step.durationMs} ms</span>
                                        {step.error ? <div className="md:col-span-3 truncate text-[var(--color-warning)]" title={step.error}>{step.error}</div> : null}
                                      </div>
                                    ))}
                                    {designerRun && designerRun.steps.length > visibleSteps.length ? (
                                      <div className="text-xs text-[var(--color-text-muted)]">还有 {designerRun.steps.length - visibleSteps.length} 个步骤，可在 Designer 日志页查看完整详情。</div>
                                    ) : null}
                                  </div>
                                ) : (
                                  <div className="mt-2 text-xs text-[var(--color-text-muted)]">暂无可展示的 Designer step log。</div>
                                )}
                              </div>
                            ) : (
                              <div className="mt-2 text-xs text-[var(--color-text-muted)]">未关联 Designer Run。</div>
                            )}
                          </div>
                        )
                      })}
                    </div>
                  </div>
                ))}
              </div>
            )}
          </div>
        ) : null}
      </Modal>

      <ConfirmModal
        open={Boolean(deleteTarget)}
        onClose={() => setDeleteTarget(null)}
        onConfirm={() => {
          if (deleteTarget) deleteTask(deleteTarget)
        }}
        title="删除 RPA 任务"
        content={deleteTarget ? `确定删除「${deleteTarget.taskName}」吗？删除后无法恢复。` : ''}
        confirmText="删除"
        danger
      />
    </div>
  )
}

function RpaStat({ label, value }: { label: string; value: number }) {
  return (
    <div className="rounded-lg border border-[var(--color-border-default)] bg-[var(--color-bg-surface)] px-4 py-3">
      <div className="flex items-center justify-between gap-3">
        <span className="text-sm text-[var(--color-text-muted)]">{label}</span>
        <Clock className="h-4 w-4 text-[var(--color-text-muted)]" />
      </div>
      <div className="mt-2 text-2xl font-semibold text-[var(--color-text-primary)]">{value}</div>
    </div>
  )
}

function runStatusVariant(status: string): 'default' | 'success' | 'error' | 'warning' | 'info' {
  if (status === 'success') return 'success'
  if (status === 'failed') return 'error'
  if (status === 'partial_failed') return 'warning'
  if (status === 'running') return 'info'
  return 'default'
}

function designerStepStatusText(status: string): string {
  if (status === 'success') return '成功'
  if (status === 'failed') return '失败'
  if (status === 'skipped') return '跳过'
  if (status === 'paused') return '暂停'
  if (status === 'cancelled') return '取消'
  return status || '未知'
}

function designerStepStatusVariant(status: string): 'default' | 'success' | 'error' | 'warning' | 'info' {
  if (status === 'success') return 'success'
  if (status === 'failed') return 'error'
  if (status === 'skipped' || status === 'paused') return 'warning'
  if (status === 'cancelled') return 'default'
  return 'info'
}

function positiveIntFromText(value: string, fallback: number): number {
  const next = Math.round(Number(value))
  if (!Number.isFinite(next) || next <= 0) return fallback
  return next
}

function nonNegativeIntFromText(value: string, fallback: number): number {
  const next = Math.round(Number(value))
  if (!Number.isFinite(next) || next < 0) return fallback
  return next
}

function errorToMessage(error: unknown, fallback: string): string {
  const details = error && typeof error === 'object' && 'details' in error
    ? String((error as { details?: unknown }).details || '').trim()
    : ''
  if (details) return details
  if (error instanceof Error && error.message) return error.message
  if (typeof error === 'string' && error.trim()) return error
  return fallback
}

// AI 失败接管统计徽标：从已加载的 Designer 步骤日志统计接管步骤结果（P1-5）。
function AiTakeoverBadge({ steps }: { steps: ProtoRpaDesignerStepLog[] }) {
  const takeoverSteps = steps.filter(step => step.nodeType === 'ai-agent-takeover' || step.nodeType === 'ai-agent-progress')
  const succeeded = takeoverSteps.filter(step => step.status === 'success').length
  const pending = takeoverSteps.filter(step => step.status !== 'success').length
  if (takeoverSteps.length === 0) return null
  const label = succeeded > 0 ? `AI 接管 ${succeeded} 次成功` : `AI 接管 ${pending} 次待人工`
  return (
    <span
      className="rounded border border-[var(--color-warning)]/40 bg-[var(--color-warning)]/15 px-1.5 py-0.5 text-[10px] text-[var(--color-warning)]"
      title={pending > 0 ? `${succeeded} 次成功 / ${pending} 次待人工` : '全部成功'}
    >
      {label}
    </span>
  )
}
