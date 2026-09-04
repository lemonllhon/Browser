import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { Plus, Search, Tag, Trash2, X } from 'lucide-react'
import { Badge, Button, Card, FormItem, Input, Select, toast } from '../../../shared/components'
import type { BrowserProfile } from '../types'
import { batchRemoveProfileTags, batchSetProfileTags, renameBrowserTag } from '../api'
import { resolveActionErrorMessage } from '../utils/actionErrors'
import { useVisibleRefresh } from '../hooks/useVisibleRefresh'
import { getBrowserSharedDataSnapshot, refreshBrowserSharedData, useBrowserSharedData } from '../stores/browserSharedDataStore'

// ─── 左侧标签面板 ────────────────────────────────────────────────────────────

interface TagPanelProps {
  tags: string[]
  selected: string | null
  profilesByTag: Record<string, number>
  totalCount: number
  onSelect: (tag: string | null) => void
  onCreate: () => void
  onRenameTag: (oldName: string, newName: string) => void
}

function TagPanel({ tags, selected, profilesByTag, totalCount, onSelect, onCreate, onRenameTag }: TagPanelProps) {
  const [editingTag, setEditingTag] = useState<string | null>(null)
  const [editValue, setEditValue] = useState('')

  const startEdit = (tag: string) => {
    setEditingTag(tag)
    setEditValue(tag)
  }

  const commitEdit = () => {
    const newVal = editValue.trim()
    if (newVal && editingTag && newVal !== editingTag) {
      onRenameTag(editingTag, newVal)
    }
    setEditingTag(null)
  }

  return (
    <div className="w-52 shrink-0 border-r border-[var(--color-border)] flex flex-col bg-[var(--color-bg-surface)]">
      <div className="px-4 py-3 border-b border-[var(--color-border)] flex items-center justify-between">
        <span className="text-xs font-semibold text-[var(--color-text-muted)] uppercase tracking-wider">标签列表</span>
        <button
          onClick={onCreate}
          title="新建标签"
          className="p-0.5 rounded text-[var(--color-text-muted)] hover:text-[var(--color-accent)] hover:bg-[var(--color-accent-muted)] transition-colors"
        >
          <Plus className="w-3.5 h-3.5" />
        </button>
      </div>
      <div className="flex-1 overflow-y-auto py-2">
        <button
          onClick={() => onSelect(null)}
          className={`w-full text-left px-4 py-2 text-sm flex items-center justify-between transition-colors ${selected === null
              ? 'bg-[var(--color-accent-muted)] text-[var(--color-accent)] font-medium'
              : 'text-[var(--color-text-secondary)] hover:bg-[var(--color-bg-hover)]'
            }`}
        >
          <span>全部实例</span>
          <span className="text-xs text-[var(--color-text-muted)]">{totalCount}</span>
        </button>
        {tags.map(tag => (
          <div
            key={tag}
            onContextMenu={e => { e.preventDefault(); startEdit(tag) }}
            onClick={() => onSelect(tag)}
            className={`w-full text-left px-4 py-2 text-sm flex items-center justify-between gap-2 transition-colors cursor-pointer group ${selected === tag
                ? 'bg-[var(--color-accent-muted)] text-[var(--color-accent)] font-medium'
                : 'text-[var(--color-text-secondary)] hover:bg-[var(--color-bg-hover)]'
              }`}
            title="右键可以重命名"
          >
            {editingTag === tag ? (
              <input
                autoFocus
                value={editValue}
                onChange={e => setEditValue(e.target.value)}
                onBlur={commitEdit}
                onKeyDown={e => {
                  if (e.key === 'Enter') commitEdit()
                  if (e.key === 'Escape') setEditingTag(null)
                }}
                onClick={e => e.stopPropagation()}
                className="flex-1 min-w-0 px-1.5 py-0.5 text-xs rounded border border-[var(--color-accent)] bg-[var(--color-bg-input)] text-[var(--color-text-primary)] focus:outline-none"
              />
            ) : (
              <span className="flex items-center gap-1.5 truncate">
                <Tag className="w-3.5 h-3.5 shrink-0 text-[var(--color-text-muted)]" />
                <span className="truncate">{tag}</span>
              </span>
            )}

            {editingTag !== tag && (
              <span className="text-xs text-[var(--color-text-muted)] shrink-0">{profilesByTag[tag] ?? 0}</span>
            )}
          </div>
        ))}
        {tags.length === 0 && (
          <p className="px-4 py-3 text-xs text-[var(--color-text-muted)]">暂无标签，点击 + 创建</p>
        )}
      </div>
    </div>
  )
}

// ─── 标签编辑器 ───────────────────────────────────────────────────────────────

interface TagEditorProps {
  existingTags: string[]
  onCancel: () => void
  onCreate: (tag: string) => void
}

function TagEditor({ existingTags, onCancel, onCreate }: TagEditorProps) {
  const [tagName, setTagName] = useState('')
  const inputRef = useRef<HTMLInputElement>(null)

  useEffect(() => {
    setTimeout(() => inputRef.current?.focus(), 0)
  }, [])

  const handleSave = () => {
    const name = tagName.trim()
    if (!name) {
      toast.error('标签名称不能为空')
      return
    }
    if (existingTags.includes(name)) {
      toast.error('标签名称已存在')
      return
    }
    onCreate(name)
    toast.success('标签已创建')
  }

  return (
    <Card title="新建标签" subtitle="标签会同步出现在实例列表筛选、编辑配置和批量操作中">
      <div className="space-y-4">
        <FormItem label="标签名称" required>
          <input
            ref={inputRef}
            value={tagName}
            onChange={event => setTagName(event.target.value)}
            onKeyDown={event => {
              if (event.key === 'Enter') handleSave()
              if (event.key === 'Escape') onCancel()
            }}
            placeholder="例如：账号矩阵 A / 客户项目 / 测试环境"
            className="block h-9 w-full px-3 text-sm bg-[var(--color-bg-surface)] text-[var(--color-text-primary)] border border-[var(--color-border-default)] rounded-lg placeholder:text-[var(--color-text-muted)] focus:outline-none focus:border-[var(--color-border-strong)] focus:ring-1 focus:ring-[var(--color-border-strong)] transition-colors duration-150"
          />
        </FormItem>

        <div className="flex justify-end gap-2">
          <Button variant="secondary" onClick={onCancel}>取消</Button>
          <Button onClick={handleSave}>创建标签</Button>
        </div>
      </div>
    </Card>
  )
}

// ─── 批量操作工具栏 ───────────────────────────────────────────────────────────

interface ActionBarProps {
  selectedCount: number
  allTags: string[]
  onAddTags: (tags: string[]) => void
  onRemoveTags: (tags: string[]) => void
  onClear: () => void
}

function ActionBar({ selectedCount, allTags, onAddTags, onRemoveTags, onClear }: ActionBarProps) {
  const [addInput, setAddInput] = useState('')
  const [removeTag, setRemoveTag] = useState('')

  if (selectedCount === 0) return null

  const handleAdd = () => {
    const tags = addInput.split(/[,，\s]+/).map(t => t.trim()).filter(Boolean)
    if (!tags.length) return
    onAddTags(tags)
    setAddInput('')
  }

  return (
    <div className="flex min-w-0 flex-1 items-center justify-end gap-2 text-sm">
      <span className="text-[var(--color-accent)] font-medium shrink-0">已选 {selectedCount} 个</span>
      <div className="flex min-w-0 items-center justify-end gap-1.5 flex-wrap">
        {/* 添加标签 */}
        <div className="flex items-center gap-1">
          <input
            value={addInput}
            onChange={e => setAddInput(e.target.value)}
            onKeyDown={e => e.key === 'Enter' && handleAdd()}
            placeholder="输入标签，逗号分隔"
            className="px-2 py-1 text-xs rounded border border-[var(--color-border)] bg-[var(--color-bg-input)] text-[var(--color-text-primary)] placeholder-[var(--color-text-muted)] focus:outline-none focus:border-[var(--color-accent)] w-36"
          />
          <Button size="sm" onClick={handleAdd} disabled={!addInput.trim()}>
            <Plus className="w-3.5 h-3.5" />添加标签
          </Button>
        </div>
        {/* 移除标签 */}
        {allTags.length > 0 && (
          <div className="flex items-center gap-1">
            <Select
              value={removeTag}
              onChange={e => setRemoveTag(e.target.value)}
              className="h-8 w-36 text-xs"
              options={[
                { value: '', label: '选择要移除的标签' },
                ...allTags.map(t => ({ value: t, label: t })),
              ]}
            />
            <Button size="sm" variant="secondary" onClick={() => { if (removeTag) { onRemoveTags([removeTag]); setRemoveTag('') } }} disabled={!removeTag}>
              <Trash2 className="w-3.5 h-3.5" />移除
            </Button>
          </div>
        )}
      </div>
      <button onClick={onClear} className="shrink-0 text-[var(--color-text-muted)] hover:text-[var(--color-text-primary)]">
        <X className="w-4 h-4" />
      </button>
    </div>
  )
}

// ─── 主页面 ───────────────────────────────────────────────────────────────────

export function TagManagementPage({ embedded = false }: { embedded?: boolean }) {
  const [profiles, setProfiles] = useState<BrowserProfile[]>([])
  const [loading, setLoading] = useState(true)
  const [selectedTag, setSelectedTag] = useState<string | null>(null)
  const [selectedIds, setSelectedIds] = useState<Set<string>>(new Set())
  const [saving, setSaving] = useState(false)
  const [tagEditorOpen, setTagEditorOpen] = useState(false)
  const [profileSearch, setProfileSearch] = useState('')
  // 用户新建但尚未分配给任何实例的标签（纯前端暂存）
  const [pendingTags, setPendingTags] = useState<string[]>([])
  const sharedData = useBrowserSharedData(['profiles', 'tags'])

  // 合并：实例已有标签 + 用户新建的待分配标签
  const allTagsWithPending = useMemo(() => {
    const set = new Set<string>()
    profiles.forEach(p => p.tags?.forEach(t => set.add(t)))
    pendingTags.forEach(t => set.add(t))
    return Array.from(set).sort()
  }, [profiles, pendingTags])

  const handleCreateTag = (tag: string) => {
    if (!allTagsWithPending.includes(tag)) {
      setPendingTags(prev => [...prev, tag])
    }
  }

  const openCreateTag = () => {
    setTagEditorOpen(true)
  }

  const closeTagEditor = () => {
    setTagEditorOpen(false)
  }

  const handleTagCreated = (tag: string) => {
    handleCreateTag(tag)
    setSelectedTag(tag)
    closeTagEditor()
  }

  const applyProfiles = useCallback((data: BrowserProfile[]) => {
    setProfiles(data)
    const usedTags = new Set<string>()
    data.forEach(p => p.tags?.forEach(t => usedTags.add(t)))
    setPendingTags(prev => prev.filter(t => !usedTags.has(t)))
    setSelectedTag(current => current && !usedTags.has(current) ? null : current)
    setSelectedIds(current => {
      if (!current.size) return current
      const existingIds = new Set(data.map(profile => profile.profileId))
      const next = new Set(Array.from(current).filter(profileId => existingIds.has(profileId)))
      return next.size === current.size ? current : next
    })
  }, [])

  const load = useCallback(async (options?: { silent?: boolean }) => {
    if (!options?.silent) {
      setLoading(true)
    }
    try {
      await refreshBrowserSharedData(['profiles', 'tags'], { silent: options?.silent })
      applyProfiles(getBrowserSharedDataSnapshot().profiles)
    } finally {
      if (!options?.silent) {
        setLoading(false)
      }
    }
  }, [applyProfiles])

  useEffect(() => {
    void load()
  }, [load])

  useEffect(() => {
    if (sharedData.loaded.profiles) {
      applyProfiles(sharedData.profiles)
      setLoading(false)
    }
  }, [applyProfiles, sharedData.loaded.profiles, sharedData.profiles])

  useVisibleRefresh(() => load({ silent: true }))

  // 重置勾选当切换标签时
  useEffect(() => { setSelectedIds(new Set()) }, [selectedTag])

  const allTags = allTagsWithPending

  const profilesByTag = useMemo(() => {
    const map: Record<string, number> = {}
    profiles.forEach(p => p.tags?.forEach(t => { map[t] = (map[t] || 0) + 1 }))
    return map
  }, [profiles])

  const tagProfiles = useMemo(() => {
    if (selectedTag === null) return profiles
    return profiles.filter(p => p.tags?.includes(selectedTag))
  }, [profiles, selectedTag])

  const displayProfiles = useMemo(() => {
    const query = profileSearch.trim().toLowerCase()
    if (!query) return tagProfiles
    return tagProfiles.filter(profile => profile.profileName.toLowerCase().includes(query))
  }, [profileSearch, tagProfiles])

  useEffect(() => {
    setSelectedIds(current => {
      if (!current.size) return current
      const visibleIds = new Set(displayProfiles.map(profile => profile.profileId))
      const next = new Set(Array.from(current).filter(profileId => visibleIds.has(profileId)))
      return next.size === current.size ? current : next
    })
  }, [displayProfiles])

  // 勾选逻辑
  const isAllSelected = displayProfiles.length > 0 && displayProfiles.every(p => selectedIds.has(p.profileId))
  const isIndeterminate = !isAllSelected && displayProfiles.some(p => selectedIds.has(p.profileId))
  const toggleAll = () => {
    if (isAllSelected) setSelectedIds(new Set())
    else setSelectedIds(new Set(displayProfiles.map(p => p.profileId)))
  }
  const toggleOne = (id: string) => setSelectedIds(prev => {
    const next = new Set(prev); next.has(id) ? next.delete(id) : next.add(id); return next
  })

  // 批量添加标签
  const handleAddTags = async (tags: string[]) => {
    const ids = Array.from(selectedIds)
    setSaving(true)
    try {
      await batchSetProfileTags(ids, tags, false)
      toast.success(`已为 ${ids.length} 个实例添加标签`)
      await load()
    } catch (error: unknown) {
      toast.error(resolveActionErrorMessage(error, '操作失败'))
    } finally { setSaving(false) }
  }

  // 批量移除标签
  const handleRemoveTags = async (tags: string[]) => {
    const ids = Array.from(selectedIds)
    setSaving(true)
    try {
      await batchRemoveProfileTags(ids, tags)
      toast.success(`已从 ${ids.length} 个实例移除标签`)
      await load()
    } catch (error: unknown) {
      toast.error(resolveActionErrorMessage(error, '操作失败'))
    } finally { setSaving(false) }
  }

  // 重命名标签
  const handleRenameTag = async (oldName: string, newName: string) => {
    if (oldName === newName || !newName.trim()) return
    if (allTags.includes(newName.trim())) {
      toast.error('标签名称已存在')
      return
    }
    setSaving(true)
    try {
      await renameBrowserTag(oldName, newName.trim())
      toast.success('标签重命名成功')
      if (pendingTags.includes(oldName)) {
        setPendingTags(prev => prev.map(t => t === oldName ? newName.trim() : t))
      }
      if (selectedTag === oldName) {
        setSelectedTag(newName.trim())
      }
      await load()
    } catch (error: unknown) {
      toast.error(resolveActionErrorMessage(error, '重命名失败'))
    } finally {
      setSaving(false)
    }
  }

  return (
    <div className="flex h-full animate-fade-in">
      {/* 左侧标签面板 */}
      <TagPanel
        tags={allTags}
        selected={selectedTag}
        profilesByTag={profilesByTag}
        totalCount={profiles.length}
        onSelect={setSelectedTag}
        onCreate={openCreateTag}
        onRenameTag={handleRenameTag}
      />

      {/* 右侧内容区 */}
      <div className="flex-1 flex flex-col overflow-hidden p-5 gap-4">
        <div className="flex items-center justify-between">
          {!embedded ? (
            <div>
              <h1 className="text-xl font-semibold text-[var(--color-text-primary)]">标签管理</h1>
              <p className="text-sm text-[var(--color-text-muted)] mt-0.5">
                {selectedTag ? (
                  <>标签 <span className="text-[var(--color-accent)]">「{selectedTag}」</span> 下{profileSearch.trim() ? `筛选出 ${displayProfiles.length} / ${tagProfiles.length}` : `共 ${tagProfiles.length}`} 个实例</>
                ) : (
                  <>全部实例，{profileSearch.trim() ? `筛选出 ${displayProfiles.length} / ${tagProfiles.length}` : `共 ${tagProfiles.length}`} 个</>
                )}
              </p>
            </div>
          ) : (
            <p className="text-sm text-[var(--color-text-muted)]">
              {selectedTag ? (
                <>标签 <span className="text-[var(--color-accent)]">「{selectedTag}」</span> 下{profileSearch.trim() ? `筛选出 ${displayProfiles.length} / ${tagProfiles.length}` : `共 ${tagProfiles.length}`} 个实例</>
              ) : (
                <>全部实例，{profileSearch.trim() ? `筛选出 ${displayProfiles.length} / ${tagProfiles.length}` : `共 ${tagProfiles.length}`} 个</>
              )}
            </p>
          )}
          <Button size="sm" onClick={openCreateTag}>
            <Plus className="w-4 h-4" />新建标签
          </Button>
        </div>

        {tagEditorOpen && (
          <TagEditor
            existingTags={allTags}
            onCancel={closeTagEditor}
            onCreate={handleTagCreated}
          />
        )}

        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="relative w-full sm:w-56">
            <Search className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--color-text-muted)]" />
            <Input
              value={profileSearch}
              onChange={event => setProfileSearch(event.target.value)}
              placeholder="搜索实例名称"
              className="pl-9 pr-9"
            />
            {profileSearch.trim() && (
              <button
                type="button"
                onClick={() => setProfileSearch('')}
                className="absolute right-2 top-1/2 flex h-6 w-6 -translate-y-1/2 items-center justify-center rounded text-[var(--color-text-muted)] hover:bg-[var(--color-bg-muted)] hover:text-[var(--color-text-primary)]"
                title="清空搜索"
              >
                <X className="h-3.5 w-3.5" />
              </button>
            )}
          </div>

          {/* 批量操作栏 */}
          <ActionBar
            selectedCount={selectedIds.size}
            allTags={allTags}
            onAddTags={handleAddTags}
            onRemoveTags={handleRemoveTags}
            onClear={() => setSelectedIds(new Set())}
          />
        </div>

        {/* 实例表格 */}
        <div className="flex-1 min-h-0 overflow-hidden rounded-xl border border-[var(--color-border-default)] bg-[var(--color-bg-surface)]">
          <div className="overflow-auto h-full">
            <table className="min-w-full">
              <thead className="sticky top-0 z-10">
                <tr>
                  <th className="px-4 py-3 bg-[var(--color-bg-muted)] w-10">
                    <input
                      type="checkbox"
                      className="w-4 h-4 rounded cursor-pointer accent-[var(--color-accent)]"
                      checked={isAllSelected}
                      ref={el => { if (el) el.indeterminate = isIndeterminate }}
                      onChange={toggleAll}
                    />
                  </th>
                  <th className="px-4 py-3 text-xs font-semibold text-[var(--color-text-muted)] uppercase tracking-wider bg-[var(--color-bg-muted)] text-left">实例名称</th>
                  <th className="px-4 py-3 text-xs font-semibold text-[var(--color-text-muted)] uppercase tracking-wider bg-[var(--color-bg-muted)] text-left">当前标签</th>
                  <th className="px-4 py-3 text-xs font-semibold text-[var(--color-text-muted)] uppercase tracking-wider bg-[var(--color-bg-muted)] text-left">状态</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[var(--color-border-muted)] bg-[var(--color-bg-surface)]">
                {loading ? (
                  <tr><td colSpan={4} className="px-4 py-16 text-center text-sm text-[var(--color-text-muted)]">加载中...</td></tr>
                ) : displayProfiles.length === 0 ? (
                  <tr><td colSpan={4} className="px-4 py-16 text-center text-sm text-[var(--color-text-muted)]">{profileSearch.trim() ? '没有匹配的实例' : '暂无实例'}</td></tr>
                ) : displayProfiles.map(p => (
                  <tr
                    key={p.profileId}
                    className={`transition-colors cursor-pointer ${selectedIds.has(p.profileId) ? 'bg-[var(--color-accent-muted)]' : 'hover:bg-[var(--color-bg-muted)]/50'}`}
                    onClick={() => toggleOne(p.profileId)}
                  >
                    <td className="px-4 py-3" onClick={e => e.stopPropagation()}>
                      <input
                        type="checkbox"
                        className="w-4 h-4 rounded cursor-pointer accent-[var(--color-accent)]"
                        checked={selectedIds.has(p.profileId)}
                        onChange={() => toggleOne(p.profileId)}
                      />
                    </td>
                    <td className="px-4 py-3 text-sm font-medium text-[var(--color-text-primary)]">{p.profileName}</td>
                    <td className="px-4 py-3">
                      <div className="flex flex-wrap gap-1">
                        {p.tags?.length ? p.tags.map(t => (
                          <Badge key={t} variant={t === selectedTag ? 'info' : 'default'}>{t}</Badge>
                        )) : <span className="text-xs text-[var(--color-text-muted)]">无标签</span>}
                      </div>
                    </td>
                    <td className="px-4 py-3">
                      <Badge variant={p.running ? 'success' : 'warning'} dot>{p.running ? '运行中' : '已停止'}</Badge>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>

        {saving && (
          <div className="fixed inset-0 bg-black/20 z-50 flex items-center justify-center">
            <div className="bg-[var(--color-bg-elevated)] rounded-lg px-6 py-4 text-sm text-[var(--color-text-primary)] shadow-xl">
              保存中...
            </div>
          </div>
        )}
      </div>
    </div>
  )
}
