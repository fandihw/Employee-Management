import { useEffect, useMemo, useState, type FormEvent } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import {
  ArrowLeft,
  ClipboardList,
  Clock,
  History,
  Lock,
  Pencil,
  ShieldAlert,
  UserRound,
} from 'lucide-react'
import { api, ApiError, errorMessage } from '../lib/api'
import { useAuth } from '../lib/auth'
import { useAsync } from '../lib/hooks'
import {
  correctionCode,
  correctionStatusLabel,
  durationBetween,
  durationFromHHMM,
  formatDateLong,
  formatDateMedium,
  formatDateShort,
  formatDateTimeShort,
  formatShiftRange,
  formatTime,
  formatTimeDot,
  historyActionLabel,
  isLateCheckIn,
  nowTimeInTz,
  problemLabel,
  roleLabel,
  sourceLabel,
  statusLabel,
  toZonedISO,
  tzGmtLabel,
  tzLabel,
} from '../lib/format'
import type {
  AuditLogView,
  CorrectionView,
  HistoriesView,
  RecordDetail,
} from '../lib/types'
import {
  Avatar,
  Badge,
  Breadcrumb,
  Button,
  Card,
  ErrorState,
  Field,
  InfoItem,
  InfoNote,
  Input,
  LoadingBlock,
  Modal,
  StatusBadge,
  Textarea,
  useToast,
  cx,
} from '../components/ui'

export function AttendanceDetailPage() {
  const { id } = useParams<{ id: string }>()
  const { profile, timezone } = useAuth()
  const { show } = useToast()
  const navigate = useNavigate()
  const detail = useAsync((signal) => api.get<RecordDetail>(`/attendance/records/${id}`, undefined, signal), [id])
  const [modalOpen, setModalOpen] = useState(false)

  const record = detail.data
  const latestCorrection = record?.corrections[record.corrections.length - 1]

  const correctionDetail = useAsync(
    (signal) =>
      latestCorrection
        ? api.get<CorrectionView>(`/corrections/${latestCorrection.id}`, undefined, signal)
        : Promise.resolve(null),
    [latestCorrection?.id],
  )
  const histories = useAsync(
    (signal) =>
      latestCorrection
        ? api.get<HistoriesView>(`/corrections/${latestCorrection.id}/histories`, undefined, signal)
        : Promise.resolve(null),
    [latestCorrection?.id],
  )

  const role = profile?.role ?? 'karyawan'
  const tz = record?.schedule.timezone ?? timezone
  const isAdmin = role === 'admin_hr'
  const isManager = role === 'manajer'
  const isEmployee = role === 'karyawan'

  const auditEntries = useMemo(() => {
    if (!record) return []
    return [...record.audit_logs].reverse()
  }, [record])

  if (detail.error) {
    return (
      <>
        <Breadcrumb items={[{ label: 'Absensi', to: '/app/attendance' }, { label: 'Detail absensi' }]} />
        <ErrorState message={errorMessage(detail.error)} onRetry={detail.reload} />
        <Button className="mt-4" variant="secondary" icon={<ArrowLeft size={15} />} onClick={() => navigate('/app/attendance')}>
          Kembali
        </Button>
      </>
    )
  }

  if ((detail.loading && !record) || !record) {
    return <LoadingBlock rows={10} />
  }

  const { attendance, employee, schedule } = record
  const currentIn = formatTime(attendance.check_in_at, tz)
  const currentOut = attendance.check_out_at ? formatTime(attendance.check_out_at, tz) : null
  const firstAudit = record.audit_logs[0]
  const originalIn = firstAudit?.old_check_in_at ? formatTime(firstAudit.old_check_in_at, tz) : null
  const originalOut = firstAudit?.old_check_out_at ? formatTime(firstAudit.old_check_out_at, tz) : null
  const duration = durationBetween(attendance.check_in_at, attendance.check_out_at)
  const pendingCorrection = record.corrections.find((item) => item.status === 'menunggu')
  const lateCheckIn = isLateCheckIn(
    currentIn,
    schedule.scheduled_start,
    schedule.late_tolerance_minutes,
  )
  const checkInNote =
    originalIn && originalIn !== currentIn
      ? `Semula ${originalIn}`
      : lateCheckIn
        ? `Lewat batas ${schedule.late_after}`
        : 'Dalam toleransi'
  const checkOutNote =
    originalOut && originalOut !== currentOut
      ? `Semula ${originalOut}`
      : !currentOut
        ? 'Belum tercatat'
        : null

  const breadcrumb =
    isAdmin
      ? [{ label: 'Data Absensi', to: '/app/attendance' }, { label: 'Detail absensi' }]
      : isManager
        ? [{ label: 'Absensi Tim', to: '/app/attendance' }, { label: 'Detail absensi' }]
        : [{ label: 'Riwayat Absensi', to: '/app/attendance' }, { label: 'Detail absensi' }]

  return (
    <>
      <Breadcrumb items={breadcrumb} />

      <div className="mb-6 flex flex-wrap items-start justify-between gap-4">
        {isEmployee ? (
          <div className="flex min-w-0 items-start gap-4">
            <div className="min-w-0">
              <div className="flex flex-wrap items-center gap-3">
                <h1 className="text-2xl font-bold tracking-[-0.4px] text-ink">{formatDateLong(attendance.work_date)}</h1>
                <StatusBadge status={attendance.status} />
                {attendance.has_correction && <Badge tone="ok">Dikoreksi</Badge>}
              </div>
              <p className="mt-1 text-sm text-ink-2">
                {employee.name} • {employee.position || roleLabel(employee.role)} • {employee.team?.name ?? '—'}
              </p>
            </div>
          </div>
        ) : (
          <div className="flex min-w-0 items-start gap-4">
            <Avatar name={employee.name} size="xl" />
            <div className="min-w-0">
              <div className="flex flex-wrap items-center gap-3">
                <h1 className="text-2xl font-bold tracking-[-0.4px] text-ink">{employee.name}</h1>
                <StatusBadge status={attendance.status} />
              </div>
              <p className="mt-1 text-sm text-ink-2">
                {formatDateLong(attendance.work_date)} • {employee.team?.name ?? '—'} • {employee.email}
              </p>
            </div>
          </div>
        )}

        <div className="flex flex-wrap items-center gap-3">
          {isAdmin && (
            <Button icon={<Pencil size={14} />} onClick={() => setModalOpen(true)}>
              Koreksi manual
            </Button>
          )}
          {isManager && (
            <>
              <Badge tone="muted" className="!h-10 !rounded-lg !px-4">
                <Lock size={13} /> Hanya lihat
              </Badge>
              {latestCorrection && (
                <Link to={`/app/corrections/${latestCorrection.id}`}>
                  <Button variant="secondary">Lihat pengajuan</Button>
                </Link>
              )}
            </>
          )}
          {isEmployee && latestCorrection && (
            <Link to={`/app/corrections/${latestCorrection.id}`}>
              <Button variant="secondary">Lihat pengajuan</Button>
            </Link>
          )}
        </div>
      </div>

      <div className="grid grid-cols-1 gap-5 xl:grid-cols-[minmax(0,1fr)_360px]">
        <div className="flex flex-col gap-5">
          <Card className="p-6">
            <div className="flex flex-wrap items-center justify-between gap-3">
              <h2 className="text-lg font-semibold text-ink">Ringkasan kehadiran</h2>
              {isManager && pendingCorrection && (
                <Badge tone="warn">1 pengajuan menunggu</Badge>
              )}
            </div>

            <div className="mt-5 grid grid-cols-1 gap-5 border-b border-line pb-5 sm:grid-cols-3">
              <div>
                <p className="mono-label">Check-in</p>
                <p className="mt-1.5 text-2xl font-bold tracking-[-0.4px] text-ink">{currentIn}</p>
                <p className="mt-1 text-[11px] text-ink-3">{checkInNote}</p>
              </div>
              <div>
                <p className="mono-label">Check-out</p>
                <p className="mt-1.5 text-2xl font-bold tracking-[-0.4px] text-ink">{currentOut ?? '—'}</p>
                <p className="mt-1 text-[11px] text-ink-3">{checkOutNote ?? 'Tercatat'}</p>
              </div>
              <div>
                <p className="mono-label">Durasi kerja</p>
                <p className="mt-1.5 text-2xl font-bold tracking-[-0.4px] text-ink">{duration ?? '—'}</p>
                <p className="mt-1 font-mono text-[11px] text-ink-3">
                  {currentOut ? `${currentIn}–${currentOut}` : 'Menunggu check-out'}
                </p>
              </div>
            </div>

            <div className="mt-5 grid grid-cols-1 gap-x-6 gap-y-4 sm:grid-cols-2 lg:grid-cols-4">
              <InfoItem label="Tanggal">{formatDateLong(attendance.work_date)}</InfoItem>
              <InfoItem label="Status">
                <span className="flex flex-wrap items-center gap-1.5">
                  <StatusBadge status={attendance.status} />
                  {pendingCorrection && isAdmin && <Badge tone="warn">Menunggu koreksi</Badge>}
                </span>
              </InfoItem>
              <InfoItem label="Sumber">{sourceLabel(attendance.source)}</InfoItem>
              <InfoItem label="Jadwal">
                {formatShiftRange(schedule.scheduled_start, schedule.scheduled_end)} {tzLabel(tz)}
              </InfoItem>
            </div>
          </Card>

          {isEmployee && latestCorrection && (
            <Card className="p-6">
              <div className="flex flex-wrap items-start justify-between gap-3">
                <div>
                  <h2 className="text-lg font-semibold text-ink">Koreksi terkait</h2>
                  <p className="mt-0.5 text-xs text-ink-2">
                    Diajukan {formatDateTimeShort(latestCorrection.created_at, tz)}
                  </p>
                </div>
                <div className="flex items-center gap-2">
                  <span className="font-mono text-[11px] text-ink-3">{correctionCode(latestCorrection.id)}</span>
                  <Badge tone={latestCorrection.status === 'menunggu' ? 'warn' : latestCorrection.status === 'disetujui' ? 'ok' : 'muted'}>
                    {correctionStatusLabel(latestCorrection.status)}
                  </Badge>
                </div>
              </div>
              <p className="mt-4 text-[13px] font-semibold text-ink">{problemLabel(latestCorrection.problem_type)}</p>
              <p className="mt-1.5 text-sm leading-relaxed text-ink-2">“{latestCorrection.reason}”</p>
              {correctionDetail.data?.decision_note && (
                <div className="mt-4 rounded-xl bg-card-alt p-4">
                  <p className="text-sm text-ink">{correctionDetail.data.decision_note}</p>
                  {correctionDetail.data.reviewed_by && correctionDetail.data.decided_at && (
                    <div className="mt-2.5 flex items-center gap-2">
                      <Avatar name={correctionDetail.data.reviewed_by.name} size="xs" />
                      <span className="text-[11px] text-ink-3">
                        {correctionDetail.data.reviewed_by.name} • {roleLabel(correctionDetail.data.reviewed_by.role)} •{' '}
                        {formatDateTimeShort(correctionDetail.data.decided_at, tz)}
                      </span>
                    </div>
                  )}
                </div>
              )}
              {histories.data && histories.data.items.length > 0 && (
                <div className="mt-5 border-t border-line pt-4">
                  <p className="mono-label mb-3">Riwayat singkat</p>
                  <ol className="flex flex-col gap-2.5">
                    {histories.data.items.map((entry) => (
                      <li key={entry.id} className="flex items-center justify-between gap-3 text-xs">
                        <span className="text-ink-2">
                          <span className="font-semibold text-ink">{historyActionLabel(entry.action)}</span> •{' '}
                          {entry.actor.name}
                        </span>
                        <span className="font-mono text-[11px] text-ink-3">
                          {formatDateTimeShort(entry.created_at, tz)}
                        </span>
                      </li>
                    ))}
                  </ol>
                </div>
              )}
              <p className="mt-4 text-xs text-ink-3">
                Anda tidak dapat mengubah catatan absensi langsung. Perubahan hanya melalui pengajuan koreksi yang
                disetujui.
              </p>
            </Card>
          )}

          <Card className="p-6">
            <div className="flex flex-wrap items-start justify-between gap-2">
              <div>
                <h2 className="text-lg font-semibold text-ink">Riwayat perubahan</h2>
                <p className="mt-0.5 text-xs text-ink-2">
                  {record.audit_logs.length} koreksi • audit trail
                </p>
              </div>
            </div>

            <div className="mt-5 flex flex-col gap-3">
              {auditEntries.map((log) => (
                <AuditEntry key={log.id} log={log} tz={tz} />
              ))}
              <div className="flex gap-3 rounded-xl border border-line/70 bg-card-alt/40 p-4">
                <span className="mt-0.5 flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-icon-box text-ink-3">
                  <History size={15} />
                </span>
                <div className="min-w-0 flex-1">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <p className="text-[13px] font-semibold text-ink">Rekaman awal</p>
                    <span className="font-mono text-[10px] text-ink-3">
                      {formatDateShort(attendance.created_at.slice(0, 10))} • {formatTimeDot(attendance.created_at, tz)}
                    </span>
                  </div>
                  <p className="mt-1.5 font-mono text-xs text-ink-2">
                    {firstAudit ? (originalIn ?? '—') : currentIn} ·{' '}
                    {firstAudit ? (originalOut ?? '—') : (currentOut ?? '—')}
                  </p>
                  <p className="mt-1 text-xs text-ink-3">Rekaman pertama sebelum koreksi.</p>
                </div>
              </div>
            </div>
            <div className="mt-4 flex items-center gap-2 rounded-xl bg-card-alt px-4 py-3 text-[11px] text-ink-3">
              <History size={13} /> Audit trail menyimpan nilai sebelum, sesudah, pelaku, dan alasan.
            </div>
          </Card>
        </div>

        <div className="flex flex-col gap-5">
          {!isEmployee && (
            <Card className="p-6">
              <div className="flex items-start justify-between gap-3">
                <div className="flex items-center gap-2">
                  <h2 className="text-lg font-semibold text-ink">Pengajuan koreksi terkait</h2>
                  {record.corrections.length > 0 && (
                    <span className="font-mono text-[10px] text-ink-3">{record.corrections.length}</span>
                  )}
                </div>
                {latestCorrection && (
                  <Link
                    to={`/app/corrections/${latestCorrection.id}`}
                    className="text-xs font-semibold text-accent hover:text-accent-hover"
                  >
                    Lihat
                  </Link>
                )}
              </div>
              {!latestCorrection ? (
                <p className="mt-3 text-xs text-ink-3">Belum ada pengajuan koreksi untuk catatan ini.</p>
              ) : (
                <div className="mt-4 rounded-xl bg-card-alt p-4">
                  <div className="flex items-center justify-between gap-2">
                    <span className="font-mono text-[11px] font-semibold text-accent">
                      {correctionCode(latestCorrection.id)}
                    </span>
                    <CorrectionStatusInline status={latestCorrection.status} />
                  </div>
                  <p className="mt-2 text-[11px] text-ink-3">
                    Diajukan {formatDateTimeShort(latestCorrection.created_at, tz)}
                  </p>
                  <p className="mono-label mt-4">Usulan {proposedLabel(latestCorrection)}</p>
                  <p className="mt-1 text-lg font-bold text-ink">
                    {proposedTime(latestCorrection, tz)}
                  </p>
                  <p className="mono-label mt-4">Alasan karyawan</p>
                  <p className="mt-1 text-xs leading-relaxed text-ink-2">“{latestCorrection.reason}”</p>
                  <Link
                    to={`/app/corrections/${latestCorrection.id}`}
                    className="focus-ring mt-4 flex h-9 items-center justify-center rounded-lg border border-line bg-card text-xs font-semibold text-ink transition-colors hover:border-accent/40"
                  >
                    Lihat pengajuan
                  </Link>
                </div>
              )}
              {isManager && (
                <p className="mt-4 text-[11px] leading-relaxed text-ink-3">
                  Manajer tidak dapat mengubah catatan absensi. Perubahan hanya terjadi setelah keputusan Admin/HR.
                </p>
              )}
            </Card>
          )}

          {!isEmployee && (
            <Card className="p-6">
              <div className="flex items-start justify-between gap-3">
                <h2 className="text-lg font-semibold text-ink">{isManager ? 'Anggota tim' : 'Karyawan'}</h2>
                {isAdmin && (
                  <Link
                    to={`/app/people/${employee.id}`}
                    className="text-xs font-semibold text-accent hover:text-accent-hover"
                  >
                    Lihat profil
                  </Link>
                )}
              </div>
              <div className="mt-4 flex items-center gap-3">
                <Avatar name={employee.name} size="lg" />
                <div className="min-w-0">
                  <p className="truncate text-sm font-semibold text-ink">{employee.name}</p>
                  <p className="truncate text-xs text-ink-3">{employee.email}</p>
                </div>
              </div>
              <div className="mt-5 grid grid-cols-2 gap-x-4 gap-y-4">
                <InfoItem label="Tim">{employee.team?.name ?? '—'}</InfoItem>
                <InfoItem label="Manajer">{employee.manager?.name ?? '—'}</InfoItem>
                <InfoItem label="Jabatan">{employee.position || '—'}</InfoItem>
                <InfoItem label="Kode karyawan">{employee.employee_code || '—'}</InfoItem>
              </div>
            </Card>
          )}

          {isEmployee && (
            <Card className="p-6">
              <div className="flex items-center gap-2">
                <Clock size={16} className="text-accent" />
                <h2 className="text-lg font-semibold text-ink">Jadwal berlaku</h2>
              </div>
              <p className="mt-0.5 text-xs text-ink-2">
                Snapshot jadwal saat absensi dicatat{schedule.schedule_scope === 'individual' ? ' • jadwal individual' : ''}
              </p>
              <div className="mt-5 grid grid-cols-2 gap-x-4 gap-y-4">
                <InfoItem label="Jam kerja">
                  {formatShiftRange(schedule.scheduled_start, schedule.scheduled_end)} {tzLabel(tz)}
                </InfoItem>
                <InfoItem label="Toleransi">{schedule.late_tolerance_minutes} menit</InfoItem>
                <InfoItem label="Batas terlambat">
                  {schedule.late_after} {tzLabel(tz)}
                </InfoItem>
                <InfoItem label="Zona waktu">{tzGmtLabel(tz)}</InfoItem>
              </div>
              <div className="mt-5 flex items-start gap-2 rounded-xl bg-card-alt px-3.5 py-3 text-[11px] leading-relaxed text-ink-3">
                <Lock size={13} className="mt-0.5 shrink-0" />
                Catatan absensi tidak dapat diubah langsung. Perubahan hanya melalui pengajuan koreksi yang disetujui
                Admin/HR.
              </div>
            </Card>
          )}

          {isManager && (
            <Card className="p-6">
              <div className="flex items-center gap-2">
                <ShieldAlert size={16} className="text-accent" />
                <h2 className="text-lg font-semibold text-ink">Batasan akses</h2>
              </div>
              <p className="mt-3 text-xs leading-relaxed text-ink-2">
                Manajer tidak dapat mengubah check-in, check-out, atau melakukan koreksi manual. Perubahan waktu absensi
                hanya melalui pengajuan koreksi tim dan keputusan Admin/HR.
              </p>
              {pendingCorrection && (
                <InfoNote tone="warn" className="mt-4">
                  Pengajuan sudah diajukan — menunggu keputusan Admin/HR untuk tanggal ini.
                </InfoNote>
              )}
              <p className="mt-3 text-[11px] text-ink-3">Data anggota tim lain tidak dapat diakses dari halaman ini.</p>
            </Card>
          )}
        </div>
      </div>

      <ManualCorrectionModal
        open={modalOpen}
        record={record}
        tz={tz}
        onClose={() => setModalOpen(false)}
        onSaved={() => {
          setModalOpen(false)
          detail.reload()
          show('Koreksi manual berhasil disimpan.')
        }}
      />
    </>
  )
}

function CorrectionStatusInline({ status }: { status: string }) {
  if (status === 'menunggu') return <Badge tone="warn">Menunggu Admin/HR</Badge>
  if (status === 'disetujui') return <Badge tone="ok">Disetujui</Badge>
  return <Badge tone="muted">Ditolak</Badge>
}

function proposedLabel(item: RecordDetail['corrections'][number]): string {
  if (item.problem_type === 'lupa_check_in') return 'Check-in'
  if (item.problem_type === 'lupa_check_out') return 'Check-out'
  if (item.problem_type === 'lainnya') return 'waktu'
  if (item.proposed_check_in_at && item.proposed_check_out_at) return 'Check-in & check-out'
  if (item.proposed_check_in_at) return 'Check-in'
  return 'Check-out'
}

function proposedTime(item: RecordDetail['corrections'][number], tz: string): string {
  if (item.problem_type === 'lainnya') return 'Tanpa waktu usulan'
  const times = [item.proposed_check_in_at, item.proposed_check_out_at]
    .filter((value): value is string => Boolean(value))
    .map((value) => formatTime(value, tz))
  if (times.length === 0) return 'Tidak diubah'
  return `${times.join(' / ')} ${tzLabel(tz)}`
}

function AuditEntry({ log, tz }: { log: AuditLogView; tz: string }) {
  const changes: string[] = []
  if (log.old_check_in_at || log.new_check_in_at) {
    const oldIn = log.old_check_in_at ? formatTime(log.old_check_in_at, tz) : '—'
    const newIn = log.new_check_in_at ? formatTime(log.new_check_in_at, tz) : '—'
    if (oldIn !== newIn) changes.push(`Check-in ${oldIn} → ${newIn}`)
  }
  if (log.old_check_out_at || log.new_check_out_at) {
    const oldOut = log.old_check_out_at ? formatTime(log.old_check_out_at, tz) : '—'
    const newOut = log.new_check_out_at ? formatTime(log.new_check_out_at, tz) : '—'
    if (oldOut !== newOut) changes.push(`Check-out ${oldOut} → ${newOut}`)
  }
  if (log.old_status !== log.new_status && log.new_status) {
    changes.push(
      `Status ${log.old_status ? statusLabel(log.old_status) : '—'} → ${statusLabel(log.new_status)}`,
    )
  }
  return (
    <div className="flex gap-3 rounded-xl border border-line/70 bg-card-alt/40 p-4">
      <span className="mt-0.5 flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-accent/12 text-accent">
        <Pencil size={14} />
      </span>
      <div className="min-w-0 flex-1">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <p className="text-[13px] font-semibold text-ink">
            {log.action === 'koreksi_manual' ? 'Koreksi manual' : 'Koreksi pengajuan'}
          </p>
          <span className="font-mono text-[10px] text-ink-3">
            {formatDateShort(log.created_at.slice(0, 10))} • {formatTimeDot(log.created_at, tz)}
          </span>
        </div>
        {changes.length > 0 && (
          <p className="mt-1.5 font-mono text-xs text-ink-2">{changes.join(' · ')}</p>
        )}
        <p className="mt-1 text-xs leading-relaxed text-ink-2">{log.reason}</p>
        <div className="mt-2.5 flex items-center gap-2">
          <Avatar name={log.actor.name} size="xs" />
          <span className="text-[11px] text-ink-3">
            {log.actor.name} • {roleLabel(log.actor.role)}
          </span>
        </div>
      </div>
    </div>
  )
}

function ManualCorrectionModal({
  open,
  record,
  tz,
  onClose,
  onSaved,
}: {
  open: boolean
  record: RecordDetail
  tz: string
  onClose: () => void
  onSaved: () => void
}) {
  const { profile } = useAuth()
  const [checkIn, setCheckIn] = useState('')
  const [checkOut, setCheckOut] = useState('')
  const [reason, setReason] = useState('')
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [fields, setFields] = useState<Record<string, string>>({})

  const currentIn = formatTime(record.attendance.check_in_at, tz)
  const currentOut = record.attendance.check_out_at ? formatTime(record.attendance.check_out_at, tz) : ''

  useEffect(() => {
    if (!open) return
    setCheckIn(currentIn)
    setCheckOut(currentOut)
    setReason('')
    setError(null)
    setFields({})
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open])

  const checkInChanged = checkIn !== currentIn
  const checkOutChanged = checkOut !== currentOut
  const nothingChanged = !checkInChanged && !checkOutChanged
  const previewStatus = !checkIn
    ? '—'
    : isLateCheckIn(checkIn, record.schedule.scheduled_start, record.schedule.late_tolerance_minutes)
      ? 'Terlambat'
      : 'Sudah check-in'
  const previewDuration = checkIn && checkOut && checkOut > checkIn ? durationFromHHMM(checkIn, checkOut) : null

  const summaryParts: string[] = []
  if (checkInChanged) summaryParts.push(`Check-in ${currentIn} → ${checkIn || '—'}`)
  if (checkOutChanged) summaryParts.push(`Check-out ${currentOut || '—'} → ${checkOut || '—'}`)

  const onSubmit = async (event: FormEvent) => {
    event.preventDefault()
    const next: Record<string, string> = {}
    if (!checkIn) next.check_in_at = 'Waktu check-in wajib diisi.'
    if (checkOut && checkIn && checkOut <= checkIn) next.check_out_at = 'Waktu check-out harus setelah check-in.'
    if (!reason.trim()) next.reason = 'Alasan wajib diisi.'
    else if (reason.trim().length > 1000) next.reason = 'Alasan maksimal 1000 karakter.'
    if (nothingChanged) next.general = 'Ubah minimal satu waktu absensi sebelum menyimpan.'
    setFields(next)
    if (Object.keys(next).length > 0) return

    setSaving(true)
    setError(null)
    try {
      await api.post('/attendance/manual-corrections', {
        employee_id: record.employee.id,
        work_date: record.attendance.work_date,
        check_in_at: toZonedISO(record.attendance.work_date, checkIn, tz),
        check_out_at: checkOut ? toZonedISO(record.attendance.work_date, checkOut, tz) : null,
        reason: reason.trim(),
      })
      onSaved()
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
      title="Koreksi manual"
      subtitle={`${record.employee.name} • ${formatDateLong(record.attendance.work_date)}`}
      icon={<Pencil size={17} />}
      width="lg"
    >
      <form onSubmit={onSubmit} noValidate className="flex flex-col gap-4">
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div className="flex h-11 items-center gap-2.5 rounded-lg bg-card-alt px-3.5 text-xs text-ink-2">
            <UserRound size={14} className="text-ink-3" /> Karyawan <span className="font-semibold text-ink">{record.employee.name}</span>
          </div>
          <div className="flex h-11 items-center gap-2.5 rounded-lg bg-card-alt px-3.5 text-xs text-ink-2">
            <Clock size={14} className="text-ink-3" /> Tanggal kerja{' '}
            <span className="font-semibold text-ink">{formatDateLong(record.attendance.work_date)}</span>
          </div>
        </div>

        <div className="flex items-center justify-between">
          <p className="text-sm font-semibold text-ink">Waktu absensi</p>
          <span className="font-mono text-[10px] tracking-[0.6px] text-ink-3 uppercase">Status dihitung otomatis</span>
        </div>

        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <div>
            <div className="mb-1.5 flex items-center justify-between">
              <span className="text-xs text-ink-2">Check-in</span>
              <span className={cx('text-[11px] font-medium', checkInChanged ? 'text-accent' : 'text-ink-3')}>
                {checkInChanged ? 'Diubah' : 'Tetap'}
              </span>
            </div>
            <div className="relative">
              <Clock size={15} className="pointer-events-none absolute top-1/2 left-3.5 -translate-y-1/2 text-ink-3" />
              <Input
                type="time"
                value={checkIn}
                onChange={(event) => setCheckIn(event.target.value)}
                invalid={Boolean(fields.check_in_at) || Boolean(fields.general)}
                className="!h-12 pr-14 pl-10 font-mono"
              />
              <span className="pointer-events-none absolute top-1/2 right-3.5 -translate-y-1/2 font-mono text-[10px] text-ink-3">
                {tzLabel(tz)}
              </span>
            </div>
            <p className="mt-1.5 text-[11px] text-ink-3">Nilai saat ini {currentIn}</p>
            {fields.check_in_at && <p className="mt-1 text-xs text-danger">{fields.check_in_at}</p>}
          </div>
          <div>
            <div className="mb-1.5 flex items-center justify-between">
              <span className="text-xs text-ink-2">Check-out</span>
              <span className="flex items-center gap-2">
                {checkOut && (
                  <button
                    type="button"
                    onClick={() => setCheckOut('')}
                    className="text-[11px] text-ink-3 underline-offset-2 hover:text-ink hover:underline"
                  >
                    Kosongkan
                  </button>
                )}
                <span className={cx('text-[11px] font-medium', checkOutChanged ? 'text-accent' : 'text-ink-3')}>
                  {checkOutChanged ? 'Diubah' : 'Tetap'}
                </span>
              </span>
            </div>
            <div className="relative">
              <Clock size={15} className="pointer-events-none absolute top-1/2 left-3.5 -translate-y-1/2 text-ink-3" />
              <Input
                type="time"
                value={checkOut}
                onChange={(event) => setCheckOut(event.target.value)}
                invalid={Boolean(fields.check_out_at)}
                className={cx('!h-12 pr-14 pl-10 font-mono', checkOutChanged && 'border-accent/60')}
              />
              <span className="pointer-events-none absolute top-1/2 right-3.5 -translate-y-1/2 font-mono text-[10px] text-ink-3">
                {tzLabel(tz)}
              </span>
            </div>
            <p className="mt-1.5 text-[11px] text-ink-3">Nilai saat ini {currentOut || 'belum tercatat'}</p>
            {fields.check_out_at && <p className="mt-1 text-xs text-danger">{fields.check_out_at}</p>}
          </div>
        </div>

        {(fields.general || error) && (
          <InfoNote tone="warn">{fields.general ?? error}</InfoNote>
        )}

        <div className="flex items-start gap-2.5 rounded-xl bg-accent/10 px-4 py-3 text-xs text-accent">
          <Pencil size={14} className="mt-0.5 shrink-0" />
          <span>
            Akan disimpan:{' '}
            <span className="font-semibold">
              {summaryParts.length > 0 ? summaryParts.join(' • ') : 'Tidak ada perubahan waktu'}
            </span>
          </span>
        </div>

        <div className="rounded-xl bg-card-alt px-4 py-3.5">
          <div className="flex items-center justify-between">
            <span className="mono-label">Status &amp; durasi otomatis</span>
            <span className="flex items-center gap-1.5 text-[10px] text-ink-3">
              <Lock size={11} /> Tidak dapat diubah
            </span>
          </div>
          <div className="mt-2.5 flex flex-wrap items-center gap-3">
            <StatusBadge status={previewStatus === 'Terlambat' ? 'terlambat' : previewStatus === 'Sudah check-in' ? 'sudah_check_in' : 'belum_check_in'} />
            <span className="text-xs text-ink-2">
              Durasi kerja <span className="font-semibold text-ink">{previewDuration ?? '—'}</span>
            </span>
          </div>
        </div>

        <Field
          label="Alasan koreksi"
          required
          error={fields.reason}
          aside={<span className="font-mono text-[10px] text-ink-3">{reason.trim().length}/1000</span>}
        >
          <Textarea
            value={reason}
            onChange={(event) => setReason(event.target.value)}
            placeholder="Tuliskan alasan koreksi, mis. konfirmasi jam pulang dengan atasan tim."
            invalid={Boolean(fields.reason)}
            maxLength={1000}
          />
        </Field>
        <p className="-mt-2 text-[11px] text-ink-3">
          Tersimpan di audit trail bersama nama Anda dan waktu perubahan.
        </p>

        <div className="flex flex-wrap items-center justify-between gap-3 border-t border-line pt-4">
          <span className="flex items-center gap-2 text-[11px] text-ink-3">
            <UserRound size={13} /> Pelaku: {profile?.name} • dicatat {nowTimeInTz(tz)} {tzLabel(tz)}
          </span>
          <div className="flex items-center gap-3">
            <Button variant="secondary" onClick={onClose}>
              Batal
            </Button>
            <Button type="submit" loading={saving} icon={<Pencil size={14} />}>
              Simpan koreksi
            </Button>
          </div>
        </div>
        <p className="flex items-center gap-1.5 text-[11px] text-ink-3">
          <ClipboardList size={12} /> {formatDateMedium(record.attendance.work_date)} • {record.employee.email}
        </p>
      </form>
    </Modal>
  )
}
