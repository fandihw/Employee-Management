// Package schedule menangani pengaturan jadwal kerja: jadwal organisasi oleh
// Admin/HR dan jadwal individual anggota tim oleh Manajer, termasuk versi
// jadwal, audit log, dan validasi jadwal.
package schedule

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"employee-management/backend/internal/attendance"
)

const (
	maxTimezoneLength = 64

	dateLayout = "2006-01-02"
	hhmmLayout = "15:04"
)

// ScheduleInput adalah field jadwal yang dapat diatur untuk organisasi maupun
// individu.
type ScheduleInput struct {
	WorkStart            string `json:"work_start"`
	WorkEnd              string `json:"work_end"`
	LateToleranceMinutes int    `json:"late_tolerance_minutes"`
	WorkDays             []int  `json:"work_days"`
}

// OrganizationInput adalah payload pengaturan jam kerja organisasi.
type OrganizationInput struct {
	WorkStart            string `json:"work_start"`
	WorkEnd              string `json:"work_end"`
	LateToleranceMinutes int    `json:"late_tolerance_minutes"`
	WorkDays             []int  `json:"work_days"`
	Timezone             string `json:"timezone"`
}

// UserSummary adalah identitas ringkas pengguna pada respons jadwal.
type UserSummary struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

// ScheduleView adalah representasi jadwal yang dikirim ke klien. Untuk jadwal
// individual, timezone berisi zona waktu organisasi yang diwarisi.
type ScheduleView struct {
	ID                   string       `json:"id"`
	Scope                string       `json:"scope"`
	Employee             *UserSummary `json:"employee"`
	WorkStart            string       `json:"work_start"`
	WorkEnd              string       `json:"work_end"`
	LateToleranceMinutes int          `json:"late_tolerance_minutes"`
	LateAfter            string       `json:"late_after"`
	WorkDays             []int16      `json:"work_days"`
	Timezone             string       `json:"timezone"`
	EffectiveFrom        string       `json:"effective_from"`
	EffectiveTo          *string      `json:"effective_to"`
	CreatedBy            *UserSummary `json:"created_by"`
	UpdatedBy            *UserSummary `json:"updated_by"`
	CreatedAt            time.Time    `json:"created_at"`
	UpdatedAt            time.Time    `json:"updated_at"`
}

// OrganizationView adalah respons GET/PUT jadwal organisasi.
type OrganizationView struct {
	Schedule *ScheduleView `json:"schedule"`
	Timezone string        `json:"timezone"`
}

// IndividualView adalah respons jadwal individual satu anggota tim.
type IndividualView struct {
	Employee             UserSummary   `json:"employee"`
	Schedule             *ScheduleView `json:"schedule"`
	OrganizationSchedule *ScheduleView `json:"organization_schedule"`
}

// ScheduleMember adalah identitas anggota pada daftar jadwal individual.
type ScheduleMember struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Email    string  `json:"email"`
	Position *string `json:"position"`
	Status   string  `json:"status"`
	TeamID   *string `json:"team_id"`
	TeamName *string `json:"team_name"`
}

// IndividualListItem adalah satu anggota tim beserta jadwal individualnya
// (null berarti memakai jadwal organisasi).
type IndividualListItem struct {
	Employee ScheduleMember `json:"employee"`
	Schedule *ScheduleView  `json:"schedule"`
}

// IndividualListView adalah respons GET /api/v1/work-schedules/individual.
type IndividualListView struct {
	Items                []IndividualListItem `json:"items"`
	OrganizationSchedule *ScheduleView        `json:"organization_schedule"`
	Timezone             string               `json:"timezone"`
}

// AuditLogView adalah satu baris work_schedule_audit_logs.
type AuditLogView struct {
	ID             int64           `json:"id"`
	WorkScheduleID string          `json:"work_schedule_id"`
	Scope          string          `json:"scope"`
	Employee       *UserSummary    `json:"employee"`
	Actor          UserSummary     `json:"actor"`
	BeforeValues   json.RawMessage `json:"before_values"`
	AfterValues    json.RawMessage `json:"after_values"`
	EffectiveFrom  string          `json:"effective_from"`
	CreatedAt      time.Time       `json:"created_at"`
}

// AuditLogFilter adalah filter GET /api/v1/work-schedules/audit-logs.
type AuditLogFilter struct {
	Scope   string
	Page    int
	PerPage int
}

// AuditLogListView adalah respons GET /api/v1/work-schedules/audit-logs.
type AuditLogListView struct {
	Items      []AuditLogView        `json:"items"`
	Pagination attendance.Pagination `json:"pagination"`
	Filter     string                `json:"scope"`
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
	ErrForbidden             = errors.New("aksi tidak diizinkan")
	ErrNotFound              = errors.New("anggota tim tidak ditemukan")
	ErrScheduleNotConfigured = errors.New("jadwal kerja belum dikonfigurasi")
)

var (
	errScheduleNotFound             = errors.New("jadwal tidak ditemukan")
	errScheduleInUse                = errors.New("jadwal masih dipakai absensi")
	errOrganizationSettingsNotFound = errors.New("organization_settings tidak ditemukan")
)

type normalizedSchedule struct {
	WorkStart            string
	WorkEnd              string
	LateToleranceMinutes int
	WorkDays             []int16
	Timezone             string
}

type scheduleRow struct {
	ID                   string
	Scope                string
	UserID               *string
	WorkStart            string
	WorkEnd              string
	LateToleranceMinutes int
	WorkDays             []int16
	Timezone             *string
	EffectiveFrom        string
	EffectiveTo          *string
	CreatedBy            *UserSummary
	UpdatedBy            *UserSummary
	CreatedAt            time.Time
	UpdatedAt            time.Time
}

type userAccess struct {
	ID        string
	Name      string
	Email     string
	Role      string
	Status    string
	TeamID    *string
	ManagerID *string
}

type insertScheduleParams struct {
	Scope                string
	UserID               *string
	WorkStart            string
	WorkEnd              string
	LateToleranceMinutes int
	WorkDays             []int16
	Timezone             *string
	EffectiveFrom        string
	CreatedBy            string
}

type updateScheduleParams struct {
	ID                   string
	WorkStart            string
	WorkEnd              string
	LateToleranceMinutes int
	WorkDays             []int16
	Timezone             *string
	UpdatedBy            string
}

type auditLogParams struct {
	ScheduleID    string
	Scope         string
	EmployeeID    *string
	ActorID       string
	BeforeValues  []byte
	AfterValues   []byte
	EffectiveFrom string
}
