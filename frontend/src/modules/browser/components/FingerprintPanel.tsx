import { FormItem, Input, Switch } from '../../../shared/components'
import type { FingerprintIntent, FingerprintManualConstraints, FingerprintRuntimeProjection } from '../types'
import {
  architectureOptions,
  brandOptions,
  gpuRendererOptions,
  gpuVendorOptions,
  hardwareConstraintOptions,
  MANUAL_CATALOG_VERSION,
  mediaDeviceOptions,
  platformVersionOptions,
  reconcileCatalogConstraints,
  vendorForRenderer,
} from '../utils/fingerprintManualCatalog'
import { normalizeFingerprintIntent } from '../utils/fingerprintSerializer'
import { BrowserSelect } from './BrowserThemeControls'

interface FingerprintPanelProps {
  value: FingerprintIntent
  runtime?: FingerprintRuntimeProjection
  onChange: (intent: FingerprintIntent) => void
}

const numericConstraintKeys: ReadonlyArray<keyof FingerprintManualConstraints> = ['colorDepth', 'hardwareConcurrency', 'deviceMemory', 'touchPoints', 'dpr']

export function FingerprintPanel({ value, runtime, onChange }: FingerprintPanelProps) {
  const intent = normalizeFingerprintIntent(value)
  const automaticLocale = !intent.localeIntent.region?.trim()
  const platformMode = !!intent.requestedPlatform
  const platform = intent.requestedPlatform || 'windows'
  const update = (patch: Partial<FingerprintIntent>) => onChange(normalizeFingerprintIntent({ ...intent, ...patch }))
  const updateCatalogConstraint = (key: keyof FingerprintManualConstraints, raw: string) => {
    const constraints = { ...intent.manualConstraints, [key]: raw === '' ? undefined : numericConstraintKeys.includes(key) ? Number(raw) : raw }
    if (key === 'webglRenderer' && raw) constraints.webglVendor = vendorForRenderer(platform, constraints.architecture, raw)
    update({ manualConstraints: reconcileCatalogConstraints(platform, constraints) })
  }

  const manualSelectFields = [
    { key: 'platformVersion', label: '平台版本画像', options: platformVersionOptions(platform) },
    { key: 'architecture', label: '目标架构', options: architectureOptions },
    { key: 'brand', label: '浏览器品牌目录约束', options: brandOptions },
    { key: 'webglVendor', label: 'WebGL Vendor 目录约束', options: gpuVendorOptions(platform, intent.manualConstraints) },
    { key: 'webglRenderer', label: 'WebGL Renderer 目录约束', options: gpuRendererOptions(platform, intent.manualConstraints), searchable: true },
    { key: 'screenSize', label: '逻辑屏幕', options: hardwareConstraintOptions('screenSize', platform, intent.manualConstraints) },
    { key: 'dpr', label: 'DPR', options: hardwareConstraintOptions('dpr', platform, intent.manualConstraints) },
    { key: 'colorDepth', label: '色深', options: hardwareConstraintOptions('colorDepth', platform, intent.manualConstraints) },
    { key: 'hardwareConcurrency', label: 'CPU 并发数', options: hardwareConstraintOptions('hardwareConcurrency', platform, intent.manualConstraints) },
    { key: 'deviceMemory', label: '内存', options: hardwareConstraintOptions('deviceMemory', platform, intent.manualConstraints) },
    { key: 'touchPoints', label: '触摸点数', options: hardwareConstraintOptions('touchPoints', platform, intent.manualConstraints) },
    { key: 'mediaDevices', label: '媒体设备', options: mediaDeviceOptions },
  ] as const

  return (
    <div className="space-y-4">
      <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
        <FormItem label="画像入口">
          <BrowserSelect
            value={platformMode ? 'platform' : 'gpu'}
            onChange={mode => update(mode === 'platform'
              ? { requestedPlatform: 'windows', requestedProfileMode: 'auto', requestedGpuMode: undefined, manualConstraints: {} }
              : { requestedPlatform: undefined, requestedProfileMode: undefined, requestedGpuMode: 'native', manualConstraints: {} })}
            options={[{ value: 'platform', label: '平台完整画像' }, { value: 'gpu', label: '无平台 GPU 模式' }]}
            ariaLabel="选择画像入口"
          />
        </FormItem>
        {platformMode ? (
          <FormItem label="目标平台">
            <BrowserSelect value={platform} onChange={requestedPlatform => update({
              requestedPlatform,
              manualConstraints: reconcileCatalogConstraints(requestedPlatform, intent.manualConstraints),
            })} options={[
              { value: 'windows', label: 'Windows' }, { value: 'linux', label: 'Linux' }, { value: 'macos', label: 'macOS' },
            ]} ariaLabel="选择目标平台" />
          </FormItem>
        ) : (
          <FormItem label="GPU 模式">
            <BrowserSelect value={intent.requestedGpuMode || 'native'} onChange={requestedGpuMode => update({ requestedGpuMode: requestedGpuMode as 'native' | 'swiftshader' | 'warp' })} options={[
              { value: 'native', label: 'Native（暴露宿主 GPU）' },
              { value: 'swiftshader', label: 'SwiftShader（诚实软件 GPU）' },
              { value: 'warp', label: 'WARP（Windows-only / WebGL）' },
            ]} ariaLabel="选择 GPU 模式" />
          </FormItem>
        )}
      </div>

      {platformMode && (
        <>
          <div className="rounded-lg border border-[var(--color-border)] bg-[var(--color-bg-hover)] p-3 text-xs text-[var(--color-text-muted)]">
            Chromium 负责从一个完整 DevicePersona 中生成 CPU、GPU、屏幕、DPR、UA、字体与媒体联动值。管理端不生成或拼接这些值。
          </div>
          <FormItem label="画像模式">
            <BrowserSelect value={intent.requestedProfileMode || 'auto'} onChange={requestedProfileMode => update({ requestedProfileMode: requestedProfileMode as 'auto' | 'manual', manualConstraints: requestedProfileMode === 'auto' ? {} : intent.manualConstraints })} options={[
              { value: 'auto', label: 'Auto（Chromium 自动合成）' }, { value: 'manual', label: 'Manual（目录硬约束）' },
            ]} ariaLabel="选择画像模式" />
          </FormItem>
          {intent.requestedProfileMode === 'manual' && (
            <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
              {manualSelectFields.map(field => (
                <FormItem key={field.key} label={field.label}>
                  <BrowserSelect
                    value={String(intent.manualConstraints[field.key] ?? '')}
                    onChange={raw => updateCatalogConstraint(field.key, raw)}
                    options={field.options}
                    searchable={'searchable' in field && field.searchable}
                    ariaLabel={`选择${field.label}`}
                  />
                </FormItem>
              ))}
              <FormItem label="字体 allow-list">
                <Input value={intent.manualConstraints.fonts || ''} onChange={event => update({ manualConstraints: { ...intent.manualConstraints, fonts: event.target.value.trim() || undefined } })} placeholder="逗号分隔的字体名称" />
              </FormItem>
              <FormItem label="Canvas 中央策略">
                <Switch checked={intent.manualConstraints.canvasNoise === true} onChange={checked => update({ manualConstraints: { ...intent.manualConstraints, canvasNoise: checked } })} ariaLabel="Canvas 中央策略" />
              </FormItem>
              <FormItem label="Audio 中央策略">
                <Switch checked={intent.manualConstraints.audioNoise === true} onChange={checked => update({ manualConstraints: { ...intent.manualConstraints, audioNoise: checked } })} ariaLabel="Audio 中央策略" />
              </FormItem>
            </div>
          )}
        </>
      )}

      {automaticLocale && (
        <p className="text-xs text-[var(--color-text-muted)]">
          语言和时区由启动时实际使用的节点统一配置，以 IP 健康信息中的国家/地区为准；优先使用检测到的时区，缺失时使用该国家的默认时区。节点暂无定位信息时使用浏览器默认值。
        </p>
      )}
      <div className={`grid grid-cols-1 ${automaticLocale ? '' : 'md:grid-cols-3'} gap-4`}>
        {!automaticLocale && (
          <>
            <FormItem label="语言"><Input value={intent.localeIntent.lang || ''} onChange={event => update({ localeIntent: { ...intent.localeIntent, lang: event.target.value.trim() } })} placeholder="zh-CN" /></FormItem>
            <FormItem label="时区"><Input value={intent.localeIntent.timezone || ''} onChange={event => update({ localeIntent: { ...intent.localeIntent, timezone: event.target.value.trim() } })} placeholder="Asia/Shanghai" /></FormItem>
          </>
        )}
        <FormItem label="窗口尺寸"><Input value={intent.windowIntent.width ? `${intent.windowIntent.width},${intent.windowIntent.height}` : ''} onChange={event => {
          const [width, height] = event.target.value.split(',').map(Number)
          update({ windowIntent: Number.isFinite(width) && Number.isFinite(height) ? { width, height } : {} })
        }} placeholder="1280,800" /></FormItem>
      </div>

      <div className="rounded-lg border border-[var(--color-border)] p-3 text-xs text-[var(--color-text-muted)] space-y-1">
        <div>安全种子：{intent.seedGenerated ? `已生成 (${intent.seedDigest || '摘要不可用'})` : '保存时由后端生成'}</div>
        <div>迁移状态：{intent.migration.status}{intent.migration.reason ? ` / ${intent.migration.reason}` : ''}</div>
        {runtime?.personaId && <div>Persona：{runtime.personaId}</div>}
        {runtime?.effectiveRuntimeStatus && <div>运行状态：{runtime.effectiveRuntimeStatus} / {runtime.isolationLevel || '-'}</div>}
        <div>Manual 候选来自 {MANUAL_CATALOG_VERSION}；最终目录匹配仍由 Chromium 启动预检确认。</div>
      </div>
    </div>
  )
}
