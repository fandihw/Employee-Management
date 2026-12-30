// Package attendance menangani absensi harian: status hari ini, check-in, dan
// check-out berbasis waktu server.
package attendance

import (
	"errors"
	"time"
)

// Nilai status absensi yang dikirim ke klien. Status belum_check_in adalah
// status turunan untuk hari kerja yang belum memiliki catatan absensi.
const (
	StatusBelumCheckIn = "belum_check_in"
	StatusSudahCheckIn = "sudah_check_in"
	StatusTerlambat    = "terlambat"
)

// Scope jadwal kerja sesuai erd.md.
const (
	ScopeOrganization = "organization"
	ScopeIndividual   = "individual"
)

const dateLayout = "2006-01-02"
const hhmmLayout = "15:04"

const (
	defaultHistoryPage    = 1
	defaultHistoryPerPage = 10
	maxHistoryPerPage     = 100
)

// WorkSchedule adalah jadwal efektif yang berlaku untuk seorang pengguna pada
// tanggal kerja tertentu.
type WorkSchedule struct {
	ID                   string
	Scope                string
	UserID               string
	WorkStart            string // HH:MM
	WorkEnd              string // HH:MM
	LateToleranceMinutes int
	WorkDays             []int16 // ISO 1=Senin ... 7=Minggu
	Timezone             string
	EffectiveFrom        string // YYYY-MM-DD
	EffectiveTo          *string
}

// AttendanceRecord adalah baris attendances yang sudah tersimpan.
type AttendanceRecord struct {
	ID            string
	UserID        string
	WorkDate      string
	CheckInAt     time.Time
	CheckOutAt    *time.Time
	Status        string
	Source        string
	HasCorrection bool
}

// InsertAttendanceInput adalah data yang dibutuhkan untuk membuat catatan
// check-in beserta snapshot jadwalnya.
type InsertAttendanceInput struct {
	UserID               string
	WorkDate             string
	CheckInAt            time.Time
	Status               string
	WorkScheduleID       string
	ScheduleScope        string
	ScheduledStart       string
	ScheduledEnd         string
	LateToleranceMinutes int
	Timezone             string
}

// ScheduleView adalah representasi jadwal pada respons API.
type ScheduleView struct {
	ID                   string  `json:"id"`
	Scope                string  `json:"scope"`
	WorkStart            string  `json:"work_start"`
	WorkEnd              string  `json:"work_end"`
	LateToleranceMinutes int     `json:"late_tolerance_minutes"`
	LateAfter            string  `json:"late_after"`
	WorkDays             []int16 `json:"work_days"`
	Timezone             string  `json:"timezone"`
	EffectiveFrom        string  `json:"effective_from"`
	EffectiveTo          *string `json:"effective_to"`
}

// TodayView adalah respons standar untuk status hari ini, check-in, dan check-out.
type TodayView struct {
	WorkDate      string       `json:"work_date"`
	ServerTime    time.Time    `json:"server_time"`
	Timezone      string       `json:"timezone"`
	IsWorkday     bool         `json:"is_workday"`
	Status        string       `json:"status"`
	CheckInAt     *time.Time   `json:"check_in_at"`
	CheckOutAt    *time.Time   `json:"check_out_at"`
	HasCorrection bool         `json:"has_correction"`
	CanCheckIn    bool         `json:"can_check_in"`
	CanCheckOut   bool         `json:"can_check_out"`
	Schedule      ScheduleView `json:"schedule"`
}

// HistoryFilter adalah parameter riwayat yang sudah divalidasi handler.
// Month berisi YYYY-MM; From dan To berisi YYYY-MM-DD inklusif. Month tidak
// boleh digabung dengan From/To.
type HistoryFilter struct {
	Month   string
	From    string
	To      string
	Status  string
	Page    int
	PerPage int
}

// HistoryItem adalah satu baris riwayat absensi milik pengguna.
type HistoryItem struct {
	ID            string     `json:"id"`
	WorkDate      string     `json:"work_date"`
	CheckInAt     time.Time  `json:"check_in_at"`
	CheckOutAt    *time.Time `json:"check_out_at"`
	Status        string     `json:"status"`
	HasCorrection bool       `json:"has_correction"`
}

// Pagination adalah metadata halaman untuk daftar riwayat.
type Pagination struct {
	Page        int   `json:"page"`
	PerPage     int   `json:"per_page"`
	TotalItems  int64 `json:"total_items"`
	TotalPages  int   `json:"total_pages"`
	HasPrevious bool  `json:"has_previous"`
	HasNext     bool  `json:"has_next"`
}

// HistoryFilterView menampilkan filter efektif yang dipakai pada respons.
type HistoryFilterView struct {
	Month    *string `json:"month"`
	From     *string `json:"from"`
	To       *string `json:"to"`
	Status   *string `json:"status"`
	Timezone string  `json:"timezone"`
}

// HistoryView adalah respons GET /api/v1/attendance/history.
type HistoryView struct {
	Items      []HistoryItem     `json:"items"`
	Pagination Pagination        `json:"pagination"`
	Filter     HistoryFilterView `json:"filter"`
}

// Error domain yang dipetakan handler ke respons HTTP.
var (
	ErrScheduleNotConfigured = errors.New("jadwal kerja belum dikonfigurasi")
	ErrNonWorkingDay         = errors.New("hari ini bukan hari kerja")
	ErrAlreadyCheckedIn      = errors.New("sudah check-in hari ini")
	ErrNotCheckedIn          = errors.New("belum check-in hari ini")
	ErrAlreadyCheckedOut     = errors.New("sudah check-out hari ini")

	// ErrOrganizationSettingsNotFound dan ErrScheduleNotFound dipakai bersama
	// package lain (misalnya modul koreksi) yang memakai queryer transaksi.
	ErrOrganizationSettingsNotFound = errors.New("organization_settings tidak ditemukan")
	ErrScheduleNotFound             = errors.New("jadwal efektif tidak ditemukan")
)

var errAttendanceNotFound = errors.New("absensi tidak ditemukan")
