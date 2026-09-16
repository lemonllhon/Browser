import {
  METHOD_BROWSER_PROXY_BATCH_CHECK_IP_HEALTH,
  METHOD_BROWSER_PROXY_BATCH_TEST_SPEED,
METHOD_BROWSER_PROXY_CHECK_IP_HEALTH,
  METHOD_BROWSER_PROXY_GET_MANUAL_IP_HEALTH_RESULT,
  METHOD_BROWSER_PROXY_FETCH_CLASH_BY_URL,
  METHOD_BROWSER_PROXY_GROUP_LIST,
  METHOD_BROWSER_PROXY_LIST,
  METHOD_BROWSER_PROXY_PREVIEW_BATCH_CHECK_IP_HEALTH,
  METHOD_BROWSER_PROXY_PREVIEW_BATCH_TEST_SPEED,
  METHOD_BROWSER_PROXY_ROUTE_DELETE,
  METHOD_BROWSER_PROXY_ROUTE_LIST,
  METHOD_BROWSER_PROXY_ROUTE_SAVE,
  METHOD_BROWSER_PROXY_SAVE,
  METHOD_BROWSER_PROXY_TEST_CONNECTIVITY,
  METHOD_BROWSER_PROXY_TEST_REAL_CONNECTIVITY,
  METHOD_BROWSER_PROXY_TEST_SPEED,
  METHOD_BROWSER_PROXY_VALIDATE_CONFIG,
  METHOD_BROWSER_PROXY_SOURCE_POLICY_LIST,
  METHOD_BROWSER_PROXY_SOURCE_POLICY_SAVE,
  METHOD_BROWSER_PROXY_SOURCE_POLICY_DELETE,
  METHOD_BROWSER_PROXY_SOURCE_QUARANTINE_LIST,
  METHOD_BROWSER_PROXY_SOURCE_QUARANTINE_RECOVER,
  METHOD_BROWSER_PROXY_SOURCE_QUARANTINE_RETRY,
  METHOD_BROWSER_PROXY_SOURCE_REFRESH,
  METHOD_BROWSER_PROXY_MAINTENANCE_CONFIG_GET,
  METHOD_BROWSER_PROXY_MAINTENANCE_CONFIG_SAVE,
  METHOD_BROWSER_PROXY_MAINTENANCE_RUN_ONCE,
} from './envelope'
import {
  WireType,
  concatBytes,
  decodeString,
  decodeVarintField,
  encodeBoolField,
  encodeBytesField,
  encodeInt32Field,
  encodeStringField,
  readFields,
} from './protobuf'
import { ProtoIpcClient } from './transport'
import { decodeProtoJSONObject, type ProtoJSONObject } from './json'
import { decodeBrowserActionResponse } from './browser'

const proxyProtoClient = new ProtoIpcClient()

export type ProtoBrowserProxy = {
  launchStatus?: string
  launchCheckedAt?: string
  proxyId: string
  proxyName: string
  proxyConfig: string
  dnsServers?: string
  groupName?: string
  sortOrder?: number
  sourceId?: string
  sourceUrl?: string
  sourceDisplayName?: string
  sourceNamePrefix?: string
  sourceFilterJson?: string
  sourceAutoRefresh?: boolean
  sourceRefreshIntervalM?: number
  sourceLastRefreshAt?: string
  lastLatencyMs?: number
  lastTestOk?: boolean
  lastTestedAt?: string
  lastIPHealthJson?: string
  probePolicyJson?: string
  lastProbeMetaJson?: string
  allowAutoProbeFront?: boolean
}

export type ProtoBrowserProxyRouteRule = {
  ruleId: string
  pattern: string
  targetType: 'proxy_id' | 'country' | 'direct' | string
  proxyId?: string
  proxyIds?: string[]
  country?: string
  fallbackCountry?: string
  enabled: boolean
}

export type ProtoBrowserProxyRoute = {
  routeId: string
  routeName: string
  enabled: boolean
  mode?: 'split' | 'chain' | 'hybrid' | string
  chain?: {
    frontTargetType: 'proxy_id' | 'country' | string
    frontProxyIds?: string[]
    frontCountry?: string
    finalProxyId: string
  }
  defaultTargetType: 'proxy_id' | 'country' | 'direct' | string
  defaultProxyId?: string
  defaultCountry?: string
  defaultFallbackCountry?: string
  rules: ProtoBrowserProxyRouteRule[]
  createdAt?: string
  updatedAt?: string
}

export type ProtoClashImportURLResult = {
  url: string
  content: string
  proxyCount: number
  dnsServers?: string
  suggestedGroup?: string
}

export type ProtoProxyValidationResult = {
  supported: boolean
  errorMsg: string
}

export type ProtoProxyTestResult = {
  proxyId: string
  ok: boolean
  latencyMs: number
  error: string
  status: string
  probeMode: string
  actualFrontProxyId: string
  frontSelection: string
  failureStage: string
}

export type ProtoProxyPreviewTestInput = {
  proxyId: string
  proxyConfig: string
  probePolicyJson?: string
}

export type ProtoProxyIPHealthResult = {
  proxyId: string
  probeRunId: string
  ok: boolean
  source: string
  error: string
  ip: string
  fraudScore: number
  isResidential: boolean
  isBroadcast: boolean
  country: string
  region: string
  city: string
  asOrganization: string
  rawData: ProtoJSONObject
  updatedAt: string
  status: string
  probeMode: string
  actualFrontProxyId: string
  frontSelection: string
  failureStage: string
}

export type ProtoBrowserProxySourcePolicy = {
  sourceId: string
  probePolicyJson: string
  fetchPolicyJson: string
  updatedAt: string
}

export type ProtoBrowserProxySourceQuarantine = {
  sourceId: string
  nodeKey: string
  proxyName: string
  configHash: string
  reason: string
  firstFailedAt: string
  lastFailedAt: string
  retryAfter: string
}

export type ProtoBrowserProxyMaintenanceConfig = {
  enabled: boolean
  intervalM: number
  autoDelete: boolean
  updatedAt?: string
}

export async function listBrowserProxies(groupName = ''): Promise<ProtoBrowserProxy[]> {
  const payload = await proxyProtoClient.request(METHOD_BROWSER_PROXY_LIST, encodeBrowserProxyListRequest({ groupName }))
  return decodeBrowserProxyListResponse(payload).proxies
}

export async function listBrowserProxyGroups(): Promise<string[]> {
  const payload = await proxyProtoClient.request(METHOD_BROWSER_PROXY_GROUP_LIST, new Uint8Array())
  return decodeBrowserProxyGroupListResponse(payload).groups
}

export async function saveBrowserProxies(proxies: ProtoBrowserProxy[]): Promise<boolean> {
  const payload = await proxyProtoClient.request(METHOD_BROWSER_PROXY_SAVE, encodeBrowserProxySaveRequest({ proxies: normalizeBrowserProxies(proxies) }))
  return decodeBrowserActionResponse(payload).ok
}

export async function listBrowserProxyRoutes(): Promise<ProtoBrowserProxyRoute[]> {
  const payload = await proxyProtoClient.request(METHOD_BROWSER_PROXY_ROUTE_LIST, new Uint8Array())
  return decodeBrowserProxyRouteListResponse(payload).routes
}

export async function saveBrowserProxyRoutes(routes: ProtoBrowserProxyRoute[]): Promise<boolean> {
  const payload = await proxyProtoClient.request(METHOD_BROWSER_PROXY_ROUTE_SAVE, encodeBrowserProxyRouteSaveRequest({ routes }))
  return decodeBrowserActionResponse(payload).ok
}

export async function deleteBrowserProxyRoute(routeId: string): Promise<boolean> {
  const payload = await proxyProtoClient.request(METHOD_BROWSER_PROXY_ROUTE_DELETE, encodeBrowserProxyRouteDeleteRequest({ routeId }))
  return decodeBrowserActionResponse(payload).ok
}

export async function fetchClashImportFromURL(targetURL: string, fetchPolicyJson = ''): Promise<ProtoClashImportURLResult> {
  const payload = await proxyProtoClient.request(METHOD_BROWSER_PROXY_FETCH_CLASH_BY_URL, encodeBrowserProxyFetchClashByURLRequest({ url: targetURL, fetchPolicyJson }), 30000)
  return decodeBrowserProxyFetchClashByURLResponse(payload)
}

export async function validateProxyConfig(proxyConfig: string, proxyId: string): Promise<ProtoProxyValidationResult> {
  const payload = await proxyProtoClient.request(METHOD_BROWSER_PROXY_VALIDATE_CONFIG, encodeBrowserProxyValidateConfigRequest({ proxyConfig, proxyId }))
  return decodeBrowserProxyValidateConfigResponse(payload)
}

export async function testProxyConnectivity(proxyId: string, proxyConfig: string): Promise<ProtoProxyTestResult> {
  const payload = await proxyProtoClient.request(METHOD_BROWSER_PROXY_TEST_CONNECTIVITY, encodeBrowserProxyTestRequest({ proxyId, proxyConfig }), 30000)
  return decodeBrowserProxyTestResult(payload)
}

export async function testProxyRealConnectivity(proxyId: string): Promise<ProtoProxyTestResult> {
  const payload = await proxyProtoClient.request(METHOD_BROWSER_PROXY_TEST_REAL_CONNECTIVITY, encodeBrowserProxyTestRequest({ proxyId }), 30000)
  return decodeBrowserProxyTestResult(payload)
}

export async function testBrowserProxySpeed(proxyId: string): Promise<ProtoProxyTestResult> {
  const payload = await proxyProtoClient.request(METHOD_BROWSER_PROXY_TEST_SPEED, encodeBrowserProxyTestRequest({ proxyId }), 30000)
  return decodeBrowserProxyTestResult(payload)
}

export async function testBrowserProxyBatchSpeed(proxyIds: string[], concurrency = 6, trigger = 'unknown'): Promise<ProtoProxyTestResult[]> {
  const payload = await proxyProtoClient.request(
    METHOD_BROWSER_PROXY_BATCH_TEST_SPEED,
    encodeBrowserProxyIDListRequest({ proxyIds, concurrency, trigger }),
    proxyBatchRequestTimeout(proxyIds.length, 45_000),
  )
  return decodeBrowserProxyTestResultListResponse(payload).results
}

export async function testBrowserProxyPreviewBatchSpeed(items: ProtoProxyPreviewTestInput[], concurrency = 6): Promise<ProtoProxyTestResult[]> {
  const payload = await proxyProtoClient.request(METHOD_BROWSER_PROXY_PREVIEW_BATCH_TEST_SPEED, encodeBrowserProxyPreviewTestRequest({ items, concurrency }), proxyBatchRequestTimeout(items.length, 45_000))
  return decodeBrowserProxyTestResultListResponse(payload).results
}

export async function checkBrowserProxyIPHealth(proxyId: string, probeRunId = ''): Promise<ProtoProxyIPHealthResult> {
  const payload = await proxyProtoClient.request(METHOD_BROWSER_PROXY_CHECK_IP_HEALTH, encodeBrowserProxyTestRequest({ proxyId, probeRunId }), 30000)
  return decodeBrowserProxyIPHealthResult(payload)
}

export async function getBrowserProxyManualIPHealthResult(proxyId: string, probeRunId = ''): Promise<ProtoProxyIPHealthResult> {
  const payload = await proxyProtoClient.request(METHOD_BROWSER_PROXY_GET_MANUAL_IP_HEALTH_RESULT, encodeBrowserProxyTestRequest({ proxyId, probeRunId }), 15000)
  return decodeBrowserProxyIPHealthResult(payload)
}

export async function checkBrowserProxyBatchIPHealth(proxyIds: string[], concurrency = 4, trigger = 'unknown'): Promise<ProtoProxyIPHealthResult[]> {
  const payload = await proxyProtoClient.request(
    METHOD_BROWSER_PROXY_BATCH_CHECK_IP_HEALTH,
    encodeBrowserProxyIDListRequest({ proxyIds, concurrency, trigger }),
    proxyBatchRequestTimeout(proxyIds.length, 65_000),
  )
  return decodeBrowserProxyIPHealthResultListResponse(payload).results
}

export async function checkBrowserProxyPreviewBatchIPHealth(items: ProtoProxyPreviewTestInput[], concurrency = 4): Promise<ProtoProxyIPHealthResult[]> {
  const payload = await proxyProtoClient.request(METHOD_BROWSER_PROXY_PREVIEW_BATCH_CHECK_IP_HEALTH, encodeBrowserProxyPreviewTestRequest({ items, concurrency }), proxyBatchRequestTimeout(items.length, 65_000))
  return decodeBrowserProxyIPHealthResultListResponse(payload).results
}

export function onBrowserProxySpeedResult(callback: (result: ProtoProxyTestResult) => void): () => void {
  return proxyProtoClient.onEvent('proxy:speed:result', event => callback(decodeBrowserProxyTestResult(event.payload)))
}

export function onBrowserProxyIPHealthResult(callback: (result: ProtoProxyIPHealthResult) => void): () => void {
  return proxyProtoClient.onEvent('proxy:iphealth:result', event => callback(decodeBrowserProxyIPHealthResult(event.payload)))
}

export function onBrowserProxyPreviewSpeedResult(callback: (result: ProtoProxyTestResult) => void): () => void {
  return proxyProtoClient.onEvent('proxy:preview:speed:result', event => callback(decodeBrowserProxyTestResult(event.payload)))
}

export function onBrowserProxyPreviewIPHealthResult(callback: (result: ProtoProxyIPHealthResult) => void): () => void {
  return proxyProtoClient.onEvent('proxy:preview:iphealth:result', event => callback(decodeBrowserProxyIPHealthResult(event.payload)))
}

export function encodeBrowserProxyListRequest(message: { groupName?: string }): Uint8Array {
  return concatBytes([encodeStringField(1, message.groupName ?? '')])
}

export function encodeBrowserProxySaveRequest(message: { proxies: ProtoBrowserProxy[] }): Uint8Array {
  const proxies = Array.isArray(message.proxies) ? message.proxies : []
  return concatBytes(proxies.map(item => encodeBytesField(1, encodeBrowserProxy(normalizeBrowserProxy(item)))))
}

export async function listBrowserProxySourcePolicies(): Promise<ProtoBrowserProxySourcePolicy[]> {
  const payload = await proxyProtoClient.request(METHOD_BROWSER_PROXY_SOURCE_POLICY_LIST, new Uint8Array())
  return decodeBrowserProxySourcePolicyListResponse(payload)
}

export async function saveBrowserProxySourcePolicy(policy: ProtoBrowserProxySourcePolicy): Promise<ProtoBrowserProxySourcePolicy> {
  const payload = await proxyProtoClient.request(METHOD_BROWSER_PROXY_SOURCE_POLICY_SAVE, encodeBytesField(1, encodeBrowserProxySourcePolicy(policy)))
  return decodeBrowserProxySourcePolicy(payload)
}

export async function deleteBrowserProxySourcePolicy(sourceId: string): Promise<boolean> {
  const payload = await proxyProtoClient.request(METHOD_BROWSER_PROXY_SOURCE_POLICY_DELETE, encodeBrowserProxySourceRequest(sourceId))
  return decodeBrowserActionResponse(payload).ok
}

export async function listBrowserProxySourceQuarantine(sourceId = ''): Promise<ProtoBrowserProxySourceQuarantine[]> {
  const payload = await proxyProtoClient.request(METHOD_BROWSER_PROXY_SOURCE_QUARANTINE_LIST, encodeBrowserProxySourceRequest(sourceId))
  return decodeBrowserProxySourceQuarantineListResponse(payload)
}

export async function recoverBrowserProxySourceQuarantine(sourceId: string, nodeKey: string): Promise<boolean> {
  const payload = await proxyProtoClient.request(METHOD_BROWSER_PROXY_SOURCE_QUARANTINE_RECOVER, encodeBrowserProxySourceRequest(sourceId, nodeKey))
  return decodeBrowserActionResponse(payload).ok
}

export async function retryBrowserProxySourceQuarantine(sourceId: string, nodeKey: string): Promise<boolean> {
  const payload = await proxyProtoClient.request(METHOD_BROWSER_PROXY_SOURCE_QUARANTINE_RETRY, encodeBrowserProxySourceRequest(sourceId, nodeKey), 120_000)
  return decodeBrowserActionResponse(payload).ok
}

export async function refreshBrowserProxySource(sourceId: string): Promise<boolean> {
  const payload = await proxyProtoClient.request(METHOD_BROWSER_PROXY_SOURCE_REFRESH, encodeBrowserProxySourceRequest(sourceId), 120_000)
  return decodeBrowserActionResponse(payload).ok
}

export async function getBrowserProxyMaintenanceConfig(): Promise<ProtoBrowserProxyMaintenanceConfig> {
  const payload = await proxyProtoClient.request(METHOD_BROWSER_PROXY_MAINTENANCE_CONFIG_GET, new Uint8Array())
  return decodeBrowserProxyMaintenanceConfig(payload)
}

export async function saveBrowserProxyMaintenanceConfig(config: ProtoBrowserProxyMaintenanceConfig): Promise<ProtoBrowserProxyMaintenanceConfig> {
  const payload = await proxyProtoClient.request(METHOD_BROWSER_PROXY_MAINTENANCE_CONFIG_SAVE, encodeBytesField(1, encodeBrowserProxyMaintenanceConfig(config)))
  return decodeBrowserProxyMaintenanceConfig(payload)
}

export async function runBrowserProxyMaintenanceOnce(): Promise<boolean> {
  const payload = await proxyProtoClient.request(METHOD_BROWSER_PROXY_MAINTENANCE_RUN_ONCE, new Uint8Array())
  return decodeBrowserActionResponse(payload).ok
}

export function encodeBrowserProxyRouteSaveRequest(message: { routes: ProtoBrowserProxyRoute[] }): Uint8Array {
  const routes = Array.isArray(message.routes) ? message.routes : []
  return concatBytes(routes.map(route => encodeBytesField(1, encodeBrowserProxyRoute(route))))
}

export function encodeBrowserProxyRouteDeleteRequest(message: { routeId: string }): Uint8Array {
  return encodeStringField(1, message.routeId)
}

export function encodeBrowserProxyRoute(route: ProtoBrowserProxyRoute): Uint8Array {
  return concatBytes([
    encodeStringField(1, route.routeId),
    encodeStringField(2, route.routeName),
    encodeBoolField(3, route.enabled),
    encodeStringField(4, route.defaultTargetType),
    encodeStringField(5, route.defaultProxyId ?? ''),
    encodeStringField(6, route.defaultCountry ?? ''),
    encodeStringField(7, JSON.stringify(route.rules ?? [])),
    encodeStringField(8, route.createdAt ?? ''),
    encodeStringField(9, route.updatedAt ?? ''),
    encodeStringField(10, route.defaultFallbackCountry ?? ''),
    encodeStringField(11, route.mode ?? 'split'),
    encodeStringField(12, JSON.stringify(route.chain ?? {})),
  ])
}

export function encodeBrowserProxyFetchClashByURLRequest(message: { url: string; fetchPolicyJson?: string }): Uint8Array {
  return concatBytes([encodeStringField(1, message.url), encodeStringField(2, message.fetchPolicyJson ?? '')])
}

export function encodeBrowserProxyValidateConfigRequest(message: { proxyConfig: string; proxyId: string }): Uint8Array {
  return concatBytes([
    encodeStringField(1, message.proxyConfig),
    encodeStringField(2, message.proxyId),
  ])
}

export function encodeBrowserProxyTestRequest(message: { proxyId: string; proxyConfig?: string; probeRunId?: string }): Uint8Array {
  return concatBytes([
    encodeStringField(1, message.proxyId),
    encodeStringField(2, message.proxyConfig ?? ''),
    encodeStringField(3, message.probeRunId ?? ''),
  ])
}

function proxyBatchRequestTimeout(itemCount: number, perItemMs: number): number {
  const estimated = Math.max(0, itemCount) * perItemMs + 60_000
  return Math.min(30 * 60_000, Math.max(120_000, estimated))
}

export function encodeBrowserProxyIDListRequest(message: { proxyIds: string[]; concurrency: number; trigger?: string }): Uint8Array {
  return concatBytes([
    ...message.proxyIds.map(proxyId => encodeStringField(1, proxyId)),
    encodeInt32Field(2, message.concurrency),
    encodeStringField(3, message.trigger || ''),
  ])
}

export function encodeBrowserProxyPreviewTestRequest(message: { items: ProtoProxyPreviewTestInput[]; concurrency: number }): Uint8Array {
  return concatBytes([
    ...message.items.map(item => encodeBytesField(1, encodeBrowserProxyPreviewTestInput(item))),
    encodeInt32Field(2, message.concurrency),
  ])
}

export function encodeBrowserProxyPreviewTestInput(message: ProtoProxyPreviewTestInput): Uint8Array {
  return concatBytes([
    encodeStringField(1, message.proxyId),
    encodeStringField(2, message.proxyConfig),
    encodeStringField(3, message.probePolicyJson ?? ''),
  ])
}

export function encodeBrowserProxy(proxy: ProtoBrowserProxy): Uint8Array {
  const item = normalizeBrowserProxy(proxy)
  return concatBytes([
    encodeStringField(1, item.proxyId),
    encodeStringField(2, item.proxyName),
    encodeStringField(3, item.proxyConfig),
    encodeStringField(4, item.dnsServers ?? ''),
    encodeStringField(5, item.groupName ?? ''),
    encodeInt32Field(6, item.sortOrder ?? 0),
    encodeStringField(7, item.sourceId ?? ''),
    encodeStringField(8, item.sourceUrl ?? ''),
    encodeStringField(9, item.sourceNamePrefix ?? ''),
    encodeStringField(10, item.sourceFilterJson ?? ''),
    encodeBoolField(11, item.sourceAutoRefresh === true),
    encodeInt32Field(12, item.sourceRefreshIntervalM ?? 0),
    encodeStringField(13, item.sourceLastRefreshAt ?? ''),
    encodeStringField(18, item.probePolicyJson ?? '{"mode":"inherit"}'),
    encodeStringField(19, item.lastProbeMetaJson ?? ''),
    encodeBoolField(20, item.allowAutoProbeFront !== false),
    encodeStringField(21, item.sourceDisplayName ?? ''),
  ])
}

function normalizeBrowserProxies(proxies: ProtoBrowserProxy[]): ProtoBrowserProxy[] {
  if (!Array.isArray(proxies)) {
    return []
  }
  return proxies.map(normalizeBrowserProxy)
}

function normalizeBrowserProxy(proxy: ProtoBrowserProxy): ProtoBrowserProxy {
  const item = proxy || ({} as ProtoBrowserProxy)
  const sourceUrl = normalizeString(item.sourceUrl)
  const sourceAutoRefresh = sourceUrl !== '' && item.sourceAutoRefresh === true
  return {
    proxyId: normalizeString(item.proxyId),
    proxyName: normalizeString(item.proxyName),
    proxyConfig: normalizeString(item.proxyConfig),
    dnsServers: normalizeOptionalString(item.dnsServers),
    groupName: normalizeOptionalString(item.groupName),
    sortOrder: normalizeInt32(item.sortOrder),
    sourceId: sourceUrl ? normalizeOptionalString(item.sourceId) : undefined,
    sourceUrl: sourceUrl || undefined,
    sourceDisplayName: sourceUrl ? normalizeOptionalString(item.sourceDisplayName) : undefined,
    sourceNamePrefix: sourceUrl ? normalizeOptionalString(item.sourceNamePrefix) : undefined,
    sourceFilterJson: sourceUrl ? normalizeOptionalString(item.sourceFilterJson) : undefined,
    sourceAutoRefresh,
    sourceRefreshIntervalM: sourceAutoRefresh ? normalizeInt32(item.sourceRefreshIntervalM) : 0,
    sourceLastRefreshAt: sourceUrl ? normalizeOptionalString(item.sourceLastRefreshAt) : undefined,
    probePolicyJson: normalizeOptionalString(item.probePolicyJson) || '{"mode":"inherit"}',
    lastProbeMetaJson: normalizeOptionalString(item.lastProbeMetaJson),
    allowAutoProbeFront: item.allowAutoProbeFront !== false,
  }
}

function normalizeString(value: unknown): string {
  return typeof value === 'string' ? value.trim() : ''
}

function normalizeOptionalString(value: unknown): string | undefined {
  const text = normalizeString(value)
  return text || undefined
}

function normalizeInt32(value: unknown): number {
  const number = typeof value === 'number' ? value : Number(value)
  if (!Number.isFinite(number)) {
    return 0
  }
  return Math.max(-2147483648, Math.min(2147483647, Math.trunc(number)))
}

export function decodeBrowserProxyFetchClashByURLResponse(payload: Uint8Array): ProtoClashImportURLResult {
  const result: ProtoClashImportURLResult = {
    url: '',
    content: '',
    proxyCount: 0,
  }

  for (const field of readFields(payload)) {
    if (field.wireType === WireType.LengthDelimited) {
      const text = decodeString(field.value)
      switch (field.fieldNumber) {
        case 1:
          result.url = text
          break
        case 2:
          result.content = text
          break
        case 4:
          result.dnsServers = text
          break
        case 5:
          result.suggestedGroup = text
          break
      }
      continue
    }
    if (field.fieldNumber === 3 && field.wireType === WireType.Varint) {
      result.proxyCount = Number(decodeVarintField(field.value))
    }
  }

  return result
}

export function decodeBrowserProxyValidateConfigResponse(payload: Uint8Array): ProtoProxyValidationResult {
  const result: ProtoProxyValidationResult = {
    supported: false,
    errorMsg: '',
  }

  for (const field of readFields(payload)) {
    if (field.fieldNumber === 1 && field.wireType === WireType.Varint) {
      result.supported = Number(decodeVarintField(field.value)) !== 0
    } else if (field.fieldNumber === 2 && field.wireType === WireType.LengthDelimited) {
      result.errorMsg = decodeString(field.value)
    }
  }

  return result
}

export function decodeBrowserProxyTestResult(payload: Uint8Array): ProtoProxyTestResult {
  const result: ProtoProxyTestResult = {
    proxyId: '',
    ok: false,
    latencyMs: 0,
    error: '',
    status: '',
    probeMode: '',
    actualFrontProxyId: '',
    frontSelection: '',
    failureStage: '',
  }

  for (const field of readFields(payload)) {
    if (field.wireType === WireType.LengthDelimited) {
      const text = decodeString(field.value)
      if (field.fieldNumber === 1) {
        result.proxyId = text
      } else if (field.fieldNumber === 4) {
        result.error = text
      } else if (field.fieldNumber === 6) {
        result.status = text
      } else if (field.fieldNumber === 7) {
        result.probeMode = text
      } else if (field.fieldNumber === 8) {
        result.actualFrontProxyId = text
      } else if (field.fieldNumber === 9) {
        result.frontSelection = text
      } else if (field.fieldNumber === 10) {
        result.failureStage = text
      }
      continue
    }
    if (field.wireType === WireType.Varint) {
      const number = Number(decodeVarintField(field.value))
      if (field.fieldNumber === 2) {
        result.ok = number !== 0
      } else if (field.fieldNumber === 3) {
        result.latencyMs = number
      }
    }
  }

  return result
}

export function decodeBrowserProxyTestResultListResponse(payload: Uint8Array): { results: ProtoProxyTestResult[] } {
  const results: ProtoProxyTestResult[] = []
  for (const field of readFields(payload)) {
    if (field.fieldNumber === 1 && field.wireType === WireType.LengthDelimited) {
      results.push(decodeBrowserProxyTestResult(field.value))
    }
  }
  return { results }
}

export function decodeBrowserProxyIPHealthResult(payload: Uint8Array): ProtoProxyIPHealthResult {
  const result: ProtoProxyIPHealthResult = {
    proxyId: '',
    probeRunId: '',
    ok: false,
    source: '',
    error: '',
    ip: '',
    fraudScore: 0,
    isResidential: false,
    isBroadcast: false,
    country: '',
    region: '',
    city: '',
    asOrganization: '',
    rawData: {},
    updatedAt: '',
    status: '',
    probeMode: '',
    actualFrontProxyId: '',
    frontSelection: '',
    failureStage: '',
  }

  for (const field of readFields(payload)) {
    if (field.wireType === WireType.LengthDelimited) {
      const text = decodeString(field.value)
      switch (field.fieldNumber) {
        case 1:
          result.proxyId = text
          break
        case 3:
          result.source = text
          break
        case 4:
          result.error = text
          break
        case 5:
          result.ip = text
          break
        case 9:
          result.country = text
          break
        case 10:
          result.region = text
          break
        case 11:
          result.city = text
          break
        case 12:
          result.asOrganization = text
          break
        case 13:
          result.rawData = decodeJSONRecord(text)
          break
        case 14:
          result.updatedAt = text
          break
        case 15:
          result.status = text
          break
        case 16:
          result.probeMode = text
          break
        case 17:
          result.actualFrontProxyId = text
          break
        case 18:
          result.frontSelection = text
          break
        case 19:
          result.failureStage = text
          break
        case 20:
          result.probeRunId = text
          break
      }
      continue
    }

    if (field.wireType === WireType.Varint) {
      const number = Number(decodeVarintField(field.value))
      switch (field.fieldNumber) {
        case 2:
          result.ok = number !== 0
          break
        case 6:
          result.fraudScore = number
          break
        case 7:
          result.isResidential = number !== 0
          break
        case 8:
          result.isBroadcast = number !== 0
          break
      }
    }
  }

  return result
}

export function decodeBrowserProxyIPHealthResultListResponse(payload: Uint8Array): { results: ProtoProxyIPHealthResult[] } {
  const results: ProtoProxyIPHealthResult[] = []
  for (const field of readFields(payload)) {
    if (field.fieldNumber === 1 && field.wireType === WireType.LengthDelimited) {
      results.push(decodeBrowserProxyIPHealthResult(field.value))
    }
  }
  return { results }
}

export function decodeBrowserProxyListResponse(payload: Uint8Array): { proxies: ProtoBrowserProxy[] } {
  const proxies: ProtoBrowserProxy[] = []
  for (const field of readFields(payload)) {
    if (field.fieldNumber === 1 && field.wireType === WireType.LengthDelimited) {
      proxies.push(decodeBrowserProxy(field.value))
    }
  }
  return { proxies }
}

export function decodeBrowserProxyRouteListResponse(payload: Uint8Array): { routes: ProtoBrowserProxyRoute[] } {
  const routes: ProtoBrowserProxyRoute[] = []
  for (const field of readFields(payload)) {
    if (field.fieldNumber === 1 && field.wireType === WireType.LengthDelimited) {
      routes.push(decodeBrowserProxyRoute(field.value))
    }
  }
  return { routes }
}

export function decodeBrowserProxyRoute(payload: Uint8Array): ProtoBrowserProxyRoute {
  const route: ProtoBrowserProxyRoute = {
    routeId: '',
    routeName: '',
    enabled: false,
    mode: 'split',
    defaultTargetType: 'direct',
    rules: [],
  }
  for (const field of readFields(payload)) {
    if (field.wireType === WireType.LengthDelimited) {
      const text = decodeString(field.value)
      switch (field.fieldNumber) {
        case 1:
          route.routeId = text
          break
        case 2:
          route.routeName = text
          break
        case 4:
          route.defaultTargetType = text
          break
        case 5:
          route.defaultProxyId = text
          break
        case 6:
          route.defaultCountry = text
          break
        case 7:
          try {
            const parsed = JSON.parse(text)
            route.rules = Array.isArray(parsed) ? parsed : []
          } catch {
            route.rules = []
          }
          break
        case 8:
          route.createdAt = text
          break
        case 9:
          route.updatedAt = text
          break
        case 10:
          route.defaultFallbackCountry = text
          break
        case 11:
          route.mode = text
          break
        case 12:
          try {
            const parsed = JSON.parse(text)
            route.chain = parsed && typeof parsed === 'object' && !Array.isArray(parsed) ? parsed : undefined
          } catch {
            route.chain = undefined
          }
          break
      }
      continue
    }
    if (field.wireType === WireType.Varint && field.fieldNumber === 3) {
      route.enabled = Number(decodeVarintField(field.value)) !== 0
    }
  }
  return route
}

export function decodeBrowserProxyGroupListResponse(payload: Uint8Array): { groups: string[] } {
  const groups: string[] = []
  for (const field of readFields(payload)) {
    if (field.fieldNumber === 1 && field.wireType === WireType.LengthDelimited) {
      groups.push(decodeString(field.value))
    }
  }
  return { groups }
}

export function decodeBrowserProxy(payload: Uint8Array): ProtoBrowserProxy {
  const proxy: ProtoBrowserProxy = {
    proxyId: '',
    proxyName: '',
    proxyConfig: '',
  }

  for (const field of readFields(payload)) {
    if (field.wireType === WireType.LengthDelimited) {
      const text = decodeString(field.value)
      switch (field.fieldNumber) {
        case 1:
          proxy.proxyId = text
          break
        case 2:
          proxy.proxyName = text
          break
        case 3:
          proxy.proxyConfig = text
          break
        case 4:
          proxy.dnsServers = text
          break
        case 5:
          proxy.groupName = text
          break
        case 7:
          proxy.sourceId = text
          break
        case 8:
          proxy.sourceUrl = text
          break
        case 9:
          proxy.sourceNamePrefix = text
          break
        case 10:
          proxy.sourceFilterJson = text
          break
        case 13:
          proxy.sourceLastRefreshAt = text
          break
        case 16:
          proxy.lastTestedAt = text
          break
        case 17:
          proxy.lastIPHealthJson = text
          break
        case 18:
          proxy.probePolicyJson = text
          break
        case 19:
          proxy.lastProbeMetaJson = text
          break
        case 21:
          proxy.sourceDisplayName = text
          break
        case 22:
          proxy.launchStatus = text
          break
        case 23:
          proxy.launchCheckedAt = text
          break
      }
      continue
    }

    if (field.wireType === WireType.Varint) {
      const number = Number(decodeVarintField(field.value))
      switch (field.fieldNumber) {
        case 6:
          proxy.sortOrder = number
          break
        case 11:
          proxy.sourceAutoRefresh = number !== 0
          break
        case 12:
          proxy.sourceRefreshIntervalM = number
          break
        case 14:
          proxy.lastLatencyMs = decodeSignedInt64(field.value)
          break
        case 15:
          proxy.lastTestOk = number !== 0
          break
        case 20:
          proxy.allowAutoProbeFront = number !== 0
          break
      }
    }
  }

  return proxy
}

function encodeBrowserProxySourceRequest(sourceId: string, nodeKey = ''): Uint8Array {
  return concatBytes([encodeStringField(1, sourceId), encodeStringField(2, nodeKey)])
}

function encodeBrowserProxySourcePolicy(item: ProtoBrowserProxySourcePolicy): Uint8Array {
  return concatBytes([
    encodeStringField(1, item.sourceId),
    encodeStringField(2, item.probePolicyJson),
    encodeStringField(3, item.fetchPolicyJson),
    encodeStringField(4, item.updatedAt || ''),
  ])
}

function decodeBrowserProxySourcePolicy(payload: Uint8Array): ProtoBrowserProxySourcePolicy {
  const result: ProtoBrowserProxySourcePolicy = { sourceId: '', probePolicyJson: '{"mode":"direct"}', fetchPolicyJson: '{"mode":"direct"}', updatedAt: '' }
  for (const field of readFields(payload)) {
    if (field.wireType !== WireType.LengthDelimited) continue
    const text = decodeString(field.value)
    if (field.fieldNumber === 1) result.sourceId = text
    if (field.fieldNumber === 2) result.probePolicyJson = text
    if (field.fieldNumber === 3) result.fetchPolicyJson = text
    if (field.fieldNumber === 4) result.updatedAt = text
  }
  return result
}

function decodeBrowserProxySourcePolicyListResponse(payload: Uint8Array): ProtoBrowserProxySourcePolicy[] {
  const result: ProtoBrowserProxySourcePolicy[] = []
  for (const field of readFields(payload)) {
    if (field.fieldNumber === 1 && field.wireType === WireType.LengthDelimited) result.push(decodeBrowserProxySourcePolicy(field.value))
  }
  return result
}

function decodeBrowserProxySourceQuarantine(payload: Uint8Array): ProtoBrowserProxySourceQuarantine {
  const result: ProtoBrowserProxySourceQuarantine = { sourceId: '', nodeKey: '', proxyName: '', configHash: '', reason: '', firstFailedAt: '', lastFailedAt: '', retryAfter: '' }
  for (const field of readFields(payload)) {
    if (field.wireType !== WireType.LengthDelimited) continue
    const text = decodeString(field.value)
    if (field.fieldNumber === 1) result.sourceId = text
    if (field.fieldNumber === 2) result.nodeKey = text
    if (field.fieldNumber === 3) result.proxyName = text
    if (field.fieldNumber === 4) result.configHash = text
    if (field.fieldNumber === 5) result.reason = text
    if (field.fieldNumber === 6) result.firstFailedAt = text
    if (field.fieldNumber === 7) result.lastFailedAt = text
    if (field.fieldNumber === 8) result.retryAfter = text
  }
  return result
}

function decodeBrowserProxySourceQuarantineListResponse(payload: Uint8Array): ProtoBrowserProxySourceQuarantine[] {
  const result: ProtoBrowserProxySourceQuarantine[] = []
  for (const field of readFields(payload)) {
    if (field.fieldNumber === 1 && field.wireType === WireType.LengthDelimited) result.push(decodeBrowserProxySourceQuarantine(field.value))
  }
  return result
}

function encodeBrowserProxyMaintenanceConfig(config: ProtoBrowserProxyMaintenanceConfig): Uint8Array {
  return concatBytes([
    encodeBoolField(1, config.enabled),
    encodeInt32Field(2, config.intervalM),
    encodeBoolField(3, config.autoDelete),
    encodeStringField(4, config.updatedAt || ''),
  ])
}

function decodeBrowserProxyMaintenanceConfig(payload: Uint8Array): ProtoBrowserProxyMaintenanceConfig {
  // Protobuf omits scalar boolean fields whose value is false. The database is
  // responsible for the first-run default (auto delete enabled); an omitted
  // field on the wire must therefore decode to false, otherwise a saved
  // "disabled" value is immediately shown as enabled again.
  const result: ProtoBrowserProxyMaintenanceConfig = { enabled: false, intervalM: 60, autoDelete: false, updatedAt: '' }
  for (const field of readFields(payload)) {
    if (field.wireType === WireType.Varint) {
      const number = Number(decodeVarintField(field.value))
      if (field.fieldNumber === 1) result.enabled = number !== 0
      if (field.fieldNumber === 2) result.intervalM = number
      if (field.fieldNumber === 3) result.autoDelete = number !== 0
    } else if (field.fieldNumber === 4 && field.wireType === WireType.LengthDelimited) {
      result.updatedAt = decodeString(field.value)
    }
  }
  return result
}

function decodeSignedInt64(value: Uint8Array): number {
  const unsigned = decodeVarintField(value)
  const signBit = 1n << 63n
  const fullRange = 1n << 64n
  const signed = unsigned >= signBit ? unsigned - fullRange : unsigned
  return Number(signed)
}

function decodeJSONRecord(value: string): ProtoJSONObject {
  return decodeProtoJSONObject(value)
}
