import { clamp, configToBool, numberFromUnknown, recordFromUnknown, stringFromUnknown } from '../model/configValue'
import {
  dataExportOptions,
  downloadSaveModeOptions,
  importConflictModeOptions,
  screenshotSaveModeOptions,
  variableRestoreOptions,
} from '../model/options'

export const defaultRunProfileOptionValue = '__trace-rpa-default-profile__'

// 可复制的 Lemon Mail / Cloud Mail 配置模板。# 只作为字符串外部注释，
// 解析时会被移除；模板不包含任何具体部署地址、账号或密码。
export const lemonMailConfigTemplate = `{
  # Lemon Mail / Cloud Mail 服务地址
  "baseUrl": "",
  # 当前登录账号邮箱：管理员和普通用户都填写自己的账号
  "loginEmail": "",
  # 当前登录账号密码
  "loginPassword": "",
  # 登录后可从服务端读取并多选，也可以手动填写
  "domains": [],
  # random 或 round-robin
  "domainStrategy": "random",
  # fixed、random 或 prefix-random
  "localPartMode": "prefix-random",
  "localPartPrefix": "trace",
  "randomLength": 8,
  "mailLimit": 20,
  "timeoutMs": 120000,
  "pollIntervalMs": 5000
}`
export const cloudflareTempEmailPresetJson = '{\n  "preset": "cloudflare-temp-email",\n  "baseUrl": "https://your-worker.example.com",\n  "adminAuth": "",\n  "customAuth": "",\n  "domain": "edu.example.com",\n  "createPath": "/admin/new_address",\n  "useRandomSubdomain": false,\n  "mailLimit": 20,\n  "fetchDetails": true,\n  "deleteAfterRead": false\n}'

export type DesignerSettingsForm = {
  runnerTimeoutMs: number
  defaultProfileId: string
  variableRestoreMode: string
  screenshotSaveMode: string
  downloadSaveMode: string
  downloadDirectory: string
  exportFormat: string
  importConflictMode: string
  logRetention: number
  storageVersionRetention: number
  aiTakeoverOnFailure: boolean
  aiTakeoverMaxSteps: number
  emailAccountPoolJson: string
  cloudflareTempEmailJson: string
  lemonMailJson: string
}

export type EmailAccountDraft = {
  [key: string]: unknown
  id: string
  email: string
  password: string
  appPassword: string
  enabled: boolean
  checkMethod: string
  imapHost: string
  imapPort: string
  imapAccessToken: string
  imapRefreshToken: string
  imapClientId: string
  imapClientSecret: string
  imapTenantId: string
  imapScope: string
  imapTokenUrl: string
  receiveUrl: string
  graphAccessToken: string
  graphRefreshToken: string
  graphClientId: string
  graphClientSecret: string
  graphTenantId: string
  graphScope: string
  graphTokenUrl: string
  outlookAccessToken: string
  outlookRefreshToken: string
  outlookClientId: string
  outlookClientSecret: string
  outlookTenantId: string
  outlookBaseUrl: string
  outlookMessagesUrl: string
  outlookScope: string
  outlookTokenUrl: string
  used: boolean
  usedAt: string
  testStatus: string
  testMessage: string
  testMethod: string
  testedAt: string
}

export const designerSettingsDefaults: DesignerSettingsForm = {
  runnerTimeoutMs: 600000,
  defaultProfileId: '',
  variableRestoreMode: 'saved-storage',
  screenshotSaveMode: 'step-output',
  downloadSaveMode: 'browser-default',
  downloadDirectory: '',
  exportFormat: 'json',
  importConflictMode: 'uniquify',
  logRetention: 50,
  storageVersionRetention: 20,
  aiTakeoverOnFailure: false,
  aiTakeoverMaxSteps: 8,
  emailAccountPoolJson: '[]',
  cloudflareTempEmailJson: '{\n  "preset": "cloudflare-temp-email",\n  "baseUrl": "",\n  "adminAuth": "",\n  "customAuth": "",\n  "domain": "",\n  "createPath": "/admin/new_address",\n  "useRandomSubdomain": false,\n  "mailLimit": 20,\n  "fetchDetails": true,\n  "deleteAfterRead": false\n}',
  lemonMailJson: lemonMailConfigTemplate,
}

export function parseJSONWithHashComments(raw: string): Record<string, unknown> {
  let result = ''
  let inString = false
  let escaped = false
  let inComment = false
  for (const char of raw) {
    if (inComment) {
      if (char === '\n' || char === '\r') {
        inComment = false
        result += char
      }
      continue
    }
    if (inString) {
      result += char
      if (escaped) {
        escaped = false
      } else if (char === '\\') {
        escaped = true
      } else if (char === '"') {
        inString = false
      }
      continue
    }
    if (char === '"') {
      inString = true
      result += char
    } else if (char === '#') {
      inComment = true
    } else {
      result += char
    }
  }
  const parsed: unknown = JSON.parse(result)
  if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) throw new Error('配置必须是 JSON 对象')
  return parsed as Record<string, unknown>
}

export function parseLemonMailConfig(value: string): Record<string, unknown> {
  return parseJSONWithHashComments(value)
}

export function formatLemonMailConfig(value: string): string {
  const parsed = parseLemonMailConfig(value)
  return JSON.stringify(parsed, null, 2)
}

export function isEmailAccountUnavailable(account: EmailAccountDraft): boolean {
  return !account.enabled || account.testStatus === 'failed' || !looksLikeEmailAddress(account.email)
}

export function parseEmailAccountImportText(value: string): EmailAccountDraft[] {
  const source = value.replace(/^\uFEFF/, '').trim()
  if (!source) return []
  try {
    const parsed = JSON.parse(source) as unknown
    const records = Array.isArray(parsed)
      ? parsed
      : parsed && typeof parsed === 'object' && Array.isArray((parsed as Record<string, unknown>).accounts)
        ? (parsed as Record<string, unknown>).accounts
        : null
    if (records) {
      return parseEmailAccountPool(JSON.stringify(records))
        .filter(account => Boolean(account.email && looksLikeEmailAddress(account.email)))
    }
  } catch (_) {
    // 非 JSON 内容继续按四段文本解析。
  }
  return source
    .split(/\r?\n/)
    .map(line => line.trim())
    .filter(Boolean)
    .map((line, index) => parseEmailAccountImportLine(line, index))
    .filter((account): account is EmailAccountDraft => Boolean(account?.email && looksLikeEmailAddress(account.email)))
}

export function serializeEmailAccountImportLine(account: EmailAccountDraft): string {
  const method = normalizeEmailCheckMethod(account.checkMethod || account.testMethod)
  const candidates = method === 'imap'
    ? [[account.imapClientId, account.imapRefreshToken], [account.outlookClientId, account.outlookRefreshToken], [account.graphClientId, account.graphRefreshToken]]
    : method === 'outlook'
      ? [[account.outlookClientId, account.outlookRefreshToken], [account.imapClientId, account.imapRefreshToken], [account.graphClientId, account.graphRefreshToken]]
      : [[account.graphClientId, account.graphRefreshToken], [account.imapClientId, account.imapRefreshToken], [account.outlookClientId, account.outlookRefreshToken]]
  const credentials = candidates.find(([clientId, refreshToken]) => Boolean(stringFromUnknown(clientId) || stringFromUnknown(refreshToken))) || ['', '']
  return [
    account.email.trim(),
    stringFromUnknown(account.appPassword || account.password),
    stringFromUnknown(credentials[0]),
    stringFromUnknown(credentials[1]),
  ].join('----')
}

export function parseEmailAccountImportLine(line: string, index: number): EmailAccountDraft | null {
  const source = line.replace(/^\uFEFF/, '').trim()
  if (!source || isEmailAccountImportHeader(source)) return null
  const parts = source.includes('----')
    ? source.split('----').map(part => part.trim())
    : source.split(/[,\t| ]+/).map(part => part.trim())
  const email = parts[0] || ''
  if (!looksLikeEmailAddress(email)) return null
  const password = parts[1] || ''
  const third = parts[2] || ''
  const fourth = parts[3] || ''
  const clientId = looksLikeMicrosoftClientID(fourth) && !looksLikeMicrosoftClientID(third) ? fourth : third
  const refreshToken = clientId === fourth ? third : fourth
  const requestedCheckMethod = normalizeEmailCheckMethod(parts[4])
  const checkMethod = requestedCheckMethod === 'auto' && isKnownOutlookIMAPClientID(clientId) ? 'imap' : requestedCheckMethod
  const useIMAPOAuth = checkMethod === 'imap'
  const useOutlookREST = checkMethod === 'outlook'
  return {
    id: `mail-import-${Date.now()}-${index}`,
    email,
    password,
    appPassword: '',
    enabled: true,
    checkMethod,
    imapHost: 'outlook.office365.com',
    imapPort: '993',
    imapAccessToken: '',
    imapRefreshToken: useIMAPOAuth ? refreshToken : '',
    imapClientId: useIMAPOAuth ? clientId : '',
    imapClientSecret: '',
    imapTenantId: 'common',
    imapScope: '',
    imapTokenUrl: '',
    receiveUrl: '',
    graphAccessToken: '',
    graphRefreshToken: useOutlookREST || useIMAPOAuth ? '' : refreshToken,
    graphClientId: useOutlookREST || useIMAPOAuth ? '' : clientId,
    graphClientSecret: '',
    graphTenantId: 'common',
    graphScope: '',
    graphTokenUrl: '',
    outlookAccessToken: '',
    outlookRefreshToken: useOutlookREST ? refreshToken : '',
    outlookClientId: useOutlookREST ? clientId : '',
    outlookClientSecret: '',
    outlookTenantId: 'common',
    outlookBaseUrl: '',
    outlookMessagesUrl: '',
    outlookScope: '',
    outlookTokenUrl: '',
    used: false,
    usedAt: '',
    testStatus: '',
    testMessage: '',
    testMethod: '',
    testedAt: '',
  }
}

export function looksLikeMicrosoftClientID(value: string): boolean {
  return /^[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}$/i.test(value.trim())
}

export function isKnownOutlookIMAPClientID(value: string): boolean {
  return [
    '9e5f94bc-e8a4-4e73-b8be-63364c29d753',
    '08162f7c-0fd2-4200-a84a-f25a4db0b584',
  ].includes(value.trim().toLowerCase())
}

export function normalizeEmailCheckMethod(value: unknown): string {
  const text = stringFromUnknown(value).toLowerCase().trim()
  if (['outlook', 'outlook-rest', 'outlook-api', 'outlook-rest-api', 'microsoft-outlook', 'outlook.com'].includes(text)) return 'outlook'
  if (['graph', 'microsoft-graph'].includes(text)) return 'graph'
  if (['api', 'imap', 'auto'].includes(text)) return text
  return 'auto'
}

export function looksLikeEmailAddress(value: string): boolean {
  return /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(value.trim())
}

export function isEmailAccountImportHeader(value: string): boolean {
  const normalized = value
    .replace(/^\uFEFF/, '')
    .toLowerCase()
    .replace(/\s+/g, '')
    .replace(/[_-]/g, '')
  const parts = normalized.includes('----')
    ? normalized.split('----')
    : normalized.split(/[,\t|]+/)
  const first = parts[0] || normalized
  if (['账号', '邮箱', '邮箱账号', '邮件账号', 'email', 'mail', 'account', 'username'].includes(first)) {
    return true
  }
  return /^账号[-—]*密码[-—]*(id|clientid)?[-—]*(token|refreshtoken)?$/i.test(normalized) ||
    /^email[-—]*password[-—]*(id|clientid)?[-—]*(token|refreshtoken)?$/i.test(normalized)
}

export function normalizeDesignerSettingsForm(value: Record<string, unknown> | undefined): DesignerSettingsForm {
  const record = value || {}
  const defaultProfileId = stringFromUnknown(record.defaultProfileId)
  return {
    runnerTimeoutMs: clamp(numberFromUnknown(record.runnerTimeoutMs, designerSettingsDefaults.runnerTimeoutMs), 5000, 1800000),
    defaultProfileId: defaultProfileId === defaultRunProfileOptionValue ? '' : defaultProfileId,
    variableRestoreMode: optionValue(record.variableRestoreMode, variableRestoreOptions, designerSettingsDefaults.variableRestoreMode),
    screenshotSaveMode: optionValue(record.screenshotSaveMode, screenshotSaveModeOptions, designerSettingsDefaults.screenshotSaveMode),
    downloadSaveMode: optionValue(record.downloadSaveMode, downloadSaveModeOptions, designerSettingsDefaults.downloadSaveMode),
    downloadDirectory: stringFromUnknown(record.downloadDirectory),
    exportFormat: optionValue(record.exportFormat, dataExportOptions, designerSettingsDefaults.exportFormat),
    importConflictMode: optionValue(record.importConflictMode, importConflictModeOptions, designerSettingsDefaults.importConflictMode),
    logRetention: clamp(numberFromUnknown(record.logRetention, designerSettingsDefaults.logRetention), 1, 500),
    storageVersionRetention: clamp(numberFromUnknown(record.storageVersionRetention, designerSettingsDefaults.storageVersionRetention), 1, 200),
    aiTakeoverOnFailure: configToBool(record.aiTakeoverOnFailure),
    aiTakeoverMaxSteps: clamp(numberFromUnknown(record.aiTakeoverMaxSteps, designerSettingsDefaults.aiTakeoverMaxSteps), 1, 15),
    emailAccountPoolJson: designerSettingsJSONString(record.emailAccountPoolJson ?? record.emailAccountPool ?? record.emailAccounts, designerSettingsDefaults.emailAccountPoolJson),
    cloudflareTempEmailJson: designerSettingsJSONString(record.cloudflareTempEmailJson ?? record.cloudflareTempEmail ?? record.emailApi, designerSettingsDefaults.cloudflareTempEmailJson),
    lemonMailJson: designerSettingsJSONString(record.lemonMailJson ?? record.lemonMail, designerSettingsDefaults.lemonMailJson),
  }
}

export function designerSettingsJSONString(value: unknown, fallback: string): string {
  if (typeof value === 'string') return value.trim() || fallback
  if (value === undefined || value === null) return fallback
  try {
    return JSON.stringify(value, null, 2)
  } catch (_) {
    return fallback
  }
}

export function isValidJSONText(value: string): boolean {
  const text = value.trim()
  if (!text) return true
  try {
    JSON.parse(text)
    return true
  } catch (_) {
    return false
  }
}

export function parseEmailAccountPool(value: string): EmailAccountDraft[] {
  try {
    const parsed = JSON.parse(value || '[]')
    if (!Array.isArray(parsed)) return []
    return parsed.map((item, index) => {
      const record = item && typeof item === 'object' ? item as Record<string, unknown> : {}
      const email = stringFromUnknown(record.email) || stringFromUnknown(record.address) || stringFromUnknown(record.username)
      const genericAccessToken = stringFromUnknown(record.accessToken) || stringFromUnknown(record.token)
      const genericRefreshToken = stringFromUnknown(record.refreshToken)
      const genericClientId = stringFromUnknown(record.clientId)
      const genericClientSecret = stringFromUnknown(record.clientSecret)
      const genericTenantId = stringFromUnknown(record.tenantId)
      const parsedCheckMethod = normalizeEmailCheckMethod(stringFromUnknown(record.checkMethod) || stringFromUnknown(record.mailCheckMethod) || stringFromUnknown(record.receiveMethodType))
      const inferredClientId = genericClientId || stringFromUnknown(record.imapClientId) || stringFromUnknown(record.graphClientId) || stringFromUnknown(record.outlookClientId)
      const migrateGraphToIMAP = parsedCheckMethod === 'auto' && isKnownOutlookIMAPClientID(inferredClientId)
      const checkMethod = migrateGraphToIMAP ? 'imap' : parsedCheckMethod
      const migratedRefreshToken = migrateGraphToIMAP ? stringFromUnknown(record.graphRefreshToken) : ''
      const migratedAccessToken = migrateGraphToIMAP ? stringFromUnknown(record.graphAccessToken) : ''
      const statusText = stringFromUnknown(record.status || record.usageStatus || record.useStatus).toLowerCase()
      const used = configToBool(record.used) || configToBool(record.isUsed) || ['used', 'completed', '已使用'].includes(statusText)
      return {
        ...record,
        id: stringFromUnknown(record.id) || stringFromUnknown(record.accountId) || `mail-${index}`,
        email,
        password: stringFromUnknown(record.password),
        appPassword: stringFromUnknown(record.appPassword),
        enabled: record.enabled === undefined ? !configToBool(record.disabled) : configToBool(record.enabled),
        checkMethod,
        imapHost: stringFromUnknown(record.imapHost) || 'outlook.office365.com',
        imapPort: stringFromUnknown(record.imapPort) || '993',
        imapAccessToken: stringFromUnknown(record.imapAccessToken) || stringFromUnknown(record.oauthAccessToken) || migratedAccessToken || (checkMethod === 'imap' ? genericAccessToken : ''),
        imapRefreshToken: stringFromUnknown(record.imapRefreshToken) || stringFromUnknown(record.oauthRefreshToken) || migratedRefreshToken || (checkMethod === 'imap' ? genericRefreshToken : ''),
        imapClientId: stringFromUnknown(record.imapClientId) || stringFromUnknown(record.oauthClientId) || (migrateGraphToIMAP ? stringFromUnknown(record.graphClientId) : '') || (checkMethod === 'imap' ? genericClientId : ''),
        imapClientSecret: stringFromUnknown(record.imapClientSecret) || stringFromUnknown(record.oauthClientSecret) || (migrateGraphToIMAP ? stringFromUnknown(record.graphClientSecret) : '') || (checkMethod === 'imap' ? genericClientSecret : ''),
        imapTenantId: stringFromUnknown(record.imapTenantId) || stringFromUnknown(record.oauthTenantId) || (migrateGraphToIMAP ? stringFromUnknown(record.graphTenantId) : '') || (checkMethod === 'imap' ? genericTenantId : '') || 'common',
        imapScope: stringFromUnknown(record.imapScope) || stringFromUnknown(record.oauthScope),
        imapTokenUrl: stringFromUnknown(record.imapTokenUrl) || stringFromUnknown(record.oauthTokenUrl) || (migrateGraphToIMAP ? stringFromUnknown(record.graphTokenUrl) : '') || (checkMethod === 'imap' ? stringFromUnknown(record.tokenUrl) : ''),
        receiveUrl: stringFromUnknown(record.receiveUrl) || stringFromUnknown(record.receiveApiUrl),
        graphAccessToken: migrateGraphToIMAP ? '' : stringFromUnknown(record.graphAccessToken) || (checkMethod !== 'outlook' && checkMethod !== 'imap' ? genericAccessToken : ''),
        graphRefreshToken: migrateGraphToIMAP ? '' : stringFromUnknown(record.graphRefreshToken) || (checkMethod !== 'outlook' && checkMethod !== 'imap' ? genericRefreshToken : ''),
        graphClientId: migrateGraphToIMAP ? '' : stringFromUnknown(record.graphClientId) || (checkMethod !== 'outlook' && checkMethod !== 'imap' ? genericClientId : ''),
        graphClientSecret: stringFromUnknown(record.graphClientSecret) || (checkMethod !== 'outlook' && checkMethod !== 'imap' ? genericClientSecret : ''),
        graphTenantId: stringFromUnknown(record.graphTenantId) || (checkMethod !== 'outlook' && checkMethod !== 'imap' ? genericTenantId : '') || 'common',
        graphScope: stringFromUnknown(record.graphScope) || stringFromUnknown(record.graphTokenScope),
        graphTokenUrl: stringFromUnknown(record.graphTokenUrl) || (checkMethod !== 'outlook' ? stringFromUnknown(record.tokenUrl) : ''),
        outlookAccessToken: stringFromUnknown(record.outlookAccessToken) || stringFromUnknown(record.outlookToken) || (checkMethod === 'outlook' ? genericAccessToken : ''),
        outlookRefreshToken: stringFromUnknown(record.outlookRefreshToken) || (checkMethod === 'outlook' ? genericRefreshToken : ''),
        outlookClientId: stringFromUnknown(record.outlookClientId) || (checkMethod === 'outlook' ? genericClientId : ''),
        outlookClientSecret: stringFromUnknown(record.outlookClientSecret) || (checkMethod === 'outlook' ? genericClientSecret : ''),
        outlookTenantId: stringFromUnknown(record.outlookTenantId) || (checkMethod === 'outlook' ? genericTenantId : '') || 'common',
        outlookBaseUrl: stringFromUnknown(record.outlookBaseUrl) || stringFromUnknown(record.outlookApiBaseUrl),
        outlookMessagesUrl: stringFromUnknown(record.outlookMessagesUrl) || stringFromUnknown(record.messagesUrl),
        outlookScope: stringFromUnknown(record.outlookScope) || stringFromUnknown(record.outlookTokenScope),
        outlookTokenUrl: stringFromUnknown(record.outlookTokenUrl) || (checkMethod === 'outlook' ? stringFromUnknown(record.tokenUrl) : ''),
        used,
        usedAt: stringFromUnknown(record.usedAt) || stringFromUnknown(record.completedAt),
        testStatus: stringFromUnknown(record.testStatus),
        testMessage: stringFromUnknown(record.testMessage),
        testMethod: stringFromUnknown(record.testMethod),
        testedAt: stringFromUnknown(record.testedAt),
      }
    })
  } catch (_) {
    return []
  }
}

export function mergeEmailAccountPoolRuntimeUsage(value: string, storage: Record<string, unknown>): string {
  const accounts = parseEmailAccountPool(value)
  if (accounts.length === 0) return value
  const allVariables = recordFromUnknown(storage.allVariables)
  const usage = recordFromUnknown(allVariables.__emailAccountPoolUsage)
  if (Object.keys(usage).length === 0) return value

  function identity(valueToNormalize: unknown): string {
    return stringFromUnknown(valueToNormalize).toLowerCase()
  }

  function usageFor(account: EmailAccountDraft): Record<string, unknown> {
    const keys = [account.id, account.email, stringFromUnknown(account.address), stringFromUnknown(account.username)]
      .map(identity)
      .filter(Boolean)
    for (const key of keys) {
      const state = recordFromUnknown(usage[key])
      if (Object.keys(state).length > 0) return state
    }
    return {}
  }

  const merged = accounts.map(account => {
    const state = usageFor(account)
    if (Object.keys(state).length === 0) return account
    const status = stringFromUnknown(state.status || state.state).toLowerCase()
    const used = configToBool(state.used) || ['completed', 'used', '已使用'].includes(status)
    const usedAt = stringFromUnknown(state.usedAt || state.completedAt)
    return {
      ...account,
      used: account.used || used,
      usedAt: account.usedAt || (used ? usedAt : ''),
      runtimeUsageStatus: status,
      runtimeUsageRunId: stringFromUnknown(state.runId),
    }
  })
  return JSON.stringify(merged, null, 2)
}

export function optionValue(value: unknown, options: Array<{ value: string; label: string }>, fallback: string): string {
  const text = stringFromUnknown(value)
  return options.some(option => option.value === text) ? text : fallback
}

export function numberInputValue(value: string, fallback: number): number {
  return numberFromUnknown(value, fallback)
}
