import {
  METHOD_RPA_DESIGNER_TEXT_SPLIT_PREVIEW,
  METHOD_RPA_DESIGNER_RUN,
  METHOD_RPA_DESIGNER_PARAMETER_PROMPT_RESOLVE,
  METHOD_RPA_DESIGNER_RUN_CANCEL,
  METHOD_RPA_DESIGNER_RUN_HISTORY_GET,
  METHOD_RPA_DESIGNER_RUN_HISTORY_LIST,
  METHOD_RPA_DESIGNER_RUN_HISTORY_PRUNE,
  METHOD_RPA_DESIGNER_PACKAGE_COPY,
  METHOD_RPA_DESIGNER_PACKAGE_DELETE,
  METHOD_RPA_DESIGNER_PACKAGE_LIST,
  METHOD_RPA_DESIGNER_PACKAGE_SAVE,
  METHOD_RPA_DESIGNER_PLAN_COPY,
  METHOD_RPA_DESIGNER_PLAN_DELETE,
  METHOD_RPA_DESIGNER_PLAN_LIST,
  METHOD_RPA_DESIGNER_PLAN_RUN_NOW,
  METHOD_RPA_DESIGNER_PLAN_SAVE,
  METHOD_RPA_DESIGNER_EXPORT_DIRECTORY_CHOOSE,
  METHOD_RPA_DESIGNER_RECORDER_RESULT_GET,
  METHOD_RPA_DESIGNER_RECORDER_START,
  METHOD_RPA_DESIGNER_RECORDER_STOP,
  METHOD_RPA_DESIGNER_SETTINGS_GET,
  METHOD_RPA_DESIGNER_SETTINGS_SAVE,
  METHOD_RPA_DESIGNER_EMAIL_ACCOUNT_TEST,
  METHOD_RPA_DESIGNER_EMAIL_SERVICE_TEST,
  METHOD_RPA_DESIGNER_EMAIL_READINESS,
  METHOD_RPA_DESIGNER_SMS_QUERY,
  METHOD_RPA_DESIGNER_SMS_CREDENTIAL_SAVE,
  METHOD_RPA_DESIGNER_AI_AGENT_RUNS_LIST,
  METHOD_RPA_DESIGNER_AI_AGENT_RUN_DETAIL,
  METHOD_RPA_DESIGNER_AI_AGENT_SOLIDIFY_TRACE,
  METHOD_RPA_DESIGNER_AI_AGENT_CONTROL,
  METHOD_RPA_DESIGNER_AI_FAILURE_CHAINS_LIST,
  METHOD_RPA_DESIGNER_SELECTOR_RESULT_GET,
  METHOD_RPA_DESIGNER_SELECTOR_START,
  METHOD_RPA_DESIGNER_SELECTOR_STOP,
  METHOD_RPA_DESIGNER_SESSION_START,
  METHOD_RPA_DESIGNER_STORAGE_SNAPSHOT_GET,
  METHOD_RPA_DESIGNER_STORAGE_SNAPSHOT_SAVE,
  METHOD_RPA_DESIGNER_STORAGE_VERSION_LIST,
  METHOD_RPA_DESIGNER_STORAGE_VERSION_PRUNE,
  METHOD_RPA_DESIGNER_STORAGE_VERSION_RESTORE,
  METHOD_RPA_DESIGNER_WINDOW_OPEN,
  METHOD_RPA_DESIGNER_WORKFLOW_VERSION_DELETE,
  METHOD_RPA_DESIGNER_WORKFLOW_VERSION_LIST,
  METHOD_RPA_DESIGNER_WORKFLOW_VERSION_RESTORE,
  METHOD_RPA_DESIGNER_WORKFLOW_VERSION_SAVE,
  METHOD_RPA_DESIGNER_DYNAMIC_CAPTURE_PREVIEW,
} from './envelope'
import {
  WireType,
  concatBytes,
  decodeString,
  decodeVarintField,
  encodeInt32Field,
  encodeStringField,
  readFields,
} from './protobuf'
import { decodeBrowserActionResponse } from './browser'
import { ProtoIpcClient } from './transport'
import type { ProtoRpaSchedulerTargetState } from './rpa'

const rpaDesignerProtoClient = new ProtoIpcClient()

export type ProtoRpaDesignerSessionStartInput = {
  profileId: string
  targetUrl: string
}

export type ProtoRpaDesignerProfileInput = {
  profileId: string
  selectorMode?: 'single' | 'list-root' | 'list-field' | string
  selectorContext?: string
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
  runMode?: ProtoRpaDesignerInteractiveRunMode
  runId?: string
  resumeContextJson?: string
  trialPermitId?: string
  repairCheckpointId?: string
  repairCheckpointDigest?: string
  repairStateDigest?: string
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
  recorderActive: boolean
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
  targetId: string
  targetUrl: string
  targetTitle: string
  targetType: string
  coordinateSpace: string
  boundingRect: Record<string, number | string>
  selectorCandidates: ProtoRpaElementSelectorCandidate[]
  framePath: ProtoRpaElementSelectorPathSegment[]
  shadowPath: ProtoRpaElementSelectorPathSegment[]
  selectorAction: Record<string, unknown>
  stabilityScore: number
  listData: Record<string, unknown>
  userPickToken?: string
  userPickExpiresAt?: string
  safeCandidateIds?: string[]
}

export type ProtoRpaElementSelectorCandidate = {
  candidateId?: string
  kind: 'cssSelector' | 'xpath' | string
  label: string
  selector: string
  count: number
  rects: Array<Record<string, number | string>>
  score: number
  stability: 'high' | 'medium' | 'low' | string
  framePath: ProtoRpaElementSelectorPathSegment[]
  shadowPath: ProtoRpaElementSelectorPathSegment[]
  selectorAction: Record<string, unknown>
}

export type ProtoRpaElementSelectorPathSegment = Record<string, number | string | boolean>

export type ProtoRpaDesignerRecorderEvent = {
  id: string
  type: string
  timestamp: string
  url: string
  title: string
  targetId?: string
  targetUrl?: string
  targetTitle?: string
  targetType?: string
  coordinateSpace?: string
  frameOffset?: ProtoRpaElementSelectorPathSegment
  attributes?: Record<string, string>
  boundingRect?: Record<string, number | string>
  selectorCandidates?: ProtoRpaElementSelectorCandidate[]
  selectorAction?: Record<string, unknown>
  tagName?: string
  text?: string
  selector?: string
  cssSelector?: string
  xpath?: string
  findBy?: string
  value?: string
  valueMasked?: boolean
  inputType?: string
  checked?: boolean
  selectedIndex?: number
  scrollX?: number
  scrollY?: number
  key?: string
  code?: string
  rawKey?: string
  location?: number
  keyCode?: number
  ctrlKey?: boolean
  altKey?: boolean
  shiftKey?: boolean
  metaKey?: boolean
  href?: string
  downloadName?: string
  downloadGuid?: string
  downloadSource?: string
  downloadState?: string
  receivedBytes?: number
  totalBytes?: number
  completedAt?: string
  target?: string
  fullPage?: boolean
  captureActiveTab?: boolean
  framePath?: ProtoRpaElementSelectorPathSegment[]
  shadowPath?: ProtoRpaElementSelectorPathSegment[]
}

export type ProtoRpaDesignerRecorderResult = {
  active: boolean
  events: ProtoRpaDesignerRecorderEvent[]
}

export type ProtoRpaDesignerRunStatus = 'running' | 'success' | 'failed' | 'cancelled' | 'paused'

export type ProtoRpaDesignerInteractiveRunMode = 'workflow' | 'from-node' | 'single-node'
export type ProtoRpaDesignerRunMode = ProtoRpaDesignerInteractiveRunMode | 'designer-plan' | 'rpa-task'

export type ProtoRpaDesignerStepStatus = 'success' | 'failed' | 'skipped' | 'paused' | 'cancelled' | 'running'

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
  errorCode?: string
  pageUrl?: string
}

export type ProtoRpaDesignerRunResult = {
  runId: string
  workflowId?: string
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
  warnings?: string[]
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

export type ProtoRpaDesignerRunHistoryItem = {
  runId: string
  workflowId: string
  runMode: ProtoRpaDesignerRunMode
  startNodeId: string
  profileId: string
  targetUrl: string
  status: ProtoRpaDesignerRunStatus
  startedAt: string
  endedAt: string
  durationMs: number
  error?: string
  stepCount: number
  createdAt: string
}

export type ProtoRpaDesignerRunHistoryFilter = {
  status?: ProtoRpaDesignerRunStatus | 'all' | ''
  keyword?: string
  before?: string
  limit?: number
}

export type ProtoRpaDesignerRunPruneFilter = {
  keep?: number
  status?: ProtoRpaDesignerRunStatus | 'all' | ''
  before?: string
  keyword?: string
}

export type ProtoRpaDesignerStorageSnapshot = {
  workflowId: string
  storage: Record<string, unknown>
  updatedRunId: string
  updatedAt: string
}

export type ProtoRpaDesignerStorageVersionItem = {
  versionId: string
  workflowId: string
  source: string
  sourceId: string
  storageSize: number
  createdAt: string
}

export type ProtoRpaDesignerStorageVersionPruneFilter = {
  keep?: number
  source?: string
  before?: string
}

export type ProtoRpaDesignerSettings = {
  workflowId: string
  settings: Record<string, unknown>
  updatedAt: string
}

export type ProtoRpaDesignerEmailAccountTestResult = {
  ok: boolean
  email: string
  method: string
  message: string
  checkedAt: string
}

export type ProtoRpaDesignerEmailServiceTestResult = {
  ok: boolean
  email: string
  sessionId: string
  method: string
  message: string
  checkedAt: string
  domains?: string[]
}

export type ProtoRpaDesignerPackage = {
  packageId: string
  workflowId: string
  name: string
  description: string
  packageType: string
  definitionJson: string
  nodeCount: number
  edgeCount: number
  createdAt: string
  updatedAt: string
}

export type ProtoRpaDesignerPackageInput = {
  packageId?: string
  workflowId: string
  name: string
  description?: string
  packageType?: string
  definitionJson: string
}

export type ProtoRpaDesignerPlan = {
  planId: string
  workflowId: string
  name: string
  description: string
  planStatus: string
  triggerType: string
  trigger: Record<string, unknown>
  triggerJson: string
  previewText: string
  createdAt: string
  updatedAt: string
}

export type ProtoRpaDesignerPlanInput = {
  planId?: string
  workflowId: string
  name: string
  description?: string
  planStatus?: string
  triggerType?: string
  trigger?: Record<string, unknown>
}

export type ProtoRpaDesignerPlanRunNowResult = {
  plan: ProtoRpaDesignerPlan
  state: ProtoRpaSchedulerTargetState
}

export type ProtoRpaDesignerWorkflowVersionStatus = 'draft' | 'published' | 'restored'

export type ProtoRpaDesignerWorkflowVersionItem = {
  versionId: string
  workflowId: string
  versionNo: number
  name: string
  remark: string
  status: ProtoRpaDesignerWorkflowVersionStatus
  definitionJson: string
  sourceVersionId: string
  nodeCount: number
  edgeCount: number
  definitionSize: number
  createdAt: string
}

export type ProtoRpaDesignerWorkflowVersionInput = {
  workflowId: string
  name?: string
  remark?: string
  status?: ProtoRpaDesignerWorkflowVersionStatus
  definitionJson: string
  sourceVersionId?: string
}

export type ProtoRpaDesignerWorkflowSnapshot = {
  workflowId: string
  name: string
  remark: string
  definitionJson: string
  createdAt: string
  updatedAt: string
  revision: number
}

export type ProtoRpaDesignerWorkflowVersionRestoreResult = {
  workflow: ProtoRpaDesignerWorkflowSnapshot | null
  version: ProtoRpaDesignerWorkflowVersionItem | null
}

export type ProtoRpaDesignerPathChoice = {
  cancelled: boolean
  path: string
}

export type ProtoRpaDesignerNotification = {
  title: string
  message: string
  iconUrl: string
  imageUrl: string
  createdAt: string
  workflowId?: string
  runId?: string
}

export type ProtoRpaDesignerDynamicCapturePreview = Record<string, unknown> & {
  ok?: boolean
  error?: string
  pageUrl?: string
  title?: string
  scannedAt?: string
  groups?: Array<Record<string, unknown>>
  fields?: Array<Record<string, unknown>>
  waitTarget?: Record<string, unknown>
  summary?: Record<string, unknown>
  warnings?: string[]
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

export async function chooseRpaDesignerExportDirectory(): Promise<ProtoRpaDesignerPathChoice> {
  const payload = await rpaDesignerProtoClient.request(METHOD_RPA_DESIGNER_EXPORT_DIRECTORY_CHOOSE, new Uint8Array())
  const parsed = parseDesignerJsonResponse<Partial<ProtoRpaDesignerPathChoice>>(payload, {})
  return {
    cancelled: Boolean(parsed.cancelled),
    path: typeof parsed.path === 'string' ? parsed.path : '',
  }
}

export async function previewRpaDesignerDynamicCapture(profileId: string, dynamicCaptureJson: string): Promise<ProtoRpaDesignerDynamicCapturePreview> {
  const payload = await rpaDesignerProtoClient.request(
    METHOD_RPA_DESIGNER_DYNAMIC_CAPTURE_PREVIEW,
    encodeRpaDesignerProfileRequest({ profileId, selectorContext: dynamicCaptureJson }),
    30000,
  )
  return parseDesignerJsonResponse<ProtoRpaDesignerDynamicCapturePreview>(payload, { ok: false, error: '动态采集预览结果为空' })
}

export type RpaTextSplitPreview = { items: string[]; count: number; truncated: boolean }

export async function previewRpaDesignerTextSplit(config: Record<string, unknown>): Promise<RpaTextSplitPreview> {
  const payload = await rpaDesignerProtoClient.request(
    METHOD_RPA_DESIGNER_TEXT_SPLIT_PREVIEW,
    encodeStringField(1, JSON.stringify(config)),
    10000,
  )
  return parseDesignerJsonResponse<RpaTextSplitPreview>(payload, { items: [], count: 0, truncated: false })
}

export async function runRpaDesignerWorkflow(input: ProtoRpaDesignerRunInput): Promise<ProtoRpaDesignerRunResult> {
  const payload = await rpaDesignerProtoClient.request(
    METHOD_RPA_DESIGNER_RUN,
    encodeRpaDesignerRunRequest(input),
    1810000,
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

export async function listRpaDesignerRunHistory(workflowId: string, options: number | ProtoRpaDesignerRunHistoryFilter = 20): Promise<ProtoRpaDesignerRunHistoryItem[]> {
  const filter: ProtoRpaDesignerRunHistoryFilter = typeof options === 'number' ? { limit: options } : options
  const payload = await rpaDesignerProtoClient.request(
    METHOD_RPA_DESIGNER_RUN_HISTORY_LIST,
    encodeRpaDesignerRunHistoryListRequest({
      workflowId,
      limit: filter.limit || 20,
      status: filter.status && filter.status !== 'all' ? filter.status : '',
      keyword: filter.keyword || '',
      before: filter.before || '',
    }),
  )
  const parsed = parseDesignerJsonResponse<{ runs?: Partial<ProtoRpaDesignerRunHistoryItem>[] }>(payload, { runs: [] })
  return Array.isArray(parsed.runs) ? parsed.runs.map(normalizeDesignerRunHistoryItem) : []
}

export async function getRpaDesignerRunHistory(runId: string): Promise<ProtoRpaDesignerRunResult | null> {
  const payload = await rpaDesignerProtoClient.request(
    METHOD_RPA_DESIGNER_RUN_HISTORY_GET,
    encodeRpaDesignerRunHistoryGetRequest({ runId }),
  )
  const parsed = parseDesignerJsonResponse<Partial<ProtoRpaDesignerRunResult> | null>(payload, null)
  return parsed ? normalizeDesignerRunResult(parsed) : null
}

export async function pruneRpaDesignerRunHistory(workflowId: string, filter: number | ProtoRpaDesignerRunPruneFilter = 50): Promise<number> {
  const normalizedFilter = typeof filter === 'number' ? { keep: filter } : filter
  const payload = await rpaDesignerProtoClient.request(
    METHOD_RPA_DESIGNER_RUN_HISTORY_PRUNE,
    encodeRpaDesignerRunHistoryPruneRequest({ workflowId, keep: normalizedFilter.keep ?? 50, status: normalizedFilter.status || '', before: normalizedFilter.before || '', keyword: normalizedFilter.keyword || '' }),
  )
  const parsed = parseDesignerJsonResponse<{ deleted?: number }>(payload, { deleted: 0 })
  return Number(parsed.deleted || 0)
}

export async function getRpaDesignerStorageSnapshot(workflowId: string): Promise<ProtoRpaDesignerStorageSnapshot> {
  const payload = await rpaDesignerProtoClient.request(
    METHOD_RPA_DESIGNER_STORAGE_SNAPSHOT_GET,
    encodeRpaDesignerStorageSnapshotGetRequest({ workflowId }),
  )
  return normalizeDesignerStorageSnapshot(parseDesignerJsonResponse<Partial<ProtoRpaDesignerStorageSnapshot>>(payload, {}))
}

export async function saveRpaDesignerStorageSnapshot(workflowId: string, storage: Record<string, unknown>, source = 'manual'): Promise<ProtoRpaDesignerStorageSnapshot> {
  const payload = await rpaDesignerProtoClient.request(
    METHOD_RPA_DESIGNER_STORAGE_SNAPSHOT_SAVE,
    encodeRpaDesignerStorageSnapshotSaveRequest({ workflowId, storageJson: JSON.stringify(storage || {}), source }),
  )
  return normalizeDesignerStorageSnapshot(parseDesignerJsonResponse<Partial<ProtoRpaDesignerStorageSnapshot>>(payload, {}))
}

export async function listRpaDesignerStorageVersions(workflowId: string, limit = 20): Promise<ProtoRpaDesignerStorageVersionItem[]> {
  const payload = await rpaDesignerProtoClient.request(
    METHOD_RPA_DESIGNER_STORAGE_VERSION_LIST,
    encodeRpaDesignerStorageVersionListRequest({ workflowId, limit }),
  )
  const parsed = parseDesignerJsonResponse<{ versions?: Partial<ProtoRpaDesignerStorageVersionItem>[] }>(payload, { versions: [] })
  return Array.isArray(parsed.versions) ? parsed.versions.map(normalizeDesignerStorageVersionItem) : []
}

export async function restoreRpaDesignerStorageVersion(workflowId: string, versionId: string): Promise<ProtoRpaDesignerStorageSnapshot> {
  const payload = await rpaDesignerProtoClient.request(
    METHOD_RPA_DESIGNER_STORAGE_VERSION_RESTORE,
    encodeRpaDesignerStorageVersionRestoreRequest({ workflowId, versionId }),
  )
  return normalizeDesignerStorageSnapshot(parseDesignerJsonResponse<Partial<ProtoRpaDesignerStorageSnapshot>>(payload, {}))
}

export async function pruneRpaDesignerStorageVersions(workflowId: string, filter: number | ProtoRpaDesignerStorageVersionPruneFilter = 20): Promise<number> {
  const normalizedFilter = typeof filter === 'number' ? { keep: filter } : filter
  const payload = await rpaDesignerProtoClient.request(
    METHOD_RPA_DESIGNER_STORAGE_VERSION_PRUNE,
    encodeRpaDesignerStorageVersionPruneRequest({ workflowId, keep: normalizedFilter.keep ?? 20, source: normalizedFilter.source || '', before: normalizedFilter.before || '' }),
  )
  const parsed = parseDesignerJsonResponse<{ deleted?: number }>(payload, { deleted: 0 })
  return Number(parsed.deleted || 0)
}

export async function getRpaDesignerSettings(workflowId: string): Promise<ProtoRpaDesignerSettings> {
  const payload = await rpaDesignerProtoClient.request(
    METHOD_RPA_DESIGNER_SETTINGS_GET,
    encodeRpaDesignerSettingsGetRequest({ workflowId }),
  )
  return normalizeDesignerSettings(parseDesignerJsonResponse<Partial<ProtoRpaDesignerSettings>>(payload, {}))
}

export async function saveRpaDesignerSettings(workflowId: string, settings: Record<string, unknown>): Promise<ProtoRpaDesignerSettings> {
  const payload = await rpaDesignerProtoClient.request(
    METHOD_RPA_DESIGNER_SETTINGS_SAVE,
    encodeRpaDesignerSettingsSaveRequest({ workflowId, settingsJson: JSON.stringify(settings || {}) }),
  )
  return normalizeDesignerSettings(parseDesignerJsonResponse<Partial<ProtoRpaDesignerSettings>>(payload, {}))
}

export async function testRpaDesignerEmailAccount(account: Record<string, unknown>): Promise<ProtoRpaDesignerEmailAccountTestResult> {
  const payload = await rpaDesignerProtoClient.request(
    METHOD_RPA_DESIGNER_EMAIL_ACCOUNT_TEST,
    encodeRpaDesignerEmailAccountTestRequest({ accountJson: JSON.stringify(account || {}) }),
  )
  const parsed = parseDesignerJsonResponse<Partial<ProtoRpaDesignerEmailAccountTestResult>>(payload, {})
  return {
    ok: Boolean(parsed.ok),
    email: typeof parsed.email === 'string' ? parsed.email : '',
    method: typeof parsed.method === 'string' ? parsed.method : '',
    message: typeof parsed.message === 'string' ? parsed.message : '',
    checkedAt: typeof parsed.checkedAt === 'string' ? parsed.checkedAt : '',
  }
}

export async function testRpaDesignerEmailService(service: Record<string, unknown>): Promise<ProtoRpaDesignerEmailServiceTestResult> {
  const payload = await rpaDesignerProtoClient.request(
    METHOD_RPA_DESIGNER_EMAIL_SERVICE_TEST,
    encodeRpaDesignerEmailServiceTestRequest({ serviceJson: JSON.stringify(service || {}) }),
  )
  const parsed = parseDesignerJsonResponse<Partial<ProtoRpaDesignerEmailServiceTestResult>>(payload, {})
  return {
    ok: Boolean(parsed.ok),
    email: typeof parsed.email === 'string' ? parsed.email : '',
    sessionId: typeof parsed.sessionId === 'string' ? parsed.sessionId : '',
    method: typeof parsed.method === 'string' ? parsed.method : '',
    message: typeof parsed.message === 'string' ? parsed.message : '',
    checkedAt: typeof parsed.checkedAt === 'string' ? parsed.checkedAt : '',
    domains: Array.isArray(parsed.domains) ? parsed.domains.filter((item): item is string => typeof item === 'string') : [],
  }
}

export type ProtoRpaDesignerEmailReadiness = {
  ready: boolean
  mode: string
  provider: string
  missing: string[]
  availableAccounts: number
  summary: string
}

export type ProtoRpaDesignerAIAgentRun = {
  runId: string
  workflowId: string
  nodeId: string
  kind: string
  objective: string
  status: string
  stopReason: string
  summary: string
  stepCount: number
  maxSteps: number
  durationMs: number
  startedAt: string
  endedAt: string
  createdAt: string
}

export type ProtoRpaDesignerAIAgentStep = {
  runId: string
  stepIndex: number
  tool: string
  ok: boolean
  summary: string
  error: string
  durationMs: number
  result: Record<string, unknown>
  createdAt: string
}

function normalizeDesignerAIAgentRun(value: Partial<ProtoRpaDesignerAIAgentRun>): ProtoRpaDesignerAIAgentRun {
  return {
    runId: typeof value.runId === 'string' ? value.runId : '',
    workflowId: typeof value.workflowId === 'string' ? value.workflowId : '',
    nodeId: typeof value.nodeId === 'string' ? value.nodeId : '',
    kind: typeof value.kind === 'string' ? value.kind : '',
    objective: typeof value.objective === 'string' ? value.objective : '',
    status: typeof value.status === 'string' ? value.status : '',
    stopReason: typeof value.stopReason === 'string' ? value.stopReason : '',
    summary: typeof value.summary === 'string' ? value.summary : '',
    stepCount: typeof value.stepCount === 'number' ? value.stepCount : 0,
    maxSteps: typeof value.maxSteps === 'number' ? value.maxSteps : 0,
    durationMs: typeof value.durationMs === 'number' ? value.durationMs : 0,
    startedAt: typeof value.startedAt === 'string' ? value.startedAt : '',
    endedAt: typeof value.endedAt === 'string' ? value.endedAt : '',
    createdAt: typeof value.createdAt === 'string' ? value.createdAt : '',
  }
}

export async function listRpaDesignerAIAgentRuns(workflowId: string, limit = 50): Promise<ProtoRpaDesignerAIAgentRun[]> {
  const payload = await rpaDesignerProtoClient.request(
    METHOD_RPA_DESIGNER_AI_AGENT_RUNS_LIST,
    encodeRpaDesignerAIAgentRunsListRequest({ workflowId, limit }),
  )
  const parsed = parseDesignerJsonResponse<{ runs?: Partial<ProtoRpaDesignerAIAgentRun>[] }>(payload, { runs: [] })
  return Array.isArray(parsed.runs) ? parsed.runs.map(normalizeDesignerAIAgentRun) : []
}

export async function getRpaDesignerAIAgentRunDetail(workflowId: string, runId: string): Promise<{ run: ProtoRpaDesignerAIAgentRun; steps: ProtoRpaDesignerAIAgentStep[] }> {
  const payload = await rpaDesignerProtoClient.request(
    METHOD_RPA_DESIGNER_AI_AGENT_RUN_DETAIL,
	encodeRpaDesignerAIAgentRunDetailRequest({ runId, workflowId }),
  )
  const parsed = parseDesignerJsonResponse<{
    run?: Partial<ProtoRpaDesignerAIAgentRun>
    steps?: Array<Partial<ProtoRpaDesignerAIAgentStep> & { ok?: boolean }>
  }>(payload, {})
  const steps = Array.isArray(parsed.steps)
    ? parsed.steps.map(step => ({
        runId: typeof step.runId === 'string' ? step.runId : '',
        stepIndex: typeof step.stepIndex === 'number' ? step.stepIndex : 0,
        tool: typeof step.tool === 'string' ? step.tool : '',
        ok: Boolean(step.ok),
        summary: typeof step.summary === 'string' ? step.summary : '',
        error: typeof step.error === 'string' ? step.error : '',
        durationMs: typeof step.durationMs === 'number' ? step.durationMs : 0,
        result: (step.result && typeof step.result === 'object' ? step.result : {}) as Record<string, unknown>,
        createdAt: typeof step.createdAt === 'string' ? step.createdAt : '',
      }))
    : []
  return { run: normalizeDesignerAIAgentRun(parsed.run || {}), steps }
}

export type ProtoRpaDesignerAIAgentSolidifyNode = {
  id: string
  type: string
  label: string
  x: number
  y: number
  config: Record<string, unknown>
}

export type ProtoRpaDesignerAIAgentSolidifyEdge = {
  id: string
  source: string
  target: string
  edgeType: string
}

export type ProtoRpaDesignerAIAgentSolidifyResult = {
  nodes: ProtoRpaDesignerAIAgentSolidifyNode[]
  edges: ProtoRpaDesignerAIAgentSolidifyEdge[]
  count: number
}

export async function solidifyRpaDesignerAIAgentTrace(input: { runId: string; workflowId: string; afterNodeId?: string; x?: number; y?: number }): Promise<ProtoRpaDesignerAIAgentSolidifyResult> {
  const payload = await rpaDesignerProtoClient.request(
    METHOD_RPA_DESIGNER_AI_AGENT_SOLIDIFY_TRACE,
	  encodeRpaDesignerAIAgentSolidifyTraceRequest({
	    runId: input.runId,
	    workflowId: input.workflowId,
      afterNodeId: input.afterNodeId || '',
      x: input.x ?? 0,
      y: input.y ?? 0,
    }),
  )
  const parsed = parseDesignerJsonResponse<Partial<ProtoRpaDesignerAIAgentSolidifyResult>>(payload, {})
  const nodes = Array.isArray(parsed.nodes)
    ? parsed.nodes.map(node => ({
        id: typeof node.id === 'string' ? node.id : '',
        type: typeof node.type === 'string' ? node.type : '',
        label: typeof node.label === 'string' ? node.label : '',
        x: typeof node.x === 'number' ? node.x : 0,
        y: typeof node.y === 'number' ? node.y : 0,
        config: (node.config && typeof node.config === 'object' ? node.config : {}) as Record<string, unknown>,
      }))
    : []
  const edges = Array.isArray(parsed.edges)
    ? parsed.edges.map(edge => ({
        id: typeof edge.id === 'string' ? edge.id : '',
        source: typeof edge.source === 'string' ? edge.source : '',
        target: typeof edge.target === 'string' ? edge.target : '',
        edgeType: typeof edge.edgeType === 'string' ? edge.edgeType : 'normal',
      }))
    : []
  return { nodes, edges, count: typeof parsed.count === 'number' ? parsed.count : nodes.length }
}

export async function getRpaDesignerEmailReadiness(workflowId: string, nodeConfig: Record<string, unknown>): Promise<ProtoRpaDesignerEmailReadiness> {
  const payload = await rpaDesignerProtoClient.request(
    METHOD_RPA_DESIGNER_EMAIL_READINESS,
    encodeRpaDesignerEmailReadinessRequest({ workflowId, nodeConfigJson: JSON.stringify(nodeConfig || {}) }),
  )
  const parsed = parseDesignerJsonResponse<Partial<ProtoRpaDesignerEmailReadiness>>(payload, {})
  return {
    ready: Boolean(parsed.ready),
    mode: typeof parsed.mode === 'string' ? parsed.mode : '',
    provider: typeof parsed.provider === 'string' ? parsed.provider : '',
    missing: Array.isArray(parsed.missing) ? parsed.missing.filter((item): item is string => typeof item === 'string') : [],
    availableAccounts: typeof parsed.availableAccounts === 'number' ? parsed.availableAccounts : 0,
    summary: typeof parsed.summary === 'string' ? parsed.summary : '',
  }
}

export async function listRpaDesignerPackages(workflowId: string): Promise<ProtoRpaDesignerPackage[]> {
  const payload = await rpaDesignerProtoClient.request(
    METHOD_RPA_DESIGNER_PACKAGE_LIST,
    encodeRpaDesignerPackageListRequest({ workflowId }),
  )
  const parsed = parseDesignerJsonResponse<{ packages?: Partial<ProtoRpaDesignerPackage>[] }>(payload, { packages: [] })
  return Array.isArray(parsed.packages) ? parsed.packages.map(normalizeDesignerPackage) : []
}

export async function saveRpaDesignerPackage(input: ProtoRpaDesignerPackageInput): Promise<ProtoRpaDesignerPackage> {
  const payload = await rpaDesignerProtoClient.request(
    METHOD_RPA_DESIGNER_PACKAGE_SAVE,
    encodeRpaDesignerPackageSaveRequest(input),
  )
  return normalizeDesignerPackage(parseDesignerJsonResponse<Partial<ProtoRpaDesignerPackage>>(payload, {}))
}

export async function copyRpaDesignerPackage(packageId: string): Promise<ProtoRpaDesignerPackage> {
  const payload = await rpaDesignerProtoClient.request(
    METHOD_RPA_DESIGNER_PACKAGE_COPY,
    encodeRpaDesignerPackageIdRequest({ packageId }),
  )
  return normalizeDesignerPackage(parseDesignerJsonResponse<Partial<ProtoRpaDesignerPackage>>(payload, {}))
}

export async function deleteRpaDesignerPackage(packageId: string): Promise<boolean> {
  const payload = await rpaDesignerProtoClient.request(
    METHOD_RPA_DESIGNER_PACKAGE_DELETE,
    encodeRpaDesignerPackageIdRequest({ packageId }),
  )
  return decodeBrowserActionResponse(payload).ok
}

export async function listRpaDesignerPlans(workflowId: string): Promise<ProtoRpaDesignerPlan[]> {
  const payload = await rpaDesignerProtoClient.request(
    METHOD_RPA_DESIGNER_PLAN_LIST,
    encodeRpaDesignerPlanListRequest({ workflowId }),
  )
  const parsed = parseDesignerJsonResponse<{ plans?: Partial<ProtoRpaDesignerPlan>[] }>(payload, { plans: [] })
  return Array.isArray(parsed.plans) ? parsed.plans.map(normalizeDesignerPlan) : []
}

export async function saveRpaDesignerPlan(input: ProtoRpaDesignerPlanInput): Promise<ProtoRpaDesignerPlan> {
  const payload = await rpaDesignerProtoClient.request(
    METHOD_RPA_DESIGNER_PLAN_SAVE,
    encodeRpaDesignerPlanSaveRequest(input),
  )
  return normalizeDesignerPlan(parseDesignerJsonResponse<Partial<ProtoRpaDesignerPlan>>(payload, {}))
}

export async function copyRpaDesignerPlan(planId: string): Promise<ProtoRpaDesignerPlan> {
  const payload = await rpaDesignerProtoClient.request(
    METHOD_RPA_DESIGNER_PLAN_COPY,
    encodeRpaDesignerPlanIdRequest({ planId }),
  )
  return normalizeDesignerPlan(parseDesignerJsonResponse<Partial<ProtoRpaDesignerPlan>>(payload, {}))
}

export async function deleteRpaDesignerPlan(planId: string): Promise<boolean> {
  const payload = await rpaDesignerProtoClient.request(
    METHOD_RPA_DESIGNER_PLAN_DELETE,
    encodeRpaDesignerPlanIdRequest({ planId }),
  )
  return decodeBrowserActionResponse(payload).ok
}

export async function runRpaDesignerPlanNow(planId: string): Promise<ProtoRpaDesignerPlanRunNowResult> {
  const payload = await rpaDesignerProtoClient.request(
    METHOD_RPA_DESIGNER_PLAN_RUN_NOW,
    encodeRpaDesignerPlanIdRequest({ planId }),
    1810000,
  )
  const parsed = parseDesignerJsonResponse<Partial<ProtoRpaDesignerPlanRunNowResult>>(payload, {})
  return {
    plan: normalizeDesignerPlan(parsed.plan || {}),
    state: normalizeSchedulerTargetState(parsed.state || {}),
  }
}

export async function listRpaDesignerWorkflowVersions(workflowId: string, limit = 20): Promise<ProtoRpaDesignerWorkflowVersionItem[]> {
  const payload = await rpaDesignerProtoClient.request(
    METHOD_RPA_DESIGNER_WORKFLOW_VERSION_LIST,
    encodeRpaDesignerWorkflowVersionListRequest({ workflowId, limit }),
  )
  const parsed = parseDesignerJsonResponse<{ versions?: Partial<ProtoRpaDesignerWorkflowVersionItem>[] }>(payload, { versions: [] })
  return Array.isArray(parsed.versions) ? parsed.versions.map(normalizeDesignerWorkflowVersion) : []
}

export async function saveRpaDesignerWorkflowVersion(input: ProtoRpaDesignerWorkflowVersionInput): Promise<ProtoRpaDesignerWorkflowVersionItem> {
  const payload = await rpaDesignerProtoClient.request(
    METHOD_RPA_DESIGNER_WORKFLOW_VERSION_SAVE,
    encodeRpaDesignerWorkflowVersionSaveRequest(input),
  )
  return normalizeDesignerWorkflowVersion(parseDesignerJsonResponse<Partial<ProtoRpaDesignerWorkflowVersionItem>>(payload, {}))
}

export async function restoreRpaDesignerWorkflowVersion(workflowId: string, versionId: string): Promise<ProtoRpaDesignerWorkflowVersionRestoreResult> {
  const payload = await rpaDesignerProtoClient.request(
    METHOD_RPA_DESIGNER_WORKFLOW_VERSION_RESTORE,
    encodeRpaDesignerWorkflowVersionRestoreRequest({ workflowId, versionId }),
  )
  const parsed = parseDesignerJsonResponse<{
    workflow?: Partial<ProtoRpaDesignerWorkflowSnapshot>
    version?: Partial<ProtoRpaDesignerWorkflowVersionItem>
  }>(payload, {})
  return {
    workflow: parsed.workflow ? normalizeDesignerWorkflowSnapshot(parsed.workflow) : null,
    version: parsed.version ? normalizeDesignerWorkflowVersion(parsed.version) : null,
  }
}

export async function deleteRpaDesignerWorkflowVersion(versionId: string): Promise<boolean> {
  const payload = await rpaDesignerProtoClient.request(
    METHOD_RPA_DESIGNER_WORKFLOW_VERSION_DELETE,
    encodeRpaDesignerWorkflowVersionIdRequest({ versionId }),
  )
  return decodeBrowserActionResponse(payload).ok
}

export function onRpaDesignerRunEvent(callback: (event: ProtoRpaDesignerRunEvent) => void): () => void {
  return rpaDesignerProtoClient.onEvent('rpa:designer:run-event', event => callback(decodeRpaDesignerRunEvent(event.payload)))
}

export type ProtoRpaDesignerParameterPromptField = {
  name: string
  label: string
  defaultValue: string
}

export type ProtoRpaDesignerParameterPrompt = {
  runId: string
  promptId: string
  timeoutMs: number
  fields: ProtoRpaDesignerParameterPromptField[]
}

export function onRpaDesignerParameterPrompt(callback: (prompt: ProtoRpaDesignerParameterPrompt) => void): () => void {
  return rpaDesignerProtoClient.onEvent('rpa:designer:parameter-prompt', event => {
    type rawPromptField = { name?: unknown; label?: unknown; default?: unknown }
    type rawPrompt = { runId?: unknown; promptId?: unknown; timeoutMs?: unknown; fields?: rawPromptField[] }
    const parsed = parseDesignerJsonResponse<rawPrompt>(event.payload, {})
    const fields = Array.isArray(parsed.fields)
      ? parsed.fields
        .filter(field => field && typeof field.name === 'string' && field.name.length > 0)
        .map(field => ({
          name: String(field.name),
          label: typeof field.label === 'string' && field.label.length > 0 ? field.label : String(field.name),
          defaultValue: typeof field.default === 'string' ? field.default : field.default == null ? '' : String(field.default),
        }))
      : []
    callback({
      runId: typeof parsed.runId === 'string' ? parsed.runId : '',
      promptId: typeof parsed.promptId === 'string' ? parsed.promptId : '',
      timeoutMs: typeof parsed.timeoutMs === 'number' ? parsed.timeoutMs : 60000,
      fields,
    })
  })
}

export function onRpaDesignerNotificationEvent(callback: (notification: ProtoRpaDesignerNotification) => void): () => void {
  return rpaDesignerProtoClient.onEvent('rpa:designer:notification', event => {
    const parsed = parseDesignerJsonResponse<Partial<ProtoRpaDesignerNotification>>(event.payload, {})
    callback(normalizeDesignerNotification(parsed))
  })
}

export async function startRpaElementSelector(profileId: string, selectorMode = 'single', selectorContext = ''): Promise<ProtoRpaDesignerSessionInfo> {
  const payload = await rpaDesignerProtoClient.request(
    METHOD_RPA_DESIGNER_SELECTOR_START,
    encodeRpaDesignerProfileRequest({ profileId, selectorMode, selectorContext }),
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

export async function startRpaDesignerRecorder(profileId: string): Promise<ProtoRpaDesignerSessionInfo> {
  const payload = await rpaDesignerProtoClient.request(
    METHOD_RPA_DESIGNER_RECORDER_START,
    encodeRpaDesignerProfileRequest({ profileId }),
  )
  return decodeRpaDesignerSessionInfo(payload)
}

export async function getRpaDesignerRecorderResult(profileId: string): Promise<ProtoRpaDesignerRecorderResult> {
  const payload = await rpaDesignerProtoClient.request(
    METHOD_RPA_DESIGNER_RECORDER_RESULT_GET,
    encodeRpaDesignerProfileRequest({ profileId }),
  )
  return normalizeRpaDesignerRecorderResult(parseDesignerJsonResponse<Partial<ProtoRpaDesignerRecorderResult>>(payload, { active: false, events: [] }))
}

export async function stopRpaDesignerRecorder(profileId: string): Promise<ProtoRpaDesignerRecorderResult> {
  const payload = await rpaDesignerProtoClient.request(
    METHOD_RPA_DESIGNER_RECORDER_STOP,
    encodeRpaDesignerProfileRequest({ profileId }),
  )
  return normalizeRpaDesignerRecorderResult(parseDesignerJsonResponse<Partial<ProtoRpaDesignerRecorderResult>>(payload, { active: false, events: [] }))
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
  return concatBytes([
    encodeStringField(1, message.profileId),
    encodeStringField(2, message.selectorMode || ''),
    encodeStringField(3, message.selectorContext || ''),
  ])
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
    encodeStringField(9, message.trialPermitId || ''),
    encodeStringField(10, message.repairCheckpointId || ''),
    encodeStringField(11, message.repairCheckpointDigest || ''),
    encodeStringField(12, message.repairStateDigest || ''),
  ])
}

export function encodeRpaDesignerRunCancelRequest(message: { runId: string }): Uint8Array {
  return encodeStringField(1, message.runId)
}

export function encodeRpaDesignerParameterPromptResolveRequest(message: { runId: string; promptId: string; valuesJson: string }): Uint8Array {
  return concatBytes([
    encodeStringField(1, message.runId),
    encodeStringField(2, message.promptId),
    encodeStringField(3, message.valuesJson),
  ])
}

export async function resolveRpaDesignerParameterPrompt(input: { runId: string; promptId: string; values: Record<string, unknown> }): Promise<boolean> {
  const payload = await rpaDesignerProtoClient.request(
    METHOD_RPA_DESIGNER_PARAMETER_PROMPT_RESOLVE,
    encodeRpaDesignerParameterPromptResolveRequest({ runId: input.runId, promptId: input.promptId, valuesJson: JSON.stringify(input.values ?? {}) }),
  )
  return decodeBrowserActionResponse(payload).ok
}

export function encodeRpaDesignerRunHistoryListRequest(message: { workflowId: string; limit: number; status?: string; keyword?: string; before?: string }): Uint8Array {
  return concatBytes([
    encodeStringField(1, message.workflowId),
    encodeInt32Field(2, message.limit),
    encodeStringField(3, message.status || ''),
    encodeStringField(4, message.keyword || ''),
    encodeStringField(5, message.before || ''),
  ])
}

export function encodeRpaDesignerRunHistoryGetRequest(message: { runId: string }): Uint8Array {
  return encodeStringField(1, message.runId)
}

export function encodeRpaDesignerRunHistoryPruneRequest(message: { workflowId: string; keep: number; status?: string; before?: string; keyword?: string }): Uint8Array {
  return concatBytes([
    encodeStringField(1, message.workflowId),
    encodeInt32Field(2, message.keep),
    encodeStringField(3, message.status || ''),
    encodeStringField(4, message.before || ''),
    encodeStringField(5, message.keyword || ''),
  ])
}

export function encodeRpaDesignerStorageSnapshotGetRequest(message: { workflowId: string }): Uint8Array {
  return encodeStringField(1, message.workflowId)
}

export function encodeRpaDesignerStorageSnapshotSaveRequest(message: { workflowId: string; storageJson: string; source?: string }): Uint8Array {
  return concatBytes([
    encodeStringField(1, message.workflowId),
    encodeStringField(2, message.storageJson),
    encodeStringField(3, message.source || ''),
  ])
}

export function encodeRpaDesignerStorageVersionListRequest(message: { workflowId: string; limit: number }): Uint8Array {
  return concatBytes([
    encodeStringField(1, message.workflowId),
    encodeInt32Field(2, message.limit),
  ])
}

export function encodeRpaDesignerStorageVersionRestoreRequest(message: { workflowId: string; versionId: string }): Uint8Array {
  return concatBytes([
    encodeStringField(1, message.workflowId),
    encodeStringField(2, message.versionId),
  ])
}

export function encodeRpaDesignerStorageVersionPruneRequest(message: { workflowId: string; keep: number; source?: string; before?: string }): Uint8Array {
  return concatBytes([
    encodeStringField(1, message.workflowId),
    encodeInt32Field(2, message.keep),
    encodeStringField(3, message.source || ''),
    encodeStringField(4, message.before || ''),
  ])
}

export function encodeRpaDesignerSettingsGetRequest(message: { workflowId: string }): Uint8Array {
  return encodeStringField(1, message.workflowId)
}

export function encodeRpaDesignerSettingsSaveRequest(message: { workflowId: string; settingsJson: string }): Uint8Array {
  return concatBytes([
    encodeStringField(1, message.workflowId),
    encodeStringField(2, message.settingsJson),
  ])
}

export function encodeRpaDesignerEmailAccountTestRequest(message: { accountJson: string }): Uint8Array {
  return encodeStringField(1, message.accountJson)
}

export function encodeRpaDesignerEmailServiceTestRequest(message: { serviceJson: string }): Uint8Array {
  return encodeStringField(1, message.serviceJson)
}

export function encodeRpaDesignerEmailReadinessRequest(message: { workflowId: string; nodeConfigJson: string }): Uint8Array {
  return concatBytes([
    encodeStringField(1, message.workflowId),
    encodeStringField(2, message.nodeConfigJson),
  ])
}

export function encodeRpaDesignerAIAgentRunsListRequest(message: { workflowId: string; limit: number }): Uint8Array {
  return concatBytes([
    encodeStringField(1, message.workflowId),
    encodeInt32Field(2, Math.trunc(message.limit) || 0),
  ])
}

export function encodeRpaDesignerAIAgentRunDetailRequest(message: { runId: string; workflowId: string }): Uint8Array {
	return concatBytes([encodeStringField(1, message.runId), encodeStringField(2, message.workflowId)])
}

export type ProtoRpaDesignerAIFailureChain = {
  runId: string
  workflowId: string
  nodeId: string
  nodeType: string
  classification: string
  bundle: Record<string, unknown>
  outcome: string
  summary: string
  createdAt: string
}

export async function listRpaDesignerAIFailureChains(workflowId: string, limit = 50): Promise<ProtoRpaDesignerAIFailureChain[]> {
  const payload = await rpaDesignerProtoClient.request(
    METHOD_RPA_DESIGNER_AI_FAILURE_CHAINS_LIST,
    encodeRpaDesignerAIFailureChainsListRequest({ workflowId, limit }),
  )
  const parsed = parseDesignerJsonResponse<{ chains?: Partial<ProtoRpaDesignerAIFailureChain>[] }>(payload, { chains: [] })
  return Array.isArray(parsed.chains)
    ? parsed.chains.map(chain => ({
        runId: typeof chain.runId === 'string' ? chain.runId : '',
        workflowId: typeof chain.workflowId === 'string' ? chain.workflowId : '',
        nodeId: typeof chain.nodeId === 'string' ? chain.nodeId : '',
        nodeType: typeof chain.nodeType === 'string' ? chain.nodeType : '',
        classification: typeof chain.classification === 'string' ? chain.classification : '',
        bundle: (chain.bundle && typeof chain.bundle === 'object' ? chain.bundle : {}) as Record<string, unknown>,
        outcome: typeof chain.outcome === 'string' ? chain.outcome : '',
        summary: typeof chain.summary === 'string' ? chain.summary : '',
        createdAt: typeof chain.createdAt === 'string' ? chain.createdAt : '',
      }))
    : []
}

export function encodeRpaDesignerAIFailureChainsListRequest(message: { workflowId: string; limit: number }): Uint8Array {
  return concatBytes([
    encodeStringField(1, message.workflowId),
    encodeInt32Field(2, Math.trunc(message.limit) || 0),
  ])
}

export async function controlRpaDesignerAIAgent(input: { runId: string; workflowId: string; nodeId: string; action: 'pause' | 'resume' | 'cancel' }): Promise<{ ok: boolean; action: string }> {
  const payload = await rpaDesignerProtoClient.request(
    METHOD_RPA_DESIGNER_AI_AGENT_CONTROL,
	encodeRpaDesignerAIAgentControlRequest({ runId: input.runId, workflowId: input.workflowId, nodeId: input.nodeId, action: input.action }),
  )
  const parsed = parseDesignerJsonResponse<Partial<{ ok: boolean; action: string }>>(payload, {})
  return { ok: Boolean(parsed.ok), action: typeof parsed.action === 'string' ? parsed.action : input.action }
}

export function encodeRpaDesignerAIAgentControlRequest(message: { runId: string; workflowId: string; nodeId: string; action: string }): Uint8Array {
  return concatBytes([
    encodeStringField(1, message.runId),
    encodeStringField(2, message.nodeId),
	  encodeStringField(3, message.action),
	  encodeStringField(4, message.workflowId),
  ])
}

export function encodeRpaDesignerAIAgentSolidifyTraceRequest(message: { runId: string; workflowId: string; afterNodeId: string; x: number; y: number }): Uint8Array {
  return concatBytes([
    encodeStringField(1, message.runId),
    encodeStringField(2, message.afterNodeId),
    encodeStringField(3, String(message.x ?? 0)),
	  encodeStringField(4, String(message.y ?? 0)),
	  encodeStringField(5, message.workflowId),
  ])
}

export function encodeRpaDesignerPackageListRequest(message: { workflowId: string }): Uint8Array {
  return encodeStringField(1, message.workflowId)
}

export function encodeRpaDesignerPackageSaveRequest(message: ProtoRpaDesignerPackageInput): Uint8Array {
  return concatBytes([
    encodeStringField(1, message.packageId || ''),
    encodeStringField(2, message.workflowId),
    encodeStringField(3, message.name),
    encodeStringField(4, message.description || ''),
    encodeStringField(5, message.packageType || 'workflow-fragment'),
    encodeStringField(6, message.definitionJson),
  ])
}

export function encodeRpaDesignerPackageIdRequest(message: { packageId: string }): Uint8Array {
  return encodeStringField(1, message.packageId)
}

export function encodeRpaDesignerPlanListRequest(message: { workflowId: string }): Uint8Array {
  return encodeStringField(1, message.workflowId)
}

export function encodeRpaDesignerPlanSaveRequest(message: ProtoRpaDesignerPlanInput): Uint8Array {
  return concatBytes([
    encodeStringField(1, message.planId || ''),
    encodeStringField(2, message.workflowId),
    encodeStringField(3, message.name),
    encodeStringField(4, message.description || ''),
    encodeStringField(5, message.planStatus || 'draft'),
    encodeStringField(6, message.triggerType || 'interval'),
    encodeStringField(7, JSON.stringify(message.trigger || {})),
  ])
}

export function encodeRpaDesignerPlanIdRequest(message: { planId: string }): Uint8Array {
  return encodeStringField(1, message.planId)
}

export function encodeRpaDesignerWorkflowVersionListRequest(message: { workflowId: string; limit: number }): Uint8Array {
  return concatBytes([
    encodeStringField(1, message.workflowId),
    encodeInt32Field(2, message.limit),
  ])
}

export function encodeRpaDesignerWorkflowVersionSaveRequest(message: ProtoRpaDesignerWorkflowVersionInput): Uint8Array {
  return concatBytes([
    encodeStringField(1, message.workflowId),
    encodeStringField(2, message.name || ''),
    encodeStringField(3, message.remark || ''),
    encodeStringField(4, message.status || 'draft'),
    encodeStringField(5, message.definitionJson),
    encodeStringField(6, message.sourceVersionId || ''),
  ])
}

export function encodeRpaDesignerWorkflowVersionRestoreRequest(message: { workflowId: string; versionId: string }): Uint8Array {
  return concatBytes([
    encodeStringField(1, message.workflowId),
    encodeStringField(2, message.versionId),
  ])
}

export function encodeRpaDesignerWorkflowVersionIdRequest(message: { versionId: string }): Uint8Array {
  return encodeStringField(1, message.versionId)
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
    recorderActive: false,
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
        case 9:
          result.recorderActive = value !== 0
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
    targetId: '',
    targetUrl: '',
    targetTitle: '',
    targetType: '',
    coordinateSpace: '',
    boundingRect: {},
    selectorCandidates: [],
    framePath: [],
    shadowPath: [],
    selectorAction: {},
    stabilityScore: 0,
    listData: {},
    userPickToken: '',
    userPickExpiresAt: '',
    safeCandidateIds: [],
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
        case 12:
          result.framePath = parseSelectorPathSegments(text)
          break
        case 13:
          result.shadowPath = parseSelectorPathSegments(text)
          break
        case 14:
          result.selectorAction = parseJsonRecord(text)
          break
        case 16:
          result.targetId = text
          break
        case 17:
          result.targetUrl = text
          break
        case 18:
          result.targetTitle = text
          break
        case 19:
          result.targetType = text
          break
        case 20:
          result.coordinateSpace = text
          break
        case 21:
          result.listData = parseJsonRecord(text)
          break
        case 22:
          result.userPickToken = text
          break
        case 23:
          result.userPickExpiresAt = text
          break
        case 24:
          result.safeCandidateIds?.push(text)
          break
      }
    }

    if (field.fieldNumber === 15 && field.wireType === WireType.Varint) {
      result.stabilityScore = Number(decodeVarintField(field.value))
    }
  }

  result.selectorCandidates = result.selectorCandidates.map((candidate, index) => ({
    ...candidate,
    candidateId: result.safeCandidateIds?.[index] || '',
  }))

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
    workflowId: '',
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
    workflowId: typeof value.workflowId === 'string' ? value.workflowId : '',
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
    warnings: Array.isArray(value.warnings) ? value.warnings.filter((item): item is string => typeof item === 'string') : [],
  }
}

function normalizeDesignerRunHistoryItem(value: Partial<ProtoRpaDesignerRunHistoryItem>): ProtoRpaDesignerRunHistoryItem {
  return {
    runId: typeof value.runId === 'string' ? value.runId : '',
    workflowId: typeof value.workflowId === 'string' ? value.workflowId : '',
    runMode: normalizeDesignerRunMode(value.runMode),
    startNodeId: typeof value.startNodeId === 'string' ? value.startNodeId : '',
    profileId: typeof value.profileId === 'string' ? value.profileId : '',
    targetUrl: typeof value.targetUrl === 'string' ? value.targetUrl : '',
    status: normalizeDesignerRunStatus(value.status),
    startedAt: typeof value.startedAt === 'string' ? value.startedAt : '',
    endedAt: typeof value.endedAt === 'string' ? value.endedAt : '',
    durationMs: Number(value.durationMs || 0),
    error: typeof value.error === 'string' ? value.error : '',
    stepCount: Number(value.stepCount || 0),
    createdAt: typeof value.createdAt === 'string' ? value.createdAt : '',
  }
}

function normalizeDesignerStorageSnapshot(value: Partial<ProtoRpaDesignerStorageSnapshot>): ProtoRpaDesignerStorageSnapshot {
  return {
    workflowId: typeof value.workflowId === 'string' ? value.workflowId : '',
    storage: value.storage && typeof value.storage === 'object' && !Array.isArray(value.storage) ? value.storage : {},
    updatedRunId: typeof value.updatedRunId === 'string' ? value.updatedRunId : '',
    updatedAt: typeof value.updatedAt === 'string' ? value.updatedAt : '',
  }
}

function normalizeDesignerStorageVersionItem(value: Partial<ProtoRpaDesignerStorageVersionItem>): ProtoRpaDesignerStorageVersionItem {
  return {
    versionId: typeof value.versionId === 'string' ? value.versionId : '',
    workflowId: typeof value.workflowId === 'string' ? value.workflowId : '',
    source: typeof value.source === 'string' ? value.source : '',
    sourceId: typeof value.sourceId === 'string' ? value.sourceId : '',
    storageSize: Number(value.storageSize || 0),
    createdAt: typeof value.createdAt === 'string' ? value.createdAt : '',
  }
}

function normalizeDesignerSettings(value: Partial<ProtoRpaDesignerSettings>): ProtoRpaDesignerSettings {
  return {
    workflowId: typeof value.workflowId === 'string' ? value.workflowId : '',
    settings: value.settings && typeof value.settings === 'object' && !Array.isArray(value.settings) ? value.settings : {},
    updatedAt: typeof value.updatedAt === 'string' ? value.updatedAt : '',
  }
}

function normalizeDesignerPackage(value: Partial<ProtoRpaDesignerPackage>): ProtoRpaDesignerPackage {
  return {
    packageId: typeof value.packageId === 'string' ? value.packageId : '',
    workflowId: typeof value.workflowId === 'string' ? value.workflowId : '',
    name: typeof value.name === 'string' ? value.name : '',
    description: typeof value.description === 'string' ? value.description : '',
    packageType: typeof value.packageType === 'string' ? value.packageType : 'workflow-fragment',
    definitionJson: typeof value.definitionJson === 'string' ? value.definitionJson : '{}',
    nodeCount: Number(value.nodeCount || 0),
    edgeCount: Number(value.edgeCount || 0),
    createdAt: typeof value.createdAt === 'string' ? value.createdAt : '',
    updatedAt: typeof value.updatedAt === 'string' ? value.updatedAt : '',
  }
}

function normalizeDesignerPlan(value: Partial<ProtoRpaDesignerPlan>): ProtoRpaDesignerPlan {
  return {
    planId: typeof value.planId === 'string' ? value.planId : '',
    workflowId: typeof value.workflowId === 'string' ? value.workflowId : '',
    name: typeof value.name === 'string' ? value.name : '',
    description: typeof value.description === 'string' ? value.description : '',
    planStatus: typeof value.planStatus === 'string' ? value.planStatus : 'draft',
    triggerType: typeof value.triggerType === 'string' ? value.triggerType : 'interval',
    trigger: value.trigger && typeof value.trigger === 'object' && !Array.isArray(value.trigger) ? value.trigger : {},
    triggerJson: typeof value.triggerJson === 'string' ? value.triggerJson : '{}',
    previewText: typeof value.previewText === 'string' ? value.previewText : '',
    createdAt: typeof value.createdAt === 'string' ? value.createdAt : '',
    updatedAt: typeof value.updatedAt === 'string' ? value.updatedAt : '',
  }
}

function normalizeSchedulerTargetState(value: Partial<ProtoRpaSchedulerTargetState>): ProtoRpaSchedulerTargetState {
  return {
    targetType: typeof value.targetType === 'string' ? value.targetType : '',
    targetId: typeof value.targetId === 'string' ? value.targetId : '',
    nextRunAt: typeof value.nextRunAt === 'string' ? value.nextRunAt : '',
    running: Boolean(value.running),
    lastStartedAt: typeof value.lastStartedAt === 'string' ? value.lastStartedAt : '',
    lastFinishedAt: typeof value.lastFinishedAt === 'string' ? value.lastFinishedAt : '',
    lastError: typeof value.lastError === 'string' ? value.lastError : '',
    lastErrorAt: typeof value.lastErrorAt === 'string' ? value.lastErrorAt : '',
    retryCount: Number(value.retryCount || 0),
    lastRunId: typeof value.lastRunId === 'string' ? value.lastRunId : '',
    lastScheduleKey: typeof value.lastScheduleKey === 'string' ? value.lastScheduleKey : '',
    updatedAt: typeof value.updatedAt === 'string' ? value.updatedAt : '',
  }
}

function normalizeDesignerWorkflowVersion(value: Partial<ProtoRpaDesignerWorkflowVersionItem>): ProtoRpaDesignerWorkflowVersionItem {
  const status = value.status === 'published' || value.status === 'restored' ? value.status : 'draft'
  return {
    versionId: typeof value.versionId === 'string' ? value.versionId : '',
    workflowId: typeof value.workflowId === 'string' ? value.workflowId : '',
    versionNo: Number(value.versionNo || 0),
    name: typeof value.name === 'string' ? value.name : '',
    remark: typeof value.remark === 'string' ? value.remark : '',
    status,
    definitionJson: typeof value.definitionJson === 'string' ? value.definitionJson : '{}',
    sourceVersionId: typeof value.sourceVersionId === 'string' ? value.sourceVersionId : '',
    nodeCount: Number(value.nodeCount || 0),
    edgeCount: Number(value.edgeCount || 0),
    definitionSize: Number(value.definitionSize || 0),
    createdAt: typeof value.createdAt === 'string' ? value.createdAt : '',
  }
}

function normalizeDesignerWorkflowSnapshot(value: Partial<ProtoRpaDesignerWorkflowSnapshot>): ProtoRpaDesignerWorkflowSnapshot {
  return {
    workflowId: typeof value.workflowId === 'string' ? value.workflowId : '',
    name: typeof value.name === 'string' ? value.name : '',
    remark: typeof value.remark === 'string' ? value.remark : '',
    definitionJson: typeof value.definitionJson === 'string' ? value.definitionJson : '{}',
    createdAt: typeof value.createdAt === 'string' ? value.createdAt : '',
    updatedAt: typeof value.updatedAt === 'string' ? value.updatedAt : '',
    revision: typeof value.revision === 'number' ? value.revision : 0,
  }
}

function normalizeRpaDesignerRecorderResult(value: Partial<ProtoRpaDesignerRecorderResult>): ProtoRpaDesignerRecorderResult {
  const events = Array.isArray(value.events) ? value.events.map(normalizeRpaDesignerRecorderEvent).filter(event => event.type) : []
  return {
    active: Boolean(value.active),
    events,
  }
}

function normalizeRpaDesignerRecorderEvent(value: unknown): ProtoRpaDesignerRecorderEvent {
  const raw = value && typeof value === 'object' && !Array.isArray(value) ? value as Record<string, unknown> : {}
  return {
    id: typeof raw.id === 'string' ? raw.id : '',
    type: typeof raw.type === 'string' ? raw.type : '',
    timestamp: typeof raw.timestamp === 'string' ? raw.timestamp : '',
    url: typeof raw.url === 'string' ? raw.url : '',
    title: typeof raw.title === 'string' ? raw.title : '',
    targetId: typeof raw.targetId === 'string' ? raw.targetId : '',
    targetUrl: typeof raw.targetUrl === 'string' ? raw.targetUrl : '',
    targetTitle: typeof raw.targetTitle === 'string' ? raw.targetTitle : '',
    targetType: typeof raw.targetType === 'string' ? raw.targetType : '',
    coordinateSpace: typeof raw.coordinateSpace === 'string' ? raw.coordinateSpace : '',
    frameOffset: raw.frameOffset && typeof raw.frameOffset === 'object' && !Array.isArray(raw.frameOffset)
      ? raw.frameOffset as ProtoRpaElementSelectorPathSegment
      : {},
    attributes: normalizeRecorderAttributes(raw.attributes),
    boundingRect: normalizeRecorderRect(raw.boundingRect),
    selectorCandidates: normalizeRecorderSelectorCandidates(raw.selectorCandidates),
    selectorAction: raw.selectorAction && typeof raw.selectorAction === 'object' && !Array.isArray(raw.selectorAction)
      ? raw.selectorAction as Record<string, unknown>
      : {},
    tagName: typeof raw.tagName === 'string' ? raw.tagName : '',
    text: typeof raw.text === 'string' ? raw.text : '',
    selector: typeof raw.selector === 'string' ? raw.selector : '',
    cssSelector: typeof raw.cssSelector === 'string' ? raw.cssSelector : '',
    xpath: typeof raw.xpath === 'string' ? raw.xpath : '',
    findBy: typeof raw.findBy === 'string' ? raw.findBy : '',
    value: typeof raw.value === 'string' ? raw.value : '',
    valueMasked: Boolean(raw.valueMasked),
    inputType: typeof raw.inputType === 'string' ? raw.inputType : '',
    checked: typeof raw.checked === 'boolean' ? raw.checked : false,
    selectedIndex: raw.selectedIndex === undefined || raw.selectedIndex === null ? -1 : Number(raw.selectedIndex),
    scrollX: Number(raw.scrollX || 0),
    scrollY: Number(raw.scrollY || 0),
    key: typeof raw.key === 'string' ? raw.key : '',
    code: typeof raw.code === 'string' ? raw.code : '',
    rawKey: typeof raw.rawKey === 'string' ? raw.rawKey : '',
    location: Number(raw.location || 0),
    keyCode: Number(raw.keyCode || 0),
    ctrlKey: Boolean(raw.ctrlKey),
    altKey: Boolean(raw.altKey),
    shiftKey: Boolean(raw.shiftKey),
    metaKey: Boolean(raw.metaKey),
    href: typeof raw.href === 'string' ? raw.href : '',
    downloadName: typeof raw.downloadName === 'string' ? raw.downloadName : '',
    downloadGuid: typeof raw.downloadGuid === 'string' ? raw.downloadGuid : '',
    downloadSource: typeof raw.downloadSource === 'string' ? raw.downloadSource : '',
    downloadState: typeof raw.downloadState === 'string' ? raw.downloadState : '',
    receivedBytes: Number(raw.receivedBytes || 0),
    totalBytes: Number(raw.totalBytes || 0),
    completedAt: typeof raw.completedAt === 'string' ? raw.completedAt : '',
    target: typeof raw.target === 'string' ? raw.target : '',
    fullPage: Boolean(raw.fullPage),
    captureActiveTab: raw.captureActiveTab === undefined ? true : Boolean(raw.captureActiveTab),
    framePath: Array.isArray(raw.framePath)
      ? raw.framePath.map(item => item && typeof item === 'object' && !Array.isArray(item) ? item as ProtoRpaElementSelectorPathSegment : {}).filter(item => Object.keys(item).length > 0)
      : [],
    shadowPath: Array.isArray(raw.shadowPath)
      ? raw.shadowPath.map(item => item && typeof item === 'object' && !Array.isArray(item) ? item as ProtoRpaElementSelectorPathSegment : {}).filter(item => Object.keys(item).length > 0)
      : [],
  }
}

function normalizeRecorderAttributes(value: unknown): Record<string, string> {
  if (!value || typeof value !== 'object' || Array.isArray(value)) return {}
  return Object.fromEntries(Object.entries(value).map(([key, item]) => [key, typeof item === 'string' ? item : String(item ?? '')]))
}

function normalizeRecorderRect(value: unknown): Record<string, number | string> {
  if (!value || typeof value !== 'object' || Array.isArray(value)) return {}
  const out: Record<string, number | string> = {}
  Object.entries(value).forEach(([key, item]) => {
    if (typeof item === 'number' || typeof item === 'string') out[key] = item
  })
  return out
}

function normalizeRecorderSelectorCandidates(value: unknown): ProtoRpaElementSelectorCandidate[] {
  if (!Array.isArray(value)) return []
  return value.map(item => {
    const raw = item && typeof item === 'object' && !Array.isArray(item) ? item as Record<string, unknown> : {}
    return {
      kind: typeof raw.kind === 'string' ? raw.kind : '',
      label: typeof raw.label === 'string' ? raw.label : '',
      selector: typeof raw.selector === 'string' ? raw.selector : '',
      count: Number(raw.count || 0),
      rects: Array.isArray(raw.rects)
        ? raw.rects.map(rect => normalizeRecorderRect(rect))
        : [],
      score: Number(raw.score || 0),
      stability: typeof raw.stability === 'string' ? raw.stability : '',
      framePath: Array.isArray(raw.framePath)
        ? raw.framePath.map(item => item && typeof item === 'object' && !Array.isArray(item) ? item as ProtoRpaElementSelectorPathSegment : {})
        : [],
      shadowPath: Array.isArray(raw.shadowPath)
        ? raw.shadowPath.map(item => item && typeof item === 'object' && !Array.isArray(item) ? item as ProtoRpaElementSelectorPathSegment : {})
        : [],
      selectorAction: raw.selectorAction && typeof raw.selectorAction === 'object' && !Array.isArray(raw.selectorAction) ? raw.selectorAction as Record<string, unknown> : {},
    }
  }).filter(item => item.selector)
}

function parseDesignerJsonResponse<T>(payload: Uint8Array, fallback: T): T {
  let resultJson = ''
  for (const field of readFields(payload)) {
    if (field.fieldNumber === 1 && field.wireType === WireType.LengthDelimited) {
      resultJson = decodeString(field.value)
      break
    }
  }
  if (!resultJson) return fallback
  try {
    return JSON.parse(resultJson) as T
  } catch {
    return fallback
  }
}

function normalizeDesignerNotification(value: Partial<ProtoRpaDesignerNotification>): ProtoRpaDesignerNotification {
  return {
    title: typeof value.title === 'string' && value.title.trim() ? value.title : 'RPA 通知',
    message: typeof value.message === 'string' ? value.message : '',
    iconUrl: typeof value.iconUrl === 'string' ? value.iconUrl : '',
    imageUrl: typeof value.imageUrl === 'string' ? value.imageUrl : '',
    createdAt: typeof value.createdAt === 'string' ? value.createdAt : '',
    workflowId: typeof value.workflowId === 'string' ? value.workflowId : '',
    runId: typeof value.runId === 'string' ? value.runId : '',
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
  if (value === 'from-node' || value === 'single-node' || value === 'designer-plan' || value === 'rpa-task') return value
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
    errorCode: typeof value.errorCode === 'string' ? value.errorCode : '',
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

function parseJsonRecord(text: string): Record<string, unknown> {
  if (!text) return {}
  try {
    const value = JSON.parse(text)
    if (!value || typeof value !== 'object' || Array.isArray(value)) return {}
    return value as Record<string, unknown>
  } catch {
    return {}
  }
}

function parseSelectorPathSegments(text: string): ProtoRpaElementSelectorPathSegment[] {
  if (!text) return []
  try {
    const value = JSON.parse(text)
    if (!Array.isArray(value)) return []
    return value
      .map(item => item && typeof item === 'object' && !Array.isArray(item) ? item as ProtoRpaElementSelectorPathSegment : {})
      .filter(item => Object.keys(item).length > 0)
  } catch {
    return []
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
        candidateId: typeof raw.candidateId === 'string' ? raw.candidateId : '',
        kind: typeof raw.kind === 'string' ? raw.kind : '',
        label: typeof raw.label === 'string' ? raw.label : '',
        selector: typeof raw.selector === 'string' ? raw.selector : '',
        count: Number(raw.count || 0),
        rects: Array.isArray(raw.rects)
          ? raw.rects.map(rect => rect && typeof rect === 'object' && !Array.isArray(rect) ? rect as Record<string, number | string> : {})
          : [],
        score: Number(raw.score || 0),
        stability: typeof raw.stability === 'string' ? raw.stability : '',
        framePath: Array.isArray(raw.framePath)
          ? raw.framePath.map(item => item && typeof item === 'object' && !Array.isArray(item) ? item as ProtoRpaElementSelectorPathSegment : {})
          : [],
        shadowPath: Array.isArray(raw.shadowPath)
          ? raw.shadowPath.map(item => item && typeof item === 'object' && !Array.isArray(item) ? item as ProtoRpaElementSelectorPathSegment : {})
          : [],
        selectorAction: raw.selectorAction && typeof raw.selectorAction === 'object' && !Array.isArray(raw.selectorAction) ? raw.selectorAction as Record<string, unknown> : {},
      }
    }).filter(item => item.selector)
  } catch {
    return []
  }
}


export type RpaSMSQueryAction = 'metadata' | 'get-countries' | 'get-services' | 'get-offers' | 'get-balance' | 'test-connection'
export type RpaSMSQueryResult = {
  provider: string
  action: string
  credentialRefs: string[]
  credentialConfigured: boolean
  capabilities: Record<string, boolean>
  result?: unknown
  connected: boolean
  summary?: string
  checkedAt?: string
  cached?: boolean
}
export function encodeRpaDesignerSMSQueryRequest(workflowId: string, config: Record<string, unknown>, action: RpaSMSQueryAction, refresh = false): Uint8Array {
  return concatBytes([encodeStringField(1, workflowId), encodeStringField(2, JSON.stringify(config)), encodeStringField(3, action), encodeInt32Field(4, refresh ? 1 : 0)])
}
export function encodeRpaDesignerSMSCredentialRequest(workflowId: string, provider: string, ref: string, secret: string): Uint8Array {
  return concatBytes([encodeStringField(1, workflowId), encodeStringField(2, provider), encodeStringField(3, ref), encodeStringField(4, secret)])
}
export async function queryRpaDesignerSMS(workflowId: string, config: Record<string, unknown>, action: RpaSMSQueryAction, refresh = false): Promise<RpaSMSQueryResult> {
  const payload = await rpaDesignerProtoClient.request(METHOD_RPA_DESIGNER_SMS_QUERY, encodeRpaDesignerSMSQueryRequest(workflowId, config, action, refresh), 30000)
  const parsed = parseDesignerJsonResponse<Partial<RpaSMSQueryResult>>(payload, {})
  return {
    provider: typeof parsed.provider === 'string' ? parsed.provider : '', action: typeof parsed.action === 'string' ? parsed.action : '',
    credentialRefs: Array.isArray(parsed.credentialRefs) ? parsed.credentialRefs.filter((value): value is string => typeof value === 'string') : [],
    credentialConfigured: parsed.credentialConfigured === true,
    capabilities: parsed.capabilities && typeof parsed.capabilities === 'object' ? parsed.capabilities : {},
    result: parsed.result, connected: parsed.connected === true,
    summary: typeof parsed.summary === 'string' ? parsed.summary : '', checkedAt: typeof parsed.checkedAt === 'string' ? parsed.checkedAt : '', cached: parsed.cached === true,
  }
}
export async function saveRpaDesignerSMSCredential(workflowId: string, provider: string, ref: string, secret: string): Promise<{ ref: string; configured: boolean; protected: boolean }> {
  const payload = await rpaDesignerProtoClient.request(METHOD_RPA_DESIGNER_SMS_CREDENTIAL_SAVE, encodeRpaDesignerSMSCredentialRequest(workflowId, provider, ref, secret))
  const parsed = parseDesignerJsonResponse<{ ref?: string; configured?: boolean; protected?: boolean }>(payload, {})
  if (parsed.configured !== true || parsed.protected !== true || typeof parsed.ref !== 'string') throw new Error('短信凭据未能保存')
  return { ref: parsed.ref, configured: true, protected: true }
}
