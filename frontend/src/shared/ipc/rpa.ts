import {
  METHOD_RPA_TASK_CREATE,
  METHOD_RPA_TASK_DELETE,
  METHOD_RPA_TASK_ENABLED_SET,
  METHOD_RPA_TASK_LIST,
  METHOD_RPA_TASK_UPDATE,
  METHOD_RPA_WORKFLOW_CREATE,
  METHOD_RPA_WORKFLOW_LIST,
} from './envelope'
import {
  WireType,
  concatBytes,
  decodeString,
  decodeVarintField,
  encodeBoolField,
  encodeBytesField,
  encodeInt32Field,
  encodeStringField,
  readFields,
} from './protobuf'
import { decodeBrowserActionResponse } from './browser'
import { ProtoIpcClient } from './transport'

const rpaProtoClient = new ProtoIpcClient()

export type ProtoRpaTaskType = 'immediate' | 'scheduled' | 'loop'
export type ProtoRpaTaskStatus = 'pending' | 'success' | 'failed'
export type ProtoRpaInstanceRunMode = 'sequential' | 'parallel'
export type ProtoRpaIntervalUnit = 'minute' | 'hour' | 'day'

export type ProtoRpaWorkflow = {
  workflowId: string
  name: string
  remark: string
  definitionJson: string
  createdAt: string
  updatedAt: string
}

export type ProtoRpaWorkflowInput = {
  name: string
  remark: string
  definitionJson?: string
}

export type ProtoRpaTask = {
  taskId: string
  taskName: string
  workflowId: string
  remark: string
  taskType: ProtoRpaTaskType
  startTime: string
  status: ProtoRpaTaskStatus
  enabled: boolean
  profileIds: string[]
  instanceRunMode: ProtoRpaInstanceRunMode
  intervalValue: number
  intervalUnit: ProtoRpaIntervalUnit
  createdAt: string
  updatedAt: string
  lastRunAt: string
  runCount: number
}

export type ProtoRpaTaskInput = {
  taskName: string
  workflowId: string
  remark: string
  taskType: ProtoRpaTaskType
  startTime: string
  profileIds: string[]
  instanceRunMode: ProtoRpaInstanceRunMode
  intervalValue: number
  intervalUnit: ProtoRpaIntervalUnit
}

export async function listRpaWorkflows(): Promise<ProtoRpaWorkflow[]> {
  const payload = await rpaProtoClient.request(METHOD_RPA_WORKFLOW_LIST, new Uint8Array())
  return decodeRpaWorkflowListResponse(payload).workflows
}

export async function createRpaWorkflow(input: ProtoRpaWorkflowInput): Promise<ProtoRpaWorkflow | null> {
  const payload = await rpaProtoClient.request(
    METHOD_RPA_WORKFLOW_CREATE,
    encodeRpaWorkflowCreateRequest({ workflow: input }),
  )
  return decodeRpaWorkflowResponse(payload).workflow
}

export async function listRpaTasks(): Promise<ProtoRpaTask[]> {
  const payload = await rpaProtoClient.request(METHOD_RPA_TASK_LIST, new Uint8Array())
  return decodeRpaTaskListResponse(payload).tasks
}

export async function createRpaTask(input: ProtoRpaTaskInput): Promise<ProtoRpaTask | null> {
  const payload = await rpaProtoClient.request(
    METHOD_RPA_TASK_CREATE,
    encodeRpaTaskCreateRequest({ task: input }),
  )
  return decodeRpaTaskResponse(payload).task
}

export async function updateRpaTask(taskId: string, input: ProtoRpaTaskInput): Promise<ProtoRpaTask | null> {
  const payload = await rpaProtoClient.request(
    METHOD_RPA_TASK_UPDATE,
    encodeRpaTaskUpdateRequest({ taskId, task: input }),
  )
  return decodeRpaTaskResponse(payload).task
}

export async function deleteRpaTask(taskId: string): Promise<boolean> {
  const payload = await rpaProtoClient.request(METHOD_RPA_TASK_DELETE, encodeRpaTaskIDRequest({ taskId }))
  return decodeBrowserActionResponse(payload).ok
}

export async function setRpaTaskEnabled(taskId: string, enabled: boolean): Promise<ProtoRpaTask | null> {
  const payload = await rpaProtoClient.request(
    METHOD_RPA_TASK_ENABLED_SET,
    encodeRpaTaskEnabledSetRequest({ taskId, enabled }),
  )
  return decodeRpaTaskResponse(payload).task
}

export function encodeRpaWorkflowCreateRequest(message: { workflow: ProtoRpaWorkflowInput }): Uint8Array {
  return encodeBytesField(1, encodeRpaWorkflowInput(message.workflow))
}

export function encodeRpaTaskCreateRequest(message: { task: ProtoRpaTaskInput }): Uint8Array {
  return encodeBytesField(1, encodeRpaTaskInput(message.task))
}

export function encodeRpaTaskUpdateRequest(message: { taskId: string; task: ProtoRpaTaskInput }): Uint8Array {
  return concatBytes([
    encodeStringField(1, message.taskId),
    encodeBytesField(2, encodeRpaTaskInput(message.task)),
  ])
}

export function encodeRpaTaskIDRequest(message: { taskId: string }): Uint8Array {
  return encodeStringField(1, message.taskId)
}

export function encodeRpaTaskEnabledSetRequest(message: { taskId: string; enabled: boolean }): Uint8Array {
  return concatBytes([
    encodeStringField(1, message.taskId),
    encodeBoolField(2, message.enabled),
  ])
}

export function encodeRpaWorkflowInput(input: ProtoRpaWorkflowInput): Uint8Array {
  return concatBytes([
    encodeStringField(1, input.name),
    encodeStringField(2, input.remark),
    encodeStringField(3, input.definitionJson || '{}'),
  ])
}

export function encodeRpaTaskInput(input: ProtoRpaTaskInput): Uint8Array {
  return concatBytes([
    encodeStringField(1, input.taskName),
    encodeStringField(2, input.workflowId),
    encodeStringField(3, input.remark),
    encodeStringField(4, input.taskType),
    encodeStringField(5, input.startTime),
    ...encodeRepeatedStringFields(6, input.profileIds),
    encodeStringField(7, input.instanceRunMode),
    encodeInt32Field(8, input.intervalValue),
    encodeStringField(9, input.intervalUnit),
  ])
}

export function decodeRpaWorkflowListResponse(payload: Uint8Array): { workflows: ProtoRpaWorkflow[] } {
  const workflows: ProtoRpaWorkflow[] = []
  for (const field of readFields(payload)) {
    if (field.fieldNumber === 1 && field.wireType === WireType.LengthDelimited) {
      workflows.push(decodeRpaWorkflow(field.value))
    }
  }
  return { workflows }
}

export function decodeRpaWorkflowResponse(payload: Uint8Array): { workflow: ProtoRpaWorkflow | null } {
  let workflow: ProtoRpaWorkflow | null = null
  for (const field of readFields(payload)) {
    if (field.fieldNumber === 1 && field.wireType === WireType.LengthDelimited) {
      workflow = decodeRpaWorkflow(field.value)
    }
  }
  return { workflow }
}

export function decodeRpaTaskListResponse(payload: Uint8Array): { tasks: ProtoRpaTask[] } {
  const tasks: ProtoRpaTask[] = []
  for (const field of readFields(payload)) {
    if (field.fieldNumber === 1 && field.wireType === WireType.LengthDelimited) {
      tasks.push(decodeRpaTask(field.value))
    }
  }
  return { tasks }
}

export function decodeRpaTaskResponse(payload: Uint8Array): { task: ProtoRpaTask | null } {
  let task: ProtoRpaTask | null = null
  for (const field of readFields(payload)) {
    if (field.fieldNumber === 1 && field.wireType === WireType.LengthDelimited) {
      task = decodeRpaTask(field.value)
    }
  }
  return { task }
}

export function decodeRpaWorkflow(payload: Uint8Array): ProtoRpaWorkflow {
  const workflow: ProtoRpaWorkflow = {
    workflowId: '',
    name: '',
    remark: '',
    definitionJson: '{}',
    createdAt: '',
    updatedAt: '',
  }
  for (const field of readFields(payload)) {
    if (field.wireType !== WireType.LengthDelimited) continue
    const text = decodeString(field.value)
    switch (field.fieldNumber) {
      case 1:
        workflow.workflowId = text
        break
      case 2:
        workflow.name = text
        break
      case 3:
        workflow.remark = text
        break
      case 4:
        workflow.definitionJson = text
        break
      case 5:
        workflow.createdAt = text
        break
      case 6:
        workflow.updatedAt = text
        break
    }
  }
  return workflow
}

export function decodeRpaTask(payload: Uint8Array): ProtoRpaTask {
  const task: ProtoRpaTask = {
    taskId: '',
    taskName: '',
    workflowId: '',
    remark: '',
    taskType: 'immediate',
    startTime: '',
    status: 'pending',
    enabled: false,
    profileIds: [],
    instanceRunMode: 'sequential',
    intervalValue: 10,
    intervalUnit: 'minute',
    createdAt: '',
    updatedAt: '',
    lastRunAt: '',
    runCount: 0,
  }

  for (const field of readFields(payload)) {
    if (field.wireType === WireType.LengthDelimited) {
      const text = decodeString(field.value)
      switch (field.fieldNumber) {
        case 1:
          task.taskId = text
          break
        case 2:
          task.taskName = text
          break
        case 3:
          task.workflowId = text
          break
        case 4:
          task.remark = text
          break
        case 5:
          task.taskType = text as ProtoRpaTaskType
          break
        case 6:
          task.startTime = text
          break
        case 7:
          task.status = text as ProtoRpaTaskStatus
          break
        case 9:
          task.profileIds.push(text)
          break
        case 10:
          task.instanceRunMode = text as ProtoRpaInstanceRunMode
          break
        case 12:
          task.intervalUnit = text as ProtoRpaIntervalUnit
          break
        case 13:
          task.createdAt = text
          break
        case 14:
          task.updatedAt = text
          break
        case 15:
          task.lastRunAt = text
          break
      }
      continue
    }

    if (field.wireType === WireType.Varint) {
      const number = Number(decodeVarintField(field.value))
      switch (field.fieldNumber) {
        case 8:
          task.enabled = number !== 0
          break
        case 11:
          task.intervalValue = number
          break
        case 16:
          task.runCount = number
          break
      }
    }
  }

  return task
}

function encodeRepeatedStringFields(fieldNumber: number, values: string[]): Uint8Array[] {
  return values.map(value => encodeStringField(fieldNumber, value))
}
