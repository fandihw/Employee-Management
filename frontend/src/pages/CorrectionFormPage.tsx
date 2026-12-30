import { useEffect, useMemo, useState, type FormEvent } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { ArrowLeft, Info, Send, UserRound } from 'lucide-react'
import { api, ApiError, errorMessage } from '../lib/api'
import { useAuth } from '../lib/auth'
import { useAsync } from '../lib/hooks'
import {
  formatDateLong,
  formatDayDateTime,
  formatTime,
  roleLabel,
  toZonedISO,
  todayInTz,
  tzLabel,
} from '../lib/format'
import type { CorrectionView, MemberList, ProblemType } from '../lib/types'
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
  PageHeading,
  Select,
  Textarea,
  useToast,
} from '../components/ui'
import { useShell } from '../layouts/AppShell'

const PROBLEM_OPTIONS: Array<{ value: ProblemType; label: string }> = [
  { value: 'lupa_check_in', label: 'Lupa check-in' },
  { value: 'lupa_check_out', label: 'Lupa check-out' },
  { value: 'waktu_tercatat_keliru', label: 'Waktu tercatat keliru' },
  { value: 'lainnya', label: 'Lainnya' },
]

export function CorrectionFormPage({ edit = false }: { edit?: boolean }) {
  const { id } = useParams<{ id: string }>()
  const navigate = useNavigate()
  const { profile, timezone } = useAuth()
  const { refreshPending } = useShell()
  const { show } = useToast()
  const role = profile?.role ?? 'karyawan'
  const isManager = role === 'manajer'
  const today = todayInTz(timezone)

  const existing = useAsync(
    (signal) =>
      edit && id ? api.get<CorrectionView>(`/corrections/${id}`, undefined, signal) : Promise.resolve(null),
    [edit, id],
  )
  const members = useAsync(
    (signal) =>
      isManager && !edit
        ? api.get<MemberList>('/team-members', { per_page: 100 }, signal)
        : Promise.resolve(null),
    [isManager, edit],
  )

  const [employeeId, setEmployeeId] = useState('')
  const [workDate, setWorkDate] = useState('')
  const [problemType, setProblemType] = useState<ProblemType | ''>('')
  const [proposedIn, setProposedIn] = useState('')
  const [proposedOut, setProposedOut] = useState('')
  const [reason, setReason] = useState('')
  const [submitting, setSubmitting] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [fields, setFields] = useState<Record<string, string>>({})
  const [initialized, setInitialized] = useState(false)

  useEffect(() => {
    if (edit && existing.data && !initialized) {
      const data = existing.data
      setEmployeeId(data.employee.id)
      setWorkDate(data.work_date)
      setProblemType(data.problem_type)
      setProposedIn(data.proposed_check_in_at ? formatTime(data.proposed_check_in_at, timezone) : '')
      setProposedOut(data.proposed_check_out_at ? formatTime(data.proposed_check_out_at, timezone) : '')
      setReason(data.reason)
      setInitialized(true)
    }
  }, [edit, existing.data, initialized, timezone])

  const activeMembers = useMemo(
    () => (members.data?.items ?? []).filter((member) => member.status === 'active'),
    [members.data],
  )

  const selectedMember = activeMembers.find((member) => member.id === employeeId)
  const isSelfTarget = isManager && employeeId === profile?.id
  const targetName = edit
    ? existing.data?.employee.name ?? ''
    : isSelfTarget
      ? profile?.name ?? ''
      : isManager
        ? selectedMember?.name ?? ''
        : profile?.name ?? ''
  const targetEmail = edit
    ? existing.data?.employee.email ?? ''
    : isSelfTarget
      ? profile?.email ?? ''
      : isManager
        ? selectedMember?.email ?? ''
        : profile?.email ?? ''
  const teamName = edit
    ? isManager
      ? profile?.team?.name ?? '—'
      : existing.data?.employee.team_id
        ? profile?.team?.name ?? '—'
        : '—'
    : isManager
      ? profile?.team?.name ?? '—'
      : profile?.team?.name ?? '—'
  const targetPosition = edit
    ? isManager
      ? undefined
      : profile?.position ?? undefined
    : isSelfTarget
      ? profile?.position ?? undefined
      : isManager
        ? selectedMember?.position ?? undefined
        : profile?.position ?? undefined

  if (edit && existing.error) {
    return (
      <>
        <Breadcrumb items={[{ label: 'Pengajuan Koreksi', to: '/app/corrections' }, { label: 'Ubah pengajuan' }]} />
        <ErrorState message={errorMessage(existing.error)} onRetry={existing.reload} />
      </>
    )
  }

  if (edit && existing.loading && !existing.data) {
    return <LoadingBlock rows={9} />
  }

  if (edit && existing.data && existing.data.status !== 'menunggu') {
    return (
      <>
        <Breadcrumb items={[{ label: 'Pengajuan Koreksi', to: '/app/corrections' }, { label: 'Detail pengajuan' }]} />
        <InfoNote tone="warn">
          Pengajuan ini sudah diputuskan ({existing.data.status}) dan tidak dapat diubah lagi.
        </InfoNote>
        <Button
          className="mt-4"
          variant="secondary"
          icon={<ArrowLeft size={15} />}
          onClick={() => navigate(`/app/corrections/${existing.data?.id}`)}
        >
          Kembali ke detail pengajuan
        </Button>
      </>
    )
  }

  const allowedProblems: ProblemType[] = edit
    ? existing.data?.problem_type
      ? [existing.data.problem_type, ...PROBLEM_OPTIONS.map((option) => option.value).filter((value) => value !== existing.data?.problem_type)]
      : PROBLEM_OPTIONS.map((option) => option.value)
    : PROBLEM_OPTIONS.map((option) => option.value)

  const showIn = problemType === 'lupa_check_in' || problemType === 'waktu_tercatat_keliru'
  const showOut = problemType === 'lupa_check_out' || problemType === 'waktu_tercatat_keliru'

  const onProblemChange = (value: ProblemType | '') => {
    setProblemType(value)
    if (value !== 'lupa_check_in' && value !== 'waktu_tercatat_keliru') setProposedIn('')
    if (value !== 'lupa_check_out' && value !== 'waktu_tercatat_keliru') setProposedOut('')
  }

  const onSubmit = async (event: FormEvent) => {
    event.preventDefault()
    const next: Record<string, string> = {}
    if (!edit && isManager && !employeeId) next.employee_id = 'Karyawan terkait wajib dipilih.'
    if (!workDate) next.work_date = 'Tanggal absensi wajib diisi.'
    if (!problemType) next.problem_type = 'Jenis masalah wajib dipilih.'
    if (problemType === 'lupa_check_in' && !proposedIn)
      next.proposed_check_in_at = 'Waktu check-in usulan wajib diisi untuk lupa_check_in.'
    if (problemType === 'lupa_check_out' && !proposedOut)
      next.proposed_check_out_at = 'Waktu check-out usulan wajib diisi untuk lupa_check_out.'
    if (problemType === 'waktu_tercatat_keliru' && !proposedIn && !proposedOut)
      next.proposed_check_in_at = 'Isi minimal salah satu waktu usulan (check-in atau check-out).'
    if (proposedIn && proposedOut && proposedOut <= proposedIn)
      next.proposed_check_out_at = 'Waktu check-out usulan harus setelah waktu check-in usulan.'
    if (!reason.trim()) next.reason = 'Alasan koreksi wajib diisi.'
    else if (reason.trim().length > 1000) next.reason = 'Alasan maksimal 1000 karakter.'
    setFields(next)
    setError(null)
    if (Object.keys(next).length > 0) return

    const payload = {
      work_date: workDate,
      problem_type: problemType,
      proposed_check_in_at: showIn && proposedIn ? toZonedISO(workDate, proposedIn, timezone) : null,
      proposed_check_out_at: showOut && proposedOut ? toZonedISO(workDate, proposedOut, timezone) : null,
      reason: reason.trim(),
    }

    setSubmitting(true)
    try {
      const result = edit
        ? await api.put<CorrectionView>(`/corrections/${id}`, payload)
        : await api.post<CorrectionView>('/corrections', {
            ...payload,
            ...(isManager ? { employee_id: employeeId } : {}),
          })
      show(edit ? 'Pengajuan berhasil diperbarui.' : 'Pengajuan koreksi berhasil dikirim.')
      refreshPending()
      navigate(`/app/corrections/${result.id}`)
    } catch (err) {
      if (err instanceof ApiError && err.fields) setFields(err.fields)
      setError(errorMessage(err))
    } finally {
      setSubmitting(false)
    }
  }

  const backTo = edit ? `/app/corrections/${id}` : '/app/corrections'

  return (
    <>
      <Breadcrumb
        items={[
          { label: 'Pengajuan Koreksi', to: '/app/corrections' },
          { label: edit ? 'Ubah pengajuan' : 'Buat pengajuan' },
        ]}
      />
      <PageHeading
        title={edit ? 'Ubah pengajuan' : 'Buat pengajuan koreksi'}
        subtitle={
          edit
            ? `Perbarui pengajuan Menunggu untuk anggota tim ${teamName}.`
            : isManager
              ? `Ajukan koreksi absensi atas nama anggota tim ${teamName}.`
              : 'Ajukan koreksi untuk catatan absensi pribadi Anda.'
        }
        actions={
          <Link to={backTo}>
            <Button variant="secondary" icon={<ArrowLeft size={15} />}>
              Kembali
            </Button>
          </Link>
        }
      />

      <form
        onSubmit={onSubmit}
        noValidate
        className={`grid grid-cols-1 gap-5 ${isManager ? 'xl:grid-cols-[minmax(0,1fr)_360px]' : 'mx-auto max-w-[900px]'}`}
      >
        <div className="flex flex-col gap-5">
          {error && <InfoNote tone="warn">{error}</InfoNote>}

          <Card className="p-6">
            <div className="flex flex-wrap items-start justify-between gap-3">
              <div>
                <h2 className="text-lg font-semibold text-ink">{edit ? 'Ubah pengajuan' : 'Form koreksi'}</h2>
                <p className="mt-0.5 text-xs text-ink-2">
                  {edit
                    ? 'Hanya jenis masalah, waktu usulan, dan alasan yang dapat diubah.'
                    : 'Lengkapi data absensi dan alasan koreksi.'}
                </p>
              </div>
              <Badge tone={edit ? 'warn' : 'accent'}>{edit ? 'Status: Menunggu' : 'Status awal: Menunggu'}</Badge>
            </div>

            <div className="mt-5 flex items-center gap-3 rounded-xl bg-card-alt px-4 py-3">
              <Avatar name={targetName || 'Pengguna'} size="md" />
              <div className="min-w-0">
                <p className="truncate text-[13px] font-semibold text-ink">{targetName || 'Belum dipilih'}</p>
                <p className="truncate text-[11px] text-ink-3">
                  {targetPosition ? `${targetPosition} • ` : ''}
                  {teamName}
                </p>
              </div>
            </div>

            <div className="mt-6">
              <p className="mono-label mb-4">Data absensi</p>
              <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
                {isManager && (
                  <Field label="Karyawan terkait" error={fields.employee_id} required>
                    {edit ? (
                      <div className="flex h-11 items-center rounded-lg border border-line bg-card-alt/50 px-3.5 text-sm text-ink-2">
                        {targetName} • {teamName}
                      </div>
                    ) : (
                      <Select
                        value={employeeId}
                        onChange={(event) => setEmployeeId(event.target.value)}
                        invalid={Boolean(fields.employee_id)}
                      >
                        <option value="">Pilih anggota tim</option>
                        <option value={profile?.id ?? ''}>Saya sendiri ({profile?.name})</option>
                        {activeMembers.map((member) => (
                          <option key={member.id} value={member.id}>
                            {member.name}
                            {member.position ? ` — ${member.position}` : ''}
                          </option>
                        ))}
                      </Select>
                    )}
                  </Field>
                )}

                <Field
                  label="Tanggal absensi"
                  error={fields.work_date}
                  required
                  hint={edit ? 'Karyawan dan tanggal terkunci.' : isManager ? `Hanya anggota tim ${teamName} yang dapat dipilih.` : undefined}
                >
                  {edit ? (
                    <div className="flex h-11 items-center rounded-lg border border-line bg-card-alt/50 px-3.5 text-sm text-ink-2">
                      {formatDateLong(workDate)}
                    </div>
                  ) : (
                    <Input
                      type="date"
                      value={workDate}
                      max={today}
                      onChange={(event) => setWorkDate(event.target.value)}
                      invalid={Boolean(fields.work_date)}
                    />
                  )}
                </Field>

                <Field label="Jenis masalah" error={fields.problem_type} required>
                  <Select
                    value={problemType}
                    onChange={(event) => onProblemChange(event.target.value as ProblemType | '')}
                    invalid={Boolean(fields.problem_type)}
                  >
                    <option value="">Pilih jenis masalah</option>
                    {allowedProblems.map((value) => (
                      <option key={value} value={value}>
                        {PROBLEM_OPTIONS.find((option) => option.value === value)?.label ?? value}
                      </option>
                    ))}
                  </Select>
                </Field>
              </div>

              <div className="mt-4 grid grid-cols-1 gap-4 sm:grid-cols-2">
                {showIn && (
                  <Field
                    label="Usulan check-in"
                    error={fields.proposed_check_in_at}
                    required={problemType === 'lupa_check_in'}
                    hint={problemType === 'waktu_tercatat_keliru' ? 'Opsional bila check-in tidak dikoreksi.' : undefined}
                  >
                    <div className="relative">
                      <Input
                        type="time"
                        value={proposedIn}
                        onChange={(event) => setProposedIn(event.target.value)}
                        invalid={Boolean(fields.proposed_check_in_at)}
                        className="pr-14 font-mono"
                      />
                      <span className="pointer-events-none absolute top-1/2 right-3.5 -translate-y-1/2 font-mono text-[10px] text-ink-3">
                        {tzLabel(timezone)}
                      </span>
                    </div>
                  </Field>
                )}
                {showOut && (
                  <Field
                    label="Usulan check-out"
                    error={fields.proposed_check_out_at}
                    required={problemType === 'lupa_check_out'}
                    hint={problemType === 'waktu_tercatat_keliru' ? 'Opsional bila check-out tidak dikoreksi.' : undefined}
                  >
                    <div className="relative">
                      <Input
                        type="time"
                        value={proposedOut}
                        onChange={(event) => setProposedOut(event.target.value)}
                        invalid={Boolean(fields.proposed_check_out_at)}
                        className="pr-14 font-mono"
                      />
                      <span className="pointer-events-none absolute top-1/2 right-3.5 -translate-y-1/2 font-mono text-[10px] text-ink-3">
                        {tzLabel(timezone)}
                      </span>
                    </div>
                  </Field>
                )}
              </div>
              {problemType === 'lainnya' ? (
                <p className="mt-3 text-xs text-ink-3">Jenis koreksi lainnya tidak memakai waktu usulan.</p>
              ) : (
                <p className="mt-3 text-xs text-ink-3">
                  Waktu usulan opsional untuk waktu tercatat keliru; isi hanya bagian yang perlu dikoreksi.
                </p>
              )}
            </div>

            <div className="mt-6 border-t border-line pt-5">
              <p className="mono-label mb-4">Detail koreksi</p>
              <Field
                label="Alasan koreksi"
                error={fields.reason}
                required
                aside={<span className="font-mono text-[10px] text-ink-3">{reason.trim().length}/1000</span>}
                hint="Jelaskan kronologi singkat agar Admin/HR dapat menilai pengajuan."
              >
                <Textarea
                  value={reason}
                  onChange={(event) => setReason(event.target.value)}
                  placeholder="Tuliskan alasan koreksi…"
                  invalid={Boolean(fields.reason)}
                  maxLength={1000}
                />
              </Field>
            </div>

            <div className="mt-6 flex flex-wrap items-center justify-between gap-3 border-t border-line pt-5">
              <p className="text-xs text-ink-3">
                {edit
                  ? `Pelaku perubahan: ${profile?.name} • ${formatDayDateTime(new Date().toISOString(), timezone)}`
                  : `${isManager ? 'Pembuat' : 'Diajukan sebagai'}: ${profile?.name} • ${formatDayDateTime(new Date().toISOString(), timezone)}`}
              </p>
              <div className="flex items-center gap-3">
                <Button variant="secondary" onClick={() => navigate(backTo)}>
                  Batal
                </Button>
                <Button type="submit" loading={submitting} icon={<Send size={14} />}>
                  {edit ? 'Simpan perubahan' : 'Kirim pengajuan'}
                </Button>
              </div>
            </div>
          </Card>

          {!isManager && (
            <InfoNote icon={<Info size={15} />} tone="neutral">
              Pengajuan akan berstatus Menunggu sampai Admin/HR memutuskan. Anda tidak dapat mengubahnya setelah
              keputusan dibuat.
            </InfoNote>
          )}
        </div>

        {isManager && (
          <div className="flex flex-col gap-5">
            <Card className="p-6">
              <h2 className="text-lg font-semibold text-ink">Pencatatan &amp; peran</h2>
              <p className="mt-0.5 text-xs text-ink-2">Sistem membedakan pemohon koreksi dan pembuat pengajuan.</p>

              <div className="mt-5 flex items-center gap-3 rounded-xl bg-card-alt px-4 py-3">
                <Avatar name={targetName || 'Pemohon'} size="md" />
                <div className="min-w-0">
                  <p className="mono-label">Pemohon</p>
                  <p className="truncate text-[13px] font-semibold text-ink">{targetName || 'Belum dipilih'}</p>
                  <p className="truncate text-[11px] text-ink-3">
                    {targetEmail ? `Anggota tim ${teamName} • ${targetEmail}` : `Anggota tim ${teamName}`}
                  </p>
                </div>
              </div>

              <div className="mt-3 flex items-center gap-3 rounded-xl bg-card-alt px-4 py-3">
                <Avatar name={profile?.name ?? 'Pembuat'} size="md" />
                <div className="min-w-0">
                  <p className="mono-label">Pembuat</p>
                  <p className="truncate text-[13px] font-semibold text-ink">{profile?.name}</p>
                  <p className="truncate text-[11px] text-ink-3">
                    {roleLabel(role)} {teamName} • {profile?.email}
                  </p>
                </div>
              </div>

              <div className="mt-4 flex items-start gap-2 rounded-xl bg-card-alt px-3.5 py-3 text-[11px] leading-relaxed text-ink-3">
                <UserRound size={13} className="mt-0.5 shrink-0 text-accent" />
                Keputusan akhir tetap menjadi kewenangan Admin/HR. Manajer tidak dapat menyetujui atau menolak
                pengajuan.
              </div>
            </Card>

            <Card className="p-6">
              <h2 className="text-lg font-semibold text-ink">{edit ? 'Status pengajuan' : 'Status awal'}</h2>
              <div className="mt-4 flex items-center gap-2">
                <Badge tone="warn">Menunggu</Badge>
                <span className="text-xs text-ink-3">menunggu keputusan Admin/HR</span>
              </div>
              <p className="mt-3 text-xs leading-relaxed text-ink-2">
                {edit
                  ? 'Hanya jenis masalah, waktu usulan, dan alasan yang dapat diubah. Setelah diputuskan, pengajuan tidak dapat diubah atau dihapus.'
                  : 'Pengajuan yang sudah dikirim menunggu keputusan Admin/HR. Manajer masih dapat mengubahnya selama status Menunggu.'}
              </p>
              {edit && existing.data && (
                <div className="mt-4 grid grid-cols-2 gap-4 border-t border-line pt-4">
                  <InfoItem label="Pemohon">{existing.data.employee.name}</InfoItem>
                  <InfoItem label="Tim">{teamName}</InfoItem>
                </div>
              )}
            </Card>
          </div>
        )}
      </form>
    </>
  )
}
