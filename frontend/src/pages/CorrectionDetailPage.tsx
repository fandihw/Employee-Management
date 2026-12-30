import { useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import {
  ArrowLeft,
  ArrowRight,
  CheckCircle2,
  ClipboardList,
  FileText,
  MessageSquareText,
  Pencil,
  ShieldCheck,
  XCircle,
} from 'lucide-react'
import { api, ApiError, errorMessage } from '../lib/api'
import { useAuth } from '../lib/auth'
import { useAsync } from '../lib/hooks'
import {
  correctionCode,
  correctionStatusLabel,
  formatDateLong,
  formatDateTimeShort,
  formatShiftRange,
  formatTime,
  isLateCheckIn,
  problemLabel,
  roleLabel,
  tzLabel,
} from '../lib/format'
import type {
  CorrectionView,
  EmployeeView,
  HistoriesView,
  HistoryEntry,
  RecordDetail,
} from '../lib/types'
import {
  AccountStatusBadge,
  Avatar,
  Badge,
  Breadcrumb,
  Button,
  Card,
  CorrectionStatusBadge,
  ErrorState,
  Field,
  InfoItem,
  InfoNote,
  LoadingBlock,
  Textarea,
  useToast,
} from '../components/ui'
import { useShell } from '../layouts/AppShell'

export function CorrectionDetailPage() {
  const { id } = useParams<{ id: string }>()
  const { profile, timezone } = useAuth()
  const { refreshPending } = useShell()
  const { show } = useToast()
  const navigate = useNavigate()
  const role = profile?.role ?? 'karyawan'
  const isAdmin = role === 'admin_hr'
  const isManager = role === 'manajer'
  const isEmployee = role === 'karyawan'

  const correction = useAsync((signal) => api.get<CorrectionView>(`/corrections/${id}`, undefined, signal), [id])
  const histories = useAsync(
    (signal) => api.get<HistoriesView>(`/corrections/${id}/histories`, undefined, signal),
    [id],
  )
  const attendanceId = correction.data?.current_attendance?.id
  const record = useAsync(
    (signal) =>
      attendanceId
        ? api.get<RecordDetail>(`/attendance/records/${attendanceId}`, undefined, signal).catch(() => null)
        : Promise.resolve(null),
    [attendanceId],
  )
  const employeeDetail = useAsync(
    (signal) =>
      isAdmin && correction.data
        ? api.get<EmployeeView>(`/employees/${correction.data.employee.id}`, undefined, signal).catch(() => null)
        : Promise.resolve(null),
    [isAdmin, correction.data?.employee.id],
  )

  const [note, setNote] = useState('')
  const [submitting, setSubmitting] = useState<'approve' | 'reject' | null>(null)
  const [actionError, setActionError] = useState<string | null>(null)
  const [noteError, setNoteError] = useState<string | null>(null)

  const tz = record.data?.schedule.timezone ?? timezone

  if (correction.error) {
    return (
      <>
        <Breadcrumb items={[{ label: 'Pengajuan Koreksi', to: '/app/corrections' }, { label: 'Detail pengajuan' }]} />
        <ErrorState message={errorMessage(correction.error)} onRetry={correction.reload} />
        <Button className="mt-4" variant="secondary" icon={<ArrowLeft size={15} />} onClick={() => navigate('/app/corrections')}>
          Kembali
        </Button>
      </>
    )
  }

  if ((correction.loading && !correction.data) || !correction.data) {
    return <LoadingBlock rows={10} />
  }

  const data = correction.data
  const currentAttendance = data.current_attendance
  const recordData = record.data
  const pending = data.status === 'menunggu'
  const employeeTeamName =
    employeeDetail.data?.team?.name ?? (isManager || isEmployee ? profile?.team?.name : null) ?? '—'
  const managerName = employeeDetail.data?.manager?.name ?? (isManager ? profile?.name : null) ?? null
  const shownAttendanceIn = recordData?.attendance.check_in_at ?? currentAttendance?.check_in_at ?? null
  const shownAttendanceOut = recordData?.attendance.check_out_at ?? currentAttendance?.check_out_at ?? null
  const shownStatus = recordData?.attendance.status ?? currentAttendance?.status ?? null
  const lateAfter = recordData?.schedule.late_after ?? null

  const submitDecision = async (decision: 'approve' | 'reject') => {
    setActionError(null)
    setNoteError(null)
    if (decision === 'reject' && !note.trim()) {
      setNoteError('Catatan keputusan wajib diisi untuk penolakan.')
      return
    }
    setSubmitting(decision)
    try {
      await api.post<CorrectionView>(`/corrections/${data.id}/decision`, {
        decision,
        decision_note: note.trim() ? note.trim() : undefined,
      })
      setNote('')
      show(decision === 'approve' ? 'Pengajuan disetujui. Catatan absensi telah diperbarui.' : 'Pengajuan ditolak.')
      correction.reload()
      histories.reload()
      record.reload()
      refreshPending()
    } catch (err) {
      if (err instanceof ApiError && err.fields?.decision_note) setNoteError(err.fields.decision_note)
      setActionError(errorMessage(err))
      correction.reload()
      histories.reload()
    } finally {
      setSubmitting(null)
    }
  }

  const proposedSingle =
    data.problem_type === 'lupa_check_in'
      ? { label: 'Check-in', value: data.proposed_check_in_at, kind: 'in' as const }
      : data.problem_type === 'lupa_check_out'
        ? { label: 'Check-out', value: data.proposed_check_out_at, kind: 'out' as const }
        : null

  const historyItems = histories.data?.items ?? []
  const decisionCount = historyItems.filter((item) => item.action === 'approved' || item.action === 'rejected').length

  return (
    <>
      <Breadcrumb items={[{ label: 'Pengajuan Koreksi', to: '/app/corrections' }, { label: 'Detail pengajuan' }]} />

      <div className="mb-6 flex flex-wrap items-start justify-between gap-4">
        <div className="flex min-w-0 items-start gap-4">
          <Avatar name={data.employee.name} size="xl" />
          <div className="min-w-0">
            <div className="flex flex-wrap items-center gap-3">
              <h1 className="text-2xl font-bold tracking-[-0.4px] text-ink">{problemLabel(data.problem_type)}</h1>
              <CorrectionStatusBadge status={data.status} />
            </div>
            <p className="mt-1 text-sm text-ink-2">
              {data.employee.name} • {employeeTeamName} • diajukan {formatDateTimeShort(data.created_at, tz)}
            </p>
          </div>
        </div>
        <div className="flex flex-wrap items-center gap-3">
          {(isAdmin || isManager) &&
            (currentAttendance ? (
              <Link to={`/app/attendance/${currentAttendance.id}`}>
                <Button variant="secondary" icon={<FileText size={15} />}>
                  Buka Data Absensi
                </Button>
              </Link>
            ) : (
              <Button variant="secondary" disabled icon={<FileText size={15} />}>
                Belum ada data absensi
              </Button>
            ))}
          {isManager && pending && data.employee.id !== profile?.id && (
            <Link to={`/app/corrections/${data.id}/edit`}>
              <Button icon={<Pencil size={14} />}>Ubah pengajuan</Button>
            </Link>
          )}
          {!pending && !isEmployee && (
            <Badge tone="muted" className="!h-9 !rounded-lg !px-3.5">
              Sudah diputuskan • tidak dapat diubah
            </Badge>
          )}
        </div>
      </div>

      <div className="grid grid-cols-1 gap-5 xl:grid-cols-[minmax(0,1fr)_360px]">
        <div className="flex flex-col gap-5">
          <Card className="p-6">
            <div className="flex flex-wrap items-start justify-between gap-2">
              <h2 className="text-lg font-semibold text-ink">Alasan &amp; usulan</h2>
              <span className="font-mono text-[11px] text-ink-3">{correctionCode(data.id)}</span>
            </div>

            <p className="mt-4 text-[15px] leading-relaxed font-medium text-ink">“{data.reason}”</p>
            <div className="mt-3 flex items-center gap-2">
              <Avatar name={data.created_by.name} size="xs" />
              <span className="text-xs text-ink-3">
                {data.created_by.id === data.employee.id ? data.created_by.name : `${data.created_by.name} untuk ${data.employee.name}`} •{' '}
                {formatDateTimeShort(data.created_at, tz)}
              </span>
            </div>

            <div className="mt-5 grid grid-cols-1 gap-3 sm:grid-cols-2">
              <div className="rounded-xl bg-card-alt p-4">
                <p className="mono-label">
                  {proposedSingle
                    ? `${proposedSingle.label} ${pending ? 'saat pengajuan' : 'saat ini'}`
                    : pending
                      ? 'Waktu absensi saat pengajuan'
                      : 'Waktu absensi saat ini'}
                </p>
                {proposedSingle ? (
                  (() => {
                    const currentValue =
                      proposedSingle.kind === 'in' ? shownAttendanceIn : shownAttendanceOut
                    return (
                      <>
                        <p className="mt-2 text-2xl font-bold text-ink">
                          {currentValue ? formatTime(currentValue, tz) : '—'}
                        </p>
                        <p className="mt-1 text-xs text-ink-3">
                          {currentValue
                            ? proposedSingle.kind === 'in'
                              ? 'Check-in tercatat'
                              : 'Check-out tercatat'
                            : 'Belum tercatat'}
                        </p>
                      </>
                    )
                  })()
                ) : (
                  <div className="mt-2 flex gap-6">
                    <div>
                      <p className="text-lg font-bold text-ink">{shownAttendanceIn ? formatTime(shownAttendanceIn, tz) : '—'}</p>
                      <p className="text-[11px] text-ink-3">Check-in</p>
                    </div>
                    <div>
                      <p className="text-lg font-bold text-ink">{shownAttendanceOut ? formatTime(shownAttendanceOut, tz) : '—'}</p>
                      <p className="text-[11px] text-ink-3">Check-out</p>
                    </div>
                  </div>
                )}
              </div>
              <div className="rounded-xl bg-card-alt p-4">
                <p className="mono-label">Usulan {data.created_by.id === data.employee.id ? 'karyawan' : 'pengajuan'}</p>
                {data.problem_type === 'lainnya' ? (
                  <p className="mt-2 text-lg font-bold text-ink">Tanpa waktu usulan</p>
                ) : proposedSingle ? (
                  <>
                    <p className="mt-2 text-2xl font-bold text-accent">
                      {proposedSingle.value ? formatTime(proposedSingle.value, tz) : '—'}
                    </p>
                    <p className="mt-1 text-xs text-ink-3">
                      {proposedSingle.value ? `${proposedSingle.label} • ${tzLabel(tz)}` : 'Belum diisi'}
                    </p>
                  </>
                ) : (
                  <div className="mt-2 flex gap-6">
                    <div>
                      <p className="text-lg font-bold text-accent">
                        {data.proposed_check_in_at ? formatTime(data.proposed_check_in_at, tz) : '—'}
                      </p>
                      <p className="text-[11px] text-ink-3">Check-in{data.proposed_check_in_at ? ` • ${tzLabel(tz)}` : ''}</p>
                    </div>
                    <div>
                      <p className="text-lg font-bold text-accent">
                        {data.proposed_check_out_at ? formatTime(data.proposed_check_out_at, tz) : '—'}
                      </p>
                      <p className="text-[11px] text-ink-3">Check-out{data.proposed_check_out_at ? ` • ${tzLabel(tz)}` : ''}</p>
                    </div>
                  </div>
                )}
              </div>
            </div>
          </Card>

          <Card className="p-6">
            <div className="flex flex-wrap items-start justify-between gap-3">
              <h2 className="text-lg font-semibold text-ink">Data absensi saat ini</h2>
              <div className="flex flex-wrap items-center gap-2">
                {shownStatus && <StatusChip status={shownStatus} />}
                {pending && shownStatus && <Badge tone="warn">Menunggu koreksi</Badge>}
              </div>
            </div>

            {!recordData && !currentAttendance ? (
              <InfoNote className="mt-4">
                Belum ada catatan absensi untuk karyawan ini pada {formatDateLong(data.work_date)}.
              </InfoNote>
            ) : (
              <>
                <div className="mt-5 grid grid-cols-1 gap-5 sm:grid-cols-3">
                  <div>
                    <p className="mono-label">Tanggal</p>
                    <p className="mt-1.5 text-sm font-semibold text-ink">{formatDateLong(data.work_date)}</p>
                    <p className="mt-0.5 text-[11px] text-ink-3">Tanggal kerja</p>
                  </div>
                  <div>
                    <p className="mono-label">Check-in</p>
                    <p className="mt-1.5 text-2xl font-bold text-ink">
                      {shownAttendanceIn ? formatTime(shownAttendanceIn, tz) : '—'}
                    </p>
                    <p className="mt-0.5 text-[11px] text-ink-3">
                      {shownAttendanceIn
                        ? lateAfter &&
                          recordData &&
                          isLateCheckIn(
                            formatTime(shownAttendanceIn, tz),
                            recordData.schedule.scheduled_start,
                            recordData.schedule.late_tolerance_minutes,
                          )
                          ? `Lewat batas ${lateAfter}`
                          : 'Dalam toleransi'
                        : 'Belum tercatat'}
                    </p>
                  </div>
                  <div>
                    <p className="mono-label">Check-out</p>
                    <p className="mt-1.5 text-2xl font-bold text-ink">
                      {shownAttendanceOut ? formatTime(shownAttendanceOut, tz) : '—'}
                    </p>
                    <p className="mt-0.5 text-[11px] text-ink-3">
                      {shownAttendanceOut ? (recordData?.attendance.has_correction ? 'Dikoreksi' : 'Tercatat') : 'Belum tercatat'}
                    </p>
                  </div>
                </div>
                <div className="mt-5 grid grid-cols-1 gap-x-6 gap-y-4 border-t border-line pt-5 sm:grid-cols-2 lg:grid-cols-4">
                  <InfoItem label="Status">
                    {shownStatus ? <StatusChip status={shownStatus} /> : '—'}
                    {data.status === 'disetujui' && (
                      <span className="mt-1 block text-[11px] text-ink-3">Dari pengajuan disetujui</span>
                    )}
                  </InfoItem>
                  <InfoItem label="Sumber">
                    {recordData
                      ? recordData.attendance.source === 'web'
                        ? 'Web'
                        : recordData.attendance.source === 'koreksi_manual'
                          ? 'Web + koreksi manual'
                          : 'Web + pengajuan disetujui'
                      : '—'}
                  </InfoItem>
                  <InfoItem label="Jadwal">
                    {recordData
                      ? `${formatShiftRange(recordData.schedule.scheduled_start, recordData.schedule.scheduled_end)} ${tzLabel(tz)}`
                      : '—'}
                  </InfoItem>
                  <InfoItem label="Koreksi terakhir">
                    {data.status !== 'menunggu' && data.decided_at ? formatDateTimeShort(data.decided_at, tz) : '—'}
                  </InfoItem>
                </div>
              </>
            )}
          </Card>

          <Card className="p-6">
            <div className="flex flex-wrap items-start justify-between gap-2">
              <h2 className="text-lg font-semibold text-ink">Riwayat pengajuan</h2>
              <span className="text-xs text-ink-3">
                {historyItems.length} langkah • {decisionCount} keputusan
              </span>
            </div>
            {histories.loading && !histories.data ? (
              <LoadingBlock className="mt-4" rows={3} />
            ) : historyItems.length === 0 ? (
              <p className="mt-3 text-xs text-ink-3">Belum ada riwayat.</p>
            ) : (
              <ol className="mt-5 flex flex-col">
                {historyItems.map((item, index) => (
                  <HistoryStep
                    key={item.id}
                    item={item}
                    correction={data}
                    tz={tz}
                    last={index === historyItems.length - 1}
                  />
                ))}
              </ol>
            )}
          </Card>
        </div>

        <div className="flex flex-col gap-5">
          {!isEmployee && (
            <Card className="p-6">
              <div className="flex items-start justify-between gap-3">
                <h2 className="text-lg font-semibold text-ink">Pemohon</h2>
                {isAdmin && (
                  <Link
                    to={`/app/people/${data.employee.id}`}
                    className="text-xs font-semibold text-accent hover:text-accent-hover"
                  >
                    Lihat profil
                  </Link>
                )}
              </div>
              <div className="mt-4 flex items-center gap-3">
                <Avatar name={data.employee.name} size="lg" />
                <div className="min-w-0">
                  <p className="truncate text-sm font-semibold text-ink">{data.employee.name}</p>
                  <p className="truncate text-xs text-ink-3">{data.employee.email}</p>
                </div>
              </div>
              <div className="mt-5 grid grid-cols-2 gap-x-4 gap-y-4">
                <InfoItem label="Tim">{employeeTeamName}</InfoItem>
                <InfoItem label="Manajer">{managerName ?? '—'}</InfoItem>
                <InfoItem label="Role">{roleLabel(data.employee.role)}</InfoItem>
                <InfoItem label="Status akun">
                  {employeeDetail.data?.status ? (
                    <AccountStatusBadge status={employeeDetail.data.status} />
                  ) : (
                    '—'
                  )}
                </InfoItem>
              </div>
            </Card>
          )}

          {isAdmin && pending && (
            <Card className="p-6">
              <div className="flex items-center justify-between gap-3">
                <h2 className="text-lg font-semibold text-ink">Keputusan</h2>
                <Badge tone="warn" className="!h-7 !px-3">Menunggu</Badge>
              </div>
              <div className="mt-4 flex items-center gap-3">
                <Avatar name={managerName ?? data.employee.name} size="md" />
                <div className="min-w-0">
                  <p className="truncate text-[13px] font-semibold text-ink">{managerName ?? 'Manajer tim'}</p>
                  <p className="truncate text-[11px] text-ink-3">Manajer {employeeTeamName} • Peninjau utama</p>
                </div>
              </div>
              <p className="mt-3 text-xs leading-relaxed text-ink-2">
                Manajer adalah peninjau utama untuk anggota tim. Admin/HR dapat mengambil keputusan sesuai kebijakan
                organisasi.
              </p>

              <div className="mt-5">
                <Field
                  label="Catatan keputusan (opsional)"
                  error={noteError ?? undefined}
                  hint="Wajib diisi jika menolak pengajuan."
                  aside={<span className="font-mono text-[10px] text-ink-3">{note.trim().length}/1000</span>}
                >
                  <Textarea
                    value={note}
                    onChange={(event) => setNote(event.target.value)}
                    placeholder="Tuliskan dasar keputusan…"
                    invalid={Boolean(noteError)}
                    maxLength={1000}
                  />
                </Field>
              </div>

              {actionError && <InfoNote tone="warn" className="mt-4">{actionError}</InfoNote>}

              <div className="mt-4 grid grid-cols-2 gap-3">
                <Button
                  loading={submitting === 'approve'}
                  disabled={submitting !== null}
                  onClick={() => submitDecision('approve')}
                  icon={<CheckCircle2 size={15} />}
                >
                  Setujui
                </Button>
                <Button
                  variant="danger"
                  loading={submitting === 'reject'}
                  disabled={submitting !== null}
                  onClick={() => submitDecision('reject')}
                  icon={<XCircle size={15} />}
                >
                  Tolak
                </Button>
              </div>
              <p className="mt-3 text-[11px] leading-relaxed text-ink-3">
                Jika Admin/HR mengambil keputusan, nama, waktu, dan catatan tercatat sebagai keputusan Admin/HR.
              </p>
            </Card>
          )}

          {!pending && (
            <Card className="p-6">
              <div className="flex items-center justify-between gap-3">
                <h2 className="text-lg font-semibold text-ink">Keputusan Admin/HR</h2>
                <CorrectionStatusBadge status={data.status} />
              </div>
              <div className="mt-4 flex items-center gap-3">
                <Avatar name={data.reviewed_by?.name ?? 'Admin HR'} size="md" />
                <div className="min-w-0">
                  <p className="truncate text-[13px] font-semibold text-ink">{data.reviewed_by?.name ?? 'Admin/HR'}</p>
                  <p className="truncate text-[11px] text-ink-3">
                    {data.reviewed_by ? roleLabel(data.reviewed_by.role) : 'Admin / HR'}
                    {data.decided_at ? ` • ${formatDateTimeShort(data.decided_at, tz)}` : ''}
                  </p>
                </div>
              </div>
              <p className="mono-label mt-5">Catatan keputusan</p>
              <p className="mt-1.5 text-sm leading-relaxed text-ink">
                {data.decision_note || (data.status === 'disetujui' ? 'Disetujui tanpa catatan tambahan.' : 'Ditolak tanpa catatan tambahan.')}
              </p>
              <div className="mt-5 rounded-xl bg-card-alt p-4">
                <p className="mono-label">Tindak lanjut sistem</p>
                <ul className="mt-3 flex flex-col gap-2.5">
                  {data.status === 'disetujui' ? (
                    <>
                      <FollowUpItem>Catatan absensi diperbarui otomatis</FollowUpItem>
                      <FollowUpItem>
                        Status dihitung ulang menjadi {shownStatus === 'terlambat' ? 'Terlambat' : shownStatus === 'sudah_check_in' ? 'Sudah check-in' : 'sesuai jadwal'}
                      </FollowUpItem>
                    </>
                  ) : (
                    <FollowUpItem>Catatan absensi tidak diubah</FollowUpItem>
                  )}
                  <FollowUpItem>Keputusan tercatat atas nama {data.reviewed_by?.name ?? 'Admin/HR'}</FollowUpItem>
                </ul>
              </div>
              {!isEmployee && (
                <p className="mt-4 text-[11px] leading-relaxed text-ink-3">
                  Pengajuan yang sudah diputuskan tidak dapat diubah. Tidak ada aksi hapus atau persetujuan dari
                  Manajer.
                </p>
              )}
            </Card>
          )}

          {isManager && pending && (
            <Card className="p-6">
              <div className="flex items-center justify-between gap-3">
                <h2 className="text-lg font-semibold text-ink">Keputusan Admin/HR</h2>
                <Badge tone="warn" className="!h-7 !px-3">Menunggu</Badge>
              </div>
              <p className="mt-3 text-xs leading-relaxed text-ink-2">
                {data.employee.id === profile?.id
                  ? 'Ini pengajuan pribadi Anda. Pengajuan pribadi Manajer tidak dapat diubah; keputusan tetap menjadi kewenangan Admin/HR.'
                  : 'Manajer adalah peninjau utama untuk anggota tim. Keputusan akhir tetap menjadi kewenangan Admin/HR.'}
              </p>
              {data.employee.id !== profile?.id && (
                <div className="mt-4 flex items-start gap-2 rounded-xl bg-card-alt px-3.5 py-3 text-[11px] leading-relaxed text-ink-3">
                  <ShieldCheck size={14} className="mt-0.5 shrink-0 text-accent" />
                  Anda masih dapat mengubah pengajuan ini selama status Menunggu. Pengajuan yang sudah diputuskan tidak
                  dapat diubah dan tidak dapat dihapus.
                </div>
              )}
            </Card>
          )}

          {isEmployee && (
            <Card className="p-6">
              <div className="flex items-center gap-2">
                <MessageSquareText size={16} className="text-accent" />
                <h2 className="text-lg font-semibold text-ink">Informasi</h2>
              </div>
              <p className="mt-3 text-xs leading-relaxed text-ink-2">
                {pending
                  ? 'Pengajuan Anda sedang menunggu keputusan Admin/HR. Anda tidak dapat mengubah pengajuan yang sudah dikirim.'
                  : 'Pengajuan sudah diputuskan. Perubahan catatan absensi hanya berlaku bila pengajuan disetujui Admin/HR.'}
              </p>
              {currentAttendance && (
                <Link
                  to={`/app/attendance/${currentAttendance.id}`}
                  className="focus-ring mt-4 flex h-10 items-center justify-center gap-2 rounded-lg border border-line bg-card-alt text-xs font-semibold text-ink transition-colors hover:border-accent/40"
                >
                  Lihat catatan absensi <ArrowRight size={14} className="text-accent" />
                </Link>
              )}
            </Card>
          )}
        </div>
      </div>
    </>
  )
}

function StatusChip({ status }: { status: string }) {
  if (status === 'terlambat') return <Badge tone="warn" dot>Terlambat</Badge>
  if (status === 'sudah_check_in') return <Badge tone="ok" dot>Sudah check-in</Badge>
  return <Badge tone="muted" dot>Belum check-in</Badge>
}

function FollowUpItem({ children }: { children: React.ReactNode }) {
  return (
    <li className="flex items-start gap-2 text-xs text-ink-2">
      <CheckCircle2 size={13} className="mt-0.5 shrink-0 text-ok" />
      {children}
    </li>
  )
}

function HistoryStep({
  item,
  correction,
  tz,
  last,
}: {
  item: HistoryEntry
  correction: CorrectionView
  tz: string
  last: boolean
}) {
  const icon =
    item.action === 'created' ? (
      <ClipboardList size={14} />
    ) : item.action === 'updated' ? (
      <Pencil size={13} />
    ) : item.action === 'approved' ? (
      <CheckCircle2 size={14} />
    ) : (
      <XCircle size={14} />
    )
  const tone =
    item.action === 'approved'
      ? 'bg-[#10B981]/12 text-ok'
      : item.action === 'rejected'
        ? 'bg-[#F87171]/12 text-danger'
        : item.action === 'updated'
          ? 'bg-[#F5B731]/12 text-warn'
          : 'bg-accent/12 text-accent'

  const label =
    item.action === 'created'
      ? `Diajukan oleh ${item.actor.name}`
      : item.action === 'updated'
        ? `Diubah oleh ${item.actor.name}`
        : item.action === 'approved'
          ? `Disetujui oleh ${item.actor.name} (${roleLabel(item.actor.role)})`
          : `Ditolak oleh ${item.actor.name} (${roleLabel(item.actor.role)})`

  return (
    <li className="relative flex gap-3 pb-5 last:pb-0">
      {!last && <span className="absolute top-9 left-[15px] h-[calc(100%-30px)] w-px bg-line" />}
      <span className={`mt-0.5 flex h-8 w-8 shrink-0 items-center justify-center rounded-lg ${tone}`}>{icon}</span>
      <div className="min-w-0 flex-1">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <p className="text-[13px] font-semibold text-ink">{label}</p>
          <span className="font-mono text-[10px] text-ink-3">{formatDateTimeShort(item.created_at, tz)}</span>
        </div>
        <p className="mt-1 text-xs leading-relaxed text-ink-2">{describeHistory(item, correction, tz)}</p>
      </div>
    </li>
  )
}

function describeHistory(item: HistoryEntry, correction: CorrectionView, tz: string): string {
  const changes = item.changes as
    | { before?: Record<string, unknown>; after?: Record<string, unknown> }
    | null
    | undefined
  if (item.action === 'created') {
    const who =
      item.actor.id === correction.employee.id
        ? correction.employee.name
        : `${item.actor.name} untuk ${correction.employee.name}`
    return `Pengajuan koreksi ${problemLabel(correction.problem_type)} dibuat oleh ${who}.`
  }
  if (item.action === 'updated' && changes?.before && changes?.after) {
    const parts: string[] = []
    const before = changes.before
    const after = changes.after
    const describeTime = (value: unknown) =>
      typeof value === 'string' && value ? formatTime(value, tz) : '—'
    if (before.problem_type !== after.problem_type) {
      parts.push(
        `Jenis masalah ${problemLabel(String(before.problem_type ?? ''))} → ${problemLabel(String(after.problem_type ?? ''))}`,
      )
    }
    if (before.proposed_check_in_at !== after.proposed_check_in_at) {
      parts.push(`Usulan check-in ${describeTime(before.proposed_check_in_at)} → ${describeTime(after.proposed_check_in_at)}`)
    }
    if (before.proposed_check_out_at !== after.proposed_check_out_at) {
      parts.push(`Usulan check-out ${describeTime(before.proposed_check_out_at)} → ${describeTime(after.proposed_check_out_at)}`)
    }
    if (before.reason !== after.reason) parts.push('Alasan diperbarui')
    return parts.length > 0 ? `${parts.join('; ')}.` : 'Pengajuan diperbarui.'
  }
  if (item.action === 'approved') {
    return `Disetujui oleh ${item.actor.name} (${roleLabel(item.actor.role)}). Catatan absensi diperbarui.`
  }
  if (item.action === 'rejected') {
    return `Ditolak oleh ${item.actor.name} (${roleLabel(item.actor.role)}). Catatan absensi tidak diubah.`
  }
  return historyActionFallback(item.action)
}

function historyActionFallback(action: string): string {
  return action === 'updated' ? 'Pengajuan diperbarui.' : correctionStatusLabel(action)
}
