import { describe, expect, it } from 'vitest'
import {
  gpuRendererOptions,
  hardwareConstraintOptions,
  reconcileCatalogConstraints,
} from './fingerprintManualCatalog'

describe('fingerprint manual catalog', () => {
  it('keeps hardware and GPU choices inside the selected platform tuple', () => {
    const hardware = { architecture: 'x64', deviceMemory: 32 } as const
    expect(hardwareConstraintOptions('hardwareConcurrency', 'windows', hardware).map(option => option.value)).toEqual(['', '16'])

    const renderers = gpuRendererOptions('macos', { architecture: 'arm64', webglVendor: 'Google Inc. (Apple)' })
    expect(renderers).toHaveLength(5)
    expect(renderers.slice(1).every(option => option.label.startsWith('Apple M'))).toBe(true)

    expect(reconcileCatalogConstraints('macos', {
      architecture: 'arm64',
      brand: 'chrome',
      webglVendor: 'Google Inc. (NVIDIA)',
      webglRenderer: 'invalid',
      screenSize: '1920,1080',
      hardwareConcurrency: 8,
    })).toEqual({ architecture: 'arm64', brand: 'chrome' })
  })
})
