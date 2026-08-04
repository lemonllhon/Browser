import { useState } from 'react'
import { ChevronDown, ChevronRight, Filter, X } from 'lucide-react'
import { Input } from '../../../shared/components'
import { TagFilterBar } from './TagFilterBar'
import type { BrowserCore, BrowserProxy, BrowserGroupWithCount } from '../types'
import { formatProxyNodeLabel, formatProxyNodeTooltip } from '../utils/proxyDisplay'
import { BrowserSelect } from './BrowserThemeControls'

export interface InstanceFilters {
  keyword: string
  status: '' | 'running' | 'stopped'
  proxyId: string
  coreId: string
  tags: Set<string>
  kwSearch: string
  groupId: string   // '' = 全部, '__ungrouped__' = 未分组, 其他 = 具体分组ID
}

export const EMPTY_FILTERS: InstanceFilters = {
  keyword: '',
  status: '',
  proxyId: '',
  coreId: '',
  tags: new Set(),
  kwSearch: '',
  groupId: '',
}

export function isFiltersEmpty(f: InstanceFilters) {
  return !f.keyword && !f.status && !f.proxyId && !f.coreId && f.tags.size === 0 && !f.kwSearch && !f.groupId
}

interface Props {
  filters: InstanceFilters
  onChange: (f: InstanceFilters) => void
  proxies: BrowserProxy[]
  cores: BrowserCore[]
  allTags: string[]
  groups: BrowserGroupWithCount[]
}

export function InstanceFilterBar({ filters, onChange, proxies, cores, allTags, groups }: Props) {
  const [collapsed, setCollapsed] = useState(false)

  const set = <K extends keyof InstanceFilters>(key: K, value: InstanceFilters[K]) =>
    onChange({ ...filters, [key]: value })

  const hasFilter = !isFiltersEmpty(filters)
  const activeCount = [filters.keyword, filters.status, filters.proxyId, filters.coreId, filters.kwSearch, filters.groupId].filter(Boolean).length + filters.tags.size

  return (
    <div className="space-y-2">
      <div
        className="flex items-center gap-1.5 cursor-pointer select-none text-xs text-[var(--color-text-muted)] hover:text-[var(--color-text-primary)] transition-colors"
        onClick={() => setCollapsed(prev => !prev)}
      >
        {collapsed ? <ChevronRight className="w-3.5 h-3.5" /> : <ChevronDown className="w-3.5 h-3.5" />}
        <Filter className="w-3.5 h-3.5" />
        <span>筛选</span>
        {collapsed && activeCount > 0 && (
          <span className="ml-1 px-1.5 py-0.5 text-[10px] font-medium bg-[var(--color-accent)]/10 text-[var(--color-accent)] rounded-full">
            {activeCount}
          </span>
        )}
      </div>

      {!collapsed && (
        <>
          <div className="flex items-center gap-2 flex-wrap">
            <Input
              value={filters.keyword}
              onChange={e => set('keyword', e.target.value)}
              placeholder="搜索名称..."
              style={{ width: '180px' }}
            />
            <BrowserSelect
              value={filters.status}
              onChange={value => set('status', value as InstanceFilters['status'])}
              options={[
                { value: '', label: '全部状态' },
                { value: 'running', label: '运行中' },
                { value: 'stopped', label: '已停止' },
              ]}
              className="w-[120px]"
            />
            <BrowserSelect
              value={filters.proxyId}
              onChange={value => set('proxyId', value)}
              options={[
                { value: '', label: '全部代理' },
                { value: '__none__', label: '无代理' },
                ...proxies.map(p => ({ value: p.proxyId, label: formatProxyNodeLabel(p), title: formatProxyNodeTooltip(p) })),
              ]}
              searchable
              searchPlaceholder="搜索代理节点"
              className="w-[180px]"
            />
            <BrowserSelect
              value={filters.coreId}
              onChange={value => set('coreId', value)}
              options={[
                { value: '', label: '全部内核' },
                ...cores.map(c => ({ value: c.coreId, label: c.coreName })),
              ]}
              searchable
              searchPlaceholder="搜索浏览器内核"
              className="w-[160px]"
            />
            <BrowserSelect
              value={filters.groupId}
              onChange={value => set('groupId', value)}
              options={[
                { value: '', label: '全部分组' },
                { value: '__ungrouped__', label: '未分组' },
                ...groups.map(g => ({ value: g.groupId, label: g.groupName })),
              ]}
              searchable
              searchPlaceholder="搜索实例分组"
              className="w-[160px]"
            />
            <Input
              value={filters.kwSearch}
              onChange={e => set('kwSearch', e.target.value)}
              placeholder="搜索关键字值..."
              className="flex-1 min-w-[160px]"
            />
            {hasFilter && (
              <button
                onClick={() => onChange({ ...EMPTY_FILTERS, tags: new Set() })}
                className="flex items-center gap-1 px-2 py-1 text-xs text-[var(--color-text-muted)] hover:text-[var(--color-error)] hover:bg-[var(--color-bg-muted)] rounded transition-colors"
              >
                <X className="w-3.5 h-3.5" />
                清除
              </button>
            )}
          </div>
          <TagFilterBar
            tags={allTags}
            selected={filters.tags}
            onChange={tags => set('tags', tags)}
          />
        </>
      )}
    </div>
  )
}
