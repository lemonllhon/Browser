import { Button, FormItem, Input, Modal, Textarea } from '../../../../shared/components'
import type { BrowserProxy, BrowserProxyProbePolicy, ProxyIPHealthResult } from '../../types'
import type { ProtoBrowserProxySourceQuarantine } from '../../../../shared/ipc/proxy'
import { ProxyProbePolicyFields } from './ProxyProbePolicyFields'
import { ProxyEditableSelect } from '../BrowserThemeControls'

export interface ProxySourceEditForm {
  sourceUrl: string
  sourceDisplayName: string
  groupName: string
  namePrefix: string
  dnsServers: string
  nodeProbePolicy: BrowserProxyProbePolicy
  sourceFetchPolicy: BrowserProxyProbePolicy
}

interface ProxySourceEditModalProps {
  open: boolean
  form: ProxySourceEditForm
  groups: string[]
  probeCandidates: BrowserProxy[]
  ipHealthResults: Record<string, ProxyIPHealthResult>
  quarantineItems: ProtoBrowserProxySourceQuarantine[]
  quarantineActionKey: string
  onClose: () => void
  onSave: () => void
  onFormChange: (updater: (prev: ProxySourceEditForm) => ProxySourceEditForm) => void
  onRecoverQuarantine: (item: ProtoBrowserProxySourceQuarantine) => void
  onRetryQuarantine: (item: ProtoBrowserProxySourceQuarantine) => void
}

export function ProxySourceEditModal({
  open,
  form,
  groups,
  probeCandidates,
  ipHealthResults,
  quarantineItems,
  quarantineActionKey,
  onClose,
  onSave,
  onFormChange,
  onRecoverQuarantine,
  onRetryQuarantine,
}: ProxySourceEditModalProps) {
  return (
    <Modal
      open={open}
      onClose={onClose}
      title="编辑订阅"
      width="560px"
      footer={
        <>
          <Button variant="secondary" onClick={onClose}>取消</Button>
          <Button onClick={onSave}>保存</Button>
        </>
      }
    >
      <div className="space-y-4">
        <FormItem label="资源名称" required>
          <Input
            value={form.sourceDisplayName}
            onChange={e => onFormChange(prev => ({ ...prev, sourceDisplayName: e.target.value }))}
            placeholder="例如：美国健康节点、韩国住宅节点"
          />
        </FormItem>
        <FormItem label="订阅 URL / 手动资源标识" required>
          <Input
            value={form.sourceUrl}
            onChange={e => onFormChange(prev => ({ ...prev, sourceUrl: e.target.value }))}
            placeholder="https://example.com/clash/subscription"
          />
          <p className="text-xs text-[var(--color-text-muted)] mt-1">手动添加资源会使用 manual-* 标识；补充为 http/https URL 后即可刷新。</p>
        </FormItem>
        <FormItem label="分组名称（可选）">
          <ProxyEditableSelect
            value={form.groupName}
            onChange={value => onFormChange(prev => ({ ...prev, groupName: value }))}
            options={groups.map(group => ({ value: group, label: group }))}
            placeholder="输入或选择分组，例如：香港、美国、机场A"
          />
        </FormItem>
        <FormItem label="名称前缀（可选）">
          <Input
            value={form.namePrefix}
            onChange={e => onFormChange(prev => ({ ...prev, namePrefix: e.target.value }))}
            placeholder="例如：HK、US、机场A"
          />
        </FormItem>
        <FormItem label="批量 DNS 配置（可选）">
          <Textarea
            value={form.dnsServers}
            onChange={e => onFormChange(prev => ({ ...prev, dnsServers: e.target.value }))}
            rows={5}
            placeholder={`dns:\n  enable: true\n  nameserver:\n    - 119.29.29.29\n    - 223.5.5.5`}
          />
        </FormItem>
        <ProxyProbePolicyFields
          label="节点检测路径"
          policy={form.nodeProbePolicy}
          candidates={probeCandidates}
          ipHealthResults={ipHealthResults}
          onChange={nodeProbePolicy => onFormChange(prev => ({ ...prev, nodeProbePolicy }))}
        />
        <div className="space-y-2 rounded-lg border border-[var(--color-border-default)] p-3">
          <div>
            <p className="text-sm font-medium text-[var(--color-text-primary)]">失效节点隔离区（{quarantineItems.length}）</p>
            <p className="mt-1 text-xs text-[var(--color-text-muted)]">订阅节点经维护检测确认为目标失效后先隔离，避免刷新后立即复活；可解除隔离或立即重试。</p>
          </div>
          {quarantineItems.length === 0 ? (
            <p className="rounded bg-[var(--color-bg-secondary)] px-3 py-2 text-xs text-[var(--color-text-muted)]">当前没有隔离节点</p>
          ) : (
            <div className="max-h-48 space-y-2 overflow-y-auto pr-1">
              {quarantineItems.map(item => {
                const key = `${item.sourceId}:${item.nodeKey}`
                return (
                  <div key={key} className="flex items-center justify-between gap-3 rounded bg-[var(--color-bg-secondary)] px-3 py-2">
                    <div className="min-w-0">
                      <p className="truncate text-xs text-[var(--color-text-primary)]" title={item.proxyName}>{item.proxyName || item.nodeKey}</p>
                      <p className="truncate text-[11px] text-[var(--color-text-muted)]" title={item.reason}>{item.reason || '连续目标失败'}</p>
                      <p className="text-[11px] text-[var(--color-text-muted)]">重试时间：{item.retryAfter ? new Date(item.retryAfter).toLocaleString() : '可立即重试'}</p>
                    </div>
                    <div className="flex shrink-0 gap-1">
                      <Button size="sm" variant="ghost" loading={quarantineActionKey === `${key}:recover`} onClick={() => onRecoverQuarantine(item)}>解除</Button>
                      <Button size="sm" variant="secondary" loading={quarantineActionKey === `${key}:retry`} onClick={() => onRetryQuarantine(item)}>重试</Button>
                    </div>
                  </div>
                )
              })}
            </div>
          )}
        </div>
        <ProxyProbePolicyFields
          label="订阅 URL 拉取路径"
          policy={form.sourceFetchPolicy}
          candidates={probeCandidates}
          ipHealthResults={ipHealthResults}
          onChange={sourceFetchPolicy => onFormChange(prev => ({ ...prev, sourceFetchPolicy }))}
        />
        <p className="text-xs text-[var(--color-text-muted)]">
          两条路径相互独立。保存后所有继承资源的节点立即使用新的检测路径；下次刷新订阅会使用 URL 拉取路径。
        </p>
      </div>
    </Modal>
  )
}
