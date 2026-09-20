import type { ProtoRpaElementSelectorResult } from '../../../../../shared/ipc/rpaDesigner'
import {
  clamp,
  configArray,
  configToBool,
  configToText,
  isPlainObject,
  recordFromUnknown,
  stringFromUnknown,
} from '../model/configValue'
import type { RpaBlockType, WorkflowDefinition, WorkflowNode, WorkflowNodeConfig } from '../model/types'
import { conditionDraftPathsFromValue, validateConditionDraftPaths } from './conditionModel'
import {
  defaultFormField,
  defaultRandomGeneratorOutput,
  normalizeFormSelectOptionBy,
  selectorCandidateKind,
  selectorFormControlTypeFromConfig,
  uniqueTextValues,
} from './fieldModel'
import type { ConfigEditorContext, ConfigFieldDefinition, ConfigFieldKind, ConfigFieldOption } from './types'

export type ConfigNodeTemplateLookup = (type: RpaBlockType) => { label: string }

export const emailOutlookAddressModeOptions = [
  { value: 'account-email', label: '使用账号池原始邮箱' },
  { value: 'plus-alias', label: 'Plus 随机别名' },
]

export const httpMethodOptions = ['GET', 'POST', 'PUT', 'PATCH', 'DELETE', 'HEAD'].map(value => ({ value, label: value }))

export const clickModeOptions = [
  { value: 'single', label: '单元素点击' },
  { value: 'multi-clicks', label: '多元素点击' },
  { value: 'collect-targets', label: '采集点击对象' },
  { value: 'loop-targets', label: '循环点击对象池' },
  { value: 'long-press', label: '持续按压' },
  { value: 'current-row', label: '当前行点击' },
]

const clickModeHelpText: Record<string, string> = {
  single: '单元素点击：拾取一个固定按钮、链接或验证组件，运行时只执行一次点击。',
  'multi-clicks': '多元素点击：按配置顺序点击多个页面元素。示例：点击删除 → 等待弹窗 → 点击确定；每一步都可以单独设置等待毫秒。',
  'collect-targets': '采集点击对象：只识别列表中的详情链接，不会打开详情。示例：滚动元素 → 采集点击对象 → 循环点击对象池 → 获取内容（text）→ 关闭标签页 → 回到循环节点 → 导出。',
  'loop-targets': '循环点击对象池：使用与采集节点相同的对象池 ID，逐个点击对象；真分支处理当前详情，假分支表示对象池完成。',
  'long-press': '持续按压：拾取一个可交互元素，按下后保持指定毫秒再释放；适合长按按钮、滑块或需要持续触发的控件。',
  'current-row': '当前行点击：在 loop-elements 循环体内使用，点击循环采集到的当前行元素；必须放在循环节点之后。',
}

export function clickModeHelp(mode: string): string {
  return clickModeHelpText[mode] || clickModeHelpText.single
}

export function configFieldUsesMilliseconds(field: ConfigFieldDefinition): boolean {
  const fieldText = `${field.key} ${field.label || ''}`.toLowerCase()
  if (/(毫秒|millisecond|milliseconds|\bms\b)/i.test(fieldText)) return true
  const key = field.key.toLowerCase()
  return key === 'time'
    || key === 'delay'
    || key.includes('timeout')
    || key.includes('delayms')
    || key.includes('durationms')
    || key.includes('intervalms')
    || key.includes('scrollwait')
    || key.includes('presstime')
}

export function isResetBrowserDataEntryNode(node: WorkflowNode, definition?: WorkflowDefinition): boolean {
  if (node.type !== 'reset-browser-data' || !definition || definition.nodes.length === 0) return false
  const trigger = definition.nodes.find(item => item.type === 'trigger')
  if (!trigger || trigger.id === node.id) return false
  const triggerEdges = definition.edges.filter(edge => edge.source === trigger.id)
  return triggerEdges.length === 1 && triggerEdges[0].target === node.id && (!triggerEdges[0].edgeType || triggerEdges[0].edgeType === 'normal')
}

export function editorConfigForNode(
  node: WorkflowNode,
  definition: WorkflowDefinition | undefined,
  defaultConfig: WorkflowNodeConfig,
): WorkflowNodeConfig {
  const config = { ...defaultConfig, ...node.config }
  if (node.type === 'reset-browser-data') {
    config.resetMode = isResetBrowserDataEntryNode(node, definition) ? 'before-browser' : 'cookies-only'
  }
  if (node.type === 'random-generator') {
    const hasExplicitOutputs = Object.prototype.hasOwnProperty.call(node.config, 'outputs') && Array.isArray(node.config.outputs)
    if (!hasExplicitOutputs) {
      config.outputs = [{ ...defaultRandomGeneratorOutput, ...node.config }]
    }
    for (const key of ['generatorType', 'variableName', 'additionalContent', 'additionalContentPosition', 'capitalizeWords', 'includeNumbers', 'wordNumberLength', 'wordCount', 'wordSeparator', 'length', 'includeUppercase', 'includeLowercase', 'includeDigits', 'includeSpecial', 'specialCharacters', 'minDigits', 'minSpecial', 'avoidAmbiguous', 'dateStart', 'dateEnd', 'dateOrder', 'dateSeparator', 'numberMin', 'numberMax', 'numberDecimals']) {
      delete config[key]
    }
  }
  if (node.type === 'forms') {
    const hasExplicitFields = Object.prototype.hasOwnProperty.call(node.config, 'formFields') && Array.isArray(node.config.formFields)
    if (!hasExplicitFields) {
      config.formFields = [{
        ...defaultFormField,
        id: 'form-field-1',
        label: stringFromUnknown(node.config.label) || '表单控件 1',
        selector: stringFromUnknown(node.config.selector),
        findBy: selectorCandidateKind(stringFromUnknown(node.config.findBy) || 'cssSelector'),
        type: selectorFormControlTypeFromConfig(node.config.type),
        valueSource: stringFromUnknown(node.config.valueSource) || 'text',
        value: stringFromUnknown(node.config.value),
        valueVariableName: stringFromUnknown(node.config.valueVariableName),
        emailSessionKey: stringFromUnknown(node.config.emailSessionKey),
        smsSessionKey: stringFromUnknown(node.config.smsSessionKey),
        selected: node.config.selected === undefined ? true : configToBool(node.config.selected),
        clearValue: node.config.clearValue === undefined ? true : configToBool(node.config.clearValue),
        splitValueAcrossElements: configToBool(node.config.splitValueAcrossElements),
        selectOptionBy: normalizeFormSelectOptionBy(node.config.selectOptionBy),
        optionPosition: stringFromUnknown(node.config.optionPosition) || '1',
        variableName: stringFromUnknown(node.config.variableName),
      }]
    }
    for (const key of ['selector', 'findBy', 'type', 'getValue', 'valueSource', 'value', 'valueVariableName', 'emailSessionKey', 'smsSessionKey', 'selected', 'clearValue', 'splitValueAcrossElements', 'selectOptionBy', 'optionPosition', 'variableName', 'saveData', 'assignVariable', 'dataColumn']) {
      delete config[key]
    }
  }
  return config
}

export function parseNumberConfigValue(value: string, field: ConfigFieldDefinition): number | string {
  if (value === '') return ''
  const numeric = Number(value)
  if (Number.isNaN(numeric)) return value
  const min = typeof field.min === 'number' ? field.min : -Number.MAX_SAFE_INTEGER
  const max = typeof field.max === 'number' ? field.max : Number.MAX_SAFE_INTEGER
  return clamp(numeric, min, max)
}

export function configFieldSupportsRuntimeTemplate(field: ConfigFieldDefinition): boolean {
  const key = field.key.toLowerCase()
  if (['variableName', 'varSourceName', 'dataColumn', 'extraRowDataColumn', 'poolId', 'loopId'].includes(field.key)) return false
  return ['url', 'selector', 'pattern', 'value', 'text', 'body', 'path', 'query', 'title', 'message', 'filename', 'file', 'href'].some(part => key.includes(part))
}

export function inferConfigFieldKind(key: string, value: unknown): ConfigFieldKind {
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

export function defaultConfigField(key: string, value: unknown): ConfigFieldDefinition {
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

export function createConfigEditorContext(
  definition: WorkflowDefinition | undefined,
  activeNode: WorkflowNode | undefined,
  runtimeProfileId: string | undefined,
  onAddSelectorHistory: ((items: ProtoRpaElementSelectorResult[]) => void) | undefined,
  nodeTemplateFor: ConfigNodeTemplateLookup,
): ConfigEditorContext {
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
    if (node.type === 'text-split' && configToText(config.variableName).trim()) {
      const name = configToText(config.variableName).trim()
      for (const suffix of ['0', '1', 'length']) variableNames.add(`${name}.${suffix}`)
    }
    addSetValue(variableNames, config.varSourceName)
    addSetValue(variableNames, config.emailVariableName)
    addSetValue(variableNames, config.codeVariableName)
    addSetValue(variableNames, config.phoneVariableName)
    addSetValue(variableNames, config.activationIdVariableName)
    addSetValue(variableNames, config.resultVariableName)
    addSetValue(variableNames, config.loopId)
    configArray<unknown>(config.outputs).forEach(item => {
      const row = recordFromUnknown(item)
      addSetValue(variableNames, row.variableName || row.outputVariableName || row.name)
    })
    addSetValue(dataColumns, config.dataColumn)
    addSetValue(dataColumns, config.extraRowDataColumn)
    configArray<unknown>(config.parameters).forEach(parameter => {
      addSetValue(variableNames, recordFromUnknown(parameter).name)
    })
    configArray<unknown>(config.dataList).forEach(item => {
      const row = recordFromUnknown(item)
      if (configToText(row.type) === 'variable') addSetValue(variableNames, row.name || row.variableName)
      else addSetValue(dataColumns, row.name || row.columnId)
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
      label: `${node.label || nodeTemplateFor(node.type).label}${activeNode?.id === node.id ? ' / 当前' : ''}`,
    })),
    templateTokens: runtimeTemplateTokenOptions(Array.from(variableNames)),
    runtimeProfileId,
    onAddSelectorHistory,
  }
}

export function runtimeTemplateTokenOptions(variableNames: string[] = []): ConfigFieldOption[] {
  const staticTokens: ConfigFieldOption[] = [
    { value: '{{variables.generatedValue}}', label: '随机生成器输出值' },
    { value: '{{variables.generatedWord}}', label: '随机生成器单词' },
    { value: '{{variables.generatedPhrase}}', label: '随机生成器密码短语' },
    { value: '{{variables.generatedPassword}}', label: '随机生成器密码' },
    { value: '{{variables.emailAddress}}', label: '邮箱节点生成的邮箱' },
    { value: '{{variables.emailCode}}', label: '邮箱节点接收的验证码' },
    { value: '{{variables.phoneNumber}}', label: '手机验证码节点获取的手机号' },
    { value: '{{variables.smsCode}}', label: '短信验证码' },
    { value: '{{variables.activationId}}', label: '短信激活 ID' },
    { value: '{{variables.smsResult}}', label: '短信服务查询结果' },
    { value: '{{variables.smsResult.countries}}', label: '短信服务国家列表' },
    { value: '{{variables.smsResult.services}}', label: '短信服务列表' },
    { value: '{{variables.__lastSmsSession.phoneNumber}}', label: '最近短信会话手机号' },
    { value: '{{variables.__lastSmsSession.code}}', label: '最近短信会话验证码' },
    { value: '{{variables.__lastSmsSessionKey}}', label: '最近短信会话 Key' },
    { value: '{{variables.__lastEmailSession.address}}', label: '最近邮箱会话地址' },
    { value: '{{variables.__lastEmailSession.code}}', label: '最近邮箱会话验证码' },
    { value: '{{variables.__lastEmailSession.accountEmail}}', label: '最近 Hotmail / Outlook 原始账号' },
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
  const dynamicTokens = uniqueTextValues(variableNames)
    .filter(name => name && !name.startsWith('__'))
    .map(name => ({ value: `{{variables.${name}}}`, label: `变量：${name}` }))
  const seen = new Set<string>()
  return [...dynamicTokens, ...staticTokens].filter(token => {
    if (seen.has(token.value)) return false
    seen.add(token.value)
    return true
  })
}

function rpaRuntimeVariableNameOptions(): string[] {
  return [
    'generatedValue',
    'generatedWord',
    'generatedPhrase',
    'generatedPassword',
    'emailAddress',
    'emailCode',
    'phoneNumber',
    'smsCode',
    'activationId',
    'smsResult',
    '__smsSessions',
    '__lastSmsSession',
    '__lastSmsSessionKey',
    '__lastEmailSession',
    '__lastEmailSessionKey',
    '__emailSessions',
    '__emailAccountPoolUsage',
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

export function validateConfigField(field: ConfigFieldDefinition, value: unknown): string {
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
    const scope = field.conditionScope || 'paths'
    return validateConditionDraftPaths(conditionDraftPathsFromValue(value, scope), scope)
  }
  if (field.kind === 'file-list' && field.required && configArray<string>(value).filter(item => item.trim()).length === 0) return '至少需要一个文件路径'
  return ''
}

export function configLabel(key: string): string {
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
    fallbackSelector: '备用选择器',
    fallbackSelectors: '备用选择器',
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
    waitForDetailFields: '等待详情字段',
    detailFieldWaitTimeoutMs: '详情字段超时',
    failOnMissingRequired: '必填缺失失败',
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
