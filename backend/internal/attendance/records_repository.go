package attendance

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"employee-management/backend/internal/auth"
)

type recordScope struct {
	where string
	args  []any
}

// recordScopeWhere menentukan cakupan catatan absensi dari principal, tidak
// pernah dari input klien. Admin/HR melihat semua; Manajer hanya anggota tim
// dengan manager_id = dirinya dan team_id sama; selain itu tidak ada akses.
func recordScopeWhere(actor auth.Principal) recordScope {
	switch actor.User.Role {
	case auth.RoleAdminHR:
		return recordScope{where: "TRUE"}
	case auth.RoleManajer:
		if actor.User.TeamID == nil {
			return recordScope{where: "FALSE"}
		}
		return recordScope{
			where: "u.manager_id = $1::uuid AND u.team_id = $2::uuid",
			args:  []any{actor.User.ID, *actor.User.TeamID},
		}
	default:
		return recordScope{where: "FALSE"}
	}
}

func (r *Repository) listRecords(
	ctx context.Context,
	actor auth.Principal,
	filter RecordsFilter,
	limit int,
	offset int64,
) ([]RecordItem, int64, error) {
	scope := recordScopeWhere(actor)
	where := []string{scope.where}
	args := append([]any(nil), scope.args...)
	addArg := func(value any) string {
		args = append(args, value)
		return fmt.Sprintf("$%d", len(args))
	}

	if filter.Search != "" {
		p := addArg(filter.Search)
		where = append(where, fmt.Sprintf(
			"(strpos(lower(u.name), lower(%s)) > 0 OR strpos(lower(u.email), lower(%s)) > 0 OR strpos(lower(COALESCE(u.employee_code, '')), lower(%s)) > 0)",
			p, p, p,
		))
	}
	if filter.EmployeeID != "" {
		where = append(where, "a.user_id = "+addArg(filter.EmployeeID)+"::uuid")
	}
	if filter.From != "" {
		where = append(where, "a.work_date >= "+addArg(filter.From)+"::date")
	}
	if filter.To != "" {
		where = append(where, "a.work_date <= "+addArg(filter.To)+"::date")
	}
	if filter.Status != "" {
		where = append(where, "a.status = "+addArg(filter.Status))
	}
	if filter.TeamID != "" {
		where = append(where, "u.team_id = "+addArg(filter.TeamID)+"::uuid")
	}
	if filter.Corrected {
		where = append(where, "a.has_correction = true")
	}
	whereSQL := strings.Join(where, " AND ")

	const from = `
		FROM attendances a
		JOIN users u ON u.id = a.user_id
		LEFT JOIN teams t ON t.id = u.team_id`

	var total int64
	if err := r.pool.QueryRow(
		ctx,
		`SELECT count(*) `+from+` WHERE `+whereSQL,
		args...,
	).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("menghitung catatan absensi: %w", err)
	}

	listArgs := append([]any(nil), args...)
	limitPlaceholder := fmt.Sprintf("$%d", len(listArgs)+1)
	listArgs = append(listArgs, limit)
	offsetPlaceholder := fmt.Sprintf("$%d", len(listArgs)+1)
	listArgs = append(listArgs, offset)

	rows, err := r.pool.Query(
		ctx,
		`SELECT a.id::text,
		        u.id::text, u.name, u.email, u.role, u.position, u.employee_code,
		        u.team_id::text, t.name,
		        to_char(a.work_date, 'YYYY-MM-DD'),
		        a.check_in_at, a.check_out_at, a.status, a.source, a.has_correction,
		        EXISTS (
		            SELECT 1 FROM correction_requests cr
		            WHERE cr.employee_id = a.user_id
		              AND cr.work_date = a.work_date
		              AND cr.status = 'menunggu'
		        )`+from+`
		 WHERE `+whereSQL+`
		 ORDER BY a.work_date DESC, a.check_in_at DESC, a.id DESC
		 LIMIT `+limitPlaceholder+` OFFSET `+offsetPlaceholder,
		listArgs...,
	)
	if err != nil {
		return nil, 0, fmt.Errorf("membaca catatan absensi: %w", err)
	}
	defer rows.Close()

	items := make([]RecordItem, 0)
	for rows.Next() {
		var item RecordItem
		if err := rows.Scan(
			&item.ID,
			&item.Employee.ID, &item.Employee.Name, &item.Employee.Email, &item.Employee.Role,
			&item.Employee.Position, &item.Employee.EmployeeCode,
			&item.Employee.TeamID, &item.Employee.TeamName,
			&item.WorkDate,
			&item.CheckInAt, &item.CheckOutAt, &item.Status, &item.Source, &item.HasCorrection,
			&item.PendingCorrection,
		); err != nil {
			return nil, 0, fmt.Errorf("membaca baris catatan absensi: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("membaca catatan absensi: %w", err)
	}
	return items, total, nil
}

type recordDetailRow struct {
	View RecordDetailView
	// EmployeeID, ManagerID, dan TeamID dipakai untuk pemeriksaan cakupan.
	EmployeeID string
	ManagerID  *string
	TeamID     *string
}

func (r *Repository) getRecordDetail(ctx context.Context, attendanceID string) (recordDetailRow, error) {
	const query = `
		SELECT a.id::text,
		       to_char(a.work_date, 'YYYY-MM-DD'),
		       a.check_in_at, a.check_out_at, a.status, a.source, a.has_correction,
		       a.created_at, a.updated_at,
		       a.work_schedule_id::text, a.schedule_scope,
		       to_char(a.scheduled_start, 'HH24:MI'), to_char(a.scheduled_end, 'HH24:MI'),
		       a.late_tolerance_minutes, a.timezone,
		       u.id::text, u.name, u.email, u.role, u.position, u.employee_code,
		       u.team_id::text, u.manager_id::text,
		       t.id::text, t.name,
		       m.id::text, m.name, m.email
		FROM attendances a
		JOIN users u ON u.id = a.user_id
		LEFT JOIN teams t ON t.id = u.team_id
		LEFT JOIN users m ON m.id = u.manager_id
		WHERE a.id = $1::uuid`

	var (
		row          recordDetailRow
		teamRowID    *string
		teamName     *string
		managerRowID *string
		managerName  *string
		managerMail  *string
	)
	err := r.pool.QueryRow(ctx, query, attendanceID).Scan(
		&row.View.Attendance.ID,
		&row.View.Attendance.WorkDate,
		&row.View.Attendance.CheckInAt,
		&row.View.Attendance.CheckOutAt,
		&row.View.Attendance.Status,
		&row.View.Attendance.Source,
		&row.View.Attendance.HasCorrection,
		&row.View.Attendance.CreatedAt,
		&row.View.Attendance.UpdatedAt,
		&row.View.Schedule.WorkScheduleID,
		&row.View.Schedule.ScheduleScope,
		&row.View.Schedule.ScheduledStart,
		&row.View.Schedule.ScheduledEnd,
		&row.View.Schedule.LateToleranceMinutes,
		&row.View.Schedule.Timezone,
		&row.View.Employee.ID,
		&row.View.Employee.Name,
		&row.View.Employee.Email,
		&row.View.Employee.Role,
		&row.View.Employee.Position,
		&row.View.Employee.EmployeeCode,
		&row.View.Employee.TeamID,
		&row.View.Employee.ManagerID,
		&teamRowID,
		&teamName,
		&managerRowID,
		&managerName,
		&managerMail,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return recordDetailRow{}, errAttendanceNotFound
	}
	if err != nil {
		return recordDetailRow{}, fmt.Errorf("membaca detail absensi: %w", err)
	}

	row.EmployeeID = row.View.Employee.ID
	row.ManagerID = row.View.Employee.ManagerID
	row.TeamID = row.View.Employee.TeamID

	if teamRowID != nil {
		team := &RecordTeamView{ID: *teamRowID}
		if teamName != nil {
			team.Name = *teamName
		}
		row.View.Employee.Team = team
	}
	if managerRowID != nil {
		manager := &RecordManagerView{ID: *managerRowID}
		if managerName != nil {
			manager.Name = *managerName
		}
		if managerMail != nil {
			manager.Email = *managerMail
		}
		row.View.Employee.Manager = manager
	}
	return row, nil
}

func (r *Repository) listAuditLogsForAttendance(ctx context.Context, attendanceID string) ([]AuditLogView, error) {
	rows, err := r.pool.Query(
		ctx,
		auditLogSelect+` WHERE l.attendance_id = $1::uuid ORDER BY l.created_at ASC, l.id ASC`,
		attendanceID,
	)
	if err != nil {
		return nil, fmt.Errorf("membaca audit absensi: %w", err)
	}
	defer rows.Close()

	items := make([]AuditLogView, 0)
	for rows.Next() {
		view, err := scanAuditLog(rows)
		if err != nil {
			return nil, fmt.Errorf("membaca baris audit absensi: %w", err)
		}
		items = append(items, view)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("membaca audit absensi: %w", err)
	}
	return items, nil
}

func (r *Repository) listCorrectionsForRecord(
	ctx context.Context,
	employeeID, workDate string,
) ([]RecordCorrectionSummary, error) {
	const query = `
		SELECT cr.id::text, cr.problem_type, cr.status,
		       cr.proposed_check_in_at, cr.proposed_check_out_at,
		       cr.reason, cr.decision_note, cr.created_at, cr.decided_at
		FROM correction_requests cr
		WHERE cr.employee_id = $1::uuid AND cr.work_date = $2::date
		ORDER BY cr.created_at ASC, cr.id ASC`

	rows, err := r.pool.Query(ctx, query, employeeID, workDate)
	if err != nil {
		return nil, fmt.Errorf("membaca pengajuan koreksi terkait: %w", err)
	}
	defer rows.Close()

	items := make([]RecordCorrectionSummary, 0)
	for rows.Next() {
		var item RecordCorrectionSummary
		if err := rows.Scan(
			&item.ID, &item.ProblemType, &item.Status,
			&item.ProposedCheckInAt, &item.ProposedCheckOutAt,
			&item.Reason, &item.DecisionNote, &item.CreatedAt, &item.DecidedAt,
		); err != nil {
			return nil, fmt.Errorf("membaca baris pengajuan koreksi terkait: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("membaca pengajuan koreksi terkait: %w", err)
	}
	return items, nil
}

func recordTimePtrInLocation(value *time.Time, location *time.Location) *time.Time {
	if value == nil {
		return nil
	}
	converted := value.In(location)
	return &converted
}
