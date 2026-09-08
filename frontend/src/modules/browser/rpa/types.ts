export type RpaBlockType = string
export type BlockGroupKey = '通用' | '浏览器' | 'Web 点击互动' | '控制流' | '数据' | 'AI'
export type WorkflowNodeConfig = Record<string, unknown>
export type WorkflowEdgeType = 'normal' | 'success' | 'fallback' | 'condition-true' | 'condition-false'
export type WorkflowEdgePathStrategy = 'bezier' | 'straight' | 'step'

export type WorkflowNode = {
  id: string
  type: RpaBlockType
  label: string
  x: number
  y: number
  config: WorkflowNodeConfig
}

export type WorkflowEdge = {
  id: string
  source: string
  target: string
  label?: string
  condition?: string
  edgeType?: WorkflowEdgeType
  pathStrategy?: WorkflowEdgePathStrategy
  description?: string
}

export type WorkflowDefinition = {
  schemaVersion: number
  nodes: WorkflowNode[]
  edges: WorkflowEdge[]
  variables: Record<string, string>
  settings: Record<string, string>
}
