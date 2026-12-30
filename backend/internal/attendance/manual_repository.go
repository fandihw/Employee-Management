package attendance

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// ExecQueryer dipenuhi *pgxpool.Pool dan pgx.Tx; dipakai repository koreksi
// manual/audit agar query bisa berjalan di dalam transaksi.
type ExecQueryer interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

type manualAttendanceRow struct {
	ID                   string
	CheckInAt            time.Time
	CheckOutAt           *time.Time
	Status               string
	Source               string
	WorkScheduleID       string
	ScheduleScope        string
	ScheduledStart       string
	ScheduledEnd         string
	LateToleranceMinutes int
	Timezone             string
}

type insertManualAttendanceParams struct {
	UserID               string
	WorkDate             string
	CheckInAt            time.Time
	CheckOutAt           *time.Time
	Status               string
	WorkScheduleID       string
	ScheduleScope        string
	ScheduledStart       string
	ScheduledEnd         string
	LateToleranceMinutes int
	Timezone             string
}

type manualAuditParams struct {
	AttendanceID  string
	ActorID       string
	Action        string
	OldCheckInAt  *time.Time
	NewCheckInAt  *time.Time
	OldCheckOutAt *time.Time
	NewCheckOutAt *time.Time
	OldStatus     *string
	NewStatus     *string
	Reason        string
}

func (r *Repository) getUserSummary(ctx context.Context, q Queryer, userID string) (UserSummary, error) {
	const query = `SELECT id::text, name, email, role FROM users WHERE id = $1::uuid`

	var summary UserSummary
	err := q.QueryRow(ctx, query, userID).Scan(&summary.ID, &summary.Name, &summary.Email, &summary.Role)
	if errors.Is(err, pgx.ErrNoRows) {
		return UserSummary{}, ErrEmployeeNotFound
	}
	if err != nil {
		return UserSummary{}, fmt.Errorf("membaca karyawan: %w", err)
	}
	return summary, nil
}

func (r *Repository) findAttendanceForManual(
	ctx context.Context,
	q ExecQueryer,
	userID, workDate string,
	forUpdate bool,
) (*manualAttendanceRow, error) {
	query := `
		SELECT id::text, check_in_at, check_out_at, status, source,
		       work_schedule_id::text, schedule_scope,
		       to_char(scheduled_start, 'HH24:MI'), to_char(scheduled_end, 'HH24:MI'),
		       late_tolerance_minutes, timezone
		FROM attendances
		WHERE user_id = $1::uuid AND work_date = $2::date`
	if forUpdate {
		query += ` FOR UPDATE`
	}

	var row manualAttendanceRow
	err := q.QueryRow(ctx, query, userID, workDate).Scan(
		&row.ID, &row.CheckInAt, &row.CheckOutAt, &row.Status, &row.Source,
		&row.WorkScheduleID, &row.ScheduleScope,
		&row.ScheduledStart, &row.ScheduledEnd,
		&row.LateToleranceMinutes, &row.Timezone,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("membaca absensi: %w", err)
	}
	return &row, nil
}

func (r *Repository) insertManualAttendance(
	ctx context.Context,
	q ExecQueryer,
	params insertManualAttendanceParams,
) (string, error) {
	const query = `
		INSERT INTO attendances
			(user_id, work_date, check_in_at, check_out_at, status, source,
			 work_schedule_id, schedule_scope, scheduled_start, scheduled_end,
			 late_tolerance_minutes, timezone, has_correction)
		VALUES
			($1::uuid, $2::date, $3, $4, $5, 'koreksi_manual',
			 $6::uuid, $7, $8::time, $9::time,
			 $10, $11, true)
		RETURNING id::text`

	var id string
	err := q.QueryRow(
		ctx, query,
		params.UserID, params.WorkDate, params.CheckInAt, nullableTimeArg(params.CheckOutAt),
		params.Status, params.WorkScheduleID, params.ScheduleScope,
		params.ScheduledStart, params.ScheduledEnd,
		params.LateToleranceMinutes, params.Timezone,
	).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("membuat absensi koreksi manual: %w", err)
	}
	return id, nil
}

func (r *Repository) updateManualAttendance(
	ctx context.Context,
	q ExecQueryer,
	attendanceID string,
	checkInAt time.Time,
	checkOutAt *time.Time,
	status string,
) error {
	const query = `
		UPDATE attendances
		SET check_in_at = $2,
		    check_out_at = $3,
		    status = $4,
		    source = 'koreksi_manual',
		    has_correction = true,
		    updated_at = now()
		WHERE id = $1::uuid`

	tag, err := q.Exec(ctx, query, attendanceID, checkInAt, nullableTimeArg(checkOutAt), status)
	if err != nil {
		return fmt.Errorf("memperbarui absensi koreksi manual: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return ErrEmployeeNotFound
	}
	return nil
}

func (r *Repository) insertManualAudit(ctx context.Context, q Queryer, params manualAuditParams) (int64, error) {
	const query = `
		INSERT INTO attendance_audit_logs
			(attendance_id, actor_id, action,
			 old_check_in_at, new_check_in_at, old_check_out_at, new_check_out_at,
			 old_status, new_status, reason)
		VALUES
			($1::uuid, $2::uuid, $3,
			 $4, $5, $6, $7,
			 $8, $9, $10)
		RETURNING id`

	var id int64
	err := q.QueryRow(
		ctx, query,
		params.AttendanceID, params.ActorID, params.Action,
		nullableTimeArg(params.OldCheckInAt), nullableTimeArg(params.NewCheckInAt),
		nullableTimeArg(params.OldCheckOutAt), nullableTimeArg(params.NewCheckOutAt),
		nullableStringArg(params.OldStatus), nullableStringArg(params.NewStatus),
		params.Reason,
	).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("mencatat audit absensi manual: %w", err)
	}
	return id, nil
}

const attendanceDetailSelect = `
	SELECT a.id::text,
	       u.id::text, u.name, u.email, u.role,
	       to_char(a.work_date, 'YYYY-MM-DD'),
	       a.check_in_at, a.check_out_at, a.status, a.source, a.has_correction,
	       a.work_schedule_id::text, a.schedule_scope,
	       to_char(a.scheduled_start, 'HH24:MI'), to_char(a.scheduled_end, 'HH24:MI'),
	       a.late_tolerance_minutes, a.timezone
	FROM attendances a
	JOIN users u ON u.id = a.user_id`

func (r *Repository) getAttendanceDetailView(ctx context.Context, q Queryer, attendanceID string) (AttendanceDetailView, error) {
	var view AttendanceDetailView
	err := q.QueryRow(ctx, attendanceDetailSelect+` WHERE a.id = $1::uuid`, attendanceID).Scan(
		&view.ID,
		&view.Employee.ID, &view.Employee.Name, &view.Employee.Email, &view.Employee.Role,
		&view.WorkDate,
		&view.CheckInAt, &view.CheckOutAt, &view.Status, &view.Source, &view.HasCorrection,
		&view.Schedule.ScheduleID, &view.Schedule.Scope,
		&view.Schedule.ScheduledStart, &view.Schedule.ScheduledEnd,
		&view.Schedule.LateToleranceMinutes, &view.Schedule.Timezone,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return AttendanceDetailView{}, ErrEmployeeNotFound
	}
	if err != nil {
		return AttendanceDetailView{}, fmt.Errorf("membaca detail absensi: %w", err)
	}
	return view, nil
}

const auditLogSelect = `
	SELECT l.id, l.attendance_id::text,
	       to_char(att.work_date, 'YYYY-MM-DD'),
	       emp.id::text, emp.name, emp.email, emp.role,
	       actor.id::text, actor.name, actor.email, actor.role,
	       l.action,
	       l.old_check_in_at, l.new_check_in_at,
	       l.old_check_out_at, l.new_check_out_at,
	       l.old_status, l.new_status,
	       l.reason, l.correction_request_id::text, l.created_at
	FROM attendance_audit_logs l
	JOIN attendances att ON att.id = l.attendance_id
	JOIN users emp ON emp.id = att.user_id
	JOIN users actor ON actor.id = l.actor_id`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanAuditLog(row rowScanner) (AuditLogView, error) {
	var view AuditLogView
	err := row.Scan(
		&view.ID, &view.AttendanceID, &view.WorkDate,
		&view.Employee.ID, &view.Employee.Name, &view.Employee.Email, &view.Employee.Role,
		&view.Actor.ID, &view.Actor.Name, &view.Actor.Email, &view.Actor.Role,
		&view.Action,
		&view.OldCheckInAt, &view.NewCheckInAt,
		&view.OldCheckOutAt, &view.NewCheckOutAt,
		&view.OldStatus, &view.NewStatus,
		&view.Reason, &view.CorrectionRequestID, &view.CreatedAt,
	)
	if err != nil {
		return AuditLogView{}, err
	}
	return view, nil
}

func (r *Repository) getAuditLogView(ctx context.Context, q Queryer, id int64) (AuditLogView, error) {
	view, err := scanAuditLog(q.QueryRow(ctx, auditLogSelect+` WHERE l.id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return AuditLogView{}, ErrEmployeeNotFound
	}
	if err != nil {
		return AuditLogView{}, fmt.Errorf("membaca audit absensi: %w", err)
	}
	return view, nil
}

func (r *Repository) listAuditLogViews(
	ctx context.Context,
	q ExecQueryer,
	filter AuditLogFilter,
	limit int,
	offset int64,
) ([]AuditLogView, int64, error) {
	where := make([]string, 0, 5)
	args := make([]any, 0, 7)
	addArg := func(value any) string {
		args = append(args, value)
		return fmt.Sprintf("$%d", len(args))
	}
	if filter.EmployeeID != "" {
		where = append(where, "att.user_id = "+addArg(filter.EmployeeID)+"::uuid")
	}
	if filter.AttendanceID != "" {
		where = append(where, "l.attendance_id = "+addArg(filter.AttendanceID)+"::uuid")
	}
	if filter.Action != "" {
		where = append(where, "l.action = "+addArg(filter.Action))
	}
	if filter.From != "" {
		where = append(where, "att.work_date >= "+addArg(filter.From)+"::date")
	}
	if filter.To != "" {
		where = append(where, "att.work_date <= "+addArg(filter.To)+"::date")
	}
	whereSQL := "TRUE"
	if len(where) > 0 {
		whereSQL = strings.Join(where, " AND ")
	}

	var total int64
	if err := q.QueryRow(
		ctx,
		`SELECT count(*)
		 FROM attendance_audit_logs l
		 JOIN attendances att ON att.id = l.attendance_id
		 WHERE `+whereSQL,
		args...,
	).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("menghitung audit absensi: %w", err)
	}

	listArgs := append([]any(nil), args...)
	limitPlaceholder := fmt.Sprintf("$%d", len(listArgs)+1)
	listArgs = append(listArgs, limit)
	offsetPlaceholder := fmt.Sprintf("$%d", len(listArgs)+1)
	listArgs = append(listArgs, offset)

	rows, err := q.Query(
		ctx,
		auditLogSelect+` WHERE `+whereSQL+
			` ORDER BY l.created_at DESC, l.id DESC LIMIT `+limitPlaceholder+
			` OFFSET `+offsetPlaceholder,
		listArgs...,
	)
	if err != nil {
		return nil, 0, fmt.Errorf("membaca audit absensi: %w", err)
	}
	defer rows.Close()

	items := make([]AuditLogView, 0)
	for rows.Next() {
		view, err := scanAuditLog(rows)
		if err != nil {
			return nil, 0, fmt.Errorf("membaca baris audit absensi: %w", err)
		}
		items = append(items, view)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("membaca audit absensi: %w", err)
	}
	return items, total, nil
}

func nullableTimeArg(value *time.Time) any {
	if value == nil {
		return nil
	}
	return *value
}

func nullableStringArg(value *string) any {
	if value == nil {
		return nil
	}
	return *value
}
