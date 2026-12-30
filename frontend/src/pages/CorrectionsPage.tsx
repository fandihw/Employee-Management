import { useEffect, useMemo, useState } from 'react'
import { Link, useNavigate, useSearchParams } from 'react-router-dom'
import { Plus, X } from 'lucide-react'
import { api, errorMessage } from '../lib/api'
import { useAuth } from '../lib/auth'
import { useAsync, useDebounced } from '../lib/hooks'
import {
  correctionStatusLabel,
  formatDateCompact,
  formatDateMedium,
  formatDateTimeShort,
  formatDateTimeTable,
  formatTime,
  nowTimeInTz,
  problemLabel,
  tzLabel,
} from '../lib/format'
import type { CorrectionList, EmployeeList, TeamList } from '../lib/types'
import {
  Avatar,
  Badge,
  Button,
  Card,
  CorrectionStatusBadge,
  DateRangeInputs,
  EmptyState,
  ErrorState,
  LoadingBlock,
  PageHeading,
  Pagination,
  Pills,
  SearchInput,
  Select,
  TableWrap,
  Td,
  Th,
  Tr,
} from '../components/ui'
import { useShell } from '../layouts/AppShell'

function rangeLabel(from: string, to: string): string {
  if (!from && !to) return 'Semua tanggal'
  if (from && to) {
    if (from === to) return formatDateMedium(from)
    return `${formatDateCompact(from)} – ${formatDateMedium(to)}`
  }
  if (from) return `Sejak ${formatDateMedium(from)}`
  return `Hingga ${formatDateMedium(to)}`
}

export function CorrectionsPage() {
  const { profile, timezone } = useAuth()
  const { pendingCount, globalSearch } = useShell()
  const navigate = useNavigate()
  const [searchParams, setSearchParams] = useSearchParams()
  const role = profile?.role ?? 'karyawan'
  const isAdmin = role === 'admin_hr'
  const isManager = role === 'manajer'

  const status = searchParams.get('status') ?? ''
  const from = searchParams.get('from') ?? ''
  const to = searchParams.get('to') ?? ''
  const team = searchParams.get('team') ?? ''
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

  const corrections = useAsync(
    (signal) =>
      api.get<CorrectionList>(
        '/corrections',
        {
          status: status || undefined,
          search: effectiveSearch || undefined,
          from: from || undefined,
          to: to || undefined,
          team_id: isAdmin && team ? team : undefined,
          employee_id: employeeId || undefined,
          page,
          per_page: 10,
        },
        signal,
      ),
    [status, effectiveSearch, from, to, team, employeeId, page, isAdmin],
  )
  const teams = useAsync(
    (signal) => (isAdmin ? api.get<TeamList>('/teams', { per_page: 100 }, signal) : Promise.resolve(null)),
    [isAdmin],
  )
  const employees = useAsync(
    (signal) =>
      isAdmin ? api.get<EmployeeList>('/employees', { per_page: 100 }, signal) : Promise.resolve(null),
    [isAdmin],
  )

  const teamMap = useMemo(() => {
    const map = new Map<string, string>()
    teams.data?.items.forEach((item) => map.set(item.id, item.name))
    return map
  }, [teams.data])

  const range = rangeLabel(from, to)
  const teamName = profile?.team?.name ?? 'tim Anda'

  return (
    <>
      <PageHeading
        title="Pengajuan koreksi"
        subtitle={
          isAdmin
            ? 'Antrean dan riwayat koreksi absensi dari seluruh organisasi.'
            : isManager
              ? `Buat dan pantau pengajuan koreksi absensi anggota tim ${teamName}.`
              : 'Ajukan dan pantau koreksi catatan absensi Anda.'
        }
        actions={
          <>
            {isAdmin && pendingCount > 0 && (
              <Badge tone="warn" className="!h-9 !rounded-lg !px-3.5 !text-[11px]">
                {pendingCount} menunggu keputusan
              </Badge>
            )}
            {isManager && pendingCount > 0 && (
              <Badge tone="warn" className="!h-9 !rounded-lg !px-3.5 !text-[11px]">
                {pendingCount} menunggu Admin/HR
              </Badge>
            )}
            <Link to="/app/corrections/new">
              <Button icon={<Plus size={15} />}>Buat pengajuan</Button>
            </Link>
          </>
        }
      />

      <Card className="p-6">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div className="flex flex-wrap items-center gap-2.5">
            <h2 className="text-lg font-semibold text-ink">
              {isAdmin ? 'Antrean & riwayat' : isManager ? 'Pengajuan tim' : 'Pengajuan saya'}
            </h2>
            <span className="mono-label !rounded-md !bg-card-alt !px-2 !py-1 !tracking-[1.1px]">
              {corrections.data?.pagination.total_items ?? 0} Pengajuan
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
            placeholder={isAdmin ? 'Cari nama atau email pemohon…' : isManager ? 'Cari anggota atau masalah…' : 'Cari pengajuan…'}
            className="min-w-[200px] flex-1 sm:max-w-[280px]"
          />
          <DateRangeInputs
            from={from}
            to={to}
            onChange={(next) => updateParams({ from: next.from || null, to: next.to || null })}
          />
          {isAdmin && (
            <>
              <Select
                value={team}
                onChange={(event) => updateParams({ team: event.target.value || null })}
                className="w-[140px]"
                aria-label="Filter tim"
              >
                <option value="">Semua tim</option>
                {teams.data?.items.map((item) => (
                  <option key={item.id} value={item.id}>
                    {item.name}
                  </option>
                ))}
              </Select>
              <Select
                value={employeeId}
                onChange={(event) => updateParams({ employee_id: event.target.value || null })}
                className="w-[160px]"
                aria-label="Filter karyawan"
              >
                <option value="">Semua karyawan</option>
                {employees.data?.items.map((item) => (
                  <option key={item.id} value={item.id}>
                    {item.name}
                  </option>
                ))}
              </Select>
            </>
          )}
          <Select
            value={status}
            onChange={(event) => updateParams({ status: event.target.value || null })}
            className="w-[150px]"
            aria-label="Filter status"
          >
            <option value="">Semua status</option>
            <option value="menunggu">Menunggu</option>
            <option value="disetujui">Disetujui</option>
            <option value="ditolak">Ditolak</option>
          </Select>
        </div>

        <div className="mt-4 flex flex-wrap items-center gap-3">
          <span className="text-[11px] text-ink-3">Tampilan cepat</span>
          <Pills
            value={status || 'semua'}
            onChange={(value) => updateParams({ status: value === 'semua' ? null : value })}
            options={[
              { value: 'semua', label: 'Semua' },
              { value: 'menunggu', label: 'Menunggu' },
              { value: 'disetujui', label: 'Disetujui' },
              { value: 'ditolak', label: 'Ditolak' },
            ]}
          />
          <span className="ml-auto inline-flex h-8 items-center gap-2 rounded-lg border border-accent/25 bg-accent/10 px-3 text-xs font-medium text-accent">
            Cakupan: {isAdmin ? 'Seluruh organisasi' : isManager ? teamName : 'Data pribadi'}
          </span>
        </div>

        {corrections.error ? (
          <ErrorState className="mt-5" message={errorMessage(corrections.error)} onRetry={corrections.reload} />
        ) : corrections.loading && !corrections.data ? (
          <LoadingBlock className="mt-5" rows={7} />
        ) : (corrections.data?.items.length ?? 0) === 0 ? (
          <EmptyState
            icon={<Plus size={20} />}
            title="Belum ada pengajuan koreksi"
            description="Tidak ada pengajuan yang cocok dengan filter yang dipilih."
            action={
              <Link to="/app/corrections/new">
                <Button size="sm" icon={<Plus size={14} />}>
                  Buat pengajuan
                </Button>
              </Link>
            }
          />
        ) : (
          <>
            <TableWrap className="mt-5">
              <thead>
                <tr>
                  {isAdmin && (
                    <>
                      <Th>Pemohon</Th>
                      <Th>Tanggal absensi</Th>
                      <Th>Jenis masalah</Th>
                      <Th>Status</Th>
                      <Th>Tanggal pengajuan</Th>
                      <Th>Peninjau / hasil</Th>
                    </>
                  )}
                  {isManager && (
                    <>
                      <Th>Pemohon</Th>
                      <Th>Tanggal absensi</Th>
                      <Th>Jenis masalah</Th>
                      <Th>Waktu pengajuan</Th>
                      <Th>Status</Th>
                      <Th>Waktu pembaruan</Th>
                      <Th className="text-right">Aksi</Th>
                    </>
                  )}
                  {!isAdmin && !isManager && (
                    <>
                      <Th>Tanggal absensi</Th>
                      <Th>Jenis masalah</Th>
                      <Th>Tanggal pengajuan</Th>
                      <Th>Status</Th>
                      <Th>Catatan keputusan</Th>
                    </>
                  )}
                </tr>
              </thead>
              <tbody>
                {corrections.data?.items.map((item) => {
                  const teamLabel =
                    item.employee.team_id ? teamMap.get(item.employee.team_id) ?? '—' : isManager ? teamName : '—'
                  return (
                    <Tr key={item.id} onClick={() => navigate(`/app/corrections/${item.id}`)}>
                      {isAdmin && (
                        <>
                          <Td>
                            <div className="flex items-center gap-3">
                              <Avatar name={item.employee.name} size="md" />
                              <div className="min-w-0">
                                <p className="truncate text-[13px] font-semibold text-ink">{item.employee.name}</p>
                                <p className="truncate text-[11px] text-ink-3">{teamLabel}</p>
                              </div>
                            </div>
                          </Td>
                          <Td className="text-[13px] whitespace-nowrap">{formatDateMedium(item.work_date)}</Td>
                          <Td className="text-[13px]">{problemLabel(item.problem_type)}</Td>
                          <Td>
                            <CorrectionStatusBadge status={item.status} />
                          </Td>
                          <Td>
                            <DateTimeCell value={item.created_at} tz={timezone} />
                          </Td>
                          <Td>
                            {item.reviewed_by && item.decided_at ? (
                              <div>
                                <p className="text-[13px] font-medium text-ink">{item.reviewed_by.name}</p>
                                <p className="text-[11px] text-ink-3">
                                  {correctionStatusLabel(item.status)} • {formatDateCompact(item.decided_at.slice(0, 10))}
                                </p>
                              </div>
                            ) : (
                              <div>
                                <p className="text-[13px] font-medium text-ink">{item.created_by.name}</p>
                                <p className="text-[11px] text-ink-3">Menunggu tinjauan</p>
                              </div>
                            )}
                          </Td>
                        </>
                      )}
                      {isManager && (
                        <>
                          <Td>
                            <div className="flex items-center gap-3">
                              <Avatar name={item.employee.name} size="md" />
                              <div className="min-w-0">
                                <p className="truncate text-[13px] font-semibold text-ink">{item.employee.name}</p>
                                <p className="truncate text-[11px] text-ink-3">{teamLabel}</p>
                              </div>
                            </div>
                          </Td>
                          <Td className="text-[13px] whitespace-nowrap">{formatDateMedium(item.work_date)}</Td>
                          <Td className="text-[13px]">{problemLabel(item.problem_type)}</Td>
                          <Td>
                            <DateTimeCell value={item.created_at} tz={timezone} />
                          </Td>
                          <Td>
                            <CorrectionStatusBadge status={item.status} />
                          </Td>
                          <Td>
                            <DateTimeCell value={item.updated_at} tz={timezone} />
                          </Td>
                          <Td className="text-right">
                            <Link
                              to={
                                item.status === 'menunggu' && item.employee.id !== profile?.id
                                  ? `/app/corrections/${item.id}/edit`
                                  : `/app/corrections/${item.id}`
                              }
                              onClick={(event) => event.stopPropagation()}
                              className="text-xs font-semibold text-accent hover:text-accent-hover"
                            >
                              {item.status === 'menunggu' && item.employee.id !== profile?.id ? 'Ubah' : 'Lihat'}
                            </Link>
                          </Td>
                        </>
                      )}
                      {!isAdmin && !isManager && (
                        <>
                          <Td>
                            <p className="text-[13px] font-semibold text-ink">{formatDateMedium(item.work_date)}</p>
                            <p className="text-[11px] text-ink-3">{dayName(item.work_date)}</p>
                          </Td>
                          <Td>
                            <p className="text-[13px] font-semibold text-ink">{problemLabel(item.problem_type)}</p>
                            <p className="text-[11px] text-ink-3">
                              {item.problem_type === 'lainnya'
                                ? 'Tanpa waktu usulan'
                                : item.proposed_check_in_at || item.proposed_check_out_at
                                  ? `Usulan ${[
                                      item.proposed_check_in_at ? formatTime(item.proposed_check_in_at, timezone) : null,
                                      item.proposed_check_out_at ? formatTime(item.proposed_check_out_at, timezone) : null,
                                    ]
                                      .filter(Boolean)
                                      .join(' / ')} ${tzLabel(timezone)}`
                                  : 'Perlu waktu pengganti'}
                            </p>
                          </Td>
                          <Td>
                            <DateTimeCell value={item.created_at} tz={timezone} />
                          </Td>
                          <Td>
                            <CorrectionStatusBadge status={item.status} />
                          </Td>
                          <Td className="max-w-[280px]">
                            {item.status === 'menunggu' ? (
                              <span className="text-xs text-ink-3">Menunggu keputusan Admin/HR.</span>
                            ) : (
                              <>
                                <p className="text-xs leading-relaxed text-ink">
                                  {item.decision_note || (item.status === 'disetujui' ? 'Disetujui.' : 'Ditolak.')}
                                </p>
                                {item.reviewed_by && item.decided_at && (
                                  <p className="mt-0.5 text-[11px] text-ink-3">
                                    {item.reviewed_by.name} • {formatDateTimeShort(item.decided_at, timezone)}
                                  </p>
                                )}
                              </>
                            )}
                          </Td>
                        </>
                      )}
                    </Tr>
                  )
                })}
              </tbody>
            </TableWrap>
            <Pagination
              page={corrections.data?.pagination.page ?? 1}
              totalPages={corrections.data?.pagination.total_pages ?? 0}
              totalItems={corrections.data?.pagination.total_items ?? 0}
              perPage={10}
              onPage={(nextPage) => updateParams({ page: nextPage > 1 ? String(nextPage) : null }, false)}
            />
            <p className="mt-3 text-xs text-ink-3">
              {corrections.data?.pagination.total_items ?? 0} pengajuan • {range}
              {!isAdmin && !isManager ? ' • Status diperbarui setelah keputusan Admin/HR' : ''}
            </p>
          </>
        )}
      </Card>
      {employeeId && (
        <button
          type="button"
          onClick={() => updateParams({ employee_id: null })}
          className="focus-ring mt-3 inline-flex h-7 items-center gap-1.5 rounded-md bg-accent/12 px-2.5 text-[11px] font-medium text-accent"
        >
          Hapus filter karyawan <X size={12} />
        </button>
      )}
    </>
  )
}

function DateTimeCell({ value, tz }: { value: string; tz: string }) {
  const formatted = formatDateTimeTable(value, tz)
  return (
    <div>
      <p className="text-[13px] text-ink">{formatted.date}</p>
      <p className="text-[11px] text-ink-3">{formatted.time}</p>
    </div>
  )
}

function dayName(dateStr: string): string {
  const date = new Date(`${dateStr}T00:00:00Z`)
  return ['Minggu', 'Senin', 'Selasa', 'Rabu', 'Kamis', 'Jumat', 'Sabtu'][date.getUTCDay()]
}
