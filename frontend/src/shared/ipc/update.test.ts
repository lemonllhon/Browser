import { describe, expect, it } from 'vitest'
import { decodeAppUpdateInfo, encodeAppUpdateInfo } from './update'

describe('downloaded update availability', () => {
  const info = {
    currentVersion: '2.9.0', latestVersion: '2.9.1', releaseName: 'v2.9.1', releaseUrl: '', publishedAt: '', body: '',
    hasUpdate: true, distributionKind: 'installer', recommendedPackageKind: 'installer', canSelfUpdatePortable: false, message: '',
  }
  it('carries verified local package availability to the update dialog', () => {
    expect(decodeAppUpdateInfo(encodeAppUpdateInfo({ ...info, downloaded: true })).downloaded).toBe(true)
  })
  it('treats older responses without a downloaded field as requiring download', () => {
    expect(decodeAppUpdateInfo(encodeAppUpdateInfo(info)).downloaded).toBe(false)
  })
})
