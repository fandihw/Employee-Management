import { Link } from 'react-router-dom'
import { Compass } from 'lucide-react'

export function NotFoundPage() {
  return (
    <div className="flex min-h-[60vh] flex-col items-center justify-center gap-3 px-6 py-16 text-center">
      <span className="flex h-14 w-14 items-center justify-center rounded-2xl bg-icon-box text-ink-2">
        <Compass size={24} />
      </span>
      <h1 className="text-2xl font-bold tracking-[-0.4px] text-ink">Halaman tidak ditemukan</h1>
      <p className="max-w-md text-sm text-ink-2">
        Alamat yang Anda buka tidak tersedia atau tidak dapat diakses dengan role akun Anda.
      </p>
      <Link
        to="/app/dashboard"
        className="mt-2 inline-flex h-10 items-center rounded-lg bg-accent px-4 text-xs font-semibold text-white transition-colors hover:bg-accent-hover"
      >
        Kembali ke Dashboard
      </Link>
    </div>
  )
}
