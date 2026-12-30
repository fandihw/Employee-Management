package correction

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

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

// Repository mengakses correction_requests, riwayatnya, attendances, dan audit log.
type Repository struct {
	pool *pgxpool.Pool
}

// NewRepository membuat repository koreksi absensi.
func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

type userAccess struct {
	ID        string
	Name      string
	Email     string
	Role      string
	TeamID    *string
	ManagerID *string
}

type correctionRequest struct {
	ID                 string
	EmployeeID         string
	AttendanceID       *string
	WorkDate           string
	ProblemType        string
	ProposedCheckInAt  *time.Time
	ProposedCheckOutAt *time.Time
	Reason             string
	Status             string
	CreatedBy          string
}

type attendanceSnapshot struct {
	ID                   string
	CheckInAt            time.Time
	CheckOutAt           *time.Time
	Status               string
	ScheduledStart       string
	LateToleranceMinutes int
	Timezone             string
}

type insertCorrectionParams struct {
	EmployeeID         string
	AttendanceID       *string
	WorkDate           string
	ProblemType        string
	ProposedCheckInAt  *time.Time
	ProposedCheckOutAt *time.Time
	Reason             string
	CreatedBy          string
}

type updateCorrectionParams struct {
	ID                 string
	AttendanceID       *string
	WorkDate           string
	ProblemType        string
	ProposedCheckInAt  *time.Time
	ProposedCheckOutAt *time.Time
	Reason             string
}

type insertApprovedAttendanceParams struct {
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

type attendanceAuditEntry struct {
	AttendanceID        string
	ActorID             string
	OldCheckInAt        *time.Time
	NewCheckInAt        *time.Time
	OldCheckOutAt       *time.Time
	NewCheckOutAt       *time.Time
	OldStatus           *string
	NewStatus           *string
	Reason              string
	CorrectionRequestID string
}

func (r *Repository) getUserAccess(ctx context.Context, q DBTX, userID string) (userAccess, error) {
	const query = `
		SELECT id::text, name, email, role, team_id::text, manager_id::text
		FROM users
		WHERE id = $1::uuid`

	var access userAccess
	err := q.QueryRow(ctx, query, userID).Scan(
		&access.ID, &access.Name, &access.Email, &access.Role, &access.TeamID, &access.ManagerID,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return userAccess{}, errUserNotFound
	}
	if err != nil {
		return userAccess{}, fmt.Errorf("membaca akses pengguna: %w", err)
	}
	return access, nil
}

func (r *Repository) findAttendance(
	ctx context.Context,
	q DBTX,
	userID, workDate string,
	forUpdate bool,
) (*attendanceSnapshot, error) {
	query := `
		SELECT id::text, check_in_at, check_out_at, status,
		       to_char(scheduled_start, 'HH24:MI'), late_tolerance_minutes, timezone
		FROM attendances
		WHERE user_id = $1::uuid AND work_date = $2::date`
	if forUpdate {
		query += ` FOR UPDATE`
	}

	var snapshot attendanceSnapshot
	err := q.QueryRow(ctx, query, userID, workDate).Scan(
		&snapshot.ID,
		&snapshot.CheckInAt,
		&snapshot.CheckOutAt,
		&snapshot.Status,
		&snapshot.ScheduledStart,
		&snapshot.LateToleranceMinutes,
		&snapshot.Timezone,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("membaca absensi terkait: %w", err)
	}
	return &snapshot, nil
}

func (r *Repository) lockCorrectionRequest(ctx context.Context, tx pgx.Tx, id string) (correctionRequest, error) {
	const query = `
		SELECT id::text, employee_id::text, attendance_id::text,
		       to_char(work_date, 'YYYY-MM-DD'), problem_type,
		       proposed_check_in_at, proposed_check_out_at,
		       reason, status, created_by::text
		FROM correction_requests
		WHERE id = $1::uuid
		FOR UPDATE`

	var request correctionRequest
	err := tx.QueryRow(ctx, query, id).Scan(
		&request.ID,
		&request.EmployeeID,
		&request.AttendanceID,
		&request.WorkDate,
		&request.ProblemType,
		&request.ProposedCheckInAt,
		&request.ProposedCheckOutAt,
		&request.Reason,
		&request.Status,
		&request.CreatedBy,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return correctionRequest{}, ErrNotFound
	}
	if err != nil {
		return correctionRequest{}, fmt.Errorf("mengunci pengajuan koreksi: %w", err)
	}
	return request, nil
}

func (r *Repository) insertCorrectionRequest(
	ctx context.Context,
	q DBTX,
	params insertCorrectionParams,
) (string, error) {
	const query = `
		INSERT INTO correction_requests
			(employee_id, attendance_id, work_date, problem_type,
			 proposed_check_in_at, proposed_check_out_at, reason, status, created_by)
		VALUES
			($1::uuid, $2::uuid, $3::date, $4,
			 $5, $6, $7, 'menunggu', $8::uuid)
		RETURNING id::text`

	var id string
	err := q.QueryRow(
		ctx,
		query,
		params.EmployeeID,
		nullableString(params.AttendanceID),
		params.WorkDate,
		params.ProblemType,
		nullableTime(params.ProposedCheckInAt),
		nullableTime(params.ProposedCheckOutAt),
		params.Reason,
		params.CreatedBy,
	).Scan(&id)
	if err != nil {
		if mapped := mapPendingUniqueViolation(err); mapped != nil {
			return "", mapped
		}
		return "", fmt.Errorf("membuat pengajuan koreksi: %w", err)
	}
	return id, nil
}

func (r *Repository) updateCorrectionRequest(ctx context.Context, q DBTX, params updateCorrectionParams) error {
	const query = `
		UPDATE correction_requests
		SET attendance_id = $2::uuid,
		    work_date = $3::date,
		    problem_type = $4,
		    proposed_check_in_at = $5,
		    proposed_check_out_at = $6,
		    reason = $7,
		    updated_at = now()
		WHERE id = $1::uuid`

	tag, err := q.Exec(
		ctx,
		query,
		params.ID,
		nullableString(params.AttendanceID),
		params.WorkDate,
		params.ProblemType,
		nullableTime(params.ProposedCheckInAt),
		nullableTime(params.ProposedCheckOutAt),
		params.Reason,
	)
	if err != nil {
		if mapped := mapPendingUniqueViolation(err); mapped != nil {
			return mapped
		}
		return fmt.Errorf("memperbarui pengajuan koreksi: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return ErrNotFound
	}
	return nil
}

func (r *Repository) markApproved(
	ctx context.Context,
	q DBTX,
	id, reviewerID string,
	decisionNote *string,
	attendanceID *string,
) error {
	const query = `
		UPDATE correction_requests
		SET status = 'disetujui',
		    reviewed_by = $2::uuid,
		    decision_note = $3,
		    decided_at = now(),
		    updated_at = now(),
		    attendance_id = $4::uuid
		WHERE id = $1::uuid`

	tag, err := q.Exec(ctx, query, id, reviewerID, nullableString(decisionNote), nullableString(attendanceID))
	if err != nil {
		return fmt.Errorf("menyetujui pengajuan koreksi: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return ErrNotFound
	}
	return nil
}

func (r *Repository) markRejected(
	ctx context.Context,
	q DBTX,
	id, reviewerID, decisionNote string,
) error {
	const query = `
		UPDATE correction_requests
		SET status = 'ditolak',
		    reviewed_by = $2::uuid,
		    decision_note = $3,
		    decided_at = now(),
		    updated_at = now()
		WHERE id = $1::uuid`

	tag, err := q.Exec(ctx, query, id, reviewerID, decisionNote)
	if err != nil {
		return fmt.Errorf("menolak pengajuan koreksi: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return ErrNotFound
	}
	return nil
}

func (r *Repository) listHistories(ctx context.Context, q DBTX, requestID string) ([]HistoryItem, error) {
	rows, err := q.Query(
		ctx,
		`SELECT h.id, h.action,
		        a.id::text, a.name, a.email, a.role,
		        h.changes, h.created_at
		 FROM correction_request_histories h
		 JOIN users a ON a.id = h.actor_id
		 WHERE h.correction_request_id = $1::uuid
		 ORDER BY h.created_at ASC, h.id ASC`,
		requestID,
	)
	if err != nil {
		return nil, fmt.Errorf("membaca riwayat pengajuan: %w", err)
	}
	defer rows.Close()

	items := make([]HistoryItem, 0)
	for rows.Next() {
		var (
			item    HistoryItem
			role    string
			changes []byte
		)
		if err := rows.Scan(
			&item.ID, &item.Action,
			&item.Actor.ID, &item.Actor.Name, &item.Actor.Email, &role,
			&changes, &item.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("membaca baris riwayat pengajuan: %w", err)
		}
		item.Actor.Role = auth.Role(role)
		if changes != nil {
			item.Changes = json.RawMessage(changes)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("membaca riwayat pengajuan: %w", err)
	}
	return items, nil
}

func (r *Repository) insertHistory(
	ctx context.Context,
	q DBTX,
	requestID, action, actorID string,
	changes []byte,
) error {
	const query = `
		INSERT INTO correction_request_histories
			(correction_request_id, action, actor_id, changes)
		VALUES ($1::uuid, $2, $3::uuid, $4::jsonb)`

	if _, err := q.Exec(ctx, query, requestID, action, actorID, string(changes)); err != nil {
		return fmt.Errorf("mencatat riwayat pengajuan: %w", err)
	}
	return nil
}

func (r *Repository) insertApprovedAttendance(
	ctx context.Context,
	q DBTX,
	params insertApprovedAttendanceParams,
) (string, error) {
	const query = `
		INSERT INTO attendances
			(user_id, work_date, check_in_at, check_out_at, status, source,
			 work_schedule_id, schedule_scope, scheduled_start, scheduled_end,
			 late_tolerance_minutes, timezone, has_correction)
		VALUES
			($1::uuid, $2::date, $3, $4, $5, 'koreksi_pengajuan',
			 $6::uuid, $7, $8::time, $9::time,
			 $10, $11, true)
		RETURNING id::text`

	var id string
	err := q.QueryRow(
		ctx,
		query,
		params.UserID,
		params.WorkDate,
		params.CheckInAt,
		nullableTime(params.CheckOutAt),
		params.Status,
		params.WorkScheduleID,
		params.ScheduleScope,
		params.ScheduledStart,
		params.ScheduledEnd,
		params.LateToleranceMinutes,
		params.Timezone,
	).Scan(&id)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "attendances_user_work_date_key" {
			return "", ErrNotApplicable
		}
		return "", fmt.Errorf("membuat absensi hasil koreksi: %w", err)
	}
	return id, nil
}

func (r *Repository) updateApprovedAttendance(
	ctx context.Context,
	q DBTX,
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
		    source = 'koreksi_pengajuan',
		    has_correction = true,
		    updated_at = now()
		WHERE id = $1::uuid`

	tag, err := q.Exec(ctx, query, attendanceID, checkInAt, nullableTime(checkOutAt), status)
	if err != nil {
		return fmt.Errorf("memperbarui absensi hasil koreksi: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return ErrNotApplicable
	}
	return nil
}

func (r *Repository) markAttendanceCorrected(ctx context.Context, q DBTX, attendanceID string) error {
	const query = `
		UPDATE attendances
		SET has_correction = true, updated_at = now()
		WHERE id = $1::uuid`

	tag, err := q.Exec(ctx, query, attendanceID)
	if err != nil {
		return fmt.Errorf("menandai absensi terkoreksi: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return ErrNotApplicable
	}
	return nil
}

func (r *Repository) insertAttendanceAudit(ctx context.Context, q DBTX, entry attendanceAuditEntry) error {
	const query = `
		INSERT INTO attendance_audit_logs
			(attendance_id, actor_id, action,
			 old_check_in_at, new_check_in_at, old_check_out_at, new_check_out_at,
			 old_status, new_status, reason, correction_request_id)
		VALUES
			($1::uuid, $2::uuid, 'koreksi_pengajuan',
			 $3, $4, $5, $6,
			 $7, $8, $9, $10::uuid)`

	if _, err := q.Exec(
		ctx,
		query,
		entry.AttendanceID,
		entry.ActorID,
		nullableTime(entry.OldCheckInAt),
		nullableTime(entry.NewCheckInAt),
		nullableTime(entry.OldCheckOutAt),
		nullableTime(entry.NewCheckOutAt),
		nullableString(entry.OldStatus),
		nullableString(entry.NewStatus),
		entry.Reason,
		entry.CorrectionRequestID,
	); err != nil {
		return fmt.Errorf("mencatat audit absensi: %w", err)
	}
	return nil
}

const correctionViewSelect = `
	SELECT cr.id::text,
	       emp.id::text, emp.name, emp.email, emp.role, emp.team_id::text,
	       to_char(cr.work_date, 'YYYY-MM-DD'),
	       cr.problem_type, cr.proposed_check_in_at, cr.proposed_check_out_at,
	       cr.reason, cr.status,
	       creator.id::text, creator.name, creator.email, creator.role,
	       cr.reviewed_by::text, rev.name, rev.email, rev.role,
	       cr.decision_note, cr.decided_at, cr.created_at, cr.updated_at,
	       att.id::text, att.check_in_at, att.check_out_at, att.status
	FROM correction_requests cr
	JOIN users emp ON emp.id = cr.employee_id
	JOIN users creator ON creator.id = cr.created_by
	LEFT JOIN users rev ON rev.id = cr.reviewed_by
	LEFT JOIN attendances att ON att.user_id = cr.employee_id AND att.work_date = cr.work_date`

func (r *Repository) getCorrectionView(ctx context.Context, q DBTX, id string) (CorrectionView, error) {
	view, err := scanCorrectionView(q.QueryRow(ctx, correctionViewSelect+` WHERE cr.id = $1::uuid`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return CorrectionView{}, ErrNotFound
	}
	if err != nil {
		return CorrectionView{}, fmt.Errorf("membaca pengajuan koreksi: %w", err)
	}
	return view, nil
}

func (r *Repository) listCorrectionViews(
	ctx context.Context,
	q DBTX,
	actor auth.Principal,
	filter ListFilter,
	limit int,
	offset int64,
) ([]CorrectionView, int64, error) {
	where := make([]string, 0, 4)
	args := make([]any, 0, 6)
	addArg := func(value any) string {
		args = append(args, value)
		return fmt.Sprintf("$%d", len(args))
	}

	switch actor.User.Role {
	case auth.RoleAdminHR:
		// Admin/HR melihat seluruh pengajuan.
	case auth.RoleKaryawan:
		where = append(where, "cr.employee_id = "+addArg(actor.User.ID)+"::uuid")
	case auth.RoleManajer:
		employeePlaceholder := addArg(actor.User.ID)
		if actor.User.TeamID != nil {
			teamPlaceholder := addArg(*actor.User.TeamID)
			where = append(where, fmt.Sprintf(
				"(cr.employee_id = %s::uuid OR cr.employee_id IN (SELECT id FROM users WHERE manager_id = %s::uuid AND team_id = %s::uuid))",
				employeePlaceholder, employeePlaceholder, teamPlaceholder,
			))
		} else {
			where = append(where, "cr.employee_id = "+employeePlaceholder+"::uuid")
		}
	default:
		return nil, 0, fmt.Errorf("role tidak dikenal: %q", actor.User.Role)
	}

	if filter.EmployeeID != "" {
		where = append(where, "cr.employee_id = "+addArg(filter.EmployeeID)+"::uuid")
	}
	if filter.Status != "" {
		where = append(where, "cr.status = "+addArg(filter.Status))
	}
	if filter.TeamID != "" {
		where = append(where, "cr.employee_id IN (SELECT u.id FROM users u WHERE u.team_id = "+addArg(filter.TeamID)+"::uuid)")
	}
	if filter.Search != "" {
		search := addArg(filter.Search)
		where = append(where, fmt.Sprintf(
			"cr.employee_id IN (SELECT u.id FROM users u WHERE strpos(lower(u.name), lower(%s)) > 0 OR strpos(lower(u.email), lower(%s)) > 0)",
			search, search,
		))
	}
	if filter.From != "" {
		where = append(where, "cr.work_date >= "+addArg(filter.From)+"::date")
	}
	if filter.To != "" {
		where = append(where, "cr.work_date <= "+addArg(filter.To)+"::date")
	}

	whereSQL := "TRUE"
	if len(where) > 0 {
		whereSQL = strings.Join(where, " AND ")
	}

	var total int64
	if err := q.QueryRow(
		ctx,
		`SELECT count(*) FROM correction_requests cr WHERE `+whereSQL,
		args...,
	).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("menghitung daftar pengajuan koreksi: %w", err)
	}

	listArgs := append([]any(nil), args...)
	limitPlaceholder := fmt.Sprintf("$%d", len(listArgs)+1)
	listArgs = append(listArgs, limit)
	offsetPlaceholder := fmt.Sprintf("$%d", len(listArgs)+1)
	listArgs = append(listArgs, offset)

	rows, err := q.Query(
		ctx,
		correctionViewSelect+
			` WHERE `+whereSQL+
			` ORDER BY cr.created_at DESC, cr.id DESC LIMIT `+limitPlaceholder+
			` OFFSET `+offsetPlaceholder,
		listArgs...,
	)
	if err != nil {
		return nil, 0, fmt.Errorf("membaca daftar pengajuan koreksi: %w", err)
	}
	defer rows.Close()

	items := make([]CorrectionView, 0)
	for rows.Next() {
		view, err := scanCorrectionView(rows)
		if err != nil {
			return nil, 0, fmt.Errorf("membaca baris pengajuan koreksi: %w", err)
		}
		items = append(items, view)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("membaca daftar pengajuan koreksi: %w", err)
	}
	return items, total, nil
}

func scanCorrectionView(row pgx.Row) (CorrectionView, error) {
	var (
		view         CorrectionView
		employeeRole string
		creatorRole  string

		reviewedByID *string
		reviewerName *string
		reviewerMail *string
		reviewerRole *string

		attendanceID     *string
		attendanceIn     *time.Time
		attendanceOut    *time.Time
		attendanceStatus *string
	)

	err := row.Scan(
		&view.ID,
		&view.Employee.ID,
		&view.Employee.Name,
		&view.Employee.Email,
		&employeeRole,
		&view.Employee.TeamID,
		&view.WorkDate,
		&view.ProblemType,
		&view.ProposedCheckInAt,
		&view.ProposedCheckOutAt,
		&view.Reason,
		&view.Status,
		&view.CreatedBy.ID,
		&view.CreatedBy.Name,
		&view.CreatedBy.Email,
		&creatorRole,
		&reviewedByID,
		&reviewerName,
		&reviewerMail,
		&reviewerRole,
		&view.DecisionNote,
		&view.DecidedAt,
		&view.CreatedAt,
		&view.UpdatedAt,
		&attendanceID,
		&attendanceIn,
		&attendanceOut,
		&attendanceStatus,
	)
	if err != nil {
		return CorrectionView{}, err
	}

	view.Employee.Role = auth.Role(employeeRole)
	view.CreatedBy.Role = auth.Role(creatorRole)

	if reviewedByID != nil {
		reviewer := ActorSummary{ID: *reviewedByID}
		if reviewerName != nil {
			reviewer.Name = *reviewerName
		}
		if reviewerMail != nil {
			reviewer.Email = *reviewerMail
		}
		if reviewerRole != nil {
			reviewer.Role = auth.Role(*reviewerRole)
		}
		view.ReviewedBy = &reviewer
	}

	if attendanceID != nil && attendanceIn != nil && attendanceStatus != nil {
		view.CurrentAttendance = &CurrentAttendanceView{
			ID:         *attendanceID,
			CheckInAt:  *attendanceIn,
			CheckOutAt: attendanceOut,
			Status:     *attendanceStatus,
		}
	}

	return view, nil
}

func mapPendingUniqueViolation(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "correction_requests_pending_uidx" {
		return ErrDuplicatePending
	}
	return nil
}

func nullableString(value *string) any {
	if value == nil {
		return nil
	}
	return *value
}

func nullableTime(value *time.Time) any {
	if value == nil {
		return nil
	}
	return *value
}
