import { normalizeBlockLibraryPinnedState } from './canvasModel'
import type { BlockLibraryPinnedState } from './types'

const blockLibraryStorageKey = 'trace:rpa-designer:block-library'

export function loadBlockLibraryPinnedState(knownBlockTypes: ReadonlySet<string>): BlockLibraryPinnedState {
  try {
    const raw = window.localStorage.getItem(blockLibraryStorageKey)
    if (!raw) return { favorites: [], pinned: [] }
    return normalizeBlockLibraryPinnedState(JSON.parse(raw), knownBlockTypes)
  } catch {
    return { favorites: [], pinned: [] }
  }
}

export function saveBlockLibraryPinnedState(value: BlockLibraryPinnedState, knownBlockTypes: ReadonlySet<string>) {
  try {
    window.localStorage.setItem(blockLibraryStorageKey, JSON.stringify(normalizeBlockLibraryPinnedState(value, knownBlockTypes)))
  } catch {
    // Local preferences must not block workflow editing.
  }
}
