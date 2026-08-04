import { Button } from '../../../../shared/components'
import { BUILTIN_PROXY_IDS } from '../../utils/proxyDisplay'
import type { ProxyDisplayInfo } from '../../utils/proxyDisplay'

interface ProxyRowActionsProps {
  record: ProxyDisplayInfo
  latencyValue?: number
  checkingIPHealth: boolean
  onTest: (record: ProxyDisplayInfo) => void
  onCheckIPHealth: (record: ProxyDisplayInfo) => void
  onEdit: (record: ProxyDisplayInfo) => void
  onDelete: (proxyId: string) => void
}

export function ProxyRowActions({
  record,
  latencyValue,
  checkingIPHealth,
  onTest,
  onCheckIPHealth,
  onEdit,
  onDelete,
}: ProxyRowActionsProps) {
  const isBuiltin = BUILTIN_PROXY_IDS.has(record.proxyId)
  const isLocalBuiltin = record.proxyId === '__local__'
  const canEdit = !isBuiltin || isLocalBuiltin

  return (
    <div className="flex flex-nowrap justify-center gap-0 whitespace-nowrap">
      <Button
        size="sm" variant="ghost"
        className="shrink-0 !px-2"
        onClick={(e) => { e.stopPropagation(); onTest(record) }}
        loading={latencyValue === -1}
        disabled={record.proxyConfig === 'direct://'}
      >测延迟</Button>
      <Button
        size="sm" variant="ghost"
        className="shrink-0 !px-2"
        onClick={(e) => { e.stopPropagation(); onCheckIPHealth(record) }}
        loading={checkingIPHealth}
        disabled={record.proxyConfig === 'direct://'}
      >IP健康</Button>
      <Button
        size="sm" variant="ghost"
        className="shrink-0 !px-2"
        disabled={!canEdit}
        title={!canEdit ? '内置直连代理不可编辑' : undefined}
        onClick={(e) => { e.stopPropagation(); if (canEdit) onEdit(record) }}
      >编辑</Button>
      <Button
        size="sm" variant="danger"
        className="shrink-0 !px-2"
        disabled={isBuiltin}
        title={isBuiltin ? '内置代理不可删除' : undefined}
        onClick={(e) => { e.stopPropagation(); if (!isBuiltin) onDelete(record.proxyId) }}
      >删除</Button>
    </div>
  )
}
