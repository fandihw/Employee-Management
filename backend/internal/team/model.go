// Package team menangani CRUD tim oleh Admin/HR: daftar, detail, pembuatan,
// pembaruan, dan penghapusan aman untuk tim yang belum memiliki anggota.
package team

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

	maxNameLength        = 100
	maxDescriptionLength = 1000
	maxSearchLength      = 100
)

// Input adalah data tim yang dikirim handler. Description nil berarti kosong.
type Input struct {
	Name        string  `json:"name"`
	Description *string `json:"description"`
}

// ListFilter adalah filter daftar tim yang sudah divalidasi handler.
type ListFilter struct {
	Search  string
	Page    int
	PerPage int
}

// CreatorSummary adalah Admin/HR pembuat tim.
type CreatorSummary struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

// TeamView adalah representasi tim yang dikirim ke klien.
type TeamView struct {
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	Description *string         `json:"description"`
	MemberCount int64           `json:"member_count"`
	CreatedBy   *CreatorSummary `json:"created_by"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
}

// ListFilterView menampilkan filter efektif daftar tim.
type ListFilterView struct {
	Search *string `json:"search"`
}

// ListView adalah respons GET /api/v1/teams.
type ListView struct {
	Items      []TeamView            `json:"items"`
	Pagination attendance.Pagination `json:"pagination"`
	Filter     ListFilterView        `json:"filter"`
}

// DeleteView adalah respons DELETE /api/v1/teams/:id.
type DeleteView struct {
	ID      string `json:"id"`
	Deleted bool   `json:"deleted"`
}

// MemberTeam adalah ringkasan tim pada data anggota tim Manajer.
type MemberTeam struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// MemberView adalah representasi anggota tim yang dapat dilihat Manajer.
type MemberView struct {
	ID           string          `json:"id"`
	Name         string          `json:"name"`
	Email        string          `json:"email"`
	Role         auth.Role       `json:"role"`
	Status       auth.UserStatus `json:"status"`
	EmployeeCode *string         `json:"employee_code"`
	Position     *string         `json:"position"`
	Team         *MemberTeam     `json:"team"`
	CreatedAt    time.Time       `json:"created_at"`
	UpdatedAt    time.Time       `json:"updated_at"`
}

// MemberListView adalah respons GET /api/v1/team-members.
type MemberListView struct {
	Items      []MemberView          `json:"items"`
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
	ErrNotFound  = errors.New("tim tidak ditemukan")
	ErrForbidden = errors.New("aksi tidak diizinkan")
	ErrTeamInUse = errors.New("tim masih memiliki anggota")
)

type normalizedInput struct {
	Name        string
	Description *string
}

type teamRow struct {
	ID          string
	Name        string
	Description *string
}
