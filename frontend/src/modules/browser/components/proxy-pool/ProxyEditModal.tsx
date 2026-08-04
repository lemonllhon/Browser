import { Button, FormItem, Input, Modal, Switch, Textarea } from '../../../../shared/components'
import { DIRECT_PROXY_PROTOCOL_OPTIONS } from '../../utils/directProxyImport'
import type { DirectProxyProtocol } from '../../utils/directProxyImport'
import type { BrowserProxy, BrowserProxyProbePolicy, ProxyIPHealthResult } from '../../types'
import { ProxyProbePolicyFields } from './ProxyProbePolicyFields'
import { ProxyEditableSelect, ProxySelect } from '../BrowserThemeControls'

export interface ProxyEditForm {
  proxyName: string
  proxyConfig: string
  dnsServers: string
  groupName: string
  proxyType: DirectProxyProtocol
  proxyServer: string
  proxyPort: string
  proxyUsername: string
  proxyPassword: string
  probePolicy: BrowserProxyProbePolicy
  allowAutoProbeFront: boolean
}

interface ProxyEditModalProps {
  open: boolean
  form: ProxyEditForm
  groups: string[]
  probeCandidates: BrowserProxy[]
  ipHealthResults: Record<string, ProxyIPHealthResult>
  isLocalProxy: boolean
  saving: boolean
  onClose: () => void
  onSave: () => void
  onFormChange: (updater: (prev: ProxyEditForm) => ProxyEditForm) => void
}

export function ProxyEditModal({
  open,
  form,
  groups,
  probeCandidates,
  ipHealthResults,
  isLocalProxy,
  saving,
  onClose,
  onSave,
  onFormChange,
}: ProxyEditModalProps) {
  return (
    <Modal
      open={open}
      onClose={onClose}
      title="编辑代理"
      width="500px"
      footer={
        <>
          <Button variant="secondary" onClick={onClose}>取消</Button>
          <Button onClick={onSave} loading={saving}>保存</Button>
        </>
      }
    >
      <div className="space-y-4">
        <FormItem label="代理名称" required>
          <Input
            value={form.proxyName}
            readOnly={isLocalProxy}
            aria-readonly={isLocalProxy}
            title={isLocalProxy ? '应用代理名称固定，不可编辑' : undefined}
            onChange={e => onFormChange(prev => ({ ...prev, proxyName: e.target.value }))}
            placeholder="例如：香港节点"
          />
        </FormItem>
        <FormItem label="分组名称（可选）">
          <ProxyEditableSelect
            value={form.groupName}
            onChange={value => onFormChange(prev => ({ ...prev, groupName: value }))}
            options={groups.map(group => ({ value: group, label: group }))}
            placeholder="输入或选择分组，例如：香港、美国"
          />
        </FormItem>
        {isLocalProxy ? (
          <div className="rounded-lg border border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] p-3 space-y-3">
            <p className="text-sm font-medium text-[var(--color-text-primary)]">应用代理配置</p>
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <FormItem label="代理类型" required>
                <ProxySelect
                  value={form.proxyType}
                  onChange={value => onFormChange(prev => ({ ...prev, proxyType: value as DirectProxyProtocol }))}
                  options={[...DIRECT_PROXY_PROTOCOL_OPTIONS]}
                />
              </FormItem>
              <FormItem label="端口" required>
                <Input
                  type="text"
                  inputMode="numeric"
                  pattern="[0-9]*"
                  value={form.proxyPort}
                  onChange={e => onFormChange(prev => ({ ...prev, proxyPort: e.target.value.replace(/\D/g, '') }))}
                  placeholder="7890"
                />
              </FormItem>
              <FormItem className="sm:col-span-2" label="服务器（域名或 IP）" required>
                <Input
                  value={form.proxyServer}
                  onChange={e => onFormChange(prev => ({ ...prev, proxyServer: e.target.value }))}
                  placeholder="127.0.0.1 或 proxy.example.com"
                />
              </FormItem>
              <FormItem label="用户名（可选）">
                <Input
                  value={form.proxyUsername}
                  autoComplete="username"
                  onChange={e => onFormChange(prev => ({ ...prev, proxyUsername: e.target.value }))}
                />
              </FormItem>
              <FormItem label="密码（可选）">
                <Input
                  type="password"
                  value={form.proxyPassword}
                  autoComplete="current-password"
                  onChange={e => onFormChange(prev => ({ ...prev, proxyPassword: e.target.value }))}
                />
              </FormItem>
            </div>
            <p className="text-xs text-[var(--color-text-muted)]">支持本机代理或外网代理；账号和密码会按代理 URL 规则编码保存。</p>
          </div>
        ) : (
          <FormItem label="代理配置">
            <Textarea
              value={form.proxyConfig}
              onChange={e => onFormChange(prev => ({ ...prev, proxyConfig: e.target.value }))}
              rows={10}
              placeholder="支持 Clash YAML、http://、https://、socks5:// 代理配置"
            />
          </FormItem>
        )}
        <FormItem label="DNS 服务器（可选）">
          <Textarea
            value={form.dnsServers}
            onChange={e => onFormChange(prev => ({ ...prev, dnsServers: e.target.value }))}
            rows={6}
            placeholder={`dns:\n  enable: true\n  nameserver:\n    - 119.29.29.29\n    - 223.5.5.5`}
          />
          <p className="text-xs text-[var(--color-text-muted)] mt-1">支持 Clash dns: YAML 格式，主要用于 Clash / 桥接代理；直连 HTTP/SOCKS5 通常不会使用这里的 DNS 配置</p>
        </FormItem>
        {isLocalProxy ? (
          <p className="rounded-lg border border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] p-3 text-xs text-[var(--color-text-muted)]">
            应用本地代理固定直接检测，且不能作为自动前置。
          </p>
        ) : (
          <>
            <ProxyProbePolicyFields
              policy={form.probePolicy}
              candidates={probeCandidates.filter(item => item.proxyId !== '__local__')}
              ipHealthResults={ipHealthResults}
              allowInherit
              onChange={probePolicy => onFormChange(prev => ({ ...prev, probePolicy }))}
            />
            <div className="flex items-center justify-between rounded-lg border border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] p-3">
              <div>
                <p className="text-sm font-medium text-[var(--color-text-primary)]">允许作为自动前置</p>
                <p className="mt-1 text-xs text-[var(--color-text-muted)]">仅直接可用且健康的节点会进入自动前置候选池。</p>
              </div>
              <Switch
                checked={form.allowAutoProbeFront}
                onChange={allowAutoProbeFront => onFormChange(prev => ({ ...prev, allowAutoProbeFront }))}
                ariaLabel="允许作为自动前置"
              />
            </div>
          </>
        )}
      </div>
    </Modal>
  )
}
