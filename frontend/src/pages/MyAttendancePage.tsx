import { EmployeeDashboard } from './EmployeeDashboard'
import { PersonalHistory } from './AttendanceIndexPage'

/** Halaman absensi pribadi untuk Manajer dan Admin/HR — desain sama dengan Dashboard Karyawan. */
export function MyAttendancePage() {
  return <EmployeeDashboard historyPath="/app/my-attendance/history" />
}

/** Riwayat absensi pribadi untuk Manajer dan Admin/HR — desain sama dengan Riwayat Absensi Karyawan. */
export function MyAttendanceHistoryPage() {
  return <PersonalHistory />
}
