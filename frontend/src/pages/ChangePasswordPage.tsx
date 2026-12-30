import { useState, type FormEvent } from 'react'
import { Navigate, useNavigate } from 'react-router-dom'
import { KeyRound, LogOut } from 'lucide-react'
import { useAuth } from '../lib/auth'
import { ApiError, errorMessage } from '../lib/api'
import { Button, Field, InfoNote, Input, Spinner, useToast } from '../components/ui'

export function ChangePasswordPage() {
  const { status, profile, changePassword, logout } = useAuth()
  const navigate = useNavigate()
  const { show } = useToast()
  const [currentPassword, setCurrentPassword] = useState('')
  const [newPassword, setNewPassword] = useState('')
  const [confirmPassword, setConfirmPassword] = useState('')
  const [submitting, setSubmitting] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [fields, setFields] = useState<Record<string, string>>({})

  if (status === 'loading') {
    return (
      <div className="flex h-screen items-center justify-center bg-canvas">
        <Spinner className="h-6 w-6" />
      </div>
    )
  }
  if (status === 'guest' || !profile) return <Navigate to="/login" replace />

  const forced = profile.must_change_password

  const onSubmit = async (event: FormEvent) => {
    event.preventDefault()
    const next: Record<string, string> = {}
    if (!currentPassword) next.current_password = 'Kata sandi saat ini wajib diisi.'
    if (!newPassword) next.new_password = 'Kata sandi baru wajib diisi.'
    else if (newPassword.length < 8) next.new_password = 'Kata sandi baru minimal 8 karakter.'
    else if (!/[A-Za-z]/.test(newPassword) || !/\d/.test(newPassword))
      next.new_password = 'Kata sandi baru harus mengandung minimal satu huruf dan satu angka.'
    else if (newPassword === currentPassword)
      next.new_password = 'Kata sandi baru harus berbeda dari kata sandi saat ini.'
    if (confirmPassword !== newPassword) next.confirm_password = 'Konfirmasi kata sandi tidak cocok.'
    setFields(next)
    if (Object.keys(next).length > 0) return

    setSubmitting(true)
    setError(null)
    try {
      await changePassword(currentPassword, newPassword)
      show('Kata sandi berhasil diperbarui.')
      navigate('/app/dashboard', { replace: true })
    } catch (err) {
      if (err instanceof ApiError && err.fields) setFields(err.fields)
      setError(errorMessage(err))
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <div className="flex min-h-screen items-center justify-center bg-canvas px-5 py-10">
      <div className="w-full max-w-[480px] rounded-2xl bg-card p-7 sm:p-8">
        <div className="mb-6 flex items-center gap-3">
          <span className="flex h-11 w-11 items-center justify-center rounded-xl bg-accent/12 text-accent">
            <KeyRound size={20} />
          </span>
          <div>
            <h1 className="text-xl font-bold tracking-[-0.3px] text-ink">Ganti kata sandi</h1>
            <p className="text-xs text-ink-2">{profile.name} • {profile.email}</p>
          </div>
        </div>

        {forced && (
          <InfoNote tone="warn" className="mb-5">
            Anda masih memakai kata sandi sementara. Tetapkan kata sandi baru terlebih dahulu sebelum melanjutkan.
          </InfoNote>
        )}
        {error && (
          <InfoNote tone="warn" className="mb-5">
            {error}
          </InfoNote>
        )}

        <form onSubmit={onSubmit} noValidate className="flex flex-col gap-4">
          <Field label="Kata sandi saat ini" error={fields.current_password}>
            <Input
              type="password"
              autoComplete="current-password"
              value={currentPassword}
              onChange={(event) => setCurrentPassword(event.target.value)}
              invalid={Boolean(fields.current_password)}
            />
          </Field>
          <Field
            label="Kata sandi baru"
            error={fields.new_password}
            hint="Minimal 8 karakter, mengandung huruf dan angka, serta berbeda dari kata sandi saat ini."
          >
            <Input
              type="password"
              autoComplete="new-password"
              value={newPassword}
              onChange={(event) => setNewPassword(event.target.value)}
              invalid={Boolean(fields.new_password)}
            />
          </Field>
          <Field label="Konfirmasi kata sandi baru" error={fields.confirm_password}>
            <Input
              type="password"
              autoComplete="new-password"
              value={confirmPassword}
              onChange={(event) => setConfirmPassword(event.target.value)}
              invalid={Boolean(fields.confirm_password)}
            />
          </Field>

          <div className="mt-2 flex flex-wrap items-center gap-3">
            <Button type="submit" loading={submitting} className="flex-1">
              Simpan kata sandi
            </Button>
            {forced ? (
              <Button
                variant="secondary"
                icon={<LogOut size={15} />}
                onClick={() => {
                  void logout().then(() => navigate('/login'))
                }}
              >
                Keluar
              </Button>
            ) : (
              <Button variant="secondary" onClick={() => navigate(-1)}>
                Batal
              </Button>
            )}
          </div>
        </form>
      </div>
    </div>
  )
}
