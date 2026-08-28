import { FormItem, Input, Switch } from '../../../shared/components'
import type { FingerprintIntent, FingerprintManualConstraints, FingerprintRuntimeProjection } from '../types'
import { normalizeFingerprintIntent } from '../utils/fingerprintSerializer'
import { BrowserSelect } from './BrowserThemeControls'

interface FingerprintPanelProps {
  value: FingerprintIntent
  runtime?: FingerprintRuntimeProjection
  onChange: (intent: FingerprintIntent) => void
}

const manualFields: Array<{ key: keyof FingerprintManualConstraints; label: string; placeholder?: string }> = [
  { key: 'platformVersion', label: '平台版本画像' },
  { key: 'architecture', label: '目标架构', placeholder: 'x64 / arm64' },
  { key: 'brand', label: '浏览器品牌目录约束' },
  { key: 'colorDepth', label: '色深' },
  { key: 'hardwareConcurrency', label: 'CPU 并发数' },
  { key: 'deviceMemory', label: '内存 GB' },
  { key: 'touchPoints', label: '触摸点数' },
  { key: 'webglVendor', label: 'WebGL Vendor 目录约束' },
  { key: 'webglRenderer', label: 'WebGL Renderer 目录约束' },
  { key: 'fonts', label: '字体 allow-list' },
  { key: 'mediaDevices', label: '媒体设备', placeholder: 'camera,mic,speaker' },
  { key: 'screenSize', label: '逻辑屏幕', placeholder: '1920,1080' },
  { key: 'dpr', label: 'DPR' },
]

export function FingerprintPanel({ value, runtime, onChange }: FingerprintPanelProps) {
  const intent = normalizeFingerprintIntent(value)
  const platformMode = !!intent.requestedPlatform
  const update = (patch: Partial<FingerprintIntent>) => onChange(normalizeFingerprintIntent({ ...intent, ...patch }))
  const updateConstraint = (key: keyof FingerprintManualConstraints, raw: string) => {
    const numeric = ['colorDepth', 'hardwareConcurrency', 'deviceMemory', 'touchPoints', 'dpr'].includes(key)
    const nextValue = raw === '' ? undefined : numeric ? Number(raw) : raw
    update({ manualConstraints: { ...intent.manualConstraints, [key]: nextValue } })
  }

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
            <BrowserSelect value={intent.requestedPlatform || 'windows'} onChange={requestedPlatform => update({ requestedPlatform })} options={[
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
              {manualFields.map(field => (
                <FormItem key={field.key} label={field.label}>
                  <Input value={String(intent.manualConstraints[field.key] ?? '')} onChange={event => updateConstraint(field.key, event.target.value.trim())} placeholder={field.placeholder || '可选约束'} />
                </FormItem>
              ))}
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

      <div className="grid grid-cols-1 md:grid-cols-3 gap-4">
        <FormItem label="语言"><Input value={intent.localeIntent.lang || ''} onChange={event => update({ localeIntent: { ...intent.localeIntent, lang: event.target.value.trim() } })} placeholder="zh-CN" /></FormItem>
        <FormItem label="时区"><Input value={intent.localeIntent.timezone || ''} onChange={event => update({ localeIntent: { ...intent.localeIntent, timezone: event.target.value.trim() } })} placeholder="Asia/Shanghai" /></FormItem>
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
        <div>Manual 约束最终目录匹配将在 Chromium catalog/preflight 接口提供后启用。</div>
      </div>
    </div>
  )
}
