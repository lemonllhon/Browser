export type DesignerPlanStatus = 'draft' | 'ready' | 'disabled'

export type DesignerPlanTriggerType = 'interval' | 'cron-job' | 'date' | 'specific-day'

export type DesignerPlanImportItem = {
  sourcePlanId?: string
  name: string
  description: string
  planStatus: DesignerPlanStatus
  triggerType: DesignerPlanTriggerType
  trigger: Record<string, unknown>
}

export type DesignerPlanForm = {
  planId: string
  name: string
  description: string
  planStatus: DesignerPlanStatus
  triggerType: DesignerPlanTriggerType
  interval: number
  delay: number
  fixedDelay: boolean
  expression: string
  date: string
  time: string
  days: number[]
  aiTakeoverOverride: 'default' | 'on' | 'off'
}
