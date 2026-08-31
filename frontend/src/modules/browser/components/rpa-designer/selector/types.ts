import type {
  ProtoRpaDesignerSessionInfo,
  ProtoRpaElementSelectorResult,
} from '../../../../../shared/backend/client'
import type {
  ElementSelectorAutoStartRequest,
  WorkflowNode,
  WorkflowNodeConfig,
} from '../model/types'

type ElementSelectorState = {
  profileId: string
  targetUrl: string
  selectorStartDelayMs: number
  session: ProtoRpaDesignerSessionInfo | null
  result: ProtoRpaElementSelectorResult | null
  formControls: unknown[]
  history: ProtoRpaElementSelectorResult[]
  repair: SelectorRepairCandidate | null
  listCapture: SelectorListCaptureDraft
  listCaptureHistory: SelectorListCaptureSavedGroup[]
  autoStartRequest: ElementSelectorAutoStartRequest | null
}

type ElementSelectorStatePatch = Partial<ElementSelectorState> | ((current: ElementSelectorState) => Partial<ElementSelectorState>)

type SelectorListCaptureFieldDraft = {
  id: string
  name: string
  dataColumn: string
  selector: string
  relativeSelector: string
  findBy: SelectorValueKind
  source: SelectorListCaptureFieldSource
  attributeName: string
  elementValue: string
  elementValues: string[]
  elementMultiple: boolean
  attributeChildSelector: string
  attributePreview: Record<string, string>
  groundingResult?: ProtoRpaElementSelectorResult | null
}

type SelectorListCaptureDraft = {
  listId: string
  itemSelector: string
  itemFindBy: SelectorValueKind
  outputMode: 'table' | 'variable' | 'both'
  variableName: string
  fields: SelectorListCaptureFieldDraft[]
  phase: 'idle' | 'naming' | 'fields' | 'field-review'
  itemCount: number
  pendingField: ProtoRpaElementSelectorResult | null
  groundingResult?: ProtoRpaElementSelectorResult | null
}

type SelectorListCaptureSavedGroup = {
  id: string
  name: string
  capture: SelectorListCaptureDraft
  nodeId: string
  nodeLabel: string
  createdAt: string
  updatedAt: string
}

type SelectorValueKind = 'cssSelector' | 'xpath'

type SelectorListCaptureFieldSource = 'text' | 'attribute' | 'element'

type SelectorAttributeValueOption = {
  value: string
  label: string
  preview: string
}

type SelectorFormControlType = 'text-field' | 'select' | 'checkbox' | 'radio'

type SelectorFormAction = 'set' | 'get'

type SelectorScrollTargetMode = 'page' | 'picked' | 'nearest-parent'

type SelectorElementExistsMode = 'exists' | 'visible' | 'text-contains' | 'attribute-equals' | 'count-gte'

type SelectorJavascriptSnippetKind = 'query' | 'text' | 'attribute' | 'click' | 'scroll' | 'array'

type SelectorLinkCandidate = {
  id: string
  label: string
  selector: string
  findBy: SelectorValueKind
  href: string
  normalizedUrl: string
  pageHost: string
  targetHost: string
  domainRelation: 'same-host' | 'same-site' | 'cross-site' | 'invalid' | 'empty'
  riskHint: string
  ecommerceDetail: boolean
  text: string
  source: 'picked' | 'child' | 'ecommerce'
}

type SelectorFrameCandidate = {
  id: string
  label: string
  selector: string
  src: string
  frameUrl: string
  source: 'picked' | 'path'
}

type SelectorUploadCandidate = {
  id: string
  label: string
  selector: string
  findBy: SelectorValueKind
  accept: string
  multiple: boolean
  hidden: boolean
  source: 'picked' | 'child'
}

type SelectorResourceCandidate = {
  id: string
  label: string
  selector: string
  findBy: SelectorValueKind
  url: string
  resourceKind: string
  source: 'picked' | 'child'
}

type SelectorWriteTarget = {
  key: string
  label: string
  findByKey?: string
  patch?: WorkflowNodeConfig
  keyPath?: Array<string | number>
  findByPath?: Array<string | number>
  hint?: string
  apply?: (params: SelectorApplyParams) => WorkflowNodeConfig
}

type SelectorAdapterInsight = {
  recommendedTargetKey?: string
  primary: string
  detail?: string
  actions: string[]
  warnings: string[]
  confidence: 'high' | 'medium' | 'low'
}

type SelectorApplyParams = {
  node: WorkflowNode
  findBy: SelectorValueKind
  selectorValue: string
  result: ProtoRpaElementSelectorResult
  repair: SelectorRepairCandidate | null
  pick: WorkflowNodeConfig
}

type SelectorRepairCandidate = {
  selector: string
  selectorKey: string
  findBy: SelectorValueKind
  pageUrl: string
  runId: string
  stepId: string
  nodeId: string
  nodeType: string
  nodeLabel: string
  error: string
}

export type {
  ElementSelectorState,
  ElementSelectorStatePatch,
  SelectorAdapterInsight,
  SelectorApplyParams,
  SelectorAttributeValueOption,
  SelectorElementExistsMode,
  SelectorFormAction,
  SelectorFormControlType,
  SelectorFrameCandidate,
  SelectorJavascriptSnippetKind,
  SelectorLinkCandidate,
  SelectorListCaptureDraft,
  SelectorListCaptureFieldDraft,
  SelectorListCaptureFieldSource,
  SelectorListCaptureSavedGroup,
  SelectorRepairCandidate,
  SelectorResourceCandidate,
  SelectorScrollTargetMode,
  SelectorUploadCandidate,
  SelectorValueKind,
  SelectorWriteTarget,
}
