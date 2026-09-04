import { useEffect, useMemo, useRef, useState } from 'react'
import type { ChangeEvent } from 'react'
import { createPortal } from 'react-dom'
import { Calendar, Check, ChevronLeft, ChevronRight, Clock } from 'lucide-react'
import { useAnchoredPopup } from '../../BrowserThemeControls'

/**
 * Theme-aware date/time pickers for RPA panels. They replace native
 * `input[type=date|time|datetime-local]` controls with custom popups that
 * follow the app token system, while keeping the same value formats and
 * event-style onChange callbacks used by existing field editors.
 */

function pad(value: number): string {
  return String(value).padStart(2, '0')
}

function splitDate(value: string): { year: number; month: number; day: number } | null {
  const match = /^(\d{4})-(\d{2})-(\d{2})/.exec((value || '').trim())
  if (!match) return null
  return { year: Number(match[1]), month: Number(match[2]), day: Number(match[3]) }
}

function splitTime(value: string): { hour: number; minute: number; second: number } | null {
  const match = /^(\d{1,2}):(\d{2})(?::(\d{2}))?/.exec((value || '').trim())
  if (!match) return null
  return { hour: Number(match[1]), minute: Number(match[2]), second: match[3] ? Number(match[3]) : 0 }
}

function todayParts(): { year: number; month: number; day: number } {
  const now = new Date()
  return { year: now.getFullYear(), month: now.getMonth() + 1, day: now.getDate() }
}

const WEEKDAY_LABELS = ['一', '二', '三', '四', '五', '六', '日']

function monthMatrix(year: number, month: number): (number | null)[][] {
  const daysInMonth = new Date(year, month, 0).getDate()
  const firstWeekday = (new Date(year, month - 1, 1).getDay() + 6) % 7
  const cells: (number | null)[] = Array.from({ length: firstWeekday }, () => null)
  for (let day = 1; day <= daysInMonth; day += 1) cells.push(day)
  while (cells.length % 7 !== 0) cells.push(null)
  const weeks: (number | null)[][] = []
  for (let index = 0; index < cells.length; index += 7) weeks.push(cells.slice(index, index + 7))
  return weeks
}

function usePopupClose(open: boolean, rootRef: { current: HTMLDivElement | null }, onClose: () => void) {
  useEffect(() => {
    if (!open) return
    const handlePointerDown = (event: PointerEvent) => {
      const target = event.target as Node
      if (!rootRef.current?.contains(target) && !(event.target as HTMLElement)?.closest?.('[data-rpa-picker-popup="true"]')) {
        onClose()
      }
    }
    document.addEventListener('pointerdown', handlePointerDown)
    return () => document.removeEventListener('pointerdown', handlePointerDown)
  }, [open, rootRef, onClose])
}

function PickerShell({
  rootRef,
  className = '',
  icon,
  displayValue,
  placeholder,
  open,
  onToggle,
  ariaLabel,
}: {
  rootRef: { current: HTMLDivElement | null }
  className?: string
  icon: React.ReactNode
  displayValue: string
  placeholder: string
  open: boolean
  onToggle: () => void
  ariaLabel?: string
}) {
  return (
    <div ref={rootRef} className={`relative min-w-0 ${className}`}>
      <button
        type="button"
        role="combobox"
        aria-expanded={open}
        aria-haspopup="dialog"
        aria-label={ariaLabel || placeholder}
        onClick={onToggle}
        onKeyDown={event => {
          if (event.key === 'Escape' && open) {
            event.preventDefault()
            onToggle()
          }
        }}
        className="flex h-9 w-full items-center gap-2 rounded-lg border border-[var(--color-border-default)] bg-[var(--color-bg-surface)] px-3 text-left text-sm text-[var(--color-text-primary)] shadow-[var(--shadow-sm)] transition-colors hover:border-[var(--color-border-strong)]"
      >
        <span className="shrink-0 text-[var(--color-text-muted)]">{icon}</span>
        <span className={`min-w-0 flex-1 truncate ${displayValue ? '' : 'text-[var(--color-text-muted)]'}`}>{displayValue || placeholder}</span>
        <ChevronRight className={`h-4 w-4 shrink-0 text-[var(--color-text-muted)] transition-transform ${open ? 'rotate-90' : ''}`} />
      </button>
    </div>
  )
}

function PopupFrame({ popupRef, style, children, width }: {
  popupRef: { current: HTMLDivElement | null }
  style: React.CSSProperties | undefined
  children: React.ReactNode
  width: number
}) {
  if (!style) return null
  return createPortal(
    <div ref={popupRef} data-rpa-picker-popup="true" style={{ ...style, width }} className="rounded-lg border border-[var(--color-border-strong)] bg-[var(--color-bg-elevated)] p-3 text-[var(--color-text-primary)] shadow-[var(--shadow-lg)]">
      {children}
    </div>,
    document.body,
  )
}

function CalendarGrid({ year, month, selected, today, onPick }: {
  year: number
  month: number
  selected: string
  today: string
  onPick: (day: number) => void
}) {
  const weeks = useMemo(() => monthMatrix(year, month), [year, month])
  return (
    <div>
      <div className="mb-1 grid grid-cols-7 gap-1">
        {WEEKDAY_LABELS.map(label => (
          <span key={label} className="py-1 text-center text-[11px] font-medium text-[var(--color-text-muted)]">{label}</span>
        ))}
      </div>
      <div className="space-y-1">
        {weeks.map((week, weekIndex) => (
          <div key={weekIndex} className="grid grid-cols-7 gap-1">
            {week.map((day, dayIndex) => {
              if (day === null) return <span key={dayIndex} />
              const value = `${year}-${pad(month)}-${pad(day)}`
              const isSelected = value === selected
              const isToday = value === today
              return (
                <button
                  key={dayIndex}
                  type="button"
                  onClick={() => onPick(day)}
                  className={`h-7 rounded-md border-0 py-0 text-xs transition-colors ${
                    isSelected
                      ? 'bg-[var(--color-accent)] font-semibold text-[var(--color-accent-foreground)]'
                      : isToday
                        ? 'bg-[var(--color-accent-muted)] font-medium text-[var(--color-accent)] hover:bg-[var(--color-accent-muted)]'
                        : 'bg-transparent text-[var(--color-text-secondary)] hover:bg-[var(--color-bg-muted)] hover:text-[var(--color-text-primary)]'
                  }`}
                >
                  {day}
                </button>
              )
            })}
          </div>
        ))}
      </div>
    </div>
  )
}

function TimeColumns({ hour, minute, second, withSeconds, onPatch }: {
  hour: number
  minute: number
  second: number
  withSeconds: boolean
  onPatch: (patch: Partial<{ hour: number; minute: number; second: number }>) => void
}) {
  const column = (kind: 'hour' | 'minute' | 'second', count: number, current: number, label: string) => (
    <div className="flex min-w-0 flex-1 flex-col">
      <span className="mb-1 text-center text-[11px] font-medium text-[var(--color-text-muted)]">{label}</span>
      <div className="max-h-40 overflow-y-auto rounded-md border border-[var(--color-border-muted)] bg-[var(--color-bg-base)] p-1">
        {Array.from({ length: count }, (_, index) => {
          const value = index
          const isActive = value === current
          return (
            <button
              key={value}
              type="button"
              onClick={() => onPatch({ [kind]: value } as Partial<{ hour: number; minute: number; second: number }>)}
              className={`mb-0.5 flex w-full items-center justify-between rounded px-2 py-1 text-xs transition-colors ${
                isActive
                  ? 'bg-[var(--color-accent-muted)] font-semibold text-[var(--color-accent)]'
                  : 'bg-transparent text-[var(--color-text-secondary)] hover:bg-[var(--color-bg-muted)] hover:text-[var(--color-text-primary)]'
              }`}
            >
              {pad(value)}
              {isActive ? <Check className="h-3 w-3" /> : null}
            </button>
          )
        })}
      </div>
    </div>
  )
  return (
    <div className="flex items-start gap-2">
      {column('hour', 24, hour, '时')}
      {column('minute', 60, minute, '分')}
      {withSeconds ? column('second', 60, second, '秒') : null}
    </div>
  )
}

function MonthStepper({ year, month, onChange }: { year: number; month: number; onChange: (year: number, month: number) => void }) {
  const step = (direction: 1 | -1) => {
    const nextMonth = month + direction
    if (nextMonth < 1) onChange(year - 1, 12)
    else if (nextMonth > 12) onChange(year + 1, 1)
    else onChange(year, nextMonth)
  }
  return (
    <div className="mb-2 flex items-center justify-between">
      <button
        type="button"
        aria-label="上个月"
        onClick={() => step(-1)}
        className="rounded-md border-0 bg-transparent p-1 text-[var(--color-text-muted)] transition-colors hover:bg-[var(--color-bg-muted)] hover:text-[var(--color-text-primary)]"
      >
        <ChevronLeft className="h-4 w-4" />
      </button>
      <span className="text-xs font-semibold text-[var(--color-text-primary)]">{year} 年 {month} 月</span>
      <button
        type="button"
        aria-label="下个月"
        onClick={() => step(1)}
        className="rounded-md border-0 bg-transparent p-1 text-[var(--color-text-muted)] transition-colors hover:bg-[var(--color-bg-muted)] hover:text-[var(--color-text-primary)]"
      >
        <ChevronRight className="h-4 w-4" />
      </button>
    </div>
  )
}

export function RpaDatePicker({ value, onChange, className, placeholder = '选择日期', ariaLabel }: {
  value: string
  onChange: (event: ChangeEvent<HTMLInputElement>) => void
  className?: string
  placeholder?: string
  ariaLabel?: string
}) {
  const rootRef = useRef<HTMLDivElement>(null)
  const popupRef = useRef<HTMLDivElement>(null)
  const [open, setOpen] = useState(false)
  const initial = splitDate(value) || todayParts()
  const [cursor, setCursor] = useState({ year: initial.year, month: initial.month })
  useEffect(() => {
    if (!open) return
    const parsed = splitDate(value)
    if (parsed) setCursor({ year: parsed.year, month: parsed.month })
  }, [open, value])
  usePopupClose(open, rootRef, () => setOpen(false))
  const popupStyle = useAnchoredPopup(open, rootRef)
  const today = useMemo(() => {
    const parts = todayParts()
    return `${parts.year}-${pad(parts.month)}-${pad(parts.day)}`
  }, [])
  const emit = (day: number) => {
    onChange({ target: { value: `${cursor.year}-${pad(cursor.month)}-${pad(day)}` } } as ChangeEvent<HTMLInputElement>)
    setOpen(false)
  }
  return (
    <>
      <PickerShell
        rootRef={rootRef}
        className={className}
        icon={<Calendar className="h-4 w-4" />}
        displayValue={value}
        placeholder={placeholder}
        open={open}
        onToggle={() => setOpen(current => !current)}
        ariaLabel={ariaLabel}
      />
      <PopupFrame popupRef={popupRef} style={popupStyle} width={252}>
        <MonthStepper year={cursor.year} month={cursor.month} onChange={(year, month) => setCursor({ year, month })} />
        <CalendarGrid year={cursor.year} month={cursor.month} selected={value} today={today} onPick={emit} />
      </PopupFrame>
    </>
  )
}

export function RpaTimePicker({ value, onChange, withSeconds = false, className, placeholder = '选择时间', ariaLabel }: {
  value: string
  onChange: (event: ChangeEvent<HTMLInputElement>) => void
  withSeconds?: boolean
  className?: string
  placeholder?: string
  ariaLabel?: string
}) {
  const rootRef = useRef<HTMLDivElement>(null)
  const popupRef = useRef<HTMLDivElement>(null)
  const [open, setOpen] = useState(false)
  usePopupClose(open, rootRef, () => setOpen(false))
  const popupStyle = useAnchoredPopup(open, rootRef)
  // 内部草稿：连续点选时即使父级未回写也能合成完整值；外部 value 变化时重新同步
  const parsed = splitTime(value)
  const draftRef = useRef<{ hour: number; minute: number; second: number; text: string }>({ hour: 0, minute: 0, second: 0, text: '' })
  if (value !== draftRef.current.text) {
    draftRef.current = { hour: parsed?.hour ?? 0, minute: parsed?.minute ?? 0, second: parsed?.second ?? 0, text: value }
  }
  const emit = (patch: Partial<{ hour: number; minute: number; second: number }>) => {
    const next = {
      hour: patch.hour ?? draftRef.current.hour,
      minute: patch.minute ?? draftRef.current.minute,
      second: patch.second ?? draftRef.current.second,
    }
    const text = withSeconds
      ? `${pad(next.hour)}:${pad(next.minute)}:${pad(next.second)}`
      : `${pad(next.hour)}:${pad(next.minute)}`
    draftRef.current = { ...next, text }
    onChange({ target: { value: text } } as ChangeEvent<HTMLInputElement>)
  }
  return (
    <>
      <PickerShell
        rootRef={rootRef}
        className={className}
        icon={<Clock className="h-4 w-4" />}
        displayValue={value}
        placeholder={placeholder}
        open={open}
        onToggle={() => setOpen(current => !current)}
        ariaLabel={ariaLabel}
      />
      <PopupFrame popupRef={popupRef} style={popupStyle} width={withSeconds ? 240 : 168}>
        <TimeColumns hour={draftRef.current.hour} minute={draftRef.current.minute} second={draftRef.current.second} withSeconds={withSeconds} onPatch={emit} />
      </PopupFrame>
    </>
  )
}

export function RpaDateTimePicker({ value, onChange, className, placeholder = '选择日期时间', ariaLabel }: {
  value: string
  onChange: (event: ChangeEvent<HTMLInputElement>) => void
  className?: string
  placeholder?: string
  ariaLabel?: string
}) {
  const rootRef = useRef<HTMLDivElement>(null)
  const popupRef = useRef<HTMLDivElement>(null)
  const [open, setOpen] = useState(false)
  const dateText = (value || '').split('T')[0] || ''
  const timeText = (value || '').split('T')[1] || ''
  const parsedDate = splitDate(dateText)
  const parsedTime = splitTime(timeText)
  const [cursor, setCursor] = useState(() => ({ year: parsedDate?.year ?? todayParts().year, month: parsedDate?.month ?? todayParts().month }))
  useEffect(() => {
    if (!open) return
    if (parsedDate) setCursor({ year: parsedDate.year, month: parsedDate.month })
  }, [open, parsedDate?.year, parsedDate?.month])
  usePopupClose(open, rootRef, () => setOpen(false))
  const popupStyle = useAnchoredPopup(open, rootRef)
  const today = useMemo(() => {
    const parts = todayParts()
    return `${parts.year}-${pad(parts.month)}-${pad(parts.day)}`
  }, [])
  // 内部草稿：日期与时间可分别连续点选，父级未回写时也能合成完整值
  const draftRef = useRef<{ date: string; hour: number; minute: number; text: string }>({ date: '', hour: 0, minute: 0, text: '' })
  if (value !== draftRef.current.text) {
    draftRef.current = { date: dateText, hour: parsedTime?.hour ?? 0, minute: parsedTime?.minute ?? 0, text: value }
  }
  const emit = (patchDate: string | null, patch: Partial<{ hour: number; minute: number }>) => {
    const nextDate = patchDate ?? draftRef.current.date
    const nextHour = patch.hour ?? draftRef.current.hour
    const nextMinute = patch.minute ?? draftRef.current.minute
    const text = `${nextDate}T${pad(nextHour)}:${pad(nextMinute)}`
    draftRef.current = { date: nextDate, hour: nextHour, minute: nextMinute, text }
    onChange({ target: { value: text } } as ChangeEvent<HTMLInputElement>)
  }
  const display = value ? `${dateText} ${timeText}` : ''
  return (
    <>
      <PickerShell
        rootRef={rootRef}
        className={className}
        icon={<Calendar className="h-4 w-4" />}
        displayValue={display}
        placeholder={placeholder}
        open={open}
        onToggle={() => setOpen(current => !current)}
        ariaLabel={ariaLabel}
      />
      <PopupFrame popupRef={popupRef} style={popupStyle} width={348}>
        <div className="grid grid-cols-[1fr_172px] gap-3">
          <div>
            <MonthStepper year={cursor.year} month={cursor.month} onChange={(year, month) => setCursor({ year, month })} />
            <CalendarGrid
              year={cursor.year}
              month={cursor.month}
              selected={draftRef.current.date}
              today={today}
              onPick={day => emit(`${cursor.year}-${pad(cursor.month)}-${pad(day)}`, {})}
            />
          </div>
          <div className="pt-6">
            <TimeColumns hour={draftRef.current.hour} minute={draftRef.current.minute} second={0} withSeconds={false} onPatch={patch => emit(draftRef.current.date || today, patch)} />
          </div>
        </div>
      </PopupFrame>
    </>
  )
}
