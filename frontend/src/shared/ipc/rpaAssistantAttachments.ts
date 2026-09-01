import {
  METHOD_RPA_ASSISTANT_ATTACHMENT_LIST,
  METHOD_RPA_ASSISTANT_ATTACHMENT_UPLOAD,
  METHOD_RPA_ASSISTANT_CONVERSATION_APPEND,
  METHOD_RPA_ASSISTANT_CONVERSATION_LIST,
  METHOD_RPA_ASSISTANT_IMAGE_AUTHORIZATION_ISSUE,
  METHOD_RPA_ASSISTANT_IMAGE_AUTHORIZATION_REVOKE,
} from './envelope'
import { WireType, concatBytes, decodeString, decodeVarintField, encodeBoolField, encodeBytesField, encodeStringField, readFields } from './protobuf'
import { ProtoIpcClient } from './transport'

const client = new ProtoIpcClient()

export type RpaAssistantAttachment = {
  attachmentId: string
  sessionId: string
  sourceKind: 'upload' | 'paste' | 'page_screenshot'
  displayName: string
  mime: 'image/png' | 'image/jpeg'
  width: number
  height: number
  sizeBytes: number
  sha256: string
  createdAt: string
  expiresAt: string
}

export type RpaAssistantConversationMessage = {
  messageId: string
  sessionId: string
  ordinal: number
  role: 'user' | 'assistant'
  requestKind: string
  text: string
  attachmentIds: string[]
  createdAt: string
}

export type RpaAssistantAuthorizedImage = {
  sourceKind: string
  referenceId: string
  imageSha256: string
  mime: 'image/png' | 'image/jpeg'
  width: number
  height: number
  sizeBytes: number
}

export type RpaAssistantImageAuthorization = {
  authorizationId: string
  sessionId: string
  requestId: string
  snapshotId?: string
  images: RpaAssistantAuthorizedImage[]
  expiresAt: string
}

export async function uploadRpaAssistantAttachment(input: {
  sessionId: string
  workflowId: string
  sourceKind: 'upload' | 'paste'
  displayName: string
  mime: 'image/png' | 'image/jpeg'
  imageBytes: Uint8Array
}): Promise<RpaAssistantAttachment> {
  const payload = await client.request(METHOD_RPA_ASSISTANT_ATTACHMENT_UPLOAD, concatBytes([
    encodeStringField(1, input.sessionId), encodeStringField(2, input.workflowId), encodeStringField(3, input.sourceKind),
    encodeStringField(4, input.displayName), encodeStringField(5, input.mime), encodeBytesField(6, input.imageBytes),
  ]), 30_000)
  return decodeAttachment(decodeJSONResponse(payload))
}

export async function listRpaAssistantAttachments(sessionId: string, workflowId: string): Promise<RpaAssistantAttachment[]> {
	const payload = await client.request(METHOD_RPA_ASSISTANT_ATTACHMENT_LIST, concatBytes([encodeStringField(1, sessionId), encodeStringField(3, workflowId)]))
  const value = decodeJSONResponse(payload)
  if (!Array.isArray(value)) throw new Error('Assistant attachment list is invalid.')
  return value.map(decodeAttachment)
}

export async function appendRpaAssistantConversationMessage(input: {
  sessionId: string
  role: 'user' | 'assistant'
  requestKind: string
  text: string
	attachmentIds: string[]
	workflowId: string
}): Promise<RpaAssistantConversationMessage> {
  const payload = await client.request(METHOD_RPA_ASSISTANT_CONVERSATION_APPEND, concatBytes([
    encodeStringField(1, input.sessionId), encodeStringField(2, input.role), encodeStringField(3, input.requestKind), encodeStringField(4, input.text),
		...input.attachmentIds.map(id => encodeStringField(5, id)),
		encodeStringField(6, input.workflowId),
  ]))
  return decodeMessage(decodeJSONResponse(payload))
}

export async function listRpaAssistantConversation(sessionId: string, workflowId: string): Promise<RpaAssistantConversationMessage[]> {
	const payload = await client.request(METHOD_RPA_ASSISTANT_CONVERSATION_LIST, concatBytes([encodeStringField(1, sessionId), encodeStringField(3, workflowId)]))
  const value = decodeJSONResponse(payload)
  if (!Array.isArray(value)) throw new Error('Assistant conversation list is invalid.')
  return value.map(decodeMessage)
}

export async function issueRpaAssistantImageAuthorization(input: {
  sessionId: string
  requestId: string
  snapshotId?: string
  attachmentIds: string[]
	includeScreenshot: boolean
	workflowId: string
}): Promise<RpaAssistantImageAuthorization> {
  const payload = await client.request(METHOD_RPA_ASSISTANT_IMAGE_AUTHORIZATION_ISSUE, concatBytes([
    encodeStringField(2, input.sessionId), encodeStringField(3, input.requestId), encodeStringField(4, input.snapshotId || ''),
		...input.attachmentIds.map(id => encodeStringField(5, id)), encodeBoolField(6, input.includeScreenshot),
		encodeStringField(7, input.workflowId),
  ]))
  const value = objectValue(decodeJSONResponse(payload), 'image authorization')
  const images = arrayValue(value.images, 'images').map(image => {
    const item = objectValue(image, 'authorized image')
    const mime = stringValue(item.mime, 'mime')
    if (mime !== 'image/png' && mime !== 'image/jpeg') throw new Error('Authorized image MIME is invalid.')
    return { sourceKind: stringValue(item.sourceKind, 'sourceKind'), referenceId: stringValue(item.referenceId, 'referenceId'), imageSha256: stringValue(item.imageSha256, 'imageSha256'), mime: mime as 'image/png' | 'image/jpeg', width: numberValue(item.width, 'width'), height: numberValue(item.height, 'height'), sizeBytes: numberValue(item.sizeBytes, 'sizeBytes') }
  })
  return { authorizationId: stringValue(value.authorizationId, 'authorizationId'), sessionId: stringValue(value.sessionId, 'sessionId'), requestId: stringValue(value.requestId, 'requestId'), snapshotId: typeof value.snapshotId === 'string' ? value.snapshotId : undefined, images, expiresAt: stringValue(value.expiresAt, 'expiresAt') }
}

export async function revokeRpaAssistantImageAuthorization(authorizationId: string, sessionId = '', requestId = ''): Promise<boolean> {
  const payload = await client.request(METHOD_RPA_ASSISTANT_IMAGE_AUTHORIZATION_REVOKE, concatBytes([encodeStringField(1, authorizationId), encodeStringField(2, sessionId), encodeStringField(3, requestId)]))
  for (const field of readFields(payload)) {
    if (field.fieldNumber === 3 && field.wireType === WireType.Varint) return Number(decodeVarintField(field.value)) !== 0
  }
  return false
}

function decodeAttachment(value: unknown): RpaAssistantAttachment {
  const input = objectValue(value, 'attachment')
  const sourceKind = stringValue(input.sourceKind, 'sourceKind')
  const mime = stringValue(input.mime, 'mime')
  if (sourceKind !== 'upload' && sourceKind !== 'paste' && sourceKind !== 'page_screenshot') throw new Error('Attachment source is invalid.')
  if (mime !== 'image/png' && mime !== 'image/jpeg') throw new Error('Attachment MIME is invalid.')
  return { attachmentId: stringValue(input.attachmentId, 'attachmentId'), sessionId: stringValue(input.sessionId, 'sessionId'), sourceKind, displayName: stringValue(input.displayName, 'displayName'), mime, width: numberValue(input.width, 'width'), height: numberValue(input.height, 'height'), sizeBytes: numberValue(input.sizeBytes, 'sizeBytes'), sha256: stringValue(input.sha256, 'sha256'), createdAt: stringValue(input.createdAt, 'createdAt'), expiresAt: stringValue(input.expiresAt, 'expiresAt') }
}

function decodeMessage(value: unknown): RpaAssistantConversationMessage {
  const input = objectValue(value, 'conversation message')
  const role = stringValue(input.role, 'role')
  if (role !== 'user' && role !== 'assistant') throw new Error('Conversation role is invalid.')
  return { messageId: stringValue(input.messageId, 'messageId'), sessionId: stringValue(input.sessionId, 'sessionId'), ordinal: numberValue(input.ordinal, 'ordinal'), role, requestKind: stringValue(input.requestKind, 'requestKind'), text: stringValue(input.text, 'text'), attachmentIds: arrayValue(input.attachmentIds ?? [], 'attachmentIds').map(value => stringValue(value, 'attachmentId')), createdAt: stringValue(input.createdAt, 'createdAt') }
}

function decodeJSONResponse(payload: Uint8Array): unknown {
  let version = 0
  let text = ''
  for (const field of readFields(payload)) {
    if (field.fieldNumber === 1 && field.wireType === WireType.Varint) version = Number(decodeVarintField(field.value))
    if (field.fieldNumber === 2 && field.wireType === WireType.LengthDelimited) text = decodeString(field.value)
  }
  if (version !== 1 || !text) throw new Error('Assistant JSON response is invalid.')
  return JSON.parse(text) as unknown
}

function objectValue(value: unknown, label: string): Record<string, unknown> { if (!value || typeof value !== 'object' || Array.isArray(value)) throw new Error(`${label} is invalid.`); return value as Record<string, unknown> }
function arrayValue(value: unknown, label: string): unknown[] { if (!Array.isArray(value)) throw new Error(`${label} is invalid.`); return value }
function stringValue(value: unknown, label: string): string { if (typeof value !== 'string') throw new Error(`${label} is invalid.`); return value }
function numberValue(value: unknown, label: string): number { if (typeof value !== 'number' || !Number.isFinite(value)) throw new Error(`${label} is invalid.`); return value }
