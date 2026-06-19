import { DragEvent as ReactDragEvent, FormEvent, KeyboardEvent as ReactKeyboardEvent, PointerEvent as ReactPointerEvent, WheelEvent as ReactWheelEvent, useEffect, useMemo, useRef, useState, type CSSProperties, type ReactNode } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import {
  ArrowLeft,
  ArrowLeftRight,
  BookOpen,
  Blocks,
  Bell,
  Braces,
  CheckCircle2,
  ChevronDown,
  ChevronRight,
  CircleDot,
  Clipboard as ClipboardIcon,
  Clock,
  Code2,
  Copy,
  Cookie,
  Database,
  Download,
  Eye,
  FileText,
  FileUp,
  GitBranch,
  Globe2,
  History,
  Keyboard,
  Link2,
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
  type LucideIcon,
} from 'lucide-react'
import { Badge, Button, ConfirmModal, FormItem, Input, Modal, Select, Textarea, toast } from '../../../shared/components'
import {
  cancelRpaDesignerRun,
  createRpaWorkflow,
  deleteRpaWorkflow,
  getRpaElementSelectorResult,
  listRpaWorkflows,
  onRpaDesignerRunEvent,
  runRpaDesignerWorkflow,
  startRpaDesignerSession,
  startRpaElementSelector,
  stopRpaElementSelector,
  updateRpaWorkflow,
  type ProtoRpaDesignerSessionInfo,
  type ProtoRpaDesignerResumeContext,
  type ProtoRpaDesignerRunEvent,
  type ProtoRpaDesignerRunMode,
  type ProtoRpaDesignerRunResult,
  type ProtoRpaDesignerStepLog,
  type ProtoRpaElementSelectorResult,
  type ProtoRpaWorkflow,
  type ProtoRpaWorkflowInput,
} from '../../../shared/backend/client'
import { useBrowserSharedData } from '../stores/browserSharedDataStore'

type DesignerTabKey = 'workflows' | 'packages' | 'plans' | 'storage' | 'logs' | 'settings' | 'elementSelector'
type SaveStatus = 'idle' | 'dirty' | 'saving' | 'saved'
type RunDesignerOptions = {
  resumeContext?: ProtoRpaDesignerResumeContext
  targetUrl?: string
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

type WorkflowNodeConfig = Record<string, unknown>

type DefinitionChangeOptions = {
  recordHistory?: boolean
  historySnapshot?: WorkflowDefinition
  forceHistory?: boolean
}

type DefinitionChangeHandler = (updater: (current: WorkflowDefinition) => WorkflowDefinition, options?: DefinitionChangeOptions) => void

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
}

type CanvasViewportState = {
  scrollLeft: number
  scrollTop: number
  clientWidth: number
  clientHeight: number
}

type CanvasRect = {
  left: number
  top: number
  right: number
  bottom: number
}

type ConnectDragState = {
  sourceId: string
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
}

type SelectorValueKind = 'cssSelector' | 'xpath'

type SelectorWriteTarget = {
  key: string
  label: string
  findByKey?: string
  patch?: WorkflowNodeConfig
}

type ConfigFieldKind = 'text' | 'textarea' | 'number' | 'boolean' | 'select' | 'json' | 'parameters' | 'string-list' | 'object-list'

type ConfigFieldOption = {
  value: string
  label: string
}

type ConfigObjectFieldDefinition = {
  key: string
  label: string
  kind?: 'text' | 'number' | 'boolean' | 'select'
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
  visible?: (config: WorkflowNodeConfig, node: WorkflowNode) => boolean
  objectFields?: ConfigObjectFieldDefinition[]
  addLabel?: string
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
const canvasWidth = 1320
const canvasHeight = 900
const workflowNodeWidth = 218
const workflowNodeHeight = 108
const workflowNodeOutputX = 214
const workflowNodeInputX = -4
const workflowNodePortY = 54
const minCanvasZoom = 0.5
const maxCanvasZoom = 1.8
const canvasZoomStep = 0.1
const edgeTypeOptions = [
  { value: 'normal', label: '普通连线' },
  { value: 'success', label: '成功连线' },
  { value: 'fallback', label: '失败 / fallback' },
  { value: 'condition-true', label: '条件为真' },
  { value: 'condition-false', label: '条件为假' },
]
const edgePathStrategyOptions = [
  { value: 'bezier', label: '贝塞尔曲线' },
  { value: 'straight', label: '直线' },
  { value: 'step', label: '折线路径' },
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
const selectorFindOptions = [
  { value: 'cssSelector', label: 'CSS Selector' },
  { value: 'xpath', label: 'XPath' },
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
const dataToExportOptions = [
  { value: 'data-columns', label: '数据列' },
  { value: 'google-sheets', label: 'Google 表格' },
  { value: 'variable', label: '变量' },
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
const saveTargetFields: ConfigFieldDefinition[] = [
  { key: 'assignVariable', label: '分配到变量', kind: 'boolean' },
  { key: 'variableName', label: '变量名', kind: 'text', placeholder: 'variableName', required: true, visible: configFieldVisibleBool('assignVariable') },
  { key: 'saveData', label: '保存到表格列', kind: 'boolean' },
  { key: 'dataColumn', label: '数据列', kind: 'text', placeholder: 'column_name', visible: configFieldVisibleBool('saveData') },
]
const extraRowFields: ConfigFieldDefinition[] = [
  { key: 'addExtraRow', label: '添加额外行', kind: 'boolean' },
  { key: 'extraRowValue', label: '额外行值', kind: 'text', placeholder: 'Text', visible: configFieldVisibleBool('addExtraRow') },
  { key: 'extraRowDataColumn', label: '额外行数据列', kind: 'text', visible: configFieldVisibleBool('addExtraRow') },
]
const selectorBaseFields: ConfigFieldDefinition[] = [
  { key: 'findBy', label: '查找方式', kind: 'select', options: selectorFindOptions },
  { key: 'selector', label: '选择器', kind: 'textarea', placeholder: '.element 或 //element', rows: 2, span: 'full', required: true },
  { key: 'waitForSelector', label: '等待元素出现', kind: 'boolean' },
  { key: 'waitSelectorTimeout', label: '等待超时毫秒', kind: 'number', min: 0, visible: configFieldVisibleBool('waitForSelector') },
  { key: 'multiple', label: '匹配多个元素', kind: 'boolean' },
  { key: 'markEl', label: '标记元素', kind: 'boolean', visible: configFieldVisibleEquals('findBy', 'cssSelector') },
]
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
        { key: 'variableName', label: '变量名', kind: 'text', required: true, visible: configFieldVisibleEquals('dataToExport', 'variable') },
        { key: 'name', label: '文件名', kind: 'text', placeholder: 'unnamed' },
        { key: 'onConflict', label: '冲突处理', kind: 'select', options: onConflictOptions },
        { key: 'type', label: 'Export as', kind: 'select', options: dataExportOptions },
        { key: 'addBOMHeader', label: 'CSV BOM Header', kind: 'boolean', visible: configFieldVisibleEquals('type', 'csv') },
        { key: 'csvDelimiter', label: 'CSV Delimiter', kind: 'text', placeholder: ',', visible: configFieldVisibleEquals('type', 'csv') },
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
    { title: '模块组', fields: [{ key: 'name', label: '组名', kind: 'text' }, { key: 'blocks', label: 'Blocks JSON', kind: 'json', rows: 6, span: 'full' }] },
  ],
  clipboard: [
    {
      title: '剪切板',
      fields: [
        { key: 'type', label: '动作', kind: 'select', options: [{ value: 'get', label: 'Get text' }, { value: 'insert', label: 'Insert text' }] },
        { key: 'copySelectedText', label: '复制选中文本', kind: 'boolean', visible: configFieldVisibleEquals('type', 'insert') },
        { key: 'dataToCopy', label: '要复制的文本', kind: 'textarea', rows: 4, span: 'full', visible: configFieldsAll(configFieldVisibleEquals('type', 'insert'), configFieldVisibleNotBool('copySelectedText')) },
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
        { key: 'findTabBy', label: 'Find tab by', kind: 'select', options: [{ value: 'match-patterns', label: 'Match patterns' }, { value: 'tab-title', label: 'Tab title' }, { value: 'next-tab', label: 'Next tab' }, { value: 'prev-tab', label: 'Previous tab' }, { value: 'tab-index', label: 'Tab index' }] },
        { key: 'matchPattern', label: 'Match pattern', kind: 'text', placeholder: 'https://example.com/*', required: true, visible: configFieldVisibleEquals('findTabBy', 'match-patterns') },
        { key: 'tabTitle', label: 'Tab title', kind: 'text', visible: configFieldVisibleEquals('findTabBy', 'tab-title') },
        { key: 'tabIndex', label: 'Index', kind: 'number', min: 0, visible: configFieldVisibleEquals('findTabBy', 'tab-index') },
        { key: 'createIfNoMatch', label: '无匹配时创建', kind: 'boolean', visible: configFieldVisibleIn('findTabBy', ['match-patterns', 'tab-title']) },
        { key: 'url', label: '创建时 URL', kind: 'text', placeholder: 'https://example.com', visible: configFieldsAll(configFieldVisibleIn('findTabBy', ['match-patterns', 'tab-title']), configFieldVisibleBool('createIfNoMatch')) },
        { key: 'activeTab', label: '设为活动标签页', kind: 'boolean' },
      ],
    },
  ],
  'new-window': [
    {
      title: '新建窗口',
      fields: [
        { key: 'type', label: 'Type', kind: 'select', options: ['normal', 'popup', 'panel'].map(value => ({ value, label: value })) },
        { key: 'url', label: 'URL (optional)', kind: 'text', placeholder: 'https://example.com' },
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
    { title: '关闭标签页/窗口', fields: [{ key: 'closeType', label: 'Close', kind: 'select', options: [{ value: 'tab', label: 'tab' }, { value: 'window', label: 'window' }] }, { key: 'activeTab', label: '关闭活动标签页', kind: 'boolean', visible: configFieldVisibleEquals('closeType', 'tab') }, { key: 'url', label: 'Match pattern', kind: 'text', placeholder: 'http://example.com/*', visible: configFieldsAll(configFieldVisibleEquals('closeType', 'tab'), configFieldVisibleNotBool('activeTab')) }, { key: 'allWindows', label: '全部窗口', kind: 'boolean', visible: configFieldVisibleEquals('closeType', 'window') }] },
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
        { key: 'dataColumn', label: '数据列', kind: 'text', visible: configFieldVisibleBool('saveToColumn') },
        { key: 'assignVariable', label: '分配到变量', kind: 'boolean' },
        { key: 'variableName', label: '变量名', kind: 'text', visible: configFieldVisibleBool('assignVariable') },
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
    { title: '查找元素', fields: selectorBaseFields },
  ],
  'get-text': [
    { title: '查找元素', fields: selectorBaseFields },
    { title: '提取文本', fields: [{ key: 'regex', label: 'Regex', kind: 'text' }, { key: 'regexExp', label: 'Regex flags', kind: 'string-list', addLabel: '添加 flag' }, { key: 'prefixText', label: '前缀文本', kind: 'text' }, { key: 'suffixText', label: '后缀文本', kind: 'text' }, { key: 'includeTags', label: '包含 HTML 标签', kind: 'boolean' }, { key: 'useTextContent', label: '使用 textContent', kind: 'boolean' }] },
    { title: '保存结果', fields: [...saveTargetFields, ...extraRowFields] },
  ],
  'element-scroll': [
    { title: '查找元素', fields: selectorBaseFields.filter(field => field.key !== 'multiple') },
    { title: '滚动', fields: [{ key: 'scrollIntoView', label: '滚动到可视区域', kind: 'boolean' }, { key: 'scrollX', label: 'Scroll X', kind: 'number', visible: configFieldVisibleNotBool('scrollIntoView') }, { key: 'scrollY', label: 'Scroll Y', kind: 'number', visible: configFieldVisibleNotBool('scrollIntoView') }, { key: 'smooth', label: '平滑滚动', kind: 'boolean' }, { key: 'incX', label: '增量 X', kind: 'boolean', visible: configFieldVisibleNotBool('scrollIntoView') }, { key: 'incY', label: '增量 Y', kind: 'boolean', visible: configFieldVisibleNotBool('scrollIntoView') }] },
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
    { title: '代码', fields: [{ key: 'code', label: 'JavaScript', kind: 'textarea', rows: 12, span: 'full', required: true }, { key: 'preloadScripts', label: 'Preload scripts', kind: 'object-list', span: 'full', addLabel: '添加 Script', objectFields: [{ key: 'src', label: 'Script URL', placeholder: 'http://example.com/script.js' }, { key: 'removeAfterExec', label: '执行后移除', kind: 'boolean' }] }] },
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
    { title: '文件', fields: [{ key: 'filePaths', label: '文件路径 / URL / base64', kind: 'string-list', span: 'full', addLabel: '添加文件' }] },
  ],
  'hover-element': [
    { title: '查找元素', fields: selectorBaseFields },
  ],
  'save-assets': [
    { title: '资源来源', fields: [{ key: 'type', label: '内容类型', kind: 'select', options: [{ value: 'element', label: 'Element' }, { value: 'url', label: 'URL' }] }, ...selectorBaseFields.map(field => ({ ...field, visible: configFieldVisibleEquals('type', 'element') })), { key: 'url', label: 'URL', kind: 'text', placeholder: 'https://example.com/picture.png', required: true, visible: configFieldVisibleEquals('type', 'url') }] },
    { title: '下载', fields: [{ key: 'filename', label: '文件名', kind: 'text', placeholder: 'image.jpeg' }, { key: 'onConflict', label: '冲突处理', kind: 'select', options: onConflictOptions }, { key: 'saveDownloadIds', label: '保存 Download IDs', kind: 'boolean' }, ...saveTargetFields.map(field => ({ ...field, visible: field.visible ? configFieldsAll(configFieldVisibleBool('saveDownloadIds'), field.visible) : configFieldVisibleBool('saveDownloadIds') }))] },
  ],
  'press-key': [
    { title: '按键', fields: [{ key: 'selector', label: '目标元素（可选）', kind: 'text', placeholder: 'CSS Selector or XPath' }, { key: 'action', label: '动作', kind: 'select', options: [{ value: 'press-key', label: 'Press key' }, { value: 'multiple-keys', label: 'Multiple keys' }] }, { key: 'keys', label: 'Key', kind: 'text', placeholder: 'Enter, Esc, Ctrl+K', visible: configFieldVisibleEquals('action', 'press-key') }, { key: 'keysToPress', label: 'Keys', kind: 'textarea', rows: 4, span: 'full', visible: configFieldVisibleEquals('action', 'multiple-keys') }, { key: 'pressTime', label: '按下时长毫秒', kind: 'number', min: 0 }] },
  ],
  'create-element': [
    { title: '插入位置', fields: [{ key: 'findBy', label: '查找方式', kind: 'select', options: selectorFindOptions }, { key: 'selector', label: '目标选择器', kind: 'text', placeholder: 'body', required: true }, { key: 'insertAt', label: '插入方式', kind: 'select', options: ['before', 'after', 'prev-sibling', 'next-sibling', 'replace'].map(value => ({ value, label: value })) }, { key: 'runBeforeLoad', label: 'Run before page loaded', kind: 'boolean' }, { key: 'waitForSelector', label: '等待目标元素', kind: 'boolean' }, { key: 'waitSelectorTimeout', label: '等待超时毫秒', kind: 'number', min: 0, visible: configFieldVisibleBool('waitForSelector') }] },
    { title: '内容', fields: [{ key: 'html', label: 'HTML', kind: 'textarea', rows: 6, span: 'full' }, { key: 'css', label: 'CSS', kind: 'textarea', rows: 6, span: 'full' }, { key: 'javascript', label: 'JavaScript', kind: 'textarea', rows: 6, span: 'full' }, { key: 'preloadScripts', label: 'Preload scripts', kind: 'object-list', span: 'full', addLabel: '添加预加载资源', objectFields: [{ key: 'type', label: 'Type', kind: 'select', options: [{ value: 'script', label: 'Script' }, { value: 'style', label: 'Style' }] }, { key: 'src', label: 'URL', placeholder: 'https://example.com/script.js' }] }] },
  ],
  'repeat-task': [
    { title: '重复任务', fields: [{ key: 'repeatFor', label: 'Repeat for', kind: 'number', min: 1, required: true }] },
  ],
  conditions: [
    { title: '条件路径', fields: [{ key: 'conditions', label: 'Conditions JSON', kind: 'json', rows: 8, span: 'full' }, { key: 'retryConditions', label: '重试条件', kind: 'boolean' }, { key: 'retryCount', label: '重试次数', kind: 'number', min: 1, visible: configFieldVisibleBool('retryConditions') }, { key: 'retryTimeout', label: '重试间隔毫秒', kind: 'number', min: 200, visible: configFieldVisibleBool('retryConditions') }] },
  ],
  'element-exists': [
    { title: '元素存在', fields: [{ key: 'findBy', label: '查找方式', kind: 'select', options: selectorFindOptions }, { key: 'selector', label: '选择器', kind: 'text', placeholder: '.element 或 //element', required: true }, { key: 'tryCount', label: 'Try for', kind: 'number', min: 1 }, { key: 'timeout', label: 'Timeout', kind: 'number', min: 200 }, { key: 'markEl', label: '标记元素', kind: 'boolean' }, { key: 'throwError', label: '不存在时抛出错误', kind: 'boolean' }] },
  ],
  'while-loop': [
    { title: 'While 条件', fields: [{ key: 'conditions', label: 'Conditions JSON', kind: 'json', rows: 8, span: 'full' }] },
  ],
  'loop-data': [
    { title: '循环数据', fields: [{ key: 'loopId', label: 'Loop ID', kind: 'text', required: true }, { key: 'loopThrough', label: 'Loop through', kind: 'select', options: [{ value: 'data-columns', label: 'Data columns' }, { value: 'numbers', label: 'Numbers' }, { value: 'google-sheets', label: 'Google Sheets' }, { value: 'variable', label: 'Variable' }, { value: 'custom-data', label: 'Custom data' }, { value: 'elements', label: 'Elements' }] }, { key: 'referenceKey', label: 'Google Sheets refKey', kind: 'text', visible: configFieldVisibleEquals('loopThrough', 'google-sheets') }, { key: 'variableName', label: '变量名', kind: 'text', visible: configFieldVisibleEquals('loopThrough', 'variable') }, { key: 'elementSelector', label: '元素选择器', kind: 'text', visible: configFieldVisibleEquals('loopThrough', 'elements') }, { key: 'loopData', label: 'Custom data JSON', kind: 'json', rows: 8, span: 'full', visible: configFieldVisibleEquals('loopThrough', 'custom-data') }, { key: 'fromNumber', label: 'From', kind: 'number', visible: configFieldVisibleEquals('loopThrough', 'numbers') }, { key: 'toNumber', label: 'To', kind: 'number', visible: configFieldVisibleEquals('loopThrough', 'numbers') }, { key: 'maxLoop', label: 'Max loop', kind: 'number', min: 0, visible: configFieldVisibleNotEquals('loopThrough', 'numbers') }, { key: 'startIndex', label: 'Start index', kind: 'number', min: 0, visible: configFieldsAll(configFieldVisibleNotEquals('loopThrough', 'numbers'), configFieldVisibleNotBool('resumeLastWorkflow')) }, { key: 'resumeLastWorkflow', label: '从上次 workflow 继续', kind: 'boolean', visible: configFieldVisibleNotEquals('loopThrough', 'numbers') }, { key: 'reverseLoop', label: '反向循环', kind: 'boolean', visible: configFieldVisibleNotEquals('loopThrough', 'numbers') }, { key: 'waitForSelector', label: '等待元素', kind: 'boolean', visible: configFieldVisibleEquals('loopThrough', 'elements') }, { key: 'waitSelectorTimeout', label: '等待超时毫秒', kind: 'number', visible: configFieldsAll(configFieldVisibleEquals('loopThrough', 'elements'), configFieldVisibleBool('waitForSelector')) }] },
  ],
  'loop-elements': [
    { title: '循环元素', fields: [{ key: 'loopId', label: 'Loop ID', kind: 'text', required: true }, { key: 'findBy', label: '查找方式', kind: 'select', options: selectorFindOptions }, { key: 'selector', label: '元素选择器', kind: 'text', required: true }, { key: 'maxLoop', label: 'Max loop', kind: 'number', min: 0 }, { key: 'reverseLoop', label: '反向循环', kind: 'boolean' }, { key: 'loadMoreAction', label: 'Load more action', kind: 'select', options: [{ value: 'none', label: 'None' }, { value: 'scroll', label: 'Scroll' }, { value: 'click', label: 'Click' }] }, { key: 'scrollToBottom', label: '滚动到底部', kind: 'boolean' }, { key: 'actionElSelector', label: '动作元素选择器', kind: 'text', visible: configFieldVisibleEquals('loadMoreAction', 'click') }, { key: 'actionElMaxWaitTime', label: '动作元素等待秒', kind: 'number', min: 0 }, { key: 'actionPageMaxWaitTime', label: '页面等待秒', kind: 'number', min: 0 }, { key: 'waitForSelector', label: '等待元素', kind: 'boolean' }, { key: 'waitSelectorTimeout', label: '等待超时毫秒', kind: 'number', visible: configFieldVisibleBool('waitForSelector') }] },
  ],
  'loop-breakpoint': [
    { title: '循环断点', fields: [{ key: 'loopId', label: 'Loop ID', kind: 'text' }, { key: 'clearLoop', label: '清除循环状态', kind: 'boolean' }] },
  ],
  'insert-data': [
    { title: '插入数据', fields: [{ key: 'dataList', label: 'Data list', kind: 'object-list', span: 'full', addLabel: '添加数据', objectFields: [{ key: 'name', label: 'Column / Variable' }, { key: 'value', label: 'Value' }] }] },
  ],
  'delete-data': [
    { title: '删除数据', fields: [{ key: 'deleteList', label: 'Delete list', kind: 'object-list', span: 'full', addLabel: '添加删除项', objectFields: [{ key: 'name', label: 'Column / Variable' }, { key: 'type', label: 'Type' }] }] },
  ],
  'log-data': [
    { title: '获取日志数据', fields: [{ key: 'workflowId', label: 'Workflow ID', kind: 'text' }, ...saveTargetFields] },
  ],
  'slice-variable': [
    { title: '切片变量', fields: [{ key: 'variableName', label: '变量名', kind: 'text', required: true }, { key: 'startIdxEnabled', label: '启用开始索引', kind: 'boolean' }, { key: 'startIndex', label: 'Start index', kind: 'number', visible: configFieldVisibleBool('startIdxEnabled') }, { key: 'endIdxEnabled', label: '启用结束索引', kind: 'boolean' }, { key: 'endIndex', label: 'End index', kind: 'number', visible: configFieldVisibleBool('endIdxEnabled') }] },
  ],
  'increase-variable': [
    { title: '增加变量', fields: [{ key: 'variableName', label: '变量名', kind: 'text', required: true }, { key: 'increaseBy', label: '增加值', kind: 'number', required: true }] },
  ],
  'regex-variable': [
    { title: 'RegEx 变量', fields: [{ key: 'variableName', label: '变量名', kind: 'text', required: true }, { key: 'method', label: 'Method', kind: 'select', options: [{ value: 'match', label: 'Match' }, { value: 'replace', label: 'Replace' }] }, { key: 'expression', label: 'Expression', kind: 'text', required: true }, { key: 'flag', label: 'Flags', kind: 'string-list', addLabel: '添加 flag' }, { key: 'replaceVal', label: 'Replace value', kind: 'text', visible: configFieldVisibleEquals('method', 'replace') }] },
  ],
  'data-mapping': [
    { title: '数据映射', fields: [{ key: 'dataSource', label: 'Data source', kind: 'select', options: [{ value: 'table', label: 'Table' }, { value: 'variable', label: 'Variable' }] }, { key: 'varSourceName', label: '变量源', kind: 'text', visible: configFieldVisibleEquals('dataSource', 'variable') }, { key: 'sources', label: 'Sources', kind: 'object-list', span: 'full', addLabel: '添加映射', objectFields: [{ key: 'name', label: 'Source' }, { key: 'path', label: 'Path' }] }, ...saveTargetFields] },
  ],
  'sort-data': [
    { title: '排序数据', fields: [{ key: 'dataSource', label: 'Data source', kind: 'select', options: [{ value: 'table', label: 'Table' }, { value: 'variable', label: 'Variable' }] }, { key: 'varSourceName', label: '变量源', kind: 'text', visible: configFieldVisibleEquals('dataSource', 'variable') }, { key: 'sortByProperty', label: '按属性排序', kind: 'boolean' }, { key: 'itemProperties', label: '属性列表', kind: 'string-list', span: 'full', addLabel: '添加属性', visible: configFieldVisibleBool('sortByProperty') }, ...saveTargetFields] },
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
  'export-data': { disableBlock: false, name: '', refKey: '', type: 'json', description: '', variableName: '', csvDelimiter: ',', addBOMHeader: true, onConflict: 'uniquify', dataToExport: 'data-columns' },
  webhook: { disableBlock: false, description: '', url: '', body: '{}', headers: [], method: 'POST', timeout: 10000, dataPath: '', contentType: 'json', variableName: '', assignVariable: false, saveData: false, dataColumn: '', responseType: 'json' },
  'blocks-group': { disableBlock: false, name: '', blocks: [] },
  clipboard: { disableBlock: false, description: '', type: 'get', assignVariable: false, variableName: '', saveData: true, dataColumn: '', dataToCopy: '', copySelectedText: false },
  'wait-connections': { disableBlock: false, description: '', timeout: 10000, specificFlow: false, flowBlockId: '' },
  notification: { disableBlock: false, description: '', message: '', iconUrl: '', imageUrl: '', title: 'Hello world!' },
  note: { disableBlock: false, note: '', drawing: false, width: 280, height: 168, color: 'white', fontSize: 'regular' },
  'workflow-state': { disableBlock: false, description: '', type: 'stop-current', exceptCurrent: false, workflowsToStop: [], throwError: false, errorMessage: '' },
  'parameter-prompt': { disableBlock: false, description: '', timeout: 60000, parameters: [] },
  'active-tab': { disableBlock: false },
  'new-tab': { disableBlock: false, description: '', url: '', userAgent: '', active: true, tabZoom: 1, inGroup: false, waitTabLoaded: false, updatePrevTab: false, customUserAgent: false },
  'switch-tab': { disableBlock: false, description: '', url: '', tabIndex: 0, tabTitle: '', matchPattern: '', activeTab: true, createIfNoMatch: false, findTabBy: 'match-patterns' },
  'new-window': { disableBlock: false, description: '', top: 0, left: 0, width: 0, url: '', height: 0, type: 'normal', incognito: false, windowState: 'normal' },
  'go-back': { disableBlock: false },
  'forward-page': { disableBlock: false },
  'close-tab': { disableBlock: false, url: '', description: '', activeTab: true, closeType: 'tab', allWindows: false },
  'take-screenshot': { description: '', disableBlock: false, fileName: '', ext: 'png', quality: 100, dataColumn: '', variableName: '', selector: '', fullPage: false, saveToColumn: false, saveToComputer: true, assignVariable: false, captureActiveTab: true },
  'browser-event': { disableBlock: false, description: '', timeout: 10000, eventName: 'tab:loaded', setAsActiveTab: true, activeTabLoaded: true, tabLoadedUrl: '', tabUrl: '', fileQuery: '' },
  'handle-dialog': { disableBlock: false, description: '', accept: true, promptText: '' },
  'handle-download': { disableBlock: false, description: '', filename: '', timeout: 20000, onConflict: 'uniquify', waitForDownload: true, dataColumn: '', saveData: true, assignVariable: false, variableName: '', downloadId: '' },
  'reload-tab': { disableBlock: false },
  'tab-url': { disableBlock: false, description: '', type: 'active-tab', dataColumn: '', saveData: true, assignVariable: false, variableName: '', qTitle: '', qMatchPatterns: '' },
  cookie: { disableBlock: false, description: '', type: 'get', jsonCode: '{\n\n}', useJson: false, getAll: false, domain: '', expirationDate: '', path: '', sameSite: '', name: '', url: '', value: '', httpOnly: false, secure: false, session: false, assignVariable: false, variableName: '', saveData: true, dataColumn: '' },
  'event-click': { disableBlock: false, description: '', findBy: 'cssSelector', waitForSelector: false, waitSelectorTimeout: 5000, selector: '', markEl: false, multiple: false },
  'get-text': { disableBlock: false, description: '', findBy: 'cssSelector', waitForSelector: false, waitSelectorTimeout: 5000, selector: '', markEl: false, multiple: false, regex: '', prefixText: '', suffixText: '', regexExp: [], dataColumn: '', saveData: true, includeTags: false, addExtraRow: false, assignVariable: false, useTextContent: false, variableName: '', extraRowValue: '', extraRowDataColumn: '' },
  'element-scroll': { disableBlock: false, description: '', findBy: 'cssSelector', waitForSelector: false, waitSelectorTimeout: 5000, selector: 'html', markEl: false, multiple: false, scrollY: 0, scrollX: 0, incX: false, incY: false, smooth: false, scrollIntoView: false },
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
  'insert-data': { disableBlock: false, description: '', dataList: [] },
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
  defineBlock('clipboard', '剪切板', '通用', ClipboardIcon, '读取或写入剪切板文本', { action: 'get', text: '' }),
  defineBlock('wait-connections', '等待连接', '通用', ArrowLeftRight, '等待所有连接到达后继续', { timeout: '10000', specificFlow: 'false' }),
  defineBlock('notification', '通知', '通用', Bell, '显示系统通知', { title: 'Hello world!', message: '' }),
  defineBlock('note', '注释', '通用', MessageSquare, '在画布上记录说明', { note: '', color: 'white' }),
  defineBlock('workflow-state', '工作流状态', '通用', SlidersHorizontal, '停止或控制工作流状态', { action: 'stop-current' }),
  defineBlock('parameter-prompt', '参数提醒', '通用', Sparkles, '运行前提示输入参数', { timeout: '60000' }),

  defineBlock('active-tab', '活动标签页', '浏览器', Square, '设置当前标签页为活动标签页'),
  defineBlock('new-tab', '新建标签页', '浏览器', Globe2, '创建并打开新标签页', { url: '', active: 'true', waitTabLoaded: 'false' }),
  defineBlock('switch-tab', '切换标签页', '浏览器', ArrowLeftRight, '按匹配规则切换标签页', { matchPattern: '', createIfNoMatch: 'false' }),
  defineBlock('new-window', '新建窗口', '浏览器', Square, '创建新浏览器窗口', { url: '', windowState: 'normal', incognito: 'false' }),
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

  defineBlock('event-click', '点击元素', 'Web 点击互动', MousePointer2, '按 selector 点击页面元素', { selector: '', findBy: 'cssSelector', waitSelectorTimeout: '5000' }),
  defineBlock('get-text', '获取文本', 'Web 点击互动', FileText, '读取元素文本', { selector: '', variableName: '', includeTags: 'false' }),
  defineBlock('element-scroll', '滚动元素', 'Web 点击互动', ScrollText, '滚动指定元素或页面', { selector: 'html', scrollY: '0', scrollX: '0' }),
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

  defineBlock('repeat-task', '重复任务', '控制流', Repeat2, '从指定节点重复执行', { repeatFor: '1' }),
  defineBlock('conditions', '条件', '控制流', GitBranch, '根据条件分支执行', { expression: '' }),
  defineBlock('element-exists', '元素存在', '控制流', Eye, '判断元素是否存在', { selector: '', timeout: '500' }),
  defineBlock('while-loop', 'While 循环', '控制流', RotateCw, '条件成立时循环执行', { expression: '' }),
  defineBlock('loop-data', '循环数据', '控制流', Table2, '遍历表格、变量或自定义数据', { loopData: '', maxLoop: '0' }),
  defineBlock('loop-elements', '循环元素', '控制流', Repeat2, '遍历页面元素', { selector: '', action: 'none' }),
  defineBlock('loop-breakpoint', '循环断点', '控制流', Power, '告诉循环在哪里停止'),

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

export function RpaDesignerPage() {
  const navigate = useNavigate()
  const { workflowId } = useParams()
  const { profiles, loading: sharedLoading } = useBrowserSharedData(['profiles'])
  const [activeTab, setActiveTab] = useState<DesignerTabKey>('workflows')
  const [workflows, setWorkflows] = useState<ProtoRpaWorkflow[]>([])
  const [workflowsLoading, setWorkflowsLoading] = useState(true)
  const [workflowModalOpen, setWorkflowModalOpen] = useState(false)
  const [deleteTarget, setDeleteTarget] = useState<ProtoRpaWorkflow | null>(null)
  const [search, setSearch] = useState('')
  const [definition, setDefinition] = useState<WorkflowDefinition>(() => createStarterDefinition())
  const [definitionHistory, setDefinitionHistory] = useState<DefinitionHistoryState>({ past: [], future: [] })
  const definitionRef = useRef(definition)
  const [selectedNodeId, setSelectedNodeId] = useState('')
  const [connectSourceId, setConnectSourceId] = useState('')
  const [saveStatus, setSaveStatus] = useState<SaveStatus>('idle')
  const [actionBusy, setActionBusy] = useState('')
  const [designerNavCollapsed, setDesignerNavCollapsed] = useState(false)
  const [runProfileId, setRunProfileId] = useState('')
  const [runTargetUrl, setRunTargetUrl] = useState('about:blank')
  const [designerRun, setDesignerRun] = useState<ProtoRpaDesignerRunResult | null>(null)
  const [designerCancelling, setDesignerCancelling] = useState(false)
  const activeDesignerRunIdRef = useRef('')
  const [elementSelector, setElementSelector] = useState<ElementSelectorState>({
    profileId: '',
    targetUrl: 'about:blank',
    session: null,
    result: null,
  })
  const activeTabMeta = useMemo(() => designerTabs.find(tab => tab.key === activeTab) || designerTabs[0], [activeTab])
  const runProfileOptions = useMemo(() => [
    { value: '', label: profiles.length > 0 ? '选择运行实例' : '暂无实例' },
    ...profiles.map(profile => ({
      value: profile.profileId,
      label: `${profile.profileName || profile.profileId}${profile.running ? ' / 运行中' : ' / 可启动'}`,
    })),
  ], [profiles])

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
    if (!runProfileId && profiles.length > 0) {
      setRunProfileId(profiles[0].profileId)
    }
  }, [profiles, runProfileId])

  useEffect(() => {
    if (!elementSelector.profileId && profiles.length > 0) {
      setElementSelector(current => ({ ...current, profileId: profiles[0].profileId }))
    }
  }, [elementSelector.profileId, profiles])

  useEffect(() => {
    if (!elementSelector.session || elementSelector.session.profileId === elementSelector.profileId) return
    setElementSelector(current => ({ ...current, session: null, result: null }))
  }, [elementSelector.profileId, elementSelector.session])

  useEffect(() => {
    if (!elementSelector.session?.profileId) return
    const profile = profiles.find(item => item.profileId === elementSelector.session?.profileId)
    if (!profile || profile.running) return
    setElementSelector(current => ({ ...current, session: null, result: null }))
  }, [elementSelector.session?.profileId, profiles])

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
      setDesignerCancelling(false)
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
    setDesignerCancelling(false)
    activeDesignerRunIdRef.current = ''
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

  async function runDesignerWorkflow(runMode: ProtoRpaDesignerRunMode = 'workflow', startNodeId = '', options: RunDesignerOptions = {}) {
    if (!activeWorkflow) {
      toast.warning('请先创建或打开一个工作流')
      return
    }
    if ((runMode === 'from-node' || runMode === 'single-node') && !startNodeId) {
      toast.warning('请先选择要运行的节点')
      return
    }
    if (!runProfileId) {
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
      profileId: runProfileId,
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
    setActiveTab('logs')
    setActionBusy('designer-run')
    try {
      const result = await runRpaDesignerWorkflow({
        profileId: runProfileId,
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
                  <Select
                    className="w-[180px]"
                    value={runProfileId}
                    onChange={event => setRunProfileId(event.target.value)}
                    disabled={sharedLoading.profiles || actionBusy === 'designer-run'}
                    options={runProfileOptions}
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
                  <Button size="sm" variant="secondary" onClick={() => void runDesignerWorkflow('from-node', selectedNodeId)} loading={actionBusy === 'designer-run'} disabled={!runProfileId || !selectedNodeId}>
                    <Play className="h-3.5 w-3.5" />
                    从当前节点
                  </Button>
                  <Button size="sm" variant="secondary" onClick={() => void runDesignerWorkflow()} loading={actionBusy === 'designer-run'} disabled={!runProfileId}>
                    <Play className="h-3.5 w-3.5" />
                    试运行
                  </Button>
                  {designerPaused ? (
                    <Button size="sm" variant="secondary" onClick={resumeDesignerRun} disabled={!runProfileId || actionBusy === 'designer-run'}>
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
                selectedNode={selectedNode}
                selectedNodeId={selectedNodeId}
                connectSourceId={connectSourceId}
                actionBusy={actionBusy}
                onOpenWorkflow={workflow => navigate(`/browser/rpa/designer/${encodeURIComponent(workflow.workflowId)}`)}
                onCreate={() => setWorkflowModalOpen(true)}
                onDuplicate={workflow => void duplicateWorkflow(workflow)}
                onDelete={workflow => setDeleteTarget(workflow)}
                onDefinitionChange={updateDefinition}
                onUndo={undoDefinitionChange}
                onRedo={redoDefinitionChange}
                onSelectNode={setSelectedNodeId}
                onConnectSourceChange={setConnectSourceId}
                onSaveMeta={saveWorkflow}
                onRunNode={nodeId => void runDesignerWorkflow('single-node', nodeId)}
              />
            ) : null}
            {activeTab === 'packages' ? <PackagesPanel /> : null}
            {activeTab === 'plans' ? <PlansPanel /> : null}
            {activeTab === 'storage' ? <StoragePanel definition={definition} /> : null}
            {activeTab === 'logs' ? <LogsPanel run={designerRun} onCancelRun={() => void cancelDesignerRun()} onResumeRun={resumeDesignerRun} cancelling={designerCancelling} onSelectNode={nodeId => {
              setSelectedNodeId(nodeId)
              setActiveTab('workflows')
            }} /> : null}
            {activeTab === 'settings' ? <SettingsPanel /> : null}
            {activeTab === 'elementSelector' ? (
              <ElementSelectorPanel
                selectedNode={selectedNode}
                selectorState={elementSelector}
                onSelectorStateChange={patch => setElementSelector(current => ({ ...current, ...patch }))}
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
  designerRun,
  selectedNode,
  selectedNodeId,
  connectSourceId,
  actionBusy,
  onOpenWorkflow,
  onCreate,
  onDuplicate,
  onDelete,
  onDefinitionChange,
  onUndo,
  onRedo,
  onSelectNode,
  onConnectSourceChange,
  onSaveMeta,
  onRunNode,
}: {
  workflows: ProtoRpaWorkflow[]
  loading: boolean
  activeWorkflow: ProtoRpaWorkflow | null
  definition: WorkflowDefinition
  designerRun: ProtoRpaDesignerRunResult | null
  selectedNode: WorkflowNode | null
  selectedNodeId: string
  connectSourceId: string
  actionBusy: string
  onOpenWorkflow: (workflow: ProtoRpaWorkflow) => void
  onCreate: () => void
  onDuplicate: (workflow: ProtoRpaWorkflow) => void
  onDelete: (workflow: ProtoRpaWorkflow) => void
  onDefinitionChange: DefinitionChangeHandler
  onUndo: () => void
  onRedo: () => void
  onSelectNode: (nodeId: string) => void
  onConnectSourceChange: (nodeId: string) => void
  onSaveMeta: (input?: Partial<ProtoRpaWorkflowInput>) => Promise<void>
  onRunNode: (nodeId: string) => void
}) {
  if (loading) {
    return <EmptyDashboardState icon={<RefreshCw className="h-5 w-5 animate-spin" />} title="正在加载工作流" description="正在读取 SQLite 中的 RPA 工作流目录。" />
  }

  return (
    <div className="grid min-h-[640px] gap-4 2xl:grid-cols-[238px_minmax(0,1fr)_300px]">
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
        designerRun={designerRun}
        selectedNodeId={selectedNodeId}
        connectSourceId={connectSourceId}
        onDefinitionChange={onDefinitionChange}
        onUndo={onUndo}
        onRedo={onRedo}
        onSelectNode={onSelectNode}
        onConnectSourceChange={onConnectSourceChange}
        onRunNode={onRunNode}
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
          const detailTitle = [
            `工作流 ID: ${workflow.workflowId}`,
            `备注: ${workflow.remark || '-'}`,
            `创建时间: ${formatDesignerDateTime(workflow.createdAt)}`,
            `更新时间: ${formatDesignerDateTime(workflow.updatedAt)}`,
          ].join('\n')
          return (
            <div
              key={workflow.workflowId}
              className={[
                'mb-2 rounded-lg border px-2.5 py-2.5 transition-colors',
                active
                  ? 'border-[var(--color-accent)] bg-[var(--color-accent-muted)]'
                  : 'border-[var(--color-border-muted)] hover:bg-[var(--color-bg-muted)]',
              ].join(' ')}
            >
              <div className="flex items-start gap-2">
                <button type="button" className="min-w-0 flex-1 text-left" onClick={() => onOpenWorkflow(workflow)}>
                  <span className="block truncate text-sm font-medium text-[var(--color-text-primary)]">{workflow.name}</span>
                  <span className="mt-1 block truncate text-xs text-[var(--color-text-muted)]">{formatDesignerDateTime(workflow.updatedAt)}</span>
                </button>
                <button
                  type="button"
                  className="mt-0.5 flex h-7 w-7 shrink-0 items-center justify-center rounded-md text-[var(--color-text-muted)] hover:bg-[var(--color-bg-surface)] hover:text-[var(--color-text-primary)]"
                  title={detailTitle}
                >
                  <Eye className="h-3.5 w-3.5" />
                </button>
              </div>
              <div className="mt-2 flex items-center gap-1">
                <Button size="sm" variant="ghost" className="px-1.5" onClick={() => onOpenWorkflow(workflow)}>
                  <Pencil className="h-3.5 w-3.5" />
                  打开
                </Button>
                <Button size="sm" variant="ghost" className="px-1.5" onClick={() => onDuplicate(workflow)} loading={actionBusy === `duplicate:${workflow.workflowId}`}>
                  {actionBusy !== `duplicate:${workflow.workflowId}` ? <Copy className="h-3.5 w-3.5" /> : null}
                  复制
                </Button>
                <Button size="sm" variant="ghost" className="px-1.5 text-red-500 hover:text-red-600" onClick={() => onDelete(workflow)}>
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
  designerRun,
  selectedNodeId,
  connectSourceId,
  onDefinitionChange,
  onUndo,
  onRedo,
  onSelectNode,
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
  onConnectSourceChange: (nodeId: string) => void
  onRunNode: (nodeId: string) => void
}) {
  const canvasRef = useRef<HTMLDivElement | null>(null)
  const dragStateRef = useRef<DragState | null>(null)
  const panStateRef = useRef<CanvasPanState | null>(null)
  const selectionStateRef = useRef<CanvasSelectionState | null>(null)
  const suppressSelectedNodeSyncRef = useRef(false)
  const [connectDrag, setConnectDrag] = useState<ConnectDragState | null>(null)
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
  const renderedEdges = useMemo(() => definition.edges.map(edge => {
    const source = definition.nodes.find(node => node.id === edge.source)
    const target = definition.nodes.find(node => node.id === edge.target)
    if (!source || !target) return null
    const startX = source.x + workflowNodeOutputX
    const startY = source.y + workflowNodePortY
    const endX = target.x + workflowNodeInputX
    const endY = target.y + workflowNodePortY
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
  }).filter(Boolean) as RenderedEdge[], [definition.edges, definition.nodes])
  const editingNode = useMemo(
    () => definition.nodes.find(node => node.id === editingNodeId) || null,
    [definition.nodes, editingNodeId],
  )
  const previewEdge = connectDrag ? {
    ...connectDrag,
    midX: Math.max(connectDrag.startX + 36, (connectDrag.startX + connectDrag.currentX) / 2),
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

  function addNode(template: BlockTemplate, position?: { x: number; y: number }) {
    const offset = definition.nodes.length * 24
    const x = position
      ? clamp(position.x - workflowNodeWidth / 2, 16, canvasWidth - workflowNodeWidth - 16)
      : 160 + (offset % 260)
    const y = position
      ? clamp(position.y - workflowNodePortY, 16, canvasHeight - workflowNodeHeight - 16)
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

  function addEdge(source: string, target: string) {
    if (!source || !target || source === target) return
    onDefinitionChange(current => {
      if (current.edges.some(edge => edge.source === source && edge.target === target)) return current
      return {
        ...current,
        edges: [...current.edges, { id: `edge-${source}-${target}-${Date.now()}`, source, target, edgeType: 'normal', pathStrategy: 'bezier' }],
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
      const duplicate = current.edges.some(edge => edge.id !== edgeId && edge.source === source && edge.target === target)
      if (duplicate) {
        toast.warning('已存在相同起点和终点的连线')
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
      x: (clientX - rect.left + canvas.scrollLeft) / canvasZoom,
      y: (clientY - rect.top + canvas.scrollTop) / canvasZoom,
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
    if (event.button !== 0 || connectDrag || event.shiftKey) return false
    const target = event.target
    if (!(target instanceof Element)) return false
    if (target.closest('[data-rpa-node-id], [data-rpa-output-node-id], [data-rpa-input-node-id], [data-rpa-edge-action], button, input, textarea, select')) {
      return false
    }
    return Boolean(target.closest('[data-rpa-pan-surface]') || target === canvasRef.current)
  }

  function canStartCanvasSelection(event: ReactPointerEvent<HTMLDivElement>): boolean {
    if (event.button !== 0 || connectDrag || !event.shiftKey) return false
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
      }
      event.preventDefault()
      clearCanvasSelection()
      selectionStateRef.current = nextSelection
      setSelectionBox(nextSelection)
      event.currentTarget.setPointerCapture(event.pointerId)
      return
    }
    if (!canStartCanvasPan(event)) return
    const canvas = canvasRef.current
    if (!canvas) return
    event.preventDefault()
    clearCanvasSelection()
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
    const nextSelectedIds = new Set(definition.nodes
      .filter(node => rectsIntersect(
        rect,
        { left: node.x, top: node.y, right: node.x + workflowNodeWidth, bottom: node.y + workflowNodeHeight },
      ))
      .map(node => node.id))
    selectionStateRef.current = null
    setSelectionBox(null)
    setSelectedNodeIds(nextSelectedIds)
    const firstSelectedNodeId = Array.from(nextSelectedIds)[0] || ''
    suppressSelectedNodeSyncRef.current = nextSelectedIds.size > 1
    onSelectNode(firstSelectedNodeId)
    if (nextSelectedIds.size > 0) setSelectedEdgeId('')
    if (event.currentTarget.hasPointerCapture(event.pointerId)) {
      event.currentTarget.releasePointerCapture(event.pointerId)
    }
  }

  function startConnectDrag(event: ReactPointerEvent<HTMLElement>, nodeId: string) {
    if (event.button !== 0) return
    event.stopPropagation()
    const node = definition.nodes.find(item => item.id === nodeId)
    const fallbackPoint = canvasPointFromClient(event.clientX, event.clientY)
    const startX = node ? node.x + workflowNodeOutputX : fallbackPoint.x
    const startY = node ? node.y + workflowNodePortY : fallbackPoint.y
    setConnectDrag({
      sourceId: nodeId,
      pointerId: event.pointerId,
      startX,
      startY,
      currentX: fallbackPoint.x,
      currentY: fallbackPoint.y,
    })
    onConnectSourceChange(nodeId)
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
      addEdge(connectDrag.sourceId, targetId)
      onConnectSourceChange('')
    } else if (movement < 6) {
      onConnectSourceChange(connectSourceId === connectDrag.sourceId ? '' : connectDrag.sourceId)
    } else {
      onConnectSourceChange('')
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
  }

  function handleInputPortClick(event: { stopPropagation: () => void }, nodeId: string) {
    event.stopPropagation()
    if (connectSourceId && connectSourceId !== nodeId) {
      addEdge(connectSourceId, nodeId)
      onConnectSourceChange('')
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
          x: clamp(startPosition.x + dx, 16, canvasWidth - workflowNodeWidth - 16),
          y: clamp(startPosition.y + dy, 16, canvasHeight - workflowNodeHeight - 16),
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
      deleteNodes(selectedNodeIds)
      return
    }
    if (selectedNodeId) {
      deleteNode(selectedNodeId)
    }
  }

  function jumpCanvasTo(logicalX: number, logicalY: number) {
    const canvas = canvasRef.current
    if (!canvas) return
    canvas.scrollLeft = clamp(logicalX * canvasZoom - canvas.clientWidth / 2, 0, canvas.scrollWidth - canvas.clientWidth)
    canvas.scrollTop = clamp(logicalY * canvasZoom - canvas.clientHeight / 2, 0, canvas.scrollHeight - canvas.clientHeight)
    syncCanvasViewport()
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
          {selectedNodeIds.size > 1 ? <Badge variant="info">已选 {selectedNodeIds.size} 个节点</Badge> : null}
          {connectSourceId ? <Badge variant="info">连线源：{nodeLabel(definition, connectSourceId)}</Badge> : null}
        </div>
      </div>

      <div className="grid min-h-[584px] grid-cols-[210px_minmax(0,1fr)]">
        <div className="border-r border-[var(--color-border-muted)] p-2">
          <div className="px-2 py-2 text-xs font-medium text-[var(--color-text-muted)]">Block Library</div>
          <div className="relative mb-2">
            <Search className="pointer-events-none absolute left-2.5 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-[var(--color-text-muted)]" />
            <Input className="h-8 pl-8 text-xs" placeholder="搜索 block" value={blockSearch} onChange={event => setBlockSearch(event.target.value)} />
          </div>
          <div className="max-h-[510px] space-y-3 overflow-auto pr-1">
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

        <div
          ref={canvasRef}
          tabIndex={0}
          className={[
            'relative min-h-[584px] overflow-auto bg-[radial-gradient(circle_at_1px_1px,var(--color-border-muted)_1px,transparent_0)] outline-none [background-size:24px_24px] focus-visible:ring-2 focus-visible:ring-[var(--color-accent)]/30',
            isCanvasPanning ? 'cursor-grabbing' : 'cursor-grab',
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
            if (event.target === canvasRef.current) {
              clearCanvasSelection()
            }
          }}
        >
          <div className="pointer-events-none absolute left-3 top-3 z-30 inline-flex rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] px-2 py-1 text-[11px] font-medium text-[var(--color-text-muted)] shadow-sm">
            {Math.round(canvasZoom * 100)}% · Shift 拖拽框选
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
          <div style={{ width: canvasWidth * canvasZoom, height: canvasHeight * canvasZoom }}>
            <div
              className="relative"
              data-rpa-pan-surface="true"
              style={{
                width: canvasWidth,
                height: canvasHeight,
                transform: `scale(${canvasZoom})`,
                transformOrigin: '0 0',
              }}
              onClick={event => {
                if (event.target === event.currentTarget) {
                  clearCanvasSelection()
                }
              }}
            >
              <svg className="absolute left-0 top-0" width={canvasWidth} height={canvasHeight} aria-hidden="true">
                {renderedEdges.map(edge => (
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
                      stroke={selectedEdgeId === edge.id ? 'var(--color-warning)' : edgeStrokeColor(edge)}
                      strokeWidth={selectedEdgeId === edge.id ? 3 : 2}
                      strokeDasharray={edgeStrokeDash(edge)}
                      strokeLinecap="round"
                      className="pointer-events-none"
                    />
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
                ))}
                {previewEdge ? (
                  <path
                    d={`M ${previewEdge.startX} ${previewEdge.startY} C ${previewEdge.midX} ${previewEdge.startY}, ${previewEdge.midX} ${previewEdge.currentY}, ${previewEdge.currentX} ${previewEdge.currentY}`}
                    fill="none"
                    stroke="var(--color-warning)"
                    strokeDasharray="6 5"
                    strokeWidth="2.5"
                    strokeLinecap="round"
                    className="pointer-events-none"
                  />
                ) : null}
              </svg>

              {selectionBox ? (
                <div
                  className="pointer-events-none absolute z-30 rounded border border-[var(--color-accent)] bg-[var(--color-accent)]/10"
                  style={selectionBoxStyle(selectionBox)}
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
                    className={[
                      'absolute flex min-h-[108px] w-[218px] cursor-grab select-none flex-col rounded-lg border bg-[var(--color-bg-surface)] px-3 py-2.5 text-left shadow-sm active:cursor-grabbing',
                      runStep ? runStepNodeClass(runStep.status) : '',
                      selected ? 'border-[var(--color-accent)] shadow-[0_0_0_2px_var(--color-accent-muted)]' : runStep ? '' : 'border-[var(--color-border-default)]',
                      connectSourceId === node.id ? 'ring-2 ring-[var(--color-warning)]' : '',
                      breakpoint ? 'border-l-4 border-l-[var(--color-warning)]' : '',
                      disabled ? 'opacity-60' : '',
                    ].join(' ')}
                    style={{ left: node.x, top: node.y }}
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
                    <span
                      className="absolute -right-2 top-11 z-10 h-4 w-4 cursor-crosshair rounded-full border border-[var(--color-accent)] bg-[var(--color-accent)] shadow-sm"
                      role="button"
                      tabIndex={0}
                      title="从此节点开始连线"
                      data-rpa-output-node-id={node.id}
                      onPointerDown={event => startConnectDrag(event, node.id)}
                      onPointerMove={handleConnectPointerMove}
                      onPointerUp={handleConnectPointerUp}
                      onPointerCancel={handleConnectPointerCancel}
                    />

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
                      <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg bg-[var(--color-accent-muted)] text-[var(--color-accent)]">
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
          <CanvasMiniMap
            definition={definition}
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
  selectedNodeIds,
  selectedNodeId,
  viewport,
  zoom,
  onJump,
}: {
  definition: WorkflowDefinition
  selectedNodeIds: Set<string>
  selectedNodeId: string
  viewport: CanvasViewportState
  zoom: number
  onJump: (x: number, y: number) => void
}) {
  const mapWidth = 184
  const mapHeight = 126
  const scaleX = mapWidth / canvasWidth
  const scaleY = mapHeight / canvasHeight
  const viewportRect = {
    left: clamp((viewport.scrollLeft / zoom) * scaleX, 0, mapWidth),
    top: clamp((viewport.scrollTop / zoom) * scaleY, 0, mapHeight),
    width: clamp((viewport.clientWidth / zoom) * scaleX, 8, mapWidth),
    height: clamp((viewport.clientHeight / zoom) * scaleY, 8, mapHeight),
  }

  function jumpFromPointer(event: ReactPointerEvent<HTMLDivElement>) {
    const rect = event.currentTarget.getBoundingClientRect()
    const x = clamp((event.clientX - rect.left) / scaleX, 0, canvasWidth)
    const y = clamp((event.clientY - rect.top) / scaleY, 0, canvasHeight)
    onJump(x, y)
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
        className="relative cursor-crosshair overflow-hidden rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)]"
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
          const startX = (source.x + workflowNodeOutputX) * scaleX
          const startY = (source.y + workflowNodePortY) * scaleY
          const endX = (target.x + workflowNodeInputX) * scaleX
          const endY = (target.y + workflowNodePortY) * scaleY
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
                left: node.x * scaleX,
                top: node.y * scaleY,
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
  onClose,
  onUpdateLabel,
  onUpdateConfig,
  onDelete,
  onToggleEnabled,
  onToggleBreakpoint,
}: {
  node: WorkflowNode | null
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
          <ConfigFields node={node} skipKeys={skippedConfigKeys} onChange={(key, value) => onUpdateConfig(node.id, key, value)} />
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
  node,
  onSaveMeta,
  onDefinitionChange,
  onSelectNode,
}: {
  workflow: ProtoRpaWorkflow | null
  definition: WorkflowDefinition
  node: WorkflowNode | null
  onSaveMeta: (input?: Partial<ProtoRpaWorkflowInput>) => Promise<void>
  onDefinitionChange: DefinitionChangeHandler
  onSelectNode: (nodeId: string) => void
}) {
  const [name, setName] = useState('')
  const [remark, setRemark] = useState('')

  useEffect(() => {
    setName(workflow?.name || '')
    setRemark(workflow?.remark || '')
  }, [workflow?.name, workflow?.remark, workflow?.workflowId])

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

function ConfigFields({
  node,
  skipKeys = [],
  onChange,
}: {
  node: WorkflowNode
  skipKeys?: string[]
  onChange: (key: string, value: unknown) => void
}) {
  const config = { ...blockTemplateFor(node.type).defaultConfig, ...node.config }
  const layout = blockEditLayouts[node.type]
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
          onChange={onChange}
        />
      ) : null}
    </div>
  )
}

function ConfigFieldSectionView({
  section,
  config,
  onChange,
}: {
  section: ConfigFieldSection
  config: WorkflowNodeConfig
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
  onChange,
}: {
  field: ConfigFieldDefinition
  value: unknown
  onChange: (key: string, value: unknown) => void
}) {
  const kind = field.kind || inferConfigFieldKind(field.key, value)
  const error = validateConfigField(field, value)
  const className = field.span === 'full' || kind === 'parameters' || kind === 'json' || kind === 'object-list' || kind === 'string-list'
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
      {renderConfigControl({ field: { ...field, kind }, value, onChange, hasError: Boolean(error) })}
    </FormItem>
  )
}

function renderConfigControl({
  field,
  value,
  onChange,
  hasError,
}: {
  field: ConfigFieldDefinition
  value: unknown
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

  if (kind === 'textarea') {
    return (
      <Textarea
        value={configToText(value)}
        rows={field.rows || 3}
        placeholder={field.placeholder ? displayText(field.placeholder) : undefined}
        error={hasError}
        onChange={event => onChange(field.key, event.target.value)}
      />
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
        addLabel={field.addLabel ? displayText(field.addLabel) : undefined}
        onChange={next => onChange(field.key, next)}
      />
    )
  }

  return (
    <Input
      value={configToText(value)}
      placeholder={field.placeholder ? displayText(field.placeholder) : undefined}
      error={hasError}
      onChange={event => onChange(field.key, event.target.value)}
    />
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

function ObjectListField({
  value,
  fields,
  addLabel = '添加',
  onChange,
}: {
  value: unknown
  fields: ConfigObjectFieldDefinition[]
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
  onChange,
}: {
  field: ConfigObjectFieldDefinition
  value: unknown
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

function LogsPanel({
  run,
  cancelling,
  onCancelRun,
  onResumeRun,
  onSelectNode,
}: {
  run: ProtoRpaDesignerRunResult | null
  cancelling: boolean
  onCancelRun: () => void
  onResumeRun: () => void
  onSelectNode: (nodeId: string) => void
}) {
  if (!run) {
    return <EmptyDashboardState icon={<FileText className="h-5 w-5" />} title="暂无运行日志" description="点击工作流页的试运行后，会在这里显示 Designer 节点级 step log。" />
  }

  const successCount = run.steps.filter(step => step.status === 'success').length
  const failedCount = run.steps.filter(step => step.status === 'failed').length
  const skippedCount = run.steps.filter(step => step.status === 'skipped').length
  const pausedCount = run.steps.filter(step => step.status === 'paused').length
  const cancelledCount = run.steps.filter(step => step.status === 'cancelled').length
  const durationMs = run.status === 'running' ? elapsedMs(run.startedAt) : run.durationMs

  return (
    <div className="space-y-4">
      <div className="grid gap-3 md:grid-cols-4">
        <MetricPanel label="运行状态" value={designerRunStatusText(run.status)} hint={`${designerRunModeText(run.runMode)} / ${run.startNodeId || run.runId || '-'}`} icon={<Play className="h-4 w-4" />} />
        <MetricPanel label="节点成功" value={String(successCount)} hint={`${failedCount} 失败 / ${skippedCount} 跳过 / ${pausedCount} 暂停 / ${cancelledCount} 取消`} icon={<CheckCircle2 className="h-4 w-4" />} />
        <MetricPanel label="耗时" value={`${durationMs}ms`} hint={formatDesignerDateTime(run.endedAt || run.startedAt)} icon={<Timer className="h-4 w-4" />} />
        <MetricPanel label="目标页面" value={run.targetUrl ? '已连接' : '-'} hint={run.targetUrl || run.profileId || '-'} icon={<Globe2 className="h-4 w-4" />} />
      </div>

      <div className="rounded-lg border border-[var(--color-border-muted)]">
        <div className="flex items-center justify-between gap-3 border-b border-[var(--color-border-muted)] px-4 py-3">
          <div>
            <div className="text-sm font-semibold text-[var(--color-text-primary)]">Step Log</div>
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
          ) : run.steps.map((step, index) => (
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
                {step.pageUrl ? <div className="mt-1 line-clamp-2 text-[11px] text-[var(--color-text-muted)]">{step.pageUrl}</div> : null}
              </div>
              <LogJsonBlock title="输出" value={step.output || {}} />
              <div className="min-w-0 space-y-2">
                {step.error ? (
                  <div className="rounded-md border border-[var(--color-error)]/30 bg-[var(--color-error)]/10 px-3 py-2 text-xs text-[var(--color-error)]">
                    {step.error}
                  </div>
                ) : null}
                <LogJsonBlock title="输入" value={step.input || {}} compact />
              </div>
            </div>
          ))}
        </div>
      </div>
    </div>
  )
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

function ElementSelectorPanel({
  selectedNode,
  selectorState,
  onSelectorStateChange,
  onDefinitionChange,
}: {
  selectedNode: WorkflowNode | null
  selectorState: ElementSelectorState
  onSelectorStateChange: (patch: Partial<ElementSelectorState>) => void
  onDefinitionChange: DefinitionChangeHandler
}) {
  const { profiles, loading } = useBrowserSharedData(['profiles'])
  const { profileId, targetUrl, session, result } = selectorState
  const [busyAction, setBusyAction] = useState<'connect' | 'start' | 'stop' | 'refresh' | null>(null)
  const selectorTargets = useMemo(() => selectorWriteTargetsForNode(selectedNode), [selectedNode])
  const [selectedTargetKey, setSelectedTargetKey] = useState('')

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
      onSelectorStateChange({ session: info, result: null })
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
      onSelectorStateChange({ result: nextResult })
      if (nextResult.picked) {
        onSelectorStateChange({ session: session ? { ...session, selectorActive: false } : session })
        if (silent) toast.success('已拾取页面元素')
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
          ...(target.patch || {}),
          [target.key]: selectorValue,
          ...(target.findByKey ? { [target.findByKey]: kind === 'xpath' ? 'xpath' : 'cssSelector' } : {}),
        },
      } : node),
    }))
    toast.success(`已回填到「${selectedNode.label || blockTemplateFor(selectedNode.type).label}」`)
  }

  const connected = !!session?.connected
  const selectorActive = !!session?.selectorActive
  const selectorResult = result?.picked ? result : null
  const selectedTarget = selectorTargets.find(item => item.key === selectedTargetKey) || selectorTargets[0] || null

  return (
    <div className="grid gap-4 xl:grid-cols-[minmax(0,1fr)_320px]">
      <div className="space-y-4">
        <div className="grid gap-3 lg:grid-cols-[minmax(220px,280px)_minmax(260px,1fr)]">
          <FormItem label="RPA 专用实例">
            <Select
              value={profileId}
              onChange={event => onSelectorStateChange({ profileId: event.target.value, session: null, result: null })}
              disabled={loading.profiles || busyAction !== null}
              options={profileOptions}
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

        <SelectorResultPanel
          result={selectorResult}
          selectedNode={selectedNode}
          targets={selectorTargets}
          selectedTargetKey={selectedTarget?.key || ''}
          onTargetChange={setSelectedTargetKey}
          onCopy={handleCopy}
          onApplySelector={handleApplySelector}
        />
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
  selectedNode,
  targets,
  selectedTargetKey,
  onTargetChange,
  onCopy,
  onApplySelector,
}: {
  result: ProtoRpaElementSelectorResult | null
  selectedNode: WorkflowNode | null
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
          <div className="text-sm font-semibold text-[var(--color-text-primary)]">{result.tagName || 'element'}</div>
          <div className="mt-1 max-w-full truncate text-xs text-[var(--color-text-muted)]" title={result.pageUrl}>
            {result.pageTitle || result.pageUrl || '-'}
          </div>
        </div>
        <Badge variant="success">已拾取</Badge>
      </div>

      <SelectorWriteBackPanel
        result={result}
        selectedNode={selectedNode}
        targets={targets}
        selectedTargetKey={selectedTargetKey}
        onTargetChange={onTargetChange}
        onApplySelector={onApplySelector}
      />

      <SelectorCopyLine label="CSS Selector" value={result.cssSelector} onCopy={onCopy} />
      <SelectorCopyLine label="XPath" value={result.xpath} onCopy={onCopy} />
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
  targets,
  selectedTargetKey,
  onTargetChange,
  onApplySelector,
}: {
  result: ProtoRpaElementSelectorResult
  selectedNode: WorkflowNode | null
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
          {targets.length > 1 ? (
            <FormItem label="写入字段">
              <Select value={selectedTarget.key} onChange={event => onTargetChange(event.target.value)} options={targetOptions} />
            </FormItem>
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
            回填后会更新节点的 selector 字段；选择 XPath 时同步把查找方式切到 XPath。
          </div>
        </div>
      ) : (
        <div className="mt-3 rounded-md border border-dashed border-[var(--color-border-default)] px-3 py-3 text-xs leading-5 text-[var(--color-text-muted)]">
          请先回到工作流画布选择一个带选择器配置的节点，例如点击元素、获取文本、表单、悬停元素、上传文件、元素存在或循环元素。
        </div>
      )}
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
      <div className="mt-1 break-words text-xs text-[var(--color-text-muted)]">{hint}</div>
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

function designerRunModeText(mode: string): string {
  if (mode === 'from-node') return '从当前节点运行'
  if (mode === 'single-node') return '运行当前节点'
  return '完整试运行'
}

function designerRunCompleteText(mode: string): string {
  if (mode === 'from-node') return '已从当前节点运行完成'
  if (mode === 'single-node') return '当前节点运行完成'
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
  return {
    id: typeof raw.id === 'string' && raw.id ? raw.id : makeNodeID(type),
    type,
    label: typeof raw.label === 'string' && raw.label ? raw.label : blockTemplateFor(type).label,
    x: typeof raw.x === 'number' ? raw.x : 120,
    y: typeof raw.y === 'number' ? raw.y : 120,
    config: { ...cloneConfig(blockTemplateFor(type).defaultConfig), ...toConfigRecord(raw.config) },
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

function roundZoom(value: number): number {
  return Math.round(value * 100) / 100
}

function normalizeEdgeType(value: unknown): WorkflowEdgeType {
  return edgeTypeOptions.some(option => option.value === value) ? value as WorkflowEdgeType : 'normal'
}

function normalizeEdgePathStrategy(value: unknown): WorkflowEdgePathStrategy {
  return edgePathStrategyOptions.some(option => option.value === value) ? value as WorkflowEdgePathStrategy : 'bezier'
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

function edgeStrokeColor(edge: WorkflowEdge): string {
  if (edge.edgeType === 'success' || edge.edgeType === 'condition-true') return 'var(--color-success)'
  if (edge.edgeType === 'fallback' || edge.edgeType === 'condition-false') return 'var(--color-warning)'
  return 'var(--color-accent)'
}

function edgeStrokeDash(edge: WorkflowEdge): string | undefined {
  if (edge.edgeType === 'fallback') return '7 5'
  if (edge.edgeType === 'condition-false') return '4 4'
  return undefined
}

function edgeLabel(edge: WorkflowEdge): string {
  const explicit = (edge.label || '').trim()
  if (explicit) return explicit
  if (edge.edgeType === 'condition-true') return 'true'
  if (edge.edgeType === 'condition-false') return 'false'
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

function selectionBoxStyle(selection: CanvasSelectionState): CSSProperties {
  const rect = normalizeSelectionRect(selection)
  return {
    left: rect.left,
    top: rect.top,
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

function parseNumberConfigValue(value: string, field: ConfigFieldDefinition): number | string {
  if (value === '') return ''
  const numeric = Number(value)
  if (Number.isNaN(numeric)) return value
  const min = typeof field.min === 'number' ? field.min : -Number.MAX_SAFE_INTEGER
  const max = typeof field.max === 'number' ? field.max : Number.MAX_SAFE_INTEGER
  return clamp(numeric, min, max)
}

function inferConfigFieldKind(key: string, value: unknown): ConfigFieldKind {
  if (key === 'parameters') return 'parameters'
  if (typeof value === 'boolean') return 'boolean'
  if (typeof value === 'number') return 'number'
  if (Array.isArray(value) || isPlainObject(value)) return 'json'
  if (['body', 'code', 'css', 'html', 'description', 'expression', 'value', 'javascript', 'loopData'].includes(key)) return 'textarea'
  if (['timeout', 'time', 'delay', 'startIndex', 'endIndex', 'increaseBy', 'height', 'width', 'top', 'left', 'quality', 'tabZoom'].includes(key)) return 'number'
  if (key === 'method') return 'select'
  return 'text'
}

function defaultConfigField(key: string, value: unknown): ConfigFieldDefinition {
  if (key === 'parameters') return { key, label: configLabel(key), kind: 'parameters', span: 'full' }
  if (key === 'method') return { key, label: configLabel(key), kind: 'select', options: httpMethodOptions }
  if (Array.isArray(value) || isPlainObject(value)) return { key, label: configLabel(key), kind: 'json', rows: 4, span: 'full' }
  return { key, label: configLabel(key), kind: inferConfigFieldKind(key, value) }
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
  return ''
}

function configFieldVisibleEquals(key: string, expected: string | number | boolean) {
  return (config: WorkflowNodeConfig) => {
    if (typeof expected === 'boolean') return configToBool(config[key]) === expected
    return configToText(config[key]) === String(expected)
  }
}

function configFieldVisibleNotEquals(key: string, expected: string | number | boolean) {
  return (config: WorkflowNodeConfig) => !configFieldVisibleEquals(key, expected)(config)
}

function configFieldVisibleIn(key: string, expected: string[]) {
  return (config: WorkflowNodeConfig) => expected.includes(configToText(config[key]))
}

function configFieldVisibleNotIn(key: string, expected: string[]) {
  return (config: WorkflowNodeConfig) => !expected.includes(configToText(config[key]))
}

function configFieldVisibleBool(key: string) {
  return (config: WorkflowNodeConfig) => configToBool(config[key])
}

function configFieldVisibleNotBool(key: string) {
  return (config: WorkflowNodeConfig) => !configToBool(config[key])
}

function configFieldVisibleEmpty(key: string) {
  return (config: WorkflowNodeConfig) => !configToText(config[key]).trim()
}

function configFieldsAll(...predicates: Array<(config: WorkflowNodeConfig, node: WorkflowNode) => boolean>) {
  return (config: WorkflowNodeConfig, node: WorkflowNode) => predicates.every(predicate => predicate(config, node))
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
    scrollToBottom: '滚动到底部',
    scrollX: '横向滚动',
    scrollY: '纵向滚动',
    selectOptionBy: '选择选项方式',
    selected: '选中',
    selector: 'CSS Selector',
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
    waitForDownload: '等待文件下载完成',
    waitForSelector: '等待元素出现',
    waitSelectorTimeout: '选择器超时',
    width: '宽度',
    windowState: '窗口状态',
    windowType: '窗口类型',
    workflowsToStop: '指定工作流 ID 列表',
    workflowId: '工作流 ID',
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
