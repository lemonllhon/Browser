import { useCallback, useEffect, useMemo, useState } from 'react'
import { Button, Input, Modal, toast } from '../../../../../shared/components'
import {
  onRpaDesignerParameterPrompt,
  resolveRpaDesignerParameterPrompt,
  type ProtoRpaDesignerParameterPrompt,
  type ProtoRpaDesignerParameterPromptField,
} from '../../../../../shared/backend/client'
import { errorToMessage } from '../model/errors'

const modalWidth = '480px'

type Props = {
  /** 仅响应该运行 ID 的提醒；留空响应全部（用于运行历史面板等场景）。 */
  runId?: string
}

/**
 * 参数提醒弹窗：监听 parameter-prompt 节点发出的运行中交互事件，
 * 收集用户输入后回传后端。「使用默认值」与关闭均按默认值立即 resolve，
 * 保证后端等待必有返回、运行不被交互卡死。
 */
export function ParameterPromptDialog({ runId }: Props) {
  const [prompt, setPrompt] = useState<ProtoRpaDesignerParameterPrompt | null>(null)
  const [values, setValues] = useState<Record<string, string>>({})
  const [submitting, setSubmitting] = useState(false)

  useEffect(() => {
    return onRpaDesignerParameterPrompt(next => {
      if (runId && next.runId && next.runId !== runId) {
        return
      }
      setPrompt(current => {
        if (current) {
          // 已有未处理提醒时丢弃旧提醒（按默认值回落），避免队列积压。
          void resolveRpaDesignerParameterPrompt({ runId: current.runId, promptId: current.promptId, values: {} }).catch(() => {})
        }
        return next
      })
      setValues(Object.fromEntries(next.fields.map(field => [field.name, field.defaultValue])))
    })
  }, [runId])

  const submit = useCallback(async (useDefaults: boolean) => {
    if (!prompt) {
      return
    }
    setSubmitting(true)
    try {
      const payload: Record<string, unknown> = {}
      if (!useDefaults) {
        for (const field of prompt.fields) {
          const value = values[field.name]
          if (typeof value === 'string' && value.trim() !== '') {
            payload[field.name] = value.trim()
          }
        }
      }
      const ok = await resolveRpaDesignerParameterPrompt({ runId: prompt.runId, promptId: prompt.promptId, values: payload })
      if (!ok) {
        toast.error('参数提交失败：后端拒绝该参数提醒，可能已超时')
      }
    } catch (error) {
      toast.error(errorToMessage(error, '参数提交失败'))
    } finally {
      setSubmitting(false)
      setPrompt(null)
      setValues({})
    }
  }, [prompt, values])

  const remainingSeconds = useMemo(() => {
    if (!prompt) {
      return 0
    }
    return Math.max(1, Math.round(prompt.timeoutMs / 1000))
  }, [prompt])

  return (
    <Modal
      open={Boolean(prompt)}
      onClose={() => { void submit(true) }}
      title="工作流请求参数输入"
      width={modalWidth}
      footer={
        <>
          <Button variant="secondary" onClick={() => { void submit(true) }} disabled={submitting}>
            使用默认值
          </Button>
          <Button onClick={() => { void submit(false) }} loading={submitting}>
            提交参数
          </Button>
        </>
      }
    >
      {prompt ? (
        <div className="space-y-3">
          <p className="text-xs text-muted-foreground">
            运行 {prompt.runId || '(当前运行)'} 正在等待参数输入，约 {remainingSeconds} 秒后自动使用默认值继续。
          </p>
          {prompt.fields.map((field: ProtoRpaDesignerParameterPromptField) => (
            <label key={field.name} className="block space-y-1">
              <span className="text-sm font-medium">{field.label}</span>
              <Input
                value={values[field.name] ?? ''}
                onChange={event => setValues(current => ({ ...current, [field.name]: event.target.value }))}
                placeholder={field.defaultValue}
                autoFocus={prompt.fields[0]?.name === field.name}
              />
            </label>
          ))}
        </div>
      ) : null}
    </Modal>
  )
}
