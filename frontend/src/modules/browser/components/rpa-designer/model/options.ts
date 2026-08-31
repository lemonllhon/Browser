export const emailCheckMethodOptions = [
  { value: 'auto', label: '自动' },
  { value: 'api', label: 'API 查信' },
  { value: 'graph', label: 'Microsoft Graph 查信' },
  { value: 'outlook', label: 'Outlook REST 查信' },
  { value: 'imap', label: 'IMAP OAuth2 / 密码查信' },
]

export const defaultEmailCodeRegex = '(?i)(?:code|验证码|安全代码|verification|security|otp|pin|passcode)[^A-Za-z0-9]{0,40}([A-Za-z0-9]{2,12}(?:-[A-Za-z0-9]{2,12})?)|\\b([0-9]{4,8})\\b'

export const variableRestoreOptions = [
  { value: 'saved-storage', label: '加载已保存存储' },
  { value: 'definition-only', label: '仅使用流程定义变量' },
]

export const screenshotSaveModeOptions = [
  { value: 'step-output', label: '写入 Step 输出' },
  { value: 'downloads', label: '保存到下载目录' },
]

export const downloadSaveModeOptions = [
  { value: 'browser-default', label: '浏览器默认策略' },
  { value: 'workflow-downloads', label: '工作流下载目录' },
  { value: 'user-directory', label: '用户选择位置' },
]

export const importConflictModeOptions = [
  { value: 'uniquify', label: '自动重命名' },
  { value: 'overwrite', label: '覆盖同名配置' },
  { value: 'skip', label: '跳过冲突项' },
]

export const dataExportOptions = [
  { value: 'json', label: 'JSON' },
  { value: 'csv', label: 'CSV' },
  { value: 'plain-text', label: '纯文本' },
]
