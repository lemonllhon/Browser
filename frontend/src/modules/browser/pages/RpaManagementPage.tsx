import { FormEvent, useMemo, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import {
  Clock,
  ExternalLink,
  FileText,
  Pencil,
  Play,
  Plus,
  Power,
  PowerOff,
  RefreshCw,
  Search,
  Trash2,
  Workflow,
} from 'lucide-react'
import { Badge, Button, Card, ConfirmModal, FormItem, Input, Modal, Select, Table, Textarea, toast } from '../../../shared/components'
import type { TableColumn } from '../../../shared/components/Table'
import { isProtoIpcAvailable, openRpaDesignerWindow as openRpaDesignerNativeWindow } from '../../../shared/backend/client'
import type { BrowserProfile } from '../types'
import { refreshBrowserSharedData, useBrowserSharedData } from '../stores/browserSharedDataStore'

type RpaTaskType = 'immediate' | 'scheduled' | 'loop'
type RpaTaskStatus = 'pending' | 'success' | 'failed'
type RpaDisplayStatus = 'pending' | 'executed' | 'disabled'
type RpaInstanceRunMode = 'sequential' | 'parallel'
type RpaIntervalUnit = 'minute' | 'hour' | 'day'

type RpaWorkflowOption = {
  workflowId: string
  name: string
  remark: string
}

type RpaRunRecord = {
  runId: string
  taskName: string
  workflowId: string
  triggerType: 'manual' | 'scheduled' | 'loop'
  instanceRunMode: RpaInstanceRunMode
  profileIds: string[]
  status: 'success' | 'failed'
  startedAt: string
  endedAt: string
  durationMs: number
}

type RpaTask = {
  taskId: string
  taskName: string
  workflowId: string
  remark: string
  taskType: RpaTaskType
  startTime: string
  status: RpaTaskStatus
  enabled: boolean
  profileIds: string[]
  instanceRunMode: RpaInstanceRunMode
  intervalValue: number
  intervalUnit: RpaIntervalUnit
  createdAt: string
  updatedAt: string
  lastRunAt: string
  runCount: number
  runs: RpaRunRecord[]
}

type RpaTaskForm = {
  taskName: string
  workflowId: string
  profileIds: string[]
  instanceRunMode: RpaInstanceRunMode
  remark: string
  taskType: RpaTaskType
  startTime: string
  intervalValue: string
  intervalUnit: RpaIntervalUnit
}

type RpaTaskModalState = {
  open: boolean
  mode: 'create' | 'edit'
  task: RpaTask | null
}

const RPA_TASK_STORAGE_KEY = 'trace:rpa:tasks:v1'

const WORKFLOW_OPTIONS: RpaWorkflowOption[] = [
  {
    workflowId: 'wf-login-check',
    name: '登录状态检查',
    remark: '打开目标站点并检查账号是否仍保持登录',
  },
  {
    workflowId: 'wf-product-sync',
    name: '商品数据采集',
    remark: '打开商品页、读取页面字段并导出数据',
  },
  {
    workflowId: 'wf-message-reply',
    name: '站内信自动回复',
    remark: '读取待处理消息并按模板回复',
  },
]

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

function createEmptyForm(workflowId = WORKFLOW_OPTIONS[0]?.workflowId || ''): RpaTaskForm {
  return {
    taskName: '',
    workflowId,
    profileIds: [],
    instanceRunMode: 'sequential',
    remark: '',
    taskType: 'immediate',
    startTime: '',
    intervalValue: '10',
    intervalUnit: 'minute',
  }
}

function createId(prefix: string) {
  if (typeof crypto !== 'undefined' && 'randomUUID' in crypto) {
    return `${prefix}-${crypto.randomUUID()}`
  }
  return `${prefix}-${Date.now()}-${Math.random().toString(36).slice(2, 8)}`
}

function readStoredTasks(): RpaTask[] {
  try {
    const raw = localStorage.getItem(RPA_TASK_STORAGE_KEY)
    if (!raw) return []
    const parsed = JSON.parse(raw)
    return Array.isArray(parsed) ? parsed : []
  } catch {
    return []
  }
}

function writeStoredTasks(tasks: RpaTask[]) {
  localStorage.setItem(RPA_TASK_STORAGE_KEY, JSON.stringify(tasks))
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

function getWorkflowName(workflowId: string) {
  return WORKFLOW_OPTIONS.find(workflow => workflow.workflowId === workflowId)?.name || workflowId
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
    instanceRunMode: task.instanceRunMode,
    remark: task.remark,
    taskType: task.taskType,
    startTime: toLocalInputValue(task.startTime),
    intervalValue: String(task.intervalValue || 10),
    intervalUnit: task.intervalUnit || 'minute',
  }
}

function taskMatchesSearch(task: RpaTask, search: string, profilesById: Map<string, BrowserProfile>) {
  const query = search.trim().toLocaleLowerCase()
  if (!query) return true
  const profileLabels = task.profileIds.map(profileId => profileDisplayLabel(profilesById.get(profileId), profileId)).join(' ')
  const text = [
    task.taskName,
    task.workflowId,
    getWorkflowName(task.workflowId),
    task.remark,
    profileLabels,
  ].join(' ').toLocaleLowerCase()
  return text.includes(query)
}

export function RpaManagementPage() {
  const navigate = useNavigate()
  const sharedData = useBrowserSharedData(['profiles'])
  const profiles = sharedData.profiles
  const profilesLoading = sharedData.loading.profiles && !sharedData.loaded.profiles
  const [tasks, setTasksState] = useState<RpaTask[]>(() => readStoredTasks())
  const [search, setSearch] = useState('')
  const [typeFilter, setTypeFilter] = useState('all')
  const [statusFilter, setStatusFilter] = useState('all')
  const [taskModal, setTaskModal] = useState<RpaTaskModalState>({ open: false, mode: 'create', task: null })
  const [form, setForm] = useState<RpaTaskForm>(() => createEmptyForm())
  const [formError, setFormError] = useState('')
  const [deleteTarget, setDeleteTarget] = useState<RpaTask | null>(null)
  const [recordsTarget, setRecordsTarget] = useState<RpaTask | null>(null)
  const [refreshing, setRefreshing] = useState(false)
  const [designerLaunching, setDesignerLaunching] = useState(false)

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

  const filteredTasks = useMemo(() => {
    return tasks.filter(task => {
      if (typeFilter !== 'all' && task.taskType !== typeFilter) return false
      if (statusFilter !== 'all' && getDisplayStatus(task) !== statusFilter) return false
      return taskMatchesSearch(task, search, profilesById)
    })
  }, [profilesById, search, statusFilter, tasks, typeFilter])

  const stats = useMemo(() => {
    const disabled = tasks.filter(task => !task.enabled).length
    const executed = tasks.filter(task => task.enabled && getDisplayStatus(task) === 'executed').length
    const pending = tasks.filter(task => task.enabled && getDisplayStatus(task) === 'pending').length
    return { total: tasks.length, disabled, executed, pending }
  }, [tasks])

  function setTasks(next: RpaTask[] | ((prev: RpaTask[]) => RpaTask[])) {
    setTasksState(prev => {
      const resolved = typeof next === 'function' ? next(prev) : next
      writeStoredTasks(resolved)
      return resolved
    })
  }

  function updateForm<K extends keyof RpaTaskForm>(key: K, value: RpaTaskForm[K]) {
    setForm(prev => ({ ...prev, [key]: value }))
    setFormError('')
  }

  function openCreateModal() {
    setForm(createEmptyForm())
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
    if (!form.workflowId.trim()) return '请选择工作流 ID'
    if (form.profileIds.length === 0) return '请至少绑定一个实例'
    if ((form.taskType === 'scheduled' || form.taskType === 'loop') && !form.startTime) return '请选择开始时间'
    if (form.taskType === 'loop') {
      const intervalValue = Number(form.intervalValue)
      if (!Number.isFinite(intervalValue) || intervalValue <= 0) return '循环间隔必须大于 0'
    }
    if (form.profileIds.length > 1 && !form.instanceRunMode) return '请选择多实例运行类型'
    return ''
  }

  function handleSubmitTask(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const error = validateForm()
    if (error) {
      setFormError(error)
      return
    }

    const now = new Date().toISOString()
    const startTime = form.taskType === 'immediate' ? '' : fromLocalInputValue(form.startTime)
    const intervalValue = Math.max(1, Math.round(Number(form.intervalValue) || 10))
    const profileIds = form.profileIds
    const base = {
      taskName: form.taskName.trim(),
      workflowId: form.workflowId,
      remark: form.remark.trim(),
      taskType: form.taskType,
      startTime,
      profileIds,
      instanceRunMode: profileIds.length > 1 ? form.instanceRunMode : 'sequential',
      intervalValue,
      intervalUnit: form.intervalUnit,
      updatedAt: now,
    }

    if (taskModal.mode === 'edit' && taskModal.task) {
      setTasks(prev => prev.map(task => task.taskId === taskModal.task?.taskId ? { ...task, ...base } : task))
      toast.success('RPA 任务已修改')
    } else {
      const task: RpaTask = {
        taskId: createId('rpa-task'),
        ...base,
        status: 'pending',
        enabled: true,
        createdAt: now,
        lastRunAt: '',
        runCount: 0,
        runs: [],
      }
      setTasks(prev => [task, ...prev])
      toast.success('RPA 任务已创建')
    }
    closeTaskModal()
  }

  function deleteTask(task: RpaTask) {
    setTasks(prev => prev.filter(item => item.taskId !== task.taskId))
    toast.success('RPA 任务已删除')
  }

  function toggleTaskEnabled(task: RpaTask) {
    setTasks(prev => prev.map(item => {
      if (item.taskId !== task.taskId) return item
      return { ...item, enabled: !item.enabled, updatedAt: new Date().toISOString() }
    }))
    toast.success(task.enabled ? '任务已禁用' : '任务已启用')
  }

  function runTaskNow(task: RpaTask) {
    if (!task.enabled) {
      toast.warning('任务已禁用，请启用后再运行')
      return
    }
    if (task.profileIds.length === 0) {
      toast.error('任务未绑定实例，无法运行')
      return
    }
    const started = new Date()
    const durationMs = 680 + task.profileIds.length * 180
    const ended = new Date(started.getTime() + durationMs)
    const run: RpaRunRecord = {
      runId: createId('rpa-run'),
      taskName: task.taskName,
      workflowId: task.workflowId,
      triggerType: 'manual',
      instanceRunMode: task.instanceRunMode,
      profileIds: task.profileIds,
      status: 'success',
      startedAt: started.toISOString(),
      endedAt: ended.toISOString(),
      durationMs,
    }

    setTasks(prev => prev.map(item => {
      if (item.taskId !== task.taskId) return item
      return {
        ...item,
        status: 'success',
        lastRunAt: run.startedAt,
        runCount: item.runCount + 1,
        updatedAt: run.startedAt,
        runs: [run, ...item.runs].slice(0, 20),
      }
    }))
    toast.success(`已触发「${task.taskName}」`)
  }

  async function handleRefresh() {
    setRefreshing(true)
    try {
      await refreshBrowserSharedData(['profiles'], { silent: false })
      setTasksState(readStoredTasks())
      toast.success('RPA 任务列表已刷新')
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
          <div className="mt-1 truncate text-xs text-[var(--color-text-muted)]" title={getWorkflowName(record.workflowId)}>{getWorkflowName(record.workflowId)}</div>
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
      key: 'actions',
      title: '操作',
      width: 360,
      align: 'right',
      render: (_, record) => (
        <div className="flex flex-wrap items-center justify-end gap-1.5">
          <Button size="sm" variant="ghost" className="px-2" title="立即运行" onClick={() => runTaskNow(record)}>
            <Play className="h-3.5 w-3.5" />
            运行
          </Button>
          <Button size="sm" variant="ghost" className="px-2" title="查看记录" onClick={() => setRecordsTarget(record)}>
            <FileText className="h-3.5 w-3.5" />
            记录
          </Button>
          <Button size="sm" variant="ghost" className="px-2" title="打开工作流" onClick={() => openDesignerWindow(record.workflowId)}>
            <ExternalLink className="h-3.5 w-3.5" />
            工作流
          </Button>
          <Button size="sm" variant="ghost" className="px-2" title={record.enabled ? '禁用任务' : '启用任务'} onClick={() => toggleTaskEnabled(record)}>
            {record.enabled ? <PowerOff className="h-3.5 w-3.5" /> : <Power className="h-3.5 w-3.5" />}
            {record.enabled ? '禁用' : '启用'}
          </Button>
          <Button size="sm" variant="ghost" className="px-2" title="修改" onClick={() => openEditModal(record)}>
            <Pencil className="h-3.5 w-3.5" />
            修改
          </Button>
          <Button size="sm" variant="ghost" className="px-2 text-red-500 hover:text-red-600" title="删除" onClick={() => setDeleteTarget(record)}>
            <Trash2 className="h-3.5 w-3.5" />
            删除
          </Button>
        </div>
      ),
    },
  ]

  const selectedWorkflow = WORKFLOW_OPTIONS.find(workflow => workflow.workflowId === form.workflowId)

  return (
    <div className="space-y-5 animate-fade-in">
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <h1 className="text-xl font-semibold text-[var(--color-text-primary)]">RPA 管理</h1>
          <p className="mt-1 text-sm text-[var(--color-text-muted)]">
            管理 RPA 任务、绑定实例和执行方式；流程设计器将在后续完整复刻 Automa 能力。
          </p>
        </div>
        <div className="flex flex-wrap items-center justify-end gap-2">
          <Button size="sm" variant="secondary" onClick={() => openDesignerWindow()} loading={designerLaunching}>
            {!designerLaunching ? <Workflow className="h-4 w-4" /> : null}
            进入流程设计
          </Button>
          <Button size="sm" onClick={openCreateModal}>
            <Plus className="h-4 w-4" />
            新建 RPA 任务
          </Button>
        </div>
      </div>

      <div className="grid gap-3 md:grid-cols-4">
        <RpaStat label="任务总数" value={stats.total} />
        <RpaStat label="未开始" value={stats.pending} />
        <RpaStat label="已执行" value={stats.executed} />
        <RpaStat label="已禁用" value={stats.disabled} />
      </div>

      <Card title="RPA 任务列表" subtitle="第一阶段使用本地状态保存，后续接入 SQLite 和调度器">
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
          emptyText="暂无 RPA 任务。点击左上角“新建 RPA 任务”开始配置。"
          tableLayout="fixed"
          tableMinWidth="1440px"
          maxHeight="calc(100vh - 390px)"
        />
      </Card>

      <Modal
        open={taskModal.open}
        onClose={closeTaskModal}
        title={taskModal.mode === 'edit' ? '修改 RPA 任务' : '新建 RPA 任务'}
        width="760px"
        footer={
          <>
            <Button type="button" variant="secondary" onClick={closeTaskModal}>取消</Button>
            <Button type="submit" form="rpa-task-form">{taskModal.mode === 'edit' ? '保存修改' : '创建任务'}</Button>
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
                  { value: '', label: '请选择工作流' },
                  ...WORKFLOW_OPTIONS.map(workflow => ({ value: workflow.workflowId, label: `${workflow.workflowId} / ${workflow.name}` })),
                ]}
              />
            </FormItem>
          </div>

          {selectedWorkflow ? (
            <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] px-3 py-2 text-xs text-[var(--color-text-muted)]">
              {selectedWorkflow.remark}
            </div>
          ) : null}

          <FormItem label="绑定实例" required hint="选择一个或多个实例执行该任务">
            <div className="rounded-lg border border-[var(--color-border-default)] bg-[var(--color-bg-surface)]">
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
            </div>
          </FormItem>

          {form.profileIds.length > 1 ? (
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
                  <span className="mt-1 block text-xs opacity-80">一个实例完成后再执行下一个</span>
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
                  <span className="mt-1 block text-xs opacity-80">多个实例同时运行同一个工作流</span>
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
        onClose={() => setRecordsTarget(null)}
        title="执行记录"
        width="820px"
        footer={<Button type="button" variant="secondary" onClick={() => setRecordsTarget(null)}>关闭</Button>}
      >
        {recordsTarget ? (
          <div className="space-y-4">
            <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] px-3 py-2">
              <div className="text-sm font-medium text-[var(--color-text-primary)]">{recordsTarget.taskName}</div>
              <div className="mt-1 text-xs text-[var(--color-text-muted)]">工作流 ID：{recordsTarget.workflowId}</div>
            </div>
            {recordsTarget.runs.length === 0 ? (
              <div className="py-10 text-center text-sm text-[var(--color-text-muted)]">暂无执行记录，可以在操作栏点击“运行”。</div>
            ) : (
              <div className="space-y-2">
                {recordsTarget.runs.map(run => {
                  const labels = run.profileIds.map(profileId => profileDisplayLabel(profilesById.get(profileId), profileId))
                  return (
                    <div key={run.runId} className="rounded-lg border border-[var(--color-border-muted)] px-3 py-3">
                      <div className="flex flex-wrap items-center justify-between gap-2">
                        <div className="flex items-center gap-2">
                          <Badge variant={run.status === 'success' ? 'success' : 'error'}>{run.status === 'success' ? '成功' : '失败'}</Badge>
                          <span className="text-sm text-[var(--color-text-primary)]">{formatDateTime(run.startedAt)}</span>
                        </div>
                        <span className="text-xs text-[var(--color-text-muted)]">{run.durationMs} ms</span>
                      </div>
                      <div className="mt-2 text-xs text-[var(--color-text-muted)]">
                        {run.instanceRunMode === 'parallel' ? '并发运行' : '顺序运行'} / {labels.join('、')}
                      </div>
                    </div>
                  )
                })}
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
        content={deleteTarget ? `确定删除「${deleteTarget.taskName}」吗？删除后本地执行记录也会一并移除。` : ''}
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
