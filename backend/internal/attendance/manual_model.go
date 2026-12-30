package attendance

import (
	"errors"
	"fmt"
	"time"
)

const (
	SourceWeb              = "web"
	SourceManualCorrection = "koreksi_manual"
	SourceCorrection       = "koreksi_pengajuan"

	AuditActionManual  = "koreksi_manual"
	AuditActionRequest = "koreksi_pengajuan"

	ManualActionCreated = "created"
	ManualActionUpdated = "updated"

	maxReasonLength = 1000

	invalidManualTimeMessage = "Format waktu tidak valid. Gunakan RFC3339 (contoh 2026-12-29T08:00:00+07:00)."
)

// ManualCorrectionInput adalah payload koreksi manual Admin/HR.
type ManualCorrectionInput struct {
	EmployeeID string  `json:"employee_id"`
	WorkDate   string  `json:"work_date"`
	CheckInAt  *string `json:"check_in_at"`
	CheckOutAt *string `json:"check_out_at"`
	Reason     string  `json:"reason"`
}

// UserSummary adalah identitas ringkas pengguna pada audit/absensi manual.
type UserSummary struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
	Role  string `json:"role"`
}

// SnapshotView adalah snapshot jadwal yang tersimpan pada absensi.
type SnapshotView struct {
	ScheduleID           string `json:"work_schedule_id"`
	Scope                string `json:"schedule_scope"`
	ScheduledStart       string `json:"scheduled_start"`
	ScheduledEnd         string `json:"scheduled_end"`
	LateToleranceMinutes int    `json:"late_tolerance_minutes"`
	Timezone             string `json:"timezone"`
}

// AttendanceDetailView adalah representasi aman satu catatan absensi untuk
// respons koreksi manual.
type AttendanceDetailView struct {
	ID            string       `json:"id"`
	Employee      UserSummary  `json:"employee"`
	WorkDate      string       `json:"work_date"`
	CheckInAt     time.Time    `json:"check_in_at"`
	CheckOutAt    *time.Time   `json:"check_out_at"`
	Status        string       `json:"status"`
	Source        string       `json:"source"`
	HasCorrection bool         `json:"has_correction"`
	Schedule      SnapshotView `json:"schedule"`
}

// AuditLogView adalah satu baris attendance_audit_logs yang aman dikirim.
type AuditLogView struct {
	ID                  int64       `json:"id"`
	AttendanceID        string      `json:"attendance_id"`
	WorkDate            string      `json:"work_date"`
	Employee            UserSummary `json:"employee"`
	Actor               UserSummary `json:"actor"`
	Action              string      `json:"action"`
	OldCheckInAt        *time.Time  `json:"old_check_in_at"`
	NewCheckInAt        *time.Time  `json:"new_check_in_at"`
	OldCheckOutAt       *time.Time  `json:"old_check_out_at"`
	NewCheckOutAt       *time.Time  `json:"new_check_out_at"`
	OldStatus           *string     `json:"old_status"`
	NewStatus           *string     `json:"new_status"`
	Reason              string      `json:"reason"`
	CorrectionRequestID *string     `json:"correction_request_id"`
	CreatedAt           time.Time   `json:"created_at"`
}

// ManualCorrectionResult adalah respons POST /api/v1/attendance/manual-corrections.
type ManualCorrectionResult struct {
	Action     string               `json:"action"`
	Attendance AttendanceDetailView `json:"attendance"`
	AuditLog   AuditLogView         `json:"audit_log"`
}

// AuditLogFilter adalah filter GET /api/v1/attendance/audit-logs.
type AuditLogFilter struct {
	EmployeeID   string
	AttendanceID string
	Action       string
	From         string
	To           string
	Page         int
	PerPage      int
}

// AuditLogFilterView menampilkan filter efektif audit log.
type AuditLogFilterView struct {
	EmployeeID   *string `json:"employee_id"`
	AttendanceID *string `json:"attendance_id"`
	Action       *string `json:"action"`
	From         *string `json:"from"`
	To           *string `json:"to"`
	Timezone     string  `json:"timezone"`
}

// AuditLogListView adalah respons GET /api/v1/attendance/audit-logs.
type AuditLogListView struct {
	Items      []AuditLogView     `json:"items"`
	Pagination Pagination         `json:"pagination"`
	Filter     AuditLogFilterView `json:"filter"`
}

// ValidationError membawa pesan kesalahan per field.
type ValidationError struct {
	Fields map[string]string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("validasi gagal pada %d field", len(e.Fields))
}

// Error domain koreksi manual dan audit.
var (
	ErrForbidden        = errors.New("aksi tidak diizinkan")
	ErrEmployeeNotFound = errors.New("karyawan tidak ditemukan")
)
