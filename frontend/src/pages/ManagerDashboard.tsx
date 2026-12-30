import { useMemo, useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import {
  ArrowRight,
  CalendarX2,
  ChevronRight,
  Clock,
  Hourglass,
  Timer,
  UserCheck,
  Users,
} from 'lucide-react'
import { api, errorMessage } from '../lib/api'
import { useAuth } from '../lib/auth'
import { useAsync } from '../lib/hooks'
import { formatDateCompact, formatDateLong, formatShiftRange, formatTime, nowTimeInTz, tzGmtLabel, tzLabel } from '../lib/format'
import type {
  CorrectionList,
  DashboardView,
  IndividualScheduleList,
  RecordsList,
} from '../lib/types'
import {
  Avatar,
  Badge,
  Card,
  CorrectionStatusBadge,
  EmptyState,
  ErrorState,
  LoadingBlock,
  PageHeading,
  StatusBadge,
  TableWrap,
  Td,
  Th,
  Tr,
  cx,
} from '../components/ui'
import { DateButton } from '../components/DateButton'
import { useShell } from '../layouts/AppShell'

const PER_PAGE = 6

export function ManagerDashboard() {
  const { profile, timezone } = useAuth()
  const { pendingCount, globalSearch } = useShell()
  const navigate = useNavigate()
  const today = new Date()
  const [date, setDate] = useState(
    new Intl.DateTimeFormat('en-CA', { timeZone: timezone, year: 'numeric', month: '2-digit', day: '2-digit' }).format(
      today,
    ),
  )
  const [page, setPage] = useState(1)

  const dashboard = useAsync(
    (signal) =>
      api.get<DashboardView>('/dashboard', { date, page, per_page: PER_PAGE }, signal),
    [date, page],
  )
  const dayRecords = useAsync(
    (signal) => api.get<RecordsList>('/attendance/records', { from: date, to: date, per_page: 100 }, signal),
    [date],
  )
  const pending = useAsync(
    (signal) => api.get<CorrectionList>('/corrections', { status: 'menunggu', per_page: 5 }, signal),
    [date],
  )
  const schedules = useAsync((signal) => api.get<IndividualScheduleList>('/work-schedules/individual', undefined, signal), [])

  const data = dashboard.data
  const summary = data?.summary
  const teamName = data?.team?.name ?? 'tim'
  const orgSchedule = schedules.data?.organization_schedule ?? null
  const searchTerm = globalSearch.trim().toLowerCase()

  const correctionByAttendance = useMemo(() => {
    const map = new Map<string, { pending: boolean; corrected: boolean }>()
    dayRecords.data?.items.forEach((item) => {
      map.set(item.id, { pending: item.pending_correction, corrected: item.has_correction })
    })
    return map
  }, [dayRecords.data])

  const filteredItems = useMemo(() => {
    const items = data?.items ?? []
    if (!searchTerm) return items
    return items.filter(
      (item) =>
        item.employee.name.toLowerCase().includes(searchTerm) ||
        item.employee.email.toLowerCase().includes(searchTerm) ||
        (item.employee.position ?? '').toLowerCase().includes(searchTerm),
    )
  }, [data?.items, searchTerm])

  const customSchedules = (schedules.data?.items ?? []).filter((item) => item.schedule !== null)
  const total = summary?.total ?? 0
  const pct = total > 0 && summary ? Math.round((summary.sudah_check_in / total) * 100) : 0
  const noRecords = Boolean(data && summary && summary.sudah_check_in === 0 && summary.total > 0)
  const tz = orgSchedule?.timezone ?? timezone

  const changeDate = (value: string) => {
    setDate(value)
    setPage(1)
  }

  return (
    <>
      <PageHeading
        title="Dashboard tim"
        subtitle={`Pantau kehadiran tim ${teamName} hari ini. Data per ${nowTimeInTz(timezone)} ${tzLabel(timezone)}.`}
        actions={
          <div className="flex items-center gap-3">
            <Badge tone="muted" className="!h-11 !rounded-lg !px-3.5 font-mono !text-[11px] !tracking-normal">
              {tzGmtLabel(tz)}
            </Badge>
            <DateButton value={date} onChange={changeDate} max={todayInTzSafe(timezone)} />
          </div>
        }
      />

      {dashboard.error && (
        <ErrorState className="mb-5" message={errorMessage(dashboard.error)} onRetry={dashboard.reload} />
      )}

      <div className="mb-5 grid grid-cols-1 gap-5 sm:grid-cols-2 xl:grid-cols-3">
        <StatBox
          icon={<Users size={18} />}
          tone="accent"
          label="Anggota tim aktif"
          value={summary ? total : '—'}
          hint={`Tim ${teamName}`}
          onClick={() => navigate('/app/people')}
        />
        <StatBox
          icon={<UserCheck size={18} />}
          tone="ok"
          label="Sudah check-in"
          value={summary ? summary.sudah_check_in : '—'}
          hint={`${pct}% dari ${total} anggota`}
          hintTone="ok"
          onClick={() => navigate(`/app/attendance?from=${date}&to=${date}`)}
        />
        <StatBox
          icon={<Timer size={18} />}
          tone="warn"
          label="Terlambat"
          value={summary ? summary.terlambat : '—'}
          hint={orgSchedule ? `Lewat toleransi ${orgSchedule.late_after} ${tzLabel(tz)}` : 'Melewati batas toleransi'}
          hintTone="warn"
          onClick={() => navigate(`/app/attendance?from=${date}&to=${date}&status=terlambat`)}
        />
        <StatBox
          icon={<Hourglass size={18} />}
          tone="muted"
          label="Belum check-in"
          value={summary ? summary.belum_check_in : '—'}
          hint={`Dari ${total} anggota tim`}
          onClick={() => navigate(`/app/attendance?from=${date}&to=${date}`)}
        />
        <div className="xl:col-span-2">
          <StatBox
            icon={<Clock size={18} />}
            tone="accent"
            label="Menunggu Admin/HR"
            value={pendingCount}
            hint="Pengajuan koreksi tim"
            onClick={() => navigate('/app/corrections?status=menunggu')}
            className="h-full"
          />
        </div>
      </div>

      <div className="grid grid-cols-1 gap-5 xl:grid-cols-[minmax(0,1fr)_360px]">
        {noRecords ? (
          <Card className="flex flex-col items-center justify-center gap-2 p-10 text-center">
            <span className="mb-2 flex h-14 w-14 items-center justify-center rounded-2xl bg-icon-box text-ink-2">
              <CalendarX2 size={24} />
            </span>
            <h2 className="text-lg font-semibold text-ink">Belum ada data absensi</h2>
            <p className="max-w-md text-sm text-ink-2">
              Tim {teamName} belum memiliki catatan kehadiran pada {formatDateLong(date)}. Pilih tanggal lain untuk
              melihat data.
            </p>
            <DateButton value={date} onChange={changeDate} max={todayInTzSafe(timezone)} />
            <p className="mt-3 text-xs text-ink-3">
              Ringkasan akan terisi setelah ada catatan absensi pada tanggal tersebut.
            </p>
          </Card>
        ) : (
          <Card className="p-6">
            <div className="flex flex-wrap items-start justify-between gap-3">
              <div>
                <h2 className="text-lg font-semibold text-ink">Absensi tim hari ini</h2>
                <p className="mt-0.5 text-xs text-ink-2">
                  Cuplikan {Math.min(PER_PAGE, filteredItems.length)} dari {data?.pagination.total_items ?? 0} anggota tim
                </p>
              </div>
              <Link
                to={`/app/attendance?from=${date}&to=${date}`}
                className="inline-flex items-center gap-1.5 text-xs font-semibold text-accent transition-colors hover:text-accent-hover"
              >
                Lihat semua <ArrowRight size={14} />
              </Link>
            </div>

            {dashboard.loading && !data ? (
              <LoadingBlock className="mt-4" rows={6} />
            ) : filteredItems.length === 0 ? (
              <EmptyState
                icon={<Users size={20} />}
                title="Tidak ada anggota yang cocok"
                description="Coba ubah kata kunci pencarian atau pilih tanggal lain."
              />
            ) : (
              <>
                <TableWrap className="mt-4">
                  <thead>
                    <tr>
                      <Th>Anggota</Th>
                      <Th>Check-in</Th>
                      <Th>Check-out</Th>
                      <Th>Status</Th>
                      <Th>Koreksi</Th>
                    </tr>
                  </thead>
                  <tbody>
                    {filteredItems.map((item) => {
                      const correction = item.attendance_id ? correctionByAttendance.get(item.attendance_id) : undefined
                      return (
                        <Tr
                          key={item.employee.id}
                          onClick={item.attendance_id ? () => navigate(`/app/attendance/${item.attendance_id}`) : undefined}
                        >
                          <Td>
                            <div className="flex items-center gap-3">
                              <Avatar name={item.employee.name} size="md" />
                              <div className="min-w-0">
                                <p className="truncate text-[13px] font-semibold text-ink">{item.employee.name}</p>
                                <p className="truncate text-[11px] text-ink-3">{item.employee.position || item.employee.email}</p>
                              </div>
                            </div>
                          </Td>
                          <Td className="font-mono text-xs">{item.check_in_at ? formatTime(item.check_in_at, timezone) : '—'}</Td>
                          <Td className="font-mono text-xs">{item.check_out_at ? formatTime(item.check_out_at, timezone) : '—'}</Td>
                          <Td>
                            <StatusBadge status={item.status} />
                          </Td>
                          <Td>
                            {correction?.pending ? (
                              <Badge tone="warn">Menunggu</Badge>
                            ) : correction?.corrected || item.has_correction ? (
                              <Badge tone="ok">Dikoreksi</Badge>
                            ) : (
                              <span className="text-ink-3">—</span>
                            )}
                          </Td>
                        </Tr>
                      )
                    })}
                  </tbody>
                </TableWrap>
                <div className="mt-4 flex flex-wrap items-center justify-between gap-3">
                  <p className="text-xs text-ink-3">
                    Menampilkan {filteredItems.length} dari {data?.pagination.total_items ?? 0} anggota tim • Diperbarui{' '}
                    {nowTimeInTz(timezone)} {tzLabel(timezone)}
                  </p>
                  {(data?.pagination.total_pages ?? 0) > 1 && (
                    <div className="flex items-center gap-2">
                      <button
                        type="button"
                        disabled={!data?.pagination.has_previous}
                        onClick={() => setPage((current) => Math.max(1, current - 1))}
                        className="focus-ring h-8 rounded-lg bg-card-alt px-3 text-xs text-ink-2 disabled:opacity-40"
                      >
                        Sebelumnya
                      </button>
                      <span className="text-xs text-ink-2">
                        {data?.pagination.page} / {data?.pagination.total_pages}
                      </span>
                      <button
                        type="button"
                        disabled={!data?.pagination.has_next}
                        onClick={() => setPage((current) => current + 1)}
                        className="focus-ring h-8 rounded-lg bg-card-alt px-3 text-xs text-ink-2 disabled:opacity-40"
                      >
                        Berikutnya
                      </button>
                    </div>
                  )}
                </div>
              </>
            )}
          </Card>
        )}

        <div className="flex flex-col gap-5">
          <Card className="p-6">
            <div className="flex items-start justify-between gap-3">
              <div className="flex items-center gap-2">
                <h2 className="text-lg font-semibold text-ink">Pengajuan koreksi</h2>
                {pendingCount > 0 && (
                  <span className="flex h-5 min-w-5 items-center justify-center rounded-md bg-accent/12 px-1.5 font-mono text-[10px] font-semibold text-accent">
                    {pendingCount}
                  </span>
                )}
              </div>
              <Link to="/app/corrections" className="text-xs font-semibold text-accent hover:text-accent-hover">
                Lihat semua
              </Link>
            </div>
            <p className="mt-0.5 text-xs text-ink-2">Menunggu keputusan Admin/HR</p>

            <div className="mt-4 flex flex-col gap-1">
              {pending.loading && !pending.data ? (
                <LoadingBlock rows={3} />
              ) : (pending.data?.items.length ?? 0) === 0 ? (
                <EmptyState title="Tidak ada pengajuan menunggu" description="Semua pengajuan tim sudah diputuskan." />
              ) : (
                pending.data?.items.map((item) => (
                  <button
                    key={item.id}
                    type="button"
                    onClick={() => navigate(`/app/corrections/${item.id}`)}
                    className="focus-ring flex w-full items-center gap-3 rounded-xl px-1 py-2.5 text-left transition-colors hover:bg-white/[0.03]"
                  >
                    <Avatar name={item.employee.name} size="md" />
                    <div className="min-w-0 flex-1">
                      <p className="truncate text-[13px] font-semibold text-ink">{item.employee.name}</p>
                      <p className="truncate text-[11px] text-ink-3">
                        {problemLabelShort(item.problem_type)} • {formatDateCompact(item.work_date)}
                      </p>
                    </div>
                    <CorrectionStatusBadge status={item.status} />
                  </button>
                ))
              )}
            </div>
            <p className="mt-3 text-[11px] text-ink-3">Anda dapat mengubah pengajuan selama status Menunggu.</p>
          </Card>

          <Card className="p-6">
            <div className="flex items-start justify-between gap-3">
              <h2 className="text-lg font-semibold text-ink">Jadwal khusus</h2>
              <Link to="/app/work-schedules" className="text-xs font-semibold text-accent hover:text-accent-hover">
                Kelola
              </Link>
            </div>
            <p className="mt-0.5 text-xs text-ink-2">
              {customSchedules.length} anggota memakai jadwal di luar default.
            </p>
            <div className="mt-4 flex flex-col gap-3">
              {customSchedules.slice(0, 3).map((item) => (
                <button
                  key={item.employee.id}
                  type="button"
                  onClick={() => navigate(`/app/work-schedules/${item.employee.id}`)}
                  className="focus-ring flex w-full items-center gap-3 text-left"
                >
                  <Avatar name={item.employee.name} size="md" />
                  <div className="min-w-0 flex-1">
                    <p className="truncate text-[13px] font-semibold text-ink">{item.employee.name}</p>
                    <p className="text-[11px] text-ink-3">Jadwal khusus</p>
                  </div>
                  <div className="text-right">
                    <p className="text-[13px] font-semibold text-ink">
                      {formatShiftRange(item.schedule?.work_start, item.schedule?.work_end)}
                    </p>
                    <p className="text-[11px] text-ink-3">{tzLabel(item.schedule?.timezone ?? tz)}</p>
                  </div>
                </button>
              ))}
            </div>
            <Link
              to="/app/work-schedules"
              className="mt-4 flex items-center justify-between rounded-xl bg-card-alt px-4 py-3 text-[13px] font-semibold text-ink transition-colors hover:bg-[#2b2e36]"
            >
              Buka Jam Kerja Tim <ChevronRight size={15} className="text-accent" />
            </Link>
          </Card>
        </div>
      </div>

      <p className="mt-4 text-[11px] text-ink-3">
        {profile?.name} • {tzGmtLabel(tz)} • {formatDateLong(date)}
      </p>
    </>
  )
}

function problemLabelShort(problem: string): string {
  const labels: Record<string, string> = {
    lupa_check_in: 'Lupa check-in',
    lupa_check_out: 'Lupa check-out',
    waktu_tercatat_keliru: 'Koreksi waktu',
    lainnya: 'Lainnya',
  }
  return labels[problem] ?? problem
}

function todayInTzSafe(tz: string): string {
  return new Intl.DateTimeFormat('en-CA', { timeZone: tz, year: 'numeric', month: '2-digit', day: '2-digit' }).format(
    new Date(),
  )
}

function StatBox({
  icon,
  label,
  value,
  hint,
  tone,
  hintTone,
  onClick,
  className,
}: {
  icon: React.ReactNode
  label: string
  value: React.ReactNode
  hint?: string
  tone: 'accent' | 'ok' | 'warn' | 'muted'
  hintTone?: 'ok' | 'warn'
  onClick?: () => void
  className?: string
}) {
  const tones = {
    accent: 'bg-accent/12 text-accent',
    ok: 'bg-[#10B981]/12 text-ok',
    warn: 'bg-[#F5B731]/12 text-warn',
    muted: 'bg-icon-box text-ink-2',
  }
  return (
    <button
      type="button"
      onClick={onClick}
      className={cx(
        'focus-ring flex w-full items-center gap-4 rounded-2xl bg-card p-5 text-left transition-colors hover:bg-[#202227]',
        className,
      )}
    >
      <span className={cx('flex h-11 w-11 shrink-0 items-center justify-center rounded-xl', tones[tone])}>
        {icon}
      </span>
      <span className="min-w-0 flex-1">
        <span className="block text-[13px] font-medium text-ink-2">{label}</span>
        <span className="mt-0.5 block text-2xl leading-tight font-bold text-ink">{value}</span>
        {hint && (
          <span
            className={cx(
              'mt-1 block text-[11px]',
              hintTone === 'ok' ? 'text-ok' : hintTone === 'warn' ? 'text-warn' : 'text-ink-3',
            )}
          >
            {hint}
          </span>
        )}
      </span>
      <ChevronRight size={16} className="shrink-0 text-ink-3" />
    </button>
  )
}
