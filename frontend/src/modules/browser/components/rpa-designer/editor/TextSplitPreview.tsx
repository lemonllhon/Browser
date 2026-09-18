import { useEffect, useState } from 'react'
import { Copy } from 'lucide-react'
import { previewRpaDesignerTextSplit, type RpaTextSplitPreview } from '../../../../../shared/backend/client'
import { Button, Textarea, toast } from '../../../../../shared/components'
import { errorToMessage } from '../model/errors'
import type { WorkflowNodeConfig } from '../model/types'

const presets = [
  { label: '验证码', sample: '01234567', patch: { mode: 'characters' } },
  { label: '逗号列表', sample: 'apple, banana, cherry', patch: { mode: 'delimiter', separator: ',', trimItems: true } },
  { label: '多行文本', sample: '第一行\n第二行\n第三行', patch: { mode: 'lines' } },
  { label: '固定长度', sample: '00112233', patch: { mode: 'fixed-length', chunkSize: 2 } },
  { label: '多种分隔符', sample: 'apple,banana;cherry orange', patch: { mode: 'regex-split', pattern: '[,;\\s]+', regexFlags: '' } },
  { label: '提取数字', sample: '订单 A123，订单 B456', patch: { mode: 'regex-match', pattern: '\\d+', captureGroup: 0, regexFlags: '' } },
]

export function TextSplitPreview({ config, onChange }: {
  config: WorkflowNodeConfig
  onChange: (key: string, value: unknown) => void
}) {
  const [sample, setSample] = useState(typeof config.text === 'string' && config.text && !config.text.includes('{{') ? config.text : '01234567')
  const [preview, setPreview] = useState<RpaTextSplitPreview | null>(null)
  const [error, setError] = useState('')
  const [pending, setPending] = useState(false)
  const name = String(config.variableName || 'splitResult').trim()
  const request = JSON.stringify({ ...config, inputSource: 'text', text: sample })

  useEffect(() => {
    let cancelled = false
    setPending(true)
    setError('')
    setPreview(null)
    const timer = window.setTimeout(() => {
      void previewRpaDesignerTextSplit(JSON.parse(request)).then(result => {
        if (!cancelled) setPreview(result)
      }).catch(err => {
        if (!cancelled) setError(errorToMessage(err, '拆分预览失败'))
      }).finally(() => {
        if (!cancelled) setPending(false)
      })
    }, 300)
    return () => { cancelled = true; window.clearTimeout(timer) }
  }, [request])

  async function copy(value: string) {
    try {
      await navigator.clipboard.writeText(value)
      toast.success('已复制引用，可粘贴到后续节点')
    } catch {
      toast.error('复制失败，请手动复制引用')
    }
  }

  return <section className="space-y-3 rounded-lg border border-[var(--color-border-default)] p-3">
    <div className="text-sm font-semibold">拆分预览与后续使用</div>
    <div className="flex flex-wrap gap-2">
      {presets.map(preset => <Button key={preset.label} size="sm" variant="secondary" onClick={() => {
        Object.entries(preset.patch).forEach(([key, value]) => onChange(key, value))
        setSample(preset.sample)
      }}>{preset.label}</Button>)}
    </div>
    <label className="block text-xs text-[var(--color-text-muted)]" htmlFor="text-split-sample">示例文本（仅用于预览，运行时使用上方配置的输入）</label>
    <Textarea id="text-split-sample" value={sample} onChange={event => setSample(event.target.value)} rows={3} />
    {pending ? <p role="status" className="text-xs text-[var(--color-text-muted)]">正在预览…</p> : null}
    {error ? <p role="alert" className="text-xs text-[var(--color-error)]">{error}</p> : null}
    {preview ? <>
      <p role="status" className="text-xs">共 {preview.count} 项 · 索引从 0 开始{preview.truncated ? ' · 仅展示前 100 项' : ''}</p>
      <pre className="max-h-40 overflow-auto whitespace-pre-wrap break-all rounded bg-[var(--color-bg-secondary)] p-2 text-xs">{JSON.stringify(preview.items)}</pre>
      <div className="max-h-48 overflow-auto">
        <table className="w-full text-left text-xs"><thead><tr><th className="p-1">索引</th><th>内容</th><th>后续节点引用</th></tr></thead>
          <tbody>{preview.items.map((item, index) => <tr key={index}><td className="p-1">{index}</td><td className="max-w-44 break-all">{JSON.stringify(item)}</td><td><button type="button" className="break-all font-mono text-[var(--color-accent)]" onClick={() => void copy(`{{variables.${name}.${index}}}`)}>{`{{variables.${name}.${index}}}`}</button></td></tr>)}</tbody>
        </table>
      </div>
    </> : null}
    <div className="space-y-2 text-xs text-[var(--color-text-muted)]">
      <p>表单按顺序填写：选择器匹配一组输入框，值填写完整数组引用。每个数组项写入一个输入框，数量不一致时会提示。</p>
      <Button size="sm" variant="secondary" onClick={() => void copy(`{{variables.${name}}}`)}><Copy className="h-3 w-3" />{`{{variables.${name}}}`}</Button>
      <p>单独填写某个输入框：复制上表中对应索引的引用。循环数据节点选择此变量作为数组来源，也可逐项处理。</p>
      <button type="button" className="font-mono text-[var(--color-accent)]" onClick={() => void copy(`{{variables.${name}.length}}`)}>{`数量：{{variables.${name}.length}}`}</button>
      <p>多格验证码示例选择器：<code>{'input[name="launch_code[]"]'}</code>。选择器匹配 8 个输入框时，数组也应有 8 项。</p>
    </div>
  </section>
}
