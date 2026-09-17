import { Link, useLocation } from 'react-router-dom'
import {
  Activity,
  Bookmark,
  BookOpen,
  FileText,
  LayoutDashboard,
  ListChecks,
  Monitor,
  Settings,
  Database,
  ChevronLeft,
  ChevronRight,
  Layers,
  PieChart,
  Cpu,
  Globe,
  Tag,
  Puzzle,
  FolderTree,
  Bot,
  Workflow,
  type LucideIcon
} from 'lucide-react'
import clsx from 'clsx'
import { useLayoutStore } from '../../store/layoutStore'
import { projectConfig, navigationConfig } from '../../config'
import { handleTitlebarDoubleClick } from '../backend/desktopWindow'

// 导入应用logo
import logoImage from '../../resources/images/logo.png'

const iconMap: Record<string, LucideIcon> = {
  LayoutDashboard,
  Settings,
  Database,
  Layers,
  PieChart,
  Monitor,
  ListChecks,
  Activity,
  FileText,
  Cpu,
  Globe,
  Bookmark,
  BookOpen,
  Tag,
  Puzzle,
  FolderTree,
  Bot,
  Workflow,
}

function getIcon(iconName: string): LucideIcon {
  return iconMap[iconName] || LayoutDashboard
}

export function Sidebar() {
  const location = useLocation()
  const { sidebarCollapsed, toggleSidebar } = useLayoutStore()

  return (
    <aside className={clsx(
      'flex h-full min-h-0 shrink-0 flex-col overflow-hidden border-r border-[var(--color-border-default)] bg-[var(--color-bg-surface)] transition-all duration-300',
      sidebarCollapsed ? 'w-16' : 'w-60'
    )}>
      {/* Logo */}
      <div className={clsx(
        'window-titlebar h-14 shrink-0 flex items-center border-b border-[var(--color-border-muted)]',
        sidebarCollapsed ? 'justify-center px-2' : 'px-5'
      )} onDoubleClick={handleTitlebarDoubleClick}>
        {!sidebarCollapsed ? (
          <div className="flex items-center gap-2">
            <div className="trace-sidebar-logo w-6 h-6 flex-shrink-0 flex items-center justify-center">
              <img
                src={logoImage}
                alt="应用Logo"
                className="trace-sidebar-logo-image w-full h-full object-contain"
                onError={(e) => {
                  // 图片加载失败时显示首字母
                  e.currentTarget.style.display = 'none';
                  e.currentTarget.parentElement?.classList.add('fallback-logo');
                }}
              />
              <span className="hidden fallback-content flex h-full w-full items-center justify-center rounded-md bg-[var(--color-accent)] text-xs font-bold text-[var(--color-accent-foreground)]">
                {projectConfig.shortName.charAt(0)}
              </span>
            </div>
            <h2 className="text-base font-semibold text-[var(--color-text-primary)] tracking-tight truncate">
              {projectConfig.name}
            </h2>
          </div>
        ) : (
          <div className="trace-sidebar-logo w-8 h-8 flex items-center justify-center">
            <img
              src={logoImage}
              alt="应用Logo"
              className="trace-sidebar-logo-image w-full h-full object-contain"
              onError={(e) => {
                // 图片加载失败时显示首字母
                e.currentTarget.style.display = 'none';
                e.currentTarget.parentElement?.classList.add('fallback-logo');
              }}
            />
            <span className="hidden fallback-content flex h-full w-full items-center justify-center rounded-md bg-[var(--color-accent)] text-xs font-bold text-[var(--color-accent-foreground)]">
              {projectConfig.shortName.charAt(0)}
            </span>
          </div>
        )}
      </div>

      {/* Navigation */}
      <nav className="min-h-0 flex-1 space-y-6 overflow-y-auto overscroll-contain px-3 py-4">
        {navigationConfig.map((section) => (
          <div key={section.title}>
            {!sidebarCollapsed && (
              <h3 className="px-3 mb-2 text-xs font-semibold text-[var(--color-text-secondary)] uppercase tracking-widest">
                {section.title}
              </h3>
            )}
            <div className="space-y-1">
              {section.items.map((item) => {
                const Icon = getIcon(item.icon)
                const isActive = location.pathname === item.path
                
                return (
                  <Link
                    key={item.path}
                    to={item.path}
                    title={sidebarCollapsed ? item.name : undefined}
                    className={clsx(
                      'flex items-center rounded-lg transition-all duration-150',
                      isActive
                        ? 'bg-[var(--color-accent)] text-[var(--color-accent-foreground)] shadow-sm'
                        : 'text-[var(--color-text-secondary)] hover:bg-[var(--color-accent-muted)] hover:text-[var(--color-text-primary)]',
                      sidebarCollapsed 
                        ? 'justify-center w-10 h-10 mx-auto' 
                        : 'px-3 py-2.5 gap-3'
                    )}
                  >
                    <Icon className="w-[18px] h-[18px] flex-shrink-0" />
                    {!sidebarCollapsed && (
                      <span className="text-sm font-medium truncate">{item.name}</span>
                    )}
                  </Link>
                )
              })}
            </div>
          </div>
        ))}
      </nav>

      {/* Toggle Button */}
      <div className="p-3 border-t border-[var(--color-border-muted)]">
        <button
          onClick={toggleSidebar}
          className={clsx(
            'flex items-center rounded-lg text-[var(--color-text-muted)] hover:bg-[var(--color-accent-muted)] hover:text-[var(--color-text-secondary)] transition-all duration-150',
            sidebarCollapsed 
              ? 'justify-center w-10 h-10 mx-auto' 
              : 'w-full px-3 py-2 gap-3'
          )}
          title={sidebarCollapsed ? '展开' : '收起'}
        >
          {sidebarCollapsed ? (
            <ChevronRight className="w-[18px] h-[18px]" />
          ) : (
            <>
              <ChevronLeft className="w-[18px] h-[18px]" />
              <span className="text-sm">收起侧边栏</span>
            </>
          )}
        </button>
      </div>
    </aside>
  )
}
