import { useEffect, useRef, useState } from 'react'
import {
  ArrowLeft,
  Bot,
  CheckCircle2,
  ExternalLink,
  KeyRound,
  PlugZap,
  RefreshCw,
  Save,
  Search,
  ShieldAlert,
  Trash2,
  X,
} from 'lucide-react'
import { Alert, Badge, Button, Card, FormItem, Input, Switch } from '../../shared/components'
import type {
  RpaAssistantCapabilityResult,
  RpaAssistantDiscoveryResult,
  RpaAssistantEndpointSet,
  RpaAssistantKeyMode,
  RpaAssistantKeyState,
  RpaAssistantProtocol,
  RpaAssistantProviderMetadataInput,
  RpaAssistantProviderOperationEvent,
  RpaAssistantProviderSnapshot,
} from '../../shared/ipc/rpaAssistant'
import {
  aiProviderApi,
  normalizeAIProviderFailure,
  type AIProviderApi,
  type AIProviderFailure,
} from './aiProviderApi'

type ProviderDraft = Omit<RpaAssistantProviderMetadataInput, 'expectedRevision' | 'retentionDisableConfirmed'>
type OperationKind = 'discovery' | 'capability_test'

const EMPTY_ENDPOINTS: RpaAssistantEndpointSet = {
  modelsUrl: '',
  responsesUrl: '',
  chatCompletionsUrl: '',
  messagesUrl: '',
}

const EMPTY_DRAFT: ProviderDraft = {
  serviceUrl: '',
  protocol: 'automatic',
  model: '',
  endpoints: EMPTY_ENDPOINTS,
  screenshotPolicy: 'ask',
  conversationRetentionEnabled: false,
  conversationRetentionDays: 0,
}

const PROTOCOL_OPTIONS: Array<{ value: RpaAssistantProtocol; label: string }> = [
  { value: 'automatic', label: '自动' },
  { value: 'responses', label: 'Responses' },
  { value: 'chat_completions', label: 'Chat Completions' },
  { value: 'anthropic_messages', label: 'Anthropic Messages' },
]

const SECRET_STATE_COPY: Record<RpaAssistantKeyState, { label: string; detail: string; variant: 'default' | 'success' | 'warning' | 'error' }> = {
  unconfigured: { label: '未配置', detail: '尚未保存 API Key。', variant: 'default' },
  available: { label: '系统凭据可用', detail: 'API Key 已存入操作系统凭据存储。', variant: 'success' },
  locked: { label: '系统凭据已锁定', detail: '操作系统凭据存储当前不可访问。', variant: 'warning' },
  denied: { label: '系统凭据访问被拒绝', detail: '应用没有读取操作系统凭据的权限。', variant: 'error' },
  unavailable: { label: '系统凭据不可用', detail: '当前系统没有可用的凭据存储服务。', variant: 'warning' },
  memory_only: { label: '仅存内存', detail: 'API Key 将在应用退出后清除。', variant: 'warning' },
  key_missing_after_restart: { label: '重启后密钥缺失', detail: '配置仍在，但保存的 API Key 已不存在。', variant: 'error' },
}

export function AIProviderSettingsSection({
  api = aiProviderApi,
  returnRoute,
}: {
  api?: AIProviderApi
  returnRoute?: string | null
}) {
  const [snapshot, setSnapshot] = useState<RpaAssistantProviderSnapshot | null>(null)
  const [draft, setDraft] = useState<ProviderDraft>(EMPTY_DRAFT)
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [keySaving, setKeySaving] = useState(false)
  const [keyDeleting, setKeyDeleting] = useState(false)
  const [historyClearing, setHistoryClearing] = useState(false)
  const [downgradePurging, setDowngradePurging] = useState(false)
  const [maintenanceResult, setMaintenanceResult] = useState('')
	const [retentionDisableConfirmed, setRetentionDisableConfirmed] = useState(false)
  const [keyText, setKeyText] = useState('')
  const [keyMode, setKeyMode] = useState<RpaAssistantKeyMode>('persistent')
  const [manualEndpoints, setManualEndpoints] = useState(false)
  const [models, setModels] = useState<string[]>([])
  const [modelCacheUpdatedAt, setModelCacheUpdatedAt] = useState<Date | null>(null)
  const [apiRoot, setApiRoot] = useState('')
  const [discovery, setDiscovery] = useState<RpaAssistantDiscoveryResult | null>(null)
  const [capability, setCapability] = useState<RpaAssistantCapabilityResult | null>(null)
  const [capabilityUpdatedAt, setCapabilityUpdatedAt] = useState<Date | null>(null)
  const [failure, setFailure] = useState<AIProviderFailure | null>(null)
  const [activeOperation, setActiveOperation] = useState<{ kind: OperationKind; requestId: string; canceling: boolean } | null>(null)
  const operationUnsubscribeRef = useRef<(() => void) | null>(null)
  const failureOperationRef = useRef<OperationKind | null>(null)
  const keyInputRef = useRef<HTMLInputElement | null>(null)
  const safeReturnRoute = normalizeDesignerReturnRoute(returnRoute)

  useEffect(() => {
    let disposed = false
    setLoading(true)
    api.getSettings()
      .then(next => {
        if (disposed) return
        acceptMetadataSnapshot(next)
      })
      .catch(error => {
        if (!disposed) setFailure(normalizeAIProviderFailure(error, '无法加载 AI 服务设置。'))
      })
      .finally(() => {
        if (!disposed) setLoading(false)
      })

    return () => {
      disposed = true
      operationUnsubscribeRef.current?.()
      operationUnsubscribeRef.current = null
    }
  }, [api])

  function acceptMetadataSnapshot(next: RpaAssistantProviderSnapshot) {
    setSnapshot(next)
    setDraft(snapshotToDraft(next))
    setCapability(next.capability)
	setRetentionDisableConfirmed(false)
    setFailure(null)
  }

  function acceptKeySnapshot(next: RpaAssistantProviderSnapshot) {
    setSnapshot(next)
    setCapability(next.capability)
    setFailure(null)
  }

  function updateDraft<K extends keyof ProviderDraft>(key: K, value: ProviderDraft[K]) {
    setDraft(current => ({ ...current, [key]: value }))
  }

  function updateEndpoint(key: keyof RpaAssistantEndpointSet, value: string) {
    setDraft(current => ({ ...current, endpoints: { ...current.endpoints, [key]: value } }))
  }

  function focusKeyInput(mode?: RpaAssistantKeyMode) {
    if (mode) setKeyMode(mode)
    window.setTimeout(() => keyInputRef.current?.focus(), 0)
  }

  async function reloadSecretState() {
    failureOperationRef.current = null
    setFailure(null)
    try {
      const next = await api.getSettings()
      acceptKeySnapshot(next)
    } catch (error) {
      setFailure(normalizeAIProviderFailure(error, '无法刷新系统凭据状态。'))
    }
  }

  async function saveMetadata() {
    if (!snapshot) return
    failureOperationRef.current = null
    setSaving(true)
    setFailure(null)
    try {
		const next = await api.saveMetadata({ expectedRevision: snapshot.revision, ...normalizeDraft(draft), retentionDisableConfirmed })
      acceptMetadataSnapshot(next)
    } catch (error) {
      setFailure(normalizeAIProviderFailure(error, '无法保存 AI 服务设置。'))
    } finally {
      setSaving(false)
    }
  }

  async function replaceKey() {
    if (!snapshot || !keyText.trim()) return
    failureOperationRef.current = null
    setKeySaving(true)
    setFailure(null)
    try {
      const next = await api.replaceKey(snapshot.revision, keyText, keyMode)
      acceptKeySnapshot(next)
    } catch (error) {
      setFailure(normalizeAIProviderFailure(error, '无法保存 API Key。'))
    } finally {
      setKeyText('')
      setKeySaving(false)
    }
  }

  async function deleteKey() {
    if (!snapshot || !window.confirm('确定移除当前 API Key 吗？')) return
    failureOperationRef.current = null
    setKeyDeleting(true)
    setFailure(null)
    try {
      const next = await api.deleteKey(snapshot.revision)
      acceptKeySnapshot(next)
    } catch (error) {
      setFailure(normalizeAIProviderFailure(error, '无法移除 API Key。'))
    } finally {
      setKeyText('')
      setKeyDeleting(false)
    }
  }

  async function clearAssistantHistory() {
    if (!window.confirm('确定清除本机助手会话吗？修复次数与 RPA 运行历史不会清除。')) return
    setHistoryClearing(true)
    setFailure(null)
    setMaintenanceResult('')
    try {
      const result = await api.clearSessions()
      setMaintenanceResult(`已清除 ${result.deletedSessions} 个助手会话`)
    } catch (error) {
      setFailure(normalizeAIProviderFailure(error, '无法清除助手会话。'))
    } finally {
      setHistoryClearing(false)
    }
  }

  async function purgeForDowngrade() {
    const confirmation = window.prompt('输入 PURGE AI PRIVATE DATA FOR DOWNGRADE 以清除 AI 私有数据并允许降级。')
    if (confirmation !== 'PURGE AI PRIVATE DATA FOR DOWNGRADE') return
    setDowngradePurging(true)
    setFailure(null)
    setMaintenanceResult('')
    try {
      const result = await api.purgeForDowngrade(confirmation)
      setMaintenanceResult(result.downgradeAllowed ? 'AI 私有数据已擦除，可继续降级' : 'AI 私有数据擦除未完成')
    } catch (error) {
      setFailure(normalizeAIProviderFailure(error, 'AI 私有数据擦除未完成，降级已阻止。'))
    } finally {
      setDowngradePurging(false)
    }
  }

  function subscribeToOperation(kind: OperationKind, requestId: string) {
    operationUnsubscribeRef.current?.()
    operationUnsubscribeRef.current = api.onOperation(requestId, event => handleOperationEvent(kind, requestId, event))
  }

  function handleOperationEvent(kind: OperationKind, requestId: string, event: RpaAssistantProviderOperationEvent) {
    if (event.discovery) applyDiscoveryResult(event.discovery)
    if (event.capability) {
      setCapability(event.capability)
      if (isTerminalEvent(event)) setCapabilityUpdatedAt(new Date())
    }
    if (event.error) {
      failureOperationRef.current = kind
      setFailure(event.error)
    }
    if (event.eventType === 'cancelled') {
      setFailure({ code: 'cancelled', message: `操作已取消${event.cancelledStage ? `：${event.cancelledStage}` : '。'}`, retriable: false })
    }
    if (!isTerminalEvent(event)) return

    operationUnsubscribeRef.current?.()
    operationUnsubscribeRef.current = null
    setActiveOperation(current => current?.requestId === requestId ? null : current)
    if (kind === 'capability_test' && event.eventType === 'completed') {
      void refreshAfterCapabilityTest()
    }
  }

  function applyDiscoveryResult(result: RpaAssistantDiscoveryResult) {
    setDiscovery(result)
    setApiRoot(result.apiRoot)
    setModels(uniqueModels(result.models.map(model => model.id)))
    setModelCacheUpdatedAt(new Date())
    setDraft(current => ({
      ...current,
      serviceUrl: result.serviceUrl || current.serviceUrl,
      endpoints: { ...result.endpoints },
      model: result.selectedModel || current.model,
    }))
  }

  async function refreshAfterCapabilityTest() {
    try {
      const next = await api.getSettings()
      acceptMetadataSnapshot(next)
    } catch (error) {
      setFailure(normalizeAIProviderFailure(error, '连接测试完成，但无法刷新设置版本。'))
    }
  }

  async function startDiscovery() {
    const serviceUrl = draft.serviceUrl.trim()
    if (!serviceUrl) {
      setFailure({ code: 'invalid_service_url', message: '请输入 AI 服务地址。', retriable: false })
      return
    }
    const requestId = createRequestId('discovery')
    failureOperationRef.current = 'discovery'
    setFailure(null)
    setDiscovery(null)
    setActiveOperation({ kind: 'discovery', requestId, canceling: false })
    subscribeToOperation('discovery', requestId)
    try {
      await api.startDiscovery({
        requestId,
        serviceUrl,
        currentModel: draft.model.trim(),
        manualModel: draft.model.trim(),
        endpointOverrides: manualEndpoints ? normalizeEndpoints(draft.endpoints) : undefined,
      })
    } catch (error) {
      operationUnsubscribeRef.current?.()
      operationUnsubscribeRef.current = null
      setActiveOperation(null)
      setFailure(normalizeAIProviderFailure(error, '无法启动模型发现。'))
    }
  }

  async function startCapabilityTest() {
    if (!snapshot) return
    const requestId = createRequestId('capability')
    failureOperationRef.current = 'capability_test'
    setFailure(null)
    setCapability(null)
    setActiveOperation({ kind: 'capability_test', requestId, canceling: false })
    subscribeToOperation('capability_test', requestId)
    try {
      await api.startCapabilityTest(snapshot.revision, 'json_schema', requestId)
    } catch (error) {
      operationUnsubscribeRef.current?.()
      operationUnsubscribeRef.current = null
      setActiveOperation(null)
      setFailure(normalizeAIProviderFailure(error, '无法启动连接测试。'))
    }
  }

  async function cancelOperation() {
    if (!activeOperation) return
    setActiveOperation(current => current ? { ...current, canceling: true } : null)
    try {
      const accepted = activeOperation.kind === 'discovery'
        ? await api.cancelDiscovery(activeOperation.requestId)
        : await api.cancelCapabilityTest(activeOperation.requestId)
      if (!accepted) {
        setFailure({ code: 'cancel_not_accepted', message: '操作已结束，取消请求未生效。', retriable: false })
        setActiveOperation(null)
      }
    } catch (error) {
      setFailure(normalizeAIProviderFailure(error, '无法取消当前操作。'))
      setActiveOperation(current => current ? { ...current, canceling: false } : null)
    }
  }

  function retryFailure() {
    const operation = failureOperationRef.current
    setFailure(null)
    if (operation === 'discovery') {
      void startDiscovery()
    } else if (operation === 'capability_test') {
      void startCapabilityTest()
    } else {
      void reloadSecretState()
    }
  }

  const hasMetadataChanges = snapshot ? !draftsEqual(draft, snapshotToDraft(snapshot)) : false
  const busy = saving || keySaving || keyDeleting || historyClearing || downgradePurging || activeOperation !== null
  const secretCopy = SECRET_STATE_COPY[snapshot?.keyState || 'unconfigured']
  const showSecretRecovery = snapshot?.keyState === 'locked'
    || snapshot?.keyState === 'denied'
    || snapshot?.keyState === 'unavailable'
    || snapshot?.keyState === 'key_missing_after_restart'

  if (loading) {
    return (
      <Card title="AI 助手" subtitle="服务、模型、隐私与会话" contentClassName="min-h-28" collapsible>
        <div role="status" className="flex items-center justify-center gap-2 py-6 text-sm text-[var(--color-text-muted)]">
          <RefreshCw className="h-4 w-4 animate-spin" />
          正在加载 AI 服务设置
        </div>
      </Card>
    )
  }

  return (
    <Card
      title="AI 助手"
      subtitle="服务、模型、隐私与会话"
      overflow="visible"
      collapsible
      actions={safeReturnRoute ? (
        <a href={safeReturnRoute} className="inline-flex h-8 items-center gap-1.5 rounded-lg px-2.5 text-xs font-medium text-[var(--color-text-secondary)] hover:bg-[var(--color-bg-muted)]">
          <ArrowLeft className="h-3.5 w-3.5" />
          返回设计器
        </a>
      ) : undefined}
    >
      <div className="space-y-5">
        {failure ? (
          <Alert
            type="error"
            title={failure.code}
            message={
              <div className="flex flex-wrap items-center justify-between gap-2">
                <span>{failure.message}</span>
                {failure.retriable ? <Button variant="ghost" size="sm" onClick={retryFailure}>重试</Button> : null}
              </div>
            }
          />
        ) : null}

        <section aria-labelledby="ai-provider-connection" className="space-y-4">
          <div className="flex items-center gap-2">
            <Bot className="h-4 w-4 text-[var(--color-accent)]" />
            <h4 id="ai-provider-connection" className="text-sm font-semibold text-[var(--color-text-primary)]">服务连接</h4>
          </div>

          <div className="grid grid-cols-1 gap-4 lg:grid-cols-[minmax(0,1.5fr)_minmax(260px,1fr)]">
            <FormItem label="服务地址" required>
              <div className="flex gap-2">
                <Input
                  aria-label="服务地址"
                  value={draft.serviceUrl}
                  disabled={busy}
                  placeholder="https://api.example.com/v1"
                  onChange={event => {
                    const serviceUrl = event.target.value
                    setDraft(current => ({
                      ...current,
                      serviceUrl,
                      endpoints: manualEndpoints ? current.endpoints : { ...EMPTY_ENDPOINTS },
                    }))
                    if (!manualEndpoints) setApiRoot('')
                  }}
                />
                <Button variant="secondary" size="sm" className="h-9 shrink-0" onClick={startDiscovery} loading={activeOperation?.kind === 'discovery'} disabled={busy && activeOperation?.kind !== 'discovery'}>
                  {!activeOperation || activeOperation.kind !== 'discovery' ? <Search className="h-4 w-4" /> : null}
                  获取模型
                </Button>
              </div>
            </FormItem>

            <FormItem label="协议">
              <div role="radiogroup" aria-label="协议" className="grid min-h-9 grid-cols-2 overflow-hidden rounded-lg border border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] p-0.5 sm:grid-cols-4">
                {PROTOCOL_OPTIONS.map(option => (
                  <button
                    key={option.value}
                    type="button"
                    role="radio"
                    aria-checked={draft.protocol === option.value}
                    disabled={busy}
                    className={`min-w-0 rounded-md px-2 py-1 text-xs font-medium leading-4 transition-colors ${draft.protocol === option.value ? 'bg-[var(--color-bg-surface)] text-[var(--color-text-primary)] shadow-sm' : 'text-[var(--color-text-muted)] hover:text-[var(--color-text-secondary)]'}`}
                    onClick={() => updateDraft('protocol', option.value)}
                  >
                    <span className="block whitespace-normal">{option.label}</span>
                  </button>
                ))}
              </div>
            </FormItem>
          </div>

          <div className="grid grid-cols-1 gap-4 lg:grid-cols-[minmax(0,1fr)_auto] lg:items-end">
            <FormItem label="模型" hint="可搜索或手动输入">
              <Input
                aria-label="模型"
                list="ai-provider-models"
                value={draft.model}
                disabled={busy}
                placeholder="选择或输入模型 ID"
                onChange={event => updateDraft('model', event.target.value)}
              />
              <datalist id="ai-provider-models">
                {models.map(model => <option key={model} value={model} />)}
              </datalist>
              <div className="mt-1 flex min-h-5 flex-wrap items-center gap-2 text-xs text-[var(--color-text-muted)]">
                {models.length > 0 ? <span>{models.length} 个模型</span> : <span>未获取模型列表</span>}
                {modelCacheUpdatedAt ? <span>缓存时间 {formatTime(modelCacheUpdatedAt)}</span> : null}
              </div>
            </FormItem>
            <Button
              variant="secondary"
              size="sm"
              className="lg:mb-6"
              onClick={startCapabilityTest}
              loading={activeOperation?.kind === 'capability_test'}
              disabled={busy || hasMetadataChanges || !draft.serviceUrl.trim() || !draft.model.trim()}
              title={hasMetadataChanges ? '保存设置后测试连接' : '测试当前已保存配置'}
            >
              {!activeOperation || activeOperation.kind !== 'capability_test' ? <PlugZap className="h-4 w-4" /> : null}
              测试连接
            </Button>
          </div>

          <div className="space-y-3 border-l-2 border-[var(--color-border-muted)] pl-4">
            <div className="flex flex-wrap items-center justify-between gap-3">
              <div>
                <p className="text-sm font-medium text-[var(--color-text-secondary)]">解析端点</p>
                {apiRoot ? <p className="mt-0.5 break-all font-mono text-xs text-[var(--color-text-muted)]">API Root: {apiRoot}</p> : null}
              </div>
              <div className="flex items-center gap-2 text-xs text-[var(--color-text-secondary)]">
                <span>手动覆盖</span>
                <Switch ariaLabel="手动覆盖端点" checked={manualEndpoints} disabled={busy} onChange={setManualEndpoints} />
              </div>
            </div>
            <div className="grid grid-cols-1 gap-3 xl:grid-cols-4">
              <EndpointInput label="Models" value={draft.endpoints.modelsUrl} disabled={!manualEndpoints || busy} onChange={value => updateEndpoint('modelsUrl', value)} />
              <EndpointInput label="Responses" value={draft.endpoints.responsesUrl} disabled={!manualEndpoints || busy} onChange={value => updateEndpoint('responsesUrl', value)} />
              <EndpointInput label="Chat Completions" value={draft.endpoints.chatCompletionsUrl} disabled={!manualEndpoints || busy} onChange={value => updateEndpoint('chatCompletionsUrl', value)} />
              <EndpointInput label="Anthropic Messages" value={draft.endpoints.messagesUrl} disabled={!manualEndpoints || busy} onChange={value => updateEndpoint('messagesUrl', value)} />
            </div>
          </div>

          {activeOperation ? (
            <div role="status" className="flex flex-wrap items-center justify-between gap-3 rounded-md border border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] px-3 py-2">
              <span className="text-xs text-[var(--color-text-secondary)]">
                {activeOperation.kind === 'discovery' ? '正在获取模型与解析端点' : '正在测试结构化连接'}
              </span>
              <Button variant="ghost" size="sm" onClick={cancelOperation} loading={activeOperation.canceling}>
                {!activeOperation.canceling ? <X className="h-3.5 w-3.5" /> : null}
                取消
              </Button>
            </div>
          ) : null}

          {discovery?.warning ? <Alert type="warning" message={discovery.warning} /> : null}
          {discovery?.attempts.length ? <DiscoveryAttempts result={discovery} /> : null}
          {capability ? <CapabilityAttempts result={capability} updatedAt={capabilityUpdatedAt} /> : null}
        </section>

        <div className="h-px bg-[var(--color-border-muted)]" />

        <section aria-labelledby="ai-provider-key" className="space-y-4">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div className="flex items-center gap-2">
              <KeyRound className="h-4 w-4 text-[var(--color-accent)]" />
              <h4 id="ai-provider-key" className="text-sm font-semibold text-[var(--color-text-primary)]">API Key</h4>
            </div>
            <Badge variant={secretCopy.variant} dot>{secretCopy.label}</Badge>
          </div>

          <div className="rounded-md border border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] px-3 py-3">
            <div className="flex flex-wrap items-start justify-between gap-3">
              <div className="min-w-0">
                <p className="text-sm text-[var(--color-text-secondary)]">{secretCopy.detail}</p>
                {snapshot?.keyMask ? <p className="mt-1 font-mono text-xs text-[var(--color-text-muted)]" aria-label="已保存密钥掩码">{snapshot.keyMask}</p> : null}
              </div>
              <div className="flex flex-wrap gap-2">
                {showSecretRecovery ? (
                  <Button variant="ghost" size="sm" onClick={reloadSecretState}>
                    <RefreshCw className="h-3.5 w-3.5" />
                    重试
                  </Button>
                ) : null}
                {showSecretRecovery ? (
                  <Button variant="ghost" size="sm" onClick={() => void api.openSecretStoreHelp().catch(error => setFailure(normalizeAIProviderFailure(error, '无法打开系统凭据帮助。')))}>
                    <ExternalLink className="h-3.5 w-3.5" />
                    系统凭据帮助
                  </Button>
                ) : null}
                <Button variant="ghost" size="sm" onClick={() => focusKeyInput()}>
                  <KeyRound className="h-3.5 w-3.5" />
                  重新输入
                </Button>
                {snapshot?.keyState !== 'memory_only' ? (
                  <Button variant="ghost" size="sm" onClick={() => focusKeyInput('memory_only')}>仅存内存</Button>
                ) : null}
                {snapshot && (snapshot.keyState !== 'unconfigured' || snapshot.keyCleanupPending) ? (
                  <Button variant="ghost" size="sm" className="text-[var(--color-error)]" onClick={deleteKey} loading={keyDeleting}>
                    {!keyDeleting ? <Trash2 className="h-3.5 w-3.5" /> : null}
                    移除
                  </Button>
                ) : null}
              </div>
            </div>
            {snapshot?.keyCleanupPending ? (
              <div className="mt-3 flex items-center gap-2 text-xs text-[var(--color-warning)]">
                <ShieldAlert className="h-3.5 w-3.5" />
                系统凭据清理待重试
              </div>
            ) : null}
          </div>

          <div className="grid grid-cols-1 gap-3 lg:grid-cols-[minmax(0,1fr)_240px_auto] lg:items-end">
            <FormItem label="新 API Key">
              <Input
                ref={keyInputRef}
                aria-label="新 API Key"
                type="password"
                autoComplete="new-password"
                value={keyText}
                disabled={keySaving || keyDeleting}
                placeholder="输入后显式保存或替换"
                onChange={event => setKeyText(event.target.value)}
                onKeyDown={event => {
                  if (event.key === 'Enter') void replaceKey()
                }}
              />
            </FormItem>
            <FormItem label="保存位置">
              <div role="radiogroup" aria-label="密钥保存位置" className="grid h-9 grid-cols-2 overflow-hidden rounded-lg border border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] p-0.5">
                {(['persistent', 'memory_only'] as const).map(mode => (
                  <button
                    key={mode}
                    type="button"
                    role="radio"
                    aria-checked={keyMode === mode}
                    disabled={keySaving || keyDeleting}
                    className={`rounded-md px-2 text-xs font-medium transition-colors ${keyMode === mode ? 'bg-[var(--color-bg-surface)] text-[var(--color-text-primary)] shadow-sm' : 'text-[var(--color-text-muted)]'}`}
                    onClick={() => setKeyMode(mode)}
                  >
                    {mode === 'persistent' ? '系统凭据' : '仅存内存'}
                  </button>
                ))}
              </div>
            </FormItem>
            <Button size="sm" className="h-9" onClick={replaceKey} loading={keySaving} disabled={!keyText.trim() || keyDeleting}>
              {!keySaving ? <KeyRound className="h-4 w-4" /> : null}
              {snapshot?.keyState === 'unconfigured' ? '保存密钥' : '替换密钥'}
            </Button>
          </div>
        </section>

        <div className="h-px bg-[var(--color-border-muted)]" />

        <section aria-labelledby="ai-provider-policy" className="space-y-4">
          <h4 id="ai-provider-policy" className="text-sm font-semibold text-[var(--color-text-primary)]">隐私与会话</h4>
          <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
            <div className="flex items-center justify-between gap-4">
              <div>
                <p className="text-sm font-medium text-[var(--color-text-secondary)]">截图授权</p>
                <p className="mt-0.5 text-xs text-[var(--color-text-muted)]">调用前询问、自动授权或始终禁用</p>
              </div>
              <div role="radiogroup" aria-label="截图授权" className="grid h-9 w-64 grid-cols-3 rounded-lg border border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] p-0.5">
                {(['ask', 'always', 'never'] as const).map(policy => (
                  <button
                    key={policy}
                    type="button"
                    role="radio"
                    aria-checked={draft.screenshotPolicy === policy}
                    disabled={busy}
                    className={`rounded-md px-2 text-xs font-medium ${draft.screenshotPolicy === policy ? 'bg-[var(--color-bg-surface)] text-[var(--color-text-primary)] shadow-sm' : 'text-[var(--color-text-muted)]'}`}
                    onClick={() => updateDraft('screenshotPolicy', policy)}
                  >
                    {policy === 'ask' ? '每次询问' : policy === 'always' ? '始终允许' : '从不允许'}
                  </button>
                ))}
              </div>
            </div>
            <div className="flex items-center justify-between gap-4">
              <div>
                <p className="text-sm font-medium text-[var(--color-text-secondary)]">保留助手会话</p>
                <p className="mt-0.5 text-xs text-[var(--color-text-muted)]">本机私有存储策略</p>
              </div>
              <div className="flex items-center gap-3">
                {draft.conversationRetentionEnabled ? (
                  <Input
                    aria-label="会话保留天数"
                    type="number"
                    min={1}
                    max={3650}
                    className="w-24"
                    value={draft.conversationRetentionDays || 1}
                    disabled={busy}
                    onChange={event => updateDraft('conversationRetentionDays', clampDays(event.target.value))}
                  />
                ) : null}
                <Switch
                  ariaLabel="保留助手会话"
                  checked={draft.conversationRetentionEnabled}
                  disabled={busy}
                  onChange={enabled => {
                    if (!enabled && draft.conversationRetentionEnabled && !window.confirm('关闭会话保留会先安全清除本机助手会话。是否继续？')) return
					setRetentionDisableConfirmed(!enabled && draft.conversationRetentionEnabled)
                    setDraft(current => ({ ...current, conversationRetentionEnabled: enabled, conversationRetentionDays: enabled ? Math.max(1, current.conversationRetentionDays) : 0 }))
                  }}
                />
              </div>
            </div>
          </div>
          <div className="flex flex-wrap items-center justify-between gap-3 border-t border-[var(--color-border-muted)] pt-3">
            <div className="text-xs text-[var(--color-text-muted)]">{maintenanceResult || '助手历史独立于 RPA 运行历史与修复次数'}</div>
            <div className="flex flex-wrap gap-2"><Button variant="secondary" size="sm" onClick={clearAssistantHistory} loading={historyClearing}><Trash2 className="h-3.5 w-3.5" />清除助手历史</Button><Button variant="danger" size="sm" onClick={purgeForDowngrade} loading={downgradePurging}><ShieldAlert className="h-3.5 w-3.5" />降级前清除 AI 数据</Button></div>
          </div>
        </section>

        <div className="flex flex-wrap items-center justify-between gap-3 border-t border-[var(--color-border-muted)] pt-4">
          <p className="text-xs text-[var(--color-text-muted)]">版本 {snapshot?.revision ?? 0} · AI 设置独立保存</p>
          <Button onClick={saveMetadata} loading={saving} disabled={!snapshot || !hasMetadataChanges || busy}>
            {!saving ? <Save className="h-4 w-4" /> : null}
            保存 AI 设置
          </Button>
        </div>
      </div>
    </Card>
  )
}

function EndpointInput({ label, value, disabled, onChange }: { label: string; value: string; disabled: boolean; onChange: (value: string) => void }) {
  return (
    <FormItem label={label}>
      <Input aria-label={`${label} 端点`} className="font-mono text-xs" value={value} disabled={disabled} placeholder="未解析" onChange={event => onChange(event.target.value)} />
    </FormItem>
  )
}

function DiscoveryAttempts({ result }: { result: RpaAssistantDiscoveryResult }) {
  return (
    <div className="space-y-2">
      <div className="flex items-center justify-between gap-3">
        <p className="text-xs font-medium text-[var(--color-text-secondary)]">发现请求序列</p>
        {result.partial ? <Badge variant="warning" size="sm">部分结果</Badge> : <Badge variant="success" size="sm">已完成</Badge>}
      </div>
      <div className="overflow-hidden rounded-md border border-[var(--color-border-muted)]">
        {result.attempts.map((attempt, index) => (
          <div key={`${attempt.kind}-${attempt.url}-${index}`} className="grid grid-cols-[28px_minmax(0,1fr)_auto] items-center gap-2 border-b border-[var(--color-border-muted)] px-2.5 py-2 text-xs last:border-b-0">
            <span className="text-[var(--color-text-muted)]">{index + 1}</span>
            <div className="min-w-0">
              <p className="truncate font-mono text-[var(--color-text-secondary)]" title={attempt.url}>{attempt.url}</p>
              <p className="text-[var(--color-text-muted)]">{attempt.kind}{attempt.redirectedTo ? ` → ${attempt.redirectedTo}` : ''}</p>
            </div>
            <Badge size="sm" variant={attempt.errorCode ? 'error' : attempt.statusCode >= 200 && attempt.statusCode < 400 ? 'success' : 'warning'}>
              {attempt.errorCode || attempt.statusCode || '无响应'}
            </Badge>
          </div>
        ))}
      </div>
    </div>
  )
}

function CapabilityAttempts({ result, updatedAt }: { result: RpaAssistantCapabilityResult; updatedAt: Date | null }) {
  return (
    <div className="space-y-2">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <p className="text-xs font-medium text-[var(--color-text-secondary)]">连接测试尝试</p>
        <div className="flex items-center gap-2">
          {updatedAt ? <span className="text-xs text-[var(--color-text-muted)]">{formatTime(updatedAt)}</span> : null}
          <Badge size="sm" variant={result.supported ? 'success' : 'warning'}>
            {result.supported ? '支持结构化输出' : '不支持结构化输出'}
          </Badge>
        </div>
      </div>
      <div className="space-y-1.5">
        {result.attempts.map((attempt, index) => (
          <div key={`${attempt.protocol}-${attempt.endpoint}-${index}`} className="flex min-w-0 items-center gap-2 rounded-md bg-[var(--color-bg-secondary)] px-2.5 py-2 text-xs">
            {attempt.supported ? <CheckCircle2 className="h-3.5 w-3.5 shrink-0 text-[var(--color-success)]" /> : <ShieldAlert className="h-3.5 w-3.5 shrink-0 text-[var(--color-warning)]" />}
            <span className="shrink-0 font-medium text-[var(--color-text-secondary)]">{attempt.protocol}</span>
            <span className="min-w-0 flex-1 truncate font-mono text-[var(--color-text-muted)]" title={attempt.endpoint}>{attempt.endpoint}</span>
            <span className="shrink-0 text-[var(--color-text-muted)]">{attempt.errorCode || attempt.providerCode || attempt.statusCode || 'OK'}</span>
          </div>
        ))}
      </div>
    </div>
  )
}

function snapshotToDraft(snapshot: RpaAssistantProviderSnapshot): ProviderDraft {
  return {
    serviceUrl: snapshot.serviceUrl,
    protocol: snapshot.protocol,
    model: snapshot.model,
    endpoints: { ...snapshot.endpoints },
    screenshotPolicy: snapshot.screenshotPolicy === 'always' || snapshot.screenshotPolicy === 'never' ? snapshot.screenshotPolicy : 'ask',
    conversationRetentionEnabled: snapshot.conversationRetentionEnabled,
    conversationRetentionDays: snapshot.conversationRetentionEnabled ? Math.max(1, snapshot.conversationRetentionDays) : 0,
  }
}

function normalizeDraft(draft: ProviderDraft): ProviderDraft {
  return {
    ...draft,
    serviceUrl: draft.serviceUrl.trim(),
    model: draft.model.trim(),
    endpoints: normalizeEndpoints(draft.endpoints),
    conversationRetentionDays: draft.conversationRetentionEnabled ? Math.max(1, Math.min(3650, draft.conversationRetentionDays || 1)) : 0,
  }
}

function normalizeEndpoints(endpoints: RpaAssistantEndpointSet): RpaAssistantEndpointSet {
  return {
    modelsUrl: endpoints.modelsUrl.trim(),
    responsesUrl: endpoints.responsesUrl.trim(),
    chatCompletionsUrl: endpoints.chatCompletionsUrl.trim(),
    messagesUrl: endpoints.messagesUrl.trim(),
  }
}

function draftsEqual(left: ProviderDraft, right: ProviderDraft): boolean {
  return JSON.stringify(normalizeDraft(left)) === JSON.stringify(normalizeDraft(right))
}

function uniqueModels(models: string[]): string[] {
  return [...new Set(models.map(model => model.trim()).filter(Boolean))]
}

function isTerminalEvent(event: RpaAssistantProviderOperationEvent): boolean {
  return event.eventType === 'completed' || event.eventType === 'failed' || event.eventType === 'cancelled'
}

function createRequestId(kind: string): string {
  return globalThis.crypto?.randomUUID?.() || `ai-${kind}-${Date.now().toString(36)}-${Math.random().toString(36).slice(2)}`
}

function clampDays(value: string): number {
  return Math.max(1, Math.min(3650, Number.parseInt(value, 10) || 1))
}

function formatTime(value: Date): string {
  return value.toLocaleString('zh-CN', { hour12: false })
}

export function normalizeDesignerReturnRoute(route?: string | null): string {
  if (!route || !route.startsWith('/') || route.startsWith('//')) return ''
  try {
    const parsed = new URL(route, 'https://trace.local')
    if (parsed.origin !== 'https://trace.local' || (parsed.pathname !== '/browser/rpa/designer' && !parsed.pathname.startsWith('/browser/rpa/designer/'))) return ''
    return `${parsed.pathname}${parsed.search}${parsed.hash}`
  } catch {
    return ''
  }
}
