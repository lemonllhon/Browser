import { DragEvent as ReactDragEvent, FormEvent, PointerEvent as ReactPointerEvent, WheelEvent as ReactWheelEvent, useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import {
  ArrowLeft,
  ArrowLeftRight,
  Blocks,
  Bell,
  Braces,
  CheckCircle2,
  ChevronDown,
  ChevronRight,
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
}

type WorkflowDefinition = {
  schemaVersion: number
  nodes: WorkflowNode[]
  edges: WorkflowEdge[]
  variables: Record<string, string>
  settings: Record<string, string>
}

type WorkflowNodeConfig = Record<string, unknown>

type DragState = {
  nodeId: string
  pointerId: number
  startX: number
  startY: number
  nodeX: number
  nodeY: number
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
}

type RenderedEdge = WorkflowEdge & {
  startX: number
  startY: number
  endX: number
  endY: number
  midX: number
  midY: number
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
  { value: 'interval', label: 'Interval', onlyOne: false, data: { interval: 60, delay: 5, fixedDelay: false } },
  { value: 'cron-job', label: 'Cron job', onlyOne: false, data: { expression: '' } },
  { value: 'context-menu', label: 'Context menu', onlyOne: true, data: { contextMenuName: '', contextTypes: [] } },
  { value: 'date', label: 'Date', onlyOne: false, data: { date: '', time: '00:00' } },
  { value: 'specific-day', label: 'Specific day', onlyOne: false, data: { days: [], time: '00:00' } },
  { value: 'on-startup', label: 'On startup', onlyOne: true, data: null },
  { value: 'visit-web', label: 'Visit web', onlyOne: false, data: { url: '', isUrlRegex: false, supportSPA: false } },
  { value: 'keyboard-shortcut', label: 'Keyboard shortcut', onlyOne: false, data: { shortcut: '', activeInInput: false } },
]
const workflowParameterTypes = [
  { value: 'string', label: 'Input (string)' },
  { value: 'number', label: 'Input (number)' },
  { value: 'json', label: 'Input (JSON)' },
  { value: 'checkbox', label: 'Checkbox' },
]
const weekDays = [
  { value: 0, label: 'Sunday' },
  { value: 1, label: 'Monday' },
  { value: 2, label: 'Tuesday' },
  { value: 3, label: 'Wednesday' },
  { value: 4, label: 'Thursday' },
  { value: 5, label: 'Friday' },
  { value: 6, label: 'Saturday' },
]
const contextMenuTypes = ['audio', 'editable', 'image', 'link', 'page', 'password', 'selection', 'video']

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
  const [designerNavCollapsed, setDesignerNavCollapsed] = useState(false)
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
      setDesignerNavCollapsed(false)
      return
    }
    setDesignerNavCollapsed(true)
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
  const [connectDrag, setConnectDrag] = useState<ConnectDragState | null>(null)
  const [blockSearch, setBlockSearch] = useState('')
  const [collapsedBlockGroups, setCollapsedBlockGroups] = useState<Set<BlockGroupKey>>(() => new Set())
  const [canvasZoom, setCanvasZoom] = useState(1)
  const [selectedEdgeId, setSelectedEdgeId] = useState('')
  const [editingNodeId, setEditingNodeId] = useState('')
  const groupedBlocks = useMemo(() => {
    const query = blockSearch.trim().toLowerCase()
    return blockGroupOrder.map(group => ({
      group,
      blocks: blockTemplates.filter(template => {
        if (template.group !== group) return false
        if (!query) return true
        return [template.label, template.type, template.description].join(' ').toLowerCase().includes(query)
      }),
    })).filter(item => item.blocks.length > 0)
  }, [blockSearch])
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
        edges: [...current.edges, { id: `edge-${source}-${target}-${Date.now()}`, source, target }],
      }
    })
  }

  function deleteEdge(edgeId: string) {
    onDefinitionChange(current => ({
      ...current,
      edges: current.edges.filter(edge => edge.id !== edgeId),
    }))
    if (selectedEdgeId === edgeId) setSelectedEdgeId('')
  }

  function deleteNode(nodeId: string) {
    onDefinitionChange(current => ({
      ...current,
      nodes: current.nodes.filter(node => node.id !== nodeId),
      edges: current.edges.filter(edge => edge.source !== nodeId && edge.target !== nodeId),
    }))
    if (selectedNodeId === nodeId) onSelectNode('')
    if (editingNodeId === nodeId) setEditingNodeId('')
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

  function handleBlockDragStart(event: ReactDragEvent<HTMLButtonElement>, template: BlockTemplate) {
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

  function handleNodePointerMove(event: ReactPointerEvent<HTMLDivElement>) {
    const drag = dragStateRef.current
    if (!drag || drag.pointerId !== event.pointerId) return
    const dx = (event.clientX - drag.startX) / canvasZoom
    const dy = (event.clientY - drag.startY) / canvasZoom
    onDefinitionChange(current => ({
      ...current,
      nodes: current.nodes.map(node => node.id === drag.nodeId ? {
        ...node,
        x: clamp(drag.nodeX + dx, 16, canvasWidth - workflowNodeWidth - 16),
        y: clamp(drag.nodeY + dy, 16, canvasHeight - workflowNodeHeight - 16),
      } : node),
    }))
  }

  function handleNodePointerUp(event: ReactPointerEvent<HTMLDivElement>) {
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
                      return (
                        <button
                          key={template.type}
                          type="button"
                          draggable
                          onDragStart={event => handleBlockDragStart(event, template)}
                          onClick={() => addNode(template)}
                          className="flex w-full cursor-grab items-start gap-2 rounded-lg border border-[var(--color-border-muted)] px-2 py-2 text-left hover:bg-[var(--color-bg-muted)] active:cursor-grabbing"
                          title={`${template.label}\n${template.type}\n${template.description}\n拖拽到画布可指定位置，点击可快速添加。`}
                        >
                          <Icon className="mt-0.5 h-3.5 w-3.5 shrink-0 text-[var(--color-accent)]" />
                          <span className="min-w-0">
                            <span className="block truncate text-xs font-medium text-[var(--color-text-primary)]">{template.label}</span>
                            <span className="mt-0.5 block truncate font-mono text-[10px] text-[var(--color-text-muted)]">{template.type}</span>
                          </span>
                        </button>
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
          className="relative min-h-[584px] overflow-auto bg-[radial-gradient(circle_at_1px_1px,var(--color-border-muted)_1px,transparent_0)] [background-size:24px_24px]"
          onDragOver={handleCanvasDragOver}
          onDrop={handleCanvasDrop}
          onPointerMove={handleConnectPointerMove}
          onPointerUp={handleConnectPointerUp}
          onPointerCancel={handleConnectPointerCancel}
          onWheel={handleCanvasWheel}
          onClick={event => {
            if (event.target === canvasRef.current) {
              onSelectNode('')
              setSelectedEdgeId('')
            }
          }}
        >
          <div className="pointer-events-none absolute left-3 top-3 z-30 inline-flex rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] px-2 py-1 text-[11px] font-medium text-[var(--color-text-muted)] shadow-sm">
            {Math.round(canvasZoom * 100)}%
          </div>
          <div style={{ width: canvasWidth * canvasZoom, height: canvasHeight * canvasZoom }}>
            <div
              className="relative"
              style={{
                width: canvasWidth,
                height: canvasHeight,
                transform: `scale(${canvasZoom})`,
                transformOrigin: '0 0',
              }}
              onClick={event => {
                if (event.target === event.currentTarget) {
                  onSelectNode('')
                  setSelectedEdgeId('')
                }
              }}
            >
              <svg className="absolute left-0 top-0" width={canvasWidth} height={canvasHeight} aria-hidden="true">
                {renderedEdges.map(edge => (
                  <g key={edge.id}>
                    <path
                      d={`M ${edge.startX} ${edge.startY} C ${edge.midX} ${edge.startY}, ${edge.midX} ${edge.endY}, ${edge.endX} ${edge.endY}`}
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
                      d={`M ${edge.startX} ${edge.startY} C ${edge.midX} ${edge.startY}, ${edge.midX} ${edge.endY}, ${edge.endX} ${edge.endY}`}
                      fill="none"
                      stroke={selectedEdgeId === edge.id ? 'var(--color-warning)' : 'var(--color-accent)'}
                      strokeWidth={selectedEdgeId === edge.id ? 3 : 2}
                      strokeLinecap="round"
                      className="pointer-events-none"
                    />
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

              {renderedEdges.map(edge => selectedEdgeId === edge.id ? (
                <button
                  key={`delete-${edge.id}`}
                  type="button"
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
                const selected = node.id === selectedNodeId
                const disabled = isNodeDisabled(node)
                const note = nodeNote(node)
                return (
                  <div
                    key={node.id}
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
                      selected ? 'border-[var(--color-accent)] shadow-[0_0_0_2px_var(--color-accent-muted)]' : 'border-[var(--color-border-default)]',
                      connectSourceId === node.id ? 'ring-2 ring-[var(--color-warning)]' : '',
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
                      <span className="text-[10px] text-[var(--color-text-muted)]">{disabled ? '已禁用' : '已启用'}</span>
                      <span className="flex items-center gap-1">
                        <NodeToolButton title="设置" onPointerDown={event => event.stopPropagation()} onClick={() => setEditingNodeId(node.id)}>
                          <Settings className="h-3.5 w-3.5" />
                        </NodeToolButton>
                        <NodeToolButton title={disabled ? '启用' : '禁用'} onPointerDown={event => event.stopPropagation()} onClick={() => toggleNodeEnabled(node)}>
                          {disabled ? <CheckCircle2 className="h-3.5 w-3.5" /> : <Power className="h-3.5 w-3.5" />}
                        </NodeToolButton>
                        <NodeToolButton title="运行当前节点" onPointerDown={event => event.stopPropagation()} onClick={() => toast.info('单节点运行将在 Designer Runner 接入后启用')}>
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
          />
        </div>
      </div>
    </div>
  )
}

function NodeToolButton({
  title,
  danger,
  children,
  onClick,
  onPointerDown,
}: {
  title: string
  danger?: boolean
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

function NodeEditModal({
  node,
  onClose,
  onUpdateLabel,
  onUpdateConfig,
  onDelete,
  onToggleEnabled,
}: {
  node: WorkflowNode | null
  onClose: () => void
  onUpdateLabel: (nodeId: string, value: string) => void
  onUpdateConfig: (nodeId: string, key: string, value: unknown) => void
  onDelete: (nodeId: string) => void
  onToggleEnabled: (node: WorkflowNode) => void
}) {
  if (!node) return null
  const disabled = isNodeDisabled(node)
  const template = blockTemplateFor(node.type)
  const noteKey = node.type === 'note' ? 'note' : 'description'
  const modalWidth = node.type === 'trigger' ? '860px' : '680px'
  const skippedConfigKeys = node.type === 'trigger' ? ['disableBlock', noteKey, ...triggerConfigKeys] : ['disableBlock', noteKey]

  return (
    <Modal
      open={Boolean(node)}
      onClose={onClose}
      title={`编辑 ${node.label || template.label}`}
      width={modalWidth}
      footer={
        <>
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
          <div className="text-xs text-[var(--color-text-muted)]">Block ID</div>
          <div className="mt-1 font-mono text-xs text-[var(--color-text-primary)]">{node.type}</div>
        </div>
        <FormItem label="节点名称">
          <Input value={node.label} onChange={event => onUpdateLabel(node.id, event.target.value)} />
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
      toast.info('该 trigger 类型只能添加一次')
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
      placeholder: 'Text',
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
            <div className="text-sm font-semibold text-[var(--color-text-primary)]">Edit Triggers</div>
            <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">{triggers.length} trigger</div>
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
              Add trigger
            </Button>
          </div>
        </div>

        <div className="mt-3 space-y-2">
          {triggers.length === 0 ? (
            <div className="rounded-lg border border-dashed border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] px-3 py-6 text-center text-sm text-[var(--color-text-muted)]">
              No triggers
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
            <div className="text-sm font-semibold text-[var(--color-text-primary)]">Parameters</div>
            <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">{parameters.length} parameter</div>
          </div>
          <div className="flex items-center gap-2">
            <Select
              className="h-8 min-w-[140px] text-xs"
              value={preferParamsInTab ? 'true' : 'false'}
              onChange={event => onUpdateConfig('preferParamsInTab', event.target.value === 'true')}
              options={[
                { value: 'false', label: 'Prefer modal' },
                { value: 'true', label: 'Prefer in tab' },
              ]}
            />
            <Button size="sm" variant="secondary" onClick={addParameter}>
              <Plus className="h-3.5 w-3.5" />
              Add parameter
            </Button>
          </div>
        </div>

        <div className="mt-3 space-y-3">
          {parameters.length === 0 ? (
            <div className="rounded-lg border border-dashed border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] px-3 py-6 text-center text-sm text-[var(--color-text-muted)]">
              No parameters
            </div>
          ) : parameters.map((parameter, index) => (
            <div key={`${parameter.name}-${index}`} className="rounded-lg border border-[var(--color-border-muted)] p-3">
              <div className="grid gap-3 md:grid-cols-[minmax(0,1fr)_150px_minmax(0,1fr)]">
                <FormItem label="Name">
                  <Input value={parameter.name} onChange={event => updateParameter(index, { name: event.target.value.replace(/\s/g, '_') })} />
                </FormItem>
                <FormItem label="Type">
                  <Select
                    value={parameter.type}
                    onChange={event => updateParameter(index, { type: event.target.value, data: defaultParameterData(event.target.value) })}
                    options={workflowParameterTypes.map(item => ({ value: item.value, label: item.label }))}
                  />
                </FormItem>
                <FormItem label="Placeholder">
                  <Input value={parameter.placeholder} onChange={event => updateParameter(index, { placeholder: event.target.value })} />
                </FormItem>
              </div>
              <div className="mt-3 grid gap-3 md:grid-cols-[minmax(0,1fr)_130px]">
                <FormItem label="Default Value">
                  {parameter.type === 'checkbox' ? (
                    <Select
                      value={configToBool(parameter.defaultValue) ? 'true' : 'false'}
                      onChange={event => updateParameter(index, { defaultValue: event.target.value === 'true' })}
                      options={[
                        { value: 'false', label: 'false' },
                        { value: 'true', label: 'true' },
                      ]}
                    />
                  ) : (
                    <Input
                      value={configToText(parameter.defaultValue)}
                      type={parameter.type === 'number' ? 'number' : 'text'}
                      onChange={event => updateParameter(index, { defaultValue: parameter.type === 'number' ? Number(event.target.value || 0) : event.target.value })}
                    />
                  )}
                </FormItem>
                <FormItem label="Required">
                  <Select
                    value={configToBool(parameter.data?.required) ? 'true' : 'false'}
                    onChange={event => updateParameter(index, { data: { ...parameter.data, required: event.target.value === 'true' } })}
                    options={[
                      { value: 'false', label: 'false' },
                      { value: 'true', label: 'true' },
                    ]}
                  />
                </FormItem>
              </div>
              <div className="mt-3 grid gap-3 md:grid-cols-[minmax(0,1fr)_90px]">
                <FormItem label="Description">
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
        <FormItem label="Interval">
          <Input type="number" min={1} max={360} value={configToText(data.interval || 60)} onChange={event => onChange({ interval: clamp(Number(event.target.value || 1), 1, 360) })} />
        </FormItem>
        {!fixedDelay ? (
          <FormItem label="Delay">
            <Input type="number" min={0} max={20} value={configToText(data.delay || 5)} onChange={event => onChange({ delay: clamp(Number(event.target.value || 0), 0, 20) })} />
          </FormItem>
        ) : null}
        <FormItem label="Fixed Delay">
          <Select
            value={fixedDelay ? 'true' : 'false'}
            onChange={event => onChange({ fixedDelay: event.target.value === 'true' })}
            options={[
              { value: 'false', label: 'false' },
              { value: 'true', label: 'true' },
            ]}
          />
        </FormItem>
      </div>
    )
  }

  if (trigger.type === 'cron-job') {
    return (
      <FormItem label="Cron Expression">
        <Input value={configToText(data.expression)} placeholder="0 15 10 ? * *" onChange={event => onChange({ expression: event.target.value })} />
      </FormItem>
    )
  }

  if (trigger.type === 'context-menu') {
    const selectedTypes = configArray<string>(data.contextTypes)
    return (
      <div className="space-y-3">
        <FormItem label="Context Name">
          <Input value={configToText(data.contextMenuName)} onChange={event => onChange({ contextMenuName: event.target.value })} />
        </FormItem>
        <div>
          <div className="mb-2 text-xs font-medium text-[var(--color-text-muted)]">Appear In</div>
          <div className="flex flex-wrap gap-2">
            {contextMenuTypes.map(type => (
              <ToggleChip
                key={type}
                active={selectedTypes.includes(type)}
                label={type}
                onClick={() => onChange({ contextTypes: toggleArrayValue(selectedTypes, type) })}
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
        <FormItem label="Date">
          <Input type="date" value={configToText(data.date)} onChange={event => onChange({ date: event.target.value })} />
        </FormItem>
        <FormItem label="Time">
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
          <div className="mb-2 text-xs font-medium text-[var(--color-text-muted)]">Days</div>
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
        <FormItem label="Time">
          <Input type="time" step={1} value={configToText(data.time || '00:00')} onChange={event => onChange({ time: event.target.value || '00:00' })} />
        </FormItem>
      </div>
    )
  }

  if (trigger.type === 'visit-web') {
    return (
      <div className="space-y-3">
        <FormItem label="URL">
          <Input value={configToText(data.url)} onChange={event => onChange({ url: event.target.value })} />
        </FormItem>
        <div className="grid gap-3 md:grid-cols-2">
          <FormItem label="Use Regex">
            <Select
              value={configToBool(data.isUrlRegex) ? 'true' : 'false'}
              onChange={event => onChange({ isUrlRegex: event.target.value === 'true' })}
              options={[
                { value: 'false', label: 'false' },
                { value: 'true', label: 'true' },
              ]}
            />
          </FormItem>
          <FormItem label="Support SPA website">
            <Select
              value={configToBool(data.supportSPA) ? 'true' : 'false'}
              onChange={event => onChange({ supportSPA: event.target.value === 'true' })}
              options={[
                { value: 'false', label: 'false' },
                { value: 'true', label: 'true' },
              ]}
            />
          </FormItem>
        </div>
      </div>
    )
  }

  if (trigger.type === 'keyboard-shortcut') {
    return (
      <div className="grid gap-3 md:grid-cols-[minmax(0,1fr)_180px]">
        <FormItem label="Shortcut">
          <Input value={configToText(data.shortcut)} placeholder="Ctrl+Shift+K" onChange={event => onChange({ shortcut: event.target.value })} />
        </FormItem>
        <FormItem label="Active In Input">
          <Select
            value={configToBool(data.activeInInput) ? 'true' : 'false'}
            onChange={event => onChange({ activeInInput: event.target.value === 'true' })}
            options={[
              { value: 'false', label: 'false' },
              { value: 'true', label: 'true' },
            ]}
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
      placeholder: 'Text',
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
          No parameters
        </div>
      ) : parameters.map((parameter, index) => (
        <div key={`${parameter.name}-${index}`} className="rounded-lg border border-[var(--color-border-muted)] p-3">
          <div className="grid gap-2 md:grid-cols-[minmax(0,1fr)_140px]">
            <Input value={parameter.name} placeholder="Parameter name" onChange={event => updateParameter(index, { name: event.target.value.replace(/\s/g, '_') })} />
            <Select
              value={parameter.type}
              onChange={event => updateParameter(index, { type: event.target.value, data: defaultParameterData(event.target.value), defaultValue: defaultParameterValue(event.target.value) })}
              options={workflowParameterTypes.map(item => ({ value: item.value, label: item.label }))}
            />
          </div>
          <div className="mt-2 grid gap-2 md:grid-cols-2">
            <Input value={parameter.placeholder} placeholder="Placeholder" onChange={event => updateParameter(index, { placeholder: event.target.value })} />
            {parameter.type === 'checkbox' ? (
              <Select
                value={configToBool(parameter.defaultValue) ? 'true' : 'false'}
                onChange={event => updateParameter(index, { defaultValue: event.target.value === 'true' })}
                options={[
                  { value: 'false', label: 'Default false' },
                  { value: 'true', label: 'Default true' },
                ]}
              />
            ) : (
              <Input
                value={configToText(parameter.defaultValue)}
                type={parameter.type === 'number' ? 'number' : 'text'}
                placeholder="Default value"
                onChange={event => updateParameter(index, { defaultValue: parameter.type === 'number' ? Number(event.target.value || 0) : event.target.value })}
              />
            )}
          </div>
          <div className="mt-2 grid gap-2 md:grid-cols-[minmax(0,1fr)_110px_80px]">
            <Textarea value={parameter.description} rows={2} placeholder="Description" onChange={event => updateParameter(index, { description: event.target.value })} />
            <Select
              value={configToBool(parameter.data?.required) ? 'true' : 'false'}
              onChange={event => updateParameter(index, { data: { ...parameter.data, required: event.target.value === 'true' } })}
              options={[
                { value: 'false', label: 'Optional' },
                { value: 'true', label: 'Required' },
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
        Add parameter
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
  onDefinitionChange: (updater: (current: WorkflowDefinition) => WorkflowDefinition) => void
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
  const keys = Object.keys({ ...blockTemplateFor(node.type).defaultConfig, ...node.config }).filter(key => !skipKeys.includes(key))
  if (keys.length === 0) {
    return <div className="rounded-lg bg-[var(--color-bg-secondary)] px-3 py-3 text-xs text-[var(--color-text-muted)]">该节点暂无配置项。</div>
  }
  return (
    <>
      {keys.map(key => (
        <FormItem key={key} label={configLabel(key)}>
          {key === 'parameters' ? (
            <WorkflowParametersField value={node.config[key]} onChange={value => onChange(key, value)} />
          ) : typeof node.config[key] === 'boolean' ? (
            <Select
              value={configToBool(node.config[key]) ? 'true' : 'false'}
              onChange={event => onChange(key, event.target.value === 'true')}
              options={[
                { value: 'false', label: 'false' },
                { value: 'true', label: 'true' },
              ]}
            />
          ) : key === 'method' ? (
            <Select
              value={configToText(node.config[key] || 'GET')}
              onChange={event => onChange(key, event.target.value)}
              options={[
                { value: 'GET', label: 'GET' },
                { value: 'POST', label: 'POST' },
                { value: 'PUT', label: 'PUT' },
                { value: 'DELETE', label: 'DELETE' },
              ]}
            />
          ) : key === 'expression' || key === 'value' || Array.isArray(node.config[key]) || isPlainObject(node.config[key]) ? (
            <Textarea value={configToText(node.config[key])} onChange={event => onChange(key, parseConfigTextareaValue(event.target.value, node.config[key]))} rows={3} />
          ) : (
            <Input value={configToText(node.config[key])} onChange={event => onChange(key, event.target.value)} />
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

function dataTransferHasType(dataTransfer: DataTransfer, type: string): boolean {
  return Array.from(dataTransfer.types).includes(type)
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

function parseConfigTextareaValue(value: string, previousValue: unknown): unknown {
  if (!Array.isArray(previousValue) && !isPlainObject(previousValue)) return value
  try {
    return JSON.parse(value)
  } catch {
    return value
  }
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
    placeholder: typeof raw.placeholder === 'string' ? raw.placeholder : (type === 'string' ? 'Text' : ''),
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

function configLabel(key: string): string {
  const labels: Record<string, string> = {
    url: 'URL',
    body: 'Body',
    code: '代码',
    action: '动作',
    active: '设为活动',
    accept: '接受',
    closeType: '关闭类型',
    color: '颜色',
    context: '上下文',
    createIfNoMatch: '无匹配时创建',
    css: 'CSS',
    dataSource: '数据源',
    dataToExport: '导出数据源',
    deleteList: '删除列表',
    disableBlock: '禁用节点',
    eventName: '事件名称',
    expression: '表达式',
    fileName: '文件名',
    filename: '文件名',
    filePath: '文件路径',
    findBy: '查找方式',
    fullPage: '整页截图',
    groupName: '组名',
    html: 'HTML',
    increaseBy: '增加值',
    matchPattern: '匹配模式',
    message: '消息',
    method: 'Method',
    name: '名称',
    note: '注释',
    promptText: '提示文本',
    selector: 'CSS Selector',
    sortByProperty: '按属性排序',
    specificFlow: '指定流程',
    target: '目标',
    text: '文本',
    time: '时间毫秒',
    title: '标题',
    triggerType: '触发类型',
    type: '类型',
    value: '输入值',
    variableName: '变量名',
    waitTabLoaded: '等待标签页加载',
    waitSelectorTimeout: '选择器超时',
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
