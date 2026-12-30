// Package seed mengisi akun demo lokal untuk ketiga role.
// Package ini tidak boleh dipakai untuk produksi; cmd/seed menolak APP_ENV=production.
package seed

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"employee-management/backend/internal/auth"
)

const (
	// DemoTeamName adalah nama tim untuk manajer dan karyawan demo.
	DemoTeamName = "Tim Operasional"

	// DemoAdminEmail dan DemoAdminPassword adalah kredensial akun Admin/HR demo.
	DemoAdminEmail    = "admin@example.com"
	DemoAdminPassword = "Admin123!"

	// DemoManagerEmail dan DemoManagerPassword adalah kredensial akun Manajer demo.
	DemoManagerEmail    = "manajer@example.com"
	DemoManagerPassword = "Manajer123!"

	// DemoEmployeeEmail dan DemoEmployeePassword adalah kredensial akun Karyawan demo.
	DemoEmployeeEmail    = "karyawan@example.com"
	DemoEmployeePassword = "Karyawan123!"

	// DemoSchedule* adalah jadwal kerja organisasi default untuk pengembangan lokal.
	DemoScheduleWorkStart           = "08:00"
	DemoScheduleWorkEnd             = "17:00"
	DemoScheduleLateToleranceMinute = 15
	DemoScheduleTimezone            = "Asia/Jakarta"
	DemoScheduleEffectiveFrom       = "2026-01-01"
)

// DemoScheduleWorkDays berisi hari kerja ISO: 1=Senin ... 7=Minggu.
var DemoScheduleWorkDays = []int16{1, 2, 3, 4, 5}

// Status hasil seed untuk satu item.
const (
	EntryCreated = "created"
	EntrySkipped = "skipped"
)

// PasswordHasher adalah dependensi minimal untuk hashing password.
type PasswordHasher interface {
	Hash(password string) (string, error)
}

// AccountEntry merangkum hasil seed satu akun.
type AccountEntry struct {
	Role   auth.Role
	Name   string
	Email  string
	Status string
}

// Report merangkum seluruh hasil seed.
type Report struct {
	Accounts       []AccountEntry
	TeamName       string
	TeamStatus     string
	ScheduleStatus string
}

type accountSpec struct {
	name         string
	email        string
	password     string
	role         auth.Role
	employeeCode string
	position     string
}

func demoAccountSpecs() []accountSpec {
	return []accountSpec{
		{
			name:     "Admin HR Demo",
			email:    DemoAdminEmail,
			password: DemoAdminPassword,
			role:     auth.RoleAdminHR,
			position: "Admin/HR",
		},
		{
			name:         "Manajer Demo",
			email:        DemoManagerEmail,
			password:     DemoManagerPassword,
			role:         auth.RoleManajer,
			employeeCode: "DEMO-MGR-001",
			position:     "Manajer Operasional",
		},
		{
			name:         "Karyawan Demo",
			email:        DemoEmployeeEmail,
			password:     DemoEmployeePassword,
			role:         auth.RoleKaryawan,
			employeeCode: "DEMO-EMP-001",
			position:     "Staf Operasional",
		},
	}
}

type seedResult struct {
	id     string
	status string
}

// Run membuat akun demo untuk role admin_hr, manajer, dan karyawan beserta tim
// demo dalam satu transaksi. Seed bersifat idempoten: akun atau tim yang sudah
// ada (berdasarkan email/nama, case-insensitive) tidak diubah dan dilaporkan
// sebagai "skipped".
func Run(ctx context.Context, pool *pgxpool.Pool, hasher PasswordHasher) (Report, error) {
	if pool == nil {
		return Report{}, errors.New("connection pool tidak boleh nil")
	}
	if hasher == nil {
		return Report{}, errors.New("hasher password tidak boleh nil")
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return Report{}, fmt.Errorf("memulai transaksi seed: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	specs := demoAccountSpecs()

	// 1. Admin/HR dibuat lebih dulu dengan created_by NULL.
	admin, err := ensureUser(ctx, tx, hasher, specs[0], nil, nil, nil)
	if err != nil {
		return Report{}, err
	}

	// 2. Tim demo dibuat dengan created_by admin.
	teamID, teamStatus, err := ensureTeam(ctx, tx, admin.id)
	if err != nil {
		return Report{}, err
	}

	// 3. Manajer membutuhkan tim.
	manager, err := ensureUser(ctx, tx, hasher, specs[1], &teamID, nil, &admin.id)
	if err != nil {
		return Report{}, err
	}

	// 4. Karyawan membutuhkan tim dan manajer.
	employee, err := ensureUser(ctx, tx, hasher, specs[2], &teamID, &manager.id, &admin.id)
	if err != nil {
		return Report{}, err
	}

	// 5. Jadwal kerja organisasi default dibutuhkan agar absensi dapat dipakai.
	scheduleStatus, err := ensureOrganizationSchedule(ctx, tx, admin.id)
	if err != nil {
		return Report{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return Report{}, fmt.Errorf("commit transaksi seed: %w", err)
	}

	return Report{
		Accounts: []AccountEntry{
			{Role: specs[0].role, Name: specs[0].name, Email: specs[0].email, Status: admin.status},
			{Role: specs[1].role, Name: specs[1].name, Email: specs[1].email, Status: manager.status},
			{Role: specs[2].role, Name: specs[2].name, Email: specs[2].email, Status: employee.status},
		},
		TeamName:       DemoTeamName,
		TeamStatus:     teamStatus,
		ScheduleStatus: scheduleStatus,
	}, nil
}

// ensureOrganizationSchedule memastikan ada satu jadwal organisasi terbuka.
// Jadwal yang sudah ada tidak diubah agar kustomisasi lokal tidak hilang.
func ensureOrganizationSchedule(ctx context.Context, tx pgx.Tx, createdBy string) (string, error) {
	var existingID string
	err := tx.QueryRow(
		ctx,
		`SELECT id::text FROM work_schedules
		 WHERE scope = 'organization' AND effective_to IS NULL
		 LIMIT 1`,
	).Scan(&existingID)
	if err == nil {
		return EntrySkipped, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", fmt.Errorf("memeriksa jadwal kerja organisasi: %w", err)
	}

	_, err = tx.Exec(
		ctx,
		`INSERT INTO work_schedules
			(scope, work_start, work_end, late_tolerance_minutes, work_days,
			 timezone, effective_from, created_by)
		 VALUES ('organization', $1::time, $2::time, $3, $4::smallint[], $5, $6::date, $7::uuid)`,
		DemoScheduleWorkStart,
		DemoScheduleWorkEnd,
		DemoScheduleLateToleranceMinute,
		DemoScheduleWorkDays,
		DemoScheduleTimezone,
		DemoScheduleEffectiveFrom,
		createdBy,
	)
	if err != nil {
		return "", fmt.Errorf("membuat jadwal kerja organisasi default: %w", err)
	}
	return EntryCreated, nil
}

func ensureUser(
	ctx context.Context,
	tx pgx.Tx,
	hasher PasswordHasher,
	spec accountSpec,
	teamID, managerID, createdBy *string,
) (seedResult, error) {
	var existingID string
	err := tx.QueryRow(
		ctx,
		`SELECT id::text FROM users WHERE lower(email) = lower($1)`,
		spec.email,
	).Scan(&existingID)
	if err == nil {
		return seedResult{id: existingID, status: EntrySkipped}, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return seedResult{}, fmt.Errorf("memeriksa akun %s: %w", spec.email, err)
	}

	passwordHash, err := hasher.Hash(spec.password)
	if err != nil {
		return seedResult{}, fmt.Errorf("membuat hash password untuk %s: %w", spec.email, err)
	}

	var newID string
	err = tx.QueryRow(
		ctx,
		`INSERT INTO users
			(name, email, password_hash, role, status, employee_code, position,
			 team_id, manager_id, created_by, must_change_password)
		 VALUES ($1, $2, $3, $4, 'active', $5, $6, $7::uuid, $8::uuid, $9::uuid, false)
		 RETURNING id::text`,
		spec.name,
		spec.email,
		passwordHash,
		string(spec.role),
		nullableString(spec.employeeCode),
		spec.position,
		nullableID(teamID),
		nullableID(managerID),
		nullableID(createdBy),
	).Scan(&newID)
	if err != nil {
		return seedResult{}, fmt.Errorf("membuat akun %s: %w", spec.email, err)
	}

	return seedResult{id: newID, status: EntryCreated}, nil
}

func ensureTeam(ctx context.Context, tx pgx.Tx, createdBy string) (id string, status string, err error) {
	err = tx.QueryRow(
		ctx,
		`SELECT id::text FROM teams WHERE lower(name) = lower($1)`,
		DemoTeamName,
	).Scan(&id)
	if err == nil {
		return id, EntrySkipped, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", "", fmt.Errorf("memeriksa tim demo: %w", err)
	}

	err = tx.QueryRow(
		ctx,
		`INSERT INTO teams (name, description, created_by)
		 VALUES ($1, $2, $3::uuid)
		 RETURNING id::text`,
		DemoTeamName,
		"Tim demo untuk pengembangan lokal.",
		createdBy,
	).Scan(&id)
	if err != nil {
		return "", "", fmt.Errorf("membuat tim demo: %w", err)
	}
	return id, EntryCreated, nil
}

func nullableString(value string) any {
	if value == "" {
		return nil
	}
	return value
}

func nullableID(value *string) any {
	if value == nil || *value == "" {
		return nil
	}
	return *value
}
