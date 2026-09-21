import {
  METHOD_RPA_ASSISTANT_CAPABILITY_TEST_CANCEL,
  METHOD_RPA_ASSISTANT_CAPABILITY_TEST_START,
  METHOD_RPA_ASSISTANT_PROVIDER_DISCOVERY_CANCEL,
  METHOD_RPA_ASSISTANT_PROVIDER_DISCOVERY_START,
  METHOD_RPA_ASSISTANT_PROVIDER_KEY_DELETE,
  METHOD_RPA_ASSISTANT_PROVIDER_KEY_REPLACE,
  METHOD_RPA_ASSISTANT_PROVIDER_SETTINGS_GET,
  METHOD_RPA_ASSISTANT_PROVIDER_SETTINGS_SAVE,
  METHOD_RPA_ASSISTANT_PAGE_CONTEXT_CANCEL,
  METHOD_RPA_ASSISTANT_PAGE_CONTEXT_CAPTURE,
  METHOD_RPA_ASSISTANT_PAGE_CONTEXT_REFRESH,
  METHOD_RPA_ASSISTANT_USER_PICK_CONSUME,
} from './envelope'
import {
  WireType,
  concatBytes,
  decodeString,
  decodeVarintField,
  encodeBoolField,
  encodeBytesField,
  encodeInt32Field,
  encodeInt64Field,
  encodeStringField,
  readFields,
} from './protobuf'
import { ProtoIpcClient } from './transport'

export const RPA_ASSISTANT_PROVIDER_OPERATION_EVENT = 'rpa-assistant:provider-operation'
export const RPA_ASSISTANT_PROVIDER_SCHEMA_VERSION = 1

const rpaAssistantProtoClient = new ProtoIpcClient()
const textEncoder = new TextEncoder()

export type RpaAssistantProtocol = 'automatic' | 'responses' | 'chat_completions' | 'anthropic_messages'
export type RpaAssistantStructuredMode = 'text' | 'json_schema' | 'function_tool'
export type RpaAssistantKeyMode = 'persistent' | 'memory_only'
export type RpaAssistantKeyState = 'unconfigured' | 'available' | 'locked' | 'denied' | 'unavailable' | 'memory_only' | 'key_missing_after_restart'

export type RpaAssistantEndpointSet = {
  modelsUrl: string
  responsesUrl: string
  chatCompletionsUrl: string
  messagesUrl: string
}

export type RpaAssistantCapabilityAttempt = {
  protocol: RpaAssistantProtocol | string
  endpoint: string
  statusCode: number
  errorCode: string
  providerCode: string
  supported: boolean
}

export type RpaAssistantCapabilityResult = {
  schemaVersion: number
  requestId: string
  supported: boolean
  protocol: RpaAssistantProtocol | string
  structuredMode: RpaAssistantStructuredMode | string
  attempts: RpaAssistantCapabilityAttempt[]
}

export type RpaAssistantProviderSnapshot = {
  revision: number
  serviceUrl: string
  protocol: RpaAssistantProtocol
  model: string
  endpoints: RpaAssistantEndpointSet
  screenshotPolicy: 'ask' | 'always' | 'never' | string
  conversationRetentionEnabled: boolean
  conversationRetentionDays: number
  capability: RpaAssistantCapabilityResult | null
  keyState: RpaAssistantKeyState
  keyMask: string
  keyCleanupPending: boolean
}

export type RpaAssistantProviderMetadataInput = {
  expectedRevision: number
  serviceUrl: string
  protocol: RpaAssistantProtocol
  model: string
  endpoints: RpaAssistantEndpointSet
  screenshotPolicy: 'ask' | 'always' | 'never'
  conversationRetentionEnabled: boolean
  conversationRetentionDays: number
  retentionDisableConfirmed?: boolean
}

export type RpaAssistantDiscoveryInput = {
  requestId?: string
  serviceUrl: string
  currentModel?: string
  manualModel?: string
  endpointOverrides?: Partial<RpaAssistantEndpointSet>
}

export type RpaAssistantDiscoveryModel = {
  id: string
  ownedBy: string
  available: boolean
  manual: boolean
}

export type RpaAssistantDiscoveryAttempt = {
  url: string
  kind: string
  statusCode: number
  errorCode: string
  redirectedTo: string
}

export type RpaAssistantDiscoveryResult = {
  serviceUrl: string
  apiRoot: string
  endpoints: RpaAssistantEndpointSet
  models: RpaAssistantDiscoveryModel[]
  selectedModel: string
  attempts: RpaAssistantDiscoveryAttempt[]
  warning: string
  partial: boolean
}

export type RpaAssistantUsage = {
  inputTokens?: number
  outputTokens?: number
  totalTokens?: number
}

export type RpaAssistantError = {
  schemaVersion: number
  code: string
  message: string
  retriable: boolean
}

export type RpaAssistantProviderOperationEvent = {
  schemaVersion: number
  requestId: string
  sequence: number
  operationKind: 'discovery' | 'capability_test' | string
  eventType: 'started' | 'text_delta' | 'tool_arguments_delta' | 'usage' | 'completed' | 'failed' | 'cancelled' | string
  started: { provider: string; model: string; protocol: string } | null
  textDelta: string
  toolCallId: string
  toolArgumentsDelta: string
  usage: RpaAssistantUsage | null
  completed: { finishReason: string; structuredMode: string; protocol: string } | null
  error: RpaAssistantError | null
  cancelledStage: string
  discovery: RpaAssistantDiscoveryResult | null
  capability: RpaAssistantCapabilityResult | null
}

export type RpaAssistantPageContextSummary = {
  snapshotId: string
  profileId: string
  targetId: string
  url: string
  title: string
  capturedAt: string
  domSignature: string
  elementCount: number
  classification: string
  redactedCount: number
  truncatedCount: number
  serializedBytes: number
  unresolvedCapabilities: string[]
  screenshot: {
    imageSha256: string
    mime: 'image/png' | 'image/jpeg'
    width: number
    height: number
    sizeBytes: number
  } | null
}

export type RpaAssistantResolvedSelectorPatch = {
  operationId: string
  nodeId: string
  clientRef: string
  nodeType: string
  configPath: string
  nativeConfig: Record<string, unknown>
}

export async function getRpaAssistantProviderSettings(): Promise<RpaAssistantProviderSnapshot> {
  const payload = await rpaAssistantProtoClient.request(METHOD_RPA_ASSISTANT_PROVIDER_SETTINGS_GET, new Uint8Array())
  return decodeRpaAssistantProviderSnapshot(payload)
}

export async function saveRpaAssistantProviderSettings(input: RpaAssistantProviderMetadataInput): Promise<RpaAssistantProviderSnapshot> {
  const payload = await rpaAssistantProtoClient.request(
    METHOD_RPA_ASSISTANT_PROVIDER_SETTINGS_SAVE,
    encodeRpaAssistantProviderSettingsSaveRequest(input),
  )
  return decodeRpaAssistantProviderSnapshot(payload)
}

export async function replaceRpaAssistantProviderKey(expectedRevision: number, key: Uint8Array, mode: RpaAssistantKeyMode): Promise<RpaAssistantProviderSnapshot> {
  const requestPayload = encodeRpaAssistantProviderKeyReplaceRequest({ expectedRevision, key, mode })
  try {
    const payload = await rpaAssistantProtoClient.request(METHOD_RPA_ASSISTANT_PROVIDER_KEY_REPLACE, requestPayload)
    return decodeRpaAssistantProviderSnapshot(payload)
  } finally {
    key.fill(0)
    requestPayload.fill(0)
  }
}

export async function replaceRpaAssistantProviderKeyText(expectedRevision: number, key: string, mode: RpaAssistantKeyMode): Promise<RpaAssistantProviderSnapshot> {
  return replaceRpaAssistantProviderKey(expectedRevision, textEncoder.encode(key), mode)
}

export async function deleteRpaAssistantProviderKey(expectedRevision: number): Promise<RpaAssistantProviderSnapshot> {
  const payload = await rpaAssistantProtoClient.request(
    METHOD_RPA_ASSISTANT_PROVIDER_KEY_DELETE,
    encodeRpaAssistantProviderKeyDeleteRequest(expectedRevision),
  )
  return decodeRpaAssistantProviderSnapshot(payload)
}

export async function startRpaAssistantProviderDiscovery(input: RpaAssistantDiscoveryInput): Promise<string> {
  const requestId = input.requestId || createRpaAssistantRequestId()
  const payload = await rpaAssistantProtoClient.request(
    METHOD_RPA_ASSISTANT_PROVIDER_DISCOVERY_START,
    encodeRpaAssistantProviderDiscoveryStartRequest({ ...input, requestId }),
  )
  const response = decodeRpaAssistantProviderOperationResponse(payload)
  if (!response.accepted || response.requestId !== requestId) {
    throw new Error('Provider discovery request was not accepted.')
  }
  return requestId
}

export async function cancelRpaAssistantProviderDiscovery(requestId: string): Promise<boolean> {
  return cancelRpaAssistantProviderOperation(METHOD_RPA_ASSISTANT_PROVIDER_DISCOVERY_CANCEL, requestId)
}

export async function startRpaAssistantCapabilityTest(expectedRevision: number, structuredMode: RpaAssistantStructuredMode = 'json_schema', requestId = createRpaAssistantRequestId()): Promise<string> {
  const payload = await rpaAssistantProtoClient.request(
    METHOD_RPA_ASSISTANT_CAPABILITY_TEST_START,
    encodeRpaAssistantCapabilityTestStartRequest({ requestId, expectedRevision, structuredMode }),
  )
  const response = decodeRpaAssistantProviderOperationResponse(payload)
  if (!response.accepted || response.requestId !== requestId) {
    throw new Error('Provider capability request was not accepted.')
  }
  return requestId
}

export async function cancelRpaAssistantCapabilityTest(requestId: string): Promise<boolean> {
  return cancelRpaAssistantProviderOperation(METHOD_RPA_ASSISTANT_CAPABILITY_TEST_CANCEL, requestId)
}

export async function captureRpaAssistantPageContext(profileId: string, targetId = ''): Promise<RpaAssistantPageContextSummary> {
  const payload = await rpaAssistantProtoClient.request(
    METHOD_RPA_ASSISTANT_PAGE_CONTEXT_CAPTURE,
    encodeRpaAssistantPageContextCaptureRequest(profileId, targetId),
  )
  return decodeRpaAssistantPageContextSummary(payload)
}

export async function refreshRpaAssistantPageContext(snapshotId: string): Promise<RpaAssistantPageContextSummary> {
  const payload = await rpaAssistantProtoClient.request(
    METHOD_RPA_ASSISTANT_PAGE_CONTEXT_REFRESH,
    encodeRpaAssistantPageContextSnapshotRequest(snapshotId),
  )
  return decodeRpaAssistantPageContextSummary(payload)
}

export async function cancelRpaAssistantPageContext(snapshotId: string): Promise<boolean> {
  const payload = await rpaAssistantProtoClient.request(
    METHOD_RPA_ASSISTANT_PAGE_CONTEXT_CANCEL,
    encodeRpaAssistantPageContextSnapshotRequest(snapshotId),
  )
  return decodeRpaAssistantPageContextCancelResponse(payload).cancelled
}

export async function consumeRpaAssistantUserPick(token: string, candidateId = ''): Promise<RpaAssistantResolvedSelectorPatch> {
  const payload = await rpaAssistantProtoClient.request(
    METHOD_RPA_ASSISTANT_USER_PICK_CONSUME,
    encodeRpaAssistantUserPickConsumeRequest(token, candidateId),
  )
  return decodeRpaAssistantResolvedSelectorPatch(payload)
}

export function onRpaAssistantProviderOperation(requestId: string, callback: (event: RpaAssistantProviderOperationEvent) => void): () => void {
  const filter = createRpaAssistantProviderOperationFilter(requestId, callback)
  return rpaAssistantProtoClient.onEvent(RPA_ASSISTANT_PROVIDER_OPERATION_EVENT, event => filter(event.payload))
}

export function createRpaAssistantProviderOperationFilter(requestId: string, callback: (event: RpaAssistantProviderOperationEvent) => void): (payload: Uint8Array) => void {
  let lastSequence = 0
  let terminal = false
  return payload => {
    if (terminal) return
    const event = decodeRpaAssistantProviderOperationEvent(payload)
    if (event.schemaVersion !== RPA_ASSISTANT_PROVIDER_SCHEMA_VERSION || event.requestId !== requestId || event.sequence <= lastSequence) return
    lastSequence = event.sequence
    callback(event)
    terminal = event.eventType === 'completed' || event.eventType === 'failed' || event.eventType === 'cancelled'
  }
}

export function encodeRpaAssistantProviderSettingsSaveRequest(input: RpaAssistantProviderMetadataInput): Uint8Array {
  return concatBytes([
    encodeInt64Field(1, input.expectedRevision),
    encodeStringField(2, input.serviceUrl),
    encodeStringField(3, input.protocol),
    encodeStringField(4, input.model),
    encodeBytesField(5, encodeEndpointSet(input.endpoints)),
    encodeStringField(6, input.screenshotPolicy),
    encodeBoolField(7, input.conversationRetentionEnabled),
    encodeInt32Field(8, input.conversationRetentionDays),
	encodeBoolField(9, input.retentionDisableConfirmed === true),
  ])
}

export function encodeRpaAssistantProviderKeyReplaceRequest(input: { expectedRevision: number; key: Uint8Array; mode: RpaAssistantKeyMode }): Uint8Array {
  return concatBytes([
    encodeInt64Field(1, input.expectedRevision),
    encodeBytesField(2, input.key),
    encodeStringField(3, input.mode),
  ])
}

export function encodeRpaAssistantProviderKeyDeleteRequest(expectedRevision: number): Uint8Array {
  return encodeInt64Field(1, expectedRevision)
}

export function encodeRpaAssistantProviderDiscoveryStartRequest(input: RpaAssistantDiscoveryInput & { requestId: string }): Uint8Array {
  return concatBytes([
    encodeStringField(1, input.requestId),
    encodeStringField(2, input.serviceUrl),
    encodeStringField(3, input.currentModel || ''),
    encodeStringField(4, input.manualModel || ''),
    encodeBytesField(5, encodeEndpointSet(normalizeEndpointSet(input.endpointOverrides))),
  ])
}

export function encodeRpaAssistantCapabilityTestStartRequest(input: { requestId: string; expectedRevision: number; structuredMode: RpaAssistantStructuredMode }): Uint8Array {
  return concatBytes([
    encodeStringField(1, input.requestId),
    encodeInt64Field(2, input.expectedRevision),
    encodeStringField(3, input.structuredMode),
  ])
}

export function encodeRpaAssistantProviderOperationCancelRequest(requestId: string): Uint8Array {
  return encodeStringField(1, requestId)
}

export function encodeRpaAssistantPageContextCaptureRequest(profileId: string, targetId = ''): Uint8Array {
  return concatBytes([encodeStringField(1, profileId), encodeStringField(2, targetId)])
}

export function encodeRpaAssistantPageContextSnapshotRequest(snapshotId: string): Uint8Array {
  return encodeStringField(1, snapshotId)
}

export function encodeRpaAssistantUserPickConsumeRequest(token: string, candidateId = ''): Uint8Array {
  return concatBytes([encodeStringField(1, token), encodeStringField(2, candidateId)])
}

export function decodeRpaAssistantProviderSnapshot(payload: Uint8Array): RpaAssistantProviderSnapshot {
  const result = emptySnapshot()
  for (const field of readFields(payload)) {
    if (field.wireType === WireType.Varint) {
      const value = Number(decodeVarintField(field.value))
      if (field.fieldNumber === 1) result.revision = value
      if (field.fieldNumber === 7) result.conversationRetentionEnabled = value !== 0
      if (field.fieldNumber === 8) result.conversationRetentionDays = value
      if (field.fieldNumber === 12) result.keyCleanupPending = value !== 0
      continue
    }
    if (field.wireType !== WireType.LengthDelimited) continue
    if (field.fieldNumber === 5) result.endpoints = decodeEndpointSet(field.value)
    else if (field.fieldNumber === 9) result.capability = decodeCapabilityResult(field.value)
    else {
      const text = decodeString(field.value)
      if (field.fieldNumber === 2) result.serviceUrl = text
      if (field.fieldNumber === 3) result.protocol = normalizeProtocol(text)
      if (field.fieldNumber === 4) result.model = text
      if (field.fieldNumber === 6) result.screenshotPolicy = text
      if (field.fieldNumber === 10) result.keyState = normalizeKeyState(text)
      if (field.fieldNumber === 11) result.keyMask = text
    }
  }
  return result
}

export function decodeRpaAssistantProviderOperationResponse(payload: Uint8Array): { requestId: string; accepted: boolean } {
  const result = { requestId: '', accepted: false }
  for (const field of readFields(payload)) {
    if (field.fieldNumber === 1 && field.wireType === WireType.LengthDelimited) result.requestId = decodeString(field.value)
    if (field.fieldNumber === 2 && field.wireType === WireType.Varint) result.accepted = Number(decodeVarintField(field.value)) !== 0
  }
  return result
}

export function decodeRpaAssistantPageContextSummary(payload: Uint8Array): RpaAssistantPageContextSummary {
  const result: RpaAssistantPageContextSummary = {
    snapshotId: '', profileId: '', targetId: '', url: '', title: '', capturedAt: '', domSignature: '',
    elementCount: 0, classification: '', redactedCount: 0, truncatedCount: 0, serializedBytes: 0,
    unresolvedCapabilities: [],
    screenshot: null,
  }
  let screenshotAvailable = false
  let screenshotImageSha256 = ''
  let screenshotMime = ''
  let screenshotWidth = 0
  let screenshotHeight = 0
  let screenshotSizeBytes = 0
  for (const field of readFields(payload)) {
    if (field.wireType === WireType.Varint) {
      const value = Number(decodeVarintField(field.value))
      if (field.fieldNumber === 8) result.elementCount = value
      if (field.fieldNumber === 10) result.redactedCount = value
      if (field.fieldNumber === 11) result.truncatedCount = value
      if (field.fieldNumber === 12) result.serializedBytes = value
      if (field.fieldNumber === 14) screenshotAvailable = value !== 0
      if (field.fieldNumber === 17) screenshotWidth = value
      if (field.fieldNumber === 18) screenshotHeight = value
      if (field.fieldNumber === 19) screenshotSizeBytes = value
      continue
    }
    if (field.wireType !== WireType.LengthDelimited) continue
    const text = decodeString(field.value)
    if (field.fieldNumber === 1) result.snapshotId = text
    if (field.fieldNumber === 2) result.profileId = text
    if (field.fieldNumber === 3) result.targetId = text
    if (field.fieldNumber === 4) result.url = text
    if (field.fieldNumber === 5) result.title = text
    if (field.fieldNumber === 6) result.capturedAt = text
    if (field.fieldNumber === 7) result.domSignature = text
    if (field.fieldNumber === 9) result.classification = text
    if (field.fieldNumber === 13) result.unresolvedCapabilities.push(text)
    if (field.fieldNumber === 15) screenshotImageSha256 = text
    if (field.fieldNumber === 16) screenshotMime = text
  }
  if (screenshotAvailable && /^[0-9a-f]{64}$/.test(screenshotImageSha256) && (screenshotMime === 'image/png' || screenshotMime === 'image/jpeg') && screenshotWidth > 0 && screenshotHeight > 0 && screenshotSizeBytes > 0) {
    result.screenshot = { imageSha256: screenshotImageSha256, mime: screenshotMime, width: screenshotWidth, height: screenshotHeight, sizeBytes: screenshotSizeBytes }
  }
  return result
}

export function decodeRpaAssistantPageContextCancelResponse(payload: Uint8Array): { snapshotId: string; cancelled: boolean } {
  const result = { snapshotId: '', cancelled: false }
  for (const field of readFields(payload)) {
    if (field.fieldNumber === 1 && field.wireType === WireType.LengthDelimited) result.snapshotId = decodeString(field.value)
    if (field.fieldNumber === 2 && field.wireType === WireType.Varint) result.cancelled = Number(decodeVarintField(field.value)) !== 0
  }
  return result
}

export function decodeRpaAssistantResolvedSelectorPatch(payload: Uint8Array): RpaAssistantResolvedSelectorPatch {
  const result: RpaAssistantResolvedSelectorPatch = {
    operationId: '', nodeId: '', clientRef: '', nodeType: '', configPath: '', nativeConfig: {},
  }
  for (const field of readFields(payload)) {
    if (field.wireType !== WireType.LengthDelimited) continue
    const text = decodeString(field.value)
    if (field.fieldNumber === 1) result.operationId = text
    if (field.fieldNumber === 2) result.nodeId = text
    if (field.fieldNumber === 3) result.clientRef = text
    if (field.fieldNumber === 4) result.nodeType = text
    if (field.fieldNumber === 5) result.configPath = text
    if (field.fieldNumber === 6) {
      try {
        const parsed = JSON.parse(text)
        result.nativeConfig = parsed && typeof parsed === 'object' && !Array.isArray(parsed) ? parsed : {}
      } catch {
        result.nativeConfig = {}
      }
    }
  }
  return result
}

export function decodeRpaAssistantProviderOperationEvent(payload: Uint8Array): RpaAssistantProviderOperationEvent {
  const result = emptyOperationEvent()
  for (const field of readFields(payload)) {
    if (field.wireType === WireType.Varint) {
      const value = Number(decodeVarintField(field.value))
      if (field.fieldNumber === 1) result.schemaVersion = value
      if (field.fieldNumber === 3) result.sequence = value
      continue
    }
    if (field.wireType !== WireType.LengthDelimited) continue
    if (field.fieldNumber === 6) result.started = decodeStarted(field.value)
    else if (field.fieldNumber === 10) result.usage = decodeUsage(field.value)
    else if (field.fieldNumber === 11) result.completed = decodeCompleted(field.value)
    else if (field.fieldNumber === 12) result.error = decodeAssistantError(field.value)
    else if (field.fieldNumber === 14) result.discovery = decodeDiscoveryResult(field.value)
    else if (field.fieldNumber === 15) result.capability = decodeCapabilityResult(field.value)
    else {
      const text = decodeString(field.value)
      if (field.fieldNumber === 2) result.requestId = text
      if (field.fieldNumber === 4) result.operationKind = text
      if (field.fieldNumber === 5) result.eventType = text
      if (field.fieldNumber === 7) result.textDelta = text
      if (field.fieldNumber === 8) result.toolCallId = text
      if (field.fieldNumber === 9) result.toolArgumentsDelta = text
      if (field.fieldNumber === 13) result.cancelledStage = text
    }
  }
  return result
}

async function cancelRpaAssistantProviderOperation(method: string, requestId: string): Promise<boolean> {
  const payload = await rpaAssistantProtoClient.request(method, encodeRpaAssistantProviderOperationCancelRequest(requestId))
  const response = decodeRpaAssistantProviderOperationResponse(payload)
  return response.requestId === requestId && response.accepted
}

function encodeEndpointSet(input: RpaAssistantEndpointSet): Uint8Array {
  return concatBytes([
    encodeStringField(1, input.modelsUrl),
    encodeStringField(2, input.responsesUrl),
    encodeStringField(3, input.chatCompletionsUrl),
    encodeStringField(4, input.messagesUrl),
  ])
}

function decodeEndpointSet(payload: Uint8Array): RpaAssistantEndpointSet {
  const result = emptyEndpointSet()
  for (const field of readFields(payload)) {
    if (field.wireType !== WireType.LengthDelimited) continue
    const text = decodeString(field.value)
    if (field.fieldNumber === 1) result.modelsUrl = text
    if (field.fieldNumber === 2) result.responsesUrl = text
    if (field.fieldNumber === 3) result.chatCompletionsUrl = text
    if (field.fieldNumber === 4) result.messagesUrl = text
  }
  return result
}

function decodeCapabilityResult(payload: Uint8Array): RpaAssistantCapabilityResult {
  const result: RpaAssistantCapabilityResult = { schemaVersion: 0, requestId: '', supported: false, protocol: '', structuredMode: '', attempts: [] }
  for (const field of readFields(payload)) {
    if (field.wireType === WireType.Varint) {
      const value = Number(decodeVarintField(field.value))
      if (field.fieldNumber === 1) result.schemaVersion = value
      if (field.fieldNumber === 3) result.supported = value !== 0
      continue
    }
    if (field.wireType !== WireType.LengthDelimited) continue
    if (field.fieldNumber === 6) result.attempts.push(decodeCapabilityAttempt(field.value))
    else {
      const text = decodeString(field.value)
      if (field.fieldNumber === 2) result.requestId = text
      if (field.fieldNumber === 4) result.protocol = text
      if (field.fieldNumber === 5) result.structuredMode = text
    }
  }
  return result
}

function decodeCapabilityAttempt(payload: Uint8Array): RpaAssistantCapabilityAttempt {
  const result: RpaAssistantCapabilityAttempt = { protocol: '', endpoint: '', statusCode: 0, errorCode: '', providerCode: '', supported: false }
  for (const field of readFields(payload)) {
    if (field.wireType === WireType.Varint) {
      const value = Number(decodeVarintField(field.value))
      if (field.fieldNumber === 3) result.statusCode = value
      if (field.fieldNumber === 6) result.supported = value !== 0
      continue
    }
    if (field.wireType !== WireType.LengthDelimited) continue
    const text = decodeString(field.value)
    if (field.fieldNumber === 1) result.protocol = text
    if (field.fieldNumber === 2) result.endpoint = text
    if (field.fieldNumber === 4) result.errorCode = text
    if (field.fieldNumber === 5) result.providerCode = text
  }
  return result
}

function decodeDiscoveryResult(payload: Uint8Array): RpaAssistantDiscoveryResult {
  const result: RpaAssistantDiscoveryResult = { serviceUrl: '', apiRoot: '', endpoints: emptyEndpointSet(), models: [], selectedModel: '', attempts: [], warning: '', partial: false }
  for (const field of readFields(payload)) {
    if (field.wireType === WireType.Varint) {
      if (field.fieldNumber === 8) result.partial = Number(decodeVarintField(field.value)) !== 0
      continue
    }
    if (field.wireType !== WireType.LengthDelimited) continue
    if (field.fieldNumber === 3) result.endpoints = decodeEndpointSet(field.value)
    else if (field.fieldNumber === 4) result.models.push(decodeDiscoveryModel(field.value))
    else if (field.fieldNumber === 6) result.attempts.push(decodeDiscoveryAttempt(field.value))
    else {
      const text = decodeString(field.value)
      if (field.fieldNumber === 1) result.serviceUrl = text
      if (field.fieldNumber === 2) result.apiRoot = text
      if (field.fieldNumber === 5) result.selectedModel = text
      if (field.fieldNumber === 7) result.warning = text
    }
  }
  return result
}

function decodeDiscoveryModel(payload: Uint8Array): RpaAssistantDiscoveryModel {
  const result: RpaAssistantDiscoveryModel = { id: '', ownedBy: '', available: false, manual: false }
  for (const field of readFields(payload)) {
    if (field.wireType === WireType.LengthDelimited) {
      const text = decodeString(field.value)
      if (field.fieldNumber === 1) result.id = text
      if (field.fieldNumber === 2) result.ownedBy = text
    } else if (field.wireType === WireType.Varint) {
      const value = Number(decodeVarintField(field.value)) !== 0
      if (field.fieldNumber === 3) result.available = value
      if (field.fieldNumber === 4) result.manual = value
    }
  }
  return result
}

function decodeDiscoveryAttempt(payload: Uint8Array): RpaAssistantDiscoveryAttempt {
  const result: RpaAssistantDiscoveryAttempt = { url: '', kind: '', statusCode: 0, errorCode: '', redirectedTo: '' }
  for (const field of readFields(payload)) {
    if (field.fieldNumber === 3 && field.wireType === WireType.Varint) result.statusCode = Number(decodeVarintField(field.value))
    if (field.wireType !== WireType.LengthDelimited) continue
    const text = decodeString(field.value)
    if (field.fieldNumber === 1) result.url = text
    if (field.fieldNumber === 2) result.kind = text
    if (field.fieldNumber === 4) result.errorCode = text
    if (field.fieldNumber === 5) result.redirectedTo = text
  }
  return result
}

function decodeStarted(payload: Uint8Array): { provider: string; model: string; protocol: string } {
  const result = { provider: '', model: '', protocol: '' }
  for (const field of readFields(payload)) {
    if (field.wireType !== WireType.LengthDelimited) continue
    const text = decodeString(field.value)
    if (field.fieldNumber === 1) result.provider = text
    if (field.fieldNumber === 2) result.model = text
    if (field.fieldNumber === 3) result.protocol = text
  }
  return result
}

function decodeCompleted(payload: Uint8Array): { finishReason: string; structuredMode: string; protocol: string } {
  const result = { finishReason: '', structuredMode: '', protocol: '' }
  for (const field of readFields(payload)) {
    if (field.wireType !== WireType.LengthDelimited) continue
    const text = decodeString(field.value)
    if (field.fieldNumber === 1) result.finishReason = text
    if (field.fieldNumber === 2) result.structuredMode = text
    if (field.fieldNumber === 3) result.protocol = text
  }
  return result
}

function decodeUsage(payload: Uint8Array): RpaAssistantUsage {
  const result: RpaAssistantUsage = {}
  for (const field of readFields(payload)) {
    if (field.wireType !== WireType.Varint) continue
    const value = Number(decodeVarintField(field.value))
    if (field.fieldNumber === 1) result.inputTokens = value
    if (field.fieldNumber === 2) result.outputTokens = value
    if (field.fieldNumber === 3) result.totalTokens = value
  }
  return result
}

function decodeAssistantError(payload: Uint8Array): RpaAssistantError {
  const result: RpaAssistantError = { schemaVersion: 0, code: '', message: '', retriable: false }
  for (const field of readFields(payload)) {
    if (field.wireType === WireType.Varint) {
      const value = Number(decodeVarintField(field.value))
      if (field.fieldNumber === 1) result.schemaVersion = value
      if (field.fieldNumber === 4) result.retriable = value !== 0
    } else if (field.wireType === WireType.LengthDelimited) {
      const text = decodeString(field.value)
      if (field.fieldNumber === 2) result.code = text
      if (field.fieldNumber === 3) result.message = text
    }
  }
  return result
}

function emptySnapshot(): RpaAssistantProviderSnapshot {
  return {
    revision: 0,
    serviceUrl: '',
    protocol: 'automatic',
    model: '',
    endpoints: emptyEndpointSet(),
    screenshotPolicy: 'ask',
    conversationRetentionEnabled: false,
    conversationRetentionDays: 0,
    capability: null,
    keyState: 'unconfigured',
    keyMask: '',
    keyCleanupPending: false,
  }
}

function emptyOperationEvent(): RpaAssistantProviderOperationEvent {
  return {
    schemaVersion: 0,
    requestId: '',
    sequence: 0,
    operationKind: '',
    eventType: '',
    started: null,
    textDelta: '',
    toolCallId: '',
    toolArgumentsDelta: '',
    usage: null,
    completed: null,
    error: null,
    cancelledStage: '',
    discovery: null,
    capability: null,
  }
}

function normalizeEndpointSet(input?: Partial<RpaAssistantEndpointSet>): RpaAssistantEndpointSet {
  return { modelsUrl: input?.modelsUrl || '', responsesUrl: input?.responsesUrl || '', chatCompletionsUrl: input?.chatCompletionsUrl || '', messagesUrl: input?.messagesUrl || '' }
}

function emptyEndpointSet(): RpaAssistantEndpointSet {
  return normalizeEndpointSet()
}

function normalizeProtocol(value: string): RpaAssistantProtocol {
  if (value === 'responses' || value === 'chat_completions' || value === 'anthropic_messages') return value
  return 'automatic'
}

function normalizeKeyState(value: string): RpaAssistantKeyState {
  switch (value) {
    case 'available':
    case 'locked':
    case 'denied':
    case 'unavailable':
    case 'memory_only':
    case 'key_missing_after_restart':
      return value
    default:
      return 'unconfigured'
  }
}

function createRpaAssistantRequestId(): string {
  return globalThis.crypto?.randomUUID?.() || `rpa-provider-${Date.now().toString(36)}-${Math.random().toString(36).slice(2)}`
}
