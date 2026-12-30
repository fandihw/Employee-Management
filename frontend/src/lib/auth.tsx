import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
  type ReactNode,
} from 'react'
import { api, clearToken, getToken, setToken } from './api'
import { DEFAULT_TZ } from './format'
import type { LoginResult, Profile } from './types'

type AuthStatus = 'loading' | 'authed' | 'guest'

interface AuthContextValue {
  status: AuthStatus
  profile: Profile | null
  timezone: string
  login: (email: string, password: string, remember: boolean) => Promise<Profile>
  logout: () => Promise<void>
  refreshProfile: () => Promise<Profile | null>
  changePassword: (currentPassword: string, newPassword: string) => Promise<void>
}

const AuthContext = createContext<AuthContextValue | null>(null)

export function AuthProvider({ children }: { children: ReactNode }) {
  const [status, setStatus] = useState<AuthStatus>('loading')
  const [profile, setProfile] = useState<Profile | null>(null)

  const loadProfile = useCallback(async () => {
    const me = await api.get<Profile>('/auth/me')
    setProfile(me)
    setStatus('authed')
    return me
  }, [])

  useEffect(() => {
    let alive = true
    if (!getToken()) {
      setStatus('guest')
      return
    }
    api
      .get<Profile>('/auth/me')
      .then((me) => {
        if (!alive) return
        setProfile(me)
        setStatus('authed')
      })
      .catch(() => {
        if (!alive) return
        clearToken()
        setProfile(null)
        setStatus('guest')
      })
    return () => {
      alive = false
    }
  }, [])

  useEffect(() => {
    const onUnauthorized = () => {
      clearToken()
      setProfile(null)
      setStatus('guest')
    }
    window.addEventListener('kite:unauthorized', onUnauthorized)
    return () => window.removeEventListener('kite:unauthorized', onUnauthorized)
  }, [])

  const login = useCallback(
    async (email: string, password: string, remember: boolean) => {
      const result = await api.post<LoginResult>('/auth/login', { email, password })
      // Login publik tidak memakai token lama; simpan token baru lalu ambil profil lengkap.
      setToken(result.token, remember)
      return loadProfile()
    },
    [loadProfile],
  )

  const logout = useCallback(async () => {
    try {
      await api.post('/auth/logout')
    } catch {
      // Sesi mungkin sudah tidak valid; tetap bersihkan sisi klien.
    }
    clearToken()
    setProfile(null)
    setStatus('guest')
  }, [])

  const refreshProfile = useCallback(async () => {
    if (!getToken()) return null
    try {
      return await loadProfile()
    } catch {
      return null
    }
  }, [loadProfile])

  const changePassword = useCallback(
    async (currentPassword: string, newPassword: string) => {
      await api.post('/auth/change-password', {
        current_password: currentPassword,
        new_password: newPassword,
      })
      await loadProfile()
    },
    [loadProfile],
  )

  const value = useMemo<AuthContextValue>(
    () => ({
      status,
      profile,
      timezone: profile?.organization_timezone || DEFAULT_TZ,
      login,
      logout,
      refreshProfile,
      changePassword,
    }),
    [status, profile, login, logout, refreshProfile, changePassword],
  )

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>
}

export function useAuth(): AuthContextValue {
  const context = useContext(AuthContext)
  if (!context) throw new Error('useAuth harus dipakai di dalam AuthProvider')
  return context
}
