import type { LucideIcon } from 'lucide-react'
import type {
  ProtoRpaDesignerRecorderEvent,
  ProtoRpaDesignerSessionInfo,
  ProtoRpaDesignerWorkflowVersionItem,
} from '../../../../../shared/backend/client'
import type { DesignerPackageImportItem } from '../packages/types'
import type { DesignerPlanImportItem } from '../plans/types'
import type { DesignerWorkflowTemplateKind, WorkflowDefinition } from '../model/types'

export type DesignerWorkflowImportItem = {
  sourceWorkflowId?: string
  name: string
  remark: string
  definitionJson: string
}

export type DesignerWorkflowVersionImportItem = {
  sourceVersionId?: string
  workflowId?: string
  versionNo: number
  name: string
  remark: string
  status: ProtoRpaDesignerWorkflowVersionItem['status']
  definitionJson: string
  sourceOriginVersionId?: string
  createdAt?: string
}

export type DesignerBundleImportItem = DesignerWorkflowImportItem & {
  packages: DesignerPackageImportItem[]
  plans: DesignerPlanImportItem[]
  versions: DesignerWorkflowVersionImportItem[]
  storage: Record<string, unknown> | null
  settings: Record<string, unknown> | null
}

export type DesignerWorkflowTemplateItem = {
  key: string
  title: string
  description: string
  category: string
  icon: LucideIcon
  tags: string[]
  kind: DesignerWorkflowTemplateKind
  createDefinition?: () => WorkflowDefinition
}

export type RecorderState = {
  profileId: string
  session: ProtoRpaDesignerSessionInfo | null
  active: boolean
  restoreRequested: boolean
  events: ProtoRpaDesignerRecorderEvent[]
  appliedEventIds: string[]
}
