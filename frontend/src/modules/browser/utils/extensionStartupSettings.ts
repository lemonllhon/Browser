export const EXTENSION_DEVELOPER_MODE_ARG = '--trace-browser-extension-developer-mode'
export const EXTENSION_USER_SCRIPTS_ARG = '--trace-browser-extension-user-scripts'
export const EXTENSION_INCOGNITO_ARG = '--trace-browser-extension-incognito'

export interface ExtensionStartupSettings {
  developerMode: boolean
  userScriptsAll: boolean
  incognitoAll: boolean
}

function argumentKey(argument: string): string {
  return argument.trim().split('=', 1)[0].toLowerCase()
}

function argumentValue(argument: string): string {
  const separator = argument.indexOf('=')
  return separator < 0 ? '' : argument.slice(separator + 1).trim().toLowerCase()
}

export function readExtensionStartupSettings(args: string[]): ExtensionStartupSettings {
  const settings: ExtensionStartupSettings = {
    developerMode: false,
    userScriptsAll: false,
    incognitoAll: false,
  }

  for (const argument of args || []) {
    const key = argumentKey(argument)
    const value = argumentValue(argument)
    if (key === EXTENSION_DEVELOPER_MODE_ARG) settings.developerMode = true
    if (key === EXTENSION_USER_SCRIPTS_ARG && value === 'all') settings.userScriptsAll = true
    if (key === EXTENSION_INCOGNITO_ARG && value === 'all') settings.incognitoAll = true
  }
  return settings
}

function removeSettingArguments(args: string[], key: string, removeAllValues = true): string[] {
  return args.filter(argument => {
    if (argumentKey(argument) !== key.toLowerCase()) return true
    return !removeAllValues && argumentValue(argument) !== 'all'
  })
}

export function writeExtensionStartupSettings(
  args: string[],
  patch: Partial<ExtensionStartupSettings>,
): string[] {
  const current = readExtensionStartupSettings(args)
  const next = { ...current, ...patch }
  let result = [...(args || [])]

  if (Object.prototype.hasOwnProperty.call(patch, 'developerMode')) {
    result = removeSettingArguments(result, EXTENSION_DEVELOPER_MODE_ARG)
    if (next.developerMode) result.push(EXTENSION_DEVELOPER_MODE_ARG)
  }
  if (Object.prototype.hasOwnProperty.call(patch, 'userScriptsAll')) {
    result = removeSettingArguments(result, EXTENSION_USER_SCRIPTS_ARG, false)
    if (next.userScriptsAll) result.push(`${EXTENSION_USER_SCRIPTS_ARG}=all`)
  }
  if (Object.prototype.hasOwnProperty.call(patch, 'incognitoAll')) {
    result = removeSettingArguments(result, EXTENSION_INCOGNITO_ARG, false)
    if (next.incognitoAll) result.push(`${EXTENSION_INCOGNITO_ARG}=all`)
  }
  return result
}
