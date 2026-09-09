import { useEffect, useMemo, useRef, useState } from 'react'
import { CheckCircle2, FolderOpen, Mail, RefreshCw, Save, Settings, X } from 'lucide-react'
import { Button, Checkbox, FormItem, Input, Switch, Textarea, toast } from '../../../../../shared/components'
import { RpaSelect as Select } from '../ui/RpaSelect'
import {
  chooseRpaDesignerExportDirectory,
  getRpaDesignerSettings,
  getRpaDesignerStorageSnapshot,
  saveRpaDesignerSettings,
  testRpaDesignerEmailService,
} from '../../../../../shared/backend/client'
import type { ProtoRpaDesignerSettings } from '../../../../../shared/ipc/rpaDesigner'
import { configToText, numberFromUnknown } from '../model/configValue'
import { errorToMessage } from '../model/errors'
import {
  dataExportOptions,
  downloadSaveModeOptions,
  importConflictModeOptions,
  screenshotSaveModeOptions,
  variableRestoreOptions,
} from '../model/options'
import { formatDesignerDateTime } from '../logs/runModel'
import { EmptyDashboardState, SettingLine } from '../ui/DesignerPrimitives'
import { SearchableSelect } from '../ui/SearchableSelect'
import type { WorkflowNodeConfig } from '../model/types'
import { EmailAccountPoolEditor } from './EmailAccountPoolEditor'
import type { DesignerSettingsForm } from './settingsModel'
import {
  cloudflareTempEmailPresetJson,
  defaultRunProfileOptionValue,
  designerSettingsDefaults,
  formatLemonMailConfig,
  isValidJSONText,
  lemonMailConfigTemplate,
  mergeEmailAccountPoolRuntimeUsage,
  normalizeDesignerSettingsForm,
  numberInputValue,
  parseLemonMailConfig,
} from './settingsModel'

export function SettingsPanel({
  workflowId,
  profileOptions,
  onSettingsChange,
}: {
  workflowId: string
  profileOptions: Array<{ value: string; label: string }>
  onSettingsChange: (settings: DesignerSettingsForm) => void
}) {
  const [record, setRecord] = useState<ProtoRpaDesignerSettings | null>(null)
  const [settings, setSettings] = useState<DesignerSettingsForm>(designerSettingsDefaults)
  const [loading, setLoading] = useState(false)
  const [saving, setSaving] = useState(false)

  const defaultProfileOptions = useMemo(() => [
    { value: '', label: '不指定默认实例' },
    ...profileOptions.filter(option => option.value && option.value !== defaultRunProfileOptionValue),
  ], [profileOptions])

  useEffect(() => {
    if (!workflowId) {
      setRecord(null)
      setSettings(designerSettingsDefaults)
      return
    }
    let cancelled = false
    async function loadSettings() {
      setLoading(true)
      try {
        const next = await getRpaDesignerSettings(workflowId)
        if (cancelled) return
        const normalized = normalizeDesignerSettingsForm(next.settings)
        setRecord(next)
        setSettings(normalized)
        onSettingsChange(normalized)
      } catch (error) {
        if (!cancelled) toast.error(errorToMessage(error, '加载 Designer 设置失败'))
      } finally {
        if (!cancelled) setLoading(false)
      }
    }
    void loadSettings()
    return () => {
      cancelled = true
    }
  }, [workflowId])

  function updateSetting<K extends keyof DesignerSettingsForm>(key: K, value: DesignerSettingsForm[K]) {
    setSettings(current => ({ ...current, [key]: value }))
  }

  async function chooseDownloadDirectory() {
    try {
      const result = await chooseRpaDesignerExportDirectory()
      if (!result.cancelled && result.path) {
        updateSetting('downloadDirectory', result.path)
      }
    } catch (error) {
      toast.error(errorToMessage(error, '选择下载保存目录失败'))
    }
  }

  async function saveSettings() {
    if (!workflowId) return
    if (settings.downloadSaveMode === 'user-directory' && !settings.downloadDirectory.trim()) {
      toast.error('请选择下载保存目录')
      return
    }
    setSaving(true)
    try {
      const saved = await saveRpaDesignerSettings(workflowId, settings)
      const normalized = normalizeDesignerSettingsForm(saved.settings)
      setRecord(saved)
      setSettings(normalized)
      onSettingsChange(normalized)
      toast.success('Designer 设置已保存')
    } catch (error) {
      toast.error(errorToMessage(error, '保存 Designer 设置失败'))
    } finally {
      setSaving(false)
    }
  }

  if (!workflowId) {
    return <EmptyDashboardState icon={<Settings className="h-5 w-5" />} title="请选择工作流" description="打开一个工作流后，可保存该流程的运行器和存储策略。" />
  }

  return (
    <div className="space-y-4">
      <div className="grid gap-3 md:grid-cols-4">
        <SettingLine label="Designer Runtime" value="lemon-rpa-designer-runtime" />
        <SettingLine label="Runner" value="Trace Browser CDP" />
        <SettingLine label="Workflow Schema" value="nodes / edges / block config" />
        <SettingLine label="更新时间" value={record?.updatedAt ? formatDesignerDateTime(record.updatedAt) : '未保存'} />
      </div>

      <div className="rounded-lg border border-[var(--color-border-muted)]">
        <div className="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--color-border-muted)] px-4 py-3">
          <div>
            <div className="text-sm font-semibold text-[var(--color-text-primary)]">运行器设置</div>
            <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">这些设置会影响当前工作流的 Designer 试运行。</div>
          </div>
          <Button size="sm" onClick={saveSettings} loading={saving || loading}>
            {saving || loading ? null : <Save className="h-3.5 w-3.5" />}
            保存设置
          </Button>
        </div>

        <div className="grid gap-4 p-4 lg:grid-cols-2">
          <FormItem label="默认运行实例">
            <SearchableSelect value={settings.defaultProfileId} onChange={value => updateSetting('defaultProfileId', value)} options={defaultProfileOptions} searchPlaceholder="搜索默认实例" />
          </FormItem>
          <FormItem label="运行超时（毫秒）">
            <Input type="number" min={5000} max={1800000} step={1000} value={String(settings.runnerTimeoutMs)} onChange={event => updateSetting('runnerTimeoutMs', numberInputValue(event.target.value, designerSettingsDefaults.runnerTimeoutMs))} />
          </FormItem>
          <FormItem label="变量恢复策略">
            <Select value={settings.variableRestoreMode} onChange={event => updateSetting('variableRestoreMode', event.target.value)} options={variableRestoreOptions} />
          </FormItem>
          <FormItem label="截图保存策略">
            <Select value={settings.screenshotSaveMode} onChange={event => updateSetting('screenshotSaveMode', event.target.value)} options={screenshotSaveModeOptions} />
          </FormItem>
          <FormItem label="下载保存策略">
            <Select value={settings.downloadSaveMode} onChange={event => updateSetting('downloadSaveMode', event.target.value)} options={downloadSaveModeOptions} />
          </FormItem>
          {settings.downloadSaveMode === 'user-directory' ? (
            <FormItem label="下载保存目录" hint="export-data 未指定导出文件夹时使用" className="lg:col-span-2">
              <div className="grid gap-2 md:grid-cols-[minmax(0,1fr)_116px_72px]">
                <Input
                  value={settings.downloadDirectory}
                  placeholder="请选择用于保存导出数据的文件夹"
                  onChange={event => updateSetting('downloadDirectory', event.target.value)}
                />
                <Button type="button" size="sm" variant="secondary" className="h-9" onClick={chooseDownloadDirectory}>
                  <FolderOpen className="h-3.5 w-3.5" />
                  选择文件夹
                </Button>
                <Button type="button" size="sm" variant="ghost" className="h-9" disabled={!settings.downloadDirectory} onClick={() => updateSetting('downloadDirectory', '')}>
                  <X className="h-3.5 w-3.5" />
                  清空
                </Button>
              </div>
            </FormItem>
          ) : null}
          <FormItem label="默认导出格式">
            <Select value={settings.exportFormat} onChange={event => updateSetting('exportFormat', event.target.value)} options={dataExportOptions} />
          </FormItem>
          <FormItem label="导入冲突策略">
            <Select value={settings.importConflictMode} onChange={event => updateSetting('importConflictMode', event.target.value)} options={importConflictModeOptions} />
          </FormItem>
          <FormItem label="日志保留数量">
            <Input type="number" min={1} max={500} step={1} value={String(settings.logRetention)} onChange={event => updateSetting('logRetention', numberInputValue(event.target.value, designerSettingsDefaults.logRetention))} />
          </FormItem>
          <FormItem label="存储版本保留数量">
            <Input type="number" min={1} max={200} step={1} value={String(settings.storageVersionRetention)} onChange={event => updateSetting('storageVersionRetention', numberInputValue(event.target.value, designerSettingsDefaults.storageVersionRetention))} />
          </FormItem>
        </div>
        <div className="grid gap-4 p-4 lg:grid-cols-2">
          <FormItem label="失败时由 AI 接管" hint="节点失败后由 AI 分析并尝试在页面上恢复；高风险节点只产出分析，不会自动执行">
            <div className="flex items-center gap-3">
              <Switch checked={settings.aiTakeoverOnFailure} onChange={checked => updateSetting('aiTakeoverOnFailure', checked)} ariaLabel="失败时由 AI 接管" />
              <span className="text-xs text-[var(--color-text-muted)]">{settings.aiTakeoverOnFailure ? '已开启' : '已关闭'}</span>
            </div>
          </FormItem>
          {settings.aiTakeoverOnFailure ? (
            <FormItem label="AI 接管最大步数" hint="单次接管最多执行的页面动作数（1-15）">
              <Input type="number" min={1} max={15} step={1} value={String(settings.aiTakeoverMaxSteps)} onChange={event => updateSetting('aiTakeoverMaxSteps', numberInputValue(event.target.value, designerSettingsDefaults.aiTakeoverMaxSteps))} />
            </FormItem>
          ) : null}
        </div>
      </div>

    </div>
  )
}

function EmailServiceConfigTester({ value }: { value: string }) {
  const [testing, setTesting] = useState(false)
  const [message, setMessage] = useState('')

  async function testService() {
    let parsed: Record<string, unknown>
    try {
      parsed = JSON.parse(value || '{}') as Record<string, unknown>
    } catch (_) {
      setMessage('JSON 格式不正确，无法测试')
      return
    }
    setTesting(true)
    setMessage('正在测试邮箱 API 服务...')
    try {
      const result = await testRpaDesignerEmailService(parsed)
      const emailText = result.email ? `，邮箱：${result.email}` : ''
      const sessionText = result.sessionId ? `，Session：${result.sessionId}` : ''
      setMessage(`${result.ok ? '测试通过' : '测试失败'}：${result.message || result.method}${emailText}${sessionText}`)
    } catch (error) {
      setMessage(errorToMessage(error, '测试邮箱 API 服务失败'))
    } finally {
      setTesting(false)
    }
  }

  return (
    <div className="mt-2 space-y-2">
      <Button type="button" size="sm" variant="secondary" onClick={() => void testService()} loading={testing}>
        {testing ? null : <CheckCircle2 className="h-3.5 w-3.5" />}
        测试邮箱 API 服务
      </Button>
      {message ? <div className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] px-3 py-2 text-xs text-[var(--color-text-muted)]">{message}</div> : null}
    </div>
  )
}

export function EmailNodeServiceSettings({
  provider,
  config,
  onUpdateConfig,
}: {
  provider: string
  config: WorkflowNodeConfig
  onUpdateConfig: (key: string, value: unknown) => void
}) {
  const isCloudflare = provider === 'cloudflare-temp'
  const configKey = isCloudflare ? 'cloudflareTempEmailJson' : 'emailApiJson'
  const defaultValue = isCloudflare ? designerSettingsDefaults.cloudflareTempEmailJson : '{}'
  const value = configToText(config[configKey]) || defaultValue

  return (
    <section className="rounded-lg border border-[var(--color-border-muted)] p-3">
      <div className="mb-2 flex flex-wrap items-start justify-between gap-2">
        <div>
          <div className="text-sm font-semibold text-[var(--color-text-primary)]">
            {isCloudflare ? 'Cloudflare Temp Email 服务配置' : '自定义邮箱 API 服务配置'}
          </div>
          <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">
            此配置跟随当前邮箱节点保存；生成邮箱和接收验证码的字段可以在上方按当前动作继续细化。
          </div>
        </div>
        <div className="flex flex-wrap gap-2">
          {isCloudflare ? (
            <Button type="button" size="sm" variant="secondary" onClick={() => onUpdateConfig(configKey, cloudflareTempEmailPresetJson)}>
              <Mail className="h-3.5 w-3.5" />
              套用预设
            </Button>
          ) : null}
          <Button type="button" size="sm" variant="ghost" onClick={() => onUpdateConfig(configKey, defaultValue)}>
            <RefreshCw className="h-3.5 w-3.5" />
            重置模板
          </Button>
        </div>
      </div>
      <Textarea
        rows={9}
        value={value}
        onChange={event => onUpdateConfig(configKey, event.target.value)}
        placeholder={isCloudflare ? cloudflareTempEmailPresetJson : '{\n  "createUrl": "",\n  "receiveUrl": ""\n}'}
      />
      <EmailServiceConfigTester value={value} />
    </section>
  )
}

export function EmailNodeAccountPoolSettings({
  workflowId,
  runtimeRefreshToken,
}: {
  workflowId: string
  runtimeRefreshToken?: string
}) {
  const [settings, setSettings] = useState<DesignerSettingsForm>(designerSettingsDefaults)
  const [loading, setLoading] = useState(false)
  const [saving, setSaving] = useState(false)
  const poolDirtyRef = useRef(false)

  useEffect(() => {
    if (!workflowId) {
      setSettings(designerSettingsDefaults)
      return
    }
    if (runtimeRefreshToken && poolDirtyRef.current) return
    let cancelled = false
    setLoading(true)
    void (async () => {
      try {
        const result = await getRpaDesignerSettings(workflowId)
        if (cancelled) return
        let next = normalizeDesignerSettingsForm(result.settings)
        try {
          const storage = await getRpaDesignerStorageSnapshot(workflowId)
          next = {
            ...next,
            emailAccountPoolJson: mergeEmailAccountPoolRuntimeUsage(next.emailAccountPoolJson, storage.storage),
          }
        } catch (_) {
          // 运行存储不存在时仍显示设置中的账号池。
        }
        if (!cancelled) {
          poolDirtyRef.current = false
          setSettings(next)
        }
      } catch (error) {
        if (!cancelled) toast.error(errorToMessage(error, '加载 Hotmail / Outlook 账号池失败'))
      } finally {
        if (!cancelled) setLoading(false)
      }
    })()
    return () => {
      cancelled = true
    }
  }, [workflowId, runtimeRefreshToken])

  async function savePool() {
    if (!workflowId || !isValidJSONText(settings.emailAccountPoolJson)) {
      toast.error('Hotmail / Outlook 账号池 JSON 格式不正确')
      return
    }
    setSaving(true)
    try {
      const result = await saveRpaDesignerSettings(workflowId, settings)
      poolDirtyRef.current = false
      setSettings(normalizeDesignerSettingsForm(result.settings))
      toast.success('Hotmail / Outlook 账号池已保存')
    } catch (error) {
      toast.error(errorToMessage(error, '保存 Hotmail / Outlook 账号池失败'))
    } finally {
      setSaving(false)
    }
  }

  return (
    <section className="rounded-lg border border-[var(--color-border-muted)] p-3">
      <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
        <div>
          <div className="text-sm font-semibold text-[var(--color-text-primary)]">Hotmail / Outlook 账号池</div>
          <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">当前工作流共用此账号池，可直接批量导入、分组和检测可用性。</div>
        </div>
        <Button type="button" size="sm" onClick={() => void savePool()} loading={saving || loading} disabled={!workflowId}>
          {saving || loading ? null : <Save className="h-3.5 w-3.5" />}
          保存账号池
        </Button>
      </div>
      {loading ? (
        <div className="rounded-md border border-dashed border-[var(--color-border-muted)] px-3 py-8 text-center text-xs text-[var(--color-text-muted)]">正在加载账号池...</div>
      ) : (
        <EmailAccountPoolEditor
          value={settings.emailAccountPoolJson}
          onChange={emailAccountPoolJson => {
            poolDirtyRef.current = true
            setSettings(current => ({ ...current, emailAccountPoolJson }))
          }}
        />
      )}
    </section>
  )
}

// Lemon Mail 节点级配置：服务地址、登录凭据、域名与生成规则都属于当前 Email 节点。
// 收码节点会自动继承同一 sessionKey 下前一个生成节点的私有服务配置。
export function EmailNodeLemonMailSettings({ config, onUpdateConfig }: {
  config: WorkflowNodeConfig
  onUpdateConfig: (key: string, value: unknown) => void
}) {
  const value = configToText(config.lemonMailJson) || lemonMailConfigTemplate
  const [message, setMessage] = useState('')
  const [testing, setTesting] = useState(false)
  const parsed = useMemo(() => parseLemonMailConfigSafe(value), [value])
  const availableDomains = Array.isArray(parsed.availableDomains) ? parsed.availableDomains.filter((item): item is string => typeof item === 'string') : []
  const selectedDomains = Array.isArray(parsed.domains) ? parsed.domains.filter((item): item is string => typeof item === 'string') : []

  function updateConfigField(key: string, fieldValue: unknown) {
    updateConfigFields({ [key]: fieldValue })
  }

  function updateConfigFields(fields: Record<string, unknown>) {
    const next = { ...parsed, ...fields }
    onUpdateConfig('lemonMailJson', JSON.stringify(next, null, 2))
  }

  async function testConnection() {
    const service: Record<string, unknown> = { ...parsed, provider: 'lemon-mail' }
    setTesting(true)
    setMessage('正在测试 Lemon Mail 联通并读取域名...')
    try {
      const result = await testRpaDesignerEmailService(service)
      const available = result.domains || []
      if (!result.ok) {
        setMessage(`测试失败：${result.message}`)
        return
      }
      if (available.length > 0) {
        const currentSelected = selectedDomains.filter(domain => available.includes(domain))
        const nextSelected = currentSelected.length > 0 ? currentSelected : available
        updateConfigFields({ availableDomains: available, domains: nextSelected, defaultDomain: nextSelected[0] })
        setMessage(`测试通过，已读取 ${available.length} 个域名；当前已选择 ${nextSelected.length} 个。`)
      } else {
        setMessage('测试通过，但服务端未返回域名列表。')
      }
    } catch (error) {
      setMessage(errorToMessage(error, '测试 Lemon Mail 联通失败'))
    } finally {
      setTesting(false)
    }
  }

  function toggleDomain(domain: string) {
    const next = selectedDomains.includes(domain) ? selectedDomains.filter(item => item !== domain) : [...selectedDomains, domain]
    if (next.length === 0) {
      toast.warning('至少选择一个可用域名')
      return
    }
    updateConfigFields({ domains: next, defaultDomain: selectedDomains.includes(String(parsed.defaultDomain || '')) ? parsed.defaultDomain : next[0] })
  }

  async function pasteConfig() {
    try {
      const text = await navigator.clipboard.readText()
      if (!text.trim()) return
      parseLemonMailConfig(text)
      onUpdateConfig('lemonMailJson', text.trim())
      toast.success('配置已粘贴')
    } catch (error) {
      toast.error(errorToMessage(error, '粘贴失败：请检查 JSON 或 # 注释'))
    }
  }

  return (
    <section className="rounded-lg border border-[var(--color-border-muted)] p-3">
      <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
        <div>
          <div className="text-sm font-semibold text-[var(--color-text-primary)]">Lemon Mail / Cloud Mail 服务来源</div>
          <div className="mt-0.5 text-xs text-[var(--color-text-muted)]">管理员和普通用户都填写自己的完整登录邮箱；邮箱只创建在当前登录账号下。</div>
        </div>
        <Button type="button" size="sm" variant="secondary" onClick={() => void testConnection()} loading={testing}>
          {testing ? null : <CheckCircle2 className="h-3.5 w-3.5" />}
          测试联通并读取域名
        </Button>
      </div>
      <div className="grid gap-3 md:grid-cols-3">
        <FormItem label="服务地址">
          <Input value={String(parsed.baseUrl || '')} onChange={event => updateConfigField('baseUrl', event.target.value)} placeholder="https://your-lemon-mail.example.com" />
        </FormItem>
        <FormItem label="登录邮箱">
          <Input value={String(parsed.loginEmail || '')} onChange={event => updateConfigField('loginEmail', event.target.value)} placeholder="user@example.com（必须是完整邮箱）" />
        </FormItem>
        <FormItem label="登录密码">
          <Input type="password" value={String(parsed.loginPassword || '')} onChange={event => updateConfigField('loginPassword', event.target.value)} placeholder="当前登录账号密码" />
        </FormItem>
      </div>
      {availableDomains.length > 0 ? (
        <div className="mt-2 rounded-md border border-[var(--color-border-muted)] p-2">
          <div className="mb-1 text-xs font-medium text-[var(--color-text-primary)]">已读取的可用域名（关闭并重新打开节点仍会保留）</div>
          <div className="flex flex-wrap gap-2">
            {availableDomains.map(domain => (
              <label key={domain} className="flex cursor-pointer items-center gap-1.5 text-xs text-[var(--color-text-secondary)]">
                <Checkbox checked={selectedDomains.includes(domain)} onChange={() => toggleDomain(domain)} />
                {domain}
                {String(parsed.defaultDomain || '') === domain ? <span className="text-[var(--color-accent)]">默认</span> : null}
              </label>
            ))}
          </div>
          <div className="mt-1 text-[10px] text-[var(--color-text-muted)]">domains 中的选中项用于生成；availableDomains 保存服务端完整列表。</div>
        </div>
      ) : (
        <div className="mt-2 rounded-md border border-dashed border-[var(--color-border-muted)] px-2 py-2 text-xs text-[var(--color-text-muted)]">尚未读取域名，请点击“测试联通并读取域名”。</div>
      )}
      <div className="mt-2 grid gap-3 md:grid-cols-3">
        <FormItem label="域名策略">
          <Select value={String(parsed.domainStrategy || 'random')} onChange={event => updateConfigField('domainStrategy', event.target.value)} options={[{ value: 'random', label: '随机域名' }, { value: 'round-robin', label: '轮换域名' }]} />
        </FormItem>
        <FormItem label="前缀模式">
          <Select value={String(parsed.localPartMode || 'prefix-random')} onChange={event => updateConfigField('localPartMode', event.target.value)} options={[{ value: 'prefix-random', label: '前缀 + 随机' }, { value: 'fixed', label: '固定前缀' }, { value: 'random', label: '仅随机' }]} />
        </FormItem>
        <div className="grid grid-cols-2 gap-2">
          <FormItem label="邮箱前缀">
            <Input value={String(parsed.localPartPrefix || 'trace')} onChange={event => updateConfigField('localPartPrefix', event.target.value)} />
          </FormItem>
          <FormItem label="随机长度">
            <Input type="number" min={1} max={32} value={String(numberFromUnknown(parsed.randomLength, 8))} onChange={event => updateConfigField('randomLength', numberInputValue(event.target.value, 8))} />
          </FormItem>
        </div>
      </div>
      <Textarea rows={12} value={value} onChange={event => onUpdateConfig('lemonMailJson', event.target.value)} spellCheck={false} />
      <div className="mt-2 flex flex-wrap items-center gap-2">
        <Button type="button" size="sm" variant="secondary" onClick={() => { void navigator.clipboard.writeText(value).then(() => toast.success('配置已复制')).catch(() => toast.error('复制失败，请手动复制文本框内容')) }}>复制 JSON</Button>
        <Button type="button" size="sm" variant="secondary" onClick={() => void pasteConfig()}>粘贴 JSON</Button>
        <Button type="button" size="sm" variant="ghost" onClick={() => { try { onUpdateConfig('lemonMailJson', formatLemonMailConfig(value)); toast.success('配置已格式化') } catch (error) { toast.error(errorToMessage(error, '格式化失败：请检查 JSON 或 # 注释')) } }}>格式化</Button>
      </div>
      <div className="mt-1 text-xs text-[var(--color-text-muted)]">支持 # 整行/行尾注释；字符串中的 #（URL、邮箱、密码）会保留。登录邮箱必须填写完整地址，例如 user@example.com，不能只填 admin。</div>
      {message ? <div className="mt-1 text-xs text-[var(--color-text-muted)]">{message}</div> : null}
    </section>
  )
}

function parseLemonMailConfigSafe(value: string): Record<string, unknown> {
  try { return parseLemonMailConfig(value) } catch { return {} }
}
