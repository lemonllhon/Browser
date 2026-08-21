import { METHOD_APP_LEGACY_DETECT, METHOD_APP_LEGACY_TRASH } from './envelope'
import { WireType, concatBytes, decodeString, decodeVarintField, encodeStringField, readFields } from './protobuf'
import { ProtoIpcClient } from './transport'
import { decodeBrowserActionResponse } from './browser'

const legacyAppProtoClient = new ProtoIpcClient()

export type ProtoLegacyAppDetectResult = {
  found: boolean
  appPath: string
  metadataPaths: string[]
}

export async function detectLegacyAppBundle(): Promise<ProtoLegacyAppDetectResult> {
  const payload = await legacyAppProtoClient.request(METHOD_APP_LEGACY_DETECT, new Uint8Array(), 15000)
  return decodeLegacyAppDetectResult(payload)
}

export async function trashLegacyAppBundle(appPath: string, metadataPaths: string[]): Promise<boolean> {
  const payload = await legacyAppProtoClient.request(
    METHOD_APP_LEGACY_TRASH,
    encodeLegacyAppTrashRequest({ appPath, metadataPaths }),
    120000,
  )
  return decodeBrowserActionResponse(payload).ok
}

function encodeLegacyAppTrashRequest(message: { appPath: string; metadataPaths: string[] }): Uint8Array {
  const parts = [encodeStringField(1, message.appPath)]
  for (const path of message.metadataPaths) {
    parts.push(encodeStringField(2, path))
  }
  return concatBytes(parts)
}

function decodeLegacyAppDetectResult(payload: Uint8Array): ProtoLegacyAppDetectResult {
  const result: ProtoLegacyAppDetectResult = { found: false, appPath: '', metadataPaths: [] }
  for (const field of readFields(payload)) {
    if (field.wireType === WireType.LengthDelimited) {
      const text = decodeString(field.value)
      if (field.fieldNumber === 2) {
        result.appPath = text
      } else if (field.fieldNumber === 3) {
        result.metadataPaths.push(text)
      }
      continue
    }
    if (field.fieldNumber === 1 && field.wireType === WireType.Varint) {
      result.found = Number(decodeVarintField(field.value)) !== 0
    }
  }
  return result
}
