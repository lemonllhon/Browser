import {
  METHOD_RPA_DESIGNER_RUN,
  METHOD_RPA_DESIGNER_RUN_CANCEL,
  METHOD_RPA_DESIGNER_SELECTOR_RESULT_GET,
  METHOD_RPA_DESIGNER_SELECTOR_START,
  METHOD_RPA_DESIGNER_SELECTOR_STOP,
  METHOD_RPA_DESIGNER_SESSION_START,
  METHOD_RPA_DESIGNER_WINDOW_OPEN,
} from './envelope'
import {
  WireType,
  concatBytes,
  decodeString,
  decodeVarintField,
  encodeStringField,
  readFields,
} from './protobuf'
import { decodeBrowserActionResponse } from './browser'
import { ProtoIpcClient } from './transport'

const rpaDesignerProtoClient = new ProtoIpcClient()

export type ProtoRpaDesignerSessionStartInput = {
  profileId: string
  targetUrl: string
}

export type ProtoRpaDesignerProfileInput = {
  profileId: string
}

export type ProtoRpaDesignerWindowOpenInput = {
  workflowId: string
}

export type ProtoRpaDesignerRunInput = {
  profileId: string
  workflowId?: string
  targetUrl: string
  definitionJson: string
  startNodeId?: string
  runMode?: ProtoRpaDesignerRunMode
  runId?: string
  resumeContextJson?: string
}

export type ProtoRpaDesignerSessionInfo = {
  profileId: string
  profileName: string
  debugPort: number
  targetId: string
  targetUrl: string
  title: string
  connected: boolean
  selectorActive: boolean
}

export type ProtoRpaElementSelectorResult = {
  picked: boolean
  tagName: string
  text: string
  cssSelector: string
  xpath: string
  attributes: Record<string, string>
  frameUrl: string
  pageUrl: string
  pageTitle: string
  boundingRect: Record<string, number | string>
  selectorCandidates: ProtoRpaElementSelectorCandidate[]
}

export type ProtoRpaElementSelectorCandidate = {
  kind: 'cssSelector' | 'xpath' | string
  label: string
  selector: string
  count: number
  rects: Array<Record<string, number | string>>
}

export type ProtoRpaDesignerRunStatus = 'running' | 'success' | 'failed' | 'cancelled' | 'paused'

export type ProtoRpaDesignerRunMode = 'workflow' | 'from-node' | 'single-node'

export type ProtoRpaDesignerStepStatus = 'success' | 'failed' | 'skipped' | 'paused' | 'cancelled'

export type ProtoRpaDesignerStepLog = {
  stepId: string
  nodeId: string
  nodeType: string
  nodeLabel: string
  status: ProtoRpaDesignerStepStatus
  startedAt: string
  endedAt: string
  durationMs: number
  input?: Record<string, unknown>
  output?: Record<string, unknown>
  error?: string
  pageUrl?: string
}

export type ProtoRpaDesignerRunResult = {
  runId: string
  status: ProtoRpaDesignerRunStatus
  runMode: ProtoRpaDesignerRunMode
  startNodeId: string
  profileId: string
  targetUrl: string
  startedAt: string
  endedAt: string
  durationMs: number
  error?: string
  steps: ProtoRpaDesignerStepLog[]
  variables?: Record<string, unknown>
  pauseContext?: ProtoRpaDesignerResumeContext
}

export type ProtoRpaDesignerResumeContext = {
  currentNodeId: string
  variables: Record<string, unknown>
  lastOutput: Record<string, unknown>
  lastOk: boolean
  stepIndex: number
  reason?: string
  pausedAt?: string
}

export type ProtoRpaDesignerRunEvent = {
  runId: string
  eventType: 'started' | 'step' | 'completed' | 'failed' | 'cancelled' | 'paused' | 'cancel-requested' | string
  status: ProtoRpaDesignerRunStatus
  run?: ProtoRpaDesignerRunResult
  step?: ProtoRpaDesignerStepLog
  error?: string
}

export async function openRpaDesignerWindow(workflowId = ''): Promise<boolean> {
  const payload = await rpaDesignerProtoClient.request(
    METHOD_RPA_DESIGNER_WINDOW_OPEN,
    encodeRpaDesignerWindowOpenRequest({ workflowId }),
  )
  return decodeBrowserActionResponse(payload).ok
}

export async function startRpaDesignerSession(input: ProtoRpaDesignerSessionStartInput): Promise<ProtoRpaDesignerSessionInfo> {
  const payload = await rpaDesignerProtoClient.request(
    METHOD_RPA_DESIGNER_SESSION_START,
    encodeRpaDesignerSessionStartRequest(input),
    30000,
  )
  return decodeRpaDesignerSessionInfo(payload)
}

export async function runRpaDesignerWorkflow(input: ProtoRpaDesignerRunInput): Promise<ProtoRpaDesignerRunResult> {
  const payload = await rpaDesignerProtoClient.request(
    METHOD_RPA_DESIGNER_RUN,
    encodeRpaDesignerRunRequest(input),
    120000,
  )
  return decodeRpaDesignerRunResult(payload)
}

export async function cancelRpaDesignerRun(runId: string): Promise<boolean> {
  const payload = await rpaDesignerProtoClient.request(
    METHOD_RPA_DESIGNER_RUN_CANCEL,
    encodeRpaDesignerRunCancelRequest({ runId }),
  )
  return decodeBrowserActionResponse(payload).ok
}

export function onRpaDesignerRunEvent(callback: (event: ProtoRpaDesignerRunEvent) => void): () => void {
  return rpaDesignerProtoClient.onEvent('rpa:designer:run-event', event => callback(decodeRpaDesignerRunEvent(event.payload)))
}

export async function startRpaElementSelector(profileId: string): Promise<ProtoRpaDesignerSessionInfo> {
  const payload = await rpaDesignerProtoClient.request(
    METHOD_RPA_DESIGNER_SELECTOR_START,
    encodeRpaDesignerProfileRequest({ profileId }),
  )
  return decodeRpaDesignerSessionInfo(payload)
}

export async function getRpaElementSelectorResult(profileId: string): Promise<ProtoRpaElementSelectorResult> {
  const payload = await rpaDesignerProtoClient.request(
    METHOD_RPA_DESIGNER_SELECTOR_RESULT_GET,
    encodeRpaDesignerProfileRequest({ profileId }),
  )
  return decodeRpaElementSelectorResult(payload)
}

export async function stopRpaElementSelector(profileId: string): Promise<ProtoRpaDesignerSessionInfo> {
  const payload = await rpaDesignerProtoClient.request(
    METHOD_RPA_DESIGNER_SELECTOR_STOP,
    encodeRpaDesignerProfileRequest({ profileId }),
  )
  return decodeRpaDesignerSessionInfo(payload)
}

export function encodeRpaDesignerWindowOpenRequest(message: ProtoRpaDesignerWindowOpenInput): Uint8Array {
  return encodeStringField(1, message.workflowId)
}

export function encodeRpaDesignerSessionStartRequest(message: ProtoRpaDesignerSessionStartInput): Uint8Array {
  return concatBytes([
    encodeStringField(1, message.profileId),
    encodeStringField(2, message.targetUrl),
  ])
}

export function encodeRpaDesignerProfileRequest(message: ProtoRpaDesignerProfileInput): Uint8Array {
  return encodeStringField(1, message.profileId)
}

export function encodeRpaDesignerRunRequest(message: ProtoRpaDesignerRunInput): Uint8Array {
  return concatBytes([
    encodeStringField(1, message.profileId),
    encodeStringField(2, message.targetUrl),
    encodeStringField(3, message.definitionJson),
    encodeStringField(4, message.startNodeId || ''),
    encodeStringField(5, message.runMode || 'workflow'),
    encodeStringField(6, message.runId || ''),
    encodeStringField(7, message.resumeContextJson || ''),
    encodeStringField(8, message.workflowId || ''),
  ])
}

export function encodeRpaDesignerRunCancelRequest(message: { runId: string }): Uint8Array {
  return encodeStringField(1, message.runId)
}

export function decodeRpaDesignerSessionInfo(payload: Uint8Array): ProtoRpaDesignerSessionInfo {
  const result: ProtoRpaDesignerSessionInfo = {
    profileId: '',
    profileName: '',
    debugPort: 0,
    targetId: '',
    targetUrl: '',
    title: '',
    connected: false,
    selectorActive: false,
  }

  for (const field of readFields(payload)) {
    if (field.wireType === WireType.LengthDelimited) {
      const text = decodeString(field.value)
      switch (field.fieldNumber) {
        case 1:
          result.profileId = text
          break
        case 2:
          result.profileName = text
          break
        case 4:
          result.targetId = text
          break
        case 5:
          result.targetUrl = text
          break
        case 6:
          result.title = text
          break
      }
      continue
    }

    if (field.wireType === WireType.Varint) {
      const value = Number(decodeVarintField(field.value))
      switch (field.fieldNumber) {
        case 3:
          result.debugPort = value
          break
        case 7:
          result.connected = value !== 0
          break
        case 8:
          result.selectorActive = value !== 0
          break
      }
    }
  }

  return result
}

export function decodeRpaElementSelectorResult(payload: Uint8Array): ProtoRpaElementSelectorResult {
  const result: ProtoRpaElementSelectorResult = {
    picked: false,
    tagName: '',
    text: '',
    cssSelector: '',
    xpath: '',
    attributes: {},
    frameUrl: '',
    pageUrl: '',
    pageTitle: '',
    boundingRect: {},
    selectorCandidates: [],
  }

  for (const field of readFields(payload)) {
    if (field.fieldNumber === 1 && field.wireType === WireType.Varint) {
      result.picked = Number(decodeVarintField(field.value)) !== 0
      continue
    }

    if (field.fieldNumber === 6 && field.wireType === WireType.LengthDelimited) {
      const entry = decodeRpaStringMapEntry(field.value)
      if (entry.key) result.attributes[entry.key] = entry.value
      continue
    }

    if (field.wireType === WireType.LengthDelimited) {
      const text = decodeString(field.value)
      switch (field.fieldNumber) {
        case 2:
          result.tagName = text
          break
        case 3:
          result.text = text
          break
        case 4:
          result.cssSelector = text
          break
        case 5:
          result.xpath = text
          break
        case 7:
          result.frameUrl = text
          break
        case 8:
          result.pageUrl = text
          break
        case 9:
          result.pageTitle = text
          break
        case 10:
          result.boundingRect = parseBoundingRect(text)
          break
        case 11:
          result.selectorCandidates = parseSelectorCandidates(text)
          break
      }
    }
  }

  return result
}

export function decodeRpaDesignerRunResult(payload: Uint8Array): ProtoRpaDesignerRunResult {
  let resultJson = ''
  for (const field of readFields(payload)) {
    if (field.fieldNumber === 1 && field.wireType === WireType.LengthDelimited) {
      resultJson = decodeString(field.value)
    }
  }
  if (!resultJson) {
    return emptyDesignerRunResult()
  }
  try {
    const parsed = JSON.parse(resultJson) as Partial<ProtoRpaDesignerRunResult>
    return normalizeDesignerRunResult(parsed)
  } catch {
    return emptyDesignerRunResult()
  }
}

export function decodeRpaDesignerRunEvent(payload: Uint8Array): ProtoRpaDesignerRunEvent {
  let eventJson = ''
  for (const field of readFields(payload)) {
    if (field.fieldNumber === 1 && field.wireType === WireType.LengthDelimited) {
      eventJson = decodeString(field.value)
    }
  }
  if (!eventJson) {
    return emptyDesignerRunEvent()
  }
  try {
    const parsed = JSON.parse(eventJson) as Partial<ProtoRpaDesignerRunEvent>
    return normalizeDesignerRunEvent(parsed)
  } catch {
    return emptyDesignerRunEvent()
  }
}

function decodeRpaStringMapEntry(payload: Uint8Array): { key: string; value: string } {
  const result = { key: '', value: '' }
  for (const field of readFields(payload)) {
    if (field.wireType !== WireType.LengthDelimited) continue
    const text = decodeString(field.value)
    if (field.fieldNumber === 1) result.key = text
    if (field.fieldNumber === 2) result.value = text
  }
  return result
}

function emptyDesignerRunResult(): ProtoRpaDesignerRunResult {
  return {
    runId: '',
    status: 'failed',
    runMode: 'workflow',
    startNodeId: '',
    profileId: '',
    targetUrl: '',
    startedAt: '',
    endedAt: '',
    durationMs: 0,
    error: 'Designer 试运行结果为空或无法解析',
    steps: [],
    variables: {},
    pauseContext: undefined,
  }
}

function emptyDesignerRunEvent(): ProtoRpaDesignerRunEvent {
  return {
    runId: '',
    eventType: '',
    status: 'failed',
    error: 'Designer 运行事件为空或无法解析',
  }
}

function normalizeDesignerRunEvent(value: Partial<ProtoRpaDesignerRunEvent>): ProtoRpaDesignerRunEvent {
  const run = value.run && typeof value.run === 'object' ? normalizeDesignerRunResult(value.run) : undefined
  const step = value.step && typeof value.step === 'object' ? normalizeDesignerStepLog(value.step) : undefined
  return {
    runId: typeof value.runId === 'string' ? value.runId : run?.runId || '',
    eventType: typeof value.eventType === 'string' ? value.eventType : '',
    status: normalizeDesignerRunStatus(value.status || run?.status),
    run,
    step,
    error: typeof value.error === 'string' ? value.error : '',
  }
}

function normalizeDesignerRunResult(value: Partial<ProtoRpaDesignerRunResult>): ProtoRpaDesignerRunResult {
  const status = normalizeDesignerRunStatus(value.status)
  const steps = Array.isArray(value.steps) ? value.steps.map(normalizeDesignerStepLog) : []
  return {
    runId: typeof value.runId === 'string' ? value.runId : '',
    status,
    runMode: normalizeDesignerRunMode(value.runMode),
    startNodeId: typeof value.startNodeId === 'string' ? value.startNodeId : '',
    profileId: typeof value.profileId === 'string' ? value.profileId : '',
    targetUrl: typeof value.targetUrl === 'string' ? value.targetUrl : '',
    startedAt: typeof value.startedAt === 'string' ? value.startedAt : '',
    endedAt: typeof value.endedAt === 'string' ? value.endedAt : '',
    durationMs: Number(value.durationMs || 0),
    error: typeof value.error === 'string' ? value.error : '',
    steps,
    variables: value.variables && typeof value.variables === 'object' ? value.variables : {},
    pauseContext: normalizeDesignerResumeContext(value.pauseContext),
  }
}

function normalizeDesignerResumeContext(value: unknown): ProtoRpaDesignerResumeContext | undefined {
  if (!value || typeof value !== 'object') return undefined
  const raw = value as Partial<ProtoRpaDesignerResumeContext>
  const currentNodeId = typeof raw.currentNodeId === 'string' ? raw.currentNodeId : ''
  if (!currentNodeId) return undefined
  return {
    currentNodeId,
    variables: raw.variables && typeof raw.variables === 'object' ? raw.variables : {},
    lastOutput: raw.lastOutput && typeof raw.lastOutput === 'object' ? raw.lastOutput : {},
    lastOk: typeof raw.lastOk === 'boolean' ? raw.lastOk : true,
    stepIndex: Number(raw.stepIndex || 0),
    reason: typeof raw.reason === 'string' ? raw.reason : '',
    pausedAt: typeof raw.pausedAt === 'string' ? raw.pausedAt : '',
  }
}

function normalizeDesignerRunStatus(value: unknown): ProtoRpaDesignerRunStatus {
  if (value === 'success' || value === 'running' || value === 'cancelled' || value === 'paused') return value
  return 'failed'
}

function normalizeDesignerRunMode(value: unknown): ProtoRpaDesignerRunMode {
  if (value === 'from-node' || value === 'single-node') return value
  return 'workflow'
}

function normalizeDesignerStepLog(value: Partial<ProtoRpaDesignerStepLog>): ProtoRpaDesignerStepLog {
  const status = value.status === 'success' || value.status === 'skipped' || value.status === 'paused' || value.status === 'cancelled' ? value.status : value.status === 'failed' ? 'failed' : 'failed'
  return {
    stepId: typeof value.stepId === 'string' ? value.stepId : '',
    nodeId: typeof value.nodeId === 'string' ? value.nodeId : '',
    nodeType: typeof value.nodeType === 'string' ? value.nodeType : '',
    nodeLabel: typeof value.nodeLabel === 'string' ? value.nodeLabel : '',
    status,
    startedAt: typeof value.startedAt === 'string' ? value.startedAt : '',
    endedAt: typeof value.endedAt === 'string' ? value.endedAt : '',
    durationMs: Number(value.durationMs || 0),
    input: value.input && typeof value.input === 'object' ? value.input : undefined,
    output: value.output && typeof value.output === 'object' ? value.output : undefined,
    error: typeof value.error === 'string' ? value.error : '',
    pageUrl: typeof value.pageUrl === 'string' ? value.pageUrl : '',
  }
}

function parseBoundingRect(text: string): Record<string, number | string> {
  if (!text) return {}
  try {
    const value = JSON.parse(text)
    if (!value || typeof value !== 'object' || Array.isArray(value)) return {}
    return value as Record<string, number | string>
  } catch {
    return {}
  }
}

function parseSelectorCandidates(text: string): ProtoRpaElementSelectorCandidate[] {
  if (!text) return []
  try {
    const value = JSON.parse(text)
    if (!Array.isArray(value)) return []
    return value.map(item => {
      const raw = item && typeof item === 'object' ? item as Record<string, unknown> : {}
      return {
        kind: typeof raw.kind === 'string' ? raw.kind : '',
        label: typeof raw.label === 'string' ? raw.label : '',
        selector: typeof raw.selector === 'string' ? raw.selector : '',
        count: Number(raw.count || 0),
        rects: Array.isArray(raw.rects)
          ? raw.rects.map(rect => rect && typeof rect === 'object' && !Array.isArray(rect) ? rect as Record<string, number | string> : {})
          : [],
      }
    }).filter(item => item.selector)
  } catch {
    return []
  }
}
