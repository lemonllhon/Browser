import { Link } from 'react-router-dom'
import { Cookie, Copy, Eraser, Focus, Key, Play, RotateCcw, Settings, Shuffle, Square, Trash2 } from 'lucide-react'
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
  onCookieTransfer: (record: BrowserProfile) => void
  onClearCookies: (record: BrowserProfile) => void
  onCopy: (record: BrowserProfile) => void
  onDelete: (profileId: string) => void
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
  onCookieTransfer,
  onClearCookies,
  onCopy,
  onDelete,
}: BrowserProfileActionsProps) {
  const compact = mode === 'table'
  const iconClass = compact ? 'w-4 h-4' : 'w-4 h-4 mr-1.5'
  const iconOnlyClass = 'w-4 h-4'
  const actionClass = compact ? 'h-9 w-9 px-0 shrink-0' : 'shrink-0'
  const ghostClass = compact ? actionClass : 'px-3 shrink-0'

  return (
    <div className={compact ? 'flex items-center justify-center gap-0.5' : 'flex items-center gap-1 flex-wrap'}>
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
          onClick={() => onCookieTransfer(record)}
          aria-label="Cookie 导入导出"
          title={record.debugReady ? 'Cookie 导入导出' : '调试接口就绪后才能管理 Cookie'}
          className={ghostClass}
          disabled={!record.debugReady || isClearingCookies || isBusy}
        >
          <Cookie className={iconClass} />
          {!compact && 'Cookie'}
        </Button>
      )}
      <Button
        size="sm"
        variant="ghost"
        onClick={() => onClearCookies(record)}
        aria-label={record.running ? '清空全部 Cookie' : '清空用户数据'}
        title={clearCookieTitle}
        className={compact ? actionClass : 'px-3 shrink-0 text-[var(--color-error)] hover:text-[var(--color-error)] hover:bg-[var(--color-error-muted)]'}
        loading={isClearingCookies}
        disabled={!canClearCookies || (isBusy && !isClearingCookies)}
      >
        {!isClearingCookies && <Eraser className={`${iconOnlyClass} text-[var(--color-error)]`} />}
      </Button>
      {!record.running && (
        <Link to={`/browser/edit/${record.profileId}`} className={compact ? 'shrink-0' : undefined}><Button size="sm" variant="ghost" title={disabledBySync ? '同步状态下无法修改主控窗口' : '配置'} className={ghostClass} disabled={disabledBySync || isBusy}><Settings className={iconClass} />{!compact && '配置'}</Button></Link>
      )}
      <Button size="sm" variant="ghost" onClick={() => onCopy(record)} title="克隆" className={ghostClass} disabled={isBusy}><Copy className={iconClass} />{!compact && '克隆'}</Button>
      {!record.running && (
        <Button size="sm" variant="ghost" onClick={() => onDelete(record.profileId)} title={disabledBySync ? '同步状态下无法修改主控窗口' : '删除'} className={compact ? actionClass : 'px-3 shrink-0 text-[var(--color-error)] hover:text-[var(--color-error)] hover:bg-[var(--color-error-muted)]'} disabled={disabledBySync || isBusy}><Trash2 className={`${iconClass} text-[var(--color-error)]`} />{!compact && '删除'}</Button>
      )}
    </div>
  )
}
