import { Database, Download, Sparkles, Table2 } from 'lucide-react'
import { clamp, configToText } from '../model/configValue'
import { makeNodeID } from '../model/ids'
import { blockTemplateFor } from '../model/nodeCatalog'
import type { EcommerceCaptureWizardConfig, WorkflowDefinition } from '../model/types'
import { normalizeSelectorListId } from '../selector'
import { instantiateWorkflowTemplate, workflowTemplateBlueprints } from '../../../rpa/workflowTemplates'
import type { DesignerWorkflowTemplateItem } from './types'

const defaultDefinition: WorkflowDefinition = {
  schemaVersion: 1,
  nodes: [],
  edges: [],
  variables: {},
  settings: {},
}

export function createStarterDefinition(): WorkflowDefinition {
  return {
    ...defaultDefinition,
    nodes: [
      {
        id: makeNodeID('trigger'),
        type: 'trigger',
        label: '触发器',
        x: 120,
        y: 160,
        config: { ...blockTemplateFor('trigger').defaultConfig },
      },
    ],
    edges: [],
  }
}

export function createDefaultEcommerceCaptureWizardConfig(): EcommerceCaptureWizardConfig {
  return {
    listMatchPattern: '*://s.taobao.com/*',
    scrollRepeat: 5,
    scrollY: 900,
    scrollWait: 900,
    poolId: 'taobaoItems',
    listItemSelector: '[data-item-id], [data-nid], [data-goods-id], .tbpc-col, .tb-pick-content-item, [class*="item-card"], [class*="goods-card"], [class*="product-card"], li[class*="item"], article',
    detailLinkSelector: 'a[href*="item.taobao.com"], a[href*="detail.tmall.com"]',
    listTitleSelector: 'a[href*="item.taobao.com"], a[href*="detail.tmall.com"]',
    listPriceSelector: '[class*="price"], .price',
    listSalesSelector: '[class*="sales"], [class*="deal"]',
    detailShopSelector: '.shop-name, [class*="shop"]',
    detailTitleSelector: 'h1, [class*="title"]',
    detailPriceSelector: '[class*="price"], .price',
    detailCategorySelector: '[class*="category"], [class*="crumb"]',
    skuColorOptionSelector: '[class*="sku"] [title], [class*="prop"] [title]',
    skuSizeOptionSelector: '[class*="sku"] [title], [class*="prop"] [title]',
    skuValueAttribute: 'title',
    skuDisabledSelector: '.disabled, .disable, .sold-out, .soldout, .no-stock, .out-of-stock, .unavailable, [aria-disabled="true"], [disabled], [data-disabled="true"], [data-unavailable="true"]',
    skuPriceSelector: '[class*="price"], .price',
    skuStockSelector: '[class*="stock"], [class*="quantity"]',
    exportName: 'taobao-detail-results',
    exportType: 'json',
  }
}

export function normalizeEcommerceCaptureWizardConfig(input: Partial<EcommerceCaptureWizardConfig> = {}): EcommerceCaptureWizardConfig {
  const defaults = createDefaultEcommerceCaptureWizardConfig()
  const exportType = input.exportType === 'csv' || input.exportType === 'plain-text' ? input.exportType : 'json'
  return {
    ...defaults,
    ...input,
    listMatchPattern: configToText(input.listMatchPattern || defaults.listMatchPattern).trim() || defaults.listMatchPattern,
    scrollRepeat: clamp(Math.round(Number(input.scrollRepeat ?? defaults.scrollRepeat) || defaults.scrollRepeat), 1, 100),
    scrollY: Math.round(Number(input.scrollY ?? defaults.scrollY) || defaults.scrollY),
    scrollWait: clamp(Math.round(Number(input.scrollWait ?? defaults.scrollWait) || defaults.scrollWait), 0, 120000),
    poolId: normalizeSelectorListId(configToText(input.poolId || defaults.poolId)) || defaults.poolId,
    listItemSelector: configToText(input.listItemSelector || defaults.listItemSelector).trim() || defaults.listItemSelector,
    detailLinkSelector: configToText(input.detailLinkSelector || defaults.detailLinkSelector).trim() || defaults.detailLinkSelector,
    listTitleSelector: configToText(input.listTitleSelector || input.detailLinkSelector || defaults.listTitleSelector).trim() || defaults.listTitleSelector,
    listPriceSelector: configToText(input.listPriceSelector || defaults.listPriceSelector).trim() || defaults.listPriceSelector,
    listSalesSelector: configToText(input.listSalesSelector || defaults.listSalesSelector).trim() || defaults.listSalesSelector,
    detailShopSelector: configToText(input.detailShopSelector || defaults.detailShopSelector).trim() || defaults.detailShopSelector,
    detailTitleSelector: configToText(input.detailTitleSelector || defaults.detailTitleSelector).trim() || defaults.detailTitleSelector,
    detailPriceSelector: configToText(input.detailPriceSelector || defaults.detailPriceSelector).trim() || defaults.detailPriceSelector,
    detailCategorySelector: configToText(input.detailCategorySelector || defaults.detailCategorySelector).trim() || defaults.detailCategorySelector,
    skuColorOptionSelector: configToText(input.skuColorOptionSelector || defaults.skuColorOptionSelector).trim() || defaults.skuColorOptionSelector,
    skuSizeOptionSelector: configToText(input.skuSizeOptionSelector || defaults.skuSizeOptionSelector).trim() || defaults.skuSizeOptionSelector,
    skuValueAttribute: configToText(input.skuValueAttribute || defaults.skuValueAttribute).trim(),
    skuDisabledSelector: configToText(input.skuDisabledSelector || defaults.skuDisabledSelector).trim(),
    skuPriceSelector: configToText(input.skuPriceSelector || defaults.skuPriceSelector).trim() || defaults.skuPriceSelector,
    skuStockSelector: configToText(input.skuStockSelector || defaults.skuStockSelector).trim() || defaults.skuStockSelector,
    exportName: configToText(input.exportName || defaults.exportName).trim() || defaults.exportName,
    exportType,
  }
}

export function createEcommerceCaptureTemplateDefinition(input: Partial<EcommerceCaptureWizardConfig> = {}): WorkflowDefinition {
  const wizard = normalizeEcommerceCaptureWizardConfig(input)
  const ids: Record<string, string> = {}
  const definition = instantiateWorkflowTemplate('ecommerce-list-detail', (type, ref) => {
    const id = makeNodeID(type)
    ids[ref] = id
    return id
  })
  const config = (ref: string): Record<string, unknown> => {
    const node = definition.nodes.find(item => item.id === ids[ref])
    if (!node) throw new Error(`Missing RPA workflow template node: ${ref}`)
    return node.config as Record<string, unknown>
  }

  config('listTab').matchPattern = wizard.listMatchPattern
  config('scrollLoop').repeatFor = wizard.scrollRepeat
  const scroll = config('scroll')
  scroll.scrollY = wizard.scrollY
  scroll.scrollWait = wizard.scrollWait

  const listContent = config('listContent')
  listContent.selector = wizard.listItemSelector
  const listCapture = listContent.listCapture as Record<string, unknown>
  listCapture.itemSelector = wizard.listItemSelector
  const listFields = listCapture.fields as Array<Record<string, unknown>>
  listFields[0] = { ...listFields[0], selector: wizard.listTitleSelector, relativeSelector: wizard.listTitleSelector }
  listFields[1] = { ...listFields[1], selector: wizard.listPriceSelector, relativeSelector: wizard.listPriceSelector }
  listFields[2] = { ...listFields[2], selector: wizard.listSalesSelector, relativeSelector: wizard.listSalesSelector }
  listFields[3] = { ...listFields[3], selector: wizard.detailLinkSelector, relativeSelector: wizard.detailLinkSelector }

  const collectTargets = config('collectTargets')
  collectTargets.poolId = wizard.poolId
  collectTargets.itemSelector = wizard.listItemSelector
  collectTargets.targetSelector = wizard.detailLinkSelector
  config('targetLoop').poolId = wizard.poolId

  const detailFields = config('detailFields').detailFields as Array<Record<string, unknown>>
  detailFields[0] = { ...detailFields[0], selector: wizard.detailShopSelector }
  detailFields[1] = { ...detailFields[1], selector: wizard.detailTitleSelector }
  detailFields[2] = { ...detailFields[2], selector: wizard.detailPriceSelector }
  detailFields[3] = { ...detailFields[3], selector: wizard.detailCategorySelector }

  const dynamicCapture = config('skuCapture').dynamicCapture as Record<string, unknown>
  const actionGroups = dynamicCapture.actionGroups as Array<Record<string, unknown>>
  actionGroups[0] = { ...actionGroups[0], optionSelector: wizard.skuColorOptionSelector, valueAttribute: wizard.skuValueAttribute, disabledSelector: wizard.skuDisabledSelector }
  actionGroups[1] = { ...actionGroups[1], optionSelector: wizard.skuSizeOptionSelector, valueAttribute: wizard.skuValueAttribute, disabledSelector: wizard.skuDisabledSelector }
  const captureFields = dynamicCapture.captureFields as Array<Record<string, unknown>>
  captureFields[0] = { ...captureFields[0], selector: wizard.skuPriceSelector }
  captureFields[1] = { ...captureFields[1], selector: wizard.skuStockSelector }
  dynamicCapture.waitForChangeSelector = wizard.skuPriceSelector

  const exportData = config('exportData')
  exportData.name = wizard.exportName
  exportData.type = wizard.exportType

  return definition
}

export function createGenericListCaptureTemplateDefinition(): WorkflowDefinition {
  return instantiateWorkflowTemplate('generic-list-capture', type => makeNodeID(type))
}

export function createSkuPriceCaptureTemplateDefinition(): WorkflowDefinition {
  return instantiateWorkflowTemplate('sku-price-capture', type => makeNodeID(type))
}

export function createTableExportTemplateDefinition(): WorkflowDefinition {
  return instantiateWorkflowTemplate('table-export', type => makeNodeID(type))
}

const workflowTemplateIcons: Record<string, DesignerWorkflowTemplateItem['icon']> = {
  'ecommerce-list-detail': Sparkles,
  'generic-list-capture': Table2,
  'sku-price-capture': Database,
  'table-export': Download,
}

const staticWorkflowTemplateFactories: Partial<Record<string, () => WorkflowDefinition>> = {
  'generic-list-capture': createGenericListCaptureTemplateDefinition,
  'sku-price-capture': createSkuPriceCaptureTemplateDefinition,
  'table-export': createTableExportTemplateDefinition,
}

export const designerWorkflowTemplates: DesignerWorkflowTemplateItem[] = workflowTemplateBlueprints.map(blueprint => {
  const createDefinition = staticWorkflowTemplateFactories[blueprint.key]
  return {
    key: blueprint.key,
    title: blueprint.title,
    description: blueprint.description,
    category: blueprint.category,
    icon: workflowTemplateIcons[blueprint.key],
    tags: [...blueprint.tags],
    kind: blueprint.kind as DesignerWorkflowTemplateItem['kind'],
    ...(createDefinition ? { createDefinition } : {}),
  }
})
