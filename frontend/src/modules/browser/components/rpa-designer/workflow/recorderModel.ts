import type { ProtoRpaDesignerRecorderEvent, ProtoRpaElementSelectorPathSegment } from '../../../../../shared/ipc/rpaDesigner'
import { arrayFromUnknown, clamp, cloneConfig, recordFromUnknown, stringFromUnknown } from '../model/configValue'
import { makeNodeID } from '../model/ids'
import { blockTemplateFor } from '../model/nodeCatalog'
import type { RpaBlockType, WorkflowDefinition, WorkflowNode, WorkflowNodeConfig } from '../model/types'
import { normalizeStoredRect, normalizeStoredSelectorCandidates, selectorCandidateSnapshots, type SelectorValueKind } from '../selector'
import type { RecorderState } from './types'

export type RecorderAppendResult = {
  definition: WorkflowDefinition
  addedCount: number
  lastNodeId: string
  appliedEventIds: string[]
}

const recorderStorageKeyPrefix = 'trace:rpa-designer:recorder'

export function appendRecordedEventsToDefinition(definition: WorkflowDefinition, events: ProtoRpaDesignerRecorderEvent[], appliedIds: Set<string>): RecorderAppendResult {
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

export function recordedEventId(event: ProtoRpaDesignerRecorderEvent, index: number): string {
  const targetPrefix = event.targetId ? `${event.targetId}:` : ''
  return event.id || `${targetPrefix}${event.type || 'event'}-${event.timestamp || index}-${index}`
}

export function mergeRecorderEvents(current: ProtoRpaDesignerRecorderEvent[], incoming: ProtoRpaDesignerRecorderEvent[]): ProtoRpaDesignerRecorderEvent[] {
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

export function workflowNodeDraftFromRecordedEvent(event: ProtoRpaDesignerRecorderEvent): { type: RpaBlockType; label: string; config: WorkflowNodeConfig } | null {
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

export function recorderEventTargetText(event: ProtoRpaDesignerRecorderEvent): string {
  const title = (event.targetTitle || event.title || '').trim()
  const url = (event.targetUrl || event.url || '').trim()
  const targetType = event.targetType ? `${event.targetType} / ` : ''
  if (title && url) return `来源：${targetType}${title}`
  if (title) return `来源：${targetType}${title}`
  if (url) return `来源：${targetType}${url}`
  if (event.targetId) return `来源：${targetType}${event.targetId}`
  return '来源：当前标签页'
}

export function recorderEventTypeText(type: string): string {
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

function recorderStorageKey(workflowId: string): string {
  return `${recorderStorageKeyPrefix}:${workflowId}`
}

export function loadStoredRecorderState(workflowId: string, fallbackProfileId = ''): RecorderState {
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

export function saveStoredRecorderState(workflowId: string, recorder: RecorderState) {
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
