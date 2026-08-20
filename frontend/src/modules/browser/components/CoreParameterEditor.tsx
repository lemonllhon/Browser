import {useRef, useState} from 'react'
import {AlertTriangle, GripVertical, HelpCircle, Plus, Trash2} from 'lucide-react'
import {Button, Input} from '../../../shared/components'

export type CoreParameterKind = 'fingerprint' | 'launch'

interface ParameterOption {
  value: string
  label: string
}

interface ParameterDefinition {
  key: string
  label: string
  description: string
  defaultValue?: string
  options?: ParameterOption[]
}

interface DragPayload {
  kind: CoreParameterKind
  arg: string
  sourceIndex?: number
}

interface CoreParameterEditorProps {
  fingerprintArgs: string[]
  launchArgs: string[]
  onChange: (kind: CoreParameterKind, args: string[]) => void
  disabled?: boolean
}

const PLATFORM_OPTIONS: ParameterOption[] = [
  { value: 'windows', label: 'Windows（win）' },
  { value: 'linux', label: 'Linux' },
  { value: 'macos', label: 'macOS（mac）' },
]

const BOOLEAN_OPTIONS: ParameterOption[] = [
  { value: 'true', label: '开启' },
  { value: 'false', label: '关闭' },
]

const FINGERPRINT_PARAMETERS: ParameterDefinition[] = [
  {
    key: '--fingerprint',
    label: '指纹种子',
    description: '整套指纹画像的稳定种子。相同种子会生成可复现的浏览器画像。',
    defaultValue: '123456',
  },
  {
    key: '--fingerprint-auto-hardware',
    label: '自动硬件画像',
    description: '由管理端按目标平台自动补齐 CPU、内存、GPU 等硬件参数。',
    options: BOOLEAN_OPTIONS,
    defaultValue: 'true',
  },
  {
    key: '--fingerprint-brand',
    label: '浏览器品牌',
    description: '决定 UA、UA-CH 和品牌相关的浏览器画像。',
    options: [
      { value: 'chrome', label: 'Chrome' },
      { value: 'chromium', label: 'Chromium' },
      { value: 'edge', label: 'Edge' },
      { value: 'brave', label: 'Brave' },
      { value: 'opera', label: 'Opera' },
      { value: 'vivaldi', label: 'Vivaldi' },
    ],
    defaultValue: 'chrome',
  },
  {
    key: '--fingerprint-platform',
    label: '操作系统画像',
    description: '选择伪装的操作系统，会联动 navigator.platform、UA、字体和 UA-CH。',
    options: PLATFORM_OPTIONS,
    defaultValue: 'windows',
  },
  {
    key: '--fingerprint-platform-version',
    label: '系统版本画像',
    description: '指定操作系统版本画像；auto 表示根据当前内核自动匹配。',
    defaultValue: 'auto',
  },
  {
    key: '--fingerprint-architecture',
    label: 'CPU 架构画像',
    description: '设置 x64 或 arm64 架构；auto 表示交给平台画像决定。',
    options: [
      { value: 'auto', label: '自动' },
      { value: 'x64', label: 'x64' },
      { value: 'arm64', label: 'ARM64' },
    ],
    defaultValue: 'auto',
  },
  {
    key: '--fingerprint-region',
    label: '区域画像',
    description: '管理端使用的国家或地区信息，通常用于生成画像，可能不会直接传给 Chromium。',
    defaultValue: 'CN',
  },
  {
    key: '--lang',
    label: '浏览器语言',
    description: '设置浏览器的语言环境，例如 zh-CN、en-US。',
    defaultValue: 'zh-CN',
  },
  {
    key: '--timezone',
    label: '时区',
    description: '设置 JavaScript 和页面可见的 IANA 时区，例如 Asia/Shanghai。',
    defaultValue: 'Asia/Shanghai',
  },
  {
    key: '--window-size',
    label: '窗口尺寸',
    description: '设置实例初始窗口宽高，格式为 width,height，例如 1920,1080。',
    defaultValue: '1920,1080',
  },
  {
    key: '--fingerprint-color-depth',
    label: '颜色深度',
    description: '设置 screen.colorDepth 等页面可见的颜色深度，常用值为 24。',
    defaultValue: '24',
  },
  {
    key: '--fingerprint-hardware-concurrency',
    label: '逻辑处理器数',
    description: '设置 navigator.hardwareConcurrency 返回的逻辑 CPU 数量。',
    defaultValue: '8',
  },
  {
    key: '--fingerprint-device-memory',
    label: '设备内存',
    description: '设置 navigator.deviceMemory 返回的内存大小，单位为 GB。',
    defaultValue: '8',
  },
  {
    key: '--fingerprint-canvas-noise',
    label: 'Canvas 噪声',
    description: '为 Canvas 读回结果加入稳定噪声，降低 Canvas 指纹关联性。',
    options: BOOLEAN_OPTIONS,
    defaultValue: 'true',
  },
  {
    key: '--fingerprint-audio-noise',
    label: 'Audio 噪声',
    description: '为 AudioContext 相关结果加入稳定噪声，降低音频指纹关联性。',
    options: BOOLEAN_OPTIONS,
    defaultValue: 'true',
  },
  {
    key: '--fingerprint-webgl-vendor',
    label: 'WebGL 厂商',
    description: '设置 WebGL 返回的 GPU 厂商名称，应与渲染器和平台画像保持一致。',
    defaultValue: 'Google Inc.',
  },
  {
    key: '--fingerprint-webgl-renderer',
    label: 'WebGL 渲染器',
    description: '设置 WebGL 返回的 GPU 渲染器名称，建议使用与平台匹配的值。',
    defaultValue: 'ANGLE (NVIDIA GeForce)',
  },
  {
    key: '--fingerprint-fonts',
    label: '字体集合',
    description: '指定可见字体列表，多个字体用逗号分隔；需与操作系统画像匹配。',
    defaultValue: 'Arial,Microsoft YaHei',
  },
  {
    key: '--fingerprint-font-dir',
    label: '字体目录',
    description: '指定字体目录的绝对路径，用于实例字体隔离或补充字体。',
    defaultValue: '',
  },
  {
    key: '--fingerprint-font-mode',
    label: '字体匹配模式',
    description: 'strict 更强调字体隔离；compatible 更强调和宿主机的兼容性。',
    options: [
      { value: 'strict', label: '严格隔离' },
      { value: 'compatible', label: '兼容模式' },
    ],
    defaultValue: 'strict',
  },
  {
    key: '--webrtc-ip-handling-policy',
    label: 'WebRTC IP 策略',
    description: '控制 WebRTC 暴露 IP 的方式；使用代理时通常选择 disable_non_proxied_udp。',
    options: [
      { value: 'default', label: '默认' },
      { value: 'default_public_interface_only', label: '仅公开接口' },
      { value: 'disable_non_proxied_udp', label: '禁止非代理 UDP' },
    ],
    defaultValue: 'disable_non_proxied_udp',
  },
  {
    key: '--fingerprint-do-not-track',
    label: 'Do Not Track',
    description: '设置页面是否发送 DNT（请勿跟踪）信号。',
    options: BOOLEAN_OPTIONS,
    defaultValue: 'false',
  },
  {
    key: '--fingerprint-media-devices',
    label: '媒体设备数量',
    description: '设置摄像头、麦克风、扬声器数量，格式为 camera,mic,speaker。',
    defaultValue: '1,1,1',
  },
  {
    key: '--fingerprint-touch-points',
    label: '触控点数量',
    description: '设置最大触控点数量；桌面画像通常为 0。',
    defaultValue: '0',
  },
  {
    key: '--fingerprint-profile-report',
    label: '画像报告路径',
    description: '把最终指纹画像导出为 JSON 的绝对路径，主要用于调试和排查。',
    defaultValue: '',
  },
  {
    key: '--fingerprinting-canvas-image-data-noise',
    label: '旧版 Canvas 噪声',
    description: '兼容旧版 Canvas 噪声参数；新配置优先使用 --fingerprint-canvas-noise。',
    options: BOOLEAN_OPTIONS,
    defaultValue: 'true',
  },
  {
    key: '--fingerprinting-canvas-measuretext-noise',
    label: '旧版文字测量噪声',
    description: '兼容旧版 Canvas measureText 噪声参数。',
    options: BOOLEAN_OPTIONS,
    defaultValue: 'true',
  },
  {
    key: '--fingerprinting-client-rects-noise',
    label: '旧版元素矩形噪声',
    description: '兼容旧版 ClientRects 噪声参数。',
    options: BOOLEAN_OPTIONS,
    defaultValue: 'true',
  },
]

const LAUNCH_PARAMETERS: ParameterDefinition[] = [
  {
    key: '--disable-sync',
    label: '关闭同步',
    description: '关闭 Chrome 账户和配置同步，适合隔离的实例环境。',
  },
  {
    key: '--no-first-run',
    label: '跳过首次运行',
    description: '跳过首次启动欢迎页和初始化向导，避免自动化启动被页面阻塞。',
  },
  {
    key: '--disable-gpu',
    label: '关闭 GPU',
    description: '关闭 GPU 加速；可改善部分环境兼容性，但可能降低图形性能。',
  },
  {
    key: '--disable-gpu-compositing',
    label: '关闭 GPU 合成',
    description: '关闭 GPU 合成，通常和关闭 GPU 一起用于排查渲染问题。',
  },
  {
    key: '--incognito',
    label: '隐身模式',
    description: '以隐身窗口启动；不会替代实例独立用户数据目录。',
  },
  {
    key: '--disable-features',
    label: '关闭翻译功能',
    description: '关闭 Chrome 页面翻译功能，避免自动化页面出现翻译提示。',
  },
  {
    key: '--start-maximized',
    label: '启动时最大化',
    description: '让浏览器窗口启动后使用最大化状态。',
  },
  {
    key: '--disable-extensions',
    label: '关闭扩展',
    description: '禁止加载扩展；如果实例需要 Trace 扩展能力，请不要添加此参数。',
  },
  {
    key: '--trace-browser-extension-developer-mode',
    label: '扩展开发者模式',
    description: '启用 Trace 浏览器扩展的开发者模式注入。',
  },
  {
    key: '--trace-browser-extension-user-scripts',
    label: '扩展用户脚本',
    description: '选择注入用户脚本的扩展，all 表示全部扩展，也可填写扩展 ID。',
    defaultValue: 'all',
  },
  {
    key: '--trace-browser-extension-incognito',
    label: '扩展隐身权限',
    description: '选择允许在隐身窗口运行的扩展，all 表示全部扩展。',
    defaultValue: 'all',
  },
]

const FINGERPRINT_ONLY_KEYS = new Set([
  '--lang',
  '--timezone',
  '--window-size',
  '--webrtc-ip-handling-policy',
])

const getParameterKey = (arg: string) => {
  const equalIndex = String(arg || '').indexOf('=')
  return (equalIndex >= 0 ? arg.slice(0, equalIndex) : arg).trim().toLowerCase()
}

const getParameterValue = (arg: string) => {
  const equalIndex = String(arg || '').indexOf('=')
  return equalIndex >= 0 ? arg.slice(equalIndex + 1) : ''
}

const isFingerprintParameter = (arg: string) => {
  const key = getParameterKey(arg)
  return key === '--fingerprint' ||
    key.startsWith('--fingerprint-') ||
    key.startsWith('--fingerprinting-') ||
    FINGERPRINT_ONLY_KEYS.has(key)
}

export function splitCoreParameterArgs(fingerprintArgs: string[] = [], launchArgs: string[] = []) {
  const fingerprint = fingerprintArgs.map(arg => String(arg || '').trim()).filter(Boolean)
  const launch: string[] = []
  launchArgs.forEach(arg => {
    const normalized = String(arg || '').trim()
    if (!normalized) return
    if (isFingerprintParameter(normalized)) {
      fingerprint.push(normalized)
    } else {
      launch.push(normalized)
    }
  })
  return { fingerprint, launch }
}

const getDefinitions = (kind: CoreParameterKind) => kind === 'fingerprint' ? FINGERPRINT_PARAMETERS : LAUNCH_PARAMETERS

const getDefinition = (kind: CoreParameterKind, arg: string) => {
  const key = getParameterKey(arg)
  return getDefinitions(kind).find(item => item.key.toLowerCase() === key)
}

const buildArgument = (definition: ParameterDefinition, value?: string) => {
  const hasValue = value !== undefined || definition.options !== undefined || definition.defaultValue !== undefined
  if (!hasValue) return definition.key
  const resolvedValue = value ?? definition.options?.[0]?.value ?? definition.defaultValue ?? ''
  return `${definition.key}=${resolvedValue}`
}

const replaceArgumentValue = (arg: string, value: string) => {
  const key = getParameterKey(arg)
  return `${key}=${value}`
}

const isSameParameter = (left: string, right: string) => getParameterKey(left) === getParameterKey(right)

function ChoicePills({
  definition,
  value,
  onChange,
  compact = false,
}: {
  definition: ParameterDefinition
  value: string
  onChange: (value: string) => void
  compact?: boolean
}) {
  if (!definition.options) return null
  return (
    <div className="flex flex-wrap gap-1.5" onClick={event => event.stopPropagation()}>
      {definition.options.map(option => (
        <button
          key={option.value}
          type="button"
          className={`rounded-md border transition-colors ${compact ? 'px-1.5 py-0.5 text-[10px]' : 'px-2 py-1 text-[11px]'} ${
            option.value === value
              ? 'border-[var(--color-accent)] bg-[var(--color-accent)]/12 text-[var(--color-accent)]'
              : 'border-[var(--color-border-default)] text-[var(--color-text-muted)] hover:border-[var(--color-border-strong)] hover:text-[var(--color-text-primary)]'
          }`}
          onClick={() => onChange(option.value)}
        >
          {option.label}
        </button>
      ))}
    </div>
  )
}

function ParameterPalette({
  kind,
  onAdd,
  onDragStart,
}: {
  kind: CoreParameterKind
  onAdd: (definition: ParameterDefinition, value: string) => void
  onDragStart: (event: React.DragEvent<HTMLDivElement>, payload: DragPayload) => void
}) {
  const [values, setValues] = useState<Record<string, string>>(() => {
    const defaults: Record<string, string> = {}
    getDefinitions(kind).forEach(definition => {
      defaults[definition.key] = definition.options?.[0]?.value ?? definition.defaultValue ?? ''
    })
    return defaults
  })

  return (
    <div className="absolute right-0 top-8 z-[80] w-[min(29rem,calc(100vw-3rem))] rounded-xl border border-[var(--color-border-strong)] bg-[var(--color-bg-elevated)] p-3 shadow-2xl">
      <div className="mb-2 flex items-start justify-between gap-3">
        <div>
          <p className="text-sm font-medium text-[var(--color-text-primary)]">{kind === 'fingerprint' ? '指纹参数库' : '启动参数库'}</p>
          <p className="mt-0.5 text-[11px] text-[var(--color-text-muted)]">拖动参数卡片，或点击“添加”放入当前区域</p>
        </div>
        <span className="rounded-md bg-[var(--color-bg-subtle)] px-2 py-1 text-[10px] text-[var(--color-text-muted)]">
          {kind === 'fingerprint' ? '仅指纹区可接收' : '仅启动区可接收'}
        </span>
      </div>
      <div className="max-h-80 space-y-2 overflow-y-auto pr-1">
        {getDefinitions(kind).map(definition => {
          const value = values[definition.key] ?? ''
          const argument = buildArgument(definition, value)
          return (
            <div
              key={definition.key}
              draggable
              title="拖动到下方对应区域"
              onDragStart={event => onDragStart(event, {
                kind,
                arg: argument,
              })}
              className="cursor-grab rounded-lg border border-[var(--color-border-default)] bg-[var(--color-bg-surface)] p-2.5 transition-colors hover:border-[var(--color-accent)] active:cursor-grabbing"
              onClick={() => onAdd(definition, value)}
            >
              <div className="flex items-start gap-2">
                <GripVertical className="mt-0.5 h-4 w-4 shrink-0 text-[var(--color-text-muted)]" />
                <div className="min-w-0 flex-1">
                  <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
                    <code className="break-all text-[11px] text-[var(--color-accent)]">{argument}</code>
                    <span className="text-[11px] font-medium text-[var(--color-text-secondary)]">{definition.label}</span>
                  </div>
                  <p className="mt-1 text-[11px] leading-4 text-[var(--color-text-muted)]">{definition.description}</p>
                  {definition.options && (
                    <div className="mt-2">
                      <ChoicePills
                        definition={definition}
                        value={value}
                        onChange={nextValue => setValues(prev => ({ ...prev, [definition.key]: nextValue }))}
                      />
                    </div>
                  )}
                </div>
                <Button
                  size="sm"
                  variant="ghost"
                  className="shrink-0 px-2 text-xs"
                  onClick={event => {
                    event.stopPropagation()
                    onAdd(definition, value)
                  }}
                >
                  <Plus className="mr-1 h-3.5 w-3.5" />
                  添加
                </Button>
              </div>
            </div>
          )
        })}
      </div>
    </div>
  )
}

function ParameterRow({
  kind,
  arg,
  index,
  disabled,
  onChange,
  onRemove,
  onDragStart,
  onDrop,
}: {
  kind: CoreParameterKind
  arg: string
  index: number
  disabled?: boolean
  onChange: (value: string) => void
  onRemove: () => void
  onDragStart: (event: React.DragEvent<HTMLDivElement>, index: number) => void
  onDrop: (event: React.DragEvent<HTMLDivElement>, index: number) => void
}) {
  const definition = getDefinition(kind, arg)
  const value = getParameterValue(arg)
  return (
    <div
      draggable={!disabled}
      onDragStart={event => onDragStart(event, index)}
      onDragOver={event => event.preventDefault()}
      onDrop={event => onDrop(event, index)}
      className="flex items-start gap-1.5 rounded-lg border border-[var(--color-border-default)] bg-[var(--color-bg-surface)] p-1.5"
    >
      <GripVertical className="mt-1.5 h-3.5 w-3.5 shrink-0 cursor-grab text-[var(--color-text-muted)]" />
      <span className="mt-1.5 flex h-5 min-w-5 items-center justify-center rounded bg-[var(--color-bg-subtle)] px-1 text-[10px] text-[var(--color-text-muted)]">
        {index + 1}
      </span>
      <div className="min-w-0 flex-1">
        <Input
          value={arg}
          onChange={event => onChange(event.target.value)}
          disabled={disabled}
          className="h-8 w-full min-w-0 px-2 font-mono text-xs"
          aria-label={`${kind === 'fingerprint' ? '指纹' : '启动'}参数 ${index + 1}`}
        />
        <div className="mt-1 flex min-h-4 flex-wrap items-center gap-x-2 gap-y-1">
          <span className="shrink-0 text-[10px] text-[var(--color-text-muted)]">
            {definition?.label || '自定义参数'}
          </span>
          {definition?.options && (
            <ChoicePills
              definition={definition}
              value={value}
              compact
              onChange={nextValue => onChange(replaceArgumentValue(arg, nextValue))}
            />
          )}
        </div>
      </div>
      <button
        type="button"
      className="mt-1 rounded-md p-1 text-[var(--color-text-muted)] transition-colors hover:bg-[var(--color-error)]/10 hover:text-[var(--color-error)] disabled:cursor-not-allowed disabled:opacity-50"
        onClick={onRemove}
        disabled={disabled}
        aria-label="移除参数"
      >
        <Trash2 className="h-4 w-4" />
      </button>
    </div>
  )
}

function ParameterLane({
  kind,
  args,
  disabled,
  openPalette,
  setOpenPalette,
  onChange,
  onParameterDragStart,
  onPaletteDragStart,
  onDrop,
  onAddCustom,
}: {
  kind: CoreParameterKind
  args: string[]
  disabled?: boolean
  openPalette: CoreParameterKind | null
  setOpenPalette: (kind: CoreParameterKind | null) => void
  onChange: (args: string[]) => void
  onParameterDragStart: (event: React.DragEvent<HTMLDivElement>, index: number) => void
  onPaletteDragStart: (event: React.DragEvent<HTMLDivElement>, payload: DragPayload) => void
  onDrop: (event: React.DragEvent<HTMLDivElement>, targetIndex?: number) => void
  onAddCustom: (value: string) => void
}) {
  const [customValue, setCustomValue] = useState('')
  const closeTimerRef = useRef<number | null>(null)
  const title = kind === 'fingerprint' ? '默认指纹参数' : '默认启动参数'
  const summary = kind === 'fingerprint'
    ? '决定实例对外呈现的系统、硬件、语言和隐私画像。'
    : '决定浏览器进程启动时使用的 Chromium 开关。'

  const openHelp = () => {
    if (closeTimerRef.current !== null) window.clearTimeout(closeTimerRef.current)
    setOpenPalette(kind)
  }

  const scheduleCloseHelp = () => {
    closeTimerRef.current = window.setTimeout(() => setOpenPalette(null), 180)
  }

  const addDefinition = (definition: ParameterDefinition, value: string) => {
    const argument = buildArgument(definition, value)
    const existingIndex = args.findIndex(item => isSameParameter(item, argument))
    const next = [...args]
    if (existingIndex >= 0) next.splice(existingIndex, 1)
    next.push(argument)
    onChange(next)
  }

  const handleCustomAdd = () => {
    const value = customValue.trim()
    if (!value) return
    onAddCustom(value)
    setCustomValue('')
  }

  return (
    <div className="min-w-0 rounded-xl border border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] p-2.5">
      <div className="mb-2.5 flex items-start justify-between gap-3">
        <div className="min-w-0">
          <h4 className="text-sm font-medium text-[var(--color-text-primary)]">{title}</h4>
          <p className="mt-1 text-[11px] leading-4 text-[var(--color-text-muted)]">{summary}</p>
        </div>
        <div
          className="relative shrink-0"
          onMouseEnter={openHelp}
          onMouseLeave={scheduleCloseHelp}
        >
          <button
            type="button"
            className="flex h-7 w-7 items-center justify-center rounded-full border border-[var(--color-border-strong)] text-[var(--color-text-muted)] transition-colors hover:border-[var(--color-accent)] hover:text-[var(--color-accent)]"
            aria-label={`查看${title}说明`}
            aria-expanded={openPalette === kind}
            onClick={() => setOpenPalette(openPalette === kind ? null : kind)}
            onFocus={openHelp}
          >
            <HelpCircle className="h-4 w-4" />
          </button>
          {openPalette === kind && (
            <div onMouseEnter={openHelp} onMouseLeave={scheduleCloseHelp}>
              <ParameterPalette
                kind={kind}
                onAdd={addDefinition}
                onDragStart={onPaletteDragStart}
              />
            </div>
          )}
        </div>
      </div>

      <div
        className="space-y-1.5"
        onDragOver={event => {
          event.preventDefault()
          event.dataTransfer.dropEffect = 'copy'
        }}
        onDrop={event => onDrop(event)}
      >
        {args.length > 0 ? args.map((arg, index) => (
          <ParameterRow
            key={`${getParameterKey(arg)}-${index}`}
            kind={kind}
            arg={arg}
            index={index}
            disabled={disabled}
            onChange={value => {
              const next = [...args]
              next[index] = value
              onChange(next)
            }}
            onRemove={() => onChange(args.filter((_, itemIndex) => itemIndex !== index))}
            onDragStart={onParameterDragStart}
            onDrop={(event, targetIndex) => {
              event.stopPropagation()
              onDrop(event, targetIndex)
            }}
          />
        )) : (
          <div className="rounded-lg border border-dashed border-[var(--color-border-strong)] px-3 py-4 text-center text-xs text-[var(--color-text-muted)]">
            把上方“？”参数库中的参数拖到这里
          </div>
        )}
      </div>

      <div className="mt-2.5 flex gap-2">
        <Input
          value={customValue}
          onChange={event => setCustomValue(event.target.value)}
          onKeyDown={event => {
            if (event.key === 'Enter') handleCustomAdd()
          }}
          disabled={disabled}
          placeholder="也可以输入自定义参数"
          className="h-8 min-w-0 flex-1 font-mono text-xs"
        />
        <Button size="sm" variant="secondary" onClick={handleCustomAdd} disabled={disabled || !customValue.trim()}>
          <Plus className="mr-1 h-3.5 w-3.5" />
          添加
        </Button>
      </div>
    </div>
  )
}

export function CoreParameterEditor({
  fingerprintArgs,
  launchArgs,
  onChange,
  disabled,
}: CoreParameterEditorProps) {
  const [openPalette, setOpenPalette] = useState<CoreParameterKind | null>(null)
  const [draggingKind, setDraggingKind] = useState<CoreParameterKind | null>(null)
  const [notice, setNotice] = useState('')
  const noticeTimerRef = useRef<number | null>(null)

  const showNotice = (message: string) => {
    setNotice(message)
    if (noticeTimerRef.current !== null) window.clearTimeout(noticeTimerRef.current)
    noticeTimerRef.current = window.setTimeout(() => setNotice(''), 3600)
  }

  const readPayload = (event: React.DragEvent<HTMLDivElement>): DragPayload | null => {
    try {
      const raw = event.dataTransfer.getData('application/x-trace-core-parameter')
      if (!raw) return null
      const parsed = JSON.parse(raw) as DragPayload
      if (!parsed || (parsed.kind !== 'fingerprint' && parsed.kind !== 'launch') || !parsed.arg) return null
      return parsed
    } catch {
      return null
    }
  }

  const handleDragStart = (event: React.DragEvent<HTMLDivElement>, payload: DragPayload) => {
    event.dataTransfer.effectAllowed = payload.sourceIndex === undefined ? 'copy' : 'move'
    event.dataTransfer.setData('application/x-trace-core-parameter', JSON.stringify(payload))
    event.dataTransfer.setData('text/plain', payload.arg)
    setDraggingKind(payload.kind)
  }

  const handleDrop = (kind: CoreParameterKind, event: React.DragEvent<HTMLDivElement>, targetIndex?: number) => {
    event.preventDefault()
    const payload = readPayload(event)
    setDraggingKind(null)
    if (!payload) return
    if (payload.kind !== kind) {
      showNotice(
        payload.kind === 'fingerprint'
          ? '指纹参数只能放入“默认指纹参数”区域，不能放入启动参数。'
          : '启动参数只能放入“默认启动参数”区域，不能放入指纹参数。',
      )
      return
    }

    const current = kind === 'fingerprint' ? [...fingerprintArgs] : [...launchArgs]
    if (payload.sourceIndex !== undefined) {
      const [moved] = current.splice(payload.sourceIndex, 1)
      if (moved === undefined) return
      const nextIndex = targetIndex === undefined
        ? current.length
        : Math.max(0, Math.min(targetIndex - (payload.sourceIndex < targetIndex ? 1 : 0), current.length))
      current.splice(nextIndex, 0, moved)
    } else {
      const existingIndex = current.findIndex(item => isSameParameter(item, payload.arg))
      if (existingIndex >= 0) current.splice(existingIndex, 1)
      const nextIndex = targetIndex === undefined ? current.length : Math.min(targetIndex, current.length)
      current.splice(nextIndex, 0, payload.arg)
    }
    onChange(kind, current)
  }

  const handlePaletteDragStart = (event: React.DragEvent<HTMLDivElement>, payload: DragPayload) => {
    handleDragStart(event, payload)
  }

  const addCustom = (kind: CoreParameterKind, value: string) => {
    if (isFingerprintParameter(value) && kind === 'launch') {
      showNotice('检测到这是指纹参数，请把它添加到“默认指纹参数”区域。')
      return
    }
    if (!isFingerprintParameter(value) && kind === 'fingerprint' && value.trim().startsWith('--')) {
      showNotice('该参数看起来是启动参数，请把它添加到“默认启动参数”区域。')
      return
    }
    const current = kind === 'fingerprint' ? fingerprintArgs : launchArgs
    onChange(kind, [...current, value.trim()])
  }

  return (
    <div className="space-y-3">
      <div className="rounded-lg border border-[var(--color-accent)]/20 bg-[var(--color-accent)]/5 px-3 py-2 text-xs leading-5 text-[var(--color-text-secondary)]">
        <span className="font-medium text-[var(--color-accent)]">怎么区分：</span>
        指纹参数描述实例“看起来像谁”（系统、硬件、语言、字体和隐私画像）；启动参数描述浏览器进程“如何启动”。两个区域相互隔离，拖错区域会被拒绝。
      </div>

      {notice && (
        <div className="flex items-start gap-2 rounded-lg border border-[var(--color-warning)]/35 bg-[var(--color-warning)]/10 px-3 py-2 text-xs text-[var(--color-warning)]">
          <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0" />
          <span>{notice}</span>
        </div>
      )}

      <div className="grid grid-cols-1 gap-3 xl:grid-cols-2">
        <ParameterLane
          kind="fingerprint"
          args={fingerprintArgs}
          disabled={disabled}
          openPalette={openPalette}
          setOpenPalette={setOpenPalette}
          onChange={args => onChange('fingerprint', args)}
          onParameterDragStart={(event, index) => handleDragStart(event, { kind: 'fingerprint', arg: fingerprintArgs[index], sourceIndex: index })}
          onPaletteDragStart={handlePaletteDragStart}
          onDrop={(event, targetIndex) => handleDrop('fingerprint', event, targetIndex)}
          onAddCustom={value => addCustom('fingerprint', value)}
        />
        <ParameterLane
          kind="launch"
          args={launchArgs}
          disabled={disabled}
          openPalette={openPalette}
          setOpenPalette={setOpenPalette}
          onChange={args => onChange('launch', args)}
          onParameterDragStart={(event, index) => handleDragStart(event, { kind: 'launch', arg: launchArgs[index], sourceIndex: index })}
          onPaletteDragStart={handlePaletteDragStart}
          onDrop={(event, targetIndex) => handleDrop('launch', event, targetIndex)}
          onAddCustom={value => addCustom('launch', value)}
        />
      </div>

      {draggingKind && (
        <p className="text-[11px] text-[var(--color-text-muted)]">
          正在拖动{draggingKind === 'fingerprint' ? '指纹' : '启动'}参数，请放入同类参数区域。
        </p>
      )}
    </div>
  )
}
