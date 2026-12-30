import type { ReactNode } from 'react'
import { BrowserRouter, Navigate, Route, Routes, useLocation } from 'react-router-dom'
import { AuthProvider, useAuth } from './lib/auth'
import { ToastProvider, Spinner } from './components/ui'
import { AppShell } from './layouts/AppShell'
import { LoginPage } from './pages/LoginPage'
import { ChangePasswordPage } from './pages/ChangePasswordPage'
import { DashboardPage } from './pages/DashboardPage'
import { PeoplePage } from './pages/PeoplePage'
import { EmployeeNewPage } from './pages/EmployeeNewPage'
import { EmployeeDetailPage } from './pages/EmployeeDetailPage'
import { AttendanceIndexPage } from './pages/AttendanceIndexPage'
import { AttendanceDetailPage } from './pages/AttendanceDetailPage'
import { CorrectionsPage } from './pages/CorrectionsPage'
import { CorrectionDetailPage } from './pages/CorrectionDetailPage'
import { CorrectionFormPage } from './pages/CorrectionFormPage'
import { WorkSchedulesPage } from './pages/WorkSchedulesPage'
import { WorkScheduleEditPage } from './pages/WorkScheduleEditPage'
import { ProfilePage } from './pages/ProfilePage'
import { NotFoundPage } from './pages/NotFoundPage'
import { MyAttendanceHistoryPage, MyAttendancePage } from './pages/MyAttendancePage'
import type { Role } from './lib/types'

function FullPageLoader() {
  return (
    <div className="flex h-screen items-center justify-center bg-canvas">
      <Spinner className="h-6 w-6" />
    </div>
  )
}

function RequireAuth({ children }: { children: ReactNode }) {
  const { status, profile } = useAuth()
  const location = useLocation()
  if (status === 'loading') return <FullPageLoader />
  if (status === 'guest' || !profile) return <Navigate to="/login" replace state={{ from: location.pathname }} />
  if (profile.must_change_password) return <Navigate to="/change-password" replace />
  return <>{children}</>
}

function RequireRole({ roles, children }: { roles: Role[]; children: ReactNode }) {
  const { profile } = useAuth()
  if (!profile || !roles.includes(profile.role)) return <NotFoundPage />
  return <>{children}</>
}

export default function App() {
  return (
    <BrowserRouter>
      <AuthProvider>
        <ToastProvider>
          <Routes>
            <Route path="/login" element={<LoginPage />} />
            <Route path="/change-password" element={<ChangePasswordPage />} />
            <Route
              path="/app"
              element={
                <RequireAuth>
                  <AppShell />
                </RequireAuth>
              }
            >
              <Route index element={<Navigate to="/app/dashboard" replace />} />
              <Route path="dashboard" element={<DashboardPage />} />
              <Route path="people" element={<PeoplePage />} />
              <Route
                path="people/new"
                element={
                  <RequireRole roles={['admin_hr']}>
                    <EmployeeNewPage />
                  </RequireRole>
                }
              />
              <Route
                path="people/:id"
                element={
                  <RequireRole roles={['admin_hr']}>
                    <EmployeeDetailPage />
                  </RequireRole>
                }
              />
              <Route path="attendance" element={<AttendanceIndexPage />} />
              <Route path="attendance/:id" element={<AttendanceDetailPage />} />
              <Route
                path="my-attendance"
                element={
                  <RequireRole roles={['manajer', 'admin_hr']}>
                    <MyAttendancePage />
                  </RequireRole>
                }
              />
              <Route
                path="my-attendance/history"
                element={
                  <RequireRole roles={['manajer', 'admin_hr']}>
                    <MyAttendanceHistoryPage />
                  </RequireRole>
                }
              />
              <Route path="corrections" element={<CorrectionsPage />} />
              <Route
                path="corrections/new"
                element={
                  <RequireRole roles={['karyawan', 'manajer', 'admin_hr']}>
                    <CorrectionFormPage />
                  </RequireRole>
                }
              />
              <Route path="corrections/:id" element={<CorrectionDetailPage />} />
              <Route
                path="corrections/:id/edit"
                element={
                  <RequireRole roles={['manajer']}>
                    <CorrectionFormPage edit />
                  </RequireRole>
                }
              />
              <Route
                path="work-schedules"
                element={
                  <RequireRole roles={['admin_hr', 'manajer']}>
                    <WorkSchedulesPage />
                  </RequireRole>
                }
              />
              <Route
                path="work-schedules/:employeeId"
                element={
                  <RequireRole roles={['manajer']}>
                    <WorkScheduleEditPage />
                  </RequireRole>
                }
              />
              <Route path="profile" element={<ProfilePage />} />
              <Route path="*" element={<NotFoundPage />} />
            </Route>
            <Route path="/" element={<Navigate to="/app" replace />} />
            <Route path="*" element={<NotFoundPage />} />
          </Routes>
        </ToastProvider>
      </AuthProvider>
    </BrowserRouter>
  )
}
