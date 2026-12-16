import type { ButtonHTMLAttributes, InputHTMLAttributes, ReactNode, SelectHTMLAttributes } from 'react'
import { ApiError } from './api'

type Variant = 'primary' | 'secondary' | 'danger' | 'ghost'

const variants: Record<Variant, string> = {
  primary:
    'bg-zolo-gold text-black hover:bg-zolo-gold-bright focus-visible:outline-zolo-gold disabled:bg-zolo-gold/40',
  secondary:
    'border border-zolo-outline bg-zolo-surface text-zolo-text hover:border-zolo-gold/60 hover:bg-zolo-surface-variant focus-visible:outline-zolo-muted',
  danger:
    'border border-zolo-error/40 bg-zolo-error/10 text-zolo-error hover:border-zolo-error/70 hover:bg-zolo-error/20 focus-visible:outline-zolo-error',
  ghost: 'text-zolo-muted hover:text-zolo-text hover:bg-zolo-surface focus-visible:outline-zolo-outline',
}

export function Button({
  variant = 'secondary',
  className = '',
  type = 'button',
  ...props
}: ButtonHTMLAttributes<HTMLButtonElement> & { variant?: Variant }) {
  return (
    <button
      type={type}
      className={`inline-flex items-center justify-center gap-2 rounded-md px-3 py-1.5 text-sm font-medium transition disabled:cursor-not-allowed disabled:opacity-60 focus-visible:outline-2 focus-visible:outline-offset-2 ${variants[variant]} ${className}`}
      {...props}
    />
  )
}

export function Card({
  title,
  description,
  actions,
  children,
  className = '',
}: {
  title?: ReactNode
  description?: ReactNode
  actions?: ReactNode
  children: ReactNode
  className?: string
}) {
  return (
    <section className={`rounded-xl border border-zolo-outline/60 bg-zolo-surface ${className}`}>
      {(title || actions) && (
        <header className="flex flex-wrap items-start justify-between gap-3 border-b border-zolo-outline/60 px-4 py-3">
          <div>
            {title && <h2 className="text-sm font-semibold tracking-wide text-zolo-text">{title}</h2>}
            {description && <p className="mt-0.5 text-xs text-zolo-muted">{description}</p>}
          </div>
          {actions && <div className="flex flex-wrap items-center gap-2">{actions}</div>}
        </header>
      )}
      <div className="p-4">{children}</div>
    </section>
  )
}

type Tone = 'zinc' | 'emerald' | 'amber' | 'red' | 'sky'

const tones: Record<Tone, string> = {
  zinc: 'border-zolo-outline bg-zolo-surface-variant/70 text-zolo-muted',
  emerald: 'border-zolo-gold/40 bg-zolo-gold/10 text-zolo-gold',
  amber: 'border-orange-500/40 bg-orange-500/10 text-orange-300',
  red: 'border-zolo-error/40 bg-zolo-error/10 text-zolo-error',
  sky: 'border-sky-500/40 bg-sky-500/10 text-sky-300',
}

export function Badge({ children, tone = 'zinc' }: { children: ReactNode; tone?: Tone }) {
  return (
    <span
      className={`inline-flex items-center rounded-full border px-2 py-0.5 text-[11px] font-medium uppercase tracking-wide ${tones[tone]}`}
    >
      {children}
    </span>
  )
}

export function Field({
  label,
  hint,
  children,
  className = '',
}: {
  label: ReactNode
  hint?: ReactNode
  children: ReactNode
  className?: string
}) {
  return (
    <label className={`block ${className}`}>
      <span className="mb-1 block text-xs font-medium text-zolo-muted">{label}</span>
      {children}
      {hint && <span className="mt-1 block text-[11px] text-zolo-dim">{hint}</span>}
    </label>
  )
}

const controlClass =
  'w-full rounded-md border border-zolo-outline bg-zolo-graphite px-3 py-1.5 text-sm text-zolo-text placeholder:text-zolo-dim focus:border-zolo-gold focus:outline-none disabled:opacity-60'

export function Input({ className = '', ...props }: InputHTMLAttributes<HTMLInputElement>) {
  return <input className={`${controlClass} ${className}`} {...props} />
}

export function Select({ className = '', ...props }: SelectHTMLAttributes<HTMLSelectElement>) {
  return <select className={`${controlClass} ${className}`} {...props} />
}

export function Spinner({ label = 'Cargando…' }: { label?: string }) {
  return (
    <div className="flex items-center gap-2 py-6 text-sm text-zolo-muted">
      <span className="h-3 w-3 animate-spin rounded-full border-2 border-zolo-outline border-t-transparent" />
      {label}
    </div>
  )
}

export function Empty({ children }: { children: ReactNode }) {
  return <p className="py-8 text-center text-sm text-zolo-dim">{children}</p>
}

export function ErrorBox({ error }: { error: unknown }) {
  if (!error) return null
  const message = error instanceof ApiError ? `${error.message} (${error.status})` : String(error)
  return (
    <p className="rounded-md border border-zolo-error/40 bg-zolo-error/10 px-3 py-2 text-sm text-zolo-error">
      {message}
    </p>
  )
}

export function Notice({ children, tone = 'emerald' }: { children: ReactNode; tone?: Tone }) {
  return (
    <div
      className={`rounded-md border px-3 py-2 text-sm ${tone === 'emerald' ? tones.emerald : tones[tone]}`}
    >
      {children}
    </div>
  )
}

export function Stat({
  label,
  value,
  hint,
}: {
  label: string
  value: ReactNode
  hint?: ReactNode
}) {
  return (
    <div className="rounded-xl border border-zolo-outline/60 bg-zolo-surface p-4">
      <p className="text-xs font-medium uppercase tracking-wide text-zolo-dim">{label}</p>
      <p className="mt-1 text-2xl font-semibold tabular-nums text-zolo-text">{value}</p>
      {hint && <p className="mt-1 text-xs text-zolo-dim">{hint}</p>}
    </div>
  )
}

export function Dialog({
  open,
  title,
  onClose,
  children,
}: {
  open: boolean
  title: ReactNode
  onClose: () => void
  children: ReactNode
}) {
  if (!open) return null
  return (
    <div className="fixed inset-0 z-40 flex items-start justify-center overflow-y-auto bg-black/70 p-4 sm:p-8">
      <div className="w-full max-w-2xl rounded-xl border border-zolo-outline bg-zolo-surface shadow-2xl">
        <header className="flex items-center justify-between border-b border-zolo-outline/60 px-4 py-3">
          <h2 className="text-sm font-semibold text-zolo-text">{title}</h2>
          <Button variant="ghost" onClick={onClose} aria-label="Cerrar">
            ✕
          </Button>
        </header>
        <div className="p-4">{children}</div>
      </div>
    </div>
  )
}
