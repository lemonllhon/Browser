import type { DragEvent as ReactDragEvent, ReactNode } from 'react'
import { ChevronDown, ChevronRight, Pin, Search, Star } from 'lucide-react'
import { Input } from '../../../../../shared/components'
import type { BlockGroupKey } from '../model/types'
import type { BlockLibraryPinnedState, BlockTemplate, GroupedBlockTemplates } from './types'

type BlockLibraryProps = {
  search: string
  groupedBlocks: GroupedBlockTemplates[]
  collapsedGroups: Set<BlockGroupKey>
  pinnedState: BlockLibraryPinnedState
  onSearchChange: (value: string) => void
  onToggleGroup: (group: BlockGroupKey) => void
  onAddBlock: (template: BlockTemplate) => void
  onBlockDragStart: (event: ReactDragEvent<HTMLElement>, template: BlockTemplate) => void
  onToggleFavorite: (type: string) => void
  onTogglePinned: (type: string) => void
}

export function BlockLibrary({
  search,
  groupedBlocks,
  collapsedGroups,
  pinnedState,
  onSearchChange,
  onToggleGroup,
  onAddBlock,
  onBlockDragStart,
  onToggleFavorite,
  onTogglePinned,
}: BlockLibraryProps) {
  return (
    <div className="flex min-h-0 flex-col overflow-hidden border-r border-[var(--color-border-muted)] p-2">
      <div className="px-2 py-2 text-xs font-medium text-[var(--color-text-muted)]">Block Library</div>
      <div className="relative mb-2">
        <Search className="pointer-events-none absolute left-2.5 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-[var(--color-text-muted)]" />
        <Input className="h-8 pl-8 text-xs" placeholder="搜索 block" value={search} onChange={event => onSearchChange(event.target.value)} />
      </div>
      <div className="min-h-0 flex-1 space-y-3 overflow-auto pr-1">
        {groupedBlocks.map(group => (
          <div key={group.group}>
            <button
              type="button"
              className="mb-1.5 flex w-full items-center justify-between rounded-md px-1.5 py-1 text-left text-[11px] font-medium text-[var(--color-text-muted)] hover:bg-[var(--color-bg-muted)]"
              onClick={() => onToggleGroup(group.group)}
              title={collapsedGroups.has(group.group) ? '展开分类' : '折叠分类'}
            >
              <span className="flex min-w-0 items-center gap-1.5">
                {collapsedGroups.has(group.group) ? <ChevronRight className="h-3 w-3" /> : <ChevronDown className="h-3 w-3" />}
                <span className="truncate">{group.group}</span>
              </span>
              <span>{group.blocks.length}</span>
            </button>
            {!collapsedGroups.has(group.group) ? (
              <div className="space-y-1">
                {group.blocks.map(template => {
                  const Icon = template.icon
                  const favorite = pinnedState.favorites.includes(template.type)
                  const pinned = pinnedState.pinned.includes(template.type)
                  return (
                    <div
                      key={template.type}
                      role="button"
                      tabIndex={0}
                      draggable
                      onDragStart={event => onBlockDragStart(event, template)}
                      onClick={() => onAddBlock(template)}
                      onKeyDown={event => {
                        if (event.key !== 'Enter' && event.key !== ' ') return
                        event.preventDefault()
                        onAddBlock(template)
                      }}
                      className={[
                        'flex w-full cursor-grab items-start gap-2 rounded-lg border px-2 py-2 text-left hover:bg-[var(--color-bg-muted)] active:cursor-grabbing',
                        pinned ? 'border-[var(--color-warning)]/70 bg-[var(--color-warning)]/5' : 'border-[var(--color-border-muted)]',
                      ].join(' ')}
                      title={[template.label, template.type, template.description, '拖拽到画布可指定位置，点击可快速添加。'].join('\n')}
                    >
                      <Icon className="mt-0.5 h-3.5 w-3.5 shrink-0 text-[var(--color-accent)]" />
                      <span className="min-w-0 flex-1">
                        <span className="flex min-w-0 items-start justify-between gap-1">
                          <span className="min-w-0">
                            <span className="block truncate text-xs font-medium text-[var(--color-text-primary)]">{template.label}</span>
                            <span className="mt-0.5 block truncate font-mono text-[10px] text-[var(--color-text-muted)]">{template.type}</span>
                          </span>
                          <span className="flex shrink-0 items-center gap-0.5">
                            <BlockLibraryIconButton title={favorite ? '取消收藏' : '收藏'} active={favorite} onClick={() => onToggleFavorite(template.type)}>
                              <Star className="h-3 w-3" />
                            </BlockLibraryIconButton>
                            <BlockLibraryIconButton title={pinned ? '取消置顶' : '置顶'} active={pinned} onClick={() => onTogglePinned(template.type)}>
                              <Pin className="h-3 w-3" />
                            </BlockLibraryIconButton>
                          </span>
                        </span>
                      </span>
                    </div>
                  )
                })}
              </div>
            ) : null}
          </div>
        ))}
      </div>
    </div>
  )
}

export function BlockLibraryIconButton({
  title,
  active,
  children,
  onClick,
}: {
  title: string
  active?: boolean
  children: ReactNode
  onClick: () => void
}) {
  return (
    <span
      role="button"
      tabIndex={0}
      className={[
        'inline-flex h-5 w-5 items-center justify-center rounded text-[var(--color-text-muted)] hover:bg-[var(--color-bg-surface)] hover:text-[var(--color-text-primary)]',
        active ? 'bg-[var(--color-warning)]/15 text-[var(--color-warning)]' : '',
      ].join(' ')}
      title={title}
      onPointerDown={event => event.stopPropagation()}
      onClick={event => {
        event.preventDefault()
        event.stopPropagation()
        onClick()
      }}
      onKeyDown={event => {
        if (event.key !== 'Enter' && event.key !== ' ') return
        event.preventDefault()
        event.stopPropagation()
        onClick()
      }}
    >
      {children}
    </span>
  )
}
