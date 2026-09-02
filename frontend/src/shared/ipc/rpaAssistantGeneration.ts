import {
  METHOD_RPA_ASSISTANT_ADMISSION_REVOKE,
  METHOD_RPA_ASSISTANT_CLARIFICATION_SUBMIT,
  METHOD_RPA_ASSISTANT_COMMITTED_RESULT_GET,
  METHOD_RPA_ASSISTANT_COMMIT_WORKFLOW_PATCH,
  METHOD_RPA_ASSISTANT_GENERATION_CANCEL,
  METHOD_RPA_ASSISTANT_GENERATION_START,
  METHOD_RPA_ASSISTANT_PATCH_VALIDATE,
  METHOD_RPA_ASSISTANT_SCREENSHOT_AUTHORIZATION_ISSUE,
  METHOD_RPA_ASSISTANT_SCREENSHOT_AUTHORIZATION_REVOKE,
  METHOD_RPA_ASSISTANT_SESSION_CLOSE,
} from './envelope'
import {
  WireType,
  concatBytes,
  decodeString,
  decodeVarintField,
  encodeBoolField,
  encodeInt32Field,
  encodeStringField,
  readFields,
} from './protobuf'
import { ProtoIpcClient } from './transport'

export const RPA_ASSISTANT_GENERATION_EVENT = 'rpa:assistant:generation-event'
export const RPA_ASSISTANT_GENERATION_SCHEMA_VERSION = 1

const client = new ProtoIpcClient()

export type RpaAssistantTaskSpec = {
  outcome: string
  startingState: string
  inputs: string[]
  operations: string[]
  expectedOutput: string
  stopCondition: string
  constraints: string[]
  prohibitedEffects: string[]
}

export type RpaAssistantClarificationQuestion = {
  questionId: string
  prompt: string
  answerKind: 'single_choice' | 'multiple_choice' | 'free_text'
  options: string[]
  blockingReason: string
}

export type RpaAssistantClarification = {
  round: 1 | 2
  questions: RpaAssistantClarificationQuestion[]
}

export type RpaAssistantClarificationAnswer = {
  questionId: string
  values: string[]
}

export type RpaAssistantNodeProjection = {
  id: string
  type: string
  label: string
  x: number
  y: number
}

export type RpaAssistantEdgeProjection = {
  id: string
  source: string
  target: string
  label: string
  condition: string
  edgeType: string
  pathStrategy: string
  description: string
  sourceX: number
  sourceY: number
  targetX: number
  targetY: number
}

export type RpaAssistantNodeChange = {
  id: string
  kind: 'added' | 'updated' | 'moved' | 'removed'
  before?: RpaAssistantNodeProjection
  after?: RpaAssistantNodeProjection
}

export type RpaAssistantEdgeChange = {
  id: string
  kind: 'added' | 'updated' | 'removed'
  before?: RpaAssistantEdgeProjection
  after?: RpaAssistantEdgeProjection
}

export type RpaAssistantValidationFinding = {
  code: string
  severity: string
  message: string
  operationId?: string
  nodeId?: string
  edgeId?: string
  configPath?: string
  action?: string
}

export type RpaAssistantRiskFinding = {
  actionId: string
  risk: 'low' | 'medium' | 'high' | 'prohibited'
  effect: string
  nodeId: string
  nodeType: string
  targetSummary: string
  configPath?: string
}

export type RpaAssistantPreview = {
  nodes: RpaAssistantNodeChange[]
  edges: RpaAssistantEdgeChange[]
  unresolvedRequirements: string[]
  validation: {
    schemaVersion: number
    status: string
    findings: RpaAssistantValidationFinding[]
    applyEnabled: boolean
    blockingReasons: string[]
  }
  risk: {
    level: 'low' | 'medium' | 'high' | 'prohibited'
    findings: RpaAssistantRiskFinding[]
    actionIds: string[]
  }
  idMap: Record<string, string>
  applyEnabled: boolean
  blockingReasons: string[]
}

export type RpaAssistantPatchAdmission = {
  schemaVersion: number
  admissionId: string
  sessionId: string
  requestId: string
  workflowId: string
  state: 'active' | 'committing' | 'committed' | 'rejected' | 'revoked' | 'expired'
  createdAt: string
  expiresAt: string
  baseDefinitionHash: string
  definitionHash: string
  executionHash: string
  snapshotId: string
  catalogHash: string
  catalogVersion: number
  promptVersion: string
  providerVersion: string
  repairScopeId?: string
  repairScopeDigest?: string
  failureChainId?: string
  repairEvidenceDigest?: string
  repairAttempt?: number
  continuationRequired?: boolean
  preview: RpaAssistantPreview
}

export type RpaAssistantCommitResult<TDefinition = unknown> = {
  schemaVersion: number
  admissionId: string
  workflowId: string
  definition: TDefinition
  definitionHash: string
  executionHash: string
  idMap: Record<string, string>
  validation: RpaAssistantPatchAdmission['preview']['validation']
  risk: RpaAssistantPatchAdmission['preview']['risk']
  committedAt: string
  repairRecovery?: {
    defaultRecovery: 'full_rerun'
    resumeSafe: boolean
    resumeReasons: string[]
    checkpointId?: string
    checkpointDigest?: string
    stateDigest?: string
  }
}

export type RpaAssistantGenerationEvent = {
  schemaVersion: number
  sessionId: string
  requestId: string
  sequence: number
	type: 'context' | 'interpretation' | 'clarification' | 'retrieval' | 'generation' | 'draft' | 'correction' | 'validation' | 'admission' | 'usage' | 'cancelled' | 'failed' | 'completed'
  stage: string
  terminal: boolean
  payload: Record<string, unknown>
}

export type RpaAssistantGenerationStartInput = {
  sessionId: string
  requestId: string
  workflowId: string
  profileId: string
  targetId?: string
  snapshotId?: string
  prompt: string
  mode: 'chat' | 'create' | 'modify'
  selectedNodeIds: string[]
  baseDefinition: unknown
  baseDefinitionHash: string
  contextPolicy: {
    includePage: boolean
    includeSelectedGraph: boolean
    includeScreenshot: boolean
  }
  screenshotAuthorizationId?: string
  imageAuthorizationId?: string
}

export type RpaAssistantScreenshotMetadata = {
  imageSha256: string
  mime: 'image/png' | 'image/jpeg'
  width: number
  height: number
  sizeBytes: number
}

export type RpaAssistantScreenshotAuthorization = RpaAssistantScreenshotMetadata & {
  authorizationId: string
  requestId: string
  snapshotId: string
  expiresAt: string
}

export async function startRpaAssistantGeneration(input: RpaAssistantGenerationStartInput): Promise<void> {
  const payload = await client.request(METHOD_RPA_ASSISTANT_GENERATION_START, encodeGenerationStart(input), 15_000)
  assertAccepted(decodeAccepted(payload), input.sessionId, input.requestId)
}

export async function submitRpaAssistantClarification(input: {
  sessionId: string
  requestId: string
  forRequestId: string
  round: number
  answers: RpaAssistantClarificationAnswer[]
}): Promise<void> {
  const payload = await client.request(METHOD_RPA_ASSISTANT_CLARIFICATION_SUBMIT, concatBytes([
    encodeStringField(1, input.sessionId),
    encodeStringField(2, input.requestId),
    encodeStringField(3, input.forRequestId),
    encodeInt32Field(4, input.round),
    encodeStringField(5, JSON.stringify(input.answers)),
  ]), 15_000)
  assertAccepted(decodeAccepted(payload), input.sessionId, input.requestId)
}

export async function cancelRpaAssistantGeneration(sessionId: string, requestId: string): Promise<boolean> {
  const payload = await client.request(METHOD_RPA_ASSISTANT_GENERATION_CANCEL, concatBytes([
    encodeStringField(1, sessionId), encodeStringField(2, requestId),
  ]))
  const response = decodeAccepted(payload)
  return response.sessionId === sessionId && response.requestId === requestId && response.accepted
}

export async function validateRpaAssistantPatch<TDefinition>(admissionId: string, workflowId: string, currentDefinition: TDefinition): Promise<RpaAssistantCommitResult<TDefinition>> {
  return requestCommitResult(METHOD_RPA_ASSISTANT_PATCH_VALIDATE, admissionId, workflowId, currentDefinition)
}

export async function commitRpaAssistantPatch<TDefinition>(admissionId: string, workflowId: string, currentDefinition: TDefinition): Promise<RpaAssistantCommitResult<TDefinition>> {
  return requestCommitResult(METHOD_RPA_ASSISTANT_COMMIT_WORKFLOW_PATCH, admissionId, workflowId, currentDefinition)
}

export async function getRpaAssistantCommittedResult<TDefinition>(admissionId: string): Promise<RpaAssistantCommitResult<TDefinition>> {
  const payload = await client.request(METHOD_RPA_ASSISTANT_COMMITTED_RESULT_GET, concatBytes([
    encodeStringField(1, admissionId), encodeStringField(2, ''),
  ]))
  return decodeCommitResult<TDefinition>(decodeJSONResponse(payload))
}

export async function revokeRpaAssistantAdmission(admissionId: string, reason = 'discard'): Promise<boolean> {
  const payload = await client.request(METHOD_RPA_ASSISTANT_ADMISSION_REVOKE, concatBytes([
    encodeStringField(1, admissionId), encodeStringField(2, reason),
  ]))
  return decodeAccepted(payload).accepted
}

export async function closeRpaAssistantSession(sessionId: string): Promise<void> {
  const payload = await client.request(METHOD_RPA_ASSISTANT_SESSION_CLOSE, encodeStringField(1, sessionId))
  assertAccepted(decodeAccepted(payload), sessionId, '')
}

export async function issueRpaAssistantScreenshotAuthorization(requestId: string, snapshotId: string): Promise<RpaAssistantScreenshotAuthorization> {
  const payload = await client.request(METHOD_RPA_ASSISTANT_SCREENSHOT_AUTHORIZATION_ISSUE, encodeScreenshotAuthorization({
    authorizationId: '', requestId, snapshotId, imageSha256: '', mime: 'image/png', width: 0, height: 0, sizeBytes: 0,
  }))
  return decodeScreenshotAuthorization(decodeJSONResponse(payload))
}

export async function revokeRpaAssistantScreenshotAuthorization(authorizationId: string, requestId = ''): Promise<boolean> {
  const payload = await client.request(METHOD_RPA_ASSISTANT_SCREENSHOT_AUTHORIZATION_REVOKE, encodeScreenshotAuthorization({
    authorizationId, requestId, snapshotId: '', imageSha256: '', mime: 'image/png', width: 0, height: 0, sizeBytes: 0,
  }))
  return decodeAccepted(payload).accepted
}

export function onRpaAssistantGeneration(sessionId: string, callback: (event: RpaAssistantGenerationEvent) => void): () => void {
  const filter = createRpaAssistantGenerationEventFilter(sessionId, callback)
  return client.onEvent(RPA_ASSISTANT_GENERATION_EVENT, event => filter(event.payload))
}

export function createRpaAssistantGenerationEventFilter(sessionId: string, callback: (event: RpaAssistantGenerationEvent) => void): (payload: Uint8Array) => void {
  let lastSequence = 0
  const terminalRequests = new Set<string>()
  return payload => {
    const event = decodeRpaAssistantGenerationEvent(payload)
    if (event.schemaVersion !== RPA_ASSISTANT_GENERATION_SCHEMA_VERSION || event.sessionId !== sessionId) return
    if (event.sequence <= lastSequence || terminalRequests.has(event.requestId)) return
    lastSequence = event.sequence
    callback(event)
    if (event.terminal) {
      terminalRequests.add(event.requestId)
      while (terminalRequests.size > 128) terminalRequests.delete(terminalRequests.values().next().value as string)
    }
  }
}

export function decodeRpaAssistantGenerationEvent(payload: Uint8Array): RpaAssistantGenerationEvent {
  let hasEventType = false
  const result: RpaAssistantGenerationEvent = {
    schemaVersion: 0, sessionId: '', requestId: '', sequence: 0, type: 'failed', stage: '', terminal: false, payload: {},
  }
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
    if (field.fieldNumber === 5) {
      result.type = generationEventType(text)
      hasEventType = true
    }
    if (field.fieldNumber === 6) result.stage = text
    if (field.fieldNumber === 8) result.payload = parseJSONObject(text, 'generation event payload')
  }
  if (!result.sessionId || !result.requestId || !result.sequence || !result.stage || !hasEventType) throw new Error('Assistant generation event is incomplete.')
  return result
}

export function decodePatchAdmission(value: unknown): RpaAssistantPatchAdmission {
  const input = expectObject(value, 'patch admission')
  const repairKeys = 'repairScopeId' in input ? ['repairScopeId', 'repairScopeDigest', 'failureChainId', 'repairEvidenceDigest', 'repairAttempt'] : []
  const continuationKeys = 'continuationRequired' in input ? ['continuationRequired'] : []
  assertExactKeys(input, [
    'schemaVersion', 'admissionId', 'sessionId', 'requestId', 'workflowId', 'state', 'createdAt', 'expiresAt',
    'baseDefinitionHash', 'definitionHash', 'executionHash', 'snapshotId', 'catalogHash', 'catalogVersion',
    'promptVersion', 'providerVersion', ...repairKeys, ...continuationKeys, 'preview',
  ], 'patch admission')
  const admission: RpaAssistantPatchAdmission = {
    schemaVersion: expectNumber(input.schemaVersion, 'schemaVersion'),
    admissionId: expectString(input.admissionId, 'admissionId'),
    sessionId: expectString(input.sessionId, 'sessionId'),
    requestId: expectString(input.requestId, 'requestId'),
    workflowId: expectString(input.workflowId, 'workflowId'),
    state: expectAdmissionState(input.state),
    createdAt: expectString(input.createdAt, 'createdAt'),
    expiresAt: expectString(input.expiresAt, 'expiresAt'),
    baseDefinitionHash: expectHash(input.baseDefinitionHash, 'baseDefinitionHash'),
    definitionHash: expectHash(input.definitionHash, 'definitionHash'),
    executionHash: expectHash(input.executionHash, 'executionHash'),
    snapshotId: input.snapshotId === '' ? '' : expectString(input.snapshotId, 'snapshotId'),
    catalogHash: expectHash(input.catalogHash, 'catalogHash'),
    catalogVersion: expectNumber(input.catalogVersion, 'catalogVersion'),
    promptVersion: expectString(input.promptVersion, 'promptVersion'),
    providerVersion: expectString(input.providerVersion, 'providerVersion'),
    continuationRequired: continuationKeys.length > 0 ? expectBoolean(input.continuationRequired, 'continuationRequired') : false,
    preview: decodePreview(input.preview),
  }
  if (repairKeys.length > 0) {
    admission.repairScopeId = expectString(input.repairScopeId, 'repairScopeId')
    admission.repairScopeDigest = expectHash(input.repairScopeDigest, 'repairScopeDigest')
    admission.failureChainId = expectString(input.failureChainId, 'failureChainId')
    admission.repairEvidenceDigest = expectHash(input.repairEvidenceDigest, 'repairEvidenceDigest')
    admission.repairAttempt = expectNumber(input.repairAttempt, 'repairAttempt')
  }
  return admission
}

export function createRpaAssistantRequestId(prefix = 'rpa-assistant'): string {
  return globalThis.crypto?.randomUUID?.() || `${prefix}-${Date.now().toString(36)}-${Math.random().toString(36).slice(2)}`
}

function encodeGenerationStart(input: RpaAssistantGenerationStartInput): Uint8Array {
  return concatBytes([
    encodeStringField(1, input.sessionId), encodeStringField(2, input.requestId), encodeStringField(3, input.workflowId),
    encodeStringField(4, input.profileId), encodeStringField(5, input.targetId || ''), encodeStringField(6, input.snapshotId || ''),
    encodeStringField(7, input.prompt), encodeStringField(8, input.mode),
    ...input.selectedNodeIds.map(nodeId => encodeStringField(9, nodeId)),
    encodeStringField(10, JSON.stringify(input.baseDefinition)), encodeStringField(11, input.baseDefinitionHash),
    encodeBoolField(12, input.contextPolicy.includePage), encodeBoolField(13, input.contextPolicy.includeSelectedGraph),
    encodeBoolField(14, input.contextPolicy.includeScreenshot), encodeStringField(15, input.screenshotAuthorizationId || ''),
    encodeStringField(16, input.imageAuthorizationId || ''),
  ])
}

function encodeScreenshotAuthorization(input: RpaAssistantScreenshotMetadata & { authorizationId: string; requestId: string; snapshotId: string }): Uint8Array {
  return concatBytes([
    encodeStringField(1, input.authorizationId), encodeStringField(2, input.requestId), encodeStringField(3, input.snapshotId),
    encodeStringField(4, input.imageSha256), encodeStringField(5, input.mime), encodeInt32Field(6, input.width),
    encodeInt32Field(7, input.height), encodeInt32Field(8, input.sizeBytes),
  ])
}

async function requestCommitResult<TDefinition>(method: string, admissionId: string, workflowId: string, currentDefinition: TDefinition): Promise<RpaAssistantCommitResult<TDefinition>> {
  const payload = await client.request(method, concatBytes([
    encodeStringField(1, admissionId), encodeStringField(2, workflowId), encodeStringField(3, JSON.stringify(currentDefinition)),
  ]), 130_000)
  return decodeCommitResult<TDefinition>(decodeJSONResponse(payload))
}

function decodeAccepted(payload: Uint8Array): { sessionId: string; requestId: string; accepted: boolean } {
  const result = { sessionId: '', requestId: '', accepted: false }
  for (const field of readFields(payload)) {
    if (field.fieldNumber === 3 && field.wireType === WireType.Varint) result.accepted = Number(decodeVarintField(field.value)) !== 0
    if (field.wireType !== WireType.LengthDelimited) continue
    const text = decodeString(field.value)
    if (field.fieldNumber === 1) result.sessionId = text
    if (field.fieldNumber === 2) result.requestId = text
  }
  return result
}

function assertAccepted(response: { sessionId: string; requestId: string; accepted: boolean }, sessionId: string, requestId: string) {
  if (!response.accepted || (sessionId && response.sessionId !== sessionId) || (requestId && response.requestId !== requestId)) {
    throw new Error('Assistant operation was not accepted.')
  }
}

function decodeJSONResponse(payload: Uint8Array): unknown {
  let schemaVersion = 0
  let text = ''
  for (const field of readFields(payload)) {
    if (field.fieldNumber === 1 && field.wireType === WireType.Varint) schemaVersion = Number(decodeVarintField(field.value))
    if (field.fieldNumber === 2 && field.wireType === WireType.LengthDelimited) text = decodeString(field.value)
  }
  if (schemaVersion !== RPA_ASSISTANT_GENERATION_SCHEMA_VERSION || !text) throw new Error('Assistant JSON response is invalid.')
  return JSON.parse(text) as unknown
}

function decodeCommitResult<TDefinition>(value: unknown): RpaAssistantCommitResult<TDefinition> {
  const input = expectObject(value, 'commit result')
  const recoveryKeys = 'repairRecovery' in input ? ['repairRecovery'] : []
  assertExactKeys(input, ['schemaVersion', 'admissionId', 'workflowId', 'definition', 'definitionHash', 'executionHash', 'idMap', 'validation', 'risk', 'committedAt', ...recoveryKeys], 'commit result')
  const result: RpaAssistantCommitResult<TDefinition> = {
    schemaVersion: expectNumber(input.schemaVersion, 'schemaVersion'), admissionId: expectString(input.admissionId, 'admissionId'),
    workflowId: expectString(input.workflowId, 'workflowId'), definition: input.definition as TDefinition,
    definitionHash: expectHash(input.definitionHash, 'definitionHash'), executionHash: expectHash(input.executionHash, 'executionHash'),
    idMap: stringRecord(input.idMap), validation: decodeValidation(input.validation), risk: decodeRisk(input.risk),
    committedAt: expectString(input.committedAt, 'committedAt'),
  }
  if (recoveryKeys.length > 0) {
    const recovery = expectObject(input.repairRecovery, 'repairRecovery')
    assertExactKeys(recovery, ['defaultRecovery', 'resumeSafe', 'resumeReasons', ...('checkpointId' in recovery ? ['checkpointId', 'checkpointDigest', 'stateDigest'] : [])], 'repairRecovery')
    result.repairRecovery = {
      defaultRecovery: expectString(recovery.defaultRecovery, 'defaultRecovery') as 'full_rerun',
      resumeSafe: expectBoolean(recovery.resumeSafe, 'resumeSafe'), resumeReasons: stringArray(recovery.resumeReasons),
      checkpointId: typeof recovery.checkpointId === 'string' ? recovery.checkpointId : undefined,
      checkpointDigest: typeof recovery.checkpointDigest === 'string' ? recovery.checkpointDigest : undefined,
      stateDigest: typeof recovery.stateDigest === 'string' ? recovery.stateDigest : undefined,
    }
  }
  return result
}

function decodeScreenshotAuthorization(value: unknown): RpaAssistantScreenshotAuthorization {
  const input = expectObject(value, 'screenshot authorization')
  assertExactKeys(input, ['authorizationId', 'requestId', 'snapshotId', 'imageSha256', 'mime', 'width', 'height', 'sizeBytes', 'expiresAt'], 'screenshot authorization')
  const mime = expectString(input.mime, 'mime')
  if (mime !== 'image/png' && mime !== 'image/jpeg') throw new Error('Screenshot MIME is invalid.')
  return {
    authorizationId: expectString(input.authorizationId, 'authorizationId'), requestId: expectString(input.requestId, 'requestId'),
    snapshotId: expectString(input.snapshotId, 'snapshotId'), imageSha256: expectHash(input.imageSha256, 'imageSha256'), mime,
    width: expectNumber(input.width, 'width'), height: expectNumber(input.height, 'height'), sizeBytes: expectNumber(input.sizeBytes, 'sizeBytes'),
    expiresAt: expectString(input.expiresAt, 'expiresAt'),
  }
}

function decodePreview(value: unknown): RpaAssistantPreview {
  const input = expectObject(value, 'preview')
  return {
    nodes: expectArray(input.nodes, 'nodes') as RpaAssistantNodeChange[], edges: expectArray(input.edges, 'edges') as RpaAssistantEdgeChange[],
    unresolvedRequirements: stringArray(input.unresolvedRequirements), validation: decodeValidation(input.validation),
    risk: decodeRisk(input.risk), idMap: stringRecord(input.idMap), applyEnabled: expectBoolean(input.applyEnabled, 'applyEnabled'),
    blockingReasons: stringArray(input.blockingReasons),
  }
}

function decodeValidation(value: unknown): RpaAssistantPreview['validation'] {
  const input = expectObject(value, 'validation')
  return {
    schemaVersion: expectNumber(input.schemaVersion, 'validation.schemaVersion'), status: expectString(input.status, 'validation.status'),
    findings: expectArray(input.findings, 'validation.findings') as RpaAssistantValidationFinding[],
    applyEnabled: expectBoolean(input.applyEnabled, 'validation.applyEnabled'), blockingReasons: stringArray(input.blockingReasons),
  }
}

function decodeRisk(value: unknown): RpaAssistantPreview['risk'] {
  const input = expectObject(value, 'risk')
  const level = expectString(input.level, 'risk.level')
  if (!['low', 'medium', 'high', 'prohibited'].includes(level)) throw new Error('Risk level is invalid.')
  return { level: level as RpaAssistantPreview['risk']['level'], findings: expectArray(input.findings, 'risk.findings') as RpaAssistantRiskFinding[], actionIds: stringArray(input.actionIds) }
}

function generationEventType(value: string): RpaAssistantGenerationEvent['type'] {
	const allowed: RpaAssistantGenerationEvent['type'][] = ['context', 'interpretation', 'clarification', 'retrieval', 'generation', 'draft', 'correction', 'validation', 'admission', 'usage', 'cancelled', 'failed', 'completed']
  if (!allowed.includes(value as RpaAssistantGenerationEvent['type'])) throw new Error('Assistant generation event type is invalid.')
  return value as RpaAssistantGenerationEvent['type']
}

function parseJSONObject(value: string, label: string): Record<string, unknown> {
  return expectObject(JSON.parse(value || '{}') as unknown, label)
}

function expectObject(value: unknown, label: string): Record<string, unknown> {
  if (!value || typeof value !== 'object' || Array.isArray(value)) throw new Error(`${label} must be an object.`)
  return value as Record<string, unknown>
}

function expectArray(value: unknown, label: string): unknown[] {
  if (!Array.isArray(value)) throw new Error(`${label} must be an array.`)
  return value
}

function expectString(value: unknown, label: string): string {
  if (typeof value !== 'string' || !value) throw new Error(`${label} must be a non-empty string.`)
  return value
}

function expectNumber(value: unknown, label: string): number {
  if (typeof value !== 'number' || !Number.isFinite(value)) throw new Error(`${label} must be a finite number.`)
  return value
}

function expectBoolean(value: unknown, label: string): boolean {
  if (typeof value !== 'boolean') throw new Error(`${label} must be a boolean.`)
  return value
}

function expectHash(value: unknown, label: string): string {
  const text = expectString(value, label)
  if (!/^[0-9a-f]{64}$/.test(text)) throw new Error(`${label} must be a SHA-256 hash.`)
  return text
}

function stringArray(value: unknown): string[] {
  return expectArray(value, 'string array').map(item => expectString(item, 'array item'))
}

function stringRecord(value: unknown): Record<string, string> {
  const input = expectObject(value, 'string record')
  return Object.fromEntries(Object.entries(input).map(([key, item]) => [key, expectString(item, key)]))
}

function expectAdmissionState(value: unknown): RpaAssistantPatchAdmission['state'] {
  const state = expectString(value, 'state')
  if (!['active', 'committing', 'committed', 'rejected', 'revoked', 'expired'].includes(state)) throw new Error('Admission state is invalid.')
  return state as RpaAssistantPatchAdmission['state']
}

function assertExactKeys(input: Record<string, unknown>, keys: string[], label: string) {
  const expected = new Set(keys)
  if (Object.keys(input).some(key => !expected.has(key)) || keys.some(key => !(key in input))) throw new Error(`${label} has missing or unknown fields.`)
}
