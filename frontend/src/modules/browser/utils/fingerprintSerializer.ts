import type { FingerprintIntent, FingerprintManualConstraints } from '../types'

export const emptyManualConstraints = (): FingerprintManualConstraints => ({})

export const defaultFingerprintIntent = (): FingerprintIntent => ({
  contractVersion: 2,
  requestedPlatform: 'windows',
  requestedProfileMode: 'auto',
  manualConstraints: {},
  localeIntent: {},
  windowIntent: {},
  privacyIntent: { webrtcPolicy: 'disable_non_proxied_udp', doNotTrack: false },
  migration: { status: 'current', warnings: [], journalRevision: 1 },
})

export function normalizeFingerprintIntent(value?: FingerprintIntent): FingerprintIntent {
  const intent = value ? structuredClone(value) : defaultFingerprintIntent()
  intent.contractVersion = 2
  intent.manualConstraints ||= {}
  intent.localeIntent ||= {}
  intent.windowIntent ||= {}
  intent.privacyIntent ||= { doNotTrack: false }
  intent.migration ||= { status: 'current', warnings: [], journalRevision: 1 }
  intent.migration.warnings ||= []
  if (intent.requestedPlatform) {
    intent.requestedGpuMode = undefined
    intent.requestedProfileMode ||= 'auto'
    if (intent.requestedProfileMode === 'auto') intent.manualConstraints = {}
  } else {
    intent.requestedProfileMode = undefined
    intent.manualConstraints = {}
    intent.requestedGpuMode ||= 'native'
  }
  return intent
}

export function hasManualConstraint(constraints: FingerprintManualConstraints): boolean {
  return Object.values(constraints).some(value => value !== undefined && value !== '')
}

export function validateFingerprintIntent(intent: FingerprintIntent): string | undefined {
  const value = normalizeFingerprintIntent(intent)
  if (value.requestedPlatform) {
    if (!['windows', 'linux', 'macos'].includes(value.requestedPlatform)) return '请选择有效的目标平台'
    if (value.requestedProfileMode === 'manual' && !hasManualConstraint(value.manualConstraints)) return '手动画像至少需要一个约束'
  } else if (!['native', 'swiftshader', 'warp'].includes(value.requestedGpuMode || '')) {
    return '请选择有效的 GPU 模式'
  }
  return undefined
}
