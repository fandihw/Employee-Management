import { useEffect, useMemo, useState } from 'react'
import { useNavigate, useSearchParams } from 'react-router-dom'
import { CalendarClock, Fingerprint, X } from 'lucide-react'
import { api, errorMessage } from '../lib/api'
import { useAuth } from '../lib/auth'
import { useAsync, useDebounced } from '../lib/hooks'
import {
  currentMonthInTz,
  formatDateLong,
  formatDateShort,
  formatTime,
  monthBounds,
  nowTimeInTz,
  todayInTz,
  tzLabel,
  tzGmtLabel,
} from '../lib/format'
import type { HistoryView, RecordsList, TeamList } from '../lib/types'
import {
  Avatar,
  Badge,
  Card,
  DateRangeInputs,
  EmptyState,
  ErrorState,
  InfoNote,
  LoadingBlock,
  PageHeading,
  Pagination,
  Pills,
  SearchInput,
  Select,
  StatusBadge,
  TableWrap,
  Td,
  Th,
  Tr,
  cx,
} from '../components/ui'
import { useShell } from '../layouts/AppShell'

export function AttendanceIndexPage() {
  const { profile } = useAuth()
  if (profile?.role === 'karyawan') return <PersonalHistory />
  return <StaffAttendance />
}

function dateRangeLabel(from: string, to: string): string {
  const fromDate = new Date(`${from}T00:00:00Z`)
  const toDate = new Date(`${to}T00:00:00Z`)
  const monthShort = ['Jan', 'Feb', 'Mar', 'Apr', 'Mei', 'Jun', 'Jul', 'Agu', 'Sep', 'Okt', 'Nov', 'Des']
  const f = `${fromDate.getUTCDate()} ${monthShort[fromDate.getUTCMonth()]}`
  const t = `${toDate.getUTCDate()} ${monthShort[toDate.getUTCMonth()]} ${toDate.getUTCFullYear()}`
  if (from === to) return `${f} ${toDate.getUTCFullYear()}`
  return `${f} – ${t}`
}

/* ----------------------------- Admin / Manajer ----------------------------- */

function StaffAttendance() {
  const { profile, timezone } = useAuth()
  const { globalSearch } = useShell()
  const navigate = useNavigate()
  const [searchParams, setSearchParams] = useSearchParams()
  const isAdmin = profile?.role === 'admin_hr'

  const today = todayInTz(timezone)
  const defaultFrom = `${currentMonthInTz(timezone)}-01`
  const from = searchParams.get('from') || defaultFrom
  const to = searchParams.get('to') || today
  const status = searchParams.get('status') ?? ''
  const corrected = searchParams.get('corrected') === '1'
  const teamId = searchParams.get('team') ?? ''
  const employeeId = searchParams.get('employee_id') ?? ''
  const page = Math.max(1, Number(searchParams.get('page') ?? '1') || 1)
  const urlSearch = searchParams.get('search') ?? ''
  const [searchInput, setSearchInput] = useState(urlSearch)
  const debouncedSearch = useDebounced(searchInput, 350)

  const updateParams = (patch: Record<string, string | null>, resetPage = true) => {
    const next = new URLSearchParams(searchParams)
    for (const [key, value] of Object.entries(patch)) {
      if (value === null || value === '') next.delete(key)
      else next.set(key, value)
    }
    if (resetPage) next.delete('page')
    setSearchParams(next, { replace: true })
  }

  useEffect(() => {
    if (debouncedSearch === urlSearch) return
    updateParams({ search: debouncedSearch || null })
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [debouncedSearch])

  const effectiveSearch = (debouncedSearch || globalSearch).trim()

  const records = useAsync(
    (signal) =>
      api.get<RecordsList>(
        '/attendance/records',
        {
          search: effectiveSearch || undefined,
          employee_id: employeeId || undefined,
          from,
          to,
          status: corrected ? undefined : status || undefined,
          corrected: corrected ? true : undefined,
          team_id: isAdmin && teamId ? teamId : undefined,
          page,
          per_page: 10,
        },
        signal,
      ),
    [effectiveSearch, employeeId, from, to, status, corrected, teamId, page, isAdmin],
  )
  const teams = useAsync(
    (signal) => (isAdmin ? api.get<TeamList>('/teams', { per_page: 100 }, signal) : Promise.resolve(null)),
    [isAdmin],
  )

  const teamMap = useMemo(() => {
    const map = new Map<string, string>()
    teams.data?.items.forEach((team) => map.set(team.id, team.name))
    return map
  }, [teams.data])

  const pillValue = corrected ? 'dikoreksi' : status || 'semua'
  const onPill = (value: string) => {
    if (value === 'dikoreksi') updateParams({ status: null, corrected: '1' })
    else updateParams({ corrected: null, status: value === 'semua' ? null : value })
  }

  const rangeLabel = dateRangeLabel(from, to)
  const managerTeam = profile?.team?.name ?? 'tim Anda'

  return (
    <>
      <PageHeading
        title={isAdmin ? 'Data absensi' : 'Absensi tim'}
        subtitle={
          isAdmin
            ? 'Pantau kehadiran seluruh organisasi dan telusuri catatan yang perlu ditindaklanjuti.'
            : `Catatan kehadiran anggota tim ${managerTeam}. ${rangeLabel}.`
        }
        actions={
          <Badge tone="muted" className="!h-9 !rounded-lg !px-3.5 !text-[11px]">
            Data per {nowTimeInTz(timezone)} {tzLabel(timezone)}
          </Badge>
        }
      />

      <Card className="p-6">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div className="flex flex-wrap items-center gap-2.5">
            <h2 className="text-lg font-semibold text-ink">{isAdmin ? 'Semua catatan' : 'Catatan absensi'}</h2>
            <span className="mono-label !rounded-md !bg-card-alt !px-2 !py-1 !tracking-[1.1px]">
              {records.data?.pagination.total_items ?? 0} Catatan
            </span>
          </div>
          <span className="text-xs text-ink-3">
            Diperbarui {nowTimeInTz(timezone)} {tzLabel(timezone)}
          </span>
        </div>

        <div className="mt-4 flex flex-wrap items-center gap-3">
          <SearchInput
            value={searchInput}
            onChange={setSearchInput}
            placeholder={isAdmin ? 'Cari nama atau email…' : 'Cari anggota tim…'}
            className="min-w-[200px] flex-1 sm:max-w-[280px]"
          />
          <DateRangeInputs
            from={from}
            to={to}
            onChange={(range) => updateParams({ from: range.from || null, to: range.to || null })}
          />
          {isAdmin && (
            <Select
              value={teamId}
              onChange={(event) => updateParams({ team: event.target.value || null })}
              className="w-[150px]"
              aria-label="Filter tim"
            >
              <option value="">Semua tim</option>
              {teams.data?.items.map((team) => (
                <option key={team.id} value={team.id}>
                  {team.name}
                </option>
              ))}
            </Select>
          )}
          <Select
            value={status}
            onChange={(event) => updateParams({ status: event.target.value || null, corrected: null })}
            className="w-[160px]"
            aria-label="Filter status"
          >
            <option value="">Semua status</option>
            <option value="sudah_check_in">Sudah check-in</option>
            <option value="terlambat">Terlambat</option>
          </Select>
        </div>

        <div className="mt-4 flex flex-wrap items-center gap-3">
          <span className="text-[11px] text-ink-3">Tampilan cepat</span>
          <Pills
            value={pillValue}
            onChange={onPill}
            options={[
              { value: 'semua', label: 'Semua' },
              { value: 'sudah_check_in', label: 'Sudah check-in' },
              { value: 'terlambat', label: 'Terlambat' },
              { value: 'dikoreksi', label: 'Dikoreksi' },
            ]}
          />
          {employeeId && (
            <button
              type="button"
              onClick={() => updateParams({ employee_id: null })}
              className="focus-ring inline-flex h-7 items-center gap-1.5 rounded-md bg-accent/12 px-2.5 text-[11px] font-medium text-accent transition-colors hover:bg-accent/20"
            >
              Filter karyawan aktif <X size={12} />
            </button>
          )}
        </div>

        {records.error ? (
          <ErrorState className="mt-5" message={errorMessage(records.error)} onRetry={records.reload} />
        ) : records.loading && !records.data ? (
          <LoadingBlock className="mt-5" rows={7} />
        ) : (records.data?.items.length ?? 0) === 0 ? (
          <EmptyState
            icon={<Fingerprint size={20} />}
            title="Tidak ada catatan absensi"
            description="Belum ada catatan yang cocok dengan rentang tanggal dan filter yang dipilih."
          />
        ) : (
          <>
            <TableWrap className="mt-5">
              <thead>
                <tr>
                  <Th>Tanggal</Th>
                  <Th>{isAdmin ? 'Karyawan' : 'Anggota'}</Th>
                  {isAdmin && <Th>Tim</Th>}
                  <Th>Check-in</Th>
                  <Th>Check-out</Th>
                  <Th>Status</Th>
                  <Th>Koreksi</Th>
                </tr>
              </thead>
              <tbody>
                {records.data?.items.map((item) => (
                  <Tr key={item.id} onClick={() => navigate(`/app/attendance/${item.id}`)}>
                    <Td className="text-[13px] whitespace-nowrap">{formatDateShort(item.work_date)}</Td>
                    <Td>
                      <div className="flex items-center gap-3">
                        <Avatar name={item.employee.name} size="md" />
                        <div className="min-w-0">
                          <p className="truncate text-[13px] font-semibold text-ink">{item.employee.name}</p>
                          <p className="truncate text-[11px] text-ink-3">{item.employee.email}</p>
                        </div>
                      </div>
                    </Td>
                    {isAdmin && (
                      <Td className="text-[13px] text-ink-2">
                        {item.employee.team_name || (item.employee.team_id ? teamMap.get(item.employee.team_id) : null) || '—'}
                      </Td>
                    )}
                    <Td className="font-mono text-xs">{formatTime(item.check_in_at, timezone)}</Td>
                    <Td className="font-mono text-xs">{item.check_out_at ? formatTime(item.check_out_at, timezone) : '—'}</Td>
                    <Td>
                      <StatusBadge status={item.status} />
                    </Td>
                    <Td>
                      {item.pending_correction ? (
                        <Badge tone="warn">Diajukan</Badge>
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
            <Pagination
              page={records.data?.pagination.page ?? 1}
              totalPages={records.data?.pagination.total_pages ?? 0}
              totalItems={records.data?.pagination.total_items ?? 0}
              perPage={10}
              onPage={(nextPage) => updateParams({ page: nextPage > 1 ? String(nextPage) : null }, false)}
            />
          </>
        )}
      </Card>
    </>
  )
}

/* -------------------------------- Karyawan --------------------------------- */

export function PersonalHistory() {
  const { profile, timezone } = useAuth()
  const navigate = useNavigate()
  const [searchParams, setSearchParams] = useSearchParams()

  const monthParam = searchParams.get('month')
  const fromParam = searchParams.get('from') ?? ''
  const toParam = searchParams.get('to') ?? ''
  const mode = monthParam || (!fromParam && !toParam) ? 'month' : 'range'
  const month = monthParam || currentMonthInTz(timezone)
  const status = searchParams.get('status') ?? ''
  const page = Math.max(1, Number(searchParams.get('page') ?? '1') || 1)

  const updateParams = (patch: Record<string, string | null>, resetPage = true) => {
    const next = new URLSearchParams(searchParams)
    for (const [key, value] of Object.entries(patch)) {
      if (value === null || value === '') next.delete(key)
      else next.set(key, value)
    }
    if (resetPage) next.delete('page')
    setSearchParams(next, { replace: true })
  }

  const bounds = month ? monthBounds(month) : { from: fromParam, to: toParam }

  const history = useAsync(
    (signal) =>
      api.get<HistoryView>(
        '/attendance/history',
        {
          month: mode === 'month' ? month : undefined,
          from: mode === 'range' ? fromParam || undefined : undefined,
          to: mode === 'range' ? toParam || undefined : undefined,
          status: status || undefined,
          page,
          per_page: 10,
        },
        signal,
      ),
    [mode, month, fromParam, toParam, status, page],
  )

  const rangeText = mode === 'month' ? monthLabel(month) : `${dateRangeLabel(bounds.from, bounds.to)}`
  const monthShort = ['Jan', 'Feb', 'Mar', 'Apr', 'Mei', 'Jun', 'Jul', 'Agu', 'Sep', 'Okt', 'Nov', 'Des']

  return (
    <>
      <PageHeading
        title="Riwayat absensi"
        subtitle={`Catatan kehadiran pribadi Anda. ${rangeText}.`}
      />

      <Card className="p-6">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div className="flex flex-wrap items-center gap-2.5">
            <h2 className="text-lg font-semibold text-ink">Catatan absensi</h2>
            <span className="mono-label !rounded-md !bg-card-alt !px-2 !py-1 !tracking-[1.1px]">
              {history.data?.pagination.total_items ?? 0} Catatan
            </span>
          </div>
          <span className="text-xs text-ink-3">
            Diperbarui {nowTimeInTz(timezone)} {tzLabel(timezone)}
          </span>
        </div>

        <div className="mt-4 flex flex-wrap items-center gap-2">
          <span className="mono-label mr-1">Periode</span>
          <button
            type="button"
            onClick={() => updateParams({ month: null, from: null, to: null })}
            className={cx(
              'focus-ring h-8 rounded-lg border px-3 text-xs font-medium transition-colors',
              mode === 'month'
                ? 'border-accent/25 bg-accent/12 text-accent'
                : 'border-transparent bg-card-alt text-ink-2 hover:text-ink',
            )}
          >
            Bulan
          </button>
          <button
            type="button"
            onClick={() => {
              if (!fromParam && !toParam) {
                updateParams({ month: null, from: bounds.from, to: bounds.to })
              }
            }}
            className={cx(
              'focus-ring h-8 rounded-lg border px-3 text-xs font-medium transition-colors',
              mode === 'range'
                ? 'border-accent/25 bg-accent/12 text-accent'
                : 'border-transparent bg-card-alt text-ink-2 hover:text-ink',
            )}
          >
            Rentang tanggal
          </button>

          {mode === 'month' ? (
            <input
              type="month"
              value={month}
              onChange={(event) => updateParams({ month: event.target.value || null, from: null, to: null })}
              className="focus-ring h-9 rounded-lg border border-line bg-card-alt px-3 text-xs text-ink focus:border-accent"
              aria-label="Pilih bulan"
            />
          ) : (
            <DateRangeInputs
              from={fromParam || bounds.from}
              to={toParam || bounds.to}
              onChange={(range) => updateParams({ month: null, from: range.from || null, to: range.to || null })}
            />
          )}
          <span className="ml-auto text-xs text-ink-3">{rangeText}</span>
        </div>

        <div className="mt-4 flex flex-wrap items-center gap-3">
          <span className="text-[11px] text-ink-3">Tampilan cepat</span>
          <Pills
            value={status || 'semua'}
            onChange={(value) => updateParams({ status: value === 'semua' ? null : value })}
            options={[
              { value: 'semua', label: 'Semua' },
              { value: 'terlambat', label: 'Terlambat' },
              { value: 'sudah_check_in', label: 'Sudah check-in' },
            ]}
          />
        </div>

        {history.error ? (
          <ErrorState className="mt-5" message={errorMessage(history.error)} onRetry={history.reload} />
        ) : history.loading && !history.data ? (
          <LoadingBlock className="mt-5" rows={7} />
        ) : (history.data?.items.length ?? 0) === 0 ? (
          <EmptyState
            icon={<CalendarClock size={20} />}
            title="Belum ada catatan absensi"
            description="Tidak ada catatan kehadiran pada periode dan filter yang dipilih."
          />
        ) : (
          <>
            <TableWrap className="mt-5">
              <thead>
                <tr>
                  <Th>Tanggal kerja</Th>
                  <Th>Status</Th>
                  <Th>Masuk</Th>
                  <Th>Keluar</Th>
                  <Th>Koreksi</Th>
                </tr>
              </thead>
              <tbody>
                {history.data?.items.map((item) => (
                  <Tr key={item.id} onClick={() => navigate(`/app/attendance/${item.id}`)}>
                    <Td className="text-[13px]">{formatDateLong(item.work_date)}</Td>
                    <Td>
                      <StatusBadge status={item.status} />
                    </Td>
                    <Td className="font-mono text-xs">{formatTime(item.check_in_at, timezone)}</Td>
                    <Td className="font-mono text-xs">{item.check_out_at ? formatTime(item.check_out_at, timezone) : '—'}</Td>
                    <Td>
                      {item.has_correction ? <Badge tone="ok">Dikoreksi</Badge> : <span className="text-ink-3">—</span>}
                    </Td>
                  </Tr>
                ))}
              </tbody>
            </TableWrap>
            {mode === 'range' && !fromParam && !toParam && (
              <InfoNote className="mt-4">Pilih tanggal mulai dan akhir untuk menerapkan rentang.</InfoNote>
            )}
            <div className="mt-4 flex flex-wrap items-center justify-between gap-3">
              <p className="text-xs text-ink-3">
                Menampilkan {history.data?.pagination.total_items ?? 0} catatan • {rangeText}
              </p>
              <p className="text-xs text-ink-3">Data milik {profile?.name}</p>
            </div>
            <Pagination
              page={history.data?.pagination.page ?? 1}
              totalPages={history.data?.pagination.total_pages ?? 0}
              totalItems={history.data?.pagination.total_items ?? 0}
              perPage={10}
              onPage={(nextPage) => updateParams({ page: nextPage > 1 ? String(nextPage) : null }, false)}
            />
          </>
        )}
      </Card>
      <div className="mt-4 flex flex-wrap items-center gap-2 text-[11px] text-ink-3">
        <span>{tzGmtLabel(timezone)}</span>
        <span>•</span>
        <span>
          Data diperbarui {monthShort[new Date().getMonth()]} {new Date().getFullYear()}
        </span>
      </div>
    </>
  )
}

function monthLabel(month: string): string {
  const [year, mon] = month.split('-').map(Number)
  const names = [
    'Januari',
    'Februari',
    'Maret',
    'April',
    'Mei',
    'Juni',
    'Juli',
    'Agustus',
    'September',
    'Oktober',
    'November',
    'Desember',
  ]
  return `${names[(mon || 1) - 1]} ${year}`
}
