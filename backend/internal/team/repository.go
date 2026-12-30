package team

import (
	"context"
	"errors"
	"fmt"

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

// Repository mengakses data tim dan pengguna terkait.
type Repository struct {
	pool *pgxpool.Pool
}

// NewRepository membuat repository tim.
func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

const teamViewSelect = `
	SELECT t.id::text, t.name, t.description,
	       (SELECT count(*) FROM users u WHERE u.team_id = t.id),
	       c.id::text, c.name, c.email,
	       t.created_at, t.updated_at
	FROM teams t
	LEFT JOIN users c ON c.id = t.created_by`

func (r *Repository) getTeamView(ctx context.Context, q DBTX, id string) (TeamView, error) {
	view, err := scanTeamView(q.QueryRow(ctx, teamViewSelect+` WHERE t.id = $1::uuid`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return TeamView{}, ErrNotFound
	}
	if err != nil {
		return TeamView{}, fmt.Errorf("membaca data tim: %w", err)
	}
	return view, nil
}

func (r *Repository) listTeamViews(
	ctx context.Context,
	q DBTX,
	filter ListFilter,
	limit int,
	offset int64,
) ([]TeamView, int64, error) {
	where := "TRUE"
	args := make([]any, 0, 3)
	if filter.Search != "" {
		args = append(args, filter.Search)
		where = "(strpos(lower(t.name), lower($1)) > 0 OR strpos(lower(COALESCE(t.description, '')), lower($1)) > 0)"
	}

	var total int64
	if err := q.QueryRow(
		ctx,
		`SELECT count(*) FROM teams t WHERE `+where,
		args...,
	).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("menghitung daftar tim: %w", err)
	}

	listArgs := append([]any(nil), args...)
	limitPlaceholder := fmt.Sprintf("$%d", len(listArgs)+1)
	listArgs = append(listArgs, limit)
	offsetPlaceholder := fmt.Sprintf("$%d", len(listArgs)+1)
	listArgs = append(listArgs, offset)

	rows, err := q.Query(
		ctx,
		teamViewSelect+
			` WHERE `+where+
			` ORDER BY t.name ASC, t.id ASC LIMIT `+limitPlaceholder+
			` OFFSET `+offsetPlaceholder,
		listArgs...,
	)
	if err != nil {
		return nil, 0, fmt.Errorf("membaca daftar tim: %w", err)
	}
	defer rows.Close()

	items := make([]TeamView, 0)
	for rows.Next() {
		view, err := scanTeamView(rows)
		if err != nil {
			return nil, 0, fmt.Errorf("membaca baris tim: %w", err)
		}
		items = append(items, view)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("membaca daftar tim: %w", err)
	}
	return items, total, nil
}

func scanTeamView(row pgx.Row) (TeamView, error) {
	var (
		view        TeamView
		creatorID   *string
		creatorName *string
		creatorMail *string
	)
	if err := row.Scan(
		&view.ID, &view.Name, &view.Description, &view.MemberCount,
		&creatorID, &creatorName, &creatorMail,
		&view.CreatedAt, &view.UpdatedAt,
	); err != nil {
		return TeamView{}, err
	}
	if creatorID != nil {
		summary := &CreatorSummary{ID: *creatorID}
		if creatorName != nil {
			summary.Name = *creatorName
		}
		if creatorMail != nil {
			summary.Email = *creatorMail
		}
		view.CreatedBy = summary
	}
	return view, nil
}

func (r *Repository) insertTeam(
	ctx context.Context,
	q DBTX,
	input normalizedInput,
	createdBy string,
) (string, error) {
	const query = `
		INSERT INTO teams (name, description, created_by)
		VALUES ($1, $2, $3::uuid)
		RETURNING id::text`

	var id string
	err := q.QueryRow(ctx, query, input.Name, nullableString(input.Description), createdBy).Scan(&id)
	if err != nil {
		if mapped := mapTeamUniqueViolation(err); mapped != nil {
			return "", mapped
		}
		return "", fmt.Errorf("membuat tim: %w", err)
	}
	return id, nil
}

func (r *Repository) lockTeam(ctx context.Context, q DBTX, id string) (teamRow, error) {
	const query = `
		SELECT id::text, name, description
		FROM teams
		WHERE id = $1::uuid
		FOR UPDATE`

	var row teamRow
	err := q.QueryRow(ctx, query, id).Scan(&row.ID, &row.Name, &row.Description)
	if errors.Is(err, pgx.ErrNoRows) {
		return teamRow{}, ErrNotFound
	}
	if err != nil {
		return teamRow{}, fmt.Errorf("mengunci data tim: %w", err)
	}
	return row, nil
}

func (r *Repository) updateTeam(ctx context.Context, q DBTX, id string, input normalizedInput) error {
	const query = `
		UPDATE teams
		SET name = $2, description = $3, updated_at = now()
		WHERE id = $1::uuid`

	tag, err := q.Exec(ctx, query, id, input.Name, nullableString(input.Description))
	if err != nil {
		if mapped := mapTeamUniqueViolation(err); mapped != nil {
			return mapped
		}
		return fmt.Errorf("memperbarui tim: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return ErrNotFound
	}
	return nil
}

func (r *Repository) countTeamMembers(ctx context.Context, q DBTX, id string) (int64, error) {
	var count int64
	if err := q.QueryRow(ctx, `SELECT count(*) FROM users WHERE team_id = $1::uuid`, id).Scan(&count); err != nil {
		return 0, fmt.Errorf("menghitung anggota tim: %w", err)
	}
	return count, nil
}

func (r *Repository) deleteTeam(ctx context.Context, q DBTX, id string) error {
	tag, err := q.Exec(ctx, `DELETE FROM teams WHERE id = $1::uuid`, id)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			return ErrTeamInUse
		}
		return fmt.Errorf("menghapus tim: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return ErrNotFound
	}
	return nil
}

func (r *Repository) listMemberViews(
	ctx context.Context,
	q DBTX,
	managerID, teamID string,
	filter ListFilter,
	limit int,
	offset int64,
) ([]MemberView, int64, error) {
	where := `u.manager_id = $1::uuid AND u.team_id = $2::uuid`
	args := []any{managerID, teamID}
	if filter.Search != "" {
		args = append(args, filter.Search)
		where += ` AND (strpos(lower(u.name), lower($3)) > 0 OR strpos(lower(u.email), lower($3)) > 0 OR strpos(lower(COALESCE(u.employee_code, '')), lower($3)) > 0)`
	}

	var total int64
	if err := q.QueryRow(
		ctx,
		`SELECT count(*) FROM users u WHERE `+where,
		args...,
	).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("menghitung anggota tim: %w", err)
	}

	listArgs := append([]any(nil), args...)
	limitPlaceholder := fmt.Sprintf("$%d", len(listArgs)+1)
	listArgs = append(listArgs, limit)
	offsetPlaceholder := fmt.Sprintf("$%d", len(listArgs)+1)
	listArgs = append(listArgs, offset)

	rows, err := q.Query(
		ctx,
		`SELECT u.id::text, u.name, u.email, u.role, u.status,
		        u.employee_code, u.position,
		        t.id::text, t.name,
		        u.created_at, u.updated_at
		 FROM users u
		 LEFT JOIN teams t ON t.id = u.team_id
		 WHERE `+where+`
		 ORDER BY u.name ASC, u.id ASC LIMIT `+limitPlaceholder+` OFFSET `+offsetPlaceholder,
		listArgs...,
	)
	if err != nil {
		return nil, 0, fmt.Errorf("membaca anggota tim: %w", err)
	}
	defer rows.Close()

	items := make([]MemberView, 0)
	for rows.Next() {
		var (
			view             MemberView
			role, status     string
			teamID, teamName *string
		)
		if err := rows.Scan(
			&view.ID, &view.Name, &view.Email, &role, &status,
			&view.EmployeeCode, &view.Position,
			&teamID, &teamName,
			&view.CreatedAt, &view.UpdatedAt,
		); err != nil {
			return nil, 0, fmt.Errorf("membaca baris anggota tim: %w", err)
		}
		view.Role = auth.Role(role)
		view.Status = auth.UserStatus(status)
		if teamID != nil {
			team := &MemberTeam{ID: *teamID}
			if teamName != nil {
				team.Name = *teamName
			}
			view.Team = team
		}
		items = append(items, view)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("membaca anggota tim: %w", err)
	}
	return items, total, nil
}

func mapTeamUniqueViolation(err error) error {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23505" {
		return nil
	}
	if pgErr.ConstraintName == "teams_name_lower_uidx" {
		return &ValidationError{Fields: map[string]string{"name": "Nama tim sudah digunakan."}}
	}
	return nil
}

func nullableString(value *string) any {
	if value == nil {
		return nil
	}
	return *value
}
