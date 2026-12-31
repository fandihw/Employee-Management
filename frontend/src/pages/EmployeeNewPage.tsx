import { useMemo, useState, type FormEvent } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { ArrowLeft, Building2, Check, Copy, Eye, EyeOff, Plus, ShieldCheck, UserPlus } from 'lucide-react'
import { api, ApiError, errorMessage } from '../lib/api'
import { useAuth } from '../lib/auth'
import { useAsync } from '../lib/hooks'
import { formatDateMedium, formatDayDateTime, roleLabel } from '../lib/format'
import type { CreateEmployeeResult, EmployeeList, TeamList, TeamView } from '../lib/types'
import {
  Badge,
  Breadcrumb,
  Button,
  Card,
  Field,
  InfoNote,
  Input,
  Modal,
  PageHeading,
  Select,
  useToast,
} from '../components/ui'

export function EmployeeNewPage() {
  const navigate = useNavigate()
  const { profile, timezone } = useAuth()
  const { show } = useToast()

  const [name, setName] = useState('')
  const [email, setEmail] = useState('')
  const [position, setPosition] = useState('')
  const [employeeCode, setEmployeeCode] = useState('')
  const [role, setRole] = useState('karyawan')
  const [teamId, setTeamId] = useState('')
  const [managerId, setManagerId] = useState('')
  const [status, setStatus] = useState('active')
  const [temporaryPassword, setTemporaryPassword] = useState('')
  const [showPassword, setShowPassword] = useState(false)
  const [submitting, setSubmitting] = useState(false)
  const [formError, setFormError] = useState<string | null>(null)
  const [fields, setFields] = useState<Record<string, string>>({})

  const [newTeamName, setNewTeamName] = useState('')
  const [creatingTeam, setCreatingTeam] = useState(false)
  const [teamError, setTeamError] = useState<string | null>(null)

  const [created, setCreated] = useState<CreateEmployeeResult | null>(null)
  const [copied, setCopied] = useState(false)

  const teams = useAsync((signal) => api.get<TeamList>('/teams', { per_page: 100 }, signal), [])
  const managers = useAsync(
    (signal) =>
      api.get<EmployeeList>('/employees', { role: 'manajer', status: 'active', per_page: 100 }, signal),
    [],
  )

  const teamList = teams.data?.items ?? []
  const managerList = useMemo(
    () => (managers.data?.items ?? []).filter((manager) => manager.status === 'active'),
    [managers.data],
  )

  const addTeam = async () => {
    const trimmed = newTeamName.trim()
    if (!trimmed) {
      setTeamError('Nama tim wajib diisi.')
      return
    }
    setCreatingTeam(true)
    setTeamError(null)
    try {
      const team = await api.post<TeamView>('/teams', { name: trimmed })
      show(`Tim ${team.name} berhasil ditambahkan.`)
      setNewTeamName('')
      teams.reload()
      setTeamId(team.id)
    } catch (err) {
      if (err instanceof ApiError && err.fields?.name) setTeamError(err.fields.name)
      else setTeamError(errorMessage(err))
    } finally {
      setCreatingTeam(false)
    }
  }

  const onSubmit = async (event: FormEvent) => {
    event.preventDefault()
    const next: Record<string, string> = {}
    if (!name.trim()) next.name = 'Nama lengkap wajib diisi.'
    if (!email.trim()) next.email = 'Email wajib diisi.'
    else if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email.trim())) next.email = 'Format email tidak valid.'
    if (!role) next.role = 'Role wajib dipilih.'
    if (!temporaryPassword) next.temporary_password = 'Kata sandi sementara wajib diisi.'
    else if (temporaryPassword.length < 8) next.temporary_password = 'Kata sandi sementara minimal 8 karakter.'
    else if (temporaryPassword.length > 128) next.temporary_password = 'Kata sandi sementara maksimal 128 karakter.'
    else if (!/[A-Za-z]/.test(temporaryPassword) || !/\d/.test(temporaryPassword))
      next.temporary_password = 'Kata sandi sementara harus mengandung minimal satu huruf dan satu angka.'
    if (role === 'manajer' && !teamId) next.team_id = 'Role Manajer wajib memiliki tim.'
    setFields(next)
    if (Object.keys(next).length > 0) return

    setSubmitting(true)
    setFormError(null)
    try {
      const result = await api.post<CreateEmployeeResult>('/employees', {
        name: name.trim(),
        email: email.trim().toLowerCase(),
        role,
        status,
        team_id: teamId || null,
        manager_id: role === 'manajer' ? null : managerId || null,
        employee_code: employeeCode.trim() || null,
        position: position.trim() || null,
        temporary_password: temporaryPassword,
      })
      setCreated(result)
    } catch (err) {
      if (err instanceof ApiError && err.fields) setFields(err.fields)
      setFormError(errorMessage(err))
    } finally {
      setSubmitting(false)
    }
  }

  const copyPassword = async () => {
    if (!created) return
    try {
      await navigator.clipboard.writeText(created.temporary_password)
      setCopied(true)
      window.setTimeout(() => setCopied(false), 2000)
    } catch {
      show('Tidak dapat menyalin ke papan klip. Salin kata sandi secara manual.', 'error')
    }
  }

  return (
    <>
      <Breadcrumb items={[{ label: 'Karyawan', to: '/app/people' }, { label: 'Tambah akun' }]} />
      <PageHeading
        title="Tambah akun"
        subtitle="Buat akun untuk karyawan, manajer, atau Admin/HR. Anda menetapkan kata sandi sementara yang wajib diganti pengguna saat login pertama."
        actions={
          <Link to="/app/people">
            <Button variant="secondary" icon={<ArrowLeft size={15} />}>
              Kembali
            </Button>
          </Link>
        }
      />

      <form onSubmit={onSubmit} noValidate className="grid grid-cols-1 gap-5 xl:grid-cols-[minmax(0,1fr)_360px]">
        <div className="flex flex-col gap-5">
          {formError && <InfoNote tone="warn">{formError}</InfoNote>}

          <Card className="p-6">
            <div className="flex items-start justify-between gap-3">
              <div>
                <h2 className="text-lg font-semibold text-ink">Informasi akun</h2>
                <p className="mt-0.5 text-xs text-ink-2">Field mengikuti role yang dipilih</p>
              </div>
              <span className="flex h-10 w-10 items-center justify-center rounded-xl bg-accent/12 text-accent">
                <UserPlus size={18} />
              </span>
            </div>

            <div className="mt-5 grid grid-cols-1 gap-4 sm:grid-cols-2">
              <Field label="Nama lengkap" error={fields.name} required>
                <Input
                  value={name}
                  onChange={(event) => setName(event.target.value)}
                  placeholder="Aditya Pratama"
                  invalid={Boolean(fields.name)}
                />
              </Field>
              <Field label="Email" error={fields.email} hint="Format valid • email belum terdaftar" required>
                <Input
                  type="email"
                  value={email}
                  onChange={(event) => setEmail(event.target.value)}
                  placeholder="aditya.pratama@perusahaan.co"
                  invalid={Boolean(fields.email)}
                />
              </Field>
              <Field label="Jabatan" error={fields.position}>
                <Input
                  value={position}
                  onChange={(event) => setPosition(event.target.value)}
                  placeholder="Engineering Manager"
                  invalid={Boolean(fields.position)}
                />
              </Field>
              <Field label="Kode karyawan" error={fields.employee_code}>
                <Input
                  value={employeeCode}
                  onChange={(event) => setEmployeeCode(event.target.value)}
                  placeholder="KIT-043"
                  invalid={Boolean(fields.employee_code)}
                />
              </Field>
              <Field label="Role" error={fields.role} required>
                <Select
                  value={role}
                  onChange={(event) => {
                    const nextRole = event.target.value
                    setRole(nextRole)
                    if (nextRole === 'manajer') setManagerId('')
                  }}
                  invalid={Boolean(fields.role)}
                >
                  <option value="" disabled>
                    Pilih satu role
                  </option>
                  <option value="karyawan">Karyawan</option>
                  <option value="manajer">Manajer</option>
                  <option value="admin_hr">Admin / HR</option>
                </Select>
              </Field>
              <Field label="Status akun" error={fields.status} hint="Aktif secara default. Pengguna dapat login setelah aktivasi.">
                <Select value={status} onChange={(event) => setStatus(event.target.value)}>
                  <option value="active">Aktif</option>
                  <option value="inactive">Nonaktif</option>
                </Select>
              </Field>
              <Field
                label="Kata sandi sementara"
                error={fields.temporary_password}
                hint="Minimal 8 karakter, mengandung huruf dan angka. Pengguna wajib menggantinya saat login pertama."
                required
                className="sm:col-span-2"
              >
                <div className="relative">
                  <Input
                    type={showPassword ? 'text' : 'password'}
                    autoComplete="new-password"
                    value={temporaryPassword}
                    onChange={(event) => setTemporaryPassword(event.target.value)}
                    placeholder="Contoh: Kite2026Aman"
                    invalid={Boolean(fields.temporary_password)}
                    className="pr-11"
                  />
                  <button
                    type="button"
                    onClick={() => setShowPassword((value) => !value)}
                    className="focus-ring absolute top-1/2 right-2 flex h-8 w-8 -translate-y-1/2 items-center justify-center rounded-lg text-ink-3 transition-colors hover:text-ink"
                    aria-label={showPassword ? 'Sembunyikan kata sandi' : 'Tampilkan kata sandi'}
                  >
                    {showPassword ? <Eye size={16} /> : <EyeOff size={16} />}
                  </button>
                </div>
              </Field>
            </div>
          </Card>

          <Card className="p-6">
            <h2 className="text-lg font-semibold text-ink">Relasi organisasi</h2>
            <p className="mt-0.5 text-xs text-ink-2">
              Role terpilih: {roleLabel(role)} — {role === 'manajer' ? 'tim wajib diisi.' : 'tim dan manajer opsional.'}
            </p>
            <div className="mt-5 grid grid-cols-1 gap-4 sm:grid-cols-2">
              <Field label="Tim" error={fields.team_id} required={role === 'manajer'}>
                <Select value={teamId} onChange={(event) => setTeamId(event.target.value)} invalid={Boolean(fields.team_id)}>
                  <option value="">Tanpa tim</option>
                  {teamList.map((team) => (
                    <option key={team.id} value={team.id}>
                      {team.name}
                    </option>
                  ))}
                </Select>
              </Field>
              {role !== 'manajer' && (
                <Field
                  label="Manajer (opsional)"
                  error={fields.manager_id}
                  hint="Kosongkan jika melapor langsung ke Admin/HR"
                >
                  <Select
                    value={managerId}
                    onChange={(event) => setManagerId(event.target.value)}
                    invalid={Boolean(fields.manager_id)}
                  >
                    <option value="">Tanpa manajer</option>
                    {managerList.map((manager) => (
                      <option key={manager.id} value={manager.id}>
                        {manager.name}
                        {manager.team?.name ? ` - Manajer ${manager.team.name}` : ''}
                      </option>
                    ))}
                  </Select>
                </Field>
              )}
            </div>
            <div className="mt-5 flex flex-wrap items-center justify-between gap-3 border-t border-line pt-4">
              <p className="text-xs text-ink-3">
                Pembuat: {profile?.name} • {formatDayDateTime(new Date().toISOString(), timezone)}
              </p>
              <div className="flex items-center gap-3">
                <Button variant="secondary" onClick={() => navigate('/app/people')}>
                  Batal
                </Button>
                <Button type="submit" loading={submitting} icon={<UserPlus size={15} />}>
                  Buat akun
                </Button>
              </div>
            </div>
          </Card>
        </div>

        <Card className="h-fit p-6">
          <div className="flex items-center gap-3">
            <span className="flex h-10 w-10 items-center justify-center rounded-xl bg-accent/12 text-accent">
              <Building2 size={18} />
            </span>
            <div>
              <h2 className="text-lg font-semibold text-ink">Tim</h2>
              <p className="text-xs text-ink-2">{teamList.length} tim tersedia</p>
            </div>
          </div>
          <div className="mt-4 flex flex-col gap-2">
            {teams.loading && !teams.data ? (
              <div className="animate-pulse-soft h-10 rounded-lg bg-card-alt" />
            ) : teamList.length === 0 ? (
              <p className="text-xs text-ink-3">Belum ada tim. Tambahkan tim baru di bawah.</p>
            ) : (
              teamList.map((team) => (
                <button
                  key={team.id}
                  type="button"
                  onClick={() => setTeamId(team.id)}
                  className={`focus-ring flex items-center justify-between rounded-xl px-3.5 py-2.5 text-left text-[13px] transition-colors ${
                    teamId === team.id ? 'bg-accent/12 text-accent' : 'bg-card-alt text-ink hover:bg-[#2b2e36]'
                  }`}
                >
                  <span className="truncate font-medium">{team.name}</span>
                  <span className="font-mono text-[11px] text-ink-3">{team.member_count}</span>
                </button>
              ))
            )}
          </div>
          <div className="mt-5 border-t border-line pt-4">
            <p className="mono-label mb-2">Tambah tim baru</p>
            <div className="flex gap-2">
              <Input
                value={newTeamName}
                onChange={(event) => setNewTeamName(event.target.value)}
                placeholder="Nama tim baru…"
                invalid={Boolean(teamError)}
                className="!h-10"
              />
              <Button variant="secondary" onClick={addTeam} loading={creatingTeam} icon={<Plus size={14} />}>
                Tambah
              </Button>
            </div>
            {teamError && <p className="mt-1.5 text-xs text-danger">{teamError}</p>}
          </div>
          <div className="mt-5 flex items-start gap-2 rounded-xl bg-card-alt px-3.5 py-3 text-[11px] leading-relaxed text-ink-3">
            <ShieldCheck size={14} className="mt-0.5 shrink-0 text-ink-3" />
            Kata sandi sementara ditetapkan oleh Admin/HR dan hanya ditampilkan sekali setelah akun dibuat. Pengguna wajib menggantinya saat login pertama.
          </div>
        </Card>
      </form>

      <Modal
        open={created !== null}
        onClose={() => {
          if (created) navigate(`/app/people/${created.employee.id}`)
        }}
        title="Akun berhasil dibuat"
        subtitle={created ? `${created.employee.name} • ${created.employee.email}` : undefined}
        icon={<Check size={18} />}
        footer={
          <>
            <Button
              variant="secondary"
              onClick={() => {
                setCreated(null)
                setName('')
                setEmail('')
                setPosition('')
                setEmployeeCode('')
                setRole('karyawan')
                setTeamId('')
                setManagerId('')
                setStatus('active')
                setTemporaryPassword('')
                setShowPassword(false)
                setFields({})
                setFormError(null)
              }}
            >
              Tambah akun lain
            </Button>
            <Button
              onClick={() => {
                if (created) navigate(`/app/people/${created.employee.id}`)
              }}
            >
              Lihat detail akun
            </Button>
          </>
        }
      >
        {created && (
          <div className="flex flex-col gap-4">
            <InfoNote tone="warn">
              Salin dan serahkan kata sandi sementara yang Anda tetapkan ini kepada pengguna. Kata sandi tidak akan
              ditampilkan lagi setelah jendela ini ditutup.
            </InfoNote>
            <div className="rounded-xl border border-accent/30 bg-accent/8 p-4">
              <p className="mono-label !text-accent">Kata sandi sementara</p>
              <div className="mt-2 flex flex-wrap items-center justify-between gap-3">
                <code className="font-mono text-lg font-semibold tracking-[1.5px] break-all text-ink">
                  {created.temporary_password}
                </code>
                <Button variant="secondary" size="sm" icon={copied ? <Check size={14} /> : <Copy size={14} />} onClick={copyPassword}>
                  {copied ? 'Tersalin' : 'Salin'}
                </Button>
              </div>
            </div>
            <div className="flex flex-wrap items-center gap-2 text-xs text-ink-2">
              <Badge tone="accent">Role: {roleLabel(created.employee.role)}</Badge>
              <Badge tone={created.employee.status === 'inactive' ? 'muted' : 'ok'}>
                Status: {created.employee.status === 'inactive' ? 'Nonaktif' : 'Aktif'}
              </Badge>
              <span>Dibuat {formatDateMedium(created.employee.created_at.slice(0, 10))}</span>
            </div>
            <p className="text-xs leading-relaxed text-ink-3">
              Pengguna wajib mengganti kata sandi sementara ini saat login pertama sebelum dapat mengakses fitur
              lainnya.
            </p>
          </div>
        )}
      </Modal>
    </>
  )
}
