import { Button, FormItem, Input, Modal, Textarea } from '../../../../shared/components'
import { DIRECT_PROXY_PROTOCOL_OPTIONS } from '../../utils/directProxyImport'
import type { DirectImportForm } from '../../utils/directProxyImport'
import type { BrowserProxy, BrowserProxyProbePolicy, ProxyIPHealthResult } from '../../types'
import { ProxyProbePolicyFields } from './ProxyProbePolicyFields'
import { ProxySelect } from '../BrowserThemeControls'

type ProxyImportMode = 'clash' | 'direct'

interface ProxyImportModalProps {
  open: boolean
  mode: ProxyImportMode
  importUrl: string
  resolvedUrl: string
  importText: string
  dnsServers: string
  directForm: DirectImportForm
  directText: string
  fetching: boolean
  canParse: boolean
  probePolicy: BrowserProxyProbePolicy
  sourceFetchPolicy: BrowserProxyProbePolicy
  probeCandidates: BrowserProxy[]
  ipHealthResults: Record<string, ProxyIPHealthResult>
  onClose: () => void
  onParse: () => void
  onModeChange: (mode: ProxyImportMode) => void
  onImportUrlChange: (value: string) => void
  onResolvedUrlChange: (value: string) => void
  onFetchImportURL: () => void
  onImportTextChange: (value: string) => void
  onDnsServersChange: (value: string) => void
  onDirectTextChange: (value: string) => void
  onDirectFormChange: (updater: (prev: DirectImportForm) => DirectImportForm) => void
  onProbePolicyChange: (policy: BrowserProxyProbePolicy) => void
  onSourceFetchPolicyChange: (policy: BrowserProxyProbePolicy) => void
}

export function ProxyImportModal({
  open,
  mode,
  importUrl,
  resolvedUrl,
  importText,
  dnsServers,
  directForm,
  directText,
  fetching,
  canParse,
  probePolicy,
  sourceFetchPolicy,
  probeCandidates,
  ipHealthResults,
  onClose,
  onParse,
  onModeChange,
  onImportUrlChange,
  onResolvedUrlChange,
  onFetchImportURL,
  onImportTextChange,
  onDnsServersChange,
  onDirectTextChange,
  onDirectFormChange,
  onProbePolicyChange,
  onSourceFetchPolicyChange,
}: ProxyImportModalProps) {
  return (
    <Modal open={open} onClose={onClose} closeOnOverlayClick={false} title="订阅与代理导入 · 输入资源" width="680px"
      footer={
        <>
          <Button variant="secondary" onClick={onClose} disabled={fetching}>关闭</Button>
          <Button onClick={onParse} disabled={fetching || !canParse}>解析并选择节点</Button>
        </>
      }>
      <div className="space-y-4">
        <div className="grid grid-cols-2 gap-2">
          <Button
            variant={mode === 'clash' ? undefined : 'secondary'}
            onClick={() => onModeChange('clash')}
          >
            <span className="flex flex-col items-center leading-tight">
              <span>订阅 / YAML</span>
              <span className="text-[11px] opacity-80">Clash、Base64、分享链接</span>
            </span>
          </Button>
          <Button
            variant={mode === 'direct' ? undefined : 'secondary'}
            onClick={() => onModeChange('direct')}
          >
            HTTP / HTTPS / SOCKS5
          </Button>
        </div>
        <p className="text-sm text-[var(--color-text-muted)]">
          {mode === 'clash'
            ? '支持管理 Clash 订阅 URL、直接粘贴 YAML，也支持 v2rayN Base64 订阅/分享链接；AnyTLS 等 sing-box 节点会自动桥接'
            : '支持批量粘贴 HTTP / HTTPS / SOCKS5 代理，也可以用表单补充单条带认证代理'}
        </p>
        <div className="rounded-lg border border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] px-3 py-2 text-xs leading-5 text-[var(--color-text-muted)]">
          这里只输入一次订阅或代理内容。解析后可反复筛选不同节点，并分别设置资源名称、分组和名称前缀；每次保存都会生成一条独立的订阅管理记录。
        </div>
        <ProxyProbePolicyFields policy={probePolicy} candidates={probeCandidates} ipHealthResults={ipHealthResults} onChange={onProbePolicyChange} />
        {mode === 'clash' && (
          <ProxyProbePolicyFields label="订阅 URL 拉取路径" policy={sourceFetchPolicy} candidates={probeCandidates} ipHealthResults={ipHealthResults} onChange={onSourceFetchPolicyChange} />
        )}
        {mode === 'clash' && (
          <>
            <FormItem label="订阅 URL（可选）">
              <div className="flex gap-2">
                <Input
                  value={importUrl}
                  onChange={e => {
                    const next = e.target.value
                    onImportUrlChange(next)
                    if (resolvedUrl.trim() && next.trim() !== resolvedUrl.trim()) {
                      onResolvedUrlChange('')
                    }
                  }}
                  placeholder="https://example.com/clash/subscription"
                  className="flex-1"
                />
                <Button
                  variant="secondary"
                  onClick={onFetchImportURL}
                  loading={fetching}
                  disabled={!importUrl.trim()}
                >
                  从 URL 获取
                </Button>
              </div>
              {resolvedUrl.trim() && (
                <p className="text-xs text-[var(--color-success)] mt-1 break-all">
                  已绑定订阅：{resolvedUrl}
                </p>
              )}
              <p className="text-xs text-[var(--color-text-muted)] mt-1">获取成功后会自动回填可解析文本，并尝试自动填充 DNS 与建议分组；自动刷新时间请在列表顶部统一配置</p>
            </FormItem>
            <Textarea
              value={importText}
              onChange={e => onImportTextChange(e.target.value)}
              rows={12}
              placeholder={`proxies:\n  - name: hysteria2-node\n    type: hysteria2\n    server: example.com\n    port: 443\n    password: your-password\n    sni: example.com\n\n或粘贴 Base64 订阅 / vless:// / vmess:// / trojan:// / hysteria2:// / hy2:// / anytls:// 节点`}
            />
          </>
        )}
        {mode === 'direct' && (
          <div className="space-y-4">
            <FormItem label="批量代理（可选）">
              <Textarea
                value={directText}
                onChange={e => onDirectTextChange(e.target.value)}
                rows={8}
                placeholder={`192.0.2.1:8080:username:password\nusername:password@192.0.2.1:8080\n192.0.2.1:8080@username:password\nusername:password:192.0.2.1:8080\nsocks5://username:password@127.0.0.1:1080 本地SOCKS5`}
              />
              <p className="text-xs text-[var(--color-text-muted)] mt-1">每行一个代理，自动识别地址:端口前后或两侧的账号、密码，支持冒号、@、空格或制表符分隔；账号在前、密码在后，行尾可加名称。未写协议时使用下方选择的协议；无法判断时请用单条表单</p>
            </FormItem>
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <FormItem label="单条协议">
                <ProxySelect
                  options={[...DIRECT_PROXY_PROTOCOL_OPTIONS]}
                  value={directForm.protocol}
                  onChange={value => onDirectFormChange(prev => ({ ...prev, protocol: value as DirectImportForm['protocol'] }))}
                />
              </FormItem>
              <FormItem label="单条名称（可选）">
                <Input
                  value={directForm.proxyName}
                  onChange={e => onDirectFormChange(prev => ({ ...prev, proxyName: e.target.value }))}
                  placeholder="例如：香港节点"
                />
              </FormItem>
              <FormItem label="单条地址">
                <Input
                  value={directForm.server}
                  onChange={e => onDirectFormChange(prev => ({ ...prev, server: e.target.value }))}
                  placeholder="例如：127.0.0.1 或 hk.example.com"
                />
              </FormItem>
              <FormItem label="单条端口">
                <Input
                  type="text"
                  inputMode="numeric"
                  pattern="[0-9]*"
                  value={directForm.port}
                  onChange={e => onDirectFormChange(prev => ({ ...prev, port: e.target.value.replace(/\D/g, '') }))}
                  placeholder="例如：1080"
                />
              </FormItem>
              <FormItem label="账号（可选）">
                <Input
                  value={directForm.username}
                  onChange={e => onDirectFormChange(prev => ({ ...prev, username: e.target.value }))}
                  placeholder="留空则不使用认证"
                />
              </FormItem>
              <FormItem label="密码（可选）">
                <Input
                  type="password"
                  value={directForm.password}
                  onChange={e => onDirectFormChange(prev => ({ ...prev, password: e.target.value }))}
                  placeholder="留空则不使用密码"
                />
              </FormItem>
            </div>
          </div>
        )}
        {mode === 'clash' && (
          <FormItem label="批量 DNS 配置（可选）">
            <Textarea value={dnsServers} onChange={e => onDnsServersChange(e.target.value)} rows={5}
              placeholder={`dns:\n  enable: true\n  nameserver:\n    - 119.29.29.29\n    - 223.5.5.5`} />
            <p className="text-xs text-[var(--color-text-muted)] mt-1">留空则不配置 DNS，填写后将应用到本次导入的所有代理</p>
          </FormItem>
        )}
      </div>
    </Modal>
  )
}
