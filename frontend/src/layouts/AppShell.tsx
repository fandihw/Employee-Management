import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
  type ReactNode,
} from 'react'
import { Link, NavLink, Outlet, useLocation, useNavigate } from 'react-router-dom'
import {
  Bell,
  ClipboardList,
  Clock,
  Fingerprint,
  History,
  LayoutGrid,
  LogOut,
  Menu,
  Search,
  UserCheck,
  UserRound,
  Users,
  X,
  type LucideIcon,
} from 'lucide-react'
import { api } from '../lib/api'
import { useAuth } from '../lib/auth'
import { roleLabel, zonedParts } from '../lib/format'
import type { CorrectionList, Role } from '../lib/types'
import { Avatar } from '../components/ui'

interface NavItem {
  to: string
  label: string
  icon: LucideIcon
  end?: boolean
  badge?: boolean
}

const NAV: Record<Role, NavItem[]> = {
  admin_hr: [
    { to: '/app/dashboard', label: 'Dashboard', icon: LayoutGrid, end: true },
    { to: '/app/people', label: 'Karyawan', icon: Users },
    { to: '/app/attendance', label: 'Data Absensi', icon: Fingerprint },
    { to: '/app/my-attendance', label: 'Absensi Saya', icon: UserCheck },
    { to: '/app/corrections', label: 'Pengajuan Koreksi', icon: ClipboardList, badge: true },
    { to: '/app/work-schedules', label: 'Pengaturan Jam Kerja', icon: Clock },
    { to: '/app/profile', label: 'Profil Saya', icon: UserRound },
  ],
  manajer: [
    { to: '/app/dashboard', label: 'Dashboard Tim', icon: LayoutGrid, end: true },
    { to: '/app/people', label: 'Karyawan', icon: Users },
    { to: '/app/attendance', label: 'Absensi Tim', icon: Fingerprint },
    { to: '/app/my-attendance', label: 'Absensi Saya', icon: UserCheck },
    { to: '/app/corrections', label: 'Pengajuan Koreksi', icon: ClipboardList, badge: true },
    { to: '/app/work-schedules', label: 'Jam Kerja Tim', icon: Clock },
    { to: '/app/profile', label: 'Profil Saya', icon: UserRound },
  ],
  karyawan: [
    { to: '/app/dashboard', label: 'Dashboard', icon: LayoutGrid, end: true },
    { to: '/app/attendance', label: 'Riwayat Absensi', icon: History },
    { to: '/app/corrections', label: 'Pengajuan Koreksi', icon: ClipboardList },
    { to: '/app/profile', label: 'Profil Saya', icon: UserRound },
  ],
}

interface ShellContextValue {
  pendingCount: number
  refreshPending: () => void
  globalSearch: string
  setGlobalSearch: (value: string) => void
}

const ShellContext = createContext<ShellContextValue>({
  pendingCount: 0,
  refreshPending: () => undefined,
  globalSearch: '',
  setGlobalSearch: () => undefined,
})

export function useShell(): ShellContextValue {
  return useContext(ShellContext)
}

/** Ucapan sapaan berdasarkan jam lokal organisasi (04-10 pagi, 11-14 siang, 15-17 sore, 18-03 malam). */
function greetingWord(hour: number): string {
  if (hour >= 4 && hour < 11) return 'Selamat pagi'
  if (hour >= 11 && hour < 15) return 'Selamat siang'
  if (hour >= 15 && hour < 18) return 'Selamat sore'
  return 'Selamat malam'
}

function searchPlaceholder(role: Role): string {
  return role === 'manajer' ? 'Cari anggota tim…' : 'Cari menu atau bantuan…'
}

export function AppShell() {
  const { profile, logout } = useAuth()
  const location = useLocation()
  const navigate = useNavigate()
  const [pendingCount, setPendingCount] = useState(0)
  const [globalSearch, setGlobalSearch] = useState('')
  const [sidebarOpen, setSidebarOpen] = useState(false)
  const [now, setNow] = useState(() => new Date())

  const role: Role = profile?.role ?? 'karyawan'
  const nav = NAV[role]

  useEffect(() => {
    const timer = window.setInterval(() => setNow(new Date()), 30000)
    return () => window.clearInterval(timer)
  }, [])

  const greetingHour = zonedParts(now, profile?.organization_timezone || 'Asia/Jakarta').hour
  const greeting = `${greetingWord(greetingHour)}, ${profile?.name ?? ''}`

  const refreshPending = useCallback(() => {
    api
      .get<CorrectionList>('/corrections', { status: 'menunggu', per_page: 1 })
      .then((result) => setPendingCount(result.pagination.total_items))
      .catch(() => undefined)
  }, [])

  useEffect(() => {
    refreshPending()
  }, [refreshPending, location.pathname])

  useEffect(() => {
    setGlobalSearch('')
    setSidebarOpen(false)
  }, [location.pathname])

  const contextValue = useMemo(
    () => ({ pendingCount, refreshPending, globalSearch, setGlobalSearch }),
    [pendingCount, refreshPending, globalSearch],
  )

  if (!profile) return null

  const sidebarContent = (
    <div className="flex h-full flex-col px-4 pt-5 pb-4">
      <div className="mb-3 flex items-center justify-end lg:hidden">
        <button
          type="button"
          className="text-ink-3"
          onClick={() => setSidebarOpen(false)}
          aria-label="Tutup menu"
        >
          <X size={18} />
        </button>
      </div>
      <p className="mono-label mb-3 mt-2 px-2.5">Navigasi</p>
      <nav className="flex flex-col gap-1">
        {nav.map((item) => (
          <NavLink
            key={item.to}
            to={item.to}
            end={item.end}
            className={({ isActive }) =>
              [
                'group relative flex h-[42px] items-center gap-3 rounded-[10px] px-3 text-[13px] font-medium transition-colors',
                isActive ? 'bg-accent/12 text-accent' : 'text-ink-2 hover:bg-white/[0.04] hover:text-ink',
              ].join(' ')
            }
          >
            {({ isActive }) => (
              <>
                <item.icon size={17} strokeWidth={1.9} />
                <span className="flex-1 truncate">{item.label}</span>
                {item.badge && pendingCount > 0 && (
                  <span
                    className={[
                      'flex h-5 min-w-5 items-center justify-center rounded-md px-1.5 font-mono text-[10px] font-semibold',
                      isActive ? 'bg-accent/20 text-accent' : 'bg-accent/12 text-accent',
                    ].join(' ')}
                  >
                    {pendingCount}
                  </span>
                )}
                {isActive && (
                  <span className="absolute top-1/2 right-0 h-6 w-[3px] -translate-y-1/2 rounded-l bg-accent" />
                )}
              </>
            )}
          </NavLink>
        ))}
      </nav>
      <div className="flex-1" />
      <button
        type="button"
        onClick={() => {
          void logout().then(() => navigate('/login'))
        }}
        className="focus-ring mb-3 flex h-[42px] items-center gap-3 rounded-[10px] px-3 text-[13px] font-medium text-ink-2 transition-colors hover:bg-white/[0.04] hover:text-ink"
      >
        <LogOut size={17} strokeWidth={1.9} />
        Keluar
      </button>
      <Link
        to="/app/profile"
        className="flex items-center gap-3 rounded-xl bg-card-alt p-2.5 transition-colors hover:bg-[#2b2e36]"
      >
        <Avatar name={profile.name} size="md" />
        <div className="min-w-0 flex-1">
          <p className="truncate text-[13px] font-semibold text-ink">{profile.name}</p>
          <p className="truncate text-[11px] text-ink-3">{profile.position || roleLabel(profile.role)}</p>
        </div>
        <span className="text-ink-3">···</span>
      </Link>
    </div>
  )

  return (
    <ShellContext.Provider value={contextValue}>
      <div className="flex h-screen overflow-hidden bg-canvas">
        <aside className="hidden w-[232px] shrink-0 bg-sidebar lg:block">{sidebarContent}</aside>
        {sidebarOpen && (
          <div className="fixed inset-0 z-40 lg:hidden">
            <div className="absolute inset-0 bg-black/60" onClick={() => setSidebarOpen(false)} />
            <aside className="animate-fade-in absolute inset-y-0 left-0 w-[232px] bg-sidebar">{sidebarContent}</aside>
          </div>
        )}

        <div className="flex min-w-0 flex-1 flex-col">
          <header className="flex h-[72px] shrink-0 items-center gap-4 border-b border-line/60 bg-sidebar px-5 sm:px-7">
            <button
              type="button"
              className="flex h-10 w-10 items-center justify-center rounded-xl bg-card-alt text-ink-2 lg:hidden"
              onClick={() => setSidebarOpen(true)}
              aria-label="Buka menu"
            >
              <Menu size={18} />
            </button>
            <h1 className="min-w-0 flex-1 truncate text-2xl font-bold tracking-[-0.4px] text-ink">
              {greeting}
            </h1>
            <div className="relative hidden w-[240px] md:block xl:w-[270px]">
              <Search size={16} className="pointer-events-none absolute top-1/2 left-3.5 -translate-y-1/2 text-ink-3" />
              <input
                value={globalSearch}
                onChange={(event) => setGlobalSearch(event.target.value)}
                placeholder={searchPlaceholder(role)}
                className="focus-ring h-11 w-full rounded-xl border border-transparent bg-card-alt pr-3.5 pl-10 text-[13px] text-ink placeholder:text-ink-3 focus:border-accent/50"
              />
            </div>
            <button
              type="button"
              onClick={() => navigate(role === 'karyawan' ? '/app/corrections' : '/app/corrections?status=menunggu')}
              className="focus-ring relative flex h-11 w-11 shrink-0 items-center justify-center rounded-xl bg-card-alt text-ink-2 transition-colors hover:text-ink"
              aria-label="Notifikasi pengajuan koreksi"
              title="Pengajuan koreksi menunggu"
            >
              <Bell size={17} />
              {pendingCount > 0 && (
                <span className="absolute top-2.5 right-2.5 h-1.5 w-1.5 rounded-full bg-accent" />
              )}
            </button>
          </header>

          <main className="min-h-0 flex-1 overflow-y-auto">
            <div className="w-full px-5 py-6 sm:px-7">
              <Outlet />
            </div>
          </main>
        </div>
      </div>
    </ShellContext.Provider>
  )
}

export function PageContainer({ children }: { children: ReactNode }) {
  return <>{children}</>
}
