import { useCallback, useEffect, useMemo, useState } from 'react'
import { Pencil, Plus, Route, Trash2 } from 'lucide-react'
import { Button, ConfirmModal, FormItem, Input, Modal, Select, Switch, Table, toast } from '../../../../shared/components'
import { deleteBrowserProxyRoute, fetchBrowserProxyRoutes, saveBrowserProxyRoutes } from '../../api'
import type { BrowserProxy, BrowserProxyRoute, BrowserProxyRouteRule } from '../../types'
import type { TableColumn } from '../../../../shared/components/Table'
import { resolveActionErrorMessage } from '../../utils/actionErrors'

type TargetType = 'proxy_id' | 'country' | 'direct'

const targetOptions = [
  { value: 'proxy_id', label: '指定代理节点' },
  { value: 'country', label: '指定国家/地区' },
  { value: 'direct', label: '直连' },
]

function createRule(): BrowserProxyRouteRule {
  const id = typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function'
    ? crypto.randomUUID()
    : `rule-${Date.now()}-${Math.random().toString(16).slice(2)}`
  return { ruleId: id, pattern: '', targetType: 'country', country: '', fallbackCountry: '', enabled: true }
}

function createRoute(): BrowserProxyRoute {
  return {
    routeId: '',
    routeName: '',
    enabled: true,
    defaultTargetType: 'direct',
    defaultProxyId: '',
    defaultCountry: '',
    rules: [createRule()],
  }
}

function targetSummary(targetType: string, proxyId: string | undefined, country: string | undefined, proxies: BrowserProxy[]): string {
  if (targetType === 'proxy_id') {
    const proxy = proxies.find(item => item.proxyId === proxyId)
    return proxy?.proxyName || proxyId || '未选择节点'
  }
  if (targetType === 'country') return country || '未填写国家/地区'
  return '直连'
}

interface ProxyRoutePanelProps {
  proxies: BrowserProxy[]
}

export function ProxyRoutePanel({ proxies }: ProxyRoutePanelProps) {
  const [routes, setRoutes] = useState<BrowserProxyRoute[]>([])
  const [loading, setLoading] = useState(true)
  const [editing, setEditing] = useState<BrowserProxyRoute | null>(null)
  const [saving, setSaving] = useState(false)
  const [deleting, setDeleting] = useState<BrowserProxyRoute | null>(null)

  const loadRoutes = useCallback(async () => {
    setLoading(true)
    try {
      setRoutes(await fetchBrowserProxyRoutes())
    } catch (error: unknown) {
      toast.error(resolveActionErrorMessage(error, '代理路由加载失败'))
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    void loadRoutes()
  }, [loadRoutes])

  const updateEditing = (patch: Partial<BrowserProxyRoute>) => {
    setEditing(current => current ? { ...current, ...patch } : current)
  }

  const updateRule = (index: number, patch: Partial<BrowserProxyRouteRule>) => {
    setEditing(current => {
      if (!current) return current
      const rules = current.rules.map((rule, ruleIndex) => ruleIndex === index ? { ...rule, ...patch } : rule)
      return { ...current, rules }
    })
  }

  const handleTargetTypeChange = (index: number, targetType: TargetType) => {
    const patch: Partial<BrowserProxyRouteRule> = { targetType, proxyId: '', country: '', fallbackCountry: '' }
    updateRule(index, patch)
  }

  const handleDefaultTargetTypeChange = (defaultTargetType: TargetType) => {
    updateEditing({ defaultTargetType, defaultProxyId: '', defaultCountry: '' })
  }

  const handleSave = async () => {
    if (!editing) return
    if (!editing.routeName.trim()) {
      toast.error('请输入路由名称')
      return
    }
    const rules = editing.rules.filter(rule => rule.pattern.trim())
    if (rules.some(rule => rule.targetType === 'proxy_id' && !rule.proxyId)) {
      toast.error('指定代理节点的规则必须选择节点')
      return
    }
    if (rules.some(rule => rule.targetType === 'country' && !rule.country?.trim())) {
      toast.error('指定国家/地区的规则必须填写国家代码或名称')
      return
    }
    if (editing.defaultTargetType === 'proxy_id' && !editing.defaultProxyId) {
      toast.error('默认策略必须选择代理节点')
      return
    }
    if (editing.defaultTargetType === 'country' && !editing.defaultCountry?.trim()) {
      toast.error('默认策略必须填写国家代码或名称')
      return
    }
    setSaving(true)
    try {
      const nextRoute: BrowserProxyRoute = {
        ...editing,
        routeName: editing.routeName.trim(),
        defaultCountry: editing.defaultCountry?.trim() || '',
        rules: rules.map(rule => ({
          ...rule,
          pattern: rule.pattern.trim().toLowerCase(),
          country: rule.country?.trim() || '',
          fallbackCountry: rule.fallbackCountry?.trim() || '',
        })),
      }
      const nextRoutes = editing.routeId
        ? routes.map(route => route.routeId === editing.routeId ? nextRoute : route)
        : [...routes, nextRoute]
      await saveBrowserProxyRoutes(nextRoutes)
      setRoutes(await fetchBrowserProxyRoutes())
      setEditing(null)
      toast.success('代理路由已保存')
    } catch (error: unknown) {
      toast.error(resolveActionErrorMessage(error, '代理路由保存失败'))
    } finally {
      setSaving(false)
    }
  }

  const handleDelete = async () => {
    if (!deleting) return
    try {
      await deleteBrowserProxyRoute(deleting.routeId)
      setRoutes(current => current.filter(route => route.routeId !== deleting.routeId))
      toast.success('代理路由已删除，绑定实例已解除')
    } catch (error: unknown) {
      toast.error(resolveActionErrorMessage(error, '代理路由删除失败'))
    } finally {
      setDeleting(null)
    }
  }

  const proxyOptions = useMemo(() => [
    { value: '', label: '请选择代理节点' },
    ...proxies.map(proxy => ({ value: proxy.proxyId, label: proxy.proxyName || proxy.proxyId })),
  ], [proxies])

  const columns: TableColumn<BrowserProxyRoute>[] = [
    {
      key: 'routeName',
      title: '路由名称',
      render: (_, route) => (
        <div className="flex items-center gap-2 min-w-0">
          <Route className="w-4 h-4 shrink-0 text-[var(--color-accent)]" />
          <span className="truncate" title={route.routeName}>{route.routeName}</span>
        </div>
      ),
    },
    { key: 'enabled', title: '状态', width: '90px', render: value => value ? <span className="text-[var(--color-success)]">已启用</span> : <span className="text-[var(--color-text-muted)]">已停用</span> },
    { key: 'rules', title: '域名规则', width: '100px', render: (_, route) => `${route.rules.length} 条` },
    { key: 'defaultTargetType', title: '默认策略', width: '220px', render: (_, route) => targetSummary(route.defaultTargetType, route.defaultProxyId, route.defaultCountry, proxies) },
    {
      key: 'actions',
      title: '操作',
      width: '150px',
      render: (_, route) => (
        <div className="flex items-center gap-2">
          <Button size="sm" variant="ghost" onClick={() => setEditing({ ...route, rules: route.rules.map(rule => ({ ...rule })) })}>
            <Pencil className="w-3.5 h-3.5 mr-1" />编辑
          </Button>
          <Button size="sm" variant="ghost" onClick={() => setDeleting(route)}>
            <Trash2 className="w-3.5 h-3.5 mr-1 text-[var(--color-error)]" />删除
          </Button>
        </div>
      ),
    },
  ]

  return (
    <>
      <div className="flex items-start justify-between gap-3 mb-4">
        <div>
          <p className="text-sm font-medium text-[var(--color-text-primary)]">按网站分流代理</p>
          <p className="text-xs text-[var(--color-text-muted)] mt-1">绑定到实例后，浏览器通过本地路由代理按域名选择节点；指定节点失效时会优先切换到相同国家的健康节点。</p>
        </div>
        <Button size="sm" onClick={() => setEditing(createRoute())}>
          <Plus className="w-4 h-4 mr-1" />新建路由
        </Button>
      </div>
      <Table
        columns={columns}
        data={routes}
        rowKey="routeId"
        loading={loading}
        emptyText="暂无代理路由，点击右上角新建"
        tableLayout="fixed"
        tableMinWidth="900px"
      />

      <Modal
        open={!!editing}
        onClose={() => setEditing(null)}
        title={editing?.routeId ? '编辑代理路由' : '新建代理路由'}
        width="900px"
        footer={<><Button variant="secondary" onClick={() => setEditing(null)}>取消</Button><Button onClick={() => void handleSave()} loading={saving}>保存路由</Button></>}
      >
        {editing && (
          <div className="space-y-5">
            <div className="grid grid-cols-1 md:grid-cols-[minmax(0,1fr)_auto] gap-4 items-end">
              <FormItem label="路由名称" required hint="例如：社交网站美国节点">
                <Input value={editing.routeName} onChange={event => updateEditing({ routeName: event.target.value })} placeholder="请输入路由名称" />
              </FormItem>
              <div className="flex items-center gap-2 pb-2 text-sm text-[var(--color-text-secondary)]">
                <Switch checked={editing.enabled} onChange={enabled => updateEditing({ enabled })} ariaLabel="启用代理路由" />
                启用路由
              </div>
            </div>

            <div className="rounded-lg border border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] p-4 space-y-3">
              <div>
                <p className="text-sm font-medium text-[var(--color-text-primary)]">默认策略</p>
                <p className="text-xs text-[var(--color-text-muted)] mt-1">没有命中域名规则时使用；建议设置为直连，避免未配置的网站意外走代理。</p>
              </div>
              <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
                <Select value={editing.defaultTargetType} onChange={event => handleDefaultTargetTypeChange(event.target.value as TargetType)} options={targetOptions} />
                {editing.defaultTargetType === 'proxy_id' && <Select value={editing.defaultProxyId || ''} onChange={event => updateEditing({ defaultProxyId: event.target.value })} options={proxyOptions} />}
                {editing.defaultTargetType === 'country' && <Input value={editing.defaultCountry || ''} onChange={event => updateEditing({ defaultCountry: event.target.value })} placeholder="国家代码或名称，例如 US" />}
              </div>
            </div>

            <div className="space-y-3">
              <div className="flex items-center justify-between">
                <div>
                  <p className="text-sm font-medium text-[var(--color-text-primary)]">网站规则</p>
                  <p className="text-xs text-[var(--color-text-muted)] mt-1">支持 example.com、*.example.com、.example.com；规则按最长匹配优先。</p>
                </div>
                <Button size="sm" variant="secondary" onClick={() => setEditing(current => current ? { ...current, rules: [...current.rules, createRule()] } : current)}>
                  <Plus className="w-3.5 h-3.5 mr-1" />添加规则
                </Button>
              </div>
              {editing.rules.map((rule, index) => (
                <div key={rule.ruleId} className="rounded-lg border border-[var(--color-border-default)] p-3 space-y-3">
                  <div className="grid grid-cols-1 md:grid-cols-[minmax(0,1.2fr)_minmax(0,0.8fr)_auto] gap-2 items-end">
                    <FormItem label="域名模式">
                      <Input value={rule.pattern} onChange={event => updateRule(index, { pattern: event.target.value })} placeholder="例如 *.twitter.com" />
                    </FormItem>
                    <FormItem label="目标类型">
                      <Select value={rule.targetType} onChange={event => handleTargetTypeChange(index, event.target.value as TargetType)} options={targetOptions} />
                    </FormItem>
                    <div className="flex items-center gap-2 pb-1">
                      <Switch checked={rule.enabled} onChange={enabled => updateRule(index, { enabled })} ariaLabel="启用域名规则" />
                      <Button size="sm" variant="ghost" onClick={() => setEditing(current => current ? { ...current, rules: current.rules.filter((_, ruleIndex) => ruleIndex !== index) } : current)} title="删除规则">
                        <Trash2 className="w-4 h-4 text-[var(--color-error)]" />
                      </Button>
                    </div>
                  </div>
                  {rule.targetType === 'proxy_id' && (
                    <div className="grid grid-cols-1 md:grid-cols-2 gap-2">
                      <FormItem label="代理节点">
                        <Select value={rule.proxyId || ''} onChange={event => updateRule(index, { proxyId: event.target.value })} options={proxyOptions} />
                      </FormItem>
                      <FormItem label="失效替换国家（可选）" hint="留空时使用原节点最近一次健康国家">
                        <Input value={rule.fallbackCountry || ''} onChange={event => updateRule(index, { fallbackCountry: event.target.value })} placeholder="例如 US" />
                      </FormItem>
                    </div>
                  )}
                  {rule.targetType === 'country' && (
                    <FormItem label="国家/地区" hint="会从 IP 健康检测结果中挑选该国家的健康节点">
                      <Input value={rule.country || ''} onChange={event => updateRule(index, { country: event.target.value })} placeholder="国家代码或名称，例如 US" />
                    </FormItem>
                  )}
                </div>
              ))}
              {editing.rules.length === 0 && <p className="text-sm text-[var(--color-text-muted)] py-4 text-center">暂无网站规则，将使用默认策略。</p>}
            </div>
          </div>
        )}
      </Modal>

      <ConfirmModal
        open={!!deleting}
        onClose={() => setDeleting(null)}
        onConfirm={() => void handleDelete()}
        title="删除代理路由"
        content={`确定删除「${deleting?.routeName || ''}」吗？已绑定该路由的实例会解除路由绑定。`}
        confirmText="删除"
        danger
      />
    </>
  )
}
