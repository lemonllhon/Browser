import { useMemo, useState, type ReactNode } from 'react'
import { CheckCircle2, ChevronRight, Download, Plus, Search, Trash2, UploadCloud, X } from 'lucide-react'
import { Badge, Button, Checkbox, FormItem, Input, Textarea } from '../../../../../shared/components'
import { RpaSelect as Select } from '../ui/RpaSelect'
import { testRpaDesignerEmailAccount } from '../../../../../shared/backend/client'
import { stringFromUnknown } from '../model/configValue'
import { downloadJsonFile, downloadTextFile } from '../model/download'
import { errorToMessage } from '../model/errors'
import { emailCheckMethodOptions } from '../model/options'
import { formatDesignerDateTime } from '../logs/runModel'
import type { EmailAccountDraft } from './settingsModel'
import {
  isEmailAccountUnavailable,
  parseEmailAccountImportText,
  parseEmailAccountPool,
  serializeEmailAccountImportLine,
} from './settingsModel'

export function EmailAccountPoolEditor({
  value,
  onChange,
}: {
  value: string
  onChange: (value: string) => void
}) {
  const accounts = useMemo(() => parseEmailAccountPool(value), [value])
  const accountGroups = useMemo(() => {
    const unused = accounts.map((account, index) => ({ account, index })).filter(item => item.account.enabled && !item.account.used)
    const used = accounts.map((account, index) => ({ account, index })).filter(item => item.account.enabled && item.account.used)
    const disabled = accounts.map((account, index) => ({ account, index })).filter(item => !item.account.enabled)
    return { unused, used, disabled }
  }, [accounts])
  const [batchText, setBatchText] = useState('')
  const [batchOpen, setBatchOpen] = useState(false)
  const [exportOpen, setExportOpen] = useState(false)
  const [exportScope, setExportScope] = useState<'all' | 'visible' | 'selected'>('all')
  const [exportFormat, setExportFormat] = useState<'text' | 'json'>('text')
  const [groupFilter, setGroupFilter] = useState<'all' | 'unused' | 'used' | 'disabled'>('all')
  const [searchKeyword, setSearchKeyword] = useState('')
  const [selectedAccountIndexes, setSelectedAccountIndexes] = useState<Set<number>>(() => new Set())
  const [checkMessage, setCheckMessage] = useState('')
  const [testing, setTesting] = useState(false)

  const visibleAccountGroups = useMemo(() => {
    const keyword = searchKeyword.trim().toLowerCase()
    if (!keyword) return accountGroups
    const matches = (item: { account: EmailAccountDraft; index: number }) => {
      const account = item.account
      return [account.email, account.id, account.address, account.username, account.testMessage]
        .some(value => stringFromUnknown(value).toLowerCase().includes(keyword))
    }
    return {
      unused: accountGroups.unused.filter(matches),
      used: accountGroups.used.filter(matches),
      disabled: accountGroups.disabled.filter(matches),
    }
  }, [accountGroups, searchKeyword])

  const visibleAccountCount = groupFilter === 'unused'
    ? visibleAccountGroups.unused.length
    : groupFilter === 'used'
      ? visibleAccountGroups.used.length
      : groupFilter === 'disabled'
        ? visibleAccountGroups.disabled.length
        : visibleAccountGroups.unused.length + visibleAccountGroups.used.length + visibleAccountGroups.disabled.length

  const visibleAccountItems = groupFilter === 'unused'
    ? visibleAccountGroups.unused
    : groupFilter === 'used'
      ? visibleAccountGroups.used
      : groupFilter === 'disabled'
        ? visibleAccountGroups.disabled
        : [...visibleAccountGroups.unused, ...visibleAccountGroups.used, ...visibleAccountGroups.disabled]
  const visibleSelectedCount = visibleAccountItems.filter(item => selectedAccountIndexes.has(item.index)).length
  const selectedAccountCount = accounts.filter((_, index) => selectedAccountIndexes.has(index)).length
  const selectedUsedCount = accounts.filter((account, index) => selectedAccountIndexes.has(index) && account.used).length
  const unavailableAccountIndexes = accounts.map((account, index) => isEmailAccountUnavailable(account) ? index : -1).filter(index => index >= 0)

  function toggleAccountSelection(index: number, checked: boolean) {
    setSelectedAccountIndexes(current => {
      const next = new Set(current)
      if (checked) next.add(index)
      else next.delete(index)
      return next
    })
  }

  function toggleVisibleSelection(checked: boolean) {
    setSelectedAccountIndexes(current => {
      const next = new Set(current)
      for (const item of visibleAccountItems) {
        if (checked) next.add(item.index)
        else next.delete(item.index)
      }
      return next
    })
  }

  function commit(next: EmailAccountDraft[]) {
    onChange(JSON.stringify(next, null, 2))
    setCheckMessage('')
  }

  function updateAccount(index: number, patch: Partial<EmailAccountDraft>) {
    commit(accounts.map((account, currentIndex) => currentIndex === index ? { ...account, ...patch } : account))
  }

  function deleteAccount(index: number) {
    commit(accounts.filter((_, currentIndex) => currentIndex !== index))
    setSelectedAccountIndexes(current => new Set([...current]
      .filter(currentIndex => currentIndex !== index)
      .map(currentIndex => currentIndex > index ? currentIndex - 1 : currentIndex)))
  }

  function clearSelectedUsed() {
    const indexes = accounts.map((account, index) => selectedAccountIndexes.has(index) && account.used ? index : -1).filter(index => index >= 0)
    if (indexes.length === 0) {
      setCheckMessage('请先选择至少一个已使用账号')
      return
    }
    if (!window.confirm(`确定清除选中的 ${indexes.length} 个账号的“已使用”状态吗？`)) return
    const selected = new Set(indexes)
    commit(accounts.map((account, index) => selected.has(index) ? { ...account, used: false, usedAt: '' } : account))
    setSelectedAccountIndexes(new Set())
    setCheckMessage(`已清除 ${indexes.length} 个账号的已使用状态，请保存账号池生效`)
  }

  function deleteUnavailableAccounts() {
    if (unavailableAccountIndexes.length === 0) {
      setCheckMessage('没有检测失败、禁用或邮箱格式无效的账号')
      return
    }
    if (!window.confirm(`确定删除 ${unavailableAccountIndexes.length} 个不可用账号吗？包含检测失败、禁用或邮箱格式无效的账号。`)) return
    const unavailable = new Set(unavailableAccountIndexes)
    commit(accounts.filter((_, index) => !unavailable.has(index)))
    setSelectedAccountIndexes(new Set())
    setCheckMessage(`已删除 ${unavailableAccountIndexes.length} 个不可用账号，请保存账号池生效`)
  }

  function deleteSelectedAccounts() {
    const indexes = accounts.map((_, index) => selectedAccountIndexes.has(index) ? index : -1).filter(index => index >= 0)
    if (indexes.length === 0) {
      setCheckMessage('请先选择至少一个要删除的账号')
      return
    }
    if (!window.confirm(`确定删除选中的 ${indexes.length} 个账号吗？此操作需要点击“保存账号池”后才会生效。`)) return
    const selected = new Set(indexes)
    commit(accounts.filter((_, index) => !selected.has(index)))
    setSelectedAccountIndexes(new Set())
    setCheckMessage(`已删除选中的 ${indexes.length} 个账号，请保存账号池生效`)
  }

  function addAccount() {
    commit([
      ...accounts,
      {
        id: `mail-${Date.now()}`,
        email: '',
        password: '',
        appPassword: '',
        enabled: true,
        checkMethod: 'auto',
        imapHost: 'outlook.office365.com',
        imapPort: '993',
        imapAccessToken: '',
        imapRefreshToken: '',
        imapClientId: '',
        imapClientSecret: '',
        imapTenantId: 'common',
        imapScope: '',
        imapTokenUrl: '',
        receiveUrl: '',
        graphAccessToken: '',
        graphRefreshToken: '',
        graphClientId: '',
        graphClientSecret: '',
        graphTenantId: 'common',
        graphScope: '',
        graphTokenUrl: '',
        outlookAccessToken: '',
        outlookRefreshToken: '',
        outlookClientId: '',
        outlookClientSecret: '',
        outlookTenantId: 'common',
        outlookBaseUrl: '',
        outlookMessagesUrl: '',
        outlookScope: '',
        outlookTokenUrl: '',
        used: false,
        usedAt: '',
        testStatus: '',
        testMessage: '',
        testMethod: '',
        testedAt: '',
      },
    ])
  }

  function clearAllAccounts() {
    if (accounts.length === 0) return
    if (!window.confirm(`确定删除当前账号池中的全部 ${accounts.length} 个账号吗？此操作需要点击“保存账号池”后才会生效。`)) return
    commit([])
    setBatchText('')
    setGroupFilter('all')
    setSearchKeyword('')
    setSelectedAccountIndexes(new Set())
    setCheckMessage(`已移除全部 ${accounts.length} 个账号，请保存账号池生效`)
  }

  function importBatch() {
    const imported = parseEmailAccountImportText(batchText)
    if (imported.length === 0) {
      setCheckMessage('没有识别到可导入账号；支持四段文本和账号池完整 JSON。')
      return
    }
    commit([...accounts, ...imported])
    setBatchText('')
    setBatchOpen(false)
    setCheckMessage(`已导入 ${imported.length} 个账号`)
  }

  function exportAccounts() {
    const selectedAccounts = exportScope === 'selected'
      ? accounts.filter((_, index) => selectedAccountIndexes.has(index))
      : exportScope === 'visible'
        ? visibleAccountItems.map(item => item.account)
        : accounts
    if (selectedAccounts.length === 0) {
      setCheckMessage(exportScope === 'selected' ? '请先选择至少一个要导出的账号' : '当前范围内没有可导出的账号')
      return
    }
    const timestamp = new Date().toISOString().replace(/[:.]/g, '-').slice(0, 19)
    const scopeName = exportScope === 'selected' ? 'selected' : exportScope === 'visible' ? 'filtered' : 'all'
    if (exportFormat === 'json') {
      downloadJsonFile(`trace-rpa-email-accounts-${scopeName}-${timestamp}.json`, {
        schemaVersion: 1,
        kind: 'trace-rpa-email-account-pool',
        exportedAt: new Date().toISOString(),
        count: selectedAccounts.length,
        accounts: selectedAccounts,
      })
    } else {
      downloadTextFile(
        `trace-rpa-email-accounts-${scopeName}-${timestamp}.txt`,
        selectedAccounts.map(serializeEmailAccountImportLine).join('\n'),
        'text/plain;charset=utf-8',
      )
    }
    setExportOpen(false)
    setCheckMessage(`已导出 ${selectedAccounts.length} 个账号；导出文件包含密码或 Token，请妥善保管`)
  }

  async function checkAccounts() {
    if (accounts.length === 0) {
      setCheckMessage('账号池为空')
      return
    }
    const enabledAccounts = accounts.filter(account => account.enabled)
    if (enabledAccounts.length === 0) {
      setCheckMessage('没有启用的账号')
      return
    }
    const invalid = enabledAccounts.filter(account => {
      const hasGraphAuth = Boolean(account.graphAccessToken || (account.graphRefreshToken && account.graphClientId))
      const hasOutlookAuth = Boolean(account.outlookAccessToken || (account.outlookRefreshToken && account.outlookClientId))
      const hasIMAPOAuth = Boolean(account.imapAccessToken || (account.imapRefreshToken && account.imapClientId))
      return !account.email.includes('@') || (!account.password && !account.appPassword && !account.receiveUrl && !hasIMAPOAuth && !hasGraphAuth && !hasOutlookAuth)
    })
    if (invalid.length > 0) {
      setCheckMessage(`${invalid.length} 个账号缺少邮箱格式或密码/API/Graph/Outlook REST 授权信息`)
      return
    }
    setTesting(true)
    setCheckMessage('正在测试邮箱账号，请稍候...')
    try {
      const results: Array<{ account: EmailAccountDraft; result: Awaited<ReturnType<typeof testRpaDesignerEmailAccount>> }> = []
      for (const account of enabledAccounts) {
        results.push({ account, result: await testRpaDesignerEmailAccount({ ...account }) })
      }
      const testedAt = new Date().toISOString()
      const resultByEmail = new Map(results.map(item => [item.account.email.toLowerCase(), item.result]))
      const nextAccounts = accounts.map(account => {
        const result = resultByEmail.get(account.email.toLowerCase())
        if (!result) return account
        return {
          ...account,
          testStatus: result.ok ? 'ok' : 'failed',
          testMessage: result.message || '',
          testMethod: result.method || account.checkMethod || '',
          testedAt,
        }
      })
      onChange(JSON.stringify(nextAccounts, null, 2))
      const okCount = results.filter(item => item.result.ok).length
      const failed = results.filter(item => !item.result.ok)
      if (failed.length === 0) {
        setCheckMessage(`测试通过：${okCount}/${results.length} 个账号可用`)
      } else {
        setCheckMessage(`测试完成：${okCount}/${results.length} 个账号可用；失败：${failed.map(item => `${item.result.email || item.account.email || '未知账号'}：${item.result.message || '不可用'}`).join('；')}`)
      }
    } catch (error) {
      setCheckMessage(errorToMessage(error, '测试邮箱账号失败'))
    } finally {
      setTesting(false)
    }
  }

  return (
    <div className="space-y-3 rounded-lg border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-3">
      <div className="flex flex-wrap items-center gap-2">
        <Button type="button" size="sm" variant="secondary" onClick={addAccount}>
          <Plus className="h-3.5 w-3.5" />
          添加账号
        </Button>
        <Button type="button" size="sm" variant="secondary" onClick={() => {
          setExportOpen(false)
          setBatchOpen(current => !current)
        }}>
          <UploadCloud className="h-3.5 w-3.5" />
          批量导入
        </Button>
        <Button
          type="button"
          size="sm"
          variant="secondary"
          onClick={() => {
            setBatchOpen(false)
            setExportScope(selectedAccountCount > 0 ? 'selected' : 'all')
            setExportOpen(current => !current)
          }}
          disabled={accounts.length === 0}
        >
          <Download className="h-3.5 w-3.5" />
          批量导出
        </Button>
        <Button type="button" size="sm" variant="ghost" onClick={() => void checkAccounts()} loading={testing}>
          {testing ? null : <CheckCircle2 className="h-3.5 w-3.5" />}
          检测可用性
        </Button>
        <Button type="button" size="sm" variant="ghost" className="text-[var(--color-error)] hover:text-[var(--color-error)]" onClick={clearAllAccounts} disabled={accounts.length === 0 || testing}>
          <Trash2 className="h-3.5 w-3.5" />
          一键删除全部
        </Button>
        <Button type="button" size="sm" variant="ghost" className="text-[var(--color-error)] hover:text-[var(--color-error)]" onClick={deleteUnavailableAccounts} disabled={unavailableAccountIndexes.length === 0 || testing}>
          <Trash2 className="h-3.5 w-3.5" />
          删除不可用账号
        </Button>
      </div>

      <div className="flex items-center gap-2 rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] px-2 py-1.5">
        <Search className="h-3.5 w-3.5 shrink-0 text-[var(--color-text-muted)]" />
        <Input
          value={searchKeyword}
          onChange={event => setSearchKeyword(event.target.value)}
          placeholder="搜索邮箱、账号 ID 或检测信息"
          className="h-8 border-0 bg-transparent px-1 shadow-none focus:ring-0"
        />
        {searchKeyword ? (
          <Button type="button" size="sm" variant="ghost" className="h-7 w-7 p-0" onClick={() => setSearchKeyword('')} title="清空搜索">
            <X className="h-3.5 w-3.5" />
          </Button>
        ) : null}
      </div>

      {batchOpen ? (
        <div className="space-y-2 rounded-md border border-[var(--color-accent)]/35 bg-[var(--color-accent-muted)]/35 p-3">
          <div className="text-xs font-semibold text-[var(--color-text-primary)]">批量导入 Hotmail / Outlook 账号</div>
          <Textarea
            rows={5}
            value={batchText}
            onChange={event => setBatchText(event.target.value)}
            placeholder={'支持四段文本，每行一个账号：\n邮箱----密码----client_id----refresh_token\n邮箱----密码----refresh_token----client_id\n也可粘贴“完整 JSON”导出内容'}
          />
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="text-[11px] text-[var(--color-text-muted)]">系统会按 UUID 格式自动识别 Client ID，导入后默认归入“未使用账号”。</div>
            <div className="flex items-center gap-2">
              <Button type="button" size="sm" variant="ghost" onClick={() => {
                setBatchText('')
                setBatchOpen(false)
              }}>取消</Button>
              <Button type="button" size="sm" variant="secondary" onClick={importBatch} disabled={!batchText.trim()}>
                <UploadCloud className="h-3.5 w-3.5" />
                确认导入
              </Button>
            </div>
          </div>
        </div>
      ) : null}

      {exportOpen ? (
        <div className="space-y-3 rounded-md border border-[var(--color-accent)]/35 bg-[var(--color-accent-muted)]/35 p-3">
          <div className="flex flex-wrap items-start justify-between gap-2">
            <div>
              <div className="text-xs font-semibold text-[var(--color-text-primary)]">批量导出 Hotmail / Outlook 账号</div>
              <div className="mt-1 text-[11px] text-[var(--color-text-muted)]">导出文件包含密码、Client ID 或 Token，请在可信设备中保存。</div>
            </div>
            <Button type="button" size="sm" variant="ghost" className="h-7 w-7 p-0" onClick={() => setExportOpen(false)} title="关闭批量导出">
              <X className="h-3.5 w-3.5" />
            </Button>
          </div>
          <div className="grid items-end gap-3 md:grid-cols-2">
            <FormItem label="导出范围">
              <Select
                value={exportScope}
                onChange={event => setExportScope(event.target.value as 'all' | 'visible' | 'selected')}
                options={[
                  { value: 'all', label: `全部账号（${accounts.length}）` },
                  { value: 'visible', label: `当前筛选结果（${visibleAccountItems.length}）` },
                  { value: 'selected', label: `已选账号（${selectedAccountCount}）`, disabled: selectedAccountCount === 0 },
                ]}
              />
            </FormItem>
            <FormItem label="导出格式">
              <Select
                value={exportFormat}
                onChange={event => setExportFormat(event.target.value as 'text' | 'json')}
                options={[
                  { value: 'text', label: '四段文本（可直接批量导入）' },
                  { value: 'json', label: '完整 JSON（保留全部配置）' },
                ]}
              />
            </FormItem>
          </div>
          <div className="flex justify-end gap-2">
            <Button type="button" size="sm" variant="ghost" onClick={() => setExportOpen(false)}>取消</Button>
            <Button type="button" size="sm" variant="secondary" onClick={exportAccounts}>
              <Download className="h-3.5 w-3.5" />
              确认导出
            </Button>
          </div>
        </div>
      ) : null}

      <div className="flex flex-wrap items-center gap-1 rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-1">
        {([
          ['all', `全部 ${accounts.length}`],
          ['unused', `未使用 ${accountGroups.unused.length}`],
          ['used', `已使用 ${accountGroups.used.length}`],
          ['disabled', `禁用 ${accountGroups.disabled.length}`],
        ] as const).map(([value, label]) => (
          <Button
            key={value}
            type="button"
            size="sm"
            variant={groupFilter === value ? 'secondary' : 'ghost'}
            className="h-7"
            onClick={() => setGroupFilter(value)}
          >
            {label}
          </Button>
        ))}
      </div>

      <div className="flex flex-wrap items-center gap-2 rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] px-2 py-1.5">
        <Checkbox
          checked={visibleAccountItems.length > 0 && visibleSelectedCount === visibleAccountItems.length}
          indeterminate={visibleSelectedCount > 0 && visibleSelectedCount < visibleAccountItems.length}
          onChange={toggleVisibleSelection}
          disabled={visibleAccountItems.length === 0}
          label="全选当前列表"
          className="text-xs text-[var(--color-text-muted)]"
        />
        <span className="text-xs text-[var(--color-text-muted)]">已选 {selectedAccountCount} 个</span>
        <Button
          type="button"
          size="sm"
          variant="ghost"
          className="text-[var(--color-error)] hover:text-[var(--color-error)]"
          onClick={deleteSelectedAccounts}
          disabled={selectedAccountCount === 0 || testing}
        >
          <Trash2 className="h-3.5 w-3.5" />
          删除所选
        </Button>
        <Button type="button" size="sm" variant="secondary" onClick={clearSelectedUsed} disabled={selectedUsedCount === 0 || testing}>
          清除已使用状态
        </Button>
        {selectedAccountCount > 0 ? (
          <Button type="button" size="sm" variant="ghost" onClick={() => setSelectedAccountIndexes(new Set())}>
            清除选择
          </Button>
        ) : null}
      </div>

      <div className="max-h-[420px] space-y-2 overflow-auto pr-1">
        {accounts.length === 0 ? (
          <div className="rounded-md border border-dashed border-[var(--color-border-muted)] px-3 py-6 text-center text-xs text-[var(--color-text-muted)]">暂无账号，可添加单个账号或批量导入。</div>
        ) : visibleAccountCount === 0 ? (
          <div className="rounded-md border border-dashed border-[var(--color-border-muted)] px-3 py-6 text-center text-xs text-[var(--color-text-muted)]">没有匹配当前搜索或分组条件的账号。</div>
        ) : (
          <>
            {groupFilter === 'all' || groupFilter === 'unused' ? <EmailAccountGroup title="未使用账号" emptyText="没有未使用账号" items={visibleAccountGroups.unused}>
              {({ account, index }) => <EmailAccountCard key={`${account.id || account.email || index}-${index}`} account={account} index={index} updateAccount={updateAccount} selected={selectedAccountIndexes.has(index)} onToggleSelected={toggleAccountSelection} onDeleteAccount={deleteAccount} />}
            </EmailAccountGroup> : null}
            {groupFilter === 'all' || groupFilter === 'used' ? <EmailAccountGroup title="已使用账号" emptyText="没有已使用账号" items={visibleAccountGroups.used}>
              {({ account, index }) => <EmailAccountCard key={`${account.id || account.email || index}-${index}`} account={account} index={index} updateAccount={updateAccount} selected={selectedAccountIndexes.has(index)} onToggleSelected={toggleAccountSelection} onDeleteAccount={deleteAccount} />}
            </EmailAccountGroup> : null}
            {groupFilter === 'all' || groupFilter === 'disabled' ? <EmailAccountGroup title="禁用账号" emptyText="没有禁用账号" items={visibleAccountGroups.disabled}>
              {({ account, index }) => <EmailAccountCard key={`${account.id || account.email || index}-${index}`} account={account} index={index} updateAccount={updateAccount} selected={selectedAccountIndexes.has(index)} onToggleSelected={toggleAccountSelection} onDeleteAccount={deleteAccount} />}
            </EmailAccountGroup> : null}
          </>
        )}
      </div>

      {checkMessage ? <div className="rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] px-3 py-2 text-xs text-[var(--color-text-muted)]">{checkMessage}</div> : null}
    </div>
  )
}

function EmailAccountGroup({
  title,
  emptyText,
  items,
  children,
}: {
  title: string
  emptyText: string
  items: Array<{ account: EmailAccountDraft; index: number }>
  children: (item: { account: EmailAccountDraft; index: number }) => ReactNode
}) {
  return (
    <div className="space-y-2 rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] p-2">
      <div className="flex items-center justify-between gap-2">
        <div className="text-xs font-semibold text-[var(--color-text-primary)]">{title}</div>
        <Badge variant={items.length > 0 ? 'success' : 'default'}>{items.length}</Badge>
      </div>
      {items.length === 0 ? (
        <div className="rounded-md border border-dashed border-[var(--color-border-muted)] px-3 py-3 text-center text-xs text-[var(--color-text-muted)]">{emptyText}</div>
      ) : items.map(item => children(item))}
    </div>
  )
}

function EmailAccountCard({
  account,
  index,
  updateAccount,
  selected,
  onToggleSelected,
  onDeleteAccount,
}: {
  account: EmailAccountDraft
  index: number
  updateAccount: (index: number, patch: Partial<EmailAccountDraft>) => void
  selected: boolean
  onToggleSelected: (index: number, checked: boolean) => void
  onDeleteAccount: (index: number) => void
}) {
  const [accountExpanded, setAccountExpanded] = useState(false)
  const usedAt = account.usedAt || ''
  const testStatus = account.testStatus || ''
  const testVariant = testStatus === 'ok' ? 'success' : testStatus === 'failed' ? 'warning' : 'default'
  return (
    <div className={`rounded-md border bg-[var(--color-bg-surface)] ${selected ? 'border-[var(--color-accent)] ring-1 ring-[var(--color-accent)]/30' : 'border-[var(--color-border-muted)]'}`}>
      <button
        type="button"
        aria-expanded={accountExpanded}
        onClick={() => setAccountExpanded(current => !current)}
        className="flex w-full cursor-pointer flex-wrap items-center gap-2 border-0 bg-transparent px-3 py-2 text-left"
      >
        <Checkbox
          checked={selected}
          onChange={checked => onToggleSelected(index, checked)}
          onClick={event => event.stopPropagation()}
          onPointerDown={event => event.stopPropagation()}
          ariaLabel={`选择账号 ${account.email || index + 1}`}
          className="shrink-0"
        />
        <ChevronRight className={`h-3.5 w-3.5 shrink-0 text-[var(--color-text-muted)] transition-transform ${accountExpanded ? 'rotate-90' : ''}`} />
        <Badge variant={account.enabled ? (account.used ? 'default' : 'success') : 'warning'}>{account.enabled ? (account.used ? '已使用' : '未使用') : '禁用'}</Badge>
        <span className="min-w-0 flex-1 truncate text-xs font-medium text-[var(--color-text-primary)]">{account.email || '未填写邮箱地址'}</span>
        {testStatus ? <Badge variant={testVariant}>{testStatus === 'ok' ? `检测可用 · ${account.testMethod || account.checkMethod}` : '检测失败'}</Badge> : null}
        <span className="text-[11px] text-[var(--color-text-muted)]">{accountExpanded ? '收起' : '展开编辑'}</span>
      </button>
      {accountExpanded ? (
      <div className="grid items-center gap-2 border-t border-[var(--color-border-muted)] p-2 md:grid-cols-[minmax(0,1fr)_minmax(0,0.85fr)_minmax(0,1fr)_72px]">
      <div className="md:col-span-4 flex flex-wrap items-center gap-2">
        <Badge variant={account.enabled ? (account.used ? 'default' : 'success') : 'warning'}>{account.enabled ? (account.used ? '已使用' : '未使用') : '禁用'}</Badge>
        {testStatus ? <Badge variant={testVariant}>{testStatus === 'ok' ? '检测可用' : '检测失败'}</Badge> : null}
        {account.testMethod ? <span className="text-[11px] text-[var(--color-text-muted)]">查信：{account.testMethod}</span> : null}
        {usedAt ? <span className="text-[11px] text-[var(--color-text-muted)]">使用时间：{formatDesignerDateTime(usedAt)}</span> : null}
        {account.testedAt ? <span className="text-[11px] text-[var(--color-text-muted)]">检测时间：{formatDesignerDateTime(account.testedAt)}</span> : null}
      </div>
      <Input value={account.email} onChange={event => updateAccount(index, { email: event.target.value })} placeholder="邮箱地址" />
      <Input value={account.appPassword || account.password} onChange={event => updateAccount(index, { appPassword: event.target.value })} placeholder="密码 / App Password" type="password" />
      <Input value={account.receiveUrl} onChange={event => updateAccount(index, { receiveUrl: event.target.value })} placeholder="收信 API URL（可选）" />
      <Button type="button" size="sm" variant="ghost" className="h-9" onClick={() => onDeleteAccount(index)}>
        <Trash2 className="h-3.5 w-3.5" />
        删除
      </Button>
      <div className="grid items-center gap-2 md:col-span-4 md:grid-cols-[140px_minmax(0,1fr)_90px_110px_118px]">
        <Select value={account.checkMethod || 'auto'} onChange={event => updateAccount(index, { checkMethod: event.target.value })} options={emailCheckMethodOptions} />
        <Input value={account.imapHost} onChange={event => updateAccount(index, { imapHost: event.target.value })} placeholder="IMAP Host" />
        <Input value={account.imapPort} onChange={event => updateAccount(index, { imapPort: event.target.value })} placeholder="993" />
        <Select value={account.enabled ? 'true' : 'false'} onChange={event => updateAccount(index, { enabled: event.target.value === 'true' })} options={[{ value: 'true', label: '启用' }, { value: 'false', label: '禁用' }]} />
        <Select value={account.used ? 'true' : 'false'} onChange={event => updateAccount(index, { used: event.target.value === 'true', usedAt: event.target.value === 'true' ? new Date().toISOString() : '' })} options={[{ value: 'false', label: '未使用' }, { value: 'true', label: '已使用' }]} />
      </div>
      <div className="md:col-span-4 text-[11px] font-medium text-[var(--color-text-muted)]">IMAP OAuth2（四段账号优先使用）</div>
      <div className="grid items-center gap-2 md:col-span-4 md:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
        <Input value={account.imapClientId} onChange={event => updateAccount(index, { imapClientId: event.target.value })} placeholder="IMAP OAuth Client ID" />
        <Input value={account.imapRefreshToken} onChange={event => updateAccount(index, { imapRefreshToken: event.target.value })} placeholder="IMAP OAuth Refresh Token" type="password" />
      </div>
      <div className="grid items-center gap-2 md:col-span-4 md:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_120px]">
        <Input value={account.imapAccessToken} onChange={event => updateAccount(index, { imapAccessToken: event.target.value })} placeholder="IMAP OAuth Access Token（可选）" type="password" />
        <Input value={account.imapClientSecret} onChange={event => updateAccount(index, { imapClientSecret: event.target.value })} placeholder="Client Secret（公开客户端留空）" type="password" />
        <Input value={account.imapTenantId} onChange={event => updateAccount(index, { imapTenantId: event.target.value })} placeholder="common" />
      </div>
      <div className="grid items-center gap-2 md:col-span-4 md:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
        <Input value={account.imapScope} onChange={event => updateAccount(index, { imapScope: event.target.value })} placeholder="IMAP OAuth Scope（可选，导入账号建议留空沿用原授权）" />
        <Input value={account.imapTokenUrl} onChange={event => updateAccount(index, { imapTokenUrl: event.target.value })} placeholder="IMAP OAuth Token URL（可选）" />
      </div>
      <div className="md:col-span-4 text-[11px] font-medium text-[var(--color-text-muted)]">Microsoft Graph</div>
      <div className="grid items-center gap-2 md:col-span-4 md:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
        <Input value={account.graphAccessToken} onChange={event => updateAccount(index, { graphAccessToken: event.target.value })} placeholder="Graph Access Token（可选）" type="password" />
        <Input value={account.graphRefreshToken} onChange={event => updateAccount(index, { graphRefreshToken: event.target.value })} placeholder="Graph Refresh Token（可选）" type="password" />
      </div>
      <div className="grid items-center gap-2 md:col-span-4 md:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_120px]">
        <Input value={account.graphClientId} onChange={event => updateAccount(index, { graphClientId: event.target.value })} placeholder="Graph Client ID" />
        <Input value={account.graphClientSecret} onChange={event => updateAccount(index, { graphClientSecret: event.target.value })} placeholder="Graph Client Secret（可选）" type="password" />
        <Input value={account.graphTenantId} onChange={event => updateAccount(index, { graphTenantId: event.target.value })} placeholder="common" />
      </div>
      <div className="grid items-center gap-2 md:col-span-4 md:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
        <Input value={account.graphScope} onChange={event => updateAccount(index, { graphScope: event.target.value })} placeholder="Graph Scope（可选，批量导入账号建议留空）" />
        <Input value={account.graphTokenUrl} onChange={event => updateAccount(index, { graphTokenUrl: event.target.value })} placeholder="Graph Token URL（可选）" />
      </div>
      <div className="md:col-span-4 text-[11px] font-medium text-[var(--color-text-muted)]">Outlook REST</div>
      <div className="grid items-center gap-2 md:col-span-4 md:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
        <Input value={account.outlookAccessToken} onChange={event => updateAccount(index, { outlookAccessToken: event.target.value })} placeholder="Outlook Access Token（可选）" type="password" />
        <Input value={account.outlookRefreshToken} onChange={event => updateAccount(index, { outlookRefreshToken: event.target.value })} placeholder="Outlook Refresh Token（可选）" type="password" />
      </div>
      <div className="grid items-center gap-2 md:col-span-4 md:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_120px]">
        <Input value={account.outlookClientId} onChange={event => updateAccount(index, { outlookClientId: event.target.value })} placeholder="Outlook Client ID" />
        <Input value={account.outlookClientSecret} onChange={event => updateAccount(index, { outlookClientSecret: event.target.value })} placeholder="Outlook Client Secret（可选）" type="password" />
        <Input value={account.outlookTenantId} onChange={event => updateAccount(index, { outlookTenantId: event.target.value })} placeholder="common" />
      </div>
      <div className="grid items-center gap-2 md:col-span-4 md:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
        <Input value={account.outlookBaseUrl} onChange={event => updateAccount(index, { outlookBaseUrl: event.target.value })} placeholder="Outlook API Base URL（默认 https://outlook.office.com/api/v2.0）" />
        <Input value={account.outlookMessagesUrl} onChange={event => updateAccount(index, { outlookMessagesUrl: event.target.value })} placeholder="Messages URL 覆盖（可选）" />
      </div>
      <div className="grid items-stretch gap-2 md:col-span-4">
        <Input value={account.outlookScope} onChange={event => updateAccount(index, { outlookScope: event.target.value })} placeholder="Outlook Token Scope（可选；留空兼容 GuJumpgate Outlook transport）" />
        <Input value={account.outlookTokenUrl} onChange={event => updateAccount(index, { outlookTokenUrl: event.target.value })} placeholder="Outlook Token URL（可选）" />
      </div>
      {account.testMessage ? <div className="md:col-span-4 rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)] px-2 py-1 text-[11px] text-[var(--color-text-muted)]">{account.testMessage}</div> : null}
      <div className="md:col-span-4 flex flex-wrap items-center gap-2">
        <Button type="button" size="sm" variant="secondary" onClick={() => updateAccount(index, { used: false, usedAt: '' })}>恢复未使用</Button>
        <Button type="button" size="sm" variant="ghost" onClick={() => updateAccount(index, { used: true, usedAt: account.usedAt || new Date().toISOString() })}>标记已使用</Button>
        <Button type="button" size="sm" variant="ghost" onClick={() => updateAccount(index, { testStatus: '', testMessage: '', testMethod: '', testedAt: '' })}>清除检测状态</Button>
      </div>
      </div>
      ) : null}
    </div>
  )
}
