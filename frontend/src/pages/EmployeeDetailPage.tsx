import { useEffect, useMemo, useState, type FormEvent } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import {
  ArrowRight,
  Building2,
  CalendarClock,
  Pencil,
  ShieldOff,
  UserX,
} from 'lucide-react'
import { api, ApiError, errorMessage } from '../lib/api'
import { useAsync } from '../lib/hooks'
import { useAuth } from '../lib/auth'
import {
  accountStatusLabel,
  formatDateLong,
  formatDateMedium,
  formatDateTimeShort,
  formatTime,
  roleLabel,
} from '../lib/format'
import type { EmployeeList, EmployeeView, RecordsList, TeamList } from '../lib/types'
import {
  AccountStatusBadge,
  Avatar,
  Badge,
  Breadcrumb,
  Button,
  Card,
  EmptyState,
  ErrorState,
  Field,
  InfoItem,
  InfoNote,
  Input,
  LoadingBlock,
  Modal,
  RoleBadge,
  Select,
  StatusBadge,
  TableWrap,
  Td,
  Th,
  Tr,
  useToast,
} from '../components/ui'

export function EmployeeDetailPage() {
  const { id } = useParams<{ id: string }>()
  const navigate = useNavigate()
  const { timezone } = useAuth()
  const { show } = useToast()

  const employee = useAsync((signal) => api.get<EmployeeView>(`/employees/${id}`, undefined, signal), [id])
  const records = useAsync(
    (signal) => api.get<RecordsList>('/attendance/records', { employee_id: id, per_page: 8, page: 1 }, signal),
    [id],
  )
  const teams = useAsync((signal) => api.get<TeamList>('/teams', { per_page: 100 }, signal), [])
  const managers = useAsync(
    (signal) => api.get<EmployeeList>('/employees', { role: 'manajer', status: 'active', per_page: 100 }, signal),
    [],
  )

  const [editOpen, setEditOpen] = useState(false)
  const [deactivateOpen, setDeactivateOpen] = useState(false)
  const [deactivating, setDeactivating] = useState(false)
  const [deactivateError, setDeactivateError] = useState<string | null>(null)

  const data = employee.data

  const confirmDeactivate = async () => {
    if (!data) return
    setDeactivating(true)
    setDeactivateError(null)
    try {
      const updated = await api.post<EmployeeView>(`/employees/${data.id}/deactivate`)
      employee.setData(updated)
      setDeactivateOpen(false)
      show(`Akun ${updated.name} berhasil dinonaktifkan.`)
    } catch (err) {
      setDeactivateError(errorMessage(err))
    } finally {
      setDeactivating(false)
    }
  }

  if (employee.error) {
    return (
      <>
        <Breadcrumb items={[{ label: 'Karyawan', to: '/app/people' }, { label: 'Detail karyawan' }]} />
        <ErrorState message={errorMessage(employee.error)} onRetry={employee.reload} />
      </>
    )
  }

  if (employee.loading && !data) {
    return (
      <>
        <Breadcrumb items={[{ label: 'Karyawan', to: '/app/people' }, { label: 'Detail karyawan' }]} />
        <LoadingBlock rows={8} />
      </>
    )
  }

  if (!data) return null

  return (
    <>
      <Breadcrumb items={[{ label: 'Karyawan', to: '/app/people' }, { label: 'Detail karyawan' }]} />

      <div className="mb-6 flex flex-wrap items-start justify-between gap-4">
        <div className="flex min-w-0 items-start gap-4">
          <Avatar name={data.name} size="xl" />
          <div className="min-w-0">
            <div className="flex flex-wrap items-center gap-3">
              <h1 className="text-2xl font-bold tracking-[-0.4px] text-ink">{data.name}</h1>
              <AccountStatusBadge status={data.status} />
            </div>
            <p className="mt-1 text-sm text-ink-2">
              {data.email} • {roleLabel(data.role)} • {data.team?.name ?? 'Tanpa tim'}
            </p>
            {data.position && <p className="mt-0.5 text-xs text-ink-3">{data.position}</p>}
          </div>
        </div>
        <div className="flex flex-wrap items-center gap-3">
          <Button
            variant="secondary"
            icon={<UserX size={15} />}
            disabled={data.status === 'inactive'}
            onClick={() => {
              setDeactivateError(null)
              setDeactivateOpen(true)
            }}
          >
            Nonaktifkan
          </Button>
          <Button icon={<Pencil size={14} />} onClick={() => setEditOpen(true)}>
            Ubah data
          </Button>
        </div>
      </div>

      <div className="grid grid-cols-1 gap-5 xl:grid-cols-[minmax(0,1fr)_minmax(0,1.15fr)]">
        <Card className="h-fit p-6">
          <div className="flex flex-wrap items-start justify-between gap-2">
            <h2 className="text-lg font-semibold text-ink">Data dasar</h2>
            <span className="text-xs text-ink-3">Diperbarui {formatDateTimeShort(data.updated_at, timezone)}</span>
          </div>
          <div className="mt-5 grid grid-cols-1 gap-x-8 gap-y-5 sm:grid-cols-2">
            <InfoItem label="Nama lengkap">{data.name}</InfoItem>
            <InfoItem label="Email">{data.email}</InfoItem>
            <InfoItem label="Role">
              <RoleBadge role={data.role} />
            </InfoItem>
            <InfoItem label="Jabatan">{data.position || '—'}</InfoItem>
            <InfoItem label="Kode karyawan">{data.employee_code || '—'}</InfoItem>
            <InfoItem label="Status akun">{accountStatusLabel(data.status)}</InfoItem>
            <InfoItem label="Tim">
              {data.team ? (
                <span className="inline-flex items-center gap-1.5">
                  <Building2 size={14} className="text-ink-3" /> {data.team.name}
                </span>
              ) : (
                '—'
              )}
            </InfoItem>
            <InfoItem label="Manajer">
              {data.manager ? (
                <span className="inline-flex items-center gap-2">
                  <Avatar name={data.manager.name} size="xs" /> {data.manager.name}
                </span>
              ) : (
                '—'
              )}
            </InfoItem>
            <InfoItem label="Dibuat oleh">{data.created_by?.name ?? '—'}</InfoItem>
            <InfoItem label="Waktu pembuatan">{formatDateTimeShort(data.created_at, timezone)}</InfoItem>
            <InfoItem label="Terakhir diperbarui">{formatDateTimeShort(data.updated_at, timezone)}</InfoItem>
            {data.must_change_password && (
              <InfoItem label="Kata sandi">
                <Badge tone="warn">Masih kata sandi sementara</Badge>
              </InfoItem>
            )}
          </div>
          {data.status === 'inactive' && (
            <InfoNote tone="warn" className="mt-5">
              Akun ini nonaktif. Semua sesi aktif telah dicabut; riwayat absensi dan koreksi tetap tersimpan.
            </InfoNote>
          )}
        </Card>

        <Card className="p-6">
          <div className="flex flex-wrap items-start justify-between gap-3">
            <div>
              <h2 className="text-lg font-semibold text-ink">Riwayat absensi</h2>
              <p className="mt-0.5 text-xs text-ink-2">8 catatan terakhir</p>
            </div>
            <Link
              to={`/app/attendance?employee_id=${data.id}`}
              className="inline-flex items-center gap-1.5 text-xs font-semibold text-accent hover:text-accent-hover"
            >
              Buka Data Absensi <ArrowRight size={14} />
            </Link>
          </div>

          {records.error ? (
            <ErrorState className="mt-4" message={errorMessage(records.error)} onRetry={records.reload} />
          ) : records.loading && !records.data ? (
            <LoadingBlock className="mt-4" rows={6} />
          ) : (records.data?.items.length ?? 0) === 0 ? (
            <EmptyState
              icon={<CalendarClock size={20} />}
              title="Belum ada catatan absensi"
              description="Riwayat kehadiran karyawan ini akan tampil setelah ada catatan absensi."
            />
          ) : (
            <TableWrap className="mt-4">
              <thead>
                <tr>
                  <Th>Tanggal</Th>
                  <Th>Check-in</Th>
                  <Th>Check-out</Th>
                  <Th>Status</Th>
                  <Th>Keterangan</Th>
                </tr>
              </thead>
              <tbody>
                {records.data?.items.map((item) => (
                  <Tr key={item.id} onClick={() => navigate(`/app/attendance/${item.id}`)}>
                    <Td className="text-[13px]">{formatDateLong(item.work_date)}</Td>
                    <Td className="font-mono text-xs">{formatTime(item.check_in_at, timezone)}</Td>
                    <Td className="font-mono text-xs">{item.check_out_at ? formatTime(item.check_out_at, timezone) : '—'}</Td>
                    <Td>
                      <StatusBadge status={item.status} />
                    </Td>
                    <Td>
                      {item.pending_correction ? (
                        <Badge tone="warn">Koreksi menunggu</Badge>
                      ) : item.has_correction ? (
                        <Badge tone="ok">Dikoreksi</Badge>
                      ) : (
                        <span className="text-ink-3">—</span>
                      )}
                    </Td>
                  </Tr>
                ))}
              </tbody>
            </TableWrap>
          )}
        </Card>
      </div>

      <EditEmployeeModal
        open={editOpen}
        employee={data}
        teams={teams.data?.items ?? []}
        managers={(managers.data?.items ?? []).filter((item) => item.id !== data.id)}
        onClose={() => setEditOpen(false)}
        onSaved={(updated) => {
          employee.setData(updated)
          setEditOpen(false)
          records.reload()
          show('Data karyawan berhasil diperbarui.')
        }}
      />

      <Modal
        open={deactivateOpen}
        onClose={() => setDeactivateOpen(false)}
        title="Nonaktifkan akun"
        subtitle={`${data.name} • ${data.email}`}
        icon={<ShieldOff size={18} />}
        width="sm"
        footer={
          <>
            <Button variant="secondary" onClick={() => setDeactivateOpen(false)}>
              Batal
            </Button>
            <Button variant="danger" loading={deactivating} onClick={confirmDeactivate} icon={<UserX size={15} />}>
              Nonaktifkan akun
            </Button>
          </>
        }
      >
        <p className="text-sm leading-relaxed text-ink-2">
          Menonaktifkan akun akan mencabut seluruh sesi aktif dan mencegah pengguna login kembali. Riwayat absensi,
          pengajuan koreksi, dan audit trail tetap tersimpan.
        </p>
        {deactivateError && <InfoNote tone="warn" className="mt-4">{deactivateError}</InfoNote>}
      </Modal>
    </>
  )
}

function EditEmployeeModal({
  open,
  employee,
  teams,
  managers,
  onClose,
  onSaved,
}: {
  open: boolean
  employee: EmployeeView
  teams: Array<{ id: string; name: string }>
  managers: Array<Pick<EmployeeView, 'id' | 'name' | 'team'>>
  onClose: () => void
  onSaved: (updated: EmployeeView) => void
}) {
  const [name, setName] = useState('')
  const [email, setEmail] = useState('')
  const [role, setRole] = useState('karyawan')
  const [position, setPosition] = useState('')
  const [employeeCode, setEmployeeCode] = useState('')
  const [teamId, setTeamId] = useState('')
  const [managerId, setManagerId] = useState('')
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [fields, setFields] = useState<Record<string, string>>({})

  useEffect(() => {
    if (!open) return
    setName(employee.name)
    setEmail(employee.email)
    setRole(employee.role)
    setPosition(employee.position ?? '')
    setEmployeeCode(employee.employee_code ?? '')
    setTeamId(employee.team?.id ?? '')
    setManagerId(employee.manager?.id ?? '')
    setError(null)
    setFields({})
  }, [open, employee])

  const teamOptions = useMemo(() => teams, [teams])

  const onSubmit = async (event: FormEvent) => {
    event.preventDefault()
    const next: Record<string, string> = {}
    if (!name.trim()) next.name = 'Nama lengkap wajib diisi.'
    if (!email.trim()) next.email = 'Email wajib diisi.'
    else if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email.trim())) next.email = 'Format email tidak valid.'
    if (role === 'manajer' && !teamId) next.team_id = 'Role Manajer wajib memiliki tim.'
    setFields(next)
    if (Object.keys(next).length > 0) return

    setSaving(true)
    setError(null)
    try {
      const updated = await api.put<EmployeeView>(`/employees/${employee.id}`, {
        name: name.trim(),
        email: email.trim().toLowerCase(),
        role,
        status: employee.status,
        team_id: teamId || null,
        manager_id: role === 'manajer' ? null : managerId || null,
        employee_code: employeeCode.trim() || null,
        position: position.trim() || null,
      })
      onSaved(updated)
    } catch (err) {
      if (err instanceof ApiError && err.fields) setFields(err.fields)
      setError(errorMessage(err))
    } finally {
      setSaving(false)
    }
  }

  return (
    <Modal
      open={open}
      onClose={onClose}
      title="Ubah data karyawan"
      subtitle={`${employee.name} • ${employee.email}`}
      icon={<Pencil size={17} />}
      width="lg"
    >
      <form onSubmit={onSubmit} noValidate className="flex flex-col gap-4">
        {error && <InfoNote tone="warn">{error}</InfoNote>}
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <Field label="Nama lengkap" error={fields.name} required>
            <Input value={name} onChange={(event) => setName(event.target.value)} invalid={Boolean(fields.name)} />
          </Field>
          <Field label="Email" error={fields.email} required>
            <Input
              type="email"
              value={email}
              onChange={(event) => setEmail(event.target.value)}
              invalid={Boolean(fields.email)}
            />
          </Field>
          <Field label="Jabatan" error={fields.position}>
            <Input value={position} onChange={(event) => setPosition(event.target.value)} />
          </Field>
          <Field label="Kode karyawan" error={fields.employee_code}>
            <Input value={employeeCode} onChange={(event) => setEmployeeCode(event.target.value)} />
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
              <option value="karyawan">Karyawan</option>
              <option value="manajer">Manajer</option>
              <option value="admin_hr">Admin / HR</option>
            </Select>
          </Field>
          <Field label="Tim" error={fields.team_id} required={role === 'manajer'}>
            <Select value={teamId} onChange={(event) => setTeamId(event.target.value)} invalid={Boolean(fields.team_id)}>
              <option value="">Tanpa tim</option>
              {teamOptions.map((team) => (
                <option key={team.id} value={team.id}>
                  {team.name}
                </option>
              ))}
            </Select>
          </Field>
          {role !== 'manajer' && (
            <Field label="Manajer (opsional)" error={fields.manager_id} className="sm:col-span-2">
              <Select value={managerId} onChange={(event) => setManagerId(event.target.value)} invalid={Boolean(fields.manager_id)}>
                <option value="">Tanpa manajer</option>
                {managers.map((manager) => (
                  <option key={manager.id} value={manager.id}>
                    {manager.name}
                    {manager.team?.name ? ` - Manajer ${manager.team.name}` : ''}
                  </option>
                ))}
              </Select>
            </Field>
          )}
        </div>
        <p className="text-xs text-ink-3">
          Status akun saat ini: {accountStatusLabel(employee.status)}. Gunakan tombol Nonaktifkan pada halaman detail
          untuk menonaktifkan akun.
        </p>
        <div className="flex flex-wrap items-center justify-between gap-3 border-t border-line pt-4">
          <span className="text-xs text-ink-3">Terakhir diperbarui {formatDateMedium(employee.updated_at.slice(0, 10))}</span>
          <div className="flex items-center gap-3">
            <Button variant="secondary" onClick={onClose}>
              Batal
            </Button>
            <Button type="submit" loading={saving}>
              Simpan perubahan
            </Button>
          </div>
        </div>
      </form>
    </Modal>
  )
}
