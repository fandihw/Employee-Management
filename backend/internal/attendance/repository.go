package attendance

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const scheduleColumns = `
	id::text,
	scope,
	COALESCE(user_id::text, ''),
	to_char(work_start, 'HH24:MI'),
	to_char(work_end, 'HH24:MI'),
	late_tolerance_minutes,
	work_days,
	COALESCE(timezone, ''),
	to_char(effective_from, 'YYYY-MM-DD'),
	COALESCE(to_char(effective_to, 'YYYY-MM-DD'), '')`

// Queryer adalah kebutuhan minimal untuk membaca satu baris. *pgxpool.Pool
// maupun pgx.Tx memenuhinya sehingga fungsi di bawah bisa dipakai di dalam
// transaksi modul lain (misalnya koreksi absensi).
type Queryer interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Repository mengakses pengaturan organisasi, jadwal kerja, dan absensi.
type Repository struct {
	pool *pgxpool.Pool
}

// NewRepository membuat repository absensi.
func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) organizationTimezone(ctx context.Context) (string, error) {
	return OrganizationTimezone(ctx, r.pool)
}

// OrganizationTimezone membaca zona waktu organisasi dari baris singleton.
func OrganizationTimezone(ctx context.Context, q Queryer) (string, error) {
	var timezone string
	err := q.QueryRow(ctx, `SELECT timezone FROM organization_settings WHERE id = 1`).Scan(&timezone)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrOrganizationSettingsNotFound
	}
	if err != nil {
		return "", fmt.Errorf("membaca zona waktu organisasi: %w", err)
	}
	return timezone, nil
}

func (r *Repository) findEffectiveSchedule(
	ctx context.Context,
	userID string,
	workDate string,
	organizationTimezone string,
) (WorkSchedule, error) {
	return FindEffectiveSchedule(ctx, r.pool, userID, workDate, organizationTimezone)
}

// FindEffectiveSchedule memilih jadwal individual yang berlaku lebih dulu,
// lalu jatuh ke jadwal organisasi. Jadwal individual mewarisi zona waktu
// organisasi karena kolom timezone-nya NULL menurut erd.md.
func FindEffectiveSchedule(
	ctx context.Context,
	q Queryer,
	userID string,
	workDate string,
	organizationTimezone string,
) (WorkSchedule, error) {
	const individualQuery = `
		SELECT ` + scheduleColumns + `
		FROM work_schedules
		WHERE scope = 'individual'
		  AND user_id = $1::uuid
		  AND effective_from <= $2::date
		  AND (effective_to IS NULL OR effective_to > $2::date)
		ORDER BY effective_from DESC, created_at DESC, id DESC
		LIMIT 1`

	schedule, err := scanWorkSchedule(q.QueryRow(ctx, individualQuery, userID, workDate))
	if err == nil {
		schedule.Timezone = organizationTimezone
		return schedule, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return WorkSchedule{}, fmt.Errorf("membaca jadwal individual: %w", err)
	}

	const organizationQuery = `
		SELECT ` + scheduleColumns + `
		FROM work_schedules
		WHERE scope = 'organization'
		  AND effective_from <= $1::date
		  AND (effective_to IS NULL OR effective_to > $1::date)
		ORDER BY effective_from DESC, created_at DESC, id DESC
		LIMIT 1`

	schedule, err = scanWorkSchedule(q.QueryRow(ctx, organizationQuery, workDate))
	if errors.Is(err, pgx.ErrNoRows) {
		return WorkSchedule{}, ErrScheduleNotFound
	}
	if err != nil {
		return WorkSchedule{}, fmt.Errorf("membaca jadwal organisasi: %w", err)
	}
	if schedule.Timezone == "" {
		schedule.Timezone = organizationTimezone
	}
	return schedule, nil
}

func scanWorkSchedule(row pgx.Row) (WorkSchedule, error) {
	var (
		schedule    WorkSchedule
		effectiveTo string
	)
	err := row.Scan(
		&schedule.ID,
		&schedule.Scope,
		&schedule.UserID,
		&schedule.WorkStart,
		&schedule.WorkEnd,
		&schedule.LateToleranceMinutes,
		&schedule.WorkDays,
		&schedule.Timezone,
		&schedule.EffectiveFrom,
		&effectiveTo,
	)
	if err != nil {
		return WorkSchedule{}, err
	}
	if effectiveTo != "" {
		schedule.EffectiveTo = &effectiveTo
	}
	return schedule, nil
}

func (r *Repository) findAttendance(ctx context.Context, userID, workDate string) (AttendanceRecord, error) {
	const query = `
		SELECT id::text, user_id::text, to_char(work_date, 'YYYY-MM-DD'),
		       check_in_at, check_out_at, status, source, has_correction
		FROM attendances
		WHERE user_id = $1::uuid AND work_date = $2::date`

	var record AttendanceRecord
	err := r.pool.QueryRow(ctx, query, userID, workDate).Scan(
		&record.ID,
		&record.UserID,
		&record.WorkDate,
		&record.CheckInAt,
		&record.CheckOutAt,
		&record.Status,
		&record.Source,
		&record.HasCorrection,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return AttendanceRecord{}, errAttendanceNotFound
	}
	if err != nil {
		return AttendanceRecord{}, fmt.Errorf("membaca absensi: %w", err)
	}
	return record, nil
}

type historyRecord struct {
	ID            string
	WorkDate      string
	CheckInAt     time.Time
	CheckOutAt    *time.Time
	Status        string
	HasCorrection bool
}

// listHistory mengembalikan riwayat absensi milik satu pengguna beserta total
// baris yang cocok dengan filter. from dan to inklusif; nil berarti tanpa batas.
func (r *Repository) listHistory(
	ctx context.Context,
	userID string,
	from, to *string,
	status string,
	limit int,
	offset int64,
) ([]historyRecord, int64, error) {
	baseFilter := `
		user_id = $1::uuid
		AND ($2::date IS NULL OR work_date >= $2::date)
		AND ($3::date IS NULL OR work_date <= $3::date)`

	var (
		fromArg   any
		toArg     any
		statusArg any
	)
	if from != nil {
		fromArg = *from
	}
	if to != nil {
		toArg = *to
	}
	if status != "" {
		statusArg = status
	}

	var total int64
	if err := r.pool.QueryRow(
		ctx,
		`SELECT count(*) FROM attendances WHERE `+baseFilter+`
		AND ($4::text IS NULL OR status = $4::text)`,
		userID, fromArg, toArg, statusArg,
	).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("menghitung riwayat absensi: %w", err)
	}

	rows, err := r.pool.Query(
		ctx,
		`SELECT id::text, to_char(work_date, 'YYYY-MM-DD'), check_in_at,
		        check_out_at, status, has_correction
		 FROM attendances
		 WHERE `+baseFilter+`
		 AND ($6::text IS NULL OR status = $6::text)
		 ORDER BY work_date DESC, id DESC
		 LIMIT $4 OFFSET $5`,
		userID, fromArg, toArg, limit, offset, statusArg,
	)
	if err != nil {
		return nil, 0, fmt.Errorf("membaca riwayat absensi: %w", err)
	}
	defer rows.Close()

	records := make([]historyRecord, 0)
	for rows.Next() {
		var record historyRecord
		if err := rows.Scan(
			&record.ID,
			&record.WorkDate,
			&record.CheckInAt,
			&record.CheckOutAt,
			&record.Status,
			&record.HasCorrection,
		); err != nil {
			return nil, 0, fmt.Errorf("membaca baris riwayat absensi: %w", err)
		}
		records = append(records, record)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("membaca riwayat absensi: %w", err)
	}
	return records, total, nil
}

func (r *Repository) insertAttendance(ctx context.Context, input InsertAttendanceInput) error {
	const query = `
		INSERT INTO attendances
			(user_id, work_date, check_in_at, status, source, work_schedule_id,
			 schedule_scope, scheduled_start, scheduled_end, late_tolerance_minutes, timezone)
		VALUES
			($1::uuid, $2::date, $3, $4, 'web', $5::uuid,
			 $6, $7::time, $8::time, $9, $10)`

	_, err := r.pool.Exec(
		ctx,
		query,
		input.UserID,
		input.WorkDate,
		input.CheckInAt,
		input.Status,
		input.WorkScheduleID,
		input.ScheduleScope,
		input.ScheduledStart,
		input.ScheduledEnd,
		input.LateToleranceMinutes,
		input.Timezone,
	)
	if err == nil {
		return nil
	}

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "attendances_user_work_date_key" {
		return ErrAlreadyCheckedIn
	}
	return fmt.Errorf("membuat absensi: %w", err)
}

func (r *Repository) checkOutAttendance(
	ctx context.Context,
	userID, workDate string,
	checkOutAt time.Time,
) (bool, error) {
	const query = `
		UPDATE attendances
		SET check_out_at = $3, updated_at = now()
		WHERE user_id = $1::uuid AND work_date = $2::date AND check_out_at IS NULL`

	tag, err := r.pool.Exec(ctx, query, userID, workDate, checkOutAt)
	if err != nil {
		return false, fmt.Errorf("memperbarui check-out: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}
