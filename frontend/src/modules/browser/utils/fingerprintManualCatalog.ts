import type { FingerprintManualConstraints } from '../types'

export interface FingerprintCatalogOption {
  value: string
  label: string
  title?: string
}

type HardwareConstraintKey = 'screenSize' | 'dpr' | 'colorDepth' | 'hardwareConcurrency' | 'deviceMemory' | 'touchPoints'

interface HardwareTuple {
  platform: string
  architecture: 'x64' | 'arm64'
  screenSize: string
  dpr: number
  colorDepth: number
  hardwareConcurrency: number
  deviceMemory: number
  touchPoints: number
}

interface GpuProfile {
  platform: string
  architecture: 'x64' | 'arm64'
  vendor: string
  vendorLabel: string
  renderer: string
  rendererLabel: string
}

export const MANUAL_CATALOG_VERSION = 'chromium-152-personas-v1'

const EMPTY_OPTION: FingerprintCatalogOption = { value: '', label: '不限制（由 Chromium 选择）' }

const PLATFORM_VERSIONS: Record<string, readonly FingerprintCatalogOption[]> = {
  windows: [
    { value: 'win10-22h2', label: 'Windows 10 22H2' },
    { value: 'win11-23h2', label: 'Windows 11 23H2' },
    { value: 'win11-24h2', label: 'Windows 11 24H2' },
  ],
  linux: [
    { value: 'ubuntu-22.04', label: 'Ubuntu 22.04' },
    { value: 'ubuntu-24.04', label: 'Ubuntu 24.04' },
    { value: 'debian-12', label: 'Debian 12' },
    { value: 'fedora-42', label: 'Fedora 42' },
  ],
  macos: [
    { value: 'macos-13', label: 'macOS 13' },
    { value: 'macos-14', label: 'macOS 14' },
    { value: 'macos-15', label: 'macOS 15' },
    { value: 'macos-26', label: 'macOS 26' },
  ],
}

export const architectureOptions: readonly FingerprintCatalogOption[] = [
  EMPTY_OPTION,
  { value: 'x64', label: 'x64' },
  { value: 'arm64', label: 'ARM64' },
]

export const brandOptions: readonly FingerprintCatalogOption[] = [
  EMPTY_OPTION,
  { value: 'chrome', label: 'Google Chrome' },
  { value: 'chromium', label: 'Chromium' },
  { value: 'edge', label: 'Microsoft Edge' },
  { value: 'brave', label: 'Brave' },
  { value: 'opera', label: 'Opera' },
  { value: 'vivaldi', label: 'Vivaldi' },
]

export const mediaDeviceOptions: readonly FingerprintCatalogOption[] = [
  EMPTY_OPTION,
  { value: '0,1,1', label: '无摄像头 / 1 麦克风 / 1 扬声器' },
  { value: '1,1,1', label: '1 摄像头 / 1 麦克风 / 1 扬声器' },
  { value: '1,1,2', label: '1 摄像头 / 1 麦克风 / 2 扬声器' },
  { value: '2,1,1', label: '2 摄像头 / 1 麦克风 / 1 扬声器' },
]

const HARDWARE: readonly HardwareTuple[] = [
  { platform: 'windows', architecture: 'x64', screenSize: '1366,768', dpr: 1, colorDepth: 24, hardwareConcurrency: 4, deviceMemory: 8, touchPoints: 0 },
  { platform: 'windows', architecture: 'x64', screenSize: '1920,1080', dpr: 1, colorDepth: 24, hardwareConcurrency: 8, deviceMemory: 8, touchPoints: 0 },
  { platform: 'windows', architecture: 'x64', screenSize: '1920,1080', dpr: 1, colorDepth: 24, hardwareConcurrency: 8, deviceMemory: 16, touchPoints: 0 },
  { platform: 'windows', architecture: 'x64', screenSize: '1536,864', dpr: 1.25, colorDepth: 24, hardwareConcurrency: 8, deviceMemory: 16, touchPoints: 0 },
  { platform: 'windows', architecture: 'x64', screenSize: '2048,1152', dpr: 1.25, colorDepth: 24, hardwareConcurrency: 12, deviceMemory: 16, touchPoints: 0 },
  { platform: 'windows', architecture: 'x64', screenSize: '2560,1440', dpr: 1.5, colorDepth: 24, hardwareConcurrency: 16, deviceMemory: 32, touchPoints: 0 },
  { platform: 'windows', architecture: 'arm64', screenSize: '1920,1080', dpr: 1, colorDepth: 24, hardwareConcurrency: 8, deviceMemory: 16, touchPoints: 0 },
  { platform: 'windows', architecture: 'arm64', screenSize: '1824,1216', dpr: 1.5, colorDepth: 24, hardwareConcurrency: 8, deviceMemory: 16, touchPoints: 10 },
  { platform: 'windows', architecture: 'arm64', screenSize: '2880,1920', dpr: 2, colorDepth: 24, hardwareConcurrency: 12, deviceMemory: 32, touchPoints: 10 },
  { platform: 'linux', architecture: 'x64', screenSize: '1366,768', dpr: 1, colorDepth: 24, hardwareConcurrency: 4, deviceMemory: 8, touchPoints: 0 },
  { platform: 'linux', architecture: 'x64', screenSize: '1920,1080', dpr: 1, colorDepth: 24, hardwareConcurrency: 8, deviceMemory: 8, touchPoints: 0 },
  { platform: 'linux', architecture: 'x64', screenSize: '1920,1080', dpr: 1, colorDepth: 24, hardwareConcurrency: 8, deviceMemory: 16, touchPoints: 0 },
  { platform: 'linux', architecture: 'x64', screenSize: '2560,1440', dpr: 1.5, colorDepth: 24, hardwareConcurrency: 16, deviceMemory: 32, touchPoints: 0 },
  { platform: 'linux', architecture: 'arm64', screenSize: '1366,768', dpr: 1, colorDepth: 24, hardwareConcurrency: 8, deviceMemory: 8, touchPoints: 0 },
  { platform: 'linux', architecture: 'arm64', screenSize: '1920,1080', dpr: 1, colorDepth: 24, hardwareConcurrency: 8, deviceMemory: 16, touchPoints: 0 },
  { platform: 'linux', architecture: 'arm64', screenSize: '2560,1440', dpr: 1, colorDepth: 24, hardwareConcurrency: 12, deviceMemory: 16, touchPoints: 0 },
  { platform: 'macos', architecture: 'x64', screenSize: '1440,900', dpr: 2, colorDepth: 24, hardwareConcurrency: 8, deviceMemory: 8, touchPoints: 0 },
  { platform: 'macos', architecture: 'x64', screenSize: '2560,1440', dpr: 1, colorDepth: 24, hardwareConcurrency: 8, deviceMemory: 16, touchPoints: 0 },
  { platform: 'macos', architecture: 'x64', screenSize: '3072,1920', dpr: 2, colorDepth: 24, hardwareConcurrency: 8, deviceMemory: 16, touchPoints: 0 },
  { platform: 'macos', architecture: 'arm64', screenSize: '1512,982', dpr: 2, colorDepth: 24, hardwareConcurrency: 10, deviceMemory: 16, touchPoints: 0 },
  { platform: 'macos', architecture: 'arm64', screenSize: '1728,1117', dpr: 2, colorDepth: 24, hardwareConcurrency: 12, deviceMemory: 16, touchPoints: 0 },
  { platform: 'macos', architecture: 'arm64', screenSize: '1728,1117', dpr: 2, colorDepth: 24, hardwareConcurrency: 12, deviceMemory: 32, touchPoints: 0 },
]

const GPU: readonly GpuProfile[] = [
  { platform: 'windows', architecture: 'x64', vendor: 'Google Inc. (Intel)', vendorLabel: 'Intel', renderer: 'ANGLE (Intel, Intel(R) Iris(R) Xe Graphics (0x00009A49) Direct3D11 vs_5_0 ps_5_0, D3D11)', rendererLabel: 'Intel Iris Xe · D3D11' },
  { platform: 'windows', architecture: 'x64', vendor: 'Google Inc. (NVIDIA)', vendorLabel: 'NVIDIA', renderer: 'ANGLE (NVIDIA, NVIDIA GeForce RTX 3060 (0x00002503) Direct3D11 vs_5_0 ps_5_0, D3D11)', rendererLabel: 'NVIDIA RTX 3060 · D3D11' },
  { platform: 'windows', architecture: 'x64', vendor: 'Google Inc. (AMD)', vendorLabel: 'AMD', renderer: 'ANGLE (AMD, AMD Radeon RX 6600 (0x000073FF) Direct3D11 vs_5_0 ps_5_0, D3D11)', rendererLabel: 'AMD RX 6600 · D3D11' },
  { platform: 'windows', architecture: 'arm64', vendor: 'Google Inc. (Qualcomm)', vendorLabel: 'Qualcomm', renderer: 'ANGLE (Qualcomm, Adreno(TM) X1-85 GPU, Direct3D11 vs_5_0 ps_5_0, D3D11)', rendererLabel: 'Qualcomm Adreno X1-85 · D3D11' },
  { platform: 'linux', architecture: 'x64', vendor: 'Google Inc. (Intel)', vendorLabel: 'Intel', renderer: 'ANGLE (Intel, Mesa Intel(R) Iris(R) Xe Graphics, Vulkan 1.3)', rendererLabel: 'Mesa Intel Iris Xe · Vulkan' },
  { platform: 'linux', architecture: 'x64', vendor: 'Google Inc. (AMD)', vendorLabel: 'AMD', renderer: 'ANGLE (AMD, AMD Radeon RX 6600 (RADV NAVI23), Vulkan 1.3)', rendererLabel: 'AMD RX 6600 RADV · Vulkan' },
  { platform: 'linux', architecture: 'x64', vendor: 'Google Inc. (NVIDIA)', vendorLabel: 'NVIDIA', renderer: 'ANGLE (NVIDIA, NVIDIA GeForce RTX 3060, Vulkan 1.3)', rendererLabel: 'NVIDIA RTX 3060 · Vulkan' },
  { platform: 'linux', architecture: 'arm64', vendor: 'Google Inc. (ARM)', vendorLabel: 'ARM', renderer: 'ANGLE (ARM, Mali-G610 (Panfrost), Vulkan 1.3)', rendererLabel: 'ARM Mali-G610 · Vulkan' },
  { platform: 'linux', architecture: 'arm64', vendor: 'Google Inc. (Qualcomm)', vendorLabel: 'Qualcomm', renderer: 'ANGLE (Qualcomm, Adreno (TM) 740 (Freedreno), Vulkan 1.3)', rendererLabel: 'Qualcomm Adreno 740 · Vulkan' },
  { platform: 'macos', architecture: 'x64', vendor: 'Google Inc. (Intel)', vendorLabel: 'Intel', renderer: 'ANGLE (Intel, ANGLE Metal Renderer: Intel(R) Iris(TM) Plus Graphics, Unspecified Version)', rendererLabel: 'Intel Iris Plus · Metal' },
  { platform: 'macos', architecture: 'x64', vendor: 'Google Inc. (AMD)', vendorLabel: 'AMD', renderer: 'ANGLE (AMD, ANGLE Metal Renderer: AMD Radeon Pro 5500M, Unspecified Version)', rendererLabel: 'AMD Radeon Pro 5500M · Metal' },
  { platform: 'macos', architecture: 'arm64', vendor: 'Google Inc. (Apple)', vendorLabel: 'Apple', renderer: 'ANGLE (Apple, ANGLE Metal Renderer: Apple M1, Unspecified Version)', rendererLabel: 'Apple M1 · Metal' },
  { platform: 'macos', architecture: 'arm64', vendor: 'Google Inc. (Apple)', vendorLabel: 'Apple', renderer: 'ANGLE (Apple, ANGLE Metal Renderer: Apple M2, Unspecified Version)', rendererLabel: 'Apple M2 · Metal' },
  { platform: 'macos', architecture: 'arm64', vendor: 'Google Inc. (Apple)', vendorLabel: 'Apple', renderer: 'ANGLE (Apple, ANGLE Metal Renderer: Apple M3, Unspecified Version)', rendererLabel: 'Apple M3 · Metal' },
  { platform: 'macos', architecture: 'arm64', vendor: 'Google Inc. (Apple)', vendorLabel: 'Apple', renderer: 'ANGLE (Apple, ANGLE Metal Renderer: Apple M4, Unspecified Version)', rendererLabel: 'Apple M4 · Metal' },
]

const HARDWARE_KEYS: readonly HardwareConstraintKey[] = ['screenSize', 'dpr', 'colorDepth', 'hardwareConcurrency', 'deviceMemory', 'touchPoints']

function withEmpty(options: readonly FingerprintCatalogOption[]): FingerprintCatalogOption[] {
  return [EMPTY_OPTION, ...options]
}

function gpuCandidates(platform: string, constraints: FingerprintManualConstraints): GpuProfile[] {
  return GPU.filter(profile => profile.platform === platform && (!constraints.architecture || profile.architecture === constraints.architecture))
}

function hardwareCandidates(platform: string, constraints: FingerprintManualConstraints, skip?: HardwareConstraintKey): HardwareTuple[] {
  return HARDWARE.filter(tuple => tuple.platform === platform
    && (!constraints.architecture || tuple.architecture === constraints.architecture)
    && HARDWARE_KEYS.every(key => key === skip || constraints[key] === undefined || tuple[key] === constraints[key]))
}

function uniqueOptions(values: Array<{ value: string; label: string; title?: string }>): FingerprintCatalogOption[] {
  return values.filter((item, index) => values.findIndex(candidate => candidate.value === item.value) === index)
}

export function platformVersionOptions(platform: string): FingerprintCatalogOption[] {
  return withEmpty(PLATFORM_VERSIONS[platform] || [])
}

export function gpuVendorOptions(platform: string, constraints: FingerprintManualConstraints): FingerprintCatalogOption[] {
  return withEmpty(uniqueOptions(gpuCandidates(platform, constraints).map(profile => ({
    value: profile.vendor,
    label: profile.vendorLabel,
    title: profile.vendor,
  }))))
}

export function gpuRendererOptions(platform: string, constraints: FingerprintManualConstraints): FingerprintCatalogOption[] {
  return withEmpty(uniqueOptions(gpuCandidates(platform, constraints)
    .filter(profile => !constraints.webglVendor || profile.vendor === constraints.webglVendor)
    .map(profile => ({ value: profile.renderer, label: profile.rendererLabel, title: profile.renderer }))))
}

export function vendorForRenderer(platform: string, architecture: string | undefined, renderer: string): string | undefined {
  return GPU.find(profile => profile.platform === platform
    && (!architecture || profile.architecture === architecture)
    && profile.renderer === renderer)?.vendor
}

export function hardwareConstraintOptions(field: HardwareConstraintKey, platform: string, constraints: FingerprintManualConstraints): FingerprintCatalogOption[] {
  const suffix: Record<HardwareConstraintKey, string> = {
    screenSize: '', dpr: '×', colorDepth: ' 位', hardwareConcurrency: ' 核', deviceMemory: ' GB', touchPoints: ' 点',
  }
  const values = hardwareCandidates(platform, constraints, field).map(tuple => String(tuple[field]))
  const unique = [...new Set(values)].sort((left, right) => Number(left.replace(',', '.')) - Number(right.replace(',', '.')))
  return withEmpty(unique.map(value => ({ value, label: field === 'touchPoints' && value === '0' ? '0（无触摸）' : `${value}${suffix[field]}` })))
}

export function reconcileCatalogConstraints(platform: string, input: FingerprintManualConstraints): FingerprintManualConstraints {
  const constraints = { ...input }
  if (constraints.architecture && !['x64', 'arm64'].includes(constraints.architecture)) delete constraints.architecture
  if (constraints.platformVersion && !(PLATFORM_VERSIONS[platform] || []).some(option => option.value === constraints.platformVersion)) delete constraints.platformVersion

  const gpu = gpuCandidates(platform, constraints)
  if (constraints.webglVendor && !gpu.some(profile => profile.vendor === constraints.webglVendor)) {
    delete constraints.webglVendor
    delete constraints.webglRenderer
  } else if (constraints.webglRenderer && !gpu.some(profile => profile.renderer === constraints.webglRenderer && (!constraints.webglVendor || profile.vendor === constraints.webglVendor))) {
    delete constraints.webglRenderer
  }

  if (HARDWARE_KEYS.some(key => constraints[key] !== undefined) && hardwareCandidates(platform, constraints).length === 0) {
    HARDWARE_KEYS.forEach(key => delete constraints[key])
  }
  return constraints
}
