import {
  lazy,
  Suspense,
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState
} from 'react'
import {useNavigate, useParams} from 'react-router-dom'
import {
  ArrowLeft,
  Bot,
  Clock,
  Database,
  FileText,
  type LucideIcon,
  Link2,
  MousePointer2,
  Package,
  Play,
  Plus,
  RefreshCw,
  RotateCw,
  Save,
  Search,
  Settings,
  Square,
  Workflow,
} from 'lucide-react'
import {Badge, Button, Input, toast} from '../../../shared/components'
import type {
  ProtoRpaDesignerStepLog,
  ProtoRpaElementSelectorResult,
  ProtoRpaWorkflow,
  RpaAssistantResolvedSelectorPatch,
} from '../../../shared/backend/client'
import {useBrowserSharedData} from '../stores/browserSharedDataStore'
import type {
  EcommerceCaptureWizardConfig,
  EcommerceCaptureWizardPickRequest,
  WorkflowDefinition,
} from '../components/rpa-designer/model/types'
import {
  dataExportOptions,
} from '../components/rpa-designer/model/options'
import { downloadDesignerRunLog } from '../components/rpa-designer/logs/runExport'
import { ParameterPromptDialog } from '../components/rpa-designer/logs/ParameterPromptDialog'
import { blockEditLayouts } from '../components/rpa-designer/editor/nodeLayouts'
import { blockTemplateFor, blockTemplates, normalizeBlockType } from '../components/rpa-designer/model/nodeCatalog'
import { controlFlowBlockTypes, downloadRpaDesignerNodeSchemaManifest } from '../components/rpa-designer/model/nodeManifest'
import {
  parseWorkflowDefinition,
  resolveSelectedNodeAfterHistory,
  stringifyWorkflowDefinition,
} from '../components/rpa-designer/model/workflowDefinition'
import { useWorkflowDefinitionHistory, type SaveStatus } from '../components/rpa-designer/hooks/useWorkflowDefinitionHistory'
import { useDesignerRunController } from '../components/rpa-designer/hooks/useDesignerRunController'
import { useDesignerRecorder } from '../components/rpa-designer/hooks/useDesignerRecorder'
import { useDesignerWorkflowController } from '../components/rpa-designer/hooks/useDesignerWorkflowController'
import { useDesignerWorkflowTransfer } from '../components/rpa-designer/hooks/useDesignerWorkflowTransfer'
import { SearchableSelect } from '../components/rpa-designer/ui/SearchableSelect'
import {
  defaultRunProfileOptionValue,
} from '../components/rpa-designer/settings/settingsModel'
import { createEcommerceWorkflowValidationReport } from '../components/rpa-designer/workflow/ecommerceValidation'
import {
  createDefaultEcommerceCaptureWizardConfig,
  createEcommerceCaptureTemplateDefinition,
  createStarterDefinition,
  designerWorkflowTemplates,
  normalizeEcommerceCaptureWizardConfig,
} from '../components/rpa-designer/workflow/workflowTemplates'
import {
  recordedEventId,
  recorderEventTypeText,
  recorderEventTargetText,
  workflowNodeDraftFromRecordedEvent,
} from '../components/rpa-designer/workflow/recorderModel'
import type {
  DesignerWorkflowTemplateItem,
} from '../components/rpa-designer/workflow/types'
import {
  appendSelectorHistory,
  createSelectorListCaptureDraft,
  selectorRepairCandidateFromStep,
  useElementSelectorStateSync,
  type ElementSelectorState,
} from '../components/rpa-designer/selector'
import { applyResolvedSelectorAssignment, stripPickerSelectorProvenance } from '../rpa/selectorAssignments'
import { generatedSegmentRunDefinition } from '../rpa-assistant/generatedSegment'
import { useRpaAssistant } from '../rpa-assistant/useRpaAssistant'
import { useRpaRepair } from '../rpa-assistant/useRpaRepair'

type DesignerTabKey = 'workflows' | 'packages' | 'plans' | 'storage' | 'logs' | 'settings' | 'elementSelector'
type DesignerTab = {
  key: DesignerTabKey
  label: string
  description: string
  icon: LucideIcon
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

const WorkflowsPanel = lazy(() => import('../components/rpa-designer/workflow/WorkflowsPanel').then(module => ({ default: module.WorkflowsPanel })))
const PackagesPanel = lazy(() => import('../components/rpa-designer/packages/PackagesPanel').then(module => ({ default: module.PackagesPanel })))
const PlansPanel = lazy(() => import('../components/rpa-designer/plans/PlansPanel').then(module => ({ default: module.PlansPanel })))
const StoragePanel = lazy(() => import('../components/rpa-designer/storage/StoragePanel').then(module => ({ default: module.StoragePanel })))
const LogsPanel = lazy(() => import('../components/rpa-designer/logs/LogsPanel').then(module => ({ default: module.LogsPanel })))
const SettingsPanel = lazy(() => import('../components/rpa-designer/settings/SettingsPanel').then(module => ({ default: module.SettingsPanel })))
const ElementSelectorPanel = lazy(() => import('../components/rpa-designer/selector/ElementSelectorPanel').then(module => ({ default: module.ElementSelectorPanel })))
const RpaAssistantDock = lazy(() => import('../rpa-assistant/RpaAssistantDock').then(module => ({ default: module.RpaAssistantDock })))
const WorkflowCreateModal = lazy(() => import('../components/rpa-designer/workflow/WorkflowPageModals').then(module => ({ default: module.WorkflowCreateModal })))
const WorkflowCleanupModal = lazy(() => import('../components/rpa-designer/workflow/WorkflowPageModals').then(module => ({ default: module.WorkflowCleanupModal })))
const WorkflowTemplateLibraryModal = lazy(() => import('../components/rpa-designer/workflow/WorkflowTemplateLibraryModal').then(module => ({ default: module.WorkflowTemplateLibraryModal })))
const EcommerceCaptureWizardModal = lazy(() => import('../components/rpa-designer/workflow/EcommerceCaptureWizardModal').then(module => ({ default: module.EcommerceCaptureWizardModal })))
const RpaDesignerRiskApprovalModal = lazy(() => import('../rpa/RpaDesignerRiskApprovalModal').then(module => ({ default: module.RpaDesignerRiskApprovalModal })))

function DesignerPanelFallback() {
  return <div className="min-h-[280px] animate-pulse rounded-xl border border-[var(--color-border)] bg-[var(--color-bg-secondary)]" />
}

export function RpaDesignerPage() {
  const navigate = useNavigate()
  const { workflowId } = useParams()
  const { profiles, loading: sharedLoading } = useBrowserSharedData(['profiles'])
  const [activeTab, setActiveTab] = useState<DesignerTabKey>('workflows')
  const [workflowModalOpen, setWorkflowModalOpen] = useState(false)
  const [templateLibraryOpen, setTemplateLibraryOpen] = useState(false)
  const [ecommerceWizardOpen, setEcommerceWizardOpen] = useState(false)
  const [ecommerceWizardPickRequest, setEcommerceWizardPickRequest] = useState<EcommerceCaptureWizardPickRequest | null>(null)
  const [deleteTarget, setDeleteTarget] = useState<ProtoRpaWorkflow | null>(null)
  const [search, setSearch] = useState('')
  const [selectedNodeId, setSelectedNodeId] = useState('')
  const [selectedCanvasNodeIds, setSelectedCanvasNodeIds] = useState<string[]>([])
  const [connectSourceId, setConnectSourceId] = useState('')
	const continuedSegmentRef = useRef('')
	const verifiedSegmentRef = useRef('')
  const clearConnectSource = useCallback(() => setConnectSourceId(''), [])
  const {
    definition,
    definitionRef,
    history: definitionHistory,
    saveStatus,
    setSaveStatus,
    updateDefinition,
    replaceDefinition,
    undo: undoDefinitionChange,
    redo: redoDefinitionChange,
    mutationLocked: definitionMutationLocked,
    acquireMutationLock: acquireDefinitionMutationLock,
    releaseMutationLock: releaseDefinitionMutationLock,
  } = useWorkflowDefinitionHistory({
    createInitialDefinition: createStarterDefinition,
    stringifyDefinition: stringifyWorkflowDefinition,
    resolveSelectedNode: resolveSelectedNodeAfterHistory,
    selectedNodeId,
    onSelectedNodeIdChange: setSelectedNodeId,
    onHistoryNavigation: clearConnectSource,
  })
  const [actionBusy, setActionBusy] = useState('')
  const [designerNavCollapsed, setDesignerNavCollapsed] = useState(false)
  const [runProfileId, setRunProfileId] = useState('')
  const [runTargetUrl, setRunTargetUrl] = useState('about:blank')
  const handleRestoredDefinition = useCallback((restoredDefinition: WorkflowDefinition) => {
    replaceDefinition(restoredDefinition, 'saved')
    setSelectedNodeId(restoredDefinition.nodes[0]?.id || '')
    setConnectSourceId('')
  }, [replaceDefinition])
  const {
    workflows,
    setWorkflows,
    activeWorkflow,
    workflowsLoading,
    designerSettings,
    setDesignerSettings,
    workflowVersions,
    workflowVersionsLoading,
    loadWorkflows,
    loadSettings: loadDesignerSettings,
    loadWorkflowVersions: loadDesignerWorkflowVersions,
    resetDetails: resetDesignerWorkflowDetails,
    addCreatedWorkflow,
    saveWorkflow,
    saveWorkflowVersion,
    restoreWorkflowVersion,
    copyWorkflowVersion,
    deleteWorkflowVersion,
    duplicateWorkflow,
    deleteWorkflow,
  } = useDesignerWorkflowController({
    routeWorkflowId: workflowId || '',
    definition,
    stringifyDefinition: stringifyWorkflowDefinition,
    setSaveStatus,
    setActionBusy,
    onActiveWorkflowDeleted: () => navigate('/browser/rpa/designer'),
    onDefinitionRestored: handleRestoredDefinition,
  })
  const {
    exportWorkflow,
    exportAllWorkflows,
    exportDesignerBundle,
    importWorkflowsFile,
    importDesignerBundleFile,
  } = useDesignerWorkflowTransfer({
    workflows,
    setWorkflows,
    activeWorkflow,
    definition,
    designerSettings,
    setActionBusy,
    onOpenWorkflow: importedWorkflowId => navigate(`/browser/rpa/designer/${encodeURIComponent(importedWorkflowId)}`),
  })
  const [elementSelector, setElementSelector] = useState<ElementSelectorState>({
    profileId: '',
    targetUrl: 'about:blank',
    selectorStartDelayMs: 0,
    session: null,
    result: null,
    formControls: [],
    history: [],
    repair: null,
    listCapture: createSelectorListCaptureDraft(),
    listCaptureHistory: [],
    autoStartRequest: null,
  })
  const previousDefaultProfileIdRef = useRef('')
  const activeTabMeta = useMemo(() => designerTabs.find(tab => tab.key === activeTab) || designerTabs[0], [activeTab])
  const defaultRunProfile = useMemo(
    () => profiles.find(profile => profile.profileId === designerSettings.defaultProfileId) || null,
    [designerSettings.defaultProfileId, profiles],
  )
  const runProfileOptions = useMemo(() => {
    const profileItems = profiles.map(profile => ({
      value: profile.profileId,
      label: `${profile.profileName || profile.profileId}${profile.running ? ' / 运行中' : ' / 可启动'}`,
    }))
    return [
      { value: '', label: profiles.length > 0 ? '选择运行实例' : '暂无实例' },
      ...(designerSettings.defaultProfileId ? [{ value: defaultRunProfileOptionValue, label: `默认实例（${defaultRunProfile?.profileName || designerSettings.defaultProfileId}）` }] : []),
      ...profileItems,
    ]
  }, [defaultRunProfile?.profileName, designerSettings.defaultProfileId, profiles])
  const resolvedRunProfileId = runProfileId === defaultRunProfileOptionValue ? designerSettings.defaultProfileId : runProfileId
  const openLogsTab = useCallback(() => setActiveTab('logs'), [])
  const {
    run: designerRun,
    logFocusRequest: designerLogFocusRequest,
    history: designerRunHistory,
    historyStatusFilter: designerHistoryStatusFilter,
    setHistoryStatusFilter: setDesignerHistoryStatusFilter,
    historyKeyword: designerHistoryKeyword,
    setHistoryKeyword: setDesignerHistoryKeyword,
    historyBefore: designerHistoryBefore,
    setHistoryBefore: setDesignerHistoryBefore,
    historyLoading: designerHistoryLoading,
    storage: designerStorage,
    setStorage: setDesignerStorage,
    storageLoading: designerStorageLoading,
    cancelling: designerCancelling,
    running: designerRunning,
    paused: designerPaused,
    loadHistory: loadDesignerRunHistory,
    loadStorage: loadDesignerStorageSnapshot,
    reset: resetDesignerRunController,
    pruneHistory: pruneDesignerRunHistory,
    openHistoryRun: openDesignerHistoryRun,
    connect: connectDesignerTarget,
    runWorkflow: runDesignerWorkflow,
    cancel: cancelDesignerRun,
    resume: resumeDesignerRun,
    trialApproval: designerTrialApproval,
    confirmTrial: confirmDesignerTrial,
    cancelTrial: cancelDesignerTrial,
  } = useDesignerRunController({
    workflowId: activeWorkflow?.workflowId || '',
    definition,
    stringifyDefinition: stringifyWorkflowDefinition,
    profileId: resolvedRunProfileId,
    targetUrl: runTargetUrl,
    actionBusy,
    setActionBusy,
    onSelectNode: setSelectedNodeId,
    onOpenLogs: openLogsTab,
  })
  const openWorkflowsTab = useCallback(() => setActiveTab('workflows'), [])
  const {
    recorder,
    start: startDesignerRecorder,
    refresh: refreshDesignerRecorder,
    stop: stopDesignerRecorder,
    clear: clearDesignerRecorder,
    appendEvents: appendRecorderEventsToWorkflow,
  } = useDesignerRecorder({
    workflowId: activeWorkflow?.workflowId || '',
    profiles,
    resolvedProfileId: resolvedRunProfileId,
    definitionRef,
    updateDefinition,
    setActionBusy,
    onSelectNode: setSelectedNodeId,
    onOpenWorkflows: openWorkflowsTab,
  })
  const assistant = useRpaAssistant({
    workflowId: activeWorkflow?.workflowId || '',
    definitionRef,
    profileId: resolvedRunProfileId,
    selectedNodeIds: selectedCanvasNodeIds.length > 0 ? selectedCanvasNodeIds : selectedNodeId ? [selectedNodeId] : [],
    updateDefinition,
    acquireMutationLock: acquireDefinitionMutationLock,
    releaseMutationLock: releaseDefinitionMutationLock,
    onSelectNode: setSelectedNodeId,
  })
  const repair = useRpaRepair({
    workflowId: activeWorkflow?.workflowId || '', definitionRef, profileId: resolvedRunProfileId, assistant,
    onFullRerun: () => { void runDesignerWorkflow() },
    onResumeFromNode: (nodeId, checkpoint) => { void runDesignerWorkflow('from-node', nodeId, { repairCheckpoint: checkpoint }) },
  })

	useEffect(() => {
		const segment = assistant.lastGeneratedSegment
		if (!segment?.continuationRequired || designerRun?.status !== 'success' || designerRun.startNodeId !== segment.firstNodeId || continuedSegmentRef.current === segment.admissionId) return
		continuedSegmentRef.current = segment.admissionId
		setSelectedNodeId(segment.lastNodeIds[0] || segment.firstNodeId)
		void assistant.continueAfterNavigation(segment.lastNodeIds.length > 0 ? segment.lastNodeIds : [segment.firstNodeId])
	}, [assistant.continueAfterNavigation, assistant.lastGeneratedSegment, designerRun])

	useEffect(() => {
		const segment = assistant.lastGeneratedSegment
		if (!segment || segment.continuationRequired || designerRun?.status !== 'success' || designerRun.startNodeId !== segment.firstNodeId || verifiedSegmentRef.current === segment.admissionId) return
		verifiedSegmentRef.current = segment.admissionId
		void assistant.verifyAfterRun(segment.nodeIds)
	}, [assistant.lastGeneratedSegment, assistant.verifyAfterRun, designerRun])

	// 未保存更改的离开保护：关闭/刷新页面前提示，避免误丢编辑内容。
	useEffect(() => {
		function beforeUnload(event: BeforeUnloadEvent) {
			if (saveStatus !== 'dirty') return
			event.preventDefault()
			event.returnValue = ''
		}
		window.addEventListener('beforeunload', beforeUnload)
		return () => window.removeEventListener('beforeunload', beforeUnload)
	}, [saveStatus])

	useElementSelectorStateSync({
    profiles,
    resolvedRunProfileId,
    selectorState: elementSelector,
    setSelectorState: setElementSelector,
  })

  function addElementSelectorHistory(items: ProtoRpaElementSelectorResult[]) {
    if (items.length === 0) return
    setElementSelector(current => ({
      ...current,
      history: items.reduce((history, item) => appendSelectorHistory(history, item), current.history),
    }))
  }

  useEffect(() => {
    const defaultProfileId = designerSettings.defaultProfileId
    const previousDefaultProfileId = previousDefaultProfileIdRef.current
    previousDefaultProfileIdRef.current = defaultProfileId
    const firstProfileId = profiles[0]?.profileId || ''

    if (defaultProfileId) {
      const shouldUseDefault =
        !runProfileId ||
        runProfileId === defaultRunProfileOptionValue ||
        runProfileId === previousDefaultProfileId ||
        (!previousDefaultProfileId && !!firstProfileId && runProfileId === firstProfileId)
      if (shouldUseDefault && runProfileId !== defaultRunProfileOptionValue) {
        setRunProfileId(defaultRunProfileOptionValue)
      }
      return
    }

    if (runProfileId === defaultRunProfileOptionValue) {
      setRunProfileId(firstProfileId)
      return
    }
    if (!runProfileId && firstProfileId) {
      setRunProfileId(firstProfileId)
    }
  }, [designerSettings.defaultProfileId, profiles, runProfileId])

  const filteredWorkflows = useMemo(() => {
    const query = search.trim().toLowerCase()
    if (!query) return workflows
    return workflows.filter(workflow => [workflow.name, workflow.workflowId, workflow.remark].join(' ').toLowerCase().includes(query))
  }, [search, workflows])

  useEffect(() => {
    if (!workflowId) {
      replaceDefinition(createStarterDefinition(), 'idle', { forceWhileLocked: true })
      setSelectedNodeId('')
      setDesignerNavCollapsed(false)
      resetDesignerRunController()
      resetDesignerWorkflowDetails()
      return
    }
    setDesignerNavCollapsed(true)
    if (!activeWorkflow) return
    const parsed = parseWorkflowDefinition(activeWorkflow.definitionJson)
    replaceDefinition(parsed, 'saved', { forceWhileLocked: true })
    setSelectedNodeId(parsed.nodes[0]?.id || '')
    resetDesignerRunController()
    void loadDesignerRunHistory(activeWorkflow.workflowId)
    void loadDesignerStorageSnapshot(activeWorkflow.workflowId)
    void loadDesignerSettings(activeWorkflow.workflowId)
    void loadDesignerWorkflowVersions(activeWorkflow.workflowId)
  }, [activeWorkflow, workflowId])

  function deleteSelectedCanvasNodes() {
    const nodeIds = new Set(selectedCanvasNodeIds.length > 0 ? selectedCanvasNodeIds : selectedNodeId ? [selectedNodeId] : [])
    if (nodeIds.size === 0) {
      toast.warning('请先在画布中勾选要删除的节点')
      return
    }
    updateDefinition(current => ({
      ...current,
      nodes: current.nodes.filter(node => !nodeIds.has(node.id)),
      edges: current.edges.filter(edge => !nodeIds.has(edge.source) && !nodeIds.has(edge.target)),
    }))
    setSelectedNodeId('')
    setSelectedCanvasNodeIds([])
    setDeleteTarget(null)
    toast.success(`已删除 ${nodeIds.size} 个画布节点`)
  }

  function resetActiveWorkflowCanvas() {
    if (!activeWorkflow) return
    updateDefinition(() => createStarterDefinition())
    setSelectedNodeId('')
    setSelectedCanvasNodeIds([])
    setConnectSourceId('')
    setDeleteTarget(null)
    toast.success('画布已初始化，仅保留工作流入口触发器')
  }

  function openTemplateLibrary() {
    if (!activeWorkflow) {
      toast.warning('请先创建或打开一个工作流')
      return
    }
    setTemplateLibraryOpen(true)
  }

  function openEcommerceCaptureWizard() {
    if (!activeWorkflow) {
      toast.warning('请先创建或打开一个工作流')
      return
    }
    setTemplateLibraryOpen(false)
    setEcommerceWizardOpen(true)
  }

  function applyWorkflowTemplate(template: DesignerWorkflowTemplateItem) {
    if (!activeWorkflow) {
      toast.warning('请先创建或打开一个工作流')
      return
    }
    if (template.kind === 'wizard') {
      openEcommerceCaptureWizard()
      return
    }
    if (!template.createDefinition) {
      toast.warning('该模板暂未接入生成器')
      return
    }
    const current = definitionRef.current
    const hasCanvasContent = current.nodes.length > 1 || current.edges.length > 0
    if (hasCanvasContent && !window.confirm(`应用「${template.title}」会替换当前画布中的节点和连线，是否继续？`)) {
      return
    }
    const next = template.createDefinition()
    updateDefinition(() => next, { historySnapshot: current, forceHistory: true })
    setSelectedNodeId(next.nodes.find(node => node.type !== 'trigger')?.id || next.nodes[0]?.id || '')
    setSelectedCanvasNodeIds([])
    setConnectSourceId('')
    setTemplateLibraryOpen(false)
    toast.success(`已应用「${template.title}」模板，请检查节点配置后保存工作流`)
  }

  function startEcommerceWizardFieldPick(fieldKey: keyof EcommerceCaptureWizardConfig, label: string) {
    const profileId = elementSelector.profileId || resolvedRunProfileId
    if (!profileId) {
      toast.warning('请先在设置或工作流中选择默认运行实例')
      setActiveTab('elementSelector')
      return
    }
    const requestId = `ecommerce-wizard-pick-${Date.now()}-${Math.random().toString(36).slice(2, 8)}`
    const request: EcommerceCaptureWizardPickRequest = { id: requestId, fieldKey, label }
    setEcommerceWizardPickRequest(request)
    setEcommerceWizardOpen(false)
    setActiveTab('elementSelector')
    setElementSelector(current => ({
      ...current,
      profileId,
      result: null,
      autoStartRequest: {
        id: requestId,
        mode: 'single',
        source: 'ecommerce-wizard',
        label,
      },
    }))
    toast.info(`请在实例浏览器中拾取「${label}」，完成后会自动回填向导`)
  }

  function handleEcommerceWizardPickApplied(request: EcommerceCaptureWizardPickRequest, selectorValue: string) {
    setEcommerceWizardPickRequest(current => current?.id === request.id ? null : current)
    setActiveTab('workflows')
    setEcommerceWizardOpen(true)
    toast.success(selectorValue ? `已回填「${request.label}」` : `已返回「${request.label}」拾取结果，请检查 selector`)
  }

  function applyEcommerceCaptureTemplate(config: EcommerceCaptureWizardConfig) {
    if (!activeWorkflow) {
      toast.warning('请先创建或打开一个工作流')
      return
    }
    const current = definitionRef.current
    const hasCanvasContent = current.nodes.length > 1 || current.edges.length > 0
    if (hasCanvasContent && !window.confirm('生成电商采集模板会替换当前画布中的节点和连线，是否继续？')) {
      return
    }
    const next = createEcommerceCaptureTemplateDefinition(config)
    updateDefinition(() => next, { historySnapshot: current, forceHistory: true })
    setSelectedNodeId(next.nodes.find(node => node.id.includes('get-text') && node.label.includes('列表'))?.id || next.nodes[0]?.id || '')
    setSelectedCanvasNodeIds([])
    setConnectSourceId('')
    setEcommerceWizardOpen(false)
    toast.success('已生成电商列表到详情采集模板，请回填选择器后保存工作流')
  }

  function handleWorkflowCreated(workflow: ProtoRpaWorkflow) {
    addCreatedWorkflow(workflow)
    setWorkflowModalOpen(false)
    setActiveTab('workflows')
    navigate(`/browser/rpa/designer/${encodeURIComponent(workflow.workflowId)}`)
  }

  function openSelectorRepairFromStep(step: ProtoRpaDesignerStepLog) {
    const repair = selectorRepairCandidateFromStep(step)
    if (!repair) {
      toast.warning('这个失败步骤没有可修复的选择器')
      return
    }
    const repairContext = { ...repair, runId: designerRun?.runId || repair.runId }
    const profileId = designerRun?.profileId || resolvedRunProfileId || elementSelector.profileId
    setSelectedNodeId(step.nodeId)
    setElementSelector(current => ({
      ...current,
      profileId: profileId || current.profileId,
      targetUrl: repairContext.pageUrl || step.pageUrl || runTargetUrl || current.targetUrl,
      session: current.session && (!profileId || current.session.profileId === profileId) ? current.session : null,
      result: null,
      repair: repairContext,
    }))
    setActiveTab('elementSelector')
    toast.info('已定位失败节点，请重新拾取元素后回填选择器')
  }

  const selectedNode = useMemo(
    () => definition.nodes.find(node => node.id === selectedNodeId) || null,
    [definition.nodes, selectedNodeId],
  )
  const applyResolvedManualPick = useCallback((resolved: RpaAssistantResolvedSelectorPatch | RpaAssistantResolvedSelectorPatch[], configPatch: Record<string, unknown> = {}) => {
    updateDefinition(current => {
      const patches = Array.isArray(resolved) ? resolved : [resolved]
      const targetNodeIDs = new Set(patches.map(patch => patch.nodeId))
      const prepared = {
        ...current,
        nodes: current.nodes.map(node => targetNodeIDs.has(node.id) ? {
          ...node,
          config: { ...node.config, ...stripPickerSelectorProvenance(configPatch, node.config) },
        } : node),
      }
      return patches.reduce(applyResolvedSelectorAssignment, prepared)
    })
  }, [updateDefinition])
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

      <div className={['grid gap-4', designerNavCollapsed ? 'xl:grid-cols-[64px_minmax(0,1fr)]' : 'xl:grid-cols-[238px_minmax(0,1fr)]'].join(' ')}>
        <nav className="rounded-xl border border-[var(--color-border-default)] bg-[var(--color-bg-surface)] p-2">
          <button
            type="button"
            onClick={() => setDesignerNavCollapsed(value => !value)}
            className="mb-2 flex w-full items-center justify-center rounded-lg px-2 py-2 text-[var(--color-text-muted)] hover:bg-[var(--color-bg-muted)]"
            title={designerNavCollapsed ? '展开流程设计菜单' : '收起流程设计菜单'}
          >
            <ArrowLeft className={['h-4 w-4 transition-transform', designerNavCollapsed ? 'rotate-180' : ''].join(' ')} />
          </button>
          {designerTabs.map(tab => {
            const Icon = tab.icon
            const active = activeTab === tab.key
            return (
              <button
                key={tab.key}
                type="button"
                onClick={() => setActiveTab(tab.key)}
                title={designerNavCollapsed ? `${tab.label}：${tab.description}` : undefined}
                className={[
                  'flex w-full items-start gap-3 rounded-lg px-3 py-3 text-left transition-colors',
                  designerNavCollapsed ? 'justify-center px-2' : '',
                  active
                    ? 'bg-[var(--color-accent-muted)] text-[var(--color-accent)]'
                    : 'text-[var(--color-text-secondary)] hover:bg-[var(--color-bg-muted)]',
                ].join(' ')}
              >
                <Icon className="mt-0.5 h-4 w-4 shrink-0" />
                {!designerNavCollapsed ? (
                  <span className="min-w-0">
                    <span className="block text-sm font-medium">{tab.label}</span>
                    <span className="mt-0.5 block text-xs opacity-75">{tab.description}</span>
                  </span>
                ) : null}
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
                  <Button size="sm" variant="secondary" onClick={undoDefinitionChange} disabled={definitionMutationLocked || definitionHistory.past.length === 0}>
                    撤销
                  </Button>
                  <Button size="sm" variant="secondary" onClick={redoDefinitionChange} disabled={definitionMutationLocked || definitionHistory.future.length === 0}>
                    重做
                  </Button>
                  <SearchableSelect
                    className="w-[180px]"
                    value={runProfileId}
                    onChange={setRunProfileId}
                    disabled={definitionMutationLocked || sharedLoading.profiles || actionBusy === 'designer-run' || actionBusy === 'designer-connect'}
                    options={runProfileOptions}
                    searchPlaceholder="搜索实例"
                    title="Designer 试运行实例"
                  />
                  <Input
                    className="w-[220px]"
                    value={runTargetUrl}
                    onChange={event => setRunTargetUrl(event.target.value)}
                    placeholder="留空则打开实例启动页"
                    disabled={definitionMutationLocked || actionBusy === 'designer-run' || actionBusy === 'designer-connect'}
                    title="试运行目标页面（留空可直接冷启动运行，入口重置节点会在浏览器启动前清空数据并重置指纹）"
                  />
                  <Button size="sm" variant="secondary" onClick={() => void connectDesignerTarget()} loading={actionBusy === 'designer-connect'} disabled={definitionMutationLocked || !resolvedRunProfileId || actionBusy === 'designer-run'} title="可选：启动实例并打开目标页面（不连接也可直接运行，冷启动会在浏览器启动前执行入口重置）">
                    <Link2 className="h-3.5 w-3.5" />
                    连接页面
                  </Button>
                  <Button size="sm" variant="secondary" onClick={() => assistant.state.open ? void assistant.close() : assistant.open()} disabled={actionBusy === 'designer-connect'} title="RPA Assistant">
                    <Bot className="h-3.5 w-3.5" />
                  </Button>
                  <Button size="sm" variant="secondary" onClick={() => void runDesignerWorkflow('from-node', selectedNodeId)} loading={actionBusy === 'designer-run'} disabled={definitionMutationLocked || !resolvedRunProfileId || !selectedNodeId || actionBusy === 'designer-connect'}>
                    <Play className="h-3.5 w-3.5" />
                    从当前节点
                  </Button>
                  <Button size="sm" variant="secondary" onClick={() => void runDesignerWorkflow()} loading={actionBusy === 'designer-run'} disabled={definitionMutationLocked || !resolvedRunProfileId || actionBusy === 'designer-connect'}>
                    <Play className="h-3.5 w-3.5" />
                    试运行
                  </Button>
                  {designerPaused ? (
                    <Button size="sm" variant="secondary" onClick={resumeDesignerRun} disabled={definitionMutationLocked || !resolvedRunProfileId || actionBusy === 'designer-run' || actionBusy === 'designer-connect'}>
                      <RotateCw className="h-3.5 w-3.5" />
                      继续
                    </Button>
                  ) : null}
                  {designerRunning ? (
                    <Button size="sm" variant="danger" onClick={() => void cancelDesignerRun()} loading={designerCancelling}>
                      {designerCancelling ? null : <Square className="h-3.5 w-3.5" />}
                      停止
                    </Button>
                  ) : null}
                  <Button size="sm" onClick={() => void saveWorkflow()} loading={actionBusy === 'save'} disabled={definitionMutationLocked || (saveStatus !== 'dirty' && saveStatus !== 'idle')}>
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

          <Suspense fallback={<DesignerPanelFallback />}>
          <div className="flex min-w-0 items-start p-4">
            <div className="min-w-0 flex-1">
            {activeTab === 'workflows' ? (
              <WorkflowsPanel
                workflows={filteredWorkflows}
                loading={workflowsLoading}
                activeWorkflow={activeWorkflow}
                definition={definition}
                designerRun={designerRun}
                designerStorage={designerStorage}
                workflowVersions={workflowVersions}
                workflowVersionsLoading={workflowVersionsLoading}
                selectedNodeId={selectedNodeId}
                connectSourceId={connectSourceId}
                runtimeProfileId={resolvedRunProfileId}
                onAddSelectorHistory={addElementSelectorHistory}
                actionBusy={actionBusy}
                onOpenWorkflow={workflow => navigate(`/browser/rpa/designer/${encodeURIComponent(workflow.workflowId)}`)}
                onCreate={() => setWorkflowModalOpen(true)}
                onDuplicate={workflow => void duplicateWorkflow(workflow)}
                onDelete={workflow => setDeleteTarget(workflow)}
                onApplyEcommerceTemplate={openTemplateLibrary}
                onExportWorkflow={exportWorkflow}
                onExportAllWorkflows={exportAllWorkflows}
                onExportDesignerBundle={() => void exportDesignerBundle()}
                onImportWorkflows={importWorkflowsFile}
                onImportDesignerBundle={importDesignerBundleFile}
                onRefreshWorkflowVersions={() => void loadDesignerWorkflowVersions(activeWorkflow?.workflowId || '', true)}
                onSaveWorkflowDraftVersion={() => void saveWorkflowVersion('draft')}
                onPublishWorkflowVersion={() => void saveWorkflowVersion('published')}
                onRestoreWorkflowVersion={version => void restoreWorkflowVersion(version)}
                onCopyWorkflowVersion={version => void copyWorkflowVersion(version)}
                onDeleteWorkflowVersion={version => void deleteWorkflowVersion(version)}
                onDefinitionChange={updateDefinition}
                onUndo={undoDefinitionChange}
                onRedo={redoDefinitionChange}
                onSelectNode={setSelectedNodeId}
                onSelectedNodeIdsChange={setSelectedCanvasNodeIds}
                onConnectSourceChange={setConnectSourceId}
                onRunNode={nodeId => void runDesignerWorkflow('single-node', nodeId)}
                workflowImportBusy={actionBusy === 'workflow-import'}
                recorder={recorder}
                recorderBusy={actionBusy === 'recorder-start' || actionBusy === 'recorder-stop' || actionBusy === 'recorder-clear'}
                onStartRecorder={() => void startDesignerRecorder()}
                onStopRecorder={() => void stopDesignerRecorder()}
                onRefreshRecorder={() => void refreshDesignerRecorder(true)}
                onClearRecorder={() => void clearDesignerRecorder()}
                onAppendRecorderEvents={appendRecorderEventsToWorkflow}
                bundleBusy={actionBusy === 'workflow-bundle-export' || actionBusy === 'workflow-bundle-import'}
                blockTemplates={blockTemplates}
                blockEditLayouts={blockEditLayouts}
                blockTemplateFor={blockTemplateFor}
                normalizeBlockType={normalizeBlockType}
                controlFlowBlockTypes={controlFlowBlockTypes}
                assistantPreview={assistant.state.preview}
                assistantStatus={assistant.state.status}
                focusedAssistantChangeId={assistant.focusedChangeId}
                recordedEventId={recordedEventId}
                workflowNodeDraftFromRecordedEvent={workflowNodeDraftFromRecordedEvent}
                recorderEventTypeText={recorderEventTypeText}
                recorderEventTargetText={recorderEventTargetText}
                parseWorkflowDefinition={parseWorkflowDefinition}
                createStarterDefinition={createStarterDefinition}
              />
            ) : null}
            {activeTab === 'packages' ? <PackagesPanel workflowId={activeWorkflow?.workflowId || ''} definition={definition} parseDefinition={parseWorkflowDefinition} stringifyDefinition={stringifyWorkflowDefinition} /> : null}
            {activeTab === 'plans' ? (
              <PlansPanel
                workflowId={activeWorkflow?.workflowId || ''}
                definition={definition}
                triggerDefaultConfig={blockTemplateFor('trigger').defaultConfig}
                onDefinitionChange={updateDefinition}
                onSaveDefinition={(nextDefinition, successMessage) => saveWorkflow({ definitionJson: stringifyWorkflowDefinition(nextDefinition) }, { successMessage })}
              />
            ) : null}
            {activeTab === 'storage' ? <StoragePanel definition={definition} workflowId={activeWorkflow?.workflowId || ''} run={designerRun} snapshot={designerStorage} loading={designerStorageLoading} storageVersionRetention={designerSettings.storageVersionRetention} onRefresh={() => void loadDesignerStorageSnapshot(activeWorkflow?.workflowId || '', true)} onSaved={setDesignerStorage} /> : null}
            {activeTab === 'logs' ? (
              <LogsPanel
                run={designerRun}
                history={designerRunHistory}
                historyLoading={designerHistoryLoading}
                historyStatusFilter={designerHistoryStatusFilter}
                historyKeyword={designerHistoryKeyword}
                historyBefore={designerHistoryBefore}
                logExportFormat={designerSettings.exportFormat}
                exportFormatOptions={dataExportOptions}
                focusRequest={designerLogFocusRequest}
                actionBusy={actionBusy}
                onOpenHistoryRun={runId => void openDesignerHistoryRun(runId)}
                onRefreshHistory={() => void loadDesignerRunHistory(activeWorkflow?.workflowId || '', true)}
                onHistoryStatusChange={status => {
                  setDesignerHistoryStatusFilter(status)
                  void loadDesignerRunHistory(activeWorkflow?.workflowId || '', false, { status })
                }}
                onHistoryKeywordChange={setDesignerHistoryKeyword}
                onHistoryBeforeChange={setDesignerHistoryBefore}
                onApplyHistoryFilter={() => void loadDesignerRunHistory(activeWorkflow?.workflowId || '', true)}
                onPruneHistory={filter => void pruneDesignerRunHistory(filter)}
                onCancelRun={() => void cancelDesignerRun()}
                onResumeRun={resumeDesignerRun}
                cancelling={designerCancelling}
                onSelectNode={nodeId => {
                  setSelectedNodeId(nodeId)
                  setActiveTab('workflows')
                }}
                canRepairSelector={step => Boolean(selectorRepairCandidateFromStep(step))}
                onRepairSelector={openSelectorRepairFromStep}
                repair={repair}
                onExportRun={downloadDesignerRunLog}
              />
            ) : null}
            {activeTab === 'settings' ? <SettingsPanel workflowId={activeWorkflow?.workflowId || ''} profileOptions={runProfileOptions} onSettingsChange={setDesignerSettings} /> : null}
            {activeTab === 'elementSelector' ? (
              <ElementSelectorPanel
                selectedNode={selectedNode}
                selectedNodeLabel={selectedNode ? (selectedNode.label || blockTemplateFor(selectedNode.type).label) : ''}
                selectorState={elementSelector}
                onSelectorStateChange={patch => setElementSelector(current => ({ ...current, ...(typeof patch === 'function' ? patch(current) : patch) }))}
                onDefinitionChange={updateDefinition}
                onResolvedSelectorAssignment={applyResolvedManualPick}
              />
            ) : null}
            </div>
            {activeTab === 'workflows' && activeWorkflow ? (
              <RpaAssistantDock
                assistant={assistant}
                selectedNodeCount={selectedCanvasNodeIds.length || (selectedNodeId ? 1 : 0)}
                screenshotMetadata={assistant.state.context?.screenshot || null}
                recentFailure={designerRun?.status === 'failed' ? designerRun.error || 'Run failed' : undefined}
                onOpenSettings={() => navigate(`/settings?section=ai-model&returnTo=${encodeURIComponent(window.location.pathname)}`)}
                onTrialRun={() => {
                  const segment = assistant.lastGeneratedSegment
                  if (segment) {
                    setSelectedNodeId(segment.firstNodeId)
                    void runDesignerWorkflow('from-node', segment.firstNodeId, { definitionOverride: generatedSegmentRunDefinition(segment, definition) })
                    return
                  }
                  void runDesignerWorkflow()
                }}
                onOpenRun={runId => { setActiveTab('logs'); void openDesignerHistoryRun(runId) }}
                onSolidifyNodes={(nodes, edges) => {
                  updateDefinition(current => ({
                    ...current,
                    nodes: [...current.nodes, ...(nodes as typeof current.nodes)],
                    edges: [...current.edges, ...(edges as typeof current.edges)],
                  }), { forceHistory: true })
                }}
              />
            ) : null}
          </div>
          </Suspense>
        </section>
      </div>

      <Suspense fallback={null}>
      <WorkflowCreateModal
        open={workflowModalOpen}
        onClose={() => setWorkflowModalOpen(false)}
        onCreated={handleWorkflowCreated}
      />

      <WorkflowTemplateLibraryModal
        open={templateLibraryOpen}
        definition={definition}
        templates={designerWorkflowTemplates}
        onClose={() => setTemplateLibraryOpen(false)}
        onApplyTemplate={applyWorkflowTemplate}
        onOpenEcommerceWizard={openEcommerceCaptureWizard}
        createEcommerceDefinition={createEcommerceCaptureTemplateDefinition}
        validateDefinition={createEcommerceWorkflowValidationReport}
        downloadNodeSchemaManifest={downloadRpaDesignerNodeSchemaManifest}
      />

      <EcommerceCaptureWizardModal
        open={ecommerceWizardOpen}
        onClose={() => setEcommerceWizardOpen(false)}
        selectorResult={elementSelector.result}
        selectorHistory={elementSelector.history}
        pendingPickRequest={ecommerceWizardPickRequest}
        onOpenElementSelector={() => {
          setEcommerceWizardOpen(false)
          setActiveTab('elementSelector')
          toast.info('请在元素选择器中拾取目标元素，完成后回到工作流目录继续向导')
        }}
        onPickField={startEcommerceWizardFieldPick}
        onPickApplied={handleEcommerceWizardPickApplied}
        onGenerate={applyEcommerceCaptureTemplate}
        createDefaultConfig={createDefaultEcommerceCaptureWizardConfig}
        normalizeConfig={normalizeEcommerceCaptureWizardConfig}
        createPreviewDefinition={createEcommerceCaptureTemplateDefinition}
      />

      <WorkflowCleanupModal
        workflow={deleteTarget}
        selectedNodeCount={selectedCanvasNodeIds.length || (selectedNodeId ? 1 : 0)}
        onClose={() => setDeleteTarget(null)}
        onDeleteWorkflow={workflow => void deleteWorkflow(workflow)}
        onDeleteSelectedNodes={deleteSelectedCanvasNodes}
        onResetCanvas={resetActiveWorkflowCanvas}
      />

      <RpaDesignerRiskApprovalModal
        approval={designerTrialApproval}
        onConfirm={() => void confirmDesignerTrial()}
        onClose={() => void cancelDesignerTrial()}
      />
      </Suspense>

      <ParameterPromptDialog />
    </div>
  )
}

function saveStatusText(status: SaveStatus): string {
  if (status === 'dirty') return '未保存'
  if (status === 'saving') return '保存中'
  if (status === 'saved') return '已保存'
  return '草稿'
}
