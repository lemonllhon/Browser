import type { WorkflowDefinition, WorkflowNodeConfig } from '../../../rpa/types'

export type {
  BlockGroupKey,
  RpaBlockType,
  WorkflowDefinition,
  WorkflowEdge,
  WorkflowEdgePathStrategy,
  WorkflowEdgeType,
  WorkflowNode,
  WorkflowNodeConfig,
} from '../../../rpa/types'

export type StorageVariableRow = {
  id: string
  key: string
  valueText: string
}

export type EcommerceCaptureWizardConfig = {
  listMatchPattern: string
  scrollRepeat: number
  scrollY: number
  scrollWait: number
  poolId: string
  listItemSelector: string
  detailLinkSelector: string
  listTitleSelector: string
  listPriceSelector: string
  listSalesSelector: string
  detailShopSelector: string
  detailTitleSelector: string
  detailPriceSelector: string
  detailCategorySelector: string
  skuColorOptionSelector: string
  skuSizeOptionSelector: string
  skuValueAttribute: string
  skuDisabledSelector: string
  skuPriceSelector: string
  skuStockSelector: string
  exportName: string
  exportType: 'json' | 'csv' | 'plain-text'
}

export type ElementSelectorAutoStartMode = 'single' | 'list-root' | 'list-field'

export type EcommerceCaptureWizardPickRequest = {
  id: string
  fieldKey: keyof EcommerceCaptureWizardConfig
  label: string
}

export type ElementSelectorAutoStartRequest = {
  id: string
  mode: ElementSelectorAutoStartMode
  source: 'ecommerce-wizard'
  label: string
}

export type DesignerWorkflowTemplateKind = 'wizard' | 'definition'
export type WorkflowValidationStatus = 'pass' | 'warning' | 'error'

export type WorkflowValidationCheck = {
  id: string
  title: string
  description: string
  status: WorkflowValidationStatus
  action: string
}

export type WorkflowValidationReport = {
  status: WorkflowValidationStatus
  summary: string
  checks: WorkflowValidationCheck[]
}

export type DefinitionChangeOptions = {
  recordHistory?: boolean
  historySnapshot?: WorkflowDefinition
  forceHistory?: boolean
  mutationBypassToken?: string
}

export type DefinitionChangeHandler = (updater: (current: WorkflowDefinition) => WorkflowDefinition, options?: DefinitionChangeOptions) => void
export type SaveWorkflowDefinitionHandler = (definition: WorkflowDefinition, successMessage?: string) => Promise<void>

export type DefinitionHistoryState = {
  past: WorkflowDefinition[]
  future: WorkflowDefinition[]
}

export type WorkflowTriggerItem = {
  id: string
  type: string
  data: WorkflowNodeConfig | null
}

export type WorkflowParameterItem = {
  name: string
  type: string
  description: string
  defaultValue: unknown
  placeholder: string
  data: WorkflowNodeConfig
}
