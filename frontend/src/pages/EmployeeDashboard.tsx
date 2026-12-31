import { useMemo, useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import {
  ArrowRight,
  CalendarDays,
  CheckCircle2,
  Clock,
  LogIn,
  LogOut,
  Plus,
  ShieldCheck,
} from 'lucide-react'
import { api, errorMessage } from '../lib/api'
import { useAuth } from '../lib/auth'
import { useAsync } from '../lib/hooks'
import {
  correctionCode,
  correctionStatusLabel,
  formatDateCompact,
  formatDateLong,
  formatDateMedium,
  formatDateTimeShort,
  formatShiftRange,
  formatTime,
  formatTimeDot,
  problemLabel,
  roleLabel,
  tzLabel,
  workDaysLabel,
  workDaysShort,
} from '../lib/format'
import type { CorrectionList, HistoryView, TodayView } from '../lib/types'
import {
  Avatar,
  Badge,
  Button,
  Card,
  EmptyState,
  ErrorState,
  InfoNote,
  LoadingBlock,
  StatusBadge,
  TableWrap,
  Td,
  Th,
  Tr,
  useToast,
} from '../components/ui'
import { useShell } from '../layouts/AppShell'

export function EmployeeDashboard({ historyPath = '/app/attendance' }: { historyPath?: string }) {
  const { profile, timezone } = useAuth()
  const { refreshPending } = useShell()
  const { show } = useToast()
  const navigate = useNavigate()
  const [acting, setActing] = useState<'in' | 'out' | null>(null)

  const today = useAsync((signal) => api.get<TodayView>('/attendance/today', undefined, signal), [])
  const history = useAsync(
    (signal) => api.get<HistoryView>('/attendance/history', { per_page: 8 }, signal),
    [],
  )
  const corrections = useAsync(
    (signal) =>
      api.get<CorrectionList>('/corrections', { employee_id: profile?.id, per_page: 5 }, signal),
    [profile?.id],
  )
  const pendingMine = useAsync(
    (signal) =>
      api.get<CorrectionList>(
        '/corrections',
        { employee_id: profile?.id, status: 'menunggu', per_page: 1 },
        signal,
      ),
    [profile?.id],
  )

  const tz = today.data?.timezone ?? timezone
  const view = today.data
  const firstName = profile?.name.split(/\s+/)[0] ?? ''

  const act = async (kind: 'in' | 'out') => {
    setActing(kind)
    try {
      const next = await api.post<TodayView>(kind === 'in' ? '/attendance/check-in' : '/attendance/check-out')
      today.setData(next)
      show(kind === 'in' ? 'Check-in berhasil dicatat.' : 'Check-out berhasil dicatat.')
      history.reload()
      corrections.reload()
      pendingMine.reload()
      refreshPending()
    } catch (err) {
      show(errorMessage(err), 'error')
    } finally {
      setActing(null)
    }
  }

  const statusTitle = !view
    ? 'Memuat…'
    : !view.is_workday
      ? 'Hari ini bukan hari kerja'
      : view.status === 'belum_check_in'
        ? 'Belum check-in'
        : view.status === 'terlambat'
          ? 'Terlambat'
          : 'Sudah check-in'

  let description = ''
  if (view) {
    if (!view.is_workday) {
      description = 'Tidak ada kewajiban absensi hari ini menurut jadwal kerja Anda.'
    } else if (view.can_check_in) {
      description = `Check-in sekarang. Batas toleransi keterlambatan pukul ${view.schedule.late_after} ${tzLabel(tz)}.`
    } else if (view.check_out_at) {
      description = `Absensi hari ini lengkap. Check-in ${formatTime(view.check_in_at, tz)} • Check-out ${formatTime(view.check_out_at, tz)}.`
    } else if (view.can_check_out) {
      description =
        view.status === 'terlambat'
          ? `Check-in tercatat pukul ${formatTime(view.check_in_at, tz)} (lewat batas ${view.schedule.late_after}). Jangan lupa check-out saat selesai bekerja.`
          : `Check-in tercatat pukul ${formatTime(view.check_in_at, tz)}. Jangan lupa check-out saat selesai bekerja.`
    }
  }

  const latest = corrections.data?.items[0]
  const myPendingCount = pendingMine.data?.pagination.total_items ?? 0
  const correctionsAllPath =
    profile?.role === 'karyawan' ? '/app/corrections' : `/app/corrections?employee_id=${profile?.id ?? ''}`
  const recentItems = useMemo(() => history.data?.items ?? [], [history.data])

  return (
    <>
      <div className="mb-6">
        <h1 className="text-[30px] leading-tight font-bold tracking-[-0.6px] text-ink">Halo, {firstName}</h1>
        <p className="mt-1.5 text-sm text-ink-2">
          {view ? formatDateLong(view.work_date) : formatDateLong(new Date().toISOString().slice(0, 10))}
          {view ? ` • ${formatTimeDot(view.server_time, tz)} ${tzLabel(tz)}` : ''}
        </p>
      </div>

      {today.error && <ErrorState className="mb-5" message={errorMessage(today.error)} onRetry={today.reload} />}

      <Card className="mb-5 p-7">
        {today.loading && !view ? (
          <LoadingBlock rows={4} />
        ) : view ? (
          <div className="grid grid-cols-1 items-center gap-8 lg:grid-cols-[minmax(0,1fr)_auto]">
            <div>
              <h2 className="text-[30px] leading-tight font-bold tracking-[-0.6px] text-ink">{statusTitle}</h2>
              <p className="mt-2 max-w-xl text-sm text-ink-2">{description}</p>
              <div className="mt-4 flex flex-wrap gap-2.5">
                <span className="inline-flex h-8 items-center gap-2 rounded-lg bg-card-alt px-3 text-xs text-ink-2">
                  <Clock size={13} className="text-ink-3" />
                  Jam kerja {formatShiftRange(view.schedule.work_start, view.schedule.work_end)} {tzLabel(tz)}
                </span>
                <span className="inline-flex h-8 items-center gap-2 rounded-lg bg-card-alt px-3 text-xs text-ink-2">
                  <ShieldCheck size={13} className="text-ink-3" />
                  Toleransi {view.schedule.late_tolerance_minutes} menit
                </span>
              </div>
              {view.check_in_at && (
                <p className="mt-4 text-xs text-ink-3">
                  Check-in tercatat {formatTime(view.check_in_at, tz)} {tzLabel(tz)}
                  {view.check_out_at ? ` • Check-out ${formatTime(view.check_out_at, tz)} ${tzLabel(tz)}` : ''}
                </p>
              )}
            </div>

            <div className="flex flex-col items-stretch gap-3 border-line pt-6 lg:items-end lg:border-l lg:pt-0 lg:pl-10">
              <div className="text-left lg:text-right">
                <p className="mono-label">Waktu server</p>
                <p className="mt-1 flex items-baseline gap-1.5 font-bold text-ink lg:justify-end">
                  <span className="text-[34px] leading-none tracking-[-0.5px]">
                    {formatTimeDot(view.server_time, tz)}
                  </span>
                  <span className="font-mono text-[11px] font-medium text-ink-2">{tzLabel(tz)}</span>
                </p>
              </div>
              {view.can_check_in && (
                <Button
                  size="lg"
                  loading={acting === 'in'}
                  disabled={acting !== null}
                  icon={<LogIn size={17} />}
                  onClick={() => act('in')}
                  className="min-w-[190px]"
                >
                  Check-in
                </Button>
              )}
              {!view.can_check_in && view.can_check_out && (
                <Button
                  size="lg"
                  loading={acting === 'out'}
                  disabled={acting !== null}
                  icon={<LogOut size={17} />}
                  onClick={() => act('out')}
                  className="min-w-[190px]"
                >
                  Check-out
                </Button>
              )}
              {!view.can_check_in && !view.can_check_out && (
                <span className="inline-flex h-12 min-w-[190px] items-center justify-center gap-2 rounded-[10px] bg-card-alt px-5 text-sm font-semibold text-ink-2">
                  <CheckCircle2 size={16} className="text-ok" />
                  {view.check_out_at ? 'Absensi selesai' : !view.is_workday ? 'Bukan hari kerja' : 'Tidak tersedia'}
                </span>
              )}
              <p className="flex items-center gap-1.5 text-[11px] text-ink-3 lg:justify-end">
                <ShieldCheck size={12} /> Waktu dicatat oleh server
              </p>
            </div>
          </div>
        ) : null}
      </Card>

      <div className="grid grid-cols-1 gap-5 xl:grid-cols-[minmax(0,1fr)_360px]">
        <Card className="p-6">
          <div className="flex items-start justify-between gap-3">
            <div>
              <h2 className="text-lg font-semibold text-ink">Riwayat terbaru</h2>
              <p className="mt-0.5 text-xs text-ink-2">8 hari kerja terakhir</p>
            </div>
            <Link
              to={historyPath}
              className="inline-flex items-center gap-1.5 text-xs font-semibold text-accent hover:text-accent-hover"
            >
              Lihat semua <ArrowRight size={14} />
            </Link>
          </div>

          {history.error ? (
            <ErrorState className="mt-4" message={errorMessage(history.error)} onRetry={history.reload} />
          ) : history.loading && !history.data ? (
            <LoadingBlock className="mt-4" rows={6} />
          ) : recentItems.length === 0 ? (
            <EmptyState title="Belum ada riwayat absensi" description="Catatan absensi Anda akan tampil di sini setelah check-in pertama." />
          ) : (
            <TableWrap className="mt-4">
              <thead>
                <tr>
                  <Th>Tanggal</Th>
                  <Th>Status</Th>
                  <Th>Masuk</Th>
                  <Th>Keluar</Th>
                </tr>
              </thead>
              <tbody>
                {recentItems.map((item) => (
                  <Tr key={item.id} onClick={() => navigate(`/app/attendance/${item.id}`)}>
                    <Td className="text-[13px]">{formatDateLong(item.work_date)}</Td>
                    <Td>
                      <StatusBadge status={item.status} />
                    </Td>
                    <Td className="font-mono text-xs">{formatTime(item.check_in_at, tz)}</Td>
                    <Td className="font-mono text-xs">{item.check_out_at ? formatTime(item.check_out_at, tz) : '—'}</Td>
                  </Tr>
                ))}
              </tbody>
            </TableWrap>
          )}
        </Card>

        <div className="flex flex-col gap-5">
          {view && (
            <Card className="p-6">
              <div className="flex items-start justify-between gap-3">
                <div>
                  <h2 className="text-lg font-semibold text-ink">Jadwal kerja</h2>
                  <p className="mt-0.5 text-xs text-ink-2">Jadwal yang berlaku untuk Anda saat ini</p>
                </div>
                <span className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-accent/12 text-accent">
                  <CalendarDays size={18} />
                </span>
              </div>

              <div className="mt-4 flex flex-wrap gap-1.5">
                {workDaysShort([1, 2, 3, 4, 5, 6, 7]).map((label, index) => {
                  const isoDay = index + 1
                  const active = view.schedule.work_days.includes(isoDay)
                  return (
                    <span
                      key={isoDay}
                      className={`inline-flex h-8 min-w-[42px] items-center justify-center rounded-lg px-2 text-[11px] font-semibold ${
                        active ? 'bg-accent/12 text-accent' : 'bg-card-alt text-ink-3'
                      }`}
                    >
                      {label}
                    </span>
                  )
                })}
              </div>
              <p className="mt-2 text-xs text-ink-3">Hari kerja: {workDaysLabel(view.schedule.work_days)}</p>

              <div className="mt-4 flex flex-col gap-3 border-t border-line pt-4">
                <div className="flex items-start justify-between gap-3">
                  <span className="text-xs text-ink-2">Jam kerja</span>
                  <span className="text-right text-xs font-semibold text-ink">
                    {formatShiftRange(view.schedule.work_start, view.schedule.work_end)} {tzLabel(tz)}
                  </span>
                </div>
                <div className="flex items-start justify-between gap-3">
                  <span className="text-xs text-ink-2">Toleransi keterlambatan</span>
                  <span className="text-right text-xs font-semibold text-ink">
                    {view.schedule.late_tolerance_minutes} menit
                  </span>
                </div>
                <div className="flex items-start justify-between gap-3">
                  <span className="text-xs text-ink-2">Batas check-in tepat waktu</span>
                  <span className="text-right text-xs font-semibold text-ink">
                    {view.schedule.late_after} {tzLabel(tz)}
                  </span>
                </div>
                <div className="flex items-start justify-between gap-3">
                  <span className="text-xs text-ink-2">Jenis jadwal</span>
                  <Badge tone={view.schedule.scope === 'individual' ? 'accent' : 'muted'}>
                    {view.schedule.scope === 'individual' ? 'Jadwal individu' : 'Jadwal organisasi'}
                  </Badge>
                </div>
                <div className="flex items-start justify-between gap-3">
                  <span className="text-xs text-ink-2">Berlaku</span>
                  <span className="text-right text-xs font-semibold text-ink">
                    Sejak {formatDateMedium(view.schedule.effective_from)}
                    {view.schedule.effective_to
                      ? ` s.d. ${formatDateMedium(view.schedule.effective_to)}`
                      : ''}
                  </span>
                </div>
              </div>
            </Card>
          )}

          <Card className="flex flex-col p-6">
            <div className="flex items-start justify-between gap-3">
              <h2 className="text-lg font-semibold text-ink">Pengajuan koreksi</h2>
              <Link to={correctionsAllPath} className="text-xs font-semibold text-accent hover:text-accent-hover">
                Lihat semua
              </Link>
            </div>
            <p className="mt-0.5 text-xs text-ink-2">Status pengajuan terbaru Anda</p>

            <div className="mt-4">
              {myPendingCount > 0 ? (
                <InfoNote tone="accent" icon={<Clock size={15} />}>
                  {myPendingCount} pengajuan menunggu keputusan Admin/HR.
                </InfoNote>
              ) : (
                <div className="flex items-center gap-2.5 rounded-xl bg-card-alt px-4 py-3 text-xs text-ink-2">
                  <CheckCircle2 size={15} className="text-ok" />
                  Tidak ada pengajuan aktif
                </div>
              )}
            </div>

            <p className="mono-label mt-5">Pengajuan terbaru</p>
            {corrections.loading && !corrections.data ? (
              <LoadingBlock className="mt-2" rows={3} />
            ) : !latest ? (
              <p className="mt-2 text-xs text-ink-3">Belum ada pengajuan koreksi.</p>
            ) : (
              <button
                type="button"
                onClick={() => navigate(`/app/corrections/${latest.id}`)}
                className="focus-ring mt-2 w-full rounded-xl bg-card-alt p-4 text-left transition-colors hover:bg-[#2b2e36]"
              >
                <div className="flex items-center justify-between gap-2">
                  <Badge tone={latest.status === 'menunggu' ? 'warn' : latest.status === 'disetujui' ? 'ok' : 'muted'}>
                    {correctionStatusLabel(latest.status)}
                  </Badge>
                  <span className="font-mono text-[10px] text-ink-3">{correctionCode(latest.id)}</span>
                </div>
                <p className="mt-3 text-[13px] font-semibold text-ink">{problemLabel(latest.problem_type)}</p>
                <p className="mt-0.5 text-[11px] text-ink-3">
                  {formatDateMedium(latest.work_date)} • diajukan {formatDateCompact(latest.created_at.slice(0, 10))}
                </p>
                <div className="mt-3 border-t border-line pt-3">
                  <p className="text-xs leading-relaxed text-ink-2">
                    {latest.decision_note ||
                      (latest.status === 'menunggu'
                        ? 'Menunggu keputusan Admin/HR.'
                        : latest.status === 'disetujui'
                          ? 'Pengajuan disetujui.'
                          : 'Pengajuan ditolak.')}
                  </p>
                  {latest.reviewed_by && latest.decided_at && (
                    <div className="mt-2.5 flex items-center gap-2">
                      <Avatar name={latest.reviewed_by.name} size="xs" />
                      <span className="truncate text-[11px] text-ink-3">
                        {latest.reviewed_by.name} • {roleLabel(latest.reviewed_by.role)} •{' '}
                        {formatDateTimeShort(latest.decided_at, tz)}
                      </span>
                    </div>
                  )}
                </div>
              </button>
            )}

            <div className="flex-1" />
            <Link
              to="/app/corrections/new"
              className="focus-ring mt-5 flex h-11 items-center justify-center gap-2 rounded-lg border border-line bg-card-alt text-xs font-semibold text-ink transition-colors hover:border-accent/40"
            >
              <Plus size={15} className="text-accent" /> Ajukan koreksi
            </Link>
            <p className="mt-2 text-[11px] text-ink-3">Ajukan jika ada catatan yang keliru atau terlewat.</p>
          </Card>
        </div>
      </div>
    </>
  )
}
