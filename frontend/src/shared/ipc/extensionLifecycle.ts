import { ProtoIpcClient, ProtoIpcError } from './transport'
import { concatBytes, decodeString, decodeVarintField, encodeBoolField, encodeBytesField, encodeStringField, readFields, WireType } from './protobuf'

export type ExtensionDecision = 'keep' | 'use-group' | 'restore' | 'skip'
export interface ExtensionPlanItem {
  extensionId: string; name: string; version: string; chromeId: string; snapshotId: string
  sourceProfileId: string; sourceProfileName: string; closedAt: string; status: string
  currentGroupId: string; currentGroupName: string; restoreSnapshotId: string; decision: string; hasData: boolean; sourceConflict: boolean
}
export interface ExtensionInitPlan { groupName: string; profileName: string; id: string; groupId: string; profileId: string; createdAt: string; status: string; items: ExtensionPlanItem[] }
export interface ExtensionSnapshotInfo { id: string; groupId: string; extensionId: string; chromeId: string; name: string; version: string; profileId: string; profileName: string; closedAt: string; parentId: string; hasData: boolean }
export interface ExtensionLifecycleInput {
  action: 'groups' | 'set-groups' | 'prepare' | 'pending' | 'resolve' | 'apply' | 'schedule' | 'capture' | 'collect' | 'select' | 'versions'
  extensionId?: string; groupId?: string; profileId?: string; planId?: string; snapshotId?: string
  groupIds?: string[]; profileIds?: string[]; sync?: boolean; decisions?: Record<string, ExtensionDecision>
}
const client = new ProtoIpcClient()

export function createExtensionRequestId(): string {
  if (typeof crypto.randomUUID === 'function') return crypto.randomUUID()
  return Array.from(crypto.getRandomValues(new Uint8Array(16)), value => value.toString(16).padStart(2, '0')).join('')
}

function decodeStrings<T extends object>(payload: Uint8Array, keys: (keyof T)[], flags: Record<number, keyof T> = {}, extraStrings: Record<number, keyof T> = {}): T {
  const result = Object.fromEntries([...keys.map(key => [key, '']), ...Object.values(flags).map(key => [key, false]), ...Object.values(extraStrings).map(key => [key, ''])]) as T
  for (const field of readFields(payload)) {
    const key = extraStrings[field.fieldNumber] ?? keys[field.fieldNumber - 1]
    if (key && field.wireType === WireType.LengthDelimited) Object.assign(result, { [key]: decodeString(field.value) })
    if (flags[field.fieldNumber] && field.wireType === WireType.Varint) Object.assign(result, { [flags[field.fieldNumber]]: decodeVarintField(field.value) !== 0n })
  }
  return result
}

export async function extensionLifecycle(input: ExtensionLifecycleInput): Promise<{ ids: string[]; plan?: ExtensionInitPlan; snapshots: ExtensionSnapshotInfo[]; headId: string; conflictIds: string[] }> {
  const payload = concatBytes([
    ...[input.action, input.extensionId, input.groupId, input.profileId, input.planId, input.snapshotId].map((value, i) => encodeStringField(i + 1, value ?? '')),
    ...(input.groupIds ?? []).map(id => encodeStringField(7, id)),
    ...(input.profileIds ?? []).map(id => encodeStringField(8, id)), encodeBoolField(9, input.sync === true),
    ...Object.entries(input.decisions ?? {}).map(([id, decision]) => encodeBytesField(10, concatBytes([encodeStringField(1, id), encodeStringField(2, decision)]))),
  ])
  let response: Uint8Array
  try { response = await client.request('trace.browser.ExtensionLifecycle', payload, 180000) }
  catch (error) { if (error instanceof ProtoIpcError && error.details) throw new Error(`${error.message}：${error.details}`); throw error }
  const result: { ids: string[]; plan?: ExtensionInitPlan; snapshots: ExtensionSnapshotInfo[]; headId: string; conflictIds: string[] } = { ids: [], snapshots: [], headId: '', conflictIds: [] }
  for (const field of readFields(response)) {
    if (field.wireType !== WireType.LengthDelimited) continue
    if (field.fieldNumber === 1) result.ids.push(decodeString(field.value))
    if (field.fieldNumber === 4) result.headId = decodeString(field.value)
    if (field.fieldNumber === 6) result.conflictIds.push(decodeString(field.value))
    if (field.fieldNumber === 3) result.snapshots.push(decodeStrings<ExtensionSnapshotInfo>(field.value, ['id', 'groupId', 'extensionId', 'chromeId', 'name', 'version', 'profileId', 'profileName', 'closedAt', 'parentId'], { 11: 'hasData' }))
    if (field.fieldNumber === 2) {
      const plan = decodeStrings<ExtensionInitPlan>(field.value, ['id', 'groupId', 'profileId', 'createdAt', 'status'], {}, { 7: 'groupName', 8: 'profileName' })
      plan.items = readFields(field.value).filter(item => item.fieldNumber === 6 && item.wireType === WireType.LengthDelimited).map(item => decodeStrings<ExtensionPlanItem>(item.value, ['extensionId', 'name', 'version', 'chromeId', 'snapshotId', 'sourceProfileId', 'sourceProfileName', 'closedAt', 'status', 'currentGroupId', 'restoreSnapshotId', 'decision'], { 13: 'hasData', 14: 'sourceConflict' }, { 15: 'currentGroupName' }))
      result.plan = plan
    }
  }
  return result
}

export async function prepareGroupExtensionPlan(groupId: string): Promise<ExtensionInitPlan> {
  const { plan } = await extensionLifecycle({ action: 'prepare', groupId })
  if (!plan) throw new Error('插件来源计划未返回')
  return plan
}
