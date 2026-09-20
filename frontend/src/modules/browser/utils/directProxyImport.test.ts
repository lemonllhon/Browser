import { describe, expect, it } from 'vitest'
import {
  INITIAL_DIRECT_IMPORT_FORM,
  buildDirectImportCandidate,
  parseDirectProxyBatchText,
  parseDirectProxyConfig,
} from './directProxyImport'
import type { DirectProxyProtocol } from './directProxyImport'

const protocols: DirectProxyProtocol[] = ['http', 'https', 'socks5']

describe.each(protocols)('batch %s proxies', protocol => {
  it.each([
    '192.0.2.1:8080:alice:secret',
    'alice:secret:192.0.2.1:8080',
    'alice:192.0.2.1:8080:secret',
    'alice:secret@192.0.2.1:8080',
    '192.0.2.1:8080@alice:secret',
    '192.0.2.1 8080 alice secret',
    'alice secret 192.0.2.1 8080',
    'alice 192.0.2.1 8080 secret',
    '192.0.2.1\t8080\talice\tsecret',
  ])('recognizes credentials in %s with and without a scheme', line => {
    for (const input of [line, `${protocol}://${line}`]) {
      expect(parseDirectProxyBatchText(`${input} 节点 A`, protocol)).toEqual([{
        proxyName: '节点 A',
        proxyConfig: `${protocol}://alice:secret@192.0.2.1:8080`,
      }])
    }
  })

  it.each([
    '[2001:db8::1]:8080:alice:secret',
    'alice:secret:[2001:db8::1]:8080',
    'alice:[2001:db8::1]:8080:secret',
    'alice:secret@[2001:db8::1]:8080',
    '[2001:db8::1]:8080@alice:secret',
    '[2001:db8::1] 8080 alice secret',
  ])('keeps IPv6 intact in %s', line => {
    const [proxy] = parseDirectProxyBatchText(line, protocol)
    expect(proxy.proxyConfig).toBe(`${protocol}://alice:secret@[2001:db8::1]:8080`)
    expect(parseDirectProxyConfig(proxy.proxyConfig)).toEqual({
      protocol, server: '2001:db8::1', port: '8080', username: 'alice', password: 'secret',
    })
  })

  it.each([
    ['alice:1234@proxy.example.com:8080', 'alice', '1234'],
    ['proxy.example.com:8080@alice:1234', 'alice', '1234'],
    ['alice:1234:proxy.example.com:8080', 'alice', '1234'],
    ['proxy.example.com:8080:alice:1234', 'alice', '1234'],
    ['1234:secret:proxy.example.com:8080', '1234', 'secret'],
    ['proxy.example.com:8080:alice:p:a:ss', 'alice', 'p:a:ss'],
    ['alice:p:a:ss:proxy.example.com:8080', 'alice', 'p:a:ss'],
    ['alice:proxy.example.com:8080:p:a:ss', 'alice', 'p:a:ss'],
    ['proxy.example.com:8080:alice:pa@ss/#?%word', 'alice', 'pa@ss/#?%word'],
    ['proxy.example.com:8080:alice:p%40ss', 'alice', 'p%40ss'],
    ['proxy.example.com:8080:alice:pa]ss', 'alice', 'pa]ss'],
    ['alice:pa[ss:proxy.example.com:8080', 'alice', 'pa[ss'],
    ['proxy.example.com:8080:alice:pa[s:s]', 'alice', 'pa[s:s]'],
    ['%20alice%20:secret@proxy.example.com:8080', ' alice ', 'secret'],
    ['alice@example.com:pa@ss/#?%word@proxy.example.com:8080', 'alice@example.com', 'pa@ss/#?%word'],
    ['alice%40example.com:pa%3Ass%40%2F%23%3F%25@proxy.example.com:8080', 'alice@example.com', 'pa:ss@/#?%'],
    ['proxy.example.com:8080@alice@example.com:pa@ss/#?%word', 'alice@example.com', 'pa@ss/#?%word'],
    ['proxy.example.com:8080:账号:密码', '账号', '密码'],
  ])('preserves credentials in %s', (line, username, password) => {
    const [proxy] = parseDirectProxyBatchText(line, protocol)
    expect(parseDirectProxyConfig(proxy.proxyConfig)).toEqual({
      protocol, server: 'proxy.example.com', port: '8080', username, password,
    })
  })

  it('retains anonymous proxies and optional passwords', () => {
    const proxies = parseDirectProxyBatchText('localhost:1080\nlocalhost:1080:alice\nalice@localhost:1080', protocol)
    expect(proxies.map(proxy => proxy.proxyConfig)).toEqual([
      `${protocol}://localhost:1080`, `${protocol}://alice@localhost:1080`, `${protocol}://alice@localhost:1080`,
    ])
    expect(proxies[0].proxyName).toBe(`${protocol.toUpperCase()}-localhost:1080`)
  })
})

describe('direct proxy import validation and compatibility', () => {
  it('honors explicit protocols, aliases and case in a mixed batch', () => {
    const proxies = parseDirectProxyBatchText([
      'HTTP://alice:secret@192.0.2.1:8080',
      'https://alice:secret:192.0.2.1:8080',
      'SOCKS://192.0.2.1:8080:alice:secret',
      'socket://192.0.2.1:8080@alice:secret',
      '192.0.2.1:8080',
    ].join('\n'), 'socks5')
    expect(proxies.map(proxy => parseDirectProxyConfig(proxy.proxyConfig).protocol))
      .toEqual(['http', 'https', 'socks5', 'socks5', 'socks5'])
  })

  it.each([['http', '80'], ['https', '443']] as const)('preserves the %s default port %s across import and editing', (protocol, port) => {
    const [batch] = parseDirectProxyBatchText(`${protocol}://alice:secret@192.0.2.1:${port}`, 'socks5')
    const single = buildDirectImportCandidate({
      ...INITIAL_DIRECT_IMPORT_FORM, protocol, server: '192.0.2.1', port, username: 'alice', password: 'secret',
    })
    expect(batch.proxyConfig).toBe(`${protocol}://alice:secret@192.0.2.1:${port}`)
    expect(single).toEqual(batch)
    expect(parseDirectProxyConfig(batch.proxyConfig).port).toBe(port)
  })

  it('preserves URL paths, queries and fragments', () => {
    const [proxy] = parseDirectProxyBatchText('https://alice:secret@proxy.example.com:443/path?key=value#node Node name', 'http')
    expect(proxy).toEqual({
      proxyName: 'Node name', proxyConfig: 'https://alice:secret@proxy.example.com:443/path?key=value#node',
    })
  })

  it('keeps standard URL authority unambiguous even when the username resembles a host', () => {
    const [proxy] = parseDirectProxyBatchText('http://account.example.com:1234@proxy.example.com:8080', 'http')
    expect(parseDirectProxyConfig(proxy.proxyConfig)).toEqual({
      protocol: 'http', server: 'proxy.example.com', port: '8080', username: 'account.example.com', password: '1234',
    })
  })

  it('does not confuse @ in URL paths with the authentication separator', () => {
    const [proxy] = parseDirectProxyBatchText('http://alice:secret@proxy.example.com:8080/path@name?email=a@b#node', 'http')
    expect(proxy.proxyConfig).toBe('http://alice:secret@proxy.example.com:8080/path@name?email=a@b#node')
  })

  it('ignores blank lines and comments while reporting the original line number', () => {
    expect(parseDirectProxyBatchText('\n# comment\r\n', 'http')).toEqual([])
    expect(() => parseDirectProxyBatchText('# comment\r\n\r\n192.0.2.1:8080\r\ninvalid', 'http'))
      .toThrow('第 4 行')
  })

  it.each([
    '192.0.2.1:0:alice:secret',
    'alice:secret:192.0.2.1:65536',
    '192.0.2.1:not-a-port:alice:secret',
    'alice:secret@192.0.2.1',
    '192.0.2.1:8080::secret',
    'socks4://192.0.2.1:8080',
    'http://[broken]:8080',
  ])('rejects invalid proxy %s', line => {
    expect(() => parseDirectProxyBatchText(line, 'http')).toThrow('第 1 行')
  })

  it.each([
    'proxy.example.com:8080:account.example.com:1234',
    'proxy.example.com:8080@account.example.com:1234',
    'proxy.example.com 8080 account.example.com 1234',
  ])('reports ambiguous fields instead of silently changing credentials: %s', line => {
    expect(() => parseDirectProxyBatchText(line, 'http')).toThrow('无法确定')
  })
})
