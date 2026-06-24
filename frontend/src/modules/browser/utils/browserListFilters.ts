import type { InstanceFilters } from '../components/InstanceFilterBar'
import type { SortOrder } from '../../../shared/components/Table'
import type { BrowserCore, BrowserProfile } from '../types'
import { naturalCompareText } from './browserListFormat'
import { browserProfileHasProxyAssignment, getBrowserProfileEffectiveProxyId } from './browserListProxyDisplay'

export const resolveBrowserProfileCore = (
  profile: BrowserProfile,
  cores: BrowserCore[],
  defaultCore: BrowserCore | null,
) => {
  const coreId = (profile.coreId || '').trim()
  if (coreId && !/^default$/i.test(coreId)) {
    return cores.find(core => core.coreId === coreId) || null
  }
  return defaultCore
}

export const getBrowserProfileCoreLabel = (
  profile: BrowserProfile,
  cores: BrowserCore[],
  defaultCore: BrowserCore | null,
) => {
  const resolvedCore = resolveBrowserProfileCore(profile, cores, defaultCore)
  if (resolvedCore) {
    return resolvedCore.coreName
  }

  const coreId = (profile.coreId || '').trim()
  if (!coreId || /^default$/i.test(coreId)) {
    return '使用默认内核'
  }
  return coreId
}

interface FilterAndSortBrowserProfilesOptions {
  profiles: BrowserProfile[]
  filters: InstanceFilters
  profileOrder: string[]
  cores: BrowserCore[]
  defaultCore: BrowserCore | null
  sortColumn?: string
  sortOrder?: SortOrder
}

export const filterAndSortBrowserProfiles = ({
  profiles,
  filters,
  profileOrder,
  cores,
  defaultCore,
  sortColumn,
  sortOrder,
}: FilterAndSortBrowserProfilesOptions) => {
  const profileOrderIndex = new Map(profileOrder.map((profileId, index) => [profileId, index]))
  const keyword = filters.keyword.toLowerCase()
  const keywordSearch = filters.kwSearch.toLowerCase()

  const defaultCompare = (left: BrowserProfile, right: BrowserProfile) => {
    const orderLeft = profileOrderIndex.get(left.profileId)
    const orderRight = profileOrderIndex.get(right.profileId)
    if (orderLeft !== undefined || orderRight !== undefined) {
      if (orderLeft === undefined) return 1
      if (orderRight === undefined) return -1
      if (orderLeft !== orderRight) return orderLeft - orderRight
    }
    return naturalCompareText(left.profileName, right.profileName)
  }

  return profiles.filter(profile => {
    if (filters.groupId === '__ungrouped__' && profile.groupId) return false
    if (filters.groupId && filters.groupId !== '__ungrouped__' && profile.groupId !== filters.groupId) return false

    if (keyword && !profile.profileName.toLowerCase().includes(keyword)) return false
    if (filters.status === 'running' && !profile.running) return false
    if (filters.status === 'stopped' && profile.running) return false
    if (filters.proxyId === '__none__' && browserProfileHasProxyAssignment(profile)) return false
    if (filters.proxyId && filters.proxyId !== '__none__' && getBrowserProfileEffectiveProxyId(profile) !== filters.proxyId) return false
    if (filters.coreId) {
      const effectiveCore = resolveBrowserProfileCore(profile, cores, defaultCore)
      if (!effectiveCore || effectiveCore.coreId !== filters.coreId) return false
    }
    if (filters.tags.size > 0 && !profile.tags?.some(tag => filters.tags.has(tag))) return false
    if (keywordSearch) {
      const hit = profile.keywords?.some(value => value.toLowerCase().includes(keywordSearch))
      if (!hit) return false
    }
    return true
  }).sort((left, right) => {
    if (sortOrder) {
      let result = 0
      if (sortColumn === 'profileName') {
        result = naturalCompareText(left.profileName, right.profileName)
      } else if (sortColumn === 'updatedAt') {
        const leftTime = Date.parse(left.updatedAt || '')
        const rightTime = Date.parse(right.updatedAt || '')
        const safeLeftTime = Number.isNaN(leftTime) ? 0 : leftTime
        const safeRightTime = Number.isNaN(rightTime) ? 0 : rightTime
        result = safeLeftTime - safeRightTime
      }
      if (result !== 0) {
        return sortOrder === 'asc' ? result : -result
      }
    }
    return defaultCompare(left, right)
  })
}
