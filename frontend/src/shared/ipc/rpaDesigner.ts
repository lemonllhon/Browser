import {
  METHOD_RPA_DESIGNER_RUN,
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
  METHOD_RPA_DESIGNER_PLAN_SAVE,
  METHOD_RPA_DESIGNER_SETTINGS_GET,
  METHOD_RPA_DESIGNER_SETTINGS_SAVE,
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
  limit?: number
}

export type ProtoRpaDesignerRunPruneFilter = {
  keep?: number
  status?: ProtoRpaDesignerRunStatus | 'all' | ''
  before?: string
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
    encodeRpaDesignerRunHistoryPruneRequest({ workflowId, keep: normalizedFilter.keep || 50, status: normalizedFilter.status || '', before: normalizedFilter.before || '' }),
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
    encodeRpaDesignerStorageVersionPruneRequest({ workflowId, keep: normalizedFilter.keep || 20, source: normalizedFilter.source || '', before: normalizedFilter.before || '' }),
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

export function encodeRpaDesignerRunHistoryListRequest(message: { workflowId: string; limit: number; status?: string; keyword?: string }): Uint8Array {
  return concatBytes([
    encodeStringField(1, message.workflowId),
    encodeInt32Field(2, message.limit),
    encodeStringField(3, message.status || ''),
    encodeStringField(4, message.keyword || ''),
  ])
}

export function encodeRpaDesignerRunHistoryGetRequest(message: { runId: string }): Uint8Array {
  return encodeStringField(1, message.runId)
}

export function encodeRpaDesignerRunHistoryPruneRequest(message: { workflowId: string; keep: number; status?: string; before?: string }): Uint8Array {
  return concatBytes([
    encodeStringField(1, message.workflowId),
    encodeInt32Field(2, message.keep),
    encodeStringField(3, message.status || ''),
    encodeStringField(4, message.before || ''),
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
