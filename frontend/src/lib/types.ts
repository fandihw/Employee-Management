export type Role = 'karyawan' | 'manajer' | 'admin_hr'
export type UserStatus = 'pending_activation' | 'active' | 'inactive'
export type AttendanceStatus = 'belum_check_in' | 'sudah_check_in' | 'terlambat'
export type ProblemType = 'lupa_check_in' | 'lupa_check_out' | 'waktu_tercatat_keliru' | 'lainnya'
export type CorrectionStatus = 'menunggu' | 'disetujui' | 'ditolak'
export type Source = 'web' | 'koreksi_manual' | 'koreksi_pengajuan'

export interface User {
  id: string
  name: string
  email: string
  role: Role
  status: UserStatus
  employee_code: string | null
  position: string | null
  team_id: string | null
  manager_id: string | null
  must_change_password: boolean
  created_at: string
  updated_at: string
}

export interface TeamSummary {
  id: string
  name: string
}

export interface ManagerSummary {
  id: string
  name: string
  email: string
}

export interface Profile extends User {
  team: TeamSummary | null
  manager: ManagerSummary | null
  organization_timezone: string
}

export interface LoginResult {
  token: string
  token_type: string
  expires_at: string
  user: User
}

export interface Pagination {
  page: number
  per_page: number
  total_items: number
  total_pages: number
  has_previous: boolean
  has_next: boolean
}

export interface ScheduleView {
  id: string
  scope: 'organization' | 'individual'
  employee: { id: string; name: string; email: string } | null
  work_start: string
  work_end: string
  late_tolerance_minutes: number
  late_after: string
  work_days: number[]
  timezone: string
  effective_from: string
  effective_to: string | null
  created_by: { id: string; name: string; email: string } | null
  updated_by: { id: string; name: string; email: string } | null
  created_at: string
  updated_at: string
}

export interface OrganizationSchedule {
  schedule: ScheduleView | null
  timezone: string
}

export interface TodayView {
  work_date: string
  server_time: string
  timezone: string
  is_workday: boolean
  status: AttendanceStatus
  check_in_at: string | null
  check_out_at: string | null
  has_correction: boolean
  can_check_in: boolean
  can_check_out: boolean
  schedule: ScheduleView
}

export interface HistoryItem {
  id: string
  work_date: string
  check_in_at: string
  check_out_at: string | null
  status: AttendanceStatus
  has_correction: boolean
}

export interface HistoryView {
  items: HistoryItem[]
  pagination: Pagination
  filter: {
    month: string | null
    from: string | null
    to: string | null
    status: AttendanceStatus | null
    timezone: string
  }
}

export interface CorrectionEmployee {
  id: string
  name: string
  email: string
  role: Role
  team_id: string | null
}

export interface ActorSummary {
  id: string
  name: string
  email: string
  role: Role
}

export interface CurrentAttendance {
  id: string
  check_in_at: string
  check_out_at: string | null
  status: AttendanceStatus
}

export interface CorrectionView {
  id: string
  employee: CorrectionEmployee
  work_date: string
  problem_type: ProblemType
  proposed_check_in_at: string | null
  proposed_check_out_at: string | null
  reason: string
  status: CorrectionStatus
  created_by: ActorSummary
  reviewed_by: ActorSummary | null
  decision_note: string | null
  decided_at: string | null
  created_at: string
  updated_at: string
  current_attendance: CurrentAttendance | null
}

export interface CorrectionList {
  items: CorrectionView[]
  pagination: Pagination
  filter: {
    status: CorrectionStatus | null
    employee_id: string | null
    team_id: string | null
    search: string | null
    from: string | null
    to: string | null
  }
}

export interface HistoryEntry {
  id: number
  action: 'created' | 'updated' | 'approved' | 'rejected'
  actor: ActorSummary
  changes: Record<string, unknown> | null
  created_at: string
}

export interface HistoriesView {
  correction_id: string
  items: HistoryEntry[]
}

export interface CreatorSummary {
  id: string
  name: string
  email: string
}

export interface TeamView {
  id: string
  name: string
  description: string | null
  member_count: number
  created_by: CreatorSummary | null
  created_at: string
  updated_at: string
}

export interface TeamList {
  items: TeamView[]
  pagination: Pagination
  filter: { search: string | null }
}

export interface EmployeeView {
  id: string
  name: string
  email: string
  role: Role
  status: UserStatus
  employee_code: string | null
  position: string | null
  team: TeamSummary | null
  manager: ManagerSummary | null
  must_change_password: boolean
  created_by: CreatorSummary | null
  created_at: string
  updated_at: string
}

export interface EmployeeList {
  items: EmployeeView[]
  pagination: Pagination
  filter: {
    search: string | null
    role: string | null
    status: string | null
    team_id: string | null
    manager_id: string | null
  }
}

export interface CreateEmployeeResult {
  employee: EmployeeView
  temporary_password: string
}

export interface TeamMemberView {
  id: string
  name: string
  email: string
  role: Role
  status: UserStatus
  employee_code: string | null
  position: string | null
  team: TeamSummary | null
  created_at: string
  updated_at: string
}

export interface MemberList {
  items: TeamMemberView[]
  pagination: Pagination
  filter: { search: string | null }
}

export interface DashboardSummary {
  total: number
  sudah_check_in: number
  terlambat: number
  belum_check_in: number
}

export interface DashboardItem {
  employee: {
    id: string
    name: string
    email: string
    role: Role
    employee_code: string | null
    position: string | null
    team_id: string | null
  }
  work_date: string
  status: AttendanceStatus
  check_in_at: string | null
  check_out_at: string | null
  has_correction: boolean
  attendance_id: string | null
  source: Source | null
}

export interface DashboardView {
  date: string
  timezone: string
  scope: 'organization' | 'team'
  team: TeamSummary | null
  summary: DashboardSummary
  items: DashboardItem[]
  pagination: Pagination
  filter: { date: string; status: string | null; search: string | null }
}

export interface AuditLogView {
  id: number
  attendance_id: string
  work_date: string
  employee: { id: string; name: string; email: string; role: Role }
  actor: { id: string; name: string; email: string; role: Role }
  action: 'koreksi_manual' | 'koreksi_pengajuan'
  old_check_in_at: string | null
  new_check_in_at: string | null
  old_check_out_at: string | null
  new_check_out_at: string | null
  old_status: string | null
  new_status: string | null
  reason: string
  correction_request_id: string | null
  created_at: string
}

export interface RecordItem {
  id: string
  employee: {
    id: string
    name: string
    email: string
    role: Role
    position: string | null
    employee_code: string | null
    team_id: string | null
    team_name: string | null
  }
  work_date: string
  check_in_at: string
  check_out_at: string | null
  status: AttendanceStatus
  source: Source
  has_correction: boolean
  pending_correction: boolean
}

export interface RecordsList {
  items: RecordItem[]
  pagination: Pagination
  filter: {
    search: string | null
    employee_id: string | null
    from: string | null
    to: string | null
    status: string | null
    team_id: string | null
    corrected: boolean | null
    timezone: string
  }
}

export interface RecordCorrectionSummary {
  id: string
  problem_type: ProblemType
  status: CorrectionStatus
  proposed_check_in_at: string | null
  proposed_check_out_at: string | null
  reason: string
  decision_note: string | null
  created_at: string
  decided_at: string | null
}

export interface RecordDetail {
  attendance: {
    id: string
    work_date: string
    check_in_at: string
    check_out_at: string | null
    status: AttendanceStatus
    source: Source
    has_correction: boolean
    created_at: string
    updated_at: string
  }
  employee: {
    id: string
    name: string
    email: string
    role: Role
    position: string | null
    employee_code: string | null
    team_id: string | null
    team: TeamSummary | null
    manager_id: string | null
    manager: { id: string; name: string; email: string } | null
  }
  schedule: {
    work_schedule_id: string
    schedule_scope: 'organization' | 'individual'
    scheduled_start: string
    scheduled_end: string
    late_tolerance_minutes: number
    late_after: string
    timezone: string
  }
  audit_logs: AuditLogView[]
  corrections: RecordCorrectionSummary[]
}

export interface IndividualScheduleItem {
  employee: {
    id: string
    name: string
    email: string
    position: string | null
    status: UserStatus
    team_id: string | null
    team_name: string | null
  }
  schedule: ScheduleView | null
}

export interface IndividualScheduleList {
  items: IndividualScheduleItem[]
  organization_schedule: ScheduleView | null
  timezone: string
}

export interface ScheduleAuditLog {
  id: number
  work_schedule_id: string
  scope: 'organization' | 'individual'
  employee: { id: string; name: string; email: string } | null
  actor: { id: string; name: string; email: string }
  before_values: Record<string, unknown> | null
  after_values: Record<string, unknown> | null
  effective_from: string
  created_at: string
}

export interface ScheduleAuditLogList {
  items: ScheduleAuditLog[]
  pagination: Pagination
  scope: string
}

export interface IndividualScheduleView {
  employee: { id: string; name: string; email: string }
  schedule: ScheduleView | null
  organization_schedule: ScheduleView | null
}
