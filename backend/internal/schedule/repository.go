package schedule

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// DBTX adalah kebutuhan akses database yang dipenuhi *pgxpool.Pool dan pgx.Tx.
type DBTX interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// Repository mengakses pengaturan organisasi, jadwal kerja, pengguna, dan
// audit jadwal.
type Repository struct {
	pool *pgxpool.Pool
}

// NewRepository membuat repository jadwal.
func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

const scheduleSelect = `
	SELECT s.id::text, s.scope, COALESCE(s.user_id::text, ''),
	       to_char(s.work_start, 'HH24:MI'), to_char(s.work_end, 'HH24:MI'),
	       s.late_tolerance_minutes, s.work_days, COALESCE(s.timezone, ''),
	       to_char(s.effective_from, 'YYYY-MM-DD'),
	       COALESCE(to_char(s.effective_to, 'YYYY-MM-DD'), ''),
	       c.id::text, c.name, c.email,
	       u.id::text, u.name, u.email,
	       s.created_at, s.updated_at
	FROM work_schedules s
	LEFT JOIN users c ON c.id = s.created_by
	LEFT JOIN users u ON u.id = s.updated_by`

func (r *Repository) scanSchedule(row pgx.Row) (scheduleRow, error) {
	var (
		record      scheduleRow
		userID      string
		timezone    string
		effectiveTo string
		creatorID   *string
		creatorName *string
		creatorMail *string
		updaterID   *string
		updaterName *string
		updaterMail *string
	)
	err := row.Scan(
		&record.ID, &record.Scope, &userID,
		&record.WorkStart, &record.WorkEnd,
		&record.LateToleranceMinutes, &record.WorkDays, &timezone,
		&record.EffectiveFrom, &effectiveTo,
		&creatorID, &creatorName, &creatorMail,
		&updaterID, &updaterName, &updaterMail,
		&record.CreatedAt, &record.UpdatedAt,
	)
	if err != nil {
		return scheduleRow{}, err
	}
	if userID != "" {
		record.UserID = &userID
	}
	if timezone != "" {
		record.Timezone = &timezone
	}
	if effectiveTo != "" {
		record.EffectiveTo = &effectiveTo
	}
	if creatorID != nil {
		summary := &UserSummary{ID: *creatorID}
		if creatorName != nil {
			summary.Name = *creatorName
		}
		if creatorMail != nil {
			summary.Email = *creatorMail
		}
		record.CreatedBy = summary
	}
	if updaterID != nil {
		summary := &UserSummary{ID: *updaterID}
		if updaterName != nil {
			summary.Name = *updaterName
		}
		if updaterMail != nil {
			summary.Email = *updaterMail
		}
		record.UpdatedBy = summary
	}
	return record, nil
}

func (r *Repository) getOpenOrganizationSchedule(ctx context.Context, q DBTX, forUpdate bool) (scheduleRow, error) {
	query := scheduleSelect + `
		WHERE s.scope = 'organization' AND s.effective_to IS NULL`
	if forUpdate {
		query += ` FOR UPDATE OF s`
	}
	record, err := r.scanSchedule(q.QueryRow(ctx, query))
	if errors.Is(err, pgx.ErrNoRows) {
		return scheduleRow{}, errScheduleNotFound
	}
	if err != nil {
		return scheduleRow{}, fmt.Errorf("membaca jadwal organisasi: %w", err)
	}
	return record, nil
}

func (r *Repository) getOpenIndividualSchedule(ctx context.Context, q DBTX, userID string, forUpdate bool) (scheduleRow, error) {
	query := scheduleSelect + `
		WHERE s.scope = 'individual' AND s.user_id = $1::uuid AND s.effective_to IS NULL`
	if forUpdate {
		query += ` FOR UPDATE OF s`
	}
	record, err := r.scanSchedule(q.QueryRow(ctx, query, userID))
	if errors.Is(err, pgx.ErrNoRows) {
		return scheduleRow{}, errScheduleNotFound
	}
	if err != nil {
		return scheduleRow{}, fmt.Errorf("membaca jadwal individual: %w", err)
	}
	return record, nil
}

func (r *Repository) lockOrganizationTimezone(ctx context.Context, q DBTX) (string, error) {
	var timezone string
	err := q.QueryRow(ctx, `SELECT timezone FROM organization_settings WHERE id = 1 FOR UPDATE`).Scan(&timezone)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", errOrganizationSettingsNotFound
	}
	if err != nil {
		return "", fmt.Errorf("mengunci pengaturan organisasi: %w", err)
	}
	return timezone, nil
}

func (r *Repository) updateOrganizationTimezone(ctx context.Context, q DBTX, timezone, updatedBy string) error {
	tag, err := q.Exec(
		ctx,
		`UPDATE organization_settings
		 SET timezone = $1, updated_by = $2::uuid, updated_at = now()
		 WHERE id = 1`,
		timezone, updatedBy,
	)
	if err != nil {
		return fmt.Errorf("memperbarui zona waktu organisasi: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return errOrganizationSettingsNotFound
	}
	return nil
}

func (r *Repository) insertSchedule(ctx context.Context, q DBTX, params insertScheduleParams) (string, error) {
	const query = `
		INSERT INTO work_schedules
			(scope, user_id, work_start, work_end, late_tolerance_minutes,
			 work_days, timezone, effective_from, created_by)
		VALUES
			($1, $2::uuid, $3::time, $4::time, $5,
			 $6::smallint[], $7, $8::date, $9::uuid)
		RETURNING id::text`

	var id string
	err := q.QueryRow(
		ctx, query,
		params.Scope, nullableString(params.UserID),
		params.WorkStart, params.WorkEnd, params.LateToleranceMinutes,
		params.WorkDays, nullableString(params.Timezone),
		params.EffectiveFrom, params.CreatedBy,
	).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("membuat jadwal kerja: %w", err)
	}
	return id, nil
}

func (r *Repository) updateScheduleFields(ctx context.Context, q DBTX, params updateScheduleParams) error {
	const query = `
		UPDATE work_schedules
		SET work_start = $2::time,
		    work_end = $3::time,
		    late_tolerance_minutes = $4,
		    work_days = $5::smallint[],
		    timezone = $6,
		    updated_by = $7::uuid,
		    updated_at = now()
		WHERE id = $1::uuid`

	tag, err := q.Exec(
		ctx, query,
		params.ID, params.WorkStart, params.WorkEnd,
		params.LateToleranceMinutes, params.WorkDays,
		nullableString(params.Timezone), params.UpdatedBy,
	)
	if err != nil {
		return fmt.Errorf("memperbarui jadwal kerja: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return errScheduleNotFound
	}
	return nil
}

func (r *Repository) closeSchedule(ctx context.Context, q DBTX, id, effectiveTo, updatedBy string) error {
	tag, err := q.Exec(
		ctx,
		`UPDATE work_schedules
		 SET effective_to = $2::date, updated_by = $3::uuid, updated_at = now()
		 WHERE id = $1::uuid`,
		id, effectiveTo, updatedBy,
	)
	if err != nil {
		return fmt.Errorf("menutup versi jadwal kerja: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return errScheduleNotFound
	}
	return nil
}

func (r *Repository) countAttendanceReferences(ctx context.Context, q DBTX, scheduleID string) (int64, error) {
	var count int64
	if err := q.QueryRow(
		ctx,
		`SELECT count(*) FROM attendances WHERE work_schedule_id = $1::uuid`,
		scheduleID,
	).Scan(&count); err != nil {
		return 0, fmt.Errorf("menghitung referensi absensi jadwal: %w", err)
	}
	return count, nil
}

func (r *Repository) deleteScheduleAudits(ctx context.Context, q DBTX, scheduleID string) error {
	if _, err := q.Exec(
		ctx,
		`DELETE FROM work_schedule_audit_logs WHERE work_schedule_id = $1::uuid`,
		scheduleID,
	); err != nil {
		return fmt.Errorf("membersihkan audit jadwal yang belum berlaku: %w", err)
	}
	return nil
}

func (r *Repository) deleteSchedule(ctx context.Context, q DBTX, id string) error {
	tag, err := q.Exec(ctx, `DELETE FROM work_schedules WHERE id = $1::uuid`, id)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			return errScheduleInUse
		}
		return fmt.Errorf("menghapus jadwal kerja: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return errScheduleNotFound
	}
	return nil
}

func (r *Repository) insertScheduleAudit(ctx context.Context, q DBTX, params auditLogParams) error {
	const query = `
		INSERT INTO work_schedule_audit_logs
			(work_schedule_id, scope, employee_id, actor_id,
			 before_values, after_values, effective_from)
		VALUES
			($1::uuid, $2, $3::uuid, $4::uuid,
			 $5::jsonb, $6::jsonb, $7::date)`

	if _, err := q.Exec(
		ctx, query,
		params.ScheduleID, params.Scope, nullableString(params.EmployeeID), params.ActorID,
		nullableBytes(params.BeforeValues), nullableBytes(params.AfterValues),
		params.EffectiveFrom,
	); err != nil {
		return fmt.Errorf("menulis audit jadwal kerja: %w", err)
	}
	return nil
}

func (r *Repository) getUserAccess(ctx context.Context, q DBTX, userID string) (userAccess, error) {
	const query = `
		SELECT id::text, name, email, role, status, team_id::text, manager_id::text
		FROM users
		WHERE id = $1::uuid`

	var (
		user userAccess
	)
	err := q.QueryRow(ctx, query, userID).Scan(
		&user.ID, &user.Name, &user.Email, &user.Role, &user.Status,
		&user.TeamID, &user.ManagerID,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return userAccess{}, ErrNotFound
	}
	if err != nil {
		return userAccess{}, fmt.Errorf("membaca anggota tim: %w", err)
	}
	return user, nil
}

func (r *Repository) organizationTimezone(ctx context.Context, q DBTX) (string, error) {
	var timezone string
	err := q.QueryRow(ctx, `SELECT timezone FROM organization_settings WHERE id = 1`).Scan(&timezone)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", errOrganizationSettingsNotFound
	}
	if err != nil {
		return "", fmt.Errorf("membaca zona waktu organisasi: %w", err)
	}
	return timezone, nil
}

func nullableString(value *string) any {
	if value == nil {
		return nil
	}
	return *value
}

func nullableBytes(value []byte) any {
	if len(value) == 0 {
		return nil
	}
	return string(value)
}
