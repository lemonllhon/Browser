import { getRuntimeEnvironment, openExternalURL } from '../../shared/backend/runtime'
import {
  cancelRpaAssistantCapabilityTest,
  cancelRpaAssistantProviderDiscovery,
  deleteRpaAssistantProviderKey,
  getRpaAssistantProviderSettings,
  onRpaAssistantProviderOperation,
  replaceRpaAssistantProviderKeyText,
  saveRpaAssistantProviderSettings,
  startRpaAssistantCapabilityTest,
  startRpaAssistantProviderDiscovery,
  type RpaAssistantDiscoveryInput,
  type RpaAssistantKeyMode,
  type RpaAssistantProviderMetadataInput,
  type RpaAssistantProviderOperationEvent,
  type RpaAssistantProviderSnapshot,
  type RpaAssistantStructuredMode,
} from '../../shared/ipc/rpaAssistant'
import { clearRpaAssistantSessions, purgeRpaAssistantForDowngrade, type RpaAssistantClearResult, type RpaAssistantDowngradeResult } from '../../shared/ipc/rpaAssistantRepair'

const SECRET_HELP_URLS: Record<string, string> = {
  windows: 'https://support.microsoft.com/windows/accessing-credential-manager-1b5c916a-6a16-889f-8581-fc16e8165ac0',
  darwin: 'https://support.apple.com/guide/keychain-access/welcome/mac',
  macos: 'https://support.apple.com/guide/keychain-access/welcome/mac',
  linux: 'https://wiki.gnome.org/Projects/GnomeKeyring',
}

const DEFAULT_SECRET_HELP_URL = 'https://support.microsoft.com/windows/accessing-credential-manager-1b5c916a-6a16-889f-8581-fc16e8165ac0'

export type AIProviderFailure = {
  code: string
  message: string
  retriable: boolean
}

export interface AIProviderApi {
  getSettings(): Promise<RpaAssistantProviderSnapshot>
  saveMetadata(input: RpaAssistantProviderMetadataInput): Promise<RpaAssistantProviderSnapshot>
  replaceKey(expectedRevision: number, key: string, mode: RpaAssistantKeyMode): Promise<RpaAssistantProviderSnapshot>
  deleteKey(expectedRevision: number): Promise<RpaAssistantProviderSnapshot>
  startDiscovery(input: RpaAssistantDiscoveryInput): Promise<string>
  cancelDiscovery(requestId: string): Promise<boolean>
  startCapabilityTest(expectedRevision: number, structuredMode: RpaAssistantStructuredMode, requestId: string): Promise<string>
  cancelCapabilityTest(requestId: string): Promise<boolean>
  onOperation(requestId: string, callback: (event: RpaAssistantProviderOperationEvent) => void): () => void
  openSecretStoreHelp(): Promise<void>
  clearSessions(): Promise<RpaAssistantClearResult>
  purgeForDowngrade(confirmation: string): Promise<RpaAssistantDowngradeResult>
}

export const aiProviderApi: AIProviderApi = {
  getSettings: getRpaAssistantProviderSettings,
  saveMetadata: saveRpaAssistantProviderSettings,
  replaceKey: replaceRpaAssistantProviderKeyText,
  deleteKey: deleteRpaAssistantProviderKey,
  startDiscovery: startRpaAssistantProviderDiscovery,
  cancelDiscovery: cancelRpaAssistantProviderDiscovery,
  startCapabilityTest: startRpaAssistantCapabilityTest,
  cancelCapabilityTest: cancelRpaAssistantCapabilityTest,
  onOperation: onRpaAssistantProviderOperation,
  clearSessions: clearRpaAssistantSessions,
  purgeForDowngrade: purgeRpaAssistantForDowngrade,
  async openSecretStoreHelp() {
    const environment = await getRuntimeEnvironment()
    const platform = (environment.platform || '').toLowerCase()
    openExternalURL(SECRET_HELP_URLS[platform] || DEFAULT_SECRET_HELP_URL)
  },
}

export function normalizeAIProviderFailure(error: unknown, fallbackMessage = 'AI 服务操作失败。'): AIProviderFailure {
  const value = error as { code?: unknown; message?: unknown; details?: unknown } | null
  const code = typeof value?.code === 'string' && value.code ? value.code : 'provider_settings_failed'
  const message = typeof value?.message === 'string' && value.message ? value.message : fallbackMessage
  let retriable = code.includes('timeout') || code.includes('unavailable') || code.includes('network') || code.includes('locked')

  if (typeof value?.details === 'string' && value.details) {
    try {
      const details = JSON.parse(value.details) as { retriable?: unknown }
      if (typeof details.retriable === 'boolean') retriable = details.retriable
    } catch {
      // IPC details stay hidden; stable code and message are sufficient for UI recovery.
    }
  }

  return { code, message, retriable }
}
