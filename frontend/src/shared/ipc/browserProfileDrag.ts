import { WireType, decodeString, encodeStringField, readFields } from './protobuf'
import { ProtoIpcClient, ProtoIpcError } from './transport'

export type BrowserProfileDragTarget = {
  groupId?: string
  proxyId?: string
  coreId?: string
}

export type BrowserProfileDragResult = {
  profileId: string
  profileName: string
  warnings?: string[]
}

const client = new ProtoIpcClient()
let endpoint: Promise<number> | undefined

async function request<Result>(method: string, input: unknown, timeout?: number): Promise<Result> {
  let payload: Uint8Array
  try {
    payload = await client.request(`trace.browser.ProfileDrag${method}`, encodeStringField(1, JSON.stringify(input)), timeout)
  } catch (error) {
    if (error instanceof ProtoIpcError && error.details) throw new Error(error.details)
    throw error
  }
  const field = readFields(payload).find(item => item.fieldNumber === 1 && item.wireType === WireType.LengthDelimited)
  if (!field) throw new Error('实例拖拷响应为空')
  return JSON.parse(decodeString(field.value)) as Result
}

export function getBrowserProfileDragEndpoint(): Promise<number> {
  endpoint ??= request<{ port: number }>('Endpoint', {}).then(({ port }) => {
    if (!Number.isInteger(port) || port < 1 || port > 65535) {
      throw new Error('实例拖拷服务地址无效')
    }
    return port
  }).catch(error => {
    endpoint = undefined
    throw error
  })
  return endpoint
}

export function offerBrowserProfileDrag(profileId: string, key: string) {
  return request<Record<string, never>>('Offer', { profileId, key })
}

export function importBrowserProfileDrag(token: string, target: BrowserProfileDragTarget) {
  return request<BrowserProfileDragResult>('Import', { token, target }, 600000)
}
