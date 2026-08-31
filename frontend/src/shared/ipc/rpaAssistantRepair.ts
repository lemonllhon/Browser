import {
  METHOD_RPA_ASSISTANT_DOWNGRADE_PURGE,
  METHOD_RPA_ASSISTANT_REPAIR_CANCEL,
  METHOD_RPA_ASSISTANT_REPAIR_CHECKPOINT_GET,
  METHOD_RPA_ASSISTANT_REPAIR_PREVIEW,
  METHOD_RPA_ASSISTANT_REPAIR_START,
  METHOD_RPA_ASSISTANT_SESSION_CLEAR,
  METHOD_RPA_ASSISTANT_SESSION_LIST,
  METHOD_RPA_ASSISTANT_SESSION_LOAD,
} from './envelope'
import { WireType, concatBytes, decodeString, decodeVarintField, encodeBoolField, encodeInt32Field, encodeStringField, readFields } from './protobuf'
import { ProtoIpcClient } from './transport'
import { decodePatchAdmission, type RpaAssistantPatchAdmission } from './rpaAssistantGeneration'

const client = new ProtoIpcClient()

export const RPA_ASSISTANT_REPAIR_EVENT = 'rpa:assistant:repair-event'
export const RPA_ASSISTANT_REPAIR_SCHEMA_VERSION = 1

export type RpaAssistantFailureCategory = 'selector_missing' | 'selector_ambiguous' | 'selector_stale' | 'timeout' | 'navigation' | 'assertion_condition' | 'input_config' | 'provider_independent_runtime' | 'policy' | 'cancellation' | 'unsupported'

export type RpaAssistantRepairScope = {
  schemaVersion: number
  scopeId: string
  digest: string
  failureChainId: string
  workflowId: string
  baseDefinitionHash: string
  executionHash: string
  catalogVersion: number
  catalogHash: string
  failedRunId: string
  failedStepId: string
  failedNodeId: string
  category: RpaAssistantFailureCategory
  allowedNodeIds: string[]
  allowedEdgeIds: string[]
  attachmentBoundaries: Array<{ sourceNodeId: string; targetNodeId: string; edgeId?: string }>
  operationKinds: string[]
  writablePaths: Record<string, string[]>
  allowedNewNodeTypes: string[]
  allowedNewNodePaths: Record<string, string[]>
  evidenceDigest: string
  issuedAt: string
  expiresAt: string
}

export type RpaAssistantRepairCheckpoint = {
  checkpointId: string
  checkpointDigest: string
  stateDigest: string
  runId: string
  workflowId: string
  executionHash: string
  runStartHash: string
  profileId: string
  targetId: string
  nodeId: string
  nodeHash: string
  predecessorHashes: Record<string, string>
  dependencyDigest: string
  pageBindingSignature: string
	riskLevel: 'low' | 'medium' | 'high'
  stepIndex: number
  state: 'active' | 'claimed' | 'consumed' | 'revoked' | 'expired'
  capturedAt: string
  expiresAt: string
}

export type RpaAssistantRepairPreview = {
  schemaVersion: number
  eligible: boolean
  category: RpaAssistantFailureCategory
  scope: RpaAssistantRepairScope
  evidence: { errorCode: string; categories: string[]; durationMs: number; pageOrigin: string; contextBytes: number; redactionCount: number; neighborNodeCount: number }
  attemptsUsed: number
  attemptsMaximum: number
  exhausted: boolean
  checkpoint?: RpaAssistantRepairCheckpoint
  resumeAvailable: boolean
  defaultRecovery: 'full_rerun'
  snapshotId: string
  screenshotAvailable?: boolean
}

export type RpaAssistantRepairEvent = {
  schemaVersion: number
  sessionId: string
  requestId: string
  sequence: number
  type: 'repair' | 'usage' | 'correction' | 'failed' | 'completed'
  stage: string
  terminal: boolean
  payload: Record<string, unknown>
}

export type RpaAssistantSessionEvent = { requestId: string; globalSequence: number; eventType: string; stage: string; payload?: Record<string, unknown>; provider: string; model: string; protocol: string; usage?: Record<string, unknown>; createdAt: string }
export type RpaAssistantSessionSummary = { sessionId: string; workflowId: string; runId: string; runAvailable: boolean; status: string; redactedUserText: string; redactedAssistantText: string; decision: string; provider: string; model: string; protocol: string; usage?: Record<string, unknown>; definitionHash: string; eventCount: number; sizeBytes: number; createdAt: string; updatedAt: string; expiresAt: string; events?: RpaAssistantSessionEvent[] }
export type RpaAssistantSessionPage = { sessions: RpaAssistantSessionSummary[]; nextBefore?: string }
export type RpaAssistantClearResult = { deletedSessions: number; deletedEvents: number; physicalErasureComplete: boolean; code: string }
export type RpaAssistantDowngradeResult = { code: string; credentialDeleted: boolean; physicalErasureComplete: boolean; privateDirectoryRemoved: boolean; downgradeAllowed: boolean }

export async function previewRpaAssistantRepair<TDefinition>(input: { sessionId: string; requestId: string; workflowId: string; runId: string; stepId: string; profileId: string; baseDefinition: TDefinition }): Promise<RpaAssistantRepairPreview> {
  const payload = await client.request(METHOD_RPA_ASSISTANT_REPAIR_PREVIEW, concatBytes([
    encodeStringField(1, input.sessionId), encodeStringField(2, input.requestId), encodeStringField(3, input.workflowId),
    encodeStringField(4, input.runId), encodeStringField(5, input.stepId), encodeStringField(6, input.profileId), encodeStringField(7, JSON.stringify(input.baseDefinition)),
  ]), 30_000)
  return decodeRepairPreview(decodeJSONResponse(payload))
}

export async function startRpaAssistantRepair<TDefinition>(input: { sessionId: string; requestId: string; scopeId: string; scopeDigest: string; baseDefinition: TDefinition; includeScreenshot: boolean; screenshotAuthorizationId?: string; imageAuthorizationId?: string }): Promise<void> {
  const payload = await client.request(METHOD_RPA_ASSISTANT_REPAIR_START, concatBytes([
    encodeStringField(1, input.sessionId), encodeStringField(2, input.requestId), encodeStringField(3, input.scopeId), encodeStringField(4, input.scopeDigest),
    encodeStringField(5, JSON.stringify(input.baseDefinition)), encodeBoolField(6, input.includeScreenshot), encodeStringField(7, input.screenshotAuthorizationId || ''), encodeStringField(8, input.imageAuthorizationId || ''),
  ]), 15_000)
  if (!decodeAccepted(payload)) throw new Error('Repair operation was not accepted.')
}

export async function cancelRpaAssistantRepair(sessionId: string, requestId: string): Promise<boolean> {
  const payload = await client.request(METHOD_RPA_ASSISTANT_REPAIR_CANCEL, concatBytes([encodeStringField(1, sessionId), encodeStringField(2, requestId)]))
  return decodeAccepted(payload)
}

export async function validateRpaAssistantRepairCheckpoint(input: { checkpointId: string; checkpointDigest: string; profileId: string; targetId: string }): Promise<RpaAssistantRepairCheckpoint> {
  const payload = await client.request(METHOD_RPA_ASSISTANT_REPAIR_CHECKPOINT_GET, concatBytes([
    encodeStringField(1, input.checkpointId), encodeStringField(2, input.checkpointDigest), encodeStringField(3, input.profileId), encodeStringField(4, input.targetId),
  ]))
  return decodeJSONResponse(payload) as RpaAssistantRepairCheckpoint
}

export function onRpaAssistantRepair(sessionId: string, requestId: string, callback: (event: RpaAssistantRepairEvent) => void): () => void {
  let lastSequence = 0
  let terminal = false
  return client.onEvent(RPA_ASSISTANT_REPAIR_EVENT, event => {
    if (terminal) return
    const decoded = decodeRpaAssistantRepairEvent(event.payload)
    if (decoded.sessionId !== sessionId || decoded.requestId !== requestId || decoded.sequence <= lastSequence) return
    lastSequence = decoded.sequence
    callback(decoded)
    if (decoded.terminal) terminal = true
  })
}

export async function listRpaAssistantSessions(before = '', limit = 50): Promise<RpaAssistantSessionPage> {
  const payload = await client.request(METHOD_RPA_ASSISTANT_SESSION_LIST, concatBytes([encodeStringField(1, before), encodeInt32Field(2, limit)]))
  const value = decodeJSONResponse(payload) as RpaAssistantSessionPage
  return { sessions: Array.isArray(value.sessions) ? value.sessions : [], nextBefore: value.nextBefore }
}

export async function loadRpaAssistantSession(sessionId: string): Promise<RpaAssistantSessionSummary> {
  const payload = await client.request(METHOD_RPA_ASSISTANT_SESSION_LOAD, encodeStringField(1, sessionId))
  return decodeJSONResponse(payload) as RpaAssistantSessionSummary
}

export async function clearRpaAssistantSessions(): Promise<RpaAssistantClearResult> {
  const payload = await client.request(METHOD_RPA_ASSISTANT_SESSION_CLEAR, encodeBoolField(1, true), 30_000)
  return decodeJSONResponse(payload) as RpaAssistantClearResult
}

export async function purgeRpaAssistantForDowngrade(confirmation: string): Promise<RpaAssistantDowngradeResult> {
  const payload = await client.request(METHOD_RPA_ASSISTANT_DOWNGRADE_PURGE, encodeStringField(1, confirmation), 30_000)
  return decodeJSONResponse(payload) as RpaAssistantDowngradeResult
}

export function decodeRpaAssistantRepairEvent(payload: Uint8Array): RpaAssistantRepairEvent {
  const result: RpaAssistantRepairEvent = { schemaVersion: 0, sessionId: '', requestId: '', sequence: 0, type: 'failed', stage: '', terminal: false, payload: {} }
  for (const field of readFields(payload)) {
    if (field.wireType === WireType.Varint) {
      const value = Number(decodeVarintField(field.value))
      if (field.fieldNumber === 1) result.schemaVersion = value
      if (field.fieldNumber === 4) result.sequence = value
      if (field.fieldNumber === 7) result.terminal = value !== 0
      continue
    }
    if (field.wireType !== WireType.LengthDelimited) continue
    const text = decodeString(field.value)
    if (field.fieldNumber === 2) result.sessionId = text
    if (field.fieldNumber === 3) result.requestId = text
    if (field.fieldNumber === 5) result.type = text as RpaAssistantRepairEvent['type']
    if (field.fieldNumber === 6) result.stage = text
    if (field.fieldNumber === 8) result.payload = JSON.parse(text || '{}') as Record<string, unknown>
  }
  if (result.schemaVersion !== RPA_ASSISTANT_REPAIR_SCHEMA_VERSION || !result.sessionId || !result.requestId || !result.sequence || !result.stage) throw new Error('Repair event is invalid.')
  return result
}

export function admissionFromRepairEvent(event: RpaAssistantRepairEvent): RpaAssistantPatchAdmission | null {
  return event.payload.admission ? decodePatchAdmission(event.payload.admission) : null
}

function decodeRepairPreview(value: unknown): RpaAssistantRepairPreview {
  const preview = value as RpaAssistantRepairPreview
  if (!preview || preview.schemaVersion !== RPA_ASSISTANT_REPAIR_SCHEMA_VERSION || !preview.scope?.scopeId || !preview.scope?.digest || !Array.isArray(preview.scope.allowedNodeIds) || !Array.isArray(preview.evidence?.categories)) throw new Error('Repair preview is invalid.')
  return preview
}

function decodeJSONResponse(payload: Uint8Array): unknown {
  let schemaVersion = 0
  let text = ''
  for (const field of readFields(payload)) {
    if (field.fieldNumber === 1 && field.wireType === WireType.Varint) schemaVersion = Number(decodeVarintField(field.value))
    if (field.fieldNumber === 2 && field.wireType === WireType.LengthDelimited) text = decodeString(field.value)
  }
  if (schemaVersion !== RPA_ASSISTANT_REPAIR_SCHEMA_VERSION || !text) throw new Error('Assistant JSON response is invalid.')
  return JSON.parse(text) as unknown
}

function decodeAccepted(payload: Uint8Array): boolean {
  for (const field of readFields(payload)) {
    if (field.fieldNumber === 3 && field.wireType === WireType.Varint) return Number(decodeVarintField(field.value)) !== 0
  }
  return false
}
