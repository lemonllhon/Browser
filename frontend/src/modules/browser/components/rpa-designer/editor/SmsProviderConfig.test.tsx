import { act, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { useState } from 'react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { queryRpaDesignerSMS, saveRpaDesignerSMSCredential, type RpaSMSQueryResult } from '../../../../../shared/backend/client'
import type { WorkflowNodeConfig } from '../model/types'
import { SmsProviderConfig } from './SmsProviderConfig'

vi.mock('../../../../../shared/backend/client', () => ({ queryRpaDesignerSMS: vi.fn(), saveRpaDesignerSMSCredential: vi.fn() }))
const response = (provider: string, action: string, result?: unknown): RpaSMSQueryResult => ({ provider, action, result, credentialRefs: ['main'], credentialConfigured: true, capabilities: { countries: true, services: true, offers: true, balance: true }, connected: false })
function setupQueries() {
  vi.mocked(queryRpaDesignerSMS).mockImplementation(async (_workflow, config, action) => {
    const provider = String(config.provider)
    const data = action === 'get-countries' ? { countries: [{ id: '1', name: 'Ukraine', localName: '乌克兰', operators: ['any', 'carrier-a'] }], count: 1 }
      : action === 'get-services' ? { services: [{ id: 'tg', name: 'Telegram' }], count: 1 }
      : action === 'get-offers' ? [{ name: 'carrier-a', offers: [{ price: '0.15', count: 4 }] }]
      : action === 'test-connection' ? { balance: 5 } : undefined
    return { ...response(provider, action, data), credentialConfigured: Boolean(config.credentialRef), connected: action === 'test-connection' }
  })
}
function Harness({ initial = {}, change = () => {} }: { initial?: WorkflowNodeConfig; change?: (key: string, value: unknown) => void }) {
  const [config, setConfig] = useState<WorkflowNodeConfig>({ provider: 'hero-sms', mode: 'acquire-number', credentialRef: 'main', ...initial })
  return <><SmsProviderConfig workflowId="workflow" config={config} onChange={(key, value) => { change(key, value); setConfig(current => ({ ...current, [key]: value })) }} /><output data-testid="saved-config">{JSON.stringify(config)}</output></>
}
async function select(label: string, option: RegExp) {
  fireEvent.click(screen.getByRole('combobox', { name: label }))
  fireEvent.click(await screen.findByRole('option', { name: option }))
}

beforeEach(() => { vi.clearAllMocks(); setupQueries() })

describe('SMS provider configuration', () => {
  it('loads real provider-shaped directories, stores IDs, and applies a quoted limit', async () => {
    const changed = vi.fn()
    render(<Harness change={changed} />)
    await waitFor(() => expect(screen.getByRole('combobox', { name: '国家 / 地区' })).not.toBeDisabled())
    await select('国家 / 地区', /乌克兰.*Ukraine/)
    await select('短信服务', /Telegram/)
    fireEvent.click(await screen.findByRole('button', { name: '使用此报价' }))
    expect(changed).toHaveBeenCalledWith('country', '1')
    expect(changed).toHaveBeenCalledWith('service', 'tg')
    expect(changed).toHaveBeenCalledWith('operator', 'carrier-a')
    expect(changed).toHaveBeenCalledWith('maxPrice', 0.15)
    expect(queryRpaDesignerSMS).toHaveBeenCalledWith('workflow', expect.objectContaining({ country: '1', service: 'tg', credentialRef: 'main' }), 'get-offers')
    expect(vi.mocked(queryRpaDesignerSMS).mock.calls.every(call => !['acquire-number', 'resend-code', 'cancel', 'finish'].includes(call[2]))).toBe(true)
  })

  it('saves the API key only through protected storage, then tests the saved reference', async () => {
    vi.mocked(saveRpaDesignerSMSCredential).mockResolvedValue({ ref: 'new-key', configured: true, protected: true })
    const changed = vi.fn()
    render(<Harness initial={{ credentialRef: '' }} change={changed} />)
    fireEvent.click(screen.getByRole('button', { name: '添加 / 更新凭据' }))
    fireEvent.change(screen.getByRole('textbox', { name: '凭据名称' }), { target: { value: 'new-key' } })
    fireEvent.change(screen.getByLabelText('SMS API Key'), { target: { value: 'private-key-canary' } })
    fireEvent.click(screen.getByRole('button', { name: '保存并使用' }))
    await waitFor(() => expect(changed).toHaveBeenCalledWith('credentialRef', 'new-key'))
    expect(saveRpaDesignerSMSCredential).toHaveBeenCalledWith('workflow', 'hero-sms', 'new-key', 'private-key-canary')
    expect(screen.getByTestId('saved-config')).not.toHaveTextContent('private-key-canary')
    expect(JSON.stringify(vi.mocked(queryRpaDesignerSMS).mock.calls)).not.toContain('private-key-canary')
    expect(screen.queryByLabelText('SMS API Key')).not.toBeInTheDocument()
    const test = screen.getByRole('button', { name: '测试连接与余额' })
    await waitFor(() => expect(test).not.toBeDisabled())
    fireEvent.click(test)
    expect(await screen.findByText(/连接成功/)).toHaveTextContent('连接成功 · 余额 5')
  })

  it('ignores directory responses from a provider that is no longer selected', async () => {
    let resolveOld!: (value: RpaSMSQueryResult) => void
    const normal = vi.mocked(queryRpaDesignerSMS).getMockImplementation()!
    vi.mocked(queryRpaDesignerSMS).mockImplementation((workflow, config, action, refresh) => {
      if (config.provider === 'hero-sms' && action === 'get-countries') return new Promise(resolve => { resolveOld = resolve })
      if (config.provider === 'smspool' && action === 'get-countries') return Promise.resolve(response('smspool', action, { countries: [{ id: '2', name: 'United States' }], count: 1 }))
      return normal(workflow, config, action, refresh)
    })
    render(<Harness />)
    await select('短信服务商', /^SMSPool$/)
    await waitFor(() => expect(screen.getByRole('combobox', { name: '国家 / 地区' })).not.toBeDisabled())
    await act(async () => { resolveOld(response('hero-sms', 'get-countries', { countries: [{ id: '1', name: 'STALE COUNTRY' }] })) })
    fireEvent.click(screen.getByRole('combobox', { name: '国家 / 地区' }))
    expect(await screen.findByRole('option', { name: /United States/ })).toBeInTheDocument()
    expect(screen.queryByRole('option', { name: /STALE COUNTRY/ })).not.toBeInTheDocument()
  })

  it('does not retain old authentication success after updating the same credential reference', async () => {
    let resolveOld!: (value: RpaSMSQueryResult) => void
    const normal = vi.mocked(queryRpaDesignerSMS).getMockImplementation()!
    vi.mocked(queryRpaDesignerSMS).mockImplementation((workflow, config, action, refresh) => action === 'test-connection' ? new Promise(resolve => { resolveOld = resolve }) : normal(workflow, config, action, refresh))
    vi.mocked(saveRpaDesignerSMSCredential).mockResolvedValue({ ref: 'main', configured: true, protected: true })
    render(<Harness />)
    await waitFor(() => expect(screen.getByRole('button', { name: '测试连接与余额' })).not.toBeDisabled())
    fireEvent.click(screen.getByRole('button', { name: '测试连接与余额' }))
    fireEvent.click(screen.getByRole('button', { name: '添加 / 更新凭据' }))
    fireEvent.change(screen.getByLabelText('SMS API Key'), { target: { value: 'replacement-key' } })
    fireEvent.click(screen.getByRole('button', { name: '保存并使用' }))
    await waitFor(() => expect(screen.queryByLabelText('SMS API Key')).not.toBeInTheDocument())
    await act(async () => { resolveOld({ ...response('hero-sms', 'test-connection'), connected: true }) })
    expect(screen.queryByText(/连接成功/)).not.toBeInTheDocument()
  })
})
