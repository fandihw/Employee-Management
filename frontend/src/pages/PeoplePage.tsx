import { useEffect, useMemo, useState } from 'react'
import { useNavigate, useSearchParams } from 'react-router-dom'
import { MoreHorizontal, Search, UserPlus, Users } from 'lucide-react'
import { api, errorMessage } from '../lib/api'
import { useAuth } from '../lib/auth'
import { useAsync, useDebounced } from '../lib/hooks'
import { accountStatusLabel, roleLabel } from '../lib/format'
import type { EmployeeList, MemberList, TeamList } from '../lib/types'
import {
  AccountStatusBadge,
  Avatar,
  Button,
  Card,
  EmptyState,
  ErrorState,
  LoadingBlock,
  PageHeading,
  Pagination,
  RoleBadge,
  SearchInput,
  Select,
  TableWrap,
  Td,
  Th,
  Tr,
  cx,
} from '../components/ui'
import { useShell } from '../layouts/AppShell'

export function PeoplePage() {
  const { profile } = useAuth()
  if (profile?.role === 'admin_hr') return <AdminPeople />
  if (profile?.role === 'manajer') return <ManagerTeamMembers />
  return null
}

function AdminPeople() {
  const navigate = useNavigate()
  const { globalSearch } = useShell()
  const [searchParams, setSearchParams] = useSearchParams()
  const statusFilter = searchParams.get('status') ?? 'active'
  const roleFilter = searchParams.get('role') ?? ''
  const teamFilter = searchParams.get('team') ?? ''
  const page = Math.max(1, Number(searchParams.get('page') ?? '1') || 1)
  const urlSearch = searchParams.get('search') ?? ''
  const [searchInput, setSearchInput] = useState(urlSearch)
  const debouncedSearch = useDebounced(searchInput, 350)

  const updateParams = (patch: Record<string, string | null>, resetPage = true) => {
    const next = new URLSearchParams(searchParams)
    for (const [key, value] of Object.entries(patch)) {
      if (value === null || value === '') next.delete(key)
      else next.set(key, value)
    }
    if (resetPage) next.delete('page')
    setSearchParams(next, { replace: true })
  }

  useEffect(() => {
    if (debouncedSearch === urlSearch) return
    updateParams({ search: debouncedSearch || null })
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [debouncedSearch])

  const effectiveSearch = (debouncedSearch || globalSearch).trim()

  const employees = useAsync(
    (signal) =>
      api.get<EmployeeList>(
        '/employees',
        {
          search: effectiveSearch || undefined,
          role: roleFilter || undefined,
          team_id: teamFilter || undefined,
          status: statusFilter === 'semua' ? undefined : statusFilter,
          page,
          per_page: 10,
        },
        signal,
      ),
    [effectiveSearch, roleFilter, teamFilter, statusFilter, page],
  )
  const activeCount = useAsync(
    (signal) => api.get<EmployeeList>('/employees', { status: 'active', per_page: 1 }, signal),
    [],
  )
  const inactiveCount = useAsync(
    (signal) => api.get<EmployeeList>('/employees', { status: 'inactive', per_page: 1 }, signal),
    [],
  )
  const teams = useAsync((signal) => api.get<TeamList>('/teams', { per_page: 100 }, signal), [])

  const activeFilters = useMemo(() => {
    const chips: Array<{ key: string; label: string; clear: () => void }> = []
    if (statusFilter !== 'semua') {
      chips.push({
        key: 'status',
        label: `Status: ${accountStatusLabel(statusFilter)}`,
        clear: () => updateParams({ status: null }),
      })
    }
    if (roleFilter) {
      chips.push({
        key: 'role',
        label: `Role: ${roleLabel(roleFilter)}`,
        clear: () => updateParams({ role: null }),
      })
    }
    if (teamFilter) {
      const teamName = teams.data?.items.find((team) => team.id === teamFilter)?.name ?? 'Tim'
      chips.push({ key: 'team', label: `Tim: ${teamName}`, clear: () => updateParams({ team: null }) })
    }
    if (effectiveSearch) {
      chips.push({
        key: 'search',
        label: `Cari: “${effectiveSearch}”`,
        clear: () => {
          setSearchInput('')
          updateParams({ search: null })
        },
      })
    }
    return chips
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [statusFilter, roleFilter, teamFilter, effectiveSearch, teams.data])

  const hasFilter = activeFilters.length > 0 || statusFilter !== 'semua'
  const clearAll = () => {
    setSearchInput('')
    const next = new URLSearchParams()
    next.set('status', 'semua')
    setSearchParams(next, { replace: true })
  }

  return (
    <>
      <PageHeading
        title="Daftar karyawan"
        subtitle={`Kelola akun, role, tim, dan manajer. ${activeCount.data?.pagination.total_items ?? 0} aktif • ${inactiveCount.data?.pagination.total_items ?? 0} nonaktif.`}
        actions={
          <Button icon={<UserPlus size={15} />} onClick={() => navigate('/app/people/new')}>
            Tambah akun
          </Button>
        }
      />

      <Card className="p-6">
        <div className="flex flex-wrap items-center gap-3">
          <SearchInput
            value={searchInput}
            onChange={setSearchInput}
            placeholder="Cari nama atau email…"
            className="min-w-[220px] flex-1 sm:max-w-[360px]"
          />
          <div className="flex flex-1 flex-wrap items-center gap-3 sm:justify-end">
            <Select
              value={roleFilter}
              onChange={(event) => updateParams({ role: event.target.value || null })}
              className="w-[150px]"
              aria-label="Filter role"
            >
              <option value="">Semua role</option>
              <option value="karyawan">Karyawan</option>
              <option value="manajer">Manajer</option>
              <option value="admin_hr">Admin / HR</option>
            </Select>
            <Select
              value={teamFilter}
              onChange={(event) => updateParams({ team: event.target.value || null })}
              className="w-[150px]"
              aria-label="Filter tim"
            >
              <option value="">Semua tim</option>
              {teams.data?.items.map((team) => (
                <option key={team.id} value={team.id}>
                  {team.name}
                </option>
              ))}
            </Select>
            <Select
              value={statusFilter}
              onChange={(event) => updateParams({ status: event.target.value })}
              className={cx('w-[150px]', statusFilter !== 'semua' && '[&_select]:border-accent/60 [&_select]:text-accent')}
              aria-label="Filter status"
            >
              <option value="semua">Semua status</option>
              <option value="active">Status: Aktif</option>
              <option value="inactive">Status: Nonaktif</option>
              <option value="pending_activation">Menunggu aktivasi</option>
            </Select>
          </div>
        </div>

        {(activeFilters.length > 0 || statusFilter !== 'semua') && (
          <div className="mt-4 flex flex-wrap items-center gap-2">
            <span className="text-[11px] text-ink-3">Filter aktif</span>
            {activeFilters.map((chip) => (
              <button
                key={chip.key}
                type="button"
                onClick={chip.clear}
                className="focus-ring inline-flex h-7 items-center gap-1.5 rounded-md bg-accent/12 px-2.5 text-[11px] font-medium text-accent transition-colors hover:bg-accent/20"
              >
                {chip.label}
                <span className="text-sm leading-none">×</span>
              </button>
            ))}
            <button
              type="button"
              onClick={clearAll}
              className="ml-auto text-xs text-ink-2 transition-colors hover:text-ink"
            >
              Bersihkan filter
            </button>
          </div>
        )}

        {employees.error ? (
          <ErrorState className="mt-5" message={errorMessage(employees.error)} onRetry={employees.reload} />
        ) : employees.loading && !employees.data ? (
          <LoadingBlock className="mt-5" rows={7} />
        ) : (employees.data?.items.length ?? 0) === 0 ? (
          <EmptyState
            icon={<Users size={20} />}
            title="Tidak ada karyawan yang cocok"
            description="Ubah kata kunci atau bersihkan filter untuk melihat daftar lainnya."
            action={
              hasFilter ? (
                <Button variant="secondary" size="sm" onClick={clearAll}>
                  Bersihkan filter
                </Button>
              ) : undefined
            }
          />
        ) : (
          <>
            <TableWrap className="mt-5">
              <thead>
                <tr>
                  <Th>Karyawan</Th>
                  <Th>Role</Th>
                  <Th>Tim</Th>
                  <Th>Manajer</Th>
                  <Th>Status</Th>
                  <Th className="text-right">Aksi</Th>
                </tr>
              </thead>
              <tbody>
                {employees.data?.items.map((employee) => (
                  <Tr key={employee.id} onClick={() => navigate(`/app/people/${employee.id}`)}>
                    <Td>
                      <div className="flex items-center gap-3">
                        <Avatar name={employee.name} size="md" />
                        <div className="min-w-0">
                          <p className="truncate text-[13px] font-semibold text-ink">{employee.name}</p>
                          <p className="truncate text-[11px] text-ink-3">{employee.email}</p>
                        </div>
                      </div>
                    </Td>
                    <Td>
                      <RoleBadge role={employee.role} />
                    </Td>
                    <Td className="text-[13px] text-ink-2">{employee.team?.name ?? '—'}</Td>
                    <Td>
                      {employee.manager ? (
                        <span className="flex items-center gap-2 text-[13px] text-ink">
                          <Avatar name={employee.manager.name} size="xs" />
                          {employee.manager.name}
                        </span>
                      ) : (
                        <span className="text-ink-3">—</span>
                      )}
                    </Td>
                    <Td>
                      <AccountStatusBadge status={employee.status} />
                    </Td>
                    <Td className="text-right">
                      <span className="inline-flex h-8 w-8 items-center justify-center rounded-lg text-ink-3">
                        <MoreHorizontal size={16} />
                      </span>
                    </Td>
                  </Tr>
                ))}
              </tbody>
            </TableWrap>
            <Pagination
              page={employees.data?.pagination.page ?? 1}
              totalPages={employees.data?.pagination.total_pages ?? 0}
              totalItems={employees.data?.pagination.total_items ?? 0}
              perPage={10}
              onPage={(nextPage) => updateParams({ page: nextPage > 1 ? String(nextPage) : null }, false)}
            />
          </>
        )}
      </Card>
    </>
  )
}

function ManagerTeamMembers() {
  const { profile } = useAuth()
  const { globalSearch } = useShell()
  const [search, setSearch] = useState('')
  const [page, setPage] = useState(1)
  const members = useAsync((signal) => api.get<MemberList>('/team-members', { per_page: 100 }, signal), [])

  const teamName = profile?.team?.name ?? profile?.team_id ?? 'tim Anda'
  const allMembers = members.data?.items ?? []
  const activeCount = allMembers.filter((member) => member.status === 'active').length
  const inactiveCount = allMembers.filter((member) => member.status !== 'active').length
  const term = (search || globalSearch).trim().toLowerCase()
  const filtered = term
    ? allMembers.filter(
        (member) =>
          member.name.toLowerCase().includes(term) ||
          member.email.toLowerCase().includes(term) ||
          (member.position ?? '').toLowerCase().includes(term),
      )
    : allMembers
  const totalPages = Math.max(1, Math.ceil(filtered.length / 10))
  const safePage = Math.min(page, totalPages)
  const pageItems = filtered.slice((safePage - 1) * 10, safePage * 10)

  return (
    <>
      <PageHeading
        title="Anggota tim"
        subtitle={`${activeCount} anggota aktif di tim ${profile?.team?.name ?? 'Anda'}. Hanya data tim Anda yang ditampilkan.`}
      />

      <Card className="p-6">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div>
            <div className="flex items-center gap-2.5">
              <h2 className="text-lg font-semibold text-ink">Anggota tim</h2>
              <span className="mono-label">{allMembers.length} Anggota</span>
            </div>
            <p className="mt-0.5 text-xs text-ink-2">
              {activeCount} aktif • {inactiveCount} nonaktif
            </p>
          </div>
        </div>

        <div className="mt-4 flex flex-wrap items-center gap-3">
          <SearchInput
            value={search}
            onChange={(value) => {
              setSearch(value)
              setPage(1)
            }}
            placeholder="Cari nama, email, atau jabatan…"
            className="min-w-[220px] flex-1 sm:max-w-[360px]"
          />
          <span className="inline-flex h-8 items-center gap-2 rounded-lg border border-accent/25 bg-accent/10 px-3 text-xs font-medium text-accent">
            Cakupan: {teamName}
          </span>
        </div>

        {members.error ? (
          <ErrorState className="mt-5" message={errorMessage(members.error)} onRetry={members.reload} />
        ) : members.loading && !members.data ? (
          <LoadingBlock className="mt-5" rows={7} />
        ) : pageItems.length === 0 ? (
          <EmptyState
            icon={<Search size={20} />}
            title="Tidak ada anggota yang cocok"
            description="Coba kata kunci lain untuk mencari nama, email, atau jabatan anggota tim."
          />
        ) : (
          <>
            <TableWrap className="mt-5">
              <thead>
                <tr>
                  <Th>Anggota</Th>
                  <Th>Jabatan</Th>
                  <Th>Tim</Th>
                  <Th>Status akun</Th>
                </tr>
              </thead>
              <tbody>
                {pageItems.map((member) => (
                  <Tr key={member.id}>
                    <Td>
                      <div className="flex items-center gap-3">
                        <Avatar name={member.name} size="md" />
                        <div className="min-w-0">
                          <p className="truncate text-[13px] font-semibold text-ink">{member.name}</p>
                          <p className="truncate text-[11px] text-ink-3">{member.email}</p>
                        </div>
                      </div>
                    </Td>
                    <Td className="text-[13px] text-ink-2">{member.position || '—'}</Td>
                    <Td className="text-[13px] text-ink-2">{member.team?.name ?? '—'}</Td>
                    <Td>
                      <AccountStatusBadge status={member.status} />
                    </Td>
                  </Tr>
                ))}
              </tbody>
            </TableWrap>
            <Pagination
              page={safePage}
              totalPages={totalPages}
              totalItems={filtered.length}
              perPage={10}
              onPage={setPage}
            />
          </>
        )}
      </Card>
    </>
  )
}
