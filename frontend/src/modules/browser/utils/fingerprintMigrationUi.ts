import type { FingerprintIntent } from '../types'

export function getFingerprintMigrationUiState(intent: FingerprintIntent) {
  const required = intent.migration.status !== 'current'
  return {
    showMigrationAction: required,
    allowFingerprintEditing: !required,
    saveErrorAction: required ? 'migrate' as const : 'dismiss' as const,
  }
}
