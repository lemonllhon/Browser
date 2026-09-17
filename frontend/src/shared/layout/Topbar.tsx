import { useState, useRef, useEffect } from 'react'
import { Bell, Search, User, Settings, Check, Trash2, Info, AlertCircle, CheckCircle } from 'lucide-react'
import { Link, useNavigate } from 'react-router-dom'
import clsx from 'clsx'
import { useNotificationStore, type Notification } from '../../store/notificationStore'
import { APP_UPDATE_OPEN_PENDING_EVENT } from '../appUpdateUi'
import { handleTitlebarDoubleClick } from '../backend/desktopWindow'
import { WindowControls } from './WindowControls'
import {
  SYNC_AUTH_CHANGED_EVENT,
  fetchSyncAuthSession,
  formatSyncUserDisplayName,
  isSyncSessionOnline,
  loadSyncAuthSession,
  type SyncAuthSession
} from '../../modules/profile/syncAuth'

function NotificationDropdown({
  notifications,
  onNotificationClick,
  onMarkAllAsRead,
  onClear
  }: {
  notifications: Notification[]
  onNotificationClick: (notification: Notification) => void
  onMarkAllAsRead: () => void
  onClear: () => void
}) {
  const unreadCount = notifications.filter(n => !n.read).length

  const getIcon = (type: Notification['type']) => {
    switch (type) {
      case 'success': return <CheckCircle className="w-4 h-4 text-[var(--color-success)]" />
      case 'warning': return <AlertCircle className="w-4 h-4 text-[var(--color-warning)]" />
      case 'error': return <AlertCircle className="w-4 h-4 text-[var(--color-error)]" />
      default: return <Info className="w-4 h-4 text-[var(--color-accent)]" />
    }
  }

  return (
    <div className="absolute right-0 top-full mt-2 w-80 bg-[var(--color-bg-surface)] border border-[var(--color-border-default)] rounded-xl shadow-xl overflow-hidden z-50 animate-fade-in">
      {/* Header */}
      <div className="px-4 py-3 border-b border-[var(--color-border-muted)] flex items-center justify-between">
        <div className="flex items-center gap-2">
          <span className="text-sm font-semibold text-[var(--color-text-primary)]">通知</span>
          {unreadCount > 0 && (
            <span className="px-1.5 py-0.5 text-xs font-medium bg-[var(--color-accent)] text-[var(--color-accent-foreground)] rounded-full">
              {unreadCount}
            </span>
          )}
        </div>
        <div className="flex items-center gap-1">
          {unreadCount > 0 && (
            <button
              onClick={onMarkAllAsRead}
              className="p-1.5 text-xs text-[var(--color-text-muted)] hover:text-[var(--color-accent)] hover:bg-[var(--color-bg-muted)] rounded transition-colors"
              title="全部标为已读"
            >
              <Check className="w-3.5 h-3.5" />
            </button>
          )}
          <button
            onClick={onClear}
            className="p-1.5 text-xs text-[var(--color-text-muted)] hover:text-[var(--color-error)] hover:bg-[var(--color-bg-muted)] rounded transition-colors"
            title="清空通知"
          >
            <Trash2 className="w-3.5 h-3.5" />
          </button>
        </div>
      </div>

      {/* Notification List */}
      <div className="max-h-80 overflow-y-auto">
        {notifications.length === 0 ? (
          <div className="py-8 text-center text-[var(--color-text-muted)]">
            <Bell className="w-8 h-8 mx-auto mb-2 opacity-50" />
            <p className="text-sm">暂无通知</p>
          </div>
        ) : (
          notifications.map((notification) => (
            <div
              key={notification.id}
              onClick={() => onNotificationClick(notification)}
              className={clsx(
                'px-4 py-3 border-b border-[var(--color-border-muted)] last:border-0 cursor-pointer transition-colors hover:bg-[var(--color-bg-muted)]',
                !notification.read && 'bg-[var(--color-accent-muted)]'
              )}
            >
              <div className="flex gap-3">
                <div className="shrink-0 mt-0.5">
                  {getIcon(notification.type)}
                </div>
                <div className="flex-1 min-w-0">
                  <div className="flex items-start justify-between gap-2">
                    <p className={clsx(
                      'text-sm truncate',
                      notification.read ? 'text-[var(--color-text-secondary)]' : 'text-[var(--color-text-primary)] font-medium'
                    )}>
                      {notification.title}
                    </p>
                    {!notification.read && (
                      <span className="w-2 h-2 rounded-full bg-[var(--color-accent)] shrink-0 mt-1.5" />
                    )}
                  </div>
                  <p className="text-xs text-[var(--color-text-muted)] mt-0.5 line-clamp-2">
                    {notification.message}
                  </p>
                  {(notification.action?.route || notification.action?.event) && (
                    <p className="text-xs text-[var(--color-accent)] mt-1">
                      点击查看
                    </p>
                  )}
                  <p className="text-xs text-[var(--color-text-muted)] mt-1">
                    {notification.time}
                  </p>
                </div>
              </div>
            </div>
          ))
        )}
      </div>

      {/* Footer */}
      {notifications.length > 0 && (
        <div className="px-4 py-2 border-t border-[var(--color-border-muted)] bg-[var(--color-bg-muted)]/50">
          <button className="w-full text-xs text-center text-[var(--color-accent)] hover:underline">
            查看全部通知
          </button>
        </div>
      )}
    </div>
  )
}

export function Topbar() {
  const navigate = useNavigate()
  const [showNotifications, setShowNotifications] = useState(false)
  const [syncSession, setSyncSession] = useState<SyncAuthSession | null>(() => loadSyncAuthSession())
  const [syncOnline, setSyncOnline] = useState(() => isSyncSessionOnline(loadSyncAuthSession()))
  const [syncConfigured, setSyncConfigured] = useState(() => !!loadSyncAuthSession())
  const { notifications, markAsRead, markAllAsRead, clearNotifications } = useNotificationStore()
  const dropdownRef = useRef<HTMLDivElement>(null)

  const unreadCount = notifications.filter(n => !n.read).length

  const handleNotificationClick = (notification: Notification) => {
    markAsRead(notification.id)
    if (!notification.action?.route && !notification.action?.event) return
    setShowNotifications(false)
    if (notification.action.event === APP_UPDATE_OPEN_PENDING_EVENT) {
      window.dispatchEvent(new CustomEvent(APP_UPDATE_OPEN_PENDING_EVENT))
    }
    if (notification.action.route) {
      navigate(notification.action.route)
    }
  }

  // 点击外部关闭
  useEffect(() => {
    function handleClickOutside(event: MouseEvent) {
      if (dropdownRef.current && !dropdownRef.current.contains(event.target as Node)) {
        setShowNotifications(false)
      }
    }
    document.addEventListener('mousedown', handleClickOutside)
    return () => document.removeEventListener('mousedown', handleClickOutside)
  }, [])

  useEffect(() => {
    const applySyncStatus = (session: SyncAuthSession | null) => {
      setSyncSession(session)
      setSyncConfigured(!!session)
      setSyncOnline(isSyncSessionOnline(session))
    }

    const refreshSyncStatus = (event?: Event) => {
      const session = event instanceof CustomEvent
        ? event.detail as SyncAuthSession | null
        : loadSyncAuthSession()
      applySyncStatus(session)
    }

    void fetchSyncAuthSession().catch(() => applySyncStatus(null))
    window.addEventListener(SYNC_AUTH_CHANGED_EVENT, refreshSyncStatus)
    const timer = window.setInterval(() => {
      void fetchSyncAuthSession().catch(() => applySyncStatus(loadSyncAuthSession()))
    }, 15000)
    return () => {
      window.removeEventListener(SYNC_AUTH_CHANGED_EVENT, refreshSyncStatus)
      window.clearInterval(timer)
    }
  }, [])

  const syncUserDisplayName = formatSyncUserDisplayName(syncSession, 'Admin')

  return (
    <header
      className="window-titlebar flex h-14 shrink-0 items-center justify-between gap-3 border-b border-[var(--color-border-default)] bg-[var(--color-bg-surface)] pl-4 pr-2"
      onDoubleClick={handleTitlebarDoubleClick}
    >
      {/* 搜索框在窄窗口下收缩，为窗口控制按钮保留空间 */}
      <div className="window-no-drag w-64 min-w-[6rem] shrink">
        <div className="relative">
          <Search className="absolute left-3 top-1/2 -translate-y-1/2 w-4 h-4 text-[var(--color-text-muted)]" />
          <input
            type="text"
            placeholder="搜索..."
            className="w-full h-8 pl-9 pr-3 bg-[var(--color-bg-muted)] border border-transparent rounded-md text-sm text-[var(--color-text-primary)] placeholder:text-[var(--color-text-muted)] focus:outline-none focus:bg-[var(--color-bg-surface)] focus:border-[var(--color-border-strong)] transition-all duration-150"
          />
        </div>
      </div>

      {/* 中间留白 */}
      <div className="min-w-[2rem] self-stretch flex-1" />

      {/* 右侧操作 */}
      <div className="window-no-drag flex shrink-0 items-center gap-1">
        {/* 通知按钮 */}
        <div className="relative" ref={dropdownRef}>
          <button
            onClick={() => setShowNotifications(!showNotifications)}
            className={clsx(
              'relative w-8 h-8 flex items-center justify-center rounded-md transition-colors duration-150',
              showNotifications
                ? 'text-[var(--color-accent)] bg-[var(--color-accent-muted)]'
                : 'text-[var(--color-text-muted)] hover:text-[var(--color-text-secondary)] hover:bg-[var(--color-accent-muted)]'
            )}
            title="通知"
          >
            <Bell className="w-4 h-4" />
            {unreadCount > 0 && (
              <span className="absolute -top-0.5 -right-0.5 w-4 h-4 text-[10px] font-medium bg-[var(--color-error)] text-[var(--color-error-foreground)] rounded-full flex items-center justify-center">
                {unreadCount > 9 ? '9+' : unreadCount}
              </span>
            )}
          </button>

          {showNotifications && (
            <NotificationDropdown
              notifications={notifications}
              onNotificationClick={handleNotificationClick}
              onMarkAllAsRead={markAllAsRead}
              onClear={() => {
                clearNotifications()
                setShowNotifications(false)
              }}
            />
          )}
        </div>

        <Link
          to="/settings"
          className="w-8 h-8 flex items-center justify-center text-[var(--color-text-muted)] hover:text-[var(--color-text-secondary)] hover:bg-[var(--color-accent-muted)] rounded-md transition-colors duration-150"
          title="设置"
        >
          <Settings className="w-4 h-4" />
        </Link>

        <div className="w-px h-5 bg-[var(--color-border-default)] mx-1.5" />

        <Link
          to="/profile"
          className="flex items-center gap-2 pl-1 pr-2.5 py-1 rounded-md hover:bg-[var(--color-accent-muted)] transition-colors duration-150"
        >
          <div className="w-7 h-7 bg-[var(--color-accent)] rounded-md flex items-center justify-center">
            <User className="w-3.5 h-3.5 text-[var(--color-accent-foreground)]" />
          </div>
          <span className="max-w-40 truncate text-sm font-medium text-[var(--color-text-secondary)]" title={syncUserDisplayName}>
            {syncUserDisplayName}
          </span>
          <span
            className={clsx(
              'h-2 w-2 rounded-full',
              syncOnline ? 'bg-[var(--color-success)] ring-2 ring-[var(--color-success)]' : syncConfigured ? 'bg-[var(--color-warning)]' : 'bg-[var(--color-border-strong)]'
            )}
            title={syncOnline ? '同步服务在线' : syncConfigured ? '同步服务离线' : '未授权同步服务'}
          />
        </Link>
        <div className="mx-1.5 h-5 w-px bg-[var(--color-border-default)]" />
        <WindowControls />
      </div>
    </header>
  )
}
