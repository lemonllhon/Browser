import { useEffect, useState } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import { Button, Card, Checkbox, FormItem, Input, Select, toast } from '../../../shared/components'
import { copyBrowserProfile } from '../api'
import { useBrowserSharedData } from '../stores/browserSharedDataStore'

export function BrowserCopyPage() {
  const { id } = useParams()
  const navigate = useNavigate()
  const [sourceId, setSourceId] = useState(id || '')
  const [targetName, setTargetName] = useState('')
  const [saving, setSaving] = useState(false)
  const [copyExtensions, setCopyExtensions] = useState(false)
  const sharedData = useBrowserSharedData(['profiles'])
  const profiles = sharedData.profiles

  useEffect(() => {
    setSourceId(id || '')
  }, [id])

  useEffect(() => {
    if (!sharedData.loaded.profiles) return
    setSourceId(current => {
      if (current && profiles.some(item => item.profileId === current)) return current
      return profiles[0]?.profileId || ''
    })
  }, [profiles, sharedData.loaded.profiles])

  const sourceProfile = profiles.find(item => item.profileId === sourceId)

  const handleCopy = async () => {
    if (!sourceProfile || !targetName) {
      toast.error('请填写目标名称')
      return
    }
    setSaving(true)
    try {
      await copyBrowserProfile(sourceProfile.profileId, targetName, copyExtensions)
      toast.success('配置已复制')
      navigate('/browser/list')
    } catch (error) {
      toast.error(error instanceof Error ? error.message : '复制失败')
    } finally {
      setSaving(false)
    }
  }

  return (
    <div className="space-y-5 animate-fade-in">
      <div className="flex items-center justify-between">
        <div>
          <h1 className="text-xl font-semibold text-[var(--color-text-primary)]">配置复制</h1>
          <p className="text-sm text-[var(--color-text-muted)] mt-1">基于现有配置快速创建</p>
        </div>
        <div className="flex gap-2">
          <Button variant="secondary" size="sm" onClick={() => navigate('/browser/list')}>返回列表</Button>
          <Button size="sm" onClick={handleCopy} loading={saving} disabled={copyExtensions && !!sourceProfile?.running}>生成配置</Button>
        </div>
      </div>

      <Card title="复制设置" subtitle="选择源配置并设置名称">
        <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
          <FormItem label="源配置">
            <Select
              value={sourceId}
              onChange={e => setSourceId(e.target.value)}
              options={profiles.map(item => ({ value: item.profileId, label: item.profileName }))}
            />
          </FormItem>
          <FormItem label="新配置名称">
            <Input value={targetName} onChange={e => setTargetName(e.target.value)} placeholder="请输入名称" />
          </FormItem>
          <div className="space-y-2 md:col-span-2">
            <Checkbox checked={copyExtensions} onChange={setCopyExtensions} disabled={saving} label="复制插件及插件数据" />
            <p className="text-xs text-[var(--color-text-muted)]">保留插件设置、油猴脚本等数据及原有绑定方式，不复制网站 Cookie、登录状态和浏览记录。复制插件数据前请先停止源实例。</p>
          </div>
          {sourceProfile && (
            <div className="rounded-lg border border-[var(--color-border-default)] bg-[var(--color-bg-secondary)] px-3 py-2 text-xs text-[var(--color-text-muted)] md:self-end">
              复制用户意图，后端生成新的安全种子；不会复制 Chromium personaId。
            </div>
          )}
        </div>
      </Card>
    </div>
  )
}
