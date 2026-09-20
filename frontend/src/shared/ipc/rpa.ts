import {
  METHOD_RPA_TASK_CREATE,
  METHOD_RPA_TASK_DELETE,
  METHOD_RPA_TASK_ENABLED_SET,
  METHOD_RPA_TASK_LIST,
  METHOD_RPA_TASK_RUN_NOW,
  METHOD_RPA_TASK_UPDATE,
  METHOD_RPA_SCHEDULER_GET,
  METHOD_RPA_SCHEDULER_SAVE,
  METHOD_RPA_RUN_LIST,
  METHOD_RPA_WORKFLOW_CREATE,
  METHOD_RPA_WORKFLOW_DELETE,
  METHOD_RPA_WORKFLOW_LIST,
  METHOD_RPA_WORKFLOW_UPDATE,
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
  encodeInt64Field,
} from './protobuf'
import { decodeBrowserActionResponse } from './browser'
import { ProtoIpcClient } from './transport'

const rpaProtoClient = new ProtoIpcClient()

export type ProtoRpaTaskType = 'immediate' | 'scheduled' | 'loop'
export type ProtoRpaTaskStatus = 'pending' | 'success' | 'failed'
export type ProtoRpaRunStatus = 'running' | 'success' | 'failed' | 'partial_failed' | 'cancelled'
export type ProtoRpaRunTriggerType = 'manual' | 'scheduled' | 'loop' | 'retry'
export type ProtoRpaInstanceRunMode = 'sequential' | 'parallel'
export type ProtoRpaIntervalUnit = 'minute' | 'hour' | 'day'

export type ProtoRpaWorkflow = {
  workflowId: string
  name: string
  remark: string
  definitionJson: string
  createdAt: string
  updatedAt: string
  revision: number
}

export type ProtoRpaWorkflowInput = {
  name: string
  remark: string
  definitionJson?: string
  expectedRevision?: number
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
  configJson: string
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
  configJson?: string
}

export type ProtoRpaRunInstance = {
  instanceTemplateId?: string
  runInstanceId: string
  runId: string
  profileId: string
  sortOrder: number
  status: ProtoRpaRunStatus
  startedAt: string
  endedAt: string
  durationMs: number
  error: string
  createdAt: string
  designerRunId: string
  designerStatus: string
  designerStepCount: number
  retryCount: number
}

export type ProtoRpaRun = {
  runId: string
  taskId: string
  taskName: string
  workflowId: string
  triggerType: ProtoRpaRunTriggerType
  instanceRunMode: ProtoRpaInstanceRunMode
  status: ProtoRpaRunStatus
  startedAt: string
  endedAt: string
  durationMs: number
  error: string
  createdAt: string
  instances: ProtoRpaRunInstance[]
}

export type ProtoRpaTaskRunNowResult = {
  task: ProtoRpaTask | null
  run: ProtoRpaRun | null
}

export type ProtoRpaSchedulerPolicy = {
  maxConcurrentTasks: number
  maxConcurrentPlans: number
  maxRetryCount: number
  retryBackoffSeconds: number
  missedWindowGraceSeconds: number
  compensateMissedWindows: boolean
  updatedAt: string
}

export type ProtoRpaSchedulerTargetState = {
  targetType: 'rpa-task' | 'designer-plan' | string
  targetId: string
  nextRunAt: string
  running: boolean
  lastStartedAt: string
  lastFinishedAt: string
  lastError: string
  lastErrorAt: string
  retryCount: number
  lastRunId: string
  lastScheduleKey: string
  updatedAt: string
}

export type ProtoRpaSchedulerSnapshot = {
  policy: ProtoRpaSchedulerPolicy
  states: ProtoRpaSchedulerTargetState[]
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

export async function updateRpaWorkflow(workflowId: string, input: ProtoRpaWorkflowInput): Promise<ProtoRpaWorkflow | null> {
  const payload = await rpaProtoClient.request(
    METHOD_RPA_WORKFLOW_UPDATE,
    encodeRpaWorkflowUpdateRequest({ workflowId, workflow: input }),
  )
  return decodeRpaWorkflowResponse(payload).workflow
}

export async function deleteRpaWorkflow(workflowId: string): Promise<boolean> {
  const payload = await rpaProtoClient.request(METHOD_RPA_WORKFLOW_DELETE, encodeRpaWorkflowIDRequest({ workflowId }))
  return decodeBrowserActionResponse(payload).ok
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

export async function runRpaTaskNow(taskId: string): Promise<ProtoRpaTaskRunNowResult> {
  const payload = await rpaProtoClient.request(METHOD_RPA_TASK_RUN_NOW, encodeRpaTaskIDRequest({ taskId }), 120000)
  return decodeRpaTaskRunNowResponse(payload)
}

export async function listRpaRuns(taskId: string, limit = 20): Promise<ProtoRpaRun[]> {
  const payload = await rpaProtoClient.request(METHOD_RPA_RUN_LIST, encodeRpaRunListRequest({ taskId, limit }))
  return decodeRpaRunListResponse(payload).runs
}

export async function getRpaSchedulerSnapshot(): Promise<ProtoRpaSchedulerSnapshot> {
  const payload = await rpaProtoClient.request(METHOD_RPA_SCHEDULER_GET, new Uint8Array())
  return normalizeRpaSchedulerSnapshot(parseRpaJsonResponse<Partial<ProtoRpaSchedulerSnapshot>>(payload, {}))
}

export async function saveRpaSchedulerPolicy(policy: Partial<ProtoRpaSchedulerPolicy>): Promise<ProtoRpaSchedulerSnapshot> {
  const payload = await rpaProtoClient.request(
    METHOD_RPA_SCHEDULER_SAVE,
    encodeRpaSchedulerPolicyRequest({ policyJson: JSON.stringify(policy || {}) }),
  )
  return normalizeRpaSchedulerSnapshot(parseRpaJsonResponse<Partial<ProtoRpaSchedulerSnapshot>>(payload, {}))
}

export function encodeRpaWorkflowCreateRequest(message: { workflow: ProtoRpaWorkflowInput }): Uint8Array {
  return encodeBytesField(1, encodeRpaWorkflowInput(message.workflow))
}

export function encodeRpaWorkflowUpdateRequest(message: { workflowId: string; workflow: ProtoRpaWorkflowInput }): Uint8Array {
  return concatBytes([
    encodeStringField(1, message.workflowId),
    encodeBytesField(2, encodeRpaWorkflowInput(message.workflow)),
    encodeInt64Field(3, Math.trunc(message.workflow.expectedRevision ?? 0)),
    encodeBoolField(4, message.workflow.expectedRevision !== undefined),
  ])
}

export function encodeRpaWorkflowIDRequest(message: { workflowId: string }): Uint8Array {
  return encodeStringField(1, message.workflowId)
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

export function encodeRpaRunListRequest(message: { taskId: string; limit?: number }): Uint8Array {
  return concatBytes([
    encodeStringField(1, message.taskId),
    encodeInt32Field(2, message.limit ?? 20),
  ])
}

export function encodeRpaSchedulerPolicyRequest(message: { policyJson: string }): Uint8Array {
  return encodeStringField(1, message.policyJson)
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
    encodeStringField(10, input.configJson ?? ''),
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

export function decodeRpaRunListResponse(payload: Uint8Array): { runs: ProtoRpaRun[] } {
  const runs: ProtoRpaRun[] = []
  for (const field of readFields(payload)) {
    if (field.fieldNumber === 1 && field.wireType === WireType.LengthDelimited) {
      runs.push(decodeRpaRun(field.value))
    }
  }
  return { runs }
}

export function decodeRpaTaskRunNowResponse(payload: Uint8Array): ProtoRpaTaskRunNowResult {
  const result: ProtoRpaTaskRunNowResult = {
    task: null,
    run: null,
  }
  for (const field of readFields(payload)) {
    if (field.wireType !== WireType.LengthDelimited) continue
    if (field.fieldNumber === 1) result.task = decodeRpaTask(field.value)
    if (field.fieldNumber === 2) result.run = decodeRpaRun(field.value)
  }
  return result
}

export function decodeRpaWorkflow(payload: Uint8Array): ProtoRpaWorkflow {
  const workflow: ProtoRpaWorkflow = {
    workflowId: '',
    name: '',
    remark: '',
    definitionJson: '{}',
    createdAt: '',
    updatedAt: '',
    revision: 0,
  }
  for (const field of readFields(payload)) {
    if (field.fieldNumber === 7) {
      if (field.wireType === WireType.Varint) {
        workflow.revision = Number(decodeVarintField(field.value))
      }
      continue
    }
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
    configJson: '{}',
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
        case 17:
          task.configJson = text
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

export function decodeRpaRun(payload: Uint8Array): ProtoRpaRun {
  const run: ProtoRpaRun = {
    runId: '',
    taskId: '',
    taskName: '',
    workflowId: '',
    triggerType: 'manual',
    instanceRunMode: 'sequential',
    status: 'running',
    startedAt: '',
    endedAt: '',
    durationMs: 0,
    error: '',
    createdAt: '',
    instances: [],
  }

  for (const field of readFields(payload)) {
    if (field.wireType === WireType.LengthDelimited) {
      if (field.fieldNumber === 13) {
        run.instances.push(decodeRpaRunInstance(field.value))
        continue
      }
      const text = decodeString(field.value)
      switch (field.fieldNumber) {
        case 1:
          run.runId = text
          break
        case 2:
          run.taskId = text
          break
        case 3:
          run.taskName = text
          break
        case 4:
          run.workflowId = text
          break
        case 5:
          run.triggerType = text as ProtoRpaRunTriggerType
          break
        case 6:
          run.instanceRunMode = text as ProtoRpaInstanceRunMode
          break
        case 7:
          run.status = text as ProtoRpaRunStatus
          break
        case 8:
          run.startedAt = text
          break
        case 9:
          run.endedAt = text
          break
        case 11:
          run.error = text
          break
        case 12:
          run.createdAt = text
          break
      }
      continue
    }

    if (field.wireType === WireType.Varint && field.fieldNumber === 10) {
      run.durationMs = Number(decodeVarintField(field.value))
    }
  }

  return run
}

export function decodeRpaRunInstance(payload: Uint8Array): ProtoRpaRunInstance {
  const instance: ProtoRpaRunInstance = {
    instanceTemplateId: '',
    runInstanceId: '',
    runId: '',
    profileId: '',
    sortOrder: 0,
    status: 'running',
    startedAt: '',
    endedAt: '',
    durationMs: 0,
    error: '',
    createdAt: '',
    designerRunId: '',
    designerStatus: '',
    designerStepCount: 0,
    retryCount: 0,
  }

  for (const field of readFields(payload)) {
    if (field.wireType === WireType.LengthDelimited) {
      const text = decodeString(field.value)
      switch (field.fieldNumber) {
        case 1:
          instance.runInstanceId = text
          break
        case 2:
          instance.runId = text
          break
        case 3:
          instance.profileId = text
          break
        case 5:
          instance.status = text as ProtoRpaRunStatus
          break
        case 6:
          instance.startedAt = text
          break
        case 7:
          instance.endedAt = text
          break
        case 9:
          instance.error = text
          break
        case 10:
          instance.createdAt = text
          break
        case 11:
          instance.designerRunId = text
          break
        case 12:
          instance.designerStatus = text
          break
        case 15:
          instance.instanceTemplateId = text
          break
      }
      continue
    }

    if (field.wireType === WireType.Varint) {
      const number = Number(decodeVarintField(field.value))
      if (field.fieldNumber === 4) instance.sortOrder = number
      if (field.fieldNumber === 8) instance.durationMs = number
      if (field.fieldNumber === 13) instance.designerStepCount = number
      if (field.fieldNumber === 14) instance.retryCount = number
    }
  }

  return instance
}

function parseRpaJsonResponse<T>(payload: Uint8Array, fallback: T): T {
  let resultJson = ''
  for (const field of readFields(payload)) {
    if (field.fieldNumber === 1 && field.wireType === WireType.LengthDelimited) {
      resultJson = decodeString(field.value)
      break
    }
  }
  if (!resultJson) return fallback
  try {
    return JSON.parse(resultJson) as T
  } catch {
    return fallback
  }
}

function normalizeRpaSchedulerSnapshot(value: Partial<ProtoRpaSchedulerSnapshot>): ProtoRpaSchedulerSnapshot {
  const states = Array.isArray(value.states) ? value.states.map(normalizeRpaSchedulerTargetState) : []
  return {
    policy: normalizeRpaSchedulerPolicy(value.policy),
    states,
  }
}

function normalizeRpaSchedulerPolicy(value: unknown): ProtoRpaSchedulerPolicy {
  const raw = value && typeof value === 'object' && !Array.isArray(value) ? value as Partial<ProtoRpaSchedulerPolicy> : {}
  return {
    maxConcurrentTasks: Number(raw.maxConcurrentTasks || 2),
    maxConcurrentPlans: Number(raw.maxConcurrentPlans || 2),
    maxRetryCount: Number(raw.maxRetryCount ?? 1),
    retryBackoffSeconds: Number(raw.retryBackoffSeconds || 30),
    missedWindowGraceSeconds: Number(raw.missedWindowGraceSeconds || 300),
    compensateMissedWindows: raw.compensateMissedWindows !== false,
    updatedAt: typeof raw.updatedAt === 'string' ? raw.updatedAt : '',
  }
}

function normalizeRpaSchedulerTargetState(value: Partial<ProtoRpaSchedulerTargetState>): ProtoRpaSchedulerTargetState {
  return {
    targetType: typeof value.targetType === 'string' ? value.targetType : '',
    targetId: typeof value.targetId === 'string' ? value.targetId : '',
    nextRunAt: typeof value.nextRunAt === 'string' ? value.nextRunAt : '',
    running: Boolean(value.running),
    lastStartedAt: typeof value.lastStartedAt === 'string' ? value.lastStartedAt : '',
    lastFinishedAt: typeof value.lastFinishedAt === 'string' ? value.lastFinishedAt : '',
    lastError: typeof value.lastError === 'string' ? value.lastError : '',
    lastErrorAt: typeof value.lastErrorAt === 'string' ? value.lastErrorAt : '',
    retryCount: Number(value.retryCount || 0),
    lastRunId: typeof value.lastRunId === 'string' ? value.lastRunId : '',
    lastScheduleKey: typeof value.lastScheduleKey === 'string' ? value.lastScheduleKey : '',
    updatedAt: typeof value.updatedAt === 'string' ? value.updatedAt : '',
  }
}

function encodeRepeatedStringFields(fieldNumber: number, values: string[]): Uint8Array[] {
  return values.map(value => encodeStringField(fieldNumber, value))
}
