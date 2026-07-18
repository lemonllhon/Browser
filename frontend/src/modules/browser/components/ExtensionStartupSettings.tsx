import { Switch } from '../../../shared/components'
import {
  readExtensionStartupSettings,
  writeExtensionStartupSettings,
} from '../utils/extensionStartupSettings'

interface ExtensionStartupSettingsProps {
  value: string[]
  onChange: (args: string[]) => void
}

const options = [
  {
    key: 'developerMode' as const,
    label: '扩展开发者模式',
    description: '让当前用户数据目录中的扩展按开发者模式处理。',
  },
  {
    key: 'userScriptsAll' as const,
    label: '所有扩展允许用户脚本',
    description: '使用 all，让当前已安装扩展统一开启用户脚本设置。',
  },
  {
    key: 'incognitoAll' as const,
    label: '所有扩展允许无痕运行',
    description: '使用 all，让当前已安装扩展统一尝试开启无痕模式。',
  },
]

export function ExtensionStartupSettings({ value, onChange }: ExtensionStartupSettingsProps) {
  const settings = readExtensionStartupSettings(value)

  const toggle = (key: keyof typeof settings) => {
    onChange(writeExtensionStartupSettings(value, { [key]: !settings[key] }))
  }

  return (
    <div className="rounded-lg border border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] p-3 space-y-3">
      <div>
        <p className="text-sm font-medium text-[var(--color-text-primary)]">扩展启动设置</p>
        <p className="text-xs text-[var(--color-text-muted)] mt-1">
          这里是对所有扩展的全局设置；未启用全局设置时，可在扩展插件管理中绑定某个插件与实例进行精细控制。
        </p>
      </div>
      <div className="grid grid-cols-1 xl:grid-cols-3 gap-2">
        {options.map(option => (
          <div key={option.key} className="flex items-start justify-between gap-3 rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3">
            <div>
              <p className="text-sm font-medium text-[var(--color-text-primary)]">{option.label}</p>
              <p className="text-xs text-[var(--color-text-muted)] mt-1">{option.description}</p>
            </div>
            <Switch ariaLabel={option.label} checked={settings[option.key]} onChange={() => toggle(option.key)} />
          </div>
        ))}
      </div>
      <p className="text-xs text-[var(--color-text-muted)]">
        全局设置只作用于启动后已安装的扩展，不授予扩展额外权限，也不会绕过清单、策略或平台限制。
      </p>
    </div>
  )
}
