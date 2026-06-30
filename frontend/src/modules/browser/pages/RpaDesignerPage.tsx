import {
  ChangeEvent as ReactChangeEvent,
  type CSSProperties,
  DragEvent as ReactDragEvent,
  FormEvent,
  KeyboardEvent as ReactKeyboardEvent,
  PointerEvent as ReactPointerEvent,
  type ReactNode,
  useEffect,
  useMemo,
  useRef,
  useState,
  WheelEvent as ReactWheelEvent
} from 'react'
import {useNavigate, useParams} from 'react-router-dom'
import {
  AlertTriangle,
  ArrowLeft,
  ArrowLeftRight,
  Bell,
  Blocks,
  BookOpen,
  Braces,
  CheckCircle2,
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  CircleDot,
  Clipboard as ClipboardIcon,
  Clock,
  Code2,
  Cookie,
  Copy,
  Database,
  Download,
  Eraser,
  Eye,
  FileText,
  FileUp,
  FolderOpen,
  GitBranch,
  Globe2,
  History,
  Key,
  Keyboard,
  Link2,
  type LucideIcon,
  MessageSquare,
  MousePointer2,
  Package,
  Pencil,
  Pin,
  Play,
  Plus,
  Power,
  RefreshCw,
  Repeat2,
  RotateCw,
  Save,
  ScrollText,
  Search,
  Settings,
  SlidersHorizontal,
  Sparkles,
  Square,
  Star,
  Table2,
  Timer,
  Trash2,
  UploadCloud,
  Variable,
  Workflow,
  X,
} from 'lucide-react'
import {Badge, Button, ConfirmModal, FormItem, Input, Modal, Select, Textarea, toast} from '../../../shared/components'
import {
  cancelRpaDesignerRun,
  chooseRpaDesignerExportDirectory,
  copyRpaDesignerPackage,
  copyRpaDesignerPlan,
  createRpaWorkflow,
  deleteRpaDesignerPackage,
  deleteRpaDesignerPlan,
  deleteRpaDesignerWorkflowVersion,
  deleteRpaWorkflow,
  getRpaDesignerRecorderResult,
  getRpaDesignerRunHistory,
  getRpaDesignerSettings,
  getRpaDesignerStorageSnapshot,
  getRpaElementSelectorResult,
  getRpaSchedulerSnapshot,
  listRpaDesignerPackages,
  listRpaDesignerPlans,
  listRpaDesignerRunHistory,
  listRpaDesignerStorageVersions,
  listRpaDesignerWorkflowVersions,
  listRpaWorkflows,
  onRpaDesignerRunEvent,
  type ProtoRpaDesignerPackage,
  type ProtoRpaDesignerPlan,
  type ProtoRpaDesignerPlanInput,
  type ProtoRpaDesignerRecorderEvent,
  type ProtoRpaDesignerResumeContext,
  type ProtoRpaDesignerRunEvent,
  type ProtoRpaDesignerRunHistoryItem,
  type ProtoRpaDesignerRunMode,
  type ProtoRpaDesignerRunPruneFilter,
  type ProtoRpaDesignerRunResult,
  type ProtoRpaDesignerRunStatus,
  type ProtoRpaDesignerSessionInfo,
  type ProtoRpaDesignerSettings,
  type ProtoRpaDesignerStepLog,
  type ProtoRpaDesignerStorageSnapshot,
  type ProtoRpaDesignerStorageVersionItem,
  type ProtoRpaDesignerStorageVersionPruneFilter,
  type ProtoRpaDesignerWorkflowVersionItem,
  type ProtoRpaElementSelectorPathSegment,
  type ProtoRpaElementSelectorResult,
  type ProtoRpaSchedulerTargetState,
  type ProtoRpaWorkflow,
  type ProtoRpaWorkflowInput,
  pruneRpaDesignerRunHistory,
  pruneRpaDesignerStorageVersions,
  restoreRpaDesignerStorageVersion,
  restoreRpaDesignerWorkflowVersion,
  runRpaDesignerPlanNow,
  runRpaDesignerWorkflow,
  saveRpaDesignerPackage,
  saveRpaDesignerPlan,
  saveRpaDesignerSettings,
  saveRpaDesignerStorageSnapshot,
  saveRpaDesignerWorkflowVersion,
  startRpaDesignerRecorder,
  startRpaDesignerSession,
  startRpaElementSelector,
  stopRpaDesignerRecorder,
  stopRpaElementSelector,
  updateRpaWorkflow,
} from '../../../shared/backend/client'
import {useBrowserSharedData} from '../stores/browserSharedDataStore'

type DesignerTabKey = 'workflows' | 'packages' | 'plans' | 'storage' | 'logs' | 'settings' | 'elementSelector'
type SaveStatus = 'idle' | 'dirty' | 'saving' | 'saved'
type DesignerPackageType = 'workflow-fragment' | 'blocks-group' | 'block-package'
type DesignerPlanStatus = 'draft' | 'ready' | 'disabled'
type DesignerPlanTriggerType = 'interval' | 'cron-job' | 'date' | 'specific-day'
type DesignerExportFormat = 'json' | 'csv' | 'plain-text'
type DesignerPackageReuseScope = 'current-workflow' | 'export-import'
type DesignerStorageDetailKey = 'definitionVariables' | 'variables' | 'allVariables' | 'table' | 'loops' | 'clickTargetPools' | 'detailResults' | 'lastSkus' | 'workflows' | 'notifications' | 'waitConnections' | 'globalData' | 'credentials' | 'dataColumns'
type DesignerSettingsForm = {
  runnerTimeoutMs: number
  defaultProfileId: string
  variableRestoreMode: string
  screenshotSaveMode: string
  downloadSaveMode: string
  downloadDirectory: string
  exportFormat: string
  importConflictMode: string
  logRetention: number
  storageVersionRetention: number
}
type RunDesignerOptions = {
  resumeContext?: ProtoRpaDesignerResumeContext
  targetUrl?: string
}

type ExportPreviewRuntimeContext = {
  storage: Record<string, unknown>
  run: ProtoRpaDesignerRunResult | null
}

const defaultRunProfileOptionValue = '__trace-rpa-default-profile__'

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
  }
}

type DesignerPackageForm = {
  packageId: string
  name: string
  description: string
  packageType: DesignerPackageType
  packageVersion: string
  dependenciesText: string
  reuseScope: DesignerPackageReuseScope
  definitionJson: string
}
type DesignerPackageImportItem = {
  sourcePackageId?: string
  name: string
  description: string
  packageType: DesignerPackageType
  packageMeta: DesignerPackageMeta
  definitionJson: string
}
type DesignerPackageMeta = {
  version: string
  dependencies: string[]
  reuseScope: DesignerPackageReuseScope
}
type DesignerWorkflowImportItem = {
  sourceWorkflowId?: string
  name: string
  remark: string
  definitionJson: string
}
type DesignerWorkflowVersionImportItem = {
  sourceVersionId?: string
  workflowId?: string
  versionNo: number
  name: string
  remark: string
  status: ProtoRpaDesignerWorkflowVersionItem['status']
  definitionJson: string
  sourceOriginVersionId?: string
  createdAt?: string
}
type DesignerPlanImportItem = {
  sourcePlanId?: string
  name: string
  description: string
  planStatus: DesignerPlanStatus
  triggerType: DesignerPlanTriggerType
  trigger: Record<string, unknown>
}
type DesignerBundleImportItem = DesignerWorkflowImportItem & {
  packages: DesignerPackageImportItem[]
  plans: DesignerPlanImportItem[]
  versions: DesignerWorkflowVersionImportItem[]
  storage: Record<string, unknown> | null
  settings: Record<string, unknown> | null
}
type AutomaWorkflowImportRecord = Record<string, unknown>
type AutomaDrawflowNodeRecord = Record<string, unknown>
type AutomaDrawflowEdgeRecord = Record<string, unknown>

type DesignerPlanForm = {
  planId: string
  name: string
  description: string
  planStatus: DesignerPlanStatus
  triggerType: DesignerPlanTriggerType
  interval: number
  delay: number
  fixedDelay: boolean
  expression: string
  date: string
  time: string
  days: number[]
}

type DesignerTab = {
  key: DesignerTabKey
  label: string
  description: string
  icon: LucideIcon
}

type RpaBlockType = string
type BlockGroupKey = '通用' | '浏览器' | 'Web 点击互动' | '控制流' | '数据'

type WorkflowNode = {
  id: string
  type: RpaBlockType
  label: string
  x: number
  y: number
  config: WorkflowNodeConfig
}

type WorkflowEdge = {
  id: string
  source: string
  target: string
  label?: string
  condition?: string
  edgeType?: WorkflowEdgeType
  pathStrategy?: WorkflowEdgePathStrategy
  description?: string
}

type WorkflowDefinition = {
  schemaVersion: number
  nodes: WorkflowNode[]
  edges: WorkflowEdge[]
  variables: Record<string, string>
  settings: Record<string, string>
}

type StorageVariableRow = {
  id: string
  key: string
  valueText: string
}

type WorkflowNodeConfig = Record<string, unknown>

type EcommerceCaptureWizardConfig = {
  listMatchPattern: string
  scrollRepeat: number
  scrollY: number
  scrollWait: number
  poolId: string
  listItemSelector: string
  detailLinkSelector: string
  listTitleSelector: string
  listPriceSelector: string
  listSalesSelector: string
  detailShopSelector: string
  detailTitleSelector: string
  detailPriceSelector: string
  detailCategorySelector: string
  skuColorOptionSelector: string
  skuSizeOptionSelector: string
  skuValueAttribute: string
  skuDisabledSelector: string
  skuPriceSelector: string
  skuStockSelector: string
  exportName: string
  exportType: 'json' | 'csv' | 'plain-text'
}

type ElementSelectorAutoStartMode = 'single' | 'list-root' | 'list-field'

type EcommerceCaptureWizardPickRequest = {
  id: string
  fieldKey: keyof EcommerceCaptureWizardConfig
  label: string
}

type ElementSelectorAutoStartRequest = {
  id: string
  mode: ElementSelectorAutoStartMode
  source: 'ecommerce-wizard'
  label: string
}

type DesignerWorkflowTemplateKind = 'wizard' | 'definition'

type DesignerWorkflowTemplateItem = {
  key: string
  title: string
  description: string
  category: string
  icon: LucideIcon
  tags: string[]
  kind: DesignerWorkflowTemplateKind
  createDefinition?: () => WorkflowDefinition
}

type WorkflowValidationStatus = 'pass' | 'warning' | 'error'

type WorkflowValidationCheck = {
  id: string
  title: string
  description: string
  status: WorkflowValidationStatus
  action: string
}

type WorkflowValidationReport = {
  status: WorkflowValidationStatus
  summary: string
  checks: WorkflowValidationCheck[]
}

type DefinitionChangeOptions = {
  recordHistory?: boolean
  historySnapshot?: WorkflowDefinition
  forceHistory?: boolean
}

type DefinitionChangeHandler = (updater: (current: WorkflowDefinition) => WorkflowDefinition, options?: DefinitionChangeOptions) => void
type SaveWorkflowDefinitionHandler = (definition: WorkflowDefinition, successMessage?: string) => Promise<void>

type DefinitionHistoryState = {
  past: WorkflowDefinition[]
  future: WorkflowDefinition[]
}

type DragState = {
  nodeId: string
  pointerId: number
  startX: number
  startY: number
  nodeX: number
  nodeY: number
  startDefinition: WorkflowDefinition
  moved: boolean
  nodePositions?: Record<string, { x: number; y: number }>
}

type CanvasPanState = {
  pointerId: number
  startX: number
  startY: number
  scrollLeft: number
  scrollTop: number
}

type CanvasSelectionState = {
  pointerId: number
  startX: number
  startY: number
  currentX: number
  currentY: number
  append: boolean
  baseNodeIds: string[]
}

type CanvasViewportState = {
  scrollLeft: number
  scrollTop: number
  clientWidth: number
  clientHeight: number
}

type CanvasSize = {
  width: number
  height: number
  left: number
  top: number
  offsetX: number
  offsetY: number
}

type CanvasRect = {
  left: number
  top: number
  right: number
  bottom: number
}

type ConnectDragState = {
  sourceId: string
  edgeType: WorkflowEdgeType
  pointerId: number
  startX: number
  startY: number
  currentX: number
  currentY: number
}

type BlockTemplate = {
  type: RpaBlockType
  label: string
  group: BlockGroupKey
  icon: LucideIcon
  description: string
  defaultConfig: WorkflowNodeConfig
  automaCategory: string
  automaId: string
  docsUrl: string
  editComponent: string
  runnerHandler: string
  registryStatus: 'aligned' | 'compat'
}

type RenderedEdge = WorkflowEdge & {
  startX: number
  startY: number
  endX: number
  endY: number
  midX: number
  midY: number
}

type WorkflowEdgeType = 'normal' | 'success' | 'fallback' | 'condition-true' | 'condition-false'
type WorkflowEdgePathStrategy = 'bezier' | 'straight' | 'step'

type BlockLibraryPinnedState = {
  favorites: string[]
  pinned: string[]
}

type WorkflowTriggerItem = {
  id: string
  type: string
  data: WorkflowNodeConfig | null
}

type WorkflowParameterItem = {
  name: string
  type: string
  description: string
  defaultValue: unknown
  placeholder: string
  data: WorkflowNodeConfig
}

type ElementSelectorState = {
  profileId: string
  targetUrl: string
  session: ProtoRpaDesignerSessionInfo | null
  result: ProtoRpaElementSelectorResult | null
  history: ProtoRpaElementSelectorResult[]
  repair: SelectorRepairCandidate | null
  listCapture: SelectorListCaptureDraft
  listCaptureHistory: SelectorListCaptureSavedGroup[]
  autoStartRequest: ElementSelectorAutoStartRequest | null
}
type ElementSelectorStatePatch = Partial<ElementSelectorState> | ((current: ElementSelectorState) => Partial<ElementSelectorState>)

type SelectorListCaptureFieldDraft = {
  id: string
  name: string
  dataColumn: string
  selector: string
  relativeSelector: string
  findBy: SelectorValueKind
  source: SelectorListCaptureFieldSource
  attributeName: string
  elementValue: string
  elementValues: string[]
  elementMultiple: boolean
  attributeChildSelector: string
  attributePreview: Record<string, string>
}

type SelectorListCaptureDraft = {
  listId: string
  itemSelector: string
  itemFindBy: SelectorValueKind
  outputMode: 'table' | 'variable' | 'both'
  variableName: string
  fields: SelectorListCaptureFieldDraft[]
  phase: 'idle' | 'naming' | 'fields' | 'field-review'
  itemCount: number
  pendingField: ProtoRpaElementSelectorResult | null
}

type SelectorListCaptureSavedGroup = {
  id: string
  name: string
  capture: SelectorListCaptureDraft
  nodeId: string
  nodeLabel: string
  createdAt: string
  updatedAt: string
}

type RecorderState = {
  profileId: string
  session: ProtoRpaDesignerSessionInfo | null
  active: boolean
  restoreRequested: boolean
  events: ProtoRpaDesignerRecorderEvent[]
  appliedEventIds: string[]
}

type RecorderAppendResult = {
  definition: WorkflowDefinition
  addedCount: number
  lastNodeId: string
  appliedEventIds: string[]
}

type SelectorValueKind = 'cssSelector' | 'xpath'
type SelectorListCaptureFieldSource = 'text' | 'attribute' | 'element'
type SelectorAttributeValueOption = {
  value: string
  label: string
  preview: string
}

type SelectorWriteTarget = {
  key: string
  label: string
  findByKey?: string
  patch?: WorkflowNodeConfig
  keyPath?: Array<string | number>
  findByPath?: Array<string | number>
  hint?: string
  apply?: (params: SelectorApplyParams) => WorkflowNodeConfig
}

type SelectorApplyParams = {
  node: WorkflowNode
  findBy: SelectorValueKind
  selectorValue: string
  result: ProtoRpaElementSelectorResult
  repair: SelectorRepairCandidate | null
  pick: WorkflowNodeConfig
}

type SelectorRepairCandidate = {
  selector: string
  selectorKey: string
  findBy: SelectorValueKind
  pageUrl: string
  runId: string
  stepId: string
  nodeId: string
  nodeType: string
  nodeLabel: string
  error: string
}

type ConfigFieldKind = 'text' | 'textarea' | 'number' | 'boolean' | 'select' | 'json' | 'parameters' | 'string-list' | 'object-list' | 'package-select' | 'code' | 'condition-builder' | 'variable-ref' | 'selector-action' | 'file-list' | 'key-recorder' | 'table-column' | 'insert-data-list' | 'expression' | 'folder-path' | 'dynamic-capture' | 'detail-merge' | 'data-mapping-list' | 'export-field-mappings' | 'export-field-order' | 'export-preview'

type ConfigFieldOption = {
  value: string
  label: string
}

type ConfigFieldVisibleSchema =
  | { op: 'equals' | 'notEquals' | 'emptyOrEquals'; key: string; value: string | number | boolean }
  | { op: 'in' | 'notIn'; key: string; values: string[] }
  | { op: 'bool' | 'notBool' | 'empty' | 'hasObject'; key: string }
  | { op: 'all' | 'any'; conditions: ConfigFieldVisibleSchema[] }
  | { op: 'custom'; description: string }

type ConfigFieldVisiblePredicate = ((config: WorkflowNodeConfig, node: WorkflowNode) => boolean) & {
  _schema?: ConfigFieldVisibleSchema
}

type ConfigEditorContext = {
  variableNames: string[]
  dataColumns: string[]
  nodeOptions: ConfigFieldOption[]
  templateTokens: ConfigFieldOption[]
}

type ConfigObjectFieldDefinition = {
  key: string
  label: string
  kind?: 'text' | 'number' | 'boolean' | 'select' | 'textarea' | 'variable-ref' | 'table-column'
  placeholder?: string
  options?: ConfigFieldOption[]
}

type ConfigFieldDefinition = {
  key: string
  label?: string
  kind?: ConfigFieldKind
  placeholder?: string
  required?: boolean
  hint?: string
  rows?: number
  min?: number
  max?: number
  span?: 'full' | 'half'
  options?: ConfigFieldOption[]
  visible?: ConfigFieldVisiblePredicate
  objectFields?: ConfigObjectFieldDefinition[]
  addLabel?: string
  language?: string
  conditionScope?: 'paths' | 'groups'
}

type ConfigFieldSection = {
  title: string
  description?: string
  fields: ConfigFieldDefinition[]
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

const blockGroupOrder: BlockGroupKey[] = ['通用', '浏览器', 'Web 点击互动', '控制流', '数据']
const canvasDropBlockMime = 'application/x-rpa-block'
const blockLibraryStorageKey = 'trace:rpa-designer:block-library'
const recorderStorageKeyPrefix = 'trace:rpa-designer:recorder'
const canvasWidth = 1320
const canvasHeight = 900
const canvasExpansionPaddingX = 560
const canvasExpansionPaddingY = 360
const workflowNodeWidth = 218
const workflowNodeHeight = 108
const workflowNodeOutputX = 214
const workflowNodeInputX = -4
const workflowNodePortY = 54
const workflowNodeControlTruePortY = 36
const workflowNodeControlFalsePortY = 72
const minCanvasZoom = 0.5
const maxCanvasZoom = 1.8
const canvasZoomStep = 0.1
const edgeTypeOptions = [
  { value: 'normal', label: '普通连线' },
  { value: 'success', label: '成功连线' },
  { value: 'fallback', label: '失败兜底 / fallback' },
  { value: 'condition-true', label: '真：条件成立 / 循环体' },
  { value: 'condition-false', label: '假：条件不成立 / 循环结束' },
]
const controlFlowBlockTypes = new Set(['conditions', 'element-exists', 'repeat-task', 'while-loop', 'loop-data', 'loop-elements', 'loop-breakpoint'])
const controlFlowOutputPorts: Array<{ edgeType: WorkflowEdgeType; label: string; title: string; y: number; className: string }> = [
  { edgeType: 'condition-true', label: '真', title: '真：条件成立、元素存在、次数/数据/元素仍在循环内时执行', y: workflowNodeControlTruePortY, className: 'border-emerald-500 bg-emerald-500 text-white shadow-emerald-500/20' },
  { edgeType: 'condition-false', label: '假', title: '假：条件不成立、元素不存在、循环结束或断点清除后执行', y: workflowNodeControlFalsePortY, className: 'border-rose-500 bg-rose-500 text-white shadow-rose-500/20' },
]
const edgePathStrategyOptions = [
  { value: 'bezier', label: '贝塞尔曲线' },
  { value: 'straight', label: '直线' },
  { value: 'step', label: '折线路径' },
]
const designerPackageTypeOptions: Array<{ value: DesignerPackageType; label: string }> = [
  { value: 'workflow-fragment', label: '工作流片段' },
  { value: 'blocks-group', label: '模块组' },
  { value: 'block-package', label: '节点包' },
]
const designerPlanStatusOptions: Array<{ value: DesignerPlanStatus; label: string }> = [
  { value: 'draft', label: '草稿' },
  { value: 'ready', label: '已准备' },
  { value: 'disabled', label: '已禁用' },
]
const designerPlanTriggerOptions: Array<{ value: DesignerPlanTriggerType; label: string }> = [
  { value: 'interval', label: '间隔计划' },
  { value: 'cron-job', label: 'Cron 定时' },
  { value: 'date', label: '指定日期' },
  { value: 'specific-day', label: '指定星期' },
]
const triggerConfigKeys = [
  'type',
  'interval',
  'delay',
  'fixedDelay',
  'date',
  'time',
  'url',
  'shortcut',
  'activeInInput',
  'isUrlRegex',
  'days',
  'contextMenuName',
  'contextTypes',
  'parameters',
  'preferParamsInTab',
  'observeElement',
  'triggers',
]
const workflowTriggerTypes = [
  { value: 'interval', label: '间隔触发', onlyOne: false, data: { interval: 60, delay: 5, fixedDelay: false } },
  { value: 'cron-job', label: 'Cron 定时触发', onlyOne: false, data: { expression: '' } },
  { value: 'context-menu', label: '右键菜单触发', onlyOne: true, data: { contextMenuName: '', contextTypes: [] } },
  { value: 'date', label: '指定日期触发', onlyOne: false, data: { date: '', time: '00:00' } },
  { value: 'specific-day', label: '指定星期触发', onlyOne: false, data: { days: [], time: '00:00' } },
  { value: 'on-startup', label: '启动时触发', onlyOne: true, data: null },
  { value: 'visit-web', label: '访问网页触发', onlyOne: false, data: { url: '', isUrlRegex: false, supportSPA: false } },
  { value: 'keyboard-shortcut', label: '快捷键触发', onlyOne: false, data: { shortcut: '', activeInInput: false } },
]
const workflowParameterTypes = [
  { value: 'string', label: '文本输入' },
  { value: 'number', label: '数字输入' },
  { value: 'json', label: 'JSON 输入' },
  { value: 'checkbox', label: '勾选框' },
]
const weekDays = [
  { value: 0, label: '周日' },
  { value: 1, label: '周一' },
  { value: 2, label: '周二' },
  { value: 3, label: '周三' },
  { value: 4, label: '周四' },
  { value: 5, label: '周五' },
  { value: 6, label: '周六' },
]
const contextMenuTypes = [
  { value: 'audio', label: '音频' },
  { value: 'editable', label: '可编辑区域' },
  { value: 'image', label: '图片' },
  { value: 'link', label: '链接' },
  { value: 'page', label: '页面' },
  { value: 'password', label: '密码框' },
  { value: 'selection', label: '选中文本' },
  { value: 'video', label: '视频' },
]
const booleanOptions = [
  { value: 'false', label: '否' },
  { value: 'true', label: '是' },
]
const designerRunHistoryStatusOptions = [
  { value: 'all', label: '全部状态' },
  { value: 'success', label: '成功' },
  { value: 'failed', label: '失败' },
  { value: 'paused', label: '暂停' },
  { value: 'cancelled', label: '已取消' },
  { value: 'running', label: '运行中' },
]
const storageVersionSourceOptions = [
  { value: 'all', label: '全部来源' },
  { value: 'run', label: '运行' },
  { value: 'manual', label: '手动' },
  { value: 'import', label: '导入' },
  { value: 'restore', label: '回滚' },
]
const designerSettingsDefaults: DesignerSettingsForm = {
  runnerTimeoutMs: 120000,
  defaultProfileId: '',
  variableRestoreMode: 'saved-storage',
  screenshotSaveMode: 'step-output',
  downloadSaveMode: 'browser-default',
  downloadDirectory: '',
  exportFormat: 'json',
  importConflictMode: 'uniquify',
  logRetention: 50,
  storageVersionRetention: 20,
}
const variableRestoreOptions = [
  { value: 'saved-storage', label: '加载已保存存储' },
  { value: 'definition-only', label: '仅使用流程定义变量' },
]
const screenshotSaveModeOptions = [
  { value: 'step-output', label: '写入 Step 输出' },
  { value: 'downloads', label: '保存到下载目录' },
]
const downloadSaveModeOptions = [
  { value: 'browser-default', label: '浏览器默认策略' },
  { value: 'workflow-downloads', label: '工作流下载目录' },
  { value: 'user-directory', label: '用户选择位置' },
]
const importConflictModeOptions = [
  { value: 'uniquify', label: '自动重命名' },
  { value: 'overwrite', label: '覆盖同名配置' },
  { value: 'skip', label: '跳过冲突项' },
]
const selectorFindOptions = [
  { value: 'cssSelector', label: 'CSS Selector' },
  { value: 'xpath', label: 'XPath' },
]
const scrollTargetOptions = [
  { value: 'page', label: '整个页面' },
  { value: 'element', label: '指定元素' },
]
const scrollStrategyOptions = [
  { value: 'single', label: '单次滚动' },
  { value: 'continuous', label: '持续滚动' },
  { value: 'controlled', label: '受控制流控制' },
]
const onConflictOptions = [
  { value: 'uniquify', label: '自动重命名' },
  { value: 'overwrite', label: '覆盖' },
  { value: 'prompt', label: '弹窗询问' },
]
const dataExportOptions = [
  { value: 'json', label: 'JSON' },
  { value: 'csv', label: 'CSV' },
  { value: 'plain-text', label: '纯文本' },
]
const packageReuseScopeOptions = [
  { value: 'current-workflow', label: '仅当前工作流' },
  { value: 'export-import', label: '通过导入导出复用' },
]
const dataToExportOptions = [
  { value: 'data-columns', label: '数据列' },
  { value: 'detail-results', label: '商品详情结果' },
  { value: 'google-sheets', label: 'Google 表格' },
  { value: 'variable', label: '变量' },
]
const dataMappingSourceOptions = [
  { value: 'table', label: '数据表' },
  { value: 'variable', label: '变量' },
  { value: 'detail-results', label: '商品详情结果（父子结构）' },
  { value: 'detail-results-flat', label: '商品详情结果（SKU 展开）' },
  { value: 'last-detail-result', label: '当前商品详情结果' },
  { value: 'last-skus', label: '当前商品 SKU' },
]
const httpMethodOptions = ['GET', 'POST', 'PUT', 'PATCH', 'DELETE', 'HEAD'].map(value => ({ value, label: value }))
const contentTypeOptions = [
  { value: 'text', label: 'text/plain' },
  { value: 'json', label: 'application/json' },
  { value: 'form-data', label: 'multipart/form-data' },
  { value: 'form', label: 'application/x-www-form-urlencoded' },
]
const responseTypeOptions = [
  { value: 'json', label: 'JSON' },
  { value: 'text', label: '文本' },
  { value: 'base64', label: 'Base64' },
]
const insertDataFileActionOptions = [
  { value: 'default', label: '自动识别' },
  { value: 'text', label: '按文本读取' },
  { value: 'base64', label: 'Base64' },
  { value: 'json', label: 'JSON / CSV / xlsx 数组' },
  { value: 'json-header', label: 'CSV / xlsx 首行作为字段' },
]
const conditionModeOptions = [
  { value: 'compare', label: '值比较' },
  { value: 'element', label: '元素状态' },
  { value: 'data-exists', label: '数据存在' },
  { value: 'code', label: '代码返回' },
]
const conditionLeftSourceOptions = [
  { value: 'value', label: '固定值 / 模板' },
  { value: 'variable', label: '变量' },
  { value: 'last', label: '上一步输出' },
  { value: 'element-text', label: '元素文本' },
  { value: 'element-attribute', label: '元素属性' },
]
const conditionCompareOptions = [
  { value: 'eq', label: '等于' },
  { value: 'eqi', label: '等于（忽略大小写）' },
  { value: 'nq', label: '不等于' },
  { value: 'gt', label: '大于' },
  { value: 'gte', label: '大于等于' },
  { value: 'lt', label: '小于' },
  { value: 'lte', label: '小于等于' },
  { value: 'cnt', label: '包含' },
  { value: 'cni', label: '包含（忽略大小写）' },
  { value: 'nct', label: '不包含' },
  { value: 'nci', label: '不包含（忽略大小写）' },
  { value: 'stw', label: '开头是' },
  { value: 'enw', label: '结尾是' },
  { value: 'rgx', label: '匹配正则' },
  { value: 'itr', label: '为真' },
  { value: 'ifl', label: '为假' },
]
const conditionElementTypeOptions = [
  { value: 'element#exists', label: '元素存在' },
  { value: 'element#notExists', label: '元素不存在' },
  { value: 'element#visible', label: '元素可见' },
  { value: 'element#visibleScreen', label: '元素在屏幕内可见' },
  { value: 'element#invisible', label: '元素不可见' },
  { value: 'element#text', label: '元素文本' },
  { value: 'element#attribute', label: '元素属性' },
]
const saveTargetFields: ConfigFieldDefinition[] = [
  { key: 'assignVariable', label: '分配到变量', kind: 'boolean' },
  { key: 'variableName', label: '变量名', kind: 'variable-ref', placeholder: 'variableName', required: true, visible: configFieldVisibleBool('assignVariable') },
  { key: 'saveData', label: '保存到表格列', kind: 'boolean' },
  { key: 'dataColumn', label: '数据列', kind: 'table-column', placeholder: 'column_name', visible: configFieldVisibleBool('saveData') },
]
const clipboardCopySourceOptions = [
  { value: 'text', label: '手动文本' },
  { value: 'variable', label: '变量' },
  { value: 'table-column', label: '表格列' },
]
const extraRowFields: ConfigFieldDefinition[] = [
  { key: 'addExtraRow', label: '添加额外行', kind: 'boolean' },
  { key: 'extraRowValue', label: '额外行值', kind: 'text', placeholder: 'Text', visible: configFieldVisibleBool('addExtraRow') },
  { key: 'extraRowDataColumn', label: '额外行数据列', kind: 'table-column', visible: configFieldVisibleBool('addExtraRow') },
]
const selectorBaseFields: ConfigFieldDefinition[] = [
  { key: 'findBy', label: '查找方式', kind: 'select', options: selectorFindOptions },
  { key: 'selector', label: '选择器', kind: 'textarea', placeholder: '.element 或 //element', rows: 2, span: 'full', required: true },
  { key: 'waitForSelector', label: '等待元素出现', kind: 'boolean' },
  { key: 'waitSelectorTimeout', label: '等待超时毫秒', kind: 'number', min: 0, visible: configFieldVisibleBool('waitForSelector') },
  { key: 'multiple', label: '匹配多个元素', kind: 'boolean' },
  { key: 'markEl', label: '标记元素', kind: 'boolean', visible: configFieldVisibleEquals('findBy', 'cssSelector') },
  { key: 'selectorAction', label: 'Selector Action', kind: 'selector-action', span: 'full', visible: configFieldVisibleHasObject('selectorAction') },
]
const clickModeOptions = [
  { value: 'single', label: '单元素点击' },
  { value: 'collect-targets', label: '采集点击对象' },
  { value: 'loop-targets', label: '循环点击对象池' },
  { value: 'current-row', label: '当前行点击' },
]
const clickOpenModeOptions = [
  { value: 'current-tab', label: '当前标签页' },
  { value: 'new-tab', label: '新标签页' },
]
const clickFailureStrategyOptions = [
  { value: 'stop', label: '失败停止' },
  { value: 'skip', label: '跳过并继续' },
]
const singleClickVisible = configFieldVisibleEmptyOrEquals('clickMode', 'single')
const collectClickVisible = configFieldVisibleEquals('clickMode', 'collect-targets')
const loopClickVisible = configFieldVisibleEquals('clickMode', 'loop-targets')
const getTextCaptureModeOptions = [
  { value: 'text', label: '普通内容' },
  { value: 'detail-fields', label: '详情字段' },
  { value: 'dynamic', label: '联动规格/价格' },
]
const dynamicCaptureWaitModeOptions = [
  { value: 'text-change', label: '等待文本变化' },
  { value: 'attribute-change', label: '等待属性变化' },
  { value: 'url-change', label: '等待 URL 变化' },
  { value: 'selector-appear', label: '等待元素出现' },
  { value: 'selector-disappear', label: '等待元素消失' },
  { value: 'delay', label: '仅固定等待' },
]
const dynamicCaptureFieldSourceOptions = [
  { value: 'text', label: '文本' },
  { value: 'attribute', label: '属性/元素内容' },
  { value: 'element', label: '完整元素对象' },
  { value: 'html', label: 'HTML' },
]
const dynamicCaptureValueTypeOptions = [
  { value: 'text', label: '文本' },
  { value: 'html', label: '完整 HTML' },
  { value: 'innerHTML', label: '内部 HTML' },
  { value: 'object', label: '完整元素对象' },
  { value: 'attributes', label: '全部属性对象' },
  { value: 'cssSelector', label: 'CSS Selector' },
  { value: 'xpath', label: 'XPath' },
  { value: 'attr:href', label: 'href' },
  { value: 'attr:src', label: 'src' },
  { value: 'attr:title', label: 'title' },
  { value: 'attr:alt', label: 'alt' },
  { value: 'attr:value', label: 'value' },
  { value: 'attr:data-sku-id', label: 'data-sku-id' },
]
const getTextTextVisible = configFieldVisibleEmptyOrEquals('captureMode', 'text')
const getTextDetailVisible = configFieldVisibleEquals('captureMode', 'detail-fields')
const getTextDynamicVisible = configFieldVisibleEquals('captureMode', 'dynamic')
const elementScrollContinuousVisible = configFieldsAny(configFieldVisibleEquals('scrollStrategy', 'continuous'), configFieldVisibleBool('continuousScroll'))
const elementScrollSelectorFields: ConfigFieldDefinition[] = selectorBaseFields
  .filter(field => field.key !== 'multiple')
  .map(field => ({
    ...field,
    required: field.key === 'selector' ? false : field.required,
    visible: field.visible
      ? configFieldsAll(configFieldVisibleNotEquals('scrollTarget', 'page'), field.visible)
      : configFieldVisibleNotEquals('scrollTarget', 'page'),
  }))
const browserEventOptions = [
  { value: 'tab:close', label: '标签页关闭' },
  { value: 'tab:loaded', label: '标签页加载完成' },
  { value: 'tab:create', label: '标签页创建' },
  { value: 'window:create', label: '窗口创建' },
  { value: 'window:close', label: '窗口关闭' },
]
const domEventOptions = [
  { value: 'click', label: '点击' },
  { value: 'dblclick', label: '双击' },
  { value: 'mouseup', label: '鼠标抬起' },
  { value: 'mousedown', label: '鼠标按下' },
  { value: 'mouseenter', label: '鼠标进入' },
  { value: 'mouseleave', label: '鼠标离开' },
  { value: 'mouseover', label: '鼠标悬停进入' },
  { value: 'mouseout', label: '鼠标悬停离开' },
  { value: 'mousemove', label: '鼠标移动' },
  { value: 'focus', label: '获得焦点' },
  { value: 'blur', label: '失去焦点' },
  { value: 'input', label: '输入' },
  { value: 'change', label: '变更' },
  { value: 'keydown', label: '按键按下' },
  { value: 'keyup', label: '按键抬起' },
  { value: 'submit', label: '提交' },
  { value: 'wheel', label: '滚轮' },
]
const uiTextTranslations: Record<string, string> = {
  'Global Data': '全局数据',
  'Global Data JSON': '全局数据 JSON',
  'Delay time (millisecond)': '延迟时间（毫秒）',
  'Data to export': '导出数据来源',
  'Google Sheets refKey': 'Google 表格引用 Key',
  'Export as': '导出格式',
  'CSV BOM Header': 'CSV BOM 头',
  'CSV Delimiter': 'CSV 分隔符',
  Method: '请求方法',
  URL: '网址',
  'URL (optional)': '网址（可选）',
  'Content type': '内容类型',
  'Timeout (0 禁用)': '超时（0 表示禁用）',
  Timeout: '超时',
  Headers: '请求头',
  Header: '请求头',
  Value: '值',
  Body: '请求体',
  'Response type': '响应类型',
  'Data path': '数据路径',
  'Blocks JSON': '模块 JSON',
  'Get text': '读取文本',
  'Insert text': '写入文本',
  'Flow block ID': '流程节点 ID',
  'Icon URL': '图标 URL',
  'Image URL': '图片 URL',
  Small: '小',
  Regular: '常规',
  Large: '大',
  Action: '动作',
  'Stop all workflows': '停止全部工作流',
  'Stop current workflow': '停止当前工作流',
  'Stop specific workflows': '停止指定工作流',
  'Timeout (millisecond, 0 禁用)': '超时（毫秒，0 表示禁用）',
  Parameters: '参数',
  'Tab zoom': '标签页缩放',
  'Find tab by': '查找标签页方式',
  'Match patterns': '匹配模式',
  'Tab title': '标签页标题',
  'Next tab': '下一个标签页',
  'Previous tab': '上一个标签页',
  'Tab index': '标签页序号',
  'Match pattern': '匹配模式',
  Index: '序号',
  Type: '类型',
  'Window state': '窗口状态',
  normal: '普通',
  popup: '弹窗',
  panel: '面板',
  minimized: '最小化',
  maximized: '最大化',
  fullscreen: '全屏',
  Close: '关闭目标',
  tab: '标签页',
  window: '窗口',
  Page: '页面',
  'Full page': '完整页面',
  Element: '元素',
  Events: '事件',
  'Filter URL or Regex': 'URL 或正则过滤',
  'Prompt text': '提示文本',
  'Download ID': '下载 ID',
  'Active tab': '活动标签页',
  'All tabs': '全部标签页',
  'Query match patterns': '查询匹配模式',
  'Query tab title': '查询标签页标题',
  Cookies: 'Cookies',
  Get: '获取',
  Set: '设置',
  Remove: '移除',
  'Get all': '获取全部',
  'JSON Code': 'JSON 代码',
  Name: '名称',
  Path: '路径',
  Domain: '域名',
  'expirationDate (seconds)': '过期时间（秒）',
  Regex: '正则',
  'Regex flags': '正则标记',
  'Scroll X': '横向滚动',
  'Scroll Y': '纵向滚动',
  'Text field': '文本框',
  Select: '下拉选择',
  Checkbox: '复选框',
  Radio: '单选框',
  'Select option by': '选择选项方式',
  'The value': '按值',
  'First option': '第一个选项',
  'Last option': '最后一个选项',
  'Custom position': '自定义位置',
  'Option position': '选项位置',
  Context: '执行上下文',
  Website: '网页',
  Background: '后台',
  'Every new tab': '每个新标签页',
  'Run before page loaded': '页面加载前运行',
  'Preload scripts': '预加载脚本',
  'Script URL': '脚本 URL',
  'Event params': '事件参数',
  'Window type': '窗口类型',
  'Main window': '主窗口',
  IFrame: 'iframe',
  'Press key': '按下按键',
  'Multiple keys': '多个按键',
  Key: '按键',
  Keys: '按键列表',
  Script: '脚本',
  Style: '样式',
  'Repeat for': '重复次数',
  'Conditions JSON': '条件 JSON',
  'Try for': '尝试次数',
  'Loop ID': '循环 ID',
  'Loop through': '循环来源',
  'Data columns': '数据列',
  Numbers: '数字范围',
  'Google Sheets': 'Google 表格',
  'Custom data': '自定义数据',
  'Custom data JSON': '自定义数据 JSON',
  Elements: '元素',
  From: '起始值',
  To: '结束值',
  'Max loop': '最大循环次数',
  'Start index': '开始索引',
  'End index': '结束索引',
  'Load more action': '加载更多动作',
  None: '无',
  Scroll: '滚动',
  Click: '点击',
  'Data list': '数据列表',
  'Delete list': '删除列表',
  'Column / Variable': '列 / 变量',
  'Workflow ID': '工作流 ID',
  Expression: '表达式',
  Match: '匹配',
  Replace: '替换',
  Flags: '标记',
  'Replace value': '替换值',
  'Data source': '数据源',
  Table: '表格',
  Variable: '变量',
  Sources: '来源',
  Source: '来源',
  Text: '文本',
  before: '目标前方',
  after: '目标后方',
  'prev-sibling': '上一个同级位置',
  'next-sibling': '下一个同级位置',
  replace: '替换目标',
  white: '白色',
  yellow: '黄色',
  blue: '蓝色',
  green: '绿色',
  red: '红色',
  style: '样式',
  script: '脚本',
  'CSS Selector': 'CSS 选择器',
  'CSS Selector or XPath': 'CSS 选择器或 XPath',
  XPath: 'XPath',
  Top: '顶部',
  Left: '左侧',
  Height: '高度',
  Width: '宽度',
  'Download IDs': '下载 ID',
  '保存 Download IDs': '保存下载 ID',
  sameSite: 'SameSite 策略',
  httpOnly: '仅 HTTP',
  secure: '安全 Cookie',
  session: '会话 Cookie',
  '添加 Header': '添加请求头',
  '添加 Script': '添加脚本',
  '添加 flag': '添加标记',
  '插入全部 Global Data': '插入全部全局数据',
  '创建时 URL': '创建时网址',
  '从上次 workflow 继续': '从上次工作流继续',
  '自定义 User-Agent': '自定义 User-Agent',
  '包含 HTML 标签': '包含 HTML 标签',
  '使用 JSON 配置': '使用 JSON 配置',
  '使用 textContent': '使用 textContent',
  '文件路径 / URL / base64': '文件路径 / 网址 / Base64',
  'DOM 事件': 'DOM 事件',
  'While 条件': 'While 条件',
  'RegEx 变量': '正则变量',
  'JPEG 质量': 'JPEG 质量',
  '对应 Automa EditExecuteWorkflow 的 workflow 选择、执行 ID 和变量传入。': '对应 Automa 执行工作流编辑器的工作流选择、执行 ID 和变量传入。',
}

function displayText(value: string): string {
  return uiTextTranslations[value] || value
}

function displayOptions(options: ConfigFieldOption[]): ConfigFieldOption[] {
  return options.map(option => ({ ...option, label: displayText(option.label) }))
}

const blockEditLayouts: Record<string, ConfigFieldSection[]> = {
  'execute-workflow': [
    {
      title: '执行目标',
      description: '对应 Automa EditExecuteWorkflow 的 workflow 选择、执行 ID 和变量传入。',
      fields: [
        { key: 'workflowId', label: '工作流 ID', kind: 'text', placeholder: 'workflow-id', required: true },
        { key: 'executeId', label: '执行 ID', kind: 'text', placeholder: 'abc123' },
        { key: 'insertAllVars', label: '插入全部变量', kind: 'boolean' },
        { key: 'insertVars', label: '指定变量', kind: 'text', placeholder: 'varA,varB,varC', span: 'full', visible: configFieldVisibleNotBool('insertAllVars') },
      ],
    },
    {
      title: 'Global Data',
      fields: [
        { key: 'insertAllGlobalData', label: '插入全部 Global Data', kind: 'boolean' },
        { key: 'globalData', label: 'Global Data JSON', kind: 'json', rows: 7, span: 'full', placeholder: '{\n  "key": "value"\n}' },
      ],
    },
  ],
  delay: [
    { title: '延迟', fields: [{ key: 'time', label: 'Delay time (millisecond)', kind: 'number', min: 0, required: true }] },
  ],
  'export-data': [
    {
      title: '导出数据',
      fields: [
        { key: 'dataToExport', label: 'Data to export', kind: 'select', options: dataToExportOptions },
        { key: 'refKey', label: 'Google Sheets refKey', kind: 'text', visible: configFieldVisibleEquals('dataToExport', 'google-sheets') },
        { key: 'variableName', label: '变量名', kind: 'variable-ref', required: true, visible: configFieldVisibleEquals('dataToExport', 'variable') },
        { key: 'name', label: '文件名', kind: 'text', placeholder: 'unnamed' },
        { key: 'exportDir', label: '导出文件夹', kind: 'folder-path', span: 'full', placeholder: '不选择时使用默认 RPA 下载目录' },
        { key: 'onConflict', label: '冲突处理', kind: 'select', options: onConflictOptions },
        { key: 'type', label: 'Export as', kind: 'select', options: dataExportOptions },
        { key: 'addBOMHeader', label: 'CSV BOM Header', kind: 'boolean', visible: configFieldVisibleEquals('type', 'csv') },
        { key: 'csvDelimiter', label: 'CSV Delimiter', kind: 'text', placeholder: ',', visible: configFieldVisibleEquals('type', 'csv') },
        { key: 'textTemplate', label: '纯文本模板', kind: 'textarea', rows: 7, span: 'full', visible: configFieldVisibleEquals('type', 'plain-text'), placeholder: '商品：{{detailTitle}}\n店铺：{{shopName}}\n规格：{{颜色分类}} / {{尺寸}}\n价格：{{price}}', hint: '不填写时按当前 payload 直接转成文本；填写后会按每行数据或每个 SKU 渲染，支持 {{字段名}}、{{skus.0.price}}、{{item.detailUrl}}。' },
        { key: 'rowSeparator', label: '文本行分隔符', kind: 'text', placeholder: '\\n---\\n', visible: configFieldVisibleEquals('type', 'plain-text') },
        { key: 'fieldMappings', label: '字段映射', kind: 'export-field-mappings', span: 'full' },
        { key: 'fieldOrder', label: '字段顺序', kind: 'export-field-order', span: 'full', addLabel: '添加字段' },
        { key: 'previewRows', label: '预览行数', kind: 'number', min: 1 },
        { key: 'previewOnly', label: '仅生成预览不保存', kind: 'boolean' },
        { key: '__exportPreview', label: '导出预览', kind: 'export-preview', span: 'full' },
      ],
    },
  ],
  webhook: [
    {
      title: '请求',
      fields: [
        { key: 'method', label: 'Method', kind: 'select', options: httpMethodOptions },
        { key: 'url', label: 'URL', kind: 'textarea', rows: 2, span: 'full', placeholder: 'http://api.example.com', required: true },
        { key: 'contentType', label: 'Content type', kind: 'select', options: contentTypeOptions },
        { key: 'timeout', label: 'Timeout (0 禁用)', kind: 'number', min: 0 },
        { key: 'headers', label: 'Headers', kind: 'object-list', span: 'full', addLabel: '添加 Header', objectFields: [
          { key: 'name', label: 'Header', placeholder: 'Authorization' },
          { key: 'value', label: 'Value', placeholder: 'Bearer ...' },
        ] },
        { key: 'body', label: 'Body', kind: 'json', rows: 7, span: 'full', visible: configFieldVisibleNotIn('method', ['GET', 'HEAD']) },
      ],
    },
    {
      title: '响应',
      fields: [
        { key: 'responseType', label: 'Response type', kind: 'select', options: responseTypeOptions },
        { key: 'dataPath', label: 'Data path', kind: 'text', placeholder: 'path.to.data', visible: configFieldVisibleEquals('responseType', 'json') },
        ...saveTargetFields,
      ],
    },
  ],
  'blocks-group': [
    {
      title: '模块组',
      description: '可直接写入 Blocks JSON，也可引用包页面保存的模块组/节点包。',
      fields: [
        { key: 'name', label: '组名', kind: 'text' },
        { key: 'packageId', label: '引用包', kind: 'package-select', span: 'full', hint: '选择包后运行时会展开包内 workflow definition；不选择则使用下方 Blocks JSON。' },
        { key: 'blocks', label: 'Blocks JSON', kind: 'json', rows: 6, span: 'full', visible: configFieldVisibleEmpty('packageId') },
      ],
    },
  ],
  'block-package': [
    {
      title: '节点包',
      description: '引用包页面保存的节点包或模块组，运行时会以内联 definition 执行。',
      fields: [
        { key: 'name', label: '名称', kind: 'text' },
        { key: 'packageId', label: '引用包', kind: 'package-select', span: 'full', required: true },
        { key: 'blocks', label: 'Blocks JSON', kind: 'json', rows: 6, span: 'full', visible: configFieldVisibleEmpty('packageId') },
      ],
    },
  ],
  clipboard: [
    {
      title: '剪切板',
      fields: [
        { key: 'type', label: '动作', kind: 'select', options: [{ value: 'get', label: '读取剪切板' }, { value: 'insert', label: '写入剪切板' }] },
        { key: 'copySelectedText', label: '复制页面选中文本', kind: 'boolean', visible: configFieldVisibleEquals('type', 'insert') },
        { key: 'copySource', label: '写入来源', kind: 'select', options: clipboardCopySourceOptions, visible: configFieldsAll(configFieldVisibleEquals('type', 'insert'), configFieldVisibleNotBool('copySelectedText')) },
        { key: 'dataToCopy', label: '要复制的文本', kind: 'textarea', rows: 4, span: 'full', visible: configFieldsAll(configFieldVisibleEquals('type', 'insert'), configFieldVisibleNotBool('copySelectedText'), configFieldVisibleEmptyOrEquals('copySource', 'text')) },
        { key: 'sourceVariableName', label: '来源变量', kind: 'variable-ref', required: true, visible: configFieldsAll(configFieldVisibleEquals('type', 'insert'), configFieldVisibleNotBool('copySelectedText'), configFieldVisibleEquals('copySource', 'variable')) },
        { key: 'sourceDataColumn', label: '来源表格列', kind: 'table-column', required: true, hint: '默认读取最后一行该列的值', visible: configFieldsAll(configFieldVisibleEquals('type', 'insert'), configFieldVisibleNotBool('copySelectedText'), configFieldVisibleEquals('copySource', 'table-column')) },
        ...saveTargetFields.map(field => ({ ...field, visible: field.visible ? configFieldsAll(configFieldVisibleEquals('type', 'get'), field.visible) : configFieldVisibleEquals('type', 'get') })),
      ],
    },
  ],
  'wait-connections': [
    { title: '等待连接', fields: [{ key: 'timeout', label: 'Timeout', kind: 'number', min: 0 }, { key: 'specificFlow', label: '指定连接流', kind: 'boolean' }, { key: 'flowBlockId', label: 'Flow block ID', kind: 'text', visible: configFieldVisibleBool('specificFlow') }] },
  ],
  notification: [
    { title: '通知', fields: [{ key: 'title', label: '标题', kind: 'text', placeholder: 'Hello world!', required: true }, { key: 'message', label: '消息', kind: 'textarea', rows: 3, span: 'full' }, { key: 'iconUrl', label: 'Icon URL', kind: 'text', placeholder: 'https://example.com/icon.png' }, { key: 'imageUrl', label: 'Image URL', kind: 'text', placeholder: 'https://example.com/image.png' }] },
  ],
  note: [
    { title: '注释卡片', fields: [{ key: 'drawing', label: '绘制模式', kind: 'boolean' }, { key: 'color', label: '颜色', kind: 'select', options: ['white', 'yellow', 'blue', 'green', 'red'].map(value => ({ value, label: value })) }, { key: 'fontSize', label: '字体大小', kind: 'select', options: [{ value: 'small', label: 'Small' }, { value: 'regular', label: 'Regular' }, { value: 'large', label: 'Large' }] }, { key: 'width', label: '宽度', kind: 'number', min: 120 }, { key: 'height', label: '高度', kind: 'number', min: 80 }] },
  ],
  'workflow-state': [
    {
      title: '工作流状态',
      fields: [
        { key: 'type', label: 'Action', kind: 'select', options: [{ value: 'stop-all', label: 'Stop all workflows' }, { value: 'stop-current', label: 'Stop current workflow' }, { value: 'stop-specific', label: 'Stop specific workflows' }] },
        { key: 'exceptCurrent', label: '排除当前工作流', kind: 'boolean', visible: configFieldVisibleEquals('type', 'stop-all') },
        { key: 'throwError', label: '停止当前时抛出错误', kind: 'boolean', visible: configFieldVisibleEquals('type', 'stop-current') },
        { key: 'errorMessage', label: '错误信息', kind: 'text', visible: configFieldsAll(configFieldVisibleEquals('type', 'stop-current'), configFieldVisibleBool('throwError')) },
        { key: 'workflowsToStop', label: '指定工作流 ID 列表', kind: 'string-list', span: 'full', addLabel: '添加工作流 ID', visible: configFieldVisibleEquals('type', 'stop-specific') },
      ],
    },
  ],
  'parameter-prompt': [
    { title: '参数提醒', fields: [{ key: 'timeout', label: 'Timeout (millisecond, 0 禁用)', kind: 'number', min: 0 }, { key: 'parameters', label: 'Parameters', kind: 'parameters', span: 'full' }] },
  ],
  'new-tab': [
    {
      title: '新建标签页',
      fields: [
        { key: 'url', label: 'URL', kind: 'text', placeholder: 'https://example.com/' },
        { key: 'active', label: '设为活动标签页', kind: 'boolean' },
        { key: 'waitTabLoaded', label: '等待标签页加载', kind: 'boolean' },
        { key: 'waitTabLoadedTimeout', label: '等待加载超时毫秒', kind: 'number', min: 0, visible: configFieldVisibleBool('waitTabLoaded') },
        { key: 'updatePrevTab', label: '更新前一个标签页引用', kind: 'boolean' },
        { key: 'inGroup', label: '加入标签页组', kind: 'boolean' },
        { key: 'customUserAgent', label: '自定义 User-Agent', kind: 'boolean' },
        { key: 'userAgent', label: 'User-Agent', kind: 'textarea', rows: 2, span: 'full', visible: configFieldVisibleBool('customUserAgent') },
        { key: 'tabZoom', label: 'Tab zoom', kind: 'number', min: 0.25, max: 4.5 },
      ],
    },
  ],
  'switch-tab': [
    {
      title: '切换标签页',
      fields: [
        { key: 'findTabBy', label: '查找标签页', kind: 'select', options: [{ value: 'match-patterns', label: '匹配 URL' }, { value: 'last-detail-target', label: '上次详情标签页' }, { value: 'last-source-target', label: '上次来源标签页' }, { value: 'last-click-target-url', label: '上次点击对象 URL' }, { value: 'target-id', label: '指定 targetId' }, { value: 'tab-title', label: '标题' }, { value: 'next-tab', label: '下一个标签页' }, { value: 'prev-tab', label: '上一个标签页' }, { value: 'tab-index', label: '索引' }] },
        { key: 'matchPattern', label: 'Match pattern', kind: 'text', placeholder: 'https://example.com/*', required: true, visible: configFieldVisibleEquals('findTabBy', 'match-patterns') },
        { key: 'targetId', label: 'targetId', kind: 'text', visible: configFieldVisibleEquals('findTabBy', 'target-id') },
        { key: 'tabTitle', label: 'Tab title', kind: 'text', visible: configFieldVisibleEquals('findTabBy', 'tab-title') },
        { key: 'tabIndex', label: 'Index', kind: 'number', min: 0, visible: configFieldVisibleEquals('findTabBy', 'tab-index') },
        { key: 'createIfNoMatch', label: '无匹配时创建', kind: 'boolean', visible: configFieldVisibleIn('findTabBy', ['match-patterns', 'tab-title']) },
        { key: 'url', label: '创建时 URL', kind: 'text', placeholder: 'https://example.com', visible: configFieldsAll(configFieldVisibleIn('findTabBy', ['match-patterns', 'tab-title']), configFieldVisibleBool('createIfNoMatch')) },
        { key: 'activeTab', label: '设为活动标签页', kind: 'boolean' },
        { key: 'waitTabLoaded', label: '等待标签页加载', kind: 'boolean' },
        { key: 'waitTabLoadedTimeout', label: '等待加载超时毫秒', kind: 'number', min: 0, visible: configFieldVisibleBool('waitTabLoaded') },
      ],
    },
  ],
  'new-window': [
    {
      title: '新建窗口',
      fields: [
        { key: 'type', label: 'Type', kind: 'select', options: ['normal', 'popup', 'panel'].map(value => ({ value, label: value })) },
        { key: 'url', label: 'URL (optional)', kind: 'text', placeholder: 'https://example.com' },
        { key: 'waitTabLoaded', label: '等待窗口加载', kind: 'boolean' },
        { key: 'waitTabLoadedTimeout', label: '等待加载超时毫秒', kind: 'number', min: 0, visible: configFieldVisibleBool('waitTabLoaded') },
        { key: 'windowState', label: 'Window state', kind: 'select', options: ['normal', 'minimized', 'maximized', 'fullscreen'].map(value => ({ value, label: value })) },
        { key: 'incognito', label: '无痕窗口', kind: 'boolean' },
        { key: 'top', label: 'Top', kind: 'number', visible: configFieldVisibleEquals('windowState', 'normal') },
        { key: 'left', label: 'Left', kind: 'number', visible: configFieldVisibleEquals('windowState', 'normal') },
        { key: 'height', label: 'Height', kind: 'number', visible: configFieldVisibleEquals('windowState', 'normal') },
        { key: 'width', label: 'Width', kind: 'number', visible: configFieldVisibleEquals('windowState', 'normal') },
      ],
    },
  ],
  'close-tab': [
    {
      title: '关闭标签页/窗口',
      fields: [
        { key: 'closeType', label: '关闭类型', kind: 'select', options: [{ value: 'tab', label: '标签页' }, { value: 'window', label: '窗口' }] },
        { key: 'closeTarget', label: '关闭目标', kind: 'select', options: [{ value: 'active-tab', label: '当前活动标签页' }, { value: 'last-detail-target', label: '上次详情标签页' }, { value: 'url-match', label: '按 URL 匹配' }], visible: configFieldVisibleEquals('closeType', 'tab') },
        { key: 'activeTab', label: '关闭活动标签页', kind: 'boolean', visible: configFieldsAll(configFieldVisibleEquals('closeType', 'tab'), configFieldVisibleEmptyOrEquals('closeTarget', 'active-tab')) },
        { key: 'url', label: 'Match pattern', kind: 'text', placeholder: 'http://example.com/*', visible: configFieldsAll(configFieldVisibleEquals('closeType', 'tab'), configFieldVisibleEquals('closeTarget', 'url-match')) },
        { key: 'activateAfterClose', label: '关闭后激活', kind: 'select', options: [{ value: 'auto', label: '自动' }, { value: 'source-target', label: '上次来源标签页' }], visible: configFieldVisibleEquals('closeType', 'tab') },
        { key: 'allWindows', label: '全部窗口', kind: 'boolean', visible: configFieldVisibleEquals('closeType', 'window') },
      ],
    },
  ],
  'take-screenshot': [
    {
      title: '截图',
      fields: [
        { key: 'type', label: '截图类型', kind: 'select', options: [{ value: 'page', label: 'Page' }, { value: 'fullpage', label: 'Full page' }, { value: 'element', label: 'Element' }] },
        { key: 'selector', label: '元素选择器', kind: 'text', placeholder: '.element', required: true, visible: configFieldVisibleEquals('type', 'element') },
        { key: 'captureActiveTab', label: '捕获活动标签页', kind: 'boolean' },
        { key: 'saveToComputer', label: '保存到电脑', kind: 'boolean' },
        { key: 'fileName', label: '文件名', kind: 'text', visible: configFieldVisibleBool('saveToComputer') },
        { key: 'ext', label: '图片类型', kind: 'select', options: [{ value: 'png', label: 'PNG' }, { value: 'jpeg', label: 'JPEG' }], visible: configFieldVisibleBool('saveToComputer') },
        { key: 'quality', label: 'JPEG 质量', kind: 'number', min: 0, max: 100, visible: configFieldVisibleEquals('ext', 'jpeg') },
        { key: 'saveToColumn', label: '保存到表格列', kind: 'boolean' },
        { key: 'dataColumn', label: '数据列', kind: 'table-column', visible: configFieldVisibleBool('saveToColumn') },
        { key: 'assignVariable', label: '分配到变量', kind: 'boolean' },
        { key: 'variableName', label: '变量名', kind: 'variable-ref', visible: configFieldVisibleBool('assignVariable') },
      ],
    },
  ],
  'browser-event': [
    {
      title: '浏览器事件',
      fields: [
        { key: 'timeout', label: 'Timeout', kind: 'number', min: 0 },
        { key: 'eventName', label: 'Events', kind: 'select', options: browserEventOptions },
        { key: 'activeTabLoaded', label: '活动标签页加载完成', kind: 'boolean', visible: configFieldVisibleEquals('eventName', 'tab:loaded') },
        { key: 'tabLoadedUrl', label: 'Match pattern', kind: 'text', placeholder: 'https://example.org/*', visible: configFieldsAll(configFieldVisibleEquals('eventName', 'tab:loaded'), configFieldVisibleNotBool('activeTabLoaded')) },
        { key: 'tabUrl', label: 'Filter URL or Regex', kind: 'text', visible: configFieldVisibleIn('eventName', ['tab:create', 'window:create']) },
        { key: 'setAsActiveTab', label: '设为活动标签页', kind: 'boolean', visible: configFieldVisibleIn('eventName', ['tab:create', 'window:create']) },
      ],
    },
  ],
  'handle-dialog': [
    { title: '处理对话框', fields: [{ key: 'accept', label: '接受对话框', kind: 'boolean' }, { key: 'promptText', label: 'Prompt text', kind: 'text', placeholder: 'Text', visible: configFieldVisibleBool('accept') }] },
  ],
  'handle-download': [
    {
      title: '处理下载',
      fields: [
        { key: 'timeout', label: 'Timeout', kind: 'number', min: 0 },
        { key: 'downloadId', label: 'Download ID', kind: 'text', placeholder: '0' },
        { key: 'filename', label: '文件名（可选）', kind: 'text', placeholder: 'file', visible: configFieldVisibleEmpty('downloadId') },
        { key: 'onConflict', label: '冲突处理', kind: 'select', options: onConflictOptions, visible: configFieldVisibleEmpty('downloadId') },
        { key: 'waitForDownload', label: '等待文件下载完成', kind: 'boolean' },
        ...saveTargetFields.map(field => ({ ...field, visible: field.visible ? configFieldsAll(configFieldVisibleBool('waitForDownload'), field.visible) : configFieldVisibleBool('waitForDownload') })),
      ],
    },
  ],
  'tab-url': [
    { title: '获取标签页 URL', fields: [{ key: 'type', label: '标签页范围', kind: 'select', options: [{ value: 'active-tab', label: 'Active tab' }, { value: 'all', label: 'All tabs' }] }, { key: 'qMatchPatterns', label: 'Query match patterns', kind: 'text', placeholder: 'https://example.com/*', visible: configFieldVisibleEquals('type', 'all') }, { key: 'qTitle', label: 'Query tab title', kind: 'text', visible: configFieldVisibleEquals('type', 'all') }, ...saveTargetFields] },
  ],
  cookie: [
    {
      title: 'Cookies',
      fields: [
        { key: 'type', label: '动作', kind: 'select', options: [{ value: 'get', label: 'Get' }, { value: 'set', label: 'Set' }, { value: 'remove', label: 'Remove' }] },
        { key: 'getAll', label: 'Get all', kind: 'boolean', visible: configFieldVisibleEquals('type', 'get') },
        { key: 'useJson', label: '使用 JSON 配置', kind: 'boolean' },
        { key: 'jsonCode', label: 'JSON Code', kind: 'json', rows: 7, span: 'full', visible: configFieldVisibleBool('useJson') },
        { key: 'url', label: 'URL', kind: 'text', placeholder: 'https://example.com/', visible: configFieldVisibleNotBool('useJson') },
        { key: 'name', label: 'Name', kind: 'text', placeholder: 'site-cookie', visible: configFieldVisibleNotBool('useJson') },
        { key: 'value', label: 'Value', kind: 'text', visible: configFieldsAll(configFieldVisibleEquals('type', 'set'), configFieldVisibleNotBool('useJson')) },
        { key: 'path', label: 'Path', kind: 'text', placeholder: '/', visible: configFieldVisibleNotBool('useJson') },
        { key: 'domain', label: 'Domain', kind: 'text', placeholder: '.example.com', visible: configFieldsAll(configFieldVisibleIn('type', ['get', 'set']), configFieldVisibleNotBool('useJson')) },
        { key: 'sameSite', label: 'sameSite', kind: 'text', placeholder: 'lax', visible: configFieldsAll(configFieldVisibleEquals('type', 'set'), configFieldVisibleNotBool('useJson')) },
        { key: 'expirationDate', label: 'expirationDate (seconds)', kind: 'text', visible: configFieldsAll(configFieldVisibleEquals('type', 'set'), configFieldVisibleNotBool('useJson')) },
        { key: 'httpOnly', label: 'httpOnly', kind: 'boolean', visible: configFieldVisibleEquals('type', 'set') },
        { key: 'secure', label: 'secure', kind: 'boolean', visible: configFieldVisibleIn('type', ['get', 'set']) },
        ...saveTargetFields.map(field => ({ ...field, visible: field.visible ? configFieldsAll(configFieldVisibleEquals('type', 'get'), field.visible) : configFieldVisibleEquals('type', 'get') })),
      ],
    },
  ],
  'event-click': [
    { title: '点击模式', fields: [{ key: 'clickMode', label: '模式', kind: 'select', options: clickModeOptions }, { key: 'poolId', label: '对象池 ID', kind: 'text', placeholder: 'taobaoItems', visible: configFieldVisibleIn('clickMode', ['collect-targets', 'loop-targets']) }] },
    { title: '单元素点击', fields: selectorBaseFields.map(field => ({ ...field, visible: field.visible ? configFieldsAll(singleClickVisible, field.visible) : singleClickVisible })) },
    {
      title: '采集点击对象',
      description: '接在滚动元素后面时，只补充可点击详情对象池，不立即点击详情。',
      fields: [
        { key: 'itemSelector', label: '列表项选择器', kind: 'textarea', rows: 2, span: 'full', required: true, visible: collectClickVisible },
        { key: 'itemFindBy', label: '列表项查找方式', kind: 'select', options: selectorFindOptions, visible: collectClickVisible },
        { key: 'targetSelector', label: '点击目标选择器', kind: 'textarea', rows: 2, span: 'full', placeholder: 'a[href]', visible: collectClickVisible },
        { key: 'targetFindBy', label: '点击目标查找方式', kind: 'select', options: selectorFindOptions, visible: collectClickVisible },
        { key: 'waitForSelector', label: '等待列表项出现', kind: 'boolean', visible: collectClickVisible },
        { key: 'waitSelectorTimeout', label: '等待超时毫秒', kind: 'number', min: 0, visible: configFieldsAll(collectClickVisible, configFieldVisibleBool('waitForSelector')) },
        { key: 'maxTargets', label: '最大对象数', kind: 'number', min: 0, visible: collectClickVisible },
        { key: 'resetPoolOnStart', label: '运行前清空对象池', kind: 'boolean', visible: collectClickVisible },
      ],
    },
    {
      title: '循环点击对象池',
      description: '对象池还有下一个时走真分支；对象池完成后走假分支。',
      fields: [
        { key: 'openMode', label: '打开方式', kind: 'select', options: clickOpenModeOptions, visible: loopClickVisible },
        { key: 'waitNewTab', label: '等待新标签页', kind: 'boolean', visible: loopClickVisible },
        { key: 'waitNewTabTimeout', label: '等待新标签页超时毫秒', kind: 'number', min: 0, visible: configFieldsAll(loopClickVisible, configFieldVisibleBool('waitNewTab')) },
        { key: 'retryMissingTargetByUrl', label: 'DOM 丢失时用 URL 打开', kind: 'boolean', visible: loopClickVisible },
        { key: 'failureStrategy', label: '失败策略', kind: 'select', options: clickFailureStrategyOptions, visible: loopClickVisible },
        { key: 'maxRetries', label: '失败重试次数', kind: 'number', min: 0, visible: loopClickVisible },
      ],
    },
  ],
  'get-text': [
    { title: '采集模式', fields: [{ key: 'captureMode', label: '模式', kind: 'select', options: getTextCaptureModeOptions }] },
    { title: '查找元素', fields: selectorBaseFields.map(field => ({ ...field, visible: field.visible ? configFieldsAll(getTextTextVisible, field.visible) : getTextTextVisible })) },
    { title: '提取内容', fields: [{ key: 'regex', label: 'Regex', kind: 'text', visible: getTextTextVisible }, { key: 'regexExp', label: 'Regex flags', kind: 'string-list', addLabel: '添加 flag', visible: getTextTextVisible }, { key: 'prefixText', label: '前缀文本', kind: 'text', visible: getTextTextVisible }, { key: 'suffixText', label: '后缀文本', kind: 'text', visible: getTextTextVisible }, { key: 'includeTags', label: '包含 HTML 标签', kind: 'boolean', visible: getTextTextVisible }, { key: 'useTextContent', label: '使用 textContent', kind: 'boolean' }] },
    { title: '列表采集', description: '由元素选择器生成；列表项 selector + 字段 selector 批量写入变量或表格。', fields: [{ key: 'listCapture', label: '兼容单列表 JSON', kind: 'json', rows: 8, span: 'full', visible: getTextTextVisible }, { key: 'listCaptures', label: '多组列表采集 JSON', kind: 'json', rows: 10, span: 'full', visible: getTextTextVisible }] },
    {
      title: '详情字段',
      description: '一次读取店铺名、商品名、基础价格等详情页字段，结果写入 lastDetail / __lastDetail。',
      fields: [
        { key: 'detailFields', label: '详情字段 JSON', kind: 'json', rows: 10, span: 'full', visible: getTextDetailVisible },
        { key: 'saveTo', label: '保存变量名', kind: 'variable-ref', placeholder: 'lastDetail', visible: getTextDetailVisible },
        { key: 'appendDetailResult', label: '立即追加到详情结果', kind: 'boolean', visible: getTextDetailVisible },
      ],
    },
    {
      title: '联动规格/价格',
      description: '枚举颜色、尺寸等可点击选项，点击后采集价格、库存等字段，结果写入 skus / __detailResults。',
      fields: [
        { key: 'dynamicCapture', label: '联动采集配置', kind: 'dynamic-capture', span: 'full', visible: getTextDynamicVisible },
        { key: 'saveTo', label: 'SKU 保存变量名', kind: 'variable-ref', placeholder: 'skus', visible: getTextDynamicVisible },
        { key: 'appendMode', label: '写入方式', kind: 'select', options: [{ value: 'variable', label: '只写变量' }, { value: 'table', label: '只写表格' }, { value: 'variable-and-table', label: '变量和表格' }], visible: getTextDynamicVisible },
      ],
    },
    { title: '保存结果', fields: [...saveTargetFields, ...extraRowFields] },
  ],
  'element-scroll': [
    { title: '滚动目标', fields: [{ key: 'scrollTarget', label: '滚动目标', kind: 'select', options: scrollTargetOptions, hint: '选择“整个页面”时不需要 selector，只按横向/纵向增量滚动当前页面。' }] },
    { title: '查找元素', fields: elementScrollSelectorFields },
    {
      title: '滚动',
      description: '单次滚动只滚动一步；持续滚动会在本节点内反复滚动并等待懒加载；受控制流控制适合放在重复任务、While 或循环节点内部。',
      fields: [
        { key: 'scrollStrategy', label: '滚动策略', kind: 'select', options: scrollStrategyOptions },
        { key: 'scrollIntoView', label: '滚动到可视区域', kind: 'boolean', visible: configFieldVisibleNotEquals('scrollTarget', 'page') },
        { key: 'scrollTimeout', label: '保护超时毫秒（0 不按时间停止）', kind: 'number', min: 0, visible: elementScrollContinuousVisible },
        { key: 'maxIdleScrolls', label: '空转停止次数（0 不因空转停止）', kind: 'number', min: 0, visible: elementScrollContinuousVisible },
        { key: 'maxScrollSteps', label: '最大滚动步数（0 不限制）', kind: 'number', min: 0, visible: elementScrollContinuousVisible },
        { key: 'scrollWait', label: '每次滚动后等待毫秒', kind: 'number', min: 0 },
        { key: 'scrollX', label: '横向滚动增量', kind: 'number', visible: configFieldsAny(configFieldVisibleEquals('scrollTarget', 'page'), elementScrollContinuousVisible, configFieldVisibleNotBool('scrollIntoView')) },
        { key: 'scrollY', label: '纵向滚动增量', kind: 'number', visible: configFieldsAny(configFieldVisibleEquals('scrollTarget', 'page'), elementScrollContinuousVisible, configFieldVisibleNotBool('scrollIntoView')) },
        { key: 'smooth', label: '平滑滚动', kind: 'boolean' },
        { key: 'incX', label: '增量 X', kind: 'boolean', visible: configFieldVisibleNever('旧版兼容字段，由 scrollX 替代') },
        { key: 'incY', label: '增量 Y', kind: 'boolean', visible: configFieldVisibleNever('旧版兼容字段，由 scrollY 替代') },
      ],
    },
  ],
  link: [
    { title: '查找链接元素', fields: selectorBaseFields.filter(field => field.key !== 'multiple') },
    { title: '打开方式', fields: [{ key: 'openInNewTab', label: '新标签页打开', kind: 'boolean' }] },
  ],
  'attribute-value': [
    { title: '查找元素', fields: selectorBaseFields },
    { title: '属性', fields: [{ key: 'action', label: '动作', kind: 'select', options: [{ value: 'get', label: 'Get' }, { value: 'set', label: 'Set' }] }, { key: 'attributeName', label: '属性名', kind: 'text', placeholder: 'name', required: true }, { key: 'attributeValue', label: '属性值', kind: 'text', placeholder: 'value', visible: configFieldVisibleEquals('action', 'set') }] },
    { title: '保存结果', fields: [...saveTargetFields, ...extraRowFields].map(field => ({ ...field, visible: field.visible ? configFieldsAll(configFieldVisibleEquals('action', 'get'), field.visible) : configFieldVisibleEquals('action', 'get') })) },
  ],
  forms: [
    { title: '查找元素', fields: selectorBaseFields },
    { title: '表单动作', fields: [{ key: 'getValue', label: '获取表单值', kind: 'boolean' }, { key: 'type', label: '表单类型', kind: 'select', options: [{ value: 'text-field', label: 'Text field' }, { value: 'select', label: 'Select' }, { value: 'checkbox', label: 'Checkbox' }, { value: 'radio', label: 'Radio' }], visible: configFieldVisibleNotBool('getValue') }, { key: 'selected', label: '选中', kind: 'boolean', visible: configFieldsAll(configFieldVisibleNotBool('getValue'), configFieldVisibleIn('type', ['checkbox', 'radio'])) }, { key: 'value', label: '输入值', kind: 'textarea', rows: 3, span: 'full', visible: configFieldsAll(configFieldVisibleNotBool('getValue'), configFieldVisibleIn('type', ['text-field', 'select'])) }, { key: 'clearValue', label: '输入前清空', kind: 'boolean', visible: configFieldsAll(configFieldVisibleNotBool('getValue'), configFieldVisibleIn('type', ['text-field', 'select'])) }, { key: 'selectOptionBy', label: 'Select option by', kind: 'select', options: [{ value: 'value', label: 'The value' }, { value: 'first-option', label: 'First option' }, { value: 'last-option', label: 'Last option' }, { value: 'custom-position', label: 'Custom position' }], visible: configFieldsAll(configFieldVisibleNotBool('getValue'), configFieldVisibleEquals('type', 'select')) }, { key: 'optionPosition', label: 'Option position', kind: 'text', visible: configFieldsAll(configFieldVisibleNotBool('getValue'), configFieldVisibleEquals('type', 'select'), configFieldVisibleEquals('selectOptionBy', 'custom-position')) }, { key: 'delay', label: '输入延迟毫秒', kind: 'number', min: 0, visible: configFieldsAll(configFieldVisibleNotBool('getValue'), configFieldVisibleEquals('type', 'text-field')) }] },
    { title: '保存结果', fields: saveTargetFields.map(field => ({ ...field, visible: field.visible ? configFieldsAll(configFieldVisibleBool('getValue'), field.visible) : configFieldVisibleBool('getValue') })) },
  ],
  'javascript-code': [
    { title: '执行上下文', fields: [{ key: 'timeout', label: 'Timeout', kind: 'number', min: 0, visible: configFieldVisibleNotBool('everyNewTab') }, { key: 'context', label: 'Context', kind: 'select', options: [{ value: 'website', label: 'Website' }, { value: 'background', label: 'Background' }], visible: configFieldVisibleNotBool('everyNewTab') }, { key: 'everyNewTab', label: 'Every new tab', kind: 'boolean' }, { key: 'runBeforeLoad', label: 'Run before page loaded', kind: 'boolean' }] },
    { title: '代码', fields: [{ key: 'code', label: 'JavaScript', kind: 'code', language: 'javascript', rows: 14, span: 'full', required: true }, { key: 'preloadScripts', label: 'Preload scripts', kind: 'object-list', span: 'full', addLabel: '添加 Script', objectFields: [{ key: 'src', label: 'Script URL', placeholder: 'http://example.com/script.js' }, { key: 'removeAfterExec', label: '执行后移除', kind: 'boolean' }] }] },
  ],
  'trigger-event': [
    { title: '查找元素', fields: selectorBaseFields },
    { title: 'DOM 事件', fields: [{ key: 'eventName', label: '事件', kind: 'select', options: domEventOptions, required: true }, { key: 'eventType', label: '事件类型', kind: 'text' }, { key: 'eventParams', label: 'Event params', kind: 'json', rows: 6, span: 'full' }] },
  ],
  'switch-to': [
    { title: '切换框架', fields: [{ key: 'windowType', label: 'Window type', kind: 'select', options: [{ value: 'main-window', label: 'Main window' }, { value: 'iframe', label: 'IFrame' }] }, { key: 'findBy', label: '查找方式', kind: 'select', options: selectorFindOptions, visible: configFieldVisibleEquals('windowType', 'iframe') }, { key: 'selector', label: 'iframe 选择器', kind: 'text', placeholder: 'CSS Selector or XPath', visible: configFieldVisibleEquals('windowType', 'iframe'), required: true }] },
  ],
  'upload-file': [
    { title: '查找上传控件', fields: selectorBaseFields.filter(field => field.key !== 'multiple') },
    { title: '文件', fields: [{ key: 'filePaths', label: '文件路径 / URL / base64', kind: 'file-list', span: 'full', addLabel: '添加文件' }] },
  ],
  'hover-element': [
    { title: '查找元素', fields: selectorBaseFields },
  ],
  'save-assets': [
    { title: '资源来源', fields: [{ key: 'type', label: '内容类型', kind: 'select', options: [{ value: 'element', label: 'Element' }, { value: 'url', label: 'URL' }] }, ...selectorBaseFields.map(field => ({ ...field, visible: configFieldVisibleEquals('type', 'element') })), { key: 'url', label: 'URL', kind: 'text', placeholder: 'https://example.com/picture.png', required: true, visible: configFieldVisibleEquals('type', 'url') }] },
    { title: '下载', fields: [{ key: 'filename', label: '文件名', kind: 'text', placeholder: 'image.jpeg' }, { key: 'onConflict', label: '冲突处理', kind: 'select', options: onConflictOptions }, { key: 'saveDownloadIds', label: '保存 Download IDs', kind: 'boolean' }, ...saveTargetFields.map(field => ({ ...field, visible: field.visible ? configFieldsAll(configFieldVisibleBool('saveDownloadIds'), field.visible) : configFieldVisibleBool('saveDownloadIds') }))] },
  ],
  'press-key': [
    { title: '按键', fields: [{ key: 'selector', label: '目标元素（可选）', kind: 'text', placeholder: 'CSS Selector or XPath' }, { key: 'action', label: '动作', kind: 'select', options: [{ value: 'press-key', label: 'Press key' }, { value: 'multiple-keys', label: 'Multiple keys' }] }, { key: 'keys', label: 'Key', kind: 'key-recorder', placeholder: 'Enter, Esc, Ctrl+K', visible: configFieldVisibleEquals('action', 'press-key') }, { key: 'keysToPress', label: 'Keys', kind: 'key-recorder', rows: 4, span: 'full', visible: configFieldVisibleEquals('action', 'multiple-keys') }, { key: 'pressTime', label: '按下时长毫秒', kind: 'number', min: 0 }] },
  ],
  'create-element': [
    { title: '插入位置', fields: [{ key: 'findBy', label: '查找方式', kind: 'select', options: selectorFindOptions }, { key: 'selector', label: '目标选择器', kind: 'text', placeholder: 'body', required: true }, { key: 'insertAt', label: '插入方式', kind: 'select', options: ['before', 'after', 'prev-sibling', 'next-sibling', 'replace'].map(value => ({ value, label: value })) }, { key: 'runBeforeLoad', label: 'Run before page loaded', kind: 'boolean' }, { key: 'waitForSelector', label: '等待目标元素', kind: 'boolean' }, { key: 'waitSelectorTimeout', label: '等待超时毫秒', kind: 'number', min: 0, visible: configFieldVisibleBool('waitForSelector') }] },
    { title: '内容', fields: [{ key: 'html', label: 'HTML', kind: 'code', language: 'html', rows: 7, span: 'full' }, { key: 'css', label: 'CSS', kind: 'code', language: 'css', rows: 7, span: 'full' }, { key: 'javascript', label: 'JavaScript', kind: 'code', language: 'javascript', rows: 7, span: 'full' }, { key: 'preloadScripts', label: 'Preload scripts', kind: 'object-list', span: 'full', addLabel: '添加预加载资源', objectFields: [{ key: 'type', label: 'Type', kind: 'select', options: [{ value: 'script', label: 'Script' }, { value: 'style', label: 'Style' }] }, { key: 'src', label: 'URL', placeholder: 'https://example.com/script.js' }] }] },
  ],
  'repeat-task': [
    { title: '重复任务', fields: [{ key: 'repeatFor', label: 'Repeat for', kind: 'number', min: 1, required: true }] },
  ],
  conditions: [
    { title: '条件路径', fields: [{ key: 'conditions', label: '条件构建器', kind: 'condition-builder', conditionScope: 'paths', rows: 8, span: 'full' }, { key: 'retryConditions', label: '重试条件', kind: 'boolean' }, { key: 'retryCount', label: '重试次数', kind: 'number', min: 1, visible: configFieldVisibleBool('retryConditions') }, { key: 'retryTimeout', label: '重试间隔毫秒', kind: 'number', min: 200, visible: configFieldVisibleBool('retryConditions') }] },
  ],
  'element-exists': [
    { title: '元素存在', fields: [{ key: 'findBy', label: '查找方式', kind: 'select', options: selectorFindOptions }, { key: 'selector', label: '选择器', kind: 'text', placeholder: '.element 或 //element', required: true }, { key: 'tryCount', label: 'Try for', kind: 'number', min: 1 }, { key: 'timeout', label: 'Timeout', kind: 'number', min: 200 }, { key: 'markEl', label: '标记元素', kind: 'boolean' }, { key: 'throwError', label: '不存在时抛出错误', kind: 'boolean' }] },
  ],
  'while-loop': [
    { title: 'While 条件', fields: [{ key: 'conditions', label: '条件构建器', kind: 'condition-builder', conditionScope: 'groups', rows: 8, span: 'full' }] },
  ],
  'loop-data': [
    { title: '循环数据', fields: [{ key: 'loopId', label: 'Loop ID', kind: 'text', required: true }, { key: 'loopThrough', label: 'Loop through', kind: 'select', options: [{ value: 'data-columns', label: 'Data columns' }, { value: 'numbers', label: 'Numbers' }, { value: 'google-sheets', label: 'Google Sheets' }, { value: 'variable', label: 'Variable' }, { value: 'custom-data', label: 'Custom data' }, { value: 'elements', label: 'Elements' }] }, { key: 'referenceKey', label: 'Google Sheets refKey', kind: 'text', visible: configFieldVisibleEquals('loopThrough', 'google-sheets') }, { key: 'variableName', label: '变量名', kind: 'variable-ref', visible: configFieldVisibleEquals('loopThrough', 'variable') }, { key: 'elementSelector', label: '元素选择器', kind: 'text', visible: configFieldVisibleEquals('loopThrough', 'elements') }, { key: 'loopData', label: 'Custom data JSON', kind: 'json', rows: 8, span: 'full', visible: configFieldVisibleEquals('loopThrough', 'custom-data') }, { key: 'fromNumber', label: 'From', kind: 'number', visible: configFieldVisibleEquals('loopThrough', 'numbers') }, { key: 'toNumber', label: 'To', kind: 'number', visible: configFieldVisibleEquals('loopThrough', 'numbers') }, { key: 'maxLoop', label: 'Max loop', kind: 'number', min: 0, visible: configFieldVisibleNotEquals('loopThrough', 'numbers') }, { key: 'startIndex', label: 'Start index', kind: 'number', min: 0, visible: configFieldsAll(configFieldVisibleNotEquals('loopThrough', 'numbers'), configFieldVisibleNotBool('resumeLastWorkflow')) }, { key: 'resumeLastWorkflow', label: '从上次 workflow 继续', kind: 'boolean', visible: configFieldVisibleNotEquals('loopThrough', 'numbers') }, { key: 'reverseLoop', label: '反向循环', kind: 'boolean', visible: configFieldVisibleNotEquals('loopThrough', 'numbers') }, { key: 'waitForSelector', label: '等待元素', kind: 'boolean', visible: configFieldVisibleEquals('loopThrough', 'elements') }, { key: 'waitSelectorTimeout', label: '等待超时毫秒', kind: 'number', visible: configFieldsAll(configFieldVisibleEquals('loopThrough', 'elements'), configFieldVisibleBool('waitForSelector')) }] },
  ],
  'loop-elements': [
    { title: '循环元素', fields: [{ key: 'loopId', label: 'Loop ID', kind: 'text', required: true }, { key: 'findBy', label: '查找方式', kind: 'select', options: selectorFindOptions }, { key: 'selector', label: '元素选择器', kind: 'text', required: true }, { key: 'maxLoop', label: 'Max loop', kind: 'number', min: 0 }, { key: 'reverseLoop', label: '反向循环', kind: 'boolean' }, { key: 'loadMoreAction', label: 'Load more action', kind: 'select', options: [{ value: 'none', label: 'None' }, { value: 'scroll', label: 'Scroll' }, { value: 'click', label: 'Click' }] }, { key: 'scrollToBottom', label: '滚动到底部', kind: 'boolean' }, { key: 'actionElSelector', label: '动作元素选择器', kind: 'text', visible: configFieldVisibleEquals('loadMoreAction', 'click') }, { key: 'actionElMaxWaitTime', label: '动作元素等待秒', kind: 'number', min: 0 }, { key: 'actionPageMaxWaitTime', label: '页面等待秒', kind: 'number', min: 0 }, { key: 'waitForSelector', label: '等待元素', kind: 'boolean' }, { key: 'waitSelectorTimeout', label: '等待超时毫秒', kind: 'number', visible: configFieldVisibleBool('waitForSelector') }] },
  ],
  'loop-breakpoint': [
    { title: '循环断点', fields: [{ key: 'loopId', label: 'Loop ID', kind: 'text' }, { key: 'clearLoop', label: '清除循环状态', kind: 'boolean' }] },
  ],
  'insert-data': [
    { title: '插入数据', description: '写入目标为“数据列”时会追加到运行表格 __table；写入目标为“变量”时会写入运行变量。', fields: [{ key: 'dataList', label: 'Data list', kind: 'insert-data-list', span: 'full', addLabel: '添加数据' }] },
    { title: '详情结果合并', description: '把当前点击对象、上次详情字段、上次 SKU 和本节点字段追加到 __detailResults，供商品详情结果导出使用。', fields: [{ key: 'appendDetailResult', label: '追加到商品详情结果', kind: 'boolean' }, { key: 'detailMerge', label: '合并规则', kind: 'detail-merge', span: 'full' }] },
  ],
  'delete-data': [
    { title: '删除数据', fields: [{ key: 'deleteList', label: 'Delete list', kind: 'object-list', span: 'full', addLabel: '添加删除项', objectFields: [{ key: 'name', label: 'Column / Variable', kind: 'table-column' }, { key: 'type', label: 'Type', kind: 'select', options: [{ value: 'column', label: '数据列' }, { value: 'variable', label: '变量' }] }] }] },
  ],
  'log-data': [
    { title: '获取日志数据', fields: [{ key: 'workflowId', label: 'Workflow ID', kind: 'text' }, ...saveTargetFields] },
  ],
  'slice-variable': [
    { title: '切片变量', fields: [{ key: 'variableName', label: '变量名', kind: 'variable-ref', required: true }, { key: 'startIdxEnabled', label: '启用开始索引', kind: 'boolean' }, { key: 'startIndex', label: 'Start index', kind: 'number', visible: configFieldVisibleBool('startIdxEnabled') }, { key: 'endIdxEnabled', label: '启用结束索引', kind: 'boolean' }, { key: 'endIndex', label: 'End index', kind: 'number', visible: configFieldVisibleBool('endIdxEnabled') }] },
  ],
  'increase-variable': [
    { title: '增加变量', fields: [{ key: 'variableName', label: '变量名', kind: 'variable-ref', required: true }, { key: 'increaseBy', label: '增加值', kind: 'number', required: true }] },
  ],
  'regex-variable': [
    { title: 'RegEx 变量', fields: [{ key: 'variableName', label: '变量名', kind: 'variable-ref', required: true }, { key: 'method', label: 'Method', kind: 'select', options: [{ value: 'match', label: 'Match' }, { value: 'replace', label: 'Replace' }] }, { key: 'expression', label: 'Expression', kind: 'expression', required: true }, { key: 'flag', label: 'Flags', kind: 'string-list', addLabel: '添加 flag' }, { key: 'replaceVal', label: 'Replace value', kind: 'text', visible: configFieldVisibleEquals('method', 'replace') }] },
  ],
  'data-mapping': [
    { title: '数据映射', description: '把来源字段或嵌套路径映射成新的输出字段。路径支持 details.shopName、target.itemId、skus.0.price 等点路径。', fields: [{ key: 'dataSource', label: '数据源', kind: 'select', options: dataMappingSourceOptions }, { key: 'varSourceName', label: '变量源', kind: 'variable-ref', visible: configFieldVisibleEquals('dataSource', 'variable') }, { key: 'sources', label: '字段映射', kind: 'data-mapping-list', span: 'full', addLabel: '添加映射' }, ...saveTargetFields] },
  ],
  'sort-data': [
    { title: '排序数据', fields: [{ key: 'dataSource', label: 'Data source', kind: 'select', options: [{ value: 'table', label: 'Table' }, { value: 'variable', label: 'Variable' }] }, { key: 'varSourceName', label: '变量源', kind: 'variable-ref', visible: configFieldVisibleEquals('dataSource', 'variable') }, { key: 'sortByProperty', label: '按属性排序', kind: 'boolean' }, { key: 'itemProperties', label: '属性列表', kind: 'string-list', span: 'full', addLabel: '添加属性', visible: configFieldVisibleBool('sortByProperty') }, ...saveTargetFields] },
  ],
}

const defaultTriggerConfig: WorkflowNodeConfig = {
  type: 'manual',
  interval: 60,
  delay: 5,
  date: '',
  time: '00:00',
  url: '',
  shortcut: '',
  activeInInput: false,
  isUrlRegex: false,
  days: [],
  contextMenuName: '',
  contextTypes: [],
  parameters: [],
  preferParamsInTab: false,
  observeElement: {
    selector: '',
    baseSelector: '',
    matchPattern: '',
    targetOptions: {
      subtree: false,
      childList: true,
      attributes: false,
      attributeFilter: [],
      characterData: false,
    },
    baseElOptions: {
      subtree: false,
      childList: true,
      attributes: false,
      attributeFilter: [],
      characterData: false,
    },
  },
}

const automaBlockDefaults: Record<string, WorkflowNodeConfig> = {
  trigger: defaultTriggerConfig,
  'execute-workflow': { disableBlock: false, executeId: '', workflowId: '', globalData: '', description: '', insertAllVars: false, insertAllGlobalData: false },
  delay: { disableBlock: false, time: 500 },
  'export-data': { disableBlock: false, name: '', exportDir: '', refKey: '', type: 'json', description: '', variableName: '', csvDelimiter: ',', addBOMHeader: true, onConflict: 'uniquify', dataToExport: 'data-columns', fieldMappings: {}, fieldOrder: [], textTemplate: '', rowSeparator: '\\n', previewRows: 5, previewOnly: false },
  webhook: { disableBlock: false, description: '', url: '', body: '{}', headers: [], method: 'POST', timeout: 10000, dataPath: '', contentType: 'json', variableName: '', assignVariable: false, saveData: false, dataColumn: '', responseType: 'json' },
  'blocks-group': { disableBlock: false, name: '', packageId: '', blocks: [] },
  'block-package': { disableBlock: false, name: '', packageId: '', blocks: [] },
  clipboard: { disableBlock: false, description: '', type: 'get', assignVariable: false, variableName: '', saveData: true, dataColumn: '', dataToCopy: '', copySource: 'text', sourceVariableName: '', sourceDataColumn: '', copySelectedText: false },
  'wait-connections': { disableBlock: false, description: '', timeout: 10000, specificFlow: false, flowBlockId: '' },
  notification: { disableBlock: false, description: '', message: '', iconUrl: '', imageUrl: '', title: 'Hello world!' },
  note: { disableBlock: false, note: '', drawing: false, width: 280, height: 168, color: 'white', fontSize: 'regular' },
  'workflow-state': { disableBlock: false, description: '', type: 'stop-current', exceptCurrent: false, workflowsToStop: [], throwError: false, errorMessage: '' },
  'parameter-prompt': { disableBlock: false, description: '', timeout: 60000, parameters: [] },
  'active-tab': { disableBlock: false },
  'new-tab': { disableBlock: false, description: '', url: '', userAgent: '', active: true, tabZoom: 1, inGroup: false, waitTabLoaded: false, waitTabLoadedTimeout: 30000, updatePrevTab: false, customUserAgent: false },
  'switch-tab': { disableBlock: false, description: '', url: '', tabIndex: 0, tabTitle: '', targetId: '', matchPattern: '', activeTab: true, createIfNoMatch: false, waitTabLoaded: false, waitTabLoadedTimeout: 30000, findTabBy: 'match-patterns' },
  'new-window': { disableBlock: false, description: '', top: 0, left: 0, width: 0, url: '', height: 0, type: 'normal', incognito: false, windowState: 'normal', waitTabLoaded: false, waitTabLoadedTimeout: 30000 },
  'go-back': { disableBlock: false },
  'forward-page': { disableBlock: false },
  'close-tab': { disableBlock: false, url: '', description: '', activeTab: true, closeType: 'tab', closeTarget: 'active-tab', activateAfterClose: 'auto', allWindows: false },
  'take-screenshot': { description: '', disableBlock: false, fileName: '', ext: 'png', quality: 100, dataColumn: '', variableName: '', selector: '', fullPage: false, saveToColumn: false, saveToComputer: true, assignVariable: false, captureActiveTab: true },
  'browser-event': { disableBlock: false, description: '', timeout: 10000, eventName: 'tab:loaded', setAsActiveTab: true, activeTabLoaded: true, tabLoadedUrl: '', tabUrl: '', fileQuery: '' },
  'handle-dialog': { disableBlock: false, description: '', accept: true, promptText: '' },
  'handle-download': { disableBlock: false, description: '', filename: '', timeout: 20000, onConflict: 'uniquify', waitForDownload: true, dataColumn: '', saveData: true, assignVariable: false, variableName: '', downloadId: '' },
  'reload-tab': { disableBlock: false },
  'tab-url': { disableBlock: false, description: '', type: 'active-tab', dataColumn: '', saveData: true, assignVariable: false, variableName: '', qTitle: '', qMatchPatterns: '' },
  cookie: { disableBlock: false, description: '', type: 'get', jsonCode: '{\n\n}', useJson: false, getAll: false, domain: '', expirationDate: '', path: '', sameSite: '', name: '', url: '', value: '', httpOnly: false, secure: false, session: false, assignVariable: false, variableName: '', saveData: true, dataColumn: '' },
  'event-click': { disableBlock: false, description: '', clickMode: 'single', poolId: '', findBy: 'cssSelector', waitForSelector: true, waitSelectorTimeout: 5000, selector: '', itemFindBy: 'cssSelector', itemSelector: '', targetFindBy: 'cssSelector', targetSelector: 'a[href]', openMode: 'new-tab', waitNewTab: true, waitNewTabTimeout: 10000, retryMissingTargetByUrl: true, failureStrategy: 'stop', maxRetries: 0, markEl: false, multiple: false },
  'get-text': { disableBlock: false, description: '', captureMode: 'text', findBy: 'cssSelector', waitForSelector: false, waitSelectorTimeout: 5000, selector: '', markEl: false, multiple: false, regex: '', prefixText: '', suffixText: '', regexExp: [], dataColumn: '', saveData: true, includeTags: false, addExtraRow: false, assignVariable: false, useTextContent: false, variableName: '', saveTo: '', appendMode: 'variable', appendDetailResult: false, extraRowValue: '', extraRowDataColumn: '', listCapture: {}, listCaptures: [], detailFields: [], dynamicCapture: { actionGroups: [], captureFields: [], waitAfterActionMs: 500, waitForChangeSelector: '', waitForChangeFindBy: 'cssSelector', waitForChangeMode: 'text-change', waitForChangeAttribute: '', waitForChangeTimeoutMs: 3000, maxCombinations: 200, appendMode: 'variable-and-table' } },
  'element-scroll': { disableBlock: false, description: '', scrollTarget: 'page', scrollStrategy: 'single', findBy: 'cssSelector', waitForSelector: false, waitSelectorTimeout: 5000, selector: '', markEl: false, multiple: false, scrollY: 800, scrollX: 0, incX: false, incY: false, smooth: false, scrollIntoView: false, continuousScroll: false, scrollTimeout: 0, scrollWait: 500, maxIdleScrolls: 2, maxScrollSteps: 1000 },
  link: { disableBlock: false, description: '', findBy: 'cssSelector', waitForSelector: false, waitSelectorTimeout: 5000, selector: '', markEl: false, disableMultiple: true, openInNewTab: false },
  'attribute-value': { disableBlock: false, description: '', findBy: 'cssSelector', waitForSelector: false, waitSelectorTimeout: 5000, selector: '', markEl: false, multiple: false, attributeValue: '', attributeName: '', assignVariable: false, variableName: '', dataColumn: '', saveData: true, action: 'get', addExtraRow: false, extraRowValue: '', extraRowDataColumn: '' },
  forms: { disableBlock: false, description: '', findBy: 'cssSelector', waitForSelector: false, waitSelectorTimeout: 5000, selector: '', markEl: false, multiple: false, selected: true, clearValue: true, getValue: false, saveData: false, dataColumn: '', selectOptionBy: 'value', optionPosition: '1', assignVariable: false, variableName: '', type: 'text-field', value: '', delay: 0, events: [] },
  'javascript-code': { disableBlock: false, description: '', timeout: 20000, context: 'website', code: 'console.log("Hello world!");\nautomaNextBlock()', preloadScripts: [], everyNewTab: false, runBeforeLoad: false },
  'trigger-event': { disableBlock: false, description: '', findBy: 'cssSelector', waitForSelector: false, waitSelectorTimeout: 5000, selector: 'html', markEl: false, multiple: false, eventName: '', eventType: '', eventParams: { bubbles: true, cancelable: false } },
  'switch-to': { disableBlock: false, findBy: 'cssSelector', selector: '', windowType: 'main-window' },
  'upload-file': { disableBlock: false, findBy: 'cssSelector', waitForSelector: false, waitSelectorTimeout: 5000, selector: '', filePaths: [] },
  'hover-element': { disableBlock: false, description: '', findBy: 'cssSelector', waitForSelector: false, waitSelectorTimeout: 5000, selector: '', markEl: false, multiple: false },
  'save-assets': { disableBlock: false, description: '', findBy: 'cssSelector', waitForSelector: false, waitSelectorTimeout: 5000, selector: '', markEl: false, multiple: false, type: 'element', url: '', filename: '', saveDownloadIds: false, onConflict: 'uniquify', dataColumn: '', saveData: true, assignVariable: false, variableName: '', saveToGDrive: false },
  'press-key': { disableBlock: false, keys: '', selector: '', pressTime: '0', description: '', keysToPress: '', action: 'press-key' },
  'create-element': { disableBlock: false, description: '', javascript: '', html: '', css: '', preloadScripts: [], findBy: 'cssSelector', insertAt: 'after', runBeforeLoad: false, waitForSelector: false, waitSelectorTimeout: 5000, selector: 'body' },
  'repeat-task': { disableBlock: false, repeatFor: '1' },
  conditions: { description: '', disableBlock: false, conditions: [], retryConditions: false, retryCount: 10, retryTimeout: 1000 },
  'element-exists': { disableBlock: false, description: '', findBy: 'cssSelector', selector: '', tryCount: 1, timeout: 500, markEl: false, throwError: false },
  'while-loop': { disableBlock: false, description: '', conditions: null },
  'loop-data': { disableBlock: false, loopId: '', maxLoop: 0, toNumber: 10, fromNumber: 1, startIndex: 0, loopData: '[]', description: '', variableName: '', referenceKey: '', reverseLoop: false, elementSelector: '', waitForSelector: false, waitSelectorTimeout: 5000, resumeLastWorkflow: false, loopThrough: 'data-columns' },
  'loop-elements': { disableBlock: false, loopId: '', selector: '', maxLoop: '0', description: '', reverseLoop: false, actionElSelector: '', findBy: 'cssSelector', actionElMaxWaitTime: 5, actionPageMaxWaitTime: 10, loadMoreAction: 'none', scrollToBottom: true, waitForSelector: false, waitSelectorTimeout: 5000 },
  'loop-breakpoint': { disableBlock: false, loopId: '', clearLoop: false },
  'insert-data': { disableBlock: false, description: '', dataList: [], appendDetailResult: false, detailMerge: {} },
  'delete-data': { disableBlock: false, description: '', deleteList: [] },
  'log-data': { disableBlock: false, description: '', workflowId: '', dataColumn: '', saveData: true, assignVariable: false, variableName: '' },
  'slice-variable': { disableBlock: false, description: '', endIdxEnabled: false, startIdxEnabled: true, endIndex: 0, startIndex: 0, variableName: '' },
  'increase-variable': { disableBlock: false, description: '', increaseBy: 1, variableName: '' },
  'regex-variable': { disableBlock: false, method: 'match', replaceVal: '', description: '', expression: '', flag: [] },
  'data-mapping': { disableBlock: false, description: '', dataSource: 'table', sources: [], varSourceName: '', dataColumn: '', saveData: false, assignVariable: false, variableName: '' },
  'sort-data': { disableBlock: false, description: '', sortByProperty: false, itemProperties: [], dataSource: 'table', varSourceName: '', dataColumn: '', saveData: false, assignVariable: false, variableName: '' },
}

const blockTemplates: BlockTemplate[] = [
  defineBlock('trigger', '触发器', '通用', Play, '工作流入口节点', defaultTriggerConfig),
  defineBlock('execute-workflow', '执行工作流', '通用', Workflow, '调用另一个 workflow', { workflowId: '', executeId: '' }),
  defineBlock('delay', '延迟', '通用', Timer, '执行下一个模块前等待', { time: '500' }),
  defineBlock('export-data', '导出数据', '通用', Download, '导出工作流数据', { type: 'json', dataToExport: 'data-columns' }),
  defineBlock('webhook', 'HTTP 请求', '通用', Link2, '发起 HTTP 请求', { method: 'POST', url: '', body: '{}', timeout: '10000' }),
  defineBlock('blocks-group', '模块组', '通用', Blocks, '分组复用多个模块', { groupName: '' }),
  defineBlock('block-package', '节点包', '通用', Package, '引用包页面保存的节点包或模块组', { packageId: '' }),
  defineBlock('clipboard', '剪切板', '通用', ClipboardIcon, '读取或写入剪切板文本', { action: 'get', text: '' }),
  defineBlock('wait-connections', '等待连接', '通用', ArrowLeftRight, '等待所有连接到达后继续', { timeout: '10000', specificFlow: 'false' }),
  defineBlock('notification', '通知', '通用', Bell, '显示系统通知', { title: 'Hello world!', message: '' }),
  defineBlock('note', '注释', '通用', MessageSquare, '在画布上记录说明', { note: '', color: 'white' }),
  defineBlock('workflow-state', '工作流状态', '通用', SlidersHorizontal, '停止或控制工作流状态', { action: 'stop-current' }),
  defineBlock('parameter-prompt', '参数提醒', '通用', Sparkles, '运行前提示输入参数', { timeout: '60000' }),

  defineBlock('active-tab', '活动标签页', '浏览器', Square, '设置当前标签页为活动标签页'),
  defineBlock('new-tab', '新建标签页', '浏览器', Globe2, '创建并打开新标签页', { url: '', active: 'true', waitTabLoaded: 'false', waitTabLoadedTimeout: '30000' }),
  defineBlock('switch-tab', '切换标签页', '浏览器', ArrowLeftRight, '按匹配规则切换标签页', { matchPattern: '', createIfNoMatch: 'false', waitTabLoaded: 'false', waitTabLoadedTimeout: '30000' }),
  defineBlock('new-window', '新建窗口', '浏览器', Square, '创建新浏览器窗口', { url: '', windowState: 'normal', incognito: 'false', waitTabLoaded: 'false', waitTabLoadedTimeout: '30000' }),
  defineBlock('go-back', '返回', '浏览器', ArrowLeft, '返回上一页'),
  defineBlock('forward-page', '前进', '浏览器', History, '前进到下一页'),
  defineBlock('close-tab', '关闭标签页/窗口', '浏览器', X, '关闭活动标签页或窗口', { closeType: 'tab', activeTab: 'true' }),
  defineBlock('take-screenshot', '截屏', '浏览器', Square, '截取当前页面或元素', { type: 'page', fullPage: 'false', fileName: '' }),
  defineBlock('browser-event', '浏览器事件', '浏览器', Bell, '等待标签页加载等浏览器事件', { eventName: 'tab:loaded', timeout: '10000' }),
  defineBlock('handle-dialog', '处理对话框', '浏览器', MessageSquare, '接受或取消页面对话框', { accept: 'true', promptText: '' }),
  defineBlock('handle-download', '处理下载', '浏览器', FileUp, '等待并处理下载文件', { timeout: '20000', filename: '' }),
  defineBlock('reload-tab', '重新加载标签页', '浏览器', RotateCw, '刷新当前活动标签页'),
  defineBlock('tab-url', '获取标签页 URL', '浏览器', Link2, '读取标签页 URL', { type: 'active-tab', variableName: '' }),
  defineBlock('cookie', 'Cookies', '浏览器', Cookie, '获取、设置或移除 cookies', { action: 'get', name: '', value: '', url: '' }),

  defineBlock('event-click', '点击元素', 'Web 点击互动', MousePointer2, '按 selector 点击页面元素，或采集并循环点击列表对象', { clickMode: 'single', selector: '', findBy: 'cssSelector', waitSelectorTimeout: '5000' }),
  defineBlock('get-text', '获取内容', 'Web 点击互动', FileText, '读取元素文本、HTML 或列表内容', { selector: '', variableName: '', includeTags: 'false' }),
  defineBlock('element-scroll', '滚动元素', 'Web 点击互动', ScrollText, '滚动指定元素或整个页面', { scrollTarget: 'page', scrollStrategy: 'single', selector: '', scrollY: '800', scrollX: '0', continuousScroll: 'false', scrollTimeout: '0', scrollWait: '500', maxIdleScrolls: '2', maxScrollSteps: '1000' }),
  defineBlock('link', '链接', 'Web 点击互动', Link2, '打开链接元素', { selector: '', openInNewTab: 'false' }),
  defineBlock('attribute-value', '属性值', 'Web 点击互动', Braces, '读取或设置元素属性', { selector: '', attributeName: '', action: 'get' }),
  defineBlock('forms', '表单', 'Web 点击互动', Keyboard, '输入、选择、勾选或读取表单', { selector: '', value: '', type: 'text-field' }),
  defineBlock('javascript-code', 'JavaScript 代码', 'Web 点击互动', Code2, '在网页或后台执行 JS', { context: 'website', code: 'console.log("Hello world!");' }),
  defineBlock('trigger-event', '触发器事件', 'Web 点击互动', Sparkles, '触发鼠标、键盘、输入等事件', { selector: 'html', eventName: '' }),
  defineBlock('switch-to', '切换框架', 'Web 点击互动', Blocks, '在主页面和 iframe 之间切换', { selector: '', target: 'iframe' }),
  defineBlock('upload-file', '上传文件', 'Web 点击互动', UploadCloud, '上传文件到 input[type=file]', { selector: '', filePath: '' }),
  defineBlock('hover-element', '悬停元素', 'Web 点击互动', MousePointer2, '鼠标悬停到元素', { selector: '' }),
  defineBlock('save-assets', '保存资源', 'Web 点击互动', Download, '保存元素或 URL 资源', { selector: '', url: '', filename: '' }),
  defineBlock('press-key', '按键', 'Web 点击互动', Keyboard, '发送按键或组合键', { selector: '', keys: '' }),
  defineBlock('create-element', '创建元素', 'Web 点击互动', Code2, '创建并插入页面元素', { selector: 'body', html: '', css: '' }),

  defineBlock('repeat-task', '重复任务', '控制流', Repeat2, '真分支进入循环体，次数结束走假分支', { repeatFor: '1' }),
  defineBlock('conditions', '条件', '控制流', GitBranch, '条件成立走真分支，不成立走假分支', { expression: '' }),
  defineBlock('element-exists', '元素存在', '控制流', Eye, '元素存在走真分支，不存在走假分支', { selector: '', timeout: '500' }),
  defineBlock('while-loop', 'While 循环', '控制流', RotateCw, '条件成立进入循环体，不成立走结束分支', { expression: '' }),
  defineBlock('loop-data', '循环数据', '控制流', Table2, '有当前数据走真分支，遍历完成走假分支', { loopData: '', maxLoop: '0' }),
  defineBlock('loop-elements', '循环元素', '控制流', Repeat2, '有当前元素走真分支，遍历完成走假分支', { selector: '', action: 'none' }),
  defineBlock('loop-breakpoint', '循环断点', '控制流', Power, '仍有下一轮走真分支，循环结束或清除走假分支'),

  defineBlock('insert-data', '插入数据', '数据', Database, '写入表格或变量', { dataSource: 'table', value: '' }),
  defineBlock('delete-data', '删除数据', '数据', Trash2, '删除表格或变量数据', { deleteList: '' }),
  defineBlock('log-data', '获取日志数据', '数据', FileText, '读取工作流最新日志', { variableName: '' }),
  defineBlock('slice-variable', '切片变量', '数据', Variable, '提取变量值的一段', { variableName: '', startIndex: '0', endIndex: '' }),
  defineBlock('increase-variable', '增加变量', '数据', Variable, '按数值增加变量', { variableName: '', increaseBy: '1' }),
  defineBlock('regex-variable', 'RegEx 变量', '数据', Braces, '对变量应用正则匹配', { variableName: '', expression: '', method: 'match' }),
  defineBlock('data-mapping', '数据映射', '数据', GitBranch, '映射变量或表格数据', { dataSource: 'table', variableName: '' }),
  defineBlock('sort-data', '排序数据', '数据', Table2, '对数据项排序', { dataSource: 'table', sortByProperty: 'false' }),
]

const legacyBlockTypeAliases: Record<string, RpaBlockType> = {
  'trigger.start': 'trigger',
  'browser.openUrl': 'new-tab',
  'event.click': 'event-click',
  'form.input': 'forms',
  'wait.time': 'delay',
  'data.extractText': 'get-text',
  'logic.condition': 'conditions',
  'http.request': 'webhook',
  'screenshot.capture': 'take-screenshot',
}

const automaBlockTypeAliases: Record<string, RpaBlockType> = {
  trigger: 'trigger',
  'execute-workflow': 'execute-workflow',
  'execute-workflow-block': 'execute-workflow',
  'active-tab': 'active-tab',
  'new-tab': 'new-tab',
  'switch-tab': 'switch-tab',
  'new-window': 'new-window',
  'go-back': 'go-back',
  'go-forward': 'forward-page',
  'forward-page': 'forward-page',
  'close-tab': 'close-tab',
  'close-tab-window': 'close-tab',
  'take-screenshot': 'take-screenshot',
  screenshot: 'take-screenshot',
  'browser-event': 'browser-event',
  'handle-dialog': 'handle-dialog',
  'handle-download': 'handle-download',
  'reload-tab': 'reload-tab',
  'tab-url': 'tab-url',
  'get-tab-url': 'tab-url',
  cookie: 'cookie',
  cookies: 'cookie',
  'click-element': 'event-click',
  'event-click': 'event-click',
  'get-text': 'get-text',
  'scroll-element': 'element-scroll',
  'element-scroll': 'element-scroll',
  link: 'link',
  'attribute-value': 'attribute-value',
  forms: 'forms',
  form: 'forms',
  'javascript-code': 'javascript-code',
  javascript: 'javascript-code',
  'trigger-event': 'trigger-event',
  'switch-to': 'switch-to',
  'switch-frame': 'switch-to',
  'upload-file': 'upload-file',
  'hover-element': 'hover-element',
  'save-assets': 'save-assets',
  'save-resource': 'save-assets',
  'press-key': 'press-key',
  'create-element': 'create-element',
  'repeat-task': 'repeat-task',
  conditions: 'conditions',
  condition: 'conditions',
  'element-exists': 'element-exists',
  'while-loop': 'while-loop',
  'loop-data': 'loop-data',
  'loop-elements': 'loop-elements',
  'loop-breakpoint': 'loop-breakpoint',
  'insert-data': 'insert-data',
  'delete-data': 'delete-data',
  'log-data': 'log-data',
  'slice-variable': 'slice-variable',
  'increase-variable': 'increase-variable',
  'regex-variable': 'regex-variable',
  'reg-ex-variable': 'regex-variable',
  'data-mapping': 'data-mapping',
  'sort-data': 'sort-data',
  webhook: 'webhook',
  'http-request': 'webhook',
  'blocks-group': 'blocks-group',
  'block-group': 'blocks-group',
  'block-package': 'block-package',
  package: 'block-package',
  clipboard: 'clipboard',
  'wait-connections': 'wait-connections',
  notification: 'notification',
  note: 'note',
  'workflow-state': 'workflow-state',
  'parameter-prompt': 'parameter-prompt',
}

const automaComponentBlockAliases: Record<string, RpaBlockType> = {
  BlockDelay: 'delay',
  BlockRepeatTask: 'repeat-task',
  BlockConditions: 'conditions',
  BlockElementExists: 'element-exists',
  BlockLoopBreakpoint: 'loop-breakpoint',
  BlockGroup: 'blocks-group',
  BlockPackage: 'block-package',
  BlockNote: 'note',
}

function defineBlock(
  type: RpaBlockType,
  label: string,
  group: BlockGroupKey,
  icon: LucideIcon,
  description: string,
  defaultConfig: WorkflowNodeConfig = {},
): BlockTemplate {
  return {
    type,
    label,
    group,
    icon,
    description,
    defaultConfig: {
      ...cloneConfig(automaBlockDefaults[type] || { disableBlock: false, description: '' }),
      ...defaultConfig,
    },
    automaCategory: automaCategoryForGroup(group),
    automaId: type,
    docsUrl: automaDocsUrl(type),
    editComponent: automaEditComponentName(type),
    runnerHandler: automaRunnerHandlerName(type),
    registryStatus: automaBlockDefaults[type] ? 'aligned' : 'compat',
  }
}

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
        id: makeNodeID('trigger'),
        type: 'trigger',
        label: '触发器',
        x: 120,
        y: 160,
        config: { ...blockTemplateFor('trigger').defaultConfig },
      },
    ],
    edges: [],
  }
}

function createTemplateNode(id: string, type: RpaBlockType, label: string, x: number, y: number, config: WorkflowNodeConfig = {}): WorkflowNode {
  return {
    id,
    type,
    label,
    x,
    y,
    config: {
      ...cloneConfig(blockTemplateFor(type).defaultConfig),
      ...config,
    },
  }
}

function createTemplateEdge(source: string, target: string, edgeType: WorkflowEdgeType = 'normal', label = ''): WorkflowEdge {
  return {
    id: `edge-${source}-${target}-${edgeType}`,
    source,
    target,
    edgeType,
    label,
    pathStrategy: 'bezier',
  }
}

function createDefaultEcommerceCaptureWizardConfig(): EcommerceCaptureWizardConfig {
  return {
    listMatchPattern: '*://s.taobao.com/*',
    scrollRepeat: 5,
    scrollY: 900,
    scrollWait: 900,
    poolId: 'taobaoItems',
    listItemSelector: '.rpa-list-item',
    detailLinkSelector: 'a[href*="item.taobao.com"], a[href*="detail.tmall.com"]',
    listTitleSelector: 'a[href*="item.taobao.com"], a[href*="detail.tmall.com"]',
    listPriceSelector: '[class*="price"], .price',
    listSalesSelector: '[class*="sales"], [class*="deal"]',
    detailShopSelector: '.shop-name, [class*="shop"]',
    detailTitleSelector: 'h1, [class*="title"]',
    detailPriceSelector: '[class*="price"], .price',
    detailCategorySelector: '[class*="category"], [class*="crumb"]',
    skuColorOptionSelector: '[class*="sku"] [title], [class*="prop"] [title]',
    skuSizeOptionSelector: '[class*="sku"] [title], [class*="prop"] [title]',
    skuValueAttribute: 'title',
    skuDisabledSelector: '.disabled, [aria-disabled="true"]',
    skuPriceSelector: '[class*="price"], .price',
    skuStockSelector: '[class*="stock"], [class*="quantity"]',
    exportName: 'taobao-detail-results',
    exportType: 'json',
  }
}

function normalizeEcommerceCaptureWizardConfig(input: Partial<EcommerceCaptureWizardConfig> = {}): EcommerceCaptureWizardConfig {
  const defaults = createDefaultEcommerceCaptureWizardConfig()
  const exportType = input.exportType === 'csv' || input.exportType === 'plain-text' ? input.exportType : 'json'
  return {
    ...defaults,
    ...input,
    listMatchPattern: configToText(input.listMatchPattern || defaults.listMatchPattern).trim() || defaults.listMatchPattern,
    scrollRepeat: clamp(Math.round(Number(input.scrollRepeat ?? defaults.scrollRepeat) || defaults.scrollRepeat), 1, 100),
    scrollY: Math.round(Number(input.scrollY ?? defaults.scrollY) || defaults.scrollY),
    scrollWait: clamp(Math.round(Number(input.scrollWait ?? defaults.scrollWait) || defaults.scrollWait), 0, 120000),
    poolId: normalizeSelectorListId(configToText(input.poolId || defaults.poolId)) || defaults.poolId,
    listItemSelector: configToText(input.listItemSelector || defaults.listItemSelector).trim() || defaults.listItemSelector,
    detailLinkSelector: configToText(input.detailLinkSelector || defaults.detailLinkSelector).trim() || defaults.detailLinkSelector,
    listTitleSelector: configToText(input.listTitleSelector || input.detailLinkSelector || defaults.listTitleSelector).trim() || defaults.listTitleSelector,
    listPriceSelector: configToText(input.listPriceSelector || defaults.listPriceSelector).trim() || defaults.listPriceSelector,
    listSalesSelector: configToText(input.listSalesSelector || defaults.listSalesSelector).trim() || defaults.listSalesSelector,
    detailShopSelector: configToText(input.detailShopSelector || defaults.detailShopSelector).trim() || defaults.detailShopSelector,
    detailTitleSelector: configToText(input.detailTitleSelector || defaults.detailTitleSelector).trim() || defaults.detailTitleSelector,
    detailPriceSelector: configToText(input.detailPriceSelector || defaults.detailPriceSelector).trim() || defaults.detailPriceSelector,
    detailCategorySelector: configToText(input.detailCategorySelector || defaults.detailCategorySelector).trim() || defaults.detailCategorySelector,
    skuColorOptionSelector: configToText(input.skuColorOptionSelector || defaults.skuColorOptionSelector).trim() || defaults.skuColorOptionSelector,
    skuSizeOptionSelector: configToText(input.skuSizeOptionSelector || defaults.skuSizeOptionSelector).trim() || defaults.skuSizeOptionSelector,
    skuValueAttribute: configToText(input.skuValueAttribute || defaults.skuValueAttribute).trim(),
    skuDisabledSelector: configToText(input.skuDisabledSelector || defaults.skuDisabledSelector).trim(),
    skuPriceSelector: configToText(input.skuPriceSelector || defaults.skuPriceSelector).trim() || defaults.skuPriceSelector,
    skuStockSelector: configToText(input.skuStockSelector || defaults.skuStockSelector).trim() || defaults.skuStockSelector,
    exportName: configToText(input.exportName || defaults.exportName).trim() || defaults.exportName,
    exportType,
  }
}

function createEcommerceCaptureTemplateDefinition(input: Partial<EcommerceCaptureWizardConfig> = {}): WorkflowDefinition {
  const wizard = normalizeEcommerceCaptureWizardConfig(input)
  const ids = {
    trigger: makeNodeID('trigger'),
    listTab: makeNodeID('switch-tab'),
    scrollLoop: makeNodeID('repeat-task'),
    scroll: makeNodeID('element-scroll'),
    listContent: makeNodeID('get-text'),
    collectTargets: makeNodeID('event-click'),
    targetLoop: makeNodeID('event-click'),
    detailTab: makeNodeID('switch-tab'),
    detailFields: makeNodeID('get-text'),
    skuCapture: makeNodeID('get-text'),
    mergeDetail: makeNodeID('insert-data'),
    closeDetail: makeNodeID('close-tab'),
    exportData: makeNodeID('export-data'),
  }
  const dataColumns = ['商品名', '列表价格', '销量', '详情链接', '店铺名', '详情商品名', '基础价格', '分类', '颜色分类', '尺寸', '价格', '库存']
  const node = (id: string, type: RpaBlockType, label: string, x: number, y: number, config: WorkflowNodeConfig = {}): WorkflowNode => ({
    id,
    type,
    label,
    x,
    y,
    config: {
      ...cloneConfig(blockTemplateFor(type).defaultConfig),
      ...config,
    },
  })
  const edge = (source: string, target: string, edgeType: WorkflowEdgeType = 'normal', label = ''): WorkflowEdge => ({
    id: `edge-${source}-${target}-${edgeType}`,
    source,
    target,
    edgeType,
    label,
    pathStrategy: 'bezier',
  })
  const listItemSelector = wizard.listItemSelector
  const detailLinkSelector = wizard.detailLinkSelector

  return {
    schemaVersion: 1,
    nodes: [
      node(ids.trigger, 'trigger', '触发器', 80, 220, {
        type: 'manual',
        description: '电商列表到详情采集模板入口。请先打开列表页实例，再按节点顺序回填选择器。',
      }),
      node(ids.listTab, 'switch-tab', '切换到列表页', 330, 220, {
        findTabBy: 'match-patterns',
        matchPattern: wizard.listMatchPattern,
        activeTab: true,
        createIfNoMatch: false,
        waitTabLoaded: true,
        waitTabLoadedTimeout: 30000,
        description: '把匹配规则改成你的列表页 URL；也可以改为“指定 targetId”。',
      }),
      node(ids.scrollLoop, 'repeat-task', '滚动补充次数', 580, 220, {
        repeatFor: wizard.scrollRepeat,
        loopId: 'scrollItems',
        description: '真分支进入滚动补充；次数结束后走假分支开始循环详情对象池。',
      }),
      node(ids.scroll, 'element-scroll', '页面滚动补充', 830, 90, {
        scrollTarget: 'page',
        scrollStrategy: 'controlled',
        scrollY: wizard.scrollY,
        scrollX: 0,
        scrollWait: wizard.scrollWait,
        scrollTimeout: 0,
        maxIdleScrolls: 0,
        maxScrollSteps: 0,
        description: '受重复任务控制，每轮滚动一步；后续连接获取内容和采集点击对象池。',
      }),
      node(ids.listContent, 'get-text', '采集列表字段', 1080, 90, {
        captureMode: 'text',
        selector: listItemSelector,
        findBy: 'cssSelector',
        waitForSelector: true,
        waitSelectorTimeout: 15000,
        saveData: true,
        dataColumn: '$assignColumns',
        listCapture: {
          enabled: true,
          listId: 'items',
          variableName: 'items',
          outputMode: 'table',
          itemSelector: listItemSelector,
          itemFindBy: 'cssSelector',
          fields: [
            { name: '商品名', dataColumn: '商品名', selector: wizard.listTitleSelector, relativeSelector: wizard.listTitleSelector, findBy: 'cssSelector', source: 'text' },
            { name: '列表价格', dataColumn: '列表价格', selector: wizard.listPriceSelector, relativeSelector: wizard.listPriceSelector, findBy: 'cssSelector', source: 'text' },
            { name: '销量', dataColumn: '销量', selector: wizard.listSalesSelector, relativeSelector: wizard.listSalesSelector, findBy: 'cssSelector', source: 'text' },
            { name: '详情链接', dataColumn: '详情链接', selector: detailLinkSelector, relativeSelector: detailLinkSelector, findBy: 'cssSelector', source: 'attribute', attributeName: 'href', elementValue: 'href', elementValues: ['href'], elementMultiple: false },
          ],
        },
        listCaptures: [],
        description: '用元素选择器列表拾取回填列表项和字段；滚动节点会在每轮滚动后追加采集。',
      }),
      node(ids.collectTargets, 'event-click', '补充详情对象池', 1330, 90, {
        clickMode: 'collect-targets',
        poolId: wizard.poolId,
        itemFindBy: 'cssSelector',
        itemSelector: listItemSelector,
        targetFindBy: 'cssSelector',
        targetSelector: detailLinkSelector,
        waitForSelector: true,
        waitSelectorTimeout: 15000,
        maxTargets: 0,
        resetPoolOnStart: false,
        description: '采集详情点击目标并追加去重；放在滚动循环内时不要清空对象池。',
      }),
      node(ids.targetLoop, 'event-click', '循环点击详情对象', 830, 360, {
        clickMode: 'loop-targets',
        poolId: wizard.poolId,
        openMode: 'new-tab',
        waitNewTab: true,
        waitNewTabTimeout: 15000,
        retryMissingTargetByUrl: true,
        failureStrategy: 'skip',
        maxRetries: 1,
        description: '对象池还有下一个时走真分支；全部处理完后走假分支导出。',
      }),
      node(ids.detailTab, 'switch-tab', '切换到详情页', 1080, 360, {
        findTabBy: 'last-detail-target',
        activeTab: true,
        waitTabLoaded: true,
        waitTabLoadedTimeout: 30000,
        description: '优先切换到 loop-targets 打开的上次详情标签页。',
      }),
      node(ids.detailFields, 'get-text', '采集详情字段', 1330, 360, {
        captureMode: 'detail-fields',
        saveTo: 'lastDetail',
        appendDetailResult: false,
        detailFields: [
          { name: '店铺名', dataColumn: '店铺名', selector: wizard.detailShopSelector, findBy: 'cssSelector', source: 'text', required: false },
          { name: '详情商品名', dataColumn: '详情商品名', selector: wizard.detailTitleSelector, findBy: 'cssSelector', source: 'text', required: false },
          { name: '基础价格', dataColumn: '基础价格', selector: wizard.detailPriceSelector, findBy: 'cssSelector', source: 'text', required: false },
          { name: '分类', dataColumn: '分类', selector: wizard.detailCategorySelector, findBy: 'cssSelector', source: 'text', required: false },
        ],
        description: '回填详情页店铺名、商品名、基础价格、分类等 selector，结果写入 __lastDetail。',
      }),
      node(ids.skuCapture, 'get-text', '采集规格价格', 1580, 360, {
        captureMode: 'dynamic',
        saveTo: 'skus',
        appendMode: 'variable',
        dynamicCapture: {
          actionGroups: [
            { enabled: true, name: '颜色分类', key: '颜色分类', groupFindBy: 'cssSelector', groupSelector: '', optionFindBy: 'cssSelector', optionSelector: wizard.skuColorOptionSelector, valueAttribute: wizard.skuValueAttribute, disabledSelector: wizard.skuDisabledSelector, includeHidden: false, optional: true },
            { enabled: true, name: '尺寸', key: '尺寸', groupFindBy: 'cssSelector', groupSelector: '', optionFindBy: 'cssSelector', optionSelector: wizard.skuSizeOptionSelector, valueAttribute: wizard.skuValueAttribute, disabledSelector: wizard.skuDisabledSelector, includeHidden: false, optional: true },
          ],
          captureFields: [
            { enabled: true, name: '价格', dataColumn: '价格', selector: wizard.skuPriceSelector, findBy: 'cssSelector', source: 'text', required: true },
            { enabled: true, name: '库存', dataColumn: '库存', selector: wizard.skuStockSelector, findBy: 'cssSelector', source: 'text', required: false },
          ],
          waitAfterActionMs: 600,
          waitForChangeSelector: wizard.skuPriceSelector,
          waitForChangeFindBy: 'cssSelector',
          waitForChangeMode: 'text-change',
          waitForChangeAttribute: '',
          waitForChangeTimeoutMs: 3000,
          maxCombinations: 200,
          appendMode: 'variable',
        },
        description: '回填颜色、尺寸、价格、库存 selector；该节点会生成 __lastSkus 和当前详情结果。',
      }),
      node(ids.mergeDetail, 'insert-data', '合并详情结果', 1830, 360, {
        appendDetailResult: true,
        detailMerge: {
          enabled: true,
          mode: 'replace-last',
          rowRole: 'details',
          includeLastDetail: true,
          includeInsertedRow: false,
          includeLastSkus: true,
          skusVariable: '__lastSkus',
          details: [],
          topLevel: [],
        },
        dataList: [],
        description: '替换 get-text dynamic 自动追加的最后一条详情结果，统一合并点击对象、详情字段和 SKU。',
      }),
      node(ids.closeDetail, 'close-tab', '关闭详情回列表', 2080, 360, {
        closeType: 'tab',
        closeTarget: 'last-detail-target',
        activateAfterClose: 'source-target',
        activeTab: false,
        description: '关闭上次详情页，并激活来源列表页，然后回到对象池循环。',
      }),
      node(ids.exportData, 'export-data', '导出商品详情结果', 1080, 610, {
        dataToExport: 'detail-results',
        type: wizard.exportType,
        name: wizard.exportName,
        onConflict: 'uniquify',
        previewRows: 10,
        previewOnly: false,
        fieldMappings: [
          { source: '店铺名', target: '店铺名', enabled: true },
          { source: '详情商品名', target: '商品名', enabled: true },
          { source: '分类', target: '分类', enabled: true },
          { source: '颜色分类', target: '颜色分类', enabled: true },
          { source: '尺寸', target: '尺寸', enabled: true },
          { source: '价格', target: '价格', enabled: true },
          { source: '库存', target: '库存', enabled: true },
        ],
        fieldOrder: ['店铺名', '商品名', '分类', '颜色分类', '尺寸', '价格', '库存', 'detailUrl', 'itemId'],
        textTemplate: '店铺：{{店铺名}}\\n商品：{{商品名}}\\n分类：{{分类}}\\n规格：{{颜色分类}} / {{尺寸}}\\n价格：{{价格}}\\n库存：{{库存}}\\n链接：{{detailUrl}}',
        rowSeparator: '\\n---\\n',
        description: '导出 __detailResults。JSON 保留父子结构；CSV 会按 SKU 展开；纯文本可使用模板。',
      }),
    ],
    edges: [
      edge(ids.trigger, ids.listTab),
      edge(ids.listTab, ids.scrollLoop),
      edge(ids.scrollLoop, ids.scroll, 'condition-true', '真：继续滚动'),
      edge(ids.scroll, ids.listContent),
      edge(ids.listContent, ids.collectTargets),
      edge(ids.collectTargets, ids.scrollLoop),
      edge(ids.scrollLoop, ids.targetLoop, 'condition-false', '假：滚动结束'),
      edge(ids.targetLoop, ids.detailTab, 'condition-true', '真：处理详情'),
      edge(ids.detailTab, ids.detailFields),
      edge(ids.detailFields, ids.skuCapture),
      edge(ids.skuCapture, ids.mergeDetail),
      edge(ids.mergeDetail, ids.closeDetail),
      edge(ids.closeDetail, ids.targetLoop),
      edge(ids.targetLoop, ids.exportData, 'condition-false', '假：对象池完成'),
    ],
    variables: {
      __dataColumns: JSON.stringify(dataColumns),
    },
    settings: {
      template: 'ecommerce-list-detail',
      templateVersion: '1',
      templateName: '电商列表到详情采集',
    },
  }
}

function createGenericListCaptureTemplateDefinition(): WorkflowDefinition {
  const ids = {
    trigger: makeNodeID('trigger'),
    scroll: makeNodeID('element-scroll'),
    listContent: makeNodeID('get-text'),
    exportData: makeNodeID('export-data'),
  }
  const listItemSelector = '.rpa-list-item, .list-item, li, [class*="item"]'
  return {
    schemaVersion: 1,
    nodes: [
      createTemplateNode(ids.trigger, 'trigger', '触发器', 100, 180, {
        type: 'manual',
        description: '通用列表采集模板入口。先用元素选择器回填列表项、标题、链接等字段。',
      }),
      createTemplateNode(ids.scroll, 'element-scroll', '页面持续滚动', 360, 180, {
        scrollTarget: 'page',
        scrollStrategy: 'continuous',
        scrollY: 900,
        scrollWait: 800,
        maxIdleScrolls: 3,
        maxScrollSteps: 30,
        scrollTimeout: 0,
        description: '用于懒加载列表页；如果不需要滚动，可禁用或改成 single。',
      }),
      createTemplateNode(ids.listContent, 'get-text', '采集列表内容', 620, 180, {
        captureMode: 'text',
        selector: listItemSelector,
        findBy: 'cssSelector',
        waitForSelector: true,
        waitSelectorTimeout: 15000,
        saveData: true,
        dataColumn: '$assignColumns',
        listCapture: {
          enabled: true,
          listId: 'items',
          variableName: 'items',
          outputMode: 'table',
          itemSelector: listItemSelector,
          itemFindBy: 'cssSelector',
          fields: [
            { name: '标题', dataColumn: '标题', selector: 'a, h2, h3, [class*="title"]', relativeSelector: 'a, h2, h3, [class*="title"]', findBy: 'cssSelector', source: 'text' },
            { name: '链接', dataColumn: '链接', selector: 'a[href]', relativeSelector: 'a[href]', findBy: 'cssSelector', source: 'attribute', attributeName: 'href', elementValue: 'href', elementValues: ['href'], elementMultiple: false },
            { name: '摘要', dataColumn: '摘要', selector: 'p, [class*="desc"], [class*="summary"]', relativeSelector: 'p, [class*="desc"], [class*="summary"]', findBy: 'cssSelector', source: 'text' },
          ],
        },
        listCaptures: [],
        description: '滚动结束后批量采集列表字段；可以用元素选择器列表拾取覆盖默认 selector。',
      }),
      createTemplateNode(ids.exportData, 'export-data', '导出列表数据', 880, 180, {
        dataToExport: 'data-columns',
        type: 'csv',
        name: 'generic-list-capture',
        onConflict: 'uniquify',
        previewRows: 20,
        fieldOrder: ['标题', '链接', '摘要'],
        description: '导出运行表格 __table；字段顺序可在节点配置里调整。',
      }),
    ],
    edges: [
      createTemplateEdge(ids.trigger, ids.scroll),
      createTemplateEdge(ids.scroll, ids.listContent),
      createTemplateEdge(ids.listContent, ids.exportData),
    ],
    variables: {
      __dataColumns: JSON.stringify(['标题', '链接', '摘要']),
    },
    settings: {
      template: 'generic-list-capture',
      templateVersion: '1',
      templateName: '通用列表采集',
    },
  }
}

function createSkuPriceCaptureTemplateDefinition(): WorkflowDefinition {
  const ids = {
    trigger: makeNodeID('trigger'),
    detailFields: makeNodeID('get-text'),
    skuCapture: makeNodeID('get-text'),
    mergeDetail: makeNodeID('insert-data'),
    exportData: makeNodeID('export-data'),
  }
  return {
    schemaVersion: 1,
    nodes: [
      createTemplateNode(ids.trigger, 'trigger', '触发器', 100, 220, {
        type: 'manual',
        description: '详情页 SKU 规格价格采集模板入口。请先让实例停在商品详情页。',
      }),
      createTemplateNode(ids.detailFields, 'get-text', '采集详情基础字段', 360, 220, {
        captureMode: 'detail-fields',
        detailFields: [
          { name: '店铺名', selector: '.shop-name, [class*="shop"]', findBy: 'cssSelector', valueType: 'text', required: false },
          { name: '商品名', selector: 'h1, [class*="title"]', findBy: 'cssSelector', valueType: 'text', required: true },
          { name: '基础价格', selector: '[class*="price"], .price', findBy: 'cssSelector', valueType: 'text', required: false },
          { name: '详情页URL', selector: 'html', findBy: 'cssSelector', valueType: 'attribute', attributeName: 'cssSelector', required: false },
        ],
        appendDetailResult: false,
        description: '用元素选择器回填店铺、标题、基础价格等详情字段。',
      }),
      createTemplateNode(ids.skuCapture, 'get-text', '采集规格价格', 620, 220, {
        captureMode: 'dynamic',
        dynamicCapture: {
          actionGroups: [
            { id: 'color', name: '颜色分类', findBy: 'cssSelector', selector: '[class*="sku"] [title], [class*="prop"] [title]', valueSource: 'attribute', valueAttribute: 'title', disabledSelector: '.disabled, [aria-disabled="true"]' },
            { id: 'size', name: '尺寸', findBy: 'cssSelector', selector: '[class*="sku"] [title], [class*="prop"] [title]', valueSource: 'attribute', valueAttribute: 'title', disabledSelector: '.disabled, [aria-disabled="true"]' },
          ],
          captureFields: [
            { name: '价格', selector: '[class*="price"], .price', findBy: 'cssSelector', valueType: 'text', required: true },
            { name: '库存', selector: '[class*="stock"], [class*="quantity"]', findBy: 'cssSelector', valueType: 'text', required: false },
          ],
          waitAfterActionMs: 600,
          waitForChangeSelector: '[class*="price"], .price',
          waitForChangeFindBy: 'cssSelector',
          waitForChangeMode: 'text-change',
          waitForChangeTimeoutMs: 3000,
          maxCombinations: 200,
          appendMode: 'variable',
        },
        description: '点击颜色/尺寸组合并采集价格库存；不可选组合会被标记 disabled。',
      }),
      createTemplateNode(ids.mergeDetail, 'insert-data', '合并 SKU 详情结果', 880, 220, {
        appendDetailResult: true,
        detailMerge: {
          enabled: true,
          mode: 'replace-last',
          rowRole: 'details',
          includeLastDetail: true,
          includeInsertedRow: false,
          includeLastSkus: true,
          skusVariable: '__lastSkus',
          details: [],
          topLevel: [],
        },
        dataList: [],
        description: '把基础详情字段和 __lastSkus 合并成 __detailResults。',
      }),
      createTemplateNode(ids.exportData, 'export-data', '导出 SKU 结果', 1140, 220, {
        dataToExport: 'detail-results',
        type: 'csv',
        name: 'sku-price-results',
        onConflict: 'uniquify',
        previewRows: 20,
        fieldOrder: ['店铺名', '商品名', '颜色分类', '尺寸', '价格', '库存'],
        textTemplate: '商品：{{商品名}}\\n规格：{{颜色分类}} / {{尺寸}}\\n价格：{{价格}}\\n库存：{{库存}}',
        rowSeparator: '\\n---\\n',
        description: 'CSV 会按 SKU 展开；JSON 会保留 skus 子数组。',
      }),
    ],
    edges: [
      createTemplateEdge(ids.trigger, ids.detailFields),
      createTemplateEdge(ids.detailFields, ids.skuCapture),
      createTemplateEdge(ids.skuCapture, ids.mergeDetail),
      createTemplateEdge(ids.mergeDetail, ids.exportData),
    ],
    variables: {
      __dataColumns: JSON.stringify(['店铺名', '商品名', '基础价格', '颜色分类', '尺寸', '价格', '库存']),
    },
    settings: {
      template: 'sku-price-capture',
      templateVersion: '1',
      templateName: 'SKU 规格价格采集',
    },
  }
}

function createTableExportTemplateDefinition(): WorkflowDefinition {
  const ids = {
    trigger: makeNodeID('trigger'),
    exportData: makeNodeID('export-data'),
  }
  return {
    schemaVersion: 1,
    nodes: [
      createTemplateNode(ids.trigger, 'trigger', '触发器', 100, 180, {
        type: 'manual',
        description: '表格导出模板入口。适合接在已有采集流程后快速配置导出。',
      }),
      createTemplateNode(ids.exportData, 'export-data', '导出运行表格', 360, 180, {
        dataToExport: 'data-columns',
        type: 'csv',
        name: 'trace-table-export',
        onConflict: 'uniquify',
        previewRows: 20,
        previewOnly: false,
        fieldMappings: [],
        fieldOrder: [],
        description: '导出当前工作流运行表格 __table；可切换 JSON/CSV/纯文本并配置字段映射。',
      }),
    ],
    edges: [
      createTemplateEdge(ids.trigger, ids.exportData),
    ],
    variables: {},
    settings: {
      template: 'table-export',
      templateVersion: '1',
      templateName: '表格导出',
    },
  }
}

const designerWorkflowTemplates: DesignerWorkflowTemplateItem[] = [
  {
    key: 'ecommerce-list-detail',
    title: '电商列表到详情采集',
    description: '从列表页滚动补充商品对象，循环进入详情页，采集详情字段和 SKU 规格价格后导出。',
    category: '电商采集',
    icon: Sparkles,
    tags: ['列表页', '详情页', 'SKU', '对象池'],
    kind: 'wizard',
  },
  {
    key: 'generic-list-capture',
    title: '通用列表采集',
    description: '适合新闻、表格、商品列表等懒加载页面，滚动后采集标题、链接和摘要并导出表格。',
    category: '通用采集',
    icon: Table2,
    tags: ['列表拾取', '滚动', 'CSV'],
    kind: 'definition',
    createDefinition: createGenericListCaptureTemplateDefinition,
  },
  {
    key: 'sku-price-capture',
    title: 'SKU 规格价格采集',
    description: '适合已经打开的详情页，点击颜色/尺寸组合，采集价格库存并生成父子详情结果。',
    category: '电商采集',
    icon: Database,
    tags: ['详情页', '规格联动', '价格'],
    kind: 'definition',
    createDefinition: createSkuPriceCaptureTemplateDefinition,
  },
  {
    key: 'table-export',
    title: '表格导出',
    description: '为已有采集流程快速添加导出节点，支持 JSON、CSV、纯文本、字段映射和预览。',
    category: '数据导出',
    icon: Download,
    tags: ['导出', '字段映射', '预览'],
    kind: 'definition',
    createDefinition: createTableExportTemplateDefinition,
  },
]

function configFieldVisibleSchema(predicate?: ConfigFieldVisiblePredicate): ConfigFieldVisibleSchema | null {
  return predicate?._schema ? cloneConfig(predicate._schema) as ConfigFieldVisibleSchema : null
}

function inferConfigFieldKindFromDefault(value: unknown): ConfigFieldKind {
  if (typeof value === 'boolean') return 'boolean'
  if (typeof value === 'number') return 'number'
  if (Array.isArray(value) || isPlainObject(value)) return 'json'
  return 'text'
}

function workflowNodeSchemaFieldFromDefinition(field: ConfigFieldDefinition, defaults: WorkflowNodeConfig) {
  const defaultValue = Object.prototype.hasOwnProperty.call(defaults, field.key) ? cloneConfig(defaults[field.key]) : undefined
  return {
    key: field.key,
    label: field.label || configLabel(field.key),
    kind: field.kind || inferConfigFieldKindFromDefault(defaultValue),
    required: !!field.required,
    defaultValue,
    placeholder: field.placeholder || '',
    hint: field.hint || '',
    rows: field.rows || 0,
    min: field.min,
    max: field.max,
    span: field.span || '',
    addLabel: field.addLabel || '',
    language: field.language || '',
    conditionScope: field.conditionScope || '',
    visibleCondition: configFieldVisibleSchema(field.visible),
    options: cloneConfig(field.options || []),
    objectFields: cloneConfig(field.objectFields || []),
  }
}

function workflowNodeSchemaDefaultOnlyField(key: string, value: unknown) {
  return {
    key,
    label: configLabel(key),
    kind: inferConfigFieldKindFromDefault(value),
    required: false,
    defaultValue: cloneConfig(value),
    placeholder: '',
    hint: '默认配置补充字段，当前编辑器没有单独表单项。',
    rows: 0,
    min: undefined,
    max: undefined,
    span: '',
    addLabel: '',
    language: '',
    conditionScope: '',
    visibleCondition: null,
    options: [],
    objectFields: [],
  }
}

function workflowNodeSchemaOutputPorts(type: RpaBlockType) {
  if (controlFlowBlockTypes.has(type)) {
    return [
      { edgeType: 'condition-true', label: '真', condition: '条件成立、元素存在、循环仍在进行或断点继续时执行' },
      { edgeType: 'condition-false', label: '假', condition: '条件不成立、元素不存在、循环结束或断点结束后执行' },
    ]
  }
  if (type === 'event-click') {
    return [
      { edgeType: 'normal', label: '普通', condition: 'clickMode 为 single 或 collect-targets 时继续执行' },
      { edgeType: 'condition-true', label: '真', condition: 'clickMode 为 loop-targets 且对象池存在下一个目标时执行' },
      { edgeType: 'condition-false', label: '假', condition: 'clickMode 为 loop-targets 且对象池已经完成时执行' },
    ]
  }
  return [{ edgeType: 'normal', label: '继续', condition: '节点执行完成后继续执行' }]
}

function workflowNodeSchemaRuntimeStateKeys(type: RpaBlockType): string[] {
  if (type === 'event-click') return ['__clickTargetPools', '__lastClickTarget', '__lastSourceTargetId', '__lastDetailTargetId']
  if (type === 'get-text') return ['__table', '__lastDetail', '__lastSkus', '__lastDetailResult', '__detailResults']
  if (type === 'insert-data') return ['__table', '__lastDetailResult', '__detailResults']
  if (type === 'export-data') return ['__table', '__detailResults', '__lastDetailResult']
  if (type === 'element-scroll') return ['__table', '__clickTargetPools']
  if (type === 'switch-tab') return ['__lastSourceTargetId', '__lastDetailTargetId']
  if (type === 'close-tab') return ['__lastSourceTargetId', '__lastDetailTargetId']
  return []
}

function createRpaDesignerNodeSchemaManifest() {
  const nodes = blockTemplates.map(template => {
    const defaults = cloneConfig(automaBlockDefaults[template.type] || template.defaultConfig || {})
    const layoutSections = blockEditLayouts[template.type] || []
    const configuredKeys = new Set<string>()
    const sections = layoutSections.map(section => {
      const fields = section.fields.map(field => {
        configuredKeys.add(field.key)
        return workflowNodeSchemaFieldFromDefinition(field, defaults)
      })
      return {
        title: section.title,
        description: section.description || '',
        fields,
      }
    })
    const defaultOnlyFields = Object.entries(defaults)
      .filter(([key]) => !configuredKeys.has(key))
      .map(([key, value]) => workflowNodeSchemaDefaultOnlyField(key, value))
    if (defaultOnlyFields.length > 0) {
      sections.push({
        title: '默认配置补充',
        description: '由节点默认配置自动补齐，确保 schema 覆盖 Runner 可读取的配置键。',
        fields: defaultOnlyFields,
      })
    }
    return {
      type: template.type,
      label: template.label,
      group: template.group,
      description: template.description,
      automaCategory: template.automaCategory,
      automaId: template.automaId,
      docsUrl: template.docsUrl,
      editComponent: template.editComponent,
      runnerHandler: template.runnerHandler,
      registryStatus: template.registryStatus,
      defaultConfig: defaults,
      sections,
      runnerSemantics: {
        handler: template.runnerHandler,
        outputPorts: workflowNodeSchemaOutputPorts(template.type),
        runtimeStateKeys: workflowNodeSchemaRuntimeStateKeys(template.type),
        controlFlow: controlFlowBlockTypes.has(template.type) || template.type === 'event-click',
        disableBlockSupported: Object.prototype.hasOwnProperty.call(defaults, 'disableBlock'),
      },
    }
  })
  return {
    schemaVersion: 1,
    kind: 'trace-rpa-designer-node-schema',
    exportedAt: new Date().toISOString(),
    nodeCount: nodes.length,
    templateCount: designerWorkflowTemplates.length,
    nodes,
    templates: designerWorkflowTemplates.map(template => {
      const definition = template.kind === 'wizard' ? createEcommerceCaptureTemplateDefinition() : template.createDefinition?.()
      return {
        key: template.key,
        title: template.title,
        category: template.category,
        description: template.description,
        tags: template.tags,
        kind: template.kind,
        nodeCount: definition?.nodes.length || 0,
        edgeCount: definition?.edges.length || 0,
        definition: definition ? cloneConfig(definition) : null,
      }
    }),
  }
}

function downloadRpaDesignerNodeSchemaManifest() {
  downloadJsonFile('trace-rpa-designer-node-schema.json', createRpaDesignerNodeSchemaManifest())
}

function ecommerceValidationOverallStatus(checks: WorkflowValidationCheck[]): WorkflowValidationStatus {
  if (checks.some(check => check.status === 'error')) return 'error'
  if (checks.some(check => check.status === 'warning')) return 'warning'
  return 'pass'
}

function ecommerceValidationStatusText(status: WorkflowValidationStatus): string {
  if (status === 'pass') return '通过'
  if (status === 'warning') return '需确认'
  return '需修复'
}

function ecommerceValidationBadgeVariant(status: WorkflowValidationStatus): 'success' | 'warning' | 'error' {
  if (status === 'pass') return 'success'
  if (status === 'warning') return 'warning'
  return 'error'
}

function hasNonPlaceholderSelector(value: unknown): boolean {
  const text = configToText(value).trim()
  if (!text) return false
  return !['.rpa-list-item', '.element', 'html', 'body'].includes(text)
}

function hasWorkflowEdge(definition: WorkflowDefinition, sourceId: string, targetId: string, edgeType?: WorkflowEdgeType): boolean {
  return definition.edges.some(edge => edge.source === sourceId && edge.target === targetId && (!edgeType || edge.edgeType === edgeType))
}

function createCheck(id: string, title: string, description: string, status: WorkflowValidationStatus, action: string): WorkflowValidationCheck {
  return { id, title, description, status, action }
}

function createEcommerceWorkflowValidationReport(definition: WorkflowDefinition): WorkflowValidationReport {
  const nodes = definition.nodes
  const getTextNodes = nodes.filter(node => node.type === 'get-text')
  const eventClickNodes = nodes.filter(node => node.type === 'event-click')
  const scrollNode = nodes.find(node => node.type === 'element-scroll')
  const repeatNode = nodes.find(node => node.type === 'repeat-task')
  const listGetTextNode = getTextNodes.find(node => configToText(node.config.captureMode || 'text') === 'text' && (recordFromUnknown(node.config.listCapture).itemSelector || arrayFromUnknown(node.config.listCaptures).length > 0))
  const detailGetTextNode = getTextNodes.find(node => configToText(node.config.captureMode) === 'detail-fields')
  const dynamicGetTextNode = getTextNodes.find(node => configToText(node.config.captureMode) === 'dynamic')
  const collectClickNode = eventClickNodes.find(node => configToText(node.config.clickMode) === 'collect-targets')
  const loopClickNode = eventClickNodes.find(node => configToText(node.config.clickMode) === 'loop-targets')
  const detailTabNode = nodes.find(node => node.type === 'switch-tab' && configToText(node.config.findTabBy) === 'last-detail-target')
  const closeDetailNode = nodes.find(node => node.type === 'close-tab' && configToText(node.config.closeTarget) === 'last-detail-target')
  const exportDetailNode = nodes.find(node => node.type === 'export-data' && configToText(node.config.dataToExport) === 'detail-results')
  const dynamicConfig = recordFromUnknown(dynamicGetTextNode?.config.dynamicCapture)
  const actionGroups = arrayFromUnknown(dynamicConfig.actionGroups)
  const captureFields = arrayFromUnknown(dynamicConfig.captureFields)
  const listCapture = recordFromUnknown(listGetTextNode?.config.listCapture)
  const checks: WorkflowValidationCheck[] = [
    createCheck(
      'scroll-loop',
      '滚动补充链路',
      repeatNode && scrollNode ? '已找到重复任务和滚动元素节点。' : '缺少 repeat-task 或 element-scroll，长列表懒加载时可能只采集首屏。',
      repeatNode && scrollNode ? 'pass' : 'warning',
      '从模板库应用“电商列表到详情采集”或“通用列表采集”，或手动补充 repeat-task + element-scroll。',
    ),
    createCheck(
      'list-capture',
      '列表字段采集',
      listGetTextNode ? '已找到列表采集 get-text 节点。' : '缺少列表采集节点，无法把滚动后的外层字段写入 __table。',
      listGetTextNode ? 'pass' : 'error',
      '添加“获取内容”节点并配置列表采集，或用元素选择器列表拾取回填。',
    ),
    createCheck(
      'list-selector',
      '列表项 selector',
      hasNonPlaceholderSelector(listCapture.itemSelector || listGetTextNode?.config.selector) ? '列表项 selector 已配置。' : '列表项 selector 为空或仍是默认占位，真实页面运行前需要回填。',
      hasNonPlaceholderSelector(listCapture.itemSelector || listGetTextNode?.config.selector) ? 'pass' : 'warning',
      '在元素选择器中进行列表拾取，或在电商采集向导里对“列表项选择器”执行拾取并回填。',
    ),
    createCheck(
      'target-pool',
      '详情点击对象池',
      collectClickNode && loopClickNode ? '已找到 collect-targets 和 loop-targets 两个点击模式。' : '缺少采集对象池或循环对象池节点，无法稳定逐个进入详情页。',
      collectClickNode && loopClickNode ? 'pass' : 'error',
      '补充“点击元素 collect-targets”和“点击元素 loop-targets”，并使用同一个对象池 ID。',
    ),
    createCheck(
      'target-selector',
      '详情点击目标 selector',
      hasNonPlaceholderSelector(collectClickNode?.config.targetSelector) ? '详情点击目标 selector 已配置。' : '详情点击目标 selector 为空或仍是默认，需要确认能定位商品详情链接。',
      hasNonPlaceholderSelector(collectClickNode?.config.targetSelector) ? 'pass' : 'warning',
      '在列表字段里拾取商品标题/详情链接，并回填到 collect-targets 的 targetSelector。',
    ),
    createCheck(
      'control-flow-edges',
      '真/假分支连线',
      repeatNode && scrollNode && loopClickNode && exportDetailNode && hasWorkflowEdge(definition, repeatNode.id, scrollNode.id, 'condition-true') && hasWorkflowEdge(definition, repeatNode.id, loopClickNode.id, 'condition-false') && hasWorkflowEdge(definition, loopClickNode.id, exportDetailNode.id, 'condition-false')
        ? '滚动循环和对象池循环的关键真/假分支已连接。'
        : '滚动结束、对象池循环和导出之间的真/假分支不完整。',
      repeatNode && scrollNode && loopClickNode && exportDetailNode && hasWorkflowEdge(definition, repeatNode.id, scrollNode.id, 'condition-true') && hasWorkflowEdge(definition, repeatNode.id, loopClickNode.id, 'condition-false') && hasWorkflowEdge(definition, loopClickNode.id, exportDetailNode.id, 'condition-false') ? 'pass' : 'warning',
      '确认 repeat-task 真分支进入滚动、假分支进入 loop-targets；loop-targets 假分支进入导出。',
    ),
    createCheck(
      'detail-tab',
      '详情页切换和回源',
      detailTabNode && closeDetailNode ? '已找到上次详情页切换和关闭详情回源节点。' : '缺少切换到上次详情页或关闭详情回源节点。',
      detailTabNode && closeDetailNode ? 'pass' : 'error',
      '添加 switch-tab(last-detail-target) 和 close-tab(last-detail-target + source-target)。',
    ),
    createCheck(
      'detail-fields',
      '详情基础字段',
      detailGetTextNode ? '已找到 detail-fields 详情字段节点。' : '缺少详情字段采集节点，店铺名/商品名/分类等父级字段无法稳定合并。',
      detailGetTextNode ? 'pass' : 'warning',
      '添加“获取内容 detail-fields”，并用元素选择器回填店铺名、商品名、基础价格、分类。',
    ),
    createCheck(
      'dynamic-sku',
      'SKU 规格价格采集',
      dynamicGetTextNode && actionGroups.length > 0 && captureFields.length > 0 ? '已配置 dynamicCapture 规格组和采集字段。' : 'dynamicCapture 缺少规格组或采集字段。',
      dynamicGetTextNode && actionGroups.length > 0 && captureFields.length > 0 ? 'pass' : 'warning',
      '在“获取内容 dynamic”中配置颜色/尺寸规格组，以及价格/库存采集字段。',
    ),
    createCheck(
      'export-detail-results',
      '详情结果导出',
      exportDetailNode ? '已找到商品详情结果导出节点。' : '缺少 detail-results 导出节点。',
      exportDetailNode ? 'pass' : 'error',
      '添加 export-data，并把数据源设为“商品详情结果”。',
    ),
  ]
  const status = ecommerceValidationOverallStatus(checks)
  const errorCount = checks.filter(check => check.status === 'error').length
  const warningCount = checks.filter(check => check.status === 'warning').length
  return {
    status,
    summary: status === 'pass'
      ? '当前工作流具备电商列表到详情采集的关键静态结构，可以进入真实页面回填和试运行。'
      : `发现 ${errorCount} 个必须修复项、${warningCount} 个需要确认项。建议处理后再进行真实 Taobao 闭环验证。`,
    checks,
  }
}

export function RpaDesignerPage() {
  const navigate = useNavigate()
  const { workflowId } = useParams()
  const { profiles, loading: sharedLoading } = useBrowserSharedData(['profiles'])
  const [activeTab, setActiveTab] = useState<DesignerTabKey>('workflows')
  const [workflows, setWorkflows] = useState<ProtoRpaWorkflow[]>([])
  const [workflowsLoading, setWorkflowsLoading] = useState(true)
  const [workflowModalOpen, setWorkflowModalOpen] = useState(false)
  const [templateLibraryOpen, setTemplateLibraryOpen] = useState(false)
  const [ecommerceWizardOpen, setEcommerceWizardOpen] = useState(false)
  const [ecommerceWizardPickRequest, setEcommerceWizardPickRequest] = useState<EcommerceCaptureWizardPickRequest | null>(null)
  const [deleteTarget, setDeleteTarget] = useState<ProtoRpaWorkflow | null>(null)
  const [search, setSearch] = useState('')
  const [definition, setDefinition] = useState<WorkflowDefinition>(() => createStarterDefinition())
  const [definitionHistory, setDefinitionHistory] = useState<DefinitionHistoryState>({ past: [], future: [] })
  const definitionRef = useRef(definition)
  const [selectedNodeId, setSelectedNodeId] = useState('')
  const [selectedCanvasNodeIds, setSelectedCanvasNodeIds] = useState<string[]>([])
  const [connectSourceId, setConnectSourceId] = useState('')
  const [saveStatus, setSaveStatus] = useState<SaveStatus>('idle')
  const [actionBusy, setActionBusy] = useState('')
  const [designerNavCollapsed, setDesignerNavCollapsed] = useState(false)
  const [runProfileId, setRunProfileId] = useState('')
  const [runTargetUrl, setRunTargetUrl] = useState('about:blank')
  const [designerRun, setDesignerRun] = useState<ProtoRpaDesignerRunResult | null>(null)
  const [designerLogFocusRequest, setDesignerLogFocusRequest] = useState(0)
  const [designerRunHistory, setDesignerRunHistory] = useState<ProtoRpaDesignerRunHistoryItem[]>([])
  const [designerHistoryStatusFilter, setDesignerHistoryStatusFilter] = useState<ProtoRpaDesignerRunStatus | 'all'>('all')
  const [designerHistoryKeyword, setDesignerHistoryKeyword] = useState('')
  const [designerHistoryBefore, setDesignerHistoryBefore] = useState('')
  const [designerHistoryLoading, setDesignerHistoryLoading] = useState(false)
  const [designerStorage, setDesignerStorage] = useState<ProtoRpaDesignerStorageSnapshot | null>(null)
  const [designerStorageLoading, setDesignerStorageLoading] = useState(false)
  const [designerSettings, setDesignerSettings] = useState<DesignerSettingsForm>(designerSettingsDefaults)
  const [workflowVersions, setWorkflowVersions] = useState<ProtoRpaDesignerWorkflowVersionItem[]>([])
  const [workflowVersionsLoading, setWorkflowVersionsLoading] = useState(false)
  const [designerCancelling, setDesignerCancelling] = useState(false)
  const activeDesignerRunIdRef = useRef('')
  const recorderRecoveryKeyRef = useRef('')
  const [elementSelector, setElementSelector] = useState<ElementSelectorState>({
    profileId: '',
    targetUrl: 'about:blank',
    session: null,
    result: null,
    history: [],
    repair: null,
    listCapture: createSelectorListCaptureDraft(),
    listCaptureHistory: [],
    autoStartRequest: null,
  })
  const [recorder, setRecorder] = useState<RecorderState>({
    profileId: '',
    session: null,
    active: false,
    restoreRequested: false,
    events: [],
    appliedEventIds: [],
  })
  const [recorderLoadedWorkflowId, setRecorderLoadedWorkflowId] = useState('')
  const recorderAutoStopNoticeRef = useRef('')
  const previousDefaultProfileIdRef = useRef('')
  const previousResolvedRunProfileIdRef = useRef('')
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

  useEffect(() => {
    definitionRef.current = definition
  }, [definition])

  useEffect(() => {
    return onRpaDesignerRunEvent(event => {
      if (!event.runId) return
      const activeRunId = activeDesignerRunIdRef.current
      if (activeRunId && event.runId !== activeRunId) return
      setDesignerRun(current => mergeDesignerRunEvent(current, event))
      if (event.step?.nodeId && (event.step.status === 'failed' || event.step.status === 'paused' || event.step.status === 'cancelled')) {
        setSelectedNodeId(event.step.nodeId)
      }
      if (isDesignerRunFinalEvent(event.eventType) || (event.eventType !== 'step' && isDesignerRunFinalStatus(event.status))) {
        activeDesignerRunIdRef.current = ''
        setDesignerCancelling(false)
      }
    })
  }, [])

  useEffect(() => {
    void loadWorkflows()
  }, [])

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

  useEffect(() => {
    const preferredProfileId = resolvedRunProfileId || profiles[0]?.profileId || ''
    if (!preferredProfileId) return
    const previousProfileId = previousResolvedRunProfileIdRef.current
    previousResolvedRunProfileIdRef.current = resolvedRunProfileId
    if (!elementSelector.profileId) {
      setElementSelector(current => ({ ...current, profileId: preferredProfileId }))
      return
    }
    const canFollowRunProfile = !elementSelector.session?.connected && !elementSelector.session?.selectorActive
    if (canFollowRunProfile && previousProfileId && elementSelector.profileId === previousProfileId && preferredProfileId !== previousProfileId) {
      setElementSelector(current => ({ ...current, profileId: preferredProfileId }))
    }
  }, [elementSelector.profileId, elementSelector.session?.connected, elementSelector.session?.selectorActive, profiles, resolvedRunProfileId])

  useEffect(() => {
    if (!recorder.profileId && resolvedRunProfileId) {
      setRecorder(current => ({ ...current, profileId: resolvedRunProfileId }))
    }
  }, [recorder.profileId, resolvedRunProfileId])

  useEffect(() => {
    if (!elementSelector.session || elementSelector.session.profileId === elementSelector.profileId) return
    setElementSelector(current => ({ ...current, session: null, result: null, history: [] }))
  }, [elementSelector.profileId, elementSelector.session])

  useEffect(() => {
    if (!elementSelector.session?.profileId) return
    const profile = profiles.find(item => item.profileId === elementSelector.session?.profileId)
    if (!profile || profile.running) return
    setElementSelector(current => ({ ...current, session: null, result: null, history: [] }))
  }, [elementSelector.session?.profileId, profiles])

  function finishRecorderLocally(profileId: string, message = '') {
    setRecorder(current => {
      if (profileId && current.profileId && current.profileId !== profileId) return current
      return {
        ...current,
        active: false,
        restoreRequested: false,
        session: current.session ? { ...current.session, recorderActive: false } : current.session,
      }
    })
    if (message) {
      const noticeKey = `${profileId}:${message}`
      if (recorderAutoStopNoticeRef.current !== noticeKey) {
        recorderAutoStopNoticeRef.current = noticeKey
        toast.info(message)
      }
    }
  }

  useEffect(() => {
    if (!recorder.active || !recorder.profileId || profiles.length === 0) return
    const profile = profiles.find(item => item.profileId === recorder.profileId)
    if (profile?.running) return
    finishRecorderLocally(recorder.profileId, '录制已自动结束：对应实例浏览器已关闭或连接中断')
  }, [profiles, recorder.active, recorder.profileId])

  useEffect(() => {
    if (!recorder.active || !recorder.profileId) return
    let cancelled = false
    async function pullRecorderEvents() {
      try {
        const result = await getRpaDesignerRecorderResult(recorder.profileId)
        if (cancelled) return
        setRecorder(current => current.profileId === recorder.profileId ? {
          ...current,
          active: result.active,
          restoreRequested: false,
          events: mergeRecorderEvents(current.events, result.events),
          session: current.session ? { ...current.session, recorderActive: result.active } : current.session,
        } : current)
      } catch {
        if (!cancelled) {
          finishRecorderLocally(recorder.profileId, '录制已自动结束：实例浏览器已关闭或连接中断')
        }
      }
    }
    const timer = window.setInterval(() => void pullRecorderEvents(), 1200)
    void pullRecorderEvents()
    return () => {
      cancelled = true
      window.clearInterval(timer)
    }
  }, [recorder.active, recorder.profileId])

  const activeWorkflow = useMemo(() => workflows.find(item => item.workflowId === workflowId) || null, [workflowId, workflows])
  const filteredWorkflows = useMemo(() => {
    const query = search.trim().toLowerCase()
    if (!query) return workflows
    return workflows.filter(workflow => [workflow.name, workflow.workflowId, workflow.remark].join(' ').toLowerCase().includes(query))
  }, [search, workflows])

  useEffect(() => {
    if (!workflowId) {
      setDefinition(createStarterDefinition())
      setDefinitionHistory({ past: [], future: [] })
      setSelectedNodeId('')
      setSaveStatus('idle')
      setDesignerNavCollapsed(false)
      setDesignerRun(null)
      setDesignerRunHistory([])
      setDesignerStorage(null)
      setDesignerSettings(designerSettingsDefaults)
      setWorkflowVersions([])
      setWorkflowVersionsLoading(false)
      setDesignerCancelling(false)
      setRecorder(current => ({ ...current, active: false, restoreRequested: false, session: null, events: [], appliedEventIds: [] }))
      setRecorderLoadedWorkflowId('')
      activeDesignerRunIdRef.current = ''
      return
    }
    setDesignerNavCollapsed(true)
    if (!activeWorkflow) return
    const parsed = parseWorkflowDefinition(activeWorkflow.definitionJson)
    setDefinition(parsed)
    setDefinitionHistory({ past: [], future: [] })
    setSelectedNodeId(parsed.nodes[0]?.id || '')
    setSaveStatus('saved')
    setDesignerRun(null)
    void loadDesignerRunHistory(activeWorkflow.workflowId)
    void loadDesignerStorageSnapshot(activeWorkflow.workflowId)
    void loadDesignerSettings(activeWorkflow.workflowId)
    void loadDesignerWorkflowVersions(activeWorkflow.workflowId)
    setDesignerCancelling(false)
    setRecorder(loadStoredRecorderState(activeWorkflow.workflowId, resolvedRunProfileId || profiles[0]?.profileId || ''))
    setRecorderLoadedWorkflowId(activeWorkflow.workflowId)
    activeDesignerRunIdRef.current = ''
  }, [activeWorkflow, workflowId])

  useEffect(() => {
    if (!activeWorkflow?.workflowId || recorderLoadedWorkflowId !== activeWorkflow.workflowId) return
    saveStoredRecorderState(activeWorkflow.workflowId, recorder)
  }, [activeWorkflow?.workflowId, recorder, recorderLoadedWorkflowId])

  useEffect(() => {
    if (!activeWorkflow?.workflowId || recorderLoadedWorkflowId !== activeWorkflow.workflowId) return
    const profileId = recorder.profileId || resolvedRunProfileId
    if (!profileId || recorder.active) return
    const shouldRestoreScript = recorder.restoreRequested
    const profile = profiles.find(item => item.profileId === profileId)
    if (shouldRestoreScript && profile && !profile.running) return
    const recoveryKey = `${activeWorkflow.workflowId}:${profileId}:${shouldRestoreScript ? 'restore' : 'probe'}:${profile?.running ? 'running' : 'unknown'}`
    if (recorderRecoveryKeyRef.current === recoveryKey) return
    recorderRecoveryKeyRef.current = recoveryKey
    let cancelled = false

    async function recoverRecorderSession() {
      try {
        const result = await getRpaDesignerRecorderResult(profileId)
        if (cancelled) return
        if (result.active) {
          setRecorder(current => {
            if (current.profileId && current.profileId !== profileId) return current
            return {
              ...current,
              profileId,
              active: true,
              restoreRequested: false,
              events: mergeRecorderEvents(current.events, result.events),
              session: current.session ? { ...current.session, recorderActive: true } : current.session,
            }
          })
          toast.success('已恢复正在运行的录制会话')
          return
        }
        if (!shouldRestoreScript) return
        const session = await startRpaDesignerRecorder(profileId)
        if (cancelled) return
        setRecorder(current => {
          if (current.profileId && current.profileId !== profileId) return current
          return {
            ...current,
            profileId,
            active: true,
            restoreRequested: false,
            session: { ...session, recorderActive: true },
          }
        })
        toast.success('已重新注入录制脚本，并保留当前录制草稿')
      } catch {
        // 静默探测，实例未运行或后端会话已结束时不打扰当前工作流。
      }
    }

    void recoverRecorderSession()
    return () => {
      cancelled = true
    }
  }, [activeWorkflow?.workflowId, profiles, recorder.active, recorder.profileId, recorder.restoreRequested, recorderLoadedWorkflowId, resolvedRunProfileId])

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

  async function loadDesignerRunHistory(
    targetWorkflowId = activeWorkflow?.workflowId || '',
    showToast = false,
    filters: { status?: ProtoRpaDesignerRunStatus | 'all'; keyword?: string; before?: string } = {},
  ) {
    if (!targetWorkflowId) {
      setDesignerRunHistory([])
      return
    }
    const status = filters.status ?? designerHistoryStatusFilter
    const keyword = filters.keyword ?? designerHistoryKeyword
    const before = filters.before ?? localDateTimeInputToISOString(designerHistoryBefore)
    setDesignerHistoryLoading(true)
    try {
      const runs = await listRpaDesignerRunHistory(targetWorkflowId, { limit: 30, status, keyword, before })
      setDesignerRunHistory(runs)
      if (showToast) toast.success('运行历史已刷新')
    } catch (error) {
      toast.error(errorToMessage(error, '加载 Designer 运行历史失败'))
    } finally {
      setDesignerHistoryLoading(false)
    }
  }

  async function loadDesignerStorageSnapshot(targetWorkflowId = activeWorkflow?.workflowId || '', showToast = false) {
    if (!targetWorkflowId) {
      setDesignerStorage(null)
      return
    }
    setDesignerStorageLoading(true)
    try {
      const snapshot = await getRpaDesignerStorageSnapshot(targetWorkflowId)
      setDesignerStorage(snapshot)
      if (showToast) toast.success('存储快照已刷新')
    } catch (error) {
      toast.error(errorToMessage(error, '加载 Designer 存储快照失败'))
    } finally {
      setDesignerStorageLoading(false)
    }
  }

  async function loadDesignerSettings(targetWorkflowId = activeWorkflow?.workflowId || '', showToast = false) {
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

  async function loadDesignerWorkflowVersions(targetWorkflowId = activeWorkflow?.workflowId || '', showToast = false) {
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

  async function pruneDesignerRunHistory(filter: ProtoRpaDesignerRunPruneFilter = {}) {
    if (!activeWorkflow?.workflowId) return
    const status = filter.status && filter.status !== 'all' ? filter.status : ''
    const before = stringFromUnknown(filter.before)
    const keyword = stringFromUnknown(filter.keyword)
    const clearAll = !status && !before && !keyword
    if (clearAll && !window.confirm('确定彻底删除当前工作流的所有运行日志和步骤日志吗？此操作不受日志保留数量限制，且无法撤销。')) return
    const effectiveBefore = clearAll ? '' : before
    const conditional = Boolean(status || before || keyword)
    setActionBusy(conditional ? 'run-history:advanced-prune' : 'run-history:prune')
    try {
      const deleted = await pruneRpaDesignerRunHistory(activeWorkflow.workflowId, { keep: 0, status, before: effectiveBefore, keyword })
      const conditionText = [
        status ? `状态：${designerRunStatusText(status)}` : '',
        before ? `早于：${formatDesignerDateTime(before)}` : '',
        keyword ? `搜索：${keyword}` : '',
      ].filter(Boolean).join(' / ')
      toast.success(
        conditional
          ? (deleted > 0 ? `已按条件删除 ${deleted} 条日志（${conditionText}）` : `没有符合条件的日志（${conditionText}）`)
          : (deleted > 0 ? `已清空 ${deleted} 条日志` : '没有可清空的日志'),
      )
      if (clearAll) setDesignerRun(null)
      await loadDesignerRunHistory(activeWorkflow.workflowId)
    } catch (error) {
      toast.error(errorToMessage(error, '清理 Designer 运行历史失败'))
    } finally {
      setActionBusy('')
    }
  }

  async function openDesignerHistoryRun(runId: string) {
    if (!runId) return
    setActionBusy(`history:${runId}`)
    try {
      const run = await getRpaDesignerRunHistory(runId)
      if (run) {
        setDesignerRun(run)
        setActiveTab('logs')
        setDesignerLogFocusRequest(request => request + 1)
        if (run.steps.length === 0) toast.warning('已打开运行详情，但这次运行没有返回步骤日志')
      } else {
        toast.warning('没有读取到这次运行详情')
      }
    } catch (error) {
      toast.error(errorToMessage(error, '读取 Designer 运行详情失败'))
    } finally {
      setActionBusy('')
    }
  }

  function updateDefinition(updater: (current: WorkflowDefinition) => WorkflowDefinition, options: DefinitionChangeOptions = {}) {
    const recordHistory = options.recordHistory ?? true
    setDefinition(current => {
      const next = updater(current)
      if (!options.forceHistory && stringifyWorkflowDefinition(next) === stringifyWorkflowDefinition(current)) return current
      if (recordHistory) {
        const historyEntry = cloneConfig(options.historySnapshot || current)
        setDefinitionHistory(history => ({
          past: [...history.past.slice(-49), historyEntry],
          future: [],
        }))
      }
      setSaveStatus('dirty')
      return next
    })
  }

  function undoDefinitionChange() {
    setDefinitionHistory(history => {
      const previous = history.past[history.past.length - 1]
      if (!previous) return history
      const currentDefinition = definitionRef.current
      setDefinition(() => {
        setSaveStatus('dirty')
        return cloneConfig(previous)
      })
      definitionRef.current = cloneConfig(previous)
      setSelectedNodeId(resolveSelectedNodeAfterHistory(previous, selectedNodeId))
      setConnectSourceId('')
      return {
        past: history.past.slice(0, -1),
        future: [cloneConfig(currentDefinition), ...history.future.slice(0, 49)],
      }
    })
  }

  function redoDefinitionChange() {
    setDefinitionHistory(history => {
      const next = history.future[0]
      if (!next) return history
      const currentDefinition = definitionRef.current
      setDefinition(() => {
        setSaveStatus('dirty')
        return cloneConfig(next)
      })
      definitionRef.current = cloneConfig(next)
      setSelectedNodeId(resolveSelectedNodeAfterHistory(next, selectedNodeId))
      setConnectSourceId('')
      return {
        past: [...history.past.slice(-49), cloneConfig(currentDefinition)],
        future: history.future.slice(1),
      }
    })
  }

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
    setWorkflows(prev => [workflow, ...prev.filter(item => item.workflowId !== workflow.workflowId)])
    setWorkflowModalOpen(false)
    setActiveTab('workflows')
    navigate(`/browser/rpa/designer/${encodeURIComponent(workflow.workflowId)}`)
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
        definitionJson: nextInput?.definitionJson ?? stringifyWorkflowDefinition(definition),
      })
      if (updated) {
        setWorkflows(prev => prev.map(item => item.workflowId === updated.workflowId ? updated : item))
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
    const definitionJson = stringifyWorkflowDefinition(definition)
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
          setWorkflows(prev => prev.map(item => item.workflowId === updated.workflowId ? updated : item))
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
        }
        setWorkflows(current => upsertRpaWorkflow(current, restoredWorkflow))
        const restoredDefinition = parseWorkflowDefinition(restoredWorkflow.definitionJson)
        setDefinition(restoredDefinition)
        definitionRef.current = restoredDefinition
        setDefinitionHistory({ past: [], future: [] })
        setSelectedNodeId(restoredDefinition.nodes[0]?.id || '')
        setConnectSourceId('')
        setSaveStatus('saved')
      }
      if (result.version) {
        setWorkflowVersions(current => [result.version as ProtoRpaDesignerWorkflowVersionItem, ...current.filter(item => item.versionId !== result.version?.versionId)].slice(0, 20))
      }
      await loadDesignerWorkflowVersions(activeWorkflow.workflowId)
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
        setWorkflows(prev => [created, ...prev])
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
      if (savedWorkflows[0]) {
        navigate(`/browser/rpa/designer/${encodeURIComponent(savedWorkflows[0].workflowId)}`)
      }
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
      const names = new Set(workflows.map(item => item.name.trim()).filter(Boolean))
      const workflowIdMap: Record<string, string> = {}
      const packageIdMap: Record<string, string> = {}
      const versionIdMap: Record<string, string> = {}
      const importedTargets: Array<{
        source: DesignerBundleImportItem
        workflow: ProtoRpaWorkflow
        packagePairs: Array<{ source: DesignerPackageImportItem; saved: ProtoRpaDesignerPackage }>
      }> = []
      let skippedCount = 0
      let importedVersionCount = 0

      for (const item of importedItems) {
        const existing = workflows.find(workflow => workflow.name.trim() === item.name.trim()) || null
        if (existing && conflictMode === 'skip') {
          skippedCount += 1
          continue
        }
        let saved: ProtoRpaWorkflow | null = null
        const initialDefinitionJson = remapDesignerJsonReferences(item.definitionJson, workflowIdMap, packageIdMap)
        if (existing && conflictMode === 'overwrite') {
          saved = await updateRpaWorkflow(existing.workflowId, {
            name: existing.name,
            remark: item.remark,
            definitionJson: initialDefinitionJson,
          })
        } else {
          const name = names.has(item.name) ? uniqueDesignerWorkflowName(item.name, names) : item.name
          names.add(name)
          saved = await createRpaWorkflow({
            name,
            remark: item.remark,
            definitionJson: initialDefinitionJson,
          })
        }
        if (!saved) continue
        if (item.sourceWorkflowId) workflowIdMap[item.sourceWorkflowId] = saved.workflowId
        importedTargets.push({ source: item, workflow: saved, packagePairs: [] })
      }

      for (const target of importedTargets) {
        const existingPackages = await listRpaDesignerPackages(target.workflow.workflowId).catch(() => [])
        const packageNames = new Set(existingPackages.map(item => item.name.trim()).filter(Boolean))
        for (const pkg of target.source.packages) {
          const name = uniqueDesignerPackageName(pkg.name, packageNames)
          packageNames.add(name)
          const savedPackage = await saveRpaDesignerPackage({
            workflowId: target.workflow.workflowId,
            name,
            description: pkg.description,
            packageType: pkg.packageType,
            definitionJson: definitionJsonWithDesignerPackageMeta(
              remapDesignerJsonReferences(pkg.definitionJson, workflowIdMap, packageIdMap),
              pkg.packageMeta,
            ),
          })
          if (pkg.sourcePackageId) packageIdMap[pkg.sourcePackageId] = savedPackage.packageId
          target.packagePairs.push({ source: pkg, saved: savedPackage })
        }
      }

      const savedWorkflows: ProtoRpaWorkflow[] = []
      for (const target of importedTargets) {
        const remappedDefinitionJson = remapDesignerJsonReferences(target.source.definitionJson, workflowIdMap, packageIdMap)
        const updatedWorkflow = await updateRpaWorkflow(target.workflow.workflowId, {
          name: target.workflow.name,
          remark: target.source.remark,
          definitionJson: remappedDefinitionJson,
        })
        savedWorkflows.push(updatedWorkflow || { ...target.workflow, definitionJson: remappedDefinitionJson })

        for (const pair of target.packagePairs) {
          await saveRpaDesignerPackage({
            packageId: pair.saved.packageId,
            workflowId: pair.saved.workflowId,
            name: pair.saved.name,
            description: pair.saved.description,
            packageType: normalizeDesignerPackageType(pair.saved.packageType),
            definitionJson: definitionJsonWithDesignerPackageMeta(
              remapDesignerJsonReferences(pair.source.definitionJson, workflowIdMap, packageIdMap),
              pair.source.packageMeta,
            ),
          })
        }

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
            trigger: remapDesignerValueReferences(plan.trigger, workflowIdMap, packageIdMap) as Record<string, unknown>,
          })
        }

        if (target.source.storage) {
          await saveRpaDesignerStorageSnapshot(
            target.workflow.workflowId,
            normalizeStorageImportPayload(remapDesignerValueReferences(target.source.storage, workflowIdMap, packageIdMap) as Record<string, unknown>),
            'import',
          )
        }
        if (target.source.settings) {
          await saveRpaDesignerSettings(
            target.workflow.workflowId,
            remapDesignerValueReferences(target.source.settings, workflowIdMap, packageIdMap) as Record<string, unknown>,
          )
        }

        const orderedVersions = [...target.source.versions].sort(compareDesignerWorkflowVersionImportItems)
        for (const version of orderedVersions) {
          const remappedSourceVersionId = remapDesignerReferenceString(version.sourceOriginVersionId || '', versionIdMap, {})
          const savedVersion = await saveRpaDesignerWorkflowVersion({
            workflowId: target.workflow.workflowId,
            name: designerWorkflowVersionImportName(version),
            remark: version.remark,
            status: normalizeDesignerWorkflowVersionStatus(version.status),
            definitionJson: remapDesignerJsonReferences(version.definitionJson, workflowIdMap, packageIdMap),
            sourceVersionId: remappedSourceVersionId || version.sourceOriginVersionId,
          })
          if (version.sourceVersionId) versionIdMap[version.sourceVersionId] = savedVersion.versionId
          importedVersionCount += 1
        }
      }

      setWorkflows(current => savedWorkflows.reduce((next, item) => upsertRpaWorkflow(next, item), current))
      if (savedWorkflows[0]) {
        navigate(`/browser/rpa/designer/${encodeURIComponent(savedWorkflows[0].workflowId)}`)
      }
      const skippedText = skippedCount > 0 ? `，跳过 ${skippedCount} 个同名工作流` : ''
      const versionText = importedVersionCount > 0 ? `，版本 ${importedVersionCount} 条` : ''
      toast.success(savedWorkflows.length > 0 ? `已导入 ${savedWorkflows.length} 个工作流整包${versionText}${skippedText}` : `没有导入新的整包内容${skippedText}`)
    } catch (error) {
      toast.error(errorToMessage(error, '导入 Trace RPA 整包失败'))
    } finally {
      setActionBusy('')
    }
  }

  async function runDesignerWorkflow(runMode: ProtoRpaDesignerRunMode = 'workflow', startNodeId = '', options: RunDesignerOptions = {}) {
    if (!activeWorkflow) {
      toast.warning('请先创建或打开一个工作流')
      return
    }
    if ((runMode === 'from-node' || runMode === 'single-node') && !startNodeId) {
      toast.warning('请先选择要运行的节点')
      return
    }
    if (!resolvedRunProfileId) {
      toast.warning('请选择 Designer 试运行实例')
      return
    }
    const runId = createDesignerRunId()
    const startedAt = new Date().toISOString()
    const targetUrl = options.targetUrl || runTargetUrl
    const initialRun: ProtoRpaDesignerRunResult = {
      runId,
      status: 'running',
      runMode,
      startNodeId,
      profileId: resolvedRunProfileId,
      targetUrl,
      startedAt,
      endedAt: '',
      durationMs: 0,
      steps: [],
      variables: options.resumeContext?.variables || {},
    }
    activeDesignerRunIdRef.current = runId
    setDesignerCancelling(false)
    setDesignerRun(initialRun)
    setActionBusy('designer-run')
    try {
      const result = await runRpaDesignerWorkflow({
        profileId: resolvedRunProfileId,
        workflowId: activeWorkflow.workflowId,
        targetUrl,
        definitionJson: stringifyWorkflowDefinition(definition),
        startNodeId,
        runMode,
        runId,
        resumeContextJson: options.resumeContext ? JSON.stringify(options.resumeContext) : '',
      })
      setDesignerRun(result)
      activeDesignerRunIdRef.current = ''
      const failedStep = result.steps.find(step => step.status === 'failed')
      const pausedStep = result.steps.find(step => step.status === 'paused')
      const cancelledStep = result.steps.find(step => step.status === 'cancelled')
      if (failedStep?.nodeId) {
        setSelectedNodeId(failedStep.nodeId)
      } else if (pausedStep?.nodeId) {
        setSelectedNodeId(pausedStep.nodeId)
      } else if (cancelledStep?.nodeId) {
        setSelectedNodeId(cancelledStep.nodeId)
      }
      if (result.status === 'success') {
        toast.success(options.resumeContext ? '已从断点继续运行完成' : designerRunCompleteText(runMode))
      } else if (result.status === 'paused') {
        toast.warning(result.error || String(pausedStep?.output?.['reason'] || '') || 'Designer 已在断点暂停')
      } else if (result.status === 'cancelled') {
        toast.warning('Designer 运行已取消')
      } else {
        toast.error(result.error || failedStep?.error || 'Designer 试运行失败')
      }
      void loadDesignerRunHistory(activeWorkflow.workflowId)
      void loadDesignerStorageSnapshot(activeWorkflow.workflowId)
    } catch (error) {
      activeDesignerRunIdRef.current = ''
      setDesignerRun(current => current?.runId === runId ? {
        ...current,
        status: 'failed',
        endedAt: new Date().toISOString(),
        durationMs: elapsedMs(current.startedAt),
        error: errorToMessage(error, 'Designer 试运行失败'),
      } : current)
      toast.error(errorToMessage(error, 'Designer 试运行失败'))
    } finally {
      setDesignerCancelling(false)
      setActionBusy('')
    }
  }

  async function cancelDesignerRun() {
    const runId = activeDesignerRunIdRef.current || designerRun?.runId || ''
    if (!runId) {
      toast.warning('没有正在运行的 Designer 任务')
      return
    }
    setDesignerCancelling(true)
    try {
      await cancelRpaDesignerRun(runId)
      toast.info('已发送停止请求')
    } catch (error) {
      setDesignerCancelling(false)
      toast.error(errorToMessage(error, '停止 Designer 运行失败'))
    }
  }

  function resumeDesignerRun() {
    const resumeContext = designerRun?.pauseContext
    if (!resumeContext?.currentNodeId) {
      toast.warning('没有可继续的暂停上下文')
      return
    }
    void runDesignerWorkflow('from-node', resumeContext.currentNodeId, {
      resumeContext,
      targetUrl: designerRun?.targetUrl || runTargetUrl,
    })
  }

  async function startDesignerRecorder() {
    if (!activeWorkflow) {
      toast.warning('请先创建或打开一个工作流')
      return
    }
    const profileId = resolvedRunProfileId || recorder.profileId
    if (!profileId) {
      toast.warning('请选择录制实例')
      return
    }
    setActionBusy('recorder-start')
    try {
      const session = await startRpaDesignerRecorder(profileId)
      recorderAutoStopNoticeRef.current = ''
      setRecorder(current => ({
        profileId,
        session,
        active: true,
        restoreRequested: false,
        events: current.restoreRequested ? current.events : [],
        appliedEventIds: current.restoreRequested ? current.appliedEventIds : [],
      }))
      toast.success('录制器已启动，请在实例页面中操作')
    } catch (error) {
      toast.error(errorToMessage(error, '启动录制器失败'))
    } finally {
      setActionBusy('')
    }
  }

  async function refreshDesignerRecorder(showToast = false) {
    const profileId = recorder.profileId || resolvedRunProfileId
    if (!profileId) return
    try {
      const result = await getRpaDesignerRecorderResult(profileId)
      setRecorder(current => ({
        ...current,
        profileId,
        active: result.active,
        restoreRequested: result.active ? false : current.restoreRequested,
        events: mergeRecorderEvents(current.events, result.events),
        session: current.session ? { ...current.session, recorderActive: result.active } : current.session,
      }))
      if (showToast) toast.success(`已同步 ${result.events.length} 条录制事件`)
    } catch (error) {
      toast.error(errorToMessage(error, '刷新录制事件失败'))
    }
  }

  async function stopDesignerRecorder() {
    const profileId = recorder.profileId || resolvedRunProfileId
    if (!profileId) {
      toast.warning('没有可停止的录制实例')
      return
    }
    setActionBusy('recorder-stop')
    try {
      const result = await stopRpaDesignerRecorder(profileId)
      setRecorder(current => ({
        ...current,
        profileId,
        active: false,
        restoreRequested: false,
        events: mergeRecorderEvents(current.events, result.events),
        session: current.session ? { ...current.session, recorderActive: false } : current.session,
      }))
      toast.success(`录制已停止，收集 ${result.events.length} 条事件`)
    } catch (error) {
      toast.error(errorToMessage(error, '停止录制器失败'))
    } finally {
      setActionBusy('')
    }
  }

  async function clearDesignerRecorder() {
    const hasRecorderDraft = recorder.active || recorder.restoreRequested || recorder.events.length > 0 || recorder.appliedEventIds.length > 0
    if (!hasRecorderDraft) {
      toast.info('暂无可清空的录制内容')
      return
    }
    const profileId = recorder.profileId || resolvedRunProfileId
    setActionBusy('recorder-clear')
    let stopFailed = false
    try {
      if (recorder.active && profileId) {
        try {
          await stopRpaDesignerRecorder(profileId)
        } catch {
          stopFailed = true
        }
      }
      recorderAutoStopNoticeRef.current = ''
      setRecorder(current => ({
        ...current,
        active: false,
        restoreRequested: false,
        events: [],
        appliedEventIds: [],
        session: current.session ? { ...current.session, recorderActive: false } : current.session,
      }))
      toast.success(stopFailed ? '录制内容已清空；实例连接已失效' : '录制内容已清空')
    } finally {
      setActionBusy('')
    }
  }

  function appendRecorderEventsToWorkflow() {
    if (!activeWorkflow) {
      toast.warning('请先创建或打开一个工作流')
      return
    }
    const result = appendRecordedEventsToDefinition(definitionRef.current, recorder.events, new Set(recorder.appliedEventIds))
    if (result.addedCount === 0) {
      toast.warning('没有新的可追加录制事件')
      return
    }
    const before = cloneConfig(definitionRef.current)
    updateDefinition(() => result.definition, { historySnapshot: before, forceHistory: true })
    if (result.lastNodeId) setSelectedNodeId(result.lastNodeId)
    setRecorder(current => ({
      ...current,
      appliedEventIds: Array.from(new Set([...current.appliedEventIds, ...result.appliedEventIds])),
    }))
    setActiveTab('workflows')
    toast.success(`已追加 ${result.addedCount} 个录制节点到画布`)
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
  const designerRunning = actionBusy === 'designer-run' || designerRun?.status === 'running'
  const designerPaused = designerRun?.status === 'paused' && Boolean(designerRun.pauseContext?.currentNodeId)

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
                  <Button size="sm" variant="secondary" onClick={undoDefinitionChange} disabled={definitionHistory.past.length === 0}>
                    撤销
                  </Button>
                  <Button size="sm" variant="secondary" onClick={redoDefinitionChange} disabled={definitionHistory.future.length === 0}>
                    重做
                  </Button>
                  <SearchableSelect
                    className="w-[180px]"
                    value={runProfileId}
                    onChange={setRunProfileId}
                    disabled={sharedLoading.profiles || actionBusy === 'designer-run'}
                    options={runProfileOptions}
                    searchPlaceholder="搜索实例"
                    title="Designer 试运行实例"
                  />
                  <Input
                    className="w-[220px]"
                    value={runTargetUrl}
                    onChange={event => setRunTargetUrl(event.target.value)}
                    placeholder="about:blank 或 https://example.com"
                    disabled={actionBusy === 'designer-run'}
                    title="试运行目标页面"
                  />
                  <Button size="sm" variant="secondary" onClick={() => void runDesignerWorkflow('from-node', selectedNodeId)} loading={actionBusy === 'designer-run'} disabled={!resolvedRunProfileId || !selectedNodeId}>
                    <Play className="h-3.5 w-3.5" />
                    从当前节点
                  </Button>
                  <Button size="sm" variant="secondary" onClick={() => void runDesignerWorkflow()} loading={actionBusy === 'designer-run'} disabled={!resolvedRunProfileId}>
                    <Play className="h-3.5 w-3.5" />
                    试运行
                  </Button>
                  {designerPaused ? (
                    <Button size="sm" variant="secondary" onClick={resumeDesignerRun} disabled={!resolvedRunProfileId || actionBusy === 'designer-run'}>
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
                designerRun={designerRun}
                designerStorage={designerStorage}
                workflowVersions={workflowVersions}
                workflowVersionsLoading={workflowVersionsLoading}
                selectedNode={selectedNode}
                selectedNodeId={selectedNodeId}
                connectSourceId={connectSourceId}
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
                onSaveMeta={saveWorkflow}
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
              />
            ) : null}
            {activeTab === 'packages' ? <PackagesPanel workflowId={activeWorkflow?.workflowId || ''} definition={definition} /> : null}
            {activeTab === 'plans' ? (
              <PlansPanel
                workflowId={activeWorkflow?.workflowId || ''}
                definition={definition}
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
                onRepairSelector={openSelectorRepairFromStep}
              />
            ) : null}
            {activeTab === 'settings' ? <SettingsPanel workflowId={activeWorkflow?.workflowId || ''} profileOptions={runProfileOptions} onSettingsChange={setDesignerSettings} /> : null}
            {activeTab === 'elementSelector' ? (
              <ElementSelectorPanel
                selectedNode={selectedNode}
                selectorState={elementSelector}
                onSelectorStateChange={patch => setElementSelector(current => ({ ...current, ...(typeof patch === 'function' ? patch(current) : patch) }))}
                onDefinitionChange={updateDefinition}
              />
            ) : null}
          </div>
        </section>
      </div>

      <WorkflowCreateModal
        open={workflowModalOpen}
        onClose={() => setWorkflowModalOpen(false)}
        onCreated={handleWorkflowCreated}
      />

      <WorkflowTemplateLibraryModal
        open={templateLibraryOpen}
        definition={definition}
        onClose={() => setTemplateLibraryOpen(false)}
        onApplyTemplate={applyWorkflowTemplate}
        onOpenEcommerceWizard={openEcommerceCaptureWizard}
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
      />

      <WorkflowCleanupModal
        workflow={deleteTarget}
        selectedNodeCount={selectedCanvasNodeIds.length || (selectedNodeId ? 1 : 0)}
        onClose={() => setDeleteTarget(null)}
        onDeleteWorkflow={workflow => void deleteWorkflow(workflow)}
        onDeleteSelectedNodes={deleteSelectedCanvasNodes}
        onResetCanvas={resetActiveWorkflowCanvas}
      />
    </div>
  )
}

function WorkflowsPanel({
  workflows,
  loading,
  activeWorkflow,
  definition,
  designerRun,
  designerStorage,
  workflowVersions,
  workflowVersionsLoading,
  selectedNode,
  selectedNodeId,
  connectSourceId,
  actionBusy,
  onOpenWorkflow,
  onCreate,
  onDuplicate,
  onDelete,
  onApplyEcommerceTemplate,
  onExportWorkflow,
  onExportAllWorkflows,
  onExportDesignerBundle,
  onImportWorkflows,
  onImportDesignerBundle,
  onRefreshWorkflowVersions,
  onSaveWorkflowDraftVersion,
  onPublishWorkflowVersion,
  onRestoreWorkflowVersion,
  onCopyWorkflowVersion,
  onDeleteWorkflowVersion,
  onDefinitionChange,
  onUndo,
  onRedo,
  onSelectNode,
  onSelectedNodeIdsChange,
  onConnectSourceChange,
  onSaveMeta,
  onRunNode,
  workflowImportBusy,
  recorder,
  recorderBusy,
  onStartRecorder,
  onStopRecorder,
  onRefreshRecorder,
  onClearRecorder,
  onAppendRecorderEvents,
  bundleBusy,
}: {
  workflows: ProtoRpaWorkflow[]
  loading: boolean
  activeWorkflow: ProtoRpaWorkflow | null
  definition: WorkflowDefinition
  designerRun: ProtoRpaDesignerRunResult | null
  designerStorage: ProtoRpaDesignerStorageSnapshot | null
  workflowVersions: ProtoRpaDesignerWorkflowVersionItem[]
  workflowVersionsLoading: boolean
  selectedNode: WorkflowNode | null
  selectedNodeId: string
  connectSourceId: string
  actionBusy: string
  onOpenWorkflow: (workflow: ProtoRpaWorkflow) => void
  onCreate: () => void
  onDuplicate: (workflow: ProtoRpaWorkflow) => void
  onDelete: (workflow: ProtoRpaWorkflow) => void
  onApplyEcommerceTemplate: () => void
  onExportWorkflow: (workflow: ProtoRpaWorkflow) => void
  onExportAllWorkflows: () => void
  onExportDesignerBundle: () => void
  onImportWorkflows: (file: File) => Promise<void>
  onImportDesignerBundle: (file: File) => Promise<void>
  onRefreshWorkflowVersions: () => void
  onSaveWorkflowDraftVersion: () => void
  onPublishWorkflowVersion: () => void
  onRestoreWorkflowVersion: (version: ProtoRpaDesignerWorkflowVersionItem) => void
  onCopyWorkflowVersion: (version: ProtoRpaDesignerWorkflowVersionItem) => void
  onDeleteWorkflowVersion: (version: ProtoRpaDesignerWorkflowVersionItem) => void
  onDefinitionChange: DefinitionChangeHandler
  onUndo: () => void
  onRedo: () => void
  onSelectNode: (nodeId: string) => void
  onSelectedNodeIdsChange: (nodeIds: string[]) => void
  onConnectSourceChange: (nodeId: string) => void
  onSaveMeta: (input?: Partial<ProtoRpaWorkflowInput>) => Promise<void>
  onRunNode: (nodeId: string) => void
  workflowImportBusy: boolean
  recorder: RecorderState
  recorderBusy: boolean
  onStartRecorder: () => void
  onStopRecorder: () => void
  onRefreshRecorder: () => void
  onClearRecorder: () => void
  onAppendRecorderEvents: () => void
  bundleBusy: boolean
}) {
  const [inspectorCollapsed, setInspectorCollapsed] = useState(true)
  const workspaceHeightClass = activeWorkflow ? 'h-[calc(100vh-230px)] min-h-[660px]' : 'h-[640px]'

  if (loading) {
    return <EmptyDashboardState icon={<RefreshCw className="h-5 w-5 animate-spin" />} title="正在加载工作流" description="正在读取 SQLite 中的 RPA 工作流目录。" />
  }

  return (
    <div className={['flex min-h-0 flex-col gap-2 overflow-hidden', workspaceHeightClass].join(' ')}>
      {activeWorkflow ? (
        <div className="grid shrink-0 gap-2 xl:grid-cols-2">
          <RecorderWorkflowPanel
            recorder={recorder}
            busy={recorderBusy}
            compact
            onStart={onStartRecorder}
            onStop={onStopRecorder}
            onRefresh={onRefreshRecorder}
            onClear={onClearRecorder}
            onAppend={onAppendRecorderEvents}
          />
          <WorkflowVersionPanel
            versions={workflowVersions}
            loading={workflowVersionsLoading}
            actionBusy={actionBusy}
            compact
            onRefresh={onRefreshWorkflowVersions}
            onSaveDraft={onSaveWorkflowDraftVersion}
            onPublish={onPublishWorkflowVersion}
            onRestore={onRestoreWorkflowVersion}
            onCopy={onCopyWorkflowVersion}
            onDelete={onDeleteWorkflowVersion}
          />
        </div>
      ) : null}
      <div className={[
        'grid min-h-0 flex-1 items-stretch gap-2',
        inspectorCollapsed ? 'lg:grid-cols-[218px_minmax(0,1fr)_64px]' : 'lg:grid-cols-[218px_minmax(0,1fr)_300px]',
      ].join(' ')}>
        <WorkflowListPanel
          workflows={workflows}
          activeWorkflow={activeWorkflow}
          actionBusy={actionBusy}
          onOpenWorkflow={onOpenWorkflow}
          onCreate={onCreate}
          onDuplicate={onDuplicate}
          onDelete={onDelete}
          onApplyEcommerceTemplate={onApplyEcommerceTemplate}
          onExportWorkflow={onExportWorkflow}
          onExportAllWorkflows={onExportAllWorkflows}
          onExportDesignerBundle={onExportDesignerBundle}
          onImportWorkflows={onImportWorkflows}
          onImportDesignerBundle={onImportDesignerBundle}
          importBusy={workflowImportBusy}
          bundleBusy={bundleBusy}
        />
        <DesignerCanvas
          workflow={activeWorkflow}
          definition={definition}
          designerRun={designerRun}
          selectedNodeId={selectedNodeId}
          connectSourceId={connectSourceId}
          onDefinitionChange={onDefinitionChange}
          onUndo={onUndo}
          onRedo={onRedo}
          onSelectNode={onSelectNode}
          onSelectedNodeIdsChange={onSelectedNodeIdsChange}
          onConnectSourceChange={onConnectSourceChange}
          onRunNode={onRunNode}
        />
        {inspectorCollapsed ? (
          <button
            type="button"
            className="group flex h-full min-h-[88px] w-full flex-col items-center justify-start rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] px-1.5 py-2 text-[var(--color-text-muted)] shadow-sm transition-colors hover:border-[var(--color-accent)] hover:text-[var(--color-accent)]"
            onClick={() => setInspectorCollapsed(false)}
            title="展开工作流设置和节点配置"
            aria-label="展开工作流设置和节点配置"
          >
            <span className="flex h-8 w-10 items-center justify-center rounded-md bg-[var(--color-bg-secondary)] transition-colors group-hover:bg-[var(--color-accent-muted)]">
              <ChevronLeft className="h-4 w-4" />
            </span>
            <span className="mt-2 flex h-8 w-full items-center justify-center gap-1 rounded-md text-[var(--color-text-secondary)] transition-colors group-hover:text-[var(--color-accent)]">
              <SlidersHorizontal className="h-4 w-4" />
              <span className="whitespace-nowrap text-[12px] font-semibold leading-none">配置</span>
            </span>
            {selectedNode ? <span className="mt-2 h-2 w-2 rounded-full bg-[var(--color-accent)] shadow-sm" title="已选择节点" /> : null}
          </button>
        ) : (
          <div className="flex h-full min-h-0 min-w-0 flex-col overflow-hidden">
            <div className="mb-2 flex shrink-0 justify-end">
              <Button size="sm" variant="ghost" onClick={() => setInspectorCollapsed(true)} title="折叠工作流设置和节点配置">
                <ChevronRight className="h-3.5 w-3.5" />
                折叠配置
              </Button>
            </div>
            <div className="min-h-0 flex-1 overflow-y-auto overflow-x-hidden pr-1">
              <NodeConfigPanel
                workflow={activeWorkflow}
                definition={definition}
                designerRun={designerRun}
                designerStorage={designerStorage}
                node={selectedNode}
                onSaveMeta={onSaveMeta}
                onDefinitionChange={onDefinitionChange}
                onSelectNode={onSelectNode}
              />
            </div>
          </div>
        )}
      </div>
    </div>
  )
}

function RecorderWorkflowPanel({
  recorder,
  busy,
  compact = false,
  onStart,
  onStop,
  onRefresh,
  onClear,
  onAppend,
}: {
  recorder: RecorderState
  busy: boolean
  compact?: boolean
  onStart: () => void
  onStop: () => void
  onRefresh: () => void
  onClear: () => void
  onAppend: () => void
}) {
  const appliedIds = new Set(recorder.appliedEventIds)
  const appendableEvents = recorder.events.filter((event, index) => !appliedIds.has(recordedEventId(event, index)) && workflowNodeDraftFromRecordedEvent(event))
  const recentEvents = recorder.events.slice(-5).reverse()
  const statusVariant = recorder.active ? 'info' : recorder.restoreRequested ? 'warning' : recorder.events.length > 0 ? 'success' : 'default'
  const statusText = recorder.active ? '录制中' : recorder.restoreRequested ? '待恢复' : recorder.events.length > 0 ? '已停止' : '未录制'
  const hasRecorderDraft = recorder.active || recorder.restoreRequested || recorder.events.length > 0 || recorder.appliedEventIds.length > 0

  return (
    <div className={['rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] px-3', compact ? 'py-2' : 'py-3'].join(' ')}>
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex min-w-0 flex-wrap items-center gap-2">
          <Badge variant={statusVariant} dot={recorder.active || recorder.restoreRequested}>
            {statusText}
          </Badge>
          <span className="text-sm font-medium text-[var(--color-text-primary)]">浏览操作录制</span>
          <span className="text-xs text-[var(--color-text-muted)]">{recorder.events.length} 条事件 / {appendableEvents.length} 个可追加节点</span>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Button size="sm" variant="secondary" onClick={onRefresh} disabled={!recorder.profileId || busy}>
            <RefreshCw className="h-3.5 w-3.5" />
            同步
          </Button>
          <Button size="sm" variant="ghost" onClick={onClear} disabled={!hasRecorderDraft || busy} title="清空当前录制事件和可追加节点">
            <Eraser className="h-3.5 w-3.5" />
            清空录制
          </Button>
          {recorder.active ? (
            <Button size="sm" variant="danger" onClick={onStop} loading={busy}>
              {!busy ? <Square className="h-3.5 w-3.5" /> : null}
              停止录制
            </Button>
          ) : (
            <Button size="sm" variant="secondary" onClick={onStart} loading={busy}>
              {!busy ? <CircleDot className="h-3.5 w-3.5" /> : null}
              {recorder.restoreRequested ? '恢复录制' : '开始录制'}
            </Button>
          )}
          <Button size="sm" onClick={onAppend} disabled={appendableEvents.length === 0}>
            <Plus className="h-3.5 w-3.5" />
            追加到画布
          </Button>
        </div>
      </div>
      {!compact && recentEvents.length > 0 ? (
        <div className="mt-3 grid gap-2 lg:grid-cols-5">
          {recentEvents.map((event, index) => (
            <div key={event.id || `${event.type}-${index}`} className="min-w-0 rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] px-2 py-2">
              <div className="flex items-center justify-between gap-2">
                <span className="truncate text-xs font-medium text-[var(--color-text-primary)]">{recorderEventTypeText(event.type)}</span>
                <Badge variant={workflowNodeDraftFromRecordedEvent(event) ? 'success' : 'default'} size="sm">
                  {workflowNodeDraftFromRecordedEvent(event) ? '可追加' : '记录'}
                </Badge>
              </div>
              <div className="mt-1 truncate text-[11px] text-[var(--color-text-muted)]" title={event.text || event.selector || event.url}>
                {event.text || event.selector || event.url || '-'}
              </div>
              <div className="mt-1 truncate text-[10px] text-[var(--color-text-muted)]" title={event.targetUrl || event.url}>
                {recorderEventTargetText(event)}
              </div>
            </div>
          ))}
        </div>
      ) : null}
    </div>
  )
}

function WorkflowVersionPanel({
  versions,
  loading,
  actionBusy,
  compact = false,
  onRefresh,
  onSaveDraft,
  onPublish,
  onRestore,
  onCopy,
  onDelete,
}: {
  versions: ProtoRpaDesignerWorkflowVersionItem[]
  loading: boolean
  actionBusy: string
  compact?: boolean
  onRefresh: () => void
  onSaveDraft: () => void
  onPublish: () => void
  onRestore: (version: ProtoRpaDesignerWorkflowVersionItem) => void
  onCopy: (version: ProtoRpaDesignerWorkflowVersionItem) => void
  onDelete: (version: ProtoRpaDesignerWorkflowVersionItem) => void
}) {
  const recentVersions = versions.slice(0, 4)

  return (
    <div className={['rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] px-3', compact ? 'py-2' : 'py-3'].join(' ')}>
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex min-w-0 flex-wrap items-center gap-2">
          <Badge variant={versions.some(item => item.status === 'published') ? 'success' : versions.length > 0 ? 'info' : 'default'} dot={loading}>
            {loading ? '读取中' : `${versions.length} 个版本`}
          </Badge>
          <span className="text-sm font-medium text-[var(--color-text-primary)]">工作流版本</span>
          <span className="text-xs text-[var(--color-text-muted)]">草稿 / 发布 / 回滚快照</span>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Button size="sm" variant="secondary" onClick={onRefresh} loading={loading}>
            {!loading ? <RefreshCw className="h-3.5 w-3.5" /> : null}
            刷新
          </Button>
          <Button size="sm" variant="secondary" onClick={onSaveDraft} loading={actionBusy === 'workflow-version:draft'}>
            {actionBusy !== 'workflow-version:draft' ? <History className="h-3.5 w-3.5" /> : null}
            保存草稿
          </Button>
          <Button size="sm" onClick={onPublish} loading={actionBusy === 'workflow-version:publish'}>
            {actionBusy !== 'workflow-version:publish' ? <CheckCircle2 className="h-3.5 w-3.5" /> : null}
            发布版本
          </Button>
        </div>
      </div>

      {!compact && recentVersions.length > 0 ? (
        <div className="mt-3 grid gap-2 xl:grid-cols-2 2xl:grid-cols-4">
          {recentVersions.map(version => (
            <div key={version.versionId} className="min-w-0 rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] px-2.5 py-2">
              <div className="flex items-start justify-between gap-2">
                <div className="min-w-0">
                  <div className="flex items-center gap-1.5">
                    <Badge size="sm" variant={designerWorkflowVersionBadgeVariant(version.status)}>
                      {designerWorkflowVersionStatusText(version.status)}
                    </Badge>
                    <span className="text-[11px] text-[var(--color-text-muted)]">v{version.versionNo}</span>
                  </div>
                  <div className="mt-1 truncate text-xs font-medium text-[var(--color-text-primary)]" title={version.name}>
                    {version.name || `版本 v${version.versionNo}`}
                  </div>
                </div>
                <button
                  type="button"
                  className="flex h-6 w-6 shrink-0 items-center justify-center rounded-md text-[var(--color-text-muted)] hover:bg-[var(--color-bg-muted)] hover:text-[var(--color-text-primary)]"
                  title={[
                    `版本 ID: ${version.versionId}`,
                    `备注: ${version.remark || '-'}`,
                    `节点: ${version.nodeCount}`,
                    `连线: ${version.edgeCount}`,
                    `创建时间: ${formatDesignerDateTime(version.createdAt)}`,
                  ].join('\n')}
                >
                  <Eye className="h-3.5 w-3.5" />
                </button>
              </div>
              <div className="mt-1 text-[11px] text-[var(--color-text-muted)]">
                {formatDesignerDateTime(version.createdAt)} / {version.nodeCount} 节点 / {version.edgeCount} 连线
              </div>
              <div className="mt-2 flex flex-wrap items-center gap-1">
                <Button size="sm" variant="ghost" className="px-1.5" onClick={() => onRestore(version)} loading={actionBusy === `workflow-version:restore:${version.versionId}`}>
                  {actionBusy !== `workflow-version:restore:${version.versionId}` ? <RotateCw className="h-3.5 w-3.5" /> : null}
                  回滚
                </Button>
                <Button size="sm" variant="ghost" className="px-1.5" onClick={() => onCopy(version)} loading={actionBusy === `workflow-version:copy:${version.versionId}`}>
                  {actionBusy !== `workflow-version:copy:${version.versionId}` ? <Copy className="h-3.5 w-3.5" /> : null}
                  复制
                </Button>
                <Button size="sm" variant="ghost" className="px-1.5 text-red-500 hover:text-red-600" onClick={() => onDelete(version)} loading={actionBusy === `workflow-version:delete:${version.versionId}`}>
                  {actionBusy !== `workflow-version:delete:${version.versionId}` ? <Trash2 className="h-3.5 w-3.5" /> : null}
                  删除
                </Button>
              </div>
            </div>
          ))}
        </div>
      ) : !compact ? (
        <div className="mt-3 rounded-md border border-dashed border-[var(--color-border-muted)] px-3 py-3 text-xs text-[var(--color-text-muted)]">
          暂无版本快照。可先保存草稿版本，确认流程稳定后再发布版本。
        </div>
      ) : null}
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
  onApplyEcommerceTemplate,
  onExportWorkflow,
  onExportAllWorkflows,
  onExportDesignerBundle,
  onImportWorkflows,
  onImportDesignerBundle,
  importBusy,
  bundleBusy,
}: {
  workflows: ProtoRpaWorkflow[]
  activeWorkflow: ProtoRpaWorkflow | null
  actionBusy: string
  onOpenWorkflow: (workflow: ProtoRpaWorkflow) => void
  onCreate: () => void
  onDuplicate: (workflow: ProtoRpaWorkflow) => void
  onDelete: (workflow: ProtoRpaWorkflow) => void
  onApplyEcommerceTemplate: () => void
  onExportWorkflow: (workflow: ProtoRpaWorkflow) => void
  onExportAllWorkflows: () => void
  onExportDesignerBundle: () => void
  onImportWorkflows: (file: File) => Promise<void>
  onImportDesignerBundle: (file: File) => Promise<void>
  importBusy: boolean
  bundleBusy: boolean
}) {
  const workflowImportInputRef = useRef<HTMLInputElement | null>(null)
  const bundleImportInputRef = useRef<HTMLInputElement | null>(null)
  const [transferModalOpen, setTransferModalOpen] = useState(false)
  const [detailWorkflow, setDetailWorkflow] = useState<ProtoRpaWorkflow | null>(null)

  async function handleWorkflowImport(event: ReactChangeEvent<HTMLInputElement>) {
    const file = event.target.files?.[0]
    event.target.value = ''
    if (!file) return
    await onImportWorkflows(file)
    setTransferModalOpen(false)
  }

  async function handleBundleImport(event: ReactChangeEvent<HTMLInputElement>) {
    const file = event.target.files?.[0]
    event.target.value = ''
    if (!file) return
    await onImportDesignerBundle(file)
    setTransferModalOpen(false)
  }

  const transferModal = (
    <WorkflowTransferModal
      open={transferModalOpen}
      hasWorkflows={workflows.length > 0}
      importBusy={importBusy}
      bundleBusy={bundleBusy}
      onClose={() => setTransferModalOpen(false)}
      onExportAllWorkflows={() => {
        onExportAllWorkflows()
        setTransferModalOpen(false)
      }}
      onExportDesignerBundle={() => {
        onExportDesignerBundle()
        setTransferModalOpen(false)
      }}
      onImportWorkflows={() => workflowImportInputRef.current?.click()}
      onImportDesignerBundle={() => bundleImportInputRef.current?.click()}
    />
  )

  if (workflows.length === 0) {
    return (
      <>
        <div className="rounded-lg border border-dashed border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] p-5">
          <EmptyDashboardState icon={<Workflow className="h-5 w-5" />} title="暂无工作流" description="创建一个工作流后即可进入画布。" />
          <input
            ref={workflowImportInputRef}
            type="file"
            accept="application/json,.json"
            className="hidden"
            onChange={event => void handleWorkflowImport(event)}
          />
          <input
            ref={bundleImportInputRef}
            type="file"
            accept="application/json,.json"
            className="hidden"
            onChange={event => void handleBundleImport(event)}
          />
          <div className="mt-4 grid gap-2">
            <Button className="w-full" onClick={onCreate}>
              <Plus className="h-4 w-4" />
              新建工作流
            </Button>
            <Button className="w-full" variant="secondary" onClick={() => setTransferModalOpen(true)} loading={importBusy || bundleBusy}>
              {!(importBusy || bundleBusy) ? <ArrowLeftRight className="h-4 w-4" /> : null}
              导入与导出
            </Button>
          </div>
        </div>
        {transferModal}
      </>
    )
  }

  return (
    <div className="flex h-full min-h-0 min-w-0 flex-col overflow-hidden rounded-lg border border-[var(--color-border-muted)]">
      <input
        ref={workflowImportInputRef}
        type="file"
        accept="application/json,.json"
        className="hidden"
        onChange={event => void handleWorkflowImport(event)}
      />
      <input
        ref={bundleImportInputRef}
        type="file"
        accept="application/json,.json"
        className="hidden"
        onChange={event => void handleBundleImport(event)}
      />
      <div className="grid shrink-0 gap-1.5 border-b border-[var(--color-border-muted)] px-3 py-2">
        <div className="min-w-0">
          <div className="whitespace-nowrap text-[13px] font-semibold leading-5 text-[var(--color-text-primary)]">工作流目录</div>
          <div className="text-[11px] leading-4 text-[var(--color-text-muted)]">{workflows.length} 个 workflow</div>
        </div>
        <div className="grid grid-cols-3 gap-0.5">
          <Button size="sm" variant="ghost" className="h-6 min-w-0 px-1.5 text-[11px]" onClick={() => setTransferModalOpen(true)} loading={importBusy || bundleBusy}>
            {!(importBusy || bundleBusy) ? <ArrowLeftRight className="h-3.5 w-3.5" /> : null}
            导入导出
          </Button>
          <Button
            size="sm"
            variant="ghost"
            className="h-6 min-w-0 px-1.5 text-[11px]"
            onClick={onApplyEcommerceTemplate}
            disabled={!activeWorkflow}
            title={activeWorkflow ? '打开 RPA 模板库' : '请先打开一个工作流'}
          >
            <Sparkles className="h-3.5 w-3.5" />
            模板
          </Button>
          <Button size="sm" variant="ghost" className="h-6 min-w-0 px-1.5 text-[11px]" onClick={onCreate}>
            <Plus className="h-3.5 w-3.5" />
            新建
          </Button>
        </div>
      </div>
      <div className="min-h-0 flex-1 overflow-y-auto overflow-x-hidden p-2">
        {workflows.map(workflow => {
          const active = activeWorkflow?.workflowId === workflow.workflowId
          return (
            <div
              key={workflow.workflowId}
              className={[
                'mb-1 min-w-0 rounded-lg border px-2 py-1.5 transition-colors',
                active
                  ? 'border-[var(--color-accent)] bg-[var(--color-accent-muted)]'
                  : 'border-[var(--color-border-muted)] hover:bg-[var(--color-bg-muted)]',
              ].join(' ')}
            >
              <div className="flex items-center gap-2">
                <button type="button" className="min-w-0 flex-1 text-left" onClick={() => onOpenWorkflow(workflow)}>
                  <span className="block truncate text-[13px] font-semibold leading-5 text-[var(--color-text-primary)]" title={workflow.name}>{workflow.name}</span>
                  <span className="block truncate text-[10px] leading-4 text-[var(--color-text-muted)]">{formatDesignerDateTime(workflow.updatedAt)}</span>
                </button>
                <button
                  type="button"
                  className="flex h-7 w-7 shrink-0 items-center justify-center rounded-md text-[var(--color-text-muted)] transition-colors hover:bg-[var(--color-bg-surface)] hover:text-[var(--color-text-primary)]"
                  title="查看工作流详情"
                  aria-label={`查看 ${workflow.name} 的工作流详情`}
                  onClick={() => setDetailWorkflow(workflow)}
                >
                  <Eye className="h-3.5 w-3.5" />
                </button>
              </div>
              <div className="mt-0.5 flex items-center justify-start gap-px">
                <button
                  type="button"
                  className="flex h-5 w-5 items-center justify-center rounded text-[var(--color-text-muted)] transition-colors hover:bg-[var(--color-bg-surface)] hover:text-[var(--color-text-primary)]"
                  onClick={() => onOpenWorkflow(workflow)}
                  title="打开"
                  aria-label={`打开 ${workflow.name}`}
                >
                  <Pencil className="h-3 w-3" />
                </button>
                <button
                  type="button"
                  className="flex h-5 w-5 items-center justify-center rounded text-[var(--color-text-muted)] transition-colors hover:bg-[var(--color-bg-surface)] hover:text-[var(--color-text-primary)] disabled:cursor-not-allowed disabled:opacity-50"
                  onClick={() => onDuplicate(workflow)}
                  disabled={actionBusy === `duplicate:${workflow.workflowId}`}
                  title="复制"
                  aria-label={`复制 ${workflow.name}`}
                >
                  {actionBusy !== `duplicate:${workflow.workflowId}` ? <Copy className="h-3 w-3" /> : <RefreshCw className="h-3 w-3 animate-spin" />}
                </button>
                <button
                  type="button"
                  className="flex h-5 w-5 items-center justify-center rounded text-[var(--color-text-muted)] transition-colors hover:bg-[var(--color-bg-surface)] hover:text-[var(--color-text-primary)]"
                  onClick={() => onExportWorkflow(workflow)}
                  title="导出 Trace 工作流"
                  aria-label={`导出 ${workflow.name}`}
                >
                  <Download className="h-3 w-3" />
                </button>
                <button
                  type="button"
                  className="flex h-5 w-5 items-center justify-center rounded text-red-500 transition-colors hover:bg-red-50 hover:text-red-600"
                  onClick={() => onDelete(workflow)}
                  title="删除"
                  aria-label={`删除 ${workflow.name}`}
                >
                  <Eraser className="h-3 w-3" />
                </button>
              </div>
            </div>
          )
        })}
      </div>
      {transferModal}
      <WorkflowDetailModal workflow={detailWorkflow} onClose={() => setDetailWorkflow(null)} />
    </div>
  )
}

function WorkflowDetailModal({ workflow, onClose }: { workflow: ProtoRpaWorkflow | null; onClose: () => void }) {
  const definition = useMemo(() => workflow ? parseWorkflowDefinition(workflow.definitionJson) : createStarterDefinition(), [workflow])

  return (
    <Modal
      open={Boolean(workflow)}
      onClose={onClose}
      title="工作流详情"
      width="620px"
      footer={<Button variant="secondary" onClick={onClose}>关闭</Button>}
    >
      {workflow ? (
        <div className="space-y-4">
          <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] p-3">
            <div className="truncate text-base font-semibold text-[var(--color-text-primary)]" title={workflow.name}>{workflow.name}</div>
            <div className="mt-1 text-sm text-[var(--color-text-muted)]">{workflow.remark || '暂无备注'}</div>
          </div>

          <div className="grid gap-2 sm:grid-cols-2">
            <WorkflowDetailField label="工作流 ID" value={workflow.workflowId} mono />
            <WorkflowDetailField label="定义大小" value={formatStorageBytes(workflow.definitionJson.length)} />
            <WorkflowDetailField label="创建时间" value={formatDesignerDateTime(workflow.createdAt)} />
            <WorkflowDetailField label="更新时间" value={formatDesignerDateTime(workflow.updatedAt)} />
            <WorkflowDetailField label="节点数量" value={`${definition.nodes.length} 个`} />
            <WorkflowDetailField label="连线数量" value={`${definition.edges.length} 条`} />
            <WorkflowDetailField label="变量数量" value={`${Object.keys(definition.variables || {}).length} 个`} />
            <WorkflowDetailField label="设置项" value={`${Object.keys(definition.settings || {}).length} 个`} />
          </div>

          <div className="rounded-lg border border-[var(--color-border-muted)] p-3">
            <div className="text-sm font-semibold text-[var(--color-text-primary)]">节点概览</div>
            {definition.nodes.length > 0 ? (
              <div className="mt-2 grid max-h-[220px] gap-1.5 overflow-y-auto overflow-x-hidden pr-1">
                {definition.nodes.map(node => (
                  <div key={node.id} className="flex min-w-0 items-center justify-between gap-3 rounded-md bg-[var(--color-bg-secondary)] px-2 py-1.5 text-xs">
                    <span className="min-w-0 truncate text-[var(--color-text-primary)]" title={node.label}>{node.label}</span>
                    <span className="shrink-0 font-mono text-[10px] text-[var(--color-text-muted)]">{node.type}</span>
                  </div>
                ))}
              </div>
            ) : (
              <div className="mt-2 text-xs text-[var(--color-text-muted)]">暂无节点</div>
            )}
          </div>
        </div>
      ) : null}
    </Modal>
  )
}

function WorkflowDetailField({ label, value, mono }: { label: string; value: string; mono?: boolean }) {
  return (
    <div className="min-w-0 rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] px-3 py-2">
      <div className="text-[11px] text-[var(--color-text-muted)]">{label}</div>
      <div className={['mt-1 truncate text-sm text-[var(--color-text-primary)]', mono ? 'font-mono text-xs' : ''].join(' ')} title={value}>
        {value || '-'}
      </div>
    </div>
  )
}

function ecommerceWizardLatestSelectorResult(result: ProtoRpaElementSelectorResult | null, history: ProtoRpaElementSelectorResult[]): ProtoRpaElementSelectorResult | null {
  const hasSelector = (item: ProtoRpaElementSelectorResult | null | undefined) => Boolean(item && (item.cssSelector || item.xpath || stringFromUnknown(item.listData?.itemSelector)))
  if (hasSelector(result)) return result
  return history.find(item => hasSelector(item)) || null
}

function ecommerceWizardSelectorValueForField(key: keyof EcommerceCaptureWizardConfig, result: ProtoRpaElementSelectorResult | null): string {
  if (!result) return ''
  const listData = recordFromUnknown(result.listData)
  const itemSelector = stringFromUnknown(listData.itemSelector)
  const relativeSelector = stringFromUnknown(listData.relativeSelector)
  const cssSelector = stringFromUnknown(result.cssSelector) || stringFromUnknown((result.selectorCandidates || []).find(candidate => candidate.kind === 'cssSelector')?.selector)
  if (key === 'listItemSelector') return itemSelector || cssSelector
  if (['detailLinkSelector', 'listTitleSelector', 'listPriceSelector', 'listSalesSelector'].includes(key)) {
    return relativeSelector || cssSelector
  }
  return cssSelector || stringFromUnknown(result.xpath)
}

function WorkflowTemplateLibraryModal({
  open,
  definition,
  onClose,
  onApplyTemplate,
  onOpenEcommerceWizard,
}: {
  open: boolean
  definition: WorkflowDefinition
  onClose: () => void
  onApplyTemplate: (template: DesignerWorkflowTemplateItem) => void
  onOpenEcommerceWizard: () => void
}) {
  const previews = useMemo(() => {
    const entries = designerWorkflowTemplates.map(template => {
      const definition = template.kind === 'wizard'
        ? createEcommerceCaptureTemplateDefinition()
        : template.createDefinition?.()
      return [template.key, definition] as const
    })
    return Object.fromEntries(entries) as Record<string, WorkflowDefinition | undefined>
  }, [])
  const validationReport = useMemo(() => createEcommerceWorkflowValidationReport(definition), [definition])

  return (
    <Modal
      open={open}
      onClose={onClose}
      title="RPA 模板库"
      width="920px"
      footer={(
        <div className="flex w-full flex-wrap items-center justify-between gap-2">
          <Button variant="secondary" onClick={downloadRpaDesignerNodeSchemaManifest}>
            <Download className="h-4 w-4" />
            导出节点 Schema JSON
          </Button>
          <Button variant="secondary" onClick={onClose}>关闭</Button>
        </div>
      )}
    >
      <div className="space-y-4">
        <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] px-3 py-2 text-xs leading-5 text-[var(--color-text-muted)]">
          选择一个模板会生成可编辑的画布骨架。电商列表到详情采集保留结构化向导，其它模板会直接应用到当前工作流草稿。节点 Schema JSON 可供后续知识库和对话生成工作流复用。
        </div>
        <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3">
          <div className="flex flex-wrap items-start justify-between gap-3">
            <div className="min-w-0">
              <div className="flex flex-wrap items-center gap-2">
                <div className="text-sm font-semibold text-[var(--color-text-primary)]">当前工作流电商采集自检</div>
                <Badge variant={ecommerceValidationBadgeVariant(validationReport.status)}>{ecommerceValidationStatusText(validationReport.status)}</Badge>
              </div>
              <div className="mt-1 text-xs leading-5 text-[var(--color-text-muted)]">{validationReport.summary}</div>
            </div>
            <div className="text-[11px] text-[var(--color-text-muted)]">
              {validationReport.checks.filter(check => check.status === 'pass').length}/{validationReport.checks.length} 项通过
            </div>
          </div>
          <div className="mt-3 grid gap-2 md:grid-cols-2">
            {validationReport.checks.map(check => (
              <div key={check.id} className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] px-2 py-2">
                <div className="flex items-center gap-2">
                  <Badge variant={ecommerceValidationBadgeVariant(check.status)}>{ecommerceValidationStatusText(check.status)}</Badge>
                  <span className="min-w-0 truncate text-xs font-medium text-[var(--color-text-primary)]" title={check.title}>{check.title}</span>
                </div>
                <div className="mt-1 text-[11px] leading-5 text-[var(--color-text-secondary)]">{check.description}</div>
                {check.status !== 'pass' ? <div className="mt-1 text-[11px] leading-5 text-[var(--color-text-muted)]">{check.action}</div> : null}
              </div>
            ))}
          </div>
        </div>
        <div className="grid gap-3 md:grid-cols-2">
          {designerWorkflowTemplates.map(template => {
            const Icon = template.icon
            const preview = previews[template.key]
            return (
              <div key={template.key} className="flex min-h-[190px] flex-col rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3">
                <div className="flex items-start gap-3">
                  <div className="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg bg-[var(--color-bg-secondary)] text-[var(--color-accent)]">
                    <Icon className="h-4 w-4" />
                  </div>
                  <div className="min-w-0 flex-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <div className="min-w-0 truncate text-sm font-semibold text-[var(--color-text-primary)]" title={template.title}>{template.title}</div>
                      <Badge variant={template.kind === 'wizard' ? 'success' : 'default'}>{template.kind === 'wizard' ? '向导' : '模板'}</Badge>
                    </div>
                    <div className="mt-1 text-[11px] text-[var(--color-text-muted)]">{template.category}</div>
                  </div>
                </div>
                <p className="mt-3 line-clamp-3 text-xs leading-5 text-[var(--color-text-secondary)]">{template.description}</p>
                <div className="mt-3 flex flex-wrap gap-1.5">
                  {template.tags.map(tag => (
                    <span key={tag} className="rounded-md border border-[var(--color-border-muted)] px-1.5 py-0.5 text-[10px] text-[var(--color-text-muted)]">{tag}</span>
                  ))}
                </div>
                <div className="mt-auto flex flex-wrap items-center justify-between gap-2 pt-3">
                  <div className="text-[11px] text-[var(--color-text-muted)]">
                    {preview ? `${preview.nodes.length} 个节点 / ${preview.edges.length} 条连线` : '待接入生成器'}
                  </div>
                  {template.kind === 'wizard' ? (
                    <Button size="sm" onClick={onOpenEcommerceWizard}>
                      <Sparkles className="h-3.5 w-3.5" />
                      打开向导
                    </Button>
                  ) : (
                    <Button size="sm" onClick={() => onApplyTemplate(template)} disabled={!template.createDefinition}>
                      <Workflow className="h-3.5 w-3.5" />
                      应用模板
                    </Button>
                  )}
                </div>
              </div>
            )
          })}
        </div>
      </div>
    </Modal>
  )
}

function EcommerceCaptureWizardModal({
  open,
  onClose,
  selectorResult,
  selectorHistory,
  pendingPickRequest,
  onOpenElementSelector,
  onPickField,
  onPickApplied,
  onGenerate,
}: {
  open: boolean
  onClose: () => void
  selectorResult: ProtoRpaElementSelectorResult | null
  selectorHistory: ProtoRpaElementSelectorResult[]
  pendingPickRequest: EcommerceCaptureWizardPickRequest | null
  onOpenElementSelector: () => void
  onPickField: (fieldKey: keyof EcommerceCaptureWizardConfig, label: string) => void
  onPickApplied: (request: EcommerceCaptureWizardPickRequest, selectorValue: string) => void
  onGenerate: (config: EcommerceCaptureWizardConfig) => void
}) {
  const [stepIndex, setStepIndex] = useState(0)
  const [config, setConfig] = useState<EcommerceCaptureWizardConfig>(() => createDefaultEcommerceCaptureWizardConfig())
  const appliedPickRequestRef = useRef('')
  const normalized = useMemo(() => normalizeEcommerceCaptureWizardConfig(config), [config])
  const previewDefinition = useMemo(() => createEcommerceCaptureTemplateDefinition(normalized), [normalized])
  const latestSelector = useMemo(() => ecommerceWizardLatestSelectorResult(selectorResult, selectorHistory), [selectorResult, selectorHistory])
  const steps = [
    { title: '列表页', description: '设置列表页匹配、滚动和对象池' },
    { title: '列表字段', description: '配置列表项、标题、价格、销量和详情链接' },
    { title: '详情与规格', description: '配置详情字段和颜色尺寸价格联动' },
    { title: '导出预览', description: '确认生成的节点链路和导出格式' },
  ]
  const currentStep = steps[stepIndex]

  function patchConfig(key: keyof EcommerceCaptureWizardConfig, value: string | number) {
    setConfig(current => ({ ...current, [key]: value }))
  }

  useEffect(() => {
    if (!pendingPickRequest || appliedPickRequestRef.current === pendingPickRequest.id) return
    if (!selectorResult?.picked) return
    const selectorValue = ecommerceWizardSelectorValueForField(pendingPickRequest.fieldKey, selectorResult)
    if (selectorValue) {
      patchConfig(pendingPickRequest.fieldKey, selectorValue)
    }
    appliedPickRequestRef.current = pendingPickRequest.id
    onPickApplied(pendingPickRequest, selectorValue)
  }, [onPickApplied, pendingPickRequest, selectorResult])

  function numberValue(value: unknown): number {
    const next = Number(value)
    return Number.isFinite(next) ? next : 0
  }

  function selectorField(label: string, key: keyof EcommerceCaptureWizardConfig, placeholder = '') {
    const selectorValue = ecommerceWizardSelectorValueForField(key, latestSelector)
    return (
      <FormItem label={label}>
        <div className="space-y-2">
          <Textarea
            rows={2}
            value={configToText(config[key])}
            placeholder={placeholder}
            onChange={event => patchConfig(key, event.target.value)}
          />
          <div className="flex flex-wrap items-center gap-2">
            <Button
              type="button"
              size="sm"
              variant="ghost"
              className="h-7 px-2 text-[11px]"
              disabled={!selectorValue}
              onClick={() => patchConfig(key, selectorValue)}
              title={selectorValue || '暂无最近拾取结果'}
            >
              <MousePointer2 className="h-3.5 w-3.5" />
              使用最近拾取
            </Button>
            <Button
              type="button"
              size="sm"
              variant="ghost"
              className="h-7 px-2 text-[11px]"
              onClick={() => onPickField(key, label)}
            >
              <Eye className="h-3.5 w-3.5" />
              拾取并回填
            </Button>
          </div>
        </div>
      </FormItem>
    )
  }

  function textField(label: string, key: keyof EcommerceCaptureWizardConfig, placeholder = '') {
    return (
      <FormItem label={label}>
        <Input
          value={configToText(config[key])}
          placeholder={placeholder}
          onChange={event => patchConfig(key, event.target.value)}
        />
      </FormItem>
    )
  }

  function numberField(label: string, key: keyof EcommerceCaptureWizardConfig, min = 0) {
    return (
      <FormItem label={label}>
        <Input
          type="number"
          min={min}
          value={String(config[key])}
          onChange={event => patchConfig(key, numberValue(event.target.value))}
        />
      </FormItem>
    )
  }

  return (
    <Modal
      open={open}
      onClose={onClose}
      title="电商采集向导"
      width="900px"
      footer={(
        <div className="flex w-full flex-wrap items-center justify-between gap-2">
          <Button variant="ghost" onClick={() => setConfig(createDefaultEcommerceCaptureWizardConfig())}>
            <RotateCw className="h-4 w-4" />
            重置默认
          </Button>
          <div className="flex flex-wrap items-center gap-2">
            <Button variant="secondary" onClick={onClose}>取消</Button>
            <Button variant="secondary" onClick={() => setStepIndex(index => Math.max(0, index - 1))} disabled={stepIndex === 0}>
              <ChevronLeft className="h-4 w-4" />
              上一步
            </Button>
            {stepIndex < steps.length - 1 ? (
              <Button onClick={() => setStepIndex(index => Math.min(steps.length - 1, index + 1))}>
                下一步
                <ChevronRight className="h-4 w-4" />
              </Button>
            ) : (
              <Button onClick={() => onGenerate(normalized)}>
                <Sparkles className="h-4 w-4" />
                生成画布
              </Button>
            )}
          </div>
        </div>
      )}
    >
      <div className="max-h-[70vh] overflow-y-auto pr-1">
        <div className="mb-4 grid gap-2 md:grid-cols-4">
          {steps.map((step, index) => (
            <button
              key={step.title}
              type="button"
              className={[
                'rounded-lg border px-3 py-2 text-left transition-colors',
                index === stepIndex
                  ? 'border-[var(--color-accent)] bg-[var(--color-accent-muted)]'
                  : 'border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] hover:bg-[var(--color-bg-muted)]',
              ].join(' ')}
              onClick={() => setStepIndex(index)}
            >
              <div className="flex items-center gap-2 text-sm font-semibold text-[var(--color-text-primary)]">
                <span className="flex h-5 w-5 items-center justify-center rounded-full bg-[var(--color-bg-surface)] text-[11px]">{index + 1}</span>
                {step.title}
              </div>
              <div className="mt-1 line-clamp-2 text-[11px] leading-4 text-[var(--color-text-muted)]">{step.description}</div>
            </button>
          ))}
        </div>

        <div className="mb-4 rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] px-3 py-2">
          <div className="flex flex-wrap items-start justify-between gap-3">
            <div className="min-w-0">
              <div className="text-sm font-semibold text-[var(--color-text-primary)]">{currentStep.title}</div>
              <div className="mt-1 text-xs text-[var(--color-text-muted)]">{currentStep.description}</div>
            </div>
            {latestSelector ? (
              <Badge variant="success">最近拾取可用</Badge>
            ) : (
              <Button size="sm" variant="secondary" onClick={onOpenElementSelector}>
                <MousePointer2 className="h-3.5 w-3.5" />
                去元素选择器拾取
              </Button>
            )}
          </div>
          {pendingPickRequest ? (
            <div className="mt-2 rounded-md border border-[var(--color-accent)] bg-[var(--color-accent-muted)] px-2 py-1.5 text-[11px] text-[var(--color-text-secondary)]">
              正在等待拾取「{pendingPickRequest.label}」，拾取完成后会自动写入对应字段。
            </div>
          ) : null}
          {latestSelector ? (
            <div className="mt-2 rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] px-2 py-1.5 text-[11px] leading-5">
              <div className="flex min-w-0 flex-wrap items-center gap-2">
                <span className="font-medium text-[var(--color-text-secondary)]">{latestSelector.tagName || 'element'}</span>
                <span className="min-w-0 truncate text-[var(--color-text-muted)]" title={latestSelector.text || latestSelector.cssSelector}>
                  {latestSelector.text || latestSelector.cssSelector || latestSelector.xpath}
                </span>
              </div>
              <div className="mt-1 truncate font-mono text-[var(--color-text-muted)]" title={ecommerceWizardSelectorValueForField('listItemSelector', latestSelector)}>
                {ecommerceWizardSelectorValueForField('listItemSelector', latestSelector) || '-'}
              </div>
            </div>
          ) : null}
        </div>

        {stepIndex === 0 ? (
          <div className="grid gap-3 md:grid-cols-2">
            {textField('列表页匹配 URL', 'listMatchPattern', '*://s.taobao.com/*')}
            {textField('对象池 ID', 'poolId', 'taobaoItems')}
            {numberField('滚动补充次数', 'scrollRepeat', 1)}
            {numberField('每次纵向滚动增量', 'scrollY', 0)}
            {numberField('滚动后等待毫秒', 'scrollWait', 0)}
            <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] px-3 py-2 text-xs leading-5 text-[var(--color-text-muted)] md:col-span-2">
              生成后，`repeat-task` 会按滚动次数控制 `element-scroll`，每轮滚动后联动“采集列表字段”和“补充详情对象池”。
            </div>
          </div>
        ) : null}

        {stepIndex === 1 ? (
          <div className="grid gap-3 md:grid-cols-2">
            {selectorField('列表项选择器', 'listItemSelector', '.rpa-list-item')}
            {selectorField('详情链接/点击目标选择器', 'detailLinkSelector', 'a[href*="item.taobao.com"]')}
            {selectorField('列表商品名选择器', 'listTitleSelector', 'a[href*="item.taobao.com"]')}
            {selectorField('列表价格选择器', 'listPriceSelector', '[class*="price"], .price')}
            {selectorField('销量选择器', 'listSalesSelector', '[class*="sales"], [class*="deal"]')}
            <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] px-3 py-2 text-xs leading-5 text-[var(--color-text-muted)] md:col-span-2">
              这些字段会写入 `get-text` 的列表采集配置，同时详情链接会写入点击对象池，供后续循环点击详情页。
            </div>
          </div>
        ) : null}

        {stepIndex === 2 ? (
          <div className="grid gap-3 md:grid-cols-2">
            {selectorField('详情店铺名选择器', 'detailShopSelector', '.shop-name, [class*="shop"]')}
            {selectorField('详情商品名选择器', 'detailTitleSelector', 'h1, [class*="title"]')}
            {selectorField('基础价格选择器', 'detailPriceSelector', '[class*="price"], .price')}
            {selectorField('分类/面包屑选择器', 'detailCategorySelector', '[class*="category"], [class*="crumb"]')}
            {selectorField('颜色分类选项选择器', 'skuColorOptionSelector', '[class*="sku"] [title]')}
            {selectorField('尺寸选项选择器', 'skuSizeOptionSelector', '[class*="sku"] [title]')}
            {textField('规格取值属性', 'skuValueAttribute', 'title')}
            {selectorField('不可选规格选择器', 'skuDisabledSelector', '.disabled, [aria-disabled="true"]')}
            {selectorField('规格价格选择器', 'skuPriceSelector', '[class*="price"], .price')}
            {selectorField('库存选择器', 'skuStockSelector', '[class*="stock"], [class*="quantity"]')}
          </div>
        ) : null}

        {stepIndex === 3 ? (
          <div className="space-y-4">
            <div className="grid gap-3 md:grid-cols-2">
              {textField('导出文件名', 'exportName', 'taobao-detail-results')}
              <FormItem label="导出格式">
                <Select
                  value={config.exportType}
                  options={dataExportOptions}
                  onChange={event => patchConfig('exportType', event.target.value)}
                />
              </FormItem>
            </div>
            <div className="grid gap-3 md:grid-cols-3">
              <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] px-3 py-2">
                <div className="text-[11px] text-[var(--color-text-muted)]">节点</div>
                <div className="mt-1 text-lg font-semibold text-[var(--color-text-primary)]">{previewDefinition.nodes.length}</div>
              </div>
              <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] px-3 py-2">
                <div className="text-[11px] text-[var(--color-text-muted)]">连线</div>
                <div className="mt-1 text-lg font-semibold text-[var(--color-text-primary)]">{previewDefinition.edges.length}</div>
              </div>
              <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] px-3 py-2">
                <div className="text-[11px] text-[var(--color-text-muted)]">导出源</div>
                <div className="mt-1 text-sm font-semibold text-[var(--color-text-primary)]">商品详情结果</div>
              </div>
            </div>
            <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] p-3">
              <div className="text-sm font-semibold text-[var(--color-text-primary)]">将生成的流程</div>
              <div className="mt-2 grid max-h-[220px] gap-1.5 overflow-y-auto pr-1">
                {previewDefinition.nodes.map(node => (
                  <div key={node.id} className="flex min-w-0 items-center justify-between gap-3 rounded-md bg-[var(--color-bg-surface)] px-2 py-1.5 text-xs">
                    <span className="min-w-0 truncate text-[var(--color-text-primary)]" title={node.label}>{node.label}</span>
                    <span className="shrink-0 font-mono text-[10px] text-[var(--color-text-muted)]">{node.type}</span>
                  </div>
                ))}
              </div>
            </div>
          </div>
        ) : null}
      </div>
    </Modal>
  )
}

function WorkflowTransferModal({
  open,
  hasWorkflows,
  importBusy,
  bundleBusy,
  onClose,
  onExportAllWorkflows,
  onExportDesignerBundle,
  onImportWorkflows,
  onImportDesignerBundle,
}: {
  open: boolean
  hasWorkflows: boolean
  importBusy: boolean
  bundleBusy: boolean
  onClose: () => void
  onExportAllWorkflows: () => void
  onExportDesignerBundle: () => void
  onImportWorkflows: () => void
  onImportDesignerBundle: () => void
}) {
  return (
    <Modal
      open={open}
      onClose={onClose}
      title="导入与导出"
      width="560px"
      footer={<Button variant="secondary" onClick={onClose}>关闭</Button>}
    >
      <div className="grid gap-4">
        <div>
          <div className="text-sm font-semibold text-[var(--color-text-primary)]">导入</div>
          <div className="mt-2 grid gap-2">
            <Button variant="secondary" className="w-full justify-start" onClick={onImportWorkflows} loading={importBusy}>
              {!importBusy ? <UploadCloud className="h-4 w-4" /> : null}
              导入 Trace 工作流 JSON
            </Button>
            <Button variant="secondary" className="w-full justify-start" onClick={onImportDesignerBundle} loading={bundleBusy}>
              {!bundleBusy ? <FileUp className="h-4 w-4" /> : null}
              导入 Trace RPA 整包
            </Button>
          </div>
        </div>
        <div>
          <div className="text-sm font-semibold text-[var(--color-text-primary)]">导出</div>
          <div className="mt-2 grid gap-2">
            <Button variant="secondary" className="w-full justify-start" onClick={onExportAllWorkflows} disabled={!hasWorkflows}>
              <Download className="h-4 w-4" />
              导出全部 Trace RPA 工作流
            </Button>
            <Button variant="secondary" className="w-full justify-start" onClick={onExportDesignerBundle} loading={bundleBusy} disabled={!hasWorkflows}>
              {!bundleBusy ? <Database className="h-4 w-4" /> : null}
              导出 Trace RPA 整包
            </Button>
          </div>
        </div>
      </div>
    </Modal>
  )
}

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
    return normalizeAutomaWorkflowImportItem(record)
  }
  return {
    sourceWorkflowId: stringFromUnknown(record.workflowId),
    name: stringFromUnknown(record.name) || stringFromUnknown(record.workflowName) || '导入工作流',
    remark: stringFromUnknown(record.remark) || stringFromUnknown(record.description),
    definitionJson: definitionJsonFromWorkflowImport(record),
  }
}

function normalizeAutomaWorkflowImportItem(record: AutomaWorkflowImportRecord): DesignerWorkflowImportItem {
  const definition = automaWorkflowDefinitionFromRecord(record)
  const importedName = stringFromUnknown(record.name) || stringFromUnknown(record.workflowName) || 'Automa 导入工作流'
  const description = stringFromUnknown(record.description) || stringFromUnknown(record.remark)
  return {
    sourceWorkflowId: stringFromUnknown(record.id) || stringFromUnknown(record.workflowId),
    name: importedName,
    remark: description ? `${description}\n\n来源: Automa JSON` : '来源: Automa JSON',
    definitionJson: stringifyWorkflowDefinition(definition),
  }
}

function hasDesignerWorkflowDefinition(record: Record<string, unknown>): boolean {
  if (typeof record.definitionJson === 'string' && record.definitionJson.trim()) return true
  const definition = record.definition || record.workflowDefinition
  if (definition && typeof definition === 'object' && !Array.isArray(definition)) return true
  return Array.isArray(record.nodes) && Array.isArray(record.edges) && (
    record.schemaVersion !== undefined ||
    record.variables !== undefined ||
    record.settings !== undefined
  )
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

function isAutomaWorkflowRecord(record: Record<string, unknown>): boolean {
  return Boolean(automaDrawflowFromRecord(record))
}

function automaWorkflowDefinitionFromRecord(record: AutomaWorkflowImportRecord): WorkflowDefinition {
  const drawflow = automaDrawflowFromRecord(record)
  if (!drawflow) throw new Error('Automa JSON 缺少 drawflow.nodes/edges 或 drawflow.Home.data')
  const nodes = automaArrayFromCollection(drawflow.nodes).map(normalizeAutomaNode).filter(Boolean) as WorkflowNode[]
  const edges = automaArrayFromCollection(drawflow.edges).map(normalizeAutomaEdge).filter(Boolean) as WorkflowEdge[]
  const globalData = automaGlobalDataFromRecord(record)
  const table = record.table ?? record.dataColumns
  const settings = {
    ...toStringRecord(record.settings),
    automaImportSource: 'automa-json',
    automaId: stringFromUnknown(record.id),
    automaFolderId: stringFromUnknown(record.folderId),
    automaIcon: stringFromUnknown(record.icon),
    automaCreatedAt: stringFromUnknown(record.createdAt),
    automaUpdatedAt: stringFromUnknown(record.updatedAt),
    automaVersion: stringFromUnknown(record.version),
    automaExtVersion: stringFromUnknown(record.extVersion),
    automaIsDisabled: stringifyConfigValue(record.isDisabled),
    automaTrigger: configToText(record.trigger),
    automaGlobalData: configToText(globalData),
    automaTable: configToText(table),
    automaDataColumns: configToText(record.dataColumns),
  }
  return {
    schemaVersion: 1,
    nodes,
    edges,
    variables: toStringRecord(globalData),
    settings,
  }
}

function automaDrawflowFromRecord(record: AutomaWorkflowImportRecord): Record<string, unknown> | null {
  const rawDrawflow = record.drawflow !== undefined ? parseAutomaObject(record.drawflow) : null
  if (rawDrawflow) {
    const current = automaNormalizeCurrentDrawflow(rawDrawflow)
    if (current) return current
    const legacy = automaLegacyDrawflowToVueFlow(rawDrawflow)
    if (legacy) return legacy
  }
  const current = automaNormalizeCurrentDrawflow(record)
  if (current && !hasDesignerWorkflowDefinition(record)) return current
  const legacy = automaLegacyDrawflowToVueFlow(record)
  return legacy
}

function automaNormalizeCurrentDrawflow(drawflow: Record<string, unknown>): Record<string, unknown> | null {
  const nodes = automaArrayFromCollection(drawflow.nodes)
  const edges = automaArrayFromCollection(drawflow.edges)
  if (nodes.length === 0) return null
  return {
    ...drawflow,
    nodes,
    edges,
    x: finiteNumberFromUnknown(drawflow.x, 0),
    y: finiteNumberFromUnknown(drawflow.y, 0),
    zoom: finiteNumberFromUnknown(drawflow.zoom, 1),
  }
}

function automaLegacyDrawflowToVueFlow(drawflow: Record<string, unknown>): Record<string, unknown> | null {
  const home = automaLegacyHomeData(drawflow)
  if (Object.keys(home).length === 0) return null
  const nodes: AutomaDrawflowNodeRecord[] = []
  const edges: AutomaDrawflowEdgeRecord[] = []
  Object.entries(home).forEach(([blockKey, value]) => {
    const block = recordFromUnknown(value)
    const id = stringFromUnknown(block.id) || blockKey
    nodes.push({
      id,
      label: stringFromUnknown(block.name) || stringFromUnknown(block.label) || 'unknown',
      type: stringFromUnknown(block.html) || stringFromUnknown(block.type) || 'BlockBasic',
      position: {
        x: finiteNumberFromUnknown(block.pos_x, 120),
        y: finiteNumberFromUnknown(block.pos_y, 120),
      },
      data: {
        ...recordFromUnknown(block.data),
        automaLegacyBlockKey: blockKey,
      },
    })
    const outputs = recordFromUnknown(block.outputs)
    Object.entries(outputs).forEach(([outputKey, outputValue]) => {
      const output = recordFromUnknown(outputValue)
      const outputToken = automaOutputTokenFromLegacyKey(outputKey)
      arrayFromUnknown(output.connections).forEach((connection, connectionIndex) => {
        const connectionRecord = recordFromUnknown(connection)
        const target = stringFromUnknown(connectionRecord.node)
        if (!target) return
        edges.push({
          id: `automa-legacy-edge-${id}-${outputToken}-${target}-${connectionIndex}`,
          source: id,
          target,
          sourceHandle: `${id}-output-${outputToken}`,
          targetHandle: `${target}-${stringFromUnknown(connectionRecord.input).replace('_', '-') || 'input-1'}`,
        })
      })
    })
  })
  return { nodes, edges, x: finiteNumberFromUnknown(drawflow.x, 0), y: finiteNumberFromUnknown(drawflow.y, 0), zoom: finiteNumberFromUnknown(drawflow.zoom, 1) }
}

function automaLegacyHomeData(drawflow: Record<string, unknown>): Record<string, unknown> {
  const candidates = [
    recordFromUnknown(recordFromUnknown(recordFromUnknown(drawflow.drawflow).Home).data),
    recordFromUnknown(recordFromUnknown(drawflow.Home).data),
    recordFromUnknown(recordFromUnknown(recordFromUnknown(recordFromUnknown(drawflow.drawflow).drawflow).Home).data),
  ]
  return candidates.find(candidate => Object.keys(candidate).length > 0) || {}
}

function automaArrayFromCollection(value: unknown): unknown[] {
  if (Array.isArray(value)) return value
  const record = recordFromUnknown(value)
  return Object.entries(record).map(([key, item]) => {
    const itemRecord = recordFromUnknown(item)
    return Object.keys(itemRecord).length > 0 && itemRecord.id === undefined ? { ...itemRecord, id: key } : item
  })
}

function automaGlobalDataFromRecord(record: AutomaWorkflowImportRecord): unknown {
  const raw = record.globalData
  if (typeof raw !== 'string') return raw
  const trimmed = raw.trim()
  if (!trimmed) return {}
  try {
    return JSON.parse(trimmed) as unknown
  } catch {
    return raw
  }
}

function parseAutomaObject(value: unknown): Record<string, unknown> | null {
  if (typeof value === 'string') {
    try {
      const parsed = JSON.parse(value) as unknown
      return recordFromUnknown(parsed)
    } catch {
      throw new Error('Automa drawflow 不是合法 JSON')
    }
  }
  const record = recordFromUnknown(value)
  return Object.keys(record).length > 0 ? record : null
}

function normalizeAutomaNode(value: unknown): WorkflowNode | null {
  const raw = recordFromUnknown(value)
  if (Object.keys(raw).length === 0) return null
  const data = toConfigRecord(raw.data)
  const rawLabel = stringFromUnknown(raw.label) || stringFromUnknown(raw.name) || stringFromUnknown(data.type) || stringFromUnknown(data.blockType)
  const rawComponent = stringFromUnknown(raw.type) || stringFromUnknown(raw.html)
  const type = knownTraceBlockTypeFromAutomaNode(raw, data)
  const position = recordFromUnknown(raw.position)
  const computedPosition = recordFromUnknown(raw.computedPosition)
  const x = finiteNumberFromUnknown(position.x, finiteNumberFromUnknown(computedPosition.x, finiteNumberFromUnknown(raw.pos_x, 120)))
  const y = finiteNumberFromUnknown(position.y, finiteNumberFromUnknown(computedPosition.y, finiteNumberFromUnknown(raw.pos_y, 120)))
  if (!type) {
    return {
      id: stringFromUnknown(raw.id) || makeNodeID('automa-unsupported'),
      type: 'note',
      label: rawLabel ? `未兼容: ${rawLabel}` : '未兼容 Automa 节点',
      x,
      y,
      config: {
        ...cloneConfig(blockTemplateFor('note').defaultConfig),
        note: rawLabel ? `Automa 节点「${rawLabel}」暂未在 Trace RPA 中实现，原始配置已保留。` : 'Automa 节点暂未在 Trace RPA 中实现，原始配置已保留。',
        color: 'yellow',
        automaUnsupported: true,
        automaOriginalLabel: rawLabel,
        automaOriginalType: rawComponent,
        automaOriginalNodeId: stringFromUnknown(raw.id),
        automaOriginalData: data,
      },
    }
  }
  const config = {
    ...cloneConfig(blockTemplateFor(type).defaultConfig),
    ...data,
    automaOriginalLabel: rawLabel,
    automaOriginalType: rawComponent,
    automaOriginalNodeId: stringFromUnknown(raw.id),
  }
  return {
    id: stringFromUnknown(raw.id) || makeNodeID(type),
    type,
    label: blockTemplateFor(type).label,
    x,
    y,
    config: normalizeNodeConfigForType(type, config, data),
  }
}

function normalizeAutomaEdge(value: unknown, index: number): WorkflowEdge | null {
  const raw = recordFromUnknown(value)
  const source = stringFromUnknown(raw.source)
  const target = stringFromUnknown(raw.target)
  if (!source || !target) return null
  const outputToken = automaOutputTokenFromHandle(stringFromUnknown(raw.sourceHandle) || stringFromUnknown(raw.output) || stringFromUnknown(raw.outputName))
  const edgeType = automaEdgeTypeFromOutputToken(outputToken)
  return {
    id: stringFromUnknown(raw.id) || `automa-edge-${source}-${outputToken || '1'}-${target}-${index}`,
    source,
    target,
    label: stringFromUnknown(raw.label) || automaEdgeLabelFromOutputToken(outputToken),
    condition: automaEdgeConditionFromOutputToken(outputToken) || stringFromUnknown(recordFromUnknown(raw.data).condition),
    edgeType,
    pathStrategy: 'bezier',
    description: stringFromUnknown(raw.label) || '',
  }
}

function knownTraceBlockTypeFromAutomaNode(raw: Record<string, unknown>, data: WorkflowNodeConfig): RpaBlockType | null {
  const candidates = [
    raw.label,
    raw.name,
    data.type,
    data.blockType,
    data.taskId,
    data.taskID,
    data.blockId,
    data.blockID,
    data.automaId,
    data.automaID,
    data.name,
    data.label,
  ]
  for (const candidate of candidates) {
    const type = knownTraceBlockTypeFromAutomaLabel(candidate)
    if (type) return type
  }
  const component = stringFromUnknown(raw.type) || stringFromUnknown(raw.html) || stringFromUnknown(data.component)
  return automaComponentBlockAliases[component] || null
}

function knownTraceBlockTypeFromAutomaLabel(value: unknown): RpaBlockType | null {
  const raw = stringFromUnknown(value)
  if (!raw) return null
  const direct = legacyBlockTypeAliases[raw] || automaBlockTypeAliases[raw] || raw
  if (isKnownBlockType(direct)) return direct
  const normalized = normalizeAutomaBlockAliasKey(raw)
  const aliased = legacyBlockTypeAliases[normalized] || automaBlockTypeAliases[normalized] || normalized
  return isKnownBlockType(aliased) ? aliased : null
}

function normalizeAutomaBlockAliasKey(value: string): string {
  return value
    .trim()
    .replace(/([a-z0-9])([A-Z])/g, '$1-$2')
    .replace(/[\s_./:()]+/g, '-')
    .replace(/-+/g, '-')
    .replace(/^-|-$/g, '')
    .toLowerCase()
}

function automaOutputTokenFromHandle(handle: string): string {
  const normalized = handle.trim()
  if (!normalized) return '1'
  if (normalized === 'fallback') return 'fallback'
  const match = /(?:^|[-_])output[-_](.+)$/.exec(normalized)
  if (match?.[1]) return match[1]
  if (/^output[-_]?/.test(normalized)) return automaOutputTokenFromLegacyKey(normalized)
  return normalized
}

function automaOutputTokenFromLegacyKey(key: string): string {
  return key.replace(/^output[_-]?/, '') || '1'
}

function automaEdgeTypeFromOutputToken(token: string): WorkflowEdgeType {
  if (token === 'fallback' || token === '2') return 'fallback'
  if (token && token !== '1') return 'condition-true'
  return 'normal'
}

function automaEdgeLabelFromOutputToken(token: string): string {
  if (token === 'fallback' || token === '2') return 'Fallback'
  if (token && token !== '1') return token
  return ''
}

function automaEdgeConditionFromOutputToken(token: string): string {
  if (!token || token === '1' || token === '2' || token === 'fallback') return ''
  return token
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

function upsertRpaWorkflow(workflows: ProtoRpaWorkflow[], next: ProtoRpaWorkflow): ProtoRpaWorkflow[] {
  const merged = [next, ...workflows.filter(item => item.workflowId !== next.workflowId)]
  return merged.sort((left, right) => new Date(right.updatedAt || right.createdAt).getTime() - new Date(left.updatedAt || left.createdAt).getTime())
}

function DesignerCanvas({
  workflow,
  definition,
  designerRun,
  selectedNodeId,
  connectSourceId,
  onDefinitionChange,
  onUndo,
  onRedo,
  onSelectNode,
  onSelectedNodeIdsChange,
  onConnectSourceChange,
  onRunNode,
}: {
  workflow: ProtoRpaWorkflow | null
  definition: WorkflowDefinition
  designerRun: ProtoRpaDesignerRunResult | null
  selectedNodeId: string
  connectSourceId: string
  onDefinitionChange: DefinitionChangeHandler
  onUndo: () => void
  onRedo: () => void
  onSelectNode: (nodeId: string) => void
  onSelectedNodeIdsChange: (nodeIds: string[]) => void
  onConnectSourceChange: (nodeId: string) => void
  onRunNode: (nodeId: string) => void
}) {
  const canvasRef = useRef<HTMLDivElement | null>(null)
  const dragStateRef = useRef<DragState | null>(null)
  const panStateRef = useRef<CanvasPanState | null>(null)
  const selectionStateRef = useRef<CanvasSelectionState | null>(null)
  const canvasOffsetRef = useRef({ offsetX: 0, offsetY: 0 })
  const suppressSelectedNodeSyncRef = useRef(false)
  const suppressCanvasClickClearRef = useRef(false)
  const [connectDrag, setConnectDrag] = useState<ConnectDragState | null>(null)
  const [connectSourceEdgeType, setConnectSourceEdgeType] = useState<WorkflowEdgeType>('normal')
  const [blockSearch, setBlockSearch] = useState('')
  const [collapsedBlockGroups, setCollapsedBlockGroups] = useState<Set<BlockGroupKey>>(() => new Set())
  const [blockLibraryPinned, setBlockLibraryPinned] = useState<BlockLibraryPinnedState>(() => loadBlockLibraryPinnedState())
  const [canvasZoom, setCanvasZoom] = useState(1)
  const [isCanvasPanning, setIsCanvasPanning] = useState(false)
  const [selectionBox, setSelectionBox] = useState<CanvasSelectionState | null>(null)
  const [selectedNodeIds, setSelectedNodeIds] = useState<Set<string>>(() => new Set())
  const [canvasViewport, setCanvasViewport] = useState<CanvasViewportState>({ scrollLeft: 0, scrollTop: 0, clientWidth: 0, clientHeight: 0 })
  const [selectedEdgeId, setSelectedEdgeId] = useState('')
  const [editingEdgeId, setEditingEdgeId] = useState('')
  const [editingNodeId, setEditingNodeId] = useState('')
  const groupedBlocks = useMemo(() => {
    const query = blockSearch.trim().toLowerCase()
    return blockGroupOrder.map(group => ({
      group,
      blocks: sortBlockTemplatesForLibrary(blockTemplates.filter(template => {
        if (template.group !== group) return false
        if (!query) return true
        return [template.label, template.type, template.description, template.automaCategory, template.editComponent, template.runnerHandler].join(' ').toLowerCase().includes(query)
      }), blockLibraryPinned),
    })).filter(item => item.blocks.length > 0)
  }, [blockLibraryPinned, blockSearch])
  const canvasSize = useMemo(() => workflowCanvasSize(definition.nodes, [
    connectDrag ? {
      x: Math.max(connectDrag.startX, connectDrag.currentX),
      y: Math.max(connectDrag.startY, connectDrag.currentY),
    } : null,
    connectDrag ? {
      x: Math.min(connectDrag.startX, connectDrag.currentX),
      y: Math.min(connectDrag.startY, connectDrag.currentY),
    } : null,
    selectionBox ? {
      x: Math.max(selectionBox.startX, selectionBox.currentX),
      y: Math.max(selectionBox.startY, selectionBox.currentY),
    } : null,
    selectionBox ? {
      x: Math.min(selectionBox.startX, selectionBox.currentX),
      y: Math.min(selectionBox.startY, selectionBox.currentY),
    } : null,
  ]), [connectDrag, definition.nodes, selectionBox])
  useEffect(() => {
    const previous = canvasOffsetRef.current
    const deltaX = canvasSize.offsetX - previous.offsetX
    const deltaY = canvasSize.offsetY - previous.offsetY
    canvasOffsetRef.current = { offsetX: canvasSize.offsetX, offsetY: canvasSize.offsetY }
    if (deltaX === 0 && deltaY === 0) return
    const canvas = canvasRef.current
    if (!canvas) return
    canvas.scrollLeft += deltaX * canvasZoom
    canvas.scrollTop += deltaY * canvasZoom
    syncCanvasViewport()
  }, [canvasSize.offsetX, canvasSize.offsetY, canvasZoom])
  const renderedEdges = useMemo(() => definition.edges.map(edge => {
    const source = definition.nodes.find(node => node.id === edge.source)
    const target = definition.nodes.find(node => node.id === edge.target)
    if (!source || !target) return null
    const startX = source.x + canvasSize.offsetX + workflowNodeOutputX
    const startY = source.y + canvasSize.offsetY + workflowNodeOutputPortY(source, edge.edgeType)
    const endX = target.x + canvasSize.offsetX + workflowNodeInputX
    const endY = target.y + canvasSize.offsetY + workflowNodePortY
    const midX = Math.max(startX + 36, (startX + endX) / 2)
    return {
      ...edge,
      startX,
      startY,
      endX,
      endY,
      midX,
      midY: (startY + endY) / 2,
    }
  }).filter(Boolean) as RenderedEdge[], [canvasSize.offsetX, canvasSize.offsetY, definition.edges, definition.nodes])
  const editingNode = useMemo(
    () => definition.nodes.find(node => node.id === editingNodeId) || null,
    [definition.nodes, editingNodeId],
  )
  const previewEdge = connectDrag ? {
    ...connectDrag,
    startX: connectDrag.startX + canvasSize.offsetX,
    startY: connectDrag.startY + canvasSize.offsetY,
    currentX: connectDrag.currentX + canvasSize.offsetX,
    currentY: connectDrag.currentY + canvasSize.offsetY,
    midX: Math.max(connectDrag.startX + canvasSize.offsetX + 36, (connectDrag.startX + connectDrag.currentX) / 2 + canvasSize.offsetX),
  } : null
  const selectedEdge = useMemo(
    () => renderedEdges.find(edge => edge.id === selectedEdgeId) || null,
    [renderedEdges, selectedEdgeId],
  )
  const editingEdge = useMemo(
    () => renderedEdges.find(edge => edge.id === editingEdgeId) || null,
    [editingEdgeId, renderedEdges],
  )
  const runStepByNodeId = useMemo(() => {
    const entries = new Map<string, ProtoRpaDesignerStepLog>()
    for (const step of designerRun?.steps || []) {
      if (step.nodeId) entries.set(step.nodeId, step)
    }
    return entries
  }, [designerRun])
  function syncCanvasViewport() {
    const canvas = canvasRef.current
    if (!canvas) return
    setCanvasViewport({
      scrollLeft: canvas.scrollLeft,
      scrollTop: canvas.scrollTop,
      clientWidth: canvas.clientWidth,
      clientHeight: canvas.clientHeight,
    })
  }

  function clearCanvasSelection() {
    suppressSelectedNodeSyncRef.current = false
    setSelectedNodeIds(new Set())
    onSelectNode('')
    setSelectedEdgeId('')
  }

  useEffect(() => {
    syncCanvasViewport()
    window.addEventListener('resize', syncCanvasViewport)
    return () => window.removeEventListener('resize', syncCanvasViewport)
  }, [workflow?.workflowId, canvasZoom])

  useEffect(() => {
    if (suppressSelectedNodeSyncRef.current) {
      suppressSelectedNodeSyncRef.current = false
      return
    }
    if (selectedNodeId) {
      setSelectedNodeIds(current => current.has(selectedNodeId) && current.size === 1 ? current : new Set([selectedNodeId]))
      return
    }
    setSelectedNodeIds(current => current.size === 0 ? current : new Set())
  }, [selectedNodeId])

  useEffect(() => {
    onSelectedNodeIdsChange(Array.from(selectedNodeIds))
  }, [onSelectedNodeIdsChange, selectedNodeIds])

  function addNode(template: BlockTemplate, position?: { x: number; y: number }) {
    const offset = definition.nodes.length * 24
    const maxNodeX = definition.nodes.reduce((max, node) => Math.max(max, node.x), 120)
    const x = position
      ? position.x - workflowNodeWidth / 2
      : Math.max(160 + (offset % 260), maxNodeX + 260)
    const y = position
      ? Math.max(16, position.y - workflowNodePortY)
      : 150 + (offset % 220)
    const node: WorkflowNode = {
      id: makeNodeID(template.type),
      type: template.type,
      label: template.label,
      x,
      y,
      config: { ...template.defaultConfig },
    }
    onDefinitionChange(current => ({ ...current, nodes: [...current.nodes, node] }))
    onSelectNode(node.id)
  }

  function addEdge(source: string, target: string, preferredEdgeType?: WorkflowEdgeType) {
    if (!source || !target || source === target) return
    onDefinitionChange(current => {
      const sourceNode = current.nodes.find(node => node.id === source)
      const targetNode = current.nodes.find(node => node.id === target)
      const edgeType = preferredEdgeType || defaultWorkflowEdgeType(sourceNode, targetNode)
      if (current.edges.some(edge => edge.source === source && edge.target === target && normalizeEdgeType(edge.edgeType) === edgeType)) return current
      return {
        ...current,
        edges: [...current.edges, { id: `edge-${source}-${target}-${Date.now()}`, source, target, edgeType, pathStrategy: 'bezier' }],
      }
    })
  }

  function deleteEdge(edgeId: string) {
    onDefinitionChange(current => ({
      ...current,
      edges: current.edges.filter(edge => edge.id !== edgeId),
    }))
    if (selectedEdgeId === edgeId) setSelectedEdgeId('')
    if (editingEdgeId === edgeId) setEditingEdgeId('')
  }

  function updateEdge(edgeId: string, patch: Partial<WorkflowEdge>) {
    onDefinitionChange(current => ({
      ...current,
      edges: current.edges.map(edge => edge.id === edgeId ? { ...edge, ...patch } : edge),
    }))
  }

  function reconnectEdge(edgeId: string, source: string, target: string) {
    if (!source || !target || source === target) {
      toast.warning('连线起点和终点不能相同')
      return
    }
    onDefinitionChange(current => {
      const currentEdge = current.edges.find(edge => edge.id === edgeId)
      const edgeType = normalizeEdgeType(currentEdge?.edgeType)
      const duplicate = current.edges.some(edge => edge.id !== edgeId && edge.source === source && edge.target === target && normalizeEdgeType(edge.edgeType) === edgeType)
      if (duplicate) {
        toast.warning('已存在相同起点、终点和类型的连线')
        return current
      }
      return {
        ...current,
        edges: current.edges.map(edge => edge.id === edgeId ? { ...edge, source, target } : edge),
      }
    })
  }

  function toggleBlockFavorite(type: string) {
    setBlockLibraryPinned(current => {
      const next = {
        ...current,
        favorites: toggleString(current.favorites, type),
      }
      saveBlockLibraryPinnedState(next)
      return next
    })
  }

  function toggleBlockPinned(type: string) {
    setBlockLibraryPinned(current => {
      const next = {
        ...current,
        pinned: toggleString(current.pinned, type),
      }
      saveBlockLibraryPinnedState(next)
      return next
    })
  }

  function openBlockDocs(template: BlockTemplate) {
    window.open(template.docsUrl, '_blank', 'noopener,noreferrer')
  }

  function deleteNode(nodeId: string) {
    onDefinitionChange(current => ({
      ...current,
      nodes: current.nodes.filter(node => node.id !== nodeId),
      edges: current.edges.filter(edge => edge.source !== nodeId && edge.target !== nodeId),
    }))
    if (selectedNodeId === nodeId) onSelectNode('')
    if (editingNodeId === nodeId) setEditingNodeId('')
    setSelectedNodeIds(current => {
      if (!current.has(nodeId)) return current
      const next = new Set(current)
      next.delete(nodeId)
      return next
    })
  }

  function deleteNodes(nodeIds: Set<string>) {
    if (nodeIds.size === 0) return
    onDefinitionChange(current => ({
      ...current,
      nodes: current.nodes.filter(node => !nodeIds.has(node.id)),
      edges: current.edges.filter(edge => !nodeIds.has(edge.source) && !nodeIds.has(edge.target)),
    }))
    if (selectedNodeId && nodeIds.has(selectedNodeId)) onSelectNode('')
    if (editingNodeId && nodeIds.has(editingNodeId)) setEditingNodeId('')
    setSelectedNodeIds(new Set())
    setSelectedEdgeId('')
  }

  useEffect(() => {
    function handleWindowKeyDown(event: globalThis.KeyboardEvent) {
      if (event.key !== 'Delete' && event.key !== 'Backspace') return
      if (selectedNodeIds.size <= 1) return

      const target = event.target
      if (target instanceof Element && target.closest('input, textarea, select, [contenteditable="true"]')) return

      const canvas = canvasRef.current
      if (!canvas) return
      const activeElement = document.activeElement
      const isCanvasKeyboardContext = !activeElement || activeElement === document.body || activeElement === canvas || canvas.contains(activeElement)
      if (!isCanvasKeyboardContext) return

      event.preventDefault()
      event.stopPropagation()
      deleteNodes(new Set(selectedNodeIds))
    }

    window.addEventListener('keydown', handleWindowKeyDown)
    return () => window.removeEventListener('keydown', handleWindowKeyDown)
  }, [editingNodeId, onDefinitionChange, onSelectNode, selectedNodeId, selectedNodeIds])

  function updateNodeConfig(nodeId: string, key: string, value: unknown) {
    onDefinitionChange(current => ({
      ...current,
      nodes: current.nodes.map(node => node.id === nodeId
        ? { ...node, config: { ...node.config, [key]: value } }
        : node),
    }))
  }

  function updateNodeLabel(nodeId: string, value: string) {
    onDefinitionChange(current => ({
      ...current,
      nodes: current.nodes.map(node => node.id === nodeId ? { ...node, label: value } : node),
    }))
  }

  function toggleNodeEnabled(node: WorkflowNode) {
    updateNodeConfig(node.id, 'disableBlock', !isNodeDisabled(node))
  }

  function toggleNodeBreakpoint(node: WorkflowNode) {
    updateNodeConfig(node.id, 'debugBreakpoint', !isNodeBreakpoint(node))
  }

  function updateCanvasZoom(nextZoom: number, anchor?: { clientX: number; clientY: number }) {
    const canvas = canvasRef.current
    const next = roundZoom(clamp(nextZoom, minCanvasZoom, maxCanvasZoom))
    if (!canvas || !anchor) {
      setCanvasZoom(next)
      return
    }

    const rect = canvas.getBoundingClientRect()
    const anchorX = anchor.clientX - rect.left
    const anchorY = anchor.clientY - rect.top
    const logicalX = (anchorX + canvas.scrollLeft) / canvasZoom
    const logicalY = (anchorY + canvas.scrollTop) / canvasZoom
    setCanvasZoom(next)
    window.requestAnimationFrame(() => {
      canvas.scrollLeft = logicalX * next - anchorX
      canvas.scrollTop = logicalY * next - anchorY
      syncCanvasViewport()
    })
  }

  function handleCanvasWheel(event: ReactWheelEvent<HTMLDivElement>) {
    if (!event.ctrlKey) return
    event.preventDefault()
    const direction = event.deltaY > 0 ? -1 : 1
    updateCanvasZoom(canvasZoom + direction * canvasZoomStep, { clientX: event.clientX, clientY: event.clientY })
  }

  function toggleBlockGroup(group: BlockGroupKey) {
    setCollapsedBlockGroups(current => {
      const next = new Set(current)
      if (next.has(group)) {
        next.delete(group)
      } else {
        next.add(group)
      }
      return next
    })
  }

  function canvasPointFromClient(clientX: number, clientY: number) {
    const canvas = canvasRef.current
    if (!canvas) return { x: 0, y: 0 }
    const rect = canvas.getBoundingClientRect()
    return {
      x: (clientX - rect.left + canvas.scrollLeft) / canvasZoom - canvasSize.offsetX,
      y: (clientY - rect.top + canvas.scrollTop) / canvasZoom - canvasSize.offsetY,
    }
  }

  function inputNodeIdFromPoint(clientX: number, clientY: number): string {
    const element = document.elementFromPoint(clientX, clientY)
    if (!element) return ''
    return element.closest<HTMLElement>('[data-rpa-input-node-id]')?.dataset.rpaInputNodeId || ''
  }

  function handleBlockDragStart(event: ReactDragEvent<HTMLElement>, template: BlockTemplate) {
    event.dataTransfer.effectAllowed = 'copy'
    event.dataTransfer.setData(canvasDropBlockMime, template.type)
    event.dataTransfer.setData('text/plain', template.type)
  }

  function handleCanvasDragOver(event: ReactDragEvent<HTMLDivElement>) {
    if (!dataTransferHasType(event.dataTransfer, canvasDropBlockMime)) return
    event.preventDefault()
    event.dataTransfer.dropEffect = 'copy'
  }

  function handleCanvasDrop(event: ReactDragEvent<HTMLDivElement>) {
    if (!dataTransferHasType(event.dataTransfer, canvasDropBlockMime)) return
    const blockType = event.dataTransfer.getData(canvasDropBlockMime) || event.dataTransfer.getData('text/plain')
    const template = blockTemplates.find(item => item.type === normalizeBlockType(blockType))
    if (!template) return
    event.preventDefault()
    event.stopPropagation()
    addNode(template, canvasPointFromClient(event.clientX, event.clientY))
  }

  function canStartCanvasPan(event: ReactPointerEvent<HTMLDivElement>): boolean {
    const wantsPan = event.button === 1 || (event.button === 0 && event.altKey)
    if (!wantsPan || connectDrag) return false
    const target = event.target
    if (!(target instanceof Element)) return false
    if (target.closest('[data-rpa-node-id], [data-rpa-output-node-id], [data-rpa-input-node-id], [data-rpa-edge-action], button, input, textarea, select')) {
      return false
    }
    return Boolean(target.closest('[data-rpa-pan-surface]') || target === canvasRef.current)
  }

  function canStartCanvasSelection(event: ReactPointerEvent<HTMLDivElement>): boolean {
    if (event.button !== 0 || connectDrag || event.altKey) return false
    const target = event.target
    if (!(target instanceof Element)) return false
    if (target.closest('[data-rpa-node-id], [data-rpa-output-node-id], [data-rpa-input-node-id], [data-rpa-edge-action], button, input, textarea, select')) {
      return false
    }
    return Boolean(target.closest('[data-rpa-pan-surface]') || target === canvasRef.current)
  }

  function handleCanvasPointerDown(event: ReactPointerEvent<HTMLDivElement>) {
    if (canStartCanvasSelection(event)) {
      const point = canvasPointFromClient(event.clientX, event.clientY)
      const nextSelection: CanvasSelectionState = {
        pointerId: event.pointerId,
        startX: point.x,
        startY: point.y,
        currentX: point.x,
        currentY: point.y,
        append: event.shiftKey || event.ctrlKey || event.metaKey,
        baseNodeIds: Array.from(selectedNodeIds),
      }
      event.preventDefault()
      if (nextSelection.append) {
        setSelectedEdgeId('')
      } else {
        clearCanvasSelection()
      }
      selectionStateRef.current = nextSelection
      setSelectionBox(nextSelection)
      event.currentTarget.setPointerCapture(event.pointerId)
      return
    }
    if (!canStartCanvasPan(event)) return
    const canvas = canvasRef.current
    if (!canvas) return
    event.preventDefault()
    suppressCanvasClickClearRef.current = true
    panStateRef.current = {
      pointerId: event.pointerId,
      startX: event.clientX,
      startY: event.clientY,
      scrollLeft: canvas.scrollLeft,
      scrollTop: canvas.scrollTop,
    }
    setIsCanvasPanning(true)
    event.currentTarget.setPointerCapture(event.pointerId)
  }

  function handleCanvasPointerMove(event: ReactPointerEvent<HTMLDivElement>) {
    const selection = selectionStateRef.current
    if (selection && selection.pointerId === event.pointerId) {
      event.preventDefault()
      const point = canvasPointFromClient(event.clientX, event.clientY)
      const nextSelection = { ...selection, currentX: point.x, currentY: point.y }
      selectionStateRef.current = nextSelection
      setSelectionBox(nextSelection)
      return
    }
    const pan = panStateRef.current
    const canvas = canvasRef.current
    if (!pan || !canvas || pan.pointerId !== event.pointerId) return
    event.preventDefault()
    canvas.scrollLeft = pan.scrollLeft - (event.clientX - pan.startX)
    canvas.scrollTop = pan.scrollTop - (event.clientY - pan.startY)
    syncCanvasViewport()
  }

  function stopCanvasPan(event: ReactPointerEvent<HTMLDivElement>) {
    const pan = panStateRef.current
    if (!pan || pan.pointerId !== event.pointerId) return
    panStateRef.current = null
    setIsCanvasPanning(false)
    if (event.currentTarget.hasPointerCapture(event.pointerId)) {
      event.currentTarget.releasePointerCapture(event.pointerId)
    }
  }

  function stopCanvasSelection(event: ReactPointerEvent<HTMLDivElement>) {
    const selection = selectionStateRef.current
    if (!selection || selection.pointerId !== event.pointerId) return
    const rect = normalizeSelectionRect(selection)
    const selectedInRect = definition.nodes
      .filter(node => rectsIntersect(
        rect,
        { left: node.x, top: node.y, right: node.x + workflowNodeWidth, bottom: node.y + workflowNodeHeight },
      ))
      .map(node => node.id)
    const nextSelectedIds = selection.append
      ? new Set([...selection.baseNodeIds, ...selectedInRect])
      : new Set(selectedInRect)
    const moved = selectionMoved(selection)
    selectionStateRef.current = null
    setSelectionBox(null)
    setSelectedNodeIds(nextSelectedIds)
    const firstSelectedNodeId = Array.from(nextSelectedIds)[0] || ''
    suppressSelectedNodeSyncRef.current = nextSelectedIds.size > 1
    onSelectNode(firstSelectedNodeId)
    if (nextSelectedIds.size > 0) setSelectedEdgeId('')
    suppressCanvasClickClearRef.current = moved
    if (event.currentTarget.hasPointerCapture(event.pointerId)) {
      event.currentTarget.releasePointerCapture(event.pointerId)
    }
    if (nextSelectedIds.size > 0) {
      canvasRef.current?.focus({ preventScroll: true })
    }
  }

  function startConnectDrag(event: ReactPointerEvent<HTMLElement>, nodeId: string, edgeType?: WorkflowEdgeType) {
    if (event.button !== 0) return
    event.stopPropagation()
    const node = definition.nodes.find(item => item.id === nodeId)
    const nextEdgeType = edgeType || defaultWorkflowEdgeType(node)
    const fallbackPoint = canvasPointFromClient(event.clientX, event.clientY)
    const startX = node ? node.x + workflowNodeOutputX : fallbackPoint.x
    const startY = node ? node.y + workflowNodeOutputPortY(node, nextEdgeType) : fallbackPoint.y
    setConnectDrag({
      sourceId: nodeId,
      edgeType: nextEdgeType,
      pointerId: event.pointerId,
      startX,
      startY,
      currentX: fallbackPoint.x,
      currentY: fallbackPoint.y,
    })
    onConnectSourceChange(nodeId)
    setConnectSourceEdgeType(nextEdgeType)
    event.currentTarget.setPointerCapture(event.pointerId)
  }

  function handleConnectPointerMove(event: ReactPointerEvent<HTMLElement>) {
    if (!connectDrag || connectDrag.pointerId !== event.pointerId) return
    const point = canvasPointFromClient(event.clientX, event.clientY)
    setConnectDrag(current => current && current.pointerId === event.pointerId ? {
      ...current,
      currentX: point.x,
      currentY: point.y,
    } : current)
  }

  function handleConnectPointerUp(event: ReactPointerEvent<HTMLElement>, explicitTargetId?: string) {
    if (!connectDrag || connectDrag.pointerId !== event.pointerId) return
    event.stopPropagation()
    const targetId = explicitTargetId || inputNodeIdFromPoint(event.clientX, event.clientY)
    const point = canvasPointFromClient(event.clientX, event.clientY)
    const movement = Math.hypot(point.x - connectDrag.startX, point.y - connectDrag.startY)
    if (targetId && targetId !== connectDrag.sourceId) {
      addEdge(connectDrag.sourceId, targetId, connectDrag.edgeType)
      onConnectSourceChange('')
      setConnectSourceEdgeType('normal')
    } else if (movement < 6) {
      const shouldClear = connectSourceId === connectDrag.sourceId && connectSourceEdgeType === connectDrag.edgeType
      onConnectSourceChange(shouldClear ? '' : connectDrag.sourceId)
      setConnectSourceEdgeType(shouldClear ? 'normal' : connectDrag.edgeType)
    } else {
      onConnectSourceChange('')
      setConnectSourceEdgeType('normal')
    }
    if (event.currentTarget.hasPointerCapture(event.pointerId)) {
      event.currentTarget.releasePointerCapture(event.pointerId)
    }
    setConnectDrag(null)
  }

  function handleConnectPointerCancel(event: ReactPointerEvent<HTMLElement>) {
    if (!connectDrag || connectDrag.pointerId !== event.pointerId) return
    if (event.currentTarget.hasPointerCapture(event.pointerId)) {
      event.currentTarget.releasePointerCapture(event.pointerId)
    }
    setConnectDrag(null)
    onConnectSourceChange('')
    setConnectSourceEdgeType('normal')
  }

  function handleInputPortClick(event: { stopPropagation: () => void }, nodeId: string) {
    event.stopPropagation()
    if (connectSourceId && connectSourceId !== nodeId) {
      addEdge(connectSourceId, nodeId, connectSourceEdgeType)
      onConnectSourceChange('')
      setConnectSourceEdgeType('normal')
    }
  }

  function handleNodePointerDown(event: ReactPointerEvent<HTMLDivElement>, node: WorkflowNode) {
    if (event.button !== 0) return
    setSelectedEdgeId('')
    const dragNodeIds = selectedNodeIds.has(node.id) && selectedNodeIds.size > 1
      ? selectedNodeIds
      : new Set([node.id])
    suppressSelectedNodeSyncRef.current = dragNodeIds.size > 1
    onSelectNode(node.id)
    setSelectedNodeIds(dragNodeIds)
    dragStateRef.current = {
      nodeId: node.id,
      pointerId: event.pointerId,
      startX: event.clientX,
      startY: event.clientY,
      nodeX: node.x,
      nodeY: node.y,
      startDefinition: cloneConfig(definition),
      moved: false,
      nodePositions: Object.fromEntries(definition.nodes
        .filter(item => dragNodeIds.has(item.id))
        .map(item => [item.id, { x: item.x, y: item.y }])),
    }
    event.currentTarget.setPointerCapture(event.pointerId)
  }

  function handleNodePointerMove(event: ReactPointerEvent<HTMLDivElement>) {
    const drag = dragStateRef.current
    if (!drag || drag.pointerId !== event.pointerId) return
    const dx = (event.clientX - drag.startX) / canvasZoom
    const dy = (event.clientY - drag.startY) / canvasZoom
    drag.moved = true
    onDefinitionChange(current => ({
      ...current,
      nodes: current.nodes.map(node => {
        const startPosition = drag.nodePositions?.[node.id]
        if (!startPosition) return node
        return {
          ...node,
          x: startPosition.x + dx,
          y: Math.max(16, startPosition.y + dy),
        }
      }),
    }), { recordHistory: false })
  }

  function handleNodePointerUp(event: ReactPointerEvent<HTMLDivElement>) {
    const drag = dragStateRef.current
    if (!drag || drag.pointerId !== event.pointerId) return
    dragStateRef.current = null
    if (drag.moved) {
      onDefinitionChange(current => current, {
        historySnapshot: drag.startDefinition,
        forceHistory: true,
      })
    }
    if (event.currentTarget.hasPointerCapture(event.pointerId)) {
      event.currentTarget.releasePointerCapture(event.pointerId)
    }
  }

  function handleCanvasKeyDown(event: ReactKeyboardEvent<HTMLDivElement>) {
    const target = event.target
    if (target instanceof Element && target.closest('input, textarea, select, [contenteditable="true"]')) return

    const key = event.key.toLowerCase()
    if ((event.ctrlKey || event.metaKey) && key === 'z') {
      event.preventDefault()
      event.stopPropagation()
      if (event.shiftKey) {
        onRedo()
      } else {
        onUndo()
      }
      return
    }
    if ((event.ctrlKey || event.metaKey) && key === 'y') {
      event.preventDefault()
      event.stopPropagation()
      onRedo()
      return
    }

    if (event.key !== 'Delete' && event.key !== 'Backspace') return
    if (!selectedEdgeId && !selectedNodeId && selectedNodeIds.size === 0) return

    event.preventDefault()
    event.stopPropagation()
    if (selectedEdgeId) {
      deleteEdge(selectedEdgeId)
      return
    }
    if (selectedNodeIds.size > 1) {
      deleteNodes(new Set(selectedNodeIds))
      return
    }
    if (selectedNodeId) {
      deleteNode(selectedNodeId)
    }
  }

  function jumpCanvasTo(logicalX: number, logicalY: number) {
    const canvas = canvasRef.current
    if (!canvas) return
    canvas.scrollLeft = clamp((logicalX + canvasSize.offsetX) * canvasZoom - canvas.clientWidth / 2, 0, canvas.scrollWidth - canvas.clientWidth)
    canvas.scrollTop = clamp((logicalY + canvasSize.offsetY) * canvasZoom - canvas.clientHeight / 2, 0, canvas.scrollHeight - canvas.clientHeight)
    syncCanvasViewport()
  }

  if (!workflow) {
    return (
      <div className="flex h-full min-h-0 items-center justify-center rounded-lg border border-dashed border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] p-8">
        <EmptyDashboardState icon={<Workflow className="h-5 w-5" />} title="请选择工作流" description="从左侧目录打开工作流，或新建一个工作流进入画布。" />
      </div>
    )
  }

  return (
    <div className="flex h-full min-h-0 min-w-0 flex-col overflow-hidden rounded-lg border border-[var(--color-border-muted)]">
      <div className="flex shrink-0 flex-wrap items-center justify-between gap-2 border-b border-[var(--color-border-muted)] px-3 py-3">
        <div className="min-w-0">
          <div className="truncate text-sm font-semibold text-[var(--color-text-primary)]">{workflow.name}</div>
          <div className="mt-0.5 truncate font-mono text-xs text-[var(--color-text-muted)]">{workflow.workflowId}</div>
        </div>
        <div className="flex items-center gap-1.5">
          <Badge variant="default">{definition.nodes.length} 节点</Badge>
          <Badge variant="default">{definition.edges.length} 连线</Badge>
          {selectedNodeIds.size > 1 ? <Badge variant="info">已选 {selectedNodeIds.size} 个节点</Badge> : null}
          {connectSourceId ? <Badge variant="info">连线源：{nodeLabel(definition, connectSourceId)} · {edgeTypeLabel(connectSourceEdgeType)}</Badge> : null}
        </div>
      </div>

      <div className="grid min-h-0 flex-1 grid-cols-[210px_minmax(0,1fr)] items-stretch overflow-hidden">
        <div className="flex min-h-0 flex-col overflow-hidden border-r border-[var(--color-border-muted)] p-2">
          <div className="px-2 py-2 text-xs font-medium text-[var(--color-text-muted)]">Block Library</div>
          <div className="relative mb-2">
            <Search className="pointer-events-none absolute left-2.5 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-[var(--color-text-muted)]" />
            <Input className="h-8 pl-8 text-xs" placeholder="搜索 block" value={blockSearch} onChange={event => setBlockSearch(event.target.value)} />
          </div>
          <div className="min-h-0 flex-1 space-y-3 overflow-auto pr-1">
            {groupedBlocks.map(group => (
              <div key={group.group}>
                <button
                  type="button"
                  className="mb-1.5 flex w-full items-center justify-between rounded-md px-1.5 py-1 text-left text-[11px] font-medium text-[var(--color-text-muted)] hover:bg-[var(--color-bg-muted)]"
                  onClick={() => toggleBlockGroup(group.group)}
                  title={collapsedBlockGroups.has(group.group) ? '展开分类' : '折叠分类'}
                >
                  <span className="flex min-w-0 items-center gap-1.5">
                    {collapsedBlockGroups.has(group.group) ? <ChevronRight className="h-3 w-3" /> : <ChevronDown className="h-3 w-3" />}
                    <span className="truncate">{group.group}</span>
                  </span>
                  <span>{group.blocks.length}</span>
                </button>
                {!collapsedBlockGroups.has(group.group) ? (
                  <div className="space-y-1">
                    {group.blocks.map(template => {
                      const Icon = template.icon
                      const favorite = blockLibraryPinned.favorites.includes(template.type)
                      const pinned = blockLibraryPinned.pinned.includes(template.type)
                      return (
                        <div
                          key={template.type}
                          role="button"
                          tabIndex={0}
                          draggable
                          onDragStart={event => handleBlockDragStart(event, template)}
                          onClick={() => addNode(template)}
                          onKeyDown={event => {
                            if (event.key !== 'Enter' && event.key !== ' ') return
                            event.preventDefault()
                            addNode(template)
                          }}
                          className={[
                            'flex w-full cursor-grab items-start gap-2 rounded-lg border px-2 py-2 text-left hover:bg-[var(--color-bg-muted)] active:cursor-grabbing',
                            pinned ? 'border-[var(--color-warning)]/70 bg-[var(--color-warning)]/5' : 'border-[var(--color-border-muted)]',
                          ].join(' ')}
                          title={[
                            template.label,
                            template.type,
                            template.description,
                            `Automa 分类: ${template.automaCategory}`,
                            `Edit 组件: ${template.editComponent}`,
                            `Runner Handler: ${template.runnerHandler}`,
                            `文档: ${template.docsUrl}`,
                            '拖拽到画布可指定位置，点击可快速添加。',
                          ].join('\n')}
                        >
                          <Icon className="mt-0.5 h-3.5 w-3.5 shrink-0 text-[var(--color-accent)]" />
                          <span className="min-w-0 flex-1">
                            <span className="flex min-w-0 items-start justify-between gap-1">
                              <span className="min-w-0">
                                <span className="block truncate text-xs font-medium text-[var(--color-text-primary)]">{template.label}</span>
                                <span className="mt-0.5 block truncate font-mono text-[10px] text-[var(--color-text-muted)]">{template.type}</span>
                              </span>
                              <span className="flex shrink-0 items-center gap-0.5">
                                <BlockLibraryIconButton
                                  title={favorite ? '取消收藏' : '收藏'}
                                  active={favorite}
                                  onClick={() => toggleBlockFavorite(template.type)}
                                >
                                  <Star className="h-3 w-3" />
                                </BlockLibraryIconButton>
                                <BlockLibraryIconButton
                                  title={pinned ? '取消置顶' : '置顶'}
                                  active={pinned}
                                  onClick={() => toggleBlockPinned(template.type)}
                                >
                                  <Pin className="h-3 w-3" />
                                </BlockLibraryIconButton>
                                <BlockLibraryIconButton title="打开 Automa 文档" onClick={() => openBlockDocs(template)}>
                                  <BookOpen className="h-3 w-3" />
                                </BlockLibraryIconButton>
                              </span>
                            </span>
                            <span className="mt-1 flex flex-wrap items-center gap-1">
                              <span className="rounded bg-[var(--color-bg-secondary)] px-1.5 py-0.5 text-[10px] text-[var(--color-text-muted)]">{template.editComponent}</span>
                            </span>
                          </span>
                        </div>
                      )
                    })}
                  </div>
                ) : null}
              </div>
            ))}
          </div>
        </div>

        <div className="relative min-h-0 overflow-hidden">
          <div
            ref={canvasRef}
            tabIndex={0}
            className={[
              'relative h-full min-h-0 overflow-auto bg-[radial-gradient(circle_at_1px_1px,var(--color-border-muted)_1px,transparent_0)] outline-none [background-size:24px_24px] focus-visible:ring-2 focus-visible:ring-[var(--color-accent)]/30',
              isCanvasPanning ? 'cursor-grabbing' : selectionBox ? 'cursor-crosshair' : 'cursor-default',
            ].join(' ')}
            onDragOver={handleCanvasDragOver}
            onDrop={handleCanvasDrop}
            onKeyDown={handleCanvasKeyDown}
            onPointerDown={handleCanvasPointerDown}
            onPointerMove={event => {
              handleCanvasPointerMove(event)
              handleConnectPointerMove(event)
            }}
            onPointerUp={event => {
              stopCanvasSelection(event)
              stopCanvasPan(event)
              handleConnectPointerUp(event)
            }}
            onPointerCancel={event => {
              stopCanvasSelection(event)
              stopCanvasPan(event)
              handleConnectPointerCancel(event)
            }}
            onWheel={handleCanvasWheel}
            onScroll={syncCanvasViewport}
            onClick={event => {
              if (suppressCanvasClickClearRef.current) {
                suppressCanvasClickClearRef.current = false
                return
              }
              if (event.target === canvasRef.current) {
                clearCanvasSelection()
              }
            }}
          >
          <div className="pointer-events-none absolute left-3 top-3 z-30 inline-flex rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] px-2 py-1 text-[11px] font-medium text-[var(--color-text-muted)] shadow-sm">
            {Math.round(canvasZoom * 100)}% · 拖拽框选 · Alt/中键拖动画布
          </div>
          {selectedEdge ? (
            <div className="absolute right-3 top-3 z-30 w-64 rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3 text-xs shadow-lg">
              <div className="mb-2 flex items-center justify-between gap-2">
                <span className="font-semibold text-[var(--color-text-primary)]">连线</span>
                <span className="flex items-center gap-1">
                  <Button size="sm" variant="ghost" className="h-7 px-2" onClick={() => setEditingEdgeId(selectedEdge.id)}>
                    <Settings className="h-3.5 w-3.5" />
                    编辑
                  </Button>
                  <Button size="sm" variant="ghost" className="h-7 px-2 text-red-500 hover:text-red-600" onClick={() => deleteEdge(selectedEdge.id)}>
                    <Trash2 className="h-3.5 w-3.5" />
                    删除
                  </Button>
                </span>
              </div>
              <div className="space-y-1.5 text-[var(--color-text-muted)]">
                <div className="flex items-center justify-between gap-2">
                  <span>从</span>
                  <span className="truncate font-medium text-[var(--color-text-primary)]">{nodeLabel(definition, selectedEdge.source)}</span>
                </div>
                <div className="flex items-center justify-between gap-2">
                  <span>到</span>
                  <span className="truncate font-medium text-[var(--color-text-primary)]">{nodeLabel(definition, selectedEdge.target)}</span>
                </div>
                <div className="flex items-center justify-between gap-2">
                  <span>类型</span>
                  <span className="truncate font-medium text-[var(--color-text-primary)]">{edgeTypeLabel(selectedEdge.edgeType)}</span>
                </div>
                <div className="flex items-center justify-between gap-2">
                  <span>路径</span>
                  <span className="truncate font-medium text-[var(--color-text-primary)]">{edgePathStrategyLabel(selectedEdge.pathStrategy)}</span>
                </div>
                {selectedEdge.condition ? (
                  <div className="rounded-md bg-[var(--color-bg-secondary)] px-2 py-1.5">
                    <div className="text-[10px] text-[var(--color-text-muted)]">条件表达式</div>
                    <div className="mt-0.5 line-clamp-2 font-mono text-[11px] text-[var(--color-text-primary)]">{selectedEdge.condition}</div>
                  </div>
                ) : null}
              </div>
            </div>
          ) : null}
          <div style={{ width: canvasSize.width * canvasZoom, height: canvasSize.height * canvasZoom }}>
            <div
              className="relative"
              data-rpa-pan-surface="true"
              style={{
                width: canvasSize.width,
                height: canvasSize.height,
                transform: `scale(${canvasZoom})`,
                transformOrigin: '0 0',
              }}
              onClick={event => {
                if (suppressCanvasClickClearRef.current) {
                  suppressCanvasClickClearRef.current = false
                  return
                }
                if (event.target === event.currentTarget) {
                  clearCanvasSelection()
                }
              }}
            >
              <svg className="absolute left-0 top-0" width={canvasSize.width} height={canvasSize.height} aria-hidden="true">
                {renderedEdges.map(edge => {
                  const edgeColor = edgeStrokeColor(edge)
                  const edgeSelected = selectedEdgeId === edge.id
                  return (
                    <g key={edge.id}>
                      <path
                        data-rpa-edge-action="true"
                        d={edgePathD(edge)}
                        fill="none"
                        stroke="transparent"
                        strokeWidth="12"
                        strokeLinecap="round"
                        className="cursor-pointer"
                        onClick={event => {
                          event.stopPropagation()
                          setSelectedEdgeId(edge.id)
                          onSelectNode('')
                        }}
                      />
                      <path
                        d={edgePathD(edge)}
                        fill="none"
                        stroke={edgeColor}
                        strokeWidth={edgeSelected ? 3 : 2}
                        strokeDasharray={edgeStrokeDash(edge)}
                        strokeLinecap="round"
                        opacity={edgeSelected ? 0.95 : 0.72}
                        className="pointer-events-none drop-shadow-sm"
                      />
                      <path
                        d={edgePathD(edge)}
                        fill="none"
                        stroke={edgeColor}
                        strokeWidth={edgeSelected ? 4 : 3}
                        strokeDasharray="1 18"
                        strokeLinecap="round"
                        opacity={edgeSelected ? 0.95 : 0.8}
                        className="pointer-events-none"
                      >
                        <animate
                          attributeName="stroke-dashoffset"
                          values="0;-19"
                          dur={`${edgeMotionDuration(edge)}s`}
                          begin={`${edgeMotionDelay(edge)}s`}
                          repeatCount="indefinite"
                        />
                      </path>
                      {edgeLabel(edge) ? (
                        <text
                          x={edge.midX}
                          y={edge.midY - 8}
                          textAnchor="middle"
                          className="pointer-events-none fill-[var(--color-text-secondary)] text-[11px] font-medium"
                        >
                          {edgeLabel(edge)}
                        </text>
                      ) : null}
                    </g>
                  )
                })}
                {previewEdge ? (
                  <path
                    d={`M ${previewEdge.startX} ${previewEdge.startY} C ${previewEdge.midX} ${previewEdge.startY}, ${previewEdge.midX} ${previewEdge.currentY}, ${previewEdge.currentX} ${previewEdge.currentY}`}
                    fill="none"
                    stroke={edgeStrokeColor(previewEdge)}
                    strokeDasharray={edgeStrokeDash(previewEdge)}
                    strokeWidth="2.5"
                    strokeLinecap="round"
                    className="pointer-events-none"
                  >
                    <animate
                      attributeName="stroke-dashoffset"
                      values="0;-11"
                      dur="1.1s"
                      repeatCount="indefinite"
                    />
                  </path>
                ) : null}
              </svg>

              {selectionBox ? (
                <div
                  className="pointer-events-none absolute z-30 rounded border border-[var(--color-accent)] bg-[var(--color-accent)]/10"
                  style={selectionBoxStyle(selectionBox, canvasSize)}
                />
              ) : null}

              {renderedEdges.map(edge => selectedEdgeId === edge.id ? (
                <button
                  key={`delete-${edge.id}`}
                  type="button"
                  data-rpa-edge-action="true"
                  className="absolute z-20 flex h-7 w-7 items-center justify-center rounded-full border border-red-200 bg-[var(--color-bg-surface)] text-red-500 shadow-sm hover:bg-red-50"
                  style={{ left: edge.midX - 14, top: edge.midY - 14 }}
                  onClick={event => {
                    event.stopPropagation()
                    deleteEdge(edge.id)
                  }}
                  title="删除连线"
                >
                  <Trash2 className="h-3.5 w-3.5" />
                </button>
              ) : null)}

              {definition.nodes.map(node => {
                const template = blockTemplateFor(node.type)
                const Icon = template.icon
                const selected = node.id === selectedNodeId || selectedNodeIds.has(node.id)
                const disabled = isNodeDisabled(node)
                const breakpoint = isNodeBreakpoint(node)
                const note = nodeNote(node)
                const runStep = runStepByNodeId.get(node.id) || null
                const controlFlowNode = workflowNodeUsesControlFlowPorts(node)
                return (
                  <div
                    key={node.id}
                    data-rpa-node-id={node.id}
                    role="button"
                    tabIndex={0}
                    onPointerDown={event => handleNodePointerDown(event, node)}
                    onPointerMove={handleNodePointerMove}
                    onPointerUp={handleNodePointerUp}
                    onDoubleClick={() => {
                      setEditingNodeId(node.id)
                    }}
                    aria-pressed={selected}
                    className={[
                      'absolute flex min-h-[108px] w-[218px] cursor-grab select-none flex-col rounded-lg border bg-[var(--color-bg-surface)] px-3 py-2.5 text-left shadow-sm transition-[background-color,border-color,box-shadow] active:cursor-grabbing',
                      runStep ? runStepNodeClass(runStep.status) : '',
                      selected ? 'border-[var(--color-accent)] bg-[var(--color-accent)]/5 ring-2 ring-[var(--color-accent)] ring-offset-2 ring-offset-[var(--color-bg-primary)] shadow-lg' : runStep ? '' : 'border-[var(--color-border-default)]',
                      connectSourceId === node.id ? 'ring-2 ring-[var(--color-warning)]' : '',
                      breakpoint ? 'border-l-4 border-l-[var(--color-warning)]' : '',
                      disabled ? 'opacity-60' : '',
                    ].join(' ')}
                    style={{ left: node.x + canvasSize.offsetX, top: node.y + canvasSize.offsetY }}
                    title="拖动移动，双击编辑配置"
                  >
                    <span
                      className={[
                        'absolute -left-2 top-11 z-10 h-4 w-4 rounded-full border bg-[var(--color-bg-surface)] hover:border-[var(--color-accent)]',
                        connectSourceId && connectSourceId !== node.id ? 'border-[var(--color-warning)] ring-2 ring-[var(--color-warning)]/30' : 'border-[var(--color-border-default)]',
                      ].join(' ')}
                      role="button"
                      tabIndex={0}
                      title={connectSourceId ? '连接到此节点' : '输入端口'}
                      data-rpa-input-node-id={node.id}
                      onPointerDown={event => event.stopPropagation()}
                      onPointerUp={event => handleConnectPointerUp(event, node.id)}
                      onClick={event => handleInputPortClick(event, node.id)}
                    />
                    {controlFlowNode ? (
                      <>
                        {controlFlowOutputPorts.map(port => (
                          <span
                            key={port.edgeType}
                            className={[
                              'absolute -right-2 z-10 flex h-5 w-5 cursor-pointer items-center justify-center rounded-full border text-[10px] font-bold shadow-sm',
                              port.className,
                              connectSourceId === node.id && connectSourceEdgeType === port.edgeType ? 'ring-2 ring-[var(--color-warning)] ring-offset-1 ring-offset-[var(--color-bg-surface)]' : '',
                            ].join(' ')}
                            style={{ top: port.y - 10 }}
                            role="button"
                            tabIndex={0}
                            title={`${port.title}，拖拽连接到目标节点`}
                            data-rpa-output-node-id={node.id}
                            data-rpa-output-edge-type={port.edgeType}
                            onPointerDown={event => startConnectDrag(event, node.id, port.edgeType)}
                            onPointerMove={handleConnectPointerMove}
                            onPointerUp={handleConnectPointerUp}
                            onPointerCancel={handleConnectPointerCancel}
                          >
                            {port.label}
                          </span>
                        ))}
                      </>
                    ) : (
                      <span
                        className="absolute -right-2 top-11 z-10 h-4 w-4 cursor-pointer rounded-full border border-[var(--color-accent)] bg-[var(--color-accent)] shadow-sm"
                        role="button"
                        tabIndex={0}
                        title="从此节点开始连线"
                        data-rpa-output-node-id={node.id}
                        onPointerDown={event => startConnectDrag(event, node.id)}
                        onPointerMove={handleConnectPointerMove}
                        onPointerUp={handleConnectPointerUp}
                        onPointerCancel={handleConnectPointerCancel}
                      />
                    )}

                    {selected ? (
                      <span className="pointer-events-none absolute -right-2 -top-2 z-20 inline-flex h-6 items-center gap-1 rounded-full border border-[var(--color-accent)] bg-[var(--color-accent)] px-2 text-[10px] font-semibold text-white shadow-md">
                        <CheckCircle2 className="h-3 w-3" />
                        已选
                      </span>
                    ) : null}

                    {note ? (
                      <span className="mb-2 block max-h-12 overflow-hidden rounded-md bg-[var(--color-warning)]/10 px-2 py-1 text-[11px] leading-4 text-[var(--color-text-secondary)]">
                        {note}
                      </span>
                    ) : null}
                    {runStep ? (
                      <span className="mb-2 flex items-center justify-between gap-2 rounded-md bg-[var(--color-bg-secondary)] px-2 py-1 text-[11px] leading-4">
                        <span className={runStepTextClass(runStep.status)}>{designerStepStatusText(runStep.status)}</span>
                        <span className="text-[var(--color-text-muted)]">{runStep.durationMs}ms</span>
                      </span>
                    ) : null}
                    {breakpoint ? (
                      <span className="mb-2 inline-flex w-fit items-center gap-1 rounded-md bg-[var(--color-warning)]/15 px-2 py-1 text-[11px] font-medium text-[var(--color-warning)]">
                        <CircleDot className="h-3 w-3" />
                        断点
                      </span>
                    ) : null}

                    <span className="flex w-full items-start gap-3">
                      <span className={[
                        'flex h-9 w-9 shrink-0 items-center justify-center rounded-lg',
                        selected ? 'bg-[var(--color-accent)] text-white' : 'bg-[var(--color-accent-muted)] text-[var(--color-accent)]',
                      ].join(' ')}>
                        <Icon className="h-4 w-4" />
                      </span>
                      <span className="min-w-0 flex-1">
                        <span className="block truncate text-sm font-semibold text-[var(--color-text-primary)]">{node.label}</span>
                        <span className="mt-1 block truncate text-xs text-[var(--color-text-muted)]">{template.description}</span>
                        <span className="mt-1 block truncate font-mono text-[11px] text-[var(--color-text-muted)]">{node.type}</span>
                      </span>
                    </span>

                    <span className="mt-2 flex w-full items-center justify-between gap-1 border-t border-[var(--color-border-muted)] pt-2">
                      <span className="text-[10px] text-[var(--color-text-muted)]">{disabled ? '已禁用' : '已启用'}{breakpoint ? ' · 断点' : ''}</span>
                      <span className="flex items-center gap-1">
                        <NodeToolButton title="设置" onPointerDown={event => event.stopPropagation()} onClick={() => setEditingNodeId(node.id)}>
                          <Settings className="h-3.5 w-3.5" />
                        </NodeToolButton>
                        <NodeToolButton title={disabled ? '启用' : '禁用'} onPointerDown={event => event.stopPropagation()} onClick={() => toggleNodeEnabled(node)}>
                          {disabled ? <CheckCircle2 className="h-3.5 w-3.5" /> : <Power className="h-3.5 w-3.5" />}
                        </NodeToolButton>
                        <NodeToolButton title={breakpoint ? '取消断点' : '设置断点'} active={breakpoint} onPointerDown={event => event.stopPropagation()} onClick={() => toggleNodeBreakpoint(node)}>
                          <CircleDot className="h-3.5 w-3.5" />
                        </NodeToolButton>
                        <NodeToolButton title="运行当前节点" onPointerDown={event => event.stopPropagation()} onClick={() => onRunNode(node.id)}>
                          <Play className="h-3.5 w-3.5" />
                        </NodeToolButton>
                        <NodeToolButton title="删除" danger onPointerDown={event => event.stopPropagation()} onClick={() => deleteNode(node.id)}>
                          <Trash2 className="h-3.5 w-3.5" />
                        </NodeToolButton>
                      </span>
                    </span>
                  </div>
                )
              })}
            </div>
          </div>

          <NodeEditModal
            node={editingNode}
            definition={definition}
            onClose={() => setEditingNodeId('')}
            onUpdateLabel={updateNodeLabel}
            onUpdateConfig={updateNodeConfig}
            onDelete={deleteNode}
            onToggleEnabled={toggleNodeEnabled}
            onToggleBreakpoint={toggleNodeBreakpoint}
          />
          <EdgeEditModal
            edge={editingEdge}
            nodes={definition.nodes}
            onClose={() => setEditingEdgeId('')}
            onUpdate={updateEdge}
            onReconnect={reconnectEdge}
            onDelete={deleteEdge}
          />
          </div>
          <CanvasMiniMap
            definition={definition}
            canvasSize={canvasSize}
            selectedNodeIds={selectedNodeIds}
            selectedNodeId={selectedNodeId}
            viewport={canvasViewport}
            zoom={canvasZoom}
            onJump={jumpCanvasTo}
          />
        </div>
      </div>
    </div>
  )
}

function NodeToolButton({
  title,
  danger,
  active,
  children,
  onClick,
  onPointerDown,
}: {
  title: string
  danger?: boolean
  active?: boolean
  children: ReactNode
  onClick: () => void
  onPointerDown?: (event: ReactPointerEvent<HTMLButtonElement>) => void
}) {
  return (
    <button
      type="button"
      className={[
        'flex h-6 w-6 items-center justify-center rounded-md hover:bg-[var(--color-bg-muted)]',
        danger ? 'text-red-500 hover:text-red-600' : 'text-[var(--color-text-muted)] hover:text-[var(--color-text-primary)]',
        active ? 'bg-[var(--color-warning)]/15 text-[var(--color-warning)] hover:text-[var(--color-warning)]' : '',
      ].join(' ')}
      title={title}
      onPointerDown={onPointerDown}
      onClick={event => {
        event.stopPropagation()
        onClick()
      }}
    >
      {children}
    </button>
  )
}

function BlockLibraryIconButton({
  title,
  active,
  children,
  onClick,
}: {
  title: string
  active?: boolean
  children: ReactNode
  onClick: () => void
}) {
  return (
    <span
      role="button"
      tabIndex={0}
      className={[
        'inline-flex h-5 w-5 items-center justify-center rounded text-[var(--color-text-muted)] hover:bg-[var(--color-bg-surface)] hover:text-[var(--color-text-primary)]',
        active ? 'bg-[var(--color-warning)]/15 text-[var(--color-warning)]' : '',
      ].join(' ')}
      title={title}
      onPointerDown={event => event.stopPropagation()}
      onClick={event => {
        event.preventDefault()
        event.stopPropagation()
        onClick()
      }}
      onKeyDown={event => {
        if (event.key !== 'Enter' && event.key !== ' ') return
        event.preventDefault()
        event.stopPropagation()
        onClick()
      }}
    >
      {children}
    </span>
  )
}

function CanvasMiniMap({
  definition,
  canvasSize,
  selectedNodeIds,
  selectedNodeId,
  viewport,
  zoom,
  onJump,
}: {
  definition: WorkflowDefinition
  canvasSize: CanvasSize
  selectedNodeIds: Set<string>
  selectedNodeId: string
  viewport: CanvasViewportState
  zoom: number
  onJump: (x: number, y: number) => void
}) {
  const mapWidth = 184
  const mapHeight = 126
  const scaleX = mapWidth / Math.max(canvasWidth, canvasSize.width)
  const scaleY = mapHeight / Math.max(canvasHeight, canvasSize.height)
  const viewportRect = {
    left: clamp((viewport.scrollLeft / zoom) * scaleX, 0, mapWidth),
    top: clamp((viewport.scrollTop / zoom) * scaleY, 0, mapHeight),
    width: clamp((viewport.clientWidth / zoom) * scaleX, 8, mapWidth),
    height: clamp((viewport.clientHeight / zoom) * scaleY, 8, mapHeight),
  }

  function jumpFromPointer(event: ReactPointerEvent<HTMLDivElement>) {
    const rect = event.currentTarget.getBoundingClientRect()
    const x = clamp((event.clientX - rect.left) / scaleX, 0, canvasSize.width)
    const y = clamp((event.clientY - rect.top) / scaleY, 0, canvasSize.height)
    onJump(x - canvasSize.offsetX, y - canvasSize.offsetY)
  }

  function handlePointerDown(event: ReactPointerEvent<HTMLDivElement>) {
    if (event.button !== 0) return
    jumpFromPointer(event)
  }

  return (
    <div className="absolute bottom-3 right-3 z-30 rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-2 shadow-lg">
      <div className="mb-1.5 flex items-center justify-between gap-3 text-[10px] font-medium text-[var(--color-text-muted)]">
        <span>迷你地图</span>
        <span>{definition.nodes.length} 节点</span>
      </div>
      <div
        className="relative cursor-pointer overflow-hidden rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)]"
        style={{ width: mapWidth, height: mapHeight }}
        onPointerDown={handlePointerDown}
        onPointerMove={event => {
          if (event.buttons !== 1) return
          jumpFromPointer(event)
        }}
      >
        {definition.edges.map(edge => {
          const source = definition.nodes.find(node => node.id === edge.source)
          const target = definition.nodes.find(node => node.id === edge.target)
          if (!source || !target) return null
          const startX = (source.x + canvasSize.offsetX + workflowNodeOutputX) * scaleX
          const startY = (source.y + canvasSize.offsetY + workflowNodeOutputPortY(source, edge.edgeType)) * scaleY
          const endX = (target.x + canvasSize.offsetX + workflowNodeInputX) * scaleX
          const endY = (target.y + canvasSize.offsetY + workflowNodePortY) * scaleY
          return (
            <svg key={edge.id} className="pointer-events-none absolute inset-0" width={mapWidth} height={mapHeight} aria-hidden="true">
              <path
                d={`M ${startX} ${startY} C ${(startX + endX) / 2} ${startY}, ${(startX + endX) / 2} ${endY}, ${endX} ${endY}`}
                fill="none"
                stroke="var(--color-border-default)"
                strokeWidth="1"
              />
            </svg>
          )
        })}
        {definition.nodes.map(node => {
          const selected = selectedNodeIds.has(node.id) || selectedNodeId === node.id
          return (
            <div
              key={node.id}
              className={[
                'absolute rounded-sm border',
                selected ? 'border-[var(--color-warning)] bg-[var(--color-warning)]' : 'border-[var(--color-accent)] bg-[var(--color-accent)]/60',
              ].join(' ')}
              style={{
                left: (node.x + canvasSize.offsetX) * scaleX,
                top: (node.y + canvasSize.offsetY) * scaleY,
                width: Math.max(workflowNodeWidth * scaleX, 8),
                height: Math.max(workflowNodeHeight * scaleY, 6),
              }}
              title={node.label}
            />
          )
        })}
        <div
          className="pointer-events-none absolute rounded-sm border border-[var(--color-warning)] bg-[var(--color-warning)]/10"
          style={viewportRect}
        />
      </div>
    </div>
  )
}

function NodeEditModal({
  node,
  definition,
  onClose,
  onUpdateLabel,
  onUpdateConfig,
  onDelete,
  onToggleEnabled,
  onToggleBreakpoint,
}: {
  node: WorkflowNode | null
  definition: WorkflowDefinition
  onClose: () => void
  onUpdateLabel: (nodeId: string, value: string) => void
  onUpdateConfig: (nodeId: string, key: string, value: unknown) => void
  onDelete: (nodeId: string) => void
  onToggleEnabled: (node: WorkflowNode) => void
  onToggleBreakpoint: (node: WorkflowNode) => void
}) {
  if (!node) return null
  const disabled = isNodeDisabled(node)
  const breakpoint = isNodeBreakpoint(node)
  const template = blockTemplateFor(node.type)
  const noteKey = node.type === 'note' ? 'note' : 'description'
  const modalWidth = node.type === 'trigger' ? '860px' : '680px'
  const skippedConfigKeys = node.type === 'trigger' ? ['disableBlock', 'debugBreakpoint', noteKey, ...triggerConfigKeys] : ['disableBlock', 'debugBreakpoint', noteKey]

  return (
    <Modal
      open={Boolean(node)}
      onClose={onClose}
      title={`编辑 ${node.label || template.label}`}
      width={modalWidth}
      footer={
        <>
          <Button type="button" variant="secondary" onClick={() => onToggleBreakpoint(node)}>
            <CircleDot className="h-4 w-4" />
            {breakpoint ? '取消断点' : '设置断点'}
          </Button>
          <Button type="button" variant="secondary" onClick={() => onToggleEnabled(node)}>
            {disabled ? <CheckCircle2 className="h-4 w-4" /> : <Power className="h-4 w-4" />}
            {disabled ? '启用节点' : '禁用节点'}
          </Button>
          <Button type="button" variant="ghost" className="text-red-500 hover:text-red-600" onClick={() => {
            onDelete(node.id)
            onClose()
          }}>
            <Trash2 className="h-4 w-4" />
            删除
          </Button>
          <Button type="button" onClick={onClose}>完成</Button>
        </>
      }
    >
      <div className="space-y-4">
        <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] px-3 py-2">
          <div className="text-xs text-[var(--color-text-muted)]">节点类型 ID</div>
          <div className="mt-1 font-mono text-xs text-[var(--color-text-primary)]">{node.type}</div>
        </div>
        <FormItem label="节点名称">
          <Input value={node.label} onChange={event => onUpdateLabel(node.id, event.target.value)} />
        </FormItem>
        <FormItem label="调试断点">
          <Select
            value={breakpoint ? 'true' : 'false'}
            onChange={event => onUpdateConfig(node.id, 'debugBreakpoint', event.target.value === 'true')}
            options={[
              { value: 'false', label: '关闭' },
              { value: 'true', label: '开启，运行到此节点前暂停' },
            ]}
          />
        </FormItem>
        <FormItem label="卡片注释">
          <Textarea
            value={configToText(node.config[noteKey])}
            onChange={event => onUpdateConfig(node.id, noteKey, event.target.value)}
            rows={3}
            placeholder="显示在节点卡片上方"
          />
        </FormItem>
        {node.type === 'trigger' ? (
          <TriggerBlockEditor node={node} onUpdateConfig={(key, value) => onUpdateConfig(node.id, key, value)} />
        ) : null}
        <div className="grid gap-3 md:grid-cols-2">
          <ConfigFields node={node} definition={definition} skipKeys={skippedConfigKeys} onChange={(key, value) => onUpdateConfig(node.id, key, value)} />
        </div>
      </div>
    </Modal>
  )
}

function EdgeEditModal({
  edge,
  nodes,
  onClose,
  onUpdate,
  onReconnect,
  onDelete,
}: {
  edge: RenderedEdge | null
  nodes: WorkflowNode[]
  onClose: () => void
  onUpdate: (edgeId: string, patch: Partial<WorkflowEdge>) => void
  onReconnect: (edgeId: string, source: string, target: string) => void
  onDelete: (edgeId: string) => void
}) {
  if (!edge) return null
  const nodeOptions = nodes.map(node => ({ value: node.id, label: `${node.label || blockTemplateFor(node.type).label} (${node.type})` }))

  return (
    <Modal
      open={Boolean(edge)}
      onClose={onClose}
      title="编辑连线"
      width="720px"
      footer={
        <>
          <Button type="button" variant="ghost" className="text-red-500 hover:text-red-600" onClick={() => {
            onDelete(edge.id)
            onClose()
          }}>
            <Trash2 className="h-4 w-4" />
            删除连线
          </Button>
          <Button type="button" onClick={onClose}>完成</Button>
        </>
      }
    >
      <div className="space-y-4">
        <section className="rounded-lg border border-[var(--color-border-muted)] p-3">
          <div className="mb-3 text-sm font-semibold text-[var(--color-text-primary)]">重连</div>
          <div className="grid gap-3 md:grid-cols-2">
            <FormItem label="起点节点">
              <Select
                value={edge.source}
                onChange={event => onReconnect(edge.id, event.target.value, edge.target)}
                options={nodeOptions}
              />
            </FormItem>
            <FormItem label="终点节点">
              <Select
                value={edge.target}
                onChange={event => onReconnect(edge.id, edge.source, event.target.value)}
                options={nodeOptions}
              />
            </FormItem>
          </div>
        </section>

        <section className="rounded-lg border border-[var(--color-border-muted)] p-3">
          <div className="mb-3 text-sm font-semibold text-[var(--color-text-primary)]">边属性</div>
          <div className="grid gap-3 md:grid-cols-2">
            <FormItem label="连线标签">
              <Input value={edge.label || ''} placeholder="例如 success / false / retry" onChange={event => onUpdate(edge.id, { label: event.target.value })} />
            </FormItem>
            <FormItem label="连线类型">
              <Select
                value={edge.edgeType || 'normal'}
                onChange={event => onUpdate(edge.id, { edgeType: event.target.value as WorkflowEdgeType })}
                options={edgeTypeOptions}
              />
            </FormItem>
            <FormItem label="路径策略">
              <Select
                value={edge.pathStrategy || 'bezier'}
                onChange={event => onUpdate(edge.id, { pathStrategy: event.target.value as WorkflowEdgePathStrategy })}
                options={edgePathStrategyOptions}
              />
            </FormItem>
            <FormItem label="连线 ID">
              <Input value={edge.id} disabled />
            </FormItem>
            <FormItem label="条件表达式" className="md:col-span-2" hint="Phase 4 仅保存设计配置；Phase 5 runner 接入后解释执行。">
              <Textarea
                value={edge.condition || ''}
                rows={4}
                placeholder='例如 {{status}} === "ok"'
                onChange={event => onUpdate(edge.id, { condition: event.target.value })}
              />
            </FormItem>
            <FormItem label="备注" className="md:col-span-2">
              <Textarea
                value={edge.description || ''}
                rows={3}
                placeholder="说明这条边的用途、分支含义或失败路径。"
                onChange={event => onUpdate(edge.id, { description: event.target.value })}
              />
            </FormItem>
          </div>
        </section>
      </div>
    </Modal>
  )
}

function TriggerBlockEditor({
  node,
  onUpdateConfig,
}: {
  node: WorkflowNode
  onUpdateConfig: (key: string, value: unknown) => void
}) {
  const [triggerTypeToAdd, setTriggerTypeToAdd] = useState(workflowTriggerTypes[0]?.value || 'interval')
  const triggers = configArray<WorkflowTriggerItem>(node.config.triggers).map(normalizeWorkflowTrigger)
  const parameters = configArray<WorkflowParameterItem>(node.config.parameters).map(normalizeWorkflowParameter)
  const preferParamsInTab = configToBool(node.config.preferParamsInTab)

  function saveTriggers(nextTriggers: WorkflowTriggerItem[]) {
    onUpdateConfig('triggers', nextTriggers)
  }

  function saveParameters(nextParameters: WorkflowParameterItem[]) {
    onUpdateConfig('parameters', nextParameters)
  }

  function addTrigger() {
    const meta = workflowTriggerTypes.find(item => item.value === triggerTypeToAdd) || workflowTriggerTypes[0]
    if (!meta) return
    if (meta.onlyOne && triggers.some(trigger => trigger.type === meta.value)) {
      toast.info('该触发类型只能添加一次')
      return
    }
    saveTriggers([...triggers, {
      id: makeShortID('trigger'),
      type: meta.value,
      data: cloneConfig(meta.data),
    }])
  }

  function updateTrigger(index: number, patch: WorkflowNodeConfig | null) {
    saveTriggers(triggers.map((trigger, triggerIndex) => triggerIndex === index
      ? { ...trigger, data: patch === null ? null : { ...(trigger.data || {}), ...patch } }
      : trigger))
  }

  function deleteTrigger(index: number) {
    saveTriggers(triggers.filter((_, triggerIndex) => triggerIndex !== index))
  }

  function addParameter() {
    saveParameters([...parameters, {
      name: 'param',
      type: 'string',
      description: '',
      defaultValue: '',
      placeholder: '文本',
      data: { required: false, masks: [], useMask: false, unmaskValue: false },
    }])
  }

  function updateParameter(index: number, patch: Partial<WorkflowParameterItem>) {
    saveParameters(parameters.map((parameter, parameterIndex) => parameterIndex === index
      ? normalizeWorkflowParameter({ ...parameter, ...patch })
      : parameter))
  }

  function deleteParameter(index: number) {
    saveParameters(parameters.filter((_, parameterIndex) => parameterIndex !== index))
  }

  return (
    <div className="space-y-4">
      <section className="rounded-lg border border-[var(--color-border-muted)] p-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <div className="text-sm font-semibold text-[var(--color-text-primary)]">编辑触发器</div>
            <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">{triggers.length} 个触发器</div>
          </div>
          <div className="flex items-center gap-2">
            <Select
              className="h-8 min-w-[150px] text-xs"
              value={triggerTypeToAdd}
              onChange={event => setTriggerTypeToAdd(event.target.value)}
              options={workflowTriggerTypes.map(item => ({ value: item.value, label: item.label }))}
            />
            <Button size="sm" variant="secondary" onClick={addTrigger}>
              <Plus className="h-3.5 w-3.5" />
              添加触发器
            </Button>
          </div>
        </div>

        <div className="mt-3 space-y-2">
          {triggers.length === 0 ? (
            <div className="rounded-lg border border-dashed border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] px-3 py-6 text-center text-sm text-[var(--color-text-muted)]">
              暂无触发器
            </div>
          ) : triggers.map((trigger, index) => {
            const triggerLabel = workflowTriggerTypes.find(item => item.value === trigger.type)?.label || trigger.type
            return (
              <div key={trigger.id || `${trigger.type}-${index}`} className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)]">
                <div className="flex items-center justify-between gap-3 border-b border-[var(--color-border-muted)] px-3 py-2">
                  <div className="min-w-0">
                    <div className="truncate text-sm font-medium text-[var(--color-text-primary)]">{triggerLabel}</div>
                    <div className="truncate font-mono text-[10px] text-[var(--color-text-muted)]">{trigger.type}</div>
                  </div>
                  <Button size="sm" variant="ghost" className="text-red-500 hover:text-red-600" onClick={() => deleteTrigger(index)}>
                    <Trash2 className="h-3.5 w-3.5" />
                    删除
                  </Button>
                </div>
                <div className="p-3">
                  <WorkflowTriggerForm
                    trigger={trigger}
                    onChange={patch => updateTrigger(index, patch)}
                  />
                </div>
              </div>
            )
          })}
        </div>
      </section>

      <section className="rounded-lg border border-[var(--color-border-muted)] p-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <div className="text-sm font-semibold text-[var(--color-text-primary)]">参数</div>
            <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">{parameters.length} 个参数</div>
          </div>
          <div className="flex items-center gap-2">
            <Select
              className="h-8 min-w-[140px] text-xs"
              value={preferParamsInTab ? 'true' : 'false'}
              onChange={event => onUpdateConfig('preferParamsInTab', event.target.value === 'true')}
              options={[
                { value: 'false', label: '优先弹框' },
                { value: 'true', label: '优先页面内' },
              ]}
            />
            <Button size="sm" variant="secondary" onClick={addParameter}>
              <Plus className="h-3.5 w-3.5" />
              添加参数
            </Button>
          </div>
        </div>

        <div className="mt-3 space-y-3">
          {parameters.length === 0 ? (
            <div className="rounded-lg border border-dashed border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] px-3 py-6 text-center text-sm text-[var(--color-text-muted)]">
              暂无参数
            </div>
          ) : parameters.map((parameter, index) => (
            <div key={`${parameter.name}-${index}`} className="rounded-lg border border-[var(--color-border-muted)] p-3">
              <div className="grid gap-3 md:grid-cols-[minmax(0,1fr)_150px_minmax(0,1fr)]">
                <FormItem label="名称">
                  <Input value={parameter.name} onChange={event => updateParameter(index, { name: event.target.value.replace(/\s/g, '_') })} />
                </FormItem>
                <FormItem label="类型">
                  <Select
                    value={parameter.type}
                    onChange={event => updateParameter(index, { type: event.target.value, data: defaultParameterData(event.target.value) })}
                    options={workflowParameterTypes.map(item => ({ value: item.value, label: item.label }))}
                  />
                </FormItem>
                <FormItem label="占位提示">
                  <Input value={parameter.placeholder} onChange={event => updateParameter(index, { placeholder: event.target.value })} />
                </FormItem>
              </div>
              <div className="mt-3 grid gap-3 md:grid-cols-[minmax(0,1fr)_130px]">
                <FormItem label="默认值">
                  {parameter.type === 'checkbox' ? (
                    <Select
                      value={configToBool(parameter.defaultValue) ? 'true' : 'false'}
                      onChange={event => updateParameter(index, { defaultValue: event.target.value === 'true' })}
                      options={booleanOptions}
                    />
                  ) : (
                    <Input
                      value={configToText(parameter.defaultValue)}
                      type={parameter.type === 'number' ? 'number' : 'text'}
                      onChange={event => updateParameter(index, { defaultValue: parameter.type === 'number' ? Number(event.target.value || 0) : event.target.value })}
                    />
                  )}
                </FormItem>
                <FormItem label="是否必填">
                  <Select
                    value={configToBool(parameter.data?.required) ? 'true' : 'false'}
                    onChange={event => updateParameter(index, { data: { ...parameter.data, required: event.target.value === 'true' } })}
                    options={booleanOptions}
                  />
                </FormItem>
              </div>
              <div className="mt-3 grid gap-3 md:grid-cols-[minmax(0,1fr)_90px]">
                <FormItem label="说明">
                  <Textarea value={parameter.description} rows={2} onChange={event => updateParameter(index, { description: event.target.value })} />
                </FormItem>
                <div className="flex items-end">
                  <Button size="sm" variant="ghost" className="mb-1 text-red-500 hover:text-red-600" onClick={() => deleteParameter(index)}>
                    <Trash2 className="h-3.5 w-3.5" />
                    删除
                  </Button>
                </div>
              </div>
            </div>
          ))}
        </div>
      </section>
    </div>
  )
}

function WorkflowTriggerForm({
  trigger,
  onChange,
}: {
  trigger: WorkflowTriggerItem
  onChange: (patch: WorkflowNodeConfig | null) => void
}) {
  const data = trigger.data || {}

  if (trigger.type === 'interval') {
    const fixedDelay = configToBool(data.fixedDelay)
    return (
      <div className="grid gap-3 md:grid-cols-3">
        <FormItem label="间隔秒数">
          <Input type="number" min={1} max={360} value={configToText(data.interval || 60)} onChange={event => onChange({ interval: clamp(Number(event.target.value || 1), 1, 360) })} />
        </FormItem>
        {!fixedDelay ? (
          <FormItem label="随机延迟秒数">
            <Input type="number" min={0} max={20} value={configToText(data.delay || 5)} onChange={event => onChange({ delay: clamp(Number(event.target.value || 0), 0, 20) })} />
          </FormItem>
        ) : null}
        <FormItem label="固定延迟">
          <Select
            value={fixedDelay ? 'true' : 'false'}
            onChange={event => onChange({ fixedDelay: event.target.value === 'true' })}
            options={booleanOptions}
          />
        </FormItem>
      </div>
    )
  }

  if (trigger.type === 'cron-job') {
    return (
      <FormItem label="Cron 表达式">
        <Input value={configToText(data.expression)} placeholder="0 15 10 ? * *" onChange={event => onChange({ expression: event.target.value })} />
      </FormItem>
    )
  }

  if (trigger.type === 'context-menu') {
    const selectedTypes = configArray<string>(data.contextTypes)
    return (
      <div className="space-y-3">
        <FormItem label="右键菜单名称">
          <Input value={configToText(data.contextMenuName)} onChange={event => onChange({ contextMenuName: event.target.value })} />
        </FormItem>
        <div>
          <div className="mb-2 text-xs font-medium text-[var(--color-text-muted)]">显示位置</div>
          <div className="flex flex-wrap gap-2">
            {contextMenuTypes.map(type => (
              <ToggleChip
                key={type.value}
                active={selectedTypes.includes(type.value)}
                label={type.label}
                onClick={() => onChange({ contextTypes: toggleArrayValue(selectedTypes, type.value) })}
              />
            ))}
          </div>
        </div>
      </div>
    )
  }

  if (trigger.type === 'date') {
    return (
      <div className="grid gap-3 md:grid-cols-2">
        <FormItem label="日期">
          <Input type="date" value={configToText(data.date)} onChange={event => onChange({ date: event.target.value })} />
        </FormItem>
        <FormItem label="时间">
          <Input type="time" step={1} value={configToText(data.time || '00:00')} onChange={event => onChange({ time: event.target.value || '00:00' })} />
        </FormItem>
      </div>
    )
  }

  if (trigger.type === 'specific-day') {
    const days = normalizeSpecificDays(data.days)
    return (
      <div className="space-y-3">
        <div>
          <div className="mb-2 text-xs font-medium text-[var(--color-text-muted)]">星期</div>
          <div className="flex flex-wrap gap-2">
            {weekDays.map(day => (
              <ToggleChip
                key={day.value}
                active={days.some(item => item.id === day.value)}
                label={day.label}
                onClick={() => onChange({ days: toggleSpecificDay(days, day.value, configToText(data.time || '00:00')) })}
              />
            ))}
          </div>
        </div>
        <FormItem label="时间">
          <Input type="time" step={1} value={configToText(data.time || '00:00')} onChange={event => onChange({ time: event.target.value || '00:00' })} />
        </FormItem>
      </div>
    )
  }

  if (trigger.type === 'visit-web') {
    return (
      <div className="space-y-3">
        <FormItem label="网址">
          <Input value={configToText(data.url)} onChange={event => onChange({ url: event.target.value })} />
        </FormItem>
        <div className="grid gap-3 md:grid-cols-2">
          <FormItem label="使用正则">
            <Select
              value={configToBool(data.isUrlRegex) ? 'true' : 'false'}
              onChange={event => onChange({ isUrlRegex: event.target.value === 'true' })}
              options={booleanOptions}
            />
          </FormItem>
          <FormItem label="支持 SPA 页面">
            <Select
              value={configToBool(data.supportSPA) ? 'true' : 'false'}
              onChange={event => onChange({ supportSPA: event.target.value === 'true' })}
              options={booleanOptions}
            />
          </FormItem>
        </div>
      </div>
    )
  }

  if (trigger.type === 'keyboard-shortcut') {
    return (
      <div className="grid gap-3 md:grid-cols-[minmax(0,1fr)_180px]">
        <FormItem label="快捷键">
          <Input value={configToText(data.shortcut)} placeholder="Ctrl+Shift+K" onChange={event => onChange({ shortcut: event.target.value })} />
        </FormItem>
        <FormItem label="输入框内生效">
          <Select
            value={configToBool(data.activeInInput) ? 'true' : 'false'}
            onChange={event => onChange({ activeInInput: event.target.value === 'true' })}
            options={booleanOptions}
          />
        </FormItem>
      </div>
    )
  }

  return (
    <div className="rounded-lg bg-[var(--color-bg-secondary)] px-3 py-3 text-xs text-[var(--color-text-muted)]">
      无附加配置
    </div>
  )
}

function ToggleChip({ active, label, onClick }: { active: boolean; label: string; onClick: () => void }) {
  return (
    <button
      type="button"
      className={[
        'rounded-md border px-2.5 py-1 text-xs transition-colors',
        active
          ? 'border-[var(--color-accent)] bg-[var(--color-accent-muted)] text-[var(--color-accent)]'
          : 'border-[var(--color-border-muted)] text-[var(--color-text-secondary)] hover:bg-[var(--color-bg-muted)]',
      ].join(' ')}
      onClick={event => {
        event.stopPropagation()
        onClick()
      }}
    >
      {label}
    </button>
  )
}

function WorkflowParametersField({
  value,
  onChange,
}: {
  value: unknown
  onChange: (value: WorkflowParameterItem[]) => void
}) {
  const parameters = configArray<WorkflowParameterItem>(value).map(normalizeWorkflowParameter)

  function addParameter() {
    onChange([...parameters, {
      name: 'param',
      type: 'string',
      description: '',
      defaultValue: '',
      placeholder: '文本',
      data: defaultParameterData('string'),
    }])
  }

  function updateParameter(index: number, patch: Partial<WorkflowParameterItem>) {
    onChange(parameters.map((parameter, parameterIndex) => parameterIndex === index
      ? normalizeWorkflowParameter({ ...parameter, ...patch })
      : parameter))
  }

  function deleteParameter(index: number) {
    onChange(parameters.filter((_, parameterIndex) => parameterIndex !== index))
  }

  return (
    <div className="space-y-2 md:col-span-2">
      {parameters.length === 0 ? (
        <div className="rounded-lg border border-dashed border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] px-3 py-4 text-center text-xs text-[var(--color-text-muted)]">
          暂无参数
        </div>
      ) : parameters.map((parameter, index) => (
        <div key={`${parameter.name}-${index}`} className="rounded-lg border border-[var(--color-border-muted)] p-3">
          <div className="grid gap-2 md:grid-cols-[minmax(0,1fr)_140px]">
            <Input value={parameter.name} placeholder="参数名称" onChange={event => updateParameter(index, { name: event.target.value.replace(/\s/g, '_') })} />
            <Select
              value={parameter.type}
              onChange={event => updateParameter(index, { type: event.target.value, data: defaultParameterData(event.target.value), defaultValue: defaultParameterValue(event.target.value) })}
              options={workflowParameterTypes.map(item => ({ value: item.value, label: item.label }))}
            />
          </div>
          <div className="mt-2 grid gap-2 md:grid-cols-2">
            <Input value={parameter.placeholder} placeholder="占位提示" onChange={event => updateParameter(index, { placeholder: event.target.value })} />
            {parameter.type === 'checkbox' ? (
              <Select
                value={configToBool(parameter.defaultValue) ? 'true' : 'false'}
                onChange={event => updateParameter(index, { defaultValue: event.target.value === 'true' })}
                options={[
                  { value: 'false', label: '默认否' },
                  { value: 'true', label: '默认是' },
                ]}
              />
            ) : (
              <Input
                value={configToText(parameter.defaultValue)}
                type={parameter.type === 'number' ? 'number' : 'text'}
                placeholder="默认值"
                onChange={event => updateParameter(index, { defaultValue: parameter.type === 'number' ? Number(event.target.value || 0) : event.target.value })}
              />
            )}
          </div>
          <div className="mt-2 grid gap-2 md:grid-cols-[minmax(0,1fr)_110px_80px]">
            <Textarea value={parameter.description} rows={2} placeholder="说明" onChange={event => updateParameter(index, { description: event.target.value })} />
            <Select
              value={configToBool(parameter.data?.required) ? 'true' : 'false'}
              onChange={event => updateParameter(index, { data: { ...parameter.data, required: event.target.value === 'true' } })}
              options={[
                { value: 'false', label: '可选' },
                { value: 'true', label: '必填' },
              ]}
            />
            <Button size="sm" variant="ghost" className="text-red-500 hover:text-red-600" onClick={() => deleteParameter(index)}>
              <Trash2 className="h-3.5 w-3.5" />
              删除
            </Button>
          </div>
        </div>
      ))}
      <Button size="sm" variant="secondary" onClick={addParameter}>
        <Plus className="h-3.5 w-3.5" />
        添加参数
      </Button>
    </div>
  )
}

function NodeConfigPanel({
  workflow,
  definition,
  designerRun,
  designerStorage,
  node,
  onSaveMeta,
  onDefinitionChange,
  onSelectNode,
}: {
  workflow: ProtoRpaWorkflow | null
  definition: WorkflowDefinition
  designerRun: ProtoRpaDesignerRunResult | null
  designerStorage: ProtoRpaDesignerStorageSnapshot | null
  node: WorkflowNode | null
  onSaveMeta: (input?: Partial<ProtoRpaWorkflowInput>) => Promise<void>
  onDefinitionChange: DefinitionChangeHandler
  onSelectNode: (nodeId: string) => void
}) {
  const [name, setName] = useState('')
  const [remark, setRemark] = useState('')
  const [packageOptions, setPackageOptions] = useState<ConfigFieldOption[]>([])
  const exportPreviewContext = useMemo<ExportPreviewRuntimeContext>(() => ({
    storage: resolveDesignerStorage(designerStorage, designerRun),
    run: designerRun,
  }), [designerRun, designerStorage])

  useEffect(() => {
    setName(workflow?.name || '')
    setRemark(workflow?.remark || '')
  }, [workflow?.name, workflow?.remark, workflow?.workflowId])

  useEffect(() => {
    if (!workflow?.workflowId) {
      setPackageOptions([])
      return
    }
    const targetWorkflowId = workflow.workflowId
    let cancelled = false
    async function loadPackageOptions() {
      try {
        const packages = await listRpaDesignerPackages(targetWorkflowId)
        if (cancelled) return
        setPackageOptions(packages.map(item => ({
          value: item.packageId,
          label: `${item.name} / ${designerPackageTypeText(item.packageType)} / ${item.nodeCount} 节点`,
        })))
      } catch (error) {
        if (!cancelled) toast.error(errorToMessage(error, '加载 Designer 包引用失败'))
      }
    }
    void loadPackageOptions()
    return () => {
      cancelled = true
    }
  }, [workflow?.workflowId])

  function updateNodeConfig(key: string, value: unknown) {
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
            <ConfigFields node={node} definition={definition} packageOptions={packageOptions} exportPreviewContext={exportPreviewContext} onChange={updateNodeConfig} />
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

function ConfigFields({
  node,
  definition,
  skipKeys = [],
  packageOptions = [],
  exportPreviewContext,
  onChange,
}: {
  node: WorkflowNode
  definition?: WorkflowDefinition
  skipKeys?: string[]
  packageOptions?: ConfigFieldOption[]
  exportPreviewContext?: ExportPreviewRuntimeContext
  onChange: (key: string, value: unknown) => void
}) {
  const config = { ...blockTemplateFor(node.type).defaultConfig, ...node.config }
  const layout = blockEditLayouts[node.type]
  const editorContext = useMemo(() => createConfigEditorContext(definition, node), [definition, node])
  const allKeys = Object.keys(config).filter(key => !skipKeys.includes(key))
  if (allKeys.length === 0 && !layout) {
    return <div className="rounded-lg bg-[var(--color-bg-secondary)] px-3 py-3 text-xs text-[var(--color-text-muted)]">该节点暂无配置项。</div>
  }

  const handledKeys = new Set<string>()
  const visibleSections = (layout || []).map(section => ({
    ...section,
    fields: section.fields.filter(field => {
      handledKeys.add(field.key)
      return !skipKeys.includes(field.key) && (!field.visible || field.visible(config, node))
    }),
  })).filter(section => section.fields.length > 0)
  const advancedKeys = allKeys.filter(key => !handledKeys.has(key))
  const advancedFields = advancedKeys.map(key => defaultConfigField(key, config[key]))

  return (
    <div className="space-y-3 md:col-span-2">
      {visibleSections.length > 0 ? visibleSections.map(section => (
        <ConfigFieldSectionView
          key={section.title}
          section={section}
          config={config}
          editorContext={editorContext}
          packageOptions={packageOptions}
          exportPreviewContext={exportPreviewContext}
          onChange={onChange}
        />
      )) : null}

      {advancedFields.length > 0 ? (
        <ConfigFieldSectionView
          section={{
            title: visibleSections.length > 0 ? '高级字段' : '配置字段',
            description: visibleSections.length > 0 ? '暂未专用化的 Automa data 字段保留在这里，避免丢失兼容信息。' : undefined,
            fields: advancedFields,
          }}
          config={config}
          editorContext={editorContext}
          packageOptions={packageOptions}
          exportPreviewContext={exportPreviewContext}
          onChange={onChange}
        />
      ) : null}
    </div>
  )
}

function ConfigFieldSectionView({
  section,
  config,
  editorContext,
  packageOptions = [],
  exportPreviewContext,
  onChange,
}: {
  section: ConfigFieldSection
  config: WorkflowNodeConfig
  editorContext: ConfigEditorContext
  packageOptions?: ConfigFieldOption[]
  exportPreviewContext?: ExportPreviewRuntimeContext
  onChange: (key: string, value: unknown) => void
}) {
  return (
    <section className="rounded-lg border border-[var(--color-border-muted)] p-3">
      <div className="mb-3">
        <div className="text-sm font-semibold text-[var(--color-text-primary)]">{displayText(section.title)}</div>
        {section.description ? <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">{displayText(section.description)}</div> : null}
      </div>
      <div className="grid gap-3 md:grid-cols-2">
        {section.fields.map(field => (
          <ConfigFieldView
            key={field.key}
            field={field}
            value={config[field.key]}
            config={config}
            editorContext={editorContext}
            packageOptions={packageOptions}
            exportPreviewContext={exportPreviewContext}
            onChange={onChange}
          />
        ))}
      </div>
    </section>
  )
}

function ConfigFieldView({
  field,
  value,
  config,
  editorContext,
  packageOptions = [],
  exportPreviewContext,
  onChange,
}: {
  field: ConfigFieldDefinition
  value: unknown
  config: WorkflowNodeConfig
  editorContext: ConfigEditorContext
  packageOptions?: ConfigFieldOption[]
  exportPreviewContext?: ExportPreviewRuntimeContext
  onChange: (key: string, value: unknown) => void
}) {
  const kind = field.kind || inferConfigFieldKind(field.key, value)
  const error = validateConfigField(field, value)
  const className = field.span === 'full' || ['parameters', 'json', 'object-list', 'string-list', 'code', 'condition-builder', 'selector-action', 'file-list', 'insert-data-list', 'folder-path', 'dynamic-capture', 'detail-merge', 'data-mapping-list', 'export-field-mappings', 'export-field-order', 'export-preview'].includes(kind)
    ? 'md:col-span-2'
    : undefined

  return (
    <FormItem
      label={displayText(field.label || configLabel(field.key))}
      required={field.required}
      hint={field.hint ? displayText(field.hint) : undefined}
      error={error}
      className={className}
    >
      {renderConfigControl({ field: { ...field, kind }, value, config, editorContext, packageOptions, exportPreviewContext, onChange, hasError: Boolean(error) })}
    </FormItem>
  )
}

function renderConfigControl({
  field,
  value,
  config,
  editorContext,
  packageOptions = [],
  exportPreviewContext,
  onChange,
  hasError,
}: {
  field: ConfigFieldDefinition
  value: unknown
  config: WorkflowNodeConfig
  editorContext: ConfigEditorContext
  packageOptions?: ConfigFieldOption[]
  exportPreviewContext?: ExportPreviewRuntimeContext
  onChange: (key: string, value: unknown) => void
  hasError: boolean
}) {
  const kind = field.kind || 'text'

  if (kind === 'parameters') {
    return <WorkflowParametersField value={value} onChange={next => onChange(field.key, next)} />
  }

  if (kind === 'boolean') {
    return (
      <Select
        value={configToBool(value) ? 'true' : 'false'}
        onChange={event => onChange(field.key, event.target.value === 'true')}
        options={booleanOptions}
        error={hasError}
      />
    )
  }

  if (kind === 'select') {
    const options = field.options || []
    const valueText = configToText(value || options[0]?.value || '')
    return (
      <Select
        value={valueText}
        onChange={event => onChange(field.key, event.target.value)}
        options={options.length > 0 ? displayOptions(options) : [{ value: valueText, label: displayText(valueText || '-') }]}
        error={hasError}
      />
    )
  }

  if (kind === 'package-select') {
    const valueText = configToText(value)
    const options = [
      { value: '', label: packageOptions.length > 0 ? '不引用包，使用 Blocks JSON' : '暂无可引用包' },
      ...packageOptions,
    ]
    if (valueText && !options.some(option => option.value === valueText)) {
      options.push({ value: valueText, label: `未知包：${valueText}` })
    }
    return (
      <Select
        value={valueText}
        onChange={event => onChange(field.key, event.target.value)}
        options={options}
        error={hasError}
      />
    )
  }

  if (kind === 'number') {
    return (
      <Input
        value={configToText(value)}
        type="number"
        min={field.min}
        max={field.max}
        placeholder={field.placeholder ? displayText(field.placeholder) : undefined}
        error={hasError}
        onChange={event => onChange(field.key, parseNumberConfigValue(event.target.value, field))}
      />
    )
  }

  if (kind === 'folder-path') {
    const pathText = configToText(value)
    return (
      <div className="grid gap-2 md:grid-cols-[minmax(0,1fr)_116px_72px]">
        <Input
          value={pathText}
          placeholder={field.placeholder ? displayText(field.placeholder) : undefined}
          error={hasError}
          onChange={event => onChange(field.key, event.target.value)}
        />
        <Button
          type="button"
          size="sm"
          variant="secondary"
          className="h-9"
          onClick={async () => {
            try {
              const result = await chooseRpaDesignerExportDirectory()
              if (!result.cancelled && result.path) {
                onChange(field.key, result.path)
              }
            } catch (error) {
              toast.error(errorToMessage(error, '选择导出文件夹失败'))
            }
          }}
        >
          <FolderOpen className="h-3.5 w-3.5" />
          选择文件夹
        </Button>
        <Button
          type="button"
          size="sm"
          variant="ghost"
          className="h-9"
          disabled={!pathText}
          onClick={() => onChange(field.key, '')}
        >
          <X className="h-3.5 w-3.5" />
          清空
        </Button>
      </div>
    )
  }

  if (kind === 'json') {
    return (
      <Textarea
        value={configToText(value)}
        rows={field.rows || 4}
        placeholder={field.placeholder ? displayText(field.placeholder) : undefined}
        error={hasError}
        onChange={event => onChange(field.key, parseJsonConfigValue(event.target.value))}
      />
    )
  }

  if (kind === 'code' || kind === 'expression') {
    return (
      <div className="space-y-2">
        <CodeConfigField
          value={value}
          language={field.language || (kind === 'expression' ? 'expression' : 'text')}
          rows={field.rows || (kind === 'expression' ? 4 : 8)}
          placeholder={field.placeholder}
          error={hasError}
          onChange={next => onChange(field.key, next)}
        />
        {kind === 'expression' ? (
          <TemplateTokenChips
            tokens={editorContext.templateTokens}
            onInsert={token => onChange(field.key, appendTemplateToken(configToText(value), token))}
          />
        ) : null}
      </div>
    )
  }

  if (kind === 'condition-builder') {
    return <ConditionBuilderField value={value} scope={field.conditionScope || 'paths'} editorContext={editorContext} onChange={next => onChange(field.key, next)} />
  }

  if (kind === 'variable-ref') {
    return (
      <ReferenceInputField
        value={value}
        options={editorContext.variableNames}
        placeholder={field.placeholder}
        emptyText="暂无变量，可直接输入变量名"
        onChange={next => onChange(field.key, next)}
      />
    )
  }

  if (kind === 'table-column') {
    return (
      <ReferenceInputField
        value={value}
        options={editorContext.dataColumns}
        placeholder={field.placeholder}
        emptyText="暂无数据列，可直接输入列名"
        onChange={next => onChange(field.key, next)}
      />
    )
  }

  if (kind === 'selector-action') {
    return <SelectorActionConfigField value={value} onChange={next => onChange(field.key, next)} />
  }

  if (kind === 'dynamic-capture') {
    return <DynamicCaptureConfigField value={value} onChange={next => onChange(field.key, next)} />
  }

  if (kind === 'detail-merge') {
    return <DetailMergeConfigField value={value} editorContext={editorContext} onChange={next => onChange(field.key, next)} />
  }

  if (kind === 'file-list') {
    return (
      <FileListField
        value={value}
        placeholder={field.placeholder}
        addLabel={field.addLabel ? displayText(field.addLabel) : undefined}
        onChange={next => onChange(field.key, next)}
      />
    )
  }

  if (kind === 'key-recorder') {
    return (
      <KeyRecorderField
        value={value}
        multiline={field.span === 'full'}
        rows={field.rows || 4}
        placeholder={field.placeholder}
        onChange={next => onChange(field.key, next)}
      />
    )
  }

  if (kind === 'insert-data-list') {
    return <InsertDataListField value={value} editorContext={editorContext} onChange={next => onChange(field.key, next)} />
  }

  if (kind === 'data-mapping-list') {
    return <DataMappingListField value={value} editorContext={editorContext} onChange={next => onChange(field.key, next)} />
  }

  if (kind === 'export-field-mappings') {
    return <ExportFieldMappingsField value={value} onChange={next => onChange(field.key, next)} />
  }

  if (kind === 'export-field-order') {
    return (
      <ExportFieldOrderField
        value={value}
        mappings={config.fieldMappings}
        placeholder={field.placeholder}
        addLabel={field.addLabel ? displayText(field.addLabel) : undefined}
        onChange={next => onChange(field.key, next)}
      />
    )
  }

  if (kind === 'export-preview') {
    return <ExportPreviewField config={config} previewContext={exportPreviewContext} />
  }

  if (kind === 'textarea') {
    return (
      <div className="space-y-2">
        <Textarea
          value={configToText(value)}
          rows={field.rows || 3}
          placeholder={field.placeholder ? displayText(field.placeholder) : undefined}
          error={hasError}
          onChange={event => onChange(field.key, event.target.value)}
        />
        {configFieldSupportsRuntimeTemplate(field) ? (
          <TemplateTokenChips
            tokens={editorContext.templateTokens}
            onInsert={token => onChange(field.key, appendTemplateToken(configToText(value), token))}
          />
        ) : null}
      </div>
    )
  }

  if (kind === 'string-list') {
    return (
      <StringListField
        value={value}
        placeholder={field.placeholder}
        addLabel={field.addLabel ? displayText(field.addLabel) : undefined}
        onChange={next => onChange(field.key, next)}
      />
    )
  }

  if (kind === 'object-list') {
    return (
      <ObjectListField
        value={value}
        fields={field.objectFields || [{ key: 'name', label: 'Name' }, { key: 'value', label: 'Value' }]}
        editorContext={editorContext}
        addLabel={field.addLabel ? displayText(field.addLabel) : undefined}
        onChange={next => onChange(field.key, next)}
      />
    )
  }

  return (
    <div className="space-y-2">
      <Input
        value={configToText(value)}
        placeholder={field.placeholder ? displayText(field.placeholder) : undefined}
        error={hasError}
        onChange={event => onChange(field.key, event.target.value)}
      />
      {configFieldSupportsRuntimeTemplate(field) ? (
        <TemplateTokenChips
          tokens={editorContext.templateTokens}
          onInsert={token => onChange(field.key, appendTemplateToken(configToText(value), token))}
        />
      ) : null}
    </div>
  )
}

function StringListField({
  value,
  placeholder,
  addLabel = '添加',
  onChange,
}: {
  value: unknown
  placeholder?: string
  addLabel?: string
  onChange: (value: string[]) => void
}) {
  const items = configArray<string>(value)

  function updateItem(index: number, nextValue: string) {
    onChange(items.map((item, itemIndex) => itemIndex === index ? nextValue : item))
  }

  function deleteItem(index: number) {
    onChange(items.filter((_, itemIndex) => itemIndex !== index))
  }

  return (
    <div className="space-y-2">
      {items.length === 0 ? (
        <div className="rounded-lg border border-dashed border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] px-3 py-4 text-center text-xs text-[var(--color-text-muted)]">
          暂无条目
        </div>
      ) : items.map((item, index) => (
        <div key={`${item}-${index}`} className="grid gap-2 md:grid-cols-[minmax(0,1fr)_72px]">
          <Input value={item} placeholder={placeholder ? displayText(placeholder) : undefined} onChange={event => updateItem(index, event.target.value)} />
          <Button size="sm" variant="ghost" className="text-red-500 hover:text-red-600" onClick={() => deleteItem(index)}>
            <Trash2 className="h-3.5 w-3.5" />
            删除
          </Button>
        </div>
      ))}
      <Button size="sm" variant="secondary" onClick={() => onChange([...items, ''])}>
        <Plus className="h-3.5 w-3.5" />
        {addLabel}
      </Button>
    </div>
  )
}

type ExportFieldMappingRow = {
  id: string
  source: string
  target: string
  enabled: boolean
}

type DesignerExportPreview = {
  type: DesignerExportFormat
  source: string
  previewRows: number
  rowCount: number
  headers: string[]
  rows: string[][]
  items: unknown[]
  payload: unknown
  empty: boolean
}

function ExportFieldMappingsField({
  value,
  onChange,
}: {
  value: unknown
  onChange: (value: WorkflowNodeConfig[]) => void
}) {
  const rows = exportFieldMappingRowsFromValue(value)

  function save(nextRows: ExportFieldMappingRow[]) {
    onChange(exportFieldMappingsConfigFromRows(nextRows))
  }

  function updateRow(rowId: string, patch: Partial<ExportFieldMappingRow>) {
    save(rows.map(row => row.id === rowId ? { ...row, ...patch } : row))
  }

  function deleteRow(rowId: string) {
    save(rows.filter(row => row.id !== rowId))
  }

  return (
    <div className="space-y-3">
      <div className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] px-3 py-2 text-xs leading-5 text-[var(--color-text-muted)]">
        字段映射会影响预览和真实导出。关闭导出的字段会从 JSON/CSV 中移除；导出字段名为空时保留原字段名。
      </div>
      {rows.length === 0 ? (
        <div className="rounded-lg border border-dashed border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] px-3 py-4 text-center text-xs text-[var(--color-text-muted)]">
          暂无字段映射，导出时保留原字段。
        </div>
      ) : (
        <div className="divide-y divide-[var(--color-border-muted)] rounded-lg border border-[var(--color-border-muted)]">
          <div className="hidden gap-2 px-3 py-2 text-[11px] font-medium text-[var(--color-text-muted)] lg:grid lg:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_96px_72px]">
            <div>原字段</div>
            <div>导出字段名</div>
            <div>是否导出</div>
            <div>操作</div>
          </div>
          {rows.map((row, index) => (
            <div key={row.id} className="grid gap-2 px-3 py-3 lg:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_96px_72px]">
              <FormItem label={`原字段 ${index + 1}`}>
                <Input value={row.source} placeholder="shopName / price" onChange={event => updateRow(row.id, { source: event.target.value })} />
              </FormItem>
              <FormItem label="导出字段名">
                <Input value={row.target} placeholder="店铺名 / SKU价格" onChange={event => updateRow(row.id, { target: event.target.value })} />
              </FormItem>
              <FormItem label="导出">
                <Select value={row.enabled ? 'true' : 'false'} options={booleanOptions} onChange={event => updateRow(row.id, { enabled: event.target.value === 'true' })} />
              </FormItem>
              <Button size="sm" variant="ghost" className="self-end text-red-500 hover:text-red-600" onClick={() => deleteRow(row.id)}>
                <Trash2 className="h-3.5 w-3.5" />
                删除
              </Button>
            </div>
          ))}
        </div>
      )}
      <Button size="sm" variant="secondary" onClick={() => save([...rows, { id: makeShortID('export-field'), source: '', target: '', enabled: true }])}>
        <Plus className="h-3.5 w-3.5" />
        添加字段映射
      </Button>
    </div>
  )
}

function ExportFieldOrderField({
  value,
  mappings,
  placeholder,
  addLabel = '添加字段',
  onChange,
}: {
  value: unknown
  mappings: unknown
  placeholder?: string
  addLabel?: string
  onChange: (value: string[]) => void
}) {
  const [dragIndex, setDragIndex] = useState<number | null>(null)
  const items = configArray<string>(value)
  const mappingSuggestions = exportFieldMappingRowsFromValue(mappings)
    .filter(row => row.enabled && (row.target.trim() || row.source.trim()))
    .map(row => row.target.trim() || row.source.trim())
  const suggestions = uniqueTextValues(mappingSuggestions).filter(item => !items.includes(item))

  function updateItem(index: number, nextValue: string) {
    onChange(items.map((item, itemIndex) => itemIndex === index ? nextValue : item))
  }

  function moveItem(index: number, direction: -1 | 1) {
    const nextIndex = index + direction
    if (nextIndex < 0 || nextIndex >= items.length) return
    const next = [...items]
    const [item] = next.splice(index, 1)
    next.splice(nextIndex, 0, item)
    onChange(next)
  }

  function dropItem(index: number) {
    if (dragIndex === null || dragIndex === index) {
      setDragIndex(null)
      return
    }
    const next = [...items]
    const [item] = next.splice(dragIndex, 1)
    next.splice(index, 0, item)
    setDragIndex(null)
    onChange(next)
  }

  return (
    <div className="space-y-3">
      <div className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] px-3 py-2 text-xs leading-5 text-[var(--color-text-muted)]">
        字段顺序会影响 CSV 表头和预览；可拖拽排序，也可以用上移/下移按钮微调。
      </div>
      {items.length === 0 ? (
        <div className="rounded-lg border border-dashed border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] px-3 py-4 text-center text-xs text-[var(--color-text-muted)]">
          暂无字段顺序，CSV 会按剩余字段名排序。
        </div>
      ) : (
        <div className="space-y-2">
          {items.map((item, index) => (
            <div
              key={`${item}-${index}`}
              draggable
              onDragStart={() => setDragIndex(index)}
              onDragOver={event => event.preventDefault()}
              onDrop={() => dropItem(index)}
              onDragEnd={() => setDragIndex(null)}
              className={[
                'grid gap-2 rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-2 md:grid-cols-[32px_minmax(0,1fr)_112px]',
                dragIndex === index ? 'border-[var(--color-accent)] bg-[var(--color-accent-muted)]/40' : '',
              ].join(' ')}
            >
              <div className="flex h-9 items-center justify-center rounded-md bg-[var(--color-bg-secondary)] text-xs font-semibold text-[var(--color-text-muted)]" title="拖拽排序">
                {index + 1}
              </div>
              <Input value={item} placeholder={placeholder ? displayText(placeholder) : '字段名'} onChange={event => updateItem(index, event.target.value)} />
              <div className="flex items-center justify-end gap-1">
                <Button size="sm" variant="ghost" onClick={() => moveItem(index, -1)} disabled={index === 0} title="上移">
                  <ChevronLeft className="h-3.5 w-3.5 rotate-90" />
                </Button>
                <Button size="sm" variant="ghost" onClick={() => moveItem(index, 1)} disabled={index === items.length - 1} title="下移">
                  <ChevronLeft className="h-3.5 w-3.5 -rotate-90" />
                </Button>
                <Button size="sm" variant="ghost" className="text-red-500 hover:text-red-600" onClick={() => onChange(items.filter((_, itemIndex) => itemIndex !== index))} title="删除">
                  <Trash2 className="h-3.5 w-3.5" />
                </Button>
              </div>
            </div>
          ))}
        </div>
      )}
      {suggestions.length > 0 ? (
        <div className="flex max-h-20 flex-wrap gap-1 overflow-auto rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] px-2 py-1.5">
          <span className="mr-1 text-[11px] text-[var(--color-text-muted)]">从字段映射添加</span>
          {suggestions.slice(0, 16).map(item => (
            <button
              key={item}
              type="button"
              className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] px-2 py-1 text-[11px] text-[var(--color-text-secondary)] transition-colors hover:border-[var(--color-accent)] hover:text-[var(--color-accent)]"
              onClick={() => onChange([...items, item])}
            >
              {item}
            </button>
          ))}
        </div>
      ) : null}
      <Button size="sm" variant="secondary" onClick={() => onChange([...items, ''])}>
        <Plus className="h-3.5 w-3.5" />
        {addLabel}
      </Button>
    </div>
  )
}

function ExportPreviewField({
  config,
  previewContext,
}: {
  config: WorkflowNodeConfig
  previewContext?: ExportPreviewRuntimeContext
}) {
  const [open, setOpen] = useState(false)
  const preview = useMemo(() => buildDesignerExportPreview(config, previewContext), [config, previewContext])
  const csvLike = preview.type === 'csv'
  const jsonText = useMemo(() => formatStorageEditableJson(preview.items), [preview.items])
  const plainText = useMemo(() => designerExportPlainText(preview.payload, config), [preview.payload, config])

  return (
    <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] p-3">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <div className="text-xs font-semibold text-[var(--color-text-secondary)]">导出前预览</div>
          <div className="mt-0.5 text-[11px] text-[var(--color-text-muted)]">
            数据源：{designerExportSourceText(preview.source)} / 格式：{designerExportTypeText(preview.type)} / {preview.rowCount} 行
          </div>
        </div>
        <Button size="sm" variant="secondary" onClick={() => setOpen(true)}>
          <Eye className="h-3.5 w-3.5" />
          打开预览
        </Button>
      </div>
      {preview.empty ? (
        <div className="mt-2 rounded-md border border-dashed border-[var(--color-border-default)] px-3 py-2 text-xs text-[var(--color-text-muted)]">
          当前存储/最近运行中没有可预览的数据；运行工作流后可在这里确认导出结构。
        </div>
      ) : null}
      <Modal
        open={open}
        onClose={() => setOpen(false)}
        title="导出预览"
        width="920px"
        footer={<Button type="button" onClick={() => setOpen(false)}>关闭</Button>}
      >
        <div className="space-y-3">
          <div className="flex flex-wrap items-center gap-2">
            <Badge variant={preview.empty ? 'warning' : 'success'}>{preview.empty ? '无数据' : `${preview.rowCount} 行`}</Badge>
            <Badge variant="info">{designerExportTypeText(preview.type)}</Badge>
            <Badge variant="default">{designerExportSourceText(preview.source)}</Badge>
            <span className="text-xs text-[var(--color-text-muted)]">最多显示 {preview.previewRows} 行</span>
          </div>

          {csvLike ? (
            <div className="overflow-hidden rounded-lg border border-[var(--color-border-muted)]">
              <div className="overflow-auto">
                <table className="min-w-full divide-y divide-[var(--color-border-muted)] text-left text-xs">
                  <thead className="bg-[var(--color-bg-secondary)] text-[var(--color-text-secondary)]">
                    <tr>
                      {preview.headers.length > 0 ? preview.headers.map(header => (
                        <th key={header} className="whitespace-nowrap px-3 py-2 font-medium">{header}</th>
                      )) : <th className="px-3 py-2 font-medium">value</th>}
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-[var(--color-border-muted)]">
                    {preview.rows.length > 0 ? preview.rows.map((row, rowIndex) => (
                      <tr key={rowIndex}>
                        {(preview.headers.length > 0 ? preview.headers : ['value']).map((_, cellIndex) => (
                          <td key={cellIndex} className="max-w-[220px] truncate px-3 py-2 text-[var(--color-text-primary)]" title={row[cellIndex] || ''}>
                            {row[cellIndex] || ''}
                          </td>
                        ))}
                      </tr>
                    )) : (
                      <tr>
                        <td className="px-3 py-6 text-center text-[var(--color-text-muted)]" colSpan={Math.max(preview.headers.length, 1)}>暂无预览行</td>
                      </tr>
                    )}
                  </tbody>
                </table>
              </div>
            </div>
          ) : preview.type === 'plain-text' ? (
            <pre className="max-h-[420px] overflow-auto rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] p-3 text-xs leading-5 text-[var(--color-text-primary)]">{plainText || '暂无文本预览'}</pre>
          ) : (
            <pre className="max-h-[420px] overflow-auto rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] p-3 text-xs leading-5 text-[var(--color-text-primary)]">{jsonText}</pre>
          )}
        </div>
      </Modal>
    </div>
  )
}

function ObjectListField({
  value,
  fields,
  editorContext,
  addLabel = '添加',
  onChange,
}: {
  value: unknown
  fields: ConfigObjectFieldDefinition[]
  editorContext: ConfigEditorContext
  addLabel?: string
  onChange: (value: WorkflowNodeConfig[]) => void
}) {
  const rows = configArray<unknown>(value).map(row => isPlainObject(row) ? row : {})
  const blankRow = Object.fromEntries(fields.map(field => [field.key, field.kind === 'boolean' ? false : '']))

  function updateRow(index: number, key: string, nextValue: unknown) {
    onChange(rows.map((row, rowIndex) => rowIndex === index ? { ...row, [key]: nextValue } : row))
  }

  function deleteRow(index: number) {
    onChange(rows.filter((_, rowIndex) => rowIndex !== index))
  }

  return (
    <div className="space-y-2">
      {rows.length === 0 ? (
        <div className="rounded-lg border border-dashed border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] px-3 py-4 text-center text-xs text-[var(--color-text-muted)]">
          暂无条目
        </div>
      ) : rows.map((row, index) => (
        <div key={index} className="rounded-lg border border-[var(--color-border-muted)] p-2">
          <div className="grid gap-2 md:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_72px]">
            {fields.map(field => (
              <ObjectListCell
                key={field.key}
                field={field}
                value={row[field.key]}
                editorContext={editorContext}
                onChange={nextValue => updateRow(index, field.key, nextValue)}
              />
            ))}
            <Button size="sm" variant="ghost" className="self-end text-red-500 hover:text-red-600" onClick={() => deleteRow(index)}>
              <Trash2 className="h-3.5 w-3.5" />
              删除
            </Button>
          </div>
        </div>
      ))}
      <Button size="sm" variant="secondary" onClick={() => onChange([...rows, blankRow])}>
        <Plus className="h-3.5 w-3.5" />
        {addLabel}
      </Button>
    </div>
  )
}

function ObjectListCell({
  field,
  value,
  editorContext,
  onChange,
}: {
  field: ConfigObjectFieldDefinition
  value: unknown
  editorContext: ConfigEditorContext
  onChange: (value: unknown) => void
}) {
  if (field.kind === 'boolean') {
    return (
      <FormItem label={displayText(field.label)}>
        <Select value={configToBool(value) ? 'true' : 'false'} onChange={event => onChange(event.target.value === 'true')} options={booleanOptions} />
      </FormItem>
    )
  }

  if (field.kind === 'select') {
    const options = field.options || []
    return (
      <FormItem label={displayText(field.label)}>
        <Select value={configToText(value || options[0]?.value || '')} onChange={event => onChange(event.target.value)} options={options.length > 0 ? displayOptions(options) : [{ value: '', label: '-' }]} />
      </FormItem>
    )
  }

  if (field.kind === 'textarea') {
    return (
      <FormItem label={displayText(field.label)}>
        <Textarea
          value={configToText(value)}
          rows={3}
          placeholder={field.placeholder ? displayText(field.placeholder) : undefined}
          onChange={event => onChange(event.target.value)}
        />
      </FormItem>
    )
  }

  if (field.kind === 'variable-ref') {
    return (
      <FormItem label={displayText(field.label)}>
        <ReferenceInputField
          value={value}
          options={editorContext.variableNames}
          placeholder={field.placeholder}
          emptyText="暂无变量"
          onChange={onChange}
        />
      </FormItem>
    )
  }

  if (field.kind === 'table-column') {
    return (
      <FormItem label={displayText(field.label)}>
        <ReferenceInputField
          value={value}
          options={editorContext.dataColumns}
          placeholder={field.placeholder}
          emptyText="暂无数据列"
          onChange={onChange}
        />
      </FormItem>
    )
  }

  return (
    <FormItem label={displayText(field.label)}>
      <Input
        type={field.kind === 'number' ? 'number' : 'text'}
        value={configToText(value)}
        placeholder={field.placeholder ? displayText(field.placeholder) : undefined}
        onChange={event => onChange(field.kind === 'number' ? Number(event.target.value || 0) : event.target.value)}
      />
    </FormItem>
  )
}

type ConditionBuilderScope = 'paths' | 'groups'

type ConditionDraftRule = {
  id: string
  mode: string
  leftSource: string
  leftValue: string
  operator: string
  rightValue: string
  elementType: string
  findBy: string
  selector: string
  attrName: string
  dataPath: string
  code: string
  useTextContent: boolean
}

type ConditionDraftGroup = {
  id: string
  rules: ConditionDraftRule[]
}

type ConditionDraftPath = {
  id: string
  name: string
  groups: ConditionDraftGroup[]
}

function CodeConfigField({
  value,
  language,
  rows,
  placeholder,
  error,
  onChange,
}: {
  value: unknown
  language: string
  rows: number
  placeholder?: string
  error?: boolean
  onChange: (value: string) => void
}) {
  const text = configToText(value)
  const lineCount = text ? text.split(/\r\n|\r|\n/).length : 1

  function handleKeyDown(event: ReactKeyboardEvent<HTMLTextAreaElement>) {
    if (event.key !== 'Tab') return
    event.preventDefault()
    const target = event.currentTarget
    const start = target.selectionStart
    const end = target.selectionEnd
    const nextValue = `${text.slice(0, start)}  ${text.slice(end)}`
    onChange(nextValue)
    window.requestAnimationFrame(() => {
      target.selectionStart = start + 2
      target.selectionEnd = start + 2
    })
  }

  return (
    <div className="overflow-hidden rounded-lg border border-[var(--color-border-default)] bg-[var(--color-bg-surface)]">
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] px-3 py-2">
        <div className="flex items-center gap-2 text-xs text-[var(--color-text-secondary)]">
          <Code2 className="h-3.5 w-3.5" />
          <span className="font-mono uppercase">{language}</span>
        </div>
        <div className="text-[11px] text-[var(--color-text-muted)]">{lineCount} 行 / {text.length} 字符</div>
      </div>
      <Textarea
        value={text}
        rows={rows}
        placeholder={placeholder ? displayText(placeholder) : undefined}
        error={error}
        spellCheck={false}
        className="rounded-none border-0 font-mono text-xs leading-5 focus:border-transparent focus:ring-0"
        onKeyDown={handleKeyDown}
        onChange={event => onChange(event.target.value)}
      />
    </div>
  )
}

function ReferenceInputField({
  value,
  options,
  placeholder,
  emptyText,
  onChange,
}: {
  value: unknown
  options: string[]
  placeholder?: string
  emptyText: string
  onChange: (value: string) => void
}) {
  const text = configToText(value)
  const visibleOptions = uniqueTextValues(options).slice(0, 12)
  return (
    <div className="space-y-2">
      <Input
        value={text}
        placeholder={placeholder ? displayText(placeholder) : undefined}
        onChange={event => onChange(event.target.value)}
      />
      <div className="flex max-h-20 flex-wrap gap-1 overflow-auto">
        {visibleOptions.length > 0 ? visibleOptions.map(option => (
          <button
            key={option}
            type="button"
            className={[
              'rounded-md border px-2 py-1 font-mono text-[11px] transition-colors',
              option === text
                ? 'border-[var(--color-accent)] bg-[var(--color-accent-muted)] text-[var(--color-accent)]'
                : 'border-[var(--color-border-muted)] text-[var(--color-text-secondary)] hover:bg-[var(--color-bg-muted)]',
            ].join(' ')}
            onClick={() => onChange(option)}
          >
            {option}
          </button>
        )) : (
          <span className="text-xs text-[var(--color-text-muted)]">{emptyText}</span>
        )}
      </div>
    </div>
  )
}

function TemplateTokenChips({
  tokens,
  onInsert,
}: {
  tokens: ConfigFieldOption[]
  onInsert: (token: string) => void
}) {
  if (tokens.length === 0) return null
  return (
    <div className="flex max-h-20 flex-wrap items-center gap-1 overflow-auto rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] px-2 py-1.5">
      <span className="mr-1 text-[11px] text-[var(--color-text-muted)]">运行模板</span>
      {tokens.slice(0, 14).map(token => (
        <button
          key={token.value}
          type="button"
          className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] px-2 py-1 font-mono text-[11px] text-[var(--color-text-secondary)] transition-colors hover:border-[var(--color-accent)] hover:text-[var(--color-accent)]"
          title={token.label}
          onClick={() => onInsert(token.value)}
        >
          {token.value}
        </button>
      ))}
    </div>
  )
}

function FileListField({
  value,
  placeholder,
  addLabel = '添加文件',
  onChange,
}: {
  value: unknown
  placeholder?: string
  addLabel?: string
  onChange: (value: string[]) => void
}) {
  const items = configArray<string>(value)

  function updateItem(index: number, nextValue: string) {
    onChange(items.map((item, itemIndex) => itemIndex === index ? nextValue : item))
  }

  function deleteItem(index: number) {
    onChange(items.filter((_, itemIndex) => itemIndex !== index))
  }

  return (
    <div className="space-y-2">
      <div className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] px-3 py-2 text-xs leading-5 text-[var(--color-text-muted)]">
        上传文件节点当前由 CDP 设置本地文件路径；请输入实例所在机器可访问的绝对路径。插入数据节点的文件导入请使用下方专用数据列表。
      </div>
      {items.length === 0 ? (
        <div className="rounded-lg border border-dashed border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] px-3 py-4 text-center text-xs text-[var(--color-text-muted)]">
          暂无文件路径
        </div>
      ) : items.map((item, index) => (
        <div key={`${item}-${index}`} className="grid gap-2 md:grid-cols-[minmax(0,1fr)_72px]">
          <Input value={item} placeholder={placeholder ? displayText(placeholder) : 'C:\\\\path\\\\file.txt'} onChange={event => updateItem(index, event.target.value)} />
          <Button size="sm" variant="ghost" className="text-red-500 hover:text-red-600" onClick={() => deleteItem(index)}>
            <Trash2 className="h-3.5 w-3.5" />
            删除
          </Button>
        </div>
      ))}
      <Button size="sm" variant="secondary" onClick={() => onChange([...items, ''])}>
        <Plus className="h-3.5 w-3.5" />
        {addLabel}
      </Button>
    </div>
  )
}

function KeyRecorderField({
  value,
  multiline,
  rows,
  placeholder,
  onChange,
}: {
  value: unknown
  multiline?: boolean
  rows: number
  placeholder?: string
  onChange: (value: string) => void
}) {
  const text = configToText(value)

  function recordKey(event: ReactKeyboardEvent<HTMLInputElement | HTMLTextAreaElement>) {
    const combo = keyComboFromKeyboardEvent(event)
    if (!combo) return
    event.preventDefault()
    event.stopPropagation()
    if (multiline) {
      const next = text.trim() ? `${text.replace(/\s+$/g, '')}\n${combo}` : combo
      onChange(next)
      return
    }
    onChange(combo)
  }

  return (
    <div className="space-y-2">
      {multiline ? (
        <Textarea
          value={text}
          rows={rows}
          placeholder={placeholder ? displayText(placeholder) : '点击后按键录制，多组按键按行保存'}
          onKeyDown={recordKey}
          onChange={event => onChange(event.target.value)}
        />
      ) : (
        <Input
          value={text}
          placeholder={placeholder ? displayText(placeholder) : '点击后按键录制'}
          onKeyDown={recordKey}
          onChange={event => onChange(event.target.value)}
        />
      )}
      <div className="flex flex-wrap items-center gap-2 text-xs text-[var(--color-text-muted)]">
        <Keyboard className="h-3.5 w-3.5" />
        <span>聚焦输入框后按下组合键会自动记录；也可以手动输入 Enter、Esc、Ctrl+K。</span>
        {text ? (
          <button type="button" className="text-[var(--color-accent)] hover:underline" onClick={() => onChange('')}>
            清空
          </button>
        ) : null}
      </div>
    </div>
  )
}

function DynamicCaptureConfigField({
  value,
  onChange,
}: {
  value: unknown
  onChange: (value: WorkflowNodeConfig) => void
}) {
  const config = dynamicCaptureRecordFromValue(value)
  const actionGroups = configArray<unknown>(config.actionGroups).map(group => recordFromUnknown(group))
  const captureFields = configArray<unknown>(config.captureFields).map(field => recordFromUnknown(field))
  const waitMode = configToText(config.waitForChangeMode || 'text-change')
  const waitNeedsSelector = waitMode !== 'url-change' && waitMode !== 'delay' && waitMode !== 'fixed-delay'

  function patchConfig(patch: WorkflowNodeConfig) {
    onChange({ ...config, ...patch })
  }

  function patchNumber(key: string, rawValue: string) {
    patchConfig({ [key]: rawValue === '' ? '' : Number(rawValue) })
  }

  function addActionGroup() {
    const index = actionGroups.length + 1
    patchConfig({
      actionGroups: [
        ...actionGroups,
        {
          enabled: true,
          name: `规格组 ${index}`,
          key: `option${index}`,
          groupFindBy: 'cssSelector',
          groupSelector: '',
          optionFindBy: 'cssSelector',
          optionSelector: '',
          valueAttribute: '',
          disabledSelector: '',
          includeHidden: false,
          optional: false,
        },
      ],
    })
  }

  function patchActionGroup(index: number, patch: WorkflowNodeConfig) {
    patchConfig({ actionGroups: actionGroups.map((group, groupIndex) => groupIndex === index ? { ...group, ...patch } : group) })
  }

  function deleteActionGroup(index: number) {
    patchConfig({ actionGroups: actionGroups.filter((_, groupIndex) => groupIndex !== index) })
  }

  function addCaptureField() {
    const index = captureFields.length + 1
    patchConfig({
      captureFields: [
        ...captureFields,
        {
          enabled: true,
          name: `field${index}`,
          selector: '',
          findBy: 'cssSelector',
          source: 'text',
          multiple: false,
          required: false,
        },
      ],
    })
  }

  function patchCaptureField(index: number, patch: WorkflowNodeConfig) {
    patchConfig({ captureFields: captureFields.map((field, fieldIndex) => fieldIndex === index ? { ...field, ...patch } : field) })
  }

  function deleteCaptureField(index: number) {
    patchConfig({ captureFields: captureFields.filter((_, fieldIndex) => fieldIndex !== index) })
  }

  function toggleFieldValueType(index: number, valueType: string) {
    const field = captureFields[index] || {}
    const values = configArray<string>(field.elementValues)
    const nextValues = values.includes(valueType)
      ? values.filter(value => value !== valueType)
      : [...values, valueType]
    patchCaptureField(index, {
      elementValues: nextValues,
      elementValue: nextValues.length === 1 ? nextValues[0] : '',
    })
  }

  function setFieldValueTypes(index: number, rawValue: string) {
    const nextValues = rawValue
      .split(/\r\n|\r|\n|,/)
      .map(item => item.trim())
      .filter(Boolean)
    patchCaptureField(index, {
      elementValues: Array.from(new Set(nextValues)),
      elementValue: nextValues.length === 1 ? nextValues[0] : '',
    })
  }

  return (
    <div className="space-y-4">
      <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] p-3">
        <div className="mb-3 flex flex-wrap items-start justify-between gap-2">
          <div>
            <div className="text-sm font-semibold text-[var(--color-text-primary)]">联动策略</div>
            <div className="mt-1 text-xs text-[var(--color-text-muted)]">点击颜色、尺寸等规格后，等待价格或库存变化，再读取结果字段。</div>
          </div>
          <Badge variant="info">{actionGroups.length} 组 / {captureFields.length} 字段</Badge>
        </div>
        <div className="grid gap-3 md:grid-cols-4">
          <FormItem label="点击后等待毫秒">
            <Input type="number" min={0} value={configToText(config.waitAfterActionMs ?? 500)} onChange={event => patchNumber('waitAfterActionMs', event.target.value)} />
          </FormItem>
          <FormItem label="等待变化方式">
            <Select value={waitMode} options={dynamicCaptureWaitModeOptions} onChange={event => patchConfig({ waitForChangeMode: event.target.value })} />
          </FormItem>
          <FormItem label="等待变化超时毫秒">
            <Input type="number" min={0} value={configToText(config.waitForChangeTimeoutMs ?? 3000)} onChange={event => patchNumber('waitForChangeTimeoutMs', event.target.value)} />
          </FormItem>
          <FormItem label="最大组合数">
            <Input type="number" min={1} value={configToText(config.maxCombinations ?? 200)} onChange={event => patchNumber('maxCombinations', event.target.value)} />
          </FormItem>
        </div>
        {waitNeedsSelector ? (
          <div className="mt-3 grid gap-3 md:grid-cols-[140px_minmax(0,1fr)_minmax(160px,220px)]">
            <FormItem label="变化查找方式">
              <Select value={configToText(config.waitForChangeFindBy || 'cssSelector')} options={selectorFindOptions} onChange={event => patchConfig({ waitForChangeFindBy: event.target.value })} />
            </FormItem>
            <FormItem label="变化检测选择器">
              <Input value={configToText(config.waitForChangeSelector)} placeholder="例如价格区域 selector，留空则固定等待" onChange={event => patchConfig({ waitForChangeSelector: event.target.value })} />
            </FormItem>
            {waitMode === 'attribute-change' ? (
              <FormItem label="变化属性名">
                <Input value={configToText(config.waitForChangeAttribute)} placeholder="href / data-price / class" onChange={event => patchConfig({ waitForChangeAttribute: event.target.value })} />
              </FormItem>
            ) : null}
          </div>
        ) : (
          <div className="mt-3 rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] px-3 py-2 text-xs text-[var(--color-text-muted)]">
            {waitMode === 'url-change' ? 'URL 变化会监听当前详情页地址变化，不需要填写 selector。' : '固定等待只按点击后等待毫秒暂停，不检测页面变化。'}
          </div>
        )}
      </div>

      <div className="space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <div className="text-sm font-semibold text-[var(--color-text-primary)]">规格动作组</div>
            <div className="mt-1 text-xs text-[var(--color-text-muted)]">每组代表一种可点击选项，例如颜色分类、尺寸。多组会自动组合。</div>
          </div>
          <Button type="button" size="sm" variant="secondary" onClick={addActionGroup}>
            <Plus className="h-3.5 w-3.5" />
            添加规格组
          </Button>
        </div>
        {actionGroups.length === 0 ? (
          <div className="rounded-lg border border-dashed border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] px-3 py-4 text-center text-xs text-[var(--color-text-muted)]">
            暂无规格组；如果只读取当前页面字段，可以只添加下方采集字段。
          </div>
        ) : actionGroups.map((group, index) => (
          <div key={index} className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3">
            <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
              <div className="flex min-w-0 items-center gap-2">
                <Badge variant={group.enabled === false ? 'default' : 'success'}>{group.enabled === false ? '禁用' : '启用'}</Badge>
                <span className="truncate text-sm font-medium text-[var(--color-text-primary)]">{configToText(group.name || `规格组 ${index + 1}`)}</span>
              </div>
              <Button type="button" size="sm" variant="ghost" className="text-red-500 hover:text-red-600" onClick={() => deleteActionGroup(index)}>
                <Trash2 className="h-3.5 w-3.5" />
                删除
              </Button>
            </div>
            <div className="grid gap-3 md:grid-cols-[92px_minmax(0,1fr)_minmax(0,1fr)]">
              <FormItem label="状态">
                <Select value={group.enabled === false ? 'false' : 'true'} options={booleanOptions} onChange={event => patchActionGroup(index, { enabled: event.target.value === 'true' })} />
              </FormItem>
              <FormItem label="组名称">
                <Input value={configToText(group.name)} placeholder="颜色分类" onChange={event => patchActionGroup(index, { name: event.target.value })} />
              </FormItem>
              <FormItem label="输出字段名">
                <Input value={configToText(group.key || group.dataColumn)} placeholder="color / size" onChange={event => patchActionGroup(index, { key: event.target.value })} />
              </FormItem>
            </div>
            <div className="mt-3 grid gap-3 md:grid-cols-[140px_minmax(0,1fr)]">
              <FormItem label="组查找方式">
                <Select value={configToText(group.groupFindBy || group.findBy || 'cssSelector')} options={selectorFindOptions} onChange={event => patchActionGroup(index, { groupFindBy: event.target.value })} />
              </FormItem>
              <FormItem label="组范围选择器">
                <Input value={configToText(group.groupSelector)} placeholder="可留空表示全页面" onChange={event => patchActionGroup(index, { groupSelector: event.target.value })} />
              </FormItem>
              <FormItem label="选项查找方式">
                <Select value={configToText(group.optionFindBy || group.findBy || 'cssSelector')} options={selectorFindOptions} onChange={event => patchActionGroup(index, { optionFindBy: event.target.value })} />
              </FormItem>
              <FormItem label="选项选择器">
                <Input value={configToText(group.optionSelector || group.selector)} placeholder="规格按钮 selector" onChange={event => patchActionGroup(index, { optionSelector: event.target.value })} />
              </FormItem>
              <FormItem label="选项值属性">
                <Input value={configToText(group.valueAttribute || group.attributeName)} placeholder="title / data-value；留空读取文本" onChange={event => patchActionGroup(index, { valueAttribute: event.target.value })} />
              </FormItem>
              <FormItem label="禁用选项选择器">
                <Input value={configToText(group.disabledSelector)} placeholder=".disabled / [aria-disabled=true]" onChange={event => patchActionGroup(index, { disabledSelector: event.target.value })} />
              </FormItem>
            </div>
            <div className="mt-3 grid gap-3 md:grid-cols-2">
              <FormItem label="包含隐藏选项">
                <Select value={configToBool(group.includeHidden) ? 'true' : 'false'} options={booleanOptions} onChange={event => patchActionGroup(index, { includeHidden: event.target.value === 'true' })} />
              </FormItem>
              <FormItem label="找不到时允许跳过">
                <Select value={configToBool(group.optional) ? 'true' : 'false'} options={booleanOptions} onChange={event => patchActionGroup(index, { optional: event.target.value === 'true' })} />
              </FormItem>
            </div>
          </div>
        ))}
      </div>

      <div className="space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <div className="text-sm font-semibold text-[var(--color-text-primary)]">采集字段</div>
            <div className="mt-1 text-xs text-[var(--color-text-muted)]">每次规格组合点击完成后读取这些字段，例如价格、库存、图片、SKU ID。</div>
          </div>
          <Button type="button" size="sm" variant="secondary" onClick={addCaptureField}>
            <Plus className="h-3.5 w-3.5" />
            添加字段
          </Button>
        </div>
        {captureFields.length === 0 ? (
          <div className="rounded-lg border border-dashed border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] px-3 py-4 text-center text-xs text-[var(--color-text-muted)]">
            暂无采集字段；至少添加价格或库存字段才能形成可导出的 SKU 行。
          </div>
        ) : captureFields.map((field, index) => {
          const source = configToText(field.source || field.type || 'text')
          const attributeLike = source === 'attribute' || source === 'element' || source === 'html'
          const valueTypes = configArray<string>(field.elementValues)
          const outputName = configToText(field.dataColumn || field.name || field.key || `field${index + 1}`)
          const outputShape = attributeLike && (valueTypes.length > 1 || configToBool(field.multiple) || configToBool(field.elementMultiple))
            ? `${outputName}: []`
            : `${outputName}: "..."`;
          return (
            <div key={index} className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3">
              <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
                <div className="flex min-w-0 items-center gap-2">
                  <Badge variant={field.enabled === false ? 'default' : 'success'}>{field.enabled === false ? '禁用' : '启用'}</Badge>
                  <span className="truncate text-sm font-medium text-[var(--color-text-primary)]">{outputName}</span>
                  <span className="rounded-md bg-[var(--color-bg-secondary)] px-2 py-1 font-mono text-[11px] text-[var(--color-text-muted)]">{outputShape}</span>
                </div>
                <Button type="button" size="sm" variant="ghost" className="text-red-500 hover:text-red-600" onClick={() => deleteCaptureField(index)}>
                  <Trash2 className="h-3.5 w-3.5" />
                  删除
                </Button>
              </div>
              <div className="grid gap-3 md:grid-cols-[92px_minmax(0,1fr)_140px]">
                <FormItem label="状态">
                  <Select value={field.enabled === false ? 'false' : 'true'} options={booleanOptions} onChange={event => patchCaptureField(index, { enabled: event.target.value === 'true' })} />
                </FormItem>
                <FormItem label="输出字段名">
                  <Input value={configToText(field.name || field.dataColumn || field.key)} placeholder="price / stock" onChange={event => patchCaptureField(index, { name: event.target.value })} />
                </FormItem>
                <FormItem label="来源">
                  <Select value={source} options={dynamicCaptureFieldSourceOptions} onChange={event => patchCaptureField(index, { source: event.target.value })} />
                </FormItem>
              </div>
              <div className="mt-3 grid gap-3 md:grid-cols-[140px_minmax(0,1fr)]">
                <FormItem label="查找方式">
                  <Select value={configToText(field.findBy || 'cssSelector')} options={selectorFindOptions} onChange={event => patchCaptureField(index, { findBy: event.target.value })} />
                </FormItem>
                <FormItem label="字段选择器">
                  <Input value={configToText(field.selector || field.relativeSelector)} placeholder="字段所在元素 selector，留空读取页面根元素" onChange={event => patchCaptureField(index, { selector: event.target.value })} />
                </FormItem>
              </div>
              {attributeLike ? (
                <div className="mt-3 space-y-3 rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] p-3">
                  <div className="grid gap-3 md:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
                    <FormItem label="下级 CSS 选择器">
                      <Input value={configToText(field.attributeChildSelector || field.childSelector)} placeholder="例如 a、img、nobr a:nth-of-type(1)，可留空" onChange={event => patchCaptureField(index, { attributeChildSelector: event.target.value })} />
                    </FormItem>
                    <FormItem label="自定义属性名">
                      <Input value={configToText(field.attributeName || field.attribute)} placeholder="data-price；取值数组为空时生效" onChange={event => patchCaptureField(index, { attributeName: event.target.value })} />
                    </FormItem>
                  </div>
                  <FormItem label="取值内容（可多选）" hint="多选后输出数组；再次点击已选项会取消。">
                    <div className="flex flex-wrap gap-2">
                      {dynamicCaptureValueTypeOptions.map(option => {
                        const selected = valueTypes.includes(option.value)
                        return (
                          <button
                            key={option.value}
                            type="button"
                            className={[
                              'rounded-md border px-2 py-1 text-xs transition-colors',
                              selected
                                ? 'border-[var(--color-accent)] bg-[var(--color-accent-muted)] text-[var(--color-accent)]'
                                : 'border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] text-[var(--color-text-secondary)] hover:bg-[var(--color-bg-muted)]',
                            ].join(' ')}
                            onClick={() => toggleFieldValueType(index, option.value)}
                          >
                            {option.label}
                          </button>
                        )
                      })}
                    </div>
                  </FormItem>
                  <FormItem label="取值数组源码" hint="每行一个，可写 attr:data-id、child:a|attr:href 等高级表达式。">
                    <Textarea rows={3} value={valueTypes.join('\n')} onChange={event => setFieldValueTypes(index, event.target.value)} />
                  </FormItem>
                </div>
              ) : null}
              <div className="mt-3 grid gap-3 md:grid-cols-2">
                <FormItem label="匹配多个">
                  <Select value={configToBool(field.multiple || field.elementMultiple) ? 'true' : 'false'} options={booleanOptions} onChange={event => patchCaptureField(index, { multiple: event.target.value === 'true', elementMultiple: event.target.value === 'true' })} />
                </FormItem>
                <FormItem label="必填">
                  <Select value={configToBool(field.required) ? 'true' : 'false'} options={booleanOptions} onChange={event => patchCaptureField(index, { required: event.target.value === 'true' })} />
                </FormItem>
              </div>
            </div>
          )
        })}
      </div>
    </div>
  )
}

function SelectorActionConfigField({
  value,
  onChange,
}: {
  value: unknown
  onChange: (value: WorkflowNodeConfig) => void
}) {
  const action = recordFromUnknown(value)
  const clickPoint = recordFromUnknown(action.clickPoint)

  function patchAction(patch: WorkflowNodeConfig) {
    onChange({ ...action, ...patch })
  }

  function patchClickPoint(patch: WorkflowNodeConfig) {
    patchAction({ clickPoint: { ...clickPoint, ...patch } })
  }

  return (
    <div className="space-y-3 rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] p-3">
      <div className="flex items-center gap-2 text-xs font-medium text-[var(--color-text-secondary)]">
        <MousePointer2 className="h-3.5 w-3.5" />
        元素拾取/录制回填的执行建议
      </div>
      <div className="grid gap-2 md:grid-cols-2">
        <FormItem label="查找方式">
          <Select value={configToText(action.findBy || 'cssSelector')} onChange={event => patchAction({ findBy: event.target.value })} options={selectorFindOptions} />
        </FormItem>
        <FormItem label="稳定性分数">
          <Input type="number" min={0} max={100} value={configToText(action.stabilityScore)} onChange={event => patchAction({ stabilityScore: Number(event.target.value || 0) })} />
        </FormItem>
      </div>
      <FormItem label="推荐选择器">
        <Textarea rows={2} value={configToText(action.recommendedSelector)} onChange={event => patchAction({ recommendedSelector: event.target.value })} />
      </FormItem>
      <div className="grid gap-2 md:grid-cols-2">
        <FormItem label="点击 X">
          <Input type="number" value={configToText(clickPoint.x)} onChange={event => patchClickPoint({ x: Number(event.target.value || 0) })} />
        </FormItem>
        <FormItem label="点击 Y">
          <Input type="number" value={configToText(clickPoint.y)} onChange={event => patchClickPoint({ y: Number(event.target.value || 0) })} />
        </FormItem>
      </div>
      <FormItem label="动作提示">
        <Input value={configToText(action.actionHint)} onChange={event => patchAction({ actionHint: event.target.value })} />
      </FormItem>
    </div>
  )
}

function InsertDataListField({
  value,
  editorContext,
  onChange,
}: {
  value: unknown
  editorContext: ConfigEditorContext
  onChange: (value: WorkflowNodeConfig[]) => void
}) {
  const rows = configArray<unknown>(value).map(row => isPlainObject(row) ? row : {})

  function addRow() {
    onChange([...rows, { type: 'column', name: '', value: '', isFile: false, action: 'default', filePath: '', xlsSheet: '', xlsRange: '' }])
  }

  function updateRow(index: number, patch: WorkflowNodeConfig) {
    onChange(rows.map((row, rowIndex) => rowIndex === index ? { ...row, ...patch } : row))
  }

  function deleteRow(index: number) {
    onChange(rows.filter((_, rowIndex) => rowIndex !== index))
  }

  return (
    <div className="space-y-3">
      {rows.length === 0 ? (
        <div className="rounded-lg border border-dashed border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] px-3 py-4 text-center text-xs text-[var(--color-text-muted)]">
          暂无插入数据
        </div>
      ) : rows.map((row, index) => {
        const itemType = configToText(row.type || 'column')
        const isFile = configToBool(row.isFile)
        return (
          <div key={index} className="rounded-lg border border-[var(--color-border-muted)] p-3">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="text-xs font-medium text-[var(--color-text-secondary)]">数据项 {index + 1}</div>
              <Button size="sm" variant="ghost" className="text-red-500 hover:text-red-600" onClick={() => deleteRow(index)}>
                <Trash2 className="h-3.5 w-3.5" />
                删除
              </Button>
            </div>
            <div className="mt-2 grid gap-3 md:grid-cols-[130px_minmax(0,1fr)_120px]">
              <FormItem label="写入目标">
                <Select value={itemType || 'column'} onChange={event => updateRow(index, { type: event.target.value })} options={[{ value: 'column', label: '数据列' }, { value: 'variable', label: '变量' }]} />
              </FormItem>
              <FormItem label={itemType === 'variable' ? '变量名' : '列名'}>
                <ReferenceInputField
                  value={row.name}
                  options={itemType === 'variable' ? editorContext.variableNames : editorContext.dataColumns}
                  placeholder={itemType === 'variable' ? 'variableName' : 'column_name'}
                  emptyText={itemType === 'variable' ? '暂无变量' : '暂无数据列'}
                  onChange={next => updateRow(index, { name: next })}
                />
              </FormItem>
              <FormItem label="来源">
                <Select value={isFile ? 'true' : 'false'} onChange={event => updateRow(index, { isFile: event.target.value === 'true' })} options={[{ value: 'false', label: '直接值' }, { value: 'true', label: '文件导入' }]} />
              </FormItem>
            </div>
            {isFile ? (
              <div className="mt-3 grid gap-3 md:grid-cols-[minmax(0,1fr)_160px]">
                <FormItem label="文件路径 / URL / Data URL">
                  <Input value={configToText(row.filePath)} placeholder="C:\\data.csv / https://... / data:..." onChange={event => updateRow(index, { filePath: event.target.value })} />
                </FormItem>
                <FormItem label="读取方式">
                  <Select value={configToText(row.action || 'default')} onChange={event => updateRow(index, { action: event.target.value })} options={insertDataFileActionOptions} />
                </FormItem>
                <FormItem label="xlsx 工作表">
                  <Input value={configToText(row.xlsSheet)} placeholder="Sheet1 或留空" onChange={event => updateRow(index, { xlsSheet: event.target.value })} />
                </FormItem>
                <FormItem label="xlsx 范围">
                  <Input value={configToText(row.xlsRange)} placeholder="A1:C20 或留空" onChange={event => updateRow(index, { xlsRange: event.target.value })} />
                </FormItem>
              </div>
            ) : (
              <FormItem label="值" className="mt-3">
                <Textarea rows={3} value={configToText(row.value)} placeholder='文本、JSON、{{variables.name}}' onChange={event => updateRow(index, { value: event.target.value })} />
              </FormItem>
            )}
          </div>
        )
      })}
      <Button size="sm" variant="secondary" onClick={addRow}>
        <Plus className="h-3.5 w-3.5" />
        添加数据
      </Button>
    </div>
  )
}

type DetailMergeFieldRow = {
  id: string
  name: string
  value: string
}

function DetailMergeConfigField({
  value,
  editorContext,
  onChange,
}: {
  value: unknown
  editorContext: ConfigEditorContext
  onChange: (value: WorkflowNodeConfig) => void
}) {
  const config = detailMergeConfigFromValue(value)
  const detailRows = detailMergeFieldRowsFromValue(detailMergeFirstConfiguredValue(config.details, config.parent, config.parentFields, config.detailFields))
  const topLevelRows = detailMergeFieldRowsFromValue(detailMergeFirstConfiguredValue(config.topLevel, config.product, config.productFields))
  const enabled = detailMergeBoolValue(config.enabled, true)
  const includeLastDetail = detailMergeBoolValue(config.includeLastDetail, true)
  const includeInsertedRow = detailMergeBoolValue(config.includeInsertedRow, true)
  const includeLastSkus = detailMergeBoolValue(config.includeLastSkus, true)
  const rowRole = configToText(config.rowRole || config.mergeRowInto || 'details')
  const mode = configToText(config.mode || config.appendMode || 'append')
  const skusVariable = configToText(config.skusVariable || config.skuVariable || config.rowsVariable)

  function patchConfig(patch: WorkflowNodeConfig) {
    onChange(cleanDetailMergeConfig({ ...config, ...patch }))
  }

  return (
    <div className="space-y-3">
      <div className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] px-3 py-2 text-xs leading-5 text-[var(--color-text-muted)]">
        默认会合并当前点击对象、上次详情字段和上次 SKU。这里填写任意细化规则后，即使上方“追加到商品详情结果”为否，仍会按本规则执行；如需临时关闭，请把“启用细化合并”设为否。
      </div>

      <div className="grid gap-3 md:grid-cols-3">
        <FormItem label="启用细化合并">
          <Select
            value={enabled ? 'true' : 'false'}
            options={booleanOptions}
            onChange={event => patchConfig({ enabled: event.target.value === 'true' })}
          />
        </FormItem>
        <FormItem label="写入模式">
          <Select
            value={mode || 'append'}
            options={[
              { value: 'append', label: '追加到详情结果' },
              { value: 'replace-last', label: '替换最后一条详情结果' },
            ]}
            onChange={event => patchConfig({ mode: event.target.value })}
          />
        </FormItem>
        <FormItem label="当前插入行用途">
          <Select
            value={rowRole || 'details'}
            options={[
              { value: 'details', label: '作为商品父级字段' },
              { value: 'skus', label: '作为 SKU 明细行' },
              { value: 'both', label: '父级字段和 SKU 都写入' },
            ]}
            onChange={event => patchConfig({ rowRole: event.target.value })}
          />
        </FormItem>
        <FormItem label="包含上次详情字段">
          <Select
            value={includeLastDetail ? 'true' : 'false'}
            options={booleanOptions}
            onChange={event => patchConfig({ includeLastDetail: event.target.value === 'true' })}
          />
        </FormItem>
        <FormItem label="包含当前插入行">
          <Select
            value={includeInsertedRow ? 'true' : 'false'}
            options={booleanOptions}
            onChange={event => patchConfig({ includeInsertedRow: event.target.value === 'true' })}
          />
        </FormItem>
        <FormItem label="包含上次 SKU">
          <Select
            value={includeLastSkus ? 'true' : 'false'}
            options={booleanOptions}
            onChange={event => patchConfig({ includeLastSkus: event.target.value === 'true' })}
          />
        </FormItem>
      </div>

      <FormItem label="SKU 来源变量" hint="为空时优先使用 __lastSkus，再回退到 last.skus。">
        <ReferenceInputField
          value={skusVariable}
          options={editorContext.variableNames}
          placeholder="__lastSkus"
          emptyText="暂无变量，可直接输入"
          onChange={next => patchConfig({ skusVariable: next })}
        />
      </FormItem>

      <DetailMergeFieldList
        title="额外商品父级字段"
        description="写入 detailResult.details，可用于补充店铺名、商品名、分类、详情页 URL 等字段。值支持 {{variables.xxx}} / {{last.currentTarget.href}} 模板。"
        rows={detailRows}
        editorContext={editorContext}
        onChange={rows => patchConfig({ details: detailMergeListFromRows(rows) })}
      />

      <DetailMergeFieldList
        title="商品顶层字段"
        description="写入 detailResult 顶层，适合放 itemId、detailUrl、sourceUrl 等需要和 details/skus 平级的字段。"
        rows={topLevelRows}
        editorContext={editorContext}
        onChange={rows => patchConfig({ topLevel: detailMergeListFromRows(rows) })}
      />
    </div>
  )
}

function DetailMergeFieldList({
  title,
  description,
  rows,
  editorContext,
  onChange,
}: {
  title: string
  description: string
  rows: DetailMergeFieldRow[]
  editorContext: ConfigEditorContext
  onChange: (rows: DetailMergeFieldRow[]) => void
}) {
  function updateRow(rowId: string, patch: Partial<DetailMergeFieldRow>) {
    onChange(rows.map(row => row.id === rowId ? { ...row, ...patch } : row))
  }

  function deleteRow(rowId: string) {
    onChange(rows.filter(row => row.id !== rowId))
  }

  return (
    <div className="rounded-lg border border-[var(--color-border-muted)]">
      <div className="flex flex-wrap items-start justify-between gap-3 border-b border-[var(--color-border-muted)] px-3 py-2">
        <div>
          <div className="text-xs font-semibold text-[var(--color-text-secondary)]">{title}</div>
          <div className="mt-0.5 text-[11px] leading-5 text-[var(--color-text-muted)]">{description}</div>
        </div>
        <Button
          size="sm"
          variant="secondary"
          onClick={() => onChange([...rows, { id: makeShortID('detail-field'), name: '', value: '' }])}
        >
          <Plus className="h-3.5 w-3.5" />
          添加字段
        </Button>
      </div>
      {rows.length === 0 ? (
        <div className="px-3 py-5 text-xs text-[var(--color-text-muted)]">暂无额外字段，运行时会使用默认合并来源。</div>
      ) : (
        <div className="divide-y divide-[var(--color-border-muted)]">
          {rows.map((row, index) => (
            <div key={row.id} className="grid gap-2 px-3 py-3 lg:grid-cols-[180px_minmax(0,1fr)_74px]">
              <FormItem label={`字段名 ${index + 1}`}>
                <Input value={row.name} placeholder="shopName / price / itemId" onChange={event => updateRow(row.id, { name: event.target.value })} />
              </FormItem>
              <FormItem label="字段值">
                <div className="space-y-2">
                  <Textarea rows={2} value={row.value} placeholder="{{variables.xxx}} 或固定文本 / JSON" onChange={event => updateRow(row.id, { value: event.target.value })} />
                  <TemplateTokenChips
                    tokens={editorContext.templateTokens}
                    onInsert={token => updateRow(row.id, { value: appendTemplateToken(row.value, token) })}
                  />
                </div>
              </FormItem>
              <Button size="sm" variant="ghost" className="self-end text-red-500 hover:text-red-600" onClick={() => deleteRow(row.id)}>
                <Trash2 className="h-3.5 w-3.5" />
                删除
              </Button>
            </div>
          ))}
        </div>
      )}
    </div>
  )
}

type DataMappingFieldRow = {
  id: string
  sourceName: string
  sourcePath: string
  outputName: string
}

const dataMappingPathPresets = [
  'target.itemId',
  'target.detailUrl',
  'target.sourceUrl',
  'details.shopName',
  'details.detailTitle',
  'details.category',
  'skus.0.price',
  'skus.0.颜色分类',
  'skus.0.尺寸',
  'itemId',
  'detailUrl',
  'shopName',
  'detailTitle',
  'price',
  '颜色分类',
  '尺寸',
]

function DataMappingListField({
  value,
  editorContext,
  onChange,
}: {
  value: unknown
  editorContext: ConfigEditorContext
  onChange: (value: WorkflowNodeConfig[]) => void
}) {
  const rows = dataMappingRowsFromValue(value)
  const sourceOptions = uniqueTextValues([...editorContext.dataColumns, ...dataMappingPathPresets.map(path => dataMappingLastPathSegment(path))])

  function save(nextRows: DataMappingFieldRow[]) {
    onChange(dataMappingConfigFromRows(nextRows))
  }

  function updateRow(rowId: string, patch: Partial<DataMappingFieldRow>) {
    save(rows.map(row => row.id === rowId ? { ...row, ...patch } : row))
  }

  function deleteRow(rowId: string) {
    save(rows.filter(row => row.id !== rowId))
  }

  return (
    <div className="space-y-3">
      <div className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] px-3 py-2 text-xs leading-5 text-[var(--color-text-muted)]">
        来源字段用于平铺表格或 SKU 展开结果；路径用于详情父子结构。输出字段名为空时会沿用来源字段或路径末级字段名。
      </div>
      {rows.length === 0 ? (
        <div className="rounded-lg border border-dashed border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] px-3 py-4 text-center text-xs text-[var(--color-text-muted)]">
          暂无字段映射；不配置时会原样输出来源数据。
        </div>
      ) : (
        <div className="divide-y divide-[var(--color-border-muted)] rounded-lg border border-[var(--color-border-muted)]">
          <div className="hidden gap-2 px-3 py-2 text-[11px] font-medium text-[var(--color-text-muted)] lg:grid lg:grid-cols-[minmax(0,1fr)_minmax(0,1.2fr)_minmax(0,1fr)_72px]">
            <div>来源字段</div>
            <div>嵌套路径</div>
            <div>输出字段名</div>
            <div>操作</div>
          </div>
          {rows.map((row, index) => (
            <div key={row.id} className="grid gap-2 px-3 py-3 lg:grid-cols-[minmax(0,1fr)_minmax(0,1.2fr)_minmax(0,1fr)_72px]">
              <FormItem label={`来源字段 ${index + 1}`}>
                <ReferenceInputField
                  value={row.sourceName}
                  options={sourceOptions}
                  placeholder="shopName / price"
                  emptyText="暂无来源字段，可直接输入"
                  onChange={next => updateRow(row.id, { sourceName: next })}
                />
              </FormItem>
              <FormItem label="路径">
                <div className="space-y-2">
                  <Input value={row.sourcePath} placeholder="details.shopName / skus.0.price" onChange={event => updateRow(row.id, { sourcePath: event.target.value })} />
                  <div className="flex max-h-16 flex-wrap gap-1 overflow-auto">
                    {dataMappingPathPresets.slice(0, 12).map(path => (
                      <button
                        key={path}
                        type="button"
                        className={[
                          'rounded-md border px-2 py-1 font-mono text-[11px] transition-colors',
                          row.sourcePath === path
                            ? 'border-[var(--color-accent)] bg-[var(--color-accent-muted)] text-[var(--color-accent)]'
                            : 'border-[var(--color-border-muted)] text-[var(--color-text-secondary)] hover:bg-[var(--color-bg-muted)]',
                        ].join(' ')}
                        onClick={() => updateRow(row.id, { sourcePath: row.sourcePath === path ? '' : path })}
                      >
                        {path}
                      </button>
                    ))}
                  </div>
                </div>
              </FormItem>
              <FormItem label="输出字段名">
                <Input value={row.outputName} placeholder={row.sourceName || dataMappingLastPathSegment(row.sourcePath) || '输出字段'} onChange={event => updateRow(row.id, { outputName: event.target.value })} />
              </FormItem>
              <Button size="sm" variant="ghost" className="self-end text-red-500 hover:text-red-600" onClick={() => deleteRow(row.id)}>
                <Trash2 className="h-3.5 w-3.5" />
                删除
              </Button>
            </div>
          ))}
        </div>
      )}
      <div className="flex flex-wrap items-center gap-2">
        <Button size="sm" variant="secondary" onClick={() => save([...rows, { id: makeShortID('mapping'), sourceName: '', sourcePath: '', outputName: '' }])}>
          <Plus className="h-3.5 w-3.5" />
          添加映射
        </Button>
        <Badge variant="default">路径优先；路径为空时读取来源字段</Badge>
      </div>
    </div>
  )
}

function ConditionBuilderField({
  value,
  scope,
  editorContext,
  onChange,
}: {
  value: unknown
  scope: ConditionBuilderScope
  editorContext: ConfigEditorContext
  onChange: (value: unknown) => void
}) {
  const paths = conditionDraftPathsFromValue(value, scope)

  function save(nextPaths: ConditionDraftPath[]) {
    onChange(scope === 'groups' ? conditionGroupsFromDraft(nextPaths[0]?.groups || []) : conditionPathsFromDraft(nextPaths))
  }

  function updatePath(pathIndex: number, patch: Partial<ConditionDraftPath>) {
    save(paths.map((path, index) => index === pathIndex ? { ...path, ...patch } : path))
  }

  function addPath() {
    save([...paths, createConditionDraftPath(`路径 ${paths.length + 1}`)])
  }

  function deletePath(pathIndex: number) {
    const next = paths.filter((_, index) => index !== pathIndex)
    save(next.length > 0 ? next : [createConditionDraftPath('默认路径')])
  }

  function updateGroups(pathIndex: number, groups: ConditionDraftGroup[]) {
    updatePath(pathIndex, { groups })
  }

  return (
    <div className="space-y-3">
      {paths.map((path, pathIndex) => (
        <div key={path.id} className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3">
          {scope === 'paths' ? (
            <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
              <div className="grid min-w-0 flex-1 gap-2 md:grid-cols-[140px_minmax(0,1fr)]">
                <FormItem label="路径 ID">
                  <Input value={path.id} onChange={event => updatePath(pathIndex, { id: event.target.value || makeShortID('path') })} />
                </FormItem>
                <FormItem label="路径名称">
                  <Input value={path.name} onChange={event => updatePath(pathIndex, { name: event.target.value })} />
                </FormItem>
              </div>
              <Button size="sm" variant="ghost" className="text-red-500 hover:text-red-600" onClick={() => deletePath(pathIndex)}>
                <Trash2 className="h-3.5 w-3.5" />
                删除路径
              </Button>
            </div>
          ) : null}
          <ConditionGroupEditor
            groups={path.groups}
            editorContext={editorContext}
            onChange={groups => updateGroups(pathIndex, groups)}
          />
        </div>
      ))}
      {scope === 'paths' ? (
        <Button size="sm" variant="secondary" onClick={addPath}>
          <GitBranch className="h-3.5 w-3.5" />
          添加条件路径
        </Button>
      ) : null}
    </div>
  )
}

function ConditionGroupEditor({
  groups,
  editorContext,
  onChange,
}: {
  groups: ConditionDraftGroup[]
  editorContext: ConfigEditorContext
  onChange: (groups: ConditionDraftGroup[]) => void
}) {
  const normalizedGroups = groups.length > 0 ? groups : [createConditionDraftGroup()]

  function updateGroup(index: number, patch: Partial<ConditionDraftGroup>) {
    onChange(normalizedGroups.map((group, groupIndex) => groupIndex === index ? { ...group, ...patch } : group))
  }

  function addGroup() {
    onChange([...normalizedGroups, createConditionDraftGroup()])
  }

  function deleteGroup(index: number) {
    const next = normalizedGroups.filter((_, groupIndex) => groupIndex !== index)
    onChange(next.length > 0 ? next : [createConditionDraftGroup()])
  }

  return (
    <div className="space-y-3">
      {normalizedGroups.map((group, groupIndex) => {
        const rules = group.rules.length > 0 ? group.rules : [createConditionDraftRule()]
        return (
          <div key={group.id} className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] p-3">
            <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
              <div className="text-xs font-medium text-[var(--color-text-secondary)]">OR 分组 {groupIndex + 1} / 组内条件全部满足</div>
              <Button size="sm" variant="ghost" className="text-red-500 hover:text-red-600" onClick={() => deleteGroup(groupIndex)}>
                <Trash2 className="h-3.5 w-3.5" />
                删除分组
              </Button>
            </div>
            <div className="space-y-2">
              {rules.map((rule, ruleIndex) => (
                <ConditionRuleEditor
                  key={rule.id}
                  rule={rule}
                  editorContext={editorContext}
                  onChange={nextRule => updateGroup(groupIndex, { rules: rules.map((item, index) => index === ruleIndex ? nextRule : item) })}
                  onDelete={() => updateGroup(groupIndex, { rules: rules.filter((_, index) => index !== ruleIndex) })}
                />
              ))}
            </div>
            <Button size="sm" variant="secondary" className="mt-2" onClick={() => updateGroup(groupIndex, { rules: [...rules, createConditionDraftRule()] })}>
              <Plus className="h-3.5 w-3.5" />
              添加 AND 条件
            </Button>
          </div>
        )
      })}
      <Button size="sm" variant="secondary" onClick={addGroup}>
        <Plus className="h-3.5 w-3.5" />
        添加 OR 分组
      </Button>
    </div>
  )
}

function ConditionRuleEditor({
  rule,
  editorContext,
  onChange,
  onDelete,
}: {
  rule: ConditionDraftRule
  editorContext: ConfigEditorContext
  onChange: (rule: ConditionDraftRule) => void
  onDelete: () => void
}) {
  const compareNeedsRight = !['itr', 'ifl'].includes(rule.operator)
  return (
    <div className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3">
      <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
        <Select className="w-40" value={rule.mode} onChange={event => onChange({ ...rule, mode: event.target.value })} options={conditionModeOptions} />
        <Button size="sm" variant="ghost" className="text-red-500 hover:text-red-600" onClick={onDelete}>
          <Trash2 className="h-3.5 w-3.5" />
          删除
        </Button>
      </div>
      {rule.mode === 'compare' ? (
        <div className="grid gap-3 md:grid-cols-[150px_minmax(0,1fr)]">
          <FormItem label="左值来源">
            <Select value={rule.leftSource} onChange={event => onChange({ ...rule, leftSource: event.target.value })} options={conditionLeftSourceOptions} />
          </FormItem>
          <ConditionLeftValueEditor rule={rule} editorContext={editorContext} onChange={onChange} />
          <FormItem label="比较符">
            <Select value={rule.operator} onChange={event => onChange({ ...rule, operator: event.target.value })} options={conditionCompareOptions} />
          </FormItem>
          {compareNeedsRight ? (
            <FormItem label="右值">
              <Input value={rule.rightValue} placeholder='文本、数字、{{variables.name}}' onChange={event => onChange({ ...rule, rightValue: event.target.value })} />
            </FormItem>
          ) : (
            <div className="self-end rounded-md bg-[var(--color-bg-secondary)] px-3 py-2 text-xs text-[var(--color-text-muted)]">该比较符不需要右值</div>
          )}
        </div>
      ) : null}
      {rule.mode === 'element' ? (
        <div className="grid gap-3 md:grid-cols-2">
          <FormItem label="元素条件">
            <Select value={rule.elementType} onChange={event => onChange({ ...rule, elementType: event.target.value })} options={conditionElementTypeOptions} />
          </FormItem>
          <FormItem label="查找方式">
            <Select value={rule.findBy} onChange={event => onChange({ ...rule, findBy: event.target.value })} options={selectorFindOptions} />
          </FormItem>
          <FormItem label="选择器" className="md:col-span-2">
            <Textarea rows={2} value={rule.selector} placeholder=".item 或 //div" onChange={event => onChange({ ...rule, selector: event.target.value })} />
          </FormItem>
          {rule.elementType === 'element#attribute' ? (
            <FormItem label="属性名">
              <Input value={rule.attrName} placeholder="href" onChange={event => onChange({ ...rule, attrName: event.target.value })} />
            </FormItem>
          ) : null}
          {rule.elementType === 'element#text' ? (
            <FormItem label="使用 textContent">
              <Select value={rule.useTextContent ? 'true' : 'false'} onChange={event => onChange({ ...rule, useTextContent: event.target.value === 'true' })} options={booleanOptions} />
            </FormItem>
          ) : null}
        </div>
      ) : null}
      {rule.mode === 'data-exists' ? (
        <FormItem label="数据路径">
          <Input value={rule.dataPath} placeholder="variables.name / last.value / table.0.name" onChange={event => onChange({ ...rule, dataPath: event.target.value })} />
        </FormItem>
      ) : null}
      {rule.mode === 'code' ? (
        <FormItem label="JavaScript 条件">
          <CodeConfigField value={rule.code} language="javascript" rows={6} placeholder="return variables.count > 0" onChange={next => onChange({ ...rule, code: next })} />
        </FormItem>
      ) : null}
    </div>
  )
}

function ConditionLeftValueEditor({
  rule,
  editorContext,
  onChange,
}: {
  rule: ConditionDraftRule
  editorContext: ConfigEditorContext
  onChange: (rule: ConditionDraftRule) => void
}) {
  if (rule.leftSource === 'variable') {
    return (
      <FormItem label="变量">
        <ReferenceInputField value={rule.leftValue} options={editorContext.variableNames} emptyText="暂无变量" onChange={next => onChange({ ...rule, leftValue: next })} />
      </FormItem>
    )
  }
  if (rule.leftSource === 'element-text' || rule.leftSource === 'element-attribute') {
    return (
      <div className="grid gap-2 md:grid-cols-[120px_minmax(0,1fr)]">
        <FormItem label="查找方式">
          <Select value={rule.findBy} onChange={event => onChange({ ...rule, findBy: event.target.value })} options={selectorFindOptions} />
        </FormItem>
        <FormItem label="元素选择器">
          <Input value={rule.selector} onChange={event => onChange({ ...rule, selector: event.target.value })} />
        </FormItem>
        {rule.leftSource === 'element-attribute' ? (
          <FormItem label="属性名">
            <Input value={rule.attrName} placeholder="href" onChange={event => onChange({ ...rule, attrName: event.target.value })} />
          </FormItem>
        ) : null}
      </div>
    )
  }
  return (
    <FormItem label={rule.leftSource === 'last' ? '上一步输出路径' : '左值'}>
      <Input value={rule.leftValue} placeholder={rule.leftSource === 'last' ? 'value 或 {{last.value}}' : '文本、数字或模板'} onChange={event => onChange({ ...rule, leftValue: event.target.value })} />
    </FormItem>
  )
}

function PackagesPanel({
  workflowId,
  definition,
}: {
  workflowId: string
  definition: WorkflowDefinition
}) {
  const [packages, setPackages] = useState<ProtoRpaDesignerPackage[]>([])
  const [loading, setLoading] = useState(false)
  const [busy, setBusy] = useState('')
  const [modalOpen, setModalOpen] = useState(false)
  const [form, setForm] = useState<DesignerPackageForm>(() => createDesignerPackageForm('', stringifyWorkflowDefinition(definition)))
  const [deleteTarget, setDeleteTarget] = useState<ProtoRpaDesignerPackage | null>(null)
  const packageImportInputRef = useRef<HTMLInputElement | null>(null)
  const currentDefinitionJson = useMemo(() => stringifyWorkflowDefinition(definition), [definition])
  const totalNodeCount = packages.reduce((total, item) => total + item.nodeCount, 0)
  const totalEdgeCount = packages.reduce((total, item) => total + item.edgeCount, 0)
  const latestUpdatedAt = packages.reduce((latest, item) => {
    if (!item.updatedAt) return latest
    if (!latest) return item.updatedAt
    return new Date(item.updatedAt).getTime() > new Date(latest).getTime() ? item.updatedAt : latest
  }, '')

  useEffect(() => {
    if (!workflowId) {
      setPackages([])
      setLoading(false)
      return
    }
    let cancelled = false
    async function loadPackages() {
      setLoading(true)
      try {
        const next = await listRpaDesignerPackages(workflowId)
        if (!cancelled) setPackages(next)
      } catch (error) {
        if (!cancelled) toast.error(errorToMessage(error, '加载 Designer 包失败'))
      } finally {
        if (!cancelled) setLoading(false)
      }
    }
    void loadPackages()
    return () => {
      cancelled = true
    }
  }, [workflowId])

  async function refreshPackages(showToast = false) {
    if (!workflowId) {
      setPackages([])
      return
    }
    setLoading(true)
    try {
      const next = await listRpaDesignerPackages(workflowId)
      setPackages(next)
      if (showToast) toast.success('包列表已刷新')
    } catch (error) {
      toast.error(errorToMessage(error, '刷新 Designer 包失败'))
    } finally {
      setLoading(false)
    }
  }

  function openCreateModal() {
    if (!workflowId) {
      toast.warning('请先打开一个工作流')
      return
    }
    setForm(createDesignerPackageForm('', currentDefinitionJson))
    setModalOpen(true)
  }

  function openEditModal(item: ProtoRpaDesignerPackage) {
    const packageMeta = designerPackageMetaFromDefinition(item.definitionJson)
    setForm({
      packageId: item.packageId,
      name: item.name,
      description: item.description,
      packageType: normalizeDesignerPackageType(item.packageType),
      packageVersion: packageMeta.version,
      dependenciesText: packageMeta.dependencies.join('\n'),
      reuseScope: packageMeta.reuseScope,
      definitionJson: item.definitionJson || currentDefinitionJson,
    })
    setModalOpen(true)
  }

  async function savePackage(nextForm: DesignerPackageForm) {
    if (!workflowId) {
      toast.warning('请先打开一个工作流')
      return
    }
    const name = nextForm.name.trim()
    if (!name) {
      toast.warning('请填写包名称')
      return
    }
    setBusy('save')
    try {
      const saved = await saveRpaDesignerPackage({
        packageId: nextForm.packageId || undefined,
        workflowId,
        name,
        description: nextForm.description.trim(),
        packageType: nextForm.packageType,
        definitionJson: definitionJsonWithDesignerPackageMeta(nextForm.definitionJson || currentDefinitionJson, packageMetaFromForm(nextForm)),
      })
      setPackages(current => upsertDesignerPackage(current, saved))
      setModalOpen(false)
      toast.success(nextForm.packageId ? '包信息已保存' : '当前流程已保存为包')
    } catch (error) {
      toast.error(errorToMessage(error, '保存 Designer 包失败'))
    } finally {
      setBusy('')
    }
  }

  async function updatePackageDefinition(item: ProtoRpaDesignerPackage) {
    if (!workflowId) return
    setBusy(`update:${item.packageId}`)
    try {
      const packageMeta = {
        ...designerPackageMetaFromDefinition(item.definitionJson),
        updatedAt: new Date().toISOString(),
      }
      const saved = await saveRpaDesignerPackage({
        packageId: item.packageId,
        workflowId,
        name: item.name,
        description: item.description,
        packageType: normalizeDesignerPackageType(item.packageType),
        definitionJson: definitionJsonWithDesignerPackageMeta(currentDefinitionJson, packageMeta),
      })
      setPackages(current => upsertDesignerPackage(current, saved))
      toast.success('包内容已更新为当前画布')
    } catch (error) {
      toast.error(errorToMessage(error, '更新 Designer 包失败'))
    } finally {
      setBusy('')
    }
  }

  async function copyPackage(item: ProtoRpaDesignerPackage) {
    setBusy(`copy:${item.packageId}`)
    try {
      const copied = await copyRpaDesignerPackage(item.packageId)
      setPackages(current => upsertDesignerPackage(current, copied))
      toast.success('包已复制')
    } catch (error) {
      toast.error(errorToMessage(error, '复制 Designer 包失败'))
    } finally {
      setBusy('')
    }
  }

  async function deletePackage() {
    if (!deleteTarget) return
    setBusy(`delete:${deleteTarget.packageId}`)
    try {
      await deleteRpaDesignerPackage(deleteTarget.packageId)
      setPackages(current => current.filter(item => item.packageId !== deleteTarget.packageId))
      setDeleteTarget(null)
      toast.success('包已删除')
    } catch (error) {
      toast.error(errorToMessage(error, '删除 Designer 包失败'))
    } finally {
      setBusy('')
    }
  }

  function exportPackage(item: ProtoRpaDesignerPackage) {
    downloadJsonFile(`designer-package-${sanitizeFileSegment(item.name || item.packageId)}.json`, designerPackageExportPayload(workflowId, [item], 'trace-rpa-designer-package'))
    toast.success('包 JSON 已导出')
  }

  function exportAllPackages() {
    if (packages.length === 0) {
      toast.warning('暂无可导出的包')
      return
    }
    downloadJsonFile(`designer-packages-${sanitizeFileSegment(workflowId)}.json`, designerPackageExportPayload(workflowId, packages, 'trace-rpa-designer-packages'))
    toast.success('包列表 JSON 已导出')
  }

  async function importPackagesFile(event: ReactChangeEvent<HTMLInputElement>) {
    const file = event.target.files?.[0]
    event.target.value = ''
    if (!file) return
    if (!workflowId) {
      toast.warning('请先打开一个工作流')
      return
    }
    setBusy('import')
    try {
      const parsed = JSON.parse(await file.text()) as unknown
      const importedItems = designerPackagesFromImportFile(parsed)
      if (importedItems.length === 0) {
        toast.warning('导入文件中没有可用包')
        return
      }
      const names = new Set(packages.map(item => item.name.trim()).filter(Boolean))
      const savedItems: ProtoRpaDesignerPackage[] = []
      for (const item of importedItems) {
        const name = uniqueDesignerPackageName(item.name, names)
        names.add(name)
        const saved = await saveRpaDesignerPackage({
          workflowId,
          name,
          description: item.description,
          packageType: item.packageType,
          definitionJson: definitionJsonWithDesignerPackageMeta(item.definitionJson, item.packageMeta),
        })
        savedItems.push(saved)
      }
      setPackages(current => savedItems.reduce((nextPackages, item) => upsertDesignerPackage(nextPackages, item), current))
      toast.success(`已导入 ${savedItems.length} 个包`)
    } catch (error) {
      toast.error(errorToMessage(error, '导入 Designer 包失败'))
    } finally {
      setBusy('')
    }
  }

  if (!workflowId) {
    return <EmptyDashboardState icon={<Package className="h-5 w-5" />} title="请选择工作流" description="打开一个工作流后，可保存当前流程为可复用包。" />
  }

  if (loading && packages.length === 0) {
    return <EmptyDashboardState icon={<RefreshCw className="h-5 w-5 animate-spin" />} title="正在加载包" description="正在读取当前工作流的 Designer 包。" />
  }

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <div className="text-sm font-semibold text-[var(--color-text-primary)]">Designer 包</div>
          <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">
            {packages.length > 0 ? `当前工作流已有 ${packages.length} 个包` : '保存当前流程后可在后续模块组、节点包中复用'}
          </div>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <input
            ref={packageImportInputRef}
            type="file"
            accept="application/json,.json"
            className="hidden"
            onChange={event => void importPackagesFile(event)}
          />
          <Button size="sm" variant="secondary" onClick={() => void refreshPackages(true)} loading={loading}>
            {!loading ? <RefreshCw className="h-3.5 w-3.5" /> : null}
            刷新
          </Button>
          <Button size="sm" variant="secondary" onClick={exportAllPackages} disabled={packages.length === 0 || busy === 'import'}>
            <Download className="h-3.5 w-3.5" />
            导出全部
          </Button>
          <Button size="sm" variant="secondary" onClick={() => packageImportInputRef.current?.click()} loading={busy === 'import'}>
            {busy !== 'import' ? <UploadCloud className="h-3.5 w-3.5" /> : null}
            导入 JSON
          </Button>
          <Button size="sm" onClick={openCreateModal} disabled={!workflowId}>
            <Package className="h-3.5 w-3.5" />
            保存当前流程为包
          </Button>
        </div>
      </div>

      <div className="grid gap-3 md:grid-cols-4">
        <MetricPanel label="包数量" value={String(packages.length)} hint="当前工作流" icon={<Package className="h-4 w-4" />} />
        <MetricPanel label="节点总数" value={String(totalNodeCount)} hint="包内 workflow nodes" icon={<Blocks className="h-4 w-4" />} />
        <MetricPanel label="连线总数" value={String(totalEdgeCount)} hint="包内 workflow edges" icon={<GitBranch className="h-4 w-4" />} />
        <MetricPanel label="最近更新" value={latestUpdatedAt ? formatDesignerDateTime(latestUpdatedAt).slice(0, 10) : '-'} hint={latestUpdatedAt ? formatDesignerDateTime(latestUpdatedAt) : '暂无记录'} icon={<Clock className="h-4 w-4" />} />
      </div>

      <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-primary)]">
        <div className="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--color-border-muted)] px-4 py-3">
          <div>
            <div className="text-sm font-semibold text-[var(--color-text-primary)]">包列表</div>
            <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">{packages.length} 条记录</div>
          </div>
        </div>
        {packages.length === 0 ? (
          <div className="px-4 py-6">
            <EmptyDashboardState icon={<Package className="h-5 w-5" />} title="暂无包" description="点击上方按钮把当前流程保存为包。" />
          </div>
        ) : (
          <div className="divide-y divide-[var(--color-border-muted)]">
            {packages.map(item => {
              const packageMeta = designerPackageMetaFromDefinition(item.definitionJson)
              return (
              <div key={item.packageId} className="grid gap-3 px-4 py-3 xl:grid-cols-[minmax(220px,1fr)_minmax(180px,0.5fr)_minmax(160px,0.45fr)_auto]">
                <div className="min-w-0">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="truncate text-sm font-medium text-[var(--color-text-primary)]" title={item.name}>{item.name}</span>
                    <Badge variant={designerPackageBadgeVariant(item.packageType)}>{designerPackageTypeText(item.packageType)}</Badge>
                    <Badge variant="info">v{packageMeta.version}</Badge>
                  </div>
                  <div className="mt-1 truncate font-mono text-[11px] text-[var(--color-text-muted)]">{item.packageId}</div>
                  {item.description ? <div className="mt-1 line-clamp-2 text-xs text-[var(--color-text-secondary)]">{item.description}</div> : null}
                </div>
                <div className="text-xs text-[var(--color-text-muted)]">
                  <div>{item.nodeCount} 节点 / {item.edgeCount} 连线</div>
                  <div className="mt-1 font-mono">{formatStorageBytes(item.definitionJson.length)}</div>
                  <div className="mt-1">{packageMeta.dependencies.length} 个依赖 / {designerPackageReuseScopeText(packageMeta.reuseScope)}</div>
                </div>
                <div className="text-xs text-[var(--color-text-muted)]">
                  <div>更新：{formatDesignerDateTime(item.updatedAt)}</div>
                  <div className="mt-1">创建：{formatDesignerDateTime(item.createdAt)}</div>
                </div>
                <div className="flex flex-wrap items-center justify-end gap-2">
                  <Button size="sm" variant="secondary" onClick={() => void updatePackageDefinition(item)} loading={busy === `update:${item.packageId}`}>
                    {busy !== `update:${item.packageId}` ? <Save className="h-3.5 w-3.5" /> : null}
                    更新
                  </Button>
                  <Button size="sm" variant="ghost" onClick={() => openEditModal(item)}>
                    <Pencil className="h-3.5 w-3.5" />
                    编辑
                  </Button>
                  <Button size="sm" variant="ghost" onClick={() => void copyPackage(item)} loading={busy === `copy:${item.packageId}`}>
                    {busy !== `copy:${item.packageId}` ? <Copy className="h-3.5 w-3.5" /> : null}
                    复制
                  </Button>
                  <Button size="sm" variant="ghost" onClick={() => exportPackage(item)}>
                    <Download className="h-3.5 w-3.5" />
                    导出
                  </Button>
                  <Button size="sm" variant="ghost" className="text-red-500 hover:text-red-600" onClick={() => setDeleteTarget(item)} disabled={busy === `delete:${item.packageId}`}>
                    <Trash2 className="h-3.5 w-3.5" />
                    删除
                  </Button>
                </div>
              </div>
              )
            })}
          </div>
        )}
      </div>

      <PackageSaveModal
        open={modalOpen}
        form={form}
        saving={busy === 'save'}
        onClose={() => setModalOpen(false)}
        onChange={setForm}
        onSubmit={savePackage}
      />

      <ConfirmModal
        open={Boolean(deleteTarget)}
        onClose={() => setDeleteTarget(null)}
        onConfirm={() => void deletePackage()}
        title="删除包"
        content={deleteTarget ? `确定删除「${deleteTarget.name}」吗？` : ''}
        confirmText="删除"
        danger
      />
    </div>
  )
}

function PackageSaveModal({
  open,
  form,
  saving,
  onClose,
  onChange,
  onSubmit,
}: {
  open: boolean
  form: DesignerPackageForm
  saving: boolean
  onClose: () => void
  onChange: (form: DesignerPackageForm) => void
  onSubmit: (form: DesignerPackageForm) => Promise<void>
}) {
  const [error, setError] = useState('')

  useEffect(() => {
    if (open) setError('')
  }, [open, form.packageId])

  function patchForm(patch: Partial<DesignerPackageForm>) {
    onChange({ ...form, ...patch })
    setError('')
  }

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!form.name.trim()) {
      setError('请填写包名称')
      return
    }
    await onSubmit(form)
  }

  return (
    <Modal
      open={open}
      onClose={onClose}
      title={form.packageId ? '编辑包' : '保存当前流程为包'}
      width="560px"
      footer={
        <>
          <Button type="button" variant="secondary" onClick={onClose} disabled={saving}>取消</Button>
          <Button type="submit" form="rpa-designer-package-form" loading={saving}>保存</Button>
        </>
      }
    >
      <form id="rpa-designer-package-form" className="space-y-4" onSubmit={handleSubmit}>
        {error ? (
          <div className="rounded-lg border border-[var(--color-error)]/30 bg-[var(--color-error)]/10 px-3 py-2 text-sm text-[var(--color-error)]">
            {error}
          </div>
        ) : null}
        <FormItem label="包名称" required>
          <Input value={form.name} onChange={event => patchForm({ name: event.target.value })} placeholder="例如：登录校验模块" />
        </FormItem>
        <FormItem label="类型">
          <Select value={form.packageType} onChange={event => patchForm({ packageType: normalizeDesignerPackageType(event.target.value) })} options={designerPackageTypeOptions} />
        </FormItem>
        <div className="grid gap-3 md:grid-cols-2">
          <FormItem label="版本">
            <Input value={form.packageVersion} onChange={event => patchForm({ packageVersion: event.target.value })} placeholder="例如 1.0.0" />
          </FormItem>
          <FormItem label="复用范围">
            <Select value={form.reuseScope} onChange={event => patchForm({ reuseScope: normalizeDesignerPackageReuseScope(event.target.value) })} options={packageReuseScopeOptions} />
          </FormItem>
        </div>
        <FormItem label="依赖包 ID">
          <Textarea value={form.dependenciesText} onChange={event => patchForm({ dependenciesText: event.target.value })} rows={3} placeholder="每行一个依赖包 ID；运行时仍限制当前工作流引用" />
        </FormItem>
        <FormItem label="备注">
          <Textarea value={form.description} onChange={event => patchForm({ description: event.target.value })} rows={3} placeholder="记录包的业务用途或复用范围" />
        </FormItem>
      </form>
    </Modal>
  )
}

function createDesignerPackageForm(packageId: string, definitionJson: string): DesignerPackageForm {
  const packageMeta = designerPackageMetaFromDefinition(definitionJson)
  return {
    packageId,
    name: '',
    description: '',
    packageType: 'workflow-fragment',
    packageVersion: packageMeta.version,
    dependenciesText: packageMeta.dependencies.join('\n'),
    reuseScope: packageMeta.reuseScope,
    definitionJson,
  }
}

function upsertDesignerPackage(packages: ProtoRpaDesignerPackage[], next: ProtoRpaDesignerPackage): ProtoRpaDesignerPackage[] {
  const merged = [next, ...packages.filter(item => item.packageId !== next.packageId)]
  return merged.sort((left, right) => new Date(right.updatedAt || right.createdAt).getTime() - new Date(left.updatedAt || left.createdAt).getTime())
}

function normalizeDesignerPackageType(value: string): DesignerPackageType {
  return designerPackageTypeOptions.some(option => option.value === value) ? value as DesignerPackageType : 'workflow-fragment'
}

function normalizeDesignerPackageReuseScope(value: string): DesignerPackageReuseScope {
  return packageReuseScopeOptions.some(option => option.value === value) ? value as DesignerPackageReuseScope : 'current-workflow'
}

function designerPackageReuseScopeText(value: string): string {
  if (value === 'export-import') return '导入导出复用'
  return '当前工作流'
}

function packageMetaFromForm(form: DesignerPackageForm): DesignerPackageMeta {
  return {
    version: stringFromUnknown(form.packageVersion) || '1.0.0',
    dependencies: form.dependenciesText
      .split(/\r?\n|,/)
      .map(item => item.trim())
      .filter(Boolean),
    reuseScope: normalizeDesignerPackageReuseScope(form.reuseScope),
  }
}

function designerPackageMetaFromDefinition(definitionJson: string): DesignerPackageMeta {
  try {
    const parsed = recordFromUnknown(JSON.parse(definitionJson || '{}'))
    return normalizeDesignerPackageMeta(parsed.packageMeta)
  } catch {
    return normalizeDesignerPackageMeta(undefined)
  }
}

function normalizeDesignerPackageMeta(value: unknown): DesignerPackageMeta {
  const record = recordFromUnknown(value)
  const dependencies = arrayFromUnknown(record.dependencies)
    .map(item => stringFromUnknown(item))
    .filter(Boolean)
  return {
    version: stringFromUnknown(record.version) || '1.0.0',
    dependencies,
    reuseScope: normalizeDesignerPackageReuseScope(stringFromUnknown(record.reuseScope)),
  }
}

function definitionJsonWithDesignerPackageMeta(definitionJson: string, meta: DesignerPackageMeta & { updatedAt?: string }): string {
  let parsed: Record<string, unknown>
  try {
    parsed = recordFromUnknown(JSON.parse(definitionJson || '{}'))
  } catch {
    parsed = recordFromUnknown(parseWorkflowDefinition(definitionJson))
  }
  return JSON.stringify({
    ...parsed,
    packageMeta: {
      version: stringFromUnknown(meta.version) || '1.0.0',
      dependencies: Array.isArray(meta.dependencies) ? meta.dependencies.map(item => stringFromUnknown(item)).filter(Boolean) : [],
      reuseScope: normalizeDesignerPackageReuseScope(meta.reuseScope),
      updatedAt: meta.updatedAt || new Date().toISOString(),
    },
  })
}

function designerPackageExportPayload(workflowId: string, packages: ProtoRpaDesignerPackage[], kind: 'trace-rpa-designer-package' | 'trace-rpa-designer-packages') {
  const items = packages.map(item => ({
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
  }))
  const base = {
    schemaVersion: 1,
    kind,
    workflowId,
    exportedAt: new Date().toISOString(),
  }
  return kind === 'trace-rpa-designer-package'
    ? { ...base, package: items[0] || null }
    : { ...base, packages: items }
}

function designerPackagesFromImportFile(value: unknown): DesignerPackageImportItem[] {
  if (Array.isArray(value)) return value.map(normalizeDesignerPackageImportItem)
  const root = recordFromUnknown(value)
  if (Object.keys(root).length === 0) throw new Error('导入文件必须是 JSON 对象或包数组')
  if (Array.isArray(root.packages)) return root.packages.map(normalizeDesignerPackageImportItem)
  const packageRecord = root.package && typeof root.package === 'object' && !Array.isArray(root.package)
    ? root.package
    : root
  return [normalizeDesignerPackageImportItem(packageRecord)]
}

function normalizeDesignerPackageImportItem(value: unknown): DesignerPackageImportItem {
  const record = recordFromUnknown(value)
  const name = stringFromUnknown(record.name) || '导入包'
  const definitionJson = definitionJsonFromPackageImport(record)
  const packageMeta = record.packageMeta || record.meta
    ? normalizeDesignerPackageMeta(record.packageMeta || record.meta)
    : designerPackageMetaFromDefinition(definitionJson)
  return {
    sourcePackageId: stringFromUnknown(record.packageId),
    name,
    description: stringFromUnknown(record.description),
    packageType: normalizeDesignerPackageType(stringFromUnknown(record.packageType)),
    packageMeta,
    definitionJson,
  }
}

function definitionJsonFromPackageImport(record: Record<string, unknown>): string {
  const definitionJson = typeof record.definitionJson === 'string' ? record.definitionJson.trim() : ''
  if (definitionJson) {
    validateDesignerPackageDefinition(definitionJson)
    return definitionJson
  }
  const definition = record.definition || record.workflowDefinition
  if (definition && typeof definition === 'object' && !Array.isArray(definition)) {
    const text = JSON.stringify(definition)
    validateDesignerPackageDefinition(text)
    return text
  }
  throw new Error('导入包缺少 definitionJson 或 definition')
}

function validateDesignerPackageDefinition(definitionJson: string) {
  let parsed: unknown
  try {
    parsed = JSON.parse(definitionJson)
  } catch {
    throw new Error('导入包的 definitionJson 不是合法 JSON')
  }
  if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
    throw new Error('导入包的 definitionJson 必须是对象 JSON')
  }
}

function uniqueDesignerPackageName(baseName: string, usedNames: Set<string>): string {
  const base = baseName.trim() || '导入包'
  if (!usedNames.has(base)) return base
  const imported = `${base} 导入`
  if (!usedNames.has(imported)) return imported
  for (let index = 2; index < 1000; index += 1) {
    const candidate = `${imported} ${index}`
    if (!usedNames.has(candidate)) return candidate
  }
  return `${imported} ${Date.now()}`
}

function normalizeDesignerPlanImportItem(value: unknown): DesignerPlanImportItem {
  const record = recordFromUnknown(value)
  const trigger = record.trigger && typeof record.trigger === 'object' && !Array.isArray(record.trigger)
    ? recordFromUnknown(record.trigger)
    : triggerFromPlanImportJson(record.triggerJson)
  return {
    sourcePlanId: stringFromUnknown(record.planId),
    name: stringFromUnknown(record.name) || '导入计划',
    description: stringFromUnknown(record.description),
    planStatus: normalizeDesignerPlanStatus(stringFromUnknown(record.planStatus)),
    triggerType: normalizeDesignerPlanTriggerType(stringFromUnknown(record.triggerType)),
    trigger,
  }
}

function triggerFromPlanImportJson(value: unknown): Record<string, unknown> {
  if (typeof value !== 'string' || !value.trim()) return {}
  try {
    return recordFromUnknown(JSON.parse(value))
  } catch {
    throw new Error('导入计划的 triggerJson 不是合法 JSON')
  }
}

function designerPackageTypeText(value: string): string {
  return designerPackageTypeOptions.find(option => option.value === value)?.label || '工作流片段'
}

function designerPackageBadgeVariant(value: string): 'default' | 'success' | 'error' | 'warning' | 'info' {
  if (value === 'blocks-group') return 'info'
  if (value === 'block-package') return 'warning'
  return 'default'
}

function PlansPanel({
  workflowId,
  definition,
  onDefinitionChange,
  onSaveDefinition,
}: {
  workflowId: string
  definition: WorkflowDefinition
  onDefinitionChange: DefinitionChangeHandler
  onSaveDefinition: SaveWorkflowDefinitionHandler
}) {
  const [plans, setPlans] = useState<ProtoRpaDesignerPlan[]>([])
  const [schedulerStates, setSchedulerStates] = useState<Record<string, ProtoRpaSchedulerTargetState>>({})
  const [loading, setLoading] = useState(false)
  const [busy, setBusy] = useState('')
  const [modalOpen, setModalOpen] = useState(false)
  const [form, setForm] = useState<DesignerPlanForm>(() => createDesignerPlanForm())
  const [deleteTarget, setDeleteTarget] = useState<ProtoRpaDesignerPlan | null>(null)
  const [selectedPlanId, setSelectedPlanId] = useState('')
  const triggerNode = useMemo(() => definition.nodes.find(node => node.type === 'trigger') || null, [definition.nodes])
  const workflowTriggers = useMemo(() => configArray<WorkflowTriggerItem>(triggerNode?.config.triggers).map(normalizeWorkflowTrigger), [triggerNode])
  const compatibleWorkflowTriggerCount = workflowTriggers.filter(trigger => isDesignerPlanTriggerType(trigger.type)).length
  const syncedPlanIds = useMemo(() => new Set(workflowTriggers.map(trigger => configToText(trigger.data?.designerPlanId)).filter(Boolean)), [workflowTriggers])
  const readyCount = plans.filter(plan => plan.planStatus === 'ready').length
  const disabledCount = plans.filter(plan => plan.planStatus === 'disabled').length
  const intervalCount = plans.filter(plan => plan.triggerType === 'interval').length
  const runningCount = plans.filter(plan => schedulerStates[plan.planId]?.running).length
  const errorCount = plans.filter(plan => schedulerStates[plan.planId]?.lastError).length
  const selectedPlan = useMemo(() => plans.find(plan => plan.planId === selectedPlanId) || plans[0] || null, [plans, selectedPlanId])
  const selectedPlanSchedulerState = selectedPlan ? schedulerStates[selectedPlan.planId] : undefined
  useEffect(() => {
    if (!workflowId) {
      setPlans([])
      setSelectedPlanId('')
      setLoading(false)
      return
    }
    let cancelled = false
    async function loadPlans() {
      setLoading(true)
      try {
        const [next, scheduler] = await Promise.all([
          listRpaDesignerPlans(workflowId),
          getRpaSchedulerSnapshot(),
        ])
        if (!cancelled) {
          setPlans(next)
          setSchedulerStates(schedulerStatesForDesignerPlans(scheduler.states))
          setSelectedPlanId(current => next.some(plan => plan.planId === current) ? current : next[0]?.planId || '')
        }
      } catch (error) {
        if (!cancelled) toast.error(errorToMessage(error, '加载 Designer 计划失败'))
      } finally {
        if (!cancelled) setLoading(false)
      }
    }
    void loadPlans()
    return () => {
      cancelled = true
    }
  }, [workflowId])

  useEffect(() => {
    if (plans.length === 0) {
      if (selectedPlanId) setSelectedPlanId('')
      return
    }
    if (!selectedPlanId || !plans.some(plan => plan.planId === selectedPlanId)) {
      setSelectedPlanId(plans[0].planId)
    }
  }, [plans, selectedPlanId])

  async function refreshPlans(showToast = false) {
    if (!workflowId) {
      setPlans([])
      return
    }
    setLoading(true)
    try {
      const [next, scheduler] = await Promise.all([
        listRpaDesignerPlans(workflowId),
        getRpaSchedulerSnapshot(),
      ])
      setPlans(next)
      setSchedulerStates(schedulerStatesForDesignerPlans(scheduler.states))
      setSelectedPlanId(current => next.some(plan => plan.planId === current) ? current : next[0]?.planId || '')
      if (showToast) toast.success('计划列表已刷新')
    } catch (error) {
      toast.error(errorToMessage(error, '刷新 Designer 计划失败'))
    } finally {
      setLoading(false)
    }
  }

  function openCreateModal() {
    if (!workflowId) {
      toast.warning('请先打开一个工作流')
      return
    }
    setForm(createDesignerPlanForm())
    setModalOpen(true)
  }

  function openEditModal(plan: ProtoRpaDesignerPlan) {
    setForm(designerPlanFormFromRecord(plan))
    setModalOpen(true)
  }

  async function savePlan(nextForm: DesignerPlanForm) {
    if (!workflowId) {
      toast.warning('请先打开一个工作流')
      return
    }
    const name = nextForm.name.trim()
    if (!name) {
      toast.warning('请填写计划名称')
      return
    }
    setBusy('save')
    try {
      const saved = await saveRpaDesignerPlan({
        planId: nextForm.planId || undefined,
        workflowId,
        name,
        description: nextForm.description.trim(),
        planStatus: nextForm.planStatus,
        triggerType: nextForm.triggerType,
        trigger: designerPlanTriggerFromForm(nextForm),
      })
      setPlans(current => upsertDesignerPlan(current, saved))
      setSelectedPlanId(saved.planId)
      setModalOpen(false)
      toast.success(nextForm.planId ? '计划已保存' : '计划草稿已创建')
    } catch (error) {
      toast.error(errorToMessage(error, '保存 Designer 计划失败'))
    } finally {
      setBusy('')
    }
  }

  async function copyPlan(plan: ProtoRpaDesignerPlan) {
    setBusy(`copy:${plan.planId}`)
    try {
      const copied = await copyRpaDesignerPlan(plan.planId)
      setPlans(current => upsertDesignerPlan(current, copied))
      setSelectedPlanId(copied.planId)
      toast.success('计划已复制')
    } catch (error) {
      toast.error(errorToMessage(error, '复制 Designer 计划失败'))
    } finally {
      setBusy('')
    }
  }

  async function runPlanNow(plan: ProtoRpaDesignerPlan) {
    if (plan.planStatus === 'disabled') {
      toast.warning('已禁用计划不能触发')
      return
    }
    setBusy(`run:${plan.planId}`)
    try {
      const result = await runRpaDesignerPlanNow(plan.planId)
      if (result.plan?.planId) {
        setPlans(current => upsertDesignerPlan(current, result.plan))
      }
      if (result.state?.targetId) {
        setSchedulerStates(current => ({ ...current, [result.state.targetId]: result.state }))
      }
      toast.success('Designer 计划已手动触发')
    } catch (error) {
      toast.error(errorToMessage(error, '手动触发 Designer 计划失败'))
    } finally {
      setBusy('')
    }
  }

  async function deletePlan() {
    if (!deleteTarget) return
    setBusy(`delete:${deleteTarget.planId}`)
    try {
      await deleteRpaDesignerPlan(deleteTarget.planId)
      setPlans(current => current.filter(item => item.planId !== deleteTarget.planId))
      if (selectedPlanId === deleteTarget.planId) setSelectedPlanId('')
      setDeleteTarget(null)
      toast.success('计划已删除')
    } catch (error) {
      toast.error(errorToMessage(error, '删除 Designer 计划失败'))
    } finally {
      setBusy('')
    }
  }

  async function syncPlanToTriggerNode(plan: ProtoRpaDesignerPlan) {
    if (!workflowId) {
      toast.warning('请先打开一个工作流')
      return
    }
    if (plan.planStatus === 'disabled') {
      toast.warning('已禁用计划不会写入触发器节点')
      return
    }
    setBusy(`sync:${plan.planId}`)
    try {
      const nextDefinition = upsertDesignerPlanTriggerIntoDefinition(definition, plan)
      onDefinitionChange(() => nextDefinition)
      await onSaveDefinition(nextDefinition, `计划「${plan.name}」已同步到触发器节点`)
    } catch (error) {
      toast.error(errorToMessage(error, '同步计划到触发器节点失败'))
    } finally {
      setBusy('')
    }
  }

  async function syncAllPlansToTriggerNode() {
    if (!workflowId) {
      toast.warning('请先打开一个工作流')
      return
    }
    const activePlans = plans.filter(plan => plan.planStatus !== 'disabled')
    if (activePlans.length === 0) {
      toast.warning('没有可同步的未禁用计划')
      return
    }
    setBusy('sync-all')
    try {
      const nextDefinition = syncDesignerPlansToTriggerDefinition(definition, activePlans)
      onDefinitionChange(() => nextDefinition)
      await onSaveDefinition(nextDefinition, `已同步 ${activePlans.length} 个计划到触发器节点`)
    } catch (error) {
      toast.error(errorToMessage(error, '同步全部计划到触发器节点失败'))
    } finally {
      setBusy('')
    }
  }

  async function importPlansFromTriggerNode() {
    if (!workflowId) {
      toast.warning('请先打开一个工作流')
      return
    }
    const importableTriggers = workflowTriggers.filter(trigger => isDesignerPlanTriggerType(trigger.type))
    if (importableTriggers.length === 0) {
      toast.warning('触发器节点中没有可导入的计划触发器')
      return
    }
    setBusy('import-triggers')
    try {
      const savedPlans: ProtoRpaDesignerPlan[] = []
      for (let index = 0; index < importableTriggers.length; index += 1) {
        const input = designerPlanInputFromWorkflowTrigger(workflowId, importableTriggers[index], index, plans)
        if (!input) continue
        const saved = await saveRpaDesignerPlan(input)
        savedPlans.push(saved)
      }
      setPlans(current => savedPlans.reduce((next, plan) => upsertDesignerPlan(next, plan), current))
      toast.success(savedPlans.length > 0 ? `已从触发器节点导入 ${savedPlans.length} 个计划` : '没有可导入的计划触发器')
    } catch (error) {
      toast.error(errorToMessage(error, '从触发器节点导入计划失败'))
    } finally {
      setBusy('')
    }
  }

  if (!workflowId) {
    return <EmptyDashboardState icon={<Clock className="h-5 w-5" />} title="请选择工作流" description="打开一个工作流后，可维护该流程的 Designer 内部计划草稿。" />
  }

  if (loading && plans.length === 0) {
    return <EmptyDashboardState icon={<RefreshCw className="h-5 w-5 animate-spin" />} title="正在加载计划" description="正在读取当前工作流的 Designer 计划草稿。" />
  }

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <div className="text-sm font-semibold text-[var(--color-text-primary)]">Designer 计划</div>
          <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">
            已准备计划会进入系统调度并按当前工作流设置执行；草稿仅保存预览，禁用计划不会触发。
          </div>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Button size="sm" variant="secondary" onClick={() => void refreshPlans(true)} loading={loading}>
            {!loading ? <RefreshCw className="h-3.5 w-3.5" /> : null}
            刷新
          </Button>
          <Button size="sm" variant="secondary" onClick={() => void importPlansFromTriggerNode()} loading={busy === 'import-triggers'} disabled={compatibleWorkflowTriggerCount === 0}>
            {busy !== 'import-triggers' ? <Download className="h-3.5 w-3.5" /> : null}
            从触发器导入
          </Button>
          <Button size="sm" variant="secondary" onClick={() => void syncAllPlansToTriggerNode()} loading={busy === 'sync-all'} disabled={plans.filter(plan => plan.planStatus !== 'disabled').length === 0}>
            {busy !== 'sync-all' ? <UploadCloud className="h-3.5 w-3.5" /> : null}
            同步到触发器
          </Button>
          <Button size="sm" onClick={openCreateModal} disabled={!workflowId}>
            <Plus className="h-3.5 w-3.5" />
            新建计划
          </Button>
        </div>
      </div>

      <div className="grid gap-3 md:grid-cols-6">
        <MetricPanel label="计划数量" value={String(plans.length)} hint="当前工作流草稿" icon={<Clock className="h-4 w-4" />} />
        <MetricPanel label="已准备" value={String(readyCount)} hint="进入系统调度" icon={<CheckCircle2 className="h-4 w-4" />} />
        <MetricPanel label="间隔计划" value={String(intervalCount)} hint={`${disabledCount} 个已禁用`} icon={<Repeat2 className="h-4 w-4" />} />
        <MetricPanel label="运行中" value={String(runningCount)} hint="系统调度状态" icon={<Play className="h-4 w-4" />} />
        <MetricPanel label="调度错误" value={String(errorCount)} hint="最近错误" icon={<AlertTriangle className="h-4 w-4" />} />
        <MetricPanel label="触发器同步" value={String(compatibleWorkflowTriggerCount)} hint={triggerNode ? `${syncedPlanIds.size} 个来自计划` : '未找到触发器节点'} icon={<GitBranch className="h-4 w-4" />} />
      </div>

      {selectedPlan ? (
        <DesignerPlanDetailPanel plan={selectedPlan} schedulerState={selectedPlanSchedulerState} />
      ) : null}

      <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-primary)]">
        <div className="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--color-border-muted)] px-4 py-3">
          <div>
            <div className="text-sm font-semibold text-[var(--color-text-primary)]">计划列表</div>
            <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">{plans.length} 条记录</div>
          </div>
        </div>
        {plans.length === 0 ? (
          <div className="px-4 py-6">
            <EmptyDashboardState icon={<Clock className="h-5 w-5" />} title="暂无计划" description="点击上方按钮创建 Designer 计划；设为已准备后会进入系统调度。" />
          </div>
        ) : (
          <div className="divide-y divide-[var(--color-border-muted)]">
            {plans.map(plan => {
              const schedulerState = schedulerStates[plan.planId]
              const selected = plan.planId === selectedPlan?.planId
              return (
              <div
                key={plan.planId}
                role="button"
                tabIndex={0}
                className={['grid cursor-pointer gap-3 px-4 py-3 transition-colors hover:bg-[var(--color-bg-muted)] xl:grid-cols-[minmax(220px,1fr)_minmax(240px,0.8fr)_minmax(180px,0.5fr)_auto]', selected ? 'bg-[var(--color-accent)]/5' : ''].join(' ')}
                onClick={() => setSelectedPlanId(plan.planId)}
                onKeyDown={event => {
                  if (event.key !== 'Enter' && event.key !== ' ') return
                  event.preventDefault()
                  setSelectedPlanId(plan.planId)
                }}
              >
                <div className="min-w-0">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="truncate text-sm font-medium text-[var(--color-text-primary)]" title={plan.name}>{plan.name}</span>
                    <Badge variant={designerPlanStatusBadgeVariant(plan.planStatus)}>{designerPlanStatusText(plan.planStatus)}</Badge>
                    <Badge variant={designerPlanTriggerBadgeVariant(plan.triggerType)}>{designerPlanTriggerText(plan.triggerType)}</Badge>
                    {schedulerState?.running ? <Badge variant="info" dot>运行中</Badge> : null}
                  </div>
                  <div className="mt-1 truncate font-mono text-[11px] text-[var(--color-text-muted)]">{plan.planId}</div>
                  {plan.description ? <div className="mt-1 line-clamp-2 text-xs text-[var(--color-text-secondary)]">{plan.description}</div> : null}
                </div>
                <div className="min-w-0">
                  <div className="text-xs font-medium text-[var(--color-text-primary)]">触发器预览</div>
                  <div className="mt-1 line-clamp-2 text-xs text-[var(--color-text-secondary)]">{plan.previewText || designerPlanPreviewText(plan.triggerType, plan.trigger)}</div>
                  <div className="mt-2 text-xs font-medium text-[var(--color-text-primary)]">下一次运行</div>
                  <div className="mt-1 line-clamp-2 text-xs text-[var(--color-text-secondary)]">
                    {schedulerState?.nextRunAt ? formatDesignerDateTime(schedulerState.nextRunAt) : designerPlanNextRunText(plan.triggerType, plan.trigger, plan.planStatus)}
                  </div>
                  {schedulerState?.lastError ? (
                    <div className="mt-2 flex min-w-0 items-center gap-1 text-xs text-[var(--color-warning)]" title={schedulerState.lastError}>
                      <AlertTriangle className="h-3 w-3 shrink-0" />
                      <span className="truncate">{schedulerState.lastError}</span>
                    </div>
                  ) : null}
                </div>
                <div className="text-xs text-[var(--color-text-muted)]">
                  <div>更新：{formatDesignerDateTime(plan.updatedAt)}</div>
                  <div className="mt-1">创建：{formatDesignerDateTime(plan.createdAt)}</div>
                  <div className="mt-1">最近完成：{formatDesignerDateTime(schedulerState?.lastFinishedAt || '')}</div>
                  {schedulerState?.retryCount ? <div className="mt-1 text-[var(--color-warning)]">重试中：{schedulerState.retryCount}</div> : null}
                </div>
                <div className="flex flex-wrap items-center justify-end gap-2">
                  <Button size="sm" variant="ghost" onClick={() => void runPlanNow(plan)} loading={busy === `run:${plan.planId}`} disabled={plan.planStatus === 'disabled' || schedulerState?.running}>
                    {busy !== `run:${plan.planId}` ? <Play className="h-3.5 w-3.5" /> : null}
                    触发
                  </Button>
                  <Button size="sm" variant="ghost" onClick={() => openEditModal(plan)}>
                    <Pencil className="h-3.5 w-3.5" />
                    编辑
                  </Button>
                  <Button size="sm" variant="ghost" onClick={() => void copyPlan(plan)} loading={busy === `copy:${plan.planId}`}>
                    {busy !== `copy:${plan.planId}` ? <Copy className="h-3.5 w-3.5" /> : null}
                    复制
                  </Button>
                  <Button size="sm" variant="ghost" onClick={() => void syncPlanToTriggerNode(plan)} loading={busy === `sync:${plan.planId}`} disabled={plan.planStatus === 'disabled'}>
                    {busy !== `sync:${plan.planId}` ? <UploadCloud className="h-3.5 w-3.5" /> : null}
                    写入触发器
                  </Button>
                  <Button size="sm" variant="ghost" className="text-red-500 hover:text-red-600" onClick={() => setDeleteTarget(plan)} disabled={busy === `delete:${plan.planId}`}>
                    <Trash2 className="h-3.5 w-3.5" />
                    删除
                  </Button>
                </div>
              </div>
              )
            })}
          </div>
        )}
      </div>

      <PlanSaveModal
        open={modalOpen}
        form={form}
        saving={busy === 'save'}
        onClose={() => setModalOpen(false)}
        onChange={setForm}
        onSubmit={savePlan}
      />

      <ConfirmModal
        open={Boolean(deleteTarget)}
        onClose={() => setDeleteTarget(null)}
        onConfirm={() => void deletePlan()}
        title="删除计划"
        content={deleteTarget ? `确定删除「${deleteTarget.name}」吗？` : ''}
        confirmText="删除"
        danger
      />
    </div>
  )
}

function DesignerPlanDetailPanel({ plan, schedulerState }: { plan: ProtoRpaDesignerPlan; schedulerState?: ProtoRpaSchedulerTargetState }) {
  const detailPayload = {
    plan: {
      planId: plan.planId,
      workflowId: plan.workflowId,
      name: plan.name,
      description: plan.description,
      status: plan.planStatus,
      triggerType: plan.triggerType,
      preview: plan.previewText || designerPlanPreviewText(plan.triggerType, plan.trigger),
      nextRun: schedulerState?.nextRunAt || designerPlanNextRunText(plan.triggerType, plan.trigger, plan.planStatus),
      createdAt: plan.createdAt,
      updatedAt: plan.updatedAt,
    },
    trigger: plan.trigger,
    scheduler: schedulerState || {},
  }

  return (
    <div className="grid gap-3 xl:grid-cols-[minmax(0,0.9fr)_minmax(0,1.1fr)]">
      <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-primary)] px-4 py-3">
        <div className="flex flex-wrap items-center gap-2">
          <span className="text-sm font-semibold text-[var(--color-text-primary)]">{plan.name}</span>
          <Badge variant={designerPlanStatusBadgeVariant(plan.planStatus)}>{designerPlanStatusText(plan.planStatus)}</Badge>
          <Badge variant={designerPlanTriggerBadgeVariant(plan.triggerType)}>{designerPlanTriggerText(plan.triggerType)}</Badge>
          {schedulerState?.running ? <Badge variant="info" dot>运行中</Badge> : null}
        </div>
        <div className="mt-2 grid gap-2 text-xs text-[var(--color-text-secondary)] md:grid-cols-2">
          <FlowLine label="计划 ID" value={plan.planId} />
          <FlowLine label="下一次运行" value={schedulerState?.nextRunAt ? formatDesignerDateTime(schedulerState.nextRunAt) : designerPlanNextRunText(plan.triggerType, plan.trigger, plan.planStatus)} />
          <FlowLine label="最近开始" value={formatDesignerDateTime(schedulerState?.lastStartedAt || '')} />
          <FlowLine label="最近完成" value={formatDesignerDateTime(schedulerState?.lastFinishedAt || '')} />
          <FlowLine label="重试次数" value={String(schedulerState?.retryCount || 0)} />
          <FlowLine label="运行状态" value={schedulerState?.running ? '运行中' : '空闲'} />
        </div>
        {plan.description ? <div className="mt-3 rounded-md bg-[var(--color-bg-secondary)] px-3 py-2 text-xs text-[var(--color-text-secondary)]">{plan.description}</div> : null}
        {schedulerState?.lastError ? (
          <div className="mt-3 rounded-md border border-[var(--color-warning)]/30 bg-[var(--color-warning)]/10 px-3 py-2 text-xs text-[var(--color-warning)]">
            {schedulerState.lastError}
          </div>
        ) : null}
      </div>
      <StorageJsonPanel title="计划详情" description="当前选中计划的 trigger、scheduler 和原始字段" value={detailPayload} />
    </div>
  )
}

function PlanSaveModal({
  open,
  form,
  saving,
  onClose,
  onChange,
  onSubmit,
}: {
  open: boolean
  form: DesignerPlanForm
  saving: boolean
  onClose: () => void
  onChange: (form: DesignerPlanForm) => void
  onSubmit: (form: DesignerPlanForm) => Promise<void>
}) {
  const [error, setError] = useState('')

  useEffect(() => {
    if (open) setError('')
  }, [open, form.planId])

  function patchForm(patch: Partial<DesignerPlanForm>) {
    onChange({ ...form, ...patch })
    setError('')
  }

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!form.name.trim()) {
      setError('请填写计划名称')
      return
    }
    if (form.triggerType === 'cron-job' && !form.expression.trim()) {
      setError('请填写 Cron 表达式')
      return
    }
    if (form.triggerType === 'date' && !form.date.trim()) {
      setError('请选择执行日期')
      return
    }
    if (form.triggerType === 'specific-day' && form.days.length === 0) {
      setError('请至少选择一个星期')
      return
    }
    await onSubmit(form)
  }

  return (
    <Modal
      open={open}
      onClose={onClose}
      title={form.planId ? '编辑计划' : '新建计划'}
      width="620px"
      footer={
        <>
          <Button type="button" variant="secondary" onClick={onClose} disabled={saving}>取消</Button>
          <Button type="submit" form="rpa-designer-plan-form" loading={saving}>保存</Button>
        </>
      }
    >
      <form id="rpa-designer-plan-form" className="space-y-4" onSubmit={handleSubmit}>
        {error ? (
          <div className="rounded-lg border border-[var(--color-error)]/30 bg-[var(--color-error)]/10 px-3 py-2 text-sm text-[var(--color-error)]">
            {error}
          </div>
        ) : null}
        <div className="grid gap-3 md:grid-cols-2">
          <FormItem label="计划名称" required>
            <Input value={form.name} onChange={event => patchForm({ name: event.target.value })} placeholder="例如：工作日上午巡检" />
          </FormItem>
          <FormItem label="草稿状态">
            <Select value={form.planStatus} onChange={event => patchForm({ planStatus: normalizeDesignerPlanStatus(event.target.value) })} options={designerPlanStatusOptions} />
          </FormItem>
          <FormItem label="触发类型">
            <Select value={form.triggerType} onChange={event => patchForm({ ...createDesignerPlanTriggerDefaults(normalizeDesignerPlanTriggerType(event.target.value)), triggerType: normalizeDesignerPlanTriggerType(event.target.value) })} options={designerPlanTriggerOptions} />
          </FormItem>
          {form.triggerType === 'interval' ? (
            <FormItem label="固定延迟">
              <Select value={form.fixedDelay ? 'true' : 'false'} onChange={event => patchForm({ fixedDelay: event.target.value === 'true' })} options={booleanOptions} />
            </FormItem>
          ) : null}
        </div>

        {form.triggerType === 'interval' ? (
          <div className="grid gap-3 md:grid-cols-2">
            <FormItem label="间隔秒数">
              <Input type="number" min={1} step={1} value={String(form.interval)} onChange={event => patchForm({ interval: numberInputValue(event.target.value, 60) })} />
            </FormItem>
            <FormItem label="首次延迟秒数">
              <Input type="number" min={0} step={1} value={String(form.delay)} onChange={event => patchForm({ delay: numberInputValue(event.target.value, 0) })} />
            </FormItem>
          </div>
        ) : null}

        {form.triggerType === 'cron-job' ? (
          <FormItem label="Cron 表达式" required>
            <Input value={form.expression} onChange={event => patchForm({ expression: event.target.value })} placeholder="例如：0 9 * * 1-5" />
          </FormItem>
        ) : null}

        {form.triggerType === 'date' ? (
          <div className="grid gap-3 md:grid-cols-2">
            <FormItem label="执行日期" required>
              <Input type="date" value={form.date} onChange={event => patchForm({ date: event.target.value })} />
            </FormItem>
            <FormItem label="执行时间">
              <Input type="time" value={form.time} onChange={event => patchForm({ time: event.target.value })} />
            </FormItem>
          </div>
        ) : null}

        {form.triggerType === 'specific-day' ? (
          <div className="space-y-3">
            <FormItem label="执行星期" required>
              <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
                {weekDays.map(day => {
                  const active = form.days.includes(day.value)
                  return (
                    <button
                      key={day.value}
                      type="button"
                      className={[
                        'rounded-md border px-3 py-2 text-sm transition-colors',
                        active ? 'border-[var(--color-accent)] bg-[var(--color-accent-muted)] text-[var(--color-accent)]' : 'border-[var(--color-border-muted)] text-[var(--color-text-secondary)] hover:bg-[var(--color-bg-muted)]',
                      ].join(' ')}
                      onClick={() => patchForm({ days: toggleDesignerPlanDay(form.days, day.value) })}
                    >
                      {day.label}
                    </button>
                  )
                })}
              </div>
            </FormItem>
            <FormItem label="执行时间">
              <Input type="time" value={form.time} onChange={event => patchForm({ time: event.target.value })} />
            </FormItem>
          </div>
        ) : null}

        <FormItem label="触发器预览">
          <div className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] px-3 py-2 text-sm text-[var(--color-text-secondary)]">
            {designerPlanPreviewFromForm(form)}
          </div>
        </FormItem>

        <FormItem label="下一次运行预览">
          <div className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] px-3 py-2 text-sm text-[var(--color-text-secondary)]">
            {designerPlanNextRunText(form.triggerType, designerPlanTriggerFromForm(form), form.planStatus)}
          </div>
        </FormItem>

        <FormItem label="备注">
          <Textarea value={form.description} onChange={event => patchForm({ description: event.target.value })} rows={3} placeholder="记录计划用途、业务窗口或后续调度注意事项" />
        </FormItem>
      </form>
    </Modal>
  )
}

function createDesignerPlanForm(): DesignerPlanForm {
  return {
    planId: '',
    name: '',
    description: '',
    planStatus: 'draft',
    triggerType: 'interval',
    interval: 60,
    delay: 0,
    fixedDelay: false,
    expression: '',
    date: '',
    time: '09:00',
    days: [1, 2, 3, 4, 5],
  }
}

function createDesignerPlanTriggerDefaults(triggerType: DesignerPlanTriggerType): Partial<DesignerPlanForm> {
  if (triggerType === 'cron-job') return { expression: '0 9 * * 1-5', date: '', time: '09:00', days: [1, 2, 3, 4, 5] }
  if (triggerType === 'date') return { date: '', time: '09:00', expression: '', days: [1, 2, 3, 4, 5] }
  if (triggerType === 'specific-day') return { days: [1, 2, 3, 4, 5], time: '09:00', expression: '', date: '' }
  return { interval: 60, delay: 0, fixedDelay: false, expression: '', date: '', time: '09:00', days: [1, 2, 3, 4, 5] }
}

function designerPlanFormFromRecord(plan: ProtoRpaDesignerPlan): DesignerPlanForm {
  const trigger = plan.trigger || {}
  const triggerType = normalizeDesignerPlanTriggerType(plan.triggerType)
  return {
    ...createDesignerPlanForm(),
    planId: plan.planId,
    name: plan.name,
    description: plan.description,
    planStatus: normalizeDesignerPlanStatus(plan.planStatus),
    triggerType,
    interval: numberFromUnknown(trigger.interval ?? trigger.intervalSeconds, 60),
    delay: numberFromUnknown(trigger.delay ?? trigger.delaySeconds, 0),
    fixedDelay: Boolean(trigger.fixedDelay),
    expression: configToText(trigger.expression),
    date: configToText(trigger.date),
    time: configToText(trigger.time || '09:00'),
    days: designerPlanDaysFromUnknown(trigger.days),
  }
}

function designerPlanTriggerFromForm(form: DesignerPlanForm): Record<string, unknown> {
  if (form.triggerType === 'cron-job') return { expression: form.expression.trim() }
  if (form.triggerType === 'date') return { date: form.date, time: form.time || '00:00' }
  if (form.triggerType === 'specific-day') return { days: [...form.days].sort((left, right) => left - right), time: form.time || '00:00' }
  return { interval: Math.max(1, form.interval), delay: Math.max(0, form.delay), fixedDelay: form.fixedDelay }
}

function isDesignerPlanTriggerType(value: unknown): value is DesignerPlanTriggerType {
  return typeof value === 'string' && designerPlanTriggerOptions.some(option => option.value === value)
}

function workflowTriggerFromDesignerPlan(plan: ProtoRpaDesignerPlan): WorkflowTriggerItem {
  const trigger = plan.trigger || {}
  return {
    id: designerPlanTriggerId(plan.planId),
    type: normalizeDesignerPlanTriggerType(plan.triggerType),
    data: {
      ...workflowTriggerDataFromDesignerPlan(plan.triggerType, trigger),
      designerPlanId: plan.planId,
      designerPlanName: plan.name,
      designerPlanStatus: plan.planStatus,
    },
  }
}

function workflowTriggerDataFromDesignerPlan(triggerType: string, trigger: Record<string, unknown>): WorkflowNodeConfig {
  if (triggerType === 'cron-job') return { expression: configToText(trigger.expression).trim() }
  if (triggerType === 'date') return { date: configToText(trigger.date), time: configToText(trigger.time || '00:00') }
  if (triggerType === 'specific-day') {
    const time = configToText(trigger.time || '00:00')
    return {
      time,
      days: designerPlanDaysFromUnknown(trigger.days).map(day => ({ id: day, times: [time] })),
    }
  }
  return {
    interval: Math.max(1, numberFromUnknown(trigger.interval ?? trigger.intervalSeconds, 60)),
    delay: Math.max(0, numberFromUnknown(trigger.delay ?? trigger.delaySeconds, 0)),
    fixedDelay: configToBool(trigger.fixedDelay),
  }
}

function designerPlanTriggerId(planId: string): string {
  return `designer-plan:${planId}`
}

function isDesignerPlanSyncedTrigger(trigger: WorkflowTriggerItem): boolean {
  return trigger.id.startsWith('designer-plan:') || Boolean(configToText(trigger.data?.designerPlanId))
}

function upsertDesignerPlanTriggerIntoDefinition(definition: WorkflowDefinition, plan: ProtoRpaDesignerPlan): WorkflowDefinition {
  const nextTrigger = workflowTriggerFromDesignerPlan(plan)
  return updateTriggerNodeTriggers(definition, currentTriggers => {
    const triggers = currentTriggers.filter(trigger => {
      const triggerPlanId = configToText(trigger.data?.designerPlanId)
      return trigger.id !== nextTrigger.id && triggerPlanId !== plan.planId
    })
    return [...triggers, nextTrigger]
  })
}

function syncDesignerPlansToTriggerDefinition(definition: WorkflowDefinition, plans: ProtoRpaDesignerPlan[]): WorkflowDefinition {
  const planTriggers = plans.map(workflowTriggerFromDesignerPlan)
  return updateTriggerNodeTriggers(definition, currentTriggers => [
    ...currentTriggers.filter(trigger => !isDesignerPlanSyncedTrigger(trigger)),
    ...planTriggers,
  ])
}

function updateTriggerNodeTriggers(definition: WorkflowDefinition, updater: (currentTriggers: WorkflowTriggerItem[]) => WorkflowTriggerItem[]): WorkflowDefinition {
  const triggerIndex = definition.nodes.findIndex(node => node.type === 'trigger')
  if (triggerIndex === -1) {
    const triggerNode: WorkflowNode = {
      id: makeNodeID('trigger'),
      type: 'trigger',
      label: '触发器',
      x: 120,
      y: 160,
      config: {
        ...cloneConfig(blockTemplateFor('trigger').defaultConfig),
        triggers: updater([]),
      },
    }
    return {
      ...definition,
      nodes: [triggerNode, ...definition.nodes],
    }
  }
  return {
    ...definition,
    nodes: definition.nodes.map((node, index) => {
      if (index !== triggerIndex) return node
      const currentTriggers = configArray<WorkflowTriggerItem>(node.config.triggers).map(normalizeWorkflowTrigger)
      return {
        ...node,
        config: {
          ...node.config,
          triggers: updater(currentTriggers),
        },
      }
    }),
  }
}

function designerPlanInputFromWorkflowTrigger(workflowId: string, trigger: WorkflowTriggerItem, index: number, currentPlans: ProtoRpaDesignerPlan[]): ProtoRpaDesignerPlanInput | null {
  if (!isDesignerPlanTriggerType(trigger.type)) return null
  const data = trigger.data || {}
  const triggerType = trigger.type
  const existingPlanId = configToText(data.designerPlanId).trim()
  const existingPlan = currentPlans.find(plan => plan.planId === existingPlanId) || null
  const fallbackName = `${designerPlanTriggerText(triggerType)} ${index + 1}`
  const name = configToText(data.designerPlanName).trim() || existingPlan?.name || fallbackName
  return {
    planId: existingPlanId || undefined,
    workflowId,
    name,
    description: existingPlan?.description || '从触发器节点导入的 Designer 计划。',
    planStatus: normalizeDesignerPlanStatus(configToText(data.designerPlanStatus) || existingPlan?.planStatus || 'ready'),
    triggerType,
    trigger: designerPlanTriggerFromWorkflowTrigger(triggerType, data),
  }
}

function designerPlanTriggerFromWorkflowTrigger(triggerType: DesignerPlanTriggerType, data: WorkflowNodeConfig): Record<string, unknown> {
  if (triggerType === 'cron-job') return { expression: configToText(data.expression).trim() }
  if (triggerType === 'date') return { date: configToText(data.date), time: configToText(data.time || '00:00') }
  if (triggerType === 'specific-day') {
    const time = designerPlanTimeFromSpecificDayData(data)
    return {
      days: designerPlanDaysFromUnknown(data.days),
      time,
    }
  }
  return {
    interval: Math.max(1, numberFromUnknown(data.interval ?? data.intervalSeconds, 60)),
    delay: Math.max(0, numberFromUnknown(data.delay ?? data.delaySeconds, 0)),
    fixedDelay: configToBool(data.fixedDelay),
  }
}

function designerPlanTimeFromSpecificDayData(data: WorkflowNodeConfig): string {
  const directTime = configToText(data.time).trim()
  if (directTime) return directTime
  const rawDays = Array.isArray(data.days) ? data.days : []
  for (const day of rawDays) {
    if (!isPlainObject(day)) continue
    const times = configArray<string>(day.times)
    if (times[0]) return times[0]
  }
  return '00:00'
}

function upsertDesignerPlan(plans: ProtoRpaDesignerPlan[], next: ProtoRpaDesignerPlan): ProtoRpaDesignerPlan[] {
  const merged = [next, ...plans.filter(item => item.planId !== next.planId)]
  return merged.sort((left, right) => new Date(right.updatedAt || right.createdAt).getTime() - new Date(left.updatedAt || left.createdAt).getTime())
}

function schedulerStatesForDesignerPlans(states: ProtoRpaSchedulerTargetState[]): Record<string, ProtoRpaSchedulerTargetState> {
  return Object.fromEntries(
    states
      .filter(state => state.targetType === 'designer-plan' && state.targetId)
      .map(state => [state.targetId, state]),
  )
}

function uniqueDesignerPlanName(baseName: string, usedNames: Set<string>): string {
  const base = baseName.trim() || '导入计划'
  if (!usedNames.has(base)) return base
  const imported = `${base} 导入`
  if (!usedNames.has(imported)) return imported
  for (let index = 2; index < 1000; index += 1) {
    const candidate = `${imported} ${index}`
    if (!usedNames.has(candidate)) return candidate
  }
  return `${imported} ${Date.now()}`
}

function normalizeDesignerPlanStatus(value: string): DesignerPlanStatus {
  return designerPlanStatusOptions.some(option => option.value === value) ? value as DesignerPlanStatus : 'draft'
}

function normalizeDesignerPlanTriggerType(value: string): DesignerPlanTriggerType {
  return designerPlanTriggerOptions.some(option => option.value === value) ? value as DesignerPlanTriggerType : 'interval'
}

function designerPlanStatusText(value: string): string {
  return designerPlanStatusOptions.find(option => option.value === value)?.label || '草稿'
}

function designerPlanTriggerText(value: string): string {
  return designerPlanTriggerOptions.find(option => option.value === value)?.label || '间隔计划'
}

function designerPlanStatusBadgeVariant(value: string): 'default' | 'success' | 'error' | 'warning' | 'info' {
  if (value === 'ready') return 'success'
  if (value === 'disabled') return 'warning'
  return 'default'
}

function designerPlanTriggerBadgeVariant(value: string): 'default' | 'success' | 'error' | 'warning' | 'info' {
  if (value === 'cron-job') return 'info'
  if (value === 'date') return 'warning'
  if (value === 'specific-day') return 'success'
  return 'default'
}

function designerPlanPreviewFromForm(form: DesignerPlanForm): string {
  return designerPlanPreviewText(form.triggerType, designerPlanTriggerFromForm(form))
}

function designerPlanPreviewText(triggerType: string, trigger: Record<string, unknown>): string {
  if (triggerType === 'cron-job') {
    const expression = configToText(trigger.expression).trim()
    return expression ? `Cron: ${expression}` : 'Cron 表达式未填写'
  }
  if (triggerType === 'date') {
    const date = configToText(trigger.date).trim()
    const time = configToText(trigger.time || '00:00')
    return date ? `${date} ${time} 执行一次` : '指定日期未填写'
  }
  if (triggerType === 'specific-day') {
    const days = designerPlanWeekdaysText(designerPlanDaysFromUnknown(trigger.days))
    const time = configToText(trigger.time || '00:00')
    return days ? `${days} ${time} 执行` : '未选择星期'
  }
  const interval = numberFromUnknown(trigger.interval ?? trigger.intervalSeconds, 60)
  const delay = numberFromUnknown(trigger.delay ?? trigger.delaySeconds, 0)
  return delay > 0 ? `延迟 ${delay} 秒后，每 ${interval} 秒触发一次` : `每 ${interval} 秒触发一次`
}

function designerPlanNextRunText(triggerType: string, trigger: Record<string, unknown>, status = 'ready'): string {
  if (status === 'disabled') return '已禁用，不会触发'
  const now = new Date()
  let nextRun: Date | null = null
  let fallback = '暂不能预估'

  if (triggerType === 'cron-job') {
    const expression = configToText(trigger.expression).trim()
    nextRun = expression ? nextRunFromCronExpression(expression, now) : null
    fallback = expression ? '复杂 Cron 暂不能预估，后续由 scheduler 解析' : 'Cron 表达式未填写'
  } else if (triggerType === 'date') {
    nextRun = dateFromDesignerPlanDateTime(configToText(trigger.date), configToText(trigger.time || '00:00'))
    fallback = nextRun ? '指定时间已过期' : '指定日期未填写'
    if (nextRun && nextRun.getTime() <= now.getTime()) nextRun = null
  } else if (triggerType === 'specific-day') {
    nextRun = nextRunFromDesignerWeekdays(designerPlanDaysFromUnknown(trigger.days), configToText(trigger.time || '00:00'), now)
    fallback = '未选择星期'
  } else {
    const delay = Math.max(0, numberFromUnknown(trigger.delay ?? trigger.delaySeconds, 0))
    const interval = Math.max(1, numberFromUnknown(trigger.interval ?? trigger.intervalSeconds, 60))
    nextRun = new Date(now.getTime() + (delay > 0 ? delay : interval) * 1000)
  }

  const text = nextRun ? formatDesignerDateTime(nextRun.toISOString()) : fallback
  return status === 'draft' ? `草稿预览：${text}` : text
}

function dateFromDesignerPlanDateTime(dateText: string, timeText: string): Date | null {
  const dateParts = dateText.trim().split('-').map(part => Number(part))
  if (dateParts.length !== 3 || dateParts.some(part => !Number.isFinite(part))) return null
  const [year, month, day] = dateParts
  const [hour, minute] = parseDesignerPlanTime(timeText)
  const date = new Date(year, month - 1, day, hour, minute, 0, 0)
  if (date.getFullYear() !== year || date.getMonth() !== month - 1 || date.getDate() !== day) return null
  return date
}

function parseDesignerPlanTime(timeText: string): [number, number] {
  const parts = timeText.trim().split(':').map(part => Number(part))
  const hour = clampNumber(parts[0] ?? 0, 0, 23)
  const minute = clampNumber(parts[1] ?? 0, 0, 59)
  return [hour, minute]
}

function nextRunFromDesignerWeekdays(days: number[], timeText: string, now: Date): Date | null {
  if (days.length === 0) return null
  const [hour, minute] = parseDesignerPlanTime(timeText)
  for (let offset = 0; offset <= 7; offset += 1) {
    const candidate = new Date(now)
    candidate.setDate(now.getDate() + offset)
    candidate.setHours(hour, minute, 0, 0)
    if (candidate.getTime() > now.getTime() && days.includes(candidate.getDay())) return candidate
  }
  return null
}

function nextRunFromCronExpression(expression: string, now: Date): Date | null {
  const parts = expression.trim().split(/\s+/)
  if (parts.length < 5) return null
  const [minutePart, hourPart, dayOfMonthPart, monthPart, dayOfWeekPart] = parts
  if (dayOfMonthPart !== '*' || monthPart !== '*') return null
  const minutes = parseDesignerCronField(minutePart, 0, 59)
  const hours = parseDesignerCronField(hourPart, 0, 23)
  const weekDays = parseDesignerCronField(dayOfWeekPart, 0, 7)?.map(day => day === 7 ? 0 : day)
  if (!minutes || !hours || !weekDays) return null

  const candidate = new Date(now)
  candidate.setSeconds(0, 0)
  candidate.setMinutes(candidate.getMinutes() + 1)
  const maxMinutes = 366 * 24 * 60
  for (let index = 0; index < maxMinutes; index += 1) {
    if (minutes.includes(candidate.getMinutes()) && hours.includes(candidate.getHours()) && weekDays.includes(candidate.getDay())) {
      return candidate
    }
    candidate.setMinutes(candidate.getMinutes() + 1)
  }
  return null
}

function parseDesignerCronField(value: string, min: number, max: number): number[] | null {
  const text = value.trim()
  if (!text) return null
  const out = new Set<number>()
  const pushRange = (start: number, end: number, step = 1) => {
    if (!Number.isFinite(start) || !Number.isFinite(end) || step <= 0) return false
    if (start < min || end > max || start > end) return false
    for (let item = start; item <= end; item += step) out.add(item)
    return true
  }
  for (const part of text.split(',')) {
    const [rangePart, stepPart] = part.split('/')
    const step = stepPart ? Number(stepPart) : 1
    if (rangePart === '*') {
      if (!pushRange(min, max, step)) return null
      continue
    }
    if (rangePart.includes('-')) {
      const [start, end] = rangePart.split('-').map(item => Number(item))
      if (!pushRange(start, end, step)) return null
      continue
    }
    const single = Number(rangePart)
    if (!pushRange(single, single, step)) return null
  }
  return out.size > 0 ? Array.from(out).sort((left, right) => left - right) : null
}

function designerPlanDaysFromUnknown(value: unknown): number[] {
  if (!Array.isArray(value)) return []
  return value
    .map(item => isPlainObject(item) ? numberFromUnknown(item.id, -1) : numberFromUnknown(item, -1))
    .filter(day => day >= 0 && day <= 6)
    .filter((day, index, list) => list.indexOf(day) === index)
    .sort((left, right) => left - right)
}

function designerPlanWeekdaysText(days: number[]): string {
  return days.map(day => weekDays.find(item => item.value === day)?.label || '').filter(Boolean).join('、')
}

function toggleDesignerPlanDay(days: number[], day: number): number[] {
  if (days.includes(day)) return days.filter(item => item !== day)
  return [...days, day].sort((left, right) => left - right)
}

function StoragePanel({
  definition,
  workflowId,
  run,
  snapshot,
  loading,
  storageVersionRetention,
  onRefresh,
  onSaved,
}: {
  definition: WorkflowDefinition
  workflowId: string
  run: ProtoRpaDesignerRunResult | null
  snapshot: ProtoRpaDesignerStorageSnapshot | null
  loading: boolean
  storageVersionRetention: number
  onRefresh: () => void
  onSaved: (snapshot: ProtoRpaDesignerStorageSnapshot) => void
}) {
  const storage = useMemo(() => resolveDesignerStorage(snapshot, run), [snapshot, run])
  const storageSeed = useMemo(() => {
    const rawVariables = recordFromUnknown(storage.variables)
    const rawAllVariables = recordFromUnknown(storage.allVariables)
    return {
      variables: Object.keys(rawVariables).length > 0 ? rawVariables : definition.variables as Record<string, unknown>,
      allVariables: rawAllVariables,
      table: arrayFromUnknown(storage.table),
      loops: recordFromUnknown(storage.loops),
      clickTargetPools: Object.keys(recordFromUnknown(storage.clickTargetPools)).length > 0 ? recordFromUnknown(storage.clickTargetPools) : recordFromUnknown(rawAllVariables.__clickTargetPools),
      detailResults: arrayFromUnknown(storage.detailResults).length > 0 ? arrayFromUnknown(storage.detailResults) : arrayFromUnknown(rawAllVariables.__detailResults),
      lastSkus: arrayFromUnknown(storage.lastSkus).length > 0 ? arrayFromUnknown(storage.lastSkus) : arrayFromUnknown(rawAllVariables.__lastSkus),
      workflows: recordFromUnknown(storage.workflows),
      notifications: arrayFromUnknown(storage.notifications),
      waitConnections: recordFromUnknown(storage.waitConnections),
      globalData: recordFromUnknown(storage.globalData),
      credentials: recordFromUnknown(storage.credentials),
      dataColumns: arrayFromUnknown(storage.dataColumns),
    }
  }, [definition.variables, storage])
  const variables = storageSeed.variables
  const allVariables = storageSeed.allVariables
  const table = storageSeed.table
  const loops = storageSeed.loops
  const clickTargetPools = storageSeed.clickTargetPools
  const detailResults = storageSeed.detailResults
  const lastSkus = storageSeed.lastSkus
  const workflows = storageSeed.workflows
  const notifications = storageSeed.notifications
  const waitConnections = storageSeed.waitConnections
  const globalData = storageSeed.globalData
  const credentials = storageSeed.credentials
  const dataColumns = storageSeed.dataColumns
  const hasStorage = Boolean(snapshot?.updatedRunId || run?.variables)
  const [variableRows, setVariableRows] = useState<StorageVariableRow[]>([])
  const [tableJson, setTableJson] = useState('[]')
  const [loopsJson, setLoopsJson] = useState('{}')
  const [clickTargetPoolsJson, setClickTargetPoolsJson] = useState('{}')
  const [detailResultsJson, setDetailResultsJson] = useState('[]')
  const [lastSkusJson, setLastSkusJson] = useState('[]')
  const [workflowsJson, setWorkflowsJson] = useState('{}')
  const [notificationsJson, setNotificationsJson] = useState('[]')
  const [waitConnectionsJson, setWaitConnectionsJson] = useState('{}')
  const [globalDataJson, setGlobalDataJson] = useState('{}')
  const [credentialsJson, setCredentialsJson] = useState('{}')
  const [dataColumnsJson, setDataColumnsJson] = useState('[]')
  const [storageDirty, setStorageDirty] = useState(false)
  const [storageSaving, setStorageSaving] = useState(false)
  const [storageError, setStorageError] = useState('')
  const [storageVersions, setStorageVersions] = useState<ProtoRpaDesignerStorageVersionItem[]>([])
  const [storageVersionsLoading, setStorageVersionsLoading] = useState(false)
  const [storageVersionBusy, setStorageVersionBusy] = useState('')
  const [selectedStorageDetailKey, setSelectedStorageDetailKey] = useState<DesignerStorageDetailKey | ''>('')
  const storageImportInputRef = useRef<HTMLInputElement | null>(null)
  const [storageSaveSource, setStorageSaveSource] = useState<'manual' | 'import'>('manual')
  const [storageImporting, setStorageImporting] = useState(false)
  const storageMetricCounts = useMemo(() => ({
    variables: variableRows.filter(row => row.key.trim()).length,
    table: storageEditorItemCount(tableJson, 'array'),
    loops: storageEditorItemCount(loopsJson, 'object'),
    clickTargetPools: storageEditorItemCount(clickTargetPoolsJson, 'object'),
    detailResults: storageEditorItemCount(detailResultsJson, 'array'),
    lastSkus: storageEditorItemCount(lastSkusJson, 'array'),
    workflows: storageEditorItemCount(workflowsJson, 'object'),
    notifications: storageEditorItemCount(notificationsJson, 'array'),
    waitConnections: storageEditorItemCount(waitConnectionsJson, 'object'),
    globalData: storageEditorItemCount(globalDataJson, 'object'),
    credentials: storageEditorItemCount(credentialsJson, 'object'),
    dataColumns: storageEditorItemCount(dataColumnsJson, 'array'),
  }), [clickTargetPoolsJson, credentialsJson, dataColumnsJson, detailResultsJson, globalDataJson, lastSkusJson, loopsJson, notificationsJson, tableJson, variableRows, waitConnectionsJson, workflowsJson])
  const clickTargetPoolSummary = useMemo(() => summarizeClickTargetPools(parseStorageJsonTextSafe(clickTargetPoolsJson, 'object')), [clickTargetPoolsJson])
  const detailResultsSummary = useMemo(() => summarizeDetailResults(parseStorageJsonTextSafe(detailResultsJson, 'array')), [detailResultsJson])
  const lastSkusSummary = useMemo(() => summarizeSkuRows(parseStorageJsonTextSafe(lastSkusJson, 'array')), [lastSkusJson])
  const storageDetails = useMemo(() => ({
    definitionVariables: { title: '定义变量', description: 'workflow definition.variables', value: definition.variables || {} },
    variables: { title: '运行变量', description: '当前运行变量，不含内部 __table 等专用区域', value: variables },
    allVariables: { title: '全部变量', description: '运行上下文中的全部变量视图', value: allVariables },
    table: { title: '表格行', description: 'variables.__table', value: table },
    loops: { title: '循环状态', description: 'variables.__loops', value: loops },
    clickTargetPools: { title: '点击对象池', description: 'variables.__clickTargetPools，列表详情循环点击对象', value: clickTargetPools },
    detailResults: { title: '详情结果', description: 'variables.__detailResults，商品父级 + skus 子数组', value: detailResults },
    lastSkus: { title: 'SKU 结果', description: 'variables.__lastSkus，当前商品规格明细行', value: lastSkus },
    workflows: { title: '子流程结果', description: 'variables.__workflows', value: workflows },
    notifications: { title: '通知记录', description: 'variables.__notifications', value: notifications },
    waitConnections: { title: '等待连接', description: 'variables.__waitConnections', value: waitConnections },
    globalData: { title: '全局数据', description: 'variables.__globalData', value: globalData },
    credentials: { title: '凭据', description: 'variables.__credentials（展示时脱敏）', value: maskStorageCredentials(credentials) },
    dataColumns: { title: '数据列', description: 'variables.__dataColumns', value: dataColumns },
  }), [allVariables, clickTargetPools, credentials, dataColumns, definition.variables, detailResults, globalData, lastSkus, loops, notifications, table, variables, waitConnections, workflows])
  const selectedStorageDetail = selectedStorageDetailKey ? storageDetails[selectedStorageDetailKey] : null

  async function loadStorageVersions(showToast = false) {
    if (!workflowId) {
      setStorageVersions([])
      return
    }
    setStorageVersionsLoading(true)
    try {
      const versions = await listRpaDesignerStorageVersions(workflowId, 50)
      setStorageVersions(versions)
      if (showToast) toast.success('存储版本已刷新')
    } catch (error) {
      toast.error(errorToMessage(error, '加载存储版本失败'))
    } finally {
      setStorageVersionsLoading(false)
    }
  }

  function resetEditor() {
    setVariableRows(storageVariableRowsFromRecord(variables))
    setTableJson(formatStorageEditableJson(table))
    setLoopsJson(formatStorageEditableJson(loops))
    setClickTargetPoolsJson(formatStorageEditableJson(clickTargetPools))
    setDetailResultsJson(formatStorageEditableJson(detailResults))
    setLastSkusJson(formatStorageEditableJson(lastSkus))
    setWorkflowsJson(formatStorageEditableJson(workflows))
    setNotificationsJson(formatStorageEditableJson(notifications))
    setWaitConnectionsJson(formatStorageEditableJson(waitConnections))
    setGlobalDataJson(formatStorageEditableJson(globalData))
    setCredentialsJson(formatStorageEditableJson(credentials))
    setDataColumnsJson(formatStorageEditableJson(dataColumns))
    setStorageDirty(false)
    setStorageSaveSource('manual')
    setStorageError('')
  }

  useEffect(() => {
    resetEditor()
  }, [storageSeed])

  useEffect(() => {
    void loadStorageVersions()
  }, [workflowId])

  function updateVariableRow(rowId: string, patch: Partial<StorageVariableRow>) {
    setVariableRows(rows => rows.map(row => row.id === rowId ? { ...row, ...patch } : row))
    setStorageDirty(true)
    setStorageSaveSource('manual')
    setStorageError('')
  }

  function addVariableRow() {
    setVariableRows(rows => [...rows, { id: makeShortID('storage-var'), key: '', valueText: '""' }])
    setStorageDirty(true)
    setStorageSaveSource('manual')
    setStorageError('')
  }

  function deleteVariableRow(rowId: string) {
    setVariableRows(rows => rows.filter(row => row.id !== rowId))
    setStorageDirty(true)
    setStorageSaveSource('manual')
    setStorageError('')
  }

  function updateJsonEditor(setter: (value: string) => void, value: string) {
    setter(value)
    setStorageDirty(true)
    setStorageSaveSource('manual')
    setStorageError('')
  }

  function markStorageEditorDirty() {
    setStorageDirty(true)
    setStorageSaveSource('manual')
    setStorageError('')
  }

  function toggleStorageDetail(key: DesignerStorageDetailKey) {
    setSelectedStorageDetailKey(current => current === key ? '' : key)
  }

  function clearStorageSection(key: DesignerStorageDetailKey, confirm = true) {
    if (key === 'definitionVariables' || key === 'allVariables') {
      toast.warning(`${storageDetails[key].title} 是只读视图，不能在存储页清空`)
      return
    }
    if (confirm && !window.confirm(`确定清空「${storageDetails[key].title}」吗？保存存储后会写入当前工作流。`)) return
    switch (key) {
      case 'variables':
        setVariableRows([])
        break
      case 'table':
        setTableJson('[]')
        break
      case 'loops':
        setLoopsJson('{}')
        break
      case 'clickTargetPools':
        setClickTargetPoolsJson('{}')
        break
      case 'detailResults':
        setDetailResultsJson('[]')
        break
      case 'lastSkus':
        setLastSkusJson('[]')
        break
      case 'workflows':
        setWorkflowsJson('{}')
        break
      case 'notifications':
        setNotificationsJson('[]')
        break
      case 'waitConnections':
        setWaitConnectionsJson('{}')
        break
      case 'globalData':
        setGlobalDataJson('{}')
        break
      case 'credentials':
        setCredentialsJson('{}')
        break
      case 'dataColumns':
        setDataColumnsJson('[]')
        break
    }
    markStorageEditorDirty()
  }

  function clearSelectedStorageSection() {
    if (!selectedStorageDetailKey) {
      toast.warning('请先选择一个可编辑的存储卡片，或直接清空全部')
      return
    }
    clearStorageSection(selectedStorageDetailKey)
  }

  function clearAllStorageSections() {
    if (!window.confirm('确定清空当前工作流的所有可编辑存储数据吗？保存存储后会写入空存储。')) return
    setVariableRows([])
    setTableJson('[]')
    setLoopsJson('{}')
    setClickTargetPoolsJson('{}')
    setDetailResultsJson('[]')
    setLastSkusJson('[]')
    setWorkflowsJson('{}')
    setNotificationsJson('[]')
    setWaitConnectionsJson('{}')
    setGlobalDataJson('{}')
    setCredentialsJson('{}')
    setDataColumnsJson('[]')
    setSelectedStorageDetailKey('')
    markStorageEditorDirty()
  }

  function buildStorageFromEditor(): Record<string, unknown> {
    return {
      variables: storageVariablesFromRows(variableRows),
      table: parseStorageJsonText(tableJson, '数据表', 'array'),
      loops: parseStorageJsonText(loopsJson, '循环状态', 'object'),
      clickTargetPools: parseStorageJsonText(clickTargetPoolsJson, '点击对象池', 'object'),
      detailResults: parseStorageJsonText(detailResultsJson, '详情结果', 'array'),
      lastSkus: parseStorageJsonText(lastSkusJson, 'SKU 结果', 'array'),
      workflows: parseStorageJsonText(workflowsJson, '子流程结果', 'object'),
      notifications: parseStorageJsonText(notificationsJson, '通知记录', 'array'),
      waitConnections: parseStorageJsonText(waitConnectionsJson, '等待连接', 'object'),
      globalData: parseStorageJsonText(globalDataJson, '全局数据', 'object'),
      credentials: parseStorageJsonText(credentialsJson, '凭据', 'object'),
      dataColumns: parseStorageJsonText(dataColumnsJson, '数据列', 'array'),
    }
  }

  function applyStorageToEditor(nextStorage: Record<string, unknown>, source: 'manual' | 'import') {
    const normalized = normalizeStorageImportPayload(nextStorage)
    setVariableRows(storageVariableRowsFromRecord(recordFromUnknown(normalized.variables)))
    setTableJson(formatStorageEditableJson(arrayFromUnknown(normalized.table)))
    setLoopsJson(formatStorageEditableJson(recordFromUnknown(normalized.loops)))
    setClickTargetPoolsJson(formatStorageEditableJson(recordFromUnknown(normalized.clickTargetPools)))
    setDetailResultsJson(formatStorageEditableJson(arrayFromUnknown(normalized.detailResults)))
    setLastSkusJson(formatStorageEditableJson(arrayFromUnknown(normalized.lastSkus)))
    setWorkflowsJson(formatStorageEditableJson(recordFromUnknown(normalized.workflows)))
    setNotificationsJson(formatStorageEditableJson(arrayFromUnknown(normalized.notifications)))
    setWaitConnectionsJson(formatStorageEditableJson(recordFromUnknown(normalized.waitConnections)))
    setGlobalDataJson(formatStorageEditableJson(recordFromUnknown(normalized.globalData)))
    setCredentialsJson(formatStorageEditableJson(recordFromUnknown(normalized.credentials)))
    setDataColumnsJson(formatStorageEditableJson(arrayFromUnknown(normalized.dataColumns)))
    setStorageDirty(true)
    setStorageSaveSource(source)
    setStorageError('')
  }

  function exportStorage() {
    if (!workflowId) {
      toast.warning('请先打开一个工作流')
      return
    }
    try {
      const nextStorage = buildStorageFromEditor()
      downloadJsonFile(`designer-storage-${sanitizeFileSegment(workflowId)}.json`, {
        schemaVersion: 1,
        kind: 'trace-rpa-designer-storage',
        workflowId,
        exportedAt: new Date().toISOString(),
        storage: nextStorage,
      })
      toast.success('Designer 存储已导出')
    } catch (error) {
      const message = errorToMessage(error, '导出 Designer 存储失败')
      setStorageError(message)
      toast.error(message)
    }
  }

  async function importStorageFile(event: ReactChangeEvent<HTMLInputElement>) {
    const file = event.target.files?.[0]
    event.target.value = ''
    if (!file) return
    setStorageImporting(true)
    try {
      const text = await file.text()
      const parsed = JSON.parse(text) as unknown
      applyStorageToEditor(storageFromImportFile(parsed), 'import')
      toast.success('存储文件已载入，请确认后保存')
    } catch (error) {
      const message = errorToMessage(error, '导入 Designer 存储失败')
      setStorageError(message)
      toast.error(message)
    } finally {
      setStorageImporting(false)
    }
  }

  async function saveStorage() {
    if (!workflowId) {
      toast.error('请先打开一个工作流')
      return
    }
    setStorageSaving(true)
    setStorageError('')
    try {
      const nextStorage = buildStorageFromEditor()
      const saved = await saveRpaDesignerStorageSnapshot(workflowId, nextStorage, storageSaveSource)
      onSaved(saved)
      setStorageDirty(false)
      setStorageSaveSource('manual')
      void loadStorageVersions()
      toast.success('Designer 存储已保存')
    } catch (error) {
      const message = errorToMessage(error, '保存 Designer 存储失败')
      setStorageError(message)
      toast.error(message)
    } finally {
      setStorageSaving(false)
    }
  }

  async function restoreStorageVersion(versionId: string) {
    if (!workflowId || !versionId) return
    setStorageVersionBusy(`restore:${versionId}`)
    try {
      const restored = await restoreRpaDesignerStorageVersion(workflowId, versionId)
      onSaved(restored)
      setStorageDirty(false)
      await loadStorageVersions()
      toast.success('存储版本已回滚')
    } catch (error) {
      toast.error(errorToMessage(error, '回滚存储版本失败'))
    } finally {
      setStorageVersionBusy('')
    }
  }

  async function pruneStorageVersions(filter: ProtoRpaDesignerStorageVersionPruneFilter = {}) {
    if (!workflowId) return
    const source = filter.source && filter.source !== 'all' ? filter.source : ''
    const before = stringFromUnknown(filter.before)
    const clearAll = filter.keep === 0 && !source && !before
    if (clearAll && !window.confirm('确定彻底删除当前工作流的所有存储版本吗？此操作不受存储版本保留数量限制，且无法撤销。')) return
    const conditional = Boolean(source || before)
    setStorageVersionBusy(conditional ? 'advanced-prune' : 'prune')
    try {
      const deleted = await pruneRpaDesignerStorageVersions(workflowId, { keep: clearAll ? 0 : storageVersionRetention, source, before })
      await loadStorageVersions()
      const conditionText = [
        source ? `来源：${storageVersionSourceText(source)}` : '',
        before ? `早于：${formatDesignerDateTime(before)}` : '',
      ].filter(Boolean).join(' / ')
      toast.success(
        conditional
          ? (deleted > 0 ? `已按条件清理 ${deleted} 条存储版本（${conditionText}）` : `没有符合条件的存储版本（${conditionText}）`)
          : (deleted > 0 ? `已清空 ${deleted} 条存储版本` : '没有可清空的存储版本'),
      )
    } catch (error) {
      toast.error(errorToMessage(error, '清理存储版本失败'))
    } finally {
      setStorageVersionBusy('')
    }
  }

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <div className="text-sm font-semibold text-[var(--color-text-primary)]">Designer 存储</div>
          <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">
            {snapshot?.updatedAt ? `最新快照：${formatDesignerDateTime(snapshot.updatedAt)} / ${snapshot.updatedRunId || '-'}` : '运行 workflow 或手动保存后会生成可持久化快照'}
          </div>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <input
            ref={storageImportInputRef}
            type="file"
            accept="application/json,.json"
            className="hidden"
            onChange={event => void importStorageFile(event)}
          />
          <Button size="sm" variant="secondary" onClick={exportStorage} disabled={!workflowId || storageSaving || storageImporting}>
            <Download className="h-3.5 w-3.5" />
            导出 JSON
          </Button>
          <Button size="sm" variant="secondary" onClick={() => storageImportInputRef.current?.click()} loading={storageImporting} disabled={!workflowId || storageSaving}>
            {!storageImporting ? <UploadCloud className="h-3.5 w-3.5" /> : null}
            导入 JSON
          </Button>
          <Button size="sm" variant="secondary" onClick={resetEditor} disabled={!storageDirty || storageSaving}>
            <RotateCw className="h-3.5 w-3.5" />
            重置
          </Button>
          <Button size="sm" variant="secondary" onClick={onRefresh} loading={loading} disabled={storageSaving}>
            {!loading ? <RefreshCw className="h-3.5 w-3.5" /> : null}
            刷新
          </Button>
          <Button
            size="sm"
            variant="secondary"
            onClick={clearSelectedStorageSection}
            disabled={!selectedStorageDetailKey || selectedStorageDetailKey === 'definitionVariables' || selectedStorageDetailKey === 'allVariables' || storageSaving}
            title={selectedStorageDetail ? `清空 ${selectedStorageDetail.title}` : '选择卡片后清空当前存储区'}
          >
            <Trash2 className="h-3.5 w-3.5" />
            清空当前
          </Button>
          <Button size="sm" variant="danger" onClick={clearAllStorageSections} disabled={storageSaving}>
            <Trash2 className="h-3.5 w-3.5" />
            清空全部
          </Button>
          <Button size="sm" onClick={() => void saveStorage()} loading={storageSaving} disabled={!storageDirty || !workflowId}>
            {!storageSaving ? <Save className="h-3.5 w-3.5" /> : null}
            保存存储
          </Button>
        </div>
      </div>

      <div className="grid gap-3 md:grid-cols-3 xl:grid-cols-6">
        <MetricPanel label="定义变量" value={String(Object.keys(definition.variables || {}).length)} hint="workflow variables" icon={<Database className="h-4 w-4" />} active={selectedStorageDetailKey === 'definitionVariables'} onClick={() => toggleStorageDetail('definitionVariables')} />
        <MetricPanel label="运行变量" value={String(storageMetricCounts.variables)} hint={`${Object.keys(allVariables).length} total`} icon={<Variable className="h-4 w-4" />} active={selectedStorageDetailKey === 'variables'} onClick={() => toggleStorageDetail('variables')} />
        <MetricPanel label="表格行" value={String(storageMetricCounts.table)} hint="variables.__table" icon={<Table2 className="h-4 w-4" />} active={selectedStorageDetailKey === 'table'} onClick={() => toggleStorageDetail('table')} />
        <MetricPanel label="循环状态" value={String(storageMetricCounts.loops)} hint="variables.__loops" icon={<Repeat2 className="h-4 w-4" />} active={selectedStorageDetailKey === 'loops'} onClick={() => toggleStorageDetail('loops')} />
        <MetricPanel label="点击对象池" value={String(clickTargetPoolSummary.totalTargets)} hint={`${clickTargetPoolSummary.poolCount} 池 / 当前 ${clickTargetPoolSummary.currentIndex}/${clickTargetPoolSummary.totalTargets} / 失败 ${clickTargetPoolSummary.failed}`} icon={<MousePointer2 className="h-4 w-4" />} active={selectedStorageDetailKey === 'clickTargetPools'} onClick={() => toggleStorageDetail('clickTargetPools')} />
        <MetricPanel label="详情结果" value={String(detailResultsSummary.itemCount)} hint={`${detailResultsSummary.skuCount} SKU / 禁用 ${detailResultsSummary.disabledCount}`} icon={<FileText className="h-4 w-4" />} active={selectedStorageDetailKey === 'detailResults'} onClick={() => toggleStorageDetail('detailResults')} />
        <MetricPanel label="SKU 结果" value={String(lastSkusSummary.rowCount)} hint={`禁用 ${lastSkusSummary.disabledCount} / 字段 ${lastSkusSummary.fieldCount}`} icon={<Table2 className="h-4 w-4" />} active={selectedStorageDetailKey === 'lastSkus'} onClick={() => toggleStorageDetail('lastSkus')} />
        <MetricPanel label="子流程" value={String(storageMetricCounts.workflows)} hint="variables.__workflows" icon={<Workflow className="h-4 w-4" />} active={selectedStorageDetailKey === 'workflows'} onClick={() => toggleStorageDetail('workflows')} />
        <MetricPanel label="通知记录" value={String(storageMetricCounts.notifications)} hint="variables.__notifications" icon={<Bell className="h-4 w-4" />} active={selectedStorageDetailKey === 'notifications'} onClick={() => toggleStorageDetail('notifications')} />
        <MetricPanel label="等待连接" value={String(storageMetricCounts.waitConnections)} hint="variables.__waitConnections" icon={<Link2 className="h-4 w-4" />} active={selectedStorageDetailKey === 'waitConnections'} onClick={() => toggleStorageDetail('waitConnections')} />
        <MetricPanel label="全局数据" value={String(storageMetricCounts.globalData)} hint="variables.__globalData" icon={<Globe2 className="h-4 w-4" />} active={selectedStorageDetailKey === 'globalData'} onClick={() => toggleStorageDetail('globalData')} />
        <MetricPanel label="凭据" value={String(storageMetricCounts.credentials)} hint="variables.__credentials" icon={<Key className="h-4 w-4" />} active={selectedStorageDetailKey === 'credentials'} onClick={() => toggleStorageDetail('credentials')} />
        <MetricPanel label="数据列" value={String(storageMetricCounts.dataColumns)} hint="data columns" icon={<Braces className="h-4 w-4" />} active={selectedStorageDetailKey === 'dataColumns'} onClick={() => toggleStorageDetail('dataColumns')} />
      </div>

      <StorageEditorPanel
        selectedKey={selectedStorageDetailKey}
        selectedDetail={selectedStorageDetail}
        variableRows={variableRows}
        tableJson={tableJson}
        loopsJson={loopsJson}
        clickTargetPoolsJson={clickTargetPoolsJson}
        detailResultsJson={detailResultsJson}
        lastSkusJson={lastSkusJson}
        workflowsJson={workflowsJson}
        notificationsJson={notificationsJson}
        waitConnectionsJson={waitConnectionsJson}
        globalDataJson={globalDataJson}
        credentialsJson={credentialsJson}
        dataColumnsJson={dataColumnsJson}
        onAddVariable={addVariableRow}
        onDeleteVariable={deleteVariableRow}
        onChangeVariable={updateVariableRow}
        onChangeJson={updateJsonEditor}
        setTableJson={setTableJson}
        setLoopsJson={setLoopsJson}
        setClickTargetPoolsJson={setClickTargetPoolsJson}
        setDetailResultsJson={setDetailResultsJson}
        setLastSkusJson={setLastSkusJson}
        setWorkflowsJson={setWorkflowsJson}
        setNotificationsJson={setNotificationsJson}
        setWaitConnectionsJson={setWaitConnectionsJson}
        setGlobalDataJson={setGlobalDataJson}
        setCredentialsJson={setCredentialsJson}
        setDataColumnsJson={setDataColumnsJson}
      />

      <StorageVersionPanel
        versions={storageVersions}
        loading={storageVersionsLoading}
        busy={storageVersionBusy}
        retention={storageVersionRetention}
        onRefresh={() => void loadStorageVersions(true)}
        onRestore={versionId => void restoreStorageVersion(versionId)}
        onPrune={filter => void pruneStorageVersions(filter)}
      />

      {storageError ? (
        <div className="rounded-md border border-[var(--color-error)]/30 bg-[var(--color-error)]/10 px-3 py-2 text-xs text-[var(--color-error)]">
          {storageError}
        </div>
      ) : null}

      {!hasStorage ? (
        <EmptyDashboardState icon={<Database className="h-5 w-5" />} title="暂无持久化快照" description="可以先编辑并保存变量/表格作为初始存储；下一次试运行会从这里读取。" />
      ) : null}
    </div>
  )
}

function StorageVersionPanel({
  versions,
  loading,
  busy,
  retention,
  onRefresh,
  onRestore,
  onPrune,
}: {
  versions: ProtoRpaDesignerStorageVersionItem[]
  loading: boolean
  busy: string
  retention: number
  onRefresh: () => void
  onRestore: (versionId: string) => void
  onPrune: (filter?: ProtoRpaDesignerStorageVersionPruneFilter) => void
}) {
  const retentionCount = clampNumber(retention, 1, 200)
  const [pruneSource, setPruneSource] = useState('all')
  const [pruneBefore, setPruneBefore] = useState('')

  function pruneByCondition() {
    const before = localDateTimeInputToISOString(pruneBefore)
    if (pruneSource === 'all' && !before) {
      toast.warning('请先选择来源或时间，再按条件清理；清空全部请点击清空版本。')
      return
    }
    onPrune({ source: pruneSource, before })
  }

  function clearAllVersions() {
    onPrune({ keep: 0 })
  }

  return (
    <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-primary)]">
      <div className="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--color-border-muted)] px-4 py-3">
        <div>
          <div className="text-sm font-semibold text-[var(--color-text-primary)]">存储版本</div>
          <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">{versions.length} 条最近版本 / 设置保留最近 {retentionCount} 条；清空与按条件清理不受保留数量限制</div>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Select className="w-32" value={pruneSource} onChange={event => setPruneSource(event.target.value)} options={storageVersionSourceOptions} />
          <Input
            className="w-52"
            type="datetime-local"
            value={pruneBefore}
            onChange={event => setPruneBefore(event.target.value)}
            title="清理早于此时间的存储版本"
          />
          <Button size="sm" variant="secondary" onClick={onRefresh} loading={loading}>
            {!loading ? <RefreshCw className="h-3.5 w-3.5" /> : null}
            刷新
          </Button>
          <Button size="sm" variant="secondary" onClick={pruneByCondition} loading={busy === 'advanced-prune'} disabled={versions.length === 0}>
            {busy !== 'advanced-prune' ? <Trash2 className="h-3.5 w-3.5" /> : null}
            按条件清理
          </Button>
          <Button size="sm" variant="danger" onClick={clearAllVersions} loading={busy === 'prune'} disabled={versions.length === 0} title="彻底删除当前工作流全部存储版本">
            {busy !== 'prune' ? <Trash2 className="h-3.5 w-3.5" /> : null}
            清空版本
          </Button>
        </div>
      </div>
      {versions.length === 0 ? (
        <div className="px-4 py-6">
          <EmptyDashboardState icon={<History className="h-5 w-5" />} title="暂无存储版本" description="保存或运行 workflow 后会自动生成版本。" />
        </div>
      ) : (
        <div className="divide-y divide-[var(--color-border-muted)]">
          {versions.slice(0, 8).map(version => (
            <div key={version.versionId} className="flex flex-wrap items-center gap-3 px-4 py-3">
              <div className="min-w-[180px] flex-1">
                <div className="flex items-center gap-2">
                  <Badge variant={storageVersionBadgeVariant(version.source)}>{storageVersionSourceText(version.source)}</Badge>
                  <span className="font-mono text-[11px] text-[var(--color-text-muted)]">{formatStorageBytes(version.storageSize)}</span>
                </div>
                <div className="mt-1 truncate font-mono text-xs text-[var(--color-text-secondary)]">{version.sourceId || version.versionId}</div>
              </div>
              <div className="min-w-[160px] text-xs text-[var(--color-text-muted)]">{formatDesignerDateTime(version.createdAt)}</div>
              <Button size="sm" variant="ghost" onClick={() => onRestore(version.versionId)} loading={busy === `restore:${version.versionId}`}>
                {busy !== `restore:${version.versionId}` ? <RotateCw className="h-3.5 w-3.5" /> : null}
                回滚
              </Button>
            </div>
          ))}
        </div>
      )}
    </div>
  )
}

function StorageEditorPanel({
  selectedKey,
  selectedDetail,
  variableRows,
  tableJson,
  loopsJson,
  clickTargetPoolsJson,
  detailResultsJson,
  lastSkusJson,
  workflowsJson,
  notificationsJson,
  waitConnectionsJson,
  globalDataJson,
  credentialsJson,
  dataColumnsJson,
  onAddVariable,
  onDeleteVariable,
  onChangeVariable,
  onChangeJson,
  setTableJson,
  setLoopsJson,
  setClickTargetPoolsJson,
  setDetailResultsJson,
  setLastSkusJson,
  setWorkflowsJson,
  setNotificationsJson,
  setWaitConnectionsJson,
  setGlobalDataJson,
  setCredentialsJson,
  setDataColumnsJson,
}: {
  selectedKey: DesignerStorageDetailKey | ''
  selectedDetail: { title: string; description: string; value: unknown } | null
  variableRows: StorageVariableRow[]
  tableJson: string
  loopsJson: string
  clickTargetPoolsJson: string
  detailResultsJson: string
  lastSkusJson: string
  workflowsJson: string
  notificationsJson: string
  waitConnectionsJson: string
  globalDataJson: string
  credentialsJson: string
  dataColumnsJson: string
  onAddVariable: () => void
  onDeleteVariable: (rowId: string) => void
  onChangeVariable: (rowId: string, patch: Partial<StorageVariableRow>) => void
  onChangeJson: (setter: (value: string) => void, value: string) => void
  setTableJson: (value: string) => void
  setLoopsJson: (value: string) => void
  setClickTargetPoolsJson: (value: string) => void
  setDetailResultsJson: (value: string) => void
  setLastSkusJson: (value: string) => void
  setWorkflowsJson: (value: string) => void
  setNotificationsJson: (value: string) => void
  setWaitConnectionsJson: (value: string) => void
  setGlobalDataJson: (value: string) => void
  setCredentialsJson: (value: string) => void
  setDataColumnsJson: (value: string) => void
}) {
  const variableEditor = (
    <StorageVariableEditor rows={variableRows} onAdd={onAddVariable} onDelete={onDeleteVariable} onChange={onChangeVariable} />
  )
  const editors = {
    table: <StorageEditableJsonPanel title="数据表" description="数组 JSON，写入 variables.__table" value={tableJson} onChange={value => onChangeJson(setTableJson, value)} />,
    loops: <StorageEditableJsonPanel title="循环状态" description="对象 JSON，写入 variables.__loops" value={loopsJson} onChange={value => onChangeJson(setLoopsJson, value)} />,
    clickTargetPools: <StorageEditableJsonPanel title="点击对象池" description="对象 JSON，写入 variables.__clickTargetPools；用于详情页循环点击调试" value={clickTargetPoolsJson} onChange={value => onChangeJson(setClickTargetPoolsJson, value)} />,
    detailResults: <StorageEditableJsonPanel title="详情结果" description="数组 JSON，写入 variables.__detailResults；商品父级字段和 skus 子数组" value={detailResultsJson} onChange={value => onChangeJson(setDetailResultsJson, value)} />,
    lastSkus: <StorageEditableJsonPanel title="SKU 结果" description="数组 JSON，写入 variables.__lastSkus；当前商品规格组合明细" value={lastSkusJson} onChange={value => onChangeJson(setLastSkusJson, value)} />,
    workflows: <StorageEditableJsonPanel title="子流程结果" description="对象 JSON，写入 variables.__workflows" value={workflowsJson} onChange={value => onChangeJson(setWorkflowsJson, value)} />,
    notifications: <StorageEditableJsonPanel title="通知记录" description="数组 JSON，写入 variables.__notifications" value={notificationsJson} onChange={value => onChangeJson(setNotificationsJson, value)} />,
    waitConnections: <StorageEditableJsonPanel title="等待连接" description="对象 JSON，写入 variables.__waitConnections" value={waitConnectionsJson} onChange={value => onChangeJson(setWaitConnectionsJson, value)} />,
    globalData: <StorageEditableJsonPanel title="全局数据" description="对象 JSON，写入 variables.__globalData" value={globalDataJson} onChange={value => onChangeJson(setGlobalDataJson, value)} />,
    credentials: <StorageEditableJsonPanel title="凭据" description="对象 JSON，写入 variables.__credentials；保存时本地加密，运行历史脱敏落库" value={credentialsJson} onChange={value => onChangeJson(setCredentialsJson, value)} />,
    dataColumns: <StorageEditableJsonPanel title="数据列" description="数组 JSON，写入 variables.__dataColumns" value={dataColumnsJson} onChange={value => onChangeJson(setDataColumnsJson, value)} />,
  }

  if (selectedKey === 'definitionVariables' || selectedKey === 'allVariables') {
    return selectedDetail ? <StorageJsonPanel title={selectedDetail.title} description={`${selectedDetail.description}（只读视图）`} value={selectedDetail.value} /> : null
  }

  if (selectedKey === 'variables') return variableEditor
  if (selectedKey && selectedKey in editors) return editors[selectedKey as keyof typeof editors]

  return (
    <div className="space-y-3">
      <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-primary)] px-4 py-3">
        <div className="text-sm font-semibold text-[var(--color-text-primary)]">全部存储</div>
        <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">未选择卡片时显示所有可编辑存储区；点击上方卡片可只编辑对应区域。</div>
      </div>
      <div className="grid gap-3 xl:grid-cols-[minmax(0,0.9fr)_minmax(0,1.1fr)]">
        {variableEditor}
        <div className="space-y-3">
          {editors.table}
          {editors.loops}
          {editors.clickTargetPools}
          {editors.detailResults}
          {editors.lastSkus}
          {editors.workflows}
          {editors.globalData}
          {editors.credentials}
          {editors.dataColumns}
          {editors.notifications}
          {editors.waitConnections}
        </div>
      </div>
    </div>
  )
}

function StorageVariableEditor({
  rows,
  onAdd,
  onDelete,
  onChange,
}: {
  rows: StorageVariableRow[]
  onAdd: () => void
  onDelete: (rowId: string) => void
  onChange: (rowId: string, patch: Partial<StorageVariableRow>) => void
}) {
  return (
    <div className="min-w-0 rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-primary)]">
      <div className="flex items-center justify-between gap-3 border-b border-[var(--color-border-muted)] px-4 py-3">
        <div>
          <div className="text-sm font-semibold text-[var(--color-text-primary)]">变量</div>
          <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">保存后作为下一次试运行的初始变量</div>
        </div>
        <Button size="sm" variant="secondary" onClick={onAdd}>
          <Plus className="h-3.5 w-3.5" />
          添加变量
        </Button>
      </div>
      <div className="max-h-[540px] space-y-3 overflow-auto px-4 py-3">
        {rows.length === 0 ? (
          <div className="rounded-md bg-[var(--color-bg-secondary)] px-3 py-6 text-center text-xs text-[var(--color-text-muted)]">暂无变量</div>
        ) : rows.map(row => (
          <div key={row.id} className="grid gap-2 rounded-md border border-[var(--color-border-muted)] p-3 lg:grid-cols-[minmax(120px,0.45fr)_minmax(0,1fr)_40px]">
            <FormItem label="变量名">
              <Input value={row.key} placeholder="例如 orderId" onChange={event => onChange(row.id, { key: event.target.value })} />
            </FormItem>
            <FormItem label="值（JSON）">
              <Textarea className="min-h-[72px] font-mono text-xs" value={row.valueText} placeholder={`"文本"、123、true、{"key":"value"}`} onChange={event => onChange(row.id, { valueText: event.target.value })} />
            </FormItem>
            <Button size="sm" variant="ghost" className="self-end text-red-500 hover:text-red-600" onClick={() => onDelete(row.id)} title="删除变量">
              <Trash2 className="h-3.5 w-3.5" />
            </Button>
          </div>
        ))}
      </div>
    </div>
  )
}

function StorageEditableJsonPanel({
  title,
  description,
  value,
  onChange,
}: {
  title: string
  description: string
  value: string
  onChange: (value: string) => void
}) {
  return (
    <div className="min-w-0 rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-primary)]">
      <div className="border-b border-[var(--color-border-muted)] px-4 py-3">
        <div className="text-sm font-semibold text-[var(--color-text-primary)]">{title}</div>
        <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">{description}</div>
      </div>
      <Textarea className="min-h-[112px] rounded-none border-0 bg-transparent font-mono text-xs focus:border-transparent focus:ring-0" value={value} onChange={event => onChange(event.target.value)} spellCheck={false} />
    </div>
  )
}

function StorageJsonPanel({ title, value, description = '' }: { title: string; value: unknown; description?: string }) {
  return (
    <div className="min-w-0 rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-primary)]">
      <div className="border-b border-[var(--color-border-muted)] px-4 py-3">
        <div className="text-sm font-semibold text-[var(--color-text-primary)]">{title}</div>
        {description ? <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">{description}</div> : null}
      </div>
      <pre className="max-h-56 overflow-auto whitespace-pre-wrap break-words px-4 py-3 font-mono text-[11px] leading-5 text-[var(--color-text-secondary)]">
        {formatLogJson(value)}
      </pre>
    </div>
  )
}

function SearchableSelect({
  options,
  value,
  onChange,
  disabled,
  className,
  searchPlaceholder = '搜索',
  title,
}: {
  options: Array<{ value: string; label: string }>
  value: string
  onChange: (value: string) => void
  disabled?: boolean
  className?: string
  searchPlaceholder?: string
  title?: string
}) {
  const rootRef = useRef<HTMLDivElement | null>(null)
  const searchRef = useRef<HTMLInputElement | null>(null)
  const [open, setOpen] = useState(false)
  const [keyword, setKeyword] = useState('')
  const query = keyword.trim().toLowerCase()
  const selectedOption = options.find(option => option.value === value)
  const filteredOptions = query
    ? options.filter(option => `${option.label} ${option.value}`.toLowerCase().includes(query))
    : options
  const visibleOptions = selectedOption && !filteredOptions.some(option => option.value === selectedOption.value)
    ? [selectedOption, ...filteredOptions]
    : filteredOptions

  useEffect(() => {
    if (!open) return
    const timer = window.setTimeout(() => searchRef.current?.focus(), 0)
    function handlePointerDown(event: PointerEvent) {
      if (!rootRef.current || rootRef.current.contains(event.target as Node)) return
      setOpen(false)
    }
    document.addEventListener('pointerdown', handlePointerDown)
    return () => {
      window.clearTimeout(timer)
      document.removeEventListener('pointerdown', handlePointerDown)
    }
  }, [open])

  function selectValue(nextValue: string) {
    onChange(nextValue)
    setKeyword('')
    setOpen(false)
  }

  return (
    <div ref={rootRef} className={['relative', className || ''].join(' ')} title={title}>
      <button
        type="button"
        className="flex h-9 w-full items-center justify-between gap-2 rounded-lg border border-[var(--color-border-default)] bg-[var(--color-bg-surface)] px-3 text-left text-sm text-[var(--color-text-primary)] transition-colors hover:border-[var(--color-border-strong)] disabled:cursor-not-allowed disabled:bg-[var(--color-bg-muted)] disabled:text-[var(--color-text-muted)]"
        disabled={disabled}
        onClick={() => setOpen(current => !current)}
      >
        <span className="min-w-0 truncate">{selectedOption?.label || options[0]?.label || '请选择'}</span>
        <ChevronDown className="h-3.5 w-3.5 shrink-0 text-[var(--color-text-muted)]" />
      </button>
      {open ? (
        <div className="absolute left-0 right-0 top-[calc(100%+4px)] z-50 rounded-lg border border-[var(--color-border-default)] bg-[var(--color-bg-surface)] p-2 shadow-lg">
          <div className="relative mb-2">
            <Search className="pointer-events-none absolute left-2.5 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-[var(--color-text-muted)]" />
            <input
              ref={searchRef}
              className="block h-8 w-full rounded-lg border border-[var(--color-border-default)] bg-[var(--color-bg-surface)] pl-8 pr-3 text-xs text-[var(--color-text-primary)] transition-colors focus:border-[var(--color-border-strong)] focus:outline-none focus:ring-1 focus:ring-[var(--color-border-strong)]"
              value={keyword}
              onChange={event => setKeyword(event.target.value)}
              onKeyDown={event => {
                if (event.key === 'Escape') setOpen(false)
                if (event.key === 'Enter' && visibleOptions[0]) selectValue(visibleOptions[0].value)
              }}
              placeholder={searchPlaceholder}
            />
          </div>
          <div className="max-h-56 overflow-auto">
            {visibleOptions.length > 0 ? visibleOptions.map(option => {
              const selected = option.value === value
              return (
                <button
                  key={option.value || '__empty__'}
                  type="button"
                  className={['flex w-full items-center justify-between gap-2 rounded-md px-2.5 py-2 text-left text-xs hover:bg-[var(--color-bg-muted)]', selected ? 'bg-[var(--color-accent)]/10 text-[var(--color-accent)]' : 'text-[var(--color-text-secondary)]'].join(' ')}
                  onClick={() => selectValue(option.value)}
                >
                  <span className="min-w-0 truncate">{option.label}</span>
                  {selected ? <CheckCircle2 className="h-3.5 w-3.5 shrink-0" /> : null}
                </button>
              )
            }) : (
              <div className="px-2.5 py-3 text-xs text-[var(--color-text-muted)]">没有匹配的实例</div>
            )}
          </div>
        </div>
      ) : null}
    </div>
  )
}

function LogsPanel({
  run,
  history,
  historyLoading,
  historyStatusFilter,
  historyKeyword,
  historyBefore,
  logExportFormat,
  focusRequest,
  actionBusy,
  onOpenHistoryRun,
  onRefreshHistory,
  onHistoryStatusChange,
  onHistoryKeywordChange,
  onHistoryBeforeChange,
  onApplyHistoryFilter,
  onPruneHistory,
  cancelling,
  onCancelRun,
  onResumeRun,
  onSelectNode,
  onRepairSelector,
}: {
  run: ProtoRpaDesignerRunResult | null
  history: ProtoRpaDesignerRunHistoryItem[]
  historyLoading: boolean
  historyStatusFilter: ProtoRpaDesignerRunStatus | 'all'
  historyKeyword: string
  historyBefore: string
  logExportFormat: string
  focusRequest: number
  actionBusy: string
  onOpenHistoryRun: (runId: string) => void
  onRefreshHistory: () => void
  onHistoryStatusChange: (status: ProtoRpaDesignerRunStatus | 'all') => void
  onHistoryKeywordChange: (keyword: string) => void
  onHistoryBeforeChange: (before: string) => void
  onApplyHistoryFilter: () => void
  onPruneHistory: (filter?: ProtoRpaDesignerRunPruneFilter) => void
  cancelling: boolean
  onCancelRun: () => void
  onResumeRun: () => void
  onSelectNode: (nodeId: string) => void
  onRepairSelector: (step: ProtoRpaDesignerStepLog) => void
}) {
  const [exportFormat, setExportFormat] = useState<DesignerExportFormat>(normalizeDesignerLogExportFormat(logExportFormat))
  const stepLogRef = useRef<HTMLDivElement | null>(null)

  useEffect(() => {
    setExportFormat(normalizeDesignerLogExportFormat(logExportFormat))
  }, [logExportFormat])

  useEffect(() => {
    if (!focusRequest || !run?.runId) return
    const timer = window.setTimeout(() => {
      stepLogRef.current?.scrollIntoView({ behavior: 'smooth', block: 'start' })
    }, 80)
    return () => window.clearTimeout(timer)
  }, [focusRequest, run?.runId])

  if (!run) {
    return (
      <div className="space-y-4">
        <DesignerRunHistoryList history={history} loading={historyLoading} activeRunId="" actionBusy={actionBusy} statusFilter={historyStatusFilter} keyword={historyKeyword} before={historyBefore} onOpenRun={onOpenHistoryRun} onRefresh={onRefreshHistory} onStatusChange={onHistoryStatusChange} onKeywordChange={onHistoryKeywordChange} onBeforeChange={onHistoryBeforeChange} onApplyFilter={onApplyHistoryFilter} onPrune={onPruneHistory} />
        <EmptyDashboardState icon={<FileText className="h-5 w-5" />} title="暂无运行日志" description="点击工作流页的试运行，或从上方历史记录打开一次 Designer run。" />
      </div>
    )
  }

  const successCount = run.steps.filter(step => step.status === 'success').length
  const failedCount = run.steps.filter(step => step.status === 'failed').length
  const skippedCount = run.steps.filter(step => step.status === 'skipped').length
  const pausedCount = run.steps.filter(step => step.status === 'paused').length
  const cancelledCount = run.steps.filter(step => step.status === 'cancelled').length
  const durationMs = run.status === 'running' ? elapsedMs(run.startedAt) : run.durationMs

  return (
    <div className="space-y-4">
      <DesignerRunHistoryList history={history} loading={historyLoading} activeRunId={run.runId} actionBusy={actionBusy} statusFilter={historyStatusFilter} keyword={historyKeyword} before={historyBefore} onOpenRun={onOpenHistoryRun} onRefresh={onRefreshHistory} onStatusChange={onHistoryStatusChange} onKeywordChange={onHistoryKeywordChange} onBeforeChange={onHistoryBeforeChange} onApplyFilter={onApplyHistoryFilter} onPrune={onPruneHistory} />

      <div className="grid gap-3 md:grid-cols-4">
        <MetricPanel label="运行状态" value={designerRunStatusText(run.status)} hint={`${designerRunModeText(run.runMode)} / ${run.startNodeId || run.runId || '-'}`} icon={<Play className="h-4 w-4" />} />
        <MetricPanel label="节点成功" value={String(successCount)} hint={`${failedCount} 失败 / ${skippedCount} 跳过 / ${pausedCount} 暂停 / ${cancelledCount} 取消`} icon={<CheckCircle2 className="h-4 w-4" />} />
        <MetricPanel label="耗时" value={`${durationMs}ms`} hint={formatDesignerDateTime(run.endedAt || run.startedAt)} icon={<Timer className="h-4 w-4" />} />
        <MetricPanel label="目标页面" value={run.targetUrl ? '已连接' : '-'} hint={run.targetUrl || run.profileId || '-'} icon={<Globe2 className="h-4 w-4" />} />
      </div>

      <div ref={stepLogRef} className="rounded-lg border border-[var(--color-border-muted)] scroll-mt-4">
        <div className="flex items-center justify-between gap-3 border-b border-[var(--color-border-muted)] px-4 py-3">
          <div>
            <div className="text-sm font-semibold text-[var(--color-text-primary)]">步骤日志</div>
            <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">{run.steps.length} 个节点步骤</div>
          </div>
          <div className="flex items-center gap-2">
            {run.status === 'paused' && run.pauseContext?.currentNodeId ? (
              <Button size="sm" variant="secondary" onClick={onResumeRun}>
                <RotateCw className="h-3.5 w-3.5" />
                继续
              </Button>
            ) : null}
            {run.status === 'running' ? (
              <Button size="sm" variant="danger" onClick={onCancelRun} loading={cancelling}>
                {cancelling ? null : <Square className="h-3.5 w-3.5" />}
                停止
              </Button>
            ) : null}
            <Select
              className="w-28"
              value={exportFormat}
              onChange={event => setExportFormat(normalizeDesignerLogExportFormat(event.target.value))}
              options={dataExportOptions}
            />
            <Button size="sm" variant="secondary" onClick={() => downloadDesignerRunLog(run, exportFormat)}>
              <Download className="h-3.5 w-3.5" />
              导出
            </Button>
            <Badge variant={run.status === 'success' ? 'success' : run.status === 'failed' ? 'error' : run.status === 'paused' ? 'warning' : run.status === 'cancelled' ? 'warning' : 'info'}>
              {designerRunStatusText(run.status)}
            </Badge>
          </div>
        </div>
        <div className="divide-y divide-[var(--color-border-muted)]">
          {run.steps.length === 0 ? (
            <div className="px-4 py-8">
              <EmptyDashboardState icon={<FileText className="h-5 w-5" />} title={run.status === 'running' ? '等待 step' : '没有 step'} description={run.status === 'running' ? 'Designer 正在启动实例或执行首个节点，step 会实时追加到这里。' : '后端没有返回节点执行步骤。'} />
            </div>
          ) : run.steps.map((step, index) => {
            const repair = selectorRepairCandidateFromStep(step)
            return (
              <div key={`${step.stepId}-${index}`} className="grid gap-3 px-4 py-3 lg:grid-cols-[180px_minmax(0,1fr)_minmax(0,1fr)]">
                <div className="min-w-0">
                  <div className="flex items-center gap-2">
                    <Badge variant={step.status === 'success' ? 'success' : step.status === 'failed' ? 'error' : step.status === 'paused' || step.status === 'cancelled' ? 'warning' : 'default'}>
                      {designerStepStatusText(step.status)}
                    </Badge>
                    <span className="text-xs text-[var(--color-text-muted)]">{step.durationMs}ms</span>
                  </div>
                  <button
                    type="button"
                    className="mt-2 block max-w-full truncate text-left text-sm font-medium text-[var(--color-accent)] hover:underline"
                    onClick={() => onSelectNode(step.nodeId)}
                    title="回到画布定位节点"
                  >
                    {step.nodeLabel || step.nodeId}
                  </button>
                  <div className="mt-1 truncate font-mono text-[11px] text-[var(--color-text-muted)]">{step.nodeType}</div>
                  <FrameAwareStepSummary step={step} />
                  <StepOutputInsight step={step} />
                  {step.pageUrl ? <div className="mt-1 line-clamp-2 text-[11px] text-[var(--color-text-muted)]">{step.pageUrl}</div> : null}
                </div>
                <LogJsonBlock title="输出" value={step.output || {}} />
                <div className="min-w-0 space-y-2">
                  {step.error ? (
                    <div className="rounded-md border border-[var(--color-error)]/30 bg-[var(--color-error)]/10 px-3 py-2 text-xs text-[var(--color-error)]">
                      {step.error}
                    </div>
                  ) : null}
                  {repair ? (
                    <div className="rounded-md border border-[var(--color-warning)]/30 bg-[var(--color-warning)]/10 px-3 py-2">
                      <div className="flex flex-wrap items-center justify-between gap-2">
                        <div className="min-w-0">
                          <div className="text-xs font-medium text-[var(--color-text-primary)]">选择器需要修复</div>
                          <div className="mt-1 truncate font-mono text-[11px] text-[var(--color-text-muted)]" title={repair.selector}>
                            {repair.findBy} / {repair.selectorKey}: {repair.selector}
                          </div>
                        </div>
                        <Button size="sm" variant="secondary" onClick={() => onRepairSelector(step)}>
                          <MousePointer2 className="h-3.5 w-3.5" />
                          修复选择器
                        </Button>
                      </div>
                    </div>
                  ) : null}
                  <LogJsonBlock title="输入" value={step.input || {}} compact />
                </div>
              </div>
            )
          })}
        </div>
      </div>
    </div>
  )
}

function DesignerRunHistoryList({
  history,
  loading,
  activeRunId,
  actionBusy,
  statusFilter,
  keyword,
  before,
  onOpenRun,
  onRefresh,
  onStatusChange,
  onKeywordChange,
  onBeforeChange,
  onApplyFilter,
  onPrune,
}: {
  history: ProtoRpaDesignerRunHistoryItem[]
  loading: boolean
  activeRunId: string
  actionBusy: string
  statusFilter: ProtoRpaDesignerRunStatus | 'all'
  keyword: string
  before: string
  onOpenRun: (runId: string) => void
  onRefresh: () => void
  onStatusChange: (status: ProtoRpaDesignerRunStatus | 'all') => void
  onKeywordChange: (keyword: string) => void
  onBeforeChange: (before: string) => void
  onApplyFilter: () => void
  onPrune: (filter?: ProtoRpaDesignerRunPruneFilter) => void
}) {
  function pruneByCondition() {
    const effectiveBefore = localDateTimeInputToISOString(before)
    const effectiveKeyword = keyword.trim()
    if (statusFilter === 'all' && !effectiveBefore && !effectiveKeyword) {
      toast.warning('请先选择状态、时间或搜索日志，再按条件删除；清空全部请点击清空日志。')
      return
    }
    onPrune({ status: statusFilter, before: effectiveBefore, keyword: effectiveKeyword })
  }

  function clearAllLogs() {
    onPrune()
  }

  return (
    <div className="rounded-lg border border-[var(--color-border-muted)]">
      <div className="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--color-border-muted)] px-4 py-3">
        <div>
          <div className="text-sm font-semibold text-[var(--color-text-primary)]">运行历史</div>
          <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">{history.length} 条 Designer 试运行记录 / 清空与按条件删除不受设置保留数量限制</div>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Select
            className="w-28"
            value={statusFilter}
            onChange={event => onStatusChange(event.target.value as ProtoRpaDesignerRunStatus | 'all')}
            options={designerRunHistoryStatusOptions}
          />
          <Input
            className="w-52"
            type="datetime-local"
            value={before}
            onChange={event => onBeforeChange(event.target.value)}
            title="筛选早于此时间的日志"
          />
          <div className="relative w-52 max-w-full">
            <Search className="pointer-events-none absolute left-3 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-[var(--color-text-muted)]" />
            <Input
              className="pl-8"
              placeholder="搜索日志"
              value={keyword}
              onChange={event => onKeywordChange(event.target.value)}
              onKeyDown={event => {
                if (event.key === 'Enter') onApplyFilter()
              }}
            />
          </div>
          <Button size="sm" variant="secondary" onClick={onApplyFilter} loading={loading}>
            {!loading ? <Search className="h-3.5 w-3.5" /> : null}
            筛选
          </Button>
          <Button size="sm" variant="secondary" onClick={onRefresh} loading={loading}>
            {!loading ? <RefreshCw className="h-3.5 w-3.5" /> : null}
            刷新
          </Button>
          <Button size="sm" variant="secondary" onClick={pruneByCondition} loading={actionBusy === 'run-history:advanced-prune'}>
            {actionBusy !== 'run-history:advanced-prune' ? <Trash2 className="h-3.5 w-3.5" /> : null}
            按条件删除
          </Button>
          <Button size="sm" variant="danger" onClick={clearAllLogs} loading={actionBusy === 'run-history:prune'} title="彻底删除当前工作流全部运行日志">
            {actionBusy !== 'run-history:prune' ? <Trash2 className="h-3.5 w-3.5" /> : null}
            清空日志
          </Button>
        </div>
      </div>
      {history.length === 0 ? (
        <div className="px-4 py-6">
          <EmptyDashboardState icon={<History className="h-5 w-5" />} title="暂无历史记录" description="运行 workflow 后会自动保存 Designer run 和 step log。" />
        </div>
      ) : (
        <div className="divide-y divide-[var(--color-border-muted)]">
          {history.map(item => {
            const active = item.runId === activeRunId
            return (
              <div
                key={item.runId}
                className={['flex flex-wrap items-center gap-3 px-4 py-3', active ? 'bg-[var(--color-accent)]/5' : ''].join(' ')}
                onDoubleClick={() => onOpenRun(item.runId)}
              >
                <div className="min-w-[160px] flex-1">
                  <div className="flex items-center gap-2">
                    <Badge variant={item.status === 'success' ? 'success' : item.status === 'failed' ? 'error' : item.status === 'paused' || item.status === 'cancelled' ? 'warning' : 'info'}>
                      {designerRunStatusText(item.status)}
                    </Badge>
                    <span className="font-mono text-[11px] text-[var(--color-text-muted)]">{item.runMode}</span>
                  </div>
                  <div className="mt-1 truncate font-mono text-xs text-[var(--color-text-secondary)]">{item.runId}</div>
                </div>
                <div className="min-w-[140px] text-xs text-[var(--color-text-muted)]">
                  <div>{formatDesignerDateTime(item.endedAt || item.startedAt || item.createdAt)}</div>
                  <div className="mt-1">{item.stepCount} steps / {item.durationMs}ms</div>
                </div>
                <Button size="sm" variant={active ? 'secondary' : 'ghost'} onClick={() => onOpenRun(item.runId)} loading={actionBusy === `history:${item.runId}`} title="查看这次运行的步骤日志">
                  {actionBusy !== `history:${item.runId}` ? <Eye className="h-3.5 w-3.5" /> : null}
                  查看日志
                </Button>
              </div>
            )
          })}
        </div>
      )}
    </div>
  )
}

function FrameAwareStepSummary({ step }: { step: ProtoRpaDesignerStepLog }) {
  const meta = recordFromUnknown(step.output?.frameAware)
  if (Object.keys(meta).length === 0) return null

  const targetUrl = stringFromUnknown(meta.targetUrl)
  const requestedTargetUrl = stringFromUnknown(meta.requestedTargetUrl)
  const targetId = stringFromUnknown(meta.targetId)
  const requestedTargetId = stringFromUnknown(meta.requestedTargetId)
  const targetType = stringFromUnknown(meta.targetType) || 'page'
  const matched = stringFromUnknown(meta.targetMatched) || 'current'
  const frameDepth = numberFromUnknown(meta.framePathDepth, 0)
  const shadowDepth = numberFromUnknown(meta.shadowPathDepth, 0)
  const lookupError = stringFromUnknown(meta.targetLookupError)
  const urlCandidates = arrayFromUnknown(meta.targetUrlCandidates).map(stringFromUnknown).filter(Boolean)
  const selectorFallback = recordFromUnknown(meta.selectorFallback)
  const selectorFallbackUsed = configToBool(selectorFallback.used)
  const showContext = configToBool(meta.frameAware) || matched !== 'current' || frameDepth > 0 || shadowDepth > 0 || requestedTargetId || requestedTargetUrl || selectorFallbackUsed
  if (!showContext) return null

  const targetLine = targetUrl || targetId || '当前页面'
  const requestedLine = requestedTargetUrl || requestedTargetId || ''
  const fallbackSelector = stringFromUnknown(selectorFallback.selector)
  const fallbackOriginal = stringFromUnknown(selectorFallback.originalSelector)
  const fallbackSource = stringFromUnknown(selectorFallback.source)
  const fallbackIndex = numberFromUnknown(selectorFallback.candidateIndex, -1)
  const fallbackLabel = stringFromUnknown(selectorFallback.candidateLabel)

  return (
    <div className="mt-2 rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] px-2 py-1.5 text-[11px] leading-5">
      <div className="flex flex-wrap items-center gap-1.5">
        <Badge variant={frameAwareMatchedBadgeVariant(matched)} size="sm">{frameAwareMatchedText(matched)}</Badge>
        <span className="truncate text-[var(--color-text-secondary)]">{targetType}</span>
      </div>
      <div className="mt-1 truncate font-mono text-[var(--color-text-muted)]" title={targetLine}>
        {targetLine}
      </div>
      {requestedLine && requestedLine !== targetLine ? (
        <div className="truncate text-[var(--color-text-muted)]" title={requestedLine}>
          请求：{requestedLine}
        </div>
      ) : null}
      {frameDepth > 0 || shadowDepth > 0 ? (
        <div className="text-[var(--color-text-muted)]">
          Frame {frameDepth} / Shadow {shadowDepth}
        </div>
      ) : null}
      {urlCandidates.length > 1 ? (
        <div className="truncate text-[var(--color-text-muted)]" title={urlCandidates.join('\n')}>
          URL 候选 {urlCandidates.length} 个
        </div>
      ) : null}
      {selectorFallbackUsed ? (
        <div className="mt-1 rounded border border-[var(--color-warning)]/30 bg-[var(--color-warning)]/10 px-2 py-1 text-[var(--color-text-secondary)]">
          <div className="flex flex-wrap items-center gap-1.5">
            <Badge variant="warning" size="sm">选择器兜底</Badge>
            <span className="truncate">{fallbackSource || 'candidate'}{fallbackIndex >= 0 ? ` #${fallbackIndex}` : ''}{fallbackLabel ? ` / ${fallbackLabel}` : ''}</span>
          </div>
          <div className="mt-1 truncate font-mono text-[var(--color-text-muted)]" title={fallbackSelector}>
            {fallbackSelector || '-'}
          </div>
          {fallbackOriginal && fallbackOriginal !== fallbackSelector ? (
            <div className="truncate font-mono text-[var(--color-text-muted)]" title={fallbackOriginal}>
              原：{fallbackOriginal}
            </div>
          ) : null}
        </div>
      ) : null}
      {lookupError ? (
        <div className="truncate text-[var(--color-error)]" title={lookupError}>
          Target 查询失败
        </div>
      ) : null}
    </div>
  )
}

function StepOutputInsight({ step }: { step: ProtoRpaDesignerStepLog }) {
  const items = designerStepOutputInsightItems(step)
  if (items.length === 0) return null

  return (
    <div className="mt-2 rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] px-2 py-1.5 text-[11px] leading-5">
      <div className="mb-1 flex items-center gap-1.5 text-[var(--color-text-muted)]">
        <SlidersHorizontal className="h-3.5 w-3.5" />
        运行摘要
      </div>
      <div className="space-y-1">
        {items.map((item, index) => (
          <div key={`${item.label}-${index}`} className="flex min-w-0 items-center gap-1.5">
            {item.badge ? <Badge variant={item.badge} size="sm">{item.label}</Badge> : <span className="shrink-0 text-[var(--color-text-muted)]">{item.label}</span>}
            <span className="min-w-0 truncate text-[var(--color-text-secondary)]" title={item.value}>{item.value}</span>
          </div>
        ))}
      </div>
    </div>
  )
}

function designerStepOutputInsightItems(step: ProtoRpaDesignerStepLog): Array<{ label: string; value: string; badge?: 'default' | 'success' | 'error' | 'warning' | 'info' }> {
  const output = recordFromUnknown(step.output)
  const input = recordFromUnknown(step.input)
  const config = recordFromUnknown(input.config)
  const items: Array<{ label: string; value: string; badge?: 'default' | 'success' | 'error' | 'warning' | 'info' }> = []
  if (step.nodeType === 'element-scroll' || output.stopReason !== undefined || output.iterations !== undefined || output.linkedMode !== undefined) {
    const strategy = designerScrollStrategyText(stringFromUnknown(output.strategy))
    const iterations = numberFromUnknown(output.iterations, -1)
    const reachedEnd = configToBool(output.reachedEnd)
    const hasMoreScroll = configToBool(output.hasMoreScroll)
    const timedOut = configToBool(output.timedOut)
    const stopReason = stringFromUnknown(output.stopReason)
    const stopText = designerScrollStopReasonText(stopReason, { reachedEnd, timedOut, hasMoreScroll })
    const scrollParts = [
      strategy,
      iterations >= 0 ? `${iterations} 次` : '',
      `后续${hasMoreScroll ? '仍可滚动' : '已无更多滚动'}`,
    ].filter(Boolean)
    items.push({ label: '滚动', value: scrollParts.join(' / '), badge: hasMoreScroll ? 'info' : 'default' })
    if (stopText) {
      items.push({ label: '停止原因', value: stopText, badge: timedOut ? 'warning' : stopReason === 'max-steps' ? 'info' : 'success' })
    }
    const maxIdle = numberFromUnknown(output.maxIdle, -1)
    const maxSteps = numberFromUnknown(output.maxSteps, -1)
    const timeoutMs = numberFromUnknown(output.timeoutMs, -1)
    const limitParts = [
      maxIdle >= 0 ? `空转 ${maxIdle === 0 ? '不限制' : `${maxIdle} 次`}` : '',
      maxSteps >= 0 ? `步数 ${maxSteps === 0 ? '不限制' : `${maxSteps} 次`}` : '',
      timeoutMs >= 0 ? `超时 ${timeoutMs === 0 ? '不限制' : `${timeoutMs}ms`}` : '',
    ].filter(Boolean)
    if (limitParts.length > 0) items.push({ label: '限制', value: limitParts.join(' / ') })
  }

  const linkedClick = recordFromUnknown(output.linkedClickTargets)
  if (Object.keys(linkedClick).length > 0 || output.clickTargetCount !== undefined || output.newClickTargets !== undefined) {
    const poolId = stringFromUnknown(linkedClick.poolId || output.clickTargetPoolId)
    const total = numberFromUnknown(linkedClick.targetCount ?? output.clickTargetCount, 0)
    const added = numberFromUnknown(linkedClick.newTargetCount ?? output.newClickTargets, 0)
    const duplicate = numberFromUnknown(linkedClick.duplicateCount ?? output.duplicateClickTargets, 0)
    items.push({
      label: '对象池',
      value: `${poolId || '默认池'} / 总数 ${total} / 新增 ${added} / 重复 ${duplicate}`,
      badge: added > 0 ? 'success' : 'default',
    })
  }

  const linkedGetContent = recordFromUnknown(output.linkedGetContent)
  if (stringFromUnknown(linkedGetContent.mode) === 'list') {
    items.push({
      label: '列表采集',
      value: `行数 ${numberFromUnknown(linkedGetContent.count ?? output.count, 0)} / 采集 ${numberFromUnknown(output.captureCount, 0)} 次`,
      badge: numberFromUnknown(linkedGetContent.count ?? output.count, 0) > 0 ? 'success' : 'default',
    })
  } else if (stringFromUnknown(linkedGetContent.mode) === 'text') {
    items.push({
      label: '内容采集',
      value: `文本 ${numberFromUnknown(linkedGetContent.count ?? output.count, 0)} 条 / 采集 ${numberFromUnknown(output.captureCount, 0)} 次`,
      badge: numberFromUnknown(linkedGetContent.count ?? output.count, 0) > 0 ? 'success' : 'default',
    })
  }

  const outputMode = stringFromUnknown(output.mode)
  if (outputMode === 'loop-targets' || (step.nodeType === 'event-click' && output.poolId !== undefined && output.index !== undefined && output.count !== undefined)) {
    const poolId = designerInsightValueText(output.poolId) || '默认池'
    const count = numberFromUnknown(output.count, 0)
    const index = numberFromUnknown(output.index, 0)
    const poolDone = configToBool(output.poolDone) || configToBool(output.completed)
    const itemId = designerInsightValueText(output.itemId) || designerInsightValueText(recordFromUnknown(output.currentTarget).itemId)
    const progressText = poolDone ? `已完成 ${count}/${count}` : `当前 ${Math.min(Math.max(index, 0), Math.max(count, index))}/${count}`
    items.push({
      label: '详情对象',
      value: `${poolId} / ${progressText}${itemId ? ` / itemId ${itemId}` : ''}`,
      badge: poolDone ? 'info' : 'success',
    })

    const detailUrl = designerInsightValueText(output.detailUrl) || designerInsightValueText(output.href) || designerInsightValueText(recordFromUnknown(output.currentTarget).detailUrl) || designerInsightValueText(recordFromUnknown(output.currentTarget).href)
    if (detailUrl) items.push({ label: '详情页', value: detailUrl })

    const branch = stringFromUnknown(output.branch)
    const branchLabel = designerInsightValueText(output.branchLabel)
    if (branch || branchLabel) {
      items.push({
        label: '分支',
        value: `${designerControlBranchText(branch)}${branchLabel ? ` / ${branchLabel}` : ''}`,
        badge: branch === 'false' ? 'info' : 'success',
      })
    }

    const poolStatsText = designerPoolStatsText(output.poolStats)
    if (poolStatsText) items.push({ label: '对象池状态', value: poolStatsText })

    const skippedCount = numberFromUnknown(output.skippedCount, 0)
    const attempts = numberFromUnknown(output.attempts, 0)
    const failureParts = [
      attempts > 0 ? `尝试 ${attempts} 次` : '',
      skippedCount > 0 ? `跳过 ${skippedCount} 个` : '',
      `策略 ${designerClickFailureStrategyText(config)}`,
    ].filter(Boolean)
    if (failureParts.length > 0 && (attempts > 1 || skippedCount > 0 || stringFromUnknown(config.failureStrategy))) {
      items.push({ label: '失败处理', value: failureParts.join(' / '), badge: skippedCount > 0 ? 'warning' : 'default' })
    }
  }

  const skus = arrayFromUnknown(output.skus).length > 0 ? arrayFromUnknown(output.skus) : arrayFromUnknown(output.rows)
  if (step.nodeType === 'get-text' && (stringFromUnknown(output.captureMode) === 'dynamic' || skus.length > 0)) {
    const skuSummary = designerSkuInsightSummary(skus)
    items.push({
      label: 'SKU 组合',
      value: `${skuSummary.rowCount} 组 / 禁用 ${skuSummary.disabledCount}${skuSummary.fieldText ? ` / 字段 ${skuSummary.fieldText}` : ''}`,
      badge: skuSummary.rowCount > 0 ? 'success' : 'default',
    })
    if (skuSummary.sampleText) items.push({ label: 'SKU 示例', value: skuSummary.sampleText })
    const missingRequiredText = designerMissingRequiredFieldsText(output)
    if (missingRequiredText) items.push({ label: '必填缺失', value: missingRequiredText, badge: 'warning' })
  }

  const detailResult = recordFromUnknown(output.detailResult)
  if (Object.keys(detailResult).length > 0) {
    const detailSummary = designerDetailResultInsightSummary(detailResult)
    if (detailSummary) items.push({ label: '详情结果', value: detailSummary, badge: 'success' })
  }
  const detailResultCount = numberFromUnknown(output.detailResultCount, -1)
  if (detailResultCount >= 0) {
    items.push({ label: '详情结果总数', value: `${detailResultCount} 条`, badge: detailResultCount > 0 ? 'success' : 'default' })
  }

  if (step.error && items.length > 0) {
    items.push({ label: '错误原因', value: step.error, badge: 'error' })
  }

  return items
}

function designerInsightValueText(value: unknown): string {
  if (typeof value === 'string') return value.trim()
  if (typeof value === 'number' || typeof value === 'boolean') return String(value)
  return ''
}

function designerControlBranchText(value: string): string {
  switch (value) {
    case 'true':
      return '真分支'
    case 'false':
      return '假分支'
    default:
      return value || '未标记'
  }
}

function designerClickFailureStrategyText(config: Record<string, unknown>): string {
  const value = stringFromUnknown(config.failureStrategy || config.onFailure || config.failedAction)
  switch (value) {
    case 'skip':
    case 'skip-and-continue':
    case 'continue':
      return '跳过并继续'
    case 'stop':
    case 'stop-on-failure':
      return '失败停止'
    default:
      return '失败停止'
  }
}

function designerPoolStatsText(value: unknown): string {
  const stats = recordFromUnknown(value)
  if (Object.keys(stats).length === 0) return ''
  const total = numberFromUnknown(stats.total, -1)
  const pending = numberFromUnknown(stats.pending, -1)
  const running = numberFromUnknown(stats.running, -1)
  const done = numberFromUnknown(stats.done, -1)
  const failed = numberFromUnknown(stats.failed, -1)
  const skipped = numberFromUnknown(stats.skipped, -1)
  return [
    total >= 0 ? `总 ${total}` : '',
    pending >= 0 ? `待 ${pending}` : '',
    running >= 0 ? `运行 ${running}` : '',
    done >= 0 ? `完成 ${done}` : '',
    failed >= 0 ? `失败 ${failed}` : '',
    skipped >= 0 ? `跳过 ${skipped}` : '',
  ].filter(Boolean).join(' / ')
}

function designerSkuInsightSummary(rowsValue: unknown[]): { rowCount: number; disabledCount: number; fieldText: string; sampleText: string } {
  const metadataKeys = new Set(['itemId', 'skuId', 'detailUrl', 'href', 'sourceUrl', 'sourceTargetId', 'detailTargetId', 'selector', 'targetSelector', 'normalizedUrl', 'text', 'title'])
  const fieldKeys: string[] = []
  const seen = new Set<string>()
  let disabledCount = 0
  let sample: Record<string, unknown> = {}
  rowsValue.forEach(rowValue => {
    const row = recordFromUnknown(rowValue)
    if (configToBool(row.disabled)) disabledCount += 1
    if (Object.keys(sample).length === 0 && !configToBool(row.disabled)) sample = row
    Object.keys(row).forEach(key => {
      if (metadataKeys.has(key) || seen.has(key)) return
      seen.add(key)
      fieldKeys.push(key)
    })
  })
  if (Object.keys(sample).length === 0 && rowsValue.length > 0) sample = recordFromUnknown(rowsValue[0])
  const sampleText = fieldKeys
    .slice(0, 4)
    .map(key => {
      const value = designerInsightValueText(sample[key])
      return value ? `${key}=${value}` : ''
    })
    .filter(Boolean)
    .join(' / ')
  return {
    rowCount: rowsValue.length,
    disabledCount,
    fieldText: fieldKeys.slice(0, 6).join('、'),
    sampleText,
  }
}

function designerMissingRequiredFieldsText(output: Record<string, unknown>): string {
  const direct = arrayFromUnknown(output.missingRequiredFields).map(item => designerInsightValueText(item)).filter(Boolean)
  const fromRows = arrayFromUnknown(output.rows)
    .flatMap(row => arrayFromUnknown(recordFromUnknown(row).__missingFields))
    .map(item => designerInsightValueText(item))
    .filter(Boolean)
  const fromLogs = arrayFromUnknown(output.comboLogs)
    .flatMap(log => arrayFromUnknown(recordFromUnknown(log).missingFields))
    .map(item => designerInsightValueText(item))
    .filter(Boolean)
  return uniqueTextValues([...direct, ...fromRows, ...fromLogs]).slice(0, 8).join('、')
}

function designerDetailResultInsightSummary(value: Record<string, unknown>): string {
  const target = recordFromUnknown(value.target)
  const details = recordFromUnknown(value.details)
  const skus = arrayFromUnknown(value.skus)
  const itemId = designerInsightValueText(value.itemId) || designerInsightValueText(target.itemId) || designerInsightValueText(details.itemId)
  const title = designerInsightValueText(value.title) || designerInsightValueText(details.title) || designerInsightValueText(details.productName) || designerInsightValueText(details['商品名'])
  const shop = designerInsightValueText(value.shopName) || designerInsightValueText(details.shopName) || designerInsightValueText(details['店铺名'])
  const detailUrl = designerInsightValueText(value.detailUrl) || designerInsightValueText(target.detailUrl) || designerInsightValueText(target.href)
  return [
    itemId ? `itemId ${itemId}` : '',
    title ? `商品 ${title}` : '',
    shop ? `店铺 ${shop}` : '',
    `SKU ${skus.length}`,
    detailUrl ? `URL ${detailUrl}` : '',
  ].filter(Boolean).join(' / ')
}

function designerScrollStrategyText(value: string): string {
  switch (value) {
    case 'continuous':
      return '持续滚动'
    case 'controlled':
      return '受控制流控制'
    case 'single':
      return '单次滚动'
    default:
      return value || '滚动'
  }
}

function designerScrollStopReasonText(value: string, state: { reachedEnd: boolean; timedOut: boolean; hasMoreScroll: boolean }): string {
  switch (value) {
    case 'timeout':
      return '达到保护超时'
    case 'stable-boundary':
      return '连续空转且已到滚动边界'
    case 'max-steps':
      return '达到最大滚动步数'
    default:
      if (state.timedOut) return '达到保护超时'
      if (!state.hasMoreScroll && state.reachedEnd) return '已到滚动边界'
      return value || ''
  }
}

function designerStepOutputInsightText(step: ProtoRpaDesignerStepLog): string {
  const items = designerStepOutputInsightItems(step)
  return items.map(item => `${item.label}: ${item.value}`).join('；')
}

function frameAwareMatchedText(value: string): string {
  switch (value) {
    case 'current-target-id':
      return '当前 targetId'
    case 'current-target-url':
      return '当前 URL'
    case 'target-id':
      return '命中 targetId'
    case 'target-url':
      return 'URL 兜底'
    case 'not-found':
      return '未命中'
    case 'current':
      return '当前页面'
    default:
      return value || '当前页面'
  }
}

function frameAwareMatchedBadgeVariant(value: string): 'default' | 'success' | 'error' | 'warning' | 'info' {
  switch (value) {
    case 'target-id':
    case 'target-url':
    case 'current-target-id':
    case 'current-target-url':
      return 'success'
    case 'not-found':
      return 'warning'
    case 'current':
      return 'default'
    default:
      return 'info'
  }
}

function LogJsonBlock({
  title,
  value,
  compact,
}: {
  title: string
  value: unknown
  compact?: boolean
}) {
  return (
    <div className="min-w-0 rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] px-3 py-2">
      <div className="mb-1 text-[11px] font-medium text-[var(--color-text-muted)]">{title}</div>
      <pre className={['overflow-auto whitespace-pre-wrap break-words font-mono text-[11px] leading-5 text-[var(--color-text-secondary)]', compact ? 'max-h-28' : 'max-h-44'].join(' ')}>
        {formatLogJson(value)}
      </pre>
    </div>
  )
}

function SettingsPanel({
  workflowId,
  profileOptions,
  onSettingsChange,
}: {
  workflowId: string
  profileOptions: Array<{ value: string; label: string }>
  onSettingsChange: (settings: DesignerSettingsForm) => void
}) {
  const [record, setRecord] = useState<ProtoRpaDesignerSettings | null>(null)
  const [settings, setSettings] = useState<DesignerSettingsForm>(designerSettingsDefaults)
  const [loading, setLoading] = useState(false)
  const [saving, setSaving] = useState(false)

  const defaultProfileOptions = useMemo(() => [
    { value: '', label: '不指定默认实例' },
    ...profileOptions.filter(option => option.value && option.value !== defaultRunProfileOptionValue),
  ], [profileOptions])

  useEffect(() => {
    if (!workflowId) {
      setRecord(null)
      setSettings(designerSettingsDefaults)
      return
    }
    let cancelled = false
    async function loadSettings() {
      setLoading(true)
      try {
        const next = await getRpaDesignerSettings(workflowId)
        if (cancelled) return
        const normalized = normalizeDesignerSettingsForm(next.settings)
        setRecord(next)
        setSettings(normalized)
        onSettingsChange(normalized)
      } catch (error) {
        if (!cancelled) toast.error(errorToMessage(error, '加载 Designer 设置失败'))
      } finally {
        if (!cancelled) setLoading(false)
      }
    }
    void loadSettings()
    return () => {
      cancelled = true
    }
  }, [workflowId])

  function updateSetting<K extends keyof DesignerSettingsForm>(key: K, value: DesignerSettingsForm[K]) {
    setSettings(current => ({ ...current, [key]: value }))
  }

  async function chooseDownloadDirectory() {
    try {
      const result = await chooseRpaDesignerExportDirectory()
      if (!result.cancelled && result.path) {
        updateSetting('downloadDirectory', result.path)
      }
    } catch (error) {
      toast.error(errorToMessage(error, '选择下载保存目录失败'))
    }
  }

  async function saveSettings() {
    if (!workflowId) return
    if (settings.downloadSaveMode === 'user-directory' && !settings.downloadDirectory.trim()) {
      toast.error('请选择下载保存目录')
      return
    }
    setSaving(true)
    try {
      const saved = await saveRpaDesignerSettings(workflowId, settings)
      const normalized = normalizeDesignerSettingsForm(saved.settings)
      setRecord(saved)
      setSettings(normalized)
      onSettingsChange(normalized)
      toast.success('Designer 设置已保存')
    } catch (error) {
      toast.error(errorToMessage(error, '保存 Designer 设置失败'))
    } finally {
      setSaving(false)
    }
  }

  if (!workflowId) {
    return <EmptyDashboardState icon={<Settings className="h-5 w-5" />} title="请选择工作流" description="打开一个工作流后，可保存该流程的运行器和存储策略。" />
  }

  return (
    <div className="space-y-4">
      <div className="grid gap-3 md:grid-cols-4">
        <SettingLine label="Designer Runtime" value="lemon-rpa-designer-runtime" />
        <SettingLine label="Runner" value="Trace Browser CDP" />
        <SettingLine label="Workflow Schema" value="nodes / edges / block config" />
        <SettingLine label="更新时间" value={record?.updatedAt ? formatDesignerDateTime(record.updatedAt) : '未保存'} />
      </div>

      <div className="rounded-lg border border-[var(--color-border-muted)]">
        <div className="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--color-border-muted)] px-4 py-3">
          <div>
            <div className="text-sm font-semibold text-[var(--color-text-primary)]">运行器设置</div>
            <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">这些设置会影响当前工作流的 Designer 试运行。</div>
          </div>
          <Button size="sm" onClick={saveSettings} loading={saving || loading}>
            {saving || loading ? null : <Save className="h-3.5 w-3.5" />}
            保存设置
          </Button>
        </div>

        <div className="grid gap-4 p-4 lg:grid-cols-2">
          <FormItem label="默认运行实例">
            <SearchableSelect value={settings.defaultProfileId} onChange={value => updateSetting('defaultProfileId', value)} options={defaultProfileOptions} searchPlaceholder="搜索默认实例" />
          </FormItem>
          <FormItem label="运行超时（毫秒）">
            <Input type="number" min={5000} max={1800000} step={1000} value={String(settings.runnerTimeoutMs)} onChange={event => updateSetting('runnerTimeoutMs', numberInputValue(event.target.value, designerSettingsDefaults.runnerTimeoutMs))} />
          </FormItem>
          <FormItem label="变量恢复策略">
            <Select value={settings.variableRestoreMode} onChange={event => updateSetting('variableRestoreMode', event.target.value)} options={variableRestoreOptions} />
          </FormItem>
          <FormItem label="截图保存策略">
            <Select value={settings.screenshotSaveMode} onChange={event => updateSetting('screenshotSaveMode', event.target.value)} options={screenshotSaveModeOptions} />
          </FormItem>
          <FormItem label="下载保存策略">
            <Select value={settings.downloadSaveMode} onChange={event => updateSetting('downloadSaveMode', event.target.value)} options={downloadSaveModeOptions} />
          </FormItem>
          {settings.downloadSaveMode === 'user-directory' ? (
            <FormItem label="下载保存目录" hint="export-data 未指定导出文件夹时使用" className="lg:col-span-2">
              <div className="grid gap-2 md:grid-cols-[minmax(0,1fr)_116px_72px]">
                <Input
                  value={settings.downloadDirectory}
                  placeholder="请选择用于保存导出数据的文件夹"
                  onChange={event => updateSetting('downloadDirectory', event.target.value)}
                />
                <Button type="button" size="sm" variant="secondary" className="h-9" onClick={chooseDownloadDirectory}>
                  <FolderOpen className="h-3.5 w-3.5" />
                  选择文件夹
                </Button>
                <Button type="button" size="sm" variant="ghost" className="h-9" disabled={!settings.downloadDirectory} onClick={() => updateSetting('downloadDirectory', '')}>
                  <X className="h-3.5 w-3.5" />
                  清空
                </Button>
              </div>
            </FormItem>
          ) : null}
          <FormItem label="默认导出格式">
            <Select value={settings.exportFormat} onChange={event => updateSetting('exportFormat', event.target.value)} options={dataExportOptions} />
          </FormItem>
          <FormItem label="导入冲突策略">
            <Select value={settings.importConflictMode} onChange={event => updateSetting('importConflictMode', event.target.value)} options={importConflictModeOptions} />
          </FormItem>
          <FormItem label="日志保留数量">
            <Input type="number" min={1} max={500} step={1} value={String(settings.logRetention)} onChange={event => updateSetting('logRetention', numberInputValue(event.target.value, designerSettingsDefaults.logRetention))} />
          </FormItem>
          <FormItem label="存储版本保留数量">
            <Input type="number" min={1} max={200} step={1} value={String(settings.storageVersionRetention)} onChange={event => updateSetting('storageVersionRetention', numberInputValue(event.target.value, designerSettingsDefaults.storageVersionRetention))} />
          </FormItem>
        </div>
      </div>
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

function WorkflowCleanupModal({
  workflow,
  selectedNodeCount,
  onClose,
  onDeleteWorkflow,
  onDeleteSelectedNodes,
  onResetCanvas,
}: {
  workflow: ProtoRpaWorkflow | null
  selectedNodeCount: number
  onClose: () => void
  onDeleteWorkflow: (workflow: ProtoRpaWorkflow) => void
  onDeleteSelectedNodes: () => void
  onResetCanvas: () => void
}) {
  return (
    <Modal open={Boolean(workflow)} onClose={onClose} title="清理工作流" width="520px">
      <div className="space-y-3 text-sm text-[var(--color-text-secondary)]">
        <div>
          请选择要执行的清理动作：{workflow ? <span className="font-medium text-[var(--color-text-primary)]">{workflow.name}</span> : null}
        </div>
        <div className="grid gap-2">
          <Button
            type="button"
            variant="danger"
            className="justify-start"
            onClick={() => {
              if (workflow) onDeleteWorkflow(workflow)
              onClose()
            }}
          >
            <Trash2 className="h-3.5 w-3.5" />
            删除对应工作流
          </Button>
          <Button
            type="button"
            variant="secondary"
            className="justify-start"
            disabled={selectedNodeCount === 0}
            onClick={onDeleteSelectedNodes}
          >
            <Trash2 className="h-3.5 w-3.5" />
            删除画布已勾选节点{selectedNodeCount > 0 ? `（${selectedNodeCount} 个）` : ''}
          </Button>
          <Button type="button" variant="secondary" className="justify-start" onClick={onResetCanvas}>
            <Eraser className="h-3.5 w-3.5" />
            初始化画布，只保留工作流入口触发器
          </Button>
        </div>
        <div className="text-xs text-[var(--color-text-muted)]">删除工作流会校验 RPA 任务引用；初始化和删除节点只修改当前画布草稿，保存后才会写入工作流。</div>
      </div>
    </Modal>
  )
}

function ElementSelectorPanel({
  selectedNode,
  selectorState,
  onSelectorStateChange,
  onDefinitionChange,
}: {
  selectedNode: WorkflowNode | null
  selectorState: ElementSelectorState
  onSelectorStateChange: (patch: ElementSelectorStatePatch) => void
  onDefinitionChange: DefinitionChangeHandler
}) {
  const { profiles, loading } = useBrowserSharedData(['profiles'])
  const { profileId, targetUrl, session, result, history, repair, listCapture, listCaptureHistory, autoStartRequest } = selectorState
  const [busyAction, setBusyAction] = useState<'connect' | 'start' | 'stop' | 'refresh' | null>(null)
  const [nextListModalOpen, setNextListModalOpen] = useState(false)
  const [currentListGroupName, setCurrentListGroupName] = useState('')
  const [nextListGroupName, setNextListGroupName] = useState('')
  const selectorTargets = useMemo(() => selectorWriteTargetsForNode(selectedNode), [selectedNode])
  const [selectedTargetKey, setSelectedTargetKey] = useState('')
  const handledAutoStartRequestRef = useRef('')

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
  const selectedNodeListSelector = useMemo(() => getTextNodeListSelector(selectedNode), [selectedNode])
  const selectedClickNodeListSelector = useMemo(() => clickNodeListSelector(selectedNode), [selectedNode])
  const connected = !!session?.connected
  const selectorActive = !!session?.selectorActive
  const selectorResult = selectorResultIsUsable(result) ? result : null

  useEffect(() => {
    setSelectedTargetKey(selectorTargets[0]?.key || '')
  }, [selectorTargets])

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
    onSelectorStateChange({ session: info })
    return info
  }

  const ensureSelectorSession = async () => {
    if (session?.connected && session.profileId === profileId) return session
    const info = await connectDesignerSession()
    if (!info) return null
    if (!info.connected || !info.profileId) {
      throw new Error('专用实例连接未完成，请稍后重试')
    }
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

  const handleStartSelector = async (mode: 'single' | 'list-root' | 'list-field' = 'single', listRootDraft?: SelectorListCaptureDraft) => {
    try {
      setBusyAction('start')
      const currentSession = await ensureSelectorSession()
      if (!currentSession?.profileId) return
      let fieldModeItemSelector = selectedNode?.type === 'event-click'
        ? (selectedClickNodeListSelector?.selector || '')
        : listCapture.itemSelector.trim()
      let fieldModeFindBy = selectedNode?.type === 'event-click'
        ? (selectedClickNodeListSelector?.kind || 'cssSelector')
        : listCapture.itemFindBy
      if (mode === 'list-field' && !fieldModeItemSelector) {
        if (selectedNode?.type === 'event-click' && selectedClickNodeListSelector?.kind === 'cssSelector') {
          fieldModeItemSelector = selectedClickNodeListSelector.selector
          fieldModeFindBy = selectedClickNodeListSelector.kind
        } else if (selectedNodeListSelector?.kind === 'cssSelector') {
          fieldModeItemSelector = selectedNodeListSelector.selector
          fieldModeFindBy = selectedNodeListSelector.kind
          patchListCapture({ itemSelector: selectedNodeListSelector.selector, itemFindBy: selectedNodeListSelector.kind })
        } else {
          toast.warning('请先完成列表拾取，或选择一个已填写 CSS selector 的「获取内容 / 点击元素」节点')
          return
        }
      }
      if (mode === 'list-field' && fieldModeFindBy !== 'cssSelector') {
        toast.warning('字段识别需要 CSS Selector 作为列表项选择器；XPath 可以运行采集，但不能用于页面可视化字段识别')
        return
      }
      const selectorContext = mode === 'list-field'
        ? JSON.stringify({
            itemSelector: fieldModeItemSelector,
            listId: selectedNode?.type === 'event-click' ? 'clickTargets' : (listCapture.listId.trim() || 'items'),
            fields: selectedNode?.type === 'event-click'
              ? [{ relativeSelector: stringFromUnknown(selectedNode.config.targetSelector) || 'a[href], button, [role="button"]' }]
              : listCapture.fields.map(field => ({ relativeSelector: field.relativeSelector })),
          })
        : ''
      const info = await startRpaElementSelector(currentSession.profileId, mode, selectorContext)
      onSelectorStateChange({ session: info, result: null })
      if (mode === 'list-root') {
        if (selectedNode?.type === 'event-click') {
          toast.info('点击元素列表识别已启动，请点击任意一条可重复的列表项')
        } else {
          patchListCapture(listRootDraft ? cloneSelectorListCaptureDraft(listRootDraft) : { ...createSelectorListCaptureDraft(), listId: listCapture.listId || 'items', variableName: listCapture.variableName || 'items' })
          toast.info('列表识别已启动，请点击任意一条列表项')
        }
      } else if (mode === 'list-field') {
        toast.info(selectedNode?.type === 'event-click' ? '点击目标识别已启动，请在蓝色虚线列表范围内点击可点击元素' : '字段识别已启动，请在蓝色虚线列表范围内点击字段')
      } else {
        toast.info('元素拾取已启动')
      }
    } catch (error) {
      toast.error(errorToMessage(error, '启动元素拾取失败'))
    } finally {
      setBusyAction(null)
    }
  }

  useEffect(() => {
    if (!autoStartRequest || handledAutoStartRequestRef.current === autoStartRequest.id) return
    if (!profileId) {
      toast.warning('请先选择 RPA 专用实例')
      onSelectorStateChange(current => current.autoStartRequest?.id === autoStartRequest.id ? { autoStartRequest: null } : {})
      return
    }
    if (selectorActive || busyAction) return
    handledAutoStartRequestRef.current = autoStartRequest.id
    void handleStartSelector(autoStartRequest.mode).finally(() => {
      onSelectorStateChange(current => current.autoStartRequest?.id === autoStartRequest.id ? { autoStartRequest: null } : {})
    })
  }, [autoStartRequest, busyAction, profileId, selectorActive])

  const handleStopSelector = async () => {
    const activeProfileId = session?.profileId || profileId
    if (!activeProfileId) return
    try {
      setBusyAction('stop')
      const info = await stopRpaElementSelector(activeProfileId)
      onSelectorStateChange({ session: info, result: null })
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
      onSelectorStateChange({
        result: nextResult,
        history: nextResult.picked ? appendSelectorHistory(history, nextResult) : history,
      })
      if (nextResult.picked) {
        const listMode = stringFromUnknown(nextResult.listData?.mode)
        if (listMode === 'list-root') {
          const itemSelector = stringFromUnknown(nextResult.listData?.itemSelector) || nextResult.cssSelector
          if (selectedNode?.type === 'event-click') {
            applyClickListItemToNode(itemSelector, 'cssSelector', nextResult, `已识别 ${numberFromUnknown(nextResult.listData?.itemCount, 0)} 条列表项，并写入点击元素的列表项选择器`)
          } else {
            patchListCapture({
              itemSelector,
              itemFindBy: 'cssSelector',
              itemCount: numberFromUnknown(nextResult.listData?.itemCount, 0),
              phase: 'naming',
              pendingField: null,
            })
            toast.success(`已识别 ${numberFromUnknown(nextResult.listData?.itemCount, 0)} 条列表项，请填写列表 ID`)
          }
        } else if (listMode === 'list-field') {
          if (selectedNode?.type === 'event-click') {
            applyClickTargetToNode(nextResult, `已识别 ${numberFromUnknown(nextResult.listData?.fieldCount, 0)} 个同列点击目标，并写入点击目标选择器`)
          } else {
            patchListCapture({ phase: 'field-review', pendingField: nextResult })
            toast.success(`已识别 ${numberFromUnknown(nextResult.listData?.fieldCount, 0)} 个同列字段，请确认字段配置`)
          }
        }
        if (!listMode) onSelectorStateChange({ session: session ? { ...session, selectorActive: false } : session })
        if (silent && !listMode) toast.success('已拾取页面元素')
      }
    } catch (error) {
      const message = errorToMessage(error, '获取拾取结果失败')
      if (message.includes('实例未运行') || message.includes('debug port') || message.includes('CDP')) {
        onSelectorStateChange({ session: null, result: null })
      }
      if (!silent) toast.error(message)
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

  const handleApplySelector = (kind: SelectorValueKind, overrideSelector = '') => {
    if (!selectedNode || !selectorResult) {
      toast.warning('请先选择节点并拾取元素')
      return
    }
    const target = selectorTargets.find(item => item.key === selectedTargetKey) || selectorTargets[0]
    if (!target) {
      toast.warning('当前节点没有可回填的 selector 字段')
      return
    }
    const selectorValue = overrideSelector || (kind === 'xpath' ? selectorResult.xpath : selectorResult.cssSelector)
    if (!selectorValue) {
      toast.warning(kind === 'xpath' ? '当前结果没有 XPath' : '当前结果没有 CSS Selector')
      return
    }

    onDefinitionChange(current => ({
      ...current,
      nodes: current.nodes.map(node => node.id === selectedNode.id ? {
        ...node,
        config: {
          ...node.config,
          ...selectorApplyConfigPatch(node, target, kind, selectorValue, selectorResult, repair),
        },
      } : node),
    }))
    if (repair) onSelectorStateChange({ repair: null })
    toast.success(repair ? `已修复并回填到「${selectedNode.label || blockTemplateFor(selectedNode.type).label}」` : `已回填到「${selectedNode.label || blockTemplateFor(selectedNode.type).label}」`)
  }

  function clickCollectBasePatch(node: WorkflowNode): WorkflowNodeConfig {
    const waitSelectorTimeout = numberFromUnknown(node.config.waitSelectorTimeout, 15000)
    return {
      clickMode: 'collect-targets',
      poolId: stringFromUnknown(node.config.poolId) || 'clickTargets',
      waitForSelector: true,
      waitSelectorTimeout: waitSelectorTimeout > 0 ? waitSelectorTimeout : 15000,
    }
  }

  function applyClickSelectorPatch(target: SelectorWriteTarget, kind: SelectorValueKind, selectorValue: string, sourceResult: ProtoRpaElementSelectorResult, successMessage: string) {
    if (!selectedNode || selectedNode.type !== 'event-click') {
      toast.warning('请先选择一个「点击元素」节点')
      return
    }
    if (!selectorValue.trim()) {
      toast.warning('当前拾取结果没有可回填的选择器')
      return
    }
    onDefinitionChange(current => ({
      ...current,
      nodes: current.nodes.map(node => node.id === selectedNode.id ? {
        ...node,
        config: {
          ...node.config,
          ...selectorApplyConfigPatch(node, target, kind, selectorValue, sourceResult, null),
        },
      } : node),
    }))
    toast.success(successMessage)
  }

  function applyClickSingleToNode() {
    if (!selectorResult || !selectedNode || selectedNode.type !== 'event-click') {
      toast.warning('请先选择点击元素节点并完成一次元素拾取')
      return
    }
    const selectorValue = selectorResult.cssSelector || selectorResult.xpath
    const kind: SelectorValueKind = selectorResult.cssSelector ? 'cssSelector' : 'xpath'
    applyClickSelectorPatch(
      { key: 'selector', label: '单个点击选择器', findByKey: 'findBy', patch: { clickMode: 'single', waitForSelector: true } },
      kind,
      selectorValue,
      selectorResult,
      '已写入点击元素的单个点击选择器',
    )
  }

  function applyClickListItemToNode(selectorValue: string, kind: SelectorValueKind, sourceResult: ProtoRpaElementSelectorResult, successMessage = '已写入点击元素的列表项选择器') {
    if (!selectedNode || selectedNode.type !== 'event-click') return
    applyClickSelectorPatch(
      { key: 'itemSelector', label: '列表项选择器', findByKey: 'itemFindBy', patch: clickCollectBasePatch(selectedNode) },
      kind,
      selectorValue,
      sourceResult,
      successMessage,
    )
  }

  function applyPickedAsClickListItem() {
    if (!selectorResult) {
      toast.warning('请先拾取一个列表项')
      return
    }
    const selectorValue = stringFromUnknown(selectorResult.listData?.itemSelector) || selectorResult.cssSelector || selectorResult.xpath
    const kind: SelectorValueKind = selectorValue === selectorResult.xpath ? 'xpath' : 'cssSelector'
    applyClickListItemToNode(selectorValue, kind, selectorResult)
  }

  function applyClickTargetToNode(sourceResult: ProtoRpaElementSelectorResult, successMessage = '已写入点击元素的列表点击目标选择器') {
    if (!selectedNode || selectedNode.type !== 'event-click') return
    const targetSelector = stringFromUnknown(sourceResult.listData?.relativeSelector) || sourceResult.cssSelector || sourceResult.xpath
    const kind: SelectorValueKind = targetSelector === sourceResult.xpath ? 'xpath' : 'cssSelector'
    const looksClickable = selectorResultLooksClickable(sourceResult)
    applyClickSelectorPatch(
      { key: 'targetSelector', label: '列表点击目标选择器', findByKey: 'targetFindBy', patch: clickCollectBasePatch(selectedNode) },
      kind,
      targetSelector,
      sourceResult,
      successMessage,
    )
    if (!looksClickable) toast.warning('当前元素不像标准链接或按钮；已写入选择器，运行前建议确认它可点击。')
  }

  function applyPickedAsClickTarget() {
    if (!selectorResult) {
      toast.warning('请先在列表项内拾取一个可点击元素')
      return
    }
    applyClickTargetToNode(selectorResult)
  }

  function patchListCapture(patch: Partial<SelectorListCaptureDraft> | ((current: SelectorListCaptureDraft) => Partial<SelectorListCaptureDraft>)) {
    onSelectorStateChange(current => {
      const nextPatch = typeof patch === 'function' ? patch(current.listCapture) : patch
      return { listCapture: { ...current.listCapture, ...nextPatch } }
    })
  }

  function saveDetectedListId() {
    const listId = normalizeSelectorListId(listCapture.listId)
    if (!listId) {
      toast.warning('请填写列表 ID，例如 items')
      return
    }
    patchListCapture({ listId, variableName: listCapture.variableName.trim() || listId, phase: 'fields' })
    toast.success(`列表「${listId}」已保存，请继续选择子字段`)
  }

  function confirmDetectedListField(name: string, source: SelectorListCaptureFieldSource, elementValues: string[]) {
    const pending = listCapture.pendingField
    if (!pending) return
    const fieldName = uniqueSelectorListFieldName(
      normalizeSelectorListId(name) || selectorListFieldName(pending, listCapture.fields.length),
      listCapture.fields,
    )
    const selector = pending.cssSelector
    const detectedItemSelector = stringFromUnknown(pending.listData?.itemSelector)
    const itemSelector = listCapture.itemSelector.trim() || detectedItemSelector
    const relativeSelector = stringFromUnknown(pending.listData?.relativeSelector) || deriveRelativeSelector(itemSelector, selector)
    if (!relativeSelector) {
      toast.warning('没有识别到字段相对选择器，请重新选择字段')
      return
    }
    const normalizedSource: SelectorListCaptureFieldSource = source === 'element' ? 'attribute' : source
    const normalizedElementValues = normalizedSource === 'attribute'
      ? normalizeSelectorElementValues(elementValues, pending.attributes)
      : []
    if (normalizedSource === 'attribute' && normalizedElementValues.length === 0) {
      toast.warning('请选择至少一个属性内容，例如 href、text 或完整元素对象')
      return
    }
    const primaryElementValue = normalizedElementValues[0] || ''
    const field: SelectorListCaptureFieldDraft = {
      id: makeShortID('field'),
      name: fieldName,
      dataColumn: fieldName,
      selector,
      relativeSelector,
      findBy: 'cssSelector',
      source: normalizedSource,
      attributeName: selectorElementAttributeName(primaryElementValue),
      elementValue: primaryElementValue,
      elementValues: normalizedElementValues,
      elementMultiple: normalizedElementValues.length > 1,
      attributeChildSelector: '',
      attributePreview: selectorElementValuePreviewMap(pending),
    }
    patchListCapture(current => ({
      itemSelector: current.itemSelector || itemSelector,
      fields: [...current.fields, field],
      pendingField: null,
      phase: 'fields',
    }))
    toast.success(`字段「${fieldName}」已加入列表采集`)
  }

  function usePickedAsList(kind: SelectorValueKind = 'cssSelector') {
    const selector = selectorResult
      ? (kind === 'xpath'
          ? selectorResult.xpath
          : (stringFromUnknown(selectorResult.listData?.itemSelector) || selectorResult.cssSelector))
      : ''
    if (!selector) {
      if (selectedNodeListSelector?.selector) {
        patchListCapture({ itemSelector: selectedNodeListSelector.selector, itemFindBy: selectedNodeListSelector.kind })
        toast.success(`已使用当前「获取内容」节点的 ${selectorKindText(selectedNodeListSelector.kind)} 作为列表项选择器`)
        return
      }
      toast.warning('请先点击「列表拾取」选择一条列表项，或选择一个已填写 selector 的「获取内容」节点')
      return
    }
    patchListCapture({ itemSelector: selector, itemFindBy: kind })
    toast.success('已设置列表项选择器')
  }

  function addPickedListField(kind: SelectorValueKind = 'cssSelector') {
    if (!selectorResult) {
      toast.warning('请先拾取列表里的字段元素')
      return
    }
    const selector = kind === 'xpath' ? selectorResult.xpath : selectorResult.cssSelector
    if (!selector) {
      toast.warning(kind === 'xpath' ? '当前结果没有 XPath' : '当前结果没有 CSS Selector')
      return
    }
    const fallbackName = uniqueSelectorListFieldName(selectorListFieldName(selectorResult, listCapture.fields.length), listCapture.fields)
    const field: SelectorListCaptureFieldDraft = {
      id: makeShortID('field'),
      name: fallbackName,
      dataColumn: fallbackName,
      selector,
      relativeSelector: deriveRelativeSelector(listCapture.itemSelector, selector),
      findBy: kind,
      source: 'text',
      attributeName: '',
      elementValue: '',
      elementValues: [],
      elementMultiple: false,
      attributeChildSelector: '',
      attributePreview: {},
    }
    patchListCapture(current => ({ fields: [...current.fields, field] }))
    toast.success(`已添加字段：${fallbackName}`)
  }

  function updateListField(fieldId: string, patch: Partial<SelectorListCaptureFieldDraft>) {
    patchListCapture({ fields: listCapture.fields.map(field => field.id === fieldId ? { ...field, ...patch } : field) })
  }

  function deleteListField(fieldId: string) {
    patchListCapture({ fields: listCapture.fields.filter(field => field.id !== fieldId) })
  }

  function openNextListModal() {
    const currentName = listCapture.listId.trim() || listCapture.variableName.trim() || `列表${listCaptureHistory.length + 1}`
    setCurrentListGroupName(currentName)
    setNextListGroupName(nextSelectorListGroupName(listCaptureHistory, currentName))
    setNextListModalOpen(true)
  }

  function saveCurrentListToHistory(name = listCapture.listId || listCapture.variableName || 'items') {
    if (!selectorListCaptureHasContent(listCapture)) {
      toast.warning('当前列表还没有列表项或字段，无法保存到列表拾取管理')
      return
    }
    const savedName = name.trim() || listCapture.listId || 'items'
    onSelectorStateChange(current => ({
      listCaptureHistory: upsertSelectorListGroup(current.listCaptureHistory, current.listCapture, savedName, selectedNode),
    }))
    toast.success(`已保存列表「${savedName}」`)
  }

  async function confirmConfigureNextList() {
    const nextListId = normalizeSelectorListId(nextListGroupName) || nextSelectorListGroupName(listCaptureHistory, currentListGroupName)
    const nextDraft = createSelectorListCaptureDraft(nextListId)
    const currentName = currentListGroupName.trim() || listCapture.listId || 'items'
    onSelectorStateChange(current => ({
      listCapture: cloneSelectorListCaptureDraft(nextDraft),
      result: null,
      listCaptureHistory: selectorListCaptureHasContent(current.listCapture)
        ? upsertSelectorListGroup(current.listCaptureHistory, current.listCapture, currentName, selectedNode)
        : current.listCaptureHistory,
    }))
    setNextListModalOpen(false)
    await handleStartSelector('list-root', nextDraft)
  }

  function loadSavedListGroup(groupId: string) {
    const group = listCaptureHistory.find(item => item.id === groupId)
    if (!group) return
    onSelectorStateChange({ listCapture: cloneSelectorListCaptureDraft(group.capture), result: null })
    toast.success(`已载入列表「${group.name}」，可以继续编辑或回填到当前节点`)
  }

  function renameSavedListGroup(groupId: string, name: string) {
    onSelectorStateChange(current => ({
      listCaptureHistory: current.listCaptureHistory.map(item => {
        if (item.id !== groupId) return item
        const listId = normalizeSelectorListId(name) || item.capture.listId || 'items'
        return {
          ...item,
          name,
          capture: {
            ...cloneSelectorListCaptureDraft(item.capture),
            listId,
            variableName: item.capture.variableName || listId,
          },
          updatedAt: new Date().toISOString(),
        }
      }),
    }))
  }

  function deleteSavedListGroup(groupId: string) {
    onSelectorStateChange(current => ({
      listCaptureHistory: current.listCaptureHistory.filter(item => item.id !== groupId),
    }))
    toast.success('已删除列表组')
  }

  function applyListCaptureToNode() {
    if (!selectedNode) {
      toast.warning('请先回到工作流画布，选择或新建一个「获取内容」节点后再回填列表采集')
      return
    }
    if (selectedNode.type !== 'get-text') {
      toast.warning(`当前选中的是「${selectedNode.label || blockTemplateFor(selectedNode.type).label}」，列表采集只能回填到「获取内容」节点，请切换节点后再试`)
      return
    }
    const captureConfigs = selectorListCaptureApplyConfigs(
      listCaptureHistory,
      listCapture,
      selectedNodeListSelector?.selector || '',
      selectedNodeListSelector?.kind || listCapture.itemFindBy,
    )
    if (captureConfigs.length === 0) {
      toast.warning('请先完成至少一组列表拾取，并保存一个列表字段，例如标题、价格或链接')
      return
    }
    const primaryCapture = captureConfigs[0]
    const primaryVariableName = stringFromUnknown(primaryCapture.variableName) || stringFromUnknown(primaryCapture.listId) || 'items'
    const shouldSaveData = captureConfigs.some(config => {
      const outputMode = stringFromUnknown(config.outputMode) || 'table'
      return outputMode === 'table' || outputMode === 'both'
    })
    const shouldAssignVariable = captureConfigs.some(config => {
      const outputMode = stringFromUnknown(config.outputMode) || 'table'
      return outputMode === 'variable' || outputMode === 'both'
    })
    onDefinitionChange(current => ({
      ...current,
      nodes: current.nodes.map(node => node.id === selectedNode.id ? {
        ...node,
        config: {
          ...node.config,
          selector: stringFromUnknown(primaryCapture.itemSelector),
          findBy: stringFromUnknown(primaryCapture.itemFindBy) || 'cssSelector',
          multiple: true,
          saveData: shouldSaveData,
          assignVariable: shouldAssignVariable,
          variableName: primaryVariableName,
          dataColumn: '$assignColumns',
          listCapture: primaryCapture,
          listCaptures: captureConfigs,
        },
      } : node),
    }))
    toast.success(`已回填 ${captureConfigs.length} 组列表采集到获取内容节点`)
    if (session?.selectorActive) void handleStopSelector()
  }

  const selectedTarget = selectorTargets.find(item => item.key === selectedTargetKey) || selectorTargets[0] || null

  return (
    <>
    <div className="grid gap-4 xl:grid-cols-[minmax(0,1fr)_320px]">
      <div className="space-y-4">
        <div className="grid gap-3 lg:grid-cols-[minmax(220px,280px)_minmax(260px,1fr)]">
          <FormItem label="RPA 专用实例">
            <SearchableSelect
              value={profileId}
              onChange={value => onSelectorStateChange({ profileId: value, session: null, result: null, history: [], repair: null })}
              disabled={loading.profiles || busyAction !== null}
              options={profileOptions}
              searchPlaceholder="搜索专用实例"
            />
          </FormItem>
          <FormItem label="目标页面">
            <div className="flex gap-2">
              <Input
                value={targetUrl}
                onChange={event => onSelectorStateChange({ targetUrl: event.target.value })}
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
          <Button onClick={() => void handleStartSelector('single')} loading={busyAction === 'start'} disabled={!profileId || selectorActive} title={connected ? '开始元素拾取' : '未连接时会先自动连接，再开始元素拾取'}>
            <MousePointer2 className="h-4 w-4" />
            开始拾取
          </Button>
          <Button variant="secondary" onClick={() => void handleStartSelector('list-root')} loading={busyAction === 'start'} disabled={!profileId || selectorActive} title={connected ? '开始列表拾取' : '未连接时会先自动连接，再开始列表拾取'}>
            <Table2 className="h-4 w-4" />
            列表拾取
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

        <SelectorResultPanel
          result={selectorResult}
          selectedNode={selectedNode}
          repair={repair}
          targets={selectorTargets}
          selectedTargetKey={selectedTarget?.key || ''}
          onTargetChange={setSelectedTargetKey}
          onCopy={handleCopy}
          onApplySelector={handleApplySelector}
        />

        {selectedNode?.type === 'event-click' ? (
          <SelectorClickElementPanel
            selectedNode={selectedNode}
            result={selectorResult}
            selectorActive={selectorActive}
            busy={busyAction !== null}
            onPickSingle={() => void handleStartSelector('single')}
            onPickListItem={() => void handleStartSelector('list-root')}
            onPickClickTarget={() => void handleStartSelector('list-field')}
            onUsePickedAsSingle={applyClickSingleToNode}
            onUsePickedAsListItem={applyPickedAsClickListItem}
            onUsePickedAsClickTarget={applyPickedAsClickTarget}
          />
        ) : (
          <SelectorListCapturePanel
            draft={listCapture}
            savedGroups={listCaptureHistory}
            selectedNode={selectedNode}
            onDraftChange={patchListCapture}
            onUsePickedAsList={usePickedAsList}
            onAddPickedField={addPickedListField}
            onUpdateField={updateListField}
            onDeleteField={deleteListField}
            onApplyToNode={applyListCaptureToNode}
            onSaveListId={saveDetectedListId}
            onSelectField={() => void handleStartSelector('list-field')}
            onConfirmDetectedField={confirmDetectedListField}
            onConfigureNextList={openNextListModal}
            onSaveCurrentList={saveCurrentListToHistory}
          />
        )}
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

        {selectedNode?.type === 'event-click' ? null : (
          <SelectorSavedListGroupsPanel
            groups={listCaptureHistory}
            onLoad={loadSavedListGroup}
            onRename={renameSavedListGroup}
            onDelete={deleteSavedListGroup}
          />
        )}

        <SelectorHistoryPanel
          history={history}
          onUseResult={item => onSelectorStateChange({ result: item })}
          onCopy={handleCopy}
        />
      </div>
    </div>
    <Modal
      open={nextListModalOpen}
      onClose={() => setNextListModalOpen(false)}
      title="配置下一个列表"
      width="520px"
      footer={
        <>
          <Button variant="secondary" onClick={() => setNextListModalOpen(false)}>取消</Button>
          <Button onClick={() => void confirmConfigureNextList()}>
            <MousePointer2 className="h-4 w-4" />
            保存并拾取下一组
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] px-3 py-2 text-xs leading-5 text-[var(--color-text-muted)]">
          当前列表会先保存到下方“列表拾取管理”。下一组创建后会自动启动列表拾取，请回到实例浏览器点击新的列表项。
        </div>
        <FormItem label="当前列表功能名称">
          <Input
            value={currentListGroupName}
            onChange={event => setCurrentListGroupName(event.target.value)}
            placeholder="例如 百度热搜左侧"
          />
        </FormItem>
        <FormItem label="下一组功能名称">
          <Input
            value={nextListGroupName}
            onChange={event => setNextListGroupName(event.target.value)}
            placeholder="例如 百度热搜右侧"
          />
        </FormItem>
      </div>
    </Modal>
    </>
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
  selectedNode,
  repair,
  targets,
  selectedTargetKey,
  onTargetChange,
  onCopy,
  onApplySelector,
}: {
  result: ProtoRpaElementSelectorResult | null
  selectedNode: WorkflowNode | null
  repair: SelectorRepairCandidate | null
  targets: SelectorWriteTarget[]
  selectedTargetKey: string
  onTargetChange: (key: string) => void
  onCopy: (value: string, label: string) => Promise<void>
  onApplySelector: (kind: SelectorValueKind, selector?: string) => void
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
          <div className="flex flex-wrap items-center gap-2">
            <div className="text-sm font-semibold text-[var(--color-text-primary)]">{result.tagName || 'element'}</div>
            <Badge variant={selectorStabilityBadgeVariant(selectorStabilityFromScore(result.stabilityScore))}>
              {selectorStabilityText(selectorStabilityFromScore(result.stabilityScore))} {result.stabilityScore || 0}
            </Badge>
          </div>
          <div className="mt-1 max-w-full truncate text-xs text-[var(--color-text-muted)]" title={result.pageUrl}>
            {result.pageTitle || result.pageUrl || '-'}
          </div>
          {result.targetId || result.coordinateSpace ? (
            <div className="mt-1 max-w-full truncate text-[11px] text-[var(--color-text-muted)]" title={result.targetUrl || result.pageUrl}>
              {result.targetType || 'page'} / {result.coordinateSpace || 'page-viewport'}{result.targetTitle ? ` / ${result.targetTitle}` : ''}
            </div>
          ) : null}
        </div>
        <Badge variant="success">已拾取</Badge>
      </div>

      <SelectorWriteBackPanel
        result={result}
        selectedNode={selectedNode}
        repair={repair}
        targets={targets}
        selectedTargetKey={selectedTargetKey}
        onTargetChange={onTargetChange}
        onApplySelector={onApplySelector}
      />

      <SelectorCopyLine label="CSS Selector" value={result.cssSelector} onCopy={onCopy} />
      <SelectorCopyLine label="XPath" value={result.xpath} onCopy={onCopy} />
      <SelectorPathPanel title="Frame 路径" emptyText="主页面" segments={result.framePath || []} />
      <SelectorPathPanel title="Shadow DOM 路径" emptyText="未进入 Shadow DOM" segments={result.shadowPath || []} />
      <SelectorActionPanel action={result.selectorAction || {}} />
      <SelectorCandidateList candidates={result.selectorCandidates || []} onCopy={onCopy} onApplySelector={onApplySelector} />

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

function SelectorWriteBackPanel({
  result,
  selectedNode,
  repair,
  targets,
  selectedTargetKey,
  onTargetChange,
  onApplySelector,
}: {
  result: ProtoRpaElementSelectorResult
  selectedNode: WorkflowNode | null
  repair: SelectorRepairCandidate | null
  targets: SelectorWriteTarget[]
  selectedTargetKey: string
  onTargetChange: (key: string) => void
  onApplySelector: (kind: SelectorValueKind, selector?: string) => void
}) {
  const selectedTarget = targets.find(target => target.key === selectedTargetKey) || targets[0] || null
  const targetOptions = targets.map(target => ({ value: target.key, label: target.label }))

  return (
    <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] p-3">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="min-w-0">
          <div className="text-xs font-medium text-[var(--color-text-secondary)]">回填到当前节点</div>
          <div className="mt-1 truncate text-sm font-semibold text-[var(--color-text-primary)]">
            {selectedNode ? `${selectedNode.label || blockTemplateFor(selectedNode.type).label} / ${selectedNode.type}` : '未选择节点'}
          </div>
        </div>
        {selectedNode && selectedTarget ? <Badge variant="info">{selectedTarget.label}</Badge> : <Badge variant="warning">待选择</Badge>}
      </div>

      {selectedNode && selectedTarget ? (
        <div className="mt-3 space-y-3">
          {repair ? (
            <div className="rounded-md border border-[var(--color-warning)]/30 bg-[var(--color-warning)]/10 px-3 py-2 text-xs leading-5 text-[var(--color-text-secondary)]">
              <div className="font-medium text-[var(--color-text-primary)]">正在修复失败步骤：{repair.nodeLabel || repair.nodeId}</div>
              <div className="mt-1 truncate" title={repair.selector}>原选择器：{repair.findBy} / {repair.selectorKey} / {repair.selector}</div>
            </div>
          ) : null}
          {targets.length > 1 ? (
            <FormItem label="写入字段">
              <Select value={selectedTarget.key} onChange={event => onTargetChange(event.target.value)} options={targetOptions} />
            </FormItem>
          ) : null}
          {selectedTarget.hint ? (
            <div className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] px-3 py-2 text-xs leading-5 text-[var(--color-text-muted)]">
              {selectedTarget.hint}
            </div>
          ) : null}
          <div className="grid gap-2 sm:grid-cols-2">
            <Button size="sm" variant="secondary" onClick={() => onApplySelector('cssSelector')} disabled={!result.cssSelector}>
              <MousePointer2 className="h-3.5 w-3.5" />
              回填 CSS Selector
            </Button>
            <Button size="sm" variant="secondary" onClick={() => onApplySelector('xpath')} disabled={!result.xpath}>
              <Code2 className="h-3.5 w-3.5" />
              回填 XPath
            </Button>
          </div>
          <div className="text-xs leading-5 text-[var(--color-text-muted)]">
            回填后会更新当前选择的配置字段；选择 XPath 时会同步写入对应查找方式。
          </div>
        </div>
      ) : (
        <div className="mt-3 rounded-md border border-dashed border-[var(--color-border-default)] px-3 py-3 text-xs leading-5 text-[var(--color-text-muted)]">
          请先回到工作流画布选择一个带选择器配置的节点，例如点击元素、获取内容、表单、悬停元素、上传文件、元素存在或循环元素。
        </div>
      )}
    </div>
  )
}

function SelectorClickElementPanel({
  selectedNode,
  result,
  selectorActive,
  busy,
  onPickSingle,
  onPickListItem,
  onPickClickTarget,
  onUsePickedAsSingle,
  onUsePickedAsListItem,
  onUsePickedAsClickTarget,
}: {
  selectedNode: WorkflowNode
  result: ProtoRpaElementSelectorResult | null
  selectorActive: boolean
  busy: boolean
  onPickSingle: () => void
  onPickListItem: () => void
  onPickClickTarget: () => void
  onUsePickedAsSingle: () => void
  onUsePickedAsListItem: () => void
  onUsePickedAsClickTarget: () => void
}) {
  const clickMode = configToText(selectedNode.config.clickMode || 'single') || 'single'
  const singleSelector = stringFromUnknown(selectedNode.config.selector)
  const itemSelector = stringFromUnknown(selectedNode.config.itemSelector)
  const itemFindBy = selectorCandidateKind(stringFromUnknown(selectedNode.config.itemFindBy) || 'cssSelector')
  const targetSelector = stringFromUnknown(selectedNode.config.targetSelector)
  const targetFindBy = selectorCandidateKind(stringFromUnknown(selectedNode.config.targetFindBy) || 'cssSelector')
  const canPickClickTarget = Boolean(itemSelector.trim() && itemFindBy === 'cssSelector')
  const pickedLooksClickable = result ? selectorResultLooksClickable(result) : false

  return (
    <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-primary)] p-4">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <div className="text-sm font-semibold text-[var(--color-text-primary)]">点击元素拾取配置</div>
          <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">单个点击写入主选择器；列表点击会先识别列表项，再识别列表内可点击目标。</div>
        </div>
        <Badge variant={clickMode === 'collect-targets' ? 'info' : 'default'}>{clickMode === 'collect-targets' ? '列表点击对象' : '单个点击'}</Badge>
      </div>

      <div className="mt-4 grid gap-3 lg:grid-cols-3">
        <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] p-3">
          <div className="flex items-center justify-between gap-2">
            <div className="text-xs font-medium text-[var(--color-text-secondary)]">单个点击元素</div>
            <Badge variant={singleSelector ? 'success' : 'warning'}>{singleSelector ? '已配置' : '未配置'}</Badge>
          </div>
          <Input className="mt-2" value={singleSelector} readOnly placeholder="selector" />
          <div className="mt-3 flex flex-wrap items-center gap-2">
            <Button size="sm" variant="secondary" onClick={onPickSingle} disabled={busy || selectorActive}>
              <MousePointer2 className="h-3.5 w-3.5" />
              单个点击拾取
            </Button>
            <Button size="sm" variant="ghost" onClick={onUsePickedAsSingle} disabled={!result}>
              回填当前拾取
            </Button>
          </div>
        </div>

        <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] p-3">
          <div className="flex items-center justify-between gap-2">
            <div className="text-xs font-medium text-[var(--color-text-secondary)]">列表项范围</div>
            <Badge variant={itemSelector ? 'success' : 'warning'}>{itemSelector ? selectorKindText(itemFindBy) : '未配置'}</Badge>
          </div>
          <Input className="mt-2" value={itemSelector} readOnly placeholder="列表项 selector，例如 .item-card" />
          <div className="mt-3 flex flex-wrap items-center gap-2">
            <Button size="sm" variant="secondary" onClick={onPickListItem} disabled={busy || selectorActive}>
              <Table2 className="h-3.5 w-3.5" />
              识别列表项
            </Button>
            <Button size="sm" variant="ghost" onClick={onUsePickedAsListItem} disabled={!result}>
              当前拾取作为列表项
            </Button>
          </div>
        </div>

        <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] p-3">
          <div className="flex items-center justify-between gap-2">
            <div className="text-xs font-medium text-[var(--color-text-secondary)]">列表内点击目标</div>
            <Badge variant={targetSelector ? 'success' : 'warning'}>{targetSelector ? selectorKindText(targetFindBy) : '未配置'}</Badge>
          </div>
          <Input className="mt-2" value={targetSelector} readOnly placeholder="相对 selector，例如 a[href]" />
          <div className="mt-3 flex flex-wrap items-center gap-2">
            <Button
              size="sm"
              variant="secondary"
              onClick={onPickClickTarget}
              disabled={busy || selectorActive || !canPickClickTarget}
              title={canPickClickTarget ? '在列表范围内选择可点击元素' : '请先识别 CSS 列表项范围'}
            >
              <MousePointer2 className="h-3.5 w-3.5" />
              识别点击目标
            </Button>
            <Button size="sm" variant="ghost" onClick={onUsePickedAsClickTarget} disabled={!result}>
              当前拾取作为点击目标
            </Button>
          </div>
        </div>
      </div>

      <div className="mt-3 rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] px-3 py-2 text-xs leading-5 text-[var(--color-text-muted)]">
        {result ? (
          pickedLooksClickable ? '当前拾取结果看起来是可点击元素，可回填为单个点击或列表点击目标。' : '当前拾取结果不是标准 a/button/role=button；如果页面用 div 绑定点击事件也可以回填，但建议试运行确认。'
        ) : (
          '列表点击对象运行时会采集列表项内的点击目标，写入点击对象池，再由 loop-targets 节点逐个点击详情。'
        )}
      </div>
    </div>
  )
}

function SelectorListCapturePanel({
  draft,
  savedGroups,
  selectedNode,
  onDraftChange,
  onUsePickedAsList,
  onAddPickedField,
  onUpdateField,
  onDeleteField,
  onApplyToNode,
  onSaveListId,
  onSelectField,
  onConfirmDetectedField,
  onConfigureNextList,
  onSaveCurrentList,
}: {
  draft: SelectorListCaptureDraft
  savedGroups: SelectorListCaptureSavedGroup[]
  selectedNode: WorkflowNode | null
  onDraftChange: (patch: Partial<SelectorListCaptureDraft>) => void
  onUsePickedAsList: (kind?: SelectorValueKind) => void
  onAddPickedField: (kind?: SelectorValueKind) => void
  onUpdateField: (fieldId: string, patch: Partial<SelectorListCaptureFieldDraft>) => void
  onDeleteField: (fieldId: string) => void
  onApplyToNode: () => void
  onSaveListId: () => void
  onSelectField: () => void
  onConfirmDetectedField: (name: string, source: SelectorListCaptureFieldSource, elementValues: string[]) => void
  onConfigureNextList: () => void
  onSaveCurrentList: () => void
}) {
  const [pendingName, setPendingName] = useState('')
  const [pendingSource, setPendingSource] = useState<SelectorListCaptureFieldSource>('text')
  const [pendingElementValues, setPendingElementValues] = useState<string[]>([])
  const outputOptions = [
    { value: 'table', label: '写入表格' },
    { value: 'variable', label: '写入变量' },
    { value: 'both', label: '表格 + 变量' },
  ]
  const kindOptions = [
    { value: 'cssSelector', label: 'CSS Selector' },
    { value: 'xpath', label: 'XPath' },
  ]
  const sourceOptions = [
    { value: 'text', label: '文本' },
    { value: 'attribute', label: '属性' },
  ]
  const selectedNodeListSelector = getTextNodeListSelector(selectedNode)
  const applyCaptureCount = selectorListCaptureApplyConfigs(
    savedGroups,
    draft,
    selectedNodeListSelector?.selector || '',
    selectedNodeListSelector?.kind || draft.itemFindBy,
  ).length
  const applyReady = selectedNode?.type === 'get-text' && applyCaptureCount > 0
  const pendingElementValueOptions = selectorElementValueOptions(draft.pendingField?.attributes || {}, pendingElementValues, draft.pendingField)
  const showJsonKeyColumn = draft.outputMode === 'variable' || draft.outputMode === 'both'
  const showTableColumn = draft.outputMode === 'table' || draft.outputMode === 'both'
  const mappingGridClass = showJsonKeyColumn && showTableColumn
    ? 'lg:grid-cols-[150px_150px_110px_minmax(0,1fr)_96px]'
    : 'lg:grid-cols-[220px_110px_minmax(0,1fr)_96px]'
  const mappingTitle = draft.outputMode === 'table'
    ? '字段映射：表格列名 -> 采集值'
    : draft.outputMode === 'variable'
      ? '字段映射：JSON key -> 采集值'
      : '字段映射：表格列名 / JSON key -> 采集值'
  const mappingDescription = draft.outputMode === 'table'
    ? '例如 title -> 拳拳赤子心，运行后会写入存储表格的 title 列。'
    : draft.outputMode === 'variable'
      ? `例如 key -> 拳拳赤子心，运行后变量 ${draft.variableName || draft.listId || 'items'} 中会生成 key 字段。`
      : '表格列名控制存储表格，JSON key 控制变量对象；两个都可以单独命名。'
  const fieldPickButtonLabel = draft.phase === 'field-review' ? '重新选择列表字段' : '选择列表字段'

  useEffect(() => {
    if (!draft.pendingField) return
    setPendingName(selectorListFieldName(draft.pendingField, draft.fields.length))
    setPendingSource('text')
    setPendingElementValues(defaultSelectorElementValues(draft.pendingField))
  }, [draft.pendingField?.cssSelector])

  function handleSelectFieldClick() {
    if (draft.phase === 'field-review') onDraftChange({ phase: 'fields', pendingField: null })
    onSelectField()
  }

  return (
    <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-primary)] p-4">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <div className="text-sm font-semibold text-[var(--color-text-primary)]">列表采集到存储</div>
          <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">一个获取内容节点可以回填一组或多组列表。先选列表项，再选字段；配置下一组会保存当前组并继续拾取。</div>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          {draft.itemSelector || draft.fields.length > 0 ? (
            <Button size="sm" variant="ghost" onClick={() => onSaveCurrentList()}>
              <Save className="h-3.5 w-3.5" />
              保存当前组
            </Button>
          ) : null}
          {draft.itemSelector || draft.fields.length > 0 || savedGroups.length > 0 ? (
            <Button size="sm" variant="secondary" onClick={onConfigureNextList}>
              <RefreshCw className="h-3.5 w-3.5" />
              配置下一个列表
            </Button>
          ) : null}
          <Badge variant={selectedNode?.type === 'get-text' ? 'success' : 'warning'}>{selectedNode?.type === 'get-text' ? '可回填' : '请选择获取内容节点'}</Badge>
        </div>
      </div>

      {draft.phase === 'naming' ? (
        <div className="mt-4 rounded-lg border border-[var(--color-warning)]/40 bg-[var(--color-warning)]/10 p-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div>
              <div className="text-sm font-medium text-[var(--color-text-primary)]">已自动识别列表范围</div>
              <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">共识别 {draft.itemCount} 条重复列表项，请填写 Element list ID。</div>
            </div>
            <Badge variant="warning">等待命名</Badge>
          </div>
          <div className="mt-3 grid gap-2 sm:grid-cols-[minmax(0,1fr)_100px]">
            <Input value={draft.listId} onChange={event => onDraftChange({ listId: event.target.value })} placeholder="例如 items" />
            <Button size="sm" onClick={onSaveListId} disabled={!draft.listId.trim()}>
              <Save className="h-3.5 w-3.5" />
              保存
            </Button>
          </div>
        </div>
      ) : null}

      {draft.phase === 'fields' || draft.phase === 'field-review' ? (
        <div className="mt-4 rounded-lg border border-[var(--color-accent)]/30 bg-[var(--color-accent)]/5 p-3">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div>
              <div className="text-sm font-medium text-[var(--color-text-primary)]">列表：{draft.listId || 'items'}</div>
              <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">蓝色虚线表示列表行；黄色表示当前候选；保存后的字段会以红色实线显示。</div>
            </div>
            <Button
              size="sm"
              variant="secondary"
              onClick={handleSelectFieldClick}
              title={!draft.itemSelector.trim() && selectedNodeListSelector?.selector ? '使用当前获取内容节点 selector 进入字段识别' : '字段选错时可重新进入页面选择'}
            >
              <MousePointer2 className="h-3.5 w-3.5" />
              {fieldPickButtonLabel}
            </Button>
          </div>
        </div>
      ) : null}

      {draft.phase === 'field-review' && draft.pendingField ? (
        <div className="mt-3 rounded-lg border border-[var(--color-error)]/30 bg-[var(--color-error)]/5 p-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div>
              <div className="text-sm font-medium text-[var(--color-text-primary)]">确认字段</div>
              <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">识别到 {numberFromUnknown(draft.pendingField.listData?.fieldCount, 0)} 个同列元素</div>
            </div>
            <Badge variant="error">字段候选</Badge>
          </div>
          <div className="mt-3 grid gap-2 lg:grid-cols-[150px_130px_minmax(0,1fr)_100px]">
            <Input value={pendingName} onChange={event => setPendingName(event.target.value)} placeholder="字段名" />
            <Select value={pendingSource} onChange={event => setPendingSource(event.target.value as SelectorListCaptureFieldSource)} options={sourceOptions} />
            {pendingSource === 'attribute' ? (
              <SelectorAttributeValuePicker
                options={pendingElementValueOptions}
                values={pendingElementValues}
                onChange={setPendingElementValues}
              />
            ) : (
              <Input value={stringFromUnknown(draft.pendingField.listData?.relativeSelector)} readOnly />
            )}
            <Button size="sm" onClick={() => onConfirmDetectedField(pendingName, pendingSource, pendingElementValues)}>
              <Save className="h-3.5 w-3.5" />
              保存字段
            </Button>
          </div>
        </div>
      ) : null}

      <div className="mt-4 grid gap-3 lg:grid-cols-4">
        <FormItem label="列表名称">
          <Input value={draft.listId} onChange={event => onDraftChange({ listId: event.target.value, variableName: draft.variableName || event.target.value })} placeholder="items" />
        </FormItem>
        <FormItem label="输出方式">
          <Select value={draft.outputMode} onChange={event => onDraftChange({ outputMode: event.target.value as SelectorListCaptureDraft['outputMode'] })} options={outputOptions} />
        </FormItem>
        <FormItem label="变量名">
          <Input value={draft.variableName} onChange={event => onDraftChange({ variableName: event.target.value })} placeholder="items" disabled={draft.outputMode === 'table'} />
        </FormItem>
        <FormItem label="列表定位方式">
          <Select value={draft.itemFindBy} onChange={event => onDraftChange({ itemFindBy: event.target.value as SelectorValueKind })} options={kindOptions} />
        </FormItem>
      </div>

      <div className="mt-3 grid gap-2 lg:grid-cols-[minmax(0,1fr)_auto_auto]">
        <Input value={draft.itemSelector} onChange={event => onDraftChange({ itemSelector: event.target.value })} placeholder="列表项选择器，例如 .result-row" />
        <Button size="sm" variant="secondary" onClick={() => onUsePickedAsList('cssSelector')} title="优先使用列表拾取结果；没有拾取结果时使用当前获取内容节点 selector">
          <MousePointer2 className="h-3.5 w-3.5" />
          当前拾取作为列表
        </Button>
        <Button size="sm" variant="ghost" onClick={() => onUsePickedAsList('xpath')} title="使用 XPath 作为运行时列表项选择器">
          XPath
        </Button>
      </div>

      <div className="mt-4 rounded-lg border border-[var(--color-border-muted)]">
        <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[var(--color-border-muted)] px-3 py-2">
          <div>
            <div className="text-xs font-medium text-[var(--color-text-secondary)]">{mappingTitle}</div>
            <div className="mt-0.5 text-[11px] text-[var(--color-text-muted)]">{mappingDescription}</div>
          </div>
          <div className="flex items-center gap-2">
            <Button size="sm" variant="secondary" onClick={() => onAddPickedField('cssSelector')}>
              <Plus className="h-3.5 w-3.5" />
              添加当前字段
            </Button>
            <Button size="sm" variant="ghost" onClick={() => onAddPickedField('xpath')}>XPath 字段</Button>
          </div>
        </div>
        {draft.fields.length === 0 ? (
          <div className="px-3 py-5 text-xs text-[var(--color-text-muted)]">暂无字段。请在页面中拾取名称、销量等字段后点击“添加当前字段”。</div>
        ) : (
          <div className="divide-y divide-[var(--color-border-muted)]">
            <div className={`hidden gap-2 px-3 py-2 text-[11px] font-medium text-[var(--color-text-muted)] lg:grid ${mappingGridClass}`}>
              {showJsonKeyColumn ? <div>JSON key / 变量字段名</div> : null}
              {showTableColumn ? <div>表格列名</div> : null}
              <div>采集内容</div>
              <div>字段相对选择器 / 属性内容</div>
              <div>操作</div>
            </div>
            {draft.fields.map((field, index) => (
              <div key={field.id} className={`grid gap-2 px-3 py-3 ${mappingGridClass}`}>
                {showJsonKeyColumn ? (
                  <div className="space-y-1">
                    <div className="text-[11px] text-[var(--color-text-muted)]">第 {index + 1} 列 · JSON key</div>
                    <Input
                      value={field.name}
                      onChange={event => {
                        const nextName = event.target.value
                        onUpdateField(field.id, {
                          name: nextName,
                          dataColumn: field.dataColumn === field.name ? nextName : field.dataColumn,
                        })
                      }}
                      placeholder="例如 key/title"
                      title="写入变量或导出 JSON 时使用这个字段名"
                    />
                  </div>
                ) : null}
                {showTableColumn ? (
                  <div className="space-y-1">
                    <div className="text-[11px] text-[var(--color-text-muted)]">第 {index + 1} 列 · 表格列名</div>
                    <Input
                      value={field.dataColumn}
                      onChange={event => onUpdateField(field.id, { dataColumn: event.target.value })}
                      placeholder="例如 title/name"
                      title="写入存储表格时使用这个列名"
                    />
                  </div>
                ) : null}
                <div className="space-y-1">
                  <div className="text-[11px] text-[var(--color-text-muted)]">采集内容</div>
                  <Select
                    value={selectorFieldSourceForUI(field.source)}
                    onChange={event => {
                      const source = event.target.value as SelectorListCaptureFieldSource
                      const nextElementValues = source === 'attribute'
                        ? normalizeSelectorElementValues(field.elementValues, field.attributePreview, field.attributeName || field.elementValue)
                        : []
                      const nextElementValue = nextElementValues[0] || ''
                      onUpdateField(field.id, {
                        source,
                        elementValue: nextElementValue,
                        elementValues: nextElementValues,
                        attributeName: selectorElementAttributeName(nextElementValue),
                        elementMultiple: source === 'attribute' ? nextElementValues.length > 1 : false,
                      })
                    }}
                    options={sourceOptions}
                  />
                </div>
                <div className="space-y-1">
                  <div className="text-[11px] text-[var(--color-text-muted)]">字段相对选择器</div>
                  <Input value={field.relativeSelector || field.selector} onChange={event => onUpdateField(field.id, { relativeSelector: event.target.value })} placeholder="字段相对 selector" />
                  {selectorFieldSourceForUI(field.source) === 'attribute' ? (
                    <div className="space-y-1.5">
                      <SelectorAttributeValuePicker
                        options={selectorElementValueOptions(field.attributePreview || {}, normalizeSelectorElementValues(field.elementValues, field.attributePreview || {}, field.attributeName || field.elementValue))}
                        values={normalizeSelectorElementValues(field.elementValues, field.attributePreview || {}, field.attributeName || field.elementValue)}
                        onChange={elementValues => {
                          const normalizedValues = normalizeSelectorElementValues(elementValues, field.attributePreview || {}, field.attributeName || field.elementValue)
                          const elementValue = normalizedValues[0] || ''
                          onUpdateField(field.id, {
                            source: 'attribute',
                            elementValue,
                            elementValues: normalizedValues,
                            attributeName: selectorElementAttributeName(elementValue),
                            elementMultiple: normalizedValues.length > 1,
                          })
                        }}
                      />
                    </div>
                  ) : null}
                </div>
                <Button size="sm" variant="ghost" className="self-end text-red-500 hover:text-red-600" onClick={() => onDeleteField(field.id)} title={`删除第 ${index + 1} 列`}>
                  <Trash2 className="h-3.5 w-3.5" />
                  删除
                </Button>
              </div>
            ))}
          </div>
        )}
      </div>

      <div className="mt-4 flex flex-wrap items-center justify-between gap-3">
        <div className="text-xs text-[var(--color-text-muted)]">回填后会在获取内容节点中启用批量列表采集，运行时按每组列表追加到存储表格或变量。</div>
        <Button
          size="sm"
          variant={applyReady ? 'primary' : 'secondary'}
          onClick={onApplyToNode}
          title={applyReady ? '回填到当前获取内容节点' : '点击查看还需要完成哪一步'}
        >
          <Save className="h-3.5 w-3.5" />
          {applyCaptureCount > 1 ? `回填 ${applyCaptureCount} 组列表到节点` : '回填列表采集到节点'}
        </Button>
      </div>
    </div>
  )
}

function SelectorSavedListGroupsPanel({
  groups,
  onLoad,
  onRename,
  onDelete,
}: {
  groups: SelectorListCaptureSavedGroup[]
  onLoad: (groupId: string) => void
  onRename: (groupId: string, name: string) => void
  onDelete: (groupId: string) => void
}) {
  return (
    <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)]">
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[var(--color-border-muted)] px-3 py-2">
        <div>
          <div className="text-xs font-medium text-[var(--color-text-secondary)]">列表拾取管理</div>
          <div className="mt-0.5 text-[11px] text-[var(--color-text-muted)]">管理每一组列表配置，可载入继续编辑，或删除不需要的列表组。</div>
        </div>
        <Badge variant={groups.length > 0 ? 'info' : 'default'}>{groups.length} 组</Badge>
      </div>
      {groups.length === 0 ? (
        <div className="px-3 py-5 text-xs text-[var(--color-text-muted)]">暂无列表组。完成一组列表字段后点击“保存当前组”或“配置下一个列表”。</div>
      ) : (
        <div className="space-y-2 p-3">
          {groups.map((group, index) => (
            <div key={group.id} className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-primary)] p-3">
              <div className="space-y-2">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="text-[11px] font-medium text-[var(--color-text-muted)]">第 {index + 1} 组功能名称</div>
                  <div className="flex flex-wrap items-center justify-end gap-1.5">
                    <Badge variant="default">{group.capture.listId || 'items'}</Badge>
                    <Badge variant="info">{group.capture.fields.length} 列</Badge>
                  </div>
                </div>
                <Input value={group.name} onChange={event => onRename(group.id, event.target.value)} placeholder="列表名称" />
              </div>
              <div className="mt-2 min-w-0 space-y-1 rounded bg-[var(--color-bg-secondary)] px-2 py-1.5 text-[11px] text-[var(--color-text-muted)]">
                {group.nodeLabel ? <div className="truncate" title={group.nodeLabel}>节点：{group.nodeLabel}</div> : null}
                <div className="truncate" title={group.capture.itemSelector}>列表项：{group.capture.itemSelector || '-'}</div>
                <div className="truncate" title={selectorListCaptureFieldSummary(group.capture)}>字段：{selectorListCaptureFieldSummary(group.capture) || '-'}</div>
              </div>
              <div className="mt-3 flex flex-wrap items-center justify-end gap-2 border-t border-[var(--color-border-muted)] pt-2">
                <Button size="sm" variant="secondary" onClick={() => onLoad(group.id)}>
                  <Pencil className="h-3.5 w-3.5" />
                  载入编辑
                </Button>
                <Button size="sm" variant="ghost" className="text-red-500 hover:text-red-600" onClick={() => onDelete(group.id)}>
                  <Trash2 className="h-3.5 w-3.5" />
                  删除
                </Button>
              </div>
            </div>
          ))}
        </div>
      )}
    </div>
  )
}

function SelectorAttributeValuePicker({
  options,
  values,
  onChange,
}: {
  options: SelectorAttributeValueOption[]
  values: string[]
  onChange: (values: string[]) => void
}) {
  const [open, setOpen] = useState(false)
  const [keyword, setKeyword] = useState('')
  const rootRef = useRef<HTMLDivElement | null>(null)
  const normalizedValues = normalizeSelectorElementValues(values)
  const selected = new Set(normalizedValues)
  const selectedLabels = normalizedValues
    .map(value => options.find(option => option.value === value)?.label || selectorElementValueFallbackLabel(value))
  const summary = selectedLabels.length > 0 ? selectedLabels.join('、') : '选择属性内容'
  const filteredOptions = options.filter(option => {
    const text = `${option.label} ${option.preview} ${option.value}`.toLowerCase()
    return !keyword.trim() || text.includes(keyword.trim().toLowerCase())
  })

  useEffect(() => {
    if (!open) return
    function handlePointerDown(event: MouseEvent) {
      const target = event.target
      if (target instanceof Node && rootRef.current && !rootRef.current.contains(target)) setOpen(false)
    }
    function handleKeyDown(event: KeyboardEvent) {
      if (event.key === 'Escape') setOpen(false)
    }
    document.addEventListener('mousedown', handlePointerDown)
    document.addEventListener('keydown', handleKeyDown)
    return () => {
      document.removeEventListener('mousedown', handlePointerDown)
      document.removeEventListener('keydown', handleKeyDown)
    }
  }, [open])

  function toggleValue(value: string) {
    const next = selected.has(value)
      ? normalizedValues.filter(item => item !== value)
      : [...normalizedValues, value]
    onChange(next)
  }

  return (
    <div ref={rootRef} className="relative">
      <button
        type="button"
        className="flex h-9 w-full min-w-0 items-center justify-between gap-2 rounded-md border border-[var(--color-border-default)] bg-[var(--color-bg-surface)] px-3 text-left text-sm text-[var(--color-text-primary)] shadow-sm hover:border-[var(--color-accent)]"
        onClick={() => setOpen(current => !current)}
      >
        <span className="min-w-0 truncate">{summary}</span>
        <ChevronDown className="h-4 w-4 shrink-0 text-[var(--color-text-muted)]" />
      </button>
      {open ? (
        <div className="absolute left-0 right-0 top-10 z-50 max-h-80 overflow-auto rounded-md border border-[var(--color-border-default)] bg-[var(--color-bg-surface)] p-1 shadow-xl">
          <div className="sticky top-0 z-10 border-b border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-1">
            <Input
              value={keyword}
              onChange={event => setKeyword(event.target.value)}
              placeholder="搜索属性或下级标签：a、nobr a、href"
            />
            <div className="mt-1 px-1 text-[11px] text-[var(--color-text-muted)]">下级标签候选来自当前拾取元素内部，支持任意深度。</div>
          </div>
          {filteredOptions.length === 0 ? (
            <div className="px-2 py-3 text-xs text-[var(--color-text-muted)]">没有匹配的属性内容</div>
          ) : null}
          {filteredOptions.map(option => {
            const checked = selected.has(option.value)
            return (
              <button
                key={option.value}
                type="button"
                className={[
                  'flex w-full items-start gap-2 rounded px-2 py-2 text-left text-xs hover:bg-[var(--color-bg-muted)]',
                  checked ? 'bg-[var(--color-accent)]/10 text-[var(--color-text-primary)]' : 'text-[var(--color-text-secondary)]',
                ].join(' ')}
                onClick={() => toggleValue(option.value)}
              >
                <span className={[
                  'mt-0.5 flex h-4 w-4 shrink-0 items-center justify-center rounded border',
                  checked ? 'border-[var(--color-accent)] bg-[var(--color-accent)] text-white' : 'border-[var(--color-border-default)]',
                ].join(' ')}>
                  {checked ? <CheckCircle2 className="h-3 w-3" /> : null}
                </span>
                <span className="min-w-0 flex-1">
                  <span className="block truncate font-medium">{option.label}</span>
                  <span className="mt-0.5 block truncate text-[11px] text-[var(--color-text-muted)]" title={option.preview || '无预览值'}>
                    {option.preview || '无预览值'}
                  </span>
                </span>
              </button>
            )
          })}
        </div>
      ) : null}
    </div>
  )
}

function SelectorCandidateList({
  candidates,
  onCopy,
  onApplySelector,
}: {
  candidates: ProtoRpaElementSelectorResult['selectorCandidates']
  onCopy: (value: string, label: string) => Promise<void>
  onApplySelector: (kind: SelectorValueKind, selector?: string) => void
}) {
  if (!candidates.length) return null

  return (
    <div className="rounded-lg border border-[var(--color-border-muted)] p-3">
      <div className="mb-2 flex items-center justify-between gap-2">
        <div>
          <div className="text-xs font-medium text-[var(--color-text-secondary)]">候选选择器与坐标</div>
          <div className="mt-0.5 text-[11px] text-[var(--color-text-muted)]">用于页面重开后比对多个可能位置</div>
        </div>
        <Badge variant="info">{candidates.length} 个</Badge>
      </div>
      <div className="space-y-2">
        {candidates.map((candidate, index) => {
          const kind = selectorCandidateKind(candidate.kind)
          return (
            <div key={`${candidate.kind}-${candidate.selector}-${index}`} className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] p-2">
              <div className="flex flex-wrap items-start justify-between gap-2">
                <div className="min-w-0">
                  <div className="flex items-center gap-2">
                    <Badge variant={candidate.count === 1 ? 'success' : 'warning'} size="sm">{candidate.count || 0} 个匹配</Badge>
                    <Badge variant={selectorStabilityBadgeVariant(candidate.stability || selectorStabilityFromScore(candidate.score))} size="sm">
                      {selectorStabilityText(candidate.stability || selectorStabilityFromScore(candidate.score))} {candidate.score || 0}
                    </Badge>
                    <span className="text-xs font-medium text-[var(--color-text-primary)]">{candidate.label || selectorKindText(kind)}</span>
                  </div>
                  <code className="mt-1 block max-h-16 overflow-auto break-all rounded bg-[var(--color-bg-surface)] px-2 py-1 text-[11px] text-[var(--color-text-primary)]">
                    {candidate.selector}
                  </code>
                </div>
                <div className="flex shrink-0 items-center gap-1">
                  <Button size="sm" variant="ghost" onClick={() => void onCopy(candidate.selector, candidate.label || selectorKindText(kind))}>
                    <Copy className="h-3.5 w-3.5" />
                    复制
                  </Button>
                  <Button size="sm" variant="secondary" onClick={() => onApplySelector(kind, candidate.selector)}>
                    <MousePointer2 className="h-3.5 w-3.5" />
                    回填
                  </Button>
                </div>
              </div>
              <div className="mt-2 grid gap-1.5">
                {candidate.rects.length > 0 ? candidate.rects.map((rect, rectIndex) => (
                  <div key={rectIndex} className="rounded bg-[var(--color-bg-surface)] px-2 py-1 text-[11px] leading-5 text-[var(--color-text-muted)]">
                    {selectorRectSummary(rect)}
                  </div>
                )) : (
                  <div className="rounded bg-[var(--color-bg-surface)] px-2 py-1 text-[11px] text-[var(--color-text-muted)]">暂无可见坐标</div>
                )}
              </div>
            </div>
          )
        })}
      </div>
    </div>
  )
}

function SelectorPathPanel({
  title,
  emptyText,
  segments,
}: {
  title: string
  emptyText: string
  segments: ProtoRpaElementSelectorPathSegment[]
}) {
  return (
    <div className="rounded-lg border border-[var(--color-border-muted)] p-3">
      <div className="mb-2 flex items-center justify-between gap-2">
        <span className="text-xs font-medium text-[var(--color-text-secondary)]">{title}</span>
        <Badge variant={segments.length > 0 ? 'info' : 'default'} size="sm">{segments.length > 0 ? `${segments.length} 层` : emptyText}</Badge>
      </div>
      {segments.length > 0 ? (
        <div className="space-y-1.5">
          {segments.map((segment, index) => (
            <div key={index} className="rounded bg-[var(--color-bg-secondary)] px-2 py-1.5 text-[11px] leading-5 text-[var(--color-text-muted)]">
              {selectorPathSegmentSummary(segment)}
            </div>
          ))}
        </div>
      ) : (
        <div className="rounded bg-[var(--color-bg-secondary)] px-2 py-1.5 text-[11px] text-[var(--color-text-muted)]">{emptyText}</div>
      )}
    </div>
  )
}

function SelectorActionPanel({ action }: { action: Record<string, unknown> }) {
  const entries = Object.entries(action || {})
    .filter(([key]) => ['findBy', 'recommendedSelector', 'needsFrameSwitch', 'needsShadowPierce', 'actionHint', 'stabilityScore'].includes(key))
    .map(([key, value]) => [selectorActionKeyText(key), String(value ?? '')] as [string, string])

  return (
    <div className="rounded-lg border border-[var(--color-border-muted)] p-3">
      <div className="mb-2 flex items-center justify-between gap-2">
        <span className="text-xs font-medium text-[var(--color-text-secondary)]">推荐执行信息</span>
        <Badge variant={action.needsFrameSwitch || action.needsShadowPierce ? 'warning' : 'success'} size="sm">
          {action.needsFrameSwitch || action.needsShadowPierce ? '需要上下文' : '可直接执行'}
        </Badge>
      </div>
      <div className="space-y-1.5">
        {(entries.length > 0 ? entries : [['状态', '暂无推荐信息']]).map(([key, value]) => (
          <div key={key} className="grid grid-cols-[92px_minmax(0,1fr)] gap-2 rounded bg-[var(--color-bg-secondary)] px-2 py-1.5 text-[11px]">
            <span className="truncate text-[var(--color-text-muted)]">{key}</span>
            <span className="truncate text-[var(--color-text-primary)]" title={value}>{value}</span>
          </div>
        ))}
      </div>
    </div>
  )
}

function SelectorHistoryPanel({
  history,
  onUseResult,
  onCopy,
}: {
  history: ProtoRpaElementSelectorResult[]
  onUseResult: (item: ProtoRpaElementSelectorResult) => void
  onCopy: (value: string, label: string) => Promise<void>
}) {
  const items = history.slice(0, 6)
  return (
    <div className="rounded-lg border border-[var(--color-border-muted)] p-4">
      <div className="flex items-center justify-between gap-2">
        <div className="text-sm font-medium text-[var(--color-text-primary)]">拾取历史</div>
        <Badge variant={items.length > 0 ? 'info' : 'default'}>{items.length} 条</Badge>
      </div>
      <div className="mt-3 space-y-2">
        {items.length > 0 ? items.map((item, index) => (
          <div key={`${item.cssSelector}-${item.xpath}-${index}`} className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] p-2">
            <div className="flex items-start justify-between gap-2">
              <div className="min-w-0">
                <div className="truncate text-xs font-medium text-[var(--color-text-primary)]">{item.tagName || 'element'} / {selectorStabilityText(selectorStabilityFromScore(item.stabilityScore))} {item.stabilityScore || 0}</div>
                <div className="mt-1 truncate text-[11px] text-[var(--color-text-muted)]" title={item.text || item.cssSelector}>{item.text || item.cssSelector || item.xpath || '-'}</div>
              </div>
              <Button size="sm" variant="ghost" onClick={() => onUseResult(item)}>
                <Eye className="h-3.5 w-3.5" />
              </Button>
            </div>
            <div className="mt-2 flex flex-wrap gap-1">
              <Button size="sm" variant="ghost" onClick={() => void onCopy(item.cssSelector, '历史 CSS Selector')} disabled={!item.cssSelector}>
                <Copy className="h-3.5 w-3.5" />
                CSS
              </Button>
              <Button size="sm" variant="ghost" onClick={() => void onCopy(item.xpath, '历史 XPath')} disabled={!item.xpath}>
                <Copy className="h-3.5 w-3.5" />
                XPath
              </Button>
            </div>
          </div>
        )) : (
          <div className="rounded-md bg-[var(--color-bg-secondary)] px-3 py-6 text-center text-xs text-[var(--color-text-muted)]">暂无历史</div>
        )}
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

function MetricPanel({ label, value, hint, icon, active = false, onClick }: { label: string; value: string; hint: string; icon: ReactNode; active?: boolean; onClick?: () => void }) {
  const className = [
    'rounded-lg border px-4 py-3 text-left transition-colors',
    active ? 'border-[var(--color-accent)] bg-[var(--color-accent)]/10 shadow-[0_0_0_2px_var(--color-accent-muted)]' : 'border-transparent hover:border-[var(--color-border-muted)]',
    onClick ? 'cursor-pointer hover:bg-[var(--color-bg-surface)]' : '',
  ].join(' ')
  const content = (
    <>
      <div className="flex items-center justify-between gap-3">
        <span className={['text-xs', active ? 'font-medium text-[var(--color-accent)]' : 'text-[var(--color-text-muted)]'].join(' ')}>{label}</span>
        <span className="flex items-center gap-1.5 text-[var(--color-accent)]">
          {active ? <CheckCircle2 className="h-3.5 w-3.5" /> : null}
          {icon}
        </span>
      </div>
      <div className="mt-2 text-2xl font-semibold text-[var(--color-text-primary)]">{value}</div>
      <div className="mt-1 break-words text-xs text-[var(--color-text-muted)]">{hint}</div>
    </>
  )
  if (onClick) {
    return (
      <button type="button" className={className} onClick={onClick}>
        {content}
      </button>
    )
  }
  return <div className={className}>{content}</div>
}

function SettingLine({ label, value }: { label: string; value: string }) {
  return (
    <div className="flex items-center justify-between gap-3 rounded-lg border border-[var(--color-border-muted)] px-4 py-3">
      <span className="text-sm text-[var(--color-text-secondary)]">{label}</span>
      <span className="text-sm font-medium text-[var(--color-text-primary)]">{value}</span>
    </div>
  )
}

function createDesignerRunId(): string {
  return `designer-run-${Date.now()}-${Math.random().toString(36).slice(2, 8)}`
}

function mergeDesignerRunEvent(current: ProtoRpaDesignerRunResult | null, event: ProtoRpaDesignerRunEvent): ProtoRpaDesignerRunResult {
  if (event.run) return event.run

  const base: ProtoRpaDesignerRunResult = current && (!event.runId || current.runId === event.runId)
    ? current
    : {
        runId: event.runId,
        status: event.status === 'failed' || event.status === 'cancelled' || event.status === 'paused' ? event.status : 'running',
        runMode: 'workflow',
        startNodeId: '',
        profileId: '',
        targetUrl: '',
        startedAt: new Date().toISOString(),
        endedAt: '',
        durationMs: 0,
        steps: [],
        variables: {},
      }

  if (event.runId && base.runId && event.runId !== base.runId) return base

  const steps = event.step ? upsertDesignerStep(base.steps, event.step) : base.steps
  const nextStatus = nextDesignerRunStatusFromEvent(base.status, event)
  const final = isDesignerRunFinalStatus(nextStatus) || isDesignerRunFinalEvent(event.eventType)
  const endedAt = final && !base.endedAt ? new Date().toISOString() : base.endedAt

  return {
    ...base,
    status: nextStatus,
    endedAt,
    durationMs: final ? elapsedMs(base.startedAt) : base.durationMs,
    error: event.error || base.error,
    steps,
  }
}

function upsertDesignerStep(steps: ProtoRpaDesignerStepLog[], step: ProtoRpaDesignerStepLog): ProtoRpaDesignerStepLog[] {
  const index = steps.findIndex(item => item.stepId && item.stepId === step.stepId)
  if (index < 0) return [...steps, step]
  return steps.map((item, itemIndex) => itemIndex === index ? step : item)
}

function nextDesignerRunStatusFromEvent(current: ProtoRpaDesignerRunResult['status'], event: ProtoRpaDesignerRunEvent): ProtoRpaDesignerRunResult['status'] {
  if (event.eventType === 'cancel-requested') return current
  if (event.eventType === 'step') {
    if (event.step?.status === 'paused') return 'paused'
    if (event.step?.status === 'cancelled') return 'cancelled'
    return current
  }
  if (event.status === 'success' || event.status === 'failed' || event.status === 'cancelled' || event.status === 'paused' || event.status === 'running') {
    return event.status
  }
  return current
}

function isDesignerRunFinalStatus(status: string): boolean {
  return status === 'success' || status === 'failed' || status === 'cancelled' || status === 'paused'
}

function isDesignerRunFinalEvent(eventType: string): boolean {
  return eventType === 'completed' || eventType === 'failed' || eventType === 'cancelled' || eventType === 'paused'
}

function elapsedMs(startedAt: string): number {
  const started = Date.parse(startedAt)
  if (!Number.isFinite(started)) return 0
  return Math.max(0, Date.now() - started)
}

function designerRunStatusText(status: string): string {
  if (status === 'success') return '成功'
  if (status === 'failed') return '失败'
  if (status === 'cancelled') return '已取消'
  if (status === 'paused') return '已暂停'
  if (status === 'running') return '运行中'
  return status || '-'
}

function designerWorkflowVersionStatusText(status: string): string {
  if (status === 'published') return '已发布'
  if (status === 'restored') return '回滚'
  return '草稿'
}

function designerWorkflowVersionBadgeVariant(status: string): 'default' | 'success' | 'warning' | 'info' {
  if (status === 'published') return 'success'
  if (status === 'restored') return 'warning'
  if (status === 'draft') return 'info'
  return 'default'
}

function designerRunModeText(mode: string): string {
  if (mode === 'from-node') return '从当前节点运行'
  if (mode === 'single-node') return '运行当前节点'
  if (mode === 'designer-plan') return '计划调度运行'
  if (mode === 'rpa-task') return 'RPA 任务运行'
  return '完整试运行'
}

function designerRunCompleteText(mode: string): string {
  if (mode === 'from-node') return '已从当前节点运行完成'
  if (mode === 'single-node') return '当前节点运行完成'
  if (mode === 'designer-plan') return '计划调度运行完成'
  if (mode === 'rpa-task') return 'RPA 任务运行完成'
  return 'Designer 试运行完成'
}

function designerStepStatusText(status: string): string {
  if (status === 'success') return '成功'
  if (status === 'failed') return '失败'
  if (status === 'skipped') return '跳过'
  if (status === 'paused') return '暂停'
  if (status === 'cancelled') return '已取消'
  return status || '-'
}

function runStepNodeClass(status: string): string {
  if (status === 'failed') return 'border-[var(--color-error)] bg-[var(--color-error)]/5'
  if (status === 'paused' || status === 'cancelled') return 'border-[var(--color-warning)] bg-[var(--color-warning)]/5'
  if (status === 'success') return 'border-[var(--color-success)] bg-[var(--color-success)]/5'
  if (status === 'skipped') return 'border-[var(--color-border-strong)] bg-[var(--color-bg-secondary)]'
  return ''
}

function runStepTextClass(status: string): string {
  if (status === 'failed') return 'font-medium text-[var(--color-error)]'
  if (status === 'paused' || status === 'cancelled') return 'font-medium text-[var(--color-warning)]'
  if (status === 'success') return 'font-medium text-[var(--color-success)]'
  return 'font-medium text-[var(--color-text-muted)]'
}

function downloadDesignerRunLog(run: ProtoRpaDesignerRunResult, format: DesignerExportFormat = 'json') {
  try {
    const fileBase = `designer-run-${sanitizeFileSegment(run.runId || 'log')}`
    if (format === 'csv') {
      downloadTextFile(`${fileBase}.csv`, designerRunLogToCsv(run), 'text/csv;charset=utf-8')
      toast.success('日志 CSV 已导出')
      return
    }
    if (format === 'plain-text') {
      downloadTextFile(`${fileBase}.txt`, designerRunLogToPlainText(run), 'text/plain;charset=utf-8')
      toast.success('日志纯文本已导出')
      return
    }
    downloadJsonFile(`${fileBase}.json`, designerRunLogPayload(run))
    toast.success('日志 JSON 已导出')
  } catch (error) {
    toast.error(errorToMessage(error, '导出日志失败'))
  }
}

function designerRunLogPayload(run: ProtoRpaDesignerRunResult) {
  return {
    schemaVersion: 1,
    kind: 'trace-rpa-designer-run-log',
    exportedAt: new Date().toISOString(),
    run,
    taskLog: designerRunTaskLogRecord(run),
  }
}

function designerRunTaskLogRecord(run: ProtoRpaDesignerRunResult) {
  return {
    runId: run.runId,
    workflowId: run.workflowId || '',
    source: 'designer',
    status: run.status,
    runMode: run.runMode,
    profileId: run.profileId,
    targetUrl: run.targetUrl,
    startedAt: run.startedAt,
    endedAt: run.endedAt,
    durationMs: run.durationMs,
    error: run.error || '',
    stepLogs: run.steps.map((step, index) => ({
      index: index + 1,
      stepId: step.stepId,
      nodeId: step.nodeId,
      nodeType: step.nodeType,
      nodeLabel: step.nodeLabel,
      status: step.status,
      startedAt: step.startedAt,
      endedAt: step.endedAt,
      durationMs: step.durationMs,
      pageUrl: step.pageUrl || '',
      error: step.error || '',
      summary: designerStepOutputInsightText(step),
      input: step.input || {},
      output: step.output || {},
    })),
  }
}

function designerRunLogToCsv(run: ProtoRpaDesignerRunResult): string {
  const rows = [[
    'runId',
    'workflowId',
    'status',
    'runMode',
    'profileId',
    'targetUrl',
    'startedAt',
    'endedAt',
    'durationMs',
    'stepIndex',
    'stepId',
    'nodeId',
    'nodeType',
    'nodeLabel',
    'stepStatus',
    'stepStartedAt',
    'stepEndedAt',
    'stepDurationMs',
    'pageUrl',
    'error',
    'summary',
    'input',
    'output',
  ]]
  const steps = run.steps.length > 0 ? run.steps : [{
    stepId: '',
    nodeId: '',
    nodeType: '',
    nodeLabel: '',
    status: run.status,
    startedAt: run.startedAt,
    endedAt: run.endedAt,
    durationMs: run.durationMs,
    input: {},
    output: {},
    error: run.error || '',
    pageUrl: '',
  } as ProtoRpaDesignerStepLog]
  steps.forEach((step, index) => {
    rows.push([
      run.runId,
      run.workflowId || '',
      run.status,
      run.runMode,
      run.profileId,
      run.targetUrl,
      run.startedAt,
      run.endedAt,
      String(run.durationMs),
      String(index + 1),
      step.stepId,
      step.nodeId,
      step.nodeType,
      step.nodeLabel,
      step.status,
      step.startedAt,
      step.endedAt,
      String(step.durationMs),
      step.pageUrl || '',
      step.error || '',
      designerStepOutputInsightText(step),
      JSON.stringify(step.input || {}),
      JSON.stringify(step.output || {}),
    ])
  })
  return rows.map(row => row.map(csvCell).join(',')).join('\r\n')
}

function designerRunLogToPlainText(run: ProtoRpaDesignerRunResult): string {
  const lines = [
    `运行 ID: ${run.runId}`,
    `工作流 ID: ${run.workflowId || '-'}`,
    `状态: ${designerRunStatusText(run.status)}`,
    `模式: ${designerRunModeText(run.runMode)}`,
    `实例: ${run.profileId || '-'}`,
    `目标页面: ${run.targetUrl || '-'}`,
    `开始时间: ${formatDesignerDateTime(run.startedAt)}`,
    `结束时间: ${formatDesignerDateTime(run.endedAt)}`,
    `耗时: ${run.durationMs}ms`,
  ]
  if (run.error) lines.push(`错误: ${run.error}`)
  lines.push('', 'Step Log:')
  if (run.steps.length === 0) {
    lines.push('  暂无 step')
    return lines.join('\n')
  }
  run.steps.forEach((step, index) => {
    lines.push(
      '',
      `${index + 1}. ${step.nodeLabel || step.nodeId || '-'} (${step.nodeType || '-'})`,
      `   状态: ${designerStepStatusText(step.status)} / ${step.durationMs}ms`,
      `   节点 ID: ${step.nodeId || '-'}`,
      `   页面: ${step.pageUrl || '-'}`,
    )
    if (step.error) lines.push(`   错误: ${step.error}`)
    const summary = designerStepOutputInsightText(step)
    if (summary) lines.push(`   摘要: ${summary}`)
    lines.push(`   输入: ${formatLogJson(step.input || {})}`)
    lines.push(`   输出: ${formatLogJson(step.output || {})}`)
  })
  return lines.join('\n')
}

function csvCell(value: string): string {
  return `"${String(value ?? '').replace(/"/g, '""')}"`
}

function downloadJsonFile(fileName: string, value: unknown) {
  const data = JSON.stringify(value, null, 2)
  downloadTextFile(fileName, data, 'application/json;charset=utf-8')
}

function downloadTextFile(fileName: string, data: string, contentType: string) {
  const blob = new Blob([data], { type: contentType })
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = fileName
  document.body.appendChild(link)
  link.click()
  link.remove()
  URL.revokeObjectURL(url)
}

function sanitizeFileSegment(value: string): string {
  return value.replace(/[\\/:*?"<>|]+/g, '-').slice(0, 80) || 'log'
}

function normalizeDesignerLogExportFormat(value: string): DesignerExportFormat {
  if (value === 'csv' || value === 'plain-text') return value
  return 'json'
}

function localDateTimeInputToISOString(value: string): string {
  const text = value.trim()
  if (!text) return ''
  const date = new Date(text)
  if (!Number.isFinite(date.getTime())) return text
  return date.toISOString()
}

function normalizeDesignerSettingsForm(value: Record<string, unknown> | undefined): DesignerSettingsForm {
  const record = value || {}
  const defaultProfileId = stringFromUnknown(record.defaultProfileId)
  return {
    runnerTimeoutMs: clampNumber(numberFromUnknown(record.runnerTimeoutMs, designerSettingsDefaults.runnerTimeoutMs), 5000, 1800000),
    defaultProfileId: defaultProfileId === defaultRunProfileOptionValue ? '' : defaultProfileId,
    variableRestoreMode: optionValue(record.variableRestoreMode, variableRestoreOptions, designerSettingsDefaults.variableRestoreMode),
    screenshotSaveMode: optionValue(record.screenshotSaveMode, screenshotSaveModeOptions, designerSettingsDefaults.screenshotSaveMode),
    downloadSaveMode: optionValue(record.downloadSaveMode, downloadSaveModeOptions, designerSettingsDefaults.downloadSaveMode),
    downloadDirectory: stringFromUnknown(record.downloadDirectory),
    exportFormat: optionValue(record.exportFormat, dataExportOptions, designerSettingsDefaults.exportFormat),
    importConflictMode: optionValue(record.importConflictMode, importConflictModeOptions, designerSettingsDefaults.importConflictMode),
    logRetention: clampNumber(numberFromUnknown(record.logRetention, designerSettingsDefaults.logRetention), 1, 500),
    storageVersionRetention: clampNumber(numberFromUnknown(record.storageVersionRetention, designerSettingsDefaults.storageVersionRetention), 1, 200),
  }
}

function optionValue(value: unknown, options: Array<{ value: string; label: string }>, fallback: string): string {
  const text = stringFromUnknown(value)
  return options.some(option => option.value === text) ? text : fallback
}

function numberInputValue(value: string, fallback: number): number {
  return numberFromUnknown(value, fallback)
}

function numberFromUnknown(value: unknown, fallback: number): number {
  if (typeof value === 'number' && Number.isFinite(value)) return Math.round(value)
  if (typeof value === 'string') {
    const parsed = Number(value)
    if (Number.isFinite(parsed)) return Math.round(parsed)
  }
  return fallback
}

function finiteNumberFromUnknown(value: unknown, fallback: number): number {
  if (typeof value === 'number' && Number.isFinite(value)) return value
  if (typeof value === 'string') {
    const parsed = Number(value)
    if (Number.isFinite(parsed)) return parsed
  }
  return fallback
}

function stringFromUnknown(value: unknown): string {
  return typeof value === 'string' ? value.trim() : ''
}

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
  const pick = selectorPickSnapshot(target, nextFindBy, selectorValue, result)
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

  Object.assign(patch, {
    lastSelectorPick: pick,
    selectorCandidates: selectorCandidateSnapshots(result.selectorCandidates || []),
    selectorBoundingRect: cloneConfig(result.boundingRect || {}),
    selectorTarget: selectorTargetSnapshot(result),
    selectorCoordinateSpace: result.coordinateSpace || '',
    selectorStabilityScore: result.stabilityScore || 0,
  })
  if ((result.framePath || []).length > 0) patch.framePath = cloneConfig(result.framePath)
  if ((result.shadowPath || []).length > 0) patch.shadowPath = cloneConfig(result.shadowPath)
  if (Object.keys(result.selectorAction || {}).length > 0) patch.selectorAction = cloneConfig(result.selectorAction)
  if (repair) {
    const record = selectorRepairRecord(node, target, nextFindBy, selectorValue, result, repair, pick)
    patch.lastSelectorRepair = record
    patch.selectorRepairHistory = selectorRepairHistory(node.config, record)
  }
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

function selectorListFieldName(_result: ProtoRpaElementSelectorResult, index: number): string {
  const raw = index === 0 ? 'key' : `key${index + 1}`
  return raw.replace(/[^a-zA-Z0-9_\u4e00-\u9fa5-]+/g, '_').replace(/^_+|_+$/g, '').slice(0, 40) || `key${index + 1}`
}

function selectorFieldSourceForUI(source: unknown): 'text' | 'attribute' {
  return source === 'attribute' || source === 'element' ? 'attribute' : 'text'
}

function selectorElementAttributeName(value: string): string {
  const normalized = value.trim()
  if (normalized.startsWith('child:')) {
    const nested = selectorChildElementValue(normalized).valueType
    return nested.startsWith('attr:') ? nested.slice(5).trim() : ''
  }
  return normalized.startsWith('attr:') ? normalized.slice(5).trim() : ''
}

function selectorElementValueFallbackLabel(value: string): string {
  const normalized = value.trim()
  if (normalized.startsWith('child:')) {
    const child = selectorChildElementValue(normalized)
    return `${child.selector || '下级标签'} · ${selectorElementValueFallbackLabel(child.valueType)}`
  }
  if (normalized.startsWith('attr:')) return selectorElementAttributeName(normalized)
  const labels: Record<string, string> = {
    text: '文本 text',
    attributes: '全部属性对象',
    object: '完整元素对象',
    html: '外层 HTML',
    innerHtml: '内部 HTML',
    cssSelector: 'CSS Selector',
    xpath: 'XPath',
  }
  return labels[normalized] || normalized
}

function normalizeSelectorElementValue(value: unknown, attributes: Record<string, unknown> = {}, fallbackAttribute = ''): string {
  const raw = stringFromUnknown(value).trim()
  const directValues = new Set(['text', 'html', 'innerHtml', 'object', 'attributes', 'cssSelector', 'xpath'])
  if (raw.startsWith('child:')) return raw
  if (directValues.has(raw)) return raw
  if (raw.startsWith('attr:') && raw.slice(5).trim()) return `attr:${raw.slice(5).trim()}`
  if (raw && Object.prototype.hasOwnProperty.call(attributes, raw)) return `attr:${raw}`
  const fallback = fallbackAttribute.trim()
  if (fallback) return `attr:${fallback}`
  return 'text'
}

function normalizeSelectorElementValues(value: unknown, attributes: Record<string, unknown> = {}, fallbackAttribute = ''): string[] {
  const rawValues = Array.isArray(value) ? value : [value]
  const normalized = rawValues
    .map(item => normalizeSelectorElementValue(item, attributes, fallbackAttribute))
    .filter(Boolean)
  return Array.from(new Set(normalized))
}

function defaultSelectorElementValues(result: ProtoRpaElementSelectorResult | null): string[] {
  const attributes = result?.attributes || {}
  const tagName = stringFromUnknown(result?.tagName).toLowerCase()
  const preferred = tagName === 'a'
    ? ['href', 'title', 'target', 'aria-label']
    : tagName === 'img'
      ? ['src', 'alt', 'title']
      : ['value', 'href', 'src', 'title', 'alt', 'aria-label']
  const found = preferred.find(name => stringFromUnknown(attributes[name]).trim())
  if (found) return [`attr:${found}`]
  const firstAttribute = Object.keys(attributes).find(name => stringFromUnknown(attributes[name]).trim())
  return [firstAttribute ? `attr:${firstAttribute}` : 'text']
}

function selectorElementValuePreview(value: string, attributes: Record<string, unknown>, result?: ProtoRpaElementSelectorResult | null): string {
  const normalized = normalizeSelectorElementValue(value, attributes)
  const savedPreview = stringFromUnknown(attributes[normalized])
  if (normalized.startsWith('child:')) {
    const option = selectorDescendantAttributeOptions(result).find(item => item.value === normalized)
    return option?.preview || savedPreview
  }
  if (normalized.startsWith('attr:')) return stringFromUnknown(attributes[selectorElementAttributeName(normalized)])
  if (normalized === 'text') return stringFromUnknown(result?.text) || savedPreview
  if (normalized === 'attributes') return savedPreview || selectorPreviewText(attributes)
  if (normalized === 'object') {
    if (savedPreview) return savedPreview
    const tagName = stringFromUnknown(result?.tagName) || 'element'
    const text = stringFromUnknown(result?.text)
    return text ? `${tagName}: ${text}` : tagName
  }
  if (normalized === 'html') return stringFromUnknown(result?.listData?.elementHtml) || savedPreview || stringFromUnknown(attributes.outerHTML)
  if (normalized === 'innerHtml') return stringFromUnknown(result?.listData?.elementInnerHtml) || savedPreview || stringFromUnknown(attributes.innerHTML)
  if (normalized === 'cssSelector') return stringFromUnknown(result?.cssSelector) || savedPreview
  if (normalized === 'xpath') return stringFromUnknown(result?.xpath) || savedPreview
  return stringFromUnknown(attributes[normalized])
}

function selectorElementValuePreviewMap(result: ProtoRpaElementSelectorResult): Record<string, string> {
  const attributes = result.attributes || {}
  const values = selectorElementValueOptions(attributes, [], result).map(option => option.value)
  return Object.fromEntries(values.map(value => [value, selectorElementValuePreview(value, attributes, result)]))
}

function selectorChildElementValue(value: string): { selector: string; valueType: string } {
  const raw = value.trim()
  if (!raw.startsWith('child:')) return { selector: '', valueType: raw }
  const separatorIndex = raw.indexOf('|')
  if (separatorIndex < 0) return { selector: '', valueType: raw }
  const encodedSelector = raw.slice(6, separatorIndex)
  const valueType = raw.slice(separatorIndex + 1) || 'text'
  try {
    return { selector: decodeURIComponent(encodedSelector), valueType }
  } catch {
    return { selector: encodedSelector, valueType }
  }
}

function selectorDescendantAttributeOptions(result?: ProtoRpaElementSelectorResult | null): SelectorAttributeValueOption[] {
  const raw = result?.listData?.descendantAttributeOptions
  if (!Array.isArray(raw)) return []
  return raw
    .map(item => {
      const record = item && typeof item === 'object' ? item as Record<string, unknown> : {}
      const value = stringFromUnknown(record.value)
      if (!value) return null
      return {
        value,
        label: stringFromUnknown(record.label) || selectorElementValueFallbackLabel(value),
        preview: stringFromUnknown(record.preview),
      }
    })
    .filter((item): item is SelectorAttributeValueOption => Boolean(item))
}

function selectorPreviewText(value: unknown): string {
  if (typeof value === 'string') return value
  try {
    return JSON.stringify(value)
  } catch {
    return stringFromUnknown(value)
  }
}

function selectorElementValueOptions(attributes: Record<string, unknown>, currentValues: unknown = [], result?: ProtoRpaElementSelectorResult | null): SelectorAttributeValueOption[] {
  const options: SelectorAttributeValueOption[] = [
    { value: 'text', label: '文本 text', preview: selectorElementValuePreview('text', attributes, result) },
    { value: 'attributes', label: '全部属性对象', preview: selectorElementValuePreview('attributes', attributes, result) },
    { value: 'object', label: '完整元素对象', preview: selectorElementValuePreview('object', attributes, result) },
    { value: 'html', label: '外层 HTML', preview: selectorElementValuePreview('html', attributes, result) },
    { value: 'innerHtml', label: '内部 HTML', preview: selectorElementValuePreview('innerHtml', attributes, result) },
    { value: 'cssSelector', label: 'CSS Selector', preview: selectorElementValuePreview('cssSelector', attributes, result) },
    { value: 'xpath', label: 'XPath', preview: selectorElementValuePreview('xpath', attributes, result) },
  ]
  const seen = new Set(options.map(option => option.value))
  Object.entries(attributes).forEach(([name, value]) => {
    const key = name.startsWith('attr:') || name.startsWith('child:') || ['text', 'attributes', 'object', 'html', 'innerHtml', 'cssSelector', 'xpath'].includes(name)
      ? name
      : `attr:${name}`
    if (!name || seen.has(key)) return
    seen.add(key)
    const preview = stringFromUnknown(value).trim()
    options.push({ value: key, label: name === key ? selectorElementValueFallbackLabel(key) : name, preview })
  })
  selectorDescendantAttributeOptions(result).forEach(option => {
    if (seen.has(option.value)) return
    seen.add(option.value)
    options.push(option)
  })
  normalizeSelectorElementValues(currentValues, attributes).forEach(normalizedCurrent => {
    if (!normalizedCurrent || seen.has(normalizedCurrent)) return
    seen.add(normalizedCurrent)
    const attrName = selectorElementAttributeName(normalizedCurrent)
    options.push({
      value: normalizedCurrent,
      label: attrName || selectorElementValueFallbackLabel(normalizedCurrent),
      preview: selectorElementValuePreview(normalizedCurrent, attributes, result),
    })
  })
  return options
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
      }
    }),
    pendingField: capture.pendingField ? cloneConfig(capture.pendingField) : null,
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
    nodeLabel: selectedNode ? (selectedNode.label || blockTemplateFor(selectedNode.type).label) : '',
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
  if (!selector) return null
  return {
    selector,
    kind: selectorCandidateKind(stringFromUnknown(node.config.itemFindBy) || 'cssSelector'),
  }
}

function selectorResultLooksClickable(result: ProtoRpaElementSelectorResult): boolean {
  const tagName = stringFromUnknown(result.tagName).toLowerCase()
  const attributes = recordFromUnknown(result.attributes)
  const role = stringFromUnknown(attributes.role).toLowerCase()
  if (['a', 'button', 'summary', 'option', 'select'].includes(tagName)) return true
  if (tagName === 'input' && ['button', 'submit', 'radio', 'checkbox'].includes(stringFromUnknown(attributes.type).toLowerCase())) return true
  if (role === 'button' || role === 'link' || role === 'menuitem' || role === 'tab') return true
  return Boolean(stringFromUnknown(attributes.href) || stringFromUnknown(attributes.onclick) || stringFromUnknown(attributes['data-click']) || stringFromUnknown(attributes['data-href']))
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
    cssSelector: result.cssSelector || '',
    xpath: result.xpath || '',
    tagName: result.tagName || '',
    text: result.text || '',
    attributes: cloneConfig(result.attributes || {}),
    pageUrl: result.pageUrl || '',
    pageTitle: result.pageTitle || '',
    frameUrl: result.frameUrl || '',
    coordinateSpace: result.coordinateSpace || '',
    stabilityScore: result.stabilityScore || 0,
    boundingRect: cloneConfig(result.boundingRect || {}),
    framePath: cloneConfig(result.framePath || []),
    shadowPath: cloneConfig(result.shadowPath || []),
    selectorAction: cloneConfig(result.selectorAction || {}),
    selectorCandidates: selectorCandidateSnapshots(result.selectorCandidates || []),
    target: selectorTargetSnapshot(result),
  }
}

function selectorRepairRecord(
  node: WorkflowNode,
  target: SelectorWriteTarget,
  findBy: SelectorValueKind,
  selectorValue: string,
  result: ProtoRpaElementSelectorResult,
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
    pageUrl: repair.pageUrl || result.pageUrl || '',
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
  return candidates.slice(0, 10).map(candidate => ({
    kind: candidate.kind || '',
    label: candidate.label || '',
    selector: candidate.selector || '',
    count: candidate.count || 0,
    score: candidate.score || 0,
    stability: candidate.stability || '',
    rects: cloneConfig(candidate.rects || []),
    framePath: cloneConfig(candidate.framePath || []),
    shadowPath: cloneConfig(candidate.shadowPath || []),
    selectorAction: cloneConfig(candidate.selectorAction || {}),
  }))
}

function selectorTargetSnapshot(result: ProtoRpaElementSelectorResult): WorkflowNodeConfig {
  return {
    targetId: result.targetId || '',
    targetUrl: result.targetUrl || '',
    targetTitle: result.targetTitle || '',
    targetType: result.targetType || '',
    frameUrl: result.frameUrl || '',
    pageUrl: result.pageUrl || '',
    pageTitle: result.pageTitle || '',
  }
}

function selectorRepairSelectorFromConfig(config: Record<string, unknown>): { selector: string; selectorKey: string } {
  for (const key of ['selector', 'elementSelector', 'actionElSelector']) {
    const selector = stringFromUnknown(config[key])
    if (selector) return { selector, selectorKey: key }
  }
  return { selector: '', selectorKey: '' }
}

function clampNumber(value: number, min: number, max: number): number {
  return Math.min(max, Math.max(min, value))
}

function formatLogJson(value: unknown): string {
  try {
    const text = JSON.stringify(value, (_, item) => {
      if (typeof item === 'string' && item.length > 1200) {
        return `${item.slice(0, 1200)}...（已截断 ${item.length} 字符）`
      }
      return item
    }, 2)
    if (text.length > 5000) return `${text.slice(0, 5000)}\n...（日志内容已截断）`
    return text
  } catch {
    return String(value ?? '')
  }
}

function resolveDesignerStorage(snapshot: ProtoRpaDesignerStorageSnapshot | null, run: ProtoRpaDesignerRunResult | null): Record<string, unknown> {
  const snapshotStorage = recordFromUnknown(snapshot?.storage)
  if (Object.keys(snapshotStorage).length > 0) return snapshotStorage

  const variables = recordFromUnknown(run?.variables)
  if (Object.keys(variables).length === 0) return {}

  const userVariables: Record<string, unknown> = {}
  Object.entries(variables).forEach(([key, value]) => {
    if (!key.startsWith('__')) userVariables[key] = value
  })

  return {
    variables: userVariables,
    allVariables: variables,
    table: variables.__table,
    loops: variables.__loops,
    clickTargetPools: variables.__clickTargetPools,
    detailResults: variables.__detailResults,
    lastSkus: variables.__lastSkus,
    workflows: variables.__workflows,
    notifications: variables.__notifications,
    waitConnections: variables.__waitConnections,
    globalData: variables.__globalData,
    credentials: variables.__credentials,
    dataColumns: variables.__dataColumns,
  }
}

function maskStorageCredentials(credentials: Record<string, unknown>): Record<string, unknown> {
  const out: Record<string, unknown> = {}
  Object.entries(credentials).forEach(([key, value]) => {
    if (value && typeof value === 'object') {
      out[key] = '[已隐藏]'
      return
    }
    const text = String(value ?? '')
    out[key] = text ? `${'*'.repeat(Math.min(8, Math.max(4, text.length)))} (${text.length} 字符)` : ''
  })
  return out
}

function storageVersionSourceText(source: string): string {
  if (source === 'run') return '运行'
  if (source === 'restore') return '回滚'
  if (source === 'import') return '导入'
  return '手动'
}

function storageVersionBadgeVariant(source: string): 'default' | 'success' | 'error' | 'warning' | 'info' {
  if (source === 'run') return 'success'
  if (source === 'restore') return 'warning'
  if (source === 'import') return 'info'
  return 'default'
}

function formatStorageBytes(value: number): string {
  if (!Number.isFinite(value) || value <= 0) return '0 B'
  if (value < 1024) return `${value} B`
  const kb = value / 1024
  if (kb < 1024) return `${kb.toFixed(kb >= 10 ? 0 : 1)} KB`
  const mb = kb / 1024
  return `${mb.toFixed(mb >= 10 ? 0 : 1)} MB`
}

function storageVariableRowsFromRecord(variables: Record<string, unknown>): StorageVariableRow[] {
  return Object.entries(variables)
    .filter(([key]) => key && !key.startsWith('__'))
    .sort(([left], [right]) => left.localeCompare(right))
    .map(([key, value]) => ({
      id: makeShortID('storage-var'),
      key,
      valueText: formatStorageEditableJson(value),
    }))
}

function storageVariablesFromRows(rows: StorageVariableRow[]): Record<string, unknown> {
  const out: Record<string, unknown> = {}
  const seen = new Set<string>()
  rows.forEach((row, index) => {
    const key = row.key.trim()
    if (!key) throw new Error(`第 ${index + 1} 个变量缺少变量名`)
    if (key.startsWith('__')) throw new Error(`变量 ${key} 是内部变量，请在对应 JSON 区域编辑`)
    if (seen.has(key)) throw new Error(`变量名重复：${key}`)
    seen.add(key)
    out[key] = parseStorageJsonValue(row.valueText, `变量 ${key}`)
  })
  return out
}

function storageFromImportFile(value: unknown): Record<string, unknown> {
  const root = recordFromUnknown(value)
  if (Object.keys(root).length === 0) throw new Error('导入文件必须是 JSON 对象')
  const storage = root.storage && typeof root.storage === 'object' && !Array.isArray(root.storage)
    ? root.storage as Record<string, unknown>
    : root
  return normalizeStorageImportPayload(storage)
}

function normalizeStorageImportPayload(value: Record<string, unknown>): Record<string, unknown> {
  const variables = recordFromUnknown(value.variables)
  const allVariables = recordFromUnknown(value.allVariables)
  const fallbackVariables = Object.fromEntries(Object.entries(allVariables).filter(([key]) => !key.startsWith('__')))
  const clickTargetPools = Object.keys(recordFromUnknown(value.clickTargetPools)).length > 0
    ? recordFromUnknown(value.clickTargetPools)
    : recordFromUnknown(allVariables.__clickTargetPools)
  const detailResults = arrayFromUnknown(value.detailResults).length > 0
    ? arrayFromUnknown(value.detailResults)
    : arrayFromUnknown(allVariables.__detailResults)
  const lastSkus = arrayFromUnknown(value.lastSkus).length > 0
    ? arrayFromUnknown(value.lastSkus)
    : arrayFromUnknown(allVariables.__lastSkus)
  return {
    variables: Object.keys(variables).length > 0 ? variables : fallbackVariables,
    table: arrayFromUnknown(value.table),
    loops: recordFromUnknown(value.loops),
    clickTargetPools,
    detailResults,
    lastSkus,
    workflows: recordFromUnknown(value.workflows),
    notifications: arrayFromUnknown(value.notifications),
    waitConnections: recordFromUnknown(value.waitConnections),
    globalData: recordFromUnknown(value.globalData),
    credentials: recordFromUnknown(value.credentials),
    dataColumns: arrayFromUnknown(value.dataColumns),
  }
}

function parseStorageJsonTextSafe(value: string, kind: 'array' | 'object'): unknown[] | Record<string, unknown> {
  try {
    const parsed = JSON.parse(value || (kind === 'array' ? '[]' : '{}')) as unknown
    if (kind === 'array') return arrayFromUnknown(parsed)
    return recordFromUnknown(parsed)
  } catch {
    return kind === 'array' ? [] : {}
  }
}

function summarizeClickTargetPools(value: unknown): {
  poolCount: number
  totalTargets: number
  currentIndex: number
  pending: number
  running: number
  done: number
  failed: number
  skipped: number
} {
  const pools = recordFromUnknown(value)
  const summary = {
    poolCount: Object.keys(pools).length,
    totalTargets: 0,
    currentIndex: 0,
    pending: 0,
    running: 0,
    done: 0,
    failed: 0,
    skipped: 0,
  }
  Object.values(pools).forEach(poolValue => {
    const pool = recordFromUnknown(poolValue)
    const targets = arrayFromUnknown(pool.targets)
    const index = Math.max(0, Math.min(numberFromUnknown(pool.index, 0), targets.length))
    summary.currentIndex += index
    summary.totalTargets += targets.length
    targets.forEach(targetValue => {
      const status = stringFromUnknown(recordFromUnknown(targetValue).status).trim().toLowerCase() || 'pending'
      if (status === 'running') summary.running += 1
      else if (status === 'done' || status === 'clicked') summary.done += 1
      else if (status === 'failed') summary.failed += 1
      else if (status === 'skipped') summary.skipped += 1
      else summary.pending += 1
    })
  })
  return summary
}

function summarizeDetailResults(value: unknown): { itemCount: number; skuCount: number; disabledCount: number } {
  const items = arrayFromUnknown(value)
  let skuCount = 0
  let disabledCount = 0
  items.forEach(itemValue => {
    const item = recordFromUnknown(itemValue)
    const skus = arrayFromUnknown(item.skus)
    skuCount += skus.length
    skus.forEach(skuValue => {
      if (configToBool(recordFromUnknown(skuValue).disabled)) disabledCount += 1
    })
  })
  return { itemCount: items.length, skuCount, disabledCount }
}

function summarizeSkuRows(value: unknown): { rowCount: number; disabledCount: number; fieldCount: number } {
  const rows = arrayFromUnknown(value)
  const fields = new Set<string>()
  let disabledCount = 0
  rows.forEach(rowValue => {
    const row = recordFromUnknown(rowValue)
    Object.keys(row).forEach(key => fields.add(key))
    if (configToBool(row.disabled)) disabledCount += 1
  })
  return { rowCount: rows.length, disabledCount, fieldCount: fields.size }
}

function parseStorageJsonValue(value: string, label: string): unknown {
  const text = value.trim()
  if (!text) return ''
  try {
    return JSON.parse(text)
  } catch {
    throw new Error(`${label} 的值不是合法 JSON`)
  }
}

function parseStorageJsonText(value: string, label: string, kind: 'array' | 'object'): unknown[] | Record<string, unknown> {
  const text = value.trim()
  const fallback = kind === 'array' ? [] : {}
  if (!text) return fallback
  let parsed: unknown
  try {
    parsed = JSON.parse(text)
  } catch {
    throw new Error(`${label} 不是合法 JSON`)
  }
  if (kind === 'array') {
    if (!Array.isArray(parsed)) throw new Error(`${label} 必须是数组 JSON`)
    return parsed
  }
  if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
    throw new Error(`${label} 必须是对象 JSON`)
  }
  return parsed as Record<string, unknown>
}

function formatStorageEditableJson(value: unknown): string {
  try {
    return JSON.stringify(value ?? (Array.isArray(value) ? [] : {}), null, 2)
  } catch {
    return 'null'
  }
}

function storageEditorItemCount(value: string, kind: 'array' | 'object'): number {
  try {
    const parsed = JSON.parse(value || (kind === 'array' ? '[]' : '{}')) as unknown
    if (kind === 'array') return Array.isArray(parsed) ? parsed.length : 0
    return parsed && typeof parsed === 'object' && !Array.isArray(parsed) ? Object.keys(parsed as Record<string, unknown>).length : 0
  } catch {
    return 0
  }
}

function recordFromUnknown(value: unknown): Record<string, unknown> {
  if (!value || typeof value !== 'object' || Array.isArray(value)) return {}
  return value as Record<string, unknown>
}

function dynamicCaptureRecordFromValue(value: unknown): WorkflowNodeConfig {
  if (typeof value === 'string' && value.trim()) {
    try {
      return recordFromUnknown(JSON.parse(value))
    } catch {
      return {}
    }
  }
  return { ...recordFromUnknown(value) }
}

function arrayFromUnknown(value: unknown): unknown[] {
  return Array.isArray(value) ? value : []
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
  const type = normalizeBlockType(raw.type)
  const rawConfig = toConfigRecord(raw.config)
  const config = {
    ...cloneConfig(blockTemplateFor(type).defaultConfig),
    ...rawConfig,
  }
  return {
    id: typeof raw.id === 'string' && raw.id ? raw.id : makeNodeID(type),
    type,
    label: typeof raw.label === 'string' && raw.label ? raw.label : blockTemplateFor(type).label,
    x: typeof raw.x === 'number' ? raw.x : 120,
    y: typeof raw.y === 'number' ? raw.y : 120,
    config: normalizeNodeConfigForType(type, config, rawConfig),
  }
}

function normalizeNodeConfigForType(type: RpaBlockType, config: WorkflowNodeConfig, rawConfig: WorkflowNodeConfig): WorkflowNodeConfig {
  if (type !== 'element-scroll') return config
  const scrollStrategy = configToText(rawConfig.scrollStrategy || rawConfig.scrollMode).trim()
  const withStrategy = scrollStrategy
    ? { ...config, scrollStrategy: scrollStrategy === 'continuous' || scrollStrategy === 'controlled' || scrollStrategy === 'single' ? scrollStrategy : 'single' }
    : configToBool(rawConfig.continuousScroll)
      ? { ...config, scrollStrategy: 'continuous' }
      : { ...config, scrollStrategy: configToText(config.scrollStrategy || 'single') || 'single' }
  if (configToText(rawConfig.scrollTarget).trim()) return withStrategy
  const selector = configToText(config.selector).trim().toLowerCase()
  const pageSelectors = new Set(['', 'html', 'body', 'document', 'window', 'document.scrollingelement'])
  return {
    ...withStrategy,
    scrollTarget: pageSelectors.has(selector) ? 'page' : 'element',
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
    label: typeof raw.label === 'string' ? raw.label : '',
    condition: typeof raw.condition === 'string' ? raw.condition : '',
    edgeType: normalizeEdgeType(raw.edgeType),
    pathStrategy: normalizeEdgePathStrategy(raw.pathStrategy),
    description: typeof raw.description === 'string' ? raw.description : '',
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

function appendRecordedEventsToDefinition(definition: WorkflowDefinition, events: ProtoRpaDesignerRecorderEvent[], appliedIds: Set<string>): RecorderAppendResult {
  const nodes = [...definition.nodes]
  const edges = [...definition.edges]
  const nextAppliedIds: string[] = []
  let previousNodeId = nodes[nodes.length - 1]?.id || ''
  let lastNodeId = ''
  let addedCount = 0
  let lastAcceptedEventTime = 0
  const startX = Math.max(16, (nodes.reduce((max, node) => Math.max(max, node.x), 120) || 120) + 260)

  function appendDraftNode(draft: { type: RpaBlockType; label: string; config: WorkflowNodeConfig }, recordedEvent?: ProtoRpaDesignerRecorderEvent, recordedEventIdValue = '') {
    const position = recordedNodePosition(startX, addedCount)
    const template = blockTemplateFor(draft.type)
    const recordedEventConfig = recordedEvent ? recordedEventConfigPatch(recordedEvent, recordedEventIdValue) : {}
    const node: WorkflowNode = {
      id: makeNodeID(draft.type),
      type: draft.type,
      label: draft.label || template.label,
      x: position.x,
      y: position.y,
      config: {
        ...cloneConfig(template.defaultConfig),
        ...draft.config,
        ...recordedEventConfig,
      },
    }
    nodes.push(node)
    if (previousNodeId && !edges.some(edge => edge.source === previousNodeId && edge.target === node.id)) {
      edges.push({
        id: `edge-${previousNodeId}-${node.id}-${Date.now()}-${addedCount}`,
        source: previousNodeId,
        target: node.id,
        edgeType: 'normal',
        pathStrategy: 'bezier',
      })
    }
    previousNodeId = node.id
    lastNodeId = node.id
    addedCount += 1
  }

  events.forEach((event, eventIndex) => {
    const eventId = recordedEventId(event, eventIndex)
    if (appliedIds.has(eventId)) return
    const draft = workflowNodeDraftFromRecordedEvent(event)
    if (!draft) return
    const eventTime = Date.parse(event.timestamp || '')
    if (Number.isFinite(eventTime) && lastAcceptedEventTime > 0) {
      const gapMs = eventTime - lastAcceptedEventTime
      if (gapMs >= 1500) {
        const waitMs = clamp(Math.round(gapMs / 100) * 100, 500, 60000)
        appendDraftNode({
          type: 'delay',
          label: '录制等待',
          config: {
            time: waitMs,
            description: `根据录制操作间隔自动生成，等待 ${waitMs} 毫秒。`,
          },
        })
      }
    }
    appendDraftNode(draft, event, eventId)
    if (Number.isFinite(eventTime)) lastAcceptedEventTime = eventTime
    nextAppliedIds.push(eventId)
  })

  return {
    definition: { ...definition, nodes, edges },
    addedCount,
    lastNodeId,
    appliedEventIds: nextAppliedIds,
  }
}

function recordedEventConfigPatch(event: ProtoRpaDesignerRecorderEvent, eventId: string): WorkflowNodeConfig {
  const patch: WorkflowNodeConfig = {
    recordedEvent: recordedEventSummary(event, eventId),
    recordingProvenance: recordedEventProvenance(event, eventId),
  }
  const selector = recordedEventSelector(event)
  if (selector.selector) {
    patch.lastSelectorPick = recordedEventSelectorPickSnapshot(event, selector, eventId)
    patch.selectorCandidates = selectorCandidateSnapshots(event.selectorCandidates || [])
    patch.selectorBoundingRect = cloneConfig(event.boundingRect || {})
    patch.selectorTarget = recordedEventTargetSnapshot(event)
    patch.selectorCoordinateSpace = event.coordinateSpace || ''
    if (Object.keys(event.selectorAction || {}).length > 0) patch.selectorAction = cloneConfig(event.selectorAction || {})
  }
  return patch
}

function recordedEventSummary(event: ProtoRpaDesignerRecorderEvent, eventId: string): WorkflowNodeConfig {
  return {
    id: eventId,
    rawId: event.id || '',
    type: event.type || '',
    timestamp: event.timestamp || '',
    url: event.url || '',
    title: event.title || '',
    targetId: event.targetId || '',
    targetType: event.targetType || '',
  }
}

function recordedEventProvenance(event: ProtoRpaDesignerRecorderEvent, eventId: string): WorkflowNodeConfig {
  return {
    id: eventId,
    rawEventId: event.id || '',
    source: 'recorder',
    type: event.type || '',
    timestamp: event.timestamp || '',
    url: event.url || '',
    title: event.title || '',
    target: recordedEventTargetSnapshot(event),
    coordinateSpace: event.coordinateSpace || '',
    frameOffset: cloneConfig(event.frameOffset || {}),
    framePath: cloneConfig(event.framePath || []),
    shadowPath: cloneConfig(event.shadowPath || []),
    selector: event.selector || event.cssSelector || '',
    cssSelector: event.cssSelector || '',
    xpath: event.xpath || '',
    findBy: event.findBy || 'cssSelector',
    attributes: cloneConfig(event.attributes || {}),
    boundingRect: cloneConfig(event.boundingRect || {}),
    selectorCandidates: selectorCandidateSnapshots(event.selectorCandidates || []),
    selectorAction: cloneConfig(event.selectorAction || {}),
  }
}

function recordedEventSelectorPickSnapshot(
  event: ProtoRpaDesignerRecorderEvent,
  selector: { selector: string; findBy: SelectorValueKind },
  eventId: string,
): WorkflowNodeConfig {
  return {
    pickedAt: event.timestamp || new Date().toISOString(),
    source: 'recorder',
    eventId,
    selectorKey: 'selector',
    findBy: selector.findBy,
    selector: selector.selector,
    cssSelector: event.cssSelector || event.selector || '',
    xpath: event.xpath || '',
    tagName: event.tagName || '',
    text: event.text || '',
    attributes: cloneConfig(event.attributes || {}),
    pageUrl: event.url || '',
    pageTitle: event.title || '',
    frameUrl: event.url || '',
    coordinateSpace: event.coordinateSpace || '',
    boundingRect: cloneConfig(event.boundingRect || {}),
    framePath: cloneConfig(event.framePath || []),
    shadowPath: cloneConfig(event.shadowPath || []),
    selectorAction: cloneConfig(event.selectorAction || {}),
    selectorCandidates: selectorCandidateSnapshots(event.selectorCandidates || []),
    target: recordedEventTargetSnapshot(event),
  }
}

function recordedEventTargetSnapshot(event: ProtoRpaDesignerRecorderEvent): WorkflowNodeConfig {
  return {
    targetId: event.targetId || '',
    targetUrl: event.targetUrl || '',
    targetTitle: event.targetTitle || '',
    targetType: event.targetType || '',
    pageUrl: event.url || '',
    pageTitle: event.title || '',
  }
}

function recordedEventId(event: ProtoRpaDesignerRecorderEvent, index: number): string {
  const targetPrefix = event.targetId ? `${event.targetId}:` : ''
  return event.id || `${targetPrefix}${event.type || 'event'}-${event.timestamp || index}-${index}`
}

function mergeRecorderEvents(current: ProtoRpaDesignerRecorderEvent[], incoming: ProtoRpaDesignerRecorderEvent[]): ProtoRpaDesignerRecorderEvent[] {
  const map = new Map<string, ProtoRpaDesignerRecorderEvent>()
  current.forEach((event, index) => map.set(recordedEventId(event, index), event))
  incoming.forEach((event, index) => map.set(recordedEventId(event, index), event))
  return Array.from(map.values()).sort((left, right) => recorderEventTime(left) - recorderEventTime(right))
}

function recorderEventTime(event: ProtoRpaDesignerRecorderEvent): number {
  const value = Date.parse(event.timestamp || '')
  return Number.isFinite(value) ? value : 0
}

function recordedNodePosition(startX: number, index: number): { x: number; y: number } {
  const columnStep = 260
  const x = Math.max(16, startX + index * columnStep)
  const y = 160
  return { x, y }
}

function workflowNodeDraftFromRecordedEvent(event: ProtoRpaDesignerRecorderEvent): { type: RpaBlockType; label: string; config: WorkflowNodeConfig } | null {
  const type = event.type || ''
  if (type === 'open-page' || type === 'url-change') {
    const url = (event.url || '').trim()
    if (!url || url === 'about:blank') return null
    return {
      type: 'new-tab',
      label: type === 'url-change' ? '录制跳转' : '录制打开页面',
      config: {
        url,
        active: true,
        waitTabLoaded: true,
        updatePrevTab: false,
        description: recorderEventDescription(event),
      },
    }
  }
  if (type === 'click') {
    const selector = recordedEventSelector(event)
    if (!selector.selector) return null
    return {
      type: 'event-click',
      label: '录制点击',
      config: {
        selector: selector.selector,
        findBy: selector.findBy,
        waitForSelector: true,
        waitSelectorTimeout: 5000,
        markEl: false,
        multiple: false,
        framePath: event.framePath || [],
        shadowPath: event.shadowPath || [],
        description: recorderEventDescription(event),
      },
    }
  }
  if (type === 'input' || type === 'change') {
    const selector = recordedEventSelector(event)
    if (!selector.selector) return null
    const inputType = (event.inputType || '').toLowerCase()
    const formType = inputType === 'checkbox' || inputType === 'radio'
      ? inputType
      : inputType === 'select'
        ? 'select'
        : 'text-field'
    return {
      type: 'forms',
      label: formType === 'select' ? '录制选择' : formType === 'checkbox' || formType === 'radio' ? '录制勾选' : '录制输入',
      config: {
        selector: selector.selector,
        findBy: selector.findBy,
        waitForSelector: true,
        waitSelectorTimeout: 5000,
        type: formType,
        value: event.valueMasked ? '' : event.value || '',
        selected: event.checked,
        clearValue: true,
        selectOptionBy: formType === 'select' ? 'value' : 'value',
        optionPosition: event.selectedIndex !== undefined && event.selectedIndex >= 0 ? String(event.selectedIndex + 1) : '1',
        framePath: event.framePath || [],
        shadowPath: event.shadowPath || [],
        description: recorderEventDescription(event),
      },
    }
  }
  if (type === 'scroll') {
    return {
      type: 'element-scroll',
      label: '录制滚动',
      config: {
        scrollTarget: 'page',
        selector: '',
        findBy: 'cssSelector',
        waitForSelector: false,
        scrollX: event.scrollX || 0,
        scrollY: event.scrollY || 0,
        incX: false,
        incY: false,
        smooth: true,
        scrollIntoView: false,
        description: recorderEventDescription(event),
      },
    }
  }
  if (type === 'key') {
    const selector = recordedEventSelector(event)
    const key = (event.key || '').trim()
    if (!key) return null
    return {
      type: 'press-key',
      label: '录制按键',
      config: {
        selector: selector.selector,
        findBy: selector.findBy,
        action: 'press-key',
        keys: key,
        pressTime: '0',
        rawKey: event.rawKey || '',
        code: event.code || '',
        keyLocation: event.location || 0,
        keyCode: event.keyCode || 0,
        framePath: event.framePath || [],
        shadowPath: event.shadowPath || [],
        description: recorderEventDescription(event),
      },
    }
  }
  if (type === 'download-wait') {
    return {
      type: 'handle-download',
      label: '录制等待下载',
      config: {
        filename: event.downloadName || '',
        timeout: 20000,
        onConflict: 'uniquify',
        waitForDownload: true,
        downloadId: event.downloadGuid || event.href || '',
        description: recorderEventDescription(event),
      },
    }
  }
  if (type === 'screenshot') {
    return {
      type: 'take-screenshot',
      label: '录制截屏',
      config: {
        fileName: '',
        ext: 'png',
        quality: 100,
        fullPage: Boolean(event.fullPage),
        saveToComputer: true,
        captureActiveTab: event.captureActiveTab !== false,
        description: recorderEventDescription(event),
      },
    }
  }
  return null
}

function recordedEventSelector(event: ProtoRpaDesignerRecorderEvent): { selector: string; findBy: SelectorValueKind } {
  if (event.selector || event.cssSelector) {
    return { selector: event.selector || event.cssSelector || '', findBy: 'cssSelector' }
  }
  if (event.xpath) {
    return { selector: event.xpath, findBy: 'xpath' }
  }
  return { selector: '', findBy: 'cssSelector' }
}

function recorderEventDescription(event: ProtoRpaDesignerRecorderEvent): string {
  const parts = [
    `录制事件：${recorderEventTypeText(event.type)}`,
    event.key ? `按键：${event.key}` : '',
    event.rawKey && event.rawKey !== event.key ? `原始按键：${event.rawKey}` : '',
    event.code ? `键位：${event.code}${event.location ? ` / location ${event.location}` : ''}` : '',
    event.text ? `文本：${event.text}` : '',
    event.href ? `下载链接：${event.href}` : '',
    event.downloadName ? `下载文件名：${event.downloadName}` : '',
    event.downloadGuid ? `下载 GUID：${event.downloadGuid}` : '',
    event.downloadState ? `下载状态：${recorderDownloadStateText(event.downloadState)}` : '',
    event.receivedBytes || event.totalBytes ? `下载大小：${formatRecorderDownloadBytes(event.receivedBytes || 0)} / ${event.totalBytes ? formatRecorderDownloadBytes(event.totalBytes) : '-'}` : '',
    event.coordinateSpace ? `坐标空间：${event.coordinateSpace}` : '',
    event.targetTitle || event.targetUrl ? recorderEventTargetText(event) : '',
    event.url ? `页面：${event.url}` : '',
  ].filter(Boolean)
  return parts.join('\n')
}

function recorderDownloadStateText(state: string): string {
  const labels: Record<string, string> = {
    started: '已开始',
    inProgress: '下载中',
    completed: '已完成',
    canceled: '已取消',
    cancelled: '已取消',
  }
  return labels[state] || state
}

function formatRecorderDownloadBytes(value: number): string {
  if (!Number.isFinite(value) || value <= 0) return '0 B'
  if (value >= 1024 * 1024) return `${(value / 1024 / 1024).toFixed(1)} MB`
  if (value >= 1024) return `${(value / 1024).toFixed(1)} KB`
  return `${Math.round(value)} B`
}

function recorderEventTargetText(event: ProtoRpaDesignerRecorderEvent): string {
  const title = (event.targetTitle || event.title || '').trim()
  const url = (event.targetUrl || event.url || '').trim()
  const targetType = event.targetType ? `${event.targetType} / ` : ''
  if (title && url) return `来源：${targetType}${title}`
  if (title) return `来源：${targetType}${title}`
  if (url) return `来源：${targetType}${url}`
  if (event.targetId) return `来源：${targetType}${event.targetId}`
  return '来源：当前标签页'
}

function recorderEventTypeText(type: string): string {
  const labels: Record<string, string> = {
    'open-page': '打开页面',
    'url-change': 'URL 变化',
    click: '点击',
    input: '输入',
    change: '变更',
    scroll: '滚动',
    key: '按键',
    'download-wait': '等待下载',
    screenshot: '截屏',
  }
  return labels[type] || type || '未知'
}

function blockTemplateFor(type: RpaBlockType): BlockTemplate {
  return blockTemplates.find(template => template.type === normalizeBlockType(type)) || blockTemplates[0]
}

function resolveSelectedNodeAfterHistory(definition: WorkflowDefinition, selectedNodeId: string): string {
  if (selectedNodeId && definition.nodes.some(node => node.id === selectedNodeId)) return selectedNodeId
  return definition.nodes[0]?.id || ''
}

function normalizeBlockType(value: unknown): RpaBlockType {
  const rawType = typeof value === 'string' ? value : ''
  const aliased = legacyBlockTypeAliases[rawType] || rawType
  return blockTemplates.some(template => template.type === aliased) ? aliased : 'new-tab'
}

function nodeLabel(definition: WorkflowDefinition, nodeId: string): string {
  return definition.nodes.find(node => node.id === nodeId)?.label || nodeId
}

function isNodeDisabled(node: WorkflowNode): boolean {
  return configToBool(node.config.disableBlock)
}

function isNodeBreakpoint(node: WorkflowNode): boolean {
  return configToBool(node.config.debugBreakpoint)
}

function nodeNote(node: WorkflowNode): string {
  return configToText(node.type === 'note' ? node.config.note : node.config.description || node.config.note || '').trim()
}

function makeNodeID(type: string): string {
  return `${type.replace(/[^a-zA-Z0-9]/g, '-')}-${Date.now()}-${Math.random().toString(16).slice(2, 8)}`
}

function makeShortID(prefix: string): string {
  return `${prefix}-${Math.random().toString(36).slice(2, 7)}`
}

function clamp(value: number, min: number, max: number): number {
  return Math.max(min, Math.min(max, value))
}

function workflowCanvasSize(nodes: WorkflowNode[], extraPoints: Array<{ x: number; y: number } | null | undefined> = []): CanvasSize {
  let minX = 0
  let minY = 0
  let maxX = canvasWidth
  let maxY = canvasHeight
  for (const node of nodes) {
    if (node.x < 0) minX = Math.min(minX, node.x - canvasExpansionPaddingX)
    if (node.y < 0) minY = Math.min(minY, node.y - canvasExpansionPaddingY)
    maxX = Math.max(maxX, node.x + workflowNodeWidth + canvasExpansionPaddingX)
    maxY = Math.max(maxY, node.y + workflowNodeHeight + canvasExpansionPaddingY)
  }
  for (const point of extraPoints) {
    if (!point) continue
    if (point.x < 0) minX = Math.min(minX, point.x - canvasExpansionPaddingX)
    if (point.y < 0) minY = Math.min(minY, point.y - canvasExpansionPaddingY)
    maxX = Math.max(maxX, point.x + canvasExpansionPaddingX)
    maxY = Math.max(maxY, point.y + canvasExpansionPaddingY)
  }
  const left = Math.floor(minX)
  const top = Math.floor(minY)
  const right = Math.ceil(Math.max(canvasWidth, maxX))
  const bottom = Math.ceil(Math.max(canvasHeight, maxY))
  return {
    width: Math.max(canvasWidth, right - left),
    height: Math.max(canvasHeight, bottom - top),
    left,
    top,
    offsetX: -left,
    offsetY: -top,
  }
}

function roundZoom(value: number): number {
  return Math.round(value * 100) / 100
}

function normalizeEdgeType(value: unknown): WorkflowEdgeType {
  return edgeTypeOptions.some(option => option.value === value) ? value as WorkflowEdgeType : 'normal'
}

function normalizeEdgePathStrategy(value: unknown): WorkflowEdgePathStrategy {
  return edgePathStrategyOptions.some(option => option.value === value) ? value as WorkflowEdgePathStrategy : 'bezier'
}

function defaultWorkflowEdgeType(sourceNode?: WorkflowNode, _targetNode?: WorkflowNode): WorkflowEdgeType {
  if (workflowNodeUsesControlFlowPorts(sourceNode)) {
    return 'condition-true'
  }
  return 'normal'
}

function workflowNodeOutputPortY(node: WorkflowNode, edgeType?: WorkflowEdgeType): number {
  if (!workflowNodeUsesControlFlowPorts(node)) return workflowNodePortY
  if (edgeType === 'condition-false' || edgeType === 'fallback') return workflowNodeControlFalsePortY
  if (edgeType === 'condition-true') return workflowNodeControlTruePortY
  return workflowNodePortY
}

function workflowNodeUsesControlFlowPorts(node?: WorkflowNode | null): boolean {
  if (!node) return false
  if (controlFlowBlockTypes.has(node.type)) return true
  if (node.type !== 'event-click') return false
  const clickMode = String(node.config?.clickMode || node.config?.mode || node.config?.listClickMode || '').trim().toLowerCase()
  return ['loop', 'loop-target', 'loop-targets', 'target-loop', 'list-loop'].includes(clickMode)
}

function edgePathD(edge: Pick<RenderedEdge, 'startX' | 'startY' | 'endX' | 'endY' | 'midX' | 'pathStrategy'>): string {
  const strategy = edge.pathStrategy || 'bezier'
  if (strategy === 'straight') {
    return `M ${edge.startX} ${edge.startY} L ${edge.endX} ${edge.endY}`
  }
  if (strategy === 'step') {
    return `M ${edge.startX} ${edge.startY} L ${edge.midX} ${edge.startY} L ${edge.midX} ${edge.endY} L ${edge.endX} ${edge.endY}`
  }
  return `M ${edge.startX} ${edge.startY} C ${edge.midX} ${edge.startY}, ${edge.midX} ${edge.endY}, ${edge.endX} ${edge.endY}`
}

function edgeStrokeColor(edge: Pick<WorkflowEdge, 'edgeType'> & Partial<Pick<WorkflowEdge, 'id' | 'source' | 'target'>>): string {
  if (edge.edgeType === 'condition-true') return 'hsl(152 66% 40%)'
  if (edge.edgeType === 'condition-false') return 'hsl(352 78% 56%)'
  if (edge.edgeType === 'fallback') return 'hsl(36 88% 48%)'
  if (edge.edgeType === 'success') return 'hsl(204 76% 48%)'
  const hash = stableEdgeHash(`${edge.id || 'preview'}|${edge.source || ''}|${edge.target || ''}|${edge.edgeType || 'normal'}`)
  const hue = (hash * 137.508) % 360
  return `hsl(${Math.round(hue)} 76% 52%)`
}

function edgeStrokeDash(edge: Pick<WorkflowEdge, 'edgeType'>): string {
  if (edge.edgeType === 'fallback') return '7 6'
  if (edge.edgeType === 'condition-true') return '10 4'
  if (edge.edgeType === 'condition-false') return '3 6'
  if (edge.edgeType === 'normal') return '9 7'
  return '9 7'
}

function edgeMotionDuration(edge: WorkflowEdge): number {
  const hash = stableEdgeHash(`duration|${edge.id}|${edge.source}|${edge.target}`)
  return 1.2 + (hash % 5) * 0.12
}

function edgeMotionDelay(edge: WorkflowEdge): number {
  const hash = stableEdgeHash(`delay|${edge.id}|${edge.source}|${edge.target}`)
  return -((hash % 9) * 0.11)
}

function stableEdgeHash(value: string): number {
  let hash = 0
  for (let index = 0; index < value.length; index += 1) {
    hash = (hash * 31 + value.charCodeAt(index)) >>> 0
  }
  return hash
}

function edgeLabel(edge: WorkflowEdge): string {
  const explicit = (edge.label || '').trim()
  if (explicit) return explicit
  if (edge.edgeType === 'condition-true') return '真'
  if (edge.edgeType === 'condition-false') return '假'
  if (edge.edgeType === 'fallback') return 'fallback'
  if (edge.edgeType === 'success') return 'success'
  return ''
}

function edgeTypeLabel(value: unknown): string {
  const normalized = normalizeEdgeType(value)
  return edgeTypeOptions.find(option => option.value === normalized)?.label || normalized
}

function edgePathStrategyLabel(value: unknown): string {
  const normalized = normalizeEdgePathStrategy(value)
  return edgePathStrategyOptions.find(option => option.value === normalized)?.label || normalized
}

function normalizeSelectionRect(selection: CanvasSelectionState): CanvasRect {
  return {
    left: Math.min(selection.startX, selection.currentX),
    top: Math.min(selection.startY, selection.currentY),
    right: Math.max(selection.startX, selection.currentX),
    bottom: Math.max(selection.startY, selection.currentY),
  }
}

function selectionMoved(selection: CanvasSelectionState): boolean {
  return Math.abs(selection.currentX - selection.startX) > 3 || Math.abs(selection.currentY - selection.startY) > 3
}

function selectionBoxStyle(selection: CanvasSelectionState, canvasSize: CanvasSize): CSSProperties {
  const rect = normalizeSelectionRect(selection)
  return {
    left: rect.left + canvasSize.offsetX,
    top: rect.top + canvasSize.offsetY,
    width: Math.max(1, rect.right - rect.left),
    height: Math.max(1, rect.bottom - rect.top),
  }
}

function rectsIntersect(a: CanvasRect, b: CanvasRect): boolean {
  return a.left <= b.right && a.right >= b.left && a.top <= b.bottom && a.bottom >= b.top
}

function dataTransferHasType(dataTransfer: DataTransfer, type: string): boolean {
  return Array.from(dataTransfer.types).includes(type)
}

function automaCategoryForGroup(group: BlockGroupKey): string {
  const map: Record<BlockGroupKey, string> = {
    通用: 'general',
    浏览器: 'browser',
    'Web 点击互动': 'web-interaction',
    控制流: 'control-flow',
    数据: 'data',
  }
  return map[group]
}

function automaDocsUrl(type: string): string {
  return `https://docs.extension.automa.site/blocks/${encodeURIComponent(type)}.html`
}

function automaEditComponentName(type: string): string {
  return `Edit${type.split('-').filter(Boolean).map(capitalizeText).join('') || 'Block'}`
}

function automaRunnerHandlerName(type: string): string {
  const normalized = type.split('-').filter(Boolean).map((part, index) => index === 0 ? part : capitalizeText(part)).join('')
  return normalized || 'block'
}

function capitalizeText(value: string): string {
  return value ? `${value.charAt(0).toUpperCase()}${value.slice(1)}` : value
}

function loadBlockLibraryPinnedState(): BlockLibraryPinnedState {
  try {
    const raw = window.localStorage.getItem(blockLibraryStorageKey)
    if (!raw) return { favorites: [], pinned: [] }
    const parsed = JSON.parse(raw) as Partial<BlockLibraryPinnedState>
    return {
      favorites: Array.isArray(parsed.favorites) ? parsed.favorites.filter(isKnownBlockType) : [],
      pinned: Array.isArray(parsed.pinned) ? parsed.pinned.filter(isKnownBlockType) : [],
    }
  } catch {
    return { favorites: [], pinned: [] }
  }
}

function saveBlockLibraryPinnedState(value: BlockLibraryPinnedState) {
  try {
    window.localStorage.setItem(blockLibraryStorageKey, JSON.stringify({
      favorites: value.favorites.filter(isKnownBlockType),
      pinned: value.pinned.filter(isKnownBlockType),
    }))
  } catch {
    // 本地偏好保存失败不影响 workflow 设计。
  }
}

function recorderStorageKey(workflowId: string): string {
  return `${recorderStorageKeyPrefix}:${workflowId}`
}

function loadStoredRecorderState(workflowId: string, fallbackProfileId = ''): RecorderState {
  const empty: RecorderState = {
    profileId: fallbackProfileId,
    session: null,
    active: false,
    restoreRequested: false,
    events: [],
    appliedEventIds: [],
  }
  if (!workflowId) return empty
  try {
    const raw = window.localStorage.getItem(recorderStorageKey(workflowId))
    if (!raw) return empty
    const parsed = recordFromUnknown(JSON.parse(raw))
    const events = arrayFromUnknown(parsed.events)
      .map(item => normalizeStoredRecorderEvent(item))
      .filter(event => event.type)
      .slice(-300)
    const appliedEventIds = arrayFromUnknown(parsed.appliedEventIds)
      .map(item => typeof item === 'string' ? item : '')
      .filter(Boolean)
      .slice(-300)
    return {
      profileId: stringFromUnknown(parsed.profileId) || fallbackProfileId,
      session: null,
      active: false,
      restoreRequested: Boolean(parsed.active),
      events,
      appliedEventIds,
    }
  } catch {
    return empty
  }
}

function saveStoredRecorderState(workflowId: string, recorder: RecorderState) {
  if (!workflowId) return
  try {
    window.localStorage.setItem(recorderStorageKey(workflowId), JSON.stringify({
      profileId: recorder.profileId,
      active: recorder.active || recorder.restoreRequested,
      events: recorder.events.slice(-300),
      appliedEventIds: recorder.appliedEventIds.slice(-300),
      updatedAt: new Date().toISOString(),
    }))
  } catch {
    // 录制草稿保存失败不影响当前工作台操作。
  }
}

function normalizeStoredRecorderEvent(value: unknown): ProtoRpaDesignerRecorderEvent {
  const raw = recordFromUnknown(value)
  return {
    id: stringFromUnknown(raw.id),
    type: stringFromUnknown(raw.type),
    timestamp: stringFromUnknown(raw.timestamp),
    url: stringFromUnknown(raw.url),
    title: stringFromUnknown(raw.title),
    targetId: stringFromUnknown(raw.targetId),
    targetUrl: stringFromUnknown(raw.targetUrl),
    targetTitle: stringFromUnknown(raw.targetTitle),
    targetType: stringFromUnknown(raw.targetType),
    coordinateSpace: stringFromUnknown(raw.coordinateSpace),
    frameOffset: recordFromUnknown(raw.frameOffset) as ProtoRpaElementSelectorPathSegment,
    attributes: normalizeStoredStringRecord(raw.attributes),
    boundingRect: normalizeStoredRect(raw.boundingRect),
    selectorCandidates: normalizeStoredSelectorCandidates(raw.selectorCandidates),
    selectorAction: recordFromUnknown(raw.selectorAction),
    tagName: stringFromUnknown(raw.tagName),
    text: stringFromUnknown(raw.text),
    selector: stringFromUnknown(raw.selector),
    cssSelector: stringFromUnknown(raw.cssSelector),
    xpath: stringFromUnknown(raw.xpath),
    findBy: stringFromUnknown(raw.findBy),
    value: stringFromUnknown(raw.value),
    valueMasked: Boolean(raw.valueMasked),
    inputType: stringFromUnknown(raw.inputType),
    checked: Boolean(raw.checked),
    selectedIndex: raw.selectedIndex === undefined || raw.selectedIndex === null ? -1 : Number(raw.selectedIndex),
    scrollX: Number(raw.scrollX || 0),
    scrollY: Number(raw.scrollY || 0),
    key: stringFromUnknown(raw.key),
    code: stringFromUnknown(raw.code),
    rawKey: stringFromUnknown(raw.rawKey),
    location: Number(raw.location || 0),
    keyCode: Number(raw.keyCode || 0),
    ctrlKey: Boolean(raw.ctrlKey),
    altKey: Boolean(raw.altKey),
    shiftKey: Boolean(raw.shiftKey),
    metaKey: Boolean(raw.metaKey),
    href: stringFromUnknown(raw.href),
    downloadName: stringFromUnknown(raw.downloadName),
    downloadGuid: stringFromUnknown(raw.downloadGuid),
    downloadSource: stringFromUnknown(raw.downloadSource),
    downloadState: stringFromUnknown(raw.downloadState),
    receivedBytes: Number(raw.receivedBytes || 0),
    totalBytes: Number(raw.totalBytes || 0),
    completedAt: stringFromUnknown(raw.completedAt),
    target: stringFromUnknown(raw.target),
    fullPage: Boolean(raw.fullPage),
    captureActiveTab: raw.captureActiveTab === undefined ? true : Boolean(raw.captureActiveTab),
    framePath: arrayFromUnknown(raw.framePath).map(item => recordFromUnknown(item)).filter(item => Object.keys(item).length > 0) as ProtoRpaElementSelectorPathSegment[],
    shadowPath: arrayFromUnknown(raw.shadowPath).map(item => recordFromUnknown(item)).filter(item => Object.keys(item).length > 0) as ProtoRpaElementSelectorPathSegment[],
  }
}

function normalizeStoredStringRecord(value: unknown): Record<string, string> {
  const raw = recordFromUnknown(value)
  return Object.fromEntries(Object.entries(raw).map(([key, item]) => [key, typeof item === 'string' ? item : String(item ?? '')]))
}

function normalizeStoredRect(value: unknown): Record<string, number | string> {
  const raw = recordFromUnknown(value)
  const out: Record<string, number | string> = {}
  Object.entries(raw).forEach(([key, item]) => {
    if (typeof item === 'number' || typeof item === 'string') out[key] = item
  })
  return out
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

function sortBlockTemplatesForLibrary(blocks: BlockTemplate[], pinnedState: BlockLibraryPinnedState): BlockTemplate[] {
  return [...blocks].sort((a, b) => {
    const aPinned = pinnedState.pinned.includes(a.type) ? 0 : 1
    const bPinned = pinnedState.pinned.includes(b.type) ? 0 : 1
    if (aPinned !== bPinned) return aPinned - bPinned
    const aFavorite = pinnedState.favorites.includes(a.type) ? 0 : 1
    const bFavorite = pinnedState.favorites.includes(b.type) ? 0 : 1
    if (aFavorite !== bFavorite) return aFavorite - bFavorite
    return blockTemplates.indexOf(a) - blockTemplates.indexOf(b)
  })
}

function toggleString(values: string[], value: string): string[] {
  return values.includes(value) ? values.filter(item => item !== value) : [...values, value]
}

function isKnownBlockType(value: unknown): value is string {
  return typeof value === 'string' && blockTemplates.some(template => template.type === value)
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

function cloneConfig<T>(value: T): T {
  if (value === null || value === undefined) return value
  try {
    return JSON.parse(JSON.stringify(value)) as T
  } catch {
    return value
  }
}

function toConfigRecord(value: unknown): WorkflowNodeConfig {
  if (!value || typeof value !== 'object' || Array.isArray(value)) return {}
  return { ...(value as WorkflowNodeConfig) }
}

function configToText(value: unknown): string {
  if (value === null || value === undefined) return ''
  if (typeof value === 'string') return value
  if (typeof value === 'number' || typeof value === 'boolean') return String(value)
  try {
    return JSON.stringify(value, null, 2)
  } catch {
    return String(value)
  }
}

function configToBool(value: unknown): boolean {
  if (typeof value === 'boolean') return value
  if (typeof value === 'number') return value !== 0
  if (typeof value === 'string') return value === 'true' || value === '1'
  return false
}

function configArray<T>(value: unknown): T[] {
  if (Array.isArray(value)) return value as T[]
  if (typeof value !== 'string' || !value.trim()) return []
  try {
    const parsed = JSON.parse(value)
    return Array.isArray(parsed) ? parsed as T[] : []
  } catch {
    return []
  }
}

function parseJsonConfigValue(value: string): unknown {
  if (!value.trim()) return ''
  try {
    return JSON.parse(value)
  } catch {
    return value
  }
}

function detailMergeConfigFromValue(value: unknown): WorkflowNodeConfig {
  const parsed = typeof value === 'string' && value.trim() ? parseJsonConfigValue(value) : value
  return { ...recordFromUnknown(parsed) }
}

function detailMergeBoolValue(value: unknown, fallback: boolean): boolean {
  if (value === undefined || value === null || value === '') return fallback
  return configToBool(value)
}

function detailMergeFirstConfiguredValue(...values: unknown[]): unknown {
  for (const value of values) {
    if (value === undefined || value === null) continue
    if (typeof value === 'string' && !value.trim()) continue
    if (Array.isArray(value) && value.length === 0) continue
    if (isPlainObject(value) && Object.keys(value).length === 0) continue
    return value
  }
  return undefined
}

function detailMergeFieldRowsFromValue(value: unknown): DetailMergeFieldRow[] {
  const parsed = typeof value === 'string' && value.trim() ? parseJsonConfigValue(value) : value
  if (Array.isArray(parsed)) {
    return parsed.map((item, index) => {
      const row = recordFromUnknown(item)
      const name = configToText(row.name || row.field || row.key || row.dataColumn || row.columnId)
      return {
        id: configToText(row.id) || detailMergeStableRowId(name, index),
        name,
        value: configToText(row.value),
      }
    })
  }
  const record = recordFromUnknown(parsed)
  return Object.entries(record).map(([name, item], index) => ({
    id: detailMergeStableRowId(name, index),
    name,
    value: configToText(item),
  }))
}

function detailMergeStableRowId(name: string, index: number): string {
  return `detail-field-${index + 1}-${sanitizeFileSegment(name || 'blank')}`
}

function detailMergeListFromRows(rows: DetailMergeFieldRow[]): WorkflowNodeConfig[] {
  return rows.map(row => ({
    id: row.id || makeShortID('detail-field'),
    name: row.name,
    value: parseJsonConfigValue(row.value),
  }))
}

function cleanDetailMergeConfig(config: WorkflowNodeConfig): WorkflowNodeConfig {
  const out: WorkflowNodeConfig = {}
  Object.entries(config).forEach(([key, value]) => {
    if (['parent', 'parentFields', 'detailFields', 'product', 'productFields', 'skuVariable', 'rowsVariable', 'appendMode', 'mergeRowInto'].includes(key)) return
    if (value === undefined || value === null) return
    if (typeof value === 'string' && value.trim() === '') return
    if (Array.isArray(value) && value.length === 0) return
    if (isPlainObject(value) && Object.keys(value).length === 0) return
    out[key] = value
  })
  return out
}

function dataMappingRowsFromValue(value: unknown): DataMappingFieldRow[] {
  return configArray<unknown>(value).flatMap((item, index) => {
    const row = recordFromUnknown(item)
    const sourceName = configToText(row.name || row.source || row.sourceName)
    const sourcePath = configToText(row.path || row.dataPath || row.sourcePath)
    const directOutputName = configToText(row.outputName || row.destination || row.destinationName || row.destName || row.targetName)
    const destinations = configArray<unknown>(row.destinations).map(destination => recordFromUnknown(destination))
    if (destinations.length === 0) {
      return [{
        id: configToText(row.id) || dataMappingStableRowId(sourceName, sourcePath, directOutputName, index),
        sourceName,
        sourcePath,
        outputName: directOutputName,
      }]
    }
    return destinations.map((destination, destinationIndex) => {
      const outputName = configToText(destination.name || destination.destination || destination.destName || directOutputName)
      return {
        id: configToText(row.id) || dataMappingStableRowId(sourceName, sourcePath, outputName, index + destinationIndex),
        sourceName,
        sourcePath,
        outputName,
      }
    })
  })
}

function dataMappingConfigFromRows(rows: DataMappingFieldRow[]): WorkflowNodeConfig[] {
  return rows.map(row => {
    const sourceName = row.sourceName.trim()
    const sourcePath = row.sourcePath.trim()
    const outputName = row.outputName.trim()
    const fallbackName = sourceName || dataMappingLastPathSegment(sourcePath) || outputName
    const config: WorkflowNodeConfig = {
      id: row.id || makeShortID('mapping'),
      name: fallbackName,
    }
    if (sourcePath) config.path = sourcePath
    if (outputName) {
      config.outputName = outputName
      config.destinations = [{ name: outputName }]
    }
    return config
  })
}

function dataMappingStableRowId(sourceName: string, sourcePath: string, outputName: string, index: number): string {
  return `mapping-${index + 1}-${sanitizeFileSegment(outputName || sourceName || sourcePath || 'blank')}`
}

function dataMappingLastPathSegment(path: string): string {
  const parts = path.split('.').map(part => part.trim()).filter(Boolean)
  for (let index = parts.length - 1; index >= 0; index -= 1) {
    if (!/^\d+$/.test(parts[index])) return parts[index]
  }
  return ''
}

function exportFieldMappingRowsFromValue(value: unknown): ExportFieldMappingRow[] {
  const parsed = typeof value === 'string' && value.trim() ? parseJsonConfigValue(value) : value
  if (Array.isArray(parsed)) {
    return parsed.map((item, index) => {
      const row = recordFromUnknown(item)
      const source = configToText(row.source || row.from || row.key || row.name || row.field)
      const target = configToText(row.target || row.to || row.label || row.exportName || row.title)
      return {
        id: configToText(row.id) || exportFieldMappingStableRowId(source, target, index),
        source,
        target,
        enabled: !exportFieldMappingRecordDisabled(row),
      }
    })
  }
  const record = recordFromUnknown(parsed)
  if (Object.keys(record).length > 0) {
    return Object.entries(record).map(([source, item], index) => {
      const nested = recordFromUnknown(item)
      const target = Object.keys(nested).length > 0
        ? configToText(nested.target || nested.to || nested.label || nested.name)
        : configToText(item)
      return {
        id: exportFieldMappingStableRowId(source, target, index),
        source,
        target,
        enabled: Object.keys(nested).length === 0 ? true : !exportFieldMappingRecordDisabled(nested),
      }
    })
  }
  if (typeof parsed === 'string' && parsed.trim()) {
    return parsed.split(/[\r\n,]+/).flatMap((line, index) => {
      const text = line.trim()
      if (!text) return []
      const match = text.match(/^(.+?)\s*(?:=>|:|=)\s*(.+)$/)
      if (!match) return []
      const source = match[1].trim()
      const target = match[2].trim()
      return [{ id: exportFieldMappingStableRowId(source, target, index), source, target, enabled: true }]
    })
  }
  return []
}

function exportFieldMappingsConfigFromRows(rows: ExportFieldMappingRow[]): WorkflowNodeConfig[] {
  return rows.map(row => ({
    id: row.id || makeShortID('export-field'),
    source: row.source,
    target: row.target,
    enabled: row.enabled,
  }))
}

function exportFieldMappingStableRowId(source: string, target: string, index: number): string {
  return `export-field-${index + 1}-${sanitizeFileSegment(source || target || 'blank')}`
}

function exportFieldMappingRecordDisabled(record: Record<string, unknown>): boolean {
  if (Object.prototype.hasOwnProperty.call(record, 'enabled') && !configToBool(record.enabled)) return true
  if (Object.prototype.hasOwnProperty.call(record, 'export') && !configToBool(record.export)) return true
  if (Object.prototype.hasOwnProperty.call(record, 'include') && !configToBool(record.include)) return true
  if (configToBool(record.disabled) || configToBool(record.exclude)) return true
  return false
}

function buildDesignerExportPreview(config: WorkflowNodeConfig, previewContext?: ExportPreviewRuntimeContext): DesignerExportPreview {
  const type = normalizeDesignerLogExportFormat(configToText(config.type || 'json'))
  const source = configToText(config.dataToExport || 'data-columns') || 'data-columns'
  const previewRows = clamp(numberFromUnknown(config.previewRows, 5), 1, 50)
  const storage = previewContext?.storage || {}
  let payload = designerExportPayload(config, storage)
  payload = applyDesignerExportFieldExclusions(payload, exportFieldMappingRowsFromValue(config.fieldMappings))
  payload = applyDesignerExportFieldMappings(payload, designerExportFieldMappingMap(config.fieldMappings))

  if (type === 'csv') {
    const rows = designerExportCsvRows(payload, config)
    const headers = rows[0] || ['value']
    const bodyRows = rows.slice(1, previewRows + 1)
    return {
      type,
      source,
      previewRows,
      rowCount: Math.max(rows.length - 1, 0),
      headers,
      rows: bodyRows,
      items: bodyRows.map(row => Object.fromEntries(headers.map((header, index) => [header, row[index] || '']))),
      payload,
      empty: designerExportPayloadEmpty(payload) || rows.length <= 1,
    }
  }

  const items = designerExportDataItemsFromValue(payload)
  return {
    type,
    source,
    previewRows,
    rowCount: items.length,
    headers: [],
    rows: [],
    items: items.slice(0, previewRows),
    payload,
    empty: designerExportPayloadEmpty(payload) || items.length === 0,
  }
}

function designerExportPayload(config: WorkflowNodeConfig, storage: Record<string, unknown>): unknown {
  const source = configToText(config.dataToExport || 'data-columns') || 'data-columns'
  const variables = recordFromUnknown(storage.variables)
  const allVariables = recordFromUnknown(storage.allVariables)
  if (source === 'data-columns' || source === 'table') {
    const table = arrayFromUnknown(storage.table)
    if (table.length > 0) return table
    const variableName = configToText(config.variableName)
    if (variableName) return allVariables[variableName] ?? variables[variableName] ?? []
    return []
  }
  if (source === 'detail-results' || source === 'details' || source === 'ecommerce-detail-results') {
    const detailResults = arrayFromUnknown(storage.detailResults).length > 0
      ? arrayFromUnknown(storage.detailResults)
      : arrayFromUnknown(allVariables.__detailResults)
    const fallback = detailResults.length > 0 ? detailResults : arrayFromUnknown(storage.lastSkus).length > 0
      ? [{ skus: arrayFromUnknown(storage.lastSkus) }]
      : []
    const lastDetail = recordFromUnknown(allVariables.__lastDetailResult)
    const items = fallback.length > 0 ? fallback : Object.keys(lastDetail).length > 0 ? [lastDetail] : []
    return items.map(item => normalizeDesignerExportDetailResult(item)).filter(item => Object.keys(item).length > 0)
  }
  if (source === 'variable') {
    const variableName = configToText(config.variableName)
    if (!variableName) return undefined
    return allVariables[variableName] ?? variables[variableName]
  }
  if (source === 'workflow') {
    const workflows = recordFromUnknown(storage.workflows)
    const workflowResults = Object.keys(workflows).length > 0 ? workflows : recordFromUnknown(allVariables.__workflows)
    const refKey = configToText(config.refKey)
    return refKey ? workflowResults[refKey] : workflowResults
  }
  return []
}

function normalizeDesignerExportDetailResult(value: unknown): Record<string, unknown> {
  const raw = recordFromUnknown(value)
  if (Object.keys(raw).length === 0) return {}
  const product: Record<string, unknown> = {}
  const target = recordFromUnknown(raw.target)
  Object.entries(target).forEach(([key, item]) => {
    if (key === 'text' || key === 'title') {
      if (product.listTitle === undefined) product.listTitle = item
    } else if (key === 'href' || key === 'url' || key === 'normalizedUrl') {
      if (product.detailUrl === undefined) product.detailUrl = item
    } else if (key === 'rowIndex') {
      if (product.sourceRowIndex === undefined) product.sourceRowIndex = item
    } else if (!['boundingRect', 'itemBoundingRect', 'selector', 'targetSelector', 'status'].includes(key)) {
      if (product[key] === undefined) product[key] = item
    }
  })
  Object.entries(raw).forEach(([key, item]) => {
    if (['target', 'details', 'skus', 'rows'].includes(key)) return
    product[key] = item
  })
  Object.entries(recordFromUnknown(raw.details)).forEach(([key, item]) => {
    product[key] = item
  })
  const skus = designerRowsFromUnknown(raw.skus).length > 0 ? designerRowsFromUnknown(raw.skus) : designerRowsFromUnknown(raw.rows)
  product.skus = skus
  return product
}

function designerRowsFromUnknown(value: unknown): Record<string, unknown>[] {
  return arrayFromUnknown(value).map(item => recordFromUnknown(item)).filter(item => Object.keys(item).length > 0)
}

function applyDesignerExportFieldExclusions(value: unknown, rows: ExportFieldMappingRow[]): unknown {
  const excluded = new Set(rows.filter(row => !row.enabled).map(row => row.source.trim()).filter(Boolean))
  if (excluded.size === 0) return value
  return applyDesignerExportFieldExclusionSet(value, excluded)
}

function applyDesignerExportFieldExclusionSet(value: unknown, excluded: Set<string>): unknown {
  if (Array.isArray(value)) return value.map(item => applyDesignerExportFieldExclusionSet(item, excluded))
  if (!isPlainObject(value)) return value
  const out: Record<string, unknown> = {}
  Object.entries(value).forEach(([key, item]) => {
    if (excluded.has(key.trim())) return
    out[key] = applyDesignerExportFieldExclusionSet(item, excluded)
  })
  return out
}

function designerExportFieldMappingMap(value: unknown): Record<string, string> {
  const out: Record<string, string> = {}
  exportFieldMappingRowsFromValue(value).forEach(row => {
    const source = row.source.trim()
    const target = row.target.trim()
    if (row.enabled && source && target) out[source] = target
  })
  return out
}

function applyDesignerExportFieldMappings(value: unknown, mappings: Record<string, string>): unknown {
  if (Object.keys(mappings).length === 0) return value
  if (Array.isArray(value)) return value.map(item => applyDesignerExportFieldMappings(item, mappings))
  if (!isPlainObject(value)) return value
  const out: Record<string, unknown> = {}
  Object.entries(value).forEach(([key, item]) => {
    out[mappings[key] || key] = applyDesignerExportFieldMappings(item, mappings)
  })
  return out
}

function designerExportDataItemsFromValue(value: unknown): unknown[] {
  if (value === undefined || value === null) return []
  if (Array.isArray(value)) return value
  if (isPlainObject(value)) {
    return Object.keys(value).sort((left, right) => left.localeCompare(right)).map(key => ({ key, value: value[key] }))
  }
  if (typeof value === 'string') {
    const parsed = value.trim() && (value.trim().startsWith('{') || value.trim().startsWith('[')) ? parseJsonConfigValue(value) : value
    if (parsed !== value) return designerExportDataItemsFromValue(parsed)
    const lines = value.split(/[\r\n]+/).map(line => line.trim()).filter(Boolean)
    return lines.length > 0 ? lines : value ? [value] : []
  }
  return [value]
}

function designerExportCsvRows(payload: unknown, config: WorkflowNodeConfig): string[][] {
  let items = designerExportDataItemsFromValue(payload)
  const flatDetailRows = flattenDesignerDetailResultsForCsv(items)
  if (flatDetailRows.length > 0) items = flatDetailRows
  if (items.length === 0) return [['value']]
  const mapRows = items.map(item => recordFromUnknown(item))
  const hasMap = mapRows.some(row => Object.keys(row).length > 0)
  if (!hasMap) return [['value'], ...items.map(item => [designerExportComparableString(item)])]
  const headers = designerOrderCsvHeaders(uniqueTextValues(mapRows.flatMap(row => Object.keys(row))), designerExportFieldOrder(config))
  return [
    headers,
    ...items.map(item => {
      const row = recordFromUnknown(item)
      return headers.map(header => designerExportComparableString(row[header]))
    }),
  ]
}

function flattenDesignerDetailResultsForCsv(items: unknown[]): Record<string, unknown>[] {
  const out: Record<string, unknown>[] = []
  let detected = false
  items.forEach(item => {
    const raw = recordFromUnknown(item)
    if (Object.keys(raw).length === 0) return
    const hasDetailShape = Object.keys(recordFromUnknown(raw.details)).length > 0
      || Object.keys(recordFromUnknown(raw.target)).length > 0
      || arrayFromUnknown(raw.skus).length > 0
      || arrayFromUnknown(raw.rows).length > 0
    if (!hasDetailShape) return
    detected = true
    const product = normalizeDesignerExportDetailResult(raw)
    const skus = designerRowsFromUnknown(product.skus)
    delete product.skus
    if (skus.length === 0) {
      out.push(designerFlattenMapForCsv(product))
      return
    }
    skus.forEach(sku => {
      out.push({
        ...designerFlattenMapForCsv(product),
        ...designerFlattenMapForCsv(sku),
      })
    })
  })
  return detected ? out : []
}

function designerFlattenMapForCsv(input: Record<string, unknown>, prefix = ''): Record<string, unknown> {
  const out: Record<string, unknown> = {}
  Object.entries(input).forEach(([key, value]) => {
    const trimmedKey = key.trim()
    if (!trimmedKey || trimmedKey.startsWith('__')) return
    const nextKey = prefix ? `${prefix}.${trimmedKey}` : trimmedKey
    if (isPlainObject(value)) {
      Object.assign(out, designerFlattenMapForCsv(value, nextKey))
      return
    }
    out[nextKey] = value
  })
  return out
}

function designerExportFieldOrder(config: WorkflowNodeConfig): string[] {
  const raw = configStringList(config.fieldOrder)
  const mappings = designerExportFieldMappingMap(config.fieldMappings)
  const seen = new Set<string>()
  const out: string[] = []
  raw.forEach(item => {
    const field = (mappings[item] || item).trim()
    if (!field || seen.has(field)) return
    seen.add(field)
    out.push(field)
  })
  return out
}

function configStringList(value: unknown): string[] {
  const parsed = typeof value === 'string' && value.trim() ? parseJsonConfigValue(value) : value
  if (Array.isArray(parsed)) return parsed.map(item => configToText(item)).filter(Boolean)
  if (typeof parsed === 'string') return parsed.split(/[\r\n,]+/).map(item => item.trim()).filter(Boolean)
  return []
}

function designerOrderCsvHeaders(headers: string[], fieldOrder: string[]): string[] {
  const headerSet = new Set(headers)
  const used = new Set<string>()
  const ordered: string[] = []
  fieldOrder.forEach(field => {
    if (!headerSet.has(field) || used.has(field)) return
    ordered.push(field)
    used.add(field)
  })
  return [...ordered, ...headers.filter(header => !used.has(header)).sort((left, right) => left.localeCompare(right))]
}

function designerExportComparableString(value: unknown): string {
  if (value === undefined || value === null) return ''
  if (typeof value === 'string') return value
  if (typeof value === 'number' || typeof value === 'boolean') return String(value)
  try {
    return JSON.stringify(value)
  } catch {
    return String(value)
  }
}

function designerExportPlainText(value: unknown, config?: WorkflowNodeConfig): string {
  const template = configToText(config?.textTemplate || config?.plainTextTemplate || config?.exportTemplate || config?.template).trim()
  if (!template) {
    if (typeof value === 'string') return value
    if (Array.isArray(value)) return value.map(item => designerExportComparableString(item)).join('\n')
    return designerExportComparableString(value)
  }
  const separator = decodeDesignerExportTextEscapes(configToText(config?.rowSeparator || '\n')) || '\n'
  const items = designerPlainTextTemplateItems(value)
  return items.map((item, index) => renderDesignerPlainTextTemplate(template, designerPlainTextTemplateContext(item, index, items.length))).join(separator)
}

function decodeDesignerExportTextEscapes(value: string): string {
  return value
    .replace(/\\\\/g, '\\')
    .replace(/\\r/g, '\r')
    .replace(/\\n/g, '\n')
    .replace(/\\t/g, '\t')
}

function designerPlainTextTemplateItems(value: unknown): unknown[] {
  const dataItems = designerExportDataItemsFromValue(value)
  const flatDetailRows = flattenDesignerDetailResultsForCsv(dataItems)
  if (flatDetailRows.length > 0) return flatDetailRows
  if (isPlainObject(value)) return [value]
  return dataItems
}

function designerPlainTextTemplateContext(item: unknown, index: number, total: number): Record<string, unknown> {
  const row = recordFromUnknown(item)
  return {
    ...row,
    index,
    rowNumber: index + 1,
    total,
    item,
    row: item,
    value: item,
  }
}

function renderDesignerPlainTextTemplate(template: string, context: Record<string, unknown>): string {
  return template.replace(/\{\{\s*([^{}]+?)\s*\}\}/g, (_, rawPath: string) => {
    let path = rawPath.trim()
    ;['item.', 'row.', '$item.', '$row.'].forEach(prefix => {
      if (path.startsWith(prefix)) path = path.slice(prefix.length)
    })
    const { value, found } = designerDataPathGet(context, path)
    return found ? designerExportComparableString(value) : ''
  })
}

function designerDataPathGet(value: unknown, path: string): { value: unknown; found: boolean } {
  const parts = path.trim().replace(/^\./, '').split('.').filter(Boolean)
  let current = value
  if (parts.length === 0) return { value: current, found: true }
  for (const part of parts) {
    if (Array.isArray(current)) {
      const index = Number(part)
      if (!Number.isInteger(index) || index < 0 || index >= current.length) return { value: undefined, found: false }
      current = current[index]
      continue
    }
    if (isPlainObject(current)) {
      const record = recordFromUnknown(current)
      if (!Object.prototype.hasOwnProperty.call(record, part)) return { value: undefined, found: false }
      current = record[part]
      continue
    }
    return { value: undefined, found: false }
  }
  return { value: current, found: true }
}

function designerExportPayloadEmpty(value: unknown): boolean {
  if (value === undefined || value === null) return true
  if (typeof value === 'string') return value.trim() === ''
  if (Array.isArray(value)) return value.length === 0
  if (isPlainObject(value)) return Object.keys(value).length === 0
  return false
}

function designerExportSourceText(value: string): string {
  return dataToExportOptions.find(option => option.value === value)?.label || value || '数据列'
}

function designerExportTypeText(value: DesignerExportFormat): string {
  return dataExportOptions.find(option => option.value === value)?.label || value
}

function parseNumberConfigValue(value: string, field: ConfigFieldDefinition): number | string {
  if (value === '') return ''
  const numeric = Number(value)
  if (Number.isNaN(numeric)) return value
  const min = typeof field.min === 'number' ? field.min : -Number.MAX_SAFE_INTEGER
  const max = typeof field.max === 'number' ? field.max : Number.MAX_SAFE_INTEGER
  return clamp(numeric, min, max)
}

function configFieldSupportsRuntimeTemplate(field: ConfigFieldDefinition): boolean {
  const key = field.key.toLowerCase()
  if (['variableName', 'varSourceName', 'dataColumn', 'extraRowDataColumn', 'poolId', 'loopId'].includes(field.key)) return false
  return ['url', 'selector', 'pattern', 'value', 'text', 'body', 'path', 'query', 'title', 'message', 'filename', 'file', 'href'].some(part => key.includes(part))
}

function appendTemplateToken(value: string, token: string): string {
  const text = value || ''
  if (!text.trim()) return token
  if (text.includes(token)) return text
  const needsSpace = !/\s$/.test(text) && !/[./?&=#:[({'"-]$/.test(text)
  return `${text}${needsSpace ? ' ' : ''}${token}`
}

function inferConfigFieldKind(key: string, value: unknown): ConfigFieldKind {
  if (key === 'parameters') return 'parameters'
  if (['code', 'css', 'html', 'javascript'].includes(key)) return 'code'
  if (key === 'expression') return 'expression'
  if (key === 'selectorAction') return 'selector-action'
  if (key === 'filePaths') return 'file-list'
  if (key === 'dataList') return 'insert-data-list'
  if (key === 'variableName' || key === 'varSourceName') return 'variable-ref'
  if (key === 'dataColumn' || key === 'extraRowDataColumn') return 'table-column'
  if (typeof value === 'boolean') return 'boolean'
  if (typeof value === 'number') return 'number'
  if (Array.isArray(value) || isPlainObject(value)) return 'json'
  if (['body', 'description', 'value', 'loopData'].includes(key)) return 'textarea'
  if (['timeout', 'time', 'delay', 'startIndex', 'endIndex', 'increaseBy', 'height', 'width', 'top', 'left', 'quality', 'tabZoom'].includes(key)) return 'number'
  if (key === 'method') return 'select'
  return 'text'
}

function defaultConfigField(key: string, value: unknown): ConfigFieldDefinition {
  if (key === 'parameters') return { key, label: configLabel(key), kind: 'parameters', span: 'full' }
  if (key === 'method') return { key, label: configLabel(key), kind: 'select', options: httpMethodOptions }
  if (key === 'selectorAction') return { key, label: configLabel(key), kind: 'selector-action', span: 'full' }
  if (key === 'filePaths') return { key, label: configLabel(key), kind: 'file-list', span: 'full' }
  if (key === 'keys' || key === 'keysToPress') return { key, label: configLabel(key), kind: 'key-recorder', span: key === 'keysToPress' ? 'full' : undefined }
  if (key === 'dataList') return { key, label: configLabel(key), kind: 'insert-data-list', span: 'full' }
  if (key === 'variableName' || key === 'varSourceName') return { key, label: configLabel(key), kind: 'variable-ref' }
  if (key === 'dataColumn' || key === 'extraRowDataColumn') return { key, label: configLabel(key), kind: 'table-column' }
  if (Array.isArray(value) || isPlainObject(value)) return { key, label: configLabel(key), kind: 'json', rows: 4, span: 'full' }
  return { key, label: configLabel(key), kind: inferConfigFieldKind(key, value) }
}

function createConfigEditorContext(definition?: WorkflowDefinition, activeNode?: WorkflowNode): ConfigEditorContext {
  const variableNames = new Set<string>()
  const dataColumns = new Set<string>()
  const nodes = definition?.nodes || []

  Object.keys(definition?.variables || {}).forEach(key => {
    if (key && !key.startsWith('__')) variableNames.add(key)
  })
  rpaRuntimeVariableNameOptions().forEach(name => variableNames.add(name))
  addDataColumnsFromUnknown(dataColumns, (definition?.variables as Record<string, unknown> | undefined)?.__dataColumns)

  nodes.forEach(node => {
    const config = node.config || {}
    addSetValue(variableNames, config.variableName)
    addSetValue(variableNames, config.varSourceName)
    addSetValue(variableNames, config.loopId)
    addSetValue(dataColumns, config.dataColumn)
    addSetValue(dataColumns, config.extraRowDataColumn)
    configArray<unknown>(config.parameters).forEach(parameter => {
      addSetValue(variableNames, recordFromUnknown(parameter).name)
    })
    configArray<unknown>(config.dataList).forEach(item => {
      const row = recordFromUnknown(item)
      if (configToText(row.type) === 'variable') {
        addSetValue(variableNames, row.name || row.variableName)
      } else {
        addSetValue(dataColumns, row.name || row.columnId)
      }
    })
    configArray<unknown>(config.deleteList).forEach(item => {
      const row = recordFromUnknown(item)
      if (configToText(row.type) === 'variable') addSetValue(variableNames, row.name || row.variableName)
      else addSetValue(dataColumns, row.name || row.columnId)
    })
    configArray<unknown>(config.sources).forEach(item => addSetValue(dataColumns, recordFromUnknown(item).name))
  })

  return {
    variableNames: uniqueTextValues(Array.from(variableNames)),
    dataColumns: uniqueTextValues(Array.from(dataColumns)),
    nodeOptions: nodes.map(node => ({
      value: node.id,
      label: `${node.label || blockTemplateFor(node.type).label}${activeNode?.id === node.id ? ' / 当前' : ''}`,
    })),
    templateTokens: runtimeTemplateTokenOptions(),
  }
}

function runtimeTemplateTokenOptions(): ConfigFieldOption[] {
  return [
    { value: '{{last.currentTarget.href}}', label: '上一步当前点击对象 href' },
    { value: '{{last.currentTarget.detailUrl}}', label: '上一步当前点击对象详情 URL' },
    { value: '{{last.currentTarget.itemId}}', label: '上一步当前点击对象 itemId' },
    { value: '{{last.currentTarget.skuId}}', label: '上一步当前点击对象 skuId' },
    { value: '{{last.currentTarget.selector}}', label: '上一步当前点击对象列表项 selector' },
    { value: '{{last.currentTarget.targetSelector}}', label: '上一步当前点击目标 selector' },
    { value: '{{last.detailTargetId}}', label: '上一步详情标签页 targetId' },
    { value: '{{last.sourceTargetId}}', label: '上一步来源标签页 targetId' },
    { value: '{{variables.__lastClickTarget.href}}', label: '变量：当前点击对象 href' },
    { value: '{{variables.__lastClickTarget.itemId}}', label: '变量：当前点击对象 itemId' },
    { value: '{{variables.__clickTargetPools}}', label: '变量：点击对象池' },
    { value: '{{variables.__detailResults}}', label: '变量：全部详情结果' },
    { value: '{{variables.__lastSkus}}', label: '变量：当前商品 SKU 行' },
    { value: '{{loopData.data}}', label: '当前循环数据项' },
  ]
}

function rpaRuntimeVariableNameOptions(): string[] {
  return [
    '__lastClickTarget',
    '__clickTargetPools',
    '__lastDetail',
    '__lastSkus',
    '__lastDetailResult',
    '__detailResults',
    '__table',
  ]
}

function addSetValue(target: Set<string>, value: unknown) {
  const text = configToText(value).trim()
  if (!text || text.startsWith('{{') || text.includes('\n')) return
  target.add(text)
}

function addDataColumnsFromUnknown(target: Set<string>, value: unknown) {
  if (Array.isArray(value)) {
    value.forEach(item => {
      if (typeof item === 'string') addSetValue(target, item)
      else addSetValue(target, recordFromUnknown(item).name || recordFromUnknown(item).id || recordFromUnknown(item).key)
    })
    return
  }
  if (typeof value === 'string' && value.trim()) {
    try {
      addDataColumnsFromUnknown(target, JSON.parse(value))
    } catch {
      value.split(/[\r\n,]+/).forEach(item => addSetValue(target, item))
    }
  }
}

function uniqueTextValues(values: string[]): string[] {
  const seen = new Set<string>()
  const out: string[] = []
  values.forEach(value => {
    const text = value.trim()
    if (!text || seen.has(text)) return
    seen.add(text)
    out.push(text)
  })
  return out.sort((left, right) => left.localeCompare(right, 'zh-CN'))
}

function keyComboFromKeyboardEvent(event: ReactKeyboardEvent<HTMLInputElement | HTMLTextAreaElement>): string {
  const key = keyNameFromKeyboardEvent(event)
  if (!key || ['Control', 'Alt', 'Shift', 'Meta'].includes(key)) return ''
  const parts: string[] = []
  if (event.ctrlKey) parts.push('Ctrl')
  if (event.metaKey) parts.push('Meta')
  if (event.altKey) parts.push('Alt')
  if (event.shiftKey) parts.push('Shift')
  parts.push(key)
  return parts.join('+')
}

function keyNameFromKeyboardEvent(event: ReactKeyboardEvent<HTMLInputElement | HTMLTextAreaElement>): string {
  const raw = event.key || event.code || ''
  if (!raw) return ''
  const aliases: Record<string, string> = {
    Escape: 'Esc',
    ' ': 'Space',
    ArrowUp: 'Up',
    ArrowDown: 'Down',
    ArrowLeft: 'Left',
    ArrowRight: 'Right',
  }
  if (aliases[raw]) return aliases[raw]
  if (raw.length === 1) return raw.toUpperCase()
  return raw.replace(/^Key/, '').replace(/^Digit/, '')
}

function createConditionDraftRule(): ConditionDraftRule {
  return {
    id: makeShortID('cond'),
    mode: 'compare',
    leftSource: 'value',
    leftValue: '',
    operator: 'eq',
    rightValue: '',
    elementType: 'element#exists',
    findBy: 'cssSelector',
    selector: '',
    attrName: '',
    dataPath: '',
    code: 'return true',
    useTextContent: false,
  }
}

function createConditionDraftGroup(): ConditionDraftGroup {
  return { id: makeShortID('group'), rules: [createConditionDraftRule()] }
}

function createConditionDraftPath(name = '默认路径'): ConditionDraftPath {
  return { id: makeShortID('path'), name, groups: [createConditionDraftGroup()] }
}

function conditionDraftPathsFromValue(value: unknown, scope: ConditionBuilderScope): ConditionDraftPath[] {
  if (scope === 'groups') {
    return [{ ...createConditionDraftPath('While 条件'), id: 'while', groups: conditionDraftGroupsFromValue(value) }]
  }
  const rawPaths = configArray<unknown>(value)
  if (rawPaths.length === 0) return [createConditionDraftPath('默认路径')]
  return rawPaths.map((raw, index) => {
    const record = recordFromUnknown(raw)
    const path = createConditionDraftPath(configToText(record.name || `路径 ${index + 1}`))
    path.id = configToText(record.id || path.id)
    path.groups = record.conditions !== undefined
      ? conditionDraftGroupsFromValue(record.conditions)
      : [conditionDraftGroupFromLegacyPath(record)]
    return path
  })
}

function conditionDraftGroupsFromValue(value: unknown): ConditionDraftGroup[] {
  const rawGroups = configArray<unknown>(value)
  if (rawGroups.length === 0) return [createConditionDraftGroup()]
  return rawGroups.map(raw => {
    const groupRecord = recordFromUnknown(raw)
    const andGroups = configArray<unknown>(groupRecord.conditions)
    const group: ConditionDraftGroup = {
      id: configToText(groupRecord.id || makeShortID('group')),
      rules: andGroups.map(andGroup => conditionDraftRuleFromItems(configArray<unknown>(recordFromUnknown(andGroup).items))).filter(Boolean) as ConditionDraftRule[],
    }
    if (group.rules.length === 0) group.rules = [createConditionDraftRule()]
    return group
  })
}

function conditionDraftGroupFromLegacyPath(path: WorkflowNodeConfig): ConditionDraftGroup {
  const rule = createConditionDraftRule()
  rule.leftSource = 'value'
  rule.leftValue = configToText(path.compareValue || '{{last.value}}')
  rule.operator = normalizeConditionOperator(configToText(path.type || 'eq'))
  rule.rightValue = configToText(path.value)
  return { id: makeShortID('group'), rules: [rule] }
}

function conditionDraftRuleFromItems(items: unknown[]): ConditionDraftRule | null {
  if (items.length === 0) return null
  const first = recordFromUnknown(items[0])
  if (items.length === 1) return conditionDraftRuleFromSingleItem(first)
  const compare = recordFromUnknown(items.find(item => recordFromUnknown(item).category === 'compare') || items[1])
  const right = recordFromUnknown(items[items.length - 1])
  const rule = createConditionDraftRule()
  rule.mode = 'compare'
  conditionApplyLeftItem(rule, first)
  rule.operator = normalizeConditionOperator(configToText(compare.type || 'eq'))
  rule.rightValue = configToText(recordFromUnknown(right.data).value)
  return rule
}

function conditionDraftRuleFromSingleItem(item: WorkflowNodeConfig): ConditionDraftRule {
  const rule = createConditionDraftRule()
  const itemType = configToText(item.type)
  const data = recordFromUnknown(item.data)
  if (itemType === 'data#exists') {
    rule.mode = 'data-exists'
    rule.dataPath = configToText(data.dataPath)
    return rule
  }
  if (itemType.startsWith('code')) {
    rule.mode = 'code'
    rule.code = configToText(data.code || 'return true')
    return rule
  }
  if (itemType.startsWith('element')) {
    rule.mode = 'element'
    rule.elementType = itemType || 'element#exists'
    rule.findBy = configToText(data.findBy || 'cssSelector')
    rule.selector = configToText(data.selector)
    rule.attrName = configToText(data.attrName)
    rule.useTextContent = configToBool(data.useTextContent)
  }
  return rule
}

function conditionApplyLeftItem(rule: ConditionDraftRule, item: WorkflowNodeConfig) {
  const itemType = configToText(item.type)
  const data = recordFromUnknown(item.data)
  if (itemType === 'element#text') {
    rule.leftSource = 'element-text'
    rule.selector = configToText(data.selector)
    rule.findBy = configToText(data.findBy || 'cssSelector')
    rule.useTextContent = configToBool(data.useTextContent)
    return
  }
  if (itemType === 'element#attribute') {
    rule.leftSource = 'element-attribute'
    rule.selector = configToText(data.selector)
    rule.findBy = configToText(data.findBy || 'cssSelector')
    rule.attrName = configToText(data.attrName)
    return
  }
  const leftValue = configToText(data.value)
  const variableMatch = leftValue.match(/^\{\{\s*variables\.([a-zA-Z0-9_.:@-]+)\s*\}\}$/)
  if (variableMatch) {
    rule.leftSource = 'variable'
    rule.leftValue = variableMatch[1]
    return
  }
  const lastMatch = leftValue.match(/^\{\{\s*last\.([a-zA-Z0-9_.:@-]+)\s*\}\}$/)
  if (lastMatch) {
    rule.leftSource = 'last'
    rule.leftValue = lastMatch[1]
    return
  }
  rule.leftSource = 'value'
  rule.leftValue = leftValue
}

function conditionPathsFromDraft(paths: ConditionDraftPath[]): WorkflowNodeConfig[] {
  return paths.map(path => ({
    id: path.id || makeShortID('path'),
    name: path.name || '默认路径',
    conditions: conditionGroupsFromDraft(path.groups),
  }))
}

function conditionGroupsFromDraft(groups: ConditionDraftGroup[]): WorkflowNodeConfig[] {
  return groups.map(group => ({
    id: group.id || makeShortID('group'),
    conditions: group.rules.map(rule => ({
      id: rule.id || makeShortID('cond'),
      items: conditionRuleToItems(rule),
    })),
  }))
}

function conditionRuleToItems(rule: ConditionDraftRule): WorkflowNodeConfig[] {
  if (rule.mode === 'data-exists') return [{ category: 'value', type: 'data#exists', data: { dataPath: rule.dataPath } }]
  if (rule.mode === 'code') return [{ category: 'value', type: 'code', data: { code: rule.code || 'return true' } }]
  if (rule.mode === 'element') {
    return [{
      category: 'element',
      type: rule.elementType || 'element#exists',
      data: {
        findBy: rule.findBy || 'cssSelector',
        selector: rule.selector,
        attrName: rule.attrName,
        useTextContent: rule.useTextContent,
      },
    }]
  }
  const items: WorkflowNodeConfig[] = [conditionLeftItemFromRule(rule), { category: 'compare', type: rule.operator || 'eq' }]
  if (!['itr', 'ifl'].includes(rule.operator)) {
    items.push({ category: 'value', type: 'value', data: { value: rule.rightValue } })
  }
  return items
}

function conditionLeftItemFromRule(rule: ConditionDraftRule): WorkflowNodeConfig {
  if (rule.leftSource === 'variable') {
    return { category: 'value', type: 'value', data: { value: rule.leftValue ? `{{variables.${rule.leftValue}}}` : '' } }
  }
  if (rule.leftSource === 'last') {
    const value = rule.leftValue.startsWith('{{') ? rule.leftValue : `{{last.${rule.leftValue || 'value'}}}`
    return { category: 'value', type: 'value', data: { value } }
  }
  if (rule.leftSource === 'element-text') {
    return { category: 'element', type: 'element#text', data: { findBy: rule.findBy || 'cssSelector', selector: rule.selector, useTextContent: rule.useTextContent } }
  }
  if (rule.leftSource === 'element-attribute') {
    return { category: 'element', type: 'element#attribute', data: { findBy: rule.findBy || 'cssSelector', selector: rule.selector, attrName: rule.attrName } }
  }
  return { category: 'value', type: 'value', data: { value: rule.leftValue } }
}

function normalizeConditionOperator(value: string): string {
  if (value === '==') return 'eq'
  if (value === '!=') return 'nq'
  if (value === '>') return 'gt'
  if (value === '>=') return 'gte'
  if (value === '<') return 'lt'
  if (value === '<=') return 'lte'
  if (value === '()') return 'cnt'
  return conditionCompareOptions.some(option => option.value === value) ? value : 'eq'
}

function validateConfigField(field: ConfigFieldDefinition, value: unknown): string {
  const text = configToText(value).trim()
  if (field.required && !text) return '必填'
  if (field.kind === 'number' && text) {
    const numeric = Number(text)
    if (Number.isNaN(numeric)) return '必须是数字'
    if (typeof field.min === 'number' && numeric < field.min) return `不能小于 ${field.min}`
    if (typeof field.max === 'number' && numeric > field.max) return `不能大于 ${field.max}`
  }
  if (field.kind === 'json' && text) {
    try {
      JSON.parse(text)
    } catch {
      return 'JSON 格式不正确'
    }
  }
  if (field.kind === 'condition-builder') {
    const paths = conditionDraftPathsFromValue(value, field.conditionScope || 'paths')
    if ((field.conditionScope || 'paths') === 'paths' && paths.length === 0) return '至少需要一个条件路径'
    if (paths.some(path => path.groups.length === 0 || path.groups.some(group => group.rules.length === 0))) return '条件分组不能为空'
  }
  if (field.kind === 'file-list' && field.required && configArray<string>(value).filter(item => item.trim()).length === 0) return '至少需要一个文件路径'
  return ''
}

function withConfigFieldVisibleSchema(
  predicate: (config: WorkflowNodeConfig, node: WorkflowNode) => boolean,
  schema: ConfigFieldVisibleSchema,
): ConfigFieldVisiblePredicate {
  const next = predicate as ConfigFieldVisiblePredicate
  next._schema = schema
  return next
}

function configFieldVisibleEquals(key: string, expected: string | number | boolean): ConfigFieldVisiblePredicate {
  return withConfigFieldVisibleSchema((config: WorkflowNodeConfig) => {
    if (typeof expected === 'boolean') return configToBool(config[key]) === expected
    return configToText(config[key]) === String(expected)
  }, { op: 'equals', key, value: expected })
}

function configFieldVisibleEmptyOrEquals(key: string, expected: string | number | boolean): ConfigFieldVisiblePredicate {
  return withConfigFieldVisibleSchema((config: WorkflowNodeConfig) => {
    const text = configToText(config[key]).trim()
    return !text || text === String(expected)
  }, { op: 'emptyOrEquals', key, value: expected })
}

function configFieldVisibleNotEquals(key: string, expected: string | number | boolean): ConfigFieldVisiblePredicate {
  return withConfigFieldVisibleSchema((config: WorkflowNodeConfig) => {
    if (typeof expected === 'boolean') return configToBool(config[key]) !== expected
    return configToText(config[key]) !== String(expected)
  }, { op: 'notEquals', key, value: expected })
}

function configFieldVisibleIn(key: string, expected: string[]): ConfigFieldVisiblePredicate {
  return withConfigFieldVisibleSchema((config: WorkflowNodeConfig) => expected.includes(configToText(config[key])), { op: 'in', key, values: expected })
}

function configFieldVisibleNotIn(key: string, expected: string[]): ConfigFieldVisiblePredicate {
  return withConfigFieldVisibleSchema((config: WorkflowNodeConfig) => !expected.includes(configToText(config[key])), { op: 'notIn', key, values: expected })
}

function configFieldVisibleBool(key: string): ConfigFieldVisiblePredicate {
  return withConfigFieldVisibleSchema((config: WorkflowNodeConfig) => configToBool(config[key]), { op: 'bool', key })
}

function configFieldVisibleNotBool(key: string): ConfigFieldVisiblePredicate {
  return withConfigFieldVisibleSchema((config: WorkflowNodeConfig) => !configToBool(config[key]), { op: 'notBool', key })
}

function configFieldVisibleEmpty(key: string): ConfigFieldVisiblePredicate {
  return withConfigFieldVisibleSchema((config: WorkflowNodeConfig) => !configToText(config[key]).trim(), { op: 'empty', key })
}

function configFieldVisibleHasObject(key: string): ConfigFieldVisiblePredicate {
  return withConfigFieldVisibleSchema((config: WorkflowNodeConfig) => Object.keys(recordFromUnknown(config[key])).length > 0, { op: 'hasObject', key })
}

function configFieldVisibleNever(description: string): ConfigFieldVisiblePredicate {
  return withConfigFieldVisibleSchema(() => false, { op: 'custom', description })
}

function configFieldsAll(...predicates: ConfigFieldVisiblePredicate[]): ConfigFieldVisiblePredicate {
  return withConfigFieldVisibleSchema(
    (config: WorkflowNodeConfig, node: WorkflowNode) => predicates.every(predicate => predicate(config, node)),
    { op: 'all', conditions: predicates.map(predicate => predicate._schema || { op: 'custom', description: '未命名可见条件' }) },
  )
}

function configFieldsAny(...predicates: ConfigFieldVisiblePredicate[]): ConfigFieldVisiblePredicate {
  return withConfigFieldVisibleSchema(
    (config: WorkflowNodeConfig, node: WorkflowNode) => predicates.some(predicate => predicate(config, node)),
    { op: 'any', conditions: predicates.map(predicate => predicate._schema || { op: 'custom', description: '未命名可见条件' }) },
  )
}

function isPlainObject(value: unknown): value is Record<string, unknown> {
  return Boolean(value) && typeof value === 'object' && !Array.isArray(value)
}

function normalizeWorkflowTrigger(value: unknown): WorkflowTriggerItem {
  const raw = isPlainObject(value) ? value : {}
  const type = typeof raw.type === 'string' && raw.type ? raw.type : 'interval'
  const meta = workflowTriggerTypes.find(item => item.value === type)
  return {
    id: typeof raw.id === 'string' && raw.id ? raw.id : makeShortID('trigger'),
    type,
    data: raw.data === null ? null : { ...(cloneConfig(meta?.data || {}) || {}), ...toConfigRecord(raw.data) },
  }
}

function normalizeWorkflowParameter(value: unknown): WorkflowParameterItem {
  const raw = isPlainObject(value) ? value : {}
  const type = typeof raw.type === 'string' && raw.type ? raw.type : 'string'
  return {
    name: typeof raw.name === 'string' && raw.name ? raw.name : 'param',
    type,
    description: typeof raw.description === 'string' ? raw.description : '',
    defaultValue: raw.defaultValue ?? defaultParameterValue(type),
    placeholder: typeof raw.placeholder === 'string' ? raw.placeholder : (type === 'string' ? '文本' : ''),
    data: { ...defaultParameterData(type), ...toConfigRecord(raw.data) },
  }
}

function defaultParameterValue(type: string): unknown {
  if (type === 'number') return 0
  if (type === 'checkbox') return false
  if (type === 'json') return '{}'
  return ''
}

function defaultParameterData(type: string): WorkflowNodeConfig {
  if (type === 'string') return { required: false, masks: [], useMask: false, unmaskValue: false }
  return { required: false }
}

function toggleArrayValue<T>(values: T[], value: T): T[] {
  return values.includes(value) ? values.filter(item => item !== value) : [...values, value]
}

function normalizeSpecificDays(value: unknown): Array<{ id: number; times: string[] }> {
  const rawDays = configArray<unknown>(value)
  return rawDays.map(day => {
    if (typeof day === 'number') return { id: day, times: ['00:00'] }
    if (isPlainObject(day)) {
      return {
        id: Number(day.id ?? 0),
        times: configArray<string>(day.times).length > 0 ? configArray<string>(day.times) : ['00:00'],
      }
    }
    return null
  }).filter(Boolean) as Array<{ id: number; times: string[] }>
}

function toggleSpecificDay(days: Array<{ id: number; times: string[] }>, dayId: number, time: string): Array<{ id: number; times: string[] }> {
  if (days.some(day => day.id === dayId)) return days.filter(day => day.id !== dayId)
  return [...days, { id: dayId, times: [time || '00:00'] }]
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

function selectorWriteTargetsForNode(node: WorkflowNode | null): SelectorWriteTarget[] {
  if (!node) return []
  const targets: SelectorWriteTarget[] = []
  if (node.type === 'event-click') {
    const waitSelectorTimeout = numberFromUnknown(node.config.waitSelectorTimeout, 15000)
    const collectPatch = {
      clickMode: 'collect-targets',
      poolId: stringFromUnknown(node.config.poolId) || 'clickTargets',
      waitForSelector: true,
      waitSelectorTimeout: waitSelectorTimeout > 0 ? waitSelectorTimeout : 15000,
    }
    targets.push(
      {
        key: 'selector',
        label: '单个点击选择器',
        findByKey: 'findBy',
        patch: { clickMode: 'single', waitForSelector: true },
        hint: '用于单个元素点击；回填后点击模式会切到 single。',
      },
      {
        key: 'itemSelector',
        label: '列表项选择器',
        findByKey: 'itemFindBy',
        patch: collectPatch,
        hint: '用于采集一组可点击对象；建议先用“识别列表项”获得稳定列表范围。',
      },
      {
        key: 'targetSelector',
        label: '列表点击目标选择器',
        findByKey: 'targetFindBy',
        patch: collectPatch,
        hint: '用于定位每个列表项内部真正要点击的 a/button/可点击元素；回填后点击模式会切到 collect-targets。',
      },
    )
    return targets
  }
  const isDynamicGetText = node.type === 'get-text' && configToText(node.config.captureMode || '').trim() === 'dynamic'
  if (isDynamicGetText) {
    targets.push(...dynamicCaptureSelectorWriteTargets(node))
  }
  const findByKey = 'findBy' in node.config ? 'findBy' : undefined
  const selectorPatch: Record<string, WorkflowNodeConfig> = {
    'take-screenshot': { type: 'element' },
    'save-assets': { type: 'element' },
    'switch-to': { windowType: 'iframe' },
  }
  const selectorLabels: Record<string, string> = {
    'take-screenshot': '截图元素选择器',
    'save-assets': '资源元素选择器',
    'switch-to': 'iframe 选择器',
    'press-key': '目标元素',
    'create-element': '目标选择器',
  }

  if ('selector' in node.config) {
    targets.push({
      key: 'selector',
      label: selectorLabels[node.type] || '主选择器',
      findByKey,
      patch: selectorPatch[node.type],
    })
  }
  if ('elementSelector' in node.config) {
    targets.push({
      key: 'elementSelector',
      label: '循环元素选择器',
      findByKey,
      patch: node.type === 'loop-data' ? { loopThrough: 'elements' } : undefined,
    })
  }
  if ('actionElSelector' in node.config) {
    targets.push({ key: 'actionElSelector', label: '加载更多动作元素', findByKey, patch: { loadMoreAction: 'click' } })
  }

  return targets
}

function dynamicCaptureSelectorWriteTargets(node: WorkflowNode): SelectorWriteTarget[] {
  const config = dynamicCaptureRecordFromValue(node.config.dynamicCapture)
  const actionGroups = configArray<unknown>(config.actionGroups).map(group => recordFromUnknown(group))
  const captureFields = configArray<unknown>(config.captureFields).map(field => recordFromUnknown(field))
  const targets: SelectorWriteTarget[] = []

  targets.push({
    key: 'dynamicCapture.actionGroups.append.optionSelector',
    label: '新增规格组：选项选择器',
    hint: '没有预先添加规格组时，可直接用当前拾取结果创建一组可点击规格。',
    apply: ({ node: sourceNode, findBy, selectorValue }) => {
      const nextConfig = cloneConfig(sourceNode.config)
      const dynamicConfig = dynamicCaptureRecordFromValue(sourceNode.config.dynamicCapture)
      const nextGroups = configArray<unknown>(dynamicConfig.actionGroups).map(group => recordFromUnknown(group))
      const index = nextGroups.length + 1
      nextGroups.push({
        enabled: true,
        name: `规格组 ${index}`,
        key: `option${index}`,
        groupFindBy: findBy,
        groupSelector: '',
        optionFindBy: findBy,
        optionSelector: selectorValue,
        valueAttribute: '',
        disabledSelector: '',
        includeHidden: false,
        optional: false,
      })
      nextConfig.dynamicCapture = { ...dynamicConfig, actionGroups: nextGroups }
      return nextConfig
    },
  })
  actionGroups.forEach((group, index) => {
    const name = configToText(group.name || group.key || `规格组 ${index + 1}`)
    targets.push(
      {
        key: `dynamicCapture.actionGroups.${index}.groupSelector`,
        label: `${name}：组范围选择器`,
        keyPath: ['dynamicCapture', 'actionGroups', index, 'groupSelector'],
        findByPath: ['dynamicCapture', 'actionGroups', index, 'groupFindBy'],
        hint: '可选。用于把颜色、尺寸等选项限制在某个容器内。',
      },
      {
        key: `dynamicCapture.actionGroups.${index}.optionSelector`,
        label: `${name}：选项选择器`,
        keyPath: ['dynamicCapture', 'actionGroups', index, 'optionSelector'],
        findByPath: ['dynamicCapture', 'actionGroups', index, 'optionFindBy'],
        hint: '规格按钮 selector，例如颜色按钮或尺寸按钮。',
      },
      {
        key: `dynamicCapture.actionGroups.${index}.disabledSelector`,
        label: `${name}：禁用选项选择器`,
        keyPath: ['dynamicCapture', 'actionGroups', index, 'disabledSelector'],
        findByPath: ['dynamicCapture', 'actionGroups', index, 'optionFindBy'],
        hint: '用于识别不可选规格，例如 disabled、售罄、置灰选项。',
      },
    )
  })

  captureFields.forEach((field, index) => {
    const name = configToText(field.name || field.dataColumn || field.key || `字段 ${index + 1}`)
    targets.push({
      key: `dynamicCapture.captureFields.${index}.selector`,
      label: `${name}：字段选择器`,
      keyPath: ['dynamicCapture', 'captureFields', index, 'selector'],
      findByPath: ['dynamicCapture', 'captureFields', index, 'findBy'],
      hint: '用于采集价格、库存、SKU ID、图片等详情字段。',
    })
  })

  targets.push(
    dynamicCaptureAppendFieldWriteTarget('price', '新增价格字段', '价格字段通常用于 SKU 组合后的价格。'),
    dynamicCaptureAppendFieldWriteTarget('stockStatus', '新增库存字段', '库存字段通常用于记录有货、缺货、售罄等状态。'),
  )
  targets.push({
    key: 'dynamicCapture.waitForChangeSelector',
    label: '联动等待变化选择器',
    keyPath: ['dynamicCapture', 'waitForChangeSelector'],
    findByPath: ['dynamicCapture', 'waitForChangeFindBy'],
    hint: '用于点击规格后等待价格、库存或图片区域变化。',
  })

  return targets
}

function dynamicCaptureAppendFieldWriteTarget(name: string, label: string, hint: string): SelectorWriteTarget {
  return {
    key: `dynamicCapture.captureFields.append.${name}`,
    label,
    hint,
    apply: ({ node, findBy, selectorValue }) => {
      const nextConfig = cloneConfig(node.config)
      const dynamicConfig = dynamicCaptureRecordFromValue(node.config.dynamicCapture)
      const nextFields = configArray<unknown>(dynamicConfig.captureFields).map(field => recordFromUnknown(field))
      const existingIndex = nextFields.findIndex(field => configToText(field.name || field.dataColumn || field.key).trim() === name)
      const patch = {
        enabled: true,
        name,
        selector: selectorValue,
        findBy,
        source: 'text',
        multiple: false,
        required: false,
      }
      if (existingIndex >= 0) {
        nextFields[existingIndex] = { ...nextFields[existingIndex], ...patch }
      } else {
        nextFields.push(patch)
      }
      nextConfig.dynamicCapture = { ...dynamicConfig, captureFields: nextFields }
      return nextConfig
    },
  }
}

function configLabel(key: string): string {
  const labels: Record<string, string> = {
    url: 'URL',
    body: 'Body',
    code: '代码',
    action: '动作',
    actionElMaxWaitTime: '动作元素等待秒',
    actionElSelector: '动作元素选择器',
    actionPageMaxWaitTime: '页面等待秒',
    active: '设为活动',
    accept: '接受',
    activeTab: '设为活动标签页',
    activeTabLoaded: '活动标签页加载完成',
    addBOMHeader: 'CSV BOM 头',
    addExtraRow: '添加额外行',
    allWindows: '全部窗口',
    assignVariable: '分配到变量',
    attributeName: '属性名',
    attributeValue: '属性值',
    captureActiveTab: '捕获活动标签页',
    clearLoop: '清除循环状态',
    clearValue: '输入前清空',
    closeType: '关闭类型',
    color: '颜色',
    contentType: '内容类型',
    context: '上下文',
    copySelectedText: '复制选中文本',
    createIfNoMatch: '无匹配时创建',
    css: 'CSS',
    csvDelimiter: 'CSV 分隔符',
    dataColumn: '数据列',
    dataList: '数据列表',
    dataPath: '数据路径',
    dataSource: '数据源',
    dataToExport: '导出数据源',
    dataToCopy: '要复制的文本',
    debugBreakpoint: '调试断点',
    deleteList: '删除列表',
    disableBlock: '禁用节点',
    downloadId: '下载 ID',
    endIdxEnabled: '启用结束索引',
    endIndex: '结束索引',
    errorMessage: '错误信息',
    eventParams: '事件参数',
    eventType: '事件类型',
    eventName: '事件名称',
    exceptCurrent: '排除当前工作流',
    executeId: '执行 ID',
    expression: '表达式',
    ext: '图片类型',
    extraRowDataColumn: '额外行数据列',
    extraRowValue: '额外行值',
    filePaths: '文件路径',
    fileQuery: '文件查询',
    fileName: '文件名',
    filename: '文件名',
    filePath: '文件路径',
    findBy: '查找方式',
    findTabBy: '查找标签页方式',
    flowBlockId: '流程节点 ID',
    fontSize: '字体大小',
    fromNumber: '起始数字',
    fullPage: '整页截图',
    getAll: '获取全部',
    getValue: '获取表单值',
    globalData: '全局数据',
    groupName: '组名',
    headers: '请求头',
    height: '高度',
    html: 'HTML',
    iconUrl: '图标 URL',
    incognito: '无痕窗口',
    includeTags: '包含 HTML 标签',
    increaseBy: '增加值',
    inGroup: '加入标签页组',
    insertAllGlobalData: '插入全部全局数据',
    insertAllVars: '插入全部变量',
    insertAt: '插入方式',
    insertVars: '指定变量',
    itemProperties: '属性列表',
    jsonCode: 'JSON 代码',
    keys: '按键',
    keysToPress: '按键列表',
    left: '左侧',
    loadMoreAction: '加载更多动作',
    loopData: '循环数据',
    loopId: '循环 ID',
    loopThrough: '循环来源',
    matchPattern: '匹配模式',
    message: '消息',
    method: 'Method',
    multiple: '匹配多个元素',
    name: '名称',
    note: '注释',
    onConflict: '冲突处理',
    openInNewTab: '新标签页打开',
    optionPosition: '选项位置',
    pressTime: '按下时长毫秒',
    preloadScripts: '预加载脚本',
    prefixText: '前缀文本',
    promptText: '提示文本',
    qMatchPatterns: '查询匹配模式',
    qTitle: '查询标签页标题',
    quality: '图片质量',
    refKey: 'Google 表格引用 Key',
    referenceKey: 'Google 表格引用 Key',
    regex: '正则',
    regexExp: '正则标记',
    repeatFor: '重复次数',
    replaceVal: '替换值',
    responseType: '响应类型',
    resumeLastWorkflow: '从上次工作流继续',
    retryConditions: '重试条件',
    retryCount: '重试次数',
    retryTimeout: '重试间隔毫秒',
    reverseLoop: '反向循环',
    runBeforeLoad: '页面加载前运行',
    saveData: '保存到表格列',
    saveDownloadIds: '保存下载 ID',
    saveToColumn: '保存到表格列',
    saveToComputer: '保存到电脑',
    saveToGDrive: '保存到 Google Drive',
    scrollIntoView: '滚动到可视区域',
    scrollTarget: '滚动目标',
    continuousScroll: '持续滚动',
    scrollTimeout: '保护超时毫秒',
    scrollWait: '每次滚动等待毫秒',
    scrollToBottom: '滚动到底部',
    scrollX: '横向滚动增量',
    scrollY: '纵向滚动增量',
    selectOptionBy: '选择选项方式',
    selected: '选中',
    selector: 'CSS Selector',
    selectorAction: 'Selector Action',
    setAsActiveTab: '设为活动标签页',
    smooth: '平滑滚动',
    sortByProperty: '按属性排序',
    specificFlow: '指定流程',
    startIdxEnabled: '启用开始索引',
    startIndex: '开始索引',
    suffixText: '后缀文本',
    tabIndex: '标签页序号',
    tabLoadedUrl: '标签页加载 URL',
    tabTitle: '标签页标题',
    tabUrl: '标签页网址',
    tabZoom: '标签页缩放',
    target: '目标',
    text: '文本',
    throwError: '抛出错误',
    time: '时间毫秒',
    title: '标题',
    toNumber: '结束数字',
    top: '顶部',
    triggerType: '触发类型',
    type: '类型',
    updatePrevTab: '更新前一个标签页引用',
    useJson: '使用 JSON 配置',
    useTextContent: '使用 textContent',
    userAgent: 'User-Agent',
    value: '输入值',
    varSourceName: '变量源',
    variableName: '变量名',
    waitTabLoaded: '等待标签页加载',
    waitTabLoadedTimeout: '等待加载超时',
    waitForDownload: '等待文件下载完成',
    waitForSelector: '等待元素出现',
    waitSelectorTimeout: '选择器超时',
    width: '宽度',
    windowState: '窗口状态',
    windowType: '窗口类型',
    workflowsToStop: '指定工作流 ID 列表',
    workflowId: '工作流 ID',
    xlsRange: 'xlsx 范围',
    xlsSheet: 'xlsx 工作表',
    timeoutMs: '超时毫秒',
    durationMs: '等待毫秒',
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

function selectorCandidateKind(value: string): SelectorValueKind {
  return value === 'xpath' ? 'xpath' : 'cssSelector'
}

function selectorKindText(value: SelectorValueKind): string {
  return value === 'xpath' ? 'XPath' : 'CSS Selector'
}

function selectorResultIsUsable(result: ProtoRpaElementSelectorResult | null | undefined): result is ProtoRpaElementSelectorResult {
  if (!result) return false
  if (result.picked) return true
  if (stringFromUnknown(result.cssSelector).trim() || stringFromUnknown(result.xpath).trim()) return true
  const listData = recordFromUnknown(result.listData)
  return Boolean(
    stringFromUnknown(listData.itemSelector).trim()
      || stringFromUnknown(listData.relativeSelector).trim()
      || stringFromUnknown(listData.selector).trim(),
  )
}

function selectorStabilityFromScore(score: number): 'high' | 'medium' | 'low' {
  if (score >= 86) return 'high'
  if (score >= 62) return 'medium'
  return 'low'
}

function selectorStabilityText(value: string): string {
  if (value === 'high') return '高稳定'
  if (value === 'medium') return '中稳定'
  if (value === 'low') return '低稳定'
  return value || '未评分'
}

function selectorStabilityBadgeVariant(value: string): 'default' | 'success' | 'error' | 'warning' | 'info' {
  if (value === 'high') return 'success'
  if (value === 'medium') return 'warning'
  if (value === 'low') return 'error'
  return 'default'
}

function selectorPathSegmentSummary(segment: ProtoRpaElementSelectorPathSegment): string {
  const selector = formatRectValue(segment.selector || segment.hostSelector || '')
  const hostSelector = formatRectValue(segment.hostSelector || '')
  const tagName = formatRectValue(segment.tagName || '')
  const src = formatRectValue(segment.src || '')
  const frameUrl = formatRectValue(segment.frameUrl || '')
  const mode = formatRectValue(segment.mode || '')
  const parts = [
    tagName ? `标签: ${tagName}` : '',
    hostSelector ? `Host: ${hostSelector}` : '',
    selector ? `Selector: ${selector}` : '',
    src ? `src: ${src}` : '',
    frameUrl ? `URL: ${frameUrl}` : '',
    mode ? `mode: ${mode}` : '',
  ].filter(Boolean)
  return parts.join(' / ') || '-'
}

function selectorActionKeyText(key: string): string {
  const labels: Record<string, string> = {
    findBy: '查找方式',
    recommendedSelector: '推荐选择器',
    needsFrameSwitch: '需要切换框架',
    needsShadowPierce: '需要穿透 Shadow',
    actionHint: '动作提示',
    stabilityScore: '稳定性分数',
  }
  return labels[key] || key
}

function appendSelectorHistory(history: ProtoRpaElementSelectorResult[], result: ProtoRpaElementSelectorResult): ProtoRpaElementSelectorResult[] {
  if (!selectorResultIsUsable(result)) return history
  const key = `${result.pageUrl}|${result.cssSelector}|${result.xpath}`
  const next = [result, ...history.filter(item => `${item.pageUrl}|${item.cssSelector}|${item.xpath}` !== key)]
  return next.slice(0, 20)
}

function selectorRectSummary(rect: Record<string, number | string>): string {
  const index = formatRectValue(rect.index ?? '')
  const left = formatRectValue(rect.left ?? rect.x ?? '')
  const top = formatRectValue(rect.top ?? rect.y ?? '')
  const pageX = formatRectValue(rect.pageX ?? '')
  const pageY = formatRectValue(rect.pageY ?? '')
  const width = formatRectValue(rect.width ?? '')
  const height = formatRectValue(rect.height ?? '')
  const text = String(rect.text || '').trim()
  const prefix = index ? `#${index} ` : ''
  const position = `视口(${left}, ${top}) / 页面(${pageX || '-'}, ${pageY || '-'}) / ${width} x ${height}`
  return text ? `${prefix}${position} / ${text}` : `${prefix}${position}`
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
