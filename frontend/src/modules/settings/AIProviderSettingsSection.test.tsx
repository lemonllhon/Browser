import { act, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import type {
  RpaAssistantCapabilityResult,
  RpaAssistantDiscoveryInput,
  RpaAssistantDiscoveryResult,
  RpaAssistantKeyState,
  RpaAssistantProviderMetadataInput,
  RpaAssistantProviderOperationEvent,
  RpaAssistantProviderSnapshot,
} from '../../shared/ipc/rpaAssistant'
import { AIProviderSettingsSection, normalizeDesignerReturnRoute } from './AIProviderSettingsSection'
import type { AIProviderApi } from './aiProviderApi'

describe('AIProviderSettingsSection', () => {
  it('shows loading state before rendering backend-owned settings', async () => {
    const pending = deferred<RpaAssistantProviderSnapshot>()
    const api = createFakeApi()
    api.getSettings.mockImplementationOnce(() => pending.promise)

    render(<AIProviderSettingsSection api={api} />)
    expect(screen.getByRole('status')).toHaveTextContent('正在加载 AI 服务设置')

    await act(async () => pending.resolve(providerSnapshot()))
    expect(await screen.findByLabelText('服务地址')).toHaveValue('https://provider.example/v1')
    expect(screen.getByLabelText('已保存密钥掩码')).toHaveTextContent('********')
  })

  it.each([
    ['unconfigured', '未配置'],
    ['available', '系统凭据可用'],
    ['locked', '系统凭据已锁定'],
    ['denied', '系统凭据访问被拒绝'],
    ['unavailable', '系统凭据不可用'],
    ['memory_only', '仅存内存'],
    ['key_missing_after_restart', '重启后密钥缺失'],
  ] satisfies Array<[RpaAssistantKeyState, string]>)('renders %s secret recovery state without an unlock command', async (keyState, label) => {
    const api = createFakeApi(providerSnapshot({ keyState, keyMask: keyState === 'unconfigured' ? '' : '********' }))
    render(<AIProviderSettingsSection api={api} />)

    expect((await screen.findAllByText(label)).length).toBeGreaterThan(0)
    expect(screen.getByRole('button', { name: '重新输入' })).toBeInTheDocument()
    expect(screen.queryByText(/unlock|解锁/i)).not.toBeInTheDocument()

    if (keyState === 'locked' || keyState === 'denied' || keyState === 'unavailable' || keyState === 'key_missing_after_restart') {
      expect(screen.getByRole('button', { name: '重试' })).toBeInTheDocument()
      expect(screen.getByRole('button', { name: '系统凭据帮助' })).toBeInTheDocument()
    }
    if (keyState !== 'unconfigured') expect(screen.getByRole('button', { name: '移除' })).toBeInTheDocument()
  })

  it.each([
    'https://provider.example',
    'https://provider.example/v1',
    'https://provider.example/v1/responses',
    'http://127.0.0.1:11434/openai/v1/chat/completions',
  ])('submits URL variant %s to backend normalization', async serviceUrl => {
    const user = userEvent.setup()
    const api = createFakeApi()
    render(<AIProviderSettingsSection api={api} />)

    const input = await screen.findByLabelText('服务地址')
    await user.clear(input)
    await user.type(input, serviceUrl)
    await user.click(screen.getByRole('button', { name: '获取模型' }))

    expect(api.startDiscovery).toHaveBeenCalledWith(expect.objectContaining({ serviceUrl }))
  })

  it('applies normalized endpoints, models, warning, request sequence, and cache timestamp', async () => {
    const user = userEvent.setup()
    const api = createFakeApi()
    render(<AIProviderSettingsSection api={api} />)

    await screen.findByLabelText('服务地址')
    await user.click(screen.getByRole('button', { name: '获取模型' }))
    const requestId = api.startDiscovery.mock.calls[0][0].requestId as string

    act(() => api.emit(requestId, operationEvent({
      requestId,
      eventType: 'completed',
      operationKind: 'discovery',
      discovery: discoveryResult(),
    })))

    expect(screen.getByLabelText('服务地址')).toHaveValue('https://provider.example/openai/v1')
    expect(screen.getByLabelText('Models 端点')).toHaveValue('https://provider.example/openai/v1/models')
    expect(screen.getByLabelText('Responses 端点')).toHaveValue('https://provider.example/openai/v1/responses')
    expect(screen.getByLabelText('Anthropic Messages 端点')).toHaveValue('https://provider.example/openai/v1/messages')
    expect(screen.getByText('API Root: https://provider.example/openai/v1')).toBeInTheDocument()
    expect(screen.getByText('HTTPS is recommended.')).toBeInTheDocument()
    expect(screen.getByText('发现请求序列')).toBeInTheDocument()
    expect(screen.getByText('2 个模型')).toBeInTheDocument()
    expect(screen.getByText(/缓存时间/)).toBeInTheDocument()
    expect(screen.getByLabelText('模型')).toHaveValue('model-a')
  })

  it('sends explicit endpoint overrides during discovery', async () => {
    const user = userEvent.setup()
    const api = createFakeApi()
    render(<AIProviderSettingsSection api={api} />)

    await screen.findByLabelText('服务地址')
    await user.click(screen.getByRole('switch', { name: '手动覆盖端点' }))
    const responses = screen.getByLabelText('Responses 端点')
    await user.clear(responses)
    await user.type(responses, 'https://provider.example/custom/responses')
    await user.click(screen.getByRole('button', { name: '获取模型' }))

    expect(api.startDiscovery).toHaveBeenCalledWith(expect.objectContaining({
      endpointOverrides: expect.objectContaining({ responsesUrl: 'https://provider.example/custom/responses' }),
    }))
  })

  it('saves a manually entered model without replacing the key', async () => {
    const user = userEvent.setup()
    const api = createFakeApi()
    render(<AIProviderSettingsSection api={api} />)

    const model = await screen.findByLabelText('模型')
    await user.clear(model)
    await user.type(model, 'private-model-preview')
    await user.click(screen.getByRole('button', { name: '保存 AI 设置' }))

    expect(api.saveMetadata).toHaveBeenCalledWith(expect.objectContaining({ model: 'private-model-preview' }))
    expect(api.replaceKey).not.toHaveBeenCalled()
    expect(api.deleteKey).not.toHaveBeenCalled()
  })

  it('saves the Anthropic Messages protocol', async () => {
    const user = userEvent.setup()
    const api = createFakeApi()
    render(<AIProviderSettingsSection api={api} />)

    await user.click(await screen.findByRole('radio', { name: 'Anthropic Messages' }))
    await user.click(screen.getByRole('button', { name: '保存 AI 设置' }))

    expect(api.saveMetadata).toHaveBeenCalledWith(expect.objectContaining({ protocol: 'anthropic_messages' }))
  })

  it('renders and saves the always-allow screenshot policy', async () => {
	const user = userEvent.setup()
	const api = createFakeApi()
	render(<AIProviderSettingsSection api={api} />)

	await user.click(await screen.findByRole('radio', { name: '始终允许' }))
	await user.click(screen.getByRole('button', { name: '保存 AI 设置' }))
	expect(api.saveMetadata).toHaveBeenCalledWith(expect.objectContaining({ screenshotPolicy: 'always' }))
  })

  it('tests the saved protocol and renders every capability attempt', async () => {
    const user = userEvent.setup()
    const api = createFakeApi()
    render(<AIProviderSettingsSection api={api} />)

    await screen.findByLabelText('服务地址')
    await user.click(screen.getByRole('radio', { name: 'Chat Completions' }))
    await user.click(screen.getByRole('button', { name: '保存 AI 设置' }))
    await user.click(screen.getByRole('button', { name: '测试连接' }))

    expect(api.startCapabilityTest).toHaveBeenCalledWith(8, 'json_schema', expect.any(String))
    const requestId = api.startCapabilityTest.mock.calls[0][2]
    act(() => api.emit(requestId, operationEvent({
      requestId,
      eventType: 'completed',
      operationKind: 'capability_test',
      capability: capabilityResult(),
    })))

    expect(screen.getByText('连接测试尝试')).toBeInTheDocument()
    expect(screen.getByText('responses')).toBeInTheDocument()
    expect(screen.getByText('chat_completions')).toBeInTheDocument()
    expect(screen.getByText('支持结构化输出')).toBeInTheDocument()
  })

  it('cancels active discovery and reports the terminal cancellation stage', async () => {
    const user = userEvent.setup()
    const api = createFakeApi()
    render(<AIProviderSettingsSection api={api} />)

    await screen.findByLabelText('服务地址')
    await user.click(screen.getByRole('button', { name: '获取模型' }))
    const requestId = api.startDiscovery.mock.calls[0][0].requestId as string
    await user.click(screen.getByRole('button', { name: '取消' }))
    expect(api.cancelDiscovery).toHaveBeenCalledWith(requestId)

    act(() => api.emit(requestId, operationEvent({
      requestId,
      eventType: 'cancelled',
      operationKind: 'discovery',
      cancelledStage: 'models',
    })))
    expect(screen.getByText('操作已取消：models')).toBeInTheDocument()
  })

  it('renders stable typed provider failures', async () => {
    const user = userEvent.setup()
    const api = createFakeApi()
    render(<AIProviderSettingsSection api={api} />)

    await screen.findByLabelText('服务地址')
    await user.click(screen.getByRole('button', { name: '获取模型' }))
    const requestId = api.startDiscovery.mock.calls[0][0].requestId as string
    act(() => api.emit(requestId, operationEvent({
      requestId,
      eventType: 'failed',
      operationKind: 'discovery',
      error: { schemaVersion: 1, code: 'provider_timeout', message: 'Provider operation timed out.', retriable: true },
    })))

    expect(screen.getByText('provider_timeout')).toBeInTheDocument()
    expect(screen.getByText('Provider operation timed out.')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '重试' })).toBeInTheDocument()
  })

  it('keeps key replacement separate and clears transient input after settlement', async () => {
    const user = userEvent.setup()
    const pending = deferred<RpaAssistantProviderSnapshot>()
    const api = createFakeApi()
    api.replaceKey.mockImplementationOnce(() => pending.promise)
    render(<AIProviderSettingsSection api={api} />)

    const keyInput = await screen.findByLabelText('新 API Key')
    await user.type(keyInput, 'transient-secret-canary')
    await user.click(screen.getByRole('button', { name: '替换密钥' }))
    expect(keyInput).toHaveValue('transient-secret-canary')
    expect(api.saveMetadata).not.toHaveBeenCalled()
    expect(api.replaceKey).toHaveBeenCalledWith(7, 'transient-secret-canary', 'persistent')

    await act(async () => pending.resolve(providerSnapshot({ revision: 8, keyState: 'available' })))
    await waitFor(() => expect(keyInput).toHaveValue(''))
    expect(screen.queryByDisplayValue('transient-secret-canary')).not.toBeInTheDocument()
  })

  it('deletes keys only through an explicit confirmed command and clears transient input', async () => {
    const user = userEvent.setup()
    const api = createFakeApi()
    vi.spyOn(window, 'confirm').mockReturnValue(true)
    render(<AIProviderSettingsSection api={api} />)

    const keyInput = await screen.findByLabelText('新 API Key')
    await user.type(keyInput, 'discard-me')
    await user.click(screen.getByRole('button', { name: '移除' }))

    expect(window.confirm).toHaveBeenCalled()
    expect(api.deleteKey).toHaveBeenCalledWith(7)
    await waitFor(() => expect(keyInput).toHaveValue(''))
  })

  it('uses a validated Designer return route and never writes localStorage', async () => {
    const user = userEvent.setup()
    const storageWrite = vi.spyOn(Storage.prototype, 'setItem')
    const api = createFakeApi()
    render(<AIProviderSettingsSection api={api} returnRoute="/browser/rpa/designer/workflow-1?tab=settings" />)

    const returnLink = await screen.findByRole('link', { name: '返回设计器' })
    expect(returnLink).toHaveAttribute('href', '/browser/rpa/designer/workflow-1?tab=settings')
    await user.click(screen.getByRole('radio', { name: '从不允许' }))
    await user.click(screen.getByRole('button', { name: '保存 AI 设置' }))
    expect(storageWrite).not.toHaveBeenCalled()
  })

  it('rejects external and non-Designer return routes', () => {
    expect(normalizeDesignerReturnRoute('//example.com/browser/rpa/designer')).toBe('')
    expect(normalizeDesignerReturnRoute('/settings')).toBe('')
    expect(normalizeDesignerReturnRoute('/browser/rpa/designer/abc?tab=settings')).toBe('/browser/rpa/designer/abc?tab=settings')
  })

  it('confirmation-gates retention disable, clear, and downgrade purge', async () => {
    const user = userEvent.setup()
    const api = createFakeApi(providerSnapshot({ conversationRetentionEnabled: true, conversationRetentionDays: 30 }))
    const confirm = vi.spyOn(window, 'confirm').mockReturnValue(true)
    vi.spyOn(window, 'prompt').mockReturnValue('PURGE AI PRIVATE DATA FOR DOWNGRADE')
    render(<AIProviderSettingsSection api={api} />)
    await screen.findByLabelText('服务地址')
    await user.click(screen.getByRole('switch', { name: '保留助手会话' }))
    expect(confirm).toHaveBeenCalled()
	await user.click(screen.getByRole('button', { name: '保存 AI 设置' }))
	expect(api.saveMetadata).toHaveBeenCalledWith(expect.objectContaining({ conversationRetentionEnabled: false, retentionDisableConfirmed: true }))
    await user.click(screen.getByRole('button', { name: '清除助手历史' }))
    expect(api.clearSessions).toHaveBeenCalled()
    await user.click(screen.getByRole('button', { name: '降级前清除 AI 数据' }))
    expect(api.purgeForDowngrade).toHaveBeenCalledWith('PURGE AI PRIVATE DATA FOR DOWNGRADE')
  })
})

function createFakeApi(initial = providerSnapshot()) {
  let current = initial
  const listeners = new Map<string, (event: RpaAssistantProviderOperationEvent) => void>()
  const api = {
    getSettings: vi.fn(async () => current),
    saveMetadata: vi.fn(async (input: RpaAssistantProviderMetadataInput) => {
      current = {
        ...current,
        revision: current.revision + 1,
        serviceUrl: input.serviceUrl,
        protocol: input.protocol,
        model: input.model,
        endpoints: { ...input.endpoints },
        screenshotPolicy: input.screenshotPolicy,
        conversationRetentionEnabled: input.conversationRetentionEnabled,
        conversationRetentionDays: input.conversationRetentionDays,
        capability: null,
      }
      return current
    }),
    replaceKey: vi.fn(async (_expectedRevision: number, _key: string, mode: 'persistent' | 'memory_only') => {
      current = { ...current, revision: current.revision + 1, keyState: mode === 'memory_only' ? 'memory_only' : 'available', keyMask: '********' }
      return current
    }),
    deleteKey: vi.fn(async () => {
      current = { ...current, revision: current.revision + 1, keyState: 'unconfigured', keyMask: '', keyCleanupPending: false }
      return current
    }),
    startDiscovery: vi.fn(async (input: RpaAssistantDiscoveryInput) => input.requestId || 'discovery-request'),
    cancelDiscovery: vi.fn(async () => true),
    startCapabilityTest: vi.fn(async (_expectedRevision: number, _structuredMode: 'text' | 'json_schema' | 'function_tool', requestId: string) => requestId),
    cancelCapabilityTest: vi.fn(async () => true),
    onOperation: vi.fn((requestId: string, callback: (event: RpaAssistantProviderOperationEvent) => void) => {
      listeners.set(requestId, callback)
      return () => listeners.delete(requestId)
    }),
    openSecretStoreHelp: vi.fn(async () => undefined),
    clearSessions: vi.fn(async () => ({ deletedSessions: 1, deletedEvents: 2, physicalErasureComplete: true, code: 'cleared' })),
    purgeForDowngrade: vi.fn(async () => ({ code: 'purged', credentialDeleted: true, physicalErasureComplete: true, privateDirectoryRemoved: true, downgradeAllowed: true })),
    emit(requestId: string, event: RpaAssistantProviderOperationEvent) {
      if (event.eventType === 'completed' && event.capability) {
        current = { ...current, revision: current.revision + 1, capability: event.capability }
      }
      listeners.get(requestId)?.(event)
    },
  }
  return api satisfies AIProviderApi & { emit(requestId: string, event: RpaAssistantProviderOperationEvent): void }
}

function providerSnapshot(overrides: Partial<RpaAssistantProviderSnapshot> = {}): RpaAssistantProviderSnapshot {
  return {
    revision: 7,
    serviceUrl: 'https://provider.example/v1',
    protocol: 'responses',
    model: 'model-a',
    endpoints: {
      modelsUrl: 'https://provider.example/v1/models',
      responsesUrl: 'https://provider.example/v1/responses',
      chatCompletionsUrl: 'https://provider.example/v1/chat/completions',
      messagesUrl: 'https://provider.example/v1/messages',
    },
    screenshotPolicy: 'ask',
    conversationRetentionEnabled: false,
    conversationRetentionDays: 0,
    capability: null,
    keyState: 'available',
    keyMask: '********',
    keyCleanupPending: false,
    ...overrides,
  }
}

function discoveryResult(): RpaAssistantDiscoveryResult {
  return {
    serviceUrl: 'https://provider.example/openai/v1',
    apiRoot: 'https://provider.example/openai/v1',
    endpoints: {
      modelsUrl: 'https://provider.example/openai/v1/models',
      responsesUrl: 'https://provider.example/openai/v1/responses',
      chatCompletionsUrl: 'https://provider.example/openai/v1/chat/completions',
      messagesUrl: 'https://provider.example/openai/v1/messages',
    },
    models: [
      { id: 'model-a', ownedBy: 'provider', available: true, manual: false },
      { id: 'model-b', ownedBy: 'provider', available: true, manual: false },
    ],
    selectedModel: 'model-a',
    attempts: [
      { url: 'https://provider.example/models', kind: 'models', statusCode: 404, errorCode: '', redirectedTo: '' },
      { url: 'https://provider.example/openai/v1/models', kind: 'models', statusCode: 200, errorCode: '', redirectedTo: '' },
    ],
    warning: 'HTTPS is recommended.',
    partial: false,
  }
}

function capabilityResult(): RpaAssistantCapabilityResult {
  return {
    schemaVersion: 1,
    requestId: 'capability-request',
    supported: true,
    protocol: 'chat_completions',
    structuredMode: 'json_schema',
    attempts: [
      { protocol: 'responses', endpoint: 'https://provider.example/v1/responses', statusCode: 404, errorCode: 'provider_protocol_unsupported', providerCode: '', supported: false },
      { protocol: 'chat_completions', endpoint: 'https://provider.example/v1/chat/completions', statusCode: 200, errorCode: '', providerCode: '', supported: true },
    ],
  }
}

function operationEvent(overrides: Partial<RpaAssistantProviderOperationEvent>): RpaAssistantProviderOperationEvent {
  return {
    schemaVersion: 1,
    requestId: 'request',
    sequence: 2,
    operationKind: 'discovery',
    eventType: 'completed',
    started: null,
    textDelta: '',
    toolCallId: '',
    toolArgumentsDelta: '',
    usage: null,
    completed: null,
    error: null,
    cancelledStage: '',
    discovery: null,
    capability: null,
    ...overrides,
  }
}

function deferred<T>() {
  let resolve!: (value: T) => void
  let reject!: (reason?: unknown) => void
  const promise = new Promise<T>((resolvePromise, rejectPromise) => {
    resolve = resolvePromise
    reject = rejectPromise
  })
  return { promise, resolve, reject }
}
