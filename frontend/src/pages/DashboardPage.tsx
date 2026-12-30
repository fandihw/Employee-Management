import { useAuth } from '../lib/auth'
import { AdminDashboard } from './AdminDashboard'
import { ManagerDashboard } from './ManagerDashboard'
import { EmployeeDashboard } from './EmployeeDashboard'

export function DashboardPage() {
  const { profile } = useAuth()
  if (!profile) return null
  if (profile.role === 'admin_hr') return <AdminDashboard />
  if (profile.role === 'manajer') return <ManagerDashboard />
  return <EmployeeDashboard />
}
