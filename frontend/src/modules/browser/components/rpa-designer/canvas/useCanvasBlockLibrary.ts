import {
  type DragEvent as ReactDragEvent,
  useMemo,
  useState,
} from 'react'
import type { BlockGroupKey } from '../model/types'
import { loadBlockLibraryPinnedState, saveBlockLibraryPinnedState } from './blockLibraryStorage'
import {
  canvasDropBlockMime,
  groupBlockTemplatesForLibrary,
  toggleString,
} from './canvasModel'
import type { BlockLibraryPinnedState, BlockTemplate } from './types'

export function useCanvasBlockLibrary(blockTemplates: BlockTemplate[], knownBlockTypes: Set<string>) {
  const [blockSearch, setBlockSearch] = useState('')
  const [collapsedBlockGroups, setCollapsedBlockGroups] = useState<Set<BlockGroupKey>>(() => new Set())
  const [blockLibraryPinned, setBlockLibraryPinned] = useState<BlockLibraryPinnedState>(() => loadBlockLibraryPinnedState(knownBlockTypes))
  const groupedBlocks = useMemo(
    () => groupBlockTemplatesForLibrary(blockTemplates, blockSearch, blockLibraryPinned),
    [blockLibraryPinned, blockSearch, blockTemplates],
  )

  function toggleBlockFavorite(type: string) {
    setBlockLibraryPinned(current => {
      const next = { ...current, favorites: toggleString(current.favorites, type) }
      saveBlockLibraryPinnedState(next, knownBlockTypes)
      return next
    })
  }

  function toggleBlockPinned(type: string) {
    setBlockLibraryPinned(current => {
      const next = { ...current, pinned: toggleString(current.pinned, type) }
      saveBlockLibraryPinnedState(next, knownBlockTypes)
      return next
    })
  }

  function toggleBlockGroup(group: BlockGroupKey) {
    setCollapsedBlockGroups(current => {
      const next = new Set(current)
      if (next.has(group)) next.delete(group)
      else next.add(group)
      return next
    })
  }

  function handleBlockDragStart(event: ReactDragEvent<HTMLElement>, template: BlockTemplate) {
    event.dataTransfer.effectAllowed = 'copy'
    event.dataTransfer.setData(canvasDropBlockMime, template.type)
    event.dataTransfer.setData('text/plain', template.type)
  }

  return {
    blockSearch,
    setBlockSearch,
    collapsedBlockGroups,
    blockLibraryPinned,
    groupedBlocks,
    toggleBlockFavorite,
    toggleBlockPinned,
    toggleBlockGroup,
    handleBlockDragStart,
  }
}
