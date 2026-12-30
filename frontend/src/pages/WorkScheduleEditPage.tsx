import { useEffect, useState, type FormEvent } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { ArrowLeft, Clock, Info, RotateCcw, UserRound } from 'lucide-react'
import { api, ApiError, errorMessage } from '../lib/api'
import { useAuth } from '../lib/auth'
import { useAsync } from '../lib/hooks'
import {
  durationFromHHMM,
  formatDayDateTime,
  formatShiftRange,
  workDaysLabel,
  tzGmtLabel,
  tzLabel,
} from '../lib/format'
import type { IndividualScheduleView } from '../lib/types'
import {
  Avatar,
  Badge,
  Breadcrumb,
  Button,
  Card,
  ErrorState,
  Field,
  InfoNote,
  Input,
  LoadingBlock,
  Modal,
  PageHeading,
  useToast,
  cx,
} from '../components/ui'

const DAY_OPTIONS: Array<{ value: number; label: string }> = [
  { value: 1, label: 'Senin' },
  { value: 2, label: 'Selasa' },
  { value: 3, label: 'Rabu' },
  { value: 4, label: 'Kamis' },
  { value: 5, label: 'Jumat' },
  { value: 6, label: 'Sabtu' },
  { value: 7, label: 'Minggu' },
]

export function WorkScheduleEditPage() {
  const { employeeId } = useParams<{ employeeId: string }>()
  const navigate = useNavigate()
  const { profile, timezone } = useAuth()
  const { show } = useToast()

  const detail = useAsync(
    (signal) => api.get<IndividualScheduleView>(`/work-schedules/individual/${employeeId}`, undefined, signal),
    [employeeId],
  )

  const [workStart, setWorkStart] = useState('08:00')
  const [workEnd, setWorkEnd] = useState('17:00')
  const [tolerance, setTolerance] = useState('15')
  const [workDays, setWorkDays] = useState<number[]>([1, 2, 3, 4, 5])
  const [initialized, setInitialized] = useState(false)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [fields, setFields] = useState<Record<string, string>>({})
  const [deactivateOpen, setDeactivateOpen] = useState(false)
  const [deactivating, setDeactivating] = useState(false)
  const [deactivateError, setDeactivateError] = useState<string | null>(null)

  useEffect(() => {
    if (!detail.data || initialized) return
    const source = detail.data.schedule ?? detail.data.organization_schedule
    if (source) {
      setWorkStart(source.work_start)
      setWorkEnd(source.work_end)
      setTolerance(String(source.late_tolerance_minutes))
      setWorkDays([...source.work_days].sort((a, b) => a - b))
    }
    setInitialized(true)
  }, [detail.data, initialized])

  if (detail.error) {
    return (
      <>
        <Breadcrumb items={[{ label: 'Jam Kerja Tim', to: '/app/work-schedules' }, { label: 'Atur Jam Kerja' }]} />
        <ErrorState message={errorMessage(detail.error)} onRetry={detail.reload} />
        <Button className="mt-4" variant="secondary" icon={<ArrowLeft size={15} />} onClick={() => navigate('/app/work-schedules')}>
          Kembali ke Jam Kerja Tim
        </Button>
      </>
    )
  }

  if ((detail.loading && !detail.data) || !detail.data) {
    return <LoadingBlock rows={10} />
  }

  const data = detail.data
  const org = data.organization_schedule
  const existing = data.schedule
  const tz = org?.timezone ?? timezone
  const toleranceNumber = Number(tolerance)
  const validTolerance = Number.isInteger(toleranceNumber) && toleranceNumber >= 0 && toleranceNumber <= 240
  const duration = workStart && workEnd && workStart !== workEnd ? durationFromHHMM(workStart, workEnd) : null
  const inactiveDays = DAY_OPTIONS.filter((day) => !workDays.includes(day.value)).map((day) => day.label)

  const toggleDay = (day: number) => {
    setWorkDays((current) =>
      current.includes(day) ? current.filter((value) => value !== day) : [...current, day].sort((a, b) => a - b),
    )
  }

  const resetForm = () => {
    const source = existing ?? org
    if (!source) return
    setWorkStart(source.work_start)
    setWorkEnd(source.work_end)
    setTolerance(String(source.late_tolerance_minutes))
    setWorkDays([...source.work_days].sort((a, b) => a - b))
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
    setFields(next)
    setError(null)
    if (Object.keys(next).length > 0) return

    setSaving(true)
    try {
      const updated = await api.put<IndividualScheduleView>(`/work-schedules/individual/${employeeId}`, {
        work_start: workStart,
        work_end: workEnd,
        late_tolerance_minutes: toleranceNumber,
        work_days: workDays,
      })
      detail.setData(updated)
      show(`Jadwal khusus untuk ${updated.employee.name} berhasil disimpan.`)
    } catch (err) {
      if (err instanceof ApiError && err.fields) setFields(err.fields)
      setError(errorMessage(err))
    } finally {
      setSaving(false)
    }
  }

  const deactivate = async () => {
    setDeactivating(true)
    setDeactivateError(null)
    try {
      const updated = await api.delete<IndividualScheduleView>(`/work-schedules/individual/${employeeId}`)
      detail.setData(updated)
      setDeactivateOpen(false)
      show(`${updated.employee.name} kembali memakai jadwal default organisasi.`)
    } catch (err) {
      setDeactivateError(errorMessage(err))
    } finally {
      setDeactivating(false)
    }
  }

  return (
    <>
      <Breadcrumb items={[{ label: 'Jam Kerja Tim', to: '/app/work-schedules' }, { label: 'Atur Jam Kerja' }]} />
      <PageHeading
        title="Ubah jadwal anggota"
        subtitle={`Atur jadwal khusus untuk ${data.employee.name}. Perubahan berlaku untuk absensi berikutnya.`}
        actions={
          <Link to="/app/work-schedules">
            <Button variant="secondary" icon={<ArrowLeft size={15} />}>
              Kembali
            </Button>
          </Link>
        }
      />

      <div className="grid grid-cols-1 gap-5 xl:grid-cols-[minmax(0,1fr)_340px]">
        <Card className="p-6">
          {detail.loading && !detail.data ? (
            <LoadingBlock rows={8} />
          ) : (
            <form onSubmit={onSubmit} noValidate className="flex flex-col gap-5">
              <div className="flex flex-wrap items-start justify-between gap-3">
                <div>
                  <h2 className="text-lg font-semibold text-ink">Jadwal khusus</h2>
                  <p className="mt-0.5 text-xs text-ink-2">
                    Ubah jam kerja, hari aktif, dan toleransi untuk {data.employee.name}.
                  </p>
                </div>
                <Badge tone={existing ? 'accent' : 'muted'}>{existing ? 'Khusus' : 'Default'}</Badge>
              </div>

              {error && <InfoNote tone="warn">{error}</InfoNote>}

              <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl bg-card-alt px-4 py-3">
                <div className="flex min-w-0 items-center gap-3">
                  <Avatar name={data.employee.name} size="md" />
                  <div className="min-w-0">
                    <p className="mono-label">Anggota &amp; zona waktu</p>
                    <p className="truncate text-[13px] font-semibold text-ink">
                      {data.employee.name} <span className="font-normal text-ink-3">• {data.employee.email}</span>
                    </p>
                  </div>
                </div>
                <div className="flex items-center gap-2">
                  <span className="text-[11px] text-ink-3">Zona waktu terkunci</span>
                  <Badge tone="muted" className="!font-mono !tracking-normal">
                    {tzGmtLabel(tz)}
                  </Badge>
                </div>
              </div>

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

              <div className="border-t border-line pt-4">
                <p className="mono-label mb-3">Toleransi keterlambatan</p>
                <div className="max-w-[240px]">
                  <Field error={fields.late_tolerance_minutes} hint="Kebijakan organisasi mengizinkan toleransi khusus per anggota.">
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
              </div>

              <InfoNote icon={<Info size={15} />} tone="neutral">
                <span className="font-semibold text-ink">Berlaku untuk absensi berikutnya.</span> Riwayat absensi lama
                tidak dihitung ulang. Perubahan dicatat dengan pelaku dan waktu.
              </InfoNote>

              <div className="flex flex-wrap items-center justify-between gap-3 border-t border-line pt-4">
                <p className="flex items-center gap-1.5 text-xs text-ink-3">
                  <UserRound size={13} /> Pelaku: {profile?.name} • {formatDayDateTime(new Date().toISOString(), tz)}
                </p>
                <div className="flex items-center gap-3">
                  <Button variant="secondary" onClick={() => navigate('/app/work-schedules')}>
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
            <div className="flex items-center justify-between gap-3">
              <h2 className="text-lg font-semibold text-ink">Status jadwal</h2>
              <Badge tone={existing ? 'accent' : 'muted'}>{existing ? 'Khusus' : 'Default'}</Badge>
            </div>
            {existing ? (
              <>
                <p className="mt-3 text-xs leading-relaxed text-ink-2">
                  Gunakan jadwal khusus. Nonaktifkan untuk mengembalikan anggota ke jadwal default organisasi.
                </p>
                <p className="mt-3 text-[11px] text-ink-3">
                  Berlaku sejak {existing.effective_from}
                  {existing.updated_by ? ` • diperbarui ${existing.updated_by.name}` : ''}
                </p>
                <Button
                  variant="secondary"
                  className="mt-4"
                  full
                  icon={<RotateCcw size={14} />}
                  onClick={() => {
                    setDeactivateError(null)
                    setDeactivateOpen(true)
                  }}
                >
                  Nonaktifkan jadwal khusus
                </Button>
              </>
            ) : (
              <p className="mt-3 text-xs leading-relaxed text-ink-2">
                Anggota ini saat ini memakai jadwal default organisasi. Simpan perubahan untuk membuat jadwal khusus
                bagi {data.employee.name}.
              </p>
            )}
            {!existing && (
              <Button variant="secondary" className="mt-4" full onClick={resetForm}>
                Isi dari jadwal organisasi
              </Button>
            )}
          </Card>

          {org && (
            <Card className="p-6">
              <div className="flex items-center gap-3">
                <span className="flex h-10 w-10 items-center justify-center rounded-xl bg-icon-box text-ink-2">
                  <Clock size={17} />
                </span>
                <div>
                  <p className="mono-label">Jadwal default organisasi</p>
                  <p className="mt-0.5 text-[13px] font-semibold text-ink">
                    {formatShiftRange(org.work_start, org.work_end)} {tzLabel(tz)}
                  </p>
                </div>
              </div>
              <p className="mt-3 text-xs text-ink-2">
                {workDaysLabel(org.work_days)} • toleransi {org.late_tolerance_minutes} menit
              </p>
              <p className="mt-2 text-[11px] leading-relaxed text-ink-3">
                Zona waktu {tzGmtLabel(tz)} mengikuti organisasi. Hanya Admin/HR yang dapat mengubah jadwal default.
              </p>
            </Card>
          )}
        </div>
      </div>

      <Modal
        open={deactivateOpen}
        onClose={() => setDeactivateOpen(false)}
        title="Nonaktifkan jadwal khusus"
        subtitle={`${data.employee.name} • ${data.employee.email}`}
        icon={<RotateCcw size={17} />}
        width="sm"
        footer={
          <>
            <Button variant="secondary" onClick={() => setDeactivateOpen(false)}>
              Batal
            </Button>
            <Button variant="danger" loading={deactivating} onClick={deactivate}>
              Nonaktifkan
            </Button>
          </>
        }
      >
        <p className="text-sm leading-relaxed text-ink-2">
          {data.employee.name} akan kembali memakai jadwal default organisasi. Perubahan ini tercatat di audit jadwal
          dan tidak menghitung ulang absensi yang sudah tercatat.
        </p>
        {deactivateError && <InfoNote tone="warn" className="mt-4">{deactivateError}</InfoNote>}
      </Modal>
    </>
  )
}
