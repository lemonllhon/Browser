import type { ProtoJSONObject } from '../../shared/backend/client'

export interface BrowserProfile {
  profileId: string
  profileName: string
  userDataDir: string
  coreId: string
  fingerprintArgs: string[]
  fingerprintIntent: FingerprintIntent
  fingerprintRuntime?: FingerprintRuntimeProjection
  proxyId: string
  proxyConfig: string
  proxyBindSourceId?: string
  proxyBindSourceUrl?: string
  proxyBindName?: string
  proxyBindUpdatedAt?: string
  autoProxySwitchEnabled?: boolean
  autoProxySwitchGroupName?: string
  autoProxySwitchMode?: 'interval' | 'manual' | string
  autoProxySwitchIntervalM?: number
  autoProxySwitchRotateByGroup?: boolean
  autoProxySwitchFixed?: boolean
  autoProxySwitchLastProxyId?: string
  proxyRouteId?: string
  launchArgs: string[]
  tags: string[]
  keywords: string[]
  groupId?: string
  running: boolean
  debugPort: number
  debugReady: boolean
  pid: number
  runtimeWarning: string
  lastError: string
  createdAt: string
  updatedAt: string
  lastStartAt?: string
  lastStopAt?: string
  launchCode?: string
  instanceMarkerIndex?: number
  instanceMarker?: string
  isLocked?: boolean
}

export interface BrowserProfileInput {
  syncGroupExtensions?: boolean
  extensionPlanId?: string
  extensionRequestId?: string
  profileName: string
  userDataDir: string
  coreId: string
  fingerprintIntent: FingerprintIntent
  proxyId: string
  proxyConfig: string
  autoProxySwitchEnabled?: boolean
  autoProxySwitchGroupName?: string
  autoProxySwitchMode?: 'interval' | 'manual' | string
  autoProxySwitchIntervalM?: number
  autoProxySwitchRotateByGroup?: boolean
  autoProxySwitchFixed?: boolean
  proxyRouteId?: string
  launchArgs: string[]
  tags: string[]
  keywords: string[]
  groupId?: string
}

export interface BrowserTab {
  tabId: string
  title: string
  url: string
  active: boolean
}

export interface BrowserSettings {
  userDataRoot: string
  defaultFingerprintArgs: string[]
  defaultLaunchArgs: string[]
  defaultProxy: string
  startReadyTimeoutMs: number
  startStableWindowMs: number
}

export interface BrowserStartURL {
  name: string
  url: string
}

export interface BrowserCore {
  coreId: string
  coreName: string
  corePath: string
  isDefault: boolean
}

export interface BrowserCoreInput {
  coreId: string
  coreName: string
  corePath: string
  isDefault: boolean
}

export interface BrowserCoreValidateResult {
  valid: boolean
  message: string
}

export interface BrowserProxy {
  launchStatus?: string
  launchCheckedAt?: string
  proxyId: string
  proxyName: string
  proxyConfig: string
  dnsServers?: string
  groupName?: string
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

export interface FingerprintManualConstraints {
  platformVersion?: string
  architecture?: string
  brand?: string
  colorDepth?: number
  hardwareConcurrency?: number
  deviceMemory?: number
  touchPoints?: number
  canvasNoise?: boolean
  webglVendor?: string
  webglRenderer?: string
  audioNoise?: boolean
  fonts?: string
  mediaDevices?: string
  screenSize?: string
  dpr?: number
}

export interface FingerprintIntent {
  contractVersion: 2
  requestedPlatform?: string
  requestedProfileMode?: 'auto' | 'manual'
  requestedGpuMode?: 'native' | 'swiftshader' | 'warp'
  manualConstraints: FingerprintManualConstraints
  localeIntent: { region?: string; lang?: string; timezone?: string }
  windowIntent: { width?: number; height?: number }
  privacyIntent: { webrtcPolicy?: string; doNotTrack: boolean }
  migration: { status: string; reason?: string; legacySnapshotId?: string; warnings: string[]; journalRevision: number }
  seedGenerated?: boolean
  seedDigest?: string
}

export interface FingerprintRuntimeProjection {
  requestedPlatform?: string
  effectivePlatform?: string
  requestedProfileMode?: string
  effectiveProfileMode?: string
  requestedGpuMode?: string
  effectiveGpuMode?: string
  configurationFallbackOccurred: boolean
  configurationFallbackReason?: string
  runtimeFallbackOccurred: boolean
  runtimeFallbackReason?: string
  effectiveRuntimeStatus?: string
  isolationLevel?: string
  personaId?: string
  presentationGpu?: string
  executionGpu?: string
}

export interface FingerprintMigrationPreflight {
  intent: FingerprintIntent
  warnings: string[]
  blocked: boolean
  reason?: string
  legacyArgsCount: number
}

export interface BrowserProxyRouteRule {
  ruleId: string
  pattern: string
  targetType: 'proxy_id' | 'country' | 'direct' | string
  proxyId?: string
  proxyIds?: string[]
  country?: string
  fallbackCountry?: string
  enabled: boolean
}

export interface BrowserProxyRouteChain {
  frontTargetType: 'proxy_id' | 'country' | string
  frontProxyIds?: string[]
  frontCountry?: string
  finalProxyId: string
}

export interface BrowserProxyRoute {
  routeId: string
  routeName: string
  enabled: boolean
  mode?: 'split' | 'chain' | 'hybrid' | string
  chain?: BrowserProxyRouteChain
  defaultTargetType: 'proxy_id' | 'country' | 'direct' | string
  defaultProxyId?: string
  defaultCountry?: string
  defaultFallbackCountry?: string
  rules: BrowserProxyRouteRule[]
  createdAt?: string
  updatedAt?: string
}

export interface ProxyIPHealthResult {
  proxyId: string
  probeRunId?: string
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
  status?: string
  probeMode?: string
  actualFrontProxyId?: string
  frontSelection?: string
  failureStage?: string
}

export interface BrowserProxyProbePolicy {
  mode: 'inherit' | 'direct' | 'chain'
  frontTargetType?: 'proxy_id' | 'country' | 'auto'
  frontProxyIds?: string[]
  frontCountry?: string
  allowAutoFallback?: boolean
  autoPoolScope?: 'all_healthy' | 'group'
}

export interface BrowserProxyProbeMeta {
  status: 'passed' | 'target_failed' | 'front_unavailable' | 'config_error' | 'untested' | string
  probeKind?: 'latency' | 'ip_health' | string
  probeMode: 'direct' | 'chain' | string
  frontSelection?: string
  preferredFrontProxyIds?: string[]
  actualFrontProxyId?: string
  actualFrontProxyName?: string
  attemptedFrontProxyIds?: string[]
  failureStage?: string
  error?: string
  latencyMs?: number
  consecutiveTargetFailures?: number
  updatedAt?: string
}

export interface BrowserCoreExtended {
  coreId: string
  chromeVersion: string
  instanceCount: number
}

export interface BrowserExtension {
  extensionId: string
  name: string
  version: string
  manifestVersion: number
  description: string
  sourceType: string
  sourceUrl: string
  installDir: string
  packagePath: string
  manifestJson: string
  boundCount: number
  autoBindEnabled: boolean
  autoBindMode: 'shared' | 'exclusive' | string
  createdAt: string
  updatedAt: string
}

export interface BrowserExtensionBinding {
  id: number
  profileId: string
  profileName: string
  extensionId: string
  extensionName: string
  extensionVersion: string
  mode: 'shared' | 'exclusive' | string
  enabled: boolean
  exclusiveDir: string
  createdAt: string
  updatedAt: string
}

export type BrowserExtensionImportMode = 'ask' | 'overwrite' | 'new' | 'cancel'

export interface BrowserExtensionImportInput {
  path: string
  mode?: BrowserExtensionImportMode | string
  existing?: string
}

export interface BrowserExtensionImportResult {
  cancelled: boolean
  duplicate: boolean
  message: string
  existing?: BrowserExtension | null
  extension?: BrowserExtension | null
}

export interface BrowserExtensionStoreItem {
  addonId: string
  storeType: 'chrome' | string
  name: string
  publisher: string
  verifiedPublisher: boolean
  rating: number | null
  ratingCount: number | null
  activeInstallCount: number | null
  description: string
  category: string | null
  version: string
  manifestVersion: number | null
  permissions: string[]
  hostPermissions: string[]
  lastUpdatedAt: string
  icon: string
  iconProxy?: string
  iconOriginal?: string
  thumbnail: string
  thumbnailProxy?: string
  thumbnailOriginal?: string
  storeUrl: string
  detailUrl: string
  downloadUrl: string
  dlink: string
  manifestJson?: string
  screenshots?: Array<{
    url: string
    proxyUrl?: string
    originalUrl?: string
  }>
}

export interface BrowserExtensionStoreSearchResult {
  ok: boolean
  code: number
  storeType: 'chrome' | string
  query: string
  count: number
  sourceUrl: string
  results: BrowserExtensionStoreItem[]
}

export interface BrowserExtensionStoreDetailResult {
  ok: boolean
  code: number
  storeType: 'chrome' | string
  detail: BrowserExtensionStoreItem
}

export interface BrowserExtensionAssignInput {
  extensionId: string
  profileIds: string[]
  mode: 'shared' | 'exclusive' | string
  enabled: boolean
}

export interface BrowserExtensionAutoBindInput {
  extensionId: string
  enabled: boolean
  mode: 'shared' | 'exclusive' | string
}

export interface BrowserExtensionUnassignInput {
  extensionId: string
  profileIds: string[]
}

export interface BrowserExtensionSyncDataInput {
  extensionId: string
  sourceProfileId: string
  targetProfileIds: string[]
}

export interface CookieInfo {
  name: string
  value: string
  domain: string
  path: string
  expires: number
  httpOnly: boolean
  secure: boolean
  sameSite: string
}

export interface CookieImportResult {
  imported: number
  skipped: number
}

export type CookieExportFormat = 'netscape' | 'json'

export interface SnapshotInfo {
  snapshotId: string
  profileId: string
  name: string
  sizeMB: number
  createdAt: string
}

export interface BrowserBookmark {
  name: string
  url: string
}

export type DefaultContentScope = 'tag' | 'group'

export interface DefaultContentRule {
  ruleId: string
  scope: DefaultContentScope
  targetId?: string
  targetName: string
  startUrls: BrowserStartURL[]
  bookmarks: BrowserBookmark[]
  enabled: boolean
  applyToChilds?: boolean
  includeGlobalDefaults?: boolean
}


// 分组相关类型
export interface BrowserGroup {
  groupId: string
  groupName: string
  parentId: string
  sortOrder: number
  createdAt: string
  updatedAt: string
}

export interface BrowserGroupInput {
  groupName: string
  parentId: string
  sortOrder: number
}

export interface BrowserGroupWithCount extends BrowserGroup {
  instanceCount: number
}

export interface WindowSyncCandidate {
  syncError?: string
  lastSyncedAt?: string
  profileId: string
  profileName: string
  debugPort: number
  pid: number
  running: boolean
  debugReady: boolean
  role?: 'master' | 'controlled' | string
  master?: boolean
  canSync: boolean
  canAutoStart?: boolean
  unavailable?: string
}

export interface WindowSyncStartInput {
  profileIds: string[]
  masterProfileId: string
}

export type WindowSyncLayoutMode = 'grid' | 'stack' | 'custom'

export interface WindowSyncLayoutSettings {
  mode: WindowSyncLayoutMode | string
  scope?: 'app-screen' | 'toolbar-screen' | 'all-screens' | string
  width: number
  height: number
  gapX: number
  gapY: number
  perRow: number
  updatedAt?: string
}

export interface WindowSyncState {
  sessionId: string
  active: boolean
  paused: boolean
  masterProfileId: string
  profileIds: string[]
  windows: WindowSyncCandidate[]
  masterColor: string
  syncKeyboard: boolean
  syncMouse: boolean
  layout: WindowSyncLayoutSettings
  startedAt: string
  updatedAt: string
}

export interface WindowSyncSettings {
  masterColor: string
  syncKeyboard: boolean
  syncMouse: boolean
}

export interface WindowSyncBatchInputDifferentItem {
  profileId: string
  text: string
}

export interface WindowSyncBatchInputResultItem {
  profileId: string
  profileName: string
  master: boolean
  success: boolean
  error: string
}

export interface WindowSyncBatchInputResult {
  total: number
  success: number
  failed: number
  results: WindowSyncBatchInputResultItem[]
}

export interface WindowSyncActionResultItem {
  profileId: string
  profileName: string
  master: boolean
  success: boolean
  error: string
}

export interface WindowSyncActionResult {
  total: number
  success: number
  failed: number
  results: WindowSyncActionResultItem[]
}
