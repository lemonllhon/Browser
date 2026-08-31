import type { ProtoRpaElementSelectorResult } from '../../../../../../shared/backend/client'
import type { DefinitionChangeHandler, WorkflowNode } from '../../model/types'
import type { ElementSelectorStatePatch } from '../types'

export type SelectorUserPickPatch = {
  result: ProtoRpaElementSelectorResult
  configPath: string
  kind: 'cssSelector' | 'xpath'
  selector: string
  configPatch: Record<string, unknown>
}

export type SelectorActionContext = {
  selectedNode: WorkflowNode | null
  selectedNodeLabel: string
  onDefinitionChange: DefinitionChangeHandler
  onSelectorStateChange: (patch: ElementSelectorStatePatch) => void
  readLatestSelectorResult: (emptyMessage: string) => Promise<ProtoRpaElementSelectorResult | null>
  applyUserPickPatch: (patch: SelectorUserPickPatch) => Promise<boolean>
}
