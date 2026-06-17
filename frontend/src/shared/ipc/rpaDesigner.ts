import {
  METHOD_RPA_DESIGNER_SELECTOR_RESULT_GET,
  METHOD_RPA_DESIGNER_SELECTOR_START,
  METHOD_RPA_DESIGNER_SELECTOR_STOP,
  METHOD_RPA_DESIGNER_SESSION_START,
  METHOD_RPA_DESIGNER_WINDOW_OPEN,
} from './envelope'
import {
  WireType,
  concatBytes,
  decodeString,
  decodeVarintField,
  encodeStringField,
  readFields,
} from './protobuf'
import { decodeBrowserActionResponse } from './browser'
import { ProtoIpcClient } from './transport'

const rpaDesignerProtoClient = new ProtoIpcClient()

export type ProtoRpaDesignerSessionStartInput = {
  profileId: string
  targetUrl: string
}

export type ProtoRpaDesignerProfileInput = {
  profileId: string
}

export type ProtoRpaDesignerWindowOpenInput = {
  workflowId: string
}

export type ProtoRpaDesignerSessionInfo = {
  profileId: string
  profileName: string
  debugPort: number
  targetId: string
  targetUrl: string
  title: string
  connected: boolean
  selectorActive: boolean
}

export type ProtoRpaElementSelectorResult = {
  picked: boolean
  tagName: string
  text: string
  cssSelector: string
  xpath: string
  attributes: Record<string, string>
  frameUrl: string
  pageUrl: string
  pageTitle: string
  boundingRect: Record<string, number | string>
}

export async function openRpaDesignerWindow(workflowId = ''): Promise<boolean> {
  const payload = await rpaDesignerProtoClient.request(
    METHOD_RPA_DESIGNER_WINDOW_OPEN,
    encodeRpaDesignerWindowOpenRequest({ workflowId }),
  )
  return decodeBrowserActionResponse(payload).ok
}

export async function startRpaDesignerSession(input: ProtoRpaDesignerSessionStartInput): Promise<ProtoRpaDesignerSessionInfo> {
  const payload = await rpaDesignerProtoClient.request(
    METHOD_RPA_DESIGNER_SESSION_START,
    encodeRpaDesignerSessionStartRequest(input),
    30000,
  )
  return decodeRpaDesignerSessionInfo(payload)
}

export async function startRpaElementSelector(profileId: string): Promise<ProtoRpaDesignerSessionInfo> {
  const payload = await rpaDesignerProtoClient.request(
    METHOD_RPA_DESIGNER_SELECTOR_START,
    encodeRpaDesignerProfileRequest({ profileId }),
  )
  return decodeRpaDesignerSessionInfo(payload)
}

export async function getRpaElementSelectorResult(profileId: string): Promise<ProtoRpaElementSelectorResult> {
  const payload = await rpaDesignerProtoClient.request(
    METHOD_RPA_DESIGNER_SELECTOR_RESULT_GET,
    encodeRpaDesignerProfileRequest({ profileId }),
  )
  return decodeRpaElementSelectorResult(payload)
}

export async function stopRpaElementSelector(profileId: string): Promise<ProtoRpaDesignerSessionInfo> {
  const payload = await rpaDesignerProtoClient.request(
    METHOD_RPA_DESIGNER_SELECTOR_STOP,
    encodeRpaDesignerProfileRequest({ profileId }),
  )
  return decodeRpaDesignerSessionInfo(payload)
}

export function encodeRpaDesignerWindowOpenRequest(message: ProtoRpaDesignerWindowOpenInput): Uint8Array {
  return encodeStringField(1, message.workflowId)
}

export function encodeRpaDesignerSessionStartRequest(message: ProtoRpaDesignerSessionStartInput): Uint8Array {
  return concatBytes([
    encodeStringField(1, message.profileId),
    encodeStringField(2, message.targetUrl),
  ])
}

export function encodeRpaDesignerProfileRequest(message: ProtoRpaDesignerProfileInput): Uint8Array {
  return encodeStringField(1, message.profileId)
}

export function decodeRpaDesignerSessionInfo(payload: Uint8Array): ProtoRpaDesignerSessionInfo {
  const result: ProtoRpaDesignerSessionInfo = {
    profileId: '',
    profileName: '',
    debugPort: 0,
    targetId: '',
    targetUrl: '',
    title: '',
    connected: false,
    selectorActive: false,
  }

  for (const field of readFields(payload)) {
    if (field.wireType === WireType.LengthDelimited) {
      const text = decodeString(field.value)
      switch (field.fieldNumber) {
        case 1:
          result.profileId = text
          break
        case 2:
          result.profileName = text
          break
        case 4:
          result.targetId = text
          break
        case 5:
          result.targetUrl = text
          break
        case 6:
          result.title = text
          break
      }
      continue
    }

    if (field.wireType === WireType.Varint) {
      const value = Number(decodeVarintField(field.value))
      switch (field.fieldNumber) {
        case 3:
          result.debugPort = value
          break
        case 7:
          result.connected = value !== 0
          break
        case 8:
          result.selectorActive = value !== 0
          break
      }
    }
  }

  return result
}

export function decodeRpaElementSelectorResult(payload: Uint8Array): ProtoRpaElementSelectorResult {
  const result: ProtoRpaElementSelectorResult = {
    picked: false,
    tagName: '',
    text: '',
    cssSelector: '',
    xpath: '',
    attributes: {},
    frameUrl: '',
    pageUrl: '',
    pageTitle: '',
    boundingRect: {},
  }

  for (const field of readFields(payload)) {
    if (field.fieldNumber === 1 && field.wireType === WireType.Varint) {
      result.picked = Number(decodeVarintField(field.value)) !== 0
      continue
    }

    if (field.fieldNumber === 6 && field.wireType === WireType.LengthDelimited) {
      const entry = decodeRpaStringMapEntry(field.value)
      if (entry.key) result.attributes[entry.key] = entry.value
      continue
    }

    if (field.wireType === WireType.LengthDelimited) {
      const text = decodeString(field.value)
      switch (field.fieldNumber) {
        case 2:
          result.tagName = text
          break
        case 3:
          result.text = text
          break
        case 4:
          result.cssSelector = text
          break
        case 5:
          result.xpath = text
          break
        case 7:
          result.frameUrl = text
          break
        case 8:
          result.pageUrl = text
          break
        case 9:
          result.pageTitle = text
          break
        case 10:
          result.boundingRect = parseBoundingRect(text)
          break
      }
    }
  }

  return result
}

function decodeRpaStringMapEntry(payload: Uint8Array): { key: string; value: string } {
  const result = { key: '', value: '' }
  for (const field of readFields(payload)) {
    if (field.wireType !== WireType.LengthDelimited) continue
    const text = decodeString(field.value)
    if (field.fieldNumber === 1) result.key = text
    if (field.fieldNumber === 2) result.value = text
  }
  return result
}

function parseBoundingRect(text: string): Record<string, number | string> {
  if (!text) return {}
  try {
    const value = JSON.parse(text)
    if (!value || typeof value !== 'object' || Array.isArray(value)) return {}
    return value as Record<string, number | string>
  } catch {
    return {}
  }
}
