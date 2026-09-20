import { useEffect, useMemo, useState } from 'react'
import { CheckCircle2, CircleDot, Power, Trash2 } from 'lucide-react'
import { Button, FormItem, Input, Modal, Textarea, toast } from '../../../../../shared/components'
import { RpaSelect as Select } from '../ui/RpaSelect'
import {
  listRpaDesignerPackages,
  type ProtoRpaDesignerRunResult,
  type ProtoRpaDesignerStorageSnapshot,
  type ProtoRpaElementSelectorResult,
} from '../../../../../shared/backend/client'
import { configToBool, configToText } from '../model/configValue'
import { errorToMessage } from '../model/errors'
import type { RpaBlockType, WorkflowDefinition, WorkflowNode, WorkflowNodeConfig } from '../model/types'
import { designerPackageTypeText } from '../packages/packageModel'
import { EmailNodeAccountPoolSettings, EmailNodeLemonMailSettings, EmailNodeServiceSettings } from '../settings/SettingsPanel'
import { resolveDesignerStorage } from '../storage/storageModel'
import { ConfigFields } from './ConfigFields'
import { TextSplitPreview } from './TextSplitPreview'
import { SmsProviderConfig, smsProviderConfigKeys } from './SmsProviderConfig'
import type { ExportPreviewRuntimeContext } from './exportModel'
import { TriggerBlockEditor } from './TriggerEditor'
import { triggerConfigKeys } from './triggerModel'
import type { ConfigFieldOption, ConfigFieldSection } from './types'

type NodeEditTemplateLookup = (type: RpaBlockType) => {
  label: string
  defaultConfig: WorkflowNodeConfig
}

type NodeEditModalProps = {
  node: WorkflowNode | null
  definition: WorkflowDefinition
  workflowId: string
  designerRun: ProtoRpaDesignerRunResult | null
  designerStorage: ProtoRpaDesignerStorageSnapshot | null
  layout?: ConfigFieldSection[]
  nodeTemplateFor: NodeEditTemplateLookup
  runtimeProfileId?: string
  onAddSelectorHistory?: (items: ProtoRpaElementSelectorResult[]) => void
  runtimeRefreshToken?: string
  onClose: () => void
  onUpdateLabel: (nodeId: string, value: string) => void
  onUpdateConfig: (nodeId: string, key: string, value: unknown) => void
  onDelete: (nodeId: string) => void
  onToggleEnabled: (node: WorkflowNode) => void
  onToggleBreakpoint: (node: WorkflowNode) => void
}

export function NodeEditModal({
  node,
  definition,
  workflowId,
  designerRun,
  designerStorage,
  layout,
  nodeTemplateFor,
  runtimeProfileId,
  onAddSelectorHistory,
  runtimeRefreshToken,
  onClose,
  onUpdateLabel,
  onUpdateConfig,
  onDelete,
  onToggleEnabled,
  onToggleBreakpoint,
}: NodeEditModalProps) {
  const [packageOptions, setPackageOptions] = useState<ConfigFieldOption[]>([])
  const exportPreviewContext = useMemo<ExportPreviewRuntimeContext>(() => ({
    storage: resolveDesignerStorage(designerStorage, designerRun),
    run: designerRun,
  }), [designerRun, designerStorage])

  useEffect(() => {
    if (!workflowId) {
      setPackageOptions([])
      return
    }
    let cancelled = false
    async function loadPackageOptions() {
      try {
        const packages = await listRpaDesignerPackages(workflowId)
        if (cancelled) return
        setPackageOptions(packages.map(item => ({
          value: item.packageId,
          label: `${item.name} / ${designerPackageTypeText(item.packageType)} / ${item.nodeCount} 节点`,
        })))
      } catch (error) {
        if (!cancelled) toast.error(errorToMessage(error, '加载 Designer 包引用失败'))
      }
    }
    void loadPackageOptions()
    return () => {
      cancelled = true
    }
  }, [workflowId])

  if (!node) return null
  const disabled = configToBool(node.config.disableBlock)
  const breakpoint = configToBool(node.config.debugBreakpoint)
  const template = nodeTemplateFor(node.type)
  const noteKey = node.type === 'note' ? 'note' : 'description'
  const modalWidth = node.type === 'email' || node.type === 'sms-verification' ? '1040px' : node.type === 'trigger' ? '860px' : '680px'
  const skippedConfigKeys = node.type === 'trigger' ? ['disableBlock', 'debugBreakpoint', noteKey, ...triggerConfigKeys] : ['disableBlock', 'debugBreakpoint', noteKey, ...(node.type === 'sms-verification' ? smsProviderConfigKeys : [])]

  return (
    <Modal
      open={Boolean(node)}
      onClose={onClose}
      title={`编辑 ${node.label || template.label}`}
      width={modalWidth}
      footer={
        <>
          <Button type="button" variant="secondary" onClick={() => onToggleBreakpoint(node)}>
            <CircleDot className="h-4 w-4" />
            {breakpoint ? '取消断点' : '设置断点'}
          </Button>
          <Button type="button" variant="secondary" onClick={() => onToggleEnabled(node)}>
            {disabled ? <CheckCircle2 className="h-4 w-4" /> : <Power className="h-4 w-4" />}
            {disabled ? '启用节点' : '禁用节点'}
          </Button>
          <Button type="button" variant="ghost" className="text-[var(--color-error)] hover:text-[var(--color-error)]" onClick={() => {
            onDelete(node.id)
            onClose()
          }}>
            <Trash2 className="h-4 w-4" />
            删除
          </Button>
          <Button type="button" onClick={onClose}>完成</Button>
        </>
      }
    >
      <div data-rpa-node-editor className="space-y-4">
        <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] px-3 py-2">
          <div className="text-xs text-[var(--color-text-muted)]">节点类型 ID</div>
          <div className="mt-1 font-mono text-xs text-[var(--color-text-primary)]">{node.type}</div>
        </div>
        <FormItem label="节点名称">
          <Input value={node.label} onChange={event => onUpdateLabel(node.id, event.target.value)} />
        </FormItem>
        <FormItem label="调试断点">
          <Select
            value={breakpoint ? 'true' : 'false'}
            onChange={event => onUpdateConfig(node.id, 'debugBreakpoint', event.target.value === 'true')}
            options={[
              { value: 'false', label: '关闭' },
              { value: 'true', label: '开启，运行到此节点前暂停' },
            ]}
          />
        </FormItem>
        <FormItem label="卡片注释">
          <Textarea
            value={configToText(node.config[noteKey])}
            onChange={event => onUpdateConfig(node.id, noteKey, event.target.value)}
            rows={3}
            placeholder="显示在节点卡片上方"
          />
        </FormItem>
        {node.type === 'trigger' ? (
          <TriggerBlockEditor node={node} onUpdateConfig={(key, value) => onUpdateConfig(node.id, key, value)} />
        ) : null}
        {node.type === 'sms-verification' ? <SmsProviderConfig key={node.id} workflowId={workflowId} config={{ ...template.defaultConfig, ...node.config }} onChange={(key, value) => onUpdateConfig(node.id, key, value)} /> : null}
        <div className="grid items-end gap-3 md:grid-cols-2">
          <ConfigFields
            node={node}
            definition={definition}
            defaultConfig={template.defaultConfig}
            layout={layout}
            nodeTemplateFor={nodeTemplateFor}
            skipKeys={skippedConfigKeys}
            packageOptions={packageOptions}
            exportPreviewContext={exportPreviewContext}
            runtimeProfileId={runtimeProfileId}
            onAddSelectorHistory={onAddSelectorHistory}
            onChange={(key, value) => onUpdateConfig(node.id, key, value)}
          />
        </div>
        {node.type === 'text-split' ? <TextSplitPreview key={node.id} config={node.config} onChange={(key, value) => onUpdateConfig(node.id, key, value)} /> : null}
        {node.type === 'email' && (() => {
          const provider = configToText(node.config.provider || template.defaultConfig.provider)
          const mode = configToText(node.config.mode || template.defaultConfig.mode)
          const isGenerate = mode === '' || mode === 'generate'
          if (provider === 'outlook-pool') return <EmailNodeAccountPoolSettings workflowId={workflowId} runtimeRefreshToken={runtimeRefreshToken} />
          if (provider === 'cloudflare-temp' || provider === 'api') {
            return <EmailNodeServiceSettings provider={provider} config={node.config} onUpdateConfig={(key, value) => onUpdateConfig(node.id, key, value)} />
          }
          if (provider === 'lemon-mail') {
            // 收码节点不配置服务：运行时自动复用同一条流程中前一个
            // Lemon Mail 生成节点的服务配置与邮箱（按 sessionKey 匹配）。
            if (!isGenerate) {
              return (
                <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] px-3 py-2 text-xs text-[var(--color-text-muted)]">
                  接收验证码无需配置服务来源：运行时将自动使用本流程中前一个 Lemon Mail / Cloud Mail 生成邮箱节点的服务配置和邮箱地址（相同邮箱会话 Key 时匹配）。
                </div>
              )
            }
            return <EmailNodeLemonMailSettings config={node.config} onUpdateConfig={(key, value) => onUpdateConfig(node.id, key, value)} />
          }
          return null
        })()}
      </div>
    </Modal>
  )
}
