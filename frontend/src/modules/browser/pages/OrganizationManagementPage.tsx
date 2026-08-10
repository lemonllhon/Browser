import { FolderTree, Link2, Tag } from 'lucide-react'
import { useSearchParams } from 'react-router-dom'
import { Button } from '../../../shared/components'
import { DefaultContentLinkPage } from './DefaultContentLinkPage'
import { GroupManagementPage } from './GroupManagementPage'
import { TagManagementPage } from './TagManagementPage'

type OrganizationTab = 'tags' | 'groups' | 'defaults'

function normalizeTab(value: string | null): OrganizationTab {
  if (value === 'defaults') return 'defaults'
  return value === 'groups' ? 'groups' : 'tags'
}

export function OrganizationManagementPage() {
  const [searchParams, setSearchParams] = useSearchParams()
  const activeTab = normalizeTab(searchParams.get('tab'))

  const switchTab = (tab: OrganizationTab) => {
    setSearchParams(tab === 'tags' ? {} : { tab })
  }

  return (
    <div className="h-full flex flex-col animate-fade-in">
      <div className="pb-3 border-b border-[var(--color-border-muted)] bg-[var(--color-bg-base)]">
        <div className="flex items-center justify-between gap-4">
          <div>
            <h1 className="text-xl font-semibold text-[var(--color-text-primary)]">组织管理</h1>
            <p className="text-sm text-[var(--color-text-muted)] mt-1">统一维护实例标签与分组结构</p>
          </div>
          <div className="flex items-center gap-2 rounded-lg border border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] p-1">
            <Button
              size="sm"
              variant={activeTab === 'tags' ? undefined : 'ghost'}
              onClick={() => switchTab('tags')}
            >
              <Tag className="w-4 h-4" />
              标签
            </Button>
            <Button
              size="sm"
              variant={activeTab === 'groups' ? undefined : 'ghost'}
              onClick={() => switchTab('groups')}
            >
              <FolderTree className="w-4 h-4" />
              分组
            </Button>
            <Button
              size="sm"
              variant={activeTab === 'defaults' ? undefined : 'ghost'}
              onClick={() => switchTab('defaults')}
            >
              <Link2 className="w-4 h-4" />
              默认内容
            </Button>
          </div>
        </div>
      </div>
      <div className="flex-1 min-h-0 overflow-hidden">
        {activeTab === 'tags' && <TagManagementPage embedded />}
        {activeTab === 'groups' && <GroupManagementPage embedded />}
        {activeTab === 'defaults' && <DefaultContentLinkPage />}
      </div>
    </div>
  )
}
