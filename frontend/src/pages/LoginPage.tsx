import { useState, type FormEvent } from 'react'
import { Navigate, useLocation, useNavigate } from 'react-router-dom'
import { ArrowRight, Check, Eye, EyeOff, Lock, Mail, ShieldAlert } from 'lucide-react'
import { useAuth } from '../lib/auth'
import { ApiError, errorMessage } from '../lib/api'
import { Button, inputClass } from '../components/ui'

export function LoginPage() {
  const { status, profile, login } = useAuth()
  const navigate = useNavigate()
  const location = useLocation()
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [remember, setRemember] = useState(false)
  const [showPassword, setShowPassword] = useState(false)
  const [submitting, setSubmitting] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [fields, setFields] = useState<Record<string, string>>({})

  if (status === 'authed' && profile) {
    return <Navigate to={profile.must_change_password ? '/change-password' : '/app/dashboard'} replace />
  }

  const emailValid = /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email.trim())

  const onSubmit = async (event: FormEvent) => {
    event.preventDefault()
    const nextFields: Record<string, string> = {}
    if (!email.trim()) nextFields.email = 'Email wajib diisi.'
    else if (!emailValid) nextFields.email = 'Format email tidak valid.'
    if (!password) nextFields.password = 'Kata sandi wajib diisi.'
    setFields(nextFields)
    if (Object.keys(nextFields).length > 0) return

    setSubmitting(true)
    setError(null)
    try {
      const me = await login(email.trim(), password, remember)
      const from = (location.state as { from?: string } | null)?.from
      if (me.must_change_password) navigate('/change-password', { replace: true })
      else navigate(from && from.startsWith('/app') ? from : '/app/dashboard', { replace: true })
    } catch (err) {
      if (err instanceof ApiError && err.fields) setFields(err.fields)
      setError(errorMessage(err))
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <div className="flex min-h-screen bg-canvas">
      <div className="relative hidden flex-1 overflow-hidden lg:block">
        <div className="absolute top-1/2 left-1/2 h-[600px] w-[600px] -translate-x-1/2 -translate-y-1/2">
          <div className="absolute inset-0 rounded-full border border-accent/15" />
          <div className="absolute inset-[62px] rounded-full border border-accent/8 bg-[#2c2829]" />
          <div className="absolute inset-[138px] rounded-full border border-accent/8 bg-[#302a29]" />
        </div>
        <p className="absolute bottom-10 left-10 max-w-sm text-sm leading-relaxed text-ink-3">
          Kelola kehadiran, koreksi absensi, jadwal kerja, dan akun karyawan dalam satu tempat.
        </p>
      </div>

      <div className="flex w-full items-center justify-center bg-sidebar px-6 py-12 lg:w-[620px]">
        <form onSubmit={onSubmit} noValidate className="w-full max-w-[500px]">
          <h1 className="text-[40px] leading-[1.1] font-bold tracking-[-1px] text-ink">Welcome back.</h1>
          <p className="mt-3 text-sm text-ink-2">Masukkan Email dan Password yang sudah terdaftar</p>

          {error && (
            <div className="mt-6 flex items-start gap-2.5 rounded-xl border border-[#5a2e2e] bg-[#3a2222]/60 px-4 py-3 text-sm text-[#ffc2c2]">
              <ShieldAlert size={17} className="mt-0.5 shrink-0" />
              <span>{error}</span>
            </div>
          )}

          <div className="mt-7 flex flex-col gap-5">
            <div>
              <label htmlFor="login-email" className="mono-label mb-2 block !text-ink-2">
                Email
              </label>
              <div className="relative">
                <Mail size={16} className="pointer-events-none absolute top-1/2 left-4 -translate-y-1/2 text-ink-3" />
                <input
                  id="login-email"
                  type="email"
                  autoComplete="email"
                  value={email}
                  onChange={(event) => setEmail(event.target.value)}
                  placeholder="nama@perusahaan.co"
                  className={`${inputClass(Boolean(fields.email), 'h-[52px] pr-11 pl-11 text-[15px]')}`}
                />
                {emailValid && (
                  <span className="absolute top-1/2 right-4 flex h-5 w-5 -translate-y-1/2 items-center justify-center rounded-full bg-[#10B981]/12 text-ok">
                    <Check size={12} strokeWidth={3} />
                  </span>
                )}
              </div>
              {fields.email && <p className="mt-1.5 text-xs text-danger">{fields.email}</p>}
            </div>

            <div>
              <label htmlFor="login-password" className="mono-label mb-2 block !text-ink-2">
                Password
              </label>
              <div className="relative">
                <Lock size={16} className="pointer-events-none absolute top-1/2 left-4 -translate-y-1/2 text-ink-3" />
                <input
                  id="login-password"
                  type={showPassword ? 'text' : 'password'}
                  autoComplete="current-password"
                  value={password}
                  onChange={(event) => setPassword(event.target.value)}
                  placeholder="Masukkan kata sandi"
                  className={`${inputClass(Boolean(fields.password), 'h-[52px] pr-12 pl-11 text-[15px] focus:border-accent')}`}
                />
                <button
                  type="button"
                  onClick={() => setShowPassword((value) => !value)}
                  className="focus-ring absolute top-1/2 right-3.5 flex h-8 w-8 -translate-y-1/2 items-center justify-center rounded-lg text-ink-3 transition-colors hover:text-ink"
                  aria-label={showPassword ? 'Sembunyikan kata sandi' : 'Tampilkan kata sandi'}
                >
                  {showPassword ? <Eye size={17} /> : <EyeOff size={17} />}
                </button>
              </div>
              {fields.password && <p className="mt-1.5 text-xs text-danger">{fields.password}</p>}
            </div>

            <label className="flex w-fit cursor-pointer items-center gap-2.5 text-[13px] text-ink-2 select-none">
              <input
                type="checkbox"
                checked={remember}
                onChange={(event) => setRemember(event.target.checked)}
                className="peer sr-only"
              />
              <span className="flex h-[18px] w-[18px] items-center justify-center rounded-[5px] border border-line bg-card-alt transition-colors peer-checked:border-accent peer-checked:bg-accent peer-focus-visible:ring-2 peer-focus-visible:ring-accent/50">
                {remember && <Check size={12} strokeWidth={3.5} className="text-white" />}
              </span>
              Tetap masuk di perangkat ini
            </label>

            <Button type="submit" size="lg" full loading={submitting} iconRight={<ArrowRight size={16} />} className="h-[54px] !text-sm">
              {submitting ? 'Memproses…' : 'Sign in'}
            </Button>
          </div>
        </form>
      </div>
    </div>
  )
}
