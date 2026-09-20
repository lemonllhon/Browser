import type { BrowserProfile, BrowserProfileInput } from '../../modules/browser/types'
import { WireType, decodeString, encodeStringField, readFields } from './protobuf'
import { ProtoIpcClient } from './transport'

export type RpaInstanceTemplate = {
  templateId: string
  name: string
  remark: string
  profile: BrowserProfileInput
  createdAt: string
  updatedAt: string
}
export type RpaInstanceTemplateInput = Pick<RpaInstanceTemplate, 'name' | 'remark' | 'profile'>

const client = new ProtoIpcClient()
async function request<T>(action: string, input: unknown = {}, timeout?: number): Promise<T> {
  const payload = await client.request(`trace.rpa.InstanceTemplate${action}`, encodeStringField(1, JSON.stringify(input)), timeout)
  const field = readFields(payload).find(item => item.fieldNumber === 1 && item.wireType === WireType.LengthDelimited)
  if (!field) throw new Error('实例模板响应为空')
  return JSON.parse(decodeString(field.value)) as T
}

export const listRpaInstanceTemplates = () => request<RpaInstanceTemplate[]>('List')
export const getRpaInstanceTemplate = (templateId: string) => request<RpaInstanceTemplate>('Get', { templateId })
export const saveRpaInstanceTemplate = (templateId: string, input: RpaInstanceTemplateInput) => request<RpaInstanceTemplate>('Save', { ...input, templateId })
export const deleteRpaInstanceTemplate = (templateId: string) => request<boolean>('Delete', { templateId })
export const createProfileFromRpaInstanceTemplate = (templateId: string, requestId: string) => request<BrowserProfile>('CreateProfile', { templateId, requestId }, 180000)

export function taskInstanceTemplateIds(configJson?: string): string[] {
  try {
    const config = JSON.parse(configJson || '{}') as Record<string, unknown> | null
    if (!config || typeof config !== 'object') return []
    const value = 'instanceTemplateIds' in config ? config.instanceTemplateIds : [config.instanceTemplateId]
    return Array.isArray(value) ? Array.from(new Set(value.filter((id): id is string => typeof id === 'string' && !!id.trim()).map(id => id.trim()))) : []
  } catch { return [] }
}

export function withTaskInstanceTemplates(configJson: string, templateIds: string[]): string {
  const parsed: unknown = JSON.parse(configJson || '{}')
  const config: Record<string, unknown> = parsed && typeof parsed === 'object' && !Array.isArray(parsed) ? { ...parsed } : {}
  delete config.instanceTemplateId
  const ids = Array.from(new Set(templateIds.map(id => id.trim()).filter(Boolean)))
  if (ids.length) config.instanceTemplateIds = ids
  else delete config.instanceTemplateIds
  return JSON.stringify(config)
}
