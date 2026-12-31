import { Link } from 'react-router-dom'
import { CalendarDays, KeyRound } from 'lucide-react'
import { useAuth } from '../lib/auth'
import { accountStatusLabel, formatDateMedium, roleLabel } from '../lib/format'
import { AccountStatusBadge, Avatar, Button, Card, InfoItem, PageHeading } from '../components/ui'

export function ProfilePage() {
  const { profile } = useAuth()
  if (!profile) return null

  return (
    <>
      <PageHeading title="Profil Saya" subtitle={`Informasi akun ${roleLabel(profile.role)} yang sedang login.`} />

      <div className="flex flex-col gap-5">
        <Card className="p-6">
          <div className="flex flex-wrap items-center gap-5">
            <Avatar name={profile.name} size="xl" />
            <div className="min-w-0 flex-1">
              <div className="flex flex-wrap items-center gap-3">
                <h2 className="text-2xl font-bold tracking-[-0.4px] text-ink">{profile.name}</h2>
                <AccountStatusBadge status={profile.status} />
              </div>
              <p className="mt-1 text-sm font-medium text-accent">{roleLabel(profile.role)}</p>
              <p className="mt-0.5 text-sm text-ink-2">{profile.email}</p>
              <p className="mt-2 text-xs text-ink-3">
                {profile.position || 'Jabatan belum diisi'}
                {profile.employee_code ? ` • Kode karyawan ${profile.employee_code}` : ''} • Bergabung{' '}
                {formatDateMedium(profile.created_at.slice(0, 10))}
              </p>
            </div>
            <Link to="/change-password">
              <Button variant="secondary" icon={<KeyRound size={15} />}>
                Ganti kata sandi
              </Button>
            </Link>
          </div>
        </Card>

        <Card className="p-6">
          <div className="flex flex-wrap items-start justify-between gap-2">
            <h2 className="text-lg font-semibold text-ink">Informasi akun</h2>
            <span className="text-xs text-ink-3">
              Terakhir diperbarui {formatDateMedium(profile.updated_at.slice(0, 10))}
            </span>
          </div>
          <div className="mt-5 grid grid-cols-1 gap-x-8 gap-y-5 sm:grid-cols-2 lg:grid-cols-3">
            <InfoItem label="Nama lengkap">{profile.name}</InfoItem>
            <InfoItem label="Email">{profile.email}</InfoItem>
            <InfoItem label="Role">{roleLabel(profile.role)}</InfoItem>
            <InfoItem label="Jabatan">{profile.position || '—'}</InfoItem>
            {profile.role !== 'admin_hr' && <InfoItem label="Tim">{profile.team?.name ?? '—'}</InfoItem>}
            {profile.role === 'karyawan' && <InfoItem label="Manajer">{profile.manager?.name ?? '—'}</InfoItem>}
            <InfoItem label="Kode karyawan">{profile.employee_code || '—'}</InfoItem>
            <InfoItem label="Status akun">{accountStatusLabel(profile.status)}</InfoItem>
            <InfoItem label="Terdaftar sejak">
              <span className="inline-flex items-center gap-1.5">
                <CalendarDays size={14} className="text-ink-3" />
                {formatDateMedium(profile.created_at.slice(0, 10))}
              </span>
            </InfoItem>
          </div>
        </Card>
      </div>
    </>
  )
}
