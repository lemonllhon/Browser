import { expect, it } from 'vitest'
import type { BrowserProfile } from '../types'
import { browserProfileHasProxyAssignment, getBrowserProfileEffectiveProxyId } from './browserListProxyDisplay'

it('treats a direct connection with no proxy ID as unassigned, and preserves an explicit direct node', () => {
  const profile = { proxyId: '', proxyConfig: 'direct://' } as BrowserProfile
  expect(browserProfileHasProxyAssignment(profile)).toBe(false)
  const explicitDirect = { ...profile, proxyId: '__direct__' }
  expect(browserProfileHasProxyAssignment(explicitDirect)).toBe(true)
  expect(getBrowserProfileEffectiveProxyId(explicitDirect)).toBe('__direct__')
})
