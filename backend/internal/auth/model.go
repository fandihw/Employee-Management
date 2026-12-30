// Package auth menangani autentikasi berbasis sesi opaque, hashing kata sandi,
// serta middleware autentikasi dan otorisasi role.
package auth

import (
	"errors"
	"fmt"
	"time"
)

// Role adalah peran pengguna sesuai erd.md.
type Role string

const (
	RoleKaryawan Role = "karyawan"
	RoleManajer  Role = "manajer"
	RoleAdminHR  Role = "admin_hr"
)

// UserStatus adalah status akun pengguna.
type UserStatus string

const (
	StatusPendingActivation UserStatus = "pending_activation"
	StatusActive            UserStatus = "active"
	StatusInactive          UserStatus = "inactive"
)

// User adalah representasi pengguna yang aman dikirim ke klien.
// Password hash tidak pernah menjadi bagian dari tipe ini.
type User struct {
	ID                 string     `json:"id"`
	Name               string     `json:"name"`
	Email              string     `json:"email"`
	Role               Role       `json:"role"`
	Status             UserStatus `json:"status"`
	EmployeeCode       *string    `json:"employee_code"`
	Position           *string    `json:"position"`
	TeamID             *string    `json:"team_id"`
	ManagerID          *string    `json:"manager_id"`
	MustChangePassword bool       `json:"must_change_password"`
	CreatedAt          time.Time  `json:"created_at"`
	UpdatedAt          time.Time  `json:"updated_at"`
}

// TeamSummary adalah ringkasan tim asal pengguna pada profil.
type TeamSummary struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// ManagerSummary adalah ringkasan atasan langsung pada profil.
type ManagerSummary struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

// Profile adalah respons GET /api/v1/auth/me: data User ditambah ringkasan
// tim, atasan langsung, dan zona waktu organisasi.
type Profile struct {
	User
	Team                 *TeamSummary    `json:"team"`
	Manager              *ManagerSummary `json:"manager"`
	OrganizationTimezone string          `json:"organization_timezone"`
}

// Principal adalah identitas hasil autentikasi satu request.
type Principal struct {
	User      User
	SessionID string
	ExpiresAt time.Time
}

// LoginResult adalah hasil login yang dikembalikan ke handler.
type LoginResult struct {
	Token     string
	ExpiresAt time.Time
	User      User
}

var (
	// ErrInvalidCredentials dipakai untuk email tidak dikenal atau password salah.
	ErrInvalidCredentials = errors.New("kredensial tidak valid")
	// ErrAccountInactive dipakai saat kredensial benar tetapi akun tidak aktif.
	ErrAccountInactive = errors.New("akun tidak aktif")
	// ErrInvalidSession dipakai untuk token yang tidak ada, dicabut, kedaluwarsa,
	// atau milik pengguna yang sudah tidak aktif.
	ErrInvalidSession = errors.New("sesi tidak valid")
	// ErrInvalidCurrentPassword dipakai saat password saat ini tidak cocok.
	ErrInvalidCurrentPassword = errors.New("kata sandi saat ini salah")
	// ErrPasswordReuse dipakai saat password baru sama dengan password saat ini.
	ErrPasswordReuse = errors.New("kata sandi baru sama dengan kata sandi saat ini")
)

// ValidationError membawa pesan kesalahan per field.
type ValidationError struct {
	Fields map[string]string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("validasi gagal pada %d field", len(e.Fields))
}

type userRecord struct {
	User
	PasswordHash string
}

var errUserNotFound = errors.New("pengguna tidak ditemukan")
