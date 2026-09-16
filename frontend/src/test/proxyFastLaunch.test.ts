import { describe, expect, it, vi } from 'vitest'
import { formatProxyLaunchLabel, isProxyLaunchSelectable } from '../modules/browser/utils/proxyDisplay'
import type { BrowserProxy } from '../modules/browser/types'
import { ProtoIpcClient } from '../shared/ipc/transport'
import { listBrowserProxies } from '../shared/ipc/proxy'
import { concatBytes, encodeBytesField, encodeStringField } from '../shared/ipc/protobuf'
import { renderHook, waitFor } from '@testing-library/react'
import * as browserAPI from '../modules/browser/api'
import { useProxyDeletionImpact } from '../modules/browser/hooks/useProxyDeletionImpact'
import type { BrowserProfile, BrowserProxyRoute } from '../modules/browser/types'

describe('instance proxy availability', () => {
  const proxy: BrowserProxy = { proxyId: 'untested', proxyName: 'Node', proxyConfig: 'socks5://localhost:1080' }
  it('allows untested configured nodes and refuses missing configurations', () => {
    expect(isProxyLaunchSelectable(proxy)).toBe(true)
    expect(isProxyLaunchSelectable({ ...proxy, proxyConfig: '' })).toBe(false)
    expect(formatProxyLaunchLabel(proxy)).toContain('启动时快速验证')
  })
  it('shows backend availability without inventing IP health or location', () => {
    expect(formatProxyLaunchLabel({ ...proxy, launchStatus: 'ready' })).toContain('近期可用')
    expect(formatProxyLaunchLabel({ ...proxy, launchStatus: 'ready' })).toContain('地区未检测')
    expect(formatProxyLaunchLabel({ ...proxy, launchStatus: 'history' })).toContain('启动时复验')
    expect(formatProxyLaunchLabel({ ...proxy, launchStatus: 'cooldown' })).toContain('稍后可重试')
  })
  it('decodes backend availability and observation time through IPC', async () => {
    const checkedAt = '2026-09-16T00:00:00Z'
    const node = concatBytes([encodeStringField(1, 'node'), encodeStringField(22, 'history'), encodeStringField(23, checkedAt)])
    vi.spyOn(ProtoIpcClient.prototype, 'request').mockResolvedValue(encodeBytesField(1, node))
    const [decoded] = await listBrowserProxies()
    expect(decoded.launchStatus).toBe('history')
    expect(decoded.launchCheckedAt).toBe(checkedAt)
  })
  it('shows both fixed and route dependencies before deleting nodes', async () => {
    vi.spyOn(browserAPI, 'fetchBrowserProfiles').mockResolvedValue([
      { profileId: 'a', profileName: '固定实例', proxyId: 'target' },
      { profileId: 'b', profileName: '路由实例', proxyRouteId: 'route' },
      { profileId: 'c', profileName: '其他实例', proxyId: 'other' },
    ] as BrowserProfile[])
    vi.spyOn(browserAPI, 'fetchBrowserProxyRoutes').mockResolvedValue([
      { routeId: 'route', rules: [{ proxyIds: ['target'] }] },
    ] as BrowserProxyRoute[])
    const { result } = renderHook(() => useProxyDeletionImpact('["target"]'))
    await waitFor(() => expect(result.current).toContain('2 个'))
    expect(result.current).toContain('固定实例')
    expect(result.current).toContain('路由实例')
    expect(result.current).not.toContain('其他实例')
  })
})
