import { CheckCircle2, Link2, MousePointer2, RefreshCw, Sparkles, Square, Table2 } from 'lucide-react'
import { Badge, Button, FormItem, Input, Modal } from '../../../../../shared/components'
import type { ProtoRpaElementSelectorResult, RpaAssistantResolvedSelectorPatch } from '../../../../../shared/backend/client'
import { millisecondsSummary } from '../editor/fieldModel'
import { numberFromUnknown } from '../model/configValue'
import type { DefinitionChangeHandler, WorkflowNode } from '../model/types'
import { FlowLine } from '../ui/DesignerPrimitives'
import { SearchableSelect } from '../ui/SearchableSelect'
import { useElementSelectorController } from './hooks/useElementSelectorController'
import {
  SelectorCreateElementPanel,
  SelectorLoopDataPanel,
  SelectorPressKeyPanel,
  SelectorScreenshotPanel,
} from './panels/SelectorActionPanels'
import { SelectorAttributeValuePanel, SelectorClickElementPanel } from './panels/SelectorClickPanels'
import {
  SelectorConditionsPanel,
  SelectorElementExistsPanel,
  SelectorWhileLoopPanel,
} from './panels/SelectorConditionPanels'
import { SelectorFormsPanel } from './panels/SelectorFormsPanel'
import { SelectorLinkPanel, SelectorLoopElementsPanel, SelectorTriggerEventPanel } from './panels/SelectorLoopLinkPanels'
import { SelectorListCapturePanel, SelectorSavedListGroupsPanel } from './panels/SelectorListCapturePanel'
import { SelectorHistoryPanel, SelectorStatusItem } from './panels/SelectorPrimitives'
import { SelectorResultPanel } from './panels/SelectorResultPanel'
import { SelectorElementScrollPanel, SelectorJavascriptCodePanel } from './panels/SelectorScrollCodePanels'
import {
  SelectorHoverElementPanel,
  SelectorSaveAssetsPanel,
  SelectorSwitchToPanel,
  SelectorUploadFilePanel,
} from './panels/SelectorTargetPanels'
import type { ElementSelectorState, ElementSelectorStatePatch } from './types'

function ElementSelectorPanel({
  selectedNode,
  selectedNodeLabel,
  selectorState,
  onSelectorStateChange,
  onDefinitionChange,
  onResolvedSelectorAssignment,
}: {
  selectedNode: WorkflowNode | null
  selectedNodeLabel: string
  selectorState: ElementSelectorState
  onSelectorStateChange: (patch: ElementSelectorStatePatch) => void
  onDefinitionChange: DefinitionChangeHandler
  onResolvedSelectorAssignment?: (patch: RpaAssistantResolvedSelectorPatch | RpaAssistantResolvedSelectorPatch[], configPatch?: Record<string, unknown>) => void
}) {
  const {
    profileId,
    targetUrl,
    selectorStartDelayMs,
    session,
    result,
    formControls,
    history,
    repair,
    listCapture,
    listCaptureHistory,
    loading,
    busyAction,
    selectorDelayRemainingMs,
    profileOptions,
    selectedProfile,
    singlePickerDisabled,
    listPickerDisabled,
    selectedClickNodeListSelector,
    connected,
    selectorActive,
    selectorResult,
    selectorAdapterInsight,
    selectorTargets,
    selectedTarget,
    setSelectedTargetKey,
    handleConnect,
    handleStartSelector,
    handleStopSelector,
    refreshSelectorResult,
    handleCopy,
    handleApplySelector,
    applyAttributeValueToNode,
    applyClickSingleToNode,
    applyFormsControlListToNode,
    applyFormsToNode,
    applyPickedAsClickListItem,
    applyPickedAsClickTarget,
    applyPickedAsMultiClick,
    updateMultiClickSteps,
    applyConditionsToNode,
    applyElementExistsToNode,
    applyElementScrollToNode,
    applyJavascriptCodeToNode,
    applyPickedAsLoopElementsAction,
    applyPickedAsLoopElementsList,
    applyWhileLoopConditionToNode,
    applyCreateElementToNode,
    applyHoverElementToNode,
    applyLinkToNode,
    applyPickedAsLoopDataElements,
    applyPressKeyToNode,
    applySaveAssetsToNode,
    applyScreenshotToNode,
    applySwitchToNode,
    applyTriggerEventToNode,
    applyUploadFileToNode,
    addPickedListField,
    applyListCaptureToNode,
    confirmConfigureNextList,
    confirmDetectedListField,
    currentListGroupName,
    deleteListField,
    deleteSavedListGroup,
    loadSavedListGroup,
    nextListGroupName,
    nextListModalOpen,
    openNextListModal,
    patchListCapture,
    renameSavedListGroup,
    saveCurrentListToHistory,
    saveDetectedListId,
    setCurrentListGroupName,
    setNextListGroupName,
    setNextListModalOpen,
    updateListField,
    usePickedAsList,
  } = useElementSelectorController({
    selectedNode,
    selectedNodeLabel,
    selectorState,
    onSelectorStateChange,
    onDefinitionChange,
    onResolvedSelectorAssignment,
  })

  return (
    <>
    <div className="grid gap-4 xl:grid-cols-[minmax(0,1fr)_320px]">
      <div className="space-y-4">
        <div className="grid gap-3 lg:grid-cols-[minmax(200px,240px)_minmax(260px,1fr)_minmax(180px,240px)]">
          <FormItem label="RPA 专用实例">
            <SearchableSelect
              value={profileId}
              onChange={value => onSelectorStateChange({ profileId: value, session: null, result: null, formControls: [], history: [], repair: null })}
              disabled={loading.profiles || busyAction !== null}
              options={profileOptions}
              searchPlaceholder="搜索专用实例"
            />
          </FormItem>
          <FormItem label="目标页面">
            <div className="flex gap-2">
              <Input
                value={targetUrl}
                onChange={event => onSelectorStateChange({ targetUrl: event.target.value })}
                placeholder="about:blank 或 https://example.com"
                disabled={busyAction !== null || selectorActive}
              />
              <Button
                className="shrink-0"
                variant="secondary"
                onClick={handleConnect}
                loading={busyAction === 'connect'}
                disabled={!profileId || selectorActive}
              >
                <Link2 className="h-4 w-4" />
                连接
              </Button>
            </div>
          </FormItem>
          <FormItem label="拾取前延迟" hint="毫秒">
            <Input
              type="number"
              min={0}
              max={600000}
              step={100}
              value={selectorStartDelayMs}
              onChange={event => onSelectorStateChange({ selectorStartDelayMs: Math.max(0, Math.min(600000, numberFromUnknown(event.target.value, 0))) })}
              disabled={busyAction !== null || selectorActive}
              placeholder="0"
            />
            <div className="space-y-1 text-xs text-[var(--color-text-muted)]">
              <div>
                {selectorDelayRemainingMs > 0
                  ? `等待 ${Math.ceil(selectorDelayRemainingMs / 1000)} 秒后启动拾取`
                  : selectorStartDelayMs > 0
                    ? `当前设置约 ${Math.ceil(selectorStartDelayMs / 1000)} 秒`
                    : '0 表示点击后立即拾取'}
              </div>
              <div>{millisecondsSummary(selectorStartDelayMs)}</div>
            </div>
          </FormItem>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <Button onClick={() => void handleStartSelector('single')} loading={busyAction === 'start'} disabled={!profileId || selectorActive || busyAction !== null || singlePickerDisabled} title={singlePickerDisabled ? '采集点击对象模式请先拾取列表项；普通开始拾取暂不可用' : connected ? '开始元素拾取' : '未连接时会先自动连接，再开始元素拾取'}>
            <MousePointer2 className="h-4 w-4" />
            开始拾取
          </Button>
          <Button variant="secondary" onClick={() => void handleStartSelector('list-root')} loading={busyAction === 'start'} disabled={!profileId || selectorActive || busyAction !== null || listPickerDisabled} title={listPickerDisabled ? '单元素点击和多元素点击请使用“开始拾取”' : connected ? '开始列表拾取' : '未连接时会先自动连接，再开始列表拾取'}>
            <Table2 className="h-4 w-4" />
            列表拾取
          </Button>
          <Button variant="secondary" onClick={handleStopSelector} loading={busyAction === 'stop'} disabled={!selectorActive}>
            <Square className="h-4 w-4" />
            停止拾取
          </Button>
          <Button variant="ghost" onClick={() => void refreshSelectorResult()} loading={busyAction === 'refresh'} disabled={!profileId}>
            <RefreshCw className="h-4 w-4" />
            读取结果
          </Button>
        </div>

        <div className="grid gap-3 md:grid-cols-3">
          <SelectorStatusItem
            label="实例"
            value={selectedProfile?.profileName || selectedProfile?.profileId || '-'}
            badge={selectedProfile?.running ? <Badge variant="success">运行中</Badge> : <Badge variant="default">可启动</Badge>}
          />
          <SelectorStatusItem
            label="联通"
            value={connected ? `CDP :${session?.debugPort || 0}` : '未连接'}
            badge={connected ? <Badge variant="success">已连接</Badge> : <Badge variant="warning">待连接</Badge>}
          />
          <SelectorStatusItem
            label="拾取"
            value={selectorActive ? '等待页面点击' : selectorResult ? '已返回结果' : '空闲'}
            badge={selectorActive ? <Badge variant="info" dot>进行中</Badge> : selectorResult ? <Badge variant="success">已拾取</Badge> : <Badge variant="default">空闲</Badge>}
          />
        </div>

        {selectedNode?.type === 'forms' ? (
          <SelectorFormsPanel
            selectedNode={selectedNode}
            result={selectorResult}
            formControls={formControls}
            busy={busyAction !== null}
            onPickElement={() => void handleStartSelector('single')}
            onPickList={() => void handleStartSelector('list-root')}
            onApplyControlList={controls => (selectorResult || result) ? applyFormsControlListToNode(controls, (selectorResult || result) as ProtoRpaElementSelectorResult) : undefined}
            onApplyToNode={applyFormsToNode}
          />
        ) : null}

        <SelectorResultPanel
          result={selectorResult}
          selectedNode={selectedNode}
          selectedNodeLabel={selectedNodeLabel}
          repair={repair}
          targets={selectorTargets}
          selectedTargetKey={selectedTarget?.key || ''}
          insight={selectorAdapterInsight}
          onTargetChange={setSelectedTargetKey}
          onCopy={handleCopy}
          onApplySelector={handleApplySelector}
        />

        {selectedNode?.type === 'event-click' ? (
          <SelectorClickElementPanel
            selectedNode={selectedNode}
            result={selectorResult}
            selectorActive={selectorActive}
            busy={busyAction !== null}
            onPickSingle={() => void handleStartSelector('single')}
            onPickListItem={() => void handleStartSelector('list-root')}
            onPickClickTarget={() => void handleStartSelector(selectedClickNodeListSelector?.kind === 'cssSelector' ? 'list-field' : 'single')}
            onUsePickedAsSingle={applyClickSingleToNode}
            onUsePickedAsListItem={applyPickedAsClickListItem}
            onUsePickedAsClickTarget={applyPickedAsClickTarget}
            onUsePickedAsMultiClick={applyPickedAsMultiClick}
            onUpdateMultiClickSteps={updateMultiClickSteps}
          />
        ) : selectedNode?.type === 'attribute-value' ? (
          <SelectorAttributeValuePanel
            selectedNode={selectedNode}
            result={selectorResult}
            busy={busyAction !== null}
            onPickElement={() => void handleStartSelector('single')}
            onApplyToNode={applyAttributeValueToNode}
          />
        ) : selectedNode?.type === 'element-scroll' ? (
          <SelectorElementScrollPanel
            selectedNode={selectedNode}
            result={selectorResult}
            busy={busyAction !== null}
            onPickElement={() => void handleStartSelector('single')}
            onApplyToNode={applyElementScrollToNode}
          />
        ) : selectedNode?.type === 'javascript-code' ? (
          <SelectorJavascriptCodePanel
            selectedNode={selectedNode}
            result={selectorResult}
            busy={busyAction !== null}
            onPickElement={() => void handleStartSelector('single')}
            onApplyToNode={applyJavascriptCodeToNode}
          />
        ) : selectedNode?.type === 'conditions' ? (
          <SelectorConditionsPanel
            selectedNode={selectedNode}
            result={selectorResult}
            busy={busyAction !== null}
            onPickElement={() => void handleStartSelector('single')}
            onApplyToNode={applyConditionsToNode}
          />
        ) : selectedNode?.type === 'while-loop' ? (
          <SelectorWhileLoopPanel
            selectedNode={selectedNode}
            result={selectorResult}
            busy={busyAction !== null}
            onPickElement={() => void handleStartSelector('single')}
            onApplyToNode={applyWhileLoopConditionToNode}
          />
        ) : selectedNode?.type === 'element-exists' ? (
          <SelectorElementExistsPanel
            selectedNode={selectedNode}
            result={selectorResult}
            busy={busyAction !== null}
            onPickElement={() => void handleStartSelector('single')}
            onApplyToNode={applyElementExistsToNode}
          />
        ) : selectedNode?.type === 'loop-elements' ? (
          <SelectorLoopElementsPanel
            selectedNode={selectedNode}
            result={selectorResult}
            busy={busyAction !== null}
            onPickList={() => void handleStartSelector('list-root')}
            onPickAction={() => void handleStartSelector('single')}
            onApplyListToNode={applyPickedAsLoopElementsList}
            onApplyActionToNode={applyPickedAsLoopElementsAction}
          />
        ) : selectedNode?.type === 'link' ? (
          <SelectorLinkPanel
            selectedNode={selectedNode}
            result={selectorResult}
            busy={busyAction !== null}
            onPickElement={() => void handleStartSelector('single')}
            onApplyToNode={applyLinkToNode}
          />
        ) : selectedNode?.type === 'trigger-event' ? (
          <SelectorTriggerEventPanel
            selectedNode={selectedNode}
            result={selectorResult}
            busy={busyAction !== null}
            onPickElement={() => void handleStartSelector('single')}
            onApplyToNode={applyTriggerEventToNode}
          />
        ) : selectedNode?.type === 'switch-to' ? (
          <SelectorSwitchToPanel
            selectedNode={selectedNode}
            result={selectorResult}
            busy={busyAction !== null}
            onPickElement={() => void handleStartSelector('single')}
            onApplyToNode={applySwitchToNode}
          />
        ) : selectedNode?.type === 'upload-file' ? (
          <SelectorUploadFilePanel
            selectedNode={selectedNode}
            result={selectorResult}
            busy={busyAction !== null}
            onPickElement={() => void handleStartSelector('single')}
            onApplyToNode={applyUploadFileToNode}
          />
        ) : selectedNode?.type === 'hover-element' ? (
          <SelectorHoverElementPanel
            selectedNode={selectedNode}
            result={selectorResult}
            busy={busyAction !== null}
            onPickElement={() => void handleStartSelector('single')}
            onApplyToNode={applyHoverElementToNode}
          />
        ) : selectedNode?.type === 'save-assets' ? (
          <SelectorSaveAssetsPanel
            selectedNode={selectedNode}
            result={selectorResult}
            busy={busyAction !== null}
            onPickElement={() => void handleStartSelector('single')}
            onApplyToNode={applySaveAssetsToNode}
          />
        ) : selectedNode?.type === 'press-key' ? (
          <SelectorPressKeyPanel
            selectedNode={selectedNode}
            result={selectorResult}
            busy={busyAction !== null}
            onPickElement={() => void handleStartSelector('single')}
            onApplyToNode={applyPressKeyToNode}
          />
        ) : selectedNode?.type === 'loop-data' ? (
          <SelectorLoopDataPanel
            selectedNode={selectedNode}
            result={selectorResult}
            busy={busyAction !== null}
            onPickList={() => void handleStartSelector('list-root')}
            onApplyToNode={applyPickedAsLoopDataElements}
          />
        ) : selectedNode?.type === 'take-screenshot' ? (
          <SelectorScreenshotPanel
            selectedNode={selectedNode}
            result={selectorResult}
            busy={busyAction !== null}
            onPickElement={() => void handleStartSelector('single')}
            onApplyToNode={applyScreenshotToNode}
          />
        ) : selectedNode?.type === 'create-element' ? (
          <SelectorCreateElementPanel
            selectedNode={selectedNode}
            result={selectorResult}
            busy={busyAction !== null}
            onPickElement={() => void handleStartSelector('single')}
            onApplyToNode={applyCreateElementToNode}
          />
        ) : (
          <SelectorListCapturePanel
            draft={listCapture}
            savedGroups={listCaptureHistory}
            selectedNode={selectedNode}
            onDraftChange={patchListCapture}
            onUsePickedAsList={usePickedAsList}
            onAddPickedField={addPickedListField}
            onUpdateField={updateListField}
            onDeleteField={deleteListField}
            onApplyToNode={applyListCaptureToNode}
            onSaveListId={saveDetectedListId}
            onSelectField={() => void handleStartSelector('list-field')}
            onConfirmDetectedField={confirmDetectedListField}
            onConfigureNextList={openNextListModal}
            onSaveCurrentList={saveCurrentListToHistory}
          />
        )}
      </div>

      <div className="space-y-3">
        <div className="rounded-lg border border-[var(--color-border-muted)] p-4">
          <div className="flex items-center gap-2 text-sm font-medium text-[var(--color-text-primary)]">
            <CheckCircle2 className="h-4 w-4 text-[var(--color-success)]" />
            CDP Runner 链路
          </div>
          <div className="mt-3 space-y-2 text-xs text-[var(--color-text-secondary)]">
            <FlowLine label="Designer" value="Proto IPC" />
            <FlowLine label="Go 后端" value="CDP session" />
            <FlowLine label="实例页面" value="临时拾取脚本" />
            <FlowLine label="工作流" value="selector 参数" />
          </div>
        </div>

        <div className="rounded-lg border border-[var(--color-border-muted)] p-4">
          <div className="flex items-center gap-2 text-sm font-medium text-[var(--color-text-primary)]">
            <Sparkles className="h-4 w-4 text-[var(--color-accent)]" />
            AI Selector Repair
          </div>
          <p className="mt-2 text-xs leading-5 text-[var(--color-text-muted)]">
            后续根据失败日志、截图和 DOM 摘要修复选择器，并写回工作流 block。
          </p>
        </div>

        {selectedNode?.type === 'event-click' ? null : (
          <SelectorSavedListGroupsPanel
            groups={listCaptureHistory}
            onLoad={loadSavedListGroup}
            onRename={renameSavedListGroup}
            onDelete={deleteSavedListGroup}
          />
        )}

        <SelectorHistoryPanel
          history={history}
          onUseResult={item => onSelectorStateChange({ result: item })}
          onCopy={handleCopy}
        />
      </div>
    </div>
    <Modal
      open={nextListModalOpen}
      onClose={() => setNextListModalOpen(false)}
      title="配置下一个列表"
      width="520px"
      footer={
        <>
          <Button variant="secondary" onClick={() => setNextListModalOpen(false)}>取消</Button>
          <Button onClick={() => void confirmConfigureNextList()}>
            <MousePointer2 className="h-4 w-4" />
            保存并拾取下一组
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        <div className="rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-secondary)] px-3 py-2 text-xs leading-5 text-[var(--color-text-muted)]">
          当前列表会先保存到下方“列表拾取管理”。下一组创建后会自动启动列表拾取，请回到实例浏览器点击新的列表项。
        </div>
        <FormItem label="当前列表功能名称">
          <Input
            value={currentListGroupName}
            onChange={event => setCurrentListGroupName(event.target.value)}
            placeholder="例如 百度热搜左侧"
          />
        </FormItem>
        <FormItem label="下一组功能名称">
          <Input
            value={nextListGroupName}
            onChange={event => setNextListGroupName(event.target.value)}
            placeholder="例如 百度热搜右侧"
          />
        </FormItem>
      </div>
    </Modal>
    </>
  )
}

export { ElementSelectorPanel }
