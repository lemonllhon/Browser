// Settings 模块类型定义

export interface AppSettings {
  id?: number
  // 基础设置
  appName: string
  appDescription: string

  // 外观设置
  theme: 'light' | 'dark' | 'system'
  primaryColor: string
  language: string

  // 功能设置
  enableNotifications: boolean
  enableAutoSave: boolean
  autoSaveInterval: number
  enableAutoUpdate: boolean

  // 日志设置
  logLevel: 'debug' | 'info' | 'warn' | 'error'

  // 运行时设置
  maxMemoryMB: number
  gcPercent: number
}

export const defaultSettings: AppSettings = {
  appName: 'Trace Browser',
  appDescription: '基于 Wails3 + React 的桌面应用',
  theme: 'light',
  primaryColor: '#3B82F6',
  language: 'zh-CN',
  enableNotifications: true,
  enableAutoSave: true,
  autoSaveInterval: 30,
  enableAutoUpdate: true,
  logLevel: 'error',
  maxMemoryMB: 1024,
  gcPercent: 100,
}
