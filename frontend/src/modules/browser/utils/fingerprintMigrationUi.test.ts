import { describe, expect, it } from 'vitest'
import { defaultFingerprintIntent } from './fingerprintSerializer'
import { getFingerprintMigrationUiState } from './fingerprintMigrationUi'

describe('fingerprint migration UI state', () => {
  it('shows migration and replaces the save-error dismissal only for legacy profiles', () => {
    const current = defaultFingerprintIntent()
    const legacy = { ...current, migration: { ...current.migration, status: 'needs-user-resolution' as const } }

    expect(getFingerprintMigrationUiState(current)).toEqual({
      showMigrationAction: false,
      allowFingerprintEditing: true,
      saveErrorAction: 'dismiss',
    })
    expect(getFingerprintMigrationUiState(legacy)).toEqual({
      showMigrationAction: true,
      allowFingerprintEditing: false,
      saveErrorAction: 'migrate',
    })
  })
})
