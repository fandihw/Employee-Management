// Package employee menangani manajemen akun karyawan oleh Admin/HR: daftar,
// detail, pembuatan akun dengan kata sandi sementara, pembaruan, dan penonaktifan.
package employee

import (
	"errors"
	"fmt"
	"time"

	"employee-management/backend/internal/attendance"
	"employee-management/backend/internal/auth"
)

const (
	defaultListPage    = 1
	defaultListPerPage = 10
	maxListPerPage     = 100

	maxNameLength         = 150
	maxEmployeeCodeLength = 50
	maxPositionLength     = 150
	maxSearchLength       = 100

	temporaryPasswordLength = 16
)

// Input adalah data akun yang dikirim handler. Field opsional berupa pointer
// agar null/kosong dapat diperlakukan sebagai "tidak diisi".
type Input struct {
	Name              string
	Email             string
	Role              string
	Status            string
	TeamID            *string
	ManagerID         *string
	EmployeeCode      *string
	Position          *string
	TemporaryPassword string
}

// ListFilter adalah filter daftar karyawan yang sudah divalidasi handler.
type ListFilter struct {
	Search    string
	Role      string
	Status    string
	TeamID    string
	ManagerID string
	Page      int
	PerPage   int
}

// TeamSummary adalah ringkasan tim pada data karyawan.
type TeamSummary struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// ManagerSummary adalah ringkasan atasan langsung pada data karyawan.
type ManagerSummary struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

// CreatorSummary adalah Admin/HR yang membuat akun.
type CreatorSummary struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

// EmployeeView adalah representasi akun karyawan yang aman dikirim ke klien.
// Password hash dan kata sandi sementara tidak pernah menjadi bagian dari tipe ini.
type EmployeeView struct {
	ID                 string          `json:"id"`
	Name               string          `json:"name"`
	Email              string          `json:"email"`
	Role               auth.Role       `json:"role"`
	Status             auth.UserStatus `json:"status"`
	EmployeeCode       *string         `json:"employee_code"`
	Position           *string         `json:"position"`
	Team               *TeamSummary    `json:"team"`
	Manager            *ManagerSummary `json:"manager"`
	MustChangePassword bool            `json:"must_change_password"`
	CreatedBy          *CreatorSummary `json:"created_by"`
	CreatedAt          time.Time       `json:"created_at"`
	UpdatedAt          time.Time       `json:"updated_at"`
}

// CreateResult mengembalikan akun baru beserta kata sandi sementara yang hanya
// boleh ditampilkan sekali pada respons pembuatan.
type CreateResult struct {
	Employee          EmployeeView
	TemporaryPassword string
}

// ListFilterView menampilkan filter efektif daftar karyawan.
type ListFilterView struct {
	Search    *string `json:"search"`
	Role      *string `json:"role"`
	Status    *string `json:"status"`
	TeamID    *string `json:"team_id"`
	ManagerID *string `json:"manager_id"`
}

// ListView adalah respons GET /api/v1/employees.
type ListView struct {
	Items      []EmployeeView        `json:"items"`
	Pagination attendance.Pagination `json:"pagination"`
	Filter     ListFilterView        `json:"filter"`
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
	ErrNotFound  = errors.New("karyawan tidak ditemukan")
	ErrForbidden = errors.New("aksi tidak diizinkan")
)

type userRow struct {
	ID                 string
	Name               string
	Email              string
	Role               auth.Role
	Status             auth.UserStatus
	EmployeeCode       *string
	Position           *string
	TeamID             *string
	ManagerID          *string
	MustChangePassword bool
	CreatedBy          *string
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

type candidateUser struct {
	ID     string
	Role   auth.Role
	Status auth.UserStatus
	TeamID *string
}

type normalizedInput struct {
	Name         string
	Email        string
	Role         auth.Role
	Status       auth.UserStatus
	TeamID       *string
	ManagerID    *string
	EmployeeCode *string
	Position     *string
}

type insertEmployeeParams struct {
	Name         string
	Email        string
	PasswordHash string
	Role         auth.Role
	Status       auth.UserStatus
	EmployeeCode *string
	Position     *string
	TeamID       *string
	ManagerID    *string
	CreatedBy    string
}

type updateEmployeeParams struct {
	ID           string
	Name         string
	Email        string
	Role         auth.Role
	Status       auth.UserStatus
	EmployeeCode *string
	Position     *string
	TeamID       *string
	ManagerID    *string
}

var errCandidateNotFound = errors.New("kandidat atasan tidak ditemukan")
