import { Link } from 'react-router-dom'
import { Cookie, Copy, Eraser, Focus, Key, Lock, Play, RotateCcw, Settings, Shuffle, Square, Trash2, Unlock } from 'lucide-react'
import { Button } from '../../../../shared/components'
import type { BrowserProfile } from '../../types'

interface BrowserProfileActionsProps {
  record: BrowserProfile
  mode: 'table' | 'card'
  disabledBySync: boolean
  isStarting: boolean
  isStopping: boolean
  isSwitchingProxy: boolean
  isPinning: boolean
  isClearingCookies: boolean
  isLocking: boolean
  isBusy: boolean
  canClearCookies: boolean
  showKeywordsAction: boolean
  preferredMarkerIndex?: number
  clearCookieTitle: string
  onStart: (profileId: string, preferredMarkerIndex?: number) => void
  onStop: (profileId: string) => void
  onSwitchProxyNow: (profileId: string) => void
  onPinCenter: (profileId: string) => void
  onRestart: (profileId: string) => void
  onOpenKeywords: (record: BrowserProfile) => void
  onManageCookies: (record: BrowserProfile) => void
  onClearCookies: (record: BrowserProfile) => void
  onCopy: (record: BrowserProfile) => void
  onToggleLock: (record: BrowserProfile) => void
  onDelete: (profileId: string) => void
}

const TABLE_ACTION_BUTTON_WIDTH = 36
const TABLE_ACTION_GAP = 2
const TABLE_ACTION_CELL_HORIZONTAL_PADDING = 32

/**
 * Keep the table action column sized to the controls that can actually be
 * rendered for the current rows. The button classes below intentionally use
 * a fixed 36px square in table mode, so the calculation stays in sync with
 * the rendered toolbar without requiring a one-time DOM measurement.
 */
export function getBrowserProfileTableActionCount(record: BrowserProfile, showKeywordsAction: boolean) {
  let count = 1 // start / stop

  if (record.running && record.autoProxySwitchEnabled) count += 1 // switch proxy
  if (record.running) count += 1 // pin center
  if (record.running) count += 1 // restart
  if (showKeywordsAction) count += 1
  if (record.running) count += 1 // Cookie
  if (!record.running && !record.isLocked) count += 1 // clear user data
  if (!record.running) count += 1 // configure
  if (!record.running) count += 1 // clone
  count += 1 // lock / unlock
  if (!record.running && !record.isLocked) count += 1 // delete

  return count
}

export function getBrowserProfileTableActionColumnWidth(records: BrowserProfile[], showKeywordsAction: boolean) {
  const maxActionCount = records.reduce(
    (max, record) => Math.max(max, getBrowserProfileTableActionCount(record, showKeywordsAction)),
    0,
  )

  if (maxActionCount === 0) return 96

  return TABLE_ACTION_CELL_HORIZONTAL_PADDING
    + maxActionCount * TABLE_ACTION_BUTTON_WIDTH
    + Math.max(0, maxActionCount - 1) * TABLE_ACTION_GAP
}

export function BrowserProfileActions({
  record,
  mode,
  disabledBySync,
  isStarting,
  isStopping,
  isSwitchingProxy,
  isPinning,
  isClearingCookies,
  isLocking,
  isBusy,
  canClearCookies,
  showKeywordsAction,
  preferredMarkerIndex,
  clearCookieTitle,
  onStart,
  onStop,
  onSwitchProxyNow,
  onPinCenter,
  onRestart,
  onOpenKeywords,
  onManageCookies,
  onClearCookies,
  onCopy,
  onToggleLock,
  onDelete,
}: BrowserProfileActionsProps) {
  const compact = mode === 'table'
  const iconClass = compact ? 'w-4 h-4' : 'w-4 h-4 mr-1.5'
  const iconOnlyClass = 'w-4 h-4'
  const actionClass = compact ? 'h-9 w-9 px-0 shrink-0' : 'shrink-0'
  const ghostClass = compact ? actionClass : 'px-3 shrink-0'

  return (
    <div className={compact ? 'flex items-center justify-start gap-0.5' : 'flex items-center gap-1 flex-wrap'}>
      {record.running ? (
        <Button size="sm" variant="secondary" className={actionClass} onClick={() => onStop(record.profileId)} title={disabledBySync ? '同步状态下无法修改主控窗口' : (isStopping ? '停止中' : '停止')} loading={isStopping} disabled={disabledBySync}>
          {!isStopping && <Square className={iconClass} />}
          {!compact && (isStopping ? '停止中' : '停止')}
        </Button>
      ) : (
        <Button size="sm" className={actionClass} onClick={() => onStart(record.profileId, preferredMarkerIndex)} title={disabledBySync ? '同步状态下无法修改主控窗口' : (isStarting ? '启动中' : '启动')} loading={isStarting} disabled={disabledBySync}>
          {!isStarting && <Play className={`${iconClass} fill-current`} />}
          {!compact && (isStarting ? '启动中' : '启动')}
        </Button>
      )}
      {record.running && record.autoProxySwitchEnabled && (
        <Button size="sm" variant="ghost" onClick={() => onSwitchProxyNow(record.profileId)} title={disabledBySync ? '同步状态下无法修改主控窗口' : '手动切换出口'} className={ghostClass} loading={isSwitchingProxy} disabled={disabledBySync || (isBusy && !isSwitchingProxy)}>
          {!isSwitchingProxy && <Shuffle className={iconClass} />}
          {!compact && (isSwitchingProxy ? '切换中' : '切换出口')}
        </Button>
      )}
      {record.running && (
        <Button size="sm" variant="ghost" onClick={() => onPinCenter(record.profileId)} title="定位居中" className={ghostClass} loading={isPinning} disabled={isBusy && !isPinning}>
          {!isPinning && <Focus className={iconClass} />}
          {!compact && (isPinning ? '定位中' : '定位居中')}
        </Button>
      )}
      {record.running && (
        <>
          {!compact && <span className="w-px h-4 bg-[var(--color-border-muted)] mx-1"></span>}
          <Button size="sm" variant="ghost" onClick={() => onRestart(record.profileId)} title={disabledBySync ? '同步状态下无法修改主控窗口' : '重启'} className={ghostClass} disabled={disabledBySync || isBusy}><RotateCcw className={iconClass} />{!compact && '重启'}</Button>
        </>
      )}
      {showKeywordsAction && (
        <Button size="sm" variant="ghost" onClick={() => onOpenKeywords(record)} title={compact ? '关键字' : '关键字管理'} className={ghostClass} disabled={isBusy}><Key className={iconClass} />{!compact && '关键字'}</Button>
      )}
      {record.running && (
        <Button
          size="sm"
          variant="ghost"
          onClick={() => onManageCookies(record)}
          aria-label="Cookie 管理"
          title={record.debugReady ? 'Cookie 管理' : '调试接口就绪后才能管理 Cookie'}
          className={ghostClass}
          loading={isClearingCookies}
          disabled={!record.debugReady || isClearingCookies || isBusy}
        >
          {!isClearingCookies && <Cookie className={iconClass} />}
          {!compact && 'Cookie'}
        </Button>
      )}
      {!record.running && !record.isLocked && (
        <Button
          size="sm"
          variant="ghost"
          onClick={() => onClearCookies(record)}
          aria-label="清空用户数据"
          title={clearCookieTitle}
          className={compact ? actionClass : 'px-3 shrink-0 text-[var(--color-error)] hover:text-[var(--color-error)] hover:bg-[var(--color-error-muted)]'}
          loading={isClearingCookies}
          disabled={!canClearCookies || (isBusy && !isClearingCookies)}
        >
          {!isClearingCookies && <Eraser className={`${iconOnlyClass} text-[var(--color-error)]`} />}
        </Button>
      )}
      {!record.running && (
        <Link to={`/browser/edit/${record.profileId}`} className={compact ? 'shrink-0' : undefined}><Button size="sm" variant="ghost" title={disabledBySync ? '同步状态下无法修改主控窗口' : '配置'} className={ghostClass} disabled={disabledBySync || isBusy}><Settings className={iconClass} />{!compact && '配置'}</Button></Link>
      )}
      {!record.running && (
        <Button size="sm" variant="ghost" onClick={() => onCopy(record)} title="克隆" className={ghostClass} disabled={isBusy}><Copy className={iconClass} />{!compact && '克隆'}</Button>
      )}
      <Button
        size="sm"
        variant="ghost"
        onClick={() => onToggleLock(record)}
        title={disabledBySync ? '同步状态下无法修改主控窗口' : record.isLocked ? '解锁实例，恢复清空与删除操作' : '锁定实例，隐藏清空与删除操作'}
        aria-label={record.isLocked ? '解锁实例' : '锁定实例'}
        className={`${ghostClass} ${record.isLocked ? 'bg-[var(--color-accent-muted)] text-[var(--color-accent)]' : ''}`}
        loading={isLocking}
        disabled={disabledBySync || (isBusy && !isLocking) || isLocking}
      >
        {!isLocking && (record.isLocked ? <Lock className={iconClass} /> : <Unlock className={iconClass} />)}
        {!compact && (isLocking ? '保存中' : record.isLocked ? '解锁' : '锁定')}
      </Button>
      {!record.running && !record.isLocked && (
        <Button size="sm" variant="ghost" onClick={() => onDelete(record.profileId)} title={disabledBySync ? '同步状态下无法修改主控窗口' : '删除'} className={compact ? actionClass : 'px-3 shrink-0 text-[var(--color-error)] hover:text-[var(--color-error)] hover:bg-[var(--color-error-muted)]'} disabled={disabledBySync || isBusy}><Trash2 className={`${iconClass} text-[var(--color-error)]`} />{!compact && '删除'}</Button>
      )}
    </div>
  )
}
