export const DEFAULT_TZ = 'Asia/Jakarta'

export const HARI = ['Minggu', 'Senin', 'Selasa', 'Rabu', 'Kamis', 'Jumat', 'Sabtu']
export const HARI_PENDEK = ['Min', 'Sen', 'Sel', 'Rab', 'Kam', 'Jum', 'Sab']
export const BULAN = [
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
export const BULAN_PENDEK = ['Jan', 'Feb', 'Mar', 'Apr', 'Mei', 'Jun', 'Jul', 'Agu', 'Sep', 'Okt', 'Nov', 'Des']

export function pad2(value: number): string {
  return String(value).padStart(2, '0')
}

function parseDateUTC(dateStr: string): Date {
  const [year, month, day] = dateStr.split('-').map(Number)
  return new Date(Date.UTC(year, (month || 1) - 1, day || 1))
}

export function formatDateLong(dateStr: string | null | undefined): string {
  if (!dateStr) return '—'
  const date = parseDateUTC(dateStr.slice(0, 10))
  return `${HARI[date.getUTCDay()]}, ${date.getUTCDate()} ${BULAN[date.getUTCMonth()]} ${date.getUTCFullYear()}`
}

export function formatDateMedium(dateStr: string | null | undefined): string {
  if (!dateStr) return '—'
  const date = parseDateUTC(dateStr.slice(0, 10))
  return `${date.getUTCDate()} ${BULAN[date.getUTCMonth()]} ${date.getUTCFullYear()}`
}

export function formatDateShort(dateStr: string | null | undefined): string {
  if (!dateStr) return '—'
  const date = parseDateUTC(dateStr.slice(0, 10))
  return `${HARI_PENDEK[date.getUTCDay()]}, ${date.getUTCDate()} ${BULAN_PENDEK[date.getUTCMonth()]}`
}

export function formatDateCompact(dateStr: string | null | undefined): string {
  if (!dateStr) return '—'
  const date = parseDateUTC(dateStr.slice(0, 10))
  return `${date.getUTCDate()} ${BULAN_PENDEK[date.getUTCMonth()]}`
}

export function formatDateNumeric(dateStr: string | null | undefined): string {
  if (!dateStr) return '—'
  const date = parseDateUTC(dateStr.slice(0, 10))
  return `${pad2(date.getUTCDate())}/${pad2(date.getUTCMonth() + 1)}/${date.getUTCFullYear()}`
}

export function weekdayShortIndex(dateStr: string): number {
  return parseDateUTC(dateStr).getUTCDay()
}

export function tzLabel(tz: string): string {
  switch (tz) {
    case 'Asia/Jakarta':
      return 'WIB'
    case 'Asia/Makassar':
      return 'WITA'
    case 'Asia/Jayapura':
      return 'WIT'
    default:
      return tz.split('/').pop()?.replace(/_/g, ' ') ?? tz
  }
}

export function tzGmtLabel(tz: string): string {
  try {
    const parts = new Intl.DateTimeFormat('en-US', { timeZone: tz, timeZoneName: 'shortOffset' }).formatToParts(
      new Date(),
    )
    const zone = parts.find((p) => p.type === 'timeZoneName')?.value ?? 'GMT'
    return `${tzLabel(tz)} • ${zone.replace('GMT', 'GMT')} (${tz})`
  } catch {
    return tz
  }
}

interface ZonedParts {
  year: number
  month: number
  day: number
  hour: number
  minute: number
  second: number
}

export function zonedParts(date: Date, tz: string): ZonedParts {
  const formatter = new Intl.DateTimeFormat('en-GB', {
    timeZone: tz,
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
    hourCycle: 'h23',
  })
  const parts = formatter.formatToParts(date)
  const pick = (type: string) => Number(parts.find((p) => p.type === type)?.value ?? '0')
  return {
    year: pick('year'),
    month: pick('month'),
    day: pick('day'),
    hour: pick('hour') % 24,
    minute: pick('minute'),
    second: pick('second'),
  }
}

export function dateInTz(iso: string | Date, tz: string): string {
  const date = typeof iso === 'string' ? new Date(iso) : iso
  const parts = zonedParts(date, tz)
  return `${parts.year}-${pad2(parts.month)}-${pad2(parts.day)}`
}

export function formatTime(iso: string | null | undefined, tz = DEFAULT_TZ): string {
  if (!iso) return '—'
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) return '—'
  const parts = zonedParts(date, tz)
  return `${pad2(parts.hour)}:${pad2(parts.minute)}`
}

export function formatTimeDot(iso: string | null | undefined, tz = DEFAULT_TZ): string {
  return formatTime(iso, tz).replace(':', '.')
}

export function formatDayDateTime(iso: string | null | undefined, tz = DEFAULT_TZ): string {
  if (!iso) return '—'
  const date = new Date(iso)
  return `${formatDateLong(dateInTz(date, tz))} • ${formatTimeDot(iso, tz)} ${tzLabel(tz)}`
}

export function formatDateTimeShort(iso: string | null | undefined, tz = DEFAULT_TZ): string {
  if (!iso) return '—'
  const date = new Date(iso)
  return `${formatDateMedium(dateInTz(date, tz))} • ${formatTimeDot(iso, tz)} ${tzLabel(tz)}`
}

export function formatDateTimeTable(iso: string | null | undefined, tz = DEFAULT_TZ): { date: string; time: string } {
  if (!iso) return { date: '—', time: '—' }
  const date = new Date(iso)
  return {
    date: formatDateMedium(dateInTz(date, tz)),
    time: `${formatTimeDot(iso, tz)} ${tzLabel(tz)}`,
  }
}

export function todayInTz(tz: string): string {
  return dateInTz(new Date(), tz)
}

export function nowTimeInTz(tz: string): string {
  const parts = zonedParts(new Date(), tz)
  return `${pad2(parts.hour)}:${pad2(parts.minute)}`
}

export function currentMonthInTz(tz: string): string {
  return todayInTz(tz).slice(0, 7)
}

export function monthBounds(month: string): { from: string; to: string } {
  const [year, mon] = month.split('-').map(Number)
  const lastDay = new Date(Date.UTC(year, mon, 0)).getUTCDate()
  return { from: `${month}-01`, to: `${month}-${pad2(lastDay)}` }
}

export function addDays(dateStr: string, days: number): string {
  const date = parseDateUTC(dateStr)
  date.setUTCDate(date.getUTCDate() + days)
  return `${date.getUTCFullYear()}-${pad2(date.getUTCMonth() + 1)}-${pad2(date.getUTCDate())}`
}

export function durationBetween(startIso: string | null, endIso: string | null): string | null {
  if (!startIso || !endIso) return null
  const start = new Date(startIso).getTime()
  const end = new Date(endIso).getTime()
  if (Number.isNaN(start) || Number.isNaN(end) || end <= start) return null
  return formatMinutes(Math.round((end - start) / 60000))
}

export function isOvernightShift(start: string | null | undefined, end: string | null | undefined): boolean {
  return Boolean(start && end && end < start)
}

/** Rentang jam kerja; shift lintas hari (jam selesai < jam mulai) diberi penanda "(+1 hari)". */
export function formatShiftRange(start: string | null | undefined, end: string | null | undefined): string {
  const safeStart = start || '—'
  const safeEnd = end || '—'
  return `${safeStart}–${safeEnd}${isOvernightShift(start, end) ? ' (+1 hari)' : ''}`
}

export function durationFromHHMM(start: string, end: string): string | null {
  const [sh, sm] = start.split(':').map(Number)
  const [eh, em] = end.split(':').map(Number)
  if ([sh, sm, eh, em].some((n) => Number.isNaN(n))) return null
  let minutes = eh * 60 + em - (sh * 60 + sm)
  if (minutes < 0) minutes += 24 * 60
  if (minutes <= 0) return null
  return formatMinutes(minutes)
}

export function formatMinutes(totalMinutes: number): string {
  const hours = Math.floor(totalMinutes / 60)
  const minutes = totalMinutes % 60
  return `${hours}j ${pad2(minutes)}m`
}

export function addMinutesToHHMM(value: string, minutes: number): string {
  const [hh, mm] = value.split(':').map(Number)
  if (Number.isNaN(hh) || Number.isNaN(mm)) return value
  const total = (hh * 60 + mm + minutes + 24 * 60) % (24 * 60)
  return `${pad2(Math.floor(total / 60))}:${pad2(total % 60)}`
}

/**
 * Menentukan apakah check-in (HH:MM pada tanggal kerja) melewati batas
 * `work_start + toleransi`. Batas yang melewati tengah malam (total menit
 * >= 1440) tidak pernah terlampaui oleh check-in pada tanggal kerja yang sama.
 */
export function isLateCheckIn(
  checkInHHMM: string,
  workStartHHMM: string,
  toleranceMinutes: number,
): boolean {
  const [ch, cm] = checkInHHMM.split(':').map(Number)
  const [sh, sm] = workStartHHMM.split(':').map(Number)
  if ([ch, cm, sh, sm].some((n) => Number.isNaN(n))) return false
  const checkInMinutes = ch * 60 + cm
  const cutoffMinutes = sh * 60 + sm + toleranceMinutes
  if (cutoffMinutes >= 24 * 60) return false
  return checkInMinutes > cutoffMinutes
}

export function initials(name: string): string {
  const parts = name.trim().split(/\s+/).filter(Boolean)
  if (parts.length === 0) return '?'
  if (parts.length === 1) return parts[0].slice(0, 2).toUpperCase()
  return (parts[0][0] + parts[parts.length - 1][0]).toUpperCase()
}

export function roleLabel(role: string): string {
  switch (role) {
    case 'admin_hr':
      return 'Admin / HR'
    case 'manajer':
      return 'Manajer'
    case 'karyawan':
      return 'Karyawan'
    default:
      return role
  }
}

export function statusLabel(status: string): string {
  switch (status) {
    case 'sudah_check_in':
      return 'Sudah check-in'
    case 'terlambat':
      return 'Terlambat'
    case 'belum_check_in':
      return 'Belum check-in'
    default:
      return status
  }
}

export function accountStatusLabel(status: string): string {
  switch (status) {
    case 'active':
      return 'Aktif'
    case 'inactive':
      return 'Nonaktif'
    case 'pending_activation':
      return 'Menunggu aktivasi'
    default:
      return status
  }
}

export function correctionStatusLabel(status: string): string {
  switch (status) {
    case 'menunggu':
      return 'Menunggu'
    case 'disetujui':
      return 'Disetujui'
    case 'ditolak':
      return 'Ditolak'
    default:
      return status
  }
}

export function problemLabel(problem: string): string {
  switch (problem) {
    case 'lupa_check_in':
      return 'Lupa check-in'
    case 'lupa_check_out':
      return 'Lupa check-out'
    case 'waktu_tercatat_keliru':
      return 'Waktu tercatat keliru'
    case 'lainnya':
      return 'Lainnya'
    default:
      return problem
  }
}

export function sourceLabel(source: string): string {
  switch (source) {
    case 'web':
      return 'Web'
    case 'koreksi_manual':
      return 'Web + koreksi manual'
    case 'koreksi_pengajuan':
      return 'Web + pengajuan disetujui'
    default:
      return source
  }
}

export function historyActionLabel(action: string): string {
  switch (action) {
    case 'created':
      return 'Diajukan'
    case 'updated':
      return 'Diubah'
    case 'approved':
      return 'Disetujui'
    case 'rejected':
      return 'Ditolak'
    default:
      return action
  }
}

export function workDaysLabel(days: number[]): string {
  const sorted = [...days].sort((a, b) => a - b)
  if (sorted.length === 5 && sorted.every((d, i) => d === i + 1)) return 'Senin–Jumat'
  if (sorted.length === 6 && sorted.every((d, i) => d === i + 1)) return 'Senin–Sabtu'
  if (sorted.length === 7) return 'Setiap hari'
  return sorted
    .map((day) => HARI[day % 7] ?? String(day))
    .filter(Boolean)
    .join(', ')
}

export function workDaysShort(days: number[]): string[] {
  return [...days]
    .sort((a, b) => a - b)
    .map((day) => (day === 7 ? 'Min' : HARI_PENDEK[day]))
}

export function correctionCode(id: string): string {
  return `KR-${id.replace(/-/g, '').slice(0, 4).toUpperCase()}`
}

function offsetMinutesAt(instant: Date, tz: string): number {
  const parts = zonedParts(instant, tz)
  const asUTC = Date.UTC(parts.year, parts.month - 1, parts.day, parts.hour, parts.minute, parts.second)
  const truncated = Math.floor(instant.getTime() / 1000) * 1000
  return Math.round((asUTC - truncated) / 60000)
}

/** Mengubah tanggal (YYYY-MM-DD) + jam (HH:MM) pada zona waktu tertentu menjadi RFC3339 dengan offset. */
export function toZonedISO(dateStr: string, timeStr: string, tz: string): string {
  const [year, month, day] = dateStr.split('-').map(Number)
  const [hour, minute] = timeStr.split(':').map(Number)
  const wallUTC = Date.UTC(year, month - 1, day, hour, minute, 0)
  let instant = wallUTC
  for (let i = 0; i < 2; i += 1) {
    const offset = offsetMinutesAt(new Date(instant), tz)
    instant = wallUTC - offset * 60000
  }
  const finalOffset = offsetMinutesAt(new Date(instant), tz)
  const sign = finalOffset >= 0 ? '+' : '-'
  const abs = Math.abs(finalOffset)
  return `${dateStr}T${pad2(hour)}:${pad2(minute)}:00${sign}${pad2(Math.floor(abs / 60))}:${pad2(abs % 60)}`
}

export function relativeMinutesLabel(minutes: number): string {
  const h = Math.floor(minutes / 60)
  const m = minutes % 60
  return h > 0 ? `${h} jam ${m} menit` : `${m} menit`
}
