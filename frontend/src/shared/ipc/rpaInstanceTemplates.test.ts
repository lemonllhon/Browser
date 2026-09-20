import { beforeEach, describe, expect, it, vi } from 'vitest'
import { decodeString, encodeStringField, readFields } from './protobuf'
import { createProfileFromRpaInstanceTemplate, getRpaInstanceTemplate, listRpaInstanceTemplates, saveRpaInstanceTemplate, taskInstanceTemplateIds, withTaskInstanceTemplates } from './rpaInstanceTemplates'
import { decodeRpaRunInstance } from './rpa'
import { defaultFingerprintIntent } from '../../modules/browser/utils/fingerprintSerializer'

const request = vi.hoisted(() => vi.fn())
vi.mock('./transport', () => ({ ProtoIpcClient: class { request = request } }))
beforeEach(() => request.mockReset())

describe('instance template IPC', () => {
  it('decodes the source template on each run instance and supports old records', () => {
    expect(decodeRpaRunInstance(encodeStringField(15, 'template')).instanceTemplateId).toBe('template')
    expect(decodeRpaRunInstance(new Uint8Array()).instanceTemplateId).toBe('')
  })
  it('round trips full profile configuration through the JSON protobuf field', async () => {
    const input = { name: '购物模板', remark: '美国环境', profile: { profileName: 'shop', userDataDir: '', coreId: 'core', proxyId: '', proxyConfig: '', proxyRouteId: 'route', groupId: 'group', syncGroupExtensions: true, launchArgs: ['--incognito'], tags: ['业务'], keywords: [], fingerprintIntent: defaultFingerprintIntent() } }
    request.mockResolvedValue(encodeStringField(1, JSON.stringify({ ...input, templateId: 'template-1', createdAt: '', updatedAt: '' })))
    expect((await saveRpaInstanceTemplate('', input)).profile).toEqual(input.profile)
    expect(request.mock.calls[0][0]).toBe('trace.rpa.InstanceTemplateSave')
    expect(JSON.parse(decodeString(readFields(request.mock.calls[0][1])[0].value))).toEqual({ ...input, templateId: '' })
    expect((await getRpaInstanceTemplate('template-1')).templateId).toBe('template-1')
  })
  it('uses a stable creation request ID and allows extension initialization time', async () => {
    request.mockResolvedValue(encodeStringField(1, '{"profileId":"profile"}'))
    expect((await createProfileFromRpaInstanceTemplate('template', 'request')).profileId).toBe('profile')
    expect(request.mock.calls[0][0]).toBe('trace.rpa.InstanceTemplateCreateProfile')
    expect(request.mock.calls[0][2]).toBe(180000)
    expect(JSON.parse(decodeString(readFields(request.mock.calls[0][1])[0].value))).toEqual({ templateId: 'template', requestId: 'request' })
  })
  it('surfaces malformed responses instead of pretending no templates exist', async () => {
    request.mockResolvedValue(new Uint8Array())
    await expect(listRpaInstanceTemplates()).rejects.toThrow('实例模板响应为空')
  })
  it('switches multiple template bindings while preserving unrelated settings', () => {
    const original = '{"aiTakeoverOnFailure":false,"custom":{"value":2}}'
    const template = withTaskInstanceTemplates(original, ['template-b', 'template-a', 'template-b'])
    expect(taskInstanceTemplateIds(template)).toEqual(['template-b', 'template-a'])
    expect(JSON.parse(template)).toEqual({ aiTakeoverOnFailure: false, custom: { value: 2 }, instanceTemplateIds: ['template-b', 'template-a'] })
    expect(JSON.parse(withTaskInstanceTemplates(template, []))).toEqual(JSON.parse(original))
    expect(taskInstanceTemplateIds(undefined)).toEqual([])
    expect(taskInstanceTemplateIds('{broken')).toEqual([])
    expect(taskInstanceTemplateIds('{"instanceTemplateIds":2}')).toEqual([])
  })
  it('reads legacy single selections and upgrades them on save', () => {
    const legacy = '{"instanceTemplateId":"template","aiTakeoverOnFailure":true}'
    expect(taskInstanceTemplateIds(legacy)).toEqual(['template'])
    expect(JSON.parse(withTaskInstanceTemplates(legacy, ['template', 'other']))).toEqual({ instanceTemplateIds: ['template', 'other'], aiTakeoverOnFailure: true })
    expect(JSON.parse(withTaskInstanceTemplates(legacy, []))).toEqual({ aiTakeoverOnFailure: true })
  })
})
