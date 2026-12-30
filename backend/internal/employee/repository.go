package employee

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"employee-management/backend/internal/auth"
)

// DBTX adalah kebutuhan akses database yang dipenuhi *pgxpool.Pool dan pgx.Tx.
type DBTX interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// Repository mengakses data akun karyawan, tim, dan sesi.
type Repository struct {
	pool *pgxpool.Pool
}

// NewRepository membuat repository manajemen karyawan.
func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

const employeeViewSelect = `
	SELECT u.id::text, u.name, u.email, u.role, u.status,
	       u.employee_code, u.position,
	       t.id::text, t.name,
	       m.id::text, m.name, m.email,
	       c.id::text, c.name, c.email,
	       u.must_change_password, u.created_at, u.updated_at
	FROM users u
	LEFT JOIN teams t ON t.id = u.team_id
	LEFT JOIN users m ON m.id = u.manager_id
	LEFT JOIN users c ON c.id = u.created_by`

func (r *Repository) getEmployeeView(ctx context.Context, q DBTX, id string) (EmployeeView, error) {
	view, err := scanEmployeeView(q.QueryRow(ctx, employeeViewSelect+` WHERE u.id = $1::uuid`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return EmployeeView{}, ErrNotFound
	}
	if err != nil {
		return EmployeeView{}, fmt.Errorf("membaca data karyawan: %w", err)
	}
	return view, nil
}

func (r *Repository) listEmployeeViews(
	ctx context.Context,
	q DBTX,
	filter ListFilter,
	limit int,
	offset int64,
) ([]EmployeeView, int64, error) {
	where := make([]string, 0, 6)
	args := make([]any, 0, 7)
	addArg := func(value any) string {
		args = append(args, value)
		return fmt.Sprintf("$%d", len(args))
	}

	if filter.Search != "" {
		placeholder := addArg(filter.Search)
		where = append(where, fmt.Sprintf(
			"(strpos(lower(u.name), lower(%s)) > 0 OR strpos(lower(u.email), lower(%s)) > 0 OR strpos(lower(COALESCE(u.employee_code, '')), lower(%s)) > 0)",
			placeholder, placeholder, placeholder,
		))
	}
	if filter.Role != "" {
		where = append(where, "u.role = "+addArg(filter.Role))
	}
	if filter.Status != "" {
		where = append(where, "u.status = "+addArg(filter.Status))
	}
	if filter.TeamID != "" {
		where = append(where, "u.team_id = "+addArg(filter.TeamID)+"::uuid")
	}
	if filter.ManagerID != "" {
		where = append(where, "u.manager_id = "+addArg(filter.ManagerID)+"::uuid")
	}

	whereSQL := "TRUE"
	if len(where) > 0 {
		whereSQL = strings.Join(where, " AND ")
	}

	var total int64
	if err := q.QueryRow(
		ctx,
		`SELECT count(*) FROM users u WHERE `+whereSQL,
		args...,
	).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("menghitung daftar karyawan: %w", err)
	}

	listArgs := append([]any(nil), args...)
	limitPlaceholder := fmt.Sprintf("$%d", len(listArgs)+1)
	listArgs = append(listArgs, limit)
	offsetPlaceholder := fmt.Sprintf("$%d", len(listArgs)+1)
	listArgs = append(listArgs, offset)

	rows, err := q.Query(
		ctx,
		employeeViewSelect+
			` WHERE `+whereSQL+
			` ORDER BY u.name ASC, u.id ASC LIMIT `+limitPlaceholder+
			` OFFSET `+offsetPlaceholder,
		listArgs...,
	)
	if err != nil {
		return nil, 0, fmt.Errorf("membaca daftar karyawan: %w", err)
	}
	defer rows.Close()

	items := make([]EmployeeView, 0)
	for rows.Next() {
		view, err := scanEmployeeView(rows)
		if err != nil {
			return nil, 0, fmt.Errorf("membaca baris karyawan: %w", err)
		}
		items = append(items, view)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("membaca daftar karyawan: %w", err)
	}
	return items, total, nil
}

func scanEmployeeView(row pgx.Row) (EmployeeView, error) {
	var (
		view         EmployeeView
		role, status string

		teamID   *string
		teamName *string

		managerID    *string
		managerName  *string
		managerEmail *string

		creatorID    *string
		creatorName  *string
		creatorEmail *string
	)

	err := row.Scan(
		&view.ID, &view.Name, &view.Email, &role, &status,
		&view.EmployeeCode, &view.Position,
		&teamID, &teamName,
		&managerID, &managerName, &managerEmail,
		&creatorID, &creatorName, &creatorEmail,
		&view.MustChangePassword, &view.CreatedAt, &view.UpdatedAt,
	)
	if err != nil {
		return EmployeeView{}, err
	}

	view.Role = auth.Role(role)
	view.Status = auth.UserStatus(status)

	if teamID != nil {
		name := ""
		if teamName != nil {
			name = *teamName
		}
		view.Team = &TeamSummary{ID: *teamID, Name: name}
	}
	if managerID != nil {
		summary := &ManagerSummary{ID: *managerID}
		if managerName != nil {
			summary.Name = *managerName
		}
		if managerEmail != nil {
			summary.Email = *managerEmail
		}
		view.Manager = summary
	}
	if creatorID != nil {
		summary := &CreatorSummary{ID: *creatorID}
		if creatorName != nil {
			summary.Name = *creatorName
		}
		if creatorEmail != nil {
			summary.Email = *creatorEmail
		}
		view.CreatedBy = summary
	}
	return view, nil
}

func (r *Repository) lockUser(ctx context.Context, q DBTX, id string) (userRow, error) {
	const query = `
		SELECT id::text, name, email, role, status, employee_code, position,
		       team_id::text, manager_id::text, must_change_password, created_by::text,
		       created_at, updated_at
		FROM users
		WHERE id = $1::uuid
		FOR UPDATE`

	var (
		row          userRow
		role, status string
	)
	err := q.QueryRow(ctx, query, id).Scan(
		&row.ID, &row.Name, &row.Email, &role, &status,
		&row.EmployeeCode, &row.Position, &row.TeamID, &row.ManagerID,
		&row.MustChangePassword, &row.CreatedBy, &row.CreatedAt, &row.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return userRow{}, ErrNotFound
	}
	if err != nil {
		return userRow{}, fmt.Errorf("mengunci data karyawan: %w", err)
	}
	row.Role = auth.Role(role)
	row.Status = auth.UserStatus(status)
	return row, nil
}

func (r *Repository) insertEmployee(ctx context.Context, q DBTX, params insertEmployeeParams) (string, error) {
	const query = `
		INSERT INTO users
			(name, email, password_hash, role, status, employee_code, position,
			 team_id, manager_id, created_by, must_change_password)
		VALUES
			($1, $2, $3, $4, $5, $6, $7,
			 $8::uuid, $9::uuid, $10::uuid, true)
		RETURNING id::text`

	var id string
	err := q.QueryRow(
		ctx, query,
		params.Name, params.Email, params.PasswordHash, string(params.Role), string(params.Status),
		params.EmployeeCode, params.Position, nullableString(params.TeamID),
		nullableString(params.ManagerID), params.CreatedBy,
	).Scan(&id)
	if err != nil {
		if mapped := mapUserUniqueViolation(err); mapped != nil {
			return "", mapped
		}
		return "", fmt.Errorf("membuat akun karyawan: %w", err)
	}
	return id, nil
}

func (r *Repository) updateEmployee(ctx context.Context, q DBTX, params updateEmployeeParams) error {
	const query = `
		UPDATE users
		SET name = $2,
		    email = $3,
		    role = $4,
		    status = $5,
		    employee_code = $6,
		    position = $7,
		    team_id = $8::uuid,
		    manager_id = $9::uuid,
		    updated_at = now()
		WHERE id = $1::uuid`

	tag, err := q.Exec(
		ctx, query,
		params.ID, params.Name, params.Email, string(params.Role), string(params.Status),
		params.EmployeeCode, params.Position, nullableString(params.TeamID), nullableString(params.ManagerID),
	)
	if err != nil {
		if mapped := mapUserUniqueViolation(err); mapped != nil {
			return mapped
		}
		return fmt.Errorf("memperbarui akun karyawan: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return ErrNotFound
	}
	return nil
}

func (r *Repository) deactivateUser(ctx context.Context, q DBTX, id string) error {
	tag, err := q.Exec(
		ctx,
		`UPDATE users SET status = 'inactive', updated_at = now() WHERE id = $1::uuid`,
		id,
	)
	if err != nil {
		return fmt.Errorf("menonaktifkan akun karyawan: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return ErrNotFound
	}
	return nil
}

func (r *Repository) revokeSessions(ctx context.Context, q DBTX, userID string) error {
	if _, err := q.Exec(
		ctx,
		`UPDATE sessions SET revoked_at = now() WHERE user_id = $1::uuid AND revoked_at IS NULL`,
		userID,
	); err != nil {
		return fmt.Errorf("mencabut sesi karyawan: %w", err)
	}
	return nil
}

func (r *Repository) teamExists(ctx context.Context, q DBTX, teamID string) (bool, error) {
	var exists bool
	if err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM teams WHERE id = $1::uuid)`, teamID).Scan(&exists); err != nil {
		return false, fmt.Errorf("memeriksa tim: %w", err)
	}
	return exists, nil
}

func (r *Repository) getCandidate(ctx context.Context, q DBTX, userID string) (candidateUser, error) {
	const query = `SELECT id::text, role, status, team_id::text FROM users WHERE id = $1::uuid`
	var (
		candidate    candidateUser
		role, status string
	)
	err := q.QueryRow(ctx, query, userID).Scan(&candidate.ID, &role, &status, &candidate.TeamID)
	if errors.Is(err, pgx.ErrNoRows) {
		return candidateUser{}, errCandidateNotFound
	}
	if err != nil {
		return candidateUser{}, fmt.Errorf("membaca calon atasan: %w", err)
	}
	candidate.Role = auth.Role(role)
	candidate.Status = auth.UserStatus(status)
	return candidate, nil
}

func (r *Repository) emailTaken(ctx context.Context, q DBTX, email, excludeID string) (bool, error) {
	var exclude any
	if excludeID != "" {
		exclude = excludeID
	}
	var exists bool
	err := q.QueryRow(
		ctx,
		`SELECT EXISTS (
			SELECT 1 FROM users
			WHERE lower(email) = lower($1)
			  AND ($2::uuid IS NULL OR id <> $2::uuid)
		)`,
		email, exclude,
	).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("memeriksa email: %w", err)
	}
	return exists, nil
}

func (r *Repository) employeeCodeTaken(ctx context.Context, q DBTX, code, excludeID string) (bool, error) {
	var exclude any
	if excludeID != "" {
		exclude = excludeID
	}
	var exists bool
	err := q.QueryRow(
		ctx,
		`SELECT EXISTS (
			SELECT 1 FROM users
			WHERE lower(employee_code) = lower($1)
			  AND ($2::uuid IS NULL OR id <> $2::uuid)
		)`,
		code, exclude,
	).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("memeriksa kode karyawan: %w", err)
	}
	return exists, nil
}

// wouldCreateCycle melaporkan apakah targetUserID adalah atasan (langsung atau
// tidak langsung) dari managerID. Jika ya, menjadikan managerID sebagai atasan
// targetUserID akan membentuk siklus.
func (r *Repository) wouldCreateCycle(ctx context.Context, q DBTX, targetUserID, managerID string) (bool, error) {
	const query = `
		WITH RECURSIVE ancestors AS (
			SELECT id, manager_id FROM users WHERE id = $2::uuid
			UNION
			SELECT u.id, u.manager_id
			FROM users u
			JOIN ancestors a ON u.id = a.manager_id
		)
		SELECT EXISTS (SELECT 1 FROM ancestors WHERE id = $1::uuid)`

	var cycle bool
	if err := q.QueryRow(ctx, query, targetUserID, managerID).Scan(&cycle); err != nil {
		return false, fmt.Errorf("memeriksa siklus atasan: %w", err)
	}
	return cycle, nil
}

func (r *Repository) countSubordinates(ctx context.Context, q DBTX, managerID string) (int64, error) {
	var count int64
	if err := q.QueryRow(ctx, `SELECT count(*) FROM users WHERE manager_id = $1::uuid`, managerID).Scan(&count); err != nil {
		return 0, fmt.Errorf("menghitung bawahan: %w", err)
	}
	return count, nil
}

func (r *Repository) countSubordinatesOutsideTeam(ctx context.Context, q DBTX, managerID string, teamID *string) (int64, error) {
	var count int64
	err := q.QueryRow(
		ctx,
		`SELECT count(*) FROM users WHERE manager_id = $1::uuid AND team_id IS DISTINCT FROM $2::uuid`,
		managerID, nullableString(teamID),
	).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("menghitung bawahan di luar tim: %w", err)
	}
	return count, nil
}

// lockActiveAdmins mengunci seluruh baris Admin/HR aktif agar pemeriksaan
// "minimal satu Admin/HR aktif" tidak dapat dilewati oleh dua transaksi bersamaan.
func (r *Repository) lockActiveAdmins(ctx context.Context, q DBTX) ([]string, error) {
	rows, err := q.Query(
		ctx,
		`SELECT id::text FROM users WHERE role = 'admin_hr' AND status = 'active' ORDER BY id FOR UPDATE`,
	)
	if err != nil {
		return nil, fmt.Errorf("mengunci Admin/HR aktif: %w", err)
	}
	defer rows.Close()

	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("membaca Admin/HR aktif: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("membaca Admin/HR aktif: %w", err)
	}
	return ids, nil
}

func mapUserUniqueViolation(err error) error {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23505" {
		return nil
	}
	switch pgErr.ConstraintName {
	case "users_email_lower_uidx":
		return &ValidationError{Fields: map[string]string{"email": "Email sudah digunakan."}}
	case "users_employee_code_lower_uidx":
		return &ValidationError{Fields: map[string]string{"employee_code": "Kode karyawan sudah digunakan."}}
	default:
		return nil
	}
}

func nullableString(value *string) any {
	if value == nil {
		return nil
	}
	return *value
}
