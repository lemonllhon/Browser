export type DirectProxyProtocol = 'http' | 'https' | 'socks5'

export interface DirectImportForm {
  proxyName: string
  protocol: DirectProxyProtocol
  server: string
  port: string
  username: string
  password: string
}

interface DirectImportLineResult {
  name: string
  config: string
}

export interface ImportCandidate {
  proxyName: string
  proxyConfig: string
}

export const DIRECT_PROXY_PROTOCOL_OPTIONS = [
  { value: 'http', label: 'HTTP' },
  { value: 'https', label: 'HTTPS' },
  { value: 'socks5', label: 'SOCKS5' },
] as const

export const INITIAL_DIRECT_IMPORT_FORM: DirectImportForm = {
  proxyName: '',
  protocol: 'http',
  server: '',
  port: '',
  username: '',
  password: '',
}

function normalizeDirectProxyConfig(raw: string): string {
  const trimmed = raw.trim()
  if (!trimmed) return ''
  if (/^socket:\/\//i.test(trimmed)) {
    return trimmed.replace(/^socket:\/\//i, 'socks5://')
  }
  if (/^socks:\/\//i.test(trimmed)) {
    return trimmed.replace(/^socks:\/\//i, 'socks5://')
  }
  return trimmed
}

function formatDirectProxyHost(raw: string): string {
  const host = raw.trim()
  if (!host) return ''
  if (host.startsWith('[') && host.endsWith(']')) {
    return host
  }
  return host.includes(':') ? `[${host}]` : host
}

function resolveDirectProxyName(rawName: string, scheme: string, server: string, port: number, index: number, prefix: string): string {
  const name = rawName.trim()
  const fallbackName = server
    ? `${scheme.toUpperCase()}-${server}${port > 0 ? `:${port}` : ''}`
    : `导入代理 ${index + 1}`
  const finalName = name || fallbackName
  return prefix ? `${prefix}-${finalName}` : finalName
}

export function buildDirectProxyConfigFromParts(protocol: DirectProxyProtocol, host: string, portText: string, username = '', password = ''): string {
  const cleanHost = host.trim()
  const cleanPort = portText.trim()
  if (!cleanHost || !cleanPort) {
    throw new Error('缺少主机或端口')
  }
  if (!/^\d+$/.test(cleanPort)) {
    throw new Error('端口必须为数字')
  }
  const port = Number(cleanPort)
  if (port < 1 || port > 65535) {
    throw new Error('端口必须在 1-65535 之间')
  }

  const cleanUsername = username.trim()
  const cleanPassword = password
  if (cleanPassword && !cleanUsername) {
    throw new Error('填写密码时请同时填写用户名')
  }

  const auth = cleanUsername
    ? `${encodeURIComponent(cleanUsername)}${cleanPassword ? `:${encodeURIComponent(cleanPassword)}` : ''}@`
    : ''
  return `${protocol}://${auth}${formatDirectProxyHost(cleanHost)}:${port}`
}

function decodeProxyCredential(value: string): string {
  try {
    return decodeURIComponent(value)
  } catch {
    return value
  }
}

export function parseDirectProxyConfig(raw: string): Omit<DirectImportForm, 'proxyName'> {
  const fallback: Omit<DirectImportForm, 'proxyName'> = {
    protocol: 'http',
    server: '',
    port: '',
    username: '',
    password: '',
  }
  try {
    const parsed = new URL(normalizeDirectProxyConfig(raw))
    const protocol = parsed.protocol.replace(':', '').toLowerCase()
    if (!DIRECT_PROXY_PROTOCOL_OPTIONS.some(option => option.value === protocol)) return fallback
    return {
      protocol: protocol as DirectProxyProtocol,
      server: parsed.hostname.replace(/^\[(.*)\]$/, '$1'),
      port: parsed.port || (protocol === 'http' ? '80' : protocol === 'https' ? '443' : ''),
      username: parsed.username ? decodeProxyCredential(parsed.username) : '',
      password: parsed.password ? decodeProxyCredential(parsed.password) : '',
    }
  } catch {
    return fallback
  }
}

interface DirectProxyEndpoint {
  host: string
  port: string
  suffix: string
}

interface DirectProxyFields extends DirectProxyEndpoint {
  username: string
  password: string
}

function parseDirectProxyEndpoint(value: string, allowSuffix = false): DirectProxyEndpoint | null {
  const match = /^(\[[^\]]+\]|[^:\s@/\\?#,|]+):(\d+)([/?#].*)?$/.exec(value)
  if (!match || (!allowSuffix && match[3])) return null
  return { host: match[1], port: match[2], suffix: match[3] || '' }
}

function splitDirectProxyCredentials(value: string): Pick<DirectProxyFields, 'username' | 'password'> {
  const separator = value.indexOf(':')
  return separator < 0
    ? { username: value, password: '' }
    : { username: value.slice(0, separator), password: value.slice(separator + 1) }
}

function directProxyHostScore(host: string): number {
  // An IP, domain or localhost is stronger evidence than an account-like single label.
  if (host.startsWith('[') || host.includes('.') || host.toLowerCase() === 'localhost') return 2
  return /^\d+$/.test(host) ? 0 : 1
}

function selectDirectProxyFields(candidates: DirectProxyFields[]): DirectProxyFields {
  if (!candidates.length) {
    throw new Error('缺少有效主机或端口，请检查代理格式')
  }
  const bestScore = Math.max(...candidates.map(candidate => directProxyHostScore(candidate.host)))
  const best = candidates.filter(candidate => directProxyHostScore(candidate.host) === bestScore)
  const unique = best.filter((candidate, index) => best.findIndex(other => (
    other.host === candidate.host && other.port === candidate.port && other.suffix === candidate.suffix
      && other.username === candidate.username && other.password === candidate.password
  )) === index)
  if (unique.length !== 1) {
    throw new Error('无法确定地址、端口与账号密码的位置，请使用单条表单填写')
  }
  return unique[0]
}

function splitDirectProxyParts(value: string): string[] {
  const parts: string[] = []
  let start = 0
  for (let index = 0; index < value.length; index += 1) {
    if (value[index] === '[') {
      const closingBracket = value.indexOf(']', index + 1)
      if (closingBracket >= 0) index = closingBracket
    } else if (value[index] === ':') {
      parts.push(value.slice(start, index))
      start = index + 1
    }
  }
  parts.push(value.slice(start))
  return parts
}

function parseDirectProxyFields(value: string, explicitScheme: boolean): DirectProxyFields {
  const endpoint = parseDirectProxyEndpoint(value, true)
  if (endpoint) return { ...endpoint, username: '', password: '' }

  const candidates: DirectProxyFields[] = []
  for (let at = value.indexOf('@'); at >= 0; at = value.indexOf('@', at + 1)) {
    const afterAuth = parseDirectProxyEndpoint(value.slice(at + 1), true)
    if (!afterAuth) continue
    const credentials = splitDirectProxyCredentials(value.slice(0, at))
    const candidate = {
      ...afterAuth,
      username: decodeProxyCredential(credentials.username),
      password: decodeProxyCredential(credentials.password),
    }
    // A valid explicit URL already defines where its credentials belong.
    if (explicitScheme) return candidate
    candidates.push(candidate)
  }
  const firstAt = value.indexOf('@')
  if (firstAt >= 0) {
    const beforeAuth = parseDirectProxyEndpoint(value.slice(0, firstAt))
    if (beforeAuth) {
      candidates.push({ ...beforeAuth, ...splitDirectProxyCredentials(value.slice(firstAt + 1)) })
    }
  }

  // Keep bracketed IPv6 addresses intact and preserve colons inside passwords.
  const parts = splitDirectProxyParts(value)
  for (let index = 0; index < parts.length - 1; index += 1) {
    const address = parseDirectProxyEndpoint(`${parts[index]}:${parts[index + 1]}`)
    if (!address) continue
    const credentials = [...parts.slice(0, index), ...parts.slice(index + 2)]
    candidates.push({
      ...address,
      username: credentials[0] || '',
      password: credentials.slice(1).join(':'),
    })
  }
  return selectDirectProxyFields(candidates)
}

function normalizeDirectProxyFields(protocol: DirectProxyProtocol, fields: DirectProxyFields): string {
  const config = buildDirectProxyConfigFromParts(protocol, fields.host, fields.port)
  if (fields.password && !fields.username) throw new Error('填写密码时请同时填写用户名')
  let parsed: URL
  try {
    parsed = new URL(config + fields.suffix)
    parsed.username = encodeURIComponent(fields.username)
    parsed.password = encodeURIComponent(fields.password)
  } catch {
    throw new Error('不是有效代理地址')
  }
  if (!parsed.hostname) throw new Error('缺少有效主机或端口')
  // URL removes HTTP :80 and HTTPS :443; proxy configurations need their explicit port.
  const auth = parsed.username ? `${parsed.username}${parsed.password ? `:${parsed.password}` : ''}@` : ''
  const suffix = `${parsed.pathname}${parsed.search}${parsed.hash}`.replace(/\/$/, '')
  return `${protocol}://${auth}${parsed.hostname}:${Number(fields.port)}${suffix}`
}

function parseDirectProxyLine(line: string, index: number, defaultProtocol: DirectProxyProtocol): DirectImportLineResult {
  try {
    const raw = normalizeDirectProxyConfig(line)
    const schemeMatch = /^([a-zA-Z][a-zA-Z0-9+.-]*):\/\//.exec(raw)
    const scheme = schemeMatch ? schemeMatch[1].toLowerCase() : defaultProtocol
    if (!DIRECT_PROXY_PROTOCOL_OPTIONS.some(option => option.value === scheme)) {
      throw new Error('协议不支持，仅支持 HTTP / HTTPS / SOCKS5')
    }
    const protocol = scheme as DirectProxyProtocol
    const content = schemeMatch ? raw.slice(schemeMatch[0].length) : raw
    const parts = content.split(/\s+/)
    let fields: DirectProxyFields
    let explicitName: string
    // Spreadsheet rows use four columns; URL / colon formats retain a free-form trailing name.
    if (parts.length >= 4 && parts.slice(0, 4).every(part => !part.includes(':') || /^\[[^\]]+\]$/.test(part))) {
      const candidates: DirectProxyFields[] = []
      for (let position = 0; position < 3; position += 1) {
        const endpoint = parseDirectProxyEndpoint(`${parts[position]}:${parts[position + 1]}`)
        if (!endpoint) continue
        const credentials = parts.slice(0, 4).filter((_, fieldIndex) => fieldIndex !== position && fieldIndex !== position + 1)
        candidates.push({ ...endpoint, username: credentials[0], password: credentials[1] })
      }
      fields = selectDirectProxyFields(candidates)
      explicitName = parts.slice(4).join(' ')
    } else {
      fields = parseDirectProxyFields(parts[0], Boolean(schemeMatch))
      explicitName = parts.slice(1).join(' ')
    }
    const config = normalizeDirectProxyFields(protocol, fields)
    const host = new URL(config).hostname.replace(/^\[(.*)\]$/, '$1')
    return {
      name: explicitName || resolveDirectProxyName('', protocol, host, Number(fields.port), index, ''),
      config,
    }
  } catch (error: unknown) {
    const message = error instanceof Error ? error.message : '格式无效'
    throw new Error(`第 ${index + 1} 行：${message}`)
  }
}

export function parseDirectProxyBatchText(raw: string, defaultProtocol: DirectProxyProtocol): ImportCandidate[] {
  return raw.split(/\r?\n/).flatMap((line, index) => {
    const trimmed = line.trim()
    if (!trimmed || trimmed.startsWith('#')) return []
    const result = parseDirectProxyLine(trimmed, index, defaultProtocol)
    return [{ proxyName: result.name, proxyConfig: result.config }]
  })
}

export function buildDirectImportCandidate(form: DirectImportForm): ImportCandidate {
  const serverInput = form.server.trim()
  if (!serverInput) {
    throw new Error('请输入代理地址')
  }
  if (/^[a-zA-Z][a-zA-Z0-9+.-]*:\/\//.test(serverInput)) {
    throw new Error('代理地址只需要填写主机名或 IP，不需要协议头')
  }

  const portInput = form.port.trim()
  if (!portInput) {
    throw new Error('请输入代理端口')
  }
  if (!/^\d+$/.test(portInput)) {
    throw new Error('代理端口必须为数字')
  }

  const port = Number(portInput)
  if (port < 1 || port > 65535) {
    throw new Error('代理端口必须在 1-65535 之间')
  }

  const username = form.username.trim()
  const password = form.password
  if (password && !username) {
    throw new Error('填写密码时请同时填写账号')
  }

  const auth = username
    ? `${encodeURIComponent(username)}${password ? `:${encodeURIComponent(password)}` : ''}@`
    : ''
  const rawConfig = `${form.protocol}://${auth}${formatDirectProxyHost(serverInput)}:${port}`

  let parsedURL: URL
  try {
    parsedURL = new URL(rawConfig)
  } catch {
    throw new Error('请输入有效的代理地址')
  }

  if (!parsedURL.hostname) {
    throw new Error('请输入有效的代理地址')
  }

  const normalizedServer = parsedURL.hostname.replace(/^\[(.*)\]$/, '$1')
  const normalizedConfig = normalizeDirectProxyFields(form.protocol, {
    host: normalizedServer, port: portInput, username, password, suffix: '',
  })

  return {
    proxyName: resolveDirectProxyName(form.proxyName, form.protocol, normalizedServer, port, 0, ''),
    proxyConfig: normalizedConfig,
  }
}
