// Package correction menangani pengajuan koreksi absensi, alur persetujuan
// Admin/HR, pembatasan akses Manajer terhadap anggota tim, dan audit trail.
package correction

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"employee-management/backend/internal/attendance"
	"employee-management/backend/internal/auth"
)

// Status pengajuan sesuai erd.md.
const (
	StatusPending  = "menunggu"
	StatusApproved = "disetujui"
	StatusRejected = "ditolak"
)

// Jenis masalah koreksi sesuai erd.md.
const (
	ProblemForgotCheckIn  = "lupa_check_in"
	ProblemForgotCheckOut = "lupa_check_out"
	ProblemWrongTime      = "waktu_tercatat_keliru"
	ProblemOther          = "lainnya"
)

// Keputusan yang dikirim Admin/HR.
const (
	DecisionApprove = "approve"
	DecisionReject  = "reject"
)

const (
	defaultListPage    = 1
	defaultListPerPage = 10
	maxListPerPage     = 100

	maxReasonLength       = 1000
	maxDecisionNoteLength = 1000

	dateLayout = "2006-01-02"
)

// RequestInput adalah isi pengajuan yang masih berupa teks dari klien.
// Validasi format dan aturan bisnis dilakukan service agar semua kesalahan
// field dapat dikumpulkan sekaligus.
type RequestInput struct {
	WorkDate           string  `json:"work_date"`
	ProblemType        string  `json:"problem_type"`
	ProposedCheckInAt  *string `json:"proposed_check_in_at"`
	ProposedCheckOutAt *string `json:"proposed_check_out_at"`
	Reason             string  `json:"reason"`
}

// DecisionInput adalah keputusan Admin/HR atas satu pengajuan.
type DecisionInput struct {
	Decision     string  `json:"decision"`
	DecisionNote *string `json:"decision_note"`
}

// ListFilter adalah filter daftar pengajuan yang sudah divalidasi handler.
type ListFilter struct {
	Status     string
	EmployeeID string
	TeamID     string
	Search     string
	From       string
	To         string
	Page       int
	PerPage    int
}

// EmployeeSummary adalah identitas karyawan subjek koreksi.
type EmployeeSummary struct {
	ID     string    `json:"id"`
	Name   string    `json:"name"`
	Email  string    `json:"email"`
	Role   auth.Role `json:"role"`
	TeamID *string   `json:"team_id"`
}

// ActorSummary adalah identitas pembuat atau peninjau pengajuan.
type ActorSummary struct {
	ID    string    `json:"id"`
	Name  string    `json:"name"`
	Email string    `json:"email"`
	Role  auth.Role `json:"role"`
}

// CurrentAttendanceView adalah ringkasan catatan absensi saat ini untuk
// employee_id + work_date pengajuan (bisa null bila belum ada absensi).
type CurrentAttendanceView struct {
	ID         string     `json:"id"`
	CheckInAt  time.Time  `json:"check_in_at"`
	CheckOutAt *time.Time `json:"check_out_at"`
	Status     string     `json:"status"`
}

// CorrectionView adalah representasi pengajuan pada respons list dan detail.
type CorrectionView struct {
	ID                 string                 `json:"id"`
	Employee           EmployeeSummary        `json:"employee"`
	WorkDate           string                 `json:"work_date"`
	ProblemType        string                 `json:"problem_type"`
	ProposedCheckInAt  *time.Time             `json:"proposed_check_in_at"`
	ProposedCheckOutAt *time.Time             `json:"proposed_check_out_at"`
	Reason             string                 `json:"reason"`
	Status             string                 `json:"status"`
	CreatedBy          ActorSummary           `json:"created_by"`
	ReviewedBy         *ActorSummary          `json:"reviewed_by"`
	DecisionNote       *string                `json:"decision_note"`
	DecidedAt          *time.Time             `json:"decided_at"`
	CreatedAt          time.Time              `json:"created_at"`
	UpdatedAt          time.Time              `json:"updated_at"`
	CurrentAttendance  *CurrentAttendanceView `json:"current_attendance"`
}

// ListFilterView menampilkan filter efektif daftar pengajuan.
type ListFilterView struct {
	Status     *string `json:"status"`
	EmployeeID *string `json:"employee_id"`
	TeamID     *string `json:"team_id"`
	Search     *string `json:"search"`
	From       *string `json:"from"`
	To         *string `json:"to"`
}

// ListView adalah respons GET /api/v1/corrections.
type ListView struct {
	Items      []CorrectionView      `json:"items"`
	Pagination attendance.Pagination `json:"pagination"`
	Filter     ListFilterView        `json:"filter"`
}

// HistoryItem adalah satu baris riwayat pengajuan koreksi.
type HistoryItem struct {
	ID        int64           `json:"id"`
	Action    string          `json:"action"`
	Actor     ActorSummary    `json:"actor"`
	Changes   json.RawMessage `json:"changes"`
	CreatedAt time.Time       `json:"created_at"`
}

// HistoriesView adalah respons GET /api/v1/corrections/:id/histories.
type HistoriesView struct {
	CorrectionID string        `json:"correction_id"`
	Items        []HistoryItem `json:"items"`
}

// ValidationError membawa pesan kesalahan per field.
type ValidationError struct {
	Fields map[string]string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("validasi gagal pada %d field", len(e.Fields))
}

// Error domain yang dipetakan handler ke respons HTTP.
var (
	ErrNotFound                  = errors.New("pengajuan koreksi tidak ditemukan")
	ErrForbidden                 = errors.New("aksi tidak diizinkan")
	ErrNotPending                = errors.New("pengajuan sudah diputuskan")
	ErrDuplicatePending          = errors.New("pengajuan menunggu duplikat")
	ErrNotApplicable             = errors.New("pengajuan tidak dapat diterapkan")
	ErrOrganizationNotConfigured = errors.New("pengaturan organisasi tidak ditemukan")
)

var errUserNotFound = errors.New("pengguna tidak ditemukan")
