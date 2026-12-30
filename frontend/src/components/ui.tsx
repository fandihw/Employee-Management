import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
  type ButtonHTMLAttributes,
  type InputHTMLAttributes,
  type ReactNode,
  type SelectHTMLAttributes,
  type TextareaHTMLAttributes,
} from 'react'
import { createPortal } from 'react-dom'
import { Link } from 'react-router-dom'
import {
  AlertCircle,
  CheckCircle2,
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  Info,
  Loader2,
  X,
} from 'lucide-react'

export function cx(...classes: Array<string | false | null | undefined>): string {
  return classes.filter(Boolean).join(' ')
}

/* ---------------------------------- Button --------------------------------- */

type ButtonVariant = 'primary' | 'secondary' | 'ghost' | 'danger' | 'outline-accent'
type ButtonSize = 'sm' | 'md' | 'lg'

interface ButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  variant?: ButtonVariant
  size?: ButtonSize
  loading?: boolean
  icon?: ReactNode
  iconRight?: ReactNode
  full?: boolean
}

const buttonVariants: Record<ButtonVariant, string> = {
  primary:
    'bg-accent text-white hover:bg-accent-hover disabled:bg-accent/40 disabled:text-white/60 shadow-[0_1px_0_rgba(255,255,255,0.08)_inset]',
  secondary: 'bg-card-alt text-ink border border-line hover:border-[#3a3d45] hover:bg-[#2b2e36]',
  ghost: 'bg-transparent text-ink-2 hover:text-ink hover:bg-white/5',
  danger: 'bg-[#3a2222] text-[#ff8a8a] border border-[#5a2e2e] hover:bg-[#472727]',
  'outline-accent': 'bg-accent/10 text-accent border border-accent/30 hover:bg-accent/15',
}

const buttonSizes: Record<ButtonSize, string> = {
  sm: 'h-8 px-3 text-xs rounded-lg gap-1.5',
  md: 'h-10 px-4 text-xs rounded-lg gap-2',
  lg: 'h-12 px-5 text-sm rounded-[10px] gap-2',
}

export function Button({
  variant = 'primary',
  size = 'md',
  loading = false,
  icon,
  iconRight,
  full,
  className,
  children,
  disabled,
  type = 'button',
  ...rest
}: ButtonProps) {
  return (
    <button
      type={type}
      className={cx(
        'focus-ring inline-flex shrink-0 items-center justify-center font-semibold whitespace-nowrap transition-colors disabled:cursor-not-allowed disabled:opacity-70',
        buttonVariants[variant],
        buttonSizes[size],
        full && 'w-full',
        className,
      )}
      disabled={disabled || loading}
      {...rest}
    >
      {loading ? <Loader2 size={15} className="animate-spin" /> : icon}
      {children}
      {iconRight}
    </button>
  )
}

export function IconButton({
  label,
  className,
  children,
  ...rest
}: ButtonHTMLAttributes<HTMLButtonElement> & { label: string }) {
  return (
    <button
      type="button"
      aria-label={label}
      title={label}
      className={cx(
        'focus-ring flex h-9 w-9 items-center justify-center rounded-lg text-ink-2 transition-colors hover:bg-white/5 hover:text-ink',
        className,
      )}
      {...rest}
    >
      {children}
    </button>
  )
}

/* ---------------------------------- Card ----------------------------------- */

export function Card({
  className,
  children,
  ...rest
}: React.HTMLAttributes<HTMLDivElement>) {
  return (
    <div className={cx('rounded-2xl bg-card', className)} {...rest}>
      {children}
    </div>
  )
}

export function PageHeading({
  title,
  subtitle,
  actions,
  className,
}: {
  title: ReactNode
  subtitle?: ReactNode
  actions?: ReactNode
  className?: string
}) {
  return (
    <div className={cx('mb-6 flex flex-wrap items-start justify-between gap-4', className)}>
      <div className="min-w-0">
        <h1 className="text-[30px] leading-tight font-bold tracking-[-0.6px] text-ink">{title}</h1>
        {subtitle && <p className="mt-1.5 text-sm text-ink-2">{subtitle}</p>}
      </div>
      {actions && <div className="flex flex-wrap items-center gap-3">{actions}</div>}
    </div>
  )
}

export function Breadcrumb({ items }: { items: Array<{ label: string; to?: string }> }) {
  return (
    <div className="mb-4 flex flex-wrap items-center gap-2 text-xs text-ink-2">
      {items.map((item, index) => (
        <span key={`${item.label}-${index}`} className="flex items-center gap-2">
          {index > 0 && <span className="text-ink-3">/</span>}
          {item.to ? (
            <Link to={item.to} className="transition-colors hover:text-accent">
              {item.label}
            </Link>
          ) : (
            <span className="text-ink-2">{item.label}</span>
          )}
        </span>
      ))}
    </div>
  )
}

/* --------------------------------- Avatar ---------------------------------- */

const avatarTones = ['text-accent', 'text-ok', 'text-warn', 'text-[#7aa2f7]', 'text-[#c084fc]']

export function Avatar({
  name,
  size = 'md',
  className,
}: {
  name: string
  size?: 'xs' | 'sm' | 'md' | 'lg' | 'xl'
  className?: string
}) {
  const parts = name.trim().split(/\s+/).filter(Boolean)
  const label =
    parts.length === 0
      ? '?'
      : parts.length === 1
        ? parts[0].slice(0, 2).toUpperCase()
        : (parts[0][0] + parts[parts.length - 1][0]).toUpperCase()
  let hash = 0
  for (let i = 0; i < name.length; i += 1) hash = (hash * 31 + name.charCodeAt(i)) % 997
  const tone = avatarTones[hash % avatarTones.length]
  const sizes = {
    xs: 'h-6 w-6 rounded-md text-[9px]',
    sm: 'h-8 w-8 rounded-lg text-[10px]',
    md: 'h-9 w-9 rounded-lg text-[11px]',
    lg: 'h-12 w-12 rounded-xl text-sm',
    xl: 'h-16 w-16 rounded-2xl text-lg',
  }
  return (
    <span
      className={cx(
        'inline-flex shrink-0 items-center justify-center bg-icon-box font-mono font-semibold tracking-wide',
        tone,
        sizes[size],
        className,
      )}
    >
      {label}
    </span>
  )
}

/* --------------------------------- Badges ---------------------------------- */

type BadgeTone = 'ok' | 'warn' | 'accent' | 'muted' | 'danger' | 'neutral'

const badgeTones: Record<BadgeTone, string> = {
  ok: 'bg-[#10B981]/12 text-ok',
  warn: 'bg-[#F5B731]/12 text-warn',
  accent: 'bg-[#F47C26]/12 text-accent',
  muted: 'bg-icon-box text-ink-2',
  danger: 'bg-[#F87171]/12 text-danger',
  neutral: 'bg-white/8 text-ink',
}

export function Badge({
  tone = 'muted',
  dot = false,
  children,
  className,
}: {
  tone?: BadgeTone
  dot?: boolean
  children: ReactNode
  className?: string
}) {
  return (
    <span
      className={cx(
        'inline-flex h-6 items-center gap-1.5 rounded-md px-2.5 text-[11px] leading-none font-semibold whitespace-nowrap',
        badgeTones[tone],
        className,
      )}
    >
      {dot && <span className="h-1.5 w-1.5 rounded-full bg-current" />}
      {children}
    </span>
  )
}

export function StatusBadge({ status }: { status: string }) {
  if (status === 'sudah_check_in') return <Badge tone="ok" dot>Sudah check-in</Badge>
  if (status === 'terlambat') return <Badge tone="warn" dot>Terlambat</Badge>
  if (status === 'belum_check_in') return <Badge tone="muted" dot>Belum check-in</Badge>
  return <Badge tone="muted">{status}</Badge>
}

export function AccountStatusBadge({ status }: { status: string }) {
  if (status === 'active') return <Badge tone="ok" dot>Aktif</Badge>
  if (status === 'inactive') return <Badge tone="muted" dot>Nonaktif</Badge>
  if (status === 'pending_activation') return <Badge tone="warn" dot>Menunggu aktivasi</Badge>
  return <Badge tone="muted">{status}</Badge>
}

export function CorrectionStatusBadge({ status }: { status: string }) {
  if (status === 'menunggu') return <Badge tone="warn">Menunggu</Badge>
  if (status === 'disetujui') return <Badge tone="ok">Disetujui</Badge>
  if (status === 'ditolak') return <Badge tone="muted">Ditolak</Badge>
  return <Badge tone="muted">{status}</Badge>
}

export function RoleBadge({ role }: { role: string }) {
  if (role === 'admin_hr') return <Badge tone="accent">Admin / HR</Badge>
  if (role === 'manajer') return <Badge tone="neutral">Manajer</Badge>
  return <Badge tone="muted">Karyawan</Badge>
}

/* --------------------------------- Fields ---------------------------------- */

export function Field({
  label,
  error,
  hint,
  required,
  aside,
  children,
  className,
}: {
  label?: ReactNode
  error?: string
  hint?: ReactNode
  required?: boolean
  aside?: ReactNode
  children: ReactNode
  className?: string
}) {
  return (
    <div className={cx('flex flex-col gap-1.5', className)}>
      {(label || aside) && (
        <div className="flex items-center justify-between gap-2">
          {label && (
            <span className="mono-label !text-ink-2">
              {label}
              {required && <span className="ml-1 text-accent">Wajib</span>}
            </span>
          )}
          {aside}
        </div>
      )}
      {children}
      {error ? (
        <span className="text-xs text-danger">{error}</span>
      ) : hint ? (
        <span className="text-xs leading-relaxed text-ink-3">{hint}</span>
      ) : null}
    </div>
  )
}

export const inputClass = (invalid?: boolean, className?: string) =>
  cx(
    'focus-ring h-11 w-full rounded-lg border bg-card-alt px-3.5 text-sm text-ink placeholder:text-ink-3 transition-colors disabled:cursor-not-allowed disabled:opacity-60',
    invalid ? 'border-danger' : 'border-line focus:border-accent',
    className,
  )

export function Input({
  invalid,
  className,
  ...rest
}: InputHTMLAttributes<HTMLInputElement> & { invalid?: boolean }) {
  return <input className={inputClass(invalid, className)} {...rest} />
}

export function Textarea({
  invalid,
  className,
  ...rest
}: TextareaHTMLAttributes<HTMLTextAreaElement> & { invalid?: boolean }) {
  return (
    <textarea
      className={cx(
        'focus-ring min-h-[104px] w-full resize-y rounded-lg border bg-card-alt px-3.5 py-3 text-sm leading-relaxed text-ink placeholder:text-ink-3 transition-colors',
        invalid ? 'border-danger' : 'border-line focus:border-accent',
        className,
      )}
      {...rest}
    />
  )
}

export function Select({
  invalid,
  className,
  children,
  ...rest
}: SelectHTMLAttributes<HTMLSelectElement> & { invalid?: boolean }) {
  return (
    <div className={cx('relative', className)}>
      <select
        className={cx(
          'focus-ring h-11 w-full appearance-none rounded-lg border bg-card-alt pr-9 pl-3.5 text-sm text-ink transition-colors',
          invalid ? 'border-danger' : 'border-line focus:border-accent',
        )}
        {...rest}
      >
        {children}
      </select>
      <ChevronDown
        size={16}
        className="pointer-events-none absolute top-1/2 right-3 -translate-y-1/2 text-ink-3"
      />
    </div>
  )
}

export function SearchInput({
  value,
  onChange,
  placeholder,
  className,
}: {
  value: string
  onChange: (value: string) => void
  placeholder: string
  className?: string
}) {
  return (
    <div className={cx('relative', className)}>
      <svg
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        strokeWidth="2"
        className="pointer-events-none absolute top-1/2 left-3.5 h-4 w-4 -translate-y-1/2 text-ink-3"
      >
        <circle cx="11" cy="11" r="7" />
        <path d="m20 20-3.2-3.2" />
      </svg>
      <input
        value={value}
        onChange={(event) => onChange(event.target.value)}
        placeholder={placeholder}
        className="focus-ring h-11 w-full rounded-lg border border-line bg-card-alt pr-3.5 pl-10 text-sm text-ink placeholder:text-ink-3 focus:border-accent"
      />
    </div>
  )
}

export function DateRangeInputs({
  from,
  to,
  onChange,
  className,
}: {
  from: string
  to: string
  onChange: (range: { from: string; to: string }) => void
  className?: string
}) {
  return (
    <div className={cx('flex items-center gap-2', className)}>
      <Input
        type="date"
        aria-label="Tanggal mulai"
        value={from}
        max={to || undefined}
        onChange={(event) => onChange({ from: event.target.value, to })}
        className="w-[148px]"
      />
      <span className="text-xs text-ink-3">s/d</span>
      <Input
        type="date"
        aria-label="Tanggal akhir"
        value={to}
        min={from || undefined}
        onChange={(event) => onChange({ from, to: event.target.value })}
        className="w-[148px]"
      />
    </div>
  )
}

/* ---------------------------------- Pills ---------------------------------- */

export function Pills<T extends string>({
  options,
  value,
  onChange,
  className,
}: {
  options: Array<{ value: T; label: string; count?: number }>
  value: T
  onChange: (value: T) => void
  className?: string
}) {
  return (
    <div className={cx('flex flex-wrap items-center gap-2', className)}>
      {options.map((option) => {
        const active = option.value === value
        return (
          <button
            key={option.value}
            type="button"
            onClick={() => onChange(option.value)}
            className={cx(
              'focus-ring inline-flex h-8 items-center gap-1.5 rounded-lg border px-3 text-xs font-medium transition-colors',
              active
                ? 'border-accent/25 bg-accent/12 text-accent'
                : 'border-transparent bg-card-alt text-ink-2 hover:text-ink',
            )}
          >
            {option.label}
            {option.count !== undefined && (
              <span className={cx('font-mono text-[10px]', active ? 'text-accent/80' : 'text-ink-3')}>
                {option.count}
              </span>
            )}
          </button>
        )
      })}
    </div>
  )
}

/* --------------------------------- Tables ---------------------------------- */

export function TableWrap({ children, className }: { children: ReactNode; className?: string }) {
  return (
    <div className={cx('overflow-x-auto', className)}>
      <table className="w-full border-collapse text-left">{children}</table>
    </div>
  )
}

export function Th({ children, className }: { children?: ReactNode; className?: string }) {
  return (
    <th
      className={cx(
        'mono-label border-b border-line px-3 py-3 font-medium whitespace-nowrap first:pl-4 last:pr-4',
        className,
      )}
    >
      {children}
    </th>
  )
}

export function Td({
  children,
  className,
  colSpan,
}: {
  children?: ReactNode
  className?: string
  colSpan?: number
}) {
  return (
    <td
      colSpan={colSpan}
      className={cx('border-b border-line/70 px-3 py-3 align-middle text-sm text-ink first:pl-4 last:pr-4', className)}
    >
      {children}
    </td>
  )
}

export function Tr({
  children,
  onClick,
  className,
}: {
  children: ReactNode
  onClick?: () => void
  className?: string
}) {
  return (
    <tr
      className={cx(
        'transition-colors',
        onClick && 'cursor-pointer hover:bg-white/[0.025]',
        className,
      )}
      onClick={onClick}
    >
      {children}
    </tr>
  )
}

/* ------------------------------- Pagination -------------------------------- */

export function Pagination({
  page,
  totalPages,
  onPage,
  totalItems,
  perPage,
  className,
}: {
  page: number
  totalPages: number
  onPage: (page: number) => void
  totalItems?: number
  perPage?: number
  className?: string
}) {
  const pages: Array<number | '...'> = []
  if (totalPages <= 7) {
    for (let i = 1; i <= totalPages; i += 1) pages.push(i)
  } else {
    const start = Math.max(2, page - 1)
    const end = Math.min(totalPages - 1, page + 1)
    pages.push(1)
    if (start > 2) pages.push('...')
    for (let i = start; i <= end; i += 1) pages.push(i)
    if (end < totalPages - 1) pages.push('...')
    pages.push(totalPages)
  }

  return (
    <div className={cx('flex flex-wrap items-center justify-between gap-3 pt-4', className)}>
      <p className="text-xs text-ink-3">
        {totalItems !== undefined && perPage !== undefined && totalItems > 0
          ? `Menampilkan ${Math.min(totalItems, (page - 1) * perPage + 1)}–${Math.min(totalItems, page * perPage)} dari ${totalItems}`
          : totalItems === 0
            ? 'Tidak ada data'
            : ''}
      </p>
      {totalPages > 1 && (
        <div className="flex items-center gap-1.5">
          <button
            type="button"
            disabled={page <= 1}
            onClick={() => onPage(page - 1)}
            className="focus-ring flex h-8 w-8 items-center justify-center rounded-lg bg-card-alt text-ink-2 transition-colors hover:text-ink disabled:cursor-not-allowed disabled:opacity-40"
            aria-label="Halaman sebelumnya"
          >
            <ChevronLeft size={15} />
          </button>
          {pages.map((item, index) =>
            item === '...' ? (
              <span key={`dots-${index}`} className="px-1 text-xs text-ink-3">
                …
              </span>
            ) : (
              <button
                key={item}
                type="button"
                onClick={() => onPage(item)}
                className={cx(
                  'focus-ring flex h-8 min-w-8 items-center justify-center rounded-lg px-2 text-xs font-semibold transition-colors',
                  item === page ? 'bg-accent text-white' : 'bg-card-alt text-ink-2 hover:text-ink',
                )}
              >
                {item}
              </button>
            ),
          )}
          <button
            type="button"
            disabled={page >= totalPages}
            onClick={() => onPage(page + 1)}
            className="focus-ring flex h-8 w-8 items-center justify-center rounded-lg bg-card-alt text-ink-2 transition-colors hover:text-ink disabled:cursor-not-allowed disabled:opacity-40"
            aria-label="Halaman berikutnya"
          >
            <ChevronRight size={15} />
          </button>
        </div>
      )}
    </div>
  )
}

/* ------------------------------- States ------------------------------------ */

export function Spinner({ className }: { className?: string }) {
  return <Loader2 size={18} className={cx('animate-spin text-accent', className)} />
}

export function LoadingBlock({ rows = 5, className }: { rows?: number; className?: string }) {
  return (
    <div className={cx('flex flex-col gap-3 py-2', className)}>
      {Array.from({ length: rows }).map((_, index) => (
        <div key={index} className="animate-pulse-soft h-10 rounded-lg bg-card-alt" />
      ))}
    </div>
  )
}

export function ErrorState({
  message,
  onRetry,
  className,
}: {
  message: string
  onRetry?: () => void
  className?: string
}) {
  return (
    <div
      className={cx(
        'flex flex-wrap items-center justify-between gap-3 rounded-xl border border-[#5a2e2e] bg-[#3a2222]/60 px-4 py-3 text-sm text-[#ffb4b4]',
        className,
      )}
    >
      <span className="flex items-center gap-2">
        <AlertCircle size={16} />
        {message}
      </span>
      {onRetry && (
        <Button size="sm" variant="secondary" onClick={onRetry}>
          Coba lagi
        </Button>
      )}
    </div>
  )
}

export function EmptyState({
  icon,
  title,
  description,
  action,
  className,
}: {
  icon?: ReactNode
  title: string
  description?: ReactNode
  action?: ReactNode
  className?: string
}) {
  return (
    <div className={cx('flex flex-col items-center justify-center gap-2 px-6 py-12 text-center', className)}>
      {icon && (
        <div className="mb-1 flex h-12 w-12 items-center justify-center rounded-xl bg-icon-box text-ink-2">
          {icon}
        </div>
      )}
      <p className="text-sm font-semibold text-ink">{title}</p>
      {description && <p className="max-w-md text-xs leading-relaxed text-ink-2">{description}</p>}
      {action && <div className="mt-3">{action}</div>}
    </div>
  )
}

export function InfoNote({
  children,
  icon,
  tone = 'neutral',
  className,
}: {
  children: ReactNode
  icon?: ReactNode
  tone?: 'neutral' | 'accent' | 'warn' | 'ok'
  className?: string
}) {
  const tones = {
    neutral: 'bg-card-alt text-ink-2',
    accent: 'bg-accent/10 text-accent',
    warn: 'bg-[#F5B731]/10 text-warn',
    ok: 'bg-[#10B981]/10 text-ok',
  }
  return (
    <div className={cx('flex items-start gap-2.5 rounded-xl px-4 py-3 text-xs leading-relaxed', tones[tone], className)}>
      {icon && <span className="mt-0.5 shrink-0">{icon}</span>}
      <div className="min-w-0 flex-1">{children}</div>
    </div>
  )
}

export function InfoItem({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="flex min-w-0 flex-col gap-1">
      <span className="mono-label">{label}</span>
      <span className="text-sm break-words text-ink">{children}</span>
    </div>
  )
}

export function IconBox({
  children,
  tone = 'accent',
  size = 'md',
  className,
}: {
  children: ReactNode
  tone?: 'accent' | 'ok' | 'warn' | 'muted'
  size?: 'sm' | 'md' | 'lg'
  className?: string
}) {
  const tones = {
    accent: 'bg-accent/12 text-accent',
    ok: 'bg-[#10B981]/12 text-ok',
    warn: 'bg-[#F5B731]/12 text-warn',
    muted: 'bg-icon-box text-ink-2',
  }
  const sizes = {
    sm: 'h-8 w-8 rounded-lg',
    md: 'h-10 w-10 rounded-xl',
    lg: 'h-12 w-12 rounded-xl',
  }
  return (
    <span className={cx('inline-flex shrink-0 items-center justify-center', tones[tone], sizes[size], className)}>
      {children}
    </span>
  )
}

/* ---------------------------------- Modal ---------------------------------- */

export function Modal({
  open,
  onClose,
  title,
  subtitle,
  icon,
  children,
  footer,
  width = 'md',
}: {
  open: boolean
  onClose: () => void
  title: string
  subtitle?: ReactNode
  icon?: ReactNode
  children: ReactNode
  footer?: ReactNode
  width?: 'sm' | 'md' | 'lg'
}) {
  useEffect(() => {
    if (!open) return
    const onKey = (event: KeyboardEvent) => {
      if (event.key === 'Escape') onClose()
    }
    document.addEventListener('keydown', onKey)
    const previous = document.body.style.overflow
    document.body.style.overflow = 'hidden'
    return () => {
      document.removeEventListener('keydown', onKey)
      document.body.style.overflow = previous
    }
  }, [open, onClose])

  if (!open) return null
  const widths = { sm: 'max-w-[440px]', md: 'max-w-[620px]', lg: 'max-w-[760px]' }

  return createPortal(
    <div
      className="animate-fade-in fixed inset-0 z-50 flex items-start justify-center overflow-y-auto bg-black/65 px-4 py-10 backdrop-blur-[2px]"
      onMouseDown={(event) => {
        if (event.target === event.currentTarget) onClose()
      }}
    >
      <div
        role="dialog"
        aria-modal="true"
        aria-label={title}
        className={cx(
          'animate-scale-in my-auto w-full rounded-2xl border border-line bg-[#1d1f24] shadow-2xl',
          widths[width],
        )}
      >
        <div className="flex items-start gap-3 px-6 pt-6">
          {icon && <IconBox>{icon}</IconBox>}
          <div className="min-w-0 flex-1">
            <h2 className="text-lg font-semibold text-ink">{title}</h2>
            {subtitle && <p className="mt-0.5 text-xs text-ink-2">{subtitle}</p>}
          </div>
          <button
            type="button"
            onClick={onClose}
            aria-label="Tutup"
            className="focus-ring flex h-8 w-8 items-center justify-center rounded-lg bg-card-alt text-ink-2 transition-colors hover:text-ink"
          >
            <X size={16} />
          </button>
        </div>
        <div className="px-6 py-5">{children}</div>
        {footer && <div className="flex flex-wrap items-center justify-end gap-3 border-t border-line px-6 py-4">{footer}</div>}
      </div>
    </div>,
    document.body,
  )
}

/* --------------------------------- Toasts ---------------------------------- */

type ToastTone = 'success' | 'error' | 'info'
interface ToastItem {
  id: number
  message: string
  tone: ToastTone
}

const ToastContext = createContext<{ show: (message: string, tone?: ToastTone) => void } | null>(null)

export function ToastProvider({ children }: { children: ReactNode }) {
  const [toasts, setToasts] = useState<ToastItem[]>([])
  const counter = useRef(0)

  const show = useCallback((message: string, tone: ToastTone = 'success') => {
    counter.current += 1
    const id = counter.current
    setToasts((items) => [...items, { id, message, tone }])
    window.setTimeout(() => {
      setToasts((items) => items.filter((item) => item.id !== id))
    }, 4200)
  }, [])

  const value = useMemo(() => ({ show }), [show])

  return (
    <ToastContext.Provider value={value}>
      {children}
      {createPortal(
        <div className="pointer-events-none fixed right-5 bottom-5 z-[70] flex w-full max-w-sm flex-col gap-2">
          {toasts.map((toast) => (
            <div
              key={toast.id}
              className={cx(
                'animate-scale-in pointer-events-auto flex items-start gap-2.5 rounded-xl border bg-[#22252b] px-4 py-3 text-sm shadow-2xl',
                toast.tone === 'success' && 'border-[#1f5a46] text-ink',
                toast.tone === 'error' && 'border-[#5a2e2e] text-[#ffc2c2]',
                toast.tone === 'info' && 'border-line text-ink',
              )}
            >
              {toast.tone === 'success' && <CheckCircle2 size={17} className="mt-0.5 shrink-0 text-ok" />}
              {toast.tone === 'error' && <AlertCircle size={17} className="mt-0.5 shrink-0 text-danger" />}
              {toast.tone === 'info' && <Info size={17} className="mt-0.5 shrink-0 text-accent" />}
              <span className="leading-relaxed">{toast.message}</span>
            </div>
          ))}
        </div>,
        document.body,
      )}
    </ToastContext.Provider>
  )
}

export function useToast() {
  const context = useContext(ToastContext)
  if (!context) throw new Error('useToast harus dipakai di dalam ToastProvider')
  return context
}
