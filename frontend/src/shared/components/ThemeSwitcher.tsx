import { Check } from 'lucide-react'
import clsx from 'clsx'
import { useTheme, themeConfigs, ThemeType } from '../theme'

interface ThemeSwitcherProps {
  className?: string
}

const themePreview: Record<ThemeType, { bg: string; sidebar: string; accent: string; detail: string }> = {
  dark: { bg: '#0c0c0e', sidebar: '#18181b', accent: '#8a99dd', detail: '#8c8c97' },
  light: { bg: '#f8fafc', sidebar: '#ffffff', accent: '#1e293b', detail: '#64748b' },
  cream: { bg: '#faf7f2', sidebar: '#fffdf8', accent: '#7a6349', detail: '#6f624f' },
  mint: { bg: '#f1f7ed', sidebar: '#fbfff8', accent: '#356e3b', detail: '#556c54' },
  ocean: { bg: '#eef7ff', sidebar: '#f8fcff', accent: '#0c6098', detail: '#456b85' },
  cinnabar: { bg: '#fff3ef', sidebar: '#fffaf7', accent: '#b83a2f', detail: '#855e54' },
  inkpurple: { bg: '#141019', sidebar: '#1f1828', accent: '#a78bfa', detail: '#9484a3' },
}

export function ThemeSwitcher({ className }: ThemeSwitcherProps) {
  const { theme, setTheme } = useTheme()

  return (
    <div className={clsx('space-y-4', className)}>
      <div className="grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-7 gap-3">
        {themeConfigs.map((config) => {
          const isActive = theme === config.id
          const preview = themePreview[config.id]
          
          return (
            <button
              key={config.id}
              onClick={() => setTheme(config.id)}
              className={clsx(
                'group relative flex flex-col items-center gap-2.5 p-3 rounded-xl border-2 transition-all duration-200',
                isActive
                  ? 'border-[var(--color-accent)] bg-[var(--color-accent-muted)]'
                  : 'border-[var(--color-border-default)] hover:border-[var(--color-border-strong)] bg-[var(--color-bg-surface)]'
              )}
              title={config.description}
            >
              {/* 主题预览 - 模拟界面布局 */}
              <div 
                className="w-full aspect-[4/3] rounded-lg overflow-hidden border border-black/10"
                style={{ backgroundColor: preview.bg }}
              >
                {/* 侧边栏 */}
                <div 
                  className="w-1/4 h-full float-left"
                  style={{ backgroundColor: preview.sidebar }}
                >
                  <div 
                    className="w-2/3 h-1 mt-2 mx-auto rounded-full"
                    style={{ backgroundColor: preview.accent }}
                  />
                  <div className="mt-2 mx-1 space-y-1">
                    <div className="h-0.5 rounded-full" style={{ backgroundColor: preview.detail }} />
                    <div className="h-0.5 rounded-full" style={{ backgroundColor: preview.detail }} />
                  </div>
                </div>
                {/* 内容区 */}
                <div className="p-1">
                  <div className="h-1 w-1/2 rounded-full mb-1" style={{ backgroundColor: preview.detail }} />
                  <div className="grid grid-cols-2 gap-0.5">
                    <div className="h-2 rounded-sm" style={{ backgroundColor: preview.sidebar }} />
                    <div className="h-2 rounded-sm" style={{ backgroundColor: preview.sidebar }} />
                  </div>
                </div>
              </div>
              
              {/* 主题名称 */}
              <span className={clsx(
                'text-xs font-medium transition-colors',
                isActive ? 'text-[var(--color-text-primary)]' : 'text-[var(--color-text-secondary)]'
              )}>
                {config.name.replace('主题', '')}
              </span>
              
              {/* 选中标记 */}
              {isActive && (
                <div className="absolute -top-1.5 -right-1.5 w-5 h-5 rounded-full bg-[var(--color-accent)] flex items-center justify-center shadow-sm">
                  <Check className="w-3 h-3 text-[var(--color-accent-foreground)]" />
                </div>
              )}
            </button>
          )
        })}
      </div>
      
      {/* 当前主题描述 */}
      <p className="text-xs text-[var(--color-text-muted)] text-center">
        {themeConfigs.find(c => c.id === theme)?.description}
      </p>
    </div>
  )
}
