import { ReactNode, InputHTMLAttributes, SelectHTMLAttributes, TextareaHTMLAttributes } from 'react'
import clsx from 'clsx'
import { forwardRef, type MouseEventHandler, type PointerEventHandler } from 'react'
import { Check, Minus } from 'lucide-react'

interface FormItemProps {
  label?: ReactNode
  required?: boolean
  hint?: string
  error?: string
  children: ReactNode
  className?: string
}

export function FormItem({ label, required, hint, error, children, className }: FormItemProps) {
  return (
    <div data-form-item className={clsx('min-w-0 space-y-1.5', className)}>
      {label && (
        <label className="block text-sm font-medium leading-5 text-[var(--color-text-secondary)]">
          {label}
          {required && <span className="text-[var(--color-error)] ml-0.5">*</span>}
          {hint && <span className="text-xs font-normal text-[var(--color-text-muted)] ml-1">({hint})</span>}
        </label>
      )}
      {children}
      {error && <p className="text-xs text-[var(--color-error)]">{error}</p>}
    </div>
  )
}

interface InputProps extends InputHTMLAttributes<HTMLInputElement> {
  error?: boolean
}

export const Input = forwardRef<HTMLInputElement, InputProps>(function Input({ error, className, ...props }, ref) {
  return (
    <input
      ref={ref}
      className={clsx(
        'block h-9 px-3 text-sm',
        'bg-[var(--color-bg-surface)] text-[var(--color-text-primary)]',
        'border border-[var(--color-border-default)] rounded-lg',
        'placeholder:text-[var(--color-text-muted)]',
        'focus:outline-none focus:border-[var(--color-border-strong)] focus:ring-1 focus:ring-[var(--color-border-strong)]',
        'disabled:bg-[var(--color-bg-muted)] disabled:text-[var(--color-text-muted)] disabled:cursor-not-allowed',
        'transition-colors duration-150',
        error && 'border-[var(--color-error)] focus:border-[var(--color-error)] focus:ring-[var(--color-error)]',
        // 默认宽度自适应，可通过 className 覆盖
        !className?.includes('w-') && 'w-full',
        className
      )}
      {...props}
    />
  )
})

interface SelectProps extends SelectHTMLAttributes<HTMLSelectElement> {
  error?: boolean
  options: { value: string; label: string; title?: string; disabled?: boolean }[]
}

export function Select({ error, options, className, ...props }: SelectProps) {
  const selectedValue = props.value === undefined ? undefined : String(props.value)
  const selectedOption = options.find(option => option.value === selectedValue) || options[0]
  const resolvedTitle = props.title || selectedOption?.title
  return (
    <select
      className={clsx(
        'block h-9 pl-3 pr-8 text-sm leading-none',
        'bg-[var(--color-bg-surface)] text-[var(--color-text-primary)]',
        'border border-[var(--color-border-default)] rounded-lg',
        'focus:outline-none focus:border-[var(--color-border-strong)] focus:ring-1 focus:ring-[var(--color-border-strong)]',
        'disabled:bg-[var(--color-bg-muted)] disabled:text-[var(--color-text-muted)] disabled:cursor-not-allowed',
        'transition-colors duration-150',
        'cursor-pointer',
        error && 'border-[var(--color-error)] focus:border-[var(--color-error)] focus:ring-[var(--color-error)]',
        // 默认宽度自适应，可通过 className 覆盖
        !className?.includes('w-') && 'w-full',
        className
      )}
      {...props}
      title={resolvedTitle}
    >
      {options.map(opt => (
        <option key={opt.value} value={opt.value} title={opt.title} disabled={opt.disabled}>
          {opt.label}
        </option>
      ))}
    </select>
  )
}

interface TextareaProps extends TextareaHTMLAttributes<HTMLTextAreaElement> {
  error?: boolean
}

export function Textarea({ error, className, ...props }: TextareaProps) {
  return (
    <textarea
      className={clsx(
        'block w-full px-3 py-2 text-sm',
        'bg-[var(--color-bg-surface)] text-[var(--color-text-primary)]',
        'border border-[var(--color-border-default)] rounded-lg',
        'placeholder:text-[var(--color-text-muted)]',
        'focus:outline-none focus:border-[var(--color-border-strong)] focus:ring-1 focus:ring-[var(--color-border-strong)]',
        'disabled:bg-[var(--color-bg-muted)] disabled:text-[var(--color-text-muted)] disabled:cursor-not-allowed',
        'transition-colors duration-150 resize-none',
        error && 'border-[var(--color-error)] focus:border-[var(--color-error)] focus:ring-[var(--color-error)]',
        className
      )}
      {...props}
    />
  )
}

interface SwitchProps {
  checked: boolean
  onChange: (checked: boolean) => void
  disabled?: boolean
  ariaLabel?: string
}

export function Switch({ checked, onChange, disabled, ariaLabel }: SwitchProps) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={ariaLabel}
      disabled={disabled}
      onClick={() => onChange(!checked)}
      className={clsx(
        'relative inline-flex h-5 w-9 shrink-0 items-center overflow-hidden rounded-full p-0.5 transition-colors duration-150',
        'focus:outline-none focus-visible:ring-2 focus-visible:ring-[var(--color-accent)] focus-visible:ring-offset-2',
        checked ? 'bg-[var(--color-accent)]' : 'bg-[var(--color-border-strong)]',
        disabled && 'opacity-50 cursor-not-allowed'
      )}
    >
      <span
        className={clsx(
          'inline-block h-4 w-4 transform rounded-full bg-[var(--color-bg-surface)] shadow-sm border border-[var(--color-border-strong)] transition-transform duration-150 will-change-transform',
          checked ? 'translate-x-4' : 'translate-x-0'
        )}
      />
    </button>
  )
}

interface CheckboxProps {
  checked: boolean
  onChange: (checked: boolean) => void
  label?: ReactNode
  disabled?: boolean
  indeterminate?: boolean
  ariaLabel?: string
  className?: string
  onClick?: MouseEventHandler<HTMLButtonElement>
  onPointerDown?: PointerEventHandler<HTMLButtonElement>
}

export function Checkbox({
  checked,
  onChange,
  label,
  disabled,
  indeterminate,
  ariaLabel,
  className,
  onClick,
  onPointerDown,
}: CheckboxProps) {
  const active = checked || indeterminate
  return (
    <button
      type="button"
      role="checkbox"
      aria-checked={indeterminate ? 'mixed' : checked}
      aria-label={ariaLabel || (typeof label === 'string' ? label : undefined)}
      disabled={disabled}
      onPointerDown={onPointerDown}
      onClick={event => {
        onClick?.(event)
        if (!event.defaultPrevented) onChange(!checked)
      }}
      className={clsx(
        'inline-flex min-w-0 items-center gap-1.5 text-sm text-[var(--color-text-secondary)] transition-colors',
        'focus:outline-none focus-visible:ring-2 focus-visible:ring-[var(--color-accent)] focus-visible:ring-offset-2',
        'disabled:cursor-not-allowed disabled:opacity-50',
        className,
      )}
    >
      <span
        aria-hidden="true"
        className={clsx(
          'flex h-4 w-4 shrink-0 items-center justify-center rounded border transition-colors',
          active
            ? 'border-[var(--color-accent)] bg-[var(--color-accent)] text-[var(--color-accent-foreground)]'
            : 'border-[var(--color-border-strong)] bg-[var(--color-bg-surface)] text-transparent',
        )}
      >
        {indeterminate ? <Minus className="h-3 w-3" strokeWidth={2.5} /> : <Check className="h-3 w-3" strokeWidth={2.5} />}
      </span>
      {label ? <span className="min-w-0">{label}</span> : null}
    </button>
  )
}
