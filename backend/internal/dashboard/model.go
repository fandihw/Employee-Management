// Package dashboard menyediakan ringkasan kehadiran untuk Manajer (anggota
// timnya) dan Admin/HR (seluruh organisasi) berdasarkan data absensi tersimpan.
package dashboard

import (
	"errors"
	"fmt"
	"time"

	"employee-management/backend/internal/attendance"
	"employee-management/backend/internal/auth"
)

const (
	ScopeOrganization = "organization"
	ScopeTeam         = "team"

	StatusBelumCheckIn = attendance.StatusBelumCheckIn
	StatusSudahCheckIn = attendance.StatusSudahCheckIn
	StatusTerlambat    = attendance.StatusTerlambat

	defaultPage    = 1
	defaultPerPage = 10
	maxPerPage     = 100
	maxSearch      = 100

	dateLayout = "2006-01-02"
)

// Filter adalah parameter GET /api/v1/dashboard yang sudah divalidasi handler.
type Filter struct {
	Date    string
	Status  string
	Search  string
	Page    int
	PerPage int
}

// TeamSummary adalah ringkasan tim untuk scope Manajer.
type TeamSummary struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// EmployeeSummary adalah identitas karyawan pada daftar dashboard.
type EmployeeSummary struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	Email        string    `json:"email"`
	Role         auth.Role `json:"role"`
	EmployeeCode *string   `json:"employee_code"`
	Position     *string   `json:"position"`
	TeamID       *string   `json:"team_id"`
}

// Summary adalah KPI dashboard. SudahCheckIn mencakup seluruh catatan absensi
// (tepat waktu maupun terlambat); Terlambat adalah subset dari SudahCheckIn.
type Summary struct {
	Total        int64 `json:"total"`
	SudahCheckIn int64 `json:"sudah_check_in"`
	Terlambat    int64 `json:"terlambat"`
	BelumCheckIn int64 `json:"belum_check_in"`
}

// Item adalah satu baris karyawan beserta status absensinya pada tanggal kerja.
type Item struct {
	Employee      EmployeeSummary `json:"employee"`
	WorkDate      string          `json:"work_date"`
	Status        string          `json:"status"`
	CheckInAt     *time.Time      `json:"check_in_at"`
	CheckOutAt    *time.Time      `json:"check_out_at"`
	HasCorrection bool            `json:"has_correction"`
	AttendanceID  *string         `json:"attendance_id"`
	Source        *string         `json:"source"`
}

// FilterView menampilkan filter efektif pada respons.
type FilterView struct {
	Date   string  `json:"date"`
	Status *string `json:"status"`
	Search *string `json:"search"`
}

// View adalah respons GET /api/v1/dashboard.
type View struct {
	Date       string                `json:"date"`
	Timezone   string                `json:"timezone"`
	Scope      string                `json:"scope"`
	Team       *TeamSummary          `json:"team"`
	Summary    Summary               `json:"summary"`
	Items      []Item                `json:"items"`
	Pagination attendance.Pagination `json:"pagination"`
	Filter     FilterView            `json:"filter"`
}

// ValidationError membawa pesan kesalahan per field.
type ValidationError struct {
	Fields map[string]string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("validasi gagal pada %d field", len(e.Fields))
}

// Error domain dashboard.
var ErrForbidden = errors.New("aksi tidak diizinkan")
