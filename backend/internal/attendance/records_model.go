package attendance

import (
	"time"
)

// RecordsEmployeeView adalah identitas karyawan pada daftar catatan absensi.
type RecordsEmployeeView struct {
	ID           string  `json:"id"`
	Name         string  `json:"name"`
	Email        string  `json:"email"`
	Role         string  `json:"role"`
	Position     *string `json:"position"`
	EmployeeCode *string `json:"employee_code"`
	TeamID       *string `json:"team_id"`
	TeamName     *string `json:"team_name"`
}

// RecordItem adalah satu baris catatan absensi pada GET /api/v1/attendance/records.
type RecordItem struct {
	ID                string              `json:"id"`
	Employee          RecordsEmployeeView `json:"employee"`
	WorkDate          string              `json:"work_date"`
	CheckInAt         time.Time           `json:"check_in_at"`
	CheckOutAt        *time.Time          `json:"check_out_at"`
	Status            string              `json:"status"`
	Source            string              `json:"source"`
	HasCorrection     bool                `json:"has_correction"`
	PendingCorrection bool                `json:"pending_correction"`
}

// RecordsFilter adalah filter daftar absensi yang sudah divalidasi handler.
type RecordsFilter struct {
	Search     string
	EmployeeID string
	From       string
	To         string
	Status     string
	TeamID     string
	Corrected  bool
	Page       int
	PerPage    int
}

// RecordsFilterView menampilkan filter efektif daftar absensi.
type RecordsFilterView struct {
	Search     *string `json:"search"`
	EmployeeID *string `json:"employee_id"`
	From       *string `json:"from"`
	To         *string `json:"to"`
	Status     *string `json:"status"`
	TeamID     *string `json:"team_id"`
	Corrected  *bool   `json:"corrected"`
	Timezone   string  `json:"timezone"`
}

// RecordsListView adalah respons GET /api/v1/attendance/records.
type RecordsListView struct {
	Items      []RecordItem      `json:"items"`
	Pagination Pagination        `json:"pagination"`
	Filter     RecordsFilterView `json:"filter"`
}

// RecordTeamView adalah ringkasan tim pada detail absensi.
type RecordTeamView struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// RecordManagerView adalah ringkasan atasan langsung pada detail absensi.
type RecordManagerView struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

// RecordDetailAttendance adalah data catatan absensi pada detail.
type RecordDetailAttendance struct {
	ID            string     `json:"id"`
	WorkDate      string     `json:"work_date"`
	CheckInAt     time.Time  `json:"check_in_at"`
	CheckOutAt    *time.Time `json:"check_out_at"`
	Status        string     `json:"status"`
	Source        string     `json:"source"`
	HasCorrection bool       `json:"has_correction"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

// RecordDetailEmployee adalah identitas karyawan pada detail absensi.
type RecordDetailEmployee struct {
	ID           string             `json:"id"`
	Name         string             `json:"name"`
	Email        string             `json:"email"`
	Role         string             `json:"role"`
	Position     *string            `json:"position"`
	EmployeeCode *string            `json:"employee_code"`
	TeamID       *string            `json:"team_id"`
	Team         *RecordTeamView    `json:"team"`
	ManagerID    *string            `json:"manager_id"`
	Manager      *RecordManagerView `json:"manager"`
}

// RecordScheduleSnapshot adalah snapshot jadwal yang tersimpan pada absensi.
type RecordScheduleSnapshot struct {
	WorkScheduleID       string `json:"work_schedule_id"`
	ScheduleScope        string `json:"schedule_scope"`
	ScheduledStart       string `json:"scheduled_start"`
	ScheduledEnd         string `json:"scheduled_end"`
	LateToleranceMinutes int    `json:"late_tolerance_minutes"`
	LateAfter            string `json:"late_after"`
	Timezone             string `json:"timezone"`
}

// RecordCorrectionSummary adalah ringkasan pengajuan koreksi yang terkait
// dengan satu catatan absensi (employee_id + work_date).
type RecordCorrectionSummary struct {
	ID                 string     `json:"id"`
	ProblemType        string     `json:"problem_type"`
	Status             string     `json:"status"`
	ProposedCheckInAt  *time.Time `json:"proposed_check_in_at"`
	ProposedCheckOutAt *time.Time `json:"proposed_check_out_at"`
	Reason             string     `json:"reason"`
	DecisionNote       *string    `json:"decision_note"`
	CreatedAt          time.Time  `json:"created_at"`
	DecidedAt          *time.Time `json:"decided_at"`
}

// RecordDetailView adalah respons GET /api/v1/attendance/records/:id.
type RecordDetailView struct {
	Attendance  RecordDetailAttendance    `json:"attendance"`
	Employee    RecordDetailEmployee      `json:"employee"`
	Schedule    RecordScheduleSnapshot    `json:"schedule"`
	AuditLogs   []AuditLogView            `json:"audit_logs"`
	Corrections []RecordCorrectionSummary `json:"corrections"`
}
