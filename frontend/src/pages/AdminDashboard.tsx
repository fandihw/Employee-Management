import { useMemo, useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import {
  ArrowRight,
  CalendarClock,
  ChevronRight,
  ClipboardCheck,
  Hourglass,
  Timer,
  UserCheck,
  Users,
} from 'lucide-react'
import { api, errorMessage } from '../lib/api'
import { useAuth } from '../lib/auth'
import { useAsync } from '../lib/hooks'
import {
  formatDateCompact,
  formatDateMedium,
  formatTime,
  nowTimeInTz,
  problemLabel,
  todayInTz,
  tzLabel,
} from '../lib/format'
import type {
  CorrectionList,
  DashboardView,
  EmployeeList,
  OrganizationSchedule,
  TeamList,
} from '../lib/types'
import {
  Avatar,
  Button,
  Card,
  CorrectionStatusBadge,
  EmptyState,
  ErrorState,
  LoadingBlock,
  PageHeading,
  Pills,
  StatusBadge,
  TableWrap,
  Td,
  Th,
  Tr,
  cx,
} from '../components/ui'
import { DateButton } from '../components/DateButton'
import { useShell } from '../layouts/AppShell'

type StatusFilter = 'semua' | 'sudah_check_in' | 'terlambat' | 'belum_check_in'
const PER_PAGE = 7

export function AdminDashboard() {
  const { profile, timezone } = useAuth()
  const { pendingCount, globalSearch } = useShell()
  const navigate = useNavigate()
  const today = todayInTz(timezone)
  const [date, setDate] = useState(today)
  const [statusFilter, setStatusFilter] = useState<StatusFilter>('semua')
  const [page, setPage] = useState(1)

  const dashboard = useAsync(
    (signal) =>
      api.get<DashboardView>(
        '/dashboard',
        {
          date,
          status: statusFilter === 'semua' ? undefined : statusFilter,
          page,
          per_page: PER_PAGE,
        },
        signal,
      ),
    [date, statusFilter, page],
  )
  const teams = useAsync((signal) => api.get<TeamList>('/teams', { per_page: 100 }, signal), [])
  const inactive = useAsync(
    (signal) => api.get<EmployeeList>('/employees', { status: 'inactive', per_page: 1 }, signal),
    [],
  )
  const schedule = useAsync((signal) => api.get<OrganizationSchedule>('/work-schedules/organization', undefined, signal), [])
  const recent = useAsync((signal) => api.get<CorrectionList>('/corrections', { per_page: 5 }, signal), [])

  const teamMap = useMemo(() => {
    const map = new Map<string, string>()
    teams.data?.items.forEach((team) => map.set(team.id, team.name))
    return map
  }, [teams.data])

  const data = dashboard.data
  const summary = data?.summary
  const lateAfter = schedule.data?.schedule?.late_after
  const searchTerm = globalSearch.trim().toLowerCase()

  const filteredItems = useMemo(() => {
    const items = data?.items ?? []
    if (!searchTerm) return items
    return items.filter(
      (item) =>
        item.employee.name.toLowerCase().includes(searchTerm) ||
        item.employee.email.toLowerCase().includes(searchTerm),
    )
  }, [data?.items, searchTerm])

  const onStatusChange = (value: StatusFilter) => {
    setStatusFilter(value)
    setPage(1)
  }

  const changeDate = (value: string) => {
    setDate(value)
    setPage(1)
  }

  const employeeActive = summary?.total ?? 0
  const percent = employeeActive > 0 && summary ? Math.round((summary.sudah_check_in / employeeActive) * 100) : 0

  return (
    <>
      <PageHeading
        title="Ringkasan kehadiran"
        subtitle={`Pantau kehadiran ${employeeActive} karyawan aktif. Data per ${nowTimeInTz(timezone)} ${tzLabel(timezone)}.`}
        actions={<DateButton value={date} onChange={changeDate} max={today} />}
      />

      {dashboard.error && (
        <ErrorState className="mb-5" message={errorMessage(dashboard.error)} onRetry={dashboard.reload} />
      )}

      <div className="mb-5 grid grid-cols-1 gap-5 sm:grid-cols-2 xl:grid-cols-3">
        <StatCard
          icon={<Users size={18} />}
          tone="accent"
          label="Karyawan aktif"
          value={summary ? employeeActive : '—'}
          hint={`${inactive.data?.pagination.total_items ?? 0} akun nonaktif`}
          onClick={() => navigate('/app/people')}
        />
        <StatCard
          icon={<UserCheck size={18} />}
          tone="ok"
          label="Sudah check-in"
          value={summary ? summary.sudah_check_in : '—'}
          hint={summary ? `${percent}% dari karyawan aktif` : ''}
          hintTone="ok"
          onClick={() => navigate(`/app/attendance?from=${date}&to=${date}&status=sudah_check_in`)}
        />
        <StatCard
          icon={<Timer size={18} />}
          tone="warn"
          label="Terlambat"
          value={summary ? summary.terlambat : '—'}
          hint={lateAfter ? `Lewat toleransi ${lateAfter} ${tzLabel(timezone)}` : 'Melewati batas toleransi'}
          hintTone="warn"
          onClick={() => navigate(`/app/attendance?from=${date}&to=${date}&status=terlambat`)}
        />
        <StatCard
          icon={<Hourglass size={18} />}
          tone="muted"
          label="Belum check-in"
          value={summary ? summary.belum_check_in : '—'}
          hint={`Dari ${employeeActive} karyawan aktif`}
          onClick={() => navigate(`/app/attendance?from=${date}&to=${date}`)}
        />
        <div className="xl:col-span-2">
          <StatCard
            icon={<ClipboardCheck size={18} />}
            tone="accent"
            label="Koreksi menunggu"
            value={pendingCount}
            hint="Menunggu keputusan"
            onClick={() => navigate('/app/corrections?status=menunggu')}
            className="h-full"
          />
        </div>
      </div>

      <div className="grid grid-cols-1 gap-5 xl:grid-cols-[minmax(0,1fr)_360px]">
        <Card className="p-6">
          <div className="flex flex-wrap items-start justify-between gap-3">
            <div>
              <h2 className="text-lg font-semibold text-ink">Absensi hari ini</h2>
              <p className="mt-0.5 text-xs text-ink-2">
                Cuplikan {data ? Math.min(PER_PAGE, dashboard.data?.pagination.total_items ?? 0) : 0} dari{' '}
                {dashboard.data?.pagination.total_items ?? 0} karyawan aktif
              </p>
            </div>
            <Link
              to={`/app/attendance?from=${date}&to=${date}`}
              className="inline-flex items-center gap-1.5 text-xs font-semibold text-accent transition-colors hover:text-accent-hover"
            >
              Buka Data Absensi <ArrowRight size={14} />
            </Link>
          </div>

          <Pills
            className="mt-4"
            value={statusFilter}
            onChange={onStatusChange}
            options={[
              { value: 'semua', label: 'Semua', count: summary?.total },
              { value: 'terlambat', label: 'Terlambat', count: summary?.terlambat },
              { value: 'sudah_check_in', label: 'Sudah check-in', count: summary?.sudah_check_in },
              { value: 'belum_check_in', label: 'Belum check-in', count: summary?.belum_check_in },
            ]}
          />

          {dashboard.loading && !data ? (
            <LoadingBlock className="mt-4" rows={6} />
          ) : filteredItems.length === 0 ? (
            <EmptyState
              icon={<CalendarClock size={20} />}
              title="Belum ada data kehadiran"
              description={
                date !== today
                  ? 'Tidak ada karyawan yang cocok pada tanggal dan filter yang dipilih.'
                  : 'Belum ada catatan absensi yang cocok dengan filter pada tanggal ini.'
              }
            />
          ) : (
            <>
              <TableWrap className="mt-4">
                <thead>
                  <tr>
                    <Th>Karyawan</Th>
                    <Th>Tim</Th>
                    <Th>Check-in</Th>
                    <Th>Check-out</Th>
                    <Th>Status</Th>
                  </tr>
                </thead>
                <tbody>
                  {filteredItems.map((item) => (
                    <Tr
                      key={item.employee.id}
                      onClick={item.attendance_id ? () => navigate(`/app/attendance/${item.attendance_id}`) : undefined}
                    >
                      <Td>
                        <div className="flex items-center gap-3">
                          <Avatar name={item.employee.name} size="md" />
                          <div className="min-w-0">
                            <p className="truncate text-[13px] font-semibold text-ink">{item.employee.name}</p>
                            <p className="truncate text-[11px] text-ink-3">{item.employee.email}</p>
                          </div>
                        </div>
                      </Td>
                      <Td className="text-[13px] text-ink-2">
                        {(item.employee.team_id && teamMap.get(item.employee.team_id)) || '—'}
                      </Td>
                      <Td className="font-mono text-xs">{item.check_in_at ? formatTime(item.check_in_at, timezone) : '—'}</Td>
                      <Td className="font-mono text-xs">{item.check_out_at ? formatTime(item.check_out_at, timezone) : '—'}</Td>
                      <Td>
                        <StatusBadge status={item.status} />
                      </Td>
                    </Tr>
                  ))}
                </tbody>
              </TableWrap>
              <div className="mt-4 flex flex-wrap items-center justify-between gap-3">
                <p className="text-xs text-ink-3">
                  Menampilkan {filteredItems.length} dari {dashboard.data?.pagination.total_items ?? 0} karyawan
                </p>
                {(dashboard.data?.pagination.total_pages ?? 0) > 1 && (
                  <div className="flex items-center gap-1.5">
                    <Button
                      size="sm"
                      variant="secondary"
                      disabled={!dashboard.data?.pagination.has_previous}
                      onClick={() => setPage((current) => Math.max(1, current - 1))}
                    >
                      Sebelumnya
                    </Button>
                    <span className="px-2 text-xs text-ink-2">
                      {dashboard.data?.pagination.page} / {dashboard.data?.pagination.total_pages}
                    </span>
                    <Button
                      size="sm"
                      variant="secondary"
                      disabled={!dashboard.data?.pagination.has_next}
                      onClick={() => setPage((current) => current + 1)}
                    >
                      Berikutnya
                    </Button>
                  </div>
                )}
              </div>
            </>
          )}
        </Card>

        <Card className="flex flex-col p-6">
          <div className="flex items-start justify-between gap-3">
            <div className="flex items-center gap-2">
              <h2 className="text-lg font-semibold text-ink">Pengajuan koreksi</h2>
              {pendingCount > 0 && (
                <span className="flex h-5 min-w-5 items-center justify-center rounded-md bg-accent/12 px-1.5 font-mono text-[10px] font-semibold text-accent">
                  {pendingCount}
                </span>
              )}
            </div>
            <Link
              to="/app/corrections"
              className="text-xs font-semibold text-accent transition-colors hover:text-accent-hover"
            >
              Lihat semua
            </Link>
          </div>
          <p className="mt-0.5 text-xs text-ink-2">{pendingCount} menunggu keputusan</p>

          <div className="mt-4 flex flex-1 flex-col gap-2">
            {recent.loading && !recent.data ? (
              <LoadingBlock rows={5} />
            ) : recent.error ? (
              <ErrorState message={errorMessage(recent.error)} onRetry={recent.reload} />
            ) : (recent.data?.items.length ?? 0) === 0 ? (
              <EmptyState title="Belum ada pengajuan" description="Pengajuan koreksi karyawan akan tampil di sini." />
            ) : (
              recent.data?.items.map((item) => (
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
                      {problemLabel(item.problem_type)} • {formatDateCompact(item.work_date)}
                    </p>
                  </div>
                  <CorrectionStatusBadge status={item.status} />
                </button>
              ))
            )}
          </div>

          <Link
            to="/app/corrections?status=menunggu"
            className="mt-4 flex items-center gap-3 rounded-xl bg-card-alt px-4 py-3 transition-colors hover:bg-[#2b2e36]"
          >
            <span className="flex h-9 w-9 items-center justify-center rounded-lg bg-accent/12 text-accent">
              <ClipboardCheck size={17} />
            </span>
            <span className="min-w-0 flex-1">
              <span className="block text-[13px] font-semibold text-ink">
                Tindak lanjuti {pendingCount} pengajuan
              </span>
              <span className="block text-[11px] text-ink-3">Tinjau sebelum 17.00 {tzLabel(timezone)}</span>
            </span>
            <ChevronRight size={15} className="text-accent" />
          </Link>
        </Card>
      </div>

      <p className="mt-4 text-[11px] text-ink-3">
        {profile?.name} • {formatDateMedium(date)} • Data diperbarui {nowTimeInTz(timezone)} {tzLabel(timezone)}
      </p>
    </>
  )
}

function StatCard({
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
