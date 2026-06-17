import { useEffect, useMemo, useState, type ReactNode } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import {
  ArrowLeft,
  Blocks,
  CheckCircle2,
  Clock,
  Copy,
  Database,
  FileText,
  Link2,
  MousePointer2,
  Package,
  Play,
  Plus,
  RefreshCw,
  Search,
  Settings,
  Sparkles,
  Square,
  Workflow,
  type LucideIcon,
} from 'lucide-react'
import { Badge, Button, Card, FormItem, Input, Select, toast } from '../../../shared/components'
import {
  getRpaElementSelectorResult,
  startRpaDesignerSession,
  startRpaElementSelector,
  stopRpaElementSelector,
  type ProtoRpaDesignerSessionInfo,
  type ProtoRpaElementSelectorResult,
} from '../../../shared/backend/client'
import { useBrowserSharedData } from '../stores/browserSharedDataStore'

type DesignerTabKey = 'workflows' | 'packages' | 'plans' | 'storage' | 'logs' | 'settings' | 'elementSelector'

type DesignerTab = {
  key: DesignerTabKey
  label: string
  description: string
  icon: LucideIcon
}

const designerTabs: DesignerTab[] = [
  { key: 'workflows', label: '工作流', description: '流程编排和调试入口', icon: Workflow },
  { key: 'packages', label: '包', description: '复用 block 和模板包', icon: Package },
  { key: 'plans', label: '计划', description: '定时与循环计划', icon: Clock },
  { key: 'storage', label: '存储', description: '变量、表格和凭据', icon: Database },
  { key: 'logs', label: '日志', description: '运行记录和步骤日志', icon: FileText },
  { key: 'settings', label: '设置', description: '运行器和工作台配置', icon: Settings },
  { key: 'elementSelector', label: '元素选择器', description: '页面元素拾取和选择器', icon: MousePointer2 },
]

const workflowRows = [
  { id: 'wf-login-check', name: '登录状态检查', status: '草稿', updatedAt: '刚刚' },
  { id: 'wf-product-sync', name: '商品数据采集', status: '可运行', updatedAt: '今天' },
  { id: 'wf-message-reply', name: '站内信自动回复', status: '可运行', updatedAt: '昨天' },
]

const packageRows = [
  { name: 'Browser Core Blocks', count: 15, status: '内置' },
  { name: 'Interaction Blocks', count: 14, status: '内置' },
  { name: 'Data Transform Blocks', count: 9, status: '内置' },
]

const planRows = [
  { name: '每日登录巡检', type: '循环任务', nextRun: '08:30' },
  { name: '库存页面采集', type: '定时任务', nextRun: '明天' },
]

const logRows = [
  { level: 'success', title: 'Designer 窗口已启动', time: '刚刚' },
  { level: 'success', title: '元素选择器 CDP runner 已接入', time: '刚刚' },
  { level: 'info', title: '工作流 Dashboard 已就绪', time: '刚刚' },
]

export function RpaDesignerPage() {
  const navigate = useNavigate()
  const { workflowId } = useParams()
  const [activeTab, setActiveTab] = useState<DesignerTabKey>('workflows')
  const activeTabMeta = useMemo(() => designerTabs.find(tab => tab.key === activeTab) || designerTabs[0], [activeTab])

  return (
    <div className="space-y-5 animate-fade-in">
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <div className="inline-flex items-center gap-2 rounded-lg bg-[var(--color-accent-muted)] px-2.5 py-1 text-xs font-medium text-[var(--color-accent)]">
            <Workflow className="h-3.5 w-3.5" />
            Lemon-like Designer
          </div>
          <h1 className="mt-3 text-xl font-semibold text-[var(--color-text-primary)]">RPA 设计工作台</h1>
          <p className="mt-1 text-sm text-[var(--color-text-muted)]">
            Dashboard / Workflows / Packages / Plans / Storage / Logs / Settings / Element Selector
          </p>
        </div>
        <Button size="sm" variant="secondary" onClick={() => navigate('/browser/rpa')}>
          <ArrowLeft className="h-4 w-4" />
          返回 RPA 管理
        </Button>
      </div>

      <Card padding="sm">
        <div className="grid gap-3 lg:grid-cols-[minmax(0,1fr)_260px]">
          <div className="flex flex-wrap items-center gap-2">
            <Badge variant="success" dot>Designer 窗口已启动</Badge>
            <Badge variant="info">Runner：Go CDP</Badge>
            <Badge variant="success">无插件执行链路</Badge>
            {workflowId ? <Badge variant="default">当前工作流：{workflowId}</Badge> : null}
          </div>
          <div className="flex items-center justify-start gap-2 lg:justify-end">
            <Button size="sm" variant="secondary">
              <Play className="h-3.5 w-3.5" />
              试运行
            </Button>
            <Button size="sm">
              <Plus className="h-3.5 w-3.5" />
              新建工作流
            </Button>
          </div>
        </div>
      </Card>

      <div className="grid gap-4 xl:grid-cols-[250px_minmax(0,1fr)]">
        <nav className="rounded-xl border border-[var(--color-border-default)] bg-[var(--color-bg-surface)] p-2">
          {designerTabs.map(tab => {
            const Icon = tab.icon
            const active = activeTab === tab.key
            return (
              <button
                key={tab.key}
                type="button"
                onClick={() => setActiveTab(tab.key)}
                className={[
                  'flex w-full items-start gap-3 rounded-lg px-3 py-3 text-left transition-colors',
                  active
                    ? 'bg-[var(--color-accent-muted)] text-[var(--color-accent)]'
                    : 'text-[var(--color-text-secondary)] hover:bg-[var(--color-bg-muted)]',
                ].join(' ')}
              >
                <Icon className="mt-0.5 h-4 w-4 shrink-0" />
                <span className="min-w-0">
                  <span className="block text-sm font-medium">{tab.label}</span>
                  <span className="mt-0.5 block text-xs opacity-75">{tab.description}</span>
                </span>
              </button>
            )
          })}
        </nav>

        <section className="min-w-0 rounded-xl border border-[var(--color-border-default)] bg-[var(--color-bg-surface)]">
          <div className="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--color-border-muted)] px-5 py-4">
            <div>
              <h2 className="text-base font-semibold text-[var(--color-text-primary)]">{activeTabMeta.label}</h2>
              <p className="mt-0.5 text-xs text-[var(--color-text-muted)]">{activeTabMeta.description}</p>
            </div>
            <div className="relative min-w-[240px]">
              <Search className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--color-text-muted)]" />
              <Input className="pl-9" placeholder="搜索" />
            </div>
          </div>

          <div className="p-5">
            {activeTab === 'workflows' ? <WorkflowsPanel workflowId={workflowId} /> : null}
            {activeTab === 'packages' ? <PackagesPanel /> : null}
            {activeTab === 'plans' ? <PlansPanel /> : null}
            {activeTab === 'storage' ? <StoragePanel /> : null}
            {activeTab === 'logs' ? <LogsPanel /> : null}
            {activeTab === 'settings' ? <SettingsPanel /> : null}
            {activeTab === 'elementSelector' ? <ElementSelectorPanel /> : null}
          </div>
        </section>
      </div>
    </div>
  )
}

function WorkflowsPanel({ workflowId }: { workflowId?: string }) {
  return (
    <div className="space-y-3">
      {workflowRows.map(row => (
        <DashboardRow
          key={row.id}
          icon={<Workflow className="h-4 w-4" />}
          title={row.name}
          meta={`${row.id} / ${row.updatedAt}`}
          right={<Badge variant={workflowId === row.id ? 'info' : row.status === '可运行' ? 'success' : 'default'}>{workflowId === row.id ? '当前定位' : row.status}</Badge>}
        />
      ))}
    </div>
  )
}

function PackagesPanel() {
  return (
    <div className="grid gap-3 md:grid-cols-3">
      {packageRows.map(row => (
        <MetricPanel key={row.name} label={row.name} value={`${row.count}`} hint={row.status} icon={<Package className="h-4 w-4" />} />
      ))}
    </div>
  )
}

function PlansPanel() {
  return (
    <div className="space-y-3">
      {planRows.map(row => (
        <DashboardRow
          key={row.name}
          icon={<Clock className="h-4 w-4" />}
          title={row.name}
          meta={`${row.type} / 下次：${row.nextRun}`}
          right={<Badge variant="warning">{row.type}</Badge>}
        />
      ))}
    </div>
  )
}

function StoragePanel() {
  return (
    <div className="grid gap-3 md:grid-cols-3">
      <MetricPanel label="变量" value="0" hint="workflow variables" icon={<Database className="h-4 w-4" />} />
      <MetricPanel label="表格" value="0" hint="data tables" icon={<Blocks className="h-4 w-4" />} />
      <MetricPanel label="凭据" value="0" hint="secure credentials" icon={<Settings className="h-4 w-4" />} />
    </div>
  )
}

function LogsPanel() {
  return (
    <div className="space-y-3">
      {logRows.map(row => (
        <DashboardRow
          key={row.title}
          icon={<FileText className="h-4 w-4" />}
          title={row.title}
          meta={row.time}
          right={<Badge variant={row.level === 'success' ? 'success' : 'info'}>{row.level}</Badge>}
        />
      ))}
    </div>
  )
}

function SettingsPanel() {
  return (
    <div className="grid gap-3 md:grid-cols-2">
      <SettingLine label="Designer Runtime" value="lemon-rpa-designer-runtime" />
      <SettingLine label="Runner" value="Trace Browser CDP" />
      <SettingLine label="Automa JSON" value="兼容导入/导出" />
      <SettingLine label="AI Builder" value="待接入" />
    </div>
  )
}

function ElementSelectorPanel() {
  const { profiles, loading } = useBrowserSharedData(['profiles'])
  const [profileId, setProfileId] = useState('')
  const [targetUrl, setTargetUrl] = useState('about:blank')
  const [session, setSession] = useState<ProtoRpaDesignerSessionInfo | null>(null)
  const [result, setResult] = useState<ProtoRpaElementSelectorResult | null>(null)
  const [busyAction, setBusyAction] = useState<'connect' | 'start' | 'stop' | 'refresh' | null>(null)

  const profileOptions = useMemo(() => [
    { value: '', label: profiles.length > 0 ? '选择 RPA 专用实例' : '暂无实例' },
    ...profiles.map(profile => ({
      value: profile.profileId,
      label: `${profile.profileName || profile.profileId}${profile.running ? ' / 运行中' : ' / 可启动'}`,
    })),
  ], [profiles])

  const selectedProfile = useMemo(
    () => profiles.find(profile => profile.profileId === profileId) || null,
    [profiles, profileId],
  )

  useEffect(() => {
    if (!profileId && profiles.length > 0) {
      setProfileId(profiles[0].profileId)
    }
  }, [profileId, profiles])

  useEffect(() => {
    setSession(null)
    setResult(null)
  }, [profileId])

  useEffect(() => {
    if (!session?.selectorActive || !session.profileId) return
    const timer = window.setInterval(() => {
      void refreshSelectorResult(session.profileId, true)
    }, 1000)
    return () => window.clearInterval(timer)
  }, [session?.selectorActive, session?.profileId])

  const connectDesignerSession = async () => {
    if (!profileId) {
      toast.warning('请选择 RPA 专用实例')
      return null
    }
    const info = await startRpaDesignerSession({ profileId, targetUrl })
    setSession(info)
    return info
  }

  const handleConnect = async () => {
    try {
      setBusyAction('connect')
      const info = await connectDesignerSession()
      if (info?.connected) toast.success('专用实例已连接')
    } catch (error) {
      toast.error(errorToMessage(error, '专用实例连接失败'))
    } finally {
      setBusyAction(null)
    }
  }

  const handleStartSelector = async () => {
    try {
      setBusyAction('start')
      const currentSession = session?.connected ? session : await connectDesignerSession()
      if (!currentSession?.profileId) return
      const info = await startRpaElementSelector(currentSession.profileId)
      setSession(info)
      setResult(null)
      toast.info('元素拾取已启动')
    } catch (error) {
      toast.error(errorToMessage(error, '启动元素拾取失败'))
    } finally {
      setBusyAction(null)
    }
  }

  const handleStopSelector = async () => {
    const activeProfileId = session?.profileId || profileId
    if (!activeProfileId) return
    try {
      setBusyAction('stop')
      const info = await stopRpaElementSelector(activeProfileId)
      setSession(info)
      toast.success('元素拾取已停止')
    } catch (error) {
      toast.error(errorToMessage(error, '停止元素拾取失败'))
    } finally {
      setBusyAction(null)
    }
  }

  const refreshSelectorResult = async (activeProfileId = session?.profileId || profileId, silent = false) => {
    if (!activeProfileId) return
    try {
      if (!silent) setBusyAction('refresh')
      const nextResult = await getRpaElementSelectorResult(activeProfileId)
      setResult(nextResult)
      if (nextResult.picked) {
        setSession(prev => prev ? { ...prev, selectorActive: false } : prev)
        if (silent) toast.success('已拾取页面元素')
      }
    } catch (error) {
      if (!silent) toast.error(errorToMessage(error, '获取拾取结果失败'))
    } finally {
      if (!silent) setBusyAction(null)
    }
  }

  const handleCopy = async (value: string, label: string) => {
    if (!value) return
    try {
      await navigator.clipboard.writeText(value)
      toast.success(`${label} 已复制`)
    } catch {
      toast.error('复制失败')
    }
  }

  const connected = !!session?.connected
  const selectorActive = !!session?.selectorActive
  const selectorResult = result?.picked ? result : null

  return (
    <div className="grid gap-4 xl:grid-cols-[minmax(0,1fr)_320px]">
      <div className="space-y-4">
        <div className="grid gap-3 lg:grid-cols-[minmax(220px,280px)_minmax(260px,1fr)]">
          <FormItem label="RPA 专用实例">
            <Select
              value={profileId}
              onChange={event => setProfileId(event.target.value)}
              disabled={loading.profiles || busyAction !== null}
              options={profileOptions}
            />
          </FormItem>
          <FormItem label="目标页面">
            <div className="flex gap-2">
              <Input
                value={targetUrl}
                onChange={event => setTargetUrl(event.target.value)}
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
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <Button onClick={handleStartSelector} loading={busyAction === 'start'} disabled={!profileId || selectorActive}>
            <MousePointer2 className="h-4 w-4" />
            开始拾取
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

        <SelectorResultPanel result={selectorResult} onCopy={handleCopy} />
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
      </div>
    </div>
  )
}

function SelectorStatusItem({ label, value, badge }: { label: string; value: string; badge: ReactNode }) {
  return (
    <div className="rounded-lg border border-[var(--color-border-muted)] px-4 py-3">
      <div className="flex items-center justify-between gap-2">
        <span className="text-xs text-[var(--color-text-muted)]">{label}</span>
        {badge}
      </div>
      <div className="mt-2 truncate text-sm font-medium text-[var(--color-text-primary)]" title={value}>{value}</div>
    </div>
  )
}

function SelectorResultPanel({
  result,
  onCopy,
}: {
  result: ProtoRpaElementSelectorResult | null
  onCopy: (value: string, label: string) => Promise<void>
}) {
  if (!result) {
    return (
      <div className="rounded-lg border border-dashed border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] p-8 text-center">
        <MousePointer2 className="mx-auto h-8 w-8 text-[var(--color-accent)]" />
        <h3 className="mt-3 text-sm font-semibold text-[var(--color-text-primary)]">等待拾取结果</h3>
        <p className="mt-2 text-sm text-[var(--color-text-muted)]">CSS、XPath、文本和属性会在这里回填。</p>
      </div>
    )
  }

  const attributeEntries = Object.entries(result.attributes || {})
  const rectEntries = Object.entries(result.boundingRect || {})

  return (
    <div className="space-y-3 rounded-lg border border-[var(--color-border-default)] p-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <div className="text-sm font-semibold text-[var(--color-text-primary)]">{result.tagName || 'element'}</div>
          <div className="mt-1 max-w-full truncate text-xs text-[var(--color-text-muted)]" title={result.pageUrl}>
            {result.pageTitle || result.pageUrl || '-'}
          </div>
        </div>
        <Badge variant="success">已拾取</Badge>
      </div>

      <SelectorCopyLine label="CSS Selector" value={result.cssSelector} onCopy={onCopy} />
      <SelectorCopyLine label="XPath" value={result.xpath} onCopy={onCopy} />

      <div className="rounded-lg bg-[var(--color-bg-secondary)] p-3">
        <div className="text-xs font-medium text-[var(--color-text-secondary)]">文本</div>
        <div className="mt-1 max-h-24 overflow-auto whitespace-pre-wrap break-words text-xs leading-5 text-[var(--color-text-primary)]">
          {result.text || '-'}
        </div>
      </div>

      <div className="grid gap-3 lg:grid-cols-2">
        <KeyValueList title="属性" entries={attributeEntries} />
        <KeyValueList title="位置" entries={rectEntries.map(([key, value]) => [key, formatRectValue(value)] as [string, string])} />
      </div>
    </div>
  )
}

function SelectorCopyLine({
  label,
  value,
  onCopy,
}: {
  label: string
  value: string
  onCopy: (value: string, label: string) => Promise<void>
}) {
  return (
    <div className="rounded-lg border border-[var(--color-border-muted)] p-3">
      <div className="mb-2 flex items-center justify-between gap-2">
        <span className="text-xs font-medium text-[var(--color-text-secondary)]">{label}</span>
        <Button size="sm" variant="ghost" onClick={() => void onCopy(value, label)} disabled={!value}>
          <Copy className="h-3.5 w-3.5" />
          复制
        </Button>
      </div>
      <code className="block max-h-24 overflow-auto break-all rounded bg-[var(--color-bg-secondary)] px-2 py-1.5 text-xs text-[var(--color-text-primary)]">
        {value || '-'}
      </code>
    </div>
  )
}

function KeyValueList({ title, entries }: { title: string; entries: Array<[string, string]> }) {
  return (
    <div className="rounded-lg border border-[var(--color-border-muted)] p-3">
      <div className="text-xs font-medium text-[var(--color-text-secondary)]">{title}</div>
      <div className="mt-2 space-y-1.5">
        {entries.length > 0 ? entries.map(([key, value]) => (
          <div key={key} className="grid grid-cols-[92px_minmax(0,1fr)] gap-2 text-xs">
            <span className="truncate text-[var(--color-text-muted)]" title={key}>{key}</span>
            <span className="truncate text-[var(--color-text-primary)]" title={value}>{value}</span>
          </div>
        )) : (
          <div className="text-xs text-[var(--color-text-muted)]">-</div>
        )}
      </div>
    </div>
  )
}

function FlowLine({ label, value }: { label: string; value: string }) {
  return (
    <div className="flex items-center justify-between gap-3 rounded-md bg-[var(--color-bg-secondary)] px-3 py-2">
      <span>{label}</span>
      <span className="font-medium text-[var(--color-text-primary)]">{value}</span>
    </div>
  )
}

function formatRectValue(value: number | string): string {
  if (typeof value === 'number') return Number.isInteger(value) ? String(value) : value.toFixed(2)
  return String(value)
}

function errorToMessage(error: unknown, fallback: string): string {
  const details = error && typeof error === 'object' && 'details' in error
    ? String((error as { details?: unknown }).details || '').trim()
    : ''
  if (details) return details
  if (error instanceof Error && error.message) return error.message
  if (typeof error === 'string' && error.trim()) return error
  return fallback
}

function DashboardRow({ icon, title, meta, right }: { icon: ReactNode; title: string; meta: string; right: ReactNode }) {
  return (
    <div className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-[var(--color-border-muted)] px-4 py-3">
      <div className="flex min-w-0 items-center gap-3">
        <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-[var(--color-accent-muted)] text-[var(--color-accent)]">
          {icon}
        </span>
        <span className="min-w-0">
          <span className="block truncate text-sm font-medium text-[var(--color-text-primary)]">{title}</span>
          <span className="mt-0.5 block truncate text-xs text-[var(--color-text-muted)]">{meta}</span>
        </span>
      </div>
      {right}
    </div>
  )
}

function MetricPanel({ label, value, hint, icon }: { label: string; value: string; hint: string; icon: ReactNode }) {
  return (
    <div className="rounded-lg border border-[var(--color-border-muted)] px-4 py-3">
      <div className="flex items-center justify-between gap-3">
        <span className="text-xs text-[var(--color-text-muted)]">{label}</span>
        <span className="text-[var(--color-accent)]">{icon}</span>
      </div>
      <div className="mt-2 text-2xl font-semibold text-[var(--color-text-primary)]">{value}</div>
      <div className="mt-1 text-xs text-[var(--color-text-muted)]">{hint}</div>
    </div>
  )
}

function SettingLine({ label, value }: { label: string; value: string }) {
  return (
    <div className="flex items-center justify-between gap-3 rounded-lg border border-[var(--color-border-muted)] px-4 py-3">
      <span className="text-sm text-[var(--color-text-secondary)]">{label}</span>
      <span className="text-sm font-medium text-[var(--color-text-primary)]">{value}</span>
    </div>
  )
}
