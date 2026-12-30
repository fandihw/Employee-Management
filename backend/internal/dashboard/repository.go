package dashboard

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"employee-management/backend/internal/auth"
)

// Repository membaca ringkasan dashboard dari users, attendances, dan teams.
type Repository struct {
	pool *pgxpool.Pool
}

// NewRepository membuat repository dashboard.
func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

// buildScopeWhere menentukan cakupan karyawan: Admin/HR seluruh karyawan aktif,
// Manajer hanya bawahan langsung pada tim yang sama. Scope tidak pernah berasal
// dari input klien.
func buildScopeWhere(actor auth.Principal) (string, []any) {
	if actor.User.Role == auth.RoleAdminHR {
		return "u.status = 'active'", nil
	}
	if actor.User.Role == auth.RoleManajer && actor.User.TeamID != nil {
		return "u.status = 'active' AND u.manager_id = $1::uuid AND u.team_id = $2::uuid",
			[]any{actor.User.ID, *actor.User.TeamID}
	}
	return "FALSE", nil
}

func (r *Repository) summary(
	ctx context.Context,
	actor auth.Principal,
	workDate string,
) (Summary, error) {
	where, args := buildScopeWhere(actor)
	args = append(args, workDate)
	datePlaceholder := fmt.Sprintf("$%d", len(args))

	query := `
		SELECT count(*),
		       count(*) FILTER (WHERE a.id IS NOT NULL),
		       count(*) FILTER (WHERE a.status = 'terlambat'),
		       count(*) FILTER (WHERE a.id IS NULL)
		FROM users u
		LEFT JOIN attendances a ON a.user_id = u.id AND a.work_date = ` + datePlaceholder + `::date
		WHERE ` + where

	var summary Summary
	if err := r.pool.QueryRow(ctx, query, args...).Scan(
		&summary.Total, &summary.SudahCheckIn, &summary.Terlambat, &summary.BelumCheckIn,
	); err != nil {
		return Summary{}, fmt.Errorf("menghitung ringkasan dashboard: %w", err)
	}
	return summary, nil
}

func (r *Repository) listItems(
	ctx context.Context,
	actor auth.Principal,
	filter Filter,
	workDate string,
	limit int,
	offset int64,
) ([]Item, int64, error) {
	where, scopeArgs := buildScopeWhere(actor)
	args := append([]any(nil), scopeArgs...)
	addArg := func(value any) string {
		args = append(args, value)
		return fmt.Sprintf("$%d", len(args))
	}

	datePlaceholder := addArg(workDate)
	join := `LEFT JOIN attendances a ON a.user_id = u.id AND a.work_date = ` + datePlaceholder + `::date`

	conditions := []string{where}
	if filter.Search != "" {
		p := addArg(filter.Search)
		conditions = append(conditions, fmt.Sprintf(
			"(strpos(lower(u.name), lower(%s)) > 0 OR strpos(lower(u.email), lower(%s)) > 0 OR strpos(lower(COALESCE(u.employee_code, '')), lower(%s)) > 0)",
			p, p, p,
		))
	}
	switch filter.Status {
	case StatusBelumCheckIn:
		conditions = append(conditions, "a.id IS NULL")
	case StatusTerlambat:
		conditions = append(conditions, "a.status = 'terlambat'")
	case StatusSudahCheckIn:
		conditions = append(conditions, "a.id IS NOT NULL")
	}
	whereSQL := strings.Join(conditions, " AND ")

	var total int64
	if err := r.pool.QueryRow(
		ctx,
		`SELECT count(*) FROM users u `+join+` WHERE `+whereSQL,
		args...,
	).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("menghitung daftar dashboard: %w", err)
	}

	listArgs := append([]any(nil), args...)
	limitPlaceholder := fmt.Sprintf("$%d", len(listArgs)+1)
	listArgs = append(listArgs, limit)
	offsetPlaceholder := fmt.Sprintf("$%d", len(listArgs)+1)
	listArgs = append(listArgs, offset)

	rows, err := r.pool.Query(
		ctx,
		`SELECT u.id::text, u.name, u.email, u.role, u.employee_code, u.position,
		        u.team_id::text,
		        COALESCE(a.id::text, ''), a.check_in_at, a.check_out_at,
		        COALESCE(a.status, ''), COALESCE(a.source, ''),
		        COALESCE(a.has_correction, false)
		 FROM users u `+join+`
		 WHERE `+whereSQL+`
		 ORDER BY u.name ASC, u.id ASC LIMIT `+limitPlaceholder+` OFFSET `+offsetPlaceholder,
		listArgs...,
	)
	if err != nil {
		return nil, 0, fmt.Errorf("membaca daftar dashboard: %w", err)
	}
	defer rows.Close()

	items := make([]Item, 0)
	for rows.Next() {
		var (
			item              Item
			role              string
			attendanceID      string
			attendanceStatus  string
			source            string
			checkIn, checkOut *time.Time
			hasCorrection     bool
		)
		if err := rows.Scan(
			&item.Employee.ID, &item.Employee.Name, &item.Employee.Email, &role,
			&item.Employee.EmployeeCode, &item.Employee.Position, &item.Employee.TeamID,
			&attendanceID, &checkIn, &checkOut, &attendanceStatus, &source, &hasCorrection,
		); err != nil {
			return nil, 0, fmt.Errorf("membaca baris dashboard: %w", err)
		}
		item.Employee.Role = auth.Role(role)
		item.WorkDate = workDate
		item.CheckInAt = checkIn
		item.CheckOutAt = checkOut
		item.HasCorrection = hasCorrection
		if attendanceID != "" {
			id := attendanceID
			item.AttendanceID = &id
			item.Status = attendanceStatus
			src := source
			item.Source = &src
		} else {
			item.Status = StatusBelumCheckIn
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("membaca daftar dashboard: %w", err)
	}
	return items, total, nil
}

func (r *Repository) getTeamSummary(ctx context.Context, teamID string) (*TeamSummary, error) {
	var team TeamSummary
	err := r.pool.QueryRow(
		ctx,
		`SELECT id::text, name FROM teams WHERE id = $1::uuid`,
		teamID,
	).Scan(&team.ID, &team.Name)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("membaca tim dashboard: %w", err)
	}
	return &team, nil
}
