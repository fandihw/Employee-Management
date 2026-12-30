import { useEffect, useState, type FormEvent } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { Clock, Info, Search, Settings2, Users } from 'lucide-react'
import { api, ApiError, errorMessage } from '../lib/api'
import { useAuth } from '../lib/auth'
import { useAsync } from '../lib/hooks'
import {
  addMinutesToHHMM,
  durationFromHHMM,
  formatDateTimeShort,
  formatShiftRange,
  nowTimeInTz,
  workDaysLabel,
  tzGmtLabel,
  tzLabel,
} from '../lib/format'
import type {
  IndividualScheduleList,
  OrganizationSchedule,
  ScheduleAuditLogList,
  ScheduleView,
} from '../lib/types'
import {
  Avatar,
  Badge,
  Button,
  Card,
  EmptyState,
  ErrorState,
  Field,
  InfoNote,
  Input,
  LoadingBlock,
  PageHeading,
  Pagination,
  SearchInput,
  Select,
  TableWrap,
  Td,
  Th,
  Tr,
  cx,
  useToast,
} from '../components/ui'

const TIMEZONES = [
  { value: 'Asia/Jakarta', label: 'WIB • Asia/Jakarta (GMT+7)' },
  { value: 'Asia/Makassar', label: 'WITA • Asia/Makassar (GMT+8)' },
  { value: 'Asia/Jayapura', label: 'WIT • Asia/Jayapura (GMT+9)' },
  { value: 'Asia/Singapore', label: 'SGT • Asia/Singapore (GMT+8)' },
  { value: 'UTC', label: 'UTC • Coordinated Universal Time' },
]

const DAY_OPTIONS: Array<{ value: number; label: string }> = [
  { value: 1, label: 'Senin' },
  { value: 2, label: 'Selasa' },
  { value: 3, label: 'Rabu' },
  { value: 4, label: 'Kamis' },
  { value: 5, label: 'Jumat' },
  { value: 6, label: 'Sabtu' },
  { value: 7, label: 'Minggu' },
]

export function WorkSchedulesPage() {
  const { profile } = useAuth()
  if (profile?.role === 'admin_hr') return <AdminWorkSchedules />
  if (profile?.role === 'manajer') return <ManagerWorkSchedules />
  return null
}

/* ---------------------------------- Admin ---------------------------------- */

function AdminWorkSchedules() {
  const { timezone } = useAuth()
  const { show } = useToast()
  const org = useAsync((signal) => api.get<OrganizationSchedule>('/work-schedules/organization', undefined, signal), [])
  const individuals = useAsync(
    (signal) => api.get<IndividualScheduleList>('/work-schedules/individual', undefined, signal),
    [],
  )
  const audit = useAsync(
    (signal) => api.get<ScheduleAuditLogList>('/work-schedules/audit-logs', { scope: 'organization', per_page: 5 }, signal),
    [],
  )

  const schedule = org.data?.schedule ?? null
  const [workStart, setWorkStart] = useState('08:00')
  const [workEnd, setWorkEnd] = useState('17:00')
  const [tolerance, setTolerance] = useState('15')
  const [workDays, setWorkDays] = useState<number[]>([1, 2, 3, 4, 5])
  const [tz, setTz] = useState('Asia/Jakarta')
  const [initialized, setInitialized] = useState(false)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [fields, setFields] = useState<Record<string, string>>({})

  useEffect(() => {
    if (!org.data || initialized) return
    const s = org.data.schedule
    if (s) {
      setWorkStart(s.work_start)
      setWorkEnd(s.work_end)
      setTolerance(String(s.late_tolerance_minutes))
      setWorkDays([...s.work_days].sort((a, b) => a - b))
      setTz(s.timezone)
    } else {
      setTz(org.data.timezone || timezone)
    }
    setInitialized(true)
  }, [org.data, initialized, timezone])

  const toleranceNumber = Number(tolerance)
  const validTolerance = Number.isInteger(toleranceNumber) && toleranceNumber >= 0 && toleranceNumber <= 240
  const lateAfter = workStart && validTolerance ? addMinutesToHHMM(workStart, toleranceNumber) : '—'
  const duration =
    workStart && workEnd && workStart !== workEnd ? durationFromHHMM(workStart, workEnd) : null
  const dirty = Boolean(
    schedule &&
      (workStart !== schedule.work_start ||
        workEnd !== schedule.work_end ||
        toleranceNumber !== schedule.late_tolerance_minutes ||
        tz !== schedule.timezone ||
        [...workDays].sort().join(',') !== [...schedule.work_days].sort().join(',')),
  )

  const toggleDay = (day: number) => {
    setWorkDays((current) =>
      current.includes(day) ? current.filter((value) => value !== day) : [...current, day].sort((a, b) => a - b),
    )
  }

  const resetForm = () => {
    if (!schedule) return
    setWorkStart(schedule.work_start)
    setWorkEnd(schedule.work_end)
    setTolerance(String(schedule.late_tolerance_minutes))
    setWorkDays([...schedule.work_days].sort((a, b) => a - b))
    setTz(schedule.timezone)
    setFields({})
    setError(null)
  }

  const onSubmit = async (event: FormEvent) => {
    event.preventDefault()
    const next: Record<string, string> = {}
    if (!workStart) next.work_start = 'Jam mulai kerja wajib diisi.'
    if (!workEnd) next.work_end = 'Jam selesai kerja wajib diisi.'
    if (workStart && workEnd && workStart === workEnd)
      next.work_end = 'Jam selesai kerja tidak boleh sama dengan jam mulai kerja.'
    if (!validTolerance) next.late_tolerance_minutes = 'Toleransi harus bilangan bulat 0–240 menit.'
    if (workDays.length === 0) next.work_days = 'Pilih minimal satu hari kerja.'
    if (!tz) next.timezone = 'Zona waktu wajib dipilih.'
    setFields(next)
    setError(null)
    if (Object.keys(next).length > 0) return

    setSaving(true)
    try {
      const updated = await api.put<OrganizationSchedule>('/work-schedules/organization', {
        work_start: workStart,
        work_end: workEnd,
        late_tolerance_minutes: toleranceNumber,
        work_days: workDays,
        timezone: tz,
      })
      org.setData(updated)
      if (updated.schedule) {
        setWorkStart(updated.schedule.work_start)
        setWorkEnd(updated.schedule.work_end)
        setTolerance(String(updated.schedule.late_tolerance_minutes))
        setWorkDays([...updated.schedule.work_days].sort((a, b) => a - b))
        setTz(updated.schedule.timezone)
      }
      audit.reload()
      individuals.reload()
      show('Pengaturan jam kerja organisasi berhasil disimpan.')
    } catch (err) {
      if (err instanceof ApiError && err.fields) setFields(err.fields)
      setError(errorMessage(err))
    } finally {
      setSaving(false)
    }
  }

  const inactiveDays = DAY_OPTIONS.filter((day) => !workDays.includes(day.value)).map((day) => day.label)
  const activeSchedule = schedule
  const individualItems = (individuals.data?.items ?? []).filter((item) => item.schedule !== null)
  const headerTz = activeSchedule?.timezone ?? org.data?.timezone ?? timezone

  return (
    <>
      <PageHeading
        title="Pengaturan jam kerja"
        subtitle="Atur jadwal default organisasi untuk perhitungan absensi berikutnya."
      />

      {org.error && <ErrorState className="mb-5" message={errorMessage(org.error)} onRetry={org.reload} />}

      <div className="grid grid-cols-1 gap-5 xl:grid-cols-[minmax(0,1fr)_360px]">
        <Card className="p-6">
          {org.loading && !org.data ? (
            <LoadingBlock rows={8} />
          ) : (
            <form onSubmit={onSubmit} noValidate className="flex flex-col gap-5">
              <div>
                <h2 className="text-lg font-semibold text-ink">Jadwal default organisasi</h2>
                <p className="mt-0.5 text-xs text-ink-2">
                  Berlaku untuk seluruh karyawan tanpa jadwal individual.
                </p>
              </div>

              {error && <InfoNote tone="warn">{error}</InfoNote>}

              <div className="border-t border-line pt-1">
                <p className="mono-label mb-3 pt-4">Waktu kerja</p>
                <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
                  <Field label="Jam mulai kerja" error={fields.work_start} required>
                    <div className="relative">
                      <Input
                        type="time"
                        value={workStart}
                        onChange={(event) => setWorkStart(event.target.value)}
                        invalid={Boolean(fields.work_start)}
                        className="pr-14 font-mono"
                      />
                      <span className="pointer-events-none absolute top-1/2 right-3.5 -translate-y-1/2 font-mono text-[10px] text-ink-3">
                        {tzLabel(tz)}
                      </span>
                    </div>
                  </Field>
                  <Field
                    label="Jam selesai kerja"
                    error={fields.work_end}
                    required
                    hint={
                      workStart && workEnd && workEnd < workStart
                        ? 'Shift lintas hari: jam selesai dianggap berada pada hari berikutnya.'
                        : undefined
                    }
                  >
                    <div className="relative">
                      <Input
                        type="time"
                        value={workEnd}
                        onChange={(event) => setWorkEnd(event.target.value)}
                        invalid={Boolean(fields.work_end)}
                        className="pr-14 font-mono"
                      />
                      <span className="pointer-events-none absolute top-1/2 right-3.5 -translate-y-1/2 font-mono text-[10px] text-ink-3">
                        {tzLabel(tz)}
                      </span>
                    </div>
                  </Field>
                  <Field label="Zona waktu" error={fields.timezone} required className="sm:col-span-2">
                    <Select value={tz} onChange={(event) => setTz(event.target.value)} invalid={Boolean(fields.timezone)}>
                      {!TIMEZONES.some((item) => item.value === tz) && <option value={tz}>{tz}</option>}
                      {TIMEZONES.map((item) => (
                        <option key={item.value} value={item.value}>
                          {item.label}
                        </option>
                      ))}
                    </Select>
                  </Field>
                  <Field
                    label="Toleransi keterlambatan"
                    error={fields.late_tolerance_minutes}
                    hint={`Check-in setelah pukul ${lateAfter} ${tzLabel(tz)} dihitung terlambat.`}
                    required
                  >
                    <div className="relative">
                      <Input
                        type="number"
                        min={0}
                        max={240}
                        step={1}
                        value={tolerance}
                        onChange={(event) => setTolerance(event.target.value)}
                        invalid={Boolean(fields.late_tolerance_minutes) || !validTolerance}
                        className="pr-16 font-mono"
                      />
                      <span className="pointer-events-none absolute top-1/2 right-3.5 -translate-y-1/2 text-[11px] text-ink-3">
                        menit
                      </span>
                    </div>
                  </Field>
                </div>
                <p className="mt-3 text-xs text-ink-3">
                  {duration
                    ? `Durasi kerja ${duration} per hari.${workEnd < workStart ? ' Shift lintas hari (berakhir hari berikutnya).' : ''}`
                    : 'Jam selesai kerja tidak boleh sama dengan jam mulai kerja.'}
                </p>
              </div>

              <div className="border-t border-line pt-4">
                <div className="mb-3 flex items-center justify-between">
                  <p className="text-[13px] font-semibold text-ink">Hari kerja aktif</p>
                  <span className="font-mono text-[10px] text-ink-3">{workDays.length} dari 7 hari</span>
                </div>
                <div className="flex flex-wrap gap-2">
                  {DAY_OPTIONS.map((day) => {
                    const active = workDays.includes(day.value)
                    return (
                      <button
                        key={day.value}
                        type="button"
                        onClick={() => toggleDay(day.value)}
                        className={cx(
                          'focus-ring h-9 rounded-lg border px-3.5 text-xs font-medium transition-colors',
                          active
                            ? 'border-accent/30 bg-accent/12 text-accent'
                            : 'border-transparent bg-card-alt text-ink-2 hover:text-ink',
                        )}
                      >
                        {day.label}
                      </button>
                    )
                  })}
                </div>
                {fields.work_days && <p className="mt-2 text-xs text-danger">{fields.work_days}</p>}
                <p className="mt-3 text-xs text-ink-3">
                  {inactiveDays.length === 0
                    ? 'Semua hari dihitung sebagai hari kerja.'
                    : `${inactiveDays.join(' dan ')} tidak dihitung sebagai hari kerja.`}
                </p>
              </div>

              <InfoNote icon={<Info size={15} />} tone="neutral">
                <span className="font-semibold text-ink">Berlaku untuk perhitungan berikutnya.</span> Riwayat absensi
                lama tidak dihitung ulang. Perubahan dicatat di audit log.
              </InfoNote>

              {fields.timezone && <p className="text-xs text-danger">{fields.timezone}</p>}

              <div className="flex flex-wrap items-center justify-between gap-3 border-t border-line pt-4">
                <p className="text-xs text-ink-3">
                  {schedule?.updated_by
                    ? `Terakhir diubah: ${schedule.updated_by.name} • ${formatDateTimeShort(schedule.updated_at, headerTz)}`
                    : 'Belum ada riwayat perubahan.'}
                  {dirty ? ' • Ada perubahan belum disimpan' : ''}
                </p>
                <div className="flex items-center gap-3">
                  <Button variant="secondary" onClick={resetForm} disabled={!dirty || saving}>
                    Batal
                  </Button>
                  <Button type="submit" loading={saving}>
                    Simpan perubahan
                  </Button>
                </div>
              </div>
            </form>
          )}
        </Card>

        <div className="flex flex-col gap-5">
          <Card className="p-6">
            <div className="flex items-start justify-between gap-3">
              <h2 className="text-lg font-semibold text-ink">Riwayat perubahan</h2>
              <span className="text-xs text-ink-3">{audit.data?.pagination.total_items ?? 0} perubahan</span>
            </div>
            <div className="mt-4 flex flex-col gap-3">
              {audit.loading && !audit.data ? (
                <LoadingBlock rows={3} />
              ) : (audit.data?.items.length ?? 0) === 0 ? (
                <p className="text-xs text-ink-3">Belum ada perubahan jadwal organisasi.</p>
              ) : (
                audit.data?.items.map((item) => (
                  <div key={item.id} className="border-b border-line/60 pb-3 last:border-0 last:pb-0">
                    <p className="text-xs font-medium text-ink">{scheduleDiffText(item.before_values, item.after_values)}</p>
                    <p className="mt-1 text-[11px] text-ink-3">
                      {item.actor.name} • {formatDateTimeShort(item.created_at, headerTz)}
                    </p>
                  </div>
                ))
              )}
            </div>
            <p className="mt-4 text-[11px] text-ink-3">
              Setiap perubahan mencatat pelaku, waktu, dan nilai sebelum/sesudah.
            </p>
          </Card>

          {activeSchedule && (
            <Card className="p-6">
              <div className="flex items-start justify-between gap-3">
                <h2 className="text-lg font-semibold text-ink">Aturan aktif</h2>
                <Badge tone="muted">Default</Badge>
              </div>
              <div className="mt-4 flex flex-col gap-4">
                <div>
                  <p className="mono-label">Jam kerja</p>
                  <p className="mt-1 text-[13px] font-semibold text-ink">
                    {formatShiftRange(activeSchedule.work_start, activeSchedule.work_end)}{' '}
                    {tzLabel(activeSchedule.timezone)}
                  </p>
                </div>
                <div>
                  <p className="mono-label">Hari aktif</p>
                  <div className="mt-2 flex flex-wrap gap-1.5">
                    {['S', 'S', 'R', 'K', 'J', 'S', 'M'].map((label, index) => {
                      const dayNumber = index + 1
                      const active = activeSchedule.work_days.includes(dayNumber)
                      return (
                        <span
                          key={dayNumber}
                          className={cx(
                            'flex h-6 w-6 items-center justify-center rounded-md text-[10px] font-semibold',
                            active ? 'bg-accent/15 text-accent' : 'bg-card-alt text-ink-3',
                          )}
                          title={DAY_OPTIONS[index].label}
                        >
                          {label}
                        </span>
                      )
                    })}
                  </div>
                </div>
                <div className="grid grid-cols-2 gap-4">
                  <div>
                    <p className="mono-label">Toleransi</p>
                    <p className="mt-1 text-[13px] font-semibold text-ink">
                      {activeSchedule.late_tolerance_minutes} menit
                    </p>
                  </div>
                  <div>
                    <p className="mono-label">Batas terlambat</p>
                    <p className="mt-1 text-[13px] font-semibold text-ink">
                      {activeSchedule.late_after} {tzLabel(activeSchedule.timezone)}
                    </p>
                  </div>
                </div>
              </div>
            </Card>
          )}

          <Card className="p-6">
            <div className="flex items-start justify-between gap-3">
              <h2 className="text-lg font-semibold text-ink">Jadwal individual</h2>
              <span className="text-xs text-ink-3">{individualItems.length} karyawan</span>
            </div>
            <p className="mt-0.5 text-xs text-ink-2">
              Diatur manajer melalui halaman Jam Kerja Tim. Tidak mengubah default organisasi.
            </p>
            <div className="mt-4 flex flex-col gap-3">
              {individuals.loading && !individuals.data ? (
                <LoadingBlock rows={3} />
              ) : individualItems.length === 0 ? (
                <p className="text-xs text-ink-3">Belum ada jadwal individual.</p>
              ) : (
                individualItems.slice(0, 5).map((item) => (
                  <div key={item.employee.id} className="flex items-center gap-3">
                    <Avatar name={item.employee.name} size="md" />
                    <div className="min-w-0 flex-1">
                      <p className="truncate text-[13px] font-semibold text-ink">{item.employee.name}</p>
                      <p className="truncate text-[11px] text-ink-3">{item.employee.team_name ?? '—'}</p>
                    </div>
                    <div className="text-right">
                      <p className="text-[13px] font-semibold text-ink">
                        {formatShiftRange(item.schedule?.work_start, item.schedule?.work_end)}
                      </p>
                      <p className="text-[11px] text-ink-3">{tzLabel(item.schedule?.timezone ?? headerTz)}</p>
                    </div>
                  </div>
                ))
              )}
            </div>
            <p className="mt-4 text-[11px] leading-relaxed text-ink-3">
              Admin/HR hanya dapat melihat jadwal individual. Perubahan dilakukan oleh manajer tim.
            </p>
          </Card>
        </div>
      </div>
      <p className="mt-4 text-[11px] text-ink-3">
        {tzGmtLabel(headerTz)} • Diperbarui {nowTimeInTz(timezone)} {tzLabel(timezone)}
      </p>
    </>
  )
}

function scheduleDiffText(before: Record<string, unknown> | null, after: Record<string, unknown> | null): string {
  if (!before || !after) return 'Jadwal diperbarui'
  const parts: string[] = []
  const start = before.work_start !== after.work_start
  const end = before.work_end !== after.work_end
  if (start || end) {
    parts.push(`Jam kerja ${String(before.work_start ?? '')}–${String(before.work_end ?? '')} → ${String(after.work_start ?? '')}–${String(after.work_end ?? '')}`)
  }
  if (before.late_tolerance_minutes !== after.late_tolerance_minutes) {
    parts.push(`Toleransi ${String(before.late_tolerance_minutes ?? '0')} → ${String(after.late_tolerance_minutes ?? '0')} menit`)
  }
  if (JSON.stringify(before.work_days) !== JSON.stringify(after.work_days)) {
    const days = Array.isArray(after.work_days) ? workDaysLabel(after.work_days as number[]) : '—'
    parts.push(`Hari kerja ${days}`)
  }
  if (before.timezone !== after.timezone) {
    parts.push(`Zona waktu ${String(before.timezone ?? '')} → ${String(after.timezone ?? '')}`)
  }
  return parts.length > 0 ? parts.join(' • ') : 'Jadwal diperbarui'
}

/* --------------------------------- Manajer --------------------------------- */

function ManagerWorkSchedules() {
  const { profile, timezone } = useAuth()
  const navigate = useNavigate()
  const [search, setSearch] = useState('')
  const [page, setPage] = useState(1)
  const schedules = useAsync(
    (signal) => api.get<IndividualScheduleList>('/work-schedules/individual', undefined, signal),
    [],
  )

  const items = schedules.data?.items ?? []
  const orgSchedule = schedules.data?.organization_schedule ?? null
  const tz = schedules.data?.timezone ?? orgSchedule?.timezone ?? timezone
  const term = search.trim().toLowerCase()
  const filtered = term
    ? items.filter(
        (item) =>
          item.employee.name.toLowerCase().includes(term) ||
          item.employee.email.toLowerCase().includes(term) ||
          (item.employee.position ?? '').toLowerCase().includes(term),
      )
    : items
  const totalPages = Math.max(1, Math.ceil(filtered.length / 10))
  const safePage = Math.min(page, totalPages)
  const pageItems = filtered.slice((safePage - 1) * 10, safePage * 10)
  const teamName = profile?.team?.name ?? 'tim Anda'

  return (
    <>
      <PageHeading
        title="Jam kerja tim"
        subtitle={`Atur jadwal individual anggota tim ${teamName}. Zona waktu mengikuti organisasi.`}
        actions={
          <Badge tone="muted" className="!h-9 !rounded-lg !px-3.5 !font-mono !text-[11px] !tracking-normal">
            {tzGmtLabel(tz)}
          </Badge>
        }
      />

      {schedules.error && (
        <ErrorState className="mb-5" message={errorMessage(schedules.error)} onRetry={schedules.reload} />
      )}

      <div className="flex flex-col gap-5">
        <Card className="flex flex-wrap items-center justify-between gap-4 p-5">
          <div className="flex items-center gap-3.5">
            <span className="flex h-11 w-11 items-center justify-center rounded-xl bg-accent/12 text-accent">
              <Settings2 size={18} />
            </span>
            <div>
              <p className="text-[11px] text-ink-3">Jadwal default organisasi</p>
              <p className="mt-0.5 text-[15px] font-bold text-ink">
                {orgSchedule
                  ? `${formatShiftRange(orgSchedule.work_start, orgSchedule.work_end)} ${tzLabel(tz)} • ${workDaysLabel(orgSchedule.work_days)} • toleransi ${orgSchedule.late_tolerance_minutes} menit`
                  : 'Jadwal organisasi belum dikonfigurasi'}
              </p>
            </div>
          </div>
    
        </Card>

        <Card className="p-6">
          <div className="flex flex-wrap items-start justify-between gap-3">
            <div className="flex flex-wrap items-center gap-2.5">
              <h2 className="text-lg font-semibold text-ink">Jadwal anggota tim</h2>
              <span className="mono-label !rounded-md !bg-card-alt !px-2 !py-1 !tracking-[1.1px]">
                {items.length} Anggota
              </span>
            </div>
            <span className="text-xs text-ink-3">
              Diperbarui {nowTimeInTz(timezone)} {tzLabel(timezone)}
            </span>
          </div>

          <div className="mt-4 flex flex-wrap items-center gap-3">
            <SearchInput
              value={search}
              onChange={(value) => {
                setSearch(value)
                setPage(1)
              }}
              placeholder="Cari nama atau jabatan…"
              className="min-w-[220px] flex-1 sm:max-w-[320px]"
            />
            <span className="inline-flex h-8 items-center gap-2 rounded-lg border border-accent/25 bg-accent/10 px-3 text-xs font-medium text-accent">
              Cakupan: {teamName}
            </span>
          </div>

          {schedules.loading && !schedules.data ? (
            <LoadingBlock className="mt-5" rows={7} />
          ) : pageItems.length === 0 ? (
            <EmptyState
              icon={<Users size={20} />}
              title="Belum ada anggota tim"
              description="Anggota aktif yang dibimbing Anda akan tampil di sini."
            />
          ) : (
            <>
              <TableWrap className="mt-5">
                <thead>
                  <tr>
                    <Th>Anggota</Th>
                    <Th>Jam kerja</Th>
                    <Th>Hari aktif</Th>
                    <Th>Toleransi</Th>
                    <Th>Jenis jadwal</Th>
                    <Th className="text-right">Aksi</Th>
                  </tr>
                </thead>
                <tbody>
                  {pageItems.map((item) => {
                    const effective: ScheduleView | null = item.schedule ?? orgSchedule
                    return (
                      <Tr key={item.employee.id} onClick={() => navigate(`/app/work-schedules/${item.employee.id}`)}>
                        <Td>
                          <div className="flex items-center gap-3">
                            <Avatar name={item.employee.name} size="md" />
                            <div className="min-w-0">
                              <p className="truncate text-[13px] font-semibold text-ink">{item.employee.name}</p>
                              <p className="truncate text-[11px] text-ink-3">{item.employee.position || item.employee.email}</p>
                            </div>
                          </div>
                        </Td>
                        <Td>
                          <p className="text-[13px] font-semibold text-ink">
                            {effective ? formatShiftRange(effective.work_start, effective.work_end) : '—'}
                          </p>
                          <p className="text-[11px] text-ink-3">{tzLabel(tz)}</p>
                        </Td>
                        <Td className="text-[13px] text-ink-2">
                          {effective ? workDaysLabel(effective.work_days) : '—'}
                        </Td>
                        <Td className="text-[13px] text-ink-2">
                          {effective ? `${effective.late_tolerance_minutes} menit` : '—'}
                        </Td>
                        <Td>
                          {item.schedule ? <Badge tone="accent">Khusus</Badge> : <Badge tone="muted">Default</Badge>}
                        </Td>
                        <Td className="text-right">
                          <Link
                            to={`/app/work-schedules/${item.employee.id}`}
                            onClick={(event) => event.stopPropagation()}
                            className="text-xs font-semibold text-accent hover:text-accent-hover"
                          >
                            {item.schedule ? 'Ubah' : 'Atur'}
                          </Link>
                        </Td>
                      </Tr>
                    )
                  })}
                </tbody>
              </TableWrap>
              <Pagination
                page={safePage}
                totalPages={totalPages}
                totalItems={filtered.length}
                perPage={10}
                onPage={setPage}
              />
              {term && (
                <p className="mt-2 flex items-center gap-1.5 text-xs text-ink-3">
                  <Search size={12} /> {filtered.length} anggota cocok dengan pencarian
                </p>
              )}
            </>
          )}
        </Card>
      </div>
      <p className="mt-4 flex flex-wrap items-center gap-2 text-[11px] text-ink-3">
        <Clock size={12} /> Perubahan jadwal individual tidak mengubah jadwal default organisasi dan tidak menghitung
        ulang riwayat absensi lama.
      </p>
    </>
  )
}
