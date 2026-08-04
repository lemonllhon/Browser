import { useMemo } from 'react'
import type { BrowserGroup } from '../types'
import { BrowserSelect } from './BrowserThemeControls'

interface GroupSelectorProps {
  groups: BrowserGroup[]
  value: string
  onChange: (groupId: string) => void
  placeholder?: string
  className?: string
}

interface FlatGroup extends BrowserGroup {
  level: number
}

// 将分组列表扁平化并计算层级
function flattenGroups(groups: BrowserGroup[]): FlatGroup[] {
  const map = new Map<string, BrowserGroup>()
  groups.forEach(g => map.set(g.groupId, g))

  const getLevel = (g: BrowserGroup): number => {
    if (!g.parentId || !map.has(g.parentId)) return 0
    return 1 + getLevel(map.get(g.parentId)!)
  }

  const result: FlatGroup[] = []
  const addChildren = (parentId: string, level: number) => {
    groups
      .filter(g => g.parentId === parentId)
      .sort((a, b) => a.sortOrder - b.sortOrder)
      .forEach(g => {
        result.push({ ...g, level })
        addChildren(g.groupId, level + 1)
      })
  }

  // 先添加根级分组
  addChildren('', 0)

  return result
}

export function GroupSelector({ groups, value, onChange, placeholder = '选择分组', className = '' }: GroupSelectorProps) {
  const flatGroups = useMemo(() => flattenGroups(groups), [groups])

  return (
    <BrowserSelect
      value={value}
      onChange={onChange}
      className={className}
      searchable
      searchPlaceholder="搜索实例分组"
      ariaLabel={placeholder}
      options={[
        { value: '', label: placeholder },
        ...flatGroups.map(g => ({
          value: g.groupId,
          label: `${'　'.repeat(g.level)}${g.groupName}`,
        })),
      ]}
    />
  )
}
