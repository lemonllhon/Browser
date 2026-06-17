import { FormEvent, PointerEvent as ReactPointerEvent, useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import {
  ArrowLeft,
  Blocks,
  CheckCircle2,
  Clock,
  Copy,
  Database,
  FileText,
  GitBranch,
  Globe2,
  Keyboard,
  Link2,
  MousePointer2,
  Package,
  Pencil,
  Play,
  Plus,
  RefreshCw,
  Save,
  Search,
  Settings,
  Sparkles,
  Square,
  Timer,
  Trash2,
  Workflow,
  type LucideIcon,
} from 'lucide-react'
import { Badge, Button, ConfirmModal, FormItem, Input, Modal, Select, Textarea, toast } from '../../../shared/components'
import {
  createRpaWorkflow,
  deleteRpaWorkflow,
  getRpaElementSelectorResult,
  listRpaWorkflows,
  startRpaDesignerSession,
  startRpaElementSelector,
  stopRpaElementSelector,
  updateRpaWorkflow,
  type ProtoRpaDesignerSessionInfo,
  type ProtoRpaElementSelectorResult,
  type ProtoRpaWorkflow,
  type ProtoRpaWorkflowInput,
} from '../../../shared/backend/client'
import { useBrowserSharedData } from '../stores/browserSharedDataStore'

type DesignerTabKey = 'workflows' | 'packages' | 'plans' | 'storage' | 'logs' | 'settings' | 'elementSelector'
type SaveStatus = 'idle' | 'dirty' | 'saving' | 'saved'

type DesignerTab = {
  key: DesignerTabKey
  label: string
  description: string
  icon: LucideIcon
}

type RpaBlockType =
  | 'trigger.start'
  | 'browser.openUrl'
  | 'event.click'
  | 'form.input'
  | 'wait.time'
  | 'data.extractText'
  | 'logic.condition'
  | 'http.request'
  | 'screenshot.capture'

type WorkflowNode = {
  id: string
  type: RpaBlockType
  label: string
  x: number
  y: number
  config: Record<string, string>
}

type WorkflowEdge = {
  id: string
  source: string
  target: string
}

type WorkflowDefinition = {
  schemaVersion: number
  nodes: WorkflowNode[]
  edges: WorkflowEdge[]
  variables: Record<string, string>
  settings: Record<string, string>
}

type DragState = {
  nodeId: string
  pointerId: number
  startX: number
  startY: number
  nodeX: number
  nodeY: number
}

type BlockTemplate = {
  type: RpaBlockType
  label: string
  group: string
  icon: LucideIcon
  description: string
  defaultConfig: Record<string, string>
}

const designerTabs: DesignerTab[] = [
  { key: 'workflows', label: '工作流', description: '流程编排和调试入口', icon: Workflow },
  { key: 'packages', label: '包', description: '复用 block 和模板包', icon: Package },
  { key: 'plans', label: '计划', description: '定时与循环计划', icon: Clock },
  { key: 'storage', label: '存储', description: '变量、表格和凭据', icon: Database },
  { key: 'logs', label: '日志', description: '运行记录和步骤日志', icon: FileText },
  { key: 'settings', label: '设置', description: '运行器和工作台配置', icon: Settings },
  { key: 'elementSelector', label: '元素选择器', description: '页面元素拾取和选择器', icon: MousePointer2 },
]

const blockTemplates: BlockTemplate[] = [
  {
    type: 'trigger.start',
    label: '开始',
    group: '触发器',
    icon: Play,
    description: '工作流入口节点',
    defaultConfig: {},
  },
  {
    type: 'browser.openUrl',
    label: '打开网页',
    group: '浏览器',
    icon: Globe2,
    description: '打开或切换到指定 URL',
    defaultConfig: { url: 'https://example.com' },
  },
  {
    type: 'event.click',
    label: '点击元素',
    group: '页面事件',
    icon: MousePointer2,
    description: '按 CSS Selector 点击页面元素',
    defaultConfig: { selector: '', timeoutMs: '10000' },
  },
  {
    type: 'form.input',
    label: '输入文本',
    group: '页面事件',
    icon: Keyboard,
    description: '向输入框填充文本',
    defaultConfig: { selector: '', value: '', timeoutMs: '10000' },
  },
  {
    type: 'wait.time',
    label: '等待',
    group: '控制流',
    icon: Timer,
    description: '等待固定毫秒数',
    defaultConfig: { durationMs: '1000' },
  },
  {
    type: 'data.extractText',
    label: '获取文本',
    group: '数据',
    icon: FileText,
    description: '读取页面元素文本并写入变量',
    defaultConfig: { selector: '', variableName: 'text' },
  },
  {
    type: 'logic.condition',
    label: '条件判断',
    group: '控制流',
    icon: GitBranch,
    description: '根据表达式决定下一步',
    defaultConfig: { expression: '' },
  },
  {
    type: 'http.request',
    label: 'HTTP 请求',
    group: '网络',
    icon: Link2,
    description: '发送 HTTP 请求并读取响应',
    defaultConfig: { method: 'GET', url: '' },
  },
  {
    type: 'screenshot.capture',
    label: '截图',
    group: '浏览器',
    icon: Square,
    description: '保存当前页面截图',
    defaultConfig: { fullPage: 'true' },
  },
]

const defaultDefinition: WorkflowDefinition = {
  schemaVersion: 1,
  nodes: [],
  edges: [],
  variables: {},
  settings: {},
}

function createStarterDefinition(): WorkflowDefinition {
  return {
    ...defaultDefinition,
    nodes: [
      {
        id: makeNodeID('trigger.start'),
        type: 'trigger.start',
        label: '开始',
        x: 120,
        y: 160,
        config: {},
      },
    ],
    edges: [],
  }
}

export function RpaDesignerPage() {
  const navigate = useNavigate()
  const { workflowId } = useParams()
  const [activeTab, setActiveTab] = useState<DesignerTabKey>('workflows')
  const [workflows, setWorkflows] = useState<ProtoRpaWorkflow[]>([])
  const [workflowsLoading, setWorkflowsLoading] = useState(true)
  const [workflowModalOpen, setWorkflowModalOpen] = useState(false)
  const [deleteTarget, setDeleteTarget] = useState<ProtoRpaWorkflow | null>(null)
  const [search, setSearch] = useState('')
  const [definition, setDefinition] = useState<WorkflowDefinition>(() => createStarterDefinition())
  const [selectedNodeId, setSelectedNodeId] = useState('')
  const [connectSourceId, setConnectSourceId] = useState('')
  const [saveStatus, setSaveStatus] = useState<SaveStatus>('idle')
  const [actionBusy, setActionBusy] = useState('')
  const activeTabMeta = useMemo(() => designerTabs.find(tab => tab.key === activeTab) || designerTabs[0], [activeTab])

  useEffect(() => {
    void loadWorkflows()
  }, [])

  const activeWorkflow = useMemo(() => workflows.find(item => item.workflowId === workflowId) || null, [workflowId, workflows])
  const filteredWorkflows = useMemo(() => {
    const query = search.trim().toLowerCase()
    if (!query) return workflows
    return workflows.filter(workflow => [workflow.name, workflow.workflowId, workflow.remark].join(' ').toLowerCase().includes(query))
  }, [search, workflows])

  useEffect(() => {
    if (!workflowId) {
      setDefinition(createStarterDefinition())
      setSelectedNodeId('')
      setSaveStatus('idle')
      return
    }
    if (!activeWorkflow) return
    const parsed = parseWorkflowDefinition(activeWorkflow.definitionJson)
    setDefinition(parsed)
    setSelectedNodeId(parsed.nodes[0]?.id || '')
    setSaveStatus('saved')
  }, [activeWorkflow, workflowId])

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

  function updateDefinition(updater: (current: WorkflowDefinition) => WorkflowDefinition) {
    setDefinition(current => updater(current))
    setSaveStatus('dirty')
  }

  function handleWorkflowCreated(workflow: ProtoRpaWorkflow) {
    setWorkflows(prev => [workflow, ...prev.filter(item => item.workflowId !== workflow.workflowId)])
    setWorkflowModalOpen(false)
    setActiveTab('workflows')
    navigate(`/browser/rpa/designer/${encodeURIComponent(workflow.workflowId)}`)
  }

  async function saveWorkflow(nextInput?: Partial<ProtoRpaWorkflowInput>) {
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
        definitionJson: nextInput?.definitionJson ?? stringifyWorkflowDefinition(definition),
      })
      if (updated) {
        setWorkflows(prev => prev.map(item => item.workflowId === updated.workflowId ? updated : item))
        setSaveStatus('saved')
        toast.success('工作流已保存')
      }
    } catch (error) {
      setSaveStatus('dirty')
      toast.error(errorToMessage(error, '保存工作流失败'))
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
        setWorkflows(prev => [created, ...prev])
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
        setWorkflows(prev => prev.filter(item => item.workflowId !== workflow.workflowId))
        if (workflowId === workflow.workflowId) navigate('/browser/rpa/designer')
        toast.success('工作流已删除')
      }
    } catch (error) {
      toast.error(errorToMessage(error, '删除工作流失败'))
    } finally {
      setActionBusy('')
    }
  }

  const selectedNode = useMemo(
    () => definition.nodes.find(node => node.id === selectedNodeId) || null,
    [definition.nodes, selectedNodeId],
  )

  return (
    <div className="space-y-4 animate-fade-in">
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <div className="inline-flex items-center gap-2 rounded-lg bg-[var(--color-accent-muted)] px-2.5 py-1 text-xs font-medium text-[var(--color-accent)]">
            <Workflow className="h-3.5 w-3.5" />
            Lemon-like Designer
          </div>
          <h1 className="mt-3 text-xl font-semibold text-[var(--color-text-primary)]">RPA 设计工作台</h1>
          <p className="mt-1 text-sm text-[var(--color-text-muted)]">工作流 / 包 / 计划 / 存储 / 日志 / 设置 / 元素选择器</p>
        </div>
        <div className="flex flex-wrap items-center justify-end gap-2">
          <Button size="sm" variant="secondary" onClick={() => navigate('/browser/rpa')}>
            <ArrowLeft className="h-4 w-4" />
            返回 RPA 管理
          </Button>
          <Button size="sm" variant="secondary" onClick={() => void loadWorkflows(true)} loading={workflowsLoading}>
            {!workflowsLoading ? <RefreshCw className="h-4 w-4" /> : null}
            刷新
          </Button>
          <Button size="sm" onClick={() => setWorkflowModalOpen(true)}>
            <Plus className="h-4 w-4" />
            新建工作流
          </Button>
        </div>
      </div>

      <div className="grid gap-4 xl:grid-cols-[238px_minmax(0,1fr)]">
        <nav className="rounded-xl border border-[var(--color-border-default)] bg-[var(--color-bg-surface)] p-2">
          {designerTabs.map(tab => {
            const Icon = tab.icon
            const active = activeTab === tab.key
            return (
              <button
                key={tab.key}
                type="button"
                onClick={() => setActiveTab(tab.key)}
                className={[
                  'flex w-full items-start gap-3 rounded-lg px-3 py-3 text-left transition-colors',
                  active
                    ? 'bg-[var(--color-accent-muted)] text-[var(--color-accent)]'
                    : 'text-[var(--color-text-secondary)] hover:bg-[var(--color-bg-muted)]',
                ].join(' ')}
              >
                <Icon className="mt-0.5 h-4 w-4 shrink-0" />
                <span className="min-w-0">
                  <span className="block text-sm font-medium">{tab.label}</span>
                  <span className="mt-0.5 block text-xs opacity-75">{tab.description}</span>
                </span>
              </button>
            )
          })}
        </nav>

        <section className="min-w-0 rounded-xl border border-[var(--color-border-default)] bg-[var(--color-bg-surface)]">
          <div className="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--color-border-muted)] px-5 py-4">
            <div>
              <h2 className="text-base font-semibold text-[var(--color-text-primary)]">{activeTabMeta.label}</h2>
              <p className="mt-0.5 text-xs text-[var(--color-text-muted)]">{activeTabMeta.description}</p>
            </div>
            <div className="flex flex-wrap items-center justify-end gap-2">
              {activeTab === 'workflows' && activeWorkflow ? (
                <>
                  <Badge variant={saveStatus === 'dirty' ? 'warning' : saveStatus === 'saving' ? 'info' : 'success'}>
                    {saveStatusText(saveStatus)}
                  </Badge>
                  <Button size="sm" variant="secondary" onClick={() => toast.info('Designer 试运行将在 Phase 5 接入')}>
                    <Play className="h-3.5 w-3.5" />
                    试运行
                  </Button>
                  <Button size="sm" onClick={() => void saveWorkflow()} loading={actionBusy === 'save'} disabled={saveStatus !== 'dirty' && saveStatus !== 'idle'}>
                    {actionBusy !== 'save' ? <Save className="h-3.5 w-3.5" /> : null}
                    保存
                  </Button>
                </>
              ) : null}
              <div className="relative min-w-[220px]">
                <Search className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--color-text-muted)]" />
                <Input className="pl-9" placeholder="搜索工作流" value={search} onChange={event => setSearch(event.target.value)} />
              </div>
            </div>
          </div>

          <div className="p-4">
            {activeTab === 'workflows' ? (
              <WorkflowsPanel
                workflows={filteredWorkflows}
                loading={workflowsLoading}
                activeWorkflow={activeWorkflow}
                definition={definition}
                selectedNode={selectedNode}
                selectedNodeId={selectedNodeId}
                connectSourceId={connectSourceId}
                actionBusy={actionBusy}
                onOpenWorkflow={workflow => navigate(`/browser/rpa/designer/${encodeURIComponent(workflow.workflowId)}`)}
                onCreate={() => setWorkflowModalOpen(true)}
                onDuplicate={workflow => void duplicateWorkflow(workflow)}
                onDelete={workflow => setDeleteTarget(workflow)}
                onDefinitionChange={updateDefinition}
                onSelectNode={setSelectedNodeId}
                onConnectSourceChange={setConnectSourceId}
                onSaveMeta={saveWorkflow}
              />
            ) : null}
            {activeTab === 'packages' ? <PackagesPanel /> : null}
            {activeTab === 'plans' ? <PlansPanel /> : null}
            {activeTab === 'storage' ? <StoragePanel definition={definition} /> : null}
            {activeTab === 'logs' ? <LogsPanel /> : null}
            {activeTab === 'settings' ? <SettingsPanel /> : null}
            {activeTab === 'elementSelector' ? <ElementSelectorPanel /> : null}
          </div>
        </section>
      </div>

      <WorkflowCreateModal
        open={workflowModalOpen}
        onClose={() => setWorkflowModalOpen(false)}
        onCreated={handleWorkflowCreated}
      />

      <ConfirmModal
        open={Boolean(deleteTarget)}
        onClose={() => setDeleteTarget(null)}
        onConfirm={() => {
          if (deleteTarget) void deleteWorkflow(deleteTarget)
        }}
        title="删除工作流"
        content={deleteTarget ? `确定删除「${deleteTarget.name}」吗？已被 RPA 任务引用的工作流无法删除。` : ''}
        confirmText="删除"
        danger
      />
    </div>
  )
}

function WorkflowsPanel({
  workflows,
  loading,
  activeWorkflow,
  definition,
  selectedNode,
  selectedNodeId,
  connectSourceId,
  actionBusy,
  onOpenWorkflow,
  onCreate,
  onDuplicate,
  onDelete,
  onDefinitionChange,
  onSelectNode,
  onConnectSourceChange,
  onSaveMeta,
}: {
  workflows: ProtoRpaWorkflow[]
  loading: boolean
  activeWorkflow: ProtoRpaWorkflow | null
  definition: WorkflowDefinition
  selectedNode: WorkflowNode | null
  selectedNodeId: string
  connectSourceId: string
  actionBusy: string
  onOpenWorkflow: (workflow: ProtoRpaWorkflow) => void
  onCreate: () => void
  onDuplicate: (workflow: ProtoRpaWorkflow) => void
  onDelete: (workflow: ProtoRpaWorkflow) => void
  onDefinitionChange: (updater: (current: WorkflowDefinition) => WorkflowDefinition) => void
  onSelectNode: (nodeId: string) => void
  onConnectSourceChange: (nodeId: string) => void
  onSaveMeta: (input?: Partial<ProtoRpaWorkflowInput>) => Promise<void>
}) {
  if (loading) {
    return <EmptyDashboardState icon={<RefreshCw className="h-5 w-5 animate-spin" />} title="正在加载工作流" description="正在读取 SQLite 中的 RPA 工作流目录。" />
  }

  return (
    <div className="grid min-h-[640px] gap-4 2xl:grid-cols-[300px_minmax(0,1fr)_320px]">
      <WorkflowListPanel
        workflows={workflows}
        activeWorkflow={activeWorkflow}
        actionBusy={actionBusy}
        onOpenWorkflow={onOpenWorkflow}
        onCreate={onCreate}
        onDuplicate={onDuplicate}
        onDelete={onDelete}
      />
      <DesignerCanvas
        workflow={activeWorkflow}
        definition={definition}
        selectedNodeId={selectedNodeId}
        connectSourceId={connectSourceId}
        onDefinitionChange={onDefinitionChange}
        onSelectNode={onSelectNode}
        onConnectSourceChange={onConnectSourceChange}
      />
      <NodeConfigPanel
        workflow={activeWorkflow}
        definition={definition}
        node={selectedNode}
        onSaveMeta={onSaveMeta}
        onDefinitionChange={onDefinitionChange}
        onSelectNode={onSelectNode}
      />
    </div>
  )
}

function WorkflowListPanel({
  workflows,
  activeWorkflow,
  actionBusy,
  onOpenWorkflow,
  onCreate,
  onDuplicate,
  onDelete,
}: {
  workflows: ProtoRpaWorkflow[]
  activeWorkflow: ProtoRpaWorkflow | null
  actionBusy: string
  onOpenWorkflow: (workflow: ProtoRpaWorkflow) => void
  onCreate: () => void
  onDuplicate: (workflow: ProtoRpaWorkflow) => void
  onDelete: (workflow: ProtoRpaWorkflow) => void
}) {
  if (workflows.length === 0) {
    return (
      <div className="rounded-lg border border-dashed border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] p-5">
        <EmptyDashboardState icon={<Workflow className="h-5 w-5" />} title="暂无工作流" description="创建一个工作流后即可进入画布。" />
        <Button className="mt-4 w-full" onClick={onCreate}>
          <Plus className="h-4 w-4" />
          新建工作流
        </Button>
      </div>
    )
  }

  return (
    <div className="rounded-lg border border-[var(--color-border-muted)]">
      <div className="flex items-center justify-between gap-2 border-b border-[var(--color-border-muted)] px-3 py-3">
        <div>
          <div className="text-sm font-semibold text-[var(--color-text-primary)]">工作流目录</div>
          <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">{workflows.length} 个 workflow</div>
        </div>
        <Button size="sm" variant="ghost" onClick={onCreate}>
          <Plus className="h-3.5 w-3.5" />
          新建
        </Button>
      </div>
      <div className="max-h-[584px] overflow-auto p-2">
        {workflows.map(workflow => {
          const active = activeWorkflow?.workflowId === workflow.workflowId
          const definition = parseWorkflowDefinition(workflow.definitionJson)
          return (
            <div
              key={workflow.workflowId}
              className={[
                'mb-2 rounded-lg border px-3 py-3 transition-colors',
                active
                  ? 'border-[var(--color-accent)] bg-[var(--color-accent-muted)]'
                  : 'border-[var(--color-border-muted)] hover:bg-[var(--color-bg-muted)]',
              ].join(' ')}
            >
              <button type="button" className="block w-full min-w-0 text-left" onClick={() => onOpenWorkflow(workflow)}>
                <span className="block truncate text-sm font-medium text-[var(--color-text-primary)]">{workflow.name}</span>
                <span className="mt-1 block truncate font-mono text-xs text-[var(--color-text-muted)]">{workflow.workflowId}</span>
              </button>
              <div className="mt-2 flex flex-wrap items-center gap-1.5 text-xs text-[var(--color-text-muted)]">
                <Badge size="sm" variant={active ? 'info' : 'default'}>{definition.nodes.length} 节点</Badge>
                <span>{formatDesignerDateTime(workflow.updatedAt)}</span>
              </div>
              <div className="mt-2 flex items-center gap-1">
                <Button size="sm" variant="ghost" className="px-2" onClick={() => onOpenWorkflow(workflow)}>
                  <Pencil className="h-3.5 w-3.5" />
                  打开
                </Button>
                <Button size="sm" variant="ghost" className="px-2" onClick={() => onDuplicate(workflow)} loading={actionBusy === `duplicate:${workflow.workflowId}`}>
                  {actionBusy !== `duplicate:${workflow.workflowId}` ? <Copy className="h-3.5 w-3.5" /> : null}
                  复制
                </Button>
                <Button size="sm" variant="ghost" className="px-2 text-red-500 hover:text-red-600" onClick={() => onDelete(workflow)}>
                  <Trash2 className="h-3.5 w-3.5" />
                  删除
                </Button>
              </div>
            </div>
          )
        })}
      </div>
    </div>
  )
}

function DesignerCanvas({
  workflow,
  definition,
  selectedNodeId,
  connectSourceId,
  onDefinitionChange,
  onSelectNode,
  onConnectSourceChange,
}: {
  workflow: ProtoRpaWorkflow | null
  definition: WorkflowDefinition
  selectedNodeId: string
  connectSourceId: string
  onDefinitionChange: (updater: (current: WorkflowDefinition) => WorkflowDefinition) => void
  onSelectNode: (nodeId: string) => void
  onConnectSourceChange: (nodeId: string) => void
}) {
  const canvasRef = useRef<HTMLDivElement | null>(null)
  const dragStateRef = useRef<DragState | null>(null)

  function addNode(template: BlockTemplate) {
    const offset = definition.nodes.length * 24
    const node: WorkflowNode = {
      id: makeNodeID(template.type),
      type: template.type,
      label: template.label,
      x: 160 + (offset % 260),
      y: 150 + (offset % 220),
      config: { ...template.defaultConfig },
    }
    onDefinitionChange(current => ({ ...current, nodes: [...current.nodes, node] }))
    onSelectNode(node.id)
  }

  function addEdge(source: string, target: string) {
    if (!source || !target || source === target) return
    onDefinitionChange(current => {
      if (current.edges.some(edge => edge.source === source && edge.target === target)) return current
      return {
        ...current,
        edges: [...current.edges, { id: `edge-${source}-${target}-${Date.now()}`, source, target }],
      }
    })
  }

  function handleNodePointerDown(event: ReactPointerEvent<HTMLButtonElement>, node: WorkflowNode) {
    if (event.button !== 0) return
    onSelectNode(node.id)
    dragStateRef.current = {
      nodeId: node.id,
      pointerId: event.pointerId,
      startX: event.clientX,
      startY: event.clientY,
      nodeX: node.x,
      nodeY: node.y,
    }
    event.currentTarget.setPointerCapture(event.pointerId)
  }

  function handleNodePointerMove(event: ReactPointerEvent<HTMLButtonElement>) {
    const drag = dragStateRef.current
    if (!drag || drag.pointerId !== event.pointerId) return
    const dx = event.clientX - drag.startX
    const dy = event.clientY - drag.startY
    onDefinitionChange(current => ({
      ...current,
      nodes: current.nodes.map(node => node.id === drag.nodeId ? {
        ...node,
        x: clamp(drag.nodeX + dx, 16, 1120),
        y: clamp(drag.nodeY + dy, 16, 760),
      } : node),
    }))
  }

  function handleNodePointerUp(event: ReactPointerEvent<HTMLButtonElement>) {
    const drag = dragStateRef.current
    if (!drag || drag.pointerId !== event.pointerId) return
    dragStateRef.current = null
  }

  if (!workflow) {
    return (
      <div className="rounded-lg border border-dashed border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] p-8">
        <EmptyDashboardState icon={<Workflow className="h-5 w-5" />} title="请选择工作流" description="从左侧目录打开工作流，或新建一个工作流进入画布。" />
      </div>
    )
  }

  return (
    <div className="min-w-0 rounded-lg border border-[var(--color-border-muted)]">
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[var(--color-border-muted)] px-3 py-3">
        <div className="min-w-0">
          <div className="truncate text-sm font-semibold text-[var(--color-text-primary)]">{workflow.name}</div>
          <div className="mt-0.5 truncate font-mono text-xs text-[var(--color-text-muted)]">{workflow.workflowId}</div>
        </div>
        <div className="flex items-center gap-1.5">
          <Badge variant="default">{definition.nodes.length} 节点</Badge>
          <Badge variant="default">{definition.edges.length} 连线</Badge>
          {connectSourceId ? <Badge variant="info">连线源：{nodeLabel(definition, connectSourceId)}</Badge> : null}
        </div>
      </div>

      <div className="grid min-h-[584px] grid-cols-[178px_minmax(0,1fr)]">
        <div className="border-r border-[var(--color-border-muted)] p-2">
          <div className="px-2 py-2 text-xs font-medium text-[var(--color-text-muted)]">Block Library</div>
          <div className="space-y-1.5">
            {blockTemplates.map(template => {
              const Icon = template.icon
              return (
                <button
                  key={template.type}
                  type="button"
                  onClick={() => addNode(template)}
                  className="flex w-full items-start gap-2 rounded-lg border border-[var(--color-border-muted)] px-2 py-2 text-left hover:bg-[var(--color-bg-muted)]"
                  title={template.description}
                >
                  <Icon className="mt-0.5 h-3.5 w-3.5 shrink-0 text-[var(--color-accent)]" />
                  <span className="min-w-0">
                    <span className="block truncate text-xs font-medium text-[var(--color-text-primary)]">{template.label}</span>
                    <span className="mt-0.5 block truncate text-[11px] text-[var(--color-text-muted)]">{template.group}</span>
                  </span>
                </button>
              )
            })}
          </div>
        </div>

        <div
          ref={canvasRef}
          className="relative min-h-[584px] overflow-auto bg-[radial-gradient(circle_at_1px_1px,var(--color-border-muted)_1px,transparent_0)] [background-size:24px_24px]"
          onClick={event => {
            if (event.target === canvasRef.current) onSelectNode('')
          }}
        >
          <svg className="pointer-events-none absolute left-0 top-0 h-[900px] w-[1280px]" aria-hidden="true">
            {definition.edges.map(edge => {
              const source = definition.nodes.find(node => node.id === edge.source)
              const target = definition.nodes.find(node => node.id === edge.target)
              if (!source || !target) return null
              const startX = source.x + 210
              const startY = source.y + 42
              const endX = target.x
              const endY = target.y + 42
              const midX = Math.max(startX + 32, (startX + endX) / 2)
              return (
                <path
                  key={edge.id}
                  d={`M ${startX} ${startY} C ${midX} ${startY}, ${midX} ${endY}, ${endX} ${endY}`}
                  fill="none"
                  stroke="var(--color-accent)"
                  strokeWidth="2"
                  strokeLinecap="round"
                />
              )
            })}
          </svg>

          {definition.nodes.map(node => {
            const template = blockTemplateFor(node.type)
            const Icon = template.icon
            const selected = node.id === selectedNodeId
            return (
              <button
                key={node.id}
                type="button"
                onPointerDown={event => handleNodePointerDown(event, node)}
                onPointerMove={handleNodePointerMove}
                onPointerUp={handleNodePointerUp}
                onDoubleClick={() => {
                  if (connectSourceId && connectSourceId !== node.id) {
                    addEdge(connectSourceId, node.id)
                    onConnectSourceChange('')
                  } else {
                    onConnectSourceChange(node.id)
                  }
                }}
                className={[
                  'absolute flex h-[84px] w-[210px] cursor-grab select-none items-start gap-3 rounded-lg border bg-[var(--color-bg-surface)] px-3 py-3 text-left shadow-sm active:cursor-grabbing',
                  selected ? 'border-[var(--color-accent)] shadow-[0_0_0_2px_var(--color-accent-muted)]' : 'border-[var(--color-border-default)]',
                  connectSourceId === node.id ? 'ring-2 ring-[var(--color-warning)]' : '',
                ].join(' ')}
                style={{ left: node.x, top: node.y }}
                title="拖动移动，双击开始/完成连线"
              >
                <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg bg-[var(--color-accent-muted)] text-[var(--color-accent)]">
                  <Icon className="h-4 w-4" />
                </span>
                <span className="min-w-0 flex-1">
                  <span className="block truncate text-sm font-semibold text-[var(--color-text-primary)]">{node.label}</span>
                  <span className="mt-1 block truncate text-xs text-[var(--color-text-muted)]">{template.description}</span>
                  <span className="mt-1 block truncate font-mono text-[11px] text-[var(--color-text-muted)]">{node.type}</span>
                </span>
              </button>
            )
          })}
        </div>
      </div>
    </div>
  )
}

function NodeConfigPanel({
  workflow,
  definition,
  node,
  onSaveMeta,
  onDefinitionChange,
  onSelectNode,
}: {
  workflow: ProtoRpaWorkflow | null
  definition: WorkflowDefinition
  node: WorkflowNode | null
  onSaveMeta: (input?: Partial<ProtoRpaWorkflowInput>) => Promise<void>
  onDefinitionChange: (updater: (current: WorkflowDefinition) => WorkflowDefinition) => void
  onSelectNode: (nodeId: string) => void
}) {
  const [name, setName] = useState('')
  const [remark, setRemark] = useState('')

  useEffect(() => {
    setName(workflow?.name || '')
    setRemark(workflow?.remark || '')
  }, [workflow?.name, workflow?.remark, workflow?.workflowId])

  function updateNodeConfig(key: string, value: string) {
    if (!node) return
    onDefinitionChange(current => ({
      ...current,
      nodes: current.nodes.map(item => item.id === node.id ? {
        ...item,
        config: { ...item.config, [key]: value },
      } : item),
    }))
  }

  function updateNodeLabel(value: string) {
    if (!node) return
    onDefinitionChange(current => ({
      ...current,
      nodes: current.nodes.map(item => item.id === node.id ? { ...item, label: value } : item),
    }))
  }

  function deleteNode() {
    if (!node) return
    onDefinitionChange(current => ({
      ...current,
      nodes: current.nodes.filter(item => item.id !== node.id),
      edges: current.edges.filter(edge => edge.source !== node.id && edge.target !== node.id),
    }))
    onSelectNode('')
  }

  return (
    <div className="space-y-3 rounded-lg border border-[var(--color-border-muted)] p-3">
      <div>
        <div className="text-sm font-semibold text-[var(--color-text-primary)]">工作流设置</div>
        <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">名称、备注和节点配置会保存到 SQLite。</div>
      </div>
      {workflow ? (
        <div className="space-y-3">
          <FormItem label="名称">
            <Input value={name} onChange={event => setName(event.target.value)} />
          </FormItem>
          <FormItem label="备注">
            <Textarea value={remark} onChange={event => setRemark(event.target.value)} rows={2} />
          </FormItem>
          <Button size="sm" variant="secondary" onClick={() => void onSaveMeta({ name: name.trim() || workflow.name, remark })}>
            <Save className="h-3.5 w-3.5" />
            保存元信息
          </Button>
        </div>
      ) : null}

      <div className="border-t border-[var(--color-border-muted)] pt-3">
        <div className="flex items-center justify-between gap-2">
          <div>
            <div className="text-sm font-semibold text-[var(--color-text-primary)]">节点配置</div>
            <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">{definition.nodes.length} 节点 / {definition.edges.length} 连线</div>
          </div>
          {node ? (
            <Button size="sm" variant="ghost" className="text-red-500 hover:text-red-600" onClick={deleteNode}>
              <Trash2 className="h-3.5 w-3.5" />
              删除
            </Button>
          ) : null}
        </div>

        {node ? (
          <div className="mt-3 space-y-3">
            <FormItem label="节点名称">
              <Input value={node.label} onChange={event => updateNodeLabel(event.target.value)} />
            </FormItem>
            <ConfigFields node={node} onChange={updateNodeConfig} />
          </div>
        ) : (
          <div className="mt-3 rounded-lg border border-dashed border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] px-3 py-8 text-center text-sm text-[var(--color-text-muted)]">
            选择画布节点后编辑配置。
          </div>
        )}
      </div>
    </div>
  )
}

function ConfigFields({ node, onChange }: { node: WorkflowNode; onChange: (key: string, value: string) => void }) {
  const keys = Object.keys({ ...blockTemplateFor(node.type).defaultConfig, ...node.config })
  if (keys.length === 0) {
    return <div className="rounded-lg bg-[var(--color-bg-secondary)] px-3 py-3 text-xs text-[var(--color-text-muted)]">该节点暂无配置项。</div>
  }
  return (
    <>
      {keys.map(key => (
        <FormItem key={key} label={configLabel(key)}>
          {key === 'method' ? (
            <Select
              value={node.config[key] || 'GET'}
              onChange={event => onChange(key, event.target.value)}
              options={[
                { value: 'GET', label: 'GET' },
                { value: 'POST', label: 'POST' },
                { value: 'PUT', label: 'PUT' },
                { value: 'DELETE', label: 'DELETE' },
              ]}
            />
          ) : key === 'expression' || key === 'value' ? (
            <Textarea value={node.config[key] || ''} onChange={event => onChange(key, event.target.value)} rows={3} />
          ) : (
            <Input value={node.config[key] || ''} onChange={event => onChange(key, event.target.value)} />
          )}
        </FormItem>
      ))}
    </>
  )
}

function PackagesPanel() {
  return <EmptyDashboardState icon={<Package className="h-5 w-5" />} title="暂无包数据" description="包管理将在 block registry 接入后读取真实数据。" />
}

function PlansPanel() {
  return <EmptyDashboardState icon={<Clock className="h-5 w-5" />} title="暂无计划数据" description="计划页面将在 Designer 完成后，再与 RPA 任务调度器联动。" />
}

function StoragePanel({ definition }: { definition: WorkflowDefinition }) {
  return (
    <div className="grid gap-3 md:grid-cols-3">
      <MetricPanel label="变量" value={String(Object.keys(definition.variables || {}).length)} hint="workflow variables" icon={<Database className="h-4 w-4" />} />
      <MetricPanel label="表格" value="0" hint="data tables" icon={<Blocks className="h-4 w-4" />} />
      <MetricPanel label="凭据" value="0" hint="secure credentials" icon={<Settings className="h-4 w-4" />} />
    </div>
  )
}

function LogsPanel() {
  return <EmptyDashboardState icon={<FileText className="h-5 w-5" />} title="暂无运行日志" description="Designer 试运行将在 Phase 5 写入节点级 step log。" />
}

function SettingsPanel() {
  return (
    <div className="grid gap-3 md:grid-cols-2">
      <SettingLine label="Designer Runtime" value="lemon-rpa-designer-runtime" />
      <SettingLine label="Runner" value="Trace Browser CDP" />
      <SettingLine label="Workflow Schema" value="nodes / edges / block config" />
      <SettingLine label="AI Builder" value="后置接入" />
    </div>
  )
}

function WorkflowCreateModal({
  open,
  onClose,
  onCreated,
}: {
  open: boolean
  onClose: () => void
  onCreated: (workflow: ProtoRpaWorkflow) => void
}) {
  const [name, setName] = useState('')
  const [remark, setRemark] = useState('')
  const [error, setError] = useState('')
  const [submitting, setSubmitting] = useState(false)

  useEffect(() => {
    if (!open) return
    setName('')
    setRemark('')
    setError('')
  }, [open])

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!name.trim()) {
      setError('请填写工作流名称')
      return
    }
    setSubmitting(true)
    try {
      const workflow = await createRpaWorkflow({
        name: name.trim(),
        remark: remark.trim(),
        definitionJson: stringifyWorkflowDefinition(createStarterDefinition()),
      })
      if (workflow) {
        toast.success('工作流已创建')
        onCreated(workflow)
      }
    } catch (error) {
      setError(errorToMessage(error, '创建工作流失败'))
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <Modal
      open={open}
      onClose={onClose}
      title="新建工作流"
      width="560px"
      footer={
        <>
          <Button type="button" variant="secondary" onClick={onClose}>取消</Button>
          <Button type="submit" form="rpa-workflow-create-form" loading={submitting}>创建</Button>
        </>
      }
    >
      <form id="rpa-workflow-create-form" className="space-y-4" onSubmit={handleSubmit}>
        {error ? (
          <div className="rounded-lg border border-[var(--color-error)]/30 bg-[var(--color-error)]/10 px-3 py-2 text-sm text-[var(--color-error)]">
            {error}
          </div>
        ) : null}
        <FormItem label="工作流名称" required>
          <Input value={name} onChange={event => setName(event.target.value)} placeholder="例如：订单状态检查" />
        </FormItem>
        <FormItem label="备注">
          <Textarea value={remark} onChange={event => setRemark(event.target.value)} rows={3} placeholder="记录该流程的目标或业务说明" />
        </FormItem>
      </form>
    </Modal>
  )
}

function ElementSelectorPanel() {
  const { profiles, loading } = useBrowserSharedData(['profiles'])
  const [profileId, setProfileId] = useState('')
  const [targetUrl, setTargetUrl] = useState('about:blank')
  const [session, setSession] = useState<ProtoRpaDesignerSessionInfo | null>(null)
  const [result, setResult] = useState<ProtoRpaElementSelectorResult | null>(null)
  const [busyAction, setBusyAction] = useState<'connect' | 'start' | 'stop' | 'refresh' | null>(null)

  const profileOptions = useMemo(() => [
    { value: '', label: profiles.length > 0 ? '选择 RPA 专用实例' : '暂无实例' },
    ...profiles.map(profile => ({
      value: profile.profileId,
      label: `${profile.profileName || profile.profileId}${profile.running ? ' / 运行中' : ' / 可启动'}`,
    })),
  ], [profiles])

  const selectedProfile = useMemo(
    () => profiles.find(profile => profile.profileId === profileId) || null,
    [profiles, profileId],
  )

  useEffect(() => {
    if (!profileId && profiles.length > 0) {
      setProfileId(profiles[0].profileId)
    }
  }, [profileId, profiles])

  useEffect(() => {
    setSession(null)
    setResult(null)
  }, [profileId])

  useEffect(() => {
    if (!session?.selectorActive || !session.profileId) return
    const timer = window.setInterval(() => {
      void refreshSelectorResult(session.profileId, true)
    }, 1000)
    return () => window.clearInterval(timer)
  }, [session?.selectorActive, session?.profileId])

  const connectDesignerSession = async () => {
    if (!profileId) {
      toast.warning('请选择 RPA 专用实例')
      return null
    }
    const info = await startRpaDesignerSession({ profileId, targetUrl })
    setSession(info)
    return info
  }

  const handleConnect = async () => {
    try {
      setBusyAction('connect')
      const info = await connectDesignerSession()
      if (info?.connected) toast.success('专用实例已连接')
    } catch (error) {
      toast.error(errorToMessage(error, '专用实例连接失败'))
    } finally {
      setBusyAction(null)
    }
  }

  const handleStartSelector = async () => {
    try {
      setBusyAction('start')
      const currentSession = session?.connected ? session : await connectDesignerSession()
      if (!currentSession?.profileId) return
      const info = await startRpaElementSelector(currentSession.profileId)
      setSession(info)
      setResult(null)
      toast.info('元素拾取已启动')
    } catch (error) {
      toast.error(errorToMessage(error, '启动元素拾取失败'))
    } finally {
      setBusyAction(null)
    }
  }

  const handleStopSelector = async () => {
    const activeProfileId = session?.profileId || profileId
    if (!activeProfileId) return
    try {
      setBusyAction('stop')
      const info = await stopRpaElementSelector(activeProfileId)
      setSession(info)
      toast.success('元素拾取已停止')
    } catch (error) {
      toast.error(errorToMessage(error, '停止元素拾取失败'))
    } finally {
      setBusyAction(null)
    }
  }

  const refreshSelectorResult = async (activeProfileId = session?.profileId || profileId, silent = false) => {
    if (!activeProfileId) return
    try {
      if (!silent) setBusyAction('refresh')
      const nextResult = await getRpaElementSelectorResult(activeProfileId)
      setResult(nextResult)
      if (nextResult.picked) {
        setSession(prev => prev ? { ...prev, selectorActive: false } : prev)
        if (silent) toast.success('已拾取页面元素')
      }
    } catch (error) {
      if (!silent) toast.error(errorToMessage(error, '获取拾取结果失败'))
    } finally {
      if (!silent) setBusyAction(null)
    }
  }

  const handleCopy = async (value: string, label: string) => {
    if (!value) return
    try {
      await navigator.clipboard.writeText(value)
      toast.success(`${label} 已复制`)
    } catch {
      toast.error('复制失败')
    }
  }

  const connected = !!session?.connected
  const selectorActive = !!session?.selectorActive
  const selectorResult = result?.picked ? result : null

  return (
    <div className="grid gap-4 xl:grid-cols-[minmax(0,1fr)_320px]">
      <div className="space-y-4">
        <div className="grid gap-3 lg:grid-cols-[minmax(220px,280px)_minmax(260px,1fr)]">
          <FormItem label="RPA 专用实例">
            <Select
              value={profileId}
              onChange={event => setProfileId(event.target.value)}
              disabled={loading.profiles || busyAction !== null}
              options={profileOptions}
            />
          </FormItem>
          <FormItem label="目标页面">
            <div className="flex gap-2">
              <Input
                value={targetUrl}
                onChange={event => setTargetUrl(event.target.value)}
                placeholder="about:blank 或 https://example.com"
                disabled={busyAction !== null || selectorActive}
              />
              <Button
                className="shrink-0"
                variant="secondary"
                onClick={handleConnect}
                loading={busyAction === 'connect'}
                disabled={!profileId || selectorActive}
              >
                <Link2 className="h-4 w-4" />
                连接
              </Button>
            </div>
          </FormItem>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <Button onClick={handleStartSelector} loading={busyAction === 'start'} disabled={!profileId || selectorActive}>
            <MousePointer2 className="h-4 w-4" />
            开始拾取
          </Button>
          <Button variant="secondary" onClick={handleStopSelector} loading={busyAction === 'stop'} disabled={!selectorActive}>
            <Square className="h-4 w-4" />
            停止拾取
          </Button>
          <Button variant="ghost" onClick={() => void refreshSelectorResult()} loading={busyAction === 'refresh'} disabled={!profileId}>
            <RefreshCw className="h-4 w-4" />
            读取结果
          </Button>
        </div>

        <div className="grid gap-3 md:grid-cols-3">
          <SelectorStatusItem
            label="实例"
            value={selectedProfile?.profileName || selectedProfile?.profileId || '-'}
            badge={selectedProfile?.running ? <Badge variant="success">运行中</Badge> : <Badge variant="default">可启动</Badge>}
          />
          <SelectorStatusItem
            label="联通"
            value={connected ? `CDP :${session?.debugPort || 0}` : '未连接'}
            badge={connected ? <Badge variant="success">已连接</Badge> : <Badge variant="warning">待连接</Badge>}
          />
          <SelectorStatusItem
            label="拾取"
            value={selectorActive ? '等待页面点击' : selectorResult ? '已返回结果' : '空闲'}
            badge={selectorActive ? <Badge variant="info" dot>进行中</Badge> : selectorResult ? <Badge variant="success">已拾取</Badge> : <Badge variant="default">空闲</Badge>}
          />
        </div>

        <SelectorResultPanel result={selectorResult} onCopy={handleCopy} />
      </div>

      <div className="space-y-3">
        <div className="rounded-lg border border-[var(--color-border-muted)] p-4">
          <div className="flex items-center gap-2 text-sm font-medium text-[var(--color-text-primary)]">
            <CheckCircle2 className="h-4 w-4 text-[var(--color-success)]" />
            CDP Runner 链路
          </div>
          <div className="mt-3 space-y-2 text-xs text-[var(--color-text-secondary)]">
            <FlowLine label="Designer" value="Proto IPC" />
            <FlowLine label="Go 后端" value="CDP session" />
            <FlowLine label="实例页面" value="临时拾取脚本" />
            <FlowLine label="工作流" value="selector 参数" />
          </div>
        </div>

        <div className="rounded-lg border border-[var(--color-border-muted)] p-4">
          <div className="flex items-center gap-2 text-sm font-medium text-[var(--color-text-primary)]">
            <Sparkles className="h-4 w-4 text-[var(--color-accent)]" />
            AI Selector Repair
          </div>
          <p className="mt-2 text-xs leading-5 text-[var(--color-text-muted)]">
            后续根据失败日志、截图和 DOM 摘要修复选择器，并写回工作流 block。
          </p>
        </div>
      </div>
    </div>
  )
}

function EmptyDashboardState({ icon, title, description }: { icon: ReactNode; title: string; description: string }) {
  return (
    <div className="rounded-lg border border-dashed border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] px-4 py-10 text-center">
      <div className="mx-auto flex h-10 w-10 items-center justify-center rounded-lg bg-[var(--color-accent-muted)] text-[var(--color-accent)]">
        {icon}
      </div>
      <div className="mt-3 text-sm font-semibold text-[var(--color-text-primary)]">{title}</div>
      <div className="mt-1 text-sm text-[var(--color-text-muted)]">{description}</div>
    </div>
  )
}

function SelectorStatusItem({ label, value, badge }: { label: string; value: string; badge: ReactNode }) {
  return (
    <div className="rounded-lg border border-[var(--color-border-muted)] px-4 py-3">
      <div className="flex items-center justify-between gap-2">
        <span className="text-xs text-[var(--color-text-muted)]">{label}</span>
        {badge}
      </div>
      <div className="mt-2 truncate text-sm font-medium text-[var(--color-text-primary)]" title={value}>{value}</div>
    </div>
  )
}

function SelectorResultPanel({
  result,
  onCopy,
}: {
  result: ProtoRpaElementSelectorResult | null
  onCopy: (value: string, label: string) => Promise<void>
}) {
  if (!result) {
    return (
      <div className="rounded-lg border border-dashed border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] p-8 text-center">
        <MousePointer2 className="mx-auto h-8 w-8 text-[var(--color-accent)]" />
        <h3 className="mt-3 text-sm font-semibold text-[var(--color-text-primary)]">等待拾取结果</h3>
        <p className="mt-2 text-sm text-[var(--color-text-muted)]">CSS、XPath、文本和属性会在这里回填。</p>
      </div>
    )
  }

  const attributeEntries = Object.entries(result.attributes || {})
  const rectEntries = Object.entries(result.boundingRect || {})

  return (
    <div className="space-y-3 rounded-lg border border-[var(--color-border-default)] p-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <div className="text-sm font-semibold text-[var(--color-text-primary)]">{result.tagName || 'element'}</div>
          <div className="mt-1 max-w-full truncate text-xs text-[var(--color-text-muted)]" title={result.pageUrl}>
            {result.pageTitle || result.pageUrl || '-'}
          </div>
        </div>
        <Badge variant="success">已拾取</Badge>
      </div>

      <SelectorCopyLine label="CSS Selector" value={result.cssSelector} onCopy={onCopy} />
      <SelectorCopyLine label="XPath" value={result.xpath} onCopy={onCopy} />

      <div className="rounded-lg bg-[var(--color-bg-secondary)] p-3">
        <div className="text-xs font-medium text-[var(--color-text-secondary)]">文本</div>
        <div className="mt-1 max-h-24 overflow-auto whitespace-pre-wrap break-words text-xs leading-5 text-[var(--color-text-primary)]">
          {result.text || '-'}
        </div>
      </div>

      <div className="grid gap-3 lg:grid-cols-2">
        <KeyValueList title="属性" entries={attributeEntries} />
        <KeyValueList title="位置" entries={rectEntries.map(([key, value]) => [key, formatRectValue(value)] as [string, string])} />
      </div>
    </div>
  )
}

function SelectorCopyLine({
  label,
  value,
  onCopy,
}: {
  label: string
  value: string
  onCopy: (value: string, label: string) => Promise<void>
}) {
  return (
    <div className="rounded-lg border border-[var(--color-border-muted)] p-3">
      <div className="mb-2 flex items-center justify-between gap-2">
        <span className="text-xs font-medium text-[var(--color-text-secondary)]">{label}</span>
        <Button size="sm" variant="ghost" onClick={() => void onCopy(value, label)} disabled={!value}>
          <Copy className="h-3.5 w-3.5" />
          复制
        </Button>
      </div>
      <code className="block max-h-24 overflow-auto break-all rounded bg-[var(--color-bg-secondary)] px-2 py-1.5 text-xs text-[var(--color-text-primary)]">
        {value || '-'}
      </code>
    </div>
  )
}

function KeyValueList({ title, entries }: { title: string; entries: Array<[string, string]> }) {
  return (
    <div className="rounded-lg border border-[var(--color-border-muted)] p-3">
      <div className="text-xs font-medium text-[var(--color-text-secondary)]">{title}</div>
      <div className="mt-2 space-y-1.5">
        {entries.length > 0 ? entries.map(([key, value]) => (
          <div key={key} className="grid grid-cols-[92px_minmax(0,1fr)] gap-2 text-xs">
            <span className="truncate text-[var(--color-text-muted)]" title={key}>{key}</span>
            <span className="truncate text-[var(--color-text-primary)]" title={value}>{value}</span>
          </div>
        )) : (
          <div className="text-xs text-[var(--color-text-muted)]">-</div>
        )}
      </div>
    </div>
  )
}

function FlowLine({ label, value }: { label: string; value: string }) {
  return (
    <div className="flex items-center justify-between gap-3 rounded-md bg-[var(--color-bg-secondary)] px-3 py-2">
      <span>{label}</span>
      <span className="font-medium text-[var(--color-text-primary)]">{value}</span>
    </div>
  )
}

function MetricPanel({ label, value, hint, icon }: { label: string; value: string; hint: string; icon: ReactNode }) {
  return (
    <div className="rounded-lg border border-[var(--color-border-muted)] px-4 py-3">
      <div className="flex items-center justify-between gap-3">
        <span className="text-xs text-[var(--color-text-muted)]">{label}</span>
        <span className="text-[var(--color-accent)]">{icon}</span>
      </div>
      <div className="mt-2 text-2xl font-semibold text-[var(--color-text-primary)]">{value}</div>
      <div className="mt-1 text-xs text-[var(--color-text-muted)]">{hint}</div>
    </div>
  )
}

function SettingLine({ label, value }: { label: string; value: string }) {
  return (
    <div className="flex items-center justify-between gap-3 rounded-lg border border-[var(--color-border-muted)] px-4 py-3">
      <span className="text-sm text-[var(--color-text-secondary)]">{label}</span>
      <span className="text-sm font-medium text-[var(--color-text-primary)]">{value}</span>
    </div>
  )
}

function parseWorkflowDefinition(value: string): WorkflowDefinition {
  try {
    const raw = JSON.parse(value || '{}') as Partial<WorkflowDefinition>
    const nodes = Array.isArray(raw.nodes) ? raw.nodes.map(normalizeNode).filter(Boolean) as WorkflowNode[] : []
    const edges = Array.isArray(raw.edges) ? raw.edges.map(normalizeEdge).filter(Boolean) as WorkflowEdge[] : []
    return {
      schemaVersion: Number(raw.schemaVersion) || 1,
      nodes,
      edges,
      variables: toStringRecord(raw.variables),
      settings: toStringRecord(raw.settings),
    }
  } catch {
    return createStarterDefinition()
  }
}

function normalizeNode(value: unknown): WorkflowNode | null {
  if (!value || typeof value !== 'object') return null
  const raw = value as Partial<WorkflowNode>
  const type = blockTemplates.some(template => template.type === raw.type) ? raw.type as RpaBlockType : 'browser.openUrl'
  return {
    id: typeof raw.id === 'string' && raw.id ? raw.id : makeNodeID(type),
    type,
    label: typeof raw.label === 'string' && raw.label ? raw.label : blockTemplateFor(type).label,
    x: typeof raw.x === 'number' ? raw.x : 120,
    y: typeof raw.y === 'number' ? raw.y : 120,
    config: { ...blockTemplateFor(type).defaultConfig, ...toStringRecord(raw.config) },
  }
}

function normalizeEdge(value: unknown): WorkflowEdge | null {
  if (!value || typeof value !== 'object') return null
  const raw = value as Partial<WorkflowEdge>
  if (!raw.source || !raw.target) return null
  return {
    id: typeof raw.id === 'string' && raw.id ? raw.id : `edge-${raw.source}-${raw.target}`,
    source: raw.source,
    target: raw.target,
  }
}

function stringifyWorkflowDefinition(definition: WorkflowDefinition): string {
  return JSON.stringify({
    schemaVersion: 1,
    nodes: definition.nodes,
    edges: definition.edges,
    variables: definition.variables || {},
    settings: definition.settings || {},
  })
}

function blockTemplateFor(type: RpaBlockType): BlockTemplate {
  return blockTemplates.find(template => template.type === type) || blockTemplates[1]
}

function nodeLabel(definition: WorkflowDefinition, nodeId: string): string {
  return definition.nodes.find(node => node.id === nodeId)?.label || nodeId
}

function makeNodeID(type: string): string {
  return `${type.replace(/[^a-zA-Z0-9]/g, '-')}-${Date.now()}-${Math.random().toString(16).slice(2, 8)}`
}

function clamp(value: number, min: number, max: number): number {
  return Math.max(min, Math.min(max, value))
}

function toStringRecord(value: unknown): Record<string, string> {
  if (!value || typeof value !== 'object' || Array.isArray(value)) return {}
  return Object.fromEntries(Object.entries(value).map(([key, entry]) => [key, stringifyConfigValue(entry)]))
}

function stringifyConfigValue(value: unknown): string {
  if (value === null || value === undefined) return ''
  if (typeof value === 'string') return value
  if (typeof value === 'number' || typeof value === 'boolean') return String(value)
  try {
    return JSON.stringify(value)
  } catch {
    return String(value)
  }
}

function configLabel(key: string): string {
  const labels: Record<string, string> = {
    url: 'URL',
    selector: 'CSS Selector',
    timeoutMs: '超时毫秒',
    value: '输入值',
    durationMs: '等待毫秒',
    variableName: '变量名',
    expression: '表达式',
    method: 'Method',
    fullPage: '整页截图',
  }
  return labels[key] || key
}

function saveStatusText(status: SaveStatus): string {
  if (status === 'dirty') return '未保存'
  if (status === 'saving') return '保存中'
  if (status === 'saved') return '已保存'
  return '草稿'
}

function formatRectValue(value: number | string | boolean | null | undefined): string {
  if (typeof value === 'number') return Number.isInteger(value) ? String(value) : value.toFixed(2)
  if (value === null || value === undefined) return ''
  return String(value)
}

function formatDesignerDateTime(value: string) {
  if (!value) return '-'
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return value
  return date.toLocaleString('zh-CN', { hour12: false })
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
