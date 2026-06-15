// 主题类型定义
export type ThemeType = 'dark' | 'light' | 'cream' | 'mint' | 'ocean' | 'cinnabar' | 'inkpurple'

export interface ThemeConfig {
  id: ThemeType
  name: string
  description: string
}

export const themeConfigs: ThemeConfig[] = [
  { id: 'dark', name: '暗夜黑', description: '沉稳专业的深黑风格' },
  { id: 'light', name: '草木灰', description: '清爽克制的浅灰风格' },
  { id: 'cream', name: '落晖黄', description: '温暖柔和的暖黄色调' },
  { id: 'mint', name: '远山绿', description: '清新自然的山绿色调' },
  { id: 'ocean', name: '天空蓝', description: '明快通透的蓝色风格' },
  { id: 'cinnabar', name: '朱砂红', description: '温润有力的朱砂红调' },
  { id: 'inkpurple', name: '烟墨紫', description: '沉静雅致的烟墨紫调' },
]

export const DEFAULT_THEME: ThemeType = 'light'
