import {
  METHOD_RPA_DESIGNER_RUN_PREFLIGHT,
  METHOD_RPA_DESIGNER_TRIAL_PERMIT_ISSUE,
  METHOD_RPA_DESIGNER_TRIAL_PERMIT_REVOKE,
} from './envelope'
import { decodeBrowserActionResponse } from './browser'
import { WireType, decodeString, encodeStringField, readFields } from './protobuf'
import {
  encodeRpaDesignerRunRequest,
  type ProtoRpaDesignerInteractiveRunMode,
  type ProtoRpaDesignerRunInput,
} from './rpaDesigner'
import { ProtoIpcClient, ProtoIpcError } from './transport'

const client = new ProtoIpcClient()

export type RpaDesignerRiskLevel = 'low' | 'medium' | 'high' | 'prohibited'

export type RpaDesignerRiskFinding = {
  actionId: string
  risk: RpaDesignerRiskLevel
  effect: string
  ownerId: string
  callPath: string
  nodeId: string
  nodeType: string
  bindingRole?: string
  configPath?: string
  actionOrdinal: number
  targetSummary: string
}

export type RpaDesignerRunPreflight = {
  preflightId: string
  workflowId: string
  executionHash: string
  runStartHash: string
  riskLevel: RpaDesignerRiskLevel
  findings: RpaDesignerRiskFinding[]
  actionIds: string[]
  reachable: {
    ownerId: string
    callPath: string
    startNodeId: string
    nodeIds: string[]
    executionMode: ProtoRpaDesignerInteractiveRunMode
  }
  profileId: string
  targetId: string
  targetOrigin: string
  mode: ProtoRpaDesignerInteractiveRunMode
  startNodeId: string
  bindingDigest: string
  dependencySnapshotDigest: string
  expiresAt: string
}

export type RpaDesignerTrialPermit = {
  permitId: string
  preflightId: string
  workflowId: string
  executionHash: string
  runStartHash: string
  issuedAt: string
  expiresAt: string
}

export class RpaDesignerTrialError extends Error {
  readonly code: string
  readonly retriable: boolean

  constructor(code: string, message: string, retriable = trialErrorIsRetriable(code)) {
    super(message || code)
    this.name = 'RpaDesignerTrialError'
    this.code = code
    this.retriable = retriable
  }
}

export async function preflightRpaDesignerRun(input: ProtoRpaDesignerRunInput): Promise<RpaDesignerRunPreflight> {
  try {
    const payload = await client.request(METHOD_RPA_DESIGNER_RUN_PREFLIGHT, encodeRpaDesignerRunRequest(input), 30000)
    return decodeRpaDesignerRunPreflightResponse(payload)
  } catch (error) {
    throw toTrialError(error)
  }
}

export async function issueRpaDesignerTrialPermit(preflightId: string): Promise<RpaDesignerTrialPermit> {
  try {
    const payload = await client.request(METHOD_RPA_DESIGNER_TRIAL_PERMIT_ISSUE, encodeRpaDesignerTrialPermitIssueRequest(preflightId), 30000)
    return decodeRpaDesignerTrialPermitIssueResponse(payload)
  } catch (error) {
    throw toTrialError(error)
  }
}

export async function revokeRpaDesignerTrialPermit(permitId: string): Promise<boolean> {
  try {
    const payload = await client.request(METHOD_RPA_DESIGNER_TRIAL_PERMIT_REVOKE, encodeRpaDesignerTrialPermitRevokeRequest(permitId))
    return decodeBrowserActionResponse(payload).ok
  } catch (error) {
    throw toTrialError(error)
  }
}

export const encodeRpaDesignerRunPreflightRequest = encodeRpaDesignerRunRequest

export function encodeRpaDesignerTrialPermitIssueRequest(preflightId: string): Uint8Array {
  return encodeStringField(1, preflightId)
}

export function encodeRpaDesignerTrialPermitRevokeRequest(permitId: string): Uint8Array {
  return encodeStringField(1, permitId)
}

export function decodeRpaDesignerRunPreflightResponse(payload: Uint8Array): RpaDesignerRunPreflight {
  return normalizePreflight(decodeJsonResponse<unknown>(payload, 'Designer preflight response is empty'))
}

export function decodeRpaDesignerTrialPermitIssueResponse(payload: Uint8Array): RpaDesignerTrialPermit {
  return normalizePermit(decodeJsonResponse<unknown>(payload, 'Designer trial permit response is empty'))
}

function decodeJsonResponse<T>(payload: Uint8Array, emptyMessage: string): T {
  let resultJson = ''
  for (const field of readFields(payload)) {
    if (field.fieldNumber === 1 && field.wireType === WireType.LengthDelimited) {
      resultJson = decodeString(field.value)
    }
  }
  if (!resultJson) throw new RpaDesignerTrialError('invalid_trial_response', emptyMessage)
  try {
    return JSON.parse(resultJson) as T
  } catch {
    throw new RpaDesignerTrialError('invalid_trial_response', 'Designer trial response is malformed')
  }
}

function toTrialError(error: unknown): RpaDesignerTrialError {
  if (error instanceof RpaDesignerTrialError) return error
  if (error instanceof ProtoIpcError) return new RpaDesignerTrialError(error.code, error.message)
  if (error instanceof Error) return new RpaDesignerTrialError('trial_request_failed', error.message, true)
  return new RpaDesignerTrialError('trial_request_failed', 'Designer trial request failed', true)
}

function trialErrorIsRetriable(code: string): boolean {
  return code === 'preflight_expired' || code === 'trial_permit_expired' || code === 'trial_permit_mismatched' || code === 'binding_stale' || code === 'authorization_capacity'
}

function normalizePreflight(value: unknown): RpaDesignerRunPreflight {
  const record = objectValue(value)
  const reachable = objectValue(record.reachable)
  const riskLevel = normalizeRiskLevel(record.riskLevel)
  const mode = normalizeMode(record.mode)
  const findings = Array.isArray(record.findings) ? record.findings.map(normalizeFinding) : []
  const result: RpaDesignerRunPreflight = {
    preflightId: textValue(record.preflightId),
    workflowId: textValue(record.workflowId),
    executionHash: textValue(record.executionHash),
    runStartHash: textValue(record.runStartHash),
    riskLevel,
    findings,
    actionIds: stringList(record.actionIds),
    reachable: {
      ownerId: textValue(reachable.ownerId),
      callPath: textValue(reachable.callPath),
      startNodeId: textValue(reachable.startNodeId),
      nodeIds: stringList(reachable.nodeIds),
      executionMode: normalizeMode(reachable.executionMode),
    },
    profileId: textValue(record.profileId),
    targetId: textValue(record.targetId),
    targetOrigin: textValue(record.targetOrigin),
    mode,
    startNodeId: textValue(record.startNodeId),
    bindingDigest: textValue(record.bindingDigest),
    dependencySnapshotDigest: textValue(record.dependencySnapshotDigest),
    expiresAt: textValue(record.expiresAt),
  }
  if (!result.preflightId || !result.workflowId || !result.executionHash || !result.runStartHash || !result.expiresAt) {
    throw new RpaDesignerTrialError('invalid_trial_response', 'Designer preflight response is incomplete')
  }
  return result
}

function normalizeFinding(value: unknown): RpaDesignerRiskFinding {
  const record = objectValue(value)
  const finding: RpaDesignerRiskFinding = {
    actionId: textValue(record.actionId),
    risk: normalizeRiskLevel(record.risk),
    effect: textValue(record.effect),
    ownerId: textValue(record.ownerId),
    callPath: textValue(record.callPath),
    nodeId: textValue(record.nodeId),
    nodeType: textValue(record.nodeType),
    bindingRole: textValue(record.bindingRole) || undefined,
    configPath: textValue(record.configPath) || undefined,
    actionOrdinal: typeof record.actionOrdinal === 'number' && Number.isInteger(record.actionOrdinal) ? record.actionOrdinal : 0,
    targetSummary: textValue(record.targetSummary),
  }
  if (!finding.actionId || !finding.effect || !finding.ownerId || !finding.nodeId) {
    throw new RpaDesignerTrialError('invalid_trial_response', 'Designer risk finding is incomplete')
  }
  return finding
}

function normalizePermit(value: unknown): RpaDesignerTrialPermit {
  const record = objectValue(value)
  const permit = {
    permitId: textValue(record.permitId),
    preflightId: textValue(record.preflightId),
    workflowId: textValue(record.workflowId),
    executionHash: textValue(record.executionHash),
    runStartHash: textValue(record.runStartHash),
    issuedAt: textValue(record.issuedAt),
    expiresAt: textValue(record.expiresAt),
  }
  if (!permit.permitId || !permit.preflightId || !permit.workflowId || !permit.executionHash || !permit.runStartHash || !permit.expiresAt) {
    throw new RpaDesignerTrialError('invalid_trial_response', 'Designer trial permit response is incomplete')
  }
  return permit
}

function normalizeRiskLevel(value: unknown): RpaDesignerRiskLevel {
  if (value === 'low' || value === 'medium' || value === 'high' || value === 'prohibited') return value
  throw new RpaDesignerTrialError('invalid_trial_response', 'Designer risk level is invalid')
}

function normalizeMode(value: unknown): ProtoRpaDesignerInteractiveRunMode {
  if (value === 'workflow' || value === 'from-node' || value === 'single-node') return value
  throw new RpaDesignerTrialError('invalid_trial_response', 'Designer run mode is invalid')
}

function objectValue(value: unknown): Record<string, unknown> {
  return value && typeof value === 'object' && !Array.isArray(value) ? value as Record<string, unknown> : {}
}

function textValue(value: unknown): string {
  return typeof value === 'string' ? value : ''
}

function stringList(value: unknown): string[] {
  return Array.isArray(value) ? value.filter((item): item is string => typeof item === 'string') : []
}
